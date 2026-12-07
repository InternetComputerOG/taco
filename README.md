# TACO

**Hand Claude Code a big build, agree on the plan, and let it babysit itself.**

TACO (Task Automation & Context Optimization) is built for very long, complex
builds: the ones that take many Claude Code sessions, where one long chat
slowly forgets what you agreed, cuts corners, and needs you there to babysit and
say "continue".

With TACO you spend your time at the two ends. You agree on a written plan at
the start, and you check the result at the end. In between, *executive* sessions
take over your babysitting role and manage the Claude sessions that do the work,
to keep everything on track.

TACO is made for walking away for 24 hours and coming back to meaningful
progress, rather than a messy repo or a stalled build.

**Contents**

- **Decide:** [What TACO is](#what-taco-is) · [What you get](#what-you-get) ·
  [Who it is for, and the risk](#who-it-is-for-and-the-risk)
- **Start:** [What you need](#what-you-need) · [Start here](#start-here) ·
  [A new project](#a-new-project) ·
  [An existing project](#an-existing-project-use-with-caution) ·
  [The first hour](#the-first-hour)
- **Use:** [The architect loop](#the-architect-loop) ·
  [Versions](#versions-the-roadmap-and-the-build-order) ·
  [Several runs at once](#run-several-at-once) ·
  [The corpus](#the-corpus-your-projects-spec)
- **Look up:** [Tabs](#the-sessions-and-their-tabs) ·
  [The / commands](#the--commands) · [Tools](#the-tools-a-step-gets) ·
  [Update](#update-taco) · [Pause](#pause-and-resume-a-run) ·
  [Remove](#take-taco-out) · [Help](#something-went-wrong) ·
  [REFERENCE.md](REFERENCE.md) · [Benchmark](docs/benchmark.md)

## What TACO is

TACO is an experimental harness designed to sit on top of Claude Code and
[Herdr](https://herdr.dev/). It consists of custom output styles, skills,
agents, hooks, settings, and most importantly the TACO CLI tool, `taco`. With
TACO, Claude Code essentially gets a custom project management CLI tool that
automates a lot of its bookkeeping, so it can stay on track with long-running
tasks in a token-efficient way.

**TACO is experimental & not meant for production development. Use it at your
own risk!**

## What you get

### Drift mitigation: automatic executive refreshes

A Claude session that runs a long build can drift: it can spend a day polishing
something nobody will ever see. So every 20 finished steps, and when the
executive's context reaches 200,000 tokens, by itself, TACO stops between two
steps and starts a fresh *architect* (the session that plans)
that never saw the work. It:

1. rereads what you asked for, from first principles, before it reads the log;
2. checks what really runs today, not what is ticked;
3. asks whether the path taken, and the path planned, is the shortest to what
   you asked for, and names the loop if there is one;
4. adapts the plan: it cuts what serves nobody, and puts what matters next.

Then a fresh executive takes over from the adapted plan, and the old one is
closed. This course-correction and context refresh is there so you can let your
build continue all night, and wake up to actual progress instead of an ugly
mess. [What you see when it happens](#when-a-review-and-refresh-happens).

### You can walk away

- **A coordinator that waits outside the model.** The executive runs your plan,
  and sleeps while a plain program watches the work.
- **It fixes and goes on.** A bug or a surprise found on the way is fixed,
  queued or noted by a written rule, and the run continues. It needs you only
  for a credential, an amount of money, a security or data-loss risk, your
  users, a stall, a decision only you can make, or your acceptance at the end.
  A usage limit or a sleeping computer only pauses it.
- **You can answer from elsewhere.** The architect and executive sessions start
  with Claude Code's Remote Control on, so you can open them from another device.

### It stays on the plan

- **A fresh session for every step.** Each step (a *unit*) gets its own new
  Claude Code session, whose instructions quote exactly that step.
- **The plan lives in a file.** You and an architect write it together: what to
  build, what done means, what is out of scope, and each decision with its
  reason.

### Done means checked

- **A check at every stop.** `taco verify` (the *board*) runs TACO's checks and
  your own test command. A hook sends a session back to work when it tries to
  stop on a red board.
- **An exit check that isn't the model's word.** Before it closes a step, `taco`
  itself checks that the work is committed, pushed, on the right branch and
  green.
- **A skeptical reviewer.** At the points the plan marks, a separate read-only
  agent starts every claim at FAIL and looks for proof in the code.

### It can do several things at once

- **Parallel unit sessions.** Steps in different repos run side by side. Steps
  in one repo can too, up to six at once, each in its own Git worktree (a second
  checkout), where that saves time.
- **Parallel executive loops.** Up to three whole plans at once, each with its
  own architect, executive and branch, checked and merged back one by one.
- **Runs that start the next run.** List a version's plans in a
  [build order](#versions-the-roadmap-and-the-build-order), and a finished run
  starts the next one's architect, who then waits for your sign-off (unless you
  give it permission, in that file, to sign by itself). In this way, an entire
  application could be built, run after run, to a first end-to-end draft.

### It fits your project

- **The right model for each step.** The plan gives each step a tier, and your
  project's settings say which model each tier means.
- **A spec your sessions look things up in.** The optional
  [corpus](#the-corpus-your-projects-spec) keeps your project's decisions in
  small addressed pieces, so a session reads only the piece it needs.
- **The tools a step needs, and no others.** A session starts without your MCP
  servers and plugins, and loads only
  [those its work names](#the-tools-a-step-gets), to save on tokens.
- **Yours to change.** Each project pins its TACO version. An update merges your
  own changes to TACO's files instead of overwriting them.

## Who it is for, and the risk

TACO is for **solo builders of greenfield projects**: you are the only
developer, and nobody else uses the project yet. An existing repo is fine if
it has no production users. A repo with users or collaborators is outside this
version.

**Read this before you paste anything.** TACO trades guardrails for speed:

- its sessions run in Claude Code's **auto mode**, with **broad allow rules**
  (`git`, `gh`, `npm`, `node` and more run without asking);
- **no file is protected as a secret by default.** Protection is one
  onboarding question: answer "none" and any session may read your `.env`, and
  what it reads goes to Anthropic like the rest of its context;
- a run's sessions commit and push straight to your `main` (a parallel loop works
  on its own branch first), and deploy if you give the project a deploy command;
- a long run is many sessions, so it uses a lot of your Claude plan. Start with
  a small build and look at your usage.

No hook refuses a command or a write: a session may write outside the repo,
force-push or delete whole trees, and TACO is not a sandbox. Use a machine,
accounts and keys you can trust to it.

## What you need

- `git`, `bash`, and Linux or macOS (the macOS builds are not tested).
- [Claude Code](https://code.claude.com/docs/en/setup), signed in. The default
  settings use Anthropic's Opus, Sonnet and (rarely) Fable models; change them
  in `.claude/project.json` if your plan lacks one.
- [Herdr](https://herdr.dev) 0.9.1 or later, a terminal program where each
  session gets its own tab; a *pane* is the terminal in a tab. TACO runs only
  inside it. Sessions go on when you close the terminal window (`herdr` brings
  you back), but not while the computer sleeps.
- Go 1.27.4 or later, or a ready-made `taco` binary from the
  [releases page](https://github.com/InternetComputerOG/taco/releases). The
  prompt below installs `taco` for you.
- Before your first run, a Git remote named `origin`
  ([The first hour](#the-first-hour) has a prompt for it). `gh`, the GitHub CLI,
  only for parallel loops.

## Start here

1. Read [the risk](#who-it-is-for-and-the-risk).
2. Open a terminal and run `herdr`.
3. In its pane, go to the folder you keep projects in (new project), or to the
   project itself (existing project), and run `claude`.
4. Copy the prompt that fits, set its project folder, and paste it. For an
   existing project, check that what it says is true, commit everything, and
   be on branch `main` (`git branch -m main` renames yours).

Trust the folder when Claude Code asks, and approve the commands the assistant
wants to run. If it stops for something missing, fix that and paste the prompt
again. It ends by naming a tab to switch to: there, an *onboarding* session asks
you one question at a time.

### A new project

```text
Set up a new project on TACO for me, up to a running onboarding session.

Project folder (new or empty): ~/code/my-app

1. Read TACO's reference before you run anything. Download
   https://raw.githubusercontent.com/InternetComputerOG/taco/main/REFERENCE.md
   with curl into a new temporary folder and read it from its top through
   "Install and first run, in full". If that fails, clone
   https://github.com/InternetComputerOG/taco and read REFERENCE.md there.
   Follow it over anything you remember; do not guess.
2. Check its Prerequisites by running each tool's version command, and check
   that HERDR_ENV is 1 and HERDR_PANE_ID is set. If something is missing or
   too old, tell me what it is and how to get it, and stop. If you are not
   inside herdr, tell me to run `herdr` in a terminal, start `claude` in its
   pane and paste this prompt there, and stop.
3. If `taco version` already prints `taco <rev>`, use that. Otherwise install
   taco by the reference's Install section, and tell me which way you used.
   If taco then is not on PATH, show me the line to add to my shell profile
   and stop.
4. Run `taco init <the folder>`: it installs TACO and starts the onboarding in
   a new tab. Show me its `risk:` line.
5. Read init's `onboard:` line. When it says started, tell me the name of the
   new tab to switch to, and that the onboarding there asks me everything
   else. Then you are done: do not answer for me, and change nothing more in
   the folder. When it says not started, show me the line: the command it
   names starts or resumes the onboarding.

Write only in the project folder, a temporary folder and taco's own install.
Do not edit my Claude settings or my shell profile, do not use --edit-user,
and do not open any secret file: the onboarding asks me about those. Leave
init's audit lines to it too. If a command prints FAIL, do what the line says
if that is only about this folder (a prefix in use: pick another with
--prefix); otherwise show me the line and stop.
```

### An existing project: use with caution

```text
Put TACO into my existing project, up to a running onboarding session.

Project folder (a Git repo): ~/code/my-app
I am its only developer, and it has no production users.

1. Read TACO's reference before you run anything. Download
   https://raw.githubusercontent.com/InternetComputerOG/taco/main/REFERENCE.md
   with curl into a new temporary folder and read it from its top through
   "Install and first run, in full", and its section "Who owns what". If that
   fails, clone https://github.com/InternetComputerOG/taco and read
   REFERENCE.md there. Follow it over anything you remember; do not guess.
2. Check its Prerequisites by running each tool's version command, and check
   that HERDR_ENV is 1 and HERDR_PANE_ID is set. If something is missing or
   too old, tell me what it is and how to get it, and stop. If you are not
   inside herdr, tell me to run `herdr` in a terminal, start `claude` in its
   pane and paste this prompt there, and stop.
3. Check the project, read-only: it is the root of a Git repo, on branch
   `main`, with nothing uncommitted or untracked (`git status --porcelain` is
   empty). Look for signs against the fit: more than one commit author, or a
   live deployment with users. If any of this fails, tell me what you found
   and stop; do not commit, stash, rename or move anything to make it pass.
4. If `taco version` already prints `taco <rev>`, use that. Otherwise install
   taco by the reference's Install section, outside the project, and tell me
   which way you used. If taco then is not on PATH, show me the line to add to
   my shell profile and stop.
5. Before init, show me what it will write here: the new paths, and what it
   adds to each file I already have (CLAUDE.md, .gitignore,
   .claude/settings.json). If one of my own files is at a path TACO installs,
   it would be replaced: name it, and stop. If none is, go on. If you try init
   on a copy to see, run it there as `env -u HERDR_ENV taco init`: without
   that it starts an onboarding for the copy.
6. Run `taco init <the folder>`: it installs TACO and starts the onboarding in
   a new tab. Show me its `risk:` line and, from `git status --short`, what
   changed. From here TACO's hooks work in your
   session too: one plain command per call, nothing chained.
7. Read init's `onboard:` line. When it says started, tell me the name of the
   new tab to switch to, and that the onboarding there asks me everything
   else. Then you are done: do not answer for me, do not commit, and change
   nothing more in the folder. When it says not started, show me the line:
   the command it names starts or resumes the onboarding.

Change no file of mine beyond what init writes. Do not edit my Claude settings
or my shell profile, do not use --edit-user, and do not open any secret file:
the onboarding asks me about those. Leave init's audit lines to it too. If a
command prints FAIL, do what the line says if that is only about this folder
and none of my files (a prefix in use: pick another with --prefix); otherwise
show me the line and stop.
```

To type it yourself, see REFERENCE.md: [Install](REFERENCE.md#install) and
[First run](REFERENCE.md#first-run).

---

# User guide

## The first hour

1. **Install** (the prompt above). `taco init` adds files to your project:
   `.claude/` (the skills, hooks and settings), a block in `CLAUDE.md`, lines in
   `.gitignore`, and `work/` (plans, and a list of the work in flight). It
   commits nothing.
2. **Onboarding**, in the tab `<prefix>-onboard`. The prefix (the folder's
   initials unless you change it) starts every session's name. The session asks
   about your project, then commits the install. "None" and "no" are fine answers,
   but name your secret files if you have any. You can change all of it later.
   Say "stop" whenever you like: `taco spawn onboard architect`, in a herdr
   pane at the project's root, picks up where you left off.
3. **A remote.** A run pushes every step, so the project needs an `origin`.
   If it has none, paste this in any Claude session in the project:

   ```text
   This repo needs a Git remote named origin before its first TACO run. If it
   already has one with main pushed, just make sure main tracks it. Otherwise
   ask me which I want: a private GitHub repo (made with gh), an empty repo
   whose URL I give you, or a bare repo in a folder beside this one. Set it
   up, push main with `git push -u origin main`, and show me
   `git status -sb`.
   ```

4. **Your first plan.** The onboarding opens the tab `<prefix>-architect`:
   see [The architect loop](#the-architect-loop).

## The sessions and their tabs

| Tab | What it does | Do you talk to it? |
|---|---|---|
| `<prefix>-onboard` | sets the project up, once | yes, answer its questions |
| `<prefix>-architect` | writes a plan with you | yes |
| `<prefix>-executive-r0` | runs the signed-off plan | when it asks, or when you want to |
| `<prefix>-<unit>` | does one step and is closed | rarely: watch, don't type |
| `<prefix>-update` | finishes a TACO update | yes, answer its questions |

Tabs open and close by themselves during a run. `taco status`, typed in a
terminal at the project's root, shows what is live and what is next.

**You do:** write the brief, answer questions, sign off, accept the result. Keep
your hands off the project's files while a step is running in it: commit your own
edits between runs.

**You don't:** start steps, say "continue", merge, or copy anything between
sessions.

## The / commands

Most of the time you type only the first one. Everything after it is rarely
needed.

| Command | Where you type it | What happens |
|---|---|---|
| `/architect <brief>` | the architect's tab | it investigates, asks its questions, and writes `work/plans/<name>-implementation.md` |
| `/architect kick-off <plan>` | the architect's tab (or just say "start it") | the signed-off plan's executive starts in a new tab |
| `/request-review-and-refresh` | the executive's tab | asks for a [review and refresh](#when-a-review-and-refresh-happens) now |
| `/executive <plan>` | an executive you [start by hand](#start-an-executive-by-hand) | it takes over a run whose executive is gone, and continues |
| `/executive conduct` | an executive you start by hand, on `main` | it runs several plans as [parallel loops](#run-several-at-once) |

`/onboard` and `/update` start by themselves. `/implement`, `/settle`,
`/record-decision` and `/annotate-doc` are for Claude to use.

## The architect loop

Everything you build goes through the same loop: **brief, questions, sign-off,
run, close-out**. *You never have to open the plan and write a sign-off line or
tick a box: tell Claude in the session's chat, and it writes the line for you.*
It has to be your own message, in that session.

An architect's tab closes once its run starts. For a new one, for any plan, type
`taco spawn first architect` in a herdr pane at the project's root. (It refuses
while an architect's tab is open.)

### 1. Brief it

In the architect's tab, say what you want and why; leave the how to it. If you
know them, what done means, what is out of scope, and your limits are worth a
line each.

```text
/architect Build <whatever you want, in as much or as little detail as you
want>
```

### 2. Answer its questions

It reads your code and spec first, then asks everything in **one round**, and
waits. Answer in one message, in words like these:

```text
1. <answer>
2. You decide, and write your reason in the plan.
3. I don't know yet: make it an open item, and plan the rest around it.
4. Change of mind about the brief: <what changed>.
5. It's too early at this stage to know, incorporate into the plan a way to
   find the optimal answer.
```

It then writes the plan, has a fresh agent review it, and sums it up in chat.
Ask for anything you want changed, as often as you like:

```text
Before I sign off: in plain words, what will I be able to run when this is
done, what will still not work, which of your assumptions would hurt most if
wrong, and what is still open? Also change this: <...>
```

### 3. Sign off

Say it in the chat:

```text
The plan is signed off. Write the sign-off for me and start the run.
My answers to its last questions: <1: ..., 2: ...; or "as drafted">
```

To start later, write "do not start yet" instead of "and start the run", and say
"start it" when you are ready. The executive opens in its own tab.

### 4. While it runs

You can go away. To look in, use `taco status`, or ask the executive in its tab:

```text
Where are we? What is done, what is running, what is left, and is anything
open that needs me? Change nothing.
```

Two things can need you:

- **An open item** (`OPEN:` in the plan): a question only you can answer. The
  run works around it, and stops when all that is left depends on it. Answer it
  whenever you like, in the executive's tab:

  ```text
  List every OPEN item in the plan, what each one blocks, and the options you
  see, with your recommendation. I will answer them here.
  ```

  ```text
  Open items: <which>: <my answer>. <which>: go with your recommendation.
  Record each answer in the plan, clear what it blocked, and continue.
  ```

- **A needs-human stop**: the executive stops with a line that starts `STOP:`
  and says what it needs. TACO sends no message of its own, so look at the tab,
  or open it from your phone with Claude Code's Remote Control. Do what it asks,
  then tell it when you're done.

  ```text
  Done: <what you did or decided>. Record it and continue the run.
  ```

To change course in the middle, say so there too:

```text
Change to the plan: <what and why>. Update the steps this affects, say what
it costs, and continue. Steps already running may finish.
```

#### When a review and refresh happens

You need do nothing. Once the running step has finished, a tab
`<prefix>-architect-r1` opens and works for a while. Then a tab
`<prefix>-executive-r1` opens, and the two older tabs close by themselves. From
then on, talk to `-r1` (the next one is `-r2`). The plan's step log has one new
line, marked `review`: what it found, and what changed. A review never changes
your intent or your answers: where it doubts one, it writes an open item.

- **To ask for one now** (an executive seems confused, or keeps going round in
  circles), type `/request-review-and-refresh` in its tab.
- **To change the count**, set `"refresh_units": 10` in `.claude/project.json`
  and commit it, between runs. `0` turns the count off. `"refresh_context"`
  sets the context size the same way (`0` off).

### 5. Close out

At the end the executive measures the plan's "done" list against the code and
stops for you. Try the result first.

```text
Show me how to see each item on the plan's done list for myself, with the
command or the steps, and list whatever is still open or was not checked.
```

Then accept it, again in chat:

```text
I have checked it and I accept it. Tick the close-out for me and finish.
```

Or don't accept it yet:

```text
Not accepted yet: <what is wrong or missing>. Add the steps that fix it, run
them, then come back to me for the close-out.
```

## Versions: the roadmap and the build order

One plan is one *run*. When a goal needs several, keep two files. `taco init`
never writes or changes them: a project can live without them.

- **`work/roadmap.md`**: your versions in order, and ideas for later, so they
  stay out of the version in hand.
- **`work/v<version>-build-order.md`**, one per version: a table of that
  version's runs, and a short brief for each, which that run's architect reads.

`build_order` in `.claude/project.json` names the version in hand. With it set,
a run that closes starts the architect of the next run that is ready. Mark a run
`serial` in its brief unless you want any executive running on `main` to start it
as a [parallel loop](#run-several-at-once), as soon as it is ready.

Paste the first two prompts in a plain `claude` session in a herdr pane at the
project's root.

### Plan a new version

<details>
<summary>The prompt that writes the version into the roadmap</summary>

```text
Help me plan the next version of this project, in work/roadmap.md. Do not
write any code.

What I want from it: <in your own words, as long as you like>
Version number: <such as 0.1.0, or "you propose it">

Read CLAUDE.md, work/roadmap.md if there is one, work/ledger.md, and what is
built today. Then ask me, in one round, what you need to know. After I answer,
write the version's section in work/roadmap.md: its purpose (quote my words),
what it leaves out, what must be true for it to be done, its build order's
path work/v<version>-build-order.md, its status (planned), and notes for later
versions. Keep every other section as it is. Commit it with
`taco commit -m "Roadmap: version <version>" work/roadmap.md`, show me the
section, and stop.
```

</details>

### Write its build order

<details>
<summary>The prompt that splits the version into runs, each with a brief</summary>

```text
Write the build order of version <version>: work/v<version>-build-order.md.
Do not write any code.

Read its section in work/roadmap.md, then .claude/harness-spec.md section 15
and section 4 of .claude/skills/executive/references/ends.md, which own the
file's format. Split the version into as few runs as make sense, each one
something I can see working when it closes. The file has:
- "## How to use": a few lines on the table. I sign off each plan myself: do
  not delegate sign-off.
- "## Runs": a table with the columns run, after, status, doc. A run id is 1 to
  8 characters of a-z and 0-9; after is the ids it must follow, or —; every
  status is planned; every doc is —.
- "## Parallel runs": the start rule, in a line or two.
- "## Briefs": one "### <run id>" section per run: an **Entry:** line (the
  runs it comes after, or "none") ending in " · serial" unless I said it may
  run in parallel, then what it builds, what done means, what it leaves out,
  and my words it serves.
- "## Change log": one line per change, newest last.
Runs that may run in parallel: <"none", or the parts of the work that may>

Set "build_order" in .claude/project.json to the file's path; if it names
another version's file whose runs are not all closed or dropped, ask me first.
Run `taco next --run`: the first run must print START, the others START or
WAIT with the reason you expect. Fix the file until they do. Commit with
`taco commit -m "Build order: version <version>"` and both files by name, then
show me the runs, what each waits for, and stop.
```

</details>

### Start building it

In a fresh architect's tab (`taco spawn first architect`), one run at a time:

```text
/architect Run <run id> of work/v<version>-build-order.md: your brief is its
"### <run id>" section, read it word for word. Ask me what it leaves open.
When you commit the plan, set the run's row to running, with the plan's path
in its doc cell and a change-log line; the plan's close-out sets it to closed.
```

### Run several at once

The project needs a GitHub `origin` and `gh`. [Start an executive by
hand](#start-an-executive-by-hand) and type `/executive conduct` in it. It
starts each run that is ready and not marked `serial`, each in its own herdr
*workspace* (a group of tabs) named `<prefix>-<run>`, where its architect asks
you its questions and waits for your sign-off. It merges each finished loop into
`main` and cleans it up.

## The corpus: your project's spec

The *corpus* is your spec as Markdown files in `docs/`, where each section carries
a short label: an id, a one-line claim, and when to read it. Sessions ask for
the section they need, `taco corpus` checks the labels and cross-references, and
`docs/decisions.md` keeps every change with its reason.

### Add the corpus

Say yes to it in the onboarding, or add it later, in a plain `claude` session in
the project:

<details>
<summary>The prompt that adds the corpus to a project</summary>

```text
Add TACO's corpus to this project. Read taco's REFERENCE.md, "The corpus
module" (https://raw.githubusercontent.com/InternetComputerOG/taco/main/REFERENCE.md,
or `taco init --help` if you cannot fetch it). The tree must be clean: check
first. Run `taco init . --corpus`, put the Look up and Decisions lines it
prints in CLAUDE.md in place of the old two, run `taco corpus` and
`taco verify`, and commit what changed by name with `taco commit`. Edit
nothing outside this repo.
```

</details>

### Add a spec file

One document per session: start a new `claude` at the project's root for each.

<details>
<summary>The prompt that labels a document and checks it against the rest</summary>

```text
Add this document to the project's corpus, and integrate it fully:
<a path, or paste the text at the end of this message>
Its file name under docs/: <such as product.md, or "you choose">

1. Read docs/toc.md, then `taco describe --route docspec`, and
   `taco describe --span docspec.migration`.
2. Put the text in docs/ word for word and commit it as it is, so that what
   you add can be told apart from what I wrote.
3. Follow /annotate-doc for it: a head block, and an annotation for every
   section. Change none of my words. Use areas that
   .claude/project.json's corpus.areas lists; if it only has "all", use that.
4. Add its row to docs/toc.md. What it wins on must not overlap another
   file's.
5. Run `taco corpus` until it prints OK, then check that
   `taco describe --route docs/<its file name>` lists every section.
6. Compare what it says with the rest of the corpus and with the code. Show me
   each contradiction, and each fact two files now claim to own, with your
   recommendation, one numbered list. If there are any, commit step 5 first,
   and wait for my answers: record each with /record-decision and run
   `taco corpus` again. If there are none, say so.
7. Run `taco verify`, commit the changed files by name with `taco commit`, and
   show me the toc row, the sections, and the OK lines.
```

</details>

### Change a spec

Tell any session what is true now:

```text
The spec changes: <what is true now, and why>. Use /record-decision: find the
section that owns this fact, edit it, log the decision, run `taco corpus`, and
commit. Then list the code that no longer matches; do not change it yet.
```

## The tools a step gets

A step gets none of your MCP servers and plugins, except:

- **By the project:** the MCP servers that an agent in `.claude/agents/` (its
  `tools:` line) or a skill in `.claude/skills/` (its `allowed-tools:` line)
  names, for each unit and architect.
- **By the plan:** what a `Tools:` line in the step's block names, such as
  `Tools: exa@synced`, for that step alone. You need not write it: a step that
  misses a tool stops, and the executive adds the line.

`taco tools`, typed at the project's root, prints each server and plugin you
have, the name a `Tools:` line takes, and whether it is ready. TACO installs
nothing and logs in to nothing. A server that needs a login needs it once from
you: `/mcp` in a plain `claude` session.

## Updating, stopping, getting help

### Update TACO

Get the new version ([Install](REFERENCE.md#install)), then run `taco update
<folder>` in a herdr pane, with no run in progress. If something needs a
decision, an update session opens in the tab `<prefix>-update`. If you change
TACO's files yourself, log what and why in `.claude/customizations.md`: the
update merges by it.

### Pause and resume a run

Tell the executive:

```text
Pause: stop your background taco wait and start nothing more. Let a unit that
is running finish. Tell me when nothing is live.
```

Later, in the same tab: "Continue the run." If that tab is gone (you closed it,
or the machine restarted),
[start an executive by hand](#start-an-executive-by-hand) and type
`/executive work/plans/<name>-implementation.md` in it. It takes over from disk.

### Start an executive by hand

In a herdr pane at the project's root, type `taco session executive`. It prints
one line of flags, such as `--model … --effort …`. Put that line at the end of
this command:

```sh
claude --settings '{"outputStyle":"executive"}' --remote-control <prefix>-executive-r0 <those flags>
```

### End a session

`/exit` in its tab, or `taco end <name> <pane>` at the project's root (`herdr
agent list` shows the panes).

### Take TACO out

Do this before you delete the `taco` program: while its hooks are in
`.claude/settings.json`, a missing `taco` blocks every command and edit. Commit
your own work, then have Claude undo the install's commits (the
onboarding's, whose subjects start `onboard:`, and any update's), keeping your
plans in `work/` and any later edits of yours. Remove the lines TACO added to
`autoMode.environment` in your own Claude `settings.json`.

### Something went wrong

Paste this in a plain `claude` session in the project:

```text
Something is off with TACO here: <what you saw, with the exact line>. Read
taco's REFERENCE.md on it
(https://raw.githubusercontent.com/InternetComputerOG/taco/main/REFERENCE.md)
and .claude/harness-spec.md, look at `taco status`, the last lines of
work/scratch/verify.log and `git status -sb`, and tell me the cause and the
smallest fix. Change nothing, end no session and delete nothing until I say
so.
```

Still stuck? [Open an issue](https://github.com/InternetComputerOG/taco/issues)
with the exact line and `taco version`, and nothing secret.

## Reference and contributing

[REFERENCE.md](REFERENCE.md) has every command, file, flag and hook. It is
written for your AI assistant first: point a session at it with your question.
Pull requests are welcome: see [Contributing](REFERENCE.md#contributing). MIT
licensed ([LICENSE](LICENSE)).
