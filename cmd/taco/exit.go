package main

// taco exit (REFERENCE.md Run; audit rows C17–C26, C54, C90): a unit's clean-exit
// checks as one call, and on a clean pass with --end, the landing and the
// end. No tick check (C23); scope reads the step's Writes: (C24, D7); the
// board is found by the tree as it stands in the board log, or run (C25, D5,
// F70); a child on its own harness is boarded by the root's last run (F8). Under a header that names its doc= (coord-design §4) the unit's line
// gives the rest, the stop gate's saved YAML is read, a review point wants
// its reviewer, and
// --end deletes the line; the Stop gate's end check runs the same checks.

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var (
	exitPrefix = regexp.MustCompile(`^([A-Z][A-Za-z0-9-]*|[a-z][a-z0-9]{0,11})$`)
	runOpener  = regexp.MustCompile(`^=== taco verify run (\S+)( --fast)? ===$`)
	stageLine  = regexp.MustCompile(`^=== stage \S+ \(exit (\d+)\) ===$`)
	verdictRE  = regexp.MustCompile(`(?i)^verdict:\s*["'*]*(` + verdicts + `)\b`)
)

// exitRun is one unit's exit: what the checks read.
type exitRun struct {
	pfx, unit, doc string
	root           string // the project root, which holds the doc and the inventory
	r, c           string // the checked checkout, and for a parallel unit its parent checkout
	wt             bool
	ch             bool // r is a child on its own harness: the root's board boards it (F8)
	cb, ub, kdir   string
	baseline       []string
	expect         string
	line           []string // the unit's inventory line under a doc= header, else nil
}

func cmdExit(e *env, args []string) int {
	// The old --end takes two values, which the flag package cannot; the
	// line-derived form's --end takes none.
	var endA, endP string
	bareEnd := false
	for i := 0; i < len(args); i++ {
		if args[i] != "--end" && args[i] != "-end" {
			continue
		}
		if i+2 < len(args) && !strings.HasPrefix(args[i+1], "-") && !strings.HasPrefix(args[i+2], "-") {
			endA, endP = args[i+1], args[i+2]
			args = append(append([]string{}, args[:i]...), args[i+3:]...)
		} else {
			bareEnd = true
			args = append(append([]string{}, args[:i]...), args[i+1:]...)
		}
		break
	}
	fs := flag.NewFlagSet("exit", flag.ContinueOnError)
	rootF := fs.String("root", "", "`<R>`: the checkout to check (default this one; a child unit passes the child's root)")
	wt := fs.Bool("worktree", false, "a parallel unit: check its worktree <R>--<slug> on unit/<R's branch>/<slug>")
	baseF := fs.String("baseline", "", "`<file>`: path prefixes porcelain may list, one per line")
	expect := fs.String("expect", "main", "`<branch>` HEAD must be on")
	record := fs.Bool("record", false, "after a clean --end, run taco record <unit> (a doc= header)")
	pos, code, stop := parse(e, "exit", fs, args, 1, 3)
	if stop {
		return code
	}
	bad := func(m string) int { return usage(e, "exit", m) }
	root := projectRoot(e, false)
	if root == "" {
		return bad("no " + projectJSON + " above " + e.cwd)
	}
	if root, _ = filepath.EvalSymlinks(root); root == "" {
		return bad("cannot resolve the project root")
	}
	hd, _ := header(root)
	x := &exitRun{root: root, expect: *expect}
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == "expect" })
	if len(pos) == 1 && !set {
		x.expect = homeBranch(root)
	}
	switch len(pos) {
	case 3:
		x.pfx, x.unit, x.doc = pos[0], pos[1], pos[2]
		if bareEnd {
			return badUsage(e, "exit", "exit", "--end needs <agent> <pane>")
		}
		if hd["doc"] != "" {
			x.line = unitLine(root, x.unit)
		}
	case 1:
		x.unit = pos[0]
		if hd["doc"] == "" {
			return bad("exit <unit> reads its line and the header's doc=, and this header names none: pass <PREFIX> <unit> <doc>")
		}
		if *rootF != "" || *wt {
			return bad("exit <unit> takes its root from the unit's line")
		}
		if msg := x.fromLine(hd); msg != "" {
			return bad(msg)
		}
		if bareEnd {
			endA, endP = x.line[1], x.line[2]
		}
	default:
		return badUsage(e, "exit", "exit", "exit takes <unit>, or <PREFIX> <unit> <doc>")
	}
	if *record && endA == "" {
		return badUsage(e, "exit", "exit", "--record follows a clean --end")
	}
	if *record && hd["doc"] == "" {
		return bad("--record needs a header that names its doc=")
	}
	if !exitPrefix.MatchString(x.pfx) {
		return bad(fmt.Sprintf("prefix `%s` is neither a commit prefix (an upper-case letter, then letters, digits or -) nor a child's name", x.pfx))
	}
	if !unitID.MatchString(x.unit) {
		return badUsage(e, "exit", "exit", fmt.Sprintf("unit `%s` is not a step id", x.unit))
	}
	if len(pos) == 3 {
		r := root
		if *rootF != "" {
			r = abs(e.cwd, *rootF)
		}
		if rr, err := filepath.EvalSymlinks(r); err == nil {
			r = rr
		}
		x.r, x.wt = r, *wt
	}
	if msg := x.resolve(); msg != "" {
		return bad(msg)
	}
	if *baseF != "" {
		b, err := os.ReadFile(abs(e.cwd, *baseF))
		if err != nil {
			return bad("no baseline file " + *baseF)
		}
		x.baseline = lines(string(b))
	}
	if _, err := git(x.r, "check-ref-format", "--branch", x.expect); err != nil {
		return bad(fmt.Sprintf("--expect `%s` is not a branch name", x.expect))
	}
	if endA != "" && (!agentName.MatchString(endA) || !paneID.MatchString(endP)) {
		return badUsage(e, "exit", "exit", fmt.Sprintf("--end %q %q is not a herdr name and a pane id", endA, endP))
	}

	fails, files, out := exitChecks(e, x, false)
	// The unit's readiness YAML, as the stop gate saved it from the unit's
	// last message (F71): one reader, never the transcript.
	if x.line != nil {
		if savedYAML(root, x.unit) != "" {
			fmt.Fprintln(e.stdout, "yaml=work/scratch/yaml-"+x.unit+".md")
		} else {
			fmt.Fprintf(e.stdout, "FAIL yaml: session %s's last message holds no readiness YAML (the stop gate saves it as work/scratch/yaml-%s.md)\n", x.line[3], x.unit)
			fails++
		}
	}
	fmt.Fprintln(e.stdout, "files="+strings.Join(files, ","))
	if fails > 0 {
		fmt.Fprintf(e.stdout, "FAIL exit %s: %d failed\n", x.unit, fails)
		return exitFail
	}
	if endA == "" {
		fmt.Fprintf(e.stdout, "OK exit %s\n", x.unit)
		return exitOK
	}
	ok := "OK exit " + x.unit
	c, r := x.c, x.r
	if x.wt {
		// The landing: a fast-forward, so the branch gets exactly the tree the
		// unit boarded. It moves c's HEAD, so no unit may be live in c's cwd.
		if u := liveInCwd(e, root, filepath.Base(c)); u != "" {
			fmt.Fprintf(e.stdout, "FAIL exit %s: unit %s is live in %s's own cwd, whose HEAD the landing moves; nothing landed\n", x.unit, u, filepath.Base(c))
			return exitFail
		}
		if out, err := exec.Command("git", "-C", c, "merge", "-q", "--ff-only", x.ub).CombinedOutput(); err != nil {
			fmt.Fprintf(e.stdout, "FAIL exit %s: %s did not fast-forward to %s, nothing landed: %s\n", x.unit, x.cb, x.ub, strings.Join(strings.Fields(string(out)), " "))
			return exitFail
		}
		if out, err := exec.Command("git", "-C", c, "push", "-q", "origin", x.cb).CombinedOutput(); err != nil {
			fmt.Fprintf(e.stdout, "FAIL exit %s: landed on %s, but its push failed (run this again): %s\n", x.unit, x.cb, strings.Join(strings.Fields(string(out)), " "))
			return exitFail
		}
		ok += " landed=" + gitOut(c, "rev-parse", "--short", "HEAD")
	}
	// F32, F91: the exit has passed; until the record lands, wait retries it
	// from this file and never spawns the unit again. It is written before
	// the end, so a kill between them leaves the record pending, not a
	// finished unit to respawn.
	pend := filepath.Join(root, "work", "scratch", "record-"+x.unit+".args")
	var ra []string
	if *record {
		ra = []string{x.unit}
		if len(out) > 0 {
			ra = append(ra, "--outside", strings.Join(out, ","))
		}
		os.WriteFile(pend, []byte(strings.Join(ra, "\n")+"\n"), 0o644)
	}
	if cmdEnd(e, []string{endA, endP}) != exitOK {
		if *record {
			os.Remove(pend)
		}
		fmt.Fprintf(e.stdout, "FAIL exit %s: end failed; nothing deleted\n", x.unit)
		return exitFail
	}
	if x.wt {
		if out, err := exec.Command("git", "-C", c, "worktree", "remove", r).CombinedOutput(); err != nil {
			fmt.Fprintf(e.stdout, "FAIL exit %s: ended, but %s was not removed: %s\n", x.unit, r, strings.TrimSpace(string(out)))
			return exitFail
		}
		if out, err := exec.Command("git", "-C", c, "branch", "-q", "-d", x.ub).CombinedOutput(); err != nil {
			fmt.Fprintf(e.stdout, "FAIL exit %s: ended, but %s was not deleted: %s\n", x.unit, x.ub, strings.TrimSpace(string(out)))
			return exitFail
		}
	}
	os.Remove(filepath.Join(c, x.kdir, "kickoff-"+x.unit+".md"))
	more, _ := filepath.Glob(filepath.Join(c, x.kdir, "kickoff-"+x.unit+"-*.md"))
	for _, f := range more {
		os.Remove(f)
	}
	// C54, C90: under a doc= header taco owns the state file.
	if x.line != nil {
		if b := x.line[8]; b != "-" && !filepath.IsAbs(b) && !strings.Contains("/"+b+"/", "/../") {
			os.Remove(filepath.Join(root, b))
		}
		os.Remove(filepath.Join(root, "work", "scratch", "baseline-"+x.unit+".txt"))
		os.Remove(scratchOf(root, "last", x.unit))
		dropUnitLine(root, x.unit)
		setHeader(root, "progress", now())
	}
	fmt.Fprintln(e.stdout, ok+" ended="+endA)
	if *record {
		code := cmdRecord(e, ra)
		if code == exitOK {
			os.Remove(pend)
		}
		return code
	}
	return exitOK
}

// fromLine fills x from the unit's inventory line and the header's doc=: the
// doc, its commit prefix, the checkout the line's repo names and the baseline.
func (x *exitRun) fromLine(hd map[string]string) string {
	if x.line = unitLine(x.root, x.unit); x.line == nil {
		return "no line for " + x.unit + " in work/scratch/executive.md"
	}
	x.doc = hd["doc"]
	d, err := readPlan(abs(x.root, x.doc))
	if err != nil {
		return "no doc at " + x.doc
	}
	if x.pfx = d.prefix; x.pfx == "" {
		return "no Commit prefix: line in " + x.doc
	}
	repo := x.line[4]
	cands := []string{x.root}
	for _, p := range children(readObj(filepath.Join(x.root, projectJSON)), x.root) {
		cands = append(cands, p)
	}
	for _, p := range cands {
		if pp, err := filepath.EvalSymlinks(p); err == nil {
			p = pp
		}
		if filepath.Base(p) == repo {
			x.r = p
			break
		}
		if repo == filepath.Base(p)+"--"+slugOf(x.unit) {
			x.r, x.wt = p, true
			break
		}
	}
	if x.r == "" {
		return "the line's repo " + repo + " is neither this checkout, a child, nor a worktree of one"
	}
	if b := x.line[8]; b != "-" {
		bb, err := os.ReadFile(abs(x.root, b))
		if err != nil {
			return "no baseline file " + b
		}
		x.baseline = lines(string(bb))
	}
	return ""
}

// resolve checks x.r and fills the parallel unit's worktree and branch and a
// child's kickoff dir.
func (x *exitRun) resolve() string {
	if _, err := git(x.r, "rev-parse", "--git-dir"); err != nil {
		return x.r + " is not a Git checkout"
	}
	// A child on its own harness keeps its kickoffs in its kickoff_dir.
	x.kdir = "work/scratch"
	pj := readObj(filepath.Join(x.root, projectJSON))
	if x.r != x.root {
		for n, p := range children(pj, x.root) {
			if pp, err := filepath.EvalSymlinks(p); err != nil || pp != x.r {
				continue
			}
			if d := asMap(asMap(pj["child_harness"])[n]); d != nil {
				x.ch = true
				x.kdir, _ = d["kickoff_dir"].(string)
				segs := "/" + x.kdir + "/"
				if !relDir.MatchString(x.kdir) || strings.Contains(segs, "/./") || strings.Contains(segs, "/../") {
					return "child_harness." + n + ".kickoff_dir is not a relative dir: taco check names the fault"
				}
			}
			break
		}
	}
	// A parallel unit: c is its checkout, and the checks read its worktree.
	x.c = x.r
	if x.wt {
		if x.cb = gitOut(x.c, "symbolic-ref", "-q", "--short", "HEAD"); x.cb == "" {
			return "--worktree: " + x.c + " is on no branch"
		}
		slug := slugOf(x.unit)
		x.r = filepath.Join(filepath.Dir(x.c), filepath.Base(x.c)+"--"+slug)
		x.ub = "unit/" + strings.ReplaceAll(x.cb, "/", "-") + "/" + slug
		if _, err := git(x.r, "rev-parse", "--git-dir"); err != nil || !isDir(x.r) {
			return "no worktree at " + x.r + ": taco spawn --worktree makes it"
		}
	}
	return ""
}

// exitChecks runs exit's checks on x, printing a FAIL line for each and
// outside=; it returns the count, the unit's files and the files outside its
// Writes:. gate is the Stop gate's end check: no fetch, and no board run of
// its own, a missing green run being a FAIL that names taco commit.
func exitChecks(e *env, x *exitRun, gate bool) (int, []string, []string) {
	r := x.r
	fails := 0
	fail := func(check, why string) {
		fmt.Fprintf(e.stdout, "FAIL %s: %s\n", check, why)
		fails++
	}

	if !gate {
		if out, err := exec.Command("git", "-C", r, "fetch", "-q").CombinedOutput(); err != nil {
			fail("fetch", strings.Join(strings.Fields(string(out)), " "))
		}
	}

	br := gitOut(r, "rev-parse", "--abbrev-ref", "HEAD")
	ahead := true
	if x.wt {
		ahead = gitOut(r, "rev-list", "--count", x.cb+"..HEAD") != "0"
		if br != x.ub || x.cb != x.expect {
			fail("branch", fmt.Sprintf("the worktree is on %s, not %s, or its checkout on %s, not %s", br, x.ub, x.cb, x.expect))
		}
		if lv := gitOut(r, "rev-list", "--count", "HEAD.."+x.cb); ahead && lv != "0" {
			fail("level", fmt.Sprintf("%s holds %s commits %s lacks: merge it in and board the merged tree (groups.md §3)", x.cb, lv, br))
		}
	} else {
		if br != x.expect {
			fail("branch", fmt.Sprintf("HEAD is %s, not %s", br, x.expect))
		}
		lv, err := git(r, "rev-list", "--left-right", "--count", br+"...origin/"+br)
		if lv = strings.Join(strings.Fields(lv), " "); err != nil || lv != "0 0" {
			fail("level", fmt.Sprintf("%s...origin/%s is %s", br, br, or(lv)))
		}
	}

	for _, s := range strays(r, br, x.cb) {
		fails++
		fmt.Fprintln(e.stdout, "FAIL "+s)
	}

	pfx, unit := x.pfx, x.unit
	if subj := gitOut(r, "log", "-1", "--format=%s"); ahead && !strings.HasPrefix(subj, pfx+" "+unit+": ") {
		fail("subject", fmt.Sprintf("last commit is %q, not \"%s %s: …\"", subj, pfx, unit))
	}

	// The unit's files: its commits' (a subject, never a body line, names
	// them; a merge's are its diff against its first parent), walked from
	// origin/main off main (F7); a parallel unit's net tree diff (F4).
	var files, hs []string
	if x.wt {
		files = strings.Fields(gitOut(r, "diff", "--name-only", x.cb, "HEAD"))
	} else {
		rng := "HEAD"
		if br != "main" && gitOut(r, "rev-parse", "-q", "--verify", "origin/main") != "" {
			rng = "origin/main..HEAD"
		}
		if hs = unitCommits(r, pfx, unit, rng); len(hs) > 0 {
			seen := map[string]bool{}
			for _, f := range strings.Fields(gitOut(r, append([]string{"log", "--no-walk=unsorted", "--name-only", "--format=", "--diff-merges=first-parent"}, hs...)...)) {
				if !seen[f] {
					seen[f] = true
					files = append(files, f)
				}
			}
			sort.Strings(files)
		}
	}

	// scope (D7): the files outside the step's Writes: line, listed for the
	// executive to read against the YAML's resolved:, never a failure.
	// A unit with no file here (it committed in a child) has nothing to read.
	var out []string
	writes, wok := writesLine(filepath.Join(x.root, x.doc), unit)
	if len(files) > 0 {
		if !wok {
			fail("scope", fmt.Sprintf("no Writes: line in the \"#### %s \" block of %s", unit, x.doc))
		} else if out = outside(x.root, r, x.doc, writes, files); len(out) > 0 && !gate {
			fmt.Fprintln(e.stdout, "outside="+strings.Join(out, ","))
		}
	}

	// porcelain (F70): the header's doc and the ledger are the coordinator's
	// unless Writes: names them; any other path outside Writes: the unit did
	// not commit is not its own to clean.
	var beyond, foreign []string
	st, _ := exec.Command("git", "-C", r, "status", "--porcelain").Output()
	for _, l := range strings.Split(string(st), "\n") {
		if len(l) < 4 {
			continue
		}
		p, ok := l[3:], false
		for _, b := range x.baseline {
			ok = ok || strings.HasPrefix(p, b)
		}
		named := wok && len(outside(x.root, r, "", writes, []string{p})) == 0
		switch {
		case ok:
		// F103: a loop's merge unit names them as its record (loops.md §6)
		// and commits none, so they stay the coordinator's beside it too.
		case r == x.root && (p == filepath.Clean(x.doc) || p == "work/ledger.md") && (!named || strings.HasPrefix(unit, "M-")):
		case wok && !named && !slices.Contains(files, p):
			foreign = append(foreign, p)
		default:
			beyond = append(beyond, p)
		}
	}
	if len(beyond) > 0 {
		fail("porcelain", "beyond baseline: "+strings.Join(beyond, " "))
	}
	if len(foreign) > 0 {
		fail("porcelain", "not yours: end with the YAML and blocked_on: naming it: "+strings.Join(foreign, " "))
	}

	// review (§8 row 9): at a review point, the verifier's SubagentStop in the
	// unit's log since its start.
	if x.line != nil {
		if d, _ := readPlan(abs(x.root, x.doc)); d != nil {
			if b := d.find(unit); b != nil && (b.review || b.skill == "/settle") && !reviewerRan(e, x.line[4], x.line[3]) {
				fail("review", unit+" is a review point and its log holds no verifier SubagentStop: run the verifier (/implement §6)")
			}
		}
	}

	// board (D5): a green full run on the tree as it stands (F70: the key
	// taco verify logs it under) in the board log, else run the board now, but
	// not while another check fails.
	// F8: a child on its own harness has no taco verify; the coordinating
	// root's board boards it: its last full run green, and logged no earlier
	// than the child's last "<PREFIX> <unit>:" commit (exit-check.sh's rule).
	if ahead && x.ch {
		last := "HEAD"
		if len(hs) > 0 {
			last = hs[0]
		}
		ct, _ := strconv.ParseInt(gitOut(r, "log", "-1", "--format=%ct", last), 10, 64)
		cu := time.Unix(ct, 0).UTC().Format("20060102T150405Z")
		switch id, green := lastRun(x.root); {
		case id == "":
			fail("board", "no full run in the root's work/scratch/verify.log: run taco verify in "+x.root)
		case !green:
			fail("board", "the root's run "+id+" is red: fix it and run taco verify in "+x.root)
		case len(id) < 16 || id[:16] < cu:
			fail("board", "the root's run "+id+" is older than the unit's commit ("+cu+"): run taco verify in "+x.root)
		}
	} else if ahead {
		tree := treeKey(r)
		switch {
		case len(tree) >= 12 && boardLogged(r, tree[:12]):
		case gate:
			fail("board", "no green full run on the tree as it stands in work/scratch/verify.log: close with taco commit")
		case fails > 0:
			fmt.Fprintln(e.stdout, "SKIP board: no green run on the tree as it stands in the board log, and none is run while another check fails")
		default:
			if why := runBoard(r); why != "" {
				fail("board", why)
			}
		}
	}
	return fails, files, out
}

// unitCommits is the full shas, newest first, of rng's commits in r whose
// subject (never a body line) is "<pfx> <unit>:".
func unitCommits(r, pfx, unit, rng string) []string {
	var hs []string
	for _, l := range strings.Split(gitOut(r, "log", "--format=%H%x09%s", "--grep=^"+regexp.QuoteMeta(pfx+" "+unit+":"), rng), "\n") {
		if h, s, ok := strings.Cut(l, "\t"); ok && strings.HasPrefix(s, pfx+" "+unit+":") {
			hs = append(hs, h)
		}
	}
	return hs
}

// commits is the unit's commits in the checkout its line names (a parallel
// unit's worktree), nil when the line cannot be read.
func (x *exitRun) commits(hd map[string]string) []string {
	if x.fromLine(hd) != "" || x.resolve() != "" {
		return nil
	}
	return unitCommits(x.r, x.pfx, x.unit, "HEAD")
}

// unitLine is unit's 10-field inventory line, nil when it has none.
func unitLine(root, unit string) []string {
	b, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "executive.md"))
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) == 10 && f[0] == unit {
			return f
		}
	}
	return nil
}

// homeBranch is the branch a line-derived exit expects: a loop's checkout
// stays on its run/<run> (loops.md §3), every other checkout on main.
func homeBranch(root string) string {
	if b := gitOut(root, "symbolic-ref", "-q", "--short", "HEAD"); strings.HasPrefix(b, "run/") {
		return b
	}
	return "main"
}

// invHook runs between an inventory write's temp file and its rename (a
// test's kill).
var invHook = func() {}

// editInv is the one inventory writer (F83): under a lock on
// work/scratch/executive.lock it reads the inventory ("" when absent), takes
// f's text, and replaces the file whole by a temp file and a rename, so two
// writers never lose each other's line and a kill between the steps leaves
// the old file or the new. f's false writes nothing.
func editInv(root string, f func(string) (string, bool)) error {
	dir := filepath.Join(root, "work", "scratch")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	lk, err := os.OpenFile(filepath.Join(dir, "executive.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer lk.Close()
	if err := syscall.Flock(int(lk.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	p := filepath.Join(dir, "executive.md")
	b, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	s, ok := f(string(b))
	if !ok || s == string(b) {
		return nil
	}
	tmp, err := os.CreateTemp(dir, ".executive-*.md")
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(s)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	invHook()
	return os.Rename(tmp.Name(), p)
}

// dropUnitLine deletes unit's inventory line.
func dropUnitLine(root, unit string) {
	editInv(root, func(b string) (string, bool) {
		var out []string
		for _, l := range strings.Split(strings.TrimRight(b, "\n"), "\n") {
			if f := strings.Fields(l); len(f) == 10 && f[0] == unit {
				continue
			}
			out = append(out, l)
		}
		return strings.Join(out, "\n") + "\n", b != ""
	})
}

// setHeader sets key=val on the inventory header, appending the key when
// the header has none; a "" val drops it.
func setHeader(root, key, val string) {
	editInv(root, func(b string) (string, bool) {
		h, rest, _ := strings.Cut(b, "\n")
		if !strings.HasPrefix(h, "# executive ") {
			return "", false
		}
		return strings.Join(headerSet(strings.Fields(h), key, val), " ") + "\n" + rest, true
	})
}

// headerSet is header words w with key=val, in its place or appended; a ""
// val drops the key.
func headerSet(w []string, key, val string) []string {
	i := slices.IndexFunc(w, func(kv string) bool { return strings.HasPrefix(kv, key+"=") })
	switch {
	case val == "" && i >= 0:
		return slices.Delete(w, i, i+1)
	case val == "":
		return w
	case i >= 0:
		w[i] = key + "=" + val
		return w
	}
	return append(w, key+"="+val)
}

func now() string { return time.Now().UTC().Format("2006-01-02T15:04:05Z") }

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// reviewerRan reports whether session sid's taco log (repo's) holds a
// verifier's SubagentStop.
func reviewerRan(e *env, repo, sid string) bool {
	b, _ := os.ReadFile(logPath(e, repo, sid))
	for _, l := range strings.Split(string(b), "\n") {
		var r struct{ Kind, Event, Atype string }
		if json.Unmarshal([]byte(l), &r) == nil && r.Kind == "event" && r.Event == "SubagentStop" && r.Atype == "verifier" {
			return true
		}
	}
	return false
}

// readinessYAML is text's readiness YAML and its verdict, "" when text holds
// none (F71): it starts at the last line that is verdict: with one of the
// five verdicts (any case, quotes and trailing words trimmed, the line
// rewritten bare) and ends at a code fence or the text's end.
func readinessYAML(text string) (string, string) {
	ls := strings.Split(text, "\n")
	at, v := -1, ""
	for i, l := range ls {
		if m := verdictRE.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			at, v = i, strings.ToUpper(m[1])
		}
	}
	if at < 0 {
		return "", ""
	}
	out := []string{"verdict: " + v}
	for _, l := range ls[at+1:] {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			break
		}
		out = append(out, strings.TrimRight(l, " \t\r"))
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n", v
}

// savedYAML is unit's readiness YAML as the stop gate saved it from its last
// message (work/scratch/yaml-<unit>.md), "" when it saved none.
func savedYAML(root, unit string) string {
	b, _ := os.ReadFile(scratchOf(root, "yaml", unit))
	y, _ := readinessYAML(string(b))
	return y
}

// yamlKeys are a readiness YAML's top-level keys (readiness-report.md).
var yamlKeys = []string{"verdict", "checks", "resolved", "blocked_on", "deferred", "unassessed", "next"}

var topKey = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_-]*):`)

// yamlFaults are what a unit can fix in a GREEN readiness YAML before wait
// clears it: no evidence id for record's tick, a top-level key outside the
// seven (a misspelled blocked_on: would hide its blocker).
// own is the unit's commits.
func yamlFaults(y string, own []string) []string {
	var out []string
	if len(evidenceIDs(yamlKey(y, "checks")+" "+yamlKey(y, "resolved"), own)) == 0 {
		out = append(out, "FAIL yaml: a GREEN cites no evidence id (a run id, commit sha or decision id) under checks: or resolved:")
	}
	for _, l := range strings.Split(y, "\n") {
		if m := topKey.FindStringSubmatch(l); m != nil && !slices.Contains(yamlKeys, m[1]) {
			out = append(out, fmt.Sprintf("FAIL yaml: top-level key %s: is not one of %s", m[1], strings.Join(yamlKeys, ", ")))
		}
	}
	return out
}

// yamlKey is the value of key in a readiness YAML, its continuation lines
// (indented, or a list) joined by spaces.
func yamlKey(y, key string) string {
	var out []string
	in := false
	for _, l := range strings.Split(y, "\n") {
		if v, ok := strings.CutPrefix(l, key+":"); ok {
			in = true
			if v = strings.TrimSpace(v); v != "" && v != "|" && v != ">" {
				out = append(out, v)
			}
			continue
		}
		if in && l != "" && (l[0] == ' ' || l[0] == '\t' || l[0] == '-') {
			out = append(out, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- ")))
			continue
		}
		in = false
	}
	return strings.Join(out, "; ")
}

// writesLine is the text after "Writes:" in the "#### <unit> " block of doc,
// at column 0 or as a "- **Writes:**" bullet (F6).
func writesLine(doc, unit string) (string, bool) {
	f, err := os.Open(doc)
	if err != nil {
		return "", false
	}
	defer f.Close()
	in := false
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		l := s.Text()
		if strings.HasPrefix(l, "#### "+unit+" ") {
			in = true
			continue
		}
		if in && strings.HasPrefix(l, "#") {
			return "", false
		}
		if in && writesRE.MatchString(l) {
			_, w, _ := strings.Cut(l, "Writes:")
			return strings.TrimPrefix(w, "**"), true
		}
	}
	return "", false
}

// outside is the files (relative to r) no token of the Writes: prose names:
// a token names a file by its path from r or from root, a folder above it,
// or, a bare upper-case word, its stem (README names README.md). A token
// naming a repo root names nothing; the doc (the record) is always in scope.
func outside(root, r, doc, writes string, files []string) []string {
	var toks []string
	for _, t := range strings.FieldsFunc(writes, func(c rune) bool { return strings.ContainsRune(" \t,;`()", c) }) {
		t = strings.TrimRight(t, ".:")
		if t == "" {
			continue
		}
		if p := filepath.Clean(abs(root, t)); p == root || p == r {
			continue
		}
		toks = append(toks, t)
	}
	var out []string
	for _, f := range files {
		cands := []string{f, rel(root, filepath.Join(r, f))}
		in := cands[1] == filepath.Clean(doc)
		for _, t := range toks {
			for _, c := range cands {
				stem := strings.TrimSuffix(filepath.Base(c), filepath.Ext(c))
				in = in || c == t || strings.HasPrefix(c, strings.TrimSuffix(t, "/")+"/") ||
					(!strings.ContainsAny(t, "./") && t == strings.ToUpper(t) && t == stem && filepath.Dir(c) == ".")
			}
		}
		if !in {
			out = append(out, f)
		}
	}
	return out
}

// boardLogged reports whether r's board log holds a full run on tree whose
// stages all exited 0 with no SKIP. taco verify logs the run's opener and each
// stage's block, not its result line (A3), so a run is green when it logged
// every stage r's project.json declares (corpus, harness, then each stage;
// a stage NOTRUN after a red one is not logged) and each exited 0.
func boardLogged(r, tree string) bool {
	return loggedRun(r, tree) != ""
}

// loggedRun is the id of the green full run on tree in r's board log, "" if
// none.
func loggedRun(r, tree string) string {
	green := ""
	scanRuns(r, func(id string, ok bool) {
		if ok && strings.HasSuffix(id, "-"+tree) {
			green = id
		}
	})
	return green
}

// lastRun is the id of the last full run in r's board log, "" if none, and
// whether it is green.
func lastRun(r string) (id string, green bool) {
	scanRuns(r, func(i string, ok bool) { id, green = i, ok })
	return id, green
}

// scanRuns calls f with each full run's id in r's board log and whether it
// is green.
func scanRuns(r string, f func(id string, green bool)) {
	b, err := os.ReadFile(filepath.Join(r, "work", "scratch", "verify.log"))
	if err != nil {
		return
	}
	pj := readObj(filepath.Join(r, projectJSON))
	want := 1
	if asMap(pj["corpus"]) != nil {
		want++
	}
	if s, ok := pj["stages"].([]any); ok {
		want += len(s)
	}
	id, on, n := "", false, 0
	ok := true
	end := func() {
		if on {
			f(id, ok && n == want)
		}
	}
	for _, l := range strings.Split(string(b), "\n") {
		if m := runOpener.FindStringSubmatch(l); m != nil {
			end()
			id, on, ok, n = m[1], m[2] == "", true, 0
		} else if m := stageLine.FindStringSubmatch(l); m != nil {
			n++
			ok = ok && m[1] == "0"
		} else if skipLine.MatchString(l) {
			ok = false
		}
	}
	end()
}

// runBoard runs r's board, `taco verify` in process, and returns "" when it
// is green, else its last line.
func runBoard(r string) string {
	var out bytes.Buffer
	if cmdVerify(&env{nil, &out, &out, r, os.Getenv}, nil) == exitOK {
		return ""
	}
	return "no green run on the tree as it stands in the board log, and the board run now is red: " + lastNonEmpty(out.String())
}

// strays are exit's FAIL lines for the branches and remotes of checkout r
// (on br; cb is a parallel unit's parent checkout branch, else ""): a live
// loop's run/<id> and a live parallel unit's unit/… are checked out in a
// linked worktree (every entry of the list but the first). spawn's
// precondition refuses the same (F93).
func strays(r, br, cb string) []string {
	var loops, units []string
	n := 0
	for _, l := range strings.Split(gitOut(r, "worktree", "list", "--porcelain"), "\n") {
		if strings.HasPrefix(l, "worktree ") {
			n++
		}
		if b, ok := strings.CutPrefix(l, "branch refs/heads/"); ok && n > 1 {
			if strings.HasPrefix(b, "run/") {
				loops = append(loops, b)
			} else if strings.HasPrefix(b, "unit/") {
				units = append(units, b)
			}
		}
	}
	okb := map[string]bool{"main": true, br: true, cb: true}
	for _, b := range append(append([]string{}, loops...), units...) {
		okb[b] = true
	}
	okr := map[string]bool{"origin/HEAD": true, "origin": true, "origin/main": true, "origin/" + cmp.Or(cb, br): true}
	for _, b := range loops {
		okr["origin/"+b] = true
	}
	var out []string
	for _, k := range []struct {
		check, refs string
		ok          map[string]bool
	}{{"branches", "refs/heads", okb}, {"remotes", "refs/remotes", okr}} {
		var stray []string
		for _, b := range strings.Fields(gitOut(r, "for-each-ref", "--format=%(refname:short)", k.refs)) {
			if !k.ok[b] {
				stray = append(stray, b)
			}
		}
		if len(stray) > 0 {
			out = append(out, k.check+": stray: "+strings.Join(stray, " "))
		}
	}
	return out
}

// liveInCwd is the first inventory unit line whose repo is name and whose
// session herdr does not report gone (F14: a unit ended by hand keeps its
// line), "" if none.
func liveInCwd(e *env, root, name string) string {
	b, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "executive.md"))
	for _, l := range strings.Split(string(b), "\n") {
		if u := strings.Fields(l); len(u) == 10 && !strings.HasPrefix(u[0], "#") && u[0] != "loop" && u[4] == name && agentStatus(e, u[1]) != "gone" {
			return u[0]
		}
	}
	return ""
}
