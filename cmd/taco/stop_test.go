package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// C30: stop's contract, nothing written on a usage error.
func TestStopUsage(t *testing.T) {
	isolate(t)
	p := project(t, "")
	if code, out, _ := call(t, p, "stop", "--help"); code != exitOK || !strings.Contains(out, "needs-human <reason>") || !strings.Contains(out, "\n    taco stop unresolved-context <query>") {
		t.Fatalf("--help: %d %q", code, out)
	}
	for _, args := range [][]string{{"stop"}, {"stop", "contract-mismatch", "x"}, {"stop", "needs-human"}} {
		if code, out, _ := call(t, p, args...); code != exitUsage || out != "" {
			t.Errorf("%v: code %d, out %q", args, code, out)
		}
	}
	if _, err := os.Stat(filepath.Join(p, "work")); err == nil {
		t.Fatal("a usage error wrote work/")
	}
}

// C31 and D5: the declaration carries the gate's own fingerprint, the value
// `taco hook stop-gate --fingerprint` prints, with no shell hook involved.
func TestStopDeclares(t *testing.T) {
	isolate(t)
	p := project(t, "")
	write(t, filepath.Join(p, ".gitignore"), "work/scratch/\n", 0o644)
	gitT(t, p, "init", "-q", "-b", "main")
	gitT(t, p, "add", "-A")
	gitT(t, p, "commit", "-q", "-m", "base")
	write(t, filepath.Join(p, "untracked.txt"), "x\n", 0o644)
	_, want, _ := call(t, p, "hook", "stop-gate", "--fingerprint")
	code, out, _ := call(t, p, "stop", "unresolved-context", "which", "port")
	b, _ := os.ReadFile(filepath.Join(p, "work", "scratch", ".stop-reason"))
	if code != exitOK || out != "STOP: unresolved-context which port\n" || len(strings.TrimSpace(want)) != 64 || string(b) != "unresolved-context which port\nfingerprint="+want {
		t.Fatalf("code %d, out %q, file %q, gate %q", code, out, b, want)
	}
}
