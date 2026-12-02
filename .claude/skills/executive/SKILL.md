---
name: executive
description: Run a signed-off implementation doc to completion under herdr. `taco wait`, held in the background, spawns each unit, clears each plain GREEN and starts loops; this session is woken only for what needs judgement. Started by `taco spawn kick-off executive`, or by the developer; a session never crosses into it.
disable-model-invocation: true
---

# Executive

The style pins the stance; this file is the loop. `taco wait` drives the doc:
it spawns each unit `taco next` calls startable, reads each unit's taco log,
and for a plain GREEN runs the exit checks, ends the session, ticks the doc,
writes the done line and pushes. Its state is `work/scratch/executive.md`,
written only by `taco`; `taco status` prints it.

## 1. Start

Your first act, in one message: `taco wait <doc>` as a Bash
`run_in_background` call, and beside it `grep -c '^signed-off: [0-9]' <doc>`
(`<doc>` the argument, else the header's `doc=`) and `grep -n
'^- [0-9-]* · review ·' <doc>`. A signed-off count of 0 → `TaskStop`
the wait and stop: the doc is not signed off; `work/ledger.md`, a
conductor's doc, needs no sign-off. `test "$HERDR_ENV" = 1`
fails → the same. `/executive conduct`: the doc is `work/ledger.md`
(`references/loops.md` §1). The last `· review ·` step-log line, where there
is one, is how an architect left the run: you start from the doc and that
line, never from the old executive's plan or the loop it was in. Then end the
turn with one line. Open nothing else until a line asks for it.

## 2. The loop

The wait's exit is your wake. The `OK …` lines it printed are done (spawns,
exits, records, loop starts): read them, never redo them. Act on its last
line: a line that names its act is done by that act, and one that names a
reference is judged by it. Then run `taco wait` again in the same turn as
the act, unless the line says stop. That is the only re-arm: no Monitor, no
`herdr agent wait`, no screen poll. A standing event comes again until it is
acted on, so a deferral costs a turn. An `ERROR` with no act is a discovery
(`references/ends.md` §2).

Your own writes are the doc and the ledger: a step-log line for each call
that chose between options (a widening, a reshape, a triage route, a judged
clear), never for a routine spawn or clear. `taco record` ticks unit rows
and writes their done lines; you tick your own rows (X.1) by hand. Commit them by name, `taco commit -m "Step log: <what>"
<doc>`, before the next `taco wait`, so the next spawn starts level; a
commit whose paths all lie under `work/` boards `--fast`. A
step-log append anchors its `old_string` on the last step-log line only.

**`REFRESH`**: a review is due, and its architect has started (`ends.md` §3).
Act on nothing (no write, commit, spawn or close), answer what it asks in
plain text, run `taco wait` again, which now only watches, and end the turn.
A line it prints that says the review failed names the restart, or the fresh
executive with no review, and a dialog's line its answer: do that act alone. `OK refreshed` is the end: no
re-arm, act on nothing more.

## 3. Gate

- The doc's true limits: `taco stop needs-human "<reason>"`, final message,
  no re-arm, unless `taco status` shows a unit, loop or hold line: then run
  `taco wait` again in the same turn, so what is live is still watched.
  Everything else is triage (`references/ends.md` §2), never a stop.
- A wait on a clock (a reading not due until a stated time) is
  `ScheduleWakeup` for that time, then `taco wait` at the wake; never
  `CronCreate`, which auto mode refuses as self-scheduling.

## 4. Resume

After a compaction or a restart: reread `CLAUDE.md` and this skill, then
`taco status`. A unit whose `last=` is not `work` holds a standing event: act
on it, then `taco wait`. A restart by `taco spawn … --resume`
names your pane itself. Never edit the state file: `taco wait` settles it.
Started by the developer (a paused run resumed, `/executive conduct`), your
first `taco wait` makes the header yours, its name, sid and `progress=`, or
writes it where none exists (`OK claim …`).
