package main

// taco end (REFERENCE.md Run; audit rows C27–C29): /exit, the wait, the pane
// close, only on a session in scope, pressing no key at a dialog but the
// folder-trust one (its default "No, exit").

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	agentName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	paneID    = regexp.MustCompile(`^[A-Za-z0-9:_-]+$`)
	runName   = regexp.MustCompile(`^[a-z0-9]{1,8}$`)
)

func cmdEnd(e *env, args []string) int {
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
		ws = homeWS(e, root, ws) // F58: the header's executive's workspace, not the caller's
	}
	// F31: the onboarding keeps the name spawn gave it when O10 changes the
	// prefix, so a default-scope <p>-onboard is this checkout's by its cwd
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

	// A session still on the folder-trust dialog takes no prompt: enter on
	// its default "No, exit" ends it. Any other dialog: press nothing (C29).
	if raw, err := herdr(e, "agent", "prompt", name, "/exit"); err != nil {
		if !strings.Contains(raw, "agent_blocked") || !trustDialog(e, pane, "") {
			return fail("exit-prompt", name+": "+raw)
		}
		herdr(e, "pane", "send-keys", pane, "enter")
	}
	// --until blocked: an idle session that has not yet read /exit must not
	// end the wait; a dialog does, and a session gone answers agent_not_found.
	raw, err = herdr(e, "agent", "wait", name, "--until", "blocked", "--timeout", "20000")
	if err == nil {
		return fail("wait", name+" shows a dialog: read the pane; pane "+pane+" left open. A \"Background work is running\" dialog listing a scheduled task: take row 1, Exit and stop tasks, never row 2, which leaves the task to re-run the unit")
	}
	if !strings.Contains(raw, "agent_not_found") && !strings.Contains(raw, "agent_not_running") {
		return fail("wait", name+" is still running: "+raw+"; pane "+pane+" left open")
	}
	if raw, err := herdr(e, "pane", "close", pane); err != nil {
		return fail("pane-close", pane+": "+raw)
	}
	dropSettings(e, root, name)
	fmt.Fprintf(e.stdout, "OK end %s pane=%s\n", name, pane)
	return exitOK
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
