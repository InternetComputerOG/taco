package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	taco "github.com/InternetComputerOG/taco"
)

// taco update (custom D4, D5, D7, D8): the --from route on a fixture
// checkout with an old and a new payload commit; the store route with a stub
// old build in a temp store, a script that writes a fixture tree.

const (
	oldBlock = "<!-- harness:begin: taco init replaces this block -->\nr1\nr2\nr3\nr4\nr5\nr6\n<!-- harness:end -->\n"
	newBlock = "<!-- harness:begin: taco update merges this block -->\nr1\nR2\nr3\nr4\nr5\nr6\n<!-- harness:end -->\n"
	hr, im   = ".claude/rules/harness.md", ".claude/skills/implement/SKILL.md"
	gone1    = ".claude/skills/gone1/SKILL.md"
	gone2    = ".claude/skills/gone2/SKILL.md"
	added1   = ".claude/skills/new/SKILL.md"
	added2   = ".claude/skills/new2/SKILL.md"
	guardSh  = ".claude/hooks/guard.sh"
	sessSh   = ".claude/scripts/session.sh"
)

func setRev(t *testing.T, r string) {
	t.Helper()
	old := rev
	rev = r
	t.Cleanup(func() { rev = old })
}

// tacoUpdate runs taco update from a cwd elsewhere, stdin not a terminal.
func tacoUpdate(t *testing.T, args ...string) (int, string) {
	t.Helper()
	code, out, errOut := call(t, t.TempDir(), append([]string{"update"}, args...)...)
	return code, out + errOut
}

// oldPayload is the fixture checkout at its old payload commit.
func oldPayload(t *testing.T) (h, old string) {
	t.Helper()
	h, _ = fixture(t)
	p := func(r string) string { return filepath.Join(h, "payload", r) }
	write(t, p(hr), "one\ntwo\nthree\nfour\nfive\nsix\nseven\n", 0o644)
	write(t, p(im), "a\nb\nc\n", 0o644)
	write(t, p(gone1), "gone one\n", 0o644)
	write(t, p(gone2), "gone two\n", 0o644)
	write(t, p("CLAUDE.md"), "# <basename>\n\nStatus.\nLook up: README.md.\nDecisions: the step log.\n\n"+oldBlock, 0o644)
	commitAll(t, h)
	return h, gitT(t, h, "rev-parse", "HEAD")
}

// newPayload commits the new payload: one line of harness.md and the block
// reworded (with its begin marker), implement's b rewritten, gone1 and gone2
// dropped, new and new2 added, guard.sh changed.
func newPayload(t *testing.T, h string) string {
	t.Helper()
	p := func(r string) string { return filepath.Join(h, "payload", r) }
	write(t, p(hr), "one\nTWO\nthree\nfour\nfive\nsix\nseven\n", 0o644)
	write(t, p(im), "a\nB new\nc\n", 0o644)
	os.Remove(p(gone1))
	os.Remove(p(gone2))
	write(t, p(added1), "new skill\n", 0o644)
	write(t, p(added2), "the payload's new2\n", 0o644)
	write(t, p(guardSh), "#!/bin/sh\necho guard 2\n", 0o755)
	write(t, p("CLAUDE.md"), "# <basename>\n\nStatus.\nLook up: README.md.\nDecisions: the step log.\n\n"+newBlock, 0o644)
	commitAll(t, h)
	return gitT(t, h, "rev-parse", "HEAD")
}

// setManifest rewrites the manifest with keys dropped and set.
func setManifest(t *testing.T, d string, drop []string, set map[string]any) {
	t.Helper()
	m := manifestOf(t, d)
	for _, k := range drop {
		delete(m, k)
	}
	for k, v := range set {
		m[k] = v
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	write(t, filepath.Join(d, manifestPath), string(b)+"\n", 0o644)
}

func setPin(t *testing.T, d, p string) {
	t.Helper()
	pj := readJSON(t, filepath.Join(d, projectJSON))
	if p == "" {
		delete(pj, "taco")
	} else {
		pj["taco"] = p
	}
	b, _ := json.MarshalIndent(pj, "", "  ")
	write(t, filepath.Join(d, projectJSON), string(b)+"\n", 0o644)
}

func pendingOf(t *testing.T, d string) []string {
	t.Helper()
	var out []string
	l, _ := manifestOf(t, d)["pending"].([]any)
	for _, x := range l {
		out = append(out, x.(string))
	}
	return out
}

func okCounts(out, counts string) bool {
	return regexp.MustCompile(`(?m)^OK update changed=\d+ ` + regexp.QuoteMeta(counts) + `$`).MatchString(out)
}

func blockOf(t *testing.T, d string) string {
	t.Helper()
	return payloadBlock([]byte(read(t, filepath.Join(d, "CLAUDE.md"))))
}

// The --from route, every D5 row a recorded install meets: a clean merge and
// a conflict, the block merged under its reworded marker, a file added, one
// restored, one gone, one dropped, a user file at a new payload path merged
// against an empty base; the dirty refusal before it; hashes the payload's
// blobs; pending, its refusal and --done; init's rerun WARNs the merged edit.
func TestUpdateFrom(t *testing.T) {
	gitEnv(t)
	setRev(t, pin)
	h, old := oldPayload(t)
	p := repo(t, filepath.Join(t.TempDir(), "up"), "main")
	installed(t, old, p, "--from", h)
	commitAll(t, p)
	write(t, filepath.Join(p, hr), "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\n", 0o644)
	write(t, filepath.Join(p, im), "a\nb mine\nc\n", 0o644)
	write(t, filepath.Join(p, gone2), "gone two, mine\n", 0o644)
	write(t, filepath.Join(p, added2), "mine at new2\n", 0o644)
	os.Remove(filepath.Join(p, sessSh))
	md := filepath.Join(p, "CLAUDE.md")
	write(t, md, strings.Replace(read(t, md), "r6\n", "r6\nmine\n", 1), 0o644)
	nw := newPayload(t, h)
	setRev(t, "bbbbbbbbbbbb")

	// Uncommitted, the edits it would merge are refused, naming each.
	before := snap(t, p)
	code, out := tacoUpdate(t, p, "--from", h)
	if want := "FAIL update: " + hr + ", " + im + ", " + added2 + ", CLAUDE.md holds an edit not committed, which this run would merge; commit it first: git -C " + p + " add -- " + hr + " " + im + " " + added2 + " CLAUDE.md, then git -C " + p + " commit -m \"harness edits\"; nothing written\n"; code != exitFail || out != want || snap(t, p) != before {
		t.Fatalf("dirty: code %d, out %q", code, out)
	}
	commitAll(t, p)

	code, out = tacoUpdate(t, p, "--from", h)
	if code != exitOK || !okCounts(out, "added=1 merged=2 conflicts=2 nobase=0 dropped=1 restored=1 pending=4 from="+old+" taco=bbbbbbbbbbbb") {
		t.Fatalf("update: code %d, out %q", code, out)
	}
	for _, l := range []string{"update: replaced " + guardSh, "update: restored " + sessSh, "update: merged " + hr, "update: conflict " + im, "update: dropped " + gone2, "update: added " + added1, "update: conflict " + added2, "update: merged CLAUDE.md",
		"update: not started (not inside herdr); to start or resume it, in a herdr pane: env -C " + p + " taco spawn update architect"} {
		if !hasLine(out, l) {
			t.Errorf("no line %q in %q", l, out)
		}
	}
	if read(t, filepath.Join(p, hr)) != "one\nTWO\nthree\nfour\nfive\nsix\nseven\neight\n" {
		t.Errorf("the clean merge: %q", read(t, filepath.Join(p, hr)))
	}
	if got := read(t, filepath.Join(p, im)); got != "a\n<<<<<<< yours\nb mine\n=======\nB new\n>>>>>>> taco "+nw+"\nc\n" {
		t.Errorf("the conflict, left in place: %q", got)
	}
	if got := read(t, filepath.Join(p, added2)); got != "<<<<<<< yours\nmine at new2\n=======\nthe payload's new2\n>>>>>>> taco "+nw+"\n" {
		t.Errorf("against an empty base: %q", got)
	}
	if b := blockOf(t, p); b != strings.Replace(newBlock, "r6\n", "r6\nmine\n", 1) || strings.Count(read(t, md), beginMarker) != 1 {
		t.Errorf("the block under the reworded marker: %q", read(t, md))
	}
	absent(t, p, gone1)
	samePayload(t, h, p, added1, sessSh, guardSh)
	if read(t, filepath.Join(p, gone2)) != "gone two, mine\n" {
		t.Error("the dropped file was not kept")
	}
	m := manifestOf(t, p)
	if m["payload"] != nw || listed(m, gone2) || listed(m, gone1) || !listed(m, added2) || readJSON(t, filepath.Join(p, projectJSON))["taco"] != "bbbbbbbbbbbb" {
		t.Errorf("the record or pin: %v", m)
	}
	// hashes: the installed payload's blob for every listed path, never a merge.
	hs := m["hashes"].(map[string]any)
	for _, f := range m["files"].([]any) {
		if want := gitT(t, h, "rev-parse", nw+":payload/"+f.(string)); hs[f.(string)] != want {
			t.Errorf("%s: hash %v, payload %s", f, hs[f.(string)], want)
		}
	}
	if hs["CLAUDE.md"] != blobID([]byte(inner(newBlock))) || len(hs) != len(m["files"].([]any))+1 {
		t.Errorf("hashes: %v", hs)
	}
	want := []string{sessSh, gone2, im, added2}
	if got := pendingOf(t, p); !slices.Equal(got, want) {
		t.Errorf("pending %q, want %q", got, want)
	}
	rec := read(t, filepath.Join(p, updateLog))
	if !strings.HasPrefix(rec, "taco update from "+old+" to "+nw+"\n") || !hasLine(rec, "conflict "+im) || logDone(p, updateLog) {
		t.Errorf("the record: %q", rec)
	}

	// While pending, a second update is refused; --done over a marker too.
	before = snap(t, p)
	code, out = tacoUpdate(t, p, "--from", h)
	if code != exitFail || !strings.HasPrefix(out, "FAIL update: the last update is not done: "+strings.Join(want, ", ")+" pending; resolve them in its session (in a herdr pane: env -C "+p+" taco spawn update architect), which ends with taco update "+p+" --done; nothing written") || snap(t, p) != before {
		t.Fatalf("pending: code %d, out %q", code, out)
	}
	code, out = tacoUpdate(t, p, "--done")
	if code != exitFail || out != "FAIL update: "+im+", "+added2+" still holds a conflict marker (a line starting <<<<<<< ); resolve it, then rerun; nothing written\n" || snap(t, p) != before {
		t.Fatalf("--done over a marker: code %d, out %q", code, out)
	}
	write(t, filepath.Join(p, im), "a\nb mine\nc\n", 0o644)
	write(t, filepath.Join(p, added2), "mine at new2\n", 0o644)
	code, out = tacoUpdate(t, p, "--done")
	if code != exitOK || out != "OK update done cleared=4\n" || len(pendingOf(t, p)) != 0 || !logDone(p, updateLog) || !strings.HasPrefix(read(t, filepath.Join(p, updateLog)), rec) {
		t.Fatalf("--done: code %d, out %q, record %q", code, out, read(t, filepath.Join(p, updateLog)))
	}
	commitAll(t, p)

	// init's rerun names the merged edits it reverts, and keeps the pin.
	code, out, _ = tacoInit(t, p, "--from", h)
	for _, r := range []string{hr, "CLAUDE.md", im, added2} {
		if !hasLine(out, "WARN init: "+r+" is your edit; replaced by the payload's (git show HEAD:"+r+" has it; taco update keeps edits)") {
			t.Errorf("init's rerun: no WARN for %s: %q", r, out)
		}
	}
	if code != exitOK || readJSON(t, filepath.Join(p, projectJSON))["taco"] != "bbbbbbbbbbbb" || read(t, filepath.Join(p, gone2)) != "gone two, mine\n" {
		t.Errorf("init's rerun: code %d, out %q", code, out)
	}
}

// A pre-run manifest (no payload, no hashes) pinned to a version the
// checkout does not hold: no base, so every changed path is nobase and left
// as it is (the block between the new marker lines), and a file the payload
// drops is dropped, even unedited.
func TestUpdateFromNoBase(t *testing.T) {
	gitEnv(t)
	setRev(t, pin)
	h, old := oldPayload(t)
	p := repo(t, filepath.Join(t.TempDir(), "nb"), "main")
	installed(t, old, p, "--from", h)
	setManifest(t, p, []string{"payload", "hashes"}, nil)
	setPin(t, p, "cccccccccccc")
	write(t, filepath.Join(p, hr), "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\n", 0o644)
	commitAll(t, p)
	newPayload(t, h)
	code, out := tacoUpdate(t, p, "--from", h)
	if code != exitOK || !okCounts(out, "added=2 merged=0 conflicts=0 nobase=4 dropped=2 restored=0 pending=6 from=cccccccccccc taco="+pin) || !hasLine(out, "update: no base ("+realpath(h)+" does not hold the installed version \"cccccccccccc\"); each path you changed is nobase") {
		t.Fatalf("code %d, out %q", code, out)
	}
	for _, l := range []string{"nobase " + guardSh, "nobase " + hr, "nobase " + im, "nobase CLAUDE.md", "dropped " + gone1, "dropped " + gone2} {
		if !hasLine(out, "update: "+l) {
			t.Errorf("no line %q", l)
		}
	}
	if read(t, filepath.Join(p, hr)) != "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\n" || read(t, filepath.Join(p, gone1)) != "gone one\n" || read(t, filepath.Join(p, im)) != "a\nb\nc\n" {
		t.Error("a nobase or dropped file was written")
	}
	if b := blockOf(t, p); b != strings.Replace(oldBlock, "taco init replaces this block", "taco update merges this block", 1) {
		t.Errorf("the nobase block: %q", b)
	}
	if hs := manifestOf(t, p)["hashes"].(map[string]any); hs[hr] != gitT(t, h, "rev-parse", "HEAD:payload/"+hr) {
		t.Errorf("a nobase path's hash is not the payload's: %v", hs[hr])
	}
}

// A manifest with no payload takes the pin's commit from the checkout, with
// no store build; an edit merges, the unedited files are replaced.
func TestUpdateFromPin(t *testing.T) {
	gitEnv(t)
	setRev(t, pin)
	h, old := oldPayload(t)
	p := repo(t, filepath.Join(t.TempDir(), "fp"), "main")
	installed(t, old, p, "--from", h)
	setManifest(t, p, []string{"payload", "hashes"}, nil)
	setPin(t, p, old[:12])
	write(t, filepath.Join(p, hr), "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\n", 0o644)
	commitAll(t, p)
	newPayload(t, h)
	code, out := tacoUpdate(t, p, "--from", h)
	if code != exitOK || !okCounts(out, "added=2 merged=1 conflicts=0 nobase=0 dropped=0 restored=0 pending=0 from="+old[:12]+" taco="+pin) || exists(filepath.Join(os.Getenv("XDG_DATA_HOME"), "taco", old[:12])) {
		t.Fatalf("code %d, out %q", code, out)
	}
	if read(t, filepath.Join(p, hr)) != "one\nTWO\nthree\nfour\nfive\nsix\nseven\neight\n" || !hasLine(out, "update: replaced "+im) || !hasLine(out, "update: replaced CLAUDE.md") {
		t.Errorf("out %q", out)
	}
	absent(t, p, gone1, gone2)
	// A merged path pends nothing, yet the record has no done: the session checks it.
	if len(pendingOf(t, p)) != 0 || logDone(p, updateLog) || !strings.Contains(out, "update: not started (not inside herdr)") {
		t.Errorf("pending %v, record %q", pendingOf(t, p), read(t, filepath.Join(p, updateLog)))
	}
}

// A pre-run manifest's unedited, uncommitted files (HEAD unborn) are
// replaced, not refused; every line replaced or added, the update writes done
// itself and starts no session.
func TestUpdateUnbornReplaced(t *testing.T) {
	gitEnv(t)
	setRev(t, pin)
	h, old := oldPayload(t)
	p := filepath.Join(t.TempDir(), "ub")
	installed(t, old, p, "--from", h)
	setManifest(t, p, []string{"payload", "hashes"}, nil)
	setPin(t, p, old[:12])
	newPayload(t, h)
	code, out := tacoUpdate(t, p, "--from", h)
	if code != exitOK || !okCounts(out, "added=2 merged=0 conflicts=0 nobase=0 dropped=0 restored=0 pending=0 from="+old[:12]+" taco="+pin) || gitOut(p, "rev-parse", "-q", "--verify", "HEAD") != "" {
		t.Fatalf("code %d, out %q", code, out)
	}
	if !hasLine(out, "update: replaced "+hr) || strings.Contains(out, "update: not started") || !strings.HasSuffix(read(t, filepath.Join(p, updateLog)), "\ndone\n") {
		t.Errorf("out %q, record %q", out, read(t, filepath.Join(p, updateLog)))
	}
}

// The store route's fixtures: the embedded payload's content, and a stub
// pinned build that logs its argv and writes tree into its target.
func embedded(t *testing.T, r string) string {
	t.Helper()
	b, err := taco.Payload.ReadFile("payload/" + r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func stubBuild(t *testing.T, ver, script string) {
	t.Helper()
	write(t, filepath.Join(os.Getenv("XDG_DATA_HOME"), "taco", ver, "taco"), "#!/bin/sh\n"+script, 0o755)
}

func treeStub(t *testing.T, ver, sha, tree, log string) {
	t.Helper()
	stubBuild(t, ver, "[ -z \"$HERDR_ENV\" ] || { echo 'the base init is inside herdr'; exit 1; }\necho \"$*\" >> '"+log+"'\nmkdir -p \"$2\" && cp -R '"+tree+"'/. \"$2\"/ && echo \"OK init changed=9 sha="+sha+" taco="+ver+"\"\n")
}

// snapTree copies an install's harness files and CLAUDE.md: what the stub writes.
func snapTree(t *testing.T, d string) string {
	t.Helper()
	tree := t.TempDir()
	if out, err := exec.Command("cp", "-R", filepath.Join(d, ".claude"), filepath.Join(d, "CLAUDE.md"), tree).CombinedOutput(); err != nil {
		t.Fatalf("cp: %v %s", err, out)
	}
	return tree
}

func firstLine(s, l string) string { _, rest, _ := strings.Cut(s, "\n"); return l + "\n" + rest }

// The store route: the pinned build's temp init is the base, by a stub that
// writes the old payload's tree; one clean merge and one conflict; the pin and
// record move; the stub never runs as init on the project (D7); the session
// is not started from a stdin that is not a terminal, /dev/null or none; the
// stub runs outside herdr (public G.4), or its first install would start one.
func TestUpdateStore(t *testing.T) {
	gitEnv(t)
	const p1, p2 = "aaaaaaaaaaaa", "bbbbbbbbbbbb"
	setRev(t, p1)
	p := repo(t, filepath.Join(t.TempDir(), "st"), "main")
	if code, out, _ := tacoInit(t, p); code != exitOK {
		t.Fatalf("install: %d %q", code, out)
	}
	// p1's payload had other first lines in harness.md and implement.
	bh, bi := firstLine(embedded(t, hr), "OLD hr"), firstLine(embedded(t, im), "OLD im")
	write(t, filepath.Join(p, hr), bh, 0o644)
	write(t, filepath.Join(p, im), bi, 0o644)
	hs := manifestOf(t, p)["hashes"].(map[string]any)
	hs[hr], hs[im] = blobID([]byte(bh)), blobID([]byte(bi))
	setManifest(t, p, nil, map[string]any{"hashes": hs})
	tree := snapTree(t, p)
	commitAll(t, p)
	write(t, filepath.Join(p, hr), bh+"mine at the end\n", 0o644)
	write(t, filepath.Join(p, im), firstLine(embedded(t, im), "MINE im"), 0o644)
	commitAll(t, p)
	log := filepath.Join(t.TempDir(), "stub.log")
	treeStub(t, p1, p1, tree, log)
	setRev(t, p2)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("HERDR_PANE_ID", "w1:p1")
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	var o strings.Builder
	code := cmdUpdate(&env{null, &o, &o, t.TempDir(), os.Getenv}, []string{p})
	out := o.String()
	if code != exitOK || !okCounts(out, "added=0 merged=1 conflicts=1 nobase=0 dropped=0 restored=0 pending=1 from="+p1+" taco="+p2) {
		t.Fatalf("update: code %d, out %q", code, out)
	}
	if read(t, filepath.Join(p, hr)) != embedded(t, hr)+"mine at the end\n" || !strings.HasPrefix(read(t, filepath.Join(p, im)), "<<<<<<< yours\nMINE im\n=======\n") || !strings.Contains(read(t, filepath.Join(p, im)), "\n>>>>>>> taco "+p2+"\n") {
		t.Errorf("the merge or the conflict:\n%s", read(t, filepath.Join(p, im)))
	}
	m := manifestOf(t, p)
	if m["payload"] != p2 || m["hashes"].(map[string]any)[hr] != blobID([]byte(embedded(t, hr))) || readJSON(t, filepath.Join(p, projectJSON))["taco"] != p2 {
		t.Errorf("the pin or record: %v", m)
	}
	if !hasLine(out, "update: not started (stdin is not a terminal); to start or resume it, in a herdr pane: env -C "+p+" taco spawn update architect") {
		t.Errorf("the start line: %q", out)
	}
	args := strings.Fields(read(t, log))
	if len(lines(read(t, log))) != 1 || args[0] != "init" || filepath.Base(args[1]) != "base" || strings.HasPrefix(args[1], p) || args[2] != "--prefix" || !regexp.MustCompile(`^tu[0-9a-f]{10}$`).MatchString(args[3]) || len(args) != 4 {
		t.Errorf("the stub's calls: %q", read(t, log))
	}
}

// The no-base chain: a pinned build that fails as a pre-pack one does gives
// nobase, and the session starts (a pane, a terminal); a second update is
// refused while it is pending, with the record deleted too; after --done the
// next update merges the path against its base; init's rerun then WARNs.
func TestUpdateNobaseChain(t *testing.T) {
	gitEnv(t)
	onlyStub(t)
	const p1, p2, p3 = "aaaaaaaaaaaa", "bbbbbbbbbbbb", "cccccccccccc"
	setRev(t, p1)
	p := repo(t, filepath.Join(t.TempDir(), "nbc"), "main")
	if code, out, _ := tacoInit(t, p); code != exitOK {
		t.Fatalf("install: %d %q", code, out)
	}
	commitAll(t, p)
	write(t, filepath.Join(p, hr), embedded(t, hr)+"mine\n", 0o644)
	commitAll(t, p)
	stubBuild(t, p1, "echo '"+prePack+"' >&2\nexit 2\n")
	setRev(t, p2)
	tty, err := os.Open("/dev/zero")
	if err != nil {
		t.Fatal(err)
	}
	defer tty.Close()
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("HERDR_PANE_ID", "w1:p1")
	var o strings.Builder
	code := cmdUpdate(&env{tty, &o, &o, t.TempDir(), os.Getenv}, []string{p})
	out := o.String()
	if code != exitOK || !okCounts(out, "added=0 merged=0 conflicts=0 nobase=1 dropped=0 restored=0 pending=1 from="+p1+" taco="+p2) ||
		!hasLine(out, "update: no base (the pinned build is from before the embedded payload, and its init wants --from); each path you changed is nobase") ||
		!regexp.MustCompile(`(?m)^update: started \S+-update in a new tab \(pane w1:p7\), the folder's trust dialog accepted; switch to that tab to go on; to resume it, in a herdr pane: env -C `+regexp.QuoteMeta(p)+` taco spawn update architect$`).MatchString(out) {
		t.Fatalf("nobase: code %d, out %q", code, out)
	}
	if lastPrompt(t, os.Getenv("LOOPSTATE")) != "/update" || read(t, filepath.Join(p, hr)) != embedded(t, hr)+"mine\n" || !slices.Equal(pendingOf(t, p), []string{hr}) {
		t.Errorf("the start, the file or pending: %q", pendingOf(t, p))
	}
	commitAll(t, p)
	t.Setenv("HERDR_ENV", "")
	setRev(t, p3)
	before := snap(t, p)
	for _, what := range []string{"pending", "pending, the record deleted"} {
		code, out := tacoUpdate(t, p)
		if code != exitFail || !strings.HasPrefix(out, "FAIL update: the last update is not done: "+hr+" pending;") || snap(t, p) != before {
			t.Fatalf("%s: code %d, out %q", what, code, out)
		}
		os.Remove(filepath.Join(p, updateLog))
		before = snap(t, p)
	}
	if code, out := tacoUpdate(t, p, "--done"); code != exitOK || out != "OK update done cleared=1\n" || read(t, filepath.Join(p, updateLog)) != "done\n" {
		t.Fatalf("--done: code %d, out %q", code, out)
	}
	commitAll(t, p)
	// The session kept the edit; the base (p2's payload) now merges it.
	treeStub(t, p2, p2, snapTreeWith(t, p, hr, embedded(t, hr)), filepath.Join(t.TempDir(), "log"))
	code, out = tacoUpdate(t, p)
	if code != exitOK || !okCounts(out, "added=0 merged=1 conflicts=0 nobase=0 dropped=0 restored=0 pending=0 from="+p2+" taco="+p3) || read(t, filepath.Join(p, hr)) != embedded(t, hr)+"mine\n" {
		t.Fatalf("after --done: code %d, out %q", code, out)
	}
	commitAll(t, p)
	code, out, _ = tacoInit(t, p)
	if code != exitOK || !hasLine(out, "WARN init: "+hr+" is your edit; replaced by the payload's (git show HEAD:"+hr+" has it; taco update keeps edits)") || readJSON(t, filepath.Join(p, projectJSON))["taco"] != p3 {
		t.Errorf("init's rerun: code %d, out %q", code, out)
	}
}

// snapTreeWith is snapTree with one file's content replaced.
func snapTreeWith(t *testing.T, d, rel, body string) string {
	t.Helper()
	tree := snapTree(t, d)
	write(t, filepath.Join(tree, rel), body, 0o644)
	return tree
}

// A pinned build whose sha= is not the installed version gives no base.
func TestUpdateShaDiffers(t *testing.T) {
	gitEnv(t)
	const p1, p2 = "aaaaaaaaaaaa", "bbbbbbbbbbbb"
	setRev(t, p1)
	p := repo(t, filepath.Join(t.TempDir(), "sd"), "main")
	if code, out, _ := tacoInit(t, p); code != exitOK {
		t.Fatalf("install: %d %q", code, out)
	}
	tree := snapTree(t, p)
	commitAll(t, p)
	write(t, filepath.Join(p, hr), embedded(t, hr)+"mine\n", 0o644)
	commitAll(t, p)
	treeStub(t, p1, "dddddddddddd", tree, filepath.Join(t.TempDir(), "log"))
	setRev(t, p2)
	code, out := tacoUpdate(t, p)
	if code != exitOK || !okCounts(out, "added=0 merged=0 conflicts=0 nobase=1 dropped=0 restored=0 pending=1 from="+p1+" taco="+p2) || !hasLine(out, "update: no base (the pinned build's payload is dddddddddddd, not the installed "+p1+"); each path you changed is nobase") {
		t.Fatalf("code %d, out %q", code, out)
	}
}

// An update that changes nothing writes nothing: no record, no session.
func TestUpdateNoChange(t *testing.T) {
	gitEnv(t)
	setRev(t, pin)
	p := repo(t, filepath.Join(t.TempDir(), "nc"), "main")
	if code, out, _ := tacoInit(t, p); code != exitOK {
		t.Fatalf("install: %d %q", code, out)
	}
	commitAll(t, p)
	treeStub(t, pin, pin, snapTree(t, p), filepath.Join(t.TempDir(), "log"))
	before := snap(t, p)
	code, out := tacoUpdate(t, p)
	if code != exitOK || !strings.HasSuffix(out, "OK update changed=0 added=0 merged=0 conflicts=0 nobase=0 dropped=0 restored=0 pending=0 from="+pin+" taco="+pin+"\n") || strings.Contains(out, "update: ") || snap(t, p) != before {
		t.Fatalf("code %d, out %q", code, out)
	}
	absent(t, p, updateLog)
}

// V184: update rewrites an install's sessions mode default to auto, and says so.
func TestUpdateModeDefault(t *testing.T) {
	gitEnv(t)
	setRev(t, pin)
	p := repo(t, filepath.Join(t.TempDir(), "md"), "main")
	if code, out, _ := tacoInit(t, p); code != exitOK {
		t.Fatalf("install: %d %q", code, out)
	}
	pjp := filepath.Join(p, projectJSON)
	write(t, pjp, strings.Replace(read(t, pjp), `"mode": "auto",
      "use": "a unit whose step runs the Deploy line"`, `"mode": "default",
      "use": "a unit whose step runs the Deploy line"`, 1), 0o644)
	if !strings.Contains(read(t, pjp), `"mode": "default"`) {
		t.Fatalf("fixture: no default mode in %s", read(t, pjp))
	}
	commitAll(t, p)
	treeStub(t, pin, pin, snapTree(t, p), filepath.Join(t.TempDir(), "log"))
	code, out := tacoUpdate(t, p)
	if code != exitOK || !hasLine(out, "WARN init: sessions.deploy.mode was default; set to auto (a unit asks the developer by taco stop needs-human)") {
		t.Fatalf("code %d, out %q", code, out)
	}
	if m := readJSON(t, pjp)["sessions"].(map[string]any)["deploy"].(map[string]any)["mode"]; m != "auto" {
		t.Fatalf("deploy mode %v", m)
	}
}

// D2 and A1: an install made while the payload bound guard-shell and
// guard-writes, and whose project.json sets the four keys only they read, is
// updated: both bindings and the four keys go, every other key stays as it
// was, and the update says what went.
func TestUpdateGuardsGone(t *testing.T) {
	gitEnv(t)
	setRev(t, pin)
	p := repo(t, filepath.Join(t.TempDir(), "gg"), "main")
	if code, out, _ := tacoInit(t, p); code != exitOK {
		t.Fatalf("install: %d %q", code, out)
	}
	guards := []any{
		map[string]any{"matcher": "Bash", "hooks": []any{map[string]any{"type": "command", "command": "taco hook guard-shell || exit 2"}}},
		map[string]any{"matcher": "Edit|MultiEdit|Write|NotebookEdit", "hooks": []any{map[string]any{"type": "command", "command": "taco hook guard-writes || exit 2"}}},
	}
	sp := filepath.Join(p, settingsPath)
	s := readJSON(t, sp)
	hooks := s["hooks"].(map[string]any)
	pre, _ := hooks["PreToolUse"].([]any)
	hooks["PreToolUse"] = append(pre, guards...)
	b, _ := json.MarshalIndent(s, "", "  ")
	write(t, sp, string(b)+"\n", 0o644)
	mh := manifestOf(t, p)["hooks"].(map[string]any)
	mpre, _ := mh["PreToolUse"].([]any)
	mh["PreToolUse"] = append(mpre, guards...)
	setManifest(t, p, nil, map[string]any{"hooks": mh})
	pjp := filepath.Join(p, projectJSON)
	pj := readJSON(t, pjp)
	pj["secret_loads"] = []any{"(npx )?wrangler secret bulk [A-Za-z0-9_./-]+"}
	pj["secret_hints"] = []any{"load it by npm run dev"}
	pj["secret_keep"] = map[string]any{"data": "the local database"}
	pj["generated"] = map[string]any{"src/gen/*": "npm run gen"}
	pj["children"] = map[string]any{"web": "../web"}
	b, _ = json.MarshalIndent(pj, "", "  ")
	write(t, pjp, string(b)+"\n", 0o644)
	commitAll(t, p)
	treeStub(t, pin, pin, snapTree(t, p), filepath.Join(t.TempDir(), "log"))
	code, out := tacoUpdate(t, p)
	if code != exitOK || !hasLine(out, "WARN init: removed secret_loads, secret_hints, secret_keep, generated from .claude/project.json; only the deleted guards read them") {
		t.Fatalf("code %d, out %q", code, out)
	}
	if raw := read(t, sp); strings.Contains(raw, "guard-shell") || strings.Contains(raw, "guard-writes") {
		t.Errorf("a guard binding survived the update:\n%s", raw)
	}
	got := readJSON(t, pjp)
	for _, k := range []string{"secret_loads", "secret_hints", "secret_keep", "generated"} {
		delete(pj, k)
	}
	if !reflect.DeepEqual(got, pj) {
		t.Errorf("project.json after the update:\n%v\nwant\n%v", got, pj)
	}
	if code, out, _ := call(t, p, "check"); code != exitOK {
		t.Errorf("check after the update: %d %q", code, out)
	}
}

// The refusals, each before any write.
func TestUpdateRefusals(t *testing.T) {
	gitEnv(t)
	const p1 = "aaaaaaaaaaaa"
	setRev(t, p1)
	p := repo(t, filepath.Join(t.TempDir(), "rf"), "main")
	plain := repo(t, filepath.Join(t.TempDir(), "plain"), "main")
	if code, out, _ := tacoInit(t, p); code != exitOK {
		t.Fatalf("install: %d %q", code, out)
	}
	commitAll(t, p)
	refused := func(what string, code int, want string, args ...string) {
		t.Helper()
		before, pb := snap(t, p), snap(t, plain)
		c, out := tacoUpdate(t, args...)
		if c != code || !strings.Contains(out, want) || snap(t, p) != before || snap(t, plain) != pb {
			t.Errorf("%s: code %d, out %q, want %q", what, c, out, want)
		}
	}
	refused("no manifest", exitFail, "FAIL update: "+plain+" has no "+manifestPath+", so nothing is installed to update: taco init "+plain+" first; nothing written", plain)
	refused("--parent", exitUsage, "flag provided but not defined: -parent", p, "--parent", plain)
	refused("--done with --from", exitUsage, "--done takes no --from", p, "--done", "--from", plain)
	refused("missing store build", exitFail, "FAIL update: "+p1+" is pinned and not installed, and its payload is the base: taco install "+p1+", then rerun; nothing written", p)
	stubBuild(t, p1, "echo 'FAIL init: herdr is not on PATH; nothing written'\nexit 1\n")
	refused("another temp-init failure", exitFail, "the base, "+filepath.Join(os.Getenv("XDG_DATA_HOME"), "taco", p1, "taco")+" init in a temp folder, failed: FAIL init: herdr is not on PATH; nothing written; nothing written", p)
	setPin(t, p, "dddddddddddd")
	stubBuild(t, "dddddddddddd", "exit 9\n")
	refused("payload ≠ pin", exitFail, "the manifest's payload "+p1+" is not the pin dddddddddddd, so the pin's build would give the wrong base: pass --from <a checkout holding "+p1+">", p)
	setPin(t, p, "")
	refused("no pin", exitFail, "has no valid pin (\"\"), so no store build holds its payload: pass --from <a checkout holding it>", p)
	setPin(t, p, p1)
	setRev(t, "dev")
	refused("a dev build", exitFail, "FAIL update: this build is dev, with no version to move the pin to: run a store build (taco install), or pass --from <checkout>; nothing written", p)
	if code, out := tacoUpdate(t, "--help"); code != exitOK || !strings.HasPrefix(out, "usage: taco update [<folder>] [--from <checkout>] · update [<folder>] --done:") {
		t.Errorf("--help: %d %q", code, out)
	}
}

// custom A7: git merge-file exits 0 when clean, with the count of conflicts
// when there are some (the labels on the markers), and negatively on error.
func TestMergeFileExits(t *testing.T) {
	d := t.TempDir()
	base := "a\nb\nc\nd\ne\nf\ng\n"
	out, n, err := merge3(d, []byte("a\nb\nc\nd\ne\nf\ng\nmine\n"), []byte(base), []byte("A\nb\nc\nd\ne\nf\ng\n"), "taco old", "taco new")
	if err != nil || n != 0 || string(out) != "A\nb\nc\nd\ne\nf\ng\nmine\n" {
		t.Errorf("clean: %q %d %v", out, n, err)
	}
	out, n, err = merge3(d, []byte("1\nb\nc\nd\ne\nf\n7\n"), []byte(base), []byte("A\nb\nc\nd\ne\nf\nG\n"), "taco old", "taco new")
	if err != nil || n != 2 || !strings.HasPrefix(string(out), "<<<<<<< yours\n1\n=======\nA\n>>>>>>> taco new\n") {
		t.Errorf("two conflicts: %q %d %v", out, n, err)
	}
	if _, _, err := mergeFile([3]string{filepath.Join(d, "none"), filepath.Join(d, "none"), filepath.Join(d, "none")}, "o", "n"); err == nil || !strings.Contains(err.Error(), "exit status 255") {
		t.Errorf("an error: %v", err)
	}
}
