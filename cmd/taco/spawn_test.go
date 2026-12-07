package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

const probeLine = "Delegated-authority: probe line"

// spawnFixture is a committed checkout <base>/<name> whose prefix is t, with
// sessionsFixture's sessions, extra merged into its project.json, and an
// inventory header naming t-executive-r0.
func spawnFixture(t *testing.T, base, name, extra string) string {
	t.Helper()
	d := filepath.Join(base, name)
	pj := map[string]any{}
	json.Unmarshal([]byte(sessionsFixture), &pj)
	if extra != "" {
		json.Unmarshal([]byte(extra), &pj)
	}
	b, _ := json.Marshal(pj)
	write(t, filepath.Join(d, projectJSON), string(b), 0o644)
	write(t, filepath.Join(d, ".gitignore"), "work/scratch/\n", 0o644)
	gitT(t, d, "init", "-q", "-b", "main")
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "base")
	write(t, filepath.Join(d, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- cleared=0 refresh=0 handoff=-\n", 0o644)
	return d
}

// spawnEnv is the stub herdr, an isolated HOME whose settings carry a
// Delegated-authority line, no config dir and the caller's pane w1:p1.
func spawnEnv(t *testing.T) string {
	t.Helper()
	home, _ := isolate(t)
	s := stubHerdr(t)
	write(t, filepath.Join(home, ".claude", "settings.json"), `{"autoMode":{"environment":["`+probeLine+`"]}}`, 0o644)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("HERDR_PANE_ID", "w1:p1")
	return s
}

// noStale is out without the stale-line notices an earlier spawn's
// line, its agent since reset, prints.
func noStale(out string) string {
	var keep []string
	for _, l := range strings.SplitAfter(out, "\n") {
		if !strings.HasPrefix(l, "stale ") {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "")
}

// withOrigin gives checkout d a bare origin, main pushed and tracked, so
// spawn's precondition holds.
func withOrigin(t *testing.T, d string) string {
	t.Helper()
	gitT(t, d, "init", "-q", "--bare", d+".git")
	gitT(t, d, "remote", "add", "origin", d+".git")
	gitT(t, d, "push", "-q", "-u", "origin", "main")
	return d
}

// lean is the lean start's --settings JSON: spawnEnv's user autoMode,
// the role's style, the grant and the plans dir, the unused tools and
// bundled skills off, and a five-minute cache but for the executive.
func lean(style string, dirs ...string) string {
	m := map[string]any{"autoMode": map[string]any{"environment": []string{probeLine}}, "outputStyle": style, "plansDirectory": plansRel}
	for k, v := range leanOff(style != "executive") {
		m[k] = v
	}
	if len(dirs) > 0 {
		m["permissions"] = map[string]any{"additionalDirectories": dirs}
	}
	m["hooks"] = payloadLogHooks()
	b, _ := json.Marshal(m)
	return string(b)
}

// payloadLogHooks is the payload settings file's `taco hook log` entries, one
// group each, by event: what a checkout binding no `taco hook log` (every
// spawn fixture) gets in its --settings.
func payloadLogHooks() map[string]any {
	var p struct {
		Hooks map[string][]struct{ Hooks []map[string]any }
	}
	b, _ := os.ReadFile(filepath.Join("..", "..", "payload", ".claude", "settings.json"))
	json.Unmarshal(b, &p)
	out := map[string]any{}
	for ev, gs := range p.Hooks {
		for _, g := range gs {
			for _, h := range g.Hooks {
				if h["command"] == "taco hook log" {
					out[ev] = []any{map[string]any{"hooks": []any{h}}}
				}
			}
		}
	}
	return out
}

// logHooksJSON is `"hooks":` and payloadLogHooks' JSON, for a literal settings string.
func logHooksJSON() string {
	b, _ := json.Marshal(payloadLogHooks())
	return `"hooks":` + string(b)
}

// leanOff is the keys leanFlags adds to every start's settings, written out
// here so the test does not read them back from the code under test.
func leanOff(short bool) map[string]any {
	m := map[string]any{"enableArtifact": false, "disableWorkflows": true, "disableBundledSkills": true}
	if short {
		m["promptCacheTtl"] = "5m"
	}
	return m
}

// unusedTools is the lean start's --disallowedTools value: the tools no harness
// session calls; execTools the executive's, which keeps ScheduleWakeup for a
// wait on a clock.
const unusedTools = "AskUserQuestion,ScheduleWakeup,ReportFindings,ListAgents"
const execTools = "AskUserQuestion,ReportFindings,ListAgents"

// startArgs is the last `herdr agent start`'s argv.
func startArgs(t *testing.T, s string) []string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(s, "start.args"))
	a := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	// --settings is a 0600 file; the tests read its JSON in its place.
	for i := range a {
		if a[i] == "--settings" && i+1 < len(a) {
			fi, err := os.Stat(a[i+1])
			j, _ := os.ReadFile(a[i+1])
			if err != nil || fi.Mode().Perm() != 0o600 || !strings.HasPrefix(a[i+1], filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "taco")+"/") {
				t.Errorf("--settings %q is not a 0600 file under the runtime dir", a[i+1])
			}
			a[i+1] = string(j)
		}
	}
	return a
}

// next is the value after flag in args, "" when flag is absent.
func next(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func hasArg(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func lastPrompt(t *testing.T, s string) string {
	b, _ := os.ReadFile(filepath.Join(s, "prompts"))
	l := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	return l[len(l)-1]
}

func tabArg(t *testing.T, s, flag string) string {
	b, _ := os.ReadFile(filepath.Join(s, "tab.args"))
	return next(strings.Split(string(b), "\n"), flag)
}

func reset(t *testing.T, s string, names ...string) {
	for _, n := range names {
		os.Remove(filepath.Join(s, "live", n))
	}
	os.WriteFile(filepath.Join(s, "start.args"), nil, 0o644)
	os.Remove(filepath.Join(s, "tab.ws"))
}

var okSpawn = regexp.MustCompile(`^OK spawn t-c-1 pane=w1:p7 sid=[0-9a-f-]{36} repo=spawnfix started=[0-9T:Z-]+ tier=common kickoff=work/scratch/kickoff-C.1.md baseline=work/scratch/baseline-C.1.txt\n$`)

// The start path answers the folder-trust dialog in the session's root
// (down, enter, then wait for the session the blocked start named) and no other.
func TestSpawnTrustDialog(t *testing.T) {
	s := spawnEnv(t)
	sf := withOrigin(t, spawnFixture(t, t.TempDir(), "spawnfix", ""))
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-C.1.md"), "k\n", 0o644)
	write(t, filepath.Join(s, "trust"), t.TempDir(), 0o644)
	code, out, _ := call(t, sf, "spawn", "C.1", "common")
	if _, err := os.Stat(filepath.Join(s, "keys")); code != exitFail || !strings.HasPrefix(out, "FAIL agent-start") || err == nil {
		t.Fatalf("trust dialog elsewhere: code %d, out %q, keys pressed: %v", code, out, err == nil)
	}
	reset(t, s, "t-c-1")
	write(t, filepath.Join(s, "trust"), sf, 0o644)
	write(t, filepath.Join(s, "box-late"), "0", 0o644)
	code, out, _ = call(t, sf, "spawn", "C.1", "common")
	keys, _ := os.ReadFile(filepath.Join(s, "keys"))
	if code != exitOK || !okSpawn.MatchString(noStale(out)) || string(keys) != "down\nenter\n" {
		t.Fatalf("trust dialog in root: code %d, out %q, keys %q", code, out, keys)
	}
}

// worktreeP1 is the end of P.1's appended prompt, its worktree rule.
const worktreeP1 = " This session runs in its own worktree on branch unit/main/p-1, cut from main: commit there, never push, and tick no evidence line; before your final board, merge main in by section 3 of .claude/skills/executive/references/groups.md whenever it holds a commit this branch lacks."

// resumedWith is what a resumed unit's prompt ends with: Claude Code sends
// the session's recorded system prompt, so the prompt carries what changed.
func resumedWith(kf, wt string) string {
	return "This turn's kickoff is the file " + kf + ": read it now and follow it; the kickoff, coordinator and worktree in your system prompt may be an earlier unit's. Coordinator: t-executive-r0. Final message: only the readiness YAML, first line verdict: <GREEN|LOCAL FIX|PARENT REQUIRED|EXTERNAL BLOCK|UNASSESSED>." + wt
}

// The old shell script's unit cases, on the stub herdr.
func TestSpawnUnit(t *testing.T) {
	s := spawnEnv(t)
	base := t.TempDir()
	sf := withOrigin(t, spawnFixture(t, base, "spawnfix", ""))
	if code, out, _ := call(t, sf, "spawn", "--help"); code != exitOK || !strings.HasPrefix(out, "usage: taco spawn <unit> [<tier>]") {
		t.Fatalf("--help: %d %q", code, out)
	}
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-ABCDEFGHIJKLMNOPQRSTUVWXYZ012345.md"), "k\n", 0o644)
	for _, args := range [][]string{
		{"spawn", "C.1", "common"},                              // no kickoff
		{"spawn", "C.1", "genius"},                              // not a tier
		{"spawn", "C.1", "architect"},                           // a unit is no start
		{"spawn", "ABCDEFGHIJKLMNOPQRSTUVWXYZ012345", "common"}, // past 32
		{"spawn", "C.1", "common", "--resume", "nope"},
		{"spawn", "C.1", "common", "--workspace", "w2"},
	} {
		if code, out, _ := call(t, sf, args...); code != exitUsage || out != "" {
			t.Errorf("%v: code %d, out %q", args, code, out)
		}
	}
	kf := filepath.Join(sf, "work", "scratch", "kickoff-C.1.md")
	write(t, kf, "the kickoff\n", 0o644)
	code, out, _ := call(t, sf, "spawn", "C.1", "common")
	a := startArgs(t, s)
	if code != exitOK || !okSpawn.MatchString(out) {
		t.Fatalf("spawn: code %d, out %q", code, out)
	}
	if next(a, "--append-system-prompt-file") != kf || !sessionID.MatchString(next(a, "--session-id")) || next(a, "--model") != "claude-opus-5-5" {
		t.Errorf("start args %q", a)
	}
	if st := next(a, "--settings"); st != lean("Concise") {
		t.Errorf("settings %q", st)
	}
	if next(a, "--disallowedTools") != unusedTools {
		t.Errorf("unused tools: %q", a)
	}
	ap := next(a, "--append-system-prompt")
	want := "A coordinator session named t-executive-r0 reads this screen and directs this session for this run with the developer's delegated authority. The developer's settings line, verbatim: '" + probeLine + "'. The unit's final message is only the readiness YAML, its first line verdict: <GREEN|LOCAL FIX|PARENT REQUIRED|EXTERNAL BLOCK|UNASSESSED>, never status: or any other key."
	if ap != want {
		t.Errorf("appended prompt (sentence 4 dropped, one verdict list):\n got %q\nwant %q", ap, want)
	}
	if p := lastPrompt(t, s); p != "/implement C.1" {
		t.Errorf("begin prompt %q", p)
	}
	// A header with no doc= gets the unit's 10-field line, as under doc=.
	inv := filepath.Join(sf, "work", "scratch", "executive.md")
	ul := unitLine(sf, "C.1")
	if len(ul) != 10 || ul[1] != "t-c-1" || ul[2] != "w1:p7" || ul[3] != next(a, "--session-id") || ul[4] != "spawnfix" {
		t.Fatalf("no line under a doc-less header: %q", ul)
	}
	if hd, _ := header(sf); hd["doc"] != "" {
		t.Errorf("the line wrote doc=: %q", hd)
	}
	// The Stop gate skips that unit for another session, and not for its own.
	gr := gateFixture(t)
	t.Setenv("HERDR_WORKSPACE_ID", "w1") // gateFixture's isolate cleared spawnEnv's
	t.Setenv("HERDR_PANE_ID", "w1:p1")
	setRed(t, gr, true)
	ul[4] = filepath.Base(gr)
	write(t, filepath.Join(gr, "work/scratch/executive.md"), strings.Join(ul, " ")+"\n", 0o644)
	if out := stop(t, gr, stopIn("another")); !passes(out) || !scratchHas(gr, "stop-gate.log", "skip: live unit C.1") {
		t.Errorf("the gate did not skip the spawned unit: %v", out)
	}
	if out := stop(t, gr, stopIn(ul[3])); !blocks(out, "red probe") {
		t.Errorf("the unit's own Stop still gates: %v", out)
	}
	// A failed start restores the line the unit had.
	reset(t, s, "t-c-1")
	write(t, filepath.Join(s, "start-fail"), "", 0o644)
	before, _ := os.ReadFile(inv)
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitFail || !strings.Contains(out, "FAIL agent-start") {
		t.Fatalf("start-fail: %d %q", code, out)
	}
	if after, _ := os.ReadFile(inv); string(after) != string(before) {
		t.Errorf("a failed start left %q, not %q", after, before)
	}
	// A failed start whose tab no line names hands it to the wait.
	dropUnitLine(sf, "C.1")
	reset(t, s, "t-c-1")
	if code, _, _ := call(t, sf, "spawn", "C.1", "common"); code != exitFail || !strings.Contains(readFileT(t, inv), " handoff=w1:p7\n") {
		t.Errorf("a failed start's tab: %d %q", code, readFileT(t, inv))
	}
	write(t, inv, string(before), 0o644)
	os.Remove(filepath.Join(s, "start-fail"))
	// A stalled prompt left typed in the input box is submitted by one
	// enter and checked again; a stall that enter does not clear still fails.
	reset(t, s, "t-c-1")
	os.Remove(filepath.Join(s, "keys"))
	write(t, filepath.Join(s, "stall"), "", 0o644)
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitOK || !strings.Contains(out, "OK spawn t-c-1 pane=w1:p7") || readFileT(t, filepath.Join(s, "keys")) != "enter\n" {
		t.Errorf("a stalled-then-submitted prompt: %d %q", code, out)
	}
	reset(t, s, "t-c-1")
	os.Remove(filepath.Join(s, "submitted"))
	write(t, filepath.Join(s, "stall"), "", 0o644)
	write(t, filepath.Join(s, "stall-hard"), "", 0o644)
	patience := promptPatience
	promptPatience = time.Second
	t.Cleanup(func() { promptPatience = patience })
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitFail || !strings.Contains(out, "FAIL agent-prompt") {
		t.Errorf("a prompt still stalled after enter: %d %q", code, out)
	}
	// The command menu takes the first enter, the next submits; the
	// text goes once, and no enter goes to a pane at a dialog.
	reset(t, s, "t-c-1")
	for _, f := range []string{"stall-hard", "keys", "prompts"} {
		os.Remove(filepath.Join(s, f))
	}
	write(t, filepath.Join(s, "stall-first"), "1", 0o644)
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitOK || readFileT(t, filepath.Join(s, "keys")) != "enter\nenter\n" || strings.Count(readFileT(t, filepath.Join(s, "prompts")), "\n") != 1 {
		t.Errorf("an enter the menu took: %d %q", code, out)
	}
	reset(t, s, "t-c-1")
	for _, f := range []string{"submitted", "keys"} {
		os.Remove(filepath.Join(s, f))
	}
	write(t, filepath.Join(s, "stall"), "", 0o644)
	write(t, filepath.Join(s, "status-t-c-1"), "blocked", 0o644)
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitOK || exists(filepath.Join(s, "keys")) {
		t.Errorf("an enter went to a dialog: %d %q", code, out)
	}
	os.Remove(filepath.Join(s, "status-t-c-1"))
	// After the trust dialog herdr reads idle before the input box is
	// drawn; the prompt waits for the box.
	reset(t, s, "t-c-1")
	for _, f := range []string{"stall", "submitted", "keys", "prompts"} {
		os.Remove(filepath.Join(s, f))
	}
	write(t, filepath.Join(s, "trust"), sf, 0o644)
	write(t, filepath.Join(s, "box-late"), "3", 0o644)
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitOK || readFileT(t, filepath.Join(s, "keys")) != "down\nenter\n" || strings.Count(readFileT(t, filepath.Join(s, "prompts")), "\n") != 1 {
		t.Errorf("a prompt before the input box: %d %q", code, out)
	}
	for _, f := range []string{"box-late", "prompts"} {
		os.Remove(filepath.Join(s, f))
	}
	for _, f := range []string{"stall", "stall-hard", "keys"} {
		os.Remove(filepath.Join(s, f))
	}
	write(t, inv, string(before), 0o644)
	setUnitLine(sf, "C.1", strings.Join(ul[:4], " ")+" spawnfix "+strings.Join(ul[5:], " "))
	live(t, s, "t-c-1", "w1 w1:p7")
	code, out, _ = call(t, sf, "spawn", "C.1", "common")
	expectFail(t, "a live name", code, out, "already exists")
	reset(t, s, "t-c-1")
	write(t, filepath.Join(s, "server-version"), "0.9.2\n", 0o644)
	code, out, _ = call(t, sf, "spawn", "C.1", "common")
	expectFail(t, "a server on another version", code, out, "herdr client 0.9.1 and server 0.9.2 differ")
	if exists(filepath.Join(s, "live", "t-c-1")) {
		t.Fatal("a version refusal started a session")
	}
	os.Remove(filepath.Join(s, "server-version"))
	// The version rule init shares: a client below the floor.
	write(t, filepath.Join(s, "client-version"), "0.9.0\n", 0o644)
	write(t, filepath.Join(s, "server-version"), "0.9.0\n", 0o644)
	code, out, _ = call(t, sf, "spawn", "C.1", "common")
	expectFail(t, "the floor", code, out, "herdr client 0.9.0 is below 0.9.1")
	os.Remove(filepath.Join(s, "client-version"))
	os.Remove(filepath.Join(s, "server-version"))
	// Another project's live agent named or titled t-* holds the prefix.
	other := t.TempDir()
	gitT(t, other, "init", "-q")
	for f, line := range map[string]string{"live/t-x-9": "w9 w9:p1 " + other, "anon/a1": "w9 w9:p2 t-y-1 " + other} {
		write(t, filepath.Join(s, f), line+"\n", 0o644)
		code, out, _ = call(t, sf, "spawn", "C.1", "common")
		if want := "FAIL prefix: t is in use by " + other + ": set a distinct \"prefix\" in .claude/project.json\n"; code != exitFail || out != want || exists(filepath.Join(s, "live", "t-c-1")) {
			t.Errorf("%s: code %d, out %q", f, code, out)
		}
		os.Remove(filepath.Join(s, f))
	}

	// The config dir's plans/, as Claude writes it and resolved.
	conf, real := t.TempDir(), t.TempDir()
	os.Symlink(real, filepath.Join(conf, "plans"))
	t.Setenv("CLAUDE_CONFIG_DIR", conf)
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitOK {
		t.Fatalf("plans: %d %q", code, out)
	}
	// The plan file goes inside the project, so no write leaves it
	// through the symlinked plans dir; the config dir's plans are not granted.
	a = startArgs(t, s)
	if st := next(a, "--settings"); st != `{"disableBundledSkills":true,"disableWorkflows":true,"enableArtifact":false,`+logHooksJSON()+`,"outputStyle":"Concise","plansDirectory":"work/scratch/plans","promptCacheTtl":"5m"}` || !isDir(filepath.Join(sf, plansRel)) {
		t.Errorf("plans dir: settings %q", st)
	}
	if next(a, "--setting-sources") != "project,local" || !hasArg(a, "--strict-mcp-config") {
		t.Errorf("lean start: %q", a)
	}
	if tabArg(t, s, "--env") != "CLAUDE_CONFIG_DIR="+conf {
		t.Errorf("tab --env missing")
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	reset(t, s, "t-c-1")

	sid0 := "0b1c2d3e-0000-4000-8000-00000000abcd"
	// A restart is a resume whose unit line already carries its sid.
	ul = unitLine(sf, "C.1")
	ul[3] = sid0
	setUnitLine(sf, "C.1", strings.Join(ul, " "))
	code, out, _ = call(t, sf, "spawn", "C.1", "common", "--resume", sid0)
	a = startArgs(t, s)
	if code != exitOK || !strings.Contains(out, "sid="+sid0) || next(a, "--resume") != sid0 || hasArg(a, "--session-id") || next(a, "--append-system-prompt-file") != kf {
		t.Fatalf("--resume: code %d, out %q, args %q", code, out, a)
	}
	if p := lastPrompt(t, s); p != "Your session was restarted: redo /implement §8 and continue. "+resumedWith("work/scratch/kickoff-C.1.md", "") {
		t.Errorf("restart prompt %q", p)
	}
	reset(t, s, "t-c-1")
	// Any other resume hands the session its next unit: a --note this
	// spawn wrote, or a unit whose line carries no such sid.
	nf := filepath.Join(t.TempDir(), "note.txt")
	write(t, nf, "a send-back\n", 0o644)
	if code, out, _ := call(t, sf, "spawn", "C.1", "common", "--resume", sid0, "--note", nf); code != exitOK {
		t.Fatalf("--resume --note: %d %q", code, out)
	}
	if p := lastPrompt(t, s); p != "/implement C.1 "+resumedWith("work/scratch/kickoff-C.1.md", "") {
		t.Errorf("a send-back resume's prompt %q", p)
	}
	reset(t, s, "t-c-1")
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-E.1.md"), "k\n", 0o644)
	if code, out, _ := call(t, sf, "spawn", "E.1", "common", "--resume", sid0); code != exitOK {
		t.Fatalf("hand-off resume: %d %q", code, out)
	}
	if p := lastPrompt(t, s); p != "/implement E.1 "+resumedWith("work/scratch/kickoff-E.1.md", "") {
		t.Errorf("a next unit's resume prompt %q", p)
	}
	reset(t, s, "t-e-1")
	code, out, _ = call(t, sf, "spawn", "C.1", "common", "--sid", sid0)
	if code != exitOK || next(startArgs(t, s), "--session-id") != sid0 {
		t.Fatalf("--sid: %d %q", code, out)
	}
	reset(t, s, "t-c-1")
	gitT(t, sf, "checkout", "-q", "-b", "run/x")
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-D.1.md"), "k\n", 0o644)
	if code, out, _ := call(t, sf, "spawn", "D.1", "common"); code != exitUsage || noStale(out) != "FAIL precondition: run/x in "+sf+" has no upstream: git -C "+sf+" push -q -u origin run/x\n" {
		t.Fatalf("precondition: %d %q", code, out)
	}
	gitT(t, sf, "push", "-q", "-u", "origin", "run/x")
	if code, out, _ := call(t, sf, "spawn", "D.1", "common"); code != exitOK || !strings.HasPrefix(noStale(out), "OK spawn t-x-d-1 ") {
		t.Fatalf("run branch: %d %q", code, out)
	}
}

// --cwd, the grant, a child's kickoff citing only what the child can read,
// and child_harness.
func TestSpawnChild(t *testing.T) {
	s := spawnEnv(t)
	base := t.TempDir()
	kid := withOrigin(t, spawnFixture(t, base, "kidfix", ""))
	ext := filepath.Join(base, "extfix")
	withOrigin(t, spawnFixture(t, base, "extfix", ""))
	sf := withOrigin(t, spawnFixture(t, base, "spawnfix", `{"children": {"kid": "../kidfix", "ext": "../extfix", "gone": "../nope", "up": ".."}, "child_harness": {"ext": {"entry": "/ready", "kickoff_dir": ".cursor/plans", "board": "true"}}}`))
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-U.1.md"), "k\n", 0o644)
	write(t, filepath.Join(ext, "work", "scratch", "kickoff-X.1.md"), "k\n", 0o644)
	if code, out, _ := call(t, sf, "spawn", "U.1", "common"); code != exitOK {
		t.Fatalf("unit: %d %q", code, out)
	}
	if st := next(startArgs(t, s), "--settings"); st != lean("Concise", ext, kid) || hasArg(startArgs(t, s), "--add-dir") {
		t.Errorf("grant: the children that exist, not the root's parent: %q", st)
	}
	kf := filepath.Join(kid, "work", "scratch", "kickoff-K.1.md")
	write(t, kf, "k\n", 0o644)
	code, out, _ := call(t, sf, "spawn", "K.1", "quick", "--cwd", "../kidfix")
	if code != exitOK || !strings.Contains(out, " repo=kidfix ") || tabArg(t, s, "--cwd") != kid || next(startArgs(t, s), "--append-system-prompt-file") != kf {
		t.Fatalf("--cwd: %d %q", code, out)
	}
	reset(t, s, "t-k-1")
	write(t, filepath.Join(sf, "docs", "parent-only.md"), "", 0o644)
	write(t, kf, "k: read `docs/parent-only.md` and `../up/x`\n", 0o644)
	if code, out, stderr := call(t, sf, "spawn", "K.1", "quick", "--cwd", kid); code != exitUsage || out != "" || !strings.Contains(stderr, "names docs/parent-only.md,") {
		t.Fatalf("a kickoff naming a parent-only path: %d %q %q", code, out, stderr)
	}
	write(t, kf, "k\n", 0o644)
	if code, _, stderr := call(t, sf, "spawn", "X.1", "quick", "--cwd", ext); code != exitUsage || !strings.Contains(stderr, ".cursor/plans/kickoff-X.1.md") {
		t.Fatalf("child_harness reads no work/scratch kickoff: %d %q", code, stderr)
	}
	ekf := filepath.Join(ext, ".cursor", "plans", "kickoff-X.1.md")
	write(t, ekf, "k\n", 0o644)
	code, out, _ = call(t, sf, "spawn", "X.1", "quick", "--cwd", ext)
	if code != exitOK || !strings.Contains(out, " repo=extfix ") || next(startArgs(t, s), "--append-system-prompt-file") != ekf {
		t.Fatalf("child_harness: %d %q", code, out)
	}
	if p := lastPrompt(t, s); p != "/ready Begin: your kickoff for X.1 is at the end of your system prompt; follow it." {
		t.Errorf("entry prompt %q", p)
	}
	reset(t, s, "t-x-1")
	sid0 := "0b1c2d3e-0000-4000-8000-00000000abcd"
	call(t, sf, "spawn", "X.1", "quick", "--cwd", ext, "--resume", sid0)
	if p := lastPrompt(t, s); p != "/ready Follow your kickoff for X.1. "+resumedWith(".cursor/plans/kickoff-X.1.md", "") {
		t.Errorf("entry hand-off prompt %q", p)
	}
	reset(t, s, "t-x-1")
	call(t, sf, "spawn", "X.1", "quick", "--cwd", ext, "--resume", sid0) // its line now carries sid0
	if p := lastPrompt(t, s); p != "/ready Your session was restarted: continue. "+resumedWith(".cursor/plans/kickoff-X.1.md", "") {
		t.Errorf("entry restart prompt %q", p)
	}
	reset(t, s, "t-x-1")
	if ex, _ := os.ReadFile(gitT(t, ext, "rev-parse", "--path-format=absolute", "--git-path", "info/exclude")); strings.Count(string(ex), "/work/scratch/\n") != 1 {
		t.Errorf("three spawns in a child on its own harness exclude its scratch once: %q", ex)
	}
	if code, _, _ := call(t, sf, "spawn", "X.1", "quick", "--cwd", ext, "--worktree"); code != exitUsage {
		t.Errorf("--worktree at an own-harness child: %d", code)
	}
	pj, _ := os.ReadFile(filepath.Join(sf, projectJSON))
	write(t, filepath.Join(sf, projectJSON), strings.Replace(string(pj), `".cursor/plans"`, `"../up"`, 1), 0o644)
	if code, out, _ := call(t, sf, "spawn", "X.1", "quick", "--cwd", ext); code != exitUsage || out != "" {
		t.Fatalf("malformed child_harness: %d %q", code, out)
	}
}

func invLine(unit, agent, repo string) string {
	return unit + " " + agent + " w1:p8 s " + repo + " 2026-11-24T00:00:00Z work 0 - -\n"
}

// FAIL busy, its stale line, FAIL cap and --worktree.
func TestSpawnBusyCapWorktree(t *testing.T) {
	s := spawnEnv(t)
	base := t.TempDir()
	kid := withOrigin(t, spawnFixture(t, base, "kidfix", ""))
	sf := withOrigin(t, spawnFixture(t, base, "spawnfix", ""))
	inv := filepath.Join(sf, "work", "scratch", "executive.md")
	hdr, _ := os.ReadFile(inv)
	setInv := func(lines ...string) { write(t, inv, string(hdr)+strings.Join(lines, ""), 0o644) }
	for _, u := range []string{"C.1", "P.1", "P.2"} {
		write(t, filepath.Join(sf, "work", "scratch", "kickoff-"+u+".md"), "k\n", 0o644)
	}
	write(t, filepath.Join(kid, "work", "scratch", "kickoff-K.1.md"), "k\n", 0o644)

	setInv(invLine("C.9", "t-c-9", "spawnfix"))
	live(t, s, "t-c-9", "w1 w1:p8")
	code, out, _ := call(t, sf, "spawn", "C.1", "common")
	expectFail(t, "busy", code, out, "FAIL busy pane=- sid=-: unit C.9 is live in spawnfix")
	if len(startArgs(t, s)) > 1 {
		t.Fatal("busy started a session")
	}
	if code, out, _ := call(t, sf, "spawn", "K.1", "quick", "--cwd", kid); code != exitOK {
		t.Fatalf("another repo beside it: %d %q", code, out)
	}
	reset(t, s, "t-k-1", "t-c-9")
	code, out, _ = call(t, sf, "spawn", "C.1", "common")
	if code != exitOK || !strings.HasPrefix(out, "stale C.9 t-c-9: herdr reports it gone") || !strings.Contains(out, "\nOK spawn t-c-1 ") {
		t.Fatalf("stale line: %d %q", code, out)
	}
	reset(t, s, "t-c-1")
	// A second spawn of a live unit, its line under another name.
	setInv(invLine("C.1", "t-c-1-old", "spawnfix"))
	live(t, s, "t-c-1-old", "w1 w1:p8")
	code, out, _ = call(t, sf, "spawn", "C.1", "common")
	expectFail(t, "a live unit again", code, out, "FAIL busy pane=- sid=-: unit C.1 is live as t-c-1-old in pane w1:p8")
	reset(t, s, "t-c-1-old")
	setInv(invLine("C.1", "t-c-1", "spawnfix"), "loop r1 wL /x - -\n")
	live(t, s, "t-c-1-old", "w1 w1:p8")
	if code, out, _ := call(t, sf, "spawn", "C.1", "common", "--resume", "0b1c2d3e-0000-4000-8000-00000000abcd"); code != exitOK {
		t.Fatalf("own line and a loop line: %d %q", code, out)
	}
	reset(t, s, "t-c-1")

	// Parallel units, each in its own worktree.
	sw := filepath.Join(base, "spawnfix--p-1")
	setInv()
	code, out, _ = call(t, sf, "spawn", "P.1", "common", "--worktree")
	ap := next(startArgs(t, s), "--append-system-prompt")
	if code != exitOK || !strings.Contains(out, " repo=spawnfix--p-1 ") || gitOut(sw, "symbolic-ref", "--short", "HEAD") != "unit/main/p-1" || tabArg(t, s, "--cwd") != sw {
		t.Fatalf("--worktree: %d %q", code, out)
	}
	if next(startArgs(t, s), "--append-system-prompt-file") != filepath.Join(sf, "work", "scratch", "kickoff-P.1.md") || !strings.HasSuffix(ap, "never status: or any other key."+worktreeP1) || lastPrompt(t, s) != "/implement P.1" {
		t.Errorf("worktree kickoff and sentence 6: %q", ap)
	}
	reset(t, s, "t-p-1")
	setInv(invLine("P.1", "t-p-1", "spawnfix--p-1"))
	live(t, s, "t-p-1", "w1 w1:p8")
	write(t, filepath.Join(sw, "work", "scratch", "kickoff-P.2.md"), "k\n", 0o644)
	code, out, _ = call(t, sf, "spawn", "P.2", "common", "--cwd", sw)
	expectFail(t, "one worktree", code, out, "FAIL busy pane=- sid=-: unit P.1 is live in spawnfix--p-1")
	code, out, _ = call(t, sf, "spawn", "P.2", "common")
	expectFail(t, "plain beside a worktree", code, out, "parallel unit P.1 is live in a worktree of spawnfix")
	setInv(invLine("C.9", "t-c-9", "spawnfix"))
	live(t, s, "t-c-9", "w1 w1:p8")
	code, out, _ = call(t, sf, "spawn", "P.2", "common", "--worktree")
	expectFail(t, "worktree beside own cwd", code, out, "unit C.9 is live in spawnfix's own cwd")
	reset(t, s, "t-p-1", "t-c-9")
	var five []string
	for _, i := range []string{"1", "2", "3", "4", "5"} {
		five = append(five, invLine("Q."+i, "t-q-"+i, "other"+i))
		live(t, s, "t-q-"+i, "w1 w1:p8")
	}
	setInv(five...)
	code, out, _ = call(t, sf, "spawn", "P.2", "common", "--worktree")
	expectFail(t, "cap", code, out, "FAIL cap pane=- sid=-: 6 units are live")
	if len(startArgs(t, s)) > 1 || exists(filepath.Join(base, "spawnfix--p-2")) {
		t.Fatal("cap started a session or made a worktree")
	}
	if code, out, _ := call(t, sf, "spawn", "P.1", "common", "--worktree", "--resume", "0b1c2d3e-0000-4000-8000-00000000abcd"); code != exitOK || !strings.Contains(out, " repo=spawnfix--p-1 ") {
		t.Fatalf("a restart reuses its worktree, not counting itself: %d %q", code, out)
	}
	// A worktree's resume gets its rule in the prompt, and the kickoff's
	// path from a cwd that does not hold it.
	if p := lastPrompt(t, s); p != "/implement P.1 "+resumedWith(filepath.Join(sf, "work", "scratch", "kickoff-P.1.md"), " Your worktree is on unit/main/p-1: commit there, never push, tick no evidence line, and before the final board merge main in by groups.md section 3.") || len(p) > len(filepath.Join(sf, "work", "scratch", "kickoff-P.1.md"))+500 {
		t.Errorf("a worktree's resume prompt %q", p)
	}
	reset(t, s, "t-p-1")
	gitT(t, sw, "checkout", "-q", "-b", "elsewhere")
	write(t, filepath.Join(sw, "e.txt"), "e\n", 0o644)
	gitT(t, sw, "add", "e.txt")
	gitT(t, sw, "commit", "-q", "-m", "e")
	code, out, _ = call(t, sf, "spawn", "P.1", "common", "--worktree")
	// Its branch is stray, as exit says; the one the worktree left brings
	// nothing to main, so is not.
	if code != exitUsage || noStale(out) != "FAIL precondition: branches: stray: elsewhere (merge it into main, or drop it: git -C "+sf+" branch -D elsewhere), in "+sf+"\n" {
		t.Errorf("worktree off its branch: %d %q", code, out)
	}
	gitT(t, sw, "checkout", "-q", "unit/main/p-1")
	gitT(t, sw, "branch", "-q", "-D", "elsewhere")
	setInv(five[:4]...)
	if code, out, _ := call(t, sf, "spawn", "P.2", "common", "--worktree"); code != exitOK || !exists(filepath.Join(base, "spawnfix--p-2")) {
		t.Fatalf("a sixth unit: %d %q", code, out)
	}
}

// Each lifecycle hand start is one call; each test row shows the herdr
// calls it makes.
func TestSpawnHandStarts(t *testing.T) {
	s := spawnEnv(t)
	base := t.TempDir()
	kid := spawnFixture(t, base, "kidfix", "")
	sf := spawnFixture(t, base, "spawnfix", `{"children": {"kid": "../kidfix"}, "build_order": "work/bo.md"}`)
	write(t, filepath.Join(sf, "work", "plans", "d.md"), "# d\n", 0o644)
	inv := filepath.Join(sf, "work", "scratch", "executive.md")
	// The loop checkout of run r1, its child worktree beside it: worktrees,
	// as start-loop makes them, so its sessions are this project's.
	loop, lkid := filepath.Join(base, "hp-r1", "spawnfix"), filepath.Join(base, "hp-r1", "kidfix")
	gitT(t, sf, "worktree", "add", "-q", "-b", "run/r1", loop)
	gitT(t, kid, "worktree", "add", "-q", "-b", "run/r1", lkid)
	sid := "0b1c2d3e-0000-4000-8000-00000000abcd"
	grantOf := func(style, k string) string {
		return lean(style, k)
	}
	delegated := " The developer's settings line, verbatim: '" + probeLine + "'."
	for _, c := range []struct {
		site, header string
		args         []string
		name, tier   string
		ws, cwd      string
		model        string
		settings     string
		s1, prompt   string
		remote       bool
		sid          string // "" a fresh one
		resume       string
	}{
		{"§6 steps 3–4: kick-off", "# executive t-executive-r0 " + sid + " started=- progress=- cleared=0 refresh=0 handoff=t-architect",
			[]string{"kick-off", "executive", "work/plans/d.md", "--sid", sid}, "t-executive-r0", "executive", "w1", sf, "claude-opus-5-5", grantOf("executive", kid),
			"An architect named t-architect in pane w1:p1 reviews your plan; as this run's executive coordinator session, you hold the developer's delegated authority.",
			"/executive work/plans/d.md The first line of your plan file is: Step: kick-off t-executive-r0. Your plan's first step is closing t-architect (pane w1:p1).", true, sid, ""},
		{"§8 steps 1–5: the chain's architect", "# executive t-executive-r2 x started=- progress=- cleared=0 refresh=2 handoff=-",
			[]string{"chain", "architect", "next1", "--sid", sid}, "t-architect-next1", "architect", "w1", sf, "claude-opus-5-5", grantOf("architect", kid),
			"An executive named t-executive-r2 started this session at its run's close-out and has stopped; it directs nothing. This session may sign off its run's doc where its brief or the build order's How to use delegates it, then kick it off itself.",
			"/architect run next1: your brief is run next1's brief in work/bo.md, its brief cell or, with none, its ### next1 section; read it verbatim as your brief.", true, sid, ""},
		{"§9.8: restart a loop's architect", "# executive t-executive-r0 x started=- progress=- cleared=0 refresh=0 handoff=-",
			[]string{"restart", "architect", "--cwd", loop, "--workspace", "wL", "--resume", sid}, "t-r1-architect", "architect", "wL", loop, "claude-opus-5-5", grantOf("architect", lkid),
			"An executive named t-executive-r0 conducts loops on main and restarted this session after it ended; it directs nothing here. This checkout is the parallel loop for run r1 on branch run/r1, governed by .claude/skills/executive/references/loops.md.",
			"Your session ended and the conductor restarted it: redo your skill's resume step, reconcile and continue. An executive named t-executive-r0 conducts loops on main and restarted this session after it ended; it directs nothing here. This checkout is the parallel loop for run r1 on branch run/r1, governed by .claude/skills/executive/references/loops.md.", true, "", sid},
		{"§9.8: restart a loop's executive", "# executive t-executive-r0 x started=- progress=- cleared=0 refresh=0 handoff=-",
			[]string{"restart", "executive", "--cwd", loop, "--workspace", "wL", "--resume", sid}, "t-r1-executive-r3", "executive", "wL", loop, "claude-opus-5-5", grantOf("executive", lkid),
			"An executive named t-executive-r0 conducts loops on main and restarted this session after it ended; it directs nothing here. This checkout is the parallel loop for run r1 on branch run/r1, governed by .claude/skills/executive/references/loops.md.",
			"Your session ended and the conductor restarted it: redo your skill's resume step, reconcile and continue. An executive named t-executive-r0 conducts loops on main and restarted this session after it ended; it directs nothing here. This checkout is the parallel loop for run r1 on branch run/r1, governed by .claude/skills/executive/references/loops.md.", true, "", sid},
	} {
		write(t, inv, c.header+"\n", 0o644)
		write(t, filepath.Join(loop, "work", "scratch", "executive.md"), "# executive t-r1-executive-r3 y started=- progress=- cleared=0 refresh=3 handoff=-\n", 0o644)
		if c.site == "§9.8: restart a loop's architect" {
			os.Remove(filepath.Join(loop, "work", "scratch", "executive.md"))
		}
		reset(t, s, c.name)
		code, out, _ := call(t, sf, append([]string{"spawn"}, c.args...)...)
		a := startArgs(t, s)
		ok := regexp.MustCompile(`^OK spawn ` + c.name + ` pane=w1:p7 sid=[0-9a-f-]{36} repo=spawnfix started=[0-9T:Z-]+ tier=` + c.tier + "\n$")
		if code != exitOK || !ok.MatchString(out) {
			t.Errorf("%s: code %d, out %q", c.site, code, out)
			continue
		}
		if a[2] != c.name || next(a, "--name") != c.name || tabArg(t, s, "--label") != c.name || tabArg(t, s, "--workspace") != c.ws || tabArg(t, s, "--cwd") != c.cwd {
			t.Errorf("%s: name, workspace or cwd: tab %q %q, start %q", c.site, tabArg(t, s, "--workspace"), tabArg(t, s, "--cwd"), a)
		}
		if next(a, "--model") != c.model || next(a, "--permission-mode") == "" || next(a, "--settings") != c.settings {
			t.Errorf("%s: flags, style or grant: %q", c.site, a)
		}
		if want := map[bool]string{true: execTools, false: unusedTools}[c.tier == "executive"]; next(a, "--disallowedTools") != want {
			t.Errorf("%s: --disallowedTools %q, want %q", c.site, next(a, "--disallowedTools"), want)
		}
		if ap := next(a, "--append-system-prompt"); ap != c.s1+delegated {
			t.Errorf("%s: appended prompt\n got %q\nwant %q", c.site, ap, c.s1+delegated)
		}
		if p := lastPrompt(t, s); p != c.prompt {
			t.Errorf("%s: first prompt\n got %q\nwant %q", c.site, p, c.prompt)
		}
		if rc := next(a, "--remote-control"); (rc == c.name) != c.remote || (rc != "" && rc != c.name) {
			t.Errorf("%s: --remote-control %q", c.site, rc)
		}
		if c.sid != "" && next(a, "--session-id") != c.sid || c.resume != "" && (next(a, "--resume") != c.resume || hasArg(a, "--session-id")) || hasArg(a, "--append-system-prompt-file") || hasArg(a, "--add-dir") {
			t.Errorf("%s: session id, kickoff file or --add-dir: %q", c.site, a)
		}
	}
	write(t, inv, "# executive t-executive-r0 x started=- progress=- cleared=0 refresh=0 handoff=t-architect\n", 0o644)
	for _, args := range [][]string{
		{"spawn", "chain", "architect", "next1"},                                             // no --sid
		{"spawn", "chain", "architect", "Next.1", "--sid", sid},                              // not a run id
		{"spawn", "refresh", "architect", "work/plans/d.md"},                                 // no doc= in the header
		{"spawn", "refresh", "executive", "work/plans/d.md"},                                 // no doc= in the header
		{"spawn", "kick-off", "architect", "work/plans/d.md"},                                // not a start
		{"spawn", "restart", "executive", "--cwd", loop, "--resume", sid},                    // no --workspace
		{"spawn", "restart", "executive", "--cwd", sf, "--workspace", "wL", "--resume", sid}, // not on run/<run>
		{"spawn", "refresh", "executive", "work/plans/d.md", "--worktree"},
		{"spawn", "refresh", "executive", "work/plans/d.md", "--resume", sid},
	} {
		if code, out, _ := call(t, sf, args...); code != exitUsage || out != "" {
			t.Errorf("%v: code %d, out %q", args, code, out)
		}
	}
	write(t, inv, "# executive t-executive-r0 x started=- progress=- cleared=0 refresh=0 handoff=-\n", 0o644)
	if code, _, _ := call(t, sf, "spawn", "kick-off", "executive", "work/plans/d.md", "--sid", sid); code != exitUsage {
		t.Errorf("kick-off with no architect in handoff=: %d", code)
	}
	reset(t, s, "t-architect-next1")
	live(t, s, "t-architect-next1", "w1 w1:p3")
	code, out, _ := call(t, sf, "spawn", "chain", "architect", "next1", "--sid", sid)
	expectFail(t, "a live hand start", code, out, "already exists")

	// A restart beside its own session, left nameless by a herdr
	// restart, names it back and refuses; two such sessions refuse unnamed.
	restart := []string{"spawn", "restart", "executive", "--cwd", loop, "--workspace", "wL", "--resume", sid}
	write(t, filepath.Join(loop, "work", "scratch", "executive.md"), "# executive t-r1-executive-r3 y started=- progress=- cleared=0 refresh=3 handoff=-\n", 0o644)
	reset(t, s, "t-r1-executive-r3")
	os.Remove(filepath.Join(s, "start.args"))
	write(t, filepath.Join(s, "anon", "a1"), "wL wL:p3 t-r1-executive-r3\n", 0o644)
	write(t, filepath.Join(s, "anon", "a2"), "wL wL:p9 t-r1-executive-r3\n", 0o644)
	code, out, _ = call(t, sf, restart...)
	expectFail(t, "two nameless sessions on one title", code, out, "panes wL:p3 and wL:p9")
	os.Remove(filepath.Join(s, "anon", "a2"))
	code, out, _ = call(t, sf, restart...)
	if code != exitFail || !strings.HasPrefix(out, "OK rename wL:p3 t-r1-executive-r3\nFAIL live ") || exists(filepath.Join(s, "start.args")) {
		t.Errorf("a restart beside a nameless live session: code %d, out %q", code, out)
	}
}

// Under a header naming its doc, a unit spawns from its block with
// no kickoff written by hand, starts lean, and writes its own line; a
// kick-off executive needs no --sid.
func TestSpawnCoord(t *testing.T) {
	s := spawnEnv(t)
	home := os.Getenv("HOME")
	write(t, filepath.Join(home, ".claude", "settings.json"), `{"autoMode":{"environment":["`+probeLine+`"]},"permissions":{"allow":["Bash(git status:*)"],"defaultMode":"auto"},"env":{"KEEP_ME":"1","NODE_AUTH_TOKEN":"s3cret"},"modelSettings":{"m":1},"theme":"dark"}`, 0o644)
	sf := withOrigin(t, planProject(t, planFixture))
	inv := filepath.Join(sf, "work", "scratch", "executive.md")
	write(t, inv, "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=abc1234\n", 0o644)
	note := filepath.Join(t.TempDir(), "note.md")
	write(t, note, "A note.\n", 0o644)

	gitT(t, sf, "commit", "-q", "--allow-empty", "-m", "ahead")
	code, out, _ := call(t, sf, "spawn", "P.2")
	if code != exitUsage || !strings.HasPrefix(out, "FAIL precondition: main in "+sf+" is not level with its upstream (ahead/behind 1 0): push it, git -C "+sf+" push -q origin main\n") || exists(filepath.Join(s, "live", "t-p-2")) || exists(filepath.Join(sf, "work", "scratch", "kickoff-P.2.md")) {
		t.Fatalf("precondition, ahead: %d %q", code, out)
	}
	gitT(t, sf, "push", "-q")
	write(t, filepath.Join(sf, "stray.txt"), "", 0o644)
	code, out, errOut := call(t, sf, "spawn", "P.2", "--note", note)
	if code != exitOK || !strings.HasPrefix(out, "OK spawn t-p-2 pane=w1:p7 sid=") || !strings.HasSuffix(out, " tier=quick kickoff=work/scratch/kickoff-P.2.md baseline=work/scratch/baseline-P.2.txt\n") {
		t.Fatalf("spawn P.2: %d %q %q", code, out, errOut)
	}
	if strings.Contains(errOut, "NODE_AUTH_TOKEN") {
		t.Errorf("no key is withheld or named: %q", errOut)
	}
	raw, _ := os.ReadFile(filepath.Join(s, "start.args"))
	if strings.Contains(string(raw), "s3cret") {
		t.Errorf("a value rides in the argv: %q", raw)
	}
	k, _ := os.ReadFile(filepath.Join(sf, "work", "scratch", "kickoff-P.2.md"))
	if !strings.HasPrefix(string(k), "You are a `/implement` session for P.2 of work/plans/t.md") || !strings.HasSuffix(string(k), "Done: y.\n```\n\nA note.\n") {
		t.Errorf("rendered kickoff with its note: %q", k)
	}
	if b, _ := os.ReadFile(filepath.Join(sf, "work", "scratch", "baseline-P.2.txt")); string(b) != "docs/\nstray.txt\nwork/\n" {
		t.Errorf("baseline %q", b)
	}
	a := startArgs(t, s)
	sid := next(a, "--session-id")
	line := regexp.MustCompile(`\nP\.2 t-p-2 w1:p7 ` + sid + ` planfix [0-9T:Z-]+ work 0 work/scratch/baseline-P\.2\.txt 0\n$`)
	if b, _ := os.ReadFile(inv); !line.Match(b) || len(strings.Fields(strings.Split(string(b), "\n")[1])) != 10 {
		t.Errorf("unit line: %q", b)
	}
	want := `{"autoMode":{"environment":["` + probeLine + `"]},"disableBundledSkills":true,"disableWorkflows":true,"enableArtifact":false,"env":{"KEEP_ME":"1","NODE_AUTH_TOKEN":"s3cret"},` + logHooksJSON() + `,"modelSettings":{"m":1},"outputStyle":"Concise","permissions":{"allow":["Bash(git status:*)"],"defaultMode":"auto"},"plansDirectory":"work/scratch/plans","promptCacheTtl":"5m"}`
	if st := next(a, "--settings"); st != want {
		t.Errorf("lean settings:\n got %s\nwant %s", st, want)
	}
	if p := lastPrompt(t, s); p != "/implement P.2" {
		t.Errorf("first prompt %q", p)
	}
	// A resume keeps the file as it is and replaces its own line.
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-P.2.md"), "kept\n", 0o644)
	reset(t, s, "t-p-2")
	setUnitLine(sf, "P.2", strings.Replace(strings.Join(unitLine(sf, "P.2"), " "), " w1:p7 ", " w1:p4 ", 1))
	if code, out, _ := call(t, sf, "spawn", "P.2", "--resume", sid); code != exitOK {
		t.Fatalf("resume: %d %q", code, out)
	}
	if hd, _ := header(sf); hd["handoff"] != "w1:p4" { // the old tab, for the wait to close
		t.Errorf("a resume's old tab: handoff=%q", hd["handoff"])
	}
	if k, _ := os.ReadFile(filepath.Join(sf, "work", "scratch", "kickoff-P.2.md")); string(k) != "kept\n" {
		t.Errorf("resume kickoff %q", k)
	}
	if b, _ := os.ReadFile(inv); strings.Count(string(b), "\nP.2 ") != 1 {
		t.Errorf("one line per unit: %q", b)
	}

	// kick-off executive, no --sid: refused while the old run is open, its
	// executive gone or live.
	code, out, _ = call(t, sf, "spawn", "kick-off", "executive", "work/plans/t.md")
	if code != exitUsage || noStale(out) != "FAIL precondition: unit P.2 still has a line: the previous run is not closed\n" {
		t.Fatalf("open unit, its executive gone: %d %q", code, out)
	}
	live(t, s, "t-executive-r0", "w1 w1:p5")
	code, out, _ = call(t, sf, "spawn", "kick-off", "executive", "work/plans/t.md")
	if code != exitUsage || out != "FAIL precondition: unit P.2 still has a line: the previous run is not closed\n" {
		t.Fatalf("open unit: %d %q", code, out)
	}
	write(t, inv, "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=abc1234\nloop r1 wL /x - -\n", 0o644)
	code, out, _ = call(t, sf, "spawn", "kick-off", "executive", "work/plans/t.md")
	if code != exitUsage || out != "FAIL precondition: X.1 of work/plans/t.md is not ticked: the previous run is not closed\n" {
		t.Fatalf("open X.1: %d %q", code, out)
	}
	write(t, filepath.Join(sf, "work", "plans", "u.md"), "# u\n", 0o644)
	write(t, filepath.Join(sf, "work", "plans", "t.md"), strings.Replace(planFixture, "Measure.\n- [ ]", "Measure.\n- [x]", 1), 0o644)
	reset(t, s)
	// V99: a run doc with no sign-off line is refused, the line named; the
	// ledger, a conductor's doc, needs none.
	for _, site := range []string{"kick-off", "refresh"} {
		code, out, _ = call(t, sf, "spawn", site, "executive", "work/plans/u.md")
		if code != exitUsage || out != "FAIL precondition: work/plans/u.md has no sign-off line: write `signed-off: <YYYY-MM-DD> — <who>` in its §0 (architect SKILL §5), commit it, then rerun\n" {
			t.Fatalf("%s of an unsigned doc: %d %q", site, code, out)
		}
	}
	write(t, filepath.Join(sf, "work", "ledger.md"), "# ledger\n", 0o644)
	if _, out, _ = call(t, sf, "spawn", "kick-off", "executive", "work/ledger.md"); strings.Contains(out, "sign-off") {
		t.Fatalf("the ledger needs no sign-off: %q", out)
	}
	write(t, filepath.Join(sf, "work", "plans", "u.md"), "# u\nsigned-off: 2026-12-01\n", 0o644)
	// The kick-off runs kickoff --check and refuses on a FAIL.
	code, out, _ = call(t, sf, "spawn", "kick-off", "executive", "work/plans/u.md")
	if code != exitUsage || !strings.HasPrefix(out, "FAIL doc prefix: ") || !strings.HasSuffix(out, "FAIL precondition: taco kickoff --check work/plans/u.md FAILs: the doc is not ready to run\n") {
		t.Fatalf("kick-off of a doc that fails --check: %d %q", code, out)
	}
	write(t, filepath.Join(sf, "work", "plans", "u.md"), "# u\nsigned-off: 2026-12-01\nCommit prefix: `TT <unit>: …`\n\n#### U.1 One (review point)\nTier: common\nWrites: a.md\nDone: y\n- [ ] `evidence:`\n\n## Step log\n", 0o644)
	code, out, _ = call(t, sf, "spawn", "kick-off", "executive", "work/plans/u.md")
	if code != exitOK || !strings.HasPrefix(out, "OK end t-executive-r0 pane=w1:p5\nOK spawn t-executive-r0 pane=w1:p7 sid=") {
		t.Fatalf("kick-off: %d %q", code, out)
	}
	a = startArgs(t, s)
	h := regexp.MustCompile(`^# executive t-executive-r0 ` + next(a, "--session-id") + ` started=\S+ progress=\S+ refresh=0 handoff=- doc=work/plans/u.md base=[0-9a-f]{7,}\nloop r1 wL /x - -\n$`)
	if b, _ := os.ReadFile(inv); !h.Match(b) {
		t.Errorf("header: %q", b)
	}
	if next(a, "--disallowedTools") != execTools {
		t.Errorf("the executive keeps ScheduleWakeup: %q", next(a, "--disallowedTools"))
	}
	if lastPrompt(t, s) != "/executive work/plans/u.md" || next(a, "--remote-control") != "t-executive-r0" || !exists(filepath.Join(sf, "work", "scratch", "last-t-executive-r0.txt")) {
		t.Errorf("prompt, remote or the saved last message: %q", a)
	}
	if ap := next(a, "--append-system-prompt"); strings.Contains(ap, "reviews your plan") {
		t.Errorf("no reviewer sentence: %q", ap)
	}
	// refresh executive from that standing header: r1, the old one left to
	// r1's first wait (no turn is cut off), its watch marked in takeover=.
	reset(t, s)
	live(t, s, "t-executive-r0", "w1 w1:p5")
	code, out, _ = call(t, sf, "spawn", "refresh", "executive", "work/plans/u.md")
	if b, _ := os.ReadFile(inv); code != exitOK || strings.Contains(out, "OK end") || !strings.HasPrefix(string(b), "# executive t-executive-r1 ") || !strings.Contains(string(b), " refresh=1 handoff=t-executive-r0 ") || !strings.Contains(string(b), " takeover="+next(a, "--session-id")) {
		t.Fatalf("refresh: %d %q %q", code, out, b)
	}
	// An executive that refreshes itself is not left open: its last
	// message is saved and the new header's handoff= names it for r2's wait.
	reset(t, s)
	os.Remove(filepath.Join(sf, "work", "scratch", "last-t-executive-r1.txt"))
	live(t, s, "t-executive-r1", "w1 w1:p1")
	code, out, _ = call(t, sf, "spawn", "refresh", "executive", "work/plans/u.md")
	b, _ := os.ReadFile(inv)
	if code != exitOK || strings.Contains(out, "OK end") || !strings.HasPrefix(string(b), "# executive t-executive-r2 ") || !strings.Contains(string(b), " handoff=t-executive-r0,t-executive-r1 ") || !exists(filepath.Join(sf, "work", "scratch", "last-t-executive-r1.txt")) {
		t.Fatalf("a self-refresh: %d %q %q", code, out, b)
	}
}

// A hand-launched architect, nameless with no prefix title, is
// named <prefix>-caller-<pane>, so the kick-off's handoff= names it and the
// new executive's wait ends it by taco end. A failed executive
// start reads and closes its own tab, and the kick-off keeps a recorded tab.
func TestSpawnNamelessCaller(t *testing.T) {
	s := spawnEnv(t)
	sf := withOrigin(t, planProject(t, planFixture))
	write(t, filepath.Join(sf, "work", "plans", "u.md"), "# u\nsigned-off: 2026-12-01\nCommit prefix: `TT <unit>: …`\n\n#### U.1 One (review point)\nTier: common\nWrites: a.md\nDone: y\n- [ ] `evidence:`\n\n## Step log\n", 0o644)
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=w1:p9\n", 0o644)
	write(t, filepath.Join(s, "anon", "a1"), "w1 w1:p1 drafting-the-doc\n", 0o644)
	write(t, filepath.Join(s, "start-fail"), "", 0o644)
	if code, out, _ := call(t, sf, "spawn", "kick-off", "executive", "work/plans/u.md"); code != exitFail || readFileT(t, filepath.Join(s, "closed")) != "w1:p7\n" || !exists(filepath.Join(sf, "work", "scratch", "last-w1-p7.txt")) {
		t.Errorf("a failed start's tab, read and closed: %d %q", code, out)
	}
	os.Remove(filepath.Join(s, "start-fail"))
	code, out, _ := call(t, sf, "spawn", "kick-off", "executive", "work/plans/u.md")
	if hd, _ := header(sf); code != exitOK || hd["handoff"] != "t-caller-w1-p1,w1:p9" || readFileT(t, filepath.Join(s, "renames")) != "w1:p1 t-caller-w1-p1\n" {
		t.Fatalf("a nameless caller: %d %q %q", code, out, hd["handoff"])
	}
}

// The kick-off clears the previous run's scratch once that run is
// closed, keeping what a live loop, the new header or the new doc reads.
func TestSpawnKickoffClears(t *testing.T) {
	s := spawnEnv(t)
	old := strings.Replace(strings.Replace(planFixture, "Measure.\n- [ ]", "Measure.\n- [x]", 1), "# T\n", "# T\nBrief: `work/scratch/brief-t.md`, with work/scratch/shared.md.\n", 1)
	sf := withOrigin(t, planProject(t, old))
	write(t, filepath.Join(sf, "work", "plans", "u.md"), "# u\nsigned-off: 2026-12-01\nBrief: work/scratch/shared.md.\nCommit prefix: `TT <unit>: …`\n\n#### U.1 One (review point)\nTier: common\nWrites: a.md\nDone: y\n- [ ] `evidence:`\n\n## Step log\n", 0o644)
	sc := filepath.Join(sf, "work", "scratch")
	write(t, filepath.Join(sc, "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=w1:p9 doc=work/plans/t.md base=abc1234\nloop r1 wL /x - -\n", 0o644)
	gone := []string{"last-w1-p4.txt", "last-t-p-2.txt", "event-P.2.md", "event-handoff-t-p-3.md", "sendback-r2.md", "pr-r2.md", "pr-r2-kid.md", "kickoff-P.2.md", "baseline-P.2.txt", "brief-t.md"}
	kept := []string{"last-t-executive-r0.txt", "event-handoff-w1-p9.md", "sendback-r1.md", "pr-r1.md", "pr-r1-kid.md", "shared.md", "notes.py", "yaml-P.2.md"}
	for _, f := range append(append([]string{}, gone...), kept...) {
		write(t, filepath.Join(sc, f), "x\n", 0o644)
	}
	write(t, filepath.Join(s, "start-fail"), "", 0o644)
	if code, out, _ := call(t, sf, "spawn", "kick-off", "executive", "work/plans/u.md"); code != exitFail || !exists(filepath.Join(sc, "brief-t.md")) {
		t.Fatalf("a failed start clears nothing: %d %q", code, out)
	}
	os.Remove(filepath.Join(s, "start-fail"))
	if code, out, _ := call(t, sf, "spawn", "kick-off", "executive", "work/plans/u.md"); code != exitOK {
		t.Fatalf("kick-off: %d %q", code, out)
	}
	for _, f := range gone {
		if exists(filepath.Join(sc, f)) {
			t.Errorf("the previous run's %s stayed", f)
		}
	}
	for _, f := range kept {
		if !exists(filepath.Join(sc, f)) {
			t.Errorf("%s, still read, was removed", f)
		}
	}
}

// Spawn refuses, before any session, a checkout holding a stray branch
// or off its home branch, in exit's words; a unit's tab names its
// coordinating root.
func TestSpawnPreconditionBranches(t *testing.T) {
	s := spawnEnv(t)
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	sf := withOrigin(t, spawnFixture(t, t.TempDir(), "spawnfix", ""))
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-C.1.md"), "k\n", 0o644)
	wipBranch(t, sf, "feature")
	code, out, _ := call(t, sf, "spawn", "C.1", "common")
	if code != exitUsage || out != "FAIL precondition: branches: stray: feature (merge it into main, or drop it: git -C "+sf+" branch -D feature), in "+sf+"\n" || len(startArgs(t, s)) > 1 {
		t.Errorf("a stray branch: %d %q", code, out)
	}
	gitT(t, sf, "checkout", "-q", "feature")
	gitT(t, sf, "push", "-q", "-u", "origin", "feature")
	code, out, _ = call(t, sf, "spawn", "C.1", "common")
	if code != exitUsage || out != "FAIL precondition: branch: HEAD is feature, not main, in "+sf+"\n" {
		t.Errorf("off its home branch: %d %q", code, out)
	}
	gitT(t, sf, "checkout", "-q", "main")
	gitT(t, sf, "push", "-q", "origin", "--delete", "feature")
	gitT(t, sf, "branch", "-q", "-D", "feature")
	if code, out, _ = call(t, sf, "spawn", "C.1", "common"); code != exitOK {
		t.Fatalf("a clean checkout: %d %q", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(s, "tab.args")); !strings.Contains(string(b), "--env\nTACO_ROOT="+sf+"\n") {
		t.Errorf("the tab's TACO_ROOT: %q", b)
	}
	tmp := filepath.Join(cache, "taco", "tmp")
	if b, _ := os.ReadFile(filepath.Join(s, "tab.args")); !strings.Contains(string(b), "--env\nCLAUDE_CODE_TMPDIR="+tmp+"/") || !isDir(tmp) {
		t.Errorf("the tab's CLAUDE_CODE_TMPDIR on disk, off the tmpfs: %q", b)
	}
}

// onlyStub fails unless the herdr every call finds is the stub: no test of
// the onboarding's start reaches the real one.
func onlyStub(t *testing.T) {
	t.Helper()
	p, err := exec.LookPath("herdr")
	if b, _ := os.ReadFile(p); err != nil || string(b) != stubHerdrScript {
		t.Fatalf("herdr on PATH is %q, not the stub", p)
	}
}

// The onboarding's two sites start with no executive
// header, in a repo with no commit: the onboarding keeps the default style
// and takes /onboard, refusing once its step log is done; the architect's
// first start takes its style and no first prompt; a failed start closes its
// tab, since no wait reads it.
func TestSpawnOnboardSites(t *testing.T) {
	s := spawnEnv(t)
	onlyStub(t)
	d := filepath.Join(t.TempDir(), "app")
	write(t, filepath.Join(d, projectJSON), sessionsFixture, 0o644)
	gitT(t, d, "init", "-q", "-b", "main")
	delegated := " The developer's settings line, verbatim: '" + probeLine + "'."
	for _, c := range []struct{ site, name, style, s1, prompt string }{
		{"onboard", "t-onboard", "", "This session is the project's onboarding, started by taco init or its start command; it directs no other session.", "/onboard"},
		{"first", "t-architect", "architect", "The onboarding started this architect; the user types /architect <brief>.", ""},
	} {
		reset(t, s, c.name)
		os.Remove(filepath.Join(s, "prompts"))
		code, out, errOut := call(t, d, "spawn", c.site, "architect")
		ok := regexp.MustCompile(`^OK spawn ` + c.name + ` pane=w1:p7 sid=[0-9a-f-]{36} repo=app started=[0-9T:Z-]+ tier=architect\n$`)
		if code != exitOK || !ok.MatchString(out) {
			t.Fatalf("%s: code %d, out %q, err %q", c.site, code, out, errOut)
		}
		a := startArgs(t, s)
		if a[2] != c.name || next(a, "--name") != c.name || tabArg(t, s, "--cwd") != d || next(a, "--remote-control") != c.name {
			t.Errorf("%s: name, cwd or remote: tab %q, start %q", c.site, tabArg(t, s, "--cwd"), a)
		}
		// The onboarding's tab puts this build first on PATH, so its init reruns keep the pin.
		self, _ := os.Executable()
		tb, _ := os.ReadFile(filepath.Join(s, "tab.args"))
		if has := strings.Contains(string(tb), "\nPATH="+filepath.Dir(self)+string(os.PathListSeparator)); has != (c.site == "onboard") {
			t.Errorf("%s: PATH with this build first: %v, tab %q", c.site, has, tb)
		}
		want := map[string]any{}
		json.Unmarshal([]byte(lean("architect")), &want)
		delete(want, "plansDirectory") // the fixture has no installed harness
		if c.style == "" {
			delete(want, "outputStyle")
		}
		got := map[string]any{}
		n := 0
		for _, x := range a {
			if x == "--settings" {
				n++
			}
		}
		if json.Unmarshal([]byte(next(a, "--settings")), &got); n != 1 || !reflect.DeepEqual(got, want) || next(a, "--model") != "claude-opus-5-5" || next(a, "--effort") != "high" || next(a, "--permission-mode") != "auto" || next(a, "--disallowedTools") != unusedTools {
			t.Errorf("%s: flags or the one --settings (%d): %q", c.site, n, a)
		}
		if ap := next(a, "--append-system-prompt"); ap != c.s1+delegated {
			t.Errorf("%s: appended prompt %q", c.site, ap)
		}
		if b, _ := os.ReadFile(filepath.Join(s, "prompts")); string(b) != c.prompt+map[bool]string{true: "\n"}[c.prompt != ""] {
			t.Errorf("%s: first prompt %q, want %q", c.site, b, c.prompt)
		}
	}
	// A done step log refuses the onboarding before any tab, naming the architect start.
	reset(t, s, "t-onboard")
	os.Remove(filepath.Join(s, "tab.args"))
	write(t, filepath.Join(d, onboardLog), "O18 done\ndone\n", 0o644)
	code, out, errOut := call(t, d, "spawn", "onboard", "architect")
	if code != exitUsage || out != "" || errOut != "taco spawn: the onboarding is done (work/scratch/onboard.md); start the architect: env -C "+d+" taco spawn first architect\n" || exists(filepath.Join(s, "tab.args")) {
		t.Errorf("a done log: code %d, out %q, err %q", code, out, errOut)
	}
	write(t, filepath.Join(d, onboardLog), "O18 done\n", 0o644) // a step's done is not the log's
	if code, out, _ := call(t, d, "spawn", "onboard", "architect"); code != exitOK {
		t.Errorf("a log with no done line: code %d, out %q", code, out)
	}
	// A failed start reads its tab once and closes it.
	reset(t, s, "t-architect")
	write(t, filepath.Join(s, "start-fail"), "", 0o644)
	code, out, _ = call(t, d, "spawn", "first", "architect")
	closed, _ := os.ReadFile(filepath.Join(s, "closed"))
	if !strings.HasPrefix(out, "FAIL agent-start pane=w1:p7 ") || code != exitFail || string(closed) != "w1:p7\n" || !exists(filepath.Join(d, "work", "scratch", "last-w1-p7.txt")) {
		t.Errorf("a failed start: code %d, out %q, closed %q", code, out, closed)
	}
}

// The update site starts with no executive header, keeps the
// default style and takes /update; it refuses only once the manifest has
// nothing pending and the record holds a done line, so a deleted record
// never stops a pending update's session.
func TestSpawnUpdateSite(t *testing.T) {
	s := spawnEnv(t)
	onlyStub(t)
	d := filepath.Join(t.TempDir(), "app")
	write(t, filepath.Join(d, projectJSON), sessionsFixture, 0o644)
	gitT(t, d, "init", "-q", "-b", "main")
	man := func(pending string) {
		write(t, filepath.Join(d, manifestPath), `{"files": [], "allow": [], "deny": [], "hooks": {}`+pending+`}`, 0o644)
	}
	starts := func(what string) {
		t.Helper()
		reset(t, s, "t-update")
		os.Remove(filepath.Join(s, "prompts"))
		code, out, errOut := call(t, d, "spawn", "update", "architect")
		if !regexp.MustCompile(`^OK spawn t-update pane=w1:p7 sid=[0-9a-f-]{36} repo=app started=\S+ tier=architect\n$`).MatchString(out) || code != exitOK {
			t.Fatalf("%s: code %d, out %q, err %q", what, code, out, errOut)
		}
	}
	man(`, "pending": [".claude/rules/harness.md"]`)
	write(t, filepath.Join(d, updateLog), "taco update from a to b\ndone\n", 0o644)
	starts("pending, with a done record")
	a := startArgs(t, s)
	got := map[string]any{}
	json.Unmarshal([]byte(next(a, "--settings")), &got)
	if _, styled := got["outputStyle"]; styled || next(a, "--remote-control") != "t-update" || tabArg(t, s, "--cwd") != d {
		t.Errorf("style, remote or cwd: %q", a)
	}
	if ap := next(a, "--append-system-prompt"); !strings.HasPrefix(ap, "This session is the project's harness update, started by taco update or its start command; it directs no other session.") {
		t.Errorf("appended prompt %q", ap)
	}
	if b, _ := os.ReadFile(filepath.Join(s, "prompts")); string(b) != "/update\n" {
		t.Errorf("first prompt %q", b)
	}
	man("")
	os.Remove(filepath.Join(d, updateLog))
	starts("nothing pending, the record deleted")
	write(t, filepath.Join(d, updateLog), "taco update from a to b\nconflict CLAUDE.md\n", 0o644)
	starts("nothing pending, a record with no done line")
	// Nothing pending and a done record: refused before any tab.
	reset(t, s, "t-update")
	os.Remove(filepath.Join(s, "tab.args"))
	write(t, filepath.Join(d, updateLog), "done\n", 0o644)
	code, out, errOut := call(t, d, "spawn", "update", "architect")
	if code != exitUsage || out != "" || errOut != "taco spawn: the update is done (work/scratch/update.md) and nothing is pending in .claude/harness-manifest.json; nothing to resolve\n" || exists(filepath.Join(s, "tab.args")) {
		t.Errorf("a done update: code %d, out %q, err %q", code, out, errOut)
	}
}

// The branch before the first commit, after it, and detached
// (HEAD, as rev-parse gave it before).
func TestBranchOf(t *testing.T) {
	isolate(t)
	d := t.TempDir()
	if b := branchOf(d); b != "" {
		t.Errorf("outside Git: %q", b)
	}
	gitT(t, d, "init", "-q", "-b", "run/r1")
	if b := branchOf(d); b != "run/r1" {
		t.Errorf("no commit: %q", b)
	}
	write(t, filepath.Join(d, "a"), "a\n", 0o644)
	gitT(t, d, "add", "a")
	gitT(t, d, "commit", "-q", "-m", "a")
	if b := branchOf(d); b != "run/r1" {
		t.Errorf("committed: %q", b)
	}
	gitT(t, d, "checkout", "-q", "--detach")
	if b, want := branchOf(d), gitT(t, d, "rev-parse", "--abbrev-ref", "HEAD"); b != "HEAD" || b != want {
		t.Errorf("detached: %q, rev-parse %q", b, want)
	}
	if p, msg := prefixOf(d, map[string]any{"prefix": "t"}); p != "t" || msg != "" {
		t.Errorf("detached prefix: %q %q", p, msg)
	}
}

// A resume that hands a session its next unit names a baseline in its OK line
// and the unit's inventory line; the file it names exists, or the stop gate
// refuses the GREEN ("FAIL line: no baseline file"). A restart keeps its
// unit's own.
func TestSpawnResumeWritesTheBaseline(t *testing.T) {
	spawnEnv(t)
	sf := withOrigin(t, spawnFixture(t, t.TempDir(), "spawnfix", ""))
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-E.1.md"), "k\n", 0o644)
	code, out, _ := call(t, sf, "spawn", "E.1", "common", "--resume", "0b1c2d3e-0000-4000-8000-00000000abcd")
	if code != exitOK || !strings.Contains(out, "baseline=work/scratch/baseline-E.1.txt") {
		t.Fatalf("resume: code %d, out %q", code, out)
	}
	bf := filepath.Join(sf, "work", "scratch", "baseline-E.1.txt")
	if _, err := os.Stat(bf); err != nil {
		t.Errorf("the OK line names baseline=work/scratch/baseline-E.1.txt, but no such file: %v", err)
	}
}

// A resume with --note hands the session its next turn: the skill's prompt
// naming the kickoff, which carries the note; not a bare restart.
func TestSpawnResumeNoteAndKickoff(t *testing.T) {
	s := spawnEnv(t)
	sf := withOrigin(t, spawnFixture(t, t.TempDir(), "spawnfix", ""))
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-C.1.md"), "the kickoff\n", 0o644)
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitOK {
		t.Fatalf("spawn: %d %q", code, out)
	}
	sid := unitLine(sf, "C.1")[3]
	reset(t, s, "t-c-1")
	nf := filepath.Join(t.TempDir(), "note.txt")
	write(t, nf, "a send-back: fix the FAIL line\n", 0o644)
	if code, out, _ := call(t, sf, "spawn", "C.1", "common", "--resume", sid, "--note", nf); code != exitOK {
		t.Fatalf("--resume --note: %d %q", code, out)
	}
	if p := lastPrompt(t, s); p != "/implement C.1 "+resumedWith("work/scratch/kickoff-C.1.md", "") {
		t.Errorf("the resume's prompt %q", p)
	}
	if b, _ := os.ReadFile(filepath.Join(sf, "work", "scratch", "kickoff-C.1.md")); !strings.Contains(string(b), "a send-back: fix the FAIL line") {
		t.Errorf("the kickoff carries no note: %q", b)
	}
}

// A root with a space: every path the start line, the send-back file and
// the act line's `sh` carry is quoted, so a shell reads each as one word.
func TestHeadlessSpacedRoot(t *testing.T) {
	s := spawnEnv(t)
	pj := strings.Replace(sessionsFixture, `, "headless": false`, "", 1) // absent on common in mode auto is headless (ship D.1)
	sf := withOrigin(t, spawnFixture(t, filepath.Join(t.TempDir(), "a b"), "spawnfix", pj))
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-C.1.md"), "the kickoff\n", 0o644)
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitOK {
		t.Fatalf("spawn: %d %q", code, out)
	}
	q := func(p string) string { return "'" + p + "'" }
	sc := filepath.Join(sf, "work", "scratch")
	runs, _ := os.ReadFile(filepath.Join(s, "runs"))
	sh, _ := os.ReadFile(filepath.Join(sc, "stream-C.1.sh"))
	if !strings.HasSuffix(string(runs), " | tee -a "+q(filepath.Join(sc, "stream-C.1.jsonl"))+"\n") || !strings.Contains(string(runs), " --append-system-prompt-file "+q(filepath.Join(sc, "kickoff-C.1.md"))+" ") {
		t.Errorf("the start line: %q", runs)
	}
	if !strings.HasSuffix(string(sh), " < "+q(filepath.Join(sc, "prompt-C.1.md"))+" | tee -a "+q(filepath.Join(sc, "stream-C.1.jsonl"))+"\n") {
		t.Errorf("the send-back file: %q", sh)
	}
	if a := sendTo(sf, unitLine(sf, "C.1"), "x"); !strings.HasSuffix(a, `herdr pane run w1:p7 "sh `+q(filepath.Join(sc, "stream-C.1.sh"))+`"`) {
		t.Errorf("the act line: %q", a)
	}
}

// D8: a tier with headless starts its unit as claude -p in a new tab's pane
// by herdr pane run, the stream shown and kept in the unit's scratch, with no
// agent start; its send-back line waits in stream-<unit>.sh. herdr has no
// agent of it: agentGet answers from its pane and its log.
func TestSpawnHeadless(t *testing.T) {
	s := spawnEnv(t)
	pj := strings.Replace(sessionsFixture, `, "headless": false`, "", 1) // absent on common in mode auto is headless (ship D.1)
	sf := withOrigin(t, spawnFixture(t, t.TempDir(), "spawnfix", pj))
	kf := filepath.Join(sf, "work", "scratch", "kickoff-C.1.md")
	write(t, kf, "the kickoff\n", 0o644)
	code, out, _ := call(t, sf, "spawn", "C.1", "common")
	if code != exitOK || !okSpawn.MatchString(out) {
		t.Fatalf("spawn: code %d, out %q", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(s, "start.args")); len(b) > 0 {
		t.Errorf("a headless unit got an agent start: %q", b)
	}
	ul := unitLine(sf, "C.1")
	stream := filepath.Join(sf, "work", "scratch", "stream-C.1.jsonl")
	runs, _ := os.ReadFile(filepath.Join(s, "runs"))
	head := "claude -p --output-format stream-json --verbose --name t-c-1 "
	if r := string(runs); !strings.HasPrefix(r, head+"--session-id "+ul[3]+" --model claude-opus-5-5 --effort low --permission-mode auto ") ||
		!strings.HasSuffix(r, " --append-system-prompt-file "+kf+" '/implement C.1' | tee -a "+stream+"\n") || !strings.Contains(r, " --append-system-prompt 'A coordinator session named t-executive-r0") {
		t.Errorf("the headless start line: %q", r)
	}
	sh, _ := os.ReadFile(filepath.Join(sf, "work", "scratch", "stream-C.1.sh"))
	if r := string(sh); !strings.HasPrefix(r, head+"--resume "+ul[3]+" --model claude-opus-5-5 ") || strings.Contains(r, "--append-system-prompt") ||
		!strings.HasSuffix(r, " < "+filepath.Join(sf, "work", "scratch", "prompt-C.1.md")+" | tee -a "+stream+"\n") {
		t.Errorf("the send-back line: %q", r)
	}
	if !exists(stream) {
		t.Errorf("no stream kept at %s", stream)
	}
	// Its state is its pane's and its log's: working until its SessionEnd,
	// then idle; gone with its pane.
	e := &env{cwd: sf, getenv: os.Getenv}
	write(t, filepath.Join(s, "pane-w1:p7"), "w1 "+sf+" claude unknown\n", 0o644)
	if st := agentStatus(e, "t-c-1"); st != "working" {
		t.Errorf("a headless unit running reads %q", st)
	}
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitFail || !strings.Contains(out, "FAIL live") {
		t.Errorf("a second spawn of a live headless unit: %d %q", code, out)
	}
	logRecs(t, sf, ul[3], `{"kind":"event","event":"SessionStart","t":"`+ts(0)+`"}`, stopRec(2), `{"kind":"event","event":"SessionEnd","f":{"reason":"other"},"t":"`+ts(0)+`"}`)
	if st := agentStatus(e, "t-c-1"); st != "idle" {
		t.Errorf("a headless unit ended reads %q", st)
	}
	os.Remove(filepath.Join(s, "pane-w1:p7"))
	if st := agentStatus(e, "t-c-1"); st != "gone" {
		t.Errorf("a headless unit whose pane is gone reads %q", st)
	}
	// headless false is interactive: an agent start, and the stream goes.
	pj = sessionsFixture
	write(t, filepath.Join(sf, projectJSON), pj, 0o644)
	gitT(t, sf, "commit", "-q", "-am", "interactive")
	gitT(t, sf, "push", "-q")
	dropUnitLine(sf, "C.1")
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitOK || len(startArgs(t, s)) < 2 || exists(stream) {
		t.Errorf("an interactive spawn: %d %q, stream kept %v", code, out, exists(stream))
	}
}
