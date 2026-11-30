package main

// taco session (REFERENCE.md Run; audit rows C1, C2): one role's claude flags,
// from project.json's `sessions` block.

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var roles = []string{"executive", "architect", "smartest", "smarter", "common", "quick", "deploy"}

func cmdSession(e *env, args []string) int {
	fs := flag.NewFlagSet("session", flag.ContinueOnError)
	pos, code, stop := parse(e, "session", fs, args, 1, 1)
	if stop {
		return code
	}
	role := pos[0]
	if !slices.Contains(roles, role) {
		return usage(e, "session", fmt.Sprintf("unknown role %q; one of %s", role, strings.Join(roles, " ")))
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
	fmt.Fprintln(e.stdout, shellLine(flags))
	return exitOK
}

// sessionFlags is the role's flags as a value, so spawn passes them with no
// shell round trip (C8).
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
	return append(f, "--settings", `{"outputStyle":"Concise"}`), nil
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
