package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A child unit at a review point was told only "Review base <sha>: this
// unit is a review point."; its entry is the child's own skill, not
// /implement, so nothing asked it for the verifier, and child units sent
// GREEN with none. Correct: a child's review-point kickoff names the
// verifier run that taco exit's review check reads.
func TestAUV138ChildReviewPointAsksVerifier(t *testing.T) {
	isolate(t)
	sf := planProject(t, planFixture)
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=abc1234\n", 0o644)
	kid := filepath.Join(filepath.Dir(sf), "kid")
	if err := os.MkdirAll(kid, 0o755); err != nil {
		t.Fatal(err)
	}
	_, out, _ := call(t, sf, "kickoff", "P.3", "work/plans/t.md", "--cwd", kid)
	head, _, _ := strings.Cut(out, "\n\n#### ")
	if !strings.Contains(head, "this unit is a review point") {
		t.Fatalf("P.3 is a review point: %q", head)
	}
	if !strings.Contains(head, "verifier") {
		t.Errorf("a child's review-point kickoff does not ask for the verifier run taco exit checks: %q", head)
	}
}
