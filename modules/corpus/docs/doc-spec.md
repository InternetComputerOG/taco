<!-- doc key=docspec class=mechanics
     owns="head block schema | span annotation schema | span id grammar | document classes | caps by class | fact-ownership declarations | corpus form gates"
     wins="document form"
     defers="—"
     glossary=—
     local-refs="§N | §N.N" -->
# Document specification

Pattern: annotate, don't rewrite. Structure is additive; prose is preserved.  
Not: summarising, condensing, reordering, converting narrative to tables, or imposing one outline on every document.

## 1. Charter
<!-- span id=docspec.charter claim="This file owns the machine-readable layer over the docs/ corpus and never owns what a document says; it loses on content and wins on form." areas="—" n="—" load="deciding whether a corpus change is form or content" skip="application code work, runtime behavior" owns="doc-spec scope boundary" -->

- **This file owns:** the machine-readable layer over the corpus in `docs/` — head blocks, span annotations, addressing, fact-ownership declarations, size discipline per class, and the generated indexes that fall out of them.
- **This file never owns:** what any document says. It adds an addressing and routing layer around existing prose. A migration that deletes a sentence, merges two examples, or shortens a rationale has failed, regardless of how clean the result looks.
- **Conflict rule:** `docs/toc.md` names the winning file per concern. This file loses to every body document on content and wins over all of them on form. Where a body document's native structure and this file's defaults disagree, §10 names which wins.
- **Consumers:** `taco corpus` and `taco describe`, sharing one parser. Every generated artifact in `docs/` is a function of the annotations defined here.

Integrity test: an agent handed one span, its document's head block, and the glossary (when the corpus has one) can act on that span correctly without opening any other file.

## 2. The invariant
<!-- span id=docspec.invariant claim="The span, not the document, is the unit of hashing, citation, staleness, and loading; documents have no length limit and spans have a hard one." areas="—" n="—" load="any corpus form question, sizing a document or a span" skip="application code work" owns="span-as-unit invariant|document length policy" -->

**The span, not the document, is the unit of everything.** Hashing, citation, staleness, and loading all operate on spans. A document is a container of spans and a narrative ordering over them.

Two consequences that resolve the tension between "optimize for a limited context window" and "lose no detail":

- **Documents have no length limit.** Length is not the problem; unaddressable bulk is.
- **Spans have a hard length limit (§9).** A span over its cap is split into child spans, never trimmed. Splitting increases granularity and loses nothing; trimming loses content. The cap is the mechanism that converts "this document is too big to load" into "load these three spans."

Everything else in this file is machinery for that invariant.

## 3. Corpus and classes
<!-- span id=docspec.classes claim="Six document classes fix required head fields, addressing form, and caps; markdown under docs/ that toc.md does not list is not a spec." areas="—" n="—" load="adding a corpus file, assigning a class, writing the form gate" skip="application code work" owns="document class set|class-to-file assignment" keys="Class:catalog..index" -->

Every file listed in `docs/toc.md` carries a class. The class determines required head fields, addressing form, and caps — per span, or for one class per whole document (§9).

| Class | Files | Shape |
|---|---|---|
| `catalog` | an architecture document | Enumerated entries under grouped headings; each entry independently citable |
| `reference` | a product document | Fact tables, definitions, scope and open questions; low narrative content |
| `guideline` | a style guide | Rules with examples; consulted, not read through |
| `mechanics` | this file | Maps and commands; heavily cross-referenced |
| `glossary` | the glossary, if the corpus has one | Always-loaded preamble; at most one per corpus |
| `index` | `toc.md`, `spec-lock.json` | Never annotated. `toc.md` is **authored**, one row per corpus file (§10.4); `spec-lock.json` is generated from span annotations and never hand-edited |

Markdown under `docs/` that `docs/toc.md` does not list is not a spec and carries no annotations. `docs/decisions.md` is unlisted on purpose: it is the decision record, not a spec, so the corpus gates skip it, and `taco corpus` reads it for citations only. It reads it as dated history: an entry cites what was live when it landed, so an id or keyed row a later decision retires still resolves there, and only a token that never named a span fails. A retired key needs no kept row.

## 4. Addressing
<!-- span id=docspec.addressing claim="Four addressing forms cover the corpus: span ids on headings, item anchors on list entries, keyed rows on tables, and the citation grammar over all three." areas="—" n="—" load="citing anything, choosing an address for a new fact" skip="application code work" -->

### 4.1 Span ids
<!-- span id=docspec.span-ids claim="Every span carries an immutable id of doc-key plus slugs; ids never renumber, are never reused, and survive a retitle." areas="—" n="—" load="assigning an id, retiring a span, resolving a dangling citation" skip="application code work" owns="span id grammar|doc key set|id immutability rule" -->

Every span carries an immutable id: `<doc-key>.<slug>[.<slug>]`.

Doc keys are the `key=` of `docs/toc.md`'s own head block and of the head block of each document it lists: a document declares its key once, and adding its row to `docs/toc.md` adds the key to the set.

`toc` belongs to `docs/toc.md`, which carries a key like any other file even though its class exempts it from spans (§10.4). A key with no document is indistinguishable from a typo at the point where it matters, which is `taco corpus` resolving a citation, so the set holds only keys a listed document declares.

- **Ids never renumber.** `§7` is a reading aid; `docspec.ownership` is the address. Inserting a new §5 renumbers every heading and breaks nothing, because no machine cites ordinals.
- **Ids are never reused.** A deleted span is tombstoned in `spec-lock.json` under `tombstones`, optionally with `replaced_by` (`taco corpus --retire`). A citation to a retired id fails `taco corpus` and names the replacement when one exists.
- **Ids are stable across a rename.** Retitling a heading does not touch its id.
- Slugs are lowercase, hyphenated, derived from meaning rather than position. `docspec.class.catalog`, not `docspec.s10.1`. <!-- xref: example -->
  (That second id is deliberately not real: illustrative ids in prose must
  otherwise resolve, so a counter-example carries the `xref: example` marker
  and `taco corpus` skips the line.)

### 4.2 Item anchors
<!-- span id=docspec.item-anchors claim="A list entry that is a citation target carries an inline item anchor; the enclosing heading stays the span and the item is a hash sub-unit, not independently loadable." areas="—" n="—" load="making a list entry addressable" skip="application code work" owns="item anchor semantics" -->

Where the addressable unit is a list entry rather than a heading — a rationale bullet, a reusable component, one step of a procedure — the entry carries an inline item anchor and the enclosing heading remains the span:

```
7. Diff the body against the pre-migration file. <!-- item id=<span-id>.<slug> -->
```

An item id is its span's id plus one slug (`docspec.migration.acceptance`). Item anchors are collected from every line of the span, fenced or not, so an example inside a code block uses a placeholder id, as above.

Items inherit their span's `areas`, `load`, and `skip` unless they override. An item is a citation target and a hash sub-unit; it is not independently loadable.

### 4.3 Keyed table rows
<!-- span id=docspec.keyed-rows claim="A table whose rows are addressable declares a key column and rows are cited as span-id#key; keys are unique within the span, and a renamed key is a retired key." areas="—" n="—" load="making table rows addressable, citing one row" skip="application code work" owns="keyed row addressing|key stability rule|unkeyed table addressing" -->

Where the addressable unit is a table row, the span declares a key column and rows are addressed as `<span-id>#<key>`. No per-row anchors; markdown tables do not tolerate them.

`docspec.caps#mechanics` · `docspec.head-block#key`.

Keys must be unique within the span and stable. A renamed key is a retired key.

A table that cannot declare `keys` at all — the two shapes are named in `docspec.span-annotation` (§6) — is addressed by its enclosing span id alone. Row-level addressing is a property a table earns by shape, not one every table has.

### 4.4 Citation grammar
<!-- span id=docspec.citation-grammar claim="Prose cites a span id, keyed row, or item id, optionally with a human ordinal; a bare ordinal needs either a resolvable id beside it or a declared local-refs form." areas="—" n="—" load="writing or checking a citation" skip="application code work" owns="citation grammar|bare-ordinal allowance" -->

Prose cites `<span-id>`, `<span-id>#<key>`, or `<item-id>`, optionally followed by a human ordinal in parentheses.

> …is capped per class (`docspec.caps`, §9).

Bare-ordinal citations (`§4.4`, `M3`, `Step 2c`) are readable and are permitted in body prose *provided* a resolvable id accompanies them or the target is in the same document and declared in that document's head `local-refs`. `taco corpus` resolves both forms and fails on a dangling target in either.

Not a citation: text in fenced code blocks, annotation lines, placeholder and glob forms (`docspec.<slug>`, `docspec.class.*`), path segments (`docs/toc.md`), and any line carrying the `<!-- xref: example -->` marker. `taco corpus --help` lists the exemptions in full.

## 5. Head block
<!-- span id=docspec.head-block claim="One head block per body document, carrying key, class, owns and wins, and optionally defers, glossary and local-refs; every field is authored." areas="—" n="—" load="adding a head block, repairing a form gate failure" skip="application code work" owns="head block field schema" keys="Field:key..local-refs" -->

One per body document, the first line of the file, before the H1.

```
<!-- doc key=arch class=catalog
     owns="system architecture | invariants | data model"
     wins="system behavior | invariants"
     defers="prod:scope and open questions | style:code appearance"
     glossary=docs/glossary.md
     local-refs="§N | §N.N" -->
```

"Required: all" below means every **body** document — the non-`index` files `docs/toc.md` lists. The `index` class is different in kind and is covered after the table.

| Field | Required | Meaning |
|---|---|---|
| `key` | all | Doc key from §4.1, unique across the corpus |
| `class` | all | From §3 |
| `owns` | all | Concerns this document is canonical for |
| `wins` | all | Concerns where this document wins a conflict. The enumerated form; `docs/toc.md`'s wins-on cell is its one-line summary and need not appear verbatim |
| `defers` | optional | `doc-key:concern` pairs this document must not contradict, or `—` |
| `glossary` | optional | The glossary file every session loads first, where the corpus has one |
| `local-refs` | optional | Bare-ordinal citation forms this document uses internally, for `taco corpus` |

Every head field is authored once and changes rarely; the head carries nothing generated. The corpus rev is one number and it lives in one place, `docs/spec-lock.json`.

**`wins` entries are disjoint across the corpus.** Two documents winning the same concern makes the conflict rule circular at exactly the moment it is consulted. Qualify instead, matching the `owns` phrasing.

**Index files.** The generated lock carries no head block at all, since a head block declaring `owns` on a file that owns nothing would be a fact with no source. `docs/toc.md`, the one authored index, carries `key` and `class` only: it has no spans to count, and `owns` / `wins` / `defers` / `glossary` describe how a document participates in conflict resolution, which a membership list does not do.

## 6. Span annotation
<!-- span id=docspec.span-annotation claim="One annotation line after each heading carries id, claim, areas, n, load, and skip; claim lives in the annotation so adding one touches no prose." areas="—" n="—" load="annotating a document, writing an index generator" skip="application code work" owns="span annotation field schema|areas value set|claim word limit" keys="Field:id..keys" -->

One line, immediately after the heading, before the body. Fields are `key=value`, `|`-separated inside quoted multi-value strings.

```
### 3.2 Request routing
<!-- span id=arch.routing claim="Every request reaches its handler through one routing table, looked up by path." areas="api" n="—" load="adding or changing a route" skip="work inside one handler" -->
```

| Field | Required | Notes |
|---|---|---|
| `id` | yes | §4.1 |
| `claim` | yes | One sentence, ≤ 30 words, asserting what this span establishes. Written in the annotation, **not** the prose, so no body text changes |
| `areas` | yes | The code areas this span governs, from `.claude/project.json`'s `corpus.areas` (`["all"]` at install); `all` for every area; `—` for none, as on corpus and harness spans. A closed set the project owns |
| `n` | yes | The invariants this span serves, named as the bold names of the `- **Name.**` bullets under `CLAUDE.md`'s Invariants line, or `—` (an invariant written as plain text there has no name) |
| `load` | yes | When a session should open this span. Harvested into `spec-lock.json` and surfaced by `taco describe --route` |
| `skip` | yes | When it should not. Same consumer |
| `owns` | if canonical | Facts this span is the single source for |
| `mirrors` | if mirroring | Source span id, or an item anchor (§7) |
| `keys` | if keyed table | `<column>:<first>..<last>`, both taken verbatim from the table's first and last row key |

**`all` is a value, not a wildcard to expand.** `areas="all"` means "every area", and `taco corpus` treats the literal as valid while `corpus.areas` lists it, rather than enumerating it. Write `—` when a span governs none, never an empty string; any value outside `corpus.areas` fails the Areas validity gate (§12).

**A `keys` range is read from the table, not invented.** Both endpoints must be the literal text of the first and last row key, after backticks and asterisks are stripped — that is what `taco corpus` harvests into the lock and therefore what a `<span-id>#<key>` citation must match. Two shapes cannot be declared at all and take no `keys`: a transposed table whose key column has an empty header cell, and a table whose row keys contain a double quote, which the annotation grammar has no escape for.

`claim` is the field that makes the whole system cheap. `taco corpus` carries it into the lock, and `taco describe --span` and `--ask` print it, so a session can decide what to open from claims alone. Because claims live in annotations, adding them touches no prose — the single most important property of this design.

## 7. Fact ownership
<!-- span id=docspec.ownership claim="Three declarations govern facts — owns names the single canonical span, defers what a document must not contradict, mirrors a deliberate restatement — and a split distributes owns." areas="—" n="—" load="declaring owns or mirrors, resolving a stale mirror or a duplicate owner" skip="application code work" owns="owns declaration|mirrors declaration|defers declaration|owns transfer on split" -->

Three declarations, checked by the form gates.

- **`owns`** — this span is canonical. Exactly one span in the corpus may own a given fact.
- **`defers`** (head-level) — this document must not contradict the named doc on the named concern. Advisory to authors; not machine-checked beyond the `docs/toc.md` wins-on column.
- **`mirrors`** — this span restates content canonically owned elsewhere, deliberately, for local self-containment. Required when a document reproduces figures or tables it does not own.

A mirror carries the source's id — a span id, or an item anchor where the mirrored fact is one list entry, since an item is a hash sub-unit too (§4.2). `taco corpus` records the source hash at the mirror's last refresh, fails when the source moved and the mirror did not, and fails a mirror whose source no longer resolves. Mirrors are legitimate and sometimes necessary, but an undeclared mirror is drift, and the whole point is to make the difference mechanical.

**A split distributes `owns=` to the spans that carry the facts.** When a span
over cap is split (§9), each phrase moves to whichever new span states that
fact, and a phrase covering several facts may be divided among them. The
original keeps only the phrases whose facts it still states, and `—` where it
states none — including where what it kept is owned by another span, since a
split transfers nothing it did not already hold. `owns=` is a live routing
pointer to where a reader is sent today, so a phrase left on the span that kept
the name rather than the content sends every reader to a span that no longer
answers them, and a phrase two sibling spans both claim fails the one-owner
gate, which compares exact strings.

## 8. Prose rules
<!-- span id=docspec.prose claim="Three prose rules only — span isolation, no redefinition of glossary terms, and attributable normative statements; everything else about how a document reads belongs to its author." areas="—" n="—" load="reviewing an annotation for span isolation" skip="application code work" owns="prose rule set|gap marker grammar" -->

Deliberately minimal. Three rules, all satisfiable without rewriting.

1. **Span isolation.** A span must be actionable when loaded alone, given the head block and the glossary. Undefined pronouns, "as described above", and "the same as the previous section" break it. The fix is to name the referent or cite a span id — a phrase-level edit, never a restructure.
2. **Glossary terms are not redefined in spans.** If a term needs a definition, it goes in the glossary once.
3. **Normative statements are attributable.** A binding rule is normative for its own span and declared in `owns`, or cites an invariant in `n`, or restates a source named in `mirrors` — a mirror carries binding language it does not own, and the `mirrors` target is its attribution. A rule that is binding but attributable to none of the three is a defect — surface it, do not delete it. The gate reads the strong forms only — `must`, `must not`, `never`, `forbidden`, `may not`, `mandatory`, `is required`, `are required` — so bare `required` in a phrase like "a required field" does not fire, and `should` and `prefer` are advice and are not checked at all.

**Open questions** are gap markers, one line each, where the answer will land:

```
[GAP:<slug>] <unmeasured|open>: <the question, one sentence>. closes-by: <run slug | experiment | source>
```

- `<slug>` is lowercase letters, digits and hyphens, not starting with a hyphen, and unique across the corpus. The sentence begins `unmeasured:` (a number nobody has measured) or `open:` (a choice nobody has made).
- `closes-by:` names what settles it: a run slug, an experiment, or a source.
- `taco describe --gaps` prints every gap as `file:line slug closes-by`; a research or architect session starts from that list.
- A gap is removed in the edit that closes it, with the finding written into the owning span (its source, date and conditions) and one `docs/decisions.md` entry (`/record-decision`).

Not rules: sentence length, voice, heading style, use of bold, tone, tables versus prose, or anything else about how the document reads. Those belong to the document's author.

## 9. Size discipline
<!-- span id=docspec.caps claim="Every class but the glossary caps its spans and the glossary caps its whole document; over a span cap add child spans or promote structure, never cut content." areas="—" n="—" load="a span over cap, sizing a new span, setting the session load budget" skip="application code work" owns="cap table|session load budget" keys="Class:catalog..glossary" -->

Caps are per class, and a class caps one of two things. Every class **except** the `glossary` caps its spans; the `glossary` caps the **whole document instead**, and carries no span cap at all. It is the one authored file every session loads in full, so its size is a fact about the file rather than about any span inside it. The `Cap` gate (§12) enforces whichever kind the class declares.

| Class | Soft | Hard | Scope and notes |
|---|---|---|---|
| `catalog` | 120 | 200 | Per catalog entry, not per group |
| `reference` | 120 | 200 | |
| `guideline` | 150 | 250 | |
| `mechanics` | 100 | 160 | |
| `glossary` | — | 200 | **Whole document** — the only document-scoped cap |

Over soft cap: add child spans at the next heading level. Over hard cap with no natural child boundary: promote the internal structure that already exists — bolded entries become headings, or repeated shapes become keyed table rows. **Never resolve a cap by cutting content.** A cap violation is a granularity signal.

Over a **document** cap, neither remedy applies — both add lines, and splitting would give the corpus a second glossary. Resolve it the way the capped document already says to: replace an inline definition with a pointer to the span that owns the fact.

Session load budget: a session should reach full working context in **≤ 6 spans plus the glossary**. If a common task needs more, the spans are drawn at the wrong boundary.

## 10. Per-class rules
<!-- span id=docspec.per-class claim="Five classes get rules here: catalog, reference, guideline, index, mechanics; where this file's defaults and a body document's structure disagree, the document's class rule wins, else the defaults." areas="—" n="—" load="annotating a document of a given class" skip="application code work" owns="per-class precedence rule" -->

Where this file's defaults and a body document's native structure disagree, the rule for that document's class (§10.1–§10.5) wins. Where that rule is silent, and for the glossary, which has none, this file's defaults govern.

### 10.1 `catalog`
<!-- span id=docspec.class.catalog claim="A catalog promotes each independently cited entry to its own heading, keeps group headings as container spans, and keys its invariants table on the invariant id." areas="—" n="—" load="annotating a catalog document" skip="any other class" owns="catalog class rules|catalog entry promotion rule" -->

Each enumerated entry that is cited alone — a service, a job, a table group, a page — sits under its own heading, so it is independently addressable and hashable. Group headings stay as container spans. A section over its cap is split at its existing H3s (§9).

An invariants table is one span keyed on its id column, so each invariant is cited `<span-id>#<id>`.

### 10.2 `reference`
<!-- span id=docspec.class.reference claim="Reference documents give fact tables keyed rows and definitions item anchors." areas="—" n="—" load="annotating a reference document" skip="any other class" owns="reference class rules" -->

Fact tables get keyed rows. Definitions get item anchors. A head concern is a heading under which that document's spans declare the specific facts; it is not itself an `owns` string to match.

### 10.3 `guideline`
<!-- span id=docspec.class.guideline claim="In a guideline the rule is the addressable unit, and examples belong to their rule's span." areas="—" n="—" load="annotating a guideline document" skip="any other class" owns="guideline class rules" -->

Rules are the addressable unit; examples belong to their rule's span.

### 10.4 `index`
<!-- span id=docspec.class.index claim="docs/toc.md is authored, one row per corpus file; spec-lock.json is generated from span annotations and never hand-edited." areas="—" n="—" load="adding a corpus file, debugging an index generator" skip="body document annotation" owns="index schemas|toc row schema" -->

`docs/toc.md` is authored, one row per corpus file:

| file | class | wins on | load when | skip when |

Adding a corpus file is adding its row here; a file without a row is not corpus.

`docs/spec-lock.json` is **generated from span annotations** and never hand-edited. This closes the oldest drift channel in a corpus: index and body cannot disagree, because the index is a projection of the body.

### 10.5 `mechanics`
<!-- span id=docspec.class.mechanics claim="A mechanics document annotates every H2 and every H3 cited from outside, and its 100/160 cap forces the density these files already have." areas="—" n="—" load="annotating this file" skip="any other document" owns="mechanics class rules" -->

This file annotates every H2 and every H3 that is cited from outside; `taco corpus` fails an unannotated H3 whose ordinal appears in another file. Cap 100/160 forces the density these files already have.

## 11. Generated artifacts
<!-- span id=docspec.generated claim="One artifact, the lock, is generated from annotations, and taco corpus hashes a span's body excluding its annotation line so re-annotating never registers as a content change." areas="—" n="—" load="regenerating an index, tracing where a generated file comes from" skip="prose authoring" owns="generated artifact set|annotation-excluded hashing rule" keys="Artifact:docs/spec-lock.json..docs/spec-lock.json" -->

| Artifact | Produced by | From |
|---|---|---|
| `docs/spec-lock.json` | `taco corpus` | Per-span sha256, item and keyed-row sub-hashes, the routing fields, corpus `rev`, tombstones |

`taco corpus` hashes the **body** of a span, excluding its annotation line, so re-annotating never registers as a content change.

The lock is also where the routing fields land. `claim`, `areas`, `n`, `load`, `skip` and `owns` are carried per span, outside the hash, and `taco describe --route` reads `load` and `skip` back. A required field with no consumer is the failure mode this table exists to prevent.

## 12. Form gates
<!-- span id=docspec.gates claim="Thirteen form gates run over the docs/ corpus — head, coverage, ids, caps, claim, areas, invariant names, ownership, mirrors, keyed rows, gap markers, xrefs, index currency." areas="—" n="—" load="a red corpus check, writing or changing a corpus gate" skip="application code work" owns="corpus form gate set|corpus tool order" keys="Gate:Head present..Index currency" -->

| Gate | Fails when |
|---|---|
| Head present | any `docs/toc.md` file lacks a head block or a required field for its class |
| Span coverage | any H2 in a non-`index` file lacks a span annotation, or a `mechanics` H3 whose ordinal is cited from another file lacks one (§10.5) |
| Id integrity | duplicate id, reused retired id, or id not matching `<doc-key>.<slug>` |
| Cap | any span exceeds its class hard cap, or a whole-document class exceeds its document cap |
| Claim present | any span lacks `claim`, or `claim` exceeds 30 words |
| Areas validity | an `areas=` value is outside `corpus.areas` (§6), the field is empty rather than `—`, `n`, `load` or `skip` is missing, or `corpus.areas` itself is absent |
| Invariant names | an `n=` value is not a name on `CLAUDE.md`'s Invariants line, or a name on that line is served by no span's `n=` (skipped when `CLAUDE.md` has no Invariants line) |
| Ownership | two spans declare `owns` on the same fact, or a span states a binding rule while declaring none of `owns`, `n`, or `mirrors` (§8 rule 3) |
| Mirror currency | a `mirrors=` source hash moved and the mirror did not |
| Keyed rows | a `keys=` column matches no table header in its span, or its declared first or last is not that column's actual first or last row key |
| Gap markers | a gap marker has no `closes-by:`, does not begin `unmeasured:` or `open:`, repeats a slug, or its `[GAP:` is not followed by a valid slug (§8) |
| Xref integrity | a citation resolves to no span, item, key, or `local-refs` form, or a retired id is cited outside `docs/decisions.md`, which is dated history (§3) |
| Index currency | `spec-lock.json` differs from a fresh `taco corpus` run |

After any corpus edit, run `taco corpus`: it writes the lock, then runs the citations and every gate in one call (`--check` writes nothing; the board runs it). It prints `OK corpus` when green and `path:line: message` per finding when red.

## 13. Migration procedure
<!-- span id=docspec.migration claim="Seven ordered steps migrate one document's annotations per session, ending in a mechanical strip-and-diff acceptance test that governs annotation migration only, never a semantic edit." areas="—" n="—" load="migrating or repairing one document's annotations" skip="application code work" owns="migration step order|migration acceptance test|annotation-migration versus semantic-edit split" -->

This procedure covers **annotation migration** — adding or repairing the machine layer over prose that is not itself changing. Its acceptance test is step 7's strip-and-diff, and that test is what makes "no detail lost" mechanical.

A **semantic edit** — changing what a document says — is ordinary source authoring plus review, and is not governed by this procedure. It legitimately changes the body, so a strip-and-diff of it is not empty and must not be demanded; what it owes instead is the annotation kept true to the new text (`claim`, `owns`, `load`, `skip`, keys and anchors still correct), the ordinary gates green, a `docs/decisions.md` entry, and independent review where the change is material. Where one change does both, migrate the annotations in one step and make the semantic edit in another, so the empty diff still proves what it is supposed to prove.

Per document, in this order. One document per session.

1. Assign `key` and `class`; write the head block.
2. Walk H2s top to bottom. For each: assign an id, write `claim`, fill `areas` / `n` / `load` / `skip`. **Read the body to fill the annotation; do not edit the body.**
3. Measure spans against the class cap. Over cap → promote existing internal structure to headings (§9). Record every promotion; a promotion that required a wording change is a defect to review.
4. Add item anchors and keyed-row declarations.
5. Declare `owns` and `mirrors`.
6. Add the file's row to `docs/toc.md`, then run `taco corpus` (§12).
7. Diff the body against the pre-migration file with annotations stripped. **The diff must be empty except for approved heading promotions.** This is the acceptance test for "no detail lost" and it is mechanical, not a judgement call. <!-- item id=docspec.migration.acceptance -->

## 14. Non-goals
<!-- span id=docspec.non-goals claim="Nine things this specification deliberately does not do, including imposing one outline, condensing prose, limiting document length, or ruling on prose style." areas="—" n="—" load="someone proposes restructuring or condensing a corpus document" skip="routine annotation" owns="doc-spec non-goal list" -->

- One outline imposed across document classes
- Summarising, condensing, or deduplicating prose during migration
- Routing metadata rendered in document bodies
- A document-length limit
- Hand-maintained span indexes
- Ordinal section numbers as machine addresses
- Undeclared mirrors of facts owned elsewhere
- Annotating generated files
- Prose style rules beyond span isolation
