package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// F3 (drive C.1): in a "## … Status and step log" section whose "### Step
// log" is followed by "### Test results" with "- " lines, the new line goes
// at the step log's end, not after the results' last bullet.
func TestAddStepLogStopsAtSubsection(t *testing.T) {
	doc := "# d\n\n## 8. Status and step log\n\n### Step log\n\n- a\n- b\n\n### Test results\n\n- r1\n- r2\n\n## 9. Later\n"
	got, ok := addStepLog(strings.Split(doc, "\n"), "- c")
	if want := "# d\n\n## 8. Status and step log\n\n### Step log\n\n- a\n- b\n- c\n\n### Test results\n\n- r1\n- r2\n\n## 9. Later\n"; !ok || strings.Join(got, "\n") != want {
		t.Errorf("the step log's end: %v %q", ok, strings.Join(got, "\n"))
	}
	// A "## 9. Step log" with no subsection keeps its last line.
	got, _ = addStepLog(strings.Split("## 9. Step log\n\n- a\n", "\n"), "- b")
	if strings.Join(got, "\n") != "## 9. Step log\n\n- a\n- b\n" {
		t.Errorf("a plain step log: %q", strings.Join(got, "\n"))
	}
}

// Record refuses beside a live unit; the tick with ids only, the short done
// line at the step log's end, the records line, base= at a review point and
// the Refreshed: rewrite, committed by name with no ledger change, and pushed.
func TestRecord(t *testing.T) {
	d := coordFix(t, "")
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	y1 := "verdict: GREEN\nchecks:\n  - OK verify stages=3 run=20261124T172110Z-1-146f4d484289\n  - taco-cli 2b75284, cdb15e2 · 1234567\nresolved: D-2026-11-24-v001-coord-scope recorded\nfindings:\n  - route 3: the <b> & \"x\" case, left to a later unit\n  - no route named\n"
	write(t, filepath.Join(d, "work", "scratch", "yaml-U.1.md"), y1, 0o644)
	s := stubHerdr(t)
	live(t, s, "t-u-1", "w1 w1:p3")
	if code, _, errOut := call(t, d, "record", "U.1"); code != exitUsage || !strings.Contains(errOut, "unit U.1 is live in this checkout's cwd") {
		t.Fatalf("beside a live unit: %d %q", code, errOut)
	}
	pend := filepath.Join(d, "work", "scratch", "record-U.1.args")
	if exists(pend) {
		t.Errorf("a record of the live unit itself is not left pending")
	}
	// U.9 live here: a unit that never ran (no yaml, no --evidence) leaves no
	// pending file.
	keep := string(must(os.ReadFile(inv)))
	hdr, _, _ := strings.Cut(keep, "\n")
	write(t, inv, hdr+"\nU.9 t-u-1 w1:p3 "+coordSID+" "+filepath.Base(d)+" 2026-11-24T00:00:00Z work 0 - 0\n", 0o644)
	if code, _, errOut := call(t, d, "record", "U.2"); code != exitUsage || !strings.Contains(errOut, "no work/scratch/yaml-U.2.md") || exists(filepath.Join(d, "work", "scratch", "record-U.2.args")) {
		t.Fatalf("a refused record of a unit with no yaml: %d %q", code, errOut)
	}
	write(t, inv, keep, 0o644)
	// Ended by hand, its line kept; a gone session is not live.
	os.Remove(filepath.Join(s, "live", "t-u-1"))
	head := gitT(t, d, "rev-parse", "--short", "HEAD")
	own := ownRow(t, d)
	code, out, errOut := call(t, d, "record", "U.1", "--outside", "x.go", "--log", "judged", "--sid", coordSID)
	if code != exitOK || !strings.HasPrefix(out, "OK record U.1 commit=") || !strings.HasSuffix(out, " next=U.2 · taco log U.1\n") {
		t.Fatalf("record U.1: %d %q %q", code, out, errOut)
	}
	doc := string(must(os.ReadFile(filepath.Join(d, "work", "plans", "coord.md"))))
	date := time.Now().UTC().Format("2006-01-02")
	tick := "- [x] `evidence:` 20261124T172110Z-1-146f4d484289 · 2b75284 · cdb15e2 · D-2026-11-24-v001-coord-scope · " + own + "\n"
	if !strings.Contains(doc, "- **Done:** y\n"+tick) {
		t.Errorf("the tick, ids only (no all-digit token): %q", doc)
	}
	// The short done line, no resolved:, after the section's last non-blank line.
	done := "- " + date + " · U.1 · done at " + head + "; run=20261124T172110Z-1-146f4d484289; findings=2; outside=x.go; judged\n"
	if !strings.HasSuffix(doc, "- 2026-01-01 · architect · drafted\n\nTrailing prose.\n"+done) {
		t.Errorf("the done line at the step log's end: %q", doc)
	}
	if !strings.Contains(doc, "\nRefresh: at the phase end\n") {
		t.Error("a phase with U.2 unticked keeps its Refresh:")
	}
	if s := gitT(t, d, "log", "-1", "--format=%s"); s != "Step log: U.1 done at "+head+"; U.2 next" || gitT(t, d, "show", "--name-only", "--format=", "HEAD") != "work/plans/coord.md\nwork/plans/coord.records.jsonl" {
		t.Errorf("the doc and its records file committed by name: %q", s)
	}
	if gitT(t, d, "rev-parse", "HEAD") != gitT(t, d, "rev-parse", "origin/main") {
		t.Error("not pushed")
	}
	// The records line read back key by key: the order, each type, and the
	// values; resolved: is here, not in the done line.
	recs := readRecords(t, d)
	if len(recs) != 1 {
		t.Fatalf("one records line: %d", len(recs))
	}
	r := recs[0]
	if !regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$`).MatchString(r["at"].(string)) {
		t.Errorf("at: %q", r["at"])
	}
	want := map[string]any{"v": float64(1), "unit": "U.1", "at": r["at"], "verdict": "GREEN", "sha": head, "repo": "", "session": coordSID,
		"commits": strings.Split(own, " · "), "run": "20261124T172110Z-1-146f4d484289",
		"evidence": append([]string{"20261124T172110Z-1-146f4d484289", "2b75284", "cdb15e2", "D-2026-11-24-v001-coord-scope"}, strings.Split(own, " · ")...),
		"findings": []any{map[string]any{"what": "the <b> & \"x\" case, left to a later unit", "route": float64(3)}, map[string]any{"what": "no route named", "route": float64(0)}},
		"resolved": "D-2026-11-24-v001-coord-scope recorded", "outside": []any{"x.go"}, "log": "judged", "yaml": y1}
	for k, v := range want {
		if fmt.Sprint(r[k]) != fmt.Sprint(v) {
			t.Errorf("records line %s: %#v, want %#v", k, r[k], v)
		}
	}
	if line := readFileT(t, filepath.Join(d, "work", "plans", "coord.records.jsonl")); !strings.Contains(line, `"the <b> & \"x\" case`) {
		t.Errorf("no HTML escaping: %q", line)
	}
	hb := string(must(os.ReadFile(inv)))
	if !strings.Contains(hb, "base=abc1234") || strings.Contains(hb, "progress=- ") {
		t.Errorf("progress=, base= kept off a review point: %q", hb)
	}
	if code, _, _ := call(t, d, "record", "U.1"); code != exitUsage {
		t.Error("a ticked unit is refused")
	}

	// U.2, a review point closing the phase: base= and Refreshed:.
	write(t, filepath.Join(d, "src", "u2.txt"), "u\n", 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "T U.2: review")
	gitT(t, d, "push", "-q", "origin", "main")
	u2 := gitT(t, d, "rev-parse", "--short", "HEAD")
	code, out, errOut = call(t, d, "record", "U.2", "--evidence", u2+" run=20261125T000000Z-1-aaaaaaaaaaaa")
	if code != exitOK || !strings.HasSuffix(out, " next=none · taco log U.2\n") {
		t.Fatalf("record U.2: %d %q %q", code, out, errOut)
	}
	doc = string(must(os.ReadFile(filepath.Join(d, "work", "plans", "coord.md"))))
	if !strings.Contains(doc, "\nRefreshed: "+date+"\n") || strings.Contains(doc, "Refresh: at") {
		t.Errorf("P33 Refreshed: %q", doc)
	}
	if !strings.Contains(string(must(os.ReadFile(inv))), "base="+u2) {
		t.Error("base= at a review point")
	}
	// A record by --evidence with no YAML: empty strings, empty lists.
	if recs := readRecords(t, d); len(recs) != 2 || recs[1]["unit"] != "U.2" || recs[1]["verdict"] != "" || recs[1]["yaml"] != "" || recs[1]["resolved"] != "" || recs[1]["sha"] != u2 || recs[1]["run"] != "20261125T000000Z-1-aaaaaaaaaaaa" {
		t.Errorf("U.2's records line: %v", recs)
	}
	if gitT(t, d, "diff", "--name-only", "HEAD~3", "HEAD", "--", "work/ledger.md") != "" {
		t.Error("the ledger changed")
	}
	// No doc= header: usage.
	write(t, inv, "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=-\n", 0o644)
	if code, _, _ := call(t, d, "record", "U.2"); code != exitUsage {
		t.Error("record under today's header is usage")
	}
	// F51: the executive's own rows name the hand tick.
	write(t, inv, "# executive t-executive-r0 x doc=work/plans/coord.md base=-\n", 0o644)
	write(t, filepath.Join(d, "work", "plans", "coord.md"), coordDoc+"\n#### X.1 Close-out (the executive)\n- [ ] `evidence:`\n\n#### X.2 Read (developer row)\n- [ ] `evidence:`\n", 0o644)
	gitT(t, d, "commit", "-q", "-am", "Step log: the executive's rows") // record reads HEAD's version
	for _, id := range []string{"X.1", "X.2"} {
		if code, _, errOut := call(t, d, "record", id); code != exitUsage || !strings.Contains(errOut, id+" is the executive's row: tick it by hand in the close-out commit (ends.md §3; in a loop, loops.md §5)") {
			t.Errorf("F51 %s: %d %q", id, code, errOut)
		}
	}
	// A unit with no saved YAML names the Stop gate, which saves it.
	if code, _, errOut := call(t, d, "record", "U.2"); code != exitUsage || errOut != "taco record: no work/scratch/yaml-U.2.md (the Stop gate saves it) and no --evidence\n" {
		t.Errorf("no yaml: %d %q", code, errOut)
	}
}

// recordKeys are a records line's keys in their order, each with its JSON
// type's first byte: a number, a string, a list (never null).
var recordKeys = []struct {
	k    string
	kind byte
}{{"v", '1'}, {"unit", '"'}, {"at", '"'}, {"verdict", '"'}, {"sha", '"'}, {"repo", '"'}, {"session", '"'}, {"commits", '['}, {"run", '"'},
	{"evidence", '['}, {"findings", '['}, {"resolved", '"'}, {"outside", '['}, {"log", '"'}, {"yaml", '"'}}

// readRecords is d's coord records file read back, each line checked for
// its keys' order and types and decoded.
func readRecords(t *testing.T, d string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for i, l := range strings.Split(strings.TrimSuffix(readFileT(t, filepath.Join(d, "work", "plans", "coord.records.jsonl")), "\n"), "\n") {
		dec := json.NewDecoder(strings.NewReader(l))
		if tk, err := dec.Token(); err != nil || tk != json.Delim('{') {
			t.Fatalf("line %d is no object: %q", i+1, l)
		}
		for _, w := range recordKeys {
			k, err := dec.Token()
			var raw json.RawMessage
			if err != nil || k != w.k || dec.Decode(&raw) != nil || raw[0] != w.kind {
				t.Fatalf("line %d: want key %s (%c) next, got %v %s: %q", i+1, w.k, w.kind, k, raw, l)
			}
		}
		if dec.More() {
			t.Errorf("line %d: a key past yaml: %q", i+1, l)
		}
		m := map[string]any{}
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatal(err)
		}
		out = append(out, m)
	}
	return out
}

// A doc started before records files: its first record creates the file,
// and its step log, old prose done lines and wrapped entries with them, is
// kept as written, the new line added after it.
func TestRecordOldDoc(t *testing.T) {
	d := coordFix(t, "")
	old := strings.Replace(coordDoc, "\nTrailing prose.\n", "- 2026-01-02 · U.0 · done at 1111111; run=20260102T000000Z-1-aaaaaaaaaaaa; resolved: an old unit's\n  wrapped words; kept\n", 1)
	write(t, filepath.Join(d, "work", "plans", "coord.md"), old, 0o644)
	gitT(t, d, "commit", "-q", "-am", "T U.1: an old step log")
	gitT(t, d, "push", "-q", "origin", "main")
	saveYAML(t, d, "U.1", "verdict: GREEN\nchecks: OK verify run=20261124T172110Z-1-146f4d484289\n")
	stubHerdr(t)
	if code, out, errOut := call(t, d, "record", "U.1"); code != exitOK {
		t.Fatalf("record: %d %q %q", code, out, errOut)
	}
	doc := readFileT(t, filepath.Join(d, "work", "plans", "coord.md"))
	done := "- " + time.Now().UTC().Format("2006-01-02") + " · U.1 · done at " + gitT(t, d, "rev-parse", "--short", "HEAD~1") + "; run=20261124T172110Z-1-146f4d484289\n"
	if !strings.HasSuffix(doc, old[strings.Index(old, "## 8."):]+done) {
		t.Errorf("the old step log kept as written, the line after it: %q", doc)
	}
	if strings.Count(doc, "- [x] `evidence:`") != 1 || strings.Replace(strings.TrimSuffix(doc, done), "- [x] `evidence:` 20261124T172110Z-1-146f4d484289 · "+ownRow(t, d), "- [ ] `evidence:`", 1) != old {
		t.Errorf("nothing else changed: %q", doc)
	}
	if recs := readRecords(t, d); len(recs) != 1 || recs[0]["unit"] != "U.1" {
		t.Errorf("the records file created with one line: %v", recs)
	}
}

// endReview's line goes where record's done line goes: after the step log's
// last non-blank line (a fence's closing line here), never inside the fence
// or under a results heading that follows the log.
func TestEndReviewStepLogPlace(t *testing.T) {
	tail := "  wrapped on a second line\n\n```\n- a pasted step\n```\n\n### Results of P.1\n\n- a result\n"
	d, s := refreshFix(t, phaseDoc(30, 3, "")+tail, "due=asked")
	write(t, filepath.Join(s, "start-fail"), "", 0o644)
	for i := 0; i < 3; i++ {
		waitCall(t, d, "--timeout", "0")
	}
	os.Remove(filepath.Join(s, "start-fail"))
	if code, out, errOut := call(t, d, "spawn", "refresh", "executive", "work/plans/coord.md"); code != exitOK {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	b := readFileT(t, filepath.Join(d, "work", "plans", "coord.md"))
	if !regexp.MustCompile("- a pasted step\n```\n- [0-9-]+ · taco · t-executive-r1 starts with no review[^\n]*\n\n### Results of P.1\n\n- a result\n$").MatchString(b) {
		t.Errorf("the line at the step log's end: %q", b[strings.Index(b, "## Step log"):])
	}
}

// yamlKey reads a block scalar as its text whatever its style and chomping,
// and a wrapped list item as one item.
func TestYAMLKeyBlockScalars(t *testing.T) {
	for _, c := range []struct{ v, want string }{
		{"r: |\n  one\n  two\n", "one\ntwo"},
		{"r: |-\n  one\n\n  two\nnext: x\n", "one\n\ntwo"},
		{"r: >+\n  one\n  two\n\n", "one two"},
		{"r: >2-\n  one\n\n  two\n", "one\ntwo"},
		{"r: plain\n  wrapped\n", "plain wrapped"},
		{"r:\n  - first item\n    wrapped\n  - >-\n    folded\n    item\n- third\nnext: x\n", "first item wrapped; folded item; third"},
		{"r: >\n", ""},
	} {
		if got := yamlKey("verdict: GREEN\n"+c.v, "r"); got != c.want {
			t.Errorf("%q: got %q, want %q", c.v, got, c.want)
		}
	}
}

// ownRow is U.1's commits as they stand in the evidence row, newest first.
func ownRow(t *testing.T, d string) string {
	return strings.ReplaceAll(gitT(t, d, "log", "--format=%h", "--grep=^T U.1:"), "\n", " · ")
}

// digitSha amends d's HEAD, by its committer date, until its first 7 digits
// hold no letter (1 in 27 do), pushes it and returns them.
func digitSha(t *testing.T, d string) string {
	t.Helper()
	for i := 1; i < 2000; i++ {
		t.Setenv("GIT_COMMITTER_DATE", fmt.Sprintf("%d +0000", 1700000000+i))
		gitT(t, d, "commit", "-q", "--amend", "--no-edit")
		if h := gitT(t, d, "rev-parse", "HEAD")[:7]; !strings.ContainsAny(h, "abcdef") {
			os.Unsetenv("GIT_COMMITTER_DATE")
			gitT(t, d, "push", "-q", "-f", "origin", "main")
			return h
		}
	}
	t.Fatal("no all-digit sha")
	return ""
}

// F82: the unit's own commit is in the row whatever its digits, cited (the
// only id) or not; any other all-digit word is no sha, and alone no evidence.
func TestRecordDigitSha(t *testing.T) {
	for _, c := range []struct{ name, checks, row string }{
		{"the only id", "OK verify at %s, 1234567 rows on 20261130", "%s"},
		{"not cited", "OK verify run=20261124T172110Z-1-146f4d484289, 1234567 rows", "20261124T172110Z-1-146f4d484289 · %s"},
		{"a date and a count alone", "OK verify, 1234567 rows on 20261130", ""},
	} {
		d := coordFix(t, "")
		h := digitSha(t, d)
		saveYAML(t, d, "U.1", "verdict: GREEN\nchecks: "+strings.ReplaceAll(c.checks, "%s", h))
		stubHerdr(t)
		own := ownRow(t, d)
		code, out, errOut := call(t, d, "record", "U.1")
		if c.row == "" {
			if code != exitUsage || !strings.Contains(errOut, "no commit sha, board run id or decision id") {
				t.Errorf("%s: %d %q %q", c.name, code, out, errOut)
			}
			continue
		}
		doc := string(must(os.ReadFile(filepath.Join(d, "work", "plans", "coord.md"))))
		if code != exitOK || !strings.Contains(doc, "- [x] `evidence:` "+strings.ReplaceAll(c.row, "%s", own)+"\n") {
			t.Errorf("%s: %d %q %q: %q", c.name, code, out, errOut, doc)
		}
	}
}

// F82: a GREEN whose only id is the unit's all-digit commit clears and ticks.
func TestWaitDigitSha(t *testing.T) {
	d, _ := waitFix(t)
	h := digitSha(t, d)
	resetU1(t, d)
	logRecs(t, d, coordSID, stopRec(2), gateSaw(t, d, "U.1", "verdict: GREEN\nchecks: OK verify at "+h))
	_, out := waitCall(t, d, "--timeout", "0")
	doc := readFileT(t, filepath.Join(d, "work", "plans", "coord.md"))
	if strings.Contains(out, "VERDICT U.1") || !strings.Contains(doc, "- [x] `evidence:` "+h) {
		t.Errorf("not cleared: %q %q", out, doc)
	}
}

// F81: /settle's report, worded by its own §7, passes the exit's YAML check:
// every key §7 names is one of the seven.
func TestSettleReportKeys(t *testing.T) {
	b := readFileT(t, filepath.Join("..", "..", "payload", ".claude", "skills", "settle", "SKILL.md"))
	_, s7, ok := strings.Cut(b, "## 7. Report\n")
	if !ok {
		t.Fatal("settle has no §7")
	}
	y := "verdict: GREEN\nchecks: run=20261124T172110Z-1-146f4d484289\n"
	for _, m := range regexp.MustCompile("`([a-z_]+):`").FindAllStringSubmatch(s7, -1) {
		y += m[1] + ": x\n"
	}
	if f := yamlFaults(y, nil); !strings.Contains(y, "resolved: x") || len(f) > 0 {
		t.Errorf("§7's keys: %q %v", y, f)
	}
}

// F102 (r4s5 coord's 1.2, alt's F3): a child unit's sha and review base come
// from the child: the done line names its repo, base-<child>= is set and the
// parent's base= is kept, and kickoff prints each unit its own repo's base.
func TestRecordChildUnit(t *testing.T) {
	d := coordFix(t, "")
	kid := filepath.Join(filepath.Dir(d), "kid")
	gitT(t, filepath.Dir(d), "init", "-q", "-b", "main", kid)
	write(t, filepath.Join(kid, "w.py"), "w\n", 0o644)
	gitT(t, kid, "add", "-A")
	gitT(t, kid, "commit", "-q", "-m", "base")
	kid0 := gitT(t, kid, "rev-parse", "--short", "HEAD")
	setJSON(t, d, projectJSON, "children", `{"kid": "../kid"}`)
	k := "#### K.1 Client (review point)\nTier: common · Entry: signed off.\nWrites: ../kid/w.py\nDone: y\n- [ ] `evidence:`\n\n" +
		"#### K.2 Client again (review point)\nTier: common · Entry: K.1 ticked.\nWrites: ../kid/w.py\nDone: y\n- [ ] `evidence:`\n\n"
	write(t, filepath.Join(d, "work", "plans", "coord.md"), strings.Replace(coordDoc, "## 8. Status", k+"## 8. Status", 1), 0o644)
	gitT(t, d, "add", "-A")
	gitT(t, d, "commit", "-q", "-m", "T U.1: child rows")
	gitT(t, d, "push", "-q", "origin", "main")
	inv := filepath.Join(d, "work", "scratch", "executive.md")
	hdr, _, _ := strings.Cut(string(must(os.ReadFile(inv))), "\n")
	write(t, inv, hdr+"\n", 0o644)
	if _, out, _ := call(t, d, "kickoff", "K.1", "--cwd", "../kid"); !strings.Contains(out, "\nReview base "+kid0+": ") {
		t.Errorf("a child unit's first base is the child's HEAD: %q", out)
	}
	write(t, filepath.Join(kid, "w.py"), "w2\n", 0o644)
	gitT(t, kid, "commit", "-q", "-am", "T K.1: client")
	k1 := gitT(t, kid, "rev-parse", "--short", "HEAD")
	parent := gitT(t, d, "rev-parse", "--short", "HEAD")
	if code, out, errOut := call(t, d, "record", "K.1", "--evidence", parent+" "+k1+" run=20261126T082431Z-1-aaaaaaaaaaaa"); code != exitOK {
		t.Fatalf("record K.1: %d %q %q", code, out, errOut)
	}
	if s := gitT(t, d, "log", "-1", "--format=%s"); s != "Step log: K.1 done at "+k1+" in kid; U.1 next" {
		t.Errorf("the child's sha, its repo named: %q", s)
	}
	if !strings.Contains(string(must(os.ReadFile(filepath.Join(d, "work", "plans", "coord.md")))), " · K.1 · done at "+k1+" in kid; run=") {
		t.Error("the done line names the child's sha and repo")
	}
	hb := string(must(os.ReadFile(inv)))
	if !strings.Contains(hb, " base=abc1234") || !strings.Contains(hb, " base-kid="+k1) {
		t.Errorf("base-kid= set, the parent's base= kept: %q", hb)
	}
	if _, out, _ := call(t, d, "kickoff", "K.2", "--cwd", "../kid"); !strings.Contains(out, "\nReview base "+k1+": ") {
		t.Errorf("a child unit's base from the child: %q", out)
	}
	if _, out, _ := call(t, d, "kickoff", "U.2"); !strings.Contains(out, "\nReview base abc1234: ") {
		t.Errorf("a parent unit's base stays the parent's: %q", out)
	}
}

func must(b []byte, _ error) []byte { return b }
