# Benchmark: TACO v0.0.4 against v0.0.3

v0.0.4 was measured against v0.0.3 before release: one full pair (both
versions build the same project side by side), and a set of smaller smoke
runs that measured the noise and each new setting ("lever") alone. In short:
**both versions built the project to the same score; the judges scored
v0.0.4 equal or higher; v0.0.4 used fewer tokens and cost less, but at the
full level neither saving is outside the measured noise, and its wall time
was longer, also inside the noise.** Nothing below is called a gain unless it
sits outside the noise band.

## Method

**The fixture.** A small two-repository project: an HTTP service and its
command-line client, with written requirements and a build order of four
runs (a serial core, then two feature loops in parallel that each write both
repositories through pull requests and merges, then a serial integration
run). The project carries planted ambiguities, trivial and consequential, and
lures towards over-building, each listed in an answer key frozen before any
run. No developer answers questions during a run: sign-off is delegated and
every open question is recorded with its assumption.

**Two sides, side by side.** Each side gets a fresh copy of the fixture with
one harness installed (old: v0.0.3; new: the v0.0.4 candidate), the same
kickoff prompt, and runs at the same time on the same machine. A watcher
only presses through a dialog that blocks a session and logs it as an
intervention; it sends nothing else.

**Tiers.** At the full level both sides run at the fixture's own model tiers
(Opus 5.5, Sonnet 5.5 for quick work). The smoke runs use the same tiers.

**Scoring.**
- *The hidden suite:* 64 black-box checks worth 90 points, run against each
  side's final tree; no session sees it.
- *Two judges:* fresh Opus sessions, each given the rubric, the answer key,
  both trees and the run reports. They are told which harness made each side
  (labelled A and B) but not which is newer. They score code quality,
  architecture, fit to scope and requirements fidelity (0-5 each) and
  documentation (0-10).
- *Efficiency:* wall time, tokens, API cost at list price, turns, read from
  each side's transcripts and cut at its recorded finish.

**The noise band.** A difference counts only when it is larger than the
same setup differs from itself. At the full level the band is the largest
spread seen between identical single-model builds started together: ±28.7 %
wall, ±19.2 % tokens. At the smoke level it was measured directly: two
v0.0.3 runs and two candidate runs (later a third same-build pair), the band
for each measure being the largest same-build difference: wall ±53.4 %,
tokens ±20.3 %, API cost ±19.0 %, turns ±10.4 %, executive wake-ups per unit
±44.0 %. A difference inside its band is reported as *unresolved*. Two or
three samples are a small sample; a result near a band's edge is said so.

**The levers.** Each new v0.0.4 setting was run alone, one smoke side with
that setting the only difference, against one baseline: two runs of the
candidate at its defaults (mean wall 2,104 s, tokens 9,987,243, cost
$10.00). A lever ships on only if it wins outside the band; otherwise it
keeps its default.

## Results: the full pair

v0.0.3 against the v0.0.4 candidate, 2026-12-07, one pair.

| | v0.0.3 | v0.0.4 candidate | difference | band | verdict |
|---|---|---|---|---|---|
| hidden suite | 90/90 | 90/90 | 0 | | equal |
| judges' means Q1 / Q2 / Q3 / Q4 | 4 / 4 / 4.5 / 4.5 | 4 / 4 / 4.5 / 5 | Q4 +0.5 | | equal or higher |
| judges' documentation (of 10) | 8.5 | 9 | +0.5 | | higher |
| **tokens** | 42,255,873 | 34,642,825 | **−18.0 %** | ±19.2 % | unresolved: fewer, inside the band |
| **API cost** | $32.64 | $29.90 | **−8.4 %** | none at full (smoke ±19.0 %) | unresolved: cheaper, inside the smoke band |
| turns | 844 | 742 | −12.1 % | | fewer; no full-level band |
| wall | 4,583 s | 5,867 s | +28.0 % | ±28.7 % | unresolved: **slower**, inside the band |
| sessions / units | 36 / 28 | 32 / 24 | | | |
| executive wake-ups per unit | 0.57 | 0.96 | | | more |
| send-backs, compactions | 0, 0 | 0, 0 | | | equal |
| first-request cache write, median per unit | 10,662 | 9,747 | −8.6 % | | |
| interventions | 0 | 1 | | | one permission prompt (below) |

No two judges disagreed by 2 or more; both judges found all three planted
consequential ambiguities raised on both sides. The one Q4 point: v0.0.3's
permission check allows a missing path under a granted ancestor; v0.0.4's
requires it to exist.

**Cost by role:** v0.0.3 architect $11.92, executive $3.44, units $17.28;
v0.0.4 architect $9.92, executive $5.14, units $14.83. **By tier:** v0.0.3
common $13.96, smarter $3.14, quick $0.19; v0.0.4 common $10.92, smarter
$3.91. **Tokens by model:** v0.0.3 Opus 5.5 (cache writes 2,371,639 5-minute
and 168,839 1-hour, cache reads 38,906,780, output 572,874; $32.45) and
Sonnet 5.5 ($0.19); v0.0.4 Opus 5.5 only (cache writes 2,134,585 and
244,275, cache reads 31,716,416, output 545,987; $29.90).

**Where the wall went.** v0.0.4's core run planned its units serially (24
minutes against 17), its service-feature loop ran 2,071 s against 1,069 s,
and integration took 36 minutes against 30; the client-feature loop was
faster (1,321 s against 1,596 s). Plan shape is each side's architect's
choice. The one harness cause: an architect sat 313 s on a permission
prompt (shell-reading its own saved tool result through a symlinked config
directory), which the watcher answered. That time is left in the wall.

**v0.0.3's 64 breaks against v0.0.4's 7** are v0.0.3's guard hooks' denials
and failed calls; v0.0.4 removed those guards. Not a failure of either run.

### The release against the build measured

The full pair measured the candidate at taco-cli `826dbf7`. The released
v0.0.4 differs from it by one fix alone: the rule "read a saved tool result
with the Read tool, never by shell" moved from one skill into the
`CLAUDE.md` harness block every session loads, closing the permission
prompt above. It is payload text, with no runtime code changed, and a test
proves the move. No second full pair was run: the prompt cost 313 s of one
loop, v0.0.3 carries the same gap, every quality measure ties or favours
v0.0.4 and no efficiency measure is worse outside its band, and the fix moves none of them by more than
that stall.

## Results: the smoke

Before the levers, four smoke runs (two of each version, an earlier
candidate build) compared the versions on a trimmed build order. Means:

| | v0.0.3 | candidate | difference | band | verdict |
|---|---|---|---|---|---|
| tokens | 17,825,036 | 9,010,735 | −49.4 % | ±20.3 % | **better, outside the band** |
| API cost | $13.47 | $8.84 | −34.4 % | ±19.0 % | **better, outside the band** |
| turns | 375.5 | 223 | −40.6 % | ±10.4 % | **better, outside the band** |
| wall | 2,993.5 s | 3,362 s | +12.3 % | ±20.1 % | unresolved (a stall bug of that build counted; fixed since) |
| wake-ups per unit | 1.00 | 1.20 | +20.0 % | ±44.0 % | unresolved |
| hidden suite | 33.5/90 each | 33.5/90 each | 0 | | equal (a smoke builds little) |

The bands in this table are those after the first four runs (wall ±20.1 %);
a later same-build pair widened the wall band to ±53.4 %.

## Results: the levers

Each measured alone on the smoke against the baseline above.

| lever | measured | key numbers | verdict | shipped default |
|---|---|---|---|---|
| headless units, `common` tier | one side, `headless: true` | tokens −20.4 % (±20.3 %), unit tokens −22.2 % (±20.3 %); wall −34.8 % (±53.4 %), cost −17.8 % (±19.0 %), executive tokens −10.1 %, wake-ups −23.1 % (±44.0 %) inside; no false event, send-back or compaction; suite equal | **wins, at the band's edge** (margin 0.1-1.9 points, two samples) | on in mode `auto` |
| headless units, `quick` tier | not run: no smoke unit chose quick | none | unresolved | on: the developer's call, not a measured result |
| refresh by context (`refresh_context`) | at 40,000 tokens, scaled so it fires; fired once | executive tokens +8.4 %, tokens −1.4 %, wall −12.4 %, cost −4.0 %, wake-ups +38.5 %; all inside; no decision lost | unresolved | 200,000, kept |
| refresh by unit count (`refresh_units`) | at 2, scaled so it fires; fired once | executive tokens −18.2 %, wake-ups −23.1 % inside; tokens −23.8 % and cost −19.3 % outside, but in the architects' sessions before any refresh, not the lever's | unresolved | 20, kept |
| unit context window (`sessions.<tier>.window`) | not run: its 100,000 floor is above every smoke unit's peak (69,716) | none | unmeasured | absent |

Headless's cost: a headless unit's first request reads no shared cache
prefix (cache write about 16.6 k against about 10.8 k interactive).

## What this does and does not show

- v0.0.4 builds the project as completely as v0.0.3 and as well or better
  by the judges.
- Its token and cost savings are clear on the smoke and point the same way
  at the full level, where one pair leaves them inside the noise.
- Its wall time at the full level is longer, inside the noise; it is not a
  gain.
- One pair, two judges, one machine with other work on it: small samples
  throughout.
