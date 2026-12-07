package main

import (
	"path/filepath"
	"testing"
)

// A `#### ` heading inside a code fence (a pasted block) is no unit of the
// doc, for readPlan and so for next, kickoff --check, record and wait.
func TestAUV13FencedHeadingNoUnit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "t.md")
	write(t, p, "# T\nCommit prefix: `T <unit>: …`\n\n### Phase 1 — one\n\n"+
		"#### P.1 First\nTier: common · Entry: signed off.\nWrites: a.md\nDone: y\n- [x] `evidence:` abc1234\n\n"+
		"## 9. Step log\n\n- 2026-11-30 · executive · a pasted block:\n\n```\n#### A4 Pasted block\nTier: common · Entry: none.\nWrites: b.md\nDone: y\n- [ ] `evidence:`\n```\n", 0o644)
	d, err := readPlan(p)
	if err != nil {
		t.Fatal(err)
	}
	if b := d.find("A4"); b != nil {
		t.Errorf("a fenced heading read as a unit: %+v", *b)
	}
}
