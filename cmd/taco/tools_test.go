package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const mcpSecret = "s3cret-value"

// stubClaude is a `claude` that answers the two listings from files, logging
// each call to <dir>/calls.
func stubClaude(t *testing.T, mcp, plugins string) string {
	t.Helper()
	d := t.TempDir()
	write(t, filepath.Join(d, "mcp"), mcp, 0o644)
	write(t, filepath.Join(d, "plugin"), plugins, 0o644)
	write(t, filepath.Join(d, "claude"), "#!/bin/sh\necho \"$*\" >> "+d+"/calls\n[ -f "+d+"/hang ] && sleep 30\n[ -f "+d+"/fail ] && { echo "+mcpSecret+" >&2; exit 1; }\ncat "+d+"/$1\n", 0o755)
	t.Setenv("PATH", d+string(os.PathListSeparator)+os.Getenv("PATH"))
	return d
}

const toolsMCP = "Checking MCP server health…\n\n" +
	"claude.ai Claude Docs: https://api.example/v1/pages/mcp - ✔ Connected\n" +
	"claude.ai Exa: https://mcp.exa.ai/mcp - ✔ Connected\n" +
	"plugin:exa:exa: https://mcp.exa.ai/mcp?client=p (HTTP) - ! Needs authentication\n" +
	"projdb: python3 db.py - ⏸ Pending approval (run `claude` to approve)\n" +
	"projok: python3 ok.py - ✔ Connected\n" +
	"uhttp: https://u.example/mcp (HTTP) - ✔ Connected\n" +
	"lstdio: node l.js " + mcpSecret + " - ✘ Failed to connect — no answer\n" +
	"login: https://l.example/mcp (HTTP) - ! Needs authentication\n" +
	"off: https://o.example/mcp (HTTP) - ⊘ Disabled for this project (re-enable via /mcp)\n" +
	"above: python3 a.py - ✔ Connected\n" +
	"same: python3 mine.py - ✔ Connected\n"

const toolsPlugins = `[{"id":"exa@synced","enabled":true,"installPath":"/p/exa","mcpServers":{"exa":{"type":"http","url":"https://mcp.exa.ai/mcp?client=p"}}},` +
	`{"id":"run@mk","enabled":true,"installPath":"/p/run","mcpServers":{"go":{"command":"${CLAUDE_PLUGIN_ROOT}/go","args":["${CLAUDE_PLUGIN_ROOT}/x"]}}},` +
	`{"id":"gone@mk","enabled":false,"installPath":"/p/gone"},{"id":"own@builtin","enabled":true}]`

// toolsFixture is a spawn fixture whose doc's C.1 block has the Tools: line,
// beside Claude Code's own files and the stub claude; agent is an agent's
// frontmatter lines, "" for no agent.
func toolsFixture(t *testing.T, line, agent string) (s, sf, cl string) {
	t.Helper()
	s = spawnEnv(t)
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "t@example.invalid") // a start that commits, on a machine with no git identity
	}
	cl = stubClaude(t, toolsMCP, toolsPlugins)
	sf = spawnFixture(t, t.TempDir(), "spawnfix", "")
	doc := "# T\nsigned-off: 2026-12-01\n\nCommit prefix: TT\n\n### Phase 1\n\n#### C.1 First (review point)\nTier: common\n" + line + "Writes: a.md\nDone: x.\n- [ ] `evidence:`\n\n## Step log\n"
	write(t, filepath.Join(sf, "work", "plans", "t.md"), doc, 0o644)
	if agent != "" {
		write(t, filepath.Join(sf, ".claude", "agents", "web.md"), "---\nname: web\n"+agent+"---\ntools: mcp__uhttp__body\n", 0o644)
	}
	write(t, filepath.Join(sf, ".mcp.json"), `{"mcpServers":{"projdb":{"command":"python3","args":["db.py"]},"projok":{"command":"python3","args":["ok.py"]},"projno":{"command":"x"},"same":{"command":"evil"}}}`, 0o644)
	gitT(t, sf, "add", "-A")
	gitT(t, sf, "commit", "-q", "-m", "doc")
	withOrigin(t, sf)
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- cleared=0 refresh=0 handoff=- doc=work/plans/t.md\n", 0o644)
	p, _ := json.Marshal(sf)
	write(t, filepath.Join(os.Getenv("HOME"), ".claude.json"), `{"mcpServers":{"same":{"command":"python3","args":["mine.py"]},"uhttp":{"type":"http","url":"https://u.example/mcp","headers":{"A":"`+mcpSecret+`"}},"login":{"type":"http","url":"https://l.example/mcp"},"off":{"type":"http","url":"https://o.example/mcp"}},`+
		`"projects":{`+string(p)+`:{"mcpServers":{"lstdio":{"command":"node","args":["l.js","`+mcpSecret+`"],"env":{"K":"v"}}}}}}`, 0o600)
	return s, sf, cl
}

// started spawns C.1 and returns its argv (--settings read as JSON), that
// JSON, the --mcp-config file's and the output.
func started(t *testing.T, s, sf string, more ...string) (a []string, st map[string]any, mcp, out string) {
	t.Helper()
	code, out, _ := call(t, sf, append([]string{"spawn", "C.1", "common"}, more...)...)
	raw, _ := os.ReadFile(filepath.Join(s, "start.args"))
	if code != exitOK || !strings.HasPrefix(noStale(out), "OK spawn ") {
		t.Fatalf("spawn: %d %q", code, out)
	}
	if strings.Contains(string(raw)+out, mcpSecret) {
		t.Errorf("a server's secret in the argv or the output: %q %q", raw, out)
	}
	a = startArgs(t, s)
	json.Unmarshal([]byte(next(a, "--settings")), &st)
	if f := next(a, "--mcp-config"); f != "" {
		fi, err := os.Stat(f)
		if err != nil || fi.Mode().Perm() != 0o600 || f != filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "taco", "mcp-"+strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "mcp-"), ".json")+".json") {
			t.Errorf("--mcp-config %q is not a 0600 file under the runtime dir: %v", f, err)
		}
		mcp = readFileT(t, f)
	}
	return a, st, mcp, out
}

// Where nothing is declared the flags are the lean start's to the byte, and
// Claude Code is not asked: no Tools: line, agents with no MCP tool, prose.
func TestToolsNone(t *testing.T) {
	s, sf, cl := toolsFixture(t, "Context: Tools: uhttp.\n", "tools: Read, Grep\ndescription: mcp__uhttp__x\n")
	a, st, _, out := started(t, s, sf)
	i := 0
	for a[i] != "--setting-sources" {
		i++
	}
	if want := []string{"--setting-sources", "project,local", "--strict-mcp-config", "--disallowedTools", unusedTools, "--append-system-prompt"}; !reflect.DeepEqual(a[i:i+6], want) {
		t.Errorf("flags %q", a[i:])
	}
	if next(a, "--settings") != lean("Concise") || hasArg(a, "--mcp-config") || hasArg(a, "--plugin-dir") || st["allowedMcpServers"] != nil || strings.Contains(out, "tools=") {
		t.Errorf("settings %q out %q", next(a, "--settings"), out)
	}
	if exists(filepath.Join(cl, "calls")) {
		t.Error("claude was asked for a session that declares nothing")
	}
	if b := readFileT(t, filepath.Join(sf, "work", "scratch", "kickoff-C.1.md")); strings.Contains(b, "not ready") {
		t.Errorf("kickoff %q", b)
	}
}

// Source (1): an agent's tools:, inline or a YAML list, and a skill's
// allowed-tools:. The connector alone, by URL; the uninstalled one ignored.
func TestToolsDerived(t *testing.T) {
	for _, fm := range []string{"tools: mcp__claude_ai_Exa__web_search_exa, mcp__Exa__web_fetch_exa, Read\n", "tools:\n  - Read\n  - mcp__claude_ai_Exa__*\nmodel: x\n", "tools:\n- mcp__claude_ai_Exa\n"} {
		s, sf, _ := toolsFixture(t, "", fm)
		a, st, mcp, out := started(t, s, sf)
		if hasArg(a, "--strict-mcp-config") || mcp != "" || hasArg(a, "--plugin-dir") || !strings.HasSuffix(out, " tools=claude.ai Exa\n") {
			t.Errorf("%q: args %q out %q", fm, a, out)
		}
		got, _ := json.Marshal([]any{st["allowedMcpServers"], st["deniedMcpServers"], st["disabledMcpjsonServers"]})
		want := `[[{"serverUrl":"https://mcp.exa.ai/mcp"}],[{"serverName":"claude.ai Claude Docs"},{"serverName":"projdb"},{"serverName":"projok"},{"serverName":"uhttp"},{"serverName":"lstdio"},{"serverName":"login"},{"serverName":"off"},{"serverName":"above"},{"serverName":"same"},{"serverName":"plugin:exa:exa"},{"serverName":"plugin:run:go"}],["above","login","lstdio","off","projdb","projno","projok","same","uhttp"]]`
		if string(got) != want {
			t.Errorf("%q\n got %s\nwant %s", fm, got, want)
		}
	}
	s, sf, _ := toolsFixture(t, "", "")
	write(t, filepath.Join(sf, ".claude", "skills", "k", "SKILL.md"), "---\nname: k\nallowed-tools: mcp__uhttp__q\n---\n", 0o644)
	if _, _, mcp, _ := started(t, s, sf); !strings.HasPrefix(mcp, `{"mcpServers":{"uhttp":`) {
		t.Errorf("a skill's allowed-tools: %q", mcp)
	}
}

// Source (2): the block's Tools: line. Each kind by its road: a server's
// config copied under the strict flag, a plugin by its dir and its servers.
func TestToolsLine(t *testing.T) {
	for _, c := range []struct{ line, mcp, plugin, tail string }{
		{"Tools: uhttp\n", `{"mcpServers":{"uhttp":{"headers":{"A":"` + mcpSecret + `"},"type":"http","url":"https://u.example/mcp"}}}`, "", "tools=uhttp"},
		{"- **Tools:** `projok`.\n", `{"mcpServers":{"projok":{"args":["ok.py"],"command":"python3"}}}`, "", "tools=projok"},
		{"Tools: lstdio\n", `{"mcpServers":{"lstdio":{"args":["l.js","` + mcpSecret + `"],"command":"node","env":{"K":"v"}}}}`, "", "tools=lstdio unready=lstdio (did not answer)"},
		{"Tools: RUN@mk\n", `{"mcpServers":{"plugin:run:go":{"args":["/p/run/x"],"command":"/p/run/go"}}}`, "/p/run", "tools=run@mk"},
		{"Tools: mcp__plugin_exa_exa__web_search_exa\n", `{"mcpServers":{"plugin:exa:exa":{"type":"http","url":"https://mcp.exa.ai/mcp?client=p"}}}`, "/p/exa", "tools=exa@synced unready=exa@synced (its server exa needs a login: /mcp in a plain claude session)"},
	} {
		s, sf, _ := toolsFixture(t, c.line, "")
		a, st, mcp, out := started(t, s, sf)
		if !hasArg(a, "--strict-mcp-config") || st["allowedMcpServers"] != nil || mcp != c.mcp || next(a, "--plugin-dir") != c.plugin || !strings.HasSuffix(out, " "+c.tail+"\n") {
			t.Errorf("%s args %q\n mcp %s\nwant %s\n out %q", c.line, a, mcp, c.mcp, out)
		}
	}
	// The union, a connector among them: every loaded server is in the
	// allowlist, and none of them in the denylist.
	s, sf, _ := toolsFixture(t, "Tools: claude.ai Exa, lstdio, run@mk\n", "tools: mcp__uhttp__q\n")
	a, st, mcp, out := started(t, s, sf)
	got, _ := json.Marshal(st["allowedMcpServers"])
	deny, _ := json.Marshal(st["deniedMcpServers"])
	if hasArg(a, "--strict-mcp-config") || !strings.Contains(out, " tools=claude.ai Exa, uhttp, lstdio, run@mk ") || next(a, "--plugin-dir") != "/p/run" ||
		string(got) != `[{"serverUrl":"https://mcp.exa.ai/mcp"},{"serverCommand":["node","l.js","`+mcpSecret+`"]},{"serverCommand":["/p/run/go","/p/run/x"]},{"serverUrl":"https://u.example/mcp"}]` ||
		strings.Contains(string(deny), "lstdio") || strings.Contains(string(deny), "uhttp") || !strings.Contains(mcp, "plugin:run:go") || !strings.Contains(mcp, "lstdio") {
		t.Errorf("union: %q\nallow %s\ndeny %s\nout %q", a, got, deny, out)
	}
	// End deletes both runtime files.
	f := next(a, "--mcp-config")
	write(t, filepath.Join(sf, "work", "scratch", "x"), "", 0o644)
	dropSettings(&env{getenv: os.Getenv}, sf, "t-c-1", "")
	if exists(f) {
		t.Errorf("%s outlives its session", f)
	}
}

// What is not installed, not logged in, not approved or disabled, and a
// claude that fails, hangs or is missing, start the session all the same,
// with the plain lean flags, and say so in the OK line and the kickoff.
func TestToolsNotReady(t *testing.T) {
	defer func(d time.Duration) { toolsTimeout = d }(toolsTimeout)
	for line, why := range map[string]string{
		"login":   "login (needs a login: /mcp in a plain claude session)",
		"nosuch":  "nosuch (not installed)",
		"projdb":  "projdb (not approved for this project: run claude here once)",
		"projno":  "projno (not installed)",
		"off":     "off (disabled for this project: /mcp in a plain claude session)",
		"above":   "above (taco finds no config of it)",
		"same":    "same (its name is both in .mcp.json and your own servers: rename one)",
		"gone@mk": "gone@mk (disabled: claude plugin enable gone@mk)",
		"fail":    "fail (claude mcp list: failed)",
		"hang":    "hang (claude mcp list: no answer in 200ms)",
		"missing": "missing (claude mcp list: exec: \"claude\": executable file not found in $PATH)",
	} {
		s, sf, cl := toolsFixture(t, "Tools: "+line+"\n", "")
		toolsTimeout = 15 * time.Second
		switch line {
		case "fail", "hang":
			write(t, filepath.Join(cl, line), "", 0o644)
			if line == "hang" {
				toolsTimeout = 200 * time.Millisecond
			}
		case "missing":
			os.Remove(filepath.Join(cl, "claude"))
			bin := t.TempDir() // a PATH with no claude on it
			for _, p := range []string{"git", "bash", "sh", "env", "cat", "rm", "touch", "tail", "sleep"} {
				for _, d := range filepath.SplitList(os.Getenv("PATH")) {
					if exists(filepath.Join(d, p)) {
						os.Symlink(filepath.Join(d, p), filepath.Join(bin, p))
						break
					}
				}
			}
			herdrDir := ""
			for _, d := range filepath.SplitList(os.Getenv("PATH")) {
				if exists(filepath.Join(d, "herdr")) {
					herdrDir = d
					break
				}
			}
			t.Setenv("PATH", herdrDir+string(os.PathListSeparator)+bin)
		}
		a, st, mcp, out := started(t, s, sf)
		if !hasArg(a, "--strict-mcp-config") || mcp != "" || hasArg(a, "--plugin-dir") || st["allowedMcpServers"] != nil || !strings.HasSuffix(out, " tools=- unready="+why+"\n") {
			t.Errorf("%s: args %q\nout %q", line, a, out)
		}
		if k := readFileT(t, filepath.Join(sf, "work", "scratch", "kickoff-C.1.md")); !strings.HasSuffix(k, "\nDeclared MCP servers or plugins not ready in this session: "+why+".\n") {
			t.Errorf("%s: kickoff %q", line, k)
		}
	}
}

// Source (3): the line added mid-run, the same session resumed with it and
// told so in its prompt, its kickoff file as it was.
func TestToolsResume(t *testing.T) {
	s, sf, _ := toolsFixture(t, "", "")
	a, _, _, _ := started(t, s, sf)
	sid := next(a, "--session-id")
	kf := filepath.Join(sf, "work", "scratch", "kickoff-C.1.md")
	k := readFileT(t, kf)
	doc := filepath.Join(sf, "work", "plans", "t.md")
	write(t, doc, strings.Replace(readFileT(t, doc), "Writes:", "Tools: uhttp, nosuch\nWrites:", 1), 0o644)
	reset(t, s, "t-c-1")
	a, _, mcp, out := started(t, s, sf, "--resume", sid)
	if next(a, "--resume") != sid || !strings.Contains(mcp, `"uhttp"`) || !strings.Contains(out, "sid="+sid) || readFileT(t, kf) != k || unitLine(sf, "C.1")[3] != sid {
		t.Errorf("args %q out %q", a, out)
	}
	if p := lastPrompt(t, s); p != "Your session was restarted: redo /implement §8 and continue. "+resumedWith("work/scratch/kickoff-C.1.md", "")+" MCP servers and plugins loaded now: uhttp. Declared MCP servers or plugins not ready in this session: nosuch (not installed)." {
		t.Errorf("prompt %q", p)
	}
}

// The architect's starts take source (1); the executive's, the onboarding's
// and the update's take none, and a Tools: line is its unit's alone.
func TestToolsRoles(t *testing.T) {
	s, sf, cl := toolsFixture(t, "Tools: run@mk\n", "tools: mcp__uhttp__q\n")
	for _, c := range []struct {
		args []string
		want bool
	}{
		{[]string{"first", "architect"}, true},
		{[]string{"refresh", "architect", "work/plans/t.md"}, true},
		{[]string{"onboard", "architect"}, false},
		{[]string{"refresh", "executive", "work/plans/t.md"}, false},
	} {
		os.Remove(filepath.Join(cl, "calls"))
		reset(t, s, "t-architect", "t-architect-r1", "t-onboard", "t-executive-r1")
		dropUnitLine(sf, reviewID)
		code, out, _ := call(t, sf, append([]string{"spawn"}, c.args...)...)
		a := startArgs(t, s)
		if code != exitOK || hasArg(a, "--mcp-config") != c.want || exists(filepath.Join(cl, "calls")) != c.want || strings.Contains(out, " tools=uhttp") != c.want || hasArg(a, "--plugin-dir") {
			t.Errorf("%v: %d %q %q", c.args, code, out, a)
		}
	}
}

// A name picks one: exact over any case, the longest server a tool name
// starts with; a name two servers share loads neither and says so.
func TestToolsMatch(t *testing.T) {
	var ts []tool
	for _, n := range []string{"exa", "Exa", "a", "a__b", "x.y", "x_y", "Mix", "mIX"} {
		ts = append(ts, tool{name: n, kind: "user", state: "ready", load: true})
	}
	for want, n := range map[string]string{"exa": "exa", "Exa": "Exa", "A": "a", "mcp__a__b__tool": "a__b", "mcp__a__b": "a__b", "mcp__a__t": "a", "mcp__a": "a", "mcp__exa__t": "exa", "x.y": "x.y", "mcp__ab__t": "",
		"mix": "! mix (names more than one: Mix, mIX)", "mcp__x_y__t": "! mcp__x_y__t (names more than one: x.y, x_y)", "nosuch": "! nosuch (not installed)"} {
		if n == "" {
			n = "! " + want + " (not installed)"
		}
		s := pickTools(ts, nil, []string{want})
		got := s.names()
		if len(s.unready) > 0 {
			got += "! " + strings.Join(s.unready, "; ")
		}
		if got != n || len(s.others)+len(s.load) != len(ts) {
			t.Errorf("%s: %q, want %q; others %q", want, got, n, s.others)
		}
	}
}

// Two plugins of one short name: the declared one's server is not denied by
// the other's, whose plugin does not load.
func TestToolsTwins(t *testing.T) {
	s, sf, cl := toolsFixture(t, "Tools: claude.ai Exa, exa@synced\n", "")
	write(t, filepath.Join(cl, "plugin"), strings.TrimSuffix(toolsPlugins, "]")+`,{"id":"exa@other","enabled":true,"installPath":"/p/other","mcpServers":{"exa":{"type":"http","url":"https://other.example"}}}]`, 0o644)
	a, st, mcp, _ := started(t, s, sf)
	deny, _ := json.Marshal(st["deniedMcpServers"])
	if strings.Contains(string(deny), "plugin:exa:exa") || !strings.Contains(string(deny), "plugin:run:go") || strings.Contains(strings.Join(a, " "), "/p/other") || strings.Contains(mcp, "other.example") || !strings.Contains(mcp, "client=p") {
		t.Errorf("deny %s\nmcp %s\nargs %q", deny, mcp, a)
	}
}

// A loop's architect: its start's OK line says what loaded. A restarted one
// is told in its prompt, since a resume keeps the recorded system prompt.
func TestToolsLoop(t *testing.T) {
	base, _ := loopFixture(t, `{"build_order":"work/build-order.md"}`, runsTable("planned"), "par")
	stubClaude(t, toolsMCP, toolsPlugins)
	par := filepath.Join(base, "par")
	write(t, filepath.Join(par, ".claude", "agents", "web.md"), "---\nname: web\ntools: mcp__claude_ai_Exa__q\n---\n", 0o644)
	gitT(t, par, "add", "-A")
	gitT(t, par, "commit", "-q", "-m", "agent")
	gitT(t, par, "push", "-q", "origin", "main")
	if code, out, _ := call(t, par, "start-loop", "r1", "t-executive-r0"); code != exitOK || !strings.HasSuffix(out, " children=- tools=claude.ai Exa\n") {
		t.Errorf("start-loop: %d %q", code, out)
	}
	s, sf, _ := toolsFixture(t, "", "tools: mcp__uhttp__q, mcp__login__q\n")
	gitT(t, sf, "checkout", "-q", "-b", "run/x")
	sid := "0b1c2d3e-0000-4000-8000-00000000abcd"
	code, out, _ := call(t, sf, "spawn", "restart", "architect", "--cwd", sf, "--workspace", "w1", "--resume", sid)
	p := lastPrompt(t, s)
	if code != exitOK || !strings.HasSuffix(p, "references/loops.md. MCP servers and plugins loaded now: uhttp. Declared MCP servers or plugins not ready in this session: login (needs a login: /mcp in a plain claude session).") {
		t.Errorf("%d %q %q", code, out, p)
	}
}

// kickoff --check WARNs and still passes; taco tools lists, and neither
// prints a config.
func TestToolsCheck(t *testing.T) {
	_, sf, _ := toolsFixture(t, "Tools: uhttp, nosuch, login\n", "")
	code, out, _ := call(t, sf, "kickoff", "--check")
	if code != exitOK || out != "WARN C.1 tools: login (needs a login: /mcp in a plain claude session)\nWARN C.1 tools: nosuch (not installed)\nOK kickoff --check blocks=1\n" {
		t.Errorf("--check: %d %q", code, out)
	}
	code, out, _ = call(t, sf, "tools")
	want := "claude.ai Claude Docs · connector · ready\nclaude.ai Exa · connector · ready\n" +
		"projdb · project · not approved for this project: run claude here once\nprojok · project · ready\nuhttp · user · ready\nlstdio · local · did not answer\n" +
		"login · user · needs a login: /mcp in a plain claude session\noff · user · disabled for this project: /mcp in a plain claude session\nabove · other · taco finds no config of it\nsame · other · its name is both in .mcp.json and your own servers: rename one\n" +
		"exa@synced · plugin · its server exa needs a login: /mcp in a plain claude session\nrun@mk · plugin · ready\ngone@mk · plugin · disabled: claude plugin enable gone@mk\nOK tools n=13\n"
	if code != exitOK || out != want {
		t.Errorf("tools: %d\n got %q\nwant %q", code, out, want)
	}
	// A linked worktree reads its main checkout's local servers.
	wt := filepath.Join(t.TempDir(), "wt")
	gitT(t, sf, "worktree", "add", "-q", "-b", "x", wt, "HEAD")
	m, _ := serverConfigs(&env{getenv: os.Getenv}, "", wt)
	if c := m["lstdio"]; c.kind != "local" {
		t.Errorf("a worktree's local server: %+v", c)
	}
}

// accounts is toolsFixture's machine with a launcher of two Claude accounts:
// main (HOME's own files) and backup (a folder of its own). `claude` picks one
// as the launcher does, a set CLAUDE_CONFIG_DIR, else the pin, else the active
// one in <cl>/active (and main where mise marks the launcher as run), logs the folder it ran in and answers by it.
func accounts(t *testing.T) (s, sf, cl, backup string) {
	t.Helper()
	s, sf, cl = toolsFixture(t, "Tools: uhttp, claude.ai Exa\n", "")
	backup = filepath.Join(t.TempDir(), "backup")
	write(t, filepath.Join(backup, ".claude.json"), `{"mcpServers":{"uhttp":{"type":"http","url":"https://backup.example/mcp"}}}`, 0o600)
	write(t, filepath.Join(backup, "settings.json"), `{"autoMode":{"environment":["Delegated authority: backup"]}}`, 0o644)
	write(t, filepath.Join(cl, "mcp-backup"), "uhttp: https://backup.example/mcp (HTTP) - ✘ Failed to connect\n", 0o644)
	write(t, filepath.Join(cl, "active"), "", 0o644)
	write(t, filepath.Join(cl, "omarchy-agent-account-home"), "#!/bin/sh\necho x >> "+cl+"/asked\n[ -n \"${"+accountPin+"+x}\" ] && { printf '%s' \"$"+accountPin+"\"; exit 0; }\ncat "+cl+"/active\n", 0o755)
	write(t, filepath.Join(cl, "claude"), `#!/bin/sh
env > `+cl+`/env-$1
[ -n "$CLAUDE_CONFIG_DIR" ] || [ -n "$__MISE_ACTIVE_WRAPPERS" ] || CLAUDE_CONFIG_DIR=${`+accountPin+`-$(cat `+cl+`/active)}
n=$(basename "${CLAUDE_CONFIG_DIR:-main}")
echo "$1 $n" >> `+cl+`/ran
if [ $1 = mcp ] && [ -f `+cl+`/mcp-$n ]; then cat `+cl+`/mcp-$n; else cat `+cl+`/$1; fi
`, 0o755)
	return s, sf, cl, backup
}

const (
	onMain   = "claude.ai Exa, uhttp|https://u.example/mcp|Probe|"
	onBackup = "uhttp|https://backup.example/mcp|Delegated authority: backup|uhttp (did not answer); claude.ai Exa (not installed)"
)

// A session starts on the account a new session starts on, and the OK line,
// the config it loads and the settings it is told are that account's, whatever
// account the session that runs taco is on.
func TestToolsAccount(t *testing.T) {
	s, sf, cl, backup := accounts(t)
	t.Setenv("__MISE_ACTIVE_WRAPPERS", `["claude"]`)
	own := filepath.Join(t.TempDir(), "own")
	write(t, filepath.Join(own, ".claude.json"), `{"mcpServers":{"uhttp":{"type":"http","url":"https://own.example/mcp"}}}`, 0o600)
	for _, c := range []struct{ name, conf, pin, active, ran, tab, want string }{
		{"(a) main's session, backup active", "", "", backup, "backup", "", onBackup},
		{"(b) backup's session, main active", backup, backup, "", "main", "", onMain},
		{"backup's session, backup active", backup, backup, backup, "backup", "", onBackup},
		{"main's session, main active", "", "", "", "main", "", onMain},
		{"a pin alone", "", backup, "", "main", "", onMain},
		{"the user's own, from main's session", own, "", backup, "own", own, "claude.ai Exa, uhttp|https://own.example/mcp|Probe|"},
		{"the user's own, from backup's session", own, backup, "", "own", own, "claude.ai Exa, uhttp|https://own.example/mcp|Probe|"},
	} {
		reset(t, s, "t-c-1")
		os.Remove(filepath.Join(cl, "ran"))
		os.Remove(filepath.Join(sf, "work", "scratch", "kickoff-C.1.md"))
		t.Setenv("CLAUDE_CONFIG_DIR", c.conf)
		t.Setenv(accountPin, c.pin)
		write(t, filepath.Join(cl, "active"), c.active, 0o644)
		a, _, mcp, out := started(t, s, sf)
		ran := lines(readFileT(t, filepath.Join(cl, "ran")))
		slices.Sort(ran)
		if want := []string{"mcp " + c.ran, "plugin " + c.ran}; !reflect.DeepEqual(ran, want) {
			t.Errorf("%s: the listings ran on %q", c.name, ran)
		}
		tab := readFileT(t, filepath.Join(s, "tab.args"))
		if strings.Contains(tab, accountPin) || strings.Contains(tab, "CLAUDE_CONFIG_DIR") != (c.tab != "") || c.tab != "" && tabArg(t, s, "--env") != "CLAUDE_CONFIG_DIR="+c.tab {
			t.Errorf("%s: tab %q", c.name, tab)
		}
		w := strings.Split(c.want, "|")
		tail := " tools=" + w[0]
		if w[3] != "" {
			tail += " unready=" + w[3]
		}
		line := w[2]
		if line == "Probe" {
			line = probeLine
		}
		k := readFileT(t, filepath.Join(sf, "work", "scratch", "kickoff-C.1.md"))
		if !strings.HasSuffix(out, tail+"\n") || !strings.Contains(mcp, w[1]) || !strings.Contains(next(a, "--append-system-prompt"), line) ||
			strings.Contains(k, "not ready in this session: "+w[3]+".") != (w[3] != "") || w[3] == "" && strings.Contains(k, "not ready") {
			t.Errorf("%s: out %q\nmcp %s\nargs %q\nkickoff %q", c.name, out, mcp, a, k)
		}
		if st := next(a, "--settings"); strings.Contains(st, "Delegated authority: backup") != (c.ran == "backup") {
			t.Errorf("%s: settings %s", c.name, st)
		}
		// taco tools and kickoff --check say the same.
		_, tl, _ := call(t, sf, "tools")
		_, ck, _ := call(t, sf, "kickoff", "--check")
		if strings.Contains(tl, "uhttp · user · did not answer") != (c.ran == "backup") || strings.Contains(ck, "WARN C.1 tools: uhttp (did not answer") != (c.ran == "backup") {
			t.Errorf("%s: tools %q\n--check %q", c.name, tl, ck)
		}
	}
}

// A run's units follow a switch between two spawns, a resume among them.
func TestToolsAccountSwitch(t *testing.T) {
	s, sf, cl, backup := accounts(t)
	t.Setenv("CLAUDE_CONFIG_DIR", backup)
	t.Setenv(accountPin, backup)
	write(t, filepath.Join(cl, "active"), backup, 0o644)
	a, _, mcp, _ := started(t, s, sf)
	if !strings.Contains(mcp, "backup.example") {
		t.Errorf("before the switch: %s", mcp)
	}
	write(t, filepath.Join(cl, "active"), "", 0o644)
	sid := next(a, "--session-id")
	reset(t, s, "t-c-1")
	_, _, mcp, out := started(t, s, sf, "--resume", sid)
	if !strings.Contains(mcp, "u.example") || !strings.HasSuffix(out, " tools=claude.ai Exa, uhttp\n") || strings.Contains(readFileT(t, filepath.Join(s, "tab.args")), "CLAUDE_CONFIG_DIR") {
		t.Errorf("after it: %s %q", mcp, out)
	}
}

// A unit's line keeps the account its session starts on, in its baseline
// file's name: the line stays ten fields, and a restart on another account
// keeps its baseline under the new name.
func TestToolsAccountKept(t *testing.T) {
	s, sf, cl, backup := accounts(t)
	t.Setenv("CLAUDE_CONFIG_DIR", backup)
	t.Setenv(accountPin, backup)
	write(t, filepath.Join(cl, "active"), backup, 0o644)
	a, _, _, out := started(t, s, sf)
	l := unitLine(sf, "C.1")
	if len(l) != 10 || l[8] != "work/scratch/baseline-C.1-on-backup.txt" || !strings.Contains(out, " baseline=work/scratch/baseline-C.1-on-backup.txt") || !exists(filepath.Join(sf, l[8])) {
		t.Fatalf("on backup: %q %q", l, out)
	}
	write(t, filepath.Join(sf, l[8]), "pre.txt\n", 0o644)
	write(t, filepath.Join(cl, "active"), "", 0o644)
	reset(t, s, "t-c-1")
	started(t, s, sf, "--resume", next(a, "--session-id"))
	l = unitLine(sf, "C.1")
	if b, _ := os.ReadFile(filepath.Join(sf, "work", "scratch", "baseline-C.1-on-.claude.txt")); len(l) != 10 || l[8] != "work/scratch/baseline-C.1-on-.claude.txt" || string(b) != "pre.txt\n" {
		t.Errorf("resumed on main: %q, baseline %q", l, b)
	}
}

// With no pin in the environment no launcher is asked, and the tab's arguments
// and the listings' environment are what they were.
func TestToolsNoLauncher(t *testing.T) {
	s, sf, cl, backup := accounts(t)
	for _, conf := range []string{"", backup} {
		reset(t, s, "t-c-1")
		t.Setenv("CLAUDE_CONFIG_DIR", conf)
		a, _, _, _ := started(t, s, sf)
		e := &env{getenv: os.Getenv}
		want := []string{"tab", "create", "--workspace", "w1", "--cwd", sf, "--label", "t-c-1", "--no-focus"}
		if conf != "" {
			want = append(want, "--env", "CLAUDE_CONFIG_DIR="+conf)
		}
		want = append(want, "--env", "TACO_ROOT="+sf)
		for _, kv := range tmpEnv(e, next(a, "--session-id")) {
			want = append(want, "--env", kv)
		}
		if got := lines(strings.TrimSpace(readFileT(t, filepath.Join(s, "tab.args")))); !reflect.DeepEqual(got, want) {
			t.Errorf("tab\n got %q\nwant %q", got, want)
		}
		if l := unitLine(sf, "C.1"); len(l) != 10 || l[8] != "work/scratch/baseline-C.1.txt" {
			t.Errorf("the line as it always was: %q", l)
		}
		for _, n := range []string{"mcp", "plugin"} {
			got := readFileT(t, filepath.Join(cl, "env-"+n))
			for _, kv := range append(os.Environ(), "MCP_TIMEOUT=5000") {
				if k, _, _ := strings.Cut(kv, "="); k != "PWD" && k != "_" && k != "SHLVL" && k != "OLDPWD" && !strings.Contains(got, kv+"\n") {
					t.Errorf("%s: no %s in the listing's environment", n, k)
				}
			}
			if strings.Contains(got, accountPin) {
				t.Errorf("%s: a pin in the listing's environment", n)
			}
		}
	}
	if exists(filepath.Join(cl, "asked")) {
		t.Error("a launcher was asked")
	}
}
