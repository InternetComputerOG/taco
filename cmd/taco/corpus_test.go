package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/InternetComputerOG/taco/corpus"
)

// I119: where project.json's corpus is a path, describe reads the corpus
// there; a path that does not resolve is a usage error.
func TestDescribeCorpusLink(t *testing.T) {
	isolate(t)
	ws := t.TempDir()
	parent, child := filepath.Join(ws, "parent"), filepath.Join(ws, "child")
	write(t, filepath.Join(parent, projectJSON), `{"prefix": "p", "corpus": {"areas": []}}`, 0o644)
	write(t, filepath.Join(parent, "docs/toc.md"), "<!-- doc key=toc class=index -->\n# Index\n\n| file | class | wins on | load when | skip when |\n|---|---|---|---|---|\n| a.md | reference | a | a | — |\n", 0o644)
	write(t, filepath.Join(parent, "docs/a.md"), "<!-- doc key=aa class=reference -->\n# A\n\n## One\n<!-- span id=aa.one claim=\"One.\" areas=— n=— load=\"x\" skip=\"y\" -->\nBody.\n", 0o644)
	if _, err := corpus.Lock(parent, corpus.LockOptions{}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(child, projectJSON), `{"prefix": "c", "corpus": "../parent"}`, 0o644)
	code, out, errs := call(t, child, "describe", "--route", "aa")
	if code != 0 || !strings.Contains(out, "\n  aa.one  a.md:4  x  | skip: y\n") {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	write(t, filepath.Join(child, projectJSON), `{"prefix": "c", "corpus": "../gone"}`, 0o644)
	if code, _, errs := call(t, child, "describe", "--route", "aa"); code != 2 || !strings.Contains(errs, `the corpus is not at "../gone"`) {
		t.Fatalf("%d %q", code, errs)
	}
	if code, _, _ := call(t, child, "describe", "--route"); code != 2 {
		t.Fatalf("no target: %d", code)
	}
}

// G.2: --check writes nothing, its log included; a run with no input change
// writes nothing and its OK line says so.
func TestCorpusWritesNothing(t *testing.T) {
	root := verifyFixture(t, `[]`)
	corpusFixture(t, root)
	logf := filepath.Join(root, "work", "scratch", "corpus.log")
	if code, out, _ := call(t, root, "corpus", "--check"); code != exitOK || out != "OK corpus\n" {
		t.Fatalf("--check: %d %q", code, out)
	}
	if _, err := os.Stat(logf); err == nil {
		t.Errorf("--check wrote %s", logf)
	}
	if code, out, _ := call(t, root, "corpus"); code != exitOK || !strings.HasSuffix(out, " unchanged\n") {
		t.Errorf("no input change: %d %q", code, out)
	}
	if _, err := os.Stat(logf); err == nil {
		t.Errorf("an unchanged run wrote %s", logf)
	}
	write(t, filepath.Join(root, "docs/a.md"), corpusDoc("Changed."), 0o644)
	if code, out, _ := call(t, root, "corpus"); code != exitOK || strings.Contains(out, "unchanged") {
		t.Errorf("a change: %d %q", code, out)
	}
	if _, err := os.Stat(logf); err != nil {
		t.Errorf("a changed run logs: %v", err)
	}
}

// D1: the build order's citations resolve; a dangling one is a
// finding, and the file absent, or no build_order key, is none.
func TestCorpusBuildOrder(t *testing.T) {
	root := verifyFixture(t, `[]`)
	corpusFixture(t, root)
	bo := filepath.Join(root, "work/bo.md")
	write(t, bo, "# Build order\n\nCites `aa.one` and `aa.nope`.\n", 0o644)
	if code, out, _ := call(t, root, "corpus", "--check"); code != exitOK {
		t.Errorf("no key: %d %q", code, out)
	}
	setJSON(t, root, projectJSON, "build_order", `"work/bo.md"`)
	if code, out, _ := call(t, root, "corpus", "--check"); code == exitOK || !strings.Contains(out, "work/bo.md:3") || !strings.Contains(out, "aa.nope") || strings.Contains(out, "aa.one") {
		t.Errorf("dangling: %d %q", code, out)
	}
	if err := os.Remove(bo); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := call(t, root, "corpus", "--check"); code != exitOK {
		t.Errorf("file absent: %d %q", code, out)
	}
}
