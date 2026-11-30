# What a verdict may claim

| Verdict | It means | It never means |
|---|---|---|
| `GREEN` | the named unit's work is done and its prerequisites hold at the assessed snapshot | that later units work, or that future tests pass |
| `LOCAL FIX` | work remains inside this repo; do it, and report this only if it is still open at handoff | a way to hand a fixable defect to someone else |
| `PARENT REQUIRED` | the doc's coordinator must decide: a shared decision, a file another unit owns | a lint failure, a broken install, or a test you have not read yet |
| `EXTERNAL BLOCK` | a credential, service, money value or provider behavior this environment cannot reach | something a retry or a local fix would clear |
| `UNASSESSED` | no unit could be scoped, or the evidence is insufficient | a pass — it is the honest answer, not a soft green |

**No unit, no green.** If the request and the doc name no unit, report repo
diagnostics with `verdict: UNASSESSED` and say so. Do not invent a unit, and do
not answer with "the repo is fine".

**Missing required input, no green.** An unanswered security, money,
ownership, persistence or externally visible behavior question that the unit
needs blocks it. Calling it deferred does not unblock it: a deferred item names
its dependency and stays visible.

Not blockers, nor `deferred:`: open questions unrelated to the unit, work a
later unit or run owns, backlog counts.

**Exit codes are not verdicts.** `taco verify` keeps its own exit codes and means
exactly what its `--help` says.

**Readiness expires.** A change to the unit, its source, an installed
dependency or a source it rested on invalidates the conclusion that rested on
it, and only that one. Re-run the part that moved.
