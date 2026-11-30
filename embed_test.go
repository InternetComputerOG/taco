package taco

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The embedded FS is exactly the tracked files under payload/ and modules/,
// byte for byte, both ways: a dropped all: loses a dotfile, and an untracked
// file would ride in (C15).
func TestPayloadIsTracked(t *testing.T) {
	out, err := exec.Command("git", "ls-files", "-z", "payload", "modules").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	tracked := map[string]bool{}
	for _, f := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		tracked[f] = true
	}
	if len(tracked) < 2 || !tracked["payload/.claude/settings.json"] {
		t.Fatalf("git ls-files listed %d files, without payload/.claude/settings.json", len(tracked))
	}
	embedded := map[string]bool{}
	fs.WalkDir(Payload, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if d.IsDir() {
			return nil
		}
		embedded[p] = true
		got, _ := Payload.ReadFile(p)
		switch disk, err := os.ReadFile(p); {
		case !tracked[p]:
			t.Errorf("%s is embedded and not tracked", p)
		case err != nil || !bytes.Equal(got, disk):
			t.Errorf("%s: the embedded bytes differ from the file (%v)", p, err)
		}
		return nil
	})
	for f := range tracked {
		if !embedded[f] {
			t.Errorf("%s is tracked and not embedded", f)
		}
	}
}
