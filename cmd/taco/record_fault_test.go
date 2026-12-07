package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const coordPath = "work/plans/coord.md"

// retryT is the wait's retry of every pending record in d, and what it printed.
func retryT(d string) ([]string, string) {
	var buf bytes.Buffer
	p, _, _ := retryRecords(&env{strings.NewReader(""), &buf, &buf, d, os.Getenv}, d, coordPath)
	return p, buf.String()
}

// The record's commit is built from HEAD's version: a unit's uncommitted
// line in the doc and its staged file stay out of it and on disk, and the
// doc's unstaged diff is the unit's line alone; a doc the
// unit staged stays staged as it was, and out of the record.
func TestRecordFromHead(t *testing.T) {
	d := coordFix(t, "")
	stubHerdr(t)
	doc := filepath.Join(d, coordPath)
	saveYAML(t, d, "U.1", "verdict: GREEN\nchecks: OK verify run=20261124T172110Z-1-146f4d484289\n")
	unitLine := "A unit's line (uncommitted)."
	write(t, doc, strings.Replace(readFileT(t, doc), "at the phase end\n", "at the phase end\n"+unitLine+"\n", 1), 0o644)
	write(t, filepath.Join(d, "src", "a.txt"), "a\nb\n", 0o644)
	gitT(t, d, "add", "src/a.txt")
	if code, out, errOut := call(t, d, "record", "U.1"); code != exitOK {
		t.Fatalf("record: %d %q %q", code, out, errOut)
	}
	head := gitT(t, d, "show", "HEAD:"+coordPath)
	if strings.Contains(head, unitLine) || !strings.Contains(head, " · U.1 · done at ") {
		t.Errorf("beside uncommitted edits: HEAD holds the record and not the unit's line: %q", head)
	}
	if files := gitT(t, d, "show", "--name-only", "--format=", "HEAD"); files != "work/plans/coord.md\nwork/plans/coord.records.jsonl" {
		t.Errorf("beside uncommitted edits: the record commit's files: %q", files)
	}
	disk := readFileT(t, doc)
	if !strings.Contains(disk, unitLine) || !strings.Contains(disk, " · U.1 · done at ") {
		t.Errorf("beside uncommitted edits: the disk holds both: %q", disk)
	}
	if st := gitT(t, d, "status", "--porcelain", "--", "src", "work/plans"); st != "M  src/a.txt\n M work/plans/coord.md" {
		t.Errorf("beside uncommitted edits: the main index after the record: %q", st)
	}
	if diff := gitT(t, d, "diff", "-U0", "--", coordPath); !strings.HasSuffix(diff, "\n+"+unitLine) || strings.Count(diff, "\n+") != 2 {
		t.Errorf("beside uncommitted edits: the doc's unstaged diff is the unit's line alone: %q", diff)
	}
	gitT(t, d, "commit", "-q", "-m", "T U.1: more", "--", "src/a.txt", coordPath)

	// The unit stages the doc, then U.2 is recorded.
	staged := "A staged line."
	write(t, doc, strings.Replace(readFileT(t, doc), "at the phase end\n", "at the phase end\n"+staged+"\n", 1), 0o644)
	gitT(t, d, "add", coordPath)
	blob := gitT(t, d, "ls-files", "-s", "--", coordPath)
	if code, out, errOut := call(t, d, "record", "U.2", "--evidence", gitT(t, d, "rev-parse", "HEAD")); code != exitOK {
		t.Fatalf("record U.2: %d %q %q", code, out, errOut)
	}
	if gitT(t, d, "ls-files", "-s", "--", coordPath) != blob || strings.Contains(gitT(t, d, "show", "HEAD:"+coordPath), staged) {
		t.Error("beside a staged doc: the unit's staged doc stays staged and out of the record")
	}
	gitT(t, d, "add", coordPath)
	gitT(t, d, "commit", "-q", "-m", "T U.2: staged", "--", coordPath)
	if h := gitT(t, d, "show", "HEAD:"+coordPath); !strings.Contains(h, staged) || !strings.Contains(h, " · U.2 · done at ") {
		t.Errorf("beside a staged doc: the unit's commit holds both: %q", h)
	}
}

// The record's change already on disk (a v0.0.3 record killed after its
// doc write) beside a unit's uncommitted line: the disk holds the tick and
// the done line once each, HEAD both, and the unit's line stays on disk only.
func TestRecordChangeOnDisk(t *testing.T) {
	d := coordFix(t, "")
	stubHerdr(t)
	doc := filepath.Join(d, coordPath)
	y := "verdict: GREEN\nchecks: OK verify run=20261124T172110Z-1-146f4d484289\n"
	saveYAML(t, d, "U.1", y)
	if code, out, errOut := call(t, d, "record", "U.1"); code != exitOK {
		t.Fatalf("record: %d %q %q", code, out, errOut)
	}
	// Back to before the record at HEAD and in the index; the disk keeps it.
	gitT(t, d, "reset", "-q", "HEAD~1")
	os.Remove(filepath.Join(d, "work", "plans", "coord.records.jsonl"))
	gitT(t, d, "push", "-q", "-f", "origin", "main")
	write(t, doc, strings.Replace(readFileT(t, doc), "at the phase end\n", "at the phase end\nA unit's line.\n", 1), 0o644)
	saveYAML(t, d, "U.1", y)
	if code, out, errOut := call(t, d, "record", "U.1"); code != exitOK {
		t.Fatalf("record again: %d %q %q", code, out, errOut)
	}
	disk, head := readFileT(t, doc), gitT(t, d, "show", "HEAD:"+coordPath)
	for _, s := range []string{disk, head} {
		if strings.Count(s, " · U.1 · done at ") != 1 || strings.Count(s, "- [x] `evidence:`") != 1 {
			t.Errorf("a change on disk: the tick and the done line once each: %q", s)
		}
	}
	if strings.Contains(head, "A unit's line.") || !strings.Contains(disk, "A unit's line.") {
		t.Error("a change on disk: the unit's line stays on disk, out of the record")
	}
}

// A record holds record-<unit>.lock for its whole run: while another
// holds it, the wait's retry passes over the unit, which stays pending, and
// a record by hand FAILs; once it is free the retry lands the record.
func TestRecordLock(t *testing.T) {
	d := coordFix(t, "")
	stubHerdr(t)
	saveYAML(t, d, "U.1", "verdict: GREEN\nchecks: OK verify run=20261124T172110Z-1-146f4d484289\n")
	pend := filepath.Join(d, "work", "scratch", "record-U.1.args")
	write(t, pend, "U.1\n", 0o644)
	lk, err := os.OpenFile(filepath.Join(d, "work", "scratch", "record-U.1.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer lk.Close()
	syscall.Flock(int(lk.Fd()), syscall.LOCK_EX)
	ticked := func() bool { return strings.Contains(gitT(t, d, "show", "HEAD:"+coordPath), "- [x]") }
	if p, out := retryT(d); len(p) != 1 || p[0] != "U.1" || out != "" || !exists(pend) || ticked() {
		t.Errorf("the retry passes over a held lock: %v %q", p, out)
	}
	if code, out, _ := call(t, d, "record", "U.1"); code != exitFail || out != "FAIL record: a record of U.1 is running\n" || ticked() {
		t.Errorf("a record by hand FAILs while the lock is held: %d %q", code, out)
	}
	syscall.Flock(int(lk.Fd()), syscall.LOCK_UN)
	if p, out := retryT(d); len(p) != 0 || !strings.HasPrefix(out, "OK record U.1 ") || exists(pend) || !ticked() {
		t.Errorf("the retry lands it once the lock is free: %v %q", p, out)
	}
}
