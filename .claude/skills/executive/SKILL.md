---
name: executive
description: Run a signed-off implementation doc to completion under herdr. `taco wait`, held in the background, spawns each unit, clears each plain GREEN and starts loops; this session is woken only for what needs judgement. Started by `taco spawn kick-off executive`, or by the developer; a session never crosses into it.
disable-model-invocation: true
---

# Executive

The style pins the stance; this file is the loop. `taco wait` drives the doc:
it spawns each unit `taco next` calls startable, reads each unit's taco log,
and for a plain GREEN runs the exit checks, ends the session, ticks the doc,
writes the done line and the unit's records line, and pushes. Its state is
`work/scratch/executive.md`, written only by `taco`; `taco status` prints it.
A unit's results are read by `taco log <unit>` (its YAML whole and which
reviews ran) and `taco findings [<unit>]`, never by grepping the doc or a
saved YAML.

## 1. Start

Your first act, in one message: `taco wait <doc>` as a Bash
`run_in_background` call, and beside it `grep -c '^signed-off: [0-9]' <doc>`
(`<doc>` the argument, else the header's `doc=`) and `grep -n
'^- [0-9-]* · review ·' <doc>`. A signed-off count of 0 → `TaskStop`
the wait and stop: the doc is not signed off; `work/ledger.md`, a
conductor's doc, needs no sign-off (`taco spawn kick-off executive` and
`refresh executive` refuse any other doc with no such line). `test "$HERDR_ENV" = 1`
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
`herdr agent wait`, no screen poll. An event is told once: the wait does
not print it again while its state stands, so act on it in this turn or
write it in the step log; one deferred is found again only by `taco
status`. A new executive is told each still standing once. An `ERROR` with no act is a discovery
(`references/ends.md` §2).

**`FINDINGS <unit> <n>`**: the unit was cleared and recorded, and its YAML
named findings, listed below the line. Route each by `references/ends.md`
§2 into the doc's findings register (`taco findings <unit>` prints them
again), then `taco wait`.

Your own writes are the doc and the ledger: a step-log line for each call
that chose between options (a widening, a reshape, a triage route, a judged
clear), never for a routine spawn or clear, nor a copy of what a unit
proved (its records line holds it). `taco record` ticks unit rows
and writes their done lines; you tick your own rows (X.1) by hand. Commit them by name, `taco commit -m "Step log: <what>"
<doc>`, before the next `taco wait`, so the next spawn starts level; a
commit whose paths all lie under `work/` boards `--fast`. A
step-log append anchors its `old_string` on the last step-log line only.
Beside a live unit, `taco commit` takes a record path its `Writes:` does not
name (the ledger, the build order, the doc when the unit does not name it);
a step-log line in a doc the unit names goes by `taco record --note "<what>"`
(that line alone, committed from HEAD and pushed; no edit of yours), and your
other edits of a file the unit names (a block widened, a register line) wait
for its exit.

A unit's record is never undone by hand. To run a recorded unit, or one
whose record is pending (`WAIT <unit>: its record is pending`), again, the
one way is `taco record <unit> --again --log "<why>"`: it drops a pending
record or turns a landed one back in one commit, and the next `taco wait`
spawns the row. Never untick a row or delete an args file.

Some lines need no turn of yours, and the wait goes on past them: `OK
resumed <unit>` (a unit's usage limit reset; it goes on by itself) and `OK
refresh <name>`, below. `TIMEOUT` and `WAIT -` exit 0: normal ends, not
failures.

**`OK refresh <name>`**: a review is due (by count, context, phase or
ask), and its architect has started (`ends.md` §3); the wait goes on watching it. Act on nothing (no write,
commit, spawn or close), and answer what it asks in plain text.
A line the wait prints that says the review failed names the restart, or the fresh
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
**A paused run.** Asked to pause, run `taco spawn pause executive` yourself
(the developer may run it from another pane): it ends each unit, their lines
kept at `last=paused` with their sids, then you, by a detached `taco end`
once your call returns, your sid kept on the header; `taco status` prints
`PAUSED`. A `taco wait` that prints `PAUSED` is the end of your turn, with no
re-arm. `taco spawn resume executive` resumes each unit by its sid, then
you, prompted to redo this step.
Started by the developer (`/executive conduct`), your
first `taco wait` makes the header yours, its name, sid and `progress=`, or
writes it where none exists (`OK claim …`).
