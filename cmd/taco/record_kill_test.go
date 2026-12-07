package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// killAt runs taco record args in d, killed (a panic out of the record) at
// step; the lock goes with the record's open file, as the kernel drops it.
func killAt(t *testing.T, d, step string, args ...string) {
	t.Helper()
	recordHook = func(s string) {
		if s == step {
			panic("killed at " + step)
		}
	}
	defer func() { recordHook = func(string) {} }()
	defer func() {
		if recover() == nil {
			t.Fatalf("the record was not killed at %s", step)
		}
	}()
	call(t, d, append([]string{"record"}, args...)...)
}

// A record killed before its commit lands, and after each step of its tail,
// is finished by the retry: one tick, one done line, one records line, the
// count and due= set once, the branch pushed, the disk level with HEAD and
// the args file gone.
func TestRecordKilledAtEachStep(t *testing.T) {
	for _, step := range []string{"update-ref", "commit", "head", "disk", "cleared", "push", "header", "yaml"} {
		t.Run(step, func(t *testing.T) {
			d, _ := refreshFix(t, phaseDoc(2, 1, "Refresh: yes\n"), "cleared=1")
			setJSON(t, d, projectJSON, "refresh_units", "0")
			pend := filepath.Join(d, "work", "scratch", "record-P.2.args")
			write(t, pend, "P.2\n--evidence\nabc1234\n", 0o644) // as exit leaves it
			killAt(t, d, step, "P.2", "--evidence", "abc1234")
			if !exists(pend) {
				t.Fatal("the args file went with the kill")
			}
			if p, out := retryT(d); len(p) != 0 || !strings.HasPrefix(out, "OK record P.2 commit=") {
				t.Fatalf("the retry: %v %q", p, out)
			}
			recs := filepath.Join("work", "plans", "coord.records.jsonl")
			for name, s := range map[string]string{"HEAD": gitT(t, d, "show", "HEAD:"+coordPath), "disk": readFileT(t, filepath.Join(d, coordPath))} {
				if strings.Count(s, "#### P.2 Unit\nTier: common\nWrites: src/\nDone: y\n- [x] `evidence:` abc1234\n") != 1 || strings.Count(s, " · P.2 · done at ") != 1 || !strings.Contains(s, "\nRefreshed: ") {
					t.Errorf("%s: one tick, one done line, the mark: %q", name, s)
				}
			}
			for name, s := range map[string]string{"HEAD": gitT(t, d, "show", "HEAD:"+recs), "disk": readFileT(t, filepath.Join(d, recs))} {
				if strings.Count(s, `"unit":"P.2"`) != 1 {
					t.Errorf("%s: one records line: %q", name, s)
				}
			}
			if hdr(d, "due") != "phase" || hdr(d, "cleared") != "2" || !strings.HasPrefix(hdr(d, "rec"), "P.2@") {
				t.Errorf("due= and the count once: due=%q cleared=%q rec=%q", hdr(d, "due"), hdr(d, "cleared"), hdr(d, "rec"))
			}
			if gitT(t, d, "ls-remote", "origin", "refs/heads/main") != gitT(t, d, "rev-parse", "HEAD")+"\trefs/heads/main" {
				t.Error("not pushed")
			}
			if st := gitT(t, d, "status", "--porcelain", "--", "work/plans"); st != "" || exists(pend) {
				t.Errorf("the disk level with HEAD (%q), the args gone (%v)", st, exists(pend))
			}
		})
	}
}

// While a live unit's Writes: names the doc, a landed record's tail leaves
// the disk alone and keeps its args file; once the unit's line is gone the
// retry brings the disk up to HEAD and removes them.
func TestRecordDiskWaitsOnLiveUnit(t *testing.T) {
	d := coordFix(t, "")
	s := stubHerdr(t)
	doc := filepath.Join(d, coordPath)
	write(t, doc, strings.Replace(coordDoc, "## 8. Status", "#### U.3 Notes\nTier: common · Entry: signed off.\nWrites: work/plans/coord.md\nDone: y\n- [ ] `evidence:`\n\n## 8. Status", 1), 0o644)
	gitT(t, d, "commit", "-q", "-am", "T U.1: a unit that writes the doc")
	saveYAML(t, d, "U.1", "verdict: GREEN\nchecks: OK verify run=20261124T172110Z-1-146f4d484289\n")
	killAt(t, d, "commit", "U.1")
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	hd, _, _ := strings.Cut(readFileT(t, inv), "\n")
	write(t, inv, hd+"\nU.3 t-u-3 w1:p4 "+coordSID+" "+filepath.Base(d)+" 2026-11-24T00:00:00Z work 0 - 0\n", 0o644)
	live(t, s, "t-u-3", "w1 w1:p4")
	write(t, doc, strings.Replace(readFileT(t, doc), "at the phase end\n", "at the phase end\nThe unit's half-written line\n", 1), 0o644)
	before := readFileT(t, doc)
	pend := filepath.Join(d, "work", "scratch", "record-U.1.args")
	if p, out := retryT(d); len(p) != 1 || !strings.Contains(out, "the disk waits for U.3") || !exists(pend) || readFileT(t, doc) != before {
		t.Errorf("beside U.3 the disk is left alone and the args kept: %v %q", p, out)
	}
	if !strings.Contains(gitT(t, d, "show", "HEAD:"+coordPath), "- **Done:** y\n- [x] `evidence:`") || gitT(t, d, "ls-remote", "origin", "refs/heads/main") != gitT(t, d, "rev-parse", "HEAD")+"\trefs/heads/main" {
		t.Error("the record is at HEAD and pushed")
	}
	dropUnitLine(d, "U.3")
	os.Remove(filepath.Join(s, "live", "t-u-3"))
	if p, out := retryT(d); len(p) != 0 || !strings.HasPrefix(out, "OK record U.1 ") || exists(pend) {
		t.Errorf("once U.3 is gone the retry finishes: %v %q", p, out)
	}
	disk := readFileT(t, doc)
	if !strings.Contains(disk, "- **Done:** y\n- [x] `evidence:`") || !strings.Contains(disk, "at the phase end\nThe unit's half-written line\n") || strings.Count(disk, " · U.1 · done at ") != 1 {
		t.Errorf("the disk caught up, the unit's line kept: %q", disk)
	}
}

// A unit's commit landing on the ref between the record's commit-tree and
// its update-ref makes the record build again on it (a moved ref); a held
// index.lock is waited out by the disk step, whose index entry needs it.
func TestRecordRaces(t *testing.T) {
	d := coordFix(t, "")
	stubHerdr(t)
	saveYAML(t, d, "U.1", "verdict: GREEN\nchecks: OK verify run=20261124T172110Z-1-146f4d484289\n")
	raced := ""
	recordHook = func(s string) {
		if s == "update-ref" && raced == "" {
			write(t, filepath.Join(d, "src", "u.txt"), "u\n", 0o644)
			gitT(t, d, "add", "src/u.txt")
			gitT(t, d, "commit", "-q", "-m", "T U.1: a racing commit")
			raced = gitT(t, d, "rev-parse", "HEAD")
		}
	}
	defer func() { recordHook = func(string) {} }()
	if code, out, errOut := call(t, d, "record", "U.1"); code != exitOK {
		t.Fatalf("record beside a racing commit: %d %q %q", code, out, errOut)
	}
	if gitT(t, d, "rev-parse", "HEAD^") != raced || !strings.Contains(gitT(t, d, "show", "HEAD:"+coordPath), "- [x] `evidence:`") || gitT(t, d, "show", "HEAD:src/u.txt") != "u" {
		t.Errorf("the record built again on the racing commit: %q", gitT(t, d, "log", "--format=%s", "-3"))
	}
	if st := gitT(t, d, "status", "--porcelain", "--", "src", "work/plans"); st != "" {
		t.Errorf("tree after the race: %q", st)
	}

	// L: the main index held while the record runs.
	gitT(t, d, "commit", "-q", "--allow-empty", "-m", "T U.2: review")
	recordHook = func(string) {}
	lock := filepath.Join(d, ".git", "index.lock")
	write(t, lock, "", 0o644)
	go func() { time.Sleep(300 * time.Millisecond); os.Remove(lock) }()
	if code, out, errOut := call(t, d, "record", "U.2", "--evidence", gitT(t, d, "rev-parse", "--short", "HEAD")); code != exitOK {
		t.Fatalf("record under a held index.lock: %d %q %q", code, out, errOut)
	}
	if st := gitT(t, d, "status", "--porcelain", "--", "work/plans"); st != "" || exists(lock) {
		t.Errorf("the index entry set once the lock was gone: %q", st)
	}
}

// A unit's raw commit from a stale disk drops the records line and keeps
// the tick: the record still reads as landed by its trailer, and the retry
// puts the line back, once.
func TestRecordLineDroppedByRawCommit(t *testing.T) {
	d := coordFix(t, "")
	stubHerdr(t)
	saveYAML(t, d, "U.1", "verdict: GREEN\nchecks: OK verify run=20261124T172110Z-1-146f4d484289\n")
	killAt(t, d, "commit", "U.1")
	recs := filepath.Join("work", "plans", "coord.records.jsonl")
	write(t, filepath.Join(d, coordPath), gitT(t, d, "show", "HEAD:"+coordPath)+"\n", 0o644)
	write(t, filepath.Join(d, recs), "", 0o644)
	gitT(t, d, "add", coordPath, recs)
	gitT(t, d, "commit", "-q", "-m", "T U.1: a raw commit")
	if p, out := retryT(d); len(p) != 0 || !strings.HasPrefix(out, "OK record U.1 ") {
		t.Fatalf("the retry: %v %q", p, out)
	}
	h := gitT(t, d, "show", "HEAD:"+coordPath)
	if r := gitT(t, d, "show", "HEAD:"+recs); strings.Count(r, `"unit":"U.1"`) != 1 || strings.Count(h, "- [x] `evidence:`") != 1 || strings.Count(h, " · U.1 · done at ") != 1 {
		t.Errorf("the line back once, the tick and done line once: %q %q", r, h)
	}
	if st := gitT(t, d, "status", "--porcelain", "--", "work/plans"); st != "" {
		t.Errorf("the disk level with HEAD: %q", st)
	}
}
