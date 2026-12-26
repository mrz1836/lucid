# ADR-0017 — Scheduled one-way nudges and the deterministic message-template seam

**Status:** Accepted.

## Context

Some reminders are decided once and then simply sent: an afternoon "did today's
workout happen?" check, a short morning list of whose birthday it is and who is
due a catch-up, and a weekly prompt to step on the scale. Nobody answers them in
a conversation. The user reads the message, maybe replies with a fact to log, and
moves on.

Run as scheduled model turns in an outside harness, these reminders have three
problems:

* **They ignore the Ledger.** The afternoon check fires on a day the workout is
  already logged, and the weigh-in prompt cannot reliably show the last reading,
  because a raw text search would happily surface a voided one.
* **Friend names reach a model.** The morning contact list passes names through a
  provider, which the contact feature rules out by construction
  ([ADR-0014](0014-contact-check-ins.md) §8, P9).
* **Every send costs a model call** and is phrased differently each day, so it is
  neither cheap nor predictable.

Lucid already has the parts a one-way reminder needs. A config-gated scheduler
node can read Ledger state at fire time, render fixed text without a model, and
deliver it through the shared `flynode.Fire` order with read-back and a receipt.
The Monday contact post ([ADR-0014](0014-contact-check-ins.md) §8) is exactly
that shape.

These are **not** conversational surfaces. The daily companion and a harness's
reflection or review passes need a model, and often an agent, in the loop to read
the day and answer. They stay where they are. This ADR covers only messages whose
whole content is fixed in advance and filled from a few read-only values.

Binding constraints shape every choice below:

* **P3 — sanctuary.** `internal/storage` is the only package that touches
  `~/.lucid/`; the nodes read through it.
* **P9 — the runtime never depends on AI.** Every message here is a deterministic
  function of a template, the Ledger and the logical day. No model is called.
* **The send ceiling** ([`../mvp/product-principles.md`](../mvp/product-principles.md)
  §7). A new scheduled message sits behind an explicit, user-visible gate, is off
  by default, and goes only to the user's own channel — the
  [ADR-0009](0009-workout-companion.md) pattern the Monday post reused.
* **The OSS/personal firewall.** A user's own wording and layout live outside the
  repository, on a path the user names in `lucid.json`, the same opaque-path seam
  as the workout program and the companion prompts. The repository ships only
  generic text.
* **Never a silent miss.** A nudge that cannot be sent says so in the user
  channel; it never disappears quietly.
* **Inventory, never obligation.** No nudge counts days, keeps a streak or states
  how long anything has gone undone.

All examples here are synthetic.

## Decision

Lucid adds three **scheduled one-way nudges**. Each is config-gated, off by
default, model-free, and posts only to the user's own channel
(`LUCID_USER_CHANNEL_ID`):

| Nudge | Where it lives | Gate | Default mark | Copy | When there is nothing to say |
|-------|----------------|------|--------------|------|------------------------------|
| The workout follow-up | A second periodic in the workout node (`internal/workout`), sharing `workout.db` | `workout.enabled` and a non-empty `workout.followup_time` | none (off until a time is set) | A template (§1), several variants allowed | Skipped (`workout-logged`) when today's logical date already has a workout |
| The daily contact note | A new node, `internal/contactdaily`, with its own job database | `contact_daily.enabled` | `07:30` daily | A fixed in-repo renderer, `contact.RenderDailyNote` | Posts a short all-clear line when `contact_daily.all_clear` is on; otherwise nothing (`nothing-due`) |
| The weigh-in | A new node, `internal/weighin`, with its own job database | `weigh_in.enabled` | Saturday `09:00` | A template (§1) with `{{last_weight}}` / `{{last_date}}` | The line holding the reading is dropped when no reading exists |

They are the same send class as the Monday post: **fixed, pre-committed text,
rendered with no model, behind a user-visible switch, addressed only to the
user**. The follow-up and the weigh-in read operator-authored copy from a file;
the daily note uses wording that ships in the repository. Either way, the text is
decided before the send, so these nudges stay inside the "pre-committed templates
only" ceiling rather than widening it: a template is message text rendered
verbatim, never a prompt.

### 1. The template seam

The follow-up and the weigh-in render from a small, pure template package,
`internal/nudge`. It reads no Ledger, calls no model, and opens one file.

**Where the copy lives.** Two opaque paths in `lucid.json` name the files:
`workout.followup_template` and `weigh_in.template`. An empty path uses the
generic default embedded in the binary (`internal/nudge/defaults/`). A non-empty
path is opened exactly as written — no `~` expansion, no directory walk, no
filename convention — so use an absolute path. This is the firewall seam: the
repository ships the generic defaults, and the user's own wording stays in their
own file.

**The file format.** A template is a UTF-8 text file holding one or more
**variants**:

* A line that is exactly `---` after trimming whitespace separates two variants.
* Each variant is trimmed of leading and trailing blank lines.
* A file with no `---` line is one variant.

**Placeholders.** A placeholder is `{{name}}`, where `name` is one or more
lowercase letters or underscores (`[a-z_]+`). Every `{{` must open a placeholder
that closes with `}}` on the same line; single braces and a lone `}}` are plain
text. Each kind has a **closed set** of placeholders:

| Kind | Config key | Placeholders |
|------|------------|--------------|
| `workout-followup` | `workout.followup_template` | none |
| `weigh-in` | `weigh_in.template` | `{{last_weight}}`, `{{last_date}}` |

**Refusals.** A template is refused, whole, for any of these rules. Each refusal
names the rule and, where it has one, the template line:

| Rule | Refused when |
|------|--------------|
| `unknown-placeholder` | A well-formed placeholder is not in the kind's set. An unknown placeholder is an error, never left in the text or rendered as blank. |
| `malformed-placeholder` | A `{{` has no closing `}}` on its line, or the name between them is outside `[a-z_]+` (`{{Last Weight}}`, `{{}}`). |
| `empty-variant` | A variant has no text left after trimming — two `---` lines in a row, or a `---` at the start or end. |
| `too-long` | A variant is over 1,900 characters (counted as runes), safely under Discord's 2,000-character limit. |
| `empty-template` | The file holds no text at all. |
| `unreadable` | The configured path cannot be read. |

**Rendering.** For one variant: every placeholder is replaced by its value; a
line that held a placeholder whose value is empty is **dropped whole**; the
result is trimmed. An empty result is an error, never an empty send.

A worked example, using the weigh-in's generic default:

```text
Weekly weigh-in — step on the scale before breakfast.
Last reading: {{last_weight}} ({{last_date}})
Log it with: lucid obs measurement weight <value> <unit>
```

With a last reading of `170.2 lb` on Jan 3 it renders:

```text
Weekly weigh-in — step on the scale before breakfast.
Last reading: 170.2 lb (Jan 3)
Log it with: lucid obs measurement weight <value> <unit>
```

With no reading at all, both values are empty, so the middle line is dropped:

```text
Weekly weigh-in — step on the scale before breakfast.
Log it with: lucid obs measurement weight <value> <unit>
```

**Picking a variant.** The variant is chosen by the occurrence's logical date:
`index = (days since 1970-01-01) mod (number of variants)`, counting from zero.
The same date always gets the same variant, and consecutive days rotate. With
three variants, Monday 2026-01-05 (day 20458) gets the second, Tuesday 2026-01-06
(day 20459) the third, and Wednesday 2026-01-07 (day 20460) the first. A
one-variant file always renders that variant. Variants keep a model-free message
that runs six days a week from reading as wallpaper.

**Templates are never read at config load.** Loading `lucid.json` checks only the
keys' shapes (§2–§4). Two places read the template:

* **`lucid validate`** runs a Ledger-side check named `nudges`. It reads every
  non-empty `workout.followup_template` and `weigh_in.template`, whether or not
  the feature is enabled, and reports each unreadable file and each refusal above
  as an `error` finding whose message starts with the config key. Any such finding
  makes `lucid validate` exit non-zero. The check always runs; with no template
  configured it has nothing to check. A config that does not load produces no
  `nudges` findings, because the schema check already reports it.
* **The fire-time render** reads the file again on every fire. A template that
  fails then sends nothing and alerts ([`../mvp/error-states.md`](../mvp/error-states.md)
  Nd-4, Nd-5).

So a typo in one template can never stop the scheduler or the other nodes from
starting. It shows up in `lucid validate`, the step a user runs after editing
`lucid.json`, and, if missed, as one calm alert at fire time. This is the
witness report's `notes_file` posture ([ADR-0015](0015-witness-week-notes.md)).
Because the file is read at fire time, an edit takes effect on the next fire
with no restart.

### 2. The workout follow-up

A second, opt-in periodic inside the workout node. The daily card at
`workout.slot_time` stays exactly as it is, model-phrased; the follow-up is a
separate, model-free message later in the day.

**Configuration.** Three keys join the `workout` block:

| Key | Default | Meaning |
|-----|---------|---------|
| `followup_time` | `""` (off) | The follow-up's local `HH:MM` mark. Empty turns the follow-up off. |
| `followup_weekdays` | `[]` (every day) | Cron weekdays (`0`=Sunday … `6`=Saturday) the follow-up runs on. Empty means every day. |
| `followup_template` | `""` (built-in) | The template path (§1). Empty uses the generic default. |

The follow-up is **on** when `workout.enabled` is true and `followup_time` is
non-empty. Only then is it validated: `followup_time` must be a valid `HH:MM`
strictly later than `workout.slot_time`, so the follow-up always comes after the
card; `followup_weekdays` must hold values `0`–`6` with no duplicates. Each
refusal names its key ([`../mvp/error-states.md`](../mvp/error-states.md) Nd-9).

**Identifiers.** Queue `lucid-workout` (the node's own), kind
`lucid_workout_followup`, slug `lucid-workout-followup`, in the existing
`workout.db`. The cron is `M H * * <weekdays>` with the weekdays sorted and
comma-joined, or `M H * * *` when none are set: `16:00` with `[1,2,3,4,5,6]`
gives `0 16 * * 1,2,3,4,5,6`, so a Sunday never fires.

**The skip rule — "already logged".** Before it sends, the follow-up reads the
last 28 days of observations (the composer's own window) and folds workout
amendments (`observations.FoldWorkoutAmendments`). It is skipped when any
`workout` event — a session or an anchor-only capture — falls on the
occurrence's logical date (04:00 rollover). This is the day rule the workout
trend's streak already uses, where a completed anchor or a full session closes
the day:

* a session re-dated onto today counts on today, and one re-dated off today no
  longer counts;
* a `body_state` reading alone never counts;
* yesterday's session never counts.

A skip sends nothing and alerts nothing; the job run records the skip marker
`{skipped: true, skip_reason: "workout-logged", date}`. A failed observation read
alerts and sends nothing: the follow-up never nudges without checking first.

**Occurrence resolution.** Each fire resolves the **most recent configured mark
at or before now** (`clockmark.MostRecent(now, mark, weekdays)`). The skip rule,
the cut-off and the receipt all key off that mark. A catch-up or a manual fire on
a Sunday under the Monday–Saturday config resolves to Saturday's mark — with a
`16:00` mark, long past its cut-off — so it can never post a "today" follow-up
on the wrong day.

**Delivery.** `flynode.Fire` with a **3-hour** cut-off past the mark, and
idempotency on the companion receipt window `workout_followup`
(`engine/companion/receipt_workout_followup.json`), dated on the occurrence's
logical date. Compose is `nudge.Load` → pick a variant for that date → render
with no values. There is no late note: inside the window it sends as written,
and past it the send is skipped with an alert.

**Turning it off and on.** When the follow-up is on, its periodic is declared
active under its real cron. When it is off — or the workout node is running with
no `followup_time` — the periodic is still declared, **inactive**, under the
sentinel cron `0 0 1 1 *`. The cron builder never produces that expression, so
turning the follow-up back on is always a schedule change, which re-seeds the
cursor at the next mark (§5). The workout job database therefore holds two
periodics whenever the workout node runs.

**The verb.** `lucid workout followup [--dry-run|--deliver]` shows what the
follow-up would do now, as a dry run by default; `--json` emits
`{date, would_send, skip_reason, text}`.

### 3. The daily contact note

A morning note with the day's birthdays and the check-in lists, rendered by the
contact feature's own model-free renderer.

**Configuration.** A new `contact_daily` block, shaped like `contact_weekly`:

```json
"contact_daily": {
  "enabled": false,
  "time": "07:30",
  "all_clear": false
}
```

An absent block or key reads these defaults. When enabled, `time` must be a valid
`HH:MM`, or the config is refused naming the key. Like every block in
`lucid.json` it is credential-dumb: no channel id, no token.

**The node.** `internal/contactdaily` is a sibling of `internal/contactweekly`:
its own disposable job database `contact-daily.db` (`LUCID_CONTACT_DAILY_DB`),
queue and slug `lucid-contact-daily`, kind `lucid_contact_daily`, and one daily
periodic (`30 7 * * *` by default). The mark is the most recent configured time
at or before now; the cut-off is **6 hours** past it.

**The copy.** `contact.RenderDailyNote(view, allClear)` lives in
`internal/contact/render.go`, beside `RenderMondayPost`, so the contact
package's purity and deny-list tests cover it. It reads the same due view as the
Monday post (`ContactDue(now, false)`), so off-limits and dormant people never
appear. In order, with sections joined by a blank line and an empty section left
out:

1. One birthday line naming everyone whose birthday is observed **today** —
   `🎂 Birthday today: ` + the names joined by `, ` + ` — a good day to reach out.`
   A birthday later this week is left to the Monday post.
2. `**Still open from before**`, then `**Due this week**`, each person on a
   `- ` line in the read view's line form ([ADR-0014](0014-contact-check-ins.md)
   §6).

```text
🎂 Birthday today: Jordan Lee — a good day to reach out.

**Still open from before**
- Alex Kim (every 2 weeks), not logged yet

**Due this week**
- Sam Rivera (every 4 weeks), last caught up Sep 28
```

There is no opening line, so the birthday — the one thing that is about today —
stays on top. The carry-over comes before this week's list, so the person
furthest past their window is read first. The note is capped at 1,900
characters, cut at a line boundary, and a cut note ends
`…plus more in lucid contact due.` — the Monday post's rule.

**An empty day.** With no birthday today and nobody in either list:

* `all_clear: true` posts the one fixed line
  `Nobody on your check-in list needs you today — all clear.` — for a user who
  wants to see the note ran every day;
* `all_clear: false` (the default) posts nothing: the node returns before the
  send path with the `nothing-due` skip marker
  (`{skipped: true, skip_reason: "nothing-due", date}`), no send and no alert,
  exactly like the Monday post's empty week.

**The receipt.** Idempotency is a per-day receipt at
`contacts/daily_receipt.json` — `{date, message_id, channel_id, verified,
delivered_at}`, written atomically through `internal/storage` — keyed on the
occurrence's date. It sits at the root of the contact tree beside
`weekly_receipt.json`, so the day-shard readers never read it.

**Why the daily note lives in the contact feature.** The alternative was a block
in the companion's morning card. That card is model-phrased, so friend names
would reach the provider unless code kept them out of the prompt by hand; here
P9 holds by construction, and the purity test proves it. The card fires at the
morning tripwire mark, so the note would also lose its own time. And the morning
card is already the busiest message of the day. The contact feature already
renders these lists without a model, so the note reuses that renderer and leaves
the card untouched.

**The verb.** `lucid contact daily [--dry-run|--deliver]`, with the same
`--json` shape. `daily` joins the contact subcommands that shadow a person with
the same literal name.

**Monday.** With both enabled, a Monday carries the daily note and the weekly
post. That is deliberate: the post is the week view and the note is the day
view. Either can be turned off on its own.

### 4. The weigh-in

A weekly prompt to step on the scale, showing the last reading so the message is
useful on its own.

**Configuration.** A new `weigh_in` block:

```json
"weigh_in": {
  "enabled": false,
  "weekday": 6,
  "time": "09:00",
  "template": ""
}
```

An absent block or key reads these defaults. When enabled, `time` must be a valid
`HH:MM` and `weekday` a cron weekday `0`–`6`, or the config is refused naming the
key. `template` is the template path (§1); empty uses the generic default.

**The node.** `internal/weighin`: its own disposable job database `weigh-in.db`
(`LUCID_WEIGH_IN_DB`), queue and slug `lucid-weigh-in`, kind `lucid_weigh_in`,
and one weekly periodic (`0 9 * * 6` by default). The mark is the most recent
configured weekday and time at or before now; the cut-off is **6 hours** past
it; idempotency uses the companion receipt window `weigh_in`
(`engine/companion/receipt_weigh_in.json`), dated on the occurrence's date.

**The last reading is fold-aware.** The node reads the `measurement` events and
takes the last row of `exports.BuildMeasurementRows(events, {Metric: "weight",
End: <occurrence date>})` — the same fold the measurement export uses
([`../mvp/data-model.md`](../mvp/data-model.md) §"Measurement voids"): every
void's target is dropped over the whole history before the window applies, so a
voided reading is never shown, and a void-and-re-log shows the re-logged value.
Rows sort by logical date then id, so the last row is the latest reading; a
non-numeric reading is skipped, as in the export.

* `{{last_weight}}` is the value and unit as recorded (`170.2 lb`), or the value
  alone when no unit was recorded.
* `{{last_date}}` is the reading's date as `Jan 2`, or `Jan 2, 2006` when it is
  in another year than the occurrence.
* With no reading, both are empty and the line holding them is dropped (§1).

An old reading is still shown with its date, so staleness is visible rather than
hidden. The metric is fixed at `weight`. There is no "already weighed this
morning" skip.

**The verb.** `lucid weigh-in fire [--dry-run|--deliver]`, a new top-level
`weigh-in` group, with the same `--json` shape.

### 5. Reliability and the schedule cursor

All three nudges share the scheduler's reliability rules:

* **The `flynode.Fire` order.** Past the cut-off, then idempotency, then compose,
  then send, read-back verify and receipt. A receipt whose message still reads
  back is an idempotent skip (`already-delivered`); a message provably gone is
  re-sent; an indeterminate read-back holds and lets the supervised retry
  re-probe. Send, verify and receipt failures alert.
* **Per-node cut-offs.** The follow-up rides **3 hours** past its mark, the daily
  note and the weigh-in **6 hours**. Past the cut-off the send is skipped and the
  user is alerted, rather than posting a stale reminder. No nudge carries a late
  note.
* **The occurrence is resolved per fire.** Each fire works from the most recent
  configured mark at or before now; its cut-off and receipt key off that mark.
* **User channel only.** The nudges and every alert go to
  `LUCID_USER_CHANNEL_ID`. No code path addresses anyone else.
* **Off by default.** Every gate ships off. A `lucid.json` that loads today loads
  unchanged, and with every gate off the scheduler behaves exactly as before.
* **A fresh periodic fires at its next mark, never immediately.** Every periodic
  is declared through `flynode.DeclarePeriodic`. On its first declaration, and
  on any declaration whose schedule changed, the job store seeds the next run at
  the next occurrence after now, so turning a nudge on never sends it on the spot.
  After downtime the bounded catch-up fires only the most recent missed
  occurrence, which then posts inside its cut-off or is skipped with its alert.
* **The sentinel-cron toggle.** An unchanged schedule keeps its stored cursor,
  and a cursor left from weeks ago would fire at once. The follow-up's periodic
  is declared inactive under `0 0 1 1 *` while off (§2), so re-enabling it is
  always a schedule change and always re-seeds. The two standalone nodes simply
  do not run while their block is off; turned back on, they resume from their
  stored schedule, and the gap is treated like any downtime.

Every alert is plain and calm: it names what happened, points at the nudge's
dry-run verb, and never says how long anything has gone undone. The binding copy
is [`../mvp/error-states.md`](../mvp/error-states.md) §"Scheduled nudges".

## Consequences

* **Three new sends behind three gates, all model-free.** The follow-up and the
  weigh-in render operator-authored or generic copy; the daily note renders
  fixed in-repo copy. Each package carries an import-purity test that forbids
  provider, agent, compose, LLM SDK and model imports.
* **Friend names stay off providers.** The daily note extends P9's guarantee from
  the Monday post to a daily message.
* **The workout follow-up is quieter and plainer.** It stays silent on a day a
  workout is logged. It also loses any per-day improvised remark; variants are
  the only variety.
* **New CLI surface.** `lucid workout followup`, `lucid contact daily` and a new
  top-level `lucid weigh-in` group, each a dry run by default.
* **Two new disposable job databases** (`contact-daily.db`, `weigh-in.db`), each
  overridable by its environment variable and listed by
  `lucid scheduler status`. The workout database gains its second periodic.
* **Three new receipts:** `engine/companion/receipt_workout_followup.json`,
  `engine/companion/receipt_weigh_in.json` and `contacts/daily_receipt.json`. All
  are operational state, not Ledger truth.
* **`lucid validate` gains the `nudges` check.** It always appears in `ran`, after
  `chain`.
* **A template problem never takes the scheduler down.** It is a `lucid validate`
  error and, at fire time, one alert with no send.
* **Mondays can carry two contact messages** when both the daily note and the
  weekly post are on.

## Alternatives considered

* **Model phrasing.** Let a model word each nudge from the same facts. Rejected:
  a one-way reminder gains nothing from warmth that changes every day, it would
  cost a model call per send, it would put friend names in front of a provider
  (P9), and it would make every send unpredictable.
* **The daily note as a block in the morning companion card.** One fewer message.
  Rejected: the card is model-phrased, so names would reach the provider unless
  kept out by hand; the note would move to the tripwire mark; it would crowd the
  busiest card; and it would depend on the companion being on.
* **The weigh-in as a weekly slot inside the workout node.** No new job database.
  Rejected: it would hide the weigh-in behind `workout.enabled` and mix a
  measurement prompt into the workout domain.
* **A generic config-only `nudges` node.** Config-declared reminders with named
  data hooks (`last_weight`, `workout_logged`), so a future nudge needs no code.
  Rejected for now: a bigger design than three messages justify. It is worth
  revisiting if a fourth one-way nudge appears.
* **A load-time template check.** Read and parse each template when `lucid.json`
  loads. Rejected: one typo in one template would refuse the whole config and
  stop every scheduler node. `lucid validate` plus the fire-time render catches
  the same errors without that blast radius.
* **Fixed in-repo copy for the follow-up and the weigh-in.** Simpler, like the
  Monday post. Rejected: a user's own layout and voice are personal and belong
  outside the repository; the daily note keeps fixed copy because the contact
  feature's wording is already the shared standard.

## Future work

* **A generic nudges node**, if a fourth one-way reminder appears.
* **An "already weighed today" skip** for the weigh-in.
* **Re-seeding a standalone node on re-enable**, so turning `contact_daily` or
  `weigh_in` back on after a long gap starts at the next mark instead of treating
  the gap as downtime.
