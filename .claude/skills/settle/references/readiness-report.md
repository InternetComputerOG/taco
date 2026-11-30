# The readiness block

Every session's final message. Values below are shape, not project status.

```yaml
verdict: GREEN | LOCAL FIX | PARENT REQUIRED | EXTERNAL BLOCK | UNASSESSED
checks: <each command run and its result line; SKIP stays SKIP>
resolved: <corrections, widenings and decision ids>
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

**What reads it.** The unit's own Stop (the end check) runs `taco exit`'s
checks on a GREEN block, and the Stop gate (or `taco wait`) saves it to
`work/scratch/yaml-<unit>.md`. `taco wait` clears a GREEN block with no
`blocked_on:`, `deferred:` or `unassessed:` key that cites an id; any other
block is an event for the executive. `taco record` ticks the doc with the
run ids, decision ids and commit shas of `checks:` and `resolved:`, and
copies `resolved:` into the done line verbatim. Put an id where it is evidence, and a blocker under its own key.
