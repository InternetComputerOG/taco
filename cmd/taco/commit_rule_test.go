package main

// The commit rule by path, through taco commit alone, so each test also runs
// on a build from before the rule: there the executive's record beside a live
// unit, a unit's commit of a records file, a commit under a held lock and a
// review point's push before its review all go the old way.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The audit's cut (testdata/v105.jsonl): the executive, beside the live
// unit F0.W1, tried to commit its own record of the unit's turn, and the
// guard denied it because a unit was live. Its need, replayed at the same
// moment: the executive's taco commit of its ledger line lands, and the
// unit's staged file stays staged and out of the commit.
func TestV105LedgerBesideLiveUnit(t *testing.T) {
	var cut []struct{ Decision, Text string }
	for _, l := range strings.Split(strings.TrimSpace(readFileT(t, filepath.Join("testdata", "v105.jsonl"))), "\n") {
		var r struct{ Decision, Text string }
		if err := json.Unmarshal([]byte(l), &r); err != nil {
			t.Fatal(err)
		}
		cut = append(cut, r)
	}
	m := regexp.MustCompile(`^unit (\S+) is live in `).FindStringSubmatch(cut[1].Text)
	if len(cut) != 2 || !strings.HasPrefix(cut[0].Text, "git commit ") || cut[1].Decision != "deny" || m == nil {
		t.Fatalf("the cut: %+v", cut)
	}
	unit := m[1]
	_, what, _ := strings.Cut(strings.Trim(strings.TrimPrefix(cut[0].Text, `git commit --allow-empty -m "`), `"`), ": ")

	d := coordFix(t, "")
	s := stubHerdr(t)
	doc := strings.NewReplacer("`T <unit>", "`R <unit>", "#### U.1 Probe", "#### "+unit+" Probe").Replace(coordDoc)
	write(t, filepath.Join(d, "work/plans/coord.md"), doc, 0o644)
	gitT(t, d, "commit", "-q", "-am", "R "+unit+": doc")
	gitT(t, d, "push", "-q", "origin", "main")
	write(t, filepath.Join(d, "work", "scratch", "executive.md"), "# executive t-executive-r0 x doc="+"work/plans/coord.md"+" base=-\n"+
		unit+" t-f0-w1 w1:p3 "+coordSID+" "+filepath.Base(d)+" 2026-11-28T16:00:00Z work 0 - 0\n", 0o644)
	live(t, s, "t-f0-w1", "w1 w1:p3")
	t.Setenv("HERDR_PANE_ID", "w1:p1") // the executive's pane

	// The unit's work in flight: a staged file.
	write(t, filepath.Join(d, "src", "a.txt"), "the unit's staged edit\n", 0o644)
	gitT(t, d, "add", "src/a.txt")
	ledger := filepath.Join(d, "work", "ledger.md")
	line := "- 2026-11-28 · " + unit + " · " + what
	write(t, ledger, readFileT(t, ledger)+line+"\n", 0o644)
	code, out, errOut := call(t, d, "commit", "-m", "Step log: "+what, "work/ledger.md")
	if code != exitOK || !strings.Contains(out, " · pushed main\n") {
		t.Fatalf("the executive's ledger line beside live %s: %d %q %q", unit, code, out, errOut)
	}
	if files := gitT(t, d, "show", "--name-only", "--format=", "HEAD"); files != "work/ledger.md" || !strings.Contains(gitT(t, d, "show", "HEAD:work/ledger.md"), line) {
		t.Errorf("the commit holds the ledger line alone: %q", files)
	}
	if st := gitT(t, d, "status", "--porcelain", "--", "src", "work/ledger.md"); st != "M  src/a.txt" {
		t.Errorf("the unit's staged file stays staged, out of the commit: %q", st)
	}
	// A path the unit's Writes: names is still refused.
	write(t, filepath.Join(d, "src", "g.txt"), "g\n", 0o644)
	h := gitT(t, d, "rev-parse", "HEAD")
	if code, _, errOut := call(t, d, "commit", "-m", "Step log: x", "src/g.txt"); code != exitUsage || !strings.Contains(errOut, "unit "+unit+" is live in ") || gitT(t, d, "rev-parse", "HEAD") != h {
		t.Errorf("a Writes: path beside the live unit: %d %q", code, errOut)
	}
}

// In a unit's session a records file is taco's alone, named or inside a
// folder named: refused, nothing done.
func TestCommitRecordsFileRefused(t *testing.T) {
	d := coordFix(t, "")
	stubHerdr(t)
	t.Setenv("HERDR_PANE_ID", "w1:p3") // U.1's pane
	write(t, filepath.Join(d, "work", "plans", "coord.records.jsonl"), "{\"v\":1,\"unit\":\"U.0\"}\n", 0o644)
	h := gitT(t, d, "rev-parse", "HEAD")
	for _, p := range []string{"work/plans/coord.records.jsonl", "work/plans"} {
		if code, _, errOut := call(t, d, "commit", "-m", "T U.1: recs", p); code != exitUsage || !strings.Contains(errOut, "work/plans/coord.records.jsonl is taco's record") || gitT(t, d, "rev-parse", "HEAD") != h {
			t.Errorf("%s in a unit's session: %d %q", p, code, errOut)
		}
	}
}

// git fails at once on a held index.lock; taco commit waits it out.
func TestCommitLockRetry(t *testing.T) {
	d := exitFix(t)
	t.Setenv("HERDR_PANE_ID", "")
	write(t, filepath.Join(d, "src", "b.txt"), "b\n", 0o644)
	lock := filepath.Join(d, ".git", "index.lock")
	write(t, lock, "", 0o644)
	done := make(chan struct{})
	go func() { time.Sleep(300 * time.Millisecond); os.Remove(lock); close(done) }()
	code, out, errOut := call(t, d, "commit", "-m", "T U.1: b", "src/b.txt")
	<-done
	if code != exitOK || gitT(t, d, "log", "-1", "--format=%s") != "T U.1: b" {
		t.Errorf("a commit under a held index.lock: %d %q %q", code, out, errOut)
	}
}

// At a review point the commit is made and boarded, and pushed only once
// the unit's log holds the verifier's SubagentStop: the next call pushes.
func TestCommitReviewPointHold(t *testing.T) {
	d := coordFix(t, "")
	stubHerdr(t)
	write(t, filepath.Join(d, "work", "scratch", "executive.md"), "# executive t-executive-r0 x doc="+"work/plans/coord.md"+" base=-\n"+
		"U.2 t-u-2 w1:p3 "+coordSID+" "+filepath.Base(d)+" 2026-11-24T00:00:00Z work 0 - 0\n", 0o644)
	t.Setenv("HERDR_PANE_ID", "w1:p3")
	pushed := func() bool {
		return gitT(t, d, "ls-remote", "origin", "refs/heads/main") == gitT(t, d, "rev-parse", "HEAD")+"\trefs/heads/main"
	}
	write(t, filepath.Join(d, "src", "r.txt"), "r\n", 0o644)
	code, out, errOut := call(t, d, "commit", "-m", "T U.2: the review's subject", "src/r.txt")
	if code != exitOK || !strings.Contains(out, "not pushed: U.2 is a review point") || !strings.Contains(out, "the next taco commit pushes it") || pushed() || gitT(t, d, "log", "-1", "--format=%s") != "T U.2: the review's subject" {
		t.Fatalf("before the review: committed, boarded, not pushed: %d %q %q", code, out, errOut)
	}
	logRecs(t, d, coordSID, `{"kind":"event","event":"SubagentStop","atype":"verifier","aid":"a1","t":"`+ts(0)+`"}`)
	if code, out, errOut = call(t, d, "commit", "-m", "T U.2: the review's subject", "src/r.txt"); code != exitOK || !strings.HasSuffix(out, " · pushed main\n") || !pushed() {
		t.Errorf("after the review the next call pushes: %d %q %q", code, out, errOut)
	}
}
