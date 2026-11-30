package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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

// E95: end-session.sh's cases, on the stub herdr.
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
	// F58: another project's session of the same name is never ended.
	other := t.TempDir()
	gitT(t, other, "init", "-q")
	live(t, s, "t-e-1", "w1 w1:p7 "+other)
	code, out, _ = call(t, f, "end", "t-e-1", "w1:p7")
	expectFail(t, "another project's session", code, out, "agent_foreign")
	if exists(filepath.Join(s, "prompts")) {
		t.Fatal("prompted another project's session")
	}
	live(t, s, "t-e-1", "w1 w1:p7")
	write(t, filepath.Join(s, "dialog"), "", 0o644)
	code, out, _ = call(t, f, "end", "t-e-1", "w1:p7")
	expectFail(t, "a dialog", code, out, "shows a dialog")
	if _, err := os.Stat(filepath.Join(s, "closed")); err == nil {
		t.Fatal("closed the pane at a dialog")
	}
	os.Remove(filepath.Join(s, "dialog"))
	code, out, _ = call(t, f, "end", "t-e-1", "w1:p7")
	closed, _ := os.ReadFile(filepath.Join(s, "closed"))
	if code != exitOK || out != "OK end t-e-1 pane=w1:p7\n" || string(closed) != "w1:p7\n" {
		t.Fatalf("end: code %d, out %q, closed %q", code, out, closed)
	}
	// The folder-trust dialog (only it): enter on its default "No, exit".
	os.Remove(filepath.Join(s, "closed"))
	live(t, s, "t-e-1", "w1 w1:p7")
	write(t, filepath.Join(s, "trust"), f, 0o644)
	code, out, _ = call(t, f, "end", "t-e-1", "w1:p7")
	keys, _ := os.ReadFile(filepath.Join(s, "keys"))
	closed, _ = os.ReadFile(filepath.Join(s, "closed"))
	if code != exitOK || string(keys) != "enter\n" || string(closed) != "w1:p7\n" {
		t.Fatalf("end at the trust dialog: code %d, out %q, keys %q, closed %q", code, out, keys, closed)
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

// E96: end-session.sh --scope and --child.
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

// F31: O10 changes the prefix; the onboarding keeps its t- name and is still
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
