package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// taco spawn <unit> reads the unit's block before its kickoff, and refuses
// one that does not read whole with the line to write: a block added
// mid-run with an untyped Entry:, a Writes: mid-line, a template's pass
// with no block of its own.
func TestSpawnRefusesBlock(t *testing.T) {
	s := spawnEnv(t)
	sf := withOrigin(t, planProject(t, planFixture))
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=abc1234\n", 0o644)
	doc := filepath.Join(sf, "work", "plans", "t.md")
	for _, c := range []struct{ name, from, to, unit, want string }{
		{"a block added mid-run, its Entry: in words", "### Phase 2", "#### P.4 Added\nTier: common · Entry: when the API is up.\nWrites: a.md\nDone: x.\n- [ ] `evidence:`\n\n### Phase 2", "P.4",
			"FAIL P.4 gate: `Tier: common · Entry: when the API is up.` holds nothing taco reads: write `Entry: <condition>; …` with each condition one of: <id> ticked, ask <id> answered, run <run> merged, findings resolved, none\n"},
		{"a Writes: mid-line", "Session: /implement in this checkout (main).\n- **Writes:** `docs/a.md`; b.md\n", "- **Session:** /implement in this checkout (main). **Writes:** `docs/a.md`; b.md\n", "P.2",
			"FAIL P.2 writes: `- **Session:** /implement in this checkout (main). **Writes:** `docs/a.md`; b.md` has its Writes: mid-line, where no reader takes it: write `Writes: <paths>` on a line of its own\n"},
		{"a template's pass with no block", "### Phase 2", "#### I.n Pass\nTier: common · Entry: P.1 ticked.\nWrites: a.md\nDone: x.\n- [ ] `evidence:`\n\n### Phase 2", "I.1",
			"FAIL I.1 template: no block `#### I.1`: copy `#### I.n`'s lines under `#### I.1 <title>`, with its own tick line\n"},
	} {
		write(t, doc, strings.Replace(planFixture, c.from, c.to, 1), 0o644)
		code, out, _ := call(t, sf, "spawn", c.unit, "common")
		if code != exitFail || !strings.HasPrefix(out, c.want) || !strings.Contains(out, "FAIL block pane=- sid=-: "+c.unit+" in work/plans/t.md does not read whole") {
			t.Errorf("%s: %d %q\nwant %q", c.name, code, out, c.want)
		}
		if exists(filepath.Join(sf, "work", "scratch", "kickoff-"+c.unit+".md")) || exists(filepath.Join(s, "live", "t-"+slugOf(c.unit))) || unitLine(sf, c.unit) != nil {
			t.Errorf("%s: refused, yet a kickoff, session or line was made", c.name)
		}
		reset(t, s, "t-"+slugOf(c.unit)) // so one case's start does not refuse the next
		dropUnitLine(sf, c.unit)
	}
}

// The wait's spawn reaches the same refusal, and tells it once per the
// block's content; the block once written whole is spawned.
func TestWaitRefusesBlock(t *testing.T) {
	d, s := waitFix(t)
	dropUnitLine(d, "U.1")
	os.Remove(filepath.Join(s, "live", "t-u-1"))
	p := filepath.Join(d, "work", "plans", "coord.md")
	bad := strings.Replace(strings.Replace(waitDoc, "- [ ] `evidence:`", "- [x] `evidence:` abc", 1), "Done: y\n- [ ] `evidence:`\n\n#### X.1", "Done: y\n\n#### X.1", 1)
	write(t, p, bad, 0o644)
	want := "FAIL U.2 tick: no \"- [ ] `evidence:`\" line, which taco record ticks: write it as the block's last line\n" +
		"REFUSED U.2: its block in work/plans/coord.md does not read whole: write each FAIL line above into the doc, then taco wait; the wait spawns it once it reads whole\n"
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != want {
		t.Fatalf("first pass: %d %q\nwant %q", code, out, want)
	}
	if code, out := waitCall(t, d, "--timeout", "0"); strings.Contains(out, "REFUSED") || strings.Contains(out, "ERROR") || unitLine(d, "U.2") != nil {
		t.Errorf("second pass told it again or spawned: %d %q", code, out)
	}
	write(t, p, strings.Replace(bad, "Writes: src/\nDone: y\n\n#### X.1", "Writes: src/\nDone: y\nTools: none\n\n#### X.1", 1), 0o644)
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "REFUSED U.2") {
		t.Errorf("a changed block is not told again: %q", out)
	}
	write(t, p, strings.Replace(waitDoc, "- [ ] `evidence:`", "- [x] `evidence:` abc", 1), 0o644)
	if _, out := waitCall(t, d, "--timeout", "0"); !strings.Contains(out, "OK spawn t-u-2 ") {
		t.Errorf("the block read whole is not spawned: %q", out)
	}
}

// A kickoff file rendered for another doc or another executive is rendered
// again; one rendered for this doc and executive (a send-back) is kept.
func TestSpawnStaleKickoff(t *testing.T) {
	s := spawnEnv(t)
	sf := withOrigin(t, planProject(t, planFixture))
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r1 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=abc1234\n", 0o644)
	kf := filepath.Join(sf, "work", "scratch", "kickoff-P.2.md")
	fresh := "You are a `/implement` session for P.2 of work/plans/t.md, in " + sf + " (main); a coordinator session named t-executive-r1 directs it."
	for _, c := range []struct{ name, file string }{
		{"another doc", "You are a `/implement` session for P.2 of work/plans/old.md, in " + sf + " (main); a coordinator session named t-executive-r1 directs it.\n\nstale\n"},
		{"another executive", "You are a `/implement` session for P.2 of work/plans/t.md, in " + sf + " (main); a coordinator session named t-executive-r0 directs it.\n\nstale\n"},
		{"this doc and executive", fresh + "\n\nsent back\n"},
	} {
		write(t, kf, c.file, 0o644)
		reset(t, s, "t-p-2")
		dropUnitLine(sf, "P.2")
		if code, out, _ := call(t, sf, "spawn", "P.2"); code != exitOK {
			t.Fatalf("%s: %d %q", c.name, code, out)
		}
		k := readFileT(t, kf)
		if keep := c.name == "this doc and executive"; keep != (k == c.file) || !strings.HasPrefix(k, fresh+"\n") {
			t.Errorf("%s: kickoff %q", c.name, k)
		}
	}
}
