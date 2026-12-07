package main

// taco kickoff: a unit's
// kickoff rendered from its doc block, and --check over every unticked block.
// The doc reader here is next's and spawn's too.

import (
	"cmp"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// block is one `#### <id> …` step of an implementation doc.
type block struct {
	id, heading, phase  string
	lines               []string // the heading to the line before its tick line
	start, end, tickAt  int      // the doc's line indexes: heading, last line, tick line (-1: none)
	tier, skill         string   // Tier:'s first word, Session:'s skill
	dir                 string   // Session:'s directory, resolved (sessionDir); "" for none
	gates               []clause // each Entry: and Depends on: clause (conds types them)
	tools               []string // its Tools: line's names (taco tools)
	writes, done        bool     // a line-start Writes: and Done:
	wtext               string   // the Writes: line's text, after the field name
	paths               []string // the Writes: list, resolved (writesList)
	note                bool     // a word in the Writes: list that is no path
	ticked, review      bool
	tick                bool   // a "- [ ]" or "- [x]" line closes it (record ticks it)
	closeout, human, nb bool   // the doc's last executive row, a developer row, a non-blocking one
	act, hold           bool   // an executive row before the last; a hold row, on who
	who                 string // a hold row's (hold: <who>)
	template            bool   // an id ending .n, .k or .x: the form of its passes, no unit
}

// clause is an Entry: or Depends on: clause, to its end (gateText), and the
// line it stands on.
type clause struct{ line, text string }

// cond is one typed Entry: condition: row (arg its id), ask, run, findings,
// or untyped (arg the words taco cannot read).
type cond struct{ kind, arg, line string }

// planDoc is a parsed doc: its blocks in order, the phases that carry a
// Refresh: line, its commit prefix, and its Parallel: and Serial: lines.
type planDoc struct {
	blocks           []*block
	refresh          map[string]bool
	prefix           string
	parallel, serial []string
	stray            []string // a heading at another depth that reads as a block's
	steplog          bool     // a "## … Step log" heading, where taco record writes
	opens            []string // OPEN lines outside every block
	findings         []string // each `F<n> · … · route <r> · <outcome>` line, its wrap joined
	co               string   // the doc's checkout, where its asks and build order are read
}

var (
	tickLine = regexp.MustCompile(`^- \[[ xX]\] `)
	// The prefix line bare, backticked, bulleted or bold; the
	// prefix ends the line or its backticks, or `<unit>` follows it, so a
	// prose line ("Commit prefix: the run's …") reads none.
	prefixLine = regexp.MustCompile("^(?:[-*] +)?(?:\\*\\*)?Commit prefix:(?:\\*\\*)? *[`*]*([A-Za-z0-9][A-Za-z0-9-]*)(?:[`*]| <| *$)")
	// fieldRE is a block field at a line's start in the three forms the
	// grammar takes: `Name:`, `- Name:`, `- **Name:**` (or `**Name:**`).
	fieldRE    = regexp.MustCompile(`^(?:- )?(?:\*\*)?(Tier|Session|Done|Tools|Writes|Entry|Depends on):(?:\*\*)? ?(.*)$`)
	templateID = regexp.MustCompile(`\.[nkx]$`)
	// strayHead is a heading not at depth 4 whose first word is a block id
	// (X.1, Z.20) or which carries the executive row's mark.
	// reviewMark is the heading's review mark, alone or with a note after it
	// (V.1); reviewSays is a heading that says review point in any form.
	reviewMark = regexp.MustCompile(`\(review point[);,]`)
	reviewSays = regexp.MustCompile(`(?i)review[\s_-]*point`)
	strayHead  = regexp.MustCompile(`^(?:#{2,3}|#{5,6}) (?:[A-Z]+\.[0-9a-z]+:?(?: |$)|.*\(the executive\))`)
	// openLine is an OPEN register line; findingRow a findings register
	// line; boldField a `**Name:**` that ends an Entry: clause.
	openLine   = regexp.MustCompile(`^(?:[-*] +)?(?:\*\*)?(?:\w+ )?OPEN(?:\*\*)?[ :(]`)
	findingRow = regexp.MustCompile(`^(?:[-*] +)?F[0-9]+ · `)
	boldField  = regexp.MustCompile(`\*\*[A-Z][A-Za-z ]*:\*\*`)
	// The row kinds' heading marks: an executive row, a developer row (or
	// the developer's row in a note), a hold row on who.
	execMark = regexp.MustCompile(`\(the executive[);,]`)
	devMark  = regexp.MustCompile(`\((?:developer row|[^)]*\bthe developer's row)`)
	holdMark = regexp.MustCompile(`\(hold: ([^)]+)\)`)
	// opening is the words a finding's outcome starts with while it is open
	// (ship F14: any other word has closed it).
	opening = []string{"open", "queued"}
)

// typedForms is the conditions an Entry: may name, as the FAIL line says them.
const typedForms = "<id> ticked, ask <id> answered, run <run> merged, findings resolved, none"

// gateFaults is each line of b that gates in words taco cannot read, as
// "`<line>` <why>: <the line to write>", on every tier: an Entry: or
// Depends on: condition of no typed form, an OPEN line in the block, a hold
// on the developer, and an OPEN line elsewhere that names a deploy unit.
func gateFaults(d *planDoc, b *block) []string {
	var out []string
	if b.hold && strings.EqualFold(b.who, "the developer") {
		out = append(out, "`#### "+b.heading+"` holds on the developer, whose row is a developer row: write it `(developer row)`")
	}
	for _, l := range b.lines {
		if openLine.MatchString(l) {
			out = append(out, "`"+strings.TrimSpace(l)+"` holds nothing, since an OPEN gates no unit: write its question as a developer row before "+b.id+" and name it in "+b.id+"'s line: `Entry: <that row> ticked.`")
		}
	}
	var seen []string
	for _, c := range conds(d, b) {
		if c.kind == "untyped" && !slices.Contains(seen, c.line) {
			seen = append(seen, c.line)
			out = append(out, "`"+strings.TrimSpace(c.line)+"` holds nothing taco reads: write `Entry: <condition>; …` with each condition one of: "+typedForms)
		}
	}
	for _, l := range d.opens {
		if b.tier == "deploy" && slices.ContainsFunc(strings.Fields(l), func(w string) bool { return strings.Trim(w, ".:`[]()*',;") == b.id }) {
			out = append(out, "`"+strings.TrimSpace(l)+"` names deploy unit "+b.id+", and an OPEN holds nothing: write its question as a developer row before "+b.id+", name that row in "+b.id+"'s Entry: and here instead of "+b.id)
		}
	}
	return out
}

// gateText is an Entry: clause to its end: the first sentence end, ` · `
// or a `**Name:**`; the words after it are a note.
func gateText(e string) string {
	e, _, _ = strings.Cut(strings.TrimSpace(strings.TrimLeft(e, "* ")), " · ")
	if at := boldField.FindStringIndex(e); at != nil {
		e = e[:at[0]]
	}
	e, _, _ = strings.Cut(e, ". ")
	return strings.TrimSuffix(strings.TrimSpace(e), ".")
}

// conds is b's Entry: and Depends on: conditions, typed: parts at ;, `,`
// and `and`, each none (`none`, `nothing`, `signed off`, left out), a row
// (`<id> ticked` or `<id>`), `ask <id> answered`, `run <run> merged`,
// `findings resolved`, else untyped (an `or` is never a condition).
func conds(d *planDoc, b *block) []cond {
	var out []cond
	for _, c := range b.gates {
		for _, p := range strings.FieldsFunc(strings.ReplaceAll(c.text, " and ", ";"), func(r rune) bool { return r == ';' || r == ',' }) {
			var w []string
			for _, x := range strings.Fields(p) {
				if x = strings.Trim(x, "`[]()*':."); x != "" {
					w = append(w, x)
				}
			}
			k := cond{"untyped", strings.TrimSpace(p), c.line}
			switch s := strings.ToLower(strings.Join(w, " ")); {
			case s == "" || s == "none" || s == "nothing" || s == "signed off":
				continue
			case len(w) == 3 && w[0] == "ask" && w[2] == "answered" && askID.MatchString(w[1]):
				k.kind, k.arg = "ask", w[1]
			case len(w) == 3 && w[0] == "run" && w[2] == "merged":
				k.kind, k.arg = "run", w[1]
			case s == "findings resolved":
				k.kind = "findings"
			case (len(w) == 1 || len(w) == 2 && w[1] == "ticked") && d.find(w[0]) != nil && d.find(w[0]) != b:
				k.kind, k.arg = "row", w[0]
			}
			out = append(out, k)
		}
	}
	return out
}

func readPlan(path string) (*planDoc, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parsePlan(path, b), nil
}

// parsePlan is the doc at path read from b, a version of it (a commit's).
func parsePlan(path string, b []byte) *planDoc {
	path, _ = filepath.Abs(path)
	co := docCheckout(path)
	d := &planDoc{refresh: map[string]bool{}, co: co}
	var cur *block
	phase, closed, fence, finding, open := "", false, false, false, ""
	for i, l := range strings.Split(string(b), "\n") {
		// A finding line and its indented wrap are one line.
		switch {
		case findingRow.MatchString(l):
			d.findings, finding = append(d.findings, strings.TrimLeft(l, "-* ")), true
		case finding && strings.HasPrefix(l, " ") && strings.TrimSpace(l) != "":
			d.findings[len(d.findings)-1] += " " + strings.TrimSpace(l)
		default:
			finding = false
		}
		// A code fence hides headings and tick lines, never a block's fields:
		// a pasted block is no unit, and a fenced Writes: is still read.
		// A fence closes on a run of its own character at least as long.
		if run, closes := fenceRun(l); run != "" {
			switch {
			case !fence:
				fence, open = true, run
			case closes && run[0] == open[0] && len(run) >= len(open):
				fence = false
			}
		}
		if !fence && strayHead.MatchString(l) {
			d.stray = append(d.stray, l)
		}
		if !fence && strings.HasPrefix(l, "## ") && strings.Contains(strings.ToLower(l), "step log") { // record.go's test
			d.steplog = true
		}
		switch {
		case !fence && strings.HasPrefix(l, "#### "):
			h := strings.TrimPrefix(l, "#### ")
			id, _, _ := strings.Cut(h, " ")
			cur, closed = &block{id: id, heading: h, phase: phase, start: i, end: i, tickAt: -1}, false
			// A loop's merge unit M-<run> is a review point (loops.md §4).
			cur.review = reviewMark.MatchString(h) || strings.HasPrefix(id, "M-")
			cur.closeout = execMark.MatchString(h)
			cur.human = devMark.MatchString(h)
			cur.nb = cur.human && strings.Contains(h, "non-blocking")
			if m := holdMark.FindStringSubmatch(h); m != nil {
				cur.hold, cur.who = true, strings.TrimSpace(m[1])
			}
			cur.template = templateID.MatchString(id)
			d.blocks = append(d.blocks, cur)
		case !fence && (strings.HasPrefix(l, "## ") || strings.HasPrefix(l, "### ")):
			if strings.HasPrefix(l, "### ") {
				phase = strings.TrimPrefix(l, "### ")
			}
			cur = nil
			continue
		case strings.HasPrefix(l, "Refresh:"):
			d.refresh[phase] = true
		case strings.HasPrefix(l, "Parallel: "):
			d.parallel = append(d.parallel, l)
		case strings.HasPrefix(l, "Serial: "):
			d.serial = append(d.serial, l)
		}
		if m := prefixLine.FindStringSubmatch(l); m != nil && d.prefix == "" {
			d.prefix = m[1]
		}
		if cur == nil || closed {
			if openLine.MatchString(l) {
				d.opens = append(d.opens, l)
			}
			continue
		}
		cur.end = i
		if !fence && tickLine.MatchString(l) {
			cur.ticked, cur.tick, cur.tickAt, closed = l[3] != ' ', true, i, true
			continue
		}
		cur.lines = append(cur.lines, l)
		f := fields(l)
		if !cur.template {
			// An Entry: anywhere on the Tier: line, else a line-start Entry:
			// or Depends on:, which holds the same way.
			if _, e, ok := strings.Cut(l, "Entry:"); ok && strings.HasPrefix(l, "Tier: ") {
				cur.gates = append(cur.gates, clause{l, gateText(e)})
			} else {
				for _, k := range []string{"Entry", "Depends on"} {
					if v, ok := f[k]; ok {
						cur.gates = append(cur.gates, clause{l, gateText(v)})
					}
				}
			}
		}
		if v, ok := f["Tier"]; ok && cur.tier == "" {
			cur.tier = firstWord(v)
		}
		if v, ok := f["Session"]; ok && cur.skill == "" {
			cur.skill, cur.dir = firstWord(v), sessionDir(co, v)
			// A Session: that is the developer makes a developer row,
			// whatever its heading's mark (ship F16).
			if strings.HasPrefix(strings.ToLower(strings.Trim(v, " *`")), "the developer") {
				cur.human, cur.nb = true, strings.Contains(cur.heading, "non-blocking")
			}
		}
		if v, ok := f["Tools"]; ok {
			for _, n := range strings.Split(v, ",") {
				if n = strings.Trim(n, " `.*"); n != "" {
					cur.tools = append(cur.tools, n)
				}
			}
		}
		if v, ok := f["Writes"]; ok && !cur.writes {
			cur.writes, cur.wtext = true, v
		}
		_, ok := f["Done"]
		cur.done = cur.done || ok
	}
	// Writes: resolves from the block's Session: directory, else the doc's
	// checkout, whichever line comes first.
	for _, b := range d.blocks {
		if b.writes {
			b.paths, b.note = writesList(cmp.Or(b.dir, co), path, b.wtext)
		}
	}
	// The doc's last executive row is its close-out; each before it is an act.
	var ex []*block
	for _, b := range d.blocks {
		if b.closeout && !b.template {
			ex = append(ex, b)
		}
	}
	for _, b := range ex[:max(len(ex)-1, 0)] {
		b.closeout, b.act = false, true
	}
	return d
}

// fenceRun is a line's code fence run by CommonMark's rule: at most three
// spaces, then three or more backticks or tildes, a backtick run's info
// string holding no backtick (so a bullet's inline ```` ```x ```` opens
// nothing). closes says it may close an open fence: no info string.
func fenceRun(l string) (run string, closes bool) {
	t := strings.TrimLeft(l, " ")
	if len(l)-len(t) > 3 || len(t) < 3 || (t[0] != '`' && t[0] != '~') {
		return "", false
	}
	n := len(t) - len(strings.TrimLeft(t, t[:1]))
	if n < 3 {
		return "", false
	}
	info := strings.TrimSpace(t[n:])
	if t[0] == '`' && strings.Contains(info, "`") {
		return "", false
	}
	return t[:n], info == ""
}

// fields is a line's block fields by the grammar's field rule: a field at
// the line's start, in one of fieldRE's forms, carries more after ` · `
// (`Tier: common · Entry: R.1 ticked.`); a part that starts no field
// continues the one before it. A field name anywhere else is not read.
func fields(l string) map[string]string {
	if !fieldRE.MatchString(l) {
		return nil
	}
	out, last := map[string]string{}, ""
	for _, p := range strings.Split(l, " · ") {
		if m := fieldRE.FindStringSubmatch(p); m != nil {
			if _, seen := out[m[1]]; !seen {
				out[m[1]], last = strings.TrimSpace(m[2]), m[1]
				continue
			}
		}
		out[last] += " · " + p
	}
	return out
}

// firstWord is a field's first word, stripped of backticks, bold, ` · ` and
// a final full stop (`/settle`. reads /settle).
func firstWord(v string) string {
	return strings.Trim(strings.Fields(v + " -")[0], "`*·.")
}

// sessionDir is a Session: line's directory, `<skill> in <dir> (<branch>).`:
// the word after `in` when it is absolute or starts with ./, ../ or ~/,
// resolved from checkout co through symlinks; "" for other words (`in this
// checkout` is a note, which names no directory).
func sessionDir(co, v string) string {
	w := strings.Fields(v)
	if len(w) < 3 || w[1] != "in" {
		return ""
	}
	p := strings.TrimRight(strings.Trim(w[2], "`*"), ".,;:")
	if !filepath.IsAbs(p) && !strings.HasPrefix(p, "./") && !strings.HasPrefix(p, "../") && !strings.HasPrefix(p, "~/") {
		return ""
	}
	return realPath(resolve(co, p))
}

// unitRoot is b's root, where its session runs and its checks read: its
// Session: directory, else the child its Writes: lies wholly in
// (childOnly), else root. A directory that is root or a `children` root is
// returned as root and children write it, so it compares with both.
func unitRoot(root string, b *block) string {
	if b.dir == "" {
		return cmp.Or(childOnly(root, b), root)
	}
	return cmp.Or(rootNamed(root, b.dir), b.dir)
}

// rootNamed is root, or the `children` root, whose real path is dir, as
// written; else "".
func rootNamed(root, dir string) string {
	if realPath(root) == dir {
		return root
	}
	for _, c := range children(readObj(filepath.Join(root, projectJSON)), root) {
		if realPath(c) == dir {
			return c
		}
	}
	return ""
}

// docCheckout is the repo a doc sits in: the nearest folder above it with a
// .git or the project file, else the doc's own folder.
func docCheckout(doc string) string {
	for d := filepath.Dir(doc); ; d = filepath.Dir(d) {
		if exists(filepath.Join(d, ".git")) || exists(filepath.Join(d, projectJSON)) {
			return d
		}
		if filepath.Dir(d) == d {
			return filepath.Dir(doc)
		}
	}
}

// writesList is a Writes: line's paths, resolved from checkout co, and
// whether a word in it is no path. Items split at ; and , outside
// parentheses and braces. In an item, a token (backticks, a trailing .:
// and 's stripped) is a path when pathTok takes it; `this doc` is doc; a
// token holding < and every other word is a note. A path with (…) after
// it names the paths inside under it, or, with none inside, everything
// under it. Braces expand; a path resolves from co (../, ~/, absolute)
// and through symlinks, and one naming a repo root names all of it.
func writesList(co, doc, text string) ([]string, bool) {
	var paths []string
	note := false
	add := func(base, t string) {
		xs, err := braces(form{t, make([]bool, len(t))}) // as bash expands
		if err != nil {
			xs = []form{{text: t}}
		}
		for _, x := range xs {
			paths = append(paths, realPath(resolve(base, x.text)))
		}
	}
	// words adds an item's paths under base (the checkout, or the path a
	// parenthesis follows) and reports whether it named one.
	var words func(base, s string) bool
	words = func(base, s string) bool {
		named, last := false, ""
		toks := strings.Fields(strings.NewReplacer("(", " ( ", ")", " ) ").Replace(s))
		for i := 0; i < len(toks); i++ {
			t := strings.TrimRight(strings.TrimSuffix(strings.TrimRight(strings.TrimLeft(toks[i], "`*"), "`*.:"), "'s"), "`")
			switch {
			case t == "(":
				depth, j := 1, i+1
				for ; j < len(toks) && depth > 0; j++ {
					depth += map[string]int{"(": 1, ")": -1}[toks[j]]
				}
				inner := strings.Join(toks[i+1:max(j-1, i+1)], " ")
				in := false
				b := base
				if last != "" {
					b = resolve(base, last)
				}
				for _, it := range items(inner) {
					in = words(b, it) || in
				}
				if !in && last != "" {
					add(base, last)
				}
				named, last, i = named || in, "", j-1
			case t == ")" || t == "":
			case strings.EqualFold(t, "this") && i+1 < len(toks) && strings.Trim(toks[i+1], "`*.:,;") == "doc":
				flush(&last, base, add)
				paths, named, i = append(paths, realPath(doc)), true, i+1
			case !strings.Contains(t, "<") && pathTok.MatchString(t):
				flush(&last, base, add)
				last, named = t, true
			default:
				note = true
			}
		}
		flush(&last, base, add)
		return named
	}
	for _, it := range items(text) {
		words(co, it)
	}
	return paths, note
}

// resolve is path x from base: ~/ from home, an absolute path as written.
func resolve(base, x string) string {
	switch {
	case strings.HasPrefix(x, "~/"):
		return filepath.Join(os.Getenv("HOME"), x[2:])
	case filepath.IsAbs(x):
		return filepath.Clean(x)
	}
	return filepath.Join(base, x)
}

// flush adds the path a parenthesis may still follow.
func flush(last *string, base string, add func(string, string)) {
	if *last != "" {
		add(base, *last)
		*last = ""
	}
}

// items is s's items at ; and , outside parentheses and braces.
func items(s string) []string {
	var out []string
	depth, from := 0, 0
	for i, c := range s {
		switch c {
		case '(', '{':
			depth++
		case ')', '}':
			depth = max(depth-1, 0)
		case ';', ',':
			if depth == 0 {
				out, from = append(out, s[from:i]), i+1
			}
		}
	}
	return append(out, s[from:])
}

// realPath is p cleaned and through its symlinks, the part that does not
// exist yet (a file to come) kept as written.
func realPath(p string) string {
	p = filepath.Clean(p)
	for d, rest := p, ""; ; {
		if r, err := filepath.EvalSymlinks(d); err == nil {
			return filepath.Join(r, rest)
		}
		if filepath.Dir(d) == d {
			return p
		}
		d, rest = filepath.Dir(d), filepath.Join(filepath.Base(d), rest)
	}
}

// covers reports whether the Writes: list names file f (resolved): f is a
// listed path or under one, or a bare upper-case path names its stem
// beside it (README names README.md).
func covers(paths []string, f string) bool {
	for _, p := range paths {
		b := filepath.Base(p)
		if f == p || strings.HasPrefix(f, p+"/") ||
			(upperStem.MatchString(b) && filepath.Dir(f) == filepath.Dir(p) && strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)) == b) {
			return true
		}
	}
	return false
}

var (
	upperStem = regexp.MustCompile(`^[A-Z][A-Z0-9_]+$`)
	// pathTok is a Writes: token naming a file or folder: one holding a /,
	// a file extension, or a bare upper-case stem (README).
	pathTok = regexp.MustCompile(`/|^[\w-]+\.[A-Za-z]\w*$|^[A-Z][A-Z0-9_]+$`)
)

// passOf is the template a unit with no block of its own is a pass of
// (I.1 of I.n), else nil.
func (d *planDoc) passOf(unit string) *block {
	if d == nil || d.find(unit) != nil {
		return nil
	}
	i := strings.LastIndex(unit, ".")
	for _, b := range d.blocks {
		if i > 0 && b.template && strings.HasPrefix(b.id, unit[:i+1]) && strings.Count(b.id, ".") == strings.Count(unit, ".") {
			return b
		}
	}
	return nil
}

// passLine is the line to write for a template's pass with no block.
func passLine(unit string, t *block) string {
	return "no block `#### " + unit + "`: copy `#### " + t.id + "`'s lines under `#### " + unit + " <title>`, with its own tick line"
}

func (d *planDoc) find(id string) *block {
	for _, b := range d.blocks {
		if b.id == id {
			return b
		}
	}
	return nil
}

// members is a Parallel: or Serial: line's unit ids (after a group's `<id> =`,
// before its first ` · `), nil unless each is a block of d (a
// `Parallel: none.` is no group).
func (d *planDoc) members(l string) []string {
	_, l, _ = strings.Cut(l, ": ")
	l, _, _ = strings.Cut(l, " · ")
	if _, m, ok := strings.Cut(l, "="); ok {
		l = m
	}
	ids := strings.FieldsFunc(l, func(r rune) bool { return r == ',' || r == ' ' })
	for i, id := range ids {
		ids[i] = strings.TrimRight(id, ".")
		if d.find(ids[i]) == nil {
			return nil
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return ids
}

// unit reports whether b is a unit session (not an executive, developer or
// hold row, nor a template).
func (b *block) unit() bool { return !b.closeout && !b.act && !b.human && !b.hold && !b.template }

func (b *block) skillOr() string {
	if b.skill == "/settle" {
		return b.skill
	}
	return "/implement"
}

// docOf is the doc a reader takes: its argument, else the header's doc=.
func docOf(root string, pos []string, i int) string {
	if len(pos) > i {
		return pos[i]
	}
	h, _ := header(root)
	return h["doc"]
}

func cmdKickoff(e *env, args []string) int {
	fs := flag.NewFlagSet("kickoff", flag.ContinueOnError)
	check := fs.Bool("check", false, "check every unticked block instead of printing one kickoff")
	cwdF := fs.String("cwd", "", "`<root>`: the child variant, as spawn's --cwd")
	wt := fs.Bool("worktree", false, "the parallel variant, as spawn's --worktree")
	pos, code, stop := parse(e, "kickoff", fs, args, 0, 2)
	if stop {
		return code
	}
	root := projectRoot(e, false)
	if root == "" {
		return usage(e, "kickoff", "no "+projectJSON+" above "+e.cwd)
	}
	i := 1
	if *check {
		i = 0
	} else if len(pos) == 0 {
		return usage(e, "kickoff", "kickoff takes <unit> [<doc>], or --check [<doc>]")
	}
	doc := docOf(root, pos, i)
	if doc == "" {
		return usage(e, "kickoff", "no <doc> and no doc= in the header")
	}
	d, err := readPlan(abs(root, doc))
	if err != nil {
		return usage(e, "kickoff", "no doc at "+doc)
	}
	if *check {
		return kickoffCheck(e, root, d)
	}
	c := root
	if *cwdF != "" {
		c = abs(e.cwd, *cwdF)
	} else if b := d.find(pos[0]); b != nil {
		c = unitRoot(root, b)
	}
	k, msg := renderKickoff(root, c, doc, d, pos[0], *wt)
	if msg != "" {
		return usage(e, "kickoff", msg)
	}
	fmt.Fprint(e.stdout, k)
	return exitOK
}

// renderKickoff is the kickoff for unit: what CLAUDE.md and
// spawn's appended prompt already say is not repeated; c is the unit's
// checkout, wt the parallel variant.
func renderKickoff(root, c, doc string, d *planDoc, unit string, wt bool) (string, string) {
	b := d.find(unit)
	if b == nil || !b.unit() {
		return "", fmt.Sprintf("no unit block `#### %s` in %s", unit, doc)
	}
	hd, _ := header(root)
	name := hd["name"]
	if name == "" {
		name = "the coordinator"
	}
	branch := or(gitOut(c, "symbolic-ref", "-q", "--short", "HEAD"))
	var s []string
	s = append(s, fmt.Sprintf("You are a `%s` session for %s of %s, in %s (%s); a coordinator session named %s directs it.", b.skillOr(), unit, kickoffDoc(root, c, doc), c, branch, name))
	if sessionMode(root, b.tier) == "plan" {
		s = append(s, fmt.Sprintf("Plan first: your plan file's first line is `Step: %s`; build nothing until the plan is approved.", unit))
	}
	pfx := or(d.prefix)
	// taco commit boards the tree it commits, so its line stands for an
	// unchanged tree and a second board run is waste.
	board := "quote the full board's result line on your last commit (`taco commit`'s board line stands while the tree is unchanged since it; else run the board)"
	switch {
	case wt:
		s = append(s, fmt.Sprintf("Commit `%s %s: …` by name on your unit branch; tick no evidence line; %s; do not start the next unit.", pfx, unit, board))
	default:
		where := ""
		if c != root {
			where = " in " + filepath.Base(c)
		}
		s = append(s, fmt.Sprintf("Commit `%s %s: …` by name%s and push; tick no evidence line; %s; do not start the next unit.", pfx, unit, where, board))
	}
	if b.review || b.skillOr() == "/settle" {
		base := hd[baseKey(root, c)] // the unit's own repo's
		if base == "" {
			base = or(gitOut(c, "rev-parse", "--short", "HEAD"))
		}
		s = append(s, "Review base "+base+": this unit is a review point.")
		if c != root { // a child's own entry skill may not ask for the verifier
			s = append(s, verifierAsk)
		}
	} else {
		s = append(s, "This unit is not a review point: your board and the coordinator's exit check are its review.")
	}
	scratch := "work/scratch/" // the unit's root's, git-ignored there
	if c != root {
		scratch = filepath.Join(c, scratch) + "/"
	}
	s = append(s, "Your scratch place is "+scratch+": notes and throwaway files go there, never in a tracked path.")
	if rr := ".claude/skills/settle/references/readiness-report.md"; exists(filepath.Join(c, rr)) {
		s = append(s, "Your final message is only the readiness YAML of "+rr+".")
	} else { // a child on its own harness has no such file
		s = append(s, "Your final message is only the readiness YAML, its top-level keys these seven and no other, each left out with nothing to say: verdict ("+strings.ReplaceAll(verdicts, "|", " | ")+"), checks (each command run and its result line), resolved (corrections, widenings, commit shas), blocked_on, deferred, unassessed, next (required off GREEN).")
	}
	return strings.Join(s, "\n") + "\n\n" + strings.Join(b.lines, "\n") + "\n", ""
}

// kickoffDoc is the doc as a kickoff names it: as given from root, and
// absolute for a unit whose checkout c is another, from which it opens.
func kickoffDoc(root, c, doc string) string {
	if c == root {
		return doc
	}
	return abs(root, doc)
}

// deployNames is whether the CLAUDE.md at path has a `Deploy:` line naming
// a command: a backticked span other than `taco verify` (`Deploy: none.`
// and `Deploy: tbd, once `taco verify` is green.` name none).
func deployNames(path string) bool {
	b, _ := os.ReadFile(path)
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "Deploy:") {
			if w := strings.Fields(strings.ToLower(l)); len(w) < 2 || strings.Trim(w[1], ".,;:") == "none" {
				return false
			}
			return slices.ContainsFunc(regexp.MustCompile("`[^`]+`").FindAllString(l, -1), func(m string) bool { return m != "`taco verify`" })
		}
	}
	return false
}

// verifierAsk is a child's review-point line: the verifier run taco exit's
// review check reads.
const verifierAsk = "Before your YAML, run the verifier agent over your diff since that base: taco exit's review check reads its SubagentStop in your log, and FAILs without it."

// baseKey is the header key of repo c's review base: base= for this repo,
// base-<child>= for a child's.
func baseKey(root, c string) string {
	if filepath.Base(c) == filepath.Base(root) {
		return "base"
	}
	return "base-" + filepath.Base(c)
}

// sessionMode is sessions.<tier>.mode, "" when unset.
func sessionMode(root, tier string) string {
	m, _ := asMap(asMap(readObj(filepath.Join(root, projectJSON))["sessions"])[tier])["mode"].(string)
	return m
}

// fault is one FAIL of the reading: the doc or block it names, the check,
// and why, with the line to write.
type fault struct{ unit, check, why string }

// docFaults is the doc's readings a unit's spawn needs as well as --check:
// its Commit prefix: (no kickoff renders `-`) and the step-log heading
// taco record writes under.
func docFaults(d *planDoc) []fault {
	var out []fault
	switch {
	case d.prefix == "":
		out = append(out, fault{"doc", "prefix", "no Commit prefix: line, which taco exit reads: write `Commit prefix: <NAME>` on a line of its own"})
	case !exitPrefix.MatchString(d.prefix):
		out = append(out, fault{"doc", "prefix", "`" + d.prefix + "` is neither a commit prefix (an upper-case letter, then letters, digits or -) nor a child's name, which taco exit refuses: write `Commit prefix: <NAME>`, NAME upper-case"})
	}
	if !d.steplog {
		out = append(out, fault{"doc", "step-log", "no `## … Step log` heading, under which taco record writes: add `## Step log`"})
	}
	return out
}

// blockFaults is the reading of one block: what spawn, exit and record
// would refuse once a session has started or ended. A ticked block is read
// for its id alone. Spawn runs it on the unit's block, --check on each.
func blockFaults(root string, d *planDoc, b *block) []fault {
	var out []fault
	fail := func(check, why string) { out = append(out, fault{b.id, check, why}) }
	if !unitID.MatchString(b.id) {
		fail("id", "`"+b.id+"` is not a step id, which spawn and exit refuse: write `#### <id> <title>`, the id of [A-Za-z0-9._-]")
	}
	if b.ticked {
		return out
	}
	if !b.review && reviewSays.MatchString(b.heading) {
		fail("review-point", "the heading says review point in a form no reader takes, so no verifier would run: write ` (review point)` or ` (review point; <a note>)`, or say it in other words")
	}
	// An Entry: or Depends on: id holds its row until ticked, so one naming
	// a later row holds it forever.
	for _, o := range entryIDs(d, b) {
		if slices.Index(d.blocks, o) < slices.Index(d.blocks, b) {
			continue
		}
		line := ""
		for _, l := range b.lines {
			if line == "" && (strings.Contains(l, "Entry:") || strings.Contains(l, "Depends on:")) && strings.Contains(l, o.id) {
				line = strings.TrimSpace(l)
			}
		}
		fail("entry", "`"+line+"` names "+o.id+", a row after "+b.id+", so taco next never starts "+b.id+": name only earlier rows, and say an order in words without the id")
	}
	if !b.template {
		for _, f := range gateFaults(d, b) {
			fail("gate", f)
		}
	}
	if !b.unit() {
		return out
	}
	if !b.writes {
		why := "no line-start Writes: line: write `Writes: <paths>` on a line of its own"
		for _, l := range b.lines {
			if strings.Contains(l, "**Writes:**") {
				why = "`" + strings.TrimSpace(l) + "` has its Writes: mid-line, where no reader takes it: write `Writes: <paths>` on a line of its own"
				break
			}
		}
		fail("writes", why)
	}
	if !b.done {
		fail("done", "no Done: line: write `Done: <what is measured>`")
	}
	if !b.tick {
		fail("tick", "no \"- [ ] `evidence:`\" line, which taco record ticks: write it as the block's last line")
	}
	pj := readObj(filepath.Join(root, projectJSON))
	if hp, _ := prefixOf(root, pj); hp != "" && unitID.MatchString(b.id) && !agentName.MatchString(slugOf(hp+"-"+b.id)) {
		fail("name", "`"+slugOf(hp+"-"+b.id)+"` is over 32 characters, which spawn refuses: shorten the id")
	}
	if _, ok := asMap(pj["sessions"])[b.tier]; !slices.Contains(unitTiers, b.tier) {
		fail("tier", fmt.Sprintf("Tier: `%s` is not a unit tier, which spawn refuses: write `Tier: common` (one of %s)", b.tier, strings.Join(unitTiers, " ")))
	} else if !ok {
		fail("tier", fmt.Sprintf("Tier: `%s` is not a sessions role in %s: add it there, or write another Tier:", b.tier, projectJSON))
	}
	// The root is the Session: directory: one that is missing, or is neither
	// the doc's checkout nor a `children` root, is no root to start in.
	ur := unitRoot(root, b)
	switch {
	case b.dir != "" && !isDir(b.dir):
		fail("session", "Session: names "+b.dir+", which is no directory: name the unit's checkout (this doc's, or a `children` root of "+projectJSON+"), or words that name no directory")
	case b.dir != "" && b.dir != realPath(d.co) && rootNamed(root, b.dir) == "":
		fail("session", "Session: names "+b.dir+", which is neither this doc's checkout nor a `children` root of "+projectJSON+": name one of them, or add it to `children`")
	}
	if b.tier == "deploy" {
		repo := ur
		if !deployNames(filepath.Join(repo, "CLAUDE.md")) {
			fail("tier", "Tier: `deploy`, and "+filepath.Join(filepath.Base(repo), "CLAUDE.md")+"'s Deploy line names no command to run: write the deploy command in backticks on its `Deploy:` line, or write another Tier:")
		}
	}
	// A path is a backticked token whose first part is a folder of the
	// unit's root, off Writes: and Done: (a file to come) and not a ref git
	// resolves there.
	var seen []string
	for _, l := range b.lines {
		f := fields(l)
		if _, w := f["Writes"]; w {
			continue
		}
		if _, dn := f["Done"]; dn {
			continue
		}
		for _, m := range backticked.FindAllString(l, -1) {
			p := strings.Trim(m, "`")
			top, _, ok := strings.Cut(p, "/")
			if !ok || top == "" || top == ".." || slices.Contains(seen, p) {
				continue
			}
			seen = append(seen, p)
			if !isDir(filepath.Join(ur, top)) || exists(filepath.Join(ur, p)) {
				continue
			}
			if _, err := git(ur, "rev-parse", "-q", "--verify", p); err == nil {
				continue
			}
			fail("path", "`"+p+"` does not exist from "+ur+": name a path that exists, or drop its backticks")
		}
	}
	if b.skillOr() == "/settle" && !b.review {
		fail("review-point", "a /settle unit is not a review point: add ` (review point)` to its heading")
	}
	return out
}

// kickoffCheck is --check: one FAIL line per miss.
func kickoffCheck(e *env, root string, d *planDoc) int {
	n := 0
	fail := func(u, check, why string) {
		fmt.Fprintf(e.stdout, "FAIL %s %s: %s\n", u, check, why)
		n++
	}
	fs := docFaults(d)
	if len(d.blocks) == 0 {
		fs = append(fs, fault{"doc", "blocks", "no unit block: write each unit as a `#### <id> <title>` heading"})
	}
	for _, l := range d.stray {
		fs = append(fs, fault{"doc", "heading", "`" + l + "` is not at depth 4: write it `#### <id> <title>`"})
	}
	for _, l := range append(d.parallel, d.serial...) {
		if d.members(l) == nil {
			k, _, _ := strings.Cut(l, ":")
			fs = append(fs, fault{"doc", strings.ToLower(k), "`" + l + "` names something other than this doc's block ids, so taco next reads no order from it: name only ids before its first ` · ` (groups.md §1), or drop the line"})
		}
	}
	// A Serial: line against doc order deadlocks its members in taco next.
	for _, l := range d.serial {
		at := -1
		for _, id := range d.members(l) {
			i := slices.IndexFunc(d.blocks, func(b *block) bool { return b.id == id })
			if i < at {
				fs = append(fs, fault{"doc", "serial", "`" + l + "` puts " + id + " after a row the doc places later, so neither starts: list its members in doc order"})
				break
			}
			at = i
		}
	}
	ids := map[string]bool{}
	for _, b := range d.blocks {
		fs = append(fs, blockFaults(root, d, b)...)
		if ids[b.id] {
			fs = append(fs, fault{b.id, "id", "a second `#### " + b.id + "` block: give each block its own id"})
		}
		ids[b.id] = true
	}
	for _, f := range fs {
		fail(f.unit, f.check, f.why)
	}
	toolsWarn(e, root, d)
	last := map[string]*block{}
	for _, b := range d.blocks {
		if b.unit() {
			last[b.phase] = b
		}
	}
	for _, b := range d.blocks {
		if last[b.phase] != b || b.ticked {
			continue
		}
		if !b.review && b.skillOr() != "/settle" {
			fail(b.id, "review-point", "the last unit of "+b.phase+" is not a review point: add ` (review point)` to its heading")
		}
		if d.refresh[b.phase] && b.skillOr() != "/settle" {
			fail(b.id, "refresh", b.phase+" carries Refresh: and no /settle unit closes it: write `Session: /settle …` in its last unit, or drop the Refresh: line")
		}
	}
	if n > 0 {
		return exitFail
	}
	fmt.Fprintf(e.stdout, "OK kickoff --check blocks=%d\n", len(d.blocks))
	return exitOK
}
