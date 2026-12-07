package corpus

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// NotCitations is the full list of what the citation check never reports, in
// one place; docspec.citation-grammar points here.
const NotCitations = `A citation starts with a doc key: the key= of docs/toc.md's head block or of
a document it lists. Span ids, item anchors and keyed rows (span#key) resolve
against docs/spec-lock.json; docs/decisions.md is history, so a retired id
still resolves there. A bare section ordinal (§N) must match a form the
document's head declares in local-refs and resolve to a heading, unless a
resolvable id accompanies it on the line.

Not a citation, and never reported:
  - text inside fenced code blocks
  - span/item annotation lines (parsed structurally instead, so a keys=
    range such as ` + "`Term:Corpus..Readiness verdict`" + ` is never mistaken for one)
  - placeholder and glob forms: docspec.<slug>, docspec.class.*
  - paths: a token ending .md, .json, .sh, .yaml, .ts or .py, docs/toc.md,
    and a dotfile segment such as .env.prod.example, whose tail could read
    as a doc key plus a plausible slug. The test is a / or . immediately
    before the token, so a citation glued to a period with no space after
    it is missed: write the space
  - any line carrying the marker <!-- xref: example -->

The form gates are docspec.gates (taco describe --span docspec.gates).`

// Check is what the citations or the gates found. Log holds the counts.
type Check struct {
	Findings, Warnings, Log []string
}

func (c *Check) fail(where, msg string) { c.Findings = append(c.Findings, where+": "+msg) }

func rel(root, p string) string {
	if x, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(x, "..") {
		return x
	}
	return p
}

// lockIndex is what a check reads from the lock.
type lockIndex struct {
	spans    *Obj
	items    map[string]any
	keys     map[string]bool
	retired  map[string]bool
	replaced map[string]string
}

func indexLock(lock *Obj) lockIndex {
	x := lockIndex{spans: lock.obj("spans"), keys: map[string]bool{}, retired: map[string]bool{}, replaced: map[string]string{}}
	if x.spans == nil {
		x.spans = &Obj{}
	}
	x.items = itemHashes(x.spans)
	for _, id := range x.spans.Keys() {
		for _, k := range x.spans.obj(id).obj("keys").Keys() {
			x.keys[id+"#"+k] = true
		}
	}
	ts, _ := lock.Get("tombstones")
	list, _ := ts.([]any)
	for _, t := range list {
		switch v := t.(type) {
		case string:
			x.retired[v] = true
		case *Obj:
			id, _ := v.str("id")
			x.retired[id] = true
			if r, ok := v.str("replaced_by"); ok {
				x.replaced[id] = r
			}
		}
	}
	return x
}

func (x lockIndex) isSpan(id string) bool { _, ok := x.spans.Get(id); return ok }
func (x lockIndex) isItem(id string) bool { _, ok := x.items[id]; return ok }

func (x lockIndex) resolve(token string) bool {
	base, key, ok := strings.Cut(token, "#")
	if ok {
		return x.keys[base+"#"+key]
	}
	return x.isSpan(base) || x.isItem(base)
}

var keyedTailRE = regexp.MustCompile(`^#([A-Za-z0-9 ._/-]+)`)

// Token is one citation on a line.
type Token struct {
	Text string
	Col  int
}

// citeRE is the grammar: a doc key, a dot, a slug; nil when there are no keys.
func citeRE(root string) *regexp.Regexp { return citeREOf(DocKeys(root)) }

func citeREOf(keys []string) *regexp.Regexp {
	if len(keys) == 0 {
		return nil
	}
	q := make([]string, len(keys))
	for i, k := range keys {
		q[i] = regexp.QuoteMeta(k)
	}
	return regexp.MustCompile(`\b(?:` + strings.Join(q, "|") + `)\.[A-Za-z0-9._-]+`)
}

// CitationTokens is the citation grammar over one prose line, its
// exemptions applied (NotCitations).
func CitationTokens(rx *regexp.Regexp, line string) []Token {
	if rx == nil {
		return nil
	}
	line = annotationRE.ReplaceAllLiteralString(line, " ")
	var out []Token
	for _, m := range rx.FindAllStringIndex(line, -1) {
		token := line[m[0]:m[1]]
		trailing := len(token) - len(strings.TrimRight(token, "."))
		tail := line[m[1]-trailing:]
		if strings.HasPrefix(tail, ".<") || strings.HasPrefix(tail, ".*") {
			continue
		}
		path := false
		for _, ext := range []string{".md", ".json", ".sh", ".yaml", ".ts", ".py"} {
			path = path || strings.HasSuffix(token, ext)
		}
		before := strings.TrimRight(line[:m[0]], "`")
		if path || strings.HasSuffix(before, "/") || strings.HasSuffix(before, ".") {
			continue
		}
		token = strings.TrimRight(token, ".,;:)")
		if km := keyedTailRE.FindStringSubmatch(line[m[1]:]); km != nil {
			token += "#" + strings.TrimRight(strip(km[1]), "`.,;:)")
		}
		out = append(out, Token{token, m[0] + 1})
	}
	return out
}

var (
	ordinalRE       = regexp.MustCompile(`§(\d+(?:\.\d+)*)`)
	ordHeadingRE    = re(`(?m)^#{2,6}\s+(\d+(?:\.\d+)*)\.?\s`)
	fileQualifierRE = regexp.MustCompile("([A-Za-z0-9-]+\\.md)`?[^`§]{0,4}$")
	rangeFormRE     = regexp.MustCompile(`^([^\d]*)(\d+)\.\.([^\d]*)(\d+)$`)
)

func isLetter(c byte) bool { return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' }

// formToRE compiles one declared local-refs form: N.N, Na, N and n (not
// inside a word) are ordinals; a range form N1..N5 is its prefix and a
// number.
func formToRE(form string) *regexp.Regexp {
	if m := rangeFormRE.FindStringSubmatch(form); m != nil {
		return regexp.MustCompile(regexp.QuoteMeta(m[1]) + `\d+`)
	}
	meta := map[string]string{"N.N": `\d+(?:\.\d+)*`, "Na": `\d+[a-z]`, "N": `\d+`, "n": `\d+`}
	var b strings.Builder
	pos := 0
	for i := 0; i < len(form); {
		matched := ""
		if i == 0 || !isLetter(form[i-1]) {
			for _, alt := range []string{"N.N", "Na", "N", "n"} {
				j := i + len(alt)
				if strings.HasPrefix(form[i:], alt) && (j == len(form) || !isLetter(form[j])) {
					matched = alt
					break
				}
			}
		}
		if matched == "" {
			i++
			continue
		}
		b.WriteString(regexp.QuoteMeta(form[pos:i]) + meta[matched])
		i += len(matched)
		pos = i
	}
	b.WriteString(regexp.QuoteMeta(form[pos:]))
	return regexp.MustCompile(b.String())
}

// headingsOf is the section ordinals a file's headings carry, outside fences.
func headingsOf(path string) map[string]bool {
	out := map[string]bool{}
	text, err := ReadText(path)
	if err != nil {
		return out
	}
	var body []string
	fenced := false
	for _, ln := range splitLines(text) {
		if strings.HasPrefix(lstrip(ln), "```") {
			fenced = !fenced
			continue
		}
		if !fenced {
			body = append(body, ln)
		}
	}
	for _, m := range ordHeadingRE.FindAllStringSubmatch(strings.Join(body, "\n"), -1) {
		out[m[1]] = true
	}
	return out
}

// quotedHeadingRE is a heading cited by its quoted text in a named file:
// `REFERENCE.md` section "User settings", or REFERENCE.md § "User settings".
var quotedHeadingRE = regexp.MustCompile("([A-Za-z0-9_./-]+\\.md)`?\\s+(?:section|§)\\s+[\"“]([^\"”]+)[\"”]")

// headingTexts is the heading texts of file, read beside the citing file and
// then from root, a leading section ordinal also dropped; false when neither
// exists, as a citation of a file outside the project is not checked.
func headingTexts(root, citing, file string) (map[string]bool, bool) {
	text, err := ReadText(filepath.Join(filepath.Dir(citing), file))
	if err != nil {
		if text, err = ReadText(filepath.Join(root, file)); err != nil {
			return nil, false
		}
	}
	out := map[string]bool{}
	fenced := false
	for _, ln := range splitLines(text) {
		if strings.HasPrefix(lstrip(ln), "```") {
			fenced = !fenced
			continue
		}
		if h := strings.TrimLeft(ln, "#"); !fenced && len(h) < len(ln) && strings.HasPrefix(h, " ") {
			h = strings.TrimSpace(h)
			out[h] = true
			if m := ordHeadingRE.FindStringSubmatch("## " + h + " "); m != nil {
				out[strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(h, m[1]), "."))] = true
			}
		}
	}
	return out, true
}

// Citations resolves every citation in the corpus and in extras (paths
// relative to root; a missing one is skipped) against the lock
// (check-xrefs.sh's successor). A dangling mirrors= is the gates', reported once.
func Citations(root string, extras []string) Check {
	var c Check
	lock, err := LoadLock(root)
	if err != nil {
		c.fail(LockPath, err.Error())
		return c
	}
	x := indexLock(lock)
	if x.spans.Len() == 0 {
		c.Log = append(c.Log, "citations SKIP "+LockPath+" has no spans")
		return c
	}
	rx := citeRE(root)
	var targets []string
	for _, f := range CorpusFiles(root, false) {
		targets = append(targets, f.Path)
	}
	for _, e := range extras {
		p := e
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, e)
		}
		if _, err := os.Stat(p); err == nil {
			targets = append(targets, p)
		}
	}

	n := 0
	for _, path := range targets {
		text, err := ReadText(path)
		if err != nil {
			c.fail(rel(root, path), err.Error())
			continue
		}
		for _, pl := range ProseLines(text) {
			where := fmt.Sprintf("%s:%d", rel(root, path), pl.N)
			// decisions.md is dated history: a heading it quotes may since have moved.
			for _, m := range quotedHeadingRE.FindAllStringSubmatch(pl.Text, -1) {
				if filepath.Base(path) == "decisions.md" {
					break
				}
				if file, ok := headingTexts(root, path, m[1]); ok && !file[strings.TrimSpace(m[2])] {
					c.fail(where, fmt.Sprintf("quoted heading %q is no heading in %s", m[2], m[1]))
				}
			}
			for _, t := range CitationTokens(rx, pl.Text) {
				n++
				base, _, keyed := strings.Cut(t.Text, "#")
				// docs/decisions.md is dated history: an entry cites what was
				// live when it landed. A token that never named a span is
				// still a typo.
				if filepath.Base(path) == "decisions.md" {
					if !x.isSpan(base) && !x.isItem(base) && !x.retired[base] {
						c.fail(where, "dangling citation "+base)
					}
					continue
				}
				switch {
				case x.retired[base]:
					msg := "cites retired id " + base
					if r := x.replaced[base]; r != "" {
						msg += "; use " + r
					}
					c.fail(where, msg)
				case !x.resolve(t.Text):
					if keyed && x.isSpan(base) {
						c.fail(where, fmt.Sprintf("keyed row %s does not resolve in %s", t.Text, base))
					} else {
						c.fail(where, "dangling citation "+base)
					}
				}
			}
		}
	}

	// local-refs: a bare section ordinal must be declared and must resolve.
	headings := map[string]map[string]bool{}
	for _, f := range CorpusFiles(root, true) {
		headings[filepath.Base(f.Path)] = headingsOf(f.Path)
	}
	for _, t := range targets {
		if name := filepath.Base(t); strings.HasSuffix(t, ".md") && headings[name] == nil {
			headings[name] = headingsOf(t)
		}
	}
	for _, f := range CorpusFiles(root, false) {
		doc, err := ParseDoc(f.Path)
		if err != nil {
			continue
		}
		name := filepath.Base(f.Path)
		var plain, qualified []*regexp.Regexp
		for _, form := range SplitMulti(doc.Head["local-refs"]) {
			if !strings.Contains(form, "§") {
				continue
			}
			if strings.HasPrefix(lstrip(form), "§") {
				plain = append(plain, formToRE(form))
			} else {
				qualified = append(qualified, formToRE(form))
			}
		}
		reported := map[string]bool{}
		once := func(key string) bool {
			if reported[key] {
				return false
			}
			reported[key] = true
			return true
		}
		text, _ := ReadText(f.Path)
		for _, pl := range ProseLines(text) {
			where := fmt.Sprintf("%s:%d", rel(root, f.Path), pl.N)
			bare := annotationRE.ReplaceAllLiteralString(pl.Text, " ")
			if (strings.HasPrefix(lstrip(bare), "<!--") || strings.HasPrefix(lstrip(bare), "|")) && !strings.Contains(bare, "§") {
				continue
			}
			toks := CitationTokens(rx, pl.Text)
			accDocs := map[string]bool{}
			accompanied := false
			for _, t := range toks {
				base, _, _ := strings.Cut(t.Text, "#")
				if e := x.spans.obj(base); e != nil {
					d, _ := e.str("doc")
					accDocs[d] = true
				}
				accompanied = accompanied || x.resolve(t.Text)
			}
			for _, m := range ordinalRE.FindAllStringSubmatchIndex(bare, -1) {
				ordinal, before := bare[m[2]:m[3]], bare[:m[0]]
				cite := "§" + ordinal
				fq := fileQualifierRE.FindStringSubmatch(before)
				if accompanied {
					cands := map[string]bool{}
					if fq != nil {
						cands[fq[1]] = true
					} else {
						for d := range accDocs {
							cands[d] = true
						}
						cands[name] = true
					}
					var in []string
					hit := false
					for cd := range cands {
						if h, ok := headings[cd]; ok {
							in = append(in, cd)
							hit = hit || h[ordinal]
						}
					}
					if len(in) == 0 || hit {
						continue
					}
					sort.Strings(in)
					if once("dangling\x00" + cite + "\x00" + strings.Join(in, ",")) {
						c.fail(where, fmt.Sprintf("section ordinal %s resolves to no heading in %s", cite, strings.Join(in, ", ")))
					}
					continue
				}
				legal := false
				for _, q := range qualified {
					legal = legal || q.MatchString(before+cite)
				}
				if legal {
					continue
				}
				target := name
				if fq != nil {
					target = fq[1]
				}
				if len(plain) == 0 && target == name {
					if once("undeclared\x00" + cite) {
						c.fail(where, "cites "+cite+" but the head declares no local-refs form for a bare section ordinal")
					}
					continue
				}
				h, ok := headings[target]
				if !ok || h[ordinal] {
					continue
				}
				in := ""
				if target != name {
					in = " in " + target
				}
				if once("dangling\x00" + cite + "\x00" + target) {
					c.fail(where, "section ordinal "+cite+" resolves to no heading"+in)
				}
			}
		}
	}
	c.Log = append(c.Log, fmt.Sprintf("citations=%d spans=%d items=%d keys=%d", n, x.spans.Len(), len(x.items), len(x.keys)))
	return c
}

var (
	normativeRE = regexp.MustCompile(`(?i)\b(must not|must|never|forbidden|may not|mandatory|is required|are required)\b`)
	spanIDRE    = regexp.MustCompile(`^[a-z][a-z0-9]*(?:\.[a-zA-Z0-9-]+)+$`)
	h2RE        = re(`^##\s+\S`)
	h3RE        = re(`^###\s+\S`)
	h3OrdinalRE = re(`^###\s+(\d+(?:\.\d+)*)\.?\s`)
	classes     = map[string]bool{"catalog": true, "reference": true, "guideline": true, "mechanics": true, "glossary": true, "index": true}
	// defers and glossary are optional: a doc may have neither.
	requiredHead = []string{"key", "class", "owns", "wins"}
	citingGlobs  = []string{"docs/*.md", "CLAUDE.md", "README.md", ".claude/*.md", ".claude/rules/*.md",
		".claude/skills/*/*.md", ".claude/skills/*/references/*.md", "work/*.md"}
)

// ordinalsCitedOutside is every §N.N in a citing file other than target.
func ordinalsCitedOutside(root, target string) map[string]bool {
	out := map[string]bool{}
	for _, g := range citingGlobs {
		ms, _ := filepath.Glob(filepath.Join(root, g))
		for _, p := range ms {
			if p == target {
				continue
			}
			if t, err := ReadText(p); err == nil {
				for _, m := range ordinalRE.FindAllStringSubmatch(t, -1) {
					out[m[1]] = true
				}
			}
		}
	}
	return out
}

func words(s string) int { return len(strings.FieldsFunc(s, isSpace)) }

// Gates runs the form gates of docspec.gates over the files docs/toc.md
// lists (check-doc-form.sh less Protected structure, which nothing reads).
func Gates(root string) Check {
	var c Check
	files := CorpusFiles(root, false)
	if len(files) == 0 {
		c.Log = append(c.Log, "form SKIP no corpus files listed in docs/toc.md")
		return c
	}
	lock, _ := LoadLock(root)
	x := indexLock(lock)
	tocLines := map[string]int{}
	for _, r := range TocRows(root) {
		tocLines[r.File] = r.Line
	}
	areas := Areas(root)
	if areas == nil {
		c.fail(".claude/project.json", "`corpus.areas` is absent or not a list of strings; the Areas validity gate reads it")
	}
	invariants, haveInv := InvariantNames(root)

	seen, owners, gapSlugs := map[string]string{}, map[string]string{}, map[string]string{}
	served := map[string]bool{}
	nSpans := 0
	for _, f := range files {
		r := rel(root, f.Path)
		doc, err := ParseDoc(f.Path)
		if err != nil {
			c.fail(r, err.Error())
			continue
		}
		name := filepath.Base(f.Path)
		cls := f.Class
		if doc.Head != nil && doc.Head["class"] != "" {
			cls = doc.Head["class"]
		}

		// Head present
		if doc.Head == nil {
			c.fail(r+":1", "no head block (docs/doc-spec.md §5)")
		} else {
			for _, field := range requiredHead {
				if _, ok := doc.Head[field]; !ok {
					c.fail(r+":1", "head block missing required field `"+field+"`")
				}
			}
			if !classes[cls] {
				c.fail(r+":1", fmt.Sprintf("class `%s` is not one of catalog, glossary, guideline, index, mechanics, reference (docs/doc-spec.md §3)", cls))
			}
			if f.Class != cls {
				line := tocLines[name]
				if line == 0 {
					line = 1
				}
				c.fail(fmt.Sprintf("docs/toc.md:%d", line), fmt.Sprintf("%s: class column says `%s`, but the head block declares `%s`", name, f.Class, cls))
			}
		}

		// Span coverage, and a mechanics H3 cited from outside its file.
		var cited map[string]bool
		fenced := false
		lines := doc.Lines
		for i, line := range lines {
			if strings.HasPrefix(lstrip(line), "```") {
				fenced = !fenced
				continue
			}
			next := ""
			if i+1 < len(lines) {
				next = lines[i+1]
			}
			if !fenced && cls == "mechanics" && h3RE.MatchString(line) {
				if m := h3OrdinalRE.FindStringSubmatch(line); m != nil && !strings.Contains(next, "span id=") {
					if cited == nil {
						cited = ordinalsCitedOutside(root, f.Path)
					}
					if cited[m[1]] {
						c.fail(fmt.Sprintf("%s:%d", r, i+1), fmt.Sprintf("H3 §%s is cited from outside this file but carries no span annotation (docs/doc-spec.md §10.5): %s", m[1], trunc(strip(line), 50)))
					}
				}
			}
			if fenced || !h2RE.MatchString(line) {
				continue
			}
			if !strings.Contains(next, "span id=") {
				c.fail(fmt.Sprintf("%s:%d", r, i+1), "H2 has no span annotation: "+trunc(strip(line), 60))
			}
		}

		// Document cap
		if hard := DocCaps[cls]; hard > 0 && len(lines) > hard {
			c.fail(r+":1", fmt.Sprintf("%d lines exceeds the %s whole-document cap of %d; replace an inline definition with a pointer to the span that owns the fact (§9), never cut content", len(lines), cls, hard))
		}

		caps := SpanCaps[cls]
		key := ""
		if doc.Head != nil {
			key = doc.Head["key"]
		}
		for _, s := range doc.Spans {
			nSpans++
			where := fmt.Sprintf("%s:%d", r, s.AnnotLine)
			// Id integrity
			if first, dup := seen[s.ID]; dup {
				c.fail(where, fmt.Sprintf("duplicate span id %s (also at %s)", s.ID, first))
			}
			seen[s.ID] = where
			if x.retired[s.ID] {
				c.fail(where, "span id "+s.ID+" is retired and must never be reused")
			}
			if key != "" && !strings.HasPrefix(s.ID, key+".") {
				c.fail(where, fmt.Sprintf("id %s does not match the document key `%s`", s.ID, key))
			}
			if !spanIDRE.MatchString(s.ID) {
				c.fail(where, "id "+s.ID+" is not <doc-key>.<slug>[.<slug>]")
			}
			// Claim present
			claim := s.Fields["claim"]
			if claim == "" {
				c.fail(where, s.ID+": no claim")
			} else if w := words(claim); w > 30 {
				c.fail(where, fmt.Sprintf("%s: claim is %d words, cap 30", s.ID, w))
			}
			// Span cap
			if n := len(s.Lines); caps[1] > 0 && n > caps[1] {
				c.fail(where, fmt.Sprintf("%s: %d lines exceeds the %s hard cap of %d; add child spans at the next heading level", s.ID, n, cls, caps[1]))
			} else if caps[0] > 0 && n > caps[0] {
				c.Warnings = append(c.Warnings, fmt.Sprintf("%s: %s: %d lines over the %s soft cap of %d", where, s.ID, n, cls, caps[0]))
			}
			// Areas validity
			raw, ok := s.Fields["areas"]
			switch {
			case !ok:
				c.fail(where, s.ID+": no areas field (use an em dash for none)")
			case strip(raw) == "":
				c.fail(where, s.ID+": areas is empty; write an em dash for none")
			case areas != nil:
				for _, a := range SplitMulti(raw) {
					if !contains(areas, a) {
						c.fail(where, fmt.Sprintf("%s: areas names `%s`, not one of %s | —", s.ID, a, strings.Join(areas, " | ")))
					}
				}
			}
			for _, field := range []string{"n", "load", "skip"} {
				if _, ok := s.Fields[field]; !ok {
					c.fail(where, fmt.Sprintf("%s: no %s field (use an em dash for none)", s.ID, field))
				}
			}
			// Ownership
			owns := SplitMulti(s.Fields["owns"])
			for _, fact := range owns {
				k := strings.ToLower(strip(fact))
				if o, ok := owners[k]; ok {
					c.fail(where, fmt.Sprintf("%s: owns `%s`, already owned by %s", s.ID, fact, o))
				} else {
					owners[k] = s.ID
				}
			}
			nGates := SplitMulti(s.Fields["n"])
			mirrors := SplitMulti(s.Fields["mirrors"])
			if len(owns) == 0 && len(nGates) == 0 && len(mirrors) == 0 &&
				normativeRE.MatchString(StripAnnotations(strings.Join(s.Lines, "\n"))) {
				c.fail(where, s.ID+": states a binding rule but attributes it to nothing — declare `owns`, cite an invariant in `n`, or name the source in `mirrors` (§8 rule 3)")
			}
			// Invariant names
			for _, nm := range nGates {
				served[nm] = true
				if haveInv && !contains(invariants, nm) {
					c.fail(where, fmt.Sprintf("%s: n names `%s`, not an invariant on CLAUDE.md's Invariants line", s.ID, nm))
				}
			}
			// Mirror currency: the one report of a dangling mirror.
			recorded := x.spans.obj(s.ID).obj("mirrors_hash")
			for _, t := range mirrors {
				var current any
				if e := x.spans.obj(t); e != nil {
					current, _ = e.Get("hash")
				} else if h, ok := x.items[t]; ok {
					current = h
				} else {
					c.fail(where, fmt.Sprintf("%s: mirrors %s, which resolves to no span or item anchor", s.ID, t))
					continue
				}
				if at, _ := recorded.Get(t); at != nil && !equal(at, current) {
					c.fail(where, fmt.Sprintf("%s: mirror is stale — %s moved since this span last changed; refresh the mirrored content", s.ID, t))
				}
			}
			// Keyed rows
			if decl := s.Fields["keys"]; decl != "" {
				col, declared, hasColon := strings.Cut(decl, ":")
				if !hasColon || !strings.Contains(decl, "..") {
					c.fail(where, fmt.Sprintf("%s: keys=%s is not <column>:<first>..<last>", s.ID, pyRepr(decl)))
				} else {
					first, last, _ := strings.Cut(declared, "..")
					rows := s.KeyedRows().Keys()
					switch {
					case len(rows) == 0:
						c.fail(where, fmt.Sprintf("%s: keys names column `%s`, which matches no table header in this span; the declaration harvests no rows", s.ID, strip(col)))
					case strip(first) != rows[0] || strip(last) != rows[len(rows)-1]:
						c.fail(where, fmt.Sprintf("%s: keys declares `%s`..`%s` but the `%s` column runs `%s`..`%s`", s.ID, strip(first), strip(last), strip(col), rows[0], rows[len(rows)-1]))
					}
				}
			}
		}

		// Gap markers
		text, _ := ReadText(f.Path)
		for _, g := range Gaps(text) {
			where := fmt.Sprintf("%s:%d", r, g.Line)
			switch {
			case g.Problem != "":
				c.fail(where, g.Problem)
			case gapSlugs[g.Slug] != "":
				c.fail(where, fmt.Sprintf("duplicate gap slug %s (also %s)", g.Slug, gapSlugs[g.Slug]))
			default:
				gapSlugs[g.Slug] = where
			}
		}
	}
	for _, nm := range invariants {
		if !served[nm] {
			c.fail("CLAUDE.md:1", "invariant `"+nm+"` is served by no span's n=")
		}
	}
	c.Log = append(c.Log, fmt.Sprintf("files=%d spans=%d owned-facts=%d", len(files), nSpans, len(owners)))
	return c
}

// trunc is Python's s[:n], by characters.
func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// pyRepr is Python's repr of a str holding no quote of either kind or a
// backslash, the only kind an annotation value can hold.
func pyRepr(s string) string {
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `\'`) + "'"
}
