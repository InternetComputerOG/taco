package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestMain runs the binary as `taco` when a binding test launches it under
// that name, and asserts the real tree is left as found (E80): every test
// writes under t.TempDir() only. Suite line 1874: the real tree is exactly as
// this run found it.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "taco" {
		main()
	}
	// No test's cmd or hook record reaches the developer's real log.
	state, _ := os.MkdirTemp("", "taco-state-")
	os.Setenv("XDG_STATE_HOME", state)
	os.Unsetenv("CLAUDE_CODE_SESSION_ID")
	before, err := treeState()
	code := m.Run()
	os.RemoveAll(state)
	if after, err2 := treeState(); err == nil && err2 == nil && after != before {
		fmt.Fprintf(os.Stderr, "FAIL residue: the tests changed the real tree:\n%s\n", after)
		code = 1
	}
	os.Exit(code)
}

// treeState is the repo's changed and untracked files with their diff.
func treeState() (string, error) {
	st, err := exec.Command("git", "status", "--porcelain", "--untracked-files=all").Output()
	if err != nil {
		return "", err
	}
	diff, err := exec.Command("git", "diff", "HEAD", "--binary").Output()
	return string(st) + string(diff), err
}

// --- helpers the hook tests share (E81b) ------------------------------------

// hookFixture makes a project root (E82, D12): settings.json denying each
// Read(<name>) of deny, and project.json as given ("" for a minimal one).
func hookFixture(t *testing.T, deny []string, pj string) string {
	t.Helper()
	root := t.TempDir()
	var rules []string
	for _, d := range deny {
		rules = append(rules, "Read("+d+")")
	}
	s, _ := json.Marshal(map[string]any{"permissions": map[string]any{"deny": append([]string{}, rules...)}})
	write(t, filepath.Join(root, ".claude", "settings.json"), string(s), 0o644)
	if pj == "" {
		pj = `{"prefix": "t", "stages": []}`
	}
	write(t, filepath.Join(root, projectJSON), pj, 0o644)
	return root
}

// hookCall runs `taco hook <name>` on payload from root and returns its exit
// code and stdout.
func hookCall(t *testing.T, name, root, payload string) (int, string) {
	t.Helper()
	var o, e bytes.Buffer
	code := cmdHook(&env{strings.NewReader(payload), &o, &e, root, func(k string) string {
		return map[string]string{"CLAUDE_PROJECT_DIR": root}[k]
	}}, []string{name})
	return code, o.String()
}

// --- the dispatcher (E1) ----------------------------------------------------

func TestHookDispatcher(t *testing.T) {
	root := hookFixture(t, nil, "")
	if code, out, _ := call(t, root, "hook", "--help"); code != exitOK || !strings.HasPrefix(out, "usage: taco hook <name>") {
		t.Errorf("hook --help: exit %d, %q", code, out)
	}
	for _, args := range [][]string{{"hook"}, {"hook", "nosuch"}, {"hook", "baseline", "extra"}} {
		if code, out, errOut := call(t, root, args...); code != exitUsage || out != "" || errOut == "" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q; want a usage error", args, code, out, errOut)
		}
	}
}

// D3: the deleted guards' names stay, and allow: fed what the old guards
// denied (a force-push of main, an Edit outside the root) or no JSON at all,
// each prints nothing and exits 0, so a project not yet updated is never
// blocked by its old binding.
func TestRetiredHooks(t *testing.T) {
	root := hookFixture(t, []string{".env"}, "")
	push, _ := json.Marshal(map[string]any{"tool_name": "Bash", "hook_event_name": "PreToolUse",
		"tool_input": map[string]string{"command": "git push --force origin main"}})
	edit, _ := json.Marshal(map[string]any{"tool_name": "Edit", "hook_event_name": "PreToolUse",
		"tool_input": map[string]string{"file_path": filepath.Join(t.TempDir(), "x.txt"), "old_string": "a", "new_string": "b"}})
	for _, c := range []struct{ hook, payload string }{
		{"guard-shell", string(push)}, {"guard-writes", string(edit)}, {"guard-shell", "not json"}, {"guard-writes", ""},
	} {
		if code, out := hookCall(t, c.hook, root, c.payload); code != exitOK || out != "" {
			t.Errorf("taco hook %s on %q: exit %d, %q; want nothing, exit 0", c.hook, c.payload, code, out)
		}
	}
}

// --- the settings binding (E87) ---------------------------------------------

// bound runs a binding string (REFERENCE.md Hooks) by `sh -c` from a project path
// holding a space, with PATH holding only bin, where `taco` is a stub.
func bound(t *testing.T, command, root, bin, payload string) (code int, out string) {
	t.Helper()
	cmd := exec.Command("/bin/sh", "-c", command)
	cmd.Dir, cmd.Stdin = root, strings.NewReader(payload)
	cmd.Env = []string{"PATH=" + bin, "CLAUDE_PROJECT_DIR=" + root, "HOME=" + t.TempDir()}
	b, err := cmd.CombinedOutput()
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), string(b)
	} else if err != nil {
		t.Fatal(err)
	}
	return 0, string(b)
}

// tacoStub is a folder holding this test binary as `taco` (TestMain).
func tacoStub(t *testing.T) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	stub := t.TempDir()
	if err := os.Symlink(self, filepath.Join(stub, "taco")); err != nil {
		t.Fatal(err)
	}
	return stub
}

func TestBinding(t *testing.T) {
	spaced := filepath.Join(t.TempDir(), "pro ject")
	write(t, filepath.Join(spaced, ".claude", "settings.json"), `{"permissions":{"deny":[]}}`, 0o644)
	write(t, filepath.Join(spaced, projectJSON), `{"prefix":"t","stages":[]}`, 0o644)
	stub := tacoStub(t)
	withGit := stub + ":" + os.Getenv("PATH")
	if code, out := bound(t, "taco hook baseline || exit 0", spaced, withGit, stopIn("s1")); code != 0 || out != "" {
		t.Errorf("556 the baseline binding prints nothing, exit 0: exit %d, %q", code, out)
	}
	if b, err := os.ReadFile(filepath.Join(spaced, "work/scratch/.stop-base-s1")); err != nil || strings.TrimSpace(string(b)) != fingerprint(realpathM(spaced)) {
		t.Errorf("557 and records the session's first tree: %q, %v", b, err)
	}
	crashed := t.TempDir()
	write(t, filepath.Join(crashed, "taco"), "#!/bin/sh\necho boom >&2\nexit 1\n", 0o755)
	missing := t.TempDir()

	// permit's binding, as the payload has it: exit 2 on PermissionRequest
	// denies, so a taco that panics (exit 2), fails or is missing exits 0
	// and prints nothing, and the dialog stays.
	var s struct {
		Hooks map[string][]struct{ Hooks []struct{ Command string } }
	}
	b, _ := os.ReadFile("../../payload/.claude/settings.json")
	json.Unmarshal(b, &s)
	permitBinding := ""
	for _, m := range s.Hooks["PermissionRequest"] {
		for _, h := range m.Hooks {
			if strings.HasPrefix(h.Command, "taco hook permit") {
				permitBinding = h.Command
			}
		}
	}
	panicked := t.TempDir()
	write(t, filepath.Join(panicked, "taco"), "#!/bin/sh\necho 'panic: boom' >&2\nexit 2\n", 0o755)
	for name, bin := range map[string]string{"panics": panicked, "crashes": crashed, "is missing": missing} {
		if code, out := bound(t, permitBinding, spaced, bin, permitIn("Write", map[string]any{"file_path": "a.txt"})); code != 0 || strings.Contains(out, "{") {
			t.Errorf("the permit binding %q, when taco %s: exit %d, %q; want exit 0 and no decision", permitBinding, name, code, out)
		}
	}
}

// --- the Stop gate (E89 less the loose modes, E90's gate cases) -------------

func stopIn(session string, kv ...any) string {
	m := map[string]any{"hook_event_name": "Stop"}
	if session != "" {
		m["session_id"] = session
	}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// gateFixture is a green committed tree whose one fast stage is the stub
// board: it counts its runs in work/scratch/runs and is red while
// work/scratch/red exists (both outside the fingerprint).
func gateFixture(t *testing.T) string {
	t.Helper()
	return verifyFixture(t, `[{"name": "probe", "fast": true, "run": "echo x >> work/scratch/runs; if [ -f work/scratch/red ]; then echo ' - a.go:1: red probe'; exit 1; fi"}]`)
}

func setRed(t *testing.T, root string, red bool) {
	t.Helper()
	p := filepath.Join(root, "work/scratch/red")
	if red {
		write(t, p, "", 0o644)
	} else {
		os.Remove(p)
	}
}

func runs(root string) int {
	b, _ := os.ReadFile(filepath.Join(root, "work/scratch/runs"))
	return strings.Count(string(b), "\n")
}

func scratchHas(root, file, s string) bool {
	b, _ := os.ReadFile(filepath.Join(root, "work/scratch", file))
	return strings.Contains(string(b), s)
}

// gate runs a hook with exactly vars as its environment and decodes its one
// JSON object.
func gate(t *testing.T, hook, root, payload string, vars map[string]string) map[string]any {
	t.Helper()
	all := map[string]string{"CLAUDE_PROJECT_DIR": root}
	for k, v := range vars {
		all[k] = v
	}
	var o, e bytes.Buffer
	if code := cmdHook(&env{strings.NewReader(payload), &o, &e, root, func(k string) string { return all[k] }}, []string{hook}); code != exitOK {
		t.Fatalf("exit %d", code)
	}
	if hook == "baseline" {
		// baseline prints nothing on any input (G.1).
		if o.Len() != 0 {
			t.Fatalf("baseline printed %q", o.String())
		}
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(o.Bytes(), &out); err != nil {
		t.Fatalf("hook output is not one JSON object: %q", o.String())
	}
	return out
}

func stop(t *testing.T, root, payload string) map[string]any {
	t.Helper()
	return gate(t, "stop-gate", root, payload, nil)
}

func blocks(out map[string]any, finding string) bool {
	r, _ := out["reason"].(string)
	return out["decision"] == "block" && strings.Contains(r, "taco verify --fast FAILED") && strings.Contains(r, finding)
}

func passes(out map[string]any) bool { return len(out) == 0 }

func TestStopGateBoard(t *testing.T) {
	root := gateFixture(t)
	setRed(t, root, true)
	s := stopIn("s1")
	if out := stop(t, root, s); !blocks(out, "stage probe") || !blocks(out, "red probe") {
		t.Errorf("637/832 a red board blocks the stop in the Claude dialect, naming the stage: %v", out)
	}
	if out := stop(t, root, s); !blocks(out, "red probe") {
		t.Errorf("638 and blocks again on the same tree: a red is never cached green: %v", out)
	}
	if n := runs(root); n != 2 {
		t.Errorf("639 the red board was re-run, not answered from a cache: %d runs", n)
	}
	setRed(t, root, false)
	if out := stop(t, root, s); !passes(out) || runs(root) != 3 {
		t.Errorf("642 cold: a green board stops silently: %v, %d runs", out, runs(root))
	}
	if out := stop(t, root, s); !passes(out) || runs(root) != 3 {
		t.Errorf("643 warm: a second stop on the same tree skips the re-run: %v, %d runs", out, runs(root))
	}
	write(t, filepath.Join(root, "new.txt"), "x", 0o644)
	if stop(t, root, s); runs(root) != 4 {
		t.Errorf("646 any change to the tree invalidates the verified-green key: %d runs", runs(root))
	}
}

func TestStopGateBound(t *testing.T) {
	root := gateFixture(t)
	setRed(t, root, true)
	s := stopIn("s1")
	for i := 1; i <= 3; i++ {
		if out := stop(t, root, s); !blocks(out, "red probe") {
			t.Fatalf("follow-up %d blocks: %v", i, out)
		}
	}
	out := stop(t, root, s)
	if out["decision"] != nil {
		t.Errorf("650 the fourth follow-up on one finding stops blocking: %v", out)
	}
	if m, _ := out["systemMessage"].(string); !strings.Contains(m, "red probe") || !strings.Contains(m, "Three corrective follow-ups") {
		t.Errorf("651 and surfaces the real finding as a systemMessage: %v", out)
	}
	n := runs(root)
	out = stop(t, root, s)
	if runs(root) != n {
		t.Errorf("653 once spent it answers without another board run: %d runs, want %d", runs(root), n)
	}
	if m, _ := out["systemMessage"].(string); out["decision"] != nil || !strings.Contains(m, "red probe") {
		t.Errorf("654 and the answer is still the finding, still non-blocking: %v", out)
	}
}

// A4: the file taco stop writes (D5: the gate's own fingerprint)
// is honoured.
func TestStopGateDeclared(t *testing.T) {
	root := gateFixture(t)
	setRed(t, root, true)
	path := tacoStub(t) + ":" + os.Getenv("PATH")
	const declare = `taco stop needs-human probe`
	if code, out := bound(t, declare, root, path, ""); code != 0 {
		t.Fatalf("declare: exit %d, %q", code, out)
	}
	b, _ := os.ReadFile(filepath.Join(root, "work/scratch/.stop-reason"))
	fp, _ := strings.CutPrefix(strings.Split(string(b), "\n")[1], "fingerprint=")
	if fp == "" {
		t.Errorf("660 taco stop stamps a non-empty fingerprint: %q", b)
	}
	if fp != fingerprint(root) {
		t.Errorf("661 and it is the gate's own --fingerprint value: %q", fp)
	}
	if out := stop(t, root, stopIn("s1")); !passes(out) || runs(root) != 0 {
		t.Errorf("663/A4 a declared exemption stops silently: %v", out)
	}
	if _, err := os.Stat(filepath.Join(root, "work/scratch/.stop-reason")); err == nil {
		t.Errorf("664 it is consumed once")
	}
	if !scratchHas(root, "stop-gate.log", "exempt: needs-human probe") {
		t.Errorf("665 and logged as exempt")
	}
	bound(t, declare, root, path, "")
	write(t, filepath.Join(root, "later.txt"), "x", 0o644)
	if out := stop(t, root, stopIn("s1")); !blocks(out, "red probe") || !scratchHas(root, "stop-gate.log", "stale-exemption ignored") {
		t.Errorf("668 a declaration made before further edits does not exempt them: %v", out)
	}
}

func TestStopGateLocked(t *testing.T) {
	root := gateFixture(t)
	setRed(t, root, true)
	f, err := os.OpenFile(filepath.Join(root, "work/scratch/verify.lock"), os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if out := gate(t, "stop-gate", root, stopIn("s1"), map[string]string{"VERIFY_LOCK_WAIT": "1"}); !passes(out) || !scratchHas(root, "stop-gate.log", "skip: locked") {
		t.Errorf("673 a locked board passes, logged skip: locked (E44): %v", out)
	}
	if _, err := os.Stat(filepath.Join(root, "work/scratch/stop-gate-cache.log")); err == nil {
		t.Errorf("674 and writes no record")
	}
}

func TestStopGateLiveUnit(t *testing.T) {
	now := time.Now().UTC()
	line := func(sid, repo string, at time.Time) string {
		return fmt.Sprintf("G.5 hp-g5 common %s %s %s a b c d\n", sid, repo, at.Format("2006-01-02T15:04:05Z"))
	}
	for _, c := range []struct {
		name, inv, session string
		skip               bool
	}{
		{"687-690 a foreign live unit of this repo skips the gate", "REPO", "s1", true},
		{"692 the live unit's own Stop still gates", "own", "s1", false},
		{"694 no inventory, no skip", "", "s1", false},
		{"696 another repo's unit does not skip this gate", "other", "s1", false},
		{"698 a line older than three hours does not skip", "old", "s1", false},
		{"700 a prose line does not skip", "prose", "s1", false},
		{"702 an unknown session never skips", "REPO", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := gateFixture(t)
			setRed(t, root, true)
			repo := filepath.Base(root)
			inv := map[string]string{
				"REPO":  line("other-sid", repo, now),
				"own":   line("s1", repo, now),
				"other": line("other-sid", "elsewhere", now),
				"old":   line("other-sid", repo, now.Add(-4*time.Hour)),
				"prose": "G.5 is running in " + repo + " now, started by other-sid today\n",
			}[c.inv]
			if c.inv != "" {
				write(t, filepath.Join(root, "work/scratch/executive.md"), inv, 0o644)
			}
			out := stop(t, root, stopIn(c.session))
			if !c.skip {
				if !blocks(out, "red probe") {
					t.Errorf("gated: %v", out)
				}
				return
			}
			if !passes(out) {
				t.Errorf("687 skips: %v", out)
			}
			if runs(root) != 0 {
				t.Errorf("688 without running the board")
			}
			if !scratchHas(root, "stop-gate.log", "skip: live unit G.5") {
				t.Errorf("689 and logs the skip")
			}
			if _, err := os.Stat(filepath.Join(root, "work/scratch/stop-gate-cache.log")); err == nil {
				t.Errorf("690 and a skip is never a green")
			}
		})
	}
}

func TestStopGateBaseline(t *testing.T) {
	root := gateFixture(t)
	setRed(t, root, true)
	s := stopIn("s1")
	base := filepath.Join(root, "work/scratch/.stop-base-s1")
	if out := gate(t, "baseline", root, s, nil); !passes(out) {
		t.Errorf("712 the baseline mode answers {}: %v", out)
	}
	first, _ := os.ReadFile(base)
	write(t, filepath.Join(root, "README.md"), "edited", 0o644)
	gate(t, "baseline", root, s, nil)
	if again, _ := os.ReadFile(base); len(first) == 0 || string(again) != string(first) {
		t.Errorf("713/727 it records the tree once per session; a later tool call never moves it: %q, %q", first, again)
	}
	os.Remove(filepath.Join(root, "README.md"))
	if out := stop(t, root, s); !passes(out) || runs(root) != 0 || !scratchHas(root, "stop-gate.log", "pass: session s1 changed nothing") {
		t.Errorf("715/716/717 a session that changed nothing passes a red tree, without the board, logged: %v, %d runs", out, runs(root))
	}
	if out := stop(t, root, stopIn("s2")); !blocks(out, "red probe") {
		t.Errorf("718 a session with no baseline is gated: %v", out)
	}
	write(t, filepath.Join(root, "docs/x.md"), "edited\n", 0o644)
	if out := stop(t, root, s); !blocks(out, "red probe") {
		t.Errorf("721 a red tree changed by an Edit is blocked: %v", out)
	}
	write(t, filepath.Join(root, "docs/x.md"), "x\n", 0o644)
	if out := stop(t, root, s); !passes(out) {
		t.Errorf("723 and reverted, the unchanged session passes again: %v", out)
	}
	if b, err := exec.Command("sed", "-i", "s/x/y/", filepath.Join(root, "docs/x.md")).CombinedOutput(); err != nil {
		t.Fatalf("sed: %v %s", err, b)
	}
	if out := stop(t, root, s); !blocks(out, "red probe") {
		t.Errorf("725 a red tree changed by a Bash sed -i is blocked: %v", out)
	}
	gitT(t, root, "commit", "-q", "-am", "y")
	if out := stop(t, root, s); !blocks(out, "red probe") {
		t.Errorf("730 a red tree changed by a commit is blocked: %v", out)
	}
	gate(t, "baseline", root, stopIn("a/b"), nil)
	if m, _ := filepath.Glob(filepath.Join(root, "work/scratch/.stop-base-a*")); len(m) != 0 {
		t.Errorf("736 a session id that is not a plain name records nothing: %v", m)
	}
}

// F1: a non-JSON payload fails closed in each event's own dialect.
func TestHookBadPayloadShape(t *testing.T) {
	root := gateFixture(t)
	if out := stop(t, root, "not json"); out["decision"] != "block" || !strings.Contains(fmt.Sprint(out["reason"]), "not a JSON object") {
		t.Errorf("a non-JSON Stop payload blocks in the Stop dialect: %v", out)
	}
	if out := gate(t, "baseline", root, "not json", nil); !passes(out) {
		t.Errorf("a non-JSON baseline payload answers {}: %v", out)
	}
}

// F3: an existing baseline returns before the fingerprint, which would read
// git and every untracked file (here a git shim that leaves a mark).
func TestBaselineExistingSkipsFingerprint(t *testing.T) {
	root := gateFixture(t)
	write(t, filepath.Join(root, "work/scratch/.stop-base-s1"), "fp\n", 0o644)
	bin, mark := t.TempDir(), filepath.Join(t.TempDir(), "ran")
	write(t, filepath.Join(bin, "git"), "#!/bin/sh\ntouch "+mark+"\n", 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if out := gate(t, "baseline", root, stopIn("s1"), nil); !passes(out) {
		t.Errorf("answers {}: %v", out)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Error("baseline computed the fingerprint although the file exists")
	}
}

func TestStopGatePassModes(t *testing.T) {
	root := gateFixture(t)
	setRed(t, root, true)
	if out := stop(t, root, stopIn("s1", "permission_mode", "plan")); !passes(out) {
		t.Errorf("732 a plan-mode turn passes: %v", out)
	}
	if out := stop(t, root, stopIn("s1", "stop_hook_active", true)); !passes(out) {
		t.Errorf("733 a stop the gate already continued passes: %v", out)
	}
	if runs(root) != 0 {
		t.Errorf("734 neither runs the board: %d runs", runs(root))
	}
	green := gateFixture(t)
	gate(t, "baseline", green, stopIn("s1"), nil)
	write(t, filepath.Join(green, "docs/x.md"), "changed\n", 0o644)
	stop(t, green, stopIn("s1"))
	if out := stop(t, green, stopIn("s1")); !passes(out) || runs(green) != 1 {
		t.Errorf("739 a changed session on a green tree runs the board once, then the record skips it: %v, %d runs", out, runs(green))
	}
}

// E90's gate cases on the real harness stage, and the Stop binding.
func TestStopGateRealBoard(t *testing.T) {
	root := verifyFixture(t, `[]`)
	setJSON(t, root, settingsRel, "enableAllProjectMcpServers", "true")
	out := stop(t, root, stopIn("s1"))
	if out["decision"] != "block" {
		t.Errorf("845 the real Stop gate blocks the red tree: %v", out)
	}
	if !blocks(out, "stage harness") || !blocks(out, "`enableAllProjectMcpServers` is true") {
		t.Errorf("846 naming the harness stage and the finding: %v", out)
	}
	setJSON(t, root, settingsRel, "enableAllProjectMcpServers", "false")
	if code, got := bound(t, "taco hook stop-gate", root, tacoStub(t)+":"+os.Getenv("PATH"), stopIn("s1")); code != 0 || got != "{}\n" {
		t.Errorf("850 restored, the Stop binding passes the green tree silently: exit %d, %q", code, got)
	}
	if code, got, _ := call(t, root, "hook", "stop-gate", "--fingerprint"); code != exitOK || got != fingerprint(root)+"\n" {
		t.Errorf("D5 hook stop-gate --fingerprint prints the tree key: exit %d, %q", code, got)
	}
}

// E91: a red corpus stage on the real board blocks the gate.
func TestStopGateRedCorpus(t *testing.T) {
	root := verifyFixture(t, `[]`)
	corpusFixture(t, root)
	write(t, filepath.Join(root, "docs/a.md"), corpusDoc("An edit the lock has not seen."), 0o644)
	out := stop(t, root, stopIn("rg"))
	if out["decision"] != "block" {
		t.Errorf("884 the real Stop gate blocks the red corpus: %v", out)
	}
	if !blocks(out, "stage corpus") || !blocks(out, "differs from a fresh taco corpus run") || !blocks(out, `run taco stop needs-human "<reason>"`) {
		t.Errorf("885 naming the corpus stage and the finding: %v", out)
	}
}

// --- the hook log (G.1; logging design §4–§8) --------------------------------

// logHook runs `taco hook <name>` with exactly vars as its environment and
// returns its exit and stdout.
func logHook(t *testing.T, name, root, payload string, vars map[string]string) (int, string) {
	t.Helper()
	all := map[string]string{"CLAUDE_PROJECT_DIR": root}
	for k, v := range vars {
		all[k] = v
	}
	var o, e bytes.Buffer
	code := cmdHook(&env{strings.NewReader(payload), &o, &e, root, func(k string) string { return all[k] }}, []string{name})
	return code, o.String()
}

// logRecords is every record in the session's log, decoded; a line that is
// not one JSON object fails the test.
func logRecords(t *testing.T, state, root, sid string) []map[string]any {
	t.Helper()
	p := logPath(&env{getenv: func(k string) string { return map[string]string{"XDG_STATE_HOME": state}[k] }}, realpathM(root), sid)
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var recs []map[string]any
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		var r map[string]any
		if err := json.Unmarshal([]byte(l), &r); err != nil {
			t.Fatalf("%s: a line that is not one record: %q", p, l)
		}
		recs = append(recs, r)
	}
	return recs
}

// Each captured event's record (§4, §5), from testdata/hook-payloads.jsonl:
// one payload per event, prompt and assistant text replaced by x's.
func TestLogEventRecords(t *testing.T) {
	root, state := hookFixture(t, nil, ""), t.TempDir()
	b, err := os.ReadFile("testdata/hook-payloads.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	content := []string{"prompt", "last_assistant_message", "delta", "compact_summary", "custom_instructions", "message", "task_description", "command_args"}
	for i, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var p map[string]any
		if err := json.Unmarshal([]byte(line), &p); err != nil {
			t.Fatal(err)
		}
		ev, sid := p["hook_event_name"].(string), p["session_id"].(string)
		if code, out := logHook(t, "log", root, line, map[string]string{"XDG_STATE_HOME": state}); code != exitOK || out != "" {
			t.Fatalf("%s: log prints nothing, exit 0: exit %d, %q", ev, code, out)
		}
		if ev == "PostToolBatch" && p["agent_id"] == nil {
			continue // unlogged: TestLogSkipsMainPostToolBatch
		}
		recs := logRecords(t, state, root, sid)
		r := recs[len(recs)-1]
		raw, _ := json.Marshal(r)
		if r["kind"] != "event" || r["hook"] != "log" || r["event"] != ev || r["sid"] != sid || r["v"] != 1.0 || r["root"] != realpathM(root) {
			t.Errorf("payload %d %s: the common keys: %s", i, ev, raw)
		}
		if _, err := time.Parse(time.RFC3339, fmt.Sprint(r["t"])); err != nil {
			t.Errorf("%s: t is not RFC 3339: %s", ev, raw)
		}
		for _, k := range content {
			if s, _ := p[k].(string); len(s) > 4 && strings.Contains(string(raw), s) {
				t.Errorf("%s: the record holds %s's text: %s", ev, k, raw)
			}
		}
		n, _ := r["n"].(map[string]any)
		f, _ := r["f"].(map[string]any)
		in, _ := p["tool_input"].(map[string]any)
		switch {
		case ev == "UserPromptSubmit" && n["prompt"] != float64(len(p["prompt"].(string))):
			t.Errorf("UserPromptSubmit keeps the prompt's length: %s", raw)
		case ev == "PostToolUseFailure" && r["text"] != p["error"]:
			t.Errorf("PostToolUseFailure's text is the error, over the command: %s", raw)
		case ev != "PostToolUseFailure" && p["tool_name"] == "Bash" && in["command"] != nil && r["text"] != clip(in["command"].(string)):
			t.Errorf("%s Bash keeps the command's first 200 chars: %s", ev, raw)
		case p["tool_name"] != nil && (r["tool"] != p["tool_name"] || r["tuid"] != p["tool_use_id"]):
			t.Errorf("%s keeps tool and tuid: %s", ev, raw)
		case p["agent_id"] != nil && (r["aid"] != p["agent_id"] || r["atype"] != p["agent_type"]):
			t.Errorf("%s keeps aid and atype: %s", ev, raw)
		case ev == "SessionStart" && f["source"] != p["source"]:
			t.Errorf("SessionStart keeps source: %s", raw)
		case ev == "SessionEnd" && f["reason"] != p["reason"]:
			t.Errorf("SessionEnd keeps reason: %s", raw)
		case ev == "PostToolUseFailure" && (r["text"] == nil || f["is_interrupt"] == nil):
			t.Errorf("PostToolUseFailure keeps the error and is_interrupt: %s", raw)
		case ev == "PostToolUse" && (f["duration_ms"] == nil || n["tool_response"] == nil):
			t.Errorf("PostToolUse keeps duration_ms and the response's size: %s", raw)
		case ev == "PermissionRequest" && f["suggestions"] == nil:
			t.Errorf("PermissionRequest keeps its suggestion count: %s", raw)
		case ev == "PostToolBatch" && f["tools"] == nil:
			t.Errorf("PostToolBatch keeps its tool names: %s", raw)
		case ev == "Notification" && f["notification_type"] == nil:
			t.Errorf("Notification keeps its type: %s", raw)
		case ev == "PreModelSwitch" && (f["to_model"] == nil || f["context_tokens"] == nil):
			t.Errorf("PreModelSwitch keeps to_model and context_tokens: %s", raw)
		}
	}
}

// A Stop's record keeps each background task's id and status, not its
// command or description, beside the list's size.
func TestLogStopTasks(t *testing.T) {
	root, state := hookFixture(t, nil, ""), t.TempDir()
	p := `{"session_id":"s1","hook_event_name":"Stop","background_tasks":[{"id":"b1","type":"shell","status":"running","description":"Sleep","command":"sleep 40"},{"id":"m1","type":"monitor","status":"completed","description":"Watch","command":"tail"}]}`
	logHook(t, "log", root, p, map[string]string{"XDG_STATE_HOME": state})
	recs := logRecords(t, state, root, "s1")
	raw, _ := json.Marshal(recs[len(recs)-1]["f"])
	if string(raw) != `{"tasks":[{"id":"b1","status":"running"},{"id":"m1","status":"completed"}]}` {
		t.Errorf("a Stop keeps its tasks' id and status: %s", raw)
	}
}

// log prints nothing on any input, exit 0; so does baseline.
func TestLogBadPayload(t *testing.T) {
	root := hookFixture(t, nil, "")
	for _, name := range []string{"log", "baseline"} {
		for _, p := range []string{"", "not json", "[]", "null", "{"} {
			if code, out := logHook(t, name, root, p, map[string]string{"XDG_STATE_HOME": t.TempDir()}); code != exitOK || out != "" {
				t.Errorf("%s on %q: exit %d, %q; want nothing, exit 0", name, p, code, out)
			}
		}
	}
}

// A store that cannot be written leaves every hook's stdout and exit as a
// writable one does (§7), and the writable one holds each call's record.
func TestLogUnwritable(t *testing.T) {
	root := hookFixture(t, nil, "")
	blocked := filepath.Join(t.TempDir(), "file")
	write(t, blocked, "", 0o644)
	cases := []struct{ hook, payload, decision string }{
		{"guard-shell", "not json", "pass"},
		{"stop-gate", stopIn("s1", "stop_hook_active", true), "pass"},
		{"stop-gate", "not json", "block"},
		{"baseline", stopIn("s1"), "pass"},
		{"log", stopIn("s1"), ""},
	}
	state := t.TempDir()
	for _, c := range cases {
		code, out := logHook(t, c.hook, root, c.payload, map[string]string{"XDG_STATE_HOME": state})
		code2, out2 := logHook(t, c.hook, root, c.payload, map[string]string{"XDG_STATE_HOME": blocked})
		code3, out3 := logHook(t, c.hook, root, c.payload, map[string]string{"XDG_STATE_HOME": filepath.Join(blocked, "sub"), "HOME": blocked})
		if code != exitOK || code2 != code || out2 != out || code3 != code || out3 != out {
			t.Errorf("%s %s: writable exit %d %q, unwritable exit %d %q and %d %q", c.hook, c.payload, code, out, code2, out2, code3, out3)
		}
	}
	recs := append(logRecords(t, state, root, "unknown"), logRecords(t, state, root, "s1")...)
	if len(recs) != len(cases) {
		t.Fatalf("one record per call: %d records for %d calls: %v", len(recs), len(cases), recs)
	}
	seen := map[string]bool{}
	for _, r := range recs {
		hook, _ := r["hook"].(string)
		if hook == "log" {
			continue
		}
		_, hasMS := r["ms"].(float64)
		if r["kind"] != "hook" || !hasMS || r["exit"] != 0.0 {
			t.Errorf("a hook record holds kind hook, ms and exit: %v", r)
		}
		seen[hook+" "+fmt.Sprint(r["decision"])] = true
		if r["decision"] == "block" && (r["text"] == nil || len([]rune(r["text"].(string))) > 200) {
			t.Errorf("a block keeps its reason's first 200 chars: %v", r)
		}
	}
	for _, c := range cases {
		if c.hook != "log" && !seen[c.hook+" "+c.decision] {
			t.Errorf("no %s record with decision %s in %v", c.hook, c.decision, recs)
		}
	}
}

// N parallel appends to one file give N whole lines (A5).
func TestLogParallelAppends(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a", "s.jsonl")
	const n = 64
	done := make(chan bool)
	for i := 0; i < n; i++ {
		go func(i int) {
			appendRecord(p, map[string]any{"kind": "event", "text": strings.Repeat(fmt.Sprint(i%10), 3000)})
			done <- true
		}(i)
	}
	for i := 0; i < n; i++ {
		<-done
	}
	b, _ := os.ReadFile(p)
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) != n {
		t.Fatalf("%d lines for %d appends", len(lines), n)
	}
	for _, l := range lines {
		var r map[string]any
		if json.Unmarshal([]byte(l), &r) != nil || len(r["text"].(string)) != 3000 {
			t.Fatalf("a torn line: %.80q", l)
		}
	}
}

// assistant is one transcript record of message id carrying usage.
func assistant(id string, in, cc, cr, out, think int) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"id":%q,"usage":{"input_tokens":%d,"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d,"output_tokens":%d,"output_tokens_details":{"thinking_tokens":%d}}}}`+"\n", id, in, cc, cr, out, think)
}

func tokenRecs(recs []map[string]any) []map[string]any {
	var out []map[string]any
	for _, r := range recs {
		if r["kind"] == "tokens" {
			out = append(out, r["f"].(map[string]any))
		}
	}
	return out
}

// The token reader (§6): repeated message ids count once; a second read
// resumes from the first's offset, skipping a message split across the
// boundary; nothing new writes nothing; a subagent's file is its own. D7:
// ctx is the last message's input, cache-creation and cache-read tokens.
func TestLogTokens(t *testing.T) {
	root, state := hookFixture(t, nil, ""), t.TempDir()
	tr := filepath.Join(t.TempDir(), "main.jsonl")
	write(t, tr, assistant("a", 1, 10, 100, 5, 2)+assistant("a", 1, 10, 100, 5, 2)+`{"type":"user","message":{"content":"hi"}}`+"\n"+assistant("b", 2, 20, 200, 7, 0), 0o644)
	vars := map[string]string{"XDG_STATE_HOME": state}
	ev := func(name string, kv ...any) {
		if code, out := logHook(t, "log", root, stopIn("s1", append([]any{"hook_event_name", name, "transcript_path", tr}, kv...)...), vars); code != exitOK || out != "" {
			t.Fatalf("%s: exit %d, %q", name, code, out)
		}
	}
	ev("Stop")
	if recs := logRecords(t, state, root, "s1"); len(recs) != 2 || recs[0]["kind"] != "event" || recs[1]["kind"] != "tokens" {
		t.Errorf("F86: the Stop's event record before its token read: %v", recs)
	}
	got := tokenRecs(logRecords(t, state, root, "s1"))
	first, _ := os.Stat(tr)
	if len(got) != 1 || got[0]["in"] != 3.0 || got[0]["cache_create"] != 30.0 || got[0]["cache_read"] != 300.0 || got[0]["out"] != 12.0 ||
		got[0]["thinking"] != 2.0 || got[0]["msgs"] != 2.0 || got[0]["from"] != 0.0 || got[0]["to"] != float64(first.Size()) || got[0]["last_id"] != "b" || got[0]["file"] != "main" || got[0]["ctx"] != 222.0 {
		t.Fatalf("the first read sums a and b once each: %v", got)
	}
	f, _ := os.OpenFile(tr, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(assistant("b", 2, 20, 200, 7, 0) + assistant("c", 4, 40, 400, 9, 1) + `{"type":"assistant","message":{"id":"d"`)
	f.Close()
	ev("SessionEnd", "reason", "other")
	got = tokenRecs(logRecords(t, state, root, "s1"))
	if len(got) != 2 || got[1]["from"] != got[0]["to"] || got[1]["in"] != 4.0 || got[1]["out"] != 9.0 || got[1]["msgs"] != 1.0 || got[1]["last_id"] != "c" || got[1]["ctx"] != 444.0 {
		t.Fatalf("the second read resumes from the offset, counts c alone, and leaves the partial line: %v", got)
	}
	ev("Stop")
	if again := tokenRecs(logRecords(t, state, root, "s1")); len(again) != 2 {
		t.Fatalf("nothing new writes no tokens record: %v", again)
	}
	sub := filepath.Join(t.TempDir(), "agent-x.jsonl")
	write(t, sub, assistant("s", 1, 1, 1, 1, 0)+assistant("s", 1, 1, 1, 1, 0), 0o644)
	ev("SubagentStop", "agent_id", "x", "agent_type", "general-purpose", "agent_transcript_path", sub)
	got = tokenRecs(logRecords(t, state, root, "s1"))
	if len(got) != 3 || got[2]["file"] != "x" || got[2]["from"] != 0.0 || got[2]["msgs"] != 1.0 || got[2]["in"] != 1.0 {
		t.Fatalf("SubagentStop reads the agent's own transcript, whole: %v", got)
	}
}

// herdr (§8): at SessionStart and SessionEnd in a herdr pane, the env IDs and
// the own pane's agent entry from one snapshot; a failed call keeps the IDs.
func TestLogHerdr(t *testing.T) {
	root, state := hookFixture(t, nil, ""), t.TempDir()
	stub := filepath.Join(t.TempDir(), "herdr")
	write(t, stub, `#!/bin/sh
[ "$1 $2" = "api snapshot" ] || exit 3
echo '{"result":{"snapshot":{"agents":[{"name":"other","pane_id":"w:p2","agent_status":"idle","workspace_id":"w"},{"name":"me","pane_id":"w:p1","agent_status":"working","workspace_id":"w"}],"workspaces":[{"workspace_id":"w","worktree":{"is_linked_worktree":true,"repo_name":"r"}}]}}}'
`, 0o755)
	vars := map[string]string{"XDG_STATE_HOME": state, "HERDR_ENV": "1", "HERDR_PANE_ID": "w:p1", "HERDR_TAB_ID": "w:t1", "HERDR_WORKSPACE_ID": "w", "HERDR_BIN_PATH": stub}
	logHook(t, "log", root, `{"hook_event_name":"SessionStart","session_id":"h1","source":"startup"}`, vars)
	logHook(t, "log", root, `{"hook_event_name":"PreToolUse","session_id":"h1"}`, vars)
	vars["HERDR_BIN_PATH"] = filepath.Join(t.TempDir(), "missing")
	logHook(t, "log", root, `{"hook_event_name":"SessionEnd","session_id":"h1","reason":"other"}`, vars)
	var hs []map[string]any
	for _, r := range logRecords(t, state, root, "h1") {
		if r["kind"] == "herdr" {
			hs = append(hs, r["f"].(map[string]any))
		}
	}
	if len(hs) != 2 {
		t.Fatalf("one herdr record at SessionStart and one at SessionEnd: %v", hs)
	}
	if hs[0]["name"] != "me" || hs[0]["agent_status"] != "working" || hs[0]["is_linked_worktree"] != true || hs[0]["repo_name"] != "r" || hs[0]["pane"] != "w:p1" || hs[0]["tab"] != "w:t1" {
		t.Errorf("the own pane's entry: %v", hs[0])
	}
	if hs[1]["pane"] != "w:p1" || hs[1]["workspace"] != "w" || hs[1]["name"] != nil {
		t.Errorf("a failed call keeps the env IDs alone: %v", hs[1])
	}
}

// R.2 (F30): a usage-limit StopFailure of the header's own session, with no
// wait live, starts the detached `taco wait --wake`; another session's, or
// another failure, starts none.
func TestLogStopFailureWake(t *testing.T) {
	root, state := hookFixture(t, nil, ""), t.TempDir()
	const esid = "22222222-3333-4444-8555-666666666666"
	write(t, filepath.Join(root, "work", "scratch", "executive.md"), "# executive t-executive-r0 "+esid+" started=- progress=- refresh=0 handoff=-\n", 0o644)
	var woke []string
	old := startWake
	startWake = func(r string) { woke = append(woke, r) }
	t.Cleanup(func() { startWake = old })
	vars := map[string]string{"XDG_STATE_HOME": state}
	logHook(t, "log", root, `{"hook_event_name":"StopFailure","session_id":"33333333-3333-4444-8555-666666666666","error":"rate_limit"}`, vars)
	logHook(t, "log", root, `{"hook_event_name":"StopFailure","session_id":"`+esid+`","error":"server_error"}`, vars)
	if len(woke) != 0 {
		t.Fatalf("woke for another session or failure: %v", woke)
	}
	logHook(t, "log", root, `{"hook_event_name":"StopFailure","session_id":"`+esid+`","error":"rate_limit"}`, vars)
	if len(woke) != 1 {
		t.Errorf("the executive's own limit: %v", woke)
	}
}

// coord B.2 (D14): the end check blocks a GREEN stop whose commit is
// unpushed, with exit's FAIL lines and no board run, three times at most;
// it allows a clean one; it never acts under today's header, off a GREEN, or
// for a session with no line.
func TestStopGateEndCheck(t *testing.T) {
	d := coordFix(t, "")
	write(t, filepath.Join(d, "src", "e.txt"), "e\n", 0o644)
	gitT(t, d, "add", "-A")
	logRun(t, d, gitT(t, d, "write-tree"), "")
	gitT(t, d, "commit", "-q", "-m", "T U.1: unpushed")
	green := greenYAML
	again := stopIn(coordSID, "last_assistant_message", green, "stop_hook_active", true)
	endBlocks := func(out map[string]any, want string) bool {
		r, _ := out["reason"].(string)
		return out["decision"] == "block" && strings.Contains(r, "fails taco exit's checks for U.1") && strings.Contains(r, want)
	}
	out := stop(t, d, stopIn(coordSID, "last_assistant_message", green))
	if !endBlocks(out, "FAIL level: main...origin/main is 1 0") || !endBlocks(out, `taco commit -m "T U.1: unpushed" src/e.txt`) || boardRan(d) {
		t.Fatalf("an unpushed GREEN is blocked by the level FAIL, no board run: %v", out)
	}
	if out := stop(t, d, again); !endBlocks(out, "FAIL level") {
		t.Errorf("a follow-up stop (stop_hook_active) is still checked: %v", out)
	}
	for _, c := range []struct{ name, payload, inv string }{
		{"not GREEN", stopIn(coordSID, "last_assistant_message", "verdict: LOCAL FIX\nnext: x", "stop_hook_active", true), ""},
		{"no YAML", stopIn(coordSID, "last_assistant_message", "done", "stop_hook_active", true), ""},
		{"another session", stopIn("99999999-2222-4333-8444-555555555555", "last_assistant_message", green, "stop_hook_active", true), ""},
		{"today's header", again, "# executive t-executive-r0 x started=- progress=- cleared=4 refresh=0 handoff=-\nU.1 t-u-1 w1:p3 " + coordSID + " " + filepath.Base(d) + " 2026-11-24T00:00:00Z work 0 - -\n"},
	} {
		inv := filepath.Join(d, "work", "scratch", "executive.md")
		old, _ := os.ReadFile(inv)
		if c.inv != "" {
			write(t, inv, c.inv, 0o644)
		}
		if out := stop(t, d, c.payload); !passes(out) {
			t.Errorf("%s: not checked: %v", c.name, out)
		}
		write(t, inv, string(old), 0o644)
	}
	stop(t, d, again)
	if out := stop(t, d, again); out["decision"] != nil || !strings.Contains(fmt.Sprint(out["systemMessage"]), "FAIL level") {
		t.Errorf("the fourth follow-up on one finding stops blocking: %v", out)
	}
	gitT(t, d, "push", "-q", "origin", "main")
	if out := stop(t, d, again); !passes(out) || exists(filepath.Join(d, "work", "scratch", ".end-check-"+coordSID)) {
		t.Errorf("a clean GREEN passes the end check: %v", out)
	}
	// F82: a passed end check is the gate's pass: no fast board on that tree.
	if out := stop(t, d, stopIn(coordSID, "last_assistant_message", green)); !passes(out) || exists(filepath.Join(d, "work", "scratch", "verify-fast.log")) {
		t.Errorf("a GREEN stop whose end check passes runs no board: %v", out)
	}
	// A missing board run names taco commit.
	write(t, filepath.Join(d, "src", "f.txt"), "f\n", 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "T U.1: f")
	gitT(t, d, "push", "-q", "origin", "main")
	if out := stop(t, d, again); !endBlocks(out, "FAIL board: no green full run on the tree as it stands in work/scratch/verify.log: close with taco commit") || boardRan(d) {
		t.Errorf("no logged run: %v", out)
	}
}

// F71: the stop gate is the one reader of a unit's last message: it finds
// the YAML after a sentence, in a tilde fence, its verdict quoted, saves it
// and logs the verdict; a message with none removes the file and logs its
// tail. It tells the unit what it can fix in a GREEN. F70: the coordinator's
// ledger beside the unit is not its porcelain; a foreign code file is named
// not its own.
func TestStopGateOneReader(t *testing.T) {
	d := coordFix(t, "")
	state := t.TempDir()
	vars := map[string]string{"XDG_STATE_HOME": state}
	yf := filepath.Join(d, "work", "scratch", "yaml-U.1.md")
	ids := "checks: OK verify run=20261124T172110Z-1-146f4d484289"
	msg := "U.1 is committed and pushed; the readiness block follows.\n~~~yaml\nverdict: \"GREEN\"\n" + ids + "\n~~~"
	if out := gate(t, "stop-gate", d, stopIn(coordSID, "last_assistant_message", msg), vars); !passes(out) {
		t.Fatalf("a clean GREEN after a sentence passes: %v", out)
	}
	recs := logRecords(t, state, d, coordSID)
	if y, _ := os.ReadFile(yf); string(y) != "verdict: GREEN\n"+ids+"\n" || len(recs) == 0 || recs[len(recs)-1]["verdict"] != "GREEN" {
		t.Errorf("the YAML saved, the verdict logged: %q %v", y, recs)
	}
	gate(t, "stop-gate", d, stopIn(coordSID, "last_assistant_message", "A question for you?", "stop_hook_active", true), vars)
	recs = logRecords(t, state, d, coordSID)
	if r, last := recs[len(recs)-1], readFileT(t, scratchOf(d, "last", "U.1")); exists(yf) || r["verdict"] != "" || last != "A question for you?" || strings.Contains(fmt.Sprint(r), "question") {
		t.Errorf("no YAML: the YAML file removed, the message saved, never logged: %v %q", r, last)
	}
	tells := func(m, want string) {
		t.Helper()
		out := stop(t, d, stopIn(coordSID, "last_assistant_message", m, "stop_hook_active", true))
		if r, _ := out["reason"].(string); out["decision"] != "block" || !strings.Contains(r, want) {
			t.Errorf("want %q: %v", want, out)
		}
	}
	tells("verdict: GREEN\nchecks: OK verify", "FAIL yaml: a GREEN cites no evidence id")
	tells("verdict: GREEN\n"+ids+"\nblocked-on: the ledger", "FAIL yaml: top-level key blocked-on: is not one of verdict, checks, resolved, findings, blocked_on, deferred, unassessed, next")
	// F82: the unit's own all-digit commit is an id; another number is none.
	head := digitSha(t, d)
	tells("verdict: GREEN\nchecks: 1234567 rows on 20261130", "FAIL yaml: a GREEN cites no evidence id")
	logRun(t, d, treeKey(d), "")
	if out := stop(t, d, stopIn(coordSID, "last_assistant_message", "verdict: GREEN\nchecks: OK verify at "+head)); !passes(out) {
		t.Errorf("a GREEN citing its all-digit commit: %v", out)
	}
	// F70: the executive's ledger line beside the unit, the unit's board on
	// the tree as it stands: its end check passes.
	write(t, filepath.Join(d, "work", "ledger.md"), "# ledger\n- a routing line\n", 0o644)
	logRun(t, d, treeKey(d), "")
	if out := stop(t, d, stopIn(coordSID, "last_assistant_message", greenYAML)); !passes(out) {
		t.Errorf("beside a dirty ledger: %v", out)
	}
	write(t, filepath.Join(d, "other.go"), "package x\n", 0o644)
	logRun(t, d, treeKey(d), "")
	tells(greenYAML, "FAIL porcelain: not yours: end with the YAML and blocked_on: naming it: other.go")
}

// A child-only unit (its Session: the child, so its session and its
// line's repo are the child's; TACO_ROOT naming the coordinating root) is
// checked as a parent unit is: its wrong subject is refused, its GREEN Stop
// beside an unpushed commit blocked.
func TestChildUnitChecked(t *testing.T) {
	d := coordFix(t, "")
	kid := withOrigin(t, spawnFixture(t, filepath.Dir(d), "kid", ""))
	setJSON(t, d, projectJSON, "children", `{"kid": "../kid"}`)
	write(t, filepath.Join(d, "work", "plans", "coord.md"), strings.Replace(coordDoc, "#### U.2", "#### C.1 Child\nTier: quick · Entry: signed off.\nSession: /implement in ../kid (main).\nWrites: c.txt\nDone: y\n- [ ] `evidence:`\n\n#### U.2", 1), 0o644)
	sidC := "41111111-2222-4333-8444-555555555555"
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	b, _ := os.ReadFile(inv)
	write(t, inv, string(b)+"C.1 t-c-1 w1:p5 "+sidC+" kid 2026-11-24T00:00:00Z work 0 - 0\n", 0o644)
	t.Setenv("TACO_ROOT", d)
	t.Setenv("HERDR_PANE_ID", "w1:p5")
	write(t, filepath.Join(kid, "c.txt"), "c\n", 0o644)
	if code, _, errOut := call(t, kid, "commit", "-m", "T X.9: wrong", "c.txt"); code != exitUsage || !strings.Contains(errOut, `is not "T C.1: …"`) {
		t.Errorf("a child-only unit's wrong subject: %d %q", code, errOut)
	}
	gitT(t, kid, "add", "c.txt")
	gitT(t, kid, "commit", "-q", "-m", "T C.1: build")
	out := gate(t, "stop-gate", kid, stopIn(sidC, "last_assistant_message", greenYAML), map[string]string{"TACO_ROOT": d})
	if r, _ := out["reason"].(string); out["decision"] != "block" || !strings.Contains(r, "fails taco exit's checks for C.1") || !strings.Contains(r, "FAIL level: ") {
		t.Errorf("a child-only unit's GREEN Stop is checked: %v", out)
	}
	if !exists(filepath.Join(d, "work", "scratch", "yaml-C.1.md")) {
		t.Error("its YAML is saved in the coordinating root")
	}
}

// --- permit: a unit's permission dialog decided at its hook ------------------

// permitFix is a coordinating root with a child kid, a doc whose U.1 block
// writes a.txt and kid's k.go, a CLAUDE.md naming a deploy command, and an
// inventory whose U.1 line holds permitSID.
const permitSID = "51111111-2222-4333-8444-555555555555"

func permitFix(t *testing.T) (root, kid string) {
	t.Helper()
	ws := t.TempDir()
	root, kid = filepath.Join(ws, "proj"), filepath.Join(ws, "kid")
	write(t, filepath.Join(root, ".claude", "settings.json"), `{"permissions": {"deny": ["Read(./.env)"]}}`, 0o644)
	write(t, filepath.Join(root, projectJSON), `{"prefix": "t", "stages": [], "children": {"kid": "../kid"}}`, 0o644)
	write(t, filepath.Join(root, "CLAUDE.md"), "# p\n\nDeploy: `make deploy`, once the board is green.\n", 0o644)
	write(t, filepath.Join(root, "work", "plans", "d.md"), "# d\n\n#### U.1 One\nTier: quick\nWrites: a.txt, ../kid (k.go); this doc §8.\nDone: x\n\n#### U.2 Two\nWrites: b.txt\n", 0o644)
	write(t, filepath.Join(kid, "k.go"), "package k\n", 0o644)
	write(t, filepath.Join(root, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/d.md base=-\nU.1 t-u-1 w1:p3 "+permitSID+" proj 2026-11-24T00:00:00Z work 0 - 0\n", 0o644)
	return realpathM(root), realpathM(kid)
}

// permitIn is a PermissionRequest as P.1 logged it; kv adds or overrides keys.
func permitIn(tool string, input map[string]any, kv ...any) string {
	m := map[string]any{"hook_event_name": "PermissionRequest", "session_id": permitSID, "permission_mode": "default",
		"cwd": "/x", "transcript_path": "/x.jsonl", "prompt_id": "p", "tool_name": tool, "tool_input": input}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// permitCall runs `taco hook permit` and returns "allow" for the client's
// allow shape, "none" for no output, and the output itself for anything else.
func permitCall(t *testing.T, root, payload string, vars map[string]string) string {
	t.Helper()
	code, out := logHook(t, "permit", root, payload, vars)
	if code != exitOK {
		t.Fatalf("exit %d", code)
	}
	if out == "" {
		return "none"
	}
	var o struct {
		H struct {
			Event    string `json:"hookEventName"`
			Decision struct {
				Behavior string `json:"behavior"`
			} `json:"decision"`
		} `json:"hookSpecificOutput"`
	}
	if json.Unmarshal([]byte(out), &o) == nil && o.H.Event == "PermissionRequest" && o.H.Decision.Behavior == "allow" {
		return "allow"
	}
	return out
}

// D3: allow only for the block's Writes:, a read-only tool inside the unit's
// repos, and the Deploy line's command; every other case, error and session
// that is not a unit gives no decision, so the dialog stays.
func TestPermit(t *testing.T) {
	root, kid := permitFix(t)
	w := func(p string) map[string]any { return map[string]any{"file_path": p, "content": "x"} }
	cases := []struct {
		name, payload, want string
	}{
		{"an in-scope Write", permitIn("Write", w(filepath.Join(root, "a.txt"))), "allow"},
		{"an in-scope relative Write", permitIn("Write", w("a.txt"), "cwd", root), "allow"},
		{"an in-scope Edit in the child", permitIn("Edit", map[string]any{"file_path": filepath.Join(kid, "k.go"), "old_string": "k", "new_string": "j"}), "allow"},
		{"the doc itself", permitIn("Edit", map[string]any{"file_path": filepath.Join(root, "work", "plans", "d.md")}), "allow"},
		{"a subagent's in-scope Write", permitIn("Write", w(filepath.Join(root, "a.txt")), "agent_id", "a4256e4f18a114336", "agent_type", "general-purpose", "permission_mode", "auto"), "allow"},
		{"a Read in the root", permitIn("Read", map[string]any{"file_path": filepath.Join(root, "CLAUDE.md")}), "allow"},
		{"a Grep in the child", permitIn("Grep", map[string]any{"pattern": "k", "path": kid}), "allow"},
		{"a Glob in the root", permitIn("Glob", map[string]any{"pattern": "**/*.md"}, "cwd", root), "allow"},
		{"a Glob from outside the repos", permitIn("Glob", map[string]any{"pattern": "**/*.md"}), "none"},
		{"the Deploy line's command", permitIn("Bash", map[string]any{"command": "make deploy"}), "allow"},

		{"an outside path", permitIn("Write", w(filepath.Join(root, "b.txt"))), "none"},
		{"an outside path in the child", permitIn("Write", w(filepath.Join(kid, "other.go"))), "none"},
		{"a path outside every repo", permitIn("Write", w("/etc/passwd")), "none"},
		{"a Write with no path", permitIn("Write", map[string]any{"content": "x"}), "none"},
		{"a Read outside the repos", permitIn("Read", map[string]any{"file_path": "/etc/passwd"}), "none"},
		{"a Read of a secret", permitIn("Read", map[string]any{"file_path": filepath.Join(root, ".env")}), "none"},
		{"a Glob escaping by its pattern", permitIn("Glob", map[string]any{"pattern": "/etc/*"}), "none"},
		{"a Grep escaping by its glob", permitIn("Grep", map[string]any{"pattern": "x", "glob": "../../**"}), "none"},
		{"another Bash", permitIn("Bash", map[string]any{"command": "make deploy && rm -rf /"}), "none"},
		{"ExitPlanMode", permitIn("ExitPlanMode", map[string]any{"plan": "p"}, "permission_mode", "plan"), "none"},
		{"an unknown tool", permitIn("WebFetch", map[string]any{"url": "https://x"}), "none"},
		{"a non-unit session", permitIn("Write", w(filepath.Join(root, "a.txt")), "session_id", "61111111-2222-4333-8444-555555555555"), "none"},
		{"a session id that is not a name", permitIn("Write", w(filepath.Join(root, "a.txt")), "session_id", "../x"), "none"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := permitCall(t, root, c.payload, nil); got != c.want {
				t.Errorf("%s, want %s", got, c.want)
			}
		})
	}
	for _, p := range []string{"", "not json", "[]", "null", "{"} {
		if got := permitCall(t, root, p, nil); got != "none" {
			t.Errorf("malformed payload %q: %s, want none", p, got)
		}
	}
}

// Each error leaves the dialog: a missing inventory, an unread block, a doc
// that cannot be read, a header with no doc, a review session.
func TestPermitErrors(t *testing.T) {
	inv := func(root string) string { return filepath.Join(root, "work", "scratch", "executive.md") }
	edit := func(t *testing.T, root, old, new string) {
		b, _ := os.ReadFile(inv(root))
		write(t, inv(root), strings.Replace(string(b), old, new, 1), 0o644)
	}
	cases := []struct {
		name string
		bad  func(t *testing.T, root string)
	}{
		{"a missing inventory", func(t *testing.T, root string) { os.Remove(inv(root)) }},
		{"an unread block", func(t *testing.T, root string) { edit(t, root, "\nU.1 ", "\nU.9 ") }},
		{"a doc that cannot be read", func(t *testing.T, root string) {
			os.Remove(filepath.Join(root, "work", "plans", "d.md"))
			os.MkdirAll(filepath.Join(root, "work", "plans", "d.md"), 0o755)
		}},
		{"a header with no doc", func(t *testing.T, root string) { edit(t, root, " doc=work/plans/d.md", "") }},
		{"a review session", func(t *testing.T, root string) { edit(t, root, "\nU.1 t-u-1 ", "\n"+reviewID+" t-architect-r1 ") }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root, _ := permitFix(t)
			in := permitIn("Write", map[string]any{"file_path": filepath.Join(root, "a.txt")})
			if got := permitCall(t, root, in, nil); got != "allow" {
				t.Fatalf("before the fault: %s, want allow", got)
			}
			c.bad(t, root)
			if got := permitCall(t, root, in, nil); got != "none" {
				t.Errorf("%s, want none", got)
			}
		})
	}
}

// The decision is logged, so the wait tells a decided request from an open
// one; a child-only unit is found through TACO_ROOT.
func TestPermitLogged(t *testing.T) {
	root, kid := permitFix(t)
	state := t.TempDir()
	vars := map[string]string{"XDG_STATE_HOME": state}
	permitCall(t, root, permitIn("Write", map[string]any{"file_path": "a.txt"}, "cwd", root), vars)
	permitCall(t, root, permitIn("Write", map[string]any{"file_path": "b.txt"}, "cwd", root), vars)
	var got []string
	for _, r := range logRecords(t, state, root, permitSID) {
		if r["hook"] == "permit" {
			got = append(got, fmt.Sprint(r["decision"], " ", r["event"], " ", r["tool"], " ", r["text"]))
		}
	}
	want := []string{"allow PermissionRequest Write a.txt is in U.1's Writes:", "pass PermissionRequest Write b.txt is not in U.1's Writes:"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("records:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	vars = map[string]string{"TACO_ROOT": root, "XDG_STATE_HOME": state}
	if got := permitCall(t, kid, permitIn("Edit", map[string]any{"file_path": filepath.Join(kid, "k.go")}), vars); got != "allow" {
		t.Errorf("a child-only unit's in-scope Edit: %s, want allow", got)
	}
}
