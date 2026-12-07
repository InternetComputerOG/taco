package corpus

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// The describe modes (REFERENCE.md Corpus): read-only answers from the lock and the
// parser, printed to w. A non-empty err is the message for stderr; code is
// the exit (0 resolved, 1 --ask found nothing, 2 no such target).

func or(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func strs(v any) []string {
	var out []string
	if xs, ok := v.([]any); ok {
		for _, x := range xs {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func field(rec *Obj, k string) string { s, _ := rec.str(k); return s }

func num(rec *Obj, k string) string {
	v, _ := rec.Get(k)
	if v == nil {
		return "None"
	}
	return fmt.Sprint(v)
}

func lockOrErr(root string) (*Obj, *Obj, string) {
	lock, err := LoadLock(root)
	if err != nil {
		return nil, nil, LockPath + ": " + err.Error()
	}
	spans := lock.obj("spans")
	if spans.Len() == 0 {
		return nil, nil, LockPath + " is missing or empty; run taco corpus"
	}
	return lock, spans, ""
}

// DescribeGaps prints every well-formed gap marker under target (a file or folder
// from root; "" for every file docs/toc.md lists), one line each.
func DescribeGaps(root, target string, w io.Writer) (int, string) {
	var paths []string
	if target == "" {
		for _, f := range CorpusFiles(root, false) {
			paths = append(paths, f.Path)
		}
	} else {
		t := target
		if !filepath.IsAbs(t) {
			t = filepath.Join(root, t)
		}
		st, err := os.Stat(t)
		if err != nil {
			return 2, "no file or directory " + target
		}
		if !st.IsDir() {
			paths = []string{t}
		} else {
			filepath.WalkDir(t, func(p string, d os.DirEntry, err error) error {
				if err == nil && !d.IsDir() && strings.HasSuffix(p, ".md") {
					paths = append(paths, p)
				}
				return nil
			})
			sort.Strings(paths)
		}
	}
	n := 0
	for _, p := range paths {
		text, err := ReadText(p)
		if err != nil {
			continue
		}
		for _, g := range Gaps(text) {
			if g.Problem == "" {
				n++
				fmt.Fprintf(w, "%s:%d %s %s\n", rel(root, p), g.Line, g.Slug, g.ClosesBy)
			}
		}
	}
	fmt.Fprintf(w, "status: %d gap(s)\n", n)
	return 0, ""
}

// DescribeRoute prints one line per span of one document: id, location,
// load, skip.
func DescribeRoute(root, target string, w io.Writer) (int, string) {
	lock, spans, msg := lockOrErr(root)
	if msg != "" {
		return 2, msg
	}
	keys := map[string]string{}
	var keyList []string
	names := map[string]bool{}
	for _, sid := range spans.Keys() {
		doc := field(spans.obj(sid), "doc")
		names[doc] = true
		k, _, _ := strings.Cut(sid, ".")
		if _, ok := keys[k]; !ok {
			keys[k] = doc
			keyList = append(keyList, k)
		}
	}
	want := keys[target]
	if want == "" {
		want = keys[strings.TrimRight(target, ".")]
	}
	if want == "" {
		stem := filepath.Base(target)
		var sorted []string
		for n := range names {
			sorted = append(sorted, n)
		}
		sort.Strings(sorted)
		for _, n := range sorted {
			if stem == n || stem == strings.TrimSuffix(n, ".md") {
				want = n
				break
			}
		}
	}
	if want == "" {
		sort.Strings(keyList)
		return 2, fmt.Sprintf("no corpus document for `%s`. Doc keys: %s", target, strings.Join(keyList, ", "))
	}
	type row struct {
		line int
		sid  string
		rec  *Obj
	}
	var rows []row
	for _, sid := range spans.Keys() {
		rec := spans.obj(sid)
		if field(rec, "doc") == want {
			var n int
			fmt.Sscan(num(rec, "line"), &n)
			rows = append(rows, row{n, sid, rec})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].line != rows[j].line {
			return rows[i].line < rows[j].line
		}
		return rows[i].sid < rows[j].sid
	})
	fmt.Fprintf(w, "%s · %d spans · corpus rev %s\n", want, len(rows), num(lock, "rev"))
	for _, r := range rows {
		line := fmt.Sprintf("  %s  %s:%d  %s", r.sid, want, r.line, or(field(r.rec, "load")))
		if skip := field(r.rec, "skip"); skip != "" && skip != "—" {
			line += "  | skip: " + skip
		}
		fmt.Fprintln(w, line)
	}
	return 0, ""
}

// DescribeSpan prints one span's header, staleness warnings, fields and
// body, the body read from the document rather than the lock.
func DescribeSpan(root, target string, w io.Writer) (int, string) {
	lock, spans, msg := lockOrErr(root)
	if msg != "" {
		return 2, msg
	}
	rec := spans.obj(target)
	if rec == nil {
		if ts, ok := lock.Get("tombstones"); ok {
			list, _ := ts.([]any)
			for _, t := range list {
				tid, repl := "", ""
				switch x := t.(type) {
				case string:
					tid = x
				case *Obj:
					tid, repl = field(x, "id"), field(x, "replaced_by")
				}
				if tid == target {
					m := target + " is retired"
					if repl != "" {
						m += "; replaced by " + repl
					}
					return 2, m + ". A citation to a retired id is fixed at the citation (docspec.span-ids)."
				}
			}
		}
		for _, sid := range spans.Keys() {
			if _, ok := spans.obj(sid).obj("items").Get(target); ok {
				return 2, fmt.Sprintf("%s is an item anchor in span %s, not a span; an item is a hash sub-unit and is not independently loadable (docspec.item-anchors). Run: taco describe --span %s", target, sid, sid)
			}
		}
		sid, key, _ := strings.Cut(target, "#")
		if _, ok := spans.obj(sid).obj("keys").Get(key); ok {
			return 2, fmt.Sprintf("%s is a keyed row of span %s, not a span; a row is read in its span. Run: taco describe --span %s", target, sid, sid)
		}
		return 2, fmt.Sprintf("no span `%s` in %s", target, LockPath)
	}
	doc := field(rec, "doc")
	d, err := ParseDoc(filepath.Join(root, "docs", doc))
	var span *Span
	if err == nil {
		for _, s := range d.Spans {
			if s.ID == target {
				span = s
				break
			}
		}
	}
	if span == nil {
		return 2, fmt.Sprintf("%s is in the lock but not in %s; run taco corpus", target, doc)
	}
	fmt.Fprintf(w, "%s · docs/%s:%d-%d · class %s · corpus rev %s\n", target, doc, span.Start, span.End, field(rec, "class"), num(lock, "rev"))
	if l := num(rec, "line"); l != fmt.Sprint(span.Start) {
		fmt.Fprintf(w, "stale index: %s records line %s for this span; the document has it at %d. The body below is the document's. Run taco corpus.\n", LockPath, l, span.Start)
	}
	if span.Hash() != field(rec, "hash") {
		fmt.Fprintf(w, "stale index: this span's body no longer matches the hash %s records for it; run taco corpus.\n", LockPath)
	}
	areas, _ := rec.Get("areas")
	owns, _ := rec.Get("owns")
	fmt.Fprintf(w, "claim: %s\n", or(field(rec, "claim")))
	fmt.Fprintf(w, "areas: %s\n", or(strings.Join(strs(areas), " · ")))
	fmt.Fprintf(w, "load:  %s\n", or(field(rec, "load")))
	fmt.Fprintf(w, "skip:  %s\n", or(field(rec, "skip")))
	fmt.Fprintf(w, "owns:  %s\n", or(strings.Join(strs(owns), " · ")))
	if m := field(rec, "mirrors"); m != "" {
		fmt.Fprintf(w, "mirrors: %s\n", m)
	}
	fmt.Fprintln(w, "---")
	// The annotation's fields are above; item anchors stay, being addresses.
	for _, line := range span.Lines {
		if !strings.HasPrefix(lstrip(line), "<!-- span id=") {
			fmt.Fprintln(w, line)
		}
	}
	return 0, ""
}

// DescribeAsk searches the lock's index fields, docs/decisions.md and
// work/ledger.md, case-insensitively, and prints located candidates.
func DescribeAsk(root, target string, w io.Writer) int {
	lock, _ := LoadLock(root)
	spans := lock.obj("spans")
	words := strings.Fields(strings.ToLower(target))
	// holds is how many of the query's words hay holds, in any order.
	holds := func(hay string) int {
		hay, n := strings.ToLower(hay), 0
		for _, w := range words {
			if strings.Contains(hay, w) {
				n++
			}
		}
		return n
	}
	type hit struct {
		address, kind, where string
		ctx                  []string
		n                    int
	}
	var hits []hit
	for _, sid := range spans.Keys() {
		rec := spans.obj(sid)
		areas, _ := rec.Get("areas")
		owns, _ := rec.Get("owns")
		hay := (fmt.Sprintf("%s %s %s %s %s %s %s", sid, field(rec, "doc"), field(rec, "claim"),
			strings.Join(strs(areas), " "), field(rec, "load"), field(rec, "skip"), strings.Join(strs(owns), " ")))
		if n := holds(hay); n > 0 {
			hits = append(hits, hit{sid, "span", fmt.Sprintf("docs/%s:%s", field(rec, "doc"), num(rec, "line")),
				[]string{"claim: " + or(field(rec, "claim"))}, n})
		}
		items := append([]string(nil), rec.obj("items").Keys()...)
		sort.Strings(items)
		for _, it := range items {
			if n := holds(it); n > 0 {
				hits = append(hits, hit{it, "item anchor", fmt.Sprintf("docs/%s (span %s)", field(rec, "doc"), sid),
					[]string{"an item is a hash sub-unit; run: taco describe --span " + sid}, n})
			}
		}
	}
	// The records are searched line by line: they are not corpus.
	for _, rp := range []string{"docs/decisions.md", "work/ledger.md"} {
		text, err := ReadText(filepath.Join(root, rp))
		if err != nil {
			continue
		}
		for i, line := range splitLines(text) {
			if n := holds(line); n > 0 {
				s := strip(line)
				if r := []rune(s); len(r) > 200 {
					s = rstrip(string(r[:200])) + " …"
				}
				hits = append(hits, hit{rp, "record line", fmt.Sprintf("%s:%d", rp, i+1), []string{s}, n})
			}
		}
	}
	// A candidate holds every word; where none does, the nearest ones, holding
	// the most words and more than half of them, stand with the count named.
	best := 0
	for _, h := range hits {
		best = max(best, h.n)
	}
	kept := hits[:0]
	for _, h := range hits {
		if h.n == best && 2*best > len(words) {
			kept = append(kept, h)
		}
	}
	hits = kept
	if len(hits) == 0 {
		fmt.Fprintf(w, "no match for %s\n", pyRepr(target))
		return 1
	}
	const max = 30
	for i, h := range hits {
		if i == max {
			fmt.Fprintf(w, "… %d further candidates not shown; narrow the query\n", len(hits)-max)
			break
		}
		fmt.Fprintf(w, "%s · %s · %s\n", h.address, h.kind, h.where)
		for _, c := range h.ctx {
			fmt.Fprintln(w, "  "+c)
		}
	}
	if _, exact := spans.Get(target); exact {
		fmt.Fprintf(w, "status: exact span id · resolved from the index; read it with taco describe --span %s\n", target)
	} else if best < len(words) {
		fmt.Fprintf(w, "status: %d candidate(s), each holding %d of the %d words · located, not verified — read one with taco describe --span <id>\n", len(hits), best, len(words))
	} else {
		fmt.Fprintf(w, "status: %d candidate(s) · located, not verified — read one with taco describe --span <id>\n", len(hits))
	}
	return 0
}
