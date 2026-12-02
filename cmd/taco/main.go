// Command taco is the TACO CLI (REFERENCE.md). This file holds what every
// command shares: the dispatch to the pinned version, the root finder, the
// reporter, the exit codes and the per-command flag parsing.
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
	"runtime/debug"
	"slices"
	"strings"
	"time"
)

// rev is the taco-cli commit this binary was built from, set by
// `taco install` through -ldflags; else the release tag Go stamped into the
// build (a `go install …@<tag>`, or a build at a clean tagged checkout); else
// "dev", which pins nothing.
var rev = "dev"

// modulePath is this binary's module, which `taco install <tag>` installs.
var modulePath string

func init() {
	bi, ok := debug.ReadBuildInfo()
	if ok {
		modulePath = bi.Main.Path
	}
	rev = revFrom(rev, bi)
}

// revFrom is the rev from -ldflags, else build info's Main.Version when it is
// a release or pre-release tag, else "dev".
func revFrom(ldflags string, bi *debug.BuildInfo) string {
	if ldflags != "dev" {
		return ldflags
	}
	if bi != nil && isTag(bi.Main.Version) {
		return bi.Main.Version
	}
	return "dev"
}

var (
	semverTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*)?$`)
	pseudo    = regexp.MustCompile(`[-.][0-9]{14}-[0-9a-f]{12}$`)
)

// isTag reports a release or pre-release semver tag: no build metadata (so
// no +dirty) and not a pseudo-version.
func isTag(s string) bool {
	return semverTag.MatchString(s) && !pseudo.MatchString(s)
}

// Exit codes (REFERENCE.md Output).
const (
	exitOK         = 0  // done or green
	exitFail       = 1  // findings, red or refused
	exitUsage      = 2  // usage, nothing done
	exitIncomplete = 3  // incomplete; the last line names the fix
	exitLocked     = 75 // the board lock is held
)

// env is the process environment a command reads, so tests can supply it.
type env struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	cwd            string
	getenv         func(string) string
}

type command struct {
	usage string // first line of --help and of the bare `taco` list
	run   func(e *env, args []string) int
	// pinless commands move or read pins, so they never dispatch.
	pinless bool
}

var commands map[string]command

func init() {
	commands = map[string]command{
		"check":         {usage: checkUsage, run: cmdCheck},
		"check-install": {usage: "check-install --from <harness>: install a taco checkout's committed HEAD into fresh temporary folders (full, --corpus, lean), board each and rerun init expecting changed=0; exit 0 OK, 1 findings, 2 usage", run: cmdCheckInstall},
		"exit":          {usage: "exit <unit> [--end] [--record] · exit <PREFIX> <unit> <doc> [--root <R>] [--worktree] [--baseline <file>] [--expect <branch>] [--end <agent> <pane>]: a unit's clean-exit checks (fetch, porcelain, branch, level, branches, remotes, subject, scope, board; under a doc= header also review at a review point and the readiness YAML the stop gate saved, yaml=work/scratch/yaml-<unit>.md); exit <unit> reads the agent, pane, root and baseline from its line and the doc and prefix from the header's doc=; prints FAIL <check>: <why> per failed check, outside= (the files beyond the step's Writes:, never a failure), files=, then OK or FAIL exit <unit>; --end, on a clean pass, lands a --worktree unit, ends the session, removes the worktree and its branch, deletes the kickoffs (under a doc= header also the line and the baseline, and sets progress=); --record then runs taco record; exit 0 passed (and ended), 1 a check or a --end step failed, 2 usage", run: cmdExit},
		"commit":        {usage: "commit -m <subject> [-m <body>]... <path>...: stage and commit the paths by name, board that commit (taco verify, unless verify.log holds a green full run on its tree; --fast when every path is under work/, outside a unit's session), push the branch only when green, never a unit/ branch; on red it prints verify's rows and the kept log; in a unit's session a subject not <PREFIX> <unit>: … is refused; prints OK commit <sha> · <board line> · pushed <branch>, or FAIL board: <line> (committed, not pushed); exit 0 · 1 · 2 usage or refused (nothing done)", run: cmdCommit},
		"record":        {usage: "record <unit> [--evidence <ids>] [--log <text>] [--outside <paths>]: under a doc= header with no unit live in this cwd, tick the unit with ids only (from work/scratch/yaml-<unit>.md or --evidence), append its done line after the last step-log line, set base= at a review point, rewrite a finished phase's Refresh: to Refreshed: <date>, commit the doc by name and push, set progress=, add one to cleared= and set due= when a review is due; the ledger is not touched; prints OK record <unit> commit=<sha> next=<unit|none>; exit 0 · 1 a commit or push failed · 2 usage or refused (nothing done)", run: cmdRecord},
		"init":          {usage: "init <folder> [--from <checkout>] [--corpus] [--prefix <p>] [--profile full|lean] [--edit-user] [--parent <dir>]: require herdr 0.9.1 or later (inside herdr, a server on the client's version) before any write; install the payload this binary embeds, or a checkout's committed HEAD with --from; with --parent, also make or rerun <dir> as the folder's sibling parent with the corpus, listing the folder in its children, and give the folder a string corpus naming it; a rerun keeps the pin: on an install whose pin is another version it runs that version's build from the store (FAIL, nothing written, when it is not installed; with --parent both must share the pin), and an upgrade is taco update; before any write, refuse a harness file or the CLAUDE.md block that holds an edit not committed, naming each and the command that commits it, and print a WARN for each committed edit or missing listed file it replaces; the manifest records the payload's version and each installed file's git blob id; print the risk line, the trust step and the settings audit, with the user-level lines to paste, or merge those into the user's settings.json with --edit-user; then, on a full first install inside herdr, typed or run by a session (not check-install; not --profile lean), start the onboarding session at <folder> in a new tab by spawn onboard architect, and print the command that starts or resumes it in every case but lean and a done work/scratch/onboard.md (a failed start closes its tab); audit findings and the start never change the exit: 0 done, 1 refused (nothing written), 2 usage, 3 a write failed partway", run: cmdInit, pinless: true},
		"update":        {usage: "update [<folder>] [--from <checkout>] · update [<folder>] --done: upgrade an install to this build's payload (or the checkout's HEAD), merging each harness file you changed three-way with git merge-file, the paths left for the update session listed as pending in the manifest; --done clears them once none holds a conflict marker; exit 0 done, 1 refused (nothing written), 2 usage, 3 a write failed partway", run: cmdUpdate, pinless: true},
		"install":       {usage: "install [<rev>] [--src <checkout>] · install <tag>: build a taco commit into the store; with no <rev>, point ~/.local/bin/taco at HEAD's build; a semver <tag> builds by go install <module>/cmd/taco@<tag>, the one command that uses the network", run: cmdInstall, pinless: true},
		"session":       {usage: "session <role>: print one line of claude flags for executive, architect, smartest, smarter, common, quick or deploy, from project.json's sessions; exit 0 printed, 1 no valid entry, 2 usage", run: cmdSession},
		"end":           {usage: "end [--scope <prefix>-<run> | --child <key>] <agent> <pane>: /exit, the wait, the pane close, on a session in this checkout's scope; presses no key at a dialog; exit 0 ended, 1 a step failed or out of scope, 2 usage (nothing sent)", run: cmdEnd},
		"spawn":         {usage: "spawn <unit> [<tier>] [--note <file>] [--cwd <root>] [--worktree] [--add-dir <dir>]... [--resume <sid> | --sid <sid>]: start one unit session under herdr (tier from the block's Tier:, kickoff rendered from the header's doc= unless the file exists, lean start, its own line under a doc= header; FAIL precondition exit 2 when the checkout is off a branch or not level)\ntaco spawn refresh architect <doc> (taco wait's, when a review is due; beside an open review, its one restart) · refresh executive <doc> (the review's hand-off) · kick-off executive <doc> [--sid <sid>] · chain architect <run> --sid <sid> · restart architect|executive --cwd <loop root> --workspace <ws> --resume <sid> · onboard architect · first architect · update architect: a hand start (ends.md §1, §4; loops.md §8; onboard: the onboarding session, prompted /onboard, refused once work/scratch/onboard.md holds a done line; first: the architect with no first prompt; update: taco update's session, prompted /update, refused once the manifest has nothing pending and work/scratch/update.md holds a done line; none of the three needs an executive header or a commit); prints OK spawn <name> pane= sid= repo= started= tier= (a unit adds kickoff= baseline=); presses no key but the folder-trust row in its own root and, when herdr reports its own first prompt stalled, Enter while that is still typed and the pane is at no dialog (15 s at most); exit 0 started, 1 a step failed or refused, 2 usage (nothing created)", run: cmdSpawn},
		"tools":         {usage: "tools: one line per MCP server and plugin Claude Code has here, on the account a new session starts on, the name a Tools: line takes · its kind (connector, user, local, project, plugin) · ready, or why not; what a session that declares it loads; no config is printed; exit 0 listed, 1 Claude Code did not answer, 2 usage", run: cmdTools},
		"stop":          {usage: "stop needs-human <reason>: a credential, paid call, money value or decision only the developer holds\ntaco stop unresolved-context <query>: a fact the look-up route could not resolve; either writes work/scratch/.stop-reason, bound to this tree, and prints the STOP: line; not a way out of a red board; exit 0 declared, 1 not written, 2 usage", run: cmdStop},
		"start-loop":    {usage: "start-loop <run> <conductor> [--child <name>]... · start-loop --paths <run> [--child <name>]...: start a build-order run's parallel loop from main (a planned row set running with its change-log line, committed and pushed; worktrees on run/<run>, a tab, the architect, the pointer prompt; the loop line); prints OK row <run> running commit=<sha> when it set the row, then OK start-loop <run> ws= dir= architect= sid= children=, or FAIL <step>: <why> (left: …; run taco teardown …); exit 0 started, 1 a step failed, 2 refused or usage (nothing made)", run: cmdStartLoop},
		"teardown":      {usage: "teardown <run> [--undo [--child <name>]...]: remove a loop (every checkout clean, each pull request MERGED unless --undo, sessions ended, worktrees, run directory and branches removed, its loop line deleted); prints OK teardown <run> or FAIL <step>: <why>; exit 0 removed, 1 a step failed, 2 usage or refused (nothing done)", run: cmdTeardown},
		"kickoff":       {usage: "kickoff <unit> [<doc>] [--cwd <root>] [--worktree] · kickoff --check [<doc>]: print a unit's kickoff from its doc block (doc default the header's doc=), or check the doc's Commit prefix: line, blocks, headings, step log and ids, and every unticked block (Writes:, Done:, Tier:, session name, backticked paths, review-point marks, Refresh: phases), one FAIL <unit> <check>: <why> per miss, and a WARN per declared MCP server or plugin that is not ready (taco tools); exit 0 printed or OK, 1 a FAIL, 2 usage", run: cmdKickoff},
		"next":          {usage: "next [<doc>] · next --run: NEXT <unit> tier=<t> [cwd=<child root>], CLOSEOUT, HUMAN or GROUP for what may start in the doc (default the header's doc=; one live unit per repo, a unit whose Writes: lie only in a child in that child), WAIT <unit>: <why> for the rest; --run: START <run> loop|serial or WAIT <run>: <why> from the build order's Runs by header name, reading after, status, the brief (none is WAIT) and go:; exit 0 something startable, 1 nothing, 2 usage", run: cmdNext},
		"wait":          {usage: "wait [<doc>] [--timeout <s>] · wait --refresh (ask for a review and refresh, and return): drive the header's doc (<doc> fills a header that names none) until something needs a session: from a session whose sid the header does not hold (an executive the developer started), first make the header its own, or write one (OK claim); settle its own lines; per live unit, from its taco log at its cursor, clear a plain GREEN by exit --end --record, else exit on EXIT, VERDICT, IDLE, PLAN, DIALOG (after 60 s, or a pane herdr reads blocked 60 s with nothing logged), RESUMED (after a usage limit's reset; the hold stops spawns alone, as a merge hold (taco hold) stops spawns and loop starts), GONE or STUCK; spawn what next calls startable (a child-only unit in its child; a record refused beside a live unit is retried); CLOSEOUT, HUMAN and GROUP once while a unit or loop line stands, else at once; per loop line, ASK, READY (with git merge-tree's verdict per repo), MERGED, GONE, BLOCKED and ALLWAIT, each once by the line's <seen>; with no unit live, start-loop for a startable row while fewer than three loops run; when a review is due (refresh_units cleared units, a Refresh: phase's end, or asked) and a unit is left to spawn (or a loop line stands, or a conductor's ledger has a planned row), at zero unit lines, start the review architect by spawn refresh architect and print REFRESH once, then watch that session alone (GONE, IDLE, DIALOG, STUCK, each with the restart or the fresh executive as its act) until its hand-off, then the new executive until its first wait (OK refreshed); a pass that fires nothing prints again the first standing event whose state still holds; prints OK lines for what it did, then the event, ending with its act, and its text; TIMEOUT names the re-arm, or STALL when nothing progressed in no_progress_hours (a stop with nothing live, else the re-arm); KILLED on SIGTERM, SIGINT or SIGHUP; exit 0 an event, 1 TIMEOUT (default 3300 s), STALL, KILLED or ERROR <what>: <msg>, 2 usage or nothing to drive", run: cmdWait},
		"hold":          {usage: "hold <project> [--release] [--timeout <s>]: a conductor's merge unit's hold on the spawns of a child that runs its own TACO run: with no other session's hold, write hold lines under executive.lock, one per repo its rows can write (it and each of its children), which every build of taco, an old pin's too, reads as a live unit: next WAITs every unit row there, and they raise no event; then wait until the child's own wait has cleared every unit line, its records have landed, next names no row its executive acts on, and the checkout is clean and level, all standing 2 min; a detached hold --watch, started with the lines, releases them gone stale; while it stands that project's wait spawns nothing and starts no loop, and a new unit line is refused; a hold whose pane is gone or holds no agent, or 2h old, is released by the next wait, spawn, hold or watch; --release drops this session's own; prints OK hold …, WAIT hold <project>: <why> while waiting, or FAIL hold: <why>; exit 0 held or released, 1 timed out (default 6600 s) or another's, 2 usage", run: cmdHold},
		"status":        {usage: "status: the inventory header, cleared=<n>/<refresh_units>, each unit with its age and last event (STUCK, GONE), the loop lines and taco next's lines; exit 0 nothing to act on, 1 something, 2 no inventory", run: cmdStatus},
		"hook":          {usage: hookUsage, run: cmdHook},
		"verify":        {usage: verifyUsage, run: cmdVerify},
		"version":       {usage: "version: print this binary's rev or tag and the pin of the project it runs in", run: cmdVersion, pinless: true},
		"corpus":        {usage: "corpus [--check | --refresh-mirrors [<span-id>...] | --retire <old>=<new>...]: regenerate docs/spec-lock.json from the files docs/toc.md lists, resolve every citation and run the form gates (docspec.gates); exit 0 OK, 1 findings or a stale lock under --check, 2 usage", run: cmdCorpus},
		"describe":      {usage: "describe --route <doc-key|file> | --span <id> | --ask <query> | --gaps [<file|dir>]: answer one corpus look-up from the lock; exit 0 resolved, 1 --ask found nothing, 2 usage or no such document or span", run: cmdDescribe},
	}
}

// order is the list `taco` alone prints.
var order = []string{"check", "check-install", "commit", "corpus", "describe", "end", "exit", "hold", "hook", "init", "install", "kickoff", "next", "record", "session", "spawn", "start-loop", "status", "stop", "teardown", "tools", "update", "verify", "version", "wait"}

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "taco: %v\n", err)
		os.Exit(exitUsage)
	}
	os.Exit(run(&env{os.Stdin, os.Stdout, os.Stderr, cwd, os.Getenv}, os.Args[1:]))
}

func run(e *env, args []string) int {
	name := ""
	if len(args) > 0 {
		name = args[0]
	}
	c, known := commands[name]
	if !(known && c.pinless) {
		if code, done := dispatch(e, name, args); done {
			return code
		}
	}
	if name == "" || name == "-h" || name == "--help" {
		for _, n := range order {
			fmt.Fprintln(e.stdout, wrap("taco "+commands[n].usage))
		}
		return exitOK
	}
	if !known {
		n := nearest(name)
		return badUsage(e, n, name, "unknown command; did you mean "+n+"?")
	}
	if name == "hook" {
		return c.run(e, args[1:]) // its records are the hook log's own
	}
	return logCmd(e, name, args[1:], c.run)
}

// logCmd runs one command and appends its `cmd` record (logging design §5,
// §7): the command, exit, run time, and the counts stdout leaves out. Only
// the process that runs the command calls it, after dispatch, so a handed-off
// call logs once.
// --help and a usage error write nothing (the script contract), so neither
// logs.
func logCmd(e *env, name string, args []string, f func(*env, []string) int) int {
	start := time.Now()
	lc := &lineCounter{w: e.stdout}
	ce := *e
	ce.stdout = lc
	code := f(&ce, args)
	if code == exitUsage || slices.ContainsFunc(args, func(a string) bool { return a == "-h" || a == "-help" || a == "--help" }) {
		return code
	}
	root := projectRoot(e, false)
	if root == "" {
		root = e.cwd
	}
	sid := e.getenv("CLAUDE_CODE_SESSION_ID")
	if sid == "" {
		sid = "cli"
	}
	findings := lc.lines
	if findings > 0 {
		findings-- // the OK|FAIL line
	}
	r := map[string]any{"kind": "cmd", "sid": sid, "root": root, "text": clip(name), "exit": code,
		"ms": float64(time.Since(start).Microseconds()) / 1000, "n": map[string]int{"findings": findings, "stdout_lines": lc.lines}}
	appendRecord(logPath(e, root, sid), r)
	return code
}

// lineCounter counts the lines written through it.
type lineCounter struct {
	w     io.Writer
	lines int
}

func (l *lineCounter) Write(p []byte) (int, error) {
	l.lines += bytes.Count(p, []byte("\n"))
	return l.w.Write(p)
}

// dispatch runs the project's pinned version when it is not this one (D11,
// REFERENCE.md Pin). done is false when this binary should run the command itself.
func dispatch(e *env, name string, args []string) (code int, done bool) {
	return dispatchAt(e, projectRoot(e, name == "hook"), name, args)
}

// dispatchAt is dispatch for the project at root; init's rerun calls it with
// its target as the root (custom D2).
func dispatchAt(e *env, root, name string, args []string) (code int, done bool) {
	hook := name == "hook"
	if root == "" {
		return 0, false
	}
	pin, err := readPin(root)
	if err != nil || pin == "" || pin == rev {
		// A project.json that does not decode is `taco check`'s finding.
		return 0, false
	}
	bin := filepath.Join(storeDir(e), pin, "taco")
	if !validRev(pin) {
		if hook {
			return 0, false
		}
		fmt.Fprintf(e.stdout, "FAIL taco pin %q in %s is not a 12-digit rev or a semver tag: fix it, then taco install <rev or tag>\n", pin, filepath.Join(root, projectJSON))
		return exitIncomplete, true
	}
	if _, err := os.Stat(bin); err != nil {
		if hook {
			// A guard still guards, and Bash stays usable to run the fix.
			return 0, false
		}
		fmt.Fprintf(e.stdout, "FAIL taco %s is pinned and not installed: taco install %s\n", pin, pin)
		return exitIncomplete, true
	}
	if self, err := os.Executable(); err == nil && sameFile(self, bin) {
		return 0, false // the store's build carries another rev: never loop
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = e.cwd, e.stdin, e.stdout, e.stderr
	if hook {
		// A pinned build that will not start (torn, empty) runs the hook in
		// this binary, as a missing one does, so no guard fails closed (F94).
		in, _ := io.ReadAll(e.stdin)
		e.stdin, cmd.Stdin = bytes.NewReader(in), bytes.NewReader(in)
		if err := cmd.Start(); err != nil {
			return 0, false
		}
		var ee *exec.ExitError
		if err := cmd.Wait(); errors.As(err, &ee) && ee.ExitCode() < 0 {
			return 0, false // killed as it loaded
		}
		return cmd.ProcessState.ExitCode(), true
	}
	err = cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return exitOK, true
	case errors.As(err, &ee) && ee.ExitCode() >= 0:
		return ee.ExitCode(), true
	default:
		fmt.Fprintf(e.stderr, "taco: run pinned %s: %v\n", bin, err)
		return exitFail, true
	}
}

func sameFile(a, b string) bool {
	sa, errA := os.Stat(a)
	sb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(sa, sb)
}

// --- the root and the pin (E78a) --------------------------------------------

const projectJSON = ".claude/project.json"

var hexRev = regexp.MustCompile(`^[0-9a-f]{12}$`)

// validRev reports a pin a store folder may be named by: a 12-digit rev or a
// semver tag (D5).
func validRev(p string) bool {
	return hexRev.MatchString(p) || isTag(p)
}

// projectRoot is the project a call belongs to (D11): a hook's is
// CLAUDE_PROJECT_DIR, else the walk; a command's is the nearest parent folder
// of its cwd holding .claude/project.json. "" outside any project.
func projectRoot(e *env, hook bool) string {
	if d := e.getenv("CLAUDE_PROJECT_DIR"); hook && d != "" {
		return d
	}
	for d := e.cwd; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, projectJSON)); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

// readPin returns project.json's "taco" key, "" when there is none.
func readPin(root string) (string, error) {
	b, err := os.ReadFile(filepath.Join(root, projectJSON))
	if err != nil {
		return "", err
	}
	var pj struct {
		Taco string `json:"taco"`
	}
	if err := json.Unmarshal(b, &pj); err != nil {
		return "", err
	}
	return pj.Taco, nil
}

// storeDir is where each installed version lives (REFERENCE.md Install).
func storeDir(e *env) string {
	if d := e.getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "taco")
	}
	return filepath.Join(e.getenv("HOME"), ".local", "share", "taco")
}

// rel prints path from root where it lies under it (E78c).
func rel(root, path string) string {
	if r, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return path
}

// --- the reporter (E78b) -----------------------------------------------------

const maxFindings = 60

// report collects findings and prints them in the output contract: one
// `path:line: message` line each, at most 60 and then a count of the rest,
// then the last line.
type report struct {
	name     string
	findings []string
}

func (r *report) fail(where, message string) {
	if where != "" {
		message = where + ": " + message
	}
	r.findings = append(r.findings, message)
}

func (r *report) done(w io.Writer, okDetail string) int {
	if len(r.findings) == 0 {
		fmt.Fprintln(w, strings.TrimSpace("OK "+r.name+" "+okDetail))
		return exitOK
	}
	for i, f := range r.findings {
		if i == maxFindings {
			fmt.Fprintf(w, "%d more\n", len(r.findings)-maxFindings)
			break
		}
		fmt.Fprintln(w, f)
	}
	fmt.Fprintf(w, "FAIL %s: %d findings\n", r.name, len(r.findings))
	return exitFail
}

// --- flags per command (E78d) ------------------------------------------------

// parse reads one command's flags with the standard flag package, letting
// flags and positionals interleave. It returns the positionals and, when the
// command must stop (help or a usage error), the exit code.
func parse(e *env, name string, fs *flag.FlagSet, args []string, minPos, maxPos int) ([]string, int, bool) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Fprintln(e.stdout, wrap("usage: taco "+commands[name].usage))
				var d strings.Builder
				fs.SetOutput(&d)
				fs.PrintDefaults()
				for _, l := range lines(d.String()) {
					fmt.Fprintln(e.stdout, wrap(strings.Replace(l, "    \t", "      ", 1)))
				}
				return nil, exitOK, true
			}
			return nil, badUsage(e, name, name, err.Error()), true
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(pos) < minPos || len(pos) > maxPos {
		return nil, badUsage(e, name, name, fmt.Sprintf("takes %d to %d arguments, got %d", minPos, maxPos, len(pos))), true
	}
	return pos, 0, false
}

func usage(e *env, name, message string) int {
	fmt.Fprintf(e.stderr, "taco %s: %s\n", name, message)
	return exitUsage
}

// badUsage is usage, then cmd's usage (F39), whose lines never start with
// `taco `: wait collects a refusal's `taco ` lines into EXIT and ERROR.
func badUsage(e *env, cmd, name, message string) int {
	usage(e, name, message)
	fmt.Fprintln(e.stderr, wrap("usage: taco "+commands[cmd].usage+" (taco "+cmd+" --help: its flags)"))
	return exitUsage
}

// wrap breaks each line of s at 80 columns, indenting what follows a break
// by six spaces and each later line of s by four.
func wrap(s string) string {
	var out []string
	for i, para := range strings.Split(s, "\n") {
		cur, ind := "", ""
		if i > 0 {
			cur = "    "
		}
		if strings.HasPrefix(para, "  ") {
			ind = "      "
		}
		for _, w := range strings.Fields(para) {
			switch {
			case strings.TrimSpace(cur) == "":
				cur += strings.Repeat(" ", len(para)-len(strings.TrimLeft(para, " "))) + w
			case len(cur)+1+len(w) > 80:
				out = append(out, cur)
				cur = "      " + ind + w
			default:
				cur += " " + w
			}
		}
		out = append(out, cur)
	}
	return strings.Join(out, "\n")
}

// nearest is the command name closest to name by edit distance.
func nearest(name string) string {
	best, bd := order[0], 1<<30
	for _, n := range order {
		if d := editDistance(name, n); d < bd {
			best, bd = n, d
		}
	}
	return best
}

// editDistance is the Levenshtein distance, an adjacent swap counting one.
func editDistance(a, b string) int {
	d := make([][]int, len(a)+1)
	for i := range d {
		d[i] = make([]int, len(b)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+c)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(a)][len(b)]
}
