package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// cmdCheckInstall installs a harness checkout's committed payload into fresh
// temporary folders (full, full with --corpus, lean), boards each with this
// binary's `taco verify` and runs no suite (E99: the hooks are this binary, so
// an install cannot change their code), and reruns init expecting changed=0
// (REFERENCE.md `taco check-install`; the audit's E99–E107).
func cmdCheckInstall(e *env, args []string) int {
	fl := flag.NewFlagSet("check-install", flag.ContinueOnError)
	from := fl.String("from", "", "a taco checkout; its committed HEAD installs (required)")
	if _, code, stop := parse(e, "check-install", fl, args, 0, 0); stop {
		return code
	}
	if *from == "" {
		return usage(e, "check-install", "--from <harness> is required")
	}
	w, err := os.MkdirTemp("", "taco-check-install-")
	if err != nil {
		fmt.Fprintf(e.stderr, "taco check-install: %v\n", err)
		return exitFail
	}
	defer os.RemoveAll(w)
	r := &report{name: "check-install"}
	h := abs(e.cwd, *from)

	// The lean child is rendered as a parent would: its own CLAUDE.md and a
	// string corpus naming the --corpus scenario, its sibling (E105).
	lean := filepath.Join(w, "lean-child")
	for rel, body := range map[string]string{
		"CLAUDE.md":            "# lean-child\n\nA child its parent renders.\n",
		".claude/project.json": `{"prefix": "lc", "role": "child", "corpus": "../parent", "stages": []}` + "\n",
	} {
		p := filepath.Join(lean, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err == nil {
			err = os.WriteFile(p, []byte(body), 0o644)
		}
		if err != nil {
			r.fail("lean", err.Error())
		}
	}
	if err := ciGit(lean, "init", "-q", "-b", "main"); err != nil {
		r.fail("lean", err.Error())
	} else if err := ciCommit(lean); err != nil {
		r.fail("lean", err.Error())
	}

	type scenario struct {
		name, dir string
		flags     []string
		corpusRow bool // the board shows `corpus | OK`
	}
	scs := []scenario{
		{"full", filepath.Join(w, "new-app"), nil, false},
		{"--corpus", filepath.Join(w, "parent"), []string{"--corpus"}, true},
		{"lean", lean, []string{"--profile", "lean"}, false},
	}
	var installedOK []scenario
	for _, s := range scs {
		if !ciInit(e, r, s.name, s.dir, h, s.flags, false) {
			continue
		}
		if err := ciCommit(s.dir); err != nil {
			r.fail(s.name, err.Error())
			continue
		}
		installedOK = append(installedOK, s)
	}

	// Each install's board: `taco verify` in process, from the install's root.
	for _, s := range installedOK {
		var out bytes.Buffer
		code := cmdVerify(&env{nil, &out, &out, s.dir, e.getenv}, nil)
		log, _ := os.ReadFile(filepath.Join(s.dir, "work/scratch/verify.log"))
		switch {
		case code != exitOK:
			r.fail(s.name, fmt.Sprintf("taco verify exited %d: %s", code, lastNonEmpty(out.String())))
		case s.corpusRow != bytes.Contains(log, []byte("=== stage corpus (exit 0) ===")):
			r.fail(s.name, fmt.Sprintf("taco verify: the corpus stage is not as expected (want OK: %v)", s.corpusRow))
		}
		if s.name == "lean" {
			// In-process, so go test runs the code under test.
			var out bytes.Buffer
			code := cmdDescribe(&env{e.stdin, &out, &out, s.dir, e.getenv}, []string{"--route", "docspec"})
			if code != exitOK || !regexp.MustCompile(`(?m)^  docspec\.charter  doc-spec\.md:`).MatchString(out.String()) {
				r.fail(s.name, fmt.Sprintf("corpus link: taco describe --route docspec did not resolve ../parent: exit %d, last line %q", code, lastNonEmpty(out.String())))
			}
		}
	}

	// A rerun changes nothing: changed=0 and nothing for Git to see.
	for _, s := range installedOK {
		if ciInit(e, r, s.name+" rerun", s.dir, h, nil, true) {
			if st, err := ciGitOut(s.dir, "status", "--porcelain"); err != nil || st != "" {
				r.fail(s.name+" rerun", fmt.Sprintf("the tree changed: %q %v", st, err))
			}
		}
	}
	return r.done(e.stdout, "")
}

var okInitLine = regexp.MustCompile(`(?m)^OK init changed=(\d+) `)

// ciInit runs init in-process, below its herdr check; rerun expects changed=0.
func ciInit(e *env, r *report, name, dir, from string, flags []string, rerun bool) bool {
	var out bytes.Buffer
	sub := &env{e.stdin, &out, &out, e.cwd, e.getenv}
	code := initCmd(sub, append([]string{dir, "--from", from}, flags...), false, nil)
	m := okInitLine.FindStringSubmatch(out.String())
	switch {
	case code != exitOK || m == nil:
		r.fail(name, fmt.Sprintf("init exited %d: %s", code, lastNonEmpty(out.String())))
		return false
	case rerun && m[1] != "0":
		r.fail(name, fmt.Sprintf("init reported changed=%s, want 0", m[1]))
		return false
	}
	return true
}

func ciGit(dir string, args ...string) error {
	_, err := ciGitOut(dir, args...)
	return err
}

func ciGitOut(dir string, args ...string) (string, error) {
	b, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=check", "-c", "user.email=check@localhost"}, args...)...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(b)))
	}
	return strings.TrimSpace(string(b)), nil
}

func ciCommit(dir string) error {
	if err := ciGit(dir, "add", "-A"); err != nil {
		return err
	}
	return ciGit(dir, "commit", "-q", "--allow-empty", "-m", "install")
}

func lastNonEmpty(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	// A usage printed after a refusal (its first line `usage: `, the rest
	// indented) is not the reason.
	for i := len(lines) - 1; i > 0; i-- {
		if l := lines[i]; !strings.HasPrefix(l, "usage: ") && !strings.HasPrefix(l, " ") {
			return l
		}
	}
	return lines[0]
}
