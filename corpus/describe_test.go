package corpus

import (
	"bytes"
	"strings"
	"testing"
)

// D6: describe's route resolves a locked corpus, by key and by file name,
// with unpadded rows and no hint line (I97).
func TestRouteResolves(t *testing.T) {
	root := corpusTree(t, tocNoRev)
	lock(t, root, LockOptions{})
	want := "a.md · 2 spans · corpus rev 1\n  aa.one  a.md:6  x  | skip: y\n  aa.two  a.md:14  x  | skip: y\n"
	for _, target := range []string{"aa", "a.md", "docs/a.md"} {
		var b bytes.Buffer
		if code, msg := DescribeRoute(root, target, &b); code != 0 || msg != "" || b.String() != want {
			t.Fatalf("%s: %d %q\n%s", target, code, msg, b.String())
		}
	}
	if code, msg := DescribeRoute(root, "zz", &bytes.Buffer{}); code != 2 || !strings.Contains(msg, "Doc keys: aa") {
		t.Fatalf("%d %q", code, msg)
	}
}

// I98: no closing status line; an item anchor is named as one.
func TestSpan(t *testing.T) {
	root := corpusTree(t, tocNoRev)
	lock(t, root, LockOptions{})
	var b bytes.Buffer
	if code, _ := DescribeSpan(root, "aa.two", &b); code != 0 ||
		!strings.HasPrefix(b.String(), "aa.two · docs/a.md:14-19 · class reference · corpus rev 1\n") ||
		!strings.Contains(b.String(), "mirrors: aa.one\n---\n## Two\n") || strings.Contains(b.String(), "status:") {
		t.Fatalf("%d\n%s", code, b.String())
	}
	if code, msg := DescribeSpan(root, "aa.one.i1", &bytes.Buffer{}); code != 2 || !strings.Contains(msg, "item anchor in span aa.one") {
		t.Fatalf("%d %q", code, msg)
	}
}

func TestAsk(t *testing.T) {
	root := corpusTree(t, tocNoRev)
	lock(t, root, LockOptions{})
	write(t, root, "docs/decisions.md", "# Decisions\n- chose TWO over three\n")
	var b bytes.Buffer
	if code := DescribeAsk(root, "two", &b); code != 0 || !strings.Contains(b.String(), "aa.two · span · docs/a.md:14\n") ||
		!strings.Contains(b.String(), "docs/decisions.md · record line · docs/decisions.md:2\n") {
		t.Fatalf("%d\n%s", code, b.String())
	}
	if code := DescribeAsk(root, "nothing-here", &b); code != 1 {
		t.Fatalf("%d", code)
	}
}

// IC6: --gaps lists the well-formed marker, one line, and not the one
// without closes-by (that is the form gate's finding).
func TestGapsLine(t *testing.T) {
	root := gateTree(t)
	edit(t, root, "docs/b.md", "Text.\n", "Text.\n[GAP:ok] open: fine? closes-by: run\n[GAP:no-close] open: who decides?\n")
	var b bytes.Buffer
	if code, _ := DescribeGaps(root, "", &b); code != 0 || b.String() != "docs/b.md:11 ok run\nstatus: 1 gap(s)\n" {
		t.Fatalf("%d\n%s", code, b.String())
	}
	if code, _ := DescribeGaps(root, "nope", &b); code != 2 {
		t.Fatalf("%d", code)
	}
}
