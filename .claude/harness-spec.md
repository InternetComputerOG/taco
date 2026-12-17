# Harness specification

It describes what runs; §13 names the installed but unexercised.

## 1. Ownership, scope, reading routes

This document owns the agent harness: the harness block of `CLAUDE.md` and
everything under `.claude/` — settings, output styles, skills, reviewers,
rules, hooks and scripts — plus the board, the Stop gate, the shapes of the
`work/` records and how a session hands off.

It does not own product behavior, data or invariants: those are the
project's spec, which `CLAUDE.md`'s project sections name (Look up,
Decisions, Invariants, Deploy), with the project's machine-read values in
`.claude/project.json`. A run's scope is its implementation doc,
`work/plans/<name>-implementation.md`. The developer's instructions and a
signed-off doc's authorizations still govern execution.

| Task | Read first | Then |
|---|---|---|
| Changing the harness | §§2, 4, 12 | the section that owns the piece, and its callers in §12 |
| An ordinary unit | `CLAUDE.md`, `/implement` | the project's look-up route; not this document |
| Planning or running a run | `CLAUDE.md`, `/architect` or `/executive` | the doc and its ledger paragraph; not this document |
| A hook, Stop or board failure | §§6–8 | `taco verify`, `taco check` or `taco hook <name>`, and its cases in taco's `go test` |
| Resuming after a compaction | §5 | the procedure's own resume step |

## 2. Design rules

1. **The next useful unit first.** One session carries its unit through its
   natural follow-ups; nothing forces a fresh chat per heading or repair.
2. **One owner per fact.** A generated file names its generator; an index is
   an address book, not the fact. Chat and summaries are not authorities.
3. **Correctness, readiness and coordination are separate.** A check
   evaluates files; a verdict (§3) says whether a named unit can proceed; the
   executive coordinates units. None stands in for another.
4. **Every check has a caller.** A script nothing runs is not enforcement:
   §12 names a caller for every surface.
5. **Repair the shared cause.** Trace every caller, reuse what exists, make
   the smallest adequate change, add no dependency.
6. **Protect work, not ceremony.** Keep the invariants `CLAUDE.md` lists,
   input validation, data-loss prevention and the developer's authorization;
   drop bookkeeping that protects nothing.
7. **Prove both the refusal and the sanctioned path.** A hook (the Stop gate,
   §7) or a command that blocks the legal repair, or a check that passes with
   its input absent, is defective. A refusal names the route that works.

## 3. Readiness verdicts

Every unit's final message is the readiness block: its verdicts are owned by
`.claude/skills/settle/references/verdicts.md` and its shape by
`.claude/skills/settle/references/readiness-report.md`. A child's own report
may name `NEEDS INPUT` for `PARENT REQUIRED`; `taco spawn` cites the report the
unit's repo holds and the verdicts it lists.

## 4. Layout and file categories

`taco init` installs every harness-owned file and replaces it when it differs,
naming each committed edit it replaces in a WARN; it never overwrites a
project-owned one that exists. `taco update` upgrades an install to a new
payload: it replaces each harness file and the block's inner lines the user
left alone, merges each they changed three-way against the installed version
(`git merge-file`), leaves each conflict in place for the update session
(§9), and lists those paths as `pending` in the manifest until `taco update
--done`. Outside the project it
writes only with `--edit-user`: the user-level `autoMode.environment` lines
(the Delegated-authority line and the run lines, which Claude Code reads from
no repo) appended to `${CLAUDE_CONFIG_DIR:-~/.claude}/settings.json`, of the
account a new session starts on, nothing
replaced, through a temporary file and a rename that keep its mode and a
symlink; a file that does not parse is refused before any write. Before its
`OK init` line, every install prints the risk line, the trust step, the
`CLAUDE_CONFIG_DIR` export where the user set it, and the settings audit: `taco
check`'s project rows, then the user and machine rows, each with the line to
paste and none with a value of the user's files. Findings never change its
exit. Before any of it, `taco init` requires `herdr` on PATH, a `herdr
status --json` that parses, a client at least 0.9.1 and, inside herdr
(`HERDR_ENV=1`), a server on the client's version; `taco spawn` shares the
rule (`check-install` installs below it, so the board needs no herdr). With
`--parent <dir>` it also makes or reruns `<dir>` as the repo's sibling
parent: the parent full with the corpus, its `children` entry for the repo,
its Children, Installs and Sync lines (written above a new `CLAUDE.md`'s
marker, else printed), and the repo, full or lean, with a string `corpus`
naming the parent; both are prepared, and every refusal made, before either
is written.

| Path | Holds | Owner | Writer |
|---|---|---|---|
| `CLAUDE.md` between `<!-- harness:begin` and `<!-- harness:end -->` | the harness block: ladder, rules, start, verify | harness | `taco init`; `taco update` |
| `CLAUDE.md` outside the markers | CORE PROJECT STATUS, Look up, Decisions, Invariants, Deploy | project | the developer, or a unit the doc names |
| `.claude/project.json` | each key, its reader (`taco check` checks every shape): `prefix` (herdr names, unique among live projects; the executive, architect, `taco spawn`); `taco` (the pinned CLI version; `taco` dispatch); `stages` (`taco verify`, §6); `corpus` (object: `taco verify`'s corpus stage, §6; string: the corpus link); `sessions` (`taco session`, §9); `no_progress_hours` (`taco wait`'s STALL); `long_unit` (`{"ctx": <tokens>, "hours": <h>}`, LONG's lines, absent 200000 and 3, 0 off; `taco wait`); `new_unit_default` (bool, absent true: the new-unit default in the act texts of LONG, VERDICT and IDLE; `taco wait`); `refresh_units` (the cleared units that bring a review and refresh, absent 20, 0 off; `taco record`, `taco wait`, `taco status`); `refresh_context` (the executive's context in tokens that brings one, absent 400000, 0 off; `taco wait`); `children` (`taco spawn`'s grant); `child_harness` (each child on its own harness: `entry`, `kickoff_dir` and `board`, the command run at its root that boards it; `taco spawn`, `taco verify --root`, `taco exit`, the Stop gate, `taco commit`); `build_order` (`taco next --run`, `taco wait`, `taco start-loop`; `ends.md` §4, `loops.md`, §15); `reviewers` (`/implement` §6). All but `prefix`, `stages` and `sessions` are optional | project | `taco init` when absent, and to add a missing `sessions` or `taco`; then the project |
| `.claude/settings.json` | permissions (allow, any secret denies), hook bindings, `plansDirectory` (`work/scratch/plans`), memory/MCP/plugin flags | both: the harness keys and entries, plus each entry the project added (a hook entry kept after the payload's under its event) | `taco init` merges; the project adds entries |
| `.claude/harness-manifest.json` | the harness files, the `settings.json` allow, deny and hook entries and the `defaultMode` (when the payload had one; the payload has none) the last install wrote, each file's installed payload blob (`hashes`), and the update's `pending` paths | harness, generated | `taco init`; `taco update` |
| `.claude/customizations.md` | the user's log of their harness edits: one entry per file or `CLAUDE.md` block, what changed and why; `taco update`'s session merges by it | project, optional | the session that edits a harness file (`.claude/rules/harness.md`); never `taco init` or `taco update` |
| `.claude/output-styles/` | the `architect` and `executive` stances | harness | `taco init` |
| `.claude/skills/` | procedures; depth in each skill's `references/` | harness, plus any skill the project adds | `taco init`; the project |
| `.claude/agents/` | the read-only reviewers | harness, plus any agent the project adds | `taco init`; the project |
| `.claude/rules/` | judgement and constraints, one activation each | harness | `taco init` |
| `.claude/scripts/` | any script the project adds (the payload ships none: the board and checks are `taco verify` and `taco check`) | project | the project |
| `.claude/harness-spec.md` | this document | harness | `taco init` |
| `work/ledger.md`, `work/plans/<name>-implementation.md`, the optional build order | durable work records (§5) | project | the executive and architect |
| a doc's records file, `<doc base>.records.jsonl` beside it | one line per recorded unit (§5) | project | `taco record` alone |
| `work/scratch/` | run state (§5) | gitignored | its listed writer |
| the files `settings.json` denies to Read | secret values | gitignored; Claude Code's own deny refuses the file tools (§7) | the developer |
| `.claude/settings.local.json` | per-machine settings | gitignored: `taco init` writes its `.gitignore` line, whether or not the file exists yet, where nothing else ignores it (the client's global excludes, where it wrote them) | the client |
| `CLAUDE.local.md` | — | must not exist | — |
| `.mcp.json` | the project's own MCP servers (§9 says when one loads) | the project | the project |

Generated files are repaired through their generator, never by hand; the
board's checks find a hand edit (the spec lock by `taco corpus --check`). Work records live in `work/`, not
`.claude/`, because the client raises an extra approval for each `.claude/`
edit.

## 5. Durable work and resumption

- `work/ledger.md` is the live worklist: one paragraph per task in flight,
  open items and carry-forwards, corrected in place. A dated narrative is
  deleted once its live state is recorded.
- `work/plans/<name>-implementation.md` is a run's doc: intent, steps,
  registers and the append-only step log, which is the executive's context
  store: its judged calls and one short done line per unit.
- Beside each doc, its records file (the doc's path with
  `-implementation.md`, else `.md`, cut, then `.records.jsonl`; tracked,
  written by `taco record` alone): one JSON line per record holding the
  unit, its commits, board run, evidence, its findings with their route and
  the readiness YAML whole. `taco log <unit>` and `taco findings [<unit>]`
  print it; no session parses the doc for what a unit proved.
- The build order (`.claude/project.json` `build_order`, absent
  is none; the roadmap and versioned build orders, §15), optional and never installed, holds one row per run
  for a project that chains runs, its Runs table read by header name (`ends.md` §4).
- A spec change is recorded by the Decisions route `CLAUDE.md` names.
- `work/scratch/` holds only what no record can, each file with one writer and
  an end. `taco` writes `work/scratch/executive.md`, its private state (a
  header naming the executive, `doc=` and `base=`, one line per live unit,
  an open review's architect included, with its log cursor, one `loop` line per live loop), which no session
  reads or edits: `taco spawn`, `exit`, `record` and `wait` write it, and
  `taco status` prints it. Beside it, each a unit's until its clear:
  `kickoff-<unit>.md`, `baseline-<unit>.txt` and `yaml-<unit>.md` (removed
  once recorded; the records file keeps the YAML); a
  replaced executive's or review architect's `last-<name>.txt`; an open
  review's `event-review.md`; plan-mode plan files in
  `plans/` (the payload's and `taco spawn`'s `plansDirectory`); a loop's `asks/` and
  `sendback-<run>.md`. Then the board's `verify.log`, `verify-fast.log`, a red run's
  `verify-<run id>.log` and `verify.lock`, the
  Stop gate's `stop-gate-cache.log`, `stop-gate.log`, one
  `.stop-base-<session_id>` and one `.end-check-<session_id>` per session,
  and `.stop-reason`.

Chat is not the handoff: unfinished work goes into the ledger, the doc or a
commit. The resume recipes are owned by `/implement` §8 for a unit and by the
executive skill §4 (`taco status`) for the executive. Correctness never
depends on a compaction event being delivered.

## 6. The board

`taco verify` is the one definition of done. Stages, in order:

- `corpus` — `taco corpus --check`, only where the corpus module is
  declared (`.claude/project.json` has a `corpus` object); a string `corpus` (a rendered child's path to its parent, read by `taco describe`, below) or none, no row;
- `harness` — `taco check` (§10);
- the project's stages, each a `{name, run}` of `.claude/project.json`
  `stages`, run as `bash -c "<run>"` at the root: exit 0 is OK, or SKIP when
  its output has a `<name> SKIP <why>` line; non-zero is FAIL, and after the
  first project-stage FAIL the rest report NOTRUN naming it. An unreadable or
  ill-typed `project.json` is one `stages` FAIL row and no project stage runs.
  A stage that resolves a root-relative path to something outside the tree
  resolves it against `${HARNESS_SOURCE_ROOT:-<its root>}`: a caller that boards a
  copy of the tree sets it to the source checkout's root, and on a real
  checkout it is unset.

Statuses are OK, FAIL, SKIP and NOTRUN; SKIP is never OK. Exits: 0 green, 1
red, 2 usage, 3 a SKIP and no FAIL (not green), 75 another run holds the lock
or every machine board slot. `harness` always runs, and
`corpus` with the module, whatever the other's result. `--fast` runs those
and the project stages marked `"fast": true`, so a project's own corpus check
gates the Stop. One run at a time under
`work/scratch/verify.lock`; the log is `work/scratch/verify.log` (`verify-fast.log`
under `--fast`), which the next such run truncates, and a red run also keeps
`work/scratch/verify-<run id>.log`, which its FAIL line names; a caller's
verdict is its own stdout. The names
`corpus`, `harness` and `stages` are reserved.

Callers: the Stop gate (`--fast`, §8), every unit at its end (full, on its
final tree; `taco exit` finds that run by `HEAD`'s tree), and the
`verifier` (`--fast` only: no reviewer runs the full board).
Reviewers run only at review points, once (`/implement` §6; the `(review point)` mark, or `(review point; <a note>)`, implementation-doc element 7). Not on the board,
and run by no install or sync: the negative suite of the hooks and checks,
which is `go test ./...` in the taco repo
(https://github.com/InternetComputerOG/taco).

`.claude/skills/implement/references/stage-failures.md` says whose a red
stage is.

**The corpus module** (`taco init --corpus`, present only when installed): the
record-decision and annotate-doc skills; the spec-reviewer agent; the
docs-authoring rule; and seeds for the corpus under docs/. Its tools are
`taco corpus` (writes the lock; `--check` runs the lock, citations and
gates and writes nothing) and `taco describe`. `taco verify` runs the
`corpus` stage wherever `.claude/project.json` has a `corpus` object, whose
`taco corpus --check` finds a hand edit of the spec lock. The core
cites no module path, so routes into the module reach a session only through
`CLAUDE.md`'s Look up and Decisions lines and the module's own skills.
`taco init` installs the module with `--corpus` and refreshes it only where
the manifest lists its record-decision skill; any other
corpus, even at the module's paths, is the project's own and is never
installed over. A project's own corpus plugs in by declaration in
project-owned files: its checks as project stages marked `"fast": true`, and its skills, agents and scripts beside
the harness's (§10 skips what the manifest does not list).

**The corpus link**: where `.claude/project.json`'s `corpus` is a string (a
child's path to its parent's corpus), `taco describe` reads the corpus at that
path, relative to the root; `taco init` installs nothing for it. A describe.sh
an older install's manifest lists is removed by the manifest.

**The lean profile** (`taco init --profile lean`): for a child a parent renders
from its own template, which the parent installs on each child it creates or
refreshes. It merges `settings.json` and writes
`.gitignore`; no skills, styles, rules, agents, ledger
or `CLAUDE.md` block, and no corpus module. The manifest records
`"profile": "lean"`, so a rerun keeps it; there `taco check` requires
no marker pair and no `sessions` (the rest of §10 runs), so the board is
`taco verify` alone and green on its own.

## 7. Hooks and the binding matrix

Every hook is `taco hook <name>` and reads stdin once. The payload binds
four: `stop-gate` on Stop, `baseline` on SessionStart, `permit` and `log`; TACO
refuses no shell command and no file write on its own account, so Claude
Code's permissions and its auto-mode classifier are the only per-call
boundary. The retired `guard-shell` and `guard-writes` stay as names that
print nothing and exit 0, so a project not yet updated is never blocked;
`taco check` fails a binding to either, and `taco update` removes it.
`stop-gate` always prints one object and exits 0. `permit` is
bound sync on PermissionRequest, timeout 5, beside its `log`, ending
`|| exit 0` (exit 2 there denies): it prints the allow object or nothing,
never a deny, so a malformed payload, an error, a crash or a timeout leaves
the dialog. `settings.json`
binds each as `taco hook <name>`; a project's own PreToolUse hook ends
`|| exit 2`, so a missing or crashed hook blocks. `taco hook log` is bound async, with no
matcher, to each event something reads (the wait, the exit, the token count,
compare.py, or a main-session event the wait takes as the session acting;
SubagentStart because the exit's review check takes a verifier's restart as
voiding its earlier stop):
SessionStart, UserPromptSubmit, UserPromptExpansion, PreToolUse,
PermissionRequest, PermissionDenied, PostToolUse, PostToolUseFailure,
PostToolBatch (a subagent's only: the main session's writes no record),
Notification, SubagentStart, SubagentStop, Stop, StopFailure, ConfigChange, PreCompact,
PostCompact, PostModelSwitch and SessionEnd, whose entry
adds `"timeout": 10` to raise SessionEnd's shared 1.5 s budget. It prints
nothing and cannot block, so it has no `|| exit` suffix. Unbound because
nothing reads them, though `taco check` still accepts a binding: Setup,
InstructionsLoaded, MessageDisplay, TaskCreated, TaskCompleted,
TeammateIdle, CwdChanged, DirectoryAdded, WorktreeRemove, PreModelSwitch,
Elicitation and ElicitationResult. Unbound and refused:
WorktreeCreate, because a bound command hook replaces Claude Code's own
worktree creation and a `log` that prints no path would fail it; FileChanged,
because it fires only for filenames its matcher names, and PostToolUse
already shows edits. `taco check` accepts exactly this set.

| Hook | Event · matcher | Refuses | Sanctioned route its deny names |
|---|---|---|---|
| `stop-gate` | Stop; SessionStart as `baseline` (sync, `\|\| exit 0`, prints nothing) | a red stop (§8); `baseline` refuses nothing, it records the session's first tree | the finding, the Decisions route, or `taco stop` |
| `permit` | PermissionRequest (sync, `\|\| exit 0`, timeout 5, no matcher) | nothing: it allows a unit session's dialog (its sid on an inventory line under a `doc=` header) only for an edit tool's path its block's `Writes:` names, a Read, Glob or Grep inside the unit's repos that is no secret, and the command on `CLAUDE.md`'s `Deploy:` line; everything else (ExitPlanMode, every other Bash, an unread block, a session that is not a unit's, any error) stays a dialog for the executive (units.md §1). It writes no allow rule, and its record's `decision` (`allow` or `pass`) tells the wait a decided request from an open one | the dialog |
| `log` | every bound event above, async, no matcher | nothing; it writes one record per event | — |

A project binds its own hook in the same form, on these events; `taco init`
keeps its entry after the payload's, and `taco check` checks the binding
but not the file, which the manifest does not list.

A secret file is opt-in and Claude Code's own: a project's `Read(<file>)`
deny in `settings.json` refuses the file tools, the payload denies none, and
`taco check` fails a denied file the repo does not ignore.

Project hooks take effect mid-session. A hook edit gates the editing
session's own next tool call. Each hook's cases in taco's `go test` pipe a
forbidden and a sanctioned payload through it and assert both decisions and
the named route.

## 8. The Stop gate

`taco hook stop-gate` runs `taco verify --fast` and blocks a red stop with the first
finding.

- **Passes without the board.** A plan-mode turn (`permission_mode` `plan`),
  a stop the gate already continued (`stop_hook_active`), and a session that
  changed nothing: `taco hook baseline`, bound sync on SessionStart, writes the
  fingerprint once per session to `work/scratch/.stop-base-<session_id>`
  before its first tool runs, and a Stop whose fingerprint still equals it
  passes and logs it, writing no record. Any tool's change moves the
  fingerprint, a Bash edit or commit included. No baseline (a session whose
  SessionStart predates the binding, a session id that is not a plain name) is gated, never passed.
  A session that edits and reverts passes: the tree is as it found it.
- **Live-unit skip.** While the inventory `work/scratch/executive.md` holds a
  unit line whose `<repo>` is this root's basename, with another session id,
  started under three hours ago, it logs a skip and passes without writing a
  verdict: a skip is never green. A parallel unit's line names its own
  worktree's basename, never this root's, so it skips nothing here, and its
  worktree holds no inventory, so its own gate always gates (§16).
- **Fingerprint.** HEAD, `git diff HEAD`, untracked files outside
  `work/scratch/`, and the taco rev. Only a green record on an identical
  fingerprint skips the board; a red record is kept only to count follow-ups
  on the same finding, never to pass. A board another run holds (exit 75)
  passes, logs `skip: locked` and writes no record.
- **Declared stops.** `taco stop` takes `needs-human` and
  `unresolved-context` only. The declaration is bound to the fingerprint it
  was made on, consumed once, and logged to `work/scratch/stop-gate.log`.
- **The end check.** For a session whose id is a unit line's under a header
  naming `doc=`, a stop whose last message is a GREEN readiness YAML runs
  `taco exit`'s checks on this checkout (no fetch, no board of its own: a
  missing green full run is a FAIL naming `taco commit`), and a FAIL blocks
  the stop with its lines. Its follow-ups count in
  `work/scratch/.end-check-<session_id>`, apart from the board's, under the
  same bound. A unit in a child or a worktree is left to `taco wait`'s exit.
- **A review and refresh.** It passes the review architect's stop (its `taco
  commit` boards the doc; a stop before its hand-off is `taco wait`'s to
  report), and blocks, once, the old executive's while the review or the new
  executive's start is open with no `taco wait` live.
- **Bound.** Past three follow-ups on the same finding in one session, the
  gate stops blocking and hands the finding back as a system message.

Stop fires on every turn end, a question or a plan turn included; the
baseline and the green cache are what keep that cheap. Since a continued
stop passes, the bound counts turns: each turn's first red stop blocks once.

## 9. The one client

Claude Code is the only client. Skills, reviewers, rules and output styles are
read natively from `.claude/`; there is no renderer, receipt or second
attachment.

- `settings.json` turns memory and project MCP servers off and enables no
  plugin. A spawned session has no MCP server and no plugin but those its
  work declares, and its subagents have the same. What can be declared is
  what the developer installed in Claude Code, on the account a new session
  starts on (`taco tools` lists it, with the name to use); TACO keeps no list and no config is edited. A unit loads
  the union of the servers whose tools the project's agents (`tools:`) and
  skills (`allowed-tools:`) name, and its block's `Tools:` line; an architect
  the first alone; the executive, the onboarding and the update none. A
  `.mcp.json` server runs commands from the repo, so it loads only where
  declared and once the developer approved it in Claude Code
  (`enableAllProjectMcpServers` stays false). One that is not installed,
  logged in or approved stops and asks nothing: the spawn's OK line and the
  kickoff name it, and `taco kickoff --check` WARNs. One found missing in
  mid-run is added by the executive (`units.md` §3).
- Model ids live only in `.claude/project.json` `sessions`, one entry per
  role: `executive`, `architect`, and the unit tiers `smartest`, `smarter`,
  `common` and `quick` (a doc's `Tier:`), and the optional unit tier
  `deploy` for a unit that runs the Deploy line, in mode `auto` as the other
  unit tiers (an install whose Deploy line is `none` needs none; `taco session deploy` errors when it is absent). `taco session <role>`
  prints that role's `--model <m> --effort <e> --permission-mode <mode>`,
  with no `--autocompact` for the executive (its model's own window, past
  `refresh_context`, so the review and refresh comes before a compaction) and `--settings '{"outputStyle":"Concise"}'` for a
  unit tier, and `--autocompact <n>` for a unit tier whose entry sets
  `"window": <n>` (whole tokens, at least 100000, Claude Code's least; `taco check` refuses it on the
  executive and architect). A unit tier gets no window unless its entry sets
  one: an experiment, measured at ship. The `CLAUDE.md` Start
  line and every `taco spawn` take that line.
- A unit tier may run headless (`"headless": true`; absent true on `common` and `quick` in mode
  `auto` (ship D.1), false elsewhere; `taco
  check` refuses it on mode `plan`, which has no `ExitPlanMode` in print
  mode, and on the executive and architect). `taco spawn` then types
  `claude -p --output-format stream-json --verbose …  | tee -a
  work/scratch/stream-<unit>.jsonl` into the unit's new tab by `herdr pane
  run`, with the same flags, and writes the send-back beside it
  (`stream-<unit>.sh`: the same flags with `--resume <sid>`, its prompt read
  from `prompt-<unit>.md`). The hooks fire as in an interactive session.
  `taco wait` reads such a unit from its taco log and that stream, never from
  herdr's `agent_status` (`unknown` while `claude -p` runs): a turn's end is
  its `Stop`, told once the run's `SessionEnd` follows (a live background
  task keeps the process, and the wait, waiting); its act prompts by the
  send-back in its pane (`units.md` §5); a request the client denied, named
  in a `result` line's `permission_denials` after a logged
  `PermissionRequest`, is `DENIED`, never `DIALOG`. herdr names no agent of
  it, so the one lookup by name (`agentGet`) answers from its pane and log:
  idle once its process has ended, gone with its pane.
- The coordination is `taco`'s: `taco wait`, held in the executive's
  background, spawns each unit `taco next` names (`taco spawn`, its kickoff
  rendered by `taco kickoff` as the system prompt's tail; a resume's prompt
  names the file instead), reads each unit's
  taco log, clears a plain GREEN (`taco exit --end --record`: the checks, the
  end, `taco record`'s tick, done line, records line and push; a GREEN with
  `findings:` then wakes the executive as `FINDINGS`), starts loops, and exits
  only for an event a session must judge; a unit closes by `taco commit`;
  `taco status` prints the state. Flags are each command's
  `--help`; a refusal prints its reason. A unit whose mode is plan has its plan reviewed at `PLAN`
  (`units.md` §2); an auto-mode unit is reviewed by its checks, its
  review point's reviewers and the verifier's read of each cleared block.
  The executive's mode is auto: no hand-off rests on it.
- The hand starts are `taco spawn`'s sites, each through the one launch
  path with the lean start and the user-level lines in its one `--settings`:
  `kick-off executive`, `refresh executive`, `chain architect` and
  `restart architect|executive`, which need the executive header; `refresh
  architect`, which needs it too and which `taco wait` runs itself when a
  review is due (`ends.md` §3): `<prefix>-architect-r<n>` at the architect's
  flags in mode `auto`, prompted `/architect review-and-refresh <doc> --old
  <name>`, whose review ends by `refresh executive`
  (`.claude/skills/architect/references/review-and-refresh.md`); and the
  onboarding's two, which need none and run before a first commit. `onboard
  architect` starts `<prefix>-onboard` with the architect's model, effort
  and mode, the default style and `/onboard` as its first prompt; `taco init`
  starts it itself on a full first install inside herdr, typed or run by a
  session (never a rerun, `check-install` or a lean install)
  and prints its start-or-resume command, and it refuses once
  `work/scratch/onboard.md` holds a line `done`. `first architect` starts
  `<prefix>-architect` with the architect style and no first prompt, so the
  user types `/architect <brief>`. `update architect` starts
  `<prefix>-update` the same way with `/update` as its first prompt; `taco
  update` starts it inside herdr, with a terminal on stdin and not lean,
  whenever its record has no `done` line,
  prints its start-or-resume command, and it refuses once the manifest's
  `pending` is empty and `work/scratch/update.md` holds a line `done`. A
  failed start of any of them reads its tab
  once and closes it, as no `taco wait` reads it.
- The two session modes are an output style (stance only, nothing procedural)
  plus the skill of the same name, which owns the procedure. A style is
  launched per session with `claude --settings '{"outputStyle":"<mode>"}'`,
  never with `/output-style`, which writes `.claude/settings.local.json`.
- Skills launched only by a typed prompt, never by the model's own Skill
  call (`/architect`, `/executive`, `/request-review-and-refresh`,
  `/onboard`, `/update`), carry `disable-model-invocation: true`. The typist
  is the developer or `taco spawn`'s first prompt: `/executive` at kick-off
  and refresh, `/architect` at the chain and at a review (`ends.md` §1, §3, §4), `/onboard` at
  `onboard architect`, and `/update` at `update architect`.
- Reviewers (`verifier`, and spec-reviewer with the corpus module) declare
  `model: inherit` and a `tools:` line without Edit or Write. They retrieve
  defining sources themselves and do not author the fix. A plan states no
  review or board rule of its own: its standing lines say "Reviews follow
  `/implement` §6 as installed".
- A rule has one activation: `paths:` frontmatter, or none (always-on).
- Every session writes plan files to `work/scratch/plans/` (the payload's
  `plansDirectory`; `taco spawn` also sets it where the checkout ignores it, since the
  client asks for any write that leaves the cwd through a link), and `PLAN`'s
  `plan=` names the file; the client writes transcripts to its config
  directory's `projects/` (`${CLAUDE_CONFIG_DIR:-~/.claude}`), which `taco
  wait` and `taco exit` read by the unit's session id.

## 10. Caps and validity

| Surface | Soft | Hard |
|---|---|---|
| One rule | 40 lines | 80 |
| SKILL.md body | 80 | 120; depth goes to `references/` |
| Subagent prompt body | 30 | 40 |
| Output style body | 40 | 60 |
| Always-on set (`CLAUDE.md` + rules with no `paths:`) | 200 | 240 |
| Rules | — | 7 |

Over soft is a warn, over hard a finding. `taco check`
enforces these and also checks: skill and agent frontmatter (name, description,
`disable-model-invocation`, `model: inherit`, read-only tools);
the `settings.json` flags, events, bindings and its `Bash(taco` allow;
`CLAUDE.md`'s one marker pair, in order; `.claude/project.json`'s shape (its
`sessions` included: the six roles and the optional `deploy`, each effort one `claude --effort`
takes, each mode plan or auto, never default: a unit asks the developer by `taco stop needs-human`, and `taco update` sets a default to auto); the
ignore rules (the secret files included); and that every repo path and
slash-procedure cited by `CLAUDE.md`, a skill, a reference, a rule, an agent,
a style or this file exists or is gitignored run state (in a reference
or this file a missing one warns; elsewhere it is a finding). A skill, agent or script under
`.claude/` that the install manifest does not list is the project's own: none
of these checks reads or counts it. The always-on cap counts the
whole `CLAUDE.md`, project sections included. Prefer a slightly larger
complete context to a disconnected small one: change a cap with evidence,
never by omitting a required route.

## 11. Maintenance and deletion

- **Fresh start, not an archive.** Obsolete harness material is deleted; Git
  history is the only recovery route. Never deleted: unresolved work, a
  decision id a live record cites, another session's active state, history.
- **One precondition.** A file goes only after every fact in it that an active
  owner — this spec, the project's spec, a test, a skill — still needs has
  reached that owner.
- **Removal reaches installs.** `taco init` and `taco update` record what
  they installed in `.claude/harness-manifest.json`. A rerun of `taco init`
  runs the pinned build and reinstalls that version's payload; `taco update`
  moves the pin. Each deletes each listed file the
  payload or installed module no longer has, and removes each listed
  `settings.json` allow or deny entry the payload no longer has; a
  `defaultMode` equal to the recorded one becomes the payload's (none, so it
  is dropped), and any other is the project's, kept. A file or entry not listed is never touched,
  and a run with no manifest removes nothing. A directory at a path it writes
  as a file, or a non-directory where it writes under, is refused before any
  write unless the manifest lists it as dropped.

## 12. Wiring table

Every file under `.claude/` has a producer (what installs or writes it) and a
caller (what reaches it). The producer of every harness-owned file is
`taco init`; `.claude/project.json`, the project sections of `CLAUDE.md` and the
`work/` records are the project's (§4). Acceptance is the check that fails if
the wiring breaks.

| Surface | Caller | Acceptance |
|---|---|---|
| `.claude/settings.json` | the client at session start and mid-session | `taco check` settings checks; taco's `go test` binding cases |
| `.claude/project.json` | `taco verify`, `taco check`; `taco session` (`sessions`); `taco spawn` (`children`); the executive and architect (`prefix`, and `children` for a child unit) | `taco check` project checks; taco's `go test` |
| `.claude/harness-manifest.json` | `taco init` on a rerun and `taco update`, which remove what the payload dropped and read each file's install state from `hashes`; `taco update`, which refuses while `pending` is not empty | taco's `go test` |
| `.claude/output-styles/architect.md` | `claude --settings` per `CLAUDE.md`; the executive's chain spawn (`ends.md` §4); `taco spawn refresh architect` | caps; the launch reports the style |
| `.claude/output-styles/executive.md` | `taco spawn kick-off executive` and `refresh executive` (the review architect's hand-off) | caps; the launch reports the style |
| `.claude/skills/architect/SKILL.md`, `.claude/skills/architect/references/implementation-doc.md`, `.claude/skills/architect/references/review-and-refresh.md` | the developer (`/architect`); a closing executive's chain (`ends.md` §4); `taco wait`'s `taco spawn refresh architect` (`review-and-refresh.md` at that entry only) | frontmatter and citation checks |
| `.claude/skills/executive/SKILL.md`, `.claude/skills/executive/references/units.md`, `.claude/skills/executive/references/loops.md`, `.claude/skills/executive/references/groups.md`, `.claude/skills/executive/references/ends.md` | `taco spawn kick-off executive` and `refresh executive` (`/executive`); each reference only when a `taco wait` line names it; the architect at kick-off and a loop's architect (`ends.md` §1, `loops.md` §3) | frontmatter and citation checks |
| `.claude/skills/request-review-and-refresh/SKILL.md` | the developer, typed into a running executive; it runs `taco wait --refresh` | frontmatter check |
| `.claude/skills/onboard/SKILL.md`, `.claude/skills/onboard/references/steps.md` | `taco spawn onboard architect`'s first prompt (`/onboard`), which `taco init` starts on a full first install inside herdr, and its printed start-or-resume command | frontmatter and citation checks |
| `.claude/skills/update/SKILL.md` | `taco spawn update architect`'s first prompt (`/update`), which `taco update` starts when a path is left to settle, and its printed start-or-resume command | frontmatter and citation checks |
| `.claude/skills/implement/SKILL.md`, `.claude/skills/implement/references/stage-failures.md`, `.claude/skills/implement/references/research.md` | every unit the executive spawns; `CLAUDE.md` (`research.md`: a unit that researches a dated, vendor or price fact) | every unit's readiness block |
| `.claude/skills/settle/SKILL.md`, `.claude/skills/settle/references/verdicts.md`, `.claude/skills/settle/references/readiness-report.md`, `.claude/skills/settle/references/phase-mark.md` | a `/settle` unit `taco wait` spawns (`phase-mark.md` at a phase mark only); `/implement` and `taco kickoff` for the block; `taco wait`, `taco exit`, `taco record` and the end check read the block | citation checks |
| `.claude/agents/verifier.md` | `/implement` §6, at a review point | frontmatter and read-only checks |
| `.claude/rules/harness.md` | `paths:` `.claude/**` and `CLAUDE.md` | caps |
| `.claude/harness-spec.md` | `.claude/rules/harness.md`, `CLAUDE.md`, `/architect`, the executive's references | its citations in `taco check` |

## 13. Unproven, named as such

Installed and statically checked, never exercised by a run of this payload:

- the chain to the next run and delegated sign-off by the build order
  (`ends.md` §4, architect SKILL §2 and §5);
- the review model: reviewers only at review points, once, no second pass but
  `/implement` §6's exception;
- the executive's resume by `taco status`, `taco wait`'s usage-limit hold on
  a real limit, and the `deploy` tier;
- **scratch runs only:** `taco wait` driving a doc's
  units, a loop's events and start; not yet on a real run: a parallel
  group's members under `taco wait`, a loop's own units cleared on
  `run/<run>`, `/executive conduct` with the ledger as its doc, and the
  phase mark's `/settle` pass;
- **the review and refresh**, against herdr's stub only: the phase mark's and
  the developer's triggers, a usage limit's hold, and a refresh in a loop's
  checkout or beside loops; scratch runs only: the count, the judgement, the
  hand-off, the restart and the fresh executive with no review;
- **fixture only:** the Stop gate's three-follow-up bound.

A missing observation is a named gap, never a pass. The first real run of one
of these either removes it from this list in its own commit or records what
broke.

## 15. Parallel loops

Up to three runs of the build order may run at once, each in its own
worktrees on its own branch, handing its work over as pull requests that the
conductor merges. This section owns the terms, who writes which record, the
names, the scope and the layout; the procedure is
`.claude/skills/executive/references/loops.md`.

**Terms.**

- The **conductor** is the executive in the main working tree, on `main`
  (`/executive conduct`, or a run's executive). It runs no unit of a run beside its loops: it starts them, merges
  their pull requests, syncs, answers their asks, and tears them down. A
  child unit on `main` and its sync, answering a loop's ask, are conductor
  units like a merge.
- An **ask** is a loop's request for a child change, a file in its own
  checkout's `work/scratch/asks/` (`loops.md` §3); `taco wait` reports
  it once as `ASK`, and the loop keeps working on what it does not block.
- A **loop** is one run driven by its own architect and executive in its
  **run directory** `<base>/<prefix>-<run>/`. `<base>` is the conductor's
  checkout's K-th parent directory, K being the most leading `../` steps of
  the named children's entries (at least 1, so `<base>` is the directory
  holding the checkout when every child is `../<dir>`). It holds one linked
  worktree per repo the run needs, each on branch `run/<run>` at its path
  from `<base>`: `<repo>` and `<dir>` for `../<dir>` children,
  `<this ws>/<repo>` and `<ws>/<target>` for a `../../<ws>/<target>` child. So a relative `children` path in
  `.claude/project.json` resolves to the loop's own child worktree and never
  to the conductor's child checkout, which every loop would share. A loop's child entry is `../` steps then plain names, outside
  the checkout and not nesting another's; an absolute one is refused, since
  it would name the conductor's checkout. `taco start-loop --paths` prints the
  layout, and `taco wait` and the teardown read it there.
- A **coordinated child** is a `children` entry. Every session started in a
  repo is granted each of its children that exists, resolved from its own
  checkout, by `--settings` `permissions.additionalDirectories`, never
  `--add-dir`, which would load the child's skills beside this harness's
  (`taco spawn`). A child whose installed harness is this one's runs native
  child units, and so does one with a `child_harness` entry, on its own
  harness's entry and kickoff dir. **One root per unit:** a block's
  `Session:` directory (this checkout or a `children` root; else the child
  its `Writes:` lies wholly in, else this checkout) is where its session
  runs, its `Writes:` and backticked paths resolve, and its board, Stop
  gate, exit, taco log, plans and scratch place (`work/scratch/` there)
  are read; `taco next` prints a child root as `cwd=`, and nobody types
  `--root` for it. A child on its own harness is boarded by its
  `child_harness.<n>.board`, run at its root (`taco verify --root
  <child>`, and in process by exit, the gate and `taco commit`), logged in
  its own `work/scratch/verify.log`, which spawn, `taco init` and `taco
  update` keep ignored by the clone's own `info/exclude`; its session gets
  the payload's log bindings and Stop gate in its `--settings` file
  (`taco init` and `taco update` also merge the log bindings into its
  `.claude/settings.local.json`, for a session started by hand), and
  every taco command run there, having no `project.json`, runs the build
  its coordinating project pins. Its own files and hooks stay as they
  are, and its kickoff names the readiness YAML's seven keys. A unit
  writing two repos runs at the one its board runs in; it commits the
  other by `env -C <repo> taco commit`, its subject `<that repo's children
  name> <unit>: …`, or, where nothing boards that repo (a repo this harness
  is being installed into), by `git -C`, which `taco commit` names as it
  refuses. `taco exit --root <R>` is kept only for a repo no unit runs
  in.
- A child sits **beside** the parent, or **outside** it with an in-tree
  symlink at its `children` path, never resolving below the root: a
  session's memory walk climbs every ancestor of its resolved cwd, so a
  nested child loads the parent's `CLAUDE.md`. `taco check` refuses one
  below. `taco spawn` refuses a child unit's kickoff naming a
  backticked relative path that exists in the parent but not in the child.
- A session knows which it is in from `git status -sb` at load: `run/<run>`
  is a loop's checkout.
- It is a worktree, not a clone, because every hook, the board and the Stop
  gate act on the working tree a session started in, and Git refuses to
  check `main` out twice.

**Who writes what.** One writer per shared record; a row both sides edited
would be a conflict in a table the chain reads.

| Record | On `main` | In a loop's checkout |
|---|---|---|
| `work/ledger.md` | the conductor and its units | never edited: a loop's "ledger" is its doc's Status line and step log |
| build-order rows and change log | the conductor | never edited |
| the build order: a note under a later brief | any unit, appended | any unit, appended |
| a run's doc | that run's executive and units | its own doc only |
| a decisions record that only appends | any unit | any unit; merged both sides, `main`'s first |
| `CLAUDE.md`, `.claude/**` | a harness unit | a harness unit; on merge `main`'s side wins in a parent, and the sync reinstalls |
| a child's files | the conductor's child units, or for a child whose harness is not this one's and has no `child_harness` entry its parent units by `git -C` | that loop's child units only, or its parent units for such a child; they reach the child's `main` by the child's pull request, merged first |
| `main` on `origin`, in any repo | units and the conductor | never: only its own `run/<run>` |

A loop deploys its own work from `run/<run>` as its doc's done needs, by the
Deploy line of the repo it changes (`loops.md` §3); the conductor
redeploys from `main` after the merge only where another live loop deployed
the same target.

**The build order, for loops** (its path by `build_order`, its `## Runs`
table by header name, `run` and `status` required: `ends.md` §4).
The pattern, never installed: work/roadmap.md lists the project's
versions and names each version's build order, one file per version,
`work/v<version>-build-order.md`; project.json `build_order` names the
current version's. A closed version's file stays as its record, and moving
to the next version is one edit of `build_order`. No `build_order` means no
build order: the chain (`ends.md` §4) starts nothing and `taco start-loop` refuses, naming the key;
there is no default path, so a closed build order never looks live.

- Its **"Parallel runs" paragraph** states the start rule: a `planned` row
  may start when every run its *after* cell names is `closed` (`ends.md`
  §4), and as a loop unless its brief's Entry line carries a `serial` mark; the `## Runs` rows' order
  is their priority, the first startable row starting first; the rows, the
  change log and the ledger are the conductor's (the table above).
- A **brief** is the paragraph under the heading its row's *brief* cell
  names, with an optional line `**Entry:** …`: a `serial` mark keeps the run off
  the loops, and a brief that asks for `go:` starts only once this line
  carries `go: <date>`.
- The **change log** (`## Change log`) holds one line per row change,
  `<date> · <who> · <change> · <why>`, newest last.

**Names and scope.**

- Every herdr name in a loop carries `<prefix>-<run>-` where the
  conductor's carries `<prefix>-`: `<prefix>-<run>-architect`,
  `<prefix>-<run>-executive-r<n>`,
  `<prefix>-<run>-architect-r<n>` (a review's), `<prefix>-<run>-<unit>`; the workspace
  label is `<prefix>-<run>`. A run id is at most 8 characters of `[a-z0-9]`,
  so every name fits herdr's 32. The run is read from the branch, so one
  tracked `.claude/project.json` serves every checkout.
- The inventory's `<repo>` is the checkout's own basename.
- The reconcile scope stays own workspace and own prefix. A loop's sessions
  live in its own workspace, so the conductor's scope excludes them, with
  seven exceptions that are the conductor's alone: the start, a send-back
  prompt, a restart, the teardown, at a coordinated child's merge,
  ending that child's idle session by name and pane (`taco end
  --child <key>`, which refuses one not idle or whose cwd is not the
  child's root), when an ask is answered, one prompt to the loop's
  executive naming the child sha, and, when `main` changes a live loop's
  brief, one prompt to that loop's executive naming the `main` sha and the
  note, which the loop merges in at its next unit boundary
  (`loops.md` §1). The conductor finds a loop by its
  `loop` line in `taco`'s state file and its current session in the header of that
  checkout's own inventory, read by absolute path and never written.
- Every `herdr worktree` and `herdr workspace` call names its workspace: an
  unqualified one answers for the focused workspace, not the caller's.

**Where it is enforced.** By procedure: the one-writer table (a conflict at
the merge shows a breach), the cap of three, the merge order (child, parent,
sync) and the reconcile scope. By boundary: the Stop gate per checkout and
the board's lock per checkout (no stage here shares a port or server across
checkouts); and a relative `children` entry, which resolves from a loop's
checkout to the loop's own child worktree and never to the conductor's
(proved by taco's `go test` for `../<dir>` and `../../<ws>/<repo>`;
`taco start-loop` refuses an absolute entry). By command: `taco
start-loop`, `taco wait` and `taco teardown`, each of which
prints a refusal's reason.

## 16. Parallel units in one repo

Up to six units of one loop may be live at once, counting every repo. Units
of different repos run beside each other in those repos' checkouts
(`taco wait` spawns them); units of one repo run at once only as a parallel group,
each in a worktree of its own. This section owns the terms, the layout and
where each line is enforced; when a group pays, and the procedure, are
`.claude/skills/executive/references/groups.md`. Six is the
developer's number and a capacity, never a target.

**Terms.**

- A **parallel group** is a set of units of one repo that the doc's
  dependency map marks `Parallel:` and that passes groups.md §1's rules
  again at its spawn. A **member** is one of them.
- A member's **worktree** is a linked worktree of the repo's checkout (this
  one, a loop's, or a child's), at `<the checkout's parent
  directory>/<its basename>--<slug>`, on branch `unit/<the checkout's
  branch, "/" as "-">/<slug>`, cut from the checkout's HEAD; `<slug>` is the
  unit id lowercased, its dots dashes. It is a sibling of the checkout, so
  every relative `children` path reads there as it does in the checkout,
  and no `CLAUDE.md` above it loads a second time, as
  one would for a worktree nested in the checkout. The branch carries the
  checkout's branch because one repo's worktrees share their refs.
- A **landing** is the fast-forward of the checkout's branch to a member's
  branch, and its push. A member behind the checkout's branch merges it in
  and boards the merged tree first (`groups.md` §3), so members land one at
  a time and the branch only ever holds a tree some member boarded.

**Who writes what.** A member commits only on its own branch, pushes
nothing and ticks nothing; the executive ticks from its YAML after the
landing, as for a child unit. The doc, the ledger and the inventory stay
the executive's, in the checkout. A member's kickoff stays in the
checkout's scratch, where the executive may write it, and reaches the
member in its system prompt, on a resume by its path in the prompt.

**Where it is enforced.** By command: `taco spawn --worktree` cuts the
worktree and `taco exit --worktree` lands and removes it; each prints a
refusal's reason. By boundary,
unchanged: the Stop gate and the board's lock are per working tree (§8),
and a member's worktree holds no inventory, so its gate always gates. By
procedure: groups.md §1's rules, the landing order, and the record after
each landing.
