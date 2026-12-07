package corpus

import (
	"bytes"
	"testing"
)

// The Look up line says `--ask <words>`: a query of several words finds the
// record line and the span that hold its words, though they are not one
// contiguous phrase there; a query of five words a record line holds four of
// once answered "no match" while two of them hit.
func TestAUV133AskWords(t *testing.T) {
	root := gateTree(t)
	write(t, root, "docs/decisions.md", "# Decisions\n\n- now: the test area is the North Field capture area, chosen by a rule.\n")
	var w bytes.Buffer
	if code := DescribeAsk(root, "test area North Field geometry", &w); code != 0 {
		t.Errorf("--ask of words, one record line holding most of them: exit %d, %q", code, w.String())
	}
	w.Reset()
	if code := DescribeAsk(root, "two bb", &w); code != 0 {
		t.Errorf("--ask of words naming span bb.two out of order: exit %d, %q", code, w.String())
	}
}
