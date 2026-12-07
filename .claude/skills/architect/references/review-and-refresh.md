# Review and refresh

Read only at `/architect review-and-refresh <doc> --old <name>`, which `taco
wait` starts (when one is due: `../../executive/references/ends.md` §3). You
are fresh eyes on a run in progress. An executive in the middle of it drifts:
it can spend a day on what no user would miss. Step back to the intent, judge
the path, adapt the plan, and hand the run to a fresh executive. On track with
no edit is a good outcome: do not look for something to change.

Until the hand-off you are the one session acting, in one turn: ending it
without the hand-off is a failed review, so ask nobody and wait for nothing by
stopping. You write the doc and the ledger (in a loop, the doc alone), no code
and no spec. At most one read-only subagent. Work in this order, each step
written down before the next is opened.

## 1. The intent, before the record can anchor it

Open only the developer's own words (the brief kept in the doc, the recorded
answers, and their later instructions, found in the step log by `grep -n -i
developer <doc>`), CORE PROJECT STATUS (`CLAUDE.md`) and the done path.
Restate them in a few lines, from first principles:

- who this is for;
- what must be true for them when it is done;
- what does not matter.

## 2. The state, measured

What actually runs and is proven at HEAD, not what is ticked: run the thing
the user would run, read the code that must do it, `taco verify` for the
board. Say which parts of §1 are true now, which are not, and which nobody
knows.

## 3. The approach

Now the step log since the last `· review ·` line, or since the start,
`taco findings` for what the units found (`taco log <unit>` for one unit's
YAML whole), Git over the same span, and the units still planned. Was the path the executive took, and is
the path planned, the shortest from §2 to §1? Drift, named only with its
evidence (the units, the commits, the line), looks like:

- units the run added to fix what the run added;
- rounds of fixing findings no user would meet;
- one issue bounced between sessions;
- reviews of reviews;
- wording, records or tests grown past what the done path needs;
- a stale or mis-stated note followed as law;
- a guardrail kept over the thing it blocks;
- the hard or uncertain part put off while easy parts are polished;
- something the developer asked for that no unit builds.

Three drift patterns are the review's purpose, each checked by what it can
read; each one found is acted on in §4 by its act here:

- **(a) The intent lost to micro-goals the run made up.** Units, step-log
  calls or rounds that serve no line of the done path; the executive
  classing a cause or naming a fix itself (a block that carries a fix before
  any unit audited it). Read: the step log against the done path, the
  blocks' `Do:` lines. Act: back to the done path: cut those units, and a
  block that names a fix before its audit names the symptom and evidence
  instead.
- **(b) Patch churn: fixes to the same few files, more bugs after each
  review.** Read: `git log --name-only` over the run's span (the same paths
  in fix after fix), `taco findings` (findings found by the fix of an
  earlier one). Act: the cause named once, and one session given its audit
  and fix; the units patching around it cut.
- **(c) Tests skipped, deleted, made useless or worked around.** Read: the
  test diffs over the span (`git log -p` on the test files: a skip, a
  retry, an assert loosened, a test dropped with no reason), the board's
  SKIP lines. Act: a test that checks nothing the done path needs is
  removed, by a unit, and one that does is fixed at its cause; never worked
  around.

Work that looks slow is not drift if the done path needed it. Ask the old
executive only what the records cannot say, and weigh the answer as a
witness's: `herdr agent prompt <name> "<one question>" --wait --timeout
100000`, then `herdr agent read <name> --source visible --lines 60`, in this
same turn. If no answer comes, go on without it.

## 4. The plan

You adapt it yourself, in the doc, as far as §3 showed and no further:

- cut, merge, reorder, rewrite or add units. A cut unit's block goes (Git
  keeps it), with every `Entry:` or dependency that names it. A ticked row and
  its evidence stay;
- drop a route-2 item that does not serve the done path: its findings row's
  outcome says so, and why;
- put what matters most next;
- say in the first unit's block what the next executive must not go back to;
  a hand-off for a later unit goes into that unit's block, where its session
  reads it, never into the first unit's block or the step log.

A cut that removes something the developer asked for is not yours. An intent,
an answer or a true limit of the developer's is never changed: a doubt about
one is an `OPEN:`, and the run goes on. A unit it must hold waits on a
developer row named in its `Entry:`, since only a row id gates
(`implementation-doc.md` element 7).

This is no audit of records: checking evidence lines, register outcomes and the
ledger is the phase mark's `/settle` pass
(`../../settle/references/phase-mark.md`); add no unit to check, tidy or
review what stands.

## 5. The step-log line and the hand-off

1. One line, after the doc's last step-log line:
   `- <date> · review · <verdict> · <what changed and why> · next: <…>`.
   The verdict is `on track`, or `off it:`, then §1's intent in a clause (what
   must be true for whom) and the drift against it: the units and what they
   went round on, a loop named as one; `next:` is the one or two things
   that decide the run, for the next executive. On track with no edit, the
   line says only that and `next:`.
2. The ledger paragraph only where the edit made it false. The doc's
   `signed-off: <date> — …` line stays, bare and dated; a doc that lacks it
   (an older form) gets it now, the developer's or delegated sign-off it
   carries rewritten in that form, since `taco spawn refresh executive`
   refuses a doc with no `^signed-off: [0-9]` line.
3. `taco kickoff --check <doc>` until `OK`, when a block changed.
4. `taco commit -m "Step log: review, <verdict>" <doc>`, with
   `work/ledger.md` too when you changed it.
5. `taco spawn refresh executive <doc>`. Then end your turn with one line and
   act on nothing more: the new executive's first `taco wait` ends this
   session and the old one. A refusal or a failed start prints why: clear it
   and run it again before you stop.

After a compaction: reread this file, the doc's blocks and `git diff`, and
keep §1's restatement.
