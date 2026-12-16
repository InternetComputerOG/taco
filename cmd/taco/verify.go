// This file holds `taco verify` (REFERENCE.md Board), ported from verify.sh: corpus, harness (taco check in process),
// then the project's stages; one run at a time; the run id exit-check reads.
package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const verifyUsage = "verify [--fast] [--fresh] [--root <dir>]: the board of the project at <dir> (default: the one holding the cwd; a child on its own harness, a `children` root that a coordinating project's `child_harness.<n>.board` names, runs that command at its root as its one stage): corpus (where project.json has a corpus object), harness (taco check), then project.json's stages through bash -c; --fast runs corpus, harness and the stages marked fast; a clean tree whose logged full run is green on this tree and the children's HEADs prints OK verify reused run=<id> and runs nothing, --fresh runs anyway; exit 0 green, 1 red, 2 usage, 3 a stage printed SKIP (not a pass), 75 the lock or every machine board slot stayed held (VERIFY_LOCK_WAIT seconds, default 110; a waiting board says so at once)"

var (
	skipLine    = regexp.MustCompile(`(?m)^[a-z][a-z0-9-]* SKIP (.*)$`)
	findingLine = regexp.MustCompile(`^ - |^[^ ]+:[0-9]+: `)
	// logRef is the kept log's name on a FAIL row, different on every run; the
	// Stop gate drops it to compare one red run's findings with the last's.
	logRef = regexp.MustCompile(` · log=\S+`)
	// failHead starts one failure's report: unittest's FAIL:/ERROR:, go
	// test's --- FAIL:, pytest's ____ name ____.
	failHead = regexp.MustCompile(`^(FAIL|ERROR): |^--- FAIL: |^_{3,} .+ _{3,}$`)
	// lastRunAt is this process's last run id second: two in-process runs
	// in one second (the Stop gate's) still get distinct ids.
	lastRunAt time.Time
)

// A failed stage's excerpt: its first lines and its last, where a test
// runner prints the assertion and the summary.
const excerptHead, excerptTail = 5, 15

type stage struct {
	Name string `json:"name"`
	Run  string `json:"run"`
	Fast bool   `json:"fast"`
}

type board struct {
	root, log  string
	keep       string // the red run's own log, root-relative
	logw       io.Writer
	buf        bytes.Buffer
	lines      []string // stdout: SKIP, FAIL and NOTRUN rows and a FAIL's findings
	failed     []string
	skipped    []string
	n          int
	projFailed string
}

// tmpWarnAt is the use of the filesystem holding /tmp, in percent, from which
// spawn and verify warn. Boards failed at 80 % of a 7.7 GB tmpfs, and one
// tool's cache alone (Node's compile cache, 1.1 to 1.4 GB) is 15 to 18
// points of it; at 65 % one more such cache still fits below 80, and the
// ordinary use measured there (26 to 34 %) stays well clear of it.
const tmpWarnAt = 65

// tmpUse reads the filesystem holding /tmp as df does: bytes used, and used
// plus what an ordinary user may still write. A test swaps it.
var tmpUse = func() (used, size uint64, err error) {
	var st syscall.Statfs_t
	if err = syscall.Statfs("/tmp", &st); err != nil {
		return 0, 0, err
	}
	b := uint64(st.Bsize)
	used = (st.Blocks - st.Bfree) * b
	return used, used + st.Bavail*b, nil
}

// tmpWarn is one WARN line when /tmp's filesystem is at tmpWarnAt or past it,
// else "": a full /tmp fails the tests and tools that write there.
func tmpWarn() string {
	used, size, err := tmpUse()
	if err != nil || size == 0 || used*100 < tmpWarnAt*size {
		return ""
	}
	return fmt.Sprintf("WARN tmp: the filesystem holding /tmp is %d %% used (%.1f of %.1f GB, warns from %d %%); tests and tools that write there fail when it fills: free space there\n",
		used*100/size, float64(used)/1e9, float64(size)/1e9, tmpWarnAt)
}

func cmdVerify(e *env, args []string) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fast := false
	fs.BoolFunc("fast", "corpus, harness and the stages marked \"fast\": true only (the Stop gate's board)", func(string) error {
		if fast {
			return errors.New("--fast given twice")
		}
		fast = true
		return nil
	})
	fresh := fs.Bool("fresh", false, "run the board even when a logged green run matches this tree and the children's HEADs")
	at := fs.String("root", "", "board the project at this directory, not the cwd's")
	if _, code, stop := parse(e, "verify", fs, args, 0, 0); stop {
		return code
	}
	root := projectRoot(e, false)
	dir := gitOut(e.cwd, "rev-parse", "--show-toplevel")
	if *at != "" {
		dir = realpathM(abs(e.cwd, *at))
		root = dir
	}
	// A child on its own harness has no project.json: the coordinating
	// project's child_harness.<n>.board boards it, at its root.
	cmd := ""
	if dir != "" && !exists(filepath.Join(dir, projectJSON)) {
		if cmd = childBoard(e, dir); cmd != "" {
			root = dir
			if err := exclude(root, "/work/scratch/"); err != nil {
				fmt.Fprintf(e.stdout, "FAIL verify: %v\n", err)
				return exitFail
			}
		}
	}
	if cmd == "" && (root == "" || !exists(filepath.Join(root, projectJSON))) {
		fmt.Fprintf(e.stdout, "FAIL verify: no %s in %s or above, and no coordinating project's child_harness.<n>.board names it\n", projectJSON, cmp.Or(*at, e.cwd))
		return exitFail
	}
	fmt.Fprint(e.stdout, tmpWarn())
	scratch := filepath.Join(root, "work", "scratch")
	_ = os.MkdirAll(scratch, 0o755)

	// One run at a time: a second run would truncate the log the first
	// one's caller reads. The wait ends before Claude Code's 120 s Bash
	// timeout, so the caller reads the FAIL line, not a kill.
	wait, err := strconv.Atoi(e.getenv("VERIFY_LOCK_WAIT"))
	if err != nil || wait < 0 {
		wait = 110
	}
	deadline := time.Now().Add(time.Duration(wait) * time.Second)
	if lock, err := os.OpenFile(filepath.Join(scratch, "verify.lock"), os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		defer lock.Close()
		if waitFlock(e, []*os.File{lock}, deadline, fmt.Sprintf("WAIT verify: another run holds work/scratch/verify.lock; waiting up to %ds\n", wait)) < 0 {
			fmt.Fprintf(e.stdout, "FAIL verify: another run holds work/scratch/verify.lock (waited %ds); nothing was run\n", wait)
			return exitLocked
		}
	} else {
		fmt.Fprintf(e.stderr, "taco verify: no lock (%v); a concurrent run can overwrite this run's log\n", err)
	}
	// Boards across checkouts share the machine: a full board takes one of
	// boardSlots machine-wide slots. A --fast board (the Stop gate's, under a
	// 120 s hook timeout) and a board run inside another board's stage take none.
	if !fast && e.getenv("TACO_BOARD_SLOT") == "" {
		slot, ok := boardSlot(e, deadline, wait)
		if !ok {
			fmt.Fprintf(e.stdout, "FAIL verify: all %d board slots on this machine are held (waited %ds); nothing was run\n", boardSlots, wait)
			return exitLocked
		}
		if slot != nil {
			defer slot.Close()
		}
	}

	// The last full run and the last fast run each keep their own log, so a
	// Stop gate's --fast never overwrites the full run taco exit reads.
	logName := "verify.log"
	if fast {
		logName = "verify-fast.log"
	}
	// A clean tree whose logged full run is green on this tree and these
	// children's HEADs answers from that run.
	ck := childrenKey(root)
	if !fast && !*fresh && gitOut(root, "status", "--porcelain") == "" {
		if t := treeKey(root); len(t) >= 12 {
			if id := loggedRun(root, t[:12]); id != "" {
				if log, err := os.ReadFile(filepath.Join(scratch, logName)); err == nil && strings.Contains(string(log), "=== taco verify run "+id+" ===\n"+ck+"\n") {
					fmt.Fprintf(e.stdout, "OK verify reused run=%s\n", id)
					return exitOK
				}
			}
		}
	}
	id := runID(root)
	b := &board{root: root, log: filepath.Join(scratch, logName), keep: "work/scratch/verify-" + id + ".log"}
	b.logw = &b.buf
	if f, err := os.Create(b.log); err == nil {
		defer f.Close()
		b.logw = io.MultiWriter(f, &b.buf)
	}
	mode := ""
	if fast {
		mode = " --fast"
	}
	fmt.Fprintf(b.logw, "=== taco verify run %s%s ===\n%s\n", id, mode, ck)

	switch {
	case cmd != "":
		// One stage, as scanRuns counts a root with no project.json.
		b.stage("board", true, func(w io.Writer) int { return b.bash(w, "-c", cmd) })
	default:
		if pjHasCorpus(root) {
			b.stage("corpus", false, b.corpus)
		}
		b.stage("harness", false, func(w io.Writer) int { return checkRoot(root, w) })
		b.project(fast)
	}

	for _, l := range b.lines {
		fmt.Fprintln(e.stdout, l)
	}
	if len(b.failed) > 0 {
		// The red run's log under its id, which no later run overwrites.
		if err := os.WriteFile(filepath.Join(root, b.keep), b.buf.Bytes(), 0o644); err != nil {
			fmt.Fprintf(e.stderr, "taco verify: keep %s: %v\n", b.keep, err)
		}
		fmt.Fprintf(e.stdout, "FAIL verify %s log=%s run=%s\n", strings.Join(b.failed, ","), b.keep, id)
		return exitFail
	}
	if len(b.skipped) > 0 {
		// SKIP is never OK and never red: no OK line, and an exit code that
		// commit, the Stop gate and exit all read as not green.
		fmt.Fprintf(e.stdout, "SKIP verify %s: a skipped stage is not a pass; give it its inputs run=%s\n", strings.Join(b.skipped, ","), id)
		return exitIncomplete
	}
	fmt.Fprintf(e.stdout, "OK verify stages=%d run=%s\n", b.n, id)
	return exitOK
}

// boardSlots is how many full boards run at once on one machine. Measured on
// a 12-core machine, this CLI's own board with no cached tests: one alone
// 147 s; two at once 228 s each; three at once 292 s each, so three still
// finish more boards per minute than two, and a fourth board waits.
const boardSlots = 3

// waitFlock takes an exclusive flock on the first of files that is free, and
// returns its index; while none is, it prints say once and retries until
// deadline, then returns -1.
func waitFlock(e *env, files []*os.File, deadline time.Time, say string) int {
	for said := false; ; {
		for i, f := range files {
			if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
				return i
			}
		}
		if !said {
			fmt.Fprint(e.stdout, say)
			said = true
		}
		if time.Now().After(deadline) {
			return -1
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// boardSlot takes one of the machine's board slots, flock files under
// $XDG_RUNTIME_DIR/taco, and returns it held (nil when they cannot be made:
// the board runs unbounded), or false when none came free by deadline.
func boardSlot(e *env, deadline time.Time, wait int) (*os.File, bool) {
	dir := filepath.Dir(runtimeSettings(e, ""))
	if os.MkdirAll(dir, 0o700) != nil {
		return nil, true
	}
	var files []*os.File
	for i := range boardSlots {
		f, err := os.OpenFile(filepath.Join(dir, fmt.Sprintf("board-slot-%d.lock", i)), os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			continue
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		return nil, true
	}
	got := waitFlock(e, files, deadline, fmt.Sprintf("WAIT verify: all %d board slots on this machine are held by other boards; waiting up to %ds\n", boardSlots, wait))
	for i, f := range files {
		if i != got {
			f.Close()
		}
	}
	if got < 0 {
		return nil, false
	}
	return files[got], true
}

// runID is <UTC>-<pid>-<tree12>, the tree being treeKey's; exit and
// taco commit match a board to the unit's tree by it. Outside Git it has no
// tree.
func runID(root string) string {
	at := time.Now().UTC().Truncate(time.Second)
	if !at.After(lastRunAt) {
		at = lastRunAt.Add(time.Second)
	}
	lastRunAt = at
	id := fmt.Sprintf("%s-%d", at.Format("20060102T150405Z"), os.Getpid())
	if t := treeKey(root); len(t) >= 12 {
		id += "-" + t[:12]
	}
	return id
}

// childrenKey is the log's second line: the HEAD of each repo project.json's
// `children` names, sorted, so a reused run covers the code a suite runs.
func childrenKey(root string) string {
	var heads []string
	for n, p := range children(readObj(filepath.Join(root, projectJSON)), root) {
		heads = append(heads, n+"="+gitOut(p, "rev-parse", "HEAD"))
	}
	sort.Strings(heads)
	return "=== children " + strings.Join(heads, " ") + " ==="
}

// treeKey is the tree as it stands in checkout root: the work tree as `git
// add -A` would stage it, through a copy of the index; HEAD's tree when the
// checkout is clean, "" when it cannot be read (the one board key).
func treeKey(root string) string {
	idx, err := exec.Command("git", "-C", root, "rev-parse", "--path-format=absolute", "--git-path", "index").Output()
	if err != nil {
		return ""
	}
	f, err := os.CreateTemp("", "taco-index-")
	if err != nil {
		return ""
	}
	tmp := f.Name()
	f.Close()
	defer os.Remove(tmp)
	if src, err := os.ReadFile(strings.TrimSpace(string(idx))); err == nil {
		if os.WriteFile(tmp, src, 0o644) != nil {
			return ""
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return ""
	} else {
		os.Remove(tmp) // no index yet: git makes one
	}
	git := func(args ...string) ([]byte, error) {
		c := exec.Command("git", args...)
		c.Dir, c.Env = root, append(os.Environ(), "GIT_INDEX_FILE="+tmp)
		return c.Output()
	}
	if _, err := git("add", "-A"); err != nil {
		return ""
	}
	tree, err := git("write-tree")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(tree))
}

func pjHasCorpus(root string) bool {
	var pj struct {
		Corpus json.RawMessage `json:"corpus"`
	}
	b, err := os.ReadFile(filepath.Join(root, projectJSON))
	return err == nil && json.Unmarshal(b, &pj) == nil && bytes.HasPrefix(bytes.TrimSpace(pj.Corpus), []byte("{"))
}

// stage runs one stage and records its row. A project stage after the first
// project FAIL is NOTRUN, naming it.
func (b *board) stage(name string, proj bool, run func(w io.Writer) int) {
	b.n++
	if proj && b.projFailed != "" {
		b.lines = append(b.lines, fmt.Sprintf("%s NOTRUN prerequisite stage `%s` failed", name, b.projFailed))
		b.failed = append(b.failed, name)
		return
	}
	var out bytes.Buffer
	rc := run(&out)
	fmt.Fprintf(b.logw, "=== stage %s (exit %d) ===\n%s\n", name, rc, out.String())
	text := strings.TrimRight(out.String(), "\n")
	if rc == 0 {
		// Green is OK; a stage whose inputs are absent says `<name> SKIP <why>`,
		// and SKIP is never OK: the board ends SKIP, not OK.
		if m := skipLine.FindStringSubmatch(text); m != nil {
			b.lines = append(b.lines, name+" SKIP "+m[1])
			b.skipped = append(b.skipped, name)
		}
		return
	}
	if proj {
		b.projFailed = name
	}
	b.failed = append(b.failed, name)
	var findings, all []string
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		all = append(all, l)
		if findingLine.MatchString(l) {
			findings = append(findings, l)
		}
	}
	if len(findings) == 0 {
		findings = all
	}
	first := fmt.Sprintf("exit %d", rc)
	if len(findings) > 0 {
		first = strings.TrimPrefix(findings[0], " - ")
	}
	ref := " · log=" + b.keep
	if len(findings) > excerptHead+excerptTail {
		from := len(findings) - excerptTail
		tail := findings[from:]
		// A long assertion diff would push the last failure's
		// header and assertion out of the tail, so the tail starts there,
		// and the runner's summary line closes it.
		for i := len(findings) - 1; i > excerptHead; i-- {
			if failHead.MatchString(findings[i]) {
				if i < from {
					end := i + excerptTail - 1
					tail = append(findings[i:end:end], fmt.Sprintf("… %d lines omitted%s", len(findings)-1-end, ref), findings[len(findings)-1])
					from = i
				}
				break
			}
		}
		findings = append(append(findings[:excerptHead:excerptHead], fmt.Sprintf("… %d lines omitted%s", from-excerptHead, ref)), tail...)
	}
	b.lines = append(b.lines, name+" FAIL "+first+ref)
	b.lines = append(b.lines, findings...)
}

// corpus is `taco corpus --check` in process: the lock, the
// citations (the instruction surfaces and the decision record included) and
// the form gates in one call, writing nothing.
func (b *board) corpus(w io.Writer) int {
	return cmdCorpus(&env{nil, w, w, b.root, os.Getenv}, []string{"--check"})
}

// bash runs at the root with no stdin, so a stage that would prompt fails
// instead of hanging the board. The stage is a process group of its own,
// killed whole when the board is signalled, so it cannot run on into the next
// board, and when bash exits, so nothing it started in the background outlives
// it (harness-parent #26); its result is bash's exit alone. Its output is a pipe
// the board reads, so a leftover holding it does not hold the board. A board
// inside it takes no machine slot (this one holds it).
func (b *board) bash(w io.Writer, args ...string) int {
	pr, pw, err := os.Pipe()
	if err != nil {
		fmt.Fprintf(w, "bash: %v\n", err)
		return 1
	}
	copied := make(chan struct{})
	go func() { io.Copy(w, pr); pr.Close(); close(copied) }()
	c := exec.Command("bash", args...)
	c.Dir, c.Stdout, c.Stderr = b.root, pw, pw
	c.Env = append(os.Environ(), "TACO_BOARD_SLOT=1")
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	done := make(chan struct{})
	err = c.Start()
	pw.Close()
	if err == nil {
		go func() {
			select {
			case s := <-sig:
				syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
				signal.Stop(sig)
				syscall.Kill(os.Getpid(), s.(syscall.Signal)) // the board dies of it as it would have
			case <-done:
			}
		}()
		err = c.Wait()
		syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	}
	signal.Stop(sig)
	close(done)
	<-copied
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ee) && ee.ExitCode() > 0:
		return ee.ExitCode()
	default:
		fmt.Fprintf(w, "bash: %v\n", err)
		return 1
	}
}

// project runs project.json's stages in order; --fast keeps the ones
// marked fast. A project.json that is not an object with a `stages`
// list of {name, run} strings is a `stages` FAIL, and none runs. --fast reads
// it only where it marks a stage fast; a broken one is then harness's finding.
func (b *board) project(fast bool) {
	var pj struct {
		Stages []stage `json:"stages"`
	}
	raw, err := os.ReadFile(filepath.Join(b.root, projectJSON))
	ok := err == nil && json.Unmarshal(raw, &pj) == nil && validStages(raw)
	if fast && !ok {
		return
	}
	if !ok {
		why := "absent; it holds the project's prefix and stages"
		if err == nil {
			why = "not an object whose `stages` is a list of {name, run} strings"
		}
		b.n++
		b.failed = append(b.failed, "stages")
		b.lines = append(b.lines, fmt.Sprintf("stages FAIL %s: %s", projectJSON, why))
		return
	}
	for _, s := range pj.Stages {
		if fast && !s.Fast {
			continue
		}
		b.stage(s.Name, true, func(w io.Writer) int { return b.bash(w, "-c", s.Run) })
	}
}

// validStages is the shape check: each entry an object with string name and run.
func validStages(raw []byte) bool {
	var pj map[string]json.RawMessage
	var list []map[string]json.RawMessage
	if json.Unmarshal(raw, &pj) != nil || json.Unmarshal(pj["stages"], &list) != nil || list == nil && string(bytes.TrimSpace(pj["stages"])) != "[]" {
		return false
	}
	for _, s := range list {
		var name, run string
		if s == nil || !bytes.HasPrefix(s["name"], []byte(`"`)) || !bytes.HasPrefix(s["run"], []byte(`"`)) ||
			json.Unmarshal(s["name"], &name) != nil || json.Unmarshal(s["run"], &run) != nil {
			return false
		}
	}
	return true
}

// childBoard is the board command a coordinating project's
// child_harness.<n>.board names for the child whose root is dir, "" for
// none. The coordinating project is the one the unit's TACO_ROOT names
// (unitCoord), else the caller's own.
func childBoard(e *env, dir string) string {
	for _, c := range []string{unitCoord(e, dir), projectRoot(e, false)} {
		if c == "" || c == dir {
			continue
		}
		pj := readObj(filepath.Join(c, projectJSON))
		for n, p := range children(pj, c) {
			if realpathM(p) == dir {
				if s, _ := asMap(asMap(pj["child_harness"])[n])["board"].(string); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

// unitCoord is TACO_ROOT when it is the coordinating root of the unit this
// command runs for: its inventory holds this pane's line (or the line of a
// session id in sid, a hook's), and that unit's root, or a repo its Writes:
// names, is root (a checkout with no project.json passes its git top level);
// a review's line, which acts for its run alone, always. Else root. A unit
// that drives another project then reads that project, not its own run.
func unitCoord(e *env, root string, sid ...string) string {
	c, pane := e.getenv("TACO_ROOT"), e.getenv("HERDR_PANE_ID")
	if !filepath.IsAbs(c) || !exists(filepath.Join(c, "work", "scratch", "executive.md")) {
		return root
	}
	c, rr := realpathM(c), realPath(root)
	hd, _ := header(c)
	d, _ := readPlan(abs(c, hd["doc"]))
	for _, l := range inventory(c) {
		f := strings.Fields(l)
		if len(f) != 10 || !(pane != "" && f[2] == pane || f[3] != "" && slices.Contains(sid, f[3])) {
			continue
		}
		if isReview(f) || realPath(unitDir(c, f[4])) == rr {
			return c
		}
		if b := d.findOr(f[0]); b != nil {
			for _, p := range b.paths {
				if covers([]string{rr}, p) {
					return c
				}
			}
		}
	}
	return root
}

// exclude adds line to the checkout dir's own exclude file, once:
// /work/scratch/ there leaves a child's board log and scratch out of its tree.
func exclude(dir, line string) error {
	p := gitOut(dir, "rev-parse", "--path-format=absolute", "--git-path", "info/exclude")
	if p == "" {
		return fmt.Errorf("%s is not a Git checkout", dir)
	}
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if slices.Contains(strings.Split(string(b), "\n"), line) {
		return nil
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, append(b, line+"\n"...), 0o644)
}
