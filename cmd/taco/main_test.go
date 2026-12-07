package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// call runs taco in cwd with the real environment (tests set it by t.Setenv).
func call(t *testing.T, cwd string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var o, e bytes.Buffer
	code = run(&env{strings.NewReader(""), &o, &e, cwd, os.Getenv}, args)
	return code, o.String(), e.String()
}

// isolate points the store and ~/.local/bin at fresh temporary folders,
// keeping the Go build cache warm.
func isolate(t *testing.T) (home, store string) {
	t.Helper()
	if c, err := os.UserCacheDir(); err == nil && os.Getenv("GOCACHE") == "" {
		t.Setenv("GOCACHE", filepath.Join(c, "go-build"))
	}
	home, data := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache")) // the sessions' temp folders, which exit and tidy remove
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	t.Setenv("TACO_ROOT", "")
	t.Setenv(accountPin, "") // restored at the end; unset, as with no launcher
	os.Unsetenv(accountPin)
	// No test reaches the real herdr: the herdr tests set these with the stub.
	t.Setenv("HERDR_ENV", "")
	t.Setenv("HERDR_WORKSPACE_ID", "")
	t.Setenv("HERDR_PANE_ID", "")
	return home, filepath.Join(data, "taco")
}

func write(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

// project makes a folder holding .claude/project.json with the given pin.
func project(t *testing.T, pin string) string {
	t.Helper()
	d := t.TempDir()
	pj := `{"prefix": "t", "stages": []}`
	if pin != "" {
		pj = fmt.Sprintf(`{"prefix": "t", "stages": [], "taco": %q}`, pin)
	}
	write(t, filepath.Join(d, projectJSON), pj, 0o644)
	return d
}

func TestBareListsCommands(t *testing.T) {
	isolate(t)
	code, out, _ := call(t, t.TempDir())
	want := ""
	for _, n := range []string{"check", "check-install", "commit", "corpus", "describe", "end", "exit", "findings", "hold", "hook", "init", "install", "kickoff", "log", "next", "record", "session", "spawn", "start-loop", "status", "stop", "teardown", "tidy", "tools", "update", "verify", "version", "wait"} {
		want += wrap("taco "+commands[n].usage) + "\n"
	}
	if code != exitOK || len(order) != len(commands) || out != want {
		t.Fatalf("code %d, out %q", code, out)
	}
}

func TestHelpAndUsage(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	if code, out, _ := call(t, dir, "install", "--help"); code != exitOK || !strings.HasPrefix(out, "usage: taco install [<rev>]") || !strings.Contains(out, "-src") {
		t.Fatalf("install --help: code %d, out %q", code, out)
	}
	for _, args := range [][]string{
		{"install", "a", "b"},
		{"install", "--bogus"},
		{"install", "--src"},
		{"version", "extra"},
		{"nosuch"},
	} {
		code, out, errOut := call(t, dir, args...)
		ls := strings.Split(strings.TrimRight(errOut, "\n"), "\n")
		if code != exitUsage || out != "" || !strings.HasPrefix(ls[0], "taco ") || len(ls) < 2 || !strings.HasPrefix(ls[1], "usage: taco ") {
			t.Errorf("%v: code %d, out %q, err %q", args, code, out, errOut)
		}
		// wait collects a refusal's `taco ` lines into EXIT and ERROR: only the
		// error itself may start so.
		for _, l := range ls[1:] {
			if strings.HasPrefix(l, "taco ") {
				t.Errorf("%v: a usage line starts with taco: %q", args, l)
			}
		}
	}
}

// A typo names the nearest command, a flag error prints the command's
// usage, and no usage line is over 80 columns or holds an internal id.
func TestUsageErrors(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	if code, _, errOut := call(t, dir, "wiat"); code != exitUsage || !strings.HasPrefix(errOut, "taco wiat: unknown command; did you mean wait?\nusage: taco wait [<doc>]") {
		t.Errorf("wiat: %d %q", code, errOut)
	}
	if code, _, errOut := call(t, dir, "record", "Z.9", "--bogus"); code != exitUsage || !strings.HasPrefix(errOut, "taco record: flag provided but not defined: -bogus\nusage: taco record <unit>") {
		t.Errorf("record --bogus: %d %q", code, errOut)
	}
	if code, _, errOut := call(t, dir, "exit"); code != exitUsage || !strings.Contains(errOut, "\nusage: taco exit <unit>") {
		t.Errorf("exit with no argument: %d %q", code, errOut)
	}
	// Nor a workshop name an outsider's clone never meets.
	id := regexp.MustCompile(`\b[FCD][0-9]+\b|taco-harness|taco-cli`)
	_, bare, _ := call(t, dir)
	all := bare
	for _, n := range order {
		_, out, _ := call(t, dir, n, "--help")
		all += out
	}
	for _, l := range strings.Split(all, "\n") {
		if id.MatchString(l) || len(l) > 80 {
			t.Errorf("usage line over 80 columns or holding an internal id: %q", l)
		}
	}
}

func TestReporter(t *testing.T) {
	var b bytes.Buffer
	r := &report{name: "check"}
	if code := r.done(&b, "n=0"); code != exitOK || b.String() != "OK check n=0\n" {
		t.Fatalf("green: %d %q", code, b.String())
	}
	b.Reset()
	for i := 1; i <= 61; i++ {
		r.fail(fmt.Sprintf("a.md:%d", i), "bad")
	}
	code := r.done(&b, "")
	lines := strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
	if code != exitFail || len(lines) != 62 || lines[0] != "a.md:1: bad" || lines[60] != "1 more" || lines[61] != "FAIL check: 61 findings" {
		t.Fatalf("red: %d %q", code, lines)
	}
}

func TestProjectRoot(t *testing.T) {
	isolate(t)
	p, other := project(t, ""), project(t, "")
	deep := filepath.Join(p, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	e := &env{cwd: deep, getenv: os.Getenv}
	if got := projectRoot(e, false); got != p {
		t.Fatalf("walk: %q, want %q", got, p)
	}
	// D11: a hook resolves CLAUDE_PROJECT_DIR; a command keeps its cwd's.
	t.Setenv("CLAUDE_PROJECT_DIR", other)
	if got := projectRoot(e, true); got != other {
		t.Fatalf("hook: %q, want %q", got, other)
	}
	if got := projectRoot(e, false); got != p {
		t.Fatalf("command under CLAUDE_PROJECT_DIR: %q, want %q", got, p)
	}
	if got := projectRoot(&env{cwd: t.TempDir(), getenv: os.Getenv}, false); got != "" {
		t.Fatalf("outside: %q", got)
	}
	if got := rel(p, filepath.Join(deep, "x.md")); got != filepath.Join("a", "b", "x.md") {
		t.Fatalf("rel: %q", got)
	}
}

const pin = "aaaaaaaaaaaa"

// fakeStore installs a stand-in for the pinned build that echoes its args.
func fakeStore(t *testing.T, store string) {
	write(t, filepath.Join(store, pin, "taco"), "#!/bin/sh\necho \"pinned $*\"\nexit 7\n", 0o755)
}

func TestDispatch(t *testing.T) {
	_, store := isolate(t)
	fakeStore(t, store)
	p := project(t, pin)
	code, out, _ := call(t, p, "verify", "--fast")
	if code != 7 || out != "pinned verify --fast\n" {
		t.Fatalf("dispatch: code %d, out %q", code, out)
	}
	if code, out, _ := call(t, p); code != 7 || out != "pinned \n" {
		t.Fatalf("bare taco dispatches: code %d, out %q", code, out)
	}
	// install, version and init --help never dispatch (init's rerun runs the
	// pin itself, custom D2: TestInitPin).
	if code, out, _ := call(t, p, "version"); code != exitOK || out != "taco dev pin="+pin+"\n" {
		t.Fatalf("version: code %d, out %q", code, out)
	}
	for _, c := range []string{"init", "install"} {
		if code, out, _ := call(t, p, c, "--help"); code != exitOK || strings.Contains(out, "pinned") {
			t.Fatalf("%s: code %d, out %q", c, code, out)
		}
	}
	// The pinned version itself runs the command.
	old := rev
	rev = pin
	defer func() { rev = old }()
	if code, out, _ := call(t, p, "nosuch"); code != exitUsage || out != "" {
		t.Fatalf("self: code %d, out %q", code, out)
	}
}

// A SIGTERM to the dispatching process reaches the pinned build it runs, so a
// board killed by its pid stops its stage (live, the pinned board ran its
// stage to the end and printed OK after its shim was killed).
func TestDispatchForwardsSignal(t *testing.T) {
	_, store := isolate(t)
	bin := filepath.Join(store, pin, "taco")
	write(t, bin, "#!/bin/sh\ntrap 'echo TERM > \"$0.term\"; exit 143' TERM\necho $$ > \"$0.pid\"\nwhile :; do sleep 0.1; done\n", 0o755)
	p := project(t, pin)
	held := make(chan os.Signal, 1) // the test process outlives the signal either way
	signal.Notify(held, syscall.SIGTERM)
	defer signal.Stop(held)
	got := make(chan int, 1)
	go func() { code, _, _ := call(t, p, "verify"); got <- code }()
	for i := 0; !exists(bin+".pid") && i < 100; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	b, _ := os.ReadFile(bin + ".pid")
	child, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	defer syscall.Kill(child, syscall.SIGKILL)
	syscall.Kill(os.Getpid(), syscall.SIGTERM)
	select {
	case code := <-got:
		if code != 143 || !exists(bin+".term") {
			t.Fatalf("the pinned build's exit %d, its TERM trap ran: %v", code, exists(bin+".term"))
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("a SIGTERM to the dispatching process never reached the pinned build (pid %d), which runs on", child)
	}
}

// D5: the rev is -ldflags', else build info's release or pre-release tag,
// else dev.
func TestRevFrom(t *testing.T) {
	bi := func(v string) *debug.BuildInfo { return &debug.BuildInfo{Main: debug.Module{Path: "m", Version: v}} }
	for _, c := range []struct {
		ld   string
		bi   *debug.BuildInfo
		want string
	}{
		{pin, bi("v0.0.2"), pin},
		{"dev", bi("v0.0.2"), "v0.0.2"},
		{"dev", bi("v0.0.2-scratch.1"), "v0.0.2-scratch.1"},
		{"dev", bi("v1.10.0-rc.2"), "v1.10.0-rc.2"},
		{"dev", bi("v0.0.0-20261128140608-59c18b8abcde"), "dev"},
		{"dev", bi("v0.0.3-0.20261128140608-59c18b8abcde"), "dev"},
		{"dev", bi("v0.0.2-scratch.1.0.20261128140608-59c18b8abcde"), "dev"},
		{"dev", bi("v0.0.2+dirty"), "dev"},
		{"dev", bi("v0.0.3-0.20261128140608-59c18b8abcde+dirty"), "dev"},
		{"dev", bi("(devel)"), "dev"},
		{"dev", bi(""), "dev"},
		{"dev", nil, "dev"},
	} {
		if got := revFrom(c.ld, c.bi); got != c.want {
			t.Errorf("revFrom(%q, %v) = %q, want %q", c.ld, c.bi, got, c.want)
		}
	}
	for _, p := range []string{pin, "v0.0.2", "v0.0.2-scratch.1"} {
		if !validRev(p) {
			t.Errorf("validRev(%q) refused", p)
		}
	}
	for _, p := range []string{"", "dev", "aaaaaaaaaaa", "v0.0.2+dirty", "v01.0.0", "../../x", "v0.0.2/..", "0.0.2"} {
		if validRev(p) {
			t.Errorf("validRev(%q) accepted", p)
		}
	}
}

// A tag pin dispatches to <store>/<tag>/taco, and the build carrying that tag
// runs the command itself.
func TestDispatchTag(t *testing.T) {
	_, store := isolate(t)
	const tag = "v0.0.2-scratch.1"
	write(t, filepath.Join(store, tag, "taco"), "#!/bin/sh\necho \"tagged $*\"\nexit 7\n", 0o755)
	p := project(t, tag)
	if code, out, _ := call(t, p, "verify", "--fast"); code != 7 || out != "tagged verify --fast\n" {
		t.Fatalf("dispatch: code %d, out %q", code, out)
	}
	if code, out, _ := call(t, p, "version"); code != exitOK || out != "taco dev pin="+tag+"\n" {
		t.Fatalf("version: code %d, out %q", code, out)
	}
	old := rev
	rev = tag
	defer func() { rev = old }()
	if code, out, _ := call(t, p, "nosuch"); code != exitUsage || out != "" {
		t.Fatalf("self: code %d, out %q", code, out)
	}
	rev = old
	if code, out, _ := call(t, project(t, "v0.0.3"), "verify"); code != exitIncomplete || out != "FAIL taco v0.0.3 is pinned and not installed: taco install v0.0.3\n" {
		t.Fatalf("missing tag: code %d, out %q", code, out)
	}
}

func TestNoPinNoDispatch(t *testing.T) {
	_, store := isolate(t)
	fakeStore(t, store)
	if code, out, _ := call(t, project(t, ""), "version"); code != exitOK || out != "taco dev pin=-\n" {
		t.Fatalf("code %d, out %q", code, out)
	}
	if code, _, _ := call(t, project(t, ""), "nosuch"); code != exitUsage {
		t.Fatalf("code %d", code)
	}
}

func TestMissingPin(t *testing.T) {
	isolate(t)
	p := project(t, pin)
	code, out, _ := call(t, p, "verify")
	if code != exitIncomplete || out != "FAIL taco "+pin+" is pinned and not installed: taco install "+pin+"\n" {
		t.Fatalf("command: code %d, out %q", code, out)
	}
	// A hook runs as this binary, so the Stop gate still gates.
	t.Setenv("CLAUDE_PROJECT_DIR", p)
	if code, out, _ := call(t, t.TempDir(), "hook", "stop-gate"); code != exitOK || !strings.Contains(out, "not a JSON object") {
		t.Fatalf("hook: code %d, out %q", code, out)
	}
	// A torn or empty pinned build runs the hook here too, so no hook fails
	// closed.
	for _, body := range []string{"", "\x7fELF\x02\x01\x01"} {
		write(t, filepath.Join(storeDir(&env{getenv: os.Getenv}), pin, "taco"), body, 0o755)
		if code, out, _ := call(t, t.TempDir(), "hook", "stop-gate"); code != exitOK || !strings.Contains(out, "not a JSON object") {
			t.Fatalf("torn hook %q: code %d, out %q", body, code, out)
		}
	}
	if code, out, _ := call(t, project(t, "../../x"), "verify"); code != exitIncomplete || !strings.HasPrefix(out, "FAIL taco pin ") {
		t.Fatalf("bad pin: code %d, out %q", code, out)
	}
}

func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// checkout makes a minimal taco-cli: a main package that prints its rev.
func checkout(t *testing.T) (dir, first string) {
	dir = t.TempDir()
	gitT(t, dir, "init", "-q", "-b", "main")
	write(t, filepath.Join(dir, "go.mod"), "module fixture\n\ngo 1.21\n", 0o644)
	write(t, filepath.Join(dir, "main.go"), "package main\n\nimport \"fmt\"\n\nvar rev = \"dev\"\n\nfunc main() { fmt.Println(\"rev\", rev) }\n", 0o644)
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-q", "-m", "one")
	return dir, gitT(t, dir, "rev-parse", "HEAD")[:12]
}

func TestInstall(t *testing.T) {
	home, store := isolate(t)
	src, first := checkout(t)
	// The working tree never ships: this file would not compile.
	write(t, filepath.Join(src, "broken.go"), "package main\nnope\n", 0o644)
	bin := filepath.Join(store, first, "taco")
	code, out, errOut := call(t, t.TempDir(), "install", "--src", src)
	if code != exitOK || out != "OK install "+first+" path="+bin+"\n" {
		t.Fatalf("install: code %d, out %q, err %q", code, out, errOut)
	}
	if got, err := exec.Command(bin).Output(); err != nil || string(got) != "rev "+first+"\n" {
		t.Fatalf("built binary: %q %v", got, err)
	}
	if link, err := os.Readlink(filepath.Join(home, ".local", "bin", "taco")); err != nil || link != bin {
		t.Fatalf("link: %q %v", link, err)
	}
	st, _ := os.Stat(bin)

	// A second commit, installed by <rev>, fills the store and moves nothing;
	// the checkout comes from the store's record.
	write(t, filepath.Join(src, "two.go"), "package main\n", 0o644)
	os.Remove(filepath.Join(src, "broken.go"))
	gitT(t, src, "add", "-A")
	gitT(t, src, "commit", "-q", "-m", "two")
	second := gitT(t, src, "rev-parse", "HEAD")[:12]
	if code, out, _ := call(t, t.TempDir(), "install", second); code != exitOK || out != "OK install "+second+" path="+filepath.Join(store, second, "taco")+"\n" {
		t.Fatalf("install <rev>: code %d, out %q", code, out)
	}
	if link, _ := os.Readlink(filepath.Join(home, ".local", "bin", "taco")); link != bin {
		t.Fatalf("install <rev> moved the link to %q", link)
	}
	// A version already in the store is not rebuilt.
	if code, _, _ := call(t, t.TempDir(), "install", first); code != exitOK {
		t.Fatalf("reinstall: code %d", code)
	}
	if st2, _ := os.Stat(bin); !os.SameFile(st, st2) || !st.ModTime().Equal(st2.ModTime()) {
		t.Fatal("rebuilt a version already in the store")
	}
	// A torn or empty build is rebuilt, never run.
	for _, body := range []string{"", "\x7fELF\x02\x01\x01"} {
		// By rename, not in place: a binary just run can still be busy.
		write(t, bin+".torn", body, 0o755)
		if err := os.Rename(bin+".torn", bin); err != nil {
			t.Fatal(err)
		}
		if code, out, _ := call(t, t.TempDir(), "install", first); code != exitOK {
			t.Fatalf("torn %q: code %d, out %q", body, code, out)
		}
		if got, err := exec.Command(bin).Output(); err != nil || string(got) != "rev "+first+"\n" {
			t.Fatalf("torn %q rebuilt: %q %v", body, got, err)
		}
	}

	// A build that fails prints the compiler's lines, then FAIL, exit 1.
	write(t, filepath.Join(src, "broken.go"), "package main\nnope\n", 0o644)
	gitT(t, src, "add", "-A")
	gitT(t, src, "commit", "-q", "-m", "broken")
	code, out, _ = call(t, t.TempDir(), "install")
	if code != exitFail || !strings.Contains(out, "broken.go:2") || !strings.HasSuffix(out, " failed\n") {
		t.Fatalf("broken build: code %d, out %q", code, out)
	}
	if code, out, _ := call(t, t.TempDir(), "install", "nosuchrev"); code != exitFail || !strings.HasPrefix(out, "FAIL install: nosuchrev is not a commit") {
		t.Fatalf("bad rev: code %d, out %q", code, out)
	}
}

// build compiles ./cmd/taco where the commit has it and the root where it
// does not, so a pre-move rev still installs (D11).
func TestInstallLayouts(t *testing.T) {
	_, store := isolate(t)
	src, old := checkout(t)
	os.MkdirAll(filepath.Join(src, "cmd", "taco"), 0o755)
	gitT(t, src, "mv", "main.go", "cmd/taco/main.go")
	write(t, filepath.Join(src, "lib.go"), "package fixture\n", 0o644)
	gitT(t, src, "add", "-A")
	gitT(t, src, "commit", "-q", "-m", "moved")
	moved := gitT(t, src, "rev-parse", "HEAD")[:12]
	for _, r := range []string{moved, old} {
		bin := filepath.Join(store, r, "taco")
		if code, out, _ := call(t, t.TempDir(), "install", "--src", src, r); code != exitOK || out != "OK install "+r+" path="+bin+"\n" {
			t.Fatalf("install %s: code %d, out %q", r, code, out)
		}
		if got, err := exec.Command(bin).Output(); err != nil || string(got) != "rev "+r+"\n" {
			t.Fatalf("built %s: %q %v", r, got, err)
		}
	}
}

// D6: a semver argument runs go install <module>/cmd/taco@<tag> with an
// absolute GOBIN in a .build- folder under the store, renamed to
// <store>/<tag>/ once the build answers; a relative store is refused.
func TestInstallTag(t *testing.T) {
	home, store := isolate(t)
	stub, rec := t.TempDir(), t.TempDir()
	// The stub go records its argv and GOBIN, and writes a taco that answers.
	write(t, filepath.Join(stub, "go"), "#!/bin/sh\n"+
		"[ -f \"$REC/fail\" ] && { echo 'no such tag'; exit 1; }\n"+
		"echo \"$*\" > \"$REC/argv\"\necho \"$GOBIN\" > \"$REC/gobin\"\npwd > \"$REC/cwd\"\n"+
		"mkdir -p \"$GOBIN\"\nprintf '#!/bin/sh\\necho ok\\n' > \"$GOBIN/taco\"\nchmod +x \"$GOBIN/taco\"\n", 0o755)
	t.Setenv("PATH", stub+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("REC", rec)
	old := modulePath
	modulePath = "example.com/m"
	defer func() { modulePath = old }()
	read := func(n string) string { b, _ := os.ReadFile(filepath.Join(rec, n)); return strings.TrimSpace(string(b)) }

	const tag = "v0.0.2-scratch.1"
	bin := filepath.Join(store, tag, "taco")
	code, out, _ := call(t, t.TempDir(), "install", tag)
	if code != exitOK || out != "OK install "+tag+" path="+bin+"\n" {
		t.Fatalf("install tag: code %d, out %q", code, out)
	}
	if got := read("argv"); got != "install example.com/m/cmd/taco@"+tag {
		t.Fatalf("argv %q", got)
	}
	gobin := read("gobin")
	if !filepath.IsAbs(gobin) || filepath.Dir(filepath.Dir(gobin)) != store || !strings.HasPrefix(filepath.Base(filepath.Dir(gobin)), ".build-") || filepath.Dir(gobin) != read("cwd") {
		t.Fatalf("GOBIN %q, cwd %q, want <store>/.build-*/…", gobin, read("cwd"))
	}
	if !answers(bin) {
		t.Fatal("no build at <store>/<tag>/taco")
	}
	if left, _ := filepath.Glob(filepath.Join(store, ".build-*")); len(left) != 0 {
		t.Fatalf("temporary folders left: %v", left)
	}
	if _, err := os.Lstat(filepath.Join(home, ".local", "bin", "taco")); err == nil {
		t.Fatal("a tag install moved the PATH link")
	}
	// --src beside a tag is a usage error that says why.
	if code, _, errOut := call(t, t.TempDir(), "install", "--src", t.TempDir(), tag); code != exitUsage || !strings.Contains(errOut, "a tag is built from the module proxy, not a checkout") {
		t.Fatalf("tag with --src: code %d, err %q", code, errOut)
	}
	// SemVer 2.0.0 §9: no leading zero in a numeric pre-release identifier.
	for s, want := range map[string]bool{"v1.0.0-01": false, "v1.0.0-rc.01": false, "v1.0.0-0": true, "v1.0.0-rc.10": true, "v1.0.0-01a": true} {
		if isTag(s) != want {
			t.Errorf("isTag(%q) = %v", s, !want)
		}
	}
	// A tag already in the store is not rebuilt.
	os.Remove(filepath.Join(rec, "argv"))
	if code, _, _ := call(t, t.TempDir(), "install", tag); code != exitOK || read("argv") != "" {
		t.Fatalf("reinstall: code %d, argv %q", code, read("argv"))
	}
	// A failed go install prints its output and leaves no build.
	write(t, filepath.Join(rec, "fail"), "", 0o644)
	if code, out, _ := call(t, t.TempDir(), "install", "v0.0.3"); code != exitFail || out != "no such tag\nFAIL install: go install v0.0.3 failed\n" {
		t.Fatalf("failed go install: code %d, out %q", code, out)
	}
	if _, err := os.Stat(filepath.Join(store, "v0.0.3")); err == nil {
		t.Fatal("a failed install left <store>/v0.0.3")
	}
	os.Remove(filepath.Join(rec, "fail"))
	// A relative XDG_DATA_HOME is refused before go runs.
	t.Setenv("XDG_DATA_HOME", "rel")
	if code, out, _ := call(t, t.TempDir(), "install", "v0.0.4"); code != exitFail || !strings.HasPrefix(out, "FAIL install: the store rel/taco is not an absolute path") || read("argv") != "" {
		t.Fatalf("relative store: code %d, out %q, argv %q", code, out, read("argv"))
	}
}

// Only a linking install records --src; a <rev> install leaves it.
func TestInstallSrcRecord(t *testing.T) {
	_, store := isolate(t)
	a, _ := checkout(t)
	b, revB := checkout(t)
	rec := filepath.Join(store, "src")
	read := func() string { got, _ := os.ReadFile(rec); return string(got) }
	if code, out, _ := call(t, t.TempDir(), "install", "--src", a); code != exitOK || read() != a+"\n" {
		t.Fatalf("linking install: code %d, out %q, src %q", code, out, read())
	}
	if code, out, _ := call(t, t.TempDir(), "install", "--src", b, revB); code != exitOK || read() != a+"\n" {
		t.Fatalf("rev install: code %d, out %q, src %q", code, out, read())
	}
	if code, out, _ := call(t, t.TempDir(), "install", "--src", b); code != exitOK || read() != b+"\n" {
		t.Fatalf("relink: code %d, out %q, src %q", code, out, read())
	}
}

// cmdRecords reads the cmd records in the session log sid of project p.
func cmdRecords(t *testing.T, home, p, sid string) []map[string]any {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(home, ".local", "state", "taco", "log", filepath.Base(p), sid+".jsonl"))
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var r map[string]any
		if json.Unmarshal([]byte(l), &r) == nil && r["kind"] == "cmd" {
			out = append(out, r)
		}
	}
	return out
}

// A handed-off call logs once, in the pinned process: the dispatcher writes
// none. The process that runs a command writes exactly one; hook, --help and
// a usage error write none.
func TestCmdRecord(t *testing.T) {
	home, store := isolate(t)
	fakeStore(t, store)
	t.Setenv("CLAUDE_CODE_SESSION_ID", "s1")
	p := project(t, pin)
	if code, _, _ := call(t, p, "verify", "--fast"); code != 7 {
		t.Fatalf("dispatch: code %d", code)
	}
	if got := cmdRecords(t, home, p, "s1"); len(got) != 0 {
		t.Fatalf("dispatcher logged: %v", got)
	}
	old := rev
	rev = pin
	defer func() { rev = old }()
	call(t, p, "version")
	call(t, p, "version", "--help")
	call(t, p, "nosuch")
	t.Setenv("CLAUDE_PROJECT_DIR", p)
	call(t, p, "hook", "baseline")
	got := cmdRecords(t, home, p, "s1")
	if len(got) != 1 || got[0]["text"] != "version" || got[0]["exit"] != float64(0) || got[0]["ms"] == nil {
		t.Fatalf("want one version record, got %v", got)
	}
	t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	call(t, p, "version")
	if got := cmdRecords(t, home, p, "cli"); len(got) != 1 {
		t.Fatalf("no session: %v", got)
	}
}
