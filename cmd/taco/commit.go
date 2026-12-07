package main

// taco commit: the unit's closing call, and the executive's for its record
// paths. It commits the named paths, boards that commit, and pushes only a
// green one, and at a review point only once the review has run.

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// msgList is a repeated -m.
type msgList []string

func (m *msgList) String() string     { return strings.Join(*m, "\n\n") }
func (m *msgList) Set(v string) error { *m = append(*m, v); return nil }

func cmdCommit(e *env, args []string) int {
	bad := func(m string) int { return usage(e, "commit", m) }
	var msgs msgList
	fs := flag.NewFlagSet("commit", flag.ContinueOnError)
	fs.Var(&msgs, "m", "`<message>`: the subject, then each body paragraph (repeat)")
	paths, code, stop := parse(e, "commit", fs, args, 1, 1<<16)
	if stop {
		return code
	}
	if len(msgs) == 0 {
		return bad("commit takes -m <subject> [-m <body>]... <path>...")
	}
	r := gitOut(e.cwd, "rev-parse", "--show-toplevel")
	if r == "" {
		return bad(e.cwd + " is not a Git checkout")
	}
	// Where nothing can board the checkout, a commit would be left unpushed:
	// refused with nothing done.
	if projectRoot(e, false) == "" && childBoard(e, r) == "" {
		return bad(fmt.Sprintf("nothing can board %s (no %s there or above, and no coordinating project's child_harness.<n>.board names it): commit by git, git -C %s commit, then git -C %s push", r, projectJSON, r, r))
	}
	// In a unit's session (its pane on a line under a doc= header), the
	// subject is exit's: <PREFIX> <unit>: … (exit 2, nothing done).
	for _, p := range paths { // a review architect commits only the doc and the ledger
		if r := reviewRefusal(e, projectRoot(e, false), "", realpathM(abs(e.cwd, p)), true); r != "" {
			return bad(r)
		}
	}
	want, root := "", projectRoot(e, false)
	var ul []string
	var ub *block
	var named []string // the record paths the session's unit's Writes: names
	full := make([]string, len(paths))
	for i, p := range paths {
		full[i] = realPath(abs(e.cwd, p))
	}
	if root != "" {
		// A live unit in this checkout owns its Writes:; beside it only the
		// record paths it does not name commit (exit 2, nothing done).
		if r := liveRefusal(e, root, full); r != "" {
			return bad(r)
		}
		if want, ul, ub = sessionUnit(e, root); want != "" && !strings.HasPrefix(msgs[0], want) {
			return bad(fmt.Sprintf("subject %q is not \"%s…\"", msgs[0], want))
		}
		for _, p := range full {
			if want == "" {
				break
			}
			// A records file is taco's alone: a unit's disk copy may lag HEAD.
			if f := recordsIn(r, p); f != "" {
				return bad(f + " is taco's record: taco record writes it, never a unit's commit")
			}
			if ub != nil && recordPath(e, root, p) && covers(ub.paths, p) {
				named = append(named, rel(r, p))
			}
		}
	}
	// A record commit, every path under work/, boards with the fast stages
	// (the developer's call); not in a unit's session, whose end check needs a
	// full run on its tree.
	fast := want == ""
	for _, p := range paths {
		rp, err := filepath.Rel(r, abs(e.cwd, p))
		fast = fast && err == nil && (rp == "work" || strings.HasPrefix(rp, "work"+string(filepath.Separator)))
	}
	// Paths with nothing to commit: HEAD is the commit to board and push (a
	// unit the end check sent back for an unpushed or unboarded commit).
	committed := false
	msg := strings.Join(msgs, "\n\n") + "\n"
	if st, err := exec.Command("git", append([]string{"-C", e.cwd, "status", "--porcelain", "--"}, paths...)...).Output(); err != nil || len(st) > 0 {
		if len(named) > 0 {
			c, err := commitFromHead(r, named, paths, e.cwd, msg)
			if err != nil {
				fmt.Fprintf(e.stdout, "FAIL commit: %s\n", err)
				return exitFail
			}
			committed = c != ""
		} else {
			// Only a path on disk is added (an untracked one needs it); a path
			// gone from disk, the old side of a git mv or a git rm, matches no
			// file for add, and commit's pathspec takes its deletion from HEAD.
			add := []string{"-C", e.cwd, "add", "-A", "--"}
			for _, p := range paths {
				if _, err := os.Lstat(abs(e.cwd, p)); err == nil {
					add = append(add, p)
				}
			}
			if len(add) > 4 {
				if err := gitLocked(add...); err != nil {
					fmt.Fprintf(e.stdout, "FAIL add: %s\n", err)
					return exitFail
				}
			}
			ca := []string{"-C", e.cwd, "commit", "-q"}
			for _, m := range msgs {
				ca = append(ca, "-m", m)
			}
			if err := gitLocked(append(append(ca, "--"), paths...)...); err != nil {
				fmt.Fprintf(e.stdout, "FAIL commit: %s\n", err)
				return exitFail
			}
			committed = true
		}
	}
	// In a unit's session the commit closed is the unit's newest, which a
	// record commit beside it may have put below HEAD.
	what, s := "HEAD", gitOut(r, "log", "-1", "--format=%s")
	if want != "" {
		what, s = "the unit's newest commit", ""
		if hs := unitCommits(r, want[:strings.Index(want, " ")], ul[0], "HEAD"); len(hs) > 0 {
			s = gitOut(r, "log", "-1", "--format=%s", hs[0])
		}
	}
	if !committed && s != msgs[0] {
		return bad(fmt.Sprintf("nothing to commit in the paths, and %s is %q, not %q", what, s, msgs[0]))
	}
	sha := gitOut(r, "rev-parse", "--short", "HEAD")
	// The board on that commit: a green full run on the tree as it stands
	// (exit's key), else one now.
	line := ""
	if tree := treeKey(r); len(tree) >= 12 {
		if id := loggedRun(r, tree[:12]); id != "" {
			line = "OK verify (logged) run=" + id
		}
	}
	if line == "" {
		var out bytes.Buffer
		var va []string
		if fast {
			va = []string{"--fast"}
		}
		rc := cmdVerify(&env{nil, &out, &out, r, e.getenv}, va)
		line = lastNonEmpty(out.String())
		if fast {
			line = "board --fast (every path under work/): " + line
		}
		if rc != exitOK {
			// verify's FAIL rows and excerpts, which name the test and
			// the kept log, before its summary line.
			rows := lines(out.String())
			for _, l := range rows[:max(len(rows)-1, 0)] {
				fmt.Fprintln(e.stdout, l)
			}
			fmt.Fprintf(e.stdout, "FAIL board: %s\n", line)
			fmt.Fprintf(e.stdout, "FAIL commit %s: committed, not pushed\n", sha)
			return exitFail
		}
	}
	br := gitOut(r, "rev-parse", "--abbrev-ref", "HEAD")
	if strings.HasPrefix(br, "unit/") {
		fmt.Fprintf(e.stdout, "OK commit %s · %s · not pushed (%s)\n", sha, line, br)
		return exitOK
	}
	// A review point's work reaches the remote only after its review: the
	// verifier's SubagentStop in the unit's log.
	if ub != nil && (ub.review || ub.skill == "/settle") && !reviewerRan(e, ul[4], ul[3], ul[5]) {
		fmt.Fprintf(e.stdout, "OK commit %s · %s · not pushed: %s is a review point and its log holds no verifier SubagentStop; once the review passes, the next taco commit pushes it\n", sha, line, ul[0])
		return exitOK
	}
	if _, err := git(r, "remote", "get-url", "origin"); err != nil { // a new solo project has none yet
		fmt.Fprintf(e.stdout, "OK commit %s · %s · not pushed (no origin)\n", sha, line)
		return exitOK
	}
	if out, err := exec.Command("git", "-C", r, "push", "-q", "origin", br).CombinedOutput(); err != nil {
		fmt.Fprintf(e.stdout, "FAIL push: %s\n", strings.Join(strings.Fields(string(out)), " "))
		return exitFail
	}
	fmt.Fprintf(e.stdout, "OK commit %s · %s · pushed %s\n", sha, line, br)
	return exitOK
}

// coordRoot is the root whose inventory holds this session's unit line:
// TACO_ROOT when it coordinates the unit this command runs for (unitCoord),
// else root. So a child-only unit and a worktree unit are checked as a
// parent unit is, and a unit that drives another project reads that one.
func coordRoot(e *env, root string, sid ...string) string {
	return unitCoord(e, root, sid...)
}

// sessionUnit is the unit whose line holds this session's pane
// (HERDR_PANE_ID) under a doc= header: its subject "<PREFIX> <unit>: ", its
// line and its block (nil when the doc has none); "" otherwise. In the
// unit's root and the doc's checkout the prefix is the run's; in another
// child the unit writes, that child's children name, as it stands.
func sessionUnit(e *env, root string) (string, []string, *block) {
	pane := e.getenv("HERDR_PANE_ID")
	co := coordRoot(e, root)
	hd, _ := header(co)
	if pane == "" || hd["doc"] == "" {
		return "", nil, nil
	}
	d, err := readPlan(abs(co, hd["doc"]))
	if err != nil || d.prefix == "" {
		return "", nil, nil
	}
	for _, l := range inventory(co) {
		if f := strings.Fields(l); len(f) == 10 && f[2] == pane && !isReview(f) {
			pre, rr := d.prefix, realPath(root)
			if rr != realPath(co) && rr != realPath(unitDir(co, f[4])) {
				for n, p := range children(readObj(filepath.Join(co, projectJSON)), co) {
					if realPath(p) == rr {
						pre = n
					}
				}
			}
			return pre + " " + f[0] + ": ", f, d.findOr(f[0])
		}
	}
	return "", nil, nil
}

// liveRefusal is why a commit of paths (resolved) cannot land in root's
// checkout now, else "": a live unit there owns its Writes:, so beside it
// only a commit whose every path is a record path its Writes: does not name
// lands; a review is the one session that acts while it runs. No paths (the
// git commit guard's call) is refused beside any live unit.
func liveRefusal(e *env, root string, paths []string) string {
	pane := e.getenv("HERDR_PANE_ID")
	co := coordRoot(e, root)
	for _, u := range unitLines(co) {
		mine := u[2] == pane || isReview(u) && u[3] == e.getenv("CLAUDE_CODE_SESSION_ID") // its pane is - until its start is done
		if realPath(unitDir(co, u[4])) != realPath(root) || mine || agentStatus(e, u[1]) == "gone" {
			continue
		}
		if isReview(u) {
			return fmt.Sprintf("%s in pane %s is reviewing this run: until its hand-off it is the one session that acts here", u[1], u[2])
		}
		why := fmt.Sprintf("unit %s is live in %s: its exit wants its commit last; taco exit %s --end first, or leave the line for its record", u[0], u[4], u[0])
		var b *block
		if hd, _ := header(co); hd["doc"] != "" {
			if d, err := readPlan(abs(co, hd["doc"])); err == nil {
				b = d.findOr(u[0])
			}
		}
		if len(paths) == 0 || b == nil {
			return why
		}
		for _, p := range paths {
			if !recordPath(e, root, p) {
				return why + " (beside it only a record path its Writes: does not name commits)"
			}
			if covers(b.paths, p) {
				return fmt.Sprintf("unit %s is live in %s and its Writes: names %s: taco record --note \"<text>\" lands a step-log line beside it; any other edit of it waits for the unit's exit", u[0], u[4], rel(root, p))
			}
		}
	}
	return ""
}

// recordPath is whether p (resolved) is one of the record paths the
// executive commits beside a live unit: the header's doc and its records
// file, work/ledger.md and its records file, the build order, and a file
// under work/scratch/asks/.
func recordPath(e *env, root, p string) bool {
	co := coordRoot(e, root)
	for _, x := range recordFiles(co) {
		if p == realPath(abs(co, x)) {
			return true
		}
	}
	return strings.HasPrefix(p, realPath(filepath.Join(co, "work", "scratch", "asks"))+string(filepath.Separator))
}

// recordFiles is the record paths that are files, relative to the
// coordinating root co: the header's doc and its records file, the ledger and
// its records file, the build order.
func recordFiles(co string) []string {
	hd, _ := header(co)
	rs := []string{"work/ledger.md", recordsFile("work/ledger.md")}
	if hd["doc"] != "" {
		rs = append(rs, filepath.Clean(hd["doc"]), recordsFile(filepath.Clean(hd["doc"])))
	}
	if bo, _ := readObj(filepath.Join(co, projectJSON))["build_order"].(string); bo != "" {
		rs = append(rs, bo)
	}
	return rs
}

// recordsIn is the first records file p is or holds (a folder's files on
// disk or tracked), relative to checkout r, "" if none.
func recordsIn(r, p string) string {
	if strings.HasSuffix(p, ".records.jsonl") {
		return rel(r, p)
	}
	for _, f := range lines(gitOut(r, "ls-files", "-co", "--exclude-standard", "--", p)) {
		if strings.HasSuffix(f, ".records.jsonl") {
			return f
		}
	}
	return ""
}

// gitLocked runs git args, again while the failure is a held lock (an
// index.lock or a ref's), at most recordTries times recordPause apart: git
// fails at once on a lock, and a record's writer holds one only briefly.
func gitLocked(args ...string) error {
	var out []byte
	var err error
	for try := 0; try < recordTries; try++ {
		if try > 0 {
			time.Sleep(recordPause)
		}
		if out, err = exec.Command("git", args...).CombinedOutput(); err == nil || !strings.Contains(string(out), ".lock") {
			break
		}
	}
	if err != nil {
		return errors.New(strings.Join(strings.Fields(string(out)), " "))
	}
	return nil
}

// commitFromHead commits paths (relative to cwd) in checkout r as a record's
// writer does, for a unit whose Writes: names record paths named (relative to
// r): HEAD read once as h, the record commits since the file's last other
// commit restored onto the disk up to h, the paths added to a temporary
// index read from h, the commit made by commit-tree on h and landed only
// while the branch is still at h, then the main index entries set to it.
// So a record landing meanwhile is restored and kept, never reverted by a
// commit on the new HEAD from a stale disk. A moved ref or a held lock
// starts again. It returns the commit, "" when the paths change nothing.
func commitFromHead(r string, named, paths []string, cwd, msg string) (string, error) {
	br, gd := gitOut(r, "symbolic-ref", "-q", "HEAD"), gitOut(r, "rev-parse", "--absolute-git-dir")
	if br == "" || gd == "" {
		return "", errors.New("HEAD is on no branch")
	}
	stage := func(g gitIdx) error {
		for _, p := range paths {
			args := []string{"rm", "-r", "-q", "--cached", "--ignore-unmatch", "--", abs(cwd, p)}
			if _, err := os.Lstat(abs(cwd, p)); err == nil {
				args = []string{"add", "-A", "--", abs(cwd, p)}
			}
			if _, err := g("", args...); err != nil {
				return err
			}
		}
		return nil
	}
	why := ""
	for try := 0; try < recordTries; try++ {
		if try > 0 {
			time.Sleep(recordPause)
		}
		h := gitOut(r, "rev-parse", "HEAD")
		var err error
		for _, p := range named {
			if err = restore(r, h, p); err != nil {
				break
			}
		}
		c := ""
		if err == nil {
			c, err = commitTree(r, gd, h, msg, stage)
		}
		if err == nil {
			if gitOut(r, "rev-parse", c+"^{tree}") == gitOut(r, "rev-parse", h+"^{tree}") {
				return "", nil
			}
			recordHook("update-ref")
			out, uerr := exec.Command("git", "-C", r, "update-ref", br, c, h).CombinedOutput()
			if uerr == nil {
				ra := []string{"-C", r, "reset", "-q", "--"}
				for _, p := range paths {
					ra = append(ra, abs(cwd, p))
				}
				if err := gitLocked(ra...); err != nil {
					return c, fmt.Errorf("committed %s; the index: %s", shortSha(r, c), err)
				}
				return c, nil
			}
			err = errors.New(strings.Join(strings.Fields(string(out)), " "))
		}
		why = err.Error()
	}
	return "", fmt.Errorf("%s (%d tries)", why, recordTries)
}
