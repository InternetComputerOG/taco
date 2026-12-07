# The readiness block

Every session's final message. Values below are shape, not project status.

```yaml
verdict: GREEN | LOCAL FIX | PARENT REQUIRED | EXTERNAL BLOCK | UNASSESSED
checks: <each command run and its result line; SKIP stays SKIP>
resolved: <corrections, widenings and decision ids>
findings:
  - "route <1-4>: <what, where, and why it is not fixed here>"
blocked_on: <each blocker and the fix it needs>
deferred: <a blocker this run cannot clear, and its owner>
unassessed: <a deployed service not checked>
next: <the exact command or edit>
```

A key with nothing to say is left out. Never under `deferred:` or
`unassessed:`: work a later unit or run of the plan owns, the coordinator's
next step, "none". `next:` is required only off GREEN: a command or an edit this repo can
start from, never "await".

A stage that did not run did not pass.

**A finding** is a fault or gap this unit found and did not fix because it
is not this unit's: in another unit's or loop's file, in the spec, a risk a
later unit must meet. Each item opens with its route by the executive's
ends.md §2 (`route 1:` to `route 4:`), and the executive routes it into the
doc's findings register. Not a finding: what you fixed or widened
(`resolved:`), a blocker of this unit (`blocked_on:`), work a later unit
already owns, the coordinator's next step.

**What reads it.** The unit's own Stop (the end check) runs `taco exit`'s
checks on a GREEN block (a `findings:` item that names no route 1-4
fails), and the Stop gate (or `taco wait`) saves it until the unit is
recorded. `taco wait` clears a GREEN block with no `blocked_on:`,
`deferred:` or `unassessed:` key that cites an id, and one with `findings:`
then wakes the executive as `FINDINGS <unit> <n>`; any other block is an
event for the executive. `taco record` ticks the doc with the run ids,
decision ids and commit shas of `checks:` and `resolved:`, and keeps the
block whole, its findings with their route, in the doc's records file:
`taco log <unit>` prints it, `taco findings` the findings. Put an id where
it is evidence, a finding under `findings:`, and a blocker under its own key.
