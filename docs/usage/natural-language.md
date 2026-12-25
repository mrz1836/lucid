# Talking to Lucid — the natural-language surface

**The CLI is the contract; natural phrasing is the human interface.**

The `lucid` verbs in [`commands.md`](commands.md) are the canonical, precise
baseline — deterministic, scriptable, and unambiguous. But you should not have to
remember compact syntax like `closeout ddx 3/late-night …` while you're tired,
mobile, or speaking into voice-to-text. This page describes a **voice-first
layer**: a way to talk to Lucid in plain language and let a chat harness map what
you said onto the exact documented command.

Nothing here changes what Lucid *does*. It changes only how a request is
*phrased*. Every command the harness runs is one you could have typed yourself.

## How translation works

A chat harness with the [Lucid skill](../../skills/lucid/SKILL.md) installed reads
your message, recognizes the intended verb, and **assembles the documented
compact command** — then shells out to the same `lucid` core. Three properties
hold:

- **It invents no command, field, or flag of its own.** The harness can only
  assemble verbs that already exist in [`commands.md`](commands.md); if what you
  asked for isn't a real Lucid verb, it says so rather than guessing.
- **The binary still does the write.** The harness translates phrasing into a
  command; the deterministic, agent-free core performs the actual write and
  acknowledges only after it lands.
- **The compact form stays available.** Typing `lucid closeout ddx 3 …` (or the
  `/closeout` slash form) works exactly as before — precise, and the right tool
  when you want to be unambiguous or you're debugging.

Throughout this page the examples use a synthetic persona, **Sam**, whose chain
has three links — **stretch · water · read**. Swap in your own chain, words, and
numbers; the shapes are the same.

## Command coverage

Rule of thumb: **reads run immediately**, and the Engine's day-record writes
(`closeout`, `closeout backfill`, `mode`, `skip`) are **echoed back as the
assembled command and wait for a one-word confirmation** before they run —
voice-to-text is lossy, and a write lands an immutable day record. Lifecycle
state changes (`storm`, `profile`, and the anchor verbs that set up, confirm,
correct or retire an anchor) are echoed the same way. The one anchor exception
is the **capture tier** — a slip, a use, or a missed day — which runs at once,
like a capture ([Anchors, by kind](#anchors-by-kind)). Contact check-ins split
the same way: saying you were in touch, or skipping a week, runs at once, and a
cadence change is echoed ([Contact check-ins](#contact-check-ins)). Measurement
captures run at once like any `obs`, and voiding a reading is echoed
([Measurements](#measurements)). Settling who a name means — making someone
dormant, claiming a name, or moving a misfiled mention — is always echoed
([People — who a name means](#people--who-a-name-means)).

### Reads — run immediately

These never change the record, so the harness runs them as soon as it
understands you.

- **`status`** — *"How am I doing?"* / *"What's my Lucid status?"*
  → runs `lucid status`
- **`day`** — *"Show me yesterday."* / *"What did today look like?"*
  → runs `lucid day yesterday` (or `lucid day` for today)
- **`metrics`** — *"How's my streak?"* / *"What's my adherence and how many days
  since I quit soda?"*
  → runs `lucid metrics`
- **`log`** (capture) — *"Jot this down — the pressure drop might be what wrecks
  my knee."*
  → runs `lucid log "the pressure drop might be what wrecks my knee"`
- **`log`** (backdated capture) — *"Jot this down for yesterday — the power was
  out all evening."*
  → runs `lucid log "the power was out all evening" --day @yesterday`
- **`obs`** — pain / intake / elimination / mood / measurement micro-logs:
  - *"Log pain four in my knee."* → `lucid obs pain 4 knee`
  - *"I ate oatmeal and a coffee."* → `lucid obs ate oatmeal, coffee`
  - *"Log a BM, Bristol four."* → `lucid obs bm 4`
  - *"Mood's about a three, kind of restless."* → `lucid obs mood 3 restless`
  - *"I ate eggs and toast yesterday evening."* → `lucid obs ate eggs, toast @yesterday 19:30`
  - *"Weighed 151.4 this morning."* → `lucid obs measurement weight 151.4 lb`
    (for someone whose weight unit is lb; otherwise the harness asks
    *"lb or kg?"* first)
  - *"BP 118 over 76, pulse 62."* → three runs:
    - `lucid obs measurement bp-systolic 118 mmHg`
    - `lucid obs measurement bp-diastolic 76 mmHg`
    - `lucid obs measurement resting-hr 62 bpm`
  - *"My LDL from the March 3rd draw was 104 mg/dL."*
    → `lucid obs measurement ldl-c 104 mg/dL --day @2026-03-03`
- **`workout log`** (backdated capture) — *"Log the bike ride I did yesterday —
  about two miles, easy."*
  → runs `lucid workout log "2 mile bike ride, easy" --day @yesterday`
- **clinician `export packet`** — *"Export my clinician packet."* / *"Put
  together the whole history for my doctor."*
  → runs `lucid export packet clinician` (or `… clinician all`) — and posts
  **only the file path**, never the packet body.
- **measurement `export`** — *"Export my measurements."*
  → runs `lucid export measurements`; *"Just my weight since March."*
  → runs `lucid export measurements @2026-03-01 --metric weight` — and posts
  **only the file path**, never the rows.

### Writes — assembled, echoed, and confirmed

The harness assembles the compact command from what you said, shows it back, and
runs it after a one-word *"yes"*.

**`closeout`** — the nightly record.

- **Instead of typing** `lucid closeout ddx 3/late-night small night but the chain held`
- **you can say** — *"Close me out. I stretched and got my water in, but I didn't
  read tonight. Capacity's a three, it was a late one. Journal line: small
  night but the chain held."*
- **the harness assembles** `lucid closeout ddx 3/late-night small night but the chain held`
  (stretch → **d**one, water → **d**one, read → **x** skipped; capacity `3`;
  limiter `late-night`) and echoes it for your *"yes"* before it runs.

**`closeout` with a deliberate skip** — a link you skipped *on purpose, for a
reason*, on a link your chain marks excusable at a Retro. Take a chain of
`read` (the survival link), `stretch` (marked excusable) and `lights-out`:

- **Instead of typing** `lucid closeout dex 4 quiet night away --excuse 'stretch:guest room'`
- **you can say** — *"Close me out. Read a few pages; lights-out slipped. Stretched?
  No — skipped it on purpose, I'm in a guest room. Capacity four. Line: quiet
  night away."*
- **the harness assembles** `lucid closeout dex 4 quiet night away --excuse-file <file>`,
  with the file holding `stretch: guest room` (read → **d**one, stretch →
  **e**xcused, lights-out → **x** skipped), and echoes it for your *"yes"*. The
  reason travels in a file, so its punctuation never meets the shell, and it is
  stored in your own words.

**`closeout skip`** — an honest miss (a real zero; no makeup work is ever owed).

- **Instead of typing** `lucid closeout skip`
- **you can say** — *"I missed the whole thing last night — mark it honestly."*
- **the harness assembles** `lucid closeout skip` and confirms before running.

**`closeout backfill`** — record a recent night that ran but went unlogged
(7-day window).

- **Instead of typing** `lucid closeout backfill yesterday ddf 2 did it, just forgot to log`
- **you can say** — *"I did the chain yesterday but forgot to log it — stretched,
  drank my water, only got a page in on the floor. Capacity two."*
- **the harness assembles** `lucid closeout backfill yesterday ddf 2 did it, just forgot to log`
  (stretch → **d**one, water → **d**one, read → **f**loor) and confirms first.

**`mode`** — declare today's Engine mode (locks at the bell).

- **Instead of typing** `lucid mode yellow`
- **you can say** — *"Make today a yellow day."* / *"I'm running on empty — red
  mode."*
- **the harness assembles** `lucid mode yellow` (or `red`) and confirms before
  running.

**`mode --day`** — fill in a mode you never declared on a recent day (gap-fill
only; it never changes a mode you did declare).

- **Instead of typing** `lucid mode yellow --day @yesterday`
- **you can say** — *"I never called yesterday — it was a yellow day."*
- **the harness assembles** `lucid mode yellow --day @yesterday` and confirms
  first. Outside the 7-day window, or on a day you already declared, the command
  refuses and writes nothing.

### Lifecycle — declared state changes

Less frequent, but consequential — a storm stays your budget, a profile switch
moves your clocks. The harness echoes these for a confirm too.

**`storm`** — declare or end a pre-committed incapacity state.

- **Instead of typing** `lucid storm travel-week`
- **you can say** — *"Declare a storm — I'm traveling all next week and can't hold
  the chain."* / *"The storm's over, I'm back."*
- **the harness assembles** `lucid storm travel-week` (or `lucid storm end`).

**`anchor`** — set up a dated anchor: a milestone, a quit, a limit, or a habit.

- **Instead of typing** `lucid anchor add quit-soda 2026-03-01 --kind quit`
- **you can say** — *"Set an anchor — I quit soda on March 1st."* / *"Mark the day
  I cleared the 30-day gate, April 1st."*
- **the harness assembles** `lucid anchor add quit-soda 2026-03-01 --kind quit`
  (or `lucid anchor add gate-30 2026-04-01 cleared the first gate` — a date that
  matters, so a plain milestone). Read the running numbers back with `metrics`.
  Logging what happens to an anchor afterward has its own section:
  [Anchors, by kind](#anchors-by-kind).

**`profile`** — switch to a named clock profile (effective the next logical day).

- **Instead of typing** `lucid profile travel`
- **you can say** — *"Switch me to my travel schedule."* / *"Back to my default
  clock."*
- **the harness assembles** `lucid profile travel` (or `lucid profile default`).

### Contact check-ins

Sam keeps a check-in cadence with a few people ([`contact.md`](contact.md)). The
split follows the anchors: **saying you were in touch runs at once**, and
**changing what the lists mean is echoed** for a *"yes"*.

**Capture — run at once, receipt first.** Logging contact, or skipping one week,
can only make the record more truthful, so the harness runs it as soon as it
understands you and leads with the `contact_…` receipt. Either direction counts —
they called, you texted, you ran into each other — so the harness never asks who
reached out. A note goes through `--note-file`.

- *"Talked to Alex Kim yesterday."*
  → `lucid contact Alex Kim --day @yesterday`
- *"Jordan Lee called tonight — we caught up about the move."*
  → `lucid contact Jordan Lee --via call --note-file <note>` (note: "caught up
  about the move")
- *"Skip Casey Park this week, they're traveling."*
  → `lucid contact snooze Casey Park`

**Reads — run at once.**

- *"Who do I need to catch up with?"* / *"Who's due this week?"*
  → `lucid contact due`, relayed as printed
- *"Who's still open this week?"* — a Sunday look back
  → `lucid contact due --wrap`

**Cadence changes and corrections — echoed and confirmed.**

- *"Check in with Jordan Lee every 3 weeks."*
  → `lucid contact every Jordan Lee 3w`
- *"Every month or so for Riley Moss."* — the window grammar has days and weeks,
  not months, so the harness proposes `lucid contact every Riley Moss 4w` in its
  echo, and your *"yes"* or your correction decides.
- *"Pause Casey Park for now."* → `lucid contact pause Casey Park` (and later
  `lucid contact resume Casey Park`)
- *"That wasn't Jordan, I meant Riley."*
  → `lucid contact void <receipt>`, naming the earlier receipt, and then the
  capture `lucid contact Riley Moss`

The lists use one status word, "due", and the harness relays them as printed:
no count of days, no question about why someone was not reached, never "overdue".
A name that matches no one is refused with a pointer to `lucid person create`;
a name that matches several people comes back with the candidates, and the
harness asks which one.

### People — who a name means

Sam knows two people called Jordan: an old contact from one passing mention,
recorded years ago as "Jordan", and "Jordan Lee", who matters now. Until Sam says
otherwise, a bare "Jordan" goes to the old record. Four `lucid person` verbs
settle that, and each one changes which person a name or a mention belongs to — so the harness **always echoes** the assembled
command and waits for a *"yes"*:

- *"I don't care about Jordan anymore."*
  → `lucid person dormant Jordan` — the old record is kept, and a bare "Jordan"
  goes to the one active Jordan from now on.
- *"When I say Jordan I mean Jordan Lee."*
  → `lucid person claim "Jordan Lee" Jordan`
- *"The old Jordan is back in my life."*
  → `lucid person dormant Jordan --restore`
- *"That lunch entry was really Jordan Lee."*
  → `lucid person move-ref <raw_id> --from Jordan --to "Jordan Lee"`, naming the
  entry's raw id

None of these runs on a guess. If the binary answers with candidates — two
records hold the name, or the name now means someone else — the harness lists
them and asks which person Sam means, then re-runs with that `person_key`. A
claim that another active person blocks comes back with its remedy; the harness
relays it and adds `--force` only when Sam says to override. Earlier entries
never move on their own: only `move-ref` moves one, and `lucid person reconcile`
lists any mention Lucid is holding until Sam decides.

### Measurements

Sam logs a weight, a blood-pressure number, or a lab value as
`lucid obs measurement <metric> <value> <unit>`, one run per metric
([`commands.md`](commands.md#obs)). **Capture runs at once, receipt first**,
like every `obs`: a reading is additive and overwrites nothing, so the harness
runs it as soon as it understands you and leads with the `obs_…` receipt. The
unit is always the third token, before any note or `#tag`.

- **Units.** A unit is implied only where it is universal for the metric
  (blood pressure → `mmHg`, pulse or heart rate → `bpm`); any other missing
  unit, and any missing value, gets one question — never a guess. A
  deployment's own notes may fix a default unit (for example, weight in lb).
- **Slugs.** Keep them stable — `weight`, `bp-systolic`, `bp-diastolic`,
  `resting-hr`, and lab slugs like `ldl-c` and `a1c` — so a series stays one
  series. Lucid does not enforce a metric vocabulary; the harness reuses the
  slug you already log under.
- **Relayed, never read into.** The harness relays the receipt and never calls
  a value high, low or abnormal.

**Fixing a reading — echoed and confirmed.** A reading is never edited in
place: it is voided, and the right value is logged again. A void makes a
reading stop counting, so the harness echoes it for a *"yes"*, like
`anchor void` and `contact void`.

- *"That weight was wrong — it should've been 165.0."*
  → the harness finds the reading (from the capture receipt or
  `lucid day <date>`), echoes it — date, metric, value, unit — with the two
  commands, waits for *"yes"*, then runs `lucid obs void <obs-id>` and
  `lucid obs measurement weight 165.0 lb --day @<that date>`.

The void files under today and takes no `--day` and no reason; the re-log's
`--day` puts the right value back on the day it was measured. `lucid day` keeps
both records, and only the re-logged value counts in `lucid export measurements`
and the clinician packet. Only measurement readings can be voided — a workout or
a memory is corrected with its own `amend`.

## Anchors, by kind

An anchor's **kind** decides both its honest number and what is worth saying
about it ([`commands.md`](commands.md#anchor)). Sam keeps four:

- **`first-gate`** — a `milestone`: a date that matters. Nothing to log.
- **`smoke-free`** — a `quit`: something stopped. Only a slip is logged.
- **`late-night-snacks`** — a `limit` of 4 days in 90: rarely, and on purpose.
  Each use is logged with its intent.
- **`morning-walk`** — a `habit`: something done often. Only a miss is logged,
  plus one weekly confirm.

**Logging what happens — the capture tier, run at once.** A slip, a use, or a
missed day is cheap, append-only, and only ever makes the record more honest, so
the harness runs it as soon as it understands you and **leads with the receipt**
(the `anchorev_…` id). A note goes through `--note-file`, so punctuation in it can
never cut the write short. A mishearing is fixed with `anchor void` (below).

- *"Smoked again last night."*
  → `lucid anchor slip smoke-free --day @yesterday`
- *"Had a planned slice of cake at the party."*
  → `lucid anchor use late-night-snacks --planned --note-file <note>` (note:
  "a slice of cake at the party")
- *"Raided the fridge at midnight — didn't mean to."*
  → `lucid anchor use late-night-snacks --slip` — no `--day` needed: a use logged
  after midnight and before the rollover lands on the evening it belongs to.
- *"Skipped the morning walk — I'm at a friend's place."*
  → `lucid anchor miss morning-walk --note-file <note>` (note: "at a friend's
  place")

A planned use is spend, not failure: it never resets anything, so there is no
reason to soften it or to hide it. A single missed walk means nothing either —
the signal is two in a row.

**Setting up, reclassifying, confirming, correcting, retiring — echoed and
confirmed.** These change what the numbers mean, so the harness shows the
assembled command and waits for a *"yes"*.

- *"Late-night snacks should be rare — four nights in ninety, starting today."*
  → `lucid anchor add late-night-snacks <today> --kind limit --allowance 4 --window 90`
- *"Track the morning walk as a habit."*
  → `lucid anchor add morning-walk <today> --kind habit`
- *"Make late-night snacks three in ninety instead."*
  → `lucid anchor kind late-night-snacks limit --allowance 3 --window 90`
- *"That slip was wrong — I didn't smoke last night."*
  → `lucid anchor void <receipt> --reason-file <reason>`, naming the slip's
  receipt from the earlier ack
- *"The morning walk is just who I am now — graduate it."*
  → `lucid anchor sunset morning-walk --graduated`

**The weekly confirm.** A habit's quiet days count as **kept** only once you
confirm them; until then they are unaccounted, never assumed. Once a week the
harness asks one question that names the real span, read from `metrics --json`
(`habit.next_confirm_from` through yesterday), so a skipped week is asked about
rather than assumed:

- **the harness asks** — *"Any misses since January 18th on morning-walk?"*
- **you say** — *"Just Tuesday — I was sick."*
- **the harness assembles** `lucid anchor miss morning-walk --day 2026-01-20`
  and then `lucid anchor confirm`, echoes both, and runs them on your *"yes"*.
  The confirm's ack names the exact span it covered
  (`morning-walk: confirmed 2026-01-18–2026-01-24 …`), and the harness says it
  back. The Tuesday miss stays a miss inside the confirmed span.

## The night close-out, step by step

Close-out is the one write that needs several required pieces at once — the
per-link states, your capacity, an optional limiter, and your journal line — so
it's where voice-first earns its keep. The harness collects **only what's
missing**: it keeps whatever you already said, asks for exactly the gaps, and
never re-asks something you've given.

The required pieces, for a chain of *N* links:

- **Link states** — one character per link, in chain order: **d**one, **f**loor
  (a reduced but real rep), **x** skipped. Sam's three-link chain wants three
  characters, e.g. `ddx`. A fourth state, **e** excused, exists only on a link
  the chain marks excusable at a Retro — never the survival link — and always
  with a reason.
- **Capacity** — a single digit **1–5** (1 depleted → 5 resourced).
- **Limiter** *(optional)* — a one-word tag for what capped you (`/late-night`,
  `/travel`). Skipped freely; never a blocker.
- **Journal line** — your one line, written down verbatim.

**Everything at once** — Sam says: *"Close me out. I stretched and got my water
in but didn't read. Capacity three, it was a late one. Line: kept it small but
kept it."*
The harness has all four pieces (`d d x`, capacity `3`, limiter `late-night`,
the line), assembles `lucid closeout ddx 3/late-night kept it small but kept it`,
echoes it, and runs on your *"yes"*.

**Only the gaps** — Sam says: *"Close me out — stretched and drank my water,
skipped the reading."*
The states are clear (`ddx`) but capacity and the line are missing, so the
harness asks **only** for those: *"Got it — stretched and watered, reading
skipped. What was your capacity, 1 to 5, and your line for tonight?"* It does
**not** re-ask the link states you already gave.

**A skip on purpose** — on a chain whose `stretch` is marked excusable, a skip
said *on purpose* maps to `e` with your own reason (*"skipped the stretch on
purpose, I'm in a guest room"* → `e` for stretch, reason `guest room`, passed
through `--excuse-file`). The guided prompt for an excusable link offers
`done / floor / skipped / excused`, and the reason rides in the same answer:
`excused — travel`. Three rules hold:

- The harness **never invents a reason**. If you say a skip was deliberate but
  not why, it asks one question for the missing reason —
  *"What's the reason for excusing stretch?"* — and waits. It does not fill in
  "travel" because you are away, or anything else you didn't say.
- A skip with no *on purpose* stays **x** skipped. The harness doesn't upgrade a
  plain miss to excused, and on a link the chain doesn't mark excusable the
  binary refuses `e` — the harness relays that and asks whether it was `x` or
  `f`.
- Echo-and-confirm is unchanged: the assembled command, excuse file included, is
  shown back and runs on your *"yes"*.

Forgot to say it was deliberate? A skip on a sealed night can still become
excused — *"Last night's stretch skip was on purpose, guest room"* → the harness
assembles `lucid closeout amend --day @yesterday --excuse-file <file>` (the file
holds `stretch: guest room`) and confirms first. It works within the backfill
window and only turns a skipped excusable link into excused; done, floor and
capacity stay as recorded.

## Reads run, writes confirm

One rule keeps voice-first both fast and honest:

- **Read verbs run immediately.** `status`, `day`, `metrics`, `log`, and `obs`
  change no day record (a capture is additive and never overwrites a decided
  day), so the harness runs them the moment it understands you — no confirmation
  step. The anchor **capture tier** — `anchor slip`, `anchor use`, `anchor miss` —
  runs the same way, leading with the receipt: logging a lapse can only make the
  record more honest, and `anchor void` fixes a mishearing. So do the contact
  captures — `contact` and `contact snooze` — and the read `contact due`;
  `contact void` fixes a mishearing there. A measurement is an `obs` capture
  and runs the same way; `obs void` fixes a wrong reading.
- **State-writing verbs are echoed and confirmed.** `closeout`,
  `closeout backfill`, `mode`, and `skip` land or move an Engine day record, so
  the harness **assembles the compact command, shows it back, and waits for a
  one-word confirmation** (*"yes"*) before running it.

The reason is voice-to-text itself: it mishears a digit, flips a link state, or
drops a word — and a close-out writes an **immutable** day record plus a journal
line. A one-word confirm is cheap insurance that the record stays true to what
you actually did. The lifecycle verbs `storm` and `profile`, and the anchor verbs
that change what a number means — `anchor add`, `kind`, `confirm`, `void`,
`sunset` (including `--graduated`) and `rename` — are consequential state changes
and are echoed for the same one-word confirm, as are the contact verbs that
change what the due lists mean — `contact every`, `pause`, `resume`, `retire`
and `void` — and `obs void`, which makes a measurement reading stop counting.

## When the harness asks instead of guesses

The harness never fabricates a missing detail to avoid a question. When a
**required** piece is absent or ambiguous, it asks **one** concise question and
waits — it does not guess a link state, a capacity, an observation field, or a
unit you didn't give.

- **A missing link state** — *"Close me out, I mostly got through it."*
  "Mostly" isn't a state, so the harness asks which links landed rather than
  inventing a pattern: *"Which of stretch, water, read were done, and which fell
  to the floor or got skipped?"*
- **An ambiguous observation** — *"Log some pain."* No location or level, so it
  asks *"Where, and how bad?"* instead of writing a placeholder.
- **A unit that isn't universal** — *"Log my weight, 70.5."* Weight comes in
  more than one unit, so it asks *"lb or kg?"* — unless the deployment's own
  notes fix a default unit.
- **A reading with no value** — *"Log my blood pressure."* There are no numbers
  to log, so it asks *"What were the two numbers?"*
- **A count that doesn't fit the chain** — if the states you give don't total
  your chain's link count (three characters for a three-link chain), the harness
  flags the mismatch and asks, rather than padding or trimming to fit.
- **A deliberate skip with no reason** — *"Close me out — skipped the stretch on
  purpose."* An excused link needs its why, so the harness
  asks one question for the missing reason (*"What's the reason?"*) rather than
  supplying one.
- **A use with no intent** — *"Had some cake last night."* A limit use needs its
  intent, and the binary refuses to guess it, so the harness asks *"Planned, or a
  slip?"* rather than picking one.
- **Which anchor** — a lapse that could belong to more than one anchor, or to
  none, gets one question naming the candidates; the harness never files it
  under the nearest-sounding label.

One question, then it proceeds. The goal is to remove typing, not to remove the
truth.

## What doesn't change — the boundaries

Talking to Lucid is a phrasing layer over the same core. The guarantees that
make Lucid trustworthy hold exactly as they do on the command line:

- **Engine verbs stay deterministic and are relayed verbatim.** The harness
  surfaces the Engine's own output — a streak, a close-out acknowledgement, a
  status line — **never scored, embellished, or celebrated.** No praise is
  added, no number is recomputed.
- **Every write goes through `lucid`.** The harness only assembles and runs the
  documented command; the deterministic, agent-free core performs the write and
  acknowledges after it lands. The harness never writes state itself.
- **Mirror content is never scored.** Your journal line and captures are held,
  not graded — the voice-first layer adds no judgement to what you write.
- **The Ledger is never hand-edited.** No agent or harness touches the files
  under `~/.lucid/` directly; the store is append-only and schema'd, and the
  only way in is a `lucid` verb.

## Not yet: `/checkin`, `/reflect`, `/ask`

Three Mirror verbs — [`checkin`](commands.md#serve), [`reflect`](commands.md#reflect),
and [`ask`](commands.md#ask) — are **provider-backed** (they need an LLM backend)
and are **not yet wired** into this natural-language layer. Until they ship,
drive them by their documented forms. Their voice-first phrasing is **deliberately
deferred** so the gap stays a conscious choice, not an omission — this page will
grow to cover them when they land.
