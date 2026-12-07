package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// AU V163: the done line's run= is the board of the commit it records, not
// the first run cited (A.6: "before review" first, the commit's board second).
func TestAUV163DoneLineRun(t *testing.T) {
	d := coordFix(t, "")
	old, last := "20261202T005634Z-1-aaaaaaaaaaaa", "20261202T010137Z-1-bbbbbbbbbbbb"
	saveYAML(t, d, "U.1", "verdict: GREEN\nchecks:\n  - \"taco verify (full board, before review): OK verify stages=2 run="+old+"\"\n  - \"taco commit (full board on the commit, pushed): OK verify stages=2 run="+last+"\"\n")
	stubHerdr(t)
	if code, out, errOut := call(t, d, "record", "U.1"); code != exitOK {
		t.Fatalf("record: %d %q %q", code, out, errOut)
	}
	doc := string(must(os.ReadFile(filepath.Join(d, "work", "plans", "coord.md"))))
	if !strings.Contains(doc, "; run="+last) {
		t.Errorf("the done line names the older run: %q", doc[strings.Index(doc, "· U.1 ·"):])
	}
}
