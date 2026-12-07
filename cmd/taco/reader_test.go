package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The doc reader's tests: a fence hides a tick line but not a block's
// fields; a bulleted or backticked Session: reads; the Writes: list as
// paths; a merge unit's own files; the baseline as porcelain lines; a
// template is never recorded.

func TestReaderFencedFieldAndTick(t *testing.T) {
	p := filepath.Join(t.TempDir(), "t.md")
	write(t, p, "# T\nCommit prefix: T\n\n```\nSerial: P.1\n```\n\n#### P.1 First\nTier: common\n```\nWrites: a.md\nDone: y\n- [x] `evidence:` a pasted tick\n```\n- [ ] `evidence:`\n", 0o644)
	d, _ := readPlan(p)
	b := d.find("P.1")
	if b == nil || !b.writes || len(d.serial) != 1 {
		t.Fatalf("a fenced Writes: and Serial: are still read: %+v %v", b, d.serial)
	}
	if b.ticked {
		t.Errorf("a fenced tick line read as the block's tick")
	}
}

// A bullet whose inline code opens with a backtick run is no fence (its
// info string holds backticks), and a fence closes only on a bare run of
// its own character at least as long: a live doc's later blocks were lost
// to the first.
func TestReaderFenceRuns(t *testing.T) {
	p := filepath.Join(t.TempDir(), "t.md")
	write(t, p, "# T\nCommit prefix: T\n\n#### A.1 First\nTier: common\nDo:\n  ```` ```markdown ```` snippet.\n- [ ] `evidence:`\n\n"+
		"````\n#### Z.1 Pasted\n```go\n```\n- [ ] `evidence:`\n````\n\n~~~\n#### Z.2 Pasted\n```\n~~~\n\n#### B.1 Second\nTier: common\n- [ ] `evidence:`\n\n## Step log\n", 0o644)
	d, _ := readPlan(p)
	var ids []string
	for _, b := range d.blocks {
		ids = append(ids, b.id)
	}
	if strings.Join(ids, " ") != "A.1 B.1" || !d.steplog || !d.find("A.1").tick {
		t.Errorf("blocks %v steplog=%v: want A.1 B.1 and the step log", ids, d.steplog)
	}
}

func TestReaderSessionForms(t *testing.T) {
	for _, l := range []string{"- **Session:** `/settle`.", "Session: `/settle` in /r (main).", "**Session:** /settle"} {
		p := filepath.Join(t.TempDir(), "t.md")
		write(t, p, "# T\nCommit prefix: T\n\n#### S.1 Settle (review point)\nTier: common\n"+l+"\nWrites: a.md\nDone: y\n- [ ] `evidence:`\n", 0o644)
		if d, _ := readPlan(p); d.find("S.1").skill != "/settle" {
			t.Errorf("%q reads as %q, not /settle", l, d.find("S.1").skill)
		}
	}
}

func TestReaderWritesList(t *testing.T) {
	w := t.TempDir()
	root, kid := filepath.Join(w, "p"), filepath.Join(w, "kid")
	os.MkdirAll(root, 0o755)
	os.MkdirAll(kid, 0o755)
	if err := os.Symlink(kid, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, writes, r string
		files           []string
		want            string
	}{
		{"a parenthesised list names only what it lists", "cmd/taco/ (kickoff.go, tests)", root, []string{"cmd/taco/kickoff.go", "cmd/taco/other.go"}, "cmd/taco/other.go"},
		{"a brace list", "`src/{a,b}.ts`; docs/", root, []string{"src/b.ts", "src/c.ts"}, "src/c.ts"},
		{"a whole-clone token", "`../kid/`.", kid, []string{"x/y.go"}, ""},
		{"a symlinked path", "link/", kid, []string{"a.go"}, ""},
	} {
		if out := strings.Join(outside(root, c.r, "work/plans/t.md", c.writes, c.files), ","); out != c.want {
			t.Errorf("%s: Writes: %q, outside= %q, want %q", c.name, c.writes, out, c.want)
		}
	}
}

// `this doc` in Writes: is the doc's path, so a unit naming it keeps the
// doc's dirt, as one naming its path does.
func TestExitThisDocNamesTheDoc(t *testing.T) {
	d := coordFix(t, "")
	doc := filepath.Join(d, "work", "plans", "coord.md")
	write(t, doc, strings.Replace(coordDoc, "- **Writes:** src/; README", "- **Writes:** src/; README; this doc §8", 1)+"- 2026-11-26 · U.1's own line\n", 0o644)
	if _, out, _ := call(t, d, "exit", "T", "U.1", "work/plans/coord.md"); !strings.Contains(out, "FAIL porcelain: beyond baseline: work/plans/coord.md\n") {
		t.Errorf("a unit whose Writes: says this doc keeps its dirt: %q", out)
	}
}

// A merge unit's files are those its merge changed against both parents:
// what it merged in is not listed outside=.
func TestExitMergeUnitScope(t *testing.T) {
	d := exitFix(t)
	gitT(t, d, "checkout", "-q", "-b", "side")
	write(t, filepath.Join(d, "lib", "z.txt"), "z\n", 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "side")
	gitT(t, d, "checkout", "-q", "main")
	gitT(t, d, "merge", "-q", "--no-ff", "--no-commit", "side")
	write(t, filepath.Join(d, "src", "a.txt"), "resolved\n", 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "T U.2: merge side")
	gitT(t, d, "branch", "-q", "-D", "side")
	gitT(t, d, "push", "-q", "origin", "main")
	if _, out, _ := call(t, d, "exit", "T", "U.2", "work/plans/doc.md"); strings.Contains(out, "outside=") || !strings.Contains(out, "files=src/a.txt\n") {
		t.Errorf("a merge unit's scope: %q", out)
	}
}

// The baseline is read as a path or as a porcelain line.
func TestExitBaselinePorcelainLine(t *testing.T) {
	d := exitFix(t)
	write(t, filepath.Join(d, "notes.txt"), "n\n", 0o644)
	bl := filepath.Join(t.TempDir(), "baseline.txt")
	write(t, bl, "?? notes.txt\n", 0o644)
	if _, out, _ := call(t, d, "exit", "T", "U.1", "work/plans/doc.md", "--baseline", bl); strings.Contains(out, "porcelain") {
		t.Errorf("a baseline written as a porcelain line: %q", out)
	}
}

// taco record never ticks a template.
func TestRecordNoTemplate(t *testing.T) {
	d := coordFix(t, "")
	write(t, filepath.Join(d, "work", "scratch", "executive.md"), "# executive t-executive-r0 x doc=work/plans/coord.md base=-\n", 0o644)
	doc := filepath.Join(d, "work", "plans", "coord.md")
	tpl := "#### I.n Iteration pass\nTier: common · Entry: U.1 ticked.\nWrites: src/\nDone: y\n- [ ] `evidence:`\n\n"
	write(t, doc, strings.Replace(coordDoc, "## 8. Status", tpl+"## 8. Status", 1), 0o644)
	gitT(t, d, "commit", "-q", "-am", "T U.1: a template") // record reads HEAD's version
	code, _, errOut := call(t, d, "record", "I.n", "--evidence", gitT(t, d, "rev-parse", "--short", "HEAD"))
	if b, _ := os.ReadFile(doc); code != exitUsage || !strings.Contains(errOut, "template") || !strings.Contains(string(b), "Done: y\n- [ ] `evidence:`\n\n## 8. Status") {
		t.Errorf("record ticked a template: %d %q", code, errOut)
	}
}
