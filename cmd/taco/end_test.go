package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// endFixture is a committed checkout whose prefix is t, on branch.
func endFixture(t *testing.T, branch, children string) string {
	t.Helper()
	d := t.TempDir()
	write(t, filepath.Join(d, projectJSON), `{"prefix": "t", "children": {`+children+`}}`, 0o644)
	gitT(t, d, "init", "-q", "-b", branch)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "base")
	return d
}

func live(t *testing.T, s, name, line string) {
	write(t, filepath.Join(s, "live", name), line+"\n", 0o644)
}

func expectFail(t *testing.T, what string, code int, out, want string) {
	t.Helper()
	if code != exitFail || !strings.Contains(out, want) || !strings.HasPrefix(out, "FAIL ") {
		t.Errorf("%s: code %d, out %q, want %q", what, code, out, want)
	}
}

// End in its own scope, on the stub herdr.
func TestEndOwnScope(t *testing.T) {
	isolate(t)
	s := stubHerdr(t)
	f := endFixture(t, "main", "")
	if code, out, _ := call(t, f, "end", "--help"); code != exitOK || !strings.HasPrefix(out, "usage: taco end ") {
		t.Fatalf("--help: %d %q", code, out)
	}
	for _, args := range [][]string{{"end", "other-c-1", "w1:p7"}, {"end", "t-e-1", "w1 p7"}, {"end", "t-e-1"}, {"end", "--scope", "t-r1", "--child", "k", "t-e-1", "w1:p7"}} {
		if code, out, _ := call(t, f, args...); code != exitUsage || out != "" {
			t.Errorf("%v: code %d, out %q", args, code, out)
		}
	}
	live(t, s, "t-e-1", "w1 w1:p7")
	code, out, _ := call(t, f, "end", "t-e-1", "w1:p9")
	expectFail(t, "another pane", code, out, "not w1:p9")
	live(t, s, "t-e-1", "w2 w1:p7")
	code, out, _ = call(t, f, "end", "t-e-1", "w1:p7")
	expectFail(t, "another workspace", code, out, "not yours")
	// Another project's session of the same name is never ended.
	other := t.TempDir()
	gitT(t, other, "init", "-q")
	live(t, s, "t-e-1", "w1 w1:p7 "+other)
	code, out, _ = call(t, f, "end", "t-e-1", "w1:p7")
	expectFail(t, "another project's session", code, out, "agent_foreign")
	if exists(filepath.Join(s, "prompts")) {
		t.Fatal("prompted another project's session")
	}
	live(t, s, "t-e-1", "w1 w1:p7")
	code, out, _ = call(t, f, "end", "t-e-1", "w1:p7")
	closed, _ := os.ReadFile(filepath.Join(s, "closed"))
	if code != exitOK || out != "OK end t-e-1 pane=w1:p7\n" || string(closed) != "w1:p7\n" {
		t.Fatalf("end: code %d, out %q, closed %q", code, out, closed)
	}
	// The folder-trust dialog takes no key either: the pane closes.
	os.Remove(filepath.Join(s, "closed"))
	live(t, s, "t-e-1", "w1 w1:p7")
	write(t, filepath.Join(s, "trust"), f, 0o644)
	code, out, _ = call(t, f, "end", "t-e-1", "w1:p7")
	closed, _ = os.ReadFile(filepath.Join(s, "closed"))
	if code != exitOK || exists(filepath.Join(s, "keys")) || exists(filepath.Join(s, "prompts")) || string(closed) != "w1:p7\n" {
		t.Fatalf("end at the trust dialog: code %d, out %q, closed %q", code, out, closed)
	}
	// On run/<run>, the scope is <prefix>-<run>-.
	r := endFixture(t, "run/r1", "")
	if code, _, _ := call(t, r, "end", "t-e-1", "w1:p7"); code != exitUsage {
		t.Fatalf("run branch, plain prefix: code %d", code)
	}
	if code, out, _ := call(t, r, "end", "t-r1-x", "w1:p7"); code != exitFail || !strings.HasPrefix(out, "FAIL agent-get") {
		t.Fatalf("run branch, run prefix: code %d, out %q", code, out)
	}
}

// End --scope and --child.
func TestEndScopeAndChild(t *testing.T) {
	isolate(t)
	s := stubHerdr(t)
	kid := t.TempDir()
	p := endFixture(t, "main", `"kid": "`+kid+`"`)
	write(t, filepath.Join(p, "work", "scratch", "executive.md"), "# executive\nloop r1 wL x\n", 0o644)
	off := endFixture(t, "run/r1", `"kid": "`+kid+`"`)
	for _, c := range []struct {
		dir  string
		args []string
	}{
		{p, []string{"end", "--scope", "t-r9", "t-r9-architect", "w1:p7"}},
		{off, []string{"end", "--scope", "t-r1", "t-r1-architect", "w1:p7"}},
		{p, []string{"end", "--scope", "t-r1", "t-x-1", "w1:p7"}},
		{p, []string{"end", "--child", "nokid", "c-executive-r1", "w6:p1"}},
		{off, []string{"end", "--child", "kid", "c-executive-r1", "w6:p1"}},
	} {
		if code, out, _ := call(t, c.dir, c.args...); code != exitUsage || out != "" {
			t.Errorf("%v: code %d, out %q", c.args, code, out)
		}
	}
	live(t, s, "t-r1-x", "w1 w1:p5")
	code, out, _ := call(t, p, "end", "--scope", "t-r1", "t-r1-x", "w1:p5")
	expectFail(t, "--scope outside the loop's workspace", code, out, "not yours (wL)")
	live(t, s, "t-r1-x", "wL w1:p5")
	if code, out, _ := call(t, p, "end", "--scope", "t-r1", "t-r1-x", "w1:p5"); code != exitOK || out != "OK end t-r1-x pane=w1:p5\n" {
		t.Fatalf("--scope: code %d, out %q", code, out)
	}

	live(t, s, "c-executive-r1", "w6 w6:p1 "+kid)
	write(t, filepath.Join(s, "status-c-executive-r1"), "working\n", 0o644)
	code, out, _ = call(t, p, "end", "--child", "kid", "c-executive-r1", "w6:p1")
	expectFail(t, "--child working", code, out, "not idle")
	write(t, filepath.Join(s, "status-c-executive-r1"), "idle\n", 0o644)
	live(t, s, "c-executive-r1", "w6 w6:p1 "+p)
	code, out, _ = call(t, p, "end", "--child", "kid", "c-executive-r1", "w6:p1")
	expectFail(t, "--child elsewhere", code, out, "not kid's root")
	live(t, s, "c-executive-r1", "w6 w6:p1 "+kid)
	os.Remove(filepath.Join(s, "closed"))
	code, out, _ = call(t, p, "end", "--child", "kid", "c-executive-r1", "w6:p1")
	closed, _ := os.ReadFile(filepath.Join(s, "closed"))
	if code != exitOK || out != "OK end c-executive-r1 pane=w6:p1\n" || string(closed) != "w6:p1\n" {
		t.Fatalf("--child: code %d, out %q, closed %q", code, out, closed)
	}
}

// onboard A10: taco end of the onboarding session, in a repo with no commit yet.
func TestEndNoCommit(t *testing.T) {
	isolate(t)
	s := stubHerdr(t)
	d := t.TempDir()
	write(t, filepath.Join(d, projectJSON), `{"prefix": "t"}`, 0o644)
	gitT(t, d, "init", "-q", "-b", "main")
	live(t, s, "t-onboard", "w1 w1:p7")
	code, out, errOut := call(t, d, "end", "t-onboard", "w1:p7")
	if closed, _ := os.ReadFile(filepath.Join(s, "closed")); code != exitOK || out != "OK end t-onboard pane=w1:p7\n" || string(closed) != "w1:p7\n" {
		t.Fatalf("no commit: code %d, out %q, err %q, closed %q", code, out, errOut, closed)
	}
}

// The onboarding changes the prefix; the onboarding keeps its t- name and is still
// this checkout's, by its cwd. A foreign name, or an onboarding elsewhere, refuses.
func TestEndOnboardAfterPrefixChange(t *testing.T) {
	isolate(t)
	s := stubHerdr(t)
	d := t.TempDir()
	write(t, filepath.Join(d, projectJSON), `{"prefix": "tip"}`, 0o644)
	gitT(t, d, "init", "-q", "-b", "main")
	if code, _, errOut := call(t, d, "end", "z-architect", "w1:p7"); code != exitUsage || !strings.Contains(errOut, "outside this checkout's scope") {
		t.Errorf("foreign name: code %d, err %q", code, errOut)
	}
	live(t, s, "t-onboard", "w1 w1:p7 "+t.TempDir())
	code, out, _ := call(t, d, "end", "t-onboard", "w1:p7")
	expectFail(t, "onboarding elsewhere", code, out, "agent_foreign")
	live(t, s, "t-onboard", "w1 w1:p7 "+d)
	code, out, errOut := call(t, d, "end", "t-onboard", "w1:p7")
	if closed, _ := os.ReadFile(filepath.Join(s, "closed")); code != exitOK || out != "OK end t-onboard pane=w1:p7\n" || string(closed) != "w1:p7\n" {
		t.Fatalf("after the prefix change: code %d, out %q, err %q, closed %q", code, out, errOut, closed)
	}
}

// A unit the executive ends on purpose (taco end, apart from its exit) leaves
// no inventory line, so next does not WAIT on it and no wait prints GONE.
func TestEndClearsUnitLine(t *testing.T) {
	spawnEnv(t)
	sf := withOrigin(t, spawnFixture(t, t.TempDir(), "spawnfix", ""))
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-C.1.md"), "the kickoff\n", 0o644)
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitOK || !okSpawn.MatchString(out) {
		t.Fatalf("spawn: code %d, out %q", code, out)
	}
	if unitLine(sf, "C.1") == nil {
		t.Fatal("spawn wrote no line")
	}
	if code, out, _ := call(t, sf, "end", "t-c-1", "w1:p7"); code != exitOK || out != "OK end t-c-1 pane=w1:p7\n" {
		t.Fatalf("end: code %d, out %q", code, out)
	}
	if ul := unitLine(sf, "C.1"); ul != nil {
		t.Fatalf("after OK end the ended unit's line stands (wait reports it GONE every pass): %q", ul)
	}
}

// A session with a background task answers /exit with Claude Code's
// "Background work is running" dialog (the stub's dialog). End types no
// /exit, so the dialog never opens: the pane closes, and the session's
// tasks stop with it.
func TestEndWithBackgroundTask(t *testing.T) {
	isolate(t)
	s := stubHerdr(t)
	f := endFixture(t, "main", "")
	live(t, s, "t-e-1", "w1 w1:p7")
	write(t, filepath.Join(s, "dialog"), "", 0o644)
	code, out, _ := call(t, f, "end", "t-e-1", "w1:p7")
	closed, _ := os.ReadFile(filepath.Join(s, "closed"))
	if code != exitOK || out != "OK end t-e-1 pane=w1:p7\n" || string(closed) != "w1:p7\n" || exists(filepath.Join(s, "prompts")) || exists(filepath.Join(s, "keys")) {
		t.Fatalf("end with a background task: code %d, out %q, closed %q", code, out, closed)
	}
}

// A pane closed while its session still ran killed the session's async
// SessionEnd hook before it wrote, live, in 3 of 4 ends. End stops the
// session's process by SIGTERM, which runs that hook, and closes the pane only
// once the process has exited.
func TestEndStopsSessionBeforePaneClose(t *testing.T) {
	isolate(t)
	s := stubHerdr(t)
	f := endFixture(t, "main", "")
	live(t, s, "t-e-1", "w1 w1:p7")
	p := exec.Command("sleep", "60")
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Process.Kill() })
	go p.Wait() // reaped as the session's shell reaps it
	write(t, filepath.Join(s, "pid"), strconv.Itoa(p.Process.Pid), 0o644)
	code, out, _ := call(t, f, "end", "t-e-1", "w1:p7")
	at, _ := os.ReadFile(filepath.Join(s, "pid-at-close"))
	if code != exitOK || out != "OK end t-e-1 pane=w1:p7\n" || string(at) != "exited\n" {
		t.Fatalf("end: code %d, out %q, the session's process at its pane close: %q", code, out, at)
	}
}

// A unit whose log shows its plan dialog open (an ExitPlanMode
// PermissionRequest with nothing after it) while herdr does not read the pane
// blocked: /exit and its Enter would land on the dialog, whose first row
// approves the plan. End types nothing into the pane.
func TestEndAtPlanDialog(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "idle", 0o644)
	logRecs(t, d, coordSID, `{"kind":"event","event":"PermissionRequest","tool":"ExitPlanMode","t":"`+ts(14*time.Second)+`"}`)
	code, out, _ := call(t, d, "end", "t-u-1", "w1:p3")
	p, _ := os.ReadFile(filepath.Join(s, "prompts"))
	if code != exitOK || strings.Contains(string(p), "/exit") {
		t.Errorf("end typed /exit into a pane at its plan dialog: code %d, out %q, prompts %q", code, out, p)
	}
}

// An architect's start (first, chain, a loop's) has its sid in no line; end
// still deletes its $XDG_RUNTIME_DIR/taco/settings-<sid>.json, by the sid
// the session's own argv holds.
func TestEndDropsArchitectSettings(t *testing.T) {
	s := spawnEnv(t)
	onlyStub(t)
	d := filepath.Join(t.TempDir(), "app")
	write(t, filepath.Join(d, projectJSON), sessionsFixture, 0o644)
	gitT(t, d, "init", "-q", "-b", "main")
	if code, out, errOut := call(t, d, "spawn", "first", "architect"); code != exitOK {
		t.Fatalf("spawn first architect: code %d, out %q, err %q", code, out, errOut)
	}
	b, _ := os.ReadFile(filepath.Join(s, "start.args"))
	a := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	sf := next(a, "--settings")
	if !exists(sf) {
		t.Fatalf("no runtime settings file %q", sf)
	}
	if code, out, _ := call(t, d, "end", "t-architect", "w1:p7"); code != exitOK || out != "OK end t-architect pane=w1:p7\n" {
		t.Fatalf("end: code %d, out %q", code, out)
	}
	if exists(sf) {
		t.Fatalf("after OK end the architect's runtime settings file is left: %s", sf)
	}
}

// H.4 (a): no end closes a pane whose input box holds an unsent draft
// changed within draftQuiet; it waits, says why, and goes on once the draft
// is sent or cleared, or has stood unchanged for draftQuiet.
func TestEndWaitsForDraft(t *testing.T) {
	isolate(t)
	s := stubHerdr(t)
	f := endFixture(t, "main", "")
	oq, op := draftQuiet, draftPoll
	draftPoll = 10 * time.Millisecond
	t.Cleanup(func() { draftQuiet, draftPoll = oq, op })
	draft := filepath.Join(s, "draft")
	// cleared (sent) while the end waits: it goes on at once
	draftQuiet = time.Hour
	live(t, s, "t-e-1", "w1 w1:p7")
	write(t, draft, "half a message", 0o644)
	go func() { time.Sleep(150 * time.Millisecond); os.Remove(draft) }()
	t0 := time.Now()
	code, out, _ := call(t, f, "end", "t-e-1", "w1:p7")
	if code != exitOK || !strings.HasPrefix(out, "WAIT draft pane=w1:p7: ") || !strings.HasSuffix(out, "OK end t-e-1 pane=w1:p7\n") || time.Since(t0) < 150*time.Millisecond {
		t.Errorf("a draft sent during the wait: %d %q after %s", code, out, time.Since(t0))
	}
	// left unchanged: the end goes on after draftQuiet
	draftQuiet = 200 * time.Millisecond
	live(t, s, "t-e-1", "w1 w1:p7")
	write(t, draft, "left behind", 0o644)
	t0 = time.Now()
	code, out, _ = call(t, f, "end", "t-e-1", "w1:p7")
	if code != exitOK || !strings.Contains(out, "WAIT draft pane=w1:p7: ") || time.Since(t0) < 200*time.Millisecond {
		t.Errorf("a stale draft: %d %q after %s", code, out, time.Since(t0))
	}
	// the empty box's hint is no draft
	os.Remove(draft)
	write(t, draft, `Try "fix lint errors"`, 0o644)
	live(t, s, "t-e-1", "w1 w1:p7")
	if code, out, _ = call(t, f, "end", "t-e-1", "w1:p7"); code != exitOK || out != "OK end t-e-1 pane=w1:p7\n" {
		t.Errorf("the hint: %d %q", code, out)
	}
}
