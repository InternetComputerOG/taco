package main

import (
	"testing"
)

// Exit's scope reads the Writes: list as paths, so a file the block names
// is not in outside=: a child's file named from the parent (`../kid/…`), a
// Writes: naming the child's whole root, a brace list.
func TestAUV44WritesNamesTheFile(t *testing.T) {
	root, kid, doc := "/w/p", "/w/kid", "work/plans/t.md"
	for _, c := range []struct{ name, writes, file, r string }{
		{"a child file named ../kid/<path>", "../kid/src/a.ts, ../kid/docs/component.md.", "docs/component.md", kid},
		{"the child's whole root", "`../kid/`", "src/b.ts", kid},
		{"a brace list", "`src/{a,b}.ts`", "src/a.ts", root},
	} {
		if out := outside(root, c.r, doc, c.writes, []string{c.file}); len(out) != 0 {
			t.Errorf("%s: Writes: %q names %s, but outside= lists %v", c.name, c.writes, c.file, out)
		}
	}
}
