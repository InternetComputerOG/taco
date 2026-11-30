---
name: settle
description: The iteration-and-resolution pass for this repo — build one worklist from the doc's findings register and OPEN items, work/ledger.md and taco verify; route each item by the doc's triage rule; resolve what this pass can; report the exit test. Use at a phase mark (Refresh:), when a route-1 or route-2 item is open, or after a failed exit test.
---

# Settle

CORE PROJECT STATUS (`CLAUDE.md`): this pass hands the next unit an enabled
path; it does not tidy. Resolve what blocks work, and what is wrong in what
the run built.

`settle [doc]`: the implementation doc, `work/plans/<name>-implementation.md`,
whose iteration stage this is (the ledger's active row when omitted).

## 1. State, without disturbing it

`git status -sb`. Never stash, reset, checkout or overwrite work you did not
create: a dirty tree is somebody's unfinished unit until you have read it.

## 2. One worklist

At a phase mark (your block closes a phase whose heading carries `Refresh:`),
first `references/phase-mark.md`'s audit, its findings the worklist's first
items. Then from: the doc's findings register and `OPEN:` items; the record the Decisions
route `CLAUDE.md` names; `work/ledger.md`'s open lines and carry-forwards;
`taco verify`. Qualify
every item by its source and id; merge duplicates onto one identity, never
renumber.

## 3. Route each item

The doc's triage rule (`../executive/references/ends.md` §2), first route
that fits.

## 4. Resolve

A spec change goes through the Decisions route, a harness fix as its own
commit naming the failure it answers. A missing decision is real work even
when the board is green.

**Filing is not resolving.** An item is discharged by a change or a decision
recorded with evidence, never by a new entry that restates the question.
"Not decided here" is legitimate only for a genuinely external blocker — a
credential, a money value, a provider behavior only a live call shows — and it
names that dependency and nothing else. Wanting a fact is not a blocker: the
spec, the code and every script are readable from here.

**Verify an observed before you act on it**, including when you wrote it
earlier in this pass: re-read the cited lines. A grep of the scripts is not a
survey of a field's readers when the spec also reads it.

**Revert, do not dispatch the undo.** A mechanical correction to something
this run did lands here directly. On a second recurrence of one mistake, write
the missing rule: procedure in a skill, and in the spec only what a decision
actually decided.

## 5. Verify

`taco verify` green, and every reviewer a procedure the project adds names with zero FAIL.

## 6. Follow through, then stop

Continue into work this pass caused, including anything it filed: finish it,
or name the external dependency that stops you. Stop cycling an item that
produced no new evidence. A rerun with nothing to change writes nothing.
After a compaction: reread `CLAUDE.md`, this skill, the doc's registers and
Git state.

## 7. Report

The final message is the readiness block alone
(`references/readiness-report.md`), bounded by `references/verdicts.md`. Its
keys are the block's seven, no other. A pass's `resolved:` also gives the
counts, items closed and items opened by this pass; a pass that ends with more
open than it started has not settled anything, and its verdict says so. Its
`checks:` also gives the doc's exit test, criterion by criterion, each with
its evidence.

References: `references/readiness-report.md`, `references/verdicts.md`,
`references/phase-mark.md` (at a phase mark only).
