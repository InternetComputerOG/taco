package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// rowsDoc is a doc of rows, findings above its checklist.
func rowsDoc(findings, rows string) string {
	return "# R\nCommit prefix: `T <unit>: …`\n\n## 4.3 Findings\n\n" + findings + "\n## 6. Checklist\n\n### Phase 1 — one\n\n" + rows + "## 8. Step log\n\n- 2026-01-01 · drafted\n"
}

// rowUnit is a common unit block whose Entry: is entry.
func rowUnit(id, entry string) string {
	return "#### " + id + " Unit " + id + "\nTier: common · Entry: " + entry + "\nWrites: src/\nDone: y\n- [ ] `evidence:`\n\n"
}

// rowsProject is a committed checkout whose header names work/plans/t.md, holding doc.
func rowsProject(t *testing.T, extra, doc string) string {
	t.Helper()
	sf := spawnFixture(t, t.TempDir(), "rows", extra)
	write(t, filepath.Join(sf, "work", "plans", "t.md"), doc, 0o644)
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=-\n", 0o644)
	return sf
}

func expectNext(t *testing.T, sf, what, want string) {
	t.Helper()
	if _, out, _ := call(t, sf, "next"); out != want {
		t.Errorf("%s: next\n got %q\nwant %q", what, out, want)
	}
}

// An ask in Entry: holds its unit with no file and with no answer line;
// the executive's `answer` line releases it at the wait's next pass. An
// unanswered ask's blocks= holds each unit it names, and its answer releases it.
func TestGateAsk(t *testing.T) {
	spawnEnv(t)
	sf := rowsProject(t, "", rowsDoc("", rowUnit("M.1", "ask area answered.")))
	ask := filepath.Join(sf, "work", "scratch", "asks", "area.md")
	expectNext(t, sf, "no ask file", "WAIT M.1: ask area is not answered\n")
	write(t, ask, "ask area unit=R.2 blocks=-\nneed: a field\n", 0o644)
	expectNext(t, sf, "no answer line", "WAIT M.1: ask area is not answered\n")
	if code, out := waitCall(t, sf, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("a unit held on an ask: the wait keeps waiting, no STALL: %d %q", code, out)
	}
	write(t, ask, "ask area unit=R.2 blocks=-\nneed: a field\nanswer abc1234\n", 0o644)
	if _, out := waitCall(t, sf, "--timeout", "0"); !strings.Contains(out, "spawn M.1") { // its spawn tried: no upstream here
		t.Errorf("the answered ask releases M.1 at the next pass: %q", out)
	}

	sf = rowsProject(t, "", rowsDoc("", rowUnit("M.1", "none.")))
	ask = filepath.Join(sf, "work", "scratch", "asks", "zone.md")
	write(t, ask, "ask zone unit=R.2 blocks=X.2,M.1\nneed: a field\n", 0o644)
	expectNext(t, sf, "blocks= names M.1", "WAIT M.1: ask zone is not answered\n")
	write(t, ask, "ask zone unit=R.2 blocks=X.2,M.1\nneed: a field\nanswer abc1234\n", 0o644)
	expectNext(t, sf, "blocks= answered", "NEXT M.1 tier=common\n")
}

// `run <run> merged` holds its unit until the build order's row reads
// closed at origin/main; the wait fetches origin while a unit is so held.
func TestGateRunMerged(t *testing.T) {
	spawnEnv(t)
	sf := rowsProject(t, `{"build_order":"work/build-order.md"}`, rowsDoc("", rowUnit("M.1", "run snap merged.")))
	bo := filepath.Join(sf, "work", "build-order.md")
	table := "# Build order\n\n## Runs\n\n| run | status |\n|---|---|\n| snap | running |\n"
	write(t, bo, table, 0o644)
	gitT(t, sf, "add", "work/build-order.md")
	gitT(t, sf, "commit", "-q", "-m", "order")
	o := filepath.Join(filepath.Dir(sf), "o.git")
	gitT(t, filepath.Dir(sf), "init", "-q", "--bare", o)
	gitT(t, sf, "remote", "add", "origin", o)
	gitT(t, sf, "push", "-q", "origin", "main")
	expectNext(t, sf, "the row running", "WAIT M.1: run snap is not merged\n")
	old := gitT(t, sf, "rev-parse", "origin/main")
	write(t, bo, strings.Replace(table, "running", "closed", 1), 0o644)
	gitT(t, sf, "commit", "-q", "-am", "merge snap")
	gitT(t, sf, "push", "-q", "origin", "main")
	gitT(t, sf, "update-ref", "refs/remotes/origin/main", old)
	expectNext(t, sf, "closed at origin, not yet fetched", "WAIT M.1: run snap is not merged\n")
	if code, out := waitCall(t, sf, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("a unit held on a run's merge: the wait keeps waiting, no STALL: %d %q", code, out)
	}
	expectNext(t, sf, "the wait fetched origin/main's closed row", "NEXT M.1 tier=common\n")
}

// `findings resolved` holds while a route-1 or route-2 finding's outcome
// starts with an opening word (a wrapped line read whole).
func TestGateFindings(t *testing.T) {
	isolate(t)
	open := "- F1 · a · route 1 · resolved in abc\n- F2 · b · route 2 ·\n  open: I.n rewrites the verdict\n- F3 · c · route 3 · the developer's\n"
	sf := rowsProject(t, "", rowsDoc(open, rowUnit("M.1", "findings resolved.")))
	expectNext(t, sf, "F2 open", "WAIT M.1: findings F2 are open\n")
	write(t, filepath.Join(sf, "work", "plans", "t.md"), rowsDoc(strings.Replace(open, "open: I.n rewrites", "fixed in abc: I.n rewrote", 1), rowUnit("M.1", "findings resolved.")), 0o644)
	expectNext(t, sf, "F2 fixed", "NEXT M.1 tier=common\n")
}

// A finding whose outcome routes it to a unit closes when that unit is
// recorded (F3 of ship: the settle unit C.2 recorded, X.1 still held on its
// findings); one routed to no unit, with nothing live, is the executive's to
// clear, so the wait wakes it at once, not at its TIMEOUT.
func TestGateFindingsRouted(t *testing.T) {
	spawnEnv(t)
	f := "- F1 · C.1: a · route 2 · queued for C.2\n- F2 · C.1: b · route 2 · queued for\n  C.2, then X.1\n"
	c2 := strings.Replace(rowUnit("C.2", "none."), "- [ ]", "- [x]", 1)
	x1 := rowUnit("X.1", "C.2 ticked; findings resolved.")
	sf := rowsProject(t, "", rowsDoc(f, c2+x1))
	expectNext(t, sf, "routed to C.2, C.2 recorded", "NEXT X.1 tier=common\n")
	write(t, filepath.Join(sf, "work", "plans", "t.md"), rowsDoc(f, rowUnit("C.2", "none.")+x1), 0o644)
	expectNext(t, sf, "routed to C.2, C.2 not recorded", "NEXT C.2 tier=common\nWAIT X.1: after C.2\n")
	write(t, filepath.Join(sf, "work", "plans", "t.md"), rowsDoc("- F1 · C.1: a · route 2 · queued for a settle pass\n", c2+x1), 0o644)
	expectNext(t, sf, "routed to no unit", "WAIT X.1: findings F1 are open\n")
	want := "STALL: no row can start: WAIT X.1: findings F1 are open: route each open finding to a unit, or set its outcome (ends.md), then taco wait\n"
	if code, out := waitCall(t, sf, "--timeout", "0"); code != exitFail || out != want {
		t.Errorf("findings only the executive clears: the wait wakes it\n got %d %q\nwant %q", code, out, want)
	}
}

const holdRow = "#### C.0 Snap's merge (hold: the conductor)\nThe conductor merges snap.\n- [ ] `evidence:`\n\n"

// A hold row prints AWAIT, holds only the rows whose Entry: names it, and
// takes no HUMAN and no needs-human act; a hold on the developer FAILs.
func TestHoldRow(t *testing.T) {
	spawnEnv(t)
	sf := rowsProject(t, "", rowsDoc("", holdRow+rowUnit("C.1", "none.")+rowUnit("C.2", "C.0 ticked.")))
	expectNext(t, sf, "a later unit not naming it", "AWAIT C.0: the conductor\nNEXT C.1 tier=common\nWAIT C.2: after C.1\n")
	doc := filepath.Join(sf, "work", "plans", "t.md")
	write(t, doc, rowsDoc("", holdRow+rowUnit("C.1", "C.0 ticked.")), 0o644)
	if code, out, _ := call(t, sf, "next"); code != exitFail || out != "AWAIT C.0: the conductor\nWAIT C.1: Entry: C.0 is not ticked\n" {
		t.Errorf("only the hold's row: %d %q", code, out)
	}
	if code, out := waitCall(t, sf, "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("a hold row is no HUMAN and no needs-human: %d %q", code, out)
	}
	write(t, doc, rowsDoc("", strings.Replace(holdRow, "the conductor)", "the developer)", 1)+rowUnit("C.1", "none.")), 0o644)
	if _, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); !strings.Contains(out, "FAIL C.0 gate: `#### C.0 Snap's merge (hold: the developer)` holds on the developer, whose row is a developer row: write it `(developer row)`") {
		t.Errorf("a hold on the developer: %q", out)
	}
	if _, out, _ := call(t, sf, "next"); !strings.HasPrefix(out, "HOLD C.0: ") {
		t.Errorf("a hold on the developer: next %q", out)
	}
}

// A loop whose doc's rows wait on a hold row waits on its <who>, not the
// developer, so ALLWAIT does not name it.
func TestHoldRowNoAllwait(t *testing.T) {
	base, s := loopFixture(t, `{"build_order":"work/build-order.md"}`, "# Build order\n\n## Runs\n\n| run | prefix | brief | doc | status |\n|---|---|---|---|---|\n| r1 | R | Brief: r1 | — | running |\n", "par")
	par := filepath.Join(base, "par")
	old := waitPoll
	waitPoll = 10 * time.Millisecond
	defer func() { waitPoll = old }()
	write(t, filepath.Join(par, "work", "plans", "w.md"), strings.ReplaceAll(waitDoc, "- [ ]", "- [x]"), 0o644)
	wt := filepath.Join(base, "t-r1", "par")
	gitT(t, par, "worktree", "add", "-q", "-b", "run/r1", wt)
	write(t, filepath.Join(wt, "work", "scratch", "executive.md"), "# executive t-r1-executive-r0 x started=- progress=- handoff=- doc=work/plans/r1-implementation.md\n", 0o644)
	write(t, filepath.Join(wt, "work", "plans", "r1-implementation.md"), "signed-off: 2026-12-01\n"+rowsDoc("", holdRow+rowUnit("C.1", "C.0 ticked.")), 0o644)
	live(t, s, "t-r1-executive-r0", "wL wL:p1")
	write(t, filepath.Join(par, "work", "scratch", "executive.md"), "# executive t-executive-r2 x started=- progress=- cleared=0 refresh=1 handoff=- doc=work/plans/w.md\nloop r1 wL "+filepath.Join(base, "t-r1")+" - -\n", 0o644)
	if code, out, _ := call(t, par, "wait", "--timeout", "0"); code != exitOK || out != timeoutLine {
		t.Errorf("a loop held on a hold row is no ALLWAIT: %d %q", code, out)
	}
}

// An executive row before the doc's last is an act, done mid-run and ticked
// by taco record; the last stays the close-out.
func TestExecutiveAct(t *testing.T) {
	spawnEnv(t)
	gate := "#### G.1 Gate A (the executive)\nRead the probe.\n- [ ] `evidence:`\n\n"
	closeout := "#### X.1 Close-out (the executive)\nMeasure.\n- [ ] `evidence:`\n\n"
	doc := rowsDoc("", gate+rowUnit("U.1", "G.1 ticked.")+closeout)
	sf := rowsProject(t, "", doc)
	expectNext(t, sf, "the act first", "ACT G.1\nWAIT U.1: after G.1\nWAIT X.1: after G.1\n")
	if _, out := waitCall(t, sf, "--timeout", "0"); out != "ACT G.1: the executive's act, mid-run: do it by its block, then taco record G.1, then taco wait\n" {
		t.Errorf("the wait's act: %q", out)
	}
	p := filepath.Join(sf, "work", "plans", "t.md")
	write(t, p, strings.Replace(doc, "Read the probe.\n- [ ]", "Read the probe.\n- [x]", 1), 0o644)
	expectNext(t, sf, "the act ticked", "NEXT U.1 tier=common\nWAIT X.1: after U.1\n")
	write(t, p, strings.Replace(strings.Replace(doc, "- [ ]", "- [x]", 2), "Read the probe.\n- [ ]", "Read the probe.\n- [x]", 1), 0o644)
	expectNext(t, sf, "the close-out", "CLOSEOUT X.1\n")
}

// taco record ticks an act and a hold row; the close-out stays the executive's by hand.
func TestRecordActAndHold(t *testing.T) {
	d := coordFix(t, "")
	write(t, filepath.Join(d, "work", "scratch", "executive.md"), "# executive t-executive-r0 x doc=work/plans/coord.md base=-\n", 0o644)
	doc := filepath.Join(d, "work", "plans", "coord.md")
	rows := "#### G.1 Gate (the executive)\nRead.\n- [ ] `evidence:`\n\n" + strings.Replace(holdRow, "C.0", "H.1", 1) + "#### X.1 Close-out (the executive)\nMeasure.\n- [ ] `evidence:`\n\n"
	write(t, doc, strings.Replace(coordDoc, "## 8. Status", rows+"## 8. Status", 1), 0o644)
	gitT(t, d, "commit", "-q", "-am", "T G.1: rows")
	sha := gitT(t, d, "rev-parse", "HEAD") // full: a short one may be all digits, no sha to record
	for _, u := range []string{"G.1", "H.1"} {
		if code, _, errOut := call(t, d, "record", u, "--evidence", sha); strings.Contains(errOut, "executive's row") || code == exitUsage {
			t.Errorf("record %s refused: %d %q", u, code, errOut)
		}
	}
	if code, _, errOut := call(t, d, "record", "X.1", "--evidence", sha); code != exitUsage || !strings.Contains(errOut, "executive's row") {
		t.Errorf("record X.1, the close-out: %d %q", code, errOut)
	}
	if b, _ := os.ReadFile(doc); !strings.Contains(string(b), "Read.\n- [x]") {
		t.Errorf("G.1 not ticked:\n%s", b)
	}
}

// The marks widen to what the docs wrote: `(the executive;` and
// `(… the developer's row`.
func TestWidenedMarks(t *testing.T) {
	isolate(t)
	sf := rowsProject(t, "", rowsDoc("", "#### X.1 Close-out (the executive; the pull requests)\nMeasure.\n- [ ] `evidence:`\n\n"))
	expectNext(t, sf, "(the executive;", "CLOSEOUT X.1\n")
	write(t, filepath.Join(sf, "work", "plans", "t.md"), rowsDoc("", "#### X.2 Sign the release (close-out; the developer's row)\nRead.\n- [ ] `evidence:`\n\n"), 0o644)
	expectNext(t, sf, "(… the developer's row", "HUMAN X.2\n")
}
