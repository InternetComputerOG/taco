package main

// taco record: a cleared unit's tick, its short done line, its line in the
// doc's records file and a finished phase's Refresh: mark, landed in one
// commit built from HEAD's version of the doc (never from the disk, where a
// live unit may be writing it); then a tail that brings the disk up to HEAD,
// counts the unit for the review, pushes, and sets base= at a review point.
// Every record first writes its args file, so a kill or a failure at any
// step is finished by the retry. The ledger is not touched per unit.

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

var (
	// evidence ids: a board run id, a decision id, a commit sha.
	evidenceID = regexp.MustCompile(`\d{8}T\d{6}Z-\d+-[0-9a-f]{12}|D-\d{4}-\d{2}-\d{2}-[a-z0-9-]*[a-z0-9]|\b[0-9a-f]{7,40}\b`)
	runIDRE    = regexp.MustCompile(`^\d{8}T\d{6}Z-\d+-[0-9a-f]{12}$`)
	shaRE      = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
)

// evidenceIDs is the distinct evidence ids in src, an all-digit or
// all-letter hex word not being a sha (a date, a count, a word) unless it
// names one of own, the unit's commits; wait checks a GREEN has one
// before clearing it.
func evidenceIDs(src string, own []string) []string {
	var ids []string
	for _, id := range evidenceID.FindAllString(src, -1) {
		mine := slices.ContainsFunc(own, func(h string) bool { return strings.HasPrefix(h, id) })
		if slices.Contains(ids, id) || (!mine && shaRE.MatchString(id) && (!strings.ContainsAny(id, "abcdef") || !strings.ContainsAny(id, "0123456789"))) {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

// recordLine is one line of a doc's records file, its keys in this order;
// a list is never null.
type recordLine struct {
	V        int          `json:"v"`
	Unit     string       `json:"unit"`
	At       string       `json:"at"`
	Verdict  string       `json:"verdict"`
	Sha      string       `json:"sha"`
	Repo     string       `json:"repo"`
	Session  string       `json:"session"`
	Commits  []string     `json:"commits"`
	Run      string       `json:"run"`
	Evidence []string     `json:"evidence"`
	Findings []recFinding `json:"findings"`
	Resolved string       `json:"resolved"`
	Outside  []string     `json:"outside"`
	Log      string       `json:"log"`
	YAML     string       `json:"yaml"`
}

// recFinding is one item of a readiness YAML's findings: key, "route <n>: <what>";
// route 0 when the item names none.
type recFinding struct {
	What  string `json:"what"`
	Route int    `json:"route"`
}

var findingRoute = regexp.MustCompile(`(?s)^route ([1-4]):\s*(.*)$`)

// recordsFile is doc's records file, beside it: its path with
// -implementation.md cut, else .md, then .records.jsonl.
func recordsFile(doc string) string {
	base, ok := strings.CutSuffix(doc, "-implementation.md")
	if !ok {
		base = strings.TrimSuffix(doc, ".md")
	}
	return base + ".records.jsonl"
}

// recordHook runs at each step of a record, by name: "update-ref" before
// the commit lands, then after "commit" and each tail step ("head", "disk",
// "cleared", "push", "header", "yaml"). A test kills the record there.
var recordHook = func(string) {}

// recordTries and recordPause bound the writer's retry on a moved ref or a
// held lock; past them the record FAILs and its args file waits for the retry.
var recordTries, recordPause = 20, 100 * time.Millisecond

func cmdRecord(e *env, args []string) int {
	fs := flag.NewFlagSet("record", flag.ContinueOnError)
	evid := fs.String("evidence", "", "`<ids>`: the tick's ids, in place of those read from work/scratch/yaml-<unit>.md")
	logF := fs.String("log", "", "`<text>`: appended to the done line (a session's, after a judged exit)")
	outF := fs.String("outside", "", "`<paths>`: exit's outside=, carried into the done line")
	sid := fs.String("sid", "", "`<id>`: the unit's session id, for the records line")
	at := fs.String("at", "", "`<stamp>`: the records line's at, fixed at the record's first attempt and kept in its args file")
	note := fs.String("note", "", "`<text>`: the executive's own step-log line, alone (no unit)")
	again := fs.Bool("again", false, "run the unit again: its pending record dropped, or its landed record turned back (--log: why)")
	pos, code, stop := parse(e, "record", fs, args, 0, 1)
	if stop {
		return code
	}
	bad := func(m string) int { return usage(e, "record", m) }
	if *note != "" || len(pos) == 0 {
		if len(pos) > 0 || *note == "" || *again || *evid+*logF+*outF+*sid+*at != "" {
			return bad("record takes <unit> [flags], or --note <text> alone")
		}
		return recordNote(e, *note)
	}
	if *again && *evid+*outF+*sid != "" {
		return bad("--again takes only --log")
	}
	unit := pos[0]
	if !unitID.MatchString(unit) {
		return badUsage(e, "record", "record", fmt.Sprintf("unit `%s` is not a step id", unit))
	}
	root := projectRoot(e, false)
	if root == "" {
		return bad("no " + projectJSON + " above " + e.cwd)
	}
	hd, _ := header(root)
	doc := hd["doc"]
	if doc == "" {
		return bad("no doc= in the header of work/scratch/executive.md")
	}
	scratch := filepath.Join(root, "work", "scratch")
	pend := filepath.Join(scratch, "record-"+unit+".args")
	// A record resumes from its args file, whoever runs it, so every attempt
	// of one record builds the same line; a run again asked for while a
	// record is pending acts on that record instead (recordAgain).
	if b, err := os.ReadFile(pend); err == nil {
		if fa := lines(string(b)); len(fa) > 0 && fa[0] == unit && !slices.Equal(fa, args) && (!*again || slices.Contains(fa, "--again")) {
			return cmdRecord(e, fa)
		}
	}
	if u := unitLine(root, unit); u != nil && agentStatus(e, u[1]) == "gone" {
		dropUnitLine(root, unit) // ended by hand, without exit --end
	}
	// Only the unit being recorded (or a review, the one session that acts
	// while it runs) is refused while live: the record's commit is built from
	// HEAD's version, so another live unit's edits stay out of it.
	live := liveInCwd(e, root, filepath.Base(root))
	if live != "" && (live == unit || live == reviewID || unitLine(root, unit) != nil) {
		return bad("unit " + live + " is live in this checkout's cwd: record after its exit")
	}
	// One at a time: a record by hand and the wait's retry never act on one
	// args file at once; the kernel drops the lock at a kill.
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		fmt.Fprintf(e.stdout, "FAIL write: %s\n", err)
		return exitFail
	}
	lk, err := os.OpenFile(filepath.Join(scratch, "record-"+unit+".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		fmt.Fprintf(e.stdout, "FAIL write: %s\n", err)
		return exitFail
	}
	defer lk.Close()
	if syscall.Flock(int(lk.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		fmt.Fprintf(e.stdout, "FAIL record: a record of %s is running\n", unit)
		return exitFail
	}
	resumed, atGiven := exists(pend), *at != ""
	if !atGiven {
		*at = now()
	}

	hdoc, ok := blobAt(root, "HEAD", doc)
	if !ok {
		return bad("no doc at " + doc)
	}
	d := parsePlan(abs(root, doc), []byte(hdoc))
	b := d.find(unit)
	if b != nil && b.template {
		return bad(unit + " is a template, the form of its passes, and no unit: record the pass's own block")
	}
	if b != nil && (b.closeout || b.human) { // an act or a hold row is ticked by record
		return bad(unit + " is the executive's row: tick it by hand in the close-out commit (ends.md §3; in a loop, loops.md §5)")
	}
	if b == nil {
		return bad(unit + " is not a unit block of " + doc)
	}
	// The unit's commits (in its own repo, a child unit's in the child).
	repo, inRepo := root, ""
	if _, kid := unitRepos(root, b); kid != "" {
		repo, inRepo = abs(root, kid), " in "+filepath.Base(kid)
	}
	if *again {
		return recordAgain(e, root, doc, unit, *at, atGiven, *logF, b, repo, pend)
	}
	// Whether the record landed is read from git alone, never from the tick.
	if resumed || atGiven {
		if rc, ok := landed(root, doc, unit, *at); ok {
			return recordTail(e, root, doc, unit, *at, rc, b, repo, pend, false)
		}
	}
	if b.ticked {
		if resumed {
			os.Remove(pend)
			fmt.Fprintf(e.stdout, "OK record %s: ticked at HEAD, not by this record; its pending record dropped\n", unit)
			return exitOK
		}
		return bad(unit + " is already ticked in " + doc)
	}
	y, _ := os.ReadFile(filepath.Join(scratch, "yaml-"+unit+".md"))
	src := *evid
	if src == "" {
		if len(y) == 0 {
			return bad("no work/scratch/yaml-" + unit + ".md (the Stop gate saves it) and no --evidence")
		}
		src = yamlKey(string(y), "checks") + " " + yamlKey(string(y), "resolved")
	}
	own := unitCommits(repo, d.prefix, unit, "HEAD")
	var shas, runs []string
	ids := evidenceIDs(src, own)
	for _, id := range ids {
		switch {
		case runIDRE.MatchString(id):
			runs = append(runs, id)
		case shaRE.MatchString(id):
			shas = append(shas, id)
		}
	}
	if len(ids) == 0 {
		return bad("no commit sha, board run id or decision id in the evidence")
	}
	// Each of them is in the row, cited or not, whatever its digits.
	for _, h := range own {
		if !slices.ContainsFunc(ids, func(id string) bool { return strings.HasPrefix(h, id) }) {
			ids = append(ids, gitOut(repo, "rev-parse", "--short", h))
		}
	}
	// The done line's sha: the last of them, else the first sha cited that is
	// a commit there.
	sha := ""
	if len(own) > 0 {
		sha = gitOut(repo, "rev-parse", "--short", own[0])
	}
	for _, s := range shas {
		if sha == "" && gitOut(repo, "rev-parse", "-q", "--verify", s+"^{commit}") != "" {
			sha = s
		}
	}
	// run=: the newest of the runs cited and the run logged for the recorded
	// commit's tree, since a unit's last board is on its last tree whatever
	// the order of its checks:.
	if sha != "" {
		if t := gitOut(repo, "rev-parse", "-q", "--verify", sha+"^{tree}"); len(t) >= 12 {
			if id := loggedRun(repo, t[:12]); id != "" {
				runs = append(runs, id)
			}
		}
	}
	run := ""
	for _, r := range runs {
		if run == "" || r[:16] > run[:16] {
			run = r
		}
	}
	rec := recordLine{V: 1, Unit: unit, At: *at,
		Verdict: yamlKey(string(y), "verdict"), Sha: sha, Session: *sid, Commits: []string{}, Run: run,
		Evidence: ids, Findings: []recFinding{}, Resolved: yamlKey(string(y), "resolved"), Outside: []string{},
		Log: *logF, YAML: string(y)}
	if inRepo != "" {
		rec.Repo = filepath.Base(repo)
	}
	for _, h := range own {
		rec.Commits = append(rec.Commits, gitOut(repo, "rev-parse", "--short", h))
	}
	for _, f := range yamlItems(string(y), "findings") {
		fd := recFinding{What: f}
		if m := findingRoute.FindStringSubmatch(f); m != nil {
			fd.What, fd.Route = m[2], int(m[1][0]-'0')
		}
		rec.Findings = append(rec.Findings, fd)
	}
	if *outF != "" {
		rec.Outside = strings.Split(*outF, ",")
	}
	// The done line at the step log's end: the unit's commit, its board and
	// whether it left findings; the rest is in the records line.
	date := time.Now().UTC().Format("2006-01-02")
	done := fmt.Sprintf("- %s · %s · done at %s%s", date, unit, or(sha), inRepo)
	if run != "" {
		done += "; run=" + run
	}
	if n := len(rec.Findings); n > 0 {
		done += fmt.Sprintf("; findings=%d", n)
	}
	if yamlHas(string(y), "unassessed") && *evid == "" { // V55: a GREEN's, cleared by the wait
		done += "; unassessed: " + yamlKey(string(y), "unassessed")
	}
	if *outF != "" {
		done += "; outside=" + *outF
	}
	if *logF != "" {
		done += "; " + *logF
	}
	var jl strings.Builder
	enc := json.NewEncoder(&jl)
	enc.SetEscapeHTML(false)
	enc.Encode(rec)
	line := strings.TrimSuffix(jl.String(), "\n")
	tick := "- [x] `evidence:` " + strings.Join(ids, " · ")
	recs := recordsFile(doc)
	// The change, built on HEAD h's version: the tick, the phase's mark once
	// every block of it is ticked, the done line and the records line, each
	// line always added here (the copies at h plus one).
	build := func(h string) (map[string]string, string, error) {
		hdoc, _ := blobAt(root, h, doc)
		dh := parsePlan(abs(root, doc), []byte(hdoc))
		bh := dh.find(unit)
		switch {
		case bh == nil || bh.tickAt < 0:
			return nil, "", errors.New("no \"- [ ]\" tick line in the \"#### " + unit + " \" block of " + doc)
		case bh.ticked:
			return nil, "", errors.New(unit + " is already ticked in " + doc)
		}
		ch := recChange{unit: unit, tick: tick, phase: bh.phase, add: []string{done}, want: map[string]int{done: copies(hdoc, done) + 1}}
		if dh.refresh[bh.phase] && !slices.ContainsFunc(dh.blocks, func(o *block) bool { return o.phase == bh.phase && !o.ticked && o.id != unit && !o.nb }) {
			ch.mark = "Refreshed: " + date
		}
		nd := ch.apply(abs(root, doc), hdoc)
		if copies(nd, done) != ch.want[done] {
			return nil, "", errors.New("no Step log section in " + doc)
		}
		hr, _ := blobAt(root, h, recs)
		nr := recChange{add: []string{line}, want: map[string]int{line: copies(hr, line) + 1}}.apply(abs(root, recs), hr)
		msg := fmt.Sprintf("Step log: %s done at %s%s; %s next\n\nTaco-Record: %s@%s\n", unit, or(sha), inRepo, nextName(root, abs(root, doc), nd), unit, *at)
		return map[string]string{doc: nd, recs: nr}, msg, nil
	}
	if _, _, err := build(gitOut(root, "rev-parse", "HEAD")); err != nil {
		return bad(err.Error())
	}
	// The args file first (a temporary file renamed), its --at fixed.
	ra := args
	if !atGiven {
		ra = append(slices.Clone(args), "--at", *at)
	}
	if err := renameWrite(pend, strings.Join(ra, "\n")+"\n"); err != nil {
		fmt.Fprintf(e.stdout, "FAIL write: %s\n", err)
		return exitFail
	}
	rc, err := writeFromHead(root, build)
	if err != nil {
		fmt.Fprintf(e.stdout, "FAIL commit: %s; the record is pending (%s): taco wait or taco record %s retries it\n", err, rel(root, pend), unit)
		return exitFail
	}
	recordHook("commit")
	return recordTail(e, root, doc, unit, *at, rc, b, repo, pend, false)
}

// againOK is the line a run again prints once its unit is startable.
func againOK(unit string) string {
	return "OK again " + unit + ": its record dropped; taco wait spawns it"
}

// recordAgain is taco record <unit> --again, under the record's lock: the
// one act that makes a recorded or pending unit startable. A pending record
// not landed is dropped (its args file and saved YAML), nothing committed. A
// landed one has its tail finished first (refused while its disk step waits
// on a live unit, so two args files never meet); then, as for a unit
// recorded long since, the run again is itself a record, resumable by its
// args file (--again --at): one commit by the writer from HEAD's version
// turning the tick back, a "run again" step-log line and an AGAIN records
// line (the dropped run's line kept), then the same tail.
func recordAgain(e *env, root, doc, unit, at string, resumed bool, why string, b *block, repo, pend string) int {
	bad := func(m string) int { return usage(e, "record", m) }
	recs := recordsFile(doc)
	yf := filepath.Join(root, "work", "scratch", "yaml-"+unit+".md")
	if !resumed {
		if fb, err := os.ReadFile(pend); err == nil {
			fa, pat := lines(string(fb)), ""
			if i := slices.Index(fa, "--at"); i >= 0 && i+1 < len(fa) {
				pat = fa[i+1]
			}
			rc, ok := "", false
			if pat != "" {
				rc, ok = landed(root, doc, unit, pat)
			}
			if !ok {
				os.Remove(pend)
				os.Remove(yf)
				fmt.Fprintln(e.stdout, againOK(unit))
				return exitOK
			}
			if w := liveNaming(e, root, doc, doc, recs); w != "" {
				return bad(fmt.Sprintf("the record of %s is still finishing: its disk step waits on %s; --again after it lands", unit, w))
			}
			if code := recordTail(e, root, doc, unit, pat, rc, b, repo, pend, false); code != exitOK {
				return code
			}
		}
		// unit@at names one record: a stamp no line of the unit holds (the
		// record just finished may be of this second).
		hr, _ := blobAt(root, "HEAD", recs)
		for at = now(); recordAt(hr, unit, at) != nil; at = now() {
			time.Sleep(recordPause)
		}
	} else if rc, ok := landed(root, doc, unit, at); ok {
		return recordTail(e, root, doc, unit, at, rc, b, repo, pend, true)
	}
	hdoc, _ := blobAt(root, "HEAD", doc)
	if bh := parsePlan(abs(root, doc), []byte(hdoc)).find(unit); bh == nil || !bh.ticked {
		if resumed { // unticked by another hand: what the run again asked for holds
			os.Remove(pend)
			fmt.Fprintln(e.stdout, againOK(unit))
			return exitOK
		}
		return bad(unit + " is not ticked and has no pending record: taco wait spawns it as it stands")
	}
	line := fmt.Sprintf("- %s · %s · run again", at[:10], unit)
	if why != "" {
		line += "; " + why
	}
	var jl strings.Builder
	enc := json.NewEncoder(&jl)
	enc.SetEscapeHTML(false)
	enc.Encode(recordLine{V: 1, Unit: unit, At: at, Verdict: "AGAIN", Commits: []string{}, Evidence: []string{},
		Findings: []recFinding{}, Outside: []string{}, Log: why})
	rl := strings.TrimSuffix(jl.String(), "\n")
	build := func(h string) (map[string]string, string, error) {
		hd, _ := blobAt(root, h, doc)
		bh := parsePlan(abs(root, doc), []byte(hd)).find(unit)
		if bh == nil || bh.tickAt < 0 || !bh.ticked {
			return nil, "", errors.New(unit + " is not ticked in " + doc)
		}
		nd := recChange{unit: unit, tick: "- [ ] `evidence:`", add: []string{line}, want: map[string]int{line: copies(hd, line) + 1}}.apply(abs(root, doc), hd)
		if copies(nd, line) != copies(hd, line)+1 {
			return nil, "", errors.New("no Step log section in " + doc)
		}
		hr, _ := blobAt(root, h, recs)
		nr := recChange{add: []string{rl}, want: map[string]int{rl: copies(hr, rl) + 1}}.apply(abs(root, recs), hr)
		return map[string]string{doc: nd, recs: nr}, fmt.Sprintf("Step log: %s run again\n\nTaco-Record: %s@%s again\n", unit, unit, at), nil
	}
	if !resumed {
		ra := []string{unit, "--again", "--at", at}
		if why != "" {
			ra = append(ra, "--log", why)
		}
		if err := renameWrite(pend, strings.Join(ra, "\n")+"\n"); err != nil {
			fmt.Fprintf(e.stdout, "FAIL write: %s\n", err)
			return exitFail
		}
	}
	rc, err := writeFromHead(root, build)
	if err != nil {
		fmt.Fprintf(e.stdout, "FAIL commit: %s; the run again is pending (%s): taco wait or taco record %s --again retries it\n", err, rel(root, pend), unit)
		return exitFail
	}
	recordHook("commit")
	return recordTail(e, root, doc, unit, at, rc, b, repo, pend, true)
}

// recordTail is a landed record's tail, each step harmless again: (1) HEAD
// holds record commit rc's change, else it is committed again (a unit's
// commit from a stale disk can drop it); (2) the doc and its records file on
// disk brought up to HEAD, unless a live unit's Writes: names one (then the
// restore does it, and the args file stays); (3) clearedUnit from the doc
// before the tick, once per record; (4) the push; (5) base= and progress=;
// (6) the saved YAML removed; (7) last, the args file removed. A run again
// (again) clears nothing and sets no base=: it is no finished unit.
func recordTail(e *env, root, doc, unit, at, rc string, b *block, repo, pend string, again bool) int {
	recs := recordsFile(doc)
	commit := rc
	if rc != "" {
		cd, cr := changeOf(root, rc, doc), changeOf(root, rc, recs)
		msg := gitOut(root, "log", "-1", "--format=%B", rc) + "\n"
		again, err := writeFromHead(root, func(h string) (map[string]string, string, error) {
			hd, _ := blobAt(root, h, doc)
			hr, _ := blobAt(root, h, recs)
			nd, nr := cd.apply(abs(root, doc), hd), cr.apply(abs(root, recs), hr)
			if nd == hd && nr == hr {
				return nil, "", nil
			}
			return map[string]string{doc: nd, recs: nr}, msg, nil
		})
		if err != nil {
			fmt.Fprintf(e.stdout, "FAIL commit: %s, its change no longer at HEAD: %s; the record is pending\n", shortSha(root, rc), err)
			return exitFail
		}
		if again != "" {
			commit = again
		}
	}
	recordHook("head")
	wait := liveNaming(e, root, doc, doc, recs)
	if wait == "" {
		h := gitOut(root, "rev-parse", "HEAD")
		for _, p := range []string{doc, recs} {
			if err := restore(root, h, p); err != nil {
				fmt.Fprintf(e.stdout, "FAIL write: %s: %s; the record is pending\n", p, err)
				return exitFail
			}
		}
	}
	recordHook("disk")
	before := "HEAD"
	if rc != "" {
		before = rc + "^"
	}
	if !again {
		pdoc, _ := blobAt(root, before, doc)
		clearedUnit(root, parsePlan(abs(root, doc), []byte(pdoc)), unit, b.phase, unit+"@"+at)
	}
	recordHook("cleared")
	if commit == "" {
		commit = gitOut(root, "rev-parse", "HEAD")
	}
	br := gitOut(root, "rev-parse", "--abbrev-ref", "HEAD")
	if out, err := exec.Command("git", "-C", root, "push", "-q", "origin", br).CombinedOutput(); err != nil {
		fmt.Fprintf(e.stdout, "FAIL push: committed %s, not pushed: %s; the record is pending\n", shortSha(root, commit), strings.Join(strings.Fields(string(out)), " "))
		return exitFail
	}
	recordHook("push")
	hr, _ := blobAt(root, "HEAD", recs)
	sha := ""
	if l := recordAt(hr, unit, at); l != nil {
		sha = l.Sha
	}
	if !again && (b.review || b.skill == "/settle") {
		setHeader(root, baseKey(root, repo), or(sha))
	}
	setHeader(root, "progress", now())
	recordHook("header")
	// A later run's unit of the same id never finds this YAML.
	os.Remove(filepath.Join(root, "work", "scratch", "yaml-"+unit+".md"))
	recordHook("yaml")
	hd, _ := blobAt(root, "HEAD", doc)
	ok := fmt.Sprintf("OK record %s commit=%s next=%s · taco log %s", unit, shortSha(root, commit), nextName(root, abs(root, doc), hd), unit)
	if again {
		ok = againOK(unit) + " (commit=" + shortSha(root, commit) + ")"
	}
	if wait != "" {
		fmt.Fprintf(e.stdout, "%s; the disk waits for %s, whose Writes: names %s: taco wait finishes it\n", ok, wait, doc)
		return exitOK
	}
	os.Remove(pend)
	fmt.Fprintln(e.stdout, ok)
	return exitOK
}

// recordNote is taco record --note: the executive's step-log line
// "- <date> · <text>" at the step log's place, committed alone by the writer
// from HEAD's version, so a live unit's uncommitted edits to the doc stay out
// of it; the disk brought up to HEAD unless a live unit's Writes: names the
// doc (the restore brings it there later); then pushed.
func recordNote(e *env, text string) int {
	bad := func(m string) int { return usage(e, "record", m) }
	if strings.TrimSpace(text) == "" || strings.ContainsAny(text, "\r\n") {
		return bad("--note takes one line of text")
	}
	root := projectRoot(e, false)
	if root == "" {
		return bad("no " + projectJSON + " above " + e.cwd)
	}
	hd, _ := header(root)
	doc := hd["doc"]
	if doc == "" {
		return bad("no doc= in the header of work/scratch/executive.md")
	}
	at := now()
	l := "- " + at[:10] + " · " + text
	subj := []rune(text)
	subj = subj[:min(len(subj), 60)]
	build := func(h string) (map[string]string, string, error) {
		hdoc, ok := blobAt(root, h, doc)
		if !ok {
			return nil, "", errors.New("no doc at " + doc + " in HEAD")
		}
		nd := recChange{add: []string{l}, want: map[string]int{l: copies(hdoc, l) + 1}}.apply(abs(root, doc), hdoc)
		if nd == hdoc {
			return nil, "", errors.New("no Step log section in " + doc)
		}
		return map[string]string{doc: nd}, fmt.Sprintf("Step log: %s\n\nTaco-Record: note@%s\n", string(subj), at), nil
	}
	if _, _, err := build(gitOut(root, "rev-parse", "HEAD")); err != nil {
		return bad(err.Error())
	}
	c, err := writeFromHead(root, build)
	if err != nil {
		fmt.Fprintf(e.stdout, "FAIL commit: %s\n", err)
		return exitFail
	}
	wait := liveNaming(e, root, doc, doc)
	if wait == "" {
		if err := restore(root, gitOut(root, "rev-parse", "HEAD"), doc); err != nil {
			fmt.Fprintf(e.stdout, "FAIL write: %s: %s; committed %s\n", doc, err, shortSha(root, c))
			return exitFail
		}
	}
	br := gitOut(root, "rev-parse", "--abbrev-ref", "HEAD")
	if out, err := exec.Command("git", "-C", root, "push", "-q", "origin", br).CombinedOutput(); err != nil {
		fmt.Fprintf(e.stdout, "FAIL push: committed %s, not pushed: %s\n", shortSha(root, c), strings.Join(strings.Fields(string(out)), " "))
		return exitFail
	}
	ok := "OK record --note commit=" + shortSha(root, c) + " · pushed " + br
	if wait != "" {
		ok += fmt.Sprintf("; the disk waits for %s, whose Writes: names %s: its taco commit of the doc, or the next record after its exit, brings the line there", wait, doc)
	}
	fmt.Fprintln(e.stdout, ok)
	return exitOK
}

// landed is whether the record unit@at has landed, and its commit: a
// first-parent commit of HEAD with the trailer `Taco-Record: <unit>@<at>`
// (a fixed string), else HEAD's records file holding its line (its commit
// then found on any parent, "" if none is).
func landed(root, doc, unit, at string) (string, bool) {
	tr := "--grep=Taco-Record: " + unit + "@" + at
	if c := gitOut(root, "log", "-1", "--first-parent", "--format=%H", "--fixed-strings", tr, "HEAD"); c != "" {
		return c, true
	}
	hr, _ := blobAt(root, "HEAD", recordsFile(doc))
	if recordAt(hr, unit, at) == nil {
		return "", false
	}
	return gitOut(root, "log", "-1", "--format=%H", "--fixed-strings", tr, "HEAD"), true
}

// recordAt is records text's line of unit at at, nil when it has none.
func recordAt(text, unit, at string) *recordLine {
	for _, l := range lines(text) {
		var r recordLine
		if json.Unmarshal([]byte(l), &r) == nil && r.Unit == unit && r.At == at {
			return &r
		}
	}
	return nil
}

// liveNaming is the first unit live in this checkout whose Writes: names
// one of paths, "" if none: its editor may be writing the file, so taco
// leaves the disk alone.
func liveNaming(e *env, root, doc string, paths ...string) string {
	d, _ := readPlan(abs(root, doc))
	for _, u := range unitLines(root) {
		b := d.findOr(u[0])
		if realPath(unitDir(root, u[4])) != realPath(root) || b == nil || agentStatus(e, u[1]) == "gone" {
			continue
		}
		for _, p := range paths {
			if covers(b.paths, realPath(abs(root, p))) {
				return u[0]
			}
		}
	}
	return ""
}

// writeFromHead lands one commit on root's branch, built from HEAD's
// version and never from the disk or the main index: build(h) is each
// path's new text and the message for HEAD h (nil files: nothing to do);
// the commit is made in a temporary index read from h, by commit-tree, which
// runs no hook, and landed by update-ref only while the branch still points
// at h. A moved ref or a held lock builds again from the new HEAD, at most
// recordTries times recordPause apart. It returns the new commit, "" when
// there was nothing to do.
func writeFromHead(root string, build func(h string) (map[string]string, string, error)) (string, error) {
	br, gd := gitOut(root, "symbolic-ref", "-q", "HEAD"), gitOut(root, "rev-parse", "--absolute-git-dir")
	if br == "" || gd == "" {
		return "", errors.New("HEAD is on no branch")
	}
	why := ""
	for try := 0; try < recordTries; try++ {
		if try > 0 {
			time.Sleep(recordPause)
		}
		h := gitOut(root, "rev-parse", "HEAD")
		files, msg, err := build(h)
		if err != nil || files == nil {
			return "", err
		}
		c, err := commitTree(root, gd, h, msg, func(g gitIdx) error {
			for p, text := range files {
				blob, err := g(text, "hash-object", "-w", "--stdin")
				if err == nil {
					_, err = g("", "update-index", "--add", "--cacheinfo", "100644,"+blob+","+filepath.ToSlash(p))
				}
				if err != nil {
					return err
				}
			}
			return nil
		})
		if err == nil {
			recordHook("update-ref")
			out, uerr := exec.Command("git", "-C", root, "update-ref", br, c, h).CombinedOutput()
			if uerr == nil {
				return c, nil
			}
			err = errors.New(strings.Join(strings.Fields(string(out)), " "))
		}
		why = err.Error()
	}
	return "", fmt.Errorf("%s (%d tries)", why, recordTries)
}

// gitIdx runs git in root on a temporary index, stdin its input.
type gitIdx func(stdin string, args ...string) (string, error)

// commitTree is a commit of h's tree with stage's changes in it, parent h,
// by a temporary index (GIT_INDEX_FILE) read from h, so a unit's staged and
// unstaged work stays out of it.
func commitTree(root, gd, h, msg string, stage func(gitIdx) error) (string, error) {
	f, err := os.CreateTemp(gd, "taco-index-")
	if err != nil {
		return "", err
	}
	idx := f.Name()
	f.Close()
	os.Remove(idx) // read-tree writes a new index; an empty file is a bad one
	defer os.Remove(idx)
	g := func(stdin string, args ...string) (string, error) {
		c := exec.Command("git", append([]string{"-C", root}, args...)...)
		c.Env = append(os.Environ(), "GIT_INDEX_FILE="+idx)
		c.Stdin = strings.NewReader(stdin)
		var eb bytes.Buffer
		c.Stderr = &eb
		out, err := c.Output()
		if err != nil {
			return "", errors.New(strings.Join(strings.Fields(eb.String()), " "))
		}
		return strings.TrimSpace(string(out)), nil
	}
	if _, err := g("", "read-tree", h); err != nil {
		return "", err
	}
	if err := stage(g); err != nil {
		return "", err
	}
	tree, err := g("", "write-tree")
	if err != nil {
		return "", err
	}
	return g(msg, "commit-tree", tree, "-p", h)
}

// recChange is a record's change to one file, as idempotent edits: the
// unit's tick line, its phase's Refreshed: mark, and lines added, each up to
// the copies want names.
type recChange struct {
	unit, tick, phase, mark string
	add                     []string
	want                    map[string]int
}

// apply is text, the file at path, with c applied by its meaning: the
// unit's tick line set (found by the doc reader), the phase's Refresh: lines
// set to the mark, and each line added while text holds fewer copies than
// want (a records file's at its end, a doc's at the step log's place).
func (c recChange) apply(path, text string) string {
	ls := strings.Split(text, "\n")
	if c.tick != "" {
		if b := parsePlan(path, []byte(text)).find(c.unit); b != nil && b.tickAt >= 0 && b.tickAt < len(ls) {
			ls[b.tickAt] = c.tick
		}
	}
	if c.mark != "" {
		phase := ""
		for i, l := range ls {
			if p, ok := strings.CutPrefix(l, "### "); ok {
				phase = p
			} else if strings.HasPrefix(l, "## ") {
				phase = ""
			}
			if phase == c.phase && strings.HasPrefix(l, "Refresh:") {
				ls[i] = c.mark
			}
		}
	}
	jsonl := strings.HasSuffix(path, ".records.jsonl")
	for _, l := range c.add {
		for n := copies(strings.Join(ls, "\n"), l); n < c.want[l]; n++ {
			if jsonl {
				if ls[len(ls)-1] == "" {
					ls = ls[:len(ls)-1]
				}
				ls = append(ls, l, "")
				continue
			}
			var ok bool
			if ls, ok = addStepLog(ls, l); !ok {
				break
			}
		}
	}
	return strings.Join(ls, "\n")
}

// changeOf is Taco-Record commit c's change to path, read by its meaning
// from c and its parent: the tick line and Refreshed: mark of the unit its
// trailer names, and each other line it added, wanted as often as c holds it.
func changeOf(root, c, path string) recChange {
	tr := gitOut(root, "log", "-1", "--format=%(trailers:key=Taco-Record,valueonly)", c)
	unit, _, _ := strings.Cut(tr, "@")
	ch := recChange{unit: unit, want: map[string]int{}}
	before, _ := blobAt(root, c+"^", path)
	after, _ := blobAt(root, c, path)
	doc := !strings.HasSuffix(path, ".records.jsonl")
	if doc {
		da := parsePlan(abs(root, path), []byte(after))
		if b := da.find(unit); b != nil && b.tickAt >= 0 {
			ch.tick, ch.phase = strings.Split(after, "\n")[b.tickAt], b.phase
			if parsePlan(abs(root, path), []byte(before)).refresh[b.phase] && !da.refresh[b.phase] {
				phase := ""
				for _, l := range strings.Split(after, "\n") {
					if p, ok := strings.CutPrefix(l, "### "); ok {
						phase = p
					} else if strings.HasPrefix(l, "## ") {
						phase = ""
					}
					if phase == b.phase && strings.HasPrefix(l, "Refreshed:") && ch.mark == "" {
						ch.mark = l
					}
				}
			}
		}
	}
	left := map[string]int{}
	for _, l := range strings.Split(before, "\n") {
		left[l]++
	}
	for _, l := range strings.Split(after, "\n") {
		if left[l] > 0 {
			left[l]--
			continue
		}
		if l == "" || doc && (tickLine.MatchString(l) || strings.HasPrefix(l, "Refreshed:")) || ch.want[l] > 0 {
			continue
		}
		ch.add, ch.want[l] = append(ch.add, l), copies(after, l)
	}
	return ch
}

// restore brings path on disk, and its index entry, up to commit h: each
// Taco-Record commit since the newest commit that touched path without the
// trailer, oldest first, re-applied to the file by its meaning; the index
// entry set to h's blob only where it holds a version those commits knew,
// so a unit's own staged version stays staged. The record's tail calls it,
// and taco commit and exit before they read a record path a unit names.
func restore(root, h, path string) error {
	base := gitOut(root, "log", "-1", "--first-parent", "--format=%H", "--invert-grep", "--grep=^Taco-Record: ", h, "--", path)
	rng := h
	if base != "" {
		rng = base + ".." + h
	}
	cs := lines(gitOut(root, "rev-list", "--reverse", "--first-parent", rng, "--", path))
	if len(cs) == 0 {
		return nil
	}
	full := abs(root, path)
	raw, err := os.ReadFile(full)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	known := []string{""}
	if base != "" {
		known = []string{gitOut(root, "rev-parse", "-q", "--verify", base+":"+path)}
	}
	text := string(raw)
	for _, c := range cs {
		text = changeOf(root, c, path).apply(full, text)
		known = append(known, gitOut(root, "rev-parse", "-q", "--verify", c+":"+path))
	}
	if text != string(raw) {
		if err := renameWrite(full, text); err != nil {
			return err
		}
	}
	hb := gitOut(root, "rev-parse", "-q", "--verify", h+":"+path)
	why := ""
	for try := 0; try < recordTries; try++ {
		if try > 0 {
			time.Sleep(recordPause)
		}
		cur := ""
		if f := strings.Fields(gitOut(root, "ls-files", "-s", "--", path)); len(f) > 1 {
			cur = f[1]
		}
		if cur == hb || !slices.Contains(known, cur) {
			return nil
		}
		out, err := exec.Command("git", "-C", root, "update-index", "--add", "--cacheinfo", "100644,"+hb+","+filepath.ToSlash(path)).CombinedOutput()
		if err == nil {
			return nil
		}
		why = strings.Join(strings.Fields(string(out)), " ")
	}
	return fmt.Errorf("the index entry: %s (%d tries)", why, recordTries)
}

// blobAt is path's text in commit rev, and whether rev holds it.
func blobAt(root, rev, path string) (string, bool) {
	out, err := exec.Command("git", "-C", root, "cat-file", "blob", rev+":"+filepath.ToSlash(path)).Output()
	return string(out), err == nil
}

// copies is how many lines of text are l.
func copies(text, l string) int {
	n := 0
	for _, x := range strings.Split(text, "\n") {
		if x == l {
			n++
		}
	}
	return n
}

// shortSha is rev's short sha in root.
func shortSha(root, rev string) string { return gitOut(root, "rev-parse", "--short", rev) }

// nextName is the first unit next names for text, a version of the doc at
// path, else "none".
func nextName(root, path, text string) string {
	for _, l := range nextOf(root, parsePlan(path, []byte(text))) {
		if f := strings.Fields(l); len(f) > 1 && f[0] != "WAIT" {
			return strings.TrimSuffix(f[1], ":")
		}
	}
	return "none"
}

// renameWrite replaces p with text by a temporary file beside it and a
// rename, so a kill leaves the old file or the new.
func renameWrite(p, text string) error {
	tmp, err := os.CreateTemp(filepath.Dir(p), "."+filepath.Base(p)+".*")
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(text)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), p)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// stepHeading is a `##` to `####` heading; the step log is the last whose
// text holds "step log" in any case ("## 9. Step log", "### Step log").
var stepHeading, anyHeading = regexp.MustCompile(`^#{2,4} `), regexp.MustCompile(`^#{1,6}( |$)`)

// addStepLog is doc lines ls with line at the step log's end: the section
// under the last step-log heading read outside a code fence, up to the next
// heading outside one or the file's end, gets line after its last non-blank
// line, so after a wrapped entry's continuation and after a fence's closing
// line, never inside them; right after the heading when the section is
// empty. False when the doc has no step-log heading.
func addStepLog(ls []string, line string) ([]string, bool) {
	head, end, fence := -1, -1, ""
	for i, l := range ls {
		t := strings.TrimLeft(l, " ")
		if fence == "" && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")) {
			fence = t[:3]
		} else if fence != "" {
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
		} else if anyHeading.MatchString(l) {
			if head >= 0 && end < 0 {
				end = i
			}
			if stepHeading.MatchString(l) && strings.Contains(strings.ToLower(l), "step log") {
				head, end = i, -1
			}
		}
	}
	if head < 0 {
		return ls, false
	}
	if end < 0 {
		end = len(ls)
	}
	at := head
	for i := head + 1; i < end; i++ {
		if strings.TrimSpace(ls[i]) != "" {
			at = i
		}
	}
	return slices.Insert(ls, at+1, line), true
}

// readRecordsFile is the records file at path, one record per line; a line
// that is not a records line of a known v is an error naming its number. An
// absent file is os.ErrNotExist.
func readRecordsFile(path string) ([]recordLine, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := []recordLine{}
	for i, l := range strings.Split(string(b), "\n") {
		var r recordLine
		if l == "" {
			continue
		}
		if json.Unmarshal([]byte(l), &r) != nil || r.V != 1 {
			return nil, fmt.Errorf("line %d is not a records line", i+1)
		}
		out = append(out, r)
	}
	return out, nil
}

// recordsOf is the header's doc's records file and its records, or the exit
// code after a printed refusal.
func recordsOf(e *env, name string) (string, []recordLine, int) {
	root := projectRoot(e, false)
	if root == "" {
		return "", nil, usage(e, name, "no "+projectJSON+" above "+e.cwd)
	}
	hd, _ := header(root)
	if hd["doc"] == "" {
		return "", nil, usage(e, name, "no doc= in the header of work/scratch/executive.md")
	}
	f := recordsFile(hd["doc"])
	rs, err := readRecordsFile(abs(root, f))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(e.stdout, "FAIL %s: %s\n", f, err)
		return f, nil, exitFail
	}
	return f, rs, -1
}

// cmdLog is taco log <unit>: each record of unit, oldest first, its line,
// its YAML whole and one line per subagent its session's taco log saw stop.
func cmdLog(e *env, args []string) int {
	pos, code, stop := parse(e, "log", flag.NewFlagSet("log", flag.ContinueOnError), args, 1, 1)
	if stop {
		return code
	}
	f, rs, code := recordsOf(e, "log")
	if code >= 0 {
		return code
	}
	n := 0
	for _, r := range rs {
		if r.Unit != pos[0] {
			continue
		}
		n++
		repo := ""
		if r.Repo != "" {
			repo = " repo=" + r.Repo
		}
		fmt.Fprintf(e.stdout, "%s %s at=%s sha=%s%s run=%s evidence=%s\n", r.Unit, or(r.Verdict), r.At, r.Sha, repo, r.Run, strings.Join(r.Evidence, ","))
		if y := strings.TrimRight(r.YAML, "\n"); y != "" {
			fmt.Fprintln(e.stdout, y)
		}
		if r.Session == "" {
			continue
		}
		// A child-only unit's log is under its child's folder name.
		b, _ := os.ReadFile(logPath(e, cmp.Or(r.Repo, projectRoot(e, false)), r.Session))
		for _, l := range lines(string(b)) {
			var s struct{ Kind, Event, Atype, Aid, T string }
			if json.Unmarshal([]byte(l), &s) == nil && s.Kind == "event" && s.Event == "SubagentStop" {
				fmt.Fprintf(e.stdout, "subagent %s %s %s\n", s.Atype, s.Aid, s.T)
			}
		}
	}
	if n == 0 {
		fmt.Fprintf(e.stdout, "no record of %s in %s\n", pos[0], f)
		return exitFail
	}
	return exitOK
}

// cmdFindings is taco findings [<unit>]: every finding of every record (or
// of unit's), in file order, then the count line.
func cmdFindings(e *env, args []string) int {
	pos, code, stop := parse(e, "findings", flag.NewFlagSet("findings", flag.ContinueOnError), args, 0, 1)
	if stop {
		return code
	}
	f, rs, code := recordsOf(e, "findings")
	if code >= 0 {
		return code
	}
	k, m := 0, 0
	for _, r := range rs {
		if len(pos) > 0 && r.Unit != pos[0] {
			continue
		}
		m++
		for i, x := range r.Findings {
			k++
			fmt.Fprintf(e.stdout, "%s#%d · route %d · %s\n", r.Unit, i+1, x.Route, x.What)
		}
	}
	if rs == nil {
		fmt.Fprintf(e.stdout, "0 finding(s) in 0 record(s) (no %s)\n", f)
		return exitOK
	}
	fmt.Fprintf(e.stdout, "%d finding(s) in %d record(s)\n", k, m)
	return exitOK
}
