package main

import (
	"strings"
	"testing"
)

// AU V2: the done line goes after the last step-log entry whole: not between
// a wrapped entry and its continuation, nor among a later results list of
// the same section.
func TestAUV2StepLogPlacement(t *testing.T) {
	line := "- 2026-12-02 · A.1 · done at abc1234"
	for _, c := range []struct{ name, doc, want string }{
		{"wrapped entry",
			"## 9. Step log\n\n- 2026-12-01 · sign-off · written, delegated by the brief (architect\n  SKILL §5); the round left nothing\n\n## 10. End\n",
			"## 9. Step log\n\n- 2026-12-01 · sign-off · written, delegated by the brief (architect\n  SKILL §5); the round left nothing\n" + line + "\n\n## 10. End\n"},
		{"results after the log",
			"## 8. Status and step log\n\n- 2026-12-01 · G.4 · done at 1111111\n\n### G.5 results\n\n- the review keeps the rest of\n  its lines\n- a second result\n",
			"## 8. Status and step log\n\n- 2026-12-01 · G.4 · done at 1111111\n" + line + "\n\n### G.5 results\n\n- the review keeps the rest of\n  its lines\n- a second result\n"},
	} {
		got, ok := addStepLog(strings.Split(c.doc, "\n"), line)
		if g := strings.Join(got, "\n"); !ok || g != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, g, c.want)
		}
	}
}
