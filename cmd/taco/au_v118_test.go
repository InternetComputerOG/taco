package main

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// AU V118: a unit whose work is in a child ends GREEN at a root whose HEAD is
// the executive's step-log commit; the stop gate's end check FAILs subject and
// board and its remedy reads `taco commit -m "Step log: …" …`, which taco
// commit refuses in the unit's session (`subject "Step log: …" is not "CL
// B.1: …"`; caplink 04390125:529, 575). Correct: the remedy names a subject
// taco commit accepts in that session.
func TestAUV118GateRemedySubject(t *testing.T) {
	d := coordFix(t, "")
	write(t, filepath.Join(d, "work", "plans", "notes.md"), "n\n", 0o644)
	gitT(t, d, "add", "work/plans/notes.md")
	gitT(t, d, "commit", "-q", "-m", "Step log: U.0 done at abc1234; U.1 next")
	out := stop(t, d, stopIn(coordSID, "last_assistant_message", greenYAML))
	r, _ := out["reason"].(string)
	m := regexp.MustCompile(`taco commit -m "([^"]*)"`).FindStringSubmatch(r)
	if out["decision"] != "block" || m == nil {
		t.Fatalf("no end-check block naming taco commit: %v", out)
	}
	if !strings.HasPrefix(m[1], "T U.1: ") {
		t.Errorf("the gate's remedy subject %q is one taco commit refuses in U.1's session (want \"T U.1: …\"): %q", m[1], r)
	}
	// What taco commit says to that remedy in the unit's session.
	t.Setenv("HERDR_PANE_ID", "w1:p3")
	code, _, errOut := call(t, d, "commit", "-m", m[1], "work/plans/notes.md")
	if code != exitOK {
		t.Logf("taco commit on the remedy: %d %q", code, errOut)
	}
}
