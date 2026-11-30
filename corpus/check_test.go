package corpus

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gateDoc = `<!-- doc key=bb class=reference owns=— wins=b local-refs="§N" -->
# B

## 1. One
<!-- span id=bb.one claim="One." areas=— n="Probe rule" load="x" skip="y" -->
See bb.two and §2.

## 2. Two
<!-- span id=bb.two claim="Two." areas=— n=— load="x" skip="y" -->
Text.
`

const gateClaude = "# p\n\nInvariants:\n- **Probe rule.** A rule.\n"

// gateTree is a corpus every gate and every citation passes, its lock written.
func gateTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, ".claude/project.json", `{"corpus": {"areas": []}}`)
	write(t, root, "CLAUDE.md", gateClaude)
	write(t, root, "docs/toc.md", strings.ReplaceAll(tocNoRev, "a.md", "b.md"))
	write(t, root, "docs/b.md", gateDoc)
	write(t, root, "docs/decisions.md", "# Decisions\n")
	lock(t, root, LockOptions{})
	if f := run(root); len(f) != 0 {
		t.Fatalf("fixture not green: %v", f)
	}
	return root
}

func run(root string) []string {
	c := Citations(root, []string{"CLAUDE.md", "docs/decisions.md"})
	return append(c.Findings, Gates(root).Findings...)
}

func edit(t *testing.T, root, rel, old, nw string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil || !strings.Contains(string(b), old) {
		t.Fatalf("%s: no %q", rel, old)
	}
	write(t, root, rel, strings.Replace(string(b), old, nw, 1))
}

func wantFinding(t *testing.T, root, want string) {
	t.Helper()
	f := run(root)
	for _, x := range f {
		if strings.Contains(x, want) {
			return
		}
	}
	t.Fatalf("no finding %q in %v", want, f)
}

func TestEmptiedClaim(t *testing.T) {
	root := gateTree(t)
	edit(t, root, "docs/b.md", `claim="One."`, `claim=""`)
	wantFinding(t, root, "bb.one: no claim")
}

// UT-I11: decisions.md is history.
func TestDecisionsAsHistory(t *testing.T) {
	root := gateTree(t)
	edit(t, root, "docs/b.md", "\n## 2. Two\n<!-- span id=bb.two claim=\"Two.\" areas=— n=— load=\"x\" skip=\"y\" -->\nText.\n", "")
	edit(t, root, "docs/b.md", "See bb.two and §2.", "See §1.")
	lock(t, root, LockOptions{})
	write(t, root, "docs/decisions.md", "# Decisions\n- span: bb.two\n")
	if f := run(root); len(f) != 0 {
		t.Fatalf("a retired id in decisions.md: %v", f)
	}
	write(t, root, "docs/decisions.md", "# Decisions\n- span: bb.two, bb.never-was\n")
	wantFinding(t, root, "docs/decisions.md:2: dangling citation bb.never-was")
	write(t, root, "CLAUDE.md", gateClaude+"\nbb.two\n")
	wantFinding(t, root, "CLAUDE.md:6: cites retired id bb.two")
}

// UT-I12: both invariant cases.
func TestInvariantNames(t *testing.T) {
	root := gateTree(t)
	edit(t, root, "docs/b.md", `n="Probe rule"`, `n="Probe rlue"`)
	wantFinding(t, root, "n names `Probe rlue`, not an invariant")
	wantFinding(t, root, "CLAUDE.md:1: invariant `Probe rule` is served by no span's n=")
}

// F4: a project's form, `<span id>#<name>` on the Invariants line itself.
func TestInvariantNamesInline(t *testing.T) {
	root := gateTree(t)
	edit(t, root, "CLAUDE.md", "Invariants:\n- **Probe rule.** A rule.\n", "Invariants: `bb.one#Probe rule` (each statement).\n")
	if f := Gates(root).Findings; len(f) != 0 { // the citation gate resolves the row against keys=
		t.Fatalf("%v", f)
	}
	edit(t, root, "docs/b.md", `n="Probe rule"`, `n="Probe rlue"`)
	wantFinding(t, root, "n names `Probe rlue`, not an invariant")
}

// C.1: a doc key may hold a digit after its first letter.
func TestSpanIDGrammar(t *testing.T) {
	for id, bad := range map[string]bool{"v001.x": false, "1v.x": true, "V1.x": true} {
		root := gateTree(t)
		edit(t, root, "docs/b.md", "span id=bb.one ", "span id="+id+" ")
		f := strings.Join(Gates(root).Findings, "\n")
		if strings.Contains(f, "id "+id+" is not <doc-key>") != bad || !strings.Contains(f, id+" does not match the document key") {
			t.Errorf("%s: %s", id, f)
		}
	}
}

// IC6: a gap without closes-by.
func TestGapWithoutClosesBy(t *testing.T) {
	root := gateTree(t)
	edit(t, root, "docs/b.md", "Text.\n", "Text.\n[GAP:ok] open: fine? closes-by: run\n[GAP:no-close] open: who decides?\n")
	f := run(root)
	if len(f) != 1 || !strings.Contains(f[0], "docs/b.md:12: gap no-close has no closes-by:") {
		t.Fatalf("%v", f)
	}
}

func TestDanglingCitationAndOrdinal(t *testing.T) {
	root := gateTree(t)
	edit(t, root, "docs/b.md", "See bb.two and §2.", "See bb.nope and §9.")
	wantFinding(t, root, "docs/b.md:6: dangling citation bb.nope")
	wantFinding(t, root, "section ordinal §9 resolves to no heading")
}

// I103: a dangling mirror is one finding, under Mirror currency.
func TestDanglingMirrorOnce(t *testing.T) {
	root := gateTree(t)
	edit(t, root, "docs/b.md", `n=— load="x" skip="y" -->`, `n=— load="x" skip="y" mirrors=bb.gone -->`)
	lock(t, root, LockOptions{})
	f := run(root)
	if len(f) != 1 || !strings.Contains(f[0], "bb.two: mirrors bb.gone, which resolves to no span or item anchor") {
		t.Fatalf("%v", f)
	}
}

// I107: defers and glossary are optional; I111: protected is not checked.
func TestHeadFields(t *testing.T) {
	root := gateTree(t)
	edit(t, root, "docs/b.md", "wins=b ", `wins=b protected="Nothing here" `)
	if f := run(root); len(f) != 0 {
		t.Fatalf("%v", f)
	}
	edit(t, root, "docs/b.md", "wins=b ", "")
	wantFinding(t, root, "head block missing required field `wins`")
}

func TestCitationExemptions(t *testing.T) {
	rx := citeREOf([]string{"docspec"})
	for line, want := range map[string]string{
		"see docspec.gates.":                     "docspec.gates",
		"docspec.<slug> and docspec.class.*":     "",
		"docs/docspec.x and .env.docspec.y":      "",
		"docspec.toc.md":                         "",
		"row docspec.gates#Head present, more":   "docspec.gates#Head present",
		"<!-- span id=docspec.a claim=\"x\" -->": "",
	} {
		var got []string
		for _, tk := range CitationTokens(rx, line) {
			got = append(got, tk.Text)
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%q: %v, want %q", line, got, want)
		}
	}
	if formToRE("§N.N").MatchString("§a") || !formToRE("step Na").MatchString("step 2c") || !formToRE("M1..M9").MatchString("M4") {
		t.Error("formToRE")
	}
}
