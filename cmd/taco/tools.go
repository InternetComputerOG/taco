package main

// taco tools (REFERENCE.md Run): the MCP servers and
// plugins a session loads because its work declares them. What is installed is
// what Claude Code itself lists; taco keeps no list. A session that declares
// nothing starts as before: none of this runs.
//
// The roads, each probed on Claude Code 2.1.332: a user-, local- or
// project-scope server goes under --strict-mcp-config by a copy of its own
// config in a 0600 --mcp-config file; a plugin by --plugin-dir, its servers by
// the same file under their plugin:<plugin>:<server> names, which keep their
// login; a claude.ai connector can only be left in, so the strict flag goes
// and an allowlist by URL and command keeps out everything else.

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// tool is one installed MCP server or plugin.
type tool struct {
	name, kind string         // the name a Tools: line takes; connector, user, local, project or plugin
	state      string         // "ready", else why not, in a few words
	load       bool           // a session may load it: ready, or a server that only did not answer
	url        string         // a connector's
	conf       map[string]any // a server's own config (never printed: it may hold a secret)
	dir        string         // a plugin's folder
	servers    map[string]any // a plugin's servers, by plugin:<plugin>:<server>
}

// toolSet is what a spawn loads and what of it is not ready; nil where nothing
// is declared.
type toolSet struct {
	load    []tool
	unready []string // "<name> (<why>)"
	others  []string // the installed servers it must not have
	mcpJSON []string // the names an .mcp.json here or above may hold
}

var (
	toolsTimeout = 15 * time.Second
	mcpLine      = regexp.MustCompile(`^(\S.*?): (.*) - ([✔✘!⏸⊘]) (.*)$`)
	mcpName      = regexp.MustCompile(`mcp__[A-Za-z0-9_.*-]+`)
	mcpUnsafe    = regexp.MustCompile(`[^A-Za-z0-9_-]`)
	underscores  = regexp.MustCompile(`_+`)
)

// toolPrefix is server name's tool-name prefix, as Claude Code spells it.
func toolPrefix(name string) string {
	s := mcpUnsafe.ReplaceAllString(name, "_")
	if strings.HasPrefix(name, "claude.ai ") {
		s = strings.Trim(underscores.ReplaceAllString(s, "_"), "_")
	}
	return "mcp__" + s
}

// serverNames is t's servers: itself, or a plugin's.
func (t tool) serverNames() []string {
	if t.kind != "plugin" {
		return []string{t.name}
	}
	return slices.Sorted(maps.Keys(t.servers))
}

// match is the ones of ts that want names: by its exact name, else its name in
// any case, else the server whose mcp__ spelling is the longest start of want
// (a server's or a tool's). More than one is an ambiguous name.
func match(ts []tool, want string) []int {
	var exact, fold, pre []int
	long := 0
	for i, t := range ts {
		if t.name == want {
			exact = append(exact, i)
		}
		if strings.EqualFold(t.name, want) {
			fold = append(fold, i)
		}
		for _, n := range t.serverNames() {
			p := toolPrefix(n)
			if want != p && !strings.HasPrefix(want, p+"__") || len(p) < long {
				continue
			}
			if len(p) > long {
				pre, long = nil, len(p)
			}
			if !slices.Contains(pre, i) {
				pre = append(pre, i)
			}
		}
	}
	for _, m := range [][]int{exact, fold, pre} {
		if len(m) > 0 {
			return m
		}
	}
	return nil
}

// accountPin is a launcher's note of the Claude account it chose for a session
// and its children (Omarchy's `claude`): that account's folder, or empty for
// ~/.claude.
const accountPin = "OMARCHY_AGENT_CLAUDE_HOME"

// newSession is the Claude account a new session starts on: pass is the
// CLAUDE_CONFIG_DIR its tab is given, and conf the one it has once it runs, ""
// for ~/.claude. Both are the user's own setting, but an account the launcher
// chose for this session is none: it is not passed on, and conf is the account
// that is active now.
func newSession(e *env) (pass, conf string) {
	conf = e.getenv("CLAUDE_CONFIG_DIR")
	if pin, ok := os.LookupEnv(accountPin); !ok || conf != "" && conf != pin {
		return conf, conf
	}
	ctx, cancel := context.WithTimeout(context.Background(), toolsTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "omarchy-agent-account-home", "claude")
	cmd.Env, cmd.WaitDelay = accountEnv(""), time.Second
	out, _ := cmd.Output()
	return "", strings.TrimSpace(string(out))
}

// newConf is newSession's conf.
func newConf(e *env) string {
	_, conf := newSession(e)
	return conf
}

// activeAccount is the account a new session starts on, by its folder's name
// (.claude for ~/.claude), where a launcher picks it; "" where none does (no
// pin, or a CLAUDE_CONFIG_DIR of the user's own), and nothing is asked.
func activeAccount(e *env) string {
	if _, ok := os.LookupEnv(accountPin); !ok {
		return ""
	}
	if pass, conf := newSession(e); pass == "" {
		return accountOf(conf)
	}
	return ""
}

// ownAccount is the account this process's session runs on, as the launcher
// marked it; "" with no pin or a CLAUDE_CONFIG_DIR of the user's own.
func ownAccount(e *env) string {
	pin, ok := os.LookupEnv(accountPin)
	if conf := e.getenv("CLAUDE_CONFIG_DIR"); !ok || conf != "" && conf != pin {
		return ""
	}
	return accountOf(pin)
}

// accountMoved is the active account when it is not held, the account a
// session runs on or a hold was met on: false where either is unknown.
func accountMoved(e *env, held string) (string, bool) {
	if held == "" {
		return "", false
	}
	a := activeAccount(e)
	return a, a != "" && a != held
}

var accountWord = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// accountOf is the name of the account in folder conf (.claude for "", the
// user's ~/.claude); "" when that name is not one word of a file name.
func accountOf(conf string) string {
	n := ".claude"
	if conf != "" {
		n = filepath.Base(conf)
	}
	if !accountWord.MatchString(n) || n == "." || n == ".." {
		return ""
	}
	return n
}

// accountEnv is this process's environment on the account in conf. With a pin
// it names the folder itself: a session's `claude` need not reach the launcher
// again (mise marks it as already run: __MISE_ACTIVE_WRAPPERS).
func accountEnv(conf string) []string {
	environ := os.Environ()
	if _, ok := os.LookupEnv(accountPin); !ok {
		return environ
	}
	environ = slices.DeleteFunc(environ, func(kv string) bool {
		return strings.HasPrefix(kv, "CLAUDE_CONFIG_DIR=") || strings.HasPrefix(kv, accountPin+"=")
	})
	if conf != "" {
		return append(environ, "CLAUDE_CONFIG_DIR="+conf)
	}
	return environ
}

// claudeCLI is one `claude` listing in dir, on the account in conf, bounded,
// so neither a hung server nor a missing claude holds a spawn.
func claudeCLI(conf, dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), toolsTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Dir, cmd.WaitDelay = dir, time.Second
	cmd.Env = append(accountEnv(conf), "MCP_TIMEOUT=5000")
	out, err := cmd.Output()
	if ctx.Err() != nil {
		err = fmt.Errorf("no answer in %s", toolsTimeout)
	} else if err != nil && !errors.Is(err, exec.ErrNotFound) {
		err = errors.New("failed") // its own text may hold a server's config
	}
	return out, err
}

// installedTools is what Claude Code has at checkout c.
func installedTools(e *env, c string) ([]tool, error) {
	type answer struct {
		b   []byte
		err error
	}
	a := newConf(e) // once: a switch meanwhile mixes no two accounts
	mcp := make(chan answer, 1)
	go func() {
		b, err := claudeCLI(a, c, "mcp", "list")
		mcp <- answer{b, err}
	}()
	pb, perr := claudeCLI(a, c, "plugin", "list", "--json")
	m := <-mcp
	if m.err != nil {
		return nil, fmt.Errorf("claude mcp list: %w", m.err)
	}
	if perr != nil {
		return nil, fmt.Errorf("claude plugin list: %w", perr)
	}
	states, targets := map[string]string{}, map[string]string{}
	var names []string
	for _, l := range lines(string(m.b)) {
		f := mcpLine.FindStringSubmatch(l)
		if f == nil {
			continue
		}
		st := "ready"
		switch {
		case f[3] == "!":
			st = "needs a login: /mcp in a plain claude session"
		case f[3] == "⏸":
			st = "not approved for this project: run claude here once"
		case f[3] == "⊘":
			st = "disabled for this project: /mcp in a plain claude session"
		case f[3] == "✘" && strings.HasPrefix(f[4], "Rejected"):
			st = "rejected for this project: claude mcp reset-project-choices"
		case f[3] == "✘":
			st = "did not answer"
		}
		names, states[f[1]], targets[f[1]] = append(names, f[1]), st, f[2]
	}
	conf, both := serverConfigs(e, a, c)
	var ts []tool
	for _, n := range names {
		t := tool{name: n, state: states[n]}
		switch {
		case strings.HasPrefix(n, "plugin:"):
			continue
		case strings.HasPrefix(n, "claude.ai "):
			t.kind, t.url = "connector", targets[n]
		case conf[n].conf != nil:
			t.kind, t.conf = conf[n].kind, conf[n].conf
		default:
			t.kind, t.state = "other", "taco finds no config of it"
		}
		if both[n] { // the listing does not say whose it is, and .mcp.json's may be unapproved
			t.kind, t.state = "other", "its name is both in .mcp.json and your own servers: rename one"
		}
		t.load = t.kind != "other" && (t.state == "ready" || t.state == "did not answer")
		ts = append(ts, t)
	}
	var ps []struct {
		ID          string         `json:"id"`
		Enabled     bool           `json:"enabled"`
		InstallPath string         `json:"installPath"`
		Servers     map[string]any `json:"mcpServers"`
	}
	if json.Unmarshal(pb, &ps) != nil {
		return nil, errors.New("claude plugin list: not JSON")
	}
	for _, p := range ps {
		if p.InstallPath == "" || slices.ContainsFunc(ts, func(t tool) bool { return t.kind == "plugin" && t.name == p.ID }) {
			continue // built in, or a second scope's entry of one plugin
		}
		short, _, _ := strings.Cut(p.ID, "@")
		t := tool{name: p.ID, kind: "plugin", state: "ready", load: p.Enabled, dir: p.InstallPath, servers: map[string]any{}}
		for n, v := range p.Servers {
			full := "plugin:" + short + ":" + n
			t.servers[full] = pluginPath(v, p.InstallPath)
			if st := states[full]; st != "ready" && st != "" {
				t.state = "its server " + n + " " + st // its skills load all the same
			}
		}
		if !p.Enabled {
			t.state = "disabled: claude plugin enable " + p.ID
		}
		ts = append(ts, t)
	}
	return ts, nil
}

// pluginPath is v with a plugin's own root in place of its variable, which
// only a server Claude Code starts for a plugin has.
func pluginPath(v any, dir string) any {
	switch x := v.(type) {
	case string:
		return strings.ReplaceAll(x, "${CLAUDE_PLUGIN_ROOT}", dir)
	case []any:
		out := []any{}
		for _, y := range x {
			out = append(out, pluginPath(y, dir))
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for k, y := range x {
			out[k] = pluginPath(y, dir)
		}
		return out
	}
	return v
}

// serverConfigs is the configs of the servers Claude Code's own files hold
// for c, on the account in conf, by name, local over project over user as Claude Code has it. A
// worktree reads its main checkout's local ones. both is the names a
// user-scope server and .mcp.json share, no local one over them.
func serverConfigs(e *env, conf, c string) (m map[string]tool, both map[string]bool) {
	f := filepath.Join(e.getenv("HOME"), ".claude.json")
	if conf != "" {
		f = filepath.Join(conf, ".claude.json")
	}
	u := readObj(f)
	m, both = map[string]tool{}, map[string]bool{}
	add := func(kind string, servers any) {
		for n, v := range asMap(servers) {
			if o := asMap(v); o != nil {
				both[n] = kind == "project" && m[n].kind == "user"
				m[n] = tool{kind: kind, conf: o}
			}
		}
	}
	add("user", u["mcpServers"])
	add("project", readObj(filepath.Join(c, ".mcp.json"))["mcpServers"])
	roots := []string{c}
	if d := gitOut(c, "rev-parse", "--path-format=absolute", "--git-common-dir"); filepath.Base(d) == ".git" {
		roots = []string{filepath.Dir(d), c}
	}
	for _, r := range roots {
		add("local", asMap(asMap(u["projects"])[r])["mcpServers"])
	}
	return m, both
}

// derivedTools is source (1): the MCP tools the project's own agents (tools:)
// and skills (allowed-tools:) name.
func derivedTools(c string) []string {
	var out []string
	for glob, key := range map[string]string{".claude/agents/*.md": "tools:", ".claude/skills/*/SKILL.md": "allowed-tools:"} {
		fs, _ := filepath.Glob(filepath.Join(c, glob))
		for _, f := range fs {
			in := false
			for i, l := range readLines(f) {
				if i == 0 && strings.TrimSpace(l) != "---" || i > 0 && strings.TrimSpace(l) == "---" {
					break
				}
				if l != "" && !strings.HasPrefix(l, " ") && !strings.HasPrefix(l, "\t") && !strings.HasPrefix(l, "-") {
					in = strings.HasPrefix(l, key)
				}
				if in {
					out = append(out, mcpName.FindAllString(l, -1)...)
				}
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// pickTools is the sources' union over what is installed: derived names the
// servers of source (1), an uninstalled one ignored; line is the block's
// Tools: line, an uninstalled one reported.
func pickTools(ts []tool, derived, line []string) *toolSet {
	s := &toolSet{}
	want, missing := map[int]bool{}, []string{}
	for i, w := range append(slices.Clone(line), derived...) {
		switch m := match(ts, w); {
		case len(m) == 1:
			want[m[0]] = true
		case len(m) > 1:
			missing = append(missing, w+" (names more than one: "+ts[m[0]].name+", "+ts[m[1]].name+")")
		case i < len(line):
			missing = append(missing, w+" (not installed)")
		}
	}
	for i, t := range ts {
		if !want[i] {
			s.others = append(s.others, t.serverNames()...)
			continue
		}
		if t.load {
			s.load = append(s.load, t)
		}
		if t.state != "ready" {
			s.unready = append(s.unready, t.name+" ("+t.state+")")
		}
		if !t.load {
			s.others = append(s.others, t.serverNames()...)
		}
	}
	s.unready = append(s.unready, missing...)
	// Two plugins of one short name spell their servers alike: a loaded name is
	// never denied too (the other plugin has no --plugin-dir).
	s.others = slices.DeleteFunc(s.others, func(n string) bool {
		return slices.ContainsFunc(s.load, func(t tool) bool { return slices.Contains(t.serverNames(), n) })
	})
	return s
}

// neededTools is the tools a session in checkout c declares; nil, with
// nothing run, where it declares none.
func neededTools(e *env, c string, line []string) *toolSet {
	derived := derivedTools(c)
	if len(derived) == 0 && len(line) == 0 {
		return nil
	}
	ts, err := installedTools(e, c)
	if err != nil {
		return &toolSet{unready: []string{strings.Join(append(line, derived...), ", ") + " (" + err.Error() + ")"}}
	}
	s := pickTools(ts, derived, line)
	for n := range asMap(readObj(filepath.Join(c, ".mcp.json"))["mcpServers"]) {
		s.mcpJSON = append(s.mcpJSON, n)
	}
	for _, t := range ts {
		if t.kind != "connector" && t.kind != "plugin" { // a folder above's may share any name
			s.mcpJSON = append(s.mcpJSON, t.name)
		}
	}
	slices.Sort(s.mcpJSON)
	s.mcpJSON = slices.Compact(s.mcpJSON)
	return s
}

// roleTools is a hand start's: source (1) alone, and an architect's alone (no
// executive's, no onboarding's, no update's).
func roleTools(e *env, role, c string) *toolSet {
	if role != "architect" {
		return nil
	}
	return neededTools(e, c, nil)
}

// flags adds what the set loads to a lean start's flags and settings u; with
// nothing to load both stay as they are.
func (s *toolSet) flags(out []string, u map[string]any) []string {
	if s == nil || len(s.load) == 0 {
		return out
	}
	servers, connector := map[string]any{}, false
	var allow []any
	for _, t := range s.load {
		switch t.kind {
		case "connector":
			connector = true
			allow = append(allow, map[string]any{"serverUrl": t.url})
		case "plugin":
			out = append(out, "--plugin-dir", t.dir)
			maps.Copy(servers, t.servers)
		default:
			servers[t.name] = t.conf
		}
	}
	if connector {
		for _, n := range slices.Sorted(maps.Keys(servers)) {
			o := asMap(servers[n])
			if v, ok := o["url"].(string); ok {
				allow = append(allow, map[string]any{"serverUrl": v})
			} else {
				args, _ := o["args"].([]any)
				allow = append(allow, map[string]any{"serverCommand": append([]any{o["command"]}, args...)})
			}
		}
		deny := []any{}
		for _, n := range s.others {
			deny = append(deny, map[string]any{"serverName": n})
		}
		u["allowedMcpServers"], u["deniedMcpServers"] = allow, deny
		// No dialog for a server of .mcp.json; a needed one goes by its copy.
		u["disabledMcpjsonServers"] = append([]string{}, s.mcpJSON...)
		out = slices.DeleteFunc(out, func(a string) bool { return a == "--strict-mcp-config" })
	}
	if len(servers) > 0 {
		b, _ := json.Marshal(map[string]any{"mcpServers": servers})
		out = append(out, "--mcp-config", string(b)) // settingsFile moves it to a 0600 file
	}
	return out
}

// names is the loaded ones' names.
func (s *toolSet) names() string {
	var n []string
	for _, t := range s.load {
		n = append(n, t.name)
	}
	return strings.Join(n, ", ")
}

// note is the OK line's tail, "" where nothing is declared.
func (s *toolSet) note() string {
	if s == nil || len(s.load) == 0 && len(s.unready) == 0 {
		return ""
	}
	n := " tools=" + or(s.names())
	if len(s.unready) > 0 {
		n += " unready=" + strings.Join(s.unready, "; ")
	}
	return n
}

// resumed is what a resumed session is told in its first prompt: its recorded
// system prompt does not change.
func (s *toolSet) resumed() string {
	if s == nil || len(s.load) == 0 {
		return s.told()
	}
	return " MCP servers and plugins loaded now: " + s.names() + "." + s.told()
}

// told is the sentence the session itself gets: what is not ready.
func (s *toolSet) told() string {
	if s == nil || len(s.unready) == 0 {
		return ""
	}
	return " Declared MCP servers or plugins not ready in this session: " + strings.Join(s.unready, "; ") + "."
}

// toolsWarn is kickoff --check's: one WARN per unticked unit's Tools: name, or
// tool an agent or skill of its checkout names, that is not ready. Claude Code
// is asked once a checkout, and only where one is declared.
func toolsWarn(e *env, root string, d *planDoc) {
	type listing struct {
		ts  []tool
		err error
	}
	seen := map[string]listing{}
	for _, b := range d.blocks {
		if !b.unit() || b.ticked {
			continue
		}
		c := unitRoot(root, b)
		derived := derivedTools(c)
		if len(derived) == 0 && len(b.tools) == 0 {
			continue
		}
		l, ok := seen[c]
		if !ok {
			l.ts, l.err = installedTools(e, c)
			seen[c] = l
		}
		if l.err != nil {
			fmt.Fprintf(e.stdout, "WARN %s tools: %v\n", b.id, l.err)
			continue
		}
		for _, w := range pickTools(l.ts, derived, b.tools).unready {
			fmt.Fprintf(e.stdout, "WARN %s tools: %s\n", b.id, w)
		}
	}
}

func cmdTools(e *env, args []string) int {
	fs := flag.NewFlagSet("tools", flag.ContinueOnError)
	if _, code, stop := parse(e, "tools", fs, args, 0, 0); stop {
		return code
	}
	c := projectRoot(e, false)
	if c == "" {
		c = e.cwd
	}
	ts, err := installedTools(e, c)
	if err != nil {
		fmt.Fprintf(e.stdout, "FAIL tools: %v\n", err)
		return exitFail
	}
	for _, t := range ts {
		fmt.Fprintf(e.stdout, "%s · %s · %s\n", t.name, t.kind, t.state)
	}
	fmt.Fprintf(e.stdout, "OK tools n=%d\n", len(ts))
	return exitOK
}
