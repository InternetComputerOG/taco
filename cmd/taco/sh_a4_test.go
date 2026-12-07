package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// configRec is the ConfigChange Claude Code logs in every live session when
// a settings file changes on disk: another process's write, not an act.
func configRec(ago time.Duration) string {
	return `{"kind":"event","event":"ConfigChange","f":{"source":"user_settings"},"t":"` + ts(ago) + `"}`
}

// ship F15: a standing EXTERNAL BLOCK was told again after each ConfigChange
// in the idle unit's log; F10: the same record restarted the stall clock.
func TestSHA4ConfigChangeIsNoAct(t *testing.T) {
	d, s := waitFix(t)
	write(t, filepath.Join(s, "status-t-u-1"), "idle", 0o644)
	resetU1(t, d)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", "verdict: EXTERNAL BLOCK\nblocked_on: usage"))
	if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || !strings.HasPrefix(out, "VERDICT U.1 EXTERNAL BLOCK") {
		t.Fatalf("first VERDICT: %d %q", code, out)
	}
	logRecs(t, d, coordSID, configRec(0))
	for range 2 {
		if code, out := waitCall(t, d, "--timeout", "0"); code != exitOK || out != timeoutLine {
			t.Errorf("F15: a ConfigChange re-told the standing VERDICT: %d %q", code, out)
		}
	}
	// F10: the stall clock is the last record the unit made, not the
	// ConfigChange that touched its log after.
	resetU1(t, d)
	old := time.Now().Add(-4 * time.Hour).UTC().Format(time.RFC3339)
	t.Setenv("GIT_COMMITTER_DATE", old)
	t.Setenv("GIT_AUTHOR_DATE", old)
	gitT(t, d, "commit", "-q", "--allow-empty", "-m", "old")
	l := u1Line(t, d)
	l[5] = time.Now().Add(-4 * time.Hour).UTC().Format("2006-01-02T15:04:05Z")
	setUnitLine(d, "U.1", strings.Join(l, " "))
	logRecs(t, d, coordSID, stopRecAt(2, 4*time.Hour), configRec(0))
	if at := lastAct(&env{getenv: os.Getenv}, d, unitLine(d, "U.1")); time.Since(at) < 3*time.Hour {
		t.Errorf("F10: a ConfigChange restarted the stall clock: last act %s", at)
	}
}

// ship F14: L.1 held on findings whose outcomes read `done:`, a word the
// gate did not know. A finding is open while its outcome is missing or says
// `open` or `queued` and the row it names first is not ticked; any other
// outcome has closed it.
func TestSHA4FindingsOpenByWord(t *testing.T) {
	isolate(t)
	f := "- F1 · a · route 2 · done: noted\n- F2 · b · route 1 · routed and decided\n- F3 · c · route 2 · open: M.1 confirms\n- F4 · d · route 2 · queued for a settle pass\n- F5 · e · route 1\n"
	sf := rowsProject(t, "", rowsDoc(f, rowUnit("M.1", "findings resolved.")))
	expectNext(t, sf, "done and routed close, open and queued hold", "WAIT M.1: findings F3, F4, F5 are open\n")
}

// ship F2: TestWaitFollowsPinMove failed on CI with a LONG: the wait read
// project.json while the pin move rewrote it in place, saw no long_unit,
// and took LONG's 3 h default. taco update's put writes it so a reader sees
// the old file or the new one, never a half.
func TestSHA4PutIsAtomic(t *testing.T) {
	d := t.TempDir()
	in := &inst{target: d}
	b, _ := json.Marshal(map[string]any{"long_unit": 0, "taco": "abc"})
	if err := in.put(projectJSON, b); err != nil {
		t.Fatal(err)
	}
	var done atomic.Bool
	go func() {
		for range 2000 {
			in.put(projectJSON, b)
		}
		done.Store(true)
	}()
	torn := 0
	for !done.Load() {
		if c, h := longUnit(d); c != 0 || h != 0 {
			torn++
		}
	}
	if torn > 0 {
		t.Errorf("F2: %d reads of project.json saw it half-written (long_unit's defaults)", torn)
	}
}
