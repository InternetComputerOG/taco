package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sessionsFixture = `{"prefix": "t", "sessions": {"executive": {"model": "claude-opus-5-5", "effort": "medium", "mode": "plan"}, "architect": {"model": "claude-opus-5-5", "effort": "high", "mode": "auto"}, "smartest": {"model": "claude-fable-5-2", "effort": "high", "mode": "plan"}, "smarter": {"model": "claude-opus-5-5", "effort": "medium", "mode": "auto"}, "common": {"model": "claude-opus-5-5", "effort": "low", "mode": "auto"}, "quick": {"model": "claude-sonnet-5-5", "effort": "low", "mode": "auto"}, "deploy": {"model": "claude-opus-5-5", "effort": "low", "mode": "default"}}}`

// What session.sh (taco-harness c1cba61 payload) printed for each role of
// sessionsFixture, captured once in K.1.
var sessionShLines = map[string]string{
	"executive": `--model claude-opus-5-5 --effort medium --permission-mode plan --autocompact 300000`,
	"architect": `--model claude-opus-5-5 --effort high --permission-mode auto`,
	"smartest":  `--model claude-fable-5-2 --effort high --permission-mode plan --settings '{"outputStyle":"Concise"}'`,
	"smarter":   `--model claude-opus-5-5 --effort medium --permission-mode auto --settings '{"outputStyle":"Concise"}'`,
	"common":    `--model claude-opus-5-5 --effort low --permission-mode auto --settings '{"outputStyle":"Concise"}'`,
	"quick":     `--model claude-sonnet-5-5 --effort low --permission-mode auto --settings '{"outputStyle":"Concise"}'`,
	"deploy":    `--model claude-opus-5-5 --effort low --permission-mode default --settings '{"outputStyle":"Concise"}'`,
}

func sessionProject(t *testing.T, pj string) string {
	d := t.TempDir()
	write(t, filepath.Join(d, projectJSON), pj, 0o644)
	return d
}

// E94: session.sh prints project.json's flags for each role.
func TestSessionMatchesSessionSh(t *testing.T) {
	isolate(t)
	p := sessionProject(t, sessionsFixture)
	for _, role := range roles {
		code, out, _ := call(t, p, "session", role)
		if code != exitOK || out != sessionShLines[role]+"\n" {
			t.Errorf("%s: code %d, out %q", role, code, out)
		}
	}
	// The value spawn takes: the style is one arg, unquoted.
	f, err := sessionFlags(p, "common")
	if err != nil || f[len(f)-1] != `{"outputStyle":"Concise"}` {
		t.Fatalf("flags %q, %v", f, err)
	}
}

// E94: usage, --help and a role project.json lacks.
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
