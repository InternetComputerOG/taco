package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// exitFix is the exit-check fixture: checkFixture's harness on main with a
// bare origin, a doc whose U.1 block writes src/, a stub project stage `fix`
// that records each board run in work/scratch/board-ran (red while
// work/scratch/board-red exists), and one pushed commit "T U.1: build" whose
// tree a green run in the board log boarded before the commit was made. The
// board itself is the real `taco verify`.
func exitFix(t *testing.T) string {
	t.Helper()
	isolate(t)
	d := checkFixture(t)
	gitT(t, d, "symbolic-ref", "HEAD", "refs/heads/main")
	setJSON(t, d, projectJSON, "stages", `[{"name": "fix", "run": "sh board.sh"}]`)
	write(t, filepath.Join(d, "work", "plans", "doc.md"), "# doc\n#### U.1 Probe\nWrites: src/; README `x`\n#### U.2 Next\nWrites: src/\n#### U.3 None\n- [ ] x\n", 0o644)
	write(t, filepath.Join(d, "board.sh"), "mkdir -p work/scratch\necho ran >> work/scratch/board-ran\n[ -f work/scratch/board-red ] && { echo ' - board.sh:1: the stub is red'; exit 1; }\necho 'OK fix'\n", 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "base")
	o := filepath.Join(t.TempDir(), "origin.git")
	gitT(t, d, "init", "-q", "--bare", o)
	gitT(t, d, "remote", "add", "origin", o)
	gitT(t, d, "push", "-q", "-u", "origin", "main")
	write(t, filepath.Join(d, "src", "a.txt"), "a\n", 0o644)
	gitT(t, d, "add", "src/a.txt")
	logRun(t, d, gitT(t, d, "write-tree"), "")
	gitT(t, d, "commit", "-q", "-m", "T U.1: build")
	gitT(t, d, "push", "-q", "origin", "main")
	return d
}

// logRun writes taco verify's log for one full run on tree: its opener and
// the harness and fix stage blocks (exit 0), or extra in place of them.
func logRun(t *testing.T, d, tree, extra string) {
	t.Helper()
	if extra == "" {
		extra = "=== stage harness (exit 0) ===\nOK check\n\n=== stage fix (exit 0) ===\nOK fix\n"
	}
	write(t, filepath.Join(d, "work", "scratch", "verify.log"), "=== taco verify run 20260101T000000Z-1-"+tree[:12]+" ===\n"+extra, 0o644)
}

// wipBranch makes branch name in d one commit past HEAD that adds wip.txt:
// a merge of it into main would change main, so it is stray work.
func wipBranch(t *testing.T, d, name string) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "wip")
	write(t, f, name+"\n", 0o644)
	blob := gitT(t, d, "hash-object", "-w", f)
	t.Setenv("GIT_INDEX_FILE", f+".index")
	gitT(t, d, "read-tree", "HEAD")
	gitT(t, d, "update-index", "--add", "--cacheinfo", "100644,"+blob+",wip.txt")
	tree := gitT(t, d, "write-tree")
	os.Unsetenv("GIT_INDEX_FILE")
	gitT(t, d, "branch", "-q", name, gitT(t, d, "commit-tree", "-p", "HEAD", "-m", "wip", tree))
}

func boardRan(d string) bool {
	_, err := os.Stat(filepath.Join(d, "work", "scratch", "board-ran"))
	os.Remove(filepath.Join(d, "work", "scratch", "board-ran"))
	return err == nil
}

func exitOut(t *testing.T, what string, code int, out, want string) {
	t.Helper()
	if code != exitFail || !strings.Contains(out, want) {
		t.Errorf("%s: code %d, out %q, want %q", what, code, out, want)
	}
}

// E95: exit-check.sh's cases, each check broken once (l.1412–1475).
func TestExitChecks(t *testing.T) {
	d := exitFix(t)
	ex := func(args ...string) (int, string) {
		code, out, _ := call(t, d, append([]string{"exit"}, args...)...)
		return code, out
	}
	if code, out := ex("--help"); code != exitOK || !strings.HasPrefix(out, "usage: taco exit ") {
		t.Fatalf("--help: %d %q", code, out)
	}
	for _, args := range [][]string{{"pIpeline", "U.1", "work/plans/doc.md"}, {"abcdefghijklm", "U.1", "work/plans/doc.md"}, {"T", "U.1"}, {"T", "U.1", "work/plans/doc.md", "--end", "t-u-1"}, {"T", "U.1", "work/plans/doc.md", "--run", "x"}, {"T", "U.1", "work/plans/doc.md", "--allow", "src/"}} {
		if code, out, _ := call(t, d, append([]string{"exit"}, args...)...); code != exitUsage || out != "" {
			t.Errorf("%v: code %d, out %q", args, code, out)
		}
	}
	// A mixed-case prefix, and a child's lower-case one, pass the prefix
	// check: no usage error (no commit of theirs, so nothing to FAIL).
	for _, p := range []string{"P155r3", "pipeline"} {
		if code, out := ex(p, "U.1", "work/plans/doc.md"); code == exitUsage {
			t.Errorf("%s: %d %q", p, code, out)
		}
	}
	var code int
	var out string

	// The audit's 13 "board predates the commit" cases: the run was made before
	// the commit, on the tree the commit recorded. It passes, running nothing.
	code, out = ex("T", "U.1", "work/plans/doc.md")
	if code != exitOK || out != "files=src/a.txt\nOK exit U.1\n" || boardRan(d) {
		t.Fatalf("clean exit: code %d, out %q", code, out)
	}

	o := gitT(t, d, "remote", "get-url", "origin")
	gitT(t, d, "remote", "set-url", "origin", o+"-gone")
	code, out = ex("T", "U.1", "work/plans/doc.md")
	exitOut(t, "fetch", code, out, "FAIL fetch:")
	os.Remove(filepath.Join(d, "work", "scratch", "verify.log"))
	code, out = ex("T", "U.1", "work/plans/doc.md")
	if !strings.Contains(out, "SKIP board:") || boardRan(d) {
		t.Errorf("a failed check runs no board: %q", out)
	}
	gitT(t, d, "remote", "set-url", "origin", o)

	write(t, filepath.Join(d, "src", "stray.txt"), "", 0o644)
	code, out = ex("T", "U.1", "work/plans/doc.md")
	exitOut(t, "porcelain", code, out, "FAIL porcelain: beyond baseline: src/stray.txt\n")
	base := filepath.Join(t.TempDir(), "base")
	write(t, base, "src/stray\n", 0o644)
	if code, out = ex("T", "U.1", "work/plans/doc.md", "--baseline", base); code != exitOK {
		t.Errorf("a baseline that holds it: %d %q", code, out)
	}
	os.Remove(filepath.Join(d, "src", "stray.txt"))
	// F70: a path outside Writes: the unit did not commit is not its own.
	write(t, filepath.Join(d, "stray.txt"), "", 0o644)
	code, out = ex("T", "U.1", "work/plans/doc.md")
	exitOut(t, "a foreign path", code, out, "FAIL porcelain: not yours: end with the YAML and blocked_on: naming it: stray.txt\n")
	if strings.Contains(out, "beyond baseline") {
		t.Errorf("a foreign path is not the unit's to clean: %q", out)
	}
	os.Remove(filepath.Join(d, "stray.txt"))

	code, out = ex("T", "U.1", "work/plans/doc.md", "--expect", "run/x")
	exitOut(t, "branch", code, out, "FAIL branch: HEAD is main, not run/x")

	gitT(t, d, "commit", "-q", "--allow-empty", "-m", "T U.1: unpushed")
	code, out = ex("T", "U.1", "work/plans/doc.md")
	exitOut(t, "level", code, out, "FAIL level: main...origin/main is 1 0")
	gitT(t, d, "reset", "-q", "--hard", "origin/main")

	wipBranch(t, d, "feature")
	code, out = ex("T", "U.1", "work/plans/doc.md")
	exitOut(t, "branches", code, out, "FAIL branches: stray: feature (merge it into main, or drop it: git -C "+d+" branch -D feature)")
	gitT(t, d, "branch", "-q", "-D", "feature")

	loop := filepath.Join(t.TempDir(), "loop")
	gitT(t, d, "worktree", "add", "-q", "-b", "run/x", loop)
	write(t, filepath.Join(loop, "x.txt"), "x\n", 0o644)
	gitT(t, loop, "add", "x.txt")
	gitT(t, loop, "commit", "-q", "-m", "x")
	gitT(t, d, "push", "-q", "origin", "run/x")
	if code, out = ex("T", "U.1", "work/plans/doc.md"); code != exitOK {
		t.Errorf("beside a live loop's run/x worktree: %d %q", code, out)
	}
	wipBranch(t, d, "run/y")
	code, out = ex("T", "U.1", "work/plans/doc.md")
	exitOut(t, "a run/ branch no worktree holds", code, out, "stray: run/y")
	gitT(t, d, "branch", "-q", "-D", "run/y")
	gitT(t, d, "worktree", "remove", loop)
	code, out = ex("T", "U.1", "work/plans/doc.md")
	exitOut(t, "a remote run/x whose worktree is gone", code, out, "FAIL remotes: stray: origin/run/x")
	gitT(t, d, "branch", "-q", "-D", "run/x")
	gitT(t, d, "push", "-q", "origin", "--delete", "run/x")

	// A branch the run never made (a cloud task's, pushed to origin) holds
	// no exit: remotes reads origin/run/ and origin/unit/ alone (H.2).
	wipBranch(t, d, "claude/cloud")
	gitT(t, d, "push", "-q", "origin", "claude/cloud")
	gitT(t, d, "branch", "-q", "-D", "claude/cloud")
	if code, out = ex("T", "U.1", "work/plans/doc.md"); code != exitOK {
		t.Errorf("beside a foreign origin/claude/cloud: %d %q", code, out)
	}
	gitT(t, d, "push", "-q", "origin", "--delete", "claude/cloud")

	// A unit with no commit and clean Writes: paths passes (V137).
	if code, out = ex("T", "U.2", "work/plans/doc.md"); code != exitOK {
		t.Errorf("no commit, clean Writes:: %d %q", code, out)
	}

	// scope (D7): the files beyond Writes: are listed, never counted; README
	// names README.md; the doc is the record.
	write(t, filepath.Join(d, "README.md"), "r\n", 0o644)
	write(t, filepath.Join(d, "other.txt"), "o\n", 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "T U.1: more")
	gitT(t, d, "push", "-q", "origin", "main")
	code, out = ex("T", "U.1", "work/plans/doc.md")
	if code != exitOK || !strings.Contains(out, "outside=other.txt\nfiles=README.md,other.txt,src/a.txt\n") || !boardRan(d) {
		t.Errorf("scope lists, never fails: code %d, out %q", code, out)
	}
	code, out = ex("T", "U.1", "work/plans/missing.md")
	exitOut(t, "no Writes: line", code, out, "FAIL scope: no Writes: line")
}

// E95: the board (D5, C25): a green run on the tree as it stands in the log, else the
// board run now. The log keeps one run: verify.sh empties it at each start.
func TestExitBoard(t *testing.T) {
	d := exitFix(t)
	tree := gitT(t, d, "rev-parse", "HEAD^{tree}")
	ex := func() (int, string) {
		code, out, _ := call(t, d, "exit", "T", "U.1", "work/plans/doc.md")
		return code, out
	}
	for what, log := range map[string]string{
		"a red stage":        "=== stage harness (exit 1) ===\n",
		"a SKIP stage":       "=== stage harness (exit 0) ===\nharness SKIP no input\n",
		"no stage (cut off)": "",
	} {
		if log == "" {
			write(t, filepath.Join(d, "work", "scratch", "verify.log"), "=== taco verify run 20260101T000000Z-1-"+tree[:12]+" ===\n", 0o644)
		} else {
			logRun(t, d, tree, log)
		}
		if code, out := ex(); code != exitOK || !boardRan(d) {
			t.Errorf("%s in the log runs the board: %d %q", what, code, out)
		}
	}
	write(t, filepath.Join(d, "work", "scratch", "verify.log"), "=== taco verify run 20260101T000000Z-1-"+tree[:12]+" --fast ===\n=== stage harness (exit 0) ===\n", 0o644)
	if code, out := ex(); code != exitOK || !boardRan(d) {
		t.Errorf("a --fast run runs the board: %d %q", code, out)
	}
	logRun(t, d, "0123456789abcdef", "")
	if code, out := ex(); code != exitOK || !boardRan(d) {
		t.Errorf("a run on another tree runs the board: %d %q", code, out)
	}
	os.Remove(filepath.Join(d, "work", "scratch", "verify.log"))
	write(t, filepath.Join(d, "work", "scratch", "board-red"), "", 0o644)
	code, out := ex()
	exitOut(t, "no matching run, the board red", code, out, "FAIL board: no green run on the tree as it stands in the board log, and the board run now is red: FAIL verify fix log=work/scratch/verify-")
	os.Remove(filepath.Join(d, "work", "scratch", "board-red"))
	// A second project stage declared: a run that logged only harness and fix is short.
	setJSON(t, d, projectJSON, "stages", `[{"name": "fix", "run": "sh board.sh"}, {"name": "go", "run": "true"}]`)
	gitT(t, d, "commit", "-q", "-am", "T U.1: a stage")
	gitT(t, d, "push", "-q", "origin", "main")
	tree = gitT(t, d, "rev-parse", "HEAD^{tree}")
	logRun(t, d, tree, "")
	if code, out := ex(); code != exitOK || !boardRan(d) {
		t.Errorf("a run missing a declared stage runs the board: %d %q", code, out)
	}
	logRun(t, d, tree, "=== stage harness (exit 0) ===\n\n=== stage fix (exit 0) ===\n\n=== stage go (exit 0) ===\nok\n")
	if code, out := ex(); code != exitOK || boardRan(d) {
		t.Errorf("a run with every stage green is reused: %d %q", code, out)
	}
	// A later --fast run keeps its own log; exit still reads the full one.
	write(t, filepath.Join(d, "work", "scratch", "verify-fast.log"), "=== taco verify run 20260102T000000Z-1-"+tree[:12]+" --fast ===\n=== stage harness (exit 1) ===\n", 0o644)
	if code, out := ex(); code != exitOK || boardRan(d) {
		t.Errorf("a fast run beside the full one leaves the full run reused: %d %q", code, out)
	}
}

// E95: the walk (F1, F7) and a merge's files (l.1500–1534).
func TestExitWalk(t *testing.T) {
	d := exitFix(t)
	write(t, filepath.Join(d, "src", "b.txt"), "b\n", 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "Other: code", "-m", "T U.1: named in a body line only")
	gitT(t, d, "checkout", "-q", "-b", "side")
	write(t, filepath.Join(d, "src", "s.txt"), "s\n", 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "side")
	gitT(t, d, "checkout", "-q", "main")
	gitT(t, d, "merge", "-q", "--no-ff", "side", "-m", "T U.2: merge side")
	gitT(t, d, "branch", "-q", "-D", "side")
	gitT(t, d, "push", "-q", "origin", "main")
	code, out, _ := call(t, d, "exit", "T", "U.2", "work/plans/doc.md")
	if code != exitOK || !strings.Contains(out, "files=\n") {
		t.Errorf("a clean merge brings files but changes none against both parents: %d %q", code, out)
	}
	if _, out, _ = call(t, d, "exit", "T", "U.1", "work/plans/doc.md"); !strings.Contains(out, "files=src/a.txt\n") {
		t.Errorf("a body line names no commit: %q", out)
	}
	// Off main the walk is origin/main..HEAD: an earlier run's U.1 is not this one's.
	gitT(t, d, "checkout", "-q", "-b", "run/x")
	write(t, filepath.Join(d, "src", "n.txt"), "n\n", 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "T U.1: this run")
	gitT(t, d, "push", "-q", "-u", "origin", "run/x")
	code, out, _ = call(t, d, "exit", "T", "U.1", "work/plans/doc.md", "--expect", "run/x")
	if code != exitOK || !strings.Contains(out, "files=src/n.txt\n") {
		t.Errorf("F7: %d %q", code, out)
	}
}

// E95: --end (l.1535–1555), on the stub herdr.
func TestExitEnd(t *testing.T) {
	d := exitFix(t)
	s := stubHerdr(t)
	for _, k := range []string{"kickoff-U.1.md", "kickoff-U.1-fix.md", "kickoff-U.10.md"} {
		write(t, filepath.Join(d, "work", "scratch", k), "k\n", 0o644)
	}
	live(t, s, "t-u-1", "w1 w1:p3")
	code, out, _ := call(t, d, "exit", "T", "U.1", "work/plans/doc.md", "--expect", "x", "--end", "t-u-1", "w1:p3")
	exitOut(t, "a failed check", code, out, "FAIL exit U.1: 1 failed")
	if _, err := os.Stat(filepath.Join(s, "live", "t-u-1")); err != nil {
		t.Fatal("a failed check ended the session")
	}
	write(t, filepath.Join(s, "close-fail"), "", 0o644)
	code, out, _ = call(t, d, "exit", "T", "U.1", "work/plans/doc.md", "--end", "t-u-1", "w1:p3")
	exitOut(t, "a failed end", code, out, "FAIL pane-close")
	if !strings.Contains(out, "end failed; nothing deleted") {
		t.Errorf("a failed end: %q", out)
	}
	if _, err := os.Stat(filepath.Join(d, "work", "scratch", "kickoff-U.1.md")); err != nil {
		t.Fatal("deleted the kickoff after a failed end")
	}
	os.Remove(filepath.Join(s, "close-fail"))
	code, out, _ = call(t, d, "exit", "T", "U.1", "work/plans/doc.md", "--end", "t-u-1", "w1:p3")
	closed, _ := os.ReadFile(filepath.Join(s, "closed"))
	if code != exitOK || !strings.HasSuffix(out, "OK exit U.1 ended=t-u-1\n") || string(closed) != "w1:p3\n" {
		t.Fatalf("--end: %d %q closed %q", code, out, closed)
	}
	for k, want := range map[string]bool{"kickoff-U.1.md": false, "kickoff-U.1-fix.md": false, "kickoff-U.10.md": true} {
		if _, err := os.Stat(filepath.Join(d, "work", "scratch", k)); (err == nil) != want {
			t.Errorf("%s present: %v, want %v", k, err == nil, want)
		}
	}
	// A child on its own harness: the kickoffs go from its declared dir.
	p := t.TempDir()
	write(t, filepath.Join(p, projectJSON), `{"prefix": "t", "children": {"ec": "`+d+`"}, "child_harness": {"ec": {"entry": "/ready", "kickoff_dir": ".cursor/plans", "board": "true"}}}`, 0o644)
	gitT(t, p, "init", "-q", "-b", "main")
	gitT(t, p, "add", "-A")
	gitT(t, p, "commit", "-q", "-m", "base")
	write(t, filepath.Join(d, ".cursor", "plans", "kickoff-U.1.md"), "k\n", 0o644)
	write(t, filepath.Join(d, "work", "scratch", "kickoff-U.1.md"), "k\n", 0o644)
	write(t, filepath.Join(p, "work", "plans", "doc.md"), "#### U.1 x\nWrites: src/\n", 0o644)
	base := filepath.Join(t.TempDir(), "base")
	write(t, base, ".cursor/\n", 0o644)
	write(t, filepath.Join(p, "work", "scratch", "verify.log"), "=== taco verify run 29991231T000000Z-1-0123456789ab ===\n=== stage harness (exit 0) ===\n", 0o644)
	live(t, s, "t-u-1", "w1 w1:p3")
	code, out, _ = call(t, p, "exit", "T", "U.1", "work/plans/doc.md", "--root", d, "--baseline", base, "--end", "t-u-1", "w1:p3")
	if _, err := os.Stat(filepath.Join(d, ".cursor", "plans", "kickoff-U.1.md")); code != exitOK || err == nil {
		t.Errorf("child kickoff dir: %d %q", code, out)
	}
	if _, err := os.Stat(filepath.Join(d, "work", "scratch", "kickoff-U.1.md")); err != nil {
		t.Error("deleted the child's work/scratch kickoff")
	}
}

// A child on its own harness, with no project.json, is boarded by the
// child_harness.<n>.board its coordinating root names, run at its root and
// logged under its tree key in its own board log; the coordinating root's
// runs say nothing of it. A TACO child still boards itself.
func TestExitChildHarness(t *testing.T) {
	d := exitFix(t)
	gitT(t, d, "rm", "-q", filepath.FromSlash(projectJSON))
	gitT(t, d, "commit", "-q", "-m", "T U.1: no project.json")
	gitT(t, d, "push", "-q", "origin", "main")
	p := t.TempDir()
	pj := filepath.Join(p, projectJSON)
	write(t, pj, `{"prefix": "t", "children": {"ec": "`+d+`"}, "child_harness": {"ec": {"entry": "/ready", "kickoff_dir": ".cursor/plans", "board": "sh board.sh"}}}`, 0o644)
	write(t, filepath.Join(p, "work", "plans", "doc.md"), "#### U.1 x\nWrites: src/ .claude/\n", 0o644)
	// The coordinating root's last run is green and older than the commit.
	write(t, filepath.Join(p, "work", "scratch", "verify.log"), "=== taco verify run 20000101T000000Z-1-0123456789ab ===\n=== stage harness (exit 0) ===\n", 0o644)
	ex := func() (int, string) {
		code, out, _ := call(t, p, "exit", "T", "U.1", "work/plans/doc.md", "--root", d)
		return code, out
	}
	if code, out := ex(); code != exitOK || !boardRan(d) {
		t.Errorf("the child's own board, run at its root: %d %q", code, out)
	}
	if loggedRun(d, treeKey(d)[:12]) == "" {
		t.Error("the child's run is not logged under its tree key in its own work/scratch/verify.log")
	}
	if code, out := ex(); code != exitOK || boardRan(d) {
		t.Errorf("a second exit reads the logged run: %d %q", code, out)
	}
	write(t, filepath.Join(d, "src", "b.txt"), "b\n", 0o644)
	gitT(t, d, "add", "src/b.txt")
	gitT(t, d, "commit", "-q", "-m", "T U.1: more")
	gitT(t, d, "push", "-q", "origin", "main")
	write(t, filepath.Join(d, "work", "scratch", "board-red"), "", 0o644)
	code, out := ex()
	exitOut(t, "the child's board red", code, out, "FAIL board: no green run on the tree as it stands in the board log, and the board run now is red")
	os.Remove(filepath.Join(d, "work", "scratch", "board-red"))
	// A TACO child (no child_harness) boards itself: its own run, here run now.
	gitT(t, d, "revert", "--no-commit", "HEAD~1")
	gitT(t, d, "commit", "-q", "-m", "T U.1: project.json back")
	gitT(t, d, "push", "-q", "origin", "main")
	write(t, pj, `{"prefix": "t", "children": {"ec": "`+d+`"}}`, 0o644)
	os.Remove(filepath.Join(d, "work", "scratch", "verify.log"))
	if code, out := ex(); code != exitOK || !boardRan(d) {
		t.Errorf("a TACO child boards itself: %d %q", code, out)
	}
}

// E96: PU1, a parallel unit's exit and landing (l.1556–1612).
func TestExitWorktree(t *testing.T) {
	d := exitFix(t)
	s := stubHerdr(t)
	w := d + "--u-2"
	gitT(t, d, "worktree", "add", "-q", "-b", "unit/main/u-2", w, "HEAD")
	ex := func(unit string, args ...string) (int, string) {
		code, out, _ := call(t, d, append([]string{"exit", "T", unit, "work/plans/doc.md", "--worktree"}, args...)...)
		return code, out
	}
	if code, _ := ex("U.8"); code != exitUsage {
		t.Fatalf("no worktree: code %d", code)
	}
	write(t, filepath.Join(w, "src", "a.txt"), "unit\n", 0o644)
	write(t, filepath.Join(w, "src", "u2.txt"), "u\n", 0o644)
	gitT(t, w, "add", "src")
	gitT(t, w, "commit", "-q", "-m", "T U.2: build")
	if code, out := ex("U.2"); code != exitOK || !strings.Contains(out, "files=src/a.txt,src/u2.txt\n") || !boardRan(w) {
		t.Errorf("a unit level with its checkout's branch: %d %q", code, out)
	}
	if _, out, _ := call(t, d, "exit", "T", "U.1", "work/plans/doc.md"); strings.Contains(out, "branches") {
		t.Errorf("a live unit's branch is stray in its checkout's exit: %q", out)
	}
	gitT(t, w, "push", "-q", "origin", "unit/main/u-2")
	code, out := ex("U.2")
	exitOut(t, "a pushed unit branch", code, out, "FAIL remotes: stray: origin/unit/main/u-2")
	gitT(t, d, "push", "-q", "origin", "--delete", "unit/main/u-2")
	// Another unit lands first.
	write(t, filepath.Join(d, "src", "a.txt"), "landed\n", 0o644)
	gitT(t, d, "commit", "-q", "-am", "T U.3: landed")
	gitT(t, d, "push", "-q", "origin", "main")
	m0 := gitT(t, d, "rev-parse", "main")
	live(t, s, "t-u-2", "w1 w1:p3")
	write(t, filepath.Join(d, "work", "scratch", "kickoff-U.2.md"), "k\n", 0o644)
	code, out = ex("U.2", "--end", "t-u-2", "w1:p3")
	exitOut(t, "behind its checkout's branch", code, out, "FAIL level: main holds 1 commits unit/main/u-2 lacks")
	git(w, "merge", "-q", "--no-ff", "--no-commit", "main") // leaves the conflict
	write(t, filepath.Join(w, "src", "a.txt"), "unit and landed\n", 0o644)
	code, out = ex("U.2", "--end", "t-u-2", "w1:p3")
	exitOut(t, "a merge left uncommitted", code, out, "FAIL porcelain: beyond baseline: src/a.txt")
	if gitT(t, d, "rev-parse", "main") != m0 {
		t.Fatal("landed after a failed check")
	}
	gitT(t, w, "add", "src/a.txt")
	gitT(t, w, "commit", "-q", "-m", "T U.2: merge main")
	write(t, filepath.Join(d, "work", "scratch", "executive.md"), "# executive x\n"+invLine("U.9", "t-u-9", filepath.Base(d)), 0o644)
	live(t, s, "t-u-9", "w1 w1:p9")
	code, out = ex("U.2", "--end", "t-u-2", "w1:p3")
	exitOut(t, "a unit live in the checkout's cwd", code, out, "is live in "+filepath.Base(d)+"'s own cwd")
	os.Remove(filepath.Join(d, "work", "scratch", "executive.md"))
	uh := gitT(t, w, "rev-parse", "HEAD")
	code, out = ex("U.2", "--end", "t-u-2", "w1:p3")
	if code != exitOK || !strings.Contains(out, "OK exit U.2 landed=") || !strings.Contains(out, "files=src/a.txt,src/u2.txt\n") {
		t.Fatalf("the landing: %d %q", code, out)
	}
	if gitT(t, d, "rev-parse", "main") != uh || gitT(t, d, "rev-parse", "origin/main") != uh {
		t.Error("the landing is not a pushed fast-forward to the unit's head")
	}
	if _, err := os.Stat(w); err == nil || gitT(t, d, "branch", "--list", "unit/*") != "" {
		t.Error("the worktree or its branch stayed")
	}
	if _, err := os.Stat(filepath.Join(d, "work", "scratch", "kickoff-U.2.md")); err == nil {
		t.Error("the kickoff stayed")
	}
	// A unit that committed only in a child: nothing to land or board.
	gitT(t, d, "worktree", "add", "-q", "-b", "unit/main/u-5", d+"--u-5", "HEAD")
	live(t, s, "t-u-5", "w1 w1:p3")
	gitT(t, d, "commit", "-q", "--allow-empty", "-m", "Ledger: U.2 done")
	gitT(t, d, "push", "-q", "origin", "main")
	code, out = ex("U.5", "--end", "t-u-5", "w1:p3")
	if _, err := os.Stat(d + "--u-5"); code != exitOK || err == nil || boardRan(d+"--u-5") {
		t.Errorf("a unit with no commit in its worktree: %d %q", code, out)
	}
}

const coordDoc = "# coord\nCommit prefix: `T <unit>: …`\n\n### Phase 1 — build\nRefresh: at the phase end\n\n" +
	"#### U.1 Probe\nTier: common · Entry: signed off.\n- **Writes:** src/; README\n- **Done:** y\n- [ ] `evidence:`\n\n" +
	"#### U.2 Review (review point)\nTier: common · Entry: U.1 ticked.\nWrites: src/\nDone: y\n- [ ] `evidence:`\n\n" +
	"## 8. Status and step log\n\n- 2026-01-01 · architect · drafted\n\nTrailing prose.\n"

const coordSID = "11111111-2222-4333-8444-555555555555"

// coordFix is exitFix under coord (B.2): a committed doc with a bulleted
// Writes: and a review point, a ledger, a header naming the doc, U.1's line
// with its baseline, and U.1's session transcript ending in yaml. The last
// commit, "T U.1: doc", is pushed and boarded in the log.
func coordFix(t *testing.T, yaml string) string {
	t.Helper()
	d := exitFix(t)
	home := os.Getenv("HOME")
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	write(t, filepath.Join(d, "work", "ledger.md"), "# ledger\n", 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "ledger")
	write(t, filepath.Join(d, "work", "plans", "coord.md"), coordDoc, 0o644)
	gitT(t, d, "add", "-A")
	logRun(t, d, gitT(t, d, "write-tree"), "")
	gitT(t, d, "commit", "-q", "-m", "T U.1: doc")
	gitT(t, d, "push", "-q", "origin", "main")
	write(t, filepath.Join(d, "work", "scratch", "baseline-U.1.txt"), "", 0o644)
	write(t, filepath.Join(d, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/coord.md base=abc1234\n"+
		"U.1 t-u-1 w1:p3 "+coordSID+" "+filepath.Base(d)+" 2026-11-24T00:00:00Z work 0 work/scratch/baseline-U.1.txt 0\n", 0o644)
	if yaml != "" {
		saveYAML(t, d, "U.1", yaml)
	}
	return d
}

// F71: the YAML is found wherever it starts: after a sentence, in a tilde
// fence, its verdict quoted or followed by words; the last verdict: line wins
// and a fence or the end closes it. F79: an empty value is no key.
func TestReadinessYAML(t *testing.T) {
	ids := "checks: OK verify run=20261124T172110Z-1-146f4d484289"
	for _, c := range []struct{ name, msg, y, v string }{
		{"bare", "verdict: GREEN\n" + ids, "verdict: GREEN\n" + ids + "\n", "GREEN"},
		{"after a sentence", "C.1 is committed and pushed; the readiness block follows.\n\n```yaml\nverdict: GREEN\n" + ids + "\n```\nThanks.", "verdict: GREEN\n" + ids + "\n", "GREEN"},
		{"tilde fence", "Done.\n~~~yaml\nverdict: LOCAL FIX\nnext: y\n~~~", "verdict: LOCAL FIX\nnext: y\n", "LOCAL FIX"},
		{"quoted, trailing words", "verdict: \"Green\" (all checks)\n" + ids, "verdict: GREEN\n" + ids + "\n", "GREEN"},
		{"the last one", "verdict: GREEN was my plan, but\nverdict: PARENT REQUIRED\nblocked_on: x", "verdict: PARENT REQUIRED\nblocked_on: x\n", "PARENT REQUIRED"},
		{"none", "verdict: pending\nno YAML here", "", ""},
	} {
		if y, v := readinessYAML(c.msg); y != c.y || v != c.v {
			t.Errorf("%s: %q %q, want %q %q", c.name, y, v, c.y, c.v)
		}
	}
	for _, v := range []string{"none", "n/a", "-", "[]", "None.", ""} {
		if yamlHas("verdict: GREEN\ndeferred: "+v+"\n", "deferred") {
			t.Errorf("deferred: %q reads as present", v)
		}
	}
	if !yamlHas("verdict: GREEN\ndeferred:\n  - the ledger line, executive\n", "deferred") {
		t.Error("a listed deferred: reads as absent")
	}
}

// saveYAML saves unit's readiness YAML from msg as the stop gate does.
func saveYAML(t *testing.T, d, unit, msg string) {
	t.Helper()
	y, _ := readinessYAML(msg)
	write(t, filepath.Join(d, "work", "scratch", "yaml-"+unit+".md"), y, 0o644)
}

// transcript writes session sid's transcript, its last assistant text msg.
func transcript(t *testing.T, sid, msg string) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"content": []map[string]string{{"type": "text", "text": msg}}}})
	write(t, filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "p", sid+".jsonl"), `{"type":"user"}`+"\n"+string(b)+"\n", 0o644)
}

const greenYAML = "```yaml\nverdict: GREEN\nchecks: OK verify stages=3 run=20261124T172110Z-1-146f4d484289 · commit abc1234d\nresolved: a widening\n```"

// coord B.2: exit <unit> from the line and the header's doc=, a bulleted
// Writes: (F6), the YAML saved, FAIL review at a review point without the
// verifier's SubagentStop.
func TestExitCoord(t *testing.T) {
	d := coordFix(t, "")
	code, out, _ := call(t, d, "exit", "U.1")
	exitOut(t, "no YAML", code, out, "FAIL yaml: session "+coordSID+"'s last message holds no readiness YAML")
	transcript(t, coordSID, greenYAML)
	if code, out, _ = call(t, d, "exit", "U.1"); !strings.Contains(out, "FAIL yaml:") {
		t.Errorf("F71: exit reads the gate's saved YAML, never the transcript: %d %q", code, out)
	}
	saveYAML(t, d, "U.1", greenYAML)
	code, out, _ = call(t, d, "exit", "U.1")
	if code != exitOK || strings.Contains(out, "scope") || strings.Contains(out, "outside=") || !strings.Contains(out, "yaml=work/scratch/yaml-U.1.md\n") || !strings.HasSuffix(out, "OK exit U.1\n") {
		t.Fatalf("exit U.1 with a bulleted Writes: %d %q", code, out)
	}
	if y, _ := os.ReadFile(filepath.Join(d, "work", "scratch", "yaml-U.1.md")); !strings.HasPrefix(string(y), "verdict: GREEN\nchecks: ") || strings.Contains(string(y), "```") {
		t.Errorf("saved YAML %q", y)
	}
	// U.2 is a review point.
	write(t, filepath.Join(d, "src", "u2.txt"), "u\n", 0o644)
	gitT(t, d, "add", "-A")
	logRun(t, d, gitT(t, d, "write-tree"), "")
	gitT(t, d, "commit", "-q", "-m", "T U.2: review")
	gitT(t, d, "push", "-q", "origin", "main")
	sid2 := "21111111-2222-4333-8444-555555555555"
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	b, _ := os.ReadFile(inv)
	write(t, inv, string(b)+"U.2 t-u-2 w1:p4 "+sid2+" "+filepath.Base(d)+" 2026-11-24T00:00:00Z work 0 - 0\n", 0o644)
	saveYAML(t, d, "U.2", "verdict: GREEN\nchecks: x")
	code, out, _ = call(t, d, "exit", "U.2")
	exitOut(t, "review point, no reviewer", code, out, "FAIL review: U.2 is a review point and its log holds no verifier SubagentStop")
	lp := logPath(&env{getenv: os.Getenv}, filepath.Base(d), sid2)
	write(t, lp, `{"kind":"event","event":"SubagentStop","atype":"general-purpose"}`+"\n", 0o644)
	code, out, _ = call(t, d, "exit", "U.2")
	exitOut(t, "another subagent is not the reviewer", code, out, "FAIL review:")
	write(t, lp, `{"kind":"event","event":"SubagentStop","atype":"verifier"}`+"\n", 0o644)
	if code, out, _ = call(t, d, "exit", "U.2"); code != exitOK {
		t.Errorf("the verifier's SubagentStop: %d %q", code, out)
	}
	// The usage edges.
	for _, args := range [][]string{{"U.9"}, {"U.1", "--root", d}, {"U.1", "--record"}, {"T", "U.1"}} {
		if code, _, _ := call(t, d, append([]string{"exit"}, args...)...); code != exitUsage {
			t.Errorf("%v: code %d", args, code)
		}
	}
}

// F103 (r4s5 coord's M-svcfeat): a loop's merge unit names the doc and the
// ledger in Writes: (loops.md §6: "your record"), yet the coordinator's
// uncommitted lines there are not its porcelain; another unit's still are.
func TestExitMergeUnitPorcelain(t *testing.T) {
	d := coordFix(t, "")
	doc := filepath.Join(d, "work", "plans", "coord.md")
	m := "#### M-r1 merge the r1 loop's pull requests (review point)\n\nWrites: the files of PR #1 (`src/m.txt`), `work/build-order.md`, `work/plans/coord.md`, `work/ledger.md`\nDone: y\nTier: common\n\n- [ ] `evidence:`\n\n"
	write(t, doc, strings.Replace(coordDoc, "## 8. Status", m+"## 8. Status", 1), 0o644)
	write(t, filepath.Join(d, "src", "m.txt"), "m\n", 0o644)
	gitT(t, d, "add", "-A")
	logRun(t, d, gitT(t, d, "write-tree"), "")
	gitT(t, d, "commit", "-q", "-m", "T M-r1: merge r1")
	gitT(t, d, "push", "-q", "origin", "main")
	b, _ := os.ReadFile(doc)
	write(t, doc, string(b)+"- 2026-11-26 · MERGED r1 · the conductor's step-log line\n", 0o644)
	write(t, filepath.Join(d, "work", "ledger.md"), "# ledger\nr1 merged\n", 0o644)
	if code, out, _ := call(t, d, "exit", "T", "M-r1", "work/plans/coord.md"); code != exitOK || strings.Contains(out, "porcelain") {
		t.Errorf("the conductor's doc and ledger beside a merge unit: %d %q", code, out)
	}
	write(t, doc, strings.Replace(string(b), "- **Writes:** src/; README", "- **Writes:** src/; README; work/plans/coord.md", 1)+"- 2026-11-26 · U.1's own line\n", 0o644)
	if _, out, _ := call(t, d, "exit", "T", "U.1", "work/plans/coord.md"); !strings.Contains(out, "FAIL porcelain: beyond baseline: work/plans/coord.md\n") {
		t.Errorf("a unit whose Writes: names the doc keeps its dirt: %q", out)
	}
}

// coord H.1: a line-derived exit (and so wait's clear and the end check) in a
// loop's checkout expects its run/<run> branch, not main.
func TestExitLoopBranch(t *testing.T) {
	d := coordFix(t, greenYAML)
	if b := homeBranch(d); b != "main" {
		t.Fatalf("on main: %q", b)
	}
	gitT(t, d, "checkout", "-q", "-b", "run/r1")
	gitT(t, d, "push", "-q", "-u", "origin", "run/r1")
	if b := homeBranch(d); b != "run/r1" {
		t.Fatalf("on run/r1: %q", b)
	}
	if _, out, _ := call(t, d, "exit", "U.1"); strings.Contains(out, "FAIL branch") {
		t.Errorf("exit U.1 on run/r1: %q", out)
	}
	if _, out, _ := call(t, d, "exit", "U.1", "--expect", "main"); !strings.Contains(out, "FAIL branch") {
		t.Errorf("an explicit --expect main still holds: %q", out)
	}
}

// coord B.2: --end deletes the line, kickoff, baseline and runtime settings
// file and sets progress=; --record then ticks, logs, commits and pushes.
func TestExitEndRecord(t *testing.T) {
	d := coordFix(t, greenYAML)
	s := stubHerdr(t)
	live(t, s, "t-u-1", "w1 w1:p3")
	write(t, filepath.Join(d, "work", "scratch", "kickoff-U.1.md"), "k\n", 0o644)
	sf := runtimeSettings(&env{getenv: os.Getenv}, coordSID)
	write(t, sf, "{}", 0o600)
	code, out, _ := call(t, d, "exit", "U.1", "--end", "--record")
	if code != exitOK || !strings.Contains(out, "OK end t-u-1 pane=w1:p3\n") || !strings.Contains(out, "OK exit U.1 ended=t-u-1\n") || !strings.HasSuffix(out, " next=U.2 · taco log U.1\n") || !strings.Contains(out, "OK record U.1 commit=") {
		t.Fatalf("exit --end --record: %d %q", code, out)
	}
	for _, f := range []string{sf, filepath.Join(d, "work", "scratch", "kickoff-U.1.md"), filepath.Join(d, "work", "scratch", "baseline-U.1.txt")} {
		if exists(f) {
			t.Errorf("%s stayed", f)
		}
	}
	h, _ := os.ReadFile(filepath.Join(d, "work", "scratch", "executive.md"))
	if strings.Contains(string(h), "\nU.1 ") || strings.Contains(string(h), "progress=- ") || !strings.Contains(string(h), "base=abc1234") {
		t.Errorf("C54, C90 header and line: %q", h)
	}
	if gitT(t, d, "rev-parse", "HEAD") != gitT(t, d, "rev-parse", "origin/main") || !strings.HasPrefix(gitT(t, d, "log", "-1", "--format=%s"), "Step log: U.1 done at ") {
		t.Errorf("the doc's commit pushed: %s", gitT(t, d, "log", "-1", "--format=%s"))
	}
	if n := gitT(t, d, "show", "--name-only", "--format=", "HEAD"); n != "work/plans/coord.md\nwork/plans/coord.records.jsonl" {
		t.Errorf("the commit holds the doc and its records file alone (no ledger): %q", n)
	}
}

// coord B.2: the old positional form under today's header (no doc=) keeps
// its line for the coordinator's own edit; the runtime settings file goes.
func TestExitOldHeader(t *testing.T) {
	d := exitFix(t)
	s := stubHerdr(t)
	live(t, s, "t-u-1", "w1 w1:p3")
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	body := "# executive t-executive-r0 x started=- progress=- cleared=4 refresh=0 handoff=-\nU.1 t-u-1 w1:p3 " + coordSID + " " + filepath.Base(d) + " 2026-11-24T00:00:00Z work 0 - -\n"
	write(t, inv, body, 0o644)
	sf := runtimeSettings(&env{getenv: os.Getenv}, coordSID)
	write(t, sf, "{}", 0o600)
	code, out, _ := call(t, d, "exit", "T", "U.1", "work/plans/doc.md", "--end", "t-u-1", "w1:p3")
	if code != exitOK || out != "files=src/a.txt\nOK end t-u-1 pane=w1:p3\nOK exit U.1 ended=t-u-1\n" {
		t.Fatalf("old form: %d %q", code, out)
	}
	if b, _ := os.ReadFile(inv); string(b) != body || exists(sf) {
		t.Errorf("today's header and line untouched, settings file gone: %q %v", b, exists(sf))
	}
	if code, _, _ := call(t, d, "exit", "U.1"); code != exitUsage {
		t.Errorf("exit <unit> under today's header is usage: %d", code)
	}
	// F10: taco end alone deletes it too, the header's sid for an executive.
	live(t, s, "t-executive-r0", "w1 w1:p5")
	esid := "31111111-2222-4333-8444-555555555555"
	write(t, inv, "# executive t-executive-r0 "+esid+" started=-\n", 0o644)
	ef := runtimeSettings(&env{getenv: os.Getenv}, esid)
	write(t, ef, "{}", 0o600)
	if code, out, _ := call(t, d, "end", "t-executive-r0", "w1:p5"); code != exitOK || exists(ef) {
		t.Errorf("taco end: %d %q, file left %v", code, out, exists(ef))
	}
}

// V166: the review check counts the verifier's last SubagentStop since the
// unit's start: not an interim stop the same agent starts again after, nor
// one before the unit started.
func TestReviewerRanLastStop(t *testing.T) {
	isolate(t)
	e := &env{getenv: os.Getenv}
	rec := func(at, ev, aid string) string {
		return `{"t":"` + at + `","aid":"` + aid + `","atype":"verifier","event":"` + ev + `","hook":"log","kind":"event"}` + "\n"
	}
	for _, c := range []struct {
		name, log, since string
		want             bool
	}{
		{"interim stop, started again", rec("2026-01-01T03:00:00.000Z", "SubagentStart", "v1") + rec("2026-01-01T03:09:20.000Z", "SubagentStop", "v1") + rec("2026-01-01T03:13:47.000Z", "SubagentStart", "v1"), "", false},
		{"its report after", rec("2026-01-01T03:00:00.000Z", "SubagentStart", "v1") + rec("2026-01-01T03:09:20.000Z", "SubagentStop", "v1") + rec("2026-01-01T03:13:47.000Z", "SubagentStart", "v1") + rec("2026-01-01T03:15:46.000Z", "SubagentStop", "v1"), "", true},
		{"another verifier started after", rec("2026-01-01T03:09:20.000Z", "SubagentStop", "v1") + rec("2026-01-01T03:13:47.000Z", "SubagentStart", "v2"), "", true},
		{"before the unit's start", rec("2026-01-01T03:09:20.000Z", "SubagentStop", "v1"), "2026-01-01T03:10:00Z", false},
		{"the start's own second", rec("2026-01-01T03:10:00.500Z", "SubagentStop", "v1"), "2026-01-01T03:10:00Z", true},
	} {
		sid := "41111111-2222-4333-8444-555555555555"
		write(t, logPath(e, "proj", sid), c.log, 0o644)
		if got := reviewerRan(e, "proj", sid, c.since); got != c.want {
			t.Errorf("%s: reviewerRan %v, want %v", c.name, got, c.want)
		}
	}
}
