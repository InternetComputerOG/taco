package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// A deploy unit whose repo's CLAUDE.md has no Deploy line naming a command
// (none at all, `Deploy: none.`, or words with only `taco verify`) is
// refused by --check and by spawn; one naming a command is not.
func TestKickoffDeployLine(t *testing.T) {
	spawnEnv(t)
	doc := strings.Replace(planFixture, "Tier: smartest", "Tier: deploy", 1)
	sf := withOrigin(t, planProject(t, doc))
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=abc1234\n", 0o644)
	want := "FAIL P.3 tier: Tier: `deploy`, and " + filepath.Base(sf) + "/CLAUDE.md's Deploy line names no command to run"
	for _, c := range []struct{ claude string }{{""}, {"Deploy: none.\n"}, {"Deploy: none (see `docs/x`).\n"}, {"Deploy: tbd, once `taco verify` is green.\n"}} {
		if c.claude != "" {
			write(t, filepath.Join(sf, "CLAUDE.md"), "# x\n"+c.claude, 0o644)
		}
		if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitFail || !strings.Contains(out, want) {
			t.Errorf("--check, CLAUDE.md %q: %d %q", c.claude, code, out)
		}
		if code, out, _ := call(t, sf, "spawn", "P.3", "deploy"); code != exitFail || !strings.Contains(out, want) {
			t.Errorf("spawn, CLAUDE.md %q: %d %q", c.claude, code, out)
		}
	}
	write(t, filepath.Join(sf, "CLAUDE.md"), "# x\nDeploy: `git push origin main`, once `taco verify` is green.\n", 0o644)
	if _, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); strings.Contains(out, "FAIL P.3 tier") {
		t.Errorf("a Deploy line naming a command: %q", out)
	}
}

// The kickoff's board sentence lets taco commit's board line stand on a
// tree unchanged since it, so no unit boards the same tree twice.
func TestKickoffBoardLine(t *testing.T) {
	isolate(t)
	sf := planProject(t, planFixture)
	_, out, _ := call(t, sf, "kickoff", "P.2", "work/plans/t.md")
	if !strings.Contains(out, "`taco commit`'s board line stands while the tree is unchanged since it") {
		t.Errorf("the board sentence asks a second board on an unchanged tree: %q", out)
	}
}
