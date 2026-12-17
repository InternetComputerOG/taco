package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tmpFolder makes session sid's temp folder holding one file, logged under
// root (none when root is ""), its times days old.
func tmpFolder(t *testing.T, sid, root string, days int) string {
	t.Helper()
	e := &env{getenv: os.Getenv}
	p := tmpDir(e, sid)
	if !sessionID.MatchString(sid) {
		p = filepath.Join(sessionTmp(e), sid)
	}
	write(t, filepath.Join(p, "claude-1000", "x", "out.log"), "out\n", 0o600)
	if root != "" {
		write(t, logPath(e, root, sid), `{"event":"SessionStart","root":"`+root+`","sid":"`+sid+`"}`+"\n", 0o644)
	}
	old := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	filepath.WalkDir(p, func(q string, _ os.DirEntry, _ error) error { return os.Chtimes(q, old, old) })
	return p
}

// A session's TMPDIR leaves room for a Unix socket a tool makes under it:
// Chromium's TMPDIR/org.chromium.Chromium.XXXXXX/SingletonSocket must fit in
// 108 bytes with its null, under a home of a usual length (14 bytes).
func TestTmpSocketFits(t *testing.T) {
	home := "/" + strings.Repeat("h", 13)
	e := &env{getenv: func(k string) string { return map[string]string{"HOME": home}[k] }}
	t.Cleanup(func() { os.RemoveAll(filepath.Join(home, ".cache", "taco")) })
	for _, kv := range tmpEnv(e, fakeSID("a")) {
		if d, ok := strings.CutPrefix(kv, "TMPDIR="); ok {
			if s := d + "/org.chromium.Chromium.UooCgo/SingletonSocket"; len(s) > 107 {
				t.Errorf("socket path %d bytes: %s", len(s), s)
			}
		}
	}
}

// fakeSID is a session id whose first eight characters are c repeated.
func fakeSID(c string) string {
	return strings.Repeat(c, 8) + "-2222-4333-8444-555555555555"
}

// taco tidy removes an old folder only within every bound, and names what
// it kept and why.
func TestTidyBounds(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	write(t, filepath.Join(root, projectJSON), `{"prefix": "t"}`, 0o644)
	unit, held, cited, gone, recent, used, nolog, empty, lost, link :=
		fakeSID("a"), fakeSID("b"), fakeSID("c"), fakeSID("d"), fakeSID("e"), fakeSID("f"), fakeSID("1"), fakeSID("2"), fakeSID("3"), fakeSID("4")
	write(t, filepath.Join(root, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- doc=work/plans/t.md\n"+
		"U.1 t-u-1 w1:p3 "+unit+" r 2026-11-24T00:00:00Z work 0 - 0\n"+
		"U.2 t-u-2 w1:p4 "+held+" r 2026-11-24T00:00:00Z hold:2026-12-03T00:00:00Z 0 - 0\n", 0o644)
	write(t, filepath.Join(root, "work", "plans", "t.md"), "evidence: ~/.cache/taco/tmp/"+cited[:8]+"…/out.log\n", 0o644)
	ps := map[string]string{}
	for _, s := range []string{unit, held, cited, gone, used} {
		ps[s] = tmpFolder(t, s, root, 11)
	}
	ps[recent] = tmpFolder(t, recent, root, 2)
	ps[nolog] = tmpFolder(t, nolog, "", 11)
	ps[lost] = tmpFolder(t, lost, filepath.Join(root, "gone"), 11)
	ps[empty] = filepath.Join(sessionTmp(&env{getenv: os.Getenv}), empty) // a whole-sid folder from before tmpDir
	os.MkdirAll(ps[empty], 0o700)
	old := time.Now().Add(-11 * 24 * time.Hour)
	os.Chtimes(ps[empty], old, old)
	shared := tmpFolder(t, "claude-1000", "", 11)
	// A folder outside TACO's tmp, reached by a link named for a session.
	outside := t.TempDir()
	write(t, filepath.Join(outside, "keep.txt"), "mine\n", 0o644)
	ps[link] = filepath.Join(sessionTmp(&env{getenv: os.Getenv}), link)
	if err := os.Symlink(outside, ps[link]); err != nil {
		t.Fatal(err)
	}
	// A live process with its TMPDIR in a folder.
	cmd := exec.Command("sleep", "30")
	cmd.Env = append(os.Environ(), "TMPDIR="+ps[used])
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	// A hand start: its env comes from its settings, its sid only in argv.
	hand := fakeSID("5")
	ps[hand] = tmpFolder(t, hand, root, 11)
	hs := exec.Command("sh", "-c", "sleep 30; true", "claude", "--session-id", hand)
	if err := hs.Start(); err != nil {
		t.Fatal(err)
	}
	defer hs.Process.Kill()

	code, out, _ := call(t, root, "tidy")
	if code != exitOK || !strings.HasPrefix(out, "tmp "+sessionTmp(&env{getenv: os.Getenv})+": removed ") || strings.Count(out, "\n") != 1 {
		t.Fatalf("tidy: %d %q", code, out)
	}
	for sid, want := range map[string]string{
		unit:  "a record of " + root + " holds its sid",
		held:  "a record of " + root + " holds its sid",
		cited: "a doc under " + root + "/work names it",
		used:  "in use by pid",
		hand:  "in use by pid",
		nolog: "no log names its project",
		lost:  "its project " + filepath.Join(root, "gone") + " is gone",
		link:  "not a folder TACO made",
	} {
		if !exists(ps[sid]) {
			t.Errorf("%s was removed; want kept (%s)", sid, want)
		}
		if !strings.Contains(out, filepath.Base(ps[sid])+" ("+want) {
			t.Errorf("%s: no %q in %q", sid, want, out)
		}
	}
	if !exists(filepath.Join(outside, "keep.txt")) || !exists(shared) || !strings.Contains(out, "claude-1000 (not a session's folder)") {
		t.Errorf("a folder outside TACO's tmp or not a session's was touched or not named: %q", out)
	}
	if !exists(ps[recent]) || strings.Contains(out, filepath.Base(ps[recent])) || !strings.HasSuffix(out, "; 1 used within 10 days\n") {
		t.Errorf("a folder used within 10 days is kept and counted, not named: %q", out)
	}
	for _, sid := range []string{gone, empty} {
		if exists(ps[sid]) || !strings.Contains(out, filepath.Base(ps[sid])+" (") {
			t.Errorf("%s was kept or not named: %q", sid, out)
		}
	}
	if !strings.Contains(out, filepath.Base(ps[gone])+" (4 B)") {
		t.Errorf("the size of what went: %q", out)
	}
	if code, out, _ := call(t, root, "tidy", "extra"); code != exitUsage {
		t.Errorf("tidy takes no argument: %d %q", code, out)
	}
}

// A unit's clean end (exit --end) removes its folder; a doc naming it, or
// another line holding its sid, keeps it.
func TestExitEndRemovesTmp(t *testing.T) {
	d := coordFix(t, greenYAML)
	s := stubHerdr(t)
	live(t, s, "t-u-1", "w1 w1:p3")
	p := tmpFolder(t, coordSID, d, 0)
	code, out, _ := call(t, d, "exit", "U.1", "--end")
	if code != exitOK || exists(p) || !strings.Contains(out, "tmp "+filepath.Dir(p)+": removed "+coordSID+" (4 B); kept none\nOK exit U.1 ended=t-u-1\n") {
		t.Fatalf("exit --end: %d %q, folder left %v", code, out, exists(p))
	}

	d = coordFix(t, greenYAML)
	s = stubHerdr(t)
	live(t, s, "t-u-1", "w1 w1:p3")
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	b, _ := os.ReadFile(inv)
	write(t, inv, string(b)+"U.2 t-u-2 w1:p4 "+coordSID+" r 2026-11-24T00:00:00Z hold:2026-12-03T00:00:00Z 0 - 0\n", 0o644)
	p = tmpFolder(t, coordSID, d, 0)
	code, out, _ = call(t, d, "exit", "U.1", "--end")
	if code != exitOK || !exists(p) || !strings.Contains(out, "removed none; kept "+coordSID+" (a record of "+d+" holds its sid)") {
		t.Fatalf("a held line's sid: %d %q, folder left %v", code, out, exists(p))
	}
}
