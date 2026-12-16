# Parallel loops and the conductor

A **loop** is one run of the build order driven by its own architect and
executive in its own worktrees, on branch `run/<run>`, handing its work over
as pull requests. The **conductor** is the executive on `main` that starts
loops, merges their pull requests and tears them down; it runs no unit of a
run beside them, only merges, syncs, teardowns and the child units that
answer a loop's ask (§6). The terms, who writes which record, the names and
the run directory's layout are `.claude/harness-spec.md` §15. Which runs may
start this way is the "Parallel runs" paragraph of the build order.

**Which checkout you are in** is `git status -sb`'s branch. On `main` you
conduct: §1, §2 and §6–§8 are yours. On `run/<run>` you are a loop: §3 and
§5 govern you. Where another text says "the ledger", a loop reads and writes
its doc's Status line and step log; where it says "push `main`", a loop
pushes `run/<run>`. §4 is a unit's, in either.

**At most three loops run at once.** The number is the developer's; a
harness unit changes this sentence when the developer says.

## 1. Conduct

Two entry points:

- `/executive conduct`: a fresh executive on `main` with no doc of its own,
  started by the developer at `taco session executive`'s flags with
  `--settings '{"outputStyle":"executive"}'` and `--remote-control <its
  name>`. Its doc is `work/ledger.md`: its call lines and its merge, sync,
  ask and teardown step blocks go in the ledger's conductor paragraph. Its
  first `taco wait work/ledger.md` writes the inventory header when none
  exists (`OK claim …`).
- `/executive <doc>` on `main`: the run's executive
  conducts by this file, its record the doc's step log; a merge, sync or
  ask unit is added to the doc as a block by step-log line.

`taco wait` does the boundary work: with no unit of yours live it starts the
first startable row by `taco start-loop` while fewer than three loops run
(§2), and it reports each loop event once (§6). A loop event that arrives
while a unit of yours is live is acted on at once when it needs no unit
(a prompt, a finding); a merge unit waits for that unit's clear, and a
`READY` so deferred comes again once it clears.

**A conductor with a live loop is never without a `taco wait`.** The
developer answers a loop in its own pane, and only the wait hears it move:
`ALLWAIT` and a developer row are told to the developer once, with `taco
wait` run again, and only §1's end stops with no wait.

**A brief change.** A loop reads its brief from `main` only when it next
merges `main` in, so when a commit pushed to `main` changes a live loop's
brief, send that loop's executive one prompt naming the `main` sha and the
note (harness spec §15's seventh exception), with a record line, and press
nothing more. The loop merges `origin/main` in at its next unit boundary.
A pin move on `main` (project.json's `taco`, a harness sync) is a brief
change: each checkout runs its own pin, so a loop stays on its old build
until it merges `main`; once it does, its live wait hands itself to the
new build at its next pass, with no wake.

**Pause and move.** `taco spawn pause executive`, `resume executive` and
`move executive`, run on `main` (pause from your own pane too; move and
resume from a pane that is not yours), act on you and your units first,
then run the same verb in each `loop` line's checkout, from that pane,
which is not that loop's executive (§8). A loop paused is no `GONE`; asked
to pause, run the pause yourself.

**The end.** With no `loop` line left: a run's executive before its X.1
continues to it; at its X.1, or as `/executive conduct`, it chains by
`ends.md` §4 when `taco next --run` names a serial `START`, and otherwise
stops with `taco stop needs-human "conductor: no loop live and no run
startable"`.

## 2. Start a loop

`taco wait` starts it (`OK row <run> running commit=<sha>`, then `OK
start-loop <run> ws=<id> dir=<run dir> architect=<name> sid=<sid>
children=<a,b|->`): `taco start-loop` sets the row `running` with its doc
cell and change-log line, commits and pushes that on `main` before the
worktrees, starts the architect `<prefix>-<run>-architect`, and writes the
`loop` line. Nothing is yours to record. Its `--child` names come from the
row's *child* cell. Every session the loop starts carries the grant for each
child worktree: `taco spawn` adds it from the checkout's own `children`.

**A failed start**, `ERROR start-loop <run>: FAIL <step>: <why> (left:
<what>; run <teardown>)`: run the teardown it names (`--undo` with the
start's `--child` names), then in one commit, pushed, set the row back to
`planned` with its doc cell `—` and a change-log line, and record the
finding.

## 3. Inside a loop

- **The architect** drafts `work/plans/<run>-implementation.md` on the
  branch and hands off by architect SKILL §5 with no ledger paragraph and no
  row edit: the conductor's start wrote the row. It commits the doc by path,
  pushes `run/<run>`, and kicks off by `ends.md` §1 in its checkout.
- **Units** commit by path and push `run/<run>`. The child worktree is the
  `children` path resolved against the loop's checkout. A unit that writes a
  child commits and pushes that worktree's `run/<run>` by `git -C`, the
  child's board by its path. Exit checks there expect `run/<run>`.
- **The executive's** own commits read `Step log: …`; it edits no row or
  change-log line of the build order, and appends a note under a later
  brief as anywhere.
- **Merging `main` in.** A loop merges `origin/main` into its branches by
  §4, the child's first, then the parent's, only when `main` holds
  something the run needs, when a `READY` verdict (`git merge-tree`) names
  conflicted paths, or at its next unit boundary when the conductor's
  prompt names a brief change (§1). Never for the conductor's records alone
  (`work/ledger.md` lines, build-order rows, step-log commits): the
  conductor's merge unit merges the branch on `main` and boards the merged
  tree anyway (§6). The unit is a block added by step-log line, its title
  `Merge origin/main …` (`#### M.1 Merge origin/main into each branch`):
  `Writes:` the paths the merge brings and the doc; `Done:` `origin/main`'s
  tip is in each pushed branch, with the full board green on that tree.
  When every pushed branch already holds `origin/main`, `taco wait` spawns
  no session for it: it records the block with `origin/main`'s sha, `nothing
  to merge` in its done line.
- **The usage limit** is `taco wait`'s hold of the Claude account it was
  met on. A unit's holds spawns only while its account (its line keeps the
  one its session started on) is the active one; once another is active,
  `HELD <unit>` names the resume that moves it there (units.md §4) and new
  units start on the active one. The loop executive's own limit holds its
  whole wait, which wakes it at the reset; once another account is active
  the wait says `HELD <name>` once, for the developer to resume it there.
- **An ask.** A change the loop needs in a child it may not write (no child
  worktree, or a fix that belongs on the child's `main`) is asked, never
  made: the loop's executive writes `work/scratch/asks/<ask id>.md` in its
  own checkout, `<ask id>` of `[a-z0-9-]{1,16}`, first line `ask <ask id>
  unit=<asking unit> blocks=<units it blocks, comma-separated, or ->`, then
  the need, plus one step-log line. It continues whatever the ask does not
  block. When the conductor prompts it with the answer, it appends `answer
  <child sha>` to the file and a step-log line. Until then `taco next`
  holds each unit the `blocks=` names, and each whose `Entry:` reads `ask
  <ask id> answered` (`WAIT <unit>: ask <ask id> is not answered`); the
  loop's own wait releases them at its next pass, with no paste.
- **A loop deploys.** A done item that needs production is built, deployed
  and measured in the loop: a unit of tier `deploy` runs the Deploy line of
  the repo it changes from `run/<run>`, after a review point, and the last
  deploy before the pull requests is from the head the merge of `main` left.
  A secret it generates lives in its worktrees' gitignored `.env`, which the
  teardown deletes: heading 7 (§5) names how the conductor carries it into
  `main`'s checkouts without printing it. Where another live loop deploys the
  same target, heading 7 asks the conductor for a redeploy from `main` after
  the merge.
- No session here reads, prompts or closes a pane of the conductor's
  workspace.

## 4. The merge recipe (either direction)

Used by a loop's unit that merges `main` in, and by the conductor's merge
units (§6). "The other side" is `origin/main` in a loop's checkout and
`origin/run/<run>` on `main`: always the pushed ref. The merge is a unit's
work, never an executive's, and it runs with no other unit live in its
checkout. In a checkout that runs its own TACO run, it runs only under
`taco hold` (§6, step 1).

1. `git fetch -q origin`, then `git merge --no-ff --no-commit <the other
   side>`. "Already up to date." means there is nothing to merge: stop with
   the board line the last unit quoted on that head (a loop's merge-in unit
   with nothing to merge is not spawned at all: §3).
2. Resolve by class (`git diff --name-only --diff-filter=U`), and nothing
   else by hand:
   - **harness-owned files** in a parent (each file
     `.claude/harness-manifest.json` lists, and the harness block of
     `CLAUDE.md`): `main`'s side by path, `git checkout origin/main --
     <path>` in a loop's checkout and `git checkout HEAD -- <path>` on
     `main`; the sync (§6) reinstalls them from the merged child;
   - **records**: an appended note in the build order, and a decisions
     record that only appends: both sides, in no order (each entry is
     dated). `docs/decisions.md` merges so by itself: `taco init` gives it
     git's `union` driver in `.gitattributes`. `work/ledger.md`
     is never edited in a loop, so a conflict there is a real conflict;
   - **a generated file**: `main`'s side by path, then its generator rewrites
     it on the merged tree;
   - **anything else** is a real conflict. In a loop's checkout the merge
     unit resolves it with the Edit tool, a spec change by the Decisions
     route: `main`'s decision stands unless the branch's evidence
     contradicts it. Where that is more than one unit's work, it runs `git
     merge --abort`, the loop changes its own side in a unit, and merges
     again. On `main` the merge unit runs `git merge --abort` and sends the
     pull request back (§7).

   **`git checkout <ref> -- <path>`, for the classes above, is the one `git
   checkout` the harness sanctions,** and only in this by-path form.
3. `git add` each resolved or regenerated path by name, then `git commit -m
   "<PREFIX> <unit>: merge <the other side> at <sha>"`, naming no path,
   `<sha>` being `git rev-parse --short <the other side>`, and push nothing
   yet. **This is the one commit without paths the harness sanctions:** Git
   refuses a commit by path while a merge is open, and the merge ran alone in
   its checkout. In a parent whose merged corpus needs the merged child's new
   commands, the sync (§6's step 2) is committed first, and this merge after
   it.
4. On that commit: `taco verify` (full) green, its result line quoted; and,
   since every merge unit is a review point, the reviewers of `/implement` §6
   once over what the merge changed and this side's commits since its own
   last review point. A red whose cause is in the other side is a real
   conflict: the unpushed merge commit is dropped by `git reset --keep
   ORIG_HEAD` (the one reset the harness sanctions), then as step 2's real
   conflict. A red of this side's is fixed in a commit before step 5.
5. Only once green, push the checkout's own branch, once, carrying the sync
   and the merge together.

Never `gh pr merge`, a squash or a rebase: on GitHub nothing has run the
board on the merged tree, and evidence lines cite commit ids that a squash
or a rebase replaces.

## 5. The pull requests and close-out (loop, at X.1)

Its last unit has run the full board and pushed; `origin/main` is merged in
first only where §3 asks for it (what the run needs, or a conflicted
verdict), never for the conductor's records alone. Then the loop's
executive, at `CLOSEOUT X.1`, in order:

1. Measures the doc's done items, on that head and on what it deployed, and
   carries each durable fact of its own `work/scratch/` (a measurement, a
   finding, a path or id found nowhere else) into its doc, which the merge
   brings to `main`: the teardown removes the scratch unread.
2. Opens one pull request per repo the loop changed, from `run/<run>` to
   `main`, the child's first: `gh pr create --repo <child slug> --base main
   --head run/<run> --title "<PREFIX>: <the run's brief heading>"
   --body-file work/scratch/pr-<run>-<child>.md`, the slug in two calls: `git
   -C <child worktree> remote get-url origin`, then its value passed, never
   one line; then the parent's, with
   `--body-file work/scratch/pr-<run>.md`, its body linking the child's.
3. Ticks X.1's evidence with the pull requests' numbers, commits by path
   (`<PREFIX> X.1: pull requests <n>…`), pushes, ends the turn with one line,
   and idles. It chains nothing, sets no row and runs no `needs-human`:
   waiting for the conductor is not a stop. Nothing tells the conductor:
   its wait, never unarmed (the stop gate refuses its turn end while a
   loop line stands and no wait is live), hears `READY` at the pushed head
   (§6).

**The parent's body** is the doc's path, then two headings, each present even
when its answer is "none": 7 **After the merge, the conductor** (the child
pull request this one depends on, the sync, a secret to carry into `main`'s
checkouts and a redeploy where §3 asks for them, the row to set `closed`,
anything else only `main` can do); 8 **Open** (the doc's open rows with
their owners, and what was not assessed). **A child's body**: the doc's
path, heading 8, and "Parent PR: follows", edited to its number once it is
open. Nothing personal goes into a body: no email address, account name or
token.

**Prompted with a send-back** (§7): fix it as a unit, merge `origin/main` in
in each repo whose verdict or board the send-back names, push, rewrite the body files, `gh pr edit <n>
--body-file <file>` for each, and idle again.

## 6. The loop events and the merge unit

`taco wait` reads every `loop` line and reports each event once (the line's
`<seen>`):

- `ASK <run> <ask id> <path>`: route it by your doc's triage, recorded with
  the ask's id. A child fix is a child unit on `main` (`C-<run>-<ask id>`, a
  block like a merge unit's), then the sync where this repo installs from
  that child (`S-<run>-<ask id>`), then one prompt to the loop's executive
  naming the child sha (harness spec §15's exceptions).
- `READY <run> <repo>#<n>@<sha7>… merge-tree <repo>=<verdict>…`: every repo
  the loop changed has its pull request open or merged, one open at least, at a
  head not yet reported, and the loop's executive is idle or done with no
  unit line and `handoff=-`. A conflicted verdict (paths, not `clean`) is a
  send-back with no merge unit (§7). On `clean` (or `merged`) the wait
  itself, on `main` with no unit of yours live, no hold and no review due,
  and the checkout clean, adds the `M-<run>` block below after the doc's
  last unit block with its step-log line, commits the doc by path, pushes,
  and spawns it: `OK merge-unit <run> M-<run> commit=<sha>`, no event. Any
  other state is the event, naming it: with a unit live, the wait starts it
  once none is (told once more then, and never for a log-only push); a
  hold, a dirty checkout, a block already there or a failed step (its
  `FAIL merge-unit <step>:` line first) is yours to start by hand, below.
- `MERGED <run>`: the wait itself, with no unit live, no merge hold, and
  `main` clean and level with `origin/main` (the sync pushed), runs the
  teardown (§8) and pushes its record line: `OK teardown <run>`, `OK record
  …`, no event. Any other state, or a teardown refusal (its `FAIL` line
  first), is the event, the teardown yours by §8.
- `GONE <run> <name>`: restart it (§8).
- `BLOCKED <run> <name>`: `blocked` at two passes running. A finding in your
  record and an `OPEN:` for the developer, who reaches it by remote control;
  you press nothing in a loop's pane.
- `ALLWAIT <run> <name> <why>; …`: every loop waits on the developer (a
  loop whose doc prints `AWAIT`, a hold row, waits on its `<who>` and
  makes none). Tell
  them once, in one line, what each needs (each is answered in its own
  pane), and run `taco wait` again: it reports the loop that moves, and
  while the ALLWAIT stands with no unit live it has no `TIMEOUT`.
  `ALLWAIT` is told once per set of loops and reasons: a loop that works
  and settles back to the same wait is no new one, and none comes while
  `taco next --run` names a `START` the wait can start (it starts it).

**The merge unit** `M-<run>`, one per loop over every repo it changed, so that each
repo's board runs against the other's merged code (a child's suite may run
the parent's, and a parent's sync needs the merged child): a review point,
a block added to the doc by step-log line with its evidence line (by the
wait on a clean `READY`, in this shape): tier
`common` (`deploy` if it runs the Deploy line); session `/implement`;
context this section and each pull request by `gh pr view <n> --json
body,files`; `Writes:` the pull requests' files, the build order and your
record. It runs with no other unit of yours live, in this order:

1. Per child in the set that runs its own TACO run (a
   `work/scratch/executive.md` of its own), first `taco hold <child>`, run
   in the background as a wait is, and go on only at its `OK hold` line;
   a `FAIL hold` is a finding, and nothing is merged there. It holds that
   child's spawns, so no session of its own run acts in the checkout while
   you merge. Its lines go in at once, beside the units still live there,
   and every pin of taco, an old one too, reads them as a live unit of the
   child and of each of its children. So the child's `taco wait` spawns no
   unit after them and starts no loop. It still clears and records the units
   that end, and the lines raise no event to its executive. The take never
   stops that wait. It waits until the child's own wait has cleared every
   unit line, with no record pending, no close-out, developer or group row
   due, and the checkout clean and level. A unit that has finished but is
   not yet cleared is never the boundary: its own commit stays last. A long
   unit there means a long take, and the merge waits for it. Then per child, §4 steps
   1–3 in your own child checkout (by `git -C <child>`), the other side
   `origin/run/<run>`: merged and committed, unpushed. **Every exit path
   releases each hold you took** with `taco hold <child> --release`: after
   step 5's push, and before any send-back, finding or stop. A hold left by
   a crashed unit is released when its pane is gone or it is two hours
   old, by the watch the take starts, or by the child's next wait on a new
   pin.
2. Where this repo installs its harness from a child, the sync: `taco install
   --src <child>` from that merged child, then `taco update .`, its changes
   committed, unpushed. That install moves the shared PATH `taco` before step
   4's boards, so a red board, send-back or stop after it reinstalls the
   child's prior main by `taco install <rev> --src <child>` at that commit.
3. §4 steps 1–3 on this repo's `main`; before the merge's commit it sets the
   run's row `closed` in the build order and stages it.
4. §4 step 4 in every repo, each board on its merged tree; a red is §4's.
5. Only when every board is green, push each child's `main`, then this
   repo's, and read `MERGED` for each pull request (`gh pr view <n> --json
   state`).

Where a child's own session sits idle (a paused run), you then end it by
`taco end --child <key> <name> <pane>` (harness spec §15's fifth exception),
after the unit has read its last screen once. Then what heading 7 names, or
a unit for it. Any state but `MERGED` after a push is a finding, and nothing
more is pushed to change it. Then
`MERGED <run>` is the wait's teardown (§8, §6), once no unit is live.

## 7. Send-back

On a conflicted `READY` verdict, a real conflict at a merge unit, or a red
board whose cause is in the branch: the finding (the paths, or the board's
line) goes to `work/scratch/sendback-<run>.md` and to the pull request by
`gh pr comment <n> --body-file work/scratch/sendback-<run>.md` (a merge unit
first runs `git merge --abort` and reports `PARENT REQUIRED` with the
branch's head, ending with no commit). Write the step-log line with that
head, and prompt the loop's executive by name, restarting it first if it is
gone: `herdr agent prompt <its name> "Pull request <n> was sent back: read
its last comment (gh pr view <n> --comments), fix it as a unit, merge
origin/main in again, push, update the body (gh pr edit <n> --body-file <its
file>), and idle."` `taco wait` reports `READY` again only at a new head. A
child's pull request sent back holds the parent's too. A second send-back of
the same finding is a loop (`ends.md` §2): write the missing rule, never a
third.

## 8. Restart and teardown

**Restart** a loop `GONE` reports: `taco spawn restart architect|executive
--cwd <the loop's checkout root> --workspace <the loop's workspace> --resume
<its recorded sid>`. It starts the session under the same name in a new tab
of that workspace, with its role's flags and the grant of each child
worktree, prompted to redo its skill's resume step. A restart that fails is
a finding and an `OPEN:` for the developer, and you continue.

**The pause and the move over loops** (§1): the conductor's verb runs each
loop's own `taco spawn pause|resume|move executive` in that loop's parent
checkout and workspace, which ends or resumes that loop's executive and
units by their sids, its lines kept; none is a restart. A loop whose
executive has no header yet (its architect still at work) is a `FAIL` line,
paused by hand at its pane.

**Teardown**, on `MERGED <run>` with the sync pushed, or after a failed
start (`--undo`). On `MERGED` the wait makes it (§6); by hand only when its
event names a state or a refusal. The loop's scratch is not read: its X.1
carried each durable fact into its doc (§5).

1. `taco teardown <run>`, or after a failed start `taco teardown <run>
   --undo [--child <name>]...`; what it checks and removes is `taco teardown
   --help`'s, and it deletes the `loop` line. A loop workspace the developer
   has already closed is no failure: the parent worktree goes by git. A
   dirty worktree it refuses is never forced: prompt the loop's executive
   to commit the work or name it. A branch it cannot delete holds an
   unmerged commit, merged again by `M-<run>` (§6's merge unit) or reported.
2. On `OK teardown <run>`, commit one record line (`Ledger: loop <run> merged
   and removed`, an empty commit), push.
