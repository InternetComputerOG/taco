package main

// taco start-loop, teardown and wait's loop events (REFERENCE.md Run): the
// conductor's parallel loops (lifecycle §9.2, §9.6, §9.8). The layout is harness-spec §15's, computed once here.

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	iofs "io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

var (
	childEntry = regexp.MustCompile(`^(\.\./)+[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
	boPath     = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*\.md$`)
	askID      = regexp.MustCompile(`^[a-z0-9-]{1,16}$`)
	serialOnly = regexp.MustCompile(`\bserial\b`) // a mark on the brief's Entry line, not its prose
	originSlug = regexp.MustCompile(`([^/:]+)/([^/]+)$`)
	answered   = regexp.MustCompile(`(?m)^answer `)
	sentence   = regexp.MustCompile(`[.;!?](\s|$)|\n\s*\n`)
	negated    = regexp.MustCompile(`\b(not|no|nothing|never|none|nobody|neither|nor)\b|n't`)
	abbrev     = regexp.MustCompile(`\b(e\.g|i\.e|etc|cf|vs)\.`)
	clauseEnd  = regexp.MustCompile(`[,:—()]|\b(so|but|while|because|though|although|which|whereas)\b`)
)

// layout is a loop's run directory and, per repo (the parent first), its
// path in it and the checkout it is cut from.
type layout struct {
	dir         string
	rels, repos []string
	prefix, bo  string
}

// loopLayout is harness-spec §15's layout for run and the named children; a
// non-empty second value is the refusal.
func loopLayout(root, run string, kids []string) (layout, string) {
	var l layout
	if !runName.MatchString(run) {
		return l, fmt.Sprintf("run id `%s` is not 1-8 of [a-z0-9]", run)
	}
	pj := readObj(filepath.Join(root, projectJSON))
	if l.prefix, _ = pj["prefix"].(string); l.prefix == "" {
		return l, "no prefix in " + projectJSON
	}
	if l.bo, _ = pj["build_order"].(string); l.bo == "" {
		return l, "no build_order in " + projectJSON + ": a loop runs a row of the build order it names (harness-spec.md §15)"
	}
	if !boPath.MatchString(l.bo) || strings.Contains("/"+l.bo+"/", "/../") {
		return l, "build_order in " + projectJSON + " is `" + l.bo + "`: a root-relative .md path"
	}
	k, ups, rests := 1, []int{}, []string{}
	l.repos = []string{root}
	cs := asMap(pj["children"])
	for _, c := range kids {
		en, _ := cs[c].(string)
		if en == "" {
			return l, "child `" + c + "` is not in " + projectJSON + " children"
		}
		why := fmt.Sprintf("children[%q] is `%s`: a loop needs a relative path, `../` steps then plain names, outside this checkout (harness-spec.md §15)", c, en)
		if !childEntry.MatchString(en) || strings.Contains("/"+en+"/", "/./") {
			return l, why
		}
		n, r := 0, en
		for strings.HasPrefix(r, "../") {
			r, n = r[3:], n+1
		}
		if strings.Contains("/"+r+"/", "/../") {
			return l, why
		}
		a := filepath.Join(root, en)
		if !isDir(a) {
			return l, "child " + c + ": no checkout at " + a
		}
		if strings.HasPrefix(root+"/", a+"/") {
			return l, why + "; it is this checkout or above it"
		}
		if strings.HasPrefix(a+"/", root+"/") {
			return l, why + "; it is inside this checkout"
		}
		k = max(k, n)
		ups, rests, l.repos = append(ups, n), append(rests, r), append(l.repos, a)
	}
	up := func(p string, n int) string {
		for range n {
			p = filepath.Dir(p)
		}
		return p
	}
	if k > len(strings.Split(strings.Trim(root, "/"), "/")) {
		return l, "a child climbs above /"
	}
	base := up(root, k)
	l.dir = filepath.Join(base, l.prefix+"-"+run)
	l.rels = []string{rel(base, root)}
	for i := range kids {
		l.rels = append(l.rels, filepath.Join(rel(base, up(root, ups[i])), rests[i]))
	}
	for i, a := range l.rels {
		for _, b := range l.rels[i+1:] {
			if strings.HasPrefix(a+"/", b+"/") || strings.HasPrefix(b+"/", a+"/") {
				return l, fmt.Sprintf("child paths %s and %s nest: each repo needs its own worktree", a, b)
			}
		}
	}
	return l, ""
}

// inventory is work/scratch/executive.md's lines.
func inventory(root string) []string {
	b, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "executive.md"))
	return strings.Split(string(b), "\n")
}

// --- start-loop -----------------------------------------------------------------

func cmdStartLoop(e *env, args []string) int {
	fs := flag.NewFlagSet("start-loop", flag.ContinueOnError)
	paths := fs.Bool("paths", false, "print the layout (`dir <run dir>`, then `<path> <repo>` per repo) and exit")
	var kids []string
	fs.Func("child", "`<name>`: a children key the run needs; repeatable", func(k string) error { kids = append(kids, k); return nil })
	pos, code, stop := parse(e, "start-loop", fs, args, 1, 2)
	if stop {
		return code
	}
	bad := func(m string) int { return usage(e, "start-loop", m) }
	if *paths != (len(pos) == 1) {
		return bad("takes <run> <conductor>, or --paths <run>")
	}
	root := projectRoot(e, false)
	if root == "" {
		return bad("no " + projectJSON + " above " + e.cwd)
	}
	run := pos[0]
	l, msg := loopLayout(root, run, kids)
	if msg != "" {
		return bad(msg)
	}
	if *paths {
		fmt.Fprintln(e.stdout, "dir "+l.dir)
		for i, r := range l.rels {
			fmt.Fprintln(e.stdout, r+" "+l.repos[i])
		}
		return exitOK
	}
	cond := pos[1]
	if !agentName.MatchString(cond) {
		return bad("conductor `" + cond + "` is not a herdr name")
	}
	for _, c := range []string{"git", "herdr"} {
		if _, err := exec.LookPath(c); err != nil {
			return bad(c + " is missing")
		}
	}
	ws := e.getenv("HERDR_WORKSPACE_ID")
	if ws == "" {
		return bad("HERDR_WORKSPACE_ID is empty: start from inside herdr")
	}
	name := l.prefix + "-" + run + "-architect"
	if !agentName.MatchString(name) {
		return bad(fmt.Sprintf("name `%s` is not a herdr name (at most 32 of [a-z0-9_-])", name))
	}
	// Live loops, each run once: the inventory's loop lines and the run/<run>
	// worktrees of this checkout under its own run directories.
	live := map[string]bool{}
	for _, ln := range inventory(root) {
		if f := strings.Fields(ln); len(f) > 1 && f[0] == "loop" {
			live[f[1]] = true
		}
	}
	base, w, n := filepath.Dir(l.dir), "", 0
	for _, ln := range strings.Split(gitOut(root, "worktree", "list", "--porcelain"), "\n") {
		if p, ok := strings.CutPrefix(ln, "worktree "); ok {
			w, n = p, n+1
		} else if r, ok := strings.CutPrefix(ln, "branch refs/heads/run/"); ok && n > 1 && strings.HasPrefix(w, filepath.Join(base, l.prefix+"-"+r)+"/") {
			live[r] = true
		}
	}
	if len(live) >= maxLoops {
		return bad(fmt.Sprintf("%d loops are live (loop lines and run/<run> worktrees): at most %d loops run at once", len(live), maxLoops))
	}
	if exists(l.dir) {
		return bad("the run directory " + l.dir + " exists")
	}
	for _, r := range l.repos {
		if _, err := git(r, "fetch", "-q", "origin"); err != nil {
			return bad(r + ": git fetch origin failed")
		}
		if b := gitOut(r, "rev-parse", "--abbrev-ref", "HEAD"); b != "main" {
			return bad(fmt.Sprintf("%s is on %s, not main", r, or(b)))
		}
		if p, err := git(r, "status", "--porcelain"); err != nil || p != "" {
			return bad(r + " is dirty: commit or name what is there first")
		}
		if lv := strings.Join(strings.Fields(gitOut(r, "rev-list", "--left-right", "--count", "main...origin/main")), " "); lv != "0 0" {
			return bad(fmt.Sprintf("%s: main...origin/main is %s, not 0 0", r, or(lv)))
		}
		if _, err := git(r, "show-ref", "-q", "--verify", "refs/heads/run/"+run); err == nil {
			return bad(r + ": run/" + run + " exists locally")
		}
		if _, err := git(r, "ls-remote", "-q", "--exit-code", "--heads", "origin", "run/"+run); err == nil {
			return bad(r + ": run/" + run + " exists on origin")
		}
	}
	md, _ := git(root, "show", "origin/main:"+l.bo)
	st := runStatus(md, run)
	switch st {
	case "!nostatus":
		return bad("origin/main's " + l.bo + " Runs table has no `status` column (ends.md §4)")
	case "running", "planned":
	default:
		return bad(fmt.Sprintf("origin/main's %s row for %s reads `%s`, not planned or running (loops.md §2)", l.bo, run, or(st)))
	}
	if line := herdrReady(e, name); line != "" {
		return bad(line)
	}
	flags, err := sessionFlags(root, "architect")
	if err != nil {
		return bad(err.Error())
	}

	// lifecycle §9.2 step 1: the row set running with its change-log
	// line, committed by name and pushed, so the branch is cut from a main
	// that already says so. main is level with origin/main (checked above).
	if st == "planned" {
		nb, ok := setRunRunning(md, run, fmt.Sprintf("- %s · %s, start-loop · row `%s` set `running`, doc `work/plans/%s-implementation.md` · started as a loop by taco start-loop (loops.md §2)", time.Now().Format("2006-01-02"), cond, run, run))
		if !ok {
			return bad("no row for " + run + " in " + l.bo + "'s Runs table")
		}
		// The write checks a merge hold under executive.lock, as taco
		// hold's take does, so no row commit lands under a hold.
		var held []string
		werr := editInv(root, func(b string) (string, bool) {
			if held = mergeHold(b); held == nil {
				err = os.WriteFile(filepath.Join(root, l.bo), []byte(nb), 0o644)
			}
			return "", false
		})
		if held != nil {
			return bad(fmt.Sprintf("%s%s pane=%s holds this project's spawns since %s (taco hold); start the loop after its release", errHeld, held[1], held[2], held[3]))
		}
		if werr != nil || err != nil {
			return bad(fmt.Sprintf("the row's write failed: %v %v", werr, err))
		}
		if out, err := exec.Command("git", "-C", root, "commit", "-q", "-m", "Build order: row "+run+" running (taco start-loop)", "--", l.bo).CombinedOutput(); err != nil {
			git(root, "checkout", "--", l.bo)
			return bad("the row's commit failed: " + strings.TrimSpace(string(out)))
		}
		if out, err := exec.Command("git", "-C", root, "push", "-q", "origin", "main").CombinedOutput(); err != nil {
			fmt.Fprintf(e.stdout, "FAIL push: %s (left: the row's commit %s on main, unpushed)\n", strings.TrimSpace(string(out)), gitOut(root, "rev-parse", "--short", "HEAD"))
			return exitFail
		}
		fmt.Fprintf(e.stdout, "OK row %s running commit=%s\n", run, gitOut(root, "rev-parse", "--short", "HEAD"))
	}
	undo := "taco teardown " + run + " --undo"
	for _, k := range kids {
		undo += " --child " + k
	}
	left := []string{}
	if st == "planned" {
		left = append(left, "row "+run+" running on main")
	}
	fail := func(step, why string) int {
		fmt.Fprintf(e.stdout, "FAIL %s: %s (left: %s; run %s)\n", step, why, or(strings.Join(left, ", ")), undo)
		return exitFail
	}
	if err := os.Mkdir(l.dir, 0o755); err != nil {
		return fail("mkdir", err.Error())
	}
	left = append(left, l.dir)
	par := filepath.Join(l.dir, l.rels[0])
	if err := os.MkdirAll(filepath.Dir(par), 0o755); err != nil {
		return fail("mkdir", err.Error())
	}
	out, err := herdr(e, "worktree", "create", "--cwd", root, "--branch", "run/"+run, "--base", "origin/main", "--path", par, "--label", l.prefix+"-"+run, "--no-focus")
	if err != nil {
		return fail("worktree", out)
	}
	var wc struct {
		Result struct {
			Workspace struct {
				ID string `json:"workspace_id"`
			} `json:"workspace"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(out), &wc); wc.Result.Workspace.ID == "" {
		return fail("worktree", "no workspace id in: "+out)
	}
	lws := wc.Result.Workspace.ID
	left = append(left, "workspace "+lws)
	// spawn's precondition wants an upstream in every loop checkout;
	// teardown deletes it.
	if out, err := exec.Command("git", "-C", par, "push", "-q", "-u", "origin", "run/"+run).CombinedOutput(); err != nil {
		return fail("push", strings.TrimSpace(string(out)))
	}
	for i, r := range l.rels[1:] {
		p := filepath.Join(l.dir, r)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return fail("child-worktree", err.Error())
		}
		if out, err := exec.Command("git", "-C", l.repos[i+1], "worktree", "add", "-q", "--no-track", "-b", "run/"+run, p, "origin/main").CombinedOutput(); err != nil {
			return fail("child-worktree", strings.TrimSpace(string(out)))
		}
		left = append(left, p)
		if out, err := exec.Command("git", "-C", p, "push", "-q", "-u", "origin", "run/"+run).CombinedOutput(); err != nil {
			return fail("child-push", strings.TrimSpace(string(out)))
		}
	}
	// The grant (herdr-loop §1): the loop checkout's children that exist,
	// which are the --child worktrees just made, granted at the lean start.
	tl := roleTools(e, "architect", par)
	if flags, err = leanFlags(e, flags, "architect", grant(e, par, "", par), par, tl); err != nil {
		return fail("settings", err.Error())
	}
	ap := fmt.Sprintf("An executive named %s conducts loops on main; it directs nothing here. This checkout is the parallel loop for run %s on branch run/%s, governed by .claude/skills/executive/references/loops.md. This session may sign off its run's doc where its brief or the build order's How to use delegates it, then kick it off itself.", cond, run, run)
	s := start{name: name, tier: "architect", ws: lws, cwd: par, flags: flags, remote: true, ap: ap + sentences23(e) + tl.told(),
		prompt: fmt.Sprintf("/architect run %s: your brief is run %s's brief in %s, its brief cell or, with none, its ### %s section; read it verbatim as your brief.", run, run, l.bo, run)}
	pane, sid, _, step, why := startSession(e, s)
	if pane != "-" {
		left = append(left, "pane "+pane)
	}
	if step == "agent-prompt" {
		left = append(left, "session "+name)
	}
	if step != "" {
		return fail(step, why)
	}
	// The loop line, <seen> empty.
	ln := fmt.Sprintf("loop %s %s %s %s -\n", run, lws, l.dir, or(strings.Join(kids, ",")))
	if err := editInv(root, func(b string) (string, bool) {
		if b != "" && !strings.HasSuffix(b, "\n") {
			b += "\n"
		}
		return b + ln, true
	}); err != nil {
		return fail("loop-line", err.Error())
	}
	fmt.Fprintf(e.stdout, "OK start-loop %s ws=%s dir=%s architect=%s sid=%s children=%s%s\n", run, lws, l.dir, name, sid, or(strings.Join(kids, ",")), tl.note())
	return exitOK
}

// setRunRunning is md with run's Runs row set running (and its doc cell,
// where the table has one, the run's doc), and change appended to the
// Change log section (made when there is none).
func setRunRunning(md, run, change string) (string, bool) {
	ls := strings.Split(md, "\n")
	rc, sc, dc, done := -1, -1, -1, false
	from := max(slices.Index(ls, "## Runs"), 0) // runTable's table
	for i, ln := range ls {
		if i < from {
			continue
		}
		t := strings.TrimSpace(ln)
		if !strings.HasPrefix(t, "|") {
			if rc >= 0 {
				break
			}
			continue
		}
		cells := strings.Split(strings.Trim(t, "|"), "|")
		for j := range cells {
			cells[j] = strings.TrimSpace(cells[j])
		}
		if rc < 0 {
			for j, c := range cells {
				switch c {
				case "run":
					rc = j
				case "status":
					sc = j
				case "doc":
					dc = j
				}
			}
			continue
		}
		if rc < len(cells) && cells[rc] == run && sc >= 0 && sc < len(cells) {
			cells[sc] = "running"
			if dc >= 0 && dc < len(cells) {
				cells[dc] = "`work/plans/" + run + "-implementation.md`"
			}
			ls[i], done = "| "+strings.Join(cells, " | ")+" |", true
			break
		}
	}
	if !done {
		return md, false
	}
	at := -1
	for i, ln := range ls {
		if ln == "## Change log" {
			at = i
		} else if at >= 0 && strings.HasPrefix(ln, "## ") {
			break
		} else if at >= 0 && strings.TrimSpace(ln) != "" {
			at = i
		}
	}
	if at < 0 {
		out := strings.TrimRight(strings.Join(ls, "\n"), "\n")
		return out + "\n\n## Change log\n\n" + change + "\n", true
	}
	ls = slices.Insert(ls, at+1, change)
	return strings.Join(ls, "\n"), true
}

// runStatus is the status cell of run's row in a build order's Runs table,
// read by header name; "!nostatus" when the table has no status column.
func runStatus(md, run string) string {
	rows, ok := runTable(md)
	if !ok {
		return "!nostatus"
	}
	for _, r := range rows {
		if r["run"] == run {
			return r["status"]
		}
	}
	return ""
}

// --- teardown ---------------------------------------------------------------

func cmdTeardown(e *env, args []string) int {
	fs := flag.NewFlagSet("teardown", flag.ContinueOnError)
	undo := fs.Bool("undo", false, "a failed start, before any loop line: no MERGED check, -D for a branch never pushed")
	var kids []string
	fs.Func("child", "`<name>`: with --undo, a --child the start was given; repeatable", func(k string) error { kids = append(kids, k); return nil })
	pos, code, stop := parse(e, "teardown", fs, args, 1, 1)
	if stop {
		return code
	}
	bad := func(m string) int { return usage(e, "teardown", m) }
	run := pos[0]
	if len(kids) > 0 && !*undo {
		return bad("--child goes with --undo; without it the loop line names the children")
	}
	if !runName.MatchString(run) {
		return bad(fmt.Sprintf("run id `%s` is not 1-8 of [a-z0-9]", run))
	}
	tools := []string{"git", "herdr"}
	if !*undo {
		tools = append(tools, "gh")
	}
	for _, c := range tools {
		if _, err := exec.LookPath(c); err != nil {
			return bad(c + " is missing")
		}
	}
	if e.getenv("HERDR_WORKSPACE_ID") == "" {
		return bad("HERDR_WORKSPACE_ID is empty: tear down from inside herdr")
	}
	root := projectRoot(e, false)
	if root == "" {
		return bad("no " + projectJSON + " above " + e.cwd)
	}
	if gitOut(root, "rev-parse", "--abbrev-ref", "HEAD") != "main" {
		return bad("the teardown is the conductor's, on main")
	}
	lws := ""
	for _, ln := range inventory(root) {
		if f := strings.Fields(ln); len(f) >= 5 && f[0] == "loop" && f[1] == run {
			lws = f[2]
			if !*undo && f[4] != "-" {
				kids = strings.Split(f[4], ",")
			}
			break
		}
	}
	if lws == "" && !*undo {
		return bad("no `loop " + run + "` line in work/scratch/executive.md (a failed start takes --undo)")
	}
	l, msg := loopLayout(root, run, kids)
	if msg != "" {
		return bad(msg)
	}
	fail := func(step, why string) int {
		fmt.Fprintf(e.stdout, "FAIL %s: %s\n", step, why)
		return exitFail
	}

	// The scan: each checkout of the layout that exists, nothing else.
	var have []int
	depth := 1
	for i, r := range l.rels {
		depth = max(depth, strings.Count(r, "/")+1)
		if isDir(filepath.Join(l.dir, r)) {
			have = append(have, i)
		}
	}
	if isDir(l.dir) {
		var stray string
		filepath.WalkDir(l.dir, func(p string, d iofs.DirEntry, err error) error {
			if p == l.dir || stray != "" {
				return nil
			}
			r := rel(l.dir, p)
			known := false
			for _, k := range l.rels {
				known = known || strings.HasPrefix(k+"/", r+"/") || strings.HasPrefix(r+"/", k+"/")
			}
			if !known {
				stray = p
			}
			if d != nil && d.IsDir() && strings.Count(r, "/")+1 >= depth {
				return filepath.SkipDir
			}
			return nil
		})
		if stray != "" {
			return fail("scan", fmt.Sprintf("%s is no checkout of run %s's layout (%s)", stray, run, strings.Join(l.rels, " ")))
		}
	}
	for _, i := range have {
		d := filepath.Join(l.dir, l.rels[i])
		p, err := git(d, "status", "--porcelain")
		if err != nil {
			return fail("porcelain", d+": "+err.Error())
		}
		if p != "" {
			return fail("porcelain", d+" is not clean, nothing removed: "+strings.Join(strings.Fields(p), " "))
		}
	}
	if !*undo {
		for _, i := range have {
			d, b := filepath.Join(l.dir, l.rels[i]), l.rels[i]
			slug, ok := originSlugOf(d)
			if !ok {
				return fail("merged", b+": no origin URL")
			}
			out, err := exec.Command("gh", "pr", "list", "--repo", slug, "--base", "main", "--head", "run/"+run, "--state", "all", "--json", "number,state").CombinedOutput()
			if err != nil {
				return fail("merged", b+": "+strings.TrimSpace(string(out)))
			}
			var prs []struct{ State string }
			json.Unmarshal(out, &prs)
			st := ""
			for _, p := range prs {
				if p.State == "OPEN" || (p.State == "MERGED" && st == "") {
					st = p.State
				}
			}
			switch st {
			case "MERGED":
			case "":
				git(d, "fetch", "-q", "origin")
				if a := gitOut(d, "rev-list", "--count", "origin/main..run/"+run); a != "0" {
					return fail("merged", fmt.Sprintf("%s has no pull request and run/%s holds %s commits beyond origin/main", b, run, or(a)))
				}
			default:
				return fail("merged", fmt.Sprintf("%s's pull request from run/%s reads %s, not MERGED", b, run, st))
			}
		}
	}
	par := filepath.Join(l.dir, l.rels[0])
	if lws == "" && isDir(par) {
		out, err := herdr(e, "worktree", "list", "--cwd", root)
		if err != nil {
			return fail("worktree-list", out)
		}
		var wl struct {
			Result struct {
				Worktrees []struct {
					Path string `json:"path"`
					WS   string `json:"open_workspace_id"`
				} `json:"worktrees"`
			} `json:"result"`
		}
		json.Unmarshal([]byte(out), &wl)
		for _, w := range wl.Result.Worktrees {
			if w.Path == par {
				lws = w.WS
			}
		}
	}
	if lws != "" {
		agents, err := agentList(e)
		if err != nil {
			return fail("agent-list", err.Error())
		}
		scope := l.prefix + "-" + run
		for _, a := range agents {
			if a.WS != lws || !strings.HasPrefix(a.Name, scope+"-") {
				continue
			}
			// taco end prints only its OK line; anything else is the failure.
			var b bytes.Buffer
			e2 := *e
			e2.stdout, e2.stderr = &b, &b
			c := cmdEnd(&e2, []string{"--scope", scope, a.Name, a.Pane})
			lines := strings.Split(strings.TrimSpace(b.String()), "\n")
			if last := lines[len(lines)-1]; c != exitOK || !strings.HasPrefix(last, "OK end ") {
				return fail("end", last)
			}
		}
	}
	for _, i := range have {
		d := filepath.Join(l.dir, l.rels[i])
		var out string
		var err error
		// a workspace the developer has closed is gone from herdr, and
		// the clean parent worktree goes by git, as a child's does.
		if i == 0 && lws != "" {
			out, err = herdr(e, "worktree", "remove", "--workspace", lws)
		}
		if i != 0 || lws == "" || err != nil && strings.Contains(out, "workspace_not_found") {
			var b []byte
			b, err = exec.Command("git", "-C", l.repos[i], "worktree", "remove", d).CombinedOutput()
			out = strings.TrimSpace(string(b))
		}
		if err != nil {
			return fail("worktree-remove", d+": "+out)
		}
	}
	if isDir(l.dir) {
		var dirs []string
		filepath.WalkDir(l.dir, func(p string, d iofs.DirEntry, err error) error {
			if d != nil && d.IsDir() {
				dirs = append(dirs, p)
			}
			return nil
		})
		sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
		for _, d := range dirs {
			os.Remove(d)
		}
		if exists(l.dir) {
			return fail("rmdir", l.dir+" is not empty")
		}
	}
	for _, o := range l.repos {
		_, err := git(o, "ls-remote", "-q", "--exit-code", "--heads", "origin", "run/"+run)
		pushed := err == nil
		if _, err := git(o, "show-ref", "-q", "--verify", "refs/heads/run/"+run); err == nil {
			if out, err := exec.Command("git", "-C", o, "branch", "-q", "-d", "run/"+run).CombinedOutput(); err != nil {
				if !*undo || pushed {
					return fail("branch", o+": "+strings.TrimSpace(string(out)))
				}
				if out, err := exec.Command("git", "-C", o, "branch", "-q", "-D", "run/"+run).CombinedOutput(); err != nil {
					return fail("branch", o+": "+strings.TrimSpace(string(out)))
				}
			}
		}
		if pushed {
			if out, err := exec.Command("git", "-C", o, "push", "-q", "origin", "--delete", "run/"+run).CombinedOutput(); err != nil {
				return fail("push-delete", o+": "+strings.TrimSpace(string(out)))
			}
		}
	}
	// The loop line goes with the loop.
	if err := editInv(root, func(b string) (string, bool) {
		var keep []string
		for _, ln := range strings.SplitAfter(b, "\n") {
			if f := strings.Fields(ln); len(f) > 1 && f[0] == "loop" && f[1] == run {
				continue
			}
			keep = append(keep, ln)
		}
		return strings.Join(keep, ""), b != ""
	}); err != nil {
		return fail("inventory", err.Error())
	}
	// The run's close: the temp folders of every session that ran in its
	// checkouts, by their logs, within dropTmp's bounds.
	dropTmp(e, runTmp(e, l.dir, root), 0)
	fmt.Fprintln(e.stdout, "OK teardown "+run)
	return exitOK
}

// originSlugOf is the <owner>/<name> of a checkout's origin URL.
func originSlugOf(d string) (string, bool) {
	m := originSlug.FindStringSubmatch(gitOut(d, "remote", "get-url", "origin"))
	if m == nil {
		return "", false
	}
	return m[1] + "/" + strings.TrimSuffix(m[2], ".git"), true
}

type agent struct {
	Name   string `json:"name"`
	WS     string `json:"workspace_id"`
	Pane   string `json:"pane_id"`
	Status string `json:"agent_status"`
	Title  string `json:"terminal_title_stripped"`
	Cwd    string `json:"cwd"`
}

func agentList(e *env) ([]agent, error) {
	out, err := herdr(e, "agent", "list")
	if err != nil {
		return nil, fmt.Errorf("%s", out)
	}
	var v struct {
		Result struct{ Agents []agent } `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		return nil, fmt.Errorf("%s", out)
	}
	return v.Result.Agents, nil
}

// --- wait's loop events (coord-design §4 step 4) ---------------------------
//
// A loop line is `loop <run> <ws> <run dir> <children|-> <seen|->`; <seen>
// holds the keys already reported (ask:<id>, ready:<repo>#<n>@<sha7>,
// gone:<name>, blocked:<name>, and blk:<name> for a first blocked poll), so
// each event is reported once by any number of calls, and not again while its
// state stands. ALLWAIT is told once per set of loops and reasons, the
// set kept in work/scratch/allwait.md.

// allwaitStands is this pass's ALLWAIT: every loop waits on the developer
// and no unit of the checkout is live. While it stands, TIMEOUT does not end
// the wait (W.1): the wait reports the loop that moves.
var allwaitStands bool

// loopLines is the inventory's loop lines, split into fields.
func loopLines(root string) [][]string {
	var out [][]string
	for _, ln := range inventory(root) {
		if f := strings.Fields(ln); len(f) > 0 && f[0] == "loop" {
			out = append(out, f)
		}
	}
	return out
}

// setLoopSeen writes run's loop line with seen as its last field.
func setLoopSeen(root, run string, seen []string) {
	s := strings.Join(seen, ",")
	if s == "" {
		s = "-"
	}
	editInv(root, func(b string) (string, bool) {
		ls := strings.Split(b, "\n")
		for i, l := range ls {
			if f := strings.Fields(l); len(f) == 6 && f[0] == "loop" && f[1] == run {
				f[5] = s
				ls[i] = strings.Join(f, " ")
			}
		}
		return strings.Join(ls, "\n"), b != ""
	})
}

// loopEvent reads each loop once: the first event not in its <seen>, its
// key recorded, or an ERROR (exit 1). quiet is no unit of the caller live,
// which ALLWAIT needs (lifecycle §9.6).
func loopEvent(e *env, root string, quiet bool) (ev string, code int) {
	loops := loopLines(root)
	if len(loops) == 0 {
		return "", exitOK
	}
	prefix, _ := readObj(filepath.Join(root, projectJSON))["prefix"].(string)
	if prefix == "" && len(unitLines(root)) > 0 {
		return "", exitOK // a unit here (a merge, a sync) is rewriting it: the next pass reads it
	}
	var says []string
	allIdle := true
	for _, f := range loops {
		if len(f) != 6 || !runName.MatchString(f[1]) || !filepath.IsAbs(f[3]) {
			return "ERROR loop: malformed loop line: " + strings.Join(f, " "), exitFail
		}
		run := f[1]
		var kids, seen []string
		if f[4] != "-" {
			kids = strings.Split(f[4], ",")
		}
		if f[5] != "-" {
			seen = strings.Split(f[5], ",")
		}
		l, msg := loopLayout(root, run, kids)
		if msg == "" && l.dir != f[3] {
			msg = fmt.Sprintf("its run directory %s is not the layout's (%s)", f[3], l.dir)
		}
		if msg != "" {
			return "ERROR loop " + run + ": " + msg, exitFail
		}
		has := func(k string) bool { return slices.Contains(seen, k) }
		mark := func(ev string, keys ...string) (string, int) {
			setLoopSeen(root, run, append(seen, keys...))
			return ev, exitOK
		}
		drop := func(pre string) {
			if k := slices.DeleteFunc(slices.Clone(seen), func(s string) bool { return strings.HasPrefix(s, pre) }); len(k) != len(seen) {
				seen = k
				setLoopSeen(root, run, seen)
			}
		}
		paths := make([]string, len(l.rels))
		for i, r := range l.rels {
			paths[i] = filepath.Join(l.dir, r)
		}
		par := paths[0]
		asks, _ := filepath.Glob(filepath.Join(par, "work", "scratch", "asks", "*.md"))
		asking := false // a reported ask waits on the conductor's route
		for _, a := range asks {
			id := strings.TrimSuffix(filepath.Base(a), ".md")
			if !isFile(a) || !askID.MatchString(id) {
				continue
			}
			if b, _ := os.ReadFile(a); !answered.Match(b) {
				if !has("ask:" + id) {
					return mark(fmt.Sprintf("ASK %s %s %s", run, id, a), "ask:"+id)
				}
				asking = true
			}
		}
		// A merged loop waits on its teardown, no developer, with no gh call;
		// one told beside a unit live here (defer:merged:) is read again
		// once none is, when the wait tears it down.
		if has("merged:"+run) || !quiet && has("defer:merged:"+run) {
			allIdle = false
			continue
		}
		// The loop's current session: its inventory header's name, or the
		// architect before that file exists, and its handoff= names.
		hd, _ := header(par)
		if hd["paused"] != "" { // a paused loop is no GONE
			allIdle = false
			continue
		}
		name := hd["name"]
		if name == "" {
			name = prefix + "-" + run + "-architect"
		}
		names := append([]string{name}, strings.Split(hd["handoff"], ",")...)
		status, live, handoff := "", false, false
		for i, n := range names {
			if n == "" || n == "-" || i > 0 && n == name {
				continue
			}
			raw, err := agentGet(e, n) // a nameless session found by its title
			if err != nil {
				if gone(raw) { // another project's of the name is none of this loop's
					continue
				}
				return "ERROR herdr: " + raw, exitFail
			}
			st := gotAgent(raw).Status
			live = true
			// A handoff stands only while its session works or asks; an
			// idle kick-off architect has nothing left, and wait ends it.
			if i == 0 {
				status = st
			} else if st == "working" || st == "blocked" {
				handoff = true
			}
		}
		// herdr reads a finished turn nobody has viewed as done, which is
		// idle too; the session waits only with no unit line of its own and
		// no handoff standing (loops.md §6's merge condition).
		// Nor a NEXT row in its doc, which holds from the clear that
		// precedes a spawn until the spawn's line is written.
		idle := (status == "idle" || status == "done") && len(unitLines(par)) == 0 && !handoff
		if idle && hd["doc"] != "" {
			// A hold row's loop waits on its <who>, not the developer.
			nx, _ := nextUnits(par, hd["doc"])
			idle = !slices.ContainsFunc(nx, func(n string) bool { return strings.HasPrefix(n, "NEXT ") || strings.HasPrefix(n, "AWAIT ") })
		}
		// READY: every repo the loop changed has its pull request open or
		// merged, one open at least, and not every head already reported, with
		// the session idle. A repo with no pull request whose
		// run/<run> holds nothing beyond origin/main is one the loop did not
		// change (loops.md §5 step 2), as teardown reads it.
		var parts, keys, heads []string
		open, whole, merging := 0, idle, false
		for i, d := range l.rels {
			if !whole {
				break
			}
			slug, ok := originSlugOf(paths[i])
			if !ok {
				return fmt.Sprintf("ERROR %s: no origin URL at %s", d, paths[i]), exitFail
			}
			out, err := ghPRs(slug, run)
			if err != nil {
				if netFault("gh " + slug) {
					whole, allIdle = false, false
					break
				}
				return fmt.Sprintf("ERROR %s: %s (failing for %s)", d, strings.TrimSpace(string(out)), netSpan), exitFail
			}
			delete(netFails, "gh "+slug)
			var prs []struct {
				Number int
				State  string
				Head   string `json:"headRefOid"`
			}
			json.Unmarshal(out, &prs)
			pick := -1 // the first open one, else the first merged
			for j := len(prs) - 1; j >= 0; j-- {
				if prs[j].State == "OPEN" || (prs[j].State == "MERGED" && (pick < 0 || prs[pick].State != "OPEN")) {
					pick = j
				}
			}
			if pick < 0 {
				if gitOut(paths[i], "rev-list", "--count", "origin/main..run/"+run) == "0" {
					continue
				}
				whole = false
				break
			}
			p := prs[pick]
			h := p.Head
			if len(h) > 7 {
				h = h[:7]
			}
			if p.State == "OPEN" {
				open++
			} else {
				p.Head = ""
			}
			parts = append(parts, fmt.Sprintf("%s#%d@%s", d, p.Number, h))
			key := fmt.Sprintf("ready:%s#%d@%s", d, p.Number, h)
			// a head past the reported one by work/ files alone (a log
			// commit) is no new READY: its key is taken as reported.
			pre := fmt.Sprintf("ready:%s#%d@", d, p.Number)
			if j := slices.IndexFunc(seen, func(s string) bool { return strings.HasPrefix(s, pre) }); p.State == "OPEN" && !has(key) && j >= 0 && logOnly(paths[i], strings.TrimPrefix(seen[j], pre), p.Head) {
				seen = append(seen, key)
				setLoopSeen(root, run, seen)
			}
			keys = append(keys, key)
			heads = append(heads, p.Head)
		}
		if whole && open == 0 && len(parts) > 0 {
			if !quiet {
				return mark("MERGED "+run, "defer:merged:"+run)
			}
			return mark("MERGED "+run, "merged:"+run)
		}
		// A READY told beside a unit of this checkout live (defer:<key>) is
		// told once more when none is: the merge unit's start waits for that.
		told := func(k string) bool { return has(k) || !quiet && has("defer:"+k) }
		if whole && open > 0 && !slices.ContainsFunc(keys, func(k string) bool { return !told(k) }) {
			whole, merging = false, true // reported: it waits on the conductor's merge, not the developer
		}
		if whole && open > 0 {
			var vs []string
			for i, h := range heads {
				v, err := "merged", error(nil)
				if h != "" {
					v, err = mergeTree(paths[i], h)
					if err != nil && strings.HasPrefix(err.Error(), "git fetch") && netFault("fetch "+paths[i]) {
						return "", exitOK // not reported: the next pass fetches again
					}
					if err != nil {
						return fmt.Sprintf("ERROR %s: %v", l.rels[i], err), exitFail
					}
					delete(netFails, "fetch "+paths[i])
				}
				vs = append(vs, l.rels[i]+"="+v)
			}
			if !quiet {
				for i, k := range keys {
					keys[i] = "defer:" + k
				}
			}
			return mark(fmt.Sprintf("READY %s %s merge-tree %s", run, strings.Join(parts, " "), strings.Join(vs, " ")), keys...)
		}
		if !live {
			allIdle = false
			if !has("gone:" + name) {
				return mark(fmt.Sprintf("GONE %s %s", run, name), "gone:"+name)
			}
			continue
		}
		drop("gone:")
		if status == "blocked" {
			switch {
			case !has("blk:" + name):
				seen = append(seen, "blk:"+name)
				setLoopSeen(root, run, seen)
			case !has("blocked:" + name):
				return mark(fmt.Sprintf("BLOCKED %s %s", run, name), "blocked:"+name)
			}
		} else {
			drop("blk:")
			drop("blocked:")
		}
		// Idle beside its own background taco wait, the loop's
		// session waits on no developer; nor the architect, before
		// any header, beside its own background agent or task.
		sid := hd["sid"]
		if !sessionID.MatchString(sid) {
			sid = sidOf(e, par, name)
		}
		if !idle || merging || asking || sessionRE.MatchString(sid) && lastStop(logPath(e, par, sid)).bg() {
			allIdle = false
			continue
		}
		why := "question-or-stop"
		if b, err := os.ReadFile(filepath.Join(par, "work", "plans", run+"-implementation.md")); err != nil || strings.Contains(string(b), "signed-off: pending") {
			// A delegated sign-off is its architect's, unless its
			// last stop was a declared needs-human: a question for the developer.
			g, _ := os.ReadFile(filepath.Join(par, "work", "scratch", "stop-gate.log"))
			asked := strings.Contains(lastNonEmpty(string(g)), " exempt: needs-human ")
			switch {
			case !signoffDelegated(abs(root, l.bo), run):
				why = "sign-off"
			case !asked:
				allIdle = false
				continue
			}
		}
		says = append(says, run+" "+name+" "+why)
	}
	// told once per set of loops and reasons; a loop that works and
	// settles back to the same wait is the same set.
	ev = "ALLWAIT " + strings.Join(says, "; ")
	af := filepath.Join(root, "work", "scratch", "allwait.md")
	allwaitStands = allIdle && quiet
	if b, _ := os.ReadFile(af); !allIdle || !quiet || string(b) == ev {
		return "", exitOK
	}
	os.WriteFile(af, []byte(ev), 0o644)
	return ev, exitOK
}

// logOnly is head new past old touching work/ files alone in checkout dir: a
// log commit, no new READY. A sha it cannot read is not.
func logOnly(dir, old, new string) bool {
	out, err := exec.Command("git", "-C", dir, "diff", "--name-only", old, new).Output()
	if err != nil {
		return false
	}
	for _, f := range lines(string(out)) {
		if f != "" && !strings.HasPrefix(f, "work/") {
			return false
		}
	}
	return true
}

// sidOf is the session id of the newest taco log under root's log folder
// whose herdr SessionStart names agent name, "" when none does (
// a loop's architect runs before any header holds its sid).
func sidOf(e *env, root, name string) string {
	lp := logPath(e, root, "")
	if lp == "" {
		return ""
	}
	m, _ := filepath.Glob(filepath.Join(filepath.Dir(lp), "*.jsonl"))
	at := map[string]time.Time{}
	for _, p := range m {
		if st, err := os.Stat(p); err == nil {
			at[p] = st.ModTime()
		}
	}
	sort.Slice(m, func(i, j int) bool { return at[m[i]].After(at[m[j]]) }) // newest first: the first match is the one
	for _, p := range m {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		head := make([]byte, 16<<10) // the SessionStart records lead the log
		n, _ := f.Read(head)
		f.Close()
		for _, l := range strings.Split(string(head[:n]), "\n") {
			var r logRec
			if json.Unmarshal([]byte(l), &r) == nil && r.Kind == "herdr" && r.Event == "SessionStart" && r.F["name"] == name {
				return strings.TrimSuffix(filepath.Base(p), ".jsonl")
			}
		}
	}
	return ""
}

// signoffDelegated reports whether the build order at bo delegates run's
// sign-off to its architect: its How to use section, or run's brief, says
// sign-off is delegated (architect SKILL §2): one sentence names sign-off and
// a delegation in a clause with no negation in it, so "nothing here delegates
// it" (a build order that keeps the developer's sign-off) is not a
// delegation, while "sign-off is delegated, so the developer is not asked"
// is. An abbreviation such as "e.g." ends no sentence.
func signoffDelegated(bo, run string) bool {
	b, err := os.ReadFile(bo)
	if err != nil {
		return false
	}
	text := string(b)
	says := func(s string) bool {
		for _, t := range sentence.Split(abbrev.ReplaceAllString(strings.ToLower(s), "$1"), -1) {
			if !strings.Contains(t, "sign-off") && !strings.Contains(t, "sign off") && !strings.Contains(t, "signed off") {
				continue
			}
			for _, c := range clauseEnd.Split(t, -1) {
				if strings.Contains(c, "delegat") && !negated.MatchString(c) {
					return true
				}
			}
		}
		return false
	}
	if _, how, ok := strings.Cut(text, "\n## How to use\n"); ok {
		if i := strings.Index(how, "\n## "); i >= 0 {
			how = how[:i]
		}
		if says(how) {
			return true
		}
	}
	rows, _ := runTable(text)
	for _, r := range rows {
		if r["run"] == run {
			return says(briefOf(text, run, r["brief"]))
		}
	}
	return says(briefOf(text, run, ""))
}

// ghSeen keeps each gh answer for ghFor in the process: an idle loop's
// pass costs no call while its answer is that fresh.
var ghSeen = map[string]ghAnswer{}

type ghAnswer struct {
	at  time.Time
	out []byte
}

const ghFor = 30 * time.Second

// netFails is when each network read (gh's for a repo, git fetch's in a
// checkout) began failing: a fault younger than netSpan skips the loop
// for this pass, and only one that has failed that long is the wait's ERROR.
var netFails = map[string]time.Time{}

const netSpan = 10 * time.Minute

var netPause = 2 * time.Second // between a read and its retry within the pass

// netFault records a failed read under key and reports whether it is still
// inside netSpan; the caller deletes key on a success.
func netFault(key string) bool {
	t, ok := netFails[key]
	if !ok {
		t = time.Now()
		netFails[key] = t
	}
	return time.Since(t) < netSpan
}

// ghPRs is gh's pull requests of run/<run> into main at slug, kept for ghFor.
func ghPRs(slug, run string) ([]byte, error) {
	k := slug + " " + run
	if a, ok := ghSeen[k]; ok && time.Since(a.at) < ghFor {
		return a.out, nil
	}
	var out []byte
	var err error
	for try := 0; try < 2; try++ { // once more within the pass
		if try > 0 {
			time.Sleep(netPause)
		}
		if out, err = exec.Command("gh", "pr", "list", "--repo", slug, "--base", "main", "--head", "run/"+run, "--state", "all", "--json", "number,state,headRefOid").CombinedOutput(); err == nil {
			break
		}
	}
	if err == nil {
		ghSeen[k] = ghAnswer{time.Now(), out}
	}
	return out, err
}

// mergeTree is git merge-tree's read-only verdict on merging head into
// origin/main in checkout dir: clean, or the conflicted paths.
func mergeTree(dir, head string) (string, error) {
	out, err := exec.Command("git", "-C", dir, "fetch", "-q", "origin").CombinedOutput()
	if err != nil { // once more within the pass
		time.Sleep(netPause)
		out, err = exec.Command("git", "-C", dir, "fetch", "-q", "origin").CombinedOutput()
	}
	if err != nil {
		return "", fmt.Errorf("git fetch origin: %s", strings.TrimSpace(string(out)))
	}
	out, err = exec.Command("git", "-C", dir, "merge-tree", "--write-tree", "--name-only", "--no-messages", "origin/main", head).Output()
	if err == nil {
		return "clean", nil
	}
	var xe *exec.ExitError
	if ls := lines(string(out)); errors.As(err, &xe) && xe.ExitCode() == 1 && len(ls) > 1 {
		return strings.Join(ls[1:], ","), nil
	}
	return "", fmt.Errorf("git merge-tree origin/main %s failed", head)
}

// maxLoops is the developer's cap on loops running at once (loops.md).
const maxLoops = 3

// startNextLoop starts the first build-order row taco next --run calls
// startable whose brief is not serial-only, while fewer than three loops
// run, conducted by cond; ok is false on a failed start, its ERROR printed.
func startNextLoop(e *env, root, cond string) bool {
	if homeBranch(root) != "main" || len(loopLines(root)) >= maxLoops { // a loop's own checkout starts none
		return true
	}
	rs, msg := nextRuns(root)
	if msg != "" {
		return true // no build order: no loop to start
	}
	bo, _ := readObj(filepath.Join(root, projectJSON))["build_order"].(string)
	b, _ := os.ReadFile(abs(root, bo))
	rows, _ := runTable(string(b))
	for _, r := range rs {
		run, ok := strings.CutSuffix(strings.TrimPrefix(r, "START "), " loop")
		if !ok || !strings.HasPrefix(r, "START ") {
			continue
		}
		args := []string{run, cond}
		for _, row := range rows {
			if row["run"] != run {
				continue
			}
			for _, k := range strings.Split(row["child"], ",") {
				if k = strings.TrimSpace(k); !none(k) {
					args = append(args, "--child", k)
				}
			}
		}
		var buf bytes.Buffer
		code := cmdStartLoop(&env{e.stdin, &buf, &buf, root, e.getenv}, args)
		for _, ln := range lines(buf.String()) {
			if strings.HasPrefix(ln, "OK ") {
				fmt.Fprintln(e.stdout, ln)
			}
		}
		if code != exitOK && strings.Contains(buf.String(), errHeld) {
			return true // a merge hold taken since this pass read none
		}
		if code != exitOK {
			fmt.Fprintf(e.stdout, "ERROR start-loop %s: %s\n", run, lastNonEmpty(buf.String()))
			return false
		}
		return true
	}
	return true
}
