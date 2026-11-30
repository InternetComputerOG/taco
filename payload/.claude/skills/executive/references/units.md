# Units — dialogs, plans, verdicts, restarts

Opened when `taco wait` names a unit. `herdr --skill` is the syntax
authority. A unit's herdr name is `<prefix>-<unit>`, the unit id lowercased
with its dots as dashes (`P.1` → `<prefix>-p-1`); `taco status` prints its pane.
Every `herdr agent prompt` text is one double-quoted argument with no
backtick or dollar sign: the shell substitutes both, and a phrase is lost.
After any key or prompt, run `taco wait` again: its cursor reads the unit's
next turn.

## 1. A dialog (`DIALOG`) — read first, key in the same turn

`herdr agent read <name> --source visible --lines 60`, then:

- A `Yes, and don't ask again` row, or `Do you want to` with a tool preview
  → a permission prompt. Read the whole command. Inside `Writes:`, a fix the
  unit needs where it lies, or read-only → the `Yes` row. Never the "don't
  ask again" row: it writes a persistent allow rule. The project's deploy
  command (`CLAUDE.md`'s Deploy line), or a spend within the doc's cap → the
  `Yes` row: routine work, never a developer's. Outside scope, or `--force`,
  `rm` of a tracked path, a spend over the cap, a call the doc does not
  allow, a credential → the No row, then `agent prompt` the alternative.
- An edit-approval prompt and a `.claude/`-folder edit prompt are separate
  dialog classes, each cleared by its own option 2 (overturned by one row
  clearing both).
- `overloaded` / `API Error` → press nothing; the unit retries.
- Nothing matched → press nothing; the next wait reports it again if it
  stands (a subagent's, 15 minutes on); twice → escalate with the screen text.

## 2. Plan review (`PLAN`)

Only a unit whose tier's mode is plan has a plan. Read `plan=`'s file. Over
400 lines: headings, `Writes:`, `Done:`, the last 60 lines, two spot checks
of `Do:` items. Check: `Writes:` within the block's plus what `Done:`
implies; every `Do:` item present, in order; the `Done:` line quoted
unchanged; nothing from another step; a redeploy the step does not name is
approved when the plan says which fix needs it, a spend over the doc's cap
never; the commit named and pushed; no new gate or ceremony. A filename match
is not a value; read the line.

- Approve: press the number of the row whose label starts `Yes, and use auto
  mode` or `Yes, auto-accept edits`; never a row with `bypass` or `clear
  context`.
- Redirect: the row digit of `No, keep planning`, then `send-keys enter` if
  the dialog stays, then `agent prompt <name> "<what to change, citing the
  step line>"`.
- A write-list technicality (a file `Done:` implies): approve.
- Three redirects on one unit is a stall: `taco wait` counts them in the
  unit's line (the `PLAN` line's `redirects=`) and reports the plan after
  the third as `STUCK <unit> 3 plan redirects`, §4.

## 3. Verdicts and questions (`VERDICT`, `IDLE`)

The YAML is printed with the event and saved at `yaml=`. Read it once.

- **GREEN with `deferred:` or `unassessed:`**, or citing no evidence id:
  judge it. The unit's own to finish → send it back. Otherwise `taco exit <unit> --end`,
  then each item's routing line (`ends.md` §2), then `taco record <unit>
  --log "<the call>"` (`--evidence "<ids>"` when it cited none), whose commit
  carries them. The doc and the ledger are yours, never a unit's; their
  routing lines may wait for a live unit of this checkout to exit.
- **LOCAL FIX** → `agent prompt <name> "Finish them now, then the YAML."`
- **PARENT REQUIRED** (a child's `NEEDS INPUT`), or a plain-text question
  (`IDLE`) → decide from the doc, the project's spec and its Decisions route
  (`CLAUDE.md`), then `agent prompt` the answer. `IDLE` with no question → ask
  for the readiness YAML.
- **PARENT REQUIRED for an MCP server or plugin** the unit cannot do without
  → add its `taco tools` name to the block's `Tools:` line (own line, column
  0) with a step-log line, then `taco end <name> <pane>` and `taco spawn
  <unit> --resume <sid>`, both from its line (`taco status`): the same
  session with its context, never an exit or a fresh spawn. `taco record`'s
  commit carries the doc. `taco tools` says not ready → what it names is the
  developer's (a login, an install): `needs-human` for that part alone.
- **EXTERNAL BLOCK**, `blocked_on:` → triage (`ends.md` §2). A fix this run
  can make goes back to the same unit as a widening ("make it where it lies;
  list it under `resolved:`"); a true limit is that action's
  `needs-human`, and the unit finishes what does not depend on it.
- A second send-back of the same finding is a loop (`ends.md` §2): write the
  missing rule, never send a third.

Never press `enter` on an idle unit outside a dialog just read: after the
final YAML Claude Code pre-fills a suggested prompt, and `enter` submits it.

## 4. Restarts and ends

- `STUCK … plan redirects`: STUCK's act (`taco end`, then `taco spawn <unit>
  <one tier up>`), or split it by a step-log line and blocks of the doc. A
  YAML printed with a `GONE` is read as §3's.
- A unit ended apart from its exit: `taco end <name> <pane>`, `OK end <name>
  pane=<pane>`. Its line stays until it is respawned or cleared, and `taco
  record` refuses while it stands, so respawn or clear it. Once the line has
  gone, `taco wait` deletes its kickoff, a child unit's in the child's
  `work/scratch/`.
- `taco wait` spawns a unit whose `Writes:` all lie in one child in that
  child's checkout (`NEXT <u> … cwd=<child root>`), beside a live unit of
  this repo: its exit checks and subject are the child's, with no marker
  commit here, and `taco record` still ticks this doc. A unit writing both
  repos spawns here and commits the child by `env -C <child> taco commit`
  (boarded and pushed there): no exit check reads the child, so a VERDICT
  or the review point's verifier is where that child's state is judged.
  `--worktree` (`groups.md`) is a spawn by hand.
- A coordinated child's idle session (a paused run's executive in its own
  workspace) is outside your scope until that child's merge; then, from
  `main`, `taco end --child <key> <name> <pane>`, after reading its last
  screen once. A transcript is
  `${CLAUDE_CONFIG_DIR:-~/.claude}/projects/<cwd-slug>/<sid>.jsonl`.
