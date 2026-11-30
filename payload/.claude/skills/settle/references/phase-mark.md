# The phase-mark audit

Read only when your `/settle` block closes a phase whose heading carries
`Refresh:` (`../../executive/references/ends.md` §3): the audit of the run's
records.
It is the first source of your worklist; you land its corrections yourself,
in this pass, like any other item. Whether the plan is still the right
one is not audited here: the review and refresh that follows this unit judges
it (`../../architect/references/review-and-refresh.md`).

**Inputs:** the doc (status, the step log since the last mark, the
registers), the ledger, `taco status`, and Git. The step log and Git say
what the run did and decided.

**Audit** each item against evidence read in this session:

- Every ticked step's `evidence:` against the thing it claims, and every
  `[ ]` step's `Done:` against that step's **own** outputs, never a downstream
  unit's done-when.
- **The ledger, whole.** It is the file most likely to have rotted, and its
  rot is invisible to the session that wrote it:
  - every pair of lines that disagree, usually a correction appended without
    retiring the text it superseded;
  - dated narrative or session history, which the harness spec's
    durable-work rule (`.claude/harness-spec.md` §5) deletes once its live
    state is recorded;
  - items whose closure evidence exists but which are still listed;
  - items with no owner or next action;
  - text copied from the doc instead of pointed at.

  Then the ledger against the doc, and both against measured state: `git
  status -sb`, `taco verify` and the record the Decisions route `CLAUDE.md`
  names.
- Any number in an evidence line that is an estimate rather than a count.
- Any step-log decision taken without weighing the alternatives its own
  finding named.
- Anything run beside another unit in one working tree, or in one repo
  outside a parallel group whose spawn passed
  `../../executive/references/groups.md` §1's rules.
- **The panes:** `herdr agent list` and `herdr pane list` against the
  inventory, only what is this project's (its prefix, its home workspace,
  a cwd in this project): no pane outlives its unit. `taco wait` reads once
  and closes each `handoff=` entry and each idle agent named under the
  prefix that has no line; a pane or agent still open with no line that is
  neither the header's own session nor in `handoff=`, or a `handoff=` entry
  that stays, is a finding. Press nothing in it.
