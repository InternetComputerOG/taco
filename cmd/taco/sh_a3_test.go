package main

import (
	"strings"
	"testing"
)

// ship F16: a developer close-out row (a loop's X.2) was
// spawned as a unit, and READY waited on its line. A row whose Session: is
// the developer is a developer row whatever its heading spells: next never
// starts it, and kickoff --check asks it for no review mark.
func TestSHA3DeveloperRowBySession(t *testing.T) {
	isolate(t)
	const head = "# T\nsigned-off: 2026-12-01\n\nCommit prefix: `TT <unit>: …` here.\n\n## 6. Checklist\n\n### Phase 1 — one\n\n" +
		"#### P.1 First (review point)\nTier: common · Entry: signed off.\n```\nWrites: a.md\nDone: x.\n```\n- [x] `evidence:` abc\n\n"
	const row = "Gates nothing.\n- **Session:** the developer.\nTier: common\n- **Writes:** this doc.\n- **Done:** the developer's tick, with its date.\n- [ ] `evidence:`\n\n## 9. Step log\n\n- 2026-01-01 · drafted\n"
	for _, c := range []struct{ heading, next string }{
		// the loop's heading, as written: its note's form of the mark.
		{"X.2 · Developer close-out (the developer's row; non-blocking) (review point; `taco kickoff --check` requires the mark on a phase's last unit, and no reviewer runs here)", "WAIT -: every row is ticked\n"},
		// the same row, its heading carrying no mark taco knows.
		{"X.2 · Developer close-out (non-blocking)", "WAIT -: every row is ticked\n"},
		{"X.2 · Developer close-out", "HUMAN X.2\n"},
	} {
		sf := planProject(t, head+"#### "+c.heading+"\n"+row)
		if _, out, _ := call(t, sf, "next", "work/plans/t.md"); out != c.next {
			t.Errorf("%s: next %q, want %q", c.heading, out, c.next)
		}
		if _, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); strings.Contains(out, "FAIL X.2") {
			t.Errorf("%s: kickoff --check %q", c.heading, out)
		}
	}
}
