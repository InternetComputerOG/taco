# The onboarding steps

`<root>` is this session's root (absolute); `<p>` its prefix, the `prefix`
of `.claude/project.json`; `<conf>` is `${CLAUDE_CONFIG_DIR:-~/.claude}` (with
`OMARCHY_AGENT_CLAUDE_HOME` set, the folder the audit's `user` rows name);
`<dir>` the sibling parent, when O10 chose one. The ids are
O1–O20; the order below is the order of work, not the ids' order. The marks
are SKILL.md §2's: A do, Q ask, U the user's own action.

**The audit rerun** is `taco init <root>` with no option. On an unchanged
install it prints `changed=0`, keeps every option the install already has,
and starts no session. Its lines are what O5–O9 read: `audit machine …`,
`audit user …`, a `config:` line, and each user-level line still missing,
with its JSON string to paste. Run it again whenever a step below says so;
read its output, never your memory of an earlier one.

## Order

O1, O2, O3, O4, O9, O10, O11, O12, O13, O5, O6, O7, O8, O14, O15, O16,
O12 and O13 again, O17, O18, O19, O20.

## The steps

**O1 · U, met.** `taco` on PATH: the user ran `taco init`, so it is. Run
`taco version`. Check: it prints `taco <rev>`. Log `done`; nothing to say.

**O2 · U, checked by A.** `git`, `claude`, `herdr`. Run `git --version`,
`claude --version`, `herdr status --json`. Check: each exits 0. One that
fails: name it and its install page (git-scm.com, docs.claude.com's Claude
Code setup, herdr.dev), print "Install it, then type done", and wait.

**O3 · A, nothing to do.** TACO needs no `bash`, `jq` or `python3`; name
none of them. Log `done`.

**O4 · A.** The branch. Run `git -C <root> symbolic-ref --short -q HEAD`.
Check: `main`, `run/…` or `unit/…` (init refused any other). Never ask to
rename a branch.

**O9 · A, else U.** The trust dialog. `taco spawn` pressed "Yes, I trust
this folder" when it started this session. Run the audit rerun. Check: no
line `audit machine … trust is not accepted for <root>`. If there is one,
print its paste step (open `claude` once at that folder and accept the
dialog), wait for "done", and rerun.

**O10 · Q, then A.** The install's options. Skip each question the install
already answers (`.claude/project.json` has a `corpus` key: skip both
corpus questions). Ask, one per turn:

1. "Do you want a spec folder: `docs/`, where your project's decisions
   are written down and sessions look them up instead of rereading
   everything? If you are not sure, say no: you can add it later with
   `taco init <root> --corpus`. (yes / no)"
2. Only on yes: "Should the spec live here in this repo, or in a sibling
   folder beside it that coordinates this repo? (here / the folder's
   path)"
3. "Each session's name in herdr starts `<p>-`, which tells this
   project's sessions apart from other projects'. Keep it, or type
   another (a lowercase letter, then up to 11 letters or digits)? (keep /
   a prefix)"

Act: yes and here, `taco init <root> --corpus`; a folder, `taco init <root>
--parent <dir>` (it carries the corpus: no `--corpus`); another prefix,
edit the `prefix` value in `.claude/project.json` (init refuses `--prefix`
on a rerun). If the `--parent` rerun is refused because the parent and
this repo would share a prefix, ask question 3 now, edit this repo's
`prefix` to the answer, and rerun. This session keeps its own name; O18's architect takes the new
prefix. Check: the rerun's `OK init` line; `.claude/project.json` holds the
corpus object, or the string `../<dir>`, and the prefix answered; with a
parent, `<dir>/.claude/project.json`'s `children` names this repo. Keep
the pair of `Look up:` and `Decisions:` lines a corpus rerun prints, for
O15.

**O11 · A, nothing to run.** `taco init` installed before this session
started, and O10 completed it. Check: `.claude/harness-manifest.json`
exists.

**O12 · A.** Commit the install. Run `git -C <root> status --porcelain` and
commit, by name, each path the install wrote (`CLAUDE.md`, `.gitignore`,
`.claude/`, `work/`, and with the corpus its docs folder):
`taco commit -m "onboard: install TACO" <path>…`. A path the install did
not write is the user's: leave it out, and name it to them once. With a
parent, the same in it: `env -C <dir> taco commit -m "onboard: install
TACO" <path>…`. Check: `OK commit …` (where no `origin` exists it ends `not
pushed (no origin)`, which is fine).

**O13 · A.** The board. Run `taco verify` (and `env -C <dir> taco verify`
with a parent). Check: its last line starts `OK`. A FAIL line names its
fix; make it if it is in the install, else tell the user the line.

**O5 · Q.** The Delegated-authority line. Run the audit rerun; if it shows
no `autoMode.environment has no` row for it, log `done` (already set).
Else ask: "TACO's executive acts on your delegated authority, stated by one
line in your user settings. init proposes: «<the line, as the rerun
printed it>». Keep it as it is, or type your own wording (keep a date in
it)? (keep / your wording)" O6 acts on it.

**O6 · Q, then A.** The workspace and the user file. Skip the first
question when the rerun shows no row for the `**Trusted repo**` line. Ask,
one per turn:

1. "The Trusted repo line tells sessions which repos are yours: every repo
   under <the folder the line names>. Is that your workspace folder, or
   which folder is? (yes / a folder)"
2. "Shall I add the user-level lines to <conf>/settings.json for you
   (yes), or print them for you to paste yourself (print)? (yes / print)"

Act: a line in the user's own words (O5) or with another folder is printed
to paste either way, as a JSON string for `autoMode.environment`: print it
first and wait for "done". Then on yes, `taco init <root> --edit-user`: it
appends each line still missing and replaces nothing, and skips a line the
user pasted (it matches by heading or by the `Delegated authority`
prefix). On print, print each missing line's JSON string from the rerun
and wait for "done". Check: the audit rerun prints no `audit user …
autoMode.environment has no` row.

**O7 · A.** User-level `permissions`: nothing to ask. Print each row of
the rerun that no other step handles (an `audit user` row that is not an
`autoMode.environment` row, an `audit project` row, an `audit machine` row
other than O9's), with its paste, and wait for "done" or "skip" if there is
one. Check: no such row, or the user's "done"; on "skip", log `O7 done
(skipped)`.

**O8 · U.** Only where the rerun prints a `config:` line (else log `done`):
print "In the shell that starts herdr (your shell profile), add: `export
CLAUDE_CONFIG_DIR=<value>`". Wait for "done". Check: the user's "done".

**O14 · Q, then A.** The project's lines in `CLAUDE.md`, above `<!--
harness:begin`. Show the user those lines as they stand. Where they already
say what the project is (not `not yet written`), ask once: "These are your
project's lines. Keep them, or tell me what to change? (keep / what to
change)" Else ask, one per
turn:

1. "In a sentence or two: what is this project, who uses it, and what
   decides a call between two ways of building something? (your own
   words)"
2. "What command deploys it? (a command, or none)"
3. "What must every change keep true, such as `no network calls` or `the
   CLI's output format never changes`? One rule per line. (rules, or
   none)"

Act: write them as the `CORE PROJECT STATUS:`, `Deploy:` and `Invariants:`
lines, in the user's words, short (`CLAUDE.md` counts toward the always-on
cap). Without a corpus, a `README.md` in the repo goes first on the
`Look up:` line (`Look up: README.md, then the code at HEAD.`). Check: the five lines (`CORE PROJECT STATUS`, `Look up:`,
`Decisions:`, `Invariants:`, `Deploy:`) above the block; `taco check` OK.

**O15 · A, with a corpus.** Replace `CLAUDE.md`'s `Look up:` and
`Decisions:` lines with the pair O10's rerun printed. A first `--corpus`
install wrote them itself; with a parent, init made the parent's, and this
repo's stay. Where a parent's lines differ from the pair, print the pair
for the user to paste there (this session writes only its own repo) and
wait for "done". Check: the two lines equal the printed pair. No corpus:
log `done`.

**O16 · Q, then A.** The board stages, secrets and children, in
`.claude/project.json`. Ask, one per turn:

1. "Which command should every change pass, such as your tests or build?
   A new project with no code yet can say none; the architect can add one
   later. (a command, or none)"
2. "Is there a secret file sessions must never read, such as .env? (its
   name, or none)"
3. Only with a secret: "Does any command load it without printing it, such
   as `wrangler secret bulk .env`? (the command, or none)"
4. "Should this project's sessions also work in other repos beside it,
   as its children? Most projects have none. (each folder, or none)"

Act: a command is a stage, `{"name": "test", "run": "<command>"}` in
`stages` (a name of `[a-z][a-z0-9-]`, at most 10, not `corpus`, `harness`
or `stages`). A secret adds `Read(<name>)`, `Edit(<name>)`, `Read(**/<name>)`
and `Edit(**/<name>)` to `permissions.deny` in `.claude/settings.json`, and
its name to `.gitignore`; its load command goes in `secret_loads` as a
whole-command extended regular expression, each regex metacharacter in it
escaped. Each
child is `"<name>": "../<folder>"` in `children`. Name as later, without
asking: `generated` and `build_order` (https://github.com/InternetComputerOG/taco, REFERENCE.md,
"Making it the project's"; `build_order`: harness-spec §15). Check: `taco check` OK. Then O12 again, `taco commit -m
"onboard: project lines" CLAUDE.md .claude/project.json` plus each other
file this step or O14 changed, and O13 again: the new stage is on the
board.

**O17 · U, met.** Starting in a herdr pane: init or the start command
opened this session in a herdr tab. Check: `HERDR_PANE_ID` is set (`printenv
HERDR_PANE_ID`). Log `done`.

**O18 · A.** Start the architect, at the parent's root where there is one:
`env -C <root> taco spawn first architect` (or `env -C <dir> …`). Check:
`OK spawn <p>-architect …`, and `herdr agent get <p>-architect` finds it.
A FAIL line: tell the user the line and the same command to type in a
herdr pane, and log `open`.

**O19 · U.** Print: "You're set up. Switch to the tab `<p>-architect` and
type `/architect <your brief>`: what you want built first, in your own
words, such as `/architect a command-line tip calculator that splits a
bill`. The architect drafts a plan with you; once you sign it off,
`/architect kick-off <the plan's path>` there starts the sessions that
build it." Where `git -C <root> remote get-url origin` fails, add: "Before
you start that run, give the project a Git remote: add an `origin` (a private
GitHub repo, or a bare repo in a folder) and `git push -u origin main`." Log
`O19 done`.

**O20 · U, later.** Print one line: "You can close this tab." Not
onboarding: what comes after the architect is "User guide" in the README.md of
https://github.com/InternetComputerOG/taco. Log `O20 done` (named as later), then the log's last line
`done`, alone, and end your turn. Check: the line is there (the start
command now refuses, naming the architect's start).
