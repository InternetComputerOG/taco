# Local fix, or genuinely not yours

**A red board is read before anything is planned for it.** Its FAIL line
names the run's log (`log=work/scratch/verify-<id>.log`), kept per run:
read it for the failing test and its assertion first. A cause you can name
is yours to fix now, as a widening listed under `resolved:`, whatever the
stage; only one you cannot name goes to the coordinator, for an iteration
pass. Re-running a suite to find a cause is the last resort, stopping at the
first failure.

| Stage FAILs | Whose it is |
|---|---|
| `corpus` | yours, with the corpus module installed: run its tools in the order its stage runs them and fix the first finding; never hand-edit a generated file. Without the module the board has no `corpus` row |
| `harness` | yours: a harness file over its cap, a cited path or slash-procedure that does not exist, or a settings or `.claude/project.json` invariant broken. A harness change is its own unit, so a red `harness` you did not cause is a finding for the coordinator |
| `stages` | yours: `.claude/project.json` is unreadable or ill-typed, so no project stage ran |
| a project stage | yours, always; read its `run` in `.claude/project.json`, then the failure. Never weaken a rule or a test to pass it; a test the spec gives no basis for goes to the Decisions route `CLAUDE.md` names |

**A credential or live service this environment does not hold** is
`taco stop needs-human "<reason>"`. Name the credential.
That is the one honest use of it: not a fixable test, not a lint error, not a
question you have not looked up yet.

**A fact you cannot resolve** is `taco stop
unresolved-context "<query>"`, after the project's look-up route (`CLAUDE.md`)
missed and after you checked the Decisions record and `work/ledger.md` for it.

Those are the two declarations `taco stop` accepts. Repeating a command that
already failed the same way is not a recovery path: each route above ends
somewhere.
