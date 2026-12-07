package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/InternetComputerOG/taco/corpus"
)

// cmdCorpus regenerates the lock, resolves the citations and runs the form
// gates in one call (REFERENCE.md Corpus), so the board reads both at once.
func cmdCorpus(e *env, args []string) int {
	fs := flag.NewFlagSet("corpus", flag.ContinueOnError)
	check := fs.Bool("check", false, "write nothing; exit 1 naming what moved when the lock is stale (the board's corpus stage)")
	refresh := fs.Bool("refresh-mirrors", false, "re-snapshot mirrors_hash for the named mirroring spans, or for all of them, once a reader confirmed each still states its source")
	retire := fs.Bool("retire", false, "record each <old>=<new> replacement (span ids; <new> empty for none) for an id already tombstoned")
	pos, code, stop := parse(e, "corpus", fs, args, 0, 1<<30)
	if stop {
		if code == exitOK {
			fmt.Fprintln(e.stdout, "\n"+corpus.NotCitations)
		}
		return code
	}
	modes := 0
	for _, b := range []bool{*check, *refresh, *retire} {
		if b {
			modes++
		}
	}
	if modes > 1 {
		return usage(e, "corpus", "--check, --refresh-mirrors and --retire are mutually exclusive")
	}
	o := corpus.LockOptions{Check: *check}
	switch {
	case *refresh:
		o.Refresh, o.RefreshAll = pos, len(pos) == 0
	case *retire:
		if len(pos) == 0 {
			return usage(e, "corpus", "--retire needs at least one <old>=<new>")
		}
		for _, a := range pos {
			old, nw, ok := strings.Cut(a, "=")
			if !ok || old == "" {
				return usage(e, "corpus", "--retire: not <old>=<new>: "+a)
			}
			o.Retire = append(o.Retire, corpus.Retire{Old: old, New: nw})
		}
	case len(pos) > 0:
		return usage(e, "corpus", "unexpected argument(s) "+strings.Join(pos, " ")+"; only --refresh-mirrors and --retire take one")
	}
	root := projectRoot(e, false)
	if root == "" {
		return usage(e, "corpus", "not inside a project (no .claude/project.json above the working folder)")
	}
	res, err := corpus.Lock(root, o)
	var ue corpus.UsageError
	if errors.As(err, &ue) {
		return usage(e, "corpus", ue.Msg)
	}
	if res.Skip != "" {
		fmt.Fprintln(e.stdout, "corpus SKIP "+res.Skip)
		return exitOK
	}
	r := &report{name: "corpus"}
	r.findings = res.Findings
	logLines := res.Log
	// The instruction surfaces, the decision record and the build order are
	// not docs/toc.md files; they cite span ids all the same.
	extras := []string{"CLAUDE.md", ".claude/harness-spec.md", "docs/decisions.md"}
	if bo, _ := readObj(filepath.Join(root, projectJSON))["build_order"].(string); bo != "" {
		extras = append(extras, bo)
	}
	for _, c := range []corpus.Check{
		corpus.Citations(root, extras),
		corpus.Gates(root),
	} {
		for _, w := range c.Warnings {
			fmt.Fprintln(e.stdout, "warn "+w)
		}
		r.findings = append(r.findings, c.Findings...)
		logLines = append(logLines, c.Log...)
	}
	if *check {
		return r.done(e.stdout, "") // --check writes nothing, the log included
	}
	if res.Same && len(r.findings) == 0 {
		return r.done(e.stdout, fmt.Sprintf("rev=%d unchanged", res.Rev))
	}
	writeLog(root, "corpus", logLines)
	return r.done(e.stdout, fmt.Sprintf("rev=%d", res.Rev))
}

// cmdDescribe answers one look-up from the lock and the parser (REFERENCE.md
// Corpus). Where project.json's corpus is a path, the corpus is there: a
// child reads its parent's corpus by that link.
func cmdDescribe(e *env, args []string) int {
	fs := flag.NewFlagSet("describe", flag.ContinueOnError)
	route := fs.Bool("route", false, "<doc-key|file>: one line per span of the document: id, location, load, skip")
	span := fs.Bool("span", false, "<id>: one span's header, staleness warnings, fields and body")
	ask := fs.Bool("ask", false, "<words>: located candidates in the lock, docs/decisions.md and work/ledger.md holding the words, quoted or not, in any order (exit 1: none)")
	gaps := fs.Bool("gaps", false, "[<file|dir>]: one line per gap marker; default every file docs/toc.md lists")
	pos, code, stop := parse(e, "describe", fs, args, 0, len(args))
	if stop {
		return code
	}
	if !*ask && len(pos) > 1 {
		return usage(e, "describe", fmt.Sprintf("takes 0 to 1 arguments, got %d", len(pos)))
	}
	modes := 0
	for _, b := range []bool{*route, *span, *ask, *gaps} {
		if b {
			modes++
		}
	}
	if modes != 1 {
		return usage(e, "describe", "exactly one of --route, --span, --ask, --gaps")
	}
	if !*gaps && len(pos) == 0 {
		return usage(e, "describe", "needs a target")
	}
	target := ""
	if len(pos) > 0 {
		target = strings.Join(pos, " ")
	}
	root := projectRoot(e, false)
	if root == "" {
		return usage(e, "describe", "not inside a project (no .claude/project.json above the working folder)")
	}
	var pj struct {
		Corpus json.RawMessage `json:"corpus"`
	}
	if b, err := os.ReadFile(filepath.Join(root, projectJSON)); err == nil && json.Unmarshal(b, &pj) == nil {
		var link string
		if json.Unmarshal(pj.Corpus, &link) == nil && link != "" {
			if _, err := os.Stat(filepath.Join(root, link, projectJSON)); err != nil {
				return usage(e, "describe", fmt.Sprintf("the corpus is not at %q (the \"corpus\" path in %s, from %s); clone it there or correct the path", link, projectJSON, root))
			}
			root = filepath.Join(root, link)
		}
	}
	var msg string
	switch {
	case *ask:
		return corpus.DescribeAsk(root, target, e.stdout)
	case *gaps:
		code, msg = corpus.DescribeGaps(root, target, e.stdout)
	case *route:
		code, msg = corpus.DescribeRoute(root, target, e.stdout)
	default:
		code, msg = corpus.DescribeSpan(root, target, e.stdout)
	}
	if msg != "" {
		return usage(e, "describe", msg)
	}
	return code
}

// writeLog replaces work/scratch/<name>.log with this run's detail. A log
// that cannot be written loses detail only, never the verdict.
func writeLog(root, name string, lines []string) {
	dir := filepath.Join(root, "work", "scratch")
	if os.MkdirAll(dir, 0o755) == nil {
		os.WriteFile(filepath.Join(dir, name+".log"), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	}
}
