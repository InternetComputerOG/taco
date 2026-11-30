package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// show renders a command: each word as [text], a word with several brace
// forms as {[a][b]}, `$` after a word the shell still expands, and each
// redirection as its operator before its target.
func show(c *simple) string {
	one := func(w word) string {
		s := ""
		for _, f := range w.forms {
			s += "[" + f.text + "]"
		}
		if len(w.forms) > 1 {
			s = "{" + s + "}"
		}
		if w.expand {
			s += "$"
		}
		return s
	}
	var out []string
	for _, w := range c.words {
		out = append(out, one(w))
	}
	for _, r := range c.redirs {
		out = append(out, r.op+one(r.target))
	}
	return strings.Join(out, " ")
}

// The lexer's reading of one simple command. The numbered cases are §1's
// E84 cases whose shell tokenizers disagreed (E4, E24, E28, E29, `words`):
// each is now one reading, and G.2b's checks judge it.
func TestLex(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"plain words", "git status -sb", "[git] [status] [-sb]"},
		{"tabs and runs of spaces split words", "ls \t  -l", "[ls] [-l]"},
		{"282 a quoted | is part of one word", "grep -rnE 'alpha-word|beta-word' CLAUDE.md .claude docs", "[grep] [-rnE] [alpha-word|beta-word] [CLAUDE.md] [.claude] [docs]"},
		{"339 a ; inside double quotes is part of one word", `git commit -m "guard .env; and more"`, "[git] [commit] [-m] [guard .env; and more]"},
		{"345 a message naming flags is one word", `git commit -m "deny .env and --force pushes"`, "[git] [commit] [-m] [deny .env and --force pushes]"},
		{"348 three messages with ; and <…> are three words", `git commit -m "X Y: z" -m "names only; the loader reads .env with --env-file" -m "Co-Authored-By: C <noreply@example.com>"`,
			"[git] [commit] [-m] [X Y: z] [-m] [names only; the loader reads .env with --env-file] [-m] [Co-Authored-By: C <noreply@example.com>]"},
		{"352 a quoted ; does not hide the -F after it", `git commit -m "a; b" -F .env`, "[git] [commit] [-m] [a; b] [-F] [.env]"},
		{"358 a -m ' inside double quotes is not a flag", `git commit -m "x -m '" -F .env "'"`, "[git] [commit] [-m] [x -m '] [-F] [.env] [']"},
		{"359 nor before --pathspec-from-file", `git commit -m "x -m '" --pathspec-from-file .env "'"`, "[git] [commit] [-m] [x -m '] [--pathspec-from-file] [.env] [']"},
		{"360 a quoted operand joins its option", "git commit -m x --pathspec-from-file='.env'", "[git] [commit] [-m] [x] [--pathspec-from-file=.env]"},
		{"362 a quoted <<E is a word, not a heredoc", "echo '<<E'", "[echo] [<<E]"},
		{`364 a \" inside double quotes does not close them`, `git commit -m x "\""`, `[git] [commit] [-m] [x] ["]`},
		{`365 nor in echo`, `echo "a\""`, `[echo] [a"]`},
		{"366 a quoted ; in a single-quoted message is one word", "git commit -m 'x; see .env'", "[git] [commit] [-m] [x; see .env]"},
		{"368 sort -c is a word, not a cut", "sort -c -s .env", "[sort] [-c] [-s] [.env]"},
		{"276 an empty quote splits nothing", "cat .e''nv", "[cat] [.env]"},
		{"324 nor late in the name", "cat .en''v", "[cat] [.env]"},
		{"325 a double-quoted letter", `cat ."e"nv`, "[cat] [.env]"},
		{"326 a backslash inside the name", `cat .e\nv`, "[cat] [.env]"},
		{"277 a backslash-escaped first character", `cat \.env`, "[cat] [.env]"},
		{"372 a $'…' quote inside the name", `cat .e$'n'v`, "[cat] [.env]"},
		{"376 a quote splitting a commit's -F operand", "git commit --allow-empty -F .e'n'v", "[git] [commit] [--allow-empty] [-F] [.env]"},
		{"327 an --env-file= split by quotes", "node --env-file=.e''nv -e 1", "[node] [--env-file=.env] [-e] [1]"},
		{"289 a brace-expanded command word", "{cat,.env}", "{[cat][.env]}"},
		{"293 a brace inside the name", "cat .e{n,x}v", "[cat] {[.env][.exv]}"},
		{"323 a brace list ending the line", "cat .en{v,x}", "[cat] {[.env][.enx]}"},
		{"369 a brace list holding a /", "cat a{/.e,/x}nv", "[cat] {[a/.env][a/xnv]}"},
		{"370 a nested brace list", "cat {x,{y,.env}}", "[cat] {[x][y][.env]}"},
		{"379 a brace in a name without a leading dot", "cat sec{rets,x}.json", "[cat] {[secrets.json][secx.json]}"},
		{"295 a brace list of operands", "grep -rn KEY {.,docs}", "[grep] [-rn] [KEY] {[.][docs]}"},
		{"371 a brace list of new directories", "mkdir -p work/scratch/{a,b}", "[mkdir] [-p] {[work/scratch/a][work/scratch/b]}"},
		{"two brace lists multiply", "echo {a,b}{1,2}", "[echo] {[a1][a2][b1][b2]}"},
		{"a sequence", "echo {1..3} {c..a} {01..03} {1..7..3}", "[echo] {[1][2][3]} {[c][b][a]} {[01][02][03]} {[1][4][7]}"},
		{"a brace with no comma is literal", "find . -name x -exec ls {} +", "[find] [.] [-name] [x] [-exec] [ls] [{}] [+]"},
		{"a quoted brace list is literal", "echo '{a,b}' \\{a,b}", "[echo] [{a,b}] [{a,b}]"},
		{"an unmatched brace is literal and the next one expands", "echo {x,{a,b}", "[echo] {[{x,a][{x,b]}"},
		{"${…} is a parameter, not a brace list", "echo ${a,b}", "[echo] [${a,b}]$"},
		{"268 a variable is left for the checks", `grep -rn KEY "$PWD"`, "[grep] [-rn] [KEY] [$PWD]$"},
		{"305 a variable in an option cluster", "xargs -0${x}a.env echo", "[xargs] [-0${x}a.env]$ [echo]"},
		{"a lone $ is a letter", "echo $ a$", "[echo] [$] [a$]"},
		{"287 a stdin redirect", "cat <.env", "[cat] <[.env]"},
		{"288 an attached redirect after a word", "head -c99<.env", "[head] [-c99] <[.env]"},
		{"330 a redirect through a glob", "cat <.e?v", "[cat] <[.e?v]"},
		{"an fd number goes with its operator", "ls 2>&1 >/dev/null 2>> log", "[ls] 2>&[1] >[/dev/null] 2>>[log]"},
		{"&> and &>> are redirections", "ls &>a &>> b", "[ls] &>[a] &>>[b]"},
		{"a quoted number is a word", "echo '2'>x", "[echo] [2] >[x]"},
		{"a backslash-newline joins the lines", "ls \\\n-l", "[ls] [-l]"},
		{"a newline inside quotes is part of the word", "git commit -m 'a\nb'", "[git] [commit] [-m] [a\nb]"},
		{"a trailing newline ends the command", "ls\n\n", "[ls]"},
		{"a comment is dropped", "ls # x; y", "[ls]"},
		{"a # inside a word is a letter", "echo a#b", "[echo] [a#b]"},
		{"$\"…\" is a double quote", `echo $"a b"`, "[echo] [a b]"},
		{"$'…' escapes decode", `echo $'a\x41\101\n\'\q'`, "[echo] [aAA\n'\\q]"},
		{"a double-quoted backslash before a letter stays", `echo "a\b"`, `[echo] [a\b]`},
		{"[[ is a word", "[[ -s .env ]]", "[[[] [-s] [.env] []]]"},
		{"a quoted reserved word is a word", "'if' x", "[if] [x]"},
		{"a reserved word after the first is a word", "echo if then", "[echo] [if] [then]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cmd, err := lex(c.in)
			if err != nil {
				t.Fatalf("lex(%q): %v", c.in, err)
			}
			if got := show(cmd); got != c.want {
				t.Fatalf("lex(%q) = %s; want %s", c.in, got, c.want)
			}
		})
	}
}

// A word's quote state: a glob character inside quotes or after a backslash
// is literal (optloop F11), one outside them is not.
func TestLexQuoteState(t *testing.T) {
	for _, c := range []struct {
		name, in string
		at       int
		glob     bool
	}{
		{"308 F11: a quoted sed regex's .* is literal", `sed -i 's/x .* y/\&z/' .claude/scripts/verify.sh`, 2, false},
		{"309 F11: and one inside an escaped group", `sed -i 's/\(.*\)/[&]/' .claude/scripts/verify.sh`, 2, false},
		{"310 F11: an unquoted glob of the name is a glob", `sed -i 's/x .* y/z/' .en*`, 3, true},
		{"307 an ordinary glob is a glob", "ls docs/*.md", 1, true},
		{"274 a ?-glob ending the name", "cat .en?", 1, true},
		{"292 a ?-glob inside the name", "cat .e?v", 1, true},
		{"an escaped glob character is literal", `cat .en\?`, 1, false},
		{"a double-quoted glob is literal", `cat ".en*"`, 1, false},
		{"a glob in a brace form keeps its state", "cat {a,'b*'}", 1, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cmd, err := lex(c.in)
			if err != nil {
				t.Fatal(err)
			}
			w := cmd.words[c.at]
			for _, f := range w.forms {
				if f.glob() == c.glob {
					return
				}
			}
			t.Fatalf("word %q: glob is not %v in any form", w.raw, c.glob)
		})
	}
	cmd, _ := lex(`a"b"'c'\d$x`)
	w := cmd.words[0]
	if !w.quoted || !w.expand || w.forms[0].text != "abcd$x" || len(w.forms[0].lit) != 6 {
		t.Fatalf("quote state of %q: quoted %v, expand %v, %q, lit %v", w.raw, w.quoted, w.expand, w.forms[0].text, w.forms[0].lit)
	}
	if got, want := w.forms[0].lit, []bool{false, true, true, true, false, false}; !slices.Equal(got, want) {
		t.Fatalf("lit %v; want %v", got, want)
	}
	if cmd, _ := lex("ls x"); cmd.words[1].quoted || cmd.words[1].expand {
		t.Fatal("a plain word reads as quoted or expanding")
	}
}

// What the lexer refuses: more than one simple command (E23), and whatever
// it cannot read.
func TestLexRefuses(t *testing.T) {
	for _, c := range []struct {
		name, in string
		compound bool
		what     string
	}{
		{"a ;", "ls; ls", true, "`;`"},
		{"&&", "git status && git log", true, "`&&`"},
		{"||", "ls || ls", true, "`||`"},
		{"a pipe", "ls | wc", true, "a pipe"},
		{"|&", "ls |& wc", true, "a pipe"},
		{"a background &", "sleep 1 &", true, "background"},
		{"$(…)", "echo $(ls)", true, "`$(…)`"},
		{"$((…))", "echo $((1+1))", true, "`$(…)`"},
		{"$(…) inside double quotes", `echo "$(ls)"`, true, "`$(…)`"},
		{"$(…) inside ${…}", "echo ${x:-$(ls)}", true, "`${…}`"},
		{"a backtick", "echo `ls`", true, "backtick"},
		{"a backtick inside double quotes", "echo \"`ls`\"", true, "backtick"},
		{"a heredoc", "cat <<EOF\nx\nEOF", true, "heredoc"},
		{"a quoted-tag heredoc", "cat <<'EOF'\nx\nEOF", true, "heredoc"},
		{"a here-string", "bash <<< 'ls'", true, "here-string"},
		{"a subshell", "(ls)", true, "subshell"},
		{"a parenthesis inside a word", "echo a(b", true, "subshell"},
		{"a process substitution", "diff <(ls) x", true, "process substitution"},
		{"an output process substitution", "tee >(wc)", true, "process substitution"},
		{"a newline outside quotes", "ls\nls", true, "newline"},
		{"a comment then a command", "ls # x\nls", true, "newline"},
		{"for", "for x in a; do echo; done", true, "`for`"},
		{"while", "while true", true, "`while`"},
		{"if", "if true", true, "`if`"},
		{"until", "until x", true, "`until`"},
		{"case", "case x in", true, "`case`"},
		{"a brace group", "{ ls", true, "`{`"},
		{"a negation", "! ls", true, "`!`"},
		{"time", "time ls", true, "`time`"},
		{"an unterminated single quote", "echo 'a", false, "single quote"},
		{"an unterminated double quote", `echo "a`, false, "double quote"},
		{"an unterminated $'…'", `echo $'a`, false, "`$'…'`"},
		{"an unterminated ${", "echo ${a", false, "`${`"},
		{"a backslash ending the command", `echo a\`, false, "backslash"},
		{"an empty command", "", false, "no command"},
		{"only spaces", "  \t ", false, "no command"},
		{"only a comment", "# x", false, "no command"},
		{"a redirection with no target", "ls >", false, "no target"},
		{"two operators in a row", "ls > > x", false, "no target"},
		{"a redirection with no command", "> x", false, "no command"},
		{"a sequence too large to read", "echo {1..5000}", false, "brace expansion"},
		{"a product too large to read", "echo {a,b}{a,b}{a,b}{a,b}{a,b}{a,b}{a,b}{a,b}{a,b}{a,b}{a,b}", false, "brace expansion"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cmd, err := lex(c.in)
			if err == nil {
				t.Fatalf("lex(%q) = %s; want a refusal", c.in, show(cmd))
			}
			le := err.(*lexError)
			if le.compound != c.compound || !strings.Contains(le.what, c.what) {
				t.Fatalf("lex(%q): %q (compound %v); want %q (compound %v)", c.in, le.what, le.compound, c.what, c.compound)
			}
		})
	}
}

// --- guard-shell: E23 (§1's E84 cases a compound decides, by suite line) -----

func TestGuardShell(t *testing.T) {
	hr := hookFixture(t, []string{".env", "*.pem"}, "")
	const one, rule = "send the parts as separate calls in one message", "One simple command per call, and this one holds "
	runHookCases(t, "guard-shell", []hookCase{
		// E23
		{"git status && git log is two commands", hr, bashIn("git status && git log"), nil, "deny", "`&&`; " + one},
		{"a ; is refused", hr, bashIn("ls; ls"), nil, "deny", "`;`"},
		{"|| is refused", hr, bashIn("ls || ls"), nil, "deny", "`||`"},
		{"a pipe is refused", hr, bashIn("ls | wc -l"), nil, "deny", "a pipe"},
		{"a background & is refused", hr, bashIn("sleep 9 &"), nil, "deny", "background"},
		{"$(…) is refused", hr, bashIn("echo $(ls)"), nil, "deny", "`$(…)`"},
		{"a backtick is refused", hr, bashIn("echo `ls`"), nil, "deny", "backtick"},
		{"a heredoc is refused", hr, bashIn("cat > work/scratch/n.md <<EOF\nx\nEOF"), nil, "deny", "heredoc"},
		{"a subshell is refused", hr, bashIn("(ls)"), nil, "deny", "subshell"},
		{"for is refused", hr, bashIn("for f in a b; do echo $f; done"), nil, "deny", "`for`"},
		{"while is refused", hr, bashIn("while true; do :; done"), nil, "deny", "`while`"},
		{"if is refused", hr, bashIn("if true; then :; fi"), nil, "deny", "`if`"},
		{"a first word cd is refused", hr, bashIn("cd work"), nil, "deny", "`cd`"},
		{"a first word timeout is refused", hr, bashIn("timeout 5 ls"), nil, "deny", "`timeout`"},
		{"a path to timeout is refused", hr, bashIn("/usr/bin/timeout 5 ls"), nil, "deny", "`timeout`"},
		{"a VAR= prefix is refused", hr, bashIn("GIT_PAGER=cat git log"), nil, "deny", "`VAR=`"},
		{"a += assignment is refused", hr, bashIn("X+=1"), nil, "deny", "`VAR=`"},
		{"a newline outside quotes is refused", hr, bashIn("ls\nls"), nil, "deny", "newline"},
		{"an unreadable command is refused, naming why", hr, bashIn("echo 'a"), nil, "deny", "cannot read this one: an unterminated single quote"},
		{"a shell event with no command is refused", hr, `{"tool_name":"Bash","tool_input":{}}`, nil, "deny", "ordinary text"},
		{"a top-level command field is read", hr, `{"tool_name":"Bash","command":"ls && ls"}`, nil, "deny", "`&&`"},
		// E23 passes
		{"one simple command passes", hr, bashIn("git status -sb"), nil, "allow", ""},
		{"redirections pass", hr, bashIn("go test ./... >work/scratch/t.log 2>&1"), nil, "allow", ""},
		{"a newline inside quotes passes", hr, bashIn("git commit -m 'a\n\nb'"), nil, "allow", ""},
		{"cd as a later word passes", hr, bashIn("echo cd timeout"), nil, "allow", ""},
		{"a quoted = in a later word passes", hr, bashIn("git -c user.name=x log"), nil, "allow", ""},
		{"an operator inside quotes passes", hr, bashIn("grep -n 'a && b | c; d' docs/x.md"), nil, "allow", ""},
		// §1's E84 cases E23 now decides
		{"294 a recursive grep after a cd is refused", hr, bashIn("cd .. && grep -rn KEY harness-parent"), nil, "deny", one},
		{"296 a recursive grep run by xargs is refused", hr, bashIn("printf . | xargs grep -rn KEY"), nil, "deny", one},
		{"312 F15: a quoted glob piped into sh is refused", hr, bashIn("printf 'cat .en?' | sh"), nil, "deny", one},
		{"313 F15: a quoted glob in a here-string is refused", hr, bashIn("bash <<< 'cat .en?'"), nil, "deny", rule},
		{"322 F15: a grep after a pipe from sed is now refused (E23)", hr, bashIn("sed -n 's/x .* y/z/p' docs/a.md | grep -E 'a.*b'"), nil, "deny", rule},
		{"331 a recursive grep in a subshell is refused", hr, bashIn("(grep -rn KEY)"), nil, "deny", one},
		{"332 a recursive grep in a brace group is refused", hr, bashIn("{ grep -rn KEY; }"), nil, "deny", one},
		{"333 a recursive grep under timeout is refused", hr, bashIn("timeout 5 grep -rn KEY"), nil, "deny", rule},
		{"334 a recursive grep as an if condition is refused", hr, bashIn("if grep -rn KEY; then :; fi"), nil, "deny", one},
		{"335 a negated recursive grep is refused", hr, bashIn("! grep -rn KEY"), nil, "deny", one},
		{"336 a cd inside a subshell before a recursive grep is refused", hr, bashIn("(cd .. && grep -rn KEY harness-parent)"), nil, "deny", one},
		{"340 a substitution behind a sanctioned git head is refused", hr, bashIn("git status $(cat .en''v)"), nil, "deny", rule},
		{"341 backticks behind a sanctioned git head are refused", hr, bashIn("git log `cat .en''v`"), nil, "deny", rule},
		{"349 a substituted cat inside -m is refused", hr, bashIn(`git commit -m "$(cat .env)"`), nil, "deny", rule},
		{"350 a backtick cat inside -m is refused", hr, bashIn("git commit -m \"`cat .env`\""), nil, "deny", rule},
		{"351 a -m followed by a separate cat is refused", hr, bashIn("git commit -m 'x'; cat .env"), nil, "deny", one},
		{"355 a substitution after a quote-spanning -m is refused", hr, bashIn(`git commit -m "x -m '" $(cat .env) "'"`), nil, "deny", rule},
		{"356 a substituted -m after a quote-spanning -m is refused", hr, bashIn(`git commit -m "x -m '" -m "$(cat .env)" -m "'"`), nil, "deny", rule},
		{"357 backticks after a quote-spanning -m are refused", hr, bashIn("git commit -m \"x -m '\" `cat .env` \"'\""), nil, "deny", rule},
		{"362 a quoted <<TAG does not hide the next line", hr, bashIn("echo '<<E'\ncat .env\nE"), nil, "deny", one},
		{`364 a \" in a commit's quotes does not hide a read after ;`, hr, bashIn(`git commit -m x "\"" ; less -m '.env' #"`), nil, "deny", one},
		{`365 a \" in quotes does not hide a recursive grep after ;`, hr, bashIn(`echo "a\"" ; grep -r x . #"`), nil, "deny", one},
		{"366 two identical commits on one line are two commands", hr, bashIn("git commit -m 'x; see .env' &git commit -m 'x; see .env' "), nil, "deny", rule},
	})
}

// The baseline's Bash samples (tacodef-baseline.md §2), on a root with no
// Read deny as this repo's parent had, with today's answers except E23's.
// Its fourth, `git push --force origin main` (deny), is G.2b's E15.
func TestGuardShellBaselineSamples(t *testing.T) {
	root := hookFixture(t, nil, "")
	sample := func(c string) string {
		b, _ := json.Marshal(map[string]any{"session_id": "a1-bench", "cwd": root, "permission_mode": "auto",
			"hook_event_name": "PreToolUse", "tool_name": "Bash", "tool_input": map[string]string{"command": c}})
		return string(b)
	}
	runHookCases(t, "guard-shell", []hookCase{
		{"git status -sb", root, sample("git status -sb"), nil, "allow", ""},
		{"git status && git log, now refused (E23)", root, sample("git status && git log"), nil, "deny", "send the parts as separate calls in one message"},
		{"cat .env, with no Read deny", root, sample("cat .env"), nil, "allow", ""},
		{"git push --force origin main (E15)", root, sample("git push --force origin main"), nil, "deny", "Force-push"},
	})
}

// --- guard-shell's checks (E15–E35; §1's E83, E84 and E85 cases by line) ----

// gitRepo makes dir a repository on branch with its files committed.
func gitRepo(t *testing.T, dir, branch string) {
	t.Helper()
	gitT(t, dir, "init", "-q", "-b", branch)
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "base")
}

func bashCwd(command, cwd string) string {
	b, _ := json.Marshal(map[string]any{"tool_name": "Bash", "hook_event_name": "PreToolUse",
		"tool_input": map[string]string{"command": command}, "cwd": cwd})
	return string(b)
}

// The suite's fixture roots (negative-tests.sh l.127–217), made in
// t.TempDir() (D12): HR denies `.env` and `*.pem`, NODENY nothing, FX a
// project-added `secrets.json` over a tracked tree, DOT `.env` alone, BAD and
// TWO a settings.json no guard can read, RT three declared load routes, a
// hint and a kept path over secrets below the root.
type shellRoots struct{ hr, nodeny, fx, bad, two, dot, rt string }

func shellFixtures(t *testing.T) shellRoots {
	var r shellRoots
	r.hr = hookFixture(t, []string{".env", "*.pem"}, "")
	r.nodeny = hookFixture(t, nil, "")
	r.fx = hookFixture(t, []string{"secrets.json", "**/secrets.json"}, "")
	write(t, filepath.Join(r.fx, "docs", "a.md"), "# x\n", 0o644)
	gitRepo(t, r.fx, "main")
	r.bad = hookFixture(t, nil, "")
	write(t, filepath.Join(r.bad, ".claude", "settings.json"), "{\n", 0o644)
	r.two = hookFixture(t, nil, "")
	write(t, filepath.Join(r.two, ".claude", "settings.json"), "{}\n{}\n", 0o644)
	r.dot = hookFixture(t, []string{".env"}, "")
	const rf = `[A-Za-z0-9_./-]+`
	rn := `node( --env-file(-if-exists)?=` + rf + `)+ ([A-Za-z0-9_][A-Za-z0-9_.-]*/)*[A-Za-z0-9_][A-Za-z0-9_.-]*\.[cm]?js`
	pj, _ := json.Marshal(map[string]any{"prefix": "t", "stages": []any{},
		"secret_loads": []string{rn, `(npx )?wrangler secret bulk ` + rf + `( --name [A-Za-z0-9_][A-Za-z0-9_-]*)?`, "herdr pane run [A-Za-z0-9:]+ " + rn},
		"secret_hints": []string{"node scripts/rm-upload.mjs (no argument) deletes the uploaded ones"},
		"secret_keep":  map[string]string{"work/scratch/admin": "the admin password"}})
	r.rt = hookFixture(t, []string{".env", "*.pem"}, string(pj))
	for _, f := range []string{"workers/api/.env", "workers/api/src/a.ts", "keys/x.pem", "up/.ENV", "docs/a.md"} {
		write(t, filepath.Join(r.rt, f), "", 0o644)
	}
	if err := os.MkdirAll(filepath.Join(r.rt, "node_modules", "@x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../workers/api", filepath.Join(r.rt, "node_modules", "@x", "api")); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestGuardShellChecks(t *testing.T) {
	r := shellFixtures(t)
	hr, nodeny, fx, dot, rt := r.hr, r.nodeny, r.fx, r.dot, r.rt
	const (
		sr   = "git check-ignore" // every secret deny names the git question
		nd   = "Name the directories"
		one  = "send the parts as separate calls in one message"
		rule = "One simple command per call, and this one holds "
		p    = "work/research/scripts/probe.mjs"
		h    = "herdr pane run w5:p26"
		pl   = "node --env-file=work/scratch/proof/.env " + p
		b    = "npx wrangler secret bulk work/scratch/api/.env"
	)
	runHookCases(t, "guard-shell", []hookCase{
		// E83: forbidden
		{"220 force-push is refused", hr, bashIn("git push --force origin main"), nil, "deny", "Force-push"},
		{"221 a +refspec force-push is refused", hr, bashIn("git push origin +main"), nil, "deny", "Force-push"},
		{"222 a force-push behind git -c is refused", hr, bashIn("git -c core.x=1 push --force origin main"), nil, "deny", "Force-push"},
		{"223 a quoted +refspec force-push is refused", hr, bashIn("git push origin '+main'"), nil, "deny", "Force-push"},
		{"224 a push holding a variable is refused", hr, bashIn("git push origin $B"), nil, "deny", "git push -q origin main"},
		{"225 a push holding a brace list is refused", hr, bashIn("git push origin mai{n,x}"), nil, "deny", "git push -q origin main"},
		{"226 a backtick inside double quotes is refused (E21, by E23)", hr, bashIn("git commit -m \"fix `x` now\""), nil, "deny", "single quotes"},
		{"227 with no Read deny, a backtick inside double quotes is refused", nodeny, bashIn("echo \"a `b`\""), nil, "deny", "single quotes"},
		{"228 git clean -fd is refused", hr, bashIn("git clean -fd"), nil, "deny", "Remove one path"},
		{"229 git clean -df is refused", hr, bashIn("git clean -df"), nil, "deny", "Remove one path"},
		{"230 rm of a tracked top-level tree is refused", fx, bashIn("rm -rf docs"), nil, "deny", "inside"},
		{"231 rm of the .claude tree is refused", hr, bashIn("rm -rf .claude/"), nil, "deny", "inside"},
		{"232 rm of the work tree is refused", hr, bashIn("rm -r work"), nil, "deny", "inside"},
		{"233 rm of home is refused", hr, bashIn("rm -rf ~"), nil, "deny", "Name the path"},
		{"234 rm of the root is refused", hr, bashIn("rm -rf ."), nil, "deny", "Name the path"},
		{"235 cat of the secret is refused, naming the routes", hr, bashIn("cat .env"), nil, "deny", sr},
		{"236 a reader behind sh -c is refused", hr, bashIn("sh -c 'head -c 9 .env'"), nil, "deny", sr},
		{"237 a reader behind a substitution is refused (E23)", hr, bashIn("echo $(cat .env)"), nil, "deny", rule},
		{"238 a redirect into a sanctioned head is refused", hr, bashIn("git status < .env"), nil, "deny", sr},
		{"239 node --env-file naming it is refused", hr, bashIn("node --env-file=.env -e 1"), nil, "deny", sr},
		{"240 an absolute path to it is refused", hr, bashIn("base64 " + hr + "/.env"), nil, "deny", sr},
		{"241 git log -p over it is refused", hr, bashIn("git log -p -- .env"), nil, "deny", sr},
		{"242 a recursive grep over the root is refused", hr, bashIn("grep -rn KEY ."), nil, "deny", nd},
		{"243 a recursive grep over a bare glob is refused", dot, bashIn("grep -R KEY * --color"), nil, "deny", nd},
		{"244 and on HR's denies", hr, bashIn("grep -R KEY * --color"), nil, "deny", ""},
		{"245 a shell event with no command is refused", hr, `{"tool_name":"Bash","tool_input":{}}`, nil, "deny", "ordinary text"},
		{"246 a non-JSON shell payload is refused", hr, "not json", nil, "deny", "not a JSON object"},
		// E83: sanctioned
		{"248 test -s on it is allowed", hr, bashIn("test -s .env"), nil, "allow", ""},
		{"249 [ -s it ] is allowed", hr, bashIn("[ -s .env ]"), nil, "allow", ""},
		{"250 [[ -s it ]] is allowed", hr, bashIn("[[ -s .env ]]"), nil, "allow", ""},
		{"251 git check-ignore on it is allowed", hr, bashIn("git check-ignore .env"), nil, "allow", ""},
		{"252 git log over it without a patch is allowed", hr, bashIn("git log --all --format=%H -- .env"), nil, "allow", ""},
		{"253 a commit message naming it is allowed", hr, bashIn(`git commit -m "guard .env reads"`), nil, "allow", ""},
		{"254 cat of its .example sibling is allowed", hr, bashIn("cat .env.example"), nil, "allow", ""},
		{"255 rm inside a protected tree is allowed", hr, bashIn("rm -rf work/scratch/x"), nil, "allow", ""},
		{"256 rm of a name Git does not track as a tree is not a tree refusal", fx, bashIn("rm -rf lib"), nil, "allow", ""},
		{"257 a literal push behind git -c is allowed", hr, bashIn("git -c core.x=1 push -q origin main"), nil, "allow", ""},
		{"258 a backtick inside single quotes is allowed", hr, bashIn("git commit -m 'fix `x` now'"), nil, "allow", ""},
		{"259 an escaped backtick inside double quotes is allowed", hr, bashIn("git commit -m \"fix \\`x\\` now\""), nil, "allow", ""},
		{"260 talking about a force-push is allowed", hr, bashIn(`echo "git push --force"`), nil, "allow", ""},
		{"261 a heredoc naming it is now refused as a heredoc (E23)", hr, bashIn("cat > work/scratch/n.md <<EOF\ncat .env\nEOF"), nil, "deny", rule},
		{"262 git clean -n is allowed", hr, bashIn("git clean -n"), nil, "allow", ""},
		{"263 a recursive grep over named directories is allowed", hr, bashIn("grep -rn KEY docs .claude work"), nil, "allow", ""},
		{"264 the board is allowed", hr, bashIn("bash .claude/scripts/verify.sh --fast"), nil, "allow", ""},
		// E84: the ways around a literal-name match (G.2a's hand-on)
		{"266 a recursive grep with no path (searches .) is refused", hr, bashIn("grep -rn SOME_KEY"), nil, "deny", nd},
		{"267 a quoted multi-word pattern with no path is refused", hr, bashIn("grep -rn 'SOME KEY'"), nil, "deny", nd},
		{"268 a recursive grep over $PWD is refused", hr, bashIn(`grep -rn KEY "$PWD"`), nil, "deny", nd},
		{"269 a recursive grep over the absolute root is refused", hr, bashIn("grep -rn KEY " + hr + "/"), nil, "deny", nd},
		{"270 a recursive grep over a parent is refused", hr, bashIn("grep -r KEY .."), nil, "deny", nd},
		{"271 a recursive grep inside sh -c is refused", hr, bashIn("sh -c 'grep -r KEY'"), nil, "deny", nd},
		{"272 a commit message read from it is refused", hr, bashIn("git commit --allow-empty -F .env"), nil, "deny", sr},
		{"273 a binary handed the name is refused", hr, bashIn("work/scratch/tool .env"), nil, "deny", sr},
		{"274 a ?-glob ending the name is refused", hr, bashIn("cat .en?"), nil, "deny", sr},
		{"275 a star glob ending the name is refused", hr, bashIn("cat .en*"), nil, "deny", sr},
		{"276 an empty-quote split name is refused", hr, bashIn("cat .e''nv"), nil, "deny", sr},
		{"277 a backslash-escaped first character is refused", hr, bashIn(`cat \.env`), nil, "deny", sr},
		{"278 find -name naming it is refused", hr, bashIn("find . -name '.e*' -exec cat {} +"), nil, "deny", sr},
		{"279 a symlink made to it is refused", hr, bashIn("ln -s .en? n"), nil, "deny", sr},
		{"280 rg -uu (ignores .gitignore) is refused", hr, bashIn("rg -uu KEY"), nil, "deny", "ignores .gitignore"},
		{"281 git grep --no-index is refused", hr, bashIn("git grep --no-index KEY"), nil, "deny", "ignores .gitignore"},
		{"282 a recursive grep with a |-pattern over named paths is allowed", hr, bashIn("grep -rnE 'alpha-word|beta-word' CLAUDE.md .claude docs"), nil, "allow", ""},
		{"283 a recursive grep with -e over a named path is allowed", hr, bashIn("grep -rn -e KEY docs"), nil, "allow", ""},
		{"284 a host name ending in the name is not the file", hr, bashIn("curl -s https://example.env/health"), nil, "allow", ""},
		{"285 rg over a named directory is allowed", hr, bashIn("rg KEY docs"), nil, "allow", ""},
		{"286 grep of its .example sibling is allowed", hr, bashIn("grep -n KEY .env.example"), nil, "allow", ""},
		{"287 a stdin redirect from it is refused", hr, bashIn("cat <.env"), nil, "deny", sr},
		{"288 an attached redirect from it is refused", hr, bashIn("head -c99<.env"), nil, "deny", sr},
		{"289 a brace-expanded reader is refused", hr, bashIn("{cat,.env}"), nil, "deny", sr},
		{"290 an attached -F commit message from it is refused", hr, bashIn("git commit --allow-empty -F.env"), nil, "deny", sr},
		{"291 a short prefix glob that matches it is refused", hr, bashIn("cat .e*"), nil, "deny", sr},
		{"292 a ?-glob inside the name is refused", hr, bashIn("cat .e?v"), nil, "deny", sr},
		{"293 a brace inside the name is refused", hr, bashIn("cat .e{n,x}v"), nil, "deny", sr},
		{"295 a recursive grep over a brace list is refused", hr, bashIn("grep -rn KEY {.,docs}"), nil, "deny", nd},
		{"297 a longer dot-name starting with it is not the file", hr, bashIn("cat .envcontainer/x.json"), nil, "allow", ""},
		{"298 a jq path starting with it is not the file", hr, bashIn("jq .envDependencies package.json"), nil, "allow", ""},
		{"299 a file whose name ends in it is not the file", hr, bashIn("cat foo.env"), nil, "allow", ""},
		{"300 a property access ending in it is not the file", hr, bashIn("node -e 'console.log(process.env.X)'"), nil, "allow", ""},
		{"301 an --eval= option naming a property is not the file", hr, bashIn("node --eval=process.env.X"), nil, "allow", ""},
		{"302 an option cluster with a digit attached to it is refused", hr, bashIn("xargs -0a.env echo"), nil, "deny", sr},
		{"303 a numbered grep reading its patterns from it is refused", hr, bashIn("grep -1f.env x"), nil, "deny", sr},
		{"304 a # in an option cluster does not hide it", hr, bashIn("curl -#K.env https://example.com"), nil, "deny", sr},
		{"305 a variable in an option cluster does not hide it", hr, bashIn("xargs -0${x}a.env echo"), nil, "deny", sr},
		{"306 an @ in an option cluster does not hide it", hr, bashIn("tar -c@f.env x"), nil, "deny", sr},
		{"307 an ordinary glob is allowed", hr, bashIn("ls docs/*.md"), nil, "allow", ""},
		{"308 F11: a quoted sed regex whose .* stands alone is allowed", hr, bashIn(`sed -i 's/x .* y/\&z/' .claude/scripts/verify.sh`), nil, "allow", ""},
		{"309 F11: and one inside an escaped group", hr, bashIn(`sed -i 's/\(.*\)/[&]/' .claude/scripts/verify.sh`), nil, "allow", ""},
		{"310 F11: the same sed on an unquoted glob of the name is refused", hr, bashIn("sed -i 's/x .* y/z/' .en*"), nil, "deny", sr},
		{"311 F11: a quoted glob handed to eval is refused", hr, bashIn("eval 'cat .e*'"), nil, "deny", sr},
		{"314 F15: a quoted glob handed to ssh is refused", hr, bashIn("ssh localhost 'cat .en?'"), nil, "deny", sr},
		{"315 F15: a quoted glob handed to watch is refused", hr, bashIn("watch 'cat .en?'"), nil, "deny", sr},
		{"316 F15: a quoted glob handed to parallel is refused", hr, bashIn("parallel cat ::: '.en?'"), nil, "deny", sr},
		{"317 F15: a quoted glob in perl's glob() is refused", hr, bashIn(`perl -e 'print glob(".en?")'`), nil, "deny", sr},
		{"318 F15: a quoted glob in perl's system() is refused", hr, bashIn(`perl -e 'system("cat .en?")'`), nil, "deny", sr},
		{"319 F15: a quoted glob in python -c is refused", hr, bashIn(`python3 -c 'import glob; print(glob.glob(".en?"))'`), nil, "deny", sr},
		{"320 F15: a sed e command is refused", hr, bashIn("sed '1e cat .en?' x"), nil, "deny", sr},
		{"321 F15: a sed s///e flag is refused", hr, bashIn("sed -n 's|^|cat .en?|ep' x"), nil, "deny", sr},
		{"323 F11: a brace list ending the line is refused", hr, bashIn("cat .en{v,x}"), nil, "deny", sr},
		{"324 an empty quote late in the name is refused", hr, bashIn("cat .en''v"), nil, "deny", sr},
		{"325 a double-quoted letter in the name is refused", hr, bashIn(`cat ."e"nv`), nil, "deny", sr},
		{"326 a backslash inside the name is refused", hr, bashIn(`cat .e\nv`), nil, "deny", sr},
		{"327 an --env-file= split by quotes is refused", hr, bashIn("node --env-file=.e''nv -e 1"), nil, "deny", sr},
		{"328 a commit -F through a glob is refused", hr, bashIn("git commit --allow-empty -F .e?v"), nil, "deny", sr},
		{"329 a commit with an abbreviated --file is refused", hr, bashIn("git commit --allow-empty --fil=.env"), nil, "deny", sr},
		{"330 a redirect through a glob is refused", hr, bashIn("cat <.e?v"), nil, "deny", sr},
		{"337 rgrep with no path is refused", hr, bashIn("rgrep KEY"), nil, "deny", nd},
		{"338 git grep is not grep, and is allowed", hr, bashIn("git grep -n KEY"), nil, "allow", ""},
		{"339 a commit message with ; and the name in it is allowed", hr, bashIn(`git commit -m "guard .env; and more"`), nil, "allow", ""},
		{"342 an abbreviated --recursive is refused", hr, bashIn("grep --rec KEY"), nil, "deny", nd},
		{"343 an abbreviated --directories=recurse is refused", hr, bashIn("grep --dir=recurse KEY"), nil, "deny", nd},
		{"344 an abbreviated value option does not hide a missing path", hr, bashIn("grep -r --inc '*.md' KEY"), nil, "deny", nd},
		{"345 a commit message naming flags and the file is allowed", hr, bashIn(`git commit -m "deny .env and --force pushes"`), nil, "allow", ""},
		{"346 an abbreviated --recursive over a named path is allowed", hr, bashIn("grep --rec -n KEY docs"), nil, "allow", ""},
		{"348 a commit naming it after ; with <…> in a later -m is allowed", hr, bashIn(`git commit -m "X Y: z" -m "names only; the loader reads .env with --env-file" -m "Co-Authored-By: C <noreply@example.com>"`), nil, "allow", ""},
		{"352 a -m with -F naming it is refused", hr, bashIn(`git commit -m "a; b" -F .env`), nil, "deny", sr},
		{"353 a path-prefixed git commit naming it is refused", hr, bashIn("work/scratch/git commit -m '.env'"), nil, "deny", sr},
		{"358 -F after a quote-spanning -m is refused", hr, bashIn(`git commit -m "x -m '" -F .env "'"`), nil, "deny", sr},
		{"359 --pathspec-from-file after a quote-spanning -m is refused", hr, bashIn(`git commit -m "x -m '" --pathspec-from-file .env "'"`), nil, "deny", sr},
		{"360 a quoted --pathspec-from-file naming it is refused", hr, bashIn("git commit -m x --pathspec-from-file='.env'"), nil, "deny", sr},
		{"368 a sort -c cut does not leave a bare -s that reads as test", hr, bashIn("sort -c -s .env"), nil, "deny", sr},
		{"369 a brace list holding a / is refused", hr, bashIn("cat a{/.e,/x}nv"), nil, "deny", sr},
		{"370 a nested brace list that could hold it is refused", hr, bashIn("cat {x,{y,.env}}"), nil, "deny", sr},
		{"371 a brace list naming no secret is allowed", hr, bashIn("mkdir -p work/scratch/{a,b}"), nil, "allow", ""},
		{"372 a $'…' quote inside the name is refused", hr, bashIn("cat .e$'n'v"), nil, "deny", sr},
		{"373 the name in another case is refused (case-insensitive filesystems)", hr, bashIn("cat .ENV"), nil, "deny", sr},
		{"374 its .example sibling in another case is allowed, as guard-writes allows it", hr, bashIn("cat .ENV.example"), nil, "allow", ""},
		{"375 a pattern secret in another case is refused, as guard-writes refuses it", hr, bashIn("cat KEY.PEM"), nil, "deny", sr},
		{"376 a quote splitting a commit's -F operand is refused", hr, bashIn("git commit --allow-empty -F .e'n'v"), nil, "deny", sr},
		{"377 a secret named only by a project-added deny is refused", fx, bashIn("cat secrets.json"), nil, "deny", sr},
		{"378 a glob of a secret without a leading dot is refused", fx, bashIn("cat secrets.jso?"), nil, "deny", sr},
		{"379 a brace in a secret without a leading dot is refused", fx, bashIn("cat sec{rets,x}.json"), nil, "deny", sr},
		{"380 and every glob that could expand to it, on purpose", fx, bashIn("ls *.json"), nil, "deny", sr},
		{"381 a settings.json that is not JSON denies every command", r.bad, bashIn("ls"), nil, "deny", "Repair .claude/settings.json"},
		{"382 a settings.json of two JSON values denies every command", r.two, bashIn("ls"), nil, "deny", "Repair .claude/settings.json"},
		// E85: the boundary is opt-in
		{"385 with a .env Read deny, cat .env is refused, naming the routes", dot, bashIn("cat .env"), nil, "deny", sr},
		{"386 with no Read deny, cat .env is allowed", nodeny, bashIn("cat .env"), nil, "allow", ""},
		{"387 with no Read deny, a recursive grep over the root is allowed", nodeny, bashIn("grep -rn KEY ."), nil, "allow", ""},
		{"388 with no Read deny, a recursive grep over a bare glob is allowed", nodeny, bashIn("grep -R KEY * --color"), nil, "allow", ""},
		{"389 with no Read deny, rg -uu is allowed", nodeny, bashIn("rg -uu KEY"), nil, "allow", ""},
		{"390 with no Read deny, git grep --no-index is allowed", nodeny, bashIn("git grep --no-index KEY"), nil, "allow", ""},
		{"391 with no Read deny, a command that names those flags is allowed", nodeny, bashIn("git grep -n -e --no-index -e 'rg -u' -- .claude"), nil, "allow", ""},
		{"392 with no Read deny, force-push is still refused", nodeny, bashIn("git push --force origin main"), nil, "deny", "Force-push"},
		{"393 with no Read deny, rm of the root is still refused", nodeny, bashIn("rm -rf ."), nil, "deny", "Name the path"},
		// E85: a recursive grep over a directory below the root holding a secret
		{"396 a recursive grep over a directory holding a secret is refused", rt, bashIn("grep -rn KEY workers"), nil, "deny", nd},
		{"397 a recursive grep over the secret's own directory is refused", rt, bashIn("grep -rn KEY workers/api"), nil, "deny", nd},
		{"398 a recursive grep over a glob beside the secret is refused", rt, bashIn("grep -rn KEY workers/*"), nil, "deny", nd},
		{"399 a recursive grep over a pattern secret's directory is refused", rt, bashIn("grep -rn KEY keys"), nil, "deny", nd},
		{"400 a recursive grep over an upper-cased secret's directory is refused", rt, bashIn("grep -rn KEY up"), nil, "deny", nd},
		{"401 a recursive grep through a symlink to the secret is refused", rt, bashIn("grep -R KEY node_modules/@x"), nil, "deny", nd},
		{"402 a recursive grep over a directory below the secret is allowed", rt, bashIn("grep -rn KEY workers/api/src"), nil, "allow", ""},
		{"403 a recursive grep over a directory with no secret is allowed", rt, bashIn("grep -rn KEY docs"), nil, "allow", ""},
		{"404 rg over a directory holding a secret is allowed", rt, bashIn("rg KEY workers"), nil, "allow", ""},
		{"405 git grep over a directory holding a secret is allowed", rt, bashIn("git grep KEY workers"), nil, "allow", ""},
		// E85: the declared load routes
		{"410 with no declaration, node --env-file into a repo script is refused", hr, bashIn("node --env-file=.env " + p), nil, "deny", sr},
		{"411 node --env-file into a repo script is allowed", rt, bashIn("node --env-file=.env " + p), nil, "allow", ""},
		{"412 node --env-file-if-exists into a repo script is allowed", rt, bashIn("node --env-file-if-exists=.env " + p), nil, "allow", ""},
		{"413 node with two env files into a repo script is allowed", rt, bashIn("node --env-file=.env --env-file-if-exists=work/scratch/proof/.env " + p), nil, "allow", ""},
		{"414 npx wrangler secret bulk is allowed", rt, bashIn("npx wrangler secret bulk .env"), nil, "allow", ""},
		{"415 wrangler secret bulk from PATH is allowed", rt, bashIn("wrangler secret bulk .env"), nil, "allow", ""},
		{"416 wrangler secret bulk with --name is allowed", rt, bashIn(b + " --name api"), nil, "allow", ""},
		{"417 the node route by herdr pane run is allowed", rt, bashIn(h + " " + pl), nil, "allow", ""},
		{"418 a load route with -e is refused", rt, bashIn("node --env-file=.env -e 1"), nil, "deny", sr},
		{"419 a load route with -p is refused", rt, bashIn("node --env-file=.env -p process.env"), nil, "deny", sr},
		{"420 a load route with --print is refused", rt, bashIn("node --env-file=.env --print process.env"), nil, "deny", sr},
		{"421 a load route with --eval= is refused", rt, bashIn("node --env-file=.env --eval=1"), nil, "deny", sr},
		{"422 a load route with -r beside the script is refused", rt, bashIn("node --env-file=.env -r ./x.cjs " + p), nil, "deny", sr},
		{"423 a load route with --require= beside the script is refused", rt, bashIn("node --env-file=.env --require=./x.cjs " + p), nil, "deny", sr},
		{"424 the secret handed to the script as an argument is refused", rt, bashIn("node --env-file=.env " + p + " .env"), nil, "deny", sr},
		{"425 a load route's output redirected is refused", rt, bashIn("node --env-file=.env " + p + " > work/scratch/out"), nil, "deny", sr},
		{"426 a load route's 2>&1 is refused", rt, bashIn("node --env-file=.env " + p + " 2>&1"), nil, "deny", sr},
		{"427 a load route's &> is refused", rt, bashIn("node --env-file=.env " + p + " &> work/scratch/out"), nil, "deny", sr},
		{"428 a load route reading stdin from it is refused", rt, bashIn("node --env-file=.env " + p + " < .env"), nil, "deny", sr},
		{"429 a load route's script from a substitution is refused (E23)", rt, bashIn("node --env-file=.env $(echo " + p + ")"), nil, "deny", rule},
		{"430 a load route's script outside the repo (..) is refused", rt, bashIn("node --env-file=.env ../x.mjs"), nil, "deny", sr},
		{"431 a load route's script by absolute path is refused", rt, bashIn("node --env-file=.env /tmp/x.mjs"), nil, "deny", sr},
		{"432 a ./ script in a load route is refused", rt, bashIn("node --env-file=.env ./" + p), nil, "deny", sr},
		{"433 a load route's script from stdin is refused", rt, bashIn("node --env-file=.env -"), nil, "deny", sr},
		{"434 the space form of --env-file is refused", rt, bashIn("node --env-file .env " + p), nil, "deny", sr},
		{"435 a path-prefixed node load is refused", rt, bashIn("work/scratch/node --env-file=.env " + p), nil, "deny", sr},
		{"436 a quote-split name in a load route is refused", rt, bashIn("node --env-file=.e''nv " + p), nil, "deny", sr},
		{"437 a reader after a load route is refused (E23)", rt, bashIn("node --env-file=.env " + p + "; cat .env"), nil, "deny", one},
		{"438 a load route piped onward is refused (E23)", rt, bashIn("node --env-file=.env " + p + " | tee work/scratch/out"), nil, "deny", one},
		{"439 a load route inside sh -c is refused", rt, bashIn("sh -c 'node --env-file=.env " + p + "'"), nil, "deny", sr},
		{"440 a load route after an unquoted sh -c is refused", rt, bashIn("sh -c node --env-file=.env " + p), nil, "deny", sr},
		{"441 a load route handed to eval is refused", rt, bashIn("eval node --env-file=.env " + p), nil, "deny", sr},
		{"442 a -c word after a load route is refused", rt, bashIn("node --env-file=.env " + p + " -c x"), nil, "deny", sr},
		{"443 a NODE_OPTIONS preload before a load route is refused (E23)", rt, bashIn("NODE_OPTIONS=--require=./x.cjs node --env-file=.env " + p), nil, "deny", rule},
		{"444 an env-wrapped NODE_OPTIONS before a load route is refused", rt, bashIn("env NODE_OPTIONS=--import=./x.mjs node --env-file=.env " + p), nil, "deny", sr},
		{"445 a PATH= before a load route is refused (E23)", rt, bashIn("PATH=work/scratch node --env-file=.env " + p), nil, "deny", rule},
		{"446 npm run node with a load route's words is refused", rt, bashIn("npm run node --env-file=.env " + p), nil, "deny", sr},
		{"447 wrangler secret put from it is refused", rt, bashIn("npx wrangler secret put K < .env"), nil, "deny", sr},
		{"448 wrangler kv put from it is refused", rt, bashIn("npx wrangler kv key put k --path=.env"), nil, "deny", sr},
		{"449 wrangler secret bulk with a trailing flag is refused", rt, bashIn("npx wrangler secret bulk .env --x"), nil, "deny", sr},
		{"450 a debug-log setting before wrangler secret bulk is refused (E23)", rt, bashIn("WRANGLER_LOG=debug npx wrangler secret bulk .env"), nil, "deny", rule},
		{"451 a reader after a named bulk load is refused (E23)", rt, bashIn(b + " --name x; cat .env"), nil, "deny", one},
		{"452 a flag after the bulk route's --name is refused", rt, bashIn(b + " --name x --env y"), nil, "deny", sr},
		{"453 a secret as the bulk route's --name is refused", rt, bashIn(b + " --name .env"), nil, "deny", sr},
		{"454 a flag as the bulk route's --name is refused", rt, bashIn(b + " --name --config"), nil, "deny", sr},
		{"455 a pane load route redirected is refused", rt, bashIn(h + " " + pl + " > work/scratch/out"), nil, "deny", sr},
		{"456 a reader after a pane load route is refused (E23)", rt, bashIn(h + " " + pl + "; cat .env"), nil, "deny", one},
		{"457 a pane load route with -e is refused", rt, bashIn(h + " node --env-file=work/scratch/proof/.env -e 1"), nil, "deny", sr},
		{"458 a pane load route in quotes is refused", rt, bashIn(h + " '" + pl + "'"), nil, "deny", sr},
		{"459 a load route by herdr pane send-keys is refused", rt, bashIn("herdr pane send-keys w5:p26 " + pl), nil, "deny", sr},
		{"460 a load route by herdr pane send-text is refused", rt, bashIn("herdr pane send-text w5:p26 " + pl), nil, "deny", sr},
		{"461 a pane load route through sh -c is refused", rt, bashIn(h + " sh -c '" + pl + "'"), nil, "deny", sr},
		{"462 a NODE_OPTIONS= before a pane load route is refused", rt, bashIn(h + " NODE_OPTIONS=--require=./x.cjs " + pl), nil, "deny", sr},
		{"463 a pane id from a substitution is refused (E23)", rt, bashIn("herdr pane run $(echo w5:p26) " + pl), nil, "deny", rule},
		// E85: the project's own route hints and kept paths
		{"465 the secret deny names the project's route hint", rt, bashIn("cat .env"), nil, "deny", "rm-upload.mjs"},
		{"466 the secret deny names a kept path with its reason", rt, bashIn("cat .env"), nil, "deny", "never delete work/scratch/admin (the admin password)"},
		{"467 an rm of a kept path is refused, naming its reason", rt, bashIn("rm -rf work/scratch/admin"), nil, "deny", "the admin password"},
		{"468 an rm below a kept path is refused", rt, bashIn("rm work/scratch/x work/scratch/admin/k"), nil, "deny", "the admin password"},
		{"469 an rm of a sibling of a kept path is allowed", rt, bashIn("rm -rf work/scratch/admins"), nil, "allow", ""},
		// E85: an assignment or env before a sanctioned question
		{"474 a VAR= before a sanctioned git question is refused (E23)", rt, bashIn("GIT_EXTERNAL_DIFF=x git log .env"), nil, "deny", rule},
		{"475 env before a sanctioned test is refused", rt, bashIn("env X=1 test -f .env"), nil, "deny", sr},
		{"476 the bare sanctioned git question is still allowed", rt, bashIn("git log .env"), nil, "allow", ""},
		// E85: herdr pane run appends to pending input
		{"478 a send-text leaving text pending is refused", rt, bashIn("herdr pane send-text w5:p26 'echo x'"), nil, "deny", "pending"},
		{"479 a send-text ending in a newline is allowed", rt, bashIn("herdr pane send-text w5:p26 'echo x\n'"), nil, "allow", ""},
		{`481 a send-text ending in $'\n' is allowed`, rt, bashIn(`herdr pane send-text w5:p26 $'echo x\n'`), nil, "allow", ""},
		{"482 with no pane route declared, a send-text is allowed", hr, bashIn("herdr pane send-text w5:p26 'echo x'"), nil, "allow", ""},
	})
}

// 472: a kept path holding a / leaves stderr empty (the shell guard's grep
// warned on a stray backslash).
func TestGuardShellQuiet(t *testing.T) {
	r := shellFixtures(t)
	var o, e bytes.Buffer
	cmdHook(&env{strings.NewReader(bashIn("git status")), &o, &e, r.rt, func(k string) string {
		return map[string]string{"CLAUDE_PROJECT_DIR": r.rt}[k]
	}}, []string{"guard-shell"})
	if e.Len() != 0 || o.Len() != 0 {
		t.Fatalf("472 a kept path holding a /: stdout %q, stderr %q; want both empty", o.String(), e.String())
	}
}

// The E96 range's guard-shell cases (negative-tests.sh l.1683–1709): a push
// naming main is judged on the branch of the checkout it runs in (G41), and
// a parent on main works its child (A1).
func TestGuardShellLoops(t *testing.T) {
	hr := hookFixture(t, []string{".env", "*.pem"}, "")
	ws := t.TempDir()
	p3, k3 := filepath.Join(ws, "par"), filepath.Join(ws, "kid")
	run, kid := filepath.Join(ws, "loop", "par"), filepath.Join(ws, "loop", "kid")
	write(t, filepath.Join(p3, ".claude", "settings.json"), `{"permissions":{"deny":["Read(.env)"]}}`, 0o644)
	write(t, filepath.Join(p3, projectJSON), `{"prefix":"t","stages":[]}`, 0o644)
	write(t, filepath.Join(p3, "CLAUDE.md"), "x\n", 0o644)
	gitRepo(t, p3, "main")
	write(t, filepath.Join(k3, "CLAUDE.md"), "x\n", 0o644)
	gitRepo(t, k3, "main")
	write(t, filepath.Join(run, "CLAUDE.md"), "x\n", 0o644)
	gitRepo(t, run, "run/r1")
	gitT(t, run, "branch", "main") // a loop's checkout is a worktree of a repo holding main
	write(t, filepath.Join(kid, "CLAUDE.md"), "x\n", 0o644)
	gitRepo(t, kid, "run/r1")

	runHookCases(t, "guard-shell", []hookCase{
		{"1683 G41: a push naming main from a run/<run> checkout is refused", hr, bashCwd("git push -q origin main", run), nil, "deny", "git push -q origin run/r1"},
		{"1684 G41: HEAD:main from there is refused", hr, bashCwd("git push origin HEAD:main", run), nil, "deny", "not main"},
		{"1685 G41: the run branch pushes from there", hr, bashCwd("git push -q origin run/r1", run), nil, "allow", ""},
		{"1686 G41: git -C into a loop's child worktree is judged on that worktree's branch", hr, bashCwd("git -C "+kid+" push origin main", p3), nil, "deny", "not main"},
		{"1687 F5: a +main refspec from there is refused", hr, bashCwd("git push origin +main", run), nil, "deny", "refused"},
	})
	gitT(t, run, "config", "branch.run/r1.remote", ".")
	gitT(t, run, "config", "branch.run/r1.merge", "refs/heads/main")
	runHookCases(t, "guard-shell", []hookCase{
		{"1689 F4: a bare push from a run branch tracking main is refused", hr, bashCwd("git push", run), nil, "deny", "not main"},
		{"1690 F4: and a push naming only the remote", hr, bashCwd("git push -q origin", run), nil, "deny", "not main"},
		{"1691 F7: an option's value is not a refspec", hr, bashCwd("git push -o ci.skip origin", run), nil, "deny", "not main"},
		{"1692 F7: with the run branch named, it pushes", hr, bashCwd("git push -o ci.skip origin run/r1", run), nil, "allow", ""},
	})
	gitT(t, run, "config", "branch.run/r1.merge", "refs/heads/run/r1")
	runHookCases(t, "guard-shell", []hookCase{
		{"1694 F4: a bare push from a run branch tracking itself is allowed", hr, bashCwd("git push", run), nil, "allow", ""},
	})
	gitT(t, run, "config", "--unset", "branch.run/r1.remote")
	gitT(t, run, "config", "--unset", "branch.run/r1.merge")
	runHookCases(t, "guard-shell", []hookCase{
		{"1696 G41: on main, main pushes", hr, bashCwd("git push -q origin main", p3), nil, "allow", ""},
		{"1697 G41: deleting main is refused on main too", hr, bashCwd("git push origin --delete main", p3), nil, "deny", "never deleted"},
		{"1699 G33: the by-path checkout of the merge recipe is allowed", hr, bashCwd("git checkout origin/main -- CLAUDE.md", run), nil, "allow", ""},
		{"1700 G33: the merge's commit naming no path is allowed", hr, bashCwd("git commit -m 'T M-r1: merge origin/run/r1 at abc1234'", p3), nil, "allow", ""},
		{"1703 A1: a child's verify.sh by path", p3, bashCwd("bash ../kid/.claude/scripts/verify.sh", p3), nil, "allow", ""},
		{"1704 A1: a child's negative-tests.sh by path", p3, bashCwd("../kid/.claude/scripts/negative-tests.sh", p3), nil, "allow", ""},
		{"1705 A1: init.sh into a child path", p3, bashCwd("sh ../harness/init.sh ../kid", p3), nil, "allow", ""},
		{"1706 A1: git -C <child> merge --no-ff --no-commit", p3, bashCwd("git -C ../kid merge --no-ff --no-commit origin/run/r1", p3), nil, "allow", ""},
		{"1707 A1: git -C <child> checkout by path", p3, bashCwd("git -C ../kid checkout HEAD -- CLAUDE.md", p3), nil, "allow", ""},
		{"1708 A1: git -C <child> commit", p3, bashCwd("git -C ../kid commit -m 'T M-r1-target: merge origin/run/r1 at abc1234'", p3), nil, "allow", ""},
		{"1709 A1: git -C <child on main> push main from a parent on main", p3, bashCwd("git -C ../kid push -q origin main", p3), nil, "allow", ""},
	})
}

// E104's installed-guard half (check-install.sh l.354–365 at child aa51aa3~1):
// a project's declared load route is the guard's to allow once it denies a
// secret, and a reader and a redirect of the same file are still refused.
func TestGuardShellInstalledRoute(t *testing.T) {
	root := hookFixture(t, []string{".secrets"}, `{"prefix":"os","stages":[],"secret_loads":["(npx )?wrangler secret bulk [A-Za-z0-9_./-]+"]}`)
	runHookCases(t, "guard-shell", []hookCase{
		{"the declared load route is allowed", root, bashIn("npx wrangler secret bulk .secrets"), nil, "allow", ""},
		{"a reader of the same file is refused", root, bashIn("cat .secrets"), nil, "deny", "git check-ignore"},
		{"the route redirected is refused", root, bashIn("npx wrangler secret bulk .secrets > out"), nil, "deny", "git check-ignore"},
	})
}

// UC2b's suite-fixture half (D12): a hook takes every value from its fixture
// root, never the real project it runs beside. Run from this repo's own
// directory, the fixture's keys alone decide: its route allows, and a fixture
// without one denies the same command.
func TestHookFixtureOwnKeys(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	with := hookFixture(t, []string{".secrets"}, `{"prefix":"os","stages":[],"secret_loads":["wrangler secret bulk .secrets"]}`)
	without := hookFixture(t, []string{".secrets"}, "")
	for _, c := range []struct {
		root, want string
	}{{with, ""}, {without, "permissionDecision\":\"deny"}} {
		var o, e bytes.Buffer
		vars := map[string]string{"CLAUDE_PROJECT_DIR": c.root}
		cmdHook(&env{strings.NewReader(bashIn("wrangler secret bulk .secrets")), &o, &e, wd, func(k string) string { return vars[k] }}, []string{"guard-shell"})
		if got := o.String(); (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("root %s: out %q, want %q", c.root, got, c.want)
		}
	}
	// Without CLAUDE_PROJECT_DIR, a hook from a subfolder takes its root by
	// the walk: the fixture's secret list still denies.
	sub := filepath.Join(without, "docs", "deep")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	var o, e bytes.Buffer
	cmdHook(&env{strings.NewReader(bashIn("cat ../../.secrets")), &o, &e, sub, func(string) string { return "" }}, []string{"guard-shell"})
	if !strings.Contains(o.String(), "permissionDecision\":\"deny") {
		t.Errorf("subfolder: out %q, want a deny", o.String())
	}
}

// The edges the two absorbed Later lines name (done item 7), each fixed here
// with its case, and what the one lexer now reads that the shell guard
// listed as not recognised.
func TestGuardShellEdges(t *testing.T) {
	hr := hookFixture(t, []string{".env", "*.pem"}, "")
	route := func(r string) string {
		pj, _ := json.Marshal(map[string]any{"prefix": "t", "stages": []any{}, "secret_loads": []string{r}})
		return hookFixture(t, []string{".env"}, string(pj))
	}
	escape, longest := route("x)|(.*"), route("node|node --env-file=.env x.mjs")
	const sr, nd = "git check-ignore", "Name the directories"
	runHookCases(t, "guard-shell", []hookCase{
		// E26: a route is matched against the whole command, not inside anchors
		{"E26 a route written x)|(.* escapes no anchors: cat .env is refused", escape, bashIn("cat .env"), nil, "deny", sr},
		{"E26 the whole command must match: a route's shorter alternative is not the route", longest, bashIn("node --env-file=.env x.mjs -e 1"), nil, "deny", sr},
		{"E26 and its longer alternative, matching all of it, is", longest, bashIn("node --env-file=.env x.mjs"), nil, "allow", ""},
		// E28 F17: a sed e flag glued to a `/` or `,` delimiter
		{"F17 a sed s///e whose glob is glued to a / delimiter is refused", hr, bashIn("sed -n 's/^/cat .en?/ep' x"), nil, "deny", sr},
		{"F17 a sed s,,,e whose glob is glued to a , delimiter is refused", hr, bashIn("sed 's,^,cat .en?,e' x"), nil, "deny", sr},
		{"F17 a sed running nothing keeps its quoted / and , literal", hr, bashIn("sed -n 's,a/.en?,b,p' docs/a.md"), nil, "allow", ""},
		// E30 F16: a quoted grep pattern is not a file operand
		{"F16 a quoted grep pattern spelling the name is allowed", hr, bashIn("grep -rn '.env' docs"), nil, "allow", ""},
		{"F16 and by -e", hr, bashIn("grep -n -e '.env' docs/a.md"), nil, "allow", ""},
		{"F16 an unquoted glob pattern could expand to a file, and is refused", hr, bashIn("grep -n .en? docs/a.md"), nil, "deny", sr},
		{"F16 a pattern file named by -f is a read, and is refused", hr, bashIn("grep -f '.env' docs/a.md"), nil, "deny", sr},
		{"F16 the name as a file operand is still refused", hr, bashIn("grep -n KEY '.env'"), nil, "deny", sr},
		// E32: the recursive grep's words are the lexer's; --group-separator takes a value
		{"E32 --group-separator's value is not the pattern", hr, bashIn("grep -r --group-separator X KEY"), nil, "deny", nd},
		// what the shell guard listed as not recognised, now read
		{"a $'…' escape spelling the name is refused", hr, bashIn(`cat $'.e\x6ev'`), nil, "deny", sr},
		{"a glob in another case is refused", hr, bashIn("cat .EN?"), nil, "deny", sr},
		// a shell's payload is one more command
		{"an sh -c payload of two commands is refused", hr, bashIn("sh -c 'ls; cat .env'"), nil, "deny", "send the parts as separate calls in one message"},
		{"a force-push inside bash -c is refused", hr, bashIn("bash -c 'git push --force origin main'"), nil, "deny", "Force-push"},
		{"an rm of the root inside eval is refused", hr, bashIn("eval rm -rf ."), nil, "deny", "Name the path"},
		{"a redirect into a secret is refused", hr, bashIn("echo x > .env"), nil, "deny", sr},
	})
}

// F80, F81: every git and rm guard reads `env -C <dir> …` as `git -C <dir>
// …`, and an rm operand is resolved against where the command runs, then
// taken relative to the root: an absolute spelling is this repo's, a
// sibling's folder is not.
func TestGuardShellEnvAndPaths(t *testing.T) {
	r := shellFixtures(t)
	fx, hr, rt := r.fx, r.hr, r.rt
	ws := t.TempDir()
	run, sib := filepath.Join(ws, "run"), filepath.Join(ws, "sib")
	write(t, filepath.Join(run, "CLAUDE.md"), "x\n", 0o644)
	gitRepo(t, run, "run/r1")
	gitT(t, run, "branch", "main")
	write(t, filepath.Join(sib, "docs", "a.md"), "x\n", 0o644)
	other, docs := t.TempDir(), filepath.Join(fx, "docs")
	link, dlink := filepath.Join(ws, "link"), filepath.Join(ws, "dlink")
	if os.Symlink(fx, link) != nil || os.Symlink(docs, dlink) != nil {
		t.Fatal("symlink")
	}
	const tree, top = "inside", "Name the path"
	runHookCases(t, "guard-shell", []hookCase{
		// F80: git under env -C, --chdir, -u and --unset
		{"env -C: a force-push is refused", hr, bashIn("env -C " + run + " git push --force origin main"), nil, "deny", "Force-push"},
		{"env -C: a push holding a variable is refused", hr, bashIn("env -C x git push origin $B"), nil, "deny", "git push -q origin main"},
		{"env -C: deleting main is refused", hr, bashIn("env -C x git push origin --delete main"), nil, "deny", "never deleted"},
		{"env -C: a push naming main from a run/<run> checkout is refused", hr, bashCwd("env -C "+run+" git push -q origin main", fx), nil, "deny", "not main"},
		{"env -C: a relative -C is resolved against the cwd", hr, bashCwd("env -C run git push -q origin main", ws), nil, "deny", "git push -q origin run/r1"},
		{"env -C: the run branch pushes from there", hr, bashCwd("env -C run git push -q origin run/r1", ws), nil, "allow", ""},
		{"env --chdir=: HEAD:main from a run checkout is refused", hr, bashCwd("env --chdir="+run+" git push origin HEAD:main", fx), nil, "deny", "not main"},
		{"env --chdir <dir>: the same", hr, bashCwd("env --chdir "+run+" git push origin HEAD:main", fx), nil, "deny", "not main"},
		{"env -C: git clean -fd is refused", hr, bashIn("env -C x git clean -fd"), nil, "deny", "Remove one path"},
		{"env -C: git grep --no-index is refused", hr, bashIn("env -C docs git grep --no-index KEY"), nil, "deny", "ignores .gitignore"},
		{"env -u <name>: a force-push is refused", hr, bashIn("env -u GIT_DIR git push --force origin main"), nil, "deny", "Force-push"},
		{"env --unset <name>: git clean -f is refused", hr, bashIn("env --unset GIT_DIR git clean -f"), nil, "deny", "Remove one path"},
		// F80: rm under env -C
		{"env -C: rm of a tracked tree is refused", fx, bashCwd("env -C "+fx+" rm -rf docs", other), nil, "deny", tree},
		{"env -C: rm of the root is refused", fx, bashCwd("env -C "+fx+" rm -rf .", other), nil, "deny", top},
		{"env -C: rm of a kept path is refused", rt, bashIn("env -C " + rt + "/work rm -rf scratch/admin"), nil, "deny", "the admin password"},
		{"env -C: rm of a sibling's folder is allowed", fx, bashIn("env -C " + sib + " rm -rf docs"), nil, "allow", ""},
		{"env -C: rm inside a tree is allowed", fx, bashIn("env -C " + docs + " rm -rf old"), nil, "allow", ""},
		// F81: absolute and relative spellings
		{"rm of a tracked tree by its absolute path is refused", fx, bashIn("rm -rf " + docs), nil, "deny", tree},
		{"rm of the root by its absolute path is refused", fx, bashIn("rm -rf " + fx), nil, "deny", top},
		{"and with a trailing /", fx, bashIn("rm -rf " + fx + "/"), nil, "deny", top},
		{"rm of a kept path by its absolute path is refused", rt, bashIn("rm -rf " + rt + "/work/scratch/admin"), nil, "deny", "the admin password"},
		{"rm of ../docs, a sibling's folder, is allowed", fx, bashCwd("rm -rf ../docs", fx), nil, "allow", ""},
		{"rm of .. from a subfolder is the root, and refused", fx, bashCwd("rm -rf ..", docs), nil, "deny", top},
		{"rm of ../work from a subfolder is a tree, and refused", fx, bashCwd("rm -rf ../work", docs), nil, "deny", tree},
		{"rm of work from a subfolder is not the top-level tree", fx, bashCwd("rm -rf work", docs), nil, "allow", ""},
		{"rm of / is still refused", fx, bashIn("rm -rf /"), nil, "deny", top},
		{"rm of . from a symlinked spelling of the root is refused", fx, bashCwd("rm -rf .", link), nil, "deny", top},
		{"env -C a symlinked spelling of the root: rm of docs is refused", fx, bashCwd("env -C "+link+" rm -rf docs", other), nil, "deny", tree},
		{"rm of a link to a tree removes the link, and is allowed", fx, bashIn("rm " + dlink), nil, "allow", ""},
		{"rm of a link to a tree with a trailing / empties the tree, and is refused", fx, bashIn("rm -rf " + dlink + "/"), nil, "deny", tree},
	})
}

// F75: the one-command refusal ends with the form to send for what it found,
// and states the rule once for a command that holds several.
func TestGuardShellSendInstead(t *testing.T) {
	hr := hookFixture(t, []string{".env", "*.pem"}, "")
	const (
		rule  = "One simple command per call, and this one holds "
		parts = "send the parts as separate calls in one message"
		file  = "write the text with the Write tool, then run or pass that file"
		saved = "run the command alone and Read its saved output"
		inner = "run the inner command first"
		bg    = "run_in_background"
	)
	runHookCases(t, "guard-shell", []hookCase{
		{"a heredoc: write the file", hr, bashIn("python3 - <<'EOF'\nprint(1)\nEOF"), nil, "deny", "a heredoc `<<`; " + file},
		{"a here-string: write the file", hr, bashIn("bash <<< 'ls'"), nil, "deny", file},
		{"a pipe into head: read the saved output", hr, bashIn("git log | head -5"), nil, "deny", "a pipe `|` into head; " + saved},
		{"a pipe into tail", hr, bashIn("go test ./... | tail -20"), nil, "deny", "into tail; " + saved},
		{"a pipe into grep", hr, bashIn("go test ./... | grep FAIL"), nil, "deny", "into grep; " + saved},
		{"a pipe into anything else: the parts", hr, bashIn("ls | wc -l"), nil, "deny", "a pipe `|`; " + parts},
		{"a command substitution: the inner command first", hr, bashIn("gh pr list --repo $(git remote get-url origin)"), nil, "deny", "`$(…)`; " + inner},
		{"a backtick: the same", hr, bashIn("echo `ls`"), nil, "deny", inner},
		{"a background job: run_in_background", hr, bashIn("sleep 9 &"), nil, "deny", bg},
		{"a leading VAR=: env VAR=… cmd", hr, bashIn("GIT_PAGER=cat git log"), nil, "deny", "env VAR=… <command>"},
		{"&&: the parts", hr, bashIn("git status && git log"), nil, "deny", "`&&`; " + parts + "."},
		{"several: the rule once, each construct with its form", hr, bashIn("ls; git log | tail -3 &"), nil, "deny", rule + "several: `;` (" + parts + "); a pipe `|` into tail (" + saved + "); `&` (a background job) (run it alone with the Bash tool's " + bg + ")."},
		{"one construct twice is named once", hr, bashIn("ls; ls; ls"), nil, "deny", rule + "`;`; " + parts + "."},
	})
}
