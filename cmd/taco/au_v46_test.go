package main

import (
	"strings"
	"testing"
)

// V46: exit reads HEAD's subject alone, so once a later commit (the record's
// "Step log:" commit, or a merge) sits on the unit's commit, the exit cannot
// be rerun, and a merge unit needs a filler commit. Correct: the
// unit's own commit (unitCommits already walks them) satisfies subject.
func TestAUV46ExitAfterRecordCommit(t *testing.T) {
	d := exitFix(t)
	gitT(t, d, "commit", "-q", "--allow-empty", "-m", "Step log: U.1 done at x; U.2 next")
	gitT(t, d, "push", "-q", "origin", "main")
	_, out, _ := call(t, d, "exit", "T", "U.1", "work/plans/doc.md")
	if strings.Contains(out, "FAIL subject") {
		t.Errorf("U.1's commit \"T U.1: build\" is in the walk, yet subject FAILs: %q", out)
	}
}
