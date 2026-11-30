# Parallel units in one repo

Units of one repo run at once only as a **parallel group**: each member in
its own linked worktree of the repo's checkout, on its own branch cut from
the checkout's branch, with its own Stop gate, exit check and end, landing
back on that branch one at a time. The terms, the layout and where each line
is enforced are `.claude/harness-spec.md` §16. A loop holds at most six live
units, counting every repo. The number is the developer's, and it is a
capacity, never a target: §1 decides whether a group runs at all.

## 1. When a group pays

A group buys wall time with tokens. It pays when the time it saves is worth
the merges, board reruns and conflict work it adds, and the numbers below
decide that, measured, never how separable the units look. The architect
applies these rules when drafting
(`../../architect/references/implementation-doc.md`, element 7) and you
apply them again at `GROUP` (§2).

**Measured terms**, for a group of n members in one repo:

- **T**, a member's length: the median time from spawn to clean exit of
  this run's cleared units of the same tier in that repo, from the step log.
  With none measured, the group's first member runs alone as the pilot, and
  its time is T.
- **B**, the board: the wall time of what a member's `Done:` runs in that
  repo (the full `taco verify`, and any suite every member runs), timed on the
  last unit that ran it.
- **S**, the set-up: the time to make a fresh worktree able to run the
  board. A worktree starts with tracked files only, so S is 0 where the
  board needs nothing else, and the measured install otherwise. A board that
  needs an untracked file no unit can recreate (a secret) keeps the repo
  serial.
- **r**, the merge-and-board rounds, each one merge and one more B. A
  lander merges once per landing since its last merge, so with T values
  close (landings less than B apart) r is the worst case (n − 1)·n/2; spread
  by at least B, it is n − 1. Every lander after the first merges, whether
  or not a member landed in between, since each landing's record commit
  moves the branch. A member that commits nothing in its worktree (its work
  is a child's, by `git -C`) lands nothing and is left out of r.

**Saved** = (the sum of T − the longest T) − n × S − r × B. Each predicted
conflict file takes its resolution off that.

**A unit joins a group only when every rule holds.** Otherwise it is serial,
and the dependency map names the rule that kept it so.

1. **Independent.** No member is another's predecessor, and no member's
   `Do:` or `Context:` names a section or a behaviour that another member's
   `Do:` changes. A file merely cited in `Context:` is no dependency.
2. **Long enough.** Saved is at least 20 minutes for the group, and each
   member's T is at least 2 × (B + S). A short unit, or one that is mostly
   board, is cheaper serial.
3. **Overlap, classed per file two members write:**
   - *mechanical*, allowed and never counted, because §3 resolves it
     without judgement: a counter line (recounted by its own check, which is
     red on a wrong count); a generated file (its generator, on the merged
     tree); a sectioned record where both sides are kept (cases appended to
     a suite, a new section, bullet or table row);
   - *non-mechanical*, counted: two members editing the same named section,
     function or table row of one file. A pair shares at most one, named as
     its predicted conflict file; two or more keep the pair serial;
   - *never shared*: a file a member rewrites, reflows or moves whole, and a
     capped file whose headroom is less than the members' summed additions,
     where each passes alone and the merged tree is red.
4. **Nothing shared outside the worktree:** a port, a local server or
   database, a deploy target, a child repo reached by the grant.
5. **Never a member:** a review point, a `/settle` pass, a merge unit, a
   `deploy` unit. A review point reads the diff since its review base, which
   in a worktree misses the other members' work, so it runs after the group
   has landed.
6. **No unit is split to make a group:** each session pays its start-up and
   its context again. And at most six units are live per loop.

**The mark**, in the doc's dependency map: one line per group (no group, no
`Parallel:` line), and one per set of units that looked separable and is
not.

```text
Parallel: <id> = <unit>, <unit>[, …] · mechanical: <file> (<class>)[, …] | none · conflicts: <file> (<section>) | none · T: <min>[, …] · B: <min> · S: <min> · r: <n> · saves: <min>
Serial: <unit>, <unit>[, …] · <rule>: <the file and section, or the number>
```

A number there is measured or reads `unmeasured`; an unmeasured T makes the
group's first member its pilot.

## 2. `GROUP`: spawn, land, record (executive)

- **The mark is a proposal.** Test it again with what is now true: T and B
  from the step log; r from the units now live; each live member's changed
  files (`git -C <its worktree> diff --name-only <branch>...HEAD`) against
  the candidate's `Writes:`, classed by rule 3; the live count. A group that
  no longer passes runs serial: remove its `Parallel:` line with a step-log
  line naming the rule, commit, and `taco wait` spawns the units one by one.
- **Spawn** each member by hand: `taco spawn <unit> --worktree`. `taco wait`
  then reads each member's line like any unit's. A checkout holds either one
  unit in its own cwd or units in worktrees of it, never both: `taco spawn`
  refuses the mix, a second unit in one worktree, and a seventh live unit.
- **Land one at a time.** `taco wait` clears each member's GREEN by `taco
  exit <unit> --end --record`, which lands it (a fast-forward and its push,
  so the branch gets exactly the tree the member boarded), removes the
  worktree and its branch, and ticks it. A member behind the branch is an
  `EXIT <unit>` with `FAIL level`: prompt it to merge by §3. The last
  unstarted member, once the others have landed, runs in the checkout
  itself: alone it has nothing to merge.
- **A landing is not a review point:** the board on the merged tree and the
  exit check are its review. The phase's review point reads the whole
  group's diff from its review base.

## 3. The merge recipe (a member, in its own worktree)

Modeled on `loops.md` §4. "The branch" is the checkout's branch, as the local
ref: the worktree shares the repo. The recipe runs whenever `git rev-list
--count HEAD..<the branch>` is not 0: before the member's final board, and
again when its exit check sends it back.

1. `git merge --no-ff --no-commit <the branch>`.
2. Resolve by class, and nothing else by hand (`git diff --name-only
   --diff-filter=U` lists what Git left unmerged):
   - **a generated file:** the branch's side by path (`git checkout <the
     branch> -- <path>`, `loops.md` §4's one sanctioned form), then its
     generator on the merged tree;
   - **a sectioned record:** both sides, the branch's first;
   - **a counter:** the number its own check reports on the merged tree;
   - **a capped file** now over its cap: shrink your own addition;
   - **anything else** is a real conflict. The branch's side landed first
     and is recorded, so it stands: change your own side with the Edit tool.
     A fix that must change the landed side is a widening, listed under
     `resolved:`.
3. `git add` each resolved path by name, then `git commit -m "<PREFIX>
   <unit>: merge <the branch> at <sha>"`, naming no path (`loops.md` §4 step
   3's sanction), `<sha>` being `git rev-parse --short <the branch>`. Push
   nothing: the member lands only by `taco exit --end`.
4. On that commit: `taco verify` (full) green. A red whose cause is the
   branch's side is yours to fix here, in a commit, as a widening. A red you
   cannot fix drops the merge commit by `git reset --keep ORIG_HEAD`
   (`loops.md` §4 step 4), then as the paragraph below.
5. Only once green, the readiness YAML again, quoting the board run on that
   commit.

Where the conflict is more than this session can finish: `git merge
--abort`, and `PARENT REQUIRED` naming the files. The executive ends the
session and spawns its merge unit: the same unit id by `taco spawn <unit>
<one tier up> --worktree`, which reuses the worktree and its branch, with a
`--note` file holding this recipe's step list.
