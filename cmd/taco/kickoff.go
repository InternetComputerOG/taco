package main

// taco kickoff (coord-design §4; audit rows C47, C76–C79, P37): a unit's
// kickoff rendered from its doc block, and --check over every unticked block.
// The doc reader here is next's and spawn's too.

import (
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
	tier, entry, skill  string   // Tier:'s first word, Entry:'s text, Session:'s skill
	tools               []string // its Tools: line's names (taco tools)
	writes, done        bool
	ticked, review      bool
	tick                bool // a "- [ ]" or "- [x]" line closes it (record ticks it)
	closeout, human, nb bool // an executive row, a developer row, a non-blocking one
}

// planDoc is a parsed doc: its blocks in order, the phases that carry a
// Refresh: line, its commit prefix, and its Parallel: and Serial: lines.
type planDoc struct {
	blocks           []*block
	refresh          map[string]bool
	prefix           string
	parallel, serial []string
	stray            []string // a heading at another depth that reads as a block's (F88)
	steplog          bool     // a "## … Step log" heading, where taco record writes
	opens            []string // OPEN lines outside every block (D8)
}

var (
	tickLine = regexp.MustCompile(`^- \[[ xX]\] `)
	// F88, F73: the prefix line bare, backticked, bulleted or bold; the
	// prefix ends the line or its backticks, or `<unit>` follows it, so a
	// prose line ("Commit prefix: the run's …") reads none.
	prefixLine = regexp.MustCompile("^(?:[-*] +)?(?:\\*\\*)?Commit prefix:(?:\\*\\*)? *[`*]*([A-Za-z0-9][A-Za-z0-9-]*)(?:[`*]| <| *$)")
	writesRE   = regexp.MustCompile(`^(- \*\*)?Writes:`)
	doneLine   = regexp.MustCompile(`^(- \*\*)?Done:`)
	// strayHead is a heading not at depth 4 whose first word is a block id
	// (X.1, Z.20) or which carries the executive row's mark.
	// reviewMark is the heading's review mark, alone or with a note after it
	// (V.1); reviewSays is a heading that says review point in any form.
	reviewMark = regexp.MustCompile(`\(review point[);,]`)
	reviewSays = regexp.MustCompile(`(?i)review[\s_-]*point`)
	strayHead  = regexp.MustCompile(`^(?:#{2,3}|#{5,6}) (?:[A-Z]+\.[0-9a-z]+:?(?: |$)|.*\(the executive\))`)
	// D8 (F103, F109): an Entry: gates by its rows' ids alone. idShape is a
	// word written as an id (W.16, C-redeploy, REF.R15, H1); gateWords may
	// stand beside the ids; openLine is an OPEN register line.
	idShape   = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*(?:[.-][A-Za-z0-9]+)+$|^[A-Z][A-Za-z]*[0-9][A-Za-z0-9]*$`)
	gateWords = []string{"ticked", "signed", "off", "none", "nothing", "and", "this", "doc"}
	openLine  = regexp.MustCompile(`^(?:[-*] +)?(?:\*\*)?(?:\w+ )?OPEN(?:\*\*)?[ :(]`)
)

// gateFaults (D8) is each line of b that gates in words taco cannot read, as
// "`<line>` <why>: <the line to write>": an id no block has, or an OPEN line
// in the block, always; an Entry: of words and no id where prose is set
// (kickoff --check; next and wait for a deploy unit alone); a deploy unit's
// words beside its ids, and an OPEN line elsewhere that names it.
func gateFaults(d *planDoc, b *block, prose bool) []string {
	deploy := b.tier == "deploy"
	var out []string
	for _, l := range b.lines {
		if openLine.MatchString(l) {
			out = append(out, "`"+strings.TrimSpace(l)+"` holds nothing, since an OPEN gates no unit: write its question as a developer row before "+b.id+" and name it in "+b.id+"'s line: `Entry: <that row> ticked.`")
			continue
		}
		_, text, ok := strings.Cut(l, "Entry:")
		if t := strings.TrimLeft(l, "-* "); !(ok && strings.HasPrefix(l, "Tier: ") || strings.HasPrefix(t, "Entry:") || strings.HasPrefix(t, "Depends on:")) {
			continue
		} else if !ok {
			text = t
		}
		var ids, fake []string
		words := false
		for _, w := range strings.FieldsFunc(strings.ReplaceAll(text, "Depends on:", " "), func(r rune) bool { return r == ' ' || r == ',' || r == ';' }) {
			switch w = strings.Trim(w, ".:`[]()*'"); {
			case w == "":
			case d.find(w) != nil:
				if !slices.Contains(ids, w) {
					ids = append(ids, w)
				}
			case idShape.MatchString(w):
				fake = append(fake, w)
			case !slices.Contains(gateWords, strings.ToLower(w)):
				words = true
			}
		}
		want := "`Entry: none.`"
		if len(ids) > 0 {
			want = "`Entry: " + strings.Join(ids, " and ") + " ticked.`"
		}
		line := "`" + strings.TrimSpace(l) + "`"
		switch {
		case len(fake) > 0:
			out = append(out, line+" names "+strings.Join(fake, ", ")+", which no block of this doc has, so it holds nothing: write "+want+", and a condition no block holds as a developer row before "+b.id+", named there")
		case len(ids) == 0 && words && (prose || deploy):
			out = append(out, line+" gates in words taco cannot read, so it holds nothing: write `Entry: <the rows it waits for> ticked.`, or `Entry: none.` with the words in Do:")
		case len(ids) > 0 && words && deploy:
			out = append(out, line+" holds a deploy unit by its ids alone, so its other words hold nothing: write "+want+", and a condition no block holds as a developer row before "+b.id+", named there")
		}
	}
	for _, l := range d.opens {
		if deploy && slices.ContainsFunc(strings.Fields(l), func(w string) bool { return strings.Trim(w, ".:`[]()*',;") == b.id }) {
			out = append(out, "`"+strings.TrimSpace(l)+"` names deploy unit "+b.id+", and an OPEN holds nothing: write its question as a developer row before "+b.id+", name that row in "+b.id+"'s Entry: and here instead of "+b.id)
		}
	}
	return out
}

func readPlan(path string) (*planDoc, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	d := &planDoc{refresh: map[string]bool{}}
	var cur *block
	phase, closed := "", false
	for _, l := range strings.Split(string(b), "\n") {
		if strayHead.MatchString(l) {
			d.stray = append(d.stray, l)
		}
		if strings.HasPrefix(l, "## ") && strings.Contains(strings.ToLower(l), "step log") { // record.go's test
			d.steplog = true
		}
		switch {
		case strings.HasPrefix(l, "#### "):
			h := strings.TrimPrefix(l, "#### ")
			id, _, _ := strings.Cut(h, " ")
			cur, closed = &block{id: id, heading: h, phase: phase}, false
			cur.review = reviewMark.MatchString(h)
			cur.closeout = strings.Contains(h, "(the executive)")
			cur.human = strings.Contains(h, "(developer row")
			cur.nb = cur.human && strings.Contains(h, "non-blocking")
			d.blocks = append(d.blocks, cur)
		case strings.HasPrefix(l, "## ") || strings.HasPrefix(l, "### "):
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
		if tickLine.MatchString(l) {
			cur.ticked, cur.tick, closed = l[3] != ' ', true, true
			continue
		}
		cur.lines = append(cur.lines, l)
		if t, ok := strings.CutPrefix(l, "Tier: "); ok {
			t, e, _ := strings.Cut(t, "Entry:")
			cur.tier = strings.Trim(strings.Fields(t + " -")[0], "·")
			cur.entry = strings.TrimSpace(cur.entry + " " + e) // F101: an Entry: line before it stays
		}
		// F56, F101: Entry: on its own line, bulleted or bold, and Depends on:,
		// which holds the same way.
		if t := strings.TrimLeft(l, "-* "); strings.HasPrefix(t, "Entry:") || strings.HasPrefix(t, "Depends on:") {
			_, e, _ := strings.Cut(t, ":")
			cur.entry = strings.TrimSpace(cur.entry + " " + strings.TrimLeft(e, "* "))
		}
		if s, ok := strings.CutPrefix(l, "Session: "); ok {
			cur.skill = strings.Fields(s + " -")[0]
		}
		if t := strings.TrimLeft(l, "-* "); strings.HasPrefix(t, "Tools:") {
			for _, n := range strings.Split(strings.TrimLeft(t[len("Tools:"):], "* "), ",") {
				if n = strings.Trim(n, " `."); n != "" {
					cur.tools = append(cur.tools, n)
				}
			}
		}
		cur.writes = cur.writes || writesRE.MatchString(l)
		cur.done = cur.done || doneLine.MatchString(l)
	}
	return d, nil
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
// before its first ` · `), nil unless each is a block of d (F55: a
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

// unit reports whether b is a unit session (not an executive or developer row).
func (b *block) unit() bool { return !b.closeout && !b.human }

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
	}
	k, msg := renderKickoff(root, c, doc, d, pos[0], *wt)
	if msg != "" {
		return usage(e, "kickoff", msg)
	}
	fmt.Fprint(e.stdout, k)
	return exitOK
}

// renderKickoff is the kickoff for unit (coord-design §4): what CLAUDE.md and
// spawn's appended prompt already say is not repeated (C77); c is the unit's
// checkout, wt the parallel variant (C78).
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
	s = append(s, fmt.Sprintf("You are a `%s` session for %s of %s, in %s (%s); a coordinator session named %s directs it.", b.skillOr(), unit, doc, c, branch, name))
	if sessionMode(root, b.tier) == "plan" {
		s = append(s, fmt.Sprintf("Plan first: your plan file's first line is `Step: %s`; build nothing until the plan is approved.", unit))
	}
	pfx := or(d.prefix)
	switch {
	case wt:
		s = append(s, fmt.Sprintf("Commit `%s %s: …` by name on your unit branch; tick no evidence line; run the full board after your last commit and quote its result line; do not start the next unit.", pfx, unit))
	default:
		where := ""
		if c != root {
			where = " in " + filepath.Base(c)
		}
		s = append(s, fmt.Sprintf("Commit `%s %s: …` by name%s and push; tick no evidence line; run the full board after your last commit and quote its result line; do not start the next unit.", pfx, unit, where))
	}
	if b.review || b.skillOr() == "/settle" {
		base := hd[baseKey(root, c)] // F102: the unit's own repo's
		if base == "" {
			base = or(gitOut(c, "rev-parse", "--short", "HEAD"))
		}
		s = append(s, "Review base "+base+": this unit is a review point.")
	} else {
		s = append(s, "This unit is not a review point: your board and the coordinator's exit check are its review.")
	}
	if rr := ".claude/skills/settle/references/readiness-report.md"; exists(filepath.Join(c, rr)) {
		s = append(s, "Your final message is only the readiness YAML of "+rr+".")
	} else { // F106: a child on its own harness has no such file
		s = append(s, "Your final message is only the readiness YAML, its top-level keys these seven and no other, each left out with nothing to say: verdict ("+strings.ReplaceAll(verdicts, "|", " | ")+"), checks (each command run and its result line), resolved (corrections, widenings, commit shas), blocked_on, deferred, unassessed, next (required off GREEN).")
	}
	return strings.Join(s, "\n") + "\n\n" + strings.Join(b.lines, "\n") + "\n", ""
}

// baseKey is the header key of repo c's review base: base= for this repo,
// base-<child>= for a child's (F102).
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

// kickoffCheck is --check (C79, P33): one FAIL line per miss.
func kickoffCheck(e *env, root string, d *planDoc) int {
	pj := readObj(filepath.Join(root, projectJSON))
	ss := asMap(pj["sessions"])
	hp, _ := prefixOf(root, pj)
	n := 0
	fail := func(u, check, why string) {
		fmt.Fprintf(e.stdout, "FAIL %s %s: %s\n", u, check, why)
		n++
	}
	// F88: what makes a block a block, and what spawn, exit and record
	// would refuse once a session has started or ended.
	switch {
	case d.prefix == "":
		fail("doc", "prefix", "no Commit prefix: line, which taco exit reads: write `Commit prefix: <NAME>` on a line of its own")
	case !exitPrefix.MatchString(d.prefix):
		fail("doc", "prefix", "`"+d.prefix+"` is neither a commit prefix (an upper-case letter, then letters, digits or -) nor a child's name, which taco exit refuses: write `Commit prefix: <NAME>`, NAME upper-case")
	}
	if len(d.blocks) == 0 {
		fail("doc", "blocks", "no unit block: write each unit as a `#### <id> <title>` heading")
	}
	for _, l := range d.stray {
		fail("doc", "heading", "`"+l+"` is not at depth 4: write it `#### <id> <title>`")
	}
	if !d.steplog {
		fail("doc", "step-log", "no `## … Step log` heading, under which taco record writes: add `## Step log`")
	}
	ids := map[string]bool{}
	for _, b := range d.blocks {
		if !unitID.MatchString(b.id) {
			fail(b.id, "id", "`"+b.id+"` is not a step id, which spawn and exit refuse: write `#### <id> <title>`, the id of [A-Za-z0-9._-]")
		} else if ids[b.id] {
			fail(b.id, "id", "a second `#### "+b.id+"` block: give each block its own id")
		}
		ids[b.id] = true
		if !b.ticked && !b.review && reviewSays.MatchString(b.heading) {
			fail(b.id, "review-point", "the heading says review point in a form no reader takes, so no verifier would run: write ` (review point)` or ` (review point; <a note>)`, or say it in other words")
		}
	}
	for _, l := range append(d.parallel, d.serial...) {
		if d.members(l) == nil {
			k, _, _ := strings.Cut(l, ":")
			fail("doc", strings.ToLower(k), "`"+l+"` names something other than this doc's block ids, so taco next reads no order from it: name only ids before its first ` · ` (groups.md §1), or drop the line")
		}
	}
	// F63: a Serial: line against doc order deadlocks its members in taco next.
	for _, l := range d.serial {
		at := -1
		for _, id := range d.members(l) {
			i := slices.IndexFunc(d.blocks, func(b *block) bool { return b.id == id })
			if i < at {
				fail("doc", "serial", "`"+l+"` puts "+id+" after a row the doc places later, so neither starts: list its members in doc order")
				break
			}
			at = i
		}
	}
	// F101: an Entry: or Depends on: id holds its row until ticked, so one
	// naming a later row (K.1's 'before Y.1') holds it forever.
	for i, b := range d.blocks {
		for _, o := range entryIDs(d, b) {
			if b.ticked || slices.Index(d.blocks, o) < i {
				continue
			}
			line := ""
			for _, l := range b.lines {
				if line == "" && (strings.Contains(l, "Entry:") || strings.Contains(l, "Depends on:")) && strings.Contains(l, o.id) {
					line = strings.TrimSpace(l)
				}
			}
			fail(b.id, "entry", "`"+line+"` names "+o.id+", a row after "+b.id+", so taco next never starts "+b.id+": name only earlier rows, and say an order in words without the id")
		}
	}
	for _, b := range d.blocks {
		if !b.ticked {
			for _, f := range gateFaults(d, b, true) {
				fail(b.id, "gate", f)
			}
		}
	}
	toolsWarn(e, root, d)
	last := map[string]*block{}
	for _, b := range d.blocks {
		if !b.unit() {
			continue
		}
		last[b.phase] = b
		if b.ticked {
			continue
		}
		if !b.writes {
			fail(b.id, "writes", "no Writes: line: write `Writes: <paths>` at column 0 or as a `- **Writes:**` bullet")
		}
		if !b.done {
			fail(b.id, "done", "no Done: line: write `Done: <what is measured>`")
		}
		if !b.tick {
			fail(b.id, "tick", "no \"- [ ] `evidence:`\" line, which taco record ticks: write it as the block's last line")
		}
		if nm := slugOf(hp + "-" + b.id); hp != "" && unitID.MatchString(b.id) && !agentName.MatchString(nm) {
			fail(b.id, "name", "`"+nm+"` is over 32 characters, which spawn refuses: shorten the id")
		}
		if _, ok := ss[b.tier]; !slices.Contains(unitTiers, b.tier) {
			fail(b.id, "tier", fmt.Sprintf("Tier: `%s` is not a unit tier, which spawn refuses: write `Tier: common` (one of %s)", b.tier, strings.Join(unitTiers, " ")))
		} else if !ok {
			fail(b.id, "tier", fmt.Sprintf("Tier: `%s` is not a sessions role in %s: add it there, or write another Tier:", b.tier, projectJSON))
		}
		// F88, F73: a path is a backticked token whose first part is a
		// folder of this repo, off Writes: and Done: (a file to come) and
		// not a ref git resolves.
		var seen []string
		for _, l := range b.lines {
			if writesRE.MatchString(l) || doneLine.MatchString(l) {
				continue
			}
			for _, m := range backticked.FindAllString(l, -1) {
				p := strings.Trim(m, "`")
				top, _, ok := strings.Cut(p, "/")
				if !ok || top == "" || top == ".." || slices.Contains(seen, p) {
					continue
				}
				seen = append(seen, p)
				if !isDir(filepath.Join(root, top)) || exists(filepath.Join(root, p)) {
					continue
				}
				if _, err := git(root, "rev-parse", "-q", "--verify", p); err == nil {
					continue
				}
				fail(b.id, "path", "`"+p+"` does not exist from "+root+": name a path that exists, or drop its backticks")
			}
		}
		if b.skillOr() == "/settle" && !b.review {
			fail(b.id, "review-point", "a /settle unit is not a review point: add ` (review point)` to its heading")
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
