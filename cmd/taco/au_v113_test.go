package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/InternetComputerOG/taco/corpus"
)

// `taco describe --ask` with several unquoted words answers as the
// quoted phrase does, instead of a usage error ("takes 0 to 1 arguments").
func TestAUV113DescribeAskJoinsWords(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	write(t, filepath.Join(root, projectJSON), `{"prefix": "p", "corpus": {"areas": []}}`, 0o644)
	write(t, filepath.Join(root, "docs/toc.md"), "<!-- doc key=toc class=index -->\n# Index\n\n| file | class | wins on | load when | skip when |\n|---|---|---|---|---|\n| a.md | reference | a | a | — |\n", 0o644)
	write(t, filepath.Join(root, "docs/a.md"), "<!-- doc key=aa class=reference -->\n# A\n\n## One\n<!-- span id=aa.one claim=\"One deploy line.\" areas=— n=— load=\"x\" skip=\"y\" -->\nBody deploy line.\n", 0o644)
	if _, err := corpus.Lock(root, corpus.LockOptions{}); err != nil {
		t.Fatal(err)
	}
	qcode, qout, _ := call(t, root, "describe", "--ask", "deploy line")
	code, out, errs := call(t, root, "describe", "--ask", "deploy", "line")
	if code != qcode || out != qout || strings.Contains(errs, "takes 0 to 1") {
		t.Fatalf("unquoted words: code %d (quoted %d) stderr %q", code, qcode, errs)
	}
}
