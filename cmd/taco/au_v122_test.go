package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// AU V122: next held a unit by ticks alone: its Entry:'s row ids and Serial:
// lines. A common-tier Entry: in words held nothing, and an unanswered ask's
// `blocks=` (loops.md §3) was read by no code, so next named the blocked unit
// NEXT and the wait spawned it. Neither unit is NEXT.
func TestAUV122EntryAndAskBlocksHold(t *testing.T) {
	for _, c := range []struct{ name, entry, ask string }{
		{"a prose Entry", "Entry: after the latest J verdicts meet metric (a)'s bar.\n", ""},
		{"an ask's blocks=", "Entry: none.\n", "ask area unit=R.2 blocks=M.1,X.2c\nThe child needs a field.\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := t.TempDir()
			write(t, filepath.Join(d, projectJSON), `{"prefix":"t"}`, 0o644)
			write(t, filepath.Join(d, "work", "plans", "l.md"), "# l\nCommit prefix: `T <unit>: …`\n\n### Phase 1 — one\n\n#### M.1 Unit\nTier: common\n"+c.entry+"Writes: src/\nDone: y\n- [ ] `evidence:`\n\n## Step log\n\n- 2026-01-01 · architect · drafted\n", 0o644)
			write(t, filepath.Join(d, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- handoff=- doc=work/plans/l.md\n", 0o644)
			if c.ask != "" {
				write(t, filepath.Join(d, "work", "scratch", "asks", "area.md"), c.ask, 0o644)
			}
			nx, msg := nextUnits(d, "work/plans/l.md")
			if msg != "" {
				t.Fatal(msg)
			}
			if len(nx) > 0 && strings.HasPrefix(nx[0], "NEXT M.1") {
				t.Errorf("%s holds M.1, yet next names it: %q", c.name, nx)
			}
		})
	}
}
