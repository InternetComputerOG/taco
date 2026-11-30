package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// onboard A5: a new solo project has no origin yet: committed and boarded,
// not pushed, and OK.
func TestCommitNoOrigin(t *testing.T) {
	d := exitFix(t)
	t.Setenv("HERDR_PANE_ID", "")
	gitT(t, d, "remote", "remove", "origin")
	write(t, filepath.Join(d, "src", "b.txt"), "b\n", 0o644)
	code, out, errOut := call(t, d, "commit", "-m", "T U.1: b", "src/b.txt")
	if code != exitOK || !strings.HasPrefix(out, "OK commit ") || !strings.HasSuffix(out, " · not pushed (no origin)\n") || !strings.Contains(out, "OK verify") || !boardRan(d) || gitT(t, d, "log", "-1", "--format=%s") != "T U.1: b" {
		t.Fatalf("no origin: %d %q %q", code, out, errOut)
	}
}

// coord B.2 (D14): commit by name, board that commit (or reuse a green logged
// run on its tree), push only a green one, never a unit/ branch; a unit's
// session refused a subject that is not its own.
func TestCommit(t *testing.T) {
	d := exitFix(t)
	t.Setenv("HERDR_PANE_ID", "")
	pushed := func() bool { return gitT(t, d, "rev-parse", "HEAD") == gitT(t, d, "rev-parse", "origin/main") }

	write(t, filepath.Join(d, "src", "b.txt"), "b\n", 0o644)
	write(t, filepath.Join(d, "src", "other.txt"), "o\n", 0o644)
	code, out, errOut := call(t, d, "commit", "-m", "T U.1: b", "-m", "body", "src/b.txt")
	if code != exitOK || !strings.HasPrefix(out, "OK commit ") || !strings.HasSuffix(out, " · pushed main\n") || !strings.Contains(out, "OK verify") || !boardRan(d) || !pushed() {
		t.Fatalf("green: %d %q %q", code, out, errOut)
	}
	if n := gitT(t, d, "show", "--name-only", "--format=", "HEAD"); n != "src/b.txt" || gitT(t, d, "log", "-1", "--format=%b") != "body" {
		t.Errorf("by name, with its body: %q", n)
	}

	// A green full run already logged on the tree as it stands: no board run.
	os.Remove(filepath.Join(d, "src", "other.txt"))
	write(t, filepath.Join(d, "src", "c.txt"), "c\n", 0o644)
	gitT(t, d, "add", "src/c.txt")
	logRun(t, d, gitT(t, d, "write-tree"), "")
	gitT(t, d, "reset", "-q")
	if code, out, _ = call(t, d, "commit", "-m", "T U.1: c", "src/c.txt"); code != exitOK || boardRan(d) || !strings.Contains(out, "OK verify (logged) run=") || !pushed() {
		t.Errorf("a logged run reused: %d %q", code, out)
	}

	// Red: committed, not pushed.
	write(t, filepath.Join(d, "work", "scratch", "board-red"), "", 0o644)
	write(t, filepath.Join(d, "src", "d.txt"), "d\n", 0o644)
	code, out, _ = call(t, d, "commit", "-m", "T U.1: d", "src/d.txt")
	if code != exitFail || !strings.Contains(out, "\nFAIL board: FAIL verify fix log=work/scratch/verify-") || !strings.Contains(out, "committed, not pushed") || pushed() || gitT(t, d, "log", "-1", "--format=%s") != "T U.1: d" {
		t.Errorf("a red board leaves the commit unpushed: %d %q", code, out)
	}
	// F29: verify's FAIL rows and the log, not only its last line.
	if !strings.HasPrefix(out, "fix FAIL board.sh:1: the stub is red · log=work/scratch/verify-") || !strings.Contains(out, "\n - board.sh:1: the stub is red\n") {
		t.Errorf("F29: the stage's FAIL row and finding: %q", out)
	}
	os.Remove(filepath.Join(d, "work", "scratch", "board-red"))
	// Nothing left to commit in the paths: HEAD, named by its subject, is
	// boarded and pushed (the end check's send-back).
	if code, _, _ = call(t, d, "commit", "-m", "T U.1: other", "src/d.txt"); code != exitUsage || pushed() {
		t.Errorf("another subject with nothing to commit is usage: %d", code)
	}
	if code, out, _ = call(t, d, "commit", "-m", "T U.1: d", "src/d.txt"); code != exitOK || gitT(t, d, "log", "-1", "--format=%s") != "T U.1: d" || !boardRan(d) || !pushed() {
		t.Errorf("HEAD boarded and pushed: %d %q", code, out)
	}

	// F34: every path under work/ (a record
	// commit) boards with the fast stages, and says so; any other path, the
	// full board.
	write(t, filepath.Join(d, "work", "notes.md"), "n\n", 0o644)
	if code, out, _ = call(t, d, "commit", "-m", "T U.1: notes", "work/notes.md"); code != exitOK || boardRan(d) || !strings.Contains(out, " · board --fast (every path under work/): OK verify stages=") || !pushed() {
		t.Errorf("F34: a work/-only commit boards --fast: %d %q", code, out)
	}
	write(t, filepath.Join(d, "work", "notes.md"), "n2\n", 0o644)
	write(t, filepath.Join(d, "src", "f.txt"), "f\n", 0o644)
	if code, out, _ = call(t, d, "commit", "-m", "T U.1: f", "work/notes.md", "src/f.txt"); code != exitOK || !boardRan(d) || strings.Contains(out, "--fast") {
		t.Errorf("F34: a path outside work/ keeps the full board: %d %q", code, out)
	}

	// L.1: a git mv's both sides, and a path git rm already removed.
	gitT(t, d, "mv", "src/b.txt", "src/b2.txt")
	if code, out, _ = call(t, d, "commit", "-m", "T U.1: mv", "src/b.txt", "src/b2.txt"); code != exitOK || gitT(t, d, "show", "--name-status", "--format=", "-M", "HEAD") != "R100\tsrc/b.txt\tsrc/b2.txt" {
		t.Errorf("git mv: %d %q", code, out)
	}
	gitT(t, d, "rm", "-q", "src/c.txt")
	if code, out, _ = call(t, d, "commit", "-m", "T U.1: rm", "src/c.txt"); code != exitOK || gitT(t, d, "show", "--name-status", "--format=", "HEAD") != "D\tsrc/c.txt" {
		t.Errorf("git rm: %d %q", code, out)
	}

	// A unit/ branch pushes nothing.
	gitT(t, d, "checkout", "-q", "-b", "unit/main/u-1")
	write(t, filepath.Join(d, "src", "e.txt"), "e\n", 0o644)
	if code, out, _ = call(t, d, "commit", "-m", "T U.1: e", "src/e.txt"); code != exitOK || !strings.HasSuffix(out, " · not pushed (unit/main/u-1)\n") || gitT(t, d, "ls-remote", "origin", "unit/main/u-1") != "" {
		t.Errorf("unit/ branch: %d %q", code, out)
	}
	gitT(t, d, "checkout", "-q", "main")

	// A unit's session (its pane on a line under a doc= header): its subject only.
	write(t, filepath.Join(d, "work", "plans", "coord.md"), coordDoc, 0o644)
	write(t, filepath.Join(d, "work", "scratch", "executive.md"), "# executive t-executive-r0 x doc=work/plans/coord.md base=-\nU.1 t-u-1 w1:p3 "+coordSID+" "+filepath.Base(d)+" 2026-11-24T00:00:00Z work 0 - 0\n", 0o644)
	t.Setenv("HERDR_PANE_ID", "w1:p3")
	h := gitT(t, d, "rev-parse", "HEAD")
	code, _, errOut = call(t, d, "commit", "-m", "T U.2: wrong", "work/plans/coord.md")
	if code != exitUsage || !strings.Contains(errOut, `is not "T U.1: …"`) || gitT(t, d, "rev-parse", "HEAD") != h {
		t.Errorf("another unit's subject refused, nothing done: %d %q", code, errOut)
	}
	// F50: another pane (the executive's) beside the live unit: refused, nothing done.
	t.Setenv("HERDR_PANE_ID", "w1:p1")
	live(t, stubHerdr(t), "t-u-1", "w1 w1:p3")
	write(t, filepath.Join(d, "src", "g.txt"), "g\n", 0o644)
	code, _, errOut = call(t, d, "commit", "-m", "T X.1: route", "src/g.txt")
	if code != exitUsage || !strings.Contains(errOut, "unit U.1 is live in "+filepath.Base(d)+": its exit wants its commit last; taco exit U.1 --end first, or leave the line for its record") || gitT(t, d, "rev-parse", "HEAD") != h {
		t.Errorf("F50: a commit beside a live unit: %d %q", code, errOut)
	}
	os.Remove(filepath.Join(d, "src", "g.txt"))
	t.Setenv("HERDR_PANE_ID", "w1:p3")
	// F34: in a unit's session the end check needs a full run, so a work/-only
	// commit there keeps the full board.
	write(t, filepath.Join(d, "work", "notes.md"), "n3\n", 0o644)
	if code, out, _ := call(t, d, "commit", "-m", "T U.1: notes", "work/notes.md"); code != exitOK || !boardRan(d) || strings.Contains(out, "--fast") {
		t.Errorf("F34: a unit's work/-only commit keeps the full board: %d %q", code, out)
	}
	if code, _, _ := call(t, d, "commit", "src/x.txt"); code != exitUsage {
		t.Error("no -m is usage")
	}
}
