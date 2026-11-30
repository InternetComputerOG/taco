// This file holds `taco hook <name>` (REFERENCE.md Hooks): the one dispatcher every
// hook enters, what the hooks share (E1–E3, E5), guard-shell (E23; its lexer
// is shell.go), guard-writes (E7–E13), the hook log and `log`, baseline and
// stop-gate (E36–E45).
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// hookInput is one hook call: the payload, read once, and its project root.
type hookInput struct {
	e       *env
	root    string // CLAUDE_PROJECT_DIR (else cwd), symlinks resolved (E2)
	payload map[string]any
	rec     map[string]any // fields a hook adds to its own record (the stop gate's verdict)
}

// hooks maps each name to its check, which returns the JSON object to print,
// or nil for nothing. The guards return a deny reason or "" (E1), wrapped by
// deny. Set in init: stop-gate reaches check.go, which reads this map (E61).
var hooks map[string]func(h *hookInput) any

func init() {
	hooks = map[string]func(h *hookInput) any{
		"baseline":     baseline,
		"guard-shell":  deny(guardShell),
		"guard-writes": deny(guardWrites),
		"log":          logEvent,
		"stop-gate":    stopGate,
	}
}

func deny(check func(h *hookInput) string) func(h *hookInput) any {
	return func(h *hookInput) any {
		if reason := check(h); reason != "" {
			return map[string]any{"hookSpecificOutput": map[string]string{
				"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": reason}}
		}
		return nil
	}
}

const hookUsage = "hook <name>: run a hook on Claude Code's JSON on stdin (baseline, guard-shell, guard-writes, log, stop-gate); print one JSON object or nothing, exit 0, and append a record to the hook log; `hook stop-gate --fingerprint` prints the tree key; exit 2 usage"

// cmdHook is the dispatcher: `logging` attaches here (D16). It fails closed:
// an input that is not one JSON object denies.
func cmdHook(e *env, args []string) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprintln(e.stdout, wrap("usage: taco "+hookUsage))
		return exitOK
	}
	if len(args) == 2 && args[0] == "stop-gate" && args[1] == "--fingerprint" {
		fmt.Fprintln(e.stdout, fingerprint(hookRoot(e)))
		return exitOK
	}
	if len(args) != 1 {
		return usage(e, "hook", fmt.Sprintf("takes one hook name, got %d arguments", len(args)))
	}
	check, ok := hooks[args[0]]
	if !ok {
		return usage(e, "hook", fmt.Sprintf("unknown hook %q", args[0]))
	}
	start := time.Now()
	var out any
	h := &hookInput{e: e, root: hookRoot(e)}
	b, err := io.ReadAll(e.stdin)
	parsed := err == nil && json.Unmarshal(b, &h.payload) == nil && h.payload != nil
	if args[0] == "log" {
		// F86: the event record before the token read, so a Stop's record
		// precedes its stop gate's; log prints nothing.
		h.record("log", nil, start)
		if parsed {
			check(h)
		}
		return exitOK
	}
	if !parsed {
		// Fail closed in each event's own dialect (F1): a Stop event ignores
		// the PreToolUse deny shape; log and baseline print nothing.
		const bad = "This hook payload is not a JSON object, so the hook could not inspect it. Refusing rather than allowing an unchecked operation. Re-issue the call."
		switch args[0] {
		case "stop-gate":
			out = map[string]any{"decision": "block", "reason": bad}
		case "baseline":
		default:
			out = deny(func(*hookInput) string { return bad })(h)
		}
	} else {
		out = check(h)
	}
	if out != nil {
		b, _ := json.Marshal(out)
		fmt.Fprintln(e.stdout, string(b))
	}
	h.record(args[0], out, start)
	return exitOK
}

// hookRoot is the project root, symlink-resolved (E2), so a repo reached
// through a symlinked path still owns its files. It is CLAUDE_PROJECT_DIR,
// else the nearest project above the cwd (D11, as dispatch finds it), else
// the cwd.
func hookRoot(e *env) string {
	r := projectRoot(e, true)
	if r == "" {
		r = e.cwd
	}
	return realpathM(r)
}

// realpathM is `realpath -m`: absolute and clean first, so a `..` never
// survives a prefix that does not exist, then init.go's realpath.
func realpathM(p string) string {
	p, _ = filepath.Abs(p)
	return realpath(p)
}

// secretNames is the secret list (E3): the last path component of each
// Read(…) entry of <root>/.claude/settings.json permissions.deny, less ""
// and bare globs. A settings.json that is missing, not exactly one JSON
// value, or ill-typed is an error, and a guard that cannot list the secrets
// denies.
func secretNames(root string) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(root, ".claude", "settings.json"))
	if err != nil {
		return nil, err
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(b))
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("settings.json is not one JSON value")
	}
	s, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("settings.json is not an object")
	}
	perms := map[string]any{}
	if p, set := s["permissions"]; set && p != nil && p != false {
		if perms, ok = p.(map[string]any); !ok {
			return nil, errors.New("permissions is not an object")
		}
	}
	var deny []any
	if dv, set := perms["deny"]; set && dv != nil && dv != false {
		if deny, ok = dv.([]any); !ok {
			return nil, errors.New("permissions.deny is not a list")
		}
	}
	var names []string
	seen := map[string]bool{}
	for _, x := range deny {
		r, _ := x.(string)
		if !strings.HasPrefix(r, "Read(") || !strings.HasSuffix(r, ")") {
			continue
		}
		parts := strings.Split(r[len("Read("):len(r)-1], "/")
		n := parts[len(parts)-1]
		if n != "" && n != "*" && n != "**" && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	return names, nil
}

// toolPath is the target of an Edit or Write (E5): the key varies by tool.
func (h *hookInput) toolPath() string {
	in, _ := h.payload["tool_input"].(map[string]any)
	for _, v := range []any{in["file_path"], in["path"], in["notebook_path"], h.payload["file_path"]} {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// projectJSON decodes <root>/.claude/project.json, nil when it does not.
func readProject(root string) map[string]any {
	var pj map[string]any
	b, err := os.ReadFile(filepath.Join(root, projectJSON))
	if err != nil || json.Unmarshal(b, &pj) != nil {
		return nil
	}
	return pj
}

// shGlob compiles a sh case pattern, anchored. As in `case`, `*` and `?`
// match `/` too (a `generated` pattern, E12).
func shGlob(pat string) *regexp.Regexp {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(pat); i++ {
		switch c := pat[i]; c {
		case '*':
			b.WriteString("(?s:.*)")
		case '?':
			b.WriteString("(?s:.)")
		case '\\':
			if i+1 < len(pat) {
				i++
				b.WriteString(regexp.QuoteMeta(pat[i : i+1]))
			} else {
				b.WriteString(`\\`)
			}
		case '[':
			j := i + 1
			if j < len(pat) && (pat[j] == '!' || pat[j] == '^') {
				j++
			}
			if j < len(pat) && pat[j] == ']' {
				j++
			}
			for j < len(pat) && pat[j] != ']' {
				j++
			}
			if j >= len(pat) {
				b.WriteString(`\[`)
				continue
			}
			class := pat[i+1 : j]
			if class[0] == '!' {
				class = "^" + class[1:]
			}
			b.WriteString("[" + strings.ReplaceAll(class, `\`, `\\`) + "]")
			i = j
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return regexp.MustCompile(`^` + regexp.QuoteMeta(pat) + `$`)
	}
	return re
}

// under reports whether p lies strictly inside dir.
func under(p, dir string) bool {
	return strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

var assignRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\+?=`)

// guardShell (E14–E35): agents never force-push, never push main from another
// branch, never delete a tracked tree or a kept path, and, once
// .claude/settings.json denies a file to Read, never read that secret file
// other than through the test and git questions or a declared load route.
// It reads one simple command by the lexer (shell.go; E23 refuses the rest),
// so talking about a forbidden operation (echoing it, grepping for it, a
// commit message) is allowed; only invoking it is refused.
//
// Leftover risk, stated rather than hidden (E14, with the suite's "Known
// gaps", E98): this is a boundary against the ordinary ways a secret reaches
// a transcript — naming the file, a recursive search over the root or a
// directory holding one, a search that ignores .gitignore. It is not a
// sandbox. Not recognised: a command that reads every file without naming one
// (`find -exec cat`, an archive of `.`), a name composed from variables
// (`cat ${f}v`), `~user/…` operands, a glob over a pattern-only secret
// (`cat *`, or `a.pe?` beside a `*.pem` deny), a dot-file that matches a
// pattern secret (`.x.pem`: a pattern matches as a glob does, so a jq filter
// such as `.key` is not taken for a file), a deny written with a case class
// (`[[:upper:]]*.key`: patterns are lowercased), and a secret list emptied by
// an Edit-only deny or `Read(*)` (E35; secretNames). The settings Read deny and
// the rule that no session reads a secret file cover those. Over-refused, on
// purpose: once a literal secret has no leading dot (`secrets.json`), every
// glob that could expand to it (`*`, `*.json`).
func guardShell(h *hookInput) string {
	in, _ := h.payload["tool_input"].(map[string]any)
	c, _ := in["command"].(string)
	if c == "" {
		c, _ = h.payload["command"].(string)
	}
	if c == "" {
		return "This shell event carries no command string the harness can read, so the destructive-operation guard could not inspect it. Refusing rather than running an unchecked command. Re-issue the command as ordinary text."
	}
	g := &shellGuard{h: h, base: h.root}
	if d, _ := h.payload["cwd"].(string); d != "" {
		g.base = d
	}
	names, err := secretNames(h.root)
	if err != nil {
		return "The secret-file list is the Read denies of .claude/settings.json, and that file is missing or not valid JSON with a permissions.deny list, so no command can be checked. Repair .claude/settings.json with the Edit tool (the write guard keeps it writable), then retry."
	}
	g.load(names)
	return g.check(c, 0)
}

// shellGuard holds what one guard-shell call reads once.
type shellGuard struct {
	h      *hookInput
	base   string   // where the command runs: the payload's cwd, else the root
	lits   []string // literal secret names, lowercased
	pats   []string // pattern secret names, lowercased
	nameRE *regexp.Regexp
	exRE   *regexp.Regexp
	pj     map[string]any
	routes []*regexp.Regexp // secret_loads, each matched against the whole command (E26)
	route  string           // the secret deny, with the project's hints
	trees  map[string]bool
}

// arg is one argument as the shell hands it over: a word's brace form.
type arg struct {
	f form
	w *word
}

func (a arg) text() string { return a.f.text }

func (g *shellGuard) load(names []string) {
	g.pj = readProject(g.h.root)
	var quoted []string
	for _, n := range names {
		n = strings.ToLower(n)
		if strings.ContainsAny(n, "*?[") {
			g.pats = append(g.pats, n)
		} else {
			g.lits = append(g.lits, n)
			quoted = append(quoted, regexp.QuoteMeta(n))
		}
	}
	if len(quoted) > 0 {
		nre := "(?:" + strings.Join(quoted, "|") + ")"
		// A name is the file when no name character follows it, and when none
		// precedes it unless an option cluster with no `=` or `.` in it does
		// (`-F.env`, `-0a.env`, `-#K.env`): `process.env.X`, `foo.env`,
		// `.envrc` and a host ending in the name are other things, while
		// `-F.env`, `a/.env` and `.env.local` all name the file. Its
		// `.example` sibling holds names only and is taken out first.
		g.nameRE = regexp.MustCompile(`(?:(?:^|[^a-z0-9_.-])|(?:^|\s)-[^\s=.]*)` + nre + `(?:[^a-z0-9_-]|$)`)
		g.exRE = regexp.MustCompile(nre + `\.example([^a-z0-9_.-]|$)`)
	}
	for _, v := range listOf(g.pj["secret_loads"]) {
		r, ok := v.(string)
		if !ok || strings.Contains(r, "\n") {
			continue
		}
		// A whole-string match (E26): a route written `x)|(.*` cannot escape
		// anchors, because there are none to escape; one that does not compile
		// is no route.
		if re, err := regexp.Compile(r); err == nil {
			re.Longest()
			g.routes = append(g.routes, re)
		}
	}
	g.route = "This command names a secret file — one .claude/settings.json denies to Read — and no session reads, prints or copies those. Sanctioned routes: `test -e|-f|-s <file>` or `git check-ignore|ls-files|status|log <file>` (git from PATH, log without -p) to ask about it, or a load route .claude/project.json declares in `secret_loads`, as the whole command, unquoted; each with the name written plainly. Variable names belong in its .example sibling."
	var hints []string
	for _, v := range listOf(g.pj["secret_hints"]) {
		if s, ok := v.(string); ok {
			hints = append(hints, s)
		}
	}
	for _, k := range g.keep() {
		hints = append(hints, fmt.Sprintf("never delete %s (%s)", k, g.keepReason(k)))
	}
	if len(hints) > 0 {
		g.route += " This project's own routes: " + strings.Join(hints, "; ") + "."
	}
}

func listOf(v any) []any { l, _ := v.([]any); return l }

var keepRE = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)

// keep is secret_keep's paths (root-relative), sorted for a stable deny.
func (g *shellGuard) keep() []string {
	m, _ := g.pj["secret_keep"].(map[string]any)
	var ks []string
	for k, v := range m {
		if _, ok := v.(string); ok && keepRE.MatchString(k) {
			ks = append(ks, k)
		}
	}
	slices.Sort(ks)
	return ks
}

func (g *shellGuard) keepReason(k string) string {
	m, _ := g.pj["secret_keep"].(map[string]any)
	s, _ := m[k].(string)
	return s
}

const (
	oneCommand = "One simple command per call, and this one holds %s; %s."
	sendParts  = "send the parts as separate calls in one message"
	sendInner  = "run the inner command first, then write its output into this one"
	sendFile   = "write the text with the Write tool, then run or pass that file"
)

// sendInstead is the form to send for a construct shell.go names (F75); any
// other is sent as its parts.
var sendInstead = map[string]string{
	"a heredoc `<<`":                       sendFile,
	"a here-string `<<<`":                  sendFile,
	"a command substitution `$(…)`":        sendInner,
	"a command substitution inside `${…}`": sendInner,
	"a backtick":                           sendInner,
	"a backtick inside double quotes, which is a command substitution (write that argument in single quotes, or escape each backtick as \\`)": sendInner,
	"`&` (a background job)": "run it alone with the Bash tool's run_in_background",
}

// oneCommandRefusal names each construct c holds with the form to send in
// its place, the rule stated once. The lexer stops at the first construct,
// so the text after each separator is read again.
func oneCommandRefusal(c string) string {
	type item struct{ what, form string }
	var items []item
	for n := 0; n < 20; n++ {
		_, err := lex(c)
		le, _ := err.(*lexError)
		if le == nil || !le.compound {
			break
		}
		it := item{le.what, sendInstead[le.what]}
		if le.next > 0 {
			c = c[le.next:]
			if f := strings.Fields(c); it.what == "a pipe `|`" && len(f) > 0 && slices.Contains([]string{"head", "tail", "grep"}, filepath.Base(f[0])) {
				it = item{it.what + " into " + filepath.Base(f[0]), "run the command alone and Read its saved output"}
			}
		}
		if it.form == "" {
			it.form = sendParts
		}
		if !slices.Contains(items, it) {
			items = append(items, it)
		}
		if le.next == 0 {
			break
		}
	}
	if len(items) == 1 {
		return fmt.Sprintf(oneCommand, items[0].what, items[0].form)
	}
	var ps []string
	for _, it := range items {
		ps = append(ps, it.what+" ("+it.form+")")
	}
	return "One simple command per call, and this one holds several: " + strings.Join(ps, "; ") + "."
}

// check judges one command string: E23, then the checks. depth counts the
// `sh -c` and `eval` payloads it is inside.
func (g *shellGuard) check(c string, depth int) string {
	cmd, err := lex(c)
	if err != nil {
		if le := err.(*lexError); !le.compound {
			return fmt.Sprintf("The guard reads one simple command and cannot read this one: %s. Write it as plain words with balanced quotes.", le.what)
		}
		return oneCommandRefusal(c)
	}
	first := cmd.words[0]
	switch filepath.Base(first.forms[0].text) {
	case "cd":
		return fmt.Sprintf(oneCommand, "a first word `cd`", "name the directory in the command instead: an absolute path, the tool's own -C, or env -C <dir> <command>")
	case "timeout":
		return fmt.Sprintf(oneCommand, "a first word `timeout`", "use the tool's own timeout")
	}
	if assignRE.MatchString(first.raw) {
		return fmt.Sprintf(oneCommand, "a first word that is a `VAR=` assignment", "send env VAR=… <command> instead")
	}

	var argv []arg
	for i := range cmd.words {
		for _, f := range cmd.words[i].forms {
			argv = append(argv, arg{f, &cmd.words[i]})
		}
	}
	at, dir := headAt(argv, g.base)
	hd := argv[at:]
	// `env -C <dir>` moves every check below, and a payload, to that directory.
	defer func(b string) { g.base = b }(g.base)
	g.base = dir
	if r := g.gitChecks(hd); r != "" {
		return r
	}
	if r := g.rmChecks(hd); r != "" {
		return r
	}
	// An `sh -c` payload, or eval's words, run as one more command.
	if depth < 3 {
		for _, p := range payloads(hd) {
			if r := g.check(p, depth+1); r != "" {
				return r
			}
		}
	}
	// The secret boundary is opt-in (E22): with no Read deny nothing below
	// refuses (harness-spec.md §7).
	if len(g.lits)+len(g.pats) == 0 {
		return ""
	}
	if r := g.secretChecks(c, cmd, argv, hd, depth); r != "" {
		return r
	}
	if r := g.grepCheck(argv); r != "" {
		return r
	}
	// rg and git grep skip ignored files by default; these flags turn that off (E33).
	if len(hd) > 0 && filepath.Base(hd[0].text()) == "rg" {
		for _, a := range hd[1:] {
			if t := a.text(); rgNoIgnoreRE.MatchString(t) || strings.HasPrefix(t, "--no-ignore") {
				return noIgnore
			}
		}
	}
	if sub, rest, _ := gitSub(hd, g.base); sub == "grep" {
		for _, a := range rest {
			if t := a.text(); t == "--no-index" || t == "--no-exclude-standard" {
				return noIgnore
			}
		}
	}
	// `herdr pane run` types its command after whatever input is pending in
	// the pane (measured: send-text `echo A-`, then pane run `echo B`, ran
	// `echo A-echo B`), so while a load route runs through `pane run`, a
	// send-text must end its text in a newline (E34).
	if len(hd) > 3 && filepath.Base(hd[0].text()) == "herdr" && hd[1].text() == "pane" && hd[2].text() == "send-text" && g.paneRoute() &&
		!strings.HasSuffix(hd[len(hd)-1].text(), "\n") {
		return "herdr pane run appends to input a pane already holds, and this project declares a load route through pane run, so a send-text must not leave text pending. End the text in a newline (a quoted text whose closing quote stands on the next line, or $'…\\n'), or use herdr pane run."
	}
	return ""
}

var rgNoIgnoreRE = regexp.MustCompile(`^-[a-zA-Z]*u[a-zA-Z]*$`)

const noIgnore = "A search that ignores .gitignore reads the ignored secret files. Drop -u/--no-ignore (rg) or --no-index/--no-exclude-standard (git grep); ignored files are run state and secrets, never search targets."

var paneRunRE = regexp.MustCompile(`pane\s+run`)

func (g *shellGuard) paneRoute() bool {
	for _, v := range listOf(g.pj["secret_loads"]) {
		if s, ok := v.(string); ok && paneRunRE.MatchString(s) {
			return true
		}
	}
	return false
}

// headAt skips the wrappers that run the next word as the command: sudo,
// nohup, exec, command, npx, `npm|pnpm|yarn exec|dlx|run`, env and its
// assignments, its options, and the values of -C/--chdir and -u/--unset. dir
// is base moved by env's -C (F80).
func headAt(argv []arg, base string) (i int, dir string) {
	dir = base
	for i < len(argv) {
		switch filepath.Base(argv[i].text()) {
		case "sudo", "nohup", "exec", "command", "npx":
			i++
		case "npm", "pnpm", "yarn":
			if i+1 < len(argv) && slices.Contains([]string{"exec", "dlx", "run"}, argv[i+1].text()) {
				i += 2
				continue
			}
			return i, dir
		case "env":
			for i++; i < len(argv); i++ {
				t := argv[i].text()
				if v, ok := strings.CutPrefix(t, "--chdir="); ok {
					dir = abs(dir, v)
				} else if (t == "-C" || t == "--chdir") && i+1 < len(argv) {
					dir = abs(dir, argv[i+1].text())
					i++
				} else if (t == "-u" || t == "--unset") && i+1 < len(argv) {
					i++
				} else if len(t) > 2 && t[:2] == "-C" {
					dir = abs(dir, t[2:])
				} else if !assignRE.MatchString(t) && !strings.HasPrefix(t, "-") {
					break
				}
			}
		default:
			if !assignRE.MatchString(argv[i].text()) {
				return i, dir
			}
			i++
		}
	}
	return i, dir
}

// payloads are the command strings a shell runs from this one: `sh -c <p>`
// (sh, bash, dash, zsh, any option cluster holding c) and eval's words.
func payloads(hd []arg) []string {
	if len(hd) == 0 {
		return nil
	}
	switch filepath.Base(hd[0].text()) {
	case "eval":
		var ws []string
		for _, a := range hd[1:] {
			ws = append(ws, a.text())
		}
		if len(ws) > 0 {
			return []string{strings.Join(ws, " ")}
		}
	case "sh", "bash", "dash", "zsh":
		for i := 1; i+1 < len(hd); i++ {
			if t := hd[i].text(); len(t) > 1 && t[0] == '-' && t[1] != '-' && strings.Contains(t, "c") {
				return []string{hd[i+1].text()}
			}
		}
	}
	return nil
}

var gitDirOpts = []string{"--git-dir", "--work-tree", "--namespace", "--exec-path", "--config-env"}

// gitSub reads a git command (any path to git) through Git's own options:
// its subcommand, the words after it, and the directory each `-C` moves to.
func gitSub(hd []arg, base string) (sub string, rest []arg, dir string) {
	dir = base
	if len(hd) == 0 || filepath.Base(hd[0].text()) != "git" {
		return "", nil, dir
	}
	i := 1
	for i < len(hd) {
		t := hd[i].text()
		switch {
		case (t == "-C" || t == "-c" || slices.Contains(gitDirOpts, t)) && i+1 < len(hd):
			if t == "-C" {
				dir = abs(dir, hd[i+1].text())
			}
			i += 2
		case strings.HasPrefix(t, "-"):
			i++
		default:
			return t, hd[i+1:], dir
		}
	}
	return "", nil, dir
}

var mainRefRE = regexp.MustCompile(`^\+?(.*:)?(refs/heads/)?main$`)
var deleteMainRE = regexp.MustCompile(`^:(refs/heads/)?main$`)
var cleanForceRE = regexp.MustCompile(`^-[a-zA-Z]*f[a-zA-Z]*$`)

// gitChecks: a force-push (E15), a push word the shell has still to expand
// (E16), a push deleting main or naming it off main (E17), `git clean -f`
// (E18).
func (g *shellGuard) gitChecks(hd []arg) string {
	sub, rest, dir := gitSub(hd, g.base)
	switch sub {
	case "clean":
		// Any forcing flag, in any cluster order: `-fd` and `-df` are one command.
		for _, a := range rest {
			if t := a.text(); t == "--force" || cleanForceRE.MatchString(t) {
				return "git clean -f deletes untracked work with no undo. Remove one path deliberately instead (git clean -n shows what it would delete)."
			}
		}
		return ""
	case "commit":
		// F61: plain git commit is no way around taco commit's refusal.
		if open, ended := reviewer(g.h.e, g.h.root, g.h.session()); open || ended {
			return "A review architect commits by taco commit -m <subject> <doc> [work/ledger.md], which checks the paths; never by git commit."
		}
		root := projectRoot(&env{nil, nil, nil, dir, g.h.e.getenv}, false)
		if root == "" {
			return ""
		}
		return liveRefusal(g.h.e, root)
	case "push":
	default:
		return ""
	}
	// The branch is read where the push runs (E17 below; F7 names it here).
	out, err := exec.Command("git", "-C", dir, "symbolic-ref", "-q", "--short", "HEAD").Output()
	br := strings.TrimSpace(string(out))
	for _, a := range rest {
		t := a.text()
		if t == "--force" || strings.HasPrefix(t, "--force=") || strings.HasPrefix(t, "--force-with-lease") ||
			len(t) > 1 && t[0] == '+' || len(t) > 1 && t[0] == '-' && t[1] != '-' && strings.Contains(t, "f") {
			b := br
			if b == "" {
				b = "<branch>"
			}
			return fmt.Sprintf("Force-push is refused. Commit the fix on top and push %s normally (git push -q origin %s); never rewrite a pushed branch.", b, b)
		}
	}
	// A variable, a `$'…'` spelling, a brace list, a glob or a line
	// continuation may hold a forced ref or a deletion.
	for _, a := range rest {
		if strings.ContainsAny(a.w.raw, "$`{*?[") || strings.Contains(a.w.raw, "\\\n") {
			return "This push holds a word the shell has still to expand (a variable, a $'…' spelling, a substitution, a brace list, a glob or a line continuation), which this guard cannot read: the hidden word may be a forced ref or a deletion. Write the remote and the branch literally, on one line: git push -q origin main."
		}
	}
	names, del := false, false
	for _, a := range rest {
		t := a.text()
		if deleteMainRE.MatchString(t) {
			return deleteMain
		}
		del = del || t == "--delete" || t == "-d"
		names = names || mainRefRE.MatchString(t) || t == "--all" || t == "--mirror"
	}
	if del && names {
		return deleteMain
	}
	// `main` is one ref every worktree shares, so a push naming it from a
	// loop's run/<run> checkout would move the conductor's main
	// (harness-spec.md §15).
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 128 || err != nil && !errors.As(err, &ee) {
		return "" // not a repository: nothing to push
	}
	if br == "main" {
		return ""
	}
	// No refspec (at most the remote): the target is @{push} or @{upstream}.
	if !names {
		n := 0
		for i := 0; i < len(rest); i++ {
			t := rest[i].text()
			if slices.Contains([]string{"-o", "--push-option", "--repo", "--receive-pack", "--exec"}, t) {
				i++
			} else if !strings.HasPrefix(t, "-") {
				n++
			}
		}
		if n <= 1 {
			for _, ref := range []string{"@{push}", "@{upstream}"} {
				o, _ := exec.Command("git", "-C", dir, "rev-parse", "-q", "--abbrev-ref", ref).Output()
				if t := strings.TrimSpace(string(o)); t == "main" || strings.HasSuffix(t, "/main") {
					names = true
				}
			}
		}
	}
	if !names {
		return ""
	}
	on, push := br, br
	if br == "" {
		on, push = "a detached HEAD", "<branch>"
	}
	return fmt.Sprintf("This checkout is on %s, not main, and main is one ref every worktree shares: a push naming it here would move the conductor's main. Push this checkout's branch: git push -q origin %s. Only the conductor's merge unit pushes main (loops.md §6).", on, push)
}

const deleteMain = "Deleting main on a remote is refused: main is never deleted, from any checkout. Delete the branch you meant by its own name (git push origin --delete run/<run>)."

// rmChecks: an rm of a tracked top-level tree (E19), of the root, home or a
// bare glob, or of a secret_keep path (E20). Git is asked for the trees only
// when the command is an rm.
func (g *shellGuard) rmChecks(hd []arg) string {
	if len(hd) == 0 || filepath.Base(hd[0].text()) != "rm" {
		return ""
	}
	var ops []arg
	opts := true
	for _, a := range hd[1:] {
		t := a.text()
		if opts && t == "--" {
			opts = false
		} else if !opts || !strings.HasPrefix(t, "-") || t == "-" {
			ops = append(ops, a)
		}
	}
	for _, a := range ops {
		t := a.text()
		unq := len(t) > 0 && !a.f.lit[0]
		if t == "" {
			continue // rm "" removes nothing
		}
		// The operand where the command runs, taken relative to the root (F81).
		// Its last element is left unresolved (rm removes a link, not its
		// target) but for a trailing /, which rm follows.
		p := abs(realpathM(g.base), t)
		if strings.HasSuffix(t, "/") {
			p = realpathM(p)
		} else {
			p = filepath.Join(realpathM(filepath.Dir(p)), filepath.Base(p))
		}
		if p == g.h.root || p == "/" || unq && (t == "*" || t == "~") || a.w.expand && (t == "$HOME" || t == "${HOME}") {
			return "Refusing rm on the repo root, the home directory, or a bare glob. Name the path you mean."
		}
		if !under(p, g.h.root) {
			continue // not this repo's: a sibling's folder is not its tree
		}
		p = p[len(g.h.root)+1:]
		if g.tree(p) {
			return "Destructive tree operation refused. That directory is a whole tracked top-level tree and is never repaired by deletion. Deleting a path *inside* it, by name, is allowed."
		}
		for _, k := range g.keep() {
			k = strings.TrimSuffix(k, "/")
			if p == k || strings.HasPrefix(p, k+"/") {
				return fmt.Sprintf("This deletes %s, which .claude/project.json keeps: %s. Deleting it is data loss, so no session does it; the developer removes it by hand when the project no longer needs it.", k, g.keepReason(k))
			}
		}
	}
	return ""
}

var treeNameRE = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// tree reports a top-level directory HEAD tracks, or one of the harness's
// own three.
func (g *shellGuard) tree(name string) bool {
	if g.trees == nil {
		g.trees = map[string]bool{".claude": true, ".git": true, "work": true}
		out, _ := exec.Command("git", "-C", g.h.root, "ls-tree", "-d", "--name-only", "HEAD").Output()
		for _, n := range strings.Split(string(out), "\n") {
			if treeNameRE.MatchString(n) {
				g.trees[n] = true
			}
		}
	}
	return g.trees[name]
}

// secretChecks (E25–E31): a command that names, globs or brace-expands to a
// secret is refused, but the sanctioned questions and a declared load route.
func (g *shellGuard) secretChecks(c string, cmd *simple, argv, hd []arg, depth int) string {
	// A declared load route, as the whole command, one line of plain words
	// (E26): no quote, substitution, redirect, glob or brace can ride along.
	routed := false
	if depth == 0 && plainLineRE.MatchString(c) {
		lc := strings.Join(strings.Fields(c), " ")
		for _, re := range g.routes {
			if loc := re.FindStringIndex(lc); loc != nil && loc[0] == 0 && loc[1] == len(lc) {
				routed = true
				break
			}
		}
	}
	reads := false // a redirect from a file runs a reader first
	for _, r := range cmd.redirs {
		reads = reads || strings.Contains(r.op, "<")
	}
	// A wrapper changes what runs (`env PAGER=… git log`), so a sanctioned
	// head after one is not sanctioned (E27).
	sanct := routed || !reads && filepath.Base(argv[0].text()) != "env" && sanctioned(argv)
	// A glob or brace character inside quotes is literal to the shell, and
	// the lexer knows which are; that reading is trusted only where nothing
	// reads the quoted text as shell or a glob again (E28): grep, rg, and a
	// sed whose scripts run nothing. Every other command is read plainly too:
	// its quotes dropped and its words split as a shell would split them.
	plain := !litSafe(argv)
	skip := commitMessages(argv)
	for _, j := range grepPatterns(hd) {
		skip[len(argv)-len(hd)+j] = true
	}
	for i, a := range argv {
		if skip[i] {
			continue
		}
		if r := g.judge(a.f, plain, sanct, a.w.quoted || a.w.expand || len(a.w.forms) > 1 || a.f.glob()); r != "" {
			return r
		}
	}
	for _, r := range cmd.redirs {
		for _, f := range r.target.forms {
			if r := g.judge(f, plain, false, false); r != "" {
				return r
			}
		}
	}
	return ""
}

var plainLineRE = regexp.MustCompile(`^[A-Za-z0-9_./:= -]+$`)

// judge one argument: its name (E25), its globs and brace forms (E31), and
// its pattern secrets. A sanctioned question may name a secret, written
// plainly; it may still not glob one.
func (g *shellGuard) judge(f form, plain, sanct, odd bool) string {
	for _, t := range tokens(f, plain) {
		if g.names(t.text) && (!sanct || odd) {
			return g.route
		}
		seps := "/"
		if plain {
			seps = "/," // a sed s///e glued to a `/` or `,` delimiter (F17)
		}
		for _, comp := range split(t, seps, true) {
			if comp.glob() && g.globHits(comp) || !sanct && g.patHits(comp.text) {
				return g.route
			}
		}
	}
	return ""
}

// tokens are the pieces of one argument a name is looked for in. Exactly
// read, it splits at unquoted separators (`--env-file=.env`); read plainly,
// quotes and backslashes are dropped first, every separator splits, and
// each piece's brace lists expand.
func tokens(f form, plain bool) []form {
	const seps = " \t\n=<>()`|;&"
	if !plain {
		return split(f, seps, false)
	}
	var b strings.Builder
	for i := 0; i < len(f.text); i++ {
		if !strings.ContainsRune(`"'\`, rune(f.text[i])) {
			b.WriteByte(f.text[i])
		}
	}
	var out []form
	for _, t := range split(form{b.String(), make([]bool, b.Len())}, seps, false) {
		if fs, err := braces(t); err == nil {
			out = append(out, fs...)
		} else {
			out = append(out, t)
		}
	}
	return out
}

// split cuts a form at each unquoted byte of seps (each byte, quoted or not,
// when all), dropping empty pieces.
func split(f form, seps string, all bool) []form {
	var out []form
	start := 0
	for i := 0; i <= len(f.text); i++ {
		if i == len(f.text) || strings.IndexByte(seps, f.text[i]) >= 0 && (all || !f.lit[i]) {
			if i > start {
				out = append(out, f.slice(start, i))
			}
			start = i + 1
		}
	}
	return out
}

// names reports a literal secret named in t, in any case, as guard-writes
// compares (a case-insensitive filesystem opens `.ENV` as `.env`).
func (g *shellGuard) names(t string) bool {
	if g.nameRE == nil {
		return false
	}
	t = g.exRE.ReplaceAllString(strings.ToLower(t), "$1")
	return g.nameRE.MatchString(t)
}

// globHits: the component, matched as the shell expands it, could name a
// literal secret. Pathname expansion matches a leading dot only literally.
func (g *shellGuard) globHits(comp form) bool {
	var p strings.Builder
	for i := 0; i < len(comp.text); i++ {
		if comp.lit[i] && strings.IndexByte(`*?[\`, comp.text[i]) >= 0 {
			p.WriteByte('\\')
		}
		p.WriteByte(comp.text[i])
	}
	re := shGlob(strings.ToLower(p.String()))
	for _, n := range g.lits {
		if strings.HasPrefix(n, ".") && !strings.HasPrefix(comp.text, ".") {
			continue
		}
		if re.MatchString(n) {
			return true
		}
	}
	return false
}

// patHits: the component matches a pattern secret, under the same
// leading-dot rule, in any case. A `.example` sibling is never one.
func (g *shellGuard) patHits(comp string) bool {
	comp = strings.ToLower(comp)
	if strings.HasSuffix(comp, ".example") {
		return false
	}
	for _, p := range g.pats {
		if strings.HasPrefix(comp, ".") && !strings.HasPrefix(p, ".") {
			continue
		}
		if shGlob(p).MatchString(comp) {
			return true
		}
	}
	return false
}

// sanctioned: a question that asks about a file without opening it —
// `test`, `[` or `[[` with -e, -f or -s on one word, or git from PATH
// (`git [-C d] check-ignore|ls-files|status|log`), log without a patch.
func sanctioned(argv []arg) bool {
	t := make([]string, len(argv))
	for i, a := range argv {
		t[i] = a.text()
	}
	if close := map[string]string{"test": "", "[": "]", "[[": "]]"}; len(t) > 0 {
		if end, ok := close[t[0]]; ok {
			q := t[1:]
			if end != "" {
				if len(q) == 0 || q[len(q)-1] != end {
					return false
				}
				q = q[:len(q)-1]
			}
			if len(q) == 3 && q[0] == "!" {
				q = q[1:]
			}
			return len(q) == 2 && (q[0] == "-e" || q[0] == "-f" || q[0] == "-s")
		}
	}
	if len(t) == 0 || argv[0].w.raw != "git" {
		return false
	}
	i := 1
	for i+1 < len(t) && t[i] == "-C" {
		i += 2
	}
	if i >= len(t) {
		return false
	}
	switch t[i] {
	case "check-ignore", "ls-files", "status":
		return true
	case "log":
		for _, x := range t[i+1:] {
			if x == "-p" || x == "--patch" || x == "-u" {
				return false
			}
		}
		return true
	}
	return false
}

// commitMessages marks a lone `git commit`'s message words (E29): a message
// is not a read. git from PATH only, like every sanctioned head; a message
// the shell still expands is judged as written.
func commitMessages(argv []arg) map[int]bool {
	skip := map[int]bool{}
	if argv[0].w.raw != "git" {
		return skip
	}
	i := 1
	for i+1 < len(argv) && argv[i].text() == "-C" {
		i += 2
	}
	if i >= len(argv) || argv[i].text() != "commit" {
		return skip
	}
	msg := func(j int) {
		if j < len(argv) && !argv[j].w.expand {
			skip[j] = true
		}
	}
	for j := i + 1; j < len(argv); j++ {
		t := argv[j].text()
		switch {
		case t == "--":
			return skip
		case strings.HasPrefix(t, "--"):
			name, _, eq := strings.Cut(t, "=")
			if len(name) >= 4 && strings.HasPrefix("--message", name) {
				if eq {
					msg(j)
				} else {
					msg(j + 1)
					j++
				}
			}
		case strings.HasPrefix(t, "-"):
			// A short cluster: m takes the rest or the next word; any other
			// option that takes a value ends the cluster.
			for k := 1; k < len(t); k++ {
				if t[k] == 'm' {
					if k+1 < len(t) {
						msg(j)
					} else {
						msg(j + 1)
						j++
					}
					break
				}
				if strings.IndexByte("FCct", t[k]) >= 0 {
					break
				}
			}
		}
	}
	return skip
}

// litSafe: the command reads its quoted text as data only — grep, rg, or a
// sed whose scripts run nothing.
func litSafe(argv []arg) bool {
	switch argv[0].w.raw {
	case "grep", "rg":
		return true
	case "sed":
		return sedRunsNothing(argv[1:])
	}
	return false
}

// sedRunsNothing finds sed's scripts as GNU sed reads its options (an option
// it does not know, -f, or a word the shell expands fails) and reports that
// none holds an `e` command or an `s///e` flag: those run a command (E28).
func sedRunsNothing(args []arg) bool {
	var scripts []string
	first := -1
	opts := true
	for k := 0; k < len(args); k++ {
		a := args[k].text()
		if args[k].w.expand {
			return false
		}
		switch {
		case !opts || len(a) < 2 || a[0] != '-':
			if first < 0 {
				first = k
			}
		case a == "--":
			opts = false
		case strings.HasPrefix(a, "--expression="):
			scripts = append(scripts, a[len("--expression="):])
		case a == "--expression":
			if k++; k >= len(args) {
				return false
			}
			scripts = append(scripts, args[k].text())
		case a == "--line-length":
			k++
		case strings.HasPrefix(a, "--line-length="), a == "--in-place", strings.HasPrefix(a, "--in-place="),
			slices.Contains([]string{"--quiet", "--silent", "--regexp-extended", "--separate", "--sandbox", "--debug", "--posix",
				"--null-data", "--zero-terminated", "--unbuffered", "--follow-symlinks", "--binary"}, a):
		case strings.HasPrefix(a, "--"):
			return false
		default:
		cluster:
			for j := 1; j < len(a); j++ {
				switch o := a[j]; {
				case o == 'i':
					break cluster
				case o == 'e' || o == 'l':
					v := a[j+1:]
					if v == "" {
						if k++; k >= len(args) {
							return false
						}
						v = args[k].text()
					}
					if o == 'e' {
						scripts = append(scripts, v)
					}
					break cluster
				case strings.IndexByte("nrEsuzb", o) < 0:
					return false
				}
			}
		}
	}
	if len(scripts) == 0 {
		if first < 0 {
			return false
		}
		scripts = []string{args[first].text()}
	}
	return sedScriptRunsNothing(strings.Join(scripts, "\n"))
}

// sedScriptRunsNothing parses a sed script by command: an `e` command, an
// `e` flag or anything unrecognised fails. a/i/c/r/w text runs to the line's
// end, a label to a `;`.
func sedScriptRunsNothing(s string) bool {
	n := len(s)
	// skipDelim moves past a delimited part starting after its delimiter d.
	skipDelim := func(i int, d byte) (int, bool) {
		for ; i < n && s[i] != d; i++ {
			if s[i] == '\\' {
				i++
			}
		}
		return i + 1, i < n
	}
	for i := 0; i < n; {
		c := s[i]
		switch {
		case strings.IndexByte(" \t\n;{}!0123456789$,~+", c) >= 0:
			i++
		case c == '/' || c == '\\': // an address regex, /re/ or \cREc
			d := c
			if c == '\\' {
				if i++; i >= n || s[i] == '\n' || s[i] == '\\' {
					return false
				}
				d = s[i]
			}
			var ok bool
			if i, ok = skipDelim(i+1, d); !ok {
				return false
			}
			for i < n && (s[i] == 'I' || s[i] == 'M') {
				i++
			}
		case c == 's' || c == 'y':
			if i++; i >= n || s[i] == '\n' || s[i] == '\\' {
				return false
			}
			d := s[i]
			var ok bool
			for k := 0; k < 2; k++ {
				if i, ok = skipDelim(i+1, d); !ok {
					return false
				}
				i--
			}
			for i++; i < n; i++ {
				f := s[i]
				if strings.IndexByte(" \t\n;}#", f) >= 0 {
					break
				}
				if c == 's' && f == 'w' {
					for i < n && s[i] != '\n' {
						i++
					}
					break
				}
				if c == 'y' || strings.IndexByte("gpiImM0123456789", f) < 0 {
					return false
				}
			}
		case strings.IndexByte("#aicrRwW", c) >= 0:
			for i < n && s[i] != '\n' {
				i++
			}
		case strings.IndexByte(":btT", c) >= 0:
			for i < n && s[i] != ';' && s[i] != '\n' {
				i++
			}
		case strings.IndexByte("qQlL=dDgGhHnNpPxzF", c) >= 0:
			i++
		default:
			return false
		}
	}
	return true
}

// grepWalk reads a grep's words (its name first) as GNU grep reads its
// options (E32): any unambiguous prefix of a long option, clusters, the
// options that take a value. It returns whether the search recurses, the
// pattern words, and the operands.
func grepWalk(gw []arg) (rec bool, pats, ops []int) {
	rec = filepath.Base(gw[0].text()) == "rgrep" // rgrep is grep -r
	explicit := false
	skip := ""
	ends := false
	for i := 1; i < len(gw); i++ {
		w := gw[i].text()
		if skip != "" {
			if skip == "d" && w == "recurse" {
				rec = true
			}
			if skip == "e" {
				pats = append(pats, i)
			}
			skip = ""
			continue
		}
		switch {
		case ends:
			ops = append(ops, i)
		case w == "--":
			ends = true
		case strings.HasPrefix(w, "--"):
			name, val, hasval := strings.Cut(w[2:], "=")
			for _, opt := range []string{"recursive", "dereference-recursive", "regexp", "file", "directories", "include",
				"exclude", "exclude-dir", "exclude-from", "max-count", "after-context", "before-context", "context",
				"label", "binary-files", "devices", "group-separator"} {
				if !strings.HasPrefix(opt, name) {
					continue
				}
				switch opt {
				case "recursive", "dereference-recursive":
					rec = true
				case "regexp", "file":
					explicit = true
					if opt == "regexp" && hasval {
						pats = append(pats, i)
					}
					if !hasval {
						skip = map[string]string{"regexp": "e", "file": "x"}[opt]
					}
				case "directories":
					if hasval {
						rec = rec || val == "recurse"
					} else {
						skip = "d"
					}
				default:
					if !hasval {
						skip = "x"
					}
				}
				break
			}
		case len(w) > 1 && w[0] == '-':
		cluster:
			for k := 1; k < len(w); k++ {
				rest := w[k+1:]
				switch w[k] {
				case 'r', 'R':
					rec = true
				case 'e', 'f':
					explicit = true
					if rest == "" {
						skip = map[byte]string{'e': "e", 'f': "x"}[w[k]]
					} else if w[k] == 'e' {
						pats = append(pats, i)
					}
					break cluster
				case 'd':
					rec = rec || rest == "recurse"
					if rest == "" {
						skip = "d"
					}
					break cluster
				case 'A', 'B', 'C', 'm', 'D':
					if rest == "" {
						skip = "x"
					}
					break cluster
				}
			}
		default:
			ops = append(ops, i)
		}
	}
	// Without -e or -f the first operand is the pattern, not a path.
	if !explicit && len(ops) > 0 {
		pats, ops = append(pats, ops[0]), ops[1:]
	}
	return rec, pats, ops
}

func isGrep(name string) bool {
	return slices.Contains([]string{"grep", "egrep", "fgrep", "rgrep"}, filepath.Base(name))
}

// grepPatterns are a grep's quoted pattern words (F16): a pattern is not a
// file operand, so it may spell a secret's name. Unquoted, a glob in it
// could expand to a file, so it is judged.
func grepPatterns(hd []arg) []int {
	if len(hd) == 0 || !isGrep(hd[0].text()) {
		return nil
	}
	_, pats, _ := grepWalk(hd)
	var out []int
	for _, j := range pats {
		if a := hd[j]; a.w.quoted && len(a.w.forms) == 1 && !a.f.glob() {
			out = append(out, j)
		}
	}
	return out
}

// grepCheck (E32): a recursive grep whose search covers a secret file. The
// grep is found wherever it stands (`xargs grep`, `env grep`); `git grep`
// is not grep. With no file operand GNU grep -r searches `.`.
func (g *shellGuard) grepCheck(argv []arg) string {
	k := -1
	for i, a := range argv {
		if isGrep(a.text()) && (i == 0 || argv[i-1].text() != "git") {
			k = i
			break
		}
	}
	if k < 0 {
		return ""
	}
	rec, _, ops := grepWalk(argv[k:])
	if !rec {
		return ""
	}
	reads := len(ops) == 0
	// Run by xargs, its real operands arrive on stdin and cannot be seen.
	for _, a := range argv[:k] {
		reads = reads || filepath.Base(a.text()) == "xargs"
	}
	for _, j := range ops {
		reads = reads || g.covers(argv[k+j])
	}
	if reads {
		return "A recursive grep over the repo root, or over a directory that holds a secret file (a Read deny of .claude/settings.json), reads that file. Name the directories below it instead (grep -rn <pattern> <dir> docs), or use git grep or rg, which skip ignored files."
	}
	return ""
}

// covers: the operand is the repo root, above it, a path below it that
// holds a secret file, a glob in a directory that is one of those, or
// something this guard cannot evaluate (`$PWD`).
func (g *shellGuard) covers(a arg) bool {
	if a.w.expand {
		return true
	}
	t := a.text()
	globbed := false
	for i := 0; i < len(t); i++ {
		if !a.f.lit[i] && strings.IndexByte("*?[", t[i]) >= 0 {
			t, globbed = t[:i], true
			break
		}
	}
	if len(a.f.text) > 0 && a.f.text[0] == '~' && !a.f.lit[0] && (t == "~" || strings.HasPrefix(t, "~/")) {
		t = g.h.e.getenv("HOME") + t[1:]
	}
	if !strings.HasPrefix(t, "/") {
		t = g.base + "/" + t
	}
	if globbed {
		t = t[:strings.LastIndex(t, "/")+1]
	}
	if t == "" {
		t = "/"
	}
	rd := realpathM(t)
	root := g.h.root
	return rd == "/" || rd == root || under(root, rd) || under(rd, root) && g.secretUnder(rd)
}

// secretUnder: a secret file at or under dir, by name only, never contents,
// matched in any case. Symlinks are followed, as grep -R follows them.
func (g *shellGuard) secretUnder(dir string) bool {
	var res []*regexp.Regexp
	for _, n := range append(slices.Clone(g.lits), g.pats...) {
		res = append(res, shGlob(n))
	}
	seen := map[string]bool{}
	var walk func(p string) bool
	walk = func(p string) bool {
		for _, re := range res {
			if re.MatchString(strings.ToLower(filepath.Base(p))) {
				return true
			}
		}
		fi, err := os.Stat(p)
		if err != nil || !fi.IsDir() {
			return false
		}
		if rp := realpath(p); seen[rp] {
			return false
		} else {
			seen[rp] = true
		}
		es, _ := os.ReadDir(p)
		for _, e := range es {
			if walk(filepath.Join(p, e.Name())) {
				return true
			}
		}
		return false
	}
	return walk(dir)
}

// guardWrites (E7–E13): a session writes inside its root, the children it
// lists and the session scratchpad only, and never an
// installed package, a generated file or a secret file.
func guardWrites(h *hookInput) string {
	p := h.toolPath()
	if p == "" {
		return "This Edit/Write carries no target path the harness can read, so the write guard cannot check it. Refusing rather than allowing an unchecked write. Name the file explicitly."
	}
	root := h.root
	if !filepath.IsAbs(p) {
		p = filepath.Join(root, p)
	}
	rp := realpathM(p)
	p = h.toolPath()
	pj := readProject(root)
	if r := reviewRefusal(h.e, root, h.session(), rp, false); r != "" && !under(rp, realpathM(sessionScratch(h.e))) {
		return r
	}

	if !under(rp, root) {
		// The session scratchpad is offered to every session by the system
		// prompt (E9, F3 (a)); plans go to the payload's plansDirectory,
		// inside the root (setup D8).
		if under(rp, realpathM(sessionScratch(h.e))) {
			return ""
		}
		// A listed child is writable too (E9). project.json is read only
		// here, so a broken one never blocks the repair inside the root.
		inside := false
		children, _ := pj["children"].(map[string]any)
		for _, v := range children {
			c, ok := v.(string)
			if !ok || c == "" || strings.Contains(c, "\n") {
				continue
			}
			if !filepath.IsAbs(c) {
				c = filepath.Join(root, c)
			}
			c = realpathM(c)
			// An entry at or above the root would open the tree around it.
			if under(root+"/", c) {
				continue
			}
			if under(rp, c) {
				inside = true
			}
		}
		if !inside {
			return fmt.Sprintf("Write outside the repo root refused: %s. This session writes %s and the children listed under \"children\" in its .claude/project.json (name → path), nothing else; list a coordinated child there. Session scratch goes in work/scratch/ (gitignored).", p, filepath.Base(root))
		}
	}

	switch {
	case strings.Contains(rp, "/node_modules/"):
		return "Installed packages are never patched. Fix the calling code, or change the dependency's version in the project's manifest and reinstall."
	case rp == filepath.Join(root, ".claude", "harness-manifest.json"):
		return ".claude/harness-manifest.json is generated: taco init writes it on every install. Rerun taco init from the harness clone instead."
	}

	if under(rp, root) {
		rel := strings.TrimPrefix(rp, root+"/")
		if _, ok := pj["corpus"].(map[string]any); ok && rel == "docs/spec-lock.json" {
			return "docs/spec-lock.json is generated. Run taco corpus; it writes the per-span hashes and the corpus rev."
		}
		generated, _ := pj["generated"].(map[string]any)
		for pat, v := range generated {
			if how, ok := v.(string); ok && pat != "" && shGlob(pat).MatchString(rel) {
				return fmt.Sprintf("%s is generated. Run %s; it writes that file.", rel, how)
			}
		}
	}

	names, err := secretNames(root)
	if err != nil {
		if rp == filepath.Join(root, ".claude", "settings.json") {
			return ""
		}
		return "The secret-file list is the Read denies of .claude/settings.json, and that file is missing or not valid JSON with a permissions.deny list, so this write cannot be checked. Repair .claude/settings.json first; it is the one file still writable."
	}
	// Compared lowercased: a case-insensitive filesystem opens `.ENV` as `.env`.
	b := filepath.Base(rp)
	lb := strings.ToLower(b)
	if strings.HasSuffix(lb, ".example") {
		return ""
	}
	for _, n := range names {
		n = strings.ToLower(n)
		if shGlob(n).MatchString(lb) || shGlob(n+".*").MatchString(lb) {
			return fmt.Sprintf("%s is a secret file (.claude/settings.json denies it to Read) and no session writes it: the developer edits it by hand. Put new variable names in its .example sibling.", b)
		}
	}
	return ""
}

// sessionScratch is the folder Claude Code makes its sessions' scratchpads in.
func sessionScratch(e *env) string {
	tmp := e.getenv("CLAUDE_CODE_TMPDIR")
	if tmp == "" {
		tmp = "/tmp"
	}
	return filepath.Join(tmp, fmt.Sprintf("claude-%d", os.Getuid()))
}

// --- the hook log (REFERENCE.md Hooks "Logging") ----------------------------------

// logPath is the session's log file (logging design §7):
// ${XDG_STATE_HOME:-~/.local/state}/taco/log/<repo>/<sid>.jsonl, a sid that
// is not a plain name going to unknown.jsonl; "" when no state home is known.
func logPath(e *env, root, sid string) string {
	st := e.getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(st) {
		home := e.getenv("HOME")
		if home == "" {
			return ""
		}
		st = filepath.Join(home, ".local", "state")
	}
	if !sessionRE.MatchString(sid) {
		sid = "unknown"
	}
	return filepath.Join(st, "taco", "log", filepath.Base(root), sid+".jsonl")
}

// appendRecord adds one record to the log at path; any failure is dropped,
// so no hook's output or exit changes (§7).
func appendRecord(path string, r map[string]any) {
	if path == "" || os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return
	}
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		writeRecord(f, r)
		f.Close()
	}
}

// writeRecord stamps r and writes it as one line in one O_APPEND write, so
// parallel writers never interleave (A5).
func writeRecord(f *os.File, r map[string]any) {
	r["v"], r["t"] = 1, time.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00")
	if b, err := json.Marshal(r); err == nil {
		_, _ = f.Write(append(b, '\n'))
	}
}

// clip is the first 200 characters of s (§5 `text`).
func clip(s string) string {
	if r := []rune(s); len(r) > 200 {
		return string(r[:200])
	}
	return s
}

// base is a record of kind with the call's common keys (§5).
func (h *hookInput) base(kind string) map[string]any {
	r := map[string]any{"kind": kind, "root": h.root}
	for k, src := range map[string]string{"event": "hook_event_name", "sid": "session_id", "aid": "agent_id", "atype": "agent_type", "tool": "tool_name", "tuid": "tool_use_id"} {
		if s, _ := h.payload[src].(string); s != "" {
			r[k] = s
		}
	}
	return r
}

// logSkip are the payload keys a record already holds, or never keeps.
var logSkip = map[string]bool{"session_id": true, "transcript_path": true, "cwd": true, "hook_event_name": true, "prompt_id": true,
	"agent_id": true, "agent_type": true, "tool_name": true, "tool_use_id": true, "scratchpad_dir": true, "permission_mode": true,
	"agent_transcript_path": true, "effort": true}

// logScalars are the small scalar fields §4's record column copies into `f`;
// every other field is recorded as its size, never its content.
var logScalars = map[string]bool{"source": true, "model": true, "context_tokens": true, "trigger": true, "file_path": true,
	"load_reason": true, "memory_type": true, "command_name": true, "command_source": true, "expansion_type": true,
	"duration_ms": true, "is_interrupt": true, "notification_type": true, "message_id": true, "task_id": true,
	"task_subject": true, "teammate_name": true, "stop_hook_active": true, "error": true, "reason": true, "old_cwd": true,
	"new_cwd": true, "directory": true, "from_model": true, "to_model": true, "prompt_cache_warm": true,
	"estimated_cache_write_usd": true, "mcp_server_name": true, "action": true, "event": true, "final": true, "index": true}

// record appends the call's one record: `kind: event` for log, `kind: hook`
// with its decision and in-process run time for the other four.
func (h *hookInput) record(name string, out any, start time.Time) {
	r := h.base("hook")
	r["hook"] = name
	if name == "log" {
		r["kind"] = "event"
		h.eventFields(r)
	} else {
		m, _ := out.(map[string]any)
		decision, text := "pass", ""
		if hs, ok := m["hookSpecificOutput"].(map[string]string); ok {
			decision, text = "deny", hs["permissionDecisionReason"]
		} else if m["decision"] == "block" {
			decision, text = "block", fmt.Sprint(m["reason"])
		} else if strings.HasPrefix(name, "guard-") {
			decision = "allow"
		}
		if text != "" {
			r["text"] = clip(text)
		}
		r["decision"], r["exit"] = decision, exitOK
		r["ms"] = float64(time.Since(start).Microseconds()) / 1000
	}
	for k, v := range h.rec {
		r[k] = v
	}
	appendRecord(logPath(h.e, h.root, h.session()), r)
}

// eventFields fills an event record's text, sizes (n) and scalars (f).
func (h *hookInput) eventFields(r map[string]any) {
	ev, _ := h.payload["hook_event_name"].(string)
	textKey := map[string]string{"PermissionDenied": "reason", "PostToolUseFailure": "error"}[ev]
	if in, _ := h.payload["tool_input"].(map[string]any); h.payload["tool_name"] == "Bash" {
		if c, ok := in["command"].(string); ok {
			r["text"] = clip(c)
		}
	}
	n, f := map[string]any{}, map[string]any{}
	for k, v := range h.payload {
		if logSkip[k] {
			continue
		}
		s, _ := v.(string)
		switch v.(type) {
		case string:
			if k == textKey {
				r["text"] = clip(s)
			} else if logScalars[k] {
				f[k] = clip(s)
				continue
			}
			n[k] = utf8.RuneCountInString(s)
		case bool, float64:
			if logScalars[k] {
				f[k] = v
				continue
			}
			n[k] = len(fmt.Sprint(v))
		default:
			b, _ := json.Marshal(v)
			n[k] = len(b)
		}
	}
	if l, ok := h.payload["permission_suggestions"].([]any); ok {
		f["suggestions"] = len(l)
	}
	if l, ok := h.payload["tool_calls"].([]any); ok {
		var names []any
		for _, c := range l {
			m, _ := c.(map[string]any)
			names = append(names, m["name"])
		}
		f["tools"] = names
	}
	if len(n) > 0 {
		r["n"] = n
	}
	if len(f) > 0 {
		r["f"] = f
	}
}

// logEvent is `taco hook log` (REFERENCE.md Hooks "Logging"): it prints nothing;
// the dispatcher writes its event record. At Stop, SubagentStop and
// SessionEnd it also reads tokens (§6), and at SessionStart and SessionEnd
// herdr (§8).
func logEvent(h *hookInput) any {
	str := func(k string) string { s, _ := h.payload[k].(string); return s }
	switch str("hook_event_name") {
	case "Stop":
		h.tokens("main", str("transcript_path"))
	case "SubagentStop":
		h.tokens(str("agent_id"), str("agent_transcript_path"))
	case "SessionEnd":
		h.tokens("main", str("transcript_path"))
		h.herdr()
	case "SessionStart":
		h.herdr()
	case "StopFailure":
		// R.2 (F30): the executive's own turn met the usage limit and no wait
		// is live to hold it and wake it at the reset: start one, detached.
		hd, _ := header(h.root)
		// So did the old executive's, which alone watches the new one's start.
		if (hd["sid"] == h.session() || hd["takeover"] != "" && hd["takeover"] == h.session()) && strings.Contains(str("error"), "limit") && waitPid(h.root) == "" {
			startWake(h.root)
		}
	}
	return nil
}

// startWake starts `taco wait --wake` in root, detached from the hook (a var
// so the tests start none).
var startWake = func(root string) {
	self, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(self, "wait", "--wake")
	cmd.Dir = root
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		cmd.Process.Release()
	}
}

// tokens appends a `tokens` record: the usage of each assistant message in
// the transcript at path since the session log's last tokens record for file,
// deduplicated by message id, under an exclusive flock on the session log so
// an overlapping Stop and SessionEnd never count a message twice (§6).
func (h *hookInput) tokens(file, path string) {
	lp := logPath(h.e, h.root, h.session())
	if lp == "" || file == "" || path == "" || os.MkdirAll(filepath.Dir(lp), 0o755) != nil {
		return
	}
	lf, err := os.OpenFile(lp, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer lf.Close()
	if syscall.Flock(int(lf.Fd()), syscall.LOCK_EX) != nil {
		return
	}
	var from int64
	lastID := ""
	logged, _ := io.ReadAll(lf)
	for _, l := range bytes.Split(logged, []byte("\n")) {
		var prev struct {
			Kind string `json:"kind"`
			F    struct {
				File   string `json:"file"`
				LastID string `json:"last_id"`
				To     int64  `json:"to"`
			} `json:"f"`
		}
		if json.Unmarshal(l, &prev) == nil && prev.Kind == "tokens" && prev.F.File == file {
			from, lastID = prev.F.To, prev.F.LastID
		}
	}
	tf, err := os.Open(path)
	if err != nil {
		return
	}
	defer tf.Close()
	if _, err := tf.Seek(from, io.SeekStart); err != nil {
		return
	}
	data, _ := io.ReadAll(tf)
	end := bytes.LastIndexByte(data, '\n') + 1
	if end == 0 {
		return
	}
	seen, last := map[string]bool{lastID: true}, lastID
	var in, cc, cr, out, think, msgs int64
	for _, l := range bytes.Split(data[:end], []byte("\n")) {
		var m struct {
			Type    string
			Message struct {
				ID    string
				Usage struct {
					In  int64 `json:"input_tokens"`
					CC  int64 `json:"cache_creation_input_tokens"`
					CR  int64 `json:"cache_read_input_tokens"`
					Out int64 `json:"output_tokens"`
					D   struct {
						Think int64 `json:"thinking_tokens"`
					} `json:"output_tokens_details"`
				}
			}
		}
		if json.Unmarshal(l, &m) != nil || m.Type != "assistant" || seen[m.Message.ID] {
			continue
		}
		seen[m.Message.ID], last = true, m.Message.ID
		u := m.Message.Usage
		in, cc, cr, out, think, msgs = in+u.In, cc+u.CC, cr+u.CR, out+u.Out, think+u.D.Think, msgs+1
	}
	r := h.base("tokens")
	r["f"] = map[string]any{"file": file, "from": from, "to": from + int64(end), "last_id": last,
		"in": in, "cache_create": cc, "cache_read": cr, "out": out, "thinking": think, "msgs": msgs}
	writeRecord(lf, r)
}

// herdr appends a `herdr` record when the session runs in a herdr pane: the
// pane's env IDs, and from one `herdr api snapshot` its own agent entry and
// workspace; a missing herdr or a failed call keeps the IDs alone (§8).
func (h *hookInput) herdr() {
	if h.e.getenv("HERDR_ENV") != "1" {
		return
	}
	pane := h.e.getenv("HERDR_PANE_ID")
	f := map[string]any{"pane": pane, "tab": h.e.getenv("HERDR_TAB_ID"), "workspace": h.e.getenv("HERDR_WORKSPACE_ID")}
	bin := h.e.getenv("HERDR_BIN_PATH")
	if bin == "" {
		bin = "herdr"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var s struct {
		Result struct {
			Snapshot struct {
				Agents []struct {
					N string `json:"name"`
					P string `json:"pane_id"`
					S string `json:"agent_status"`
					W string `json:"workspace_id"`
				}
				Workspaces []struct {
					W  string `json:"workspace_id"`
					WT struct {
						Linked bool   `json:"is_linked_worktree"`
						Repo   string `json:"repo_name"`
					} `json:"worktree"`
				}
			}
		}
	}
	if b, err := exec.CommandContext(ctx, bin, "api", "snapshot").Output(); err == nil && json.Unmarshal(b, &s) == nil {
		for _, a := range s.Result.Snapshot.Agents {
			if pane == "" || a.P != pane {
				continue
			}
			f["name"], f["agent_status"] = a.N, a.S
			for _, w := range s.Result.Snapshot.Workspaces {
				if w.W == a.W {
					f["is_linked_worktree"], f["repo_name"] = w.WT.Linked, w.WT.Repo
				}
			}
		}
	}
	r := h.base("herdr")
	r["f"] = f
	appendRecord(logPath(h.e, h.root, h.session()), r)
}

// --- baseline and stop-gate (E36–E45; E39 cut) ------------------------------

// fingerprint is the tree key (E36, D5): HEAD, the diff, each untracked file
// outside work/scratch/ with its bytes, sorted, and the taco rev. The gate's
// own run state is excluded by path, not by trusting .gitignore: stop-reason
// stamps the tree before it writes .stop-reason.
func fingerprint(root string) string {
	git := func(args ...string) []byte {
		b, _ := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
		return b
	}
	h := sha256.New()
	h.Write(git("rev-parse", "HEAD"))
	h.Write(git("diff", "HEAD", "--"))
	files := strings.Split(string(git("ls-files", "--others", "--exclude-standard", "-z")), "\x00")
	slices.Sort(files)
	for _, f := range files {
		p := filepath.Join(root, f)
		if st, err := os.Stat(p); f == "" || strings.HasPrefix(f, "work/scratch/") || err != nil || !st.Mode().IsRegular() {
			continue
		}
		b, _ := os.ReadFile(p)
		fmt.Fprintf(h, "%s\x00%d\n%s", f, len(b), b)
	}
	fmt.Fprintf(h, "taco %s\n", rev)
	return hex.EncodeToString(h.Sum(nil))
}

var sessionRE = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// session is the payload's session_id, "unknown" when absent.
func (h *hookInput) session() string {
	if s, _ := h.payload["session_id"].(string); s != "" {
		return s
	}
	return "unknown"
}

// basePath is the session's baseline file; "" for a session id that is not a
// plain name, which gets no baseline and is gated, never passed.
func (h *hookInput) basePath() string {
	s := h.session()
	if s == "unknown" || !sessionRE.MatchString(s) {
		return ""
	}
	return filepath.Join(h.root, "work", "scratch", ".stop-base-"+s)
}

// baseline (E37) prints nothing and writes the tree as the session first found it, once: the
// link refuses an existing file, so a later or concurrent call never moves it.
// An existing file returns before the fingerprint is computed (F3).
func baseline(h *hookInput) any {
	base := h.basePath()
	if base != "" {
		if _, err := os.Lstat(base); err == nil {
			return nil
		}
	}
	if base != "" && os.MkdirAll(filepath.Dir(base), 0o755) == nil {
		tmp := fmt.Sprintf("%s.%d", base, os.Getpid())
		if os.WriteFile(tmp, []byte(fingerprint(h.root)+"\n"), 0o644) == nil {
			_ = os.Link(tmp, base)
		}
		os.Remove(tmp)
	}
	return nil
}

// gateRecord is the one cache record: a green skips the gate; a red only
// counts follow-ups on one finding, never passes.
type gateRecord struct {
	Verdict     string `json:"verdict"`
	Fingerprint string `json:"fingerprint"`
	Session     string `json:"session,omitempty"`
	Findings    string `json:"findings,omitempty"`
	Count       int    `json:"count,omitempty"`
	Message     string `json:"message,omitempty"`
}

var (
	invUnitRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$`)
	stageRow  = regexp.MustCompile(`^([a-z][a-z0-9-]*) (FAIL|NOTRUN) `)
)

// stopGate (E38, E40–E45): an agent that cannot verify cannot finish. Claude
// Code's Stop dialect: a pass is {}, a block {"decision":"block","reason":…},
// the spent bound {"systemMessage":…}.
func stopGate(h *hookInput) any {
	pass := map[string]any{}
	u := h.unitStop()
	if h.payload["permission_mode"] == "plan" {
		return pass
	}
	// G.5: a review's doc is boarded by its taco commit, and an ended review's
	// session acts on nothing, so neither answers for this tree.
	if open, ended := reviewer(h.e, h.root, h.session()); open || ended {
		return pass
	}
	if h.payload["stop_hook_active"] != true && unwatched(h.root, h.session()) {
		return map[string]any{"decision": "block", "reason": "This run is being refreshed and no taco wait is live, so nothing would see it fail. Run taco wait in the background (it only watches), then end your turn; if its last call printed an event, do that event's act first."}
	}
	// A passed end check already required a green full run on this tree: it
	// is the gate's pass, with no fast board after it (F82).
	out, passed := endCheck(h, u)
	if out != nil {
		return out
	}
	if passed {
		return pass
	}
	if h.payload["stop_hook_active"] == true {
		return pass
	}
	S := filepath.Join(h.root, "work", "scratch")
	_ = os.MkdirAll(S, 0o755)
	logf := func(format string, a ...any) {
		if f, err := os.OpenFile(filepath.Join(S, "stop-gate.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintf(f, "%s %s\n", time.Now().UTC().Format(time.RFC3339), fmt.Sprintf(format, a...))
			f.Close()
		}
	}
	session, current := h.session(), fingerprint(h.root)

	// A declared stop (E40): line 1 `<kind> <reason>`, then
	// `fingerprint=<value>`; consumed once, and bound to the tree it was
	// declared on.
	if b, err := os.ReadFile(filepath.Join(S, ".stop-reason")); err == nil {
		os.Remove(filepath.Join(S, ".stop-reason"))
		lines := strings.Split(string(b), "\n")
		declared := ""
		for _, l := range lines[1:] {
			if v, ok := strings.CutPrefix(l, "fingerprint="); ok {
				declared = v
				break
			}
		}
		if declared != "" && declared == current {
			logf("exempt: %s", lines[0])
			return pass
		}
		logf("stale-exemption ignored: %s", lines[0])
	}

	// A session that changed nothing did not make this tree's red (E41).
	if base := h.basePath(); base != "" {
		if b, err := os.ReadFile(base); err == nil && strings.TrimSpace(string(b)) == current {
			logf("pass: session %s changed nothing", session)
			return pass
		}
	}
	if _, err := os.Stat(filepath.Join(h.root, projectJSON)); err != nil {
		return pass
	}

	// Another session's live unit of this repo (E42): the inventory's
	// 10-field line, field 5 this root's basename, field 4 not this session,
	// field 6 under three hours old. An unknown session never skips.
	if inv, err := os.ReadFile(filepath.Join(S, "executive.md")); err == nil && session != "unknown" {
		for _, l := range strings.Split(string(inv), "\n") {
			f := strings.Fields(l)
			if len(f) != 10 || !invUnitRE.MatchString(f[0]) || f[4] != filepath.Base(h.root) || f[3] == session {
				continue
			}
			if at, err := time.Parse("2006-01-02T15:04:05Z", f[5]); err == nil && time.Since(at) < 3*time.Hour {
				logf("skip: live unit %s", f[0])
				return pass
			}
		}
	}

	cache := filepath.Join(S, "stop-gate-cache.log")
	var prev gateRecord
	if b, err := os.ReadFile(cache); err != nil || json.Unmarshal(b, &prev) != nil || prev.Fingerprint != current {
		prev = gateRecord{}
	}
	put := func(r gateRecord) {
		b, _ := json.Marshal(r)
		tmp := fmt.Sprintf("%s.%d", cache, os.Getpid())
		if os.WriteFile(tmp, append(b, '\n'), 0o644) == nil {
			_ = os.Rename(tmp, cache)
		}
		os.Remove(tmp)
	}
	switch {
	case prev.Verdict == "green":
		return pass
	case prev.Verdict == "red" && prev.Count > 3:
		// The bound is spent on evidence that has not changed since.
		return map[string]any{"systemMessage": prev.Message}
	}

	// The board, in process (E45), with a short lock wait so a concurrent run
	// is reported, not waited out past the hook's timeout.
	var board bytes.Buffer
	rc := cmdVerify(&env{strings.NewReader(""), &board, io.Discard, h.root, func(k string) string {
		if v := h.e.getenv(k); v != "" || k != "VERIFY_LOCK_WAIT" {
			return v
		}
		return "30"
	}}, []string{"--fast"})
	switch rc {
	case exitOK:
		put(gateRecord{Verdict: "green", Fingerprint: current})
		return pass
	case exitLocked:
		// Nothing was verified, and no record: the unit's own full board and
		// the exit check still gate the done path (E44).
		logf("skip: locked")
		return pass
	}

	// The findings are the first FAIL or NOTRUN row and what follows it, less
	// the summary line, whose run id differs on every run.
	stage, findings := "unknown", []string{}
	for _, l := range strings.Split(strings.TrimRight(board.String(), "\n"), "\n") {
		if m := stageRow.FindStringSubmatch(l); m != nil && stage == "unknown" {
			stage = m[1]
		}
		if stage != "unknown" && !strings.HasPrefix(l, "FAIL verify") && len(findings) < 11 {
			findings = append(findings, l)
		}
	}
	if len(findings) == 0 {
		findings = []string{strings.TrimSpace(board.String())}
	}
	text := strings.Join(findings, "\n")
	sum := sha256.Sum256([]byte(logRef.ReplaceAllString(text, ""))) // the kept log's name differs per run
	fsha := hex.EncodeToString(sum[:])
	count := 1
	if prev.Verdict == "red" && prev.Session == session && prev.Findings == fsha {
		count = prev.Count + 1
	}
	msg := "taco verify --fast FAILED at stage " + stage + ". Fix the first finding, re-run taco verify --fast, and do not weaken a check to pass it. If a finding is a disagreement between the spec and reality, record it by the Decisions route CLAUDE.md names. If it needs a credential or a decision only the developer can make, run taco stop needs-human \"<reason>\" and stop.\nFindings:\n" + text
	if count > 3 {
		// A fourth iteration on unchanged evidence is a prompt problem, not a
		// persistence problem: surface it without blocking.
		msg = "Three corrective follow-ups on this same finding have not moved it, so this gate stops blocking and hands it back. Report needs-human with the summary below rather than trying a fourth time.\n" + msg
	}
	put(gateRecord{"red", current, session, fsha, count, msg})
	if count > 3 {
		return map[string]any{"systemMessage": msg}
	}
	return map[string]any{"decision": "block", "reason": msg}
}

// unitEnd is what the stop gate read of a unit's Stop: the inventory's root
// and header, the unit's line, and its readiness YAML and verdict.
type unitEnd struct {
	root, y, v string
	hd         map[string]string
	line       []string
}

// unitStop is the one reader of a unit's last message (F71, F72): for a
// session whose sid is a unit line's under a header naming its doc= (in the
// coordinating root's inventory, F87), it finds the readiness YAML in the
// Stop's last_assistant_message, saves it as work/scratch/yaml-<unit>.md (a
// message with none is saved as last-<unit>.md instead) and logs its verdict
// and the message's size in the gate's record. wait and exit read those,
// never the transcript. nil for any other session.
func (h *hookInput) unitStop() *unitEnd {
	sid := h.session()
	if !sessionRE.MatchString(sid) {
		return nil
	}
	u := &unitEnd{root: coordRoot(h.e, h.root)}
	if u.hd, _ = header(u.root); u.hd["doc"] == "" {
		return nil
	}
	for _, l := range inventory(u.root) {
		if f := strings.Fields(l); len(f) == 10 && f[3] == sid {
			u.line = f
		}
	}
	if u.line == nil {
		return nil
	}
	msg, _ := h.payload["last_assistant_message"].(string)
	u.y, u.v = readinessYAML(msg)
	h.rec = map[string]any{"verdict": u.v, "n": map[string]any{"last_assistant_message": utf8.RuneCountInString(msg)}}
	yf, lf := scratchOf(u.root, "yaml", u.line[0]), scratchOf(u.root, "last", u.line[0])
	if u.y != "" {
		os.WriteFile(yf, []byte(u.y), 0o644)
		os.Remove(lf)
	} else {
		os.Remove(yf)
		os.WriteFile(lf, []byte(msg), 0o644)
	}
	return u
}

// scratchOf is work/scratch/<kind>-<unit>.md under root: the stop gate's
// yaml (a unit's readiness YAML) and last (its last message, holding none).
func scratchOf(root, kind, unit string) string {
	return filepath.Join(root, "work", "scratch", kind+"-"+unit+".md")
}

// endCheck is the end check at a unit's own Stop (coord-design §4, D14): when
// the stop gate read a GREEN readiness YAML, exit's checks with no fetch and
// no board run of their own, and the YAML's own faults. A FAIL blocks with
// its lines, at most three times on one finding (harness-spec §8); true when
// all pass. A header with no doc= (a run started before these commands) is
// never checked.
func endCheck(h *hookInput, u *unitEnd) (any, bool) {
	if u == nil || u.v != "GREEN" {
		return nil, false
	}
	var buf bytes.Buffer
	e := &env{strings.NewReader(""), &buf, io.Discard, h.root, h.e.getenv}
	x := &exitRun{root: u.root, unit: u.line[0], expect: homeBranch(u.root)}
	fails := yamlFaults(u.y, (&exitRun{root: u.root, unit: u.line[0]}).commits(u.hd))
	if why := x.fromLine(u.hd); why != "" {
		fails = append(fails, "FAIL line: "+why)
	} else if why := x.resolve(); why != "" {
		fails = append(fails, "FAIL line: "+why)
	} else if n, _, _ := exitChecks(e, x, true); n > 0 {
		for _, l := range strings.Split(buf.String(), "\n") {
			if strings.HasPrefix(l, "FAIL ") {
				fails = append(fails, l)
			}
		}
	}
	rec := filepath.Join(h.root, "work", "scratch", ".end-check-"+h.session())
	if len(fails) == 0 {
		os.Remove(rec)
		return nil, x.r == h.root // a child's pass says nothing of this tree
	}
	text := strings.Join(fails, "\n")
	sum := sha256.Sum256([]byte(text))
	key, count := hex.EncodeToString(sum[:]), 1
	if b, err := os.ReadFile(rec); err == nil {
		if k, n, ok := strings.Cut(strings.TrimSpace(string(b)), " "); ok && k == key {
			c, _ := strconv.Atoi(n)
			count = c + 1
		}
	}
	os.WriteFile(rec, []byte(fmt.Sprintf("%s %d\n", key, count)), 0o644)
	out := "Your GREEN readiness YAML fails taco exit's checks for " + x.unit + ", so the coordinator cannot clear it. Fix each, then end with the YAML again; never weaken a check to pass it.\n" + text
	if strings.Contains(text, "FAIL level: ") || strings.Contains(text, "FAIL board: ") {
		// An unpushed or unboarded commit: taco commit boards and pushes HEAD
		// when its paths hold nothing new.
		files := strings.Fields(gitOut(x.r, "show", "--name-only", "--format=", "HEAD"))
		out += fmt.Sprintf("\nClose the commit with taco commit, not git push: taco commit -m %q %s (nothing new in the paths: it boards HEAD and pushes it only when green).", gitOut(x.r, "log", "-1", "--format=%s"), strings.Join(files, " "))
	}
	if count > 3 {
		return map[string]any{"systemMessage": "Three corrective follow-ups on this same end-check finding have not moved it, so this gate stops blocking and hands it back. Report it in the YAML (not GREEN) rather than trying a fourth time.\n" + out}, false
	}
	return map[string]any{"decision": "block", "reason": out}, false
}
