package main

// taco session (REFERENCE.md Run): one role's claude flags,
// from project.json's `sessions` block.

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var roles = []string{"executive", "architect", "smartest", "smarter", "common", "quick", "deploy"}

func cmdSession(e *env, args []string) int {
	fs := flag.NewFlagSet("session", flag.ContinueOnError)
	resume := fs.String("resume", "", "`<sid>`: the line resumes that session, in its own temp folder")
	pos, code, stop := parse(e, "session", fs, args, 1, 1)
	if stop {
		return code
	}
	role := pos[0]
	if !slices.Contains(roles, role) {
		return usage(e, "session", fmt.Sprintf("unknown role %q; one of %s", role, strings.Join(roles, " ")))
	}
	if *resume != "" && !sessionID.MatchString(*resume) {
		return usage(e, "session", fmt.Sprintf("`%s` is not a session id", *resume))
	}
	root := projectRoot(e, false)
	if root == "" {
		fmt.Fprintf(e.stdout, "FAIL session: no %s above %s\n", projectJSON, e.cwd)
		return exitFail
	}
	flags, err := sessionFlags(root, role)
	if err != nil {
		fmt.Fprintf(e.stdout, "FAIL session: %v\n", err)
		return exitFail
	}
	flags, err = handStart(e, flags, role, *resume)
	if err != nil {
		fmt.Fprintf(e.stdout, "FAIL session: %v\n", err)
		return exitFail
	}
	fmt.Fprintln(e.stdout, shellLine(flags))
	return exitOK
}

// handStart gives a session started by hand the temp env a spawned one gets
// in its tab (tmpEnv), through the one place a typed claude line can carry
// it: its --settings JSON's env, which Claude Code applies to its own process,
// its Bash and its subagents. A project's settings env does not set TMPDIR or
// CLAUDE_CODE_TMPDIR, and a second --settings replaces the first, so the
// role's style goes in the same JSON. The session id is chosen here, so the
// folder is named by it; a resume keeps its own.
func handStart(e *env, flags []string, role, resume string) ([]string, error) {
	sid := resume
	if sid == "" {
		sid = newSID()
		flags = append(flags, "--session-id", sid)
	} else {
		flags = append(flags, "--resume", sid)
	}
	env := map[string]any{}
	for _, kv := range tmpEnv(e, sid) {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	style := ""
	if role == "executive" || role == "architect" {
		style = role
	}
	return withSettings(flags, style, nil, map[string]any{"env": env})
}

// sessionFlags is the role's flags as a value, so spawn passes them with no
// shell round trip.
func sessionFlags(root, role string) ([]string, error) {
	pj := filepath.Join(root, projectJSON)
	var p struct {
		Sessions map[string]map[string]any `json:"sessions"`
	}
	b, err := os.ReadFile(pj)
	if err == nil {
		err = json.Unmarshal(b, &p)
	}
	s := p.Sessions[role]
	model, ok1 := s["model"].(string)
	effort, ok2 := s["effort"].(string)
	mode, ok3 := s["mode"].(string)
	if err != nil || !ok1 || !ok2 || !ok3 {
		return nil, fmt.Errorf("%s: no valid sessions.%s {model, effort, mode}", pj, role)
	}
	f := []string{"--model", model, "--effort", effort, "--permission-mode", mode}
	switch role {
	case "executive":
		return append(f, "--autocompact", "300000"), nil
	case "architect":
		return f, nil
	}
	if w, ok := s["window"].(float64); ok && w >= 100000 && w == float64(int64(w)) {
		f = append(f, "--autocompact", strconv.FormatInt(int64(w), 10))
	}
	return append(f, "--settings", `{"outputStyle":"Concise"}`), nil
}

// headless is project.json's sessions.<tier>.headless: the tier's units start
// as claude -p in a pane that shows their stream. Absent is true on common and
// quick in mode auto (ship D.1: common won on tokens at the smoke; quick is the
// developer's call) and false elsewhere.
func headless(root, tier string) bool {
	s := asMap(asMap(readObj(filepath.Join(root, projectJSON))["sessions"])[tier])
	if h, ok := s["headless"].(bool); ok {
		return h
	}
	return (tier == "common" || tier == "quick") && s["mode"] == "auto"
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_./:=@%+-]+$`)

// shellLine prints args as one line a shell reads back into the same args.
func shellLine(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = a
		if !shellSafe.MatchString(a) {
			q[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
	}
	return strings.Join(q, " ")
}
