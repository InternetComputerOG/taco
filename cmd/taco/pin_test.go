package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// conflicted is a project.json a merge left with conflict markers on its pin.
const conflicted = "{\n  \"prefix\": \"t\",\n  \"stages\": [],\n<<<<<<< HEAD\n  \"taco\": \"" + pin + "\"\n=======\n  \"taco\": \"bbbbbbbbbbbb\"\n>>>>>>> main\n}\n"

// A conflicted pin never runs this build in its place: a command is refused
// with one FAIL naming the file and the conflict.
func TestPinConflictRefused(t *testing.T) {
	_, store := isolate(t)
	fakeStore(t, store)
	d := t.TempDir()
	write(t, filepath.Join(d, projectJSON), conflicted, 0o644)
	code, out, errOut := call(t, d, "nosuch")
	if !strings.HasPrefix(out, "FAIL taco pin") || !strings.Contains(out, "holds a merge conflict") {
		t.Fatalf("a conflicted pin ran this build silently: code %d, out %q, err %q", code, out, errOut)
	}
	for _, c := range []string{"version"} {
		if code, out, _ := call(t, d, c); code == exitOK || !strings.Contains(out, "holds a merge conflict") {
			t.Fatalf("%s drops the conflict: code %d, out %q", c, code, out)
		}
	}
}

// A hook in a conflicted checkout runs HEAD's pinned build, and says so.
func TestHookConflictRunsHeadPin(t *testing.T) {
	gitEnv(t)
	fakeStore(t, filepath.Join(os.Getenv("XDG_DATA_HOME"), "taco"))
	d := project(t, pin)
	gitT(t, d, "init", "-q", "-b", "main")
	commitAll(t, d)
	write(t, filepath.Join(d, projectJSON), conflicted, 0o644)
	code, out, errOut := call(t, d, "hook", "pre-tool-use")
	if code != 7 || out != "pinned hook pre-tool-use\n" {
		t.Fatalf("a hook in a conflicted checkout did not run HEAD's pin %s: code %d, out %q, err %q", pin, code, out, errOut)
	}
	if !strings.Contains(errOut, "holds a merge conflict") || !strings.Contains(errOut, "ran build "+pin) {
		t.Fatalf("the hook's fallback is silent: err %q", errOut)
	}
}

// A first install run from inside a pinned project runs that pin's build.
func TestFirstInstallTakesCallersPin(t *testing.T) {
	gitEnv(t)
	h, _ := fixture(t)
	old := rev
	rev = "bbbbbbbbbbbb" // the build on PATH
	defer func() { rev = old }()
	fakeStore(t, filepath.Join(os.Getenv("XDG_DATA_HOME"), "taco"))
	parent := project(t, pin)
	kid := filepath.Join(t.TempDir(), "kid")
	code, out, _ := call(t, parent, "init", kid, "--profile", "lean", "--from", h)
	if !strings.Contains(out, "pinned init") || !strings.Contains(out, parent+", pinned to "+pin) {
		t.Fatalf("a first install from inside a project pinned to %s ran this build: code %d, out %q", pin, code, out)
	}
	// The pinned build itself says whose pin it took.
	rev = pin
	code, out, _ = call(t, parent, "init", kid, "--profile", "lean", "--from", h)
	if code != exitOK || !strings.HasSuffix(out, " taco="+pin+" pin-of="+parent+"\n") {
		t.Fatalf("the OK line does not name whose pin: code %d, out %q", code, out)
	}
}

// Two branches that each append to docs/decisions.md merge clean, and the
// project's own .gitattributes is kept whole.
func TestDecisionsMergeClean(t *testing.T) {
	gitEnv(t)
	h, _ := fixture(t)
	d := repo(t, t.TempDir(), "main")
	write(t, filepath.Join(d, ".gitattributes"), "*.png binary", 0o644)
	commitAll(t, d)
	if code, out, _ := call(t, d, "init", d, "--corpus", "--prefix", "t", "--from", h); code != exitOK {
		t.Fatalf("init: code %d, out %q", code, out)
	}
	if code, out, _ := call(t, d, "init", d, "--corpus", "--prefix", "t", "--from", h); code != exitOK || !strings.Contains(out, "changed=0") {
		t.Fatalf("a rerun appends again: code %d, out %q", code, out)
	}
	commitAll(t, d)
	dec := filepath.Join(d, "docs", "decisions.md")
	base, _ := os.ReadFile(dec)
	gitT(t, d, "checkout", "-q", "-b", "a")
	write(t, dec, string(base)+"\n## 2026-12-01 · a\n", 0o644)
	commitAll(t, d)
	gitT(t, d, "checkout", "-q", "main")
	write(t, dec, string(base)+"\n## 2026-12-02 · main\n", 0o644)
	commitAll(t, d)
	gitT(t, d, "merge", "-q", "--no-edit", "a") // fails the test on a conflict
	got, _ := os.ReadFile(dec)
	if !strings.Contains(string(got), "· a\n") || !strings.Contains(string(got), "· main\n") {
		t.Fatalf("the merge lost an append: %q", got)
	}
	ga, _ := os.ReadFile(filepath.Join(d, ".gitattributes"))
	if string(ga) != "*.png binary\ndocs/decisions.md merge=union\n" {
		t.Fatalf("the project's .gitattributes is not kept whole with one line appended: %q", ga)
	}
}
