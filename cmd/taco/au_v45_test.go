package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// A `#### I.n` block is a template: the form of its passes, each written as
// a block of its own. taco next never names it, and exit of a pass with no
// block of its own names the line to write instead of reading the template.
func TestAUV45RepeatedPassHeading(t *testing.T) {
	d := exitFix(t)
	write(t, filepath.Join(d, "work", "plans", "doc.md"), "# doc\nCommit prefix: T\n#### U.1 Probe\nTier: common\nWrites: src/\nDone: y\n- [ ] `evidence:`\n#### I.n Iteration pass (repeated as I.1, I.2, …)\nTier: common\nWrites: src/\nDone: y\n- [ ] `evidence:`\n", 0o644)
	write(t, filepath.Join(d, "src", "i.txt"), "i\n", 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "T I.1: first pass")
	gitT(t, d, "push", "-q", "origin", "main")
	_, out, _ := call(t, d, "exit", "T", "I.1", "work/plans/doc.md")
	if want := "FAIL scope: no block `#### I.1`: copy `#### I.n`'s lines under `#### I.1 <title>`, with its own tick line\n"; !strings.Contains(out, want) {
		t.Errorf("a pass with no block of its own: %q, want %q", out, want)
	}
	if _, out, _ := call(t, d, "next", "work/plans/doc.md"); strings.Contains(out, "I.n") {
		t.Errorf("taco next names the template: %q", out)
	}
}
