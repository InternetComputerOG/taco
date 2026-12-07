// This file holds `taco hook <name>` (REFERENCE.md Hooks): the one dispatcher every
// hook enters, what the hooks share (E2), the retired guards' names, permit
// (a unit's permission dialog), the hook log and `log`, baseline and
// stop-gate (E36–E45).
package main

import (
	"bytes"
	"cmp"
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
// or nil for nothing. Set in init: stop-gate reaches check.go, which reads
// this map (E61).
var hooks map[string]func(h *hookInput) any

// retiredHooks are the deleted guards' names. Each prints nothing and exits
// 0, so a project not yet updated, running this build, is never blocked by
// its old binding; taco check fails the binding and taco update removes it.
var retiredHooks = []string{"guard-shell", "guard-writes"}

func init() {
	hooks = map[string]func(h *hookInput) any{
		"baseline":  baseline,
		"log":       logEvent,
		"permit":    permit,
		"stop-gate": stopGate,
	}
	for _, n := range retiredHooks {
		hooks[n] = func(*hookInput) any { return nil }
	}
}

const hookUsage = "hook <name>: run a hook on Claude Code's JSON on stdin (baseline, log, permit, stop-gate; guard-shell and guard-writes are retired and print nothing); print one JSON object or nothing, exit 0, and append a record to the hook log; `hook stop-gate --fingerprint` prints the tree key; exit 2 usage"

// permit is `taco hook permit`, bound synchronously on PermissionRequest: a
// unit's dialog answered where it opens, under units.md §1's rules. It
// allows only what it reads exactly: an edit tool's path named by the unit
// block's Writes: (exit's reader), a read-only tool's target inside the
// unit's repos that is no secret, and the command on CLAUDE.md's Deploy line.
// Anything else, every error, ExitPlanMode (allow does not answer the plan
// approval) and any session with no unit line print nothing, so the dialog
// stays for the executive; it never denies and writes no allow rule. The
// dialog is drawn while the hook runs, so its record (decision allow or
// pass, and why) is what tells the wait a decided request from an open one.
func permit(h *hookInput) any {
	ok, why := permitWhy(h)
	h.rec = map[string]any{"text": clip(why), "req": h.asked()} // req pairs it with the log's request
	if !ok {
		return nil
	}
	h.rec["decision"] = "allow"
	return map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "PermissionRequest", "decision": map[string]string{"behavior": "allow"}}}
}

// permitWhy is whether permit allows h's request, and why.
func permitWhy(h *hookInput) (bool, string) {
	sid := h.session()
	if !sessionRE.MatchString(sid) {
		return false, "no session id"
	}
	root := coordRoot(h.e, h.root, sid)
	hd, _ := header(root)
	if hd["doc"] == "" {
		return false, "no doc= in the inventory header"
	}
	unit := ""
	for _, l := range inventory(root) {
		if f := strings.Fields(l); len(f) == 10 && f[3] == sid && !isReview(f) {
			unit = f[0]
		}
	}
	if unit == "" {
		return false, "not a unit's session"
	}
	d, _ := readPlan(abs(root, hd["doc"]))
	b := d.findOr(unit)
	if b == nil || !b.writes {
		return false, "no Writes: line read in the \"#### " + unit + " \" block of " + hd["doc"]
	}
	in, _ := h.payload["tool_input"].(map[string]any)
	str := func(k string) string { s, _ := in[k].(string); return s }
	tool, _ := h.payload["tool_name"].(string)
	base := h.root
	if c, _ := h.payload["cwd"].(string); filepath.IsAbs(c) {
		base = realpathM(c)
	}
	// p's repo (the deepest of the session's root, the coordinating root and
	// its children holding it) and its path there; "" outside them all.
	repo := func(p string) (string, string) {
		rp, best := realpathM(abs(base, p)), ""
		repos := []string{h.root, root}
		for _, c := range children(readObj(filepath.Join(root, projectJSON)), root) {
			repos = append(repos, c)
		}
		for _, r := range repos {
			if r = realpathM(r); (rp == r || under(rp, r)) && len(r) > len(best) {
				best = r
			}
		}
		if best == "" {
			return "", rp
		}
		if rp == best {
			return best, "."
		}
		return best, strings.TrimPrefix(rp, best+"/")
	}
	switch tool {
	case "Edit", "MultiEdit", "Write", "NotebookEdit":
		p := h.toolPath()
		if p == "" {
			return false, "no target path"
		}
		r, f := repo(p)
		if r == "" || len(outside(cmp.Or(b.dir, root), r, abs(root, hd["doc"]), b.wtext, []string{f})) > 0 {
			return false, f + " is not in " + unit + "'s Writes:"
		}
		return true, f + " is in " + unit + "'s Writes:"
	case "Read", "Glob", "Grep":
		p := h.toolPath()
		if p == "" {
			p = base
		}
		// A glob is a path too (Glob's pattern, Grep's glob): it stays under p.
		globs := []string{str("glob")}
		if tool == "Glob" {
			globs = append(globs, str("pattern"))
		}
		for _, g := range globs {
			if filepath.IsAbs(g) || strings.HasPrefix(g, "~") || slices.Contains(strings.Split(g, "/"), "..") {
				return false, "the pattern " + g + " leaves its path"
			}
		}
		r, f := repo(p)
		if r == "" {
			return false, f + " is outside the unit's repos"
		}
		names, err := secretNames(h.root)
		if err != nil {
			return false, "no secret list: " + err.Error()
		}
		b := strings.ToLower(filepath.Base(f))
		for _, n := range names {
			if n = strings.ToLower(n); shGlob(n).MatchString(b) || shGlob(n+".*").MatchString(b) {
				return false, f + " is a secret"
			}
		}
		return true, tool + " " + f + " is read-only inside the unit's repos"
	case "Bash":
		c := strings.TrimSpace(str("command"))
		b, err := os.ReadFile(filepath.Join(h.root, "CLAUDE.md"))
		if err != nil {
			return false, "no CLAUDE.md: " + err.Error()
		}
		for _, l := range strings.Split(string(b), "\n") {
			if rest, ok := strings.CutPrefix(l, "Deploy:"); ok {
				for i, s := range strings.Split(rest, "`") {
					if i%2 == 1 && c != "" && strings.TrimSpace(s) == c {
						return true, "the Deploy line's command"
					}
				}
			}
		}
		return false, "a Bash command that is not the Deploy line's"
	}
	return false, tool + " is not a class the hook decides"
}

// cmdHook is the dispatcher: `logging` attaches here (D16). The Stop gate
// fails closed: an input that is not one JSON object blocks.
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
		if parsed && h.payload["hook_event_name"] == "PostToolBatch" && h.payload["agent_id"] == nil {
			return exitOK // only a subagent's batch is read: it closes that subagent's open request
		}
		// the event record before the token read, so a Stop's record
		// precedes its stop gate's; log prints nothing.
		h.record("log", nil, start)
		if parsed {
			check(h)
		}
		return exitOK
	}
	if !parsed {
		// The Stop gate fails closed (F1); the rest print nothing, and
		// permit so leaves the dialog.
		if args[0] == "stop-gate" {
			out = map[string]any{"decision": "block", "reason": "This hook payload is not a JSON object, so the hook could not inspect it. Refusing rather than allowing an unchecked operation. Re-issue the call."}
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

// under reports whether p lies strictly inside dir.
func under(p, dir string) bool {
	return strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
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

// asked is what a tool call asks, clipped: a Bash command, else an edit's or
// read's path, else ExitPlanMode's plan file, else a Grep's or Glob's
// pattern; "" for none.
func (h *hookInput) asked() string {
	in, _ := h.payload["tool_input"].(map[string]any)
	for _, k := range []string{"command", "file_path", "notebook_path", "planFilePath", "pattern"} {
		if s, ok := in[k].(string); ok && s != "" {
			return clip(s)
		}
	}
	return ""
}

// planSum is the key of a plan's text, its spaces trimmed: the wait compares
// the dialog's plan with the file it names.
func planSum(p string) string {
	s := sha256.Sum256([]byte(strings.TrimSpace(p)))
	return hex.EncodeToString(s[:6])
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
		if m["decision"] == "block" {
			decision, text = "block", fmt.Sprint(m["reason"])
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
	if t := h.asked(); t != "" {
		r["text"] = t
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
	if l, ok := h.payload["background_tasks"].([]any); ok {
		tasks := []any{} // each task's id and status: the wait holds a Stop beside a running one
		for _, t := range l {
			m, _ := t.(map[string]any)
			tasks = append(tasks, map[string]any{"id": m["id"], "status": m["status"]})
		}
		f["tasks"] = tasks
	}
	// a Bash call Claude Code moved to the background (its timeout, mostly)
	// that the session did not ask to run there: the task's id.
	if in, _ := h.payload["tool_input"].(map[string]any); h.payload["tool_name"] == "Bash" && in["run_in_background"] != true {
		if out, _ := h.payload["tool_response"].(map[string]any); out["backgroundTaskId"] != nil && out["backgroundTaskId"] != "" {
			f["moved"] = out["backgroundTaskId"]
		}
	}
	if in, _ := h.payload["tool_input"].(map[string]any); h.payload["tool_name"] == "ExitPlanMode" {
		if p, ok := in["plan"].(string); ok {
			f["plan_sum"] = planSum(p) // the wait checks the dialog's plan against its file
		}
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
// an overlapping Stop and SessionEnd never count a message twice (§6). Its
// ctx is the last message's input, cache-creation and cache-read tokens: the
// context the session's next request starts from (read by LONG).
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
	var in, cc, cr, out, think, msgs, ctx int64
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
		ctx = u.In + u.CC + u.CR
	}
	r := h.base("tokens")
	f := map[string]any{"file": file, "from": from, "to": from + int64(end), "last_id": last,
		"in": in, "cache_create": cc, "cache_read": cr, "out": out, "thinking": think, "msgs": msgs}
	if msgs > 0 {
		f["ctx"] = ctx
	}
	r["f"] = f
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

// stopGate: an agent that cannot verify cannot finish. Claude
// Code's Stop dialect: a pass is {}, a block {"decision":"block","reason":…},
// the spent bound {"systemMessage":…}.
func stopGate(h *hookInput) any {
	pass := map[string]any{}
	u := h.unitStop()
	if h.payload["permission_mode"] == "plan" {
		return pass
	}
	// a review's doc is boarded by its taco commit, and an ended review's
	// session acts on nothing, so neither answers for this tree.
	if open, ended := reviewer(h.e, h.root, h.session()); open || ended {
		return pass
	}
	if h.payload["stop_hook_active"] != true {
		if why := unwatched(h.root, h.session()); why != "" {
			return map[string]any{"decision": "block", "reason": why}
		}
	}
	// A passed end check already required a green full run on this tree: it
	// is the gate's pass, with no fast board after it.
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

	// A declared stop: line 1 `<kind> <reason>`, then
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

	// A session that changed nothing did not make this tree's red.
	if base := h.basePath(); base != "" {
		if b, err := os.ReadFile(base); err == nil && strings.TrimSpace(string(b)) == current {
			logf("pass: session %s changed nothing", session)
			return pass
		}
	}
	if _, err := os.Stat(filepath.Join(h.root, projectJSON)); err != nil {
		return pass
	}

	// Another session's live unit of this repo: the inventory's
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

	// The board, in process, with a short lock wait so a concurrent run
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
		// the exit check still gate the done path.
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

// unitStop is the one reader of a unit's last message, so the wait and exit
// never parse a transcript: for a session whose sid is a unit line's under a
// header naming its doc= (in the coordinating root's inventory, where a child
// unit's line lives), it finds the readiness YAML in the
// Stop's last_assistant_message, saves it as work/scratch/yaml-<unit>.md (a
// message with none is saved as last-<unit>.md instead) and logs its verdict
// and the message's size in the gate's record. wait and exit read those,
// never the transcript. nil for any other session.
func (h *hookInput) unitStop() *unitEnd {
	sid := h.session()
	if !sessionRE.MatchString(sid) {
		return nil
	}
	u := &unitEnd{root: coordRoot(h.e, h.root, sid)}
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
		// An unpushed or unboarded commit: taco commit boards and pushes it
		// when its paths hold nothing new, under the unit's own subject; the
		// unit's dirty Writes: paths, else its newest commit's.
		subj, files := x.pfx+" "+x.unit+": …", x.dirtyWrites()
		if hs := unitCommits(x.r, x.pfx, x.unit, "HEAD"); len(hs) > 0 {
			subj = gitOut(x.r, "log", "-1", "--format=%s", hs[0])
			if len(files) == 0 {
				files = strings.Fields(gitOut(x.r, "show", "--name-only", "--format=", hs[0]))
			}
		}
		out += fmt.Sprintf("\nClose the commit with taco commit, not git push: taco commit -m %q %s (nothing new in the paths: it boards the tree and pushes it only when green).", subj, strings.Join(files, " "))
	}
	if count > 3 {
		return map[string]any{"systemMessage": "Three corrective follow-ups on this same end-check finding have not moved it, so this gate stops blocking and hands it back. Report it in the YAML (not GREEN) rather than trying a fourth time.\n" + out}, false
	}
	return map[string]any{"decision": "block", "reason": out}, false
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
