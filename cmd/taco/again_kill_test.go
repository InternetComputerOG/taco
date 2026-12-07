package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// --again killed after its commit: the row stays pending (next WAITs, the
// wait spawns nothing while the retry is held), then the retry finishes it
// once, and only then the wait spawns the row.
func TestAgainKilled(t *testing.T) {
	d, pend := exitedU1(t, "--record")
	h := gitT(t, d, "rev-parse", "HEAD")
	killAt(t, d, "commit", "U.1", "--again", "--log", "re-sample")
	if a := readFileT(t, pend); !strings.HasPrefix(a, "U.1\n--again\n--at\n") {
		t.Fatalf("the args file: %q", a)
	}
	if _, out, _ := call(t, d, "next"); !strings.Contains(out, pendingWait+"\n") {
		t.Errorf("next: %q", out)
	}
	free := holdLock(t, d)
	if _, out := waitCall(t, d, "--timeout", "0"); strings.Contains(out, "OK spawn") {
		t.Errorf("the wait spawned before the run again finished: %q", out)
	}
	free()
	_, out := waitCall(t, d, "--timeout", "0")
	if !strings.Contains(out, "OK again U.1: ") || !strings.Contains(out, "OK spawn t-u-1 ") || strings.Index(out, "OK again") > strings.Index(out, "OK spawn") {
		t.Errorf("the retry finishes it, then the wait spawns: %q", out)
	}
	checkAgain(t, d, h)
}

// --again on a landed record whose disk step waits on a live unit naming
// the doc FAILs, nothing changed: HEAD, the disk, the args file.
func TestAgainDiskWaits(t *testing.T) {
	d := coordFix(t, "")
	s := stubHerdr(t)
	doc := filepath.Join(d, coordPath)
	write(t, doc, strings.Replace(coordDoc, "## 8. Status", "#### U.3 Notes\nTier: common · Entry: signed off.\nWrites: work/plans/coord.md\nDone: y\n- [ ] `evidence:`\n\n## 8. Status", 1), 0o644)
	gitT(t, d, "commit", "-q", "-am", "T U.1: a unit that writes the doc")
	saveYAML(t, d, "U.1", "verdict: GREEN\nchecks: OK verify run=20261124T172110Z-1-146f4d484289\n")
	dropUnitLine(d, "U.1")
	killAt(t, d, "commit", "U.1")
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	hd, _, _ := strings.Cut(readFileT(t, inv), "\n")
	write(t, inv, hd+"\nU.3 t-u-3 w1:p4 "+coordSID+" "+filepath.Base(d)+" 2026-11-24T00:00:00Z work 0 - 0\n", 0o644)
	live(t, s, "t-u-3", "w1 w1:p4")
	pend := filepath.Join(d, "work", "scratch", "record-U.1.args")
	h, disk, a := gitT(t, d, "rev-parse", "HEAD"), readFileT(t, doc), readFileT(t, pend)
	code, _, errOut := call(t, d, "record", "U.1", "--again")
	if code != exitUsage || !strings.Contains(errOut, "the record of U.1 is still finishing: its disk step waits on U.3; --again after it lands") {
		t.Errorf("--again beside U.3: %d %q", code, errOut)
	}
	if gitT(t, d, "rev-parse", "HEAD") != h || readFileT(t, doc) != disk || readFileT(t, pend) != a {
		t.Error("nothing changed")
	}
}
