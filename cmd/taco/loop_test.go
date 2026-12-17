package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// loopFixture is negative-tests.sh's parallel-loop fixture (E96): under one
// base, committed checkouts named by repos, the first the parent with extra
// merged into its project.json and buildOrder at work/build-order.md, each
// with a bare origin at <base>/o/<name>.git; the stub herdr and gh, and the
// caller's settings. It returns the base and the stub's state folder.
func loopFixture(t *testing.T, extra, buildOrder string, repos ...string) (string, string) {
	t.Helper()
	s := spawnEnv(t)
	// start-loop commits the row itself, so it needs a git identity where the host has none (CI).
	for _, k := range []string{"GIT_AUTHOR", "GIT_COMMITTER"} {
		t.Setenv(k+"_NAME", "t")
		t.Setenv(k+"_EMAIL", "t@t")
	}
	os.MkdirAll(filepath.Join(s, "gh"), 0o755)
	base, _ := filepath.EvalSymlinks(t.TempDir())
	for i, r := range repos {
		d := filepath.Join(base, r)
		x := ""
		if i == 0 {
			x = extra
			write(t, filepath.Join(d, "work", "build-order.md"), buildOrder, 0o644)
		}
		spawnFixture(t, filepath.Dir(d), filepath.Base(d), x)
		o := filepath.Join(base, "o", filepath.Base(d)+".git")
		gitT(t, base, "init", "-q", "--bare", "-b", "main", o)
		gitT(t, d, "remote", "add", "origin", o)
		gitT(t, d, "push", "-q", "-u", "origin", "main")
	}
	return base, s
}

func runsTable(status string) string {
	return "# Build order\n\n## Runs\n\n| run | prefix | brief | doc | status |\n|---|---|---|---|---|\n| r1 | R | Brief: r1 | — | " + status + " |\n"
}

// usageErr is a refusal: exit 2, nothing on stdout, want in the message.
func usageErr(t *testing.T, what string, code int, out, errOut, want string) {
	t.Helper()
	if code != exitUsage || out != "" || !strings.Contains(errOut, want) {
		t.Errorf("%s: code %d, out %q, err %q, want %q", what, code, out, errOut, want)
	}
}

// readyDirty is READY's act text where the conductor's checkout is not clean (D3).
// teardownText is MERGED's act text where the wait does not tear down (D3).
func teardownText(run string) string {
	return ": the teardown by loops.md §8 (taco teardown " + run + ", then the record line, pushed), then taco wait"
}

func readyDirty(run string) string {
	return ": the checkout is not clean: start its merge unit M-" + run + " by loops.md §6, then taco wait"
}

func gh(t *testing.T, s, slug, body string) {
	write(t, filepath.Join(s, "gh", strings.ReplaceAll(slug, "/", "_")), body, 0o644)
}

// E96: start-loop.sh, watch-loops.sh and teardown-loop.sh in a loop's order
// (l.1613–1676, 1710–1763, 1787–1809).
func TestLoop(t *testing.T) {
	base, s := loopFixture(t, `{"children":{"kid":"../kid","far":"/nonexistent/far","nest":"../kid/sub"},"build_order":"work/build-order.md"}`, runsTable("planned"), "par", "kid")
	par, kid, r3 := filepath.Join(base, "par"), filepath.Join(base, "kid"), filepath.Join(base, "t-r1")
	inv := filepath.Join(par, "work", "scratch", "executive.md")
	hdr := "# executive t-executive-r0 x started=- progress=- cleared=0 refresh=0 handoff=-\n"
	sl := func(a ...string) (int, string, string) { return call(t, par, append([]string{"start-loop"}, a...)...) }
	td := func(a ...string) (int, string, string) { return call(t, par, append([]string{"teardown"}, a...)...) }

	for _, c := range []string{"start-loop", "teardown"} {
		if code, out, _ := call(t, par, c, "--help"); code != exitOK || !strings.HasPrefix(out, "usage: taco "+c) {
			t.Errorf("%s --help: %d %q", c, code, out)
		}
	}
	for _, c := range []struct {
		want string
		args []string
	}{
		{"not 1-8", []string{"toolongid", "t-executive-r0"}},
		{"not in", []string{"r1", "t-executive-r0", "--child", "nope"}},
		{"needs a relative path", []string{"r1", "t-executive-r0", "--child", "far"}},
		{"takes <run> <conductor>", []string{"r1"}},
	} {
		code, out, e := sl(c.args...)
		usageErr(t, "start-loop "+strings.Join(c.args, " "), code, out, e, c.want)
	}
	os.Mkdir(filepath.Join(kid, "sub"), 0o755)
	code, out, e := sl("r1", "t-executive-r0", "--child", "kid", "--child", "nest")
	usageErr(t, "H.1: a child inside another", code, out, e, "nest")
	os.Remove(filepath.Join(kid, "sub"))
	if _, out, _ := sl("--paths", "r1", "--child", "kid"); out != "dir "+r3+"\npar "+par+"\nkid "+kid+"\n" {
		t.Errorf("H.1: the ../<dir> layout: %q", out)
	}

	write(t, filepath.Join(par, "work", "build-order.md"), runsTable("closed"), 0o644)
	gitT(t, par, "commit", "-q", "-am", "T P.2: r1 closed")
	gitT(t, par, "push", "-q", "origin", "main")
	code, out, e = sl("r1", "t-executive-r0", "--child", "kid")
	usageErr(t, "a closed row", code, out, e, "not planned or running")
	write(t, filepath.Join(par, "work", "build-order.md"), runsTable("planned")+"\n## Change log\n\n- 2026-01-01 · row r1 added\n", 0o644)
	gitT(t, par, "commit", "-q", "-am", "T P.2: r1 planned")
	gitT(t, par, "push", "-q", "origin", "main")
	write(t, filepath.Join(kid, "stray.txt"), "", 0o644)
	code, out, e = sl("r1", "t-executive-r0", "--child", "kid")
	usageErr(t, "a dirty named repo", code, out, e, "is dirty")
	os.Remove(filepath.Join(kid, "stray.txt"))
	gitT(t, kid, "branch", "-q", "run/r1")
	code, out, e = sl("r1", "t-executive-r0", "--child", "kid")
	usageErr(t, "an existing run/<run>", code, out, e, "run/r1 exists locally")
	gitT(t, kid, "branch", "-q", "-D", "run/r1")
	write(t, inv, hdr+"loop a w2 /x - -\nloop b w3 /y - -\nloop c w4 /z - -\n", 0o644)
	code, out, e = sl("r1", "t-executive-r0", "--child", "kid")
	usageErr(t, "the cap of three", code, out, e, "at most 3 loops")
	write(t, inv, hdr, 0o644)
	for _, w := range []string{"a", "b", "c"} {
		gitT(t, par, "worktree", "add", "-q", "-b", "run/"+w, filepath.Join(base, "t-"+w, "par"))
	}
	code, out, e = sl("r1", "t-executive-r0", "--child", "kid")
	usageErr(t, "F15: three run/<run> worktrees, no loop line", code, out, e, "3 loops are live")
	write(t, inv, hdr+"loop a w2 /x - -\nloop b w3 /y - -\n", 0o644)
	gitT(t, par, "worktree", "remove", filepath.Join(base, "t-a", "par"))
	gitT(t, par, "worktree", "remove", filepath.Join(base, "t-b", "par"))
	code, out, e = sl("r1", "t-executive-r0", "--child", "kid")
	usageErr(t, "F15: two loop lines and one worktree", code, out, e, "3 loops are live")
	gitT(t, par, "worktree", "remove", filepath.Join(base, "t-c", "par"))
	gitT(t, par, "branch", "-q", "-D", "run/a", "run/b", "run/c")
	for _, w := range []string{"a", "b", "c"} {
		os.Remove(filepath.Join(base, "t-"+w))
		gitT(t, par, "worktree", "add", "-q", "-b", "run/"+w, filepath.Join(base, "wt-"+w))
	}
	os.Mkdir(r3, 0o755)
	code, out, e = sl("r1", "t-executive-r0", "--child", "kid")
	usageErr(t, "C.10: a worktree outside this repo's run directory is not counted", code, out, e, "run directory")
	os.Remove(r3)
	for _, w := range []string{"a", "b", "c"} {
		gitT(t, par, "worktree", "remove", "--force", filepath.Join(base, "wt-"+w))
		gitT(t, par, "branch", "-q", "-D", "run/"+w)
	}
	write(t, filepath.Join(s, "server-version"), "0.9.0", 0o644)
	code, out, e = sl("r1", "t-executive-r0", "--child", "kid")
	usageErr(t, "UO-I6: herdr client and server differ", code, out, e, "differ")
	os.Remove(filepath.Join(s, "server-version"))
	write(t, inv, hdr, 0o644)
	if exists(r3) {
		t.Fatal("a refusal made the run directory")
	}
	// R.5: a merge hold refuses the row's write, under executive.lock.
	write(t, inv, hdr+holdLines(par, "x", "w9:p1", now()), 0o644)
	code, out, e = sl("r1", "t-executive-r0", "--child", "kid")
	usageErr(t, "R.5: under a merge hold", code, out, e, errHeld+"x pane=w9:p1 holds")
	if gitT(t, par, "status", "--porcelain", "--untracked-files=no") != "" {
		t.Error("R.5: the row written under a hold")
	}
	write(t, inv, hdr, 0o644)

	code, out, _ = sl("r1", "t-executive-r0", "--child", "kid")
	if !regexp.MustCompile(`^OK row r1 running commit=[0-9a-f]{7,}\nOK start-loop r1 ws=wL dir=`+regexp.QuoteMeta(r3)+` architect=t-r1-architect sid=[0-9a-f-]{36} children=kid\n$`).MatchString(out) || code != exitOK {
		t.Fatalf("start: %d %q", code, out)
	}
	// C102: the row set running with its change-log line, one commit, pushed.
	bo := gitOut(par, "show", "origin/main:work/build-order.md")
	if runStatus(bo, "r1") != "running" || !strings.Contains(bo, "| r1 | R | Brief: r1 | `work/plans/r1-implementation.md` | running |") ||
		!strings.Contains(bo, "- 2026-01-01 · row r1 added\n- ") || !strings.Contains(bo, "· t-executive-r0, start-loop · row `r1` set `running`") {
		t.Errorf("C102: the row on origin/main: %q", bo)
	}
	if gitOut(par, "log", "-1", "--format=%s") != "Build order: row r1 running (taco start-loop)" || gitOut(par, "rev-list", "--count", "origin/main..main") != "0" ||
		gitOut(par, "show", "--name-only", "--format=", "HEAD") != "work/build-order.md" || gitOut(filepath.Join(r3, "par"), "rev-parse", "HEAD") != gitOut(par, "rev-parse", "HEAD") {
		t.Error("C102: one commit by name, pushed, the branch cut from it")
	}
	if b, _ := os.ReadFile(inv); string(b) != hdr+"loop r1 wL "+r3+" kid -\n" {
		t.Errorf("C102: the loop line: %q", b)
	}
	// C.10, F65: the child's run/r1 tracks itself on origin, never main, so
	// a loop unit's first spawn there passes the precondition.
	if gitOut(kid, "config", "branch.run/r1.merge") != "refs/heads/run/r1" || precondition(filepath.Join(r3, "kid"), "run/r1", "run/r1") != "" {
		t.Errorf("F65: the child's run/r1 upstream: %q", precondition(filepath.Join(r3, "kid"), "run/r1", "run/r1"))
	}
	// Z.15, F65: so does the loop's parent checkout's.
	if gitOut(par, "config", "branch.run/r1.merge") != "refs/heads/run/r1" || precondition(filepath.Join(r3, "par"), "run/r1", "run/r1") != "" {
		t.Errorf("F65: the parent checkout's run/r1 upstream: %q", precondition(filepath.Join(r3, "par"), "run/r1", "run/r1"))
	}
	if gitOut(filepath.Join(r3, "par"), "rev-parse", "--abbrev-ref", "HEAD") != "run/r1" || gitOut(filepath.Join(r3, "kid"), "rev-parse", "--abbrev-ref", "HEAD") != "run/r1" {
		t.Error("the worktrees are not on run/r1")
	}
	a := startArgs(t, s)
	if next(a, "--remote-control") != "t-r1-architect" || next(a, "--settings") != lean("architect", r3+"/kid") || hasArg(a, "--add-dir") {
		t.Errorf("the architect's flags: %q", a)
	}
	ap := next(a, "--append-system-prompt")
	if !strings.HasPrefix(ap, "An executive named t-executive-r0 conducts loops on main; it directs nothing here. This checkout is the parallel loop for run r1 on branch run/r1, governed by .claude/skills/executive/references/loops.md. This session may sign off") || !strings.Contains(ap, probeLine) {
		t.Errorf("§9.2's sentence 1 and the settings line: %q", ap)
	}
	if tabArg(t, s, "--workspace") != "wL" || tabArg(t, s, "--cwd") != filepath.Join(r3, "par") {
		t.Error("the tab is not in the loop's workspace and checkout")
	}
	if p := lastPrompt(t, s); p != "/architect run r1: your brief is run r1's brief in work/build-order.md, its brief cell or, with none, its ### r1 section; read it verbatim as your brief." {
		t.Errorf("the pointer prompt: %q", p)
	}
	code, out, e = sl("r1", "t-executive-r0", "--child", "kid")
	usageErr(t, "an existing run directory", code, out, e, "run directory")

	// wait's loop events (C42, C108): each once by the loop line's <seen>.
	old := waitPoll
	waitPoll = 10 * time.Millisecond
	defer func() { waitPoll = old }()
	doc := filepath.Join(par, "work", "plans", "w.md")
	write(t, doc, strings.ReplaceAll(waitDoc, "- [ ]", "- [x]"), 0o644)
	whdr := strings.TrimSuffix(hdr, "\n") + " doc=work/plans/w.md\n"
	expectWait := func(what string, wantCode int, want string) {
		t.Helper()
		if code, out, e := call(t, par, "wait", "--timeout", "0"); code != wantCode || out != want {
			t.Errorf("%s: code %d, out %q, err %q", what, code, out, e)
		}
	}
	seenOf := func(run string) string {
		for _, f := range loopLines(par) {
			if f[1] == run {
				return f[5]
			}
		}
		return ""
	}
	write(t, inv, whdr+"loop r1 wL\n", 0o644)
	expectWait("a malformed loop line", exitFail, "ERROR loop: malformed loop line: loop r1 wL\n")
	line := "loop r1 wL " + r3 + " kid -\n"
	write(t, inv, whdr+line, 0o644)
	write(t, filepath.Join(s, "status-t-r1-architect"), "working", 0o644)
	ph, kh := gitOut(par, "rev-parse", "HEAD"), gitOut(kid, "rev-parse", "HEAD")
	gh(t, s, "o/par", `[{"number":2,"state":"OPEN","headRefOid":"`+ph+`"}]`)
	expectWait("a partial set is no event", exitOK, timeoutLine)
	gh(t, s, "o/kid", `[{"number":1,"state":"CLOSED","headRefOid":"ccccccc"},{"number":3,"state":"OPEN","headRefOid":"`+kh+`"}]`)
	// F30: READY waits for loops.md §6's merge condition: the loop's session
	// idle or done, no unit line and handoff=- in its own inventory.
	expectWait("F30: a complete set with the loop's session working is no event", exitOK, timeoutLine)
	write(t, filepath.Join(s, "status-t-r1-architect"), "done", 0o644)
	lh0 := filepath.Join(r3, "par", "work", "scratch", "executive.md")
	write(t, lh0, "# executive t-r1-architect x started=- progress=- handoff=t-r1-executive-r1\n", 0o644)
	live(t, s, "t-r1-executive-r1", "wL wL:p8")
	write(t, filepath.Join(s, "status-t-r1-executive-r1"), "working", 0o644)
	expectWait("F30: a handoff standing (its session working) is no event", exitOK, timeoutLine)
	os.Remove(filepath.Join(s, "live", "t-r1-executive-r1"))
	os.Remove(filepath.Join(s, "status-t-r1-executive-r1"))
	write(t, lh0, "# executive t-r1-architect x started=- progress=- handoff=-\nU.1 t-u-1 w1:p3 "+coordSID+" par 2026-01-01T00:00:00Z work 0 - 0\n", 0o644)
	expectWait("F30: a unit line in the loop is no event", exitOK, timeoutLine)
	// F42: a handoff stands only while its session works or asks, so READY
	// fires beside an idle kick-off architect (which the loop's wait ends).
	write(t, lh0, "# executive t-r1-architect x started=- progress=- handoff=t-r1-old-architect\n", 0o644)
	live(t, s, "t-r1-old-architect", "wL wL:p6")
	ready := "READY r1 par#2@" + ph[:7] + " kid#3@" + kh[:7] + " merge-tree par=clean kid=clean" + readyDirty("r1") + "\n"
	expectWait("a complete set is READY, with merge-tree's verdict", exitOK, ready)
	os.Remove(filepath.Join(s, "live", "t-r1-old-architect"))
	expectWait("V98: a READY told is not told again while its pull requests stand", exitOK, timeoutLine)
	if seenOf("r1") != "ready:par#2@"+ph[:7]+",ready:kid#3@"+kh[:7] {
		t.Errorf("<seen>: %q", seenOf("r1"))
	}
	write(t, filepath.Join(s, "status-t-r1-architect"), "working", 0o644)
	expectWait("F44: not once the loop works again", exitOK, timeoutLine)
	// H.2: a second loop asks while r1's READY stands reported.
	r5 := filepath.Join(base, "t-r5")
	gitT(t, base, "init", "-q", filepath.Join(r5, "par"))
	gitT(t, filepath.Join(r5, "par"), "remote", "add", "origin", filepath.Join(base, "o", "par.git"))
	ask := filepath.Join(r5, "par", "work", "scratch", "asks", "a1.md")
	write(t, ask, "ask a1 unit=U.2 blocks=U.3\nneed: the child script takes --x\n", 0o644)
	write(t, filepath.Join(s, "status-t-r5-architect"), "idle", 0o644)
	live(t, s, "t-r5-architect", "wL wL:p9")
	write(t, inv, whdr+"loop r1 wL "+r3+" kid "+seenOf("r1")+"\nloop r5 wL "+r5+" - -\n", 0o644)
	expectWait("H.2: the ask", exitOK, "ASK r5 a1 "+ask+": route it by your doc's triage (loops.md §6); a child fix is a C-r5-a1 unit on main, then the sync S-r5-a1, then herdr agent prompt <the loop's executive> \"<the child sha>\"; then taco wait\n")
	expectWait("H.2: a new event first; r5's READY", exitOK, "READY r5 par#2@"+ph[:7]+" merge-tree par=clean"+readyDirty("r5")+"\n")
	expectWait("V98: the unanswered ask told is not told again", exitOK, timeoutLine)
	write(t, ask, "ask a1\nanswer abc1234\n", 0o644)
	os.Remove(ask)
	write(t, filepath.Join(r5, "par", "work", "scratch", "asks", "a2.md"), "ask a2\nanswer abc1234\n", 0o644)
	expectWait("V98: the ask answered, r5's READY is not told again", exitOK, timeoutLine)
	write(t, filepath.Join(s, "status-t-r5-architect"), "working", 0o644)
	expectWait("H.2: an answered ask is no event", exitOK, timeoutLine)
	os.RemoveAll(r5)
	write(t, filepath.Join(s, "status-t-r1-architect"), "done", 0o644)
	write(t, inv, whdr+line, 0o644)
	gh(t, s, "o/kid", `[{"number":3,"state":"MERGED","headRefOid":"`+kh+`"}]`)
	expectWait("a merged child with the parent open is READY", exitOK, "READY r1 par#2@"+ph[:7]+" kid#3@"+kh[:7]+" merge-tree par=clean kid=merged"+readyDirty("r1")+"\n")
	os.Remove(filepath.Join(s, "gh", "o_par"))
	os.Remove(filepath.Join(s, "gh", "o_kid"))
	write(t, filepath.Join(s, "gh-fail"), "", 0o644)
	// V97: a failed gh call is retried, and is no event inside netSpan;
	// the refusal (D3): one failing past netSpan is the ERROR.
	pause := netPause
	netPause = 0
	expectWait("V97: a failed gh call inside its span is no event", exitOK, timeoutLine)
	netFails["gh o/par"] = time.Now().Add(-netSpan - time.Minute)
	expectWait("V97: a gh call failing past its span is an ERROR", exitFail, "ERROR par: gh: HTTP 502 (failing for 10m0s)\n")
	netPause = pause
	os.Remove(filepath.Join(s, "gh-fail"))
	delete(netFails, "gh o/par")
	write(t, filepath.Join(s, "status-t-r1-architect"), "blocked", 0o644)
	expectWait("blocked at one poll is no event", exitOK, timeoutLine)
	expectWait("blocked at two polls running is BLOCKED", exitOK, "BLOCKED r1 t-r1-architect: record a finding and an OPEN: for the developer by loops.md §6, pressing nothing in t-r1-architect; then taco wait\n")
	expectWait("V98: BLOCKED is not told again while blocked", exitOK, timeoutLine)
	write(t, filepath.Join(s, "status-t-r1-architect"), "done", 0o644)
	// F54: the loop's session idle with its own taco wait in the background
	// (its last Stop's background_tasks over "[]") waits on no developer.
	lsid := "22222222-3333-4444-8555-666666666666"
	write(t, lh0, "# executive t-r1-architect "+lsid+" started=- progress=- handoff=-\n", 0o644)
	logRecs(t, filepath.Join(r3, "par"), lsid, stopRec(150), gateRec("pass"))
	expectWait("F54: idle beside its own background wait is no ALLWAIT", exitOK, timeoutLine)
	// R.1 (F21): the architect before any header holds its sid, idle beside
	// its own background review agent, found by its log's herdr SessionStart.
	asid := "33333333-4444-4555-8666-777777777777"
	write(t, lh0, "# executive t-r1-architect x started=- progress=- handoff=-\n", 0o644)
	logRecs(t, filepath.Join(r3, "par"), asid, `{"kind":"herdr","event":"SessionStart","f":{"name":"t-r1-architect"},"t":"`+ts(0)+`"}`, stopRec(150))
	expectWait("R.1: the header-less architect beside its background agent is no ALLWAIT", exitOK, timeoutLine)
	logRecs(t, filepath.Join(r3, "par"), asid, stopRec(2))
	// R.1 (F21): a sign-off the build order's How to use delegates is its
	// architect's, never the developer's.
	bof := filepath.Join(par, "work", "build-order.md")
	bob, _ := os.ReadFile(bof)
	write(t, bof, strings.Replace(string(bob), "## Runs", "## How to use\n\nSign-off is delegated to each run's architect.\n\n## Runs", 1), 0o644)
	noWait := strings.Split(seenOf("r1"), ",") // each check stands alone, not on ALLWAIT's once
	setLoopSeen(par, "r1", slices.DeleteFunc(noWait, func(k string) bool { return k == "-" || strings.HasPrefix(k, "wait:") }))
	expectWait("R.1: a delegated sign-off is no ALLWAIT", exitOK, timeoutLine)
	sgl := filepath.Join(r3, "par", "work", "scratch", "stop-gate.log")
	write(t, sgl, "2026-01-01T00:00:00Z exempt: needs-human the public name\n", 0o644)
	expectWait("R.1: a delegated architect's declared question is the developer's", exitOK, "ALLWAIT r1 t-r1-architect question-or-stop"+allwaitAct+"\n")
	os.Remove(sgl)
	setLoopSeen(par, "r1", slices.DeleteFunc(strings.Split(seenOf("r1"), ","), func(k string) bool { return k == "-" || strings.HasPrefix(k, "wait:") }))
	write(t, bof, strings.Replace(string(bob), "## Runs", "## How to use\n\nSign-off is not delegated.\n\n## Runs", 1), 0o644)
	expectWait("R.1: sign-off not delegated is the developer's", exitOK, "ALLWAIT r1 t-r1-architect sign-off"+allwaitAct+"\n")
	os.Remove(filepath.Join(par, "work", "scratch", "allwait.md")) // each check stands alone, not on ALLWAIT's once
	write(t, bof, string(bob), 0o644)
	write(t, lh0, "# executive t-r1-architect "+lsid+" started=- progress=- handoff=-\n", 0o644)
	logRecs(t, filepath.Join(r3, "par"), lsid, stopRec(2), gateRec("pass"))
	expectWait("F30: every loop done (herdr's unseen idle) and no unit live: ALLWAIT", exitOK, "ALLWAIT r1 t-r1-architect sign-off"+allwaitAct+"\n")
	if out := waitHeld(t, par, nil); out != killedLine {
		t.Errorf("ALLWAIT once, and it holds the wait past --timeout (W.1): %q", out)
	}
	if b, _ := os.ReadFile(filepath.Join(par, "work", "scratch", "allwait.md")); string(b) != "ALLWAIT r1 t-r1-architect sign-off" {
		t.Errorf("the set told, after ALLWAIT: %q", b)
	}
	write(t, filepath.Join(s, "status-t-r1-architect"), "working", 0o644)
	lh := filepath.Join(r3, "par", "work", "scratch", "executive.md")
	write(t, lh, "# executive t-r1-executive-r1 x started=- progress=- cleared=0 refresh=0 handoff=-\n", 0o644)
	expectWait("the loop's current session absent is GONE", exitOK, "GONE r1 t-r1-executive-r1: restart t-r1-executive-r1 by loops.md §8 (taco spawn restart), then taco wait\n")
	expectWait("V98: GONE is not told again while not live", exitOK, timeoutLine)
	live(t, s, "t-r1-executive-r1", "wL wL:p8")
	write(t, filepath.Join(s, "status-t-r1-executive-r1"), "working", 0o644)
	expectWait("F44: not once live", exitOK, timeoutLine)
	other := t.TempDir()
	gitT(t, other, "init", "-q")
	live(t, s, "t-r1-executive-r1", "wL wL:p8 "+other)
	expectWait("F58: another project's session of the name hides no GONE", exitOK, "GONE r1 t-r1-executive-r1: restart t-r1-executive-r1 by loops.md §8 (taco spawn restart), then taco wait\n")
	os.Remove(filepath.Join(s, "live", "t-r1-executive-r1"))
	os.Remove(lh)
	os.Remove(doc)
	write(t, inv, hdr+line, 0o644)

	// teardown
	gitT(t, filepath.Join(r3, "par"), "push", "-q", "origin", "run/r1")
	gitT(t, filepath.Join(r3, "kid"), "push", "-q", "origin", "run/r1")
	write(t, filepath.Join(r3, "kid", "stray.txt"), "", 0o644)
	code, out, _ = td("r1")
	expectFail(t, "a dirty worktree", code, out, "not clean")
	if !isDir(filepath.Join(r3, "par")) || !isDir(filepath.Join(r3, "kid")) || !exists(filepath.Join(s, "live", "t-r1-architect")) {
		t.Error("a refused teardown removed something")
	}
	os.Remove(filepath.Join(r3, "kid", "stray.txt"))
	write(t, filepath.Join(r3, "junk"), "", 0o644)
	code, out, _ = td("r1")
	expectFail(t, "a path outside the layout", code, out, "is no checkout of run r1's layout")
	os.Remove(filepath.Join(r3, "junk"))
	gh(t, s, "o/par", `[{"number":2,"state":"MERGED"}]`)
	gh(t, s, "o/kid", `[{"number":3,"state":"OPEN"}]`)
	code, out, _ = td("r1")
	expectFail(t, "a pull request not MERGED", code, out, "reads OPEN, not MERGED")
	gh(t, s, "o/kid", `[{"number":3,"state":"MERGED"}]`)
	write(t, inv, hdr+line+"loop r7 w9 /q - -\n", 0o644)
	// The run's close: a folder of a session that ran in the loop goes, one
	// of a session on main stays.
	inLoop, onMain := tmpFolder(t, coordSID, filepath.Join(r3, "par"), 0), tmpFolder(t, fakeSID("9"), par, 0)
	if code, out, _ = td("r1"); code != exitOK || out != "tmp "+filepath.Dir(inLoop)+": removed "+filepath.Base(inLoop)+" (4 B); kept none\nOK teardown r1\n" || exists(inLoop) || !exists(onMain) {
		t.Fatalf("teardown: %d %q", code, out)
	}
	if exists(r3) || gitOut(par, "branch", "--list", "run/r1") != "" || gitOut(kid, "branch", "--list", "run/r1") != "" {
		t.Error("the worktrees, run directory or branches remain")
	}
	if exists(filepath.Join(s, "live", "t-r1-architect")) {
		t.Error("the loop's session was not ended")
	}
	if gitOut(par, "ls-remote", "--heads", "origin", "run/r1") != "" || gitOut(kid, "ls-remote", "--heads", "origin", "run/r1") != "" {
		t.Error("an origin/run/r1 remains")
	}
	if b, _ := os.ReadFile(inv); string(b) != hdr+"loop r7 w9 /q - -\n" {
		t.Errorf("C112: the loop line is not deleted alone: %q", b)
	}

	// A failed start, then --undo with no loop line.
	write(t, inv, hdr, 0o644)
	write(t, filepath.Join(s, "start-fail"), "", 0o644)
	code, out, _ = sl("r1", "t-executive-r0", "--child", "kid")
	if code != exitFail || !strings.HasPrefix(out, "FAIL agent-start: ") || !strings.Contains(out, "(left: "+r3+", workspace wL, "+r3+"/kid, pane w1:p7; run taco teardown r1 --undo --child kid)") {
		t.Errorf("a failed start: %d %q", code, out)
	}
	os.Remove(filepath.Join(s, "start-fail"))
	code, out, e = td("r1", "--child", "kid")
	usageErr(t, "H.1: --child only with --undo", code, out, e, "--child goes with --undo")
	code, out, e = td("r1")
	usageErr(t, "no loop line without --undo", code, out, e, "takes --undo")
	if code, out, _ = td("r1", "--undo", "--child", "kid"); code != exitOK || out != "OK teardown r1\n" || exists(r3) || gitOut(par, "branch", "--list", "run/r1") != "" || gitOut(kid, "branch", "--list", "run/r1") != "" {
		t.Errorf("--undo: %d %q", code, out)
	}
}

// E96 UC2 (l.1811–1830): a build order at a declared path, read by header name.
func TestLoopBuildOrder(t *testing.T) {
	base, s := loopFixture(t, `{"build_order":"work/v0.0.1-build-order.md"}`, "", "par5")
	p := filepath.Join(base, "par5")
	bo := filepath.Join(p, "work", "v0.0.1-build-order.md")
	write(t, bo, "# Build order\n\n## Runs\n\n| run | after | doc |\n|---|---|---|\n| r5 | — | — |\n", 0o644)
	gitT(t, p, "add", "-A")
	gitT(t, p, "commit", "-q", "-m", "T P.1")
	gitT(t, p, "push", "-q", "origin", "main")
	code, out, e := call(t, p, "start-loop", "r5", "t-executive-r0")
	usageErr(t, "UC2: no status column", code, out, e, "no `status` column")
	write(t, bo, "# Build order\n\n## Runs\n\n| run | after | status | doc |\n|---|---|---|---|\n| r5 | — | running | — |\n\n### r5\n\nBrief: r5\n", 0o644)
	gitT(t, p, "commit", "-q", "-am", "T P.2")
	gitT(t, p, "push", "-q", "origin", "main")
	code, out, _ = call(t, p, "start-loop", "r5", "t-executive-r0")
	if code != exitOK || !strings.HasPrefix(out, "OK start-loop r5 ws=wL dir="+filepath.Join(base, "t-r5")+" architect=t-r5-architect ") || !strings.HasSuffix(out, " children=-\n") {
		t.Errorf("UC2: start: %d %q", code, out)
	}
	if lp := lastPrompt(t, s); lp != "/architect run r5: your brief is run r5's brief in work/v0.0.1-build-order.md, its brief cell or, with none, its ### r5 section; read it verbatim as your brief." {
		t.Errorf("UC2: the pointer prompt: %q", lp)
	}
	pj := filepath.Join(p, projectJSON)
	b, _ := os.ReadFile(pj)
	write(t, pj, strings.Replace(string(b), "work/v0.0.1-build-order.md", "../x.md", 1), 0o644)
	code, out, e = call(t, p, "start-loop", "r6", "t-executive-r0")
	usageErr(t, "UC2: a malformed build_order", code, out, e, "build_order")
	write(t, pj, strings.Replace(string(b), `"build_order":"work/v0.0.1-build-order.md",`, "", 1), 0o644)
	code, out, e = call(t, p, "start-loop", "r6", "t-executive-r0")
	usageErr(t, "C.1: no build_order", code, out, e, "no build_order")
}

// E96 H.1 (l.1831–1867): a child in another workspace, the mirror layout.
func TestLoopMirror(t *testing.T) {
	base, s := loopFixture(t, `{"children":{"sib":"../sib4","deep":"../../tw/repo4"},"build_order":"work/build-order.md"}`,
		"# Build order\n\n## Runs\n\n| run | prefix | brief | doc | status |\n|---|---|---|---|---|\n| r2 | R | Brief: r2 | — | running |\n",
		"hw/par4", "hw/sib4", "tw/repo4")
	p, r4 := filepath.Join(base, "hw", "par4"), filepath.Join(base, "t-r2")
	if _, out, _ := call(t, p, "start-loop", "--paths", "r2", "--child", "sib", "--child", "deep"); out != "dir "+r4+"\nhw/par4 "+p+"\nhw/sib4 "+filepath.Join(base, "hw", "sib4")+"\ntw/repo4 "+filepath.Join(base, "tw", "repo4")+"\n" {
		t.Errorf("H.1: the mirror layout: %q", out)
	}
	code, out, _ := call(t, p, "start-loop", "r2", "t-executive-r0", "--child", "sib", "--child", "deep")
	if code != exitOK || !regexp.MustCompile(`^OK start-loop r2 ws=wL dir=`+regexp.QuoteMeta(r4)+` architect=t-r2-architect sid=[0-9a-f-]{36} children=sib,deep\n$`).MatchString(out) {
		t.Fatalf("H.1: start: %d %q", code, out)
	}
	for _, r := range []string{"hw/par4", "hw/sib4", "tw/repo4"} {
		if gitOut(filepath.Join(r4, r), "rev-parse", "--abbrev-ref", "HEAD") != "run/r2" {
			t.Errorf("H.1: %s is not on run/r2", r)
		}
	}
	if st := next(startArgs(t, s), "--settings"); st != lean("architect", r4+"/hw/sib4", r4+"/tw/repo4") {
		t.Errorf("H.1: the grant: %s", st)
	}
	old := waitPoll
	waitPoll = 10 * time.Millisecond
	defer func() { waitPoll = old }()
	write(t, filepath.Join(p, "work", "plans", "w.md"), strings.ReplaceAll(waitDoc, "- [ ]", "- [x]"), 0o644)
	write(t, filepath.Join(p, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- handoff=- doc=work/plans/w.md\nloop r2 wL "+r4+" sib,deep -\n", 0o644)
	write(t, filepath.Join(s, "status-t-r2-architect"), "idle", 0o644)
	h := func(r string) string { return gitOut(filepath.Join(base, r), "rev-parse", "HEAD") }
	// R.4 (F33): an ask reported and unanswered waits on the conductor's
	// route, never on the developer: it is told once, and is no ALLWAIT.
	ask := filepath.Join(r4, "hw", "par4", "work", "scratch", "asks", "a1.md")
	write(t, ask, "ask a1 unit=U.2 blocks=U.3\nneed: the child script takes --x\n", 0o644)
	askEv := "ASK r2 a1 " + ask + ": route it by your doc's triage (loops.md §6); a child fix is a C-r2-a1 unit on main, then the sync S-r2-a1, then herdr agent prompt <the loop's executive> \"<the child sha>\"; then taco wait\n"
	for _, what := range []string{"the ask", "R.4: a standing ask is no ALLWAIT, nor told again"} {
		if _, out, _ := call(t, p, "wait", "--timeout", "0"); out != map[bool]string{true: askEv, false: timeoutLine}[what == "the ask"] {
			t.Errorf("%s: %q", what, out)
		}
	}
	os.Remove(ask)
	// R.4 (F33), the osbase shape: the parent's pull request open, and two
	// children with no pull request and no commit beyond origin/main.
	gh(t, s, "o/par4", `[{"number":5,"state":"OPEN","headRefOid":"`+h("hw/par4")+`"}]`)
	parOnly := "READY r2 hw/par4#5@" + h("hw/par4")[:7] + " merge-tree hw/par4=clean" + readyDirty("r2") + "\n"
	for _, what := range []string{"R.4: READY counts only the repos the loop changed", "R.4: the reported READY is not told again, nor ALLWAIT"} {
		if _, out, _ := call(t, p, "wait", "--timeout", "0"); out != map[bool]string{true: parOnly, false: timeoutLine}[strings.HasPrefix(what, "R.4: READY counts")] {
			t.Errorf("%s: %q", what, out)
		}
	}
	// A changed child with no pull request still holds READY back.
	dw := filepath.Join(r4, "tw", "repo4")
	write(t, filepath.Join(dw, "d.txt"), "d\n", 0o644)
	gitT(t, dw, "add", "d.txt")
	gitT(t, dw, "commit", "-q", "-m", "R U.1: d")
	gh(t, s, "o/sib4", `[{"number":6,"state":"OPEN","headRefOid":"`+h("hw/sib4")+`"}]`)
	if _, out, _ := call(t, p, "wait", "--timeout", "0"); strings.HasPrefix(out, "READY") {
		t.Errorf("H.1, R.4: a changed deep child with no pull request is no READY: %q", out)
	}
	gh(t, s, "o/repo4", `[{"number":7,"state":"OPEN","headRefOid":"`+h("tw/repo4")+`"}]`)
	if _, out, _ := call(t, p, "wait", "--timeout", "0"); out != "READY r2 hw/par4#5@"+h("hw/par4")[:7]+" hw/sib4#6@"+h("hw/sib4")[:7]+" tw/repo4#7@"+h("tw/repo4")[:7]+" merge-tree hw/par4=clean hw/sib4=clean tw/repo4=clean"+readyDirty("r2")+"\n" {
		t.Errorf("H.1: READY by path: %q", out)
	}
	for _, r := range []string{"o/par4", "o/sib4", "o/repo4"} {
		gh(t, s, r, `[{"number":5,"state":"MERGED"}]`)
	}
	gitT(t, filepath.Join(r4, "hw", "par4"), "push", "-q", "origin", "run/r2")
	gitT(t, filepath.Join(r4, "tw", "repo4"), "push", "-q", "origin", "run/r2")
	if code, out, _ := call(t, p, "teardown", "r2"); code != exitOK || out != "OK teardown r2\n" || exists(r4) {
		t.Errorf("H.1: teardown: %d %q", code, out)
	}
	for _, r := range []string{"hw/par4", "hw/sib4", "tw/repo4"} {
		if gitOut(filepath.Join(base, r), "branch", "--list", "run/r2") != "" || gitOut(filepath.Join(base, r), "ls-remote", "--heads", "origin", "run/r2") != "" {
			t.Errorf("H.1: run/r2 remains in %s", r)
		}
	}
}

// B.4: wait starts a startable row by start-loop (not a serial-only one),
// and READY carries git merge-tree's verdict: clean, then, at a new head,
// the conflicted paths.
func TestWaitLoopMerge(t *testing.T) {
	bo := "# Build order\n\n## Runs\n\n| run | child | after | status | doc |\n|---|---|---|---|---|\n| r3 | — | — | planned | — |\n| r2 | — | — | planned | — |\n\n" +
		"## Briefs\n\n### r3\n\n**Entry:** — · serial (Parallel runs exception 3).\n\n### r2\n\n**Entry:** —\n\nIts prose says it runs serially on `main`; only the Entry mark counts (F13).\n\n## Change log\n\n- 2026-01-01 · rows added\n"
	base, s := loopFixture(t, `{"build_order":"work/build-order.md"}`, bo, "par")
	par, wt := filepath.Join(base, "par"), filepath.Join(base, "t-r2", "par")
	old := waitPoll
	waitPoll = 10 * time.Millisecond
	defer func() { waitPoll = old }()
	// F28: a seen CLOSEOUT with nothing live still lets a startable row start.
	write(t, filepath.Join(par, "work", "plans", "w.md"), strings.Replace(strings.ReplaceAll(waitDoc, "- [ ]", "- [x]"), "Done: y\n- [x] `evidence:`\n\n## 9", "Done: y\n- [ ] `evidence:`\n\n## 9", 1), 0o644)
	gitT(t, par, "add", "work/plans/w.md")
	gitT(t, par, "commit", "-q", "-m", "T U.1: doc")
	gitT(t, par, "push", "-q", "origin", "main")
	inv := filepath.Join(par, "work", "scratch", "executive.md")
	write(t, inv, "# executive t-executive-r0 x started=- progress=- handoff=- doc=work/plans/w.md seen=CLOSEOUT:X.1\n", 0o644)
	write(t, filepath.Join(s, "status-t-r2-architect"), "working", 0o644)
	code, out, _ := call(t, par, "wait", "--timeout", "0")
	if code != exitOK || !regexp.MustCompile(`^OK row r2 running commit=[0-9a-f]+\nOK start-loop r2 ws=wL dir=`+regexp.QuoteMeta(filepath.Join(base, "t-r2"))+` architect=t-r2-architect sid=[0-9a-f-]{36} children=-\n`+timeoutLine+`$`).MatchString(out) {
		t.Fatalf("wait starts r2, not the serial r3: %d %q", code, out)
	}
	if b, _ := os.ReadFile(inv); !strings.HasSuffix(string(b), "\nloop r2 wL "+filepath.Join(base, "t-r2")+" - -\n") {
		t.Errorf("the loop line: %q", b)
	}
	head := func(content string) string {
		write(t, filepath.Join(wt, "f.txt"), content, 0o644)
		gitT(t, wt, "add", "f.txt")
		gitT(t, wt, "commit", "-q", "-m", "T L.1: f")
		gitT(t, wt, "push", "-q", "origin", "run/r2")
		return gitOut(wt, "rev-parse", "HEAD")
	}
	write(t, filepath.Join(s, "status-t-r2-architect"), "done", 0o644)
	h1 := head("loop\n")
	gh(t, s, "o/par", `[{"number":4,"state":"OPEN","headRefOid":"`+h1+`"}]`)
	// F83: the loop's executive idle with a NEXT row in its doc is between a
	// clear and its spawn: no READY.
	write(t, filepath.Join(wt, "work", "plans", "l.md"), waitDoc, 0o644)
	linv := filepath.Join(wt, "work", "scratch", "executive.md")
	write(t, linv, "# executive t-r2-architect x started=- progress=- handoff=- doc=work/plans/l.md\n", 0o644)
	if code, out, _ := call(t, par, "wait", "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("F83: READY while the loop's doc names a NEXT row: %d %q", code, out)
	}
	os.Remove(linv)
	os.Remove(filepath.Join(wt, "work", "plans", "l.md"))
	// D3: the conductor's checkout not clean is the event; the wait starts nothing.
	write(t, filepath.Join(par, "stray.txt"), "", 0o644)
	if _, out, _ := call(t, par, "wait", "--timeout", "0"); out != "READY r2 par#4@"+h1[:7]+" merge-tree par=clean"+readyDirty("r2")+"\n" {
		t.Errorf("READY, clean: %q", out)
	}
	if code, out, _ := call(t, par, "wait", "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("V98: READY told once: %d %q", code, out)
	}
	// V98: a log-only push (work/ files alone) is no new READY.
	write(t, filepath.Join(wt, "work", "log.md"), "a step\n", 0o644)
	gitT(t, wt, "add", "work/log.md")
	gitT(t, wt, "commit", "-q", "-m", "T L.1: log")
	gitT(t, wt, "push", "-q", "origin", "run/r2")
	gh(t, s, "o/par", `[{"number":4,"state":"OPEN","headRefOid":"`+gitOut(wt, "rev-parse", "HEAD")+`"}]`)
	if code, out, _ := call(t, par, "wait", "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("V98: READY on a log-only push: %d %q", code, out)
	}
	write(t, filepath.Join(par, "f.txt"), "main\n", 0o644)
	gitT(t, par, "add", "f.txt")
	gitT(t, par, "commit", "-q", "-m", "T U.2: f")
	gitT(t, par, "push", "-q", "origin", "main")
	h2 := head("loop 2\n")
	gh(t, s, "o/par", `[{"number":4,"state":"OPEN","headRefOid":"`+h2+`"}]`)
	if _, out, _ := call(t, par, "wait", "--timeout", "0"); out != "READY r2 par#4@"+h2[:7]+" merge-tree par=f.txt"+": a conflicted verdict: send it back by loops.md §7, then taco wait"+"\n" {
		t.Errorf("READY at a new head, conflicted: %q", out)
	}
	// F49: a unit held by its usage limit holds only NEXT spawns: READY prints.
	live(t, s, "t-u-9", "w1 w1:p9")
	b, _ := os.ReadFile(inv)
	write(t, inv, string(b)+"U.9 t-u-9 w1:p9 "+coordSID+" par 2026-01-01T00:00:00Z hold:2999-01-01T00:05:00Z 0 - 0\n", 0o644)
	h3 := head("loop 3\n")
	gh(t, s, "o/par", `[{"number":4,"state":"OPEN","headRefOid":"`+h3+`"}]`)
	if code, out, _ := call(t, par, "wait", "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "READY r2 par#4@"+h3[:7]+" ") {
		t.Errorf("F49: READY beside a held unit: %d %q", code, out)
	}
	// V98: a READY told beside a live unit is told once more when none is.
	write(t, inv, string(b), 0o644)
	for i, want := range []string{"READY r2 par#4@" + h3[:7] + " ", timeoutLine} {
		if code, out, _ := call(t, par, "wait", "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, want) {
			t.Errorf("V98: deferred READY, pass %d: %d %q", i, code, out)
		}
	}
	// F84: every pull request merged is MERGED, once and not again while it
	// stands, never ALLWAIT; gh is asked once, not on each pass.
	write(t, inv, string(b), 0o644)
	gh(t, s, "o/par", `[{"number":4,"state":"MERGED","headRefOid":"`+h3+`"}]`)
	os.Remove(filepath.Join(s, "gh.calls"))
	for i := 0; i < 10; i++ {
		if code, out, _ := call(t, par, "wait", "--timeout", "0"); code != exitOK || out != map[bool]string{true: "MERGED r2: the checkout is not clean" + teardownText("r2") + "\n", false: timeoutLine}[i == 0] {
			t.Errorf("F84: pass %d: %d %q", i, code, out)
		}
	}
	if n := strings.Count(readFileT(t, filepath.Join(s, "gh.calls")), "\n"); n != 1 {
		t.Errorf("F84: gh called %d times in ten passes", n)
	}
	ghSeen = map[string]ghAnswer{}
	ghPRs("o/par", "r2")
	ghPRs("o/par", "r2")
	if n := strings.Count(readFileT(t, filepath.Join(s, "gh.calls")), "\n"); n != 2 {
		t.Errorf("F84: an answer is kept 30 s in the process: %d calls", n)
	}
}

// fix3 P.1, live: a How to use that keeps sign-off with the developer in
// words other than "not delegated" ("nothing here delegates it", the line of
// the build order fix3 itself runs under) was read as a delegation, so two
// loop architects waiting on the developer's sign-off never made ALLWAIT.
func TestSignoffDelegated(t *testing.T) {
	bo := filepath.Join(t.TempDir(), "b.md")
	for _, c := range []struct {
		how, brief string
		want       bool
	}{
		{"Sign-off is the developer's, in the architect's chat; nothing here delegates it.", "", false},
		{"Sign-off is the developer's. Nothing here delegates it.", "", false},
		{"Sign-off is not delegated.", "", false},
		{"I sign off each plan myself: do not delegate sign-off.", "", false},
		{"Sign-off is never delegated, and the developer signs each plan off.", "", false},
		{"Sign-off isn't delegated.", "", false},
		{"Sign-off is delegated to each run's architect.", "", true},
		{"A few lines on the table.", "Sign-off is delegated by this brief.", true},
		{"A few lines on the table.", "The developer signs off; nothing in this brief delegates that.", false},
	} {
		write(t, bo, "# B\n\n## How to use\n\n"+c.how+"\n\n## Runs\n\n| run | status | doc |\n|---|---|---|\n| r1 | planned | — |\n\n## Briefs\n\n### r1\n\n**Entry:** none\n\n"+c.brief+"\n", 0o644)
		if got := signoffDelegated(bo, "r1"); got != c.want {
			t.Errorf("How to use %q, brief %q: delegated=%v, want %v", c.how, c.brief, got, c.want)
		}
	}
}

// F15: a merge unit of this checkout rewriting project.json (read mid-way,
// no prefix) is a skipped pass; the refusal (D3): with no unit live, it is
// the ERROR.
func TestLoopProjectJSONMidRewrite(t *testing.T) {
	d := t.TempDir()
	write(t, filepath.Join(d, projectJSON), "{}\n", 0o644)
	loop := "# executive t-executive-r0 started=- progress=- handoff=-\nloop r1 wL " + filepath.Join(d, "t-r1") + " - -\n"
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	write(t, inv, loop+"M-r1 t-m-r1 w1:p9 "+coordSID+" "+filepath.Base(d)+" 2026-12-02T00:00:00Z work 0 - 0\n", 0o644)
	e := &env{stdout: &strings.Builder{}, cwd: d, getenv: os.Getenv}
	if ev, code := loopEvent(e, d, false); ev != "" || code != exitOK {
		t.Errorf("beside a live unit, a skipped pass: %d %q", code, ev)
	}
	write(t, inv, loop, 0o644)
	if ev, code := loopEvent(e, d, true); ev != "ERROR loop r1: no prefix in "+projectJSON || code != exitFail {
		t.Errorf("no unit live: the ERROR: %d %q", code, ev)
	}
}

// V97: a passing network fault on the loop's GitHub read ("Post
// https://api.github.com/graphql: net/http: TLS handshake timeout") is
// retried within the pass before it is an error.
func TestGhRetry(t *testing.T) {
	bin, state := t.TempDir(), t.TempDir()
	write(t, filepath.Join(bin, "gh"), "#!/usr/bin/env bash\n"+
		"n=$(cat \""+state+"/n\" 2>/dev/null || echo 0); echo $((n+1)) > \""+state+"/n\"\n"+
		"[ \"$n\" = 0 ] && { echo 'Post \"https://api.github.com/graphql\": net/http: TLS handshake timeout' >&2; exit 1; }\n"+
		"echo '[]'\n", 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	ghSeen = map[string]ghAnswer{}
	if out, err := ghPRs("o/r", "r1"); err != nil {
		t.Fatalf("one TLS timeout is retried: %v %q", err, out)
	}
}

// V98: an event printed is not printed again while its state stands. A
// conductor that routed a loop's ask re-arms before the loop writes its
// answer: the re-armed wait does not print the same ASK.
func TestWaitAskNotReprinted(t *testing.T) {
	bo := "# Build order\n\n## Runs\n\n| run | prefix | brief | doc | status |\n|---|---|---|---|---|\n| r1 | R | Brief: r1 | — | running |\n"
	base, s := loopFixture(t, `{"build_order":"work/build-order.md"}`, bo, "par")
	par := filepath.Join(base, "par")
	old := waitPoll
	waitPoll = 10 * time.Millisecond
	defer func() { waitPoll = old }()
	write(t, filepath.Join(par, "work", "plans", "w.md"), strings.ReplaceAll(waitDoc, "- [ ]", "- [x]"), 0o644)
	wt := filepath.Join(base, "t-r1", "par")
	gitT(t, par, "worktree", "add", "-q", "-b", "run/r1", wt)
	write(t, filepath.Join(wt, "work", "scratch", "executive.md"), "# executive t-r1-executive-r0 x started=- progress=- handoff=-\n", 0o644)
	write(t, filepath.Join(wt, "work", "plans", "r1-implementation.md"), "signed-off: 2026-12-01\n", 0o644)
	live(t, s, "t-r1-executive-r0", "wL wL:p1")
	write(t, filepath.Join(s, "status-t-r1-executive-r0"), "working", 0o644)
	write(t, filepath.Join(wt, "work", "scratch", "asks", "q1.md"), "ask q1 unit=L.1 blocks=-\n", 0o644)
	write(t, filepath.Join(par, "work", "scratch", "executive.md"), "# executive t-executive-r2 x started=- progress=- cleared=0 refresh=1 handoff=- doc=work/plans/w.md\nloop r1 wL "+filepath.Join(base, "t-r1")+" - -\n", 0o644)
	if _, out, _ := call(t, par, "wait", "--timeout", "0"); !strings.HasPrefix(out, "ASK r1 q1 ") {
		t.Fatalf("the ASK: %q", out)
	}
	if _, out, _ := call(t, par, "wait", "--timeout", "0"); strings.HasPrefix(out, "ASK r1 q1 ") {
		t.Errorf("the ASK acted on, printed again by the re-armed wait: %q", out)
	}
}

// V96: ALLWAIT is told once per set of loops and reasons: a loop that takes
// a turn and settles back to the same wait is not news.
func TestAllwaitOncePerSet(t *testing.T) {
	bo := "# Build order\n\n## Runs\n\n| run | prefix | brief | doc | status |\n|---|---|---|---|---|\n| r1 | R | Brief: r1 | — | running |\n| r2 | R | Brief: r2 | — | running |\n"
	base, s := loopFixture(t, `{"build_order":"work/build-order.md"}`, bo, "par")
	par := filepath.Join(base, "par")
	old := waitPoll
	waitPoll = 10 * time.Millisecond
	defer func() { waitPoll = old }()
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
	wait := func() string {
		t.Helper()
		_, out, _ := call(t, par, "wait", "--timeout", "0")
		return out
	}
	if out := wait(); !strings.HasPrefix(out, "ALLWAIT r1 ") {
		t.Fatalf("the first ALLWAIT: %q", out)
	}
	if out := waitHeld(t, par, nil); out != killedLine {
		t.Fatalf("re-armed: %q", out)
	}
	write(t, filepath.Join(s, "status-t-r1-executive-r0"), "working", 0o644)
	if out := wait(); out != timeoutLine {
		t.Fatalf("r1 at work: %q", out)
	}
	write(t, filepath.Join(s, "status-t-r1-executive-r0"), "idle", 0o644)
	if out := waitHeld(t, par, nil); out != killedLine {
		t.Errorf("the same two loops settled back: ALLWAIT raised again: %q", out)
	}
}

// D10's conductor form: the pause and the resume on main run in each loop
// line's checkout from the caller's pane; a paused loop is no GONE.
func TestPauseConductorLoops(t *testing.T) {
	bo := "# Build order\n\n## Runs\n\n| run | prefix | brief | doc | status |\n|---|---|---|---|---|\n| r1 | R | Brief: r1 | — | running |\n| r2 | R | Brief: r2 | — | running |\n"
	base, s := loopFixture(t, `{"build_order":"work/build-order.md"}`, bo, "par")
	par := filepath.Join(base, "par")
	write(t, filepath.Join(par, "work", "plans", "w.md"), strings.ReplaceAll(waitDoc, "- [ ]", "- [x]"), 0o644)
	sids := map[string]string{"r0": "00000000-0000-4000-8000-000000000000", "r1": "00000000-0000-4000-8000-000000000001", "r2": "00000000-0000-4000-8000-000000000002"}
	inv := "# executive t-executive-r2 " + sids["r0"] + " started=- progress=- cleared=0 refresh=1 handoff=- doc=work/plans/w.md\n"
	for _, r := range []string{"r1", "r2"} {
		wt := filepath.Join(base, "t-"+r, "par")
		gitT(t, par, "worktree", "add", "-q", "-b", "run/"+r, wt)
		write(t, filepath.Join(wt, "work", "scratch", "executive.md"), "# executive t-"+r+"-executive-r0 "+sids[r]+" started=- progress=- handoff=-\n", 0o644)
		write(t, filepath.Join(wt, "work", "plans", r+"-implementation.md"), "signed-off: 2026-12-01\n", 0o644)
		live(t, s, "t-"+r+"-executive-r0", "wL wL:p"+r[1:])
		inv += "loop " + r + " wL " + filepath.Join(base, "t-"+r) + " - -\n"
	}
	write(t, filepath.Join(par, "work", "scratch", "executive.md"), inv, 0o644)
	live(t, s, "t-executive-r2", "w1 w1:p1 "+par)
	t.Setenv("HERDR_PANE_ID", "w1:p9")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	code, out, _ := call(t, par, "spawn", "pause", "executive")
	for _, w := range []string{"OK end t-executive-r2 pane=w1:p1\n", "OK pause executive=t-executive-r2 units=-", "OK end t-r1-executive-r0 pane=wL:p1\n", "OK pause executive=t-r1-executive-r0 units=-", "OK end t-r2-executive-r0 pane=wL:p2\n", "OK pause executive=t-r2-executive-r0 units=-"} {
		if code != exitOK || !strings.Contains(out, w) {
			t.Fatalf("the conductor's pause, %q: %d %q", w, code, out)
		}
	}
	for _, r := range []string{"r1", "r2"} {
		if hd, _ := header(filepath.Join(base, "t-"+r, "par")); hd["paused"] == "" {
			t.Errorf("loop %s not marked: %q", r, hd)
		}
	}
	// The conductor's wait over the paused loops, its own mark gone: no GONE.
	setHeader(par, "paused", "")
	if _, out, _ := call(t, par, "wait", "--timeout", "0"); strings.Contains(out, "GONE") {
		t.Errorf("a paused loop read as GONE: %q", out)
	}
	setHeader(par, "paused", now())
	code, out, _ = call(t, par, "spawn", "resume", "executive")
	for _, w := range []string{"OK spawn t-executive-r2 ", "OK resume executive=t-executive-r2 units=-", "OK spawn t-r1-executive-r0 ", "OK resume executive=t-r1-executive-r0 units=-", "OK spawn t-r2-executive-r0 ", "OK resume executive=t-r2-executive-r0 units=-\n"} {
		if code != exitOK || !strings.Contains(out, w) {
			t.Fatalf("the conductor's resume, %q: %d %q", w, code, out)
		}
	}
	if a := startArgs(t, s); next(a, "--resume") != sids["r2"] {
		t.Errorf("the last loop resumed by its sid: %q", a)
	}
}

// V95: no ALLWAIT while taco next --run names a START the wait can start:
// one loop waits on the developer, row r2 is startable, and the wait starts it.
func TestStartBeforeAllwait(t *testing.T) {
	bo := "# Build order\n\n## Runs\n\n| run | child | after | status | doc |\n|---|---|---|---|---|\n| r1 | — | — | running | — |\n| r2 | — | — | planned | — |\n\n" +
		"## Briefs\n\n### r1\n\n**Entry:** —\n\n### r2\n\n**Entry:** —\n\n## Change log\n\n- 2026-01-01 · rows added\n"
	base, s := loopFixture(t, `{"build_order":"work/build-order.md"}`, bo, "par")
	par := filepath.Join(base, "par")
	old := waitPoll
	waitPoll = 10 * time.Millisecond
	defer func() { waitPoll = old }()
	write(t, filepath.Join(par, "work", "plans", "w.md"), strings.ReplaceAll(waitDoc, "- [ ]", "- [x]"), 0o644)
	gitT(t, par, "add", "work/plans/w.md")
	gitT(t, par, "commit", "-q", "-m", "T U.1: doc")
	gitT(t, par, "push", "-q", "origin", "main")
	wt := filepath.Join(base, "t-r1", "par")
	gitT(t, par, "worktree", "add", "-q", "-b", "run/r1", wt)
	write(t, filepath.Join(wt, "work", "scratch", "executive.md"), "# executive t-r1-executive-r0 x started=- progress=- handoff=-\n", 0o644)
	write(t, filepath.Join(wt, "work", "plans", "r1-implementation.md"), "signed-off: 2026-12-01\n", 0o644)
	live(t, s, "t-r1-executive-r0", "wL wL:p1")
	write(t, filepath.Join(par, "work", "scratch", "executive.md"), "# executive t-executive-r2 x started=- progress=- cleared=0 refresh=1 handoff=- doc=work/plans/w.md\nloop r1 wL "+filepath.Join(base, "t-r1")+" - -\n", 0o644)
	if _, out, _ := call(t, par, "next", "--run"); !strings.Contains(out, "START r2 loop") {
		t.Fatalf("fixture: next --run: %q", out)
	}
	write(t, filepath.Join(s, "status-t-r2-architect"), "working", 0o644)
	_, out, _ := call(t, par, "wait", "--timeout", "0")
	if strings.HasPrefix(out, "ALLWAIT ") || !strings.Contains(out, "OK start-loop r2 ") {
		t.Errorf("one loop waits on the developer and r2 is startable: the wait printed %q", out)
	}
}

// V94: the loop's herdr workspace already gone (workspace_not_found) does
// not stop the teardown: the parent checkout is a git worktree, removed by git.
func TestTeardownWorkspaceGone(t *testing.T) {
	base, s := loopFixture(t, `{"build_order":"work/v0.0.1-build-order.md"}`, "", "par5")
	p := filepath.Join(base, "par5")
	bo := filepath.Join(p, "work", "v0.0.1-build-order.md")
	write(t, bo, "# Build order\n\n## Runs\n\n| run | after | status | doc |\n|---|---|---|---|\n| r5 | — | running | — |\n\n### r5\n\nBrief: r5\n", 0o644)
	gitT(t, p, "add", "-A")
	gitT(t, p, "commit", "-q", "-m", "T P.1")
	gitT(t, p, "push", "-q", "origin", "main")
	if code, out, _ := call(t, p, "start-loop", "r5", "t-executive-r0"); code != exitOK || !strings.HasPrefix(out, "OK start-loop r5 ") {
		t.Fatalf("start: %d %q", code, out)
	}
	// The developer closed the loop's workspace: herdr knows neither it nor
	// its agents; the git worktree is still there.
	os.Remove(filepath.Join(s, "wt.wL"))
	os.Remove(filepath.Join(s, "live", "t-r5-architect"))
	code, out, _ := call(t, p, "teardown", "r5")
	if code != exitOK || out != "OK teardown r5\n" || exists(filepath.Join(base, "t-r5")) {
		t.Errorf("teardown with the workspace gone: %d %q", code, out)
	}
}

// D5 (V56): the clean merge chain is the wait's. A READY whose verdicts are
// clean, on main with nothing live, adds M-<run> to the doc with its
// step-log line, commits, pushes and spawns it; MERGED with the sync pushed
// runs the teardown and pushes the record line. Each other state is the
// event (D3): a unit live, a merge hold, not on main, a failed step, the
// block already there; for MERGED the sync unpushed and a refused teardown.
func TestWaitMergeChain(t *testing.T) {
	bo := "# Build order\n\n## Runs\n\n| run | prefix | brief | doc | status |\n|---|---|---|---|---|\n| r2 | R | Brief: r2 | — | planned |\n"
	base, s := loopFixture(t, `{"build_order":"work/build-order.md"}`, bo, "par")
	par, wt := filepath.Join(base, "par"), filepath.Join(base, "t-r2", "par")
	old := waitPoll
	waitPoll = 10 * time.Millisecond
	defer func() { waitPoll = old }()
	doc := filepath.Join(par, "work", "plans", "w.md")
	ticked := strings.ReplaceAll(waitDoc, "- [ ]", "- [x]")
	write(t, doc, ticked, 0o644)
	gitT(t, par, "add", "work/plans/w.md")
	gitT(t, par, "commit", "-q", "-m", "T U.1: doc")
	gitT(t, par, "push", "-q", "origin", "main")
	if code, out, _ := call(t, par, "start-loop", "r2", "t-executive-r0"); code != exitOK {
		t.Fatalf("start: %d %q", code, out)
	}
	inv := filepath.Join(par, "work", "scratch", "executive.md")
	hdr := "# executive t-executive-r0 x started=- progress=- handoff=- doc=work/plans/w.md\n"
	setInv := func(extra string) { // the header, the loop line as it stands, then extra
		l := ""
		for _, f := range loopLines(par) {
			l += strings.Join(f, " ") + "\n"
		}
		write(t, inv, hdr+l+extra, 0o644)
	}
	setInv("")
	write(t, filepath.Join(s, "status-t-r2-architect"), "done", 0o644)
	write(t, filepath.Join(wt, "f.txt"), "loop\n", 0o644)
	gitT(t, wt, "add", "f.txt")
	gitT(t, wt, "commit", "-q", "-m", "R L.1: f")
	gitT(t, wt, "push", "-q", "origin", "run/r2")
	h := gitOut(wt, "rev-parse", "HEAD")
	gh(t, s, "o/par", `[{"number":4,"state":"OPEN","headRefOid":"`+h+`"}]`)
	ev := "READY r2 par#4@" + h[:7] + " merge-tree par=clean"
	act := ": start its merge unit M-r2 by loops.md §6, then taco wait"
	again := func() { setLoopSeen(par, "r2", nil) } // each case stands alone, not on V98's once
	wait := func(what, want string) string {
		t.Helper()
		code, out, _ := call(t, par, "wait", "--timeout", "0")
		if want != "" && (code != exitOK || out != want) {
			t.Errorf("%s: %d %q", what, code, out)
		}
		return out
	}

	// D3: a unit live here is the event, told once more when none is.
	live(t, s, "t-u-9", "w1 w1:p9")
	held := "U.9 t-u-9 w1:p9 " + coordSID + " par 2026-01-01T00:00:00Z hold:2999-01-01T00:05:00Z 0 - 0\n"
	setInv(held)
	wait("a unit live", ev+": a unit is live here; the wait starts M-r2 once none is, then taco wait\n")
	// D3: a merge hold is the event.
	write(t, filepath.Join(s, "pane-w9:p1"), "w9 "+par+" claude working", 0o644)
	setInv(holdLines(par, "x", "w9:p1", now()))
	wait("a merge hold", ev+": spawns are held (a usage limit or a merge hold)"+act+"\n")
	setInv("")
	// D3: not on main is the event.
	again()
	gitT(t, par, "checkout", "-q", "-b", "side")
	wait("not on main", ev+": this checkout is not on main"+act+"\n")
	gitT(t, par, "checkout", "-q", "main")
	gitT(t, par, "branch", "-q", "-D", "side")
	// D3: a failed step is its FAIL line, then the event; the block, already
	// in the doc, is the event after it.
	again()
	write(t, filepath.Join(s, "start-fail"), "", 0o644)
	if out := wait("a failed spawn", ""); !strings.HasPrefix(out, "FAIL merge-unit spawn: ") || !strings.HasSuffix(out, "\n"+ev+": the wait's start of M-r2 failed at spawn (the FAIL line above)"+act+"\n") {
		t.Errorf("a failed spawn: %q", out)
	}
	os.Remove(filepath.Join(s, "start-fail"))
	os.Remove(filepath.Join(s, "live", "t-m-r2"))
	setInv("")
	// The block left by a failed spawn is a row like any: the next pass
	// spawns it, READY not told again.
	if out := wait("the left block spawned as its row", ""); !strings.HasPrefix(out, "OK spawn t-m-r2 ") || !strings.HasSuffix(out, "\n"+timeoutLine) {
		t.Errorf("the left block spawned as its row: %q", out)
	}
	os.Remove(filepath.Join(s, "live", "t-m-r2"))
	setInv("")
	write(t, doc, strings.Replace(gitOut(par, "show", "HEAD:work/plans/w.md"), "- [ ] `evidence:`", "- [x] `evidence:`", 1)+"\n", 0o644)
	gitT(t, par, "commit", "-q", "-m", "T U.1: M-r2 ticked", "--", "work/plans/w.md")
	gitT(t, par, "push", "-q", "origin", "main")
	again()
	wait("the block already in the doc", ev+": M-r2 is already in work/plans/w.md"+act+"\n")
	write(t, doc, ticked, 0o644)
	gitT(t, par, "commit", "-q", "-m", "T U.1: M-r2 out", "--", "work/plans/w.md")
	gitT(t, par, "push", "-q", "origin", "main")

	// The act: the block after the last unit block, its step-log line, one
	// commit by name, pushed, and the unit spawned.
	again()
	out := wait("the act", "")
	if !regexp.MustCompile(`^OK spawn t-m-r2 pane=\S+ sid=\S+ repo=par started=\S+ tier=common kickoff=work/scratch/kickoff-M-r2.md baseline=\S+\nOK merge-unit r2 M-r2 commit=[0-9a-f]{7,}\n` + timeoutLine + `$`).MatchString(out) {
		t.Fatalf("the act: %q", out)
	}
	got := gitOut(par, "show", "origin/main:work/plans/w.md")
	if !strings.Contains(got, "- [x] `evidence:`\n\n#### M-r2 Merge loop r2: par#4@"+h[:7]+" (review point)\nTier: common\nAdded by taco wait on "+ev+" (loops.md §6).\n") ||
		!strings.Contains(got, "- [ ] `evidence:`\n\n#### X.1 ") || !strings.Contains(got, "· taco · M-r2 added and spawned by taco wait on READY r2: every merge-tree verdict clean (loops.md §6)") {
		t.Errorf("the doc on origin/main: %q", got)
	}
	if gitOut(par, "log", "-1", "--format=%s") != "Step log: M-r2 added on READY r2 (taco wait)" || gitOut(par, "show", "--name-only", "--format=", "HEAD") != "work/plans/w.md" || unitLine(par, "M-r2") == nil {
		t.Error("one commit by name, and M-r2's line")
	}
	if _, out, _ := call(t, par, "kickoff", "--check"); strings.Contains(out, "FAIL M-r2") {
		t.Errorf("M-r2's block does not read whole: %q", out)
	}

	// MERGED beside the merge unit live: the event, then the teardown once
	// none is.
	gh(t, s, "o/par", `[{"number":4,"state":"MERGED","headRefOid":"`+h+`"}]`)
	write(t, doc, strings.Replace(got, "Done: each pull request MERGED; each board green on its merged main; row r2 closed with its change-log line; the board green here.\n- [ ]", "Done: each pull request MERGED; each board green on its merged main; row r2 closed with its change-log line; the board green here.\n- [x]", 1), 0o644)
	gitT(t, par, "commit", "-q", "-m", "T M-r2: recorded", "--", "work/plans/w.md")
	gitT(t, par, "push", "-q", "origin", "main")
	os.Remove(filepath.Join(s, "live", "t-m-r2"))
	setInv(held)
	wait("MERGED beside a live unit", "MERGED r2: a unit is live here; the wait tears it down once none is, then taco wait\n")
	setInv("")
	gitT(t, par, "commit", "-q", "--allow-empty", "-m", "T M-r2: sync")
	wait("D3: the sync not pushed", "MERGED r2: main holds commits origin/main lacks (the sync is not pushed)"+teardownText("r2")+"\n")
	gitT(t, par, "push", "-q", "origin", "main")
	setLoopSeen(par, "r2", []string{"defer:merged:r2"})
	write(t, filepath.Join(wt, "stray.txt"), "", 0o644)
	if out := wait("D3: a refused teardown", ""); !strings.HasPrefix(out, "FAIL porcelain: "+wt+" is not clean") || !strings.Contains(out, "\nMERGED r2: taco teardown r2 refused (the line above)") {
		t.Errorf("a refused teardown: %q", out)
	}
	os.Remove(filepath.Join(wt, "stray.txt"))
	setLoopSeen(par, "r2", []string{"defer:merged:r2"})
	out = wait("the teardown", "")
	if !regexp.MustCompile(`^OK teardown r2\nOK record Ledger: loop r2 merged and removed commit=[0-9a-f]{7,}\n` + timeoutLine + `$`).MatchString(out) {
		t.Errorf("the teardown: %q", out)
	}
	if exists(filepath.Join(base, "t-r2")) || len(loopLines(par)) != 0 || gitOut(par, "log", "-1", "--format=%s", "origin/main") != "Ledger: loop r2 merged and removed" {
		t.Error("the loop removed, its line gone, the record line pushed")
	}
}
