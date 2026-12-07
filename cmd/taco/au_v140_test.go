package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// A unit whose exit passed by the hand `taco exit <unit> --end` (the
// act the wait's VERDICT line names, record to follow) is not startable
// again: its record is pending, or next does not offer it.
func TestAUV140HandExitNotRespawned(t *testing.T) {
	d := coordFix(t, greenYAML)
	s := stubHerdr(t)
	live(t, s, "t-u-1", "w1 w1:p3")
	if code, out, _ := call(t, d, "exit", "U.1", "--end"); code != exitOK || !strings.Contains(out, "OK exit U.1 ended=t-u-1") {
		t.Fatalf("exit --end: %d %q", code, out)
	}
	_, nx, _ := call(t, d, "next")
	if !exists(filepath.Join(d, "work", "scratch", "record-U.1.args")) && strings.Contains(nx, "NEXT U.1 ") {
		t.Errorf("an exited, unrecorded unit is offered again with no pending record: %q", nx)
	}
}
