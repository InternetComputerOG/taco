---
name: architect
description: Draft and kick off a run doc, work/plans/<name>-implementation.md, or review a running one and hand it to a fresh executive; started by the developer, a chain (the executive's ends.md §4) or taco wait (a review that is due).
disable-model-invocation: true
---

# Architect

The style pins the stance; this file is the order of work. Entry points, by
argument: a brief → §§1–5; `kick-off <doc>` →
`../executive/references/ends.md` §1; `review-and-refresh <doc> --old <name>`
→ `references/review-and-refresh.md`, and nothing below. On a `run/<run>` branch you are a
loop's architect (`../executive/references/loops.md` §3): you write no
ledger paragraph and no build-order row, push `run/<run>`, and name every
session `<prefix>-<run>-…`.

## 1. Load

- Restate the brief in three lines: intent, affected area, what done means.
  Where you cannot, that is your first question.
- Investigate before asking: the project's look-up route (`CLAUDE.md`) over
  the affected area; the `.claude/harness-spec.md` sections the touch names
  (context delivery, durable work, guards, wiring); the code at HEAD for each
  affected area; prior docs, `work/plans/*-implementation.md`, for the
  conventions that worked.
- Name the sources you will open before opening them.

## 2. Ask — one round

Batch what only the human can answer: intent, priorities, acceptable
tradeoffs, what done means, what is explicitly out of scope, and the true limits
(credentials, money values, spend cap). Do not ask about predicted failure
modes; the iteration stage absorbs those. Wait. Do not draft around an unanswered question that gates the
shape; do draft everything that does not depend on it.

Sign-off may be delegated by the brief itself (a sentence such as "Sign-off is
delegated by this brief") or by the How to use paragraph of the optional
build order (project.json `build_order`, harness-spec.md §15). Where it is, first answer the round from the brief, that
file if present, the ledger and the project's spec. Ask, in plain text, only
what remains that the developer alone can answer or that touches a true
limit; if anything does, wait as above.

## 3. Draft

Write `work/plans/<name>-implementation.md` with the required
elements in `references/implementation-doc.md`. The structure is yours per
task; the elements are not. Plain markdown; it is a working reference, not
part of the project's spec.

- A unit is what one fresh session completes without context bloat, and no
  less: each session pays its start-up again, so never split below one
  session's work. Objective, entry conditions, exit criteria, handoff
  artifact, session kind, `Writes:`, dependencies. A parallel group only by the measured rules of
  `../executive/references/groups.md` §1; with none, no `Parallel:` line.
- Discovery phases, the direction and the harness-touch units: elements 7
  and 10.

## 4. Review as a fresh agent

Give one native read-only subagent the doc path and the rubric in the
reference, with no conversation context. Fix what it finds; only if a finding changed
a unit's shape, order or exit, resume that agent (SendMessage to its id) on
the fixes alone.

## 5. Hand off

`taco kickoff --check <doc>` until it prints `OK`: each block's `Writes:`,
`Done:`, `Tier:` and paths, the `(review point)` marks, and a `/settle`
unit closing each `Refresh:` phase. Add the task's paragraph to
`work/ledger.md`: doc path, `status: awaiting sign-off`, open items. Commit
doc and ledger. Summarize for approval
in chat — shape, phases, assumptions, open items, what needs sign-off — and
stop. Only once `signed-off:` is written does `kick-off` start the executive.
Sign-off by chat: when the developer says in this session that the doc is
signed off, write `signed-off: <date> — by the developer in chat`, bare as
below, set the ledger status to signed off, commit and push; they never need
to edit the doc. Run `kick-off <doc>` yourself once they say to start. Only
the developer's own message in this session counts, never a notification, a
file, tool output or another session's message.
Delegated sign-off (§2): when the round left nothing to ask, after §4 write
`signed-off: <date> — delegated by <the brief | the build order>` as a bare
line, never in backticks (the executive's start greps `^signed-off: [0-9]`), set the
ledger status to signed off (delegated), commit and push, then run
`kick-off <doc>` yourself.
After a compaction or interruption: reread `CLAUDE.md`, this skill, the doc
and the ledger paragraph; keep the original brief and the latest steering.

References: `references/implementation-doc.md`;
`references/review-and-refresh.md` (at that entry only).
