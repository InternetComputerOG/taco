package main

// taco next: what may start next,
// in a run's doc or, with --run, in the build order.

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var goMark = regexp.MustCompile(`go: \d{4}-\d{2}-\d{2}`)

func cmdNext(e *env, args []string) int {
	fs := flag.NewFlagSet("next", flag.ContinueOnError)
	run := fs.Bool("run", false, "the build order's ## Runs instead of a doc")
	pos, code, stop := parse(e, "next", fs, args, 0, 1)
	if stop {
		return code
	}
	root := projectRoot(e, false)
	if root == "" {
		return usage(e, "next", "no "+projectJSON+" above "+e.cwd)
	}
	var lines []string
	var msg string
	if *run {
		if len(pos) > 0 {
			return badUsage(e, "next", "next", "--run takes no <doc>")
		}
		lines, msg = nextRuns(root)
	} else {
		doc := docOf(root, pos, 0)
		if doc == "" {
			return usage(e, "next", "no <doc> and no doc= in the header")
		}
		lines, msg = nextUnits(root, doc)
	}
	if msg != "" {
		return usage(e, "next", msg)
	}
	ok := false
	for _, l := range lines {
		fmt.Fprintln(e.stdout, l)
		ok = ok || !strings.HasPrefix(l, "WAIT ") && !strings.HasPrefix(l, "AWAIT ")
	}
	if !ok {
		return exitFail
	}
	return exitOK
}

// nextUnits is NEXT, ACT, CLOSEOUT, HUMAN or GROUP for the first unticked
// row (units are serial unless a Parallel: line groups them), WAIT for the
// rest, HOLD for a unit that would start but for a gate in words, and AWAIT
// for each hold row.
func nextUnits(root, doc string) ([]string, string) {
	d, err := readPlan(abs(root, doc))
	if err != nil {
		return nil, "no doc at " + doc
	}
	return nextOf(root, d), ""
}

// nextOf is nextUnits' lines for d, a version of the doc.
func nextOf(root string, d *planDoc) []string {
	group := map[string]string{} // unit → its group line's head (only a line of unit ids)
	for _, l := range d.parallel {
		g, _, _ := strings.Cut(strings.TrimPrefix(l, "Parallel: "), " · ")
		for _, id := range d.members(l) {
			if group[id] == "" {
				group[id] = g
			}
		}
	}
	live := map[string]string{} // repo → its live unit
	inv, _ := os.ReadFile(filepath.Join(root, "work", "scratch", "executive.md"))
	for _, l := range strings.Split(string(inv), "\n") {
		if u := strings.Fields(l); len(u) == 10 && !strings.HasPrefix(u[0], "#") && u[0] != "loop" {
			live[u[4]] = u[0]
		}
	}
	held := map[string]string{} // repo → the earlier unticked row that writes it
	var out []string
	var first *block
	holder := "" // an executive, developer or group row: it holds every row after it
	for _, b := range d.blocks {
		// A run again in progress leaves the row ticked on disk until its
		// tail: the row is pending, not done.
		pend := filepath.Join(root, "work", "scratch", "record-"+b.id+".args")
		if a, _ := os.ReadFile(pend); b.ticked && !slices.Contains(strings.Split(string(a), "\n"), "--again") || b.nb || b.template { // a template is the form of its passes, no row
			continue
		}
		if b.hold { // it holds only the rows whose Entry: names it
			if f := gateFaults(d, b); len(f) > 0 {
				out = append(out, "HOLD "+b.id+": "+f[0])
			} else {
				out = append(out, "AWAIT "+b.id+": "+b.who)
			}
			continue
		}
		gr := group[b.id]
		// A later unit row starts beside the first when no earlier
		// unticked row and no live unit holds a repo it writes (ends.md:
		// units of different repos act at once), and neither its Entry: nor
		// a Serial: line orders it after an unticked row. An
		// executive, developer or group row holds the rest.
		if holder != "" {
			out = append(out, fmt.Sprintf("WAIT %s: after %s", b.id, holder))
			continue
		}
		if first != nil && (!b.unit() || gr != "") {
			out = append(out, fmt.Sprintf("WAIT %s: after %s", b.id, first.id))
			holder = b.id
			continue
		}
		repos, kid := unitRepos(root, b)
		why := ""
		for _, r := range repos {
			if h := held[r]; h != "" && why == "" {
				why = "after " + h
			}
		}
		for _, r := range repos {
			if held[r] == "" {
				held[r] = b.id
			}
		}
		if first == nil {
			first = b
			if !b.unit() || gr != "" {
				holder = b.id
			}
		}
		if why == "" {
			why = entryHolds(d, b)
		}
		// An args file is a record (or a run again) in progress: its row on
		// disk may lag HEAD, and the wait finishes it before anything starts it.
		if why == "" && exists(pend) {
			why = "its record is pending: taco wait finishes it, or taco record " + b.id + " --again"
		}
		if why == "" && first == b {
			switch {
			case gr != "":
				out = append(out, "GROUP "+gr)
				continue
			case b.closeout:
				out = append(out, "CLOSEOUT "+b.id)
				continue
			case b.act:
				out = append(out, "ACT "+b.id)
				continue
			case b.human:
				out = append(out, "HUMAN "+b.id)
				continue
			}
		}
		for _, r := range repos {
			if u := live[r]; u != "" && why == "" {
				why = fmt.Sprintf("unit %s is live in %s", u, r)
			}
		}
		hold := gateFaults(d, b) // a gate in words holds the unit
		switch {
		case why != "":
			out = append(out, "WAIT "+b.id+": "+why)
		case len(hold) > 0:
			out = append(out, "HOLD "+b.id+": "+hold[0])
		case kid != "":
			out = append(out, fmt.Sprintf("NEXT %s tier=%s cwd=%s", b.id, b.tier, kid))
		default:
			out = append(out, fmt.Sprintf("NEXT %s tier=%s", b.id, b.tier))
		}
	}
	if len(out) == 0 {
		out = append(out, "WAIT -: every row is ticked")
	}
	return out
}

// entryHolds is "" when every typed condition of b's Entry: and Depends on:
// holds no more, every row a Serial: line puts before b is ticked, and no
// unanswered ask's blocks= names b; else why not.
func entryHolds(d *planDoc, b *block) string {
	for _, l := range d.serial {
		m := d.members(l)
		for _, id := range m[:max(slices.Index(m, b.id), 0)] {
			if o := d.find(id); !o.ticked && !o.nb { // nothing ticks a non-blocking row before close-out
				return "Serial: " + id + " is not ticked"
			}
		}
	}
	for _, c := range conds(d, b) {
		switch c.kind {
		case "row":
			if !d.find(c.arg).ticked {
				return "Entry: " + c.arg + " is not ticked"
			}
		case "ask":
			if a, _ := os.ReadFile(filepath.Join(d.co, "work", "scratch", "asks", c.arg+".md")); !answered.Match(a) {
				return "ask " + c.arg + " is not answered"
			}
		case "run":
			if !runMerged(d.co, c.arg) {
				return "run " + c.arg + " is not merged"
			}
		case "findings":
			if f := openFindings(d); len(f) > 0 {
				return "findings " + strings.Join(f, ", ") + " are open"
			}
		}
	}
	// An ask's first line names what it blocks: `ask <id> unit=<u> blocks=<a,b>`.
	asks, _ := filepath.Glob(filepath.Join(d.co, "work", "scratch", "asks", "*.md"))
	for _, a := range asks {
		t, _ := os.ReadFile(a)
		first, _, _ := strings.Cut(string(t), "\n")
		for _, w := range strings.Fields(first) {
			if v, ok := strings.CutPrefix(w, "blocks="); ok && slices.Contains(strings.Split(v, ","), b.id) && !answered.Match(t) {
				return "ask " + strings.TrimSuffix(filepath.Base(a), ".md") + " is not answered"
			}
		}
	}
	return ""
}

// runMerged reports whether run's row in the build order at co's
// origin/main reads closed: the conductor's merge commit sets it (loops.md §6).
func runMerged(co, run string) bool {
	bo, _ := readObj(filepath.Join(co, projectJSON))["build_order"].(string)
	if filepath.IsAbs(bo) {
		bo, _ = filepath.Rel(co, bo)
	}
	t, err := git(co, "show", "origin/main:"+filepath.ToSlash(bo))
	if bo == "" || err != nil {
		return false
	}
	rows, _ := runTable(t)
	return slices.ContainsFunc(rows, func(r map[string]string) bool { return r["run"] == run && r["status"] == "closed" })
}

// openFindings is the ids of d's route-1 and route-2 findings whose outcome,
// the last ` · ` field, is missing or starts with an opening word, and does
// not route the finding to a unit recorded since: the first row id the
// outcome names (`queued for C.2`, `open: A.1`), ticked, closes it where
// that unit's record lands, with no hand edit of the register left to the
// executive. Any other outcome (`resolved`, `done`) has closed it (ship F14).
func openFindings(d *planDoc) []string {
	var out []string
	for _, l := range d.findings {
		f := strings.Split(l, " · ")
		r := ""
		for _, x := range f[1:] {
			if v, ok := strings.CutPrefix(strings.TrimSpace(x), "route "); ok && r == "" {
				r = firstWord(v)
			}
		}
		o := strings.ToLower(strings.TrimSpace(f[len(f)-1]))
		var to *block
		for _, w := range strings.Fields(f[len(f)-1]) {
			if to = d.find(strings.Trim(w, ".,;:`()[]")); to != nil {
				break
			}
		}
		none := len(f) < 3 || strings.HasPrefix(o, "route ")
		if (r == "1" || r == "2") && (none || slices.ContainsFunc(opening, func(w string) bool { return strings.HasPrefix(o, w) })) && (to == nil || !to.ticked) {
			out = append(out, f[0])
		}
	}
	return out
}

// entryIDs is the rows b's Entry: and Depends on: name.
func entryIDs(d *planDoc, b *block) []*block {
	var out []*block
	for _, c := range conds(d, b) {
		if o := d.find(c.arg); c.kind == "row" && !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return out
}

// unitRepos is the repos b writes, by basename, and its root from this one
// when that is not this repo (spawn's --cwd): its own root's (unitRoot)
// first, then each other repo its Writes: list names: this repo, a
// `children` repo by its name (a child two folders up is still itself), else
// the folder beside this repo the path lies in.
func unitRepos(root string, b *block) ([]string, string) {
	u, rr := unitRoot(root, b), realPath(root)
	kid := ""
	if realPath(u) != rr {
		kid, _ = filepath.Rel(root, u)
	}
	repos := []string{filepath.Base(u)}
	for _, p := range b.paths {
		r := ""
		switch {
		case covers([]string{realPath(u)}, p):
			continue
		case covers([]string{rr}, p):
			r = filepath.Base(root)
		case childOf(root, p) != "":
			r = filepath.Base(childOf(root, p))
		default:
			rel, err := filepath.Rel(filepath.Dir(rr), p)
			if err != nil || strings.HasPrefix(rel, "..") {
				continue
			}
			r, _, _ = strings.Cut(rel, "/")
		}
		if !slices.Contains(repos, r) {
			repos = append(repos, r)
		}
	}
	return repos, kid
}

// childOf is the `children` root resolved path p lies in, else "": the
// longest, so a root nested in another is its own.
func childOf(root, p string) string {
	best, n := "", 0
	for _, c := range children(readObj(filepath.Join(root, projectJSON)), root) {
		if rc := realPath(c); covers([]string{rc}, p) && len(rc) > n {
			best, n = c, len(rc)
		}
	}
	return best
}

// childOnly is the root of the one `children` repo b's Writes: list lies
// wholly in, else "". A note word (prose may name this repo), a path in
// this repo or elsewhere, or a second child makes it a parent unit: a false
// parent verdict only serializes, a false child one would escape this
// repo's rule.
func childOnly(root string, b *block) string {
	if b.note {
		return ""
	}
	got := ""
	for _, p := range b.paths {
		c := childOf(root, p)
		if c == "" || got != "" && got != c {
			return ""
		}
		got = c
	}
	return got
}

// nextRuns reads the build order's ## Runs: START for a planned row whose
// after runs are closed and, where its brief asks for one (Parallel runs
// exception 2), whose Entry line carries go: <date>.
func nextRuns(root string) ([]string, string) {
	bo, _ := readObj(filepath.Join(root, projectJSON))["build_order"].(string)
	if bo == "" {
		return nil, "no build_order in " + projectJSON
	}
	b, err := os.ReadFile(abs(root, bo))
	if err != nil {
		return nil, "no build order at " + bo
	}
	text := string(b)
	rows, ok := runTable(text)
	if !ok {
		return nil, bo + "'s Runs table has no `run` and `status` columns (ends.md §4)"
	}
	status := map[string]string{}
	for _, r := range rows {
		status[r["run"]] = r["status"]
	}
	var out []string
	for _, r := range rows {
		if r["status"] != "planned" {
			continue
		}
		var why []string
		for _, a := range strings.Split(r["after"], ",") {
			if a = strings.TrimSpace(a); !none(a) && status[a] != "closed" {
				why = append(why, a+" is "+or(status[a]))
			}
		}
		// A brief taco cannot find has no serial mark and no go: gate,
		// so its row never starts.
		brief := briefOf(text, r["run"], r["brief"])
		entry := entryLine(brief)
		switch {
		case strings.TrimSpace(brief) == "":
			why = append(why, "no brief")
		case strings.Contains(brief, "`go:") && !goMark.MatchString(entry):
			why = append(why, "no go: <date> on its Entry line, which its brief asks for")
		}
		switch {
		case len(why) > 0:
			out = append(out, "WAIT "+r["run"]+": "+strings.Join(why, "; "))
		case serialOnly.MatchString(entry):
			out = append(out, "START "+r["run"]+" serial")
		default:
			out = append(out, "START "+r["run"]+" loop")
		}
	}
	if len(out) == 0 {
		out = append(out, "WAIT -: no planned row")
	}
	return out, ""
}

func none(c string) bool { return c == "" || c == "—" || c == "-" }

// runTable is the build order's Runs table (its ## Runs section's, else
// the first table's), each row's cells keyed by header name, columns in any
// order (ends.md §4); ok is false with no run or no status column. It is
// the one reader of the table: next --run, start-loop and startNextLoop.
func runTable(md string) ([]map[string]string, bool) {
	var hdr []string
	var rows []map[string]string
	ls := strings.Split(md, "\n")
	if i := slices.Index(ls, "## Runs"); i >= 0 {
		ls = ls[i:]
	}
	for _, ln := range ls {
		t := strings.TrimSpace(ln)
		if !strings.HasPrefix(t, "|") {
			if hdr != nil {
				break
			}
			continue
		}
		cells := strings.Split(strings.Trim(t, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		switch {
		case hdr == nil:
			hdr = cells
		case strings.HasPrefix(cells[0], "---") || strings.HasPrefix(cells[0], ":-"):
		default:
			r := map[string]string{}
			for i, h := range hdr {
				if i < len(cells) {
					r[h] = cells[i]
				}
			}
			rows = append(rows, r)
		}
	}
	return rows, slices.Contains(hdr, "run") && slices.Contains(hdr, "status")
}

// entryLine is a brief's Entry line (`**Entry:**`, `Entry:`, bulleted), "" if none.
func entryLine(brief string) string {
	for _, l := range strings.Split(brief, "\n") {
		if t := strings.TrimLeft(l, "-* "); strings.HasPrefix(t, "Entry:") || strings.HasPrefix(t, "Entry**:") {
			return l
		}
	}
	return ""
}

// briefOf is run's brief (ends.md §4): the section under the heading its
// brief cell names, else that cell's own text, else the section under the
// heading that starts with the run's id (`### tgtb — …`); "" when none.
// A cell that names no heading is read with that section after it, so a
// pointer cell (`Brief: r1`) loses neither its gate nor its serial mark.
func briefOf(text, run, cell string) string {
	own := section(text, func(h string) bool {
		rest, ok := strings.CutPrefix(h, run)
		return ok && (rest == "" || !strings.ContainsAny(rest[:1], "abcdefghijklmnopqrstuvwxyz0123456789_-"))
	})
	c := strings.Trim(cell, "`*# ")
	if none(c) {
		return own
	}
	if s := section(text, func(h string) bool { return h == c }); s != "" {
		return s
	}
	return strings.TrimRight(c+"\n"+own, "\n")
}

// section is the text under the first heading of depth 3 or more whose text
// is, to the next heading of its depth or shallower; "" when none.
func section(text string, is func(string) bool) string {
	ls := strings.Split(text, "\n")
	for i, l := range ls {
		d := len(l) - len(strings.TrimLeft(l, "#"))
		if d < 3 || !strings.HasPrefix(l[d:], " ") || !is(strings.TrimSpace(l[d:])) {
			continue
		}
		var s []string
		for _, m := range ls[i+1:] {
			if e := len(m) - len(strings.TrimLeft(m, "#")); e > 0 && e <= d && strings.HasPrefix(m[e:], " ") {
				break
			}
			s = append(s, m)
		}
		return strings.Join(s, "\n")
	}
	return ""
}
