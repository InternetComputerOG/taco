package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// The kickoff read a review point from the heading's "(review point)"
// mark alone, so a merge unit (loops.md: "every merge unit is a review
// point") and a block whose body asks for its reviewers are told "not a
// review point", and kickoff --check names neither. Correct: either the
// kickoff calls them review points, or --check FAILs the block.
func TestAUV129MergeUnitReviewPoint(t *testing.T) {
	isolate(t)
	doc := strings.Replace(planFixture, "### Phase 2 — two",
		"#### M-r1 Merge loop r1\nTier: common · Entry: P.2 ticked.\n```\nWrites: src/\nDone: merged.\n```\n- [ ] `evidence:`\n\n"+
			"#### C-x Build x\nTier: common · Entry: P.2 ticked.\n```\nWrites: src/\nDo: build. Review point: verifier and spec-reviewer.\nDone: built.\n```\n- [ ] `evidence:`\n\n"+
			"### Phase 2 — two", 1)
	sf := planProject(t, doc)
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=abc1234\n", 0o644)
	_, chk, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md")
	for _, u := range []string{"M-r1", "C-x"} {
		_, k, _ := call(t, sf, "kickoff", u, "work/plans/t.md")
		if strings.Contains(k, "This unit is not a review point") && !strings.Contains(chk, "FAIL "+u+" review-point") {
			t.Errorf("%s: kickoff says not a review point, and --check is silent: %q", u, chk)
		}
	}
}
