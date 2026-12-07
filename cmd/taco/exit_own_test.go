package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Exit by the unit's own commits (D3): a record commit between two of the
// unit's, and one after its newest, leave subject, scope and the board to
// the unit's own tree.
func TestExitRecordBetweenUnitCommits(t *testing.T) {
	d := exitFix(t)
	doc := filepath.Join(d, "work", "plans", "doc.md")
	b, _ := os.ReadFile(doc)
	write(t, doc, string(b)+"- 2026-01-01 · Step log: one\n", 0o644)
	gitT(t, d, "commit", "-q", "-m", "Step log: one", "--", "work/plans/doc.md")
	write(t, filepath.Join(d, "src", "b.txt"), "b\n", 0o644)
	gitT(t, d, "add", "src/b.txt")
	logRun(t, d, gitT(t, d, "write-tree"), "")
	gitT(t, d, "commit", "-q", "-m", "T U.1: more")
	b, _ = os.ReadFile(doc)
	write(t, doc, string(b)+"- 2026-01-01 · Step log: two\n", 0o644)
	gitT(t, d, "commit", "-q", "-m", "Step log: two", "--", "work/plans/doc.md")
	gitT(t, d, "push", "-q", "origin", "main")
	code, out, _ := call(t, d, "exit", "T", "U.1", "work/plans/doc.md")
	if code != exitOK || out != "files=src/a.txt,src/b.txt\nOK exit U.1\n" || boardRan(d) {
		t.Errorf("record commits around the unit's: code %d, out %q (the board keys on the unit's tree)", code, out)
	}
}

func TestExitNonRecordAfterUnit(t *testing.T) {
	d := exitFix(t)
	write(t, filepath.Join(d, "other.txt"), "o\n", 0o644)
	gitT(t, d, "add", "other.txt")
	gitT(t, d, "commit", "-q", "-m", "Step log: not a record")
	gitT(t, d, "push", "-q", "origin", "main")
	sha := gitT(t, d, "rev-parse", "--short", "HEAD")
	code, out, _ := call(t, d, "exit", "T", "U.1", "work/plans/doc.md")
	if code != exitFail || !strings.Contains(out, "FAIL subject: commit "+sha+" Step log: not a record") || !strings.Contains(out, "other.txt") {
		t.Errorf("a non-record commit after the unit's: code %d, out %q", code, out)
	}
}
