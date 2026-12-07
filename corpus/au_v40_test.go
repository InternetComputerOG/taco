package corpus

import (
	"strings"
	"testing"
)

// A citation of a quoted heading in another file ("as REFERENCE.md
// section \"User settings (outside the repo)\" records") must fail once that
// heading is renamed, as a dangling span id or section ordinal does.
func TestAUV40QuotedHeadingRename(t *testing.T) {
	root := gateTree(t)
	write(t, root, "REFERENCE.md", "# R\n\n## User settings (kept elsewhere)\n\nText.\n")
	edit(t, root, "docs/b.md", "See bb.two and §2.", "See bb.two and §2, as `REFERENCE.md` section \"User settings (outside the repo)\" records.")
	for _, f := range run(root) {
		if strings.Contains(f, "User settings (outside the repo)") {
			return
		}
	}
	t.Fatalf("no finding names the renamed heading \"User settings (outside the repo)\": %v", run(root))
}

// docs/decisions.md is dated history: a heading it quoted may since have moved.
func TestQuotedHeadingDecisionsAsHistory(t *testing.T) {
	root := gateTree(t)
	write(t, root, "REFERENCE.md", "# R\n\n## User settings (kept elsewhere)\n\nText.\n")
	write(t, root, "docs/decisions.md", "# Decisions\n- now: cites `REFERENCE.md` section \"User settings (outside the repo)\".\n")
	if f := run(root); len(f) != 0 {
		t.Fatalf("a moved heading quoted in decisions.md: %v", f)
	}
}
