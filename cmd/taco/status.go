package main

// taco status (coord-design §4; audit rows C55, C67, C68): the one call a
// resumed or compacted session makes in place of reconcile and the re-reads.

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// cmdStatus prints the header, each unit line with its age and last event
// (its <phase>: work, or the event wait last reported), the loop lines and
// the next units; exit 1 when one asks for action: a standing event, a stall,
// a unit herdr reports gone, or a CLOSEOUT, HUMAN or GROUP row.
func cmdStatus(e *env, args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	if _, code, stop := parse(e, "status", fs, args, 0, 0); stop {
		return code
	}
	root := projectRoot(e, false)
	if root == "" {
		return usage(e, "status", "no "+projectJSON+" above "+e.cwd)
	}
	b, err := os.ReadFile(filepath.Join(root, "work", "scratch", "executive.md"))
	hd, _ := header(root)
	if err != nil || hd["name"] == "" {
		return usage(e, "status", "no inventory: work/scratch/executive.md has no executive header")
	}
	h, _, _ := strings.Cut(string(b), "\n")
	fmt.Fprintln(e.stdout, h)
	if pid := waitPid(root); pid != "" {
		fmt.Fprintf(e.stdout, "wait pid=%s: a taco wait is live; a second one refuses\n", pid) // F83
	}
	fmt.Fprintf(e.stdout, "cleared=%d/%d\n", mustInt(hd["cleared"]), refreshUnits(root))
	act := false
	now := time.Now()
	for _, u := range unitLines(root) {
		age := "-"
		if t, err := time.Parse("2006-01-02T15:04:05Z", u[5]); err == nil {
			age = now.Sub(t).Round(time.Minute).String()
		}
		s := fmt.Sprintf("%s %s pane=%s age=%s last=%s", u[0], u[1], u[2], age, u[6])
		act = act || u[6] != "work" && u[6] != "new"
		if stalled(e, root, u, now) {
			s += fmt.Sprintf(" STUCK: no commit and no logged act for %s", stuckAge)
			act = true
		}
		if agentStatus(e, u[1]) == "gone" {
			s += " GONE: herdr reports it gone"
			act = true
		}
		fmt.Fprintln(e.stdout, s)
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "loop ") {
			fmt.Fprintln(e.stdout, l)
		}
	}
	if hd["doc"] != "" {
		nx, msg := nextUnits(root, hd["doc"])
		if msg != "" {
			nx = []string{"ERROR next: " + msg}
		}
		for _, n := range nx {
			if n == "WAIT -: every row is ticked" && len(loopLines(root)) > 0 {
				continue // F57: a loop still stands, its events this session's (as wait)
			}
			fmt.Fprintln(e.stdout, n)
			act = act || !strings.HasPrefix(n, "NEXT ") && !strings.HasPrefix(n, "WAIT ")
		}
	}
	if act {
		return exitFail
	}
	return exitOK
}
