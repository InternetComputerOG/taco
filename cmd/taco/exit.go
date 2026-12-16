package main

// taco exit: a unit's clean-exit
// checks as one call, and on a clean pass with --end, the landing and the
// end. No tick check; scope reads the step's Writes:; the
// board is found by the tree as it stands in the board log, or run; a child on its own harness is boarded by the root's last run. Under a header that names its doc= the unit's line
// gives the rest, the stop gate's saved YAML is read, a review point wants
// its reviewer, and
// --end deletes the line; the Stop gate's end check runs the same checks.

import (
	"bytes"
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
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
	logF := fs.String("log", "", "`<text>`: the record's --log, kept in its args file")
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
	if (*record || *logF != "") && endA == "" {
		return badUsage(e, "exit", "exit", "--record and --log follow a clean --end")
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
	// last message: one reader, never the transcript.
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
	// The exit has passed; until the record lands, wait retries it
	// from this file and never spawns the unit again, --record typed or not
	// (an ended unit with no args file would read as startable). It is
	// written before the end, so a kill between them leaves the record
	// pending, not a finished unit to respawn.
	pend := filepath.Join(root, "work", "scratch", "record-"+x.unit+".args")
	var ra []string
	if hd["doc"] != "" {
		ra = []string{x.unit}
		if len(out) > 0 {
			ra = append(ra, "--outside", strings.Join(out, ","))
		}
		if x.line != nil {
			ra = append(ra, "--sid", x.line[3])
		}
		if *logF != "" {
			ra = append(ra, "--log", *logF)
		}
		os.MkdirAll(filepath.Dir(pend), 0o755)
		if err := renameWrite(pend, strings.Join(ra, "\n")+"\n"); err != nil {
			fmt.Fprintf(e.stdout, "FAIL exit %s: %s; nothing ended\n", x.unit, err)
			return exitFail
		}
	}
	if endSession(e, []string{endA, endP}, true) != exitOK {
		if ra != nil {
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
	// Under a doc= header taco owns the state file.
	if x.line != nil {
		if b := x.line[8]; b != "-" && !filepath.IsAbs(b) && !strings.Contains("/"+b+"/", "/../") {
			os.Remove(filepath.Join(root, b))
		}
		os.Remove(filepath.Join(root, "work", "scratch", "baseline-"+x.unit+".txt"))
		os.Remove(scratchOf(root, "last", x.unit))
		dropUnitLine(root, x.unit)
		dropTmp(e, map[string]string{x.line[3]: root}, 0)
		setHeader(root, "progress", now())
	}
	fmt.Fprintln(e.stdout, ok+" ended="+endA)
	if *record {
		return cmdRecord(e, ra) // record removes the args file once its tail is done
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
	if c, ok := strings.CutSuffix(repo, "--"+slugOf(x.unit)); ok && repoDir(x.root, c) != "" {
		repo, x.wt = c, true
	}
	if x.r = repoDir(x.root, repo); x.r != "" {
		if pp, err := filepath.EvalSymlinks(x.r); err == nil {
			x.r = pp
		}
	} else {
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

// repoDir is the checkout a line's <repo> basename names: root or a
// `children` root, as written; else "". taco check and spawn refuse a
// basename two of them share, so it names one.
func repoDir(root, repo string) string {
	for _, p := range repoRoots(root) {
		if filepath.Base(p) == repo || filepath.Base(realPath(p)) == repo {
			return p
		}
	}
	return ""
}

// repoRoots is root and its `children` roots, as written.
func repoRoots(root string) []string {
	return append([]string{root}, slices.Collect(maps.Values(children(readObj(filepath.Join(root, projectJSON)), root)))...)
}

// unitDir is the checkout a line's <repo> names: repoDir's, else a worktree
// of one (`<its basename>--<slug>`, beside it); "" for none. Exit, the gate,
// commit, record and the wait read a line's repo by it.
func unitDir(root, repo string) string {
	if d := repoDir(root, repo); d != "" {
		return d
	}
	for _, p := range repoRoots(root) {
		if strings.HasPrefix(repo, filepath.Base(p)+"--") {
			return filepath.Join(filepath.Dir(p), repo)
		}
	}
	return ""
}

// baseClash is two of root and its `children` roots that share a
// basename, which a line's <repo> could not tell apart: "" when none do.
func baseClash(root string) string {
	seen := map[string]string{filepath.Base(root): "this checkout"}
	ch := children(readObj(filepath.Join(root, projectJSON)), root)
	for _, n := range slices.Sorted(maps.Keys(ch)) {
		b := filepath.Base(ch[n])
		if o := seen[b]; o != "" {
			return fmt.Sprintf("%s and children.%s share the basename %s, which a unit's line names its repo by: rename a folder, or drop one from children", o, n, b)
		}
		seen[b] = "children." + n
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
	// The unit's commits (a subject, never a body line, names them), walked
	// from origin/main off main, from its checkout's branch in a worktree.
	rng := "HEAD"
	if x.wt {
		rng = x.cb + "..HEAD"
	} else if br != "main" && gitOut(r, "rev-parse", "-q", "--verify", "origin/main") != "" {
		rng = "origin/main..HEAD"
	}
	hs := unitCommits(r, pfx, unit, rng)

	// subject: a commit after the unit's newest one that touches a path not a
	// record path is not the unit's last word, and FAILs naming it; a record
	// commit after it (the coordinator's, beside the unit or after its end)
	// does not. A unit with no commit passes here; porcelain reads its Writes:.
	isRec := func(p string) bool {
		return r == x.root && (p == filepath.Clean(x.doc) || recordPath(e, x.root, realPath(filepath.Join(r, p))))
	}
	recOnly := true // every commit after the unit's newest touches record paths only
	if ahead && len(hs) > 0 {
		var c string
		for _, l := range strings.Split(gitOut(r, "log", "--format=%x00%h %s", "--name-only", "--diff-merges=first-parent", hs[0]+"..HEAD"), "\n") {
			if s, ok := strings.CutPrefix(l, "\x00"); ok {
				c = s
			} else if l != "" && recOnly && !isRec(l) {
				recOnly = false
				fail("subject", fmt.Sprintf("commit %s after the unit's newest \"%s %s:\" commit touches %s, not a record path", c, pfx, unit, l))
			}
		}
	}

	// The unit's files: its commits' (a merge's are only those it changed
	// against both parents, not what it merged in); a parallel unit's net
	// tree diff.
	var files []string
	if x.wt {
		files = strings.Fields(gitOut(r, "diff", "--name-only", x.cb, "HEAD"))
	} else if len(hs) > 0 {
		seen := map[string]bool{}
		for _, f := range strings.Fields(gitOut(r, append([]string{"log", "--no-walk=unsorted", "--name-only", "--format=", "--diff-merges=combined"}, hs...)...)) {
			if !seen[f] {
				seen[f] = true
				files = append(files, f)
			}
		}
		sort.Strings(files)
	}

	// scope: the files outside the step's Writes: line, listed for the
	// executive to read against the YAML's resolved:, never a failure.
	// A unit with no file here (it committed in a child) has nothing to read.
	var out []string
	d, _ := readPlan(abs(x.root, x.doc))
	b := d.findOr(unit)
	wok := b != nil && b.writes
	if len(files) > 0 {
		switch t := d.passOf(unit); {
		case b == nil && t != nil:
			fail("scope", passLine(unit, t))
		case !wok:
			fail("scope", fmt.Sprintf("no Writes: line in the \"#### %s \" block of %s", unit, x.doc))
		default:
			if out = outside(cmp.Or(b.dir, x.root), r, abs(x.root, x.doc), b.wtext, files); len(out) > 0 && !gate {
				fmt.Fprintln(e.stdout, "outside="+strings.Join(out, ","))
			}
		}
	}

	// The restore: a record's change to a record path the unit's Writes:
	// names waits at HEAD while the unit lives, so two writers never edit
	// the file at once; it is brought to the disk
	// before porcelain reads it, so it is not read as the unit's. In the Stop
	// gate always (the unit's own session), in taco exit only while the
	// unit's agent is not working (never under its editor).
	if wok && r == x.root && (gate || x.line == nil || agentStatus(e, x.line[1]) != "working") {
		h := gitOut(r, "rev-parse", "HEAD")
		for _, p := range recordFiles(coordRoot(e, x.root)) {
			if covers(b.paths, realPath(abs(r, p))) {
				if err := restore(r, h, p); err != nil {
					fail("porcelain", "the restore of "+p+": "+err.Error())
				}
			}
		}
	}

	// porcelain: every record path is the coordinator's unless Writes: names
	// it; any other path outside Writes: the unit did not commit is not its
	// own to clean.
	var beyond, foreign []string
	st, _ := exec.Command("git", "-C", r, "status", "--porcelain").Output()
	for _, l := range strings.Split(string(st), "\n") {
		if len(l) < 4 {
			continue
		}
		// The baseline names a path or a porcelain line (` M <path>`).
		p, ok := l[3:], false
		for _, bl := range x.baseline {
			if porcelainLine.MatchString(bl) {
				bl = bl[3:]
			}
			ok = ok || strings.HasPrefix(p, bl)
		}
		named := wok && covers(b.paths, realPath(filepath.Join(r, p)))
		switch {
		case ok:
		// A loop's merge unit names them as its record (loops.md §6)
		// and commits none, so they stay the coordinator's beside it too.
		case isRec(p) && (!named || strings.HasPrefix(unit, "M-")):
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

	// review: at a review point, the verifier's SubagentStop in the unit's
	// log since its start.
	if x.line != nil && b != nil && (b.review || b.skill == "/settle") && !reviewerRan(e, x.line[4], x.line[3], x.line[5]) {
		fail("review", unit+" is a review point and its log holds no verifier SubagentStop since its start, or that verifier started again: run the verifier agent over the diff since the review base (/implement §6; in a child, the kickoff's review line)")
	}

	// board: a green full run on the tree as it stands (the key
	// taco verify logs it under) in the board log, else run the board now, but
	// not while another check fails.
	// A child on its own harness is boarded the same way, by the
	// child_harness.<n>.board its coordinating root names (taco verify --root).
	// A unit with no commit has no board check of its own; one whose later
	// commits touch record paths only is boarded by its newest commit's tree.
	ahead = ahead && len(hs) > 0
	if ahead {
		tree, own := treeKey(r), ""
		if recOnly {
			own = gitOut(r, "rev-parse", hs[0]+"^{tree}")
		}
		switch {
		case len(tree) >= 12 && boardLogged(r, tree[:12]):
		case len(own) >= 12 && boardLogged(r, own[:12]):
		case gate:
			fail("board", "no green full run on the tree as it stands in work/scratch/verify.log: close with taco commit")
		case fails > 0:
			fmt.Fprintln(e.stdout, "SKIP board: no green run on the tree as it stands in the board log, and none is run while another check fails")
		default:
			if why := runBoard(x.root, r); why != "" {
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

// dirtyWrites is the paths porcelain lists in x.r that the unit's Writes:
// names (the gate's remedy commits them).
func (x *exitRun) dirtyWrites() []string {
	d, _ := readPlan(abs(x.root, x.doc))
	b := d.findOr(x.unit)
	if b == nil || !b.writes {
		return nil
	}
	var out []string
	st, _ := exec.Command("git", "-C", x.r, "status", "--porcelain").Output()
	for _, l := range strings.Split(string(st), "\n") {
		if len(l) > 3 && covers(b.paths, realPath(filepath.Join(x.r, l[3:]))) {
			out = append(out, l[3:])
		}
	}
	return out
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

// editInv is the one inventory writer: under a lock on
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

// reviewerRan reports whether session sid's taco log (repo's) holds, since
// since (a unit line's started, "" for all), a verifier's SubagentStop with no
// later start of that agent (an interim stop is not its report).
func reviewerRan(e *env, repo, sid, since string) bool {
	b, _ := os.ReadFile(logPath(e, repo, sid))
	ran := false
	last := ""
	for _, l := range strings.Split(string(b), "\n") {
		var r struct{ T, Kind, Event, Atype, Aid string }
		if json.Unmarshal([]byte(l), &r) != nil || r.Kind != "event" || r.Atype != "verifier" || len(r.T) >= 19 && r.T[:19]+"Z" < since {
			continue
		}
		switch {
		case r.Event == "SubagentStop":
			ran, last = true, r.Aid
		case r.Event == "SubagentStart" && r.Aid == last:
			ran = false
		}
	}
	return ran
}

// readinessYAML is text's readiness YAML and its verdict, "" when text holds
// none: it starts at the last line that is verdict: with one of the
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
var yamlKeys = []string{"verdict", "checks", "resolved", "findings", "blocked_on", "deferred", "unassessed", "next"}

var topKey = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_-]*):`)

// yamlFaults are what a unit can fix in a GREEN readiness YAML before wait
// clears it: no evidence id for record's tick, a top-level key outside the
// eight (a misspelled blocked_on: would hide its blocker), a finding that
// names no route (the executive routes each by it).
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
	for i, f := range yamlItems(y, "findings") {
		if !findingRoute.MatchString(f) {
			out = append(out, fmt.Sprintf("FAIL yaml: findings: item %d names no route 1-4", i+1))
		}
	}
	return out
}

// yamlKey is the value of key in a readiness YAML, its list items joined by
// "; " (yamlItems).
func yamlKey(y, key string) string {
	return strings.Join(yamlItems(y, key), "; ")
}

// blockScalar is a folded or literal block scalar's header: `>` or `|`, with
// an optional indentation digit and chomping sign in either order.
var blockScalar = regexp.MustCompile(`^[|>]([1-9][+-]?|[+-][1-9]?)?$`)

// yamlItems is key's value in a readiness YAML as text: each list item one
// string, a scalar one string. A wrapped line continues its item with a space;
// a folded block scalar (`>`, `>-`, …) is its lines folded so, a blank line
// kept as a line break; a literal one (`|`, `|-`, …) keeps its line breaks;
// either reads the same chomped or not, with no trailing break.
func yamlItems(y, key string) []string {
	var out []string
	in, block, folded := false, false, false
	var buf []string // a block scalar's lines, its indentation still on them
	flush := func() {
		if !block {
			return
		}
		ind := -1
		for _, l := range buf {
			if t := strings.TrimLeft(l, " \t"); t != "" && (ind < 0 || len(l)-len(t) < ind) {
				ind = len(l) - len(t)
			}
		}
		text := ""
		for _, l := range buf {
			if ind >= 0 && len(l) >= ind {
				l = l[ind:]
			} else {
				l = strings.TrimSpace(l)
			}
			switch {
			case !folded:
				text += "\n" + l
			case l == "":
				text += "\n"
			case strings.HasSuffix(text, "\n"):
				text += l
			default:
				text += " " + l
			}
		}
		if text = strings.TrimSpace(text); text != "" {
			out = append(out, text)
		}
		block, buf = false, nil
	}
	// item starts a list item or the key's own value v: a block scalar's
	// header opens its lines, anything else is the item's text.
	item := func(v string) {
		if blockScalar.MatchString(v) {
			block, folded = true, v[0] == '>'
			return
		}
		if v != "" {
			out = append(out, v)
		}
	}
	for _, l := range strings.Split(y, "\n") {
		if v, ok := strings.CutPrefix(l, key+":"); ok {
			flush()
			in = true
			item(strings.TrimSpace(v))
			continue
		}
		if !in {
			continue
		}
		indented := l != "" && (l[0] == ' ' || l[0] == '\t')
		t := strings.TrimSpace(l)
		switch {
		case block && (indented || t == ""):
			buf = append(buf, l)
		case t == "":
		case indented && !strings.HasPrefix(t, "- ") && t != "-" && len(out) > 0:
			out[len(out)-1] += " " + t // a wrapped line
		case indented || l[0] == '-':
			flush()
			item(strings.TrimSpace(strings.TrimPrefix(t, "-")))
		default:
			flush()
			in = false
		}
	}
	flush()
	for i, s := range out { // a quoted scalar is its text
		if len(s) > 1 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
			if u, err := strconv.Unquote(s); err == nil && s[0] == '"' {
				out[i] = u
			} else {
				out[i] = s[1 : len(s)-1]
			}
		}
	}
	return out
}

// porcelainLine is a `git status --porcelain` line: two status columns, a space.
var porcelainLine = regexp.MustCompile(`^[ MTADRCU?!]{2} `)

// outside is the files (relative to r) the Writes: text does not name, its
// list read from root (the block's Session: directory, else the doc's
// checkout) as the doc reader does (writesList); the doc (the record) is
// always in scope.
func outside(root, r, doc, writes string, files []string) []string {
	ps, _ := writesList(root, abs(root, doc), writes)
	ps = append(ps, realPath(abs(root, doc)))
	rr := realPath(r)
	var out []string
	for _, f := range files {
		if !covers(ps, realPath(filepath.Join(rr, f))) {
			out = append(out, f)
		}
	}
	return out
}

// boardLogged reports whether r's board log holds a full run on tree whose
// stages all exited 0 with no SKIP. taco verify logs the run's opener and each
// stage's block, not its result line, so a run is green when it logged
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

// scanRuns calls f with each full run's id in r's board log and whether it
// is green.
func scanRuns(r string, f func(id string, green bool)) {
	b, err := os.ReadFile(filepath.Join(r, "work", "scratch", "verify.log"))
	if err != nil {
		return
	}
	pj := readObj(filepath.Join(r, projectJSON))
	want := 1 // harness; a child on its own harness logs its one board stage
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

// runBoard runs r's board, `taco verify --root r` in process from the
// coordinating root (whose child_harness names a child's board), and returns
// "" when it is green, else its last line.
func runBoard(root, r string) string {
	var out bytes.Buffer
	if cmdVerify(&env{nil, &out, &out, root, os.Getenv}, []string{"--root", r}) == exitOK {
		return ""
	}
	return "no green run on the tree as it stands in the board log, and the board run now is red: " + lastNonEmpty(out.String())
}

// strays are exit's FAIL lines for the branches and remotes of checkout r
// (on br; cb is a parallel unit's parent checkout branch, else ""): a live
// loop's run/<id> and a live parallel unit's unit/… are checked out in a
// linked worktree (every entry of the list but the first). spawn's
// precondition refuses the same. A branch whose merge into main changes
// nothing (a squash-merged one) is not stray. remotes reads origin/run/ and
// origin/unit/ alone, the branches a run pushes: one the run never made (a
// cloud task's) is not its to merge or drop (H.2).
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
	mt := gitOut(r, "rev-parse", "main^{tree}")
	var out []string
	for _, k := range []struct {
		check, refs string
		ok          map[string]bool
	}{{"branches", "refs/heads", okb}, {"remotes", "refs/remotes", okr}} {
		var stray []string
		for _, b := range strings.Fields(gitOut(r, "for-each-ref", "--format=%(refname:short)", k.refs)) {
			if k.refs == "refs/remotes" && !strings.HasPrefix(b, "origin/run/") && !strings.HasPrefix(b, "origin/unit/") {
				continue
			}
			if !k.ok[b] && (mt == "" || gitOut(r, "merge-tree", "--write-tree", "main", b) != mt) {
				stray = append(stray, b)
			}
		}
		if len(stray) == 0 {
			continue
		}
		fix := "git -C " + r + " branch -D " + strings.Join(stray, " ")
		if k.refs == "refs/remotes" {
			fix = "git -C " + r + " push origin --delete"
			for _, b := range stray {
				fix += " " + strings.TrimPrefix(b, "origin/")
			}
		}
		out = append(out, k.check+": stray: "+strings.Join(stray, " ")+" (merge it into main, or drop it: "+fix+")")
	}
	return out
}

// liveInCwd is the first inventory unit line whose repo is name and whose
// session herdr does not report gone (a unit ended by hand keeps its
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
