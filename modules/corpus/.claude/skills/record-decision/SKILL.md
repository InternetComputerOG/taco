---
name: record-decision
description: Change what the project's spec says — edit the owning span and append one docs/decisions.md entry — when reality disagrees with a span, a developer answer settles a question, or a real choice between alternatives is made. Use the moment the disagreement is found, not at the end of the unit.
---

# Record a decision

One repo owns both spec and code, so the session that finds the disagreement
fixes the span itself. There is no outbox and no later triage.

1. **Is it a decision?** One of: a span that reality contradicts, with
   evidence; a question the developer answered; a real choice between
   alternatives the spec left open. Routine implementation inside what a span
   already says is not a decision.

2. **Find the owner.** `taco describe --ask <words>`, then
   `--span <id>`; the span whose `owns=` names the fact is the one to edit, and
   there is exactly one. Quote the line you disagree with.

3. **Name it in the plan.** A plan that edits a span names the span id it
   edits and the `docs/decisions.md` entry it appends; a reviewer approves no
   plan that edits a span it does not name. A disagreement found after the
   plan is approved is named under `resolved:` instead.

4. **Evidence, not opinion.** What is actually true, with its source: the
   provider's response, the test output, the type, the row that is missing.
   "The spec seems wrong" is a second investigation, not a decision.

5. **Decide: change or reject.** A rejection is recorded like a change, with
   its reason. A misreading is still a signal — the span was loadable but not
   clear — so tighten its wording. A value only the developer sets (a
   credential, a money value) is an `OPEN:` in the doc, not an edit.

6. **Edit the owning span.** Keep its annotation true to the new text:
   `claim`, `owns`, `load`, `skip`, keys and anchors. A `mirrors=` span whose
   content still holds is never edited by hand: once its source is right,
   `taco corpus --refresh-mirrors`. One whose content stops holding (its
   source changed the mirrored fact) is edited to restate the source again,
   in the same commit and the same entry (list it under `span:`); an edit
   that only moves its hash is cosmetic, so refresh instead. Never rename an
   id to fit a citation.

7. **Append one entry to `docs/decisions.md`**, below the last one:

   ```
   ## D-YYYY-MM-DD-<slug>
   - span: <span id>[, <span id>]
   - was: "<the quoted line, or — for a gap>"
   - now: <one line>
   - why: <the evidence>
   - by: <unit or session>
   ```

   A landed entry is never edited. A reversal is a new entry with
   `supersedes: D-…`. Keep it under 15 lines unless the alternatives need the
   room to be truthful.

8. **Run `taco corpus`.**

9. **Land.** No reviewer runs here: the phase's review point reads this edit
   (`/implement` §6). The span edit and its
   entry go in the same commit. Name the decision id under `resolved:` in the
   readiness block.
