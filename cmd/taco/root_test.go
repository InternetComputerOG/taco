package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// A block whose Session: names a child's directory starts in that child:
// taco next prints its cwd=, which the wait's act and spawn's --cwd follow,
// though its Writes: names the child's files from the child.
func TestSessionDirPicksRepo(t *testing.T) {
	isolate(t)
	base := t.TempDir()
	sf := spawnFixture(t, base, "planfix", `{"children": {"kid": "../kid"}}`)
	kid := filepath.Join(base, "kid")
	os.MkdirAll(kid, 0o755)
	doc := "# R\nCommit prefix: `T <unit>: …`\n\n### Phase 1 — one\n\n" +
		"#### B.1 Child by its Session line\nTier: common · Entry: signed off.\nSession: /implement in " + kid + " (main).\nWrites: src/lib/, test/lib/, docs/component.md.\nDone: y\n- [ ] `evidence:`\n\n" +
		"## 9. Step log\n\n- 2026-01-01 · drafted\n"
	write(t, filepath.Join(sf, "work", "plans", "t.md"), doc, 0o644)
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=-\n", 0o644)
	if _, out, _ := call(t, sf, "next"); !strings.Contains(out, "NEXT B.1 tier=common cwd=../kid") {
		t.Errorf("a unit whose Session: names the child starts at the parent root: %q", out)
	}
	d, _ := readPlan(filepath.Join(sf, "work", "plans", "t.md"))
	if b := d.find("B.1"); len(b.paths) == 0 || !strings.HasPrefix(b.paths[0], realPath(kid)+"/") {
		t.Errorf("Writes: resolves from the Session: directory: %v", b.paths)
	}
}

// kickoff --check resolves a block's backticked path from its Session:
// directory.
func TestPathFromSessionDir(t *testing.T) {
	isolate(t)
	sf := planProject(t, planFixture)
	setJSON(t, sf, projectJSON, "children", `{"kid": "../kid"}`)
	kid := filepath.Join(filepath.Dir(sf), "kid")
	write(t, filepath.Join(kid, "docs", "component.md"), "c\n", 0o644)
	doc := strings.Replace(planFixture, "Session: /implement in this checkout (main).\n", "Session: /implement in "+kid+" (main).\nRead `docs/component.md` first.\n", 1)
	write(t, filepath.Join(sf, "work", "plans", "t.md"), doc, 0o644)
	if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitOK || strings.Contains(out, "path:") {
		t.Errorf("a path that exists in the block's Session: directory: %d %q", code, out)
	}
}

// A Session: directory that does not exist, or is neither the doc's checkout
// nor a `children` root, fails kickoff --check; words that name no
// directory are a note, and the checkout's own path is its root.
func TestSessionDirFaults(t *testing.T) {
	isolate(t)
	sf := planProject(t, planFixture)
	foreign := t.TempDir()
	for _, c := range []struct{ name, in, want string }{
		{"missing", filepath.Join(filepath.Dir(sf), "gone"), "FAIL P.2 session: Session: names " + filepath.Join(realPath(filepath.Dir(sf)), "gone") + ", which is no directory: "},
		{"foreign", foreign, "FAIL P.2 session: Session: names " + realPath(foreign) + ", which is neither this doc's checkout nor a `children` root of " + projectJSON + ": "},
		{"relative, missing", "../gone", "FAIL P.2 session: Session: names " + filepath.Join(realPath(filepath.Dir(sf)), "gone") + ", which is no directory: "},
		{"note words", "the child", ""},
		{"its own checkout", sf + ".", ""},
	} {
		doc := strings.Replace(planFixture, "Session: /implement in this checkout (main).", "Session: /implement in "+c.in+" (main).", 1)
		write(t, filepath.Join(sf, "work", "plans", "t.md"), doc, 0o644)
		code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md")
		if c.want == "" && (code != exitOK || strings.Contains(out, "session:")) || c.want != "" && (code != exitFail || !strings.HasPrefix(out, c.want)) {
			t.Errorf("%s: %d %q", c.name, code, out)
		}
	}
	d, _ := readPlan(filepath.Join(sf, "work", "plans", "t.md"))
	if b := d.find("P.2"); b.dir != realPath(sf) || unitRoot(sf, b) != sf {
		t.Errorf("the checkout's own path is its root: %q %q", b.dir, unitRoot(sf, b))
	}
	if sessionDir(sf, "/implement in this checkout (main).") != "" || sessionDir(sf, "/settle") != "" {
		t.Error("words that name no directory name none")
	}
}

// A child unit's kickoff names its doc by a path that opens from the
// child's cwd, and its scratch place in the child.
func TestChildKickoffDocPath(t *testing.T) {
	isolate(t)
	sf := planProject(t, planFixture)
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=abc1234\n", 0o644)
	kid := filepath.Join(filepath.Dir(sf), "kid")
	if err := os.MkdirAll(kid, 0o755); err != nil {
		t.Fatal(err)
	}
	_, out, _ := call(t, sf, "kickoff", "P.3", "work/plans/t.md", "--cwd", kid)
	m := regexp.MustCompile("session for P.3 of (\\S+), in ").FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no first line: %q", out)
	}
	p := m[1]
	if !filepath.IsAbs(p) {
		p = filepath.Join(kid, p)
	}
	if _, err := os.Stat(p); err != nil {
		t.Errorf("the child's kickoff names its doc as %q, which does not exist from the child's cwd %s", m[1], kid)
	}
	if !strings.Contains(out, "\nYour scratch place is "+kid+"/work/scratch/: ") {
		t.Errorf("the child's scratch place: %q", out)
	}
}

// A Writes: path under a `children` root nested in another resolves to the
// innermost (longest) root, every time, in childOnly and unitRepos alike.
func TestNestedChildLongestMatch(t *testing.T) {
	ws := realpathM(t.TempDir())
	root := filepath.Join(ws, "par")
	write(t, filepath.Join(root, projectJSON), `{"prefix":"p","stages":[],"children":{"clones":"../clones","kid":"../clones/kid","a":"../a","b":"../b","c":"../c","d":"../d"}}`, 0o644)
	os.MkdirAll(filepath.Join(ws, "clones", "kid"), 0o755)
	d := parsePlan(filepath.Join(root, "work", "plans", "t.md"), []byte("#### K.1 Child\nWrites: ../clones/kid/a.go\n- [ ] `evidence:`\n\n#### K.2 Both\nWrites: ../clones/kid/a.go; CLAUDE.md\n- [ ] `evidence:`\n"))
	want := filepath.Join(ws, "clones", "kid")
	for i := 0; i < 200; i++ {
		if got := childOnly(root, d.find("K.1")); got != want {
			t.Fatalf("childOnly try %d: %q, want %q", i, got, want)
		}
		if repos, _ := unitRepos(root, d.find("K.2")); len(repos) != 2 || repos[1] != "kid" {
			t.Fatalf("unitRepos try %d: %v, want [par kid]", i, repos)
		}
	}
}

// A `children` root that shares its basename with this checkout or another
// child is refused by taco check and by spawn: a unit's line names its repo
// by that basename.
func TestBaseClash(t *testing.T) {
	spawnEnv(t)
	base := t.TempDir()
	sf := withOrigin(t, spawnFixture(t, base, "spawnfix", `{"children": {"twin": "../x/spawnfix"}}`))
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-C.1.md"), "k\n", 0o644)
	why := "this checkout and children.twin share the basename spawnfix, which a unit's line names its repo by: rename a folder, or drop one from children"
	if _, out, _ := call(t, sf, "check"); !strings.Contains(out, why) {
		t.Errorf("check: %q", out)
	}
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitFail || noStale(out) != "FAIL repo pane=- sid=-: "+why+"\n" {
		t.Errorf("spawn: %d %q", code, out)
	}
	if baseClash(spawnFixture(t, base, "solo", `{"children": {"a": "../x/a", "b": "../y/b"}}`)) != "" {
		t.Error("distinct basenames clash")
	}
}

// A unit whose Session: names a child, its Writes: the child's files from
// there, is recorded with the child's commit, not `done at -`.
func TestRecordSessionChild(t *testing.T) {
	d := coordFix(t, "")
	kid := filepath.Join(filepath.Dir(d), "kid")
	gitT(t, filepath.Dir(d), "init", "-q", "-b", "main", kid)
	write(t, filepath.Join(kid, "w.py"), "w\n", 0o644)
	gitT(t, kid, "add", "-A")
	gitT(t, kid, "commit", "-q", "-m", "base")
	setJSON(t, d, projectJSON, "children", `{"kid": "../kid"}`)
	k := "#### K.1 Client\nTier: common · Entry: signed off.\nSession: /implement in ../kid (main).\nWrites: w.py\nDone: y\n- [ ] `evidence:`\n\n"
	write(t, filepath.Join(d, "work", "plans", "coord.md"), strings.Replace(coordDoc, "## 8. Status", k+"## 8. Status", 1), 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "T U.1: child row")
	gitT(t, d, "push", "-q", "origin", "main")
	write(t, filepath.Join(kid, "w.py"), "w2\n", 0o644)
	gitT(t, kid, "commit", "-q", "-am", "T K.1: client")
	k1 := gitT(t, kid, "rev-parse", "--short", "HEAD")
	if code, out, errOut := call(t, d, "record", "K.1", "--evidence", k1+" run=20261126T082431Z-1-aaaaaaaaaaaa"); code != exitOK {
		t.Fatalf("record K.1: %d %q %q", code, out, errOut)
	}
	if s := readFileT(t, filepath.Join(d, "work", "plans", "coord.md")); !strings.Contains(s, " · K.1 · done at "+k1+" in kid") {
		t.Errorf("the done line names the child's commit: %q", s)
	}
}

// taco verify --root boards that root. A child on its own harness is boarded
// by the child_harness.<n>.board its coordinating project names, at its
// root, logged under its tree key in its own work/scratch/verify.log, which
// the clone's exclude keeps out of its porcelain.
func TestVerifyRootChildBoard(t *testing.T) {
	d := exitFix(t)
	if code, out, _ := call(t, t.TempDir(), "verify", "--root", d, "--fresh"); code != exitOK || !boardRan(d) {
		t.Errorf("--root boards that root: %d %q", code, out)
	}
	base := t.TempDir()
	kid, p := filepath.Join(base, "kid"), filepath.Join(base, "p")
	gitT(t, base, "init", "-q", "-b", "main", kid)
	write(t, filepath.Join(kid, "board.sh"), "mkdir -p work/scratch\necho ran >> work/scratch/board-ran\n[ -f work/scratch/board-red ] && { echo ' - board.sh:1: red'; exit 1; }\necho OK\n", 0o644)
	gitT(t, kid, "add", "-A")
	gitT(t, kid, "commit", "-q", "-m", "base")
	write(t, filepath.Join(p, projectJSON), `{"prefix": "t", "children": {"kid": "../kid"}, "child_harness": {"kid": {"entry": "/ready", "kickoff_dir": ".cursor/plans", "board": "sh board.sh"}}}`, 0o644)
	code, out, _ := call(t, p, "verify", "--root", "../kid")
	if code != exitOK || !strings.Contains(out, "OK verify stages=1 run=") || !boardRan(kid) {
		t.Errorf("a child boarded by its board command: %d %q", code, out)
	}
	if st := gitT(t, kid, "status", "--porcelain"); st != "" {
		t.Errorf("the child's porcelain after its board run: %q", st)
	}
	if loggedRun(kid, treeKey(kid)[:12]) == "" {
		t.Error("the child's run is not logged under its tree key in its own verify.log")
	}
	// From the child itself: the unit's coordinating root names its board.
	if code, out, _ := call(t, kid, "verify", "--fresh"); code != exitFail {
		t.Errorf("no coordinating root, no board: %d %q", code, out)
	}
	write(t, filepath.Join(p, "work", "scratch", "executive.md"), "# executive x\n"+invLine("K.1", "t-k-1", "kid"), 0o644)
	t.Setenv("TACO_ROOT", p)
	t.Setenv("HERDR_PANE_ID", "w1:p8")
	if code, out, _ := call(t, kid, "verify", "--fresh"); code != exitOK || !boardRan(kid) {
		t.Errorf("env -C <child> taco verify: %d %q", code, out)
	}
	write(t, filepath.Join(kid, "work", "scratch", "board-red"), "", 0o644)
	if code, out, _ := call(t, kid, "verify", "--fresh"); code != exitFail || !strings.Contains(out, "FAIL verify board ") {
		t.Errorf("a red child board: %d %q", code, out)
	}
}

// unitCoord: TACO_ROOT is the coordinating root only for its own unit's
// repos, never for a project the unit merely runs a command in.
func TestUnitCoord(t *testing.T) {
	isolate(t)
	base := t.TempDir()
	p, kid, other := filepath.Join(base, "p"), filepath.Join(base, "kid"), filepath.Join(base, "other")
	for _, r := range []string{p, kid, other} {
		os.MkdirAll(r, 0o755)
	}
	write(t, filepath.Join(p, projectJSON), `{"prefix": "t", "children": {"kid": "../kid"}}`, 0o644)
	write(t, filepath.Join(p, "work", "scratch", "executive.md"), "# executive x\n"+invLine("K.1", "t-k-1", "kid"), 0o644)
	vars := map[string]string{"TACO_ROOT": p, "HERDR_PANE_ID": "w1:p8"}
	e := &env{nil, nil, nil, kid, func(k string) string { return vars[k] }}
	if c := unitCoord(e, kid); c != realPath(p) {
		t.Errorf("this pane's own unit root: %q", c)
	}
	if c := unitCoord(e, other); c != other {
		t.Errorf("a foreign project: %q", c)
	}
	vars["HERDR_PANE_ID"] = "w1:p9"
	if c := unitCoord(e, kid); c != kid {
		t.Errorf("another pane's unit: %q", c)
	}
}

// childOwnFix is a child on its own harness (childOwn's files, committed,
// with an origin) beside a spawn fixture whose child_harness names it.
func childOwnFix(t *testing.T) (sf, child string) {
	t.Helper()
	base := t.TempDir()
	child = filepath.Join(base, "childfix")
	for f, b := range childOwn {
		write(t, filepath.Join(child, f), b, 0o644)
	}
	gitT(t, child, "init", "-q", "-b", "main")
	gitT(t, child, "add", "-A")
	gitT(t, child, "commit", "-q", "-m", "base")
	withOrigin(t, child)
	sf = withOrigin(t, spawnFixture(t, base, "spawnfix", `{"children": {"child": "../childfix"}, "child_harness": {"child": {"entry": "/ready", "kickoff_dir": ".cursor/plans", "board": "true"}}}`))
	return sf, child
}

// A child unit in plan mode: with the clone's exclude, plansDir finds the
// child's work/scratch/plans ignored, spawn sets plansDirectory, Claude Code
// writes the plan there and names it in ExitPlanMode's planFilePath, and
// PLAN names that file in the child.
func TestChildPlanInChild(t *testing.T) {
	s := spawnEnv(t)
	sf, child := childOwnFix(t)
	write(t, filepath.Join(child, ".cursor", "plans", "kickoff-B.K18.md"), "k\n", 0o644)
	if code, out, _ := call(t, sf, "spawn", "B.K18", "smarter", "--cwd", child); code != exitOK {
		t.Fatalf("spawn: %d %q", code, out)
	}
	if p := plansDir(child); p != plansRel {
		t.Errorf("plansDir in the child: %q", p)
	}
	rt := next(startArgs(t, s), "--settings")
	u := unitLine(sf, "B.K18")
	k := u[3]
	e := &env{getenv: os.Getenv, stdout: &strings.Builder{}, cwd: sf}
	// Claude Code writes the plan where the session's plansDirectory says,
	// else under its config dir's plans.
	dir := filepath.Join(os.Getenv("HOME"), ".claude", "plans")
	if strings.Contains(rt, `"plansDirectory":"`+plansRel+`"`) {
		dir = filepath.Join(child, plansRel)
	}
	pf := filepath.Join(dir, "b-k18-plan.md")
	write(t, pf, "Step: B.K18\n", 0o644)
	plan := map[string]any{"tool_name": "ExitPlanMode", "tool_input": map[string]any{"plan": "Step: B.K18\n1. x", "planFilePath": pf}}
	deliver(t, child, rt, k, "SessionStart", map[string]any{"source": "startup"})
	deliver(t, child, rt, k, "UserPromptSubmit", map[string]any{"prompt": "x"})
	deliver(t, child, rt, k, "PreToolUse", with(plan, "tool_use_id", "toolu_p1"))
	deliver(t, child, rt, k, "PermissionRequest", plan)
	write(t, filepath.Join(s, "status-"+u[1]), "blocked", 0o644)
	l, _ := reads(t, e, sf, u, time.Now().Add(time.Second))
	if !strings.HasPrefix(l.event, "PLAN B.K18 ") || !strings.Contains(l.event, "childfix/"+plansRel+"/b-k18-plan.md") {
		t.Errorf("the child's PLAN names no plan file in the child (plansDirectory in its --settings: %v): %q", dir != filepath.Join(os.Getenv("HOME"), ".claude", "plans"), l.event)
	}
}

// A child unit on its own harness carries the Stop gate in its --settings,
// whether its own settings bind the log (D7's settings.local.json, so the
// spawn adds no log hook) or not.
func TestChildStopGate(t *testing.T) {
	s := spawnEnv(t)
	sf, child := childOwnFix(t)
	for i, local := range []string{"", `{"permissions": {"allow": ["Bash(node:*)"]}, ` + logHooksJSON() + "}\n"} {
		unit := []string{"W.1", "W.2"}[i]
		if local != "" {
			write(t, filepath.Join(child, ".claude", "settings.local.json"), local, 0o644)
		}
		write(t, filepath.Join(child, ".cursor", "plans", "kickoff-"+unit+".md"), "k\n", 0o644)
		if code, out, _ := call(t, sf, "spawn", unit, "smarter", "--cwd", child); code != exitOK {
			t.Fatalf("%s spawn: %d %q", unit, code, out)
		}
		rt := next(startArgs(t, s), "--settings")
		if !strings.Contains(rt, `"taco hook stop-gate"`) {
			t.Errorf("%s: a child unit's --settings binds no stop gate (its log bound by its own settings: %v): %s", unit, local != "", rt)
		}
		if local != "" && strings.Contains(rt, `"taco hook log"`) {
			t.Errorf("%s: the log bound twice: %s", unit, rt)
		}
		os.Remove(filepath.Join(s, "live", unitLine(sf, unit)[1]))
	}
}

// A hook in a child with no project.json runs the build its unit's
// coordinating project pins, when TACO_ROOT is that unit's; a foreign
// TACO_ROOT picks no pin.
func TestDispatchChildPin(t *testing.T) {
	_, store := isolate(t)
	fakeStore(t, store)
	base := t.TempDir()
	p, kid := filepath.Join(base, "p"), filepath.Join(base, "kid")
	write(t, filepath.Join(p, projectJSON), `{"prefix": "t", "stages": [], "taco": "`+pin+`", "children": {"kid": "../kid"}}`, 0o644)
	write(t, filepath.Join(p, "work", "scratch", "executive.md"), "# executive x\n"+invLine("K.1", "t-k-1", "kid"), 0o644)
	gitT(t, base, "init", "-q", "-b", "main", kid)
	t.Setenv("CLAUDE_PROJECT_DIR", kid)
	t.Setenv("TACO_ROOT", p)
	t.Setenv("HERDR_PANE_ID", "w1:p8")
	if code, out, _ := call(t, kid, "hook", "log"); code != 7 || out != "pinned hook log\n" {
		t.Errorf("a hook in the child runs the coordinating pin: %d %q", code, out)
	}
	t.Setenv("HERDR_PANE_ID", "w1:p9")
	if _, out, _ := call(t, kid, "hook", "log"); strings.Contains(out, "pinned") {
		t.Errorf("a foreign TACO_ROOT picks the pin: %q", out)
	}
}

// A child-rooted unit (its Session: names the child): its GREEN with its
// child commit, pushed and boarded, passes the gate's end check with no
// FAIL, and that pass is the child tree's; at a session rooted elsewhere
// the same pass is not that tree's (the gate boards it itself).
func TestChildUnitGate(t *testing.T) {
	d := coordFix(t, "")
	spawnEnv(t)
	kid := withOrigin(t, spawnFixture(t, filepath.Dir(d), "kid", ""))
	setJSON(t, d, projectJSON, "children", `{"kid": "../kid"}`)
	c1 := "#### C.1 Child\nTier: quick · Entry: signed off.\nSession: /implement in ../kid (main).\nWrites: c.txt\nDone: y\n- [ ] `evidence:`\n\n"
	write(t, filepath.Join(d, "work", "plans", "coord.md"), strings.Replace(coordDoc, "#### U.2", c1+"#### U.2", 1), 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "T U.1: child row")
	gitT(t, d, "push", "-q", "origin", "main")
	if code, out, _ := call(t, d, "spawn", "C.1", "quick"); code != exitOK {
		t.Fatalf("spawn: %d %q", code, out)
	}
	u := unitLine(d, "C.1")
	write(t, filepath.Join(kid, "c.txt"), "c\n", 0o644)
	gitT(t, kid, "add", "c.txt")
	gitT(t, kid, "commit", "-q", "-m", "T C.1: build")
	gitT(t, kid, "push", "-q", "origin", "main")
	logRun(t, kid, treeKey(kid), "=== stage harness (exit 0) ===\nOK check\n")
	vars := map[string]string{"TACO_ROOT": d, "HERDR_PANE_ID": u[2]}
	if out := gate(t, "stop-gate", kid, stopIn(u[3], "last_assistant_message", greenYAML), vars); out["decision"] != nil {
		t.Errorf("a child-rooted unit's GREEN is blocked (line %v): %v", u, out)
	}
	for _, c := range []struct {
		root string
		want bool
	}{{realPath(kid), true}, {d, false}} {
		vars["CLAUDE_PROJECT_DIR"] = c.root
		h := &hookInput{e: &env{getenv: func(k string) string { return vars[k] }}, root: c.root, payload: map[string]any{"session_id": u[3], "last_assistant_message": greenYAML}}
		if out, passed := endCheck(h, h.unitStop()); out != nil || passed != c.want {
			t.Errorf("end check at %s: %v %v, want a pass that is this tree's: %v", c.root, out, passed, c.want)
		}
	}
}

// taco init and taco update give each child on its own harness its scratch
// place and its log: /work/scratch/ in its exclude file, and the payload's
// log bindings merged into its settings.local.json, its other keys kept.
func TestInitChildLog(t *testing.T) {
	gitEnv(t)
	h, _ := fixture(t)
	ws := t.TempDir()
	d, kid := repo(t, filepath.Join(ws, "d"), "main"), filepath.Join(ws, "kid")
	gitT(t, ws, "init", "-q", "-b", "main", kid)
	local := `{"permissions": {"allow": ["Bash(node:*)"]}, "hooks": {"PreToolUse": [{"hooks": [{"type": "command", "command": "own.sh"}]}]}}`
	write(t, filepath.Join(kid, ".claude", "settings.local.json"), local, 0o644)
	write(t, filepath.Join(d, projectJSON), `{"prefix": "t", "stages": [], "children": {"kid": "../kid"}, "child_harness": {"kid": {"entry": "/ready", "kickoff_dir": ".cursor/plans", "board": "true"}}}`+"\n", 0o644)
	commitAll(t, d)
	if code, out, _ := call(t, d, "init", d, "--from", h); code != exitOK {
		t.Fatalf("init: %d %q", code, out)
	}
	b := readFileT(t, filepath.Join(kid, ".claude", "settings.local.json"))
	if !strings.HasPrefix(b, "{\n  \"permissions\": {\n    \"allow\": [\n      \"Bash(node:*)\"") || !strings.Contains(b, `"command": "own.sh"`) || !bindsLog(kid) {
		t.Errorf("the child's settings.local.json after init: %s", b)
	}
	if st := gitT(t, kid, "status", "--porcelain", "--ignored"); !strings.Contains(st, "!! .claude/") && !strings.Contains(st, "!! .claude/settings.local.json") {
		t.Errorf("the child's settings.local.json is not ignored: %q", st)
	}
	if plansDir(kid) != plansRel {
		t.Error("the child's work/scratch/ is not excluded")
	}
	// taco update: the bindings put back where they went, the rest kept.
	write(t, filepath.Join(kid, ".claude", "settings.local.json"), local, 0o644)
	commitAll(t, d)
	if code, out := tacoUpdate(t, d, "--from", h); code != exitOK {
		t.Fatalf("update: %d %q", code, out)
	}
	if b := readFileT(t, filepath.Join(kid, ".claude", "settings.local.json")); !bindsLog(kid) || !strings.Contains(b, `"command": "own.sh"`) {
		t.Errorf("the child's settings.local.json after update: %s", b)
	}
}

// A3: in a linked worktree, git's --git-path info/exclude names the file
// git reads there, so exclude's line ignores the path in the worktree.
func TestExcludeWorktree(t *testing.T) {
	isolate(t)
	d := repo(t, t.TempDir(), "main")
	w := d + "--w"
	gitT(t, d, "worktree", "add", "-q", "--detach", w)
	if err := exclude(w, "/work/scratch/"); err != nil {
		t.Fatal(err)
	}
	if plansDir(w) != plansRel || plansDir(d) != plansRel {
		t.Errorf("work/scratch/plans ignored: worktree %q, main checkout %q", plansDir(w), plansDir(d))
	}
}

// A unit's commit in a child it writes, by env -C <child> taco commit, takes
// that child's children name as its prefix, a name with a hyphen and over 12
// characters as it stands; a repo that is not the unit's is not held to the
// run's prefix at all.
func TestChildCommitSubject(t *testing.T) {
	isolate(t)
	inv := "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=abc1234\n" +
		"P.2 t-p-2 w1:p7 0b1c2d3e-0000-4000-8000-00000000abcd planfix 2026-12-01T00:00:00Z work 0 - 0\n"
	d := withOrigin(t, planProject(t, planFixture))
	write(t, filepath.Join(d, "work", "scratch", "executive.md"), inv, 0o644)
	kid := withOrigin(t, spawnFixture(t, filepath.Dir(d), "kid", ""))
	write(t, filepath.Join(kid, "c.txt"), "c\n", 0o644)
	t.Setenv("TACO_ROOT", d)
	t.Setenv("HERDR_PANE_ID", "w1:p7")
	if code, out, errOut := call(t, kid, "commit", "-m", "kid P.2: c", "c.txt"); strings.Contains(errOut, `is not "TT P.2: …"`) {
		t.Errorf("a commit in kid, a repo the unit does not write, is held to the run's prefix: %d %q %q", code, out, errOut)
	}

	base := t.TempDir()
	p := spawnFixture(t, base, "planfix", `{"children": {"worker-credit-guard": "../worker-credit-guard"}}`)
	write(t, filepath.Join(p, "docs", "a.md"), "", 0o644)
	write(t, filepath.Join(p, "work", "plans", "t.md"), strings.Replace(planFixture, "`docs/a.md`; b.md", "`docs/a.md`; ../worker-credit-guard/c.txt", 1), 0o644)
	withOrigin(t, p)
	write(t, filepath.Join(p, "work", "scratch", "executive.md"), inv, 0o644)
	w := withOrigin(t, spawnFixture(t, base, "worker-credit-guard", ""))
	write(t, filepath.Join(w, "c.txt"), "c\n", 0o644)
	t.Setenv("TACO_ROOT", p)
	code, out, errOut := call(t, w, "commit", "-m", "TT P.2: c", "c.txt")
	if code != exitUsage || !strings.Contains(errOut, `is not "worker-credit-guard P.2: …"`) {
		t.Errorf("the run's prefix in a child the unit writes: %d %q %q", code, out, errOut)
	}
	if code, out, errOut := call(t, w, "commit", "-m", "worker-credit-guard P.2: c", "c.txt"); strings.Contains(errOut, "is not") {
		t.Errorf("the child's own name refused: %d %q %q", code, out, errOut)
	}
}

// taco commit where nothing can board the checkout (no project.json, no
// child_harness board) refuses with nothing done and names git's route.
func TestCommitWithoutBoard(t *testing.T) {
	d := exitFix(t)
	t.Setenv("HERDR_PANE_ID", "")
	gitT(t, d, "rm", "-q", filepath.FromSlash(projectJSON))
	gitT(t, d, "commit", "-q", "-m", "drop project.json")
	gitT(t, d, "push", "-q", "origin", "main")
	h := gitT(t, d, "rev-parse", "HEAD")
	write(t, filepath.Join(d, "src", "b.txt"), "b\n", 0o644)
	code, out, errOut := call(t, d, "commit", "-m", "P C.2: b", "src/b.txt")
	if head := gitT(t, d, "rev-parse", "HEAD"); head != h || code != exitUsage || !strings.Contains(errOut, "git -C "+d+" commit") {
		t.Errorf("a commit nothing can board: HEAD moved %v: %d %q %q", head != h, code, out, errOut)
	}
	if st := gitT(t, d, "status", "--porcelain", "--", "src"); st != "?? src/b.txt" {
		t.Errorf("the refusal added the path: %q", st)
	}
}

// A branch whose merge into main changes nothing (a squash-merged pull
// request's head) is no stray work; one that would bring a change still is,
// and its FAIL names the remedy.
func TestSquashMergedNotStray(t *testing.T) {
	base, _ := loopFixture(t, `{}`, "", "kid")
	k := filepath.Join(base, "kid")
	gitT(t, k, "checkout", "-q", "-b", "spec/x-rev706")
	write(t, filepath.Join(k, "spec.txt"), "rev706\n", 0o644)
	gitT(t, k, "add", "spec.txt")
	gitT(t, k, "commit", "-q", "-m", "spec: recompile at rev 706")
	gitT(t, k, "push", "-q", "-u", "origin", "spec/x-rev706")
	gitT(t, k, "checkout", "-q", "main")
	write(t, filepath.Join(k, "spec.txt"), "rev706\n", 0o644)
	gitT(t, k, "add", "spec.txt")
	gitT(t, k, "commit", "-q", "-m", "spec: recompile at rev 706 (#5)")
	gitT(t, k, "push", "-q", "origin", "main")
	if why := precondition(k, "main", "main"); why != "" {
		t.Errorf("a squash-merged branch blocks the spawn: %q", why)
	}
	gitT(t, k, "branch", "-q", "wip", "HEAD~1")
	gitT(t, k, "checkout", "-q", "wip")
	write(t, filepath.Join(k, "wip.txt"), "w\n", 0o644)
	gitT(t, k, "add", "wip.txt")
	gitT(t, k, "commit", "-q", "-m", "wip")
	gitT(t, k, "checkout", "-q", "main")
	if why := precondition(k, "main", "main"); !strings.Contains(why, "stray: wip") || !strings.Contains(why, "git -C "+k+" branch -D wip") {
		t.Errorf("unmerged work names no remedy: %q", why)
	}
}

// A pane that is a unit in project A runs taco exit in project B (a wait it
// drives there): B's own root and record paths are read, not A's.
func TestExitForeignTacoRoot(t *testing.T) {
	d := exitFix(t)
	a := spawnFixture(t, t.TempDir(), "afix", "")
	write(t, filepath.Join(a, "work", "plans", "t.md"), planFixture, 0o644)
	write(t, filepath.Join(a, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=abc1234\n"+
		"P.2 t-p-2 w1:p7 0b1c2d3e-0000-4000-8000-00000000abcd afix 2026-12-01T00:00:00Z work 0 - 0\n", 0o644)
	write(t, filepath.Join(d, "work", "ledger.md"), "# ledger\n", 0o644)
	t.Setenv("HERDR_PANE_ID", "w1:p7")
	t.Setenv("TACO_ROOT", "")
	if code, out, _ := call(t, d, "exit", "T", "U.1", "work/plans/doc.md"); code != exitOK {
		t.Fatalf("fixture: B's ledger on disk, no TACO_ROOT: %d %q", code, out)
	}
	t.Setenv("TACO_ROOT", a)
	if code, out, _ := call(t, d, "exit", "T", "U.1", "work/plans/doc.md"); code != exitOK || strings.Contains(out, "not yours") {
		t.Errorf("A's TACO_ROOT read in B's exit: %d %q", code, out)
	}
}
