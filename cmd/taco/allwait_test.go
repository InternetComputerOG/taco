package main

import (
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const allwaitAct = ": tell the developer once, in one line, what each loop waits for (each is answered in its own pane), then taco wait: it reports the loop that moves"

// C.1: a replay of a conductor's ALLWAIT stall (2026-12-01, its names and
// paths replaced). Three loops idle on the developer; the conductor stopped
// on ALLWAIT's act with no wait; the developer answered one loop in its own
// pane, it opened its pull request, and nobody merged it. Red at v0.0.2
// (bfb62db), whose act is `taco stop needs-human`.
func TestAllwaitReplay(t *testing.T) {
	base, s := loopFixture(t, `{"build_order":"work/build-order.md"}`, "# Build order\n\n## Runs\n\n| run | prefix | brief | doc | status |\n|---|---|---|---|---|\n| r1 | R | Brief: r1 | — | running |\n| r2 | R | Brief: r2 | — | running |\n| r3 | R | Brief: r3 | — | running |\n", "par")
	par := filepath.Join(base, "par")
	old := waitPoll
	waitPoll = 10 * time.Millisecond
	defer func() { waitPoll = old }()
	doc := filepath.Join(par, "work", "plans", "w.md")
	ticked := strings.ReplaceAll(waitDoc, "- [ ]", "- [x]")
	write(t, doc, ticked, 0o644)
	inv := "# executive t-executive-r2 x started=- progress=- cleared=0 refresh=1 handoff=- doc=work/plans/w.md\n"
	var says []string
	for _, r := range []string{"r1", "r2", "r3"} {
		wt := filepath.Join(base, "t-"+r, "par")
		gitT(t, par, "worktree", "add", "-q", "-b", "run/"+r, wt)
		write(t, filepath.Join(wt, "work", "scratch", "executive.md"), "# executive t-"+r+"-executive-r0 x started=- progress=- handoff=-\n", 0o644)
		write(t, filepath.Join(wt, "work", "plans", r+"-implementation.md"), "signed-off: 2026-12-01\n", 0o644)
		live(t, s, "t-"+r+"-executive-r0", "wL wL:p"+r[1:])
		inv += "loop " + r + " wL " + filepath.Join(base, "t-"+r) + " - -\n"
		says = append(says, r+" t-"+r+"-executive-r0 question-or-stop")
	}
	write(t, filepath.Join(par, "work", "scratch", "executive.md"), inv, 0o644)
	wait := func(what string, wantCode int, want string) {
		t.Helper()
		if code, out, e := call(t, par, "wait", "--timeout", "0"); code != wantCode || out != want {
			t.Errorf("%s: code %d, out %q, err %q", what, code, out, e)
		}
	}
	wait("14:54, every loop waits on the developer: the act tells them and keeps the wait", exitOK, "ALLWAIT "+strings.Join(says, "; ")+allwaitAct+"\n")
	if out := waitHeld(t, par, nil); out != killedLine {
		t.Errorf("the re-armed wait does not tell it again, nor ends at its TIMEOUT (W.1): %q", out)
	}
	write(t, filepath.Join(s, "status-t-r1-executive-r0"), "working", 0o644)
	wait("15:05, the developer answers r1 in its own pane", exitOK, timeoutLine)
	write(t, filepath.Join(s, "status-t-r1-executive-r0"), "idle", 0o644)
	ph := gitOut(par, "rev-parse", "HEAD")
	gh(t, s, "o/par", `[{"number":10,"state":"OPEN","headRefOid":"`+ph+`"}]`)
	wait("15:44, r1 opens its pull request and idles: the conductor hears it", exitOK, "READY r1 par#10@"+ph[:7]+" merge-tree par=clean"+readyDirty("r1")+"\n")

	// A developer row beside live loops keeps the wait too (W.17's row).
	write(t, doc, strings.Replace(strings.Replace(ticked, "#### X.1 Close-out (the executive)", "#### X.1 Sign the release (developer row)", 1), "- [x] `evidence:`\n\n## 9", "- [ ] `evidence:`\n\n## 9", 1), 0o644)
	wait("HUMAN beside live loops", exitOK, "HUMAN X.1: assemble its evidence and tell the developer once, in one line, what it needs; then taco wait\n")
	if _, out, _ := call(t, par, "wait", "--timeout", "0"); !strings.HasPrefix(out, "READY ") { // the stub's one slug: r2 sees the pull request too
		t.Errorf("HUMAN once, the loops' events next: %q", out)
	}
	write(t, doc, ticked, 0o644)

	// F107, F112: the developer's ask for a review is taken with loops live
	// and no unit of the doc left.
	if code, out, _ := call(t, par, "wait", "--refresh"); code != exitOK || !strings.HasPrefix(out, "OK refresh asked") {
		t.Errorf("F107: a conductor's review with loops live: %d %q", code, out)
	}
}

// F108: the fresh executive's number is one above both refresh= and the
// header's own name, which a claim keeps without raising refresh=.
func TestNextExec(t *testing.T) {
	for _, c := range []struct {
		name string
		n    int
		want int
	}{{"c-executive-r2", 1, 3}, {"t-executive-r0", 2, 3}, {"t-executive-r1", 1, 2}, {"t-caller-w1-p3", 0, 1}} {
		if got := nextExec(map[string]string{"name": c.name}, c.n); got != c.want {
			t.Errorf("nextExec(%s, refresh=%d) = %d, want %d", c.name, c.n, got, c.want)
		}
	}
}

const killedLine = "KILLED: the wait was stopped; run taco wait again\n"

// waitHeld runs a conductor's taco wait --timeout 0 in dir, calls move (if
// any) after 200 ms, and stops the wait by SIGTERM at 2 s: KILLED is a wait
// nothing ended.
func waitHeld(t *testing.T, dir string, move func()) string {
	t.Helper()
	c := make(chan os.Signal, 1) // the test outlives a wait that has already ended
	signal.Notify(c, syscall.SIGTERM)
	defer signal.Stop(c)
	sent := make(chan struct{})
	go func() {
		time.Sleep(200 * time.Millisecond)
		if move != nil {
			move()
		}
		time.Sleep(1800 * time.Millisecond)
		syscall.Kill(os.Getpid(), syscall.SIGTERM)
		close(sent)
	}()
	_, out, _ := call(t, dir, "wait", "--timeout", "0")
	<-sent
	<-c
	return out
}

// allwaitTold is a conductor with two loop lines, both waiting on the
// developer, no unit line, ALLWAIT already told.
func allwaitTold(t *testing.T) (par, s string) {
	t.Helper()
	bo := "# Build order\n\n## Runs\n\n| run | prefix | brief | doc | status |\n|---|---|---|---|---|\n| r1 | R | Brief: r1 | — | running |\n| r2 | R | Brief: r2 | — | running |\n"
	base, s := loopFixture(t, `{"build_order":"work/build-order.md"}`, bo, "par")
	par = filepath.Join(base, "par")
	old := waitPoll
	waitPoll = 10 * time.Millisecond
	t.Cleanup(func() { waitPoll = old })
	write(t, filepath.Join(par, "work", "plans", "w.md"), strings.ReplaceAll(waitDoc, "- [ ]", "- [x]"), 0o644)
	inv := "# executive t-executive-r2 x started=- progress=- cleared=0 refresh=1 handoff=- doc=work/plans/w.md\n"
	for _, r := range []string{"r1", "r2"} {
		wt := filepath.Join(base, "t-"+r, "par")
		gitT(t, par, "worktree", "add", "-q", "-b", "run/"+r, wt)
		write(t, filepath.Join(wt, "work", "scratch", "executive.md"), "# executive t-"+r+"-executive-r0 x started=- progress=- handoff=-\n", 0o644)
		write(t, filepath.Join(wt, "work", "plans", r+"-implementation.md"), "signed-off: 2026-12-01\n", 0o644)
		live(t, s, "t-"+r+"-executive-r0", "wL wL:p"+r[1:])
		inv += "loop " + r + " wL " + filepath.Join(base, "t-"+r) + " - -\n"
	}
	write(t, filepath.Join(par, "work", "scratch", "executive.md"), inv, 0o644)
	if _, out, _ := call(t, par, "wait", "--timeout", "0"); !strings.HasPrefix(out, "ALLWAIT r1 ") {
		t.Fatalf("the first ALLWAIT: %q", out)
	}
	return par, s
}

// W.1: under ALLWAIT with no unit live, a conductor's wait past its
// --timeout does not end (red at e31a58c: it exits TIMEOUT).
func TestAllwaitOutlastsTimeout(t *testing.T) {
	par, _ := allwaitTold(t)
	if out := waitHeld(t, par, nil); out != killedLine {
		t.Errorf("ALLWAIT stands past --timeout: the wait ended: %q", out)
	}
}

// W.1's refusal case: under the same ALLWAIT, a loop that moves wakes the
// wait at once.
func TestAllwaitLoopMovesWakes(t *testing.T) {
	par, s := allwaitTold(t)
	move := func() { write(t, filepath.Join(s, "status-t-r1-executive-r0"), "working", 0o644) }
	if out := waitHeld(t, par, move); out != timeoutLine {
		t.Errorf("r1 moves under ALLWAIT: %q", out)
	}
}
