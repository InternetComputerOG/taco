package main

// taco record (coord-design §4; audit rows C53, C90, P33, P44, P45, P49,
// P53): a cleared unit's tick, its done line, base= at a review point, a
// finished phase's Refresh: mark, the doc committed and pushed. The ledger is
// not touched per unit (§8 row 14).

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	// evidence ids (P44, P45): a board run id, a decision id, a commit sha.
	evidenceID = regexp.MustCompile(`\d{8}T\d{6}Z-\d+-[0-9a-f]{12}|D-\d{4}-\d{2}-\d{2}-[a-z0-9-]*[a-z0-9]|\b[0-9a-f]{7,40}\b`)
	runIDRE    = regexp.MustCompile(`^\d{8}T\d{6}Z-\d+-[0-9a-f]{12}$`)
	shaRE      = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
)

// evidenceIDs is the distinct evidence ids in src, an all-digit or
// all-letter hex word not being a sha (a date, a count, a word) unless it
// names one of own, the unit's commits (F82); wait checks a GREEN has one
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

func cmdRecord(e *env, args []string) int {
	fs := flag.NewFlagSet("record", flag.ContinueOnError)
	evid := fs.String("evidence", "", "`<ids>`: the tick's ids, in place of those read from work/scratch/yaml-<unit>.md")
	logF := fs.String("log", "", "`<text>`: appended to the done line (a session's, after a judged exit)")
	outF := fs.String("outside", "", "`<paths>`: exit's outside=, carried into the done line")
	pos, code, stop := parse(e, "record", fs, args, 1, 1)
	if stop {
		return code
	}
	unit := pos[0]
	bad := func(m string) int { return usage(e, "record", m) }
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
	if u := unitLine(root, unit); u != nil && agentStatus(e, u[1]) == "gone" {
		dropUnitLine(root, unit) // F14: ended by hand, without exit --end
	}
	if u := liveInCwd(e, root, filepath.Base(root)); u != "" {
		if u != unit && unitLine(root, unit) == nil {
			// F56: an exited unit refused here stays pending, so wait retries
			// the record and never spawns it again (F32); one that never ran
			// (no yaml, no --evidence) leaves no pending file (F64).
			if *evid == "" && !exists(filepath.Join(root, "work", "scratch", "yaml-"+unit+".md")) {
				return bad("unit " + u + " is live in this checkout's cwd, and " + unit + " has no work/scratch/yaml-" + unit + ".md and no --evidence: nothing to record")
			}
			os.WriteFile(filepath.Join(root, "work", "scratch", "record-"+unit+".args"), []byte(strings.Join(args, "\n")+"\n"), 0o644)
			return bad("unit " + u + " is live in this checkout's cwd: taco wait records " + unit + " after its exit")
		}
		return bad("unit " + u + " is live in this checkout's cwd: record after its exit")
	}
	d, err := readPlan(abs(root, doc))
	if err != nil {
		return bad("no doc at " + doc)
	}
	b := d.find(unit)
	if b != nil && !b.unit() {
		return bad(unit + " is the executive's row: tick it by hand in the close-out commit (ends.md §3; in a loop, loops.md §5)")
	}
	if b == nil {
		return bad(unit + " is not a unit block of " + doc)
	}
	if b.ticked {
		return bad(unit + " is already ticked in " + doc)
	}
	y, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "yaml-"+unit+".md"))
	src := *evid
	if src == "" {
		if len(y) == 0 {
			return bad("no work/scratch/yaml-" + unit + ".md (the Stop gate saves it) and no --evidence")
		}
		src = yamlKey(string(y), "checks") + " " + yamlKey(string(y), "resolved")
	}
	// The unit's commits (F102: in its own repo, a child unit's in the child).
	repo, inRepo := root, ""
	if _, kid := unitRepos(root, b); kid != "" {
		repo, inRepo = abs(root, kid), " in "+filepath.Base(kid)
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
	// F82: each of them is in the row, cited or not, whatever its digits.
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

	raw, _ := os.ReadFile(abs(root, doc))
	ls := strings.Split(string(raw), "\n")
	date := time.Now().UTC().Format("2006-01-02")
	// The tick (P44), ids only (P45).
	in, ticked := false, false
	for i, l := range ls {
		if strings.HasPrefix(l, "#### ") {
			in = strings.HasPrefix(l, "#### "+unit+" ")
			continue
		}
		if in && strings.HasPrefix(l, "- [ ] ") {
			ls[i], ticked = "- [x] `evidence:` "+strings.Join(ids, " · "), true
			break
		}
	}
	if !ticked {
		return bad("no \"- [ ]\" tick line in the \"#### " + unit + " \" block of " + doc)
	}
	// The phase's Refresh: mark, once every block of it is ticked (P33).
	if d.refresh[b.phase] {
		all := true
		for _, o := range d.blocks {
			all = all && (o.phase != b.phase || o.ticked || o.id == unit || o.nb)
		}
		phase := ""
		for i, l := range ls {
			if p, ok := strings.CutPrefix(l, "### "); ok {
				phase = p
			} else if strings.HasPrefix(l, "## ") {
				phase = ""
			}
			if all && phase == b.phase && strings.HasPrefix(l, "Refresh:") {
				ls[i] = "Refreshed: " + date
			}
		}
	}
	// The done line after the last step-log line (P49, P53): the unit's words.
	done := fmt.Sprintf("- %s · %s · done at %s%s", date, unit, or(sha), inRepo)
	if len(runs) > 0 {
		done += "; run=" + runs[0]
	}
	if r := yamlKey(string(y), "resolved"); r != "" && *evid == "" {
		done += "; resolved: " + r
	}
	if *outF != "" {
		done += "; outside=" + *outF
	}
	if *logF != "" {
		done += "; " + *logF
	}
	ls, ok := addStepLog(ls, done)
	if !ok {
		return bad("no Step log section in " + doc)
	}
	if err := os.WriteFile(abs(root, doc), []byte(strings.Join(ls, "\n")), 0o644); err != nil {
		fmt.Fprintf(e.stdout, "FAIL write: %s\n", err)
		return exitFail
	}
	clearedUnit(root, d, unit, b.phase) // with the tick, which no retry writes again

	nxt := "none"
	if nl, _ := nextUnits(root, doc); len(nl) > 0 {
		for _, l := range nl {
			if f := strings.Fields(l); len(f) > 1 && f[0] != "WAIT" {
				nxt = strings.TrimSuffix(f[1], ":")
				break
			}
		}
	}
	msg := fmt.Sprintf("Step log: %s done at %s%s; %s next", unit, or(sha), inRepo, nxt)
	if out, err := exec.Command("git", "-C", root, "commit", "-q", "-m", msg, "--", doc).CombinedOutput(); err != nil {
		fmt.Fprintf(e.stdout, "FAIL commit: %s\n", strings.Join(strings.Fields(string(out)), " "))
		return exitFail
	}
	head := gitOut(root, "rev-parse", "--short", "HEAD")
	br := gitOut(root, "rev-parse", "--abbrev-ref", "HEAD")
	if out, err := exec.Command("git", "-C", root, "push", "-q", "origin", br).CombinedOutput(); err != nil {
		fmt.Fprintf(e.stdout, "FAIL push: committed %s, not pushed: %s\n", head, strings.Join(strings.Fields(string(out)), " "))
		return exitFail
	}
	if b.review || b.skill == "/settle" {
		setHeader(root, baseKey(root, repo), or(sha))
	}
	setHeader(root, "progress", now())
	// F91: a later run's unit of the same id never finds this YAML.
	os.Remove(filepath.Join(root, "work", "scratch", "yaml-"+unit+".md"))
	fmt.Fprintf(e.stdout, "OK record %s commit=%s next=%s\n", unit, head, nxt)
	return exitOK
}

// addStepLog is doc lines ls with line after the last step-log line; false
// when there is no Step log section.
func addStepLog(ls []string, line string) ([]string, bool) {
	at, sect := -1, false
	for i, l := range ls {
		if strings.HasPrefix(l, "## ") {
			sect = strings.Contains(strings.ToLower(l), "step log") // "## 9. Step log", "## Status and step log" (F17)
			if sect && at < 0 {
				at = i
			}
			continue
		}
		if sect && strings.HasPrefix(l, "- ") {
			at = i
		}
	}
	if at < 0 {
		return ls, false
	}
	return slices.Insert(ls, at+1, line), true
}
