# The Saturday weigh-in

The **weigh-in** is an optional weekly prompt to step on the scale, posted to your
own channel. It shows your last `weight` reading, so the message is useful on its
own. It is **model-free**: the text comes from a template, filled with a reading
Lucid looks up at send time, and no provider is ever called. Saturday morning is
the default; the day and time are yours to choose.

It ships **off**. Nothing below happens until you add a `weigh_in` block with
`enabled: true`. The design record is
[`../adr/0017-scheduled-nudges.md`](../adr/0017-scheduled-nudges.md) §4; every
failure and its exact copy is in
[`../mvp/error-states.md`](../mvp/error-states.md) §"Scheduled nudges". All values
on this page are synthetic.

## Turning it on

Add a `weigh_in` block to `lucid.json`:

```json
"weigh_in": {
  "enabled": true,
  "weekday": 6,
  "time": "09:00",
  "template": "/home/you/lucid-prompts/weigh-in.md"
}
```

| Key | Type | Meaning |
|-----|------|---------|
| `enabled` | bool | Gates the weigh-in. Default `false`. |
| `weekday` | int | The cron weekday of the fire mark (`0`=Sunday … `6`=Saturday). Default `6`. |
| `time` | string | The `HH:MM` local fire mark. Default `"09:00"`. |
| `template` | path | The message template, read directly on this opaque path (never dir-walked, no `~` expansion — use an absolute path). Default `""` — the generic built-in. |

An absent block, or an absent key, reads the defaults. When enabled, a `time`
that is not `HH:MM` or a `weekday` outside `0`–`6` is refused at load, naming the
key. The template file is **not** read at load — see
[The template](#the-template).

The weigh-in runs inside `lucid scheduler run`, beside the Engine and the other
nodes; restart the scheduler after changing the block. It goes only to your user
channel (`LUCID_USER_CHANNEL_ID`) — the block holds no channel id and no token.
Turning it on never posts on the spot: the first weigh-in goes out at the next
configured weekday and time.

The reading it shows comes from your measurements. Log a weight the usual way:

```sh
lucid obs measurement weight 170.2 lb
```

That needs the `measurement` observation kind enabled, like every other `obs`
capture. The metric the weigh-in reads is fixed at `weight`.

## The template

The weigh-in's text is a plain file — your own words and layout, on a path only
your `lucid.json` names. It can use two **placeholders**:

| Placeholder | Becomes |
|-------------|---------|
| `{{last_weight}}` | The last reading's value and unit, as recorded — `170.2 lb`. A reading logged with no unit shows the value alone. |
| `{{last_date}}` | The day of that reading, as `Jan 2` — or `Jan 2, 2006` when it falls in another year than the weigh-in. |

Any other placeholder is refused. With `template` empty, Lucid uses this generic
default:

```text
Weekly weigh-in — step on the scale before breakfast.
Last reading: {{last_weight}} ({{last_date}})
Log it with: lucid obs measurement weight <value> <unit>
```

With a last reading of `170.2 lb` on Jan 3, that renders:

```text
Weekly weigh-in — step on the scale before breakfast.
Last reading: 170.2 lb (Jan 3)
Log it with: lucid obs measurement weight <value> <unit>
```

**A line whose placeholder has no value is dropped whole.** That is how the
template stays tidy when there is no reading (below): put the reading on a line
of its own, and that line disappears when there is nothing to show.

The full rules (the spec is
[ADR-0017](../adr/0017-scheduled-nudges.md#1-the-template-seam) §1):

- A placeholder is `{{name}}` in lowercase letters and underscores, closed on the
  same line. `{{Last Weight}}`, `{{}}` or an unclosed `{{` is refused as
  malformed; a well-formed name outside the two above is refused as an unknown
  placeholder.
- A template may hold several **variants**, separated by a line that is just
  `---`; one is picked per weigh-in by its date, so the same day always gets the
  same variant and successive weigh-ins rotate. A file with no `---` line is one
  variant. A variant left empty — two `---` lines in a row, or a `---` at the
  start or end — is refused.
- A variant may be at most 1,900 characters.
- A rendered message that comes out empty is an error, never an empty post.

The file is read fresh on every fire, so an edit takes effect next time with no
restart. After editing, run `lucid validate`: its `nudges` check reads the
template and reports any problem as an error starting `weigh_in.template:` — for
example:

```text
weigh_in.template: unknown placeholder {{weight_today}} — the weigh-in template takes {{last_weight}} and {{last_date}}
```

A template that cannot be read or is refused at fire time sends nothing and
alerts your channel; the scheduler and every other node keep running.

## When there's no reading

With no `weight` reading at all — none logged yet, or every one voided — both
placeholders are empty, the line holding them is dropped, and the weigh-in still
goes out. The generic default then reads:

```text
Weekly weigh-in — step on the scale before breakfast.
Log it with: lucid obs measurement weight <value> <unit>
```

This is not a failure, so there is no alert. An old reading is still shown, with
its date, so you can see how long ago it was rather than have it hidden. There is
no "already weighed this morning" skip: the weigh-in goes out on its day whatever
you logged.

Only readings Lucid can read as a number count, the same rule as the measurement
export ([`commands.md`](commands.md#measurement-export-rules)): `170.2` counts;
`heavy`, `1,128` or an empty value is skipped. A reading dated after the
weigh-in's day is never shown. The unit is shown exactly as you logged it and is
never converted, so the last reading shows in whatever unit it was recorded in.

## Corrections and voids

The reading shown is the last one that still counts. A reading you retracted
with `lucid obs void` never shows, whatever day the void itself was filed on:

```sh
lucid obs measurement weight 168.9 lb --day @yesterday
lucid obs measurement weight 170.2 lb
# the weigh-in shows 170.2 lb

lucid obs void obs_2026_01_03_002     # the 170.2 reading was a mistake
# the weigh-in now shows 168.9 lb, the reading before it
```

This is the **fold rule** for measurements
([`../mvp/data-model.md`](../mvp/data-model.md) §"Measurement voids"): every
void's target is dropped from the whole history first, and only then is the last
reading picked. It is the same fold the measurement export uses, so the weigh-in,
`lucid export measurements` and the clinician packet never disagree about which
readings count.

To fix a wrong value, void it and log the right one on its day — the re-logged
value is the one the weigh-in shows:

```sh
lucid obs void obs_2026_01_03_002
lucid obs measurement weight 170.4 lb --day @2026-01-03
```

Readings are ordered by their logical day, then by their `obs_…` id, so a
reading re-logged with `--day` takes its place on that day.

## Firing it by hand

```
lucid weigh-in fire [--dry-run | --deliver] [--json]
```

`lucid weigh-in fire` runs the same decisions now: the most recent configured
weekday and time at or before now, the sending window, the last reading and the
template. It is a **dry run** by default — it prints the message it would send,
or `skipped: <reason>`, and sends nothing, writes no receipt and never reads the
channel.

```sh
lucid weigh-in fire             # what would the weigh-in say now?
lucid weigh-in fire --json      # {date, would_send, skip_reason, text}
lucid weigh-in fire --deliver   # post it now, exactly as the scheduler would
```

`--deliver` posts through the same path as the scheduled fire, so it honors the
window and the receipt: a second `--deliver` for the same weigh-in is skipped as
`already-delivered`. Use it only in place of a scheduled weigh-in. With
`weigh_in.enabled` false it warns on stderr that the scheduler will not send it.
Full reference: [`commands.md`](commands.md#weigh-in).

## Reliability

- **A 6-hour window.** A weigh-in sends only within **6 hours** of its mark. If
  the host was asleep or the scheduler was down past that, it is skipped and you
  get a one-line alert instead of a morning prompt in the evening. A dry run
  outside the window reports `past-cutoff`. No weigh-in carries a "late" note.
- **The right day, always.** Each fire works from the most recent configured
  weekday and time at or before now, so a catch-up on another day of the week
  resolves to the last weigh-in's mark — already past its window — and never
  posts a weigh-in on the wrong day.
- **No double posts.** Each delivery writes a receipt
  (`engine/companion/receipt_weigh_in.json`, dated on the weigh-in's day); a retry
  that finds the message already in the channel skips.
- **Never silent.** A failed reading lookup, an unusable template, or a failed
  send sends nothing and alerts your channel, pointing at `lucid weigh-in fire`.
- **Its own job store.** A small, disposable database separate from the Ledger
  (default `weigh-in.db` under your user config directory; override with
  `LUCID_WEIGH_IN_DB`). It holds only scheduling machinery, so it is safe to
  delete; `lucid scheduler status` lists it.
- **Receipts are the binary's.** The delivery receipt is written only through
  the binary. Never hand-edit it.

## See also

- [`commands.md`](commands.md#weigh-in) — the `weigh-in` verb, and
  [`obs`](commands.md#obs) for measurements and voids.
- [`../adr/0017-scheduled-nudges.md`](../adr/0017-scheduled-nudges.md) — the
  decision record for the scheduled one-way nudges and the template seam.
- [`workout.md`](workout.md#the-afternoon-follow-up) and
  [`contact.md`](contact.md#the-daily-note) — the other two scheduled one-way
  nudges.
