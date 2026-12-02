# Required elements of an implementation doc

Not a template. The architect chooses the structure per task; a doc the
executive can run has every element below, under whatever headings fit.

1. **Header.** Name, date, a status line, the brief it came from, and the literal line `Commit prefix: <NAME>` (subjects are `<NAME> <unit>: …`).
   The brief is scratch, deleted at the next run's kick-off, so the doc carries
   everything it needs from it.
2. **Authority.** `signed-off: <date | pending>` at the top, written by the
   developer, or by the architect when the developer says so in its session
   or where the brief or the build order
   (project.json `build_order`, harness-spec.md §15) delegates it
   (`../SKILL.md` §5). The doc is a living document: every section, intent
   and done included, is the architect's and the executive's to change as the
   work teaches, each change with a step-log line. The developer's answers
   are recorded as answers, not as a section closed to change.
   - **Routine actions** are granted as often as the work needs, never
     counted, never confined to a step, never made a developer row: spec
     edits, deploys through the project's deploy command (`CLAUDE.md`),
     harness edits, every writable path. Nobody can predict what execution
     will need.
   - **The true limits** are all the authority lists, each an
     escalate-to-human condition:
     - a credential this environment does not hold;
     - a money value only the developer sets;
     - the spend cap the doc sets, and any purchase over it;
     - security or data loss;
     - production user impact;
     - a unit with no measurable progress in three hours (a long unit that
       keeps landing work is not one);
     - the developer close-out row.
   - **`Writes:` lists** are scope guidance. A unit widens one to wherever
     the fix lies, with a recorded line.
   - **The return-to-architect conditions:** a non-goal in the way, or a
     discovery that falsifies the intent restatement. Every other change of
     shape is the executive's, with a step-log line.
3. **Intent restatement, done definition, out of scope.** Done is measured
   on what runs, never on a spec alone.
   - A doc planning rows of the build order builds them and proves them
     where they run, unless the developer opts out in words.
   - Its question round names what will still not run when the doc closes.
4. **Context map.** Affected spec, code paths and external resources by
   verified address. Every harness touch — context delivery, guards,
   cross-references — listed as a unit.
5. **Assumption and open registers.** `A<n>: … because: … verified by:
   <phase>`, `OPEN: … owner: <who>` and the findings line
   `F<n> · <what> · route <1–4> · <outcome>` (`../../executive/references/ends.md` §2). Append-only; resolved by filling in,
   never by deleting.
6. **Decisions with reasoning.** Id, decision, options rejected, `because:`.
   One for every new module, abstraction, resource or config surface.
   A deferral is only for a blocker the run cannot clear itself (element 2's
   true limits), and it carries that reason.
7. **Phased checklist** (mandatory; the executive manages and extends it).
   Per unit: objective; entry conditions; exit criteria; handoff artifact;
   session kind (`/implement`, or `/settle` for an iteration pass); a `Tier:`,
   one of smartest, smarter, common or quick (the unit roles of
   `.claude/project.json` `sessions`, whose `use` lines say which fits),
   `common` by default and smartest only with its reason stated beside it,
   and `Tier: deploy` for a unit that runs the Deploy line; `Writes:`;
   dependencies (units of one repo run serially unless every rule of
   `../../executive/references/groups.md` §1 holds, and then the
   map carries its `Parallel:` line);
   an `Entry:` gates only by this doc's row ids (`Entry: <id> ticked.`, or
   `Entry: none.`), so a condition no row holds is a developer row before
   the unit, named there, never words or an `OPEN:` (`taco kickoff --check`
   FAILs those, and `taco wait` holds the unit);
   a `Refresh:` line under a phase heading, where the run needs fresh eyes
   once that phase's units are all ticked (none by default): that phase
   closes with a `/settle` unit whose pass starts with the phase-mark audit
   of the records, `taco record` rewrites the line to `Refreshed: <date>`,
   and an architect's review and refresh follows, which the cleared-unit
   count starts too, with no line in the doc (`review-and-refresh.md`;
   `../../executive/references/ends.md` §3); a kickoff
   block in the shape `Session: … Writes: … Context: … Do: … Done: …`, plus
   `Record: …` only where it differs from `/implement` §7. `Session:`
   defaults to `/implement` in the doc's repo on its branch, and a block may
   omit it. Units whose `Writes:` are disjoint by repo run at once: `taco
   wait` spawns a unit whose `Writes:` all lie in one child in that child's
   checkout, beside this repo's unit, and a unit writing both repos stays
   this repo's and writes the child by `git -C`. `Writes:` stands at column 0 or as a
   `- **Writes:**` bullet. `Tools:` (names from `taco tools`, comma-separated,
   on a line of its own) only for an MCP server or plugin the unit cannot do
   without, never one that might help; the project's agents' and skills' own
   load by themselves. A heading carries `(review point)`, or `(review point; <a note>)`, where its unit
   closes a phase, is a `/settle` pass, a merge unit, or deploys work no
   review point has read (nothing is deployed unread); `taco kickoff`
   renders the review base from it, and no other unit runs a reviewer but
   one its own procedure names. One
   `- [ ] \`evidence:\`` line, ticked only with a file@commit, a run id or a
   decision id: `[ ]` not yet run. Developer close-out rows
   are marked as such and ticked by `../../executive/references/ends.md` §3.
   A chained run's close-out: where the doc's
   build-order run row has a next run, its X.1 (the executive) cites
   `../../executive/references/ends.md` §4 and pastes no spawn command,
   and its X.2 developer close-out is marked non-blocking. Its chain and
   cold-start done criteria name "the next startable runs", never one next
   run, since the chain may start several as loops, and hold for each. The last run
   starts nothing. A discovery phase's output is the detailed checklist of
   the phases after it; each phase ends in a decision gate. A blocked unit
   fixes the blocker where it lies, as its own unit added with a step-log
   line, then resumes. `deferred: <dependency>` is only for a blocker the run
   cannot clear itself and keeps its failing evidence, and
   `waived: <reason>` is for a row that cannot pass without inventing data.
   Neither is ever deleted. Re-plan triggers are
   expected events, each with its route, never a stop. A not-written list
   names a file a tool writes with its tool, instead of forbidding the write.
   Standing lines state no review or board rule of their own; they say
   "Reviews follow `/implement` §6 as installed".
8. **Status and step log.** Append-only: `<date> · <unit> · <amendment or
   decision, a D-id in its text> · <reason>`, written before the step is
   edited. Standing rule: a `Writes:` list is widened by a step-log line,
   never by a note left in the session — and never past the writable paths.
   The step log is the doc's last text: nothing follows it, so an append
   anchored on its last line has no trailer to swallow.
9. **Completion report.** Every session ends with the readiness YAML
   (`../../settle/references/readiness-report.md`). Cite it; do not copy it
   into the doc.
10. **Direction, not prediction.** The drafted units are a starting
    direction that the executive reshapes freely, not a forecast. The doc
    carries a **done path**, the one outcome every decision is judged
    against; an **exit test**, measured at X.1 (for example, the done path
    green twice on the latest deploy, every open question routed, every
    discovery given a home); and the run's own re-plan triggers. A `/settle`
    unit is planned only where a phase carries `Refresh:`; the executive
    adds one on need (an open route-1 or route-2 item, a red board, a failed
    exit test). Each discovery is routed by
    `../../executive/references/ends.md` §2's four routes.

## Principles — what driving one cost

- **A number in evidence is measured**, or the line says it is unmeasured.
  Never "about N": an estimate in an evidence line routes work.
- **Environment and permission facts carry a date** and the observation that
  would overturn them, as a provider fact does. Written as a durable
  conclusion, one propagated into a procedure and misrouted a day of work.
- **Say "gates nothing" up front.** A step or row that gates nothing on the
  done path says so first, so the executive does not serialize behind it —
  and does not re-run audit rows for their own sake.
- **No soft review requests.** A step carries a developer close-out row or asks
  for no review at all.

## Review rubric (the fresh-agent pass)

- Can a cold session run unit 1 from the document alone?
- Does every unit have an exit criterion a reader can check?
- Is any fact stated that was not read — an unlabelled assumption?
- Is every new surface justified with a `because:`?
- Is every harness touch a unit rather than a side effect?
- Does the doc close any section to the architect or executive?
- Does each discovery phase name the artifact the next phase consumes?
- Does anything add complexity the done path does not need?
- Is any step's Done really a downstream unit's done-when? A step that hands
  off is done when the handoff is made and recorded.
- Is any number in an evidence line, spend aside, an estimate?
- Does the doc cap or confine any routine action, or plan as if execution will
  go cleanly?
