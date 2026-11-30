package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"

	"github.com/InternetComputerOG/taco/corpus"
)

// The board cases of ../harness-parent work/research/cliboard-port.md §1
// (E90's verify.sh cases), each named by its suite line.

// verifyFixture is checkFixture with the given stages, committed (D12).
func verifyFixture(t *testing.T, stages string) string {
	t.Helper()
	isolate(t)
	root := checkFixture(t)
	setJSON(t, root, projectJSON, "stages", stages)
	gitT(t, root, "add", "-A")
	gitT(t, root, "commit", "-q", "-m", "base")
	return root
}

func verify(t *testing.T, root string, args ...string) (int, string) {
	t.Helper()
	code, out, _ := call(t, root, append([]string{"verify"}, args...)...)
	return code, out
}

// exit-check.sh l.138 and l.268–270: the shape it accepts and the tree it reads.
var (
	exitCheckRun  = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z`)
	exitCheckTree = regexp.MustCompile(`-([0-9a-f]{12})$`)
	runOf         = regexp.MustCompile(`run=(\S+)\n$`)
)

func runTree(t *testing.T, out string) string {
	t.Helper()
	m := runOf.FindStringSubmatch(out)
	if m == nil || !exitCheckRun.MatchString(m[1]) {
		t.Fatalf("no run id exit-check.sh accepts in %q", out)
	}
	tm := exitCheckTree.FindStringSubmatch(m[1])
	if tm == nil {
		t.Fatalf("run id %q has no tree", m[1])
	}
	return tm[1]
}

func TestVerifyGreenAndRunID(t *testing.T) {
	root := verifyFixture(t, `[]`)
	if _, err := os.Stat(filepath.Join(root, localJSON)); err == nil {
		t.Errorf("766 the fixture never carries the secret file")
	}
	code, out := verify(t, root)
	if code != exitOK || !regexp.MustCompile(`^OK verify stages=1 run=\S+\n$`).MatchString(out) {
		t.Fatalf("781 green on the fixture, its line alone: exit %d, %q", code, out)
	}
	if got, want := runTree(t, out), gitT(t, root, "rev-parse", "HEAD^{tree}")[:12]; got != want {
		t.Errorf("784 F10: the run id ends in the tree the board ran on: %s, want %s", got, want)
	}
	write(t, filepath.Join(root, "f10.txt"), "", 0o644)
	_, out2 := verify(t, root, "--fast")
	gitT(t, root, "add", "-A")
	if got, want := runTree(t, out2), gitT(t, root, "write-tree")[:12]; got != want || got == runTree(t, out) {
		t.Errorf("787 F10: and a file not yet committed is in it (as git add -A stages it): %s, want %s", got, want)
	}
	if strings.Contains(out, "corpus") {
		t.Errorf("791 no corpus row without the module: %q", out)
	}
	log, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "verify.log"))
	if !strings.Contains(string(log), "=== stage harness (exit 0) ===\nOK check") {
		t.Errorf("793 and harness reports OK: %q", log)
	}
	fastLog, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "verify-fast.log"))
	if !strings.Contains(string(log), "run "+runID0(out)+" ===") || !strings.Contains(string(fastLog), "run "+runID0(out2)+" --fast ===") {
		t.Errorf("G.2 the full and the fast run keep their own logs: %q %q", log, fastLog)
	}
}

func corpusDoc(body string) string {
	return "<!-- doc key=aa class=reference owns=— wins=a -->\n# A\n\n## One\n<!-- span id=aa.one claim=\"One.\" areas=— n=— load=\"x\" skip=\"y\" -->\n" + body + "\n"
}

// corpusFixture declares the corpus module at root and writes a one-span
// corpus with its lock, so `taco corpus --check` passes.
func corpusFixture(t *testing.T, root string) {
	t.Helper()
	setJSON(t, root, projectJSON, "corpus", `{"areas": ["all"]}`)
	write(t, filepath.Join(root, "docs/toc.md"), "<!-- doc key=toc class=index owns=— wins=— -->\n# Index\n\n| file | class | wins on | load when | skip when |\n|---|---|---|---|---|\n| a.md | reference | a | a | — |\n", 0o644)
	write(t, filepath.Join(root, "docs/a.md"), corpusDoc("Body."), 0o644)
	if _, err := corpus.Lock(root, corpus.LockOptions{}); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyCorpus(t *testing.T) {
	root := verifyFixture(t, `[]`)
	corpusFixture(t, root)
	lock, _ := os.ReadFile(filepath.Join(root, corpus.LockPath))
	code, out := verify(t, root)
	log, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "verify.log"))
	if code != exitOK || !strings.HasPrefix(out, "OK verify stages=2 ") || !strings.Contains(string(log), "=== stage corpus (exit 0) ===\nOK corpus") {
		t.Errorf("789 corpus reports OK with the module declared (taco corpus --check): exit %d, %q, %q", code, out, log)
	}
	write(t, filepath.Join(root, "docs/a.md"), corpusDoc("An edit the lock has not seen."), 0o644)
	code, out = verify(t, root, "--fast")
	if after, _ := os.ReadFile(filepath.Join(root, corpus.LockPath)); code != exitFail || !strings.HasPrefix(out, "corpus FAIL ") || !strings.Contains(out, "differs from a fresh taco corpus run") || string(after) != string(lock) {
		t.Errorf("D6 a stale lock fails the stage, and --check writes nothing: exit %d, %q", code, out)
	}
}

func TestVerifyUsage(t *testing.T) {
	root := verifyFixture(t, `[]`)
	verify(t, root)
	logf := filepath.Join(root, "work", "scratch", "verify.log")
	before, _ := os.ReadFile(logf)
	if code, out, errOut := call(t, root, "verify", "typo"); code != exitUsage || out != "" || !strings.HasPrefix(errOut, "taco verify: ") {
		t.Errorf("798 an unknown argument is a usage error: exit %d, %q, %q", code, out, errOut)
	}
	if code, _, _ := call(t, root, "verify", "--typo"); code != exitUsage {
		t.Errorf("798 an unknown option is a usage error: exit %d", code)
	}
	if after, _ := os.ReadFile(logf); string(after) != string(before) {
		t.Errorf("799 and a usage error writes no log")
	}
	if code, _, errOut := call(t, root, "verify", "--fast", "--fast"); code != exitUsage || !strings.Contains(errOut, "--fast given twice") {
		t.Errorf("800 --fast given twice: exit %d, %q", code, errOut)
	}
	if code, out, _ := call(t, root, "verify", "--help"); code != exitOK || !strings.HasPrefix(out, "usage: taco verify") {
		t.Errorf("801 --help exits 0: exit %d, %q", code, out)
	}
}

func TestVerifyLock(t *testing.T) {
	root := verifyFixture(t, `[{"name": "touch", "run": "touch ran"}]`)
	write(t, filepath.Join(root, "work", "scratch", "verify.lock"), "", 0o644)
	f, err := os.OpenFile(filepath.Join(root, "work", "scratch", "verify.lock"), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VERIFY_LOCK_WAIT", "1")
	code, out := verify(t, root)
	if _, err := os.Stat(filepath.Join(root, "ran")); code != exitLocked || !strings.Contains(out, "verify.lock") || err == nil {
		t.Errorf("807 a held lock exits 75 and runs nothing: exit %d, %q", code, out)
	}
}

func TestVerifyProjectStages(t *testing.T) {
	root := verifyFixture(t, `[{"name": "lint", "run": "echo lint SKIP no config checked in yet"},
 {"name": "ok", "run": "echo OK ok fine"},
 {"name": "unit", "run": "echo \" - src/a.c:1: expected probe\"; exit 1"},
 {"name": "e2e", "run": "touch e2e-ran; echo OK e2e"}]`)
	code, out := verify(t, root)
	keep := "work/scratch/verify-" + runID0(out) + ".log"
	if code != exitFail || !strings.Contains(out, "\nunit FAIL src/a.c:1: expected probe · log="+keep+"\n - src/a.c:1: expected probe\n") || !strings.HasSuffix(out, "FAIL verify unit,e2e log="+keep+" run="+strings.TrimPrefix(runOf.FindString(out), "run=")) {
		t.Errorf("817 a failing project stage turns the board red: exit %d, %q", code, out)
	}
	if !strings.HasPrefix(out, "lint SKIP no config checked in yet\n") {
		t.Errorf("818 a stage's own SKIP line is SKIP, never OK: %q", out)
	}
	if log, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "verify.log")); strings.Contains(out, "ok ") || !strings.Contains(string(log), "=== stage ok (exit 0) ===\nOK ok fine") {
		t.Errorf("819 a passing stage is OK (its row in the log only): %q", out)
	}
	if _, err := os.Stat(filepath.Join(root, "e2e-ran")); !strings.Contains(out, "e2e NOTRUN prerequisite stage `unit` failed\n") || err == nil {
		t.Errorf("820 the stage after a FAIL is NOTRUN, naming it: %q", out)
	}
	if code, out := verify(t, root, "--fast"); code != exitOK || !strings.HasPrefix(out, "OK verify stages=1 ") {
		t.Errorf("822 --fast runs no project stage: exit %d, %q", code, out)
	}
	if code, out := verify(t, verifyFixture(t, `[{"name": "lint", "fast": true, "run": "echo lint SKIP none"}]`)); code != exitOK || !strings.HasPrefix(out, "lint SKIP none\nOK verify stages=2 ") {
		t.Errorf("E50 SKIP prints even on green: exit %d, %q", code, out)
	}
}

// F29: a red run's log is kept under its run id and named on every FAIL
// line; the excerpt carries the output's tail (unittest's assertion and
// summary) as well as its head; a later green run leaves that log alone.
func TestVerifyRedLog(t *testing.T) {
	ut := `[ -f green ] && { echo OK ut; exit 0; }; for i in $(seq 1 30); do echo "test_$i (t.T.test_$i) ... ok"; done; ` +
		`printf '%s\n' '======' 'FAIL: test_x (t.T.test_x)' 'Traceback (most recent call last):' '  File "t.py", line 5, in test_x' '    self.assertEqual(1, 2)' 'AssertionError: 1 != 2' '' '------' 'Ran 31 tests in 0.01s' '' 'FAILED (failures=1)'; exit 1`
	root := verifyFixture(t, `[{"name": "ut", "run": `+jsonString(ut)+`}]`)
	code, out := verify(t, root)
	id := runID0(out)
	keep := "work/scratch/verify-" + id + ".log"
	for _, w := range []string{
		"ut FAIL test_1 (t.T.test_1) ... ok · log=" + keep + "\n",
		"test_1 (t.T.test_1) ... ok\n",
		"lines omitted · log=" + keep + "\n",
		"FAIL: test_x (t.T.test_x)\n", "AssertionError: 1 != 2\n", "Ran 31 tests in 0.01s\n", "FAILED (failures=1)\n",
		"FAIL verify ut log=" + keep + " run=" + id + "\n",
	} {
		if code != exitFail || !strings.Contains(out, w) {
			t.Errorf("want %q in the red board: exit %d, %q", w, code, out)
		}
	}
	if n := len(lines(out)); n > 25 {
		t.Errorf("the excerpt stays short: %d lines", n)
	}
	write(t, filepath.Join(root, "green"), "", 0o644)
	if code, out := verify(t, root); code != exitOK {
		t.Fatalf("green after: %d %q", code, out)
	}
	if b, err := os.ReadFile(filepath.Join(root, keep)); err != nil || !strings.Contains(string(b), "AssertionError: 1 != 2") || !strings.Contains(string(b), "test_17 (t.T.test_17)") {
		t.Errorf("the red run's log survives the green run whole: %v %q", err, b)
	}
	if m, _ := filepath.Glob(filepath.Join(root, "work", "scratch", "verify-2*.log")); len(m) != 1 {
		t.Errorf("a green run keeps no log of its own: %q", m)
	}
}

// Z.1 risk 1: two runs in one process on one tree within a second (the Stop
// gate's in-process boards) still get distinct ids, so distinct kept logs.
func TestRunIDDistinct(t *testing.T) {
	root := verifyFixture(t, `[{"name": "ut", "run": "exit 1"}]`)
	_, a := verify(t, root)
	_, b := verify(t, root)
	if ia, ib := runID0(a), runID0(b); ia == "" || ia == ib || !runIDRE.MatchString(ia) || !runIDRE.MatchString(ib) {
		t.Errorf("distinct run ids of the documented form: %q %q", ia, ib)
	}
}

// Z.1 risk 2: an assertion diff that runs past the tail keeps the
// AssertionError: the tail starts at the last failure header.
func TestVerifyLongDiff(t *testing.T) {
	ut := `for i in $(seq 1 30); do echo "test_$i ... ok"; done; ` +
		`printf '%s\n' '======' 'FAIL: test_x (t.T.test_x)' 'Traceback (most recent call last):' '  File "t.py", line 5, in test_x' '    self.assertEqual(a, b)' 'AssertionError: Lists differ: [0] != [1]'; ` +
		`for i in $(seq 1 25); do echo "- diff line $i"; done; printf '%s\n' '------' 'Ran 31 tests in 0.01s' 'FAILED (failures=1)'; exit 1`
	root := verifyFixture(t, `[{"name": "ut", "run": `+jsonString(ut)+`}]`)
	code, out := verify(t, root)
	for _, w := range []string{"test_1 ... ok\n", "FAIL: test_x (t.T.test_x)\n", "AssertionError: Lists differ: [0] != [1]\n", "FAILED (failures=1)\n"} {
		if code != exitFail || !strings.Contains(out, w) {
			t.Errorf("want %q in the red board: exit %d, %q", w, code, out)
		}
	}
	if n := len(lines(out)); n > 26 {
		t.Errorf("the excerpt stays short: %d lines", n)
	}
}

func TestVerifyFastStages(t *testing.T) {
	root := verifyFixture(t, `[{"name": "plain", "run": "exit 1"}, {"name": "quick", "fast": true, "run": "echo OK quick fine"}]`)
	if code, out := verify(t, root, "--fast"); code != exitOK || !strings.HasPrefix(out, "OK verify stages=2 ") {
		t.Errorf("796/827 --fast is green, runs a fast stage and not a plain one: exit %d, %q", code, out)
	}
	if code, out := verify(t, root); code != exitFail || !strings.Contains(out, "plain FAIL exit 1 · log=work/scratch/verify-") || !strings.Contains(out, "quick NOTRUN ") {
		t.Errorf("829 the full board runs both: exit %d, %q", code, out)
	}
}

func TestVerifyStagesShape(t *testing.T) {
	for _, c := range []struct{ line, pj string }{
		{"835 an unparseable project.json is a stages FAIL", "{\n"},
		{"838 an ill-typed stages list is a stages FAIL", `{"prefix": "t", "stages": "test"}`},
		{"838 a stage without a string run is a stages FAIL", `{"prefix": "t", "stages": [{"name": "x", "run": null}]}`},
	} {
		root := verifyFixture(t, `[]`)
		write(t, filepath.Join(root, projectJSON), c.pj, 0o644)
		if code, out := verify(t, root); code != exitFail || !strings.Contains(out, "stages FAIL .claude/project.json: ") {
			t.Errorf("%s: exit %d, %q", c.line, code, out)
		}
	}
}

func TestVerifyHarnessRed(t *testing.T) {
	root := verifyFixture(t, `[]`)
	setJSON(t, root, settingsRel, "enableAllProjectMcpServers", "true")
	if code, out := verify(t, root, "--fast"); code != exitFail || !strings.HasPrefix(out, "harness FAIL .claude/settings.json: `enableAllProjectMcpServers` is true") {
		t.Errorf("843 project MCP servers turn verify --fast red at harness (E70 is cut): exit %d, %q", code, out)
	}
}

// A project stage reaching a sibling repo by a root-relative path: run on a
// copy, it resolves it against HARNESS_SOURCE_ROOT (harness-spec §6), which
// the board passes through.
func TestVerifySourceRoot(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "sibling", "x"), "sibling-ok\n", 0o644)
	write(t, filepath.Join(src, "proj", ".keep"), "", 0o644)
	stage := func(run string) (int, string) {
		root := verifyFixture(t, `[{"name": "sib", "run": `+jsonString(run)+`}]`)
		t.Setenv("HARNESS_SOURCE_ROOT", filepath.Join(src, "proj"))
		code, _ := verify(t, root)
		log, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "verify.log"))
		return code, string(log)
	}
	if code, log := stage(`cat "${HARNESS_SOURCE_ROOT:-.}/../sibling/x"`); code != exitOK || !strings.Contains(log, "sibling-ok") {
		t.Errorf("776 a stage resolving ../sibling/x against HARNESS_SOURCE_ROOT is green on the copy: exit %d", code)
	}
	if code, _ := stage(`cat ../sibling/x`); code != exitFail {
		t.Errorf("777 the same stage ignoring the variable is red on the copy: exit %d", code)
	}
	if _, log := stage(`printf '%s\n' "$HARNESS_SOURCE_ROOT"`); !strings.Contains(log, filepath.Join(src, "proj")+"\n") {
		t.Errorf("778 and the variable names the source root, not the copy: %q", log)
	}
}

func jsonString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// F74: a second verify on an unchanged clean tree answers from the logged
// green run and names it; a changed child HEAD, --fresh or a dirty tree runs.
func TestVerifyReuse(t *testing.T) {
	root := verifyFixture(t, `[]`)
	child := t.TempDir()
	gitT(t, child, "init", "-q")
	gitT(t, child, "commit", "-q", "--allow-empty", "-m", "c1")
	setJSON(t, root, projectJSON, "children", `{"c": "`+child+`"}`)
	gitT(t, root, "commit", "-qam", "children")
	ran := func(out string) bool { return strings.HasPrefix(out, "OK verify stages=") }
	_, out := verify(t, root)
	reused := "OK verify reused run=" + runID0(out) + "\n"
	if code, out2 := verify(t, root); code != exitOK || out2 != reused {
		t.Fatalf("an unchanged clean tree reuses and names the run: exit %d, %q, want %q", code, out2, reused)
	}
	if _, out2 := verify(t, root, "--fresh"); !ran(out2) {
		t.Errorf("--fresh runs: %q", out2)
	}
	gitT(t, child, "commit", "-q", "--allow-empty", "-m", "c2")
	if _, out2 := verify(t, root); !ran(out2) {
		t.Errorf("a changed child HEAD runs: %q", out2)
	}
	write(t, filepath.Join(root, "dirty.txt"), "", 0o644)
	_, o1 := verify(t, root)
	if _, out2 := verify(t, root); !ran(out2) || runID0(out2) == runID0(o1) {
		t.Errorf("a dirty tree runs: %q", out2)
	}
}

// runID0 is the run id on a verify result line.
func runID0(out string) string {
	_, id, _ := strings.Cut(strings.TrimSpace(out), "run=")
	return id
}
