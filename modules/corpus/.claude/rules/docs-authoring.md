---
paths: docs/**/*.md
---

# Corpus documents

Form is owned by `docs/doc-spec.md`; read its spans with `taco describe --route
docspec`. Content is owned by the document.

**Annotate, never rewrite.** Read the body to fill the annotation; do not edit
the body to suit the annotation. Migration acceptance is mechanical: strip the
annotations and diff against the original — empty except approved heading
promotions.

Cite span ids, never section ordinals. Cite only ids `taco describe` resolves.
A deliberate counter-example goes in a fenced block or carries
`<!-- xref: example -->`.

`owns` once per fact across the whole corpus. A document reproducing a table it
does not own declares `mirrors=<source-span-id>`; a mirror whose content holds
is refreshed with `taco corpus --refresh-mirrors`, never cosmetically edited.

Ids are immutable. A wrong citation is fixed at the citation; renaming a span
to match a citation is backwards — that is a retirement with a tombstone.

After any edit, run `taco corpus`.

A change to what a span says is `/record-decision`: the span edit plus one
`docs/decisions.md` entry.
