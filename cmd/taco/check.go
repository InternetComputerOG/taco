// This file holds `taco check` (REFERENCE.md Board): the harness under .claude/ and
// CLAUDE.md, ported from check-harness.sh with the audit's rows applied
// (E54–E58, E60–E69, E71, E74, E75, E77; E59, E70, E72, E73 and E76 cut).
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const checkUsage = "check: check the harness under .claude/ and CLAUDE.md (caps, frontmatter, settings, bindings, project.json, ignore probes, citations); exit 0 OK, 1 findings, 2 usage"

// caps: soft and hard line counts (E55).
var caps = map[string][2]int{"rule": {40, 80}, "skill": {80, 120}, "subagent": {30, 40}, "style": {40, 60}, "always": {200, 240}}

const maxRules = 7

var (
	// E62: the logging design's bound set (§4), every event Claude Code
	// documents but WorktreeCreate and FileChanged.
	hookEvents = []string{"SessionStart", "Setup", "InstructionsLoaded", "UserPromptSubmit",
		"UserPromptExpansion", "PreToolUse", "PermissionRequest", "PermissionDenied",
		"PostToolUse", "PostToolUseFailure", "PostToolBatch", "Notification",
		"MessageDisplay", "SubagentStart", "SubagentStop", "TaskCreated", "TaskCompleted",
		"TeammateIdle", "Stop", "StopFailure", "ConfigChange", "CwdChanged", "DirectoryAdded",
		"WorktreeRemove", "PreCompact", "PostCompact", "PreModelSwitch", "PostModelSwitch",
		"Elicitation", "ElicitationResult", "SessionEnd"}
	sessionRoles = []string{"executive", "architect", "smartest", "smarter", "common", "quick"}
	efforts      = []string{"low", "medium", "high", "xhigh", "max"}
	// launched only by a typed prompt (E57).
	humanOnly = []string{"architect", "executive", "onboard", "request-review-and-refresh", "update", "verify"}
	builtins  = []string{"exit", "output-style", "clear", "compact", "resume", "hooks", "help"}
	ownable   = []string{".claude/skills/", ".claude/agents/", ".claude/scripts/", ".claude/hooks/"}
)

const (
	localJSON = ".claude/settings.local.json"
	// the user's log of harness edits (v002.edits): optional, written by no installer.
	customizations = ".claude/customizations.md"
)

type checker struct {
	root   string
	r      report
	warns  []string
	listed map[string]bool // the manifest's files; nil checks every file (E74)
	lean   bool
	bound  map[string]bool // the commands the manifest's hooks record (H.2)
}

func cmdCheck(e *env, args []string) int {
	if _, code, stop := parse(e, "check", flag.NewFlagSet("check", flag.ContinueOnError), args, 0, 0); stop {
		return code
	}
	root := projectRoot(e, false)
	if root == "" {
		fmt.Fprintf(e.stdout, "FAIL check: no %s in %s or above\n", projectJSON, e.cwd)
		return exitFail
	}
	return checkRoot(root, e.stdout)
}

// checkRoot runs taco check on root, writing its output to w; taco verify's
// harness stage calls it in process.
func checkRoot(root string, w io.Writer) int {
	c := &checker{root: root, r: report{name: "check"}}
	summary := c.run()
	logf := filepath.Join(root, "work", "scratch", "check.log")
	if os.MkdirAll(filepath.Dir(logf), 0o755) == nil {
		_ = os.WriteFile(logf, []byte(strings.Join(append([]string{summary}, c.warns...), "\n")+"\n"), 0o644)
	}
	return c.r.done(w, "")
}

func (c *checker) at(rel string) string { return filepath.Join(c.root, filepath.FromSlash(rel)) }
func (c *checker) rel(p string) string  { return filepath.ToSlash(rel(c.root, p)) }
func (c *checker) warn(where, msg string) {
	c.warns = append(c.warns, "warn "+where+": "+msg)
}

// ours drops the project's own files under the ownable folders (E74).
func (c *checker) ours(paths []string) []string {
	var out []string
	for _, p := range paths {
		r := c.rel(p)
		if c.listed == nil || c.listed[r] || !slices.ContainsFunc(ownable, func(o string) bool { return strings.HasPrefix(r, o) }) {
			out = append(out, p)
		}
	}
	return out
}

func glob(pat string) []string { m, _ := filepath.Glob(pat); slices.Sort(m); return m }

func readLines(p string) []string {
	b, err := os.ReadFile(p)
	if err != nil || len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// bodyLines counts lines with the YAML frontmatter excluded.
func bodyLines(p string) int {
	l := readLines(p)
	if len(l) > 0 && strings.TrimSpace(l[0]) == "---" {
		for i := 1; i < len(l); i++ {
			if strings.TrimSpace(l[i]) == "---" {
				return len(l) - i - 1
			}
		}
	}
	return len(l)
}

// frontmatter is the block as a flat key → value map, nil with none (E56).
func frontmatter(p string) map[string]string {
	l := readLines(p)
	if len(l) == 0 || strings.TrimSpace(l[0]) != "---" {
		return nil
	}
	out := map[string]string{}
	for _, line := range l[1:] {
		if strings.TrimSpace(line) == "---" {
			return out
		}
		if k, v, ok := strings.Cut(line, ":"); ok && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") && !strings.HasPrefix(line, "#") {
			out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `'"`)
		}
	}
	return nil
}

func (c *checker) cap(p, label string, n int, kind string) {
	soft, hard := caps[kind][0], caps[kind][1]
	if n > hard {
		c.r.fail(c.rel(p), fmt.Sprintf("%s is %d lines, hard cap %d", label, n, hard))
	} else if n > soft {
		c.warn(c.rel(p), fmt.Sprintf("%s is %d lines, over the soft cap of %d", label, n, soft))
	}
}

func (c *checker) git(args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = c.root
	return cmd.Run()
}

func (c *checker) ignored(rel string) bool { return c.git("check-ignore", "-q", rel) == nil }

func (c *checker) run() string {
	if b, err := os.ReadFile(c.at(".claude/harness-manifest.json")); err == nil {
		var m struct {
			Files   any `json:"files"`
			Profile any `json:"profile"`
			Hooks   map[string][]struct {
				Hooks []struct{ Command string }
			} `json:"hooks"`
		}
		if json.Unmarshal(b, &m) == nil {
			c.bound = map[string]bool{}
			for _, ms := range m.Hooks {
				for _, x := range ms {
					for _, h := range x.Hooks {
						c.bound[strings.TrimSpace(h.Command)] = true
					}
				}
			}
			if l, ok := m.Files.([]any); ok {
				c.listed = map[string]bool{}
				for _, f := range l {
					if s, ok := f.(string); ok {
						c.listed[s] = true
					}
				}
			}
			c.lean = m.Profile == "lean"
		}
	}
	summary := c.caps()
	deny := c.settings()
	for _, f := range projectAudit(c.root) {
		if f.fail {
			c.r.fail(f.where, f.msg+"; paste: "+f.paste)
		} else {
			c.warn(f.where, f.msg+"; paste: "+f.paste)
		}
	}
	c.markers()
	c.project()
	c.tree(deny)
	c.citations()
	return summary
}

// --- caps and validity (E55–E58) ---------------------------------------------

func (c *checker) caps() string {
	rules := glob(c.at(".claude/rules/*.md"))
	agents := c.ours(glob(c.at(".claude/agents/*.md")))
	skills := c.ours(glob(c.at(".claude/skills/*/SKILL.md")))
	styles := glob(c.at(".claude/output-styles/*.md"))
	always := len(readLines(c.at("CLAUDE.md")))
	ruleMax, skillMax, agentMax, styleMax := 0, 0, 0, 0
	for _, p := range rules {
		n := len(readLines(p))
		ruleMax = max(ruleMax, n)
		c.cap(p, "rule", n, "rule")
		if fm := frontmatter(p); fm == nil || !hasKey(fm, "paths") {
			always += n
		}
	}
	if len(rules) > maxRules {
		c.r.fail(".claude/rules", fmt.Sprintf("%d rules, hard cap %d", len(rules), maxRules))
	}
	for _, p := range skills {
		n := bodyLines(p)
		skillMax = max(skillMax, n)
		c.cap(p, "SKILL.md body", n, "skill")
		fm, folder := frontmatter(p), filepath.Base(filepath.Dir(p))
		if fm == nil {
			c.r.fail(c.rel(p), "no frontmatter block; name and description are how the skill is found")
			continue
		}
		if fm["name"] != folder {
			c.r.fail(c.rel(p), fmt.Sprintf("frontmatter name `%s` != folder `%s`", fm["name"], folder))
		}
		if fm["description"] == "" {
			c.r.fail(c.rel(p), "no description; the description is the trigger sentence")
		}
		if slices.Contains(humanOnly, folder) && fm["disable-model-invocation"] != "true" {
			c.r.fail(c.rel(p), "is launched only by a typed prompt: its frontmatter needs `disable-model-invocation: true`")
		}
	}
	editRE := regexp.MustCompile(`\b(Edit|Write|NotebookEdit)\b`)
	for _, p := range agents {
		n := bodyLines(p)
		agentMax = max(agentMax, n)
		c.cap(p, "subagent prompt", n, "subagent")
		fm := frontmatter(p)
		if fm == nil {
			c.r.fail(c.rel(p), "no frontmatter block")
			continue
		}
		if stem := strings.TrimSuffix(filepath.Base(p), ".md"); fm["name"] != stem {
			c.r.fail(c.rel(p), fmt.Sprintf("frontmatter name `%s` != file `%s`", fm["name"], stem))
		}
		if fm["description"] == "" {
			c.r.fail(c.rel(p), "no description")
		}
		if fm["model"] != "inherit" {
			c.r.fail(c.rel(p), "reviewers declare `model: inherit`")
		}
		if t := fm["tools"]; t == "" || editRE.MatchString(t) {
			c.r.fail(c.rel(p), "reviewers are read-only: declare `tools:` without Edit, Write or NotebookEdit")
		}
	}
	for _, p := range styles {
		n := bodyLines(p)
		styleMax = max(styleMax, n)
		c.cap(p, "output style", n, "style")
	}
	if a := caps["always"]; always > a[1] {
		c.r.fail("CLAUDE.md", fmt.Sprintf("always-on set is %d lines (CLAUDE.md + rules with no paths:), hard cap %d", always, a[1]))
	} else if always > a[0] {
		c.warn("CLAUDE.md", fmt.Sprintf("always-on set is %d lines, over the soft cap of %d", always, a[0]))
	}
	s := fmt.Sprintf("caps always-on=%d/%d rules=%d/%d agents=%d rule-max=%d/%d agent-max=%d/%d skill-max=%d/%d style-max=%d/%d",
		always, caps["always"][1], len(rules), maxRules, len(agents), ruleMax, caps["rule"][1],
		agentMax, caps["subagent"][1], skillMax, caps["skill"][1], styleMax, caps["style"][1])
	if c.lean {
		s += " profile=lean"
	}
	return s
}

func hasKey(m map[string]string, k string) bool { _, ok := m[k]; return ok }

// --- settings.json (E60–E64) -------------------------------------------------

const settingsRel = ".claude/settings.json"

// settings checks settings.json and returns its permissions.deny.
func (c *checker) settings() []string {
	S := settingsRel
	b, err := os.ReadFile(c.at(S))
	if err != nil {
		c.r.fail(S, "absent; it holds the hooks and the permissions")
		return nil
	}
	var cfg struct {
		Memory  any `json:"autoMemoryEnabled"`
		MCP     any `json:"enableAllProjectMcpServers"`
		Plugins any `json:"enabledPlugins"`
		Hooks   map[string][]struct {
			Hooks []struct {
				Command string
				Async   bool
			}
		} `json:"hooks"`
		Perms struct {
			Allow []any `json:"allow"`
			Deny  []any `json:"deny"`
		} `json:"permissions"`
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if err := d.Decode(&cfg); err != nil {
		c.r.fail(S, "not a valid settings object: "+err.Error())
		return nil
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		c.r.fail(S, "not valid JSON: more than one JSON value")
		return nil
	}
	for k, v := range map[string]any{"autoMemoryEnabled": cfg.Memory, "enableAllProjectMcpServers": cfg.MCP} {
		if v == nil {
			v = "absent"
		}
		if v != false {
			c.r.fail(S, fmt.Sprintf("`%s` is %v; it must be false: project memory and auto-enabled MCP servers add an authority the tracked context does not declare", k, v))
		}
	}
	if m, ok := cfg.Plugins.(map[string]any); (ok && len(m) > 0) || (!ok && cfg.Plugins != nil && cfg.Plugins != false) {
		c.r.fail(S, "`enabledPlugins` is populated; a plugin is a harness capability nothing here declares")
	}
	if len(cfg.Hooks) == 0 {
		c.r.fail(S, "binds no hooks; the guards and the Stop gate are the harness's boundaries")
	}
	events := make([]string, 0, len(cfg.Hooks))
	for ev := range cfg.Hooks {
		events = append(events, ev)
	}
	slices.Sort(events)
	for _, ev := range events {
		if !slices.Contains(hookEvents, ev) {
			c.r.fail(S, fmt.Sprintf("hook event `%s` is outside the harness's set (%s); a per-machine hook belongs in ~/.claude", ev, strings.Join(hookEvents, ", ")))
		}
		for _, m := range cfg.Hooks[ev] {
			for _, h := range m.Hooks {
				cmd := strings.TrimSpace(h.Command)
				body, suffix := cmd, ""
				for _, x := range []string{"|| exit 2", "|| exit 0"} {
					if b, ok := strings.CutSuffix(cmd, x); ok {
						body, suffix = b, x
					}
				}
				// A binding the manifest does not record and that is not
				// `taco hook` is the project's own: the event set and, on
				// PreToolUse, `|| exit 2` hold it; the rest is the project's (H.2).
				if !c.bound[cmd] && !strings.HasPrefix(cmd, "taco hook") {
					if ev == "PreToolUse" && suffix != "|| exit 2" {
						c.r.fail(S, fmt.Sprintf("`%s` guard `%s` does not end `|| exit 2`; a crashed or missing guard would exit non-blocking and allow the call", ev, cmd))
					}
					// F5: a file it names under the root that is gone fails every call.
					for _, m := range projectFileRE.FindAllStringSubmatch(cmd, -1) {
						if _, err := os.Stat(c.at(m[1])); errors.Is(err, os.ErrNotExist) {
							c.r.fail(S, fmt.Sprintf("`%s` binds `%s`, but %s is absent: every matching call fails; remove the binding or restore the file", ev, cmd, m[1]))
						}
					}
					continue
				}
				f := strings.Fields(body)
				if len(f) != 3 || f[0] != "taco" || f[1] != "hook" || hooks[f[2]] == nil {
					c.r.fail(S, fmt.Sprintf("`%s` binds `%s`; a binding is `taco hook <name>`, one of %s", ev, cmd, strings.Join(slices.Sorted(maps.Keys(hooks)), ", ")))
					continue
				}
				name := f[2]
				if suffix == "|| exit 0" && name != "baseline" {
					c.r.fail(S, fmt.Sprintf("`%s` binds `%s`; only baseline may end `|| exit 0`: a guard must block when taco is missing", ev, cmd))
				}
				if h.Async && name != "log" {
					c.r.fail(S, fmt.Sprintf("`%s` binds `%s` async; only `taco hook log` runs async: an async hook cannot block or answer", ev, cmd))
				}
				if ev == "PreToolUse" && suffix != "|| exit 2" && !(h.Async && name == "log") {
					c.r.fail(S, fmt.Sprintf("`%s` guard `%s` does not end `|| exit 2`; a missing or crashed taco would exit non-blocking and allow the call", ev, cmd))
				}
			}
		}
	}
	if !slices.ContainsFunc(cfg.Perms.Allow, func(a any) bool {
		s, _ := a.(string)
		return strings.HasPrefix(s, "Bash(taco")
	}) {
		c.r.fail(S, "`permissions.allow` does not permit `taco`; the board and the routes the deny messages name are taco commands")
	}
	var deny []string
	for _, x := range cfg.Perms.Deny {
		if s, ok := x.(string); ok {
			deny = append(deny, s)
			for _, mark := range []string{"node_modules", "../"} {
				if strings.Contains(s, mark) {
					c.r.fail(S, fmt.Sprintf("`%s` is statically denied, but guard-writes routes that path; leave it to the hook", s))
				}
			}
		}
	}
	return deny
}

// --- the audit's project rows (setup D4) --------------------------------------

// finding is one audit row's result, with the line to paste; taco check and
// init's audit print the same findings.
type finding struct {
	fail              bool
	where, msg, paste string
}

// payloadGuards are the guards an unbound binding fails (F98's first half).
var payloadGuards = []struct{ name, event, paste string }{
	{"guard-shell", "PreToolUse", `{"matcher": "Bash", "hooks": [{"type": "command", "command": "taco hook guard-shell || exit 2"}]}`},
	{"guard-writes", "PreToolUse", `{"matcher": "Edit|MultiEdit|Write|NotebookEdit", "hooks": [{"type": "command", "command": "taco hook guard-writes || exit 2"}]}`},
	{"stop-gate", "Stop", `{"hooks": [{"type": "command", "command": "taco hook stop-gate", "timeout": 120}]}`},
}

var pathRule = regexp.MustCompile(`^(Read|Edit|Write)\((.*)\)$`)

// projectFileRE is a file a hook command names under the project root.
var projectFileRE = regexp.MustCompile(`\$(?:\{CLAUDE_PROJECT_DIR\}|CLAUDE_PROJECT_DIR)/([^\s"'|&;<>()]+)`)

// projectAudit is D4's project rows over root's .claude/settings.json and
// settings.local.json; it prints no value but rule strings.
func projectAudit(root string) []finding {
	var out []finding
	for _, rel := range []string{settingsRel, localJSON} {
		var s struct {
			AutoMode any `json:"autoMode"`
			Hooks    map[string][]struct {
				Hooks []struct{ Command string }
			} `json:"hooks"`
			Perms struct {
				DefaultMode      any `json:"defaultMode"`
				Allow, Deny, Ask []any
			} `json:"permissions"`
		}
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil || json.Unmarshal(b, &s) != nil {
			continue // settings() reports settings.json; a bad local file is Claude Code's to refuse
		}
		if rel == settingsRel {
			out = append(out, unboundGuards(s.Hooks)...)
			out = append(out, secretBoundary(root, s.Perms.Deny)...)
		}
		if s.AutoMode != nil {
			out = append(out, finding{false, rel, "`autoMode` is ignored in project settings (Claude Code reads it only from the user's file)", `move the "autoMode" block into ${CLAUDE_CONFIG_DIR:-~/.claude}/settings.json`})
		}
		if dm, _ := s.Perms.DefaultMode.(string); dm == "auto" || dm == "bypassPermissions" {
			out = append(out, finding{false, rel, fmt.Sprintf("`permissions.defaultMode` %s does not take effect from project settings", dm), `delete "defaultMode"; taco session passes --permission-mode`})
		}
		for _, l := range [][]any{s.Perms.Allow, s.Perms.Deny, s.Perms.Ask} {
			for _, x := range l {
				r, _ := x.(string)
				m := pathRule.FindStringSubmatch(r)
				if m == nil || !strings.HasPrefix(m[2], "/") || strings.HasPrefix(m[2], "//") {
					continue
				}
				seg, _, _ := strings.Cut(m[2][1:], "/")
				if seg == "" || strings.ContainsAny(seg, "*?[") {
					continue
				}
				if _, err := os.Lstat("/" + seg); err != nil {
					continue
				}
				if _, err := os.Lstat(filepath.Join(root, seg)); err == nil {
					continue
				}
				out = append(out, finding{false, rel, fmt.Sprintf("`%s` is anchored at the project root, so it does not match the absolute path", r), fmt.Sprintf(`"%s(/%s)"`, m[1], m[2])})
			}
		}
	}
	return out
}

// unboundGuards fails each payload guard not bound on its event.
func unboundGuards(hooks map[string][]struct{ Hooks []struct{ Command string } }) []finding {
	var out []finding
	for _, g := range payloadGuards {
		bound := false
		for _, m := range hooks[g.event] {
			for _, h := range m.Hooks {
				if f := strings.Fields(h.Command); len(f) >= 3 && f[0] == "taco" && f[1] == "hook" && f[2] == g.name {
					bound = true
				}
			}
		}
		if !bound {
			out = append(out, finding{true, settingsRel, fmt.Sprintf("`taco hook %s` is not bound on %s; without it the harness's boundary is off", g.name, g.event), "under hooks." + g.event + ": " + g.paste + " (or rerun taco init)"})
		}
	}
	return out
}

// secretBoundary warns on a deny that leaves the secret boundary off (E35):
// guard-writes protects only the names secretNames lists.
func secretBoundary(root string, deny []any) []finding {
	names, err := secretNames(root)
	if err != nil {
		return nil
	}
	var out []finding
	glob := func(n string) bool { return n == "" || n == "*" || n == "**" }
	// F6: a folder deny beside a file deny under that folder has its paste done.
	fileUnder := func(dir string) bool {
		return slices.ContainsFunc(deny, func(y any) bool {
			m := pathRule.FindStringSubmatch(fmt.Sprint(y))
			return m != nil && m[1] == "Read" && strings.HasPrefix(m[2], dir+"/") && !glob(m[2][strings.LastIndex(m[2], "/")+1:])
		})
	}
	for _, x := range deny {
		r, _ := x.(string)
		m := pathRule.FindStringSubmatch(r)
		if m == nil {
			continue
		}
		parts := strings.Split(m[2], "/")
		n := parts[len(parts)-1]
		switch {
		case m[1] == "Read" && glob(n) && (len(parts) == 1 || !fileUnder(strings.Join(parts[:len(parts)-1], "/"))):
			out = append(out, finding{false, settingsRel, fmt.Sprintf("`%s` names no file, so it turns no secret on for guard-writes", r), `"Read(<file>)", one per secret file`})
		case m[1] != "Read" && n != "" && n != "*" && n != "**" && !slices.Contains(names, n):
			out = append(out, finding{false, settingsRel, fmt.Sprintf("`%s` has no Read deny beside it, so the secret boundary is off for it", r), fmt.Sprintf(`"Read(%s)"`, m[2])})
		}
	}
	return out
}

// --- CLAUDE.md markers (E65, as is) ------------------------------------------

func (c *checker) markers() {
	if c.lean {
		return
	}
	md := readLines(c.at("CLAUDE.md"))
	if md == nil && !exists(c.at("CLAUDE.md")) {
		c.r.fail("CLAUDE.md", "absent; it holds the project's sections and the harness block")
		return
	}
	var begins, ends []int
	for i, l := range md {
		if strings.HasPrefix(l, "<!-- harness:begin") {
			begins = append(begins, i+1)
		}
		if strings.HasPrefix(l, "<!-- harness:end -->") {
			ends = append(ends, i+1)
		}
	}
	if len(begins) != 1 || len(ends) != 1 {
		c.r.fail("CLAUDE.md", fmt.Sprintf("%d `<!-- harness:begin` and %d `<!-- harness:end -->` lines; exactly one pair, in order", len(begins), len(ends)))
	} else if begins[0] > ends[0] {
		c.r.fail(fmt.Sprintf("CLAUDE.md:%d", ends[0]), "`<!-- harness:end -->` comes before `<!-- harness:begin`; the pair must be in order")
	}
}

// --- project.json (E66–E69): one decode, one line per bad field ---------------

type session struct {
	Model, Effort, Mode, Use any
}

var (
	prefixRE    = regexp.MustCompile(`^[a-z][a-z0-9]{0,11}$`)
	stageRE     = regexp.MustCompile(`^[a-z][a-z0-9-]{0,9}$`)
	modelRE     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._\[\]-]*$`)
	childRE     = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	entryRE     = regexp.MustCompile(`^/[A-Za-z0-9][A-Za-z0-9:._-]*$`)
	relPathRE   = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
	agentNameRE = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

func oneLine(s string) bool { return s != "" && !strings.ContainsAny(s, "\n") }

func (c *checker) project() {
	P := projectJSON
	b, err := os.ReadFile(c.at(P))
	if err != nil {
		c.r.fail(P, "absent; it holds the herdr prefix, the board's project stages and the session flags")
		return
	}
	var pj map[string]json.RawMessage
	if err := json.Unmarshal(b, &pj); err != nil || pj == nil {
		c.r.fail(P, "not one JSON object")
		return
	}
	bad := func(field, want string) { c.r.fail(P, fmt.Sprintf("`%s` is %s; %s", field, short(pj[field]), want)) }
	field := func(k string, v any) bool { // decodes an optional field; false when ill-typed
		raw, ok := pj[k]
		return !ok || json.Unmarshal(raw, v) == nil
	}

	var prefix string
	if !field("prefix", &prefix) || !prefixRE.MatchString(prefix) {
		bad("prefix", "it must match ^[a-z][a-z0-9]{0,11}$ (herdr names are <prefix>-<unit>, at most 32 characters)")
	}
	var stages []struct {
		Name *string `json:"name"`
		Run  *string `json:"run"`
		Fast any     `json:"fast"`
	}
	if _, ok := pj["stages"]; !ok || !field("stages", &stages) {
		bad("stages", "it must be a list of {name, run} objects")
	}
	seen := map[string]bool{}
	for n, st := range stages {
		if st.Name == nil || st.Run == nil {
			c.r.fail(P, fmt.Sprintf("stages[%d] is not an object with string `name` and `run`", n))
			continue
		}
		name := *st.Name
		switch {
		case !stageRE.MatchString(name):
			c.r.fail(P, fmt.Sprintf("stage name `%s` must match ^[a-z][a-z0-9-]{0,9}$", name))
		case slices.Contains([]string{"corpus", "harness", "stages"}, name):
			c.r.fail(P, fmt.Sprintf("stage name `%s` is reserved (corpus, harness, stages)", name))
		case seen[name]:
			c.r.fail(P, fmt.Sprintf("stage name `%s` is declared twice", name))
		}
		seen[name] = true
		if _, ok := st.Fast.(bool); st.Fast != nil && !ok {
			c.r.fail(P, fmt.Sprintf("stage `%s`: `fast` is %v; true runs it under the Stop gate's fast board, false or absent does not", name, st.Fast))
		}
	}
	var gen map[string]string
	if !field("generated", &gen) || !all(gen, func(k, v string) bool { return k != "" && !strings.ContainsAny(k+v, "\n\t") }) {
		bad("generated", "it must map each root-relative path pattern to the command that writes it, one-line strings without tabs")
	}
	var loads, hints []string
	if !field("secret_loads", &loads) || slices.ContainsFunc(loads, func(s string) bool { return !oneLine(strings.TrimSpace(s)) || strings.Contains(s, "\n") }) {
		bad("secret_loads", "it must be a list of one-line extended regular expressions, each a whole command that loads a secret file")
	}
	if !field("secret_hints", &hints) || slices.ContainsFunc(hints, func(s string) bool { return !oneLine(strings.TrimSpace(s)) || strings.Contains(s, "\n") }) {
		bad("secret_hints", "it must be a list of one-line route hints")
	}
	var keep map[string]string
	if !field("secret_keep", &keep) || !all(keep, func(k, v string) bool {
		return oneLine(strings.TrimSpace(v)) && !strings.Contains(v, "\n") && keepRE.MatchString(k) && !strings.HasPrefix(k, "/") && !strings.Contains(k, "..")
	}) {
		bad("secret_keep", "it must map each root-relative path a session never deletes to its one-line reason")
	}
	for _, k := range [][2]string{
		{"no_progress_hours", "it must be a whole number of hours (0 turns the executive's no-progress stop off, absent is 3)"},
		{"refresh_units", "it must be a whole number of cleared units (0 turns the count's review and refresh off, absent is 20)"},
	} {
		raw, ok := pj[k[0]]
		var v any
		if !ok {
			continue
		}
		json.Unmarshal(raw, &v)
		if f, num := v.(float64); !num || f < 0 || f != float64(int64(f)) || strings.ContainsAny(string(raw), ".eE") {
			bad(k[0], k[1])
		}
	}
	if raw, ok := pj["build_order"]; ok && string(raw) != "null" {
		var bo string
		if json.Unmarshal(raw, &bo) != nil || !relPathRE.MatchString(bo) || !strings.HasSuffix(bo, ".md") || slices.Contains(strings.Split(bo, "/"), "..") {
			bad("build_order", "it must be a root-relative path to a .md file, plain names without `..` (absent is no build order)")
		}
	}
	c.sessions(pj)
	children := c.children(pj)
	c.childHarness(pj, children)
	c.reviewers(pj)
}

func all(m map[string]string, ok func(k, v string) bool) bool {
	for k, v := range m {
		if !ok(k, v) {
			return false
		}
	}
	return true
}

// short prints a raw JSON value for a finding line, cut to one short line.
func short(v json.RawMessage) string {
	if v == nil {
		return "absent"
	}
	s := strings.Join(strings.Fields(string(v)), " ")
	if len(s) > 60 {
		s = s[:57] + "..."
	}
	return s
}

func (c *checker) sessions(pj map[string]json.RawMessage) {
	P := projectJSON
	var ss map[string]json.RawMessage
	raw, present := pj["sessions"]
	if (!present && !c.lean) || (present && (json.Unmarshal(raw, &ss) != nil || ss == nil)) {
		c.r.fail(P, fmt.Sprintf("`sessions` is %s; it must map each role (%s) to {model, effort, mode, use}", short(raw), strings.Join(sessionRoles, ", ")))
		return
	}
	known := append(slices.Clone(sessionRoles), "deploy")
	for _, role := range known {
		v, ok := ss[role]
		if !ok {
			if role != "deploy" && !c.lean {
				c.r.fail(P, fmt.Sprintf("`sessions.%s` is missing; a session cannot launch that role", role))
			}
			continue
		}
		var s session
		if json.Unmarshal(v, &s) != nil || kind(v) != '{' {
			c.r.fail(P, fmt.Sprintf("`sessions.%s` is not an object of model, effort, mode and use", role))
			continue
		}
		if m, ok := s.Model.(string); !ok || !modelRE.MatchString(m) {
			c.r.fail(P, fmt.Sprintf("`sessions.%s.model` is %v; a model name, no spaces", role, s.Model))
		}
		if e, ok := s.Effort.(string); !ok || !slices.Contains(efforts, e) {
			c.r.fail(P, fmt.Sprintf("`sessions.%s.effort` is %v; one of %s", role, s.Effort, strings.Join(efforts, ", ")))
		}
		modes := []string{"plan", "auto"}
		if role == "deploy" {
			modes = append(modes, "default")
		}
		if m, ok := s.Mode.(string); !ok || !slices.Contains(modes, m) {
			c.r.fail(P, fmt.Sprintf("`sessions.%s.mode` is %v; %s", role, s.Mode, strings.Join(modes, " or ")))
		}
		if u, ok := s.Use.(string); !ok || strings.TrimSpace(u) == "" {
			c.r.fail(P, fmt.Sprintf("`sessions.%s.use` is %v; say when a session takes this role", role, s.Use))
		}
	}
	extra := make([]string, 0)
	for role := range ss {
		if !slices.Contains(known, role) {
			extra = append(extra, role)
		}
	}
	slices.Sort(extra)
	for _, role := range extra {
		c.r.fail(P, fmt.Sprintf("`sessions.%s` is not a role taco session knows (%s)", role, strings.Join(known, ", ")))
	}
}

func (c *checker) children(pj map[string]json.RawMessage) map[string]json.RawMessage {
	P := projectJSON
	var ch map[string]json.RawMessage
	if raw, ok := pj["children"]; ok && (json.Unmarshal(raw, &ch) != nil || kind(raw) != '{') {
		c.r.fail(P, fmt.Sprintf("`children` is %s; it must be an object of name → path", short(raw)))
		return nil
	}
	names := make([]string, 0, len(ch))
	for n := range ch {
		names = append(names, n)
	}
	slices.Sort(names)
	root := realpath(c.root)
	for _, name := range names {
		if !childRE.MatchString(name) {
			c.r.fail(P, fmt.Sprintf("child name `%s` must match ^[a-z][a-z0-9_-]{0,31}$", name))
		}
		p, ok := str(ch[name])
		if !ok || !oneLine(p) {
			c.r.fail(P, fmt.Sprintf("child `%s` is %s; it must be a one-line path, relative to the root or absolute (guard-writes ignores any other)", name, short(ch[name])))
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		real := realpathM(p)
		switch {
		case real == root || under(root, real):
			c.r.fail(P, fmt.Sprintf("child `%s` (%s) is the root or above it; a child is a repo beside this one, and guard-writes ignores this entry", name, short(ch[name])))
		case under(real, root):
			c.r.fail(P, fmt.Sprintf("child `%s` (%s) resolves below the root, so its sessions load this CLAUDE.md by ancestor walk; place it beside this repo (harness-spec.md §15)", name, short(ch[name])))
		}
	}
	return ch
}

func (c *checker) childHarness(pj map[string]json.RawMessage, children map[string]json.RawMessage) {
	P := projectJSON
	var own map[string]json.RawMessage
	if raw, ok := pj["child_harness"]; ok && (json.Unmarshal(raw, &own) != nil || kind(raw) != '{') {
		c.r.fail(P, fmt.Sprintf("`child_harness` is %s; it must be an object of child name → {entry, kickoff_dir}", short(raw)))
		return
	}
	names := make([]string, 0, len(own))
	for n := range own {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, name := range names {
		if _, ok := children[name]; !ok {
			c.r.fail(P, fmt.Sprintf("`child_harness.%s` names no `children` entry", name))
		}
		var d map[string]json.RawMessage
		if json.Unmarshal(own[name], &d) != nil || len(d) != 2 || d["entry"] == nil || d["kickoff_dir"] == nil {
			c.r.fail(P, fmt.Sprintf("`child_harness.%s` is %s; it must be exactly {entry, kickoff_dir}", name, short(own[name])))
			continue
		}
		if e, ok := str(d["entry"]); !ok || !entryRE.MatchString(e) {
			c.r.fail(P, fmt.Sprintf("`child_harness.%s.entry` is %s; a slash command, e.g. /ready", name, short(d["entry"])))
		}
		k, ok := str(d["kickoff_dir"])
		if !ok || !relPathRE.MatchString(k) || slices.ContainsFunc(strings.Split(k, "/"), func(s string) bool { return s == "." || s == ".." }) {
			c.r.fail(P, fmt.Sprintf("`child_harness.%s.kickoff_dir` is %s; a path inside the child, relative, with no . or .. segment", name, short(d["kickoff_dir"])))
		}
	}
}

func (c *checker) reviewers(pj map[string]json.RawMessage) {
	P := projectJSON
	raw, ok := pj["reviewers"]
	if !ok {
		return
	}
	var revs []json.RawMessage
	if json.Unmarshal(raw, &revs) != nil || kind(raw) != '[' {
		c.r.fail(P, fmt.Sprintf("`reviewers` is %s; it must be a list of {agent, paths}", short(raw)))
		return
	}
	for n, rv := range revs {
		var d map[string]json.RawMessage
		if json.Unmarshal(rv, &d) != nil || len(d) != 2 || d["agent"] == nil || d["paths"] == nil {
			c.r.fail(P, fmt.Sprintf("reviewers[%d] is %s; it must be exactly {agent, paths}", n, short(rv)))
			continue
		}
		if a, ok := str(d["agent"]); !ok || !agentNameRE.MatchString(a) || !isFile(c.at(".claude/agents/"+a+".md")) {
			c.r.fail(P, fmt.Sprintf("reviewers[%d].agent is %s; it must name a .claude/agents/<agent>.md", n, short(d["agent"])))
		}
		ps, ok := strList(d["paths"])
		if !ok || len(ps) == 0 || slices.ContainsFunc(ps, func(x string) bool { return !oneLine(x) || strings.HasPrefix(x, "/") }) {
			c.r.fail(P, fmt.Sprintf("reviewers[%d].paths is %s; it must be a non-empty list of root-relative one-line path patterns", n, short(d["paths"])))
		}
	}
}

// --- tree: the ignore probes (E71, E64) --------------------------------------

func (c *checker) tree(deny []string) {
	if c.git("rev-parse", "--is-inside-work-tree") != nil {
		return
	}
	probes := []string{"work/scratch/probe"}
	if exists(c.at(localJSON)) {
		probes = append(probes, localJSON)
	}
	var secrets []string
	for _, d := range deny {
		if !strings.HasPrefix(d, "Read(") || !strings.HasSuffix(d, ")") {
			continue
		}
		p := d[len("Read(") : len(d)-1]
		if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "~") {
			continue
		}
		parts := strings.Split(p, "/")
		if n := parts[len(parts)-1]; n != "" && !strings.ContainsAny(n, "*?[") && !slices.Contains(secrets, n) {
			secrets = append(secrets, n)
		}
	}
	slices.Sort(secrets)
	for _, p := range append(probes, secrets...) {
		if !c.ignored(p) {
			c.r.fail(".gitignore", p+" is not ignored; one `git add -A` would commit it")
		}
	}
}

// --- citations (E75) ---------------------------------------------------------

var (
	spanRE   = regexp.MustCompile("`([^`\n]+)`")
	rootMDRE = regexp.MustCompile(`^[A-Z][A-Za-z0-9_-]*\.md$`)
	procRE   = regexp.MustCompile("`/([a-z][a-z0-9-]+)`")
	anchorRE = regexp.MustCompile(`[@#].*$`)
	lineNoRE = regexp.MustCompile(`:\d+(?:[-–]\d+)?$`)
)

func (c *checker) shipped(name string) bool {
	return isFile(c.at(".claude/skills/"+name+"/SKILL.md")) || isFile(c.at(".claude/agents/"+name+".md"))
}

func (c *checker) citations() {
	type cited struct {
		path   string
		strict bool // a missing path is a finding, not a warn
	}
	var files []cited
	add := func(strict bool, ps ...string) {
		for _, p := range ps {
			files = append(files, cited{p, strict})
		}
	}
	add(true, c.at("CLAUDE.md"))
	add(true, c.ours(glob(c.at(".claude/skills/*/SKILL.md")))...)
	add(false, c.ours(glob(c.at(".claude/skills/*/references/*.md")))...)
	add(true, glob(c.at(".claude/rules/*.md"))...)
	add(true, c.ours(glob(c.at(".claude/agents/*.md")))...)
	add(true, glob(c.at(".claude/output-styles/*.md"))...)
	add(false, c.at(".claude/harness-spec.md"))
	for _, f := range files {
		for no, line := range readLines(f.path) {
			where := fmt.Sprintf("%s:%d", c.rel(f.path), no+1)
			for _, m := range spanRE.FindAllStringSubmatch(line, -1) {
				parts := strings.Fields(m[1])
				if len(parts) == 0 {
					continue
				}
				tok := parts[0]
				if !(strings.HasPrefix(tok, ".claude/") || strings.HasPrefix(tok, "docs/") || strings.HasPrefix(tok, "work/") || rootMDRE.MatchString(strings.TrimRight(tok, ".,;:)"))) {
					continue
				}
				if strings.ContainsAny(tok, "<*{$") {
					continue
				}
				tok = strings.TrimRight(lineNoRE.ReplaceAllString(anchorRE.ReplaceAllString(tok, ""), ""), ".,;:)")
				if exists(c.at(tok)) || tok == localJSON || tok == customizations || c.ignored(tok) {
					continue
				}
				msg := fmt.Sprintf("cites `%s`, which does not exist; create it or fix the citation", tok)
				if f.strict {
					c.r.fail(where, msg)
				} else {
					c.warn(where, msg)
				}
			}
			for _, m := range procRE.FindAllStringSubmatch(line, -1) {
				if !slices.Contains(builtins, m[1]) && !c.shipped(m[1]) {
					c.r.fail(where, fmt.Sprintf("names `/%s`, which this harness does not ship; a route that reads as available and is not costs a turn to discover", m[1]))
				}
			}
		}
	}
}
