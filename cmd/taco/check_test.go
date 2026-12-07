package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The check-harness cases ported from check-harness.sh, each named by its suite line.

const fixtureSessions = `{
 "executive": {"model": "m", "effort": "high", "mode": "auto", "use": "runs"},
 "architect": {"model": "m", "effort": "high", "mode": "plan", "use": "drafts"},
 "smartest": {"model": "m", "effort": "max", "mode": "auto", "use": "hard"},
 "smarter": {"model": "m", "effort": "high", "mode": "auto", "use": "harder"},
 "common": {"headless": false, "model": "m", "effort": "medium", "mode": "auto", "use": "most"},
 "quick": {"headless": false, "model": "m", "effort": "low", "mode": "auto", "use": "small"}}`

// checkFixture is a green harness tree in a fresh git repo (D12).
func checkFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	// The host's system gitconfig and XDG git attributes stay out (init_test.go gitEnv).
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	// With the global config gone, callers' plain git commits and merges
	// (exit_test.go) need an identity of their own.
	for _, k := range []string{"GIT_AUTHOR", "GIT_COMMITTER"} {
		t.Setenv(k+"_NAME", "t")
		t.Setenv(k+"_EMAIL", "t@t")
	}
	gitT(t, root, "init", "-q")
	// The user's global git ignore must not hide a fixture file (1161).
	gitT(t, root, "config", "core.excludesFile", os.DevNull)
	files := map[string]string{
		".gitignore":                               "work/scratch/\n",
		"CLAUDE.md":                                "# p\n<!-- harness:begin -->\nSee `.claude/harness-spec.md`, `docs/` and `/implement`.\n<!-- harness:end -->\n",
		"docs/x.md":                                "x\n",
		".claude/harness-spec.md":                  "The spec cites `.claude/agents/verifier.md`.\n",
		".claude/skills/implement/SKILL.md":        "---\nname: implement\ndescription: one unit\n---\nbody\n",
		".claude/skills/executive/SKILL.md":        "---\nname: executive\ndescription: runs\ndisable-model-invocation: true\n---\nbody\n",
		".claude/skills/executive/references/r.md": "ref\n",
		".claude/skills/architect/SKILL.md":        "---\nname: architect\ndescription: plans\ndisable-model-invocation: true\n---\n`review-and-refresh <doc> --old <name>`\n",
		".claude/agents/verifier.md":               "---\nname: verifier\ndescription: checks\nmodel: inherit\ntools: Read, Grep\n---\nbody\n",
		".claude/output-styles/concise.md":         "---\nname: Concise\n---\nbe short\n",
		".claude/settings.json": `{"autoMemoryEnabled": false, "enableAllProjectMcpServers": false,
 "hooks": {"PreToolUse": [{"hooks": [{"type": "command", "command": "taco hook log", "async": true}]}],
  "Stop": [{"hooks": [{"type": "command", "command": "taco hook stop-gate", "timeout": 120}]}]},
 "permissions": {"allow": ["Bash(taco:*)"], "deny": []}}`,
		projectJSON: `{"prefix": "t", "stages": [{"name": "test", "run": "go test ./..."}], "own_key": 1, "sessions": ` + fixtureSessions + `}`,
	}
	for p, body := range files {
		write(t, filepath.Join(root, p), body, 0o644)
	}
	return root
}

func checkRun(t *testing.T, root string) (int, string) {
	t.Helper()
	code, out, _ := call(t, root, "check")
	return code, out
}

// setJSON sets key of the JSON object in file to raw ("" deletes it).
func setJSON(t *testing.T, root, file, key, raw string) {
	t.Helper()
	var m map[string]json.RawMessage
	b, err := os.ReadFile(filepath.Join(root, file))
	if err != nil || json.Unmarshal(b, &m) != nil {
		t.Fatalf("read %s: %v", file, err)
	}
	if raw == "" {
		delete(m, key)
	} else {
		m[key] = json.RawMessage(raw)
	}
	out, _ := json.Marshal(m)
	write(t, filepath.Join(root, file), string(out), 0o644)
}

func pjSet(key, raw string) func(t *testing.T, root string) {
	return func(t *testing.T, root string) { setJSON(t, root, projectJSON, key, raw) }
}

func settingsSet(key, raw string) func(t *testing.T, root string) {
	return func(t *testing.T, root string) { setJSON(t, root, settingsRel, key, raw) }
}

// ownHooks binds raw as the settings' hooks, and the manifest records them
// only when recorded (H.2).
func ownHooks(raw string, recorded bool) func(t *testing.T, root string) {
	return func(t *testing.T, root string) {
		setJSON(t, root, settingsRel, "hooks", raw)
		man := `{"hooks": {}}`
		if recorded {
			man = `{"hooks": ` + raw + `}`
		}
		write(t, filepath.Join(root, ".claude/harness-manifest.json"), man, 0o644)
	}
}

func put(rel, body string) func(t *testing.T, root string) {
	return func(t *testing.T, root string) { write(t, filepath.Join(root, rel), body, 0o644) }
}

// agentsN adds n read-only subagents beside the fixture's verifier.
func agentsN(n int) func(t *testing.T, root string) {
	return func(t *testing.T, root string) {
		for i := 0; i < n; i++ {
			name := "extra" + strconv.Itoa(i)
			write(t, filepath.Join(root, ".claude/agents/"+name+".md"), "---\nname: "+name+"\ndescription: d\nmodel: inherit\ntools: Read\n---\nbody\n", 0o644)
		}
	}
}

func sessionsWith(old, new string) func(t *testing.T, root string) {
	return pjSet("sessions", strings.Replace(fixtureSessions, old, new, 1))
}

func TestCheckGreen(t *testing.T) {
	isolate(t)
	root := checkFixture(t)
	code, out := checkRun(t, root)
	if code != exitOK || out != "OK check\n" {
		t.Fatalf("955 green on the fixture: exit %d, %q", code, out)
	}
	log, err := os.ReadFile(filepath.Join(root, "work", "scratch", "check.log"))
	if err != nil || !strings.Contains(string(log), "caps always-on=4/240 rules=0/7 agents=1") {
		t.Fatalf("955 the caps summary goes to the log: %q %v", log, err)
	}
}

func TestCheckHelp(t *testing.T) {
	isolate(t)
	if code, out, _ := call(t, t.TempDir(), "check", "--help"); code != exitOK || !strings.HasPrefix(out, "usage: taco check") {
		t.Errorf("1872 --help exits 0: exit %d, %q", code, out)
	}
	if code, out, errOut := call(t, t.TempDir(), "check", "--bogus"); code != exitUsage || out != "" || !strings.HasPrefix(errOut, "taco check: ") {
		t.Errorf("1873 an unknown option is a usage error: exit %d, %q, %q", code, out, errOut)
	}
}

func TestCheckCases(t *testing.T) {
	isolate(t)
	big := strings.Repeat("x\n", 121)
	cases := []struct {
		name   string
		mutate func(t *testing.T, root string)
		want   string // "" is green; else a substring of a finding
	}{
		{"956 a Read deny whose file is not ignored", settingsSet("permissions", `{"allow": ["Bash(taco:*)"], "deny": ["Read(.env)"]}`), ".env is not ignored"},
		{"958 autoMemoryEnabled turned on", settingsSet("autoMemoryEnabled", "true"), "`autoMemoryEnabled` is true"},
		{"960 permissions.allow emptied", settingsSet("permissions", `{"allow": [], "deny": []}`), "does not permit `taco`"},
		{"D3 a retired guard-shell binding fails, naming its fix", settingsSet("hooks", `{"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "taco hook guard-shell || exit 2"}]}], "Stop": [{"hooks": [{"command": "taco hook stop-gate"}]}]}`),
			"`PreToolUse` binds `taco hook guard-shell || exit 2`; that guard is retired: taco update removes it"},
		{"D3 a retired guard-writes binding fails, naming its fix", settingsSet("hooks", `{"PreToolUse": [{"matcher": "Edit|MultiEdit|Write|NotebookEdit", "hooks": [{"type": "command", "command": "taco hook guard-writes || exit 2"}]}], "Stop": [{"hooks": [{"command": "taco hook stop-gate"}]}]}`),
			"`PreToolUse` binds `taco hook guard-writes || exit 2`; that guard is retired: taco update removes it"},
		{"968 a hook event outside the harness set (FileChanged is unbound)", settingsSet("hooks", `{"FileChanged": [{"hooks": [{"command": "taco hook log", "async": true}]}]}`), "hook event `FileChanged`"},
		{"968b an unknown event name", settingsSet("hooks", `{"NoSuchEvent": [{"hooks": [{"command": "taco hook log", "async": true}]}]}`), "hook event `NoSuchEvent`"},
		{"G.1 an async log binding on PreToolUse and every bound event is green", settingsSet("hooks", `{"PreToolUse": [{"hooks": [{"type": "command", "command": "taco hook log", "async": true}]}],
 "SessionStart": [{"hooks": [{"command": "taco hook log", "async": true}, {"command": "taco hook baseline || exit 0"}]}], "Stop": [{"hooks": [{"command": "taco hook stop-gate"}, {"command": "taco hook log", "async": true}]}],
 "SessionEnd": [{"hooks": [{"command": "taco hook log", "async": true, "timeout": 10}]}], "WorktreeRemove": [{"hooks": [{"command": "taco hook log", "async": true}]}]}`), ""},
		{"G.1 a sync log binding on PreToolUse still needs || exit 2", settingsSet("hooks", `{"PreToolUse": [{"hooks": [{"command": "taco hook log"}]}]}`), "does not end `|| exit 2`"},
		{"G.1 an async stop gate cannot block", settingsSet("hooks", `{"Stop": [{"hooks": [{"command": "taco hook stop-gate", "async": true}]}]}`), "only `taco hook log` runs async"},
		{"G.1 only baseline may end || exit 0", settingsSet("hooks", `{"Stop": [{"hooks": [{"command": "taco hook stop-gate || exit 0"}]}]}`), "only baseline and permit may end `|| exit 0`"},
		{"970 a binding naming a hook taco does not know", settingsSet("hooks", `{"PreToolUse": [{"hooks": [{"command": "taco hook nosuch || exit 2"}]}]}`), "binds `taco hook nosuch || exit 2`"},
		{"970b a binding the manifest records that is not taco hook", ownHooks(`{"PreToolUse": [{"hooks": [{"command": "sh \"${CLAUDE_PROJECT_DIR}/.claude/hooks/own-shell.sh\" || exit 2"}]}]}`, true), "a binding is `taco hook <name>`"},
		{"H.2 a project's three own bindings are the project's", func(t *testing.T, root string) {
			for _, n := range []string{"adapt-hook", "deny-generated-writes", "own-shell", "stop-sound"} {
				put(".cursor/hooks/"+n+".sh", "exit 0\n")(t, root)
			}
			ownHooks(`{"PreToolUse": [{"matcher": "Edit|Write", "hooks": [{"type": "command", "command": "sh \"${CLAUDE_PROJECT_DIR}/.cursor/hooks/adapt-hook.sh\" \"${CLAUDE_PROJECT_DIR}/.cursor/hooks/deny-generated-writes.sh\" --event PreToolUse || exit 2"}]},
		  {"matcher": "Bash", "hooks": [{"type": "command", "command": "sh \"${CLAUDE_PROJECT_DIR}/.cursor/hooks/adapt-hook.sh\" \"${CLAUDE_PROJECT_DIR}/.cursor/hooks/own-shell.sh\" --event PreToolUse || exit 2"}]},
		  {"hooks": [{"type": "command", "command": "taco hook log", "async": true}]}],
		  "Stop": [{"hooks": [{"type": "command", "command": "sh \"${CLAUDE_PROJECT_DIR}/.cursor/hooks/stop-sound.sh\""}, {"command": "taco hook stop-gate"}]}]}`, false)(t, root)
		}, ""},
		{"an own binding to a missing script fails", ownHooks(`{"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "sh \"${CLAUDE_PROJECT_DIR}/.claude/hooks/own-shell.sh\" || exit 2"}]},
			  {"hooks": [{"type": "command", "command": "taco hook log", "async": true}]}], "Stop": [{"hooks": [{"command": "taco hook stop-gate"}]}]}`, false),
			"`PreToolUse` binds `sh \"${CLAUDE_PROJECT_DIR}/.claude/hooks/own-shell.sh\" || exit 2`, but .claude/hooks/own-shell.sh is absent: every matching call fails; remove the binding or restore the file"},
		{"an unbraced, unquoted own binding to a missing script fails", ownHooks(`{"Stop": [{"hooks": [{"command": "sh $CLAUDE_PROJECT_DIR/hooks/stop.sh"}, {"command": "taco hook stop-gate"}]}]}`, false), "hooks/stop.sh is absent"},
		{"an own binding to a present script passes", func(t *testing.T, root string) {
			ownHooks(`{"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "sh \"${CLAUDE_PROJECT_DIR}/.claude/hooks/own-shell.sh\" || exit 2"}]},
			  {"hooks": [{"type": "command", "command": "taco hook log", "async": true}]}], "Stop": [{"hooks": [{"command": "taco hook stop-gate"}]}]}`, false)(t, root)
			put(".claude/hooks/own-shell.sh", "exit 0\n")(t, root)
		}, ""},
		{"stop-gate unbound fails", settingsSet("hooks", `{"PreToolUse": [{"hooks": [{"type": "command", "command": "taco hook log", "async": true}]}]}`), "`taco hook stop-gate` is not bound on Stop"},
		{"stop-gate bound on the wrong event fails", settingsSet("hooks", `{"PreToolUse": [{"hooks": [{"type": "command", "command": "taco hook log", "async": true}]}], "SessionStart": [{"hooks": [{"command": "taco hook stop-gate"}]}]}`), "`taco hook stop-gate` is not bound on Stop"},
		{"H.2 an own PreToolUse binding without || exit 2", ownHooks(`{"PreToolUse": [{"hooks": [{"command": "sh own-guard.sh"}]}]}`, false), "guard `sh own-guard.sh` does not end `|| exit 2`"},
		{"H.2 an own binding on an event outside the set", ownHooks(`{"FileChanged": [{"hooks": [{"command": "sh own.sh"}]}]}`, false), "hook event `FileChanged`"},
		{"H.2 a taco hook binding with a wrong name, unrecorded", ownHooks(`{"PreToolUse": [{"hooks": [{"command": "taco hook guard-shel || exit 2"}]}]}`, false), "binds `taco hook guard-shel || exit 2`"},
		{"H.2 a payload binding edited in place", ownHooks(`{"Stop": [{"hooks": [{"command": "taco hook stop-gate --fast"}]}]}`, false), "a binding is `taco hook <name>`"},
		{"974 memory and MCP flags dropped", func(t *testing.T, root string) {
			setJSON(t, root, settingsRel, "autoMemoryEnabled", "")
			setJSON(t, root, settingsRel, "enableAllProjectMcpServers", "")
		}, "`enableAllProjectMcpServers` is absent"},
		{"976 a settings.json of two JSON values", put(settingsRel, "{} {}"), "more than one JSON value"},
		{"983 a SKILL.md body past 120 lines", put(".claude/skills/implement/SKILL.md", "---\nname: implement\ndescription: d\n---\n"+big), "SKILL.md body is 121 lines, hard cap 120"},
		{"984 an output style past 60 lines", put(".claude/output-styles/concise.md", big), "output style is 121 lines, hard cap 60"},
		{"985 a cited path that does not exist", put("CLAUDE.md", "<!-- harness:begin -->\n`docs/gone.md`\n<!-- harness:end -->\n"), "CLAUDE.md:2: cites `docs/gone.md`"},
		{"985b a missing path in a reference is a warn, not a finding", put(".claude/skills/executive/references/r.md", "`work/roadmap.md`\n"), ""},
		{"985c a missing path in harness-spec is a warn", put(".claude/harness-spec.md", "`work/roadmap.md`\n"), ""},
		{"985e A5: a rule citing the optional .claude/customizations.md is green without it", put(".claude/rules/harness.md", "---\npaths: .claude/**\n---\nLog it in `.claude/customizations.md`.\n"), ""},
		{"985d a missing path in an agent is a finding", put(".claude/agents/verifier.md", "---\nname: verifier\ndescription: d\nmodel: inherit\ntools: Read\n---\n`docs/gone.md`\n"), "cites `docs/gone.md`"},
		{"986 a procedure the harness does not ship", put(".claude/harness-spec.md", "run `/nosuch`\n"), "names `/nosuch`"},
		{"988 a typed-prompt-only skill that lost disable-model-invocation", put(".claude/skills/executive/SKILL.md", "---\nname: executive\ndescription: d\n---\n"), "disable-model-invocation: true"},
		{"B.2 the onboard skill without disable-model-invocation", put(".claude/skills/onboard/SKILL.md", "---\nname: onboard\ndescription: d\n---\n"), ".claude/skills/onboard/SKILL.md: is launched only by a typed prompt"},
		{"B.3 the update skill without disable-model-invocation", put(".claude/skills/update/SKILL.md", "---\nname: update\ndescription: d\n---\n"), ".claude/skills/update/SKILL.md: is launched only by a typed prompt"},
		{"B.2 the onboard skill with disable-model-invocation is green", put(".claude/skills/onboard/SKILL.md", "---\nname: onboard\ndescription: d\ndisable-model-invocation: true\n---\n"), ""},
		{"990 the always-on set past 240 lines", func(t *testing.T, root string) {
			for _, n := range []string{"a", "b", "c"} {
				write(t, filepath.Join(root, ".claude/rules/"+n+".md"), strings.Repeat("x\n", 80), 0o644)
			}
		}, "always-on set is 244 lines"},
		{"L.2 five subagents pass: no subagent cap", agentsN(4), ""},
		{"992 a CLAUDE.md with no harness:end marker", put("CLAUDE.md", "<!-- harness:begin -->\n"), "1 `<!-- harness:begin` and 0"},
		{"994 a CLAUDE.md with two harness:begin markers", put("CLAUDE.md", "<!-- harness:begin -->\n<!-- harness:begin -->\n<!-- harness:end -->\n"), "2 `<!-- harness:begin` and 1"},
		{"995 a CLAUDE.md whose markers are reversed", put("CLAUDE.md", "<!-- harness:end -->\n<!-- harness:begin -->\n"), "CLAUDE.md:1: `<!-- harness:end -->` comes before"},
		{"1000 a project.json prefix herdr cannot carry", pjSet("prefix", `"Bad-Prefix"`), "`prefix` is \"Bad-Prefix\""},
		{"1002 UC2: a build_order outside the root", pjSet("build_order", `"../x.md"`), "`build_order` is"},
		{"1004 UC2: a build_order that is not a string", pjSet("build_order", `3`), "`build_order` is 3"},
		{"1002b a build_order inside the root is green", pjSet("build_order", `"work/v0.0.1-build-order.md"`), ""},
		{"1006 a stage declared twice", pjSet("stages", `[{"name": "a", "run": "x"}, {"name": "a", "run": "y"}]`), "stage name `a` is declared twice"},
		{"1008 a stage named after a board stage", pjSet("stages", `[{"name": "harness", "run": "x"}]`), "stage name `harness` is reserved"},
		{"1012 a stage whose fast is not a boolean", pjSet("stages", `[{"name": "a", "run": "x", "fast": "yes"}]`), "stage `a`: `fast` is yes"},
		{"1022 a no_progress_hours that is not a whole number", pjSet("no_progress_hours", `1.5`), "`no_progress_hours` is 1.5"},
		{"1024 a negative no_progress_hours", pjSet("no_progress_hours", `-1`), "`no_progress_hours` is -1"},
		{"a refresh_units that is not a whole number", pjSet("refresh_units", `1.5`), "`refresh_units` is 1.5"},
		{"a negative refresh_units", pjSet("refresh_units", `-1`), "`refresh_units` is -1"},
		{"a refresh_units of 0 (the count off) is valid", pjSet("refresh_units", `0`), ""},
		{"D6 a long_unit that is a number other than 0", pjSet("long_unit", `5`), "`long_unit` is 5"},
		{"D6 a long_unit with a negative line", pjSet("long_unit", `{"ctx": 1, "hours": -1}`), "`long_unit` is "},
		{"D6 a long_unit with a fractional ctx", pjSet("long_unit", `{"ctx": 1.5}`), "`long_unit` is "},
		{"D6 a long_unit with an unknown line", pjSet("long_unit", `{"tokens": 1}`), "`long_unit` is "},
		{"D6 a long_unit of 0 (LONG off) is valid", pjSet("long_unit", `0`), ""},
		{"D6 a long_unit object is valid", pjSet("long_unit", `{"ctx": 150000, "hours": 2.5}`), ""},
		{"D6 a new_unit_default that is not a bool", pjSet("new_unit_default", `"yes"`), "`new_unit_default` is "},
		{"D6 a new_unit_default false is valid", pjSet("new_unit_default", `false`), ""},
		{"1028 a no_progress_hours of 0 (the stop off) is valid", pjSet("no_progress_hours", `0`), ""},
		{"format is no longer required, and a bad one is not read", pjSet("format", `7`), ""},
		{"1043 an unparseable project.json", put(projectJSON, "{"), "not one JSON object"},
		{"1045 a children that is not an object", pjSet("children", `[]`), "`children` is []"},
		{"1047 a child path at or above the root", pjSet("children", `{"up": ".."}`), "is the root or above it"},
		{"1049 UO-I4: a child path below the root", pjSet("children", `{"low": "sub/child"}`), "resolves below the root"},
		{"1051 a child path holding a newline", pjSet("children", `{"nl": "../a\nb"}`), "it must be a one-line path"},
		{"1056 a child_harness entry of {entry, kickoff_dir, board} keeps it green", func(t *testing.T, root string) {
			setJSON(t, root, projectJSON, "children", `{"kid": "../kid"}`)
			setJSON(t, root, projectJSON, "child_harness", `{"kid": {"entry": "/ready", "kickoff_dir": "work/scratch", "board": "make check"}}`)
		}, ""},
		{"1057 a child_harness naming no child", pjSet("child_harness", `{"kid": {"entry": "/ready", "kickoff_dir": "k", "board": "true"}}`), "names no `children` entry"},
		{"1059 a child_harness entry missing its kickoff_dir", func(t *testing.T, root string) {
			setJSON(t, root, projectJSON, "children", `{"kid": "../kid"}`)
			setJSON(t, root, projectJSON, "child_harness", `{"kid": {"entry": "/ready", "board": "true"}}`)
		}, "it must be exactly {entry, kickoff_dir, board}"},
		{"a child_harness entry with no board", func(t *testing.T, root string) {
			setJSON(t, root, projectJSON, "children", `{"kid": "../kid"}`)
			setJSON(t, root, projectJSON, "child_harness", `{"kid": {"entry": "/ready", "kickoff_dir": "k"}}`)
		}, "it must be exactly {entry, kickoff_dir, board}"},
		{"a child_harness board that is no command", func(t *testing.T, root string) {
			setJSON(t, root, projectJSON, "children", `{"kid": "../kid"}`)
			setJSON(t, root, projectJSON, "child_harness", `{"kid": {"entry": "/ready", "kickoff_dir": "k", "board": " "}}`)
		}, "`child_harness.kid.board` is"},
		{"1061 a child_harness entry that is not a slash command", func(t *testing.T, root string) {
			setJSON(t, root, projectJSON, "children", `{"kid": "../kid"}`)
			setJSON(t, root, projectJSON, "child_harness", `{"kid": {"entry": "ready", "kickoff_dir": "k", "board": "true"}}`)
		}, "`child_harness.kid.entry` is"},
		{"1063 a child_harness kickoff_dir climbing out of the child", func(t *testing.T, root string) {
			setJSON(t, root, projectJSON, "children", `{"kid": "../kid"}`)
			setJSON(t, root, projectJSON, "child_harness", `{"kid": {"entry": "/ready", "kickoff_dir": "../k", "board": "true"}}`)
		}, "`child_harness.kid.kickoff_dir` is"},
		{"1068 a reviewers entry naming an installed agent keeps it green", pjSet("reviewers", `[{"agent": "verifier", "paths": ["docs/"]}]`), ""},
		{"1069 a reviewers entry naming no agent file", pjSet("reviewers", `[{"agent": "nobody", "paths": ["docs/"]}]`), "reviewers[0].agent is"},
		{"1071 a reviewers entry with no paths", pjSet("reviewers", `[{"agent": "verifier", "paths": []}]`), "reviewers[0].paths is"},
		{"1073 a reviewers entry with an extra key", pjSet("reviewers", `[{"agent": "verifier", "paths": ["docs/"], "x": 1}]`), "it must be exactly {agent, paths}"},
		{"1076 a project.json with no sessions", pjSet("sessions", ""), "`sessions` is absent"},
		{"1078 a session role missing", sessionsWith(`"quick": {"headless": false, "model": "m", "effort": "low", "mode": "auto", "use": "small"}`, `"extra_quick_gone": null`), "`sessions.quick` is missing"},
		{"1080 an empty sessions", pjSet("sessions", `{}`), "`sessions.executive` is missing"},
		{"1082 an effort the CLI does not take", sessionsWith(`"effort": "low"`, `"effort": "turbo"`), "`sessions.quick.effort` is turbo"},
		{"1084 a model name with a space", sessionsWith(`"model": "m", "effort": "low"`, `"model": "m x", "effort": "low"`), "`sessions.quick.model` is m x"},
		{"1086 a mode other than plan or auto", sessionsWith(`"mode": "auto", "use": "small"`, `"mode": "yolo", "use": "small"`), "`sessions.quick.mode` is yolo"},
		{"1090 a session role taco session does not know", sessionsWith(`"quick":`, `"wizard": {"model": "m", "effort": "low", "mode": "auto", "use": "w"}, "quick":`), "`sessions.wizard` is not a role"},
		{"1092 a session role with no use line", sessionsWith(`"use": "small"`, `"use": " "`), "`sessions.quick.use` is"},
		{"1119 green without sessions.deploy", nil, ""},
		{"1123 green with sessions.deploy in auto mode", sessionsWith(`"quick":`, `"deploy": {"model": "m", "effort": "low", "mode": "auto", "use": "ships"}, "quick":`), ""},
		{"1126 V184 sessions.deploy in default mode", sessionsWith(`"quick":`, `"deploy": {"model": "m", "effort": "low", "mode": "default", "use": "ships"}, "quick":`), "`sessions.deploy.mode` is default; plan or auto (no session runs in default: a unit asks the developer by `taco stop needs-human`"},
		{"1127 V184 a unit tier in default mode", sessionsWith(`"mode": "auto", "use": "small"`, `"mode": "default", "use": "small"`), "`sessions.quick.mode` is default; plan or auto"},
		{"D8 green with a unit tier headless", sessionsWith(`"mode": "auto", "use": "small"`, `"mode": "auto", "use": "small", "headless": true`), ""},
		{"D8 headless on a tier in plan mode", sessionsWith(`"mode": "auto", "use": "small"`, `"mode": "plan", "use": "small", "headless": true`), "`sessions.quick.headless` is true on mode plan"},
		{"D8 headless on the executive", sessionsWith(`"use": "runs"`, `"use": "runs", "headless": true`), "`sessions.executive.headless` is true"},
		{"D8 headless on the architect", sessionsWith(`"use": "drafts"`, `"use": "drafts", "headless": true`), "`sessions.architect.headless` is true"},
		{"D1 green with a unit tier window", sessionsWith(`"mode": "auto", "use": "small"`, `"mode": "auto", "use": "small", "window": 150000`), ""},
		{"D1 window on the executive", sessionsWith(`"use": "runs"`, `"use": "runs", "window": 150000`), "`sessions.executive.window` is set"},
		{"D1 window on the architect", sessionsWith(`"use": "drafts"`, `"use": "drafts", "window": 150000`), "`sessions.architect.window` is set"},
		{"D1 window zero", sessionsWith(`"use": "small"`, `"use": "small", "window": 0`), "`sessions.quick.window` is 0; a whole number"},
		{"D1 window under Claude Code's least", sessionsWith(`"use": "small"`, `"use": "small", "window": 60000`), "`sessions.quick.window` is 60000; a whole number of tokens, at least 100000"},
		{"D1 window fractional", sessionsWith(`"use": "small"`, `"use": "small", "window": 150000.5`), "`sessions.quick.window` is 150000.5; a whole number"},
		{"D1 window a string", sessionsWith(`"use": "small"`, `"use": "small", "window": "60k"`), "`sessions.quick.window` is 60k; a whole number"},
		{"D8 headless not a boolean", sessionsWith(`"use": "small"`, `"use": "small", "headless": "yes"`), "`sessions.quick.headless` is yes"},
		{"1140 a reviewer with no read-only tools line", put(".claude/agents/verifier.md", "---\nname: verifier\ndescription: d\nmodel: inherit\ntools: Read, Edit\n---\n"), "reviewers are read-only"},
		{"1153 work/scratch/ dropped from .gitignore", put(".gitignore", "\n"), "work/scratch/probe is not ignored"},
		{"1157 an absent .claude/settings.local.json owes no ignore line", nil, ""},
		{"1161 an existing .claude/settings.local.json that is not ignored", put(localJSON, "{}"), ".claude/settings.local.json is not ignored"},
		{"1182 a home-directory Read deny needs no .gitignore line", settingsSet("permissions", `{"allow": ["Bash(taco:*)"], "deny": ["Read(~/.aws/credentials)", "Read(/etc/secret)"]}`), ""},
		{"1187 a settings.json with no deny is green", settingsSet("permissions", `{"allow": ["Bash(taco:*)"]}`), ""},
		{"a project's own unknown key passes", pjSet("my_key", `{"any": [1]}`), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := checkFixture(t)
			if c.mutate != nil {
				c.mutate(t, root)
			}
			code, out := checkRun(t, root)
			if c.want == "" {
				if code != exitOK || out != "OK check\n" {
					t.Fatalf("want green: exit %d, %q", code, out)
				}
				return
			}
			if code != exitFail || !strings.Contains(out, c.want) || !strings.Contains(out, "FAIL check: ") {
				t.Fatalf("want a finding naming %q: exit %d, %q", c.want, code, out)
			}
		})
	}
}

// D4's warning rows: each seeded alone, each seen with its paste line, the
// board left green and the warning in check.log.
func TestCheckAuditWarnings(t *testing.T) {
	isolate(t)
	cases := []struct {
		name       string
		mutate     func(t *testing.T, root string)
		msg, paste string
	}{
		{"autoMode in settings.json", settingsSet("autoMode", `{"environment": ["x"]}`), "`autoMode` is ignored", `move the "autoMode" block into ${CLAUDE_CONFIG_DIR:-~/.claude}/settings.json`},
		{"autoMode in settings.local.json", put(localJSON, `{"autoMode": {"environment": ["x"]}}`), localJSON + ": `autoMode` is ignored", `"autoMode" block`},
		{"defaultMode auto", settingsSet("permissions", `{"allow": ["Bash(taco:*)"], "defaultMode": "auto"}`), "`permissions.defaultMode` auto does not take effect", `delete "defaultMode"; taco session passes --permission-mode`},
		{"defaultMode bypassPermissions in settings.local.json", put(localJSON, `{"permissions": {"defaultMode": "bypassPermissions"}}`), "`permissions.defaultMode` bypassPermissions", `delete "defaultMode"`},
		{"a /abs/path rule meant as //abs/path", settingsSet("permissions", `{"allow": ["Bash(taco:*)", "Read(/tmp/x/**)"]}`), "`Read(/tmp/x/**)` is anchored at the project root", `"Read(//tmp/x/**)"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := checkFixture(t)
			write(t, filepath.Join(root, ".gitignore"), "work/scratch/\n.claude/settings.local.json\n.env\n", 0o644)
			c.mutate(t, root)
			fs := projectAudit(root)
			if len(fs) != 1 || fs[0].fail || !strings.Contains(fs[0].where+": "+fs[0].msg, c.msg) || !strings.Contains(fs[0].paste, c.paste) {
				t.Fatalf("want one warning %q with paste %q: %+v", c.msg, c.paste, fs)
			}
			code, out := checkRun(t, root)
			log := read(t, filepath.Join(root, "work", "scratch", "check.log"))
			if code != exitOK || out != "OK check\n" || !strings.Contains(log, "; paste: "+fs[0].paste) {
				t.Fatalf("a warning leaves the board green and reaches the log: exit %d, %q, log %q", code, out, log)
			}
		})
	}
	root := checkFixture(t)
	setJSON(t, root, settingsRel, "permissions", `{"allow": ["Bash(taco:*)", "Read(//tmp/x)", "Read(/docs/x)"], "deny": ["Read(.env)", "Edit(.env)"]}`)
	if fs := projectAudit(root); len(fs) != 0 {
		t.Errorf("the clean forms warn nothing: %+v", fs)
	}
}

// 1037, 1039: the manifest decides which files under the ownable folders are
// the harness's.
func TestCheckManifestOwnership(t *testing.T) {
	isolate(t)
	root := checkFixture(t)
	write(t, filepath.Join(root, ".claude/skills/mine/SKILL.md"), "no frontmatter\n", 0o644)
	write(t, filepath.Join(root, ".claude/agents/mine.md"), "no frontmatter\n", 0o644)
	manifest := func(files ...string) {
		b, _ := json.Marshal(map[string]any{"files": files})
		write(t, filepath.Join(root, ".claude/harness-manifest.json"), string(b), 0o644)
	}
	manifest(".claude/skills/implement/SKILL.md", ".claude/skills/executive/SKILL.md", ".claude/agents/verifier.md")
	if code, out := checkRun(t, root); code != exitOK {
		t.Errorf("1037 a project's own skills and agents the manifest does not list are not checked: exit %d, %q", code, out)
	}
	manifest(".claude/skills/implement/SKILL.md", ".claude/skills/executive/SKILL.md", ".claude/agents/verifier.md", ".claude/skills/mine/SKILL.md")
	if code, out := checkRun(t, root); code != exitFail || !strings.Contains(out, ".claude/skills/mine/SKILL.md: no frontmatter block") {
		t.Errorf("1039 and one the manifest lists is a harness file again: exit %d, %q", code, out)
	}
}

// 1189: every case above starts from a fresh fixture, so the restore case is
// the fixture itself staying green after a run (idempotent: a second run
// changes nothing it reads).
func TestCheckRestored(t *testing.T) {
	isolate(t)
	root := checkFixture(t)
	checkRun(t, root)
	if code, out := checkRun(t, root); code != exitOK || out != "OK check\n" {
		t.Fatalf("1189 a second run is green: exit %d, %q", code, out)
	}
}
