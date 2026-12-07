// This file holds bash's brace expansion, which kickoff.go's Writes: list
// reads paths by.
package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// maxForms bounds a word's brace expansions; a word with more is refused.
const maxForms = 1024

// form is one reading of a word once quotes are removed. lit[i] says byte i
// was quoted or escaped, so a brace character there is literal.
type form struct {
	text string
	lit  []bool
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
						return nil, fmt.Errorf("a brace expansion of more than %d words", maxForms)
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
		return nil, fmt.Errorf("a brace expansion of more than %d words", maxForms)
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
