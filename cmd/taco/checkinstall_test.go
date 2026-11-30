package main

import (
	"strings"
	"testing"
)

func TestCheckInstall(t *testing.T) { // E99, E100: the real payload is the board's run
	gitEnv(t)
	h, _ := fixture(t)
	if code, out, _ := call(t, t.TempDir(), "check-install", "--help"); code != exitOK || !strings.HasPrefix(out, "usage: taco check-install --from <harness>") {
		t.Fatalf("--help: code %d, out %q", code, out)
	}
	for _, args := range [][]string{{}, {"x", "--from", h}, {"--from", h, "--corpus"}} {
		code, out, errOut := call(t, t.TempDir(), append([]string{"check-install"}, args...)...)
		if code != exitUsage || out != "" || !strings.HasPrefix(errOut, "taco check-install: ") {
			t.Errorf("%v: code %d, out %q, err %q", args, code, out, errOut)
		}
	}
	// Each scenario is boarded by this binary's `taco verify`, never the
	// installed verify.sh (the fixture's prints no OK line) and no suite (E99).
	// The fixture harness binds no `taco hook`, so the full boards fail
	// `harness` (the fixture's seed lists no corpus file, so `taco corpus
	// --check` skips); the lean board is green, and only its corpus link fails;
	// the reruns still report changed=0.
	code, out, _ := call(t, t.TempDir(), "check-install", "--from", h)
	if code != exitFail || !strings.HasSuffix(out, "FAIL check-install: 3 findings\n") ||
		!strings.Contains(out, "full: taco verify exited 1: FAIL verify harness log=work/scratch/verify-") ||
		!strings.Contains(out, "--corpus: taco verify exited 1: FAIL verify harness log=work/scratch/verify-") ||
		strings.Contains(out, "lean: taco verify") || !strings.Contains(out, "lean: corpus link: ") ||
		strings.Contains(out, "verify.sh") || strings.Contains(out, "rerun") {
		t.Fatalf("code %d, out:\n%s", code, out)
	}
}
