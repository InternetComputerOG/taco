package main

import (
	"path/filepath"
	"testing"
)

// A sentence that delegates sign-off and then says the developer is
// not asked is a delegation; the negation belongs to another clause.
func TestAUV82SignoffDelegatedNegationInLaterClause(t *testing.T) {
	bo := filepath.Join(t.TempDir(), "b.md")
	how := "Sign-off is delegated, so the developer is not asked."
	write(t, bo, "# B\n\n## How to use\n\n"+how+"\n\n## Runs\n\n| run | status | doc |\n|---|---|---|\n| r1 | planned | — |\n\n## Briefs\n\n### r1\n\n**Entry:** none\n\n", 0o644)
	if !signoffDelegated(bo, "r1") {
		t.Errorf("How to use %q: delegated=false, want true", how)
	}
}
