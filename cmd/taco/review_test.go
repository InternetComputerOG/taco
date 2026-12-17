package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	oldSID = "66666666-2222-4333-8444-555555555555"
)

// refreshFix is a project with doc as its header's doc, nothing live but the
// executive t-executive-r0 on pane w1:p1 (idle), hdr added to its header, and
// new sessions started on pane w1:p8.
func refreshFix(t *testing.T, doc, hdr string) (string, string) {
	t.Helper()
	d, s := waitFix(t)
	gitT(t, d, "branch", "-q", "--set-upstream-to=origin/main")
	write(t, filepath.Join(d, "work", "plans", "coord.md"), "signed-off: 2026-12-01\n"+doc, 0o644)
	gitT(t, d, "add", "-A")
	if gitOut(d, "status", "--porcelain") != "" {
		gitT(t, d, "commit", "-q", "-m", "T U.0: doc")
		gitT(t, d, "push", "-q", "origin", "main")
	}
	write(t, filepath.Join(d, "work", "scratch", "executive.md"), strings.TrimSpace("# executive t-executive-r0 "+oldSID+" started=- progress="+now()+" refresh=0 handoff=- doc=work/plans/coord.md base=abc1234 "+hdr)+"\n", 0o644)
	os.RemoveAll(filepath.Join(s, "live"))
	os.MkdirAll(filepath.Join(s, "live"), 0o755)
	live(t, s, "t-executive-r0", "w1 w1:p1 "+d)
	write(t, filepath.Join(s, "tab-pane"), "w1:p8\n", 0o644)
	asOld(t)
	oldPoll, oldGrace := unwatchedPoll, takeoverGrace
	unwatchedPoll, takeoverGrace = time.Millisecond, 0
	t.Cleanup(func() { unwatchedPoll, takeoverGrace = oldPoll, oldGrace })
	return d, s
}

func as(t *testing.T, sid, pane string) {
	t.Setenv("CLAUDE_CODE_SESSION_ID", sid)
	t.Setenv("HERDR_PANE_ID", pane)
}

func asOld(t *testing.T) { as(t, oldSID, "w1:p1") }

// asArch is the open review's own session, which the fixture knows by pane.
func asArch(t *testing.T, d string) { as(t, reviewLine(d)[3], reviewLine(d)[2]) }

// opened is refreshFix with the review started and its OK refresh printed, the
// architect working.
func opened(t *testing.T, doc string) (string, string) {
	t.Helper()
	d, s := refreshFix(t, doc, "due=asked")
	write(t, filepath.Join(s, "status-t-architect-r1"), "working", 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.Contains(out, "\nOK refresh ") {
		t.Fatalf("the review opens: %d %q", code, out)
	}
	return d, s
}

// handOff is the review's `taco spawn refresh executive`, the new session on
// pane w1:p9; it returns the new executive's sid.
func handOff(t *testing.T, d, s string) string {
	t.Helper()
	write(t, filepath.Join(s, "tab-pane"), "w1:p9\n", 0o644)
	asArch(t, d)
	if code, out, errOut := call(t, d, "spawn", "refresh", "executive", "work/plans/coord.md"); code != exitOK {
		t.Fatalf("the hand-off: %d %q %q", code, out, errOut)
	}
	hd, _ := header(d)
	return hd["sid"]
}

func hdr(d, k string) string { h, _ := header(d); return h[k] }

// phaseDoc is a doc of two phases, n units (P.1…, the first done ticked) in
// the first, then one unit Q.1 and the close-out.
func phaseDoc(n, done int, refresh string) string {
	b := "# t\nCommit prefix: `T <unit>: …`\n\n### Phase 1 — one\n" + refresh
	for i := 1; i <= n; i++ {
		tick := " "
		if i <= done {
			tick = "x"
		}
		b += fmt.Sprintf("\n#### P.%d Unit\nTier: common\nWrites: src/\nDone: y\n- [%s] `evidence:`\n", i, tick)
	}
	return b + "\n### Phase 2 — two\n\n#### Q.1 Unit\nTier: common\nWrites: src/\nDone: y\n- [ ] `evidence:`\n\n#### X.1 Close-out (the executive)\nDone: y\n- [ ] `evidence:`\n\n## Step log\n\n- 2026-01-01 · architect · drafted\n"
}

// (1) The count: each record adds one, a merge unit's too, and marks what is
// due; status shows it.
func TestRefreshCount(t *testing.T) {
	for _, c := range []struct {
		name      string
		n, done   int // the first phase's units, those ticked before this record
		refresh   string
		units     string // refresh_units, "" absent
		cleared   string
		wantCount string
		wantDue   string
	}{
		{"absent is 0", 9, 0, "", "", "", "1", ""},
		{"below the count", 30, 5, "", "", "cleared=18", "19", ""},
		{"absent refresh_units is 20", 30, 5, "", "", "cleared=19", "20", "count"},
		{"the project's own count", 30, 5, "", "3", "cleared=2", "3", "count"},
		{"six units left: at once", 8, 1, "", "3", "cleared=2", "3", "count"},
		{"five left: at the phase's end", 7, 1, "", "3", "cleared=2", "3", ""},
		{"past the count, four left", 7, 2, "", "3", "cleared=3", "4", ""},
		{"the phase's end", 7, 6, "", "3", "cleared=7", "8", "count"},
		{"0 is off", 30, 5, "", "0", "cleared=40", "41", ""},
		{"a Refresh: phase's last unit", 3, 2, "Refresh: yes\n", "0", "cleared=2", "3", "phase"},
		{"a Refresh: phase's earlier unit", 3, 1, "Refresh: yes\n", "0", "cleared=1", "2", ""},
		{"asked stays asked", 30, 5, "", "3", "cleared=9 due=asked", "10", "asked"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, _ := refreshFix(t, phaseDoc(c.n, c.done, c.refresh), c.cleared)
			if c.units != "" {
				setJSON(t, d, projectJSON, "refresh_units", c.units)
			}
			u := fmt.Sprintf("P.%d", c.done+1)
			if code, out, errOut := call(t, d, "record", u, "--evidence", "abc1234"); code != exitOK {
				t.Fatalf("record: %d %q %q", code, out, errOut)
			}
			if hdr(d, "cleared") != c.wantCount || hdr(d, "due") != c.wantDue {
				t.Errorf("cleared=%q due=%q, want %q %q", hdr(d, "cleared"), hdr(d, "due"), c.wantCount, c.wantDue)
			}
			n := c.units
			if n == "" {
				n = "20"
			}
			if _, out, _ := call(t, d, "status"); !strings.Contains(out, "\ncleared="+c.wantCount+"/"+n+"\n") {
				t.Errorf("status: %q", out)
			}
		})
	}
	// A merge unit is recorded, and counted, as any unit; a push that fails
	// after the tick still counted it (no retry ticks it again).
	d, _ := refreshFix(t, strings.Replace(phaseDoc(2, 1, ""), "#### P.2 ", "#### M-r1 ", 1), "cleared=1")
	gitT(t, d, "remote", "set-url", "origin", filepath.Join(d, "nowhere"))
	if code, out, _ := call(t, d, "record", "M-r1", "--evidence", "abc1234"); code != exitFail || !strings.HasPrefix(out, "FAIL push") || hdr(d, "cleared") != "2" {
		t.Errorf("a merge unit, its push failed: %d %q cleared=%s", code, out, hdr(d, "cleared"))
	}
}

// (2), (3) The wait starts the review at zero unit lines, before the next
// unit, with the architect's flags, and tells the old executive once.
func TestRefreshStart(t *testing.T) {
	d, s := refreshFix(t, phaseDoc(30, 3, ""), "cleared=20 due=count")
	write(t, filepath.Join(os.Getenv("HOME"), ".claude", "settings.json"), `{"autoMode":{"environment":["`+probeLine+`"]}}`, 0o644)
	setJSON(t, d, projectJSON, "sessions", strings.Replace(readSessions(t, d), `"architect":{`, `"architect":{"mode":"plan",`, 1))
	code, out := waitCall(t, d, "--timeout", "0")
	if code != exitOK || !strings.HasPrefix(out, "OK spawn t-architect-r1 pane=w1:p8 sid=") || strings.Contains(out, "t-p-4") ||
		!strings.Contains(out, "\nOK refresh t-architect-r1 pane=w1:p8 (count): ") || !strings.Contains(out, "act on nothing") || !strings.Contains(out, "answer what it asks") || !strings.HasSuffix(out, timeoutLine) {
		t.Fatalf("the start: %d %q", code, out)
	}
	a := startArgs(t, s)
	ap := next(a, "--append-system-prompt")
	if a[2] != "t-architect-r1" || next(a, "--permission-mode") != "auto" || !strings.Contains(next(a, "--settings"), `"outputStyle":"architect"`) || next(a, "--remote-control") != "t-architect-r1" ||
		!strings.HasPrefix(ap, "An executive named t-executive-r0 in pane w1:p1 is idle: it answers your questions") || !strings.HasSuffix(ap, " The developer's settings line, verbatim: '"+probeLine+"'.") {
		t.Errorf("flags, style, sentence 1, the delegated line: %q", a)
	}
	if p := lastPrompt(t, s); p != "/architect review-and-refresh work/plans/coord.md --old t-executive-r0" {
		t.Errorf("prompt %q", p)
	}
	if b, _ := os.ReadFile(filepath.Join(s, "tab.args")); !strings.Contains(string(b), "TACO_ROOT="+d+"\n") || tabArg(t, s, "--workspace") != "w1" {
		t.Errorf("tab: %q", b)
	}
	write(t, filepath.Join(s, "status-t-architect-r1"), "working", 0o644)
	for i := 0; i < 2; i++ { // one REFRESH; the wait only watches
		if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
			t.Errorf("the watch, pass %d: %d %q", i, code, out)
		}
	}
	// Nothing is spawned meanwhile, a child-only unit neither.
	if code, out, _ := call(t, d, "spawn", "P.4", "common"); code != exitFail || !strings.Contains(out, "FAIL review pane=- sid=-: t-architect-r1 in pane w1:p8 is reviewing this run") {
		t.Errorf("a spawn beside the review: %d %q", code, out)
	}
	// A wait killed between the start and its REFRESH: the next one prints it.
	u := reviewLine(d)
	u[6] = "new"
	setUnitLine(d, reviewID, strings.Join(u, " "))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "OK refresh ") {
		t.Errorf("REFRESH after a kill: %d %q", code, out)
	}
	// progress= hours old: no STALL stops the run under a review.
	setHeader(d, "progress", "2020-01-01T00:00:00Z")
	if _, out := waitCall(t, d, "--timeout", "0"); out != timeoutLine {
		t.Errorf("no STALL under a review: %q", out)
	}
}

// the pass that clears the unit which brings the count starts the review,
// not the next unit.
func TestRefreshSamePass(t *testing.T) {
	d, _ := waitFix(t)
	p := filepath.Join(d, "work", "plans", "coord.md")
	write(t, p, strings.Replace(waitDoc, "#### U.2", "### Phase 2 — two\n\n#### U.2", 1), 0o644)
	setJSON(t, d, projectJSON, "refresh_units", "1")
	gitT(t, d, "add", "-A")
	logRun(t, d, gitT(t, d, "write-tree"), "")
	gitT(t, d, "commit", "-q", "-m", "T U.1: two phases")
	gitT(t, d, "push", "-q", "origin", "main")
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", greenYAML))
	code, out := waitCall(t, d, "--timeout", "0")
	if code != exitOK || !strings.Contains(out, "OK record U.1 commit=") || !strings.Contains(out, "OK spawn t-architect-r1 ") || !strings.Contains(out, "\nOK refresh ") || strings.Contains(out, "t-u-2") {
		t.Errorf("%d %q", code, out)
	}
}

func readSessions(t *testing.T, d string) string {
	t.Helper()
	b := readFileT(t, filepath.Join(d, projectJSON))
	i := strings.Index(b, `"sessions"`)
	if i < 0 {
		t.Fatal("no sessions")
	}
	ss := readObj(filepath.Join(d, projectJSON))["sessions"].(map[string]any)
	var parts []string
	for k, v := range ss {
		m := v.(map[string]any)
		parts = append(parts, fmt.Sprintf(`"%s":{"model":"%v","effort":"%v",%s"use":"u"}`, k, m["model"], m["effort"], map[bool]string{true: "", false: fmt.Sprintf(`"mode":"%v",`, m["mode"])}[k == "architect"]))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// L.2 (Q4): the executive's last ctx at refresh_context makes the review due,
// a reason of its own; below it, or at 0, the next unit starts; each trigger
// switches alone.
func TestRefreshContext(t *testing.T) {
	tok := func(ctx int) string {
		return fmt.Sprintf(`{"kind":"tokens","event":"Stop","t":"2026-12-02T10:00:00Z","sid":"%s","f":{"file":"main","ctx":%d}}`, oldSID, ctx)
	}
	for _, c := range []struct {
		name, keys string // keys: refresh_context, refresh_units ("" absent)
		ctx        int
		hdr        string
		want       string // the due reason, "" the next unit
	}{
		{"at the line", "1000", 1000, "", "context"},
		{"below the line", "1000", 999, "", ""},
		{"absent is 400000", "", 400000, "", "context"},
		{"absent, below 400000", "", 399999, "", ""},
		{"off at 0", "0", 900000, "", ""},
		{"context alone, the count off", "1000,0", 1000, "cleared=40", "context"},
		{"the count alone, context off", "0,1", 900000, "cleared=1 due=count", "count"},
		{"a count due stays count", "1000", 1000, "cleared=20 due=count", "count"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, _ := refreshFix(t, phaseDoc(30, 3, ""), c.hdr)
			ks := strings.Split(c.keys, ",")
			if ks[0] != "" {
				setJSON(t, d, projectJSON, "refresh_context", ks[0])
			}
			if len(ks) > 1 {
				setJSON(t, d, projectJSON, "refresh_units", ks[1])
			}
			if c.keys != "" {
				gitT(t, d, "commit", "-q", "-am", "T U.0: keys")
				gitT(t, d, "push", "-q", "origin", "main")
			}
			logRecs(t, d, oldSID, tok(c.ctx))
			_, out := waitCall(t, d, "--timeout", "0")
			if c.want == "" {
				if reviewLine(d) != nil || !strings.Contains(out, "OK spawn t-p-4 ") || hdr(d, "due") != "" {
					t.Errorf("due=%q %q", hdr(d, "due"), out)
				}
			} else if reviewLine(d) == nil || !strings.Contains(out, "("+c.want+")") {
				t.Errorf("due=%q %q", hdr(d, "due"), out)
			}
		})
	}
	// a unit live: due marked, the start waits for it (the same rules).
	d, s := refreshFix(t, phaseDoc(30, 3, ""), "")
	setJSON(t, d, projectJSON, "refresh_context", "1000")
	logRecs(t, d, oldSID, tok(5000))
	live(t, s, "t-p-4", "w1 w1:p3")
	write(t, filepath.Join(s, "status-t-p-4"), "working", 0o644)
	setUnitLine(d, "P.4", "P.4 t-p-4 w1:p3 "+coordSID+" "+filepath.Base(d)+" "+now()+" work 0 - 0")
	if _, out := waitCall(t, d, "--timeout", "0"); reviewLine(d) != nil || hdr(d, "due") != "context" || strings.Contains(out, "OK spawn") {
		t.Errorf("a live unit: due=%q %q", hdr(d, "due"), out)
	}
}

// (2) What holds a due review back, and what it holds back.
func TestRefreshWhen(t *testing.T) {
	started := func(d string) bool { return reviewLine(d) != nil }
	t.Run("off at 0", func(t *testing.T) {
		d, _ := refreshFix(t, phaseDoc(30, 3, ""), "cleared=20 due=count")
		setJSON(t, d, projectJSON, "refresh_units", "0")
		gitT(t, d, "commit", "-q", "-am", "T U.0: off")
		gitT(t, d, "push", "-q", "origin", "main")
		if _, out := waitCall(t, d, "--timeout", "0"); started(d) || !strings.Contains(out, "OK spawn t-p-4 ") {
			t.Errorf("%q", out)
		}
	})
	for _, why := range []string{"phase", "asked"} {
		t.Run("0 leaves "+why, func(t *testing.T) {
			d, _ := refreshFix(t, phaseDoc(30, 3, ""), "due="+why)
			setJSON(t, d, projectJSON, "refresh_units", "0")
			if _, out := waitCall(t, d, "--timeout", "0"); !started(d) || !strings.Contains(out, "("+why+")") {
				t.Errorf("%q", out)
			}
		})
	}
	t.Run("nothing at the last unit", func(t *testing.T) {
		doc := strings.Replace(phaseDoc(3, 3, ""), "Writes: src/\nDone: y\n- [ ]", "Writes: src/\nDone: y\n- [x]", 1)
		d, _ := refreshFix(t, doc, "cleared=20 due=count")
		if code, out := waitCall(t, d, "--timeout", "0"); started(d) || code != exitOK || !strings.HasPrefix(out, "CLOSEOUT X.1: ") {
			t.Errorf("%d %q", code, out)
		}
		if code, out, _ := call(t, d, "wait", "--refresh"); code != exitFail || !strings.Contains(out, "no unit of work/plans/coord.md is left to spawn") {
			t.Errorf("asked with none left: %d %q", code, out)
		}
	})
	t.Run("a live unit: drained first, nothing spawned beside it", func(t *testing.T) {
		doc := strings.Replace(phaseDoc(30, 3, ""), "#### P.5 Unit\nTier: common\nWrites: src/", "#### P.5 Unit\nTier: common\nWrites: ../kid (c.txt)", 1)
		d, s := refreshFix(t, doc, "due=asked")
		withOrigin(t, spawnFixture(t, filepath.Dir(d), "kid", ""))
		setJSON(t, d, projectJSON, "children", `{"kid": "../kid"}`)
		live(t, s, "t-p-4", "w1 w1:p3")
		write(t, filepath.Join(s, "status-t-p-4"), "working", 0o644)
		setUnitLine(d, "P.4", "P.4 t-p-4 w1:p3 "+coordSID+" "+filepath.Base(d)+" "+now()+" work 0 - 0")
		if nx, _ := nextUnits(d, "work/plans/coord.md"); !strings.Contains(strings.Join(nx, "\n"), "NEXT P.5 tier=common cwd=../kid") {
			t.Fatalf("P.5 could start: %q", nx)
		}
		if _, out := waitCall(t, d, "--timeout", "0"); started(d) || out != timeoutLine {
			t.Errorf("drain: %q", out)
		}
		u := unitLine(d, "P.4") // held by its usage limit: still no review
		u[6] = "hold:2999-01-01T00:00:00Z"
		setUnitLine(d, "P.4", strings.Join(u, " "))
		if _, out := waitCall(t, d, "--timeout", "0"); started(d) || out != timeoutLine {
			t.Errorf("a usage hold: %q", out)
		}
		dropUnitLine(d, "P.4")
		write(t, filepath.Join(d, "work", "scratch", "record-P.4.args"), "P.4\n", 0o644) // no yaml: it cannot land
		if _, out := waitCall(t, d, "--timeout", "0"); started(d) || !strings.HasPrefix(out, "ERROR record P.4: ") {
			t.Errorf("a pending record: %q", out)
		}
		os.Remove(filepath.Join(d, "work", "scratch", "record-P.4.args"))
		if _, out := waitCall(t, d, "--timeout", "0"); !started(d) || strings.Contains(out, "OK spawn t-p-") {
			t.Errorf("drained: %q", out)
		}
	})
	t.Run("the executive's own usage limit", func(t *testing.T) {
		d, _ := refreshFix(t, phaseDoc(30, 3, ""), "due=asked")
		transcript(t, oldSID, "You've hit your limit · resets 3pm (UTC)")
		logRecs(t, d, oldSID, `{"kind":"event","event":"StopFailure","f":{"error":"rate_limit"},"t":"`+ts(0)+`"}`)
		e := &env{nil, &strings.Builder{}, &strings.Builder{}, d, os.Getenv}
		if _, done := waitOnce(e, d, time.Now()); done || started(d) {
			t.Error("started under the limit")
		}
	})
	t.Run("a merge hold", func(t *testing.T) {
		d, s := refreshFix(t, phaseDoc(30, 3, ""), "due=asked")
		write(t, filepath.Join(s, "pane-w9:p1"), "w9 /x claude idle", 0o644)
		inv := filepath.Join(d, "work", "scratch", "executive.md")
		write(t, inv, readFileT(t, inv)+holdLines(d, "x", "w9:p1", now()), 0o644)
		if _, out := waitCall(t, d, "--timeout", "0"); started(d) || out != timeoutLine {
			t.Errorf("%q", out)
		}
	})
	t.Run("asked, by the developer's command, beside the live wait", func(t *testing.T) {
		d, _ := refreshFix(t, phaseDoc(30, 3, ""), "")
		lk, _ := holdWaitLock(d)
		if code, out, _ := call(t, d, "wait", "--refresh"); code != exitOK || !strings.HasPrefix(out, "OK refresh asked: ") || hdr(d, "due") != "asked" {
			t.Errorf("%d %q", code, out)
		}
		lk.Close()
		if _, out := waitCall(t, d, "--timeout", "0"); !started(d) || !strings.Contains(out, " (asked): ") {
			t.Errorf("%q", out)
		}
		if code, out, _ := call(t, d, "wait", "--refresh"); code != exitOK || !strings.HasPrefix(out, "OK refresh: t-architect-r1 in pane w1:p8 already") {
			t.Errorf("asked again: %d %q", code, out)
		}
	})
	t.Run("by hand: the refusals", func(t *testing.T) {
		d, s := refreshFix(t, phaseDoc(30, 3, ""), "")
		setUnitLine(d, "P.4", "P.4 t-p-4 w1:p3 "+coordSID+" "+filepath.Base(d)+" "+now()+" work 0 - 0")
		if code, out, _ := call(t, d, "spawn", "refresh", "architect", "work/plans/coord.md"); code != exitFail || !strings.Contains(out, "unit P.4 still has a line") {
			t.Errorf("a unit line: %d %q", code, out)
		}
		dropUnitLine(d, "P.4")
		if code, _, _ := call(t, d, "spawn", "refresh", "architect", "work/ledger.md"); code != exitUsage || exists(filepath.Join(s, "start.args")) {
			t.Errorf("another doc: %d", code)
		}
	})
}

// (4), (5) The hand-off end to end: the old wait watches until the new
// executive's first wait, which takes the lock, ends both sessions once each
// is idle (never mid-turn), and drives on.
func TestRefreshHandOff(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	setHeader(d, "cleared", "21")
	setHeader(d, "seen", "HUMAN:X")
	type res struct {
		code int
		out  string
	}
	old := make(chan res, 1)
	wait := func(args ...string) res {
		var o, e strings.Builder
		code := cmdWait(&env{strings.NewReader(""), &o, &e, d, os.Getenv}, args)
		return res{code, o.String()}
	}
	// The old wait reads its sid at its start; the env then changes hands.
	go func() { old <- wait("--timeout", "60") }()
	for i := 0; i < 300 && waitPid(d) == ""; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	takeoverGrace = time.Hour
	sid := handOff(t, d, s)
	arch := strings.Split(hdr(d, "reviewed"), ",")
	if hdr(d, "name") != "t-executive-r1" || hdr(d, "refresh") != "1" || hdr(d, "cleared") != "0" || hdr(d, "due") != "" || hdr(d, "reviews") != "" || hdr(d, "seen") != "" ||
		hdr(d, "handoff") != "t-executive-r0,t-architect-r1" || hdr(d, "takeover") != oldSID || len(arch) != 2 || arch[1] != "w1:p8" || reviewLine(d) != nil || hdr(d, "base") != "abc1234" {
		t.Fatalf("the header: %q", readFileT(t, filepath.Join(d, "work", "scratch", "executive.md")))
	}
	a := startArgs(t, s)
	if next(a, "--session-id") != sid || lastPrompt(t, s) != "/executive work/plans/coord.md" || strings.Contains(next(a, "--append-system-prompt"), "reviews your plan") {
		t.Errorf("the new executive: %q", a)
	}
	time.Sleep(100 * time.Millisecond)
	select {
	case r := <-old:
		t.Fatalf("the old wait ended before the new one's first: %q", r.out)
	default:
	}
	if pid := waitPid(d); pid == "" {
		t.Error("nothing watches between the hand-off and the new executive's first wait")
	}
	// A second fresh executive, from the architect again: refused.
	as(t, arch[0], "w1:p8")
	if code, out, _ := call(t, d, "spawn", "refresh", "executive", "work/plans/coord.md"); code != exitFail || !strings.Contains(out, "t-executive-r1") {
		t.Errorf("a second hand-off: %d %q", code, out)
	}
	// The developer talks in the old tab; the architect's turn goes on.
	write(t, filepath.Join(s, "status-t-executive-r0"), "working", 0o644)
	write(t, filepath.Join(s, "status-t-architect-r1"), "working", 0o644)
	as(t, sid, "w1:p9")
	r := wait("--timeout", "0")
	if o := <-old; o.code != exitOK || !strings.HasPrefix(o.out, "OK refreshed: t-executive-r1 drives this run: act on nothing more and end your turn") {
		t.Errorf("the old wait: %d %q", o.code, o.out)
	}
	if !strings.Contains(r.out, "OK spawn t-p-4 ") || strings.Contains(r.out, "OK end") || hdr(d, "takeover") != "" || !exists(filepath.Join(s, "live", "t-executive-r0")) || hdr(d, "cleared") != "0" {
		t.Errorf("the new executive's first wait, both working: %q", r.out)
	}
	write(t, filepath.Join(s, "status-t-p-4"), "working", 0o644)
	write(t, filepath.Join(s, "status-t-executive-r0"), "idle", 0o644)
	write(t, filepath.Join(s, "status-t-architect-r1"), "done", 0o644)
	r = wait("--timeout", "0")
	if r.out != "OK end t-executive-r0 pane=w1:p1\nOK end t-architect-r1 pane=w1:p8\n"+timeoutLine || hdr(d, "handoff") != "-" || hdr(d, "reviewed") != "" {
		t.Errorf("both idle: %q %q", r.out, hdr(d, "handoff"))
	}
	// Never two drivers: the old session's wait is refused from here on.
	asOld(t)
	setHeader(d, "handoff", "t-executive-r0")
	live(t, s, "t-executive-r0", "w1 w1:p1 "+d)
	if r := wait("--timeout", "0"); r.code != exitFail || !strings.Contains(r.out, "t-executive-r1 drives this run") {
		t.Errorf("the old session's wait: %q", r.out)
	}
}

// (5) A hand-off in the middle of the old wait's pass: the pass drives
// nothing more, and never puts the review's line back.
func TestRefreshHandOffMidPass(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	u := reviewLine(d)
	handOff(t, d, s)
	asOld(t)
	waitSID = oldSID
	defer func() { waitSID = "" }()
	e := &env{strings.NewReader(""), &strings.Builder{}, &strings.Builder{}, d, os.Getenv}
	if _, done := waitOnce(e, d, time.Now()); done || e.stdout.(*strings.Builder).String() != "" {
		t.Errorf("the old wait's pass: %q", e.stdout)
	}
	logRecs(t, d, u[3], stopRec(2), gateSaw(t, d, reviewID, "Done."))
	for _, p := range []string{"work", "new"} {
		u[6] = p
		if _, done := watchReview(e, d, u, time.Now()); done || reviewLine(d) != nil || e.stdout.(*strings.Builder).String() != "" {
			t.Errorf("a read begun before the hand-off (%s): %q %q", p, e.stdout, reviewLine(d))
		}
	}
}

// (4), (6) The hand-off wants the review committed, and a failed start leaves
// the review open as it was.
func TestRefreshHandOffRefused(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	doc := filepath.Join(d, "work", "plans", "coord.md")
	b := readFileT(t, doc)
	write(t, doc, b+"- an edit\n", 0o644)
	spawn := func() (int, string) {
		code, out, _ := call(t, d, "spawn", "refresh", "executive", "work/plans/coord.md")
		return code, out
	}
	as(t, newSID(), "w1:p5")
	if code, out := spawn(); code != exitFail || !strings.Contains(out, "t-architect-r1 in pane w1:p8 is reviewing this run") {
		t.Errorf("a third session: %d %q", code, out)
	}
	asArch(t, d)
	if code, out := spawn(); code != exitUsage || !strings.HasPrefix(out, "FAIL precondition: the review's edits") || reviewLine(d) == nil {
		t.Errorf("uncommitted: %d %q", code, out)
	}
	write(t, doc, b, 0o644)
	was := readFileT(t, inv)
	write(t, filepath.Join(s, "start-fail"), "", 0o644)
	if code, out := spawn(); code != exitFail || !strings.HasPrefix(out, "FAIL agent-start") || readFileT(t, inv) != was {
		t.Errorf("a failed start: %d %q\n%s\n%s", code, out, was, readFileT(t, inv))
	}
	os.Remove(filepath.Join(s, "start-fail"))
	if code, out := spawn(); code != exitOK {
		t.Errorf("its retry: %d %q", code, out)
	}
}

// (5) A review that is gone, stalled, at a dialog or stopped without the
// hand-off: the event, again while it stands; one restart; then the fresh
// executive with no review and its step-log line.
func TestRefreshFails(t *testing.T) {
	for _, c := range []struct {
		name, want string
		fail       func(t *testing.T, d, s string)
	}{
		{"gone", "GONE review sid=", func(t *testing.T, d, s string) { os.Remove(filepath.Join(s, "live", "t-architect-r1")) }},
		{"ended", "GONE review sid=", func(t *testing.T, d, s string) {
			write(t, filepath.Join(s, "status-t-architect-r1"), "idle", 0o644)
			logRecs(t, d, reviewLine(d)[3], `{"kind":"event","event":"SessionEnd","t":"`+ts(0)+`"}`)
		}},
		{"stopped", "IDLE review: the review failed", func(t *testing.T, d, s string) {
			write(t, filepath.Join(s, "status-t-architect-r1"), "idle", 0o644)
			logRecs(t, d, reviewLine(d)[3], stopRec(2), gateSaw(t, d, reviewID, "I am done."))
		}},
		{"stopped with a GREEN", "IDLE review: the review failed", func(t *testing.T, d, s string) {
			write(t, filepath.Join(s, "status-t-architect-r1"), "idle", 0o644)
			logRecs(t, d, reviewLine(d)[3], stopRec(2), gateSaw(t, d, reviewID, greenYAML))
		}},
		{"stalled", "STUCK review no commit", func(t *testing.T, d, s string) {
			u := reviewLine(d)
			u[5] = time.Now().Add(-4 * time.Hour).UTC().Format("2006-01-02T15:04:05Z")
			setUnitLine(d, reviewID, strings.Join(u, " "))
			t.Setenv("GIT_COMMITTER_DATE", "2020-01-01T00:00:00Z")
			gitT(t, d, "commit", "-q", "--amend", "--no-edit")
			gitT(t, d, "push", "-q", "-f", "origin", "main")
		}},
		{"failing tools", "STUCK review 10 failed", func(t *testing.T, d, s string) {
			for i := 0; i < stuckFails; i++ {
				logRecs(t, d, reviewLine(d)[3], `{"kind":"event","event":"PostToolUseFailure","t":"`+ts(0)+`"}`)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, s := opened(t, phaseDoc(30, 3, ""))
			fail := func() {
				t.Helper()
				c.fail(t, d, s)
				asOld(t)
				for i := 0; i < 2; i++ { // and again while it stands
					if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.Contains(out, c.want) || strings.Contains(out, "OK spawn") {
						t.Fatalf("the event, pass %d: %d %q", i, code, out)
					}
				}
			}
			fail()
			first := reviewLine(d)
			_, out := waitCall(t, d, "--timeout", "0")
			if !strings.Contains(out, ": the review failed: taco spawn refresh architect work/plans/coord.md (it closes this one and starts the review once more), then taco wait\n") {
				t.Fatalf("its act: %q", out)
			}
			if code, out, errOut := call(t, d, "spawn", "refresh", "architect", "work/plans/coord.md"); code != exitOK || !strings.Contains(out, "OK spawn t-architect-r1 ") || hdr(d, "reviews") != "2" {
				t.Fatalf("the restart: %d %q %q", code, out, errOut)
			}
			if u := reviewLine(d); u[3] == first[3] || u[6] != "work" {
				t.Errorf("a new session, REFRESH not said again: %q", u)
			}
			write(t, filepath.Join(s, "status-t-architect-r1"), "working", 0o644)
			if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
				t.Errorf("the restarted review, watched: %d %q", code, out)
			}
			fail()
			if _, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, ": the review failed twice: taco spawn refresh executive work/plans/coord.md (") {
				t.Fatalf("its act, twice: %q", out)
			}
			if code, out, _ := call(t, d, "spawn", "refresh", "architect", "work/plans/coord.md"); code != exitFail || !strings.Contains(out, "failed twice") {
				t.Errorf("a third start: %d %q", code, out)
			}
			write(t, filepath.Join(s, "tab-pane"), "w1:p9\n", 0o644)
			code, out, errOut := call(t, d, "spawn", "refresh", "executive", "work/plans/coord.md")
			if code != exitOK || hdr(d, "name") != "t-executive-r1" || hdr(d, "takeover") != oldSID || hdr(d, "handoff") != "t-executive-r0" || reviewLine(d) != nil || exists(filepath.Join(s, "live", "t-architect-r1")) {
				t.Fatalf("the fresh executive: %d %q %q %q", code, out, errOut, readFileT(t, filepath.Join(d, "work", "scratch", "executive.md")))
			}
			if b := readFileT(t, filepath.Join(d, "work", "plans", "coord.md")); strings.Count(b, " · taco · t-executive-r1 starts with no review: the review was started 2 time(s)") != 1 || gitOut(d, "status", "--porcelain", "-uno") != "" || gitOut(d, "rev-parse", "HEAD") != gitOut(d, "rev-parse", "origin/main") {
				t.Errorf("the step-log line, committed and pushed")
			}
		})
	}
}

// (5) A start that fails is tried once more, then the fresh executive.
func TestRefreshStartFails(t *testing.T) {
	d, s := refreshFix(t, phaseDoc(30, 3, ""), "due=asked")
	write(t, filepath.Join(s, "start-fail"), "", 0o644)
	for _, w := range []string{"taco wait (it tries the start once more)\n", "taco wait (it tries the start once more)\n", "ERROR refresh: the review failed to start twice: taco spawn refresh executive work/plans/coord.md ("} {
		if code, out := waitCall(t, d, "--timeout", "0"); code != exitFail || !strings.Contains(out, w) || reviewLine(d) != nil || strings.Contains(out, "t-p-4") {
			t.Fatalf("want %q: %d %q", w, code, out)
		}
	}
	os.Remove(filepath.Join(s, "start-fail"))
	if code, out, _ := call(t, d, "spawn", "refresh", "executive", "work/plans/coord.md"); code != exitOK || !strings.Contains(readFileT(t, filepath.Join(d, "work", "plans", "coord.md")), "starts with no review") {
		t.Errorf("%d %q", code, out)
	}
}

// (5) A usage limit during the review holds it, a reset that cannot be read
// for an hour; at the reset the act is to prompt it on.
func TestRefreshLimit(t *testing.T) {
	for _, msg := range []string{"You've hit your limit · resets 3pm (UTC)", "You've hit your limit"} {
		d, s := opened(t, phaseDoc(30, 3, ""))
		sid := reviewLine(d)[3]
		write(t, filepath.Join(s, "status-t-architect-r1"), "idle", 0o644)
		transcript(t, sid, msg)
		logRecs(t, d, sid, `{"kind":"event","event":"StopFailure","f":{"error":"rate_limit"},"t":"`+ts(0)+`"}`)
		for i := 0; i < 2; i++ {
			if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine || !strings.HasPrefix(reviewLine(d)[6], "hold:") {
				t.Errorf("%s: held: %d %q", msg, code, out)
			}
		}
		clock := wallClock
		wallClock = func() time.Time { return time.Now().Add(25 * time.Hour).Round(0) }
		code, out := waitCall(t, d, "--timeout", "0")
		wallClock = clock
		if code != exitOK || !strings.HasPrefix(out, "RESUMED review reset=") || !strings.HasSuffix(out, `: herdr agent prompt t-architect-r1 "Your usage limit has reset: continue the review.", then taco wait`+"\n") || hdr(d, "reviews") != "1" {
			t.Errorf("%s: the reset: %d %q", msg, code, out)
		}
	}
}

// (5) A new executive that cannot reach its first wait is reported to the old
// one, whose re-run wait only watches; a wait that reaches it ends that.
func TestRefreshTakeover(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	handOff(t, d, s)
	asOld(t)
	write(t, filepath.Join(s, "status-t-executive-r1"), "working", 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine || hdr(d, "name") != "t-executive-r1" {
		t.Errorf("working: %d %q", code, out)
	}
	for _, c := range [][2]string{{"blocked", "DIALOG t-executive-r1 herdr: "}, {"idle", `IDLE t-executive-r1 before its first taco wait: herdr agent prompt t-executive-r1 "taco wait work/plans/coord.md", then taco wait`}} {
		write(t, filepath.Join(s, "status-t-executive-r1"), c[0], 0o644)
		if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, c[1]) {
			t.Errorf("%s: %d %q", c[0], code, out)
		}
	}
	takeoverGrace = time.Hour // its start may still be under way
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("within the grace: %d %q", code, out)
	}
	takeoverGrace = 0
	os.Remove(filepath.Join(s, "live", "t-executive-r1"))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "GONE t-executive-r1 before its first taco wait: taco spawn refresh executive work/plans/coord.md, ") {
		t.Errorf("gone: %d %q", code, out)
	}
	if code, out, _ := call(t, d, "spawn", "refresh", "executive", "work/plans/coord.md"); code != exitOK || hdr(d, "name") != "t-executive-r2" || hdr(d, "takeover") != oldSID || hdr(d, "handoff") != "t-executive-r0,t-architect-r1" {
		t.Errorf("the next one: %d %q %q", code, out, hdr(d, "handoff"))
	}
	if strings.Contains(readFileT(t, filepath.Join(d, "work", "plans", "coord.md")), "with no review") {
		t.Error("the review was done: no such step-log line")
	}
}

// (5) The executive cannot end its turn unwatched while a review, or the new
// executive's start, has no wait live.
func TestRefreshUnwatched(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	blocked := func(sid string, kv ...any) bool {
		t.Helper()
		out := gate(t, "stop-gate", d, stopIn(sid, kv...), nil)
		r, _ := out["reason"].(string)
		return out["decision"] == "block" && strings.Contains(r, "no taco wait is live")
	}
	if !blocked(oldSID) || blocked(oldSID, "stop_hook_active", true) || blocked(newSID(), "permission_mode", "plan") {
		t.Error("the review open, no wait live")
	}
	lk, _ := holdWaitLock(d)
	if blocked(oldSID) {
		t.Error("a live wait watches")
	}
	lk.Close()
	handOff(t, d, s)
	if !blocked(oldSID) {
		t.Error("the new executive's start, no wait live")
	}
	setHeader(d, "takeover", "")
	if blocked(oldSID) {
		t.Error("taken over")
	}
}

// execUnwatched is waitFix's tree (a live unit line) whose header names sid
// as the executive, the gate's poll short.
func execUnwatched(t *testing.T, sid string) (string, func(...any) map[string]any) {
	d, _ := waitFix(t)
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	write(t, inv, strings.Replace(readFileT(t, inv), "t-executive-r0 x ", "t-executive-r0 "+sid+" ", 1), 0o644)
	old := unwatchedPoll
	unwatchedPoll = 5 * time.Millisecond
	t.Cleanup(func() { unwatchedPoll = old })
	return d, func(kv ...any) map[string]any { return gate(t, "stop-gate", d, stopIn(sid, kv...), nil) }
}

// V169 (D4): the executive ends its turn with a unit line live and no taco
// wait live; the stop gate sends it on to arm the wait.
func TestStopGateExecutiveUnwatched(t *testing.T) {
	_, stop := execUnwatched(t, "77777777-1111-4222-8333-444444444444")
	out := stop()
	r, _ := out["reason"].(string)
	if out["decision"] != "block" || !strings.Contains(r, "taco wait") {
		t.Fatalf("a live unit, no wait live: the executive's stop is blocked: %v", out)
	}
}

// V169's cut: an executive's Stop at 23:18:45Z beside a live unit and no
// wait, which v0.0.3's gate passed, is blocked.
func TestReplayV169Unwatched(t *testing.T) {
	var stop map[string]any
	for _, ln := range replayCut(t, "V169.jsonl", "") {
		var r map[string]any
		json.Unmarshal([]byte(ln), &r)
		if r["event"] == "Stop" && r["kind"] == "event" {
			stop = r
		}
		if r["hook"] == "stop-gate" && r["decision"] != "pass" {
			t.Fatalf("the cut's gate decision: %v", r)
		}
	}
	_, gateOf := execUnwatched(t, stop["sid"].(string))
	f, _ := stop["f"].(map[string]any)
	out := gateOf("stop_hook_active", f["stop_hook_active"])
	if r, _ := out["reason"].(string); out["decision"] != "block" || !strings.Contains(r, "Run taco wait in the background") {
		t.Errorf("V169.jsonl's Stop: %v", out)
	}
}

// D4's refusal cases: the gate's block holds only for the executive with a
// line standing and no wait live, nor while one starts.
func TestStopGateUnwatchedRefusals(t *testing.T) {
	const sid = "77777777-1111-4222-8333-444444444444"
	d, stop := execUnwatched(t, sid)
	blocked := func(out map[string]any) bool {
		r, _ := out["reason"].(string)
		return out["decision"] == "block" && strings.Contains(r, "no taco wait is live")
	}
	if blocked(stop("stop_hook_active", true)) || blocked(gate(t, "stop-gate", d, stopIn("88888888-1111-4222-8333-444444444444"), nil)) {
		t.Error("its second stop, or another session's, passes")
	}
	lk, _ := holdWaitLock(d)
	if blocked(stop()) {
		t.Error("a live wait watches")
	}
	lk.Close()
	unwatchedPoll = 20 * time.Millisecond
	go func() { // the wait starting in the background takes the lock a moment later
		time.Sleep(60 * time.Millisecond)
		lk, _ := holdWaitLock(d)
		time.Sleep(time.Second)
		lk.Close()
	}()
	if blocked(stop()) {
		t.Error("the wait starting")
	}
	time.Sleep(1100 * time.Millisecond)
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	write(t, inv, strings.SplitAfterN(readFileT(t, inv), "\n", 2)[0], 0o644)
	if blocked(stop()) {
		t.Error("no line stands: passes")
	}
}

// (6) While it reviews, the architect alone commits, and the doc and the
// ledger alone; after its hand-off, nothing.
func TestRefreshCommits(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	pane, sid := reviewLine(d)[2], reviewLine(d)[3]
	doc, ledger, code := filepath.Join(d, "work", "plans", "coord.md"), filepath.Join(d, "work", "ledger.md"), filepath.Join(d, "src", "x.go")
	write(t, doc, readFileT(t, doc)+"- adapted\n", 0o644)
	write(t, ledger, "# ledger\n- a line\n", 0o644)
	write(t, code, "package x\n", 0o644)
	if c, _, errOut := call(t, d, "commit", "-m", "Step log: x", "work/plans/coord.md"); c != exitUsage || !strings.Contains(errOut, "t-architect-r1 in pane w1:p8 is reviewing this run: until its hand-off") {
		t.Errorf("the old executive's commit: %d %q", c, errOut)
	}
	asArch(t, d)
	for _, p := range [][]string{{"src/x.go"}, {"work/plans/coord.md", "src/x.go"}, {"."}, {"work"}} {
		if c, _, errOut := call(t, d, append([]string{"commit", "-m", "Step log: x"}, p...)...); c != exitUsage || !strings.Contains(errOut, "changes the run's doc (work/plans/coord.md) and the ledger, nothing else") {
			t.Errorf("%q: %d %q", p, c, errOut)
		}
	}
	write(t, filepath.Join(d, "work", "scratch", "board-red"), "", 0o644)
	if out := stop(t, d, stopIn(sid, "last_assistant_message", greenYAML)); !passes(out) {
		t.Errorf("the review's Stop: no end check, no board of its own: %v", out)
	}
	os.Remove(filepath.Join(d, "work", "scratch", "board-red"))
	os.Remove(code)
	c, out, errOut := call(t, d, "commit", "-m", "Step log: on track", "work/plans/coord.md", "work/ledger.md")
	if c != exitOK || !strings.HasPrefix(out, "OK commit ") || gitOut(d, "log", "-1", "--format=%s") != "Step log: on track" {
		t.Errorf("its commit: %d %q %q", c, out, errOut)
	}
	// A child's checkout, through TACO_ROOT, and a folder with no harness.
	kid := withOrigin(t, spawnFixture(t, filepath.Dir(d), "kid", ""))
	write(t, filepath.Join(kid, "c.txt"), "c\n", 0o644)
	t.Setenv("TACO_ROOT", d)
	if c, _, errOut := call(t, kid, "commit", "-m", "Step log: x", "c.txt"); c != exitUsage || !strings.Contains(errOut, "nothing else") {
		t.Errorf("a child's commit: %d %q", c, errOut)
	}
	t.Setenv("TACO_ROOT", "")
	// In a loop the ledger is the conductor's.
	gitT(t, d, "checkout", "-q", "-b", "run/r1")
	if r := reviewRefusal(&env{getenv: os.Getenv}, d, sid, ledger, true); r == "" {
		t.Error("a loop's review changes no ledger")
	}
	gitT(t, d, "checkout", "-q", "main")
	gitT(t, d, "branch", "-q", "-D", "run/r1")

	handOff(t, d, s)
	write(t, doc, readFileT(t, doc)+"- late\n", 0o644)
	as(t, sid, pane)
	if c, _, errOut := call(t, d, "commit", "-m", "Step log: late", "work/plans/coord.md"); c != exitUsage || !strings.Contains(errOut, "This review ended") {
		t.Errorf("after its hand-off: %d %q", c, errOut)
	}
	if out := stop(t, d, stopIn(sid)); !passes(out) {
		t.Errorf("its last Stop: %v", out)
	}
}

// (7) A pending row or loop event is neither lost nor repeated across the
// hand-off, and the conductor keeps its loop lines.
func TestRefreshPending(t *testing.T) {
	unit := "#### U.9 Unit\nTier: common\nWrites: src/\nDone: y\n- [ ] `evidence:`\n"
	for _, c := range []struct{ name, row, want, parallel string }{
		{"HUMAN", "#### H.1 Read (developer row)\nDone: y\n- [ ] `evidence:`\n\n", "HUMAN H.1: ", ""},
		{"CLOSEOUT", "#### X.0 Close (the executive)\nDone: y\n- [ ] `evidence:`\n\n", "CLOSEOUT X.0: ", ""},
		{"GROUP", "#### U.8 Unit\nTier: common\nWrites: a/\nDone: y\n- [ ] `evidence:`\n\n", "GROUP g = U.8, U.9: ", "Parallel: g = U.8, U.9 · apart\n\n"},
		{"ASK", "", "ASK r1 q1 ", ""},
	} {
		for _, told := range []bool{false, true} { // the old executive told of it and not yet acting
			if told && c.name == "ASK" {
				continue
			}
			t.Run(fmt.Sprintf("%s told=%v", c.name, told), func(t *testing.T) {
				doc := "# t\nCommit prefix: `T <unit>: …`\n\n" + c.parallel + "### Phase 1 — one\n\n" + c.row + unit + "\n## Step log\n\n- 2026-01-01 · architect · drafted\n"
				d, s := refreshFix(t, doc, "")
				setJSON(t, d, projectJSON, "build_order", `"work/bo.md"`)
				write(t, filepath.Join(d, "work", "bo.md"), runsTable("running"), 0o644)
				gitT(t, d, "add", "-A")
				gitT(t, d, "commit", "-q", "-m", "T U.0: build order")
				gitT(t, d, "push", "-q", "origin", "main")
				run := filepath.Join(filepath.Dir(d), "t-r1")
				loopD := filepath.Join(run, filepath.Base(d))
				gitT(t, d, "worktree", "add", "-q", "-b", "run/r1", loopD)
				inv := filepath.Join(d, "work", "scratch", "executive.md")
				loopLine := "loop r1 wL " + run + " - -\n"
				write(t, inv, readFileT(t, inv)+loopLine, 0o644)
				live(t, s, "t-r1-architect", "wL wL:p2 "+loopD)
				write(t, filepath.Join(s, "status-t-r1-architect"), "working", 0o644)
				if told {
					if _, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, c.want) {
						t.Fatalf("told: %q", out)
					}
				}
				setHeader(d, "due", "asked")
				write(t, filepath.Join(s, "status-t-architect-r1"), "working", 0o644)
				if _, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "OK refresh ") || strings.Contains(out, c.want) {
					t.Fatalf("the review first: %q", out)
				}
				if c.name == "ASK" {
					write(t, filepath.Join(loopD, "work", "scratch", "asks", "q1.md"), "ask q1 unit=L.1 blocks=-\n", 0o644)
				}
				if _, out := waitCall(t, d, "--timeout", "0"); out != timeoutLine {
					t.Errorf("under the review: %q", out)
				}
				sid := handOff(t, d, s)
				as(t, sid, "w1:p9")
				write(t, filepath.Join(s, "status-t-u-9"), "working", 0o644)
				seen := 0
				for i := 0; i < 3; i++ {
					if i == 1 { // an answered ask, so a repeat would be a second report
						write(t, filepath.Join(loopD, "work", "scratch", "asks", "q1.md"), "ask q1 unit=L.1 blocks=-\nanswer abc1234\n", 0o644)
					}
					_, out := waitCall(t, d, "--timeout", "0")
					seen += strings.Count(out, c.want)
				}
				if seen != 1 {
					t.Errorf("the new executive is told %d times", seen)
				}
				if b := readFileT(t, inv); !strings.Contains(b, "loop r1 wL "+run+" - ") {
					t.Errorf("the conductor's loop line: %q", b)
				}
			})
		}
	}
}

// (7) A loop's executive refreshes in its own checkout, workspace and names.
func TestRefreshLoop(t *testing.T) {
	d, s := refreshFix(t, phaseDoc(30, 3, ""), "")
	setJSON(t, d, projectJSON, "build_order", `"work/bo.md"`)
	write(t, filepath.Join(d, "work", "bo.md"), runsTable("running"), 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "T U.0: build order")
	gitT(t, d, "push", "-q", "origin", "main")
	run := filepath.Join(filepath.Dir(d), "t-r1")
	l := filepath.Join(run, filepath.Base(d))
	gitT(t, d, "worktree", "add", "-q", "-b", "run/r1", l)
	gitT(t, l, "push", "-q", "-u", "origin", "run/r1")
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	main0 := readFileT(t, inv) + "loop r1 wL " + run + " - -\n"
	write(t, inv, main0, 0o644)
	write(t, filepath.Join(l, "work", "scratch", "executive.md"), "# executive t-r1-executive-r3 "+oldSID+" started=- progress="+now()+" refresh=3 handoff=- doc=work/plans/coord.md base=- cleared=20 due=count\n", 0o644)
	live(t, s, "t-r1-executive-r3", "wL wL:p1 "+l)
	as(t, oldSID, "wL:p1")
	t.Setenv("HERDR_WORKSPACE_ID", "wL")
	write(t, filepath.Join(s, "status-t-r1-architect-r4"), "working", 0o644)
	if code, out := waitCall(t, l, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "OK spawn t-r1-architect-r4 ") || tabArg(t, s, "--workspace") != "wL" || tabArg(t, s, "--cwd") != l {
		t.Fatalf("the loop's review: %d %q", code, out)
	}
	if lastPrompt(t, s) != "/architect review-and-refresh work/plans/coord.md --old t-r1-executive-r3" {
		t.Errorf("prompt: %q", lastPrompt(t, s))
	}
	// The conductor sees a loop at work, not a finished or a gone one.
	e := &env{strings.NewReader(""), &strings.Builder{}, &strings.Builder{}, d, os.Getenv}
	if ev, _ := loopEvent(e, d, true); ev != "" {
		t.Errorf("the conductor's event during the review: %q", ev)
	}
	sid := handOff(t, l, s)
	if hdr(l, "name") != "t-r1-executive-r4" || hdr(l, "refresh") != "4" || hdr(l, "handoff") != "t-r1-executive-r3,t-r1-architect-r4" || hdr(l, "sid") != sid || tabArg(t, s, "--workspace") != "wL" {
		t.Errorf("the loop's header: %q", readFileT(t, filepath.Join(l, "work", "scratch", "executive.md")))
	}
	if readFileT(t, inv) != main0 {
		t.Errorf("the conductor's inventory changed: %q", readFileT(t, inv))
	}
}

// A session the developer starts is a fresh executive: its claim resets the
// count and a due count or context; a phase's or the developer's review stays due.
func TestRefreshClaim(t *testing.T) {
	for _, c := range [][2]string{{"count", ""}, {"context", ""}, {"phase", "phase"}, {"asked", "asked"}} {
		d, s := refreshFix(t, phaseDoc(30, 3, ""), "cleared=22 due="+c[0])
		hd, _ := header(d)
		os.Remove(filepath.Join(s, "live", "t-executive-r0"))
		os.MkdirAll(filepath.Join(s, "anon"), 0o755)
		write(t, filepath.Join(s, "anon", "a"), "w1 w1:p5 shell\n", 0o644)
		as(t, newSID(), "w1:p5")
		e := &env{strings.NewReader(""), &strings.Builder{}, &strings.Builder{}, d, os.Getenv}
		if l := claim(e, d, hd); !strings.HasPrefix(l, "OK claim ") || hdr(d, "cleared") != "0" || hdr(d, "due") != c[1] {
			t.Errorf("%s: %q cleared=%s due=%s", c[0], l, hdr(d, "cleared"), hdr(d, "due"))
		}
	}
}

// taco check reads refresh_units as it reads no_progress_hours.
func TestRefreshUnitsKey(t *testing.T) {
	for v, n := range map[string]int{"0": 0, "7": 7} {
		d := t.TempDir()
		write(t, filepath.Join(d, projectJSON), `{"refresh_units": `+v+`}`, 0o644)
		if got := refreshUnits(d); got != n {
			t.Errorf("%s: %s", v, strconv.Itoa(got))
		}
	}
	if refreshUnits(t.TempDir()) != 20 {
		t.Error("absent is 20")
	}
}

// the faults a fresh review of the code found.
func reviewEnv(d string) *env {
	return &env{strings.NewReader(""), &strings.Builder{}, &strings.Builder{}, d, os.Getenv}
}

// The takeover grace is measured from the first header this wait ever saw, so
// after a hand-off whose start failed (header restored) the retry has none.
func TestReviewStaleGrace(t *testing.T) {
	d, _ := opened(t, phaseDoc(30, 3, ""))
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	was := readFileT(t, inv)
	takeoverGrace = 600 * time.Millisecond
	done := make(chan string, 1)
	go func() {
		var o, e strings.Builder
		cmdWait(&env{strings.NewReader(""), &o, &e, d, os.Getenv}, []string{"--timeout", "20"})
		done <- o.String()
	}()
	time.Sleep(300 * time.Millisecond)
	var ls []string
	for _, l := range lines(was) {
		if !isReview(strings.Fields(l)) {
			ls = append(ls, l)
		}
	}
	h := strings.Replace(strings.Replace(ls[0], oldSID, newSID(), 1), "t-executive-r0", "t-executive-r1", 1) + " takeover=" + oldSID
	set := func(b string) { editInv(d, func(string) (string, bool) { return b, true }) }
	set(h + "\n") // the first hand-off's header
	time.Sleep(200 * time.Millisecond)
	set(was) // its start failed: restore()
	time.Sleep(700 * time.Millisecond)
	set(h + "\n") // the retry, its start under way: no agent yet
	select {
	case o := <-done:
		t.Errorf("inside the retry's grace, at once: %q", o)
	case <-time.After(300 * time.Millisecond):
	}
	set(strings.Replace(h, " takeover="+oldSID, "", 1) + "\n")
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
}

// A respawn over an executive not yet (or not now) in herdr leaves it out of
// handoff=, so when it comes up its first wait claims the run back.
func TestReviewRespawnTwoExecutives(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	sid1 := handOff(t, d, s)
	os.Remove(filepath.Join(s, "live", "t-executive-r1")) // its start is still under way
	asOld(t)
	write(t, filepath.Join(s, "tab-pane"), "w1:p10\n", 0o644)
	if code, out, e := call(t, d, "spawn", "refresh", "executive", "work/plans/coord.md"); code != exitOK {
		t.Fatalf("%d %q %q", code, out, e)
	}
	live(t, s, "t-executive-r1", "w1 w1:p9 "+d)
	as(t, sid1, "w1:p9")
	_, out := waitCall(t, d, "--timeout", "0")
	if hdr(d, "name") != "t-executive-r2" {
		t.Errorf("r1 took the run from the live r2: header name=%s sid=%s\n%s", hdr(d, "name"), hdr(d, "sid"), out)
	}
}

// The new executive's first turn meets the usage limit.
func TestReviewTakeoverLimit(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	sid := handOff(t, d, s)
	asOld(t)
	write(t, filepath.Join(s, "status-t-executive-r1"), "idle", 0o644)
	transcript(t, sid, "You've hit your limit")
	logRecs(t, d, sid, `{"kind":"event","event":"StopFailure","f":{"error":"rate_limit"},"t":"`+ts(0)+`"}`)
	hd, _ := header(d)
	if out, done := watchTakeover(reviewEnv(d), d, oldSID, hd, time.Now().Add(-time.Hour), wallClock()); done {
		t.Errorf("woken into the limit: %q", out)
	}
	// The old one's own turn on that event meets the same limit, no wait live.
	woke := false
	oldWake := startWake
	startWake = func(string) { woke = true }
	defer func() { startWake = oldWake }()
	logEvent(&hookInput{e: reviewEnv(d), root: d, payload: map[string]any{"hook_event_name": "StopFailure", "session_id": oldSID, "error": "rate_limit"}})
	if !woke {
		t.Error("no wake started: nothing resumes either session at the reset")
	}
}

// endHandoff writes back a handoff= read before the hand-off.
func TestReviewEndHandoffStale(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	live(t, s, "t-old-unit", "w1 w1:p4 "+d)
	addHandoff(d, "t-old-unit")
	hd, _ := header(d) // the old wait's pass reads the header, then spends up to 20 s in taco end
	handOff(t, d, s)
	asOld(t)
	endHandoff(reviewEnv(d), d, hd)
	if !strings.Contains(hdr(d, "handoff"), "t-executive-r0") || hdr(d, "reviewed") == "" {
		t.Errorf("the hand-off's handoff= and reviewed= were lost: %q", readFileT(t, filepath.Join(d, "work", "scratch", "executive.md")))
	}
	setHeader(d, "takeover", "") // the new executive's first wait
	h2, _ := header(d)
	if l := claim(reviewEnv(d), d, h2); strings.HasPrefix(l, "OK claim") {
		t.Errorf("the old executive takes the run back: %s", l)
	}
}

// A review start refused before its count never reaches the cap.
func TestReviewStartSpins(t *testing.T) {
	d, s := refreshFix(t, phaseDoc(30, 3, ""), "due=asked")
	live(t, s, "t-architect-r1", "w1 w1:p6 "+d)
	write(t, filepath.Join(s, "status-t-architect-r1"), "working", 0o644)
	for i := 0; i < 6; i++ {
		_, out := waitCall(t, d, "--timeout", "0")
		if i == 5 && strings.Contains(out, "it tries the start once more") {
			t.Errorf("wait %d, reviews=%q: %q", i+1, hdr(d, "reviews"), out)
		}
	}
}

// A claim drops due=count and leaves reviews=.
func TestReviewClaimKeepsReviews(t *testing.T) {
	d, s := refreshFix(t, phaseDoc(30, 3, ""), "cleared=22 due=count reviews=2")
	os.Remove(filepath.Join(s, "live", "t-executive-r0"))
	os.MkdirAll(filepath.Join(s, "anon"), 0o755)
	write(t, filepath.Join(s, "anon", "a"), "w1 w1:p5 shell\n", 0o644)
	as(t, newSID(), "w1:p5")
	hd, _ := header(d)
	claim(reviewEnv(d), d, hd)
	setHeader(d, "due", "count") // 20 units later
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "OK spawn t-architect-r1") {
		t.Errorf("a new refresh's first review: due=%s reviews=%s %q", hdr(d, "due"), hdr(d, "reviews"), out)
	}
}

// The restart of a review has no check that the review failed.
func TestReviewRestartKillsWorking(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	sid := reviewLine(d)[3]
	// A subagent's approved call that runs two minutes: no record until it ends.
	logRecs(t, d, sid,
		`{"kind":"event","event":"PreToolUse","aid":"a1","tool":"Bash","tuid":"x1","text":"go test ./...","t":"`+ts(2*time.Minute)+`"}`,
		`{"kind":"event","event":"PermissionRequest","aid":"a1","tool":"Bash","text":"go test ./...","t":"`+ts(2*time.Minute)+`"}`)
	asOld(t)
	_, out := waitCall(t, d, "--timeout", "0")
	code, sp, _ := call(t, d, "spawn", "refresh", "architect", "work/plans/coord.md")
	cl, _ := os.ReadFile(filepath.Join(s, "closed"))
	if strings.Contains(out, "the review failed: taco spawn refresh architect") && code == exitOK && strings.Contains(string(cl), "w1:p8") {
		t.Errorf("a working architect was closed on the event's act: %q; %q", out, sp)
	}
}

// A main-session dialog, and the pass after the developer answered it.
func TestReviewRestartAfterAnswer(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	sid := reviewLine(d)[3]
	write(t, filepath.Join(s, "status-t-architect-r1"), "blocked", 0o644)
	logRecs(t, d, sid, `{"kind":"event","event":"PermissionRequest","tool":"Bash","t":"`+ts(2*time.Minute)+`"}`)
	asOld(t)
	waitCall(t, d, "--timeout", "0")
	// the developer answers it; the architect goes on
	logRecs(t, d, sid, `{"kind":"event","event":"PostToolUse","tool":"Bash","t":"`+ts(0)+`"}`)
	write(t, filepath.Join(s, "status-t-architect-r1"), "working", 0o644)
	if code, out, _ := call(t, d, "spawn", "refresh", "architect", "work/plans/coord.md"); code == exitOK {
		t.Errorf("closed while working: %q", out)
	}
}

// Both reviews reported failed; the architect hands off before the old
// executive's no-review spawn runs.
func TestReviewLateNoReview(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	setHeader(d, "reviews", "2")
	handOff(t, d, s)
	asOld(t)
	write(t, filepath.Join(s, "tab-pane"), "w1:p10\n", 0o644)
	if code, out, _ := call(t, d, "spawn", "refresh", "executive", "work/plans/coord.md"); code == exitOK {
		t.Errorf("a second fresh executive over the one just handed over to (r1 live): %q name=%s handoff=%s", out, hdr(d, "name"), hdr(d, "handoff"))
	}
}

// The wait killed between the review's start and its line's pane.
func TestReviewPaneDash(t *testing.T) {
	d, _ := opened(t, phaseDoc(30, 3, ""))
	asArch(t, d)
	u := reviewLine(d)
	u[2] = "-"
	u[5] = time.Now().Add(-6 * time.Minute).UTC().Format("2006-01-02T15:04:05Z")
	setUnitLine(d, reviewID, strings.Join(u, " "))
	waitLine := func() {
		asOld(t)
		for i := 0; i < 2; i++ {
			waitCall(t, d, "--timeout", "0")
		}
		as(t, u[3], "w1:p8")
	}
	waitLine()
	doc := filepath.Join(d, "work", "plans", "coord.md")
	write(t, doc, readFileT(t, doc)+"- adapted\n", 0o644)
	if c, out, e := call(t, d, "commit", "-m", "Step log: x", "work/plans/coord.md"); c != exitOK {
		t.Errorf("the architect's own commit: %d %q %q", c, out, e)
	}
	if c, out, _ := call(t, d, "spawn", "refresh", "executive", "work/plans/coord.md"); c != exitOK {
		t.Errorf("its hand-off: %d %q", c, out)
	}
}

// The pane id of a closed review, taken by the fresh executive.
func TestReviewReviewedPane(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	setHeader(d, "reviews", "2")
	write(t, filepath.Join(s, "status-t-architect-r1"), "idle", 0o644) // it stopped
	asOld(t)
	if c, out, e := call(t, d, "spawn", "refresh", "executive", "work/plans/coord.md"); c != exitOK {
		t.Fatalf("%d %q %q", c, out, e)
	}
	if r := reviewRefusal(&env{getenv: func(k string) string {
		if k == "HERDR_PANE_ID" {
			return "w1:p8"
		}
		return ""
	}}, d, hdr(d, "sid"), filepath.Join(d, "work", "ledger.md"), false); r != "" {
		t.Errorf("the new executive on w1:p8, reviewed=%s: %s", hdr(d, "reviewed"), r)
	}
}

// A request left open by a subagent that logged no end, then a Stop with no
// background task (past every request by readUnit's own rule), then later
// turns and a GREEN beside an unrelated background task.
func TestReviewOrphanAsk(t *testing.T) {
	d, _ := waitFix(t)
	logRecs(t, d, coordSID,
		`{"kind":"event","event":"PreToolUse","aid":"a1","tool":"Bash","tuid":"x1","text":"ls","t":"`+ts(time.Hour)+`"}`,
		`{"kind":"event","event":"PermissionRequest","aid":"a1","tool":"Bash","text":"ls","t":"`+ts(time.Hour)+`"}`,
		stopRecAt(2, 50*time.Minute),
		`{"kind":"event","event":"UserPromptSubmit","t":"`+ts(40*time.Minute)+`"}`,
		stopRec(150), gateSaw(t, d, "U.1", greenYAML))
	_, out := waitCall(t, d, "--timeout", "0")
	if !strings.Contains(out, "OK exit U.1") {
		t.Errorf("the GREEN is never cleared: %q", out)
	}
}

// A Refresh: phase whose last-recorded unit is not its last in doc order.
func TestReviewRefreshOrder(t *testing.T) {
	doc := strings.Replace(phaseDoc(3, 1, "Refresh: yes\n"), "#### P.3 Unit\nTier: common\nWrites: src/\nDone: y\n- [ ]", "#### P.3 Unit\nTier: common\nWrites: src/\nDone: y\n- [x]", 1)
	d, _ := refreshFix(t, doc, "cleared=2")
	if code, out, e := call(t, d, "record", "P.2", "--evidence", "abc1234"); code != exitOK {
		t.Fatalf("%d %q %q", code, out, e)
	}
	if hdr(d, "due") != "phase" {
		t.Errorf("due=%q though the phase is marked done: %v", hdr(d, "due"), strings.Contains(readFileT(t, filepath.Join(d, "work", "plans", "coord.md")), "Refreshed: "))
	}
}

// A start still under way for the line (pane -, under five minutes): the
// architect itself commits and hands off, known by its session id.
func TestReviewPaneDashEarly(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	asArch(t, d)
	u := reviewLine(d)
	u[2], u[5] = "-", now()
	setUnitLine(d, reviewID, strings.Join(u, " "))
	doc := filepath.Join(d, "work", "plans", "coord.md")
	write(t, doc, readFileT(t, doc)+"- adapted\n", 0o644)
	if c, out, e := call(t, d, "commit", "-m", "Step log: x", "work/plans/coord.md"); c != exitOK {
		t.Errorf("its commit: %d %q %q", c, out, e)
	}
	write(t, filepath.Join(s, "tab-pane"), "w1:p9\n", 0o644)
	if c, out, _ := call(t, d, "spawn", "refresh", "executive", "work/plans/coord.md"); c != exitOK || hdr(d, "reviewed") != u[3]+",w1:p8" {
		t.Errorf("its hand-off: %d %q reviewed=%s", c, out, hdr(d, "reviewed"))
	}
}

// The lines' own lock: no unit's line beside the review's, nor the other way.
func TestReviewLineRace(t *testing.T) {
	d, _ := opened(t, phaseDoc(30, 3, ""))
	u := strings.Join(reviewLine(d), " ")
	unit := strings.Replace(strings.Replace(u, "review ", "P.4 ", 1), "t-architect-r1", "t-p-4", 1)
	if err := setUnitLine(d, "P.4", unit); err == nil || unitLine(d, "P.4") != nil {
		t.Errorf("a unit's line beside the review's: %v", err)
	}
	dropUnitLine(d, reviewID)
	if err := setUnitLine(d, "P.4", unit); err != nil {
		t.Fatal(err)
	}
	if err := setUnitLine(d, reviewID, u); err == nil || reviewLine(d) != nil {
		t.Errorf("the review's line beside a unit's: %v", err)
	}
}

// The wake the hook starts for the old executive while it watches the new
// one's start prompts that old one, and lets go once the run is taken over.
func TestReviewTakeoverWake(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	handOff(t, d, s)
	asOld(t)
	transcript(t, oldSID, "You've hit your limit")
	logRecs(t, d, oldSID, `{"kind":"event","event":"StopFailure","f":{"error":"rate_limit"},"t":"`+ts(2*time.Hour)+`"}`)
	if code, out := waitCall(t, d, "--wake"); code != exitOK || !strings.HasPrefix(out, "RESUMED t-executive-r0 ") || !strings.HasPrefix(lastPrompt(t, s), "RESUMED t-executive-r0 ") {
		t.Errorf("the old one's wake: %d %q", code, out)
	}
	logRecs(t, d, oldSID, `{"kind":"event","event":"StopFailure","f":{"error":"rate_limit"},"t":"`+ts(0)+`"}`)
	done := make(chan int, 1)
	go func() {
		var o, e strings.Builder
		done <- cmdWait(&env{strings.NewReader(""), &o, &e, d, os.Getenv}, []string{"--wake"})
	}()
	time.Sleep(200 * time.Millisecond)
	setHeader(d, "takeover", "")
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("the wake keeps the lock from the new executive's first wait")
		dropUnitLine(d, "x")
	}
}

// A review architect at a dialog of its main session while herdr reads it
// working (a background agent runs): the DIALOG is a dialog to answer, not a
// failed review, and a restart of it is not refused for herdr's word.
func TestReviewDialogWorking(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	sid := reviewLine(d)[3]
	write(t, filepath.Join(s, "status-t-architect-r1"), "working", 0o644)
	logRecs(t, d, sid, `{"kind":"event","event":"PermissionRequest","tool":"Bash","text":"ls","t":"`+ts(2*time.Minute)+`"}`)
	asOld(t)
	_, out := waitCall(t, d, "--timeout", "0")
	if !strings.HasPrefix(out, "DIALOG ") {
		t.Fatalf("no DIALOG for the main-session request: %q", out)
	}
	if strings.Contains(out, "review failed") || !strings.Contains(out, "\nls\n") {
		t.Errorf("the DIALOG is reported as a failure, or without its command: %q", out)
	}
	code, sp, _ := call(t, d, "spawn", "refresh", "architect", "work/plans/coord.md")
	if code == exitOK {
		return // the restart ran
	}
	for i := 0; i < 3; i++ {
		if _, again := waitCall(t, d, "--timeout", "0"); again == timeoutLine {
			t.Errorf("the restart was refused (%q) and wait %d reports nothing: %q (DIALOG was %q; closed: %v)", strings.TrimSpace(sp), i+1, again, strings.TrimSpace(out), exists(filepath.Join(s, "closed")))
			return
		}
	}
}

// a new executive's first wait that does not get the lock leaves
// takeover= as it was, so the old wait keeps watching.
func TestTakeoverKeptWhenLockNotHeld(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	sid := handOff(t, d, s)
	lk, _ := holdWaitLock(d) // the old executive's wait, mid-pass
	defer lk.Close()
	old := lockPatience
	lockPatience = 300 * time.Millisecond
	defer func() { lockPatience = old }()
	as(t, sid, "w1:p9")
	code, out := waitCall(t, d, "--timeout", "0")
	if code != exitFail || !strings.HasPrefix(out, "FAIL wait: a wait is live") {
		t.Fatalf("the new wait without the lock: %d %q", code, out)
	}
	if got := hdr(d, "takeover"); got != oldSID {
		t.Errorf("takeover=%q after the new wait failed to get the lock, want %q", got, oldSID)
	}
	hd, _ := header(d)
	if ev, done := watchTakeover(reviewEnv(d), d, oldSID, hd, time.Now(), wallClock()); done && strings.HasPrefix(ev, "OK refreshed") {
		t.Errorf("the old wait's next pass: %q, though the new executive's wait failed", ev)
	}
}

// a review opened by hand whose restart fails to start holds spawns as a
// wait-started one does.
func TestHandReviewFailedRestartSpawnsNothing(t *testing.T) {
	d, s := refreshFix(t, phaseDoc(30, 3, ""), "")
	write(t, filepath.Join(s, "status-t-architect-r1"), "working", 0o644)
	if code, out, errOut := call(t, d, "spawn", "refresh", "architect", "work/plans/coord.md"); code != exitOK || reviewLine(d) == nil {
		t.Fatalf("the review opened by hand: %d %q %q", code, out, errOut)
	}
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "OK refresh t-architect-r1 ") {
		t.Fatalf("the review watched: %q", out)
	}
	os.Remove(filepath.Join(s, "live", "t-architect-r1")) // the review fails
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "the review failed: taco spawn refresh architect") {
		t.Fatalf("its failure: %q", out)
	}
	write(t, filepath.Join(s, "start-fail"), "", 0o644)
	if code, out, _ := call(t, d, "spawn", "refresh", "architect", "work/plans/coord.md"); code != exitFail {
		t.Fatalf("the restart fails to start: %d %q", code, out)
	}
	os.Remove(filepath.Join(s, "start-fail"))
	_, out := waitCall(t, d, "--timeout", "0")
	if strings.Contains(out, "OK spawn t-p-") || !strings.Contains(out, "ERROR refresh: the review failed to start twice") {
		t.Errorf("the next wait with the review owed: line=%v due=%q reviews=%q\n%q", reviewLine(d), hdr(d, "due"), hdr(d, "reviews"), out)
	}
}

// the automatic review does not start where the checkout's
// architect skill has no review-and-refresh mode, and says so once.
func TestRefreshSkippedWithoutTheMode(t *testing.T) {
	d, s := refreshFix(t, phaseDoc(30, 3, ""), "due=asked")
	write(t, filepath.Join(d, ".claude", "skills", "architect", "SKILL.md"), "---\nname: architect\ndescription: plans\ndisable-model-invocation: true\n---\nan older architect\n", 0o644)
	write(t, filepath.Join(s, "status-t-architect-r1"), "working", 0o644)
	_, out := waitCall(t, d, "--timeout", "0")
	if strings.Contains(out, "OK refresh t-") || reviewLine(d) != nil || strings.Count(out, "OK refresh skipped: .claude/skills/architect/SKILL.md has no review-and-refresh mode") != 1 {
		t.Errorf("the first wait: line=%v\n%q", reviewLine(d), out)
	}
	if _, again := waitCall(t, d, "--timeout", "0"); strings.Contains(again, "refresh skipped") || hdr(d, "due") != "" {
		t.Errorf("said again: due=%q %q", hdr(d, "due"), again)
	}
}
