# Units — dialogs, plans, verdicts, restarts

Opened when `taco wait` names a unit. `herdr --skill` is the syntax
authority. A unit's herdr name is `<prefix>-<unit>`, the unit id lowercased
with its dots as dashes (`P.1` → `<prefix>-p-1`); `taco status` prints its pane.
Every `herdr agent prompt` text is one double-quoted argument with no
backtick or dollar sign: the shell substitutes both, and a phrase is lost.
After any key or prompt, run `taco wait` again: its cursor reads the unit's
next turn.

## 1. A dialog (`DIALOG`) — read first, key in the same turn

The unit's `taco hook permit` (PermissionRequest) already answers, before
you see it, the dialogs this section's rules settle by reading alone: an
edit or write to a path the block's `Writes:` names, a Read, Glob or Grep
inside the unit's repos that is no secret, and the exact command on
`CLAUDE.md`'s Deploy line, for the main session and its subagents. Its log
record says `allow` and why. What reaches you is the rest: a write outside
`Writes:` (a fix the unit needs where it lies is still yours to allow), any
other Bash, a read outside the repos, the plan approval (§2), a credential,
a session or block the hook could not read, and any hook that failed or ran
out of time: decide those here.

Each comes at once, a subagent's too, and the line under `DIALOG <unit>
<tool>` is what it asks: the command or the path. When that line settles
it, key the row without reading the pane (`herdr agent send-keys <name>
<its digit>`; a No row, then `herdr agent prompt <name> "<the
alternative>"`); otherwise, and for `DIALOG <unit>
herdr` (read from the screen alone: nothing logged names it),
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

Only a unit whose tier's mode is plan has a plan. Read `plan=`'s file: the
one the dialog's request names. `plan=<file> stale` means the dialog carries
an older text than the file (the plan's Write and ExitPlanMode went in one
batch): never approve it; redirect, asking for ExitPlanMode again, alone,
after the Write's result. `plan=-` names no file: read the plan on the
pane. Over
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

- A GREEN whose only extra is `unassessed:` asks for nothing: the wait
  clears it as a plain GREEN, and `taco record` carries the entry into the
  done line. Something there that this run must do is a finding: route it
  by `ends.md` §2 when you read the done line.
- **GREEN with `deferred:`**, or citing no evidence id:
  judge it. The unit's own to finish → send it back. Otherwise `taco exit <unit> --end`,
  then each item's routing line (`ends.md` §2), then `taco record <unit>
  --log "<the call>"` (`--evidence "<ids>"` when it cited none), whose commit
  carries them. The doc and the ledger are yours, never a unit's; their
  routing lines may wait for a live unit of this checkout to exit.
- **LOCAL FIX** → `agent prompt <name> "Finish them now, then the YAML."`
- **PARENT REQUIRED** (a child's `NEEDS INPUT`), or a plain-text question
  (`IDLE`) → decide from the doc, the project's spec and its Decisions route
  (`CLAUDE.md`), then `agent prompt` the answer. `IDLE` with no question → ask
  for the readiness YAML. A unit whose turn ended beside its own background
  task still running gives no `IDLE` until the task ends, however long it
  runs; one ended on a command Claude Code moved to the background (`IDLE
  <unit> ended its turn on <id> (<command>), …`) is told at once: ask it
  whether that command can still finish, and if not, to stop it (TaskStop)
  and go on without it; `STUCK` counts failed tool calls per agent, and three hours with no
  act is the backstop.
- **PARENT REQUIRED for an MCP server or plugin** the unit cannot do without
  → add its `taco tools` name to the block's `Tools:` line (own line, column
  0) with a step-log line, then `taco end <name> <pane>` and `taco spawn
  <unit> --resume <sid>`, both from its line (`taco status`, read before the
  end, which clears the line): the same
  session with its context, never an exit or a fresh spawn. Commit the
  `Tools:` edit and its line by your own `taco commit -m "Step log: …" <doc>`
  after `taco end` and before the `--resume` spawn: `taco record`'s commit
  carries taco's change alone. `taco tools` says not ready → what it names is the
  developer's (a login, an install): `needs-human` for that part alone.
- **EXTERNAL BLOCK**, `blocked_on:` → triage (`ends.md` §2). A fix this run
  can make goes back to the same unit as a widening ("make it where it lies;
  list it under `resolved:`"); a true limit is that action's
  `needs-human`, and the unit finishes what does not depend on it.
- **New work for a unit** (a VERDICT's or IDLE's finding past its step, a
  LONG unit's rest) is a new unit in the doc by default, unless you judge
  otherwise and say why in a step-log line. `new_unit_default: false` in
  `.claude/project.json` drops the default from the act texts.
- A second send-back of the same finding is a loop (`ends.md` §2): write the
  missing rule, never send a third.

Never press `enter` on an idle unit outside a dialog just read: after the
final YAML Claude Code pre-fills a suggested prompt, and `enter` submits it.

## 4. Restarts and ends

- `STUCK … plan redirects`: STUCK's act (`taco end`, then `taco spawn <unit>
  <one tier up>`), or split it by a step-log line and blocks of the doc. A
  YAML printed with a `GONE` is read as §3's.
- `LONG <unit> ctx=<tokens> age=<d>`: the unit crossed a `long_unit` line
  (its context, or its age since its start). A warning, never a stop: the
  call is yours, with the plan open, since a long unit was most often
  planned as one where several were due, or its scope grew. Hand the rest to
  a fresh session (prompt it to commit and write where it stands, then
  `taco end` and `taco spawn <unit>`), split the remaining work into new
  units in the doc, or let it run where a long task cannot be avoided. The
  call is a step-log line, whichever it is. `long_unit: 0` turns LONG off.
- `HELD <unit> account=<a> reset=<ts> active=<b>`: a unit held by its
  account's usage limit while another account has room. Spawns go on, on
  `<b>`. Move it there by the act it prints, `taco spawn <unit> --resume
  <sid>`, which ends the held session, keeps its line and baseline, and
  resumes it on `<b>`; left alone, it resumes at the reset (the wait's
  `OK resumed <unit>`, no event).
- A unit ended apart from its exit: `taco end <name> <pane>`, `OK end <name>
  pane=<pane>`. `taco end` clears its line, so no wait reports it `GONE`;
  `taco spawn <unit> --resume <sid>` (from its line, read before the end)
  writes it again. Once the line has
  gone, `taco wait` deletes its kickoff, a child unit's in the child's
  `work/scratch/`.
- A unit's root is its block's `Session:` directory, else the child its
  `Writes:` lies wholly in, else this checkout. `taco wait` spawns a unit
  rooted in a child in that child's checkout (`NEXT <u> … cwd=<child
  root>`), beside a live unit of this repo: its kickoff, board, Stop gate,
  exit and subject are the child's root's, with no marker commit here, and
  `taco record` still ticks this doc; `taco exit <u>` reads that root from
  its line, so no `--root` is typed. A child on its own harness is boarded
  by its `child_harness.<n>.board` (`taco verify --root <child>` runs it),
  its `work/scratch/` ignored by its clone's `info/exclude`, and its hooks
  run this project's pin. A unit writing two repos commits the other by
  `env -C <repo> taco commit` (subject `<its children name> <unit>: …`),
  or `git -C` where `taco commit` refuses for want of a board: no exit
  check reads that repo, so a VERDICT or the review point's verifier is
  where its state is judged.
  `--worktree` (`groups.md`) is a spawn by hand.
- A coordinated child's idle session (a paused run's executive in its own
  workspace) is outside your scope until that child's merge; then, from
  `main`, `taco end --child <key> <name> <pane>`, after reading its last
  screen once. A transcript is
  `${CLAUDE_CONFIG_DIR:-~/.claude}/projects/<cwd-slug>/<sid>.jsonl`.

## 5. A headless unit

A tier with `"headless": true` in `.claude/project.json`'s `sessions` runs
its units as `claude -p` in their pane, the stream shown there and kept in
`work/scratch/stream-<unit>.jsonl`. Each turn is one process: the wait tells
its end (`VERDICT`, `IDLE`, `EXIT`) only once that process has ended, so the
answer can run. Answer as §3 says, but by the send-back the act line names,
never `herdr agent prompt` or a key: write the text to
`work/scratch/prompt-<unit>.md` (a file, so no quoting is lost), then
`herdr pane run <pane> "sh <root>/work/scratch/stream-<unit>.sh"`, which
resumes the same session on it (`claude -p --resume <sid> …`). There is no
`DIALOG` and no `PLAN`: a request `taco hook permit` does not allow is denied
at once, and the wait prints `DENIED <unit> <tool>`, a line per denial
(`<tool> <what it asked>`) and the turn's last message. Judge it as §1's No
row and send the alternative; a request the unit must run is a widening of
its `Writes:` (permit then allows it on the next try) or a respawn on an
interactive tier. A guard hook's deny is the unit's own to correct, never
`DENIED`. A usage limit ends the run: no hold resumes it, so its `IDLE`
names the reset, and you send it back after it. `LONG` comes mid-run: its
hand-off prompt waits for the run's end the wait tells. A unit that ended
needs no `taco end` to stop it; `taco end` still
closes its tab, interrupting a run that is live.
