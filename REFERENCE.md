# taco

This file is the reference, written for AI coding assistants.
People start at [README.md](README.md).

TACO (Task Automation & Context Optimization) is a harness for Claude Code:
the skills, hooks and settings that run your project as a loop of Claude
Code sessions, each in its own tab of [herdr](https://herdr.dev), a terminal
workspace for coding agents. An **architect** session drafts a plan with
you: an implementation doc in `work/plans/`. An **executive** session then
works through it one unit (one step of the plan) at a time. Each unit is an
`/implement` session that plans, builds, passes the board (`taco verify`:
the harness's checks and your project's tests) and hands off. A hook holds
one boundary, no stop on a red board; every other per-call boundary is
Claude Code's own (its permissions, its auto-mode classifier, and the
`Read(<file>)` denies of the secret files you name).

`taco` is its CLI: one Go binary that embeds the harness. `taco init
<folder>` installs the harness into a new folder or an existing Git repo
and starts an onboarding session that sets up the rest with you.

**Who it is for.** Solo builders of greenfield projects: a project with no
other users and no collaborators. An existing repo with code but no
production users is fine. TACO supports only Claude Code sessions run
inside herdr.

**The risk.** TACO trades guardrails for speed, which is what a solo
greenfield builder wants. Its sessions run in auto mode with broad allow
rules and no secret protection by default. Protecting a secret file is
opt-in, by a `Read(<file>)` deny (Making it the project's). A repo with
users or collaborators is outside this version. `taco init` prints this
risk on every install.

## Prerequisites

- `git`;
- Go 1.27.4 or later, to build `taco` (or a release binary: Install);
- [herdr](https://herdr.dev) 0.9.1 or later, the only version tested:
  `taco init` refuses to run without it;
- [Claude Code](https://code.claude.com/docs/en/setup)
  (`claude`), signed in;
- `bash`, once a project declares board stages (`taco verify` runs each
  through `bash -c`); `gh`, the GitHub CLI, only for parallel loops;
- a main branch named `main`: a new folder gets one, and `taco init`
  refuses an existing repo on any other branch but a loop's `run/<run>` or
  a parallel unit's `unit/<branch>/<slug>`;
- before the first run, not for the install: a remote `origin` that `main`
  tracks (`git push -u origin main`; a bare repo in a folder will do). `taco
  spawn` starts no unit on a branch with no upstream.

No network is needed to install a harness or to run any command but
`taco install <tag>`.

## Install

One `taco` binary is one version of the CLI and of the harness it
installs. From a checkout:

```sh
git clone https://github.com/InternetComputerOG/taco
cd taco
go run ./cmd/taco install
```

That builds `taco` into the store (`~/.local/share/taco/<rev>/taco`) and
links `~/.local/bin/taco` to it: put `~/.local/bin` on your PATH if it is
not there. Check it with `taco version`: it prints `taco <rev> pin=<pin>`,
the pin being that of the project you stand in (the checkout has its own),
or `-` outside one.
After that, `taco install` from anywhere rebuilds the checkout's committed
`HEAD`.

Or, with no checkout:

- a tagged version: `go install
  github.com/InternetComputerOG/taco/cmd/taco@<tag>`;
- a release binary: download `taco-<os>-<arch>` for your platform, rename
  it `taco`, make it executable and put it on PATH (for example
  `~/.local/bin/taco`).

Each carries its version, and `taco init` pins the project to it (Pin).

## First run

1. Start herdr (`herdr`) and, in its pane, run `taco init` on a new folder
   (it makes a Git repo on `main` there) or on an existing repo:

   ```sh
   taco init ~/code/tipcalc
   ```

   In a few seconds it installs the harness and prints the risk, the trust
   step and an audit of your Claude Code settings (each finding with a line
   to paste), then `onboard: started <prefix>-onboard in a new tab`.
   `<prefix>` is the folder name's initials: every session's name in herdr
   starts `<prefix>-`.
2. Switch to the tab `<prefix>-onboard`. The onboarding session does what
   it can itself and asks only what you hold, one question per turn: a spec
   folder or not, the prefix, your user-level settings lines, what the
   project is, its deploy command and rules, the command every change must
   pass, any secret file and any child repos. It commits the install and
   runs the board. A new project takes about four minutes. Say stop at any
   time; `env -C <folder> taco spawn onboard architect`, typed in a herdr
   pane, resumes it at the first open step.
3. It ends by opening the tab `<prefix>-architect`. Switch to it and type
   `/architect <your brief>`: what you want built first, in your own words.

`taco init` starts no session outside herdr or on a rerun: it prints the
start command instead. An assistant that runs it inside herdr for you starts
the onboarding too. The whole first run, and its
steps by hand, are in Install and first run, in full, below.

## After the first run

- The architect drafts `work/plans/<name>-implementation.md` with you and
  asks for your sign-off. Once you give it, `/architect kick-off
  work/plans/<name>-implementation.md` in its tab starts the executive,
  `<prefix>-executive-r0`, in a new tab. The executive starts each unit's
  session in turn and wakes only to judge a result; it stops only for what
  you alone can answer.
- During a run, `taco status` at the repo root shows the live units and
  what is next.
- The automatic review and refresh: every 20 cleared units (`refresh_units`
  in `.claude/project.json`, 0 off), when the executive's context reaches
  `refresh_context` (400000 tokens, 0 off) and after each phase marked `Refresh:`,
  `taco wait` starts a fresh architect. It rereads your intent, measures what
  runs, adapts the plan and hands it to a fresh executive, and the two older
  sessions are ended. The rules: Driver, "The review and refresh".
  `/request-review-and-refresh`, typed into a running executive, asks for one
  now. `/executive conduct`, in an executive started on
  `main`, runs up to three plans at once as parallel loops
  (`.claude/skills/executive/references/loops.md` in your project).
- To end a session: `/exit` in its tab, or `taco end <name> <pane>` at the
  repo root (`herdr agent list` names each session's pane).

## Install and first run, in full

```sh
taco init <folder> [--corpus] [--prefix <p>] [--profile full|lean] [--edit-user] [--parent <dir>]
```

It first checks herdr (0.9.1 or later), and refuses before any write
without it. It installs the payload this binary embeds; `--from <checkout>` installs a
taco checkout's committed `HEAD` instead. The flags, output and exits are
in "Install" below. A rerun is safe: an unchanged install prints
`changed=0` and writes nothing. Every install prints the risk it takes on
(auto mode, broad allow rules, no secret protection by default; a repo with
users or collaborators is outside v0.0.2), the trust step, and a settings
audit of the project and your user settings with a line to paste for each
finding; the user-level lines (User settings, below) are among them, or
`--edit-user` merges them into your `settings.json`. A lean install (`--profile lean`, for a child
a parent renders) has the settings merge (the `taco hook` bindings: `log`
async on every event but WorktreeCreate and FileChanged, `baseline` on
SessionStart, `permit` on PermissionRequest, `stop-gate` on Stop), and no skills,
styles, rules, agents, ledger, `CLAUDE.md` block or
`sessions`; `taco check` then requires no marker pair. `--parent <dir>`
puts the corpus in a sibling parent instead of the repo: it makes or reruns
`<dir>` with the corpus, lists the repo in its `children`, and installs the
repo with a string `corpus` naming the parent.

**The onboarding.** Inside herdr, typed or run by a Claude Code session's
Bash tool, a full first install of
`<folder>` (no `.claude/harness-manifest.json` before it) starts the
onboarding session itself, after the audit: `<prefix>-onboard`, in a new
tab of your workspace, at `<folder>` whatever your cwd, by `taco spawn
onboard architect` (the architect's model, effort and mode, the default
style, the first prompt `/onboard`), before the repo's first commit. Its
skill (`payload/.claude/skills/onboard/`, its steps in `references/steps.md`)
takes the steps below one at a time: it does what it can itself, asks only
what you hold (the install's options, your user-level lines, the project's
lines, board stages, secret files and children), one question per turn,
prints each action only you can take and waits for your "done". It keeps a
step log in `work/scratch/onboard.md`, so when you say stop, the command
below resumes it at the first open step, asking nothing twice. It ends by
starting the architect in its own tab for your first brief. The line before `OK init` says what
happened and names the command that starts or resumes the session, in a
herdr pane, from any cwd:

```
onboard: started <prefix>-onboard in a new tab (pane <pane>), the folder's trust dialog accepted; switch to that tab to go on; to resume it, in a herdr pane: env -C <folder> taco spawn onboard architect
onboard: not started (<why>); to start or resume it, in a herdr pane: env -C <folder> taco spawn onboard architect
```

A rerun, an init outside herdr (`HERDR_ENV=1`, `HERDR_WORKSPACE_ID` and
`HERDR_PANE_ID` are what inside means) and `taco check-install` start
nothing and print the second line, `<why>` naming the case. A script or a
session that wants the install and no onboarding types `env -u HERDR_ENV
taco init …`. A failed start names its step and
output, and its tab is read once into `work/scratch/last-<pane>.txt` and
closed; the install is written either way, so the exit stays `OK init`'s. A
lean install prints no line (it has no `/onboard`), nor does a step log
`work/scratch/onboard.md` holding a line `done`, which also makes `taco
spawn onboard architect` refuse, naming the architect's start: `env -C
<folder> taco spawn first architect` (`<prefix>-architect`, its style and
no first prompt, so its pane waits for your `/architect <brief>`).

Without the onboarding, or after it, the steps by hand, in `<folder>` (and,
with `--parent`, in `<dir>` too):

1. Commit the install, naming the files (`taco commit`; with no `origin`
   yet it commits and boards, then prints `not pushed (no origin)`). Paste what the audit printed, or
   rerun with `--edit-user`; accept Claude Code's trust dialog at the root
   once (a session `taco spawn` starts accepts it for you).
2. Run `taco verify`; it ends in an `OK` line. No install runs a negative
   suite: the hooks and checks are the pinned `taco`, tested here.
3. Write the project lines at the top of `CLAUDE.md` (Making it the project's).
4. Inside a herdr pane (every herdr name is prefixed `<prefix>-`, the
   `prefix` of `.claude/project.json`): `env -C <folder> taco spawn first
   architect` starts the architect in a new tab; or, typed at the repo
   root, `taco session architect` prints the architect's flags and you type
   `claude --settings '{"outputStyle":"architect"}' <those flags>`. Then
   `/architect <brief>` to draft `work/plans/<name>-implementation.md`, or `/architect kick-off
   work/plans/<name>-implementation.md` once the doc is signed off. The
   architect starts the executive (`taco spawn kick-off executive <doc>`),
   whose background `taco wait` spawns each `/implement` unit (`/settle` for
   an iteration pass) and wakes it only to judge.
5. Then After the first run, above.

## User settings (outside the repo)

These items live in your Claude Code user settings, not in any repo: Claude
Code reads `autoMode` from no repo's settings, so that a cloned repo cannot
inject its own. The config directory is `${CLAUDE_CONFIG_DIR:-~/.claude}`,
or a launcher's active account (Which Claude account, below).
`taco init` holds the lines' text: every install prints each one its
`settings.json` lacks, as a JSON string to paste into
`autoMode.environment`, and `taco init --edit-user` appends them there
instead (Install). The lines are defaults, written in the
developer's voice; edit your copy freely, since a line is matched by its
bold heading (or its `Delegated authority` prefix), never by its text.

**`autoMode.environment`: a Delegated-authority line.**
Read by `taco spawn` and `taco start-loop` (the first string starting
`Delegated authority` or `Delegated-authority`, in
`settings.json` of the config directory of the account the session starts on,
then `~/.claude/settings.json`).
`taco spawn` quotes it verbatim in every spawned session's
prompt. Without it that sentence is left out and spawned sessions get no
stated authority. Auto mode's safety check reads this list too, so the line
also tells it what the coordinator may direct. Its date is the install's.

**`autoMode.environment`: the run lines.** No script reads these; auto
mode's safety check does, as context for what a run routinely does.
`**Coordinator commits**` backs the kickoff's "if a commit is refused
outright … the coordinator commits" (`taco kickoff`); without it a
coordinator commit can read as a bypass. Without `**Harness self-edits**`,
auto mode blocks a session that edits CLAUDE.md, an invariant or a check,
or a parent editing its child's harness. `**Trusted repo**` names the
folder above the install (`every repo under <workspace>/`).
`**Org-specific CLIs**` keeps `herdr` calls from reading as unusual.
With the corpus module, also `**Developer-decided corpus rules**`: a
decided corpus change's propagation is routine.

No `permissions` are needed at user level: the payload's
`.claude/settings.json` allows `git`, `gh` and `herdr` and sets
`plansDirectory` to `work/scratch/plans`, inside the repo. The install's
audit names a leftover `Bash(uuidgen)`, `Bash(realpath:*)` or config-dir
`plans/` rule as dead.

**`CLAUDE_CONFIG_DIR`** (environment, only if your config is not
`~/.claude`). `taco spawn` and `taco start-loop` pass one you set to each
new herdr tab. Without it, a restarted herdr server's tabs open
`claude` in first-run setup. Export it in the shell that starts herdr:

```sh
export CLAUDE_CONFIG_DIR=/path/to/your/claude-config
```

**Which Claude account a session starts on.** The one a new session starts on
at that moment: a `CLAUDE_CONFIG_DIR` you set, else what `claude` takes in a new
tab. Where a launcher picks among several accounts (Omarchy's `claude`), that
is the account active then. Such a launcher marks its choice for a session and
its children in `OMARCHY_AGENT_CLAUDE_HOME`; with that variable set, a
`CLAUDE_CONFIG_DIR` that is empty or equal to it is the launcher's, and neither
is passed on, so a run's next session follows a switch while its running ones
stay where they are. What `taco` reads for a new session (the installed servers
and plugins, the user settings, the Delegated-authority line, a folder's
trust) it reads from the account that session starts on, and `taco init
--edit-user` writes there. Without that variable no launcher is asked or needed:
in a plain tab under such a launcher, with no `CLAUDE_CONFIG_DIR`, the listings
are the active account's, and the server configs, settings and trust are read
from `~/.claude` and `~/.claude.json`. Under such a launcher a unit's
inventory line keeps the account its session started on, by its folder's
name (`.claude` for `~/.claude`), in the name of the baseline file the line
names: `work/scratch/baseline-<unit>-on-<account>.txt`. The line stays ten
fields, and with no launcher the name is `baseline-<unit>.txt` as before, so
any TACO reads either line alike. A usage limit holds that account alone
(`taco wait`, below), and a resume starts on the account active then, its
line then naming it. To move a whole run there at once (its limit met on
one account while another has room): `taco spawn move executive`; to stop it
all and resume it as it was: `taco spawn pause executive` and `resume
executive` (Hand
starts, below). A session
started by a TACO older than this rule can hold an account's folder in
`CLAUDE_CONFIG_DIR` alone, which reads as your own setting, and so do those it
starts: start the executive again from a plain tab.

## Pin

A project pins its version in `.claude/project.json`: `"taco": "<rev>"`,
a 12-digit rev or a semver tag. `taco init` writes the key on a first
install, so the version that installs a harness is the version the project
runs, and a rerun keeps it: repair is not upgrade. A binary's rev is
its `-ldflags -X main.rev`, else its build info's tag (not a pseudo-version,
not `+dirty`), else `dev`, which writes no pin.

- **Dispatch.** Any `taco` started inside a project runs the pinned version
  from the store when it is not that version itself, and passes each SIGTERM,
  SIGINT and SIGHUP it gets on to it, so a board killed by its pid still
  stops its stage. No pin, no dispatch. A
  command's project is the nearest parent folder of its cwd holding
  `.claude/project.json`, so a board run at another repo's root runs that
  repo's pin. That folder is also the command's root. `taco hook`'s project
  is `CLAUDE_PROJECT_DIR`, else the same walk.
- `install` and `version` never dispatch: they move or read pins. `init`
  dispatches only as a rerun: on an installed folder (it has a manifest)
  pinned to another version, it prints `init: <folder> is pinned to <pin>;
  running it (an upgrade is taco update)` and runs that version's build, the
  folder as its project. Where that build is missing it prints `FAIL init:
  <pin> is pinned and not installed: taco install <pin> to repair, or taco
  update <folder> to upgrade` and writes nothing. With `--parent`, both
  folders must be installed at one pin; otherwise it refuses, naming each
  pin. A first install run from inside a project pinned to another version
  prints `init: run from inside <root>, pinned to <pin>; running it` and runs
  that pin's build (a `FAIL` naming it when it is not installed), whose `OK
  init` line ends `pin-of=<root>`. Any other first install, and a `dev`
  build, install as themselves.
- **A merge conflict in `.claude/project.json`.** Every command but `taco
  hook` prints `FAIL taco pin: <file> holds a merge conflict (…): resolve it,
  then rerun` and exits 3; `init`, `update` and `version` refuse the same way.
  `taco hook` runs the pin `HEAD`'s `project.json` holds (this build where
  that pin is not installed), so the hooks still run while the conflict is
  fixed, and names the conflict and the build that ran on stderr and in a
  `pin` log record. A file that does not decode for another reason is the
  command's own finding (`taco check`).
- **A pinned version missing from the store** (or a pin that is not a
  rev or tag), or one that will not start (torn, empty, killed as it
  loads). `taco hook` runs as the binary on PATH, so the hooks still
  run and Bash stays usable. Every other command prints `FAIL taco <rev> is pinned and not installed: taco install <rev>` and
  exits 3, so no board is green on the wrong version.
- **Side by side.** Two projects pinned to two versions run at the same time;
  each hook and command call resolves its own project's pin. To move a
  project to another version, newer or older: `taco update`, run by that
  version's build (`taco install <rev|tag>` first for an older one). Like
  `init`, it never dispatches: it moves the pin (Commands › Install).
- **A live wait.** `taco wait` reads its checkout's pin at each pass
  boundary. Moved to a build in the store, it prints `OK pin <old> -> <new>:
  the wait goes on in the pinned build` and execs that build with its own
  arguments: the background task goes on, no wake. A move it cannot hand
  over (not installed, or the exec failed) ends it with `OK pin <old> ->
  <new>: … run taco wait again`, exit 0, the stop gate's re-arm. A loop's
  checkout moves only when it merges `main`.
- **One version.** The pin names the CLI and the payload it embeds; `init`
  prints it as `sha=`, which the sync commit's subject carries.
- **A sync** is `taco install` (when the CLI changed), then `taco update .`
  (taco's own repo: `taco update . --from .`), then the board, `taco verify`.
  `taco init <folder>` is the first install; `taco update <folder>` upgrades.

## Releases

At a clean tagged checkout (Go stamps the tag), one build per platform,
`<os>` `linux` or `darwin` and `<arch>` `amd64` or `arm64`:

```sh
env CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go build -trimpath -o <out>/taco-<os>-<arch> ./cmd/taco
```

`CGO_ENABLED=0` keeps every build static (a native linux build would
otherwise need the build host's glibc). No release script and no release CI.

## Making it the project's

Everything here lives in project-owned files, which `taco init` never
overwrites.

- **CORE PROJECT STATUS, Look up, Decisions, Invariants, Deploy**: the lines
  above the harness block in `CLAUDE.md`. Say what the project is; where a
  session looks things up; where a spec/reality disagreement is recorded;
  the invariants the `verifier` checks by name on every diff; the deploy
  command, or `none`. Keep the text short: the whole `CLAUDE.md` counts
  toward the always-on cap that `taco check` enforces.
- **Board stages**: `.claude/project.json`'s `stages`, run in order after the
  harness stages on a full `taco verify`:
  `{"prefix": "ls", "stages": [{"name": "test", "run": "sh scripts/test.sh"}], "sessions": {…}}`.
  A stage exits 0 for OK; it may print `<name> SKIP <why>` to report SKIP,
  which leaves the board not green (exit 3);
  after the first FAIL the rest are NOTRUN. Names match `^[a-z][a-z0-9-]{0,9}$`
  and may not be `corpus`, `harness` or `stages`. A stage with `"fast": true`
  also runs under `taco verify --fast`, so the Stop gate runs it: mark a quick
  check that must hold at every stop, such as your own corpus's lock check.
- **Your own skills, agents and scripts** under `.claude/skills/`,
  `.claude/agents/` and `.claude/scripts/`: the manifest does not list them,
  so `taco check` neither checks nor counts them. A deploy or debug procedure
  goes here.
- **Session tiers**: `sessions` in `.claude/project.json`, one entry per role,
  each `{"model", "effort", "mode", "use"}`; `taco init` writes the defaults.
  The roles are `executive` (mode `auto`: `taco wait` drives the units), `architect`, and the unit
  tiers a doc's `Tier:` names: `smartest` (very sparingly, with the reason in
  the doc), `smarter` (audits, deep reviews, design), `common` (the default)
  and `quick` (straightforward, fully specified edits). Change a model or an
  effort here and nowhere else; `taco session <role>` prints the flag line.
  A unit tier may add `"window": <n>` (whole tokens, at least 100000, Claude Code's least; its units start
  with `--autocompact <n>`; absent is none) and `"headless": <bool>` to run its units as `claude -p` in
  their pane (absent true on `common` and `quick` in mode `auto`, false elsewhere:
  ship D.1, `common` measured saving tokens, `quick` the developer's call; never on mode `plan`; `taco spawn`).
  Each spawn and `--resume` reads its tier's model here, so to stop a model
  for a run, change the tier's `model`, never the blocks' `Tier:` lines.
- **A secret file** (opt-in): the payload denies nothing (`deny: []`). To
  protect a file, add `Read(<name>)` and `Edit(<name>)` (and the `**/`
  forms) to `permissions.deny` in `.claude/settings.json`, and the name to
  `.gitignore` (`taco init` adds no secret name there). The deny is Claude
  Code's own: it refuses the file tools; no taco hook reads it. `taco check`
  turns red if a glob-free secret name is not ignored.
- **Coordinated children** (optional): `children` and `child_harness` in
  `.claude/project.json`, each `child_harness` entry `{entry, kickoff_dir,
  board}`, `board` the command run at that child's root that boards it
  (`taco verify --root`); harness-spec §15 and `taco spawn` (Commands, Run).
- **Parallel loops** (optional): `build_order` and `/executive conduct`;
  harness-spec §15 and `loops.md`.
- **Parallel units** (optional): a doc's parallel group, `taco spawn
  --worktree`; harness-spec §16 and `groups.md`.

## The corpus module

The corpus is the project's spec kept as annotated markdown under `docs/`.
Each `##` section carries a span annotation: an id, a one-line claim, and
when to load or skip it. A session reads the spans it needs through
`taco describe` instead of whole files. `--corpus` installs the module from
`modules/corpus/` (its procedures and seeds: harness-spec §6):

- **Seeds**, project-owned, each written only when absent: `docs/toc.md`
  (the corpus index), `docs/doc-spec.md` (the form every document follows,
  itself the first annotated document), `docs/decisions.md` (the decision
  record), and the generated `docs/spec-lock.json`.
- **`.claude/project.json`** gains `"corpus": {"areas": ["all"]}`: the
  values a span's `areas=` may take. List your own code areas there.
- **`CLAUDE.md`**: a new one gets the corpus Look up line (`docs/toc.md`, then
  `taco describe --route|--span|--ask|--gaps`) and Decisions line (`/record-decision`).
  For an existing `CLAUDE.md`, `taco init` prints both lines for you to paste.

After editing a document, run `taco corpus`. A document joins the corpus
when its row is added to `docs/toc.md`, and its doc key is the `key=` in its
head block.

A seed you already have is kept, so the shipped lock may not match your
`docs/`: run `taco corpus` once to bring the corpus stage green. A rerun refreshes an installed module's files even without
`--corpus`, once the manifest lists its `.claude/skills/record-decision/SKILL.md`;
it never removes them. Files at the module's paths that the manifest does not
list are your own and are never replaced. Without a `corpus` object (none, or a string such as a rendered child's path to its parent) the corpus stage does
not run, and the board has no corpus row.

A child whose `corpus` is a string reads its parent's corpus there (the
corpus link: harness-spec §6).

## Who owns what

`taco init` installs the embedded payload (or, with `--from`, that
checkout's committed `HEAD`), and never commits. What a rerun does to each
path (owners and the removal rules: harness-spec §4 and §11). `taco update`
writes the same paths, but merges each harness file and the block's inner
lines you changed three-way against the installed version instead of
replacing them, leaving each conflict for its session (`taco update` below).

| Path | On rerun |
|---|---|
| `.claude/customizations.md` | yours, optional: the log of your harness edits (one entry per file or block, what and why), which the update session merges by; never written by `taco init` or `taco update` |
| the payload's and installed modules' files under `.claude/` | replaced when they differ. One that is neither the install's (its recorded hash) nor `HEAD`'s refuses the run before any write, naming it and the commit; a committed edit is replaced with a `WARN` naming it; a listed file that is missing is re-created (a `WARN` once `HEAD` is born). A first install, with no manifest, guards each same-path file and the block so against the payload's: one of yours committed is replaced with a `WARN` naming it, one not committed refuses the run |
| other files under `.claude/` | never touched |
| `CLAUDE.md` between the markers | replaced with the payload's block, its edits guarded as the files' are (against `HEAD`'s block) |
| `CLAUDE.md` outside the markers | kept byte for byte |
| `.claude/settings.json` | the payload's entries, then yours; an entry the payload dropped is removed; a first install names each hook binding of yours it keeps in a `WARN` |
| `.claude/harness-manifest.json` | rewritten, with the payload's version (`payload`) and each installed file's git blob id (`hashes`, the block's inner lines under `CLAUDE.md`); commit it with the install |
| `.claude/project.json`, `work/ledger.md`, the corpus seeds | written only when absent; missing keys added; a `sessions` role with no `use` gets the default role's, a role of yours a `WARN`; the pin set on a first install and kept by a rerun (Pin) |
| `.gitignore` | missing lines appended; every other line kept |
| `.gitattributes` | where the corpus module is installed, `docs/decisions.md merge=union` appended when missing, so two branches' appends merge clean; every other line kept |
| `work/plans/`, `work/roadmap.md`, `work/v<version>-build-order.md` | never written |

## This repo

`cmd/taco/` is the CLI's code; `payload/` is what `taco init` installs and
`modules/` holds the optional modules, both embedded by the root package
(`embed.go`). Harness-spec: `payload/.claude/harness-spec.md`. Its board
runs `go vet`, `go test ./...`, the `payload` stage (`taco check-install
--from .`: installs the committed payload into fresh folders and boards
each) and the scrub stages (Contributing).

## Contributing

Enhancements are welcome as pull requests against `main`.

- **What the harness is.** `payload/` (what `taco init` installs),
  `modules/` (the optional modules) and the Go code under `cmd/taco/` and
  `corpus/`. A harness change is made in `payload/` or `modules/`; its
  contract is `payload/.claude/harness-spec.md`.
- **The board is CI's.** `.github/workflows/board.yml` runs on every pull
  request and on each push to `main`, read-only and with no secrets:
  `go vet ./...`, `go test ./...`, and `taco check-install --from` the
  checkout, by a build run from outside it. No test needs a live herdr
  session or the maintainer's machine (every herdr call is stubbed), so CI
  runs every test and skips none.
- **Your own board.** The repo's own `taco verify` also runs the scrub
  stages, which read a patterns file you write yourself, outside every
  repo: `${XDG_CONFIG_HOME:-~/.config}/taco/scrub`, one extended regular
  expression per line: your name, your email and your home folder's user
  name. A missing or empty file fails the board. The stages fail on any
  tracked file, file name or unpushed commit message or diff that matches,
  so your details stay out of your pull request. Never commit the file.
- **How a project takes it.** Once merged and released, a project takes the
  change by `taco update <folder>`, which merges it three-way with that
  project's own edits.
- **From a customization.** If you changed your own install's harness and
  logged it in `.claude/customizations.md`, the same diff applied here is
  the pull request, and its entry (file, what and why) is the description.

## Commands

For every command: `taco <command> --help` prints `usage: taco <usage line>`
and each flag's default text (stdout, exit 0), wrapped at 80 columns, with no
internal finding ids; flags are parsed by the standard
`flag` package; stdout, stderr and exit codes follow Output unless a line here
says otherwise. `taco` alone lists the built commands, one line each (today
`check`, `check-install`, `corpus`, `describe`, `end`, `exit`, `hook`, `init`,
`install`, `session`, `spawn`, `start-loop`, `stop`, `teardown`, `tidy`, `verify`,
`version`, `wait` and the rest of `taco`'s list). An
unknown command is `taco <name>: unknown command; did you mean <nearest>?`
and the nearest command's usage on stderr, exit 2. A flag or argument error
prints `taco <command>: <why>`, then `usage: taco <usage line>` (its later
lines indented, so no line but the first starts `taco `: `wait` collects a
refusal's `taco ` lines into `EXIT` and `ERROR`).

### Install

`taco install [<rev>] [--src <checkout>]`
- builds the committed tree of `<rev>` (default `HEAD`), read by `git archive`:
  never the working tree. Standard library only, so the build needs no network.
- writes `${XDG_DATA_HOME:-~/.local/share}/taco/<rev>/taco`. `<rev>` is the
  commit's first 12 hex digits, and the binary carries it.
- with no `<rev>`, also points `~/.local/bin/taco` at that build: the `taco` on
  PATH. With a `<rev>` it fills the store and moves nothing.
- `--src` names the checkout. Default: the one the last no-`<rev>` install
  used (the store records it; a `<rev>` install records nothing); under
  `go run`, the checkout it runs in.
- a version already in the store is not rebuilt, unless its build is empty
  or does not run (`<build> version` fails): that is built again.
- stdout: `OK install <rev> path=<binary>`. Exit 0, 1 the build failed (the
  compiler's lines first), 2 usage.

`taco version` prints `taco <rev> pin=<rev|->`: the running binary,
and the pin of the project it was started in.

`taco install <tag>` (a semver tag) runs `go install
<module>/cmd/taco@<tag>` into the store, `<module>` being the running
binary's own: the one command that uses the network. Like a `<rev>` install
it fills the store and moves nothing; a relative `XDG_DATA_HOME` is refused.

`taco init <folder> [--from <checkout>] [--corpus] [--prefix <p>] [--profile full|lean] [--edit-user] [--parent <dir>]`
- first, the herdr check: `herdr` on PATH, `herdr status --json` parsing,
  `client.version` at least 0.9.1 (compared by numeric segment; the only
  version tested) and, inside herdr (`HERDR_ENV=1`), `server.version` equal
  to the client's. Outside herdr the client's version alone decides, and no
  server need run. A failure is `FAIL init: herdr is not on PATH; install
  herdr 0.9.1 or later and put it on PATH`, `… did not parse (<output>);
  install herdr 0.9.1 or later`, `herdr client <v> is below 0.9.1, the only
  version tested; upgrade herdr` or `herdr client <v> and server <v> differ;
  restart the server on the client's version`, each ending `; nothing
  written` (exit 1). `taco spawn` applies the same rule. `check-install`'s
  installs run below the check.
- `--parent <dir>`: a sibling parent for `<folder>`. `<dir>` is absent,
  empty or a repo root, as `<folder>` is, and installs full with the corpus
  (a rerun where it is already a TACO root). Its `project.json` gets
  `children.<folder's name>` = `<folder>` relative to `<dir>`; `<folder>`
  installs full, or lean with `--profile lean`, with `project.json` `corpus`
  = `<dir>` relative to `<folder>`. `--prefix` is `<folder>`'s; the parent's
  is its own or its folder name's initials. A new parent `CLAUDE.md` gets
  the Children, Installs (`taco init <child> --parent .` first, `taco update`
  of each to upgrade) and Sync (`taco update` of each) lines
  above its marker; for an existing one they are printed to paste, missing
  ones only. Both installs are prepared before either is written, and every
  refusal comes first: nested folders, equal prefixes (naming `--prefix`),
  a `<folder>` whose `corpus` is set to anything else or that has the corpus
  module installed, a `children` entry of that name at another path, and
  each refusal of either install. `--corpus` with `--parent` is a usage
  error (exit 2). One `OK init` line ends it, `changed=` both installs'
  sum.
- `<folder>`: absent or empty (a new repo on `main` is made there), or the root
  of a Git repo on `main`, a `run/*` or a `unit/*` branch.
- installs the payload this binary embeds. `--from <checkout>`, the
  override: a checkout holding `payload/`; its committed `HEAD` installs
  instead.
- `--corpus` also installs the corpus module. `--prefix <p>` is the herdr name
  prefix of a new `project.json` (`^[a-z][a-z0-9]{0,11}$`; default the folder
  name's initials). Inside herdr, a new `project.json`'s prefix is refused
  while another project's live agent is named or titled `<prefix>-*`:
  `FAIL prefix: <p> is in use by <cwd>: set a distinct "prefix" in
  .claude/project.json`. `--profile lean` is for a child a parent renders from its
  own template; the manifest records it.
- writes the harness files, the `settings.json` merge (`Bash(taco:*)`; the
  payload's hook bindings, each `taco hook <name>`),
  the `CLAUDE.md` block, `project.json` completed (`sessions`, `corpus`,
  `taco`; no `format`, and an existing `format` key is left alone), the seeds, the `.gitignore` lines, and the
  manifest last. It removes what the manifest lists and the payload dropped.
  It sets the repo's `core.fsync` to `committed,reference` (read first, so a
  rerun is `changed=0`), so a crash leaves no torn object or ref. No
  setting covers rerere's files: a crash mid-resolution can tear those.
  Every refusal comes before the first write; among them a `corpus` string
  that is absolute or empty (the corpus link reads it relative to the root).
  A string `corpus` installs nothing: `taco describe` reads the path itself,
  and an older install's listed `describe.sh` is removed by the manifest. The
  corpus module counts as installed where the manifest lists its
  `.claude/skills/record-decision/SKILL.md`.
- `--edit-user` merges the user-level lines (User settings, above) into
  `${CLAUDE_CONFIG_DIR:-~/.claude}/settings.json`, of the account a new
  session starts on: each line whose bold
  heading, or Delegated-authority prefix, `autoMode.environment` lacks is
  appended; nothing is replaced, every other key keeps its place, and a rerun
  adds nothing. The write is a temporary file and a rename in the file's
  folder, keeping its mode; a symlinked file is written at its target, so the
  link stays. A file that is not one JSON object, an `autoMode` that is not an
  object, an `environment` that is not a list of strings, or a missing config
  dir is refused before any write. Without the flag, nothing outside
  `<folder>` is written.
- a `go run` build (`taco=dev`) has no rev, so it writes no `taco` key.
- stdout: `OK init changed=<n> sha=<pin, or the --from commit> taco=<rev>`.
  Before it, in order: on a `--corpus` install whose `CLAUDE.md` lacks them, the Look up line
  (`taco describe --route <doc-key>`, `--span <id>`, `--ask <words>` or
  `--gaps`) and the Decisions line to paste; `risk: …` (auto mode, broad
  allow rules, no secret protection by default, the opt-in `Read(<file>)`
  boundary, a repo with users or collaborators outside v0.0.2); `trust: …`
  (run `claude` once at the root and accept the trust dialog, or start the
  session by `taco spawn`, which accepts it; taco writes no trust key);
  `config: … export CLAUDE_CONFIG_DIR=<dir>` where you set that (not a
  launcher's account: User settings); `user: merged
  <n> lines into <file>…` after a merge; then the audit, one `audit <project|user|machine>
  <file or key>: <why>; paste: <line>` per finding. The audit's project rows
  are `taco check`'s (a FAIL row ends `(taco check fails on it)`); its user
  rows: a user-level line missing (the paste is the line), a user deny that
  blocks a payload allow, `permissions.disableAutoMode` or
  `disableBypassPermissionsMode` set, the dead `Bash(uuidgen)`,
  `Bash(realpath:*)` and config-dir `plans/` rules; its machine rows: trust not
  accepted for the root (`projects[<root>].hasTrustDialogAccepted` in
  `$CLAUDE_CONFIG_DIR/.claude.json`, else `~/.claude.json`, of the account a
  new session starts on; a worktree's main checkout root), and `CLAUDE_CONFIG_DIR` unset while `~/.claude` does not
  exist. It reads the user files only for those keys and prints none of their
  values. Findings never change the exit; a rerun (`changed=0`) re-audits.
  A refusal prints
  `FAIL init: <why>; nothing written` (exit 1); a failed write prints
  `FAIL init: <why>; rerun once the cause is fixed` (exit 3). An empty
  `--from` is `taco init: --from takes a checkout` on stderr, exit 2.
- exit 0 installed or already current · 1 refused, nothing written · 2 usage ·
  3 a write failed partway (rerun once the cause is fixed).

`taco update [<folder>] [--from <checkout>]` · `taco update [<folder>] --done`
- upgrades an install (`<folder>`, default `.`) to this build's payload, or
  with `--from` to the checkout's committed `HEAD`, keeping the edits you
  made to harness files. It runs as the build that is called, never the pin,
  and takes no `--parent`: each repo of a pair is updated alone. It is
  `init`'s own path with a base: every `init` refusal is its refusal, with
  `FAIL update: <why>; nothing written` (exit 1).
- **The base** is the installed version's payload: the manifest's
  `payload`, else the pin (a manifest from before the record). With
  `--from`, that version's commit in the checkout (`git archive`; no store
  build needed). Without it, the pinned store build's `init` into a temp
  folder, with the manifest's profile, `--corpus` where the module is
  listed, a unique `--prefix` and no `HERDR_ENV`; its `sha=`
  must be the installed version. No base: a checkout that does not hold the
  version, a `sha=` that differs, or a build from before the embedded
  payload (its init prints `taco init: --from <harness> is required`, exit
  2). Any other failure of the temp init is a FAIL quoting its last line.
  Refused without `--from`: a `dev` build (no version to move the pin to),
  no valid pin, a `payload` that is not the pin (naming `--from`), and a
  pinned build missing from the store (naming `taco install <pin>`).
- **Each path** of the old manifest's `files` or the new payload, and the
  `CLAUDE.md` block's inner lines, takes the first row that fits, `I` being
  the install's recorded hash (else the base's content): your file equal to
  the new one, nothing; absent and new, `added`; absent and listed,
  `restored`; equal to `I`, `replaced` (or removed where the payload dropped
  it); the payload dropped it and you changed it, `dropped`, kept as the
  project's file; changed, with a base, `merged` or `conflict` by `git
  merge-file -L yours -L "taco <old>" -L "taco <new>"`, the conflicts left
  in place with git's markers; a file you made at a path the payload now
  adds, merged against an empty base; else `nobase`, left as it is. The block
  is always written between the new payload's marker lines. A path it would
  merge whose edit is not committed is refused first, naming each and the
  commit. The manifest's `hashes` hold the new payload's blobs, never a
  merge; its `pending` lists each `conflict`, `nobase`, `dropped` and
  `restored` path, and while it is not empty `taco update` refuses, naming
  the session's start and `--done`.
- writes `work/scratch/update.md` (the versions and one `<state> <path>`
  line each; `done` when every line is `replaced` or `added`), and otherwise
  starts the update session by `taco spawn update architect`, as `init`
  starts the onboarding but only with a terminal on stdin (not `/dev/null`;
  inside herdr, not lean),
  printing `update: started …` or `update: not started (<why>); to start or
  resume it, in a herdr pane: env -C <root> taco spawn update architect`.
  An update that changes nothing writes no record and starts nothing.
- stdout: `update: no base (<why>)…` where there is none, one `update:
  <state> <path>` line each, then `OK update changed=<n> added=<n>
  merged=<n> conflicts=<n> nobase=<n> dropped=<n> restored=<n> pending=<n>
  from=<old> taco=<rev>`.
- `--done` refuses while a pending path holds a line that starts `<<<<<<< `;
  else it empties `pending`, appends `done` to the record (writing it if it
  is gone) and changes nothing else: `OK update done cleared=<n>`.
- exit 0 updated or current · 1 refused, nothing written · 2 usage · 3 a
  write failed partway.

`taco check-install --from <harness>`
- installs the harness's committed payload into fresh temporary folders (full,
  full with `--corpus`, lean), boards each, and reruns `init` expecting
  `changed=0`. It is this repo's board's `payload` stage. Each
  install's board is this binary's `taco verify`, run in process at its root,
  and no suite runs; the `--corpus` install's `corpus` stage must pass.
  The lean child's string corpus names the `--corpus` install, which `taco
  describe --route docspec`, run in-process in the lean child, resolves.
- stdout: `<scenario>: <finding>` lines, then `OK check-install` or
  `FAIL check-install: <n> findings`.
- `init`'s contract cases (an existing repo's own pieces, removal by manifest,
  the settings merge, refusals, a partial write) are `go test` cases
  in this repo.

### Board

`taco verify [--fast] [--fresh] [--root <dir>]`
- the board of the project at `--root <dir>`, default the one holding the
  cwd. A `children` root that a coordinating project's
  `child_harness.<n>.board` names (a child on its own harness, no
  `project.json`) runs that command at its root as its one stage, logged in
  its own `work/scratch/verify.log`, which the clone's `info/exclude`
  keeps ignored; the coordinating project is `TACO_ROOT` when its
  inventory holds this pane's unit and that unit's root or `Writes:` is
  this checkout, else the one holding the cwd. A command run where no
  `project.json` is found runs the build that same coordinating project
  pins.
- first, `WARN tmp: the filesystem holding /tmp is <n> % used (…)` when it
  is 65 % used or more (boards failed at 80 %; one tool's cache can take 15
  points of a 7.7 GB tmpfs); it changes no exit code.
- reuse: a full run on a clean tree whose logged
  full run in `verify.log` is green on every stage, on this tree, with the
  same HEAD for each repo `children` names (the log's second line), runs
  nothing and prints `OK verify reused run=<id>`, naming that run. `--fresh`
  runs anyway; a dirty tree, a red or partial logged run, or a changed key
  runs the board.
- stages, in order: `corpus` (where `project.json` has a `corpus` object:
  `taco corpus --check`, in process), `harness` (`taco check`), then each `stages` entry of
  `project.json`, its `run` through `bash -c` at the root. `corpus` and
  `harness` both always run. After the first project-stage FAIL the later ones
  are NOTRUN.
- `--fast`: `corpus`, `harness` and the stages marked `"fast": true`. The Stop
  gate runs this.
- one run at a time: a second caller prints `WAIT verify: another run holds
  work/scratch/verify.lock; waiting up to <n>s` at once and waits up to
  `VERIFY_LOCK_WAIT` seconds (default 110, inside Claude Code's 120 s), then
  prints its FAIL line and exits 75.
- across checkouts: a full board also takes one of 3 machine-wide slots, flock
  files `board-slot-<n>.lock` under `$XDG_RUNTIME_DIR/taco`; with all held it
  prints `WAIT verify: all 3 board slots on this machine are held …` and waits
  within the same bound. A `--fast` board (the Stop gate's) and a board run
  inside another board's stage (`TACO_BOARD_SLOT` set) take no slot.
- each project stage runs in a process group of its own; a board stopped by
  SIGTERM, SIGINT or SIGHUP kills that group before it exits, so no stage runs
  on into the next board. When a stage's bash exits, by any means, the board
  SIGKILLs what remains of its group (a dev server it started in the
  background), so nothing a stage leaves outlives it; the stage's result is
  its bash's exit alone. A process that leaves the group (`setsid`, its own
  group) is the stage's to stop.
- the run id is `<UTC>-<pid>-<tree12>`, the tree as `git add -A` would stage
  it; a second run in one process within a second takes the next second, so
  in-process runs (the Stop gate's) never share an id or a kept log. The whole output goes to `work/scratch/verify.log` (a full run) or
  `work/scratch/verify-fast.log` (`--fast`), so the last full run survives
  a fast one; `taco exit` reads the full log. A red run's output is also
  kept as `work/scratch/verify-<id>.log`, which no later run overwrites: read it before rerunning.
- stdout, green: `OK verify stages=<n> run=<id>`. A board with no FAIL but a
  `<stage> SKIP <why>` line is not green and not red: it prints that line,
  then `SKIP verify <stage,stage…>: a skipped stage is not a pass; give it its
  inputs run=<id>`, and exits 3, which `taco commit`, the Stop gate and `taco
  exit` all read as not green.
- stdout, red: only the SKIP, FAIL and NOTRUN rows (`<stage> FAIL <first
  finding> · log=<kept log>`, then that FAIL's findings, or with none its
  output's lines: past 20, the first 5, `… <n> lines omitted · log=<kept
  log>` and the last 15, where a test runner prints the assertion and the
  summary; when the last failure header (`FAIL:`, `ERROR:`, `--- FAIL:`,
  `____ name ____`) lies before those 15, the tail is 14 lines from it, a
  second omitted marker and the last line, so a long assertion diff keeps
  its assertion), then `FAIL verify <stage,stage…> log=<kept log> run=<id>`; OK
  rows go to the log.
- outside a project: `FAIL verify: no .claude/project.json in <cwd> or above`,
  exit 1.
- exit 0 green · 1 red · 2 usage · 3 SKIP, not green · 75 the lock or every
  machine slot stayed held, nothing ran.

`taco check`
- the harness under `.claude/` and `CLAUDE.md`: the caps; skill and agent
  frontmatter; settings (memory, project MCP and plugins off; every bound hook
  command is `taco hook <known name>`; a project's own PreToolUse hook ends
  `|| exit 2`; the allow list names `taco`; the secret probes; `stop-gate`
  bound on Stop; a binding to the retired `guard-shell` or `guard-writes`
  is a finding that `taco update` removes); the `CLAUDE.md` marker pair;
  `project.json` by one typed decode, one line per bad field; `sessions`
  (`headless` a bool, never on mode `plan`, the executive or the architect),
  `children`, `child_harness`, `reviewers`; the ignore probes; manifest
  ownership; citations.
- a cited path that is missing is a finding in `CLAUDE.md`, a `SKILL.md`, an
  agent or an output style, and a logged warn in a reference or
  `harness-spec.md`.
- logged warns, each with its line to paste: `autoMode`, or `defaultMode`
  `auto` or `bypassPermissions`, in `settings.json` or `settings.local.json`
  (Claude Code ignores both there); a `Read`, `Edit` or `Write` rule written
  `/abs/path` where `//abs/path` is meant.
- stdout: findings, then `OK check` or `FAIL check: <n> findings`. The caps
  summary goes to the log.

The negative suite is `go test ./...` in this repo, a stage of this repo's own
board. An installed project runs none: its hooks are the pinned binary, tested
at that commit, and an install can change only the settings `taco check` reads.

### Run

Every command finds a session by its herdr name through one lookup.
herdr clears names on a restart and the terminal title keeps the name, so a
name under this project's prefix that herdr does not find, held as the title
of exactly one live nameless agent, is renamed onto it (`herdr agent rename
<pane> <name>`, `OK rename <pane> <name>`) and read live. Two nameless agents
on one title are one session running twice: refused (`agent_duplicate`,
naming both panes), never renamed. So a spawn, restart or respawn refuses a
name a nameless live session's title holds, and never starts a second
process on its sid.

herdr names are global, so projects on one machine are told apart by cwd.
The lookup answers only for an agent whose cwd, symlinks resolved, is
in this project: its git common dir is the root's or a `children` repo's,
which covers unit worktrees, loop worktrees and children (a cwd in no repo:
under the root or a child). Another project's agent of the name is
`agent_foreign`, with its cwd, and every reader takes it as gone; it is never
renamed, ended or read. Every start (spawn, restart, kick-off) refuses while
another project's live agent is named or titled `<prefix>-*`, as init does.
A unit starts, and `taco end` scopes, by the workspace of the agent the
inventory header names, so a wait run from elsewhere spawns into the
project's own workspace.

`taco session <role> [--resume <sid>]`
- `<role>`: `executive`, `architect`, `smartest`, `smarter`, `common`, `quick`
  or `deploy`.
- stdout: one line of `claude` flags for that role (`--model --effort
  --permission-mode`, the executive's auto-compact), then `--session-id` with
  a new id (`--resume <sid>` under `--resume`), then one `--settings` JSON
  holding the role's style (`executive`, `architect`, a unit tier's
  `Concise`) and the hand start's temp env: `TMPDIR` and `CLAUDE_CODE_TMPDIR`
  both `${XDG_CACHE_HOME:-~/.cache}/taco/tmp/<sid8>` (the sid's first eight
  characters, as `taco spawn`'s), made by this command,
  and `PYTHONDONTWRITEBYTECODE=1`, as `taco spawn` gives its tabs. Claude
  Code applies that env to the session's own process (task outputs,
  scratchpad), its Bash and its subagents. A project's settings `env` cannot
  carry the two (Claude Code leaves them out), and a later `--settings`
  replaces this one, so put these flags last. A plain `claude` typed without
  them gets none of it. Exit 1 when `project.json` lacks a valid entry for
  it.

`taco spawn <unit> [<tier>] [--note <file>] [--cwd <root>] [--worktree] [--add-dir <dir>]... [--resume <sid> | --sid <sid>]`
- starts one unit session under herdr: the name `<prefix>-<unit>`, the tier's
  flags, the grant, the appended prompt and the kickoff as the system prompt's
  tail, then the block's skill as the first prompt (`/implement <unit>`, or
  `/settle <doc>`; a `child_harness` child keeps its `entry` and Begin line).
  Under `--resume`: when the unit's line already carries that sid and
  this spawn wrote no kickoff (none rendered, no `--note`), it restarts the
  session (`Your session was restarted: …`); any other resume hands the
  session its next unit, by the skill (or `entry`). Claude Code sends a resumed
  conversation's recorded system prompt, not the new one, so either prompt goes
  on: `This turn's kickoff is the file <path>: read it now and follow it.`, that
  the kickoff, coordinator and worktree in the system prompt may be an earlier
  unit's, then in short the coordinator's name, the final message's rule and,
  with `--worktree`, its rule (a prompt of about 890 characters was taken as a
  paste and its skill not run; one of about 600 was not).
- `<tier>` defaults to the first word of the block's `Tier:` line in the
  header's `doc=`.
- a tier whose `sessions.<tier>.headless` is true (absent true on `common` and `quick` in mode `auto`, else false; `taco
  check` refuses it on mode `plan` and on the executive and architect) starts
  headless: no `herdr agent start`, but `herdr pane run <pane> "claude -p
  --output-format stream-json --verbose --name <name> --session-id <sid>
  <the same flags> <first prompt> | tee -a
  <root>/work/scratch/stream-<unit>.jsonl"` in the new tab, so the pane
  shows the stream and the wait reads it; beside it `stream-<unit>.sh`, the
  send-back (`--resume <sid>`, the same flags, no appended prompt, its prompt
  read from `prompt-<unit>.md`), which every act line that prompts the unit
  names (Driver). herdr names no agent of it: the lookup by name answers from
  the unit line's pane (`herdr pane get`) and its taco log, `idle` once the
  run's last main event is a `SessionEnd`, else `working`, gone with the
  pane, so `taco end`, `taco status` and the spawn's own refusals read it as
  any unit. Any other spawn of the unit removes the stream.
- first, with a header `doc=`, the unit's block is read as `taco kickoff
  --check` reads it (the block's own lines, and the doc's `Commit prefix:`
  and step-log heading); each fault prints its `FAIL <unit> <check>: <why
  and the line to write>`, then `FAIL block pane=- sid=-: <unit> in <doc>
  does not read whole …`, exit 1, nothing made. A unit with no block whose
  id is a template's pass (`I.1` beside `I.n`) is refused so too. The wait's
  spawn prints the same FAIL lines and `REFUSED <unit>: …` once per the
  block's content and refusal, and spawns it once it reads whole.
- the kickoff: `work/scratch/kickoff-<unit>.md` as it is when it exists (a
  send-back or a resume), else rendered by `taco kickoff` from the header's
  `doc=`; a file rendered for another doc or another executive (its first
  line names them) is rendered again; `--note`'s text is appended.
- before anything is made: the checkout on its home branch (the one
  `taco exit` expects), holding no stray branch or remote, and level with its
  upstream after a fetch, else `FAIL precondition: <why>` in exit's words
  (`branch: HEAD is <b>, not main`, `branches: stray: <b>`), exit 2
  (skipped under `--resume`). The unit's tab gets `TACO_ROOT=<this root>`,
  so its commit and Stop read this inventory from a child or a worktree;
  `TMPDIR` and `CLAUDE_CODE_TMPDIR` both
  `${XDG_CACHE_HOME:-~/.cache}/taco/tmp/<sid8>`, the session's own folder
  named by its sid's first eight characters, short so a Unix socket a tool
  makes under it fits the 108-byte limit (Chromium's `SingletonSocket`, under
  Playwright, aborted at startup in a whole-sid folder)
  (a resume reuses its sid's), so its tools, tests, task outputs and
  scratchpad sit on disk, off `/tmp`, which is often a tmpfs; and
  `PYTHONDONTWRITEBYTECODE=1`, so a read-only session that imports a script
  writes no `__pycache__`. A unit's folder goes at its clean end (`taco exit
  --end` under a `doc=` header), a loop's sessions' at its teardown, and the
  rest by `taco tidy`, each within `taco tidy`'s bounds. Before it
  starts anything, spawn prints `WARN tmp: …` when the filesystem holding
  `/tmp` is 65 % used or more (boards failed at 80 %); `taco verify` prints
  the same line first. Then the porcelain's paths go to
  `work/scratch/baseline-<unit>.txt` (`baseline-<unit>-on-<account>.txt`
  under an account launcher: Which Claude account), the prefixes `taco exit
  --baseline` reads; a restart of the same session keeps its unit's.
- it starts lean: `--setting-sources project,local
  --strict-mcp-config` (and what it declares, `taco tools` below), with the user settings file's `autoMode`,
  `permissions`, `env` and `modelSettings` in the one `--settings` JSON. It
  leaves out what no harness session calls: `--disallowedTools
  AskUserQuestion,ScheduleWakeup,ReportFindings,ListAgents` (the executive
  keeps `ScheduleWakeup`, its wake for a wait on a clock), and
  `enableArtifact` false, `disableWorkflows` and `disableBundledSkills` true
  in that JSON; Agent, Skill, ToolSearch and the deferred tools stay. Every
  role but the executive caches at five minutes (`promptCacheTtl` `5m`); the executive, which sleeps in `taco wait`, keeps the hour. herdr
  types a start's argv into the pane's shell, so the JSON goes as a path: a
  0600 file under `$XDG_RUNTIME_DIR/taco` (tmpfs, not disk), never into the
  log, the terminal or shell history. Every `env` key goes in it, tokens
  included (none rides in an argument, so a deploying unit keeps them);
  `taco end` and `taco exit --end` delete the file. An MCP server's config
  goes the same way, as `mcp-<sid>.json` beside it.
- a session whose checkout binds no `taco hook log` in its
  `.claude/settings.json` or `settings.local.json` (a child on its own
  harness) gets the payload's `taco hook log` bindings, every event they log
  and nothing else (no guard, no gate), as `hooks` in that JSON, resumed or
  not. Claude Code adds them to the checkout's own hooks, whose files are left
  as they are; the log lands under the checkout's name, where `taco wait` and
  `taco exit` read the unit. A checkout that binds it gets none, so no session
  logs twice.
- the grant is `permissions.additionalDirectories` in that JSON: each
  `children` entry of the session's checkout that exists, at neither its root
  nor above it. The plan file goes to `plansDirectory`
  `work/scratch/plans` wherever the checkout ignores it (Claude Code asks
  for a write that leaves the cwd through a link, as a symlinked
  `~/.claude/plans` does, granted directory or not).
- under any header, `doc=` or not, it writes its own inventory line, `<cursor>` at its taco log's current size, replacing any line the
  unit had; a failed start puts back the line it had. Without `doc=` the line
  feeds only the Stop gate's live-unit skip; `wait`, `record` and the end
  check still need `doc=`.
- stdout: `OK spawn <name> pane= sid= repo= started= tier= kickoff=<file>
  baseline=<file>`, then, where the session declares any MCP server or
  plugin, ` tools=<loaded>` and ` unready=<name> (<why>); …`.
- the appended prompt: the coordinator sentence, the developer's
  Delegated-authority line when their settings carry one, and the readiness
  YAML's first line, `verdict:` with one
  fixed list (GREEN, LOCAL FIX, PARENT REQUIRED, EXTERNAL BLOCK, UNASSESSED).
- refuses, with nothing created: a live name, a seventh unit (`FAIL cap`), a
  herdr client and server that differ, a repo whose cwd another unit holds
  (`FAIL busy`), a unit already live (`FAIL busy … unit <u> is live as
  <agent> in pane <p>`, but for `--resume`), and a child's kickoff naming a path only this repo holds
  (exit 2). An inventory line whose agent herdr reports gone is stale:
  `stale <unit> <agent>: …` is printed and it does not refuse.
- `--cwd <root>`: a child unit's repo root (a `child_harness` child reads its
  kickoff from its `kickoff_dir` and is begun with its `entry`).
  `--worktree`: a parallel unit in its own linked worktree on
  `unit/<branch>/<slug>`. `--add-dir <dir>`: passed to claude, which loads that
  dir's skills (repeatable). `--resume <sid>`: resume that session in a new
  tab, as a restart or a hand-off (above). `--sid <sid>`: start under the id
  the caller generated and recorded (required for `kick-off` and `chain`). `--workspace <ws>`: `restart`'s loop
  workspace.

`taco tools`
- one line per MCP server and plugin Claude Code has for this project, on the
  account a new session starts on (User settings):
  `<name> · <kind> · <state>`, the name a `Tools:` line takes, the kind
  `connector` (claude.ai's), `user`, `local`, `project` (`.mcp.json`),
  `plugin`, or `other` (no config taco reads), the state `ready` or why not:
  a login or an approval it needs, a server that did not answer. It asks
  `claude mcp list`, whose health check starts each installed and approved
  server for a moment, and `claude plugin list` (about two seconds, 15 at
  most), and prints no config. Exit 0, or 1 when Claude Code did not answer.
- what a session declares: the MCP tools named in the project's own
  `.claude/agents/*.md` `tools:` and `.claude/skills/*/SKILL.md`
  `allowed-tools:` (a unit's and an architect's; one no installed server has
  is ignored), and the unit's `Tools:` line, its names comma-separated (a
  tool's `mcp__…` name does too). A name picks one: exact, else in any case,
  else the server with the longest start of a tool name; one that picks two
  loads neither, and is `unready=`. A session that declares nothing asks
  Claude Code nothing, and its flags are the lean start's to the byte.
- how it loads, exactly that and no other: a user, local or project server by
  its own config in the 0600 `--mcp-config` file, the strict flag kept; a
  plugin by `--plugin-dir`, its servers in that file; a connector, which only
  a start without the strict flag has, by `allowedMcpServers` holding the
  loaded servers alone, every other one in `deniedMcpServers`, and every
  name `.mcp.json` may hold in `disabledMcpjsonServers`, so no dialog asks.
- one not installed, not logged in, not approved or disabled is left out, and
  a server that did not answer or a plugin whose server needs a login is
  loaded as it is; a `claude` that fails leaves all out. No spawn stops: it
  is `unready=` on the OK line, a sentence in the kickoff (the appended prompt
  where the kickoff file was there already, or an architect's) and, on a
  `--resume` (a restarted architect's too), in the first prompt beside what is
  loaded now. A `.mcp.json`
  server that shares its name with a user-scope one is not loaded.

`taco spawn <start> architect|executive …`: each hand start as one
call, from the caller's checkout root. It takes the role's flags, its output
style and the grant, the caller's name from the inventory header and its pane
from `HERDR_PANE_ID`, and builds the start's own sentence 1 and first prompt
(the slash command, any instruction after it in the same prompt); the
appended prompt then carries the settings line, no readiness sentence. Every hand start
passes `--remote-control <name>`.
- `refresh architect <doc>`, which `taco wait` runs itself when a review is
  due (Driver, "The review and refresh"): `<prefix>-architect-r<n>`, `<n>` the
  header's `refresh=` plus 1, at the architect's flags in mode `auto` and
  style, `TACO_ROOT` set, sentence 1 naming the old executive and its pane,
  prompted `/architect review-and-refresh <doc> --old <name>`. Its line
  `review <name> <pane> <sid> <repo> <started> <phase> 0 - <cursor>` is written
  before the start. Refused: another doc, a unit line, a record to land, a
  hand-off under way, a third start of one refresh. Beside a `review` line it
  is the restart, the header's executive's alone: the standing architect's
  last screen is saved and its pane closed first, refused while it is
  working (but after a `STUCK`). A start that fails with its agent gone drops
  the line and, where the header has no `due=`, sets `due=asked`, so a review
  opened by hand holds spawns as a wait-started one does. `taco wait` starts
  none where the checkout's `.claude/skills/architect/SKILL.md` has no
  `review-and-refresh` mode: it prints `OK refresh skipped: …` once, clears
  `due=` and goes on.
- `refresh executive <doc>` needs a header naming its `doc=` (see below).
- `kick-off executive` and `refresh executive` refuse a doc with no
  `^signed-off: [0-9]` line, the executive's start check: `FAIL
  precondition: <doc> has no sign-off line: …`, naming the line to write
  (`signed-off: <YYYY-MM-DD> — <who>`), exit 2. `work/ledger.md`, a conductor's doc, needs
  none. `taco kickoff --check` reads no sign-off: it runs before one.
- `kick-off executive <doc> --sid <sid>` (the old kick-off):
  `<prefix>-executive-r0` under the sid the header records, prompted
  `/executive <doc>` with the plan's `Step:` line.
- `kick-off executive <doc>` with no `--sid`: the sid generated;
  a live previous executive ended, its last message saved to
  `work/scratch/last-<name>.txt`, only once its run closed (no unit line, its
  doc's executive row ticked; else `FAIL precondition`, exit 2), and only
  once `taco kickoff --check <doc>` passes (else its FAIL lines and `FAIL
  precondition`, exit 2); the new one
  at the role's flags, prompted `/executive <doc>`, no plan line and no
  reviewer sentence; then the header written: `# executive <name> <sid>
  started= progress= refresh=0 handoff=<caller|-> doc=<doc> base=<HEAD>`,
  `loop` lines kept. `refresh executive <doc>` under a header with `doc=`
  starts `<prefix>-executive-r<n+1>` (`<n>` the larger of `refresh=` and the
  header name's own `-r<k>`, which a claim keeps) and ends nobody: the header is rewritten
  before the start (name, sid, `started=`, `refresh=`, `doc=`, `cleared=0`,
  `takeover=<the old sid>`, the old executive and the review architect added
  to `handoff=`, `due=`, `reviews=`, `seen=` and the `review` line dropped, the
  loop lines and the rest kept) and put back when the start fails; the new
  one's `taco wait` ends each `handoff=` session once it is not working. From
  a review's architect it wants the doc and the ledger committed (`FAIL
  precondition`, exit 2). While a review is open only its architect or the
  header's executive may run it; run by the executive, that architect's pane is closed
  and a step-log line (`<name> starts with no review`) is committed with the
  doc and pushed first. A session that has handed over, or any other before the new one's first wait, is
  refused; so is one by the old executive that watches, until the new one is
  gone from herdr three minutes after the hand-off, or three hours old. One
  replaced so is named in `superseded=`, and its `taco wait` is refused.
  `taco wait` saves each
  `handoff=` session's last screen to `work/scratch/last-<name>.txt` before
  it ends it. A kick-off refuses an open previous run whether its executive
  is live or gone. A caller that is a nameless agent (a
  hand-launched architect) is renamed `<prefix>-caller-<pane>` (`OK rename
  …`), so `handoff=` names it. A kick-off header keeps the old
  header's pane entries in `handoff=`. once its new executive
  has started, a kick-off clears the previous run's scratch: the lineless
  `kickoff-*` and `baseline-*` (and, in each child's kickoff dir, those of
  the old doc's units), each `last-*.txt` but the old executive's, each
  `event-*.md`, each `sendback-*.md` and `pr-*.md` but a live loop's, and
  the `work/scratch/` brief the old doc's `Brief:` line names unless the new
  doc names it; a carried `handoff=` tab keeps its `event-handoff-` mark.
- a failed start's tab that no line names, and a `--resume`d unit's old
  tab, are added to the header's `handoff=` by pane, for `taco wait` to read
  and close; a failed executive start reads its own tab to
  `work/scratch/last-<pane>.txt` and closes it.
- `chain architect <run> --sid <sid>` (`ends.md` §4): `<prefix>-architect-<run>`
  under the sid the step log records, prompted the pointer to `<run>`'s brief
  in `build_order`.
- `restart architect|executive --cwd <loop root> --workspace <ws> --resume <sid>`
  (`loops.md` §8, the conductor's): in the loop's workspace and checkout, the loop's
  architect `<prefix>-<run>-architect` or its executive (the loop's header
  name), prompted to redo its resume step.
- `move executive`: the whole run onto the account a new session starts on
  now: the header's executive is ended (`OK end`), then each live unit whose
  line does not keep that account is ended, keeping its line, and resumed
  there by its own `--resume` (its sid, herdr name, line and baseline kept,
  the line then naming the account), and last the executive is resumed under
  its own name and sid, prompted to redo its resume step. It ends `OK move
  account=<a> executive=<name> units=<ids|->`, or `FAIL move … left=<ids>`
  when a unit's end or resume failed (that unit's lines above say why; the
  executive is resumed all the same). A unit herdr reports gone is left to
  `taco wait`'s `GONE`, whose act is the same resume; one herdr cannot be
  asked about is left on its account, `FAIL move <unit>: herdr: …`, and
  counted in `left=`. Refused (exit 2) where
  no account launcher marks the calling session (Which Claude account,
  above); refused (exit 1) from the executive's own session or pane, since a
  session cannot end itself inside its own call (the developer runs it from
  another pane), while a review is live, and while the run is paused (its
  resume starts each session on the active account).
- `pause executive`: the whole run stopped, to be resumed as it was: the
  header gains `paused=<time>`, the executive is ended, and each unit's
  session is ended with its line kept at phase `paused` (sid, herdr name and
  baseline kept). It ends `OK pause executive=<name> units=<ids|->`, or
  `FAIL pause … left=<ids>`. While paused nothing spawns (a unit's spawn is
  refused), `taco wait` prints `PAUSED <name> since=<time>` and exits, a
  paused line is never `GONE`, a conductor's wait reads a paused loop as no
  `GONE`, and `taco status` prints `PAUSED since=<time>` and each paused
  line with `last=paused sid=<sid>`. From the executive's own session or
  pane it ends the units in the call and the executive after it, by a
  detached `taco end` that runs once the call has exited (its lines in
  `work/scratch/pause-end.log`), after a `note:` line saying so; the header
  keeps its sid. Refused while a review is live; a second pause ends what is
  live again.
- `resume executive`: the mark cleared, each paused unit resumed by its own
  `--resume` (as `GONE`'s act), then the executive under its name and sid;
  `OK resume executive=<name> units=<ids|->`, or `FAIL resume … left=<ids>`
  (a left unit is the wait's `GONE`). Refused (exit 2) when the header has no
  `paused=`.
- On a conductor (a checkout with `loop` lines), `move`, `pause` and
  `resume` then run the same verb in each loop line's parent checkout, from
  the caller's pane (not that loop's executive), in the loop's workspace,
  each printing its own lines; a conductor's own refusal or failure stops
  before its loops.
- `update architect`: `taco update`'s session, `<prefix>-update`
  at the role's flags in the default style, prompted `/update`, with no
  executive header; as `onboard architect` (Install and first run, in full), a failed
  start's tab is read and closed. It refuses only once the manifest's
  `pending` is empty and `work/scratch/update.md` holds a `done` line, so a
  deleted record never stops a pending update's session.
- the sid: a start whose record names the sid first
  (`ends.md` §4) takes it as `--sid`, generated by the caller in the step that records
  it; any other start makes its own and prints it.
- `start-loop` starts its architect through the same start path.
- The start path (spawn, the hand starts, start-loop) answers Claude's
  folder-trust dialog when `agent start` answers `agent_not_ready` and the
  pane's cwd is the session's root: down, enter, then wait for the session the blocked start named. Any other
  screen is `FAIL agent-start`.

Both forms print `OK spawn <name> pane=<p> sid=<s> repo=<r> started=<ts>
tier=<t>`, or `FAIL <step> pane=<p> sid=<s>: <why>`, and press no key but the trust row above (the prompt then waits up to 15 s for Claude's input box) and, when herdr reports the first prompt stalled, Enter while it is still typed and the pane is at no dialog, for up to 15 s; the text goes once. Exit 0
spawned · 1 a step failed or it refused · 2 usage, nothing created.

`taco exit <unit> [--end] [--record] [--log <text>]` · `taco exit <PREFIX> <unit> <doc> [--root <R>] [--worktree] [--baseline <file>] [--expect <branch>] [--end <agent> <pane>]`
- `exit <unit>` needs a header naming its `doc=`: the agent, pane, checkout
  (the line's repo: this checkout, a child, or a `--worktree` of one) and
  baseline come from the unit's line, the doc and its `Commit prefix:` from
  the header; the line's repo is the unit's root (its block's `Session:`
  directory), so a child-only unit's exit needs no `--root`. The positional
  form parses as before; its `--root` is for a repo no unit runs in. `exit <unit>` and the
  Stop gate's end check expect the checkout's `run/<run>` branch in a loop's
  checkout, else `main`; `--expect` overrides.
- under a `doc=` header (either form) two more checks: `yaml`, a readiness
  YAML in `work/scratch/yaml-<unit>.md`, which the Stop gate saves from the
  unit's last message (never the transcript), printed `yaml=<file>`; and
  `review`, at a `(review point)` (or `(review point; <a note>)`), `/settle` or merge unit, the verifier's
  last `SubagentStop` in the unit's taco log since its line's `started`, with
  no later `SubagentStart` of that agent (an interim stop is not its report).
- the clean-exit checks on checkout `R` (default this one): `fetch`,
  `porcelain` (against `--baseline`), `branch` (`--expect`, default `main`),
  `level`, `branches`, `remotes`, `subject` (`<PREFIX> <unit>: `), `scope`,
  `board`. `branches` and `remotes` FAIL on a branch with work main lacks
  that no live loop or unit holds; `remotes` reads only `origin/run/` and
  `origin/unit/`, the branches a run pushes, so a branch the run never made
  (a cloud task's) holds no exit and no spawn. There is no tick check. Each reads the unit's own commits (subject
  `<PREFIX> <unit>:`), not HEAD's alone, so exit can be rerun after a record.
- `subject` FAILs only when a commit after the unit's newest one touches a
  path that is not a record path (`taco commit`'s list: the header's doc and
  its records file, the ledger and its records file, the build order,
  `work/scratch/asks/`), naming that commit and path. A unit with no commit
  passes it; `porcelain` reads its `Writes:` paths.
- before `porcelain`, the restore brings each record path the step's
  `Writes:` names up to HEAD on disk (a record's change waits at HEAD while
  the unit lives): in the Stop gate's end check always, in `taco exit` only
  while the unit's agent is not `working`.
- `porcelain`: every record path is the coordinator's unless the step's
  `Writes:` names it, and always beside a
  loop's merge unit `M-<run>`, whose `Writes:` names them as its record; a path inside
  `Writes:` (or one the unit committed) is `beyond baseline: <paths>`; any
  other is `not yours: end with the YAML and blocked_on: naming it: <paths>`.
- `scope` reads the `Writes:` list of `<doc>`'s `#### <unit>` block (§ Doc
  readers) and prints the unit's committed files it does not name as
  `outside=<files>`, for the executive to read against the YAML's
  `resolved:`: never a failure. A path names a file it is, or one under it,
  or, a bare upper-case word, its stem beside it (`README` names
  `README.md`); `<doc>` itself is the record. A merge commit's files are
  only those it changed against both parents, not what it merged in. A
  block with no line-start `Writes:` fails; so does a unit with no block of
  its own beside a template it is a pass of (``no block `#### I.1`: copy
  `#### I.n`'s lines under `#### I.1 <title>`, with its own tick line``).
  The baseline file holds a path or a `git status --porcelain` line each.
- `board` finds a full green run on the tree as it stands (the work tree as
  `git add -A` would stage it: HEAD's tree when clean; one function with
  `taco verify`'s run id and `taco commit`) in `work/scratch/verify.log`
  (run ids end in the tree; `taco verify` logs each stage's exit, not its
  result line, so every declared stage must be logged with exit 0 and no
  `SKIP`), and otherwise runs `taco verify` in process; not while another
  check fails. When every commit after the unit's newest touches record
  paths only, a green run on that commit's tree also passes; a unit with no
  commit has no board check. A child `child_harness` lists (its own harness, no
  `project.json`) is boarded like any root, by its `child_harness.<n>.board`
  run at its root (`taco verify --root <child>`): a green run on its tree in
  its own `work/scratch/verify.log`, else that command run now.
- `--end <agent> <pane>`, only when nothing failed: lands a `--worktree` unit
  (fast-forward merge, push), ends the session, removes the worktree and its
  branch, deletes the unit's kickoff files and the session's runtime settings
  file. Under a `doc=` header it also deletes the unit's line and baseline,
  removes the session's temp folder within `taco tidy`'s bounds (its line,
  `tmp …`, before the `OK` line) and sets the header's `progress=`; under
  today's header the line is the caller's.
- Under a `doc=` header a clean `--end` first writes
  `work/scratch/record-<unit>.args` (`<unit>`, `--outside <paths>`, `--sid
  <the line's session>`, `--log <text>`), with `--record` or without it, so
  the ended unit's record is pending: the wait's retry records it, and
  neither the wait nor `taco next` offers the unit again. A failed end
  removes it.
- `--record`, after a clean `--end`: `taco record <unit>` at once from that
  file; `--log <text>` (with `--end`) is the record's `--log`.
- stdout: `FAIL <check>: <why>` per failed check, `outside=…` when any,
  `yaml=…`, `files=<the unit's committed files>`, then `OK exit <unit>` (with
  `--end`, `[landed=<sha>] ended=<agent>`, then record's line) or `FAIL exit
  <unit>: <n> failed`. A passing check prints nothing. Exit 0 passed (and
  ended) · 1 a check or a `--end` step failed · 2 usage.

`taco commit -m <subject> [-m <body>]... <path>...`
- the unit's closing call: `git add -A` and `git commit` of the paths by name,
  then the full board on that commit (a green full run on the tree as it
  stands in `verify.log`, exit's key, is reused, else `taco verify` in
  process), and the branch
  pushed only when green. A `unit/…` branch pushes nothing, nor does a repo
  with no `origin` remote (a new project's: `OK commit <sha> · <board line>
  · not pushed (no origin)`, exit 0). With nothing to
  commit in the paths, HEAD is the commit when its subject is the `-m`
  subject (a commit made unpushed or unboarded), else usage; in a unit's
  session the subject read is the unit's newest commit's, which a record
  commit may have put below HEAD.
- where nothing can board the checkout (no `project.json` there or above,
  and no coordinating project's `child_harness.<n>.board` names it), refused
  before `git add`, exit 2, nothing done, naming `git -C <repo> commit` and
  `git -C <repo> push` as the route.
- a record commit, every path under `work/`, boards with the fast stages
  (`taco verify --fast`) and its board line
  begins `board --fast (every path under work/):`; not in a unit's session,
  whose end check needs a full run on its tree. Any other path: the full
  board.
- in a review architect's session (the `review` line's pane, `TACO_ROOT`'s
  inventory when set) a path that is not the header's doc or
  `work/ledger.md` (in a loop, the doc alone) is refused, exit 2, nothing
  done; its subject is free; after its hand-off every path is.
- in a unit's session (the line holding `HERDR_PANE_ID` under a `doc=`
  header, in the inventory of `TACO_ROOT` when spawn set it, else this
  root's) a subject that is not `<PREFIX> <unit>: …` is refused, exit 2,
  in the unit's root and the doc's checkout; in another child its
  `Writes:` names, the subject is `<that child's children name> <unit>: …`;
  nothing done; so is a path that is or holds a records file
  (`*.records.jsonl`, a folder's files expanded): `<file> is taco's record`.
  A record path (below) the unit's `Writes:` names, its doc as a rule, is
  committed as a record's writer commits: HEAD read once, the record commits
  that landed since the file's last other commit restored onto the disk, the
  paths added to a temporary index read from that HEAD, `commit-tree`, and
  `update-ref` only while the branch is still there, then the main index
  entries set to the commit; so a record landing meanwhile is kept, never
  reverted. A moved branch or a held lock starts again, and `git add` and
  `git commit` of any other commit wait out a held `index.lock`, at most 20
  tries 100 ms apart.
- at a review point (the unit's block marked `(review point)`, or a
  `/settle` unit) the commit is made and boarded, and pushed only once the
  unit's taco log holds the verifier's `SubagentStop`: before it, `OK commit
  <sha7> · <board line> · not pushed: <unit> is a review point …; once the
  review passes, the next taco commit pushes it`, exit 0.
- beside a live unit (a unit line naming this checkout's repo whose agent
  herdr does not report gone) from any pane but that unit's own, a unit owns
  its `Writes:`: a commit whose every path is a record path the unit's
  `Writes:` does not name lands as any commit does (the unit's staged files
  stay staged and out of it); else refused, exit 2, nothing done: `unit <u>
  is live in <repo>: its exit wants its commit last; …`, or for a record
  path its `Writes:` names, `… its Writes: names <path>: taco record --note
  "<text>" lands a step-log line beside it; any other edit of it waits for
  the unit's exit`. The record paths: the header's doc and its records file,
  `work/ledger.md` and `work/ledger.records.jsonl`, the build order
  (`build_order`) and files under `work/scratch/asks/`. The git commit guard
  names no paths, so it refuses any `git commit` beside a live unit; a
  review architect's live line refuses every other session's commit.
- stdout: `OK commit <sha7> · <the board's result line> · pushed <branch>`,
  or verify's red rows and excerpts (which name the failing test and the kept
  log), then `FAIL board: <verify's FAIL line>` and `FAIL commit <sha7>:
  committed, not pushed`.
  Exit 0 · 1 · 2.

`taco record <unit> [--evidence <ids>] [--log <text>] [--outside <paths>] [--sid <id>]` · `taco record <unit> --again [--log "<why>"]` · `taco record --note "<text>"`
- `--again`: the one way to run a recorded or pending unit again. Refused
  (exit 2) while the unit is live; under the record's lock (held: `FAIL
  record: a record of <unit> is running`, exit 1, nothing done). With the
  unit's record pending and not landed: removes its args file and saved
  YAML, commits nothing. With it landed and its disk step waiting on a live
  unit: `the record of <unit> is still finishing: its disk step waits on
  <unit>; --again after it lands`, exit 2, nothing done. With it landed (its
  tail finished first) or recorded long since: a record of its own, its args
  file `<unit> --again --at <stamp> [--log <why>]`, one commit by the writer
  from HEAD's version (the tick back to `- [ ] \`evidence:\``, `- <date> ·
  <unit> · run again[; <why>]`, a records line with verdict `AGAIN` and
  `log` the why, the dropped run's line kept; subject `Step log: <unit> run
  again`, trailer `Taco-Record: <unit>@<at> again`), then the tail (no
  `cleared=`, `due=` or `base=`); a kill is finished by the retry. A row
  unticked with nothing pending is refused (exit 2): the wait spawns it as it
  stands. stdout `OK again <unit>: its record dropped; taco wait spawns it`
  (with ` (commit=<sha>)` after a commit). The wait's next pass spawns the
  row.
- `--note`, alone: the executive's own step-log line `- <date> · <text>`,
  one line, at the done line's place, committed alone by the record's writer
  from HEAD's version (`Step log: <text cut at 60 characters>`, trailer
  `Taco-Record: note@<at>`), so beside a live unit whose `Writes:` names the
  doc its uncommitted edits stay out of it; the disk then gets the line
  unless such a unit is live (its own `taco commit` of the doc, or the next
  record after its exit, restores it); pushed. stdout `OK record --note
  commit=<sha> · pushed <branch>[; the disk waits for <unit>, …]`. Exit 0 ·
  1 a commit or push failed · 2 usage.
- needs a header naming its `doc=`; refuses (exit 2) while the unit itself
  is live (its line stands, its agent not gone) or a review is, and a ticked
  or unknown unit. Beside another live unit it records: its commit is built
  from HEAD's version, and its disk step waits while that unit's `Writes:`
  names the doc. A unit with no `work/scratch/yaml-<unit>.md` and no
  `--evidence` is refused and leaves nothing pending. An executive or
  developer row is refused with `<id> is the executive's row: tick it by hand
  in the close-out commit (ends.md §3; in a loop, loops.md §5)`.
- the tick, ids only: the board run ids, decision ids and commit
  shas of the saved YAML's `checks:` and `resolved:` (or `--evidence`),
  then each of the unit's own commits (by subject, in its own repo) not among
  them, as `- [x] \`evidence:\` <id> · <id>…`. An all-digit or all-letter word
  is a sha only when it names one of those commits; the same holds for what
  clears a GREEN.
- the done line after the step log section's last non-blank line (never
  inside a fence or a wrapped entry): `- <date> · <unit> · done at <sha>[ in
  <child>][; run=<id>][; findings=<n>][; outside=<paths>][; <--log text>]`,
  `<sha>` the unit's last commit in its own repo (a child-only unit's in the
  child, named ` in <child>`), else the first sha cited that is a commit
  there; `run=` the newest of the cited runs and the board run logged for
  that commit's tree.
- the records line, one JSON line appended to the doc's records file (the
  doc's path with `-implementation.md`, else `.md`, cut, then
  `.records.jsonl`), its keys in this order: `v` (1), `unit`, `at`,
  `verdict`, `sha`, `repo`, `session` (`--sid`), `commits`, `run`,
  `evidence`, `findings` (`[{"what", "route"}]`, from the YAML's
  `findings:` items `route <1-4>: <what>`), `resolved` (the YAML's text),
  `outside`, `log`, `yaml` (the readiness YAML whole); a list is never null.
- the phase's `Refresh:` line becomes `Refreshed: <date>` once each of its
  blocks is ticked; at a review point the header's `base=` (a
  child-only unit's `base-<child>=`) becomes the unit's commit.
- commits the doc and its records file, `Step log: <unit> done at <sha>[ in <child>]; <next|none> next`,
  pushes, sets `progress=`, and removes the saved YAML (the records line
  keeps it). The ledger is not touched.
- with the tick, the header's `cleared=` (absent is 0) is one up, and `due=` is
  set when this clear makes a review due (Driver, "The review and refresh").
- stdout: `OK record <unit> commit=<sha> next=<unit|none> · taco log <unit>`,
  or `FAIL commit|push: …`. Exit 0 · 1 · 2.

`taco log <unit>`
- reads the header's doc's records file and prints each record of `<unit>`,
  oldest first: `<unit> <verdict> at=<at> sha=<sha>[ repo=<repo>] run=<run>
  evidence=<id>,<id>…` (a verdict of `""`, a record by `--evidence`, is
  `-`); then the readiness YAML whole; then `subagent <type> <id> <t>` per
  subagent stop (`SubagentStop`, kind `event`) in the unit's taco log, found
  by `session` and the repo (none when either is gone). The log holds no
  subagent's report.
- `no record of <unit> in <file>` (an absent file too), or `FAIL <file>: line
  <n> is not a records line` (bad JSON or an unknown `v`). Exit 0 printed · 1
  no record or a bad line · 2 usage.

`taco findings [<unit>]`
- every finding of every record (or of `<unit>`'s), in file order: `<unit>#<n>
  · route <r> · <what>`, `<n>` its place in that record's list, then `<k>
  finding(s) in <m> record(s)`. An absent file prints `0 finding(s) in 0
  record(s) (no <file>)`. Exit 0 printed · 1 a bad line (as `log`) · 2 usage.

`taco end [--scope <prefix>-<run> | --child <key>] <agent> <pane>`
- a SIGTERM to the session's own process and, once it has exited (10 s at
  most, the `SessionEnd` hook's timeout), the pane close, then a check that
  the session is gone (herdr no longer knows the agent and its process has
  exited, within 20 s). A pane closed while the session still ran killed its
  `SessionEnd` hook before it wrote. It acts only on
  a session in this checkout's scope, a loop's (`--scope`, from `main`) or a
  coordinated child's idle session (`--child`, from `main`). First it
  waits while the pane's input box holds an unsent draft changed within 5
  minutes (the developer typing there; harness-parent ship H.4), printing
  once `WAIT draft pane=<pane>: …` with the why: until the box is empty
  (sent or cleared) or the draft has stood unchanged 5 minutes. herdr
  exposes no input field nor its change time, so the visible screen is read
  (the `❯` row under a rule, to the next rule; the empty box's `Try "…"`
  hint is no draft) and a draft first seen counts as just changed. The same
  wait holds a review architect's pane close (`spawn refresh …`, a fresh
  executive's `endReview`) and a `handoff=` pane's close, so it covers the
  refresh, pause, move, a held or stuck unit's restart and an exit. It types
  nothing into the pane and presses no key, so no dialog
  stops it or takes its keys: a plan dialog is not approved, and a session
  with background work ends with that work stopped. Claude Code still runs
  its `SessionEnd` hooks and keeps the transcript, so `--resume` of the sid
  works.
- once ended, the session's runtime settings file goes (its sid read from
  the session's own command line, else from its inventory line or the
  header's for an executive), an architect's included, and so does the unit
  line naming the agent (a review's line stays the review's), so no wait
  reports a unit ended on purpose `GONE`.
- stdout: `OK end <agent> pane=<pane>`, or `FAIL <step>: <why>`. Exit 0 ended ·
  1 a step failed or the session is out of scope · 2 usage, nothing sent.

`taco stop needs-human <reason>` · `taco stop unresolved-context <query>`
- declares a stop the Stop gate honours once, bound to the tree it was declared
  on (`needs-human`: a credential, paid call, money value or decision only the
  developer holds; `unresolved-context`: a fact the look-up route could not
  resolve). It writes `work/scratch/.stop-reason`. stdout: the `STOP:` line for
  the final message. It is not a way out of a red board. Exit 0 declared ·
  1 not written · 2 usage.

`taco start-loop <run> <conductor> [--child <name>]...` · `taco start-loop --paths <run> [--child <name>]...`
- starts the parallel loop for a build-order run from the conductor's checkout
  on `main`: the worktrees on `run/<run>`, a tab, the architect, the pointer
  prompt. Every refusal (exit 2) comes before anything is made: a bad run id
  or child entry, three live loops (`loop` lines and `run/<run>` worktrees),
  an existing run directory or `run/<run>`, a named repo off `main`, dirty or
  not level with `origin/main`, the row neither `planned` nor `running` on
  `origin/main`, a live architect name, herdr's client and server differing.
- a `planned` row is first set `running` with its doc cell (where the table
  has one) and a change-log line (loops.md §2), committed by
  name (`Build order: row <run> running (taco start-loop)`) and pushed on
  `main`, so the branch is cut from it: `OK row <run> running commit=<sha>`.
  A later failed step leaves that row `running`, named in `left:`.
- the parent checkout's and each child worktree's `run/<run>` is pushed with `-u` as it is made, so a
  loop unit's spawn there finds an upstream; teardown deletes it.
- after the start it appends the `loop` line, `loop <run> <ws> <run dir>
  <children|-> -`.
- the architect `<prefix>-<run>-architect` starts through `taco spawn`'s start
  path: the architect's flags and style, the grant (each `--child` worktree
  and the plans dir), `--remote-control`, and the loop's sentence 1.
- `--paths` prints the layout: `dir <run dir>`, then `<path> <repo>` per repo.
- stdout: `OK start-loop <run> ws=<id> dir=<run dir> architect=<name>
  sid=<sid> children=<a,b|->`, or `FAIL <step>: <why> (left: <what>; run
  taco teardown <run> --undo …)`, exit 1. Exit 0 started · 1 a step failed ·
  2 refused or usage, nothing made.

`taco teardown <run> [--undo [--child <name>]...]`
- removes a loop: every checkout clean, each pull request MERGED (not under
  `--undo`), the sessions ended by `taco end --scope`, the worktrees, the run
  directory and the branches (local and on origin) removed, and the `loop`
  line deleted from the inventory. It refuses anything in the run directory
  outside the layout, and stops at the first failed step. The parent
  worktree goes by `herdr worktree remove --workspace <ws>`, and by `git
  worktree remove` when herdr answers `workspace_not_found` (the developer
  closed the loop's workspace). `taco wait` runs it on `MERGED <run>`.
- the run's close: last, the temp folder of every session whose taco log
  names a root in the run directory goes, within `taco tidy`'s bounds read
  in this checkout, with `taco tidy`'s line before the `OK` line.
- `--undo` is for a failed start before any loop line: no MERGED check, `-D` for
  a branch never pushed; `--child <name>` (repeatable) names a `--child` the
  start was given, with `--undo` only.
- stdout: `OK teardown <run>`, or `FAIL <step>: <why>` (exit 1); a usage
  error, a refusal or a missing tool, exit 2, nothing done.

`taco tidy`
- run by hand, from anywhere: removes the session temp folders under
  `${XDG_CACHE_HOME:-~/.cache}/taco/tmp` that nothing in has changed for 10
  days (the developer's age, systemd's own for `/tmp`). The bounds, each a
  check, shared with `taco exit --end` and `taco teardown` (which skip the
  age): a real folder named by a session id or its first eight characters (not a link, not the shared
  `claude-<uid>/` from before the per-session folders); no running process
  has an env value or its cwd in it, or the session's id in its argv (a hand
  start's env comes from its settings, which `/proc` does not show; read
  from `/proc`); no inventory of the
  project its taco log names (its children's and loops' too) holds the sid,
  so a live, held or paused session keeps its files; no doc under that
  project's `work/` (but `work/scratch/`) names the session (its id's first
  eight characters). A folder no log names goes only when empty; one whose
  project is gone stays.
- stdout: one line, `tmp <dir>: removed <sid> (<size>), …; kept <sid>
  (<why>), …[; <n> used within 10 days]`, `none` for an empty list, ten
  names then `and <n> more`; a folder kept by its age alone is counted, not
  named.
  Exit 0 · 2 usage.

`taco watch` is removed with `--skip` and `--seen`:
`taco wait` reads the loops (Driver), each event once by the loop
line's `<seen>`.

### Corpus

`taco describe --route <doc-key|file> | --span <id> | --ask <words> | --gaps [<file|dir>]`
- exactly one of the four flags, and its argument (`--ask` takes several
  words, quoted or not). Otherwise `taco describe: exactly one of --route, --span,
  --ask, --gaps` or `taco describe: needs a target`, exit 2.
- `--route`: a header line `<file> · <n> spans · corpus rev <n>`, then one line
  per span of the document: `  <id>  <file>:<line>  <load>  | skip: <skip>`.
- `--span`: a header `<id> · <file>:<first>-<last> · class <class> · corpus rev
  <n>`, then `claim:`, `areas:`, `load:`, `skip:` and `owns:` lines, `---` and
  the body. A stale span adds warning lines. No closing status line. An unknown
  span: `taco describe: no span `<id>` in docs/spec-lock.json`, exit 2.
- `--ask`: per candidate in the lock, `docs/decisions.md` and
  `work/ledger.md` holding every word in any order, `<id> · span ·
  <file>:<line>` and an indented `claim:` line, then `status: <n> candidate(s)
  · located, not verified — read one with taco describe --span <id>`. Where
  none holds every word, the candidates holding the most, more than half of
  them, stand, the status naming `each holding <k> of the <n> words`. No hit:
  `no match for '<words>'`, exit 1.
- `--gaps`: one line per gap marker, `<file>:<line> <key> <text>`, then
  `status: <n> gap(s)`; default every file `docs/toc.md` lists.
- where `project.json`'s `corpus` is a path (a child's link to its parent), it
  reads the corpus there (the corpus link).
- exit 0 resolved (`--ask`: a hit) · 1 `--ask` found nothing · 2 usage, or no
  such document or span.

`taco corpus [--check | --refresh-mirrors [<span-id>...] | --retire <old>=<new>...]`
- the one call after any corpus edit: it regenerates `docs/spec-lock.json`,
  resolves every citation (the corpus, plus `CLAUDE.md`, `harness-spec.md`,
  `docs/decisions.md` and the build order `project.json`'s `build_order` names,
  where present) and runs the form gates. A heading cited by its quoted text
  in a named file (`` `REFERENCE.md` section "<heading>" ``, or `§ "<heading>"`)
  must be a heading of that file, read beside the citing file or at the
  root: `quoted heading "<heading>" is no heading in <file>`; not in
  `docs/decisions.md`, dated history, whose quoted heading may since have moved.
- `--check` writes nothing; it is the board's `corpus` stage.
  `--refresh-mirrors` and `--retire` are the lock's two other modes, followed
  by the same checks.
- it writes no `*-toc.md`, no per-document `rev` or `spans`, and no `generated`
  date, and has no Protected structure gate.
- with no input change it writes nothing, not even its log, and says so:
  `OK corpus rev=<n> unchanged`. `--check` writes no log either.
- stdout: findings, then `OK corpus rev=<n>` (`OK corpus` under `--check`) or
  `FAIL corpus: <n> findings`.
- `--help` holds the list of what is not a citation.

### Doc readers

One reader reads a run doc for every command (`next`, `kickoff`, `exit`,
`record`, `spawn`, `wait`):
- a block is a `#### <id> <title>` heading outside a code fence, to its
  first tick line (`- [ ] `, `- [x] `, `- [X] ` at column 0 outside a
  fence) or the next `##`/`###` heading outside a fence. A fence hides
  headings and tick lines only: a field inside one is still the block's.
  A fence is CommonMark's: three or more backticks or tildes after at most
  three spaces (a backtick run's info string holds no backtick, so inline
  code that opens a line is none), closed by a bare run of its character
  at least as long.
- a field (`Tier:`, `Session:`, `Writes:`, `Done:`, `Tools:`) is read at a
  line's start, as `Name:`, `- Name:` or `- **Name:**` (or `**Name:**`); a
  line that starts with one carries more after ` · ` (`Tier: common ·
  Entry: T.1 ticked.`). A field is one line; one mid-line is not read.
  `Tier:` and `Session:` take their first word, stripped of backticks, bold,
  `·` and a final `.` (`` - **Session:** `/settle`. `` reads `/settle`).
- a template is a block whose id ends `.n`, `.k` or `.x` (`I.n`, `G.k`): the
  form of its passes, each written as a block of its own (`#### I.1`). No
  command names, starts or ticks it, and its `Entry:` is not read.
- `Writes:` is a list: items split at `;` and `,` outside parentheses and
  braces. A token (backticks, a trailing `.:` and `'s` stripped) is a path
  when it holds a `/`, has a file extension or is a bare upper-case stem
  (`README`); `this doc` is the doc; a token holding `<` and every other
  word is a note. A path with `(…)` after it names the paths inside under
  it (`../kid/ (a.go, tests)` names `../kid/a.go`; `tests` is a note), or,
  with none inside, all of it. Brace lists expand (`src/{a,b}.ts`). A path
  resolves from the doc's checkout (`../`, `~/`, absolute) and through
  symlinks; one naming a repo root names everything in it.

`taco kickoff <unit> [<doc>] [--cwd <root>] [--worktree]`
- `<doc>` defaults to the header's `doc=`. Prints the kickoff: one sentence
  (the skill, the unit, the doc, the checkout and branch, the coordinator's
  name: `Session:` defaulted); the plan-first line when the tier's mode
  is `plan`; the commit sentence (the doc's `Commit prefix:`, by name, tick
  nothing, the full board's line on the last commit, `taco commit`'s
  standing while the tree is unchanged since it, not the next unit); the review
  line (`Review base <base=>`, under `--cwd <child>` the header's
  `base-<child>=`, else that checkout's HEAD, for a `(review point)`, `/settle`
  or merge unit `M-<run>`, else "not a review point"; in a child, a second
  line asks for the verifier run `taco exit`'s `review` check reads); the readiness YAML's file, or, in a checkout without
  `.claude/skills/settle/references/readiness-report.md` (a child on its own
  harness), its seven keys in the line itself; the scratch place, the
  unit's root's `work/scratch/`; then the block verbatim. The doc and each
  harness file are named by a path that opens from the unit's root, the
  block's `Session:` directory.
  What `CLAUDE.md` and spawn's appended prompt say is not repeated.
  `--cwd` and `--worktree` give the child and parallel variants.

`taco kickoff --check [<doc>]`
- the doc: a `Commit prefix:` line, the one `taco exit` reads, bare,
  backticked, bulleted or bold (`Commit prefix: CO`, ``- **Commit prefix:**
  `CO <unit>: …` ``), its prefix one exit takes, `^[A-Z][A-Za-z0-9-]*$`
  (`P155r3`) or a child's name `^[a-z][a-z0-9]{0,11}$` (`FAIL doc prefix`); at least one `#### <id> <title>` block (`FAIL doc blocks`); no
  heading at another depth whose first word is an id (`### X.1 …`) or which
  is marked `(the executive)` (`FAIL doc heading`); a `## … Step log`
  heading, where `taco record` writes (`FAIL doc step-log`); each block id a
  step id and none twice (`FAIL <id> id`); each `Parallel:` and `Serial:`
  line names only this doc's block ids (`FAIL doc parallel|serial: \`<the
  line>\` …`); no unticked block's `Entry:` or `Depends on:` names a
  row after its own, which `taco next` would hold it behind forever
  (`FAIL <id> entry: \`<the line>\` names <row>, a row after <id>…`).
- no gate in words in an unticked row (`FAIL <id> gate: \`<the line>\`
  …: <the line to write>`), on every tier. An `Entry:` or `Depends on:`
  clause runs to its first sentence end (`. ` or a final `.`), ` · ` or a
  `**Name:**`, the words after it a note; its parts, split at `;`, `,` and
  `and`, are each `none` (`none`, `nothing`, `signed off`), a row (`<id>
  ticked` or `<id>`, a block of the doc, in backticks or brackets or not),
  `ask <id> answered`, `run <run> merged` or `findings resolved`. Any other
  part (an id no block has, words, an `or`) FAILs `\`<the line>\` holds
  nothing taco reads: write \`Entry: <condition>; …\` with each condition
  one of: <id> ticked, ask <id> answered, run <run> merged, findings
  resolved, none`. An `OPEN` line in a block FAILs, and so does one outside
  every block that names a deploy unit, and a `(hold: the developer)` row
  (`write it \`(developer row)\``).
- every unticked unit block: a line-start `Writes:` and `Done:`, a tick line (`- [x]` or `- [X]` is
  ticked), a `Tier:` that is a unit tier (smartest, smarter, common, quick,
  deploy) and that `sessions` holds, a `deploy` tier only where the unit's
  repo's `CLAUDE.md` has a `Deploy:` line naming a command in backticks
  other than `taco verify` (`FAIL <id> tier`, which spawn refuses too), a session name `<prefix>-<id>` of at
  most 32 characters (`FAIL <id> name`); a `Session:` directory that
  exists and is this doc's checkout or a `children` root (`FAIL <id>
  session`); every backticked path existing from
  the unit's root (that directory, else the doc's checkout), where a path is a token holding a `/` whose first part is
  a folder of this repo, off the `Writes:` and `Done:` lines and not a ref
  git resolves (`origin/main`, `os/exec` and a new file are not paths);
  each phase's last unit and every `/settle` unit marked `(review point)`, or
  with a note after it, `(review point; …)` or `(review point, …)`; no unticked
  heading that says review point in any other form (`FAIL <id> review-point`); a
  phase with a `Refresh:` line closed by a `/settle` unit.
- stdout: `FAIL <unit> <check>: <why>: <the line to write>` per miss (exit
  1), else `OK kickoff --check blocks=<n>`; `WARN <unit> tools: <name>
  (<why>)` per declared MCP server or plugin that is not ready, which changes
  no exit.

`taco next [<doc>]` · `taco next --run`
- units are serial within a repo, and units of different repos run at once
  (ends.md: one live unit per repo, not one in all). A unit row (a
  non-blocking developer row skipped) is `NEXT <unit> tier=<t>` when no
  earlier unticked row writes a repo it writes (else `WAIT <unit>: after
  <row>`), its `Entry:` and `Depends on:` conditions (on the `Tier:` line or
  their own, read as `kickoff --check` reads them) hold no more whatever its
  repos: each row ticked (`WAIT <unit>: Entry: <row> is not ticked`), each
  ask's `work/scratch/asks/<id>.md` in the doc's checkout holding a line
  starting `answer ` (`WAIT <unit>: ask <id> is not answered`), each run's
  row in the build order at `origin/main` reading `closed` (`WAIT <unit>:
  run <run> is not merged`), and for `findings resolved` no line `F<n> ·
  <what> · route 1|2 · <outcome>` (bulleted or not, its wrap read with it)
  whose outcome is missing or starts with `open` or `queued` (any other
  outcome has closed it), and whose outcome's first row id (`queued for C.2`)
  is not a ticked row, so a finding closes where the unit it is routed to is
  recorded (`WAIT <unit>: findings F<n>, … are open`); no
  unanswered ask's first line `ask <id> … blocks=<ids>` names it (`WAIT
  <unit>: ask <id> is not answered`);
  so are the rows a `Serial:` line puts before it (`WAIT <unit>: Serial: <row>
  is not ticked`), and no live line holds one of its
  repos (`WAIT <unit>: unit <u> is live in <repo>`). A unit with a
  `work/scratch/record-<unit>.args` is `WAIT <unit>: its record is pending:
  taco wait finishes it, or taco record <unit> --again`, as the wait skips
  it (`taco status` prints the same line); a ticked row whose args file is a
  run again's is that unit's pending row, not done. A template is no row,
  and each unticked hold row (`(hold: <who>)` in its heading) is `AWAIT
  <row>: <who>`, holding only the rows whose `Entry:` names it. Its repos: this one and
  each repo a path of its `Writes:` list lies in, a `children` repo by its
  name however many folders up; a child-only unit's, the child alone,
  printed `NEXT <unit> tier=<t> cwd=<child root>`. The unit's root is its
  `Session:` directory when the block names one (this checkout or a
  `children` root; `Writes:` then resolves from it), else the child it is
  child-only in, else this checkout. A unit is child-only when
  every path of its `Writes:` list lies in one `children` repo and no note
  stands in it (`../kid (main.go, README.md)`). A note word, a path here
  (`this doc` among them) or elsewhere, or a second child keeps it a parent
  unit: a false parent verdict only serializes. The first unticked row may instead be `CLOSEOUT <id>` for the
  doc's last executive row (`(the executive)`, `(the executive;` or
  `(the executive,`), `ACT <id>` for an executive row before it,
  `HUMAN <id>` for a blocking developer row (`(developer row…)` or
  `(…the developer's row…)`, or a block whose `Session:` is the developer;
  `non-blocking` in its heading skips it), `GROUP <ids>`
  when a `Parallel:` line names it and every id it names is a block of the
  doc (`Parallel: none.` is no group). Such a row, first or later, holds every
  row after it (`WAIT <unit>: after <that row>`). A row that would be
  `NEXT` but for a gate in words is `HOLD <unit>: <kickoff --check's gate
  FAIL text>`, on every tier. Exit 1 when every line is `WAIT` or `AWAIT`.
- `--run`: `## Runs` of `build_order`, read by header name, columns in any
  order (one reader, also start-loop's row check and wait's loop start):
  `START <run> loop` or `START <run> serial` (its brief's Entry line carries
  the `serial` mark) for a `planned` row whose `after` rows are `closed` and,
  where its brief asks for `` `go: ``, whose
  Entry line (`**Entry:**`, `Entry:`, bulleted) carries `go: <date>`; `WAIT
  <run>: <why>` else. A run's brief is the section under the heading
  its `brief` cell names, else that cell's text, else the section under the
  heading that starts with the run's id (`### <run> — …`); a planned row
  with none is `WAIT <run>: no brief`, never START. A table with no
  `run` or `status` column is usage. `taco wait` starts only `START … loop`
  rows as loops.
- exit 0 something startable, 1 nothing, 2 usage.

### Driver

`taco wait [<doc>] [--timeout <s>] · taco wait --refresh`
- drives the header's `doc=` until something needs a session; the
  coordinating session holds it as a Bash `run_in_background` call, its exit
  is the wake, and running it again is the only re-arm. `<doc>` fills a
  header that names none (`doc=`, `base=` HEAD, and `base-<child>=` each
  `children` repo's HEAD); another doc is usage. It acts
  only under a header naming its `doc=`.
- run from a session (`CLAUDE_CODE_SESSION_ID`, a UUID) on a
  herdr pane (`HERDR_PANE_ID`) whose sid the header does not hold (an
  executive the developer started, `/executive conduct` among them), the
  wait first makes the header that session's: `OK claim <name> sid=<sid>
  pane=<p> (was <old|->)`, the name, sid and `progress=` set, or with no
  header one written (`started=` and `progress=` now, `refresh=0`,
  `handoff=-`, other lines kept). A nameless caller is renamed the header's
  name when that session is gone, `<prefix>-executive-r0` with no header,
  else `<prefix>-executive-r<n+1>` (`<n>` as for `spawn refresh executive`;
  `refresh=` set), and the live
  predecessor goes into `handoff=`. Refused, `FAIL wait: …` exit 1: a
  session `handoff=` names, a unit's session, a unit line under no header,
  or no herdr agent on the pane.
- one driver: a wait holds `work/scratch/wait.lock` (its pid inside)
  while it runs; a second one prints `FAIL wait: a wait is live as pid
  <pid> …` and exits 1, and `taco status` prints `wait pid=<pid>`. Every
  inventory write (wait, spawn, exit, record, start-loop, teardown) takes
  `work/scratch/executive.lock` and replaces the file whole by a temp file
  and a rename, so no writer loses another's line and a kill leaves the old
  file or the new. A spawn writes its unit's line (pane `-`) before it
  starts the session, so no reader sees the checkout idle meanwhile (wait
  skips such a line for 5 minutes), and keeps it, with its pane, when the
  agent exists after a failed step. A fresh spawn removes the unit's
  `yaml-`, `event-` and `record-` files, and `taco record` removes the YAML
  after its OK.
- every age (a herdr-only dialog's 60 s, the gate's 10 s, a subagent dialog's 15 minutes, `STUCK`'s
  three hours, `no_progress_hours`) loses each suspend that came after it
  began: a gap of more than 30 s between the wait's wall and monotonic
  clocks, dated from its earliest possible resume; an age begun after the
  resume keeps its wall length. A usage reset is a clock time and
  keeps the wall.
- while the header's own session's last act in its taco log is a
  usage-limit `StopFailure`, a pass does nothing and no `TIMEOUT` or `STALL`
  comes, since any event would wake the executive into the limit; at the
  notice's reset plus five minutes (an hour on, when it names none) the wait
  prints `RESUMED <name> reset=<ts>: your usage limit has reset: taco wait`.
  When that `StopFailure` comes with no wait live, the log hook starts `taco
  wait --wake` detached, which holds the same way and then prompts the
  executive that line; it ends early only once the header's sid is no
  longer the held session's (a new executive's first wait), so a failed
  hand-off's restore, which makes the held session the driver again, keeps
  it holding. Under an account launcher (Which Claude account,
  above), while another account than the executive's own is the active one,
  the wait prints once, and ends, `HELD <name> account=<a> reset=<ts>
  active=<b>: … (sid=<sid>) …`: the developer moves the run onto the active
  account by `taco spawn move executive` from another pane, or it waits for
  the reset.
- each pass, every 2 s: its own state (a ticked unit whose session herdr
  reports gone loses its line; a `kickoff-*` or `baseline-*` with no line
  goes, and a kickoff of one of the doc's units in a child's kickoff dir that
  names this doc and that no line here or in the child's own inventory
  names; each session the header's `handoff=` names, not the header's own
  name, the kick-off architect, is ended by `taco end`'s path once it is not
  working, its last screen saved first, its `OK end …` printed and its entry
  dropped, then each message the developer typed into it at or after the
  hand-off (the header's `started=`; its transcript's user prompts) is
  prompted to the header's session, `OK forward <old> -> <name>: <n>
  message` (H.4: a message sent to the old executive or the architect
  reaches the session that drives the run); an entry that is a pane id is read once to
  `work/scratch/last-<pane>.txt` and closed (`OK close <pane>`) while its cwd
  is this project's and its workspace the home or a loop's, else dropped
  untouched; a gone or foreign name is dropped; one whose end fails stays,
  retried each pass, and is raised once as `HANDOFF <name> pane=<p> not
  ended: <why>: …`; an idle or done agent named under the checkout's
  prefix in the home workspace, its cwd this project's, that no line, header
  name or `handoff=` entry names, and not the wait's own pane, is added to
  `handoff=` after 60 s); each unit line
  from its taco log at its cursor (the line's last
  field), so an event is reported once and never lost:
  - a `Stop` (its `stop-gate` record a pass, the one after it or, for the
    same message size, the one just before it; or none after 10 s)
    whose last message, as that gate read it (its `verdict`, and the
    `yaml-<unit>.md` or `last-<unit>.md` it saved, never the
    transcript), is a readiness YAML, `verdict: GREEN`, no `blocked_on:` or
    `deferred:` that says something (`none`, `n/a`, `-`, `[]` say nothing),
    and an id in `checks:` or `resolved:`: `taco exit <unit> --end
    --record`, then on; when its `findings:` lists any, after the record,
    `FINDINGS <unit> <n>: route each by ends.md §2 into §4.3; taco findings
    <unit>; then taco wait` and one `- <item>` line per finding, and the
    wait returns. An `unassessed:` asks for nothing: it clears too, and
    `taco record` carries it into the done line (`; unassessed: …`). A
    FAIL is `EXIT <unit>` and the FAIL lines;
  - any other YAML: `VERDICT <unit> <verdict> yaml=work/scratch/yaml-<unit>.md`
    and the YAML; no YAML: `IDLE <unit>` and the message's last 20 lines.
    A Stop beside a background task still running (its record's `f.tasks`,
    each task's `id` and `status`, has one `running`; a record from before
    `f.tasks` is read by `n.background_tasks` above 2, the list's JSON size)
    holds its `IDLE`, with no cap, until the main session acts past it: the
    task's end wakes the session with a `<task-notification>` prompt. A
    task Claude Code moved to the background from a Bash call not asked to
    run there (its timeout: a Bash PostToolUse before the Stop whose
    `f.moved` is the task's id) holds nothing: `IDLE <unit> ended its turn
    on <id> (<command>), a command Claude Code moved to the background`, at
    once, `<command>` that call's `text`, so a foreground command that never
    returns cannot hide its unit (ship F8). A `VERDICT` or a clear beside it
    comes at once. The stall clock below is the backstop;
  - `PermissionRequest` ExitPlanMode: `PLAN <unit> plan=<file>
    redirects=<n>`, `<file>` the plan file the request names (its record's
    `text`, from `planFilePath`; `-` for a record that names none), never
    the newest file on disk, followed by ` stale` when the plan the dialog
    carries (its record's `f.plan_sum`) is not that file's text (a plan
    Write sent in one batch with ExitPlanMode: the dialog holds the previous
    plan), whose act is to redirect the unit to send ExitPlanMode again,
    alone; `<n>` the session's earlier
    ExitPlanMode requests since its last approved one (a `PostToolUse`),
    each a redirect, written to the line's
    `<redirects>` (a resume keeps it); at 3, `STUCK <unit> 3 plan redirects`
    with STUCK's act; any other that `taco hook permit` did not allow (its
    record of the same agent, tool and `req` within 10 s): `DIALOG <unit>
    <tool>` at once (2 s after the request, so permit's record can land),
    whatever herdr reads, and the line below it what is asked, the record's
    `text` (the command, or the path); a unit at phase `work` with nothing logged past its
    cursor whose pane herdr reads `blocked` for 60 s (a dialog that logs no
    `PermissionRequest`: the usage-limit menu, "Background work is running";
    the line holds `blk:<first read>`; not while a subagent's request is
    open): `DIALOG <unit> herdr`, whose act says it was read from the
    screen alone;
  - a subagent's `PermissionRequest` (an `aid`) that permit did not allow,
    still open 2 s on, whatever the main session did since, a held Stop
    included: `DIALOG <unit> <tool>` and the line naming what is asked,
    when nothing else of the unit is an event but an `IDLE`, which waits
    for it (the Stop is read again once it is answered). It is open until a
    `PostToolUse`, `PostToolUseFailure` or `PermissionDenied` of its call (the
    `tuid` of the same subagent's `PreToolUse` of the same tool, text and input
    size before it; with none, any later record of that subagent), that
    subagent's `PostToolBatch` or `SubagentStop`, a Stop with no background
    task, or the session's end or restart. It leaves the line's phase and cursor alone: `work/scratch/event-<unit>-ask.md`
    holds the last one reported, and while one is open it is printed again
    15 minutes after the last print, whatever herdr reads. A clear waits for
    it to close (the end would close it unread);
  - `StopFailure` for the usage limit: the line holds `hold:<reset + 5
    min>`, no `NEXT` spawns (records, session rows, other units and loop
    events go on); at the reset the line goes back to `work` and the wait
    prints `OK resumed <unit> reset=<ts>` and goes on, no event, since the
    session goes on by itself (a notice naming no reset is `IDLE <unit> usage limit, reset unknown …` at once).
    The hold is the account's the line keeps: while another account is the
    active one, spawns go on (on that account) and the unit is `HELD <unit>
    account=<a> reset=<ts> active=<b>`, once (the line holds `held:<reset +
    5 min>`), whose act is `taco spawn <unit> --resume <sid>`: a resume of a
    unit at `hold:` or `held:` ends its live session first (`OK end`),
    keeping its line, then resumes it with its baseline on the active
    account. Its account active again, the line holds `hold:` and spawns
    wait again; at the reset, `OK resumed`. A line that keeps no account holds
    as before;
  - `SessionEnd`, or herdr reports the agent gone: `GONE <unit> sid=<sid>`
    (a session nameless after a herdr restart is renamed first, Run above; two
    on one title are `ERROR herdr: … agent_duplicate …`, never `GONE`);
  - ten failed tool calls running in one agent (`PostToolUseFailure`,
    `PermissionDenied`, a hook's deny; the main session and each subagent
    counted apart, each reset by its own next `PostToolUse`): `STUCK <unit>
    10 failed tool calls running`; three hours
    since the latest of its start, its checkout's last commit and its taco
    log's last record that is no `ConfigChange`: `STUCK <unit> no commit and
    no logged act for 3h0m0s`;
  - a crossing of `long_unit`'s lines (`.claude/project.json`, `{"ctx":
    <tokens>, "hours": <h>}`, absent `{"ctx": 200000, "hours": 3}`; a line 0
    or absent from the object is off, `0` turns LONG off): `LONG <unit>
    ctx=<tokens> age=<d>`, once per line crossed per session (marked in
    `work/scratch/event-<unit>-long.md`). `ctx` is the last `tokens` record's;
    when the session has acted since it (a long single turn logs none until
    its Stop), the transcript's last usage. `age` is since the line's start.
    A warning, never a stop: the phase stays `work`; its act is the
    executive's call with the plan open (hand the rest to a fresh session,
    split the remaining work into new units, or let it run), a step-log line.
  The act texts of `LONG`, `VERDICT` and `IDLE` add the new-unit default
  (`; new work beyond the unit's step is a new unit in the doc, unless you
  judge otherwise and say why in a step-log line`) while `new_unit_default`
  (`.claude/project.json`, bool, absent true) is not false.
  A session with no taco log is read through herdr: `blocked` is `DIALOG
  <unit> herdr` (read from the screen); `idle` or `done`, its transcript as above, else the
  verdict line on its screen.
  A headless unit (its tier's `sessions.<tier>.headless`; its stream
  kept at `work/scratch/stream-<unit>.jsonl`) is read from its taco log and
  that stream alone, never herdr's `agent_status`: its Stop is told only once
  the run's `SessionEnd` follows it (each `claude -p` is one process, kept
  alive by a live background task, whose end wakes a new turn; until then no
  event), at the cursor past that `SessionEnd`, which moves past nothing;
  a `SessionEnd` with no Stop before it (the run killed) is `GONE`. A
  `StopFailure` is told the same way, at its `SessionEnd`; a usage limit
  holds nothing (the process is gone): `IDLE <unit> usage limit, reset <ts>:
  its run has ended; send it back after the reset`. `LONG`'s hand-off to a
  headless unit waits for the run's end the wait tells. It has
  no `DIALOG` (the client denies what permit does not allow): a
  `PermissionRequest` of the run that permit did not allow and that a
  `result` line of the stream names in `permission_denials` makes the turn's
  end `DENIED <unit> <tools>`, a line per denial (`<tool> <what it asked>`)
  and the turn's text below it, unless the turn is a clear; a guard hook's
  deny, listed there with no request, is not one. Every act line that
  prompts it (`VERDICT`'s and `IDLE`'s answer, `EXIT`, `DENIED`, `LONG`'s
  hand-off) names its send-back in place of `herdr agent prompt`: write the
  text to `work/scratch/prompt-<unit>.md`, then `herdr pane run <pane> "sh
  <root>/work/scratch/stream-<unit>.sh"` (`claude -p --resume <sid>` with
  the start's flags, the prompt read from that file).
  A Stop counts as moved past only by the main session acting: a
  subagent's or background task's event (`SubagentStart`, `SubagentStop`,
  `TaskCompleted`, any record with an `aid`) does not hide it. A unit
  at phase `work` with nothing logged past its cursor while herdr reports it
  `idle` or `done` is read once from its transcript as above, so a missed
  Stop is caught on the next pass.
- the line's `<phase>` holds the last event reported (`work` when none, back
  to `work` when the unit moves on), so `status` can show it.
- then each record `taco exit --end --record` left pending
  (`work/scratch/record-<unit>.args`, written once the exit passed and
  removed when the record lands) is retried: landed, record's `OK` line;
  failed with no unit line left, `ERROR record <unit>: <why>`; a pending
  unit is never spawned again.
- an exit that passed and whose record failed while a unit is live in this
  checkout's cwd (`taco record` refuses there) is not an error: its record stays pending and lands by the retry above once that
  unit has cleared, so a child-only unit clears with no commit here (no
  marker commit).
- then what `taco next` calls startable: `NEXT` is spawned (`OK spawn …`),
  a `cwd=` one in that child's checkout (`--cwd`, its line's repo the
  child's, its exit checks run there); a merge-in unit (its title `Merge
  origin/main …`, loops.md §3) whose checkout and each child checkout sit
  on a pushed branch, level with it, that already holds `origin/main`
  (after a fetch) is not spawned but recorded (`taco record <unit>
  --evidence <origin/main sha> <head sha>`, its done line saying nothing
  to merge): record's `OK` line (V126);
  `CLOSEOUT`, `ACT`, `HUMAN`, `GROUP` and `HOLD` are events, each once (the header's
  `seen=`, a row's key its words joined with `+` for a comma).
- one rule for every event kind (V98): an event printed to this executive
  is not printed again until its state changes (a unit acts, which a
  `ConfigChange`, another process writing a settings file, is not; an ask is
  answered, a new head that is not log-only, a loop back in herdr), and no
  event ends a pass before the later units' and loops' events are read. A
  re-armed wait over an event not acted on stays silent to the TIMEOUT.
  Two state changes tell one again: a `READY` told beside a unit of this
  checkout live is told once more when none is (`defer:<key>` in the
  loop's `<seen>`); and an executive other than the one told last
  (`work/scratch/told.md` names it) has, at its first pass, every unit
  event still standing printed at once (its text kept in
  `work/scratch/event-<unit>.md`: `VERDICT`, `IDLE`, `EXIT` and `DENIED` with the
  pane idle or done; `DIALOG` and `PLAN` with it blocked or done; `GONE`
  with it not working or blocked; `STUCK` while stalled), and the rows',
  loops' and `ALLWAIT`'s marks cleared, so each is told to it once.
- then, with no unit of this checkout live, a startable row is started
  before the loops are read (V95: no `ALLWAIT` while `taco next --run`
  names a `START` the wait can start); the loop it started is read the
  next pass.
- then each loop, its line `loop <run> <ws>
  <run dir> <children|-> <seen|->`, `<seen>` the keys already reported, so
  each event is reported once:
  - `ASK <run> <ask id> <path>`: an ask in the loop's
    `work/scratch/asks/` with no `answer` line (`ask:<id>`);
  - `READY <run> <repo>#<n>@<sha7>… merge-tree <repo>=<verdict>…`: every
    repo the loop changed has its pull request from `run/<run>` open or
    merged (`gh pr list`), one open at least (a repo with no pull request
    whose `run/<run>` holds no commit beyond `origin/main` is unchanged and
    skipped, as teardown reads it), and some head not yet reported (`ready:<repo>#<n>@<sha7>`,
    so a send-back's new push is a new `READY`; a head past the reported
    one by `work/` files alone, a log commit, is not), once the loop's session is
    idle: herdr `idle` or `done`, no unit line in its own inventory, no
    `NEXT` row in its doc's `taco next` (between a clear and its spawn) and
    no `AWAIT` row (that loop waits on the hold's `<who>`, not the
    developer, so it is out of `ALLWAIT` too),
    and no session its `handoff=` names `working` or `blocked` in herdr (loops.md
    §6's merge condition; an idle kick-off architect stands for
    nothing, and the loop's own wait ends it), so the merge units start
    from the event alone. The verdict is `git
    merge-tree`'s, read-only, of the head into `origin/main` after a fetch:
    `clean`, the conflicted paths comma-joined, or `merged`. A `gh` answer
    is kept 30 s per run in the process. A failed `gh pr list` or `git
    fetch` (a passing network fault) is tried once more in the pass; still
    failing, that loop is skipped for the pass, no event, and tried again on
    the next, and only one that has failed for 10 minutes running is the
    `ERROR`. A `.claude/project.json` read with no `prefix` while a unit
    of this checkout is live (a merge unit merging or syncing it) skips the
    loops for the pass; with none live it is the `ERROR loop <run>: …`.
    The wait makes `READY`'s act itself (loops.md §6, D5): with every
    verdict `clean` or `merged`, on `main`, no unit line here, no usage or
    merge hold, no review due, the checkout clean, and no `M-<run>` block in
    the doc, it adds the `M-<run>` block after the doc's last unit block,
    with a step-log line, commits the doc by path (`Step log: M-<run> added
    on READY <run> (taco wait)`), pushes `main` and spawns it: spawn's `OK`
    line, then `OK merge-unit <run> M-<run> commit=<sha>`, and the wait goes
    on. Any other state is the event, its act naming it: `a conflicted
    verdict: send it back by loops.md §7`; `a unit is live here; the wait
    starts M-<run> once none is`; else the state (not on main, held, a
    review due, not clean, the block already in the doc) and `start its
    merge unit M-<run> by loops.md §6`. A failed write, commit, push or
    spawn prints `FAIL merge-unit <step>: <why>` before the event; a block
    committed whose spawn failed is then a row `taco next` names, spawned
    as any;
  - `MERGED <run>`: every changed repo's pull request merged, the loop idle
    as for `READY` (`merged:<run>`; from then on no `gh` call for that loop,
    and it is out of `ALLWAIT`). Told beside a unit of this checkout live,
    it is `MERGED <run>: a unit is live here; the wait tears it down once
    none is` (`defer:merged:<run>`, no `gh` call while a unit is live) and
    read again once none is. With none live, no merge hold, and `main`
    clean and level with `origin/main` after a fetch (the sync pushed), the
    wait runs `taco teardown <run>` and commits and pushes an empty record
    commit `Ledger: loop <run> merged and removed`: teardown's `OK teardown
    <run>`, then `OK record Ledger: … commit=<sha>`, and the wait goes on.
    Any other state, or teardown's `FAIL` line (printed first), is the
    event, its act the teardown by loops.md §8;
  - `GONE <run> <name>`: the loop's current session (its inventory header's
    name, else `<prefix>-<run>-architect`) and every `handoff=` name absent
    from herdr (`gone:<name>`, dropped when it is back);
  - `BLOCKED <run> <name>`: herdr `blocked` at two passes running
    (`blk:<name>`, then `blocked:<name>`, both dropped when it is not);
  - `ALLWAIT <run> <name> <sign-off|question-or-stop>; …`: with no unit line
    here, every loop's session idle as `READY` reads it (herdr `done`
    counts), no loop's `READY` at its current heads already
    reported (that loop waits on the conductor's merge), no loop's ask
    reported and unanswered (it waits on the conductor's route), and no loop's
    session whose last Stop in its taco log (its header's sid, else the
    newest log whose herdr SessionStart names it) shows a
    background task, its own `taco wait` or review agent;
    `sign-off` where its doc is absent or `signed-off: pending` and the
    build order's How to use and the run's brief delegate no sign-off (a
    delegated one is its architect's, so that loop waits on no developer,
    unless the loop tree's last `stop-gate.log` line is an `exempt:
    needs-human` stop, which is `question-or-stop`). Told once per set of
    loops and reasons (V96: the line told is kept in
    `work/scratch/allwait.md`; a loop that works and settles back to the
    same wait makes no new one).
  The start (above): with no unit line here, on the home branch (`main`, never a loop's
  `run/<run>`), the first row `taco next --run` calls `START` whose
  brief's `**Entry:**` line carries no `serial` mark is started by `taco
  start-loop <run> <header name> [--child <child cell>]…` while fewer than
  three loops run (`OK row …`, `OK start-loop …`).
- **The review and refresh.** A long run's executive drifts, so a fresh
  architect reviews the run and hands it to a fresh executive. It checks the
  run's records for three drifts and acts on each one found
  (`skills/architect/references/review-and-refresh.md` §3): micro-goals the
  run made up, the executive's own fix among them (back to the done path);
  patch churn on the same few files (the cause named once, one session given
  it); tests skipped or worked around (a useless test removed). What makes one
  due is the header's `due=`: `count`, `taco record`'s when `cleared=` is at
  `refresh_units` (`.claude/project.json`; absent 20, 0 off, which turns off
  the count alone) and the recorded unit's phase has none or more than five
  unticked units left (with one to five left it comes at that phase's end);
  `phase`, `taco record`'s when a phase carrying `Refresh:` has no unit left
  unticked; `context`, `taco wait`'s when the executive's last context (its
  log's last `tokens` record's `ctx`, or its transcript's last usage when it
  has acted since) is at `refresh_context` (`.claude/project.json`; absent
  400000, 0 off, which turns off the context alone; a claim drops it as it
  drops `count`); `asked`, `taco wait --refresh`'s, which marks it beside the live wait
  and returns (`OK refresh asked: …`; `FAIL refresh: …` with nothing left to
  review). A fresh executive's header starts at `cleared=0` with no `due=`; a
  claim resets the count, a `count` due and `reviews=`. What is left to
  review: a unit of the doc to spawn, a loop line, or, for a conductor
  (doc `work/ledger.md`), a build order row `planned`.
  - while one is due and something is left to review, a pass spawns no unit, starts
    no loop and reports no `CLOSEOUT`, `ACT`, `HUMAN`, `GROUP` or `HOLD`; at zero unit lines,
    no record pending and no usage or merge hold, it runs `taco spawn refresh
    architect <doc>`, prints once `OK refresh <name> pane=<p> (<due>): …`
    (act on nothing; answer what the architect asks) and goes on watching
    the review: no turn of the executive's for a re-arm.
  - while the `review` line stands a pass reads that session alone, as a
    unit's, and no row or loop event is reported: the new executive's first
    wait reports them. `GONE`, `IDLE` (a GREEN too), `DIALOG`, `PLAN` and
    `STUCK review …` come as a unit's do but, unlike a unit's, again while they stand, each ending
    with `taco spawn refresh architect <doc>` (the one restart) or, once the
    header's `reviews=` is 2, `taco spawn refresh executive <doc>` (no
    review); a `DIALOG`, the main session's too, ends with the pane to read
    and answer, never a failed review, and a restart does not refuse a
    review whose log still holds it at a dialog though herdr reads it
    `working` (a background agent's rule hides the dialog from herdr). A
    start that fails or is refused is `ERROR refresh: …`, tried once more. A usage
    limit holds the review (an hour when the notice names no reset), then
    `RESUMED review …` with the prompt that sends it on. No `STALL` comes.
  - once the header names another session, the old wait drives nothing (and
    holds through that session's usage limit): it holds the lock and watches the new executive (`GONE`, `DIALOG`, `IDLE` or
    `STUCK <name> …`, from three minutes after the hand-off) until that one's
    first wait drops `takeover=` and takes the lock, waiting up to 30 s for it
    (a first wait that does not get it puts `takeover=` back and fails);
    then `OK refreshed: <name> drives this run: …`. The old executive's wait,
    run again before that, only watches too.
- stdout: `OK …` for each thing done (spawn, end, exit, record), then the
  event and its text. Each event line ends `: <its act>`: the
  command where the act is mechanical (`EXIT`: `herdr agent prompt <name>
  "<the FAIL lines below>", then taco wait`; a unit's `GONE`: `taco spawn
  <unit> --resume <sid>`; `STUCK`: `taco end <name> <pane>`, then `taco spawn
  <unit> <one tier up>`, or the split at `smartest`; both with `--cwd
  <child>` for a child-only unit and `--worktree` for a group member;
  `ALLWAIT`: tell the developer once what each loop waits for, then `taco
  wait`; `HUMAN`: the same while a unit, loop or merge hold line stands,
  else the `taco stop needs-human "…"` line; `ACT`: do it by its block,
  then `taco record <id>`, then `taco wait`; `HOLD`: the
  line to write, then commit the doc and `taco wait`; `AWAIT` is no event
  and takes no stop: the wait keeps waiting, and the executive ticks the
  hold row by `taco record` once its `<who>` acts; an
  `agent_duplicate` `ERROR`: the pane to close; a `DIALOG`: the row judged
  by units.md §1, then `herdr agent send-keys <name> <its digit>`, a No row
  followed by `herdr agent prompt <name> "<the alternative>"`; an `ASK`:
  routed by the doc's triage (loops.md §6), a child fix being a
  `C-<run>-<ask id>` unit on `main`, the sync `S-<run>-<ask id>`, then
  `herdr agent prompt` to the loop's executive with the child sha), else the reference and the
  session's herdr name (`VERDICT`, also the clear after an accepted
  judgement: `taco exit <unit> --end --record --log "<the call>"`). Every row ticked prints `WAIT -: every row is ticked:
  stop; nothing left to drive`. At `--timeout` (default 3,300 s, under
  the executive's one-hour prompt cache, so the wake reads the cache and
  does not write it again; under Claude Code's two-hour cap on a background
  command too): `STALL: no
  progress in <h>h: taco stop needs-human "no progress in <h>h: <taco
  status's lines>"` when no loop line stands, no unit is held by a usage
  limit, and the latest of the header's `progress=` and `started=` and each
  unit's last act (`STUCK`'s clock) is `no_progress_hours` old
  (`.claude/project.json`; absent 3, 0 never), or, with a unit or merge hold
  line standing, `STALL: no progress in <h>h: tell the developer once, with
  taco status's lines, then taco wait`; else `TIMEOUT: nothing
  needed a session; run taco wait again`. `KILLED: the wait was stopped; run taco wait
  again` on SIGTERM, SIGINT or SIGHUP. `STALL: no row can start: <the
  WAIT lines>: taco stop needs-human "no row can start: <these WAIT lines>"` at once when no unit is live, no loop line stands, no record
  is pending and every row WAITs on another row or on open findings, whose
  act is then `route each open finding to a unit, or set its outcome
  (ends.md), then taco wait` (one held on an ask or a run's merge waits on
  what the wait hears, and while a unit is
  held on a run's merge the wait fetches `origin` at most once a minute).
  `TIMEOUT` stays an end for the prompt cache's price alone: its re-arm
  reads the executive's cache before it expires, where a wake after it
  would write the whole context again; while an `ALLWAIT` stands (every
  loop waits on the developer) and no unit of the checkout is live, a
  conductor's wait has no `TIMEOUT`: only a loop that moves ends it. Exit 0 an event, `TIMEOUT`, or
  every row ticked with no unit or loop line left (normal ends, which
  Claude Code would otherwise report as a failed task) · 1 `KILLED`,
  `STALL` or `ERROR <what>: <msg>` (a spawn, record, start-loop, `gh` or
  `git` call that failed) · 2 usage or no header.

`taco hold <project> [--release] [--timeout <s>]`
- A conductor's merge unit holds the spawns of a child that runs its own
  TACO run while it merges, boards and pushes there (`loops.md` §6). With no
  other session's hold, it writes its lines under
  `work/scratch/executive.lock`, one per repo the child's rows can write
  (the child and each of its children):
  `hold taco-hold - <name> <repo> <time> GONE 0 <pane> 0`. Every build of
  taco reads one as a live unit of `<repo>`, the old pins' too: `next` WAITs every unit row writing it
  (`unit hold is live in <repo>`), so the pass of the child's wait that
  clears its live unit spawns nothing after it, and with a unit line
  standing no loop starts. The lines raise no event in an old wait: no log
  at their sid, so herdr is read (`readUnit`), their session is gone to
  herdr and their phase is GONE already (`herdrLook`), no STUCK clock runs
  on that phase, and the spawn's 5-minute pane-`-` skip passes them over.
  `record` and a landing skip a line whose session is gone (`liveInCwd`),
  so the child's units still clear and record. The take never stops the
  child's wait.
- It then waits (`WAIT hold <project>: <why>` once per reason), its lines
  rewritten each poll, until the child's own wait has cleared every unit
  line (a finished unit is never the boundary: `taco exit` wants the
  unit's own commit last), no `record-<unit>.args` is pending, `next`
  names no close-out, developer or group row (its executive's act), and the
  checkout has no tracked change and is level with its upstream, all of it
  standing 2 minutes (past a pass that read its rows before the lines and is
  still starting a spawn): `OK hold <project> by <name> pane=<pane> at
  <time> (…)`. With its lines'
  first write it starts a detached `taco hold <project> --watch`, which
  releases them gone stale, before the OK or after (a take that dies leaves
  them to it), since an old wait never does.
- A new-pin `setUnitLine` refuses a new unit line under the hold in the
  same lock, and `start-loop` checks it before it writes its row. The next
  new-pin wait, spawn, hold, or the watch, releases a hold whose pane herdr
  no longer has or that holds no agent, or that is two hours old (a merge
  takes minutes): `OK hold released: <name> pane=<pane> since <time>:
  <why>`.
- Read as a live unit, the lines also make the child's stop gate pass a
  Stop there without its fast board (another session's live unit),
  and refuse a kick-off there (`unit hold still has a line`) until the
  release: both right while a merge acts in that checkout.
- On an old pin, a unit the child's executive spawns by hand on a loop's
  event is not refused by the lines (old `liveUnits` passes a gone
  session): the take covers what `next` names, not that executive's acts on
  its loops.
- `--release` drops the caller's own hold (`OK hold released: …`, or `OK
  hold <project>: none held`), refused for another session's. Exit 0 held
  or released · 1 the timeout (default 6,600 s) or another's hold · 2
  usage.

`taco status`
- the header; `wait pid=<pid>: …` while a `taco wait` holds its lock;
  `cleared=<n>/<N>`, `<N>` being `refresh_units` (0 off);
  per unit line `<unit> <agent> pane=<p> age=<d> last=<phase> commits=<n>
  act=<d>` (`commits=`: the commits in its checkout whose subject is
  `<PREFIX> <unit>: `, across resumes, printed under a doc's prefix; `act=`:
  the age of its last act, STUCK's clock; a `paused` line prints neither); a line at
  `work` is read as the wait reads it (its log past the cursor, the gate's
  saved YAML), writing nothing to the line: `last=` is the event the wait
  would print (`VERDICT` too for a plain GREEN it would clear), printed on
  the line below; with ` STUCK: …` past the three hours and ` GONE: …` when herdr reports it
  gone; the `loop` lines; `taco next`'s lines, but `WAIT -: every row is
  ticked` while a `loop` line stands (as `wait`).
- exit 0 nothing to act on · 1 a standing event (`last=` not `work`), a stall,
  a gone unit, or a `CLOSEOUT`, `HUMAN` or `GROUP` row · 2 no inventory.

## Hooks

`taco hook <name>` is the one way into every hook (built; the payload's
`.claude/settings.json` binds these). An unknown name, or
none, is usage (exit 2). No taco hook refuses a shell command or a file
write: Claude Code's permissions and its auto-mode classifier are the only
per-call boundary. The retired `guard-shell` and `guard-writes` print nothing
and exit 0, so a project not yet updated is never blocked; `taco check`
names such a binding and `taco update` removes it. The bindings:

- SessionStart: `taco hook baseline || exit 0`
- Stop: `taco hook stop-gate`, timeout 120
- PermissionRequest, no matcher: `taco hook permit || exit 0`, timeout 5
  (exit 2 there would deny: a permit that panics, fails or is missing
  leaves the dialog)
- Each of the 19 events in **Logging** below, no matcher:
  `taco hook log`, `"async": true` (SessionEnd adds timeout 10)

**Contract.** A hook reads stdin once (Claude Code's JSON), prints one JSON
object or nothing, and exits 0. An input that is not a JSON object blocks
in `stop-gate`; `baseline`, `permit` and `log` print nothing. A project's own
PreToolUse hook ends `|| exit 2`, which blocks when it is missing or
crashes.

- **`permit`**: answers a unit's permission dialog where it opens, by
  units.md §1's rules, for the main session and its subagents in any mode.
  The unit is the inventory line holding the payload's `session_id` (in
  `TACO_ROOT`'s inventory when set) under a header naming its `doc=`, a
  review line excepted; its block's `Writes:` is read as `taco exit` reads
  it. It prints `{"hookSpecificOutput": {"hookEventName":
  "PermissionRequest", "decision": {"behavior": "allow"}}}` only for: an
  `Edit`, `MultiEdit`, `Write` or `NotebookEdit` whose path, in the deepest
  of the session's root, the coordinating root and its `children`, the
  `Writes:` names (the doc itself included); a `Read`, `Glob` or `Grep` whose
  target lies in one of those repos and is not a secret (`settings.json`'s
  Read denies), its glob never absolute nor climbing `..`; and a `Bash`
  command equal to a backticked span on `CLAUDE.md`'s `Deploy:` line. A
  relative path is taken from the payload's `cwd`. Everything else prints
  nothing and the dialog stays: ExitPlanMode (allow does not answer the plan
  approval), every other Bash and tool, a path outside `Writes:`, a session
  that is not a unit's, an unread block or doc, a malformed payload, any
  error, and a hook past its timeout (the dialog is drawn while it runs).
  It never denies and writes no allow rule. Its record holds `decision`
  `allow` or `pass`, in `text` why, and in `req` what the request asks (as
  the log's `text`): the wait's sign that a request was decided.
- **`baseline`**: writes the session's first-tree fingerprint, once,
  and prints nothing; bound on SessionStart, so a session started
  before that binding has no baseline and is gated.
- **`stop-gate`**, first, the one reader of a unit's last message: for
  a session whose sid is a unit line's under a header naming its `doc=` (in
  `TACO_ROOT`'s inventory when set), it finds the readiness YAML in the
  payload's `last_assistant_message` wherever it starts (the last line that
  is `verdict:` with one of the five verdicts, any case, quotes and trailing
  words trimmed, up to a code fence or the end), saves it as
  `work/scratch/yaml-<unit>.md` (a message with none as `last-<unit>.md`),
  and logs `verdict` and the message's size in its record. Then the end
  check: on a GREEN, `taco exit`'s checks with no fetch and
  no board run (a missing green full run on the tree as it stands is `FAIL
  board: … close with taco commit`), and the YAML's own faults (`FAIL yaml:`
  a GREEN citing no evidence id; a top-level key outside the eight; a
  `findings:` item that names no route 1-4). On a `level` or `board` FAIL
  its remedy is a `taco commit -m "<PREFIX> <unit>: …"` the unit's session
  takes (its newest commit's subject when it has one), with the unit's
  dirty `Writes:` paths, else its newest commit's files. A FAIL
  blocks with its lines, a continued stop
  included, up to three follow-ups on one finding, then a `systemMessage`.
  A pass is the gate's pass: no fast board on the tree it just checked.
  Today's header (no `doc=`) is never checked.
- **`stop-gate`**: passes a review architect's stop (its `taco commit` boards
  the doc), and blocks, once, the executive's (the header's sid) while a
  review, or the new executive's start, is open, or while a unit, loop or
  hold line stands in the inventory, with no `taco wait` live after about
  3 s (a wait just started takes the lock in that time); its reason names
  `taco wait`. A background wait killed by a signal or a crash wakes the
  idle executive by the client's task notice; one stopped by `TaskStop` or
  by hand from the client's task panel does not: the turn that stops it is
  blocked here, and a hand stop is the developer's own act.
- **`stop-gate`**: passes a plan-mode or continued stop, a
  declared stop (`.stop-reason` in `work/scratch/`, as `taco stop`
  writes it, bound to the tree by its `fingerprint=` line; consumed once), a
  session that changed nothing, a root with no `.claude/project.json` (no
  board to run), another session's live unit and a tree
  already boarded green. Otherwise it runs `taco verify --fast` in process and
  blocks on red or SKIP (exit 3), up to three follow-ups. A held board lock (exit 75) passes
  and logs `skip: locked`. `taco hook stop-gate --fingerprint` prints the tree
  key: HEAD, the diff, the sorted untracked files with their content outside
  `work/scratch/`, and the taco rev.
- There is no `format` hook.

**Logging**. Every `taco hook` call enters one dispatcher,
which appends one record to the session's log after the hook has answered
(`log`'s before its token read, so a Stop's precedes its gate's):
`${XDG_STATE_HOME:-~/.local/state}/taco/log/<repo>/<session_id>.jsonl`
(`<repo>` the root's basename; a session id that is not a plain name goes
to `unknown.jsonl`). One JSON line per record, one `O_APPEND` write; a
failed write is dropped, so no hook's output or exit ever changes. Nothing
prunes the store.

- **Records:** `v`, `t`, `kind`, `event`, `hook`, `sid`, `aid`, `atype`,
  `root`, `tool`, `tuid`, `decision`, `ms`, `exit`, `text`, `n`, `f`, and
  the stop gate's `verdict` on a unit's Stop; a key that does not apply is
  left out. `kind: hook` (permit, stop-gate, baseline,
  and a retired name) holds `decision` (`allow`, `deny`, `block`, `pass`)
  and `ms`, the in-process time to the last write. `kind: event` is a `log`
  call. `text` is the first 200 characters of what a tool call asks (a
  command, else its `file_path` or `notebook_path`, else ExitPlanMode's
  `planFilePath`, else a Grep or Glob `pattern`), a deny or block reason, a tool error or a
  PermissionDenied reason. No prompt, file, plan, response or assistant
  text is kept: `n` holds those fields' sizes and `f` the event's small
  scalar fields, and ExitPlanMode's `f.plan_sum`, the plan's key (the first
  12 hex digits of the SHA-256 of its text, spaces trimmed); a Stop's
  `f.tasks`, each background task's `id` and `status`; a Bash PostToolUse's
  `f.moved`, the task id Claude Code moved the call to
  (`tool_response.backgroundTaskId`) when it did not ask for
  `run_in_background`.
- **`log`** prints nothing on any input and exits 0. It is bound async with
  no matcher to the 19 events something reads (harness-spec §7 lists them),
  and writes no record of a main-session PostToolBatch: only a subagent's is
  read, to close its open permission request. `taco check` accepts a binding
  of any event Claude Code 2.1.331 documents but WorktreeCreate, whose
  command hook would replace worktree creation, and FileChanged, which
  watches only the names it lists.
- **Tokens:** at Stop and SessionEnd `log` reads the main transcript from
  the last `tokens` record's offset, and at SubagentStop the subagent's
  transcript; it sums each assistant message's `usage` once by message id,
  under a `flock` on the session log, into a `kind: tokens` record (`f`:
  `file`, `from`, `to`, `last_id`, `in`, `cache_create`, `cache_read`, `out`,
  `thinking`, `msgs`, and `ctx` when it read a message: the last one's input,
  cache-creation and cache-read tokens, the context the session's next
  request starts from).
- **herdr:** at SessionStart and SessionEnd in a herdr pane (`HERDR_ENV=1`),
  a `kind: herdr` record holds the pane, tab and workspace IDs and, from one
  `herdr api snapshot`, the own pane's agent `name`, `agent_status`,
  `is_linked_worktree` and `repo_name`.
- **check:** a PreToolUse binding ends `|| exit 2`, except an
  `"async": true` `log`; only `log` runs async, and only `baseline` and
  `permit` may end `|| exit 0`. These and the `taco hook <name>` form hold a binding the
  manifest's `hooks` records or whose command starts `taco hook`. A
  project's own binding (any other) keeps the event set and, on PreToolUse,
  `|| exit 2`, and each file it names by `$CLAUDE_PROJECT_DIR/<rel>` (or
  `${CLAUDE_PROJECT_DIR}/<rel>`) exists under the root; the rest is the
  project's.

## Output

- **stdout** holds everything a session acts on: findings as
  `path:line: message` (at most 60, then a count of the rest), and one last
  line, `OK <command> [key=value …]` or `FAIL <command>: <why>`. Green prints
  the last line alone.
- No column padding, hints, `Next:` lines, status footers or counts. Counts
  and summaries go to the log: a command's detail to `work/scratch/<command>.log`,
  and one `kind: cmd` record per `taco <command>` (the command, exit, run time
  and its finding and stdout line counts) to the session log
  `${XDG_STATE_HOME:-~/.local/state}/taco/log/<repo>/<CLAUDE_CODE_SESSION_ID>.jsonl`,
  else `<repo>/cli.jsonl` (REFERENCE.md Hooks "Logging"). Only the process that runs
  the command writes it (a pinned hand-off logs once); `hook`, `--help` and a
  usage error write none.
- **stderr** holds usage and internal errors only: `taco <command>:
  <message>`, after a flag or argument error followed by the command's
  usage.
- **Exit codes:** 0 done or green · 1 findings, red or refused · 2 usage,
  nothing done · 3 incomplete, and the line names the fix (a write failed
  partway; the pinned version is not installed) · 75 the board lock is held.
- A hook prints JSON, never these lines (Hooks).

