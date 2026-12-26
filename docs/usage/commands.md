# Command reference

Every way to drive Lucid, in one place. Two surfaces:

- [**CLI commands**](#cli-commands) — the `lucid` binary's verbs, run in a
  terminal. Deterministic and agent-free unless noted.
- [**Chat/harness slash commands**](#chatharness-slash-commands) — extra verbs
  available only through a chat harness with the Lucid skill installed.

See [`install.md`](install.md) to get the binary and [`getting-started.md`](getting-started.md)
for the daily flow.

Prefer to talk instead of type? [`natural-language.md`](natural-language.md)
describes the voice-first surface that maps plain language onto these commands —
this reference stays the precise baseline.

## Global conventions

- **`--json`** is a persistent flag on every command: *"Emit machine-readable
  JSON output."* Read verbs emit their structured shape, and the **write verbs
  emit a receipt**. The write verbs `log`, `closeout` (plus its `amend` /
  `backfill` sub-forms), `obs` (plus `obs void`), `reframe add`, `focus add`,
  `focus retire`, `rep add`, and `rep retire` emit a bare snake_case object on stdout carrying
  two string fields: `receipt_id` (the write's id) and `logical_date` (the day it belongs to, in
  `YYYY-MM-DD` form). For `closeout skip` and an idempotent `closeout` — which
  write no new raw entry — `receipt_id` carries the returned day-record id, so
  it is always populated. `mode` is the one exception: it produces no receipt,
  so it emits the minimal, string-valued shape `{"mode": "<green|yellow|red>"}`
  (no `receipt_id`, no `logical_date`). The verbs that already emitted JSON
  (`memory`, `attach`, `injury` / `thread` / `era` / `pet`, `gratitude`,
  `retro park`) keep their own existing keys unchanged. `wheel add`, which
  records a calendar month rather than a logical day, emits its own
  `{receipt_id, entry_id, month, amended, scores}` receipt
  ([`wheel`](#wheel)). The anchor event verbs (`anchor kind`, `slip`, `use`,
  `miss`, `void`) extend the receipt to `{receipt_id, logical_date, label,
  event}` — plus `compat` when a definition record was appended alongside —
  where `receipt_id` is the event id ([`anchor`](#anchor)). The contact write
  verbs (`contact`, `contact every`, `pause`, `resume`, `retire`, `snooze`,
  `void`) extend it the same way to `{receipt_id, logical_date, person_key,
  event}`, where `receipt_id` is the `contact_…` event id
  ([`contact`](#contact)). In every case stdout carries JSON only — diagnostics
  stay on stderr — so a `--json` stream is always parseable.
- **Exit codes** (stable, so scripts and supervised ops can branch on them):

  | Code | Meaning |
  |------|---------|
  | `0` | success |
  | `1` | runtime error, a breached gate (`validate` found errors, `mode` was rejected), or a deferred choice (`gratitude add` in the ambiguous band wrote nothing and returned a suggestion, or its question was canceled) |
  | `2` | usage error — an unknown command or flag, a missing or extra argument, a missing required flag, conflicting flags, or a flag value the command rejects (see Usage errors) |

- **Usage errors** print on stderr — never stdout, even under `--json` — as one
  line naming the command, followed by a pointer to its help:
  `<command path>: <reason>` followed by `Run '<command path> --help' for usage.`
  The error is printed exactly once.

  ```
  lucid status: unknown flag: --bogus
  Run 'lucid status --help' for usage.
  ```

  The path is the command's canonical name, so an alias reports under the name
  it stands for: `lucid upgrade --bogus` reports as `lucid update`. A top-level
  error reads `lucid: <reason>` with `Run 'lucid --help' for usage.`, and an
  unknown command adds cobra's "Did you mean this?" suggestions when there are
  any. Every usage error exits `2` — including a flag value a command rejects
  itself, such as `stats --last 0`, `reflect week --since nope`, or
  `structure --until` without `--since`.

- **Ledger location** is `~/.lucid/`, overridable with the `LUCID_HOME`
  environment variable (see [Environment variables](#environment-variables)).
- **Provenance over magic:** stateful commands acknowledge only *after* the
  write lands, and say what was written.

### Backdating with --day

Every verb that stamps a logical day reads **one** date grammar, so a token that
works on `lucid log` works identically on `lucid workout log`, `lucid mode`, and
the registry's `--start` / `--end` / `--onset`. The commands carrying the `--day`
flag are [`log`](#log), [`attach`](#attach), [`memory`](#memory), [`obs`](#obs),
[`reframe add`](#reframe), [`focus add`](#focus), [`rep add`](#rep),
[`contact`](#contact) (the bare capture form),
[`gratitude add`](#gratitude), [`gratitude thank`](#gratitude), [`workout log`](#workout),
[`workout amend`](#workout), [`mode`](#mode),
[`storm`](#storm), [`closeout`](#closeout), and the anchor event verbs
[`anchor slip`](#anchor-slip), [`anchor use`](#anchor-use), and
[`anchor miss`](#anchor-miss); [`anchor confirm`](#anchor-confirm) reads the
same grammar through its `--through` and `--from` flags.

**The grammar.** A leading `@` is optional on every form.

| Form | Resolves to | Precision |
|------|-------------|-----------|
| `@yesterday` · `yesterday` | The logical day before the current one | `approximate` |
| `@YYYY-MM-DD` · `YYYY-MM-DD` | That civil day, taken literally | `approximate` |
| `YYYY-MM-DDTHH:MM[:SS]` | That exact instant | `exact` |
| `HH:MM` | Today at that time | `exact` |
| `HH:MM-HH:MM` | A span that starts today at the first time and ends at the second — also sets `occurred_at_end`. If the end reads earlier on the clock than the start, it wrapped past midnight, so the end rolls to the next day (`22:00-02:00` is a four-hour span, not a negative one) | `range` |
| `<day> <time>` — e.g. `--day "@yesterday 19:30"` | That day at that time | `exact` |
| `YYYY-MM` | The first day of that month | `approximate` |
| `YYYY` | January 1st of that year | `approximate` |

**Two tiers, one rule each.**

- **Strict — a date you typed on purpose.** `--day`, the registry's `--start`,
  `--end`, and `--onset`, `anchor add`'s positional date, `anchor confirm`'s
  `--through` and `--from`, and [`self set`](#self)'s `--since`. A token the grammar cannot read, or a day in the
  future, is a clean error: the command exits non-zero, names the accepted forms,
  and **nothing is written**. A deliberate flag is an assertion, so a typo fails
  loudly instead of quietly landing on today.
- **Permissive — an inline `@`-token in `obs` prose.** `lucid obs ate eggs
  @yesterday` parses the token out of a sentence, and capture is total (P10): an
  unrecognized token stays in the note as ordinary text and the observation is
  written anyway. An inline token never blocks a capture.

**The rollover rule.** A relative word respects the 04:00 rollover; an explicit
date is literal. At 02:00 the logical day has not rolled yet — a bare capture
still files under the previous calendar day — so `@yesterday` means the day
*before* that one. `@2026-07-01` means July 1st at any hour. Both tiers follow
this rule.

**Partial dates.** `--day 2014` records `occurred_at 2014-01-01T00:00` at
`approximate` precision under `logical_date 2014-01-01`; `--day 2014-09` files
under `2014-09-01`. A logical day is one real day, so a partial date snaps to
the period's first instant — which means that on a capture, `2014` and
`2014-01-01` are indistinguishable once written. Two surfaces keep the string
**as typed** instead: the registry ([`era`](#era), [`injury`](#injury)), because
"sometime in 2014" is the normal input there rather than an edge case, and
[`self set`](#self)'s `--since`, because nothing derives a day count from a self
fact and a snapped January 1st would fabricate a precision you do not have.

**A bare four-digit token reads differently per tier.** On a `--day` flag,
`2014` is the year. In `obs` prose, `@2014` is still the clock time 20:14 —
colon-less dictation tolerance ([`../observations.md`](../observations.md) §4)
predates the flag and is kept.

### Accepted behavior changes

Unifying the grammar moved six shipped behaviors. Each is deliberate:

1. **`memory --day` is strict.** A typo or a future date is now a hard error
   with nothing written, where it previously recorded *now* in silence.
2. **`memory --day @yesterday` is rollover-aware.** Before 04:00 it resolves one
   day earlier than it used to.
3. **`obs`'s inline `@yesterday` is rollover-aware**, on the same terms.
4. **The registry date flags reject free text.** `era --start "spring 2015"` was
   stored verbatim; it is now a clean error naming the accepted forms and
   pointing at `--note`. **This is the one capability removal** — re-type it as
   `2015-03`, or keep the prose in `--note`.
5. **Registry `yesterday` is rollover-aware**, where it was calendar-literal.
6. **The registry date flags reject future dates.** `era --start`, `era --end`,
   and `injury --onset` never had a future ceiling; they do now. A planned era
   end waits until it happens, or goes in `--note`.

### Deliberate divergences

Eight behaviors sit outside the strict tier on purpose. Nothing else does — the
registry now carries the future ceiling, so it is not on this list:

| Divergence | Why |
|------------|-----|
| `obs`'s inline prose token stays permissive | Capture is total (P10) — a date token parsed out of a sentence must never cost you the capture. This covers the colon-less `HHMM` reading above. |
| `anchor add` still accepts a future date | An anchor may be a forward commitment — a date you count *toward*, not only since. |
| `anchor add` rejects a partial date | An anchor renders a precise day count, and counting from a guessed January 1st would be a confident wrong number. |
| The anchor event verbs reject a partial date, and `--day` / `--from` reject a day before the anchor's start | `anchor slip` / `use` / `miss --day` and `anchor confirm --through` / `--from` land an event on one real day, so a snapped January 1st would invent a slip, a use or a kept day you never had; and an event can never predate the anchor it belongs to. (A `--through` before a habit's start is not an error — that habit's span is simply empty.) |
| `closeout --day` carries backfill semantics | It is an alias onto `closeout backfill`, so it keeps that path's `backfill_window_days` window and rejects today as well as the future. |
| The registry stores a partial date as typed | `--onset 2014-09` stores `"2014-09"`, not the snapped day — the registry is where the *degree* of imprecision is itself the record. |
| `self set` accepts a partial `--since`, stored as typed | The mirror image of `anchor add`'s rejection: no day count is derived from a self fact, so `1985` is an honest origin where a snapped `1985-01-01` would be a fabricated one. |
| `self set`'s date is optional entirely | It is the one write surface where a date is not required at all. A self fact is atemporal by definition — most have no origin worth recording, and inventing one would be worse than the silence. |

**The closed write surface.** Every verb that stamps a logical day is named
above: `log`, `attach`, `obs`, `reframe add`, `focus add`, `rep add`, `contact`,
`gratitude add`, `gratitude thank`, `memory`, `workout log`, `workout amend` (a
re-date), `era`, `injury`, `anchor`, `mode`, `storm`, `closeout`. The other
[`contact`](#contact) writes — `every`, `pause`, `resume`, `retire`, `snooze` and
`void` — and [`obs void`](#obs-void) stamp the current logical day by design and
take no `--day`: a cadence change, a snooze or a correction is about now, and a
snooze must never reach into another week. Four write verbs are deliberately N/A —
[`thread`](#thread) is a lifecycle registry with no dated occurrence,
[`structure`](#structure) distills raw entries that already exist, selected by
id or window, rather than capturing a new one, [`self`](#self) records
attributes rather than occurrences: its optional `--since` is an *origin* read
with the same grammar, not a logical day, and [`wheel add`](#wheel) records a
calendar month, not a day: its `--month <YYYY-MM>` names the month the wheel
covers, defaulting to the current logical day's month.

## CLI commands

### init

```
lucid init [--json]
```

Scaffold the `~/.lucid/` Ledger tree (directories `0700`, files `0600`) and
write a default `lucid.json`. Idempotent — a second run makes no changes.
`--json` emits `{home, created_dirs, wrote_config, warnings}`. Most other
commands self-scaffold, so `init` is optional.

```sh
lucid init
LUCID_HOME=/tmp/scratch lucid init --json
```

### log

```
lucid log [text] [--day <date>]
```

Capture `text` as one immutable raw entry under `~/.lucid/raw/`, with a
sub-second acknowledgement. Capture-only: nothing is written under `processed/`
or `insights/`. Scaffolds on first use. Under `--json`, `log` emits the
`{receipt_id, logical_date}` receipt instead of the prose ack (`receipt_id` is
the raw entry's id).

| Flag | Effect |
|------|--------|
| `--day <date>` | Attribute the entry to a prior logical day. Accepts the shared grammar — a relative word, a full or partial date, and an optional time-of-day — on the strict tier: see [Backdating with --day](#backdating-with---day). The real capture time is always kept as `recorded_at`; only `occurred_at` follows the flag. Defaults to now at exact precision. |

**Which day an entry belongs to.** An entry belongs to the logical day of its
`occurred_at`, on the rollover set by the top-level `rollover` in
`engine/chain.json` (04:00 when the file is absent or the value is invalid;
per-profile rollovers are not consulted here). A bare `lucid log` before the
rollover belongs to the previous day — at 00:33 that is the day you just lived,
not the one that started at midnight — and from the rollover on (04:00 exactly
included) to today. `occurred_at` keeps the true wall-clock instant; only the
day it is attributed to follows the rollover. An explicit `--day` always takes
precedence: `--day @2026-07-01` lands on July 1st at any hour. The `--json`
receipt's `logical_date` (and, with `--day`, the acknowledgement) names that day,
and [`day`](#day) lists the entry under its logical day.

Backdating attributes the entry — it does not move it: the file and its id
(`raw_YYYY_MM_DD_HH_MM`) keep the real creation time, and `recorded_at` preserves
when you actually wrote it, while the day view lists the entry under its logical
day. `--day` records the day it belongs to on the entry itself.

```sh
lucid log "shower thought about the knee-and-weather thing"
lucid log "power was out all evening, wrote this up the next morning" --day @yesterday
lucid log "notes from the workshop" --day @2026-07-28
lucid log "wrapped the session late" --day "@yesterday 19:30"
lucid log "the summer I moved north" --day 2014
```

### attach

```
lucid attach <path> [--caption <text>] [--day <date>] [--to <kind>:<key>]...
```

Attach a file to the Ledger: copy **any binary** — a photo, a scanned PDF, a
handwritten page, an artifact — into the `~/.lucid/media/` store, hash it, and
record it against a logical day. Deterministic and **agent-free**: no model runs
in the write path — the copy, the sha256, and the metadata sidecar are mechanical
(P3). Content is stored **opaquely** (no type gate, original extension
preserved); video and audio stay out of scope by convention. The stored file is
named `YYYY-MM-DD-<slug>.<ext>` and paired with a `<stored-filename>.json`
metadata sidecar (see [`../mvp/data-model.md`](../mvp/data-model.md) §"Media
attachments"). Attach also emits **one immutable `raw/` entry** referencing the
media, so the attachment is discoverable by the day view and the Mirror.

| Flag | Effect |
|------|--------|
| `--caption <text>` | Optional description, stored verbatim and used to derive the filename slug. Absent on the frictionless "drop it" path. |
| `--day <date>` | Attribute the media to a prior logical day, on the strict tier and the shared grammar — see [Backdating with --day](#backdating-with---day). `@yesterday` steps back from the current logical day, so before 04:00 it resolves to the day *before* the one a bare capture files under. A day in the future is rejected and nothing is saved. Defaults to the current logical day. |
| `--to <kind>:<key>` | **Repeatable.** Link the attachment to a subject at capture time, appending the initial link(s) to the [link ledger](#link) in the same flow — so one capture can name several subjects it is about (`--to person:person_a-river --to day:2026-07-10`). The grammar and the linkable kinds are the same as [`link`](#link). Every `--to` is **validated before the media is written**, so a malformed or unresolvable subject writes **no media, no raw entry, and no link**. |

Provenance over magic: the ack lands only *after* the write, naming the stored
path, the sha256, the logical day, the linked raw id, and any subjects linked.
`--json` emits `{stored_path, sha256, day, raw_id, caption, linked}`. A linked
dormant person is marked in the ack exactly as [`link`](#link) marks them
(`person:person_s-oak (dormant)`). Scaffolds the media store (and, when `--to`
is given, the link ledger) on first use.

```sh
lucid attach ~/Pictures/IMG_4823.jpg --caption "handwritten session notes, page 1"
lucid attach ./scan.pdf --caption "clinic intake form"
lucid attach ~/Pictures/whiteboard.png --day @yesterday
lucid attach ./scan-2.pdf --day "2026-07-01 19:30"
lucid attach ./box-of-negatives.jpg --day 2014-09
lucid attach ~/Pictures/trailhead.jpg --to person:person_a-river --to day:2026-07-10
lucid attach ./artifact.bin --json
```

### link

```
lucid link <media> --to <kind>:<key> [--to <kind>:<key>]... [--json]
```

Associate a media attachment with **anything it is about** — a person, an injury,
a specific day, a thread, an anchor — by appending a `link` event to the
append-only link ledger ([`../mvp/data-model.md`](../mvp/data-model.md) §"Link
ledger"), `~/.lucid/links/links.jsonl`. Linking is **additive and retroactive**:
any existing media may be linked to any existing subject at any time, with no
recency constraint, and one media may carry many subjects. The media binary and
its sidecar are **never** modified — all of the mutability lives in the log.
Deterministic, agent-free, no model in the path.

| Argument / flag | Effect |
|-----------------|--------|
| `<media>` | The attachment to link — its sidecar `id` (`2026-07-10-handwritten-notes.jpg`), or a stored path, which is reduced to its basename. An unknown media is a clean error; nothing is written. |
| `--to <kind>:<key>` | **Required, repeatable.** The subject to link, as `<kind>:<key>`. Parsed by splitting on the **first colon only** — a key may itself contain colons, a `kind` may not (`kind` matches `^[a-z][a-z0-9_]*$`). Pass it more than once to link several subjects in one turn; if **any** subject is unresolvable the whole turn is refused and nothing is written. |

**Re-linking is a no-op, not an error.** `link` of a pair that is already live
prints "already linked", exits `0`, and appends nothing — the verb exists so
associations can grow over years, so "already there" is an acknowledgement, not a
failure. `--json` emits `{media_id, applied: [{kind, key, event_id, no_op}]}`;
the prose ack names each subject linked. A `person` subject takes only an exact
`person_key`; a dormant person ([`person dormant`](#person-dormant)) is still
linkable, and the ack marks them by following their `person:<key>` with
` (dormant)` — `person:person_s-oak (dormant)`. Every other ack is unchanged.

```sh
lucid link 2026-07-10-handwritten-notes.jpg --to person:person_a-river
lucid link 2026-07-10-handwritten-notes.jpg --to injury:injury_a-cedar --to day:2026-07-10
lucid link ~/.lucid/media/2026/07/2026-07-10-handwritten-notes.jpg --to thread:thread_b-pine --json
```

### unlink

```
lucid unlink <media> --to <kind>:<key> [--to <kind>:<key>]... [--json]
```

Remove a current association by appending an `unlink` event. Nothing is
destroyed — the unlink is an append, and the pair simply folds to *not live*; a
later `link` of the same pair makes it live again, and the full history stays in
the log. Same `<media>` and `--to` grammar as [`link`](#link).

**Unlinking a pair that is not live is a no-op**, not an error: it prints a plain
ack, exits `0`, and appends nothing. `--json` shape and the whole-turn refusal on
an unresolvable subject match `link`.

```sh
lucid unlink 2026-07-10-handwritten-notes.jpg --to person:person_a-river
```

### annotate

```
lucid annotate <media> --to <kind>:<key> --note <text> [--json]
```

Attach a free-text **annotation** to a media↔subject association by appending an
`annotate` event. Annotate is its **own op**: it never implies `link`, folds
**independently of link/unlink liveness**, and may be applied to a pair that is
not currently linked (the note is recorded either way). `--note` is required and
is rejected on `link` / `unlink`, which have no note. Same `<media>` and `--to`
grammar as [`link`](#link).

```sh
lucid annotate 2026-07-10-handwritten-notes.jpg --to person:person_a-river --note "page 1 of the session notes"
```

#### Linkable kinds

`--to` accepts twelve subject kinds at launch. The kind space is **open** — a new
kind (e.g. `pet`) becomes linkable by registering one resolver, with no change to
the ledger — but these twelve resolve today, each through its own native key:

| Kind | Key form | Example |
|------|----------|---------|
| `person` | `person_<slug>` | `person:person_a-river` |
| `injury` | registry key | `injury:injury_a-cedar` |
| `thread` | registry key | `thread:thread_b-pine` |
| `era` | registry key | `era:era_d-swell` |
| `place` | registry key | `place:place_c-stone` |
| `raw` | `raw_YYYY_MM_DD_HH_MM` | `raw:raw_2026_07_10_21_14` |
| `day` | `YYYY-MM-DD` (not future) | `day:2026-07-10` |
| `observation` | `obs_YYYY_MM_DD_<seq>` | `observation:obs_2026_07_10_003` |
| `anchor` | `anchor_YYYY_MM_DD_<slot>` | `anchor:anchor_2026_02_01_a` |
| `self` | `self_YYYY_MM_DD_<slot>` | `self:self_2026_08_05_a` |
| `storm` | `storm_YYYY_MM_DD_<slot>` (episode) | `storm:storm_2026_07_14_a` |
| `memory` | `obs_YYYY_MM_DD_<seq>` (a `memory` observation) | `memory:obs_2026_07_10_005` |

An unknown kind, or a key that names no existing subject, is refused with a
message that **names the problem** — never a silent write. A kind whose record
has no **written** id yet — a pre-id `anchor`, or a `storm` run with no minted
episode — is refused with the remedy command **named**
([`anchor backfill-ids`](#anchor), [`storm backfill-episodes`](#storm)); a
synthetic `legacy:<label>` identity is never a valid link key. `memory` resolves
as an alias over a `memory`-kind observation and refuses an observation whose kind
is something else.

### closeout

```
lucid closeout [today|skip|backfill|amend] [compact form...] [--day <date>]
               [--journal-file <path|->] [--excuse <link>:<reason>]... [--excuse-file <path|->]
```

Record the day's committed practice. Deterministic, agent-free. Prints a prose
ack by default; under `--json` it emits the `{receipt_id, logical_date}` receipt
(for `skip` and an idempotent close-out, which write no new raw entry,
`receipt_id` is the returned day-record id). This one command writes both the
Engine day record (`engine/days/…`) and the Mirror journal line (`raw/…`), then
rebuilds `engine/status.json`. Sub-forms:

| Form | Meaning |
|------|---------|
| `lucid closeout <chars> <cap>[/<tag>] <journal>` | Compact close-out for the current logical day. |
| `lucid closeout today <chars> <cap> <journal>` | Force attribution to the *current* logical day (overrides the previous-day rule near the rollover). |
| `lucid closeout skip` | Record an honest miss (a real zero, distinct from silence). No makeup work is ever owed. |
| `lucid closeout backfill [yesterday\|YYYY-MM-DD] <chars> <cap>[/<tag>] <journal>` | Create or correct a recent day (7-day window) that ran but went unrecorded. Never unsends an already-fired L1/L2. |
| `lucid closeout amend --day <date> --journal-file <path>` | Correct a **sealed** day's journal line. It appends one correction pointing at a fresh raw entry, which supersedes the displayed line; links, capacity and the streak stay as recorded, there is no window, and no status rebuild runs. Ack: `Amended the journal for <date>.` |
| `lucid closeout amend --day <date> --excuse <link>:<reason>` | Turn a **skipped** excusable link on a sealed day into excused, with its reason — the only link-state change a sealed day accepts ([Excused links](#excused-links)). `--excuse-file` works the same way. Allowed from today back to `backfill_window_days` days (default 7). `--journal-file` is optional here; given too, the journal and the excuse land in the same correction. It rebuilds `engine/status.json`. |

`amend` takes no positional words — no compact form and no capacity — so done,
floor and capacity can never be edited through it.

| Flag | Effect |
|------|--------|
| `--day <date>` | An alias for the **backfill** target, using the shared grammar ([Backdating with --day](#backdating-with---day)). It routes onto the same path as the positional form: the record is stamped `backfilled: true`, the `backfill_window_days` window (default 7) applies, and both the future **and today** are rejected — a backfill target is always a day that has ended. Passing `--day` together with anything that names its own day — the positional `backfill <target>` form, or the `skip` / `today` sub-forms — is a usage error (two targets, one intent) rather than a silent pick between them. With `amend`, `--day` is required and names the sealed day to correct instead. |
| `--journal-file <path\|->` | Read the journal line from this file, or from stdin with `-`, instead of trailing words, so shell metacharacters (`&`, `;`, `\|` …) never reach the command line. An optional override on every form except `skip`, where a recorded miss carries no journal; `amend` reads a corrected journal only from here. |
| `--excuse <link>:<reason>` | Give the reason for one link marked `e` (excused) in the compact form. Repeatable, one per excused link. Split on the **first** `:`, so a reason may itself contain a colon. Works on every form except `skip`. |
| `--excuse-file <path\|->` | Read excuses from a file, or from stdin with `-`: one `link: reason` per line, split by the same first-colon rule, blank lines skipped. Combines with `--excuse`. Stdin is read once, so `--excuse-file -` together with `--journal-file -` is refused — put one of them in a file. A reason read from a file never meets the shell. |

**Compact grammar** — `<status-chars> <capacity>[/<limiter>] <journal line>`:
- `<status-chars>`: one character per link in the chain, in order — **d**one,
  **f**loor, **x** skipped, **e**xcused (`dfx` = a three-link chain: done,
  floored, skipped). `e` is accepted only on a link your `chain.json` marks
  excusable, never on the survival link, and only with a reason
  ([Excused links](#excused-links)).
- `<capacity>`: a single digit **1–5** (1 depleted → 5 resourced).
- `/<limiter>`: optional one-word tag for what capped you.
- `<journal line>`: your one line, written verbatim into `raw/`.

```sh
lucid closeout dfx 3/wrist steady session, wrist held me back
lucid closeout today ddd 4 all links done, logging late
lucid closeout skip
lucid closeout backfill yesterday dfd 4 ran it, forgot to record
lucid closeout --day @yesterday dfd 4 ran it, forgot to record
```

These examples assume a three-link chain like the shipped default; the number of
status characters must always match your chain's link count. The full close-out
sequence and the chain schema are in
[`../mvp/engine-module.md`](../mvp/engine-module.md).

#### Excused links

An **excused** link (`e`) is a deliberate, reasoned "not tonight" — the guest
room where a link can't be done, the night away. A skip (`x`) is a miss and a
floor (`f`) is a completion; an excused link is a decision with a stated reason.
It never changes whether the day counts: completion and the streak read the
survival link alone, and the survival link can never be excused.

**Which links.** Only a link your `chain.json` marks `"excusable": true`, a
choice you make at a Retro. With no link marked, `e` is refused on every link,
so a chain that never opts in records exactly as before. The examples here use
a synthetic chain of `read` (the survival link), `stretch` (marked excusable)
and `lights-out`.

**Every `e` needs a reason** — from `--excuse <link>:<reason>` or a
`link: reason` line in `--excuse-file`. A reason is trimmed, must not be empty,
and is then stored verbatim. Naming a link twice, giving a reason for a link not
marked `e`, or naming a link the chain doesn't have is refused.

```sh
lucid closeout dex 4 quiet night away --excuse stretch:travel
lucid closeout backfill yesterday dex 3 ran it away from home --excuse stretch:travel
lucid closeout dex 4 --journal-file line.txt --excuse-file excuses.txt
lucid closeout amend --day @yesterday --excuse-file excuses.txt
```

where `excuses.txt` holds one excuse per line:

```text
stretch: guest room
```

When at least one link is excused, the close-out and backfill acks end with the
excused keys, in chain order:

```text
Closed out 2026-12-20 — streak 12. Excused: stretch.
```

Close out a day that is already sealed and give an excuse, and the idempotent
ack names the path that works:
`Already closed out — streak 12. To excuse a skipped link on a sealed day: lucid closeout amend --day <date> --excuse <link>:<reason>.`

**Fixing a forgotten deliberate skip.** `closeout amend --day <date> --excuse …`
turns a **skipped** excusable link into excused, from today back to
`backfill_window_days` days. Done, floor, an already-excused link, a
non-excusable link, the survival link and the capacity stay as recorded, and
each attempt is refused. It appends one correction, never a rewrite, and the
completion, streak and floor-day of that day cannot change. The acks:

```text
Excused stretch for 2026-12-20.
Amended the journal and excused stretch for 2026-12-20.
```

Several links read `Excused <link>, <link> for <date>.`, in chain order. Under
`--json` the receipt id is the new raw entry when a journal was also written,
and the day record otherwise.

**Where excuses show.** Every local read surfaces them, so an excuse is never
silent: the per-link block in [`metrics`](#metrics), one excused line in
[`status`](#status), and the link states on [`day`](#day). The weekly
reflection reads them through `metrics`. The witness report shows how many
times each link was excused, never the reasons.

**The excuse budget** (optional) — `chain.json`
`"excuse_budget": {"per_link": N, "window_days": D}` flags a link whose excuses
are becoming a habit, in `metrics` and the weekly reflection. It never refuses a
close-out.

**Refusals.** Every refusal is decided before anything is written — a refused
close-out, backfill or amend leaves no raw entry, session or day record — and
says what to fix. Each one's exact copy is in
[`../mvp/error-states.md`](../mvp/error-states.md) §"Excused links", Ex-1 to
Ex-12. Ex-1 to Ex-9 are usage errors (exit `2`); a refused amend (Ex-10) exits
`1`. A `chain.json` that breaks an excusable rule — the survival link marked
excusable, an `excusable` that isn't `true` or `false`, or a bad
`excuse_budget` — is refused with its message on stderr wherever the chain is
loaded (Ex-11), and [`validate`](#validate) names it.

### mode

```
lucid mode <green|yellow|red> [--day <date>]
```

Declare today's Engine mode: `green` (full), `yellow` (reduced), `red`
(floor-only). Fixed at the bell — a declaration *after* today's bell time, or an
invalid name, is rejected (prints the fixed copy, exits `1`). First declaration
of the day wins. Prints a prose ack by default; under `--json` it emits the
minimal `{"mode": "<green|yellow|red>"}` shape (no receipt id or logical day,
since a mode declaration produces no receipt). A rejected declaration is
unchanged — the fixed copy goes to stderr, exit `1`, and stdout stays empty.

| Flag | Effect |
|------|--------|
| `--day <date>` | **Gap-fill only.** Declare the mode for a past logical day whose record carries **no** mode. It never overwrites a mode that was declared — the bell still binds every day you showed up for — and reaches back at most `backfill_window_days` (`chain.json`, default 7). Today and any future day are rejected, as they are for [`closeout backfill`](#closeout). The grammar is the shared one ([Backdating with --day](#backdating-with---day)), on the strict tier. |

```sh
lucid mode green
lucid mode yellow
lucid mode yellow --day @yesterday    # a Tuesday you never declared
```

### status

```
lucid status [--json]
```

Read-only ambient state (the Engine's "L0" surface): current streak, adherence
vs. declared mode — always co-presented with the floor-day ratio and raw
days-accounted (the honest-number pairing) — error-budget burn, and days to the
next gate. Surfaces "witness lapsed — L2 disarmed" when the witness contract is
lapsed. Writes nothing (beyond a silent `status.json` rebuild if it's missing).
`--json` emits the `status.json` projection verbatim.

**Excused links.** When any link was excused in the trailing 30 days
([Excused links](#excused-links)), `status` adds one line right after the
error-budget line — the count, then each excuse as its date, link key and
reason, oldest first:

```text
Excused (30 days): 3 — 2026-12-02 stretch (travel); 2026-12-03 stretch (travel); 2026-12-20 stretch (guest room).
```

`--json` carries the same summary as `excused_30d`:

```json
"excused_30d": {"count": 3, "reasons": [
  {"date": "2026-12-02", "link": "stretch", "reason": "travel"},
  {"date": "2026-12-03", "link": "stretch", "reason": "travel"},
  {"date": "2026-12-20", "link": "stretch", "reason": "guest room"}
]}
```

`reasons` is sorted by date, then chain order, with keys no longer in the chain
last. The line and the field are present **only** when the count is above 0,
so a Ledger with no excuses prints exactly what it printed before. `status`
carries no per-link breakdown; that lives in [`metrics`](#metrics).

```sh
lucid status
lucid status --json
```

### metrics

```
lucid metrics [--json]
```

Read-only **practice-quality** rollup — the honest numbers of the committed
chain, computed by the Engine and never recomputed downstream: current and
longest **streak**, **adherence** over a trailing 30-day window (co-presented
with its honest co-numbers, never a bare percent), **misses** in that window
against the isolated-miss budget, **error-budget** burn, the **per-link block**
(below), and one line per active anchor **in its kind's language** (see
[`anchor`](#anchor)). It writes nothing beyond the silent engine scaffold.

**The per-link block.** After the error-budget line comes one line per link over
the same 30-day window — the only per-link numbers Lucid keeps. Current links
come first, in chain order, and are always listed; a key found only in past
records in the window follows, sorted, marked as no longer in the chain. An
excused link's dated reasons sit indented under its line (synthetic chain
`read` / `stretch` / `lights-out`, [Excused links](#excused-links)):

```text
Links, last 30 days:
  read — done 20, floor 6, skipped 2, excused 0; adherence 93% (26 of 28).
  stretch — done 18, floor 4, skipped 3, excused 3; adherence 88% (22 of 25).
    excused 2026-12-02: travel
    excused 2026-12-03: travel
    excused 2026-12-20: guest room
  lights-out — done 24, floor 2, skipped 2, excused 0; adherence 93% (26 of 28).
```

Per-link adherence is `(done + floor) / (recorded - excused)`, where `recorded`
counts the window's days on which that link has a done, floor, skipped or
excused state. An excused day counts as neither done nor a miss, and a link
added or removed mid-window is scored over the days it has a state.

| Case | Line |
|------|------|
| Some recorded days | `<key> — done <d>, floor <f>, skipped <x>, excused <e>; adherence <p>% (<done + floor> of <recorded − excused>).` |
| Every recorded day excused | `<key> — done 0, floor 0, skipped 0, excused <e>; adherence n/a — every recorded day excused.` |
| Nothing recorded in the window | `<key> — no recorded days.` |
| A key no longer in the chain | `<key> (no longer in the chain) — …`, then the same counts |
| Each excuse | `excused <YYYY-MM-DD>: <reason>`, indented under its link, oldest first |

**Excuse budget.** When `chain.json` sets
`"excuse_budget": {"per_link": N, "window_days": D}`, each link whose excused
days in the trailing `window_days` exceed `per_link` gets one line after the
block, a Retro watch-out — never a refusal:

```text
Excuse budget: stretch over — 3 excused in the last 30 days against a budget of 2 (a Retro watch-out).
```

With no budget set, nothing is flagged.

**Anchor lines.** Each active anchor renders as one line, its label verbatim
(synthetic examples, one per kind):

```text
Days since first gate: 40.
Days since sobriety: 102 (longest 140, 1 slip).
Late-night snacks: 1 of 4 in the last 90 days (1 planned, 0 slips); 7 days since last.
Morning walk: running 83 days (since 2025-11-03); last 30 days: kept 29 of 30 accounted, 1 miss; confirmed through 2026-01-24.
```

| Kind | Line | Variants |
|------|------|----------|
| `milestone` | `Days since <label>: <days>.` — exactly today's line | — |
| `quit` | `Days since <label>: <current run> (longest <longest run>, <n> slip[s]).` | No slips yet: `Days since <label>: <days> (no slips).` |
| `limit` | `<label>: <used> of <allowance> in the last <window> days (<p> planned, <s> slip[s]); <d> day[s] since last.` | No use yet: `…; no uses yet.` Over the allowance: `… since last — over allowance.` |
| `habit` | `<label>: running <N> day[s] (since <date>); last <window> day[s]: kept <k> of <a> accounted, <m> miss[es]; confirmed through <date>.` | Started today: `<label>: started today (<date>); …`. A future start: `<label>: starts in <N> day[s] (on <date>); …`. Became a habit after its start: `(since <date>; a habit since <habit_since>)`, the same clause inside the started-today and starts-in forms. Never confirmed: `…; first confirm pending.` Nothing accounted: `<label>: running …; no accounted days yet; …`. A miss run at the alarm: `…; missed <n> days in a row.` Eligible to graduate: `…; eligible to graduate.` |

A count takes its singular at exactly 1 (`1 slip`, `1 miss`, `1 day since
last`, `running 1 day`) and its plural otherwise (`0 slips`). A habit never
reads as a hollow 100%: a day nobody confirmed is unaccounted, not kept. A
milestone line is byte-for-byte what it has always been, so a Ledger with no
kinds prints exactly what it printed before.

**A habit's two numbers.** A habit line leads with how long the anchor has been
running: the days since its `date`, the same `days_since` that `--json` reports.
That is elapsed time, not adherence. The kept figure after it is the verified
number: it names the habit's own rolling window (`last 30 days: …`, from
`window_days`), and by default a confirm never claims a day before
`habit_since`. When the anchor became a habit after its start date
(`anchor kind … habit`), the parenthetical names both dates, so a long-running
anchor with nothing accounted reads as days never tracked, not days kept:
`evening-stretch: running 23 days (since 2026-01-02; a habit since 2026-01-24); no accounted days yet; first confirm pending.`
Day 0 reads `started today (<date>)` and a future date reads
`starts in <N> day[s] (on <date>)`, so a negative count is never printed.

`--json` emits the metrics projection:

| Field | Meaning |
|-------|---------|
| `current_streak` / `longest_streak` | Chain streak, from the same fold `status` reports. |
| `adherence` | The default 30-day window — `{length, adherence, completed, decided, floor_days, floor_day_ratio, days_accounted}`, the honest-number pairing, never a lone score. |
| `misses_in_window` | Decided-but-not-completed days in the 30-day window. |
| `error_budget` | `{budget, burn, remaining, exceeded}` against the isolated-miss budget. |
| `gates[]` | One `{length, adherence}` per gate window (30, 60, 90) — every gate number, so the harness recomputes nothing. |
| `links[]` | The per-link block over the 30-day window, one row per link in block order — current links in chain order, then keys found only in past records (row fields below). |
| `anchors[]` | One `{id, label, date, days_since, note}` per **active** anchor, sorted by label, plus `kind` and one kind object (`quit`, `limit` or `habit`, below) for an anchor of that kind. **Both are omitted for a milestone**, so an absent `kind` means milestone — the same convention `state` uses. `date` and `days_since` keep their meaning for every kind: the anchor's folded date and the days since it. For a quit after a slip that is the re-dated date, exactly what an older `lucid` shows. Sunset and graduated anchors are not here. |
| `anchors_sunset[]` | One `{id, label, date, note, sunset_at}` per retired anchor. `date` is the date the anchor counted from; `note` is the sunset reason when one was given; `sunset_at` is when the retirement was recorded. A retired anchor stops counting but never leaves the ledger. |
| `anchors_graduated[]` | One `{id, label, date, note, sunset_at}` per anchor retired with `anchor sunset --graduated` — the same shape as `anchors_sunset[]`, kept separate because "this became who I am" is not an abandonment. A graduated anchor is in this array and **not** in `anchors_sunset[]`. Omitted when empty. |
| `ref` | The latest recorded logical day the windows anchor to, or `null` when no day is decided yet. |

**The `links[]` rows.** Every row has the same shape:

| Field | Meaning |
|-------|---------|
| `key` / `name` | The link's key and display name. A key no longer in the chain has its key as its name. |
| `in_chain` | `true` for a link in the current `chain.json`; `false` for a key found only in past records in the window. |
| `excusable` | Whether the current chain marks the link `"excusable": true`. `false` for a key no longer in the chain. |
| `recorded` | Days in the window on which the link has a done, floor, skipped or excused state. |
| `done` / `floor` / `skipped` / `excused` | Those days, by state; together they make `recorded`. |
| `adherence` | `(done + floor) / (recorded - excused)` as a rate from 0 to 1, or `null` when that denominator is 0 — every recorded day excused, or nothing recorded. |
| `excuses` | One `{date, reason}` per excused day, oldest first, the reason verbatim; `[]` when none. |
| `excuse_budget` | On every row, only when `chain.json` sets a budget: `{per_link, window_days, used, over}`, where `used` is the link's excused days in the trailing `window_days` and `over` is `used > per_link`. Omitted with no budget. |

```json
"links": [
  {"key": "read", "name": "Read in bed", "in_chain": true, "excusable": false,
   "recorded": 28, "done": 20, "floor": 6, "skipped": 2, "excused": 0,
   "adherence": 0.9285714285714286, "excuses": [],
   "excuse_budget": {"per_link": 2, "window_days": 30, "used": 0, "over": false}},
  {"key": "stretch", "name": "Stretch", "in_chain": true, "excusable": true,
   "recorded": 28, "done": 18, "floor": 4, "skipped": 3, "excused": 3,
   "adherence": 0.88,
   "excuses": [{"date": "2026-12-02", "reason": "travel"},
               {"date": "2026-12-03", "reason": "travel"},
               {"date": "2026-12-20", "reason": "guest room"}],
   "excuse_budget": {"per_link": 2, "window_days": 30, "used": 3, "over": true}}
]
```

(`lights-out` is left out of the excerpt.)

**The kind objects.** "Today" is the current logical day; a "use-day" is a day
with at least one quit slip or limit use (several on one day are one use-day);
voided events never count. Dates are civil `YYYY-MM-DD`.

`quit`:

| Field | Meaning |
|-------|---------|
| `current_run` | Days since the later of the quit's start and its latest use-day. With no slips, exactly a milestone's count. |
| `longest_run` | The longest clean run, counted from the start, the current run included. |
| `slips` | Use-days on or after the start — the quit's slips, plus any uses logged while it was a limit. A slip on the start day itself still counts. |
| `slips_7d` | Days in the last seven logical days, today included — the witness report's week — that carry a slip: a `slip` event, or a use logged `--slip` before a conversion. A planned use never counts here. A count, never a date or a note. |
| `last_slip` | The latest use-day. Omitted when there is none. |

`limit`:

| Field | Meaning |
|-------|---------|
| `allowance` / `window_days` | The latest `kind` event's parameters — N use-days per rolling W days. |
| `used` | Use-days in the window: the `window_days` logical days ending today, clipped at the anchor date. Planned and slip uses both spend allowance. |
| `remaining` | `allowance − used`, never below 0. |
| `planned` / `slips` | `used` split by intent, so `planned + slips = used`. A day logged with both intents counts as a slip day, the honest direction; quit slips from before a conversion count as slips. |
| `slips_7d` | Days in the last seven logical days, today included, that carry a slip (a `--slip` use, or a quit slip from before a conversion). A count, never a date or a note. |
| `last_use` / `days_since_last_use` | The latest use-day ever logged (not only in the window), and the days since it. Both omitted when there is none. |
| `over_allowance` | `true` when `used` > `allowance`. Spending exactly the allowance is fine. |

`habit`:

| Field | Meaning |
|-------|---------|
| `window_days` | The rolling window (default 30), ending today and clipped at the anchor date. |
| `habit_since` | The day the anchor became a habit — its latest `habit` `kind` event. |
| `accounted` | Days in the window that are confirmed or carry a logged miss, never before the anchor date. |
| `kept` | `accounted` minus the miss days. An unconfirmed day is never kept. |
| `misses` | Miss days in the window. A miss always wins over a confirm on the same day. |
| `current_miss_run` | Consecutive calendar miss days ending at the latest accounted day. |
| `alarm` | `true` when `current_miss_run` reaches `anchors.miss_alarm` (default 2). A single isolated miss never alarms. |
| `miss_run_7d` | The longest run of consecutive calendar miss days that touches the last seven logical days, counted at its full length even when it began earlier; `0` when none. The witness report's habit watch-out reads it, so a slide mid-week is not hidden by a recovery before the report. |
| `last_confirmed` | The through-day of the latest confirm. Omitted when never confirmed. |
| `next_confirm_from` | The first day the next [`anchor confirm`](#anchor-confirm) claims by default: the later of the day after `last_confirmed` and `habit_since`. The span to ask about runs from here through yesterday. |
| `graduation_eligible` | `true` once the accounted days since the last alarm run ended — or since `habit_since`, if it never alarmed — reach `anchors.graduation_days` (default 90). Surfaced only; graduating is always your call. |

A synthetic `anchors[]` for a "today" of 2026-01-25, matching the four lines
above:

```json
"anchors": [
  {"id": "anchor_2025_09_02_a", "label": "Late-night snacks", "date": "2025-09-02",
   "days_since": 145, "kind": "limit",
   "limit": {"allowance": 4, "window_days": 90, "used": 1, "remaining": 3,
             "planned": 1, "slips": 0, "slips_7d": 0, "last_use": "2026-01-18",
             "days_since_last_use": 7, "over_allowance": false}},
  {"id": "anchor_2025_11_03_a", "label": "Morning walk", "date": "2025-11-03",
   "days_since": 83, "kind": "habit",
   "habit": {"window_days": 30, "habit_since": "2025-11-03", "accounted": 30,
             "kept": 29, "misses": 1, "current_miss_run": 1, "alarm": false,
             "miss_run_7d": 1, "last_confirmed": "2026-01-24", "next_confirm_from": "2026-01-25",
             "graduation_eligible": false}},
  {"id": "anchor_2025_12_16_a", "label": "first gate", "date": "2025-12-16",
   "days_since": 40},
  {"id": "anchor_2025_05_28_a", "label": "sobriety", "date": "2025-10-15",
   "days_since": 102, "kind": "quit",
   "quit": {"current_run": 102, "longest_run": 140, "slips": 1, "slips_7d": 0,
            "last_slip": "2025-10-15"}}
]
```

The two thresholds come from an optional `anchors` block in `lucid.json` —
`miss_alarm` (default 2, at least 2, so one isolated miss can never alarm) and
`graduation_days` (default 90, at least 1). Any other value is a config error
naming the field; an older `lucid` ignores the block.

A **label may appear in more than one array**: a retired run and a later run of
the same name are distinct anchors with distinct ids, so a reader that assumes
label uniqueness across them would be wrong. The `id` is the address; the label
is a display name (see [`anchor`](#anchor)).

Days-since counts whole logical days from the anchor date, **anchor day = 0**
(recorded today reads `0`, tomorrow `1`), incrementing at the chain's rollover
boundary — not naive midnight. Every kind's day counts use the same rule. A read
never breaches a gate, so `metrics` exits `0` on success.

```sh
lucid metrics
lucid metrics --json
```

**`metrics` vs `stats`.** `metrics` reports **practice quality** — how the
committed chain is going (streak, adherence, misses, days-since). Its sibling
read-only `stats` command reports **Ledger volume** — how much has been recorded
(raw-entry and observation counts per logical day). The two share **no** output
field; both read the same rollover / logical-day basis, so their day boundaries
can never disagree.

### secret

```
lucid secret add <NAME> [--note <text>]
lucid secret list [--json]
lucid secret note <NAME> <text…>
lucid secret note <NAME> --clear
lucid secret remove <NAME>
```

Maintain a high-level catalog of hush handles. `add` registers a reference name
and optional note; `list` returns the live names, notes, and creation times;
`note` updates the note on a live reference — or removes it with `--clear` —
without re-registering it, so its original creation time is preserved; and
`remove` appends a tombstone that drops a reference from the live view without
deleting its history.

Names must match `^[A-Z_][A-Z0-9_]*$` and contain at most 64 characters; a note
is at most 256 characters. Adding an already-registered name is an error — amend
its note with `note`. A removed name may be registered again. `note` requires
either the new text or `--clear`, so a note is never blanked by a forgotten
argument.

```sh
lucid secret add FIXTURE_SECRET --note "synthetic reference"
lucid secret list
lucid secret list --json
lucid secret note FIXTURE_SECRET "rotated 2026-08"
lucid secret note FIXTURE_SECRET --clear
lucid secret remove FIXTURE_SECRET
```

**This is a catalog of names only — no reveal, no fetch, no storage.** Revealing
(`hush request`) and storing (`hush secret add`) secret material happen only
when the owner runs hush directly in a terminal; Lucid is never in that loop.

### anchor

```
lucid anchor add <label> <date> [note...] [--kind <kind>] [--allowance N --window D] [--note-file <path>]
lucid anchor kind <label> <kind> [--allowance N --window D] [--note-file <path>]
lucid anchor slip <label> [--day <grammar>] [--note-file <path>]
lucid anchor use <label> (--planned | --slip) [--day <grammar>] [--note-file <path>]
lucid anchor miss <label> [--day <grammar>] [--note-file <path>]
lucid anchor confirm [<label>...] [--through <grammar>] [--from <grammar>]
lucid anchor void <event-id> [--reason-file <path>]
lucid anchor sunset <label> [reason...] [--reason-file <path>] [--graduated]
lucid anchor rename <label> <new-label>
lucid anchor backfill-ids [--dry-run] [--json]
```

An **anchor** is a dated thing you want an honest number for. Every anchor has a
**kind** — a plain, everyday noun that answers "what is this?" — and each kind
gets its own number. Pick the kind by the question it answers:

| Kind | Ask yourself | The honest number | What you log |
|------|--------------|-------------------|--------------|
| `milestone` | "Is it a date that matters — a start, a gate, a countdown?" | Days since (or toward) the date | Nothing — there is nothing to slip |
| `quit` | "Is it something I stopped?" | Days since the last slip, the longest clean run, the slip count | [`anchor slip`](#anchor-slip) when it happens |
| `limit` | "Is it something I do rarely, and on purpose?" | Use-days spent of an allowance of N per rolling W days, planned vs slip | [`anchor use`](#anchor-use) each time, with its intent |
| `habit` | "Is it something I do often?" | Kept days out of *accounted* days in a rolling window | Only [`anchor miss`](#anchor-miss); a weekly [`anchor confirm`](#anchor-confirm) |

**An anchor with no kind recorded is a `milestone`** — exactly what every anchor
was before kinds existed, so nothing about an existing anchor changes until you
reclassify it. A normal day costs nothing on every kind: a quit logs only its
slips, a limit only its uses, and a habit only its misses plus one weekly
confirm.

Two append-only files in the engine tree hold the record, and neither is ever
hand-edited: the definitions (label, date, note, retirement) stay in
`engine/anchors.json`, unchanged in shape, and each anchor's **kind and every
event logged against it** — kinds, slips, uses, misses, confirms, voids and
graduations — live in `engine/anchor_events.json`. That second file is created by
the first event write, never by `init`, so a Ledger with no kinds has none. Every
verb is deterministic, with no model in the path, and every verb *appends* —
nothing is ever deleted or rewritten. The design, and why it is safe to run an
older `lucid` against the same Ledger, is
[ADR-0013](../adr/0013-anchor-kinds.md); the normative fold is
[`../mvp/engine-module.md`](../mvp/engine-module.md) §"Anchor event store".

**Identity.** Each anchor carries a stable `id` (`anchor_YYYY_MM_DD_a`), minted
when the anchor is first recorded and never derived from what you called it.
The **label is a display name**, so it can be corrected or renamed without
forking the anchor; its kind and its events key on the id, so they follow a
rename untouched. Anchors recorded before ids existed keep working exactly as
they always have and publish `id: "legacy:<label>"` — a synthesized address so a
harness can still refer to them. Nothing about those records is rewritten, but a
synthesized address is not a durable target: an anchor needs a real id before it
can take a kind or an event, which [`anchor backfill-ids`](#anchor-backfill-ids)
gives it.

**Receipts.** Every event a verb writes gets its own id,
`anchorev_YYYY_MM_DD_<slot>` — the **receipt**. The prose ack names it
(``Saved as `anchorev_2026_04_02_a`.``), and under `--json` the event verbs emit
one shared receipt shape, extending the global `{receipt_id, logical_date}`
receipt:

```json
{
  "receipt_id": "anchorev_2026_04_02_a",
  "logical_date": "2026-04-01",
  "label": "sobriety",
  "event": {"id": "anchorev_2026_04_02_a", "anchor_id": "anchor_2026_01_01_a",
            "type": "slip", "day": "2026-04-01",
            "recorded_at": "2026-04-02T08:15:00-04:00"},
  "compat": {"id": "anchor_2026_01_01_a", "label": "sobriety",
             "date": "2026-04-01", "recorded_at": "2026-04-02T08:15:00-04:00"}
}
```

| Field | Meaning |
|-------|---------|
| `receipt_id` | The event's id — the receipt to echo back. |
| `logical_date` | The event's `day`: the day it is about. |
| `label` | The anchor's current label. |
| `event` | The stored event, verbatim, with its type's own fields: `kind`, `allowance`, `window_days` on a `kind` event; `intent` on a `use`; `from` on a `confirm`; `target` on a `void`; `note` whenever one was given. |
| `compat` | Present only when the verb also appended a definition record to `anchors.json` — the re-date a `slip` or a reclassify to `quit` writes, or the restoring record a slip's `void` writes — projected exactly as `anchor add --json` projects a record. Omitted otherwise. |

`anchor slip`, `anchor use`, `anchor miss`, `anchor kind` and `anchor void` emit
this shape. `anchor add --kind`, `anchor sunset --graduated` and `anchor confirm`
emit their own, documented under each verb.

**Days.** `slip`, `use` and `miss` default to the **current logical day** — the
day `metrics` counts against — so a lapse logged after midnight and before the
rollover lands on the evening it belongs to. `--day` takes the shared grammar
([Backdating with --day](#backdating-with---day)) on the strict tier, with one
anchor-specific rule each way: a **partial date is rejected** (an event lands on
a real day), and so is a day **before the anchor's start** (the quit's start for
a `quit`, the anchor date for every other kind). A `kind`, `void` or `graduate`
event carries the logical day you write it; a `confirm`'s day is its through-day.

**Capture tier vs echo-and-confirm.** `slip`, `use` and `miss` are the **capture
tier**: cheap, append-only, and they point toward honesty — recording a lapse
never flatters the record — so a chat harness runs them as soon as it
understands you, leads with the receipt, and fixes a mishearing with
[`anchor void`](#anchor-void). Everything else — `add`, `kind`, `confirm`,
`void`, `sunset` (with or without `--graduated`) and `rename` — changes what the
numbers mean, so a harness echoes the assembled command and waits for a yes.
`void` sits there too: voiding a lapse makes the record kinder, so it runs only
on an explicit correction, never on inference.

**No automatic writes.** The binary surfaces a habit that is eligible to
graduate and a limit that is over its allowance (in [`metrics`](#metrics) and
the [witness report](witness-report.md#anchors-in-the-report)); it never
graduates, reclassifies or confirms on its own.

#### `anchor add`

Record an anchor. `<date>` takes the shared date grammar
([Backdating with --day](#backdating-with---day)), so `lucid anchor add sober
@yesterday` works alongside a civil `YYYY-MM-DD`. `[note...]` is optional
trailing free text, joined with spaces; `--note-file <path>` (or `-` for stdin)
supplies it off the command line instead, so an unquoted `&` or `;` can never cut
it short.

Re-recording a `<label>` an **active** anchor already holds appends again under
**that anchor's id**, and **the latest record wins**: a typo fix and a re-date
are the same append-only operation, and the count then runs from the newest
date. This stays the **correction** path for every kind — a relapse on a quit is
an [`anchor slip`](#anchor-slip), not a re-date. Re-recording a label whose only
holder is a **sunset** anchor starts a **new** anchor with a new id, and the ack
says so — the retired run and the new one stay distinct in the ledger rather
than reading as one anchor that paused and resumed.

**`--kind <kind>`** (`milestone`, `quit`, `limit` or `habit`) records the same
definition plus the anchor's first `kind` event. A `limit` needs **both**
`--allowance N` and `--window D`, positive whole numbers read as "N use-days in
any D days" (`--allowance 4 --window 90` is 4 days in 90); a `habit` may take
`--window D` for its rolling rate (default 30); a `milestone` or a `quit` takes
neither. The `kind` event's day is the logical day you write it, not the anchor
date — for a habit that is the day its confirmations start, so a backdated habit
claims nothing before today unless you vouch for it with
[`anchor confirm --from`](#anchor-confirm). **Without `--kind` the verb is
exactly what it has always been** — a milestone, and no event is written.
`--kind` on a label an active anchor already holds is rejected: reclassify it
with [`anchor kind`](#anchor-kind) instead, so a date correction never changes a
kind as a side effect.

`add --kind` writes both files, in a fixed order (the `kind` event, then the
definition), so an interrupted write never shows a half-made anchor. If one is
ever interrupted, `lucid validate` names it and re-running the same command
finishes it.

Human-first prose ack by default:

```text
Anchor recorded: first-gate — 2026-03-01.
Anchor recorded: late-night-snacks — 2026-01-05, a limit of 4 days in 90. Saved as `anchorev_2026_03_02_a`.
Anchor recorded: morning-walk — 2026-01-05, a habit (30-day window); confirmations start 2026-03-02. Saved as `anchorev_2026_03_02_b`.
```

Under `--json` a plain `add` emits the recorded anchor
`{id, label, date, note, recorded_at}` (`recorded_at` is the append timestamp,
local TZ), byte-for-byte as before. With `--kind` it emits the same object plus
`kind` (the kind name), `receipt_id` (the `kind` event's id) and `event` (that
event, verbatim). An empty label or an unparseable date is rejected (prints the
fixed copy, exits `1`); missing arguments are a usage error (exit `2`).

`anchor add`'s positional date is the CLI's **two documented exceptions** to the
strict tier:

- **A future date is accepted** — an anchor may be a forward commitment, a date
  you count *toward* rather than only since. It is the one date surface with no
  future ceiling.
- **A partial date is rejected.** `lucid anchor add sober 2014` is a clean error
  explaining that a day count needs a real day: an anchor's whole output is a
  precise "days since" number, and deriving it from a guessed January 1st would
  report a confident wrong count. Use `YYYY-MM-DD` (or `@yesterday`) instead.

#### `anchor kind`

Reclassify an active anchor **in place** as a `milestone`, `quit`, `limit` or
`habit`. Its id, label and date are unchanged; one dated `kind` event is
appended, and `anchors.json` is untouched (one exception below). Changing a
limit's allowance or window is the same verb — the dated `kind` events *are* the
parameter history, and the current numbers read the latest one. The parameter
rules are `add --kind`'s: both `--allowance` and `--window` for a `limit`,
`--window` alone (default 30) for a `habit`, neither for a `milestone` or a
`quit`. `--note-file` records why, on the event.

Events are facts that outlive a kind change. Quit slips and limit uses are both
**use-days**, so a quit slip reads as a `slip`-intent use under `limit`, and a
limit's uses — planned or not — count as slips under `quit`. Each kind's math
reads only the facts it understands (`milestone` none, `quit` and `limit`
use-days, `habit` misses and confirms); the others stay on the record and come
back if you convert back. **No conversion makes a quit run longer than the
truth:** reclassifying to `quit` counts from the latest use-day when it is later
than the anchor's date, and then also appends a re-dated definition — the
exception — so an older `lucid` reading the same Ledger agrees. A recent planned
use can never hide inside a long quit run.

Reclassifying to `habit` starts its confirmations on the day you reclassify,
never the anchor date; after a change away and back, the later of that day and
the day after its last confirm. Every run writes one event, so re-recording
`habit` on an anchor that is already a habit moves its "became a habit" day to
today — days before that are claimed only with `confirm --from`.

```text
sobriety is now a quit — counting from 2026-01-01. Saved as `anchorev_2026_03_02_a`.
late-night-snacks is now a quit — counting from 2026-02-14, its latest use-day. Saved as `anchorev_2026_03_02_b`.
late-night-snacks is now a limit of 4 days in 90. Saved as `anchorev_2026_03_02_c`.
morning-walk is now a habit (30-day window); confirmations start 2026-03-02. Saved as `anchorev_2026_03_02_d`.
```

`--json` emits the event receipt, with `compat` when the reclassify re-dated.
Echo-and-confirm tier.

#### `anchor slip`

**`quit` anchors only.** Record a relapse, kept separate from a date correction:
the running count restarts from the slip day, while the **longest clean run**
and the **slip count** are kept. `--day` backdates it (default: the current
logical day); `--note-file` adds a note.

When the slip moves the quit's effective date — the later of its start and every
use-day on record (its slips, plus any uses logged while it was a limit), this
one included — `slip` also appends a re-dated definition to
`anchors.json`, written *before* the event, so neither this binary nor an older
one ever shows a run longer than the truth. A slip that does not move it (one
backdated behind a later slip, or on a day already counted) writes its event
alone; it can still change the longest run. Re-dating with
[`anchor add`](#anchor-add) stays the *correction* path, for a start date that
was simply wrong.

```text
Logged a slip on sobriety for 2026-04-01 as `anchorev_2026_04_02_a` — counting again from 2026-04-01 (longest 90 days, 1 slip).
```

`--json` emits the event receipt (with `compat` when it re-dated). Capture tier.

#### `anchor use`

**`limit` anchors only.** Log one use of the allowance with its **intent**:
exactly one of `--planned` (a deliberate, sanctioned use) or `--slip` (one you
did not mean to have). Neither or both is a usage error — the binary never
guesses an intent. `--day` backdates it (default: the current logical day);
`--note-file` adds a note.

A use spends allowance; **a planned use never resets or zeroes anything** — it
is spend, not failure, the same idea as the Engine's error budget. Several uses
on one day are **one use-day**: a limit counts frequency, not quantity. The ack
says where the allowance stands, and says so plainly when it is over:

```text
Logged a planned use of late-night-snacks for 2026-03-14 as `anchorev_2026_03_15_a` — 1 of 4 in the last 90 days.
Logged a slip use of late-night-snacks for 2026-03-20 as `anchorev_2026_03_20_a` — 5 of 4 in the last 90 days, over allowance.
```

`--json` emits the event receipt. Capture tier.

#### `anchor miss`

**`habit` anchors only.** Log a day the habit did not happen — the only thing a
habit logs as it happens. `--day` backdates it (default: the current logical
day); `--note-file` adds a note ("at a friend's place"). A miss **always wins**
over a confirm on the same day, so a miss remembered after a day was already
confirmed is still recorded and still counts.

One isolated miss means nothing: the signal is **never miss twice**, so only a
run of consecutive misses reaching `anchors.miss_alarm` (default 2) is called
out, in the ack and in [`metrics`](#metrics):

```text
Logged a miss on morning-walk for 2026-03-14 as `anchorev_2026_03_14_a`.
Logged a miss on morning-walk for 2026-03-15 as `anchorev_2026_03_15_a` — missed 2 days in a row.
```

`--json` emits the event receipt. Capture tier.

#### `anchor confirm`

Attest that a habit held on the days you have not logged a miss — the weekly
question that turns quiet days into **kept** days. Without it, an unlogged day
is **unaccounted, never kept**.

- **Which habits.** Each named `<label>` (all must be active habits; one that is
  not is a wrong-kind rejection), or with no labels **every active habit**. All
  named habits are checked before anything is written, and their confirms land
  in one write.
- **The through-day** is `--through <grammar>` (strict tier: a future or partial
  date is rejected), defaulting to **yesterday's logical day**, because today is
  not over.
- **The span starts** at the later of the day after the habit's last confirm and
  the day it **became** a habit (its latest `habit` `kind` event) — never the
  anchor date. So by default nothing before the cutover is claimed, and a
  skipped week heals itself: the next confirm covers the gap.
- **`--from <grammar>`** widens the start to an earlier stretch you actually
  vouch for. It is rejected before the anchor date or after the through-day.
- **What a span does.** Days in it with no logged miss count as kept; a miss
  inside it stays a miss.
- **An empty span writes nothing** for that habit (it is already confirmed
  through the through-day, or the through-day falls before it became a habit).
  With no active habits the command is an honest no-op.

The ack is one line per habit, in label order, naming the exact span confirmed
so whoever asked can say it back — or why nothing was written for it:

```text
evening-stretch: already confirmed through 2026-01-24; nothing written.
morning-walk: confirmed 2026-01-18–2026-01-24 as `anchorev_2026_01_25_a`.
piano-practice: nothing to confirm through 2026-01-24 — its confirmations start 2026-01-25; nothing written.
```

With no active habits the ack is `No active habits to confirm; nothing written.`

`--json` emits `{through, confirmed, already_confirmed}`: `through` is the
through-day used; `confirmed[]` holds one `{label, anchor_id, from, through,
receipt_id}` per habit with a non-empty span; `already_confirmed[]` holds one
`{label, anchor_id, last_confirmed}` per habit with an empty one (`last_confirmed`
is omitted for a habit never confirmed). Both arrays are always present, empty
when there is nothing to list. Echo-and-confirm tier — a confirm claims days as
kept.

#### `anchor void`

Correct a misheard or mistaken event without rewriting anything: `anchor void
<event-id>` appends a `void` naming it, the voided event drops out of all math,
and the history keeps both. `--reason-file` records why. A void corrects a
`slip`, `use`, `miss`, `confirm` or `graduate`. A **`kind` event is never
voidable** — the dated kind events are the parameter history — so a wrong kind
is corrected with [`anchor kind`](#anchor-kind).

Voiding a slip that had moved a quit's effective date also appends the
**restoring** definition record (the void first, then the record), so an older
`lucid` reads the corrected date too. Voiding a `graduate` leaves the plain
sunset in place, so the anchor reads as an ordinary retirement; that is the one
void a sunset anchor accepts.

```text
Voided `anchorev_2026_04_02_a` (a slip on sobriety, 2026-04-01) as `anchorev_2026_04_03_a` — it no longer counts; both records are kept. sobriety counts from 2026-01-01 again.
```

`--json` emits the event receipt (`event.target` is the voided id; `compat` is
the restoring record, when one was written). Echo-and-confirm tier.

#### `anchor sunset`

Retire an anchor from the counting surfaces **without deleting anything** — a
mistyped label, a duplicate, an abandoned gate. It appends one record mirroring
the anchor plus `state: "sunset"`, with the optional `[reason...]` (or
`--reason-file <path>`) carried in that record's `note`.

What changes: the anchor stops appearing in `lucid metrics` prose, leaves
`anchors[]` in `metrics --json`, and drops out of the witness report's
kind-aware watch-outs. What does not: the anchor stays in `history[]` in full,
and appears in `metrics --json` → `anchors_sunset[]` with the date it counted
from, so a retired anchor is never invisible — it just stops counting.

**`--graduated`** retires it as **graduated** — "this became who I am", which is
different from an abandoned sunset. It writes a `graduate` event, then the very
same plain sunset record (never a new state value, so an older `lucid` simply
shows an ordinary sunset), and the anchor appears in `metrics --json` →
`anchors_graduated[]` instead of `anchors_sunset[]`. Any kind can graduate;
[`metrics`](#metrics) surfaces a habit that is eligible (`graduation_eligible`),
and the decision is always yours.

```text
Anchor sunset: gate-30 — 2026-02-01. It no longer counts on the metrics surface; the record is kept.
Anchor graduated: morning-walk — 2026-01-05. It no longer counts on the metrics surface; the record is kept. Saved as `anchorev_2026_04_10_a`.
```

Under `--json` a plain sunset emits the appended record; with `--graduated` the
same object plus `receipt_id` (the `graduate` event's id) and `event` (that
event, verbatim). Echo-and-confirm tier.

Adding the label again later is supported and starts a new anchor under a new id
(see `anchor add` above). This is the supported way to correct the metrics
surface; hand-editing the store is not.

#### `anchor rename`

Change an active anchor's display name. Its id, date, note, kind, events and
running day count all carry forward, so a rename costs you nothing — it is one
more append whose label differs. Exactly two arguments: there is no trailing
reason, because nothing is being retired.

Renaming an anchor **recorded before ids existed** *adopts* it, in a single
write: a retired stub under the old name appears in `anchors_sunset[]` carrying
`id: "legacy:<old-label>"`, and the anchor continues under the new name with a
freshly minted id. That stub is documented behavior, not a caveat — it is how
the ledger stays honest about a name that is no longer in use, and it is what
every rename of a pre-id anchor will do.

#### `anchor backfill-ids`

Give every anchor **recorded before ids existed** a real, written
`anchor_YYYY_MM_DD_<slot>` id — so `anchor:<id>` linking, a kind, an event, and
any future reference have a durable target instead of the read-time
`legacy:<label>` identity. It works by **appending, never rewriting**: one
*adoption record* per legacy anchor, copying that anchor's label, date, note,
state, and `recorded_at` verbatim and adding the minted id (see
[`../mvp/engine-module.md`](../mvp/engine-module.md) §`anchors.json`). No stored
record is edited or removed.

This is an **explicit maintenance command, never automatic** — a silent write to
primary testimony on upgrade is exactly what Lucid does not do. It is safe to
re-run: once every legacy anchor is adopted it appends nothing. It is also the
remedy the event verbs name when they meet a pre-id anchor.

| Flag | Effect |
|------|--------|
| `--dry-run` | Print exactly what would be appended and write **nothing**. |

`--json` emits `{planned: [<anchor>...], written}`. **One visible consequence,
called out here rather than discovered later:** after the backfill,
`lucid metrics --json` publishes the **minted** id for an adopted anchor instead
of `legacy:<label>` (that synthetic id was read-time-only and never durable).

```sh
lucid anchor backfill-ids --dry-run
lucid anchor backfill-ids
```

#### Errors

Each rejection prints a fixed reason that names its remedy and ends "Nothing
was saved." — and appends nothing to either file. A problem visible on the
command line alone is a **usage error** (exit `2`): an unknown kind name,
`--allowance` or `--window` that is not a positive whole number or sits on a
kind that does not take it, or `anchor use` with neither or both of `--planned`
and `--slip`. Everything decided against the store — and an unreadable, future
or partial date, as for `anchor add` — exits `1`:

- **A label no anchor holds** — the error names the labels that *are* recorded,
  so the remedy is in the message rather than in a separate lookup:
  `no anchor named "gate-3" — recorded anchors: gate-30, sobriety`.
- **A label that is already sunset** — a retired anchor is history, not an
  editable record, and takes no new events. Add it again to start a new anchor
  under that name.
- **`rename` onto a label an active anchor already holds**, or onto the same
  label — at most one active anchor per label is what lets every verb take a
  bare label.
- **A wrong-kind event** — `slip` on anything but a quit, `use` on anything but a
  limit, `miss` or a named `confirm` on anything but a habit:
  `"sobriety" is a milestone, and a slip belongs to a quit — reclassify it as a quit first: lucid anchor kind sobriety quit`.
- **An event or reclassify on a pre-id anchor** — run
  `lucid anchor backfill-ids` first.
- **`add --kind` on a label an active anchor already holds** — reclassify it in
  place with `lucid anchor kind`.
- **A `void` of an unknown id, an already voided event, a `void`, or a `kind`
  event** — the last one names `anchor kind` as the fix.
- **A day before the anchor's start**, or a **`confirm --from`** before the
  anchor date or after the through-day.
- **A different change to an anchor with an unfinished two-file write** — retry
  the original command to finish it; `lucid validate` names it.

Renaming onto a label held only by a **sunset** anchor succeeds — that name is
free, exactly as it is for `add`. The full table, with each message, is
[`../mvp/error-states.md`](../mvp/error-states.md) §"Anchors".

```sh
lucid anchor add sobriety 2026-01-15 --kind quit
lucid anchor add gate-30 2026-02-01 cleared the first gate
lucid anchor add sobriety 2026-01-16    # correction — same anchor, latest wins
lucid anchor add late-night-snacks 2026-01-05 --kind limit --allowance 4 --window 90
lucid anchor add morning-walk 2026-01-05 --kind habit
lucid anchor kind late-night-snacks limit --allowance 3 --window 90   # a new allowance
lucid anchor slip sobriety --day @yesterday --note-file /tmp/slip-note.txt
lucid anchor use late-night-snacks --planned --note-file /tmp/use-note.txt
lucid anchor miss morning-walk --note-file /tmp/miss-note.txt
lucid anchor confirm                     # every active habit, through yesterday
lucid anchor confirm morning-walk --from 2026-01-05
lucid anchor void anchorev_2026_04_02_a --reason-file /tmp/void-reason.txt
lucid anchor sunset gate-30 mistyped label
lucid anchor sunset morning-walk --graduated
lucid anchor rename gate-30 gate-thirty
```

Read the running numbers with [`metrics`](#metrics) (`anchors[]` → `days_since`
plus the kind object), and the retired ones with `metrics --json`
(`anchors_sunset[]`, `anchors_graduated[]`).

### obs

```
lucid obs [kind] [value...] [--day <date>]
lucid obs void <obs-id>
```

Log a health/context observation micro-log. Deterministic, no LLM. The first
token is the kind (or a shorthand alias); the rest is the value text. Capture
never blocks — an unparseable head is kept verbatim on a partial path, and the
ack is inventory only (never a streak or score). A kind must be enabled in
`observations/config.json` first (default enabled: `pain`, `intake` (`ate`/
`drank`), `elimination` (`bm`), `mood`).

Common kinds and aliases: `pain`, `symptom`, `ate`/`drank` (intake), `bm`
(elimination), `mood`, `slept` (sleep), `med`, `measurement`, `where` (sticky
location).

`obs` is the one verb that carries **both** backdating tiers, because it accepts
a date two ways ([Backdating with --day](#backdating-with---day)):

| Flag | Effect |
|------|--------|
| `--day <date>` | The **strict** tier: an unreadable token or a future day is a clean error and nothing is captured. When `--day` and an inline `@`-token are both supplied, **the flag wins** and the inline token is still stripped from the note. |

The inline `@`-token in the prose stays **permissive** — capture is total (P10),
so an unrecognized token is left in the note as text and the observation is
written regardless. A colon-less four-digit token in prose is still a clock time
(`lucid obs ate eggs @2014` → today at 20:14), while `--day 2014` is the year.

Under `--json`, `obs` emits the `{receipt_id, logical_date}` receipt instead of
the prose ack (`receipt_id` is the observation's event id).

```sh
lucid obs pain 6 knee aching after the run
lucid obs bm 4
lucid obs ate eggs, toast, coffee @yesterday 19:30
lucid obs mood 4 restless
lucid obs ate eggs, toast --day @yesterday
lucid obs where Lisbon    # enable context.location first
lucid obs measurement weight 70.5 kg
lucid obs measurement bp-systolic 121 mmHg
```

`@`-backdating, `#tags`, and the full micro-log grammar are in
[`../observations.md`](../observations.md).

**Measurements.** `lucid obs measurement <metric> <value> <unit> [note]` logs one
numeric reading — a weight, a blood-pressure number, a lab value. The token order
is `metric value unit`, then an optional note: the unit is the third token, before
any note or `#tag` (a reading with no unit stops at the value). The value is kept
as typed, as text — `7.20` stays `7.20` — and so is the unit. Recommended stable
slugs are `weight`, `bp-systolic`, `bp-diastolic`, `resting-hr`, and lab slugs such
as `ldl-c` and `a1c`, so a series stays one series; a blood-pressure reading with a
pulse is three captures. Lucid does not enforce a metric vocabulary — any slug is
accepted, and reusing the one you already log under keeps a series whole. The
`measurement` kind is off by default; enable it in `observations/config.json`.
Readings project through [`lucid export measurements`](#export) and the clinician
packet's "Measurements in range" section; a wrong reading is corrected with
[`obs void`](#obs-void) and a re-log.

#### `obs void`

`lucid obs void <obs-id>` retracts one `measurement` reading without rewriting
anything: it appends a void naming the reading, and both records are kept. The
voided reading drops out of [`lucid export measurements`](#export) and the
packet's "Measurements in range" section; [`lucid day`](#day) shows both — the
reading on its own day, the void as a void on the day it was filed. A void is
only a retraction, never an overlay: there is no `obs amend`. To fix a wrong
value, unit, metric or day, void the reading, then re-log the right value with
`lucid obs measurement <metric> <value> <unit> --day @YYYY-MM-DD`.

- **No `--day`, no reason.** The void files under the current logical day — a
  correction is about now — and takes no reason text.
- **Measurement readings only.** `workout` and `memory` observations are
  corrected with [`lucid workout amend`](#workout) and
  [`lucid memory amend`](#memory); other kinds aren't voidable yet. A void
  can't itself be voided — to restore a reading, log it again.
- **Enable-gated.** A disabled `measurement` kind prints the enable hint and
  writes nothing (exit `0`), exactly like a disabled micro-log.
- **Echo-and-confirm tier.** A harness names the reading it will void (date,
  metric, value, unit), shows the command, and waits for a yes, as for
  [`anchor void`](#anchor-void) and [`contact void`](#contact).

The ack is inventory — the voided id, its day, and the void's own id, never the
value:

```text
Voided measurement `obs_2026_03_04_002` (2026-03-04) as `obs_2026_03_05_001` — it no longer counts in the measurement export or the packet; both records are kept.
```

`--json` emits the `{receipt_id, logical_date}` receipt for the void
(`receipt_id` is the void's own event id). Refused — non-zero exit, a `lucid obs
void:` reason on stderr, **nothing written**: an unknown id, an id that is itself
a void, an already-voided reading, a `workout` or `memory` id (the reason names
its `amend` verb), and any other kind. No id, a second id, or `--day` is a usage
error (exit `2`). Full table: [`../mvp/error-states.md`](../mvp/error-states.md)
Ov-1..Ov-7; the record: [`../mvp/data-model.md`](../mvp/data-model.md)
§"Measurement voids".

```sh
lucid obs void obs_2026_03_04_002
lucid obs measurement weight 70.3 kg --day @2026-03-04   # re-log the right value
```

### reframe

```
lucid reframe add <catch> <flip> [--day <date>]
lucid reframe list [--json]
lucid reframe surface [--json]
```

Keep and rotate your self-talk **reframes** — "when I catch myself saying
X, I say instead Y" (a *catch → flip* pair). Deterministic, no LLM, an
append-only record family under `~/.lucid/reframes/`, modeled on `obs`.
Full layer spec (schema, id format, append-only corrections, and the
surface-state rotation): [`../reframes.md`](../reframes.md).

- **`add <catch> <flip>`** appends one immutable entry and prints its
  receipt id (`reframe_<logical_date>_<seq>`). Both arguments are required
  and stored verbatim; an empty `catch` or `flip` is a usage error and
  nothing is written. `add` prints its receipt id as prose by default; under
  `--json` it emits the `{receipt_id, logical_date}` receipt.
- **`list`** reads the stored reframes (corrections folded, superseded
  entries omitted) and prints them; `--json` emits the structured list.
- **`surface`** returns **exactly one** reframe for the logical day and
  records that it was shown. Repeated calls **within the same logical day
  return the same pick** (idempotent, no advance); successive days rotate
  the **least-recently-surfaced** entry, unsurfaced entries first, ties
  broken by reframe id ascending. `--json` emits the single pick. This is
  the daily one-per-day source the morning surface reads.

Corrections are append-only: a refined pair is a new `add` whose entry
carries `refs.corrects` naming the id it supersedes — the old line stays
on disk, and the superseded entry drops out of `list` and `surface`.

`reframe add` carries the `--day` flag ([Backdating with --day](#backdating-with---day)),
the **strict** tier: `--day @yesterday` and `--day @YYYY-MM-DD` set the
entry's `logical_date`; an unreadable token or a future day is a clean
error and nothing is captured. `recorded_at` is always the real write time.

```sh
lucid reframe add "I can't do this" "I can learn this"
lucid reframe add "I always mess up" "I'm still practicing" --day @yesterday
lucid reframe list --json
lucid reframe surface
```

### focus

```
lucid focus add <text> [--success <criterion>] [--day <date>]
lucid focus list [--all] [--json]
lucid focus surface [--json]
lucid focus retire <id>
```

Keep and rotate your daily **focus** work-ons — a thing to work on, with an
optional success criterion for what "did it" looks like. Deterministic, no LLM,
an append-only record family under `~/.lucid/focus/`, modeled on `reframe`.
Full layer spec (schema, id format, active-vs-retired state, the append-only
retirement event, and the surface-state rotation):
[`../focus.md`](../focus.md).

- **`add <text>`** appends one immutable **active** entry and prints its receipt
  id (`focus_<logical_date>_<seq>`). `text` is required and stored verbatim; an
  empty `text` is a usage error and nothing is written. `--success <criterion>`
  is optional and stored verbatim — it is never synthesized. `add` prints its
  receipt id as prose by default; under `--json` it emits the
  `{receipt_id, logical_date}` receipt.
- **`list`** reads the stored focus items (retirement events folded, retired
  entries omitted) and prints the **active** items; `--all` (alias
  `--include-retired`) adds the retired ones as an audit view; `--json` emits
  the structured list, exposing each item's `id`.
- **`surface`** returns **exactly one active** focus for the logical day and
  records that it was shown. Repeated calls **within the same logical day return
  the same pick** (idempotent, no advance); successive days rotate the
  **least-recently-surfaced** active entry, unsurfaced entries first, ties
  broken by focus id ascending. `--json` emits the single pick. This is the
  daily one-per-day source the morning surface reads.
- **`retire <id>`** appends a retirement event moving that item to `retired` — it
  leaves `surface` and the default `list`, but stays in `list --all`. Retiring
  an unknown or already-retired id is a clean error and appends nothing. This is
  the audit-preserving deactivation a weekly KEEP/SWAP/ADD pass uses (a SWAP is
  a `retire` of the old + an `add` of the new), never a delete. Under `--json`,
  `retire` emits the `{receipt_id, logical_date}` receipt (the retirement
  event's id and day).

State is a fold, never a mutation: nothing is deleted or rewritten. To bring a
work-on back, `add` it again as a fresh active item; the retired original stays
in the audit view.

`focus add` carries the `--day` flag ([Backdating with --day](#backdating-with---day)),
the **strict** tier: `--day @yesterday` and `--day @YYYY-MM-DD` set the entry's
`logical_date`; an unreadable token or a future day is a clean error and nothing
is captured. `recorded_at` is always the real write time.

```sh
lucid focus add "Pause before reacting"
lucid focus add "Pause before reacting" --success "I noticed the urge and let it pass"
lucid focus add "Ask one clarifying question before starting" --day @yesterday
lucid focus list --json
lucid focus list --all
lucid focus surface
lucid focus retire focus_2026_08_20_001
```

### rep

```
lucid rep add <text> [--body-file <path>] [--solo <text> | --solo-file <path>] [--level N] [--day <date>]
lucid rep list [--all|--include-retired] [--json]
lucid rep surface [--json]
lucid rep retire <id>
```

Keep and rotate your daily **practice reps** — one concrete thing to try, with an
optional **solo** variant that works on a day with nobody around and an optional
**level** (your own label for how big a step it is). Deterministic, no LLM, an
append-only record family under `~/.lucid/reps/`, modeled on `focus`. Full layer
spec (schema, id format, active-vs-retired state, the append-only retirement
event, and the surface-state rotation): [`../reps.md`](../reps.md).

- **`add <text>`** appends one immutable **active** entry and prints its receipt
  id (`rep_<logical_date>_<seq>`). `text` is required and stored verbatim; an
  empty `text` is a usage error and nothing is written. `--solo <text>` is
  optional and stored verbatim — it is never synthesized. `--level N` is
  optional and must be a positive integer (no maximum, no meaning inside Lucid);
  omitted, the rep is stored unlevelled (`level: 0`), while a given `0` or
  negative level is a usage error and nothing is written. `add` prints its
  receipt id as prose by default; under `--json` it emits the
  `{receipt_id, logical_date}` receipt.
- **`list`** reads the stored reps (retirement events folded, retired entries
  omitted) and prints the **active** reps; `--all` (alias `--include-retired`)
  adds the retired ones as an audit view; `--json` emits the structured list,
  `{count, reps}`, exposing each rep's `id`.
- **`surface`** returns **exactly one active** rep for the logical day, together
  with its solo variant, and records that it was shown. Repeated calls **within
  the same logical day return the same pick** (idempotent, no advance);
  successive days rotate the **least-recently-surfaced** active entry,
  unsurfaced entries first, ties broken by rep id ascending — the rotation never
  reads `level`. The prose line is `<text> (level N) — Solo: <solo>`, omitting
  the parts that are unset; `--json` emits `{day, rep}`, with `rep` the full
  entry or `null` when there is nothing to surface. It never guesses whether the
  day is solo and never asks whether a rep was done. This is the daily
  one-per-day source a morning surface reads.
- **`retire <id>`** appends a retirement event moving that rep to `retired` — it
  leaves `surface` and the default `list`, but stays in `list --all`. Retiring
  an unknown or already-retired id is a clean error and appends nothing. This is
  the audit-preserving deactivation a weekly KEEP/SWAP/ADD pass uses (a SWAP is
  a `retire` of the old + an `add` of the new), never a delete. Under `--json`,
  `retire` emits the `{receipt_id, logical_date}` receipt (the retirement
  event's id and day).

Both free-text fields have a `--…-file` sibling — `--body-file <path>` for the
text and `--solo-file <path>` for the solo variant — that reads the field's value
from a file path, or from `-` (stdin). This keeps shell metacharacters and
multiline content off the command line, consistent with the other free-text
write verbs. An inline form and its file sibling are mutually exclusive for the
same field, an empty file is rejected, and only one field may read stdin in a
single call.

State is a fold, never a mutation: nothing is deleted or rewritten. To bring a
rep back, `add` it again as a fresh active rep; the retired original stays in
the audit view.

`rep add` carries the `--day` flag ([Backdating with --day](#backdating-with---day)),
the **strict** tier: `--day @yesterday` and `--day @YYYY-MM-DD` set the entry's
`logical_date`; an unreadable token or a future day is a clean error and nothing
is captured. `recorded_at` is always the real write time.

```sh
lucid rep add "Ask one question in a meeting you would normally sit through quietly"
lucid rep add "Ask one question in a meeting" --solo "Write the question down and send it afterward" --level 2
lucid rep add --body-file /tmp/rep.txt --solo-file /tmp/solo.txt --level 3
lucid rep add "Try one new route home" --day @yesterday
lucid rep list --json
lucid rep list --all
lucid rep surface
lucid rep retire rep_2026_08_20_001
```

### contact

```
lucid contact <subject...> [--via <call|text|video|in-person>] [--note <text> | --note-file <path>] [--day <date>] [--json]
lucid contact every <subject...> <window> [--json]
lucid contact pause <subject...> [--json]
lucid contact resume <subject...> [--json]
lucid contact retire <subject...> [--json]
lucid contact snooze <subject...> [--json]
lucid contact void <id> [--json]
lucid contact due [--wrap] [--all] [--json]
lucid contact daily [--dry-run | --deliver] [--json]
```

Keep in touch with the people who matter to you, inside a time frame you choose:
a per-person **check-in cadence**, a one-line capture for "we were in touch",
and a deterministic **due view** over Monday–Sunday weeks. Deterministic, no
LLM, an append-only record family under `~/.lucid/contacts/`, laid out like
`reps/`. It is a reminder for you and never a message to anyone else: Lucid
never contacts, messages or schedules anything with a person you track here.
The user guide is [`contact.md`](contact.md); the design record is
[ADR-0014](../adr/0014-contact-check-ins.md).

- **`contact <subject>`** — the bare form — records that you and this person
  were in touch on a logical day, and prints its receipt. It is a **capture**,
  like `obs`: it runs immediately, and `void` corrects a mistake. Contact in
  either direction counts; nothing asks who reached out, and no content is
  required.
  - `--via <call|text|video|in-person>` is optional. Any other value is a usage
    error (exit `2`) that lists the four, and nothing is written.
  - `--note <text>` or `--note-file <path>` (`-` reads stdin) adds one optional
    line, trimmed. The two are mutually exclusive, and a note with more than one
    line is refused.
  - `--day` backdates on the **strict** tier
    ([Backdating with --day](#backdating-with---day)): `--day @yesterday` and
    `--day @YYYY-MM-DD` set the event's `logical_date`; an unreadable token or a
    future day is a clean error and nothing is written. `recorded_at` is always
    the real write time.
  - Logging contact **never creates a person**: an unknown subject is refused
    (§P-4) with a pointer to `lucid person create <name>`. A person with no
    cadence can still be logged — the contact shows in `lucid person <name>` and
    has no effect on any list.
- **`every <subject> <window>`** sets a cadence, or changes the window of an
  existing one. The window is the **last** argument; everything before it is the
  subject. On a paused cadence it changes the window and stays paused.
- **`pause <subject>`** takes an **active** cadence off the lists and keeps its
  window; **`resume <subject>`** puts a **paused** one back;
  **`retire <subject>`** ends a live cadence (active or paused) and keeps its
  history. A transition from the wrong state — pausing a cadence that is not
  active, resuming one that is not paused, retiring with no live cadence — is
  refused and writes nothing.
- **`snooze <subject>`** keeps a person with an **active** cadence off the lists
  for the ISO week (Monday–Sunday) of the current logical day, leaving their
  window and anchor untouched: next Monday they appear where their window puts
  them. It takes no `--day`, so it can never reach into another week, and a
  second snooze in the same week is refused. It is a capture, like the bare form.
- **`void <id>`** corrects a `contact` or a `snooze` by its receipt id. A voided
  contact stops counting toward the window, a voided snooze stops hiding the
  person, and both records stay in the history. An unknown id, an
  already-voided event, a void, or a cadence event is refused — a cadence is
  corrected with `every`, `pause`, `resume` or `retire`, never voided.
- **`due`** is the read view and **`due --wrap`** the Sunday wrap, both below;
  **`--all`** brings dormant people back into either. A read appends nothing.
- **`daily`** previews — or, with `--deliver`, sends — the optional daily note,
  below. It appends nothing to the contact store.

State is a fold, never a mutation: every write appends one event and nothing is
rewritten. Events follow `person merge` redirects at read time, so a cadence, a
contact or a snooze recorded before a merge stays with the merged person.

**The window grammar.** `Nd` or `Nw`, a whole number N ≥ 1 of days or weeks.
`28d` and `4w` are the same 28-day window; the form as typed is kept for display
(`every 4 weeks`, `every 28 days`, `every week`, `every day`). Zero, negative,
fractional, unit-less or unreadable input (`0d`, `-2w`, `1.5w`, `4`,
`four weeks`) is a usage error that carries the grammar —
`a window is Nd or Nw — a whole number ≥ 1 of days or weeks, e.g. 28d or 4w` —
and nothing is written.

**Where the window starts.** A window closes N days after its **anchor**:

- On a first set, or a set after `retire`, the anchor is the most recent
  non-voided contact, or the day the cadence was set when no contact exists. A
  new `4w` with nothing logged first comes due four weeks later.
- A backdated contact logged after the set moves the anchor to that day, and any
  later contact moves it forward.
- `resume` anchors on the later of the last contact and the resume day, so a
  pause never puts someone straight past their window.
- Changing the window with `every` keeps the anchor.
- An old contact logged before a first set can put someone straight into "Still
  open from before". That is honest, and the `every` ack says so
  (`… — open now; they'll be on Monday's list`).

The close date is the anchor plus the window in civil-date arithmetic, so a DST
change never shifts it. A voided contact drops out, and the anchor falls back to
the next rule that applies.

**Receipts.** Every write gets its own id, `contact_YYYY_MM_DD_<slot>`: the
event's logical day plus the anchor-event slot grammar (`a`, `b`, … `z`, `aa`),
so the first event filed under 2026-10-29 is `contact_2026_10_29_a`, and a
backdated contact takes its own day's id. The prose ack is inventory-only and
names the receipt:

```text
Logged contact with Sam Rivera on 2026-10-29 (contact_2026_10_29_a).
```

Under `--json` every write emits one shared receipt shape, extending the global
`{receipt_id, logical_date}` receipt:

```json
{
  "receipt_id": "contact_2026_10_28_a",
  "logical_date": "2026-10-28",
  "person_key": "person_s-river",
  "event": {"id": "contact_2026_10_28_a", "schema": 1, "type": "contact",
            "person_key": "person_s-river", "logical_date": "2026-10-28",
            "recorded_at": "2026-10-29T08:15:00-04:00", "source": "contact",
            "via": "call", "note": ""}
}
```

| Field | Meaning |
|-------|---------|
| `receipt_id` | The event's id — the receipt to echo back. |
| `logical_date` | The day the event is about: the `--day` of a backdated contact, otherwise the current logical day. |
| `person_key` | The canonical key the subject resolved to. |
| `event` | The stored event, verbatim. `type` is `cadence`, `contact`, `snooze` or `void`, with its type's own fields: `action` (`set`, `pause`, `resume` or `retire`) on a cadence event, plus `window` and `window_days` on a `set`; `via` and `note` on a contact (each `""` when unset); `refs.voids` on a void. The record has no direction, initiator, content, score or streak field. |

**The due view.** `lucid contact due` groups people against the ISO
Monday–Sunday week of the current logical day (the 04:00 rollover applies).
Only people with an **active** cadence, not snoozed this week, not off-limits
and not dormant are grouped (`--all` includes dormant people):

| Group | `--json` key | The window closes… |
|-------|--------------|--------------------|
| Due this week | `due_this_week` | this Monday through this Sunday |
| Still open from before | `still_open` | before this Monday |
| Coming up next week | `coming_up` | next Monday through next Sunday |

A window that closes later than next Sunday is not shown. Each group is ordered
by close date, then case-folded display name, then `person_key`. Each line shows
the cadence and the last contact, and never a count of days:
`Sam Rivera (every 4 weeks), last caught up Sep 28`, or `not logged yet` when
nothing is logged; the year is added only when the last contact fell in another
year (`last caught up Dec 30, 2025`). The human form opens with the week
(`Week of Nov 2 – Nov 8`), then the sections `Due this week`,
`Still open from before`, `Coming up next week` and `Birthdays this week`, each
line prefixed `- `, with empty sections left out. With no active cadences at all
it reads `No check-in cadences yet — set one with lucid contact every <name> 4w.`;
with nobody in the three groups it reads `Nobody's due this week.`, and
birthdays are still listed.

**Birthdays.** Anyone with a `dob` who is not off-limits or dormant — cadence
or not, snoozed or paused — shows in the birthdays block when their birthday falls this
Monday–Sunday. A Feb 29 `dob` is observed on Feb 28 in non-leap years, and a
week that crosses New Year works. Birthdays show in the due view and the Monday
post, never in the wrap.

**`--json`** is byte-deterministic for a given Ledger and day:

```json
{
  "day": "2026-11-04",
  "week": "2026-W45",
  "week_start": "2026-11-02",
  "week_end": "2026-11-08",
  "wrap": false,
  "due_this_week": [
    {"person_key": "person_s-river", "display_name": "Sam Rivera",
     "cadence": "4w", "cadence_days": 28,
     "last_contact": "2026-10-08", "window_closes": "2026-11-05"}
  ],
  "still_open": [],
  "coming_up": [],
  "birthdays": [
    {"person_key": "person_j-lantern", "display_name": "Jordan Lee",
     "date": "2026-11-04"}
  ]
}
```

| Field | Meaning |
|-------|---------|
| `day` | The current logical day. |
| `week` · `week_start` · `week_end` | The ISO week label, and its Monday and Sunday. |
| `wrap` | `true` under `--wrap`, else `false`. |
| `due_this_week` · `still_open` · `coming_up` | The three groups. Each row is `{person_key, display_name, cadence, cadence_days, last_contact, window_closes}`: `cadence` is the window as typed, `last_contact` the last non-voided contact day or `null`, and `window_closes` a date — the ordering key, never a count. |
| `birthdays` | `{person_key, display_name, date}` rows, `date` being the day the birthday is observed this week; ordered by date, then name. |

Arrays are never `null`; an empty group is `[]`.

**`--all` — dormant people too.** A [dormant](#person-dormant) person is left out
of the groups and the birthdays block by default. `due --all` (and `due --wrap
--all`) puts them back where their cadence and birthday place them, each line
ending ` (dormant)` — `- Sam (every 4 weeks), last caught up Oct 8 (dormant)`,
`- Sam — Wed Nov 4 (dormant)` — and under `--json` each of their rows carries
`"dormant": true`, a key left out for everyone else. Without `--all` the view is
byte-identical to a Ledger with no dormant people. The Monday post has no such
flag: it always leaves dormant people out.

**The Sunday wrap.** `due --wrap` is the due view with only the two lists, "Due
this week" and "Still open from before". It leaves out "Coming up next week" and
birthdays (under `--json`, `wrap` is `true` and the `coming_up` and `birthdays`
keys are absent), and it is computed fresh on every call — there is no stored
Monday snapshot. Its human form opens
`Still open this week — no pressure; anyone here rolls into Monday's list.`, and
reads `Nobody's still open this week.` when both lists are empty. A harness's
existing Sunday pass can read `lucid contact due --wrap --json` and fold it into
a message it already sends; Lucid itself adds no Sunday post. Anyone left
unchecked rolls into next Monday's "Still open from before" on their own.

**The Monday post.** The same two lists, plus the week's birthdays, can be
posted once a week to your own channel by the contact weekly node inside
[`scheduler run`](#scheduler-run). It is config-gated and ships off
(`contact_weekly.enabled: false`; Monday `09:00` by default), renders a fixed
template with no model call, posts nothing on an empty week, and never addresses
anyone but you. Setup and the exact template:
[`contact.md`](contact.md#turning-the-monday-post-on).

**The daily note.** `lucid contact daily` previews — or, with `--deliver`, sends
— the optional **daily note** that the contact daily node posts each morning
inside [`scheduler run`](#scheduler-run). It is config-gated and ships off
(`contact_daily.enabled: false`; `07:30` by default), renders fixed copy with no
model call, and never addresses anyone but you
([`contact.md`](contact.md#the-daily-note),
[ADR-0017](../adr/0017-scheduled-nudges.md) §3). It reads the same due view as
the Monday post — never `--all`, so off-limits and dormant people never appear —
and renders, in order, with a blank line between sections and empty sections
left out:

1. `🎂 Birthday today: `, the names whose birthday is observed **today** joined
   by `, `, then ` — a good day to reach out.` A birthday later this week is left
   to the Monday post.
2. `**Still open from before**`, then one `- ` line per person.
3. `**Due this week**`, then one `- ` line per person.

Each person line is the due view's line form
(`- Sam Rivera (every 4 weeks), last caught up Sep 28`), and there is no opening
line. The note is capped at 1900 characters on a line boundary, ending
`…plus more in lucid contact due.` An empty day — no birthday today and nobody
in either list — sends exactly
`Nobody on your check-in list needs you today — all clear.` when
`contact_daily.all_clear` is `true`; with `false` (the default) it sends nothing:
a `nothing-due` skip, with no message and no alert.

The verb runs the scheduled fire's decisions now. The occurrence is the most
recent `contact_daily.time` at or before now; its logical date is `date` below.
Past **6 hours** after that mark the note is skipped `past-cutoff`. It is a
**dry run** by default: it prints the note, or `skipped: <reason>`, and sends
nothing, writes no receipt and never reads the channel. `--deliver` posts
through the scheduled path — the same window, the same read-back-verified
per-day receipt (`contacts/daily_receipt.json`), the same alerts — so a second
`--deliver` the same day is skipped `already-delivered`; use it only in place of
a day's scheduled note; it prints the posted note, then
`(delivered — message <id>)`. `--dry-run` and `--deliver` are mutually exclusive.
With `contact_daily.enabled` false it warns on stderr that the scheduler will not
send the note.

Under `--json` it emits one object, in both modes:

```json
{"date": "2026-11-04", "would_send": true, "skip_reason": "",
 "text": "🎂 Birthday today: Jordan Lee — a good day to reach out.\n\n**Due this week**\n- Sam Rivera (every 4 weeks), last caught up Oct 8"}
```

| Field | Meaning |
|-------|---------|
| `date` | The occurrence's logical date, `YYYY-MM-DD`. |
| `would_send` | `true` when the note would send (dry run) or was sent (`--deliver`); `false` on a skip. An all-clear day with `all_clear` on is a send. |
| `skip_reason` | `""` when it sends; otherwise `nothing-due`, `past-cutoff`, or — under `--deliver` only — `already-delivered`. |
| `text` | The note exactly as it would be posted; `""` on a skip. |

| Exit | Meaning |
|------|---------|
| `0` | It ran — whether the note would send, was sent, or was skipped. A skip is not an error. |
| `1` | A runtime error, reported on stderr: the check-in lists could not be read (nothing is sent); under `--deliver`, also a failed send, read-back or receipt write, each alerted to the user channel as a scheduled fire would be. A dry run never alerts. |
| `2` | A usage error: `--dry-run` with `--deliver`, or an argument. |

Every failure and its exact alert copy is in
[`../mvp/error-states.md`](../mvp/error-states.md) §"Scheduled nudges".

**Off-limits people** can still be written about — a contact, a cadence and a
snooze for them are your own record — but they never appear in the due view, the
birthdays block, the Monday post or the wrap. **Dormant people** can be written
about too, and leave the same lists unless `--all` is passed (the Monday post
never shows them). The witness report never reads contact data.

**Resolving a subject.** Every contact verb resolves its subject to **who it
means now** ([Resolving a subject](#resolving-a-subject)): an exact `person_key`
wins (redirect tombstones followed forward), then the form's active claimant,
then the one active person whose `display_name`/`aka[]` is the form — a dormant
person never beats an active one. No match is refused with the
`lucid person create` pointer (§P-4), more than one is refused naming the
candidate keys (§P-5), and the verb never guesses. A multi-word subject joins
into one name.

The subcommand names shadow a person with the same literal name — reach such a person by their `person_key`.
`every`, `pause`, `resume`, `retire`, `snooze`, `void`, `due` and `daily` always
run the subcommand, so `lucid contact due` is always the due view and
`lucid contact daily` always the daily note — the same rule
[`person`](#a-subcommand-shadows-a-literal-name) follows.

**Errors.** Every refusal is decided before any append, writes nothing, and ends
"Nothing was saved."; the exact copy is rows Ct-1 to Ct-11 of
[`../mvp/error-states.md`](../mvp/error-states.md#contact-check-ins-deterministic-agent-free).
An invalid window, `--via` or note is a usage error (exit `2`); every other
refusal also exits non-zero.

```sh
lucid contact every Sam Rivera 4w
lucid contact Sam Rivera --day 2026-10-12        # record a real last contact
lucid contact Sam Rivera --via call
lucid contact Alex Kim --via text --note-file /tmp/note.txt
lucid contact Jordan Lee --day @yesterday --json
lucid contact snooze Alex Kim
lucid contact void contact_2026_10_29_a
lucid contact pause Jordan Lee
lucid contact resume Jordan Lee
lucid contact retire Casey Park
lucid contact due
lucid contact due --json
lucid contact due --wrap --json
lucid contact due --all
lucid contact daily                # what would today's daily note say?
lucid contact daily --json
```

### retro

```
lucid retro park <item> [--source <value>] [--day <date>] [--json]
lucid retro list [--all] [--resolved] [--json]
lucid retro show <R-NNN> [--json]
lucid retro resolve <R-NNN> <resolution> [--json]
lucid retro defer <R-NNN> <reason> [--json]
```

Keep the **retro parking lot** — the `R-NNN` queue of things parked to revisit
at the weekly Retro or a Gate ("park this for Sunday"). Deterministic, no LLM, an
append-only record family under `~/.lucid/retro/`, modeled on `focus`. Its whole
purpose is audit: `park` always returns a real id (or fails loudly) so an agent
can echo it back, and nothing is ever deleted — items are `resolve`d or `defer`red
by appending, and stay in the Ledger. Full layer spec (schema, the split between
the `R-NNN` item id and the per-write `retro_event_…` receipt, the open/resolved/
deferred fold, and the hidden import path): [`../retro.md`](../retro.md).

- **`park <item>`** appends a `park` event, **mints the next global-monotonic
  `R-NNN`**, and prints **both** the `R-NNN` and the write's receipt id
  (`retro_event_<logical_date>_<seq>`) — the echo an agent quotes back
  (`parked as R-012`). `item` is required and stored **verbatim**; an empty `item`
  is a usage error and nothing is written. `--source <value>` sets the provenance
  verbatim (default `retro`); it is never synthesized.
- **`list`** folds the events into current items and prints them **ascending by
  `R-NNN`**. The **default view shows open AND deferred** items (so the Sunday
  walk never loses a deferred item); `--all` adds the resolved audit trail after
  them, `--resolved` shows only the resolved trail. `--json` emits the structured
  list, exposing each item's `id`.
- **`show <R-NNN>`** displays a single item with **all** folded fields — `id`,
  parked-date, source, item text, status, resolution, resolved-date, and
  defer-reason. `--json` emits it as a structured object; an unknown id is a clean
  error.
- **`resolve <R-NNN> <resolution>`** appends a `resolve` event that records the
  resolution + resolved-date and moves the item to `resolved` — **it never
  deletes**; the original `park` line stays byte-identical and the item appears
  under `list --resolved` / `list --all`. Both arguments are required.
- **`defer <R-NNN> <reason>`** appends a `defer` event that moves the item to the
  first-class **`deferred`** status with a `defer-reason` — and it **stays visible
  in the default `list`**, a conscious not-now rather than a disappearance.

Both transitions **reference** the affected `R-NNN` without consuming a new id
(the parked-item counter never advances on a resolve/defer) and each mints its
own fresh receipt, so the acknowledgment names the affected `R-NNN` alongside the
write's `retro_event_…` receipt. State is a fold, never a mutation: nothing is
rewritten or deleted, and resolving or deferring an unknown id is a clean error
that appends nothing. (A hidden one-time `import` verb reproduces an existing
queue with explicit ids and backdated dates for the initial cutover; it is not an
everyday subcommand — see [`../retro.md`](../retro.md) §6.)

`retro park` carries the `--day` flag ([Backdating with --day](#backdating-with---day)),
the **strict** tier: `--day @yesterday` and `--day @YYYY-MM-DD` set the item's
parked date (the event's `logical_date`); an unreadable token or a future day is a
clean error and nothing is captured. `recorded_at` is always the real write time.

```sh
lucid retro park "Revisit whether the Sunday walk should open with the deferred items"
lucid retro park "Try a shorter Gate cadence next quarter" --source chat
lucid retro park "Experiment with a two-column layout for the weekly notes" --day @yesterday
lucid retro list
lucid retro list --all --json
lucid retro show R-001
lucid retro resolve R-001 "Adopted it — the Sunday walk now opens with deferred items"
lucid retro defer R-014 "Someday — revisit after the quarter closes"
```

### gratitude

```
lucid gratitude add <thing> [--into <id> | --new] [--person <subject>] [--day <date>] [--body-file <path>] [--json]
lucid gratitude add <thing> --count <N> --first <date> --last <date> [--json]
lucid gratitude list [--json]
lucid gratitude merge <src> <dst> [--json]
lucid gratitude import <thing> --count <N> --first <date> --last <date> [--json]
lucid gratitude reconcile [--apply] [--json]
lucid gratitude thank <id> --person <subject> [--day <date>] [--json]
```

Keep a running **gratitude tally** — the count of things you return to
gratitude for ("grateful for my morning coffee ×15") — as an append-only
**registry** kind under `~/.lucid/registries/gratitude/`, reusing the same
salted-key identity and append-and-redirect merge as `injury`/`pet`/`person`.
The verbatim nightly gratitude itself is a separate, unchanged `lucid log`
(`#gratitude`) — this verb only tallies. Every path is deterministic and
model-free **except** the optional tier-3 by-meaning match on `add` (and its
advisory use in `reconcile`), which reaches a model only through the provider
seam, is off until you opt in, and degrades to the deterministic tiers when no
model is available. Full layer spec (schema, the typed
occurrence/seed/merge/expressed history, the derived Count/First/Last, the three
match tiers, confidence bands, and outward expression):
[`../gratitude.md`](../gratitude.md).

- **`add <thing>`** tallies one occurrence and prints the write's receipt id
  (`grat_<logical_date>_<seq>`). Which entry it lands on is decided by up to
  three **match tiers**, cheapest first ([`../gratitude.md`](../gratitude.md)
  §7): **tier 1** — the canonical key from the normalized phrase (two phrasings
  that normalize equal are the same entry; v1 behavior, output unchanged);
  **tier 2** — a deterministic normalized-token match (case, punctuation,
  stopwords, light stemming) against every live entry's `display_name` and
  `aka[]`; **tier 3** — only when tiers 1–2 are not confident, the optional
  by-meaning judge (matching "my bike" to a stored "the two wheels that carry me
  to work", which share no words). The result falls in one of three
  **confidence bands**:
  - **High** — the best candidate clears the tier's high cutoff **and** beats
    the runner-up by the configured margin: the entry is **bumped
    automatically**, the new wording joins its `aka[]`, the occurrence records
    `match_tier` / `match_score`, and the ack says it matched by meaning.
  - **Low** — nothing close: a **new entry** is created.
  - **Ambiguous** — a near-tie, or a plausible-but-unconfident match: never
    silently merged, never silently created. On a terminal, `add` asks *"Did you
    mean to bump `<id>`: `<thing>`?"* on stderr (bump it / start a new entry /
    pick another candidate / cancel — a cancel writes nothing and exits `1`).
    **Non-interactive or `--json`, it refuses and defers:**
    writes nothing, **exits `1`**, and returns the suggestion (candidate ids,
    wordings, scores, band) — resolve it by re-running with `--into <id>` or
    `--new`. Interactive means stdin is a terminal and `--json` is unset, so
    `--body-file -` is always non-interactive.

  With tier 3 disabled or its model unreachable, timing out, or answering
  garbage, `add` completes on tiers 1–2 alone — exit `0` when it writes — and
  says so (a stderr note; `"tier3": "unavailable"` under `--json`). `gratitude
  add` **already emits JSON** under `--json` — its own `receipt` / `id` /
  `thing` / `count` / `first` / `last` / `created` keys, unchanged; the matching
  work adds only optional keys (below).
- **`add <thing> --into <id>`** bumps a **specific** entry by its stable id
  (`gratitude_<slug>`, shown by `list`) regardless of tonight's wording — the
  manual override, and how a non-interactive caller accepts a suggestion. No
  matching runs. The new wording is recorded into the entry's `aka[]`; the
  canonical key is unchanged. An `<id>` that resolves to no live entry is a
  clean error and appends nothing.
- **`add <thing> --new`** starts a new entry — how a caller answers "no, this
  is something else" to a suggestion. Tiers 2–3 are skipped; tier 1 still
  applies (a phrase that normalizes equal to a live entry's canonical key *is*
  that entry). `--new` cannot be combined with `--into` or `--count`.
- **`add <thing> --person <subject>`** also links the entry the occurrence lands
  on to a person (link-only: no "expressed" record, no extra tally effect). The
  subject resolves to who the name means now
  ([Resolving a subject](#resolving-a-subject)) and is validated **before**
  anything is written — no match or several matches writes nothing. It cannot
  be combined with the `--count` seed.
- **`list`** folds each live entry's Count/First/Last and prints the tally
  **sorted by count then recency**, each row showing its **stable id** for
  `--into` / `merge` / `thank` targeting, plus any linked people and when you
  last told them. Below the tally it may offer up to three gentle *"You might
  tell …"* lines — a linked person you have not told since the entry last came
  up. Never a count, percentage, streak, quota, backlog, or escalation, and
  never an off-limits person. `--json` emits the structured tally (below).
- **`merge <src> <dst>`** folds `<src>`'s whole count, first/last span, and
  last-expressed dates into `<dst>` (a `merge` event on `<dst>`, `aka[]` and
  linked people absorbed) and rewrites `<src>` as a **redirect tombstone**
  (`redirect_to: <dst>`) — omitted from the active `list` and from matching,
  but auditably kept, never deleted. Single-hop, no cycles (the `person merge`
  invariant). This repairs an accidental duplicate without hand-editing
  storage.
- **`import <thing> --count N --first <date> --last <date>`** (and the
  equivalent `add --count …`) is the **one-time migration** path: it writes one
  entry carrying a single `seed` event with the explicit Count/First/Last and
  **fabricates no per-occurrence dates** — distinct from the nightly `add`,
  which records one dated occurrence. It resolves by canonical key only (no
  tier 2 or 3). **`import` is not idempotent** (re-running double-counts): a
  migration is a single pass, and a retry restores the pre-migration
  `lucid backup` first.
- **`reconcile`** scans the live tally for likely duplicates and **proposes**
  folds — **dry-run by default**, writing nothing. A tier-2 pair in the High band
  (each entry the other's clear best match by wording) is marked **fold**;
  Ambiguous tier-2 pairs and every tier-3 (by-meaning) pair are marked **look**
  — advisory, shown with the exact `lucid gratitude merge` command. Each entry
  appears in at most one proposal per run; the lower-count entry folds into the
  higher. **`--apply`** is the explicit confirmation: it folds exactly the pairs
  the dry run marks fold, through the ordinary `merge` path, one receipt per
  fold; it never applies an advisory pair and never consults the model. Take a
  `lucid backup` first — restoring it (`lucid restore --in <file> --force`) is
  how a wrong fold is undone.
- **`thank <id> --person <subject>`** records that you told a person you were
  grateful: it links the person onto the entry (if not already linked) and
  appends an **`expressed`** event with its own receipt. It is
  **tally-neutral** — Count/First/Last do not move. The subject is resolved and
  validated before anything is written, like `add --person`; linking an
  off-limits person is allowed (it is your private record) but reminders never
  name them. Lucid sends nothing — you do the telling.

Every mutation (`add` however it matched, `add --into`, `add --new`, `merge`,
`import`, each `reconcile --apply` fold, `thank`) appends one event and returns
**that event's** receipt id — distinct from the stable entry id, so two writes
to the same entry return two different receipts. A wrong automatic bump is
corrected with `--into` the right entry; the mis-landed occurrence stays in the
wrong entry's history, visibly attributed by its `match_tier`
([`../gratitude.md`](../gratitude.md) §7.8).

`gratitude add` and `gratitude thank` carry the `--day` flag
([Backdating with --day](#backdating-with---day)), the **strict** tier:
`--day @yesterday` and `--day @YYYY-MM-DD` set the event's logical date (on
`add`, the occurrence's date and so the entry's derived last-date; on `thank`,
when you told them); an unreadable token or a future day is a clean error and
nothing is captured. The event's write time is always the real `at`.

**`--json` shapes** (snake_case; stdout carries JSON only):

- **`add`** (a write): `{receipt, id, thing, count, first, last, created}` as
  before, plus — only when they apply — `match_tier` and `match_score` (an
  automatic tier-2/3 bump), `person_key` (`--person`), and `tier3` (`used`,
  `disabled`, `unavailable`, or `off_limits`; omitted when tier 3 was not
  needed).
- **`add`** (ambiguous band, exit `1`, nothing written): `{status:
  "suggestion", thing, band: "ambiguous", match_tier, candidates: [{id, thing,
  score}], resolve: ["--into <id>", "--new"], saved: false}` plus `tier3` —
  at most three candidates, best first.
- **`list`**: `{count, entries: [{id, thing, aka, count, first, last, people:
  [{person_key, display_name, off_limits, last_expressed}]}], reminders:
  [{person_key, display_name, entry_id, thing}]}` — `people` and `reminders`
  are arrays, never null; `last_expressed` is `""` when never expressed.
- **`reconcile`**: `{proposals: [{source, source_thing, target, target_thing,
  score, match_tier, band, will_apply, command}], tier3, applied: [{receipt,
  source, target}]}` — `proposals` and `applied` are arrays, never null;
  `applied` is `[]` on a dry run; `tier3` is omitted when the model was not
  consulted (every `--apply`).
- **`thank`**: `{receipt, id, thing, count, person_key, date}` — `count` is
  shown unchanged, since expressing gratitude never moves the tally.

The tier-3 judge is sent **only** the new phrase and the candidate entries'
wordings — no ids, counts, dates, people, or journal text. Tier 3 is **off**
until `gratitude.match.tier3_enabled` is set, so out of the box nothing leaves
the machine. Its default judge is `claude_cli` with `sonnet` (the configuration
that cleared the trust gate), so enabling it sends that minimal payload to the
hosted model; `gratitude.match.tier3_backend: "ollama"` keeps it local.
The cutoffs, margins, and tier-3 backend/model are `gratitude.match` settings in
`lucid.json` ([`../mvp/data-model.md`](../mvp/data-model.md) §"`lucid.json`").

```sh
lucid gratitude add "my morning coffee"
lucid gratitude add "clean drinking water"
lucid gratitude add "my house" --into gratitude_a-river
lucid gratitude add "the walk home" --new
lucid gratitude add "coffee with Sam on the porch" --person person_a-river
lucid gratitude add "a walk outside" --day @yesterday
lucid gratitude list --json
lucid gratitude merge gratitude_b-stone gratitude_a-river
lucid gratitude import "clean drinking water" --count 22 --first 2025-11-02 --last 2026-08-20
lucid gratitude reconcile
lucid gratitude reconcile --apply --json
lucid gratitude thank gratitude_a-river --person person_a-river
lucid gratitude thank gratitude_a-river --person "Sam Rivera" --day @yesterday
```

### wheel

```
lucid wheel add --health <1-10> --romance <1-10> --friends <1-10> --career <1-10>
                --finances <1-10> --growth <1-10> --fun <1-10> --environment <1-10>
                --contribution <1-10>
                [--note <pillar>=<text>]... [--suggested <pillar>=<1-10>]...
                [--vision-reviewed] [--vision-reflection <text> | --vision-reflection-file <path>]
                [--month <YYYY-MM>] [--json]
lucid wheel add --input <path> [--json]
lucid wheel show [--month <YYYY-MM>] [--json]
lucid wheel list [--json]
```

Keep a monthly **Wheel of Life** — your own 1–10 rating of nine life pillars
(health, romance/partner, friends & family, career/work, finances, personal
growth, fun/recreation, environment, contribution), read back as a
month-over-month trend. The nine are **pillar set 2**; months recorded before it read in their
own set, exactly as stored. An append-only **registry** kind under `~/.lucid/registries/wheel/`, one
file per calendar month keyed `wheel_YYYY-MM`. An inventory of balance, never a
scorecard: no balance score, average, streak, or target. Deterministic and
agent-free — no model in any path, so every subcommand completes with no
provider and no companion. Full layer spec (the pillars and their definitions,
the 1–10 scale, the snapshot schema, the `suggested` calibration field, the
vision reflection, and the trend view): [`../wheel.md`](../wheel.md).

- **`add`** records one month's whole wheel as one `snapshot` and prints the
  write's receipt id (`wheel_YYYY_MM_<seq>`), then echoes the nine stored
  ratings. **All nine rating flags are required**, each an integer **1–10** —
  the wheel's own scale, not the 1–5 capacity or 1–7 Bristol scale. A missing,
  out-of-range, or non-integer rating is a clean error and nothing is written;
  a rating is never defaulted, inferred, or filled in.
  - The retired `relationships` pillar was split into `romance` and `friends`
    in pillar set 2: naming it as a flag, a `--note`/`--suggested` pillar, or an
    `--input` key is refused with
    `relationships was split into romance and friends in pillar set 2; rate both`
    and nothing is written, while older months still show it as recorded.
  - `--note <pillar>=<text>` (repeatable) stores a pillar's optional one-line
    "why" verbatim.
  - `--suggested <pillar>=<1-10>` (repeatable) stores a pillar's optional
    **calibration** value — a companion's read of the month's evidence — in a
    field kept separate from your rating. It is accepted only alongside all
    nine ratings, is never the score, never shown in human output, and never
    folded into the trend.
  - `--vision-reviewed` records the monthly vision re-read;
    `--vision-reflection <text>` / `--vision-reflection-file <path>` (`-` for
    stdin; mutually exclusive) store a short reflection verbatim and imply
    `--vision-reviewed`. The wheel stores no link to any vision document.
  - `--month <YYYY-MM>` names the month (default: the month of the current
    logical day, 04:00 rollover); a malformed or future month is a clean error.
  - `--input <path>` (`-` for stdin) reads the whole wheel from a strict JSON
    document instead (`{month?, pillars: {<key>: {score, note?, suggested?}},
    vision_reviewed?, vision_reflection?}`) — the structured path a companion
    uses to keep notes off the command line. It excludes every other `add` flag
    but `--json` (so the document carries its own `month`); a `pillar_set` key
    is refused as unknown, because new wheels always record the current set.

  **Same month again = amend by append.** A second `add` for a month appends
  another snapshot, which wins on read (latest-wins); the earlier snapshot and
  its receipt stay on disk, and nothing is mutated. The ack says so.
- **`show`** renders one month — the most recent by default, or `--month
  <YYYY-MM>` — against the most recent prior stored month: one `label: N (±d)
  <sparkline>` line per pillar (your stored rating verbatim, the signed delta,
  and a fixed-scale sparkline of up to the last six stored months), then
  `lowest:` and `biggest drop:` callouts, any notes, and the vision fields.
  Human output is `key: value` lines and bullets only — **never a markdown
  table** — so it relays cleanly into chat. The first recorded month shows
  `no prior month` instead of a delta; with nothing recorded, `show` prints
  `no prior month — no wheel recorded yet` and exits `0`. Each month is shown
  in its own pillar set: across a set change, a `pillars changed since
  <YYYY-MM>: …` line follows the header, a pillar the prior month lacks reads
  `(new)` instead of a delta, and its sparkline covers only the months that
  rated it.
- **`list`** prints one line per recorded month, most recent first (latest
  receipt, snapshot count when amended, whether the vision was reviewed); with
  nothing recorded it prints `no prior month — no wheel recorded yet`.

**`--json` shapes** (snake_case; stdout carries JSON only):

- **`add`**: `{receipt_id, entry_id, month, amended, scores}` — `scores` is the
  nine stored ratings as a `pillar key → integer` map; `amended` is `true` when
  the month already had a wheel.
- **`show`**: `{month, prior_month, receipt_id, pillar_set, pillars_changed,
  months, pillars: [{pillar, label, score, delta, trend, sparkline, note}],
  lowest: [{pillar, score}], biggest_drop: [{pillar, delta}], vision_reviewed,
  vision_reflection, calibration: {suggested: {<key>: <int>}}}` — `delta` is
  `null` and `prior_month` `""` with no prior month; arrays are never null;
  `calibration.suggested` is the only place stored `suggested` values appear,
  and nothing else in the payload is derived from them. `trend` is
  null-aligned to `months` (`null` where a month lacks the pillar, so
  consumers must accept `null`), `delta` is `null` for a pillar new since the
  prior month, `pillar_set` is the shown month's pillar set, and
  `pillars_changed` is `{since, from, to}` (pillar keys) when the set changed
  versus the prior month, else `null`.
- **`list`**: `{months: [{month, entry_id, receipt_id, snapshots, recorded_at,
  vision_reviewed}]}` — most recent first; `[]` when empty.

```sh
lucid wheel add --health 6 --romance 4 --friends 7 --career 5 --finances 4 \
  --growth 7 --fun 4 --environment 6 --contribution 5 \
  --note health="moving most days" --vision-reviewed
lucid wheel add --input wheel-2026-09.json --json
lucid wheel add --input - < wheel-2026-09.json
lucid wheel add --month 2026-08 --health 5 --romance 6 --friends 7 --career 6 \
  --finances 6 --growth 7 --fun 4 --environment 6 --contribution 5
lucid wheel show
lucid wheel show --month 2026-08 --json
lucid wheel list
```

### day

```
lucid day [date|yesterday] [--json]
```

Read-only joined view of one logical day: the Engine day record, the day's
observations (plus any spanning range event), the raw entry ids, and any media
attached to the day — surfaced as an inventory `Media:` line (stored path and
caption only, never the body or a score). Defaults to the current logical day
(before the rollover, the day just lived); accepts `yesterday` or a `YYYY-MM-DD`
date. Writes nothing. `--json` emits the assembled view, including a `media`
array.

**Link states.** When the day has an Engine record with link states, a `Links:`
line follows the `Engine:` line: each link and its state — `done`, `floor`,
`skipped` or `excused` — in chain order, then any key no longer in the chain,
sorted. An excused link shows its reason in parentheses
([Excused links](#excused-links)):

```text
Links: read done, stretch excused (travel), lights-out done
```

A skip record has no link states, so it prints no `Links:` line. Under `--json`
the day record carries its `links` map and, when a link was excused, its
`excuses` map (link key → the verbatim reason). A past excuse always reads as
excused, even after the link loses `excusable`, is removed or is reordered at a
Retro — records are never re-scored against a later chain.

Raw entries are grouped by the **logical day of their `occurred_at`** — never by
the date in the raw id or the day they were recorded. The rollover is the
top-level `rollover` in `engine/chain.json` (04:00 when the file is absent or the
value is invalid), the same one [`log`](#log) uses, so a bare capture and the day
view always agree: a bare 00:33 entry lists under the day before its id's date,
and an entry written with `--day @2026-07-01` lists under July 1st no matter how
many days later it was recorded. The entry ids themselves are unchanged — they
still name the creation time.

```sh
lucid day
lucid day yesterday
lucid day 2026-06-01 --json
```

### stats

```
lucid stats [--last N | --from YYYY-MM-DD --to YYYY-MM-DD] [--json]
```

Read-only **Ledger volume** rollup — *how much* has been recorded, counted per
logical day: raw-entry count, observation count, observation counts by kind,
total events, and a per-logical-day breakdown over a date range. A pure
projection over the Ledger — deterministic, read-only, and **agent-free** (P9):
no model in the path, and it never reads, prints, or returns journal / entry /
observation-payload / Mirror **content**. Counts, kinds, and dates only. Writes
nothing beyond the silent Ledger scaffold `day`/`status` already perform.

**Range selection.** The window is a run of logical days, resolved on the same
rollover basis `lucid day` uses:

| Invocation | Window |
|------------|--------|
| `lucid stats` | The current logical day only (mirrors bare `lucid day`). |
| `lucid stats --last N` | The `N` logical days ending at **and including** today (e.g. `--last 2` on `2026-07-11` → `2026-07-10..2026-07-11`). |
| `lucid stats --from A --to B` | The inclusive explicit range `A..B`. |
| `lucid stats --from A` | `A` through today (`--to` defaults to today). |
| `lucid stats --to B` | The single day `B` (`--from` defaults to `--to`). |

`--last` and `--from`/`--to` are **mutually exclusive** — passing both is a usage
error. A malformed `--from`/`--to`, a `from` later than `to`, or `--last < 1` is
likewise a usage error (exit `2`), and the reason is reported on stderr as
`lucid stats: invalid argument: …` plus the `--help` hint. A read never
breaches a gate, so a resolved query exits `0`.

**Output fields.** Both surfaces report the resolved date range, the logical-day
basis, `raw_entries`, `observations`, `observations_by_kind`, `total_events`
(`= raw_entries + observations`), and the per-day breakdown.
`observations_by_kind` differs by surface: **dense** under `--json` — every
enabled kind (`pain`, `intake`, `elimination`, `mood`, in config order) is
emitted with zeros included, so the key set and order stay stable across every
run (a harness parses one fixed shape); **sparse** in human output — only
nonzero kinds are listed, for readability. `observations` counts *every*
observation event on the day; `observations_by_kind` breaks down the enabled
kinds only, so on a day carrying a context/enricher event (e.g. `context.day`,
`context.location`) the by-kind counts can sum to fewer than `observations`.

Human output (sparse by-kind):

```text
Stats 2026-07-10..2026-07-11 (logical days)
Raw entries: 36
Observations: 2
  intake: 1
  elimination: 1
Total events: 38

By day:
  2026-07-10: 34 entries, 2 observations, 36 total
  2026-07-11: 2 entries, 0 observations, 2 total
```

`--json` (field order fixed; `observations_by_kind` dense):

```json
{
  "from": "2026-07-10",
  "to": "2026-07-11",
  "logical_day": true,
  "raw_entries": 36,
  "observations": 2,
  "observations_by_kind": {"pain": 0, "intake": 1, "elimination": 1, "mood": 0},
  "total_events": 38,
  "days": [
    {"date": "2026-07-10", "raw_entries": 34, "observations": 2, "total_events": 36},
    {"date": "2026-07-11", "raw_entries": 2, "observations": 0, "total_events": 2}
  ]
}
```

**One deliberate divergence from `lucid day`.** `stats` reuses the exact
`lucid day` join per day, so a given day's counts match `lucid day`. Raw entries
and observations are both rollover-correct: a raw entry is counted on the logical
day of its `occurred_at` — the day `lucid day` lists it under, never the date in
its id or the day it was recorded — and an observation on its `logical_date`.
Near the rollover a same-moment raw entry and observation therefore land on the
same logical day, and a backdated raw entry counts on the day it was backdated
to. The one documented exception:

- **A spanning observation is counted once, on its start day.** A range
  observation that covers several logical days is counted a single time, on its
  start (`logical_date`) day, so the per-day columns sum exactly to the top-line
  totals. (`lucid day` re-surfaces such a spanning event on every day it covers,
  so for a mid-range spanned day `stats` can report fewer observations than
  `lucid day`.)

**`stats` vs `metrics`.** `stats` reports **Ledger volume** — how much has been
recorded (raw-entry and observation counts per logical day). Its sibling
read-only [`metrics`](#metrics) command reports **practice quality** — how the
committed chain is going (streak, adherence, misses, days-since). The two share
**no** output field; both read the same rollover / logical-day basis, so their
day boundaries can never disagree.

```sh
lucid stats
lucid stats --last 2
lucid stats --from 2026-07-10 --to 2026-07-11
lucid stats --last 7 --json
```

### validate

```
lucid validate [--json]
```

Read-only verification sweep: the public-boundary (S-7), diagnostic-language
(S-8), sanctuary, doc-link, Ledger-schema, anchors, chain and nudge-template
checks. Writes nothing — it
won't even scaffold the Ledger. Exits non-zero if any error-severity check fails
(warnings alone don't). Repo checks are skipped when run outside a checkout; the
Ledger checks are skipped when no Ledger exists. `--json` emits
`{ok, ran, skipped, errors, warnings, findings, …}`.

The **anchors** check reads `engine/anchors.json` and the anchor event store
`engine/anchor_events.json`. It checks each record (a label, a civil date, a
`state` of empty or `sunset`), each event (its id, type, day, `recorded_at` and
per-type fields) and the joins between them: every event targets a recorded
anchor, every `void` target is legal, and every two-file write is whole. An
interrupted two-file write is a **half-written pair**. Its finding names the
reserved event id, the missing half and the command to retry, and `validate`
never repairs it. A missing event store is clean. One finding is a warning, not
an error: an unfinished `anchor add --kind` whose reserved anchor id is already
recorded can never be finished, and nothing reads it.

```
error anchors             engine/anchor_events.json — anchorev_2026_04_02_a: half-written pair — the slip event is missing; retry lucid anchor slip sobriety --day 2026-04-01
```

The **chain** check reads the Engine's `engine/chain.json`. It always runs with
the Ledger checks, after `anchors`, so `ran` includes `chain`; a Ledger with no
`chain.json` is clean. It reports the rules loading enforces, plus hygiene the
loader never enforces:

| Rule | Severity | Finding |
|------|----------|---------|
| `chain-read` | error | The file exists but can't be read or isn't valid JSON. |
| `chain-survival-excusable` | error | The survival link is marked `"excusable": true`. |
| `chain-excusable-type` | error | A link's `excusable` is not `true` or `false`. |
| `chain-excuse-budget` | error | An `excuse_budget` field is missing or not a positive whole number. |
| `chain-survival-link` | error | `survival_link` names no link in the chain. |
| `chain-duplicate-link` | error | Two links share a key. |
| `chain-unknown-field` | warning | A key the schema doesn't know, one finding per key path (for example `links[1].excusible`). The loader ignores it, so a typo can silently do nothing. |

`chain-survival-excusable`, `chain-excusable-type` and `chain-excuse-budget`
are the load-time rules, reported with the same message
([`../mvp/error-states.md`](../mvp/error-states.md) Ex-11). The last three are
reported here only: loading tolerates them, so a chain that loads today keeps
loading.

```
warn  chain               engine/chain.json — links[1].excusible is not a chain.json field, so the loader ignores it
error chain               engine/chain.json — chain.json: "read" is the survival link and can never be excusable — remove "excusable": true from it at a Retro.
```

The **nudges** check reads the message templates of the scheduled one-way
nudges ([ADR-0017](../adr/0017-scheduled-nudges.md) §1): every non-empty
`workout.followup_template` and `weigh_in.template` in `lucid.json`, whether or
not its feature is enabled. It always runs with the Ledger checks, after
`chain`, so `ran` includes `nudges`; with no template path set it has nothing to
check and is clean. Templates are never read when `lucid.json` loads, so this
check — and the fire-time render — is where a template problem shows up. Each
unreadable file and each refused template is an `error` finding: `path` is the
template file, `line` the template line where there is one, `rule` the rule
(`unreadable`, `unknown-placeholder`, `malformed-placeholder`, `empty-variant`,
`too-long`, `empty-template`), and the message starts with the config key. A
`lucid.json` that does not load produces no `nudges` findings, because the
schema check already reports it. Each reason's fixed copy is row Nd-5 of
[`../mvp/error-states.md`](../mvp/error-states.md).

```
error nudges              /home/you/lucid-prompts/weigh-in.md:2 — weigh_in.template: unknown placeholder {{weight_today}} — the weigh-in template takes {{last_weight}} and {{last_date}}
```

The **people-identity** check reads the identity log
(`identity/identity.jsonl`, written by [`person dormant`](#person-dormant),
`claim`, `release`, `move-ref` and capture's held mentions) against the people
tree. It runs only when the log exists, so a Ledger that never wrote an
identity fact validates exactly as before and `people-identity` is not in
`ran`. It reports one error per offending event: a claim on a person with no
record (`identity-claim-dangling`), a claim still recorded on a merged-away
tombstone (`identity-claim-tombstone`), a claim written while another person
claimed the same form, which is inert (`identity-claim-duplicate`), and a
dormant status left on a tombstone (`identity-status-tombstone`). A malformed
log line is a schema finding. Lucid's own writes never produce one —
`person merge` re-points the source's claims and clears a dormant source — and
`validate` never rewrites the log.

```
error people-identity     identity/identity.jsonl#identity_2026_11_17_b — the claim on "Rivera" names person "person_s-river", a redirect tombstone (merged into "person_s-oak"); claim the form for "person_s-oak" instead
```

```sh
lucid validate
lucid validate --json
```

### export

```
lucid export [series | measurements [@date|all] [--metric <slug>] | packet clinician [@date|all]]
```

Write a projection to disk and print **only the path** (never the body).
Three forms:

| Form | Writes |
|------|--------|
| `lucid export series` | The pain/mood/capacity CSV series (`projections/series.csv`), unchanged; measurements have their own long-format form. |
| `lucid export measurements [@date\|all] [--metric <slug>]` | A long-format measurement CSV, `projections/measurements.csv` (fixed name, overwritten each run), header `logical_date,metric,value,unit,id`, one row per kept reading. Rules below. |
| `lucid export packet clinician [@date\|all]` | The clinician packet. Optional `@<date>` anchors the window; `all` exports the full history. Notes, location, and weather are excluded from the packet body by default. In-window measurement readings render in a **Measurements in range** section after the header — values and units only, never notes or ids — and the section is omitted when no reading falls in the window. |

`--json` emits `{command, what, path, window_start, window_end}` (a filtered
measurement export adds `metric`). No projection body ever rides the chat
surface — only the path is posted.

#### Measurement export rules

Metric names are user-chosen and unbounded, so measurements project in **long
format** — one row per reading — rather than one column per metric. Every rule
is deterministic; no model is in the path.

- **Window.** The default is all history. `@YYYY-MM-DD` starts the window on
  that day (inclusive); `all` is explicit all history. The window always ends
  today, so a reading dated after today is outside every window. This is the
  packet's positional grammar; a start after today gives a header-only file.
- **Same-day readings.** Every reading is kept, never aggregated — no max, mean
  or last. Two blood-pressure readings on one day are four rows.
- **Values.** A reading is exported only when its stored value is a text token
  matching `^-?[0-9]+(\.[0-9]+)?$`, emitted byte-verbatim (`7.20` stays
  `7.20`). `heavy`, `1,128`, `.5`, `<10`, `>60`, an empty value and partial
  readings are skipped, never coerced.
- **Units.** The unit is carried byte-exact and never converted. A numeric
  reading logged with no unit is kept with an empty unit cell. One metric
  logged in two units yields rows that each carry their own unit.
- **Voids.** Readings retracted with [`lucid obs void`](#obs-void) are dropped,
  whatever day the void itself was filed on.
- **Order.** Rows sort by `logical_date`, then `metric` (byte order), then
  `id`. A trailing newline ends the file, and a cell holding a comma, a double
  quote or a line break is RFC 4180-quoted. An empty Ledger gives a header-only
  file, and a rerun over the same Ledger writes the same bytes.
- **`--metric <slug>`.** One exact, case-sensitive match (`weight` never matches
  `Weight`); an unknown slug gives a header-only file, not an error. It applies
  only to `measurements` — on `series` or `packet` it is a usage error.
- **Not exported.** Notes and tags never appear — only the day, metric, value,
  unit and the reading's `obs_…` id.
- **Kind state.** Enabling the `measurement` kind gates capture, not
  projection: readings already in the Ledger export even if the kind has since
  been disabled.
- **Disclosure log.** Each run appends one `projections/exports.log` line whose
  `what` is `measurements`, or `measurements:<slug>` when filtered, with the
  window `<start>..<today>`, or `all..<today>` when unbounded.
- **`--json`.** Emits `{command, what, path, window_start, window_end}`, plus
  `metric` when filtered. Rows never ride stdout.

A malformed window, a second window argument, an empty `--metric` or one holding
a space, and `--metric` on another form are usage errors (exit `2`) that write no
file and no log line ([`../mvp/error-states.md`](../mvp/error-states.md)
Mx-1..Mx-4).

```csv
logical_date,metric,value,unit,id
2026-03-03,ldl-c,104,mg/dL,obs_2026_03_03_001
2026-03-04,bp-diastolic,79,mmHg,obs_2026_03_04_003
2026-03-04,bp-systolic,121,mmHg,obs_2026_03_04_001
2026-03-04,weight,70.5,kg,obs_2026_03_04_002
```

```sh
lucid export series
lucid export measurements
lucid export measurements @2026-03-01 --metric weight
lucid export measurements all --json
lucid export packet clinician all
lucid export packet clinician @2026-06-30 --json
```

### backup

```
lucid backup [--out <file>] [--json]
```

Write the **must-keep** Ledger set to a single gzip-compressed tar archive: the
primary data that exists nowhere else and must survive forever (ADR-0002; the
same set `scripts/backup.sh` and `deploy.BackupManifest` encode) — `raw/`,
`media/`, `observations/`, `registries/`, `links/`, `secrets/`, `engine/` (minus
its derived `status.json`), and `projections/exports.log`. Rebuildable trees
(`processed/`,
`insights/`, `reflections/`, `engine/status.json`, the rest of `projections/`)
and the reconstructable indexes (`people/`, `sessions/`, `lucid.json`) are
deliberately omitted. It reads `~/.lucid/` and writes one archive; it makes no
network call and never mutates the Ledger. **Everything primary is included —
there is no opt-out flag.**

**A note on size.** `media/` holds the user's attached binaries, and the archive
is gzip: photos, scanned PDFs, and the like are **already-compressed formats**,
so gzip shrinks them very little. Covering `media/` therefore makes archives
**materially larger** than a metadata-only backup — the honest cost of a backup
that actually restores to a coherent Ledger (links whose binaries still exist).

| Flag | Effect |
|------|--------|
| `--out <file>` | Destination archive path. Default: `lucid-backup-<UTC-timestamp>.tar.gz` in the current directory. The path must be **outside** `~/.lucid/` (a backup is never written into the tree it copies), and an existing file is never clobbered — a same-named target is a clear error, not an overwrite. |

`--json` emits `{command, path, bytes, files}` — the archive path, its compressed
size in bytes, and the number of files written. The human summary ends by naming
what was written and where.

```sh
lucid backup
lucid backup --out /mnt/usb/lucid-2026-07-29.tar.gz
lucid backup --out /tmp/b.tar.gz --json
```

### restore

```
lucid restore [--in <file>] [--force] [--json]
```

Rebuild a Ledger from a `lucid backup` archive. The archive is opened from
wherever you name it (outside `~/.lucid/`); every entry is written back under
`~/.lucid/` after a path-traversal (Zip-Slip) check and a manifest-root
allowlist, so a crafted archive can never plant a file outside the record trees.
Restore is an **overlay**: it writes and overwrites the archive's files and never
deletes anything already present (a full replace is out of scope). The archive
path may be passed with `--in` or positionally. Because the backup set now covers
`media/` and `links/`, a restore yields a **coherent** Ledger — the association
ledger and the binaries its links point at survive together.

| Flag | Effect |
|------|--------|
| `--in <file>` | Source archive path (or pass it positionally — not both). |
| `--force` | Overlay even when the target already holds data. Without it, restore **refuses** to write into an occupied home (any backup-set root holding a non-`.keep` file) and names `--force`; a scaffolded-but-empty home (only `lucid.json` + `.keep` markers) counts as empty and restores without the flag. |

`--json` emits `{command, path, bytes, files}` — the source archive, the total
bytes restored, and the number of files written.

```sh
lucid restore --in /tmp/b.tar.gz
lucid restore /mnt/usb/lucid-2026-07-29.tar.gz
lucid restore --in /tmp/b.tar.gz --force --json
```

### version

```
lucid version [--json]
```

Print build metadata: version, commit, build date, Go toolchain, and platform.
`--json` emits the same as an object.

```sh
lucid version
lucid version --json
```

### update

```
lucid update [--check] [--force] [--verbose]
```

Update the running binary in place from a GitHub release: download the matching
platform archive, verify it against the published SHA-256, and swap it into
place atomically (so a running scheduler is never corrupted mid-run). Nothing is
written until the download has been verified; the target is the resolved path of
the running binary, and if that directory isn't writable, `update` exits with a
clear error naming it. A binary owned by another installer (`go install`'s
`~/go/bin`, or a Homebrew prefix) is refused rather than overwritten. Also
available as `lucid upgrade`.

A running scheduler daemon stays on the old version until it restarts. Stop it
before the update and start it after
([Upgrading with the scheduler installed](install.md#upgrading-with-the-scheduler-installed)).

When an update fails (a release lookup, download or checksum failure, a refused
install, or an install directory that isn't writable), `update` prints one line
to stderr, `lucid: update: <reason>`, carrying the updater's own message, and
exits 1. A usage error (an unknown flag or a stray argument) exits 2 and prints
the standard [usage-error](#global-conventions) line and hint
(`lucid update: unknown flag: --bogus`), never a `lucid: update:` line.

| Flag | Effect |
|------|--------|
| `--check` | Report whether a newer release is available; install nothing. |
| `--force` | Reinstall the latest release even when already current. |
| `--verbose` | Narrate each step, and print the release notes with `--check`. |

```sh
lucid update --check
lucid update
lucid update --force
```

Every other command also runs a passive, cached background check and prints a
one-line "a new version is available" notice to stderr. It never blocks a
command, is skipped for development builds and under CI, and is silenced by
`LUCID_NO_UPDATE_CHECK=1` (or the shared `NO_UPDATE_CHECK`).

### scheduler

```
lucid scheduler run       [--db <path>]
lucid scheduler status    [--scheduler-db <path>] [--companion-db <path>] [--json]
lucid scheduler reconcile [--slug <slug>] [--no-fire] [--db <path>] [--companion-db <path>] [--json]
lucid scheduler install   [--out <dir> | --apply] [--force] [--json]
lucid scheduler uninstall [--dry-run] [--label <label>] [--json]
```

Three subcommands drive the daemon at runtime: **`run`** starts it,
**[`status`](#scheduler-status)** is its read-only health sibling — it inspects
local state and reports a verdict, sending nothing and touching no secret — and
**[`reconcile`](#scheduler-reconcile)** is the sanctioned repair lever that
re-arms a scheduled send whose periodic got parked. `status` names the problem;
`reconcile` is the one command that fixes it. Between them, job state is never
repaired by hand: the durable job store is machinery the binary owns, and
editing it directly is unsupported.

Two more manage the host install:
**[`install`](#scheduler-install)** renders (and, with `--apply`, loads) the
supervised launchd + `hush` artifacts, and
**[`uninstall`](#scheduler-uninstall)** tears the launchd job back down.

#### scheduler run

Run the autonomous accountability daemon: a durable **go-flywheel**
scheduler ([ADR-0004](../adr/0004-core-dependencies.md)) that fires the
evening bell and the morning tripwire (the L1/L2 escalation ladder) on the
active chain profile's clocks (`bell_time`, `tripwire_time`) — pre-committed
Engine templates, never model-authored. The retired monthly heartbeat is
absorbed by the weekly [witness report](witness-report.md), which runs beside
the Engine alongside the daily [companion](companion.md) when configured. When
`contact_weekly` is enabled, the [contact check-in](contact.md) node runs beside
them too, posting the Monday who's-due list — a fixed, model-free template — to
the user channel only. The three scheduled one-way nudges — the workout
follow-up, the daily contact note and the weigh-in
([ADR-0017](../adr/0017-scheduled-nudges.md)) — run the same way when their
blocks are set: fixed, model-free text to the user channel only. The jobs are durable: a daemon killed mid-evening still fires the missed
tripwire on its next supervised start. Catch-up is bounded per periodic: however
many occurrences were missed, only the most recent one fires. The
path is deterministic and agent-free — no LLM, ever. It is meant to run
under `hush supervise` as a launchd sibling of the harness gateway,
posting via a Discord bot whose token and target channel IDs are read
from the injected environment (see
[Environment variables](#environment-variables)).

| Flag | Effect |
|------|--------|
| `--db <path>` | Path to the durable job store. Overrides `LUCID_SCHEDULER_DB`; defaults to a `flywheel.db` under the OS user-config dir, **outside** the `~/.lucid/` Ledger — disposable machinery, never the record (ADR-0004). |

**Periodics it reconciles at boot.** Every start seeds the Engine periodics from
the default profile's clock marks, idempotently by slug, so a restart never
duplicates them:

| Slug | Fires | Active when |
|------|-------|-------------|
| `lucid-tripwire` | `tripwire_time` | always |
| `lucid-bell` | `bell_time` | the companion is **disabled** (otherwise the companion owns the evening user send and the bell is deliberately suppressed) |
| `lucid-bell-fallback` | the [evening backstop mark](#the-evening-backstop-lucid-bell-fallback) | the companion is **enabled** |

**The companion seeds its own.** That table is the Engine's set. When the
[companion](companion.md) is enabled, its node seeds three more periodics — the
morning window, the night window, and the
[morning backstop](#the-morning-backstop-lucid-companion-morning-backstop) —
in its **own** job store, on the same chain marks, idempotently by slug:

| Slug | Fires | Active when |
|------|-------|-------------|
| `lucid-companion-morning` | `tripwire_time` | the companion is **enabled** |
| `lucid-companion-night` | `bell_time` | the companion is **enabled** |
| `lucid-companion-morning-backstop` | the [morning backstop mark](#the-morning-backstop-lucid-companion-morning-backstop) | the companion is **enabled** |

**The contact weekly node seeds one.** When `contact_weekly.enabled` is set,
the contact weekly node ([`contact`](#contact),
[ADR-0014](../adr/0014-contact-check-ins.md)) seeds exactly one periodic in its
**own** job store (`LUCID_CONTACT_WEEKLY_DB`), idempotently by slug; while the
block is off the node does not start and its store is never created:

| Slug | Fires | Active when |
|------|-------|-------------|
| `lucid-contact-weekly` | `contact_weekly.weekday` at `contact_weekly.time` (cron `0 9 * * 1` by default) | `contact_weekly` is **enabled** |

Each fire reads the same due view as `lucid contact due` and renders the fixed
"Due this week" / "Still open from before" / birthdays template with no model
call. A week with nothing to post sends nothing and records a quiet
`nothing-due` skip. It inherits the witness report's reliability shape: one
bounded late attempt, a 48-hour stale cut-off that skips and alerts the user
channel instead of posting a list days late, and idempotency per ISO week
through `contacts/weekly_receipt.json` (see
[`../mvp/error-states.md`](../mvp/error-states.md), rows Sc-13 to Sc-15).

**The workout node seeds the follow-up beside its slot.** When the
[workout companion](workout.md) is enabled, its node seeds two periodics in its
**own** job store (`LUCID_WORKOUT_DB`), idempotently by slug. The follow-up's
periodic is declared whether or not the follow-up is on:

| Slug | Fires | Active when |
|------|-------|-------------|
| `lucid-workout-daily` | `workout.slot_time` every day | `workout` is **enabled** |
| `lucid-workout-followup` | `workout.followup_time` on the `workout.followup_weekdays` (cron `0 16 * * 1,2,3,4,5,6` for `16:00` Monday–Saturday; `0 16 * * *` with no weekdays) | `workout.followup_time` is **non-empty**; otherwise it is declared **inactive** under the placeholder cron `0 0 1 1 *`, which the builder never produces, so turning the follow-up back on is always a schedule change that starts at the next mark |

**The daily contact note and the weigh-in seed one each.** When
`contact_daily.enabled` or `weigh_in.enabled` is set, that node seeds exactly one
periodic in its **own** job store, idempotently by slug; while its block is off
the node does not start and its store is never created:

| Slug | Fires | Active when |
|------|-------|-------------|
| `lucid-contact-daily` | `contact_daily.time` every day (cron `30 7 * * *` by default) | `contact_daily` is **enabled** (store `LUCID_CONTACT_DAILY_DB`) |
| `lucid-weigh-in` | `weigh_in.weekday` at `weigh_in.time` (cron `0 9 * * 6` by default) | `weigh_in` is **enabled** (store `LUCID_WEIGH_IN_DB`) |

All three nudges share one reliability shape. A freshly declared periodic — and
one whose schedule changed — fires at its next mark, never on the spot. Each fire
resolves the most recent configured mark at or before now, so a catch-up on an
off day never posts on the wrong day. A fire past its cut-off — 3 hours for the
follow-up, 6 for the daily note and the weigh-in — is skipped with an alert to
the user channel instead of a stale reminder, and no nudge carries a late note.
Idempotency is per occurrence through each nudge's read-back-verified receipt
(`engine/companion/receipt_workout_followup.json`, `contacts/daily_receipt.json`,
`engine/companion/receipt_weigh_in.json`). A follow-up on a day with a workout
logged records a quiet `workout-logged` skip, and an empty daily note with
`all_clear` off a quiet `nothing-due` skip (see
[`../mvp/error-states.md`](../mvp/error-states.md), rows Nd-1 to Nd-10). The
dry-run verbs [`workout followup`](#workout), [`contact daily`](#contact) and
[`weigh-in fire`](#weigh-in) show what each would do now.

**Startup self-heal.** After seeding, the daemon runs the same reconcile pass
that [`scheduler reconcile`](#scheduler-reconcile) exposes: any periodic that is
*intended active* but found parked — inactive, paused, or with its next run stuck
in the past — is re-armed on the spot, and the missed occurrence fires (a paused
one resumes at its next occurrence instead). It is a no-op on
a healthy store, and it never re-arms a periodic that is *intended inactive*
(a companion-suppressed bell stays suppressed). A transient outage can therefore
cost at most one restart, not a silently dead send. The companion node runs that
same pass over its own store on every boot, so a parked companion send self-heals
on a restart exactly as an Engine one does — seeding declares the schedule,
the pass repairs it, and the two are not the same job.

**One daemon per job store.** Each node is the only scheduler on its store, so a
restarted daemon takes over at once, even after a crash that never released the
dead process's lease. Do not point two running daemons at the same store: the
newer one deposes the older.

```sh
lucid scheduler run
lucid scheduler run --db /var/lib/lucid/scheduler.db
```

#### The evening backstop (`lucid-bell-fallback`)

When the [companion](companion.md) is enabled it owns the evening user send, and
the Engine bell is suppressed so the window never double-posts. That hands one
window to one sender — and if that sender's delivery fails outright (the host was
off past its cut-off, the channel was unreachable all evening), the evening
accountability window would pass in silence. The backstop closes that gap: a
dedicated periodic that fires **after the companion can no longer send**, and
posts the ordinary pre-committed bell template only if nothing was delivered.

- **What it sends.** The **existing** bell template
  ([`../mvp/engine-module.md`](../mvp/engine-module.md) §Consent amendment),
  verbatim, on the bell's own consent record (`chain.json` `bell.enabled`). It is
  not a new message, a new voice, or a fourth consent — it is the same send under
  a new, deterministic condition. `bell.enabled: false` means it never fires.
- **When it fires.** At the **evening backstop mark**: the companion's night
  cut-off (`22:00` local — see [`companion.md`](companion.md#when-things-go-wrong))
  plus a short grace, and never earlier than `bell_time`. The mark is deliberately
  derived from that cut-off rather than offset from the bell: past the cut-off the
  companion refuses to post at all, so the two can never race. It stays on the same
  logical day as the bell it backs up (`rollover`, default `04:00`).
- **What gates it.** Today's companion `night` delivery receipt. If a receipt
  exists for today's logical day with a delivered message id, the backstop is a
  **no-op** — the evening was already spoken for. If there is no receipt, or only a
  stale one from a previous day, it sends. The receipt is exactly the record the
  companion writes on a verified delivery, read through the engine tree; no Mirror
  content is read, and no model is in the path.
- **At most one evening send per day**, by construction: the companion delivers and
  the backstop stands down, or the companion misses and the backstop speaks. A late
  send is the deliberate trade — on a night the companion missed, the alternative is
  silence, and the practice is what the window exists to defend
  ([`../architecture.md`](../architecture.md) §2, P10).
- **Only when the companion owns the window.** With the companion disabled the
  backstop periodic is inactive and the real bell fires at `bell_time`, exactly as
  before.

#### The morning backstop (`lucid-companion-morning-backstop`)

The morning has the same exposure as the evening, and one more: when the
[companion](companion.md) is enabled it presents the morning window, and the
Engine tripwire's own user-channel send is suppressed so the window never
double-posts. The tripwire still runs its full modeless decision — it evaluates
the dead-man, persists escalation state, and fires the witness escalation — but
its *user* line is the companion's to speak. So a morning send that fails
outright is not a degraded morning; it is a **silent** one. The morning backstop
closes that gap the way the evening one does: a dedicated periodic that fires
after the primary has had its full run at delivery, and speaks only if nothing
was delivered.

- **What it sends.** The **real morning companion card**, re-composed — not a
  placeholder template. This is a deliberate asymmetry with the evening backstop,
  which re-sends the plain bell: the evening backstop belongs to the Engine, which
  is agent-free by contract, while the companion node already reaches a provider,
  so re-running it breaches no ceiling. If the provider is unreachable the
  composer's existing [deterministic degradation](companion.md#when-things-go-wrong)
  renders the same well-formed scaffold it always would — only the model's warmth
  is lost, never the send.
- **When it fires.** At the **morning backstop mark**: the chain's `tripwire_time`
  mark plus a 60-minute grace (`06:00` → `07:00`). The mark is **derived** from the
  same chain mark the morning companion rides, so the two can never drift — move
  `tripwire_time` and the backstop moves with it. An hour is clear of the primary
  send's retry ladder, still honestly "morning", and comfortably inside the `10:00`
  morning cut-off.
- **What gates it.** Today's companion `morning` delivery receipt. A receipt for
  today's logical day with a delivered, verified message id makes the backstop a
  **no-op** — the morning was already spoken for. It is the same receipt the
  companion writes on every verified delivery, read through the same guard the
  primary send uses, so **at most one morning send per day** holds by construction
  rather than by timing.
- **What it says.** A backstop-specific note, distinct from the
  `(late — host was asleep)` prefix a backfilled fire carries. A send that failed
  at `06:00` on a healthy, awake host is not the same event as a host that was off,
  and the message says which one happened rather than guessing.
- **When it stands down.** Past the `10:00` morning cut-off it does nothing at all,
  and says nothing: no send, and **no alert**. The primary morning periodic already
  alerts for that window, so a second copy would be noise about a fault that has
  already been reported once.
- **Only when the companion owns the window.** The backstop lives in the
  companion's own job store and runs only while the companion is enabled. Disable
  the companion and the tripwire sends for itself at `tripwire_time`, exactly as
  before.

#### scheduler status

```
lucid scheduler status [--scheduler-db <path>] [--companion-db <path>] [--json]
```

Read-only **health surface** for the autonomous scheduler — it answers one plain
question: *is the scheduler healthy, what fires next, and what happened last?* It
aggregates local state only and is **credential-dumb and agent-free**: it sends
nothing, renews no secret, reads no prompt body, and runs no model. It reports the
companion enabled/disabled state and its provider backend/model, each configured
prompt path (existence only), the chain bell and tripwire marks, the Engine and
companion periodics (cron, active flag, next run, last enqueue, and — for one that
is deliberately off — the reason), the last companion
delivery receipt per window, a bounded recent-run failure summary, the recent
compose fallbacks (scheduled sends that were delivered as the deterministic
fallback), and a best-effort host/supervisor probe — then rolls every check into
one **verdict** and exits on it. Run it before the morning (`06:00`) and night
(`19:00`) windows to confirm the next send will fire, and after them to confirm it
did.

**Every fault it reports names its remedy.** A periodic that is *intended active*
but found parked — inactive, paused, or with its next run stuck in the past — is reported
as an error line naming the slug **and the exact command that repairs it**
(`lucid scheduler reconcile --slug <slug>`), so the report is actionable without a
second lookup. The inverse reads just as plainly: a bell suppressed because the
companion owns the evening send is shown as *suppressed by companion (intended)*
and is **OK**, never a fault — an intended-inactive periodic is a healthy state,
not a parked one. A paused periodic never fires, so it is shown as inactive.

**After an upgrade, restart the daemon first.** `status` never migrates a job
store, and a new `lucid` can need columns an older one did not create. Until the
daemon restarts, the report says *schema is behind this lucid — restart the
scheduler daemon to migrate it* for that store, and exits `error`. For a store
`lucid` v0.46.2 or older created, which this version can't migrate, it says to move
the store away instead
([Upgrading with the scheduler installed](install.md#upgrading-with-the-scheduler-installed)).
A leftover companion store while the companion is disabled is noted but is not a
fault.

**Times.** The text report prints a job store's times (next run, last enqueue, a
fallback's finish) in the host's local zone. `--json` gives them in RFC3339 UTC:
`next_run`, `last_enqueue`, `finalized_at`, and `finished_at`.

| Flag | Effect |
|------|--------|
| `--json` | Emit the full report as JSON with a top-level `verdict` (`ok` \| `warn` \| `error`) and structured per-check results. The `verdict` mirrors the exit code. |
| `--scheduler-db <path>` | Inspect an explicit Engine job-store path. Overrides `LUCID_SCHEDULER_DB`; defaults to the daemon's resolved path. |
| `--companion-db <path>` | Inspect an explicit companion job-store path. Overrides `LUCID_COMPANION_DB`; defaults to the daemon's resolved path. |

The command resolves the two disposable job-store paths exactly as the daemon does
(flag → env → OS-user-config default) and **always prints the resolved paths**, so
an environment / launchd path drift is visible rather than silently green.

**It names all seven job stores, not just the two it fully inspects.** The scheduler runs
**seven** independent disposable job stores — one each for the Engine, the companion,
the weekly witness report, the workout companion, the weekly contact check-in
post, the daily contact note and the weigh-in — and only the Engine store is
pinned into the launchd plist as `LUCID_SCHEDULER_DB`. The other six resolve their
own default under the OS user-config dir, independently of it. So a schema
repair, a relocation, or a backup keyed on the pinned path alone is a fix applied
to a **seventh** of the surface, and nothing about that path reveals the other six
exist. `status` therefore prints the
whole set — each store's resolved path beside the environment variable that moves
it — resolved through each daemon's own resolver, so a printed path is the file
that daemon actually opens:

```
Job stores (7; only the Engine store is pinned by the launchd plist):
  engine           /path/to/flywheel.db        (LUCID_SCHEDULER_DB)
  companion        /path/to/companion.db       (LUCID_COMPANION_DB)
  witness-report   /path/to/witness-report.db  (LUCID_WITNESS_REPORT_DB)
  workout          /path/to/workout.db         (LUCID_WORKOUT_DB)
  contact-weekly   /path/to/contact-weekly.db  (LUCID_CONTACT_WEEKLY_DB)
  contact-daily    /path/to/contact-daily.db   (LUCID_CONTACT_DAILY_DB)
  weigh-in         /path/to/weigh-in.db        (LUCID_WEIGH_IN_DB)
```

The block is **informational**: it is reported in both the text and `--json`
output (as a `job_stores` array), classifies nothing, and never lowers the verdict.
A path that cannot be resolved keeps its row and shows a dash rather than failing
the command — `status` is what you reach for when something is already broken.
The Engine and companion stores — the two with inspection flags
(`--scheduler-db`, `--companion-db`) — are fully inspected. The witness-report and
workout stores have no flags: they are read only for the compose-fallback scan
below, opened read-only at the path printed here, and relocated only by
`LUCID_WITNESS_REPORT_DB` / `LUCID_WORKOUT_DB`. Their periodics and failures are
not inspected. The contact-weekly, contact-daily and weigh-in stores are listed
for their paths alone: each sends fixed, model-free text with no model compose,
so it has no fallbacks to scan, and each is relocated only by its own variable
(`LUCID_CONTACT_WEEKLY_DB`, `LUCID_CONTACT_DAILY_DB`, `LUCID_WEIGH_IN_DB`). The
workout follow-up lives in the workout store beside the daily slot.

**Recent compose fallbacks.** A scheduled compose — the morning and night
companion, the daily workout, the weekly witness report — that cannot use the
model's reply still sends: it falls back to the deterministic message (see
[`../mvp/error-states.md`](../mvp/error-states.md), rows Cf-1 to Cf-3). That send
was delivered but degraded. The run still **succeeded**, so no failure view shows
it, and its job record carries a `compose_fallback` marker naming the reason.
`status` lists those runs in a *Recent compose fallbacks* section, directly after
*Recent runs*:

- **Scope.** The companion, workout, and witness-report job stores, each opened
  **read-only** for this scan only.
- **Bounds.** Runs finalized in the last 7 days, at most 10 entries across all
  three stores, newest first.
- **Line format.** `<time>  <kind>  <reason>`, the time in the report's usual
  local, minute-resolution format. Kinds are the daemon names the supervised log
  uses: `companion-morning` (the morning backstop reports as this too),
  `companion-night`, `workout`, and `witness`. Reasons are `provider_outage`,
  `unusable_reply`, and `safety_tripped`; an unknown reason is shown verbatim. The
  provider error detail is never printed in text — it is in `--json` only.
- **Empty state.** `Recent compose fallbacks: none in the last 7d`.
- **Missing and unreadable stores.** A store that does not exist (that feature was
  never enabled) is skipped silently. One that exists but cannot be read prints a
  single `note:` line under the section, naming the store and its path, and its
  fallbacks are not scanned.
- **Informational.** The section never adds a check, so the verdict and exit code
  are exactly what they would be without it, and a fallback run still counts as a
  success everywhere else. A health cron that wants to notice fallbacks reads
  `compose_fallbacks` in `--json`.

```
Recent runs: no recent failures
Recent compose fallbacks: 2 in the last 7d
  2026-01-06 07:30 UTC  companion-morning  provider_outage
  2026-01-04 18:00 UTC  witness  safety_tripped
```

In `--json` the same data is a top-level `compose_fallbacks` object, part of the
stable JSON contract:

```json
"compose_fallbacks": {
  "window": "168h",
  "count": 2,
  "entries": [
    {
      "kind": "companion-morning",
      "job_kind": "lucid_companion_morning",
      "store": "companion",
      "finished_at": "2026-01-06T07:30:00Z",
      "reason": "provider_outage",
      "error": "provider timed out"
    },
    {
      "kind": "witness",
      "job_kind": "lucid_witness_report_weekly",
      "store": "witness-report",
      "finished_at": "2026-01-04T18:00:00Z",
      "reason": "safety_tripped"
    }
  ]
}
```

| Field | Meaning |
|-------|---------|
| `window` | The scan window as a duration, `"168h"` (7 days). |
| `count` | The number of entries listed (`len(entries)`). |
| `entries` | Always an array (`[]` when there are none), newest first, at most 10. |
| `entries[].kind` | The daemon name: `companion-morning`, `companion-night`, `workout`, or `witness`. |
| `entries[].job_kind` | The raw job kind, e.g. `lucid_companion_morning_backstop`, which tells the morning backstop apart from the primary morning send. |
| `entries[].store` | The job store it was read from: `companion`, `workout`, or `witness-report` — the same names as `job_stores`. |
| `entries[].finished_at` | When the run was finalized, RFC3339 in UTC. |
| `entries[].reason` | `provider_outage`, `unusable_reply`, `safety_tripped`, or an unknown reason verbatim. |
| `entries[].error` | The provider error chain the fallback recorded (never a prompt or message body). JSON only; omitted when empty. |
| `notes` | One string per unreadable store, the same text as its `note:` line; omitted when empty. |

The existing `runs` object (`failures`, `failure_count`) is unchanged: it still
covers the Engine and companion stores' discarded jobs, and a fallback run never
appears in it.

**Exit-code contract (a deliberate override of the [global table](#global-conventions)).**
`scheduler status` is a *graded* command: its exit code is the health verdict,
identical in text and `--json` output, so a health cron or agent can gate on the
code alone without parsing JSON.

| Code | Verdict | Meaning |
|------|---------|---------|
| `0` | `ok` | Healthy — every check passed (or is a benign `unknown`). |
| `1` | `warn` | A benign-but-noteworthy condition (companion disabled, an unverified receipt). |
| `2` | `error` | A real problem (a missing job store, a missed send, the daemon down). |

Warnings are always printed (never swallowed) in both modes. A hard runtime failure
— an unreadable Ledger — still surfaces as a normal error exit.

**Verdict thresholds.** Each check classifies against this table; the report's
verdict is the most severe check — `error` beats `warn` beats `ok`, and an
`unknown` never lowers it:

| Condition | Verdict |
|-----------|---------|
| Companion disabled | `warn` |
| Engine or (required) companion job store missing / unreadable | `error` |
| Engine or (required) companion job store older than this binary | `error` — the line says to restart the scheduler daemon |
| Companion enabled but a configured prompt file is missing | `error` |
| A required periodic inactive or missing while the companion is enabled | `error` |
| An intended-active periodic parked (inactive, paused, or next run stuck in the past) | `error` — the line names `lucid scheduler reconcile` |
| Engine bell inactive while the companion owns the night send | not a fault (*suppressed by companion (intended)*) |
| Evening backstop (`lucid-bell-fallback`) inactive while the companion owns the night send | `error` |
| A companion periodic (`lucid-companion-morning`, `lucid-companion-night`, `lucid-companion-morning-backstop`) parked — inactive, paused, or its next run stuck a full day behind | `error` — the line names `lucid scheduler reconcile` |
| Latest companion receipt present but unverified | `warn` |
| Most-recent already-elapsed window has no receipt, or only a stale one | `error` |
| A recent compose fallback (a delivered but degraded scheduled send) | informational, never lowers the verdict |
| On-disk build newer than the running supervised daemon (stale daemon) | `warn` |
| Daemon not running / not supervised | `error` |
| Supervisor uninspectable on this platform | `unknown` (never lowers the verdict) |

**Best-effort host checks.** The host/supervisor checks (the daemon process, its
supervisor, and a stale supervised binary) run by default but are best-effort: on a
platform where they cannot be inspected — a non-macOS host, or an unreadable
supervisor — each reports `unknown`, never `ok`. An `unknown` check never lowers
the verdict; only a positively detected problem (daemon down, stale binary) does.
So the command is useful on any host and only goes red when something is actually
wrong.

```sh
lucid scheduler status
lucid scheduler status --json
lucid scheduler status --scheduler-db /var/lib/lucid/flywheel.db
```

#### scheduler reconcile

```
lucid scheduler reconcile [--slug <slug>] [--no-fire] [--db <path>] [--companion-db <path>] [--json]
```

Re-arm a **parked** scheduled send. A periodic is parked when it is *intended
active* — the configuration says this send should be running — but the job store
says otherwise: the periodic is inactive, it is paused, or its next run is stuck
in the past so the due scan never reaches it again. That is the state a transient delivery
outage used to be able to leave behind, and it is silent: nothing is broken, a
send simply never comes again. `reconcile` is the sanctioned repair, through the
binary, so the durable job store is never hand-edited
([ADR-0004](../adr/0004-core-dependencies.md) — it is disposable machinery, and
the binary owns its shape).

`lucid scheduler run` performs this same pass at startup, so a restart normally
repairs drift on its own. This command is the on-demand lever for the times you
do not want to bounce the daemon — and the one
[`scheduler status`](#scheduler-status) points at when it reports a parked
periodic.

**It spans both job stores.** The pass covers the Engine store **and** the
companion store by default — the same two
[`scheduler status`](#scheduler-status) inspects. The two commands are a matched
pair: `status` names a parked send, `reconcile` re-arms it. A repair lever that
reached only half of what the report can name would leave the other half with a
fault and no remedy, so it reaches both.

**The intended-active guard.** Whether a periodic *should* be running is derived
from configuration, per slug — never guessed from the job store:

| Slug | Store | Intended active when |
|------|-------|----------------------|
| `lucid-tripwire` | engine | always — the morning dead-man is unconditional |
| `lucid-bell` | engine | the companion is **disabled** |
| `lucid-bell-fallback` | engine | the companion is **enabled** |
| `lucid-companion-morning` | companion | the companion is **enabled** |
| `lucid-companion-night` | companion | the companion is **enabled** |
| `lucid-companion-morning-backstop` | companion | the companion is **enabled** |
| anything else | — | never — an unrecognized slug is left untouched |

The guard is what keeps the command from fighting a deliberate configuration: a
bell suppressed because the companion owns the evening send is *intended
inactive*, so `reconcile` leaves it inactive and says so. It re-arms what was
parked; it never re-enables what you turned off.

The companion's three are unconditional within their own store, because the
companion node only runs at all when the companion is enabled — there is no
setting that trades one companion window for another, the way the bell and its
backstop trade the evening.

**What counts as stuck.** An active periodic whose next run has just passed is
*due*, not parked — the scheduler advances its cursor past now on the next tick.
Only a cursor a full day behind (an entire daily occurrence elapsed with nothing
advancing it) reads as stuck, so a running daemon between its mark and its next
poll is never mistaken for a broken one.

**The missed occurrence fires.** Re-arming leaves the stale cursor in place, so
the next tick delivers the send that was missed — late, but delivered. Pass
`--no-fire` to skip it and resume from the next scheduled occurrence instead. The
periodic is moved in place, so its history is kept. A **paused** periodic always
resumes at its next scheduled occurrence, with or without the flag: what a pause
held back is never sent.

| Flag | Effect |
|------|--------|
| `--slug <slug>` | Reconcile one periodic instead of all of them. Matches across **both** stores. An unknown slug is a no-op, never a silent guess. |
| `--no-fire` | Re-arm without delivering the missed occurrence: the cursor is reset forward and the next send is the next scheduled one. |
| `--db <path>` | Path to the **Engine** job store — unchanged. Same resolution as `run`: flag → `LUCID_SCHEDULER_DB` → the default under the OS user-config dir. |
| `--companion-db <path>` | Path to the **companion** job store. Same resolution as [`status`](#scheduler-status)'s flag of the same name: flag → `LUCID_COMPANION_DB` → the default under the OS user-config dir. |
| `--json` | Emit `{stores: [{name, path}], reconciled: [{store, slug, was_active, next_run, fires_missed}], scanned}`. `next_run` is RFC3339 in UTC; the text output prints it in the host's local zone. |

`--db` still means the Engine store and nothing else, so no existing invocation
changes behavior — a command that repaired the Engine before repairs the Engine
now, and additionally reaches the companion. Every re-armed row names the store
it came from, in the text output and in `--json`. The `--json` keys that existed
before are unchanged: `reconciled[]` rows keep `slug`, `was_active`, `next_run`,
and `fires_missed`, `scanned` keeps its meaning as a total, and the `store` field
and the top-level `stores` array are additions beside them.

**When the companion store isn't there.** With the companion **disabled**, its
store is skipped outright and the output says so — there is nothing to repair. With
the companion enabled but its store absent (the daemon has never run), the store
is **named, not fatal**: the line reports it missing, the Engine's result stands,
and the command still succeeds. Passing `--companion-db` explicitly changes that —
you named that target, so a missing file there is an error, exactly as it is for
`--db`.

**After an upgrade, restart the daemon first.** `reconcile` migrates the stores it
opens, and a daemon still running the older `lucid` can misread a migrated store
([Upgrading with the scheduler installed](install.md#upgrading-with-the-scheduler-installed)).

**Safe to repeat.** It is idempotent — running it when nothing is parked
changes nothing and reports nothing re-armed. It never creates a duplicate
periodic, never edits a cron expression, never moves a healthy periodic's next
run, and never touches a slug outside the table above. It sends nothing itself:
it re-arms the periodic, and the daemon's next tick does the sending.
Deterministic, no model.

```sh
lucid scheduler reconcile                                  # repair everything parked, both stores
lucid scheduler reconcile --slug lucid-tripwire            # just the morning dead-man
lucid scheduler reconcile --slug lucid-companion-morning   # just the morning companion
lucid scheduler reconcile --no-fire                        # re-arm, skip the missed send
lucid scheduler reconcile --json
```

#### scheduler install

```
lucid scheduler install [--out <dir> | --apply] [--force] [--json]
                        [--lucid <path>] [--hush <path>] [--scheduler-db <path>]
                        [--supervise-config <path>] [--hush-server <url>] [--machine-index <n>]
```

Lay down the supervised-daemon artifacts that keep `scheduler run` alive across
reboots: a launchd job that runs **`hush supervise`**, and the hush supervise
config it reads. The launchd job never names `lucid` — hush injects the harness
token at spawn and execs the scheduler, so the binary stays credential-dumb
([ADR-0005](../adr/0005-secrets-management.md)). The rendered artifacts **name**
`LUCID_HARNESS_TOKEN` (in the supervise `scope`) and **carry no value**; the two
logical channel IDs are non-secret env (`LUCID_USER_CHANNEL_ID`,
`LUCID_WITNESS_CHANNEL_ID`), read from the environment, never from `lucid.json`.

Every render is linted by the `deploy` package before it is shown or written, so
an artifact that failed its dry-run is never emitted. The command is opt-in about
host mutation — three modes, one flag-gated command:

| Mode | Effect | Platform |
|------|--------|----------|
| `lucid scheduler install` (default) | Render + lint + **print** both artifacts to stdout. Zero mutation. | any |
| `lucid scheduler install --out <dir>` | Render + lint + **write** both files to `<dir>`. No load. | any |
| `lucid scheduler install --apply` | Write the plist to `~/Library/LaunchAgents/`, the supervise config to `~/.hush/supervisors/lucid-scheduler.toml`, `launchctl bootstrap`, and verify. | macOS |

| Flag | Effect |
|------|--------|
| `--out <dir>` | Write the two files to `<dir>` instead of printing. Mutually exclusive with `--apply`. |
| `--apply` | Perform the host install (macOS). On a non-macOS host it returns an unsupported-host error and prints the manual guidance instead. |
| `--force` | On `--apply`, replace an already-loaded job (`bootout` then `bootstrap`) instead of refusing. |
| `--lucid <path>` | The lucid binary the child command runs (default: this executable, symlinks resolved). |
| `--hush <path>` | The hush binary launchd execs (default: `hush` on `PATH`, else a placeholder + a "hush not on PATH" note). |
| `--scheduler-db <path>` | The job store the plist pins as `LUCID_SCHEDULER_DB` (default: the daemon's resolved path, so `scheduler status` never reports drift). |
| `--supervise-config <path>` | Where the supervise config is written / referenced (default: `~/.hush/supervisors/lucid-scheduler.toml`). |
| `--hush-server <url>` / `--machine-index <n>` | Fill the supervise `server_url` / `client_machine_index`; unset keeps the example defaults and notes to edit them. |

`--json` emits `{plist, supervise, hush_present, notes}` (the rendered bodies,
whether hush was found, and any provisioning notes). On `--apply` success the
command reuses the `scheduler status` host probe and points you there —
**success is the launchd job loaded**, not a momentary process, so the launchd
spawn race never reads as a false negative. When `hush` is absent the artifacts
are still laid down but the command does **not** claim success (a supervised send
needs the token hush injects).

```sh
lucid scheduler install                    # inspect the artifacts (no mutation)
lucid scheduler install --out ./deploy-out # write them for review
lucid scheduler install --apply            # install + load the launchd job (macOS)
```

#### scheduler uninstall

```
lucid scheduler uninstall [--dry-run] [--label <label>] [--json]
```

Tear the launchd job down: `launchctl bootout` then remove the plist. It is
**idempotent** — an already-absent job or plist is a clean no-op, not an error —
and never touches `~/.lucid/` or the disposable job store. On a non-macOS host it
prints manual guidance. `--dry-run` reports what it would remove and touches
nothing; `--label` overrides the job label (default `com.lucid.scheduler`).

```sh
lucid scheduler uninstall --dry-run        # preview
lucid scheduler uninstall                  # bootout + remove the plist (macOS)
```

### storm

```
lucid storm <clause-label|unwritten|end> [--day <date>] [--json]
lucid storm backfill-episodes [--dry-run] [--json]
```

Declare or end a **storm** — the pre-committed incapacity state
([`../mvp/engine-module.md`](../mvp/engine-module.md) §Commands): witness-confirmed
within 72h, bounded (14 days, one renewal), never retroactive. `lucid storm <label>`
declares a fresh storm (pending witness confirmation) or renews a standing one
(allowed once); `lucid storm end` ends a standing storm early. While a storm stands,
misses spend no budget and the stake is stayed. Clause labels are opaque tokens
registered in `storm.json` (the words live in the Charter) and may contain spaces —
trailing arguments are joined, so `lucid storm wrist flare` is one label. Every
accepted command appends to `storm.json` and rebuilds `status.json`. Deterministic,
no model.

A rejection — an unknown label, a second renewal, or `end` with no standing storm —
is a no-op: it prints the fixed copy to stderr and exits `1`, writing nothing.
`--json` emits `{event, label, through, rejected}` (`event` is `declared`, `renewed`,
or `ended` on success; a rejection carries `rejected: true`).

| Flag | Effect |
|------|--------|
| `--day <date>` | Date the storm event itself — available on **declare, renew, and end** — using the shared grammar on the strict tier ([Backdating with --day](#backdating-with---day)). The case it exists for is the honest one: on the days a storm is worst, declaring it at the time is exactly what you could not do. The `through` date follows from the backdated instant, and a renew or end dated to a moment when no storm stood is rejected as before. Storm history is folded in order, so an event dated **before the last recorded storm event** is rejected as incoherent and nothing is written. |

```sh
lucid storm wrist-flare
lucid storm unwritten
lucid storm end
lucid storm unwritten --day @yesterday
lucid storm wrist-flare --json
```

#### `storm backfill-episodes`

Mint a stable **episode** id for each storm run that predates the episode index —
so `storm:<id>` linking has a durable target. An episode is one run of the storm
history (a `declared` / `entered` opener through its terminal event, or a
still-open trailing run); its identity lives in a new `episodes[]` index in
`storm.json`, **never** as a new `history[]` event, so `status.json` is provably
unchanged (see [`../mvp/engine-module.md`](../mvp/engine-module.md)
§`storm.json`). Like [`anchor backfill-ids`](#anchor) it **appends only**, is
**idempotent**, and is **never automatic**.

| Flag | Effect |
|------|--------|
| `--dry-run` | Print the episode ids that would be minted and write **nothing**. |

`--json` emits `{planned: [<episode>...], written}`.

Because a clause label is an opaque token, a Charter clause could in principle be
named `backfill-episodes` — the subcommand **shadows** that literal label. Cite
such a clause by any other registered label; the reserved word is the maintenance
verb.

```sh
lucid storm backfill-episodes --dry-run
lucid storm backfill-episodes
```

### profile

```
lucid profile <name> [--json]
```

Switch to a named clock profile defined in `chain.json`
([`../mvp/engine-module.md`](../mvp/engine-module.md) §Commands): `bell`, `tripwire`,
and `rollover` move together. The switch is sticky, recorded in `profile.json`'s
append-only history, and effective from the **next** logical day — never the current
one, so a switch after tonight's bell cannot move tonight's clocks. Deterministic, no
model. An undefined profile name is rejected with no disk effect: it prints the fixed
copy to stderr and exits `1`. `--json` emits `{from, to, effective, rejected}`
(`effective` is the logical day the switch takes hold).

```sh
lucid profile travel
lucid profile default --json
```

### person

```
lucid person <name> [--json]
lucid person create <name...> [--dob <YYYY-MM-DD>] [--relationship <text>] [--relationship-file <path>] [--note <text>] [--note-file <path>] [--json]
lucid person merge <source> <target> [--json]
lucid person alias <subject> <form> [--json]
lucid person rename <subject> <new-name...> [--json]
lucid person set <subject> [--dob <YYYY-MM-DD>] [--relationship <text>] [--relationship-file <path>] [--note <text>] [--note-file <path>] [--json]
lucid person off-limits <subject> [--restore] [--json]
lucid person dormant <subject> [--reason-file <path>] [--restore] [--json]
lucid person claim <subject> <form> [--force] [--json]
lucid person release <subject> <form> [--json]
lucid person move-ref <raw_id> [--from <subject>] --to <subject> [--json]
lucid person reconcile [--all] [--json]
```

`lucid person <name>` is a deterministic person join
([`../mvp/data-model.md`](../mvp/data-model.md);
[`../mvp/scope.md`](../mvp/scope.md) §4) over the people record, its mention counts,
the accepted insights citing entries that mention them, and a dominance line. Pure
**read** — it never calls a model and never writes, and the output is byte-stable
across repeated runs on the same store (S-22). Names may contain spaces (trailing
arguments are joined). An exact `person_key` is **also a valid lookup identifier** —
resolved before `display_name`/`aka[]` (a tombstone key resolving forward to its
canonical record), so `lucid person <person_key>` prints that person's view rather
than the §P-1 empty state. A name resolves to **who it means now**
([§"Resolving a subject"](#resolving-a-subject)): the form's active claimant, else
the one active person who holds it. It **always exits `0`**: a no-match (§P-1),
several matches (§P-2, candidates listed), a single match, and an off-limits person
(§P-3, raw record only — mentions and dates, nothing derived) are all read outcomes
carried in the result, never errors. `--json` emits `{query, matched,
multiple_matches, candidates:[{person_key, display_name, first_seen_at}],
off_limits, person_key, text}`. When the person has [`contact`](#contact) events,
the view adds one check-in line — the cadence (or paused / retired) and the last
contact, e.g. `Check-ins: every 4 weeks — last caught up 2026-09-28` — and an
omitempty `contact` object under `--json`, in the off-limits raw view too, since it
is your own record; a person with no contact events renders exactly as before. The
object is `{state, cadence, cadence_days, last_contact}`: `state` is `active`,
`paused`, `retired` or `none` (contact logged, no cadence); `cadence` and
`cadence_days` are the most recent window, left out when none was ever set; and
`last_contact` is the last non-voided contact day, or `null`.

**Dormant people** ([`person dormant`](#person-dormant)) never beat an active
person for a name. In a §P-2 candidate list they rank last and are labeled —
`Sam (first seen 2023-03-04, dormant)`. A dormant person's own view adds one line
after its first line:

```text
Dormant since 2026-11-17 — an old contact from one passing mention
```

or `Dormant since 2026-11-17.` when no reason was recorded. A view that resolves
to an **active** person names any dormant person who shares the queried form, also
right after its first line:

```text
"Sam" also names a dormant person: "Sam" (person_s-oak).
```

With more than one: `"Sam" also names dormant people: "Sam" (person_s-oak); "Sam"
(person_s-oak-2).` Under `--json` the view adds `dormant: true` for a dormant
person, `dormant_also: [{person_key, display_name}]` for that line, and
`dormant: true` on a dormant candidate — each left out otherwise, so a Ledger with
no dormant people renders exactly as before.

```sh
lucid person "Sam Rivera"
lucid person Alex --json
```

People records are **capture-first**: they appear as you mention people, and a
`person_key` is an unsalted slug of the normalized display name — so a nickname
("Sammy") and a full name ("Sam Rivera") of the same person can land as two
disconnected records. The write verbs below are the **curate** surface that
reconciles them, modeled as **append-and-redirect** (§"Merge & redirect"):
nothing is ever deleted, and `lucid person <any form>` ends up resolving to one
canonical record with correct aggregate counts. Four of them — `dormant`,
`claim`, `release` and `move-ref` — settle **who a name means** instead: who
matters now, which person a bare name goes to, and where one misfiled mention
belongs. They append to the separate identity log
([`../mvp/data-model.md`](../mvp/data-model.md) §"Identity log") and never touch a
people record. Every write verb is deterministic and model-free, decides its
rejection from the store before any write, and prints an inventory-only ack (no
evaluative language). All accept `--json`, which emits a projected view of the
record, never the raw storage struct.

#### Resolving a subject

A verb takes its subject — a `person_key` or a name — in one of two ways
([`../mvp/data-model.md`](../mvp/data-model.md) §"Resolving a bare name"):

- **Who it means now** — `lucid person <name>`, the [`contact`](#contact) verbs,
  [`gratitude`](#gratitude) `--person` and `thank`, and the `--people` refs of
  `obs memory`. An exact key wins (a tombstone key resolves forward); then the
  form's active claimant ([`person claim`](#person-claim)); then the one
  **active** person whose `display_name` or `aka[]` is the form. When only
  dormant people hold the form, a one-word name goes to the one active person
  with that first name, and otherwise to the dormant holder, labeled. Two or more
  active holders are ambiguous: the read lists them (§P-2), and a write is
  refused naming the candidate keys (§P-5). These never create a person.
- **Record targeting** — every curation write: `merge`, `alias`, `rename`, `set`,
  `off-limits`, `dormant` (and its `--restore`), `claim`, `release` and
  `move-ref`. A write names a *record*, so an exact key wins, then an exact
  `display_name`/`aka[]` match across active **and dormant** records, with
  redirect tombstones skipped. No match is refused (§P-4). More than one match —
  or a match that **disagrees** with who the name means now, say an old "Sam"
  record while a bare "Sam" has been claimed for "Sam Rivera" — is refused, and
  the error names the candidate keys, active first and each dormant one marked
  ` (dormant)` (§P-5). The verb never guesses which person you meant.
  `person dormant <subject> --restore` considers **only** dormant records, so
  `lucid person dormant Sam --restore` reaches the old "Sam" even after a bare
  "Sam" means someone else.

[`link`](#link) and [`attach`](#attach) `--to person:` take only an exact
`person_key`.

#### `person create`

Deliberately record a known person — the one path that **mints** a people
record without waiting for a mention. People are otherwise **capture-first**:
a record appears only as a side effect of `lucid structure` extracting a
mention (a model call). `person create <name>` is the deterministic,
**model-free** alternative for registering a contact on purpose — importing a
known list, backfilling ahead of time, or seeding the registry at setup — with
**no LLM call** and no synthetic seed entry. Trailing words join into the name,
as with `rename`. This is a bounded carve-out to the extractive-only boundary
([`../mvp/data-model.md`](../mvp/data-model.md) §"Deliberate creation");
extraction stays the default way people appear.

Unlike the verbs below, `create` does **not** resolve an existing subject — it
**derives** the `person_key` with the same unsalted-hash function the People
routine uses, so a later bare mention of the same name in `lucid structure`
folds into the record you created rather than forking a duplicate, and
`person reconcile` finds nothing to flag. A deliberately-created,
never-mentioned person is a well-formed record — `entry_refs: []`,
`first_seen_at = last_seen_at =` the creation date, `aka: [<name>]` — that
passes `lucid validate` and renders as "Mentioned in 0 entries …"; the first
real mention widens the seen window.

Creating a name whose derived key already names a live record (or resolves
forward through a redirect tombstone) is an **idempotent no-op**: it exits `0`
with an "already recorded" ack, forks no second record, and never rewrites the
existing record's fields — so re-running an import is safe. (To enrich an
existing person, use `person set`.) The one exception is a **dormant** holder:
when every record that holds the name is dormant ([`person dormant`](#person-dormant)),
`create` mints a fresh active record under the next free collision suffix
(`person_s-oak-2`) instead of returning the dormant one, and never routes to a
person who only shares the first name. Restoring the old record later leaves the
name with two active holders — ambiguous until a [`claim`](#person-claim) or a
`dormant` settles it.

`create` accepts the same **user-authored durable-field** flags as
[`person set`](#person-set) — `--dob` (a civil `YYYY-MM-DD`), `--relationship`,
`--note`, plus the `--relationship-file`/`--note-file` siblings — so a contact
can be minted and enriched in one call; name-only creation is valid when no
flags are passed. Those fields apply only when a **new** record is minted (see
the idempotent no-op above), never on an already-recorded name. A `--dob` that
is not a civil date is rejected (§P-9), and the file/inline flag rules match
`person set` exactly.

```sh
lucid person create "Sam Rivera"
lucid person create "Sam Rivera" --relationship colleague --dob 1990-04-12
lucid person create "Sam Rivera"   # again → exit 0, "already recorded"
```

#### `person merge`

Fold <source> into <target> — the repair for a nickname/full-name split. The
target absorbs the source's `aka[]`, its `display_name`, and its `entry_refs[]`;
the seen window widens to cover both; any off-limits mark carries across. The
source record is **rewritten as a redirect tombstone** pointing at the target —
so a later bare mention of the merged-away form resolves forward to the one
canonical record, and `lucid person <that form>` returns a single match rather
than the pre-merge §P-2. Nothing is deleted. Merging is idempotent, and every
tombstone that already pointed at the source is flattened onto the target, so
the chain stays a single hop. Merging a person into themselves is rejected
(§P-6).

Merge also keeps the identity log valid. The target keeps its status; a dormant
source is made active again, so no status sits on a tombstone; and each form the
source claims moves to the target — or is released when another active person
holds that form exactly. The ack then adds `Claims moved: "Sammy".` and/or
`Claims released: "Sam" (another active person holds it).` (several forms are
joined with `, `). A merge of two people with no status and no claims acks
exactly as before.

#### `person alias`

Record another written form on a person without waiting for it to be captured.
The form is added to the subject's `aka[]`, and a redirect tombstone is planted
at the form's derived slug **when that slug is free or already this person's**,
so a future bare mention of the form resolves here. If the form already resolves
to a *different* live record, the verb refuses (§P-7) rather than hijack the
other person's slug — merge them instead if they are the same, or
[`claim`](#person-claim) the form if they are different people. Idempotent: an
alias already recorded is a no-op ack.

#### `person rename`

Change a person's `display_name`; the old form folds into `aka[]`. The
`person_key` **does not change** — it is a stable id and a mutable address, the
same model as [`anchor rename`](#anchor) and [`self move`](#self). Trailing words
join into the new name. Renaming onto a name that already uniquely identifies a
*different* live record is rejected (§P-8): a rename never creates a duplicate
identity — use `merge` if they are the same person. (Two people who
*coincidentally* share a name from capture are the intentional §P-2 state and are
left untouched.)

#### `person set`

Record the **user-authored durable fields** on a person: `--dob` (a civil
`YYYY-MM-DD`), `--relationship` (a free-text label like `colleague`), and
`--note` (free text). These never touch identity — no key, no `aka[]`, no
merge — and they are the one carve-out to the people record's extractive-only
boundary: they exist only because you typed them, and no agent ever infers them.
A `--dob` that is not a civil date is rejected (§P-9). Setting a field again
overwrites it; passing no flag leaves that field unchanged.

`--relationship` and `--note` each have a `--…-file` sibling —
`--relationship-file <path>` and `--note-file <path>` — that reads the field's
value from a file path, or from `-` (stdin). This keeps shell metacharacters and
multiline content off the command line (where quoting can truncate or mangle
them), consistent with the other free-text write verbs. An inline flag and its
file sibling are mutually exclusive for the same field, and an empty file is
rejected — clear a field with the inline `--relationship ""` / `--note ""`.

#### `person off-limits`

Mark a person off-limits to inference (`--restore` clears it) — the CLI writer
for the P-3 redaction registry, which previously had no verb. While off-limits,
`lucid person <name>` renders the raw record only (mentions and dates, nothing
derived) and the person is redacted from every agent slice. Nothing is deleted.
Idempotent: marking someone already off-limits, or restoring someone who is not,
is a no-op ack, not an error. Off-limits and [`dormant`](#person-dormant) are
independent flags.

#### `person dormant`

Mark a person **dormant** — not who you mean now — without deleting anything;
`--restore` makes them active again. It is the fix for a name that belongs to
someone who no longer matters: once an old "Sam" is dormant, a new bare "Sam" no
longer folds into them ([Resolving a subject](#resolving-a-subject)) and goes to
the one active Sam instead. The write appends one `status` event to the identity
log and changes nothing else: every mention, `entry_refs` id, contact event,
user-authored field and off-limits mark is kept, and `--restore` returns the
person exactly as they were. Dormant and [`off-limits`](#person-off-limits) are
independent — a person can be both, and each toggles on its own.

While dormant, a person:

- never wins a bare name against an active person, and ranks last, labeled
  `dormant`, in every candidate list;
- is left out of `contact due` (its rows and birthdays), the Monday who's-due
  post, and `person reconcile` merge suggestions — `contact due --all` and
  `person reconcile --all` include them, labeled;
- is still reached by `person_key`, by an exact name no active person holds, and
  by every record-targeting verb; agent slices, insights and the dominance line
  are unchanged.

`--reason-file <path>` (`-` reads stdin) records why, as one line shown on the
person view (`Dormant since 2026-11-17 — <reason>`). More than one line is
refused (§P-9), an empty file is the shared file-flag usage error, and
`--reason-file` does not combine with `--restore` (a usage error, exit `2`).

```text
"Sam" is now dormant — the record and its history are kept (identity_2026_11_17_a).
"Sam" is active again (identity_2026_11_17_d).
```

If the person claims any forms ([`person claim`](#person-claim)), a second line
says what happened to the claims: `Their claim on "Sam" is inert while they are
dormant.` on `dormant`, and `Their claim on "Sam" is active again.` on `--restore`
(with more than one: `Their claims on "Sam", "Sammy" are inert while they are
dormant.` / `… are active again.`). A dormant or restore write also settles held
mentions — see [The identity receipt](#the-identity-receipt). Repeating either
form is a no-op ack with no receipt: `"Sam" is already dormant — nothing to
change.` / `"Sam" is already active — nothing to change.`

```sh
lucid person dormant Sam --reason-file reason.txt
lucid person dormant person_s-oak --restore
```

#### `person claim`

Say **who a bare name means**. `lucid person claim <subject> <form>` makes every
mention of `<form>` resolved **from now on** go to `<subject>` —
`lucid person claim "Sam Rivera" Sam` means a bare "Sam" is Sam Rivera. Quote a
multi-word subject or form. The claim lives in the identity log and never
touches `aka[]`, a people record, or any past mention: entries already filed stay
where they are (move one with [`move-ref`](#person-move-ref)). A form has at
most one claimant.

A claim is refused (§P-10) when a **different active** person holds the form —
its slug holder, an exact `display_name`/`aka[]` holder, or its current
claimant. The refusal names them and the remedy: make them dormant, or pass
`--force`. A dormant holder, a dormant claimant, and someone who only shares the
first name never block a claim. `--force` claims the form anyway: a displaced
claimant is released first, everyone overridden stays active and reachable by
`person_key` or full name, and the receipt names them. A dormant claimant's
claim is **inert** — it stays recorded and takes effect again on `--restore` —
and claiming a form whose claimant is dormant releases that claim first.

```text
A bare "Sam" now means "Sam Rivera" — earlier mentions stay where they are (identity_2026_11_17_b).
```

A forced claim adds `Overrode "Sam" (person_s-oak); still active and reached by
person_key.` (several people are joined with ` / `), and replacing a dormant
claimant adds `Released the dormant claimant "Sam" (person_s-oak).` Claiming a
form the person already claims is a no-op ack with no receipt: `"Sam Rivera"
already claims "Sam" — nothing to change.`

```sh
lucid person claim "Sam Rivera" Sam
lucid person claim person_s-river Sam --force --json
```

#### `person release`

End a claim. `lucid person release <subject> <form>` stops `<form>` meaning
`<subject>` by claim, for mentions resolved from now on; nothing already filed
moves.

```text
Released "Sam" from "Sam Rivera" — a bare "Sam" no longer means them by claim (identity_2026_11_17_c).
```

Releasing a form the person does not claim is a no-op ack with no receipt:
`"Sam Rivera" does not claim "Sam" — nothing to release.`

#### `person move-ref`

Repair **one** misfiled mention without hand-editing anything.
`lucid person move-ref <raw_id> --from <subject> --to <subject>` appends one
`move_ref` correction to the identity log, and every read then shows that
entry's mention under `--to` only: the `/person` count, entry list and insight
join, the dominance line, the `/reflect gate` panel, the Reflection slice, and
reconcile. The raw entry, its processed artifact and both people records are
never rewritten, and a `lucid structure --force` re-run does not undo the
correction. `--to` must already be a person — otherwise the move is refused with
the `person create` pointer (§P-4). The undo is the reverse move-ref.

Leave out `--from` to settle a **held** mention (§P-11) — a mention capture
could not assign to one person: `lucid person move-ref <raw_id> --to <subject>`
pins that raw entry's one held mention to `--to`. The move is refused (§P-12),
before anything is written, for an unknown raw id, a raw entry with no mention
under `--from`, `--from` equal to `--to`, or — without `--from` — a raw entry
with no held mention or more than one.

```text
Moved the mention in raw_2026_11_18_21_40 from "Sam" (person_s-oak) to "Sam Rivera" (person_s-river) (identity_2026_11_19_a).
Pinned the held "Sam" in raw_2026_11_18_09_00 to "Sam Rivera" (person_s-river) (identity_2026_11_19_b).
```

```sh
lucid person move-ref raw_2026_11_18_21_40 --from Sam --to "Sam Rivera"
lucid person move-ref raw_2026_11_18_09_00 --to person_s-river --json
```

#### The identity receipt

`dormant`, `--restore`, `claim`, `release` and `move-ref` are curation writes on
the same strict tier as `merge` and `rename`. Every successful write returns an
`identity_YYYY_MM_DD_<slot>` receipt — the id of the event it appended — in its
ack and under `--json`; a no-op ack carries none.

**Held mentions get settled.** A `claim`, `release`, `dormant` or `--restore`
write re-resolves the held mentions (§P-11) of every form it affects, by
capture's rules, and pins each one that now resolves to exactly one person. It
never creates a person, so a held mention that would need a new record stays
held. The ack lists what it pinned and how many held mentions of those forms are
still held:

```text
Pinned 1 held mention:
- raw_2026_11_18_09_00 "Sam" → "Sam Rivera" (person_s-river)
1 mention is still held — see lucid person reconcile.
```

The plural forms are `Pinned 2 held mentions:` and `2 mentions are still held —
see lucid person reconcile.`; each part is left out when its count is zero. A
pinned mention moves again only through `move-ref`.

`--json` emits one shape for all five writes, in this field order:

| Field | Meaning |
|-------|---------|
| `receipt_id` | The appended event's id; left out on a no-op. |
| `person_key` / `display_name` | The subject: the person made dormant or restored, the claimant, or the `move-ref` target. |
| `status` | `dormant` or `active` — on `dormant` / `--restore` only. |
| `form` | The claimed or released form — on `claim` / `release` only. |
| `displaced` | `[{person_key, display_name}]` — the people a `--force` claim overrode; only on a forced claim. |
| `raw_id` / `from` / `to` | On `move-ref` only; `from` is left out when `--from` was. |
| `pinned` | `[{raw_id, form, person_key}]` — the held mentions this write settled; always an array. |
| `still_held` | How many held mentions of the affected forms are still held; always a number. |
| `ack` | The prose ack, verbatim. |

```json
{
  "receipt_id": "identity_2026_11_17_b",
  "person_key": "person_s-river",
  "display_name": "Sam Rivera",
  "form": "Sam",
  "pinned": [{"raw_id": "raw_2026_11_18_09_00", "form": "Sam", "person_key": "person_s-river"}],
  "still_held": 0,
  "ack": "A bare \"Sam\" now means \"Sam Rivera\" — earlier mentions stay where they are (identity_2026_11_17_b).\nPinned 1 held mention:\n- raw_2026_11_18_09_00 \"Sam\" → \"Sam Rivera\" (person_s-river)"
}
```

#### Errors

Each write verb prints a fixed reason, exits `1`, and writes nothing:

- **A subject no live record holds** (§P-4) — the error names the remedy. A
  `move-ref --to` names the `person create` pointer.
- **A subject matching more than one live record, or disagreeing with who the
  name means now** (§P-5) — the error names the candidate keys, dormant ones
  marked ` (dormant)`, so the retry is exact; the verb never guesses.
- **`merge` of a person into themselves** (§P-6).
- **`alias` onto a form that already belongs to another person** (§P-7).
- **`rename` onto a name that already identifies another person** (§P-8).
- **Blank input, a `set`/`create --dob` that is not `YYYY-MM-DD`, or a dormant
  reason of more than one line** (§P-9).
- **`claim` of a form a different active person holds, without `--force`**
  (§P-10) — the error names them and the remedy.
- **`move-ref` that cannot apply** (§P-12) — an unknown raw id, no mention under
  `--from`, `--from` equal to `--to`, or, without `--from`, no held mention or
  more than one.

`--reason-file` together with `--restore` is a usage error (exit `2`). `create`
mints identity rather than resolving a subject, so it never raises §P-4/§P-5
(nor §P-6/§P-7/§P-8): creating an already-recorded name exits `0` as an
idempotent "already recorded" ack, not an error (§P-9 is the only rejection it
can raise).

#### `person reconcile`

List likely-duplicate people and a suggested merge for each — the detector that
catches the split `merge`/`alias` fix by hand — followed by the identity loose
ends, each with its one-command fix. It is a pure **read**: no model, no writes,
byte-stable across runs (S-22), and off-limits people are excluded from every
line. A pair is suggested only on a corroborating signal: a **shared written
form** (a normalized `display_name`/`aka[]` in common), a **nickname-map link**
between first names (`Mike` ~ `Michael Torres`), or a **diminutive** — a strict
prefix of three or more letters (`sam` ⊂ `sammy`). Co-occurrence in the same
entry is deliberately *not* a signal — people seen together are usually different
people. Each unordered pair is listed once, with a suggested merge direction (the
record with fewer mentions folds into the one with more; ties break by later
first-seen, then key) and the exact `lucid person merge` command to run. Dormant
people are left out of merge suggestions unless you pass `--all`, which includes
them, each marked `, dormant` inside its parentheses. It changes nothing — you
decide.

Three more kinds of finding follow the pairs, each only when there is something
to list:

- **First-name overlaps.** A one-word form exactly one active person holds,
  while another active person has that form as their first name — a bare "Sam"
  goes to the old "Sam" while "Sam Rivera" is also a Sam. If they are one person,
  merge them; if not, claim the name for the one you mean, or make the other
  dormant. When the two are already a merge suggestion the overlap attaches to
  it; otherwise it is listed under `First-name overlaps`. It drops once the form
  is claimed or either person is dormant. A form no one holds exactly is never
  listed, and a shared first name never holds a mention back — this is advice,
  not a hold.
- **Held mentions** (§P-11) — each mention capture could not assign, with its
  raw id, the people it could mean, and the fixes, where `<key>` is the
  candidate you mean.
- **Dormant look-alikes** — an active person who shares an exact written form
  with a dormant one, often the same person mentioned again after the old record
  went dormant. The fix restores the dormant record and merges the new one into
  it. Under `--all`, when the two are already a merge suggestion, the restore
  step attaches to it instead.

A synthetic Ledger with an old "Sam", "Sam Rivera", "Jo" and "Jo Lee", a
"Riley" mention that both "Riley" and "Riley Moss" (who has "Riley" in `aka[]`)
hold, and a new "Casey" alongside a dormant "Casey":

```text
Found 2 likely-duplicate pairs — review each; nothing has changed:
- "Riley Moss" (person_r-moss) and "Riley" (person_r-dune) — share the written form "riley".
    → lucid person merge person_r-dune person_r-moss
- "Sam Rivera" (person_s-river) and "Sam" (person_s-oak) — similar names ("samrivera" ~ "sam").
    → lucid person merge person_s-oak person_s-river
  Or keep them apart: a bare "Sam" goes to "Sam" (person_s-oak, first seen 2023-03-04), and "Sam Rivera" (person_s-river) also has the first name "Sam".
    → lucid person claim person_s-river "Sam"
    → lucid person dormant person_s-oak
Held mentions — counted for no one until you settle each:
- raw_2026_11_18_09_00: "Riley" could mean "Riley" (person_r-dune) / "Riley Moss" (person_r-moss).
    → lucid person claim <key> "Riley"
    → lucid person dormant <key>
    → lucid person move-ref raw_2026_11_18_09_00 --to <key>
First-name overlaps — a bare name goes to one person while another shares that first name:
- A bare "Jo" goes to "Jo" (person_j-fern, first seen 2025-06-01), and "Jo Lee" (person_j-lark) also has the first name "Jo".
    → lucid person claim person_j-lark "Jo"
    → lucid person dormant person_j-fern
Dormant look-alikes — an active person shares a written form with a dormant one:
- "Casey" (person_c-reed) shares the written form "casey" with the dormant "Casey" (person_c-wave). If they are the same person:
    → lucid person dormant person_c-wave --restore
    → lucid person merge person_c-reed person_c-wave
```

With no pairs the first line is `No likely-duplicate people found.`, and the
sections that follow are unchanged. The sections are never separated by blank
lines, and a Ledger with nothing beyond pairs prints exactly what it always has.
Under `--all` a dormant look-alike that is also a pair attaches to it as:

```text
- "Casey" (person_c-wave, dormant) and "Casey" (person_c-reed) — share the written form "casey".
    → lucid person merge person_c-reed person_c-wave
  "Casey" (person_c-wave) is dormant — restore them before merging:
    → lucid person dormant person_c-wave --restore
```

Ordering is fixed: pairs by their two keys, held mentions by raw id then form,
overlaps by form then the two keys, and dormant look-alikes by the active key then
the dormant key.

`--json` emits `{candidates: [{source_key, source_display_name, target_key,
target_display_name, reason, suggested_merge}]}` — an empty array, never null,
when the store is clean — plus these keys, each left out when it would be empty:

| Key | Shape |
|-----|-------|
| `candidates[].source_dormant` / `target_dormant` | `true` for a dormant person in a pair (only under `--all`). |
| `candidates[].overlap` | The overlap attached to that pair: `{form, holder_key, holder_display_name, holder_first_seen_at, sharer_key, sharer_display_name, suggested_claim, suggested_dormant}`. |
| `candidates[].dormant_share` | The dormant look-alike attached to that pair (under `--all`): `{form, active_key, active_display_name, dormant_key, dormant_display_name, suggested_restore, suggested_merge}`. |
| `held` | `[{raw_id, form, reason, candidates: [{person_key, display_name, dormant}]}]` — `reason` is `exact` or `first_name`, and `dormant` is left out unless true. |
| `overlaps` | The standalone overlaps, each shaped like `candidates[].overlap`. |
| `dormant_shares` | The standalone dormant look-alikes, each shaped like `candidates[].dormant_share`. |

A pair carries at most one `overlap`; a second overlap between the same two
people (by form order) is listed under `overlaps`.

```sh
lucid person reconcile
lucid person reconcile --all --json
```

#### A subcommand shadows a literal name

`create`, `merge`, `alias`, `rename`, `set`, `off-limits`, `dormant`, `claim`,
`release`, `move-ref`, and `reconcile` are subcommands, so `lucid person merge …`
always runs the merge verb — a person you literally mentioned as "merge" cannot be
looked up by `lucid person merge`; reach them by their `person_key`. This mirrors
every other verb group in the CLI and is the accepted trade for a clean curate
surface; the names collide only with a handful of English words no one records a
person under.

```sh
lucid person merge person_s-quiet person_s-river   # fold the nickname into the full name
lucid person alias person_s-river Sammy            # a future "Sammy" resolves here
lucid person rename person_s-river "Sam Rivera"    # key stable, old form kept in aka[]
lucid person set person_s-river --relationship colleague --dob 1990-04-12
lucid person off-limits person_s-river             # then --restore
lucid person Sammy                                 # resolves to the one canonical record
lucid person dormant person_s-oak                  # an old "Sam" no longer wins a bare "Sam"
lucid person claim "Sam Rivera" Sam                # a bare "Sam" means Sam Rivera from now on
lucid person move-ref raw_2026_11_18_21_40 --from person_s-oak --to person_s-river
```

### self

```
lucid self [<key-or-prefix>] [--json] [--history]
lucid self set <key> <value...> [--since <date>] [--note <text>]
lucid self retire <key> [reason...]
lucid self move <key> <new-key>
```

A **self fact** is a durable, atemporal attribute of the subject — something that
is simply true of you, rather than something that happened. Every record is
appended to a dedicated, append-only store in the engine tree
(`engine/self.json`); it is never hand-edited, deterministic, no model in the
path. All three write verbs *append* — nothing is ever deleted or rewritten.

This is the Ledger's one **semantic** surface. Everything else here is episodic,
and four neighbors already own their material:

- something that **happened** → the journal ([`log`](#log), [`obs`](#obs))
- a **chapter** with a start and an end → [`era`](#era)
- a **body event** with an onset and a course → [`injury`](#injury)
- another **person** → [`person`](#person)

`self` is for what is left: who you are, what stands, what does not move. It
closes the asymmetry where the Ledger could profile everyone except its owner.

#### Keys and namespaces

A key is `<namespace>.<leaf>`. The namespace is one of five, fixed. The leaf is
free-form and may itself contain dots, so `constraint.diet.dairy` is a legal key.

| Namespace | What belongs there |
|-----------|--------------------|
| `identity.` | Who you are on paper — name, generation, birthplace, the handles that follow you around. |
| `body.` | Durable physical attributes — height, handedness, blood type. |
| `constraint.` | Something standing that binds — a dietary limit, an allergy, a hard boundary. |
| `pref.` | A stable preference — how you like to work, what you reach for by default. |
| `misc.` | The catch-all. Anything true and durable that the other four do not fit. |

An unrecognized namespace is **rejected**, and the error names both the accepted
set and `misc.` — so a fact is never turned away for want of a category; it just
needs one named landing spot. It is deliberately **not** auto-filed into `misc.`:
silently accepting `identify.name` would hide the typo forever, and a store meant
to be read in ten years cannot afford a class of error it never reports.

#### Identity and the fold

Each fact carries a stable `id` (`self_YYYY_MM_DD_a`), minted when it is first
recorded and never derived from what you called it. **The key is a mutable
address**, the way an anchor's label is a display name: the latest record per
**id** wins, so correcting a value and re-categorizing a fact are the same
append-only operation and neither forks the fact's history. At most one *active*
fact holds a given key.

Every record in this store carries an id. Unlike [`anchor`](#anchor) there is no
pre-id era here, and no `legacy:` form to go looking for.

#### `self set`

Record a fact. Trailing words join into the value with spaces, so quoting is
optional — `lucid self set identity.generation elder millennial`. `--note`
annotates the record; `--since` records an origin.

Re-setting a key an **active** fact already holds appends again under **that
fact's id**, and the latest record wins: a typo fix and a genuine change are the
same append. Re-setting a key whose only holder was **retired** starts a **new**
fact under that freed key with a new id, and the ack says so.

`--since` is optional, and this is the CLI's **one write surface where a date is
not required at all** — a self fact is atemporal by definition. When you do
supply it, it reads the shared grammar
([Backdating with --day](#backdating-with---day)) with one carve-out:

- **A future date is rejected**, on the strict tier's usual terms.
- **A partial date is accepted and stored as typed.** `--since 1985` stays
  `"1985"`; `--since 2014-09` stays `"2014-09"`. Neither is snapped to the
  period's first day. This is the exact inverse of [`anchor add`](#anchor), for
  the inverse reason: an anchor's whole output is a precise "days since" count,
  so a guessed January 1st would be a confident wrong number — while nothing
  derives a day count from a self fact, so "sometime in 1985" is an honest origin
  and `1985-01-01` would fabricate a precision you do not have.

#### `self retire`

Retire a fact that has stopped being true — a value that no longer holds, a key
recorded in error. It appends one record mirroring the fact plus
`state: "retired"`, carrying the fact's own `since` (never the retirement day)
and the optional `[reason...]` in that record's `note`.

What changes: the key leaves the rendered profile, `--json`, and the [`ask`](#ask)
grounding slice. What does not: the record stays in the store in full and is
still read by `--history` and `--json --history`. Nothing is deleted, so a
retired fact is never invisible — it just stops being part of who you are now.

Setting the key again later starts a new fact under a new id (see `self set`).

#### `self move`

Re-categorize a fact. One append under the **same id** with the new key; value,
origin, note, and the fact's whole history all carry forward.

That is the payoff of a key being an address rather than an identity: **no
key-naming decision is a one-way door.** A fact filed under `body.blood_type` on
day one can become `health.blood_type` in year four — if a `health.` namespace is
ever added — without orphaning a single record or forking the fact in two. The
taxonomy is allowed to be wrong and then repaired, instead of being a schema you
have to get right before you know what you will record.

Exactly two arguments: there is no trailing reason, because nothing is being
retired.

#### Reading the profile

`lucid self` with no argument renders the whole active profile **grouped by
namespace**, in priority order — `identity`, `constraint`, `body`, `pref`,
`misc`. That grouping is what keeps the read surface usable when the store holds
hundreds of facts rather than a dozen.

- `lucid self <key>` — an argument that exactly matches an **active** key reads
  that one fact.
- `lucid self <prefix>` — anything else filters by prefix, so `lucid self body`
  reads the whole `body.` group and `lucid self constraint.diet` reads one branch
  of it.
- `--json` emits the folded profile.
- `--history` emits the append log for whatever the argument selected —
  **resolved by id**, so a moved fact's records written under its *old* key are
  still part of its history. Combine with `--json` for the raw log.

Retired facts appear under `--history` only.

#### The boundary

Two rules keep this from becoming a junk drawer.

- **The namespace set is the limit.** If a fact fits none of the five, it is
  probably not a durable attribute of you.
- **This is not a time series.** A value that changes on a schedule — a daily
  weight, a weekly reading, today's mood — is an *observation* and belongs in
  [`obs`](#obs), which is built to carry a series. This store tolerates the
  occasional correction, not routine churn. The test is not "does it change" but
  "does it change *on a schedule*": a blood type never moves, a home city moves
  twice a decade, a body weight moves daily. The first two belong here; the third
  does not.

#### Errors

Each of these prints a fixed reason, exits `1`, and appends nothing:

- **A key no fact holds** — the error names the keys that *are* recorded, so the
  remedy is in the message rather than in a separate lookup.
- **An unrecognized namespace** — the error names the accepted five and points at
  `misc.`, so there is always somewhere to put it.
- **An empty value**, or one past the 500-character ceiling. The ceiling is a
  size guard on the grounding slice, not a judgment about the content.
- **A key that is already retired** — a retired fact is history, not an editable
  record. Set it again to start a new fact under that key.
- **`move` onto a key an active fact already holds**, or onto the same key.

Moving onto a key held only by a **retired** fact succeeds — that key is free,
exactly as it is for `set`.

#### Grounding

The active profile grounds [`ask`](#ask) as a capped slice (`self_facts_cap`,
default 40), ordered by **namespace priority then key — never recency**. Recency
is backwards for an atemporal store: it would evict a blood type recorded in year
one in favor of last week's trivia. Facts enter the slice by id, so `ask` can
**cite** one (`kind: "self_fact"`) rather than merely read it.

```sh
lucid self                                       # the whole active profile
lucid self set identity.generation elder millennial
lucid self set pref.editor vim
lucid self set misc.handedness left
lucid self move misc.handedness body.handedness  # re-categorize — history intact
lucid self set body.handedness ambidextrous      # correction — same fact, latest wins
lucid self set identity.birthplace Portland --since 1985
lucid self body                                  # just the body. group
lucid self body.handedness --history             # every record, misc. ones included
lucid self retire pref.editor switched years ago
lucid self --json
```

### bootstrap

```
lucid bootstrap [done] [--json]
```

Toggle historical-entry mode ([`../mvp/scope.md`](../mvp/scope.md) §4): `lucid
bootstrap` turns it **on** — while on, captures stamp `bootstrap:true` and pattern
proposals are suppressed; `lucid bootstrap done` turns it **off** (no consolidation
pass runs on exit). The persisted `lucid.json` `bootstrap_mode` is updated and the
router's effective config follows it, so the next command reads the new mode without
a reboot. Deterministic, no model. `done` is the only valid positional argument — any
other (`lucid bootstrap foo`) is a usage error (exit `2`). `--json` emits
`{bootstrap_mode}` (the resulting boolean).

```sh
lucid bootstrap
lucid bootstrap done
lucid bootstrap --json
```

### serve

```
lucid serve [--json]
```

Run the **interactive `/checkin` flow** over a line-oriented stdin/JSON protocol —
the one Mirror verb that is multi-turn (Intake asks 2–4 follow-ups, then the
resonance gate needs a yes/no and any attached rule confirmed). A harness drives one
session per connection: the server emits `{"type":"question"|"proposal"|"rule"|"ack"|
"error", …}` frames and reads `{"type":"answer"|"resonance"|"rule_answer"|"control",
…}` back, orchestrating Checkin → Structure → Validate to a resonance-gated insight
with provenance. **Provider-backed** — it builds the model backend from the
`lucid.json` `provider` block (see [Provider configuration](#provider-configuration-agentic-verbs))
and routes every agent-authored message through the Safety/Consent gate. `/done` or
`/cancel` control frames end a session.

```sh
lucid serve
```

### reflect

```
lucid reflect [gate] [--json]
```

Weekly **recall** of your validated insights ("still resonating?", and whether any
attached rule still stands). The `gate` variant, at gate/quarterly cadence, recalls
every accepted insight and appends the deterministic panel numbers. One-shot and
read-mostly: it writes the ISO-week reflection record and appends rule-status
responses, but **never proposes a new pattern**. Surfaces default to `unanswered`; an
optional stdin/JSON batch of per-insight answers (confirm / soften / retire, plus
kept / lapsed for ruled insights) is applied in one shot when supplied.
**Provider-backed** (the `provider` block); every surfaced line passes the
Safety/Consent gate.

```sh
lucid reflect
lucid reflect gate --json
```

#### reflect week

```
lucid reflect week [--json] [--week | --since <YYYY-MM-DD> | --days <N>]
lucid reflect week apply [--json]
lucid reflect week close [--json]
```

The **read-only weekly deep-dive** — it reads everything since your last
reflection, frames one calm hypothesis through your active lens, and creates no
record. The window is a **catch-up** window, not a fixed calendar week: a skipped
week is read on the next run rather than dropped. The three range flags are
mutually exclusive — `--week` restores the ISO-week-only behavior, `--since` runs
from an explicit day, and `--days` covers the last `N` logical days. An
unparseable `--since` is a usage error (exit `2`), reported on stderr as
`lucid reflect week: invalid argument …` plus the `--help` hint. The default
window is capped at `reflect_week_max_days` (35); when the cap bites the output
says how many days it deferred, and `--since` reads the full span. `--json` adds
`window_start`, `window_end`, `days_covered`, `capped`, and `uncovered_days`
alongside the retained `iso_week` (the ISO week of the window's end day).

**`apply`** is the write path — it routes a surfaced candidate plus your response
through the same resonance gate every proposal passes. **`close`** stamps the
reflected-through cursor so the next run starts where this one ended; reading
alone never moves it, so an abandoned sit-down re-reads instead of skipping days.
Full guide: [`weekly-reflection.md`](weekly-reflection.md).

```sh
lucid reflect week
lucid reflect week --since 2026-07-13 --json
lucid reflect week close
```

### ask

```
lucid ask <question...>
```

Grounded, cited **Q&A** over your validated insights, weekly reflections, and
[self facts](#self) only — surfaces, never new patterns, never advice. Read-only: it
writes nothing. Prints the answer with in-slice citations, the fixed calm fallback
when the Safety gate holds an out-of-slice citation, or an "not enough validated
material yet" message when all three slices are empty. Trailing arguments are joined,
so quoting the question is optional. **Provider-backed** (the `provider` block); the
answer passes the Safety/Consent gate.

Every citation carries a **kind** and an id — `insight`, `reflection`, or
`self_fact`. The three slices are capped independently (`ask_insights_cap`,
`ask_reflections_cap`, `self_facts_cap`); insights and reflections are sliced by
recency, self facts by namespace priority then key, since recency means nothing to
an atemporal fact.

```sh
lucid ask "what tends to trip me up in group settings?"
lucid ask what did I decide about mornings --json
```

### workout

```
lucid workout [--json]
lucid workout log [drop...] [flags]
lucid workout amend <obs-id> [--rpe <0-10>] [--duration <min>] [--type <text>]
             [--movements <a,b>] [--parts <a,b>] [--notes <text> | --notes-file <path|->]
             [--day <date>] [--json]
lucid workout followup [--dry-run | --deliver] [--json]
```

The optional, **config-gated** workout companion — it recommends today's session,
records what actually happened, and reviews progress. Off by default; enable it by
adding a `workout` block to `lucid.json` (an opaque `program` path plus
`slot_time`, `system_prompt`, `template`) and the `workout`/`body_state` kinds to
`observations/config.json`. Full guide: [`workout.md`](workout.md).

Bare **`lucid workout`** composes today's recommendation on demand. A deterministic
core owns the decision — it picks today's card from the program rotation and vetoes
it against per-body-part recovery windows (no leg day two days running), a pain-flag
hard stop, and the injury registry — and the model only phrases the already-decided
plan. Every message carries exactly three offerings (a recommended plan, an easier
fallback, and a back-off/safety door), today's **daily anchor** with its current
program-week targets (dropped when the program defines no anchor), and a read-only
progress panel (workout streak, frequency, skipped days, recent body response). The
pick is never the model's: with the provider unreachable the message still renders
deterministically (only the phrasing warmth is lost). `--json` emits the decided
`{recommendation, trend, anchor, sessions}` projection instead of the rendered
text. `sessions[]` echoes the logged sessions in the four-week look-back the
decision read — `{id, type, rpe, duration_min, body_parts, movements, note,
occurred_at, logical_date}` each, with any [`workout amend`](#workout) corrections
already folded in — so a corrected value is directly readable. It lists each
session once (never its corrections), newest first; a field the session never
recorded is omitted, an anchor-only capture is left out (it isn't a session), and
an empty window is `[]`. Like every JSON projection it is additive: a reader skips
keys it doesn't know.

**`lucid workout log`** captures a completed session two ways — a spoken drop
(extracted by the model, the voice-first default) or the structured flags
(`--type --duration --rpe --parts --soreness --pain --notes --notes-file`) for
guided or backfill capture. The two forms are mutually exclusive. Each writes a
`workout` observation (plus one `body_state` reading per soreness/pain flag) to the
Ledger; the readings are what the recommender reads back for the recovery and pain
guardrails.
`--anchor` (with optional repeatable `--anchor-item name:count`) logs the **daily
anchor** through the same verb — a self-report is enough, counts are inventory when
given, and an anchor writes no body parts so it opens no recovery window.

| Flag | Effect |
|------|--------|
| `--day <date>` | Record the session on a prior logical day, using the shared grammar on the strict tier ([Backdating with --day](#backdating-with---day)). It is not a content flag, so it composes with **both** capture forms — the spoken drop and the structured flags. Every derived `body_state` reading inherits the same instant, precision, and logical day as the session itself, so the recovery guardrail (which reads `occurred_at`) and the progress trend (which reads `logical_date`) can never disagree about when the session happened. |
| `--notes-file <path\|->` | Read the note from a file, or from stdin for `-`, through the shared free-text reader — shell metacharacters and newlines are stored verbatim. Mutually exclusive with `--notes`; an empty file is rejected. A structured flag, so it can't be combined with a spoken drop. |

**`lucid workout amend <obs-id>`** corrects or fills in a logged session after the
fact — add the RPE you didn't have at the time, fix the duration, move the session
to the day it happened — without re-logging it (a re-log writes a second session
and double-counts the day). It is append-only: it appends **one** new `workout`
event whose `refs.corrects` names the session, carrying only the changed fields;
the original Ledger line stays byte-identical. Readers fold corrections onto the
session at read time, latest correction winning per field, so the recovery
guardrail, the progress trend, and `workout --json` all see one corrected session.
Structured flags only — no spoken form, no model call. Any id in the chain works:
the id of an earlier correction resolves to the session it corrects.

| Flag | Effect |
|------|--------|
| `--rpe <0-10>` | Set the session RPE (same range as `log`). |
| `--duration <min>` | Set the duration in whole minutes, zero or more. |
| `--type <text>` | Set the session type. |
| `--movements <a,b>` | **Replace** the movements list (comma-split and repeatable, exactly like `log`). |
| `--parts <a,b>` | **Replace** the body parts trained (comma-split and repeatable). |
| `--notes <text>` / `--notes-file <path\|->` | Replace the session note — inline, or off the command line through the shared reader. Mutually exclusive. |
| `--day <date>` | **Re-date** the session on the strict tier ([Backdating with --day](#backdating-with---day)): its `occurred_at`, precision, and `logical_date` move together, so the trend and the recovery guardrail agree. Counts as a change on its own. The session's existing soreness/pain (`body_state`) readings are **not** moved. |
| `--json` | Emit `{event_id, target_id, logical_date, changes}` — the new correction id, the base session it corrects, the day the correction landed on, and one `{"from", "to"}` entry per changed field, keyed by record name (`rpe`, `duration_min`, `type`, `movements`, `body_parts`, `note`; a re-date reports `occurred_at` and `logical_date`). `from` is `null` when the field was unset. |

Only the fields you pass change; an omitted flag leaves its value, and an empty
value is refused (amend corrects a field, it doesn't clear one). Refused — non-zero
exit, a `lucid workout amend:` reason on stderr, **nothing written**: an unknown id,
an id that isn't a `workout` session, no fields to change, words after the id, a
future or unreadable `--day`, an out-of-range `--rpe` or negative `--duration`, an
anchor-only capture ("amend corrects logged sessions; anchors aren't amendable"),
`--soreness`/`--pain` (body-state correction is a planned follow-up), and `--notes`
with `--notes-file`. A disabled `workout` kind prints the enable hint and writes
nothing (exit `0`), exactly like `log`. The ack is inventory — the session and the
new correction id, no score. Full table:
[`../mvp/error-states.md`](../mvp/error-states.md) §"Workout module"; guide:
[`workout.md`](workout.md#amending-a-logged-session).

**`lucid workout followup`** previews — or, with `--deliver`, sends — the
optional **afternoon follow-up**: a short, **model-free** check on whether
today's workout happened, rendered from a template and skipped when a workout is
already logged ([`workout.md`](workout.md#the-afternoon-follow-up),
[ADR-0017](../adr/0017-scheduled-nudges.md) §2). It is on when `workout.enabled`
is true and `workout.followup_time` is non-empty (empty is off); it runs on the
cron weekdays in `workout.followup_weekdays` (empty is every day) and reads its
text from `workout.followup_template` (empty is the generic built-in). The verb
runs the scheduled fire's decisions now:

1. **The occurrence.** The most recent configured mark at or before now; its
   logical date is `date` below. On a day outside `followup_weekdays` — a Sunday
   under Monday–Saturday — that is the last configured day's mark.
2. **The window.** Past **3 hours** after the mark the follow-up is skipped
   `past-cutoff`.
3. **Already logged.** Any `workout` event on that logical date skips it
   `workout-logged`: a session or an anchor-only capture, with amendments folded
   first, so a session re-dated onto the day counts and one re-dated off it does
   not. A `body_state` reading alone never counts.
4. **The text.** The template's variant for that date (variants separated by a
   `---` line rotate by logical date), rendered with no values — the follow-up
   template takes no placeholders.

It is a **dry run** by default: it prints the message, or `skipped: <reason>`,
and sends nothing, writes no receipt and never reads the channel. `--deliver`
posts through the scheduled path — the same window, the same read-back-verified
receipt (`engine/companion/receipt_workout_followup.json`), the same alerts — so
a second `--deliver` the same day is skipped `already-delivered`; use it only in
place of a day's scheduled send; it prints the posted text, then
`(delivered — message <id>)`. `--dry-run` and `--deliver` are mutually
exclusive. With `workout.enabled` false or `followup_time` empty it warns on
stderr that the scheduler will not send the follow-up, then still previews it,
taking the current minute as the mark.

Under `--json` it emits one object, in both modes:

```json
{"date": "2026-01-06", "would_send": false, "skip_reason": "workout-logged", "text": ""}
```

| Field | Meaning |
|-------|---------|
| `date` | The occurrence's logical date, `YYYY-MM-DD`. |
| `would_send` | `true` when the follow-up would send (dry run) or was sent (`--deliver`); `false` on a skip. |
| `skip_reason` | `""` when it sends; otherwise `workout-logged`, `past-cutoff`, or — under `--deliver` only — `already-delivered`. |
| `text` | The message exactly as it would be posted; `""` on a skip. |

| Exit | Meaning |
|------|---------|
| `0` | It ran — whether the follow-up would send, was sent, or was skipped. A skip is not an error. |
| `1` | A runtime error, reported on stderr, and nothing is sent: the workout records could not be read, or the template could not be read or was refused ([`validate`](#validate)'s `nudges` check names the problem); under `--deliver`, also a failed send, read-back or receipt write, each alerted to the user channel as a scheduled fire would be. A dry run never alerts. |
| `2` | A usage error: `--dry-run` with `--deliver`, or an argument. |

Every failure and its exact alert copy is in
[`../mvp/error-states.md`](../mvp/error-states.md) §"Scheduled nudges".

**Provider-backed** for phrasing (the `provider` block), with a deterministic
fallback; the recommendation itself, the capture parser and the afternoon
follow-up are model-free.

```sh
lucid workout                          # today's recommendation, phrased
lucid workout --json                   # the decided recommendation + trend
lucid workout log "did pull, shoulder felt fine, ~50 min"
lucid workout log --type legs --duration 45 --rpe 7 --soreness quads:5 --pain knee:7
lucid workout log --type push --rpe 6 --day @yesterday   # yesterday's session
lucid workout log "2 mile bike ride" --day @yesterday    # spoken, backdated
lucid workout log --anchor --anchor-item squats:55   # today's daily anchor
lucid workout amend obs_2026_01_15_001 --rpe 4       # add the RPE after the fact
lucid workout amend obs_2026_01_15_001 --parts fingers,forearms --duration 50
lucid workout amend obs_2026_01_15_001 --day @yesterday   # move it to the right day
printf 'grip gave out on the last set; tape & chalk next time\n' \
  | lucid workout amend obs_2026_01_15_001 --notes-file -
lucid workout followup                 # what would the afternoon follow-up do now?
lucid workout followup --json
```

### Provider configuration (agentic verbs)

`serve`, `reflect`, `ask`, and `structure` are the **provider-backed** verbs — they
need a model backend, configured by the `provider` block in `lucid.json` (ADR-0006,
no API keys):

| Field | Meaning |
|-------|---------|
| `backend` | `claude_cli` (default) — a fresh one-shot `claude -p --output-format json --model <model>`; on-host subscription OAuth, zero setup. Or `ollama` — a non-streaming `POST <endpoint>/api/chat` to the local daemon; needs `ollama serve` up and the model pulled. |
| `model` | The backend's model. Default `opus` (Claude CLI); e.g. `qwen2.5:14b` (Ollama). |
| `timeout_seconds` | Bounds **every** call, so a hung backend degrades to a timeout instead of waiting forever. Default `120`. |
| `endpoint` | Ollama base URL (default `http://localhost:11434`); ignored by the Claude CLI backend. |
| `roles` | Reserved per-role `{backend, model}` overrides. Empty by default — one configured backend serves all four agent roles for now. |

An unreachable backend or a missing model surfaces as "no model reachable" rather
than blocking the loop (the Engine and deterministic verbs never need a model). Full
field table: [`../mvp/data-model.md`](../mvp/data-model.md) §`lucid.json`; per-backend
invocation contract: [`../adr/0006-model-access.md`](../adr/0006-model-access.md).

> Cobra also provides two built-ins that aren't specific to Lucid: `lucid help
> [command]` for help on any command, and `lucid completion <bash|zsh|fish|powershell>`
> to generate a shell-completion script.

### weigh-in

```
lucid weigh-in fire [--dry-run | --deliver] [--json]
```

The optional, **config-gated** weekly weigh-in: a **model-free** prompt to step
on the scale that shows the last `weight` reading
([`weigh-in.md`](weigh-in.md), [ADR-0017](../adr/0017-scheduled-nudges.md) §4).
The weigh-in node posts it inside [`scheduler run`](#scheduler-run) when
`weigh_in.enabled` is set, to the user channel only. It ships off; the default
mark is Saturday `09:00` (`weigh_in.weekday` `6`, `weigh_in.time` `"09:00"`).
`weigh-in` is a top-level group with one subcommand, `fire`.

**`lucid weigh-in fire`** runs the scheduled fire's decisions now:

1. **The occurrence.** The most recent configured weekday and time at or before
   now; its date is `date` below.
2. **The window.** Past **6 hours** after the mark the weigh-in is skipped
   `past-cutoff`.
3. **The last reading.** The last `weight` row up to that date under the
   [measurement export's](#measurement-export-rules) fold: voided readings are
   dropped from the whole history first, non-numeric values are skipped, and rows
   order by logical date, then id. `{{last_weight}}` is its value and unit as
   recorded (`170.2 lb`; the value alone when no unit was recorded), and
   `{{last_date}}` its date as `Jan 2`, or `Jan 2, 2006` when it falls in another
   year than the occurrence. With no reading both are empty.
4. **The text.** The template at `weigh_in.template` (empty is the generic
   built-in), its variant for that date, rendered with those two values. A line
   holding a placeholder whose value is empty is dropped whole, so with no
   reading the last-reading line simply disappears; that is not an error.

It is a **dry run** by default: it prints the message, or `skipped: <reason>`,
and sends nothing, writes no receipt and never reads the channel. `--deliver`
posts through the scheduled path — the same window, the same read-back-verified
receipt (`engine/companion/receipt_weigh_in.json`), the same alerts — so a second
`--deliver` for the same weigh-in is skipped `already-delivered`; use it only in
place of a scheduled weigh-in; it prints the posted text, then
`(delivered — message <id>)`. `--dry-run` and `--deliver` are mutually
exclusive. With `weigh_in.enabled` false it warns on stderr that the scheduler
will not send the weigh-in.

Under `--json` it emits one object, in both modes:

```json
{"date": "2026-01-03", "would_send": true, "skip_reason": "",
 "text": "Weekly weigh-in — step on the scale before breakfast.\nLast reading: 170.2 lb (Jan 2)\nLog it with: lucid obs measurement weight <value> <unit>"}
```

| Field | Meaning |
|-------|---------|
| `date` | The occurrence's logical date, `YYYY-MM-DD`. |
| `would_send` | `true` when the weigh-in would send (dry run) or was sent (`--deliver`); `false` on a skip. A weigh-in with no reading still sends. |
| `skip_reason` | `""` when it sends; otherwise `past-cutoff`, or — under `--deliver` only — `already-delivered`. |
| `text` | The message exactly as it would be posted; `""` on a skip. |

| Exit | Meaning |
|------|---------|
| `0` | It ran — whether the weigh-in would send, was sent, or was skipped. A skip is not an error. |
| `1` | A runtime error, reported on stderr, and nothing is sent: the measurements could not be read, or the template could not be read or was refused ([`validate`](#validate)'s `nudges` check names the problem); under `--deliver`, also a failed send, read-back or receipt write, each alerted to the user channel as a scheduled fire would be. A dry run never alerts. |
| `2` | A usage error: `--dry-run` with `--deliver`, or an argument. |

Every failure and its exact alert copy is in
[`../mvp/error-states.md`](../mvp/error-states.md) §"Scheduled nudges".

```sh
lucid weigh-in fire               # what would the weigh-in say now?
lucid weigh-in fire --json
lucid weigh-in fire --deliver     # post it now, in place of the scheduled send
```

### injury

```
lucid injury <name> [--status active|managed|resolved] [--onset <date>]
             [--body-area <text>] [--cause <text>] [--severity <text>]
             [--lasting-effects <text>] [--current-limitations <text>]
             [--treatments <text>] [--uncertainty <text>] [--note <text>] [--json]
```

Record or amend an injury in the `injury` registry — the first of the
**life-archive** verbs (full guide: [`life-archive.md`](life-archive.md); field
convention: [`../mvp/life-archive.md`](../mvp/life-archive.md) §2). The first
mention of a name creates the record; a later call with the same name amends it,
merging the supplied fields and appending any status transition to the
append-only `status_history` (recorded, never overwritten). Backdate-aware onset
(`--onset`) records its precision. Every flag is optional — a bare `lucid injury
"left knee"` is a valid first mention. Deterministic, agent-free; scaffolds on
first use. No field is a score, streak, or target (inventory, not obligation).
`--json` emits `{kind, key, display_name, status, created, fields}`.

`--onset` runs on the **strict** tier of the shared grammar
([Backdating with --day](#backdating-with---day)) and accepts exactly
`@yesterday`, `YYYY-MM-DD`, `YYYY-MM`, and `YYYY`:

- **Free text is rejected.** `--onset "spring 2015"` is a clean error naming the
  accepted forms, and nothing is written. Re-type it as `2015-03`, or keep the
  prose in `--note` where it reads as testimony rather than a date.
- **A partial value is stored as typed.** `--onset 2014-09` stores `"2014-09"`
  at `approximate` precision — the registry is where "I know roughly when"
  belongs, so the degree of imprecision is kept rather than snapped away.
- **A future onset is rejected.** An injury cannot have begun on a day that has
  not happened.
- **A supplied time is parsed but not stored** — registry dates are
  date-granular, so `--onset "2014-09-01 19:30"` records `"2014-09-01"`.

```sh
lucid injury "left knee"
lucid injury "left knee" --status managed --onset 2014-09 --current-limitations "no deep squats" --json
```

### era

```
lucid era list  [--json]
lucid era create <name> [--start <date>] [--end <date>] [--note <text>] [--json]
lucid era amend  <name> [--start <date>] [--end <date>] [--note <text>] [--json]
```

Life chapters in the `era` registry ([`life-archive.md`](life-archive.md);
[`../mvp/life-archive.md`](../mvp/life-archive.md) §4), split into explicit
subcommands so a discovery keystroke can never mint junk:

- **`era list`** — **read-only** enumeration of the chapters you have (bullets, or
  `{eras: [...]}` under `--json`); writes nothing, prints `No eras recorded yet.`
  over a thin store. Distinct from [`recall --era <key>`](#recall), which browses
  the *stories* filed under one known chapter.
- **`era create <name>`** — the **only** path that mints a chapter. Either bound
  may be approximate; omit `--end` for a still-running chapter.
- **`era amend <name>`** — amend an existing chapter (append-only merge, same as
  `injury`). A **non-matching** name is a hard error and nothing is written.

**Bare `era <name>` is an amend-only alias** for `era amend` (it never mints; a
non-matching name hard-errors). Reserved, subcommand-shaped words — `list`, `ls`,
`show`, `help`, and any name beginning with `-` — are rejected as era names on
every write path (including `era create list`), so they can never become a chapter.

`era create`/`era amend --json` emit `{kind, key, display_name, created, start,
end, span, fields}` (the era view drops the internal `status` placeholder and adds
`start`/`end`/`span`); `era list --json` emits
`{eras: [{key, display_name, start, end, span}, ...]}`. Stories attach to an era
via `lucid memory --era <key>`, so the past becomes browsable by chapter.

`--start` and `--end` take the same **strict** registry date rules as
[`injury --onset`](#injury) — `@yesterday`, `YYYY-MM-DD`, `YYYY-MM`, `YYYY`
only; free text rejected; a partial value stored as typed; a future date
rejected ([Backdating with --day](#backdating-with---day)). A chapter you expect
to end on a known future date waits until it does, or records the expectation in
`--note`.

```sh
lucid era list
lucid era create "wild summer" --start 2010-06-01
lucid era create "the coast years" --start 2010 --end 2014 --json
lucid era amend  "the coast years" --note "the good boat, the bad landlord"
```

### thread

```
lucid thread <name> [--intent <text>] [--domain <text>]... [--status active|managed|resolved] [--note <text>] [--json]
```

Record or amend a thread you're working on in the `thread` registry
([`life-archive.md`](life-archive.md); [`../mvp/life-archive.md`](../mvp/life-archive.md) §4).
`--intent` is the one-line statement of what it is; `--domain` is repeatable. A
thread has **no progress number, percent, or streak** — the obliquity guard is
structural, there is no flag to set one, and the write path omits any that slip
through. Same append-only merge and `--json` shape as the other registry verbs.

```sh
lucid thread "learning to sail" --intent "get comfortable single-handing" --domain skill --domain outdoors
lucid thread "the memoir" --intent "write the messy years down" --status active --json
```

### pet

```
lucid pet <name> [--species <text>] [--status active|rehomed|passed] [--start <date>] [--end <date>] [--note <text>] [--json]
```

Record or amend a companion in the `pet` registry
([`life-archive.md`](life-archive.md);
[`../mvp/life-archive.md`](../mvp/life-archive.md) §8). `--species` is
free-form, and status uses the pet-specific `active`, `rehomed`, or
`passed` vocabulary. `--start`/`--end` record the companion's life-span
and are **backdate-aware** — they read the same strict date grammar as
`era` ([Backdating with `--day`](#backdating-with---day)): `@yesterday`,
`YYYY-MM-DD`, or an approximate `YYYY-MM` / `YYYY`, with a partial value
stored as typed and a future date rejected. So a pet from years ago is
recorded with whatever precision you remember — `--start 2005` is enough.
Omit `--end` for a companion still with you. The command uses the same
append-only merge and `{kind, key, display_name, status, created,
fields}` `--json` shape as the other registry verbs, so re-running it
amends the same record; re-mentioning a companion under another name
accrues that name in the first-class `aka[]` column rather than a field.
Media links to a pet (`lucid attach --to pet:<key>`, `lucid link … --to
pet:<key>`) resolve like any other subject.

```sh
lucid pet "Fixture Pet" --species dog --status active
lucid pet "Old Sable" --species dog --start 2005 --end 2012-06 --status passed
lucid pet "Fixture Pet" --note "prefers the blue blanket" --json
```

### memory

```
lucid memory <text> [--certainty vivid|hazy|reconstructed] [--era <key>] [--place <name>]
             [--people <name>,<name>]... [--tone <text>] [--why <text>] [--followup <text>]
             [--day <date>] [--attach <path> [--caption <text>]] [--json]
lucid memory amend <obs_id> [--era <key>] [--certainty vivid|hazy|reconstructed]
             [--followup <text> | --clear-followup] [--body-file <path>] [--json]
lucid memory show  <obs_id> [--history] [--json]
```

Record a story from your past as one `memory` observation, written at a backdated
`occurred_at` and linked to the era, place, and people it belongs to
([`life-archive.md`](life-archive.md); [`../mvp/life-archive.md`](../mvp/life-archive.md) §3).
The `memory` kind is **enable-gated** — like every observation kind it ships off;
a disabled kind prints the enable hint and writes nothing (exit `0`). `--certainty`
is the honesty field; `--era`/`--place`/`--people` become the story's `refs`;
`--day` is the shared backdate grammar — `@yesterday`, a full date, an optional
time, or an approximate `YYYY-MM` / `YYYY` (see
[Backdating with --day](#backdating-with---day)).

**`--day` is strict here.** A token the grammar cannot read, or a day in the
future, is a hard error and **nothing is written** — where a bad value once
recorded the story at *now* without saying so. `@yesterday` is also
rollover-aware: before 04:00 it resolves one day earlier than it used to. Both
are deliberate — a story filed under the wrong decade is the kind of quietly
false record the archive exists to avoid. When `--attach` is present the media
inherits the same resolved day, so a story and its photo never split.

**Optional media, never a gate:** `--attach <path>` reuses
[`lucid attach`](#attach) and links the returned raw id from `refs.entry`; a
text-only story omits it and is never blocked. Deterministic, agent-free;
scaffolds on first use. `--json` emits `{event_id, logical_date, partial,
rejected, refs}`.

```sh
lucid memory "the night we drove to the coast" --era wild-summer --certainty vivid --day 2010-07
lucid memory "the pier at 2am" --era wild-summer --attach ~/Pictures/pier.jpg --caption "the old boardwalk" --json
```

**`memory amend <obs_id>` — correct or re-file a stored story (append-only).** Bare
`lucid memory <text>` still *creates*; `amend` and `show` are explicit subcommands,
the same structural split as [`era`](#era) (so a story whose text is literally
`amend` or `show` is written with `--body-file`). `amend` resolves an existing story
by its `obs_…` id and **appends an amendment** — it never rewrites the original line,
so the prior values stay recoverable in the audit trail (the append-only correction
record is specified in [`../mvp/data-model.md`](../mvp/data-model.md)
§"Memory amendments"). The amendable fields are `--era`, `--certainty`, `--followup`,
and the body via `--body-file`. `--caption` is **not** an amend flag: a caption lives
on the linked media entry (edited through [`attach`](#attach)/`annotate`), never on
the story event.

- **Clearing is explicit.** `--clear-followup` removes `follow_up`; a bare
  `--followup ""` is **rejected as ambiguous**; omitting a flag leaves that field
  unchanged. Passing `--followup` and `--clear-followup` together is contradictory
  and rejected. Nothing is written on any rejection.
- **No field flags is a no-op error** — amend refuses to write an empty amendment
  and exits non-zero.
- **`--era` takes the era key** (the same token [`memory --era`](#memory) stores) and
  is **validated to exist** — a missing chapter is a hard error and nothing is
  written. (Create still stores `--era` verbatim; only `amend` validates existence.)
- **`--certainty`** reuses the closed enum `vivid | hazy | reconstructed`; an
  out-of-enum value errors without writing.
- **`--body-file`** must exist and be readable; the corrected body replaces the
  story's text while the prior body survives in the audit trail.
- **Re-filing into a later-minted era is the headline use.** Mint the chapter with
  [`era create`](#era) *after* the story already exists, then
  `memory amend <obs_id> --era <key>` files the story there — no duplicate record and
  the stable `obs_id` intact.

**`memory show <obs_id> [--history]` — read one story, folded.** Prints the story's
**current (folded)** values. With `--history` it also prints the amendment trail —
each amended field as `original → amended @ <recorded_at>` (a cleared field shows as
`cleared`). `--json` emits the machine form. Amended values are folded on **every**
read surface, not just `show`: [`recall`](#recall), [`excavate`](#excavate), and
[`/day`](#day) all reflect them.

```sh
lucid memory show obs_2010_07_15_001
lucid memory show obs_2010_07_15_001 --history
lucid era create "wild summer" --start 2010-06-01          # mint the chapter after the fact
lucid memory amend obs_2010_07_15_001 --era wild-summer --certainty vivid
lucid memory amend obs_2010_07_15_001 --body-file ./corrected-story.txt
lucid memory amend obs_2010_07_15_001 --clear-followup
```

### excavate

```
lucid excavate [--json]
```

**Read-only.** Select the next memory cluster to excavate — the thinnest injury
or the least-excavated era, over two separate tracks — and emit its generic
prompt templates ([`life-archive.md`](life-archive.md);
[`../mvp/life-archive.md`](../mvp/life-archive.md) §5–§6). Nothing under
`~/.lucid/` changes and **no model runs**: this is the deterministic half of the
excavation ritual; a chat harness reads `--json` and drives the one-cluster-at-a-time
conversation on its own surface. An empty or fully-excavated store degrades to an
honest empty result (the calm fallback, no model spent). `--json` emits `{found,
track, key, display_name, reason, gaps, prompts}`; the human form prints the
cluster and prompts as bullets (no tables).

```sh
lucid excavate
lucid excavate --json
```

### recall

```
lucid recall [--era <name|key> | --thread <name|key> | --injury <name|key> | --pet <name|key>] [--json]
```

**Read-only.** Browse the archive by era, thread, injury, or pet
(mutually-exclusive dimension flags); with no flag, print the archive index
over all four
([`life-archive.md`](life-archive.md); [`../mvp/life-archive.md`](../mvp/life-archive.md) §7).
Each dimension flag accepts a **name or key**: a human name (case-insensitive,
and matched against the referent's rename-history spellings too) or the opaque
registry key (`era_…`, `injury_…`, …). So `lucid recall --era "College Years"`
resolves the same chapter as its `era_…` key. Every surfaced item carries its
**source context** — the supporting raw/observation ids and its provenance — so
nothing is uncited (a story cites its observation id; a referent cites its
registry record). Nothing is written and no model runs, mirroring `excavate`; the
same projection-only reads back the [weekly reflection](weekly-reflection.md).
A **name or key that matches nothing** prints a guided fallback that points you at
how to list the archived referents by name and key (`lucid era list` for eras;
`lucid recall` for the others), rather than a bare not-found; an **empty archive**
prints an honest fallback. When a name matches **more than one** referent (only a
shared rename-history spelling can do this), recall lists the matching referents
with their keys and browses none, so you can re-run with the exact key you meant.
`--json` emits `{dimension, key, found, referent, items}`; an ambiguous match adds
`ambiguous: true` and a `candidates` list of the matching referents' keys and
display names. The human form prints bullets with a `Cites:` line per item (no
tables).

```sh
lucid recall
lucid recall --era wild-summer
lucid recall --era "College Years"
lucid recall --injury left-knee --json
lucid recall --pet pet_a-cedar --json
```

### gallery

```
lucid gallery [--since <YYYY-MM-DD>] [--until <YYYY-MM-DD>] [--to <kind>:<key>] [--json]
```

**Read-only.** Browse stored media as a **date-ordered timeline** — the
before/after view a progress-photo baseline needs. It lists attachments in
**ascending `logical_day` order** (04:00-rollover attribution, the same logical
day every other dated record uses), optionally narrowed to an inclusive date
window and/or a single subject, and returns the logical day, caption, and stored
path per item. Nothing is written and no model runs, mirroring [`recall`](#recall)
and [`day`](#day): it reads the media store (`~/.lucid/media/`) and the link
ledger only ([`../mvp/data-model.md`](../mvp/data-model.md) §"Media attachments",
§"Link ledger"; [`../mvp/life-archive.md`](../mvp/life-archive.md) §7). A window or
subject that matches nothing prints an honest empty result.

| Flag | Effect |
|------|--------|
| `--since <YYYY-MM-DD>` | Keep only media whose `logical_day` is **on or after** this day — **inclusive** on this end, so a boundary day is included. Compared against `logical_day` directly (a zero-padded ISO date orders chronologically as a string). Usable on its own. |
| `--until <YYYY-MM-DD>` | Keep only media whose `logical_day` is **on or before** this day — **inclusive** on this end too. Usable on its own; pair it with `--since` for a closed range. |
| `--to <kind>:<key>` | Narrow to media linked to **one** subject through the [link ledger](#link), using the same `<kind>:<key>` grammar as [`link`](#link) / [`attach`](#attach) (split on the first colon; the resolvable kinds are the ones under [Linkable kinds](#linkable-kinds)). Unlike the write family's **repeatable** `--to`, this is a **single** subject filter — it selects the one subject to browse. An unknown or unresolvable subject is a clean error and nothing is browsed. Combinable with the date window. |

**Ordering.** Ascending by `logical_day`, with a deterministic same-day tiebreak
of `captured_at` then `id`, so a day carrying several attachments always reads in
a stable order.

**Output.** The human form prints one bullet per item — the `logical_day`, the
caption (omitted honestly when the attachment has none), and the stored path —
never a table, the same posture as `day`'s inventory `Media:` line. `--json`
emits the full media sidecar projection: all nine stored fields (`id`, `sha256`,
`original_filename`, `captured_at`, `logical_day`, `caption`, `alt`,
`raw_entry_id`, `source`) plus the derived `stored_path` — the on-disk path
computed at read time, never stored in the sidecar (the same field `attach --json`
returns).

```sh
lucid gallery
lucid gallery --since 2026-05-01 --until 2026-07-30
lucid gallery --since 2026-05-01 --json
lucid gallery --to anchor:anchor_2026_05_01_a --json
lucid gallery --to injury:injury_a-cedar --since 2026-05-01 --until 2026-07-30
```

### structure

```
lucid structure <raw_id> [--force] [--json]
lucid structure --since <YYYY-MM-DD> [--until <YYYY-MM-DD>] [--force] [--json]
```

The **standalone Structuring pass** — distill a raw entry this run did not
capture into its processed artifact. Until now the pass ran only as a side effect
of a guided check-in, so an entry captured any other way had no shipped route to
a processed artifact; this verb is that route. It runs Structuring and nothing
else: it never proposes a pattern (proposals stay inside a check-in session) and
it never modifies the raw entry it read.

**Two modes, one verb.** A positional raw id structures that one entry. `--since`
structures every raw entry in an inclusive civil-date window, with `--until`
defaulting to today. The two forms are mutually exclusive: passing both, passing
neither, passing `--until` without `--since`, or giving a `--since` later than
`--until` is a usage error (exit `2`), reported once on stderr as
`lucid structure: <reason>` plus the `--help` hint.

**Every entry, no filtering.** The ranged mode covers every raw entry in the
window whatever command produced it — [`log`](#log) and [`closeout`](#closeout)
journal lines included — per
[`../mvp/agent-contracts.md`](../mvp/agent-contracts.md) §"How contracts
compose". There is no per-command filter, by design: which captures are worth
distilling is a reader's judgment, not the binary's.

**Skip by default, `--force` to redo.** An entry that already has a processed
artifact is skipped with no model call. `--force` re-structures it — the pass is
idempotent, so a re-run overwrites the artifact differing only in its
produced-at stamp, and leaves the raw entry untouched. Each person mention keeps
the resolution it already has: a mention filed under a person stays with them, a
held mention (§P-11) stays held until a pin settles it (it is then filed under
the pinned person), and a `move-ref` is never undone — so a claim or a dormant
written since never moves an earlier mention
([`../mvp/data-model.md`](../mvp/data-model.md) §"Status, claims and
move-ref"). Skipping is what makes an
interrupted window run resumable: re-run the same command and it pays only for
what it has not already done, so a repeat run over a settled window is free.

**Counts.** Every run reports attempted / written / skipped / degraded / failed.
`written` and `degraded` overlap on purpose, and the overlap is the ordinary case
rather than an edge — a degraded extraction still produces an artifact (the model
call failed and its stricter retry failed too, or the raw entry's body was
empty), so such an entry counts in both. The per-entry `outcome` reports the
single most informative label instead, with a fixed precedence of `failed` over
`degraded` over `wrote` over `skipped`. A run carrying any failed entry exits
non-zero; a run that only skipped is a success.

**Progress.** In ranged mode one progress line per entry goes to **stderr** while
stdout carries only the summary, so a wide window shows forward motion and
`--json` output stays parseable. Single-entry mode prints the summary alone.

`--json` emits `{mode, since, until, force, attempted, written, skipped,
degraded, failed, entries}`, where each element of `entries` is `{raw_id,
outcome}` and `outcome` is one of `wrote`, `skipped`, `degraded`, or `failed`;
arrays are never null.

**Provider-backed** (the `provider` block, like [`ask`](#ask) and
[`reflect`](#reflect) — see
[Provider configuration](#provider-configuration-agentic-verbs)): one model call
per entry actually structured, and a second when an extraction has to retry. A
wide window is therefore a long-running command, while a window with nothing new
in it costs no model call at all.

```sh
lucid structure raw_2026_01_14_09_30
lucid structure raw_2026_01_14_09_30 --force
lucid structure --since 2026-01-01
lucid structure --since 2026-01-01 --until 2026-01-07 --json
```

## Chat/harness slash commands

These run **only through a chat harness** with the Lucid skill installed
([`../../skills/lucid/SKILL.md`](../../skills/lucid/SKILL.md)); a bare `lucid`
binary does not expose them. The harness maps a message to a router intent and
shells out to the same core — it invents no command of its own. The agentic
verbs (marked *provider-backed*) additionally need an LLM provider configured.

### The provider-backed Mirror verbs

The three *provider-backed* Mirror verbs now shell to a CLI/serve surface like every
other verb (see [`../harness-integration.md`](../harness-integration.md) §D):
`/checkin` drives [`lucid serve`](#serve) — its multi-turn thread rides the
stdin/JSON protocol — while `/reflect [gate]` and `/ask` map one-shot to
[`lucid reflect`](#reflect) and [`lucid ask`](#ask). They differ from the
deterministic verbs only in needing a configured `provider` block (an LLM backend,
ADR-0006). The deterministic `/storm`, `/profile`, `/person`, `/contact`, and
`/bootstrap` shell to their CLI verbs above (listed under
[Verbatim passthroughs](#verbatim-passthroughs)).

| Command | Does |
|---------|------|
| `/checkin` | Guided capture — Intake asks 2–4 follow-up questions in a thread, bundles your (≥90%-authored) answers into one raw entry, then structures it and may offer **one** tentative pattern through the resonance gate. *Provider-backed.* |
| `/reflect [gate]` | Weekly recall of validated insights ("still resonating?" — including whether attached rules still stand). The `gate` variant, at gate/quarterly cadence, recalls every accepted insight. Never proposes new patterns. *Provider-backed.* |
| `/ask <question>` | Grounded, cited Q&A over your validated insights + reflections only — surfaces, not new patterns, never advice. *Provider-backed.* |

Observation shorthands `/pain`, `/ate`, `/drank`, `/bm`, `/mood`, `/slept` are
aliases into the same intent as `lucid obs …`.

### Verbatim passthroughs

These slash commands map one-to-one onto the CLI verbs above and relay their
output unchanged (the Engine verbs are relayed **verbatim** — never scored,
embellished, or celebrated):

| Slash command | Runs |
|---------------|------|
| `/log <text>` | `lucid log <text>` |
| `/closeout …` · `/closeout skip` · `/closeout backfill …` | `lucid closeout …` |
| `/mode <…>` | `lucid mode <…>` |
| `/status` | `lucid status` |
| `/day [date]` | `lucid day [date]` |
| `/obs void <obs-id>` | `lucid obs void <obs-id>` (echo-and-confirm; measurement readings only) |
| `/packet clinician [@date\|all]` | `lucid export packet clinician …` (posts only the path) |
| `/storm <label\|unwritten>` · `/storm end` | `lucid storm <label\|unwritten\|end>` |
| `/profile <name>` | `lucid profile <name>` |
| `/person <name>` | `lucid person <name>` |
| `/contact <name>` · `/contact due [--wrap]` · `/contact every\|pause\|resume\|retire\|snooze <name>` · `/contact void <id>` | `lucid contact …` |
| `/bootstrap` · `/bootstrap done` | `lucid bootstrap [done]` |

The scheduled Engine sends — the bell and the morning tripwire (L1/L2) — are the
scheduler's, not a command's: pre-committed templates. The config-gated
Mirror-side sends (the daily companion and the weekly witness report, which
replaced the retired monthly heartbeat) run beside them, as does the config-gated
Monday contact check-in post — a fixed, model-free template to the user channel
([`contact`](#contact)) — and the three scheduled one-way nudges, each fixed,
model-free text to the user channel: the workout follow-up
([`workout`](#workout)), the daily contact note ([`contact`](#contact)) and the
weigh-in ([`weigh-in`](#weigh-in)). A harness previews them only with the
dry-run verbs; delivery stays scheduler-owned. See
[`../mvp/engine-module.md`](../mvp/engine-module.md).

## Environment variables

| Variable | Effect |
|----------|--------|
| `LUCID_HOME` | Override the Ledger location (default `~/.lucid/`). |
| `LUCID_NO_UPDATE_CHECK` | Silence the passive "a new version is available" notice (`1`/`true`); the shared `NO_UPDATE_CHECK` and `CI` also disable it. |
| `LUCID_HARNESS_TOKEN` | The chat-bot token `lucid scheduler run` posts with (a Discord bot token). Injected at spawn — vaulted in `hush` and never committed (ADR-0005); the binary reads it only from the environment. |
| `LUCID_USER_CHANNEL_ID` | Real channel ID the scheduler's logical `"user"` sends resolve to — the primary Lucid channel (bell, L1, the Monday contact check-in post, and the workout follow-up, daily contact note and weigh-in when enabled). Injected, never committed. |
| `LUCID_WITNESS_CHANNEL_ID` | Real channel ID the logical `"witness"` sends resolve to — the dedicated witness channel (L2 escalation, weekly witness report). Injected, never committed. |
| `LUCID_SCHEDULER_DB` | Optional override for the scheduler's durable Engine job-store path; `--db` (on `run` and `reconcile`) or `--scheduler-db` (on `status`) overrides it. Defaults outside `~/.lucid/` (disposable machinery, ADR-0004). |
| `LUCID_COMPANION_DB` | Optional override for the companion's disposable job-store path, read by `lucid scheduler status` and `lucid scheduler reconcile`; the `--companion-db` flag on either command overrides it. Defaults under the OS user-config dir, outside `~/.lucid/`. |
| `LUCID_WITNESS_REPORT_DB` | Optional override for the weekly witness report's disposable job-store path. Defaults under the OS user-config dir, outside `~/.lucid/` (disposable machinery, never the record). Also read (read-only) by `lucid scheduler status` for its compose-fallback scan. |
| `LUCID_WORKOUT_DB` | Optional override for the workout companion's disposable job-store path. Defaults under the OS user-config dir, outside `~/.lucid/` (disposable machinery, never the record). Also read (read-only) by `lucid scheduler status` for its compose-fallback scan. |
| `LUCID_CONTACT_WEEKLY_DB` | Optional override for the weekly contact check-in post's disposable job-store path (default `contact-weekly.db`). Defaults under the OS user-config dir, outside `~/.lucid/` (disposable machinery, never the record). `lucid scheduler status` lists its resolved path. |
| `LUCID_CONTACT_DAILY_DB` | Optional override for the daily contact note's disposable job-store path (default `contact-daily.db`). Defaults under the OS user-config dir, outside `~/.lucid/` (disposable machinery, never the record). `lucid scheduler status` lists its resolved path. |
| `LUCID_WEIGH_IN_DB` | Optional override for the weigh-in's disposable job-store path (default `weigh-in.db`). Defaults under the OS user-config dir, outside `~/.lucid/` (disposable machinery, never the record). `lucid scheduler status` lists its resolved path. |
