package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The payload logs only the events something reads: the wait, the exit, the
// token count or compare.py (SubagentStart: exit's review check), or a
// main-session event the wait takes as the
// session acting. An event read only to be ignored, or never fired, is unbound.
func TestLogBoundSet(t *testing.T) {
	var got []string
	for ev := range payloadLogHooks() {
		got = append(got, ev)
	}
	slices.Sort(got)
	want := []string{"ConfigChange", "Notification", "PermissionDenied", "PermissionRequest", "PostCompact", "PostModelSwitch",
		"PostToolBatch", "PostToolUse", "PostToolUseFailure", "PreCompact", "PreToolUse", "SessionEnd", "SessionStart",
		"Stop", "StopFailure", "SubagentStart", "SubagentStop", "UserPromptExpansion", "UserPromptSubmit"}
	if !slices.Equal(got, want) {
		t.Errorf("the payload's log bindings:\n got %v\nwant %v", got, want)
	}
}

// A main-session PostToolBatch writes no record: only a subagent's is read,
// to close that subagent's open permission request.
func TestLogSkipsMainPostToolBatch(t *testing.T) {
	root, state := hookFixture(t, nil, ""), t.TempDir()
	vars := map[string]string{"XDG_STATE_HOME": state}
	logHook(t, "log", root, `{"hook_event_name":"PostToolBatch","session_id":"m1","tool_calls":[]}`, vars)
	logHook(t, "log", root, `{"hook_event_name":"PostToolBatch","session_id":"m1","agent_id":"a1","tool_calls":[]}`, vars)
	recs := logRecords(t, state, root, "m1")
	if len(recs) != 1 || recs[0]["aid"] != "a1" {
		t.Errorf("only the subagent's batch is logged: %v", recs)
	}
}

// A tier's model is read from project.json at each start, a resume included:
// changing sessions.<tier>.model there moves every later start of that tier.
func TestTierModelFromProjectJSON(t *testing.T) {
	s := spawnEnv(t)
	sf := withOrigin(t, spawnFixture(t, t.TempDir(), "spawnfix", ""))
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-C.1.md"), "k\n", 0o644)
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-E.1.md"), "k\n", 0o644)
	if code, out, _ := call(t, sf, "spawn", "C.1", "smartest"); code != exitOK || next(startArgs(t, s), "--model") != "claude-fable-5-2" {
		t.Fatalf("spawn smartest: %d %q", code, out)
	}
	pj := map[string]any{}
	b, _ := os.ReadFile(filepath.Join(sf, projectJSON))
	json.Unmarshal(b, &pj)
	pj["sessions"].(map[string]any)["smartest"].(map[string]any)["model"] = "claude-opus-5-5"
	b, _ = json.Marshal(pj)
	write(t, filepath.Join(sf, projectJSON), string(b), 0o644)
	gitT(t, sf, "commit", "-q", "-am", "smartest on opus")
	gitT(t, sf, "push", "-q")
	reset(t, s, "t-c-1")
	sid := "0b1c2d3e-0000-4000-8000-00000000abcd"
	ul := unitLine(sf, "C.1")
	ul[3] = sid
	setUnitLine(sf, "C.1", strings.Join(ul, " "))
	if code, out, _ := call(t, sf, "spawn", "C.1", "smartest", "--resume", sid); code != exitOK || next(startArgs(t, s), "--model") != "claude-opus-5-5" {
		t.Errorf("resume smartest after the remap: %d %q %q", code, out, startArgs(t, s))
	}
	reset(t, s, "t-c-1")
	if code, out, _ := call(t, sf, "spawn", "E.1", "smartest"); code != exitOK || next(startArgs(t, s), "--model") != "claude-opus-5-5" {
		t.Errorf("spawn smartest after the remap: %d %q %q", code, out, startArgs(t, s))
	}
}
