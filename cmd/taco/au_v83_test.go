package main

import (
	"path/filepath"
	"testing"
)

// "e.g. " is not the end of a sentence; a delegation whose sentence
// holds it is still one sentence naming sign-off and a delegation.
func TestAUV83SignoffDelegatedAbbreviation(t *testing.T) {
	bo := filepath.Join(t.TempDir(), "b.md")
	how := "Sign-off of each plan, e.g. a loop run's, is delegated to its architect."
	write(t, bo, "# B\n\n## How to use\n\n"+how+"\n\n## Runs\n\n| run | status | doc |\n|---|---|---|\n| r1 | planned | — |\n\n## Briefs\n\n### r1\n\n**Entry:** none\n\n", 0o644)
	if !signoffDelegated(bo, "r1") {
		t.Errorf("How to use %q: delegated=false, want true", how)
	}
}
