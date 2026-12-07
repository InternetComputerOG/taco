package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// AU V5 (public F75): cmdRecord writes the doc (the phase's last tick and
// `Refresh:` turned `Refreshed:`, record.go:195) before clearedUnit sets
// due=phase (record.go:199). A kill between the two leaves the doc's state
// with no due= in the header, and no reader derives it again: the retry is
// refused ("already ticked") and the wait spawns the next phase's unit. The
// correct behaviour: the phase's end still brings its review.
func TestAUV5PhaseDueSurvivesKillAfterDocWrite(t *testing.T) {
	d, s := refreshFix(t, phaseDoc(3, 2, "Refresh: yes\n"), "cleared=2")
	setJSON(t, d, projectJSON, "refresh_units", "0")
	doc := filepath.Join(d, "work", "plans", "coord.md")
	// The state record.go:195 leaves when killed before l.199: P.3 ticked,
	// Refreshed:, the done line; the header untouched.
	b := readFileT(t, doc)
	b = strings.Replace(b, "#### P.3 Unit\nTier: common\nWrites: src/\nDone: y\n- [ ] `evidence:`", "#### P.3 Unit\nTier: common\nWrites: src/\nDone: y\n- [x] `evidence:` abc1234", 1)
	b = strings.Replace(b, "Refresh: yes", "Refreshed: 2026-01-01", 1)
	b += "- 2026-01-01 · P.3 · done at abc1234\n"
	write(t, doc, b, 0o644)
	if hdr(d, "due") != "" {
		t.Fatalf("fixture: due=%q", hdr(d, "due"))
	}
	if code, out, _ := call(t, d, "record", "P.3", "--evidence", "abc1234"); code == exitOK {
		t.Logf("the retry: %q", out)
	}
	write(t, filepath.Join(s, "status-t-architect-r1"), "working", 0o644)
	_, out := waitCall(t, d, "--timeout", "0")
	if hdr(d, "due") != "phase" && !strings.Contains(out, "REFRESH ") && !strings.Contains(out, "OK spawn t-architect-r1 ") {
		t.Errorf("the Refresh: phase ended with no review: due=%q, the wait printed %q", hdr(d, "due"), out)
	}
}
