package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// V18: spawn starts a unit whose block kickoff --check FAILs (no tick line,
// no Commit prefix: line); the correct spawn refuses it before the start,
// printing the lines to write.
func TestAUV18SpawnRunsKickoffCheck(t *testing.T) {
	spawnEnv(t)
	doc := strings.NewReplacer(
		"Commit prefix: `TT <unit>: …` here.\n", "",
		"Done: y.\n```\n- [ ] `evidence:`\n", "Done: y.\n```\n",
	).Replace(planFixture)
	sf := withOrigin(t, planProject(t, doc))
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=abc1234\n", 0o644)
	if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitFail {
		t.Fatalf("precondition: kickoff --check should FAIL the doc: %d %q", code, out)
	}
	code, out, _ := call(t, sf, "spawn", "P.2")
	if code == exitOK || exists(filepath.Join(sf, "work", "scratch", "kickoff-P.2.md")) {
		t.Errorf("spawn started P.2 from a block kickoff --check FAILs: %d %q", code, out)
	}
	for _, want := range []string{"FAIL doc prefix: no Commit prefix: line", "FAIL P.2 tick: no \"- [ ] `evidence:`\" line"} {
		if !strings.Contains(out, want) {
			t.Errorf("the refusal does not name %q: %q", want, out)
		}
	}
}
