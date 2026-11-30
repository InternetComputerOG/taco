---
paths:
  - ".claude/**"
  - "CLAUDE.md"
---

# Editing the harness

`.claude/harness-spec.md` owns this folder. Read the section you are changing
before changing it; do not infer the design from the files.

Division of labour, and nothing is said twice:

- **Rules** carry judgement and constraints, one activation each: `paths:`
  frontmatter, or none (always-on, counted against the always-on cap).
- **Skills** carry procedures — the order to work in. Depth goes to
  `references/`, not into SKILL.md.
- **Hooks** carry boundaries. They act; they never explain.
- A rule never restates `CLAUDE.md`, a skill or a spec section.

A hook edit gates your own next tool call; run `taco check` after
it.

An edit to a harness-owned file (harness-spec §4), or to `CLAUDE.md`'s
harness block, adds or updates its entry in .claude/customizations.md in
the same commit: the file or block, what changed, and why. `taco update`
merges by it.

A change explains itself in its own commit, naming the failure it answers.
Add a rule only after the same mistake in two runs. Prefer, in order: fix the
skill → add a hook → add a rule.
