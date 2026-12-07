package main

// Beside a live unit whose Writes: names the doc: what the executive may
// commit, its step-log line by taco record --note, and the unit's own commit
// of the doc keeping every record that landed meanwhile.

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// docUnitFix is coordFix with U.1's Writes: naming the doc too, U.1 live in
// pane w1:p3, and this session the executive's (w1:p1).
func docUnitFix(t *testing.T) (string, string) {
	t.Helper()
	d := coordFix(t, "")
	s := stubHerdr(t)
	write(t, filepath.Join(d, coordPath), strings.Replace(coordDoc, "- **Writes:** src/; README", "- **Writes:** src/; README; "+coordPath, 1), 0o644)
	gitT(t, d, "commit", "-q", "-am", "T U.1: the doc in its Writes")
	gitT(t, d, "push", "-q", "origin", "main")
	live(t, s, "t-u-1", "w1 w1:p3")
	t.Setenv("HERDR_PANE_ID", "w1:p1")
	return d, s
}

// paneEnv is an env in d for the session in pane, printing to out.
func paneEnv(d, pane string, out *bytes.Buffer) *env {
	return &env{strings.NewReader(""), out, out, d, func(k string) string {
		if k == "HERDR_PANE_ID" {
			return pane
		}
		return os.Getenv(k)
	}}
}

// Beside a live unit only a commit whose every path is a record path its
// Writes: does not name lands; the shared doc's refusal names --note; the
// git commit guard, which passes no paths, refuses any.
func TestCommitBesideLiveUnitRule(t *testing.T) {
	d, _ := docUnitFix(t)
	setJSON(t, d, projectJSON, "build_order", `"work/bo.md"`)
	gitT(t, d, "commit", "-q", "-am", "Step log: a build order")
	write(t, filepath.Join(d, "work", "bo.md"), "# bo\n", 0o644)
	write(t, filepath.Join(d, "src", "g.txt"), "g\n", 0o644)
	write(t, filepath.Join(d, coordPath), readFileT(t, filepath.Join(d, coordPath))+"x\n", 0o644)
	h := gitT(t, d, "rev-parse", "HEAD")
	for _, c := range []struct {
		paths []string
		want  string
	}{
		{[]string{"src/g.txt"}, "unit U.1 is live in " + filepath.Base(d) + ": its exit wants its commit last"},
		{[]string{"work/bo.md", "src/g.txt"}, "beside it only a record path its Writes: does not name commits"},
		{[]string{coordPath}, "its Writes: names " + coordPath + ": taco record --note \"<text>\" lands a step-log line beside it"},
	} {
		if code, _, errOut := call(t, d, append([]string{"commit", "-m", "Step log: x"}, c.paths...)...); code != exitUsage || !strings.Contains(errOut, c.want) || gitT(t, d, "rev-parse", "HEAD") != h {
			t.Errorf("%v: %d %q", c.paths, code, errOut)
		}
	}
	if code, out, errOut := call(t, d, "commit", "-m", "Step log: the build order", "work/bo.md"); code != exitOK || gitT(t, d, "show", "--name-only", "--format=", "HEAD") != "work/bo.md" {
		t.Errorf("the build order beside the unit: %d %q %q", code, out, errOut)
	}
	if r := liveRefusal(&env{getenv: os.Getenv}, d, nil); !strings.Contains(r, "unit U.1 is live in ") {
		t.Errorf("the guard's call, no paths: %q", r)
	}
}

// --note beside the unit's uncommitted doc edit: the commit holds the note
// line alone, under its own subject and trailer, and the disk is left alone;
// with no live unit naming the doc, the disk gets the line too.
func TestRecordNote(t *testing.T) {
	d, s := docUnitFix(t)
	p := filepath.Join(d, coordPath)
	unitLine := "The unit's half-written line."
	write(t, p, strings.Replace(readFileT(t, p), "at the phase end\n", "at the phase end\n"+unitLine+"\n", 1), 0o644)
	before := readFileT(t, p)
	text := "U.1 judged: the note beside a live unit, long enough to be cut in the subject"
	code, out, errOut := call(t, d, "record", "--note", text)
	if code != exitOK || !strings.HasPrefix(out, "OK record --note commit=") || !strings.Contains(out, "the disk waits for U.1") {
		t.Fatalf("--note beside U.1: %d %q %q", code, out, errOut)
	}
	line := "- " + time.Now().UTC().Format("2006-01-02") + " · " + text
	head, _ := blobAt(d, "HEAD", coordPath)
	if !strings.HasSuffix(head, "Trailing prose.\n"+line+"\n") || strings.Contains(head, unitLine) {
		t.Errorf("HEAD holds the note at the step log's end and not the unit's line: %q", head)
	}
	if files := gitT(t, d, "show", "--name-only", "--format=", "HEAD"); files != coordPath {
		t.Errorf("the note's commit holds the doc alone: %q", files)
	}
	if msg := gitT(t, d, "log", "-1", "--format=%B"); !strings.HasPrefix(msg, "Step log: "+string([]rune(text)[:60])+"\n\nTaco-Record: note@") {
		t.Errorf("the subject cut at 60 characters, and the trailer: %q", msg)
	}
	if readFileT(t, p) != before || gitT(t, d, "ls-remote", "origin", "refs/heads/main") != gitT(t, d, "rev-parse", "HEAD")+"\trefs/heads/main" {
		t.Error("the disk left alone, the note pushed")
	}
	if code, _, errOut := call(t, d, "record", "U.1", "--note", "x"); code != exitUsage || !strings.Contains(errOut, "--note <text> alone") {
		t.Errorf("--note with a unit: %d %q", code, errOut)
	}
	os.Remove(filepath.Join(s, "live", "t-u-1"))
	if code, out, errOut := call(t, d, "record", "--note", "after the unit"); code != exitOK || strings.Contains(out, "waits") {
		t.Fatalf("--note with no live unit: %d %q %q", code, out, errOut)
	}
	disk := readFileT(t, p)
	if !strings.Contains(disk, unitLine) || !strings.Contains(disk, line+"\n") || !strings.HasSuffix(disk, " · after the unit\n") {
		t.Errorf("the disk gets both notes and keeps the unit's line: %q", disk)
	}
}

// The unit's taco commit of the doc after a record landed restores the
// record's line first and builds on the HEAD it read, so the line is kept;
// and records racing the unit's commits lose no line on either side.
func TestUnitCommitKeepsRecords(t *testing.T) {
	d, _ := docUnitFix(t)
	p := filepath.Join(d, coordPath)
	if code, out, _ := call(t, d, "record", "--note", "a record before the unit's commit"); code != exitOK {
		t.Fatalf("--note: %d %q", code, out)
	}
	write(t, p, strings.Replace(readFileT(t, p), "at the phase end\n", "at the phase end\nThe unit's line.\n", 1), 0o644)
	var buf bytes.Buffer
	if code := run(paneEnv(d, "w1:p3", &buf), []string{"commit", "-m", "T U.1: its doc", coordPath}); code != exitOK {
		t.Fatalf("the unit's commit of the doc: %d %q", code, buf.String())
	}
	head, _ := blobAt(d, "HEAD", coordPath)
	if !strings.Contains(head, " · a record before the unit's commit\n") || !strings.Contains(head, "The unit's line.\n") || gitT(t, d, "log", "-1", "--format=%s") != "T U.1: its doc" {
		t.Errorf("the unit's commit keeps the record's line and adds its own: %q", head)
	}
	if st := gitT(t, d, "status", "--porcelain", "--", coordPath); st != "" || readFileT(t, p) != head {
		t.Errorf("the doc level with HEAD: %q", st)
	}

	// Racing: the executive's notes (the disk left to the restore) and the
	// unit's mid-file edits each committed as taco commit builds them.
	// The unit commits until every note has landed, so the two interleave.
	const n = 12
	var wg sync.WaitGroup
	fails := make(chan string, 1000)
	notes, units := make(chan struct{}), 0
	wg.Add(2)
	go func() {
		defer wg.Done()
		defer close(notes)
		for i := 0; i < n; i++ {
			time.Sleep(50 * time.Millisecond) // room for the unit's commits between
			var b bytes.Buffer
			if code := run(paneEnv(d, "w1:p1", &b), []string{"record", "--note", fmt.Sprintf("race note %d", i)}); code != exitOK {
				fails <- b.String()
			}
		}
	}()
	go func() {
		defer wg.Done()
		for ; ; units++ {
			select {
			case <-notes:
				return
			default:
			}
			// A unit commits now and then, not in a tight loop: one that does
			// starves a note's bounded retry, which then FAILs (proof C).
			time.Sleep(100 * time.Millisecond)
			b, _ := os.ReadFile(p)
			os.WriteFile(p, []byte(strings.Replace(string(b), "at the phase end\n", fmt.Sprintf("at the phase end\nunit line %d\n", units), 1)), 0o644)
			if _, err := commitFromHead(d, []string{coordPath}, []string{coordPath}, d, fmt.Sprintf("T U.1: line %d\n", units)); err != nil {
				fails <- err.Error()
			}
		}
	}()
	wg.Wait()
	close(fails)
	for f := range fails {
		t.Errorf("a racing write failed: %s", f)
	}
	if err := restore(d, gitT(t, d, "rev-parse", "HEAD"), coordPath); err != nil {
		t.Fatal(err)
	}
	head, _ = blobAt(d, "HEAD", coordPath)
	disk := readFileT(t, p)
	if units < 2 {
		t.Fatalf("the unit committed %d times: no race", units)
	}
	for i := 0; i < max(n, units); i++ {
		ls := []string{fmt.Sprintf(" · race note %d\n", i), fmt.Sprintf("\nunit line %d\n", i)}
		if i >= n {
			ls = ls[1:]
		} else if i >= units {
			ls = ls[:1]
		}
		for _, l := range ls {
			if strings.Count(head, l) != 1 || strings.Count(disk, l) != 1 {
				t.Errorf("%q once at HEAD (%d) and on disk (%d)", l, strings.Count(head, l), strings.Count(disk, l))
			}
		}
	}
	if st := gitT(t, d, "status", "--porcelain", "--", coordPath); st != "" {
		t.Errorf("after the race the doc is level with HEAD: %q", st)
	}
}
