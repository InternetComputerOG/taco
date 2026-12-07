package main

import (
	"strings"
	"testing"
)

// AU V12: a done line never lands inside a code fence of the step-log
// section (W.7's went into ab6's paste).
func TestAUV12StepLogNotInFence(t *testing.T) {
	doc := "## 8. Step log\n\n- 2026-11-30 · W.6 · done at 1111111\n- 2026-11-30 · executive · paste for ab6:\n\n```\n- step one of the paste\n- step two\n```\n"
	got, _ := addStepLog(strings.Split(doc, "\n"), "- 2026-11-30 · W.7 · done at 2222222")
	in := false
	for _, l := range got {
		if strings.HasPrefix(l, "```") {
			in = !in
			continue
		}
		if in && strings.Contains(l, "W.7 · done") {
			t.Fatalf("the done line is inside the fence:\n%s", strings.Join(got, "\n"))
		}
	}
}
