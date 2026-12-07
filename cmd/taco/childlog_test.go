package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fix3 H.1 (F102, F104): a unit in a child on its own harness, replayed from
// a target's B.R.z4 (a resumed session in a child repo, 2026-11-30: each
// turn ended on its own background runs, five IDLEs) and B.K25 (a fresh one,
// 2026-12-01: three), W.14's U.1 (its subagent's dialog, unseen) and
// a target's OPEN-r3.8 (a child's review point never passes taco exit).
// Scrubbed: the child is childfix, its own hooks a shape of the real ones,
// the sessions new ids, the commands placeholders. Claude Code is played by
// deliver: each event goes to every `taco hook log` its settings bind.

// childSettings is the shape of a target's child repo's own settings: its
// own guards through its adapter, deny rules, and no taco hook.
const childSettings = `{
  "hooks": {
    "PreToolUse": [
      {"matcher": "Read|Grep|Glob", "hooks": [{"type": "command", "command": "\"${CLAUDE_PROJECT_DIR}/.cursor/hooks/adapt-hook.sh\" \"${CLAUDE_PROJECT_DIR}/.cursor/hooks/deny-outside-root.sh\" --event PreToolUse"}]},
      {"matcher": "Bash", "hooks": [{"type": "command", "command": "\"${CLAUDE_PROJECT_DIR}/.cursor/hooks/adapt-hook.sh\" \"${CLAUDE_PROJECT_DIR}/.cursor/hooks/shell-check.sh\" --event PreToolUse"}]}
    ],
    "PostToolUse": [
      {"matcher": "Edit|Write", "hooks": [{"type": "command", "command": "\"${CLAUDE_PROJECT_DIR}/.cursor/hooks/adapt-hook.sh\" \"${CLAUDE_PROJECT_DIR}/.cursor/hooks/format.sh\" --event PostToolUse"}]}
    ]
  },
  "permissions": {"deny": ["Read(*.pem)", "Read(**/*.pem)"], "allow": ["Bash(.cursor/scripts/*)"]},
  "autoMemoryEnabled": false
}
`

// childOwn is the child's own harness files the spawn must leave byte for
// byte: its settings, its local settings, its closed hook-event list's check
// and its receipt.
var childOwn = map[string]string{
	".claude/settings.json":       childSettings,
	".claude/settings.local.json": `{"permissions": {"allow": ["Bash(node:*)"]}}` + "\n",
	".claude/agents/verifier.md":  "---\nname: verifier\n---\nv\n",
	".cursor/hooks/hook-events.txt": "PreToolUse\nPostToolUse\n",
	".cursor/harness-lock.json":   `{"template": 97, "digests": {"generator": "0036ebb2"}}` + "\n",
}

// hookSets is each settings source's hooks for a session in checkout c whose
// --settings JSON is runtime: Claude Code adds them up (fix3 A2).
func hookSets(c, runtime string) []map[string]any {
	var out []map[string]any
	for _, f := range []string{"settings.json", "settings.local.json"} {
		var m map[string]any
		b, _ := os.ReadFile(filepath.Join(c, ".claude", f))
		json.Unmarshal(b, &m)
		h, _ := m["hooks"].(map[string]any)
		out = append(out, h)
	}
	var m map[string]any
	json.Unmarshal([]byte(runtime), &m)
	h, _ := m["hooks"].(map[string]any)
	return append(out, h)
}

// deliver plays Claude Code for one event of session sid in checkout c: it
// runs each `taco hook log` the sources bind for the event (the child's own
// commands are counted, not run) and returns how many ran.
func deliver(t *testing.T, c, runtime, sid, ev string, kv map[string]any) int {
	t.Helper()
	p := map[string]any{"session_id": sid, "hook_event_name": ev}
	for k, v := range kv {
		p[k] = v
	}
	b, _ := json.Marshal(p)
	n := 0
	for _, hs := range hookSets(c, runtime) {
		gs, _ := hs[ev].([]any)
		for _, g := range gs {
			l, _ := g.(map[string]any)["hooks"].([]any)
			for _, h := range l {
				if cmd, _ := h.(map[string]any)["command"].(string); strings.HasPrefix(cmd, "taco hook log") {
					logHook(t, "log", c, string(b), map[string]string{"XDG_STATE_HOME": os.Getenv("XDG_STATE_HOME"), "HOME": os.Getenv("HOME")})
					n++
				}
			}
		}
	}
	if n > 1 {
		t.Errorf("%s: %d taco hook log bindings ran: the session logs twice", ev, n)
	}
	return n
}

func bash(cmd, tuid string, bg bool) map[string]any {
	return map[string]any{"tool_name": "Bash", "tool_use_id": tuid, "tool_input": map[string]any{"command": cmd, "run_in_background": bg}}
}

func with(m map[string]any, kv ...any) map[string]any {
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

// oneTask is a Stop's background_tasks with the run still going.
var oneTask = []any{map[string]any{"id": "b1", "command": "node .cursor/plans/x/run.mjs 0 8", "status": "running"}}

// reads reads unit's line as taco wait does at now, keeping the cursor and
// phase the read returns, as the wait writes them back.
func reads(t *testing.T, e *env, root string, u []string, now time.Time) (look, []string) {
	l := readUnit(e, root, u, now)
	u = append([]string(nil), u...)
	u[9], u[6] = strconv.FormatInt(l.cursor, 10), l.phase
	return l, u
}

func TestChildOwnHarnessReplay(t *testing.T) {
	s := spawnEnv(t)
	base := t.TempDir()
	child := filepath.Join(base, "childfix")
	for f, b := range childOwn {
		write(t, filepath.Join(child, f), b, 0o644)
	}
	gitT(t, child, "init", "-q", "-b", "main")
	gitT(t, child, "add", "-A")
	gitT(t, child, "commit", "-q", "-m", "base")
	withOrigin(t, child)
	sf := withOrigin(t, spawnFixture(t, base, "spawnfix", `{"children": {"child": "../childfix"}, "child_harness": {"child": {"entry": "/ready", "kickoff_dir": ".cursor/plans", "board": "true"}}}`))
	write(t, filepath.Join(child, ".cursor", "plans", "kickoff-B.R.z4.md"), "k\n", 0o644)
	write(t, filepath.Join(child, ".cursor", "plans", "kickoff-B.K25.md"), "k\n", 0o644)
	porcelain := gitT(t, child, "status", "--porcelain")
	e := &env{getenv: os.Getenv, stdout: &strings.Builder{}, cwd: sf}

	// B.R.z4: a resumed session; its turns end on its own background runs.
	rz := "00000000-0000-4000-8000-000000000404"
	if code, out, _ := call(t, sf, "spawn", "B.R.z4", "smarter", "--cwd", child, "--resume", rz); code != exitOK {
		t.Fatalf("B.R.z4 spawn: %d %q", code, out)
	}
	rt := next(startArgs(t, s), "--settings")
	if !strings.Contains(rt, `"taco hook log"`) || strings.Contains(rt, "guard-") || !strings.Contains(rt, `"taco hook stop-gate"`) || strings.Contains(rt, "baseline") {
		t.Errorf("a non-binding child's --settings: the log hook and the Stop gate, no guard: %s", rt)
	}
	u := unitLine(sf, "B.R.z4")
	if u == nil || u[3] != rz || u[4] != "childfix" {
		t.Fatalf("B.R.z4 line %q", u)
	}
	if deliver(t, child, rt, rz, "SessionStart", map[string]any{"source": "resume"}) == 0 {
		t.Errorf("B.R.z4: a resumed session in a child that binds no taco hook log logs nothing (F102)")
	}
	deliver(t, child, rt, rz, "UserPromptSubmit", map[string]any{"prompt": "x"})
	deliver(t, child, rt, rz, "PreToolUse", bash("node .cursor/plans/x/run.mjs 0 8", "toolu_r1", true))
	deliver(t, child, rt, rz, "PostToolUse", bash("node .cursor/plans/x/run.mjs 0 8", "toolu_r1", true))
	deliver(t, child, rt, rz, "Stop", map[string]any{"background_tasks": oneTask, "stop_hook_active": false})
	write(t, filepath.Join(s, "status-"+u[1]), "idle", 0o644)
	now := time.Now().Add(gateGrace + time.Second)
	for i := 1; i <= 3; i++ { // the turn ends at once, and every wait after it reads it again
		var l look
		l, u = reads(t, e, sf, u, now.Add(time.Duration(i)*time.Minute))
		if l.event != "" {
			t.Errorf("B.R.z4 wait %d: %q while its background run goes on (F102 a, b)", i, l.event)
		}
	}
	// The run ends and wakes it; its next turn ends with none left.
	deliver(t, child, rt, rz, "UserPromptSubmit", map[string]any{"prompt": "x"})
	deliver(t, child, rt, rz, "Stop", map[string]any{"background_tasks": []any{}, "stop_hook_active": false})
	if l, _ := reads(t, e, sf, u, now.Add(5*time.Minute)); l.event != "IDLE B.R.z4" {
		t.Errorf("B.R.z4: its last turn's end, with no run left: %q", l.event)
	}
	os.Remove(filepath.Join(s, "live", u[1])) // its session ended: the line is stale

	// B.K25: a fresh session; the same, then (W.14's U.1) its subagent asks,
	// and (OPEN-r3.8) its verifier runs at a review point.
	if code, out, _ := call(t, sf, "spawn", "B.K25", "smarter", "--cwd", child); code != exitOK {
		t.Fatalf("B.K25 spawn: %d %q", code, out)
	}
	rt = next(startArgs(t, s), "--settings")
	u = unitLine(sf, "B.K25")
	k := u[3]
	deliver(t, child, rt, k, "SessionStart", map[string]any{"source": "startup"})
	deliver(t, child, rt, k, "UserPromptSubmit", map[string]any{"prompt": "x"})
	deliver(t, child, rt, k, "PreToolUse", bash("bash .cursor/plans/x/sweep.sh", "toolu_k1", true))
	deliver(t, child, rt, k, "PostToolUse", bash("bash .cursor/plans/x/sweep.sh", "toolu_k1", true))
	deliver(t, child, rt, k, "Stop", map[string]any{"background_tasks": oneTask, "stop_hook_active": false})
	write(t, filepath.Join(s, "status-"+u[1]), "idle", 0o644)
	now = time.Now().Add(gateGrace + time.Second)
	if l, u2 := reads(t, e, sf, u, now); l.event != "" {
		t.Errorf("B.K25: %q while its background run goes on (F102 a)", l.event)
	} else {
		u = u2
	}
	// The run wakes it; it starts a subagent whose call asks.
	deliver(t, child, rt, k, "UserPromptSubmit", map[string]any{"prompt": "x"})
	deliver(t, child, rt, k, "SubagentStart", map[string]any{"agent_id": "a1", "agent_type": "general-purpose"})
	deliver(t, child, rt, k, "PreToolUse", with(bash("node .cursor/scripts/probe.mjs", "toolu_a1", false), "agent_id", "a1", "agent_type", "general-purpose"))
	deliver(t, child, rt, k, "PermissionRequest", with(bash("node .cursor/scripts/probe.mjs", "", false), "agent_id", "a1", "agent_type", "general-purpose"))
	write(t, filepath.Join(s, "status-"+u[1]), "working", 0o644) // herdr reads a subagent's dialog as working
	if l, _ := reads(t, e, sf, u, time.Now().Add(dialogAfter+time.Second)); l.event != "DIALOG B.K25 Bash" {
		t.Errorf("U.1: its subagent's dialog: %q (F102 c)", l.event)
	}
	deliver(t, child, rt, k, "PostToolUse", with(bash("node .cursor/scripts/probe.mjs", "toolu_a1", false), "agent_id", "a1", "agent_type", "general-purpose"))
	deliver(t, child, rt, k, "SubagentStop", map[string]any{"agent_id": "a1", "agent_type": "general-purpose", "background_tasks": []any{}})
	if reviewerRan(e, u[4], k, u[5]) {
		t.Errorf("OPEN-r3.8: a review counted before the verifier ran")
	}
	deliver(t, child, rt, k, "SubagentStart", map[string]any{"agent_id": "v1", "agent_type": "verifier"})
	deliver(t, child, rt, k, "SubagentStop", map[string]any{"agent_id": "v1", "agent_type": "verifier", "background_tasks": []any{}})
	if !reviewerRan(e, u[4], k, u[5]) {
		t.Errorf("OPEN-r3.8: taco exit's review check does not see the child's verifier (F104)")
	}

	// The child's own harness is as it was: each file byte for byte, and
	// nothing new tracked or changed.
	for f, b := range childOwn {
		if got, _ := os.ReadFile(filepath.Join(child, f)); string(got) != b {
			t.Errorf("the child's %s changed: %q", f, got)
		}
	}
	if p := gitT(t, child, "status", "--porcelain"); p != porcelain {
		t.Errorf("the child's tree changed:\n%s\nwas\n%s", p, porcelain)
	}
}

// a target's missed dialog (2026-11-30, cw.jsonl): a unit in a checkout on
// this harness, whose own settings bind `taco hook log`, so the spawn adds no
// hook; its own bindings log the main session's request and a reviewer's.
// Fixed in v0.0.2, kept as a regression test.
func TestMissedDialogReplay(t *testing.T) {
	s := spawnEnv(t)
	sf := spawnFixture(t, t.TempDir(), "spawnfix", "")
	pl, err := os.ReadFile(filepath.Join("..", "..", "payload", ".claude", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(sf, ".claude", "settings.json"), string(pl), 0o644)
	gitT(t, sf, "add", "-A")
	gitT(t, sf, "commit", "-q", "-m", "harness")
	withOrigin(t, sf)
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-C.W.md"), "k\n", 0o644)
	if code, out, _ := call(t, sf, "spawn", "C.W", "common"); code != exitOK {
		t.Fatalf("spawn: %d %q", code, out)
	}
	rt := next(startArgs(t, s), "--settings")
	if strings.Contains(rt, `"hooks"`) {
		t.Errorf("a checkout that binds taco hook log gets hooks from the spawn too: %s", rt)
	}
	u := unitLine(sf, "C.W")
	sid := u[3]
	e := &env{getenv: os.Getenv, stdout: &strings.Builder{}, cwd: sf}
	write(t, filepath.Join(s, "status-"+u[1]), "working", 0o644)
	rv := func(m map[string]any) map[string]any { return with(m, "agent_id", "r1", "agent_type", "spec-reviewer") }
	deliver(t, sf, rt, sid, "UserPromptSubmit", map[string]any{"prompt": "x"})
	deliver(t, sf, rt, sid, "SubagentStart", rv(map[string]any{}))
	deliver(t, sf, rt, sid, "PreToolUse", rv(bash("git diff -U0 a b -- docs/x.json", "toolu_c1", false)))
	deliver(t, sf, rt, sid, "PostToolUse", rv(bash("git diff -U0 a b -- docs/x.json", "toolu_c1", false)))
	deliver(t, sf, rt, sid, "PostToolBatch", rv(map[string]any{"tool_calls": []any{}}))
	deliver(t, sf, rt, sid, "PermissionRequest", bash("sed -i -e \"s/a/b/\" docs/x.md", "", false))
	deliver(t, sf, rt, sid, "PreToolUse", rv(bash("python3 -I -c \"import sqlite3\"", "toolu_c2", false)))
	deliver(t, sf, rt, sid, "PermissionRequest", rv(bash("python3 -I -c \"import sqlite3\"", "", false)))
	if l, _ := reads(t, e, sf, u, time.Now().Add(dialogAfter+time.Second)); !strings.HasPrefix(l.event, "DIALOG C.W") {
		t.Errorf("the missed dialog, herdr reading working: %q", l.event)
	}
}
