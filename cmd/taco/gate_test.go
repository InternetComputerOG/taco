package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// redeployDoc is a conductor's ledger as a review left it (scrubbed):
// the developer row ticked, then a deploy unit gated in words and by an OPEN.
const redeployDoc = "# Ledger\n\nCommit prefix: C\n\n## Conductor units\n\n" +
	"#### C-streets The developer confirms the streets (developer row)\nEntry: none.\n\nIt holds C-redeploy alone.\n\n- [x] `evidence:` the developer, 2026-12-01\n\n" +
	"#### C-redeploy Redeploy `svc` from `main` once the drive is read (review point)\n" +
	"Tier: deploy · Entry: C-streets ticked; the loop's R.3 ticked (the drive read, as the title says; `REF.R15`: no deploy during a drive); no loop's branch version of `svc` serving; the OPEN below answered.\n\n" +
	"OPEN (the developer; blocks this unit alone): did you ask for this redeploy, and to put what live?\n\n" +
	"Writes: `../svc`\nDone: deployed.\n\n- [ ] `evidence:`\n\n## Step log\n\n- 2026-12-01 · drafted\n"

// w14Doc's W.14 Entry names W.16, which no block has.
const w14Doc = "# R\n\nCommit prefix: `PB <unit>: …`\n\n## 6. Checklist\n\n### Phase 1 — one\n\n" +
	"#### W.13 First\nTier: common · Entry: signed off.\nWrites: a.md\nDone: x.\n- [x] `evidence:` abc\n\n" +
	"#### W.14 Second (review point)\nTier: smarter · Entry: W.16 ticked.\nWrites: b.md\nDone: y.\n- [ ] `evidence:`\n\n" +
	"## 8. Step log\n\n- 2026-11-30 · drafted\n"

// A gate in words FAILs kickoff --check with the line to
// write, and next and wait hold the unit behind it.
func TestGateInWords(t *testing.T) {
	spawnEnv(t)
	for _, c := range []struct{ name, doc, unit, check, next string }{
		{"the redeploy", redeployDoc, "C-redeploy",
			"FAIL C-redeploy gate: `OPEN (the developer; blocks this unit alone): did you ask for this redeploy, and to put what live?` holds nothing, since an OPEN gates no unit: write its question as a developer row before C-redeploy and name it in C-redeploy's line: `Entry: <that row> ticked.`\n" +
				"FAIL C-redeploy gate: `Tier: deploy · Entry: C-streets ticked; the loop's R.3 ticked (the drive read, as the title says; `REF.R15`: no deploy during a drive); no loop's branch version of `svc` serving; the OPEN below answered.` holds nothing taco reads: write `Entry: <condition>; …` with each condition one of: <id> ticked, ask <id> answered, run <run> merged, findings resolved, none\n",
			"HOLD C-redeploy: "},
		{"W.16 ticked, no W.16", w14Doc, "W.14",
			"FAIL W.14 gate: `Tier: smarter · Entry: W.16 ticked.` holds nothing taco reads: write `Entry: <condition>; …` with each condition one of: <id> ticked, ask <id> answered, run <run> merged, findings resolved, none\n",
			"HOLD W.14: "},
	} {
		sf := planProject(t, c.doc)
		write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=-\n", 0o644)
		write(t, filepath.Join(sf, "CLAUDE.md"), "Deploy: `make deploy`.\n", 0o644) // a deploy unit's command, so only its gate FAILs
		if code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md"); code != exitFail || out != c.check {
			t.Errorf("%s: kickoff --check: %d\n got %q\nwant %q", c.name, code, out, c.check)
		}
		if _, out, _ := call(t, sf, "next"); !strings.HasPrefix(out, c.next) || strings.Contains(out, "NEXT ") {
			t.Errorf("%s: next: %q", c.name, out)
		}
		code, out := waitCall(t, sf, "--timeout", "0")
		if strings.Contains(out, "spawn") || !strings.HasPrefix(out, c.next) || !strings.HasSuffix(out, "; commit the doc (taco kickoff --check names every such line), then taco wait\n") {
			t.Errorf("%s: wait: %d %q", c.name, code, out)
		}
	}
}

// A condition of no typed form, beside an id or alone, FAILs the check and
// holds its unit on every tier; an OPEN in the doc's register that names a
// deploy unit holds it.
func TestGateForms(t *testing.T) {
	isolate(t)
	sf := planProject(t, planFixture)
	write(t, filepath.Join(sf, "work", "scratch", "executive.md"), "# executive t-executive-r0 x started=- progress=- refresh=0 handoff=- doc=work/plans/t.md base=-\n", 0o644)
	write(t, filepath.Join(sf, "CLAUDE.md"), "Deploy: `make deploy`.\n", 0o644) // a deploy unit's command, so only its gate FAILs
	doc := filepath.Join(sf, "work", "plans", "t.md")
	for _, c := range []struct{ name, old, new, check, next string }{
		{"words after an id", "Entry: P.1 ticked.", "Entry: P.1 ticked and its review point PASS.",
			"FAIL P.2 gate: `Tier: quick · Entry: P.1 ticked and its review point PASS.` holds nothing taco reads: write `Entry: <condition>; …` with each condition one of: <id> ticked, ask <id> answered, run <run> merged, findings resolved, none\n", "HOLD P.2: "},
		{"words after an id, deploy", "Tier: quick · Entry: P.1 ticked.", "Tier: deploy · Entry: P.1 ticked and its review point PASS.",
			"FAIL P.2 gate: `Tier: deploy · Entry: P.1 ticked and its review point PASS.` holds nothing taco reads: write `Entry: <condition>; …` with each condition one of: <id> ticked, ask <id> answered, run <run> merged, findings resolved, none\n", "HOLD P.2: "},
		{"words alone", "Entry: P.1 ticked.", "Entry: phase 1's first unit ticked.",
			"FAIL P.2 gate: `Tier: quick · Entry: phase 1's first unit ticked.` holds nothing taco reads: write `Entry: <condition>; …` with each condition one of: <id> ticked, ask <id> answered, run <run> merged, findings resolved, none\n", "HOLD P.2: "},
		{"words alone, deploy", "Tier: quick · Entry: P.1 ticked.", "Tier: deploy · Entry: `../svc` clean and level.",
			"FAIL P.2 gate: `Tier: deploy · Entry: `../svc` clean and level.` holds nothing taco reads: write `Entry: <condition>; …` with each condition one of: <id> ticked, ask <id> answered, run <run> merged, findings resolved, none\n", "HOLD P.2: "},
		{"a register OPEN naming a deploy unit", "Tier: quick · Entry: P.1 ticked.\n", "Tier: deploy · Entry: P.1 ticked.\n",
			"", "NEXT P.2 tier=deploy\n"},
		{"none and signed off", "Entry: P.1 ticked.", "Entry: none. Depends on: nothing.", "", "NEXT P.2 tier=quick\n"},
	} {
		d := strings.Replace(planFixture, c.old, c.new, 1)
		if strings.HasPrefix(c.name, "a register") {
			d = strings.Replace(d, "## 6. Checklist", "## 4. Open\n\n- OPEN: does P.2 go live today? owner: the developer.\n\n## 6. Checklist", 1)
			c.check = "FAIL P.2 gate: `- OPEN: does P.2 go live today? owner: the developer.` names deploy unit P.2, and an OPEN holds nothing: write its question as a developer row before P.2, name that row in P.2's Entry: and here instead of P.2\n"
			c.next = "HOLD P.2: "
		}
		write(t, doc, d, 0o644)
		code, out, _ := call(t, sf, "kickoff", "--check", "work/plans/t.md")
		if c.check == "" && code != exitOK || c.check != "" && (code != exitFail || out != c.check) {
			t.Errorf("%s: kickoff --check: %d\n got %q\nwant %q", c.name, code, out, c.check)
		}
		if _, out, _ := call(t, sf, "next"); !strings.HasPrefix(out, c.next) {
			t.Errorf("%s: next: %q, want %q", c.name, out, c.next)
		}
	}
}
