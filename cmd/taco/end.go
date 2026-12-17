package main

// taco end (REFERENCE.md Run): the pane close and the check that the session
// is gone, only on a session in scope, typing nothing into it.

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	iofs "io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var (
	agentName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	paneID    = regexp.MustCompile(`^[A-Za-z0-9:_-]+$`)
	runName   = regexp.MustCompile(`^[a-z0-9]{1,8}$`)
)

func cmdEnd(e *env, args []string) int { return endSession(e, args, false) }

// endSession is taco end; keepLine: the caller, an exit, owns the unit line.
func endSession(e *env, args []string, keepLine bool) int {
	fs := flag.NewFlagSet("end", flag.ContinueOnError)
	scope := fs.String("scope", "", "`<prefix>-<run>`: a loop's session, from main (the conductor's teardown)")
	child := fs.String("child", "", "`<key>`: a coordinated child's idle session, from main")
	pos, code, stop := parse(e, "end", fs, args, 2, 2)
	if stop {
		return code
	}
	name, pane := pos[0], pos[1]
	bad := func(m string) int { return usage(e, "end", m) }
	if *scope != "" && *child != "" {
		return bad("--scope and --child exclude each other")
	}
	root := projectRoot(e, false)
	if root == "" {
		return bad("no " + projectJSON + " above " + e.cwd)
	}
	var pj struct {
		Prefix   string            `json:"prefix"`
		Children map[string]string `json:"children"`
	}
	if b, err := os.ReadFile(filepath.Join(root, projectJSON)); err != nil || json.Unmarshal(b, &pj) != nil || pj.Prefix == "" {
		return bad("no prefix in " + projectJSON)
	}
	branch := branchOf(root)
	if branch == "" {
		return bad(root + " is not a Git checkout")
	}
	ws := e.getenv("HERDR_WORKSPACE_ID")
	if ws == "" {
		return bad("HERDR_WORKSPACE_ID is empty: end from inside herdr")
	}
	prefix, croot := pj.Prefix, ""
	switch {
	case *scope != "":
		if branch != "main" {
			return bad("--scope is the conductor's, on main; this checkout is on " + branch)
		}
		run, ok := strings.CutPrefix(*scope, pj.Prefix+"-")
		if !ok || !runName.MatchString(run) {
			return bad(fmt.Sprintf("--scope %q is not %s-<run>", *scope, pj.Prefix))
		}
		if ws = loopWorkspace(root, run); ws == "" {
			return bad(fmt.Sprintf("--scope %s: no `loop %s` line in work/scratch/executive.md", *scope, run))
		}
		prefix = *scope
	case *child != "":
		if branch != "main" {
			return bad("--child is the conductor's, on main; this checkout is on " + branch)
		}
		p := pj.Children[*child]
		if p == "" {
			return bad(fmt.Sprintf("--child %q is not a children key of %s", *child, projectJSON))
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		var err error
		if croot, err = filepath.EvalSymlinks(p); err != nil {
			return bad(fmt.Sprintf("--child %s: no checkout at %s", *child, p))
		}
		prefix = ""
	default:
		if r, ok := strings.CutPrefix(branch, "run/"); ok {
			prefix += "-" + r
		}
		ws = homeWS(e, root, ws) // the header's executive's workspace, not the caller's, so an executive in another tab is still in scope
	}
	// The onboarding keeps the name spawn gave it when the onboarding changes
	// the prefix, so a default-scope <p>-onboard is this checkout's by its cwd
	// (agentGet's agent_foreign refuses another project's).
	onboard := *scope == "" && *child == "" && strings.HasSuffix(name, "-onboard")
	if !agentName.MatchString(name) || (*child == "" && !onboard && !strings.HasPrefix(name, prefix+"-")) {
		return bad(fmt.Sprintf("%q is not a %s- session: outside this checkout's scope", name, prefix))
	}
	if !paneID.MatchString(pane) {
		return bad(fmt.Sprintf("pane %q is not a pane id", pane))
	}
	if _, err := exec.LookPath("herdr"); err != nil {
		return bad("herdr is missing")
	}
	fail := func(step, why string) int {
		fmt.Fprintf(e.stdout, "FAIL %s: %s\n", step, why)
		return exitFail
	}

	raw, err := agentGet(e, name)
	if err != nil {
		return fail("agent-get", name+": "+raw)
	}
	var got struct {
		Result struct {
			Agent struct {
				Workspace string `json:"workspace_id"`
				Pane      string `json:"pane_id"`
				Cwd       string `json:"cwd"`
				Status    string `json:"agent_status"`
			} `json:"agent"`
		} `json:"result"`
	}
	json.Unmarshal([]byte(raw), &got)
	a := got.Result.Agent
	if *child != "" {
		if a.Status != "idle" && a.Status != "done" {
			return fail("idle", fmt.Sprintf("%s reads %q, not idle: only an idle session is ended", name, a.Status))
		}
		cwd, err := filepath.EvalSymlinks(a.Cwd)
		if err != nil || a.Cwd == "" {
			cwd = a.Cwd
		}
		if cwd != croot {
			return fail("scope", fmt.Sprintf("%s's cwd is %s, not %s's root %s", name, cwd, *child, croot))
		}
	} else if a.Workspace != ws {
		return fail("scope", fmt.Sprintf("%s is in workspace %q, not yours (%s)", name, a.Workspace, ws))
	}
	if a.Pane != pane {
		return fail("scope", fmt.Sprintf("%s is on pane %q, not %s: read the state line again", name, a.Pane, pane))
	}

	// End types nothing into the pane, reads no screen and presses no key, so
	// no dialog can stop it or take its keys (a plan dialog's first row
	// approves the plan; a background-work dialog waits for a row). A SIGTERM
	// to the session's own process ends it as a closed terminal does: Claude
	// Code stops its background tasks, runs its SessionEnd hooks and keeps its
	// transcript, which --resume reads. The pane closes once that process has
	// exited, or after the SessionEnd hook's 10 s: a pane closed first killed
	// the hook before it wrote its record in 3 of 4 live ends. The sid and pid
	// are read first: the runtime files go by the session's own sid, whether a
	// line holds it or not (an architect's start has none), and the pid
	// confirms it gone.
	draftWait(e, pane)
	sid, pid := paneSession(e, pane)
	if pid > 0 && syscall.Kill(pid, syscall.SIGTERM) == nil {
		for end := time.Now().Add(10 * time.Second); syscall.Kill(pid, 0) == nil && time.Now().Before(end); {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if raw, err := herdr(e, "pane", "close", pane); err != nil {
		return fail("pane-close", pane+": "+raw)
	}
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		raw, err := herdr(e, "agent", "get", name)
		if err != nil && strings.Contains(raw, "agent_not_found") && (pid == 0 || syscall.Kill(pid, 0) != nil) {
			break
		}
		if time.Now().After(end) {
			return fail("gone", fmt.Sprintf("%s still runs 20 s after its pane %s closed (pid %d)", name, pane, pid))
		}
	}
	dropSettings(e, root, name, sid)
	// a unit ended on purpose leaves no line for the wait to report GONE (an
	// exit drops its own, or keeps an old form's for the coordinator)
	for _, u := range unitLines(root) {
		if !keepLine && u[1] == name && u[0] != reviewID {
			dropUnitLine(root, u[0])
		}
	}
	fmt.Fprintf(e.stdout, "OK end %s pane=%s\n", name, pane)
	return exitOK
}

// draftQuiet is how long a draft in a pane's input box stands unchanged
// before an end goes on past it; draftPoll the read between (vars, so the
// tests wait less). draftSeen keeps each pane's draft and when this process
// saw it change, so a second check of one pane does not restart its clock.
var (
	draftQuiet = 5 * time.Minute
	draftPoll  = 2 * time.Second
	draftSeen  = map[string]struct {
		text string
		at   time.Time
	}{}
)

// inputDraft is the unsent text in Claude's input box on pane's visible
// screen: the `❯` row right under a rule and the rows down to the next rule.
// herdr exposes no input field nor its change time (H.4), so the screen is
// read. "" for no box, an empty one, or its `Try "…"` hint.
func inputDraft(e *env, pane string) string {
	scr, err := herdr(e, "pane", "read", pane, "--source", "visible")
	if err != nil {
		return ""
	}
	ls := strings.Split(scr, "\n")
	for i := len(ls) - 1; i > 0; i-- {
		row, ok := strings.CutPrefix(strings.TrimSpace(ls[i]), "❯")
		if !ok || !strings.HasPrefix(strings.TrimSpace(ls[i-1]), "─") {
			continue
		}
		d := []string{row}
		for _, l := range ls[i+1:] {
			if strings.HasPrefix(strings.TrimSpace(l), "─") {
				break
			}
			d = append(d, l)
		}
		s := strings.TrimSpace(strings.Join(d, "\n"))
		if strings.HasPrefix(s, `Try "`) && strings.HasSuffix(s, `"`) && !strings.Contains(s, "\n") {
			return ""
		}
		return s
	}
	return ""
}

// draftWait holds an act that ends or closes pane while its input box holds
// a draft changed within draftQuiet (H.4: the developer typing in it), and
// says why once. A draft first seen counts as just changed: herdr gives no
// change time. It returns once the box is empty (sent or cleared) or the
// draft has stood unchanged for draftQuiet.
func draftWait(e *env, pane string) {
	told := false
	for {
		d := inputDraft(e, pane)
		if d == "" {
			delete(draftSeen, pane)
			return
		}
		s, ok := draftSeen[pane]
		if !ok || s.text != d {
			s.text, s.at = d, time.Now()
			draftSeen[pane] = s
		}
		if time.Since(s.at) >= draftQuiet {
			return
		}
		if !told {
			fmt.Fprintf(e.stdout, "WAIT draft pane=%s: its input box holds an unsent message changed %s ago; the end waits until it is sent or cleared, or left unchanged %s\n", pane, time.Since(s.at).Round(time.Second), draftQuiet)
			told = true
		}
		time.Sleep(draftPoll)
	}
}

// paneSession is the sid (its --session-id or --resume) and pid of the
// session running in pane, read from herdr's process info: "" and 0 when
// unread.
func paneSession(e *env, pane string) (string, int) {
	raw, _ := herdr(e, "pane", "process-info", "--pane", pane)
	var p struct {
		Result struct {
			Info struct {
				Procs []struct {
					Argv []string `json:"argv"`
					PID  int      `json:"pid"`
				} `json:"foreground_processes"`
			} `json:"process_info"`
		} `json:"result"`
	}
	json.Unmarshal([]byte(raw), &p)
	for _, f := range p.Result.Info.Procs {
		for i, a := range f.Argv {
			if (a == "--session-id" || a == "--resume") && i+1 < len(f.Argv) {
				return f.Argv[i+1], f.PID
			}
		}
	}
	return "", 0
}

// tidyDays is the age past which taco tidy removes a folder: the developer's
// N, systemd's own age for /tmp.
const tidyDays = 10

// dropTmp removes the temp folders (tmpDir, or a full-sid one from before it) of the sessions in
// owners, each mapped to the project root its records and docs are read in
// ("" when no log names one), and prints one line naming what went and what
// was kept and why. A folder goes only when every bound holds, each a check:
// TACO made it (a real folder under sessionTmp named by a session id); no
// process runs with a value in it (env or cwd); with age, nothing in it is
// newer than that; no inventory of the project, its children or its loops
// holds the sid, so a live or paused (held, resumable) session keeps its
// files; no doc under the project's work/ names the session; and with no
// known project, only an empty folder goes. An absent folder is no entry.
func dropTmp(e *env, owners map[string]string, age time.Duration) {
	dir := sessionTmp(e)
	if !filepath.IsAbs(dir) {
		return
	}
	users := tmpUsers(dir)
	recs, docs := map[string]string{}, map[string]string{}
	var gone, kept []string
	young := 0 // kept by age alone: counted, so the list names the others
	for _, sid := range slices.Sorted(maps.Keys(owners)) {
		p := filepath.Join(dir, sid)
		fi, err := os.Lstat(p)
		if err != nil {
			p = tmpDir(e, sid)
			if fi, err = os.Lstat(p); err != nil {
				continue
			}
		}
		why, size := keepTmp(p, sid, owners[sid], fi, age, users, recs, docs)
		if why == "" {
			if err := os.RemoveAll(p); err != nil {
				why = "removal failed: " + err.Error()
			}
		}
		switch {
		case why == "":
			gone = append(gone, fmt.Sprintf("%s (%s)", sid, bytesOf(size)))
		case why == "used within the age":
			young++
		default:
			kept = append(kept, sid+" ("+why+")")
		}
	}
	if len(gone)+len(kept)+young > 0 || age > 0 {
		k := namesOf(kept)
		if young > 0 {
			k += fmt.Sprintf("; %d used within %d days", young, int(age.Hours()/24))
		}
		fmt.Fprintf(e.stdout, "tmp %s: removed %s; kept %s\n", dir, namesOf(gone), k)
	}
}

// keepTmp is why folder p of session sid stays, "" when it may go, and the
// bytes it holds.
func keepTmp(p, sid, root string, fi os.FileInfo, age time.Duration, users map[string]int, recs, docs map[string]string) (string, int64) {
	name := filepath.Base(p)
	if !(sessionID.MatchString(sid) || shortID.MatchString(sid)) || (name != sid && name != sid[:8]) {
		return "not a session's folder", 0
	}
	if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return "not a folder TACO made", 0
	}
	if pid, ok := users[name]; ok {
		return fmt.Sprintf("in use by pid %d", pid), 0
	}
	var size int64
	files, newest := 0, fi.ModTime()
	filepath.WalkDir(p, func(q string, d iofs.DirEntry, err error) error {
		if i, err := os.Lstat(q); err == nil && q != p {
			files++
			if i.Mode().IsRegular() {
				size += i.Size()
			}
			if i.ModTime().After(newest) {
				newest = i.ModTime()
			}
		}
		return nil
	})
	known := root != "" && isDir(root)
	if known {
		if _, ok := recs[root]; !ok {
			recs[root] = inventories(root)
			docs[root] = workDocs(root)
		}
		if strings.Contains(recs[root], sid) {
			return "a record of " + root + " holds its sid", size
		}
		if strings.Contains(docs[root], sid[:8]) {
			return "a doc under " + root + "/work names it", size
		}
	}
	if age > 0 && time.Since(newest) < age {
		return "used within the age", size
	}
	if !known && files > 0 {
		if root == "" {
			return "no log names its project", size
		}
		return "its project " + root + " is gone", size
	}
	return "", size
}

// tmpUsers maps each session folder under dir that a running process has a
// value in (an env value or its cwd) to that process's pid. It reads /proc,
// so it finds none where there is no /proc.
// A session whose env comes from its settings (a hand start by taco
// session's line) shows none of it in its environ, so a process whose argv
// holds a session id (its --session-id or --resume) uses that sid's folder.
func tmpUsers(dir string) map[string]int {
	users := map[string]int{}
	dirs := []string{dir}
	if r, err := filepath.EvalSymlinks(dir); err == nil && r != dir {
		dirs = append(dirs, r) // a cwd is read with its links resolved
	}
	ps, _ := os.ReadDir("/proc")
	for _, d := range ps {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		b, _ := os.ReadFile(filepath.Join("/proc", d.Name(), "environ"))
		vals := strings.Split(string(b), "\x00")
		if c, err := os.Readlink(filepath.Join("/proc", d.Name(), "cwd")); err == nil {
			vals = append(vals, "="+c)
		}
		for _, kv := range vals {
			_, v, _ := strings.Cut(kv, "=")
			for _, dd := range dirs {
				if r, ok := strings.CutPrefix(filepath.Clean(v)+"/", dd+"/"); ok {
					if sid, _, _ := strings.Cut(r, "/"); sid != "" {
						users[sid] = pid
					}
				}
			}
		}
		a, _ := os.ReadFile(filepath.Join("/proc", d.Name(), "cmdline"))
		for _, arg := range strings.Split(string(a), "\x00") {
			if sessionID.MatchString(arg) {
				users[arg], users[arg[:8]] = pid, pid
			}
		}
	}
	return users
}

// inventories is the text of every inventory root knows: its own, its
// children's and its loops' checkouts'.
func inventories(root string) string {
	ps := []string{root}
	for _, c := range children(readObj(filepath.Join(root, projectJSON)), root) {
		ps = append(ps, c)
	}
	for _, l := range loopLines(root) {
		if len(l) > 3 {
			for _, g := range []string{"*", "*/*", "*/*/*"} {
				m, _ := filepath.Glob(filepath.Join(l[3], g))
				ps = append(ps, m...)
			}
		}
	}
	var b strings.Builder
	for _, p := range ps {
		t, _ := os.ReadFile(filepath.Join(p, "work", "scratch", "executive.md"))
		b.Write(t)
	}
	return b.String()
}

// workDocs is the text of every .md file under root/work but its scratch.
func workDocs(root string) string {
	var b strings.Builder
	w := filepath.Join(root, "work")
	filepath.WalkDir(w, func(p string, d iofs.DirEntry, err error) error {
		if d != nil && d.IsDir() && p == filepath.Join(w, "scratch") {
			return filepath.SkipDir
		}
		if d != nil && !d.IsDir() && strings.HasSuffix(p, ".md") {
			t, _ := os.ReadFile(p)
			b.Write(t)
		}
		return nil
	})
	return b.String()
}

// tmpOwners maps each folder under sessionTmp (a sid's first eight
// characters, or a whole sid from before tmpDir) to the root its session's
// log names ("" when no log does).
func tmpOwners(e *env) map[string]string {
	owners := map[string]string{}
	ents, _ := os.ReadDir(sessionTmp(e))
	for _, d := range ents {
		owners[d.Name()] = ""
	}
	if lp := logPath(e, "-", ""); lp != "" {
		logs := filepath.Dir(filepath.Dir(lp))
		dirs, _ := os.ReadDir(logs)
		for _, d := range dirs {
			fs, _ := os.ReadDir(filepath.Join(logs, d.Name()))
			for _, f := range fs {
				sid, ok := strings.CutSuffix(f.Name(), ".jsonl")
				for _, k := range []string{sid, sid[:min(8, len(sid))]} {
					if r, in := owners[k]; ok && in && r == "" {
						owners[k] = logRoot(filepath.Join(logs, d.Name(), f.Name()))
					}
				}
			}
		}
	}
	return owners
}

// logRoot is the root the first record of a session's log names.
func logRoot(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<20)
	var r struct {
		Root string `json:"root"`
	}
	if s.Scan() {
		json.Unmarshal(s.Bytes(), &r)
	}
	return r.Root
}

// runTmp is the folders of the sessions whose log root is dir or under it,
// each read in root.
func runTmp(e *env, dir, root string) map[string]string {
	owners := map[string]string{}
	for sid, r := range tmpOwners(e) {
		if r != "" && strings.HasPrefix(r+"/", dir+"/") {
			owners[sid] = root
		}
	}
	return owners
}

// bytesOf is n bytes in a short unit.
func bytesOf(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// namesOf is l joined, "none" when empty, its first ten and a count of the rest.
func namesOf(l []string) string {
	if len(l) == 0 {
		return "none"
	}
	if len(l) > 10 {
		return strings.Join(l[:10], ", ") + fmt.Sprintf(" and %d more", len(l)-10)
	}
	return strings.Join(l, ", ")
}

// herdr runs one herdr call and returns its combined output, trimmed.
func herdr(e *env, args ...string) (string, error) {
	cmd := exec.Command("herdr", args...)
	cmd.Dir = e.cwd
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// loopWorkspace is the workspace of work/scratch/executive.md's
// `loop <run> <workspace> …` line, "" when there is none.
func loopWorkspace(root, run string) string {
	f, err := os.Open(filepath.Join(root, "work", "scratch", "executive.md"))
	if err != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if w := strings.Fields(s.Text()); len(w) >= 3 && w[0] == "loop" && w[1] == run {
			return w[2]
		}
	}
	return ""
}
