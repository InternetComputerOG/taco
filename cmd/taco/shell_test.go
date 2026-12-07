package main

import (
	"strings"
	"testing"
)

// braces expands as bash does: lists, nested lists, sequences, a product of
// lists; a quoted brace, ${…} and a brace with no comma stay literal; past
// maxForms it refuses.
func TestBraces(t *testing.T) {
	plain := func(s string) form { return form{s, make([]bool, len(s))} }
	for _, c := range []struct{ in, want string }{
		{"work/scratch/{a,b}", "work/scratch/a work/scratch/b"},
		{"cat{x,{y,.env}}", "catx caty cat.env"},
		{"{a,b}{1,2}", "a1 a2 b1 b2"},
		{"{1..3}", "1 2 3"},
		{"{c..a}", "c b a"},
		{"{01..03}", "01 02 03"},
		{"{1..7..3}", "1 4 7"},
		{"{}", "{}"},
		{"${a,b}", "${a,b}"},
		{"{x,{a,b}", "{x,a {x,b"},
	} {
		fs, err := braces(plain(c.in))
		var got []string
		for _, f := range fs {
			got = append(got, f.text)
		}
		if err != nil || strings.Join(got, " ") != c.want {
			t.Errorf("braces(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	if fs, _ := braces(form{"{a,b}", []bool{true, false, false, false, true}}); len(fs) != 1 || fs[0].text != "{a,b}" {
		t.Errorf("a quoted brace list expanded: %v", fs)
	}
	for _, in := range []string{"{1..5000}", strings.Repeat("{a,b}", 11)} {
		if _, err := braces(plain(in)); err == nil || !strings.Contains(err.Error(), "brace expansion") {
			t.Errorf("braces(%q): %v; want a refusal", in, err)
		}
	}
}
