package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// AU V53: a record that fails after its first step is not dropped by the
// retry. The record's commit is made to fail where it can (the branch's ref
// held by another writer), then its push (an origin that refuses it): after
// each failure the args file stands; once the fault is gone, the retry lands
// the record, HEAD's doc holds the tick, origin's branch equals HEAD, and only
// then is the args file gone.
func TestAUV53RetryAfterFailedCommit(t *testing.T) {
	d := coordFix(t, "")
	saveYAML(t, d, "U.1", "verdict: GREEN\nchecks: OK verify run=20261124T172110Z-1-146f4d484289\n")
	stubHerdr(t)
	pend := filepath.Join(d, "work", "scratch", "record-U.1.args")
	write(t, pend, "U.1\n", 0o644) // as exit --end --record writes it
	ticked := func() bool {
		return strings.Contains(gitT(t, d, "show", "HEAD:work/plans/coord.md"), "- **Done:** y\n- [x] `evidence:`")
	}
	retry := func() string {
		var buf bytes.Buffer
		retryRecords(&env{strings.NewReader(""), &buf, &buf, d, os.Getenv}, d, "work/plans/coord.md")
		return buf.String()
	}
	lock := filepath.Join(d, ".git", "refs", "heads", "main.lock")
	write(t, lock, "", 0o644)
	if code, out, _ := call(t, d, "record", "U.1"); code != exitFail || !strings.Contains(out, "FAIL commit") {
		t.Fatalf("the commit should fail on the held ref: %d %q", code, out)
	}
	if !exists(pend) || ticked() {
		t.Errorf("after the failed commit: args kept %v, HEAD ticked %v", exists(pend), ticked())
	}
	os.Remove(lock)
	hook := filepath.Join(gitT(t, d, "remote", "get-url", "origin"), "hooks", "pre-receive")
	write(t, hook, "#!/bin/sh\nexit 1\n", 0o755)
	out := retry()
	if !exists(pend) || !ticked() || gitT(t, d, "rev-parse", "origin/main") == gitT(t, d, "rev-parse", "HEAD") {
		t.Errorf("after the refused push: args kept %v, HEAD ticked %v; retry printed %q", exists(pend), ticked(), out)
	}
	os.Remove(hook)
	out = retry()
	if exists(pend) || !ticked() || gitT(t, d, "ls-remote", "origin", "refs/heads/main") != gitT(t, d, "rev-parse", "HEAD")+"\trefs/heads/main" {
		t.Errorf("the retry lands the record and pushes it before its args go: args kept %v, HEAD ticked %v; retry printed %q", exists(pend), ticked(), out)
	}
}
