# Staying in touch — contact check-ins

**Contact check-ins** help you keep in touch with the people who matter to you,
inside a time frame you choose — "every four weeks or so" — without turning
friendship into a tracking project. You give a person a **cadence**, you say
"we talked" when you were in touch, and Lucid keeps one short list of who is
due. On Monday it can hand you that list for the week, and each morning a short
note with the day's birthdays; on Sunday you can look at who is still open. That
is the whole feature.

The design record is [`../adr/0014-contact-check-ins.md`](../adr/0014-contact-check-ins.md)
(the daily note: [`../adr/0017-scheduled-nudges.md`](../adr/0017-scheduled-nudges.md));
the full verb reference is [`commands.md`](commands.md#contact). All names on
this page are synthetic.

## What it is, and what it is not

- **A reminder for you, never a message to a friend.** Lucid never contacts,
  messages or schedules anything with anyone you track here. The only messages it
  can send are the optional Monday post and the optional daily note, both to
  **your own** channel.
- **No scores.** There are no streaks, no percentages, no "days late", and the
  only status word is "due". Someone you did not get to this week is simply
  still open, and rolls into next Monday's list.
- **No content.** Checking someone off needs only their name. An optional
  one-line note and how you were in touch (`--via`) are there if you want them.
- **Deterministic and model-free.** Every list, date and message is computed
  from your own records. No model is called anywhere in this feature.
- **Append-only.** Every write is a new event with a receipt id; a mistake is
  corrected with `void`, never by editing.

## Setting a cadence

```sh
lucid contact every Sam Rivera 4w
lucid contact every Alex Kim 10d
```

A window is `Nd` or `Nw` — a whole number ≥ 1 of days or weeks. `28d` and `4w`
are the same 28-day window; Lucid keeps the form you typed for display ("every 4
weeks", "every 28 days"). Zero, negative, fractional, unit-less or unreadable
windows are refused, the message shows the grammar, and nothing is saved.

Setting a cadence prints a receipt and when the window closes:

```text
Sam Rivera: every 4 weeks — next due by Nov 26 (contact_2026_10_29_b).
```

**When it first comes due.** The window is anchored on the most recent contact
you have logged with that person, or on the day you set it when nothing is
logged yet. So a new `4w` with nothing logged first comes due four weeks later —
setting up ten people at once never puts all ten on one Monday.

**Recording a real last contact.** If you last talked two weeks ago, log that
contact with its day, before or after setting the cadence; it becomes the
anchor:

```sh
lucid contact Sam Rivera --day 2026-10-12
```

**Why someone can land straight in "Still open from before".** If the last
contact you logged was long ago, the window may already have closed the moment
you set it. That is honest — it is how long it has been — and the ack says so:

```text
Riley Moss: every 2 weeks — open now; they'll be on Monday's list (contact_2026_11_04_a).
```

Running `every` again changes the window and keeps the anchor.

## Logging contact

```sh
lucid contact Sam Rivera
lucid contact Sam Rivera --via call
lucid contact Alex Kim --via text --note "sent the photos from the hike"
lucid contact Jordan Lee --day @yesterday
lucid contact Riley Moss --note-file /tmp/note.txt
```

```text
Logged contact with Sam Rivera on 2026-10-29 (contact_2026_10_29_a).
```

- **Either direction counts.** They called you, you texted them, you ran into
  each other — it is all contact, and Lucid never asks who reached out.
- **`--via`** is one of `call`, `text`, `video` or `in-person`, and optional.
  Anything else is refused with the four values listed.
- **The note is one line**, given as `--note <text>` or `--note-file <path>`
  (`-` reads stdin, which keeps shell characters like `&` off the command line).
  The two are mutually exclusive, and a note with more than one line is refused.
- **`--day`** backdates with the shared date grammar
  ([Backdating with --day](commands.md#backdating-with---day)), including
  `@yesterday` and `YYYY-MM-DD`. A future or unreadable day is refused and
  nothing is saved.
- **It runs immediately.** Logging contact is a capture, like `lucid obs`: the
  receipt comes first, and `void` fixes a mistake.
- **People without a cadence.** You can log contact with anyone you have a
  record for. It shows in `lucid person <name>` as the last time you caught up,
  and has no effect on any list.
- **It never creates a person.** A name that matches nobody is refused, and the
  message points at `lucid person create <name>`.

## Snoozing a week

```sh
lucid contact snooze Alex Kim
```

A snooze keeps the person off every list for the rest of **this** week — the
Monday–Sunday week of the day you write it — without touching their window. The
following Monday they appear exactly where their window puts them. A snooze
needs an active cadence, takes no `--day` (so it can never reach into next
week), and works once per week per person.

## Correcting with `void`

```sh
lucid contact void contact_2026_10_29_a
```

`void` corrects a contact or a snooze by its receipt id. A voided contact stops
counting toward the window; a voided snooze stops hiding the person. Both records
stay in the history. An unknown id, an already-voided event, a void, or a cadence
event is refused — a cadence is corrected with `every`, `pause`, `resume` or
`retire` instead.

## Pausing, resuming and retiring

```sh
lucid contact pause Jordan Lee     # off the lists for now; the window is kept
lucid contact resume Jordan Lee    # back on, from the later of the last contact and today
lucid contact retire Jordan Lee    # stop the cadence; history stays
```

- **Pause** works on an active cadence. Running `every` while paused changes the
  window and stays paused.
- **Resume** works on a paused cadence. The window restarts from the later of
  the last contact and the resume day, so coming back from a pause never puts
  someone straight past their window.
- **Retire** ends a cadence (active or paused). A later `every` starts fresh,
  anchored like a first set.

Each is a new event with a receipt; nothing is rewritten.

## The due view

```sh
lucid contact due
lucid contact due --json
lucid contact due --all
```

The due view groups everyone with an active cadence against **this week,
Monday to Sunday**, by the day their window closes:

- **Due this week** — the window closes this Monday through this Sunday.
- **Still open from before** — the window closed before this Monday.
- **Coming up next week** — the window closes next Monday through next Sunday.

Later windows are not shown. Paused, retired and snoozed people stay off the
lists, and so do dormant people unless you ask for them with
`lucid contact due --all` (see [Merges, aliases and off-limits
people](#merges-aliases-and-off-limits-people)). Within each list people are ordered by the day their window closes, then
by name.

A synthetic week — today is Wednesday, Nov 4, 2026:

| Person | Cadence | Last caught up | Window closes | Shows under |
|--------|---------|----------------|---------------|-------------|
| Alex Kim | every 2 weeks | not logged yet (set Oct 14) | Wed Oct 28 | Still open from before |
| Sam Rivera | every 4 weeks | Oct 8 | Thu Nov 5 | Due this week |
| Jordan Lee | every 3 weeks | Oct 20 | Tue Nov 10 | Coming up next week |
| Casey Park | every 4 weeks | Oct 30 | Fri Nov 27 | — (later) |
| Riley Moss | every 2 weeks | Oct 16 | Fri Oct 30 | — (snoozed this week) |

```text
Week of Nov 2 – Nov 8

Due this week
- Sam Rivera (every 4 weeks), last caught up Oct 8

Still open from before
- Alex Kim (every 2 weeks), not logged yet

Coming up next week
- Jordan Lee (every 3 weeks), last caught up Oct 20

Birthdays this week
- Jordan Lee — Wed Nov 4
```

Each line shows the cadence and the last contact — or "not logged yet" — and
never how late anyone is. The year appears only when the last contact was in
another year (`last caught up Dec 30, 2025`). With no cadences set yet the view
reads `No check-in cadences yet — set one with lucid contact every <name> 4w.`;
with nobody in the three lists it reads `Nobody's due this week.` (birthdays are
still listed).

**`--json`** is deterministic for a given Ledger and day:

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
  "still_open": [
    {"person_key": "person_a-cedar", "display_name": "Alex Kim",
     "cadence": "2w", "cadence_days": 14,
     "last_contact": null, "window_closes": "2026-10-28"}
  ],
  "coming_up": [
    {"person_key": "person_j-lantern", "display_name": "Jordan Lee",
     "cadence": "3w", "cadence_days": 21,
     "last_contact": "2026-10-20", "window_closes": "2026-11-10"}
  ],
  "birthdays": [
    {"person_key": "person_j-lantern", "display_name": "Jordan Lee",
     "date": "2026-11-04"}
  ]
}
```

Arrays are never `null`; an empty list is `[]`. `window_closes` is a date, used
for ordering — never a count.

`lucid person <name>` shows the same facts for one person:

```text
Check-ins: every 4 weeks — last caught up 2026-10-08
```

(or `Check-ins: paused (every 4 weeks) — …`, `Check-ins: retired — …`, or
`Last caught up 2026-10-08 (no check-in cadence)` for someone with contacts and
no cadence; `not logged yet` stands in when nothing is logged). Under `--json`
the view carries a `contact` object, `{state, cadence, cadence_days,
last_contact}`. A person with no contact events looks exactly as before.

## Birthdays

Anyone with a date of birth (`lucid person set <name> --dob YYYY-MM-DD`) shows in
a **Birthdays this week** block when their birthday falls this Monday–Sunday —
whether or not they have a cadence, and even if they are snoozed or paused. Off-limits
and dormant people are left out (`lucid contact due --all` lists a dormant person's
birthday, marked ` (dormant)`). A
Feb 29 birthday is marked on Feb 28 in other years, and a week that spans New
Year works as you would expect. Birthdays show in the due view and the Monday
post, not in the Sunday wrap, and they have no separate switch: they ride the
Monday post's.

## The weekly cycle

1. **Monday** — once you turn it on (below), Lucid posts the week's list to your
   own channel: "Due this week", "Still open from before", and any birthdays.
2. **The week** — the whole week is yours to find a moment. When you are in
   touch, `lucid contact <name>` checks them off.
3. **Sunday** — `lucid contact due --wrap` shows who is still open, in the same
   two lists. If you use a chat harness, its Sunday pass can read
   `lucid contact due --wrap --json` and fold it into a message it already sends;
   Lucid itself adds no Sunday post.
4. **Next Monday** — anyone not reached rolls into "Still open from before" on
   their own. There is nothing to reset and nothing to catch up on.

The wrap is computed fresh each time — there is no stored Monday snapshot — and
leaves out "Coming up next week" and birthdays:

```text
Still open this week — no pressure; anyone here rolls into Monday's list.

Due this week
- Sam Rivera (every 4 weeks), last caught up Oct 8

Still open from before
- Alex Kim (every 2 weeks), not logged yet
```

When both lists are empty it reads `Nobody's still open this week.`

## Turning the Monday post on

The Monday post ships **off**. Add a `contact_weekly` block to `lucid.json`:

```json
"contact_weekly": {
  "enabled": true,
  "weekday": 1,
  "time": "09:30"
}
```

| Key | Type | Meaning |
|-----|------|---------|
| `enabled` | bool | Gates the post. Default `false`. |
| `weekday` | int | The cron weekday of the fire mark (`0`=Sunday … `1`=Monday … `6`=Saturday). Default `1`. |
| `time` | string | The `HH:MM` local fire mark. Default `"09:00"`. |

An absent block, or an absent key, reads the defaults. When enabled, a `time`
that is not `HH:MM` or a `weekday` outside `0`–`6` is refused at load, naming the
key. Pick a time that does not land on top of another scheduled message.

The post runs inside `lucid scheduler run`, beside the Engine and the other
nodes; restart the scheduler after changing the block. It goes only to your user
channel (`LUCID_USER_CHANNEL_ID`) — the block holds no channel id and no token.
It looks like this:

```text
Here's your week for staying in touch — no rush, the whole week is yours.

**Due this week**
- Sam Rivera (every 4 weeks), last caught up Oct 8

**Still open from before**
- Alex Kim (every 2 weeks), not logged yet

🎂 Birthdays this week: Jordan Lee (Wed Nov 4)
```

- **Empty sections are left out.** A week with nothing due and no birthdays
  posts nothing at all; the scheduler records a quiet `nothing-due` skip.
- **A long list is capped** at 1900 characters on a line boundary, ending
  `…plus more in lucid contact due.`
- **A host asleep at the mark** gets one late attempt on wake. Past 48 hours the
  post is skipped and you get a short alert instead of a list days late.
- **No double posts.** Each delivery writes a per-week receipt; a retry that
  finds the message already in the channel skips.
- **Its job store** is a small, disposable database separate from the Ledger
  (default under your user config directory; override with
  `LUCID_CONTACT_WEEKLY_DB`). `lucid scheduler status` lists it.

To see what Monday would post without waiting, run `lucid contact due` — the post
is built from the same two lists.

## The daily note

The daily note is a short morning message with today's birthdays and the two
check-in lists, posted to your own channel. Like the Monday post it is a fixed,
model-free template: no model is ever called, so the names on it never reach a
provider. It ships **off**. Add a `contact_daily` block to `lucid.json`:

```json
"contact_daily": {
  "enabled": true,
  "time": "07:30",
  "all_clear": true
}
```

| Key | Type | Meaning |
|-----|------|---------|
| `enabled` | bool | Gates the note. Default `false`. |
| `time` | string | The `HH:MM` local fire mark, every day. Default `"07:30"`. |
| `all_clear` | bool | What an empty day does: `true` posts one all-clear line, `false` posts nothing. Default `false`. |

An absent block, or an absent key, reads the defaults. When enabled, a `time`
that is not `HH:MM` is refused at load, naming the key. Like the Monday post, the
note runs inside `lucid scheduler run` (restart the scheduler after changing the
block), goes only to your user channel, and the block holds no channel id and no
token. Turning it on never posts on the spot: the first note goes out at the next
`time`.

It reads the same lists as the Monday post and `lucid contact due`, in this
order, with empty sections left out:

1. **🎂 Birthday today** — one line naming everyone whose birthday is observed
   today, joined by commas. A birthday later this week is left to the Monday post
   and `lucid contact due`.
2. **Still open from before** — first of the two lists, so whoever is furthest
   past their window is read first.
3. **Due this week**.

```text
🎂 Birthday today: Jordan Lee — a good day to reach out.

**Still open from before**
- Alex Kim (every 2 weeks), not logged yet

**Due this week**
- Sam Rivera (every 4 weeks), last caught up Oct 8
```

There is no opening line, so the birthday — the one thing that is about today —
stays on top. "Coming up next week" is left out. Off-limits and dormant people
never appear, exactly as on the Monday post.

**An empty day.** With no birthday today and nobody in either list:

- `all_clear: true` posts exactly this one line, so you can see the note ran:

  ```text
  Nobody on your check-in list needs you today — all clear.
  ```

- `all_clear: false` posts nothing. The scheduler records a quiet `nothing-due`
  skip, with no message and no alert — the same as the Monday post's empty week.
  A failed send still alerts, so silence means nothing was due, not that
  something broke.

The rest follows the Monday post's rules, on a daily rhythm:

- **A long note is capped** at 1900 characters on a line boundary, ending
  `…plus more in lucid contact due.`
- **A host asleep at the mark** still gets the note on wake while it is inside
  **6 hours** of the mark, sent as written. Past that the note is skipped and you
  get a short alert instead of a morning note at dinner time.
- **No double posts.** Each delivery writes a per-day receipt
  (`contacts/daily_receipt.json`); a retry that finds the message already in the
  channel skips.
- **Its job store** is its own small, disposable database, separate from the
  Ledger and from the Monday post's (default `contact-daily.db` under your user
  config directory; override with `LUCID_CONTACT_DAILY_DB`).
  `lucid scheduler status` lists it.
- **Mondays** carry both the daily note and the Monday post when both are on:
  the post is the week view and the note is the day view. Either can be turned
  off on its own.

To see what the note would say now:

```sh
lucid contact daily             # dry run: prints the note, or skipped: <reason>
lucid contact daily --json      # {date, would_send, skip_reason, text}
lucid contact daily --deliver   # post it now, exactly as the scheduler would
```

A dry run sends nothing, writes no receipt and never reads the channel. Outside
the 6-hour window it reports `past-cutoff`, and an empty day with `all_clear`
off reports `nothing-due`. `--deliver` posts through the scheduled path — the same
window, the same receipt — so use it only in place of a day's scheduled note. The
full failure table, with every alert's exact copy, is
[`../mvp/error-states.md`](../mvp/error-states.md) §"Scheduled nudges".

### Why the daily note lives in the contact feature

The other place a morning note could live is the morning card of the daily
[companion](companion.md). That was rejected for three reasons
([ADR-0017](../adr/0017-scheduled-nudges.md) §3):

- **The morning card is model-phrased.** Putting names in it would hand them to
  the model provider unless code kept them out of the prompt by hand. Here the
  contact feature's rule — no model, ever — holds by construction, and a test
  proves the note's code cannot reach a provider (P9: names never reach a model).
- **The note keeps its own time.** The card fires at the morning tripwire mark
  (`06:00` by default), which would move a `07:30` note 90 minutes earlier and tie
  it to the chain's clock.
- **The morning card is already the busiest message of the day.** The contact
  feature already renders these lists without a model, so the note reuses that
  renderer and leaves the card untouched.

## Merges, aliases and off-limits people

- **Names resolve to who they mean now**
  ([Resolving a subject](commands.md#resolving-a-subject)): an exact
  `person_key` wins, then a name you have claimed for someone
  (`lucid person claim`), then the one active person with that display name or
  alias — a dormant person never beats an active one. A name that matches more
  than one active person is refused with the candidate keys, so you can retry
  with the key.
- **Merges carry history.** After `lucid person merge`, cadences, contacts and
  snoozes recorded under either record belong to the merged person. Merging
  duplicates before setting cadences keeps each list clean from the start.
- **Off-limits people** (`lucid person off-limits`) can still be logged — it is
  your own record — but they never appear in the due view, the birthdays block,
  the Monday post or the wrap.
- **Dormant people** (`lucid person dormant`) — people who are not who you mean
  now — can still be logged, and keep their cadence and history, but they are
  left out of the due view, the birthdays block, the Monday post and the wrap.
  `lucid contact due --all` (and `due --wrap --all`) shows them anyway, each line
  ending ` (dormant)`, with `"dormant": true` on their rows under `--json`. The
  Monday post has no such flag. `lucid person dormant <name> --restore` brings
  them back onto the lists where their cadence places them.
- **The witness report never reads contact data.** Who you keep in touch with is
  never part of the friend-facing report.

## A subcommand shadows a literal name

`every`, `pause`, `resume`, `retire`, `snooze`, `void`, `due` and `daily` are
subcommands, so `lucid contact due` always runs the due view and
`lucid contact daily` always runs the daily note. The subcommand
names shadow a person with the same literal name — reach such a person by their
`person_key`, the same rule `lucid person` follows.

## See also

- [`commands.md`](commands.md) — the full command reference, including
  `contact`, `person` and `scheduler`.
- [`../adr/0014-contact-check-ins.md`](../adr/0014-contact-check-ins.md) — the
  design decisions and their reasons.
- [`../adr/0017-scheduled-nudges.md`](../adr/0017-scheduled-nudges.md) — the
  daily note, beside the other scheduled one-way nudges.
- [`../mvp/error-states.md`](../mvp/error-states.md) — every refusal (the `Ct-`
  rows) and every daily-note failure (the `Nd-` rows), with their exact copy.
- [`witness-report.md`](witness-report.md) — the weekly node this one is shaped
  like.
