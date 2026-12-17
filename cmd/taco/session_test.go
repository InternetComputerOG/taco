package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const sessionsFixture = `{"prefix": "t", "sessions": {"executive": {"model": "claude-opus-5-5", "effort": "medium", "mode": "plan"}, "architect": {"model": "claude-opus-5-5", "effort": "high", "mode": "auto"}, "smartest": {"model": "claude-fable-5-2", "effort": "high", "mode": "plan"}, "smarter": {"model": "claude-opus-5-5", "effort": "medium", "mode": "auto"}, "common": {"model": "claude-opus-5-5", "effort": "low", "mode": "auto", "headless": false}, "quick": {"model": "claude-sonnet-5-5", "effort": "low", "mode": "auto", "headless": false}, "deploy": {"model": "claude-opus-5-5", "effort": "low", "mode": "auto"}}}`

// What the shell script taco session replaced printed for each role of
// sessionsFixture, captured once when it was ported.
var sessionShLines = map[string]string{
	"executive": `--model claude-opus-5-5 --effort medium --permission-mode plan`,
	"architect": `--model claude-opus-5-5 --effort high --permission-mode auto`,
	"smartest":  `--model claude-fable-5-2 --effort high --permission-mode plan --settings '{"outputStyle":"Concise"}'`,
	"smarter":   `--model claude-opus-5-5 --effort medium --permission-mode auto --settings '{"outputStyle":"Concise"}'`,
	"common":    `--model claude-opus-5-5 --effort low --permission-mode auto --settings '{"outputStyle":"Concise"}'`,
	"quick":     `--model claude-sonnet-5-5 --effort low --permission-mode auto --settings '{"outputStyle":"Concise"}'`,
	"deploy":    `--model claude-opus-5-5 --effort low --permission-mode auto --settings '{"outputStyle":"Concise"}'`,
}

func sessionProject(t *testing.T, pj string) string {
	d := t.TempDir()
	write(t, filepath.Join(d, projectJSON), pj, 0o644)
	return d
}

// taco session prints project.json's flags for each role as session.sh did,
// then the hand start's session id and settings (tmpenv_test.go).
func TestSessionMatchesSessionSh(t *testing.T) {
	isolate(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p := sessionProject(t, sessionsFixture)
	for _, role := range roles {
		code, out, _ := call(t, p, "session", role)
		base, _, _ := strings.Cut(sessionShLines[role], " --settings")
		if code != exitOK || !strings.HasPrefix(out, base+" ") || strings.Count(out, "\n") != 1 {
			t.Errorf("%s: code %d, out %q", role, code, out)
		}
	}
	// The value spawn takes: the style is one arg, unquoted.
	f, err := sessionFlags(p, "common")
	if err != nil || f[len(f)-1] != `{"outputStyle":"Concise"}` {
		t.Fatalf("flags %q, %v", f, err)
	}
	// H.5: the executive starts with no compaction point of its own.
	if f, err := sessionFlags(p, "executive"); err != nil || slices.Contains(f, "--autocompact") {
		t.Errorf("executive flags %q, %v", f, err)
	}
}

// D1: a unit tier with window starts with --autocompact <n>; without, none.
func TestSessionWindow(t *testing.T) {
	isolate(t)
	p := sessionProject(t, strings.Replace(sessionsFixture, `"headless": false}, "quick"`, `"headless": false, "window": 150000}, "quick"`, 1))
	f, _ := sessionFlags(p, "common")
	if got := strings.Join(f, " "); !strings.Contains(got, "--permission-mode auto --autocompact 150000 --settings") {
		t.Errorf("with window: %q", got)
	}
	f, _ = sessionFlags(p, "quick")
	if slices.Contains(f, "--autocompact") {
		t.Errorf("without window: %q", f)
	}
}

// Usage, --help and a role project.json lacks.
func TestSessionRefusals(t *testing.T) {
	isolate(t)
	p := sessionProject(t, sessionsFixture)
	if code, out, _ := call(t, p, "session", "--help"); code != exitOK || !strings.HasPrefix(out, "usage: taco session <role>") {
		t.Fatalf("--help: %d %q", code, out)
	}
	for _, args := range [][]string{{"session", "genius"}, {"session"}, {"session", "a", "b"}} {
		if code, out, _ := call(t, p, args...); code != exitUsage || out != "" {
			t.Errorf("%v: code %d, out %q", args, code, out)
		}
	}
	lacks := sessionProject(t, `{"prefix": "t", "sessions": {"quick": {"model": "m", "effort": 1, "mode": "auto"}}}`)
	for _, role := range []string{"quick", "deploy"} {
		code, out, _ := call(t, lacks, "session", role)
		if code != exitFail || !strings.Contains(out, "sessions."+role) || strings.Count(out, "\n") != 1 {
			t.Errorf("%s lacking: code %d, out %q", role, code, out)
		}
	}
	os.Remove(filepath.Join(lacks, projectJSON))
	write(t, filepath.Join(lacks, projectJSON), "{", 0o644)
	if code, _, _ := call(t, lacks, "session", "common"); code != exitFail {
		t.Fatalf("bad json: code %d", code)
	}
}

// ship D.1: an absent headless is true on common and quick in mode auto,
// false on plan and on every other tier; a set value stands.
func TestHeadlessDefault(t *testing.T) {
	d := t.TempDir()
	write(t, filepath.Join(d, projectJSON), `{"sessions": {"common": {"mode": "auto"}, "quick": {"mode": "auto"}, "smarter": {"mode": "auto"}, "smartest": {"mode": "plan", "headless": false}, "deploy": {"mode": "plan"}}}`, 0o644)
	for tier, want := range map[string]bool{"common": true, "quick": true, "smarter": false, "smartest": false, "deploy": false} {
		if got := headless(d, tier); got != want {
			t.Errorf("headless(%s) = %v, want %v", tier, got, want)
		}
	}
	write(t, filepath.Join(d, projectJSON), `{"sessions": {"common": {"mode": "plan"}, "quick": {"mode": "auto", "headless": false}}}`, 0o644)
	if headless(d, "common") || headless(d, "quick") {
		t.Error("common on plan or quick set false reads headless")
	}
}
