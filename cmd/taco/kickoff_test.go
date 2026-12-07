package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// planFixture is a doc of two phases: P.1 ticked, then P.2 and P.3 (the
// phase's last, a review point), then a Refresh: phase closed by /settle S.1,
// an executive row and a non-blocking developer row.
const planFixture = "# T\nsigned-off: 2026-12-01\n\nCommit prefix: `TT <unit>: …` here.\n\n## 6. Checklist\n\n" +
	"### Phase 1 — one\n\n" +
	"#### P.1 First\nTier: common · Entry: signed off.\n```\nWrites: a.md\nDone: x.\n```\n- [x] `evidence:` abc\n\n" +
	"#### P.2 Second\nTier: quick · Entry: P.1 ticked.\n```\nSession: /implement in this checkout (main).\n- **Writes:** `docs/a.md`; b.md\nDone: y.\n```\n- [ ] `evidence:`\n\n" +
	"#### P.3 Third (review point)\nTier: smartest · Entry: P.2 ticked.\n```\nWrites: c.md\nDone: z.\n```\n- [ ] `evidence:`\n\n" +
	"### Phase 2 — two\n\nRefresh: at its end.\n\n" +
	"#### S.1 Settle (review point)\nTier: common · Entry: P.3 ticked.\n```\nSession: /settle in this checkout (main).\nWrites: anywhere.\nDone: settled.\n```\n- [ ] `evidence:`\n\n" +
	"#### X.1 Close-out (the executive)\nMeasure.\n- [ ] `evidence:`\n\n" +
	"#### X.2 Developer close-out (developer row, non-blocking)\nRead.\n- [ ] `evidence:`\n\n## 9. Step log\n\n- 2026-01-01 · drafted\n"

func planProject(t *testing.T, doc string) string {
	t.Helper()
	sf := spawnFixture(t, t.TempDir(), "planfix", "")
	write(t, filepath.Join(sf, "docs", "a.md"), "", 0o644)
	write(t, filepath.Join(sf, "work", "plans", "t.md"), doc, 0o644)
	return sf
}

// --check passes a bulleted Writes:, and names each miss.
func TestKickoffCheck(t *testing.T) {
	isolate(t)
	sf := planProject(t, planFixture)
	if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitOK || out != "OK kickoff --check blocks=6\n" {
		t.Fatalf("a good doc, its Writes: a bullet: %d %q", code, out)
	}
	bad := strings.NewReplacer(
		"- **Writes:** `docs/a.md`; b.md\n", "`docs/gone.md`\n",
		"#### P.3 Third (review point)", "#### P.3 Third",
		"Session: /settle in this checkout (main).\n", "",
		"Tier: smartest", "Tier: genius",
		"Done: z.\n```\n- [ ] `evidence:`\n", "Done: z.\n```\n",
	).Replace(planFixture)
	write(t, filepath.Join(sf, "work", "plans", "t.md"), bad, 0o644)
	if code, out, _ := call(t, sf, "kickoff", "--check"); code != exitUsage || out != "" {
		t.Fatalf("no <doc> and no doc=: %d %q", code, out)
	}
	want := "FAIL P.2 writes: no line-start Writes: line: write `Writes: <paths>` on a line of its own\n" +
		"FAIL P.2 path: `docs/gone.md` does not exist from " + sf + ": name a path that exists, or drop its backticks\n" +
		"FAIL P.3 tick: no \"- [ ] `evidence:`\" line, which taco record ticks: write it as the block's last line\n" +
		"FAIL P.3 tier: Tier: `genius` is not a unit tier, which spawn refuses: write `Tier: common` (one of smartest smarter common quick deploy)\n" +
		"FAIL P.3 review-point: the last unit of Phase 1 — one is not a review point: add ` (review point)` to its heading\n" +
		"FAIL S.1 refresh: Phase 2 — two carries Refresh: and no /settle unit closes it: write `Session: /settle …` in its last unit, or drop the Refresh: line\n"
	if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitFail || out != want {
		t.Fatalf("misses: %d\n got %q\nwant %q", code, out, want)
	}
	// The Commit prefix: line exit reads, not one inline in prose.
	write(t, filepath.Join(sf, "work", "plans", "t.md"), strings.Replace(planFixture, "Commit prefix: `TT", "- Name: x, Commit prefix: `TT", 1), 0o644)
	if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitFail || out != "FAIL doc prefix: no Commit prefix: line, which taco exit reads: write `Commit prefix: <NAME>` on a line of its own\n" {
		t.Fatalf("an inline prefix: %d %q", code, out)
	}
}

// The check reads the forms a model writes, and refuses before a
// session starts what spawn, exit and record would refuse after.
func TestKickoffForms(t *testing.T) {
	isolate(t)
	sf := planProject(t, planFixture)
	doc := filepath.Join(sf, "work", "plans", "t.md")
	gitT(t, sf, "branch", "docs/topic") // a ref whose first part is a folder
	for _, l := range []string{"Commit prefix: TT", "Commit prefix: `TT`", "- Commit prefix: `TT`", "**Commit prefix:** TT", "- **Commit prefix:** `TT <unit>: …`"} {
		write(t, doc, strings.Replace(planFixture, "Commit prefix: `TT <unit>: …` here.", l, 1), 0o644)
		if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitOK {
			t.Errorf("prefix line %q: %d %q", l, code, out)
		}
		if d, _ := readPlan(doc); d.prefix != "TT" {
			t.Errorf("prefix line %q reads %q", l, d.prefix)
		}
	}
	// Tokens that are not this repo's paths: a ref, a Go import, prose, a
	// new file on Writes:, an output on Done:.
	ok := strings.NewReplacer("- **Writes:** `docs/a.md`; b.md", "- **Writes:** `docs/new.md`, `src/x.go`",
		"Done: y.", "Done: `docs/out.md` written.\nContext: `origin/main`, `run/svcfeat`, `os/exec`, `and/or`, `docs/topic`.").Replace(planFixture)
	write(t, doc, ok, 0o644)
	if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitOK {
		t.Errorf("refs, imports, new files: %d %q", code, out)
	}
	// [X] is ticked: P.2's misses are not read, and next skips it.
	write(t, doc, strings.Replace(strings.Replace(planFixture, "Tier: quick", "Tier: genius", 1), "Done: y.\n```\n- [ ]", "Done: y.\n```\n- [X]", 1), 0o644)
	if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitOK {
		t.Errorf("[X] ticked: %d %q", code, out)
	}
	if _, out, _ := call(t, sf, "next", "work/plans/t.md"); !strings.HasPrefix(out, "NEXT P.3 ") {
		t.Errorf("[X] ticked, next: %q", out)
	}
	for _, c := range []struct{ name, doc, want string }{
		{"a prose prefix line", strings.Replace(planFixture, "Commit prefix: `TT <unit>: …` here.", "Commit prefix: the run's `TT` one.", 1),
			"FAIL doc prefix: no Commit prefix: line"},
		{"no unit block", strings.ReplaceAll(planFixture, "#### ", "### "),
			"FAIL doc blocks: no unit block: write each unit as a `#### <id> <title>` heading\n"},
		{"an executive row at ###", strings.Replace(planFixture, "#### X.1", "### X.1", 1),
			"FAIL doc heading: `### X.1 Close-out (the executive)` is not at depth 4: write it `#### <id> <title>`\n"},
		{"an id-shaped #####", strings.Replace(planFixture, "Measure.\n", "Measure.\n##### Y.1 Extra\n", 1),
			"FAIL doc heading: `##### Y.1 Extra` is not at depth 4: write it `#### <id> <title>`\n"},
		{"no step log", strings.Replace(planFixture, "## 9. Step log", "## 9. Notes", 1),
			"FAIL doc step-log: no `## … Step log` heading, under which taco record writes: add `## Step log`\n"},
		{"a prefix exit refuses", strings.Replace(planFixture, "`TT <unit>", "`tT <unit>", 1),
			"FAIL doc prefix: `tT` is neither a commit prefix (an upper-case letter, then letters, digits or -) nor a child's name, which taco exit refuses: write `Commit prefix: <NAME>`, NAME upper-case\n"}, {"an id spawn refuses", strings.Replace(planFixture, "#### P.2 Second", "#### P.2: Second", 1),
			"FAIL P.2: id: `P.2:` is not a step id, which spawn and exit refuse: write `#### <id> <title>`, the id of [A-Za-z0-9._-]\n"},
		{"a duplicate id", strings.Replace(planFixture, "#### P.3 Third", "#### P.2 Third", 1),
			"FAIL P.2 id: a second `#### P.2` block: give each block its own id\n"},
		{"a session name over 32", strings.Replace(planFixture, "#### P.2 Second", "#### P.2-a-very-long-unit-identifier Second", 1),
			"FAIL P.2-a-very-long-unit-identifier name: `t-p-2-a-very-long-unit-identifier` is over 32 characters, which spawn refuses: shorten the id\n"},
		{"Tier: executive", strings.Replace(planFixture, "Tier: quick", "Tier: executive", 1),
			"FAIL P.2 tier: Tier: `executive` is not a unit tier, which spawn refuses: write `Tier: common` (one of smartest smarter common quick deploy)\n"},
	} {
		write(t, doc, c.doc, 0o644)
		if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitFail || !strings.Contains(out, c.want) {
			t.Errorf("%s: %d\n got %q\nwant %q", c.name, code, out, c.want)
		}
	}
	// TO H.1: a mixed-case prefix (P155r3) is one exit takes.
	write(t, doc, strings.Replace(planFixture, "`TT <unit>", "`P155r3 <unit>", 1), 0o644)
	if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitOK {
		t.Errorf("P155r3: %d %q", code, out)
	}
}

// TO H.1: the prefix exit and kickoff --check take — upper-case first, then
// mixed case — and a lower-case-first one still read as a child's name.
func TestExitPrefix(t *testing.T) {
	for p, ok := range map[string]bool{"P155r3": true, "TO": true, "CO-2": true, "projx": true, "tT": false, "p155r3-": false, "1P": false} {
		if exitPrefix.MatchString(p) != ok {
			t.Errorf("%s: want %v", p, ok)
		}
	}
}

// The short kickoff, then the block verbatim.
func TestKickoffRender(t *testing.T) {
	isolate(t)
	sf := planProject(t, planFixture)
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=abc1234\n", 0o644)
	write(t, filepath.Join(sf, ".claude", "skills", "settle", "references", "readiness-report.md"), "r\n", 0o644)
	code, out, _ := call(t, sf, "kickoff", "P.3")
	want := "You are a `/implement` session for P.3 of work/plans/t.md, in " + sf + " (main); a coordinator session named t-executive-r0 directs it.\n" +
		"Plan first: your plan file's first line is `Step: P.3`; build nothing until the plan is approved.\n" +
		"Commit `TT P.3: …` by name and push; tick no evidence line; quote the full board's result line on your last commit (`taco commit`'s board line stands while the tree is unchanged since it; else run the board); do not start the next unit.\n" +
		"Review base abc1234: this unit is a review point.\n" +
		"Your scratch place is work/scratch/: notes and throwaway files go there, never in a tracked path.\n" +
		"Your final message is only the readiness YAML of .claude/skills/settle/references/readiness-report.md.\n\n" +
		"#### P.3 Third (review point)\nTier: smartest · Entry: P.2 ticked.\n```\nWrites: c.md\nDone: z.\n```\n"
	if code != exitOK || out != want {
		t.Fatalf("P.3: %d\n got %q\nwant %q", code, out, want)
	}
	// A child on its own harness has no readiness-report.md: the keys.
	kid := t.TempDir()
	_, out, _ = call(t, sf, "kickoff", "P.3", "work/plans/t.md", "--cwd", kid)
	if !strings.Contains(out, "\nYour final message is only the readiness YAML, its top-level keys these seven and no other, each left out with nothing to say: verdict (GREEN | LOCAL FIX | PARENT REQUIRED | EXTERNAL BLOCK | UNASSESSED), checks (each command run and its result line), resolved (corrections, widenings, commit shas), blocked_on, deferred, unassessed, next (required off GREEN).\n") || strings.Contains(out, "readiness-report.md") {
		t.Errorf("a child's kickoff names the keys: %q", out)
	}
	_, out, _ = call(t, sf, "kickoff", "P.2", "work/plans/t.md", "--worktree")
	if !strings.Contains(out, "\nCommit `TT P.2: …` by name on your unit branch;") || !strings.Contains(out, "\nThis unit is not a review point") || strings.Contains(out, "Plan first") {
		t.Errorf("P.2, the parallel variant: %q", out)
	}
	for _, a := range [][]string{{"kickoff", "X.1"}, {"kickoff", "Z.9"}, {"kickoff"}} {
		if code, _, _ := call(t, sf, a...); code != exitUsage {
			t.Errorf("%v: %d", a, code)
		}
	}
}

// V.1: the review mark is `(review point` then `)`, `;` or `,`; a heading
// that says it any other way is no review point, and --check says so.
func TestKickoffReviewMark(t *testing.T) {
	isolate(t)
	sf := planProject(t, planFixture)
	doc := filepath.Join(sf, "work", "plans", "t.md")
	for _, m := range []string{"(review point)", "(review point; the developer 2026-11-30)", "(review point, a merge)"} {
		write(t, doc, strings.Replace(planFixture, "#### P.3 Third (review point)", "#### P.3 Third "+m, 1), 0o644)
		if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitOK {
			t.Errorf("%s: %d %q", m, code, out)
		}
		if d, _ := readPlan(doc); !d.find("P.3").review {
			t.Errorf("%s: not read as a review point", m)
		}
	}
	for _, m := range []string{"(Review point)", "(review point: x)", "(the review point)", "(review points)", "[review point]", "(review-point)", "(a merge; review point)", "review point"} {
		write(t, doc, strings.Replace(planFixture, "#### P.2 Second", "#### P.2 Second "+m, 1), 0o644)
		if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitFail || !strings.Contains(out, "FAIL P.2 review-point: the heading says review point in a form no reader takes") {
			t.Errorf("%s: %d %q", m, code, out)
		}
		if d, _ := readPlan(doc); d.find("P.2").review {
			t.Errorf("%s: read as a review point", m)
		}
	}
}
