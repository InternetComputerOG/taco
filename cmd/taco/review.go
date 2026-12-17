package main

// The automatic review and refresh. A trigger, the header's
// due=, makes taco wait start a review architect at zero unit lines. While it
// reviews it has an inventory line, `review <prefix>-architect-r<n> …`, which
// every reader of the inventory takes for a live unit of this checkout: no
// unit or loop starts, no record lands and no other session commits. The
// architect ends its review by `taco spawn refresh executive <doc>`, which
// rewrites the header; the old executive's wait then only watches, until the
// new executive's first wait takes the lock over. The header keys: cleared=
// (units recorded since the executive's start), due= (count, phase, asked or
// context),
// reviews= (this refresh's review starts), takeover= (the old executive's
// sid, until the new one's first wait), reviewed= (the <sid>,<pane> of the
// architect whose review ended).

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const reviewID = "review"

// reviewMax is the starts one refresh gives its review: the first and one
// restart. After them the fresh executive starts with no review.
const reviewMax = 2

var (
	takeoverGrace = 3 * time.Minute  // a new executive's start, trust dialog included, and its first turn
	lockPatience  = 30 * time.Second // a new executive's first wait, for the old one's to let go
)

// isReview reports unit line u's fields as the review architect's.
func isReview(u []string) bool {
	return len(u) == 10 && u[0] == reviewID && strings.Contains(u[1], "-architect-r")
}

// reviewLine is root's review line, nil when no review is open.
func reviewLine(root string) []string {
	for _, u := range unitLines(root) {
		if isReview(u) {
			return u
		}
	}
	return nil
}

// refreshUnits is project.json's refresh_units: the cleared units that bring
// a review (absent 20, 0 never).
func refreshUnits(root string) int {
	if v, ok := readObj(filepath.Join(root, projectJSON))["refresh_units"].(float64); ok {
		return int(v)
	}
	return 20
}

// refreshContext is project.json's refresh_context: the executive's context,
// in tokens, that brings a review (absent is 400000, 0 never).
func refreshContext(root string) int64 {
	if v, ok := readObj(filepath.Join(root, projectJSON))["refresh_context"].(float64); ok {
		return int64(v)
	}
	return 400000
}

// contextDue marks the review due by context when nothing else has and the
// executive's last ctx is at refresh_context or past it.
func contextDue(e *env, root string, hd map[string]string) {
	sid, c := headerSid(hd), refreshContext(root)
	if hd["due"] != "" || sid == "" || c <= 0 || unitCtx(e, []string{"", "", "", sid, root}) < c {
		return
	}
	setHeader(root, "due", "context")
	hd["due"] = "context"
}

// clearedUnit counts a recorded unit of phase in the header and marks what it
// makes due: a `Refresh:` phase it leaves no unit of, or the count, unless
// five or fewer units of the phase are left, which then run first (the count
// is read again at each record). d is the doc before the tick. rec
// (<unit>@<at>) names the record: cleared=, due= and rec= are one header
// edit, skipped when rec= already names it, so a record's retry counts once.
func clearedUnit(root string, d *planDoc, unit, phase, rec string) {
	left := 0
	for _, b := range d.blocks {
		if b.phase == phase && b.unit() && !b.ticked && b.id != unit {
			left++
		}
	}
	max := refreshUnits(root)
	editInv(root, func(b string) (string, bool) {
		h, rest, _ := strings.Cut(b, "\n")
		w := strings.Fields(h)
		hv := func(k string) string {
			for _, x := range w {
				if v, ok := strings.CutPrefix(x, k+"="); ok {
					return v
				}
			}
			return ""
		}
		if !strings.HasPrefix(h, "# executive ") || hv("rec") == rec {
			return "", false
		}
		n, _ := strconv.Atoi(hv("cleared"))
		due := hv("due")
		w = headerSet(w, "cleared", strconv.Itoa(n+1))
		switch {
		case d.refresh[phase] && left == 0:
			w = headerSet(w, "due", "phase")
		case due == "" && max > 0 && n+1 >= max && (left == 0 || left > 5):
			w = headerSet(w, "due", "count")
		}
		w = headerSet(w, "rec", rec)
		return strings.Join(w, " ") + "\n" + rest, true
	})
}

// reviewDue is why a review is due ("" when none is): the header's due=,
// while a unit of doc is left to spawn, a loop line stands, or (a
// conductor's) doc is the ledger and a build order row is
// planned. A count due is dropped by refresh_units 0, a context due by
// refresh_context 0.
func reviewDue(root, doc string, hd map[string]string, pending []string) string {
	if hd["due"] == "" || hd["due"] == "count" && refreshUnits(root) <= 0 || hd["due"] == "context" && refreshContext(root) <= 0 {
		return ""
	}
	if len(loopLines(root)) > 0 {
		return hd["due"]
	}
	if rs, _ := nextRuns(root); doc == "work/ledger.md" && len(rs) > 0 && rs[0] != "WAIT -: no planned row" {
		return hd["due"]
	}
	d, _ := readPlan(abs(root, doc))
	if d == nil {
		return ""
	}
	for _, b := range d.blocks {
		if b.unit() && !b.ticked && unitLine(root, b.id) == nil && !slices.Contains(pending, b.id) {
			return hd["due"]
		}
	}
	return ""
}

// askReview is `taco wait --refresh`: the developer's
// /request-review-and-refresh marks the review due, for the live wait, or the
// next one, to start.
func askReview(e *env, root string) int {
	hd, _ := header(root)
	if hd["doc"] == "" {
		return usage(e, "wait", "no executive header naming its doc=: nothing to refresh")
	}
	if u := reviewLine(root); u != nil {
		fmt.Fprintf(e.stdout, "OK refresh: %s in pane %s already reviews this run\n", u[1], u[2])
		return exitOK
	}
	if reviewDue(root, hd["doc"], map[string]string{"due": "asked"}, nil) == "" {
		fmt.Fprintln(e.stdout, "FAIL refresh: no unit of "+hd["doc"]+" is left to spawn, no loop runs and no row is planned: nothing to review")
		return exitFail
	}
	setHeader(root, "due", "asked")
	fmt.Fprintln(e.stdout, "OK refresh asked: taco wait starts the review once no unit is live; run taco wait if none is")
	return exitOK
}

// startReview is wait's start of a due review. A start that fails twice is
// the refresh's second failure.
func startReview(e, re *env, root string, hd map[string]string) (int, bool) {
	act := "taco spawn refresh executive " + hd["doc"]
	if n, _ := strconv.Atoi(hd["reviews"]); n >= reviewMax {
		fmt.Fprintln(e.stdout, "ERROR refresh: the review failed to start twice: "+act+" (the fresh executive, with no review; it writes the step-log line), then end your turn")
		return exitFail, true
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".claude", "skills", "architect", "SKILL.md")); !bytes.Contains(b, []byte("review-and-refresh")) {
		setHeader(root, "due", "") // said once
		fmt.Fprintln(e.stdout, "OK refresh skipped: .claude/skills/architect/SKILL.md has no review-and-refresh mode (taco update installs it); the run goes on unreviewed")
		return 0, false
	}
	var buf bytes.Buffer
	se := *re
	se.stdout, se.stderr = &buf, &buf
	if spawnReview(&se, root, e.getenv("HERDR_WORKSPACE_ID"), hd["doc"]) != exitOK {
		if strings.Contains(buf.String(), errHeld) {
			return 0, false // a merge hold taken since this pass read none
		}
		if h, _ := header(root); h["reviews"] == hd["reviews"] { // refused before its count: still a failed start
			setHeader(root, "reviews", strconv.Itoa(int(mustInt(hd["reviews"]))+1))
		}
		fmt.Fprintf(e.stdout, "ERROR refresh: %s: taco wait (it tries the start once more)\n", lastNonEmpty(buf.String()))
		return exitFail, true
	}
	for _, ln := range lines(buf.String()) {
		fmt.Fprintln(e.stdout, ln)
	}
	return watchReview(e, root, reviewLine(root), time.Now())
}

// spawnReview is `taco spawn refresh architect <doc>`: the review architect
// started, at zero unit lines, under its own line. Beside a review line it is
// the one restart: that architect's screen is saved and its pane closed first
// (a close, since a dialog takes no /exit).
func spawnReview(e *env, root, ws, doc string) int {
	bad := func(m string) int { return usage(e, "spawn", m) }
	hd, hn := header(root)
	if hd["doc"] == "" || hd["doc"] != doc {
		return bad("refresh architect takes the doc the header's doc= names (" + or(hd["doc"]) + ")")
	}
	if hd["takeover"] != "" {
		return refuse(e, "refresh", hd["name"]+" is taking this run over: no review starts before its first taco wait")
	}
	pfx, msg := prefixOf(root, readObj(filepath.Join(root, projectJSON)))
	if msg != "" {
		return bad(msg)
	}
	name := fmt.Sprintf("%s-architect-r%d", pfx, hn+1)
	if !agentName.MatchString(name) {
		return bad(fmt.Sprintf("name `%s` is not a herdr name (at most 32 of [a-z0-9_-])", name))
	}
	pane := "-"
	if raw, err := agentGet(e, hd["name"]); err == nil {
		pane = or(gotAgent(raw).Pane)
	}
	old := reviewLine(root)
	if mine := e.getenv("HERDR_PANE_ID"); old != nil && mine != "" && mine != pane {
		return refuse(e, "refresh", "a review is open: only "+hd["name"]+" (pane "+pane+") restarts it")
	}
	for _, u := range unitLines(root) {
		if !isReview(u) {
			return refuse(e, "refresh", "unit "+u[0]+" still has a line: a review starts once no unit is live (taco wait --refresh asks for it)")
		}
	}
	if p, _ := filepath.Glob(filepath.Join(root, "work", "scratch", "record-*.args")); len(p) > 0 {
		return refuse(e, "refresh", "a record is still to land ("+filepath.Base(p[0])+")")
	}
	n, _ := strconv.Atoi(hd["reviews"])
	if n >= reviewMax {
		return refuse(e, "refresh", "this refresh's review failed twice: taco spawn refresh executive "+doc)
	}
	flags, err := sessionFlags(root, "architect")
	tl := roleTools(e, "architect", root)
	if err == nil {
		if i := slices.Index(flags, "--permission-mode"); i >= 0 {
			flags[i+1] = "auto" // no plan mode: the review's output is the adapted doc
		}
		flags, err = leanFlags(e, flags, "architect", grant(e, root, "", root), root, tl)
	}
	if err != nil {
		return bad(err.Error())
	}
	if why := closeReview(e, root, old); why != "" {
		return refuse(e, "refresh", why)
	}
	if line := herdrReady(e, name); line != "" {
		fmt.Fprintln(e.stdout, line)
		return exitFail
	}
	ws = homeWS(e, root, ws)
	sid := newSID()
	phase := "new" // watchReview tells the old executive once
	if old != nil {
		phase = "work"
	}
	line := func(pane, started string) error {
		return setUnitLine(root, reviewID, fmt.Sprintf("%s %s %s %s %s %s %s 0 - 0", reviewID, name, pane, sid, filepath.Base(root), started, phase))
	}
	for _, f := range []string{scratchOf(root, "event", reviewID), scratchOf(root, "last", reviewID), scratchOf(root, "yaml", reviewID), askMark(root, reviewID)} {
		os.Remove(f)
	}
	if err := line("-", now()); err != nil { // before the start, so no reader sees the checkout idle
		return refuse(e, "line", err.Error())
	}
	setHeader(root, "reviews", strconv.Itoa(n+1))
	p, _, started, step, why := startSession(e, start{name: name, tier: "architect", ws: ws, cwd: root, sid: sid, flags: flags, remote: true, root: root,
		ap:     fmt.Sprintf("An executive named %s in pane %s is idle: it answers your questions and directs nothing. You are the one session acting on this run: the taco hooks let you write and commit the run's doc and the ledger, and nothing else.", hd["name"], pane) + sentences23(e) + tl.told(),
		prompt: fmt.Sprintf("/architect review-and-refresh %s --old %s", doc, hd["name"])})
	if step != "" {
		why += closeFailed(e, root, p)
		if agentStatus(e, name) == "gone" {
			dropUnitLine(root, reviewID)
			if h, _ := header(root); h["due"] == "" { // one opened by hand holds spawns as a wait-started one does
				setHeader(root, "due", "asked")
			}
		} else {
			line(p, now()) // a pane left open is watched, never a second start beside it
		}
		fmt.Fprintf(e.stdout, "FAIL %s pane=%s sid=%s: %s\n", step, p, sid, why)
		return exitFail
	}
	if err := line(p, started); err != nil {
		return refuse(e, "line", err.Error())
	}
	fmt.Fprintf(e.stdout, "OK spawn %s pane=%s sid=%s repo=%s started=%s tier=architect%s\n", name, p, sid, filepath.Base(root), started, tl.note())
	return exitOK
}

// closeReview saves review line u's last screen and closes its pane, then
// waits for herdr to drop its agent; "" when it is gone (or u is nil). One at
// work is not closed, unless its event was a stall: it went on since.
func closeReview(e *env, root string, u []string) string {
	if u == nil {
		return ""
	}
	raw, err := agentGet(e, u[1])
	if err != nil {
		if gone(raw) {
			return ""
		}
		return "agent-get " + u[1] + ": " + raw
	}
	pane := gotAgent(raw).Pane
	// herdr reads a pane working under a dialog while a background agent runs,
	// so one its log still holds at a dialog (no act past it) is at rest.
	cur := mustInt(u[9])
	atDialog := u[6] == "DIALOG" && !slices.ContainsFunc(readLog(logPath(e, u[4], u[3])), func(r logRec) bool { return r.end > cur && r.acts() })
	if gotAgent(raw).Status == "working" && u[6] != "STUCK" && u[6] != "stall" && !atDialog {
		return u[1] + " is working: taco wait watches it"
	}
	draftWait(e, pane)
	os.WriteFile(filepath.Join(root, "work", "scratch", "last-"+u[1]+".txt"), []byte(lastMessage(e, u[3], pane)), 0o644)
	if out, err := herdr(e, "pane", "close", pane); err != nil {
		return "pane close " + pane + ": " + out
	}
	for i := 0; i < 25; i++ {
		if agentStatus(e, u[1]) == "gone" {
			return ""
		}
		time.Sleep(200 * time.Millisecond)
	}
	return u[1] + " is still live after its pane " + pane + " closed"
}

// watchReview is a wait's pass while review line u stands: that session
// alone is read, as a unit is, so a row or a loop event waits for the new
// executive. Its failures end with the refresh's act: one restart, then the
// fresh executive with no review.
func watchReview(e *env, root string, u []string, now time.Time) (int, bool) {
	if u == nil {
		return 0, false
	}
	if t, err := time.Parse("2006-01-02T15:04:05Z", u[5]); u[2] == "-" && err == nil && ago(now, t) < 5*time.Minute {
		return 0, false // its start is under way
	}
	// A wait killed in the start left pane -, and a herdr restart may move the
	// session: the pane is the live agent's.
	if raw, err := agentGet(e, u[1]); err == nil && gotAgent(raw).Pane != "" && gotAgent(raw).Pane != u[2] {
		if u[2] = gotAgent(raw).Pane; !keepReview(root, u) {
			return 0, false
		}
	}
	hd, _ := header(root)
	if u[6] == "new" {
		u[6] = "work"
		if !keepReview(root, u) {
			return 0, false
		}
		// no turn of the executive's for a re-arm; the wait goes on
		// watching the review, and its asks reach the executive by prompt.
		fmt.Fprintf(e.stdout, "OK refresh %s pane=%s (%s): this architect reviews the run and hands it to a fresh executive; the wait watches it: act on nothing (no write, commit, spawn or close), answer what it asks in plain text\n", u[1], u[2], or(hd["due"]))
		return 0, false
	}
	l := readUnit(e, root, u, now)
	if l.clear { // a review ends by its hand-off alone
		l.clear = false
		l = l.ev(l.cursor, "IDLE", "IDLE "+reviewID, tail(gateMsg(e, root, u, nil), 20))
	}
	if strings.Contains(l.event, "usage limit, reset unknown") {
		l.event, l.text, l.phase = "", "", "hold:"+now.Add(time.Hour).UTC().Format(time.RFC3339)
	}
	l, _, dup := watched(e, root, u, l, now)
	if dup != "" {
		fmt.Fprintln(e.stdout, dup)
		return exitFail, true
	}
	u[6], u[9] = l.phase, strconv.FormatInt(l.cursor, 10)
	if !keepReview(root, u) {
		return 0, false // handed over, or restarted, during this read
	}
	ef := scratchOf(root, "event", reviewID)
	if l.event == "" {
		if b, err := os.ReadFile(ef); err == nil && standing(e, u, l.phase) {
			fmt.Fprint(e.stdout, string(b))
			t := time.Now()
			os.Chtimes(ef, t, t)
			return exitOK, true
		}
		return 0, false
	}
	out := l.event + ": "
	n, _ := strconv.Atoi(hd["reviews"])
	switch {
	case strings.HasPrefix(l.event, "RESUMED "):
		out += fmt.Sprintf(`herdr agent prompt %s "Your usage limit has reset: continue the review.", then taco wait`, u[1])
	case strings.HasPrefix(l.event, "DIALOG "): // a dialog to answer, or an approved call that runs long: no failure
		out += fmt.Sprintf("herdr agent read %s --source visible --lines 60, answer a dialog there by units.md §1, then taco wait", u[1])
	case n < reviewMax:
		out += "the review failed: taco spawn refresh architect " + hd["doc"] + " (it closes this one and starts the review once more), then taco wait"
	default:
		out += "the review failed twice: taco spawn refresh executive " + hd["doc"] + " (it closes this one and starts the fresh executive with no review; it writes the step-log line), then taco wait, which only watches its start"
	}
	out += "\n"
	if l.text != "" {
		out += l.text + "\n"
	}
	fmt.Fprint(e.stdout, out)
	if l.ask != 0 { // a subagent's dialog, which leaves the line's phase alone
		os.WriteFile(askMark(root, reviewID), []byte(fmt.Sprintf("%s %d\n", u[3], l.ask)), 0o644)
	} else {
		os.WriteFile(ef, []byte(out), 0o644)
	}
	return exitOK, true
}

// keepReview writes review line u over its own session's; false when that
// line is gone: a hand-off dropped it, and no pass puts it back.
func keepReview(root string, u []string) (ok bool) {
	editInv(root, func(b string) (string, bool) {
		ls := strings.Split(b, "\n")
		for i, l := range ls {
			if f := strings.Fields(l); isReview(f) && f[3] == u[3] {
				ls[i], ok = strings.Join(u, " "), true
			}
		}
		return strings.Join(ls, "\n"), ok
	})
	return ok
}

// waitSID is the header's sid that this process's wait drives for, "" in none
// or under a header with no sid.
var waitSID string

// superseded reports that the header names another session than this wait's:
// a hand-off came during the pass, which then acts on nothing more.
func superseded(root string) bool {
	hd, _ := header(root)
	return waitSID != "" && headerSid(hd) != waitSID
}

// endReview closes an open review for a fresh executive started with none:
// the architect's pane, then the doc's step-log line, committed alone and
// pushed. "" or why it stopped.
func endReview(e *env, root, doc, name string, u []string, n int) string {
	if why := closeReview(e, root, u); why != "" {
		return why
	}
	raw, err := os.ReadFile(abs(root, doc))
	if err != nil {
		return err.Error()
	}
	line := fmt.Sprintf("- %s · taco · %s starts with no review: the review was started %d time(s) and ended with no hand-off (an edit it left in this doc, if any, is in this commit)", time.Now().UTC().Format("2006-01-02"), name, n)
	ls, ok := addStepLog(strings.Split(string(raw), "\n"), line)
	if !ok {
		return "no Step log section in " + doc
	}
	if !strings.Contains(string(raw), line+"\n") { // else a retry after a failed start
		if err := os.WriteFile(abs(root, doc), []byte(strings.Join(ls, "\n")), 0o644); err != nil {
			return err.Error()
		}
	}
	if gitOut(root, "status", "--porcelain", "--", doc) != "" {
		if out, err := exec.Command("git", "-C", root, "commit", "-q", "-m", "Step log: "+name+" starts with no review", "--", doc).CombinedOutput(); err != nil {
			return "commit: " + strings.Join(strings.Fields(string(out)), " ")
		}
	}
	if out, err := exec.Command("git", "-C", root, "push", "-q", "origin", gitOut(root, "rev-parse", "--abbrev-ref", "HEAD")).CombinedOutput(); err != nil {
		return "push: " + strings.Join(strings.Fields(string(out)), " ")
	}
	return ""
}

// watchTakeover is the old executive's wait once the header names another
// session: it drives nothing. It ends when the new executive's first wait has
// dropped takeover=; until then it reports a new executive that cannot get
// there. since is when this wait first saw the new header.
func watchTakeover(e *env, root, mine string, hd map[string]string, since, now time.Time) (string, bool) {
	if hd["takeover"] == "" || hd["takeover"] != mine {
		return fmt.Sprintf("OK refreshed: %s drives this run: act on nothing more and end your turn; its taco wait ends this session", hd["name"]), true
	}
	if t, held := selfHold(e, root, hd); held && wallClock().Before(t) {
		return "", false // its usage limit: at the reset its IDLE is reported
	}
	if ago(now, since) < takeoverGrace {
		return "", false
	}
	again := ": taco spawn refresh executive " + hd["doc"] + ", then taco wait, which only watches its start"
	t, terr := time.Parse("2006-01-02T15:04:05Z", hd["started"])
	switch st := agentStatus(e, hd["name"]); {
	case st == "gone":
		return "GONE " + hd["name"] + " before its first taco wait" + again, true
	case st == "blocked":
		return fmt.Sprintf("DIALOG %s herdr: herdr agent read %s --source visible --lines 60; %s", hd["name"], hd["name"], dialogKeys(hd["name"])), true
	case st == "idle" || st == "done":
		return fmt.Sprintf(`IDLE %s before its first taco wait: herdr agent prompt %s "taco wait %s", then taco wait`, hd["name"], hd["name"], hd["doc"]), true
	case terr == nil && ago(now, t) >= stuckAge:
		return "STUCK " + hd["name"] + " no taco wait for " + stuckAge.String() + again, true
	}
	return "", false
}

// reviewer reports this session (its pane, or sid when known) as root's
// review architect: open while its line stands, ended once its review ended.
func reviewer(e *env, root, sid string) (open, ended bool) {
	if sid == "" {
		sid = e.getenv("CLAUDE_CODE_SESSION_ID")
	}
	if root = coordRoot(e, root, sid); root == "" {
		return false, false
	}
	pane := e.getenv("HERDR_PANE_ID")
	is := func(s, p string) bool { return sid != "" && s == sid || pane != "" && p == pane }
	if u := reviewLine(root); u != nil && is(u[3], u[2]) {
		return true, false
	}
	hd, _ := header(root)
	s, p, _ := strings.Cut(hd["reviewed"], ",")
	return false, hd["reviewed"] != "" && is(s, p)
}

// reviewRefusal is why the review architect may not write or commit path p
// (absolute, its links resolved), "" when it may: the header's doc and, off a
// loop's branch, the ledger; scratch is writable and never committed.
func reviewRefusal(e *env, root, sid, p string, commit bool) string {
	open, ended := reviewer(e, root, sid)
	c := realpathM(coordRoot(e, root, sid, e.getenv("CLAUDE_CODE_SESSION_ID")))
	switch {
	case ended:
		return "This review ended with its hand-off: the new executive acts, and this session writes and commits nothing more. End your turn."
	case !open:
		return ""
	}
	hd, _ := header(c)
	ok := p == realpathM(abs(c, hd["doc"])) ||
		p == filepath.Join(c, "work", "ledger.md") && !strings.HasPrefix(homeBranch(c), "run/") ||
		!commit && under(p, filepath.Join(c, "work", "scratch"))
	if ok {
		return ""
	}
	return fmt.Sprintf("A review architect changes the run's doc (%s) and the ledger, nothing else (in a loop, the doc alone): %s is a unit's to change. Write the unit into the doc.", hd["doc"], p)
}

// headerSid is the header's sid, "" for a header with none (a key=value there).
func headerSid(hd map[string]string) string {
	if strings.Contains(hd["sid"], "=") {
		return ""
	}
	return hd["sid"]
}

// unwatched is the stop gate's reason to block the executive's Stop with no
// wait live, "" for none: while a review is open or it watches the new
// executive's start, nothing would see the review fail; while a unit, loop or
// hold line stands, nothing would see it move. A wait just started
// in the background takes the lock a moment later.
func unwatched(root, sid string) string {
	hd, _ := header(root)
	why := ""
	switch {
	case sid == "":
	case hd["sid"] == sid && reviewLine(root) != nil || hd["takeover"] == sid:
		why = "This run is being refreshed and no taco wait is live, so nothing would see it fail."
	case hd["sid"] == sid && liveHere(root):
		why = "A unit, loop or hold line stands in the inventory and no taco wait is live, so nothing would see it move."
	}
	if why == "" {
		return ""
	}
	for i := 0; i < 20; i++ {
		if waitPid(root) != "" {
			return ""
		}
		time.Sleep(unwatchedPoll)
	}
	return why + " Run taco wait in the background (it only watches), then end your turn; if its last call printed an event, do that event's act first."
}

var unwatchedPoll = 150 * time.Millisecond
