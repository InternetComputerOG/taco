package corpus

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const tocWithRev = `<!-- doc key=toc class=index rev=1 -->
# Index

| file | class | wins on | load when | skip when | rev |
|---|---|---|---|---|---|
| toc.md | index | membership | always | — | 1 |
| a.md | reference | a | a | — | 1 |
`

const tocNoRev = `<!-- doc key=toc class=index -->
# Index

| file | class | wins on | load when | skip when |
|---|---|---|---|---|
| toc.md | index | membership | always | — |
| a.md | reference | a | a | — |
`

const docA = `<!-- doc key=aa class=reference -->
# A

Head prose.

## One
<!-- span id=aa.one claim="One." areas=— n=— load="x" skip="y" -->
- first <!-- item id=aa.one.i1 -->

| Key | value |
|---|---|
| ` + "`k1`" + ` | v1 |

## Two
<!-- span id=aa.two claim="Two." areas=— n=— load="x" skip="y" keys="Key:k1..k1" mirrors=aa.one -->

| Key | value |
|---|---|
| k1 | v1 |
`

func corpusTree(t *testing.T, toc string) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "docs/toc.md", toc)
	write(t, root, "docs/a.md", docA)
	return root
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func lock(t *testing.T, root string, o LockOptions) LockResult {
	t.Helper()
	r, err := Lock(root, o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTocWithAndWithoutRevColumn(t *testing.T) {
	for _, toc := range []string{tocWithRev, tocNoRev} {
		rows := TocRows(corpusTree(t, toc))
		if len(rows) != 2 || rows[1].File != "a.md" || rows[1].Skip != "—" {
			t.Fatalf("rows %+v", rows)
		}
	}
}

func TestLockWritesThenIsIdempotent(t *testing.T) {
	root := corpusTree(t, tocNoRev)
	r := lock(t, root, LockOptions{})
	if r.Rev != 1 || len(r.Findings) > 0 {
		t.Fatalf("first run %+v", r)
	}
	b, _ := os.ReadFile(filepath.Join(root, LockPath))
	for _, want := range []string{`"aa.one.i1": "`, `"keys": {`, `"k1": "`, `"mirrors_hash": {`, `"prose": "`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("lock lacks %s:\n%s", want, b)
		}
	}
	for _, cut := range []string{`"generated"`, `"rev": 1,` + "\n      "} {
		if strings.Contains(string(b), cut) {
			t.Errorf("lock holds cut field %q", cut)
		}
	}
	if r := lock(t, root, LockOptions{}); r.Rev != 1 || !strings.HasSuffix(r.Log[len(r.Log)-1], "(no change)") {
		t.Fatalf("second run %+v", r)
	}
	if r := lock(t, root, LockOptions{Check: true}); len(r.Findings) > 0 {
		t.Fatalf("check on a fresh lock: %v", r.Findings)
	}
}

// A body edit the lock has not caught up with turns --check red, naming the
// span, and writes nothing.
func TestStaleLock(t *testing.T) {
	root := corpusTree(t, tocNoRev)
	lock(t, root, LockOptions{})
	before, _ := os.ReadFile(filepath.Join(root, LockPath))
	write(t, root, "docs/a.md", strings.Replace(docA, "- first", "- first, edited", 1))
	r := lock(t, root, LockOptions{Check: true})
	if len(r.Findings) != 1 || !strings.Contains(r.Findings[0], "rev 1 -> 2") || !strings.Contains(r.Findings[0], "1 changed: aa.one") {
		t.Fatalf("findings %v", r.Findings)
	}
	if after, _ := os.ReadFile(filepath.Join(root, LockPath)); string(after) != string(before) {
		t.Fatal("--check wrote the lock")
	}
	if r := lock(t, root, LockOptions{}); r.Rev != 2 {
		t.Fatalf("rev %d after the edit", r.Rev)
	}
}

// UT-I10's replacement (D6): a head-prose-only edit moves the global rev.
func TestHeadProseEditMovesRev(t *testing.T) {
	root := corpusTree(t, tocNoRev)
	lock(t, root, LockOptions{})
	write(t, root, "docs/a.md", strings.Replace(docA, "Head prose.", "Head prose, edited.", 1))
	if r := lock(t, root, LockOptions{}); r.Rev != 2 {
		t.Fatalf("rev %d after a head-prose edit", r.Rev)
	}
	// Re-annotating alone records no change.
	write(t, root, "docs/a.md", strings.Replace(strings.Replace(docA, "Head prose.", "Head prose, edited.", 1), `claim="One."`, `claim="One, reworded."`, 1))
	if r := lock(t, root, LockOptions{}); r.Rev != 2 {
		t.Fatalf("rev %d after an annotation-only edit", r.Rev)
	}
}

func TestRetireAndRefreshUsage(t *testing.T) {
	root := corpusTree(t, tocNoRev)
	lock(t, root, LockOptions{})
	if _, err := Lock(root, LockOptions{Refresh: []string{"aa.one"}}); err == nil || !strings.Contains(err.Error(), "declares no mirrors=") {
		t.Fatalf("refresh of a non-mirror: %v", err)
	}
	if _, err := Lock(root, LockOptions{Retire: []Retire{{"aa.one", ""}}}); err == nil || !strings.Contains(err.Error(), "not a tombstoned id") {
		t.Fatalf("retire of a live span: %v", err)
	}
	write(t, root, "docs/a.md", strings.Replace(docA, "id=aa.two", "id=aa.three", 1))
	r := lock(t, root, LockOptions{Retire: []Retire{{"aa.two", "aa.three"}}})
	b, _ := os.ReadFile(filepath.Join(root, LockPath))
	if !strings.Contains(string(b), `"replaced_by": "aa.three"`) || r.Rev != 2 {
		t.Fatalf("rev %d, lock:\n%s", r.Rev, b)
	}
}

func TestPythonTextSemantics(t *testing.T) {
	if got := splitLines("a\fb\n\nc\n"); strings.Join(got, "|") != "a|b||c" {
		t.Fatalf("splitLines %q", got)
	}
	if got := StripAnnotations("<!-- doc key=x -->\n## H \u00a0\n<!-- span id=x.y claim=\"a > b\" -->\n\n body\t\n"); got != "## H\n body" {
		t.Fatalf("strip %q", got)
	}
	if got := Encode(&Obj{keys: []string{"a"}, vals: map[string]any{"a": "q\"\u0001é\u2028"}}); got != "{\n  \"a\": \"q\\\"\\u0001é\u2028\"\n}\n" {
		t.Fatalf("encode %q", got)
	}
}
