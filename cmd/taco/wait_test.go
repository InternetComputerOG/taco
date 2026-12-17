package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const waitDoc = "# wait\nCommit prefix: `T <unit>: …`\n\n### Phase 1 — build\n\n" +
	"#### U.1 Probe\nTier: common · Entry: signed off.\nWrites: src/\nDone: y\n- [ ] `evidence:`\n\n" +
	"#### U.2 Next\nTier: common · Entry: U.1 ticked.\nWrites: src/\nDone: y\n- [ ] `evidence:`\n\n" +
	"#### X.1 Close-out (the executive)\nDone: y\n- [ ] `evidence:`\n\n" +
	"## 9. Step log\n\n- 2026-01-01 · architect · drafted\n"

// waitFix is coordFix with waitDoc as the header's doc (U.1, U.2, then the
// executive's X.1), committed as "T U.1: doc" and boarded, U.1's line live
// on the stub herdr, and the loop polling every 10 ms. It returns the
// checkout and the stub's state folder.
func waitFix(t *testing.T) (string, string) {
	t.Helper()
	d := coordFix(t, "")
	setJSON(t, d, projectJSON, "long_unit", "0") // the fixture's line is days old: LONG is TestWaitLong's
	gitT(t, d, "commit", "-q", "-m", "fixture: long_unit off", "--", projectJSON)
	write(t, filepath.Join(d, "work", "plans", "coord.md"), waitDoc, 0o644)
	gitT(t, d, "add", "-A")
	logRun(t, d, gitT(t, d, "write-tree"), "")
	gitT(t, d, "commit", "-q", "-m", "T U.1: doc")
	gitT(t, d, "push", "-q", "origin", "main")
	s := stubHerdr(t)
	live(t, s, "t-u-1", "w1 w1:p3")
	old := waitPoll
	waitPoll = 10 * time.Millisecond
	t.Cleanup(func() { waitPoll = old })
	return d, s
}

// logRecs appends records to session sid's taco log in checkout d's repo.
func logRecs(t *testing.T, d, sid string, recs ...string) {
	t.Helper()
	p := logPath(&env{getenv: os.Getenv}, filepath.Base(d), sid)
	os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, r := range recs {
		f.WriteString(r + "\n")
	}
}

func ts(ago time.Duration) string { return time.Now().Add(-ago).UTC().Format(time.RFC3339Nano) }

func stopRec(bg int) string { return stopRecAt(bg, 0) }

func stopRecAt(bg int, ago time.Duration) string {
	return fmt.Sprintf(`{"kind":"event","event":"Stop","n":{"background_tasks":%d},"t":"%s"}`, bg, ts(ago))
}

func gateRec(decision string) string {
	return fmt.Sprintf(`{"kind":"hook","hook":"stop-gate","event":"Stop","decision":"%s","t":"%s"}`, decision, ts(0))
}

// gateSaw is what the stop gate does on a unit's Stop whose last message is
// msg (F71): unit's YAML saved in checkout d, or with none the message, and
// its pass record with the verdict and the message's size.
func gateSaw(t *testing.T, d, unit, msg string) string {
	t.Helper()
	y, v := readinessYAML(msg)
	r := map[string]any{"kind": "hook", "hook": "stop-gate", "event": "Stop", "decision": "pass", "t": ts(0), "verdict": v,
		"n": map[string]any{"last_assistant_message": len([]rune(msg))}}
	os.Remove(scratchOf(d, "yaml", unit))
	os.Remove(scratchOf(d, "last", unit))
	if y != "" {
		write(t, scratchOf(d, "yaml", unit), y, 0o644)
	} else {
		write(t, scratchOf(d, "last", unit), msg, 0o644)
	}
	b, _ := json.Marshal(r)
	return string(b)
}

// u1Line is U.1's inventory line, its fields after the sid.
func u1Line(t *testing.T, d string) []string {
	t.Helper()
	return unitLine(d, "U.1")
}

// resetU1 deletes U.1's log and sets its line back to cursor 0, phase work.
func resetU1(t *testing.T, d string) {
	t.Helper()
	os.Remove(logPath(&env{getenv: os.Getenv}, filepath.Base(d), coordSID))
	os.Remove(filepath.Join(d, "work", "scratch", "yaml-U.1.md"))
	setUnitLine(d, "U.1", "U.1 t-u-1 w1:p3 "+coordSID+" "+filepath.Base(d)+" "+time.Now().UTC().Format("2006-01-02T15:04:05Z")+" work 0 work/scratch/baseline-U.1.txt 0")
}

func waitCall(t *testing.T, d string, args ...string) (int, string) {
	t.Helper()
	code, out, errOut := call(t, d, append([]string{"wait"}, args...)...)
	if errOut != "" {
		t.Logf("stderr: %s", errOut)
	}
	return code, out
}

// newUnitClause is the act text's new-unit default (D6), on by default.
const newUnitClause = "; new work beyond the unit's step is a new unit in the doc, unless you judge otherwise and say why in a step-log line"

const timeoutLine = "TIMEOUT: nothing needed a session; run taco wait again\n"

// F5: a Stop with a background task is no event; the YAML's Stop after it
// clears the unit (exit --end --record), and the driver goes on.
func TestWaitF5(t *testing.T) {
	d, _ := waitFix(t)
	logRecs(t, d, coordSID, stopRec(100), gateSaw(t, d, "U.1", "Running the suite in the background."))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Fatalf("a Stop with a background task: %d %q", code, out)
	}
	if l := u1Line(t, d); l == nil || l[6] != "work" || l[9] != "0" {
		t.Fatalf("F54: the cursor holds at the Stop, no event: %q", l)
	}
	// as Claude Code logs it (comparison B): a MessageDisplay with the Stop, an idle_prompt after
	logRecs(t, d, coordSID, stopRec(2), `{"kind":"event","event":"MessageDisplay","t":"`+ts(0)+`"}`, gateSaw(t, d, "U.1", greenYAML),
		`{"kind":"event","event":"Notification","f":{"notification_type":"idle_prompt"},"t":"`+ts(0)+`"}`)
	code, out := waitCall(t, d, "--timeout", "0")
	for _, w := range []string{"OK end t-u-1 pane=w1:p3\n", "OK exit U.1 ended=t-u-1\n", "OK record U.1 commit=", "OK spawn t-u-2 pane=w1:p7 "} {
		if !strings.Contains(out, w) {
			t.Errorf("want %q in %q (%d)", w, out, code)
		}
	}
	if strings.Contains(out, "FAIL") || u1Line(t, d) != nil {
		t.Errorf("cleared, not a false done: %q", out)
	}
}

// D8: a headless unit is read from its log and its stream, never from
// herdr's agent_status: a turn's end is told once its SessionEnd is logged
// (its process gone, so a send-back can run), its act the send-back in its
// pane; a request the client denied is DENIED, never DIALOG, and a guard's
// deny in the same list is not; a GREEN clears it, closing its tab.
func TestWaitHeadless(t *testing.T) {
	d, s := waitFix(t)
	os.Remove(filepath.Join(s, "live", "t-u-1")) // herdr names no agent of a headless unit
	write(t, filepath.Join(s, "pane-w1:p3"), "w1 "+d+" claude unknown\n", 0o644)
	stream := filepath.Join(d, "work", "scratch", "stream-U.1.jsonl")
	write(t, stream, `{"type":"system","subtype":"init"}`+"\n", 0o644)
	result := func(cmds ...string) {
		var ds []string
		for _, c := range cmds {
			ds = append(ds, `{"tool_name":"Bash","tool_use_id":"x","tool_input":{"command":"`+c+`"}}`)
		}
		f, _ := os.OpenFile(stream, os.O_APPEND|os.O_WRONLY, 0o644)
		f.WriteString(`{"type":"result","permission_denials":[` + strings.Join(ds, ",") + `]}` + "\n")
		f.Close()
	}
	resetU1(t, d)
	start := func(src string) string {
		return `{"kind":"event","event":"SessionStart","f":{"source":"` + src + `"},"t":"` + ts(0) + `"}`
	}
	end := `{"kind":"event","event":"SessionEnd","f":{"reason":"other"},"t":"` + ts(0) + `"}`
	logRecs(t, d, coordSID, start("startup"), `{"kind":"event","event":"UserPromptSubmit","t":"`+ts(0)+`"}`, stopRec(2), gateSaw(t, d, "U.1", "A question for you?"))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Fatalf("a Stop before its SessionEnd (the process still runs): %d %q", code, out)
	}
	logRecs(t, d, coordSID, end)
	send := `write <your answer> to work/scratch/prompt-U.1.md, then herdr pane run w1:p3 "sh ` + filepath.Join(d, "work", "scratch", "stream-U.1.sh") + `"`
	code, out := waitCall(t, d, "--timeout", "0")
	if code != exitOK || !strings.HasPrefix(out, "IDLE U.1: answer t-u-1 by units.md §3 ("+send+")"+newUnitClause+", then taco wait\nA question for you?\n") {
		t.Fatalf("the turn's end once its process ended: %d %q", code, out)
	}
	if l := u1Line(t, d); l == nil || l[6] != "IDLE" {
		t.Fatalf("line %q", l)
	}
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("told once, never GONE: %d %q", code, out)
	}
	// The send-back resumes it: an act. A request permit did not allow is
	// denied with no dialog, and named in the result line.
	logRecs(t, d, coordSID, start("resume"), `{"kind":"event","event":"UserPromptSubmit","t":"`+ts(0)+`"}`,
		`{"kind":"event","event":"PermissionRequest","tool":"Bash","text":"git log --oneline -1","t":"`+ts(time.Minute)+`"}`,
		`{"kind":"hook","hook":"permit","tool":"Bash","decision":"pass","req":"git log --oneline -1","t":"`+ts(time.Minute)+`"}`)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("no DIALOG headless: %d %q", code, out)
	}
	result("git log --oneline -1", "sleep 30; echo bgdone")
	logRecs(t, d, coordSID, `{"kind":"event","event":"PostToolUseFailure","tool":"Bash","t":"`+ts(0)+`"}`, stopRec(2), gateSaw(t, d, "U.1", "I could not read the log."), end)
	code, out = waitCall(t, d, "--timeout", "0")
	if code != exitOK || !strings.HasPrefix(out, "DENIED U.1 Bash: ") || !strings.Contains(out, send) || !strings.Contains(out, "\nBash git log --oneline -1\n") || strings.Contains(out, "sleep 30") {
		t.Fatalf("a denied request: %d %q", code, out)
	}
	// A guard's deny alone is the unit's own to correct: the turn's IDLE.
	logRecs(t, d, coordSID, start("resume"), `{"kind":"event","event":"UserPromptSubmit","t":"`+ts(0)+`"}`)
	result("sleep 30; echo bgdone")
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", "Done?"), end)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "IDLE U.1: ") {
		t.Fatalf("a guard's deny: %d %q", code, out)
	}
	// A StopFailure is told at its run's SessionEnd, which is then no GONE.
	logRecs(t, d, coordSID, start("resume"), `{"kind":"event","event":"UserPromptSubmit","t":"`+ts(0)+`"}`, `{"kind":"event","event":"StopFailure","f":{"error":"server_error"},"t":"`+ts(0)+`"}`)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Fatalf("a StopFailure before its SessionEnd: %d %q", code, out)
	}
	logRecs(t, d, coordSID, end)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "IDLE U.1 StopFailure server_error: ") {
		t.Fatalf("a StopFailure at its SessionEnd: %d %q", code, out)
	}
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("its SessionEnd read again as GONE: %d %q", code, out)
	}
	// LONG's hand-off runs after the run's end, never typed into a live run.
	if a := withAct(d, "work/plans/coord.md", u1Line(t, d), "LONG U.1 ctx=1 age=1m0s", false); !strings.Contains(a, "(once taco wait tells this run's end, write commit, and write where you stand to work/scratch/prompt-U.1.md, then herdr pane run w1:p3 ") {
		t.Errorf("LONG headless: %q", a)
	}
	// A GREEN clears it: its tab closed, no agent to end.
	logRecs(t, d, coordSID, start("resume"), `{"kind":"event","event":"UserPromptSubmit","t":"`+ts(0)+`"}`, stopRec(2), gateSaw(t, d, "U.1", greenYAML), end)
	code, out = waitCall(t, d, "--timeout", "0")
	closed, _ := os.ReadFile(filepath.Join(s, "closed"))
	if !strings.Contains(out, "OK exit U.1 ended=t-u-1\n") || !strings.Contains(string(closed), "w1:p3") || strings.Contains(out, "FAIL") {
		t.Errorf("a headless GREEN: %d %q, closed %q", code, out, closed)
	}
}

// R.5 (F34): a conductor's merge hold. Taking it waits for the child's live
// unit line; under it the child's wait clears and records a finished unit
// but spawns nothing, and a new line is refused; a hold whose pane is gone,
// or 2h old, is released by the next wait, which then spawns.
func TestWaitMergeHold(t *testing.T) {
	d, s := waitFix(t)
	quietHold(t)
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	hold := func(args ...string) (int, string) {
		t.Helper()
		t.Setenv("HERDR_PANE_ID", "w9:p1")
		defer t.Setenv("HERDR_PANE_ID", "")
		code, out, _ := call(t, d, append([]string{"hold", "."}, args...)...)
		return code, out
	}
	write(t, filepath.Join(s, "pane-w9:p1"), "w9 /elsewhere claude idle", 0o644)
	if code, out := hold("--timeout", "0"); code != exitFail || !strings.HasPrefix(out, "FAIL hold: "+d+": unit U.1 is live as t-u-1") || mergeHold(readFileT(t, inv)) != nil {
		t.Fatalf("a live unit line: no hold: %d %q", code, out)
	}
	go func() { time.Sleep(100 * time.Millisecond); dropUnitLine(d, "U.1") }()
	code, out := hold("--timeout", "10")
	if code != exitOK || !strings.HasPrefix(out, "WAIT hold "+d+": unit U.1 is live as t-u-1\nOK hold "+d+" by - pane=w9:p1 at ") || mergeHold(readFileT(t, inv)) == nil {
		t.Fatalf("taking the hold waits for the line: %d %q", code, out)
	}
	t.Setenv("HERDR_PANE_ID", "w9:p2")
	if code, out, _ := call(t, d, "hold", ".", "--release"); code != exitFail || !strings.HasPrefix(out, "FAIL hold: - pane=w9:p1 holds ") {
		t.Errorf("another session's release: %d %q", code, out)
	}
	if code, out, _ := call(t, d, "hold", ".", "--timeout", "0"); code != exitFail || !strings.Contains(out, ": - pane=w9:p1 holds it since ") {
		t.Errorf("a second holder: %d %q", code, out)
	}
	t.Setenv("HERDR_PANE_ID", "")
	// A unit live under the hold (here its line put back) still clears and
	// records; U.2 is not spawned, and no new line lands.
	b := readFileT(t, inv)
	write(t, inv, b+"U.1 t-u-1 w1:p3 "+coordSID+" "+filepath.Base(d)+" "+time.Now().UTC().Format("2006-01-02T15:04:05Z")+" work 0 work/scratch/baseline-U.1.txt 0\n", 0o644)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", greenYAML))
	code, out = waitCall(t, d, "--timeout", "0")
	if !strings.Contains(out, "OK exit U.1 ended=t-u-1\n") || !strings.Contains(out, "OK record U.1 commit=") || strings.Contains(out, "OK spawn") || !strings.HasSuffix(out, timeoutLine) ||
		exists(filepath.Join(d, "work", "scratch", "kickoff-U.2.md")) || exists(filepath.Join(s, "start.args")) {
		t.Errorf("under the hold: cleared and recorded, nothing spawned: %d %q", code, out)
	}
	if err := setUnitLine(d, "U.2", "U.2 t-u-2 - x y z work 0 - 0"); err == nil || !strings.HasPrefix(err.Error(), errHeld+"- pane=w9:p1 holds ") || unitLine(d, "U.2") != nil {
		t.Errorf("a new line under the hold: %v", err)
	}
	// The holder's pane gone: the next wait releases it, saying so, and spawns.
	os.Remove(filepath.Join(s, "pane-w9:p1"))
	code, out = waitCall(t, d, "--timeout", "0")
	if !strings.HasPrefix(out, "OK hold released: - pane=w9:p1 since ") || !strings.Contains(out, ": its pane is gone\n") || !strings.Contains(out, "OK spawn t-u-2 ") || mergeHold(readFileT(t, inv)) != nil {
		t.Errorf("a gone holder's hold: %d %q", code, out)
	}
	// A live holder's hold 2h old is released too.
	write(t, filepath.Join(s, "pane-w9:p1"), "w9 /elsewhere claude idle", 0o644)
	write(t, inv, readFileT(t, inv)+holdLines(d, "x", "w9:p1", time.Now().Add(-mergeHoldAge).UTC().Format("2006-01-02T15:04:05Z")), 0o644)
	var o strings.Builder
	if mergeHeld(&env{stdout: &o, getenv: os.Getenv}, d, time.Now()) || !strings.HasSuffix(o.String(), ": older than 2h0m0s\n") || mergeHold(readFileT(t, inv)) != nil {
		t.Errorf("a 2h-old hold: %q", o.String())
	}
	// The review's case: exit writes record-<unit>.args before it drops the
	// line, so a record still to land (its doc commit to come) holds the take.
	dropUnitLine(d, "U.2")
	write(t, filepath.Join(d, "work", "scratch", "record-U.9.args"), "U.9\n", 0o644)
	if code, out := hold("--timeout", "0"); code != exitFail || !strings.Contains(out, ": a record is still to land (record-U.9.args); ") || mergeHold(readFileT(t, inv)) != nil {
		t.Errorf("a record to land: %d %q", code, out)
	}
	os.Remove(filepath.Join(d, "work", "scratch", "record-U.9.args"))
	t.Setenv("HERDR_PANE_ID", "w9:p1")
	if code, out, _ := call(t, d, "hold", ".", "--release"); code != exitOK || !strings.HasPrefix(out, "OK hold "+d+": none held") {
		t.Errorf("a release with none held: %d %q", code, out)
	}
}

// quietHold makes the take settle at once and start no watch, counting the
// watches it would start.
func quietHold(t *testing.T) *int {
	t.Helper()
	watched, sw, hs := 0, startWatch, holdSettle
	startWatch = func(*env, string) error { watched++; return nil }
	holdSettle = 0
	t.Cleanup(func() { startWatch, holdSettle = sw, hs })
	return &watched
}

// holdFields is each hold line of the inventory at inv, split.
func holdFields(t *testing.T, inv string) [][]string {
	t.Helper()
	var out [][]string
	for _, l := range lines(readFileT(t, inv)) {
		if f := strings.Fields(l); isHold(f) {
			out = append(out, f)
		}
	}
	return out
}

// M-fixof (F35), a project's shape: unit U.1 idle beside its own
// background watcher (its last Stop keeps a background task older than
// bgWake, herdr reads it done, its message holds no YAML) with U.2 queued
// behind it, and a live wait from an old pin (a process holding wait.lock
// whose binary has no hold). R.5's take stopped that wait mid-unit. Now it
// never stops it: its lines go in beside U.1 and it waits for the child's own
// wait to clear U.1. Under the lines an old pin's next WAITs U.2 (next.go is
// the old pins' own: git diff 6877126 HEAD -- next.go is empty), its read of
// a line raises no event, and a record still lands beside them.
func TestHoldOldPin(t *testing.T) {
	d, s := waitFix(t)
	watched := quietHold(t)
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	doc := "work/plans/coord.md"
	pj := readObj(filepath.Join(d, projectJSON))
	pj["children"] = map[string]any{"kid": "../kid"} // a child-only row writes kid alone (unitRepos)
	b, _ := json.Marshal(pj)
	write(t, filepath.Join(d, projectJSON), string(b), 0o644)
	gitT(t, d, "commit", "-q", "-am", "T U.1: a child")
	gitT(t, d, "push", "-q", "origin", "main")
	gitT(t, d, "branch", "-q", "--set-upstream-to=origin/main")
	lock := filepath.Join(d, "work", "scratch", "wait.lock")
	old := exec.Command("flock", lock, "sh", "-c", "echo $$ > "+lock+"; exec sleep 60")
	if err := old.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { old.Process.Kill(); old.Wait() })
	var p int
	for i := 0; i < 200 && p == 0; i++ {
		time.Sleep(10 * time.Millisecond)
		p, _ = strconv.Atoi(waitPid(d))
	}
	if p == 0 {
		t.Fatal("no old wait read from wait.lock")
	}
	t.Cleanup(func() { syscall.Kill(p, syscall.SIGCONT); syscall.Kill(p, syscall.SIGKILL) })
	stopped := func() bool {
		b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", p))
		i := strings.LastIndexByte(string(b), ')')
		return i >= 0 && i+2 < len(b) && b[i+2] == 'T'
	}
	write(t, filepath.Join(s, "status-t-u-1"), "done", 0o644)
	logRecs(t, d, coordSID, stopRecAt(150, bgWake+time.Minute), gateSaw(t, d, "U.1", "Idle: waiting on my background watcher for the ws.04 run."))
	write(t, filepath.Join(s, "pane-w9:p1"), "w9 /elsewhere claude idle", 0o644)
	t.Setenv("HERDR_PANE_ID", "w9:p1")
	type res struct {
		code int
		out  string
	}
	got := make(chan res, 1)
	go func() { code, out, _ := call(t, d, "hold", ".", "--timeout", "10"); got <- res{code, out} }()
	for i := 0; i < 200 && len(holdFields(t, inv)) == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	t.Setenv("HERDR_PANE_ID", "")
	time.Sleep(100 * time.Millisecond) // the take's polls
	hs := holdFields(t, inv)
	if len(hs) != 2 || hs[0][4] != filepath.Base(d) || hs[1][4] != "kid" || hs[0][3] != "-" || hs[0][8] != "w9:p1" || stopped() || unitLine(d, "U.1") == nil {
		t.Fatalf("the lines beside the live unit, its wait never stopped: %q stopped=%v", hs, stopped())
	}
	select {
	case r := <-got:
		t.Fatalf("a unit idle beside its own watcher is mid-unit: no hold: %d %q", r.code, r.out)
	default:
	}
	// The old wait's read of a line (readUnit and herdrLook keep the old pins'
	// branches): no log at its sid, its session gone to herdr, its phase GONE
	// already: no event, nothing rewritten.
	e := &env{stdout: &strings.Builder{}, cwd: d, getenv: os.Getenv}
	for _, h := range hs {
		if l := readUnit(e, d, h, time.Now()); l.event != "" || l.clear || l.phase != "GONE" || l.cursor != 0 {
			t.Errorf("an old wait's read of %q: %+v", h, l)
		}
		if standing(e, h, "GONE") && exists(filepath.Join(d, "work", "scratch", "event-hold.md")) {
			t.Errorf("a standing event for the lines")
		}
	}
	if u := liveInCwd(e, d, filepath.Base(d)); u != "U.1" {
		t.Errorf("record refuses beside the unit alone, never the lines: %q", u)
	}
	// The child's own wait clears U.1 (the old wait gone, so this one runs):
	// its GREEN Stop, exit --end --record, the record landing beside the lines.
	syscall.Kill(p, syscall.SIGKILL)
	old.Wait()
	for i := 0; i < 200 && waitPid(d) != ""; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", greenYAML))
	code, out := waitCall(t, d, "--timeout", "0")
	if !strings.Contains(out, "OK record U.1 commit=") || strings.Contains(out, "OK spawn") || strings.Contains(out, " hold") || !strings.HasSuffix(out, timeoutLine) {
		t.Errorf("cleared and recorded under the lines, nothing spawned, no event for them: %d %q", code, out)
	}
	r := <-got
	if r.code != exitOK || !strings.Contains(r.out, "WAIT hold "+d+": unit U.1 is live as t-u-1\n") || !strings.Contains(r.out, "OK hold "+d+" by - pane=w9:p1 at ") || *watched != 1 {
		t.Fatalf("the hold once the child's wait cleared U.1: %d %q %d", r.code, r.out, *watched)
	}
	// The boundary an old pin's own next keeps: U.2's Entry is met, and it WAITs.
	if nx, _ := nextUnits(d, doc); !slices.Contains(nx, "WAIT U.2: unit hold is live in "+filepath.Base(d)) {
		t.Errorf("U.2 under the lines: %q", nx)
	}
	t.Setenv("HERDR_PANE_ID", "w9:p1")
	if code, out, _ := call(t, d, "hold", ".", "--release"); code != exitOK || !strings.HasPrefix(out, "OK hold released: - pane=w9:p1 since ") || len(holdFields(t, inv)) != 0 {
		t.Errorf("the release: %d %q", code, out)
	}
	if nx, _ := nextUnits(d, doc); !slices.Contains(nx, "NEXT U.2 tier=common") {
		t.Errorf("U.2 after the release: %q", nx)
	}
	// A tracked change: no hold, its lines gone at the timeout; the watch
	// started with the lines, before any OK.
	write(t, filepath.Join(d, "work", "plans", "coord.md"), readFileT(t, filepath.Join(d, doc))+"x\n", 0o644)
	if code, out, _ := call(t, d, "hold", ".", "--timeout", "0"); code != exitFail || !strings.Contains(out, "the checkout has tracked changes") || len(holdFields(t, inv)) != 0 || *watched != 2 {
		t.Errorf("a tracked change: no hold, though its watch started with its lines (a take that dies leaves them to it): %d %q %d", code, out, *watched)
	}
}

// M-fixof (F35), a busy run: a pass of the child's wait that read its rows
// before the lines landed may still write a spawn's line after them. The take
// lets its conditions stand holdSettle, so that line is met and waited out.
func TestHoldSettle(t *testing.T) {
	d, _ := waitFix(t)
	quietHold(t)
	holdSettle = 300 * time.Millisecond
	gitT(t, d, "branch", "-q", "--set-upstream-to=origin/main")
	dropUnitLine(d, "U.1")
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	t.Setenv("HERDR_PANE_ID", "w9:p1")
	go func() {
		for i := 0; i < 200; i++ {
			if b, _ := os.ReadFile(inv); mergeHold(string(b)) != nil {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond)
		editInv(d, func(b string) (string, bool) { // as an old pin's setUnitLine writes it: no refusal
			return b + "U.2 t-u-2 - " + coordSID + " " + filepath.Base(d) + " " + time.Now().UTC().Format("2006-01-02T15:04:05Z") + " work 0 - 0\n", true
		})
		time.Sleep(200 * time.Millisecond)
		dropUnitLine(d, "U.2")
	}()
	code, out, _ := call(t, d, "hold", ".", "--timeout", "10")
	if code != exitOK || !strings.Contains(out, "WAIT hold "+d+": settling 300ms: ") || !strings.Contains(out, "WAIT hold "+d+": unit U.2 is live as t-u-2\n") {
		t.Errorf("a spawn's line after the lines is waited out: %d %q", code, out)
	}
}

// A unit idle beside its own background task still running is held with no
// cap, past housekeeping records: no IDLE however long the task runs; a
// VERDICT beside it comes at once. A task the log names done holds nothing;
// a task that wakes the unit gives nothing.
func TestWaitBackgroundHold(t *testing.T) {
	d, s := waitFix(t)
	late := 5 * time.Hour
	housekeeping := []string{`{"kind":"event","event":"Notification","f":{"notification_type":"idle_prompt"},"t":"` + ts(0) + `"}`,
		`{"kind":"event","event":"SubagentStop","aid":"a5f1","t":"` + ts(0) + `"}`}
	tasks := func(status string, ago time.Duration) string {
		return fmt.Sprintf(`{"kind":"event","event":"Stop","n":{"background_tasks":150},"f":{"tasks":[{"id":"b1","status":"%s"}]},"t":"%s"}`, status, ts(ago))
	}
	for _, stop := range []string{stopRecAt(150, late), tasks("running", late)} {
		resetU1(t, d)
		logRecs(t, d, coordSID, append([]string{stop, gateSaw(t, d, "U.1", "A question beside the long shell?")}, housekeeping...)...)
		for range 2 {
			if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
				t.Errorf("held with no cap: %d %q", code, out)
			}
		}
	}
	resetU1(t, d)
	logRecs(t, d, coordSID, append([]string{tasks("completed", 0), gateSaw(t, d, "U.1", "A question?")}, housekeeping...)...)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "IDLE U.1") {
		t.Errorf("a task the log names done holds nothing: %d %q", code, out)
	}
	resetU1(t, d)
	logRecs(t, d, coordSID, append([]string{tasks("running", 0), gateSaw(t, d, "U.1", "verdict: LOCAL FIX\nnext: y")}, housekeeping...)...)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "VERDICT U.1 LOCAL FIX") {
		t.Errorf("a VERDICT beside a running task comes at once: %d %q", code, out)
	}
	// With no background task, a standing IDLE is told once (V98).
	resetU1(t, d)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", "A question?"))
	_, first := waitCall(t, d, "--timeout", "0")
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine || !strings.HasPrefix(first, "IDLE U.1") {
		t.Errorf("V98: IDLE with no task, told once: %d %q", code, out)
	}
	// A unit that reported an event, then acted and stopped beside a new task:
	// the old event is not re-reported during the hold.
	resetU1(t, d)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", "verdict: LOCAL FIX\nnext: y"))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "VERDICT U.1 ") {
		t.Fatalf("first VERDICT: %d %q", code, out)
	}
	logRecs(t, d, coordSID, `{"kind":"event","event":"UserPromptSubmit","t":"`+ts(0)+`"}`, `{"kind":"event","event":"PreToolUse","t":"`+ts(0)+`"}`, stopRec(150), gateSaw(t, d, "U.1", "A new question?"))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine || u1Line(t, d)[6] != "work" {
		t.Errorf("the old VERDICT during the hold: %d %q %q", code, out, u1Line(t, d))
	}
	// The task woke the unit: an acting record past the Stop, then herdr working.
	for name, ago := range map[string]time.Duration{"at once": 0, "hours later": late} {
		resetU1(t, d)
		logRecs(t, d, coordSID, stopRecAt(150, ago), gateSaw(t, d, "U.1", "A question?"), `{"kind":"event","event":"UserPromptSubmit","t":"`+ts(0)+`"}`)
		write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
		if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
			t.Errorf("woken %s: %d %q", name, code, out)
		}
		os.Remove(filepath.Join(s, "status-t-u-1"))
	}
}

// F40: a subagent's or background task's event after a Stop (a background
// verifier's SubagentStop) is not the session acting, so the Stop is read.
func TestWaitSubagentAfterStop(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644) // herdr cannot settle it: the log must
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", greenYAML),
		`{"kind":"event","event":"SubagentStop","aid":"a83e","t":"`+ts(0)+`"}`,
		`{"kind":"event","event":"PostToolUse","aid":"a83e","t":"`+ts(0)+`"}`,
		`{"kind":"event","event":"Notification","f":{"notification_type":"idle_prompt"},"t":"`+ts(0)+`"}`)
	code, out := waitCall(t, d, "--timeout", "0")
	if !strings.Contains(out, "OK exit U.1 ended=t-u-1\n") || u1Line(t, d) != nil {
		t.Errorf("the Stop is read past a subagent's events: %d %q", code, out)
	}
}

// F71, F72: a Stop is classified from its gate's record and saved YAML,
// though the transcript still ends on the turn before.
func TestWaitStaleTranscript(t *testing.T) {
	d, _ := waitFix(t)
	transcript(t, coordSID, "Waiting on the verifier before pushing.")
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", "U.1 is committed and pushed; the readiness block follows.\n~~~yaml\n"+strings.Trim(greenYAML, "`yaml\n")+"\n~~~"))
	if code, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "OK exit U.1 ended=t-u-1\n") || u1Line(t, d) != nil {
		t.Errorf("the gate's record, not the stale transcript: %d %q", code, out)
	}
}

// F86: a gate record that landed just before its Stop (the same message's
// size) is that Stop's, so no grace is waited out; F79: deferred: none and
// unassessed: n/a clear.
func TestWaitGateBeforeStop(t *testing.T) {
	d, _ := waitFix(t)
	msg := "verdict: GREEN\nchecks: OK verify run=20261124T172110Z-1-146f4d484289\ndeferred: none\nunassessed: n/a"
	stop := fmt.Sprintf(`{"kind":"event","event":"Stop","n":{"background_tasks":2,"last_assistant_message":%d},"t":"%s"}`, len(msg), ts(0))
	logRecs(t, d, coordSID, gateSaw(t, d, "U.1", msg), `{"kind":"event","event":"MessageDisplay","t":"`+ts(0)+`"}`, stop)
	if code, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "OK exit U.1 ended=t-u-1\n") {
		t.Errorf("the gate just before the Stop, an empty deferred: %d %q", code, out)
	}
}

// F40: a live unit at phase work whose log has nothing past its cursor while
// herdr reports it idle is read once from its transcript, so a missed Stop
// is caught on the next pass.
func TestWaitMissedStop(t *testing.T) {
	d, s := waitFix(t)
	logRecs(t, d, coordSID, `{"kind":"event","event":"PreToolUse","t":"`+ts(0)+`"}`)
	fi, _ := os.Stat(logPath(&env{getenv: os.Getenv}, filepath.Base(d), coordSID))
	setUnitLine(d, "U.1", fmt.Sprintf("U.1 t-u-1 w1:p3 %s %s %s work 0 work/scratch/baseline-U.1.txt %d",
		coordSID, filepath.Base(d), time.Now().UTC().Format("2006-01-02T15:04:05Z"), fi.Size()))
	transcript(t, coordSID, greenYAML)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Fatalf("herdr says working: no event: %d %q", code, out)
	}
	write(t, filepath.Join(s, "status-t-u-1"), "idle", 0o644)
	code, out := waitCall(t, d, "--timeout", "0")
	if !strings.Contains(out, "OK exit U.1 ended=t-u-1\n") || u1Line(t, d) != nil {
		t.Errorf("idle with nothing logged past the cursor: read from its transcript: %d %q", code, out)
	}
}

// F32: a record that fails after the unit's exit passed is retried by the
// next wait, which never re-spawns the exited unit; once the doc is fixed the
// retry ticks it and the driver goes on.
func TestWaitRecordRetry(t *testing.T) {
	d, _ := waitFix(t)
	p := filepath.Join(d, "work", "plans", "coord.md")
	write(t, p, strings.Replace(waitDoc, "## 9. Step log", "## 9. Notes", 1), 0o644)
	gitT(t, d, "add", "-A")
	logRun(t, d, gitT(t, d, "write-tree"), "")
	gitT(t, d, "commit", "-q", "-m", "T U.1: no step log")
	gitT(t, d, "push", "-q", "origin", "main")
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", greenYAML))
	code, out := waitCall(t, d, "--timeout", "0")
	if code != exitFail || !strings.Contains(out, "OK exit U.1 ended=t-u-1\n") || !strings.Contains(out, "ERROR record U.1: ") {
		t.Fatalf("the record fails after the exit: %d %q", code, out)
	}
	for i := 0; i < 2; i++ {
		code, out = waitCall(t, d, "--timeout", "0")
		if code != exitFail || strings.Contains(out, "OK spawn") || !strings.HasPrefix(out, "ERROR record U.1: ") {
			t.Errorf("F32: the next wait retries the record, no re-spawn: %d %q", code, out)
		}
	}
	write(t, p, waitDoc, 0o644)
	gitT(t, d, "commit", "-q", "-am", "Step log: the doc fixed") // record builds on HEAD's version
	code, out = waitCall(t, d, "--timeout", "0")
	if !strings.HasPrefix(out, "OK record U.1 commit=") || !strings.Contains(out, "OK spawn t-u-2 ") || strings.Contains(out, "t-u-1") {
		t.Errorf("F32: the retry records U.1, then U.2 spawns: %d %q", code, out)
	}
	if exists(filepath.Join(d, "work", "scratch", "record-U.1.args")) {
		t.Error("F32: the pending record stays after it landed")
	}
}

// F31: one wait spawns a child-only unit in the child's checkout beside U.1,
// live here; the child unit clears with no commit here (no marker, F2) and
// its record lands beside U.1, whose Writes: does not name the doc; both ticked.
func TestWaitChildBesideParent(t *testing.T) {
	d, s := waitFix(t)
	kid := withOrigin(t, spawnFixture(t, filepath.Dir(d), "kid", ""))
	child := "#### C.1 Child\nTier: quick · Entry: signed off.\nWrites: ../kid (c.txt)\nDone: y\n- [ ] `evidence:`\n\n"
	write(t, filepath.Join(d, "work", "plans", "coord.md"), strings.Replace(waitDoc, "#### U.2", child+"#### U.2", 1), 0o644)
	setJSON(t, d, projectJSON, "children", `{"kid": "../kid"}`)
	gitT(t, d, "add", "-A")
	logRun(t, d, gitT(t, d, "write-tree"), "")
	gitT(t, d, "commit", "-q", "-m", "T U.1: a child")
	gitT(t, d, "push", "-q", "origin", "main")
	parentHead := gitT(t, d, "rev-parse", "HEAD")
	logRecs(t, d, coordSID, `{"kind":"event","event":"PostToolUse","t":"`+ts(0)+`"}`)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644) // U.1 mid-turn (F40 reads an idle one)
	code, out := waitCall(t, d, "--timeout", "0")
	if code != exitOK || !strings.HasPrefix(out, "OK spawn t-c-1 pane=w1:p7 ") || !strings.Contains(out, " repo=kid ") {
		t.Fatalf("C.1 spawned beside U.1: %d %q", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(s, "tab.args")); !strings.Contains(string(b), "--cwd\n"+kid+"\n") {
		t.Errorf("C.1 runs in the child's checkout: %q", b)
	}
	c1 := unitLine(d, "C.1")
	if c1 == nil || u1Line(t, d) == nil {
		t.Fatalf("both lines stand: %q", c1)
	}
	write(t, filepath.Join(kid, "c.txt"), "c\n", 0o644)
	gitT(t, kid, "add", "c.txt")
	logRun(t, kid, gitT(t, kid, "write-tree"), "=== stage harness (exit 0) ===\nOK check\n")
	gitT(t, kid, "commit", "-q", "-m", "T C.1: build")
	gitT(t, kid, "push", "-q", "origin", "main")
	logRecs(t, kid, c1[3], stopRec(2), gateSaw(t, d, "C.1", greenYAML))
	code, out = waitCall(t, d, "--timeout", "0")
	if code != exitOK || !strings.Contains(out, "OK exit C.1 ended=t-c-1\n") || !strings.Contains(out, "OK record C.1 commit=") || strings.Contains(out, "ERROR") || strings.Contains(out, "OK spawn") {
		t.Fatalf("C.1 clears in the child and its record lands beside U.1: %d %q", code, out)
	}
	if exists(filepath.Join(d, "work", "scratch", "record-C.1.args")) {
		t.Error("C.1's record is still pending")
	}
	// U.1's own commit comes after the record (its exit reads HEAD's subject).
	write(t, filepath.Join(d, "src", "u1.txt"), "u\n", 0o644)
	gitT(t, d, "add", "src/u1.txt")
	logRun(t, d, gitT(t, d, "write-tree"), "")
	gitT(t, d, "commit", "-q", "-m", "T U.1: after C.1's record")
	gitT(t, d, "push", "-q", "origin", "main")
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", greenYAML))
	code, out = waitCall(t, d, "--timeout", "0")
	for _, w := range []string{"OK exit U.1 ended=t-u-1\n", "OK record U.1 commit=", "OK spawn t-u-2 "} {
		if !strings.Contains(out, w) {
			t.Errorf("want %q in %q (%d)", w, out, code)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(d, "work", "plans", "coord.md")); strings.Count(string(b), "- [x]") != 2 {
		t.Errorf("U.1 and C.1 ticked: %s", b)
	}
	if subj := gitT(t, d, "log", "--format=%s", parentHead+"..HEAD"); strings.Contains(subj, "T C.1:") {
		t.Errorf("no marker commit for C.1 here: %q", subj)
	}
}

// Two GREEN units of a fixture doc cleared in one call: U.1's YAML stands,
// and U.2, spawned by the call, commits, boards and ends GREEN while it
// waits; then the executive's X.1 is the event, reported once.
func TestWaitTwoGreen(t *testing.T) {
	d, s := waitFix(t)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", greenYAML))
	logDir := filepath.Dir(logPath(&env{getenv: os.Getenv}, filepath.Base(d), coordSID))
	script := `#!/usr/bin/env bash
echo working > "$LOOPSTATE/status-$1"
sid=$(grep -A1 -x -- --session-id "$LOOPSTATE/start.args" | tail -n1)
( sleep 0.3
  cd "` + d + `"
  echo b > src/u2.txt; git add src/u2.txt; tree=$(git write-tree)
  printf '=== taco verify run 20260101T000000Z-1-%s ===\n=== stage harness (exit 0) ===\nOK check\n\n=== stage fix (exit 0) ===\nOK fix\n' "${tree:0:12}" > work/scratch/verify.log
  git commit -qm "T U.2: build"; git push -q origin main
  printf 'verdict: GREEN\nchecks: OK verify run=20261124T000000Z-1-abcdef123456\n' > work/scratch/yaml-U.2.md
  mkdir -p "` + os.Getenv("CLAUDE_CONFIG_DIR") + `/projects/p"
  printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"text","text":"verdict: GREEN\nchecks: OK verify run=20261124T000000Z-1-abcdef123456"}]}}' > "` + os.Getenv("CLAUDE_CONFIG_DIR") + `/projects/p/$sid.jsonl"
  t=$(date -u +%FT%T.000Z)
  printf '{"kind":"event","event":"Stop","n":{"background_tasks":2},"t":"%s"}\n{"kind":"hook","hook":"stop-gate","event":"Stop","decision":"pass","verdict":"GREEN","t":"%s"}\n' "$t" "$t" >> "` + logDir + `/$sid.jsonl"
  echo idle > "$LOOPSTATE/status-$1" ) >/dev/null 2>&1 &
`
	write(t, filepath.Join(s, "on-prompt"), script, 0o755)
	code, out := waitCall(t, d, "--timeout", "20")
	want := []string{"OK end t-u-1 pane=w1:p3", "OK exit U.1 ended=t-u-1", "OK record U.1 commit=", "OK spawn t-u-2 pane=w1:p7 ",
		"OK end t-u-2 pane=w1:p7", "OK exit U.2 ended=t-u-2", "OK record U.2 commit=", "CLOSEOUT X.1"}
	got := lines(out)
	if code != exitOK || len(got) != len(want) {
		t.Fatalf("one call: %d %q", code, out)
	}
	for i, w := range want {
		if !strings.HasPrefix(got[i], w) {
			t.Errorf("line %d: %q, want %q", i, got[i], w)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(d, "work", "plans", "coord.md")); strings.Count(string(b), "- [x]") != 2 {
		t.Errorf("both ticked: %s", b)
	}
	// V98: CLOSEOUT is told once, with a unit line standing or nothing live.
	live(t, s, "t-u-9", "w1 w1:p9")
	setUnitLine(d, "U.9", "U.9 t-u-9 w1:p9 22222222-2222-4333-8444-555555555555 "+filepath.Base(d)+" "+time.Now().UTC().Format("2006-01-02T15:04:05Z")+" IDLE 0 - 0")
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("CLOSEOUT once while a unit is live: %d %q", code, out)
	}
	dropUnitLine(d, "U.9")
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("V98: CLOSEOUT told once, nothing live or not: %d %q", code, out)
	}
	if hd, _ := header(d); hd["seen"] != "CLOSEOUT:X.1" {
		t.Errorf("F28: the key once in seen=: %q", hd["seen"])
	}
	// F21: X.1 sent back for a fix unit; the fix's spawn drops X.1's key, so
	// X.1 is reported again once the fix is ticked.
	p := filepath.Join(d, "work", "plans", "coord.md")
	b, _ := os.ReadFile(p)
	fix := "#### U.3 Fix\nTier: common · Entry: U.2 ticked.\nWrites: src/\nDone: y\n- [ ] `evidence:`\n\n"
	write(t, p, strings.Replace(string(b), "#### X.1", fix+"#### X.1", 1), 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "OK spawn t-u-3 ") {
		t.Fatalf("the fix spawned: %d %q", code, out)
	}
	if hd, _ := header(d); strings.Contains(hd["seen"], "CLOSEOUT") {
		t.Errorf("X.1's key dropped while it is not next: %q", hd["seen"])
	}
	b, _ = os.ReadFile(p)
	write(t, p, strings.Replace(string(b), fix, strings.Replace(fix, "- [ ]", "- [x]", 1), 1), 0o644)
	dropUnitLine(d, "U.3")
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != "CLOSEOUT X.1: the executive's row, by ends.md §3, §4\n" {
		t.Errorf("CLOSEOUT again after the send-back: %d %q", code, out)
	}
	// F59: a developer row names its stop; every row ticked says stop.
	b, _ = os.ReadFile(p)
	write(t, p, strings.Replace(string(b), "#### X.1 Close-out (the executive)", "#### X.1 Sign the release (developer row)", 1), 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != "HUMAN X.1: assemble its evidence, then taco stop needs-human \"X.1: <what>\"\n" {
		t.Errorf("HUMAN: %d %q", code, out)
	}
	b, _ = os.ReadFile(p)
	write(t, p, strings.Replace(string(b), "- [ ] `evidence:`\n\n## 9", "- [x] `evidence:` d\n\n## 9", 1), 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != "WAIT -: every row is ticked: stop; nothing left to drive\n" {
		t.Errorf("every row ticked: %d %q", code, out)
	}
}

// F59: a TIMEOUT with nothing acted on for no_progress_hours names the stop;
// a loop line, a usage hold or a recent act keeps the re-arm.
func TestWaitNoProgress(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	pj := readFileT(t, filepath.Join(d, projectJSON))
	write(t, filepath.Join(d, projectJSON), strings.Replace(pj, "{", `{"no_progress_hours": 1, `, 1), 0o644)
	// two hours: under STUCK's three, over no_progress_hours
	old := time.Now().Add(-2 * time.Hour).UTC().Format("2006-01-02T15:04:05Z")
	l := u1Line(t, d)
	l[5] = old
	setUnitLine(d, "U.1", strings.Join(l, " "))
	setHeader(d, "started", old)
	setHeader(d, "progress", old)
	// C.1: beside a live unit the STALL keeps the wait, never a stop
	stall := "STALL: no progress in 1h: tell the developer once, with taco status's lines, then taco wait\n"
	// The fixture's commits are fresh: its unit acted.
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("a fresh commit: %d %q", code, out)
	}
	t.Setenv("GIT_COMMITTER_DATE", old)
	gitT(t, d, "commit", "-q", "--allow-empty", "-m", "T U.1: old")
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitFail || out != stall {
		t.Errorf("no progress: %d %q", code, out)
	}
	// A held unit has a log, its cursor at the end, last written long ago.
	logRecs(t, d, coordSID, `{"kind":"event","event":"StopFailure","t":"`+old+`"}`)
	lp := logPath(&env{getenv: os.Getenv}, filepath.Base(d), coordSID)
	fi, _ := os.Stat(lp)
	ot, _ := time.Parse("2006-01-02T15:04:05Z", old)
	os.Chtimes(lp, ot, ot)
	l[6], l[9] = "hold:2999-01-01T00:00:00Z", fmt.Sprint(fi.Size())
	setUnitLine(d, "U.1", strings.Join(l, " "))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("a usage hold: %d %q", code, out)
	}
	l[6] = "work"
	setUnitLine(d, "U.1", strings.Join(l, " "))
	write(t, filepath.Join(d, projectJSON), strings.Replace(pj, "{", `{"no_progress_hours": 0, `, 1), 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("no_progress_hours 0: %d %q", code, out)
	}
}

func readFileT(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Each event from U.1's log, reported once and not on the next call.
func TestWaitEvents(t *testing.T) {
	d, s := waitFix(t)
	cases := []struct {
		name, yaml string
		recs       []string
		want       string // the output's prefix
		phase      string
	}{
		{"plan", "", []string{`{"kind":"event","event":"PermissionRequest","tool":"ExitPlanMode","t":"` + ts(0) + `"}`}, "PLAN U.1 plan=- redirects=0: review it by units.md §2, then approve or redirect t-u-1; then taco wait\n", "PLAN"},
		{"verdict", "verdict: GREEN\nchecks: x\ndeferred: a small fix", []string{stopRec(2), "GATE"}, "VERDICT U.1 GREEN yaml=work/scratch/yaml-U.1.md: judge it by units.md §3 (the unit is t-u-1); accepted: taco exit U.1 --end --record --log \"<the call>\"; else answer t-u-1" + newUnitClause + ", then taco wait\nverdict: GREEN\nchecks: x\ndeferred: a small fix\n", "VERDICT"},
		{"blocked_on", "verdict: GREEN\nblocked_on: x", []string{stopRec(2), "GATE"}, "VERDICT U.1 GREEN ", "VERDICT"},
		{"no ids", "verdict: GREEN\nchecks: OK verify", []string{stopRec(2), "GATE"}, "VERDICT U.1 GREEN ", "VERDICT"},
		{"local fix", "verdict: LOCAL FIX\nnext: y", []string{stopRec(2), "GATE"}, "VERDICT U.1 LOCAL FIX ", "VERDICT"},
		{"idle", "A question for you?", []string{stopRec(2), "GATE"}, "IDLE U.1: answer t-u-1 by units.md §3" + newUnitClause + ", then taco wait\nA question for you?\n", "IDLE"},
		{"dialog", "", []string{`{"kind":"event","event":"PermissionRequest","tool":"Bash","t":"` + ts(61*time.Second) + `"}`}, "DIALOG U.1 Bash: herdr agent read t-u-1 --source visible --lines 60; which row by units.md §1; Yes: herdr agent send-keys t-u-1 <its digit>; No: its digit, then herdr agent prompt t-u-1 \"<the alternative>\"; then taco wait\n", "DIALOG"},
		{"gone", "", []string{`{"kind":"event","event":"SessionEnd","t":"` + ts(0) + `"}`}, "GONE U.1 sid=" + coordSID + ": taco spawn U.1 --resume " + coordSID + ", then taco wait\n", "GONE"},
	}
	stuck := make([]string, 10)
	for i := range stuck {
		stuck[i] = `{"kind":"event","event":"PostToolUseFailure","tool":"Bash","t":"` + ts(0) + `"}`
	}
	cases = append(cases, struct {
		name, yaml string
		recs       []string
		want       string
		phase      string
	}{"stuck", "", append([]string{`{"kind":"event","event":"PostToolUseFailure","t":"` + ts(0) + `"}`, `{"kind":"event","event":"PostToolUse","t":"` + ts(0) + `"}`}, stuck...), "STUCK U.1 10 failed tool calls running: taco end t-u-1 w1:p3, then taco spawn U.1 smarter (one tier up), then taco wait\n", "STUCK"})
	for _, c := range cases {
		resetU1(t, d)
		for i, r := range c.recs {
			if r == "GATE" {
				c.recs[i] = gateSaw(t, d, "U.1", c.yaml)
			}
		}
		logRecs(t, d, coordSID, c.recs...)
		code, out := waitCall(t, d, "--timeout", "0")
		if code != exitOK || !strings.HasPrefix(out, c.want) {
			t.Errorf("%s: %d %q, want %q", c.name, code, out, c.want)
			continue
		}
		if l := u1Line(t, d); l == nil || l[6] != c.phase {
			t.Errorf("%s: line %q, want phase %s", c.name, l, c.phase)
		}
		// V98: no standing event is told again on a re-armed wait while its
		// state holds (a dialog's pane blocked), and not once the unit acts.
		if c.phase == "PLAN" || c.phase == "DIALOG" {
			write(t, filepath.Join(s, "status-t-u-1"), "blocked", 0o644)
		}
		if code, out2 := waitCall(t, d, "--timeout", "0"); code != exitOK || out2 != timeoutLine {
			t.Errorf("%s: again: %d %q", c.name, code, out2)
		}
		if code, out, _ := call(t, d, "status"); code != exitFail || !strings.Contains(out, "\nU.1 t-u-1 pane=w1:p3 age=") || !strings.Contains(out, " last="+c.phase) {
			t.Errorf("%s: status %d %q", c.name, code, out)
		}
		logRecs(t, d, coordSID, `{"kind":"event","event":"UserPromptSubmit","t":"`+ts(0)+`"}`)
		write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
		if code, out2 := waitCall(t, d, "--timeout", "0"); code != exitOK || out2 != timeoutLine {
			t.Errorf("%s: not again once it acted: %d %q", c.name, code, out2)
		}
		os.Remove(filepath.Join(s, "status-t-u-1"))
		live(t, s, "t-u-1", "w1 w1:p3")
	}

	// No event: the gate sent the turn on; a dialog under 60 s; a Stop whose
	// gate record has not landed yet is read again.
	for name, recs := range map[string][]string{
		"gate block":   {stopRec(2), gateRec("block")},
		"young dialog": {`{"kind":"event","event":"PermissionRequest","tool":"Bash","t":"` + ts(0) + `"}`},
		"no gate yet":  {stopRec(2)},
	} {
		resetU1(t, d)
		logRecs(t, d, coordSID, recs...)
		if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
			t.Errorf("%s: %d %q", name, code, out)
		}
	}
	// A dialog closed by its tool's run is no event.
	resetU1(t, d)
	logRecs(t, d, coordSID, `{"kind":"event","event":"PermissionRequest","tool":"Bash","t":"`+ts(2*time.Minute)+`"}`, `{"kind":"event","event":"PostToolUse","tool":"Bash","t":"`+ts(0)+`"}`)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("closed dialog: %d %q", code, out)
	}

	// C92: the usage limit holds the call to five minutes after the reset.
	resetU1(t, d)
	transcript(t, coordSID, "You've hit your limit · resets 3pm (UTC)")
	logRecs(t, d, coordSID, `{"kind":"event","event":"StopFailure","f":{"error":"rate_limit"},"t":"`+ts(0)+`"}`)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Fatalf("hold: %d %q", code, out)
	}
	l := u1Line(t, d)
	if l == nil || !strings.HasPrefix(l[6], "hold:") || !strings.HasSuffix(l[6], ":05:00Z") {
		t.Fatalf("hold phase: %q", l)
	}
	l[6] = "hold:2000-01-01T00:05:00Z"
	setUnitLine(d, "U.1", strings.Join(l, " "))
	// V63: a passed hold is an OK line and no event; the hold above, not yet
	// passed, was the refusal (no OK line, the phase kept).
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != "OK resumed U.1 reset=2000-01-01T00:00:00Z\n"+timeoutLine || u1Line(t, d)[6] != "work" {
		t.Errorf("resumed: %d %q", code, out)
	}

	// A GREEN whose exit check fails is EXIT, its line kept.
	resetU1(t, d)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", greenYAML))
	write(t, filepath.Join(d, "src", "dirty.txt"), "x\n", 0o644)
	code, out := waitCall(t, d, "--timeout", "0")
	if code != exitOK || !strings.HasPrefix(out, "EXIT U.1: herdr agent prompt t-u-1 \"<the FAIL lines below>\", then taco wait\nFAIL porcelain: beyond baseline: src/dirty.txt\n") || u1Line(t, d)[6] != "EXIT" {
		t.Errorf("EXIT: %d %q", code, out)
	}
	if code, out2 := waitCall(t, d, "--timeout", "0"); code != exitOK || out2 != timeoutLine {
		t.Errorf("V98: EXIT told once: %d %q", code, out2)
	}
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	if code, out2 := waitCall(t, d, "--timeout", "0"); code != exitOK || out2 != timeoutLine {
		t.Errorf("EXIT not again while the pane works: %d %q", code, out2)
	}
	os.Remove(filepath.Join(s, "status-t-u-1"))
	os.Remove(filepath.Join(d, "src", "dirty.txt"))

	// The herdr fallback: a session with no taco log, read once.
	resetU1(t, d)
	transcript(t, coordSID, "verdict: UNASSESSED\nnext: x")
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "VERDICT U.1 UNASSESSED yaml=") {
		t.Errorf("no log: %d %q", code, out)
	}
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("V98: no log, told once: %d %q", code, out)
	}
	write(t, filepath.Join(s, "status-t-u-1"), "working\n", 0o644)
	waitCall(t, d, "--timeout", "0")
	if l := u1Line(t, d); l[6] != "work" {
		t.Errorf("working resets the phase: %q", l)
	}
}

// F41: after a herdr restart a live unit has no name and its title keeps it.
// Two nameless agents on its title are refused with both panes, renamed
// never; one alone is renamed and read live, not GONE.
func TestWaitNameless(t *testing.T) {
	d, s := waitFix(t)
	os.Remove(filepath.Join(s, "live", "t-u-1"))
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	write(t, filepath.Join(s, "anon", "a1"), "w1 w1:p3 t-u-1\n", 0o644)
	write(t, filepath.Join(s, "anon", "a2"), "w1 w1:p9 t-u-1\n", 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitFail || !strings.HasPrefix(out, "ERROR herdr: ") || !strings.Contains(out, "panes w1:p3 and w1:p9") || !strings.HasSuffix(out, ": herdr pane close w1:p9, then taco wait\n") || exists(filepath.Join(s, "renames")) {
		t.Errorf("two nameless agents on one title: %d %q", code, out)
	}
	os.Remove(filepath.Join(s, "anon", "a2"))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != "OK rename w1:p3 t-u-1\n"+timeoutLine {
		t.Errorf("a nameless live unit: %d %q", code, out)
	}
	if !exists(filepath.Join(s, "live", "t-u-1")) || u1Line(t, d)[6] != "work" {
		t.Errorf("not renamed, or read GONE: %q", u1Line(t, d))
	}
	// Only this project's names are healed.
	os.Remove(filepath.Join(s, "live", "t-u-1"))
	write(t, filepath.Join(s, "anon", "a3"), "w1 w1:p4 other-u-1\n", 0o644)
	if out, err := agentGet(&env{cwd: d, stdout: &strings.Builder{}, getenv: os.Getenv}, "other-u-1"); err == nil || !strings.Contains(out, "agent_not_found") {
		t.Errorf("another project's name healed: %q", out)
	}
}

// F58: another project's session of a unit's name (the same repo basename)
// is not this unit: it reads GONE, not live; one nameless on the unit's title
// is never renamed; one the handoff= names is never ended.
func TestWaitForeign(t *testing.T) {
	d, s := waitFix(t)
	other := filepath.Join(t.TempDir(), filepath.Base(d))
	os.MkdirAll(other, 0o755)
	gitT(t, other, "init", "-q")
	live(t, s, "t-u-1", "w1 w1:p3 "+other)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "GONE U.1 sid=") {
		t.Errorf("another project's unit of the name: %d %q", code, out)
	}
	os.Remove(filepath.Join(s, "live", "t-u-1"))
	resetU1(t, d)
	write(t, filepath.Join(s, "anon", "a1"), "w1 w1:p3 t-u-1 "+other+"\n", 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "GONE U.1 sid=") || exists(filepath.Join(s, "renames")) {
		t.Errorf("another project's nameless agent on the title: %d %q", code, out)
	}
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	b, _ := os.ReadFile(inv)
	write(t, inv, regexp.MustCompile(`handoff=\S*`).ReplaceAllString(string(b), "handoff=t-architect"), 0o644)
	live(t, s, "t-architect", "w1 w1:p2 "+other)
	if code, out := waitCall(t, d, "--timeout", "0"); strings.Contains(out, "OK end") || !exists(filepath.Join(s, "live", "t-architect")) {
		t.Errorf("another project's architect ended: %d %q", code, out)
	}
}

// F58: a wait run from another workspace (HERDR_WORKSPACE_ID w1) ends and
// spawns units in the workspace of the header's executive.
func TestWaitHomeWorkspace(t *testing.T) {
	d, s := waitFix(t)
	live(t, s, "t-executive-r0", "wE wE:p1 "+d)
	live(t, s, "t-u-1", "wE w1:p3 "+d)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", greenYAML))
	_, out := waitCall(t, d, "--timeout", "0")
	ws, _ := os.ReadFile(filepath.Join(s, "tab.ws"))
	if !strings.Contains(out, "OK end t-u-1 pane=w1:p3\n") || !strings.Contains(out, "OK spawn t-u-2 ") || string(ws) != "wE\n" {
		t.Errorf("out %q, tab workspace %q", out, ws)
	}
}

// F42: the executive's wait ends the idle kick-off architect its handoff=
// names, never itself nor a working one, and sets handoff=-.
func TestWaitEndsHandoff(t *testing.T) {
	d, s := waitFix(t)
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	b, _ := os.ReadFile(inv)
	set := func(h string) {
		write(t, inv, regexp.MustCompile(`handoff=\S*`).ReplaceAllString(string(b), "handoff="+h), 0o644)
	}
	hdr := func() map[string]string { h, _ := header(d); return h }
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	live(t, s, "t-architect", "w1 w1:p2")
	write(t, filepath.Join(s, "status-t-architect"), "working", 0o644)
	set("t-architect")
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine || hdr()["handoff"] != "t-architect" {
		t.Errorf("a working architect: %d %q %q", code, out, hdr()["handoff"])
	}
	write(t, filepath.Join(s, "status-t-architect"), "idle", 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != "OK end t-architect pane=w1:p2\n"+timeoutLine || hdr()["handoff"] != "-" || exists(filepath.Join(s, "live", "t-architect")) {
		t.Errorf("an idle architect: %d %q %q", code, out, hdr()["handoff"])
	}
	if !exists(filepath.Join(d, "work", "scratch", "last-t-architect.txt")) {
		t.Errorf("R.1: the ended handoff's last screen is not saved")
	}
	set(hdr()["name"])
	live(t, s, hdr()["name"], "w1 w1:p1")
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine || !exists(filepath.Join(s, "live", hdr()["name"])) {
		t.Errorf("its own name: %d %q", code, out)
	}
}

// H.4 (b): a message the developer sent a handed-off session after the
// hand-off (the header's started=) reaches the session driving the run once
// that one is ended; one sent before it, or a tool result, does not.
func TestWaitHandoffForwardsMessage(t *testing.T) {
	d, s := waitFix(t)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	b, _ := os.ReadFile(inv)
	write(t, inv, regexp.MustCompile(`handoff=\S*`).ReplaceAllString(strings.Replace(string(b), "started=-", "started="+time.Now().UTC().Add(-time.Hour).Format("2006-01-02T15:04:05Z"), 1), "handoff=t-architect"), 0o644)
	hd, _ := header(d)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	live(t, s, "t-architect", "w1 w1:p2")
	sid := "11111111-2222-4333-8444-555555555555"
	write(t, filepath.Join(s, "start.args"), "agent\nstart\n--session-id\n"+sid+"\n", 0o644)
	rec := func(ts string, content any) string {
		b, _ := json.Marshal(map[string]any{"type": "user", "timestamp": ts, "message": map[string]any{"role": "user", "content": content}})
		return string(b) + "\n"
	}
	write(t, filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "p", sid+".jsonl"),
		rec("2000-01-01T00:00:00Z", "before the hand-off")+
			rec(time.Now().UTC().Format(time.RFC3339), []map[string]string{{"type": "tool_result", "content": "x"}})+
			rec(time.Now().UTC().Format(time.RFC3339), "please also check the docs"), 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.Contains(out, "OK end t-architect pane=w1:p2\n") || !strings.Contains(out, "OK forward t-architect -> "+hd["name"]+": 1 message\n") {
		t.Errorf("wait: %d %q", code, out)
	}
	p, _ := os.ReadFile(filepath.Join(s, "prompts"))
	if !strings.Contains(string(p), "please also check the docs") || strings.Contains(string(p), "before the hand-off") {
		t.Errorf("prompts %q", p)
	}
}

// R.2 (F22, F29): no pane outlives its unit. A handoff= pane (a failed
// start's tab) is read once and closed, never another project's; an idle
// session of this project with no line is swept into handoff= and ended,
// never another project's; a hand-off whose end fails stays, retried each
// pass, and is raised once.
func TestWaitStrays(t *testing.T) {
	d, s := waitFix(t)
	old := strayGrace
	strayGrace = 0
	t.Cleanup(func() { strayGrace = old })
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	b, _ := os.ReadFile(inv)
	set := func(h string) {
		write(t, inv, regexp.MustCompile(`handoff=\S*`).ReplaceAllString(string(b), "handoff="+h), 0o644)
	}
	hdr := func() string { h, _ := header(d); return h["handoff"] }
	other := t.TempDir()
	gitT(t, other, "init", "-q")
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)

	write(t, filepath.Join(s, "pane-w1:p8"), "w1 "+d+" - unknown\n", 0o644)
	write(t, filepath.Join(s, "pane-w1:p9"), "w1 "+other+" - unknown\n", 0o644)
	set("w1:p8,w1:p9,w1:p5")
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != "OK close w1:p8\n"+timeoutLine || hdr() != "-" {
		t.Errorf("a failed start's tab: %d %q %q", code, out, hdr())
	}
	if closed := readFileT(t, filepath.Join(s, "closed")); closed != "w1:p8\n" || !exists(filepath.Join(d, "work", "scratch", "last-w1-p8.txt")) {
		t.Errorf("closed %q, or its screen not saved first", closed)
	}

	live(t, s, "t-zz-9", "w1 w1:p6 "+d)
	live(t, s, "t-yy-9", "w1 w1:p4 "+other)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine || hdr() != "t-zz-9" {
		t.Errorf("a stray swept into handoff=: %d %q %q", code, out, hdr())
	}
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != "OK end t-zz-9 pane=w1:p6\n"+timeoutLine || hdr() != "-" {
		t.Errorf("a stray ended: %d %q %q", code, out, hdr())
	}
	if closed := readFileT(t, filepath.Join(s, "closed")); !exists(filepath.Join(s, "live", "t-yy-9")) || exists(filepath.Join(s, "prompts")) || strings.Contains(closed, "w1:p4") {
		t.Errorf("another project's session touched")
	}

	live(t, s, "t-architect", "w1 w1:p2")
	set("t-architect")
	write(t, filepath.Join(s, "close-fail"), "", 0o644)
	code, out := waitCall(t, d, "--timeout", "0")
	if code != exitOK || !strings.HasPrefix(out, "HANDOFF t-architect pane=w1:p2 not ended: FAIL pane-close: w1:p2") || hdr() != "t-architect" {
		t.Errorf("a failed end, raised: %d %q %q", code, out, hdr())
	}
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine || hdr() != "t-architect" {
		t.Errorf("raised once, kept for the retry: %d %q %q", code, out, hdr())
	}
	os.Remove(filepath.Join(s, "close-fail"))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != "OK end t-architect pane=w1:p2\n"+timeoutLine || hdr() != "-" || exists(filepath.Join(d, "work", "scratch", "event-handoff-t-architect.md")) {
		t.Errorf("the retry ends it: %d %q %q", code, out, hdr())
	}
}

// R.2 (F30): a usage limit on the executive's own session holds the whole
// pass, a unit's GREEN included, and no TIMEOUT; at the reset the wait wakes
// it, and --wake, the StopFailure hook's, prompts it.
func TestWaitSelfHold(t *testing.T) {
	d, s := waitFix(t)
	const esid = "22222222-3333-4444-8555-666666666666"
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	b, _ := os.ReadFile(inv)
	write(t, inv, strings.Replace(string(b), "t-executive-r0 x ", "t-executive-r0 "+esid+" ", 1), 0o644)
	live(t, s, "t-executive-r0", "w1 w1:p1 "+d)
	transcript(t, esid, "You've hit your limit · resets 3pm (UTC)")
	logRecs(t, d, esid, `{"kind":"event","event":"PreToolUse","tool":"Bash","t":"`+ts(time.Minute)+`"}`, `{"kind":"event","event":"StopFailure","f":{"error":"rate_limit"},"t":"`+ts(0)+`"}`)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", greenYAML))
	e := &env{nil, &strings.Builder{}, &strings.Builder{}, d, os.Getenv}
	if code, done := waitOnce(e, d, time.Now()); done || e.stdout.(*strings.Builder).String() != "" || u1Line(t, d) == nil {
		t.Fatalf("held: %d %v %q", code, done, e.stdout)
	}
	oldClock := wallClock
	t.Cleanup(func() { wallClock = oldClock })
	wallClock = func() time.Time { return time.Now().Add(25 * time.Hour).Round(0) }
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !regexp.MustCompile(`^RESUMED t-executive-r0 reset=\S+T15:00:00Z: your usage limit has reset: taco wait\n$`).MatchString(out) {
		t.Errorf("the reset: %d %q", code, out)
	}
	if code, out := waitCall(t, d, "--wake"); code != exitOK || !strings.HasPrefix(out, "RESUMED t-executive-r0 ") || !strings.HasPrefix(lastPrompt(t, s), "RESUMED t-executive-r0 ") {
		t.Errorf("--wake prompts the executive: %d %q", code, out)
	}
	logRecs(t, d, esid, `{"kind":"event","event":"UserPromptSubmit","t":"`+ts(0)+`"}`)
	if _, ok := selfHold(e, d, map[string]string{"sid": esid}); ok {
		t.Errorf("an act after the StopFailure ends the hold")
	}
}

// launcher puts a fake account lookup (Omarchy's) on PATH that answers the
// folder its func last wrote, and pins this process to conf, as the launcher
// marks the session it started.
func launcher(t *testing.T, conf string) func(active string) {
	t.Helper()
	bin := t.TempDir()
	write(t, filepath.Join(bin, "omarchy-agent-account-home"), "#!/bin/sh\ncat "+bin+"/active\n", 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(accountPin, conf)
	return func(a string) { write(t, filepath.Join(bin, "active"), a, 0o644) }
}

// A usage limit holds the account it was met on, which the unit line keeps
// in its baseline file's name. A line written before holds as it did; with
// its account active the hold holds the child's spawn; with another active
// the held unit is HELD once, with its resume, and the spawn starts on the
// active account; the resume ends the held session, keeps its baseline, and
// its line then names the active account.
func TestWaitHoldFollowsAccount(t *testing.T) {
	d, s := waitFix(t)
	kid := withOrigin(t, spawnFixture(t, filepath.Dir(d), "kid", ""))
	child := "#### C.1 Child\nTier: quick · Entry: signed off.\nWrites: ../kid (c.txt)\nDone: y\n- [ ] `evidence:`\n\n"
	write(t, filepath.Join(d, "work", "plans", "coord.md"), strings.Replace(waitDoc, "#### U.2", child+"#### U.2", 1), 0o644)
	setJSON(t, d, projectJSON, "children", `{"kid": "../kid"}`)
	gitT(t, d, "add", "-A")
	logRun(t, d, gitT(t, d, "write-tree"), "")
	gitT(t, d, "commit", "-q", "-m", "T U.1: a child")
	gitT(t, d, "push", "-q", "origin", "main")
	mainAcct := os.Getenv("CLAUDE_CONFIG_DIR") // its folder is .claude
	backup := filepath.Join(t.TempDir(), "backup")
	switchTo := launcher(t, mainAcct)
	held := func(bf string) {
		t.Helper()
		resetU1(t, d)
		l := u1Line(t, d)
		l[8] = bf
		setUnitLine(d, "U.1", strings.Join(l, " "))
		write(t, filepath.Join(d, bf), "pre.txt\n", 0o644)
		transcript(t, coordSID, "You've hit your limit · resets 3pm (UTC)")
		logRecs(t, d, coordSID, `{"kind":"event","event":"StopFailure","f":{"error":"rate_limit"},"t":"`+ts(0)+`"}`)
		write(t, filepath.Join(s, "status-t-u-1"), "idle", 0o644)
	}
	holds := func(what string) {
		t.Helper()
		if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine || !strings.HasPrefix(u1Line(t, d)[6], "hold:") || unitLine(d, "C.1") != nil {
			t.Fatalf("%s: holds the spawn: %d %q %q", what, code, out, u1Line(t, d))
		}
	}
	// A line written before keeps no account: today's hold, whatever is active.
	switchTo(backup)
	held("work/scratch/baseline-U.1.txt")
	holds("a line written before")
	// The hold's account still active: it holds.
	switchTo(mainAcct)
	bf := "work/scratch/baseline-U.1-on-.claude.txt"
	held(bf)
	holds("its account active")
	// Another account active: HELD once, then the spawn, on that account.
	switchTo(backup)
	code, out := waitCall(t, d, "--timeout", "0")
	if want := "HELD U.1 account=.claude reset="; code != exitOK || !strings.HasPrefix(out, want) || !strings.Contains(out, "T15:00:00Z active=backup: ") ||
		!strings.HasSuffix(out, "taco spawn U.1 --resume "+coordSID+" (it ends the held session first), then taco wait\n") || !strings.HasPrefix(u1Line(t, d)[6], "held:") {
		t.Fatalf("HELD: %d %q %q", code, out, u1Line(t, d))
	}
	code, out = waitCall(t, d, "--timeout", "0")
	c1 := unitLine(d, "C.1")
	if code != exitOK || !strings.HasPrefix(out, "OK spawn t-c-1 pane=w1:p7 ") || strings.Contains(out, "HELD") || c1 == nil || c1[8] != "work/scratch/baseline-C.1-on-backup.txt" {
		t.Fatalf("the spawn on the active account: %d %q %q", code, out, c1)
	}
	if b, _ := os.ReadFile(filepath.Join(s, "tab.args")); !strings.Contains(string(b), "--cwd\n"+kid+"\n") || strings.Contains(string(b), "CLAUDE_CONFIG_DIR") {
		t.Errorf("the launcher picks the account: %q", b)
	}
	// Its account active again: held again, and the spawns with it.
	write(t, filepath.Join(s, "status-t-c-1"), "working", 0o644)
	switchTo(mainAcct)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine || !strings.HasPrefix(u1Line(t, d)[6], "hold:") {
		t.Errorf("active again: %d %q %q", code, out, u1Line(t, d))
	}
	// The act: the held session ended, resumed with its baseline, on backup.
	switchTo(backup)
	write(t, filepath.Join(d, "work", "scratch", "kickoff-U.1.md"), "k\n", 0o644)
	code, out, _ = call(t, d, "spawn", "U.1", "--resume", coordSID)
	l := u1Line(t, d)
	if code != exitOK || !strings.HasPrefix(out, "OK end t-u-1 pane=w1:p3\n") || !strings.Contains(out, "\nOK spawn t-u-1 ") || l == nil || l[3] != coordSID || l[8] != "work/scratch/baseline-U.1-on-backup.txt" {
		t.Fatalf("the resume: %d %q %q", code, out, l)
	}
	if b, _ := os.ReadFile(filepath.Join(d, l[8])); string(b) != "pre.txt\n" || !strings.HasPrefix(lastPrompt(t, s), "Your session was restarted") {
		t.Errorf("a restart keeps its baseline: %q, prompt %q", b, lastPrompt(t, s))
	}
}

// A line that keeps an account reads as one written before: status, the
// wait's event, and exit, which reads and removes the baseline file the line
// names (src/pre.txt, listed there, is no stray). It uses only what every
// build has, so an older build runs it as it stands.
func TestLineAccountOldReaders(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(d, "src", "pre.txt"), "x\n", 0o644)
	for _, bf := range []string{"work/scratch/baseline-U.1.txt", "work/scratch/baseline-U.1-on-backup.txt"} {
		resetU1(t, d)
		l := u1Line(t, d)
		l[8] = bf
		setUnitLine(d, "U.1", strings.Join(l, " "))
		write(t, filepath.Join(d, bf), "src/pre.txt\n", 0o644)
		_, st, _ := call(t, d, "status")
		logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", "verdict: LOCAL FIX\nnext: y"))
		code, ev := waitCall(t, d, "--timeout", "0")
		_, ex, _ := call(t, d, "exit", "U.1", "--end")
		t.Logf("%s\nstatus: %q\nwait: %d %q\nexit: %q", bf, st, code, ev, ex)
		if !strings.Contains(st, "\nU.1 t-u-1 pane=w1:p3 age=") ||
			code != exitOK || !strings.HasPrefix(ev, "VERDICT U.1 LOCAL FIX yaml=work/scratch/yaml-U.1.md: ") ||
			!strings.Contains(ex, "OK exit U.1 ended=t-u-1") || strings.Contains(ex, "FAIL") || exists(filepath.Join(d, bf)) || u1Line(t, d) != nil {
			t.Errorf("%s: status %q wait %d %q exit %q", bf, st, code, ev, ex)
		}
		live(t, s, "t-u-1", "w1 w1:p3")
	}
}

// The executive's own limit holds the pass while its account is the active
// one; with another active it is HELD once, naming its session.
func TestWaitSelfHoldAccount(t *testing.T) {
	d, s := waitFix(t)
	const esid = "22222222-3333-4444-8555-666666666666"
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	b, _ := os.ReadFile(inv)
	write(t, inv, strings.Replace(string(b), "t-executive-r0 x ", "t-executive-r0 "+esid+" ", 1), 0o644)
	live(t, s, "t-executive-r0", "w1 w1:p1 "+d)
	transcript(t, esid, "You've hit your limit · resets 3pm (UTC)")
	logRecs(t, d, esid, `{"kind":"event","event":"StopFailure","f":{"error":"rate_limit"},"t":"`+ts(0)+`"}`)
	mainAcct := os.Getenv("CLAUDE_CONFIG_DIR")
	switchTo := launcher(t, mainAcct)
	switchTo(mainAcct)
	e := &env{nil, &strings.Builder{}, &strings.Builder{}, d, os.Getenv}
	if code, done := waitOnce(e, d, time.Now()); done || e.stdout.(*strings.Builder).String() != "" {
		t.Fatalf("its account active: held: %d %v %q", code, done, e.stdout)
	}
	switchTo(filepath.Join(t.TempDir(), "backup"))
	out := e.stdout.(*strings.Builder)
	if code, done := waitOnce(e, d, time.Now()); !done || code != exitOK || !strings.HasPrefix(out.String(), "HELD t-executive-r0 account=.claude reset=") ||
		!strings.Contains(out.String(), "T15:00:00Z active=backup: ") || !strings.Contains(out.String(), "(sid="+esid+")") {
		t.Errorf("another active: %d %v %q", code, done, out)
	}
}

// The whole-run move: one call ends the executive and each live unit not on
// the active account, resumes each there under its own herdr name, the
// executive last, and refuses with no launcher or from the executive itself.
func TestSpawnMoveRun(t *testing.T) {
	d, s := waitFix(t)
	const esid = "22222222-3333-4444-8555-666666666666"
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	b, _ := os.ReadFile(inv)
	write(t, inv, strings.Replace(string(b), "t-executive-r0 x ", "t-executive-r0 "+esid+" ", 1), 0o644)
	write(t, filepath.Join(d, "work", "scratch", "kickoff-U.1.md"), "k\n", 0o644)
	t.Setenv("HERDR_PANE_ID", "w1:p9")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	l := u1Line(t, d)
	l[8] = "work/scratch/baseline-U.1-on-.claude.txt"
	setUnitLine(d, "U.1", strings.Join(l, " "))
	write(t, filepath.Join(d, l[8]), "pre.txt\n", 0o644)
	alive := func() {
		live(t, s, "t-executive-r0", "w1 w1:p1 "+d)
		live(t, s, "t-u-1", "w1 w1:p3")
	}
	alive()
	// No launcher: no active account to move to; nothing is ended.
	t.Setenv(accountPin, "")
	os.Unsetenv(accountPin)
	if code, out, _ := call(t, d, "spawn", "move", "executive"); code != exitUsage || exists(filepath.Join(s, "prompts")) {
		t.Fatalf("no launcher: %d %q", code, out)
	}
	mainAcct := os.Getenv("CLAUDE_CONFIG_DIR")
	switchTo := launcher(t, mainAcct)
	switchTo(filepath.Join(t.TempDir(), "backup"))
	// From the executive's own session: refused, nothing ended.
	t.Setenv("CLAUDE_CODE_SESSION_ID", esid)
	if code, out, _ := call(t, d, "spawn", "move", "executive"); code != exitFail || !strings.Contains(out, "t-executive-r0 is this call's caller") || exists(filepath.Join(s, "prompts")) {
		t.Fatalf("from the executive: %d %q", code, out)
	}
	t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	code, out, _ := call(t, d, "spawn", "move", "executive")
	l = u1Line(t, d)
	if code != exitOK || !strings.HasPrefix(out, "OK end t-executive-r0 pane=w1:p1\n") || !strings.Contains(out, "\nOK end t-u-1 pane=w1:p3\n") ||
		!strings.Contains(out, "\nOK spawn t-u-1 ") || !strings.Contains(out, "\nOK spawn t-executive-r0 ") || !strings.HasSuffix(out, "OK move account=backup executive=t-executive-r0 units=U.1\n") ||
		strings.Contains(out, "stale") {
		t.Fatalf("the move: %d %q", code, out)
	}
	if l == nil || l[3] != coordSID || l[8] != "work/scratch/baseline-U.1-on-backup.txt" {
		t.Errorf("the unit's line on backup, its sid kept: %q", l)
	}
	if b, _ := os.ReadFile(filepath.Join(d, l[8])); string(b) != "pre.txt\n" {
		t.Errorf("its baseline kept: %q", b)
	}
	a := startArgs(t, s)
	if next(a, "--resume") != esid || next(a, "--name") != "t-executive-r0" || !hasArg(a, "--remote-control") || !strings.HasPrefix(lastPrompt(t, s), "Your session was moved to the active Claude account") {
		t.Errorf("the executive resumed under its name: %q, prompt %q", a, lastPrompt(t, s))
	}
	if hd, _ := header(d); hd["sid"] != esid || hd["name"] != "t-executive-r0" {
		t.Errorf("the header keeps its session: %q", hd)
	}
	// Again: the unit is on the active account and is left as it is.
	os.Remove(filepath.Join(s, "prompts"))
	alive()
	code, out, _ = call(t, d, "spawn", "move", "executive")
	if p, _ := os.ReadFile(filepath.Join(s, "prompts")); code != exitOK || strings.Contains(out, "t-u-1") || strings.Contains(string(p), "/exit") || !strings.HasSuffix(out, "OK move account=backup executive=t-executive-r0 units=-\n") {
		t.Errorf("a unit on the active account stays: %d %q %q", code, out, p)
	}
	// A herdr error that is not "gone" leaves the unit, named, and the move FAILs.
	switchTo(mainAcct)
	alive()
	write(t, filepath.Join(s, "get-fail-t-u-1"), "", 0o644)
	code, out, _ = call(t, d, "spawn", "move", "executive")
	if code != exitFail || !strings.Contains(out, "FAIL move U.1: herdr: ") || !strings.Contains(out, "\nOK spawn t-executive-r0 ") || !strings.HasSuffix(out, "left=U.1: each left unit's line above says why\n") {
		t.Errorf("a herdr error is no gone unit: %d %q", code, out)
	}
}

// D10: the pause ends the executive and the live unit, its line kept at
// phase paused with its sid; the wait prints PAUSED and reads a paused line
// as no GONE; status says it; nothing spawns; the resume resumes the unit by
// its sid, then the executive, and clears the mark.
func TestSpawnPauseResume(t *testing.T) {
	d, s := waitFix(t)
	const esid = "22222222-3333-4444-8555-666666666666"
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	b, _ := os.ReadFile(inv)
	write(t, inv, strings.Replace(string(b), "t-executive-r0 x ", "t-executive-r0 "+esid+" ", 1), 0o644)
	write(t, filepath.Join(d, "work", "scratch", "kickoff-U.1.md"), "k\n", 0o644)
	t.Setenv("HERDR_PANE_ID", "w1:p9")
	live(t, s, "t-executive-r0", "w1 w1:p1 "+d)
	live(t, s, "t-u-1", "w1 w1:p3")
	if code, out, _ := call(t, d, "spawn", "resume", "executive"); code != exitUsage {
		t.Fatalf("resume of a run not paused: %d %q", code, out)
	}
	code, out, _ := call(t, d, "spawn", "pause", "executive")
	l := u1Line(t, d)
	if code != exitOK || !strings.HasPrefix(out, "OK end t-executive-r0 pane=w1:p1\n") || !strings.Contains(out, "\nOK end t-u-1 pane=w1:p3\n") ||
		!strings.HasSuffix(out, "OK pause executive=t-executive-r0 units=U.1: taco spawn resume executive resumes each by its sid\n") {
		t.Fatalf("the pause: %d %q", code, out)
	}
	if l == nil || l[3] != coordSID || l[6] != "paused" {
		t.Fatalf("the unit's line kept, paused, its sid kept: %q", l)
	}
	if hd, _ := header(d); hd["paused"] == "" || hd["sid"] != esid {
		t.Fatalf("the header marked: %q", hd)
	}
	// From another session: no claim, so the resume keeps the executive's sid.
	t.Setenv("CLAUDE_CODE_SESSION_ID", "33333333-3333-4333-8333-333333333333")
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "PAUSED t-executive-r0 since=") {
		t.Errorf("the wait while paused: %d %q", code, out)
	}
	t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	if hd, _ := header(d); hd["sid"] != esid {
		t.Fatalf("the paused header claimed: %q", hd)
	}
	if _, out, _ := call(t, d, "status"); !strings.Contains(out, "PAUSED since=") || !strings.Contains(out, "last=paused sid="+coordSID) || strings.Contains(out, "GONE") {
		t.Errorf("status while paused: %q", out)
	}
	if code, out, _ := call(t, d, "spawn", "U.1"); code != exitFail || !strings.Contains(out, "this run is paused") {
		t.Errorf("a spawn while paused: %d %q", code, out)
	}
	// A paused line read by the wait with no mark on the header: no GONE.
	hd, _ := header(d)
	setHeader(d, "paused", "")
	if _, out := waitCall(t, d, "--timeout", "0"); strings.Contains(out, "GONE") || strings.Contains(out, "OK spawn") {
		t.Errorf("a paused line read by the wait: %q", out)
	}
	setHeader(d, "paused", hd["paused"])
	os.Remove(filepath.Join(s, "prompts"))
	code, out, _ = call(t, d, "spawn", "resume", "executive")
	l = u1Line(t, d)
	if code != exitOK || !strings.Contains(out, "OK spawn t-u-1 ") || !strings.Contains(out, "\nOK spawn t-executive-r0 ") ||
		!strings.HasSuffix(out, "OK resume executive=t-executive-r0 units=U.1\n") || strings.Contains(out, "stale") {
		t.Fatalf("the resume: %d %q", code, out)
	}
	if l == nil || l[3] != coordSID || l[6] != "work" {
		t.Errorf("the unit resumed by its sid: %q", l)
	}
	a := startArgs(t, s)
	if next(a, "--resume") != esid || next(a, "--name") != "t-executive-r0" {
		t.Errorf("the executive resumed under its name: %q", a)
	}
	if hd, _ := header(d); hd["paused"] != "" || hd["sid"] != esid {
		t.Errorf("the mark cleared: %q", hd)
	}
}

// H.1: the executive's own pause ends its units in the call and itself
// after it, by a detached taco end; every sid is kept and the resume
// restores the units and the executive.
func TestSpawnPauseFromTheExecutive(t *testing.T) {
	d, s := waitFix(t)
	const esid = "22222222-3333-4444-8555-666666666666"
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	b, _ := os.ReadFile(inv)
	write(t, inv, strings.Replace(string(b), "t-executive-r0 x ", "t-executive-r0 "+esid+" ", 1), 0o644)
	write(t, filepath.Join(d, "work", "scratch", "kickoff-U.1.md"), "k\n", 0o644)
	live(t, s, "t-executive-r0", "w1 w1:p1 "+d)
	live(t, s, "t-u-1", "w1 w1:p3")
	t.Setenv("HERDR_PANE_ID", "w1:p1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", esid)
	var ended []string
	was := startSelfEnd
	startSelfEnd = func(root, name, pane string) error { ended = append(ended, name, pane); return nil }
	t.Cleanup(func() { startSelfEnd = was })
	code, out, _ := call(t, d, "spawn", "pause", "executive")
	if code != exitOK || strings.Contains(out, "OK end t-executive-r0") || !strings.Contains(out, "OK end t-u-1 pane=w1:p3\n") ||
		!strings.HasSuffix(out, "OK pause executive=t-executive-r0 units=U.1: taco spawn resume executive resumes each by its sid\n") {
		t.Fatalf("the executive's own pause: %d %q", code, out)
	}
	if strings.Join(ended, " ") != "t-executive-r0 w1:p1" {
		t.Fatalf("the executive's own end, detached: %q", ended)
	}
	if l := u1Line(t, d); l == nil || l[3] != coordSID || l[6] != "paused" {
		t.Fatalf("the unit's line kept, paused, its sid kept: %q", l)
	}
	if hd, _ := header(d); hd["paused"] == "" || hd["sid"] != esid {
		t.Fatalf("the header marked, its sid kept: %q", hd)
	}
	os.Remove(filepath.Join(s, "live", "t-executive-r0")) // the detached end ran
	t.Setenv("HERDR_PANE_ID", "w1:p9")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	os.Remove(filepath.Join(s, "prompts"))
	code, out, _ = call(t, d, "spawn", "resume", "executive")
	if code != exitOK || !strings.Contains(out, "OK spawn t-u-1 ") || !strings.HasSuffix(out, "OK resume executive=t-executive-r0 units=U.1\n") {
		t.Fatalf("the resume: %d %q", code, out)
	}
	if l := u1Line(t, d); l == nil || l[3] != coordSID || l[6] != "work" {
		t.Errorf("the unit resumed by its sid: %q", l)
	}
	if a := startArgs(t, s); next(a, "--resume") != esid || next(a, "--name") != "t-executive-r0" {
		t.Errorf("the executive resumed under its name: %q", a)
	}
}

// V87, kept as a regression: at a boundary (no unit line) of a run whose
// next act is a unit row, taco hold . takes the checkout, as ends.md §1's
// target move does: under its lines next WAITs the row, so the hold is what
// stops the wait's next spawn, not a TaskStop of the wait.
func TestHoldOwnCheckoutAtUnitBoundary(t *testing.T) {
	d, s := waitFix(t)
	quietHold(t)
	gitT(t, d, "branch", "-q", "--set-upstream-to=origin/main")
	dropUnitLine(d, "U.1")
	doc := "work/plans/coord.md"
	if nx, _ := nextUnits(d, doc); !slices.ContainsFunc(nx, func(n string) bool { return strings.HasPrefix(n, "NEXT U.1") }) {
		t.Fatalf("fixture: no NEXT U.1: %q", nx)
	}
	write(t, filepath.Join(s, "pane-w9:p1"), "w9 /elsewhere claude idle", 0o644)
	t.Setenv("HERDR_PANE_ID", "w9:p1")
	if code, out, _ := call(t, d, "hold", ".", "--timeout", "5"); code != exitOK || !strings.Contains(out, "OK hold "+d+" ") {
		t.Errorf("a hold at a unit boundary: %d %q", code, out)
	}
	if nx, _ := nextUnits(d, doc); !slices.ContainsFunc(nx, func(n string) bool { return strings.HasPrefix(n, "WAIT U.1") }) {
		t.Errorf("under the hold, U.1 still spawns: %q", nx)
	}
	call(t, d, "hold", ".", "--release")
}

// F37, F45: a re-armed wait over a live unit held at a reported VERDICT
// does not print it again (V98), though its transcript gained an
// away_summary and its taco log an idle_prompt Notification and the summary's
// aid SubagentStop; an acting record past the cursor ends it.
func TestWaitVerdictAgain(t *testing.T) {
	d, _ := waitFix(t)
	transcript(t, coordSID, "verdict: LOCAL FIX\nnext: y")
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", "verdict: LOCAL FIX\nnext: y"))
	want := "VERDICT U.1 LOCAL FIX yaml=work/scratch/yaml-U.1.md: judge it by units.md §3 (the unit is t-u-1); accepted: taco exit U.1 --end --record --log \"<the call>\"; else answer t-u-1" + newUnitClause + ", then taco wait\nverdict: LOCAL FIX\nnext: y\n"
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != want {
		t.Fatalf("first: %d %q", code, out)
	}
	old := time.Now().Add(-time.Minute)
	os.Chtimes(filepath.Join(d, "work", "scratch", "event-U.1.md"), old, old)
	tp := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "p", coordSID+".jsonl")
	f, _ := os.OpenFile(tp, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString(`{"type":"system","subtype":"away_summary"}` + "\n")
	f.Close()
	logRecs(t, d, coordSID, `{"kind":"event","event":"Notification","f":{"notification_type":"idle_prompt"},"t":"`+ts(0)+`"}`,
		`{"kind":"event","event":"SubagentStop","aid":"a5f1","t":"`+ts(0)+`"}`)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Fatalf("V98: told once, past housekeeping: %d %q", code, out)
	}
	// V98: told once to each executive: one that took the run over hears it.
	write(t, filepath.Join(d, "work", "scratch", "told.md"), "t-executive-old\n", 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != want {
		t.Fatalf("a new executive: %d %q", code, out)
	}
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Fatalf("the new executive, told once: %d %q", code, out)
	}
	logRecs(t, d, coordSID, `{"kind":"event","event":"PreToolUse","tool":"Bash","t":"`+ts(0)+`"}`)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("worked since: %d %q", code, out)
	}
}

// F47: a work-phase unit with nothing logged past its cursor whose pane herdr
// reads blocked (a dialog that logs no PermissionRequest) is DIALOG after 60 s.
func TestWaitHerdrDialog(t *testing.T) {
	d, s := waitFix(t)
	logRecs(t, d, coordSID, `{"kind":"event","event":"PreToolUse","t":"`+ts(0)+`"}`)
	fi, _ := os.Stat(logPath(&env{getenv: os.Getenv}, filepath.Base(d), coordSID))
	start := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	setUnitLine(d, "U.1", fmt.Sprintf("U.1 t-u-1 w1:p3 %s %s %s work 0 work/scratch/baseline-U.1.txt %d", coordSID, filepath.Base(d), start, fi.Size()))
	write(t, filepath.Join(s, "status-t-u-1"), "blocked", 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Fatalf("blocked under 60 s: %d %q", code, out)
	}
	l := u1Line(t, d)
	if l == nil || !strings.HasPrefix(l[6], "blk:") {
		t.Fatalf("the blocked clock: %q", l)
	}
	l[6] = "blk:" + time.Now().Add(-61*time.Second).UTC().Format(time.RFC3339)
	setUnitLine(d, "U.1", strings.Join(l, " "))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != "DIALOG U.1 herdr: read from the screen alone (herdr reads the pane blocked; no request is logged): herdr agent read t-u-1 --source visible --lines 60; which row by units.md §1; Yes: herdr agent send-keys t-u-1 <its digit>; No: its digit, then herdr agent prompt t-u-1 \"<the alternative>\"; then taco wait\n" {
		t.Errorf("blocked 61 s: %d %q", code, out)
	}
}

// F48: a signal ends the wait with a line that says to re-arm it.
func TestWaitKilled(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	go func() {
		time.Sleep(500 * time.Millisecond)
		syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}()
	if code, out := waitCall(t, d, "--timeout", "20"); code != exitFail || out != "KILLED: the wait was stopped; run taco wait again\n" {
		t.Errorf("SIGTERM: %d %q", code, out)
	}
}

// The usage edges, <doc> filling a header that names none, and C68's own
// state: a ticked unit whose session ended loses its line, and a kickoff
// with no line goes.
// F25: a unit's logged act restarts C55's clock, as a commit does.
func TestStalledLoggedAct(t *testing.T) {
	d, _ := waitFix(t)
	u := u1Line(t, d)
	now := time.Now().Add(5 * time.Hour) // the commit and start are > 3 h old
	if !stalled(&env{getenv: os.Getenv}, d, u, now) {
		t.Fatal("no log, an old commit: stalled")
	}
	logRecs(t, d, coordSID, stopRecAt(2, -4*time.Hour)) // an hour before now
	if stalled(&env{getenv: os.Getenv}, d, u, now) {
		t.Error("a logged act an hour ago: not stalled")
	}
}

func TestWaitUsageAndSettle(t *testing.T) {
	d, s := waitFix(t)
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	if code, _ := waitCall(t, d, "work/plans/doc.md"); code != exitUsage {
		t.Errorf("another doc: %d", code)
	}
	if code, _ := waitCall(t, d, "--timeout", "-1"); code != exitUsage {
		t.Errorf("negative timeout: %d", code)
	}
	b, _ := os.ReadFile(inv)
	write(t, inv, strings.Replace(string(b), " doc=work/plans/coord.md base=abc1234", "", 1), 0o644)
	if code, _ := waitCall(t, d, "--timeout", "0"); code != exitUsage {
		t.Errorf("no doc= and no <doc>: %d", code)
	}
	kid := filepath.Join(filepath.Dir(d), "kid") // F102: each child's base too
	gitT(t, filepath.Dir(d), "init", "-q", "-b", "main", kid)
	gitT(t, kid, "commit", "-q", "--allow-empty", "-m", "base")
	setJSON(t, d, projectJSON, "children", `{"kid": "../kid"}`)
	waitCall(t, d, "work/plans/coord.md", "--timeout", "0")
	if hd, _ := header(d); hd["doc"] != "work/plans/coord.md" || hd["base"] == "" || hd["base-kid"] != gitT(t, kid, "rev-parse", "--short", "HEAD") {
		t.Errorf("<doc> fills the header: %v", hd)
	}
	write(t, filepath.Join(d, "work", "scratch", "kickoff-Z.9.md"), "k\n", 0o644)
	write(t, filepath.Join(d, "work", "scratch", "kickoff-U.1.md"), "k\n", 0o644)
	// R.3 (F31): a child unit ended apart from its exit leaves its kickoff in
	// the child's work/scratch/: one of this doc's units with no line goes; one
	// the child's own inventory names, or no unit of this doc, stays.
	ks := filepath.Join(kid, "work", "scratch")
	for _, n := range []string{"U.2", "U.1-r", "X.1", "Q.1"} {
		write(t, filepath.Join(ks, "kickoff-"+n+".md"), "You are a `/implement` session for "+n+" of work/plans/coord.md (main).\n", 0o644)
	}
	write(t, filepath.Join(ks, "kickoff-U.2-own.md"), "You are a `/implement` session for U.2 of work/plans/kid.md (main).\n", 0o644) // the child's own run's
	write(t, filepath.Join(ks, "executive.md"), "# executive k-executive-r0 y\nX.1 k-x-1 w2:p1 y kid 2026-01-01T00:00:00Z work 0 - 0\n", 0o644)
	write(t, filepath.Join(d, "work", "plans", "coord.md"), strings.Replace(waitDoc, "Done: y\n- [ ]", "Done: y\n- [x]", 1), 0o644)
	os.Remove(filepath.Join(s, "live", "t-u-1"))
	waitCall(t, d, "--timeout", "0")
	if u1Line(t, d) != nil || exists(filepath.Join(d, "work", "scratch", "kickoff-Z.9.md")) || exists(filepath.Join(d, "work", "scratch", "kickoff-U.1.md")) {
		t.Errorf("C68: line or kickoff stayed")
	}
	if exists(filepath.Join(ks, "kickoff-U.2.md")) || exists(filepath.Join(ks, "kickoff-U.1-r.md")) || !exists(filepath.Join(ks, "kickoff-X.1.md")) || !exists(filepath.Join(ks, "kickoff-Q.1.md")) || !exists(filepath.Join(ks, "kickoff-U.2-own.md")) {
		t.Errorf("F31: the child's kickoffs: U.2 %v U.1-r %v X.1 %v Q.1 %v", exists(filepath.Join(ks, "kickoff-U.2.md")), exists(filepath.Join(ks, "kickoff-U.1-r.md")), exists(filepath.Join(ks, "kickoff-X.1.md")), exists(filepath.Join(ks, "kickoff-Q.1.md")))
	}
	write(t, inv, "", 0o644)
	if code, _ := waitCall(t, d); code != exitUsage {
		t.Errorf("no header: %d", code)
	}
	if code, _, _ := call(t, d, "status"); code != exitUsage {
		t.Errorf("status, no header: %d", code)
	}
}

func TestUsageResetAt(t *testing.T) {
	at := time.Date(2026, 11, 24, 16, 0, 0, 0, time.UTC)
	for msg, want := range map[string]string{
		"You've hit your limit · resets 3pm (UTC)":      "2026-11-25T15:00:00Z",
		"limit reached · resets 5:30pm (UTC)":           "2026-11-24T17:30:00Z",
		"Your limit will reset at 12am (Europe/London)": "2026-11-25T00:00:00Z",
		// F20: the dated form R.2's dialog showed.
		"You've hit your Fable limit · resets Nov 30, 1am (UTC)": "2026-11-30T01:00:00Z",
		"resets Jan 2, 9:15am (UTC)":                             "2027-01-02T09:15:00Z",
	} {
		if r, ok := usageResetAt(msg, at); !ok || r.UTC().Format(time.RFC3339) != want {
			t.Errorf("%q: %v %v, want %s", msg, r, ok, want)
		}
	}
	if _, ok := usageResetAt("no time here", at); ok {
		t.Error("a message with no reset")
	}
}

// F59: a child-only unit's GONE and STUCK acts resume and respawn it in the
// child's checkout; the top tier is split, not respawned.
func TestWithActChild(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "par")
	write(t, filepath.Join(root, projectJSON), `{"children": {"kid": "../kid"}}`, 0o644)
	write(t, filepath.Join(root, "d.md"), "# d\n\n#### K.1 Kid\nTier: smartest\nWrites: ../kid/x\nDone: y\n- [ ] `evidence:`\n", 0o644)
	kid := filepath.Join(base, "kid")
	u := []string{"K.1", "t-k-1", "w1:p4", coordSID, "kid", "-", "work", "0", "-", "0"}
	if got, want := withAct(root, "d.md", u, "GONE K.1 sid="+coordSID, false), "GONE K.1 sid="+coordSID+": taco spawn K.1 --resume "+coordSID+" --cwd "+kid+", then taco wait"; got != want {
		t.Errorf("GONE:\n got %q\nwant %q", got, want)
	}
	if got, want := withAct(root, "d.md", u, "STUCK K.1 x", false), "STUCK K.1 x: taco end t-k-1 w1:p4, then split it by a step-log line and blocks of the doc (units.md §4), then taco wait"; got != want {
		t.Errorf("STUCK at the top:\n got %q\nwant %q", got, want)
	}
	write(t, filepath.Join(root, "d.md"), "# d\n\n#### K.1 Kid\nTier: common\nWrites: ../kid/x\nDone: y\n- [ ] `evidence:`\n", 0o644)
	if got, want := withAct(root, "d.md", u, "STUCK K.1 x", false), "STUCK K.1 x: taco end t-k-1 w1:p4, then taco spawn K.1 smarter --cwd "+kid+" (one tier up), then taco wait"; got != want {
		t.Errorf("STUCK in a child:\n got %q\nwant %q", got, want)
	}
}

// A usage printed after a refusal never stands in for its reason in wait's
// ERROR lines.
func TestLastNonEmptySkipsUsage(t *testing.T) {
	if got := lastNonEmpty("taco spawn: unit `x` is not a step id\nusage: taco spawn <unit>\n      more\n"); got != "taco spawn: unit `x` is not a step id" {
		t.Errorf("%q", got)
	}
}

// F83: one driver: a second wait refuses, naming the live wait's pid, which
// taco status prints; once it ends, a wait drives again.
func TestWaitOneDriver(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	lk, _ := holdWaitLock(d)
	if lk == nil {
		t.Fatal("no lock")
	}
	pid := fmt.Sprint(os.Getpid())
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitFail || !strings.HasPrefix(out, "FAIL wait: a wait is live as pid "+pid+" ") {
		t.Errorf("a second wait: %d %q", code, out)
	}
	if _, out, _ := call(t, d, "status"); !strings.Contains(out, "\nwait pid="+pid+": ") {
		t.Errorf("status names the live wait: %q", out)
	}
	lk.Close()
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("the lock released: %d %q", code, out)
	}
	if _, out, _ := call(t, d, "status"); strings.Contains(out, "wait pid=") {
		t.Errorf("status after the wait: %q", out)
	}
}

// F83: an inventory write killed between its steps leaves the inventory
// whole, and writers at once lose no line.
func TestInventoryWhole(t *testing.T) {
	d, _ := waitFix(t)
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	before := readFileT(t, inv)
	invHook = func() { panic("killed") }
	func() {
		defer func() { recover() }()
		setHeader(d, "progress", "2026-01-01T00:00:00Z")
	}()
	invHook = func() {}
	if got := readFileT(t, inv); got != before {
		t.Errorf("killed mid-write: %q, want %q", got, before)
	}
	done := make(chan bool)
	for i := 0; i < 20; i++ {
		go func() { setHeader(d, fmt.Sprintf("k%d", i), "v"); done <- true }()
	}
	for i := 0; i < 20; i++ {
		<-done
	}
	hd, _ := header(d)
	for i := 0; i < 20; i++ {
		if hd[fmt.Sprintf("k%d", i)] != "v" {
			t.Errorf("k%d lost: %v", i, hd)
		}
	}
	if u1Line(t, d) == nil {
		t.Error("U.1's line lost")
	}
}

// F83: spawn writes the unit's line before it starts the session.
func TestSpawnLineFirst(t *testing.T) {
	d, s := waitFix(t)
	dropUnitLine(d, "U.1")
	write(t, filepath.Join(s, "on-prompt"), "#!/usr/bin/env bash\ncp \""+filepath.Join(d, "work", "scratch", "executive.md")+"\" \"$LOOPSTATE/inv-at-prompt\"\n", 0o755)
	if code, out, _ := call(t, d, "spawn", "U.2", "common"); code != exitOK {
		t.Fatalf("spawn: %d %q", code, out)
	}
	if b := readFileT(t, filepath.Join(s, "inv-at-prompt")); !regexp.MustCompile(`\nU\.2 t-u-2 - [0-9a-f-]{36} `).MatchString(b) {
		t.Errorf("no line while the session started: %q", b)
	}
	if l := unitLine(d, "U.2"); l == nil || l[2] != "w1:p7" {
		t.Errorf("the line after the start: %q", l)
	}
}

// F85: a GROUP row's key holds no comma, so it is seen and stays in seen=.
func TestWaitGroupSeen(t *testing.T) {
	isolate(t)
	sf := planProject(t, strings.Replace(planFixture, "## 6. Checklist\n\n", "## 6. Checklist\n\nParallel: G1 = P.2, P.3 · mechanical: none\n\n", 1))
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=-\n", 0o644)
	want := "GROUP G1 = P.2, P.3: re-test the group by groups.md §2, then spawn its members\n"
	for i := 0; i < 2; i++ {
		if code, out := waitCall(t, sf, "--timeout", "0"); code != exitOK || out != map[bool]string{true: want, false: timeoutLine}[i == 0] {
			t.Errorf("pass %d: %d %q", i, code, out)
		}
		if hd, _ := header(sf); hd["seen"] != "GROUP:G1=P.2+P.3" {
			t.Errorf("pass %d: seen=%q", i, hd["seen"])
		}
	}
	// A group member's GONE and STUCK respawn it in its worktree.
	u := []string{"P.2", "t-p-2", "w1:p4", coordSID, filepath.Base(sf) + "--p-2", "-", "work", "0", "-", "0"}
	if got := withAct(sf, "work/plans/t.md", u, "GONE P.2 sid="+coordSID, false); !strings.HasSuffix(got, ": taco spawn P.2 --resume "+coordSID+" --worktree, then taco wait") {
		t.Errorf("GONE: %q", got)
	}
	if got := withAct(sf, "work/plans/t.md", u, "STUCK P.2 x", false); !strings.HasSuffix(got, ", then taco spawn P.2 common --worktree (one tier up), then taco wait") {
		t.Errorf("STUCK: %q", got)
	}
}

// F91: record removes the unit's YAML after its OK, so a later unit of the
// same id that never ran leaves no pending record; a fresh spawn removes a
// stale YAML and event.
func TestStaleYAML(t *testing.T) {
	d, s := waitFix(t)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", greenYAML))
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "OK record U.1 ") {
		t.Fatalf("U.1 cleared: %q", out)
	}
	if exists(scratchOf(d, "yaml", "U.1")) {
		t.Error("the YAML outlives its record")
	}
	// U.2 is live now (spawned by the wait); a mistaken record of U.1's id
	// in a later doc finds no YAML and writes no pending file.
	p := filepath.Join(d, "work", "plans", "coord.md")
	write(t, p, strings.Replace(readFileT(t, p), "- [x] `evidence:`", "- [ ] `evidence:`", 1), 0o644)
	gitT(t, d, "commit", "-q", "-am", "Step log: a later doc") // record reads HEAD's version
	gitT(t, d, "push", "-q", "origin", "main")
	if code, out, errOut := call(t, d, "record", "U.1"); code != exitUsage || !strings.Contains(out+errOut, "no work/scratch/yaml-U.1.md") || exists(filepath.Join(d, "work", "scratch", "record-U.1.args")) {
		t.Errorf("a stale record: %d %q %q", code, out, errOut)
	}
	// A fresh spawn starts with no earlier unit's files.
	write(t, scratchOf(d, "yaml", "U.3"), greenYAML, 0o644)
	write(t, scratchOf(d, "event", "U.3"), "IDLE U.3\n", 0o644)
	dropUnitLine(d, "U.2")
	os.Remove(filepath.Join(s, "live", "t-u-2"))
	write(t, p, strings.Replace(readFileT(t, p), "#### X.1", "#### U.3 Fix\nTier: common · Entry: signed off.\nWrites: src/\nDone: y\n- [ ] `evidence:`\n\n#### X.1", 1), 0o644)
	if code, out, _ := call(t, d, "spawn", "U.3", "common"); code != exitOK || exists(scratchOf(d, "yaml", "U.3")) || exists(scratchOf(d, "event", "U.3")) {
		t.Errorf("a fresh spawn keeps a stale file: %d %q", code, out)
	}
}

// F92: a wall-clock jump of three hours inside one wait (a suspend) is no
// age: no STUCK, no STALL.
func TestWaitClockJump(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	calls := 0
	old := wallClock
	wallClock = func() time.Time {
		calls++
		if calls > 2 { // the wait's start and its first pass read the true time
			return time.Now().Round(0).Add(3*time.Hour + time.Minute)
		}
		return time.Now().Round(0)
	}
	t.Cleanup(func() { wallClock = old })
	if code, out := waitCall(t, d, "--timeout", "1"); code != exitOK || out != timeoutLine {
		t.Errorf("a clock jump: %d %q", code, out)
	}
	// An age begun after the suspend keeps its wall length (a dialog raised
	// after the resume is DIALOG at 60 s); one begun before it loses it.
	now := time.Now()
	suspends = []suspend{{now.Add(-2 * time.Minute), 3 * time.Hour}}
	t.Cleanup(func() { suspends = nil })
	if a := ago(now, now.Add(-90*time.Second)); a != 90*time.Second {
		t.Errorf("an age begun after the resume: %v", a)
	}
	if a := ago(now, now.Add(-3*time.Hour-3*time.Minute)); a != 3*time.Minute {
		t.Errorf("an age begun before the suspend: %v", a)
	}
	resetU1(t, d)
	logRecs(t, d, coordSID, `{"kind":"event","event":"PermissionRequest","tool":"Bash","t":"`+now.Add(-90*time.Second).UTC().Format(time.RFC3339Nano)+`"}`)
	if l := readUnit(&env{getenv: os.Getenv, stdout: &strings.Builder{}}, d, u1Line(t, d), now); l.phase != "DIALOG" {
		t.Errorf("a dialog 90 s after the resume: %+v", l)
	}
}

// R.3 (F27): taco counts each plan redirect in the unit's line (<redirects>),
// so no compaction loses it, and the plan after the third is STUCK's act.
func TestWaitPlanRedirects(t *testing.T) {
	d, _ := waitFix(t)
	resetU1(t, d)
	plan := `{"kind":"event","event":"PermissionRequest","tool":"ExitPlanMode","t":"` + ts(0) + `"}`
	redirect := `{"kind":"event","event":"UserPromptSubmit","t":"` + ts(0) + `"}`
	for n := 0; n < 3; n++ {
		if n > 0 {
			logRecs(t, d, coordSID, redirect)
		}
		logRecs(t, d, coordSID, plan)
		code, out := waitCall(t, d, "--timeout", "0")
		if want := fmt.Sprintf("PLAN U.1 plan=- redirects=%d: ", n); code != exitOK || !strings.HasPrefix(out, want) {
			t.Fatalf("plan %d: %d %q, want %q", n, code, out, want)
		}
		if l := u1Line(t, d); l[7] != strconv.Itoa(n) {
			t.Errorf("plan %d: the line's redirects %q", n, l)
		}
	}
	logRecs(t, d, coordSID, redirect, plan)
	code, out := waitCall(t, d, "--timeout", "0")
	if code != exitOK || out != "STUCK U.1 3 plan redirects: taco end t-u-1 w1:p3, then taco spawn U.1 smarter (one tier up), then taco wait\n" {
		t.Errorf("the third redirect: %d %q", code, out)
	}
	if l := u1Line(t, d); l[6] != "STUCK" || l[7] != "3" {
		t.Errorf("the third redirect's line: %q", l)
	}
	// An approved plan (its PostToolUse) starts the count again.
	resetU1(t, d)
	approved := `{"kind":"event","event":"PostToolUse","tool":"ExitPlanMode","t":"` + ts(0) + `"}`
	logRecs(t, d, coordSID, plan, redirect, plan, approved, redirect, plan)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "PLAN U.1 plan=- redirects=0: ") {
		t.Errorf("a plan after an approved one: %d %q", code, out)
	}
}

// R.3 (F25, F26): an executive the developer started takes the header's name,
// sid and progress= through its own taco wait, a live predecessor handed off;
// with no header its wait writes one. A handed-off or a unit's session is
// refused.
func TestWaitClaim(t *testing.T) {
	d, s := waitFix(t)
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	os.MkdirAll(filepath.Join(s, "anon"), 0o755)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	as := func(pane string) string {
		sid := newSID()
		t.Setenv("CLAUDE_CODE_SESSION_ID", sid)
		t.Setenv("HERDR_PANE_ID", pane)
		write(t, filepath.Join(s, "anon", pane), "w1 "+pane+" a-shell\n", 0o644)
		return sid
	}
	// F25: the header's executive gone; the new one takes its name.
	a := as("w1:p5")
	code, out := waitCall(t, d, "--timeout", "0")
	hd, _ := header(d)
	if !strings.HasPrefix(out, "OK rename w1:p5 t-executive-r0\nOK claim t-executive-r0 sid="+a+" pane=w1:p5 (was t-executive-r0)\n") || hd["name"] != "t-executive-r0" || hd["sid"] != a || hd["progress"] == "-" || hd["doc"] != "work/plans/coord.md" {
		t.Fatalf("a developer-started executive: %d %q %v", code, out, hd)
	}
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("its own header, again: %d %q", code, out)
	}
	// Its predecessor live: the next name, refresh= up, the old one ended.
	b := as("w1:p6")
	code, out = waitCall(t, d, "--timeout", "0")
	hd, _ = header(d)
	if !strings.HasPrefix(out, "OK rename w1:p6 t-executive-r1\nOK claim t-executive-r1 sid="+b+" pane=w1:p6 (was t-executive-r0)\nOK end t-executive-r0 pane=w1:p5\n") || hd["sid"] != b || hd["refresh"] != "1" || hd["handoff"] != "-" {
		t.Errorf("a live predecessor: %d %q %v", code, out, hd)
	}
	// Refused: a session handoff= names, and a unit's own.
	live(t, s, "t-executive-r9", "w1 w1:p8")
	write(t, filepath.Join(s, "status-t-executive-r9"), "working", 0o644)
	setHeader(d, "handoff", "t-executive-r9")
	t.Setenv("CLAUDE_CODE_SESSION_ID", newSID())
	t.Setenv("HERDR_PANE_ID", "w1:p8")
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitFail || out != "FAIL wait: t-executive-r9 is in the header's handoff=: t-executive-r1 drives this run, and this session stops\n" {
		t.Errorf("a handed-off session: %d %q", code, out)
	}
	t.Setenv("CLAUDE_CODE_SESSION_ID", coordSID)
	t.Setenv("HERDR_PANE_ID", "w1:p3")
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitFail || out != "FAIL wait: this session is unit U.1's; only the executive drives\n" {
		t.Errorf("a unit's session: %d %q", code, out)
	}
	// F26: /executive conduct with no header: its wait writes one.
	write(t, inv, "loop r1 wL /x - -\n", 0o644)
	c := as("w1:p9")
	waitCall(t, d, "work/ledger.md", "--timeout", "0")
	hd, _ = header(d)
	if hd["name"] != "t-executive-r0" || hd["sid"] != c || hd["started"] == "" || hd["refresh"] != "0" || hd["handoff"] != "-" || hd["doc"] != "work/ledger.md" || !strings.Contains(readFileT(t, inv), "\nloop r1 wL /x - -\n") {
		t.Errorf("no header: %v %q", hd, readFileT(t, inv))
	}
}

// subRec is a record of subagent a1, aged ago: an event of a Bash call of cmd
// (tuid "" is none, as a PermissionRequest logs it).
func subRec(ev, tuid, cmd string, ago time.Duration) string {
	return fmt.Sprintf(`{"kind":"event","hook":"log","event":"%s","aid":"a1","tool":"Bash","tuid":"%s","text":"%s","n":{"tool_input":%d},"t":"%s"}`, ev, tuid, cmd, len(cmd), ts(ago))
}

func mainRec(ev string, ago time.Duration) string {
	return fmt.Sprintf(`{"kind":"event","event":"%s","tool":"Bash","tuid":"m1","t":"%s"}`, ev, ts(ago))
}

const subDialog = "DIALOG U.1 Bash: it asks for what the line below names (herdr agent read t-u-1 --source visible --lines 60 shows the dialog); which row by units.md §1; Yes: herdr agent send-keys t-u-1 <its digit>; No: its digit, then herdr agent prompt t-u-1 \"<the alternative>\"; then taco wait\none\n"

// subLook is readUnit's event for U.1, after after past now.
func subLook(t *testing.T, d string, after time.Duration) look {
	t.Helper()
	return readUnit(&env{getenv: os.Getenv, stdout: &strings.Builder{}, cwd: d}, d, u1Line(t, d), time.Now().Add(after))
}

// W.3: the report's log (a live run, 2026-11-30): a subagent's request, a main
// act, a Stop held for the subagent, then, once the first is answered, its
// second request. Each is DIALOG at once (permitGrace) and not before, though
// herdr reads the pane working.
func TestWaitSubagentDialogReport(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	logRecs(t, d, coordSID, subRec("PreToolUse", "t1", "one", 0), subRec("PermissionRequest", "", "one", 0),
		`{"kind":"event","event":"Notification","t":"`+ts(0)+`"}`, mainRec("PostToolUse", 0), stopRec(138), gateSaw(t, d, "U.1", "Waiting on the verifier."),
		`{"kind":"event","event":"Notification","t":"`+ts(0)+`"}`)
	if l := subLook(t, d, time.Second); l.event != "" {
		t.Errorf("the first, before permitGrace: %+v", l)
	}
	if l := subLook(t, d, 61*time.Second); l.event != "DIALOG U.1 Bash" {
		t.Errorf("the first, after dialogAfter: %+v", l)
	}
	logRecs(t, d, coordSID, subRec("PostToolUseFailure", "t1", "its error", 0), subRec("PreToolUse", "t2", "two", 0), subRec("PermissionRequest", "", "two", 0))
	if l := subLook(t, d, time.Second); l.event != "" {
		t.Errorf("the second, before permitGrace: %+v", l)
	}
	if l := subLook(t, d, 61*time.Second); l.event != "DIALOG U.1 Bash" {
		t.Errorf("the second, after dialogAfter: %+v", l)
	}
}

// W.3: what closes a subagent's request: its own call's end, its batch's (a
// No logs nothing else), its SubagentStop, the session's end or its restart.
// Not a main act, another call of that subagent, another subagent's records,
// nor a compaction.
func TestWaitSubagentDialogClosed(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	open := []string{subRec("PreToolUse", "t0", "one", 90*time.Second), subRec("PostToolUse", "t0", "one", 90*time.Second),
		subRec("PreToolUse", "t1", "one", 80*time.Second), subRec("PermissionRequest", "", "one", 70*time.Second),
		mainRec("PreToolUse", 0), mainRec("PostToolUse", 0),
		subRec("PreToolUse", "t2", "two", 0), subRec("PostToolUse", "t2", "two", 0),
		strings.ReplaceAll(subRec("PostToolBatch", "", "", 0), `"a1"`, `"a2"`), strings.ReplaceAll(subRec("SubagentStop", "", "", 0), `"a1"`, `"a2"`),
		`{"kind":"event","event":"SessionStart","f":{"source":"compact"},"t":"` + ts(0) + `"}`}
	for name, r := range map[string]string{
		"PostToolUse":        subRec("PostToolUse", "t1", "one", 0),
		"PostToolUseFailure": subRec("PostToolUseFailure", "t1", "its error", 0),
		"PermissionDenied":   subRec("PermissionDenied", "t1", "its reason", 0),
		"PostToolBatch":      `{"kind":"event","event":"PostToolBatch","aid":"a1","t":"` + ts(0) + `"}`,
		"SubagentStop":       `{"kind":"event","event":"SubagentStop","aid":"a1","t":"` + ts(0) + `"}`,
		"SessionStart":       `{"kind":"event","event":"SessionStart","f":{"source":"resume"},"t":"` + ts(0) + `"}`,
		"SessionEnd":         mainRec("SessionEnd", 0),
	} {
		resetU1(t, d)
		logRecs(t, d, coordSID, open...)
		if l := subLook(t, d, 0); l.event != "DIALOG U.1 Bash" {
			t.Errorf("%s: open before it: %+v", name, l)
		}
		logRecs(t, d, coordSID, r)
		if l := subLook(t, d, 0); strings.HasPrefix(l.event, "DIALOG") || (l.event != "") != (name == "SessionEnd") {
			t.Errorf("%s: closed by it: %+v", name, l)
		}
	}
}

// W.3: a request with no PreToolUse of its call before it has no tuid, so any
// later record of its subagent closes it, and no main act does.
func TestWaitSubagentDialogNoTuid(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	logRecs(t, d, coordSID, subRec("PreToolUse", "t0", "other", 80*time.Second), subRec("PermissionRequest", "", "one", 70*time.Second), mainRec("PostToolUse", 0))
	if l := subLook(t, d, 0); l.event != "DIALOG U.1 Bash" {
		t.Errorf("open past a main act: %+v", l)
	}
	logRecs(t, d, coordSID, subRec("PreToolUse", "t2", "two", 0))
	if l := subLook(t, d, 0); l.event != "" {
		t.Errorf("closed by its subagent's next record: %+v", l)
	}
}

// W.3: while a Stop is held for a background task its subagent's request is
// DIALOG, once; the Stop is still read: the hold has no cap, and a GREEN
// that arrives is cleared once the request has closed.
func TestWaitSubagentDialogHeldStop(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	ask := []string{subRec("PreToolUse", "t1", "one", 70*time.Second), subRec("PermissionRequest", "", "one", 65*time.Second)}
	logRecs(t, d, coordSID, append([]string{stopRecAt(138, 2*time.Minute), gateSaw(t, d, "U.1", "Waiting.")}, ask...)...)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != subDialog || u1Line(t, d)[9] != "0" {
		t.Fatalf("DIALOG under the hold, its cursor kept at the Stop: %d %q %q", code, out, u1Line(t, d))
	}
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("the rescan prints no DIALOG twice: %d %q", code, out)
	}
	if l := subLook(t, d, 5*time.Hour); strings.HasPrefix(l.event, "IDLE") {
		t.Errorf("the hold has no cap: %+v", l)
	}
	logRecs(t, d, coordSID, subRec("PostToolUse", "t1", "one", 0), mainRec("UserPromptSubmit", 0), stopRec(138), gateSaw(t, d, "U.1", greenYAML))
	if code, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "OK exit U.1 ended=t-u-1\n") {
		t.Errorf("a GREEN that arrives is cleared: %d %q", code, out)
	}
}

// W.3: a clean GREEN's clear beside an open request. The DIALOG wins while
// the Stop shows a background task: the clear's end types /exit and Enter
// into the pane, which would answer the dialog unread, since herdr refuses a
// prompt only to a pane it reads blocked and reads this one working. It wins
// from the request's first second, and the clear comes once it closes. With no
// background task at the Stop no subagent runs, so the request before it has
// no dialog and the clear wins.
func TestWaitSubagentDialogGreen(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	for name, after := range map[string]bool{"the Stop first": true, "the request first": false} {
		resetU1(t, d)
		ask := []string{subRec("PreToolUse", "t1", "one", 0), subRec("PermissionRequest", "", "one", 0)}
		recs := []string{stopRec(138), gateSaw(t, d, "U.1", greenYAML)}
		if after {
			recs = append(recs, ask...)
		} else {
			recs = append(ask, recs...)
		}
		logRecs(t, d, coordSID, recs...)
		if l := subLook(t, d, 0); l.clear || l.event != "" {
			t.Errorf("%s: a young request puts the clear off: %+v", name, l)
		}
		if l := subLook(t, d, 61*time.Second); l.clear || l.event != "DIALOG U.1 Bash" {
			t.Errorf("%s: the DIALOG wins: %+v", name, l)
		}
		logRecs(t, d, coordSID, subRec("PostToolUse", "t1", "one", 0))
		if l := subLook(t, d, 61*time.Second); !l.clear {
			t.Errorf("%s: cleared once it closes: %+v", name, l)
		}
	}
	resetU1(t, d)
	logRecs(t, d, coordSID, subRec("PreToolUse", "t1", "one", 0), subRec("PermissionRequest", "", "one", 0), stopRec(2), gateSaw(t, d, "U.1", greenYAML))
	if l := subLook(t, d, 61*time.Second); !l.clear {
		t.Errorf("no background task at the Stop: the clear wins: %+v", l)
	}
}

// W.3: a reported subagent DIALOG stands while its request is open, whatever
// herdr reads, and comes again at most once per bgWake, past a re-armed wait
// and a main act; its record closes it with no main act. The event the line
// holds meanwhile stays reported.
func TestWaitSubagentDialogStands(t *testing.T) {
	d, s := waitFix(t)
	mark := filepath.Join(d, "work", "scratch", "event-U.1-ask.md")
	age := func(a time.Duration) { x := time.Now().Add(-a); os.Chtimes(mark, x, x) }
	for _, st := range []string{"working", "blocked"} {
		resetU1(t, d)
		os.Remove(mark)
		write(t, filepath.Join(s, "status-t-u-1"), st, 0o644)
		logRecs(t, d, coordSID, subRec("PreToolUse", "t1", "one", 3*time.Minute), subRec("PermissionRequest", "", "one", 2*time.Minute))
		if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != subDialog {
			t.Fatalf("%s: first: %d %q", st, code, out)
		}
		if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
			t.Errorf("%s: again inside bgWake: %d %q", st, code, out)
		}
		age(bgWake + time.Second)
		logRecs(t, d, coordSID, mainRec("PostToolUse", 0))
		if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != subDialog {
			t.Errorf("%s: again past bgWake and a main act: %d %q", st, code, out)
		}
		if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
			t.Errorf("%s: the print restarts the clock: %d %q", st, code, out)
		}
		age(bgWake + time.Second)
		logRecs(t, d, coordSID, subRec("PostToolUse", "t1", "one", 0))
		if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
			t.Errorf("%s: closed by its own record alone: %d %q", st, code, out)
		}
	}
	// A DIALOG beside a standing VERDICT takes neither its phase nor its text.
	resetU1(t, d)
	os.Remove(mark)
	write(t, filepath.Join(s, "status-t-u-1"), "idle", 0o644)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", "verdict: LOCAL FIX\nnext: y"))
	_, verdict := waitCall(t, d, "--timeout", "0")
	logRecs(t, d, coordSID, subRec("PreToolUse", "t1", "one", 3*time.Minute), subRec("PermissionRequest", "", "one", 2*time.Minute))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != subDialog {
		t.Errorf("beside a VERDICT: %d %q", code, out)
	}
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine || !strings.HasPrefix(verdict, "VERDICT U.1 ") {
		t.Errorf("V98: the VERDICT told once: %d %q", code, out)
	}
}

// W.3: another session's mark (the unit respawned) hides no request, nor does
// a standing one hide a second, which is DIALOG at once as any.
func TestWaitSubagentDialogMark(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	write(t, filepath.Join(d, "work", "scratch", "event-U.1-ask.md"), "00000000-0000-4000-8000-000000000000 999999\n", 0o644)
	logRecs(t, d, coordSID, subRec("PreToolUse", "t1", "one", 3*time.Minute), subRec("PermissionRequest", "", "one", 2*time.Minute), mainRec("PostToolUse", 0))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != subDialog {
		t.Errorf("another session's mark: %d %q", code, out)
	}
	logRecs(t, d, coordSID, strings.ReplaceAll(subRec("PermissionRequest", "", "two", 61*time.Second), `"Bash"`, `"Write"`))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "DIALOG U.1 Write: ") {
		t.Errorf("a second request beside the standing one: %d %q", code, out)
	}
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("both reported: %d %q", code, out)
	}
}

// W.3: herdr's blocked is explained by an open subagent request, so F47 (a
// dialog that logs none) reports no second DIALOG for it.
func TestWaitSubagentDialogNoF47(t *testing.T) {
	d, s := waitFix(t)
	logRecs(t, d, coordSID, subRec("PreToolUse", "t1", "one", 70*time.Second), subRec("PermissionRequest", "", "one", 61*time.Second), mainRec("PostToolUse", 0))
	fi, _ := os.Stat(logPath(&env{getenv: os.Getenv}, filepath.Base(d), coordSID))
	setUnitLine(d, "U.1", fmt.Sprintf("U.1 t-u-1 w1:p3 %s %s %s blk:%s 0 work/scratch/baseline-U.1.txt %d",
		coordSID, filepath.Base(d), time.Now().UTC().Format("2006-01-02T15:04:05Z"), time.Now().Add(-61*time.Second).UTC().Format(time.RFC3339), fi.Size()))
	write(t, filepath.Join(s, "status-t-u-1"), "blocked", 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != subDialog {
		t.Errorf("the request's own DIALOG: %d %q", code, out)
	}
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("and no herdr one: %d %q", code, out)
	}
}

// A unit whose turn ended beside its own background task, still running
// long past any cap (a later record of the session still lists it, and no
// act shows the task woke the unit), is waiting on its own work: no IDLE.
func TestWaitIdleBesideLiveTask(t *testing.T) {
	d, _ := waitFix(t)
	late := 5 * time.Hour
	logRecs(t, d, coordSID,
		stopRecAt(1250, late),
		gateSaw(t, d, "U.1", "Sweep running in the background; I'll report when it lands."),
		`{"kind":"event","event":"Notification","f":{"notification_type":"idle_prompt"},"t":"`+ts(late-time.Minute)+`"}`,
		`{"kind":"event","event":"SubagentStop","aid":"ab6f","n":{"background_tasks":1250},"t":"`+ts(time.Minute)+`"}`)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Fatalf("a turn ended beside its own live task is no IDLE: %d %q", code, out)
	}
}

// F8 (ship S.2): a unit's Bash call ran past its timeout (a cat waiting on
// stdin), Claude Code moved it to the background, and the unit ended its turn
// on it. It is no hold: the turn's end is an IDLE at once, naming the task
// and its command. The same command the unit asked to run in the background
// is still held.
func TestWaitMovedTaskTold(t *testing.T) {
	cmd := "python3 - <<'E'\nprint(1)\nE\ncat >> /dev/null; taco commit -m 'C.1: x' a.py"
	for _, asked := range []bool{false, true} {
		d, s := waitFix(t)
		write(t, filepath.Join(s, "status-t-u-1"), "idle", 0o644)
		hook := func(ev string, kv map[string]any) {
			kv["session_id"], kv["hook_event_name"] = coordSID, ev
			b, _ := json.Marshal(kv)
			logHook(t, "log", d, string(b), map[string]string{"XDG_STATE_HOME": os.Getenv("XDG_STATE_HOME"), "HOME": os.Getenv("HOME")})
		}
		hook("PreToolUse", bash(cmd, "toolu_1", asked))
		// as Claude Code gives it: a timeout's move, or a background run's start
		hook("PostToolUse", with(bash(cmd, "toolu_1", asked), "tool_response", map[string]any{"stdout": "", "stderr": "", "interrupted": false,
			"backgroundTaskId": "b39mexm68", "timedOutAfterMs": 120000}))
		hook("Stop", map[string]any{"stop_hook_active": false, "background_tasks": []any{
			map[string]any{"id": "b39mexm68", "type": "shell", "status": "running", "description": "commit", "command": cmd}}})
		logRecs(t, d, coordSID, gateSaw(t, d, "U.1", "Waiting for the commit command to finish."))
		code, out := waitCall(t, d, "--timeout", "0")
		if asked {
			if code != exitOK || out != timeoutLine {
				t.Errorf("a task the unit asked to run in the background still holds its turn's end: %d %q", code, out)
			}
			continue
		}
		if want := "IDLE U.1 ended its turn on b39mexm68 (python3 - <<'E'"; code != exitOK || !strings.HasPrefix(out, want) {
			t.Errorf("a command its timeout moved to the background hides its unit: %d %q, want %q…", code, out, want)
		}
	}
}

// A unit's VERDICT (a YAML that is not a plain GREEN) is the turn's
// deliberate end: a leftover background task beside its Stop does not hold it.
func TestWaitVerdictNotHeld(t *testing.T) {
	d, _ := waitFix(t)
	logRecs(t, d, coordSID, stopRec(150), gateSaw(t, d, "U.1", "verdict: LOCAL FIX\nnext: y"))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "VERDICT U.1 LOCAL FIX") {
		t.Fatalf("a VERDICT beside a background task comes at once: %d %q", code, out)
	}
}

// A unit with no commit for hours whose log was last written 27 min ago is
// not stalled: the log's last record is the stall clock.
func TestWaitLoggedActNotStuck(t *testing.T) {
	d, _ := waitFix(t)
	u := u1Line(t, d)
	now := time.Now().Add(5 * time.Hour) // start and last commit > 3 h old
	if !stalled(&env{getenv: os.Getenv}, d, u, now) {
		t.Fatal("control: no log, an old commit: stalled")
	}
	logRecs(t, d, coordSID, `{"kind":"event","event":"PreToolUse","tool":"Bash","t":"`+now.Add(-27*time.Minute).UTC().Format(time.RFC3339Nano)+`"}`)
	if stalled(&env{getenv: os.Getenv}, d, u, now) {
		t.Fatal("a logged tool call 27 min ago is no stall")
	}
}

// The failure streak counts per agent: one failed Read in each of ten
// subagents is no stuck unit; ten in one agent are, and that agent's own
// success resets its streak while another's does not.
func TestWaitStreakPerAgent(t *testing.T) {
	d, _ := waitFix(t)
	fail := func(aid string) string {
		return fmt.Sprintf(`{"kind":"event","hook":"log","event":"PostToolUseFailure","aid":"%s","tool":"Read","t":"%s"}`, aid, ts(0))
	}
	var recs []string
	for i := range 10 {
		recs = append(recs, fail(fmt.Sprintf("a%d", i)))
	}
	logRecs(t, d, coordSID, recs...)
	if _, out := waitCall(t, d, "--timeout", "0"); strings.HasPrefix(out, "STUCK") {
		t.Fatalf("one failed Read in each of ten subagents is no stuck unit: %q", out)
	}
	resetU1(t, d)
	recs = nil
	for i := range 10 {
		recs = append(recs, fail("a1"))
		if i == 4 {
			recs = append(recs, `{"kind":"event","event":"PostToolUse","aid":"a2","t":"`+ts(0)+`"}`)
		}
	}
	logRecs(t, d, coordSID, recs...)
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.HasPrefix(out, "STUCK U.1 10 failed tool calls running") {
		t.Fatalf("ten failures in one agent, another's success between: %q", out)
	}
	resetU1(t, d)
	recs = recs[:0]
	for i := range 10 {
		recs = append(recs, fail("a1"))
		if i == 4 {
			recs = append(recs, `{"kind":"event","event":"PostToolUse","aid":"a1","t":"`+ts(0)+`"}`)
		}
	}
	logRecs(t, d, coordSID, recs...)
	if _, out := waitCall(t, d, "--timeout", "0"); strings.HasPrefix(out, "STUCK") {
		t.Fatalf("the agent's own success resets its streak: %q", out)
	}
}

// replayCut is testdata/replay/<name>'s records up to the first that matches
// until (all of them with none).
func replayCut(t *testing.T, name, until string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "replay", name))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, ln := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if until != "" && strings.Contains(ln, until) {
			break
		}
		out = append(out, ln)
	}
	return out
}

// Replays: a unit's turn that ended beside its own background task (a
// Monitor, a probe, a sweep), read hours later with the task still standing
// (no prompt has woken the session yet), gives no event; and ten subagents'
// one failed Read each give no STUCK.
func TestWaitReplayLiveTaskAndStreak(t *testing.T) {
	d, _ := waitFix(t)
	for _, c := range []string{"V30-a.jsonl", "V30-b.jsonl", "V161.jsonl"} {
		resetU1(t, d)
		logRecs(t, d, coordSID, replayCut(t, c, `"event":"UserPromptSubmit"`)...)
		if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
			t.Errorf("%s: beside its live task, no event: %d %q", c, code, out)
		}
	}
	resetU1(t, d)
	logRecs(t, d, coordSID, replayCut(t, "V145-b.jsonl", "")...)
	if _, out := waitCall(t, d, "--timeout", "0"); strings.HasPrefix(out, "STUCK") {
		t.Errorf("V145-b.jsonl: ten subagents failing once each: %q", out)
	}
}

// permitRec is permit's record on a request of agent aid for Bash cmd.
func permitRec(aid, decision, cmd string, ago time.Duration) string {
	return fmt.Sprintf(`{"kind":"hook","hook":"permit","event":"PermissionRequest","aid":"%s","tool":"Bash","decision":"%s","req":"%s","t":"%s"}`, aid, decision, cmd, ts(ago))
}

// A permission request permit did not answer is a dialog on screen at once
// (the client draws it while the hooks run), a main session's and a
// subagent's alike, naming what it asks; one permit allowed is none.
func TestWaitDialogAtOnce(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "blocked", 0o644)
	logRecs(t, d, coordSID, `{"kind":"event","event":"PermissionRequest","tool":"Bash","text":"npm ci","n":{"tool_input":6},"t":"`+ts(5*time.Second)+`"}`)
	if l := subLook(t, d, 0); l.event != "DIALOG U.1 Bash" || l.text != "npm ci" {
		t.Errorf("a main request 5 s old: %q %q, want DIALOG U.1 Bash naming npm ci", l.event, l.text)
	}
	logRecs(t, d, coordSID, permitRec("", "pass", "npm ci", 5*time.Second))
	if l := subLook(t, d, 0); l.event != "DIALOG U.1 Bash" {
		t.Errorf("a main request permit passed: %q", l.event)
	}
	resetU1(t, d)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	logRecs(t, d, coordSID, subRec("PreToolUse", "t1", "one", 5*time.Second), subRec("PermissionRequest", "", "one", 5*time.Second))
	if l := subLook(t, d, 0); l.event != "DIALOG U.1 Bash" || l.text != "one" {
		t.Errorf("a subagent's request 5 s old, pane working: %q %q, want DIALOG U.1 Bash naming one", l.event, l.text)
	}
	// permit's allow, before or after the log's record: no dialog.
	resetU1(t, d)
	logRecs(t, d, coordSID, permitRec("", "allow", "npm ci", 5*time.Second),
		`{"kind":"event","event":"PermissionRequest","tool":"Bash","text":"npm ci","n":{"tool_input":6},"t":"`+ts(5*time.Second)+`"}`)
	if l := subLook(t, d, time.Hour); l.event != "" {
		t.Errorf("a main request permit allowed: %q", l.event)
	}
	resetU1(t, d)
	logRecs(t, d, coordSID, subRec("PreToolUse", "t1", "one", 5*time.Second), subRec("PermissionRequest", "", "one", 5*time.Second),
		permitRec("a1", "allow", "one", 5*time.Second))
	if l := subLook(t, d, time.Hour); l.event != "" {
		t.Errorf("a subagent's request permit allowed: %q", l.event)
	}
	// an allow for another request of the same tool answers not this one
	resetU1(t, d)
	logRecs(t, d, coordSID, subRec("PreToolUse", "t1", "one", 5*time.Second), subRec("PermissionRequest", "", "one", 5*time.Second),
		permitRec("a1", "allow", "two", 5*time.Second))
	if l := subLook(t, d, 0); l.event != "DIALOG U.1 Bash" {
		t.Errorf("another request's allow: %q", l.event)
	}
	// the moment of the request itself: permit's record may not be written yet
	resetU1(t, d)
	logRecs(t, d, coordSID, `{"kind":"event","event":"PermissionRequest","tool":"Bash","text":"npm ci","t":"`+ts(0)+`"}`)
	if l := subLook(t, d, 0); l.event != "" {
		t.Errorf("a request this instant: %q", l.event)
	}
}

// The DIALOG names what is asked: the logged command or path, printed below
// its line; a DIALOG from herdr's state alone says it read the screen.
func TestWaitDialogNamesWhatItAsks(t *testing.T) {
	d, s := waitFix(t)
	logRecs(t, d, coordSID, `{"kind":"event","event":"PermissionRequest","tool":"Bash","text":"env -C ../capture npm ci","n":{"tool_input":24},"t":"`+ts(61*time.Second)+`"}`)
	code, out := waitCall(t, d, "--timeout", "0")
	if code != exitOK || !strings.HasPrefix(out, "DIALOG U.1 Bash") {
		t.Fatalf("no DIALOG: %d %q", code, out)
	}
	if !strings.Contains(out, "env -C ../capture npm ci") {
		t.Errorf("the DIALOG does not carry the logged command: %q", out)
	}
	resetU1(t, d)
	logRecs(t, d, coordSID, `{"kind":"event","event":"PermissionRequest","tool":"Write","text":"/x/out.txt","t":"`+ts(61*time.Second)+`"}`)
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.HasPrefix(out, "DIALOG U.1 Write") || !strings.Contains(out, "\n/x/out.txt\n") {
		t.Errorf("the DIALOG does not carry the logged path: %q", out)
	}
	resetU1(t, d)
	os.Remove(logPath(&env{getenv: os.Getenv}, filepath.Base(d), coordSID))
	write(t, filepath.Join(s, "status-t-u-1"), "blocked", 0o644)
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.HasPrefix(out, "DIALOG U.1 herdr") || !strings.Contains(out, "screen") {
		t.Errorf("a DIALOG from herdr alone does not say it read the screen: %q", out)
	}
}

// An open dialog comes before IDLE: a held Stop past bgWake with a
// subagent's request open after it, and a StopFailure beside one.
func TestWaitDialogBeforeIdle(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	logRecs(t, d, coordSID, stopRecAt(138, 20*time.Minute), gateSaw(t, d, "U.1", "Waiting on the verifier."),
		subRec("PreToolUse", "t1", "one", 2*time.Minute), subRec("PermissionRequest", "", "one", 2*time.Minute))
	if l := subLook(t, d, 0); l.event != "DIALOG U.1 Bash" {
		t.Errorf("open subagent request beside a Stop older than bgWake: event %q, want %q", l.event, "DIALOG U.1 Bash")
	}
	resetU1(t, d)
	logRecs(t, d, coordSID, subRec("PreToolUse", "t1", "one", 2*time.Minute), subRec("PermissionRequest", "", "one", 2*time.Minute),
		`{"kind":"event","event":"StopFailure","f":{"error":"server_error"},"t":"`+ts(time.Minute)+`"}`)
	if l := subLook(t, d, 0); l.event != "DIALOG U.1 Bash" || l.cursor != 0 {
		t.Errorf("open subagent request beside a StopFailure: %+v, want DIALOG U.1 Bash, the StopFailure read again", l)
	}
}

// sum12 is a plan's key as the log keeps it.
func sum12(p string) string {
	s := sha256.Sum256([]byte(strings.TrimSpace(p)))
	return hex.EncodeToString(s[:6])
}

// PLAN names the plan file the dialog's request names, not the newest file
// in the plans folder, and says stale when the dialog's text is not the
// file's (a plan Write sent with ExitPlanMode in one batch).
func TestWaitPlanNamesTheDialogs(t *testing.T) {
	d, _ := waitFix(t)
	pd := filepath.Join(d, "work", "scratch", "plans")
	write(t, filepath.Join(pd, "old.md"), "Step: U.1\nold\n", 0o644)
	write(t, filepath.Join(pd, "new.md"), "Step: U.2\nnew\n", 0o644)
	future := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(pd, "new.md"), future, future)
	plan := func(file, text string) string {
		return `{"kind":"event","event":"PermissionRequest","tool":"ExitPlanMode","text":"` + filepath.Join(pd, file) + `","f":{"plan_sum":"` + sum12(text) + `"},"t":"` + ts(0) + `"}`
	}
	logRecs(t, d, coordSID, plan("old.md", "Step: U.1\nold"))
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.HasPrefix(out, "PLAN U.1 plan=work/scratch/plans/old.md redirects=0: review it") {
		t.Errorf("the dialog's plan file: %q", out)
	}
	resetU1(t, d)
	logRecs(t, d, coordSID, plan("new.md", "Step: U.1\nold"))
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.HasPrefix(out, "PLAN U.1 plan=work/scratch/plans/new.md stale redirects=0: ") || !strings.Contains(out, "ExitPlanMode again, alone") {
		t.Errorf("a dialog whose plan is not its file's: %q", out)
	}
}

// Replays: a main session's dialog reported at once, naming its command (the
// pane's blocked state is herdr's, set here); a subagent's request open
// beside a held Stop is DIALOG, not IDLE; three plan requests whose records
// name no plan file give a PLAN that names none, not the newest on disk.
func TestWaitReplayDialogs(t *testing.T) {
	d, s := waitFix(t)
	at := func(v string) time.Time { x, _ := time.Parse(time.RFC3339Nano, v); return x }
	read := func(now time.Time) look {
		return readUnit(&env{getenv: os.Getenv, stdout: &strings.Builder{}, cwd: d}, d, u1Line(t, d), now)
	}
	resetU1(t, d)
	write(t, filepath.Join(s, "status-t-u-1"), "blocked", 0o644)
	logRecs(t, d, coordSID, replayCut(t, "V92.jsonl", "")...)
	if l := read(at("2026-11-30T14:12:54.090Z")); l.event != "DIALOG U.1 Bash" || !strings.Contains(l.text, "git status --short") {
		t.Errorf("V92.jsonl, 5 s after the request: %q %q", l.event, l.text)
	}
	resetU1(t, d)
	logRecs(t, d, coordSID, replayCut(t, "V93.jsonl", "")...)
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.HasPrefix(out, "DIALOG U.1 Bash") || !strings.Contains(out, "capture git status --short") {
		t.Errorf("V93.jsonl: %q", out)
	}
	resetU1(t, d)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	logRecs(t, d, coordSID, replayCut(t, "V17.jsonl", "")...)
	if l := read(at("2026-11-30T14:04:16Z")); l.event != "DIALOG U.1 Bash" {
		t.Errorf("V17.jsonl at the wait's pass: %q", l.event)
	}
	resetU1(t, d)
	write(t, filepath.Join(d, "work", "scratch", "plans", "newest.md"), "Step: U.1\n", 0o644)
	logRecs(t, d, coordSID, replayCut(t, "V158.jsonl", "")...)
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.HasPrefix(out, "PLAN U.1 plan=- ") || strings.Contains(out, "newest.md") {
		t.Errorf("V158.jsonl: %q", out)
	}
}

// The log keeps what a call asks (a command, a path, the plan file) and the
// key of ExitPlanMode's plan.
func TestLogAsked(t *testing.T) {
	for in, want := range map[string]string{
		`{"tool_name":"Bash","tool_input":{"command":"ls"}}`:                            "ls",
		`{"tool_name":"Write","tool_input":{"file_path":"/a/b.txt","content":"x"}}`:     "/a/b.txt",
		`{"tool_name":"NotebookEdit","tool_input":{"notebook_path":"/a/n.ipynb"}}`:      "/a/n.ipynb",
		`{"tool_name":"ExitPlanMode","tool_input":{"plan":"p","planFilePath":"/p.md"}}`: "/p.md",
		`{"tool_name":"Grep","tool_input":{"pattern":"foo"}}`:                           "foo",
		`{"tool_name":"Task","tool_input":{"prompt":"x"}}`:                              "",
	} {
		var p map[string]any
		json.Unmarshal([]byte(in), &p)
		if got := (&hookInput{payload: p}).asked(); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
	if planSum("plan\n") != sum12("plan") {
		t.Error("planSum trims the plan's spaces")
	}
}

// A unit whose session ended and was resumed (the pane renumbered) logs
// SessionEnd, then SessionStart with source resume, and acts on; herdr has
// the agent working. It is not GONE.
func TestWaitResumedNotGone(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "live", "t-u-1"), "w1 w1:p9\n", 0o644) // the renumbered pane
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	logRecs(t, d, coordSID,
		`{"kind":"event","event":"SessionEnd","f":{"reason":"prompt_input_exit"},"t":"`+ts(0)+`"}`,
		`{"kind":"event","event":"SessionStart","f":{"source":"resume"},"t":"`+ts(0)+`"}`,
		`{"kind":"event","event":"UserPromptSubmit","t":"`+ts(0)+`"}`,
		`{"kind":"event","event":"PreToolUse","tool":"Bash","t":"`+ts(0)+`"}`)
	code, out := waitCall(t, d, "--timeout", "0")
	if strings.Contains(out, "GONE") {
		t.Fatalf("a resumed, working session is not GONE: %d %q", code, out)
	}
	// a SessionEnd with nothing after it is still GONE
	resetU1(t, d)
	logRecs(t, d, coordSID, `{"kind":"event","event":"SessionEnd","f":{"reason":"prompt_input_exit"},"t":"`+ts(0)+`"}`)
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.HasPrefix(out, "GONE U.1 ") {
		t.Errorf("an ended session: %q", out)
	}
}

// The unit resumed in another pane (herdr reads its agent on w1:p9, the line
// still names w1:p3). Its plain GREEN clears it: the end follows the live
// pane, so no EXIT prompts the unit with a pane error it cannot fix.
func TestWaitPaneRefreshed(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "live", "t-u-1"), "w1 w1:p9\n", 0o644)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", greenYAML))
	code, out := waitCall(t, d, "--timeout", "0")
	if !strings.Contains(out, "OK exit U.1 ended=t-u-1\n") || strings.Contains(out, "EXIT U.1") {
		t.Fatalf("the clear follows the agent's live pane: %d %q", code, out)
	}
}

// A unit that ended its turn on a VERDICT no wait has read yet: taco status
// names it from the log and the gate's saved YAML, not last=work, and asks
// for action.
func TestStatusReadsUnreadYAML(t *testing.T) {
	d, _ := waitFix(t)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", "verdict: PARENT REQUIRED\nblocked_on: x"))
	code, out, _ := call(t, d, "status")
	if code != exitFail || !strings.Contains(out, "last=VERDICT") || !strings.Contains(out, "\nVERDICT U.1 PARENT REQUIRED yaml=") {
		t.Fatalf("status reads the unread YAML: %d %q", code, out)
	}
	if ul := u1Line(t, d); ul[6] != "work" || ul[9] != "0" {
		t.Errorf("status moved the line: %q", ul)
	}
}

// The cuts of a unit known by its session: a resume after a SessionEnd, a
// pane that moved, an ended unit's line, and a status no wait has run before.
func TestWaitReplaySession(t *testing.T) {
	d, s := waitFix(t)
	// V35: the session ended, then resumed twice with herdr reading working
	resetU1(t, d)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	logRecs(t, d, coordSID, replayCut(t, "V35.jsonl", "")...)
	if _, out := waitCall(t, d, "--timeout", "0"); strings.Contains(out, "GONE") {
		t.Errorf("V35.jsonl: %q", out)
	}
	// V61: the unit's own records; herdr's last names the live pane
	resetU1(t, d)
	pane := ""
	for _, ln := range replayCut(t, "V61.jsonl", "") {
		var r struct {
			Sid string            `json:"sid"`
			F   map[string]string `json:"f"`
		}
		if json.Unmarshal([]byte(ln), &r); strings.HasSuffix(r.Sid, "0001") {
			logRecs(t, d, coordSID, ln)
			pane = r.F["pane"]
		}
	}
	write(t, filepath.Join(s, "live", "t-u-1"), "w1 "+pane+"\n", 0o644)
	write(t, filepath.Join(s, "status-t-u-1"), "idle", 0o644)
	logRecs(t, d, coordSID, stopRec(0), gateSaw(t, d, "U.1", greenYAML))
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "OK exit U.1 ended=t-u-1\n") || strings.Contains(out, "EXIT U.1") {
		t.Errorf("V61.jsonl (live pane %s): %q", pane, out)
	}
	// V135: the Stop and the gate's GREEN, no wait since
	d, _ = waitFix(t)
	logRecs(t, d, coordSID, replayCut(t, "V135.jsonl", "")...)
	write(t, scratchOf(d, "yaml", "U.1"), strings.Trim(strings.TrimPrefix(greenYAML, "```yaml"), "`\n")+"\n", 0o644)
	if code, out, _ := call(t, d, "status"); code != exitFail || !strings.Contains(out, "last=VERDICT") || strings.Contains(out, "last=work") {
		t.Errorf("V135.jsonl (testdata/replay/V135-status.txt was last=work, exit 0): %d %q", code, out)
	}
	// V10: the unit's last turn and SessionEnd; then the executive ends it
	d, _ = waitFix(t)
	logRecs(t, d, coordSID, replayCut(t, "V10.jsonl", "")...)
	if code, out, _ := call(t, d, "end", "t-u-1", "w1:p3"); code != exitOK {
		t.Fatalf("V10.jsonl end: %d %q", code, out)
	}
	if _, out := waitCall(t, d, "--timeout", "0"); strings.Contains(out, "GONE") {
		t.Errorf("V10.jsonl, after taco end: %q", out)
	}
}

// Regressions, each right before this run: a child unit's verdict read from
// the child's own log folder; exit's review check on a child's own log,
// failing before its verifier ran and passing after; a subagent's answered
// requests not printed again as DIALOG while the main session is held at its
// Stop beside a background task.
func TestWaitReplayRegressions(t *testing.T) {
	d, s := waitFix(t)
	e := &env{getenv: os.Getenv, stdout: &strings.Builder{}, cwd: d}
	at := func(v string) time.Time { x, _ := time.Parse(time.RFC3339Nano, v); return x }
	child := func(repo string) []string {
		u := u1Line(t, d)
		u[4] = repo
		return u
	}
	// V32: the unit's line names the child; its log is the child's
	u := child("child-d")
	p := logPath(e, "child-d", coordSID)
	os.MkdirAll(filepath.Dir(p), 0o755)
	write(t, p, strings.Join(replayCut(t, "V32.jsonl", ""), "\n")+"\n", 0o644)
	b, err := os.ReadFile(filepath.Join("testdata", "replay", "V32-yaml.md"))
	if err != nil {
		t.Fatal(err)
	}
	y, _ := readinessYAML(string(b))
	write(t, scratchOf(d, "yaml", "U.1"), y, 0o644)
	if l := readUnit(e, d, u, at("2026-12-01T18:54:40Z")); !strings.HasPrefix(l.event, "VERDICT U.1 GREEN") {
		t.Errorf("V32.jsonl, a child unit's verdict: %q", l.event)
	}
	// V74: no verifier at the first Stop; one ran by the last
	p = logPath(e, "child-b", coordSID)
	os.MkdirAll(filepath.Dir(p), 0o755)
	recs := replayCut(t, "V74.jsonl", "")
	write(t, p, strings.Join(recs[:3], "\n")+"\n", 0o644)
	if reviewerRan(e, "child-b", coordSID, "2026-12-02T03:00:00Z") {
		t.Error("V74.jsonl, its first Stop: a verifier ran")
	}
	write(t, p, strings.Join(recs, "\n")+"\n", 0o644)
	if !reviewerRan(e, "child-b", coordSID, "2026-12-02T03:00:00Z") {
		t.Error("V74.jsonl, its last Stop: no verifier ran")
	}
	// V124: at each of the three wakes v0.0.2 gave, no event
	resetU1(t, d)
	write(t, filepath.Join(s, "status-t-u-1"), "idle", 0o644)
	logRecs(t, d, coordSID, replayCut(t, "V124.jsonl", "")...)
	for _, w := range []string{"2026-11-30T14:05:52Z", "2026-11-30T14:06:59Z", "2026-11-30T14:07:17Z"} {
		if l := readUnit(e, d, u1Line(t, d), at(w)); l.event != "" {
			t.Errorf("V124.jsonl at %s: %q", w, l.event)
		}
	}
}

// V126: a merge-in unit (loops.md §3) is spawned while its branch lacks
// origin/main, and not once the pushed branch holds it: the wait records it
// with no session.
func TestNoMergeInWhenContained(t *testing.T) {
	d := coordFix(t, "")
	doc := "# wait\nCommit prefix: `T <unit>: …`\n\n### Phase 1 — build\n\n" +
		"#### U.1 Probe\nTier: common\nWrites: src/\nDone: y\n- [x] `evidence:` abc1234\n\n" +
		"#### M.1 Merge origin/main into each branch the loop changed (review point)\nTier: common · Entry: U.1 ticked.\nWrites: this doc\nDone: origin/main's tip is in each pushed branch.\n- [ ] `evidence:`\n\n" +
		"## 9. Step log\n\n- 2026-01-01 · architect · drafted\n"
	write(t, filepath.Join(d, "work", "plans", "coord.md"), doc, 0o644)
	gitT(t, d, "commit", "-q", "-m", "T U.1: doc", "--", "work/plans/coord.md")
	gitT(t, d, "push", "-q", "origin", "main")
	gitT(t, d, "checkout", "-q", "-b", "run/x")
	gitT(t, d, "push", "-q", "-u", "origin", "run/x")
	s := stubHerdr(t)
	old := waitPoll
	waitPoll = 10 * time.Millisecond
	t.Cleanup(func() { waitPoll = old })
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	hdr := "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/coord.md\n"
	write(t, inv, hdr, 0o644)
	// The refusal: origin/main holds a commit the branch lacks: spawned.
	// F54: origin/main's short sha all digits, which record's evidence
	// reading drops as a number unless the wait cites the full sha.
	gitT(t, d, "commit", "-q", "--allow-empty", "-m", "T U.2: on main")
	for i := 0; strings.ContainsAny(gitOut(d, "rev-parse", "--short", "HEAD"), "abcdef"); i++ {
		gitT(t, d, "commit", "-q", "--amend", "--allow-empty", "-m", fmt.Sprintf("T U.2: on main %d", i))
	}
	gitT(t, d, "push", "-q", "origin", "HEAD:main")
	gitT(t, d, "reset", "-q", "--hard", "origin/run/x")
	if _, out, _ := call(t, d, "wait", "--timeout", "0"); !strings.HasPrefix(out, "OK spawn t-x-m-1 ") {
		t.Fatalf("a branch lacking origin/main: the merge-in unit is spawned: %q", out)
	}
	os.Remove(filepath.Join(s, "live", "t-x-m-1"))
	write(t, inv, hdr, 0o644)
	// The branch holds origin/main: no session, the unit recorded.
	gitT(t, d, "merge", "-q", "--ff-only", "origin/main")
	gitT(t, d, "push", "-q", "origin", "run/x")
	os.Remove(filepath.Join(s, "start.args"))
	_, out, _ := call(t, d, "wait", "--timeout", "0")
	if strings.Contains(out, "OK spawn") || exists(filepath.Join(s, "start.args")) || !strings.HasPrefix(out, "OK record M.1 ") {
		t.Errorf("V126: a branch already holding origin/main: %q", out)
	}
	if b := gitOut(d, "show", "origin/run/x:work/plans/coord.md"); !strings.Contains(b, "- [x] `evidence:` "+gitOut(d, "rev-parse", "--short", "origin/main")) || !strings.Contains(b, "nothing to merge") {
		t.Errorf("V126: M.1 ticked and its done line pushed: %q", b)
	}
}

// V63 (coord F100): a unit's usage hold that has passed needs no act from
// the executive: the wait goes on, an OK line and no RESUMED.
func TestWaitResumedNoWake(t *testing.T) {
	d, _ := waitFix(t)
	u := u1Line(t, d)
	u[6] = "hold:" + time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	setUnitLine(d, "U.1", strings.Join(u, " "))
	code, out := waitCall(t, d, "--timeout", "0")
	if strings.Contains(out, "RESUMED") || !strings.HasPrefix(out, "OK resumed U.1 reset=") {
		t.Fatalf("a passed hold is no wake: %d %q", code, out)
	}
}

// V164: TIMEOUT is the wait's normal end (nothing needed a session): it
// exits 0, so Claude Code does not report the background task as failed.
func TestWaitTimeoutExitsZero(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); out != timeoutLine || code != exitOK {
		t.Fatalf("TIMEOUT is a normal end, exit 0: %d %q", code, out)
	}
}

// V8 (public F79): the old executive, usage-held while it watches the new
// one's start, holds its --wake through a failed start's restore (the old
// header back, its sid driving again) and is prompted RESUMED at the reset.
func TestWakeSurvivesFailedHandoffRestore(t *testing.T) {
	d, s := opened(t, phaseDoc(30, 3, ""))
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	was := readFileT(t, inv) // the header restore() writes back
	handOff(t, d, s)
	asOld(t)
	transcript(t, oldSID, "You've hit your limit")
	logRecs(t, d, oldSID, `{"kind":"event","event":"StopFailure","f":{"error":"rate_limit"},"t":"`+ts(0)+`"}`)
	type res struct {
		code int
		out  string
	}
	done := make(chan res, 1)
	go func() {
		var o, e strings.Builder
		c := cmdWait(&env{strings.NewReader(""), &o, &e, d, os.Getenv}, []string{"--wake"})
		done <- res{c, o.String()}
	}()
	time.Sleep(300 * time.Millisecond)
	editInv(d, func(string) (string, bool) { return was, true }) // the failed start's restore()
	select {
	case r := <-done:
		t.Fatalf("the wake ended on the restore, %d %q, though %s drives again and is usage-held: nothing wakes it", r.code, r.out, hdr(d, "name"))
	case <-time.After(800 * time.Millisecond):
	}
	clock := wallClock
	wallClock = func() time.Time { return time.Now().Add(2 * time.Hour).Round(0) }
	defer func() { wallClock = clock }()
	select {
	case r := <-done:
		if !strings.HasPrefix(r.out, "RESUMED t-executive-r0 ") {
			t.Errorf("at the reset: %d %q", r.code, r.out)
		}
	case <-time.After(5 * time.Second):
		t.Error("no RESUMED at the reset")
	}
}

// V55: B.O4's GREEN (testdata/replay/V55-yaml.md) whose unassessed: names
// later-owned work, deferred and blockers empty, is a plain GREEN's clear,
// the entry carried into the done line. The cut's placeholder commit
// 0000000 stands in for the fixture's board run, so record has its id.
// The refusal: a GREEN with a deferred: entry stays the VERDICT.
func TestReplayV55UnassessedClears(t *testing.T) {
	d, _ := waitFix(t)
	b, err := os.ReadFile(filepath.Join("testdata", "replay", "V55-yaml.md"))
	if err != nil {
		t.Fatal(err)
	}
	y := strings.ReplaceAll(string(b), "0000000", "run=20261124T172110Z-1-146f4d484289")
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", strings.Replace(y, "deferred: none", "deferred: the parser's error path", 1)))
	if code, out := waitCall(t, d, "--timeout", "0"); !strings.HasPrefix(out, "VERDICT U.1 GREEN ") {
		t.Fatalf("a GREEN's deferred: stays judged: %d %q", code, out)
	}
	resetU1(t, d)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", y))
	code, out := waitCall(t, d, "--timeout", "0")
	if !strings.Contains(out, "OK exit U.1 ended=t-u-1\n") || !strings.Contains(out, "OK record U.1 commit=") || strings.Contains(out, "VERDICT") {
		t.Fatalf("V55-yaml.md: the plain GREEN's clear: %d %q", code, out)
	}
	if doc := readFileT(t, filepath.Join(d, hdr(d, "doc"))); !strings.Contains(doc, `; unassessed: a behaviour owned by B.O4's later units`) {
		t.Errorf("the done line carries unassessed:: %s", doc)
	}
}

// A7, V102: a pin moved under a live wait reaches it at a pass boundary: it
// execs the pinned build with its own arguments, no wake; a build not in the
// store ends it with an OK line, exit 0, for the stop gate's re-arm.
func TestWaitFollowsPinMove(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "working", 0o644)
	store := filepath.Join(t.TempDir(), "taco")
	t.Setenv("XDG_DATA_HOME", filepath.Dir(store))
	var ran []string
	old := execPin
	execPin = func(bin string, argv, _ []string) error { ran = append([]string{bin}, argv[1:]...); return syscall.ENOEXEC }
	t.Cleanup(func() { execPin = old })
	movePin := func() {
		time.Sleep(100 * time.Millisecond)
		o := readObj(filepath.Join(d, projectJSON))
		o["taco"] = pin
		b, _ := json.Marshal(o)
		(&inst{target: d}).put(projectJSON, b) // as taco update writes it (ship F2)
	}
	go movePin()
	code, out := waitCall(t, d, "--timeout", "5")
	if code != exitOK || out != "OK pin - -> "+pin+": not installed: taco install "+pin+", then run taco wait again\n" {
		t.Fatalf("a move to a build not installed: %d %q", code, out)
	}
	if ran != nil {
		t.Fatalf("exec'd a build not in the store: %q", ran)
	}
	fakeStore(t, store)
	o := readObj(filepath.Join(d, projectJSON))
	delete(o, "taco")
	b, _ := json.Marshal(o)
	write(t, filepath.Join(d, projectJSON), string(b), 0o644)
	go movePin()
	code, out = waitCall(t, d, "--timeout", "5")
	if bin := filepath.Join(store, pin, "taco"); len(ran) == 0 || ran[0] != bin || !strings.HasPrefix(out, "OK pin - -> "+pin+": the wait goes on in the pinned build\n") {
		t.Fatalf("a move to an installed build is no hand-over: %d %q ran %q", code, out, ran)
	}
}

// Q1, D6, D7: LONG once per crossing of long_unit's lines, from the tokens
// record's ctx or, mid-turn, the transcript's last usage; long_unit 0 off;
// new_unit_default switches the act texts' clause.
func TestWaitLong(t *testing.T) {
	d, st := waitFix(t)
	write(t, filepath.Join(st, "status-t-u-1"), "working", 0o644)
	conf := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", conf)
	key := func(lu, nu string) {
		setJSON(t, d, projectJSON, "long_unit", lu)
		setJSON(t, d, projectJSON, "new_unit_default", nu)
	}
	tok := func(ctx int) string {
		return fmt.Sprintf(`{"kind":"tokens","f":{"file":"main","ctx":%d},"t":"%s"}`, ctx, ts(0))
	}
	act := "a warning, never a stop: your call by units.md §4, with the plan open, since a long unit was most often planned too large or grew: hand the rest to a fresh session (herdr agent prompt t-u-1 \"commit, and write where you stand\", then taco end t-u-1 w1:p3, then taco spawn U.1), split the remaining work into new units in the doc, or let it run; the call is a step-log line"
	resetU1(t, d)
	key(`{"ctx": 1000}`, "")
	logRecs(t, d, coordSID, tok(500))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("under the line: %d %q", code, out)
	}
	logRecs(t, d, coordSID, tok(1500))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != "LONG U.1 ctx=1500 age=0s: "+act+newUnitClause+"; then taco wait\n" {
		t.Errorf("the ctx line crossed: %d %q", code, out)
	}
	if l := u1Line(t, d); l[6] != "work" {
		t.Errorf("LONG is no stop: the phase stays work: %q", l)
	}
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("once per crossing: %d %q", code, out)
	}
	// the hours line, crossed later, is its own crossing; the clause is off
	key(`{"ctx": 1000, "hours": 1}`, "false")
	l := u1Line(t, d)
	l[5] = time.Now().Add(-2 * time.Hour).UTC().Format("2006-01-02T15:04:05Z")
	setUnitLine(d, "U.1", strings.Join(l, " "))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != "LONG U.1 ctx=1500 age=2h0m0s: "+act+"; then taco wait\n" {
		t.Errorf("the hours line crossed, the clause off: %d %q", code, out)
	}
	// D7: a long single turn logs no tokens record until its Stop: the
	// transcript's last usage is read
	resetU1(t, d)
	os.Remove(filepath.Join(d, "work", "scratch", "event-U.1-long.md"))
	key(`{"ctx": 1000}`, "")
	logRecs(t, d, coordSID, tok(500), `{"kind":"event","event":"UserPromptSubmit","t":"`+ts(0)+`"}`)
	write(t, filepath.Join(conf, "projects", "p", coordSID+".jsonl"),
		`{"type":"assistant","message":{"usage":{"input_tokens":1,"cache_creation_input_tokens":10,"cache_read_input_tokens":100}}}`+"\n"+
			`{"type":"assistant","message":{"usage":{"input_tokens":2,"cache_creation_input_tokens":200,"cache_read_input_tokens":2000}}}`+"\n", 0o644)
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "LONG U.1 ctx=2202 age=") {
		t.Errorf("mid-turn, the transcript's last usage: %d %q", code, out)
	}
	// long_unit 0: no LONG
	resetU1(t, d)
	os.Remove(filepath.Join(d, "work", "scratch", "event-U.1-long.md"))
	key("0", "")
	logRecs(t, d, coordSID, tok(900000))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("long_unit 0: %d %q", code, out)
	}
	// absent: A5's 200000
	key("", "")
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "LONG U.1 ctx=900000 ") {
		t.Errorf("long_unit absent: %d %q", code, out)
	}
	// the stall view: commits since its start, its last act's age
	if _, out, _ := call(t, d, "status"); !regexp.MustCompile(` last=work commits=[1-9]\d* act=0s\n`).MatchString(out) {
		t.Errorf("status: %q", out)
	}
}
