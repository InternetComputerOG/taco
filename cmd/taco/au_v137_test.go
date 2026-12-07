package main

import (
	"strings"
	"testing"
)

// V137: a unit that rightly commits nothing in its root fails exit's subject
// check, HEAD being the coordinator's step-log commit; its only way out is a
// raw empty `<PREFIX> <unit>:` commit around taco commit. Correct: a unit
// with no commit and no tracked write in its root does not FAIL subject.
func TestAUV137NoCommitUnit(t *testing.T) {
	d := exitFix(t)
	gitT(t, d, "commit", "-q", "--allow-empty", "-m", "Step log: U.1 done; U.3 next")
	gitT(t, d, "push", "-q", "origin", "main")
	_, out, _ := call(t, d, "exit", "T", "U.3", "work/plans/doc.md")
	if strings.Contains(out, "FAIL subject") {
		t.Errorf("U.3 committed nothing, yet subject FAILs: %q", out)
	}
}
