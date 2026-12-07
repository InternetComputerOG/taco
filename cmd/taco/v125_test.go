package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A GREEN unit's findings once had no key, so they rode under resolved: and
// the wait cleared the unit without a word; they surfaced only at the run's
// close. Replayed from a real unit's end (testdata/v125.jsonl, its Stop, and
// v125-yaml.md, its YAML with the five findings under findings:), the YAML
// saved as the stop gate saves it: the wait clears and records the unit,
// then wakes the executive with FINDINGS and the five items.
func TestV125FindingsWake(t *testing.T) {
	d, _ := waitFix(t)
	b, err := os.ReadFile(filepath.Join("testdata", "v125.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	stamp := regexp.MustCompile(`"t":"[^"]*"`)
	var stop string
	for _, l := range lines(string(b)) {
		if strings.Contains(l, `"kind":"event"`) && strings.Contains(l, `"event":"Stop"`) {
			stop = stamp.ReplaceAllString(l, `"t":"`+ts(0)+`"`)
		}
	}
	y, err := os.ReadFile(filepath.Join("testdata", "v125-yaml.md"))
	if err != nil || stop == "" {
		t.Fatalf("fixture: %v %q", err, stop)
	}
	logRecs(t, d, coordSID, stop, gateSaw(t, d, "U.1", string(y)))
	code, out := waitCall(t, d, "--timeout", "0")
	want := []string{"OK exit U.1 ended=t-u-1\n", "OK record U.1 commit=",
		"FINDINGS U.1 5: route each by ends.md §2 into §4.3; taco findings U.1; then taco wait\n"}
	for i := 1; i <= 5; i++ {
		want = append(want, "- route 3: a finding for the executive, not fixed: item "+string(rune('0'+i))+"\n")
	}
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("want %q in %q (%d)", w, out, code)
		}
	}
	if code != exitOK || strings.Contains(out, "OK spawn") || u1Line(t, d) != nil {
		t.Errorf("the wait returns on FINDINGS, the unit cleared, nothing spawned: %d %q", code, out)
	}
	r, _ := os.ReadFile(filepath.Join(d, "work", "plans", "coord.records.jsonl"))
	if strings.Count(string(r), `"route":3`) != 5 {
		t.Errorf("the records line holds the five findings: %s", r)
	}
}
