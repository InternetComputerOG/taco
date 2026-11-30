package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	taco "github.com/InternetComputerOG/taco"
)

// The contract cases of init (E101–E110), on a harness checkout the test
// builds (D7): never ../taco-harness, which moves under these tests.

const fixtureSettings = `{
  "permissions": {"defaultMode": "auto", "deny": [], "allow": ["Bash(git:*)", "Bash(taco:*)"]},
  "hooks": {
    "PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "taco hook guard-shell || exit 2"}]},
      {"matcher": "Edit|Write", "hooks": [{"type": "command", "command": "taco hook guard-writes || exit 2"}]}],
    "Stop": [{"hooks": [{"type": "command", "command": "taco hook stop-gate", "timeout": 120}]}]
  },
  "autoMemoryEnabled": false,
  "enableAllProjectMcpServers": false,
  "enabledPlugins": {}
}
`

const fixtureBlock = "<!-- harness:begin: taco init replaces this block -->\nrules\n<!-- harness:end -->\n"

// payloadFull is every file the fixture's full install ships; the first two
// are the lean ones.
var payloadFull = []string{".claude/hooks/guard.sh", ".claude/scripts/verify.sh", ".claude/rules/harness.md", ".claude/scripts/session.sh", ".claude/skills/implement/SKILL.md"}

var moduleFiles = []string{".claude/scripts/hash-specs.sh", ".claude/skills/record-decision/SKILL.md"}

var seeds = []string{"docs/decisions.md", "docs/doc-spec.md", "docs/toc.md"}

// gitEnv keeps the host's git config, global excludes included, out of the
// cases; it returns the XDG_CONFIG_HOME they run under.
func gitEnv(t *testing.T) string {
	t.Helper()
	isolate(t)
	xdg := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	// A commit's detached auto-maintenance writes .git/objects/maintenance.lock
	// after git returns, racing every snapshot of a repo (F3).
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "maintenance.auto")
	t.Setenv("GIT_CONFIG_VALUE_0", "false")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("HERDR_ENV", "") // init asks the live herdr only inside it (F58)
	// The user's config dir, beside isolate's HOME: no init case reaches the
	// real one, even where the variable is exported (setup §0).
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	// init requires herdr (setup D7): every case gets the one stub, here.
	stubHerdr(t)
	return xdg
}

// linkScript is the corpus link's describe.sh an install before clicorp
// listed; taco describe reads a string corpus itself.
const linkScript = ".claude/scripts/describe.sh"

// fixture makes a minimal committed taco-harness: a payload and the corpus
// module.
func fixture(t *testing.T) (dir, sha string) {
	t.Helper()
	dir = t.TempDir()
	gitT(t, dir, "init", "-q", "-b", "main")
	for f, body := range map[string]string{
		"payload/.claude/settings.json":                          fixtureSettings,
		"payload/.claude/hooks/guard.sh":                         "#!/bin/sh\necho guard\n",
		"payload/.claude/scripts/verify.sh":                      "#!/bin/sh\necho verify\n",
		"payload/.claude/scripts/session.sh":                     "#!/bin/sh\necho session\n",
		"payload/.claude/rules/harness.md":                       "harness rules\n",
		"payload/.claude/skills/implement/SKILL.md":              "implement\n",
		"payload/CLAUDE.md":                                      "# <basename>\n\nStatus.\nLook up: README.md.\nDecisions: the step log.\n\n" + fixtureBlock,
		"payload/work/ledger.md":                                 "# Ledger\n",
		"modules/corpus/.claude/scripts/hash-specs.sh":           "#!/bin/sh\necho hash\n",
		"modules/corpus/.claude/skills/record-decision/SKILL.md": "record\n",
		"modules/corpus/docs/toc.md":                             "# toc\n",
		"modules/corpus/docs/doc-spec.md":                        "# doc-spec\n",
		"modules/corpus/docs/decisions.md":                       "# decisions\n",
	} {
		mode := os.FileMode(0o644)
		if strings.HasSuffix(f, ".sh") {
			mode = 0o755
		}
		write(t, filepath.Join(dir, f), body, mode)
	}
	commitAll(t, dir)
	return dir, gitT(t, dir, "rev-parse", "HEAD")
}

func commitAll(t *testing.T, dir string) {
	t.Helper()
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-q", "--allow-empty", "-m", "c")
}

// repo makes a Git repo on branch with one committed file.
func repo(t *testing.T, dir, branch string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "init", "-q", "-b", branch)
	write(t, filepath.Join(dir, "x.txt"), "x\n", 0o644)
	commitAll(t, dir)
	return dir
}

func tacoInit(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return call(t, t.TempDir(), append([]string{"init"}, args...)...)
}

var okInit = regexp.MustCompile(`^OK init changed=(\d+) sha=([0-9a-f]{40}) taco=(\S+)\n$`)

// installed runs init, expects its OK line naming sha, and returns changed.
func installed(t *testing.T, sha string, args ...string) int {
	t.Helper()
	code, out, errOut := tacoInit(t, args...)
	m := okInit.FindStringSubmatch(lastLine(out))
	if code != exitOK || m == nil || m[2] != sha {
		t.Fatalf("init %v: code %d, out %q, err %q", args, code, out, errOut)
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func lastLine(out string) string {
	lines := strings.SplitAfter(out, "\n")
	if len(lines) > 1 {
		return lines[len(lines)-2]
	}
	return out
}

// unchanged runs init again: changed=0, no byte or mode changed.
func unchanged(t *testing.T, sha, dir string, args ...string) {
	t.Helper()
	before := snap(t, dir)
	if n := installed(t, sha, append([]string{dir}, args...)...); n != 0 {
		t.Fatalf("rerun of %s: changed=%d", dir, n)
	}
	if after := snap(t, dir); after != before {
		t.Fatalf("rerun of %s changed the tree", dir)
	}
}

// snap is every path under root with its mode and content hash.
func snap(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			fmt.Fprintf(&b, "%s: %v\n", p, err)
			return nil
		}
		fi, _ := os.Lstat(p)
		fmt.Fprintf(&b, "%s %v", p, fi.Mode())
		if fi.Mode().IsRegular() {
			c, _ := os.ReadFile(p)
			fmt.Fprintf(&b, " %x", sha256.Sum256(c))
		}
		b.WriteString("\n")
		return nil
	})
	return b.String()
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func readJSON(t *testing.T, p string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(read(t, p)), &m); err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return m
}

func jsonOf(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// samePayload: each file equals the fixture's (payload, else module), a
// script 755.
func samePayload(t *testing.T, h, dir string, rels ...string) {
	t.Helper()
	for _, r := range rels {
		src := filepath.Join(h, "payload", r)
		if _, err := os.Stat(src); err != nil {
			src = filepath.Join(h, "modules", "corpus", r)
		}
		if read(t, src) != read(t, filepath.Join(dir, r)) {
			t.Errorf("%s differs from the harness", r)
		}
		fi, _ := os.Stat(filepath.Join(dir, r))
		if strings.HasSuffix(r, ".sh") && fi.Mode().Perm() != 0o755 {
			t.Errorf("%s is %v, not 755", r, fi.Mode().Perm())
		}
	}
}

func absent(t *testing.T, dir string, rels ...string) {
	t.Helper()
	for _, r := range rels {
		if _, err := os.Lstat(filepath.Join(dir, r)); err == nil {
			t.Errorf("%s exists", r)
		}
	}
}

func manifestOf(t *testing.T, dir string) map[string]any {
	return readJSON(t, filepath.Join(dir, manifestPath))
}

func listed(m map[string]any, f string) bool {
	for _, x := range m["files"].([]any) {
		if x == f {
			return true
		}
	}
	return false
}

func TestInitUsage(t *testing.T) { // E110, the usage half
	gitEnv(t)
	h, _ := fixture(t)
	if code, out, _ := tacoInit(t, "--help"); code != exitOK || !strings.HasPrefix(out, "usage: taco init <folder> [--from <checkout>]") || !strings.Contains(out, "-profile") {
		t.Fatalf("--help: code %d, out %q", code, out)
	}
	u := filepath.Join(t.TempDir(), "u")
	for _, args := range [][]string{
		{"--from", h},
		{u, filepath.Join(t.TempDir(), "v"), "--from", h},
		{u, "--from", ""},
		{u, "--profile", "thin"},
		{u, "--from", h, "--force"},
		{u, "--from", h, "--prefix"},
		{u, "--from", h, "--prefix", "Bad-1"},
		{u, "--from", h, "--profile", "thin"},
		{u, "--from", h, "--profile", "lean", "--corpus"},
	} {
		code, out, errOut := tacoInit(t, args...)
		if code != exitUsage || out != "" || !strings.HasPrefix(errOut, "taco init: ") {
			t.Errorf("%v: code %d, out %q, err %q", args, code, out, errOut)
		}
	}
	absent(t, u)
}

func TestInitNewFolder(t *testing.T) { // E101 (a new folder), E102, E103
	gitEnv(t)
	h, sha := fixture(t)
	dir := filepath.Join(t.TempDir(), "new-app")
	installed(t, sha, dir, "--from", h)
	if got := gitT(t, dir, "symbolic-ref", "--short", "HEAD"); got != "main" {
		t.Fatalf("branch %q", got)
	}
	if got := read(t, filepath.Join(dir, "CLAUDE.md")); got != "# new-app\n\nStatus.\nLook up: README.md.\nDecisions: the step log.\n\n"+fixtureBlock {
		t.Fatalf("CLAUDE.md %q", got)
	}
	samePayload(t, h, dir, payloadFull...)
	if !reflect.DeepEqual(readJSON(t, filepath.Join(dir, settingsPath)), jsonOf(t, fixtureSettings)) || !strings.HasPrefix(read(t, filepath.Join(dir, settingsPath)), "{\n  \"permissions\": {\n    \"defaultMode\": \"auto\",") {
		t.Fatal("settings.json is not the payload's, in its key order")
	}
	if got := read(t, filepath.Join(dir, ".gitignore")); got != "work/scratch/\n.claude/settings.local.json\n" {
		t.Fatalf(".gitignore %q", got)
	}
	pj := readJSON(t, filepath.Join(dir, projectJSON))
	sessions, _ := pj["sessions"].(map[string]any)
	if pj["prefix"] != "na" || pj["format"] != nil || len(sessions) != 7 || sessions["deploy"].(map[string]any)["mode"] != "default" {
		t.Fatalf("project.json %v", pj)
	}
	if _, ok := pj["taco"]; ok {
		t.Fatal("a dev build pinned itself")
	}
	if read(t, filepath.Join(dir, "work/ledger.md")) != "# Ledger\n" {
		t.Fatal("no ledger")
	}
	m := manifestOf(t, dir)
	if !reflect.DeepEqual(m["files"], jsonOf(t, `[".claude/hooks/guard.sh", ".claude/rules/harness.md", ".claude/scripts/session.sh", ".claude/scripts/verify.sh", ".claude/skills/implement/SKILL.md"]`)) || m["defaultMode"] != "auto" || m["profile"] != nil {
		t.Fatalf("manifest %v", m)
	}
	unchanged(t, sha, dir, "--from", h)
}

// F58: a new project.json's prefix is refused, nothing written, while a live
// agent of another project is named or titled <prefix>-*; one of its own, or
// a distinct --prefix, passes.
// With no --from, init installs the payload this binary embeds: every
// embedded file, under its own version (D4); the refusals still hold.
func TestInitEmbedded(t *testing.T) {
	gitEnv(t)
	dir := filepath.Join(t.TempDir(), "new-app")
	code, out, errOut := tacoInit(t, dir, "--corpus")
	if code != exitOK || !strings.HasPrefix(lastLine(out), "OK init changed=") || !strings.Contains(lastLine(out), " sha="+rev+" taco="+rev+"\n") {
		t.Fatalf("init: code %d, out %q, err %q", code, out, errOut)
	}
	n := 0
	fs.WalkDir(taco.Payload, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		n++
		want, _ := taco.Payload.ReadFile(p)
		r, ok := strings.CutPrefix(p, "payload/")
		if !ok {
			r, ok = strings.CutPrefix(p, "modules/corpus/")
		}
		switch {
		case !ok:
			t.Errorf("%s: embedded outside payload/ and modules/corpus/", p)
		case r == settingsPath:
			if !reflect.DeepEqual(readJSON(t, filepath.Join(dir, r)), jsonOf(t, string(want))) {
				t.Errorf("%s is not the payload's", r)
			}
		case r == "CLAUDE.md":
			if !strings.HasPrefix(read(t, filepath.Join(dir, r)), "# new-app\n") {
				t.Errorf("CLAUDE.md is not rendered")
			}
		default:
			if read(t, filepath.Join(dir, r)) != string(want) {
				t.Errorf("%s differs from the embedded payload", r)
			}
		}
		return nil
	})
	if n < 20 {
		t.Fatalf("only %d embedded files", n)
	}
	before := snap(t, dir)
	if code, out, _ := tacoInit(t, dir); code != exitOK || !strings.HasPrefix(lastLine(out), "OK init changed=0 ") || snap(t, dir) != before {
		t.Fatalf("rerun: code %d, out %q", code, out)
	}
	f := filepath.Join(t.TempDir(), "a-file")
	write(t, f, "x\n", 0o644)
	if code, out, _ := tacoInit(t, f); code != exitFail || !strings.Contains(out, "is a file") {
		t.Fatalf("a file: code %d, out %q", code, out)
	}
}

func TestInitPrefixInUse(t *testing.T) {
	gitEnv(t)
	h, sha := fixture(t)
	s := stubHerdr(t)
	t.Setenv("HERDR_ENV", "1")
	other := repo(t, filepath.Join(t.TempDir(), "pa", "new-app"), "main")
	dir := filepath.Join(t.TempDir(), "pb", "new-app")
	want := "FAIL prefix: na is in use by " + other + ": set a distinct \"prefix\" in .claude/project.json\n"
	for _, f := range []string{"live/na-executive-r0", "anon/a1"} {
		line := "w9 w9:p1 " + other
		if f == "anon/a1" {
			line = "w9 w9:p2 na-u-1 " + other
		}
		write(t, filepath.Join(s, f), line+"\n", 0o644)
		if code, out, _ := tacoInit(t, dir, "--from", h); code != exitFail || out != want || exists(dir) {
			t.Errorf("%s: code %d, out %q", f, code, out)
		}
		os.Remove(filepath.Join(s, f))
	}
	write(t, filepath.Join(s, "live", "na-executive-r0"), "w9 w9:p1 "+other+"\n", 0o644)
	installed(t, sha, dir, "--from", h, "--prefix", "nb")
	own := filepath.Join(t.TempDir(), "new-app")
	write(t, filepath.Join(s, "live", "na-executive-r0"), "w9 w9:p1 "+own+"\n", 0o644)
	installed(t, sha, own, "--from", h)
}

func TestInitExistingRepo(t *testing.T) { // E101
	gitEnv(t)
	h, sha := fixture(t)
	dir := filepath.Join(t.TempDir(), "old-app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "init", "-q", "-b", "main")
	own := map[string]string{
		"CLAUDE.md":                     "# old-app\n\nOur own status and rules come first.\n",
		"src/app.txt":                   "hello\n",
		".claude/skills/build/SKILL.md": "---\nname: build\n---\nRun the build.\n",
	}
	for f, body := range own {
		write(t, filepath.Join(dir, f), body, 0o644)
	}
	write(t, filepath.Join(dir, ".gitignore"), ".env\n.secrets", 0o644)
	write(t, filepath.Join(dir, ".claude/hooks/guard.sh"), "#!/bin/sh\necho an older guard\n", 0o644)
	write(t, filepath.Join(dir, settingsPath), `{
  "env": { "APP_MODE": "dev" },
  "autoMemoryEnabled": true,
  "permissions": {"allow": ["Bash(make test)", "Bash(git:*)"], "deny": ["Read(.secrets)", "Edit(.secrets)"]},
  "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "sh old-stop.sh && echo <done>"}]}]}
}`, 0o644)
	commitAll(t, dir)
	installed(t, sha, dir, "--from", h)

	if got := read(t, filepath.Join(dir, "CLAUDE.md")); got != own["CLAUDE.md"]+"\n"+fixtureBlock {
		t.Fatalf("CLAUDE.md %q", got)
	}
	for f, body := range own {
		if f != "CLAUDE.md" && read(t, filepath.Join(dir, f)) != body {
			t.Errorf("%s changed", f)
		}
	}
	samePayload(t, h, dir, payloadFull...)
	raw := read(t, filepath.Join(dir, settingsPath))
	if !strings.HasPrefix(raw, "{\n  \"env\": {\n    \"APP_MODE\": \"dev\"\n  },\n  \"autoMemoryEnabled\": false,") || !strings.Contains(raw, "&& echo <done>") {
		t.Fatalf("settings.json lost the project's key order or escaped its text:\n%s", raw)
	}
	want := jsonOf(t, `{
  "env": {"APP_MODE": "dev"},
  "autoMemoryEnabled": false,
  "permissions": {"defaultMode": "auto", "allow": ["Bash(git:*)", "Bash(taco:*)", "Bash(make test)"], "deny": ["Read(.secrets)", "Edit(.secrets)"]},
  "hooks": {
    "PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "taco hook guard-shell || exit 2"}]}, {"matcher": "Edit|Write", "hooks": [{"type": "command", "command": "taco hook guard-writes || exit 2"}]}],
    "Stop": [{"hooks": [{"type": "command", "command": "taco hook stop-gate", "timeout": 120}]}, {"hooks": [{"type": "command", "command": "sh old-stop.sh && echo <done>"}]}]
  },
  "enableAllProjectMcpServers": false,
  "enabledPlugins": {}
}`)
	if got := jsonOf(t, raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("settings.json merge:\n%v\nwant\n%v", got, want)
	}
	if got := read(t, filepath.Join(dir, ".gitignore")); got != ".env\n.secrets\nwork/scratch/\n.claude/settings.local.json\n" {
		t.Fatalf(".gitignore %q", got)
	}
	if got := gitT(t, dir, "config", "core.fsync"); got != "committed,reference" { // F67
		t.Fatalf("core.fsync %q", got)
	}
	unchanged(t, sha, dir, "--from", h)
}

func TestInitGitignore(t *testing.T) { // E102
	xdg := gitEnv(t)
	h, sha := fixture(t)
	// An older install's retired /plans/ line goes; every other line stays.
	dir := filepath.Join(t.TempDir(), "n")
	installed(t, sha, dir, "--from", h, "--prefix", "n")
	write(t, filepath.Join(dir, ".gitignore"), read(t, filepath.Join(dir, ".gitignore"))+"/plans/\n.dev.vars\n", 0o644)
	if n := installed(t, sha, dir, "--from", h); n != 1 {
		t.Fatalf("changed=%d", n)
	}
	if got := read(t, filepath.Join(dir, ".gitignore")); got != "work/scratch/\n.claude/settings.local.json\n.dev.vars\n" {
		t.Fatalf(".gitignore %q", got)
	}
	// A global exclude covers settings.local.json: no line for it.
	write(t, filepath.Join(xdg, "git", "ignore"), ".claude/settings.local.json\n", 0o644)
	gx := repo(t, filepath.Join(t.TempDir(), "gx"), "main")
	installed(t, sha, gx, "--from", h)
	if got := read(t, filepath.Join(gx, ".gitignore")); got != "work/scratch/\n" {
		t.Fatalf("with a global exclude: .gitignore %q", got)
	}
	unchanged(t, sha, gx, "--from", h)
}

func TestInitSessionRoles(t *testing.T) { // E103
	gitEnv(t)
	h, sha := fixture(t)
	ns := repo(t, filepath.Join(t.TempDir(), "ns"), "main")
	write(t, filepath.Join(ns, projectJSON), `{"prefix": "ns", "stages": [{"name": "unit", "run": "true"}], "format": []}`, 0o644)
	installed(t, sha, ns, "--from", h)
	pj := readJSON(t, filepath.Join(ns, projectJSON))
	// An existing `format` key is the project's own: left alone (I14, E103).
	if len(pj["sessions"].(map[string]any)) != 7 || !reflect.DeepEqual(pj["stages"], jsonOf(t, `[{"name": "unit", "run": "true"}]`)) || !reflect.DeepEqual(pj["format"], []any{}) {
		t.Fatalf("no sessions, or format moved: %v", pj)
	}
	// One without `format` does not gain it (IC5 cut, F2).
	nf := repo(t, filepath.Join(t.TempDir(), "nf"), "main")
	write(t, filepath.Join(nf, projectJSON), `{"prefix": "nf", "stages": []}`, 0o644)
	installed(t, sha, nf, "--from", h)
	if got := read(t, filepath.Join(nf, projectJSON)); !strings.HasPrefix(got, "{\n  \"prefix\": \"nf\",\n  \"stages\": [],\n  \"sessions\": {") {
		t.Fatalf("format written: %q", got)
	}
	unchanged(t, sha, nf, "--from", h)
}

func TestInitInstallContract(t *testing.T) { // E104
	gitEnv(t)
	h, sha := fixture(t)
	// UT-I16: an uncommitted payload edit never reaches an install.
	write(t, filepath.Join(h, "payload/.claude/rules/harness.md"), "uncommitted\n", 0o644)
	write(t, filepath.Join(h, "payload/.claude/untracked.md"), "x\n", 0o644)
	d := filepath.Join(t.TempDir(), "from-dirty")
	installed(t, sha, d, "--from", h)
	if read(t, filepath.Join(d, ".claude/rules/harness.md")) != "harness rules\n" {
		t.Fatal("an uncommitted edit shipped")
	}
	absent(t, d, ".claude/untracked.md")
	// secret_loads and UC2b's own keys: a project's own project.json is kept
	// byte for byte, so nothing of the harness's own fixtures enters it.
	own := repo(t, filepath.Join(t.TempDir(), "own"), "main")
	pj := `{"prefix": "os", "stages": [], "format": [], "build_order": "work/v0.0.1-build-order.md", "secret_loads": ["(npx )?wrangler secret bulk [A-Za-z0-9_./-]+"], "children": {"web": "../web", "api": "../api"}, "child_harness": {"web": {"entry": "/ready", "kickoff_dir": ".cursor/plans"}}, "sessions": {"common": {"model": "mine", "effort": "low", "mode": "auto", "use": "mine"}}}` + "\n"
	write(t, filepath.Join(own, projectJSON), pj, 0o644)
	installed(t, sha, own, "--from", h)
	if read(t, filepath.Join(own, projectJSON)) != pj {
		t.Fatal("the install changed a project's own project.json")
	}
	// F1: a loop's run/* and a parallel unit's unit/* branch install.
	for _, br := range []string{"run/x", "unit/r/u-1"} {
		r := repo(t, filepath.Join(t.TempDir(), "r"), br)
		installed(t, sha, r, "--from", h)
		unchanged(t, sha, r, "--from", h)
	}
}

func TestInitLeanAndCorpusLink(t *testing.T) { // E105
	gitEnv(t)
	h, sha := fixture(t)
	s := repo(t, filepath.Join(t.TempDir(), "lean-child"), "main")
	own := "# lean-child\n\nA child its parent renders.\n"
	write(t, filepath.Join(s, "CLAUDE.md"), own, 0o644)
	write(t, filepath.Join(s, ".claude/skills/child-ready/SKILL.md"), "ready\n", 0o644)
	write(t, filepath.Join(s, projectJSON), `{"prefix": "lc", "role": "child", "corpus": "../parent", "stages": []}`, 0o644)
	commitAll(t, s)
	installed(t, sha, s, "--from", h, "--profile", "lean")
	samePayload(t, h, s, payloadFull[:2]...)
	absent(t, s, payloadFull[2:]...)
	absent(t, s, "work/ledger.md", linkScript) // a string corpus installs nothing
	m := manifestOf(t, s)
	pj := readJSON(t, filepath.Join(s, projectJSON))
	if read(t, filepath.Join(s, "CLAUDE.md")) != own || m["profile"] != "lean" || listed(m, linkScript) || pj["sessions"] != nil || pj["corpus"] != "../parent" {
		t.Fatalf("lean: manifest %v, project.json %v", m, pj)
	}
	unchanged(t, sha, s, "--from", h) // the manifest keeps it lean

	installed(t, sha, s, "--from", h, "--profile", "full")
	samePayload(t, h, s, payloadFull...)
	if !strings.Contains(read(t, filepath.Join(s, "CLAUDE.md")), fixtureBlock) || manifestOf(t, s)["profile"] != nil {
		t.Fatal("full over lean: no block, or the manifest still lean")
	}
	installed(t, sha, s, "--from", h, "--profile", "lean")
	absent(t, s, payloadFull[2:]...)
	if got := read(t, filepath.Join(s, "CLAUDE.md")); got != own+"\n" || read(t, filepath.Join(s, ".claude/skills/child-ready/SKILL.md")) != "ready\n" {
		t.Fatalf("lean again: CLAUDE.md %q, or the child's own skill went", got)
	}
	unchanged(t, sha, s, "--from", h)

	// An old install's listed describe.sh: the manifest removes it.
	write(t, filepath.Join(s, linkScript), "#!/bin/sh\necho link\n", 0o755)
	write(t, filepath.Join(s, manifestPath), strings.Replace(read(t, filepath.Join(s, manifestPath)), `"files": [`, `"files": [`+"\n    \""+linkScript+"\",", 1), 0o644)
	installed(t, sha, s, "--from", h)
	absent(t, s, linkScript)
	if listed(manifestOf(t, s), linkScript) {
		t.Fatal("describe.sh still listed")
	}
	unchanged(t, sha, s, "--from", h)
	// A child's own describe.sh is kept, mode included, and never listed.
	oc := repo(t, filepath.Join(t.TempDir(), "own-link"), "main")
	write(t, filepath.Join(oc, linkScript), "#!/bin/sh\necho ours\n", 0o700)
	write(t, filepath.Join(oc, projectJSON), `{"prefix": "ol", "corpus": "../parent", "stages": []}`, 0o644)
	before := snap(t, filepath.Join(oc, linkScript))
	installed(t, sha, oc, "--from", h, "--profile", "lean")
	if snap(t, filepath.Join(oc, linkScript)) != before || listed(manifestOf(t, oc), linkScript) {
		t.Fatal("a child's own describe.sh was changed or listed")
	}
	unchanged(t, sha, oc, "--from", h)
}

func TestInitRemovalByManifest(t *testing.T) { // E106
	gitEnv(t)
	h, sha := fixture(t)
	r := repo(t, filepath.Join(t.TempDir(), "rm"), "main")
	write(t, filepath.Join(r, ".claude/skills/gone/SKILL.md"), "gone\n", 0o644)
	write(t, filepath.Join(r, ".claude/skills/mine/SKILL.md"), "mine\n", 0o644)
	write(t, filepath.Join(r, settingsPath), `{"permissions": {"defaultMode": "plan", "allow": ["Bash(gone)", "Bash(mine)"], "deny": ["Read(gone)"]}}`, 0o644)
	installed(t, sha, r, "--from", h)
	st := readJSON(t, filepath.Join(r, settingsPath))["permissions"].(map[string]any)
	if st["defaultMode"] != "plan" || !reflect.DeepEqual(st["allow"], jsonOf(t, `["Bash(git:*)", "Bash(taco:*)", "Bash(gone)", "Bash(mine)"]`)) || !reflect.DeepEqual(st["deny"], jsonOf(t, `["Read(gone)"]`)) {
		t.Fatalf("a first run with no manifest removed an entry, or replaced the project's defaultMode: %v", st)
	}
	if read(t, filepath.Join(r, ".claude/skills/gone/SKILL.md")) != "gone\n" {
		t.Fatal("a first run with no manifest removed a file")
	}
	m := manifestOf(t, r)
	if !reflect.DeepEqual(m["allow"], jsonOf(t, `["Bash(git:*)", "Bash(taco:*)"]`)) || !reflect.DeepEqual(m["deny"], []any{}) || m["hooks"] == nil {
		t.Fatalf("manifest %v", m)
	}

	// An older payload's manifest: it shipped skills/gone, Bash(gone),
	// Read(gone), and a directory where rules/harness.md is now a file.
	m["files"] = append(m["files"].([]any), ".claude/skills/gone/SKILL.md", ".claude/rules/harness.md/old.md")
	m["allow"] = append(m["allow"].([]any), "Bash(gone)")
	m["deny"] = append(m["deny"].([]any), "Read(gone)")
	b, _ := json.Marshal(m)
	write(t, filepath.Join(r, manifestPath), string(b), 0o644)
	os.Remove(filepath.Join(r, ".claude/rules/harness.md"))
	write(t, filepath.Join(r, ".claude/rules/harness.md/old.md"), "old\n", 0o644)
	installed(t, sha, r, "--from", h)
	absent(t, r, ".claude/skills/gone")
	samePayload(t, h, r, ".claude/rules/harness.md")
	st = readJSON(t, filepath.Join(r, settingsPath))["permissions"].(map[string]any)
	if !reflect.DeepEqual(st["allow"], jsonOf(t, `["Bash(git:*)", "Bash(taco:*)", "Bash(mine)"]`)) || !reflect.DeepEqual(st["deny"], []any{}) {
		t.Fatalf("dropped entries kept, or an unlisted one removed: %v", st)
	}
	if read(t, filepath.Join(r, ".claude/skills/mine/SKILL.md")) != "mine\n" || listed(manifestOf(t, r), ".claude/skills/gone/SKILL.md") {
		t.Fatal("an unlisted file went, or the manifest still lists the dropped file")
	}
	unchanged(t, sha, r, "--from", h)

	// A failed removal: exit 3 naming the file, the old manifest kept, and
	// the rerun removes it.
	if os.Geteuid() == 0 {
		t.Skip("root removes from a read-only directory")
	}
	stuck := filepath.Join(r, ".claude/skills/stuck")
	write(t, filepath.Join(stuck, "SKILL.md"), "stuck\n", 0o644)
	m = manifestOf(t, r)
	m["files"] = append(m["files"].([]any), ".claude/skills/stuck/SKILL.md")
	b, _ = json.Marshal(m)
	write(t, filepath.Join(r, manifestPath), string(b), 0o644)
	os.Chmod(stuck, 0o555)
	t.Cleanup(func() { os.Chmod(stuck, 0o755) })
	code, out, _ := tacoInit(t, r, "--from", h)
	if code != exitIncomplete || !strings.HasPrefix(out, "FAIL init: write .claude/skills/stuck/SKILL.md: ") || read(t, filepath.Join(r, manifestPath)) != string(b) {
		t.Fatalf("failed rm: code %d, out %q", code, out)
	}
	os.Chmod(stuck, 0o755)
	installed(t, sha, r, "--from", h)
	absent(t, r, ".claude/skills/stuck")
}

func TestInitDefaultModeByManifest(t *testing.T) { // E106
	gitEnv(t)
	h, sha := fixture(t)
	d := repo(t, filepath.Join(t.TempDir(), "dm"), "main")
	installed(t, sha, d, "--from", h)
	// dm sets settings' defaultMode and the manifest's record, reruns, and
	// returns the defaultMode the install leaves.
	dm := func(value, recorded string) any {
		st := readJSON(t, filepath.Join(d, settingsPath))
		st["permissions"].(map[string]any)["defaultMode"] = value
		b, _ := json.Marshal(st)
		write(t, filepath.Join(d, settingsPath), string(b), 0o644)
		m := manifestOf(t, d)
		delete(m, "defaultMode")
		if recorded != "" {
			m["defaultMode"] = recorded
		}
		b, _ = json.Marshal(m)
		write(t, filepath.Join(d, manifestPath), string(b), 0o644)
		installed(t, sha, d, "--from", h)
		return readJSON(t, filepath.Join(d, settingsPath))["permissions"].(map[string]any)["defaultMode"]
	}
	if got := dm("plan", "plan"); got != "auto" {
		t.Errorf("equal to the manifest's record: %v, want the payload's", got)
	}
	if got := dm("default", "plan"); got != "default" {
		t.Errorf("the project's own: %v, want kept", got)
	}
	if got := dm("plan", ""); got != "plan" || manifestOf(t, d)["defaultMode"] != "auto" {
		t.Errorf("no record: %v kept, and the record written", got)
	}
	// D8: a payload that drops defaultMode drops a recorded auto on the rerun.
	write(t, filepath.Join(h, "payload", settingsPath), strings.Replace(fixtureSettings, `"defaultMode": "auto", `, "", 1), 0o644)
	commitAll(t, h)
	sha = gitT(t, h, "rev-parse", "HEAD")
	if got := dm("auto", "auto"); got != nil {
		t.Errorf("the payload dropped defaultMode, the recorded auto stayed: %v", got)
	}
	if _, ok := manifestOf(t, d)["defaultMode"]; ok {
		t.Errorf("the manifest still records a defaultMode the payload dropped")
	}
}

func TestInitCorpus(t *testing.T) { // E107
	gitEnv(t)
	h, sha := fixture(t)
	c := filepath.Join(t.TempDir(), "corpus-app")
	installed(t, sha, c, "--from", h, "--corpus")
	samePayload(t, h, c, append(append(payloadFull, moduleFiles...), seeds...)...)
	md := read(t, filepath.Join(c, "CLAUDE.md"))
	if !hasLine(md, lookupLine) || !hasLine(md, decideLine) || !reflect.DeepEqual(readJSON(t, filepath.Join(c, projectJSON))["corpus"], jsonOf(t, `{"areas": ["all"]}`)) {
		t.Fatalf("--corpus: CLAUDE.md %q", md)
	}
	unchanged(t, sha, c, "--from", h, "--corpus")
	unchanged(t, sha, c, "--from", h) // the manifest keeps the module
	// A listed module file the module dropped is removed, and nothing else.
	write(t, filepath.Join(c, ".claude/skills/old-corpus/SKILL.md"), "old\n", 0o644)
	m := manifestOf(t, c)
	m["files"] = append(m["files"].([]any), ".claude/skills/old-corpus/SKILL.md")
	b, _ := json.Marshal(m)
	write(t, filepath.Join(c, manifestPath), string(b), 0o644)
	if n := installed(t, sha, c, "--from", h); n != 2 {
		t.Fatalf("changed=%d, want the file and the manifest", n)
	}
	absent(t, c, ".claude/skills/old-corpus")
	// D10: the module is found by its record-decision skill, so a module
	// without hash-specs.sh (after C.2) still refreshes and drops the script.
	h2, _ := fixture(t)
	os.Remove(filepath.Join(h2, "modules/corpus", moduleFiles[0]))
	commitAll(t, h2)
	installed(t, gitT(t, h2, "rev-parse", "HEAD"), c, "--from", h2)
	absent(t, c, moduleFiles[0])
	samePayload(t, h2, c, moduleFiles[1])
	unchanged(t, gitT(t, h2, "rev-parse", "HEAD"), c, "--from", h2)

	// Into an existing repo: its CLAUDE.md and its own seed kept, the missing
	// seeds added, and the two lines to paste printed before the OK line.
	oc := repo(t, filepath.Join(t.TempDir(), "oc"), "main")
	ownMD := "# oc\n\nOur own status.\nLook up: our wiki.\n"
	write(t, filepath.Join(oc, "CLAUDE.md"), ownMD, 0o644)
	write(t, filepath.Join(oc, "docs/decisions.md"), "# Our decisions\n", 0o644)
	code, out, _ := tacoInit(t, oc, "--from", h, "--corpus")
	if lines := strings.Split(out, "\n"); code != exitOK || lines[0] != lookupLine || lines[1] != decideLine || lines[2] != riskLine || !okInit.MatchString(lastLine(out)) {
		t.Fatalf("existing repo: code %d, out %q", code, out)
	}
	if !strings.HasPrefix(read(t, filepath.Join(oc, "CLAUDE.md")), ownMD) || read(t, filepath.Join(oc, "docs/decisions.md")) != "# Our decisions\n" {
		t.Fatal("existing repo: its CLAUDE.md text or its own seed changed")
	}
	samePayload(t, h, oc, "docs/toc.md", "docs/doc-spec.md")

	// A corpus of its own (D15): no module installed over its hash-specs.sh;
	// every file of it byte- and mode-equal and listed nowhere.
	ow := repo(t, filepath.Join(t.TempDir(), "own"), "main")
	write(t, filepath.Join(ow, ".claude/scripts/hash-specs.sh"), "#!/bin/sh\necho ours\n", 0o700)
	write(t, filepath.Join(ow, ".claude/scripts/describe.sh"), "#!/bin/sh\necho our describe\n", 0o755)
	write(t, filepath.Join(ow, "docs/spec.md"), "# Spec\n", 0o644)
	ownSnap := func() string {
		return snap(t, filepath.Join(ow, "docs")) + snap(t, filepath.Join(ow, ".claude/scripts/hash-specs.sh")) + snap(t, filepath.Join(ow, ".claude/scripts/describe.sh"))
	}
	before := ownSnap()
	installed(t, sha, ow, "--from", h)
	absent(t, ow, ".claude/skills/record-decision")
	if ownSnap() != before {
		t.Fatal("own corpus: a file of it changed")
	}
	for _, f := range manifestOf(t, ow)["files"].([]any) {
		if strings.Contains(f.(string), "hash-specs") || strings.Contains(f.(string), "describe") {
			t.Fatalf("own corpus: the manifest lists %v", f)
		}
	}
	unchanged(t, sha, ow, "--from", h)
}

func TestInitSettingsHooks(t *testing.T) { // E108
	gitEnv(t)
	h, sha := fixture(t)
	hk := repo(t, filepath.Join(t.TempDir(), "own-hook"), "main")
	mark := `{"matcher": "Edit|Write", "hooks": [{"type": "command", "command": "sh mark-edit.sh"}]}`
	write(t, filepath.Join(hk, ".claude/hooks/mark-edit.sh"), "#!/bin/sh\n", 0o755)
	write(t, filepath.Join(hk, settingsPath), `{"hooks": {"PostToolUse": [`+mark+`], "PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "sh mine.sh || exit 2"}]}]}}`, 0o644)
	commitAll(t, hk)
	want := jsonOf(t, `{
  "PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "taco hook guard-shell || exit 2"}]}, {"matcher": "Edit|Write", "hooks": [{"type": "command", "command": "taco hook guard-writes || exit 2"}]}, {"matcher": "Bash", "hooks": [{"type": "command", "command": "sh mine.sh || exit 2"}]}],
  "PostToolUse": [`+mark+`],
  "Stop": [{"hooks": [{"type": "command", "command": "taco hook stop-gate", "timeout": 120}]}]
}`)
	kept := func(when string) {
		t.Helper()
		if got := readJSON(t, filepath.Join(hk, settingsPath))["hooks"]; !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: hooks %v", when, got)
		}
	}
	installed(t, sha, hk, "--from", h)
	kept("install")
	m := manifestOf(t, hk)
	if listed(m, ".claude/hooks/mark-edit.sh") || !reflect.DeepEqual(m["hooks"], jsonOf(t, fixtureSettings).(map[string]any)["hooks"]) {
		t.Fatalf("manifest %v", m)
	}
	unchanged(t, sha, hk, "--from", h)
	// A payload binding an older payload had and this one dropped: recorded
	// and still bound, it is removed; the project's own stay.
	old := jsonOf(t, `{"hooks": [{"type": "command", "command": "sh old.sh"}]}`)
	m["hooks"].(map[string]any)["Stop"] = append(m["hooks"].(map[string]any)["Stop"].([]any), old)
	b, _ := json.Marshal(m)
	write(t, filepath.Join(hk, manifestPath), string(b), 0o644)
	st := readJSON(t, filepath.Join(hk, settingsPath))
	st["hooks"].(map[string]any)["Stop"] = append(st["hooks"].(map[string]any)["Stop"].([]any), old)
	b, _ = json.Marshal(st)
	write(t, filepath.Join(hk, settingsPath), string(b), 0o644)
	installed(t, sha, hk, "--from", h)
	kept("rerun over a dropped binding")
}

func TestInitEdges(t *testing.T) { // E109
	gitEnv(t)
	h, sha := fixture(t)
	// An older block is replaced in place, the text around it kept.
	blk := repo(t, filepath.Join(t.TempDir(), "blk"), "main")
	write(t, filepath.Join(blk, "CLAUDE.md"), "# blk\n\nown text\n<!-- harness:begin: an older block -->\nold rules\n<!-- harness:end -->\n\ntail text\n", 0o644)
	commitAll(t, blk) // an uncommitted block is refused (tgtab F1)
	installed(t, sha, blk, "--from", h)
	if got := read(t, filepath.Join(blk, "CLAUDE.md")); got != "# blk\n\nown text\n"+fixtureBlock+"\ntail text\n" {
		t.Fatalf("block replace: %q", got)
	}
	// A harness named through a symlink installs from the checkout it links to.
	ln := filepath.Join(t.TempDir(), "harness")
	if err := os.Symlink(h, ln); err != nil {
		t.Fatal(err)
	}
	via := filepath.Join(t.TempDir(), "via-link")
	installed(t, sha, via, "--from", ln)
	samePayload(t, h, via, payloadFull...)
	// A write that fails partway: exit 3, naming it, and no manifest.
	if os.Geteuid() == 0 {
		t.Skip("root writes into a read-only directory")
	}
	ro := repo(t, filepath.Join(t.TempDir(), "ro"), "main")
	hooks := filepath.Join(ro, ".claude/hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	os.Chmod(hooks, 0o555)
	t.Cleanup(func() { os.Chmod(hooks, 0o755) })
	code, out, _ := tacoInit(t, ro, "--from", h)
	if code != exitIncomplete || out != "FAIL init: write .claude/hooks/guard.sh: permission denied; rerun once the cause is fixed\n" {
		t.Fatalf("partial write: code %d, out %q", code, out)
	}
	absent(t, ro, manifestPath)
}

func TestInitRefusals(t *testing.T) { // E110, the refusal half: exit 1, nothing written
	gitEnv(t)
	h, _ := fixture(t)
	w := t.TempDir()
	refused := func(name, watch, want string, args ...string) {
		t.Helper()
		before := snap(t, watch)
		code, out, _ := tacoInit(t, args...)
		switch {
		case code != exitFail || !strings.HasPrefix(out, "FAIL init: ") || !strings.HasSuffix(out, "; nothing written\n"):
			t.Errorf("%s: code %d, out %q", name, code, out)
		case !strings.Contains(out, want):
			t.Errorf("%s: %q does not name %q", name, out, want)
		case snap(t, watch) != before:
			t.Errorf("%s: wrote into %s", name, watch)
		}
	}
	at := func(name string) string { return filepath.Join(w, name) }
	mk := func(name, branch string, files map[string]string) string {
		t.Helper()
		d := repo(t, at(name), branch)
		for f, body := range files {
			write(t, filepath.Join(d, f), body, 0o644)
		}
		return d
	}

	write(t, at("a-file"), "x\n", 0o644)
	refused("a file", at("a-file"), "is a file", at("a-file"), "--from", h)
	write(t, at("plain/f"), "x\n", 0o644)
	refused("a non-repo folder", at("plain"), "not the root of a Git work tree", at("plain"), "--from", h)
	sub := mk("sub", "main", map[string]string{"src/f": "x\n"})
	refused("a subfolder of a repo", sub, "not the root of a Git work tree", filepath.Join(sub, "src"), "--from", h)
	for _, br := range []string{"trunk", "runx", "unitx"} {
		refused("branch "+br, mk(br, br, nil), "branch -m "+br+" main", at(br), "--from", h)
	}
	det := mk("detached", "main", nil)
	gitT(t, det, "checkout", "-q", "--detach")
	refused("a detached HEAD", det, "detached HEAD", det, "--from", h)
	lnRepo := mk("ln/repo", "main", nil)
	write(t, at("ln/outside.md"), "outside\n", 0o644)
	os.Symlink("../outside.md", filepath.Join(lnRepo, "CLAUDE.md"))
	refused("a CLAUDE.md symlinked outside", at("ln"), "CLAUDE.md is a symlink", lnRepo, "--from", h)
	for name, md := range map[string]string{
		"one":        "# m\n<!-- harness:begin -->\n",
		"two-begins": "<!-- harness:begin -->\n<!-- harness:begin -->\n<!-- harness:end -->\n",
		"reversed":   "<!-- harness:end -->\n<!-- harness:begin -->\n",
	} {
		d := mk("m-"+name, "main", map[string]string{"CLAUDE.md": md})
		refused("markers "+name, d, "harness:", d, "--from", h)
	}
	pj := mk("pj", "main", map[string]string{projectJSON: `{"prefix": "abc", "stages": []}`})
	refused("--prefix unlike project.json's", pj, "differs", pj, "--from", h, "--prefix", "xyz")
	refused("a derived prefix herdr cannot carry", w, "pass --prefix", at("9lives"), "--from", h)
	refused("the harness's payload/", h, "payload/ or modules/", filepath.Join(h, "payload"), "--from", h)
	refused("the harness's modules/", h, "payload/ or modules/", filepath.Join(h, "modules", "x"), "--from", h)
	refused("a harness that is no checkout", w, "not a Git checkout", at("p"), "--from", at("plain"))
	for name, body := range map[string]string{"unparseable": "{\n", "two values": "{} {}", "allow not a list": `{"permissions": {"allow": "Bash(ls)"}}`, "hooks not lists": `{"hooks": {"Stop": {}}}`} {
		d := mk("st-"+strings.ReplaceAll(name, " ", "-"), "main", map[string]string{settingsPath: body})
		refused("settings.json "+name, d, "settings.json", d, "--from", h)
	}
	for name, body := range map[string]string{"unparseable": "{\n", "no-prefix": `{"stages": []}`} {
		d := mk("pj-"+name, "main", map[string]string{projectJSON: body})
		refused("project.json "+name, d, "no valid prefix", d, "--from", h)
	}
	for name, c := range map[string]string{"absolute": "/srv/parent", "empty": ""} {
		d := mk("corpus-"+name, "main", map[string]string{projectJSON: fmt.Sprintf(`{"prefix": "cx", "corpus": %q}`, c)})
		refused("a corpus string "+name, d, "must be a path relative to the root", d, "--from", h)
	}
	for i, f := range []string{".claude/../x.txt", "x.txt", projectJSON, ".claude//a"} {
		d := mk(fmt.Sprintf("man-%d", i), "main", map[string]string{manifestPath: fmt.Sprintf(`{"files": [%q], "allow": [], "deny": []}`, f)})
		refused("a manifest naming "+f, d, manifestPath, d, "--from", h)
	}
	for name, body := range map[string]string{"unparseable": "{\n", "no allow": `{"files": [], "deny": []}`, "a null file": `{"files": [null], "allow": [], "deny": []}`, "profile full": `{"files": [], "allow": [], "deny": [], "profile": "full"}`} {
		d := mk("manb-"+strings.ReplaceAll(name, " ", "-"), "main", map[string]string{manifestPath: body})
		refused("a manifest "+name, d, manifestPath, d, "--from", h)
	}
	ml := mk("man-ln/repo", "main", map[string]string{manifestPath: `{"files": [".claude/skills/ln/SKILL.md"], "allow": [], "deny": []}`})
	write(t, at("man-ln/out/SKILL.md"), "x\n", 0o644)
	os.MkdirAll(filepath.Join(ml, ".claude/skills"), 0o755)
	os.Symlink("../../../out", filepath.Join(ml, ".claude/skills/ln"))
	refused("a manifest path through a symlinked directory", at("man-ln"), ".claude/skills/ln is a symlink", ml, "--from", h)
	// A directory where init writes a file, or a file where it needs a
	// directory, unless the manifest lists it as gone.
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"harness-md": {map[string]string{".claude/rules/harness.md/mine.txt": "mine\n"}, ".claude/rules/harness.md is a directory"},
		"claude-md":  {map[string]string{"CLAUDE.md/x.txt": "x\n"}, "CLAUDE.md is a directory"},
		"gitignore":  {map[string]string{".gitignore/x": "x\n"}, ".gitignore is a directory"},
		"rules-file": {map[string]string{".claude/rules": "x\n"}, ".claude/rules is not a directory"},
		"gone-more":  {map[string]string{".claude/rules/harness.md/old.md": "old\n", ".claude/rules/harness.md/new.md": "new\n", manifestPath: `{"files": [".claude/rules/harness.md/old.md"], "allow": [], "deny": []}`}, ".claude/rules/harness.md is a directory"},
		"ledger-dir": {map[string]string{"work/ledger.md/x": "x\n"}, "work/ledger.md is a directory"},
		"work-file":  {map[string]string{"work": "x\n"}, "work is not a directory"},
	} {
		d := mk("clash-"+name, "main", c.files)
		refused("clash "+name, d, c.want, d, "--from", h)
	}
	docs := mk("docs-file", "main", map[string]string{"docs": "x\n"})
	refused("--corpus where docs is a file", docs, "docs is not a directory", docs, "--from", h, "--corpus")
	ld := mk("ln-docs/repo", "main", nil)
	os.MkdirAll(at("ln-docs/elsewhere"), 0o755)
	os.Symlink("../elsewhere", filepath.Join(ld, "docs"))
	refused("--corpus where docs is a symlink", at("ln-docs"), "docs is a symlink", ld, "--from", h, "--corpus")
	// A harness without modules/: --corpus and a string corpus need them.
	bare := t.TempDir()
	gitT(t, bare, "init", "-q", "-b", "main")
	write(t, filepath.Join(bare, "payload/CLAUDE.md"), fixtureBlock, 0o644)
	write(t, filepath.Join(bare, "payload", settingsPath), fixtureSettings, 0o644)
	commitAll(t, bare)
	refused("--corpus from a harness without modules/corpus/", w, "modules/corpus/", at("c"), "--from", bare, "--corpus")
	sl := mk("str-link", "main", map[string]string{projectJSON: `{"prefix": "sl", "corpus": "../parent"}`})
	installed(t, gitT(t, bare, "rev-parse", "HEAD"), sl, "--from", bare, "--profile", "lean") // a string corpus needs no module
	absent(t, sl, linkScript)
	// The corpus module installed, then lean asked for.
	lm := filepath.Join(w, "lean-mod")
	installed(t, gitT(t, h, "rev-parse", "HEAD"), lm, "--from", h, "--corpus")
	refused("lean over the corpus module", lm, "the lean profile carries none", lm, "--from", h, "--profile", "lean")

	// A manifest-gone file where the payload needs a directory installs.
	gp := mk("gone-parent", "main", map[string]string{".claude/rules": "old\n", manifestPath: `{"files": [".claude/rules"], "allow": [], "deny": []}`})
	installed(t, gitT(t, h, "rev-parse", "HEAD"), gp, "--from", h)
	samePayload(t, h, gp, ".claude/rules/harness.md")
	// So does a rerun without --corpus over a docs symlink: it writes nothing there.
	os.Rename(filepath.Join(lm, "docs"), filepath.Join(w, "lm-docs"))
	os.Symlink(filepath.Join(w, "lm-docs"), filepath.Join(lm, "docs"))
	unchanged(t, gitT(t, h, "rev-parse", "HEAD"), lm, "--from", h)
}

func TestInitPin(t *testing.T) {
	gitEnv(t)
	h, sha := fixture(t)
	old := rev
	rev = pin
	defer func() { rev = old }()
	d := filepath.Join(t.TempDir(), "pinned")
	code, out, _ := tacoInit(t, d, "--from", h)
	if code != exitOK || !strings.HasSuffix(out, " taco="+pin+"\n") || readJSON(t, filepath.Join(d, projectJSON))["taco"] != pin {
		t.Fatalf("pin: code %d, out %q", code, out)
	}
	unchanged(t, sha, d, "--from", h)
	// custom D2: another version's rerun keeps the pin. With the pinned build
	// missing it refuses, naming both routes; with it, it runs that build.
	rev = "bbbbbbbbbbbb"
	before := snap(t, d)
	code, out, _ = tacoInit(t, d, "--from", h)
	if code != exitFail || out != "FAIL init: "+pin+" is pinned and not installed: taco install "+pin+" to repair, or taco update "+d+" to upgrade\n" || snap(t, d) != before {
		t.Fatalf("missing pinned build: code %d, out %q", code, out)
	}
	fakeStore(t, filepath.Join(os.Getenv("XDG_DATA_HOME"), "taco"))
	code, out, _ = tacoInit(t, d, "--from", h)
	if code != 7 || out != "init: "+d+" is pinned to "+pin+"; running it (an upgrade is taco update)\npinned init "+d+" --from "+h+"\n" || snap(t, d) != before {
		t.Fatalf("rerun by another version: code %d, out %q", code, out)
	}
	// A tagged build (D5) pins its tag on a first install.
	rev = "v0.0.2-scratch.1"
	tg := filepath.Join(t.TempDir(), "tagged")
	if installed(t, sha, tg, "--from", h); readJSON(t, filepath.Join(tg, projectJSON))["taco"] != rev {
		t.Fatal("tag pin")
	}
	// A dev build moves no pin, and runs itself.
	rev = "dev"
	unchanged(t, sha, d, "--from", h)
	if readJSON(t, filepath.Join(d, projectJSON))["taco"] != pin {
		t.Fatal("a dev build moved the pin")
	}
}

// custom D2 with --parent: both pinned to one P runs P; pins that differ, and
// a first-install repo beside a pinned parent, are refused, nothing written.
func TestInitPinParent(t *testing.T) {
	gitEnv(t)
	h, _ := fixture(t)
	old := rev
	rev = pin
	defer func() { rev = old }()
	ws := t.TempDir()
	app, par := filepath.Join(ws, "app"), filepath.Join(ws, "app-parent")
	if code, out, _ := tacoInit(t, app, "--from", h, "--parent", par); code != exitOK {
		t.Fatalf("install: code %d, out %q", code, out)
	}
	rev = "bbbbbbbbbbbb"
	fakeStore(t, filepath.Join(os.Getenv("XDG_DATA_HOME"), "taco"))
	before := snap(t, ws)
	if code, out, _ := tacoInit(t, app, "--from", h, "--parent", par); code != 7 || !strings.HasSuffix(out, "\npinned init "+app+" --from "+h+" --parent "+par+"\n") || snap(t, ws) != before {
		t.Fatalf("one pin: code %d, out %q", code, out)
	}
	refused := func(name string, want []string, args ...string) {
		t.Helper()
		before := snap(t, ws)
		code, out, _ := tacoInit(t, args...)
		if code != exitFail || !strings.HasPrefix(out, "FAIL init: --parent installs both at one version") || !strings.HasSuffix(out, "; nothing written\n") || snap(t, ws) != before {
			t.Fatalf("%s: code %d, out %q", name, code, out)
		}
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("%s: %q does not name %q", name, out, w)
			}
		}
	}
	ppj := filepath.Join(par, projectJSON)
	write(t, ppj, strings.Replace(read(t, ppj), pin, "cccccccccccc", 1), 0o644)
	refused("pins differ", []string{app + " is pinned to " + pin, par + " is pinned to cccccccccccc", "taco update " + app, "taco update " + par}, app, "--from", h, "--parent", par)
	write(t, ppj, strings.Replace(read(t, ppj), "cccccccccccc", pin, 1), 0o644)
	kid := filepath.Join(ws, "kid")
	refused("a first install beside a pinned parent", []string{kid + " is not installed", "taco update " + par}, kid, "--from", h, "--parent", par)
	absent(t, kid)
}

// custom D3: the manifest records the payload's version and each installed
// file's git blob id, the block's inner lines under CLAUDE.md; it round-trips,
// and a manifest of the older shape, or with a key this build does not know,
// still parses.
func TestInitRecord(t *testing.T) {
	gitEnv(t)
	h, sha := fixture(t)
	d := repo(t, filepath.Join(t.TempDir(), "rec"), "main")
	installed(t, sha, d, "--from", h)
	m := manifestOf(t, d)
	hs, _ := m["hashes"].(map[string]any)
	if m["payload"] != sha || len(hs) != len(payloadFull)+1 {
		t.Fatalf("record: %v", m)
	}
	for _, r := range payloadFull {
		if hs[r] != gitT(t, d, "hash-object", r) {
			t.Errorf("%s: hash %v, git %s", r, hs[r], gitT(t, d, "hash-object", r))
		}
	}
	in := filepath.Join(t.TempDir(), "inner")
	write(t, in, "rules\n", 0o644) // the fixture block's inner lines
	if want := gitT(t, h, "hash-object", in); hs["CLAUDE.md"] != want {
		t.Errorf("CLAUDE.md: hash %v, git %s", hs["CLAUDE.md"], want)
	}
	if want := gitT(t, h, "rev-parse", "HEAD:payload/.claude/rules/harness.md"); hs[".claude/rules/harness.md"] != want {
		t.Errorf("not the payload's blob: %v, %s", hs[".claude/rules/harness.md"], want)
	}
	pm, err := parseManifest([]byte(read(t, filepath.Join(d, manifestPath))))
	if err != nil || pm.payload != sha || len(pm.hashes) != len(hs) || pm.hashes["CLAUDE.md"] != hs["CLAUDE.md"] {
		t.Fatalf("round-trip: %v %+v", err, pm)
	}
	older := `{"files": [".claude/rules/harness.md"], "allow": [], "deny": [], "hooks": {}, "pending": [], "later": 1}`
	if om, err := parseManifest([]byte(older)); err != nil || om.payload != "" || om.hashes != nil {
		t.Fatalf("older shape: %v %+v", err, om)
	}
	for _, bad := range []string{`"payload": 1`, `"hashes": []`, `"hashes": {"a": 1}`} {
		if _, err := parseManifest([]byte(`{"files": [], "allow": [], "deny": [], ` + bad + `}`)); err == nil {
			t.Errorf("%s parsed", bad)
		}
	}
}

// The user level printed by default (setup D2, done 2): every install prints
// the risk line, the trust step, the export and the missing lines, and
// writes nothing outside the target.
func TestInitUserPrint(t *testing.T) {
	gitEnv(t)
	h, _ := fixture(t)
	conf := os.Getenv("CLAUDE_CONFIG_DIR")
	write(t, filepath.Join(conf, "settings.json"), `{"model": "m"}`, 0o644)
	before := snap(t, conf)
	d := filepath.Join(t.TempDir(), "up")
	code, out, _ := tacoInit(t, d, "--from", h, "--corpus")
	if code != exitOK || snap(t, conf) != before || exists(filepath.Join(os.Getenv("HOME"), ".claude")) || exists(filepath.Join(os.Getenv("HOME"), ".claude.json")) {
		t.Fatalf("print: code %d, or a user file changed; out %q", code, out)
	}
	for _, l := range userLines(filepath.Dir(d), time.Now().Format(time.DateOnly), true) {
		if !strings.Contains(out, "paste: "+string(marshal(l))+" (or rerun with --edit-user)\n") {
			t.Errorf("print: no paste line for %s", lineKey(l))
		}
	}
	for _, want := range []string{riskLine + "\n", "trust: Claude Code applies the project's allow rules only once the folder is trusted; run claude once at " + realpath(d) + " and accept", "paste: export CLAUDE_CONFIG_DIR=" + conf + "\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("print: no %q in %q", want, out)
		}
	}
	if !okInit.MatchString(lastLine(out)) {
		t.Fatalf("print: last line %q", lastLine(out))
	}
}

// --edit-user (setup D3): appended once, nothing replaced, order and mode
// kept, a symlink's link kept, an unparsable file refused before any write.
func TestInitEditUser(t *testing.T) {
	gitEnv(t)
	h, _ := fixture(t)
	conf := os.Getenv("CLAUDE_CONFIG_DIR")
	real := filepath.Join(t.TempDir(), "dotfiles-settings.json")
	write(t, real, `{"model": "m", "autoMode": {"environment": ["Delegated-authority: mine"], "soft_deny": ["x"]}, "zeta": 1}`, 0o640)
	os.Chmod(real, 0o640)
	if err := os.Symlink(real, filepath.Join(conf, "settings.json")); err != nil {
		t.Fatal(err)
	}
	d := filepath.Join(t.TempDir(), "eu")
	code, out, _ := tacoInit(t, d, "--from", h, "--edit-user")
	if code != exitOK || !strings.Contains(out, "user: merged 4 lines into "+real+"'s autoMode.environment\n") || strings.Contains(out, "autoMode.environment has no") {
		t.Fatalf("edit: code %d, out %q", code, out)
	}
	if fi, err := os.Lstat(filepath.Join(conf, "settings.json")); err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		t.Fatal("edit: the symlink was replaced")
	}
	if fi, _ := os.Stat(real); fi.Mode().Perm() != 0o640 {
		t.Fatalf("edit: mode %v, want 0640", fi.Mode().Perm())
	}
	o, err := decodeObj([]byte(read(t, real)))
	if err != nil || !reflect.DeepEqual(o.keys, []string{"model", "autoMode", "zeta"}) || !reflect.DeepEqual(sub(o, "autoMode").keys, []string{"environment", "soft_deny"}) {
		t.Fatalf("edit: keys or order changed: %s", read(t, real))
	}
	got, _ := strList(sub(o, "autoMode").vals["environment"])
	want := append([]string{"Delegated-authority: mine"}, userLines(filepath.Dir(d), time.Now().Format(time.DateOnly), false)[1:]...)
	if !reflect.DeepEqual(got, want) || canon(sub(o, "autoMode").vals["soft_deny"]) != `["x"]` {
		t.Fatalf("edit: environment %q", got)
	}
	// A rerun appends nothing and leaves the file's bytes.
	b := read(t, real)
	if code, out, _ := tacoInit(t, d, "--from", h, "--edit-user"); code != exitOK || strings.Contains(out, "user: merged") || read(t, real) != b {
		t.Fatalf("rerun: code %d, out %q", code, out)
	}
	// --corpus adds its one line.
	if code, out, _ := tacoInit(t, d, "--from", h, "--edit-user", "--corpus"); code != exitOK || !strings.Contains(out, "user: merged 1 lines") || !strings.Contains(read(t, real), "**Developer-decided corpus rules**") {
		t.Fatalf("corpus: code %d, out %q", code, out)
	}
	// An absent file is made, 0600.
	os.Remove(filepath.Join(conf, "settings.json"))
	if code, out, _ := tacoInit(t, d, "--from", h, "--edit-user"); code != exitOK || !strings.Contains(out, "user: merged 6 lines") {
		t.Fatalf("absent: code %d, out %q", code, out)
	}
	if fi, _ := os.Stat(filepath.Join(conf, "settings.json")); fi.Mode().Perm() != 0o600 {
		t.Fatalf("absent: mode %v", fi.Mode().Perm())
	}
	// A file that does not parse, or a non-list environment: refused, nothing written.
	for _, bad := range []string{`{"model": `, `{"autoMode": {"environment": "one"}}`, `{"autoMode": []}`} {
		write(t, filepath.Join(conf, "settings.json"), bad, 0o644)
		n := filepath.Join(t.TempDir(), "never")
		if code, out, _ := tacoInit(t, n, "--from", h, "--edit-user"); code != exitFail || !strings.HasPrefix(out, "FAIL init: --edit-user: ") || !strings.HasSuffix(out, "; nothing written\n") || exists(n) || read(t, filepath.Join(conf, "settings.json")) != bad {
			t.Fatalf("bad %q: code %d, out %q", bad, code, out)
		}
	}
}

// The audit (setup D4, done 3): each user and machine row, seeded, prints its
// finding and paste line before the OK line; the project rows are B.1's.
func TestInitAudit(t *testing.T) {
	gitEnv(t)
	h, sha := fixture(t)
	conf := os.Getenv("CLAUDE_CONFIG_DIR")
	d := filepath.Join(t.TempDir(), "au")
	installed(t, sha, d, "--from", h)
	root := realpath(d)
	write(t, filepath.Join(conf, "settings.json"), `{"permissions": {
	  "deny": ["Bash(git push:*)", "Bash(taco:*)"],
	  "allow": ["Bash(uuidgen)", "Bash(realpath:*)", "Edit(/`+conf+`/plans/**)"],
	  "additionalDirectories": ["`+conf+`/plans"],
	  "disableAutoMode": "disable", "disableBypassPermissionsMode": "disable"}}`, 0o644)
	sj := filepath.Join(d, settingsPath)
	s := read(t, sj)
	write(t, sj, strings.Replace(s, "{", `{"autoMode": {},`, 1), 0o644)
	code, out, _ := tacoInit(t, d, "--from", h)
	uf := filepath.Join(conf, "settings.json")
	for _, want := range []string{
		"audit project .claude/settings.json: `autoMode` is ignored in project settings",
		"audit user " + uf + ": autoMode.environment has no Delegated authority line; paste: \"Delegated authority: ",
		"audit user " + uf + ": a permissions.deny entry blocks the payload's allow `Bash(taco:*)` (a deny wins at every level); paste: delete that deny entry\n",
		"audit user " + uf + ": `permissions.disableAutoMode` is set, so auto mode is off by your own choice, and TACO's sessions ask for what auto mode would allow; paste: delete \"disableAutoMode\" to turn auto mode on\n",
		"audit user " + uf + ": `permissions.disableBypassPermissionsMode` is set, so bypassPermissions is off by your own choice; TACO starts no session in it; paste: nothing needed\n",
		"audit user " + uf + ": permissions.allow `Bash(uuidgen)` is dead: taco no longer calls it; paste: delete it\n",
		"audit user " + uf + ": permissions.allow `Bash(realpath:*)` is dead: taco no longer calls it; paste: delete it\n",
		"audit user " + uf + ": a permissions.allow rule on the config dir's plans/ is dead: the payload's plansDirectory keeps plan files in the project; paste: delete it\n",
		"audit user " + uf + ": a permissions.additionalDirectories entry for the config dir's plans/ is dead: the payload's plansDirectory keeps plan files in the project; paste: delete it\n",
		"audit machine " + filepath.Join(conf, ".claude.json") + ": trust is not accepted for " + root + ", so Claude Code drops the project's allow rules there; paste: run claude once at " + root + " and accept the trust dialog (or start the session by taco spawn, which accepts it)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q", want)
		}
	}
	if code != exitOK || !okInit.MatchString(lastLine(out)) || strings.Contains(out, "`Bash(git:*)`") {
		t.Fatalf("audit: code %d, out %q", code, out)
	}
	// An account a launcher chose is no setting to export: no config: line,
	// and the trust read is the account's a new session starts on (F89).
	bin, active := t.TempDir(), t.TempDir()
	write(t, filepath.Join(bin, "omarchy-agent-account-home"), "#!/bin/sh\necho "+active+"\n", 0o755)
	path := os.Getenv("PATH")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+path)
	t.Setenv(accountPin, conf)
	if _, out, _ = tacoInit(t, d, "--from", h); strings.Contains(out, "config: ") || !strings.Contains(out, filepath.Join(active, ".claude.json")) {
		t.Errorf("a launcher's account: %q", out)
	}
	os.Unsetenv(accountPin)
	t.Setenv("PATH", path)

	// Trust accepted for the root, and the rows clear; CLAUDE_CONFIG_DIR unset
	// with no ~/.claude is its row, and the trust file is then ~/.claude.json.
	write(t, filepath.Join(conf, ".claude.json"), `{"projects": {"`+root+`": {"hasTrustDialogAccepted": true}}}`, 0o644)
	write(t, uf, `{}`, 0o644)
	if _, out, _ := tacoInit(t, d, "--from", h); strings.Contains(out, "audit machine") || strings.Contains(out, "audit user "+uf+": a ") {
		t.Fatalf("cleared: out %q", out)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	_, out, _ = tacoInit(t, d, "--from", h)
	if !strings.Contains(out, "audit machine CLAUDE_CONFIG_DIR: unset, and ~/.claude does not exist, so a config dir elsewhere is not found by claude or by taco spawn's tabs; paste: export CLAUDE_CONFIG_DIR=/path/to/your/claude-config, in the shell that starts herdr\n") ||
		!strings.Contains(out, "audit machine "+filepath.Join(os.Getenv("HOME"), ".claude.json")+": trust is not accepted") || strings.Contains(out, "config: ") {
		t.Fatalf("unset: out %q", out)
	}
	os.MkdirAll(filepath.Join(os.Getenv("HOME"), ".claude"), 0o755)
	if _, out, _ = tacoInit(t, d, "--from", h); strings.Contains(out, "audit machine CLAUDE_CONFIG_DIR") {
		t.Fatalf("~/.claude present: out %q", out)
	}
}

// The audit prints no value of the user's files (setup D4): a sentinel in
// every key it reads, and in some it does not, never reaches the output.
func TestInitAuditSentinel(t *testing.T) {
	gitEnv(t)
	h, _ := fixture(t)
	conf := os.Getenv("CLAUDE_CONFIG_DIR")
	const sv = "SENTINEL-7f3a"
	write(t, filepath.Join(conf, "settings.json"), `{"env": {"TOKEN": "`+sv+`"}, "model": "`+sv+`",
	  "autoMode": {"environment": ["**Trusted repo**: `+sv+`", "Delegated authority: `+sv+`"], "soft_deny": ["`+sv+`"]},
	  "permissions": {"deny": ["Bash(git`+sv+`:*)", "Bash(*)", "Read(`+sv+`)"], "allow": ["Bash(`+sv+`)", "Read(//`+sv+`/plans/**)"],
	    "additionalDirectories": ["/`+sv+`/plans"], "disableAutoMode": "disable"}}`, 0o644)
	write(t, filepath.Join(conf, ".claude.json"), `{"oauthAccount": {"email": "`+sv+`"}, "projects": {"/`+sv+`": {"hasTrustDialogAccepted": true}}}`, 0o644)
	code, out, _ := tacoInit(t, filepath.Join(t.TempDir(), "sv"), "--from", h)
	if code != exitOK || strings.Contains(out, sv) || !strings.Contains(out, "blocks the payload's allow `Bash(git:*)`") {
		t.Fatalf("sentinel: code %d, out %q", code, out)
	}
}

// The herdr check (setup D7, done 5): before any write, outside herdr and
// inside it; each failure names its fix.
func TestInitHerdr(t *testing.T) {
	gitEnv(t)
	h, sha := fixture(t)
	s := os.Getenv("LOOPSTATE")
	w := t.TempDir()
	n := 0
	refused := func(name, want string) {
		t.Helper()
		n++
		d := filepath.Join(w, fmt.Sprint("r", n))
		code, out, _ := tacoInit(t, d, "--from", h)
		if code != exitFail || out != "FAIL init: "+want+"; nothing written\n" || exists(d) {
			t.Errorf("%s: code %d, out %q, or %s written", name, code, out, d)
		}
	}
	passes := func(name string) {
		t.Helper()
		n++
		installed(t, sha, filepath.Join(w, fmt.Sprint("p", n)), "--from", h)
	}
	path := os.Getenv("PATH")
	t.Setenv("PATH", t.TempDir())
	refused("herdr missing", "herdr is not on PATH; install herdr 0.9.1 or later and put it on PATH")
	t.Setenv("PATH", path)
	for _, inside := range []string{"", "1"} {
		t.Setenv("HERDR_ENV", inside)
		write(t, filepath.Join(s, "status-bad"), "", 0o644)
		refused("status unparsed "+inside, "herdr status --json did not parse (error: unknown command status); install herdr 0.9.1 or later")
		os.Remove(filepath.Join(s, "status-bad"))
		write(t, filepath.Join(s, "client-version"), "0.9.0\n", 0o644)
		write(t, filepath.Join(s, "server-version"), "0.9.0\n", 0o644)
		refused("below the floor "+inside, "herdr client 0.9.0 is below 0.9.1, the only version tested; upgrade herdr")
		write(t, filepath.Join(s, "client-version"), "0.10.0\n", 0o644)
		write(t, filepath.Join(s, "server-version"), "0.10.0\n", 0o644)
		passes("0.10.0 is above 0.9.1 " + inside)
		os.Remove(filepath.Join(s, "client-version"))
		os.Remove(filepath.Join(s, "server-version"))
		passes("0.9.1 " + inside)
	}
	// A server on another version, or none (A6): only inside herdr does it count.
	write(t, filepath.Join(s, "server-version"), "0.9.2\n", 0o644)
	refused("inside, the server differs", "herdr client 0.9.1 and server 0.9.2 differ; restart the server on the client's version")
	write(t, filepath.Join(s, "server-null"), "", 0o644)
	refused("inside, no server", "herdr client 0.9.1 and server - differ; restart the server on the client's version")
	t.Setenv("HERDR_ENV", "")
	passes("outside, no server")
	os.Remove(filepath.Join(s, "server-null"))
	passes("outside, the server differs")
	// check-install's installs run below the check: the board needs no herdr.
	t.Setenv("PATH", t.TempDir()+string(os.PathListSeparator)+filepath.Dir(gitPath(t)))
	var out strings.Builder
	if code := initCmd(&env{nil, &out, &out, w, os.Getenv}, []string{filepath.Join(w, "ci"), "--from", h}, false, nil); code != exitOK {
		t.Fatalf("below the check: code %d, out %q", code, out.String())
	}
}

func gitPath(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVersionAtLeast(t *testing.T) {
	for v, want := range map[string]bool{"0.9.1": true, "0.9.10": true, "0.10": true, "1": true, "0.9.1.1": true,
		"0.9": false, "0.9.0": false, "0.8.9": false, "": false, "v0.9.1": false, "0.9.1-rc1": false} {
		if versionAtLeast(v, herdrFloor) != want {
			t.Errorf("versionAtLeast(%q) is %v", v, !want)
		}
	}
}

// The sibling parent (setup D6, done 4): `--parent` makes or reruns the
// parent with the corpus, lists the repo in its children, and installs the
// repo, full or lean, with a string corpus naming the parent.
func TestInitParent(t *testing.T) {
	gitEnv(t)
	h, sha := fixture(t)
	ws := t.TempDir()
	app, par := filepath.Join(ws, "app"), filepath.Join(ws, "app-parent")
	code, out, _ := tacoInit(t, app, "--from", h, "--parent", par)
	if code != exitOK || !okInit.MatchString(lastLine(out)) || strings.Contains(out, "Children:") {
		t.Fatalf("a new parent: code %d, out %q", code, out)
	}
	ppj, apj := readJSON(t, filepath.Join(par, projectJSON)), readJSON(t, filepath.Join(app, projectJSON))
	kids, _ := ppj["children"].(map[string]any)
	if _, obj := ppj["corpus"].(map[string]any); !obj || !reflect.DeepEqual(kids, map[string]any{"app": "../app"}) || ppj["prefix"] != "ap" {
		t.Errorf("the parent's project.json: %v", ppj)
	}
	if apj["corpus"] != "../app-parent" || apj["sessions"] == nil || apj["prefix"] != "a" {
		t.Errorf("the full repo's project.json: %v", apj) // A5: a full install takes a string corpus
	}
	samePayload(t, h, par, append(slices.Clone(payloadFull), moduleFiles...)...)
	samePayload(t, h, app, payloadFull...)
	absent(t, app, append(slices.Clone(moduleFiles), seeds...)...)
	md := read(t, filepath.Join(par, "CLAUDE.md"))
	lines := "Children: `app` at `../app`.\nInstalls: `taco init ../app --parent .` for a first install, `taco update ../app` and `taco update .` to upgrade, then each repo's `taco verify`.\nSync: `taco install` when the CLI changed, then `taco update .` and `taco update ../app`, then `taco verify` here and in `../app`; commit the changed files by name as a sync.\n\n" + fixtureBlock
	if !strings.Contains(md, lines) || !hasLine(md, lookupLine) {
		t.Errorf("a new parent's CLAUDE.md: %q", md)
	}
	for _, f := range seeds {
		if !exists(filepath.Join(par, f)) {
			t.Errorf("the parent has no %s", f)
		}
	}
	// A rerun of the parent changes neither and prints no lines.
	before := snap(t, ws)
	code, out, _ = tacoInit(t, app, "--from", h, "--parent", par)
	if m := okInit.FindStringSubmatch(lastLine(out)); code != exitOK || m == nil || m[1] != "0" || strings.Contains(out, "Children:") || snap(t, ws) != before {
		t.Fatalf("a rerun: code %d, out %q", code, out)
	}

	// A lean child of the same, now existing, parent: its lines are printed.
	lc := repo(t, filepath.Join(ws, "lc"), "main")
	code, out, _ = tacoInit(t, lc, "--from", h, "--parent", par, "--profile", "lean")
	if code != exitOK || !strings.Contains(out, "Children: `lc` at `../lc`.\nInstalls: `taco init ../lc --parent .`") || strings.Contains(read(t, filepath.Join(par, "CLAUDE.md")), "`lc`") {
		t.Fatalf("a lean child: code %d, out %q", code, out)
	}
	lpj := readJSON(t, filepath.Join(lc, projectJSON))
	kids, _ = readJSON(t, filepath.Join(par, projectJSON))["children"].(map[string]any)
	if lpj["corpus"] != "../app-parent" || lpj["sessions"] != nil || manifestOf(t, lc)["profile"] != "lean" || !reflect.DeepEqual(kids, map[string]any{"app": "../app", "lc": "../lc"}) {
		t.Errorf("a lean child: %v, children %v", lpj, kids)
	}
	absent(t, lc, payloadFull[2:]...)

	// A5 without --parent: a full repo's own string corpus is kept.
	fc := repo(t, filepath.Join(ws, "fc"), "main")
	write(t, filepath.Join(fc, projectJSON), `{"prefix": "fc", "corpus": "../app-parent", "stages": []}`, 0o644)
	installed(t, sha, fc, "--from", h)
	if pj := readJSON(t, filepath.Join(fc, projectJSON)); pj["corpus"] != "../app-parent" || pj["sessions"] == nil {
		t.Errorf("A5: %v", pj)
	}

	// Every refusal, in either install, comes before either is written.
	refused := func(name, want string, args ...string) {
		t.Helper()
		before := snap(t, ws)
		code, out, _ := tacoInit(t, args...)
		if code != exitFail || !strings.Contains(out, want) || !strings.HasSuffix(out, "; nothing written\n") || snap(t, ws) != before {
			t.Errorf("%s: code %d, out %q, or a write", name, code, out)
		}
	}
	refused("equal derived prefixes", "would both have the prefix \"xp\"; pass --prefix <p> for the repo", filepath.Join(ws, "x-p"), "--from", h, "--parent", filepath.Join(ws, "x-parent"))
	installed(t, sha, filepath.Join(ws, "x-p"), "--from", h, "--parent", filepath.Join(ws, "x-parent"), "--prefix", "xpr")
	if p := readJSON(t, filepath.Join(ws, "x-p", projectJSON))["prefix"]; p != "xpr" {
		t.Errorf("--prefix names the repo's: %v", p)
	}
	repo(t, filepath.Join(ws, "trunk"), "trunk")
	refused("the repo refused", "branch -m trunk main", filepath.Join(ws, "trunk"), "--from", h, "--parent", filepath.Join(ws, "new-parent"))
	write(t, filepath.Join(ws, "plain", "f"), "x\n", 0o644)
	refused("the parent refused", "not the root of a Git work tree", filepath.Join(ws, "new-repo"), "--from", h, "--parent", filepath.Join(ws, "plain"))
	other := filepath.Join(ws, "else", "app")
	refused("another child by that name", "already lists the child \"app\" at \"../app\", not ../else/app", other, "--from", h, "--parent", par)
	refused("nested", "one folder or nested", filepath.Join(par, "kid"), "--from", h, "--parent", par)
	write(t, filepath.Join(ws, "objc", projectJSON), `{"prefix": "oc", "corpus": {"areas": ["all"]}, "stages": []}`, 0o644)
	gitT(t, filepath.Join(ws, "objc"), "init", "-q", "-b", "main")
	refused("a repo with its own corpus", "reads the parent's corpus; set it to \"../app-parent\"", filepath.Join(ws, "objc"), "--from", h, "--parent", par)
	if code, _, _ := tacoInit(t, app, "--from", h, "--parent", par, "--corpus"); code != exitUsage {
		t.Errorf("--corpus with --parent: code %d", code)
	}
}

// onboard B.1 (D3, D9; public G.4): init starts the onboarding session only
// on a full first install inside herdr, from any stdin, at its target from any cwd, in a repo
// with no commit; every other case starts nothing. Its line, after the audit
// and before OK init, names the start-or-resume command; a lean install and
// a done step log have none. The exit is init's either way.
func TestInitOnboardStart(t *testing.T) {
	gitEnv(t)
	onlyStub(t)
	h, _ := fixture(t)
	s := os.Getenv("LOOPSTATE")
	// A character device that is not /dev/null is what a pane's tty gives;
	// /dev/null is what a session's Bash tool gives.
	tty, err := os.Open("/dev/zero")
	if err != nil {
		t.Fatal(err)
	}
	defer tty.Close()
	null, _ := os.Open(os.DevNull)
	defer null.Close()
	elsewhere := t.TempDir()
	base := realpath(t.TempDir())
	inside := func(in bool) {
		v := map[bool][3]string{true: {"1", "w1", "w1:p1"}}[in]
		t.Setenv("HERDR_ENV", v[0])
		t.Setenv("HERDR_WORKSPACE_ID", v[1])
		t.Setenv("HERDR_PANE_ID", v[2])
	}
	// initAt runs init on base/<name> from elsewhere and returns its exit,
	// its onboard line ("" for none) and whether that line is the one before OK init.
	initAt := func(withHerdr bool, stdin io.Reader, name string, args ...string) (int, string, string) {
		var o strings.Builder
		code := initCmd(&env{stdin, &o, &o, elsewhere, os.Getenv}, append([]string{filepath.Join(base, name), "--from", h}, args...), withHerdr, nil)
		ls := lines(o.String())
		line := ""
		for i, l := range ls {
			if strings.HasPrefix(l, "onboard: ") {
				line = l
				if i != len(ls)-2 || !strings.HasPrefix(ls[i+1], "OK init ") || !strings.HasPrefix(ls[i-1], "audit ") && !strings.HasPrefix(ls[i-1], "trust: ") {
					t.Errorf("%s: the onboard line is not after the audit and before OK init: %q", name, ls)
				}
			}
		}
		return code, line, o.String()
	}
	notStarted := func(why, name string) string {
		return "onboard: not started (" + why + "); to start or resume it, in a herdr pane: env -C " + filepath.Join(base, name) + " taco spawn onboard architect"
	}
	noTab := func(what string) {
		t.Helper()
		if exists(filepath.Join(s, "tab.args")) || exists(filepath.Join(s, "start.args")) {
			t.Errorf("%s: a tab or session was started", what)
		}
	}
	for _, c := range []struct {
		what, why string
		in, withH bool
		stdin     io.Reader
		name      string
		args      []string
	}{
		{"outside herdr", "not inside herdr", false, true, tty, "out", nil},
		{"outside herdr, /dev/null", "not inside herdr", false, true, null, "outnull", nil},
		{"check-install", "check-install", true, false, tty, "ci", nil},
		{"check-install, /dev/null", "check-install", true, false, null, "cinull", nil},
	} {
		inside(c.in)
		code, line, out := initAt(c.withH, c.stdin, c.name, c.args...)
		if code != exitOK || line != notStarted(c.why, c.name) {
			t.Errorf("%s: code %d, line %q, out %q", c.what, code, line, out)
		}
		noTab(c.what)
	}
	inside(true)
	for _, v := range []string{"HERDR_ENV", "HERDR_WORKSPACE_ID", "HERDR_PANE_ID"} {
		t.Setenv(v, "")
		name := strings.ToLower(v[6:])
		if code, line, out := initAt(true, null, name); code != exitOK || line != notStarted("not inside herdr", name) {
			t.Errorf("no %s: code %d, line %q, out %q", v, code, line, out)
		}
		noTab("no " + v)
		inside(true)
	}
	for name, stdin := range map[string]io.Reader{"lean": tty, "leannull": null} {
		if code, line, out := initAt(true, stdin, name, "--profile", "lean"); code != exitOK || line != "" {
			t.Errorf("%s: code %d, line %q, out %q", name, code, line, out)
		}
		noTab(name)
	}

	// A pane's tty, and a stdin that is no file, start it as /dev/null does.
	for name, stdin := range map[string]io.Reader{"typed": tty, "reader": strings.NewReader("")} {
		if code, line, out := initAt(true, stdin, name); code != exitOK || !strings.HasPrefix(line, "onboard: started "+name[:1]+"-onboard in a new tab ") {
			t.Errorf("%s: code %d, line %q, out %q", name, code, line, out)
		}
		reset(t, s, name[:1]+"-onboard")
		os.Remove(filepath.Join(s, "tab.args"))
		os.Remove(filepath.Join(s, "start.args"))
	}
	// The start: a first install by a session's Bash tool, from a cwd elsewhere.
	app := filepath.Join(base, "app")
	code, line, out := initAt(true, null, "app")
	if code != exitOK || line != "onboard: started a-onboard in a new tab (pane w1:p7), the folder's trust dialog accepted; switch to that tab to go on; to resume it, in a herdr pane: env -C "+app+" taco spawn onboard architect" {
		t.Fatalf("the start: code %d, line %q, out %q", code, line, out)
	}
	a := startArgs(t, s)
	if tabArg(t, s, "--cwd") != app || tabArg(t, s, "--workspace") != "w1" || a[2] != "a-onboard" || lastPrompt(t, s) != "/onboard" || gitOut(app, "rev-parse", "-q", "--verify", "HEAD") != "" {
		t.Errorf("the start: tab cwd %q, start %q, or the repo has a commit", tabArg(t, s, "--cwd"), a)
	}
	// A rerun starts nothing, the session live or not.
	reset(t, s, "a-onboard")
	os.Remove(filepath.Join(s, "tab.args"))
	os.Remove(filepath.Join(s, "start.args"))
	if code, line, out := initAt(true, null, "app"); code != exitOK || line != notStarted("a rerun", "app") {
		t.Errorf("a rerun: code %d, line %q, out %q", code, line, out)
	}
	noTab("a rerun")
	// A done step log: no line.
	write(t, filepath.Join(app, onboardLog), "O19 done\ndone\n", 0o644)
	if code, line, out := initAt(true, tty, "app"); code != exitOK || line != "" {
		t.Errorf("a done log: code %d, line %q, out %q", code, line, out)
	}
	noTab("a done log")

	// A failed start: OK init still, the step and its output named, the tab read and closed.
	write(t, filepath.Join(s, "start-fail"), "", 0o644)
	code, line, out = initAt(true, tty, "fails")
	closed, _ := os.ReadFile(filepath.Join(s, "closed"))
	if code != exitOK || !strings.HasPrefix(line, `onboard: not started (agent-start: {"error":{"code":"agent_not_ready"}}`) || !strings.HasSuffix(line, "); to start or resume it, in a herdr pane: env -C "+filepath.Join(base, "fails")+" taco spawn onboard architect") || string(closed) != "w1:p7\n" {
		t.Errorf("a failed start: code %d, line %q, closed %q, out %q", code, line, closed, out)
	}
}

// custom D6: the guard on edits. Before any write, a harness file or the
// CLAUDE.md block whose content is neither the install's (I) nor HEAD's is
// refused, naming each and the commit; a committed edit is WARNed, before
// the OK, and replaced; a listed file that is missing is re-created.
// A first install over a foreign harness (tgtab F1): a committed same-path
// file, and the block, are WARNed and replaced; an uncommitted one is refused.
func TestInitGuardFirst(t *testing.T) {
	gitEnv(t)
	h, _ := fixture(t)
	hr := ".claude/rules/harness.md"
	foreign := func() string {
		r := repo(t, filepath.Join(t.TempDir(), "f"), "main")
		write(t, filepath.Join(r, hr), "old rules\n", 0o644)
		write(t, filepath.Join(r, "CLAUDE.md"), "# f\n\n<!-- harness:begin -->\nold block\n<!-- harness:end -->\n", 0o644)
		commitAll(t, r)
		return r
	}
	r := foreign()
	code, out, _ := tacoInit(t, r, "--from", h)
	for _, p := range []string{hr, "CLAUDE.md"} {
		if !hasLine(out, "WARN init: "+p+" is your file; taco init replaces it (git show HEAD:"+p+" has it)") {
			t.Errorf("committed: no WARN for %s in %q", p, out)
		}
	}
	if code != exitOK || !okInit.MatchString(lastLine(out)) || read(t, filepath.Join(r, hr)) != "harness rules\n" {
		t.Fatalf("committed: code %d, out %q", code, out)
	}
	r = foreign()
	write(t, filepath.Join(r, hr), "my uncommitted rules\n", 0o644)
	before := snap(t, r)
	code, out, _ = tacoInit(t, r, "--from", h)
	if want := "FAIL init: " + hr + " holds an edit not committed, which this run would replace; commit it first: git -C " + r + " add -- " + hr + ", then git -C " + r + " commit -m \"harness edits\"; nothing written\n"; code != exitFail || out != want || snap(t, r) != before {
		t.Fatalf("uncommitted: code %d, out %q", code, out)
	}
}

// A first install names each own hook binding it keeps; a rerun names none (tgtab F2).
func TestInitKeptBindings(t *testing.T) {
	gitEnv(t)
	h, _ := fixture(t)
	r := repo(t, filepath.Join(t.TempDir(), "k"), "main")
	write(t, filepath.Join(r, settingsPath), `{"hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "sh old-guard.sh || exit 2"}]}]}}`, 0o644)
	commitAll(t, r)
	line := "WARN init: kept your hook binding PreToolUse `sh old-guard.sh || exit 2`; remove it if it belonged to a harness taco replaces"
	_, out, _ := tacoInit(t, r, "--from", h)
	if strings.Count(out, line+"\n") != 1 || !okInit.MatchString(lastLine(out)) {
		t.Fatalf("first install: %q", out)
	}
	commitAll(t, r)
	if _, out, _ = tacoInit(t, r, "--from", h); strings.Contains(out, "kept your hook binding") {
		t.Fatalf("rerun: %q", out)
	}
}

// An existing sessions with no use lines: a default role gets its default
// use, an own role is WARNed, nothing else moves (tgtab F3).
func TestInitSessionUse(t *testing.T) {
	gitEnv(t)
	h, _ := fixture(t)
	r := repo(t, filepath.Join(t.TempDir(), "u"), "main")
	ss := `{"executive": {"model": "m", "effort": "xhigh", "mode": "plan"}, "architect": {"model": "m", "effort": "high", "mode": "plan"}, "smartest": {"model": "m", "effort": "max", "mode": "auto"}, "smarter": {"model": "m", "effort": "high", "mode": "auto"}, "common": {"model": "m", "effort": "medium", "mode": "auto"}, "quick": {"model": "m", "effort": "low", "mode": "auto"}, "mine": {"model": "m", "effort": "low", "mode": "auto"}}`
	write(t, filepath.Join(r, projectJSON), `{"prefix": "u", "stages": [], "sessions": `+ss+`}`, 0o644)
	commitAll(t, r)
	code, out, _ := tacoInit(t, r, "--from", h)
	if code != exitOK || !hasLine(out, "WARN init: sessions.mine has no use; add one saying when a session takes this role") || strings.Contains(out, "sessions.executive") {
		t.Fatalf("init: code %d, out %q", code, out)
	}
	got := readJSON(t, filepath.Join(r, projectJSON))["sessions"].(map[string]any)
	var def map[string]map[string]any
	json.Unmarshal([]byte(sessionsJSON), &def)
	want := jsonOf(t, ss).(map[string]any)
	for role, v := range want {
		if d, ok := def[role]; ok {
			v.(map[string]any)["use"] = d["use"]
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sessions %v\nwant %v", got, want)
	}
	// taco check names only the own role.
	cr := checkFixture(t)
	b, _ := json.Marshal(got)
	setJSON(t, cr, projectJSON, "sessions", string(b))
	if code, out := checkRun(t, cr); code == exitOK || strings.Contains(out, ".use`") || !strings.Contains(out, "`sessions.mine` is not a role") || strings.Count(out, "sessions.") != 1 {
		t.Fatalf("check: %d %q", code, out)
	}
}

func TestInitGuard(t *testing.T) {
	gitEnv(t)
	h, sha := fixture(t)
	hr, im := ".claude/rules/harness.md", ".claude/skills/implement/SKILL.md"
	r := repo(t, filepath.Join(t.TempDir(), "g"), "main")
	installed(t, sha, r, "--from", h)
	commitAll(t, r)
	md0 := read(t, filepath.Join(r, "CLAUDE.md"))
	edit := func(p, body string) { t.Helper(); write(t, filepath.Join(r, p), body, 0o644) }
	warnEdit := func(p string) string {
		return "WARN init: " + p + " is your edit; replaced by the payload's (git show HEAD:" + p + " has it; taco update keeps edits)\n"
	}
	rerun := func(name string, want, not []string) string {
		t.Helper()
		code, out, _ := tacoInit(t, r, "--from", h)
		if code != exitOK || !okInit.MatchString(lastLine(out)) {
			t.Fatalf("%s: code %d, out %q", name, code, out)
		}
		for _, w := range want {
			if i := strings.Index(out, w); i < 0 || i > strings.Index(out, "OK init") {
				t.Errorf("%s: no %q before the OK line in %q", name, w, out)
			}
		}
		for _, w := range not {
			if strings.Contains(out, w) {
				t.Errorf("%s: %q in %q", name, w, out)
			}
		}
		return out
	}

	// An uncommitted edit, to a file and to the block: refused, nothing written.
	edit(hr, "mine\n")
	edit("CLAUDE.md", strings.Replace(md0, "\nrules\n", "\nmy rules\n", 1))
	before := snap(t, r)
	code, out, _ := tacoInit(t, r, "--from", h)
	if want := "FAIL init: " + hr + ", CLAUDE.md holds an edit not committed, which this run would replace; commit it first: git -C " + r + " add -- " + hr + " CLAUDE.md, then git -C " + r + " commit -m \"harness edits\"; nothing written\n"; code != exitFail || out != want || snap(t, r) != before {
		t.Fatalf("uncommitted: code %d, out %q", code, out)
	}
	// Committed, each is WARNed and replaced.
	commitAll(t, r)
	rerun("committed", []string{warnEdit(hr), warnEdit("CLAUDE.md")}, nil)
	samePayload(t, h, r, hr)
	if read(t, filepath.Join(r, "CLAUDE.md")) != md0 {
		t.Fatal("the block edit was not replaced")
	}
	commitAll(t, r)
	// An uncommitted project line outside the markers beside a committed
	// block edit: no refusal; the line is kept.
	edit("CLAUDE.md", strings.Replace(md0, "\nrules\n", "\nmy rules\n", 1))
	commitAll(t, r)
	edit("CLAUDE.md", "own line\n"+strings.Replace(md0, "\nrules\n", "\nmy rules\n", 1))
	rerun("a project line", []string{warnEdit("CLAUDE.md")}, nil)
	if read(t, filepath.Join(r, "CLAUDE.md")) != "own line\n"+md0 {
		t.Fatalf("CLAUDE.md %q", read(t, filepath.Join(r, "CLAUDE.md")))
	}
	commitAll(t, r)
	// A missing listed file is re-created, with its WARN under a born HEAD.
	os.Remove(filepath.Join(r, hr))
	rerun("missing", []string{"WARN init: " + hr + " was missing; re-created (if you deleted it on purpose, log it in .claude/customizations.md and delete it again)\n"}, nil)
	samePayload(t, h, r, hr)

	// Under an unborn HEAD: a just-installed file, uncommitted and equal to
	// its hash, takes a newer payload unrefused; a missing one comes back
	// silently.
	n := filepath.Join(t.TempDir(), "n")
	installed(t, sha, n, "--from", h)
	write(t, filepath.Join(h, "payload", hr), "harness rules v2\n", 0o644)
	commitAll(t, h)
	sha2 := gitT(t, h, "rev-parse", "HEAD")
	os.Remove(filepath.Join(n, im))
	if code, out, _ := tacoInit(t, n, "--from", h); code != exitOK || strings.Contains(out, "WARN") {
		t.Fatalf("unborn: code %d, out %q", code, out)
	}
	samePayload(t, h, n, hr, im)

	// init --from at a new HEAD over a record: an unedited file is upgraded
	// without a WARN.
	rerun("a new HEAD", nil, []string{"WARN"})
	samePayload(t, h, r, hr)
	commitAll(t, r)
	// A pre-record manifest (no payload, no hashes) and no pin: I is the
	// payload being installed; the rerun writes the record.
	strip := func() {
		t.Helper()
		m := manifestOf(t, r)
		delete(m, "payload")
		delete(m, "hashes")
		b, _ := json.Marshal(m)
		edit(manifestPath, string(b))
	}
	strip()
	commitAll(t, r)
	rerun("pre-record", nil, []string{"WARN"})
	if m := manifestOf(t, r); m["payload"] != sha2 || m["hashes"] == nil {
		t.Fatalf("no record written: %v", m)
	}
	// init --from at a HEAD other than the pinned version, under a pre-record
	// manifest: I is the pin's commit, by extract from the checkout, so the
	// unedited file is upgraded silently and the edit is WARNed.
	pj := readJSON(t, filepath.Join(r, projectJSON))
	pj["taco"] = sha2[:12]
	b, _ := json.Marshal(pj)
	edit(projectJSON, string(b))
	strip()
	edit(im, "my implement\n")
	commitAll(t, r)
	write(t, filepath.Join(h, "payload", hr), "harness rules v3\n", 0o644)
	write(t, filepath.Join(h, "payload", im), "implement v3\n", 0o644)
	commitAll(t, h)
	rerun("pre-record at a new HEAD", []string{warnEdit(im)}, []string{"WARN init: " + hr})
	samePayload(t, h, r, hr, im)
}

// custom F1: a file the payload no longer ships is guarded as one init
// replaces: an uncommitted edit refused, a committed one WARNed and removed;
// an unedited one goes silently.
func TestInitGuardGone(t *testing.T) {
	gitEnv(t)
	h, old := oldPayload(t)
	r := repo(t, filepath.Join(t.TempDir(), "gg"), "main")
	installed(t, old, r, "--from", h)
	commitAll(t, r)
	write(t, filepath.Join(r, gone2), "gone two, mine\n", 0o644)
	nw := newPayload(t, h)
	before := snap(t, r)
	code, out, _ := tacoInit(t, r, "--from", h)
	if code != exitFail || !strings.HasPrefix(out, "FAIL init: "+gone2+" holds an edit not committed") || snap(t, r) != before {
		t.Fatalf("uncommitted: code %d, out %q", code, out)
	}
	commitAll(t, r)
	code, out, _ = tacoInit(t, r, "--from", h)
	if code != exitOK || !hasLine(out, "WARN init: "+gone2+" is your edit; removed, as the payload no longer ships it (git show HEAD:"+gone2+" has it; taco update keeps edits)") || strings.Contains(out, gone1) || !strings.Contains(out, " sha="+nw+" ") {
		t.Fatalf("committed: code %d, out %q", code, out)
	}
	absent(t, r, gone1, gone2)
}
