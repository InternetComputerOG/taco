package main

// taco status: the one call a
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
// (its <phase>: work, or the event wait last reported), its commits since its
// start and its last act's age, the loop lines and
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
		fmt.Fprintf(e.stdout, "wait pid=%s: a taco wait is live; a second one refuses\n", pid)
	}
	fmt.Fprintf(e.stdout, "cleared=%d/%d\n", mustInt(hd["cleared"]), refreshUnits(root))
	act := false
	if hd["paused"] != "" {
		fmt.Fprintf(e.stdout, "PAUSED since=%s: taco spawn resume executive, from another pane, resumes the run\n", hd["paused"])
	}
	now := time.Now()
	pfx := ""
	if d, err := readPlan(abs(root, hd["doc"])); hd["doc"] != "" && err == nil {
		pfx = d.prefix
	}
	for _, u := range unitLines(root) {
		age := "-"
		if t, err := time.Parse("2006-01-02T15:04:05Z", u[5]); err == nil {
			age = now.Sub(t).Round(time.Minute).String()
		}
		last, ev := u[6], ""
		if last == "work" || last == "new" {
			// the log past the line's cursor and the saved YAML: what the
			// wait would print, read before it runs
			l := readUnit(e, root, u, now)
			switch {
			case l.clear:
				last, ev = "VERDICT", fmt.Sprintf("VERDICT %s GREEN yaml=work/scratch/yaml-%s.md: taco wait clears it", u[0], u[0])
			case l.event != "":
				last, _, _ = strings.Cut(l.event, " ")
				ev = l.event
				if l.text != "" {
					ev += "\n" + l.text
				}
			}
		}
		s := fmt.Sprintf("%s %s pane=%s age=%s last=%s", u[0], u[1], u[2], age, last)
		if last == "paused" { // ended on purpose, resumed by its sid
			fmt.Fprintln(e.stdout, s+" sid="+u[3])
			continue
		}
		// the stall view: its commits since its start, across resumes (its
		// subject's), and its last act's age (STUCK's clock)
		if pfx != "" {
			n := 0
			for _, l := range strings.Split(gitOut(unitDir(root, u[4]), "log", "--format=%s"), "\n") {
				if strings.HasPrefix(l, pfx+" "+u[0]+": ") {
					n++
				}
			}
			s += fmt.Sprintf(" commits=%d", n)
		}
		if t := lastAct(e, root, u); !t.IsZero() {
			s += " act=" + now.Sub(t).Round(time.Minute).String()
		}
		if ev != "" {
			s += "\n" + ev
		}
		act = act || last != "work" && last != "new"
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
				continue // a loop still stands, its events this session's (as wait)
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
