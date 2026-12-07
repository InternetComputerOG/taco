package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// exitedU1 is waitFix with U.1 passed and ended by `taco exit U.1 --end`
// plus extra (the hand exit a VERDICT names), and its args file's path.
func exitedU1(t *testing.T, extra ...string) (string, string) {
	t.Helper()
	d, _ := waitFix(t)
	saveYAML(t, d, "U.1", greenYAML)
	if code, out, errOut := call(t, d, append([]string{"exit", "U.1", "--end"}, extra...)...); code != exitOK || !strings.Contains(out, "OK exit U.1 ended=t-u-1") {
		t.Fatalf("exit --end %v: %d %q %q", extra, code, out, errOut)
	}
	return d, filepath.Join(d, "work", "scratch", "record-U.1.args")
}

// holdLock holds U.1's record lock, as a record running in another process
// does, until the returned func lets it go.
func holdLock(t *testing.T, d string) func() {
	t.Helper()
	lk, err := os.OpenFile(filepath.Join(d, "work", "scratch", "record-U.1.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	syscall.Flock(int(lk.Fd()), syscall.LOCK_EX)
	return func() { lk.Close() }
}

const pendingWait = "WAIT U.1: its record is pending: taco wait finishes it, or taco record U.1 --again"

// A hand exit leaves the record pending with the line's session; next and
// status name it as the wait does, and the wait, its retry passing over a
// held lock, spawns nothing; once the lock is free the wait records it, and
// the unit is never spawned again.
func TestPendingRecordAgreed(t *testing.T) {
	d, pend := exitedU1(t)
	if a := readFileT(t, pend); a != "U.1\n--sid\n"+coordSID+"\n" {
		t.Errorf("the args file: %q", a)
	}
	free := holdLock(t, d)
	if code, out, _ := call(t, d, "next"); code != exitFail || !strings.Contains(out, pendingWait+"\n") || strings.Contains(out, "NEXT U.1") {
		t.Errorf("next: %d %q", code, out)
	}
	if _, out, _ := call(t, d, "status"); !strings.Contains(out, pendingWait+"\n") {
		t.Errorf("status: %q", out)
	}
	if _, out := waitCall(t, d, "--timeout", "0"); strings.Contains(out, "OK spawn") {
		t.Errorf("the wait spawned a pending unit: %q", out)
	}
	free()
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "OK record U.1 commit=") || strings.Contains(out, "OK spawn t-u-1 ") || exists(pend) {
		t.Errorf("the wait records it and does not respawn it: %q", out)
	}
	if r := gitT(t, d, "show", "HEAD:work/plans/coord.records.jsonl"); !strings.Contains(r, `"session":"`+coordSID+`"`) {
		t.Errorf("the records line holds the line's session: %q", r)
	}
}

// --again on a pending record not landed drops it (args and YAML), commits
// nothing, and the wait's next pass spawns the row.
func TestAgainPending(t *testing.T) {
	d, pend := exitedU1(t)
	h := gitT(t, d, "rev-parse", "HEAD")
	if code, out, errOut := call(t, d, "record", "U.1", "--again"); code != exitOK || out != "OK again U.1: its record dropped; taco wait spawns it\n" {
		t.Fatalf("--again: %d %q %q", code, out, errOut)
	}
	if exists(pend) || exists(scratchOf(d, "yaml", "U.1")) || gitT(t, d, "rev-parse", "HEAD") != h {
		t.Error("the args and YAML go, nothing committed")
	}
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "OK spawn t-u-1 ") {
		t.Errorf("the wait spawns the row: %q", out)
	}
}

// --again on a landed record: one commit unticks the row at HEAD and on
// disk, adds one run-again line and an AGAIN records line beside the old
// one; the wait's next pass spawns the row. A second --again on the
// unticked row is refused, nothing done.
func TestAgainLanded(t *testing.T) {
	d, pend := exitedU1(t, "--record")
	if exists(pend) {
		t.Fatal("the record did not finish")
	}
	h := gitT(t, d, "rev-parse", "HEAD")
	if code, out, errOut := call(t, d, "record", "U.1", "--again", "--log", "re-sample"); code != exitOK || !strings.HasPrefix(out, "OK again U.1: its record dropped; taco wait spawns it") {
		t.Fatalf("--again: %d %q %q", code, out, errOut)
	}
	checkAgain(t, d, h)
	if code, _, _ := call(t, d, "record", "U.1", "--again"); code != exitUsage || gitT(t, d, "rev-parse", "HEAD") != gitT(t, d, "rev-parse", "origin/main") {
		t.Errorf("a second --again on an unticked row: %d", code)
	}
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "OK spawn t-u-1 ") {
		t.Errorf("the wait spawns the row: %q", out)
	}
}

// checkAgain is the run again's result over h, the record's commit.
func checkAgain(t *testing.T, d, h string) {
	t.Helper()
	recs := "work/plans/coord.records.jsonl"
	if gitT(t, d, "rev-parse", "HEAD^") != h || gitT(t, d, "rev-parse", "HEAD") != gitT(t, d, "rev-parse", "origin/main") {
		t.Error("one commit, pushed")
	}
	for name, s := range map[string]string{"HEAD": gitT(t, d, "show", "HEAD:"+"work/plans/coord.md"), "disk": readFileT(t, filepath.Join(d, "work/plans/coord.md"))} {
		if !strings.Contains(s, "#### U.1 Probe\nTier: common · Entry: signed off.\nWrites: src/\nDone: y\n- [ ] `evidence:`\n") || strings.Count(s, " · U.1 · run again; re-sample") != 1 || strings.Count(s, " · U.1 · done at ") != 1 {
			t.Errorf("%s: unticked, one run-again line, the done line kept: %q", name, s)
		}
	}
	r := gitT(t, d, "show", "HEAD:"+recs)
	ls := strings.Split(r, "\n")
	if len(ls) != 2 || strings.Contains(ls[0], `"verdict":"AGAIN"`) || !strings.Contains(ls[1], `"verdict":"AGAIN"`) || !strings.Contains(ls[1], `"log":"re-sample"`) || r != readFileT(t, filepath.Join(d, recs))[:len(r)] {
		t.Errorf("the old records line kept, an AGAIN line after it: %q", r)
	}
	if exists(filepath.Join(d, "work", "scratch", "record-U.1.args")) {
		t.Error("the args file stayed")
	}
}

// --again while the retry holds the record's lock FAILs, nothing changed.
func TestAgainLocked(t *testing.T) {
	d, pend := exitedU1(t)
	h, a := gitT(t, d, "rev-parse", "HEAD"), readFileT(t, pend)
	free := holdLock(t, d)
	defer free()
	if code, out, _ := call(t, d, "record", "U.1", "--again"); code != exitFail || out != "FAIL record: a record of U.1 is running\n" {
		t.Errorf("--again under the lock: %d %q", code, out)
	}
	if gitT(t, d, "rev-parse", "HEAD") != h || readFileT(t, pend) != a || !exists(scratchOf(d, "yaml", "U.1")) {
		t.Error("nothing changed")
	}
}
