package main

import "testing"

// AU V151: a folded or literal block scalar under resolved: is its text, not
// its indicator and its raw lines joined by "; " mid-sentence.
func TestAUV151BlockScalar(t *testing.T) {
	y := "verdict: GREEN\nchecks: run=20261128T000000Z-1-aaaaaaaaaaaa\nresolved: >-\n  decision.2026-11-28-runtime-reads-declared.\n  runtimeReads declares 39 binding values on 22 rows: credits_per_unit on 15 rated rows, each with its\n  capability key.\n"
	want := "decision.2026-11-28-runtime-reads-declared. runtimeReads declares 39 binding values on 22 rows: credits_per_unit on 15 rated rows, each with its capability key."
	if got := yamlKey(y, "resolved"); got != want {
		t.Errorf("resolved: >-\n got %q\nwant %q", got, want)
	}
}
