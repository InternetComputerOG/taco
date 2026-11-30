// This file holds `taco verify` (REFERENCE.md Board), ported from verify.sh with the
// audit's rows applied (E46–E53): corpus, harness (taco check in process),
// then the project's stages; one run at a time; the run id exit-check reads.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const verifyUsage = "verify [--fast] [--fresh]: the board: corpus (where project.json has a corpus object), harness (taco check), then project.json's stages through bash -c; --fast runs corpus, harness and the stages marked fast; a clean tree whose logged full run is green on this tree and the children's HEADs prints OK verify reused run=<id> and runs nothing, --fresh runs anyway; exit 0 green, 1 red, 2 usage, 75 the lock is held"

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
	// in one second (the Stop gate's) still get distinct ids (Z.1 risk 1).
	lastRunAt time.Time
)

// A failed stage's excerpt: its first lines and its last, where a test
// runner prints the assertion and the summary (F29).
const excerptHead, excerptTail = 5, 15

type stage struct {
	Name string `json:"name"`
	Run  string `json:"run"`
	Fast bool   `json:"fast"`
}

type board struct {
	root, log  string
	keep       string // the red run's own log, root-relative (F29)
	logw       io.Writer
	buf        bytes.Buffer
	lines      []string // stdout: SKIP, FAIL and NOTRUN rows and a FAIL's findings
	failed     []string
	n          int
	projFailed string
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
	if _, code, stop := parse(e, "verify", fs, args, 0, 0); stop {
		return code
	}
	root := projectRoot(e, false)
	if root == "" {
		fmt.Fprintf(e.stdout, "FAIL verify: no %s in %s or above\n", projectJSON, e.cwd)
		return exitFail
	}
	scratch := filepath.Join(root, "work", "scratch")
	_ = os.MkdirAll(scratch, 0o755)

	// One run at a time (E48): a second run would truncate the log the first
	// one's caller reads.
	if lock, err := os.OpenFile(filepath.Join(scratch, "verify.lock"), os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		defer lock.Close()
		wait, err := strconv.Atoi(e.getenv("VERIFY_LOCK_WAIT"))
		if err != nil || wait < 0 {
			wait = 600
		}
		deadline := time.Now().Add(time.Duration(wait) * time.Second)
		for syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
			if time.Now().After(deadline) {
				fmt.Fprintf(e.stdout, "FAIL verify: another run holds work/scratch/verify.lock (waited %ds); nothing was run\n", wait)
				return exitLocked
			}
			time.Sleep(100 * time.Millisecond)
		}
	} else {
		fmt.Fprintf(e.stderr, "taco verify: no lock (%v); a concurrent run can overwrite this run's log\n", err)
	}

	// The last full run and the last fast run each keep their own log, so a
	// Stop gate's --fast never overwrites the full run taco exit reads.
	logName := "verify.log"
	if fast {
		logName = "verify-fast.log"
	}
	// F74: a clean tree whose logged full run is
	// green on this tree and these children's HEADs answers from that run.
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

	if pjHasCorpus(root) {
		b.stage("corpus", false, b.corpus)
	}
	b.stage("harness", false, func(w io.Writer) int { return checkRoot(root, w) })
	b.project(fast)

	for _, l := range b.lines {
		fmt.Fprintln(e.stdout, l)
	}
	if len(b.failed) > 0 {
		// F29: the red run's log under its id, which no later run overwrites.
		if err := os.WriteFile(filepath.Join(root, b.keep), b.buf.Bytes(), 0o644); err != nil {
			fmt.Fprintf(e.stderr, "taco verify: keep %s: %v\n", b.keep, err)
		}
		fmt.Fprintf(e.stdout, "FAIL verify %s log=%s run=%s\n", strings.Join(b.failed, ","), b.keep, id)
		return exitFail
	}
	fmt.Fprintf(e.stdout, "OK verify stages=%d run=%s\n", b.n, id)
	return exitOK
}

// runID is <UTC>-<pid>-<tree12> (E49), the tree being treeKey's; exit and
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
// `children` names, sorted, so a reused run covers the code a suite runs (F74).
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
// checkout is clean, "" when it cannot be read (F70: the one board key).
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
// project FAIL is NOTRUN, naming it (E52).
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
		// and SKIP is never OK, so it prints even on green (E50).
		if m := skipLine.FindStringSubmatch(text); m != nil {
			b.lines = append(b.lines, name+" SKIP "+m[1])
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
		// Z.1 risk 2: a long assertion diff would push the last failure's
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

// corpus is `taco corpus --check` in process (D6, E51): the lock, the
// citations (the instruction surfaces and the decision record included) and
// the form gates in one call, writing nothing.
func (b *board) corpus(w io.Writer) int {
	return cmdCorpus(&env{nil, w, w, b.root, os.Getenv}, []string{"--check"})
}

// bash runs at the root with no stdin, so a stage that would prompt fails
// instead of hanging the board.
func (b *board) bash(w io.Writer, args ...string) int {
	c := exec.Command("bash", args...)
	c.Dir, c.Stdout, c.Stderr = b.root, w, w
	err := c.Run()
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

// project runs project.json's stages in order (E52); --fast keeps the ones
// marked fast (E53). A project.json that is not an object with a `stages`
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
