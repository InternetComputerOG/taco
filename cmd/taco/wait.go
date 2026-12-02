package main

// taco wait (coord-design §4; audit rows C42, C45, C49, C55, C68, C87,
// C92): the driver. It drives the header's doc until something needs a
// session, reading each live unit's taco log from its cursor, the line's
// last field, so an event is reported once and never lost. It acts only
// under a header that names its doc= (one writer at a time, as B.1 and B.2).
// A line's <phase> holds the last event reported for it (work when none).

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var (
	waitPoll   = 2 * time.Second // a var so the tests poll fast
	usageReset = regexp.MustCompile(`(?i)\bresets?(?: at)?(?: ([a-z]{3})[a-z]* (\d{1,2}),?)? (\d{1,2})(?::(\d{2}))?\s*([ap]m)?(?: \(([^)]+)\))?`)
	screenYAML = regexp.MustCompile(`^\s*(?:[●⏺] )?verdict: (` + verdicts + `)\s*(?:│.*)?$`)
)

const (
	dialogAfter = 60 * time.Second // compare F3: a prompt the side clears itself
	gateGrace   = 10 * time.Second // a Stop's stop-gate record follows it
	stuckFails  = 10               // C55: failed tool calls running
	stuckAge    = 3 * time.Hour    // C55: since the later of the start and the last commit
	// F54: how long a unit's background task may still wake it. In the taco
	// logs of 2026-11-24/25, a unit's 120 Stops with one (sessions that ran no
	// taco wait or watch) were all woken within 668 s (p95 235 s, p99 313 s:
	// verifiers, test runs); an executive's wait or R.4's watch runs for hours.
	bgWake = 15 * time.Minute
)

// logRec is one taco log record: names and sizes only (v001.logging).
type logRec struct {
	Kind, Event, Hook, Tool, Decision, T string
	Aid                                  string // set on a subagent's own events
	Tuid, Text                           string
	Verdict                              *string // the stop gate's read of a unit's last message (F71)
	N                                    map[string]float64
	F                                    map[string]any
	start, end                           int64
	at                                   time.Time
}

// readLog is the log at path, each complete line a record with its offsets.
func readLog(path string) []logRec {
	b, _ := os.ReadFile(path)
	var out []logRec
	for off := 0; ; {
		i := bytes.IndexByte(b[off:], '\n')
		if i < 0 {
			return out
		}
		var r logRec
		if json.Unmarshal(b[off:off+i], &r) == nil {
			r.start, r.end = int64(off), int64(off+i+1)
			r.at, _ = time.Parse(time.RFC3339Nano, r.T)
			out = append(out, r)
		}
		off += i + 1
	}
}

func (r logRec) is(ev string) bool { return r.Kind == "event" && r.Event == ev }

// bg reports a Stop with a background task (F54): Claude Code's
// background_tasks list, logged as its JSON size, is 2 ("[]") with none,
// ≈150 with one, ≈270 with two.
func (r logRec) bg() bool { return r.N["background_tasks"] > 2 }

// lastStop is the last Stop record of the log at path.
func lastStop(path string) (s logRec) {
	for _, r := range readLog(path) {
		if r.is("Stop") {
			s = r
		}
	}
	return s
}

// acts reports an event of the main session acting: not a Notification, nor
// the MessageDisplay Claude Code logs with each Stop, which would hide that
// Stop, nor a subagent's or background task's event (F40: a background
// verifier's SubagentStop after the Stop).
func (r logRec) acts() bool {
	switch r.Event {
	case "Notification", "MessageDisplay", "SubagentStart", "SubagentStop", "TaskCompleted", "InstructionsLoaded":
		return false
	}
	return r.Kind == "event" && r.Aid == ""
}

// failed reports a failed tool call: C55's streak.
func (r logRec) failed() bool {
	return r.is("PostToolUseFailure") || r.is("PermissionDenied") || r.Kind == "hook" && r.Decision == "deny"
}

// look is what one read of a live unit found: its new cursor and phase (the
// line's <phase>, its last event), and an event or a clear.
type look struct {
	cursor      int64
	phase       string
	redirects   string // the line's <redirects>, counted at each plan (R.3, F27)
	event, text string
	clear       bool  // a plain GREEN: exit --end --record
	ask         int64 // event is a subagent's DIALOG: the log offset askMark keeps
}

func (l look) ev(cursor int64, phase, event, text string) look {
	l.cursor, l.phase, l.event, l.text = cursor, phase, event, text
	return l
}

// openAsks is each subagent's PermissionRequest in recs that is still open.
func openAsks(recs []logRec) (open []logRec) {
	for i, r := range recs {
		if r.is("PermissionRequest") && r.Aid != "" && askOpen(recs, i) {
			open = append(open, r)
		}
	}
	return open
}

// askOpen reports that recs[i], a subagent's PermissionRequest, is still
// open, whatever the main session logged since. It has no tuid; the same
// subagent's PreToolUse of the same tool, text and input size before it has
// (text is clipped, and only Bash's is logged), so the request is open while
// such a call is unfinished; with no such call, until that subagent's next
// record. The end of the subagent's batch or of the subagent closes it (a No
// logs no record of the call, only the batch's), as does the session's end
// or its restart, and a Stop with no background task, which no subagent
// outlives.
func askOpen(recs []logRec, i int) bool {
	r := recs[i]
	calls, named := map[string]bool{}, false
	for j, x := range recs {
		src, _ := x.F["source"].(string)
		switch {
		case j == i:
			named = len(calls) > 0
		case j > i && (x.is("Stop") && x.Aid == "" && !x.bg() || x.is("SessionEnd") || x.is("SessionStart") && src != "" && src != "compact"):
			return false
		case x.Aid != r.Aid:
		case x.is("PostToolBatch") || x.is("SubagentStop") || j > i && !named:
			if j > i {
				return false
			}
			clear(calls)
		case j < i && x.is("PreToolUse") && x.Tuid != "" && x.Tool == r.Tool && x.Text == r.Text && x.N["tool_input"] == r.N["tool_input"]:
			calls[x.Tuid] = true
		case x.is("PostToolUse") || x.is("PostToolUseFailure") || x.is("PermissionDenied"):
			if delete(calls, x.Tuid); j > i && len(calls) == 0 {
				return false
			}
		}
	}
	return true
}

// askMark is the file that names the last subagent request of unit reported,
// "<sid> <its end in the log>"; its mtime is the last print's.
func askMark(root, unit string) string {
	return filepath.Join(root, "work", "scratch", "event-"+unit+"-ask.md")
}

// askLook is l with the DIALOG of one of u's open subagent requests: one not
// reported yet once it is dialogAfter old, else a reported one bgWake after
// the last print (an approved call that runs long logs nothing until it
// ends). It reads no herdr state, and leaves the line's cursor and phase, and
// so the event they hold, as they are.
func askLook(root string, u []string, l look, open []logRec, now time.Time) look {
	b, _ := os.ReadFile(askMark(root, u[0]))
	sid, end, _ := strings.Cut(strings.TrimSpace(string(b)), " ")
	var last int64
	if sid == u[3] {
		last = mustInt(end)
	}
	fi, err := os.Stat(askMark(root, u[0]))
	quiet := err == nil && ago(now, fi.ModTime()) < bgWake
	for _, r := range open {
		if r.end > last && ago(now, r.at) >= dialogAfter || r.end <= last && !quiet {
			l.ask = max(last, r.end)
			l.event = fmt.Sprintf("DIALOG %s %s", u[0], or(r.Tool))
			if r.end > last {
				break // a new one before a reported one
			}
		}
	}
	return l
}

// readUnit is mainLook's read of u's main session, else askLook's of its
// subagents. A clear beside a request that may be on screen is put off: the
// end's /exit would answer it unread.
func readUnit(e *env, root string, u []string, now time.Time) look {
	recs := readLog(logPath(e, u[4], u[3]))
	open := openAsks(recs)
	l := mainLook(e, root, u, now, len(open) > 0)
	if l.clear {
		if len(open) == 0 {
			return l
		}
		l = look{cursor: mustInt(u[9]), phase: "work", redirects: u[7]} // the Stop is read again
	}
	if l.event != "" || l.phase == "GONE" {
		return l
	}
	return askLook(root, u, l, open, now)
}

// mainLook reads unit line u (its ten fields) from its taco log at its
// cursor; a session with no log is read through herdr. ask: a subagent's
// request is open, which is askLook's.
func mainLook(e *env, root string, u []string, now time.Time, ask bool) look {
	cur, _ := strconv.ParseInt(u[9], 10, 64)
	l := look{cursor: cur, phase: u[6], redirects: u[7]}
	path := logPath(e, u[4], u[3])
	fi, err := os.Stat(path)
	if err != nil {
		return herdrLook(e, root, u, l)
	}
	if fi.Size() < cur {
		l.cursor = 0
	}
	if fi.Size() == l.cursor {
		blk, isBlk := strings.CutPrefix(l.phase, "blk:")
		if l.phase == "work" || isBlk {
			st := agentStatus(e, u[1])
			// F47: a dialog that logs no PermissionRequest; the phase blk:<t>
			// keeps when herdr first read the pane blocked.
			if st == "blocked" && ask {
				l.phase = "work" // the open request explains it
				return l
			}
			if st == "blocked" {
				if t, err := time.Parse(time.RFC3339, blk); !isBlk || err != nil {
					l.phase = "blk:" + now.UTC().Format(time.RFC3339)
				} else if ago(now, t) >= dialogAfter {
					return l.ev(l.cursor, "DIALOG", fmt.Sprintf("DIALOG %s herdr", u[0]), "")
				}
				return l
			}
			l.phase = "work"
			// F40: nothing logged past the cursor, yet herdr says the turn ended:
			// a missed Stop is read once from the transcript, as herdrLook does.
			if st == "idle" || st == "done" {
				s := lastStop(path) // F5, F54: its background task may still wake the unit
				return stopLook(e, root, u, l, s.bg() && ago(now, s.at) < bgWake, transcriptLast(e, u[3]))
			}
		}
		return l
	}
	recs := readLog(path)
	streak, active := 0, false
	for i, r := range recs {
		if r.failed() {
			streak++
		} else if r.is("PostToolUse") {
			streak = 0
		}
		if r.end <= l.cursor {
			continue
		}
		// moved: a later event, so the session went on past r.
		moved := slices.ContainsFunc(recs[i+1:], logRec.acts)
		switch {
		case r.failed() && streak == stuckFails:
			return l.ev(r.end, "STUCK", fmt.Sprintf("STUCK %s %d failed tool calls running", u[0], streak), "")
		case r.is("PermissionRequest") && r.Aid == "" && !moved:
			if r.Tool == "ExitPlanMode" {
				// R.3 (F27): each plan this session showed before this one was
				// redirected (an approved plan leaves plan mode); the count lives
				// in the line, so no compaction loses it, and the third is a stall.
				n := 0
				for _, x := range recs[:i] {
					switch {
					case x.Aid != "" || x.Tool != "ExitPlanMode":
					case x.is("PostToolUse"):
						n = 0 // an approved plan: a later one is a new plan, not a redirect
					case x.is("PermissionRequest"):
						n++
					}
				}
				l.redirects = strconv.Itoa(n)
				if n >= 3 {
					return l.ev(r.end, "STUCK", fmt.Sprintf("STUCK %s %d plan redirects", u[0], n), "")
				}
				return l.ev(r.end, "PLAN", fmt.Sprintf("PLAN %s plan=%s redirects=%d", u[0], planFile(root, u), n), "")
			}
			if ago(now, r.at) < dialogAfter {
				l.cursor = r.start // read it again until it closes or turns 60 s old
				return l
			}
			return l.ev(r.end, "DIALOG", fmt.Sprintf("DIALOG %s %s", u[0], or(r.Tool)), "")
		case r.is("StopFailure") && !moved:
			msg := transcriptLast(e, u[3])
			er, _ := r.F["error"].(string)
			if !strings.Contains(er, "limit") {
				return l.ev(r.end, "IDLE", fmt.Sprintf("IDLE %s StopFailure %s", u[0], or(er)), tail(msg, 20))
			}
			reset, ok := usageResetAt(msg, r.at)
			if !ok {
				// F20: a limit whose reset cannot be read is still the hold,
				// never RESUMED; the dialog's paid option is no driver's.
				return l.ev(r.end, "IDLE", fmt.Sprintf("IDLE %s usage limit, reset unknown: wait, never buy usage", u[0]), tail(msg, 20))
			}
			l.cursor, l.phase = r.end, "hold:"+reset.Add(5*time.Minute).UTC().Format(time.RFC3339)
			return l
		case r.is("SessionEnd"):
			return l.ev(r.end, "GONE", fmt.Sprintf("GONE %s sid=%s", u[0], u[3]), savedYAML(root, u[0]))
		case r.is("Stop") && !moved:
			// The Stop's gate record follows it, or (F86) lands just before
			// it, for the same message.
			var g *logRec
			for j := range recs[i+1:] {
				if x := &recs[i+1+j]; x.Kind == "hook" && x.Hook == "stop-gate" {
					g = x
					break
				}
			}
			for j := i - 1; g == nil && j >= 0 && !recs[j].acts(); j-- {
				if x := &recs[j]; x.Kind == "hook" && x.Hook == "stop-gate" {
					if x.N["last_assistant_message"] == r.N["last_assistant_message"] {
						g = x
					}
					break
				}
			}
			gated, gate := g != nil, ""
			if gated {
				gate = g.Decision
			}
			if gate == "block" {
				break // the gate sent the turn on
			}
			if !gated && ago(now, r.at) < gateGrace {
				l.cursor = r.start
				return l
			}
			hold := r.bg() && ago(now, r.at) < bgWake
			if s := stopLook(e, root, u, l.ev(r.end, "work", "", ""), hold, gateMsg(e, root, u, g)); !hold || s.clear {
				return s
			}
			// F54: read again until the task wakes the unit or bgWake passes; the
			// Stop is an act, so a reported event no longer stands.
			l.cursor, l.phase = r.start, "work"
			return l
		}
		l.cursor = r.end
		active = active || r.acts()
	}
	if active && l.phase != "stall" {
		l.phase = "work"
	}
	return l
}

// gateMsg is the unit's last message as its Stop's gate record g read it
// (F71): the YAML the gate saved, or with none the message it saved. A Stop
// no gate read (no record after the grace, or one with no verdict) is read
// from the transcript, as a missed Stop is.
func gateMsg(e *env, root string, u []string, g *logRec) string {
	if g == nil || g.Verdict == nil {
		return transcriptLast(e, u[3])
	}
	if *g.Verdict != "" {
		return savedYAML(root, u[0])
	}
	b, _ := os.ReadFile(scratchOf(root, "last", u[0]))
	return string(b)
}

// stopLook classifies a turn's end by its last message msg: a plain GREEN is
// a clear, any other verdict (or GREEN with a blocked_on:, deferred: or
// unassessed: that says something) VERDICT, no YAML IDLE; hold (a background
// task that may still wake the unit: F5, F54) keeps all but the clear. A YAML
// that cannot be read is never a clear, nor one whose checks: and resolved:
// cite no id for record's tick (it would end the session and then refuse).
func stopLook(e *env, root string, u []string, l look, hold bool, msg string) look {
	y, v := readinessYAML(msg)
	yf := filepath.Join("work", "scratch", "yaml-"+u[0]+".md")
	hd, _ := header(root)
	if y != "" {
		os.WriteFile(filepath.Join(root, yf), []byte(y), 0o644) // as the gate saves it, for a Stop it never saw
	}
	switch {
	case y != "" && v == "GREEN" && !yamlHas(y, "blocked_on") && !yamlHas(y, "deferred") && !yamlHas(y, "unassessed") &&
		len(evidenceIDs(yamlKey(y, "checks")+" "+yamlKey(y, "resolved"), (&exitRun{root: root, unit: u[0]}).commits(hd))) > 0:
		l.clear = true
		return l
	case hold:
		return l
	case y == "":
		return l.ev(l.cursor, "IDLE", "IDLE "+u[0], tail(msg, 20))
	}
	return l.ev(l.cursor, "VERDICT", fmt.Sprintf("VERDICT %s %s yaml=%s", u[0], v, yf), strings.TrimRight(y, "\n"))
}

// herdrLook reads a session that writes no taco log (a child on its own
// harness) by herdr's state, its transcript, else the verdict on its screen;
// its phase keeps one state from being reported twice.
func herdrLook(e *env, root string, u []string, l look) look {
	st := agentStatus(e, u[1])
	switch {
	case st == "gone":
		if l.phase != "GONE" {
			return l.ev(l.cursor, "GONE", fmt.Sprintf("GONE %s sid=%s", u[0], u[3]), "")
		}
	case st == "working":
		l.phase = "work"
	case l.phase != "work":
	case st == "blocked":
		return l.ev(l.cursor, "DIALOG", fmt.Sprintf("DIALOG %s herdr", u[0]), "")
	case st == "idle" || st == "done":
		if msg := transcriptLast(e, u[3]); msg != "" {
			if s := stopLook(e, root, u, l, false, msg); s.event != "" || s.clear {
				return s
			}
		}
		scr, _ := herdr(e, "agent", "read", u[2], "--source", "recent-unwrapped", "--lines", "200") // F58: by pane, not a global name
		v := ""
		for _, ln := range strings.Split(scr, "\n") {
			if m := screenYAML.FindStringSubmatch(ln); m != nil {
				v = m[1]
			}
		}
		if v != "" {
			return l.ev(l.cursor, "VERDICT", fmt.Sprintf("VERDICT %s %s yaml=-", u[0], v), tail(scr, 20))
		}
		return l.ev(l.cursor, "IDLE", "IDLE "+u[0], tail(scr, 20))
	}
	return l
}

// agentStatus is herdr's agent_status for name, "gone" when herdr reports
// it not found, "" when herdr cannot say.
func agentStatus(e *env, name string) string {
	raw, err := agentGet(e, name)
	if err != nil {
		if gone(raw) {
			return "gone"
		}
		return ""
	}
	return gotAgent(raw).Status
}

// gone reports an agentGet answer that no session of this project has the
// name: herdr finds none, or another project's has it (F58).
func gone(raw string) bool {
	return strings.Contains(raw, "agent_not_found") || strings.Contains(raw, "agent_foreign")
}

// gotAgent is the agent of an `agent get` answer.
func gotAgent(raw string) agent {
	var g struct {
		Result struct{ Agent agent } `json:"result"`
	}
	json.Unmarshal([]byte(raw), &g)
	return g.Result.Agent
}

// agentGet is `herdr agent get <name>`, the one lookup of a session by name
// (F41). herdr clears every name on a restart and the terminal title keeps
// it, so a name under this project's prefix that herdr does not find, which
// is the title of exactly one live nameless agent, is renamed onto that agent
// (`OK rename <pane> <name>`) and read again. Two such agents are one session
// running twice: refused as agent_duplicate with both panes, never renamed.
// F58: herdr names are global, so an agent whose cwd lies outside this
// project (ours) is agent_foreign, with its cwd, and only ours are renamed.
func agentGet(e *env, name string) (string, error) {
	root := projectRoot(e, false)
	raw, err := herdr(e, "agent", "get", name)
	if err == nil {
		return owned(root, name, raw)
	}
	if !strings.Contains(raw, "agent_not_found") {
		return raw, err
	}
	pfx, _ := readObj(filepath.Join(root, projectJSON))["prefix"].(string)
	if pfx == "" || !strings.HasPrefix(name, pfx+"-") {
		return raw, err
	}
	agents, lerr := agentList(e)
	if lerr != nil {
		return raw, err
	}
	var panes []string
	for _, a := range agents {
		if a.Name == "" && a.Title == name && ours(root, a.Cwd) {
			panes = append(panes, a.Pane)
		}
	}
	switch len(panes) {
	case 0:
		return raw, err
	case 1:
		if out, rerr := herdr(e, "agent", "rename", panes[0], name); rerr != nil {
			return out, rerr
		}
		fmt.Fprintf(e.stdout, "OK rename %s %s\n", panes[0], name)
		if raw, err = herdr(e, "agent", "get", name); err != nil {
			return raw, err
		}
		return owned(root, name, raw)
	}
	return fmt.Sprintf(`{"error":{"code":"agent_duplicate","message":"%s is the title of nameless agents on panes %s: one session runs twice; close the extra pane"}}`, name, strings.Join(panes, " and ")), err
}

// owned is an `agent get` answer as agentGet gives it: agent_foreign when
// the agent's cwd is not in the project at root (F58).
func owned(root, name, raw string) (string, error) {
	if c := gotAgent(raw).Cwd; !ours(root, c) {
		return fmt.Sprintf(`{"error":{"code":"agent_foreign","message":"%s is another project's session: its cwd is %s"}}`, name, c), errors.New("agent_foreign")
	}
	return raw, nil
}

// ours reports that cwd lies in the project at root (F58): its git common
// dir, symlinks resolved, is root's or a child's, which covers unit and loop
// worktrees; a cwd in no repo, under root or a child. herdr naming no cwd
// cannot tell, so that reads as ours, as does a caller in no project.
func ours(root, cwd string) bool {
	if cwd == "" || root == "" {
		return true
	}
	dirs := []string{root}
	for _, p := range children(readObj(filepath.Join(root, projectJSON)), root) {
		dirs = append(dirs, p)
	}
	g := gitCommon(cwd)
	c := resolved(cwd)
	for _, d := range dirs {
		if g != "" && g == gitCommon(d) || g == "" && (c == resolved(d) || under(c, resolved(d))) {
			return true
		}
	}
	return false
}

// gitCommon is checkout d's git common dir, symlinks resolved, "" when d is
// in no repo.
func gitCommon(d string) string {
	if g := gitOut(d, "rev-parse", "--path-format=absolute", "--git-common-dir"); g != "" {
		return resolved(g)
	}
	return ""
}

// resolved is p with its symlinks resolved, else p cleaned.
func resolved(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// homeWS is the workspace of this project's own executive, the owned agent
// the header's name= names (F58), else ws, the caller's.
func homeWS(e *env, root, ws string) string {
	if hd, _ := header(root); hd["name"] != "" {
		if raw, err := agentGet(e, hd["name"]); err == nil && gotAgent(raw).WS != "" {
			return gotAgent(raw).WS
		}
	}
	return ws
}

// prefixHeld is the FAIL line while a live agent named or titled <pfx>-* is
// not this project's (F58), "" when none is or herdr cannot say.
func prefixHeld(e *env, root, pfx string) string {
	agents, err := agentList(e)
	if err != nil {
		return ""
	}
	for _, a := range agents {
		if (strings.HasPrefix(a.Name, pfx+"-") || strings.HasPrefix(a.Title, pfx+"-")) && !ours(root, a.Cwd) {
			return fmt.Sprintf(`FAIL prefix: %s is in use by %s: set a distinct "prefix" in .claude/project.json`, pfx, a.Cwd)
		}
	}
	return ""
}

// yamlHas reports whether readiness YAML y says something under key: an
// empty value (none, n/a, -, []) is absent (F79).
func yamlHas(y, key string) bool {
	v := strings.ToLower(strings.Trim(yamlKey(y, key), " \t\"'.`"))
	return !slices.Contains([]string{"", "none", "n/a", "-", "[]"}, v)
}

// tail is s's last n lines.
func tail(s string, n int) string {
	ls := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(ls) > n {
		ls = ls[len(ls)-n:]
	}
	return strings.Join(ls, "\n")
}

// usageResetAt is the reset a usage notice names ("resets 3pm (Europe/X)",
// "resets Nov 30, 1am"), the next such time after at.
func usageResetAt(msg string, at time.Time) (time.Time, bool) {
	m := usageReset.FindStringSubmatch(msg)
	if m == nil {
		return time.Time{}, false
	}
	h, _ := strconv.Atoi(m[3])
	mi, _ := strconv.Atoi(m[4])
	switch strings.ToLower(m[5]) {
	case "pm":
		if h < 12 {
			h += 12
		}
	case "am":
		if h == 12 {
			h = 0
		}
	}
	if h > 23 || mi > 59 {
		return time.Time{}, false
	}
	loc := time.Local
	if l, err := time.LoadLocation(m[6]); m[6] != "" && err == nil {
		loc = l
	}
	a := at.In(loc)
	if m[1] != "" {
		mo, err := time.Parse("Jan", strings.ToUpper(m[1][:1])+strings.ToLower(m[1][1:]))
		d, _ := strconv.Atoi(m[2])
		if err != nil || d < 1 || d > 31 {
			return time.Time{}, false
		}
		r := time.Date(a.Year(), mo.Month(), d, h, mi, 0, 0, loc)
		if !r.After(a) {
			r = r.AddDate(1, 0, 0)
		}
		return r, true
	}
	r := time.Date(a.Year(), a.Month(), a.Day(), h, mi, 0, 0, loc)
	if !r.After(a) {
		r = r.AddDate(0, 0, 1)
	}
	return r, true
}

// unitDir is the checkout a line's <repo> names: this one, a child, or a
// worktree of either.
func unitDir(root, repo string) string {
	cands := []string{root}
	for _, p := range children(readObj(filepath.Join(root, projectJSON)), root) {
		cands = append(cands, p)
	}
	for _, p := range cands {
		if filepath.Base(p) == repo {
			return p
		}
		if strings.HasPrefix(repo, filepath.Base(p)+"--") {
			return filepath.Join(filepath.Dir(p), repo)
		}
	}
	return ""
}

// planFile is the newest plan in the unit's plans dir (B.1's plansDirectory).
func planFile(root string, u []string) string {
	c := unitDir(root, u[4])
	m, _ := filepath.Glob(filepath.Join(c, plansRel, "*.md"))
	best, bt := "-", time.Time{}
	for _, f := range m {
		if fi, err := os.Stat(f); err == nil && fi.ModTime().After(bt) {
			best, bt = rel(root, f), fi.ModTime()
		}
	}
	return best
}

// stalled reports C55's clock: three hours since the latest of the unit's
// start, its checkout's last commit and its taco log's last write (F25: a
// unit holding a long external run commits nothing but still acts).
func stalled(e *env, root string, u []string, now time.Time) bool {
	t := lastAct(e, root, u)
	return !t.IsZero() && ago(now, t) >= stuckAge
}

// lastAct is stalled's clock: the latest of unit line u's start, its
// checkout's last commit and its taco log's last write; zero when the start
// cannot be read.
func lastAct(e *env, root string, u []string) time.Time {
	t, err := time.Parse("2006-01-02T15:04:05Z", u[5])
	if err != nil {
		return time.Time{}
	}
	if c, err := strconv.ParseInt(gitOut(unitDir(root, u[4]), "log", "-1", "--format=%ct"), 10, 64); err == nil && time.Unix(c, 0).After(t) {
		t = time.Unix(c, 0)
	}
	if fi, err := os.Stat(logPath(e, u[4], u[3])); err == nil && fi.ModTime().After(t) {
		t = fi.ModTime()
	}
	return t
}

// noProgress is the hours of project.json's no_progress_hours (absent 3, 0
// never) when a TIMEOUT is a stall: no loop line stands (a loop is progress
// elsewhere), no unit is held by a usage limit, and the latest of the
// header's progress= and started= and each live unit's last act is that old.
func noProgress(e *env, root string, now time.Time) (int, bool) {
	h := 3
	if v, ok := readObj(filepath.Join(root, projectJSON))["no_progress_hours"].(float64); ok {
		h = int(v)
	}
	if h <= 0 || len(loopLines(root)) > 0 || reviewLine(root) != nil {
		return h, false
	}
	hd, _ := header(root)
	var last time.Time
	for _, s := range []string{hd["progress"], hd["started"]} {
		if t, err := time.Parse("2006-01-02T15:04:05Z", s); err == nil && t.After(last) {
			last = t
		}
	}
	for _, u := range unitLines(root) {
		if strings.HasPrefix(u[6], "hold:") {
			return h, false
		}
		if t := lastAct(e, root, u); t.After(last) {
			last = t
		}
	}
	return h, !last.IsZero() && ago(now, last) >= time.Duration(h)*time.Hour
}

// withAct is unit line u's event line ev ending with its act (F59): the
// command where the act is mechanical, else the reference and the unit's
// herdr name; text says a YAML or screen follows the line.
func withAct(root, doc string, u []string, ev string, text bool) string {
	n, cwd := u[1], ""
	repo, member := strings.CutSuffix(u[4], "--"+slugOf(u[0])) // F85: a group member runs in <repo>--<slug>
	if d := unitDir(root, repo); d != "" && d != root {
		cwd = " --cwd " + d // a child-only unit starts in its child's checkout
	}
	if member {
		cwd += " --worktree"
	}
	switch strings.Fields(ev)[0] {
	case "EXIT":
		return ev + ": herdr agent prompt " + n + ` "<the FAIL lines below>", then taco wait`
	case "GONE":
		ev += ": taco spawn " + u[0] + " --resume " + u[3] + cwd + ", then taco wait"
		if text {
			ev += "; the YAML below is judged by units.md §3"
		}
		return ev
	case "STUCK":
		up := "split it by a step-log line and blocks of the doc (units.md §4)"
		if t := tierUp(root, doc, u[0]); t != "" {
			up = "taco spawn " + u[0] + " " + t + cwd + " (one tier up)"
		}
		return fmt.Sprintf("%s: taco end %s %s, then %s, then taco wait", ev, n, u[2], up)
	case "RESUMED":
		return ev + ": nothing to do; taco wait"
	case "VERDICT":
		return fmt.Sprintf(`%s: judge it by units.md §3 (the unit is %s); accepted: taco exit %s --end, then taco record %s --log "<the call>"; else answer %s, then taco wait`, ev, n, u[0], u[0], n)
	case "IDLE":
		return fmt.Sprintf("%s: answer %s by units.md §3, then taco wait", ev, n)
	case "PLAN":
		return fmt.Sprintf("%s: review it by units.md §2, then approve or redirect %s; then taco wait", ev, n)
	case "DIALOG":
		return fmt.Sprintf("%s: herdr agent read %s --source visible --lines 60, answer it by units.md §1, then taco wait", ev, n)
	}
	return ev
}

// tierUp is the tier one above unit's Tier:, "" at the top or when unread.
func tierUp(root, doc, unit string) string {
	d, _ := readPlan(abs(root, doc))
	if b := d.findOr(unit); b != nil {
		return map[string]string{"smarter": "smartest", "common": "smarter", "deploy": "smarter", "quick": "common"}[b.tier]
	}
	return ""
}

// rowAct is a CLOSEOUT, HUMAN or GROUP row ending with its act (F59). live
// (liveHere): a developer row keeps the wait, which watches what stands.
func rowAct(n string, live bool) string {
	w := strings.Fields(n)
	switch w[0] {
	case "CLOSEOUT":
		return n + ": the executive's row, by ends.md §3, §4"
	case "HUMAN":
		if live {
			return n + ": assemble its evidence and tell the developer once, in one line, what it needs; then taco wait"
		}
		return n + `: assemble its evidence, then taco stop needs-human "` + w[1] + `: <what>"`
	case "GROUP":
		return n + ": re-test the group by groups.md §2, then spawn its members"
	case "HOLD":
		return n + "; commit the doc (taco kickoff --check names every such line), then taco wait"
	}
	return n
}

// loopAct is a loop event ending with its act (F59).
func loopAct(ev string) string {
	w := strings.Fields(ev)
	switch w[0] {
	case "ASK":
		return ev + ": route it by loops.md §6, then taco wait"
	case "READY":
		return ev + ": start its merge unit by loops.md §6 (a conflicted verdict is a send-back, §7), then taco wait"
	case "GONE":
		return ev + ": restart " + w[2] + " by loops.md §8 (taco spawn restart), then taco wait"
	case "BLOCKED":
		return ev + ": record a finding and an OPEN: for the developer by loops.md §6, pressing nothing in " + w[2] + "; then taco wait"
	case "ALLWAIT": // C.1: never a stop; each loop is answered in its own pane
		return ev + ": tell the developer once, in one line, what each loop waits for (each is answered in its own pane), then taco wait: it reports the loop that moves"
	case "MERGED":
		return ev + ": taco teardown " + w[1] + ", then taco wait"
	}
	return ev
}

// liveHere reports a unit, loop or merge hold line in the inventory: what a
// stop would leave unwatched, so the act keeps the wait (C.1).
func liveHere(root string) bool {
	b, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "executive.md"))
	return len(unitLinesOf(string(b))) > 0 || len(loopLines(root)) > 0 || mergeHold(string(b)) != nil
}

// unitLines is the inventory's unit lines, ten fields each.
func unitLines(root string) [][]string {
	b, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "executive.md"))
	return unitLinesOf(string(b))
}

// unitLinesOf is inventory b's unit lines, a merge hold's aside (isHold).
func unitLinesOf(b string) [][]string {
	var out [][]string
	for _, l := range strings.Split(b, "\n") {
		if u := strings.Fields(l); len(u) == 10 && !strings.HasPrefix(u[0], "#") && u[0] != "loop" && !isHold(u) {
			out = append(out, u)
		}
	}
	return out
}

func cmdWait(e *env, args []string) int {
	fs := flag.NewFlagSet("wait", flag.ContinueOnError)
	timeout := fs.Int("timeout", 3300, "`<s>`: exit TIMEOUT after this many seconds with nothing for a session (under the executive's one-hour prompt cache, so the wake reads it rather than writes it again)")
	ask := fs.Bool("refresh", false, "ask for a review and refresh, and return: the live wait, or the next, starts it once no unit is live")
	wake := fs.Bool("wake", false, "the StopFailure hook's, detached: hold the executive's own usage limit, then prompt it RESUMED; with no hold, exit")
	pos, code, stop := parse(e, "wait", fs, args, 0, 1)
	if stop {
		return code
	}
	root := projectRoot(e, false)
	if root == "" {
		return usage(e, "wait", "no "+projectJSON+" above "+e.cwd)
	}
	if *ask {
		return askReview(e, root)
	}
	// G.5: a refreshed executive's first wait ends the old one's watch.
	mine := e.getenv("CLAUDE_CODE_SESSION_ID")
	patience := time.Now()
	if hd, _ := header(root); mine != "" && hd["sid"] == mine && hd["takeover"] != "" {
		setHeader(root, "takeover", "")
		patience = patience.Add(lockPatience)
	}
	// F83: one driver. Two waits would clear one unit twice, and one's settle
	// would delete the kickoff of a unit the other is starting.
	lk, pid := holdWaitLock(root)
	for lk == nil && time.Now().Before(patience) {
		time.Sleep(100 * time.Millisecond)
		lk, pid = holdWaitLock(root)
	}
	if lk == nil {
		fmt.Fprintf(e.stdout, "FAIL wait: a wait is live as pid %s (work/scratch/wait.lock): one driver at a time; read its events there, or kill %s, then taco wait\n", pid, pid)
		return exitFail
	}
	defer lk.Close()
	ghSeen, strayAt = map[string]ghAnswer{}, map[string]time.Time{}
	hd, _ := header(root)
	if *wake {
		if hd["name"] == "" {
			return usage(e, "wait", "no executive header in work/scratch/executive.md: nothing to hold")
		}
		return wakeSelf(e, root, lk)
	}
	// The old executive's wait, run again before the new one's first: no
	// claim, since it only watches (watchTakeover).
	watching := mine != "" && hd["takeover"] == mine
	if !watching {
		if line := claim(e, root, hd); line != "" {
			fmt.Fprintln(e.stdout, line)
			if strings.HasPrefix(line, "FAIL ") {
				return exitFail
			}
			hd, _ = header(root)
		}
	}
	if hd["name"] == "" {
		return usage(e, "wait", "no executive header in work/scratch/executive.md, and this is no executive's own session (CLAUDE_CODE_SESSION_ID, HERDR_PANE_ID): nothing to drive")
	}
	switch {
	case len(pos) == 1 && hd["doc"] == "":
		if !exists(abs(root, pos[0])) {
			return usage(e, "wait", "no doc at "+pos[0])
		}
		setHeader(root, "doc", pos[0])
		setHeader(root, "base", or(gitOut(root, "rev-parse", "--short", "HEAD")))
		for _, c := range children(readObj(filepath.Join(root, projectJSON)), root) { // F102: each child's own
			if h := gitOut(c, "rev-parse", "--short", "HEAD"); h != "" {
				setHeader(root, baseKey(root, c), h)
			}
		}
	case len(pos) == 1 && pos[0] != hd["doc"]:
		return usage(e, "wait", "the header names doc="+hd["doc"]+"; <doc> fills a header that names none")
	case hd["doc"] == "":
		return usage(e, "wait", "the header names no doc=: pass <doc>")
	}
	if *timeout < 0 {
		return badUsage(e, "wait", "wait", "--timeout is a count of seconds")
	}
	deadline := time.Now().Add(time.Duration(*timeout) * time.Second)
	// F48: a killed wait says so, or its caller reads the end as nothing to do.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(sig)
	// F92: each stretch of wall time this wait did not run (a suspend) is
	// taken off the ages that began before it (ago); the deadline and the
	// poll are monotonic.
	mono0, wall0 := time.Now(), wallClock()
	suspends = nil
	var off time.Duration
	prev := wall0
	if !watching {
		mine = headerSid(hd)
	}
	waitSID = mine
	defer func() { waitSID = "" }() // before the lock goes
	var handed time.Time            // when this wait first saw that other session's header
	handedTo := ""
	for {
		w := wallClock()
		if d := w.Sub(wall0) - time.Since(mono0) - off; d > 30*time.Second {
			suspends = append(suspends, suspend{prev.Add(d), d}) // its earliest resume
			off += d
		}
		prev = w
		hd, _ := header(root)
		if headerSid(hd) != mine {
			if handedTo != headerSid(hd) {
				handed, handedTo = w, headerSid(hd)
			}
			if ev, done := watchTakeover(e, root, mine, hd, handed, w); done {
				fmt.Fprintln(e.stdout, ev)
				return exitOK
			}
		} else {
			handedTo = "" // a hand-off whose start failed is undone; its retry has its own grace
			if code, done := waitOnce(e, root, w); done {
				return code
			}
		}
		if t, held := selfHold(e, root, hd); held && w.Before(t) {
			// R.2 (F30): no TIMEOUT wakes an executive held by its own limit
		} else if !time.Now().Before(deadline) {
			if h, ok := noProgress(e, root, w); ok && headerSid(hd) == mine {
				if liveHere(root) { // C.1: a stop would leave the live unit unwatched
					fmt.Fprintf(e.stdout, "STALL: no progress in %dh: tell the developer once, with taco status's lines, then taco wait\n", h)
					return exitFail
				}
				fmt.Fprintf(e.stdout, "STALL: no progress in %dh: taco stop needs-human \"no progress in %dh: <taco status's lines>\"\n", h, h)
				return exitFail
			}
			fmt.Fprintln(e.stdout, "TIMEOUT: nothing needed a session; run taco wait again")
			return exitFail
		}
		select {
		case <-sig:
			fmt.Fprintln(e.stdout, "KILLED: the wait was stopped; run taco wait again")
			return exitFail
		case <-time.After(waitPoll):
		}
	}
}

// claim makes the header the calling executive's own (R.3, F25, F26: the
// executive SKILL's "Resuming a paused run (a fresh executive too), first
// rewrite the header" and lifecycle.md §9's "writes the inventory header when
// none exists", at taco-harness b01f254^). A session (CLAUDE_CODE_SESSION_ID)
// on a herdr pane (HERDR_PANE_ID) whose sid the header does not hold, one the
// developer started rather than taco spawn, takes the header's name, sid and
// progress=, so endHandoff, homeWS and noProgress read the live session; with
// no header it writes one. A nameless caller takes the header's name when
// that session is gone, else the next <prefix>-executive-r<n>; a predecessor
// still live goes into handoff=, which ends it once idle. Refused: a session
// handoff= names (a refreshed executive), a unit's, or a unit line with no
// header. "" when there is nothing to claim, else its OK or FAIL line.
func claim(e *env, root string, hd map[string]string) string {
	sid, pane := e.getenv("CLAUDE_CODE_SESSION_ID"), e.getenv("HERDR_PANE_ID")
	if !sessionID.MatchString(sid) || pane == "" || sid == hd["sid"] {
		return ""
	}
	for _, u := range unitLines(root) {
		switch {
		case u[3] == sid || u[2] == pane:
			return "FAIL wait: this session is unit " + u[0] + "'s; only the executive drives"
		case hd["name"] == "":
			return "FAIL wait: unit " + u[0] + " has a line and the inventory no header: the previous run is not closed"
		}
	}
	if slices.Contains(strings.Split(hd["superseded"], ","), sid) {
		return "FAIL wait: this session was replaced before its first taco wait: " + hd["name"] + " drives this run, and this session stops"
	}
	pfx, msg := prefixOf(root, readObj(filepath.Join(root, projectJSON)))
	if msg != "" {
		return "FAIL wait: " + msg
	}
	_, n := header(root)
	old, oldLive := hd["name"], false
	if old != "" {
		raw, err := agentGet(e, old)
		oldLive = err == nil && gotAgent(raw).Pane != pane
	}
	as := old
	switch {
	case old == "":
		as = pfx + "-executive-r0"
	case oldLive:
		as = fmt.Sprintf("%s-executive-r%d", pfx, nextExec(hd, n))
	}
	name := callerName(e, root, pane, as)
	if name == "" {
		return "FAIL wait: no herdr agent on pane " + pane + " to name the executive: run taco wait from the executive's own session"
	}
	if slices.Contains(strings.Split(hd["handoff"], ","), name) {
		return "FAIL wait: " + name + " is in the header's handoff=: " + old + " drives this run, and this session stops"
	}
	t := now()
	if err := editInv(root, func(b string) (string, bool) {
		if old == "" { // the file's other lines (a loop's) kept below it
			return fmt.Sprintf("# executive %s %s started=%s progress=%s refresh=0 handoff=-\n", name, sid, t, t) + b, true
		}
		h, rest, _ := strings.Cut(b, "\n")
		w := strings.Fields(h)
		w[2] = name
		if len(w) > 3 && !strings.Contains(w[3], "=") {
			w[3] = sid
		} else {
			w = slices.Insert(w, 3, sid)
		}
		return strings.Join(w, " ") + "\n" + rest, true
	}); err != nil {
		return "FAIL wait: header: " + err.Error()
	}
	if old != "" {
		setHeader(root, "progress", t)
		setHeader(root, "takeover", "")
		if hd["cleared"] != "" { // G.5: a fresh session's count; a phase's or the developer's review stays due
			setHeader(root, "cleared", "0")
		}
		if reviewLine(root) == nil {
			setHeader(root, "reviews", "")
			if hd["due"] == "count" {
				setHeader(root, "due", "")
			}
		}
	}
	if name == as && oldLive {
		setHeader(root, "refresh", strconv.Itoa(nextExec(hd, n)))
	}
	if oldLive && old != name {
		addHandoff(root, old)
	}
	return fmt.Sprintf("OK claim %s sid=%s pane=%s (was %s)", name, sid, pane, or(old))
}

// nextExec is the number of the executive after header hd's (F108): one above
// the larger of refresh= (n) and the -r<k> of its own name, which a claim
// keeps without raising refresh=.
func nextExec(hd map[string]string, n int) int {
	if i := strings.LastIndex(hd["name"], "-executive-r"); i >= 0 {
		if k, err := strconv.Atoi(hd["name"][i+len("-executive-r"):]); err == nil && k > n {
			n = k
		}
	}
	return n + 1
}

// wakeSelf is `taco wait --wake` (R.2, F30), which the StopFailure hook
// starts detached when the executive's own turn met the usage limit with no
// wait live (lifecycle.md §3 at taco-harness b01f254^: "on its wake,
// reconcile and continue, with no developer prompt"). It holds the wait lock
// to the reset plus five minutes, then frees it and prompts the executive its
// RESUMED line, which re-arms its own wait. A hold that does not show within
// gateGrace (the record lands after the hook) is no hold: it exits. V.1: under
// takeover= it is the old executive's, on this pane, which alone watches the
// new one's start; it exits once the new one's first wait wants the lock.
func wakeSelf(e *env, root string, lk *os.File) int {
	start, over := time.Now(), ""
	for {
		hd, _ := header(root)
		if over != "" && hd["takeover"] != over {
			return exitOK
		}
		if over = hd["takeover"]; over != "" {
			hd["sid"], hd["name"] = over, ""
			agents, _ := agentList(e)
			for _, a := range agents {
				if a.Pane == e.getenv("HERDR_PANE_ID") {
					hd["name"] = a.Name
				}
			}
		}
		t, held := selfHold(e, root, hd)
		switch {
		case !held && time.Since(start) >= gateGrace:
			return exitOK
		case held && !wallClock().Before(t):
			lk.Close()
			line := fmt.Sprintf("RESUMED %s reset=%s: your usage limit has reset: taco wait", hd["name"], t.Add(-5*time.Minute).UTC().Format(time.RFC3339))
			if out, err := agentGet(e, hd["name"]); err != nil { // F58: only this project's own
				fmt.Fprintf(e.stdout, "FAIL agent-get %s: %s\n", hd["name"], out)
				return exitFail
			}
			if out, err := herdr(e, "agent", "prompt", hd["name"], line); err != nil {
				fmt.Fprintf(e.stdout, "FAIL prompt %s: %s\n", hd["name"], out)
				return exitFail
			}
			fmt.Fprintln(e.stdout, line)
			return exitOK
		}
		time.Sleep(waitPoll)
	}
}

// wallClock is the wall time with no monotonic reading (a var so a test can
// jump it).
var wallClock = func() time.Time { return time.Now().Round(0) }

// suspends are the stretches of wall time this wait did not run (F92), each
// by its earliest possible resume (the pass before it, plus its length) and
// its length.
var suspends []suspend

type suspend struct {
	at time.Time
	d  time.Duration
}

// ago is the age at now of wall time t, less each suspend that came after t:
// a suspend ages nothing, and an age begun after it keeps its wall length.
func ago(now, t time.Time) time.Duration {
	a := now.Sub(t)
	for _, s := range suspends {
		if t.Before(s.at) {
			a -= s.d
		}
	}
	return a
}

// holdWaitLock takes work/scratch/wait.lock for this wait and writes its pid
// there; nil and the holder's pid while another wait holds it (F83).
func holdWaitLock(root string) (*os.File, string) {
	p := filepath.Join(root, "work", "scratch", "wait.lock")
	os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, "?"
	}
	lock := func() bool { return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil }
	if !lock() && !func() bool { time.Sleep(50 * time.Millisecond); return lock() }() { // past status's brief probe
		b, _ := os.ReadFile(p)
		f.Close()
		return nil, or(strings.TrimSpace(string(b)))
	}
	f.Truncate(0)
	f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
	return f, ""
}

// waitPid is the pid of the live wait that holds work/scratch/wait.lock, ""
// when none does.
func waitPid(root string) string {
	p := filepath.Join(root, "work", "scratch", "wait.lock")
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) == nil {
		return ""
	}
	b, _ := os.ReadFile(p)
	return or(strings.TrimSpace(string(b)))
}

// waitOnce is one pass of the loop (coord-design §4): its own state, each
// live unit, the next units. done is true on an event or an error. now is
// the wall time; every age is ago's, less the suspends after it (F92).
func waitOnce(e *env, root string, now time.Time) (int, bool) {
	hd, _ := header(root)
	if superseded(root) {
		return 0, false
	}
	doc := hd["doc"]
	// R.2 (F30): the executive's own usage limit holds the whole pass, since
	// any event would wake it into the limit; at the reset it is woken.
	if t, ok := selfHold(e, root, hd); ok {
		if wallClock().Before(t) {
			return 0, false
		}
		fmt.Fprintf(e.stdout, "RESUMED %s reset=%s: your usage limit has reset: taco wait\n", hd["name"], t.Add(-5*time.Minute).UTC().Format(time.RFC3339))
		return exitOK, true
	}
	re := &env{e.stdin, e.stdout, e.stderr, root, e.getenv}
	settle(e, root, doc)
	if ev := endHandoff(re, root, hd); ev != "" {
		fmt.Fprintln(e.stdout, ev)
		return exitOK, true
	}
	sweepStrays(re, root, hd, now)
	if u := reviewLine(root); u != nil { // G.5: a row or a loop event is the new executive's
		return watchReview(e, root, u, now)
	}
	if superseded(root) { // handed over since the header was read
		return 0, false
	}
	// One rule (F28, F37, F44, F46): a pass that fires nothing prints again the
	// first standing event whose state still holds, with its saved text.
	// R.5 (F34): a conductor's merge hold stops spawns and loop starts as a
	// usage limit does; units still clear and record.
	merge := mergeHeld(e, root, now)
	held, again, againF, row := merge, "", "", ""
	for _, u := range unitLines(root) {
		if t, err := time.Parse("2006-01-02T15:04:05Z", u[5]); u[2] == "-" && err == nil && ago(now, t) < 5*time.Minute {
			continue // F83: a spawn writes its line before its session starts
		}
		l := readUnit(e, root, u, now)
		if l.clear {
			var buf bytes.Buffer
			code := cmdExit(&env{e.stdin, &buf, &buf, root, e.getenv}, []string{u[0], "--end", "--record"})
			var fails []string
			for _, ln := range lines(buf.String()) {
				if strings.HasPrefix(ln, "OK ") {
					fmt.Fprintln(e.stdout, ln)
				} else if strings.HasPrefix(ln, "FAIL ") || strings.HasPrefix(ln, "taco ") {
					fails = append(fails, ln) // a check's FAIL, or a refusal's usage line
				}
			}
			if code == exitOK {
				continue
			}
			if strings.Contains(buf.String(), "OK exit "+u[0]+" ") {
				if liveInCwd(e, root, filepath.Base(root)) != "" {
					continue // F31: record refuses beside a unit live here; retryRecords lands it later
				}
				fmt.Fprintf(e.stdout, "ERROR record %s: %s\n", u[0], strings.Join(fails, "; "))
				return exitFail, true
			}
			l = l.ev(l.cursor, "EXIT", "EXIT "+u[0], strings.Join(fails, "\n"))
		}
		l, limit, dup := watched(e, root, u, l, now)
		if dup != "" {
			fmt.Fprintln(e.stdout, dup)
			return exitFail, true
		}
		held = held || limit
		if l.cursor != mustInt(u[9]) || l.phase != u[6] || l.redirects != u[7] {
			u[6], u[7], u[9] = l.phase, l.redirects, strconv.FormatInt(l.cursor, 10)
			setUnitLine(root, u[0], strings.Join(u, " "))
		}
		ef := filepath.Join(root, "work", "scratch", "event-"+u[0]+".md")
		if l.event != "" {
			out := withAct(root, doc, u, l.event, l.text != "") + "\n"
			if l.text != "" {
				out += l.text + "\n"
			}
			fmt.Fprint(e.stdout, out)
			if l.ask != 0 { // the event the phase holds keeps its file
				os.WriteFile(askMark(root, u[0]), []byte(fmt.Sprintf("%s %d\n", u[3], l.ask)), 0o644)
			} else {
				os.WriteFile(ef, []byte(out), 0o644)
			}
			return exitOK, true
		}
		// F46: a unit whose phase still holds its reported event (no acting
		// record past the cursor: F45) and whose state still holds comes again.
		if b, err := os.ReadFile(ef); err == nil && again == "" && standing(e, u, l.phase) && !bgQuiet(e, u, l.phase, ef, now) {
			again, againF = string(b), ef
		}
	}
	pending, code, stop := retryRecords(e, root, doc)
	if stop {
		return code, true
	}
	nx, msg := nextUnits(root, doc)
	if msg != "" {
		fmt.Fprintln(e.stdout, "ERROR next: "+msg)
		return exitFail, true
	}
	// F21: a key whose row next no longer names (sent back, unticked) goes,
	// so the row's event comes again when it is ready again.
	var seen []string
	for _, k := range strings.Split(hd["seen"], ",") {
		if slices.ContainsFunc(nx, func(n string) bool { return rowKey(n) == k }) {
			seen = append(seen, k)
		}
	}
	if s := strings.Join(seen, ","); s != hd["seen"] {
		setHeader(root, "seen", s)
		hd["seen"] = s
	}
	// G.5: a review is due: no unit or loop starts until it is done, and the
	// rows are the new executive's. It starts at zero unit lines.
	// The header is read again: a record of this pass may have marked it due.
	if superseded(root) {
		return 0, false
	}
	hd, _ = header(root)
	drain := reviewDue(root, doc, hd, pending) != ""
	if drain && !held && len(pending) == 0 && len(unitLines(root)) == 0 {
		return startReview(e, re, root, hd)
	}
	done := false
	for _, n := range nx {
		w := strings.Fields(n)
		switch w[0] {
		case "NEXT":
			if held || drain || slices.Contains(pending, w[1]) {
				continue // F49: a usage limit holds spawns alone; F32: exited, its record not landed
			}
			tier, _ := strings.CutPrefix(w[2], "tier=")
			cwd := "" // F31: a child-only unit starts in the child's checkout
			if len(w) > 3 {
				cwd, _ = strings.CutPrefix(w[3], "cwd=")
			}
			var buf bytes.Buffer
			se := *re
			se.stdout, se.stderr = &buf, &buf
			code := spawnUnit(&se, root, e.getenv("HERDR_WORKSPACE_ID"), w[1], tier, cwd, false, nil, "", "", "")
			for _, ln := range lines(buf.String()) {
				if strings.HasPrefix(ln, "OK ") {
					fmt.Fprintln(e.stdout, ln)
				}
			}
			if code != exitOK && strings.Contains(buf.String(), errHeld) {
				continue // R.5: a merge hold taken since this pass read none
			}
			if code != exitOK {
				fmt.Fprintf(e.stdout, "ERROR spawn %s: %s\n", w[1], lastNonEmpty(buf.String()))
				return exitFail, true
			}
		case "CLOSEOUT", "HUMAN", "GROUP", "HOLD":
			if drain {
				continue
			}
			key := rowKey(n)
			if slices.Contains(seen, key) {
				row = rowAct(n, false) + "\n" // printed again only with nothing live
				continue
			}
			setHeader(root, "seen", strings.Trim(hd["seen"]+","+key, ","))
			fmt.Fprintln(e.stdout, rowAct(n, liveHere(root)))
			return exitOK, true
		case "WAIT":
			done = done || n == "WAIT -: every row is ticked"
		}
	}
	// Each loop (step 4): its events once by <seen>, then, with no unit of
	// this checkout live, a startable row started (lifecycle §9.1 step 2).
	quiet := len(unitLines(root)) == 0
	if superseded(root) {
		return 0, false
	}
	ev, code, loopAgain := loopEvent(e, root, quiet)
	if ev != "" {
		fmt.Fprintln(e.stdout, loopAct(ev))
		return code, true
	}
	if quiet && !merge && !drain && !startNextLoop(e, root, hd["name"]) {
		return exitFail, true
	}
	if again == "" && quiet && loopAgain != "" {
		again = loopAct(loopAgain) + "\n" // F44: with no unit of this checkout live
	}
	// F28: with no unit live, no loop line and no loop started, nothing wait
	// watches can change, so the seen row comes again, not the TIMEOUT. C.1:
	// a merge hold's release is such a change.
	if again == "" && !liveHere(root) {
		again = row
	}
	if again != "" {
		fmt.Fprint(e.stdout, again)
		if againF != "" { // its last print, bgQuiet's clock
			t := time.Now()
			os.Chtimes(againF, t, t)
		}
		return exitOK, true
	}
	if done && len(unitLines(root)) == 0 && len(loopLines(root)) == 0 {
		fmt.Fprintln(e.stdout, "WAIT -: every row is ticked: stop; nothing left to drive")
		return exitUsage, true
	}
	// F63: with nothing live, no loop and no pending record, rows that all
	// WAIT on each other never start: say so now, not at the TIMEOUT.
	if !done && !merge && len(pending) == 0 && len(unitLines(root)) == 0 && len(loopLines(root)) == 0 &&
		!slices.ContainsFunc(nx, func(n string) bool { return !strings.HasPrefix(n, "WAIT ") }) {
		fmt.Fprintf(e.stdout, "STALL: no row can start: %s: taco stop needs-human \"no row can start: <these WAIT lines>\"\n", strings.Join(nx, "; "))
		return exitFail, true
	}
	return 0, false
}

// watched is look l of unit line u with what its taco log alone cannot say: a
// usage hold that stands (limit) or has passed, a stall, a session gone; dup
// is the ERROR line of one session running twice.
func watched(e *env, root string, u []string, l look, now time.Time) (_ look, limit bool, dup string) {
	if h, ok := strings.CutPrefix(l.phase, "hold:"); ok && l.event == "" {
		limit = true
		if t, err := time.Parse(time.RFC3339, h); err != nil || !wallClock().Before(t) { // a reset is a clock time, no age
			l = l.ev(l.cursor, "work", fmt.Sprintf("RESUMED %s reset=%s", u[0], t.Add(-5*time.Minute).UTC().Format(time.RFC3339)), "")
		}
	}
	if l.phase == "stall" && !stalled(e, root, u, now) {
		l.phase = "work" // a commit or a logged act since: the clock restarts
	}
	if l.event == "" && l.phase == "work" && stalled(e, root, u, now) {
		l = l.ev(l.cursor, "stall", fmt.Sprintf("STUCK %s no commit and no logged act for %s", u[0], stuckAge), "")
	}
	if l.event == "" && l.phase != "GONE" {
		if raw, err := agentGet(e, u[1]); err != nil && strings.Contains(raw, "agent_duplicate") {
			return l, limit, "ERROR herdr: " + raw + dupAct(raw, u[2]) // F41: never a GONE, whose --resume starts a third
		} else if err != nil && gone(raw) {
			l = l.ev(l.cursor, "GONE", fmt.Sprintf("GONE %s sid=%s", u[0], u[3]), savedYAML(root, u[0]))
		}
	}
	return l, limit, ""
}

// standing reports that unit line u's reported event, its phase, still holds
// in herdr: VERDICT, IDLE and EXIT with the pane idle or done; DIALOG and PLAN
// with it blocked or done; GONE with it not working or blocked (a resume
// logs SessionStart, an act, which sets work). A STUCK holds while its phase
// does (an act sets work; a stall's clock is restarted by waitOnce).
func standing(e *env, u []string, phase string) bool {
	switch phase {
	case "VERDICT", "IDLE", "EXIT":
		st := agentStatus(e, u[1])
		return st == "idle" || st == "done"
	case "DIALOG", "PLAN":
		st := agentStatus(e, u[1])
		return st == "blocked" || st == "done"
	case "GONE":
		st := agentStatus(e, u[1])
		return st != "working" && st != "blocked"
	case "STUCK", "stall":
		return true
	}
	return false
}

// bgQuiet reports a standing IDLE beside a background task that may still
// wake the unit, printed last less than bgWake ago (F76): it comes again only
// after bgWake from its event file's last print. With no such task, at once.
func bgQuiet(e *env, u []string, phase, ef string, now time.Time) bool {
	if phase != "IDLE" || !lastStop(logPath(e, u[4], u[3])).bg() {
		return false
	}
	fi, err := os.Stat(ef)
	return err == nil && ago(now, fi.ModTime()) < bgWake
}

// rowKey is row n's key in the header's seen=: its words joined, with no
// comma, which splits seen= (F85: a GROUP row's members).
func rowKey(n string) string {
	w := strings.Fields(n)
	return w[0] + ":" + strings.ReplaceAll(strings.Join(w[1:], ""), ",", "+")
}

// dupAct is an agent_duplicate's remedy (F41): close the pane that is not
// the unit line's, or one of the two when neither is.
func dupAct(raw, pane string) string {
	m := regexp.MustCompile(`panes (\S+) and (\S+): one session`).FindStringSubmatch(raw)
	switch {
	case m == nil:
		return ""
	case m[1] == pane:
		return ": herdr pane close " + m[2] + ", then taco wait"
	case m[2] == pane:
		return ": herdr pane close " + m[1] + ", then taco wait"
	}
	return ": keep one, herdr pane close <the other>, then taco wait"
}

func mustInt(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }

// retryRecords retries each record exit --end --record left pending (F32):
// one whose row is ticked (recorded by hand) goes; one that lands prints
// record's OK line. pending is the units still unrecorded; with none of this
// checkout's units live, a failed retry is the ERROR (stop, exit 1).
func retryRecords(e *env, root, doc string) (pending []string, code int, stop bool) {
	fs, _ := filepath.Glob(filepath.Join(root, "work", "scratch", "record-*.args"))
	d, _ := readPlan(abs(root, doc))
	for _, f := range fs {
		unit := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "record-"), ".args")
		if b := d.findOr(unit); b == nil || b.ticked {
			os.Remove(f)
			continue
		}
		args, _ := os.ReadFile(f)
		var buf bytes.Buffer
		if cmdRecord(&env{e.stdin, &buf, &buf, root, e.getenv}, lines(string(args))) == exitOK {
			os.Remove(f)
			for _, ln := range lines(buf.String()) {
				if strings.HasPrefix(ln, "OK ") {
					fmt.Fprintln(e.stdout, ln)
				}
			}
			continue
		}
		if len(unitLines(root)) == 0 {
			fmt.Fprintf(e.stdout, "ERROR record %s: %s\n", unit, lastNonEmpty(buf.String()))
			return nil, exitFail, true
		}
		pending = append(pending, unit)
	}
	return pending, 0, false
}

// endHandoff ends each session the header's handoff= names other than the
// header's own once it is not working (F42): the kick-off architect has
// nothing left to do (ends.md §1 step 3) and holds memory while open (F52).
// R.2 (F22, F28): an entry that is a pane id (a failed start's tab, a resumed
// unit's old tab, a nameless caller) is read once and closed, only while it
// is this project's (its cwd) in its home workspace or a loop's. Each one
// ended prints its OK line and leaves handoff=, as does one gone or another
// project's. R.2 (F29): one whose end fails stays, retried each pass, and is
// raised once as a HANDOFF event, the one returned.
func endHandoff(e *env, root string, hd map[string]string) string {
	if hd["handoff"] == "" || hd["handoff"] == "-" {
		return ""
	}
	var ended []string
	ev := ""
	ws := []string{homeWS(e, root, e.getenv("HERDR_WORKSPACE_ID"))}
	for _, l := range loopLines(root) {
		if len(l) > 2 {
			ws = append(ws, l[2])
		}
	}
	for _, n := range strings.Split(hd["handoff"], ",") {
		mark := filepath.Join(root, "work", "scratch", "event-handoff-"+strings.ReplaceAll(n, ":", "-")+".md")
		pane, why, retry := n, "", false
		var buf bytes.Buffer
		if strings.Contains(n, ":") {
			raw, err := herdr(e, "pane", "get", n)
			var p struct {
				Result struct {
					Pane struct {
						WS     string `json:"workspace_id"`
						Cwd    string `json:"cwd"`
						Agent  string `json:"agent"`
						Status string `json:"agent_status"`
					} `json:"pane"`
				} `json:"result"`
			}
			json.Unmarshal([]byte(raw), &p)
			q := p.Result.Pane
			switch {
			case err != nil:
				retry = !strings.Contains(raw, "pane_not_found")
			case q.Cwd == "" || !ours(root, q.Cwd) || !slices.Contains(ws, q.WS): // never a pane not known to be ours
			case slices.ContainsFunc(unitLines(root), func(u []string) bool { return u[2] == n }): // a live unit's own tab
			case q.Agent != "" && q.Status == "working":
				retry = true
			default:
				scr, _ := herdr(e, "pane", "read", n, "--source", "recent")
				os.WriteFile(filepath.Join(root, "work", "scratch", "last-"+strings.ReplaceAll(n, ":", "-")+".txt"), []byte(scr+"\n"), 0o644)
				if out, err := herdr(e, "pane", "close", n); err != nil {
					retry, why = true, "pane close: "+out
				} else {
					fmt.Fprintf(e.stdout, "OK close %s\n", n)
				}
			}
		} else if n != hd["name"] && n != "" && n != "-" {
			raw, err := agentGet(e, n)
			a := gotAgent(raw)
			pane = a.Pane
			switch {
			case err != nil:
				retry = !gone(raw) // gone, or another project's: nothing of ours to end
			case a.Status == "working" || a.Status == "":
				retry = true
			default:
				// R.1 (F20): its last screen, read before the end; names repeat
				// across runs, so a file left by an earlier run is replaced.
				os.WriteFile(filepath.Join(root, "work", "scratch", "last-"+n+".txt"), []byte(lastMessage(e, "", a.Pane)), 0o644)
				if cmdEnd(&env{e.stdin, &buf, &buf, root, e.getenv}, []string{n, a.Pane}) == exitOK {
					fmt.Fprint(e.stdout, buf.String())
				} else {
					retry, why = true, lastNonEmpty(buf.String())
				}
			}
		} else {
			retry = n == hd["name"]
		}
		if !retry {
			os.Remove(mark)
			ended = append(ended, n)
			continue
		}
		if why != "" && ev == "" && !exists(mark) {
			ev = fmt.Sprintf("HANDOFF %s pane=%s not ended: %s: herdr agent read %s --source visible --lines 60 and answer it by units.md §1; taco wait retries the end each pass", n, or(pane), why, or(pane))
			os.WriteFile(mark, []byte(ev+"\n"), 0o644)
		}
	}
	if len(ended) > 0 {
		editHandoff(root, func(ho []string) []string {
			return slices.DeleteFunc(ho, func(n string) bool { return slices.Contains(ended, n) })
		})
	}
	return ev
}

// strayGrace is how long an idle agent of this project with no line stays
// unclaimed before sweepStrays hands it to endHandoff (a var so the tests
// sweep at once); strayAt is each one's first sighting in this wait.
var (
	strayGrace = dialogAfter
	strayAt    map[string]time.Time
)

// sweepStrays adds to handoff= each agent of this project that no inventory
// line, header name or handoff= entry names (R.2, F22: herdr-loop.md §0 at
// taco-harness b01f254^, "no pane outlives its unit"), once it has read idle
// or done for strayGrace: named under this checkout's prefix, in its home
// workspace, its cwd this project's (F58), and not the wait's own pane.
func sweepStrays(e *env, root string, hd map[string]string, now time.Time) {
	pfx, msg := prefixOf(root, readObj(filepath.Join(root, projectJSON)))
	agents, err := agentList(e)
	if msg != "" || err != nil {
		return
	}
	known := append(strings.Split(hd["handoff"], ","), hd["name"], e.getenv("HERDR_PANE_ID"))
	for _, u := range unitLines(root) {
		known = append(known, u[1], u[2])
	}
	ws := homeWS(e, root, e.getenv("HERDR_WORKSPACE_ID"))
	seen := map[string]bool{}
	for _, a := range agents {
		if !strings.HasPrefix(a.Name, pfx+"-") || a.WS != ws || !ours(root, a.Cwd) || slices.Contains(known, a.Name) || slices.Contains(known, a.Pane) || a.Status != "idle" && a.Status != "done" {
			continue
		}
		seen[a.Name] = true
		t, ok := strayAt[a.Name]
		if !ok {
			t, strayAt[a.Name] = now, now
		}
		if ago(now, t) >= strayGrace {
			addHandoff(root, a.Name)
			delete(strayAt, a.Name)
		}
	}
	for n := range strayAt {
		if !seen[n] {
			delete(strayAt, n)
		}
	}
}

// selfHold is the end of the hold (its reset plus five minutes) while the
// header's own session's last act is a usage-limit StopFailure (R.2, F30: the
// executive's own limit, held as a unit's is; lifecycle.md §3 at taco-harness
// b01f254^). A notice whose reset cannot be read holds an hour, after which
// the resume's prompt meets the limit again or goes on.
func selfHold(e *env, root string, hd map[string]string) (time.Time, bool) {
	sid := hd["sid"]
	if !sessionID.MatchString(sid) {
		return time.Time{}, false
	}
	recs := readLog(logPath(e, root, sid))
	for i := len(recs) - 1; i >= 0; i-- {
		r := recs[i]
		if !r.acts() {
			continue
		}
		er, _ := r.F["error"].(string)
		if !r.is("StopFailure") || !strings.Contains(er, "limit") {
			return time.Time{}, false
		}
		reset, ok := usageResetAt(transcriptLast(e, sid), r.at)
		if !ok {
			reset = r.at.Add(55 * time.Minute)
		}
		return reset.Add(5 * time.Minute), true
	}
	return time.Time{}, false
}

// mergeHoldAge bounds a merge hold (R.5, F34): a merge unit's merge, boards
// and push take minutes, so a hold this old is a crashed merge's.
const mergeHoldAge = 2 * time.Hour

// holdAgent is a hold line's <name> field (M-fixof, F35): no herdr agent has
// it, so every reader that asks herdr reads the line's session as gone.
const holdAgent = "taco-hold"

// holdSettle is how long the take's conditions must stand, its lines in
// place, before it reports the hold: past a pass of the child's wait that
// read its rows before the lines landed and is still starting a spawn, whose
// precondition fetches before it writes the line (old spawn.go l.287, l.368)
// (a var so the tests settle fast).
var holdSettle = 2 * time.Minute

// isHold reports a merge hold line's fields (M-fixof, F35):
// `hold taco-hold - <holder> <repo> <time> GONE 0 <pane> 0`, a unit line to
// every build of taco, the old pins' included.
func isHold(f []string) bool { return len(f) == 10 && f[0] == "hold" && f[1] == holdAgent }

// mergeHold is inventory b's merge hold (R.5, F34: a conductor's merge unit
// acts in this checkout) as {hold, <holder>, <pane>, <time>}; nil when none.
func mergeHold(b string) []string {
	for _, l := range strings.Split(b, "\n") {
		if f := strings.Fields(l); isHold(f) {
			return []string{"hold", f[3], f[8], f[5]}
		}
	}
	return nil
}

// withoutHold is inventory b with no hold line.
func withoutHold(b string) string {
	var out []string
	for _, l := range lines(b) {
		if !isHold(strings.Fields(l)) {
			out = append(out, l)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

// holdLines is the hold's lines for child c: one for c and one for each of
// its children, the repos its rows can write (next.go's unitRepos), so that
// next WAITs every unit row there, a child-only row's too (F35).
func holdLines(c, name, pane, t string) string {
	repos := []string{filepath.Base(c)}
	for _, k := range children(readObj(filepath.Join(c, projectJSON)), c) {
		repos = append(repos, filepath.Base(k))
	}
	slices.Sort(repos[1:])
	out := ""
	for _, r := range slices.Compact(repos) {
		out += fmt.Sprintf("hold %s - %s %s %s GONE 0 %s 0\n", holdAgent, name, r, t, pane)
	}
	return out
}

// mergeHeld reports a merge hold standing on root's spawns. A hold whose
// holder's pane herdr no longer has, or holds no agent, or that is
// mergeHoldAge old, is released here with an OK line saying why, so a
// crashed merge never freezes the project.
func mergeHeld(e *env, root string, now time.Time) bool {
	b, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "executive.md"))
	h := mergeHold(string(b))
	if h == nil {
		return false
	}
	why := ""
	if t, err := time.Parse("2006-01-02T15:04:05Z", h[3]); err != nil || now.Sub(t) >= mergeHoldAge {
		why = "older than " + mergeHoldAge.String()
	} else if raw, err := herdr(e, "pane", "get", h[2]); err != nil && strings.Contains(raw, "pane_not_found") {
		why = "its pane is gone"
	} else if err == nil {
		var p struct {
			Result struct {
				Pane struct{ Agent string } `json:"pane"`
			} `json:"result"`
		}
		if json.Unmarshal([]byte(raw), &p) == nil && p.Result.Pane.Agent == "" {
			why = "its pane holds no agent"
		}
	}
	if why == "" {
		return true
	}
	editInv(root, func(b string) (string, bool) {
		return withoutHold(b), slices.Equal(mergeHold(b), h)
	})
	fmt.Fprintf(e.stdout, "OK hold released: %s pane=%s since %s: %s\n", h[1], h[2], h[3], why)
	return false
}

// stillUnder is why child c, its hold lines in place and no unit line left,
// is not yet still: a record still to land, a row its executive acts on (a
// close-out, a developer row or a group: next names it, hold lines or no), a
// tracked change, or a HEAD not level with its upstream (a record committed
// and not pushed); "" when nothing in it acts.
func stillUnder(e *env, c string) string {
	if p, _ := filepath.Glob(filepath.Join(c, "work", "scratch", "record-*.args")); len(p) > 0 {
		return "a record is still to land (" + filepath.Base(p[0]) + ")" // exit writes it before it drops the line
	}
	if hd, _ := header(c); hd["doc"] != "" {
		nx, _ := nextUnits(c, hd["doc"])
		for _, n := range nx {
			if !strings.HasPrefix(n, "WAIT ") {
				return "its executive's next act stands (" + n + ")"
			}
		}
	}
	if gitOut(c, "status", "--porcelain", "--untracked-files=no") != "" {
		return "the checkout has tracked changes"
	}
	if h := gitOut(c, "rev-parse", "HEAD"); h == "" || h != gitOut(c, "rev-parse", "@{u}") {
		return "the checkout is not level with its upstream"
	}
	return ""
}

// startWatch starts `taco hold <c> --watch` detached, its lines appended to
// c's work/scratch/hold-watch.log (a var so the tests start none).
var startWatch = func(e *env, c string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(c, "work", "scratch", "hold-watch.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := exec.Command(self, "hold", c, "--watch")
	cmd.Dir, cmd.Stdout, cmd.Stderr = e.cwd, f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// cmdHold is `taco hold <project> [--release]` (R.5, F34), a conductor's merge
// unit's hold on the spawns of a child that runs its own TACO run.
//
// M-fixof (F35): the hold is lines every build of taco already honors, the
// old pins' (6877126, 2e2a4c0) included, and it never stops the child's
// wait. Its lines go in first, under executive.lock, beside the units still
// live: from then next.go WAITs every unit row of the repos they name ("unit
// hold is live in <repo>"), so the pass that clears the live unit spawns
// none after it, and no loop starts (no unit line, no loop start). The lines
// raise no event: their session is gone to herdr and already reads GONE. The
// take then waits, its lines rewritten each poll, until the child's own wait
// has cleared every unit line (a finished unit is never the boundary: the
// unit's own commit stays last), its records have landed and the checkout is
// clean and level (stillUnder), all of it standing holdSettle. A new-pin
// setUnitLine refuses a new line under the lines. --release drops the
// caller's own lines; the detached --watch releases them gone stale.
func cmdHold(e *env, args []string) int {
	fs := flag.NewFlagSet("hold", flag.ContinueOnError)
	release := fs.Bool("release", false, "drop this session's hold")
	watch := fs.Bool("watch", false, "the take's own, detached: release a stale hold; exit with no hold")
	timeout := fs.Int("timeout", 6600, "`<s>`: give up after this many seconds with a unit still live")
	pos, code, stop := parse(e, "hold", fs, args, 1, 1)
	if stop {
		return code
	}
	c := abs(e.cwd, pos[0])
	if !exists(filepath.Join(c, projectJSON)) {
		return usage(e, "hold", "no "+projectJSON+" in "+c+": hold a project that runs its own TACO run")
	}
	if *watch {
		for mergeHeld(e, c, wallClock()) {
			time.Sleep(waitPoll)
		}
		return exitOK
	}
	pane := e.getenv("HERDR_PANE_ID")
	if pane == "" {
		return usage(e, "hold", "no HERDR_PANE_ID: run taco hold from the merge unit's own session")
	}
	if *release {
		var h []string
		if err := editInv(c, func(b string) (string, bool) {
			h = mergeHold(b)
			return withoutHold(b), h != nil && h[2] == pane
		}); err != nil {
			fmt.Fprintln(e.stdout, "FAIL hold: "+err.Error())
			return exitFail
		}
		switch {
		case h == nil:
			fmt.Fprintf(e.stdout, "OK hold %s: none held\n", c)
		case h[2] != pane:
			fmt.Fprintf(e.stdout, "FAIL hold: %s pane=%s holds %s, not this session\n", h[1], h[2], c)
			return exitFail
		default:
			fmt.Fprintf(e.stdout, "OK hold released: %s pane=%s since %s\n", h[1], h[2], h[3])
		}
		return exitOK
	}
	name := "-"
	if agents, err := agentList(e); err == nil {
		for _, a := range agents {
			if a.Pane == pane && a.Name != "" {
				name = a.Name
			}
		}
	}
	if *timeout < 0 {
		return badUsage(e, "hold", "hold", "--timeout is a count of seconds")
	}
	os.Remove(filepath.Join(c, "work", "scratch", "event-hold.md")) // no standing event comes again for the lines
	deadline, said, since, how := time.Now().Add(time.Duration(*timeout)*time.Second), "", time.Time{}, ""
	for {
		mergeHeld(e, c, wallClock())
		why, other, t := "", false, now()
		if err := editInv(c, func(b string) (string, bool) {
			if h := mergeHold(b); h != nil && h[2] != pane {
				why, other = fmt.Sprintf("%s pane=%s holds it since %s", h[1], h[2], h[3]), true
				return "", false
			}
			if u := unitLinesOf(b); len(u) > 0 {
				why = fmt.Sprintf("unit %s is live as %s", u[0][0], u[0][1])
			}
			return withoutHold(b) + holdLines(c, name, pane, t), true
		}); err != nil {
			fmt.Fprintln(e.stdout, "FAIL hold: "+err.Error())
			return exitFail
		}
		if how == "" && !other {
			// The watch from the lines' first write: a take that dies before
			// its OK leaves them to it, since an old wait never releases them.
			how = "its wait spawns nothing under the lines"
			if err := startWatch(e, c); err != nil {
				how += "; no watch started (" + err.Error() + "): release it in every exit path"
			}
		}
		if why == "" {
			why = stillUnder(e, c)
		}
		switch {
		case why != "":
			since = time.Time{}
		case since.IsZero():
			since = time.Now()
		}
		if why == "" && time.Since(since) < holdSettle {
			why = fmt.Sprintf("settling %s: a pass of its wait that read no hold may still be starting a spawn", holdSettle)
		}
		if why == "" {
			fmt.Fprintf(e.stdout, "OK hold %s by %s pane=%s at %s (%s): release it by taco hold %s --release\n", c, name, pane, t, how, pos[0])
			return exitOK
		}
		if !time.Now().Before(deadline) {
			if !other {
				editInv(c, func(b string) (string, bool) { h := mergeHold(b); return withoutHold(b), h != nil && h[2] == pane })
			}
			fmt.Fprintf(e.stdout, "FAIL hold: %s: %s; run taco hold again\n", c, why)
			return exitFail
		}
		if why != said {
			fmt.Fprintf(e.stdout, "WAIT hold %s: %s\n", c, why)
			said = why
		}
		time.Sleep(waitPoll)
	}
}

// settle is wait's own state (C68): a line whose unit is ticked and whose
// session has ended goes, and a kickoff or baseline with no line. R.3 (F31):
// a child unit's kickoff, in that child's kickoff dir, goes too once no line
// names it, here or in the child's own inventory, when its unit is one of
// doc's (a child unit ended apart from its exit, whose --end alone deleted it).
func settle(e *env, root, doc string) {
	d, _ := readPlan(abs(root, doc))
	var live []string
	for _, u := range unitLines(root) {
		if b := d.findOr(u[0]); b != nil && b.ticked && !isReview(u) && agentStatus(e, u[1]) == "gone" {
			dropUnitLine(root, u[0])
			continue
		}
		live = append(live, u[0])
	}
	named := func(n string, ids []string) bool {
		return slices.ContainsFunc(ids, func(u string) bool { return n == u || strings.HasPrefix(n, u+"-") })
	}
	m, _ := filepath.Glob(filepath.Join(root, "work", "scratch", "kickoff-*.md"))
	b, _ := filepath.Glob(filepath.Join(root, "work", "scratch", "baseline-*.txt"))
	for _, f := range append(m, b...) {
		n := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(filepath.Base(f), "kickoff-"), "baseline-"), ".md"), ".txt")
		if !named(n, live) {
			os.Remove(f)
		}
	}
	if d == nil {
		return
	}
	var ids []string
	for _, b := range d.blocks {
		ids = append(ids, b.id)
	}
	pj := readObj(filepath.Join(root, projectJSON))
	for k, c := range children(pj, root) {
		kdir, _ := asMap(asMap(pj["child_harness"])[k])["kickoff_dir"].(string)
		if !relDir.MatchString(kdir) || strings.Contains("/"+kdir+"/", "/../") {
			kdir = filepath.Join("work", "scratch")
		}
		keep := slices.Clone(live)
		for _, u := range unitLines(c) {
			keep = append(keep, u[0])
		}
		ks, _ := filepath.Glob(filepath.Join(c, kdir, "kickoff-*.md"))
		for _, f := range ks {
			n := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "kickoff-"), ".md")
			if k, _ := os.ReadFile(f); named(n, ids) && !named(n, keep) && strings.Contains(string(k), " of "+doc) { // this run's, never the child's own
				os.Remove(f)
			}
		}
	}
}

// briefPath is a work/scratch/ path, as a doc's Brief: line names its brief.
var briefPath = regexp.MustCompile(`work/scratch/[A-Za-z0-9._-]+(?:/[A-Za-z0-9._-]+)*`)

// clearRun is the kick-off's clear of the previous run's scratch (R.3, F24:
// lifecycle.md §6 step 1 at taco-harness b01f254^, "Clear the previous run's
// scratch … delete the files"), once its preconditions hold, so no unit line
// stands: settle's lineless kickoffs and baselines, here and in each child,
// for hd's doc; each last-*.txt, all read by now but the old executive's,
// which the caller reads next; each event-*.md; each sendback-*.md and
// pr-*.md; and the brief the old doc's Brief: line names in work/scratch/,
// unless doc names it too. Kept: a live loop's sendback-<run> and pr-<run>*,
// and the raised-once mark of a handoff= tab the new header carries.
func clearRun(e *env, root, doc string, hd map[string]string) {
	settle(e, root, or(hd["doc"]))
	s := filepath.Join(root, "work", "scratch")
	var loops []string
	for _, l := range loopLines(root) {
		if len(l) > 1 {
			loops = append(loops, l[1])
		}
	}
	keep := []string{"last-" + hd["name"] + ".txt"}
	for _, x := range strings.Split(hd["handoff"], ",") {
		if strings.Contains(x, ":") {
			keep = append(keep, "event-handoff-"+strings.ReplaceAll(x, ":", "-")+".md")
		}
	}
	var old []string
	for _, g := range []string{"last-*.txt", "event-*.md", "sendback-*.md", "pr-*.md"} {
		m, _ := filepath.Glob(filepath.Join(s, g))
		old = append(old, m...)
	}
	for _, f := range old {
		b := filepath.Base(f)
		run, isRun := strings.CutPrefix(strings.TrimSuffix(b, ".md"), "sendback-")
		if !isRun {
			run, isRun = strings.CutPrefix(strings.TrimSuffix(b, ".md"), "pr-")
		}
		if slices.Contains(keep, b) || isRun && slices.ContainsFunc(loops, func(r string) bool { return run == r || strings.HasPrefix(run, r+"-") }) {
			continue
		}
		os.Remove(f)
	}
	if hd["doc"] == "" || hd["doc"] == doc {
		return
	}
	ob, _ := os.ReadFile(abs(root, hd["doc"]))
	nb, _ := os.ReadFile(abs(root, doc))
	if _, l, ok := strings.Cut("\n"+string(ob), "\nBrief:"); ok {
		l, _, _ = strings.Cut(l, "\n\n")
		for _, p := range briefPath.FindAllString(l, -1) {
			p = strings.TrimRight(p, ".") // a sentence's full stop
			if !strings.Contains(string(nb), p) && !strings.Contains("/"+p+"/", "/../") && filepath.Base(p) != "executive.md" {
				os.Remove(filepath.Join(root, p))
			}
		}
	}
}
