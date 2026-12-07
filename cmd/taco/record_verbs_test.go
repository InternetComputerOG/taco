package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// verbsFix is coordFix with a records file of two records of U.1 (the first
// a VERDICT judged by hand, with no YAML, the second the GREEN) and one of
// U.2, and U.1's session log holding a verifier's stop (an event and its
// tokens record) and an unrelated event.
func verbsFix(t *testing.T) string {
	t.Helper()
	d := coordFix(t, "")
	write(t, filepath.Join(d, "work", "plans", "coord.records.jsonl"),
		`{"v":1,"unit":"U.1","at":"2026-12-02T10:00:00Z","verdict":"","sha":"","repo":"","session":"","commits":[],"run":"","evidence":["D2"],"findings":[],"resolved":"","outside":[],"log":"judged","yaml":""}`+"\n"+
			`{"v":1,"unit":"U.1","at":"2026-12-02T11:00:00Z","verdict":"GREEN","sha":"abc1234","repo":"","session":"`+coordSID+`","commits":["abc1234"],"run":"20261124T172110Z-1-146f4d484289","evidence":["20261124T172110Z-1-146f4d484289","abc1234"],"findings":[{"what":"the gate reads x","route":3},{"what":"a later unit's y","route":2}],"resolved":"","outside":[],"log":"","yaml":"verdict: GREEN\nchecks: OK verify\n"}`+"\n"+
			`{"v":1,"unit":"U.2","at":"2026-12-02T12:00:00Z","verdict":"GREEN","sha":"def5678","repo":"","session":"","commits":[],"run":"","evidence":["def5678"],"findings":[{"what":"z","route":1}],"resolved":"","outside":[],"log":"","yaml":""}`+"\n", 0o644)
	logRecs(t, d, coordSID,
		`{"kind":"event","event":"SubagentStart","atype":"verifier","aid":"a1","t":"2026-12-02T10:59:00Z"}`,
		`{"kind":"tokens","event":"SubagentStop","atype":"verifier","aid":"a1","t":"2026-12-02T10:59:30Z"}`,
		`{"kind":"event","event":"SubagentStop","atype":"verifier","aid":"a1","t":"2026-12-02T10:59:30Z"}`)
	return d
}

// taco log prints each record of the unit, oldest first: its line, its YAML
// whole, and one line per subagent its session's log saw stop.
func TestLogVerb(t *testing.T) {
	d := verbsFix(t)
	code, out, _ := call(t, d, "log", "U.1")
	want := "U.1 - at=2026-12-02T10:00:00Z sha= run= evidence=D2\n" +
		"U.1 GREEN at=2026-12-02T11:00:00Z sha=abc1234 run=20261124T172110Z-1-146f4d484289 evidence=20261124T172110Z-1-146f4d484289,abc1234\n" +
		"verdict: GREEN\nchecks: OK verify\n" +
		"subagent verifier a1 2026-12-02T10:59:30Z\n"
	if code != exitOK || out != want {
		t.Errorf("log U.1: %d\n%s\nwant\n%s", code, out, want)
	}
	if code, out, _ := call(t, d, "log", "U.9"); code != exitFail || out != "no record of U.9 in work/plans/coord.records.jsonl\n" {
		t.Errorf("no record: %d %q", code, out)
	}
	if code, _, _ := call(t, d, "log"); code != exitUsage {
		t.Errorf("no unit: %d", code)
	}
	os.Remove(filepath.Join(d, "work", "plans", "coord.records.jsonl"))
	if code, out, _ := call(t, d, "log", "U.1"); code != exitFail || out != "no record of U.1 in work/plans/coord.records.jsonl\n" {
		t.Errorf("an absent file: %d %q", code, out)
	}
	write(t, filepath.Join(d, "work", "plans", "coord.records.jsonl"), `{"v":1,"unit":"U.1"}`+"\n"+`{"v":2,"unit":"U.1"}`+"\n", 0o644)
	if code, out, _ := call(t, d, "log", "U.1"); code != exitFail || out != "FAIL work/plans/coord.records.jsonl: line 2 is not a records line\n" {
		t.Errorf("a line of an unknown v: %d %q", code, out)
	}
}

// taco findings prints each finding as <unit>#<n> · route <r> · <what>, in
// file order, then the count line; an absent file is a count of nothing.
func TestFindingsVerb(t *testing.T) {
	d := verbsFix(t)
	code, out, _ := call(t, d, "findings")
	if want := "U.1#1 · route 3 · the gate reads x\nU.1#2 · route 2 · a later unit's y\nU.2#1 · route 1 · z\n3 finding(s) in 3 record(s)\n"; code != exitOK || out != want {
		t.Errorf("findings: %d %q", code, out)
	}
	if code, out, _ := call(t, d, "findings", "U.2"); code != exitOK || out != "U.2#1 · route 1 · z\n1 finding(s) in 1 record(s)\n" {
		t.Errorf("findings U.2: %d %q", code, out)
	}
	if code, _, _ := call(t, d, "findings", "U.1", "U.2"); code != exitUsage {
		t.Errorf("two units: %d", code)
	}
	os.Remove(filepath.Join(d, "work", "plans", "coord.records.jsonl"))
	if code, out, _ := call(t, d, "findings"); code != exitOK || out != "0 finding(s) in 0 record(s) (no work/plans/coord.records.jsonl)\n" {
		t.Errorf("an absent file: %d %q", code, out)
	}
	write(t, filepath.Join(d, "work", "plans", "coord.records.jsonl"), "not json\n", 0o644)
	if code, out, _ := call(t, d, "findings"); code != exitFail || out != "FAIL work/plans/coord.records.jsonl: line 1 is not a records line\n" {
		t.Errorf("a bad line: %d %q", code, out)
	}
}

// The gate takes findings:, and FAILs an item that names no route 1-4.
func TestFindingsGate(t *testing.T) {
	y := "verdict: GREEN\nchecks: OK verify run=20261124T172110Z-1-146f4d484289\nfindings:\n  - \"route 3: x, not fixed here\"\n  - route 5: y\n  - z\n  - |\n    route 2: a literal\n    item\n"
	got := strings.Join(yamlFaults(y, nil), "\n")
	if got != "FAIL yaml: findings: item 2 names no route 1-4\nFAIL yaml: findings: item 3 names no route 1-4" {
		t.Errorf("faults: %q", got)
	}
}
