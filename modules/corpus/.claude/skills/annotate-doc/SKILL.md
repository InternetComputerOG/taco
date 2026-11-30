---
name: annotate-doc
description: Migrate or repair one corpus document's annotations per docs/doc-spec.md (docspec.migration). Use for a migration step, a missing head block, or a corpus form gate failure.
---

# Annotate one document

One document per session. Annotation is **additive**: you are adding metadata,
not improving prose. The form is owned by `docs/doc-spec.md`; read its spans
with `taco describe --route docspec`, not the whole file.

Follow `docspec.migration` (`taco describe --span docspec.migration`), steps 1–7,
with these that the span leaves to its neighbours:

- `areas` comes from `.claude/project.json`'s `corpus.areas`; every field gets
  a value, an em dash, never blank.
- **Never resolve a cap by cutting content.**
- Step 6 is one call: `taco corpus`.
- Step 7 strips the annotation comments (the head block and every `span` and
  `item` comment) from both files before the diff. A
  change to what the document says is `/record-decision`, in its own step.

Run the `spec-reviewer` agent once on the result before you commit: later units build
on this document. No second pass but `/implement` §6's exception.
