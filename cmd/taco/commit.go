package main

// taco commit (coord-design §4, D14): the unit's closing call. It commits the
// named paths, boards that commit, and pushes only a green one.

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	// In a unit's session (its pane on a line under a doc= header), the
	// subject is exit's: <PREFIX> <unit>: … (exit 2, nothing done).
	for _, p := range paths { // G.5: the review architect's are the doc and the ledger
		if r := reviewRefusal(e, projectRoot(e, false), "", realpathM(abs(e.cwd, p)), true); r != "" {
			return bad(r)
		}
	}
	want := ""
	if root := projectRoot(e, false); root != "" {
		// F50: a live unit in this checkout wants its commit last; only its
		// own pane commits beside it (exit 2, nothing done).
		if r := liveRefusal(e, root); r != "" {
			return bad(r)
		}
		if want = unitSubject(e, root); want != "" && !strings.HasPrefix(msgs[0], want) {
			return bad(fmt.Sprintf("subject %q is not \"%s…\"", msgs[0], want))
		}
	}
	// F34 (the developer's call): a record commit, every path under work/,
	// boards with the fast stages; not in a unit's session, whose end check
	// needs a full run on its tree.
	fast := want == ""
	for _, p := range paths {
		rp, err := filepath.Rel(r, abs(e.cwd, p))
		fast = fast && err == nil && (rp == "work" || strings.HasPrefix(rp, "work"+string(filepath.Separator)))
	}
	// Paths with nothing to commit: HEAD is the commit to board and push (a
	// unit the end check sent back for an unpushed or unboarded commit).
	if st, err := exec.Command("git", append([]string{"-C", e.cwd, "status", "--porcelain", "--"}, paths...)...).Output(); err != nil || len(st) > 0 {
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
			if out, err := exec.Command("git", add...).CombinedOutput(); err != nil {
				fmt.Fprintf(e.stdout, "FAIL add: %s\n", strings.Join(strings.Fields(string(out)), " "))
				return exitFail
			}
		}
		ca := []string{"-C", e.cwd, "commit", "-q"}
		for _, m := range msgs {
			ca = append(ca, "-m", m)
		}
		if out, err := exec.Command("git", append(append(ca, "--"), paths...)...).CombinedOutput(); err != nil {
			fmt.Fprintf(e.stdout, "FAIL commit: %s\n", strings.Join(strings.Fields(string(out)), " "))
			return exitFail
		}
	} else if s := gitOut(r, "log", "-1", "--format=%s"); s != msgs[0] {
		return bad(fmt.Sprintf("nothing to commit in the paths, and HEAD is %q, not %q", s, msgs[0]))
	}
	sha := gitOut(r, "rev-parse", "--short", "HEAD")
	// The board on that commit: a green full run on the tree as it stands
	// (exit's key, F70), else one now.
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
			// F29: verify's FAIL rows and excerpts, which name the test and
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
	if _, err := git(r, "remote", "get-url", "origin"); err != nil { // a new solo project has none yet (onboard A5)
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
// TACO_ROOT, which spawn names in a unit's environment, when it holds an
// inventory, else root. So a child-only unit (F31) and a worktree unit are
// checked as a parent unit is (F87).
func coordRoot(e *env, root string) string {
	if c := e.getenv("TACO_ROOT"); filepath.IsAbs(c) && exists(filepath.Join(c, "work", "scratch", "executive.md")) {
		return realpathM(c)
	}
	return root
}

// unitSubject is "<PREFIX> <unit>: " for the unit whose line holds this
// session's pane (HERDR_PANE_ID) under a doc= header, "" otherwise.
func unitSubject(e *env, root string) string {
	pane := e.getenv("HERDR_PANE_ID")
	root = coordRoot(e, root)
	hd, _ := header(root)
	if pane == "" || hd["doc"] == "" {
		return ""
	}
	d, err := readPlan(abs(root, hd["doc"]))
	if err != nil || d.prefix == "" {
		return ""
	}
	for _, l := range inventory(root) {
		if f := strings.Fields(l); len(f) == 10 && f[2] == pane && !isReview(f) {
			return d.prefix + " " + f[0] + ": "
		}
	}
	return ""
}

// liveRefusal is why no commit lands in root's checkout now, else "" (F50):
// a live unit there wants its commit last, and only its own pane commits
// beside it. taco commit and the git commit guard (F61) both read it.
func liveRefusal(e *env, root string) string {
	pane := e.getenv("HERDR_PANE_ID")
	for _, u := range unitLines(coordRoot(e, root)) {
		mine := u[2] == pane || isReview(u) && u[3] == e.getenv("CLAUDE_CODE_SESSION_ID") // its pane is - until its start is done
		if u[4] == filepath.Base(root) && !mine && agentStatus(e, u[1]) != "gone" {
			if isReview(u) {
				return fmt.Sprintf("%s in pane %s is reviewing this run: until its hand-off it is the one session that acts here", u[1], u[2])
			}
			return fmt.Sprintf("unit %s is live in %s: its exit wants its commit last; taco exit %s --end first, or leave the line for its record", u[0], u[4], u[0])
		}
	}
	return ""
}
