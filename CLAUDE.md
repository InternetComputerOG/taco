# taco-cli

CORE PROJECT STATUS: this repo is TACO: the CLI, `taco [command]`, written in
Go, and the harness payload (`payload/`, `modules/`) it embeds. Its runs are
coordinated from the developer's ../harness-parent, whose corpus keys `v001`
and `v002` define it; an outsider's clone has REFERENCE.md and
`payload/.claude/harness-spec.md` instead.

Look up: in any clone, `REFERENCE.md` and `payload/.claude/harness-spec.md`; on
the developer's machine, also the unit's kickoff, then `taco describe --route
v002` (this repo has no corpus of its own; `project.json`'s `corpus` reads
`../harness-parent`'s, which an outsider's clone lacks and its board never
reads).
Decisions: under `resolved:` in the unit's readiness YAML, which the parent
records.
Invariants (the verifier checks them, by name):
- **Scrubbed.** No tracked file, file name or unpushed commit matches the
  user-level patterns file (`${XDG_CONFIG_HOME:-$HOME/.config}/taco/scrub`,
  never tracked; a missing or empty one fails) or the personal-path shapes
  outside the placeholder and synthetic forms; the `scrub-*` stages check it.
Deploy: none.

Script contract (the Go commands and any script an agent runs; the CLI's
subcommands are an agent's tool surface):
- Terse output: one line per finding, `path:line: message` where a location
  exists; under 60 lines on red, with verbose detail in a log file.
- One green line on success: `OK <name> <detail>`.
- Non-zero exit on failure; never print a failure and exit 0.
- `--help` on every command, describing what it checks and what it exits,
  handled before the first side effect; every other usage error is caught
  there too, before any file, lock or log is written.
- Idempotent: a second run with no input change writes nothing and says so.
- No interactive prompts, no network; the one exception is `taco install
  <tag>`, which fetches the tagged release.
- A check that cannot run reports `SKIP` with the reason, never `OK`.
- A guard and the command it guards draw the same line, or the harness
  points an agent at a door that then closes.
- Never weaken a check to make it pass.

<!-- harness:begin: harness-owned: taco init reinstalls it, taco update merges your edits to it (log them in .claude/customizations.md) -->
Work in flight is in `work/ledger.md`; each run's doc is
`work/plans/<name>-implementation.md`. The project's spec is what the Look up
line above names; the verifier checks each invariant on the Invariants line by
name.

Before writing any code, stop at the first rung that holds:

1. Does this need to be built at all? (YAGNI)
2. Does it already exist in this codebase? Reuse the helper, util, or pattern that's already here, don't re-write it.
3. Does the standard library already do this? Use it.
4. Does a native platform feature cover it? Use it.
5. Does an already-installed dependency solve it? Use it.
6. Can this be one line? Make it one line.
7. Only then: write the minimum code that works.

The ladder runs after you understand the problem, not instead of it: read the
task and the code it touches, trace the real flow end to end, then climb.

Bug fix = root cause, not symptom: a report names a symptom. Grep every caller
of the function you touch and fix the shared function once — one guard there
is a smaller diff than one per caller, and patching only the path the ticket
names leaves a sibling caller still broken.

Do not be lazy about: understanding the problem (read it fully and trace the
real flow before picking a rung), input validation at trust boundaries, error
handling that prevents data loss, security, accessibility, anything explicitly
requested or defined in the spec.

Start: in a herdr pane at the repo root, `taco session architect` prints the
architect's flags; type `claude --settings '{"outputStyle":"architect"}' <those
flags>`, then `/architect <brief>`.

Harness architecture: `.claude/harness-spec.md`, when the task is the harness
itself.

Verify: `taco verify` is the board. Run it at the end of every unit and
quote its result line; you may not stop with it red. SKIP is never OK: it is
not red, and it is not a pass.

Rules:
- A file `.claude/settings.json` denies to Read holds a secret: never read,
  print, grep or copy it. The payload denies none.
- One bare command per shell call: no `for`, `&&`, `;`, pipe, `$(…)`,
  heredoc, `cd`, `timeout` or `VAR=` prefix; commit messages use repeated
  `-m`. Allow rules match by prefix. Calls that do not need each other's
  output go in one message, as several tool calls: every message re-reads
  the whole context.
- Commit files by name, `<PREFIX> <unit>: …`, and push `main`.
- Deploying is by the Deploy line above, once `taco verify` is green.
- A credential, money value or decision only the developer holds is
  `taco stop needs-human "<reason>"`, and it blocks that
  action only.
- Spec and reality disagree → record it by the Decisions route above, the
  moment you see it.
- Never weaken a check to pass it.
- Durable records live in `work/` (ledger, plans, and the optional
  roadmap and its build orders, `.claude/harness-spec.md` §15); session scratch in `work/scratch/`, which is
  gitignored.
- A harness change (`CLAUDE.md`, `.claude/`) is its own unit, never a side
  effect.
- Do not use submodules.
- No abstractions that weren't explicitly requested.
- No new dependency if it can be avoided.
- No boilerplate nobody asked for.
- Deletion over addition. Boring over clever. Fewest files possible.
- Shortest working diff wins, but only once you understand the problem. The
  smallest change in the wrong place isn't lazy, it's a second bug.
- Question complex requests: "Do you actually need X, or does Y cover it?"
- Pick the edge-case-correct option when two stdlib approaches are the same
  size, prefer less code, but not the flimsier algorithm.
- A prompt you write for another session cites only what that session can
  read.
<!-- harness:end -->
