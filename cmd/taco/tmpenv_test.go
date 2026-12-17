package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// No other test's output depends on how full this machine's /tmp is; this
// runs before TestMain, so the test binary run as taco gets it too.
func init() { tmpUse = func() (uint64, uint64, error) { return 0, 1, nil } }

// A spawned session's tests, builds and tools write where TMPDIR points;
// with none set they write to /tmp, often a tmpfs. The tab carries TMPDIR on
// disk beside CLAUDE_CODE_TMPDIR.
func TestSpawnSetsTMPDIROnDisk(t *testing.T) {
	s := spawnEnv(t)
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	sf := withOrigin(t, spawnFixture(t, t.TempDir(), "spawnfix", ""))
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-C.1.md"), "k\n", 0o644)
	if code, out, _ := call(t, sf, "spawn", "C.1", "common"); code != exitOK {
		t.Fatalf("spawn: %d %q", code, out)
	}
	b, _ := os.ReadFile(filepath.Join(s, "tab.args"))
	if !strings.Contains(string(b), "--env\nTMPDIR="+filepath.Join(cache, "taco")) {
		t.Errorf("the tab sets no TMPDIR under %s: %q", filepath.Join(cache, "taco"), b)
	}
}

// Each spawned session's TMPDIR and CLAUDE_CODE_TMPDIR are one folder of its
// own, named by its session id so its owner can be found, made on disk; and
// it writes no Python bytecode, so a read-only session that imports a script
// leaves no __pycache__ in the tree.
func TestSpawnTempFolderPerSessionNoBytecode(t *testing.T) {
	s := spawnEnv(t)
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	sf := withOrigin(t, spawnFixture(t, t.TempDir(), "spawnfix", ""))
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-C.1.md"), "k\n", 0o644)
	code, out, _ := call(t, sf, "spawn", "C.1", "common")
	m := regexp.MustCompile(` sid=(\S+) `).FindStringSubmatch(out)
	if code != exitOK || m == nil {
		t.Fatalf("spawn: %d %q", code, out)
	}
	d := filepath.Join(cache, "taco", "tmp", m[1][:8])
	b, _ := os.ReadFile(filepath.Join(s, "tab.args"))
	for _, kv := range []string{"TMPDIR=" + d, "CLAUDE_CODE_TMPDIR=" + d, "PYTHONDONTWRITEBYTECODE=1"} {
		if !strings.Contains(string(b), "--env\n"+kv+"\n") {
			t.Errorf("the tab has no %s: %q", kv, b)
		}
	}
	if !isDir(d) {
		t.Errorf("the session's folder %s was not made", d)
	}
}

// A session started by hand from taco session's line gets the temp env a
// spawned one gets: a session id chosen by the line, and one --settings JSON
// (a second would replace the first) holding the role's style and an env
// with TMPDIR and CLAUDE_CODE_TMPDIR in that id's own folder, made on disk,
// and no bytecode. A project's settings env does not set the two (Claude Code
// leaves them out), so the line is the route. A resume keeps its own folder.
func TestSessionHandStartTempEnv(t *testing.T) {
	isolate(t)
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	p := sessionProject(t, sessionsFixture)
	line := regexp.MustCompile(` --(session-id|resume) ([0-9a-f-]{36})\b`)
	for _, c := range []struct{ role, style, resume string }{
		{"executive", "executive", ""},
		{"architect", "architect", ""},
		{"common", "Concise", ""},
		{"executive", "executive", "12345678-1111-4222-8333-444444444444"},
	} {
		args := []string{"session", c.role}
		if c.resume != "" {
			args = append(args, "--resume", c.resume)
		}
		code, out, _ := call(t, p, args...)
		m := line.FindStringSubmatch(out)
		if code != exitOK || m == nil || strings.Count(out, "--settings") != 1 {
			t.Errorf("%v: %d %q", args, code, out)
			continue
		}
		if c.resume != "" && (m[1] != "resume" || m[2] != c.resume || strings.Contains(out, "--session-id")) {
			t.Errorf("%v: not a resume of %s: %q", args, c.resume, out)
		}
		_, js, _ := strings.Cut(out, "--settings '")
		js, _, _ = strings.Cut(js, "'")
		var st struct {
			Env         map[string]string `json:"env"`
			OutputStyle string            `json:"outputStyle"`
		}
		d := filepath.Join(cache, "taco", "tmp", m[2][:8])
		if err := json.Unmarshal([]byte(js), &st); err != nil || st.OutputStyle != c.style || st.Env["TMPDIR"] != d || st.Env["CLAUDE_CODE_TMPDIR"] != d || st.Env["PYTHONDONTWRITEBYTECODE"] != "1" || !isDir(d) {
			t.Errorf("%v: settings %q (%v), want style %s and env in %s", args, js, err, c.style, d)
		}
	}
}

// Spawn and verify each print one WARN naming the use of the filesystem
// holding /tmp when it is past the threshold, and nothing below it.
func TestTmpFullWarns(t *testing.T) {
	defer func(f func() (uint64, uint64, error)) { tmpUse = f }(tmpUse)
	root := t.TempDir()
	write(t, filepath.Join(root, ".claude", "project.json"), `{"stages":[]}`, 0o644)
	gitT(t, root, "init", "-q")
	tmpUse = func() (uint64, uint64, error) { return 6_200_000_000, 7_700_000_000, nil }
	_, out, _ := call(t, root, "verify")
	if !strings.HasPrefix(out, "WARN tmp: the filesystem holding /tmp is 80 % used (6.2 of 7.7 GB, warns from 65 %)") {
		t.Errorf("verify at 80 %%: %q", out)
	}
	spawnEnv(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	sf := withOrigin(t, spawnFixture(t, t.TempDir(), "spawnfix", ""))
	write(t, filepath.Join(sf, "work", "scratch", "kickoff-C.1.md"), "k\n", 0o644)
	if _, out, _ = call(t, sf, "spawn", "C.1", "common"); !strings.HasPrefix(out, "WARN tmp: the filesystem holding /tmp is 80 % used") || !strings.Contains(out, "\nOK spawn ") {
		t.Errorf("spawn at 80 %%: %q", out)
	}
	tmpUse = func() (uint64, uint64, error) { return 2_600_000_000, 7_700_000_000, nil }
	if _, out, _ = call(t, root, "verify"); strings.Contains(out, "WARN") {
		t.Errorf("verify at 34 %%: %q", out)
	}
}
