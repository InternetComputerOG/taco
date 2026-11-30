package corpus

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// LockPath is the lock, relative to the root.
const LockPath = "docs/spec-lock.json"

// Obj is a JSON object that keeps its key order, as Python's dict does, so a
// lock round-trips byte for byte. Values are *Obj, []any, string,
// json.Number, bool or nil.
type Obj struct {
	keys []string
	vals map[string]any
}

// Set keeps a repeated key's first position and its last value.
func (o *Obj) Set(k string, v any) {
	if o.vals == nil {
		o.vals = map[string]any{}
	}
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

func (o *Obj) Get(k string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.vals[k]
	return v, ok
}

func (o *Obj) Keys() []string {
	if o == nil {
		return nil
	}
	return o.keys
}

func (o *Obj) Len() int { return len(o.Keys()) }

func (o *Obj) obj(k string) *Obj {
	v, _ := o.Get(k)
	x, _ := v.(*Obj)
	return x
}

func (o *Obj) str(k string) (string, bool) {
	v, _ := o.Get(k)
	s, ok := v.(string)
	return s, ok
}

// decode reads one JSON value with ordered objects.
func decode(b []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	v, err := decodeValue(d)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err == nil {
		return nil, fmt.Errorf("trailing data")
	}
	return v, nil
}

func decodeValue(d *json.Decoder) (any, error) {
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t {
	case json.Delim('{'):
		o := &Obj{vals: map[string]any{}}
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return nil, err
			}
			v, err := decodeValue(d)
			if err != nil {
				return nil, err
			}
			o.Set(k.(string), v)
		}
		_, err := d.Token()
		return o, err
	case json.Delim('['):
		a := []any{}
		for d.More() {
			v, err := decodeValue(d)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		_, err := d.Token()
		return a, err
	}
	return t, nil
}

// Encode writes v as Python's json.dumps(v, indent=2, ensure_ascii=False)
// does, with a final newline.
func Encode(v any) string {
	var b strings.Builder
	encode(&b, v, "")
	b.WriteByte('\n')
	return b.String()
}

func encode(b *strings.Builder, v any, indent string) {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case int:
		b.WriteString(strconv.Itoa(x))
	case json.Number:
		b.WriteString(string(x))
	case string:
		encodeString(b, x)
	case []string:
		a := make([]any, len(x))
		for i, s := range x {
			a[i] = s
		}
		encode(b, a, indent)
	case []any:
		if len(x) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("[")
		for i, e := range x {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("\n" + indent + "  ")
			encode(b, e, indent+"  ")
		}
		b.WriteString("\n" + indent + "]")
	case *Obj:
		if x.Len() == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteString("{")
		for i, k := range x.keys {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("\n" + indent + "  ")
			encodeString(b, k)
			b.WriteString(": ")
			encode(b, x.vals[k], indent+"  ")
		}
		b.WriteString("\n" + indent + "}")
	default:
		panic(fmt.Sprintf("corpus: cannot encode %T", v))
	}
}

func encodeString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

// equal is Python's == over decoded JSON: objects ignore key order.
func equal(a, b any) bool {
	return canon(a) == canon(b)
}

// canon is a key-sorted compact encoding, the equality equal uses.
func canon(v any) string {
	var b strings.Builder
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case *Obj:
			keys := append([]string(nil), x.Keys()...)
			sort.Strings(keys)
			b.WriteString("{")
			for _, k := range keys {
				encodeString(&b, k)
				b.WriteString(":")
				walk(x.vals[k])
				b.WriteString(",")
			}
			b.WriteString("}")
		case []any:
			b.WriteString("[")
			for _, e := range x {
				walk(e)
				b.WriteString(",")
			}
			b.WriteString("]")
		case []string:
			b.WriteString("[")
			for _, e := range x {
				encodeString(&b, e)
				b.WriteString(",")
			}
			b.WriteString("]")
		case int:
			b.WriteString(strconv.Itoa(x))
		default:
			encode(&b, x, "")
		}
	}
	walk(v)
	return b.String()
}

// fingerprint is what moves the global rev: each span's hash, items and keyed
// rows.
func fingerprint(spans *Obj) map[string]string {
	fp := map[string]string{}
	for _, id := range spans.Keys() {
		e := spans.obj(id)
		h, _ := e.Get("hash")
		s := canon(h)
		for _, sub := range []string{"items", "keys"} {
			o := e.obj(sub)
			ks := append([]string(nil), o.Keys()...)
			sort.Strings(ks)
			s += "\x00"
			for _, k := range ks {
				v, _ := o.Get(k)
				s += k + "\x01" + canon(v) + "\x02"
			}
		}
		fp[id] = s
	}
	return fp
}

func sameFingerprint(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// itemHashes is {item id: hash} across a lock's spans.
func itemHashes(spans *Obj) map[string]any {
	out := map[string]any{}
	for _, id := range spans.Keys() {
		items := spans.obj(id).obj("items")
		for _, iid := range items.Keys() {
			out[iid], _ = items.Get(iid)
		}
	}
	return out
}

// LoadLock reads docs/spec-lock.json; nil with no error when it is absent.
func LoadLock(root string) (*Obj, error) {
	b, err := os.ReadFile(filepath.Join(root, LockPath))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v, err := decode(b)
	if err != nil {
		return nil, fmt.Errorf("not valid JSON: %v", err)
	}
	o, ok := v.(*Obj)
	if !ok {
		return nil, fmt.Errorf("not a JSON object")
	}
	return o, nil
}

// Retire is one --retire pair; New "" records no replacement.
type Retire struct{ Old, New string }

// LockOptions selects the mode: write (the zero value), Check, or a write
// that also refreshes mirrors (Refresh, every mirror when RefreshAll) or
// records replacements (Retire).
type LockOptions struct {
	Check      bool
	RefreshAll bool
	Refresh    []string
	Retire     []Retire
}

// LockResult is what a run found and did. Findings are `path[:line]:
// message` lines; Log holds the detail for the log; Skip is set when there
// is no corpus to hash.
type LockResult struct {
	Rev      int
	Findings []string
	Log      []string
	Skip     string
	Same     bool // the lock already matched: nothing written
}

// UsageError is a mistyped id or pair: reported before the first write.
type UsageError struct{ Msg string }

func (u UsageError) Error() string { return u.Msg }

// Lock regenerates docs/spec-lock.json from the body files docs/toc.md
// lists (hash-specs.sh less the per-document rev, the head and toc writes
// and the generated date: I116, I117).
func Lock(root string, o LockOptions) (LockResult, error) {
	var r LockResult
	files := CorpusFiles(root, false)
	if len(files) == 0 {
		r.Skip = "no corpus files listed in docs/toc.md"
		return r, nil
	}
	lockFile := filepath.Join(root, LockPath)
	relp := func(p string) string {
		if x, err := filepath.Rel(root, p); err == nil {
			return x
		}
		return p
	}
	previous, err := LoadLock(root)
	if err != nil {
		r.Findings = append(r.Findings, LockPath+": "+err.Error())
		return r, nil
	}
	if previous == nil {
		previous = &Obj{}
	}
	prevSpans := previous.obj("spans")
	prevRev := 0
	if v, ok := previous.Get("rev"); ok {
		n, ok := v.(json.Number)
		i, err := strconv.Atoi(string(n))
		if !ok || err != nil {
			r.Findings = append(r.Findings, LockPath+": rev is not an integer")
			return r, nil
		}
		prevRev = i
	}

	spans := &Obj{}
	seen := map[string]string{}
	var docNames []string
	prose := map[string]string{}
	docSpans := map[string]int{}
	for _, f := range files {
		doc, err := ParseDoc(f.Path)
		if err != nil {
			r.Findings = append(r.Findings, relp(f.Path)+": "+err.Error())
			continue
		}
		name := filepath.Base(f.Path)
		if _, ok := prose[name]; !ok {
			docNames = append(docNames, name)
		}
		headEnd := len(doc.Lines)
		if len(doc.Spans) > 0 {
			headEnd = doc.Spans[0].Start - 1
		}
		prose[name] = Sha256(StripAnnotations(strings.Join(doc.Lines[:headEnd], "\n")))
		docSpans[name] = len(doc.Spans)
		if len(doc.Spans) == 0 {
			// Headings without annotations are the form gate's finding; no
			// headings at all is an outline not yet written.
			r.Log = append(r.Log, relp(f.Path)+": no spans; nothing to hash")
		}
		for _, s := range doc.Spans {
			where := fmt.Sprintf("%s:%d", relp(f.Path), s.AnnotLine)
			if first, dup := seen[s.ID]; dup {
				r.Findings = append(r.Findings, fmt.Sprintf("%s: duplicate span id %s (also %s)", where, s.ID, first))
				continue
			}
			seen[s.ID] = where
			e := &Obj{}
			e.Set("doc", name)
			e.Set("class", f.Class)
			e.Set("title", s.Heading)
			e.Set("line", s.Start)
			e.Set("hash", s.Hash())
			e.Set("claim", s.Fields["claim"])
			e.Set("areas", SplitMulti(s.Fields["areas"]))
			e.Set("n_gates", SplitMulti(s.Fields["n"]))
			// The routing pair, outside `hash`: editing it stales nothing.
			e.Set("load", s.Fields["load"])
			e.Set("skip", s.Fields["skip"])
			e.Set("owns", SplitMulti(s.Fields["owns"]))
			if m, ok := s.Fields["mirrors"]; ok && m != "" {
				e.Set("mirrors", m)
			}
			if len(s.Items) > 0 {
				items := &Obj{}
				for _, it := range s.Items {
					items.Set(it.ID, it.Hash())
				}
				e.Set("items", items)
			}
			if rows := s.KeyedRows(); rows.Len() > 0 {
				e.Set("keys", rows)
			}
			spans.Set(s.ID, e)
		}
	}

	// A mistyped id is a usage error, caught before the first write.
	var unknown, notMirroring []string
	refresh := map[string]bool{}
	for _, id := range o.Refresh {
		refresh[id] = true
	}
	for id := range refresh {
		if _, ok := spans.Get(id); !ok {
			unknown = append(unknown, id)
		} else if m, _ := spans.obj(id).str("mirrors"); len(SplitMulti(m)) == 0 {
			notMirroring = append(notMirroring, id)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return r, UsageError{"--refresh-mirrors: not a span id: " + strings.Join(unknown, ", ")}
	}
	if len(notMirroring) > 0 {
		sort.Strings(notMirroring)
		return r, UsageError{"--refresh-mirrors: declares no mirrors=: " + strings.Join(notMirroring, ", ")}
	}
	var badNew []string
	for _, p := range o.Retire {
		if _, ok := spans.Get(p.New); p.New != "" && !ok && !contains(badNew, p.New) {
			badNew = append(badNew, p.New)
		}
	}
	if len(badNew) > 0 {
		sort.Strings(badNew)
		return r, UsageError{"--retire: <new> not a live span id: " + strings.Join(badNew, ", ")}
	}

	// mirrors_hash records the source hash at the last mirror refresh: when
	// the mirroring span's own body changed, or --refresh-mirrors named it.
	items := itemHashes(spans)
	sourceHash := func(t string) any {
		if e := spans.obj(t); e != nil {
			h, _ := e.Get("hash")
			return h
		}
		return items[t]
	}
	for _, id := range spans.Keys() {
		e := spans.obj(id)
		m, _ := e.str("mirrors")
		targets := SplitMulti(m)
		if len(targets) == 0 {
			continue
		}
		prev := prevSpans.obj(id)
		recorded := prev.obj("mirrors_hash")
		ph, _ := prev.Get("hash")
		h, _ := e.Get("hash")
		refreshed := !equal(ph, h)
		if !refreshed && (o.RefreshAll || refresh[id]) {
			refreshed = true
			r.Log = append(r.Log, "refreshed mirror snapshot: "+id)
		}
		mh := &Obj{}
		for _, t := range targets {
			// A recorded null means an earlier run could not resolve it.
			if v, _ := recorded.Get(t); !refreshed && v != nil {
				mh.Set(t, v)
			} else {
				mh.Set(t, sourceHash(t))
			}
		}
		e.Set("mirrors_hash", mh)
	}

	// A retired id is tombstoned, never reused (docspec.span-ids).
	var tombstones []any
	if v, ok := previous.Get("tombstones"); ok {
		tombstones, _ = v.([]any)
	}
	tombstones = append([]any{}, tombstones...)
	known := map[string]bool{}
	for _, t := range tombstones {
		if to, ok := t.(*Obj); ok {
			id, _ := to.str("id")
			known[id] = true
		} else if s, ok := t.(string); ok {
			known[s] = true
		}
	}
	var gone []string
	for _, id := range prevSpans.Keys() {
		if _, ok := spans.Get(id); !ok && !known[id] {
			gone = append(gone, id)
		}
	}
	sort.Strings(gone)
	for _, id := range gone {
		t := &Obj{}
		t.Set("id", id)
		t.Set("retired", time.Now().Format("2006-01-02"))
		doc, _ := prevSpans.obj(id).Get("doc")
		t.Set("doc", doc)
		t.Set("replaced_by", nil)
		tombstones = append(tombstones, t)
	}
	byID := map[string]*Obj{}
	for _, t := range tombstones {
		if to, ok := t.(*Obj); ok {
			id, _ := to.str("id")
			byID[id] = to
		}
	}
	var badOld []string
	for _, p := range o.Retire {
		if byID[p.Old] == nil && !contains(badOld, p.Old) {
			badOld = append(badOld, p.Old)
		}
	}
	if len(badOld) > 0 {
		sort.Strings(badOld)
		return r, UsageError{"--retire: <old> is not a tombstoned id (remove it from its document first): " + strings.Join(badOld, ", ")}
	}
	for _, p := range o.Retire {
		var nv any
		if p.New != "" {
			nv = p.New
		}
		if cur, _ := byID[p.Old].Get("replaced_by"); !equal(cur, nv) {
			byID[p.Old].Set("replaced_by", nv)
			r.Log = append(r.Log, fmt.Sprintf("retired: %s -> %s", p.Old, map[bool]string{true: p.New, false: "(none)"}[p.New != ""]))
		}
	}

	// The global rev moves with any span, item or keyed-row hash, and with a
	// document's head prose (the lines above its first span).
	prevDocs := previous.obj("docs")
	changed := !sameFingerprint(fingerprint(prevSpans), fingerprint(spans))
	for _, n := range docNames {
		if was := prevDocs.obj(n); was != nil {
			// A lock written before head prose was hashed records none.
			if p, ok := was.Get("prose"); ok && !equal(p, prose[n]) {
				changed = true
			}
		}
	}
	r.Rev = prevRev
	if changed {
		r.Rev = prevRev + 1
	}

	sort.Strings(docNames)
	docs := &Obj{}
	for _, n := range docNames {
		d := &Obj{}
		d.Set("spans", docSpans[n])
		d.Set("prose", prose[n])
		docs.Set(n, d)
	}
	ids := append([]string(nil), spans.Keys()...)
	sort.Strings(ids)
	sorted := &Obj{}
	for _, id := range ids {
		v, _ := spans.Get(id)
		sorted.Set(id, v)
	}
	lock := &Obj{}
	lock.Set("rev", r.Rev)
	lock.Set("note", "Generated by taco corpus. Do not hand-edit.")
	lock.Set("docs", docs)
	lock.Set("spans", sorted)
	if tombstones == nil {
		tombstones = []any{}
	}
	lock.Set("tombstones", tombstones)

	nItems := 0
	for _, id := range ids {
		nItems += sorted.obj(id).obj("items").Len()
	}
	detail := fmt.Sprintf("rev=%d spans=%d items=%d", r.Rev, len(ids), nItems)
	want := Encode(lock)
	current, _ := os.ReadFile(lockFile)

	if o.Check {
		if string(current) != want {
			r.Findings = append(r.Findings, LockPath+": differs from a fresh taco corpus run: "+moved(current, lock))
		}
		r.Log = append(r.Log, detail)
		return r, nil
	}
	if len(r.Findings) > 0 {
		return r, nil
	}
	if string(current) == want {
		r.Log, r.Same = append(r.Log, detail+" (no change)"), true
		return r, nil
	}
	if err := os.WriteFile(lockFile, []byte(want), 0o644); err != nil {
		r.Findings = append(r.Findings, LockPath+": "+err.Error())
		return r, nil
	}
	r.Log = append(r.Log, detail)
	return r, nil
}

// moved names what differs between the committed lock and a fresh one.
func moved(current []byte, lock *Obj) string {
	var have *Obj
	if len(current) > 0 {
		v, err := decode(current)
		if have, _ = v.(*Obj); err != nil || have == nil {
			return "the committed lock is not valid JSON"
		}
	}
	var why []string
	rev, _ := lock.Get("rev")
	if hr, ok := have.Get("rev"); !ok || !equal(hr, rev) {
		hs := "none"
		if ok {
			hs = canon(hr)
		}
		why = append(why, fmt.Sprintf("rev %s -> %d", hs, rev))
	}
	was, now := have.obj("spans"), lock.obj("spans")
	var added, removed, changed []string
	for _, id := range now.Keys() {
		w, ok := was.Get(id)
		n, _ := now.Get(id)
		if !ok {
			added = append(added, id)
		} else if !equal(w, n) {
			changed = append(changed, id)
		}
	}
	for _, id := range was.Keys() {
		if _, ok := now.Get(id); !ok {
			removed = append(removed, id)
		}
	}
	for _, g := range []struct {
		label string
		ids   []string
	}{{"added", added}, {"removed", removed}, {"changed", changed}} {
		if len(g.ids) == 0 {
			continue
		}
		sort.Strings(g.ids)
		s := fmt.Sprintf("%d %s: %s", len(g.ids), g.label, strings.Join(g.ids[:min(3, len(g.ids))], ", "))
		if len(g.ids) > 3 {
			s += " ..."
		}
		why = append(why, s)
	}
	if len(why) == 0 {
		why = append(why, "a non-span field or key order differs")
	}
	return strings.Join(why, "; ")
}
