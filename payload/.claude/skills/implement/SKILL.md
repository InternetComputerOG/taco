---
name: implement
description: Startup and playbook for one unit in this repo — establish real state, load what the unit needs, plan, build, verify, review at a review point, record, and hand off with the readiness YAML. Use for every unit session the executive spawns and for any ordinary implementation task in this repo.
---

# Implement one unit

CORE PROJECT STATUS (`CLAUDE.md`) decides every call: fix what is yours, name
precisely what is not. `implement [unit]`: one step of a doc,
`work/plans/<name>-implementation.md`, never "build everything".

## 1. Where you are

The kickoff is your state: `taco spawn` checked the branch and level a moment
before, and the kickoff quotes the step block. State the unit in one line
before opening anything else.

## 2. What the unit needs

Name the files you will open before opening any: the doc sections the step's
`Context:` names, then the project's spec by its look-up route (`CLAUDE.md`).
Then the code and tests at HEAD: the doc describes intent, the tree describes
reality, and the unit is about reality.

## 3. Which procedure owns it

| The work is | The procedure |
|---|---|
| the spec is wrong, silent, or a real choice was made | the Decisions route `CLAUDE.md` names |
| a change must reach where it runs | the project's deploy command (`CLAUDE.md`'s Deploy line) |
| a test or a running behaviour misbehaves | the project's debug route, as `CLAUDE.md` names it, else the ladder in `CLAUDE.md` |
| an iteration-and-resolution pass | `/settle` |
| `CLAUDE.md` or `.claude/` | its own unit |

Crossing into a second procedure mid-unit is normal; a correction does not
need a new prompt because it changed category.

## 4. Plan

A plan file only in plan mode, its first line `Step: <unit>`. It lists every
file under `Writes:`, quotes the step's `Done:` line, names the tests to add,
the invariants `CLAUDE.md` lists that the diff touches, and what is out of
scope. Send ExitPlanMode alone, after the plan Write's result: in one batch
with it, the dialog carries the previous plan. In auto mode, plan in your
head and build.

## 5. Build

The smallest diff that does the step. `taco verify` after each
meaningful change; `references/stage-failures.md` says whose a failure is. A
file outside `Writes:` that the fix needs is a widening: make it and list it
under `resolved:`. A tool the step cannot do without is
absent (ToolSearch finds none) → `taco tools`, then the YAML `PARENT REQUIRED`
naming its line there, or that nothing there has it: you are resumed with it.
Spec and reality disagree → record it by the Decisions
route now, while you hold the evidence, and keep going.

## 6. Review

Only at a review point: your kickoff names `Review base <sha>` (you close a
phase, merge, deploy unreviewed work, or this is an `/settle` pass). Then one
pass each over `git diff <base>` and your untracked files, given your full
`taco verify` result line, and before any deploy: the `verifier` agent, plus any reviewer an
installed module names for a change that diff makes to its files, and each
`reviewers` entry of `.claude/project.json` whose `paths` (git pathspecs: `git diff --name-only <base> -- <paths>` lists a file) the diff touches (the
project's own corpus reviewer). Fix each FAIL and list it with
its fix under `resolved:`; one outside your reach is a finding for the
executive. No second pass, with one exception: a fix, or any other change
after the pass, that touches security, data loss, lines in a named
invariant's path that no installed check covers, or a corpus span's text,
goes back to that reviewer, on those lines alone.
Any other unit runs no reviewer, but one its own procedure names; its board and the exit check are its review.

## 7. Before you stop

- `taco commit -m "<PREFIX> <unit>: …" <path>…`: your files by name, the
  full board on that commit (never weakened; SKIP stays SKIP), and the push
  only when green, and at a review point only after the review (§6): a
  commit before the verifier has run is boarded and held (`not pushed`), and
  your next `taco commit` after the review pushes it. Your root is your
  `Session:` directory, a child or not: your commits there take the run's
  prefix, and your exit and Stop gate read them there. A commit in another
  repo your `Writes:` names is `env -C <repo> taco commit -m "<its children
  name> <unit>: …"`, boarded and pushed there; where nothing boards that
  repo, `taco commit` refuses with nothing done, and the route is `git -C
  <repo> commit`, then `git -C <repo> push`. No exit check reads that repo:
  your YAML names its commit. A refused commit is not retried: report the
  file list.
  Nothing ticks the doc but `taco record`, from your YAML.
- Your Stop runs the exit checks on a GREEN YAML: a FAIL line it hands back
  is yours to fix, then the YAML again.
- The final message is the readiness block
  (`../settle/references/readiness-report.md`); `../settle/references/verdicts.md`
  bounds what each verdict may claim.

## 8. Resume

After a compaction or a resume: reread `CLAUDE.md`, this skill, the kickoff
(the file, where a prompt named one: the system prompt's may be an earlier
unit's) and the step block, then redo §1. Keep the original objective and the latest steering;
reload a defining source rather than trust a note saying it was read.

References: `references/stage-failures.md`, `references/research.md` (a unit
that researches a dated, vendor or price fact) and the two above.
