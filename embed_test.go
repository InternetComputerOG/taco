package taco

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The embedded FS is exactly the tracked files under payload/ and modules/,
// byte for byte, both ways: a dropped all: loses a dotfile, and an untracked
// file would ride in (C15).
func TestPayloadIsTracked(t *testing.T) {
	out, err := exec.Command("git", "ls-files", "-z", "payload", "modules").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	tracked := map[string]bool{}
	for _, f := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		tracked[f] = true
	}
	if len(tracked) < 2 || !tracked["payload/.claude/settings.json"] {
		t.Fatalf("git ls-files listed %d files, without payload/.claude/settings.json", len(tracked))
	}
	embedded := map[string]bool{}
	fs.WalkDir(Payload, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if d.IsDir() {
			return nil
		}
		embedded[p] = true
		got, _ := Payload.ReadFile(p)
		switch disk, err := os.ReadFile(p); {
		case !tracked[p]:
			t.Errorf("%s is embedded and not tracked", p)
		case err != nil || !bytes.Equal(got, disk):
			t.Errorf("%s: the embedded bytes differ from the file (%v)", p, err)
		}
		return nil
	})
	for f := range tracked {
		if !embedded[f] {
			t.Errorf("%s is tracked and not embedded", f)
		}
	}
}

// The executive coordinates and a unit finds a fault's cause; the refresh
// review checks a run for the developer's three drifts and names the act for
// each (ship E.1). A rewrite that drops one, or brings back "decide the root
// cause once", fails here.
func TestRoleTexts(t *testing.T) {
	flat := func(p string) string {
		b, err := Payload.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(string(b)), " ")
	}
	for p, want := range map[string][]string{
		"payload/.claude/output-styles/executive.md": {
			"read the run's records",
			"A fault's cause and fix are no call of yours: a unit proves the cause, weighs the fixes, then builds one.",
			"never a cause or fix",
			"a question about a cause, the developer's too, is answered by that routing.",
			"give one session its audit and fix.",
		},
		"payload/.claude/skills/executive/references/ends.md": {
			"A fault whose cause no session has proven goes to a unit that audits it",
		},
		"payload/.claude/skills/architect/references/review-and-refresh.md": {
			"**(a) The intent lost to micro-goals the run made up.**",
			"Act: back to the done path",
			"**(b) Patch churn: fixes to the same few files, more bugs after each review.**",
			"`git log --name-only`",
			"Act: the cause named once, and one session given its audit and fix",
			"**(c) Tests skipped, deleted, made useless or worked around.**",
			"the test diffs over the span",
			"Act: a test that checks nothing the done path needs is removed",
		},
		"payload/.claude/output-styles/architect.md": {
			"(back to the done path)",
			"(the cause named once, one session given it)",
			"(a useless test removed, not worked around)",
		},
	} {
		s := flat(p)
		for _, w := range want {
			if !strings.Contains(s, w) {
				t.Errorf("%s lost %q", p, w)
			}
		}
	}
	if s := flat("payload/.claude/output-styles/executive.md"); strings.Contains(s, "decide the root cause once") || strings.Contains(s, "the code at HEAD") {
		t.Errorf("the executive style sends a call through the code again")
	}
}

// A saved tool result is read by Read in every session kind (F25): the rule
// sits once in the payload CLAUDE.md's harness block, which every session
// loads, and no skill restates it.
func TestSavedToolResultRuleShared(t *testing.T) {
	b, _ := os.ReadFile("payload/CLAUDE.md")
	s := string(b)
	i, j := strings.Index(s, "<!-- harness:begin"), strings.Index(s, "<!-- harness:end")
	if i < 0 || j < i || !strings.Contains(s[i:j], "tool-results") {
		t.Fatal("payload/CLAUDE.md's harness block does not hold the saved tool result rule")
	}
	fs.WalkDir(os.DirFS("payload/.claude/skills"), ".", func(p string, d fs.DirEntry, err error) error {
		if b, _ := os.ReadFile("payload/.claude/skills/" + p); !d.IsDir() && bytes.Contains(b, []byte("tool-results")) {
			t.Errorf("%s restates the saved tool result rule", p)
		}
		return nil
	})
}
