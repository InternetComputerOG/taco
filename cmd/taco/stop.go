package main

// taco stop (REFERENCE.md Run; audit rows C30, C31, E128): a declared stop the Stop
// gate honours once, bound to the tree it was declared on.

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func cmdStop(e *env, args []string) int {
	fs := flag.NewFlagSet("stop", flag.ContinueOnError)
	pos, code, stop := parse(e, "stop", fs, args, 2, 1<<20)
	if stop {
		return code
	}
	kind, reason := pos[0], strings.Join(pos[1:], " ")
	if kind != "needs-human" && kind != "unresolved-context" {
		return usage(e, "stop", fmt.Sprintf("unknown kind %q; needs-human or unresolved-context", kind))
	}
	root := projectRoot(e, true)
	if root == "" {
		fmt.Fprintf(e.stdout, "FAIL stop: no %s above %s\n", projectJSON, e.cwd)
		return exitFail
	}
	// The fingerprint is stamped before the file is written: the gate
	// excludes work/scratch by name.
	// One implementation: the gate's own fingerprint (D5).
	fp := fingerprint(root)
	dir := filepath.Join(root, "work", "scratch")
	err := os.MkdirAll(dir, 0o755)
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, ".stop-reason"), []byte(kind+" "+reason+"\nfingerprint="+fp+"\n"), 0o644)
	}
	if err != nil {
		fmt.Fprintf(e.stdout, "FAIL stop: %v\n", err)
		return exitFail
	}
	fmt.Fprintln(e.stdout, "STOP: "+kind+" "+reason)
	return exitOK
}
