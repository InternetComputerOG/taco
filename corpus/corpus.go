// Package corpus is the one parser of a spec corpus (docs/doc-spec.md in a
// corpus install) and what rests on it: the lock (lock.go). It is the port of
// the corpus module's _corpus.py and hash-specs.sh (REFERENCE.md
// "Corpus"). Text is read the way Python's Path.read_text().splitlines()
// reads it, and whitespace is Python's str.isspace(), so every hash matches
// the shell tools' bit for bit.
package corpus

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Span caps by document class (soft, hard); 0 is no cap. A class absent here
// is a class that does not exist (docspec.caps).
var SpanCaps = map[string][2]int{"catalog": {120, 200}, "reference": {120, 200},
	"guideline": {150, 250}, "mechanics": {100, 160},
	"glossary": {0, 0}, "index": {0, 0}}

// DocCaps caps a whole document instead of each span: the glossary is loaded
// in full by every session, so its size is a fact about the file.
var DocCaps = map[string]int{"glossary": 200}

// ws is Python's \s and str.isspace() set, which RE2's \s is not.
const ws = `\t\n\v\f\r \x1c-\x1f\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`

// re compiles a Python pattern whose \s sits outside any character class.
func re(p string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(p, `\s`, `[`+ws+`]`))
}

var (
	// Non-greedy to the closing `-->`: a claim may contain `>`.
	annotationRE = re(`<!--\s*(?:span|item)\s+id=.*?-->`)
	// Anchored to the start of the text: a head block is only ever line 1, and
	// docspec.head-block's own fenced example is content.
	headBlockRE = re(`(?s)\A\s*<!--\s*doc\s+key=.*?-->[ \t]*\n?`)
	spanOpenRE  = re(`<!--\s*span\s+id=([A-Za-z0-9._-]+)(.*?)-->`)
	itemRE      = re(`<!--\s*item\s+id=([A-Za-z0-9._-]+)(.*?)-->`)
	headingRE   = re(`^(#{1,6})\s+(.*?)\s*$`)
	fieldRE     = regexp.MustCompile(`([A-Za-z_-]+)=(?:"([^"]*)"|([^"> ` + ws + `]+))`)
	stars       = strings.NewReplacer("`", "", "*", "")
)

func isSpace(r rune) bool {
	switch {
	case r >= '\t' && r <= '\r', r >= 0x1c && r <= 0x20, r == 0x85, r == 0xa0, r == 0x1680,
		r >= 0x2000 && r <= 0x200a, r == 0x2028, r == 0x2029, r == 0x202f, r == 0x205f, r == 0x3000:
		return true
	}
	return false
}

func strip(s string) string  { return strings.TrimFunc(s, isSpace) }
func rstrip(s string) string { return strings.TrimRightFunc(s, isSpace) }
func lstrip(s string) string { return strings.TrimLeftFunc(s, isSpace) }

// onlyOf reports whether every character of s is in set (Python's
// set(s) <= set(chars)).
func onlyOf(s, set string) bool {
	return strings.Trim(s, set) == ""
}

// splitLines is Python's str.splitlines() on text read_text() has already
// put through universal newlines.
func splitLines(s string) []string {
	var out []string
	start := 0
	for i, r := range s {
		switch r {
		case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			out = append(out, s[start:i])
			start = i + utf8.RuneLen(r)
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// ReadText is Python's Path.read_text(): UTF-8, universal newlines.
func ReadText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(b) {
		return "", fmt.Errorf("not valid UTF-8")
	}
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(b)), nil
}

// Sha256 is the hex digest of text's UTF-8 bytes.
func Sha256(text string) string {
	h := sha256.Sum256([]byte(text))
	return hex.EncodeToString(h[:])
}

// StripAnnotations removes the head block and every span and item
// annotation, drops blank lines and trailing whitespace: what a hash covers,
// and what the migration test diffs.
func StripAnnotations(text string) string {
	text = headBlockRE.ReplaceAllLiteralString(text, "")
	var out []string
	for _, line := range splitLines(annotationRE.ReplaceAllLiteralString(text, "")) {
		if line = rstrip(line); strip(line) != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// ParseFields reads `key=value key="a | b"`; values keep their literal text.
func ParseFields(text string) map[string]string {
	f := map[string]string{}
	for _, m := range fieldRE.FindAllStringSubmatchIndex(text, -1) {
		if m[4] >= 0 {
			f[text[m[2]:m[3]]] = text[m[4]:m[5]]
		} else {
			f[text[m[2]:m[3]]] = text[m[6]:m[7]]
		}
	}
	return f
}

// SplitMulti splits an annotation multi-value on `|`; `—` means none.
func SplitMulti(v string) []string {
	v = strip(v)
	out := []string{}
	if v == "" || v == "—" || v == "-" {
		return out
	}
	for _, p := range strings.Split(v, "|") {
		if p = strip(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

type Item struct {
	ID     string
	Line   int
	Text   string
	Fields map[string]string
}

func (i Item) Hash() string { return Sha256(StripAnnotations(i.Text)) }

type Span struct {
	ID, Doc, Heading string
	Level            int
	Start            int // 1-based line of the heading
	AnnotLine        int // 1-based line of the annotation
	End              int
	Fields           map[string]string
	Lines            []string // the body, heading included
	Items            []Item
}

// Hash covers the body with every annotation removed, so re-annotating a
// span records no content change.
func (s *Span) Hash() string { return Sha256(StripAnnotations(strings.Join(s.Lines, "\n"))) }

// KeyedRows reads `keys="<Column>:<first>..<last>"`: each row of the table
// whose header carries <Column>, by its key, in order, the last row of a
// repeated key winning.
func (s *Span) KeyedRows() *Obj {
	rows := &Obj{}
	decl := s.Fields["keys"]
	column, _, ok := strings.Cut(decl, ":")
	if !ok {
		return rows
	}
	column = strings.ToLower(strip(column))
	inTable, keyCol := false, -1
	for _, line := range s.Lines {
		st := strip(line)
		if !strings.HasPrefix(st, "|") {
			inTable, keyCol = false, -1
			continue
		}
		cells := strings.Split(strings.Trim(st, "|"), "|")
		for i := range cells {
			cells[i] = strip(cells[i])
		}
		if !inTable {
			for i, c := range cells {
				if strings.ToLower(strip(stars.Replace(c))) == column {
					inTable, keyCol = true, i
					break
				}
			}
			continue
		}
		if onlyOf(st, "|-: ") {
			continue
		}
		if keyCol >= 0 && keyCol < len(cells) {
			if key := strip(stars.Replace(cells[keyCol])); key != "" {
				rows.Set(key, Sha256(StripAnnotations(st)))
			}
		}
	}
	return rows
}

type Doc struct {
	Path  string
	Head  map[string]string // nil when the file has no head block
	Spans []*Span
	Lines []string
}

// ReadHead reads the head block: one, on the first line, which may wrap.
func ReadHead(lines []string) map[string]string {
	if len(lines) == 0 || !strings.HasPrefix(lstrip(lines[0]), "<!-- doc ") {
		return nil
	}
	n := 0
	for n < len(lines) {
		n++
		if strings.Contains(lines[n-1], "-->") {
			break
		}
	}
	text := strings.Join(lines[:n], "\n")
	f := ParseFields(text[strings.Index(text, "<!-- doc")+8:])
	f["_raw"] = text
	return f
}

// ParseDoc parses one corpus body file.
func ParseDoc(path string) (*Doc, error) {
	text, err := ReadText(path)
	if err != nil {
		return nil, err
	}
	lines := splitLines(text)
	d := &Doc{Path: path, Head: ReadHead(lines), Lines: lines}
	fenced := false
	for i, line := range lines {
		if strings.HasPrefix(lstrip(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		m := spanOpenRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		// The heading is the nearest preceding non-blank line.
		hIdx, heading, level := i, "", 0
		for j := i - 1; j >= 0; j-- {
			if strip(lines[j]) != "" {
				if hm := headingRE.FindStringSubmatch(lines[j]); hm != nil {
					hIdx, heading, level = j, hm[2], len(hm[1])
				}
				break
			}
		}
		d.Spans = append(d.Spans, &Span{ID: m[1], Doc: filepath.Base(path), Heading: heading,
			Level: level, Start: hIdx + 1, AnnotLine: i + 1, Fields: ParseFields(m[2])})
	}
	for n, s := range d.Spans {
		s.End = len(lines)
		if n+1 < len(d.Spans) {
			s.End = d.Spans[n+1].Start - 1
		}
		if s.End >= s.Start-1 {
			s.Lines = lines[s.Start-1 : s.End]
		}
		for off, line := range s.Lines {
			for _, im := range itemRE.FindAllStringSubmatch(line, -1) {
				s.Items = append(s.Items, Item{im[1], s.Start + off, line, ParseFields(im[2])})
			}
		}
	}
	return d, nil
}

// TocRow is one row of docs/toc.md: file | class | wins on | load when |
// skip when, with or without the old rev column after them (D12).
type TocRow struct {
	File, Class, Wins, Load, Skip string
	Line                          int
}

func TocRows(root string) []TocRow {
	text, err := ReadText(filepath.Join(root, "docs", "toc.md"))
	if err != nil {
		return nil
	}
	var rows []TocRow
	header := false
	for n, line := range splitLines(text) {
		s := strip(line)
		if !strings.HasPrefix(s, "|") {
			continue
		}
		if !header {
			header = true
			continue
		}
		if onlyOf(s, "|-: ") {
			continue
		}
		c := strings.Split(strings.Trim(s, "|"), "|")
		if len(c) >= 5 {
			rows = append(rows, TocRow{strip(c[0]), strip(c[1]), strip(c[2]), strip(c[3]), strip(c[4]), n + 1})
		}
	}
	return rows
}

// CorpusFile is a body file docs/toc.md lists, and its class.
type CorpusFile struct{ Path, Class string }

// CorpusFiles lists the body files of docs/toc.md that exist; a file it does
// not list (docs/decisions.md) is not corpus.
func CorpusFiles(root string, includeIndex bool) []CorpusFile {
	var out []CorpusFile
	for _, r := range TocRows(root) {
		if r.Class == "index" && !includeIndex {
			continue
		}
		p := filepath.Join(root, "docs", r.File)
		if _, err := os.Stat(p); err == nil {
			out = append(out, CorpusFile{p, r.Class})
		}
	}
	return out
}

// DocKeys are docs/toc.md's own key and those of the documents it lists.
func DocKeys(root string) []string {
	var keys []string
	names := []string{"toc.md"}
	for _, r := range TocRows(root) {
		names = append(names, r.File)
	}
	for _, n := range names {
		text, err := ReadText(filepath.Join(root, "docs", n))
		if err != nil {
			continue
		}
		if k := ReadHead(splitLines(text))["key"]; k != "" && !contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return keys
}

// Areas is project.json's corpus.areas, or nil when absent or not a list of
// strings.
func Areas(root string) []string {
	b, err := os.ReadFile(filepath.Join(root, ".claude", "project.json"))
	if err != nil {
		return nil
	}
	var pj struct {
		Corpus struct {
			Areas []string `json:"areas"`
		} `json:"corpus"`
	}
	if json.Unmarshal(b, &pj) != nil {
		return nil
	}
	return pj.Corpus.Areas
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// ExampleMarker marks a deliberate counter-example line.
const ExampleMarker = "<!-- xref: example -->"

// ProseLine is a line a citation or a gap may sit on.
type ProseLine struct {
	N    int
	Text string
}

// ProseLines skips fenced blocks and example-marked lines.
func ProseLines(text string) []ProseLine {
	var out []ProseLine
	fenced := false
	for i, line := range splitLines(text) {
		if strings.HasPrefix(lstrip(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced || strings.Contains(line, ExampleMarker) {
			continue
		}
		out = append(out, ProseLine{i + 1, line})
	}
	return out
}

var (
	gapRE     = re(`\[GAP:([^\]` + ws + `]*)\]\s*(.*)`)
	gapSlugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

// Gap is one `[GAP:` marker; Problem is "" for a well-formed one.
type Gap struct {
	Line                    int
	Slug, ClosesBy, Problem string
}

// Gaps reads every gap marker on a prose line of text.
func Gaps(text string) []Gap {
	var out []Gap
	for _, pl := range ProseLines(text) {
		for _, m := range gapRE.FindAllStringSubmatch(pl.Text, -1) {
			slug := m[1]
			body, closes, sep := strings.Cut(m[2], "closes-by:")
			closes = strip(closes)
			problem := ""
			switch {
			case !gapSlugRE.MatchString(slug):
				problem = fmt.Sprintf("[GAP:%s] is not followed by a valid slug", slug)
			case !strings.HasPrefix(lstrip(body), "unmeasured:") && !strings.HasPrefix(lstrip(body), "open:"):
				problem = fmt.Sprintf("gap %s does not begin `unmeasured:` or `open:`", slug)
			case !sep || closes == "":
				problem = fmt.Sprintf("gap %s has no closes-by:", slug)
			}
			out = append(out, Gap{pl.N, slug, closes, problem})
		}
	}
	return out
}

var (
	invariantRE = regexp.MustCompile(`^- \*\*(.+?)\.?\*\*`)
	// inlineInvRE: a `<span id>#<name>` on the Invariants line itself, the
	// form a project's own gate accepts (F4).
	inlineInvRE = regexp.MustCompile("`[^`#\\s]+#([^`]+)`")
)

// InvariantNames are the bold names under CLAUDE.md's Invariants line and
// the `<span id>#<name>` names on it; ok is false when CLAUDE.md has no such
// line.
func InvariantNames(root string) (names []string, ok bool) {
	text, err := ReadText(filepath.Join(root, "CLAUDE.md"))
	if err != nil {
		return nil, false
	}
	for _, line := range splitLines(text) {
		if strings.HasPrefix(line, "Invariants") {
			ok = true
			for _, m := range inlineInvRE.FindAllStringSubmatch(line, -1) {
				names = append(names, strip(m[1]))
			}
			continue
		}
		if ok {
			if m := invariantRE.FindStringSubmatch(line); m != nil {
				names = append(names, strip(m[1]))
			} else if line != "" && !strings.HasPrefix(line, " ") {
				break
			}
		}
	}
	return names, ok
}
