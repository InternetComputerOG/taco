// This file holds the lexer (D18, E4, E31): it reads one simple command into
// words with their quote state, expands quotes and brace lists, and refuses
// whatever it cannot read. guard-shell's checks read its words.
package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// maxForms bounds a word's brace expansions; a word with more is refused.
const maxForms = 1024

// form is one reading of a word once quotes are removed. lit[i] says byte i
// was quoted or escaped, so a glob or brace character there is literal.
type form struct {
	text string
	lit  []bool
}

// glob reports whether the form holds an unquoted glob character.
func (f form) glob() bool {
	for i := 0; i < len(f.text); i++ {
		if !f.lit[i] && strings.IndexByte("*?[", f.text[i]) >= 0 {
			return true
		}
	}
	return false
}

// word is one shell word.
type word struct {
	raw    string // as written
	quoted bool   // some part was quoted or escaped
	expand bool   // holds a $ the shell expands ($X, ${X}, $1, $?), left as written in text
	forms  []form // its brace expansions in order; one when it holds none
}

// redir is one redirection: its operator as written, with any fd number
// before it ("<", "2>&", "&>>"), and its target.
type redir struct {
	op     string
	target word
}

// simple is one simple command.
type simple struct {
	words  []word
	redirs []redir
}

// lexError is a command the lexer will not read: compound when it holds more
// than one simple command (E23), else unreadable. next is where the command
// after a separator starts (F75), 0 for any other construct.
type lexError struct {
	what     string
	compound bool
	next     int
}

func (e *lexError) Error() string { return e.what }

func compound(what string) error            { return &lexError{what, true, 0} }
func unreadable(what string) error          { return &lexError{what, false, 0} }
func separator(what string, next int) error { return &lexError{what, true, next} }

// reserved are the words that open a compound command at a command position.
var reserved = map[string]bool{"!": true, "{": true, "}": true, "case": true, "coproc": true,
	"do": true, "done": true, "elif": true, "else": true, "esac": true, "fi": true, "for": true,
	"function": true, "if": true, "select": true, "then": true, "time": true, "until": true, "while": true}

type lexer struct {
	s              string
	i              int
	cmd            simple
	in             bool // a word is open
	raw0           int  // where it opened
	buf            []byte
	lit            []bool
	quoted, expand bool
	op             string // a redirection waiting for its target
}

// lex reads s as bash reads one simple command.
func lex(s string) (*simple, error) {
	l := &lexer{s: s}
	if err := l.run(); err != nil {
		return nil, err
	}
	return &l.cmd, nil
}

func (l *lexer) open() {
	if !l.in {
		l.in, l.raw0 = true, l.i
	}
}

func (l *lexer) put(c byte, lit bool) {
	l.buf = append(l.buf, c)
	l.lit = append(l.lit, lit)
}

func (l *lexer) puts(s string, lit bool) {
	for i := 0; i < len(s); i++ {
		l.put(s[i], lit)
	}
}

func (l *lexer) run() error {
	s := l.s
	for l.i < len(s) {
		c := s[l.i]
		switch {
		case c == ' ' || c == '\t':
			if err := l.end(); err != nil {
				return err
			}
			l.i++
		case c == '\n':
			if err := l.end(); err != nil {
				return err
			}
			if strings.TrimSpace(s[l.i:]) != "" {
				return separator("a newline outside quotes", l.i+1)
			}
			l.i = len(s)
		case c == '#' && !l.in:
			for l.i < len(s) && s[l.i] != '\n' {
				l.i++
			}
		case c == '\\':
			if l.i+1 >= len(s) {
				return unreadable("a backslash ending the command")
			}
			if s[l.i+1] != '\n' { // a backslash-newline joins the lines
				l.open()
				l.quoted = true
				l.put(s[l.i+1], true)
			}
			l.i += 2
		case c == '\'':
			j := strings.IndexByte(s[l.i+1:], '\'')
			if j < 0 {
				return unreadable("an unterminated single quote")
			}
			l.open()
			l.quoted = true
			l.puts(s[l.i+1:l.i+1+j], true)
			l.i += j + 2
		case c == '"':
			l.open()
			l.quoted = true
			l.i++
			if err := l.dquote(); err != nil {
				return err
			}
		case c == '$':
			l.open()
			if err := l.dollar(false); err != nil {
				return err
			}
		case c == '`':
			return compound("a backtick")
		case c == ';':
			return separator("`;`", l.i+1)
		case c == '&':
			switch rest := s[l.i:]; {
			case strings.HasPrefix(rest, "&&"):
				return separator("`&&`", l.i+2)
			case strings.HasPrefix(rest, "&>"):
				if err := l.end(); err != nil {
					return err
				}
				op := "&>"
				if strings.HasPrefix(rest, "&>>") {
					op = "&>>"
				}
				if err := l.setOp(op); err != nil {
					return err
				}
			default:
				return separator("`&` (a background job)", l.i+1)
			}
		case c == '|':
			if strings.HasPrefix(s[l.i:], "||") {
				return separator("`||`", l.i+2)
			}
			if strings.HasPrefix(s[l.i:], "|&") {
				return separator("a pipe `|`", l.i+2)
			}
			return separator("a pipe `|`", l.i+1)
		case c == '(' || c == ')':
			return compound("a subshell `(…)`")
		case c == '<' || c == '>':
			if err := l.redirect(); err != nil {
				return err
			}
		default:
			l.open()
			l.put(c, false)
			l.i++
		}
	}
	if err := l.end(); err != nil {
		return err
	}
	if l.op != "" {
		return unreadable("a redirection with no target")
	}
	if len(l.cmd.words) == 0 {
		if len(l.cmd.redirs) > 0 {
			return unreadable("a redirection with no command")
		}
		return unreadable("no command")
	}
	return nil
}

// dquote reads a double-quoted text, l.i past its opening quote.
func (l *lexer) dquote() error {
	s := l.s
	for l.i < len(s) {
		switch c := s[l.i]; c {
		case '"':
			l.i++
			return nil
		case '\\':
			if l.i+1 < len(s) && strings.IndexByte("$`\"\\\n", s[l.i+1]) >= 0 {
				if s[l.i+1] != '\n' {
					l.put(s[l.i+1], true)
				}
				l.i += 2
				continue
			}
			l.put(c, true)
			l.i++
		case '`':
			return compound("a backtick inside double quotes, which is a command substitution (write that argument in single quotes, or escape each backtick as \\`)")
		case '$':
			if err := l.dollar(true); err != nil {
				return err
			}
		default:
			l.put(c, true)
			l.i++
		}
	}
	return unreadable("an unterminated double quote")
}

// dollar reads a `$` at l.i, inside double quotes when dq.
func (l *lexer) dollar(dq bool) error {
	s := l.s
	var next byte
	if l.i+1 < len(s) {
		next = s[l.i+1]
	}
	switch {
	case next == '(':
		return compound("a command substitution `$(…)`")
	case next == '\'' && !dq:
		l.quoted = true
		return l.ansiC()
	case next == '"' && !dq: // $"…" is a double quote
		l.quoted = true
		l.i += 2
		return l.dquote()
	case next == '{':
		depth := 0
		for j := l.i + 1; j < len(s); j++ {
			switch s[j] {
			case '{':
				depth++
			case '}':
				if depth--; depth == 0 {
					body := s[l.i : j+1]
					if strings.Contains(body, "$(") || strings.Contains(body, "`") {
						return compound("a command substitution inside `${…}`")
					}
					l.expand = true
					l.puts(body, dq)
					l.i = j + 1
					return nil
				}
			}
		}
		return unreadable("an unterminated `${`")
	case next == '_' || next >= 'a' && next <= 'z' || next >= 'A' && next <= 'Z' ||
		next >= '0' && next <= '9' || next != 0 && strings.IndexByte("@*#?$!-", next) >= 0:
		l.expand = true
	}
	l.put('$', dq)
	l.i++
	return nil
}

// ansiC decodes a $'…' quote as bash does, l.i at its `$`.
func (l *lexer) ansiC() error {
	s := l.s
	i := l.i + 2
	for i < len(s) {
		c := s[i]
		if c == '\'' {
			l.i = i + 1
			return nil
		}
		if c != '\\' || i+1 >= len(s) {
			l.put(c, true)
			i++
			continue
		}
		e := s[i+1]
		i += 2
		switch e {
		case 'a', 'b', 'e', 'E', 'f', 'n', 'r', 't', 'v':
			l.put(map[byte]byte{'a': 7, 'b': 8, 'e': 27, 'E': 27, 'f': 12, 'n': 10, 'r': 13, 't': 9, 'v': 11}[e], true)
		case '\\', '\'', '"', '?':
			l.put(e, true)
		case 'c':
			if i < len(s) {
				l.put(s[i]&31, true)
				i++
			}
		case 'x', 'u', 'U':
			n := map[byte]int{'x': 2, 'u': 4, 'U': 8}[e]
			j := i
			for j < len(s) && j-i < n && strings.IndexByte("0123456789abcdefABCDEF", s[j]) >= 0 {
				j++
			}
			if j == i {
				l.puts(`\`+string(e), true)
				continue
			}
			v, _ := strconv.ParseUint(s[i:j], 16, 32)
			if e == 'x' {
				l.put(byte(v), true)
			} else {
				l.puts(string(utf8.AppendRune(nil, rune(v))), true)
			}
			i = j
		case '0', '1', '2', '3', '4', '5', '6', '7':
			j := i - 1
			for j < len(s) && j-(i-1) < 3 && s[j] >= '0' && s[j] <= '7' {
				j++
			}
			v, _ := strconv.ParseUint(s[i-1:j], 8, 16)
			l.put(byte(v), true)
			i = j
		default:
			l.puts(`\`+string(e), true)
		}
	}
	return unreadable("an unterminated `$'…'` quote")
}

// redirect reads a redirection operator at l.i. A word of digits just before
// it is its fd.
func (l *lexer) redirect() error {
	fd := ""
	if l.in && !l.quoted && !l.expand && len(l.buf) > 0 && strings.Trim(string(l.buf), "0123456789") == "" && l.op == "" {
		fd = string(l.buf)
		l.in, l.buf, l.lit = false, nil, nil
	} else if err := l.end(); err != nil {
		return err
	}
	rest := l.s[l.i:]
	switch {
	case strings.HasPrefix(rest, "<<<"):
		return compound("a here-string `<<<`")
	case strings.HasPrefix(rest, "<<"):
		return compound("a heredoc `<<`")
	case strings.HasPrefix(rest, "<("), strings.HasPrefix(rest, ">("):
		return compound("a process substitution")
	}
	for _, op := range []string{">>", ">|", ">&", "<&", "<>", "<", ">"} {
		if strings.HasPrefix(rest, op) {
			return l.setOp(fd + op)
		}
	}
	return nil
}

func (l *lexer) setOp(op string) error {
	if l.op != "" {
		return unreadable("a redirection with no target")
	}
	l.op = op
	l.i += len(strings.TrimLeft(op, "0123456789"))
	return nil
}

// end closes the open word: a redirection's target, or the next word.
func (l *lexer) end() error {
	if !l.in {
		return nil
	}
	w := word{raw: l.s[l.raw0:l.i], quoted: l.quoted, expand: l.expand}
	forms, err := braces(form{string(l.buf), l.lit})
	if err != nil {
		return err
	}
	w.forms = forms
	l.in, l.buf, l.lit, l.quoted, l.expand = false, nil, nil, false, false
	if l.op != "" {
		l.cmd.redirs = append(l.cmd.redirs, redir{l.op, w})
		l.op = ""
		return nil
	}
	if len(l.cmd.words) == 0 && reserved[w.raw] {
		return compound("`" + w.raw + "`")
	}
	l.cmd.words = append(l.cmd.words, w)
	return nil
}

func (f form) slice(i, j int) form { return form{f.text[i:j], f.lit[i:j]} }

func cat(fs ...form) form {
	var o form
	for _, f := range fs {
		o.text += f.text
		o.lit = append(o.lit, f.lit...)
	}
	return o
}

var seqRE = regexp.MustCompile(`^(-?[0-9]+|[A-Za-z])\.\.(-?[0-9]+|[A-Za-z])(?:\.\.(-?[0-9]+))?$`)

// braces expands a form's brace lists and sequences as bash does: the first
// unquoted `{` with a matching `}` and a top-level comma (or a sequence)
// expands, its alternatives and the rest of the word each expanded in turn.
func braces(f form) ([]form, error) {
	for i := 0; i < len(f.text); i++ {
		if f.text[i] != '{' || f.lit[i] || i > 0 && f.text[i-1] == '$' && !f.lit[i-1] {
			continue
		}
		depth, close, commas := 0, -1, []int(nil)
		for j := i + 1; j < len(f.text) && close < 0; j++ {
			if f.lit[j] {
				continue
			}
			switch f.text[j] {
			case '{':
				depth++
			case '}':
				if depth == 0 {
					close = j
				}
				depth--
			case ',':
				if depth == 0 {
					commas = append(commas, j)
				}
			}
		}
		if close < 0 {
			continue
		}
		var alts []form
		if len(commas) == 0 {
			inner := f.slice(i+1, close)
			if slices.Contains(inner.lit, true) {
				continue
			}
			seq, err := sequence(inner.text)
			if err != nil {
				return nil, err
			}
			if seq == nil {
				continue
			}
			for _, t := range seq {
				alts = append(alts, form{t, make([]bool, len(t))})
			}
		} else {
			start := i + 1
			for _, c := range append(commas, close) {
				alts = append(alts, f.slice(start, c))
				start = c + 1
			}
		}
		tails, err := braces(f.slice(close+1, len(f.text)))
		if err != nil {
			return nil, err
		}
		var out []form
		for _, a := range alts {
			as, err := braces(a)
			if err != nil {
				return nil, err
			}
			for _, x := range as {
				for _, t := range tails {
					if out = append(out, cat(f.slice(0, i), x, t)); len(out) > maxForms {
						return nil, unreadable(fmt.Sprintf("a brace expansion of more than %d words", maxForms))
					}
				}
			}
		}
		return out, nil
	}
	return []form{f}, nil
}

// sequence expands a brace sequence's inside (`1..3`, `a..e`, `01..10..3`),
// nil when it is not one.
func sequence(s string) ([]string, error) {
	m := seqRE.FindStringSubmatch(s)
	if m == nil {
		return nil, nil
	}
	a, errA := strconv.Atoi(m[1])
	b, errB := strconv.Atoi(m[2])
	chars := errA != nil && errB != nil
	if !chars && (errA != nil || errB != nil) {
		return nil, nil // a letter and a number
	}
	if chars {
		a, b = int(m[1][0]), int(m[2][0])
	}
	step := 1
	if m[3] != "" {
		step, _ = strconv.Atoi(m[3])
		if step < 0 {
			step = -step
		}
		if step == 0 {
			step = 1
		}
	}
	n := b - a
	if n < 0 {
		n = -n
	}
	if n/step+1 > maxForms {
		return nil, unreadable(fmt.Sprintf("a brace expansion of more than %d words", maxForms))
	}
	width := 0
	if !chars && (strings.HasPrefix(strings.TrimPrefix(m[1], "-"), "0") && len(m[1]) > 1 || strings.HasPrefix(strings.TrimPrefix(m[2], "-"), "0") && len(m[2]) > 1) {
		width = max(len(m[1]), len(m[2]))
	}
	if b < a {
		step = -step
	}
	var out []string
	for v := a; (step > 0 && v <= b) || (step < 0 && v >= b); v += step {
		switch {
		case chars:
			out = append(out, string(rune(v)))
		case width > 0:
			out = append(out, fmt.Sprintf("%0*d", width, v))
		default:
			out = append(out, strconv.Itoa(v))
		}
	}
	return out, nil
}
