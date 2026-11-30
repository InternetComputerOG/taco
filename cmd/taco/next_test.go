package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// C45, P35: the first unticked row, its Entry: and its repos' live lines.
func TestNextUnits(t *testing.T) {
	isolate(t)
	sf := planProject(t, planFixture)
	inv := filepath.Join(sf, "work", "scratch", "executive.md")
	hdr := "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=-\n"
	write(t, inv, hdr, 0o644)
	code, out, _ := call(t, sf, "next")
	if code != exitOK || out != "NEXT P.2 tier=quick\nWAIT P.3: after P.2\nWAIT S.1: after P.2\nWAIT X.1: after P.2\n" {
		t.Fatalf("next: %d %q", code, out)
	}
	write(t, inv, hdr+invLine("Q.1", "t-q-1", "planfix"), 0o644)
	if code, out, _ := call(t, sf, "next"); code != exitFail || !strings.HasPrefix(out, "WAIT P.2: unit Q.1 is live in planfix\n") {
		t.Fatalf("a live unit in its repo: %d %q", code, out)
	}
	doc := strings.NewReplacer("- [ ] `evidence:`\n\n#### P.3", "- [x] `evidence:` d\n\n#### P.3", "- [ ] `evidence:`\n\n### Phase 2", "- [x] `evidence:` e\n\n### Phase 2", "Entry: P.3 ticked.", "Entry: P.2 ticked.").Replace(planFixture)
	write(t, filepath.Join(sf, "work", "plans", "t.md"), doc, 0o644)
	write(t, inv, hdr, 0o644)
	if code, out, _ := call(t, sf, "next", "work/plans/t.md"); code != exitOK || out != "NEXT S.1 tier=common\nWAIT X.1: after S.1\n" {
		t.Fatalf("after two ticks: %d %q", code, out)
	}
	doc = strings.Replace(doc, "- [ ] `evidence:`\n\n#### X.1", "- [x] `evidence:` f\n\n#### X.1", 1)
	write(t, filepath.Join(sf, "work", "plans", "t.md"), doc, 0o644)
	if code, out, _ := call(t, sf, "next"); code != exitOK || out != "CLOSEOUT X.1\n" {
		t.Fatalf("the close-out, the developer row non-blocking: %d %q", code, out)
	}
	unmet := strings.Replace(planFixture, "Entry: P.1 ticked.", "Entry: P.3 ticked.", 1)
	write(t, filepath.Join(sf, "work", "plans", "t.md"), unmet, 0o644)
	if code, out, _ := call(t, sf, "next"); code != exitFail || !strings.HasPrefix(out, "WAIT P.2: Entry: P.3 is not ticked\n") {
		t.Fatalf("an Entry: unmet: %d %q", code, out)
	}
}

// repoDoc: a parent unit, a child-only unit (bare names in the parentheses
// after ../kid are the child's), a later unit of each repo, and a unit
// writing both repos, which stays a parent unit.
const repoDoc = "# R\nCommit prefix: `T <unit>: …`\n\n### Phase 1 — one\n\n" +
	"#### A.1 Parent\nTier: common · Entry: signed off.\nWrites: src/\nDone: y\n- [ ] `evidence:`\n\n" +
	"#### C.1 Child\nTier: quick · Entry: signed off.\nWrites: ../kid (main.go, README.md)\nDone: y\n- [ ] `evidence:`\n\n" +
	"#### A.2 Parent again\nTier: common · Entry: A.1 ticked.\nWrites: src/\nDone: y\n- [ ] `evidence:`\n\n" +
	"#### C.2 Child again\nTier: common · Entry: signed off.\nWrites: ../kid/x.go\nDone: y\n- [ ] `evidence:`\n\n" +
	"#### M.1 Both\nTier: common · Entry: signed off.\nWrites: ../kid (a.go); CLAUDE.md\nDone: y\n- [ ] `evidence:`\n\n" +
	"#### X.1 Close-out (the executive)\nDone: y\n- [ ] `evidence:`\n\n## 9. Step log\n\n- 2026-01-01 · drafted\n"

// F31: one live unit per repo, not one in all; a unit whose Writes: lie
// only in a child starts beside a live unit of this repo, in the child.
func TestNextPerRepo(t *testing.T) {
	isolate(t)
	sf := spawnFixture(t, t.TempDir(), "planfix", `{"children": {"kid": "../kid"}}`)
	write(t, filepath.Join(sf, "work", "plans", "t.md"), repoDoc, 0o644)
	inv := filepath.Join(sf, "work", "scratch", "executive.md")
	hdr := "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=-\n"
	write(t, inv, hdr, 0o644)
	want := "NEXT A.1 tier=common\nNEXT C.1 tier=quick cwd=../kid\nWAIT A.2: after A.1\nWAIT C.2: after C.1\nWAIT M.1: after A.1\nWAIT X.1: after A.1\n"
	if code, out, _ := call(t, sf, "next"); code != exitOK || out != want {
		t.Fatalf("both repos startable:\n got %q\nwant %q", out, want)
	}
	write(t, inv, hdr+invLine("A.1", "t-a-1", "planfix"), 0o644)
	want = "WAIT A.1: unit A.1 is live in planfix\nNEXT C.1 tier=quick cwd=../kid\n"
	if code, out, _ := call(t, sf, "next"); code != exitOK || !strings.HasPrefix(out, want) {
		t.Fatalf("the child unit beside a live parent unit: %d\n got %q\nwant %q…", code, out, want)
	}
	write(t, inv, hdr+invLine("A.1", "t-a-1", "planfix")+invLine("C.1", "t-c-1", "kid"), 0o644)
	if code, out, _ := call(t, sf, "next"); code != exitFail || !strings.Contains(out, "WAIT C.1: unit C.1 is live in kid\nWAIT A.2: after A.1\nWAIT C.2: after C.1\n") {
		t.Fatalf("one live unit per repo: %d %q", code, out)
	}
	doc := strings.Replace(repoDoc, "- [ ] `evidence:`\n\n#### C.1", "- [x] `evidence:` d\n\n#### C.1", 1)
	write(t, filepath.Join(sf, "work", "plans", "t.md"), doc, 0o644)
	write(t, inv, hdr+invLine("C.1", "t-c-1", "kid"), 0o644)
	if code, out, _ := call(t, sf, "next"); code != exitOK || !strings.HasPrefix(out, "WAIT C.1: unit C.1 is live in kid\nNEXT A.2 tier=common\nWAIT C.2: after C.1\nWAIT M.1: after A.2\n") {
		t.Fatalf("a parent unit beside a live child unit: %d %q", code, out)
	}
	// An executive or developer row in the middle holds every row after it.
	write(t, inv, hdr, 0o644)
	for _, h := range []string{"#### H.1 Gate (developer row)\nRead.\n- [ ] `evidence:`\n\n", "#### H.1 Close (the executive)\nRead.\n- [ ] `evidence:`\n\n"} {
		write(t, filepath.Join(sf, "work", "plans", "t.md"), strings.Replace(repoDoc, "#### C.1", h+"#### C.1", 1), 0o644)
		if code, out, _ := call(t, sf, "next"); code != exitOK || !strings.HasPrefix(out, "NEXT A.1 tier=common\nWAIT H.1: after A.1\nWAIT C.1: after H.1\n") {
			t.Errorf("a middle gate holds the child unit: %d %q", code, out)
		}
	}
	// A false child-only verdict is the dangerous one: any word that is not
	// a path under the child keeps a unit here.
	for _, w := range []string{"../kid/README.md (new); this doc §3 (new decisions).", "../kid/x.go, src", "../kid/x.go; Makefile", "../kid (x.go); the ledger",
		"../kid (x.go, and work/ledger.md here)", "../kid (x.go); work/ledger.md", "../kid/x.go; ~/elsewhere/y", "../kidney/x.go", "../kid/../planfix/x.go"} {
		write(t, filepath.Join(sf, "work", "plans", "t.md"), strings.Replace(repoDoc, "Writes: ../kid (main.go, README.md)", "Writes: "+w, 1), 0o644)
		if _, out, _ := call(t, sf, "next"); strings.Contains(out, "C.1 tier=quick cwd=") {
			t.Errorf("Writes: %s stays a parent unit: %q", w, out)
		}
	}
}

// F55: a Parallel: line is a group only when it names this doc's units.
func TestNextGroupLine(t *testing.T) {
	isolate(t)
	sf := planProject(t, strings.Replace(planFixture, "## 6. Checklist\n\n", "## 6. Checklist\n\nParallel: none. Serial: P.2, P.3 · rule 1\n\n", 1))
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=-\n", 0o644)
	if code, out, _ := call(t, sf, "next"); code != exitOK || strings.Contains(out, "GROUP") || !strings.HasPrefix(out, "NEXT P.2 tier=quick\n") {
		t.Errorf("Parallel: none. is no group: %d %q", code, out)
	}
	if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitFail || !strings.Contains(out, "FAIL doc parallel: `Parallel: none. Serial: P.2, P.3 · rule 1` names something other") {
		t.Errorf("kickoff --check passes Parallel: none.: %d %q", code, out)
	}
	write(t, filepath.Join(sf, "work", "plans", "t.md"), strings.Replace(planFixture, "## 6. Checklist\n\n", "## 6. Checklist\n\nParallel: G1 = P.2, P.3 · mechanical: none\n\n", 1), 0o644)
	if code, out, _ := call(t, sf, "next"); code != exitOK || !strings.HasPrefix(out, "GROUP G1 = P.2, P.3\n") {
		t.Errorf("a real group: %d %q", code, out)
	}
	if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitOK {
		t.Errorf("kickoff --check on a real group: %d %q", code, out)
	}
	write(t, filepath.Join(sf, "work", "plans", "t.md"), strings.Replace(planFixture, "## 6. Checklist\n\n", "## 6. Checklist\n\nSerial: P.2, P.3 (then S.1) · rule 1\n\n", 1), 0o644)
	if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitFail || !strings.Contains(out, "FAIL doc serial: `Serial: P.2, P.3 (then S.1) · rule 1` names something other") {
		t.Errorf("kickoff --check passes a Serial: line it cannot read: %d %q", code, out)
	}
}

// serialDoc is r4s2's core: a svc unit and a client unit, Entry: on its own line.
const serialDoc = "# R\nCommit prefix: `T <unit>: …`\n\n## 6. Checklist\n\nSerial: C.1, C.2 · rule 1: C.2's Done starts C.1's server.py\n\n### Phase 1 — svc\n\n" +
	"#### C.1 Server (review point)\nTier: smarter\n\nEntry: signed off.\nWrites: server.py\nDone: y\n- [ ] `evidence:`\n\n### Phase 2 — client\n\n" +
	"#### C.2 Client (review point)\nTier: common\n\nEntry: signed off.\nWrites: ../kid/w.py\nDone: y\n- [ ] `evidence:`\n"

// F56: a later row of another repo waits when a Serial: line or its Entry:
// orders it after an unticked row; with neither it starts beside (F31).
func TestNextSerial(t *testing.T) {
	isolate(t)
	sf := spawnFixture(t, t.TempDir(), "planfix", `{"children": {"kid": "../kid"}}`)
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=-\n", 0o644)
	doc := filepath.Join(sf, "work", "plans", "t.md")
	for _, c := range []struct{ name, doc, want string }{
		{"Serial: C.1, C.2", serialDoc, "NEXT C.1 tier=smarter\nWAIT C.2: Serial: C.1 is not ticked\n"},
		{"C.1 ticked", strings.Replace(serialDoc, "- [ ] `evidence:`\n\n### Phase 2", "- [x] `evidence:` d\n\n### Phase 2", 1), "NEXT C.2 tier=common cwd=../kid\n"},
		{"Entry: on its own line", strings.NewReplacer("Serial: C.1, C.2", "Serial: C.2", "Tier: common\n\nEntry: signed off.", "Tier: common\n\nEntry: C.1 ticked.").Replace(serialDoc), "NEXT C.1 tier=smarter\nWAIT C.2: Entry: C.1 is not ticked\n"},
		{"no order (F31 kept)", strings.Replace(serialDoc, "Serial: C.1, C.2", "Serial: C.2", 1), "NEXT C.1 tier=smarter\nNEXT C.2 tier=common cwd=../kid\n"},
		{"F63: a non-blocking row holds no later member", strings.NewReplacer("Serial: C.1, C.2", "Serial: C.1, D.1, C.2", "### Phase 2", "#### D.1 Developer check (developer row, non-blocking)\nRead.\n- [ ] `evidence:`\n\n### Phase 2").Replace(strings.Replace(serialDoc, "- [ ] `evidence:`\n\n### Phase 2", "- [x] `evidence:` d\n\n### Phase 2", 1)), "NEXT C.2 tier=common cwd=../kid\n"},
	} {
		write(t, doc, c.doc, 0o644)
		if _, out, _ := call(t, sf, "next"); out != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, out, c.want)
		}
	}
	// F63: a Serial: line against doc order over one repo: kickoff --check
	// FAILs it, and wait says STALL at once, not TIMEOUT.
	write(t, doc, strings.NewReplacer("Serial: C.1, C.2", "Serial: C.2, C.1", "../kid/w.py", "w.py").Replace(serialDoc), 0o644)
	if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitFail || !strings.Contains(out, "FAIL doc serial: `Serial: C.2, C.1 · rule 1") {
		t.Errorf("kickoff --check passes a Serial: line out of doc order: %d %q", code, out)
	}
	if code, out, _ := call(t, sf, "wait", "--timeout", "0"); code != exitFail || out != "STALL: no row can start: WAIT C.1: Serial: C.2 is not ticked; WAIT C.2: after C.1: taco stop needs-human \"no row can start: <these WAIT lines>\"\n" {
		t.Errorf("a deadlocked Serial: line: %d %q", code, out)
	}
	// F57: status, like wait, says no row is left only when no loop stands.
	write(t, doc, strings.ReplaceAll(serialDoc, "- [ ] `evidence:`", "- [x] `evidence:` d"), 0o644)
	if _, out, _ := call(t, sf, "status"); !strings.Contains(out, "\nWAIT -: every row is ticked\n") {
		t.Errorf("status, every row ticked: %q", out)
	}
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=-\nloop r1 wL /x - -\n", 0o644)
	if _, out, _ := call(t, sf, "status"); strings.Contains(out, "every row is ticked") || !strings.Contains(out, "\nloop r1 ") {
		t.Errorf("status beside a loop line: %q", out)
	}
}

// r4s5Doc is r4s5 alt's core (F101): S.1 ticked in svc, K.1 in the child,
// X.1 a svc row whose bulleted Entry: and Depends on: name K.1, which the
// Serial: line omits.
const r4s5Doc = "# R\nCommit prefix: `T <unit>: …`\n\n## Direction\n\nSerial: S.1, K.1 · rule 1\n\n## Phase 1: service\n\n" +
	"#### S.1 The service (review point)\n\n- Entry: signed off. Depends on: nothing.\n\nTier: smarter\nWrites: `server.py`\nDone: y\n\n- [x] `evidence:` 7e41639\n\n## Phase 2: client\n\n" +
	"#### K.1 The client (review point)\n\n- Entry: S.1 ticked. Depends on: S.1.\n\nTier: common\nWrites: `../kid/w.py`, `../kid/README.md`\nDone: y\n\n- [ ] `evidence:` K.1\n\n## Close-out\n\n" +
	"#### X.1 Close-out (executive) (review point)\n\n- Entry: S.1 and K.1 ticked. Depends on: K.1.\n\nTier: common\nWrites: `work/plans/t.md`, `work/ledger.md`\nDone: y\n\n- [ ] `evidence:` X.1\n\n## Step log\n\n- 2026-11-26 · drafted\n"

// F101: an id an Entry: or Depends on: names holds its row until ticked, in
// any form of the line and whatever the repos or the Serial: line say.
func TestNextEntryDepends(t *testing.T) {
	isolate(t)
	sf := spawnFixture(t, t.TempDir(), "planfix", `{"children": {"kid": "../kid"}}`)
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=-\n", 0o644)
	doc := filepath.Join(sf, "work", "plans", "t.md")
	for _, c := range []struct{ name, doc string }{
		{"r4s5: a bulleted Entry:", r4s5Doc},
		{"a bold bulleted Entry:", strings.Replace(r4s5Doc, "- Entry: S.1 and K.1 ticked. Depends on: K.1.", "- **Entry:** S.1 and K.1 ticked.", 1)},
		{"Depends on: alone", strings.Replace(r4s5Doc, "- Entry: S.1 and K.1 ticked. Depends on: K.1.", "- Entry: signed off.\n- Depends on: K.1.", 1)},
		{"Depends on: at column 0", strings.Replace(r4s5Doc, "- Entry: S.1 and K.1 ticked. Depends on: K.1.", "Entry: signed off.\nDepends on: `K.1`", 1)},
	} {
		write(t, doc, c.doc, 0o644)
		if _, out, _ := call(t, sf, "next"); out != "NEXT K.1 tier=common cwd=../kid\nWAIT X.1: Entry: K.1 is not ticked\n" {
			t.Errorf("%s: %q", c.name, out)
		}
	}
	// The converse (K.1's 'before Y.1'): next holds it, kickoff --check names the line.
	write(t, doc, strings.Replace(r4s5Doc, "- Entry: S.1 ticked. Depends on: S.1.", "- Entry: every fix unit S.1 adds before X.1 ticked.", 1), 0o644)
	if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitFail || !strings.Contains(out, "FAIL K.1 entry: `- Entry: every fix unit S.1 adds before X.1 ticked.` names X.1, a row after K.1") {
		t.Errorf("kickoff --check passes an Entry: naming a later row: %d %q", code, out)
	}
	write(t, doc, r4s5Doc, 0o644)
	if _, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); strings.Contains(out, " entry: ") {
		t.Errorf("kickoff --check FAILs an Entry: naming earlier rows: %q", out)
	}
}

// boFixture is a build order: a closed run, a target that wants its go:, a
// target that has it, and a row after one still running.
const boFixture = "# BO\n\n## Runs\n\n| run | child | after | status | doc |\n|---|---|---|---|---|\n" +
	"| a | x | — | closed | `a.md` |\n| b | x | a | running | `b.md` |\n| t1 | y | a | planned | — |\n| t2 | z | a | planned | — |\n| c | x | b | planned | — |\n\n" +
	"## Briefs\n\n### t1\n\n**Entry:** a\n\nStartable only once this Entry line carries `go: <date>`.\n\n" +
	"### t2\n\n**Entry:** a · go: 2026-11-20\n\nStartable only once this Entry line carries `go: <date>`.\n\n### c\n\n**Entry:** b\n\nAfter b.\n\n## Change log\n"

// C98: after, status and go:.
func TestNextRuns(t *testing.T) {
	isolate(t)
	sf := spawnFixture(t, t.TempDir(), "bofix", `{"build_order": "work/bo.md"}`)
	write(t, filepath.Join(sf, "work", "bo.md"), boFixture, 0o644)
	code, out, _ := call(t, sf, "next", "--run")
	want := "WAIT t1: no go: <date> on its Entry line, which its brief asks for\nSTART t2 loop\nWAIT c: b is running\n"
	if code != exitOK || out != want {
		t.Fatalf("--run: %d\n got %q\nwant %q", code, out, want)
	}
	write(t, filepath.Join(sf, "work", "bo.md"), strings.Replace(boFixture, "**Entry:** a · go: 2026-11-20", "**Entry:** a", 1), 0o644)
	if code, out, _ := call(t, sf, "next", "--run"); code != exitFail || strings.Contains(out, "START") {
		t.Fatalf("no go: anywhere: %d %q", code, out)
	}
	if code, _, _ := call(t, sf, "next", "--run", "x.md"); code != exitUsage {
		t.Errorf("--run with a doc: %d", code)
	}
}

// F89, F69: the Runs table by header name, columns in any order; a brief
// from its cell, the heading the cell names, or the heading that starts
// with the run's id; no brief is WAIT, never START; START names loop or serial.
func TestNextRunsForms(t *testing.T) {
	isolate(t)
	sf := spawnFixture(t, t.TempDir(), "bofix", `{"build_order": "work/bo.md"}`)
	bo := "# BO\n\n## Runs\n\n| status | run | brief | after | child |\n|---|---|---|---|---|\n" +
		"| closed | a | — | — | x |\n" +
		"| planned | p1 | Entry: a · serial. Builds p1. | a | x |\n" +
		"| planned | p2 | — | a | x |\n" +
		"| planned | p3 | — | a | x |\n" +
		"| planned | p4 | Fourth | a | x |\n" +
		"| planned | p5 | — | a | x |\n" +
		"| planned | q | — | — | x |\n" +
		"| planned | p6 | Brief: p6 | a | x |\n\n" +
		"## Briefs\n\n### p2 — the second run\n\n**Entry:** a\n\nBuilds p2.\n\n" +
		"### Fourth\n\nEntry: a · serial\n\n### p5\n\n- **Entry:** a\n\nStartable once its Entry line carries `go: <date>`.\n\n### qx\n\n**Entry:** —\n\n" +
		"### p6\n\n**Entry:** a\n\nStartable once its Entry line carries `go: <date>`.\n\n## Change log\n"
	write(t, filepath.Join(sf, "work", "bo.md"), bo, 0o644)
	want := "START p1 serial\nSTART p2 loop\nWAIT p3: no brief\nSTART p4 serial\nWAIT p5: no go: <date> on its Entry line, which its brief asks for\nWAIT q: no brief\n" +
		"WAIT p6: no go: <date> on its Entry line, which its brief asks for\n"
	if code, out, _ := call(t, sf, "next", "--run"); code != exitOK || out != want {
		t.Fatalf("--run by header:\n got %q\nwant %q", out, want)
	}
	// start-loop sets the row runTable reads, not one of an earlier table.
	two := "# BO\n\n| run | note |\n|---|---|\n| p2 | x |\n\n## Runs\n\n| run | status |\n|---|---|\n| p2 | planned |\n"
	if nb, ok := setRunRunning(two, "p2", "- c"); !ok || runStatus(nb, "p2") != "running" || !strings.Contains(nb, "| p2 | x |") {
		t.Errorf("setRunRunning beside an earlier table: %v %q", ok, nb)
	}
}

// F89: a build order of real shape (a generalised copy) reads row for row as it
// did by position, and allows what it allowed.
func TestNextRunsRealOrder(t *testing.T) {
	isolate(t)
	b, err := os.ReadFile(filepath.Join("testdata", "v0.0.1-build-order.md"))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := runTable(string(b))
	var got []string
	for _, r := range rows {
		got = append(got, strings.Join([]string{r["run"], r["child"], r["after"], r["status"], r["doc"]}, " | "))
	}
	want := []string{
		"taco | taco-harness, taco-cli | — | closed | `work/plans/taco-implementation.md`",
		"tacodef | taco-harness, taco-cli | taco | closed | `work/plans/tacodef-implementation.md`",
		"cliinit | taco-harness, taco-cli | tacodef | closed | `work/plans/cliinit-implementation.md`",
		"cliboard | taco-harness, taco-cli | cliinit | closed | `work/plans/cliboard-implementation.md`",
		"clirun | taco-harness, taco-cli | cliinit | closed | `work/plans/clirun-implementation.md`",
		"clicorp | taco-harness, taco-cli | cliinit | closed | `work/plans/clicorp-implementation.md`",
		"logging | taco-harness, taco-cli | cliboard, clirun, clicorp | closed | `work/plans/logging-implementation.md`",
		"compare | taco-harness, taco-cli | logging | closed | `work/plans/compare-implementation.md`",
		"coord | taco-harness, taco-cli | compare | running | `work/plans/coord-implementation.md`",
		"tgta | proj-a | coord | planned | —",
		"tgtb | proj-b | coord | planned | —",
		"tgtc | proj-c | coord | planned | —",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("rows:\n got %q\nwant %q", got, want)
	}
	sf := spawnFixture(t, t.TempDir(), "bofix", `{"build_order": "work/bo.md"}`)
	write(t, filepath.Join(sf, "work", "bo.md"), string(b), 0o644)
	w := "WAIT tgta: coord is running; no go: <date> on its Entry line, which its brief asks for\n" +
		"WAIT tgtb: coord is running; no go: <date> on its Entry line, which its brief asks for\n" +
		"WAIT tgtc: coord is running; no go: <date> on its Entry line, which its brief asks for\n"
	if code, out, _ := call(t, sf, "next", "--run"); code != exitFail || out != w {
		t.Fatalf("--run:\n got %q\nwant %q", out, w)
	}
	for _, r := range []string{"tacodef", "cliinit", "logging", "compare", "coord"} {
		if !serialOnly.MatchString(entryLine(briefOf(string(b), r, ""))) {
			t.Errorf("%s reads serial no more", r)
		}
	}
}

// F90: an Entry: in backticks or brackets holds; a child two folders up
// keys by its children root, not "..".
func TestNextEntryAndDeepChild(t *testing.T) {
	isolate(t)
	sf := planProject(t, planFixture)
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=-\n", 0o644)
	for _, e := range []string{"Entry: `P.3` ticked.", "Entry: [P.3]: ticked", "Entry: (P.3)."} {
		write(t, filepath.Join(sf, "work", "plans", "t.md"), strings.Replace(planFixture, "Entry: P.1 ticked.", e, 1), 0o644)
		if _, out, _ := call(t, sf, "next"); !strings.HasPrefix(out, "WAIT P.2: Entry: P.3 is not ticked\n") {
			t.Errorf("%s: %q", e, out)
		}
	}
	base := filepath.Join(t.TempDir(), "a")
	sf = spawnFixture(t, base, "planfix", `{"children": {"kid": "../../ws/kid"}}`)
	os.MkdirAll(filepath.Join(filepath.Dir(base), "ws", "kid"), 0o755)
	repos, _ := unitRepos(sf, &block{lines: []string{"Writes: ../../ws/kid/a.go; CLAUDE.md"}})
	if strings.Join(repos, ",") != "planfix,kid" {
		t.Errorf("unitRepos, a child two folders up: %v", repos)
	}
	hdr := "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=-\n"
	doc := "# R\nCommit prefix: `T <unit>: …`\n\n#### M.1 Both\nTier: common · Entry: signed off.\nWrites: ../../ws/kid/a.go; CLAUDE.md\nDone: y\n- [ ] `evidence:`\n"
	write(t, filepath.Join(sf, "work", "plans", "t.md"), doc, 0o644)
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), hdr+invLine("C.1", "t-c-1", "kid"), 0o644)
	if _, out, _ := call(t, sf, "next"); out != "WAIT M.1: unit C.1 is live in kid\n" {
		t.Errorf("a live unit of a child two folders up: %q", out)
	}
}
