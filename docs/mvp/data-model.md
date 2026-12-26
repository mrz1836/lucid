# Lucid MVP — Data Model

This page defines the **on-disk shape of a working Lucid MVP**. It
turns the storage adapter's named ops in
[`architecture.md`](architecture.md) §4 into concrete files, formats,
and schemas. The reference layout in
[`technical-spec.md`](../technical-spec.md) (SQLite, multi-layer
memory, graph edges, salience scores) is preserved as a future target;
the MVP gets there by upgrading this layout, not by replacing it.

The two design rules that drive everything below:

1. **Primary data is permanent.** The trees the user absolutely must
   never lose are `raw/`, `media/`, `observations/`,
   `registries/`, `links/`, `secrets/`, and `engine/` (minus the derived
   `status.json`): each holds testimony, an attached artifact, an
   association, or configuration that exists nowhere else.
   `processed/`, `insights/`, `reflections/`, `engine/status.json`,
   and `projections/` are rebuildable.
2. **Processed is rebuildable.** If the agents improve,
   `~/.lucid/processed/` and `~/.lucid/insights/` can be regenerated
   from `~/.lucid/raw/` plus the user's accept/reject responses.

These rules trace directly to
[`product-principles.md`](product-principles.md) §3 (local-first) and
§4 (capture first, structure later) and to the three-layer model in
[`technical-spec.md`](../technical-spec.md).

## Top-level layout

```
~/.lucid/
├── lucid.json              # tiny config (paths, defaults, agent versions)
├── raw/                    # immutable raw entries (.md)
│   └── 2026/05/raw_2026_05_05_19_42.md
├── media/                  # immutable binary attachments (any file), + .json sidecar
│   ├── 2026/07/2026-07-10-handwritten-notes.jpg
│   └── 2026/07/2026-07-10-handwritten-notes.jpg.json
├── processed/              # JSON extraction artifacts, one per raw entry
│   └── raw_2026_05_05_19_42.json
├── insights/               # validated insights (.md), one per accepted/nuanced
│   └── i_2026_05_05_a.md
├── people/                 # lightweight person references (.json)
│   └── person_a-river.json
├── identity/               # append-only person identity log — status, claims, holds, pins, move-refs (ADR-0016)
│   └── identity.jsonl
├── sessions/               # thread/session metadata (.json) + channel memory
│   ├── session_2026_05_05_19_42.json
│   └── channel_lucid.md
├── reflections/            # weekly reflection records (.md)
│   └── reflection_2026_w18.md
├── engine/                 # Engine tree — schemas owned by engine-module.md
│   ├── chain.json
│   ├── witness.json
│   ├── storm.json
│   ├── profile.json
│   ├── anchors.json        # anchor definitions (label, date, state) — append-only history, v3
│   ├── anchor_events.json  # anchor event store — kinds, slips, uses, misses, confirms, voids, graduations (append-only)
│   ├── self.json
│   ├── companion/          # per-window delivery receipts: receipt_morning.json, receipt_night.json, receipt_workout.json, receipt_workout_followup.json, receipt_weigh_in.json
│   ├── days/2026/07/day_2026_07_02.json
│   └── status.json
├── observations/           # frozen-envelope events — owned by observations-module.md
├── reframes/               # append-only catch→flip inner-work entries + surface_state.json projection — owned by reframes.md
├── focus/                   # append-only focus work-ons (+ retirement events) + surface_state.json projection — owned by focus.md
├── reps/                    # append-only practice reps (+ retirement events) + surface_state.json projection — owned by reps.md
├── contacts/                # append-only contact events — cadence, contact, snooze, void — plus weekly_receipt.json (ADR-0014) and daily_receipt.json (ADR-0017)
├── retro/                   # append-only retro parking-lot events (park + resolve/defer transitions), folded to open/resolved/deferred items — owned by retro.md
├── registries/             # injuries, threads, places, eras, pets, gratitude — same key derivation as people/ — plus wheel (month-keyed, owned by wheel.md)
├── links/                  # append-only media↔subject association ledger (links.jsonl)
├── secrets/                # append-only names-only reference catalog (secrets.jsonl)
└── projections/            # rebuildable views/exports — deletable wholesale
```

Subdirectories under `raw/` use a `YYYY/MM/` shard so a single
directory does not grow unbounded (and `engine/days/` and `media/`
shard the same way). A raw entry's shard is its id's creation month,
not its logical day (§"Raw entries" → "Day attribution"). All other
directories are flat in the MVP; sharding can be added later without
breaking ids.

The `engine/` tree's record schemas, mutability rules, and derived-file
semantics are owned by [`engine-module.md`](engine-module.md); the
`observations/`, `registries/`, and `projections/` trees by
[`observations-module.md`](observations-module.md). All follow every
convention on this page (local-TZ timestamps, append-only discipline,
adapter-only access, the `people/` key derivation for registry slugs)
and add two naming kinds: `day_YYYY_MM_DD` for logical-day records and
`obs_YYYY_MM_DD_<seq>` for observation events.

**One guarded exception to "a day record's base is written once."** A day
record is created once and thereafter amended only by appended
`corrections[]` entries. The single write that touches an existing
record's base is the **mode gap-fill**
([`engine-module.md`](engine-module.md) §"`/mode --day` gap-fill"): it
sets `mode` and `mode_declared_at` on a past day, and **only** when that
day never declared a mode — read from an empty `mode_declared_at`, since
a close-out record already carries the chain's default `mode` as a
placeholder. The guard lives in the storage op itself, not in the caller,
so no future call site can bypass it; a record whose mode was declared is
refused there. Nothing else on the base is touched, `mode` stays off the
foldable-field whitelist, and the correction path therefore still cannot
reach a declared mode.

**Excused links — an additive day-record change.** A day record's `links`
map gains one value, `"excused"`: a link deliberately not done that night,
for a stated reason, on a link `chain.json` marks excusable
([`engine-module.md`](engine-module.md) §"Excused links"). The record
gains one optional field, `excuses`: a map of link key → the reason,
stored verbatim, one entry per excused link, placed right after `links`.
`excuses` is **omitted when empty**, so a record with no excused link is
byte-identical to one written before the field existed. There is
no version bump, following the session record's `agent`/`model`
precedent below: the change is field-level and additive, and readers
tolerate missing fields, so a new binary reads an old Ledger unchanged
and nothing is migrated. `excuses` folds with `links`: a correction that
names `links` replaces both maps, and a correction whose two maps disagree
is refused by the storage op before it is written. An older binary ignores
`excuses` and reads `excused` as an unrecognized non-survival status;
completion reads the survival link alone, which can never be excused, so
that binary computes the same completion, streak and error budget.

**Registry writes are now user-facing.** The `registries/` write path
was storage-only in the original slice — only the sticky-location verb
auto-created a `place`. The life-archive module
([`life-archive.md`](life-archive.md)) adds the user-facing verbs
`lucid injury`, `lucid era`, `lucid thread`, and `lucid pet`, each
merging through the existing append-only `update_registry` op (no
rewrite; every patch appends a `status_history` entry). Their `Fields`
follow documented conventions on the **frozen** free-form
`Fields map[string]any`: the injury keys (`onset`, `timeline`,
`body_area`, `cause`, `severity`, `lasting_effects`,
`current_limitations`, `treatments`, `uncertainty`), the era range
(`start`/`end`), the thread `intent`/`domains` (with **no**
progress/percent/streak field — the obliquity guard), and the pet
`species`/`note` plus a backdate-aware `start`/`end` life-span (the era
date grammar, stored as typed with precision). Pet status is kind-specific — `active`, `rehomed`, or
`passed` — while injury and thread retain `active`, `managed`, or
`resolved`; [`life-archive.md`](life-archive.md) §8 records the field
and status contract. Story
`memory` events add three payload keys (`tone`, `why_it_matters`,
`follow_up`, beside the existing `text`/`certainty`) and a fixed `refs`
shape (`era`/`place`/`person`, plus `entry` for an attached photo's raw
id) — all additive on the frozen event envelope, no new top-level field.
Full vocabulary and types: [`life-archive.md`](life-archive.md) §2–§4. The
inner-work **gratitude tally** ([`gratitude.md`](../gratitude.md)) adds one
further registry kind — `gratitude` — that reuses the same salted-key identity,
`aka[]`, and append-and-redirect tombstone (`person merge` precedent), but
diverges from the injury/era/thread `Fields` model: instead of a
`status_history`, a gratitude entry carries a **typed occurrence history**
(`occurrence` / `seed` / `merge` / `expressed` events) from which its
Count/First/Last are folded at read time, so it never stores a derived number.
Schema 2 adds an optional `people[]` link list (person keys) and the
tally-neutral `expressed` event that records having told a linked person; an
automatically matched occurrence carries `match_tier` / `match_score`. Schema-1
entries read unchanged ([`gratitude.md`](../gratitude.md) §2). The monthly
**Wheel of Life** ([`wheel.md`](../wheel.md)) adds a further registry kind —
`wheel` — that diverges from both: its key is the calendar month itself
(`wheel_YYYY-MM`, deterministic and unsalted, because a month is not sensitive
and must stay enumerable for the trend), it has no `aka[]` or merge, and it
carries an append-only history of whole-wheel `snapshot` events (integer
1–10 self-ratings for every pillar of the snapshot's pillar set — nine in
pillar set 2, see [`wheel.md`](../wheel.md) §2 — optional per-pillar notes
and a separate
`suggested` calibration value, `vision_reviewed`, and `vision_reflection`).
The month's wheel is the **latest** snapshot, folded at read time, so a
same-month re-entry is an amend by append — nothing is mutated, and every
snapshot keeps its receipt ([`wheel.md`](../wheel.md) §4).

### Memory amendments — append-only correction of a stored story

A stored `memory` story is one `KindMemory` observation event
(`obs_YYYY_MM_DD_<seq>`), and the envelope is **frozen** — "the envelope never
changes" ([`observations-module.md`](observations-module.md)), and events are
appended verbatim as one JSONL line under single-writer discipline. So a story's
fields are **never mutated in place.** Correcting or re-filing one is a new
*appended* event, exactly the append-only-correction convention the reframe and
focus surfaces already use (a correction appends a new entry whose `refs.corrects`
names the superseded id; history is never rewritten — Naming conventions below).

**The amendment record.** A memory amendment is a **new appended `KindMemory`
event** that carries:

- `refs.corrects: <obs_id>` — the id of the base story it amends (the stable
  `obs_…` id, never a re-mint). The target must be a base memory; an id whose own
  event already carries `refs.corrects` is itself an amendment (an audit record),
  not an amendable base.
- **only the changed fields** — the changed payload keys (`text`, `certainty`,
  `follow_up`) live in `payload`; a re-filed chapter is `refs.era`. Fields the
  amendment does not carry are left untouched by the fold.
- `refs.cleared` — an optional array naming fields to **remove** (for example
  `["follow_up"]`), so "clear this field" is distinct from "leave it unchanged"
  and from "set it to a new value."
- `recorded_at` — the amendment's own timestamp (when the correction was written).
  The amendment **reuses the target's `logical_date` / `occurred_at`** (derived
  from the target id), so it files in the **same day file** as the story it
  corrects — the per-day `/day` read folds it without a cross-day scan — and the
  story's place in time is unchanged.

The base event's line is **never rewritten**: it stays byte-identical and the
prior field values remain recoverable in the log.

**Fold-on-read (field-level, last-write-wins).** Current values are computed by a
pure fold over the base event plus its amendments (ordered by id = chronological):
each amendment **overlays only the fields it carries** onto the base, and each
field named in `refs.cleared` is removed. The last amendment to touch a given
field wins; fields no amendment touched keep their original value. This is
**distinct from reframe whole-entry supersede**, which drops the superseded entry
wholesale — a memory amendment merges *selected* fields and leaves the rest of the
story intact. Amendment events are dropped from the folded story output (they are
audit history, not separate stories), and an amendment whose target is absent from
the read set is dropped rather than rendered on its own. The fold is applied on
every memory read surface (`recall`, `excavate`, `/day`, and the dedicated
single-story read); the original events on disk are never touched.

Synthetic example — a story filed in a chapter minted later, then its
`follow_up` cleared:

```jsonl
{"id":"obs_2010_07_15_001","kind":"memory","payload":{"text":"the night we drove to the coast","certainty":"hazy","follow_up":"ask about the boat"},"refs":{}}
{"id":"obs_2010_07_15_002","kind":"memory","recorded_at":"2026-09-12T15:40:00-04:00","payload":{"certainty":"vivid"},"refs":{"corrects":"obs_2010_07_15_001","era":"wild-summer"}}
{"id":"obs_2010_07_15_003","kind":"memory","recorded_at":"2026-09-12T15:41:00-04:00","payload":{},"refs":{"corrects":"obs_2010_07_15_001","cleared":["follow_up"]}}
```

Folded, the story reads as `text` unchanged, `certainty: vivid`, filed under
`era: wild-summer`, with no `follow_up` — while all three lines remain on disk as
the audit trail.

### Workout amendments — append-only correction of a logged session

A logged session is one `KindWorkout` observation event, and it is corrected the
same append-only way a story is: `lucid workout amend <obs-id>`
([`../usage/workout.md`](../usage/workout.md#amending-a-logged-session)) appends a
**new `KindWorkout` event** and never rewrites the original line. The record
differs from a memory amendment in three deliberate ways:

- **`refs.corrects` always names the base session.** An amend aimed at an earlier
  correction resolves to the session that correction names (one hop — a
  correction never targets another correction), so every correction in a chain
  points straight at the base and any id in the chain is a valid amend target.
- **A re-date moves the session.** An amend with `--day` carries
  `refs.redate: true` and the session's new `occurred_at`,
  `occurred_at_precision`, and `logical_date` (the reserved marker is defined in
  [`../observations.md`](../observations.md) §2). Any other amendment reuses the
  session's **current folded** dates, so it files in the same day file as the
  session (or as its latest re-date).
- **Ordered by `recorded_at`, not by id.** `recorded_at` is stamped at nanosecond
  precision. A re-date files under the new logical day, so its id carries that day
  and a later correction can sort lexically *before* an earlier one; the fold
  orders a session's corrections by parsed `recorded_at`, with the event id as the
  deterministic tie-break.

The payload carries **only the changed fields** (`type`, `movements`,
`duration_min`, `rpe`, `body_parts`, `note`); a list field carries the full
replacement list. **Fold-on-read** overlays each correction's fields onto the base
in order, the last to touch a field winning, and applies the date trio from the
latest `redate`-marked correction. Correction events are dropped from the folded
output (they are history, not sessions), and a correction whose base is absent
from the read set is dropped rather than read as a session of its own — so a
session is counted once however often it is amended. A correction whose base is an
anchor-only capture (judged on the base as logged) is dropped the same way: amend
refuses anchors, so such a correction is a stray left by an earlier version, and
folding it on would turn the anchor into a session. The recommender, the trend,
`workout --json`, and `/day` all read the folded view; `/day` reads one day's file,
so it folds the corrections filed on that day. Body-state readings are not part of
this record: a re-date moves the session, not the soreness/pain readings logged
with it.

Synthetic example — a session logged without an RPE, then given one, then moved a
day earlier:

```jsonl
{"id":"obs_2026_01_15_001","kind":"workout","recorded_at":"2026-01-15T19:05:00-05:00","occurred_at":"2026-01-15T19:05:00-05:00","occurred_at_precision":"exact","logical_date":"2026-01-15","payload":{"type":"climbing","duration_min":60},"refs":{}}
{"id":"obs_2026_01_15_002","kind":"workout","recorded_at":"2026-01-15T21:30:00.123456789-05:00","occurred_at":"2026-01-15T19:05:00-05:00","occurred_at_precision":"exact","logical_date":"2026-01-15","payload":{"rpe":4},"refs":{"corrects":"obs_2026_01_15_001"}}
{"id":"obs_2026_01_14_001","kind":"workout","recorded_at":"2026-01-15T21:31:00.987654321-05:00","occurred_at":"2026-01-14T00:00:00-05:00","occurred_at_precision":"approximate","logical_date":"2026-01-14","payload":{},"refs":{"corrects":"obs_2026_01_15_001","redate":true}}
```

Folded, the session reads as one `climbing` session of 60 minutes at RPE 4 on
2026-01-14 — even though the re-date's id sorts first — while all three lines
remain on disk as the audit trail.

### Measurement voids — append-only retraction of a reading

A measurement reading is one `KindMeasurement` observation event, and like a story
or a session it is never rewritten. `lucid obs void <obs-id>`
([`../usage/commands.md`](../usage/commands.md#obs-void)) retracts one by appending
a **void** — a new `KindMeasurement` event that carries:

- `refs.corrects: <obs_id>` — the reading it retracts, by its stable `obs_…` id.
- `refs.void: true` — the reserved boolean modifier
  ([`../observations.md`](../observations.md) §2) that marks the correction as a
  retraction rather than an overlay. Like `refs.redate` it is a modifier, not an
  id.
- an **empty payload** and **no tags** — no metric, value, unit or reason text, so
  a void carries nothing a projection could leak.
- its own `occurred_at` (now, `exact` precision) and the current `logical_date`,
  so it files in the current day's file however old the reading is.

**Retract, never overlay.** There is no `obs amend`: a void drops a reading whole.
A wrong value, unit, metric or day is fixed by void + re-log — void the reading,
then capture the right one with `lucid obs measurement <metric> <value> <unit>
--day @YYYY-MM-DD`, a new event with a new id on the right day. The metric is part
of a reading's identity, so an overlay could not repair a reading logged under the
wrong one anyway.

**The fold rule.** The readers that project measurements — the measurement export
and the clinician packet's "Measurements in range" section — fold voids over the
**whole** measurement history before any window applies: they collect every void's
target, then drop both the voids and those targets. A void filed today therefore
drops a reading from months ago even when today is outside the requested window,
and a void whose target is absent drops only itself. The fold touches measurement
events only; every other kind passes through untouched, and neither the `series`
export nor the packet's pain/med/intervention timeline reads measurement events.

**The day view keeps both.** `/day` is raw history and does not fold voids: the
reading still lists on its own day, and the void lists on the day it was filed as
`measurement void of <target> (<id>)` — a void, never an empty or partial reading.
An older `lucid` that does not know `refs.void` sees a valueless reading, which the
export's numeric rule skips.

**Measurement-only scope.** `obs void` voids `measurement` readings only. `workout`
and `memory` keep their overlay verbs (`workout amend` and `memory amend`, above),
and every other kind is not voidable yet. A void can't be voided, and a reading is
voided once. Every refusal is decided before any write:
[`error-states.md`](error-states.md) Ov-1..Ov-7.

Synthetic example — a weight logged wrong, voided the next morning, then re-logged
on its own day:

```jsonl
{"id":"obs_2026_03_04_002","kind":"measurement","recorded_at":"2026-03-04T07:40:00-05:00","occurred_at":"2026-03-04T07:40:00-05:00","occurred_at_precision":"exact","logical_date":"2026-03-04","payload":{"metric":"weight","value":"70.5","unit":"kg"},"tags":[],"refs":{}}
{"id":"obs_2026_03_05_001","kind":"measurement","recorded_at":"2026-03-05T08:10:00-05:00","occurred_at":"2026-03-05T08:10:00-05:00","occurred_at_precision":"exact","logical_date":"2026-03-05","payload":{},"tags":[],"refs":{"corrects":"obs_2026_03_04_002","void":true}}
{"id":"obs_2026_03_04_003","kind":"measurement","recorded_at":"2026-03-05T08:11:00-05:00","occurred_at":"2026-03-04T00:00:00-05:00","occurred_at_precision":"approximate","logical_date":"2026-03-04","payload":{"metric":"weight","value":"70.3","unit":"kg"},"tags":[],"refs":{}}
```

Projected, the measurement export reads one `weight` row —
`2026-03-04,weight,70.3,kg,obs_2026_03_04_003` — while all three lines remain on
disk: `/day 2026-03-04` lists both readings, and `/day 2026-03-05` the void.

### Naming conventions

| Kind | Convention | Example |
|------|------------|---------|
| Raw entry id | `raw_YYYY_MM_DD_HH_MM` (creation time, local TZ). Append `_SS` if a same-minute collision is detected. The id is a creation-time identifier only: it is **not** the entry's logical day and is never used for day grouping (§"Raw entries" → "Day attribution"). | `raw_2026_05_05_19_42`, or `raw_2026_05_05_19_42_07` on collision |
| Media attachment | `YYYY-MM-DD-<slug>.<ext>` — logical-day prefix + a low-signal slug (from the caption, else the original basename), original extension preserved. Append `_N` on a same-day slug collision. The metadata sidecar is `<stored-filename>.json`. | `2026-07-10-handwritten-notes.jpg` (+ sidecar `…-notes.jpg.json`) |
| Processed artifact id | Same id as the raw entry it describes. | `raw_2026_05_05_19_42.json` |
| Insight id | `i_YYYY_MM_DD_<slot>` where `<slot>` is `a`, `b`, ... per day. | `i_2026_05_05_a` |
| Session id | `session_YYYY_MM_DD_HH_MM` (thread open time, same `_SS` rule). | `session_2026_05_05_19_42` |
| Person key | `person_<initial>-<word>` derived deterministically from the display name. See "person_key derivation" below. | `person_a-river` |
| Reflection id | `reflection_YYYY_wWW` (ISO week). | `reflection_2026_w18` |
| Reframe id | `reframe_YYYY_MM_DD_<seq>` (logical day + per-day sequence, assigned single-writer as max-seq+1, never line count; zero-padded to three digits, wider values legal). A correction appends a new entry whose `refs.corrects` names the superseded id — history is never rewritten. See [`reframes.md`](../reframes.md). | `reframe_2026_08_23_001` |
| Focus id | `focus_YYYY_MM_DD_<seq>` (logical day + per-day sequence, assigned single-writer as max-seq+1, never line count; zero-padded to three digits, wider values legal). A retirement appends a new entry whose `refs.retires` names the target id, folding it to `retired` — history is never rewritten or deleted. See [`focus.md`](../focus.md). | `focus_2026_08_23_001` |
| Rep id | `rep_YYYY_MM_DD_<seq>` (logical day + per-day sequence, assigned single-writer as max-seq+1, never line count; zero-padded to three digits, wider values legal). A retirement appends a new entry whose `refs.retires` names the target id, folding it to `retired` — history is never rewritten or deleted. See [`reps.md`](../reps.md). | `rep_2026_08_23_001` |
| Gratitude entry id | `gratitude_<slug>` — the salted registry key derived from the normalized phrase (the `people/` key derivation), stable across the entry's life; shown by `list` and targeted by `--into` / `merge`. See [`gratitude.md`](../gratitude.md). | `gratitude_a-river` |
| Gratitude receipt id | `grat_YYYY_MM_DD_<seq>` — one per appended tally event (`occurrence` / `seed` / `merge` / `expressed`), assigned single-writer as max-seq+1 over that logical date across the whole gratitude registry (historical per-entry ids included), so it is unique across the Ledger and a new date starts at `001`; ids minted before this rule used a per-entry seq, may repeat across entries, and stay valid (never rewritten); returned by every `add` / `import` / `merge` / `reconcile --apply` fold / `thank`, distinct from the stable entry id. See [`gratitude.md`](../gratitude.md). | `grat_2026_08_24_001` |
| Wheel entry id | `wheel_YYYY-MM` — the calendar month the wheel covers (deterministic, unsalted, one file per month under `registries/wheel/`), stable forever; shown by `list`. See [`wheel.md`](../wheel.md). | `wheel_2026-09` |
| Wheel receipt id | `wheel_YYYY_MM_<seq>` — one per appended `snapshot`, assigned single-writer as max-seq+1 over that month's history (zero-padded to three digits, wider values legal); returned by every `wheel add`, distinct from the stable entry id. A second `add` for the same month mints the next receipt and wins on read (latest-wins). See [`wheel.md`](../wheel.md). | `wheel_2026_09_001` |
| Retro item id | `R-NNN` — the parked-item id, minted **globally monotonic** as the max `R-NNN` across all `park` lines plus one (zero-padded to three digits, wider values legal; `park` auto-mints, `import` supplies explicit ids). A `resolve` / `defer` references it without advancing the counter. Shown by `list`, targeted by `show` / `resolve` / `defer`. See [`retro.md`](../retro.md). | `R-012` |
| Retro receipt id | `retro_event_YYYY_MM_DD_<seq>` — one per appended retro event (`park` / `resolve` / `defer`), assigned single-writer per logical-day as max-seq+1; returned by every write, distinct from the stable `R-NNN` item id. See [`retro.md`](../retro.md). | `retro_event_2026_08_23_001` |
| Identity event id | `identity_YYYY_MM_DD_<slot>` — one per appended identity-log event (`status` / `claim` / `release` / `hold` / `pin` / `move_ref`), dated by the local date the event is recorded and minted single-writer as the first unused per-day slot (`a`, `b`, … `z`, `aa` — the anchor-event `SlotLabel` grammar) in the file, never the line count; a damaged line whose id can still be read keeps its slot, so an id is never reissued. Returned by every `lucid person dormant` / `claim` / `release` / `move-ref` write. See §"Identity log" and [ADR-0016](../adr/0016-person-status-and-name-claims.md). | `identity_2026_11_17_a` |
| Contact event id | `contact_YYYY_MM_DD_<slot>` — one per appended contact event (`cadence` / `contact` / `snooze` / `void`), dated by the event's logical day (a backdated contact takes its own day) and minted single-writer as the first unused per-day slot (`a`, `b`, … `z`, `aa` — the anchor-event `SlotLabel` grammar) in that day's shard, never the line count. A correction appends a `void` whose `refs.voids` names the target; cadence events are never voided. Returned by every `lucid contact` write. See [ADR-0014](../adr/0014-contact-check-ins.md). | `contact_2026_10_29_a` |

People keys deliberately do not encode real names; the storage adapter
maintains a `display_name` field separately so the on-disk filenames
remain low-signal.

#### Time zone rule

All timestamps under `~/.lucid/` are ISO-8601 with the host's local TZ
offset (for example `2026-05-05T19:42:11-04:00`). The MVP does not
normalize to UTC, does not store a separate timezone field, and does
not assume DST behavior beyond what the host's clock reports. SQLite
migration preserves the offset on read by storing the literal string.

#### Same-minute id collision rule

Raw entry, processed artifact, and session ids all encode minute
precision. If `storage.write_raw` (or `write_session`) is called and
the candidate id already exists on disk, the writer appends `_SS`
(zero-padded seconds) and tries again. If `_SS` also collides, the
writer appends `_SSS` (a small monotonic counter, starting at 1)
until the id is unique. Writers never overwrite an existing id under
`raw/` or `sessions/`.

#### `person_key` derivation

Given a `display_name` from Structuring, the deterministic People
routine produces a low-signal slug as follows:

```text
normalized = lowercase(strip_punct_and_whitespace(display_name))
hash       = sha256(normalized)              # 32 bytes
b0, b1     = hash[0], hash[1]                # first two bytes
b2, b3     = hash[2], hash[3]                # next two bytes
N          = len(WORDLIST)                   # 256, fixed
word1      = WORDLIST[(b0 * 256 + b1) % N]
word2      = WORDLIST[(b2 * 256 + b3) % N]
key        = "person_" + word1[0] + "-" + word2
```

* `WORDLIST` is the fixed file at
  `~/projects/lucid/data/person_keys_wordlist.txt`, one one-syllable
  low-signal English word per line (river, pine, meadow, stone,
  wren, ...). The list is committed with the repo and is read-only;
  changing it is a breaking schema change.
* If the resulting `key` already exists in `~/.lucid/people/` for a
  **different** normalized name, the writer appends `-2`, `-3`, ...
  until unique (`person_a-river`, `person_a-river-2`, ...).
* **One extension (ADR-0016).** When a new person is minted under a
  name whose every existing holder is **dormant** (§"Identity log"), a
  slot whose canonical record has the **same** normalized name but is
  dormant also counts as taken, so the new record takes the next free
  collision suffix (`person_a-river-2`, then `-3`, ...). This happens
  only on the two mint paths — a captured mention whose only exact
  holders are dormant (§"Resolving a bare name"), and `person create`.
  `DerivePersonKey` and every existing key are unchanged. These two
  rules are the only reasons a slug ever drifts from the deterministic
  output.
* `aka[]` on the people record carries every display variant ever
  seen so a future search can resolve "M." back to `person_a-river`.

Structuring never derives this slug itself; the People routine
inside the storage adapter does, immediately before
`storage.write_processed` runs (see
[`agent-contracts.md`](agent-contracts.md) §"How contracts compose").

### `lucid.json`

The single global config file. Tiny, hand-editable, agent-readable.

```json
{
  "version": 1,
  "home": "~/.lucid/",
  "raw_dir": "raw",
  "processed_dir": "processed",
  "insights_dir": "insights",
  "people_dir": "people",
  "sessions_dir": "sessions",
  "reflections_dir": "reflections",
  "wordlist_path": "data/person_keys_wordlist.txt",
  "recent_window": 7,
  "recent_window_max": 14,
  "intake_max_questions": 4,
  "ask_insights_cap": 50,
  "ask_reflections_cap": 12,
  "self_facts_cap": 40,
  "proposal_pause": {"unanswered_threshold": 3, "pause_days": 14},
  "person_dominance_threshold": 0.5,
  "agent_versions": {
    "intake": "intake-2026.05.0",
    "structuring": "structuring-2026.05.0",
    "reflection": "reflection-2026.05.0",
    "safety_consent": "safety-2026.05.0"
  },
  "bootstrap_mode": false,
  "provider": {
    "backend": "claude_cli",
    "model": "opus",
    "timeout_seconds": 120,
    "endpoint": "http://localhost:11434",
    "roles": {}
  },
  "companion": {
    "enabled": false,
    "morning_template": "",
    "night_template": "",
    "system_prompt": "",
    "morning_routine": "",
    "night_routine": "",
    "birthdate": "",
    "life_horizon_age": 0,
    "model": ""
  },
  "workout": {
    "enabled": false,
    "program": "",
    "slot_time": "",
    "system_prompt": "",
    "template": "",
    "model": "",
    "followup_time": "",
    "followup_template": ""
  },
  "contact_weekly": {
    "enabled": false,
    "weekday": 1,
    "time": "09:00"
  },
  "contact_daily": {
    "enabled": false,
    "time": "07:30",
    "all_clear": false
  },
  "weigh_in": {
    "enabled": false,
    "weekday": 6,
    "time": "09:00",
    "template": ""
  },
  "gratitude": {
    "match": {
      "tier2_high": 0.85,
      "tier2_margin": 0.15,
      "ambiguous_floor": 0.5,
      "tier3_enabled": false,
      "tier3_backend": "claude_cli",
      "tier3_model": "sonnet",
      "tier3_high": 0.9,
      "tier3_margin": 0.2,
      "tier3_timeout_seconds": 30,
      "tier3_max_candidates": 200
    }
  }
}
```

* `wordlist_path` is resolved relative to the repo root
  (`~/projects/lucid/`); the file is read-only and shipped with the
  repo, not under `~/.lucid/`.
* `recent_window` is the per-session Reflection window default;
  `recent_window_max` is the hard ceiling — the router refuses any
  configured value above this and clips to 14.
* `ask_insights_cap` and `ask_reflections_cap` are the slice caps the
  router applies to `/ask` (see
  [`agent-contracts.md`](agent-contracts.md) §3
  `reflection.answer_grounded`).
* `self_facts_cap` is the third `/ask` slice cap — the self facts
  (`engine/self.json`, owned by
  [`engine-module.md`](engine-module.md)) the router grounds an answer
  on. Unlike the other two it is **ordered by namespace priority then
  key, never by recency**: an atemporal fact has no recency worth
  sorting on, and a recency slice would evict a blood type recorded in
  year one in favor of last week's trivia.
* `proposal_pause` configures the router-level proposal pause: after
  `unanswered_threshold` consecutive unanswered proposals, the router
  stops invoking `reflection.propose` for `pause_days` days (see
  [`agent-contracts.md`](agent-contracts.md) §3 "Proposal pause").
* `person_dominance_threshold` is the share of window entries
  mentioning one person above which `/reflect gate` and `/person`
  surface a dominance line — deterministic router copy, hypothesis
  language, gate cadence only (see
  [`agent-contracts.md`](agent-contracts.md) §3 "Gate recall").
* `provider` selects the model backend for the agentic verbs (`/checkin`,
  `/reflect`, `/ask`) — the config seam ADR-0006 mandates. `backend` is
  `claude_cli` (the zero-setup default, an on-host `claude -p` one-shot) or `ollama`
  (a local `/api/chat` daemon call); `model` is the backend's model (default `opus`;
  e.g. `qwen2.5:14b` for Ollama); `timeout_seconds` bounds every call so a hung
  backend degrades to a timeout rather than waiting forever; and `endpoint` is the
  Ollama base URL (default `http://localhost:11434`, ignored by the Claude CLI
  backend). The reserved `roles` map is empty by default — one configured backend
  serves all four agent roles for now, and per-role `{backend, model}` overrides drop
  in there later without a schema change. **No model API key lives here, or anywhere
  in `lucid.json`** — auth is the vendor CLI's or the local daemon's. Full
  per-backend invocation contract:
  [`../adr/0006-model-access.md`](../adr/0006-model-access.md) §"Pinned invocation
  contracts".
* `companion` configures the optional daily companion — the Mirror-side,
  model-allowed job that composes and delivers the morning and night
  messages. It ships **off** (`enabled: false`): a fresh Ledger runs the
  pure Engine (bell/tripwire) unchanged until an operator opts in.
  `morning_template`, `night_template`, and `system_prompt` are **explicit
  per-file paths**, each pointing at one opaque, self-contained prompt file
  the compose worker opens directly — lucid never traverses into the
  directory holding them (no dir-walk, no filename convention), so the block
  is the whole personal/OSS seam: point the paths at any template dir you
  like. When `enabled` is true all three prompt paths must be non-empty or the
  config is rejected. `morning_routine` and `night_routine` are two **optional**
  opaque file-path keys — the same explicit-path seam as the three prompt files
  — pointing at the operator's own morning and night routine documents. When
  set, the compose worker reads each file and injects its contents as **context**
  for that window's message, so the companion grounds its interpretation and next
  action in the routine the operator actually intends instead of inventing one
  each day; lucid never walks the directory holding them. They are **not**
  required when `enabled` is true — an absent or empty routine key simply omits
  the routine grounding (feature off for that window), so they never widen the
  enabled-config requirement beyond the three prompt paths. `birthdate` and
  `life_horizon_age` are two **optional** keys that add the status panel's
  life-weeks line: `birthdate` is the operator's date of birth (`YYYY-MM-DD`),
  and `life_horizon_age` is the age the weeks-remaining figure counts down to
  (default `90` when unset or `≤ 0`). When `birthdate` is set the panel renders
  weeks lived (up) and weeks to the horizon (down); when it is empty the line is
  omitted, so — like the routine paths — these never widen the enabled-config
  requirement. A **non-empty** `birthdate` that does not parse as `YYYY-MM-DD` is
  rejected at load (a typo shouldn't silently drop the frame). Both are plain
  dates/counts, not a Ledger record — the birthdate lives here in config, not in
  `engine/self.json`, so the panel needs no Sanctuary read. `model` optionally
  overrides `provider.model` for the companion's compose call (empty inherits the
  provider default). Fire
  **times are not companion keys** — the companion inherits the `chain.json`
  bell/tripwire marks so it can never drift from the deterministic pair. Like
  the provider block, `companion` is credential-dumb: the target channel and
  the harness token stay env-only (`LUCID_USER_CHANNEL_ID` /
  `LUCID_HARNESS_TOKEN`), never in `lucid.json`.
* `workout` configures the optional **workout companion** — the config-gated,
  off-by-default surface that recommends today's workout, records it, and
  reviews progress ([`workout-module.md`](workout-module.md)). It ships **off**
  (`enabled: false`) like `companion`. `program` is an **opaque per-file path**
  the loader opens directly (no dir-walk) — the generic-schema program JSON,
  which is the whole personal/OSS seam: the repo ships only a synthetic example
  program, and the operator points `program` at their own (private) program file.
  `system_prompt` and `template` are the two prompt paths for the model's phrasing
  call, the same explicit-path seam as the companion's. `slot_time` is the daily
  slot's local fire time (`HH:MM`) — **configurable, default midday**, and unlike
  the companion the workout slot does **not** inherit the chain marks (the bell
  and tripwire defend the night chain; a workout window is a separate personal
  choice). When `enabled` is true, `program`, `system_prompt`, and `template` must
  be non-empty and `slot_time` a valid `HH:MM`, or the config is rejected.
  `model` optionally overrides `provider.model` for the phrasing call. Like
  `companion`, `workout` is credential-dumb — no channel id, token, or model API
  key lives here. The two new observation kinds this surface reads and writes —
  `workout` and `body_state` — live in the observations tree (schemas owned by
  [`observations-module.md`](observations-module.md) and
  [`../observations.md`](../observations.md) §3), enable-gated and off by default;
  `~/.lucid/` gains no new top-level tree for the workout module — the program
  file it reads is the operator's, outside the Ledger.
  Three optional keys add the **afternoon follow-up**, a model-free nudge that
  is skipped when a workout is already logged
  ([`workout-module.md`](workout-module.md) §"The follow-up slot",
  [ADR-0017](../adr/0017-scheduled-nudges.md) §2). `followup_time` is its local
  `HH:MM` mark (default `""`, which turns it off); `followup_weekdays` lists the
  cron weekdays it runs on (`0`=Sunday … `6`=Saturday; absent or empty means
  every day, and it is never written as `null`); `followup_template` is an
  **opaque per-file path** to its message template (default `""`, the generic
  built-in). The follow-up is on when `enabled` is true and `followup_time` is
  non-empty, and only then are the keys checked: `followup_time` must be a valid
  `HH:MM` strictly later than `slot_time`, and `followup_weekdays` must hold
  values `0`–`6` with no duplicates, or the config is rejected naming the key.
  The template file is **never read at load** — `lucid validate` (its `nudges`
  check) and the fire-time render check it. A typical setup:

  ```json
  "workout": {
    "enabled": true,
    "slot_time": "15:00",
    "followup_time": "16:00",
    "followup_weekdays": [1, 2, 3, 4, 5, 6],
    "followup_template": "/home/you/lucid-prompts/workout-followup.md"
  }
  ```

  (the other `workout` keys elided). Its per-day delivery receipt is the
  companion receipt window `workout_followup`
  (`engine/companion/receipt_workout_followup.json`); it shares the workout
  node's job database.
* `contact_weekly` configures the optional **Monday contact check-in post**
  ([`../usage/contact.md`](../usage/contact.md),
  [ADR-0014](../adr/0014-contact-check-ins.md)) — a fixed, model-free list of
  who is due this week and who is still open from before, plus the week's
  birthdays, posted to the user's own channel. It ships **off**
  (`enabled: false`). `weekday` is the cron weekday of the fire mark (`0`=Sunday
  … `6`=Saturday, default `1`) and `time` the local `HH:MM` mark (default
  `"09:00"`). An absent block, or an absent key, reads those defaults; when
  `enabled` is true, a `time` that is not `HH:MM` or a `weekday` outside `0`–`6`
  is rejected at load, naming the key — the same validation as
  `witness_report`. Like `companion`, it is credential-dumb: the channel stays
  env-only (`LUCID_USER_CHANNEL_ID`) and no token lives here. The cadences and
  contacts it reads live in `~/.lucid/contacts/`, and its per-week delivery
  receipt in `contacts/weekly_receipt.json`; its job database is disposable
  machinery outside the Ledger (`LUCID_CONTACT_WEEKLY_DB`).
* `contact_daily` configures the optional **daily contact note**
  ([`../usage/contact.md`](../usage/contact.md),
  [ADR-0017](../adr/0017-scheduled-nudges.md) §3) — a fixed, model-free note
  with today's birthdays, then who is still open from before, then who is due
  this week, posted to the user's own channel. It ships **off**
  (`enabled: false`). `time` is the local `HH:MM` mark (default `"07:30"`).
  `all_clear` (default `false`) decides an empty day: `true` posts the one fixed
  all-clear line, `false` posts nothing. An absent block, or an absent key, reads
  those defaults; when `enabled` is true, a `time` that is not `HH:MM` is
  rejected at load, naming the key. Credential-dumb like `contact_weekly`. It
  reads the same `~/.lucid/contacts/` store. Its per-day delivery receipt is
  `contacts/daily_receipt.json` — `{date, message_id, channel_id, verified,
  delivered_at}`, keyed by the occurrence's date and written atomically. Like
  `weekly_receipt.json` it sits at the root of the contact tree, so the day-shard
  readers, which walk only `contacts/YYYY/MM/contact_*.jsonl`, never read it.
  Its job database is disposable machinery outside the Ledger
  (`LUCID_CONTACT_DAILY_DB`, default `contact-daily.db`).
* `weigh_in` configures the optional **weigh-in**
  ([`../usage/weigh-in.md`](../usage/weigh-in.md),
  [ADR-0017](../adr/0017-scheduled-nudges.md) §4) — a weekly, model-free prompt
  to step on the scale that shows the last `weight` reading, folded through
  §"Measurement voids" so a voided reading never shows. It ships **off**
  (`enabled: false`). `weekday` is the cron weekday of the fire mark (`0`=Sunday
  … `6`=Saturday, default `6`), `time` the local `HH:MM` mark (default
  `"09:00"`), and `template` an **opaque per-file path** to its message template
  (default `""`, the generic built-in), with the placeholders `{{last_weight}}`
  and `{{last_date}}`. An absent block, or an absent key, reads those defaults;
  when `enabled` is true, a `time` that is not `HH:MM` or a `weekday` outside
  `0`–`6` is rejected at load, naming the key. The template file is **never read
  at load**. Credential-dumb like `contact_weekly`. Its per-occurrence delivery
  receipt is the companion receipt window `weigh_in`
  (`engine/companion/receipt_weigh_in.json`); its job database is disposable
  machinery outside the Ledger (`LUCID_WEIGH_IN_DB`, default `weigh-in.db`).
* `gratitude.match` tunes how a nightly `lucid gratitude add` decides which
  tally entry a phrase lands on ([`../gratitude.md`](../gratitude.md) §7).
  `tier2_high` / `tier2_margin` and `tier3_high` / `tier3_margin` are each
  tier's **high cutoff** and **top-1/top-2 margin** — an automatic bump needs
  both; `ambiguous_floor` is the score at or above which a not-confident match
  is **suggested** rather than a new entry created. All five are scores in
  [0, 1]; a value outside that range, or an `ambiguous_floor` above either high
  cutoff, is clipped to its default with a load-time warning. `tier3_enabled`
  gates the optional by-meaning judge (the only model-backed step; tiers 1–2 are
  deterministic and always on) and defaults to `false` — tier 3 is an **opt-in**.
  `tier3_backend` and `tier3_model` override `provider.backend` /
  `provider.model` for that one call (empty inherits — the companion/workout
  `model` rule); they default to `claude_cli` / `sonnet`, the configuration that
  cleared the trust gate
  ([`../adr/0012-gratitude-semantic-matching.md`](../adr/0012-gratitude-semantic-matching.md)
  §6), so enabling tier 3 sends the phrase and candidate wordings — only those —
  to the hosted model, while `ollama` keeps them on the machine. An unrecognized
  `tier3_backend` is coerced to `ollama` with a warning — fail-safe toward local.
  `tier3_timeout_seconds` (≥ 1)
  bounds the judge call so a stalled model never holds up an `add`;
  `tier3_max_candidates` (≥ 1) caps how many entries one judge call carries. No
  key, token, or credential lives here.

Agent versions are stamped into every processed artifact and insight
so the system can later identify "this insight was produced by a prompt
we no longer use".

## Raw entries — `~/.lucid/raw/`

**Format:** Markdown with YAML frontmatter. One file per entry.

**Mutability:** **Immutable.** The storage adapter has no
`update_raw`. If the user wants to add detail, they create a new entry
that references the original by id.

### Schema

```markdown
---
id: raw_2026_05_05_19_42
recorded_at: 2026-05-05T19:42:11-04:00
occurred_at: 2026-05-05T18:00:00-04:00
occurred_at_precision: exact          # exact | approximate | range
occurred_at_end: null                  # set when precision: range
source: discord
session_id: session_2026_05_05_19_42
command: /checkin                      # /log | /checkin | /bootstrap | /closeout
intake_questions:
  - "What part of it stuck with you afterward?"
  - "How did that land for you, after?"
agent_versions:
  intake: intake-2026.05.0
bootstrap: false
---

# Entry

The dinner with M. and J. went sideways again. The bit where I tried
to push back on the plan and then dropped it — I just kind of agreed.

Annoyed. A little embarrassed. Not at them, more at myself for
folding.
```

### Field semantics

| Field | Required | Meaning |
|-------|----------|---------|
| `id` | yes | Stable, sortable identifier. |
| `recorded_at` | yes | When the user wrote this (always "now" at write time). |
| `occurred_at` | yes | When it happened. Equal to `recorded_at` for "now" entries. A backdated capture (`--day`) keeps the real `recorded_at` and moves only `occurred_at`, at `approximate` precision. Always the true instant — never rewritten to a day boundary; the entry's logical day is *derived* from it (§"Day attribution"). |
| `occurred_at_precision` | yes | `exact`, `approximate`, or `range`. Mirrors `technical-spec.md`. |
| `occurred_at_end` | no | Only set when `precision: range`. |
| `source` | yes | Harness identifier — a non-empty well-formed token, **normalized** on write (trimmed, lowercased, charset-restricted to `[a-z0-9._:-]`). Empty or malformed input is rejected with a clear error, never silently coerced or dropped. **No allowlist**: a recommended vocab (`cli`, `discord`, future surfaces) is documented but not enforced, so a new harness needs a passed token, not a code change. The relaying `agent`/`model` are **not** duplicated onto the (immutable) raw entry — a reader follows `session_id` to the session record's provenance cluster (`harness`/`channel_id`/`thread_id`/`agent`/`model`). |
| `session_id` | yes | The session/thread this entry belongs to. |
| `command` | yes | Which command produced it: `/log`, `/checkin`, `/bootstrap`, or `/closeout` (the nightly journal line — see [`engine-module.md`](engine-module.md)). |
| `intake_questions` | no | Present for `/checkin`; the questions Intake actually asked. |
| `agent_versions` | yes | Which agent versions touched the entry at write time. |
| `bootstrap` | yes | `true` when the entry was written while **historical-entry (bootstrap) mode is on** — set from the persisted `bootstrap_mode`, whatever verb produced the entry (`/checkin`, `/log`, `/attach`). Reflection.propose is suppressed for these. Observation-backed verbs (`obs`, `memory`, `workout log`) write no raw entry of their own and so carry no bootstrap flag: the observation envelope is frozen and gains no field for it. Bootstrap mode is orthogonal to backdating — it suppresses pattern proposals during a bulk history load, while `--day` decides which logical day an entry lands on; neither relaxes or overrides the other's rules. |

### Day attribution

A raw entry belongs to the **logical day of its `occurred_at`**, derived
at read time — the entry stores no `logical_date` field, and nothing on
disk changes when the rule is applied. The derivation is the one shared,
precision-aware rule of [`../observations.md`](../observations.md) §2:
an `exact` `occurred_at` is rollover-aware (`D <rollover> ≤ t < D+1
<rollover>`, inclusive at the rollover), an `approximate` one (a `--day
@D` capture, stored at `D`'s local midnight) keys on its plain calendar
date, and a `range` one on its start's calendar date. The rollover is
the **top-level** `rollover` in `engine/chain.json` (the `default`
profile; per-profile overrides are not consulted on this path), and
04:00 when `chain.json` is absent or that value is invalid.

`lucid day` groups raw entries by this logical day, across every
`raw/YYYY/MM/` shard — **never** by the raw id's date or the
`recorded_at` date. So a bare 00:33 capture lists under the day before
its id's date, and a `--day @D` entry recorded a week later still lists
under `D`. The id, the shard, and `recorded_at` keep the real creation
time unchanged: they say when an entry was *written*, `occurred_at` says
when it *happened*, and the logical day is derived from the latter.

### Example: `/log` entry (no Intake)

```markdown
---
id: raw_2026_05_06_07_15
recorded_at: 2026-05-06T07:15:02-04:00
occurred_at: 2026-05-06T07:15:02-04:00
occurred_at_precision: exact
source: discord
session_id: session_2026_05_06_07_15
command: /log
agent_versions:
  intake: null
bootstrap: false
---

# Entry

Quiet day. Read for an hour. Felt fine.
```

### Example: bootstrap entry with approximate timestamp

```markdown
---
id: raw_2026_05_07_22_03
recorded_at: 2026-05-07T22:03:44-04:00
occurred_at: 2014-09-01T00:00:00-04:00
occurred_at_precision: approximate
source: discord
session_id: session_2026_05_07_22_03
command: /bootstrap
agent_versions:
  intake: intake-2026.05.0
bootstrap: true
---

# Entry

Around the time I started my second job. I remember a stretch of
months where I felt invisible in meetings.
```

## Media attachments — `~/.lucid/media/`

**Format:** the stored file is the original binary, byte-for-byte — **any
file, stored opaquely** (a photo, a scanned PDF, a handwritten page, an
artifact). Lucid never inspects, transcodes, or interprets the content at
capture: there is no type gate and no allowlist. Video and audio are excluded
by convention (the capture surface simply does not route them), not by a hard
reject at the verb. Each stored file is paired with a small JSON **metadata
sidecar**.

**Mutability:** **Immutable**, exactly like `raw/`. The storage adapter has no
`update_media`; a correction is a new attachment. A binary is primary data that
exists nowhere else — it is backed up, never regenerated.

Attachments are written by the deterministic, agent-free `lucid attach` verb
(see [`../usage/commands.md`](../usage/commands.md) §`attach`). No model runs in
the write path (P3): the copy, the hash, and the sidecar are all mechanical.
Every attachment also emits one immutable `raw/` entry that references it, so the
media is discoverable by the same reads that walk the Ledger — the day view
([`../usage/commands.md`](../usage/commands.md) §`day`) surfaces the day's media
as an inventory `Media:` line (stored path and caption only, never a score).

### Layout

Files shard by logical day under `YYYY/MM/`, mirroring `raw/`:

```
~/.lucid/media/
└── 2026/07/
    ├── 2026-07-10-handwritten-notes.jpg          # the stored binary
    └── 2026-07-10-handwritten-notes.jpg.json     # its metadata sidecar
```

The filename is `YYYY-MM-DD-<slug>.<ext>`:

* `YYYY-MM-DD` is the **logical day** the attachment is attributed to — 04:00
  rollover-aware, and `--day @yesterday` steps back from the current logical day
  (so before the 04:00 rollover it names the day before the one a bare capture
  files under), reusing the same day resolution as observations (§ backdating in
  [`observations-module.md`](observations-module.md); no second clock). A day in
  the future is rejected and nothing is saved.
* `<slug>` is a low-signal label derived from the caption when present, else the
  original basename — lowercased, alphanumeric-and-hyphen, truncated.
* `<ext>` is the **original extension, preserved** (content stored opaquely).

A same-day slug collision appends `_N` (`…-notes_2.jpg`), the same discipline as
the raw same-minute rule. The sidecar is `<stored-filename>.json` — the stored
filename **including its extension** plus `.json` — so a `.json` original
(`…-export.json`) and its sidecar (`…-export.json.json`) never collide.

### Sidecar schema

**Format:** JSON. One file per stored attachment.

```json
{
  "id": "2026-07-10-handwritten-notes.jpg",
  "sha256": "3b1f0c8e…e9",
  "original_filename": "IMG_4823.jpg",
  "captured_at": "2026-07-10T21:14:07-04:00",
  "logical_day": "2026-07-10",
  "caption": "handwritten session notes, page 1",
  "alt": null,
  "raw_entry_id": "raw_2026_07_10_21_14",
  "source": "cli"
}
```

| Field | Required | Meaning |
|-------|----------|---------|
| `id` | yes | The stored filename (`YYYY-MM-DD-<slug>.<ext>`) — the on-disk name of the binary. |
| `sha256` | yes | Integrity hash of the stored bytes, computed at write. A reader re-hashes the file and compares to detect corruption or drift. |
| `original_filename` | yes | The basename as dropped, preserved for provenance even though the stored name is derived. |
| `captured_at` | yes | When the attachment was written (local TZ, same offset rule as every other record). |
| `logical_day` | yes | The logical day (`YYYY-MM-DD`) the attachment is attributed to — the filename prefix, from the shared rollover/backdate rules. |
| `caption` | no | Optional free-text caption, stored verbatim. Absent on the frictionless "drop it" path. |
| `alt` | no | Optional alt-text for a future accessible surface; `null` when unset. |
| `raw_entry_id` | yes | The immutable `raw/` entry emitted alongside the attachment that references it — the link the day view and the Mirror follow. |
| `source` | yes | Provenance token — the capture surface (`cli`, or a harness token), normalized on write, exactly as on the raw entry / session record. |

### Durability — backed up, never committed

The media store lives under `~/.lucid/`, the user-owned state root, **wholly
separate from the code repository**. Binaries are **backed up by the
state-folder backup, never committed** to git: the Ledger is the record and its
backup is the durability story, so no code repo ever swells with photos. This is
the same "primary data is permanent" rule the trees above follow — `media/` is
primary, immutable, and belongs to the user, so a backup of `~/.lucid/` covers it
in full — and it is an explicit entry in the backup manifest
(`deploy.BackupManifest`, [`local-runtime.md`](local-runtime.md)
§Rebuildability), so the claim and the manifest agree.

### Read projections — `day`, and the `gallery` timeline

Nothing in the media store is ever mutated by a read. Two read-only surfaces
project the sidecars above: [`day`](../usage/commands.md#day) surfaces a single
day's media as an inventory line, and [`gallery`](../usage/commands.md#gallery)
projects media **across time** — a date-ordered timeline for before/after
comparison. `gallery` reads the media store here plus the link ledger
(§"Link ledger", for its `--to <kind>:<key>` single-subject filter) and orders the
result **ascending by `logical_day`**; it introduces **no new on-disk state** — no
new file, directory, or sidecar field. Its `--json` emits the sidecar's **nine
stored fields verbatim** — `id`, `sha256`, `original_filename`, `captured_at`,
`logical_day`, `caption`, `alt`, `raw_entry_id`, `source` — plus one **derived**
field, `stored_path`: the on-disk path (`~/.lucid/media/YYYY/MM/<id>`) computed
from `logical_day` + `id` at read time and **never** written into the sidecar (the
same derived path `attach --json` returns and `day` prints). The nine stored
fields are the whole sidecar; a read adds `stored_path` and invents nothing else.

## Link ledger — `~/.lucid/links/`

**Format:** newline-delimited JSON (JSONL). One event per line.

**Mutability:** **Append-only.** Every `link`, `unlink`, and `annotate` is a new
line; no line is ever rewritten or removed. The *current* associations are a
**fold** of the log, not a stored state — an unlink is an appended event, not a
deletion, so the full history of what pointed at what, and when, survives
forever. History is the feature.

The link ledger is the one place an association between a media attachment and
whatever it is *about* is recorded. It is deliberately a **separate** tree: the
media binary and its sidecar (§"Media attachments") stay immutable, and all of
the mutability lives here in the append-only log. Nothing about a media record —
its `sha256`, its `raw_entry_id`, its logical-day join — is touched when a link
is added, corrected, or removed.

### Layout

A **single** append-only log at `links/links.jsonl` — no sharding:

```
~/.lucid/links/
└── links.jsonl
```

One file, because every read this feature serves is **subject-oriented** ("what
media is about this person / injury / day?") or **media-oriented** ("what is
this photo linked to?"), never day-oriented — so a single file is a single pass
for both folds. Just as importantly, `subject.kind` and `subject.key` are stored
as **opaque values, never as path components**: making a kind a directory name
would force sanitization, case-folding, and traversal defense, and would break
the promise that a new kind is linkable without touching the ledger (see
"Resolver model" below).

### Schema

**Format:** JSON, one object per line.

```json
{"schema":"link.v1","id":"link_1","media_id":"2026-07-10-handwritten-notes.jpg","subject":{"kind":"person","key":"person_a-river"},"op":"link","at":"2026-07-12T09:14:07-04:00","source":"cli"}
```

| Field | Required | Meaning |
|-------|----------|---------|
| `schema` | yes | Record schema tag, `link.v1`. |
| `id` | yes | `link_<n>` — a monotonic per-file sequence, where `n` is the **maximum sequence already parsed from the file, plus one** (never a line count, so a malformed or truncated line never perturbs id assignment). |
| `media_id` | yes | The media sidecar `id` (§"Media attachments") — the stored filename `YYYY-MM-DD-<slug>.<ext>`, globally unique, which alone locates the binary. |
| `subject.kind` | yes | The kind of subject this media is about (`person`, `injury`, …). Stored **opaquely**; see the launch set below. |
| `subject.key` | yes | The subject's own native key, in that kind's grammar (a `person_` slug, a registry key, a `raw_…` / `obs_…` / `anchor_…` / `self_…` / `storm_…` id, or a `YYYY-MM-DD` day). Stored opaquely. |
| `op` | yes | `link`, `unlink`, or `annotate`. |
| `at` | yes | When the event was recorded — RFC3339 with the host's local offset, the same time rule every dated Lucid record follows. |
| `source` | yes | Provenance token (the capture surface — `cli`, or a harness token), normalized on write exactly as on the raw entry and media sidecar. |
| `note` | on `annotate` | Free-text annotation carried on the event. Present only on an `annotate` op. |

### The fold — current links are a read, not a state

Current associations are computed by folding the log, **last-write-wins per
`(media_id, kind, key)`**, ordered by `at` then by append order (so a
hand-edited or clock-skewed `at` degrades to insertion order rather than
reordering history):

* `link` → the pair is **live**.
* `unlink` → the pair is **not live**. Nothing is destroyed; the unlink is an
  appended event, and a later `link` of the same pair makes it live again.
* `annotate` → **liveness is unchanged**; the note is recorded. An annotation
  folds independently of link/unlink state and may be applied to a pair that is
  not currently linked.

Both directions read from the same fold: subject → media ("the media currently
about this subject") and media → subject ("the subjects this media is currently
about").

### Additive, retroactive, many-to-many

Linking has **no recency constraint**: any existing media may be linked to any
existing subject at any time — a years-old photo can be linked to a subject
today. The backfilled event carries its own `at` / `source` and never mutates
the media's `captured_at` or `logical_day`. One media may link to many subjects
and one subject may carry many media, and links may be added incrementally
forever; re-linking an already-live pair is an idempotent no-op, never an error
that blocks growth.

### Resolver model — the kind space is open

The ledger stores `kind` and `key` **opaquely and needs no schema change to add
a kind**. Whether a `kind:key` names an existing subject is decided by a
**per-kind resolver**, registered on the storage adapter; a new kind becomes
linkable the moment its resolver is registered, and the ledger writer never
learns the kind's name. The launch set is twelve kinds, each resolved through
its own native key helper:

| Kind | Key form | Resolves against |
|------|----------|------------------|
| `person` | `person_<slug>` | the people record (§"People references") |
| `injury` | registry key | the `registries/` injury record |
| `thread` | registry key | the `registries/` thread record |
| `era` | registry key | the `registries/` era record |
| `place` | registry key | the `registries/` place record |
| `raw` | `raw_YYYY_MM_DD_HH_MM` | the raw entry (§"Raw entries") |
| `day` | `YYYY-MM-DD` | a well-formed logical day, not in the future |
| `observation` | `obs_YYYY_MM_DD_<seq>` | the observation event |
| `anchor` | `anchor_YYYY_MM_DD_<slot>` | a written anchor id |
| `self` | `self_YYYY_MM_DD_<slot>` | a self-fact id |
| `storm` | `storm_YYYY_MM_DD_<slot>` | a storm **episode** id |
| `memory` | `obs_YYYY_MM_DD_<seq>` | an observation whose kind is `memory` (alias) |

The `anchor`, `self`, and `storm` id grammars are specified in
[`engine-module.md`](engine-module.md); a `storm` key is an **episode** id, and
both `anchor` and `storm` keys must be a **written** id — a synthetic
read-time-only identity (e.g. `legacy:<label>`) is never a valid link key.
`memory` is **not its own record family** — it is a resolver **alias** over a
`memory`-kind observation event, and refuses an observation id whose event kind
is not `memory`. `pet` (a future kind) becomes linkable the moment its resolver
is registered, with no change to this ledger. An unknown kind, or a key that
names no existing subject, is a **clear refusal that names the problem** — never
a silent write.

### Backup — primary testimony

`links/` is primary data that exists nowhere else and is **not** rebuildable
from anything, so it joins the backup set (`deploy.BackupManifest`,
[`local-runtime.md`](local-runtime.md) §Rebuildability). A restored Ledger
therefore yields links whose media binaries still exist.

## Secret reference catalog — `~/.lucid/secrets/`

**Format:** newline-delimited JSON (JSONL). One event per line in the single
`secrets/secrets.jsonl` log.

**Mutability:** **Append-only.** Registering a name, amending its note, or
removing it appends an event; no existing line is rewritten or deleted. The current catalog is a
**fold** of the log containing live entries only. A `remove` event is a
tombstone, and a later `register` event for the same name makes it live again
without erasing its history.

This family is a reference catalog, not a secret store. It records names and an
optional note only. No event or folded record has a value, ciphertext, token,
or other secret-material field, ever. Hush owns all secret material and its
lifecycle; Lucid builds no path to store or reveal it.

### Schema

```json
{"schema":"secretref.v1","id":"secretref_1","name":"FIXTURE_SECRET","op":"register","note":"synthetic reference","at":"2026-08-09T14:45:00-04:00","source":"cli"}
```

| Field | Required | Meaning |
|-------|----------|---------|
| `schema` | yes | Record schema tag, `secretref.v1`. |
| `id` | yes | `secretref_<n>` — a monotonic per-file sequence. |
| `name` | yes | A hush-compatible handle matching `^[A-Z_][A-Z0-9_]*$`, at most 64 characters. It is the only reference key; the catalog does not model vault scope separately. |
| `op` | yes | `register`, `note`, or `remove`. A `note` amends the note on a live name while keeping its creation time; a remove is a tombstone, never an in-place deletion. |
| `note` | no | Optional free text, stored verbatim, at most 256 characters. |
| `at` | yes | When the event was recorded — RFC3339 with the host's local offset. |
| `source` | yes | Provenance token for the capture surface, normalized on write. |

### The fold — current references are a read

The folded read shape is `{name, note?, created_at}`. `register` makes the name
live and supplies its note and creation time; a `note` event replaces the note
on a live name without touching its `created_at` (an empty note clears it, and a
`note` for a name that is not live is ignored); `remove` makes it absent from the
live view while preserving every event. Listing the catalog returns only live
records, sorted by name. Registering an already-live name is refused (amend its
note with `note`, not another `register`); registering it again after a
tombstone is allowed and creates a new live record.

The catalog is primary testimony that exists nowhere else, so it joins the
backup set (`deploy.BackupManifest`, [`local-runtime.md`](local-runtime.md)
§Rebuildability); a restored Ledger carries the live handles and their notes.

## Processed artifacts — `~/.lucid/processed/`

**Format:** JSON. One file per raw entry, named by the raw id.

**Mutability:** Rebuildable. The storage adapter may overwrite, but
each write must record the agent version that produced it.

### Schema

```json
{
  "id": "raw_2026_05_05_19_42",
  "entry_id": "raw_2026_05_05_19_42",
  "produced_at": "2026-05-05T19:42:14-04:00",
  "agent_version": "structuring-2026.05.0",
  "emotions": [
    {"name": "annoyed", "rationale": "user said 'annoyed' directly"},
    {"name": "embarrassed", "rationale": "user said 'a little embarrassed'"}
  ],
  "themes": [
    {"name": "voice-not-heard", "rationale": "tried to push back, dropped it"},
    {"name": "self-criticism", "rationale": "frustration aimed at self for folding"}
  ],
  "people": [
    {"display_name": "M.", "person_key": "person_a-river", "first_mention": false},
    {"display_name": "J.", "person_key": "person_b-pine", "first_mention": true}
  ],
  "notes": "Pattern of testing-then-folding may be worth flagging for Reflection.",
  "rejected_proposals": [],
  "unanswered_proposals": []
}
```

An artifact with a **held mention** — a name the People routine could not
assign to one person (§"Resolving a bare name") — carries it in a sibling
`held_people[]` array right after `people[]`. The array is omitted when empty,
so every artifact without a held mention is byte-identical to before:

```json
{
  "id": "raw_2026_11_18_09_00",
  "entry_id": "raw_2026_11_18_09_00",
  "produced_at": "2026-11-18T09:00:12-05:00",
  "agent_version": "structuring-2026.05.0",
  "emotions": [],
  "themes": [{"name": "catching-up", "rationale": "'had lunch with Sam'"}],
  "people": [],
  "held_people": [
    {"display_name": "Sam", "reason": "exact", "candidates": ["person_s-oak", "person_s-river"]}
  ],
  "notes": null,
  "rejected_proposals": [],
  "unanswered_proposals": []
}
```

### Field semantics

| Field | Required | Meaning |
|-------|----------|---------|
| `id` / `entry_id` | yes | Match the raw entry id. Two fields for legibility; values are equal. |
| `produced_at` | yes | When the artifact was written. |
| `agent_version` | yes | Stamps the prompt/version that produced this artifact. |
| `emotions[]` | yes | Short list, each with a one-line rationale. May be empty. |
| `themes[]` | yes | Short list of recurring or newly noticed themes. May be empty. |
| `people[]` | yes | Each entry pairs a `display_name` (as written) with a stable `person_key` (see below) and a `first_mention` flag. The on-disk artifact never has `person_key: null`; the Structuring agent emits `null` and the router runs `storage.update_person` (the deterministic People routine) before `write_processed`, which back-fills the slug per [`agent-contracts.md`](agent-contracts.md) §"How contracts compose". Held mentions are never in `people[]`: a mention the routine could not assign goes to `held_people[]` instead. |
| `held_people[]` | no | Mentions **held, not assigned** (error-states.md §P-11). Each entry is `{display_name, reason, candidates}`: the name as written; `reason` is `exact` (more than one active person holds the form exactly, or the only active holder is reachable only through `aka[]` while the slug path holds only dormant people) or `first_name` (only dormant people hold the form, and two or more active people have it as their first name); `candidates` is the person_keys it could mean, sorted by key. Omitted when empty. A held mention is **never counted for anyone** — no `entry_refs`, no mention count, no agent slice — until a `pin` settles it (§"Identity log"). Each held entry is matched by one `hold` event in the identity log. It counts as structure, so an artifact whose only finding is a held mention is valid. |
| `notes` | no | Optional free-text the agent wants to preserve. Not surfaced to the user. |
| `rejected_proposals[]` | yes | Appended to when Reflection's proposal is rejected. See "Insight provenance" below. |
| `unanswered_proposals[]` | yes | Appended to when Reflection's proposal goes unanswered. Each entry is `{shape_tag, proposed_at}` — an exact parallel to `rejected_proposals[]`, kept as a separate array because silence is not rejection (see [`agent-contracts.md`](agent-contracts.md) §2). |

### Empty / "no useful structure" case

When extraction fails or returns nothing useful, the artifact still
exists, with empty arrays and a `notes` value explaining why. This
keeps the loop honest:

```json
{
  "id": "raw_2026_05_06_07_15",
  "entry_id": "raw_2026_05_06_07_15",
  "produced_at": "2026-05-06T07:15:04-04:00",
  "agent_version": "structuring-2026.05.0",
  "emotions": [{"name": "calm", "rationale": "'felt fine'"}],
  "themes": [{"name": "rest", "rationale": "'read for an hour', 'quiet day'"}],
  "people": [],
  "notes": "Single short entry; not enough signal for a pattern proposal.",
  "rejected_proposals": [],
  "unanswered_proposals": []
}
```

## Validated insights — `~/.lucid/insights/`

**Format:** Markdown with YAML frontmatter.

**Mutability:** Mostly append-only. The body of an insight is set on
write; status updates (e.g. `last_confirmed_at`, `softened_at`,
`retired_at`) are appended in the frontmatter and in a small change
log section.

### Schema

```markdown
---
id: i_2026_05_05_a
created_at: 2026-05-05T19:43:50-04:00
status: accepted                      # accepted | retired
nuanced_from_proposal: true
provenance:
  raw_entry_ids: [raw_2026_05_05_19_42, raw_2026_05_03_21_10]
  processed_artifact_id: raw_2026_05_05_19_42
  reflection_prompt_version: reflection-2026.05.0
  framework: null                     # lens id + version once the frameworks layer ships; null = baseline voice
  user_response_kind: nuanced         # accepted | nuanced
  user_response_text: |
    Mostly yes. I'd say it's not always groups — it's more when
    M. is in the room.
status_history:
  - at: 2026-05-05T19:43:50-04:00
    kind: accepted
  - at: 2026-05-09T20:11:02-04:00
    kind: confirmed
last_confirmed_at: 2026-05-09T20:11:02-04:00
last_softened_at: null
retired_at: null
rule: "When I catch myself folding mid-sentence, finish the sentence."
rule_history:
  - at: 2026-05-05T19:44:20-04:00
    kind: stated
---

# Insight

When M. is in the room and a group decision is in motion, I tend to
test an idea once and back off if it isn't picked up immediately.

## Change log

- 2026-05-05: Accepted with the user's refinement above.
- 2026-05-09: Surfaced in `/reflect`; user confirmed it still fits.
```

### Field semantics

| Field | Required | Meaning |
|-------|----------|---------|
| `id` | yes | See the naming conventions table. |
| `created_at` | yes | When the insight was first written. |
| `status` | yes | `accepted` or `retired`. There is no `pending` — unanswered proposals never produce an insight. |
| `nuanced_from_proposal` | yes | `true` if the canonical statement is the user's refinement of Reflection's proposal. |
| `provenance.raw_entry_ids[]` | yes | Every raw entry the proposal referenced. |
| `provenance.processed_artifact_id` | yes | The processed artifact whose Reflection produced the proposal. |
| `provenance.reflection_prompt_version` | yes | Which Reflection prompt produced the proposal. |
| `provenance.framework` | yes (nullable) | Which interpretation lens framed the proposal (`<id> v<version>`, e.g. `stoicism v1`), or `null` for the baseline voice. Always `null` in the MVP — the field exists now so lens-framed insights are attributable the day the frameworks layer ships ([`../frameworks.md`](../frameworks.md) §5). |
| `provenance.user_response_kind` | yes | `accepted` or `nuanced`. |
| `provenance.user_response_text` | yes | Verbatim user response. |
| `status_history[]` | yes | Append-only log of state transitions. |
| `last_confirmed_at` | no | Updated when `/reflect` confirms the insight still fits. |
| `last_softened_at` | no | Updated when `/reflect` softens the insight. |
| `retired_at` | no | Set when the user retires the insight via `/reflect`. |
| `rule` | no | One line of user-stated intent, verbatim, attached at validation via the fixed rule prompt (asked once per insight, ever — skipping leaves `null` forever unless the user volunteers one later at recall). Testimony, not obligation: no streaks, no scores, no reminders (architecture §5). |
| `rule_history[]` | with `rule` | Append-only: `stated`, then `kept` / `lapsed` (both first-class, judgment-free) / `retired`, each stamped, from `/reflect` responses. Insight-to-action conversion and rule survival are computed from these at gate cadence only — never on a daily surface (P4). |

### Insight provenance and rejected proposals

A **rejected** proposal does not produce an insight. The processed
artifact records the rejection in its `rejected_proposals[]` array:

```json
{
  "rejected_proposals": [
    {
      "at": "2026-05-06T08:21:18-04:00",
      "reflection_prompt_version": "reflection-2026.05.0",
      "proposal_text": "One possible pattern: defaulting to defensiveness when family is the topic.",
      "user_response_text": "No — I'm not defensive in general. This one was different because I was tired.",
      "shape_tag": "family-defensiveness-default"
    }
  ]
}
```

The `shape_tag` is a short normalized label future Reflection runs can
check against to avoid re-proposing the same shape. It is intentionally
small so it can be regenerated from the proposal text alone.

## People references — `~/.lucid/people/`

**Format:** JSON. One file per person key.

**Mutability:** Mutable. Every write goes through `internal/storage`;
`~/.lucid/people/` is never hand-edited. The deterministic People routine
(`storage.update_person`) folds each new mention into a record, and is no
longer the *only* writer: the curation verbs — `person create`, `person
merge`, `person alias`, `person rename`, `person set`, and `person
off-limits` — also write here. All of them are deterministic and model-free;
none infers anything (see the user-authored carve-out below and §"Deliberate
creation"). The four identity verbs — `person dormant`, `person claim`,
`person release`, and `person move-ref` — **never** write here: who matters
now, who a bare name means, and where a single mention belongs live in the
separate append-only identity log (§"Identity log"), so a people record keeps
its exact shape and bytes.

### Schema

A **canonical** record (`redirect_to` absent):

```json
{
  "person_key": "person_a-river",
  "display_name": "M.",
  "aka": ["M", "M."],
  "first_seen_at": "2026-04-12T19:01:55-04:00",
  "last_seen_at": "2026-05-05T19:42:11-04:00",
  "entry_refs": [
    "raw_2026_04_12_19_01",
    "raw_2026_04_28_07_03",
    "raw_2026_05_03_21_10",
    "raw_2026_05_05_19_42"
  ],
  "notes": null
}
```

The three optional identity fields (`redirect_to`, `dob`, `relationship`)
are omitted when unset, so a record written before this feature — or a plain
mention-only record like the one above — is byte-identical on rewrite. A
record enriched with the user-authored fields carries them explicitly:

```json
{
  "person_key": "person_a-alex",
  "display_name": "Alexandra",
  "aka": ["Alex", "Alexandra", "Ali"],
  "first_seen_at": "2026-04-12T19:01:55-04:00",
  "last_seen_at": "2026-05-05T19:42:11-04:00",
  "entry_refs": ["raw_2026_04_12_19_01"],
  "dob": "1990-04-12",
  "relationship": "colleague",
  "notes": "met at the co-op"
}
```

A **redirect tombstone** is the same family with `redirect_to` set and every
other field frozen:

```json
{
  "person_key": "person_a-andy",
  "display_name": "Andy",
  "aka": ["Andy"],
  "first_seen_at": "2026-04-01T08:00:00-04:00",
  "last_seen_at": "2026-04-10T08:00:00-04:00",
  "entry_refs": ["raw_2026_04_01_08_00"],
  "redirect_to": "person_a-alex",
  "notes": null
}
```

### Field semantics

| Field | Required | Meaning |
|-------|----------|---------|
| `person_key` | yes | Stable, low-signal slug. The filename matches. |
| `display_name` | yes | Whatever the user actually wrote (or the latest version). On a tombstone it is frozen and still serves as the collision-oracle witness for its slug. |
| `aka[]` | yes | Other forms the same person has been written as, including every form absorbed by a merge or alias. Used for `/person` name matching and human readability — **never** for resolution, which goes through tombstones. Capture may also read it as a *discovery* pass that can only **hold** a mention, never assign one (§"Resolving a bare name"). |
| `first_seen_at` / `last_seen_at` | yes | Lifecycle window. |
| `entry_refs[]` | yes | Raw entry ids in which this person was mentioned, as capture recorded them. Reads that attribute a raw entry to a person fold in the identity log's pins and move-refs (§"Identity log"); the stored list itself is never rewritten by them. |
| `redirect_to` | no | Present only on a **redirect tombstone**: the `person_key` of the canonical record this key resolves to. Omitted on a canonical record. Single-hop by invariant — a tombstone never points at another tombstone. |
| `dob` | no | User-authored civil date of birth (`YYYY-MM-DD`), set with `person set --dob`. Never inferred. Omitted when unset. |
| `relationship` | no | User-authored relationship label ("colleague", "sister"), set with `person set --relationship`. Never inferred. Omitted when unset. |
| `notes` | no | Free-text, optional, off by default; set with `person set --note`. |

`dob`, `relationship`, and `notes` are the **user-authored durable fields** —
the one deliberate carve-out to the extractive-only boundary. They exist only
because a person typed them at an explicit `person set`; no agent ever infers
or writes them, so the no-inference invariant (agent-contracts.md §People)
stays intact. The MVP still records no *inferred* relationships, dynamics, or
affect per person; these are user statements, not derivations.

### Merge & redirect

A `person_key` is an *unsalted* hash of the normalized display name, so the
People routine mints a **separate** key for two spellings of one person that
normalize differently (e.g. "Andy" and "Alex"). The curation verbs repair such
a split without ever deleting a record — an append-and-redirect identity model
mirroring `anchor`/`self` (stable id, mutable address):

- **Merge** (`person merge <source> <target>`) folds the source into the
  target: the target's `aka[]` and `entry_refs[]` absorb the source's (and the
  source's `display_name`), the seen window widens, and the **source record is
  rewritten as a redirect tombstone** (`redirect_to: <target>`). Nothing is
  hard-deleted.
- **Resolution is through tombstones, never through `aka[]`.** A later bare
  mention of a merged-away form derives to the tombstone's slug, and
  `update_person` follows `redirect_to` to fold it into the canonical. `aka[]`
  is not scanned for resolution — an aka normalizes differently from the
  record's `display_name`, so scanning it would break the collision oracle.
- **Single hop, no cycles.** A merge flattens every tombstone already pointing
  at the source onto the target, so a chain is never created; a self-redirect
  and a cycle are structurally impossible. `lucid validate` enforces this (a
  new redirect check: missing target, chain, self, cycle).

People records remain **one mutable file per key**; the tombstone is a shape of
that same family, not a new record type.

### Deliberate creation — `person create`

Extraction stays the **default** way a person appears: the People routine mints
a record as a side effect of `lucid structure` folding a model-extracted mention
into `update_person`. Alongside it, a canonical record may also be minted **on
purpose** with `lucid person create <name>` — a deterministic, model-free write
(no LLM) for deliberately registering a known contact ahead of any mention
(import/backfill, setup seeding). It is a **bounded exception** to the
extractive-only boundary, not a move away from it; extraction remains primary.

The write reuses the same primitives as extraction, so it can never fork a
duplicate:

- **Key parity.** `create` derives the `person_key` with the *same* unsalted
  hash of the normalized display name that the People routine uses, then follows
  any `redirect_to` tombstone. A later bare mention of the same name in `lucid
  structure` therefore derives to the *same* key and **folds into** the record
  `create` wrote (widening the seen window and appending the `entry_refs` id via
  the ordinary `update_person` path) rather than forking a second record — and
  `person reconcile` finds nothing to flag.
- **Append-only + idempotent.** The only write is the new key's own file; no
  other record is read-modified. Creating a name whose derived key already names
  a live record (or resolves forward through a tombstone) is an idempotent no-op
  ack ("already recorded"), never a second record and never a rewrite of the
  existing record's fields — enriching an existing person stays `person set`'s
  job. **The one exception is a dormant holder (ADR-0016):** when every record
  on the name's slug path is dormant, `create` mints a fresh active record under
  the next free collision suffix (§"`person_key` derivation"). It never returns
  the dormant record and never routes to a person who only shares the first
  name. Restoring the old holder later leaves the form with two active holders —
  ambiguous until a claim or a dormant settles it (§"Resolving a bare name").
- **Record shape.** A deliberately-created, never-mentioned person is a
  well-formed canonical record with `entry_refs: []`, `first_seen_at =
  last_seen_at =` the creation date, and `aka: [display_name]`. There is no
  zero-time edge case: it round-trips through encode/decode, passes `lucid
  validate` (schema + redirect graph), and renders sanely under `lucid person
  <name>` ("Mentioned in 0 entries …"). The first real mention widens the
  seen-window through the ordinary fold.

`create` may also carry the same **user-authored durable-field** flags as
`person set` (`--dob`, `--relationship`, `--note`, plus their `--…-file`
siblings), minting and enriching a fresh record in one call; name-only creation
is valid. Those fields stay user-authored — never inferred — so the
no-inference invariant (agent-contracts.md §People) holds exactly as it does for
`person set`.

### Alias-aware person resolution

Extraction keys identity on the *exact* normalized `display_name`
(§"`person_key` derivation"), so a full name, a nickname, and a diminutive of one
person derive three different slugs and mint three separate records — "alias
shards". A canonical record may already carry those forms in `aka[]`, but `aka[]`
is **never scanned** for resolution (§"Merge & redirect"), so a bare later
mention of a known nickname still forks. Two additions close this gap without
weakening the collision oracle: a curated nickname map, and a capture-time
discovery pass that folds a recognized alias into the existing record through the
same tombstone mechanism a merge already uses. All name examples below are
synthetic.

#### The curated nickname↔canonical map

A new **embedded data asset**, `data/person_nicknames.txt`, ships the
bidirectional nickname/canonical relationships a pure prefix rule cannot know
("mike" is not a prefix of "michael"). It mirrors the wordlist
(§"`person_key` derivation"): a committed, reviewable, read-only text file
`//go:embed`-ed into the binary and parsed fresh on each read, so no caller
mutates shared state.

- **Format.** One cluster per line, comma-separated **normalized** forms
  (lowercase, punctuation/whitespace stripped — the same normalization the People
  routine applies), every form in a line mutually linked. Blank lines and
  surrounding whitespace are ignored. Example clusters: `michael,mike,mikey,mick`;
  `robert,bob,bobby,rob`; `elizabeth,liz,beth,eliza`.
- **Curation policy — unambiguous clusters only.** A nickname that maps to more
  than one canonical root (e.g. "alex" → Alexander *or* Alexandra) is
  **deliberately excluded**; a form absent from the map simply never links (a safe
  false-negative). The map grows by curation, never by inference — no model writes
  it.
- **Shared lookup rule.** Both consumers (capture-time routing and reconcile)
  reduce a raw `display_name`/`aka` to a single lookup form by normalizing its
  **first whitespace-delimited component** only. So "Michael Torres" → `michael`
  and a bare "Mike" → `mike`, letting the two link without ever inspecting the
  surname. A single-component name is unchanged after normalization. Titles
  ("Dr. …") and family-name-first forms therefore do not link — accepted, safe
  false-negatives, consistent with the conservative bias below (a missed link
  beats a wrong one).

#### Capture-time routing — a pre-mint discovery pass

Resolution itself is unchanged: `update_person` still derives the slug, follows
`redirect_to`, and **never scans `aka[]`** — the collision oracle stays sound.
Alias awareness is a **separate discovery pass** that runs *only* when a mention
would otherwise mint a brand-new record (its derived slug holds no live record):

1. Reduce the mention to its lookup form and gather that form's **direct** cluster
   neighbours from the map (no transitive expansion).
2. Scan live canonical records; a record is a **candidate** when its
   `display_name` or any `aka[]` form reduces (by the same first-component rule)
   to a neighbour of the mention's form. This read is exactly what reconcile and
   `/person` name-matching already do — it is *discovery*, not the resolution
   path, so the "aka is never scanned for resolution" invariant is untouched.
3. **Route only on exactly one live candidate.** Plant/reuse a redirect tombstone
   at the mention's derived slug pointing at that candidate (the same
   append-and-redirect shape `person merge` writes), then resolve through it so
   the mention folds into the canonical record and its form joins `aka[]`. The
   planted tombstone's frozen `display_name` remains the collision-oracle witness
   for its slug, so soundness is preserved by construction.
4. **Zero or ≥2 candidates → mint a new record** exactly as today, and let
   reconcile suggest the merge. This is the conservative bias: at capture it is
   safer to leave a possible duplicate separate than to fuse two distinct people.

The pass is deterministic and local-first — a pure function of the map and the
existing records, with **no LLM** — so a re-run of the same mention sequence
yields byte-identical records (the second pass sees the planted tombstone and
takes the ordinary resolve path). An alias/aka conflict never fails capture; it
falls back to minting. **Dormant records are never candidates** (§"Identity
log"): the pass routes only to an active person, and a name whose slug path
holds only dormant people takes the dormant-holder branch of §"Resolving a bare
name" instead of this pass.

#### Reconcile precision — a corroborating signal is always required

`person reconcile` previously paired short names on a bare edit-distance
(Levenshtein) proximity, which conflated unrelated given names ("Braden" vs
"Brandon", "Dana" vs "Dania"). That path is **removed**. A suggestion now fires
**only** on a corroborating signal:

- a **shared normalized form** between two records' names/akas,
- a **nickname-map link** between their lookup forms (so "Mike" and "Michael
  Torres" are still flagged, via the first-component rule), or
- an **explicit diminutive link** (the existing strict-prefix rule, e.g.
  "sam" ⊂ "sammy").

**Entry co-occurrence is explicitly not a signal** — spouses and coworkers
co-occur constantly and would reintroduce false positives. The result is
near-zero false positives on unrelated short names, while real duplicates
(full-name/aka overlap, nickname-map hit, diminutive link) are still caught.

`person reconcile` stays a **read-only suggestion surface**: it changes nothing
and is byte-stable across runs. Nothing is auto-merged — merges remain
user-driven through `lucid person merge`.

`person reconcile` also lists **held mentions**, **first-name overlaps**, and
**dormant look-alikes**, each with its one-command fix (§"Status, claims and
move-ref"; the exact lines are in the command reference under `person
reconcile`). Dormant people join merge suggestions only under `--all`.

### Identity log — `~/.lucid/identity/`

**Format:** newline-delimited JSON (JSONL), one event per line, in a single file,
`identity/identity.jsonl`:

```
~/.lucid/identity/
└── identity.jsonl
```

**Mutability:** **Append-only.** Every curation write and every capture-time
hold or first-name pin is a new line; no line is ever rewritten or removed, and
a correction is another event. The people records say *who exists*; the identity
log says **who matters now** (a person's status), **who a bare name means**
(name claims), and **where a single mention belongs** when capture could not
decide or decided wrong (holds, pins, and move-refs). It is read only through
`internal/storage` and folded on read; nothing in it ever rewrites `people/` or
`processed/`. The design record is
[ADR-0016](../adr/0016-person-status-and-name-claims.md).

**A Ledger without the file reads as everyone active**, with no claims, holds,
pins, or move-refs, so every surface renders exactly as it did before the log
existed. Reads never create the file; only the first write that needs it does
(a `person dormant`, `claim`, `release`, or `move-ref`, or a capture that holds a
mention or routes it by first name).

#### Schema

One event per kind, with synthetic keys (`person_s-oak` is an old "Sam",
`person_s-river` is "Sam Rivera"):

```json
{"schema":"identity.v1","id":"identity_2026_11_17_a","kind":"status","at":"2026-11-17T09:14:07-05:00","source":"cli","person_key":"person_s-oak","status":"dormant","reason":"an old contact from one passing mention"}
{"schema":"identity.v1","id":"identity_2026_11_17_b","kind":"claim","at":"2026-11-17T09:15:30-05:00","source":"cli","form":"Sam","person_key":"person_s-river"}
{"schema":"identity.v1","id":"identity_2026_11_17_c","kind":"release","at":"2026-11-17T09:20:02-05:00","source":"cli","form":"Sam","person_key":"person_s-river"}
{"schema":"identity.v1","id":"identity_2026_11_18_a","kind":"hold","at":"2026-11-18T09:00:12-05:00","source":"structure","raw_id":"raw_2026_11_18_09_00","form":"Sam","reason":"exact","candidates":["person_s-oak","person_s-river"]}
{"schema":"identity.v1","id":"identity_2026_11_18_b","kind":"pin","at":"2026-11-18T10:02:45-05:00","source":"cli","raw_id":"raw_2026_11_18_09_00","form":"Sam","person_key":"person_s-river","cause":"claim"}
{"schema":"identity.v1","id":"identity_2026_11_19_a","kind":"move_ref","at":"2026-11-19T08:30:00-05:00","source":"cli","raw_id":"raw_2026_11_18_21_40","from":"person_s-oak","to":"person_s-river"}
```

The table lists the fields in their fixed JSON order; every field after `source`
is present only on the kinds named, and an optional field is left out when unset.

| Field | Kinds | Meaning |
|-------|-------|---------|
| `schema` | all | Record schema tag, `identity.v1`. |
| `id` | all | `identity_YYYY_MM_DD_<slot>` — the local date the event is recorded plus the first unused per-day slot in the file (`a`, `b`, … `z`, `aa`, the anchor-event `SlotLabel` grammar), never the line count. A damaged line whose id can still be read keeps its slot: the id is salvaged, never reissued. The id is the write's **receipt**. |
| `kind` | all | `status`, `claim`, `release`, `hold`, `pin`, or `move_ref`. |
| `at` | all | When the event was recorded — RFC3339 with the host's local offset. |
| `source` | all | `cli` (a curation verb), `structure` (capture: a hold or a first-name pin), or `merge` (`person merge` keeping the log valid). |
| `raw_id` | `hold`, `pin`, `move_ref` | The raw entry the mention is in. |
| `form` | `claim`, `release`, `hold`, `pin` | The name as written — as typed for a claim, as the mention was written for a hold or pin. Forms compare by their **normalized** form (lowercase, punctuation and whitespace stripped — the `person_key` normalization), so "Sam" and "sam." are one form. |
| `person_key` | `status`, `claim`, `release`, `pin` | `status`: the record whose status changes. `claim` / `release`: the claimant. `pin`: the person the mention is pinned to. |
| `status` | `status` | `active` or `dormant`. |
| `reason` | `status` (optional), `hold` | On `status`: the one-line `--reason-file` text, shown on the person view. On `hold`: `exact` or `first_name` (the `held_people[]` reason, §"Processed artifacts"). |
| `cause` | `pin` | What settled the mention: `first_name` (capture routed it by first name), `claim`, `release`, `dormant`, `restore` (a curation write re-resolved a held mention), or `move_ref` (a `move-ref` without `--from`). |
| `force` | `claim` (optional) | `true` when `--force` overrode an active holder. |
| `displaced` | `claim` (optional) | The person_keys a forced claim overrode, sorted. |
| `from` / `to` | `move_ref` | The person the mention moves off, and the person it moves onto. |
| `candidates` | `hold` | The person_keys the held mention could mean, sorted by key. Surfaces that show them list active people first, then dormant people labeled. |

#### The fold — current identity facts are a read

Events fold in `(at, id)` order:

- **Status** is keyed on the **exact** `person_key` it was written for. The
  latest `status` event wins, and no event means **active**. Status is never
  read through a redirect; `person merge` clears a dormant source instead (see
  §"Status, claims and move-ref").
- **Claims** canonicalize through redirects: a claim on a key that was later
  merged away belongs to the canonical record. A normalized form has **at most
  one claimant**: a `claim` makes its person the claimant, and that person's
  `release` ends it. A `claim` on a form another person still claims is a
  **duplicate** and is **inert** — it never takes effect, even after the
  standing claim is released — and `lucid validate` reports it. The CLI never
  writes one: `claim` first appends a `release` for any standing claimant it
  replaces.
- **A dormant claimant is inert.** The claim stays recorded, resolution skips it
  while its claimant is dormant, and it takes effect again on `--restore`.
- **Holds** are pending until settled: a `hold` for `(raw_id, form)` stays
  pending until a later `pin` for the same raw entry and normalized form. The
  first `pin` for a `(raw_id, form)` settles it; a later one is ignored.
- **Pins and move-refs** canonicalize their person_keys through redirects.
  Move-refs apply in order per raw entry: each moves the raw's mention from
  `from` onto `to`, and a reverse move-ref undoes one.

**Attribution on read.** Capture keeps writing `entry_refs` exactly as it always
has; corrections live only in the log and are **folded on read**. A raw entry's
mentions on read are the canonical keys of its processed `people[]`, plus each
pinned `held_people[]` entry's person, with the raw's move-refs applied in
order, deduplicated. A person's references on read are their stored
`entry_refs`, re-derived from that fold for every raw entry a pin or move-ref
touches. Every read that attributes a raw entry to a person uses this one fold,
through `internal/storage`: the `/person` mention count, entry list, insight join
and dominance line, the `/reflect gate` dominance panel, the agent-bound
Reflection slice, and reconcile's mention counts. The seen window
(`first_seen_at` / `last_seen_at`) is the record's own and is not re-derived. The
agent-bound slice checks off-limits against both the stored and the folded key
and redacts a mention when either is off-limits — it fails closed.

**Backup.** Like `people/`, the identity log sits outside the ADR-0002 backup set
(`deploy.BackupManifest`, [`local-runtime.md`](local-runtime.md)
§Rebuildability), unchanged here. Losing it returns everyone to active with no
claims, holds, pins, or move-refs; the people records and processed artifacts
stay valid on their own.

#### Status, claims and move-ref

All four identity verbs are curation writes on the strict tier, like `merge`
and `rename` ([`error-states.md`](error-states.md) §"Person (write verbs)"):
every rejection is decided before any write, every write returns its
`identity_…` receipt, and every no-op is an ack with no receipt.

**Dormant — who matters now.** `lucid person dormant <subject>` appends a
`status: dormant` event (with the optional one-line `--reason-file` text);
`--restore` appends `status: active`. Nothing in `people/`, `contacts/`, or
`processed/` changes, so a dormant person keeps every mention, `entry_refs` id,
contact event, and user-authored field, and `--restore` returns them exactly as
they were. Dormant is **orthogonal to off-limits**: a person can be both, and
each flag toggles on its own. Dormant changes three things:

- **Resolution.** A dormant person never wins a bare name against an active one
  (§"Resolving a bare name"). An explicit subject that matches only a dormant
  person still resolves, labeled dormant.
- **Lookups and candidate lists.** Dormant people rank last and carry a
  `dormant` label. Their `lucid person` view adds `Dormant since YYYY-MM-DD.`
  (or `Dormant since YYYY-MM-DD — <reason>`) after its first line, and a view of
  an active person names any dormant person who shares the queried form.
- **Default listings.** `contact due` (its rows and birthdays), the Monday
  who's-due post, and `person reconcile` merge suggestions leave dormant people
  out. `contact due --all` and `person reconcile --all` bring them back,
  labeled; the Monday post has no flag.

Dormant does **not** change agent slices, insights, the dominance line,
off-limits, the link ledger, or any record's bytes.

**Claims — who a bare name means.** `lucid person claim <subject> <form>` makes
a bare `<form>` resolve to that person for every mention resolved **after** the
claim is written; `lucid person release <subject> <form>` ends it. A claim never
touches `aka[]` and never rewrites a past mention or an existing `entry_refs`
id. It conflicts only with a **different active** person who holds the form —
the slug-path holder, an exact `display_name`/`aka` holder, or the current
claimant — and that conflict is refused (§P-10) unless `--force` is passed. A
forced claim releases any displaced claimant first, and its receipt names
everyone it overrode; they stay active and reachable by key or full name. A
dormant holder, a dormant claimant, and a person who only shares the first name
never block a claim. When someone else claims a form whose claimant is dormant,
the dormant claimant's claim is released first and the receipt says so.

**Held mentions and pins.** Capture **holds** a mention it cannot assign to one
person (§"Resolving a bare name"): the processed artifact gets a
`held_people[]` entry and the log gets one `hold` event, once per
`(raw_id, form)`, and the mention counts for no one. A `claim`, `release`,
`dormant`, or `restore` write then re-resolves the pending held mentions of each
affected form under **capture rules that never mint**, and pins each one that
now resolves to exactly one existing person (a `pin` whose `cause` is the verb).
A held mention that would mint stays held, and so does the aka-only case below
even where a lookup would resolve it. The receipt lists every pinned `raw_id`
with its person, plus how many held mentions of those forms are still held. The
affected forms are the claimed or released form for `claim` / `release`, and for
`dormant` / `restore` the person's normalized display and `aka` forms, their
first name, and the forms of pending holds that list them as a candidate. A
curation write never mints a person, and a pinned mention moves again only
through `move-ref`.

**move-ref — one misfiled mention.** `lucid person move-ref <raw_id> --from
<subject> --to <subject>` appends one `move_ref` event that moves that raw
entry's mention off `--from` and onto `--to` on read. It never changes `aka[]`
or any form. `--to` must already be a canonical person (`person create` first).
Leaving out `--from` pins the raw's one pending held mention to `--to` (a `pin`
with `cause: move_ref`). The undo is a reverse move-ref.

**Merge keeps the log valid.** `person merge` leaves the target's status as it
is. A dormant source gets a clearing `status: active` event with `source:
merge`, so no status sits on a tombstone. Each claim of the source re-points to
the target (a `release` plus a `claim`, both `source: merge`), or — when another
active person holds the form exactly — is released and reported. Pins and
move-refs canonicalize through the new redirect on read. A merge with no
identity facts acks exactly as before.

**Stickiness — a recorded resolution stays put.** On a `lucid structure
<raw_id> --force` re-run, each mention is matched by normalized form to the
raw's prior processed artifact: a prior `people[]` entry keeps its person
(canonicalized through redirects), a prior `held_people[]` entry stays held
with no second `hold` event, and a `pin` for that `(raw_id, form)` outranks
both. A later claim or status write therefore never moves an already-recorded
mention; only a `move-ref` or a `pin` does.

#### Resolving a bare name

One deterministic, model-free resolver in `internal/storage` answers "who does
this name mean?" for every surface, in two modes that share every decision step.
The terms:

- **Exact holders** of a form: the live canonical records whose `display_name`
  or an `aka` equals it case-insensitively — the `/person` matching rule. This
  is a **discovery** read.
- **The slug path** of a form: its derived slug, that slug's redirect, and each
  `-2`, `-3`, … slot whose **own** record normalizes to the form (the same-name
  suffix chain of §"`person_key` derivation"), walked until the first free slot.
  `aka[]` is never scanned on the slug-resolution path: each slot is read from
  its own record, so the collision oracle — a slug's own record is its witness —
  is untouched.
- **First name**: the shared lookup form of a person's `display_name` — its
  normalized first whitespace-delimited component (§"Shared lookup rule").
- **Single-word form**: a form with exactly one whitespace-delimited field.

**Lookup — who the name means now.** Used by `lucid person <name>`, the
`contact` subject, gratitude `--person` / `thank`, and memory linking. It never
mints.

1. An exact `person_key` wins; a tombstone key resolves forward.
2. The form's active claimant wins.
3. If exactly one exact holder is active, they win. Two or more active exact
   holders make the name **ambiguous** (§P-2: the active holders, then the
   dormant ones, labeled).
4. When every exact holder is dormant: for a single-word form, the one active
   person with that first name wins, and two or more make it ambiguous. With no
   such person, or for a multi-word form, a single dormant exact holder resolves,
   labeled dormant, and two or more make it ambiguous.
5. With no exact holder and no claimant there is no match (§P-1).

**Capture — where a new mention goes.** Used by `update_person` during
Structuring.

1. A `pin` for this `(raw_id, form)` wins.
2. Otherwise the raw's prior processed entry for the form wins (stickiness).
3. Otherwise the form's active claimant wins: the mention's `entry_refs` id is
   appended and the seen window widens, but the form never joins `aka[]`.
4. Otherwise let S be the active people on the slug path and X the active exact
   holders found **only** through discovery:
   - S and X together hold two or more people → **hold** (`exact`). This
     includes a form two records share through `aka[]`.
   - S holds one person and X is empty → the ordinary fold, exactly as before
     (the form joins `aka[]`).
   - S is empty, X holds one person, and the slug path holds a dormant person →
     **hold** (`exact`): the discovery read can only hold a mention, never
     assign one. A lookup of the same name still resolves to that active
     person.
5. When every slug-path holder is dormant (and X is empty): a single-word form
   with exactly one active first-name match routes there (the `entry_refs` id is
   appended and a `pin` with `cause: first_name` is recorded; no tombstone is
   planted and `aka[]` is untouched); two or more active first-name matches
   **hold** it (`first_name`); with none, or for any multi-word form, a fresh
   active record is minted under **the next free collision suffix** (§"`person_key`
   derivation").
6. With no slug-path holder at all — even when one active person holds the form
   only through `aka[]` — the existing mint branch runs unchanged,
   including the nickname-map discovery pass (§"Capture-time routing"), with
   dormant records excluded from its candidates.

`person create` follows capture's slug path without the claim and first-name
steps: an active same-name holder is the idempotent "already recorded" no-op,
and when every holder is dormant it mints under the next free collision suffix
(§"Deliberate creation"). `DerivePersonKey` and every existing key are
unchanged.

**A shared first name alone never holds a mention.** With "Sam" and "Sam Rivera"
both active and no claim, a bare "Sam" still goes to "Sam" in both modes;
`person reconcile` points out the overlap and offers `claim` / `dormant`.

**Record targeting — the curation verbs.** `dormant` / `--restore`, `claim` /
`release`, `move-ref`, `merge`, `rename`, `alias`, `set`, and `off-limits` name
a *record*, not a meaning. Each resolves its subject key-first, then by exact
`display_name` / `aka` match across active and dormant records. When that match
and the lookup above disagree, or two or more records match, the verb refuses
with §P-5 and lists the candidates (active first, dormant labeled) — a write
never guesses. `person dormant <subject> --restore` considers only dormant
records, so it reaches an old "Sam" even after a bare "Sam" means someone else.
A subject that is no one's exact form but is claimed resolves to its claimant.
`link` / `attach --to person:` stay key-only.

## Sessions and channel memory — `~/.lucid/sessions/`

**Format:** JSON for sessions, Markdown for the per-channel memory file.

### Session record

```json
{
  "id": "session_2026_05_05_19_42",
  "started_at": "2026-05-05T19:42:00-04:00",
  "ended_at": "2026-05-05T19:48:30-04:00",
  "harness": "openclaw",
  "channel_id": "channel_lucid",
  "thread_id": "thread_2026_05_05_19_42",
  "agent": "agent-x",
  "model": "model-y",
  "command": "/checkin",
  "raw_entry_ids": ["raw_2026_05_05_19_42"],
  "processed_artifact_ids": ["raw_2026_05_05_19_42"],
  "insight_ids": ["i_2026_05_05_a"],
  "rejected_proposal_count": 0,
  "agent_versions": {
    "intake": "intake-2026.05.0",
    "structuring": "structuring-2026.05.0",
    "reflection": "reflection-2026.05.0",
    "safety_consent": "safety-2026.05.0"
  }
}
```

The `agent` and `model` fields are **optional** and additive: they name
the assistant/agent and model that relayed the capture, when a harness
supplies them, and are **absent for a plain terminal capture** (omitted
entirely, not written empty). Together with `harness`, `channel_id`, and
`thread_id` they form the record's provenance cluster — the queryable
answer to "this capture came in through `<agent>` on `<model>` in
`<channel_id>`", populated from real context where a harness supplies it
rather than always `cli`. No bare `schema_version` is added to the record;
readers tolerate missing fields, so a session written before these fields
existed parses unchanged.

Session records are the audit trail. Reading the most recent N
sessions gives Reflection its `recent_window` slice without having to
walk the whole `processed/` tree.

### Channel memory file

`~/.lucid/sessions/channel_lucid.md` is the small, agent-readable
pointer file described in [`local-runtime.md`](local-runtime.md). It
is **not** a transcript and **not** a profile.

```markdown
---
channel_id: channel_lucid
purpose: "Default home for /log, /checkin, /reflect."
voice_cue: "See product-principles.md §6 — trusted advisor, hypothesis language."
home: "~/.lucid/"
---

# Channel: #lucid

Recent sessions (most recent first):

- session_2026_05_06_07_15 — /log
- session_2026_05_05_19_42 — /checkin → insight i_2026_05_05_a (nuanced)
- session_2026_05_03_21_10 — /checkin → no pattern yet

The full session log lives under `~/.lucid/sessions/`.
```

The recent-sessions list is regenerated on each session close. It is
deliberately short — long enough to anchor the harness, short enough
that Reflection still pulls from `processed/` for real signal.

## Weekly reflections — `~/.lucid/reflections/`

**Format:** Markdown with YAML frontmatter. One file per ISO week.

**Mutability:** Append-only within a single week. New entries can be
added to the change log; the body summary is set once on first
`/reflect` of the week.

### Schema

```markdown
---
id: reflection_2026_w18
iso_week: 2026-W18
window_start: 2026-05-04T00:00:00-04:00
window_end: 2026-05-10T23:59:59-04:00
created_at: 2026-05-09T20:10:14-04:00
agent_version: reflection-2026.05.0
insights_surfaced:
  - id: i_2026_05_05_a
    response_kind: confirmed       # confirmed | softened | retired | unanswered
new_insight_ids: []
notes: null
---

# Weekly recall — week 18, 2026

This week I surfaced one validated insight from earlier in the week.
You confirmed it still fits.

## Change log

- 2026-05-09: Surfaced i_2026_05_05_a — confirmed.
```

`/reflect` only **reads** insights; it does not propose new ones. Any
new insights in a given week come from per-session Reflection on fresh
entries. `new_insight_ids` is therefore expected to be empty for most
weekly records.

## How the data model supports the steel thread

Each stage in [`steel-thread.md`](steel-thread.md) maps to a small
number of files:

| Stage | Reads | Writes |
|-------|-------|--------|
| Capture (`/log`) | — | `raw/<id>.md`, `sessions/<sid>.json` |
| Capture (`/checkin`) | — | `raw/<id>.md` (with `intake_questions`), `sessions/<sid>.json` |
| Structure | `raw/<id>.md` | `processed/<id>.json`, `people/<key>.json` |
| Reflection (propose) | `processed/<id>.json` + last N processed | (only writes on user response) |
| Validation — accepted/nuanced | `processed/<id>.json` | `insights/<iid>.md` |
| Validation — rejected | — | append `rejected_proposals[]` to `processed/<id>.json` |
| Validation — unanswered | — | append `unanswered_proposals[]` to `processed/<id>.json` |
| Validation — rule stated | — | set `rule` + append `rule_history[]` on `insights/<iid>.md` |
| Recall (`/reflect`) | `insights/*.md` filtered by week | `reflections/<rid>.md` (append), `rule_history[]` appends on response |
| Gate recall (`/reflect gate`) | `insights/*.md` (all accepted, cap 50) + `processed/*.json` people counts (deterministic, router-side) | `reflections/<rid>.md` (append), `rule_history[]` appends |
| Person view (`/person <name>`) | `people/<key>.json` + `processed/*.json` + `insights/*.md` (deterministic join, no LLM) | — (read-only) |

No SQL. No graph queries. Everything is a small named read or write
against the storage adapter.

## SQLite migration path

The MVP layout is a deliberate, lossless subset of the SQLite schema
in [`technical-spec.md`](../technical-spec.md). When SQLite is
introduced, the storage adapter's named ops stay the same; their
implementation moves from filesystem reads/writes to SQL.

The mapping below is the contract.

| File path | SQLite table(s) | Notes |
|-----------|-----------------|-------|
| `raw/**/*.md` | `entries` (immutable). One row per file. Frontmatter fields → columns. Body → `entries.body`. | `entries.recorded_at`, `entries.occurred_at`, `entries.occurred_at_end`, `entries.temporal_precision` map directly. |
| `processed/<id>.json` `emotions[]` | `emotions` | One row per emotion, joined to `entries` via `entry_id`. |
| `processed/<id>.json` `themes[]` | `themes` | One row per theme, joined to `entries` via `entry_id`. |
| `processed/<id>.json` `people[]` | `entities` + `person_entries` | `entities` for the canonical person; `person_entries` for the join. |
| `processed/<id>.json` `rejected_proposals[]` and `unanswered_proposals[]` | `reprocessing_queue` (with a "rejected proposal" status) **and** a small per-artifact log table that survives migration. | Rejection rationale and unanswered-shape entries stay addressable so Reflection can avoid re-proposing the same shape; the two arrays remain distinct because silence is not rejection. |
| `insights/<iid>.md` | `insights` + `memories` | `memories` carries the four dimensions from `technical-spec.md` (salience, type, confidence, activation). MVP-migrated rows default to `confidence='validated'`, `activation='active'`, `salience='unscored'`, `type='insight'` until the adaptive-evolution loop lands and starts assigning real salience. `rule` and `rule_history[]` migrate as a column plus a small history table, preserving the kept/lapsed record. |
| `people/<key>.json` | `people` (+ `relationships` once relational profile lands) | `aka[]` becomes a related table or JSON column. |
| `sessions/<sid>.json` | `sessions` | Direct map — the audit trail for capture and the source of Reflection's `recent_window` ([`../technical-spec.md`](../technical-spec.md) §"Database Schema"). |
| `sessions/channel_*.md` | A small `channels` table or kept as a file even after migration. | Channel memory is small enough that staying as a file post-migration is fine. |
| `reflections/*.md` | `reflections` | Direct map. |

Migration order (when it happens):

1. **Stand up SQLite alongside the file tree.** Both are written; the
   file tree remains canonical.
2. **Backfill from files.** A one-shot script ingests every existing
   `raw/`, `processed/`, `insights/`, `people/`, `sessions/`, and
   `reflections/` record into the corresponding tables.
3. **Switch reads.** Storage adapter named ops start reading from
   SQLite for performance-sensitive ops; writes still mirror to files
   for auditability.
4. **Promote SQLite to canonical.** Once equivalence is verified,
   files become an export format (the user can always
   `lucid export` and get the same Markdown/JSON layout back).

The file tree never goes away — it remains the export format and the
backup format. This keeps
[`product-principles.md`](product-principles.md) §3 (local-first) and
§9 (synthetic examples) intact across the transition.

## What the data model intentionally is not

* **Not a memory graph.** No edge tables, no traversal, no salience
  scores. Memory graph is an extension point in
  [`architecture.md`](architecture.md), not an MVP requirement.
* **Not a profile store.** There is no `profile.json` summarizing the
  user. Validated insights are the closest the MVP gets to a profile,
  and they are individual files, not a single document.
* **Not a goals or progress tracker.** No `goals/`, `progress/`, or
  framework-state directories. Coach surface is deferred per
  [`product-principles.md`](product-principles.md) §1. Insight rules
  are not goals: recorded testimony revisited at gate cadence, never
  tracked daily, never celebrated, never reminded — a rule that
  deserves consequences becomes an Engine commitment through a Gate.
* **Not a backup spec.** The user is responsible for backing up
  `~/.lucid/` (especially `~/.lucid/raw/`). The docs name this as a
  responsibility; the MVP does not implement automated backup.
* **Not synced.** Nothing under `~/.lucid/` is mirrored to a cloud
  service in the MVP. Shared profiles (per
  [`vision.md`](../vision.md)) remain a future possibility behind
  explicit per-relationship export, not a sync.

The next docs in the set turn this storage layout into agent contracts
([`agent-contracts.md`](agent-contracts.md)) and a build sequence
([`claude-code-workflow.md`](claude-code-workflow.md)).
