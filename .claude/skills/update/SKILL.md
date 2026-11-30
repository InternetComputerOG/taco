---
name: update
description: Finish a taco update, keeping the user's harness edits by .claude/customizations.md; the first prompt of the update session taco update or taco spawn update architect starts.
disable-model-invocation: true
---

# Update

`taco update` has just moved this install to a new harness version. It wrote
the clean merges, left each conflict in place with git's markers, and listed
every path still to settle in `work/scratch/update.md` (the old and new
versions, one line per path and its state). .claude/customizations.md is
the user's log of their harness edits: one entry per file or `CLAUDE.md`
block, what changed and why. Ask only what the log does not settle. Plain
words, short turns; one question per turn, in plain text, then wait.

## 1. Each path, by its state

Read `work/scratch/update.md` and .claude/customizations.md, then:

- **conflict**: resolve the markers against the path's entry, keeping what
  it names on top of the new version. No entry, or one that does not settle
  it: ask.
- **nobase**: compare the file with the new payload's (`env -u HERDR_ENV taco
  init <a new folder in the session's scratchpad>`, with `--corpus` where the
  module is installed, writes it there) and keep only what the log names.
- **dropped**, **restored**: ask whether the customization still applies;
  delete or keep the file by the answer.
- **merged**: check the result against its entry.

Then check every entry still holds in its merged file. A user change you find
with no entry gets one, written as the harness rule says.

## 2. Close

No `<<<<<<< ` line may remain. Run `taco update --done`, then `taco verify`
to `OK`, then commit the update's paths, .claude/customizations.md and
`.claude/harness-manifest.json` by name. Tell the user it is done.

If the user stops: say which paths are left, and that
`env -C <root> taco spawn update architect` resumes.
