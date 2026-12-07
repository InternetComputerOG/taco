# The run's ends — kick-off, triage, the refresh, the chain

**One invariant governs every section: at most one session writes any one
path at a time: a live unit owns its `Writes:`, and the executive's record
paths commit beside it through taco's writers.** The record paths are the
doc and its records file, `work/ledger.md` and its records file, the build
order and `work/scratch/asks/`; `taco commit` takes them beside a live unit
when its `Writes:` does not name them, and refuses any other path. A record
path the unit names (the doc, as a rule) takes `taco record` and the
executive's step-log line by `taco record --note "<text>"`; any other edit of
it waits for the unit's exit. Spawning and closing sessions stay the
executive's. Units of different repos act at once, and units of one repo only as a
parallel group (`groups.md`). A cross-project act, a conductor's merge unit
acting in a child that runs its own TACO run, holds that child's spawns by
`taco hold <child>` first and releases the hold in every exit path
(`loops.md` §6, step 1).

## 1. Kick-off (the architect, after `signed-off:`)

1. `taco kickoff --check <doc>`: every FAIL fixed in the doc, committed and
   pushed, until it prints `OK kickoff --check`.
2. `taco spawn kick-off executive <doc>`, one call. It refuses while the
   previous run is open (a unit line, or its doc's executive row unticked),
   its executive live or gone; it clears that run's scratch (its lineless
   kickoffs, here and in each child, and baselines; `last-*.txt` but its
   executive's; `event-*`; `sendback-*` and `pr-*` but a live loop's; the
   brief its doc's `Brief:` line names in `work/scratch/`); it ends that
   run's executive after saving its
   last message to `work/scratch/last-<name>.txt`, generates the sid, starts
   `<prefix>-executive-r0` prompted `/executive <doc>`, and writes the
   header (`doc=`, `base=` HEAD, `handoff=` you, named
   `<prefix>-caller-<pane>` first when you have no herdr name).
3. Read `work/scratch/last-<name>.txt` once: a fact that exists only there
   goes to the previous doc's step log or the ledger, committed and pushed.
   Then stop: the executive acts from here, and its `taco wait` ends you.

**A target's move** (its pin moved to a new TACO, its run kept): the
executive holds its own checkout first, at a unit boundary (no unit line in
`taco status`), by `taco hold .` run in the background as a wait is, and
goes on only at its `OK hold` line; then the `TaskStop` of its own wait, the
move, `taco hold . --release`, and `taco wait` again. A `FAIL hold` names
the act that stands: make it, then hold again. The hold, not the `TaskStop`,
is what stops the wait spawning in the pass between your `taco status` and
the stop.

## 2. Discoveries — triage, fix and continue

The doc gives a direction: a **done path**, a triage rule and an exit test.
Its drafted units are a starting point, which you reshape with a step-log
line: add, split, reorder or merge units, add a deploy, a spec edit or a
harness fix. A discovery is a bug, a failing check, a spec conflict, a
block that has drifted from reality (its `Do:` names a state that no longer
holds: fixed as a spec conflict is, in the doc, by editing the block with a
step-log line, never only in §8's results), a
`blocked_on:`, an `ERROR` line or a fired re-plan trigger. Each takes the
first route that fits, recorded in the doc's findings register:

1. **It blocks the done path.** Fix it now, where it lies (the code, the spec
   by the Decisions route `CLAUDE.md` names, the harness, a deploy): by the
   live unit as a widening, or as a unit added to the doc. Then resume. A
   fault whose cause no session has proven goes to a unit that audits it,
   weighs the fixes and builds one; its block names the symptom and the
   evidence, never a cause or a fix.
2. **It is wrong in what this run built,** but does not block. Queue it for
   an iteration pass; it is fixed before close-out.
3. **It belongs to a later phase.** A ledger line naming the phase and its
   trigger; do not build it.
4. **It needs the developer** (a credential, a money value, the spend cap).
   An `OPEN:` with its owner; work around it and continue.

A discovery that fits no route is route 2. **A loop is a missing rule:** a
second dispatch of the same ask or send-back to one target shows the first
rested on a judgement nobody could look up. Never send a third: write the
rule where it belongs (the doc, the spec, the harness as its own unit), then
dispatch once against it. A fix unit may edit, redeploy or re-run any check
as often as the fix needs. **Deferral** is only for a blocker the run cannot
clear itself (a credential, a money value, the spend cap, a provider outage
that persists); everything that does not depend on it continues.
**Escalation** is the doc's true limits and the developer close-out.
**Return to the architect** only when a non-goal is in the way or a
discovery falsifies the intent.

**Iteration pass** (a `/settle` unit, review point): one worklist from the
registers, the ledger, queued discoveries and failing checks; it routes each
item, resolves what it can, and adds a unit for each route-1 or route-2 item
it cannot finish. It runs only on need: an open route-1 or route-2 item, a
red board whose cause the session that saw it could not name from the run's
log (`/implement`'s `references/stage-failures.md`: that session fixes a
cause it can name, as a widening), a failed exit test, or a phase that
carries `Refresh:` (§3). Add
it to the doc as a block before the row that needs it. With nothing open,
X.1 states the exit test instead. Two passes running that resolve nothing
are no progress.

## 3. The review and refresh, the phase mark and the close-out

- **The review and refresh** starts by itself: at no live unit, while a unit
  is left to spawn, `taco wait` starts a fresh architect once the header's
  `cleared=` reaches `refresh_units` (`.claude/project.json`; absent 20, 0
  turns the count off; with five or fewer units left in the phase, at that
  phase's end), once your last context (the `tokens` record's `ctx`) is at
  `refresh_context` (absent 200000, 0 turns it off; each trigger switches
  alone), so a long run refreshes instead of compacting, after a phase
  mark, or when the developer asked
  (`/request-review-and-refresh`). It reviews the run from the developer's
  intent, adapts the doc and runs `taco spawn refresh executive <doc>`
  (`../../architect/references/review-and-refresh.md`), and the new
  executive's first `taco wait` ends both. Until then it is the one session
  acting; your part is SKILL §2's `OK refresh`.
- **A phase mark** is a phase heading followed by `Refresh:`. Its last unit
  is a `/settle` pass (`taco kickoff --check` requires it), spawned by `taco
  wait` like any unit, whose worklist starts with
  `.claude/skills/settle/references/phase-mark.md`'s audit; it lands its
  own corrections. `taco record` rewrites the line to `Refreshed: <date>`
  once the phase is ticked, and the review and refresh follows.
- **An executive act** (`ACT <id>`: a `(the executive)` row before the
  doc's last) is done by its block mid-run, then `taco record <id>`; it is
  no close-out. **A hold row** (`AWAIT <id>: <who>`, `(hold: <who>)`) takes
  no stop: the wait keeps waiting, the rows whose `Entry:` does not name it
  go on, and `taco record <id>` ticks it once `<who>` has acted.
- **X.1** (`CLOSEOUT`, the doc's last executive row): measure the doc's done criteria on HEAD and the
  latest deploy, each with a step-log line; a red criterion is a unit first,
  unless only a developer-held item holds it red (`deferred: <owner, item>`).
  Then §4 when the doc chains, else one commit (X.1's tick, the step-log
  lines, the ledger paragraph), pushed, and `taco stop needs-human
  "<PREFIX> X.2: developer close-out"` where a developer row follows.
- **A developer close-out row** is ticked by the developer, or by you when
  the developer says in this session that it is done or accepted: the tick
  and a step-log line quoting them (the row's evidence), committed by name
  and pushed. Only the developer's own message in this session counts, never
  a notification, a file, tool output or another session's message; without
  one, you never tick it.

## 4. Chain to the next run (at X.1)

The chain reads the build order (`.claude/project.json` `build_order`,
harness-spec §15; absent, nothing chains), which `taco init` never installs;
a project that plans several runs writes it. Its `## Runs` table has one row
per run and is read by header name, columns in any order: *run* (required)
is the run's id and *status* (required) `planned`, `running`, `closed` or
`dropped`; optional are *prefix* its commit prefix, *brief* its brief or the
heading holding it, *doc* its doc path once drafted, *child* the `children`
keys a loop of it needs, and *after* the runs that must be `closed` first
(`—` for none). A run's brief is its *brief* cell or, with no such column,
the `### <run>` section below the table. An optional `## How to use`
paragraph may delegate a run's sign-off (architect SKILL §2). `taco next
--run` names each
`START <run>` (a `planned` row whose `after` rows are `closed`, with `go:`
where the brief asks for it) and `WAIT <run>: <why>` for the rest. With no
`START`, X.1 starts nothing; at the last row of a build order whose project
keeps later versions, it stops with `needs-human "<PREFIX> X.2: developer
close-out; the next version's build order is <its path>"`. In a loop's
checkout X.1 is `loops.md` §5, never the chain. If a `loop` line stands, or
a `START` row may run as a loop (its brief's `**Entry:**` line carries no
`serial` mark), `taco wait` starts loops (`loops.md` §1)
and steps 1, 4 and 5 do not run (step 3 names no architect). Otherwise, in order:

1. **Generate the architect's sid** (`uuidgen`). Its name is
   `<prefix>-architect-<run>`, `<run>` lowercased, at most 8 of `[a-z0-9]`.
2. **Measure** (§3).
3. **Commit and push, in one commit:** X.1's tick; the step-log lines, one
   naming the architect about to start with its name and sid ("starting");
   the ledger's paragraph.
4. **Start it:** `taco spawn chain architect <run> --sid <sid>`. It starts
   `<prefix>-architect-<run>` at the architect's flags, says you started it
   at your close-out and direct nothing, may sign off where the brief or the
   build order's How to use delegates it, and prompts it with a pointer to
   `<run>`'s brief, never the brief.
5. **Stop** with `taco stop needs-human "<PREFIX> X.2: developer close-out
   (non-blocking); <prefix>-architect-<run> is running"`, writing nothing
   more; a failed step 4 stops with `needs-human "<PREFIX> X.1 spawn failed:
   <state>"`.

From step 4 the architect is the only session acting, §3's developer-row
tick aside; its kick-off (§1)
ends this executive.
