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

const readyAct = ": start its merge unit by loops.md §6 (a conflicted verdict is a send-back, §7), then taco wait"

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
	expectWait("a partial set is no event", exitFail, timeoutLine)
	gh(t, s, "o/kid", `[{"number":1,"state":"CLOSED","headRefOid":"ccccccc"},{"number":3,"state":"OPEN","headRefOid":"`+kh+`"}]`)
	// F30: READY waits for loops.md §6's merge condition: the loop's session
	// idle or done, no unit line and handoff=- in its own inventory.
	expectWait("F30: a complete set with the loop's session working is no event", exitFail, timeoutLine)
	write(t, filepath.Join(s, "status-t-r1-architect"), "done", 0o644)
	lh0 := filepath.Join(r3, "par", "work", "scratch", "executive.md")
	write(t, lh0, "# executive t-r1-architect x started=- progress=- handoff=t-r1-executive-r1\n", 0o644)
	live(t, s, "t-r1-executive-r1", "wL wL:p8")
	write(t, filepath.Join(s, "status-t-r1-executive-r1"), "working", 0o644)
	expectWait("F30: a handoff standing (its session working) is no event", exitFail, timeoutLine)
	os.Remove(filepath.Join(s, "live", "t-r1-executive-r1"))
	os.Remove(filepath.Join(s, "status-t-r1-executive-r1"))
	write(t, lh0, "# executive t-r1-architect x started=- progress=- handoff=-\nU.1 t-u-1 w1:p3 "+coordSID+" par 2026-01-01T00:00:00Z work 0 - 0\n", 0o644)
	expectWait("F30: a unit line in the loop is no event", exitFail, timeoutLine)
	// F42: a handoff stands only while its session works or asks, so READY
	// fires beside an idle kick-off architect (which the loop's wait ends).
	write(t, lh0, "# executive t-r1-architect x started=- progress=- handoff=t-r1-old-architect\n", 0o644)
	live(t, s, "t-r1-old-architect", "wL wL:p6")
	ready := "READY r1 par#2@" + ph[:7] + " kid#3@" + kh[:7] + " merge-tree par=clean kid=clean" + readyAct + "\n"
	expectWait("a complete set is READY, with merge-tree's verdict", exitOK, ready)
	os.Remove(filepath.Join(s, "live", "t-r1-old-architect"))
	expectWait("F44: a READY comes again while its pull requests stand at the same heads", exitOK, ready)
	if seenOf("r1") != "ready:par#2@"+ph[:7]+",ready:kid#3@"+kh[:7] {
		t.Errorf("<seen>: %q", seenOf("r1"))
	}
	write(t, filepath.Join(s, "status-t-r1-architect"), "working", 0o644)
	expectWait("F44: not once the loop works again", exitFail, timeoutLine)
	// H.2: a second loop asks while r1's READY stands reported.
	r5 := filepath.Join(base, "t-r5")
	gitT(t, base, "init", "-q", filepath.Join(r5, "par"))
	gitT(t, filepath.Join(r5, "par"), "remote", "add", "origin", filepath.Join(base, "o", "par.git"))
	ask := filepath.Join(r5, "par", "work", "scratch", "asks", "a1.md")
	write(t, ask, "ask a1 unit=U.2 blocks=U.3\nneed: the child script takes --x\n", 0o644)
	write(t, filepath.Join(s, "status-t-r5-architect"), "idle", 0o644)
	live(t, s, "t-r5-architect", "wL wL:p9")
	write(t, inv, whdr+"loop r1 wL "+r3+" kid "+seenOf("r1")+"\nloop r5 wL "+r5+" - -\n", 0o644)
	expectWait("H.2: the ask", exitOK, "ASK r5 a1 "+ask+": route it by loops.md §6, then taco wait\n")
	expectWait("H.2: a new event first; r5's READY", exitOK, "READY r5 par#2@"+ph[:7]+" merge-tree par=clean"+readyAct+"\n")
	expectWait("F44: the unanswered ask comes again first", exitOK, "ASK r5 a1 "+ask+": route it by loops.md §6, then taco wait\n")
	write(t, ask, "ask a1\nanswer abc1234\n", 0o644)
	os.Remove(ask)
	write(t, filepath.Join(r5, "par", "work", "scratch", "asks", "a2.md"), "ask a2\nanswer abc1234\n", 0o644)
	expectWait("F44: the ask answered, r5's READY comes again", exitOK, "READY r5 par#2@"+ph[:7]+" merge-tree par=clean"+readyAct+"\n")
	write(t, filepath.Join(s, "status-t-r5-architect"), "working", 0o644)
	expectWait("H.2: an answered ask is no event", exitFail, timeoutLine)
	os.RemoveAll(r5)
	write(t, filepath.Join(s, "status-t-r1-architect"), "done", 0o644)
	write(t, inv, whdr+line, 0o644)
	gh(t, s, "o/kid", `[{"number":3,"state":"MERGED","headRefOid":"`+kh+`"}]`)
	expectWait("a merged child with the parent open is READY", exitOK, "READY r1 par#2@"+ph[:7]+" kid#3@"+kh[:7]+" merge-tree par=clean kid=merged"+readyAct+"\n")
	os.Remove(filepath.Join(s, "gh", "o_par"))
	os.Remove(filepath.Join(s, "gh", "o_kid"))
	write(t, filepath.Join(s, "gh-fail"), "", 0o644)
	expectWait("a failed gh call is an ERROR", exitFail, "ERROR par: gh: HTTP 502\n")
	os.Remove(filepath.Join(s, "gh-fail"))
	write(t, filepath.Join(s, "status-t-r1-architect"), "blocked", 0o644)
	expectWait("blocked at one poll is no event", exitFail, timeoutLine)
	expectWait("blocked at two polls running is BLOCKED", exitOK, "BLOCKED r1 t-r1-architect: record a finding and an OPEN: for the developer by loops.md §6, pressing nothing in t-r1-architect; then taco wait\n")
	expectWait("F44: BLOCKED comes again while blocked", exitOK, "BLOCKED r1 t-r1-architect: record a finding and an OPEN: for the developer by loops.md §6, pressing nothing in t-r1-architect; then taco wait\n")
	write(t, filepath.Join(s, "status-t-r1-architect"), "done", 0o644)
	// F54: the loop's session idle with its own taco wait in the background
	// (its last Stop's background_tasks over "[]") waits on no developer.
	lsid := "22222222-3333-4444-8555-666666666666"
	write(t, lh0, "# executive t-r1-architect "+lsid+" started=- progress=- handoff=-\n", 0o644)
	logRecs(t, filepath.Join(r3, "par"), lsid, stopRec(150), gateRec("pass"))
	expectWait("F54: idle beside its own background wait is no ALLWAIT", exitFail, timeoutLine)
	// R.1 (F21): the architect before any header holds its sid, idle beside
	// its own background review agent, found by its log's herdr SessionStart.
	asid := "33333333-4444-4555-8666-777777777777"
	write(t, lh0, "# executive t-r1-architect x started=- progress=- handoff=-\n", 0o644)
	logRecs(t, filepath.Join(r3, "par"), asid, `{"kind":"herdr","event":"SessionStart","f":{"name":"t-r1-architect"},"t":"`+ts(0)+`"}`, stopRec(150))
	expectWait("R.1: the header-less architect beside its background agent is no ALLWAIT", exitFail, timeoutLine)
	logRecs(t, filepath.Join(r3, "par"), asid, stopRec(2))
	// R.1 (F21): a sign-off the build order's How to use delegates is its
	// architect's, never the developer's.
	bof := filepath.Join(par, "work", "build-order.md")
	bob, _ := os.ReadFile(bof)
	write(t, bof, strings.Replace(string(bob), "## Runs", "## How to use\n\nSign-off is delegated to each run's architect.\n\n## Runs", 1), 0o644)
	noWait := strings.Split(seenOf("r1"), ",") // each check stands alone, not on ALLWAIT's once
	setLoopSeen(par, "r1", slices.DeleteFunc(noWait, func(k string) bool { return k == "-" || strings.HasPrefix(k, "wait:") }))
	expectWait("R.1: a delegated sign-off is no ALLWAIT", exitFail, timeoutLine)
	sgl := filepath.Join(r3, "par", "work", "scratch", "stop-gate.log")
	write(t, sgl, "2026-01-01T00:00:00Z exempt: needs-human the public name\n", 0o644)
	expectWait("R.1: a delegated architect's declared question is the developer's", exitOK, "ALLWAIT r1 t-r1-architect question-or-stop"+allwaitAct+"\n")
	os.Remove(sgl)
	setLoopSeen(par, "r1", slices.DeleteFunc(strings.Split(seenOf("r1"), ","), func(k string) bool { return k == "-" || strings.HasPrefix(k, "wait:") }))
	write(t, bof, strings.Replace(string(bob), "## Runs", "## How to use\n\nSign-off is not delegated.\n\n## Runs", 1), 0o644)
	expectWait("R.1: sign-off not delegated is the developer's", exitOK, "ALLWAIT r1 t-r1-architect sign-off"+allwaitAct+"\n")
	setLoopSeen(par, "r1", slices.DeleteFunc(strings.Split(seenOf("r1"), ","), func(k string) bool { return k == "-" || strings.HasPrefix(k, "wait:") }))
	write(t, bof, string(bob), 0o644)
	write(t, lh0, "# executive t-r1-architect "+lsid+" started=- progress=- handoff=-\n", 0o644)
	logRecs(t, filepath.Join(r3, "par"), lsid, stopRec(2), gateRec("pass"))
	expectWait("F30: every loop done (herdr's unseen idle) and no unit live: ALLWAIT", exitOK, "ALLWAIT r1 t-r1-architect sign-off"+allwaitAct+"\n")
	expectWait("ALLWAIT once", exitFail, timeoutLine)
	if !strings.HasSuffix(seenOf("r1"), ",wait:t-r1-architect") {
		t.Errorf("<seen> after ALLWAIT: %q", seenOf("r1"))
	}
	write(t, filepath.Join(s, "status-t-r1-architect"), "working", 0o644)
	lh := filepath.Join(r3, "par", "work", "scratch", "executive.md")
	write(t, lh, "# executive t-r1-executive-r1 x started=- progress=- cleared=0 refresh=0 handoff=-\n", 0o644)
	expectWait("the loop's current session absent is GONE", exitOK, "GONE r1 t-r1-executive-r1: restart t-r1-executive-r1 by loops.md §8 (taco spawn restart), then taco wait\n")
	expectWait("F44: GONE comes again while not live", exitOK, "GONE r1 t-r1-executive-r1: restart t-r1-executive-r1 by loops.md §8 (taco spawn restart), then taco wait\n")
	live(t, s, "t-r1-executive-r1", "wL wL:p8")
	write(t, filepath.Join(s, "status-t-r1-executive-r1"), "working", 0o644)
	expectWait("F44: not once live", exitFail, timeoutLine)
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
	if code, out, _ = td("r1"); code != exitOK || out != "OK teardown r1\n" {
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
	// route, never on the developer: it comes again, not ALLWAIT.
	ask := filepath.Join(r4, "hw", "par4", "work", "scratch", "asks", "a1.md")
	write(t, ask, "ask a1 unit=U.2 blocks=U.3\nneed: the child script takes --x\n", 0o644)
	askEv := "ASK r2 a1 " + ask + ": route it by loops.md §6, then taco wait\n"
	for _, what := range []string{"the ask", "R.4: a standing ask is no ALLWAIT"} {
		if _, out, _ := call(t, p, "wait", "--timeout", "0"); out != askEv {
			t.Errorf("%s: %q", what, out)
		}
	}
	os.Remove(ask)
	// R.4 (F33), the osbase shape: the parent's pull request open, and two
	// children with no pull request and no commit beyond origin/main.
	gh(t, s, "o/par4", `[{"number":5,"state":"OPEN","headRefOid":"`+h("hw/par4")+`"}]`)
	parOnly := "READY r2 hw/par4#5@" + h("hw/par4")[:7] + " merge-tree hw/par4=clean" + readyAct + "\n"
	for _, what := range []string{"R.4: READY counts only the repos the loop changed", "R.4: the reported READY comes again, not ALLWAIT"} {
		if _, out, _ := call(t, p, "wait", "--timeout", "0"); out != parOnly {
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
	if _, out, _ := call(t, p, "wait", "--timeout", "0"); out != "READY r2 hw/par4#5@"+h("hw/par4")[:7]+" hw/sib4#6@"+h("hw/sib4")[:7]+" tw/repo4#7@"+h("tw/repo4")[:7]+" merge-tree hw/par4=clean hw/sib4=clean tw/repo4=clean"+readyAct+"\n" {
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
	if code != exitFail || !regexp.MustCompile(`^OK row r2 running commit=[0-9a-f]+\nOK start-loop r2 ws=wL dir=`+regexp.QuoteMeta(filepath.Join(base, "t-r2"))+` architect=t-r2-architect sid=[0-9a-f-]{36} children=-\n`+timeoutLine+`$`).MatchString(out) {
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
	if code, out, _ := call(t, par, "wait", "--timeout", "0"); code != exitFail || out != timeoutLine {
		t.Errorf("F83: READY while the loop's doc names a NEXT row: %d %q", code, out)
	}
	os.Remove(linv)
	os.Remove(filepath.Join(wt, "work", "plans", "l.md"))
	if _, out, _ := call(t, par, "wait", "--timeout", "0"); out != "READY r2 par#4@"+h1[:7]+" merge-tree par=clean"+readyAct+"\n" {
		t.Errorf("READY, clean: %q", out)
	}
	if code, out, _ := call(t, par, "wait", "--timeout", "0"); code != exitOK || out != "READY r2 par#4@"+h1[:7]+" merge-tree par=clean"+readyAct+"\n" {
		t.Errorf("F44: READY again, its saved text: %d %q", code, out)
	}
	write(t, filepath.Join(par, "f.txt"), "main\n", 0o644)
	gitT(t, par, "add", "f.txt")
	gitT(t, par, "commit", "-q", "-m", "T U.2: f")
	gitT(t, par, "push", "-q", "origin", "main")
	h2 := head("loop 2\n")
	gh(t, s, "o/par", `[{"number":4,"state":"OPEN","headRefOid":"`+h2+`"}]`)
	if _, out, _ := call(t, par, "wait", "--timeout", "0"); out != "READY r2 par#4@"+h2[:7]+" merge-tree par=f.txt"+readyAct+"\n" {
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
	// F84: every pull request merged is MERGED, once and again while it
	// stands, never ALLWAIT; gh is asked once, not on each pass.
	write(t, inv, string(b), 0o644)
	gh(t, s, "o/par", `[{"number":4,"state":"MERGED","headRefOid":"`+h3+`"}]`)
	os.Remove(filepath.Join(s, "gh.calls"))
	for i := 0; i < 10; i++ {
		if code, out, _ := call(t, par, "wait", "--timeout", "0"); code != exitOK || out != "MERGED r2: taco teardown r2, then taco wait\n" {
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
