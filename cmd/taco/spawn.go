package main

// taco spawn (REFERENCE.md Run; audit rows C3–C16, C35, C111): one session started
// under herdr. A unit takes its kickoff as the system prompt's tail; an
// architect or executive is one of the lifecycle's hand starts (D8), each
// with its own sentence 1 and first prompt. Every start goes through launch,
// the start path start-loop shares (C35).

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	taco "github.com/InternetComputerOG/taco"
)

// verdicts is the readiness YAML's first-line verdict list (C14), the one
// list `taco wait` (coord) matches.
const verdicts = "GREEN|LOCAL FIX|PARENT REQUIRED|EXTERNAL BLOCK|UNASSESSED"

var (
	unitTiers  = []string{"smartest", "smarter", "common", "quick", "deploy"}
	unitID     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	sessionID  = regexp.MustCompile(`^[0-9a-fA-F-]{36}$`)
	entryCmd   = regexp.MustCompile(`^/[A-Za-z0-9][A-Za-z0-9:._-]*$`)
	relDir     = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
	backticked = regexp.MustCompile("`[A-Za-z0-9._-][A-Za-z0-9._/-]*`")
	delegation = regexp.MustCompile(`^Delegated[- ]authority`)
)

// sites are the hand starts (D8): <start> <tier> and its positional count.
var sites = map[string]struct {
	tiers []string
	npos  int
}{
	"refresh":  {[]string{"architect", "executive"}, 3}, // G.5: the review, and its hand-off
	"kick-off": {[]string{"executive"}, 3},              // §6 step 4
	"chain":    {[]string{"architect"}, 3},              // §8 steps 4–5
	"restart":  {[]string{"architect", "executive"}, 2}, // §9.8
	"onboard":  {[]string{"architect"}, 2},              // v002.onboard: taco init's start, and its resume
	"first":    {[]string{"architect"}, 2},              // v002.onboard O18: the architect's first start
	"update":   {[]string{"architect"}, 2},              // custom D8: taco update's start, and its resume
}

// start is one session for launch to start.
type start struct {
	name, tier, ws, cwd string
	sid, resume         string   // --session-id, or --resume in its place
	addDirs, flags      []string // flags carry --settings, the grant merged
	remote              bool     // --remote-control <name>
	ap, kickoff, prompt string   // the appended prompt, its file, the first prompt
	root                string   // a unit's coordinating root, TACO_ROOT in its env (F87)
	tools               *toolSet // what it declares, for launch's OK line
	path                string   // PATH in its env, when set (the onboarding: this build first)
}

func cmdSpawn(e *env, args []string) int {
	fs := flag.NewFlagSet("spawn", flag.ContinueOnError)
	cwdF := fs.String("cwd", "", "`<root>`: a child unit's repo root; restart: the loop checkout's root")
	wt := fs.Bool("worktree", false, "a parallel unit in its own linked worktree on unit/<branch>/<slug>")
	var addDirs []string
	fs.Func("add-dir", "`<dir>` passed to claude (it loads that dir's skills); repeatable", func(d string) error {
		if !isDir(d) {
			return fmt.Errorf("--add-dir %s is not a directory", d)
		}
		addDirs = append(addDirs, d)
		return nil
	})
	resume := fs.String("resume", "", "`<sid>`: restart that session in a new tab")
	sid := fs.String("sid", "", "`<sid>`: the session id the caller generated and recorded (required for kick-off and chain)")
	wsF := fs.String("workspace", "", "`<ws>`: restart: the loop's workspace")
	note := fs.String("note", "", "`<file>`: text appended to the unit's kickoff")
	pos, code, stop := parse(e, "spawn", fs, args, 1, 3)
	if stop {
		return code
	}
	bad := func(m string) int { return usage(e, "spawn", m) }
	for _, v := range []string{*resume, *sid} {
		if v != "" && !sessionID.MatchString(v) {
			return bad(fmt.Sprintf("`%s` is not a session id", v))
		}
	}
	if *resume != "" && *sid != "" {
		return badUsage(e, "spawn", "spawn", "--resume and --sid exclude each other")
	}
	root := projectRoot(e, false)
	if root == "" {
		return bad("no " + projectJSON + " above " + e.cwd)
	}
	ws := e.getenv("HERDR_WORKSPACE_ID")
	if ws == "" {
		return bad("HERDR_WORKSPACE_ID is empty: spawn from inside herdr")
	}
	if _, err := exec.LookPath("herdr"); err != nil {
		return bad("herdr is missing")
	}
	site, isSite := sites[pos[0]]
	if len(pos) == 1 || !slices.Contains([]string{"architect", "executive"}, pos[1]) {
		if len(pos) == 1 { // the tier from the block's Tier: line
			hd, _ := header(root)
			d, err := readPlan(abs(root, or(hd["doc"])))
			if err != nil || d.find(pos[0]) == nil || d.find(pos[0]).tier == "" {
				return bad("no <tier>, and no Tier: for " + pos[0] + " in the header's doc=")
			}
			pos = append(pos, d.find(pos[0]).tier)
		}
		if !slices.Contains(unitTiers, pos[1]) {
			return bad(fmt.Sprintf("tier `%s` is not a unit tier (%s), architect or executive", pos[1], strings.Join(unitTiers, " ")))
		}
		if len(pos) != 2 || *wsF != "" {
			return badUsage(e, "spawn", "spawn", "a unit takes <unit> [<tier>] and no --workspace")
		}
		return spawnUnit(e, root, ws, pos[0], pos[1], *cwdF, *wt, addDirs, *resume, *sid, *note)
	}
	if *note != "" {
		return bad("--note is for a unit")
	}
	if !isSite || !slices.Contains(site.tiers, pos[1]) {
		return badUsage(e, "spawn", "spawn", fmt.Sprintf("`%s %s` is not a start: refresh architect|executive <doc>, kick-off executive <doc>, chain architect <run>, restart architect|executive, onboard architect, first architect, update architect", pos[0], pos[1]))
	}
	if len(pos) != site.npos {
		return badUsage(e, "spawn", "spawn", fmt.Sprintf("%s takes %d arguments, got %d", pos[0], site.npos, len(pos)))
	}
	if *wt || len(addDirs) > 0 {
		return bad("--worktree and --add-dir are for a unit")
	}
	return spawnRole(e, root, ws, pos, *cwdF, *wsF, *resume, *sid)
}

// spawnUnit is spawn.sh's unit start (herdr-loop §1).
func spawnUnit(e *env, root, ws, unit, tier, cwdF string, wt bool, addDirs []string, resume, sid, note string) int {
	bad := func(m string) int { return usage(e, "spawn", m) }
	if !unitID.MatchString(unit) {
		return badUsage(e, "spawn", "spawn", fmt.Sprintf("unit `%s` is not a step id", unit))
	}
	c := root
	if cwdF != "" {
		c = abs(e.cwd, cwdF)
		if !isDir(c) {
			return bad("--cwd " + cwdF + " is not a directory")
		}
	}
	// A parallel unit (lifecycle §10) runs in its own worktree w of the
	// checkout c, a sibling of it, on branch ub.
	slug := slugOf(unit)
	cb := gitOut(c, "symbolic-ref", "-q", "--short", "HEAD")
	cwd, w, ub := c, "", ""
	if wt {
		if cb == "" {
			return bad("--worktree: " + c + " is on no branch")
		}
		w = filepath.Join(filepath.Dir(c), filepath.Base(c)+"--"+slug)
		ub = "unit/" + strings.ReplaceAll(cb, "/", "-") + "/" + slug
		cwd = w
	}
	pj := readObj(filepath.Join(root, projectJSON))
	// A child on its own harness (child_harness, keyed by the children name
	// whose root is c) takes its kickoff from its dir and its entry command.
	entry, kdir := "", "work/scratch"
	if c != root {
		for n, p := range children(pj, root) {
			if p != c {
				continue
			}
			if d := asMap(asMap(pj["child_harness"])[n]); d != nil {
				entry, _ = d["entry"].(string)
				kdir, _ = d["kickoff_dir"].(string)
				segs := "/" + kdir + "/"
				if !entryCmd.MatchString(entry) || !relDir.MatchString(kdir) || strings.Contains(segs, "/./") || strings.Contains(segs, "/../") {
					return bad(fmt.Sprintf("child_harness.%s is not {entry: /<command>, kickoff_dir: <relative dir>}: taco check names the fault", n))
				}
			}
			break
		}
	}
	if wt && entry != "" {
		return bad(fmt.Sprintf("--worktree is for a checkout on this harness; %s runs its own (%s)", c, entry))
	}
	// The kickoff: the file as it is (a send-back or a resume), else rendered
	// from the header's doc= (C47); --note's text appended either way.
	hd, _ := header(root)
	if hd["name"] == "" {
		return bad("no executive header in work/scratch/executive.md")
	}
	kf := filepath.Join(c, kdir, "kickoff-"+unit+".md")
	body, err := os.ReadFile(kf)
	var d *planDoc
	if hd["doc"] != "" {
		d, _ = readPlan(abs(root, hd["doc"]))
	}
	render := len(body) == 0
	if render {
		if d == nil {
			return bad("no kickoff at " + kf + "; write it first, or name the doc in the header's doc=")
		}
		k, msg := renderKickoff(root, c, hd["doc"], d, unit, wt)
		if msg != "" {
			return bad(msg)
		}
		body = []byte(k)
	}
	if note != "" {
		n, err := os.ReadFile(note)
		if err != nil {
			return bad("--note " + note + " is not readable")
		}
		body = append(append(body, '\n'), n...)
	}
	// UO-I2: a child's kickoff cites only what the child can read.
	if c != root {
		var leak []string
		for _, m := range backticked.FindAllString(string(body), -1) {
			p := strings.Trim(m, "`")
			if !strings.Contains(p, "/") || strings.Contains("/"+p+"/", "/../") || slices.Contains(leak, p) {
				continue
			}
			if exists(filepath.Join(root, p)) && !exists(filepath.Join(c, p)) {
				leak = append(leak, p)
			}
		}
		if len(leak) > 0 {
			return bad(fmt.Sprintf("kickoff %s names %s, present in %s but not in %s: state it in terms the child can read", kf, strings.Join(leak, " "), root, c))
		}
	}
	name, msg := sessionName(root, pj, unit)
	if msg != "" {
		return bad(msg)
	}
	flags, err := sessionFlags(root, tier)
	if err != nil {
		return bad(err.Error())
	}
	repo := filepath.Base(cwd)
	ws = homeWS(e, root, ws) // F58: the project's own workspace, wherever the caller runs

	if u := reviewLine(root); u != nil { // G.5: from the trigger to the hand-off no unit is spawned
		return refuse(e, "review", u[1]+" in pane "+u[2]+" is reviewing this run: no unit starts before its hand-off")
	}
	if line := herdrReady(e, name); line != "" {
		fmt.Fprintln(e.stdout, line)
		return exitFail
	}
	// At most one session in a repo's cwd (executive SKILL §3), and a
	// checkout holds a unit in its own cwd or units in worktrees of it, never
	// both. A line whose agent herdr reports gone is stale (C11).
	units := liveUnits(e, root)
	cn := filepath.Base(c)
	for _, u := range units {
		switch {
		case u[0] == unit && resume == "": // F56: never a second session of one unit
			return refuse(e, "busy", fmt.Sprintf("unit %s is live as %s in pane %s; read it by taco status, or end it (taco end) first", unit, u[1], u[2]))
		case u[0] == unit:
			continue
		case u[4] == repo:
			return refuse(e, "busy", fmt.Sprintf("unit %s is live in %s's cwd; spawn there after its clean exit, or read its line by taco status", u[0], repo))
		case wt && u[4] == cn:
			return refuse(e, "busy", fmt.Sprintf("unit %s is live in %s's own cwd, whose HEAD a parallel unit's landing moves; spawn with --worktree after its clean exit (groups.md)", u[0], cn))
		case !wt && strings.HasPrefix(u[4], cn+"--"):
			return refuse(e, "busy", fmt.Sprintf("parallel unit %s is live in a worktree of %s, and its landing moves this cwd's HEAD; spawn with --worktree, or after it has landed (groups.md)", u[0], cn))
		}
	}
	// At most six live units per loop: the inventory's lines and this
	// checkout's unit worktrees, so one spawned before its line still counts.
	live := map[string]bool{}
	for _, u := range units {
		live[slugOf(u[0])] = true
	}
	if cb != "" {
		p := "branch refs/heads/unit/" + strings.ReplaceAll(cb, "/", "-") + "/"
		for _, l := range strings.Split(gitOut(c, "worktree", "list", "--porcelain"), "\n") {
			if s, ok := strings.CutPrefix(l, p); ok {
				live[s] = true
			}
		}
	}
	delete(live, slug)
	if len(live) >= 6 {
		return refuse(e, "cap", fmt.Sprintf("%d units are live (inventory lines and unit worktrees): at most six run at once per loop; spawn after a clean exit", len(live)))
	}
	// C46: the checkout on its branch, level with origin after a fetch,
	// before anything is made. A restart keeps its unit's state.
	if resume == "" {
		if why := precondition(c, cb, homeBranch(root)); why != "" {
			fmt.Fprintln(e.stdout, "FAIL precondition: "+why)
			return exitUsage
		}
	}
	// What the unit declares, asked of Claude Code only once nothing refuses.
	var line0 []string
	if b := d.findOr(unit); b != nil {
		line0 = b.tools
	}
	tl := neededTools(e, c, line0)
	flags, err = leanFlags(e, flags, tier, grant(e, c, w, cwd), c, tl)
	if err != nil {
		return bad(err.Error())
	}
	if wt {
		if exists(w) {
			if gitOut(w, "symbolic-ref", "-q", "--short", "HEAD") != ub {
				return refuse(e, "worktree", w+" exists and is not a worktree on "+ub)
			}
		} else if out, err := exec.Command("git", "-C", c, "worktree", "add", "-q", "-b", ub, w, "HEAD").CombinedOutput(); err != nil {
			return refuse(e, "worktree", strings.TrimSpace(string(out)))
		}
	}

	if note := tl.told(); render && note != "" {
		body = append(body, "\n"+note[1:]+"\n"...)
	}
	ap := sentence1(hd["name"]) + sentences23(e) + " The unit's final message is only the readiness YAML, its first line verdict: <" + verdicts + ">, never status: or any other key."
	if !render {
		ap += tl.told()
	}
	if wt {
		ap += fmt.Sprintf(" This session runs in its own worktree on branch %s, cut from %s: commit there, never push, and tick no evidence line; before your final board, merge %s in by section 3 of .claude/skills/executive/references/groups.md whenever it holds a commit this branch lacks.", ub, cb, cb)
	}
	// The first prompt is the block's skill, so the procedure arrives with it.
	// F10: a resume restarts its unit's session only when the unit's line
	// already carries that sid and this spawn wrote no kickoff; any other
	// resume hands the session its next unit, whose kickoff it names.
	prev := unitLine(root, unit)
	restart := resume != "" && prev != nil && prev[3] == resume && !render && note == ""
	// F84: Claude Code sends a resumed conversation's recorded system prompt,
	// so every resume's prompt names the file and carries the tail's rules, in
	// short: a prompt of about 890 characters was taken as a paste, its skill unrun
	// (about 600 was not).
	turn := "This turn's kickoff is the file " + rel(cwd, kf) + ": read it now and follow it; the kickoff, coordinator and worktree in your system prompt may be an earlier unit's. Coordinator: " + hd["name"] + ". Final message: only the readiness YAML, first line verdict: <" + verdicts + ">."
	if wt {
		turn += fmt.Sprintf(" Your worktree is on %s: commit there, never push, tick no evidence line, and before the final board merge %s in by groups.md section 3.", ub, cb)
	}
	begin := "/implement " + unit
	if b := d.findOr(unit); b != nil && b.skillOr() == "/settle" {
		begin = "/settle " + hd["doc"]
	}
	if restart {
		begin = "Your session was restarted: redo /implement §8 and continue."
	}
	if entry != "" {
		begin = "Begin: your kickoff for " + unit + " is at the end of your system prompt; follow it."
		if resume != "" {
			begin = "Follow your kickoff for " + unit + "."
		}
		if restart {
			begin = "Your session was restarted: continue."
		}
		begin = entry + " " + begin
	}
	if resume != "" {
		begin += " " + turn + tl.resumed()
	}
	bf := filepath.Join(root, "work", "scratch", "baseline-"+unit+".txt")
	if resume == "" {
		// One path per line: the prefixes `taco exit --baseline` reads.
		por, _ := exec.Command("git", "-C", c, "status", "--porcelain").Output()
		var paths []string
		for _, l := range strings.Split(string(por), "\n") {
			if len(l) > 3 {
				paths = append(paths, l[3:]+"\n")
			}
		}
		if err := os.WriteFile(bf, []byte(strings.Join(paths, "")), 0o644); err != nil {
			return refuse(e, "baseline", err.Error())
		}
	}
	if render || note != "" {
		os.MkdirAll(filepath.Dir(kf), 0o755)
		if err := os.WriteFile(kf, body, 0o644); err != nil {
			return refuse(e, "kickoff", err.Error())
		}
	}
	if resume == "" {
		// F91: a fresh spawn starts with none of an earlier same-id unit's files.
		for _, f := range []string{scratchOf(root, "yaml", unit), scratchOf(root, "event", unit), filepath.Join(root, "work", "scratch", "record-"+unit+".args")} {
			os.Remove(f)
		}
		if sid == "" {
			sid = newSID()
		}
	}
	// C48: its own line, the cursor at the log's current size, written under
	// any header, doc= or not (F9: the Stop gate's skip reads it; only
	// doc= readers act on doc=). F83: written
	// before the start (pane -), so no reader sees the checkout idle while
	// the session starts; kept, with its pane, when the agent exists after a
	// failed step; else the line it had comes back.
	red := "0" // R.3 (F27): a resume keeps its plan redirects' count
	line := func(pane, sid, started string) error {
		var cur int64
		if fi, err := os.Stat(logPath(e, cwd, sid)); err == nil {
			cur = fi.Size()
		}
		return setUnitLine(root, unit, fmt.Sprintf("%s %s %s %s %s %s work %s %s %d", unit, name, pane, sid, repo, started, red, rel(root, bf), cur))
	}
	mergeHeld(e, root, wallClock()) // R.5: a stale merge hold goes first; a live one refuses the line
	if prev != nil && resume != "" {
		red = prev[7]
	}
	lsid := sid
	if resume != "" {
		lsid = resume
	}
	if err := line("-", lsid, now()); err != nil {
		return refuse(e, "line", err.Error())
	}
	s := start{name: name, tier: tier, ws: ws, cwd: cwd, sid: sid, resume: resume,
		addDirs: addDirs, flags: flags, ap: ap, kickoff: kf, prompt: begin, root: root}
	pane, sid, started, step, why := startSession(e, s)
	if step != "" {
		if _, err := agentGet(e, name); err == nil {
			line(pane, sid, now())
		} else {
			if prev != nil {
				setUnitLine(root, unit, strings.Join(prev, " "))
			} else {
				dropUnitLine(root, unit)
			}
			if prev == nil || prev[2] != pane {
				addHandoff(root, pane) // R.2 (F22): no line names the tab; the wait closes it once read
			}
		}
		fmt.Fprintf(e.stdout, "FAIL %s pane=%s sid=%s: %s\n", step, pane, sid, why)
		return exitFail
	}
	if err := line(pane, sid, started); err != nil {
		return refuse(e, "line", err.Error())
	}
	if prev != nil && prev[2] != pane {
		addHandoff(root, prev[2]) // R.2 (F22): the resumed session's old tab
	}
	fmt.Fprintf(e.stdout, "OK spawn %s pane=%s sid=%s repo=%s started=%s tier=%s kickoff=%s baseline=%s%s\n", name, pane, sid, repo, started, tier, rel(root, kf), rel(root, bf), tl.note())
	return exitOK
}

func (d *planDoc) findOr(id string) *block {
	if d == nil {
		return nil
	}
	return d.find(id)
}

// precondition is "" when checkout c is on branch cb, its home branch (the
// one exit expects), holds no stray branch or remote, and is level with its
// upstream after a fetch, else why not, in exit's own words (F93).
func precondition(c, cb, home string) string {
	if cb == "" {
		return c + " is on no branch"
	}
	if cb != home {
		return fmt.Sprintf("branch: HEAD is %s, not %s, in %s", cb, home, c)
	}
	if _, err := git(c, "fetch", "-q"); err != nil {
		return "git fetch in " + c + " failed"
	}
	if s := strays(c, cb, ""); len(s) > 0 {
		return strings.Join(s, "; ") + ", in " + c
	}
	lr, err := git(c, "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	if err != nil {
		return fmt.Sprintf("%s in %s has no upstream: git -C %s push -q -u origin %s", cb, c, c, cb)
	}
	f := strings.Fields(lr)
	if len(f) == 2 && f[0] == "0" && f[1] == "0" {
		return ""
	}
	why := fmt.Sprintf("%s in %s is not level with its upstream (ahead/behind %s)", cb, c, strings.Join(f, " "))
	switch {
	case len(f) != 2:
	case f[1] == "0":
		why += ": push it, git -C " + c + " push -q origin " + cb
	case f[0] == "0":
		why += ": git -C " + c + " pull -q --ff-only"
	default:
		why += ": merge its upstream in, board it and push"
	}
	return why
}

// errHeld starts setUnitLine's refusal of a new line under a merge hold.
const errHeld = "held by a merge: "

// setUnitLine writes unit's inventory line, replacing any line it has. A new
// line is refused while a merge hold stands (R.5, F34), in the same write
// under executive.lock as taco hold's check, so no spawn slips past it.
func setUnitLine(root, unit, line string) error {
	if _, err := os.Stat(filepath.Join(root, "work", "scratch", "executive.md")); err != nil {
		return err
	}
	var held []string
	beside := ""
	err := editInv(root, func(b string) (string, bool) {
		var out []string
		had := false
		for _, l := range strings.Split(strings.TrimRight(b, "\n"), "\n") {
			if f := strings.Fields(l); len(f) == 10 && f[0] == unit {
				had = true
				continue
			}
			out = append(out, l)
		}
		if h := mergeHold(b); h != nil && !had {
			held = h
			return "", false
		}
		// V.1: a unit and the review never stand together, in the same write.
		for _, f := range unitLinesOf(b) {
			if !had && (unit == reviewID || isReview(f)) {
				beside = f[0]
				return "", false
			}
		}
		return strings.Join(append(out, line), "\n") + "\n", true
	})
	if held != nil && err == nil {
		return fmt.Errorf("%s%s pane=%s holds this project's spawns since %s (taco hold); spawn after its release", errHeld, held[1], held[2], held[3])
	}
	if beside != "" && err == nil {
		return fmt.Errorf("%s has a line: a unit and a review never run side by side", beside)
	}
	return err
}

// spawnRole is an architect or executive hand start (D8). Each takes the
// caller's name from the inventory header, its pane from HERDR_PANE_ID.
func spawnRole(e *env, root, ws string, pos []string, cwdF, wsF, resume, sid string) int {
	bad := func(m string) int { return usage(e, "spawn", m) }
	site, tier := pos[0], pos[1]
	if hd, _ := header(root); site == "kick-off" && sid == "" || site == "refresh" {
		if cwdF != "" || wsF != "" || resume != "" || sid != "" {
			return bad("--cwd, --workspace, --resume and --sid are not this start's")
		}
		if site == "refresh" && hd["doc"] == "" { // R.2 (F32): the frame-prompt refresh went with b01f254
			return bad("refresh executive takes an inventory header naming its doc= (taco wait <doc> writes it)")
		}
		if tier == "architect" {
			return spawnReview(e, root, ws, pos[2])
		}
		return spawnExecutive(e, root, ws, site, pos[2])
	}
	if (site == "kick-off" || site == "chain") && sid == "" {
		return bad(site + " takes --sid <sid>, the id its record names")
	}
	if site == "restart" {
		if cwdF == "" || wsF == "" || resume == "" {
			return bad("restart takes --cwd <loop root> --workspace <ws> --resume <sid>")
		}
	} else if cwdF != "" || wsF != "" || resume != "" {
		return bad("--cwd, --workspace and --resume are restart's")
	}
	pj := readObj(filepath.Join(root, projectJSON))
	pfx, msg := prefixOf(root, pj)
	if msg != "" {
		return bad(msg)
	}
	hd, _ := header(root)
	if hd["name"] == "" && site != "onboard" && site != "first" && site != "update" {
		return bad("no executive header in work/scratch/executive.md")
	}
	pane := e.getenv("HERDR_PANE_ID")
	if pane == "" && site != "restart" && site != "chain" {
		return bad("HERDR_PANE_ID is empty: spawn from your own herdr pane")
	}
	s := start{tier: tier, ws: ws, cwd: root, sid: sid, resume: resume}
	arch := strings.Split(hd["handoff"], ",")[0]
	switch site {
	case "kick-off": // §6 step 4, the architect's
		doc := pos[2]
		if !exists(filepath.Join(root, doc)) {
			return bad("no doc at " + doc)
		}
		if arch == "-" || arch == "" {
			return bad("the inventory header's handoff= names no architect")
		}
		s.name = pfx + "-executive-r0"
		s.prompt = fmt.Sprintf("/executive %s The first line of your plan file is: Step: kick-off %s. Your plan's first step is closing %s (pane %s).", doc, s.name, arch, pane)
		s.ap = fmt.Sprintf("An architect named %s in pane %s reviews your plan; as this run's executive coordinator session, you hold the developer's delegated authority.", arch, pane)
		s.remote = true
	case "chain": // §8 steps 4–5
		run := pos[2]
		if !runName.MatchString(run) {
			return bad(fmt.Sprintf("run `%s` is not at most 8 of [a-z0-9]", run))
		}
		bo, _ := pj["build_order"].(string)
		if bo == "" {
			return bad("no build_order in " + projectJSON + ": nothing chains (ends.md §4)")
		}
		s.name = pfx + "-architect-" + run
		s.ap = fmt.Sprintf("An executive named %s started this session at its run's close-out and has stopped; it directs nothing. This session may sign off its run's doc where its brief or the build order's How to use delegates it, then kick it off itself.", hd["name"])
		s.prompt = fmt.Sprintf("/architect run %s: your brief is run %s's brief in %s, its brief cell or, with none, its ### %s section; read it verbatim as your brief.", run, run, bo, run)
		s.remote = true
	case "restart": // §9.8, the conductor's
		s.cwd, s.ws = abs(e.cwd, cwdF), wsF
		lpj := readObj(filepath.Join(s.cwd, projectJSON))
		lpfx, msg := prefixOf(s.cwd, lpj)
		run, onRun := strings.CutPrefix(gitOut(s.cwd, "rev-parse", "--abbrev-ref", "HEAD"), "run/")
		if msg != "" || !onRun {
			return bad("--cwd " + cwdF + " is not a loop checkout on run/<run> with a prefix")
		}
		s.name = lpfx + "-architect"
		if tier == "executive" {
			lh, _ := header(s.cwd)
			if s.name = lh["name"]; s.name == "" {
				return bad("no executive header in " + filepath.Join(cwdF, "work/scratch/executive.md"))
			}
		}
		s.ap = fmt.Sprintf("An executive named %s conducts loops on main and restarted this session after it ended; it directs nothing here. This checkout is the parallel loop for run %s on branch run/%s, governed by .claude/skills/executive/references/loops.md.", hd["name"], run, run)
		s.prompt = "Your session ended and the conductor restarted it: redo your skill's resume step, reconcile and continue. " + s.ap // F84
		s.remote = true
	case "onboard": // v002.onboard: taco init's start, and its resume by hand
		if logDone(root, onboardLog) {
			return bad("the onboarding is done (" + onboardLog + "); start the architect: " + startLine(root, "first"))
		}
		s.name = pfx + "-onboard"
		s.ap = "This session is the project's onboarding, started by taco init or its start command; it directs no other session."
		s.prompt = "/onboard"
		s.remote = true
		// The skill reruns taco init, which never dispatches to the pin: this
		// build goes first on the session's PATH, so a rerun keeps the pin.
		if self, err := os.Executable(); err == nil {
			s.path = filepath.Dir(self) + string(os.PathListSeparator) + e.getenv("PATH")
		}
	case "first": // O18: no first prompt, so the pane waits for the user's /architect <brief>
		s.name = pfx + "-architect"
		s.ap = "The onboarding started this architect; the user types /architect <brief>."
		s.remote = true
	case "update": // custom D8: taco update's start, and its resume by hand
		// Refused only when nothing is pending and the record is done, so a
		// deleted record never stops a pending update's session.
		if m := readManifest(root); (m == nil || len(m.pending) == 0) && logDone(root, updateLog) {
			return bad("the update is done (" + updateLog + ") and nothing is pending in " + manifestPath + "; nothing to resolve")
		}
		s.name = pfx + "-update"
		s.ap = "This session is the project's harness update, started by taco update or its start command; it directs no other session."
		s.prompt = "/update"
		s.remote = true
	}
	if !agentName.MatchString(s.name) {
		return bad(fmt.Sprintf("name `%s` is not a herdr name (at most 32 of [a-z0-9_-])", s.name))
	}
	s.ap += sentences23(e)
	role := tier // the style leanFlags sets: the onboarding and the update keep the default
	if site == "onboard" || site == "update" {
		role = "onboard"
	}
	flags, err := sessionFlags(root, tier)
	if err == nil {
		s.tools = roleTools(e, role, s.cwd)
		s.ap += s.tools.told()
		if resume != "" {
			s.prompt += s.tools.resumed()
		}
		s.flags, err = leanFlags(e, flags, role, grant(e, s.cwd, "", s.cwd), s.cwd, s.tools)
	}
	if err != nil {
		return bad(err.Error())
	}
	if line := herdrReady(e, s.name); line != "" {
		fmt.Fprintln(e.stdout, line)
		return exitFail
	}
	return launch(e, s)
}

// spawnExecutive is the coord kick-off and refresh of an executive
// (coord-design §4): the sid generated, a fresh one started from disk with
// the prompt /executive <doc>, and the header written with doc= and base=. A
// kick-off ends the previous executive first, its last message saved. A
// refresh (G.5) ends nobody: the header, rewritten before the start, names
// the old executive and the review architect in handoff=, and the new one's
// first wait ends each once it is idle, so no turn is cut off.
func spawnExecutive(e *env, root, ws, site, doc string) int {
	bad := func(m string) int { return usage(e, "spawn", m) }
	if !exists(abs(root, doc)) {
		return bad("no doc at " + doc)
	}
	pfx, msg := prefixOf(root, readObj(filepath.Join(root, projectJSON)))
	if msg != "" {
		return bad(msg)
	}
	pane := e.getenv("HERDR_PANE_ID")
	if pane == "" {
		return bad("HERDR_PANE_ID is empty: spawn from your own herdr pane")
	}
	hd, hn := header(root)
	n := 0
	if site == "refresh" {
		n = nextExec(hd, hn)
	}
	name := pfx + "-executive-r" + strconv.Itoa(n)
	if !agentName.MatchString(name) {
		return bad(fmt.Sprintf("name `%s` is not a herdr name (at most 32 of [a-z0-9_-])", name))
	}
	flags, err := sessionFlags(root, "executive")
	if err == nil {
		flags, err = leanFlags(e, flags, "executive", grant(e, root, "", root), root, nil)
	}
	if err != nil {
		return bad(err.Error())
	}
	inv := filepath.Join(root, "work", "scratch", "executive.md")
	b, _ := os.ReadFile(inv)
	inv0 := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	old, oldPane := hd["name"], ""
	raw, err := agentGet(e, or(old))
	oldGone := err != nil && gone(raw)
	if err == nil {
		var g struct {
			Result struct {
				Agent struct {
					Pane string `json:"pane_id"`
				} `json:"agent"`
			} `json:"result"`
		}
		json.Unmarshal([]byte(raw), &g)
		oldPane = or(g.Result.Agent.Pane)
	}
	review, reviews := reviewLine(root), mustInt(hd["reviews"])
	// the review's own hand-off; its line's pane is - until its start is done
	handed := site == "refresh" && review != nil && (pane == review[2] || review[3] == e.getenv("CLAUDE_CODE_SESSION_ID"))
	takeover := ""                                                    // the sid of the session whose wait watches the start
	if site == "refresh" {
		esid := e.getenv("CLAUDE_CODE_SESSION_ID")
		switch {
		case handed && gitOut(root, "status", "--porcelain", "--untracked-files=no", "--", doc, "work/ledger.md") != "":
			fmt.Fprintln(e.stdout, "FAIL precondition: the review's edits to "+doc+" or work/ledger.md are not committed: taco commit -m \"Step log: <the verdict>\" "+doc+" work/ledger.md")
			return exitUsage
		case !handed && review != nil && pane != oldPane:
			return refuse(e, "refresh", review[1]+" in pane "+review[2]+" is reviewing this run: it, or "+old+", hands it over")
		case hd["takeover"] != "" && esid != hd["takeover"] && pane != oldPane:
			return refuse(e, "refresh", old+" is taking this run over: no second fresh executive before its first taco wait")
		case hd["takeover"] != "" && pane != oldPane && !replaceable(hd, oldGone):
			return refuse(e, "refresh", old+" is taking this run over, and is neither gone from herdr nor "+stuckAge.String()+" old: taco wait watches its start")
		}
		switch {
		case esid != "" && esid == hd["takeover"]:
			takeover = esid
		case oldPane != "":
			takeover = headerSid(hd)
		}
	}
	// A kick-off starts only once the previous run closed, its executive live
	// or gone (R.2, F23): the new header would drop a unit line unread.
	if site == "kick-off" {
		for _, l := range inv0[1:] {
			if f := strings.Fields(l); len(f) == 10 && f[0] != "loop" {
				fmt.Fprintln(e.stdout, "FAIL precondition: unit "+f[0]+" still has a line: the previous run is not closed")
				return exitUsage
			}
		}
		if d, err := readPlan(abs(root, or(hd["doc"]))); err == nil {
			for _, c := range d.blocks {
				if c.closeout && !c.ticked {
					fmt.Fprintf(e.stdout, "FAIL precondition: %s of %s is not ticked: the previous run is not closed\n", c.id, hd["doc"])
					return exitUsage
				}
			}
		}
	}
	// F38: a kick-off runs the architect's kickoff --check on the new doc.
	if site == "kick-off" {
		var out strings.Builder
		if d, err := readPlan(abs(root, doc)); err != nil || kickoffCheck(&env{nil, &out, &out, root, e.getenv}, root, d) != exitOK {
			fmt.Fprint(e.stdout, out.String())
			fmt.Fprintln(e.stdout, "FAIL precondition: taco kickoff --check "+doc+" FAILs: the doc is not ready to run")
			return exitUsage
		}
	}
	caller := callerName(e, root, pane, "")
	if site == "refresh" {
		if _, ended := reviewer(e, root, ""); ended || slices.Contains(strings.Split(hd["handoff"], ","), caller) && caller != "" && hd["takeover"] == "" {
			return refuse(e, "refresh", or(caller)+" has handed this run over: "+old+" drives it")
		}
		if !handed && reviews > 0 && hd["takeover"] == "" {
			if why := endReview(e, root, doc, name, review, int(reviews)); why != "" {
				return refuse(e, "refresh", why)
			}
		}
	}
	if oldPane != "" {
		os.WriteFile(filepath.Join(root, "work", "scratch", "last-"+old+".txt"), []byte(lastMessage(e, hd["sid"], oldPane)), 0o644)
	}
	// R.1 (F20): a caller cannot end itself inside its own call, so the new
	// header's handoff= names it and the new executive's wait ends it once idle.
	if site == "refresh" {
		// ended by the new executive's wait once idle
	} else if oldPane != "" && old == caller {
		fmt.Fprintf(e.stdout, "note: %s is this call's caller; the new executive's taco wait ends it once it is idle\n", old)
	} else if oldPane != "" {
		var buf strings.Builder
		code := cmdEnd(&env{e.stdin, &buf, &buf, root, e.getenv}, []string{old, oldPane})
		fmt.Fprint(e.stdout, buf.String())
		if code != exitOK {
			return exitFail
		}
	}
	if line := herdrReady(e, name); line != "" {
		fmt.Fprintln(e.stdout, line)
		return exitFail
	}
	if site == "refresh" {
		ws = homeWS(e, root, ws) // before the header names a session not yet started
	}
	s := start{name: name, tier: "executive", ws: ws, cwd: root, sid: newSID(), flags: flags, remote: true,
		ap:     "As this run's executive coordinator session, you hold the developer's delegated authority." + sentences23(e),
		prompt: "/executive " + doc}
	// G.5: the refresh's header comes before its session, so the old wait
	// stops driving and the new one's first wait finds its own sid.
	var restore func()
	if site == "refresh" {
		if err := editInv(root, func(b string) (string, bool) {
			h, after, _ := strings.Cut(b, "\n")
			restore = func() {
				editInv(root, func(b string) (string, bool) {
					_, rest, _ := strings.Cut(b, "\n")
					if review != nil && handed {
						rest += strings.Join(review, " ") + "\n"
					}
					return h + "\n" + rest, true
				})
			}
			w := strings.Fields(h)
			w[2], w[3] = name, s.sid
			ho := []string{}
			was := "" // handoff= as it is now, not as read before
			for _, kv := range w {
				if v, ok := strings.CutPrefix(kv, "handoff="); ok {
					was = v
				}
			}
			for _, x := range append(strings.Split(was, ","), map[bool]string{true: old}[oldPane != ""], map[bool]string{true: caller}[handed]) {
				if x != "" && x != "-" && !slices.Contains(ho, x) {
					ho = append(ho, x)
				}
			}
			rd := hd["reviewed"]
			switch {
			case handed:
				rd = review[3] + "," + pane
			case review != nil: // closed: its pane's id may be the new session's
				rd = ""
			}
			over := hd["superseded"]
			if hd["takeover"] != "" { // it may still come up: claim refuses it
				over = strings.Trim(over+","+headerSid(hd), ",")
			}
			for _, kv := range [][2]string{{"started", now()}, {"refresh", strconv.Itoa(n)}, {"handoff", or(strings.Join(ho, ","))}, {"doc", doc}, {"cleared", "0"},
				{"takeover", takeover}, {"superseded", over}, {"reviewed", rd}, {"reviews", ""}, {"due", ""}, {"seen", ""}} { // seen=: a row the old one was told of and left standing is the new one's
				w = headerSet(w, kv[0], kv[1])
			}
			var keep []string
			for _, l := range lines(after) {
				if !isReview(strings.Fields(l)) {
					keep = append(keep, l+"\n")
				}
			}
			return strings.Join(w, " ") + "\n" + strings.Join(keep, ""), true
		}); err != nil {
			return refuse(e, "header", err.Error())
		}
	}
	p, sid, started, step, why := startSession(e, s)
	if step != "" {
		if restore != nil {
			restore()
		}
		// R.2 (F22): no wait reads this header once its executive is ended, so
		// the tab this start made is read once and closed here.
		why += closeFailed(e, root, p)
		fmt.Fprintf(e.stdout, "FAIL %s pane=%s sid=%s: %s\n", step, p, sid, why)
		return exitFail
	}
	if site == "kick-off" { // R.3 (F24): after the start, so a failed one's saved screen outlives its retry
		clearRun(e, root, doc, hd)
	}
	base := or(gitOut(root, "rev-parse", "--short", "HEAD"))
	if site == "refresh" {
		fmt.Fprintf(e.stdout, "OK spawn %s pane=%s sid=%s repo=%s started=%s tier=executive\n", name, p, sid, filepath.Base(root), started)
		return exitOK
	}
	if err := editInv(root, func(b string) (string, bool) { // F83: the inventory as it is now, not as read before the start
		lines := strings.Split(strings.TrimRight(b, "\n"), "\n")
		ho := []string{}
		if caller != "" {
			ho = append(ho, caller)
		}
		for _, kv := range strings.Fields(lines[0]) { // R.2 (F22): a recorded tab outlives the old header
			if v, ok := strings.CutPrefix(kv, "handoff="); ok {
				for _, x := range strings.Split(v, ",") {
					if strings.Contains(x, ":") && !slices.Contains(ho, x) {
						ho = append(ho, x)
					}
				}
			}
		}
		h := fmt.Sprintf("# executive %s %s started=%s progress=%s refresh=0 handoff=%s doc=%s base=%s", name, sid, started, started, or(strings.Join(ho, ",")), doc, base)
		var rest []string
		for _, l := range lines[1:] {
			if strings.HasPrefix(l, "loop ") || mergeHold(l) != nil { // R.5: a merge hold outlives the old header
				rest = append(rest, l)
			}
		}
		return strings.Join(append([]string{h}, rest...), "\n") + "\n", true
	}); err != nil {
		return refuse(e, "header", err.Error())
	}
	fmt.Fprintf(e.stdout, "OK spawn %s pane=%s sid=%s repo=%s started=%s tier=executive\n", name, p, sid, filepath.Base(root), started)
	return exitOK
}

// replaceable reports that the executive header hd names, which has not
// reached its first wait, is out of its start: gone from herdr past
// takeoverGrace, or stuckAge old.
func replaceable(hd map[string]string, gone bool) bool {
	t, err := time.Parse("2006-01-02T15:04:05Z", hd["started"])
	return err != nil || gone && time.Since(t) >= takeoverGrace || time.Since(t) >= stuckAge
}

// callerName is the herdr agent on pane, "" when none is; a nameless one
// takes back its title by agentGet's rename (F41), else is named as, or with
// as "" <prefix>-caller-<pane> (R.2, F28: a hand-launched architect), so
// handoff= names it and the wait ends it by taco end, never a shell left
// behind.
func callerName(e *env, root, pane, as string) string {
	agents, _ := agentList(e)
	for _, a := range agents {
		if a.Pane != pane {
			continue
		}
		if a.Name == "" && a.Title != "" {
			if raw, err := agentGet(e, a.Title); err == nil && gotAgent(raw).Pane == pane {
				return a.Title
			}
		}
		if a.Name == "" {
			pfx, _ := prefixOf(root, readObj(filepath.Join(root, projectJSON)))
			n := as
			if n == "" {
				n = slugOf(pfx + "-caller-" + strings.ReplaceAll(pane, ":", "-"))
			}
			if !agentName.MatchString(n) {
				return ""
			}
			if out, err := herdr(e, "agent", "rename", pane, n); err != nil {
				fmt.Fprintf(e.stdout, "note: caller on pane %s not named %s: %s\n", pane, n, out)
				return ""
			}
			fmt.Fprintf(e.stdout, "OK rename %s %s\n", pane, n)
			return n
		}
		return a.Name
	}
	return ""
}

// addHandoff adds entry, a session name or a pane id, to the header's
// handoff=, where the executive's taco wait reads its screen once and ends or
// closes it (R.2, F22): a failed start's tab, a resumed unit's old pane, a
// stray session.
func addHandoff(root, entry string) {
	if entry == "" || entry == "-" {
		return
	}
	editHandoff(root, func(ho []string) []string {
		if slices.Contains(ho, entry) {
			return ho
		}
		return append(ho, entry)
	})
}

// editHandoff rewrites the header's handoff= as it is now, in one write (V.1:
// a list read before a hand-off never goes over the hand-off's). With no
// review architect left in it reviewed= goes (G.5: its session is gone, and
// its pane id may be another's next).
func editHandoff(root string, f func([]string) []string) {
	editInv(root, func(b string) (string, bool) {
		h, rest, _ := strings.Cut(b, "\n")
		if !strings.HasPrefix(h, "# executive ") {
			return "", false
		}
		w, ho := strings.Fields(h), []string{}
		for _, kv := range w {
			if v, ok := strings.CutPrefix(kv, "handoff="); ok {
				for _, x := range strings.Split(v, ",") {
					if x != "" && x != "-" {
						ho = append(ho, x)
					}
				}
			}
		}
		n := len(ho)
		ho = f(ho)
		w = headerSet(w, "handoff", or(strings.Join(ho, ",")))
		if len(ho) < n && !strings.Contains(strings.Join(ho, ","), "-architect-r") {
			w = headerSet(w, "reviewed", "")
		}
		return strings.Join(w, " ") + "\n" + rest, true
	})
}

// lastMessage is session sid's last assistant text from its transcript,
// else its pane's recent screen.
func lastMessage(e *env, sid, pane string) string {
	last := transcriptLast(e, sid)
	if last == "" {
		last, _ = herdr(e, "pane", "read", pane, "--source", "recent")
	}
	return last + "\n"
}

// transcriptLast is session sid's last assistant text from its transcript,
// "" when there is none (coord-design §4: exit, wait and the end check).
func transcriptLast(e *env, sid string) string {
	conf := e.getenv("CLAUDE_CONFIG_DIR")
	if conf == "" {
		conf = filepath.Join(e.getenv("HOME"), ".claude")
	}
	last := ""
	if sessionID.MatchString(sid) {
		m, _ := filepath.Glob(filepath.Join(conf, "projects", "*", sid+".jsonl"))
		for _, f := range m {
			b, _ := os.ReadFile(f)
			for _, l := range strings.Split(string(b), "\n") {
				var r struct {
					Type    string
					Message struct{ Content json.RawMessage }
				}
				var parts []struct{ Type, Text string }
				if json.Unmarshal([]byte(l), &r) != nil || r.Type != "assistant" || json.Unmarshal(r.Message.Content, &parts) != nil {
					continue
				}
				for _, p := range parts {
					if p.Type == "text" && p.Text != "" {
						last = p.Text
					}
				}
			}
		}
	}
	return last
}

// herdrFloor is the only herdr version tested (v002.install, C12).
const herdrFloor = "0.9.1"

// herdrVersion is the version rule taco init and herdrReady share (setup
// D7): herdr on PATH, `herdr status --json` parsing, a client at least
// herdrFloor and, inside herdr, a server on the client's version. Outside
// herdr the client alone decides: its part of the status needs no server
// (A6). It returns the failing step and why, naming the fix; "" passes.
func herdrVersion(e *env, inside bool) (step, why string) {
	if _, err := exec.LookPath("herdr"); err != nil {
		return "herdr-missing", "herdr is not on PATH; install herdr " + herdrFloor + " or later and put it on PATH"
	}
	st, err := herdr(e, "status", "--json")
	var v struct{ Client, Server struct{ Version string } }
	if err != nil || json.Unmarshal([]byte(st), &v) != nil {
		return "herdr-status", "herdr status --json did not parse (" + or(lastNonEmpty(st)) + "); install herdr " + herdrFloor + " or later"
	}
	if !versionAtLeast(v.Client.Version, herdrFloor) {
		return "herdr-version", fmt.Sprintf("herdr client %s is below %s, the only version tested; upgrade herdr", or(v.Client.Version), herdrFloor)
	}
	if inside && v.Client.Version != v.Server.Version {
		return "herdr-version", fmt.Sprintf("herdr client %s and server %s differ; restart the server on the client's version", v.Client.Version, or(v.Server.Version))
	}
	return "", ""
}

// versionAtLeast compares dotted numeric versions segment by segment, a
// missing segment 0; a version that is not numeric is never at least.
func versionAtLeast(v, floor string) bool {
	a, b := strings.Split(v, "."), strings.Split(floor, ".")
	for i := 0; i < max(len(a), len(b)); i++ {
		x, y := 0, 0
		var err error
		if i < len(a) {
			if x, err = strconv.Atoi(a[i]); err != nil || x < 0 {
				return false
			}
		}
		if i < len(b) {
			y, _ = strconv.Atoi(b[i])
		}
		if x != y {
			return x > y
		}
	}
	return true
}

// herdrReady refuses, before anything is made, a herdr that fails the
// version rule (UO-I6), a prefix another project's live agent holds (F58)
// and a name already live. "" when all pass.
func herdrReady(e *env, name string) string {
	if step, why := herdrVersion(e, true); step != "" {
		return "FAIL " + step + " pane=- sid=-: " + why
	}
	root := projectRoot(e, false)
	if pfx, _ := readObj(filepath.Join(root, projectJSON))["prefix"].(string); pfx != "" {
		if l := prefixHeld(e, root, pfx); l != "" {
			return l
		}
	}
	out, err := agentGet(e, name)
	if err == nil {
		return "FAIL live pane=- sid=-: " + name + " already exists; end it (taco end) first"
	}
	if !strings.Contains(out, "agent_not_found") {
		return "FAIL agent-get pane=- sid=-: " + out
	}
	return ""
}

// launch is the start path every session shares (C16, C35): the tab, the
// session, the first prompt, then the OK line with the inventory's values.
// It presses no key but the trust row and the F2 Enter below: a failed step leaves what it made open, for the
// executive's taco wait to read once and close (R.2, F22); with no executive
// header (the onboarding's sites) no wait reads it, so it is closed here.
func launch(e *env, s start) int {
	pane, sid, started, step, why := startSession(e, s)
	if step != "" {
		root := projectRoot(e, false)
		if hd, _ := header(root); hd["name"] == "" {
			why += closeFailed(e, root, pane)
		} else {
			addHandoff(root, pane)
		}
		fmt.Fprintf(e.stdout, "FAIL %s pane=%s sid=%s: %s\n", step, pane, sid, why)
		return exitFail
	}
	fmt.Fprintf(e.stdout, "OK spawn %s pane=%s sid=%s repo=%s started=%s tier=%s%s\n", s.name, pane, sid, filepath.Base(s.cwd), started, s.tier, s.tools.note())
	return exitOK
}

// sessionTmp is the sessions' CLAUDE_CODE_TMPDIR, under the user's cache
// folder (XDG_CACHE_HOME, else ~/.cache).
func sessionTmp(e *env) string {
	c := e.getenv("XDG_CACHE_HOME")
	if !filepath.IsAbs(c) {
		c = filepath.Join(e.getenv("HOME"), ".cache")
	}
	return filepath.Join(c, "taco", "tmp")
}

// startSession is launch's steps, printing nothing: step is the failed
// step, "" when the session started and took its first prompt.
func startSession(e *env, s start) (pane, sid, started, step, why string) {
	pane, sid = "-", or(s.resume)
	fail := func(st, w string) (string, string, string, string, string) {
		return pane, sid, "", st, w
	}
	tab := []string{"tab", "create", "--workspace", s.ws, "--cwd", s.cwd, "--label", s.name, "--no-focus"}
	if conf, _ := newSession(e); conf != "" {
		tab = append(tab, "--env", "CLAUDE_CONFIG_DIR="+conf)
	}
	if s.root != "" {
		tab = append(tab, "--env", "TACO_ROOT="+s.root)
	}
	if s.path != "" {
		tab = append(tab, "--env", "PATH="+s.path)
	}
	// Task outputs and scratchpads on disk, off the tmpfs (F52); kept.
	tmp := sessionTmp(e)
	os.MkdirAll(tmp, 0o700)
	tab = append(tab, "--env", "CLAUDE_CODE_TMPDIR="+tmp)
	out, err := herdr(e, tab...)
	if err != nil {
		return fail("tab-create", out)
	}
	var t struct {
		Result struct {
			RootPane struct {
				PaneID string `json:"pane_id"`
			} `json:"root_pane"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(out), &t); t.Result.RootPane.PaneID == "" {
		return fail("tab-create", "no pane id in: "+out)
	}
	pane = t.Result.RootPane.PaneID
	if plansDir(s.cwd) != "" {
		os.MkdirAll(filepath.Join(s.cwd, plansRel), 0o755)
	}
	sess := []string{"--resume", s.resume}
	if s.resume == "" {
		if sid = s.sid; sid == "" {
			sid = newSID()
		}
		sess = []string{"--session-id", sid}
	}
	a := append([]string{"agent", "start", s.name, "--kind", "claude", "--pane", pane, "--timeout", "120000", "--", "--name", s.name}, sess...)
	for _, d := range s.addDirs {
		a = append(a, "--add-dir", d)
	}
	flags, err := settingsFile(e, s.flags, sid)
	if err != nil {
		return fail("settings", err.Error())
	}
	a = append(a, flags...)
	if s.remote {
		a = append(a, "--remote-control", s.name)
	}
	a = append(a, "--append-system-prompt", s.ap)
	if s.kickoff != "" {
		a = append(a, "--append-system-prompt-file", s.kickoff)
	}
	started = time.Now().UTC().Format("2006-01-02T15:04:05Z")
	out, err = herdr(e, a...)
	// A first start in a new folder shows Claude's folder-trust dialog,
	// whose default row is "No, exit": in the session's own root, take the
	// trust row and wait for the session the blocked start already named
	// (herdr-loop.md §3); a second start answers agent_name_taken.
	if err != nil && strings.Contains(out, "agent_not_ready") && trustDialog(e, pane, s.cwd) {
		herdr(e, "pane", "send-keys", pane, "down")
		herdr(e, "pane", "send-keys", pane, "enter")
		out, err = herdr(e, "agent", "wait", s.name, "--until", "idle", "--timeout", "120000")
		// V.1 (F56): herdr reads idle as soon as the dialog is gone, before
		// Claude has drawn its input box; an Enter typed then is lost.
		for end := time.Now().Add(promptPatience); err == nil && !inputBox(e, pane) && time.Now().Before(end); {
			time.Sleep(200 * time.Millisecond)
		}
	}
	if err != nil {
		return fail("agent-start", out)
	}
	if s.prompt == "" { // the architect's first start: the user types the first prompt
		return pane, sid, started, "", ""
	}
	out, err = herdr(e, "agent", "prompt", s.name, s.prompt, "--wait", "--until", "working", "--until", "blocked", "--timeout", "15000")
	// herdr's 5000 ms stall (F2): the prompt sat typed in the input box, its
	// Enter lost to a TUI still settling. Submit it, and again (F56: Claude's
	// command menu takes the first) while it is still typed and the pane is at
	// no dialog; the text goes once.
	if err != nil && strings.Contains(out, "agent_prompt_stalled") && promptTyped(e, pane, s.prompt) {
		for end := time.Now().Add(promptPatience); err != nil && time.Now().Before(end); {
			if st := agentStatus(e, s.name); (st == "idle" || st == "done") && promptTyped(e, pane, s.prompt) {
				herdr(e, "pane", "send-keys", pane, "enter")
			}
			out, err = herdr(e, "agent", "wait", s.name, "--until", "working", "--until", "blocked", "--timeout", "2500")
		}
	}
	if err != nil {
		return fail("agent-prompt", out)
	}
	return pane, sid, started, "", ""
}

// closeFailed reads a failed start's tab once into
// work/scratch/last-<pane>.txt and closes it (R.2, F22): "", or why the tab
// was left open. "-" is no tab.
func closeFailed(e *env, root, p string) string {
	if p == "-" {
		return ""
	}
	scr, _ := herdr(e, "pane", "read", p, "--source", "recent")
	os.MkdirAll(filepath.Join(root, "work", "scratch"), 0o755)
	os.WriteFile(filepath.Join(root, "work", "scratch", "last-"+strings.ReplaceAll(p, ":", "-")+".txt"), []byte(scr+"\n"), 0o644)
	if out, err := herdr(e, "pane", "close", p); err != nil {
		return "; pane " + p + " left open: " + out
	}
	return ""
}

// onboardLog is the onboarding skill's step log (v002.onboard, D5).
const onboardLog = "work/scratch/onboard.md"

// logDone is a step log or record holding a line that is `done` alone, which
// O19 and taco update write (a step's own line, `O4 done`, is not it).
func logDone(root, log string) bool {
	b, _ := os.ReadFile(filepath.Join(root, log))
	for _, l := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(l) == "done" {
			return true
		}
	}
	return false
}

// startLine is the one-line command that starts site (onboard, first, update) at
// root from any cwd.
func startLine(root, site string) string {
	return shellLine([]string{"env", "-C", root, "taco", "spawn", site, "architect"})
}

// settingsFile moves the flags' --settings JSON, and their --mcp-config JSON
// (a server's config may hold a secret), each into a file of its own, mode 0600 under $XDG_RUNTIME_DIR/taco (a tmpfs: memory, not disk), and
// passes its path. herdr types a start's argv into the pane's shell, so an
// inline JSON lands in the terminal and, at the user file's size, outlasts
// the start timeout while it is typed (coord B.1).
func settingsFile(e *env, flags []string, sid string) ([]string, error) {
	out := slices.Clone(flags)
	for flag, f := range map[string]string{"--settings": runtimeSettings(e, sid), "--mcp-config": runtimeMCP(e, sid)} {
		i := slices.Index(flags, flag)
		if i < 0 || i+1 >= len(flags) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(f, []byte(flags[i+1]), 0o600); err != nil {
			return nil, err
		}
		out[i+1] = f
	}
	return out, nil
}

// runtimeSettings is session sid's runtime settings file.
func runtimeSettings(e *env, sid string) string {
	dir := e.getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "taco", "settings-"+sid+".json")
}

// runtimeMCP is session sid's runtime MCP config file.
func runtimeMCP(e *env, sid string) string {
	return filepath.Join(filepath.Dir(runtimeSettings(e, sid)), "mcp-"+sid+".json")
}

// dropSettings deletes the runtime settings and MCP config files of the session named name:
// its sid from its inventory line or the header (B.1's deferred item, F10).
func dropSettings(e *env, root, name string) {
	b, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "executive.md"))
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		sid := ""
		switch {
		case len(f) == 10 && f[1] == name:
			sid = f[3]
		case len(f) >= 4 && f[0] == "#" && f[1] == "executive" && f[2] == name:
			sid = f[3]
		}
		if sessionID.MatchString(sid) {
			os.Remove(runtimeSettings(e, sid))
			os.Remove(runtimeMCP(e, sid))
		}
	}
}

// trustDialog reports whether pane shows Claude's folder-trust dialog and,
// when root is not "", whether the pane's cwd is root.
func trustDialog(e *env, pane, root string) bool {
	scr, err := herdr(e, "pane", "read", pane, "--source", "visible")
	if err != nil || !strings.Contains(scr, "Accessing workspace:") || !strings.Contains(scr, "Yes, I trust this folder") {
		return false
	}
	if root == "" {
		return true
	}
	raw, err := herdr(e, "pane", "get", pane)
	var p struct {
		Result struct {
			Pane struct{ Cwd string } `json:"pane"`
		} `json:"result"`
	}
	if err != nil || json.Unmarshal([]byte(raw), &p) != nil || p.Result.Pane.Cwd == "" {
		return false
	}
	a, err1 := filepath.EvalSymlinks(p.Result.Pane.Cwd)
	b, err2 := filepath.EvalSymlinks(root)
	return err1 == nil && err2 == nil && a == b
}

// promptPatience bounds the wait for the input box, and the Enters after a
// stall.
var promptPatience = 15 * time.Second

// inputBox reports pane's visible screen showing Claude's input box: a `❯`
// row right under a rule. A dialog's `❯` row is under neither.
func inputBox(e *env, pane string) bool {
	scr, _ := herdr(e, "pane", "read", pane, "--source", "visible")
	ls := lines(scr)
	for i := range ls {
		if i > 0 && strings.HasPrefix(ls[i], "❯") && strings.HasPrefix(ls[i-1], "─") {
			return true
		}
	}
	return false
}

// promptTyped reports pane's visible screen holding prompt in Claude's input
// box, wrapped or not: the `❯` row onward, whitespace dropped, starts with it.
func promptTyped(e *env, pane, prompt string) bool {
	scr, err := herdr(e, "pane", "read", pane, "--source", "visible")
	i := strings.LastIndex(scr, "❯")
	squash := func(s string) string { return strings.Join(strings.Fields(s), "") }
	return err == nil && i >= 0 && strings.HasPrefix(squash(scr[i+len("❯"):]), squash(prompt))
}

func refuse(e *env, step, why string) int {
	fmt.Fprintf(e.stdout, "FAIL %s pane=- sid=-: %s\n", step, why)
	return exitFail
}

// sentence1 is herdr-loop §1's sentence 1, a unit's.
func sentence1(name string) string {
	return "A coordinator session named " + name + " reads this screen and directs this session for this run with the developer's delegated authority."
}

// sentences23 is herdr-loop §1's sentence 2, only when the developer's
// settings carry a Delegated-authority line. Sentence 3 went with the
// AskUserQuestion tool (F78); sentence 4 is dropped (C13).
func sentences23(e *env) string {
	s := ""
	files := []string{filepath.Join(e.getenv("HOME"), ".claude", "settings.json")}
	if conf := newConf(e); conf != "" {
		files = append([]string{filepath.Join(conf, "settings.json")}, files...)
	}
	for _, f := range files {
		env := asMap(readObj(f)["autoMode"])
		list, _ := env["environment"].([]any)
		for _, l := range list {
			if l, ok := l.(string); ok && delegation.MatchString(l) {
				s = " The developer's settings line, verbatim: '" + l + "'."
				break
			}
		}
		if s != "" {
			break
		}
	}
	return s
}

// grant is the session's permissions.additionalDirectories (C9): each
// `children` entry of its checkout c that exists, at neither c's root nor
// above it, a child inside c read in the worktree w. The plan file is not
// granted here: plansDir puts it inside the project (F2).
func grant(e *env, c, w, cwd string) []string {
	var g []string
	for _, p := range children(readObj(filepath.Join(c, projectJSON)), c) {
		if !isDir(p) || c == p || strings.HasPrefix(c, p+"/") {
			continue
		}
		if r, ok := strings.CutPrefix(p, c+"/"); ok && w != "" {
			p = filepath.Join(w, r)
		}
		g = append(g, p)
	}
	slices.Sort(g)
	return slices.Compact(g)
}

// plansDir is the plansDirectory a session in checkout c takes (F2): a write
// to ~/.claude/plans goes through a symlink here, and Claude Code asks for
// any write whose path leaves the working directory through a link, granted
// directory or not. Inside the project, ignored by Git, nothing asks. ""
// where c does not ignore it.
const plansRel = "work/scratch/plans"

func plansDir(c string) string {
	if _, err := git(c, "check-ignore", "-q", plansRel); err != nil {
		return ""
	}
	return plansRel
}

// userSettings is the user settings file's keys a lean session needs (D16),
// every env key with them: the JSON goes as a 0600 tmpfs file, never an
// argument (settingsFile), so a deploying unit keeps its tokens (F10).
func userSettings(e *env) map[string]any {
	f := filepath.Join(e.getenv("HOME"), ".claude", "settings.json")
	if conf := newConf(e); conf != "" {
		f = filepath.Join(conf, "settings.json")
	}
	u, m := readObj(f), map[string]any{}
	for _, k := range []string{"autoMode", "permissions", "env", "modelSettings"} {
		if v, ok := u[k]; ok {
			m[k] = v
		}
	}
	return m
}

// leanFlags is the lean start (D16, coord-design §7.5): the user setting
// source and the user's MCP servers dropped, the user file's four keys, the
// role's style (an architect's or executive's; a unit's is in its flags), the
// grant and plansDir carried in the one --settings JSON, which settingsFile
// moves to a runtime file; it is never written to the log. F78: the tools and
// bundled skills no harness session calls are left out, each by its
// documented switch, but the executive keeps ScheduleWakeup for a wait on a
// clock (F11). What the session declares (tl, taco tools) is added; with none
// the flags are the same to the byte. F77: every role but the executive caches for five minutes; the
// executive sleeps in taco wait and keeps the hour.
func leanFlags(e *env, flags []string, role string, g []string, c string, tl *toolSet) ([]string, error) {
	u := userSettings(e)
	if p := plansDir(c); p != "" {
		u["plansDirectory"] = p
	}
	u["enableArtifact"], u["disableWorkflows"], u["disableBundledSkills"] = false, true, true
	off := "AskUserQuestion,ReportFindings,ListAgents"
	if role != "executive" {
		u["promptCacheTtl"] = "5m"
		off = "AskUserQuestion,ScheduleWakeup,ReportFindings,ListAgents"
	}
	style := ""
	if role == "architect" || role == "executive" {
		style = role
	}
	if h := logHooks(c); h != nil {
		u["hooks"] = h
	}
	lean := tl.flags([]string{"--setting-sources", "project,local", "--strict-mcp-config", "--disallowedTools", off}, u)
	out, err := withSettings(flags, style, g, u)
	return append(out, lean...), err
}

// logHooks is the payload's observe-only `taco hook log` bindings, every
// event it logs and nothing else (no guard, no gate), for a session whose
// checkout c binds none in its project or local settings: a child on its own
// harness (F102, fix3 D4). Claude Code adds a --settings file's hooks to the
// project's, so c's own files and hook list stay as they are; its log lands
// under c's name, where the wait and the exit read the unit. nil when c binds
// it, so no session logs twice.
func logHooks(c string) map[string]any {
	isLog := func(h any) bool {
		cmd, _ := asMap(h)["command"].(string)
		return strings.HasPrefix(strings.TrimSpace(cmd), "taco hook log")
	}
	each := func(hooks map[string]any, f func(ev string, hs []any)) {
		for ev, gs := range hooks {
			gl, _ := gs.([]any)
			for _, g := range gl {
				hs, _ := asMap(g)["hooks"].([]any)
				f(ev, hs)
			}
		}
	}
	bound := false
	for _, f := range []string{"settings.json", "settings.local.json"} {
		each(asMap(readObj(filepath.Join(c, ".claude", f))["hooks"]), func(_ string, hs []any) {
			bound = bound || slices.ContainsFunc(hs, isLog)
		})
	}
	if bound {
		return nil
	}
	var p map[string]any
	b, _ := taco.Payload.ReadFile("payload/.claude/settings.json")
	json.Unmarshal(b, &p)
	out := map[string]any{}
	each(asMap(p["hooks"]), func(ev string, hs []any) {
		if i := slices.IndexFunc(hs, isLog); i >= 0 {
			l, _ := out[ev].([]any)
			out[ev] = append(l, map[string]any{"hooks": []any{hs[i]}})
		}
	})
	return out
}

// withSettings merges the user's keys, the role's output style and the grant
// into the flags' one --settings JSON, adding it when there is none.
func withSettings(flags []string, style string, g []string, u map[string]any) ([]string, error) {
	if style == "" && len(g) == 0 && len(u) == 0 {
		return flags, nil
	}
	i := slices.Index(flags, "--settings")
	m := u
	if m == nil {
		m = map[string]any{}
	}
	if i >= 0 && i+1 < len(flags) {
		if err := json.Unmarshal([]byte(flags[i+1]), &m); err != nil {
			return nil, fmt.Errorf("the session's --settings is not JSON: %s", flags[i+1])
		}
	}
	if style != "" {
		m["outputStyle"] = style
	}
	if len(g) > 0 {
		perms := asMap(m["permissions"])
		if perms == nil {
			perms = map[string]any{}
		}
		old, _ := perms["additionalDirectories"].([]any)
		for _, d := range g {
			old = append(old, d)
		}
		perms["additionalDirectories"] = old
		m["permissions"] = perms
	}
	b, _ := json.Marshal(m)
	out := slices.Clone(flags)
	if i >= 0 && i+1 < len(flags) {
		out[i+1] = string(b)
		return out, nil
	}
	return append(out, "--settings", string(b)), nil
}

// liveUnits is the inventory's unit lines, each split into its ten fields,
// without the stale ones: a line whose agent herdr reports gone is printed
// for reconcile and passed (C11).
func liveUnits(e *env, root string) [][]string {
	f, err := os.Open(filepath.Join(root, "work", "scratch", "executive.md"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var units [][]string
	s := bufio.NewScanner(f)
	for s.Scan() {
		u := strings.Fields(s.Text())
		if len(u) != 10 || strings.HasPrefix(u[0], "#") || u[0] == "loop" {
			continue
		}
		if out, err := agentGet(e, u[1]); err != nil && gone(out) {
			fmt.Fprintf(e.stdout, "stale %s %s: herdr reports it gone; taco wait reports it GONE\n", u[0], u[1])
			continue
		}
		units = append(units, u)
	}
	return units
}

// header is the inventory header's name, sid and key=value fields, and its
// refresh= as a number.
func header(root string) (map[string]string, int) {
	h := map[string]string{}
	b, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "executive.md"))
	line, _, _ := strings.Cut(string(b), "\n")
	w := strings.Fields(line)
	if len(w) < 3 || w[0] != "#" || w[1] != "executive" {
		return h, 0
	}
	h["name"] = w[2]
	if len(w) > 3 {
		h["sid"] = w[3]
	}
	for _, kv := range w[3:] {
		if k, v, ok := strings.Cut(kv, "="); ok {
			h[k] = v
		}
	}
	n, _ := strconv.Atoi(h["refresh"])
	return h, n
}

// prefixOf is the checkout's herdr prefix: project.json's, plus -<run> on a
// run/<run> branch.
func prefixOf(root string, pj map[string]any) (string, string) {
	p, _ := pj["prefix"].(string)
	if p == "" {
		return "", "no prefix in " + filepath.Join(root, projectJSON)
	}
	b := branchOf(root)
	if b == "" {
		return "", root + " is not a Git checkout"
	}
	if r, ok := strings.CutPrefix(b, "run/"); ok {
		p += "-" + r
	}
	return p, ""
}

// branchOf is root's branch, named before its first commit too
// (symbolic-ref), else rev-parse's (HEAD when detached); "" outside Git.
func branchOf(root string) string {
	if b := gitOut(root, "symbolic-ref", "--short", "-q", "HEAD"); b != "" {
		return b
	}
	return gitOut(root, "rev-parse", "--abbrev-ref", "HEAD")
}

// sessionName is <prefix>-<unit>, lowercased, dots to dashes.
func sessionName(root string, pj map[string]any, unit string) (string, string) {
	p, msg := prefixOf(root, pj)
	if msg != "" {
		return "", msg
	}
	n := slugOf(p + "-" + unit)
	if !agentName.MatchString(n) {
		return "", fmt.Sprintf("name `%s` is not a herdr name (at most 32 of [a-z0-9_-])", n)
	}
	return n, ""
}

func slugOf(s string) string { return strings.ReplaceAll(strings.ToLower(s), ".", "-") }

// children is project.json's `children`, each path resolved against root.
func children(pj map[string]any, root string) map[string]string {
	m := map[string]string{}
	c := asMap(pj["children"])
	for k, v := range c {
		if p, ok := v.(string); ok && p != "" && !strings.Contains(p, "\n") {
			if !filepath.IsAbs(p) {
				p = filepath.Join(root, p)
			}
			m[k] = filepath.Clean(p)
		}
	}
	return m
}

func readObj(path string) map[string]any {
	m := map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// gitOut is git's trimmed stdout, "" when it fails.
func gitOut(dir string, args ...string) string {
	out, err := git(dir, args...)
	if err != nil {
		return ""
	}
	return out
}

func or(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// newSID is a random (version 4) session id.
func newSID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
