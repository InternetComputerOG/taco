package main

// taco next (coord-design §4; audit rows C45, C98, P35): what may start next,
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
		ok = ok || !strings.HasPrefix(l, "WAIT ")
	}
	if !ok {
		return exitFail
	}
	return exitOK
}

// nextUnits is NEXT, CLOSEOUT, HUMAN or GROUP for the first unticked row
// (units are serial unless a Parallel: line groups them), WAIT for the rest,
// HOLD for a unit that would start but for a gate in words (D8).
func nextUnits(root, doc string) ([]string, string) {
	d, err := readPlan(abs(root, doc))
	if err != nil {
		return nil, "no doc at " + doc
	}
	group := map[string]string{} // unit → its group line's head (F55: only a line of unit ids)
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
		if b.ticked || b.nb {
			continue
		}
		gr := group[b.id]
		// F31: a later unit row starts beside the first when no earlier
		// unticked row and no live unit holds a repo it writes (ends.md:
		// units of different repos act at once), and neither its Entry: nor
		// a Serial: line orders it after an unticked row (F56). An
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
		if why == "" && first == b {
			switch {
			case gr != "":
				out = append(out, "GROUP "+gr)
				continue
			case b.closeout:
				out = append(out, "CLOSEOUT "+b.id)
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
		hold := gateFaults(d, b, b.tier == "deploy") // D8: a gate in words holds the unit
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
	return out, ""
}

// entryHolds is "" when every row the Entry: or Depends on: names, and every row a Serial:
// line puts before b, is ticked, else why not.
func entryHolds(d *planDoc, b *block) string {
	for _, l := range d.serial {
		m := d.members(l)
		for _, id := range m[:max(slices.Index(m, b.id), 0)] {
			if o := d.find(id); !o.ticked && !o.nb { // F63: nothing ticks a non-blocking row before close-out
				return "Serial: " + id + " is not ticked"
			}
		}
	}
	for _, o := range entryIDs(d, b) {
		if !o.ticked {
			return "Entry: " + o.id + " is not ticked"
		}
	}
	return ""
}

// entryIDs is the rows b's Entry: and Depends on: name (F101), b aside.
func entryIDs(d *planDoc, b *block) []*block {
	var out []*block
	for _, w := range strings.FieldsFunc(b.entry, func(r rune) bool { return r == ' ' || r == ',' || r == ';' }) {
		w = strings.Trim(w, ".:`[]()") // F90: ``Entry: `C.1` ticked``
		if o := d.find(w); o != nil && o != b && !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return out
}

// unitRepos is the repos b writes, by basename: a child-only unit's child
// alone, with its root from this one (spawn's --cwd); else this repo and
// each repo its Writes: names: a `children` root by its basename (F90:
// `../../ws/kid/…` is kid), else the folder after its ../.
func unitRepos(root string, b *block) ([]string, string) {
	if c := childOnly(root, b); c != "" {
		r, _ := filepath.Rel(root, c)
		return []string{filepath.Base(c)}, r
	}
	kids := children(readObj(filepath.Join(root, projectJSON)), root)
	repos := []string{filepath.Base(root)}
	for _, l := range b.lines {
		if !writesRE.MatchString(l) {
			continue
		}
		for _, w := range strings.Fields(l) {
			w = strings.TrimRight(strings.TrimLeft(w, "`("), "`;,.:)")
			if !strings.HasPrefix(w, "../") {
				continue
			}
			r := ""
			for _, c := range kids {
				if p := abs(root, w); p == c || strings.HasPrefix(p, c+"/") {
					r = filepath.Base(c)
				}
			}
			if r == "" {
				r, _, _ = strings.Cut(strings.TrimPrefix(w, "../"), "/")
			}
			repos = append(repos, r)
		}
	}
	return repos, ""
}

// pathTok is a Writes: token naming a file or folder: one holding a /, a
// file extension, or a bare upper-case stem (README).
var pathTok = regexp.MustCompile(`/|^[\w-]+\.[A-Za-z]\w*$|^[A-Z][A-Z0-9_]+$`)

// childOnly is the root of the one `children` repo b's Writes: lies wholly
// in (F31), else "": every token is a path under it (../<child>…, ~/… or
// absolute), or a relative path in the parentheses after one. Any other
// word (prose may name this repo: "this doc", "src"), a path in this repo or
// elsewhere, or a second child makes it a parent unit: a false parent
// verdict only serializes, a false child one would escape this repo's rule.
func childOnly(root string, b *block) string {
	kids := children(readObj(filepath.Join(root, projectJSON)), root)
	under := func(p string) string {
		for _, c := range kids {
			if p == c || strings.HasPrefix(p, c+"/") {
				return c
			}
		}
		return ""
	}
	for _, l := range b.lines {
		if !writesRE.MatchString(l) {
			continue
		}
		_, w, _ := strings.Cut(l, "Writes:")
		w = strings.NewReplacer("(", " ( ", ")", " ) ").Replace(strings.TrimPrefix(w, "**"))
		got, last := "", ""
		var paren []string // the child each open parenthesis belongs to, "" for none
		for _, t := range strings.FieldsFunc(w, func(c rune) bool { return strings.ContainsRune(" \t,;`", c) }) {
			c := ""
			switch t = strings.TrimRight(t, ".:"); {
			case t == "(":
				paren = append(paren, last)
				continue
			case t == ")":
				if len(paren) > 0 {
					paren = paren[:len(paren)-1]
				}
				last = ""
				continue
			case !pathTok.MatchString(t):
				return "" // prose ("this doc", "the ledger", "and") may name this repo
			case strings.HasPrefix(t, "~/"):
				c = under(filepath.Join(os.Getenv("HOME"), t[2:]))
			case strings.HasPrefix(t, "../") || filepath.IsAbs(t):
				c = under(abs(root, t))
			case len(paren) > 0:
				c = paren[len(paren)-1] // a relative path in a child's parentheses is the child's
			}
			if c == "" || got != "" && got != c {
				return ""
			}
			got, last = c, c
		}
		return got
	}
	return ""
}

// nextRuns reads the build order's ## Runs: START for a planned row whose
// after runs are closed and, where its brief asks for one (Parallel runs
// exception 2), whose Entry line carries go: <date> (C98).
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
		// F89: a brief taco cannot find has no serial mark and no go: gate,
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
