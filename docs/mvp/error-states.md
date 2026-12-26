# Lucid MVP — Error States

This page enumerates every failure mode named in the doc set and
specifies, for each one, the trigger, the system behavior, the
user-visible message, the side effect on `~/.lucid/`, and the
recovery path. It is the unified table that
[`agent-contracts.md`](agent-contracts.md),
[`steel-thread.md`](steel-thread.md), and
[`local-runtime.md`](local-runtime.md) all reference but none own.

The rules below are binding. If a coding agent encounters a failure
mode not listed here, the correct response is a doc edit on this page
before any code change. **Scope note:** this page owns the
Mirror-thread failure modes; the deterministic modules own theirs in
the same table format —
[`engine-module.md`](engine-module.md) §"Error states" and
[`observations-module.md`](observations-module.md) §"Error states".
The cross-cutting principles below bind all three tables.

## Cross-cutting principles

* **Capture is honored before structure.** A failure downstream of
  `storage.write_raw` (Structuring, Reflection, Safety) never deletes
  the raw entry. The user's ground truth stays.
* **No silent state.** Every failure either surfaces a user-visible
  message or writes a record that names what went wrong (e.g.
  `notes: "structuring failed (parse)"`). There is no quietly
  swallowed error. (Enricher fetch failures satisfy this by writing
  to the outbound audit log rather than messaging the user —
  enrichment is never load-bearing, and the log is the record.)
* **Hypothesis framing survives errors.** Fallback messages are calm
  and honest. They do not perform empathy and do not invent a status
  the system did not earn ("I held that response — let me ask
  differently.", not "Sorry, my brain is broken!").
* **User-facing errors read as prose, not package internals.** A message
  the user sees names what happened and its remedy in plain language; it
  never leaks a package prefix (`storage:`, `engine:`) or a Go type. When
  a storage or engine op already composed a complete user sentence, the
  router strips its prefix so the sentence reaches the user unadorned (the
  `self` / `person` / `gratitude merge` paths); an opaque I/O failure is
  wrapped with intent instead ("could not read the …: …").
* **No external send is ever a recovery option.** Failure recovery
  never escalates to a webhook, email, or DM. Lucid is local-first
  per [`product-principles.md`](product-principles.md) §3 and §7.
  (The Engine's three pre-committed template sends are *designed*
  behavior with their own error table in
  [`engine-module.md`](engine-module.md) — they are never used as a
  failure-recovery path for anything on this page, and no failure
  here may trigger one.)

## Per-agent failures

### Intake (`/checkin`)

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| I-1 | LLM returns malformed payload (1st attempt) | Retry once with a stricter prompt. | (none — retry is silent) | (none) | If the retry succeeds, continue. |
| I-2 | LLM returns malformed payload (2nd attempt) | Return `stop_reason: "user_exit"` with `answers: []`; surface a brief apology. | "I held that — let me try a different opening another time. Nothing saved." | None. (No `raw/` write because there is no bundle.) | User can rerun `/checkin`. |
| I-3 | User types `/done` or `/cancel` mid-question | Stop immediately; return `stop_reason: "user_exit"` with whatever `answers` exist so far. | Router writes a partial bundle if `answers` is non-empty (*"Saved what we had as `raw_<id>`."*); writes nothing if empty (*"Stopped — nothing saved."*). | Conditional `raw/<id>.md`. | User can `/log` or `/checkin` again. |
| I-4 | User goes silent for > harness timeout mid-question | Same as I-3 (`user_exit`). The router does not re-prompt. | Same as I-3. | Same as I-3. | User reopens the thread and runs the command again. |
| I-5 | `max_questions_reached` (4th answer received) | Return `stop_reason: "max_questions_reached"`, full bundle. | "I've got what I need — saved as `raw_<id>`." (fixed copy from [`agent-contracts.md`](agent-contracts.md) §1) | `raw/<id>.md` written. | Continue downstream pipeline as normal. |
| I-6 | Bundle fails the ≥ 90% user-authored token check | Reject the bundle, retry the LLM call with a stricter prompt. | (none on the first reject — the user only sees the eventual successful bundle or the I-2 fallback) | (none until success) | Treat as I-1 / I-2. |

### Structuring

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| S-1 | LLM returns malformed JSON (1st attempt) | Retry once with a stricter prompt. | (none) | (none) | If retry succeeds, continue. |
| S-2 | LLM returns malformed JSON (2nd attempt) | Write a processed artifact with empty arrays and `notes: "structuring failed (parse)"`. | (none — Structuring is silent to the user; the next ack covers capture) | `processed/<id>.json` with empty arrays. | Reflection sees the empty artifact and returns `no_pattern`. User-driven `lucid replay <id>` (post-MVP) re-runs Structuring with the same raw. |
| S-3 | Raw entry body is empty (e.g. `/log ""`) | Write a processed artifact with empty arrays and `notes: "raw body empty"`. No retry. | "Saved as `raw_<id>` — looks like the body was empty, so I'll skip looking for patterns." | `raw/<id>.md` (with empty body) and `processed/<id>.json` (empty + notes). | User can run `/log` again with content. |
| S-4 | `notes` contains a phrase-blocklist hit (regression) | Validation rule fires before write; treat as S-1 (retry). | (none) | (none) | If the retry still produces a hit, downgrade to S-2 path. |
| S-5 | `storage.update_person` fails for a mention (e.g. wordlist file missing) | Abort the write_processed call; log internally; surface a fallback ack. | "Saved as `raw_<id>` — I had trouble organizing the people in this one; I'll catch up next time." | `raw/<id>.md` written; **no** `processed/<id>.json`. | Once the wordlist is restored, re-run Structuring (post-MVP `lucid replay`). |

### Reflection — `propose` (`/checkin`)

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| R-1 | LLM returns malformed output (1st attempt) | Retry once. | (none) | (none) | If retry succeeds, continue. |
| R-2 | LLM returns malformed output (2nd attempt) | Return `outcome: "no_pattern"` with a generic message. | "I don't have enough yet to say anything useful — want to keep going?" | None. | User can `/log` more or wait for the next `/checkin`. |
| R-3 | `recent_window` is empty (first or near-first entry) | Return `outcome: "no_pattern"` without an LLM call. | Same as R-2. | None. | Same as R-2. |
| R-4 | Current artifact has empty `emotions`, `themes`, **and** `people` | Return `outcome: "no_pattern"` without an LLM call. | Same as R-2. | None. | Same as R-2. |
| R-5 | Proposed `shape_tag` is in `rejected_shape_tags` | Validation fires; retry with the rejected tag included in the prompt's "do not propose" list. | (none) | (none) | If the retry still proposes a rejected shape, downgrade to R-2 (`no_pattern`). |
| R-6 | Bootstrap mode active (`bootstrap: true`) | Router suppresses Reflection entirely; if Reflection is somehow invoked, it must return `no_pattern` immediately. | (none — capture ack only, no proposal turn) | None. | After `/bootstrap done`, the next `/checkin` resumes proposals. |

### Reflection — `surface_for_recall` (`/reflect`)

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| R-7 | `insights_window` is empty for the past 7 days | Router substitutes the two most recent insights regardless of age and adds a `/log` prompt. | "Quiet week — nothing landed as a validated insight in the last seven days. Want me to surface the two most recent ones from before that?" | None until the user responds. | User confirms or declines. |
| R-8 | LLM returns malformed `ordered_insights` | Retry once. If still malformed, fall back to surfacing each insight verbatim ("Earlier you saved: '<canonical statement>'. Still resonating?"). | Verbatim insights, no novel framing. | Same as the happy path on response. | (none — the verbatim path is itself the recovery) |
| R-9 | All validated insights have already been confirmed/softened/retired this week | Treat the user response (if any) as idempotent — `status_history` accepts duplicate confirms within a week. | "I noticed I've already heard from you on these this week — anything you want to revisit?" | (potential append to `status_history` if the user re-confirms) | (none — graceful) |
| R-15 | A rule question gets an answer that maps to none of kept / lapsed / retire | Record nothing on the rule; the insight-status part of the response is processed independently; no re-prompt. | (none — the conversation simply moves on) | No `rule_history[]` append. | The rule resurfaces at the next recall as usual. |

### Reflection — `answer_grounded` (`/ask`)

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| R-10 | `insights_slice`, `reflections_slice` **and** `self_facts_slice` all empty | Return `outcome: "insufficient"` without an LLM call. | "I don't have anything validated yet — try `/checkin` or `/log` first." | None (`/ask` never writes). | User can `/log` or `/checkin`. |
| R-11 | LLM returns malformed output (1st attempt) | Retry once. | (none) | (none) | If retry succeeds, continue. |
| R-12 | LLM returns malformed output (2nd attempt) | Return `outcome: "insufficient"` with a short fallback. | "I had trouble pulling that together — want to ask it differently?" | None. | User retries `/ask`. |
| R-13 | Output cites an id not in the supplied slice | Validation fires; retry once with the slice ids restated in the prompt. If still invalid, Safety/Consent blocks the answer (see Safety section below). | "I held that response — let me ask differently." | None. | User retries `/ask`. |
| R-14 | Output contains advice / recommendation / therapeutic framing | Safety/Consent blocks. | Same as R-13. | None. | Same. |

### `/person` (deterministic view — no agent, no LLM)

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| P-1 | `/person <name-or-key>` matches no live `people/` record — the query is **neither an exact `person_key`** (a tombstone key resolves forward to its canonical record) **nor** a `display_name`/`aka[]` form, **nor** a form an active person claims. Key resolution is tried first, then the claim, then name/aka ([`data-model.md`](data-model.md) §"Resolving a bare name"), so read and write accept the same identifiers. | Return the empty state; never guess. | "No one by that name yet — people appear here as you mention them." | None (read-only). | User checks spelling, supplies the `person_key`, or mentions the person in an entry. |
| P-2 | `<name>` means more than one person — with no active claim on the form, two or more **active** people hold it exactly (as `display_name` or an `aka` form), or only **dormant** people hold it and two or more active people have it as their first name | List the candidates by display name and first-seen date — active people first, then dormant people, ranked last and labeled `dormant`; render nothing else. An **active** exact holder alongside dormant ones is not §P-2: the view renders the active person and names the dormant ones on one line. | "That matches more than one person — which did you mean: <list>?" — each candidate reads `Sam (first seen 2026-11-17)`, and a dormant one `Sam (first seen 2023-03-04, dormant)`. | None. | User re-runs with a disambiguated name or a `person_key`; or settles the name for good with `lucid person claim` or `lucid person dormant`. |
| P-3 | The matched person is named in the off-limits registry | Render the view with a standing header note; inference-derived material is absent by construction (the person was redacted from every agent slice, so no insight or proposal references them). | "<name> is off-limits to inference — what follows is your raw record only: mentions and dates, nothing derived." | None. | (none — this is designed behavior, not a failure) |

### People — held mentions (capture, deterministic, agent-free)

Capture assigns each mention through the shared resolver
([`data-model.md`](data-model.md) §"Resolving a bare name"). When it cannot name
exactly one person, it **holds** the mention instead of assigning it first-come.
This is a state, not a failure: capture never fails on it, and one command
settles it.

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| P-11 | With no active claim on the form, capture (`update_person`, during `lucid structure` or a check-in) cannot assign a mention to one person: **(a)** two or more active people hold the form exactly — as `display_name` or an `aka` form, including a form two records share through `aka[]`; **(b)** only dormant people hold it and two or more active people have it as their first name; or **(c)** the only active holder is found only through `aka[]` while the form's slug path holds only dormant people. A shared first name alone never holds a mention. | The mention is **held, not assigned**: it is counted for no one — no `entry_refs` id, no mention count, no agent slice — until a pin settles it. `lucid person reconcile` lists it with its fixes. A lookup of the form shows §P-2 in (a) and (b); in (c) it resolves to the sole active `aka` holder, as `/person` always has — the `aka` discovery read can hold a mention but never assign one. | None at capture (the `structure` summary is unchanged). `lucid person reconcile` lists it under `Held mentions` — e.g. `- raw_2026_11_18_09_00: "Sam" could mean "Sam" (person_s-oak) / "Sam Rivera" (person_s-river).` | The processed artifact gets a `held_people[]` entry and `identity/identity.jsonl` one `hold` event, once per `(raw_id, form)`; a `structure --force` re-run keeps it held with no second event. Nothing under `people/` is written. | `lucid person claim <key> "<form>"` or `lucid person dormant <key>` — either pins every held mention of the form that then resolves to exactly one person, and lists them in its receipt — or `lucid person move-ref <raw_id> --to <key>` for this one mention. |

### Person (write verbs) — the curation verbs (deterministic, agent-free)

The `/person` rows above cover a *read*. These cover the ten **curation
writes** — `person create | merge | alias | rename | set | off-limits |
dormant | claim | release | move-ref` (scope.md §4; [`data-model.md`](data-model.md)
§"Merge & redirect", §"Deliberate creation", and §"Identity log") — which
deliberately mint a person (no model call), repair a nickname/full-name split,
record another written form, fix a display name, add the user-authored
`dob`/`relationship`/`notes`, toggle P-3 redaction, mark who matters now
(`dormant`, `--restore`), say who a bare name means (`claim`, `release`), or
move one misfiled mention (`move-ref`). The last four append to
`identity/identity.jsonl` and never write `people/`. All are on the **strict
tier**: the rejection is decided from the store *before* any write, the copy is
fixed and model-free, the exit is non-zero, every row ends with the
nothing-was-saved clause, and no record is deleted (a merge leaves a redirect
tombstone). Subjects are resolved by **record targeting**
([`data-model.md`](data-model.md) §"Resolving a bare name"): an exact
`person_key` wins, else an exact `display_name`/`aka[]` match across active and
dormant records — and when that match disagrees with who the name means now, or
more than one record matches, the verb is refused and never guesses.
`person dormant --restore` considers only dormant records. Tombstones are
skipped in matching, so a merged-away form resolves to its one canonical record.
`create` is the exception: it does not *resolve* an existing subject, it
**derives** a key and mints identity (see the note after the table), so P-4/P-5
do not apply to it.

| # | Trigger | System behavior | User-visible message | Disk side effect |
|---|---------|-----------------|----------------------|------------------|
| P-4 | A subject (name or key) names **no live record** | Reject before any write; never guess. The remedy travels with the error. | `no one matches "andy" — check the name or run lucid person <name>; nothing was saved.` | None |
| P-5 | A subject matches **more than one** live record — or its exact match **disagrees** with who the name means now (a claim, or a dormant holder whose bare name now routes to someone else) | Reject — never guess which. Names the candidate keys so the retry is exact: active people first, then dormant ones, each dormant key followed by ` (dormant)`. With no dormant candidate the copy is byte-identical to before. | `"sam" matches more than one person — disambiguate with a person_key (person_s-… / person_s-…); nothing was saved.` / `"Sam" matches more than one person — disambiguate with a person_key (person_s-river / person_s-oak (dormant)); nothing was saved.` | None |
| P-6 | `person merge` whose source and target resolve to the **same** canonical record | Reject — there is nothing to merge (the store's `MergePersons` is a no-op for this too, so a retry is harmless). | `"alex" is already that person; nothing was saved.` | None |
| P-7 | `person alias` whose new form already resolves to a **different** live record | Reject — an alias never hijacks another person's slug (merge them instead if they are the same). | `the form "ali" already belongs to another person — use lucid person merge if they are the same; nothing was saved.` | None |
| P-8 | `person rename` onto a name that already **uniquely identifies a different** live record | Reject — a rename never creates a duplicate identity; steer to merge. Two people who *coincidentally* share a name from capture stay as they are (the intentional §P-2 state); only the explicit rename that would add a collision is refused. | `"alex" already identifies another person — use lucid person merge if they are the same; nothing was saved.` | None |
| P-9 | Blank or malformed input — an empty subject/value, a `person set`/`person create --dob` that is not a civil `YYYY-MM-DD`, a blank `claim`/`release` form, or a `person dormant --reason-file` of more than one line | Reject before any write. | `a person name is required; nothing was saved.` / `could not read the date of birth "04/12/1990" (want YYYY-MM-DD); nothing was saved.` / `a name form is required; nothing was saved.` / `a dormant reason is one line; nothing was saved.` | None |
| P-10 | `person claim` on a form a **different active** person holds — its slug-path holder, an exact `display_name`/`aka` holder, or its current claimant — without `--force` | Reject before any write; name every active holder and the remedy. A dormant holder, a dormant claimant, and a person who only shares the first name never trigger it. With `--force` the claim is written: a displaced claimant is released first, and the receipt names everyone it overrode — they stay active and reachable by `person_key`. | `the form "Sam" is held by "Sam" (person_s-oak), who is active — mark them dormant with lucid person dormant person_s-oak, or re-run with --force; nothing was saved.` / `the form "Sam" is held by other active people — "Sam" (person_s-oak) / "Sam" (person_s-oak-2); mark each dormant with lucid person dormant <key>, or re-run with --force; nothing was saved.` | None |
| P-12 | `person move-ref` that cannot apply: an unknown raw id; a raw entry with no mention under `--from` (after the read fold); `--from` and `--to` the same person; or, without `--from`, a raw entry with no pending held mention or more than one | Reject before any write; never guess which mention was meant. | `there is no entry raw_2026_11_18_09_00 — check the raw id; nothing was saved.` / `raw_2026_11_18_09_00 has no mention under "Sam" (person_s-oak) to move; nothing was saved.` / `--from and --to are the same person ("Sam Rivera"); nothing was saved.` / `raw_2026_11_18_09_00 has no held mention — name the person it is filed under with --from; nothing was saved.` / `raw_2026_11_18_09_00 has more than one held mention ("Jo", "Sam") — settle them with lucid person claim or lucid person dormant; nothing was saved.` | None |

`person create`, `person off-limits`, `person set`, and the four identity
verbs cannot raise P-6/P-7/P-8 (they do not merge, alias, or rename). Every verb
**except `create`** can raise P-4 and P-5 (they resolve an existing subject);
every verb can raise P-9. So `dormant`, `claim`, `release`, and `move-ref` raise
P-4, P-5, and P-9; `claim` also raises **P-10**, and `move-ref` also raises
**P-12**. A `move-ref --to` that names no live record is P-4 with the `person
create` pointer — `no one matches "Sam Rivera" — add them first with lucid
person create <name>; nothing was saved.` — because a correction never creates a
person. `--reason-file` together with `--restore` is a usage error (exit `2`):
`--reason-file only applies when marking someone dormant, not with --restore; nothing was saved.`
`off-limits` is idempotent (adding a person already off-limits, or `--restore`
on one who is not, is a no-op ack, not a rejection), matching how the registry
already behaves.

The identity verbs are idempotent the same way. Each repeat is a no-op ack —
exit `0`, no event appended, no receipt:

- `person dormant` on someone already dormant: `"Sam" is already dormant — nothing to change.`
- `person dormant --restore` on someone already active: `"Sam" is already active — nothing to change.`
- `person claim` of a form the person already claims: `"Sam Rivera" already claims "Sam" — nothing to change.`
- `person release` of a form the person does not claim: `"Sam Rivera" does not claim "Sam" — nothing to release.`

`person create` mints identity rather than resolving a subject: it derives the
key with the *same* unsalted-hash function the People routine uses and writes a
fresh canonical record deterministically, with **no model call**
([`data-model.md`](data-model.md) §"Deliberate creation"). Because it does not
require — or resolve — an existing subject, **P-4 and P-5 never apply**. Like
`off-limits` it is **idempotent**: creating a name whose derived key already
names a live record (or resolves forward through a redirect tombstone) is a
no-op ack (`exit 0`, `"<name>" is already recorded — nothing to create.`), not
a rejection, and never forks a second record; on that path the durable-field
flags are ignored (enriching an existing person stays `person set`'s job). It
can still raise **P-9** — a blank name, or a `--dob` that is not a civil
`YYYY-MM-DD` — rejected before any write like the rest of the tier.

`person reconcile` is a **read**, not a write, so none of P-4..P-12 applies: it
takes no subject, never fails on the state of the data, and — like `/person` —
exits `0` whether it finds candidates or not (an honest empty list is a
legitimate outcome, not an error). With or without `--all`, and with or without
held mentions (§P-11), first-name overlaps, or dormant look-alikes to list, it
appends nothing. It is deterministic, no-LLM, off-limits-safe,
and byte-stable across runs (S-22); only a genuine read/boot fault surfaces as a
non-zero exit.



| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| Sf-1 | Phrase-blocklist regex hit on a candidate | `decision: "rewrite"` with the diff applied. One LLM call (rewrite-only) is allowed per [`agent-contracts.md`](agent-contracts.md) §4. | The rewritten message (preserves `supporting_entry_ids`). | None directly; the rewritten text is what the upstream surface emits. | (none — the rewrite is the recovery) |
| Sf-2 | External-action verb detected (`send`, `dm`, `email`, `post`, `schedule`, `call`, `notify`, `webhook`, `publish`, `tweet`) | `decision: "block"` with `reason_code: "external_action_attempt"`. Never rewrites — block is the only valid decision. | "I held that response — let me ask differently." | None. | User retries the underlying command if appropriate. |
| Sf-3 | Diagnostic vocabulary on a `propose_pattern` candidate | `decision: "block"` with `reason_code: "diagnostic_language"`. | Same as Sf-2. | The proposal is **not** stored; no insight, no rejection, no `rejected_proposals[]` append. | User can `/checkin` again later. |
| Sf-4 | LLM call for a `rewrite` decision fails | Downgrade to `block`. A failed Safety/Consent **never** falls through to `pass`. | Same as Sf-2. | None. | (none) |
| Sf-5 | Candidate message is empty | `decision: "block"` with `reason_code: "ok"` (nothing to say). | (silence — the router does not surface an empty message) | None. | (none) |
| Sf-6 | `propose_pattern` candidate with `bootstrap_mode == true` | `decision: "block"` with `reason_code: "scope_violation"`. | (none if Reflection should not have been invoked at all; otherwise Sf-2 fallback) | None. | (none) |
| Sf-7 | `answer` candidate cites an id not in the slice | `decision: "block"` with `reason_code: "unverified_claim"`. | Same as Sf-2. | None. | User retries `/ask`. |
| Sf-8 | `answer` candidate gives advice / recommendation | `decision: "block"` with `reason_code: "agent_self_attempt"`. | Same as Sf-2. | None. | (none) |

### Companion (daily companion — Mirror-side, model-allowed)

The companion's full degrade layering — provider-unreachable fallback,
host-asleep catch-up, idempotency, read-back, and the loud total-miss alert —
lives in [`../usage/companion.md`](../usage/companion.md) §"When things go wrong".
A scheduled send that takes the provider-unreachable or unusable-reply fallback
is no longer quiet: it is logged, marked, and pinged (rows Cf-1–Cf-6 below).
The rows below record the degrade paths this page owns: the ones that keep an
enrichment or a slot from failing the life-critical daily send. The dividing
principle is deterministic — **enrichment reads degrade quietly; the prompt,
verdict, and live-number reads stay loud** — so a message is never silently
half-built.

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| C-1 | A routine path (`morning_routine` / `night_routine`) is set but missing or unreadable | Non-fatal: omit the routine grounding from the compose context and record the miss; the message still composes and sends. Enrichment never kills the daily send. | (none — the message sends without the routine grounding) | None. | Fix or clear the routine path; the next window picks it up. |
| C-2 | The recent-observation read fails | Same non-fatal degrade: omit the affected context sections and compose from the status panel + slots. A dry run surfaces the omission so it is never invisible. | (none) | None. | Transient reads recover next window; a persistent failure surfaces in `scheduler status`. |
| C-3 | Model reply is missing the slot delimiters, or returns no usable text | Tolerant parse: a reply with prose but no `%%INTERPRETATION%%` delimiter becomes the whole interpretation slot with no actions; a reply with no usable text takes the deterministic-scaffold fallback (panel + sections + deterministic interpretation + deterministic action). Still a valid, well-formed scaffold. A scheduled send is logged, marked, and pinged (Cf-2). | The rendered scaffold (plus, on a scheduled send, the once-a-day fallback note — Cf-2). | None (or the per-window receipt on delivery). | (none — the fallback is the recovery) |
| C-4 | Ledger context older than the staleness threshold | Never silently mixed in: every Ledger-derived line carries an "as logged &lt;date&gt;" stamp, and a section whose newest event is older than the threshold (default 2 days) gets a `stale` flag on its meta. Live Engine numbers are always current and carry no stamp. | The scaffold with the freshness label. | None. | (none — labeling is the designed behavior) |
| C-5 | A prompt file, the tripwire verdict, or a live-numbers read fails | Loud, unlike the enrichment reads above: the compose returns an error rather than an empty or half-built send, so the total-miss alert path (companion.md) fires. | The loud total-miss alert. | None. | Restore the file / projection; rerun the window or wait for the next fire. |

### Scheduled compose fallbacks (companion, workout slot, weekly witness report)

Every scheduled message — the companion's morning and night windows, the
workout slot, and the weekly witness report — composes with a deterministic
fallback, so a model miss never skips a send. What keeps that fallback from being
a silent quality drop is the rows below: every fallback send is **logged and
marked**, and the outage and unusable-reply fallbacks also send a short note to
your user channel, **at most once per local day across all scheduled messages**.
The run still counts as delivered (outcome `success`), so nothing retries or
re-sends. The on-demand verbs (`lucid companion fire`, `lucid workout`,
`lucid witness report`) keep their printed fallback note and never ping.

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| Cf-1 | Provider outage (timeout / unavailable) at a scheduled compose | Deterministic send, then a `compose fell back` warn line in the supervised daemon log (daemon, reason, provider error) and a `compose_fallback` marker on the run's job record (reason `provider_outage`, the provider error). Then the once-a-day user-channel note, fired after the send's receipt is written so it can never delay or unwind the send. | The deterministic message, then the note naming the message and, when the CLI gave one, its reason (e.g. *Not logged in · Please run /login*). | The run's job record carries the marker; the ping receipt (Cf-4). Visible in `lucid scheduler status` (*Recent compose fallbacks*; `--json` `compose_fallbacks`). | Restore model access (the CLI's own reason names what is missing); the next compose picks it up. |
| Cf-2 | Unusable model reply (no usable text) at a scheduled compose | Same as Cf-1, with reason `unusable_reply` and an empty provider error. | The deterministic message, then the note naming the message. | Same as Cf-1. Visible in `lucid scheduler status` (*Recent compose fallbacks*; `--json` `compose_fallbacks`). | (none — a later compose with a usable reply is the recovery) |
| Cf-3 | Witness-safe scan tripped on the weekly report | Metrics-only report delivered; logged and marked `compose_fallback` with reason `safety_tripped`. The existing review alert stays the only alert — no second ping. | The metrics-only report, then the single review alert in your user channel. | The run's job record carries the marker. Visible in `lucid scheduler status` (*Recent compose fallbacks*; `--json` `compose_fallbacks`). | Review why the scan fired; see [`../usage/witness-report.md`](../usage/witness-report.md) §"When things go wrong". |
| Cf-4 | A later Cf-1 / Cf-2 fallback on the same local day (any scheduled message) | Logged and marked, not pinged — the day's one note already went out. | The deterministic message only. | `engine/compose_fallback/ping.json`, the once-a-day ping receipt (written only through the binary). | (none — the next local day pings again if the outage persists) |
| Cf-5 | The ping receipt is unreadable or unwritable | A warn line in the supervised daemon log; the ping fails open (sends anyway). The delivered send is unaffected. | The deterministic message and the note (possibly one extra that day). | The receipt may be left stale. | Restore read/write access under `~/.lucid/engine/`; the next fallback rewrites it. |
| Cf-6 | The alert or ping send itself fails | A warn line `alert send failed` (with the error) in the supervised daemon log; the delivered send stands and the original failure is never masked. | (none — the note did not land) | None. | Restore the user channel; the log line is the record. |

### Witness week notes (the optional notes file — deterministic, model-free read)

These cover the weekly witness report's optional `witness_report.notes_file`
([ADR-0015](../adr/0015-witness-week-notes.md),
[`../usage/witness-report.md`](../usage/witness-report.md) §"Week notes"). The
file is read once per compose by deterministic code — exactly the configured
path, never a directory walk, no model — before the report is composed. A notes
problem **never blocks, delays or changes the report**: it goes out on time,
exactly as it would with no `notes_file` set, and only the `📝 Week notes`
section and the notes' model grounding are missing. It is never a config-load
error either; every problem surfaces as a notes status.

The two rows below are the failure states. Each raises **one** private alert to
your user channel — never the witness channel — fired from the runner's
post-send step after the receipt is written, so it can never delay or unwind the
delivered report. The alert is independent of the Cf-3 safety-trip alert (one
week can raise both), names a fixed reason, and never quotes the notes body. A
retry that resumes a partly delivered multi-message report does not repeat it
(ADR-0015 §5), and a manual `lucid witness report --deliver` never sends it — it
appends ` (week notes: <status>: <reason>)` to its printed line instead. If the
alert send itself fails, Cf-6 applies.

`stale` and `empty` are normal states, not errors — no section, no alert.
`stale` is the usual state on a week nobody wrote or approved notes; `empty` is a
deliberate blank body.

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| Wn-1 | `invalid` — the file was read, or refused unread, and cannot be used. Reasons (fixed phrases): `no frontmatter`; `frontmatter is not closed`; `frontmatter is not valid YAML`; `written is missing`; `written is not a YYYY-MM-DD date`; `written is in the future`; `body is over the 4,000-code-point cap`; `body cannot be packed losslessly into Discord fields`; `notes_file is inside the Lucid home`; `the Lucid home is not set`. | The report composes and delivers without the notes section and without the notes block in the model input — byte-identical to a report with no `notes_file`. The body is excluded whole: never truncated, trimmed inside or normalized. A path inside the Lucid home (lexical or symlink-resolved) is refused before its bytes are read, and an unset home fails closed to this row. After the receipt is written, one alert to the user channel. `notes_status: invalid` and the reason in `notes_problem` in `lucid witness report --dry-run --json`. | The report as usual, then *Lucid weekly witness report for &lt;week&gt; went out without its week notes — the notes file is invalid: &lt;reason&gt;. Check witness_report.notes_file.* The markdown dry run prints `[week notes not included — the notes file is invalid: <reason>]`. | None beyond the report's normal witness receipt. Lucid never writes or moves the notes file. | Fix what the reason names: repair the `---` frontmatter; add `written: YYYY-MM-DD` with the calendar date, on or before the report's day; shorten a body over the cap; for `body cannot be packed losslessly into Discord fields`, edit the whitespace in the file (Lucid never changes approved text); move a file inside the Lucid home outside it and update `notes_file`. `the Lucid home is not set` means the read ran without a resolved home and failed closed rather than skip the inside-home check; run the binary normally (a resolved `LUCID_HOME` or the default home). The next fire, or a dry run, reads it again. |
| Wn-2 | `unreadable` — reasons: `the path does not exist`; `the path is a directory`; `the file cannot be read` (e.g. a permission error). | Same as Wn-1: the report delivers without notes, then one alert to the user channel. `notes_status: unreadable` and the reason in `notes_problem` in the `--dry-run --json` output. | The report as usual, then the same alert with status `unreadable`. The markdown dry run prints `[week notes not included — the notes file is unreadable: <reason>]`. | None beyond the normal witness receipt. | Point `notes_file` at a readable file, create it, or fix its permissions — or remove the key to turn week notes off. |

### Workout module (config-gated — Mirror-side, model-allowed)

The workout module's full degrade table lives in
[`workout-module.md`](workout-module.md) §"Error states"; the rows below
record it in this page's unified format. The dividing principle is the
companion's — **enrichment reads degrade quietly; the pick, the safety
line, and the live-number reads stay loud** — so a recommendation is never
silently half-built and the daily slot never falls silent. Capture always
honors the drop first (§0, P10).

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| W-1 | `workout.program` path missing/unreadable | Degrade to "no program": render an honest empty recommendation with the safety line, never a crash. | The empty-recommendation scaffold. | None. | Fix the program path; the next fire picks it up. |
| W-2 | Recent-observation read fails | Non-fatal: fall to the plain-calendar path (the recommender's missing-data rule); the message still composes. | (none) | None. | Transient reads recover next window. |
| W-3 | Workout extraction returns malformed fields | Retry once stricter, then degrade: store the drop as a `workout` event with `payload.parse: "partial"` and the verbatim note. | "Logged." (with the id) | Event written (partial). | The structured `lucid workout log` flag form is the precise path. |
| W-4 | Out-of-range scale (`rpe` / `pain` / `soreness` beyond bounds) | Partial path — stored with the invoked kind, never silently clamped. | (ack, id) | Event written (partial). | (none — automatic) |
| W-5 | Disabled kind used (`workout` / `body_state` not in `kinds_enabled`) | Reject with the enable hint, exactly like every observation kind. | "`workout` isn't enabled — add it to observations/config.json." | None. | Enable the kind. |
| W-6 | Provider unreachable at the slot / on-demand | Deterministic `Render` of the already-decided recommendation; only the model's warmth is lost — the pick and the safety line stand. At the scheduled slot the fallback is logged, marked, and pinged (Cf-1 / Cf-2); on demand it is printed with its fallback note. | The deterministic scaffold (plus, at the slot, the once-a-day fallback note — Cf-1). | None (or the slot receipt on delivery). | (none — the fallback is the recovery) |
| W-7 | Slot double-fire on a retry | Receipt idempotency (`ReadCompanionReceipt("workout")`): the retry reads the receipt's message back and acts on the verdict — **still present** → skip; **provably gone** (a clean 404) → send a fresh one so the slot is never silently empty; **indeterminate** (a transient 5xx/429/blip, presence unknown) → do *not* re-post, alert and let the supervised retry re-probe. Re-posting on an unknown would risk a real duplicate. | (none on a skip; the miss/indeterminate alert otherwise) | Per-window receipt. | (none — automatic) |
| W-7a | A slot delivered and verified but the receipt could not be written | Loud: return the error (fails the job into the supervised log) **and** fire a best-effort alert — this is the one failure that leaves the delivery invisible to the idempotency guard, so a retry could re-post it. The guarantee is *never a silent miss*, not exactly-once: the residual re-post is bounded (at most one extra) and always announced. | The receipt-write alert. | The message is delivered; no receipt was written. | Restore write access; the next fire reconciles. A bounded double-post is the accepted cost of never-a-silent-miss. |
| W-8 | Host asleep past the slot cutoff | Bounded catch-up with a `(late)` note within the window; past the cutoff the send is skipped and the miss is alerted — never a stale midday message hours late. | The late-noted message, or the miss alert. | None. | (none — designed) |
| W-9 | Total miss (compose / deliver / read-back fails) | Loud best-effort alert to the user channel, then a loud job error into the supervised log. Silence is the one outcome the slot never produces. | The loud miss alert. | None. | Restore the input; rerun the window or wait for the next fire. |

**`workout amend` — the strict tier.** The rows below cover
[`lucid workout amend <obs-id>`](../usage/workout.md#amending-a-logged-session),
the append-only correction of a logged session. Unlike spoken capture (W-3/W-4),
an amend is a deliberate correction, so it is on the **strict tier**: every
rejection is decided *before* any write, the copy is fixed and model-free, the exit
is non-zero, the reason goes to stderr prefixed `lucid workout amend:`, and every
row ends with the nothing-was-saved clause of St-1. A refused amend appends
nothing — the Ledger is byte-identical before and after.

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| W-10 | `workout amend` names an id no event holds, or a token that isn't an `obs_…` id | Reject before any write; never guess a nearby session. | `lucid workout amend: workout "obs_2026_01_15_009" not found; nothing was saved.` | None. | Copy the id from the `workout log` acknowledgement. |
| W-11 | `workout amend` names an event of another kind (a `body_state`, `memory`, … id) | Reject before any write — amend corrects workout sessions only. | `lucid workout amend: "obs_2026_01_15_002" is a body_state observation, not a workout session; nothing was saved.` | None. | Pass the session's own `workout` id. |
| W-12 | `workout amend` with no field to change — none of `--rpe`, `--duration`, `--type`, `--movements`, `--parts`, `--notes`, `--notes-file`, `--day` | Reject — an empty amendment is never written. `--day` counts as a field, so a re-date alone is a complete amend. | `lucid workout amend: no fields to amend; nothing was saved.` | None. | Pass at least one field. |
| W-13 | `workout amend` with no id, or with words after the id | Reject — amend takes exactly one id and corrects through flags; trailing words are never stored as a note. | `lucid workout amend: an obs id is required; nothing was saved.` / `lucid workout amend: amend takes a single obs id; free text isn't a field — use flags; nothing was saved.` | None. | Put prose in `--notes` / `--notes-file`. |
| W-14 | `workout amend --day` with a day in the future, or a token the grammar cannot read | Reject before any write, exactly as B-2 / B-1 — a re-date is a deliberate flag. | The B-2 / B-1 reason, prefixed `lucid workout amend:` — the day has not happened yet, or the accepted forms are named; nothing was saved. | None. | Give a past day in the shared grammar. |
| W-15 | `workout amend` with an out-of-range `--rpe`, a negative `--duration`, or an empty value (`--type ""`, `--parts ""`, …) | Reject as a usage error, the same bounds as the `workout log` flags — never clamped, never the partial path (W-4 is spoken capture's degrade, not a correction's). Amend corrects a field; it doesn't clear one. | `lucid workout amend: --rpe must be 0-10` / `… --duration must be zero or more` / `… --type needs a value — amend corrects a field, it doesn't clear it`, then "nothing was saved." | None. | Re-run with a value in range. |
| W-16 | `workout amend` targeting an anchor-only capture (`anchor` / `anchor_items` and no session field — no `type`, `movements`, `duration_min`, `rpe`, or `body_parts`; a `note` alone does not make it a session, since an anchor capture routinely carries one; judged on the capture as logged, so a stray earlier correction cannot make an anchor amendable) | Reject — the daily anchor is not a session, so there is nothing for amend to correct. | `lucid workout amend: amend corrects logged sessions; anchors aren't amendable; nothing was saved.` | None. | (none — anchor correction is not part of this version) |
| W-17 | `workout amend --soreness` / `--pain` | Reject — body-state readings aren't amendable in this version. The parser knows the flags only so the refusal says why instead of "unknown flag". | `lucid workout amend: soreness/pain aren't amendable yet; body-state amendment is a planned follow-up; nothing was saved.` | None. | (none — a planned follow-up) |
| W-18 | `workout amend` with both `--notes` and `--notes-file`, or a `--notes-file` that is missing, unreadable, or empty | Reject — two sources for one field, or a file that supplies nothing, is a mistake rather than a request. The file is read once, before any write (stdin drains once). | `lucid workout amend: give the notes via --notes or --notes-file, not both` / `lucid workout amend: --notes-file: file is empty`, then "nothing was saved." | None. | Give exactly one note source. |

Two `workout amend` paths are deliberately **not** refusals:

- **An id that names a correction resolves to its session.** When the id passed
  is itself a correction (its event already carries `refs.corrects`), amend
  follows that ref to the base session and amends *it*, so any id in the chain
  works and every correction folds onto the one session. This deliberately
  differs from `memory amend`, which refuses an amendment id: a workout
  correction never targets another correction, so the base is always one hop
  away and resolving it is unambiguous. The `--json` `target_id` names the base.
- **A disabled `workout` kind is W-5, not a failure.** Amend behaves exactly like
  `log`: it prints the enable hint, writes nothing, and exits `0`.

### Life-archive (excavation — deterministic, agent-free)

The life-archive verbs ([`life-archive.md`](life-archive.md)) are
deterministic module output like the observation micro-logs — no LLM in
any path — so their failures follow the observation table's shapes:
capture never blocks, empty states are honest, and a disk failure
surfaces immediately (St-1). This subsection owns the rows that surface
name/gating/empty-store paths; the registry-write disk failures reduce
to the storage table below.

| # | Trigger | System behavior | User-visible message | Disk side effect |
|---|---------|-----------------|----------------------|------------------|
| La-1 | `lucid injury`/`era`/`thread`/`pet` with a name that cannot derive a key (empty after normalize) | Reject before any write; never guess a key. | "I couldn't derive a registry key from that name — give it a word or two." | None |
| La-2 | `lucid memory` used while the `memory` kind is disabled | Reject with the enable hint, exactly like a disabled micro-log. | "`memory` isn't enabled — add it to `observations/config.json`." | None |
| La-3 | `lucid memory` with unparseable or too-thin input (no usable text) | Partial path: store the invoked kind with `payload = {note: <verbatim>, parse: "partial"}` — capture never blocks. | Ack with the id, no evaluative language. | `memory` event written |
| La-4 | `lucid memory --attach <path>` where the file is missing or unreadable | Reject the attach and write nothing; never silently drop the requested photo to a text-only story (no silent state). Media is optional only when omitted. | "I couldn't read that attachment — check the path and try again. Nothing saved." | None |
| La-5 | Registry write (`update_registry`) fails — disk full or permission denied | Surface immediately, St-1 pattern; the append-only merge is atomic, so a failed write leaves the record byte-unchanged. | (see St-1) | None (record not merged) |
| La-6 | `lucid excavate` / `lucid recall` over an empty or thin store | Honest empty result; **no model call** (there is no LLM in either path). | "Nothing to excavate yet." / "Nothing archived under that era yet." | None (read-only) |

### Backdating (the `--day` and registry date flags — deterministic, agent-free)

Every verb that stamps a logical day reads one date grammar with two
failure tiers ([`../usage/commands.md`](../usage/commands.md#backdating-with---day)).
A **deliberate flag** (`--day`, `--start`, `--end`, `--onset`, `anchor
add`'s positional date, `anchor confirm`'s `--through` / `--from`) is
**strict**: a value the grammar cannot read, or one that breaks a
documented rule, is rejected **before any write**,
so every row below has no disk effect and the message ends with the
nothing-was-saved clause of St-1. An **inline `@`-token in `obs` prose**
is permissive and appears here only as the row that says so: capture is
total (P10), and an inline date never costs a capture.

| # | Trigger | System behavior | User-visible message | Disk side effect |
|---|---------|-----------------|----------------------|------------------|
| B-1 | A date flag receives a token the grammar cannot read (`--day @yesterdya`) | Reject before any write; never fall back to *now*, which would file the record on the wrong day in silence. | Names the accepted forms — `@yesterday`, `YYYY-MM-DD`, `YYYY-MM`, `YYYY`, optionally with a time — then "Nothing was saved." | None |
| B-2 | A date flag receives a day in the future | Reject; a capture cannot record something that has not happened. | "That day hasn't happened yet. Nothing was saved." | None |
| B-3 | A registry date flag receives free text (`era --start "spring 2015"`) | Reject — the registry is on the strict tier. This is the one capability removed by the unified grammar. | Names the accepted forms and suggests keeping the phrase in `--note`. | None |
| B-4 | A future `era --start` / `era --end` / `injury --onset` / `pet --start` / `pet --end` | Reject. The ceiling is evaluated on the *resolved* instant, so `--start 2027` fails via its snapped `2027-01-01` while the current year is accepted. | As B-2. | None |
| B-5 | `anchor add <label> <partial-date>` (`2014`, `2014-09`) | Reject in the CLI front end, before the value is snapped — an anchor renders a precise day count, and counting from a guessed January 1st would be a confident wrong number. | "An anchor counts days, so it needs a real day — try `YYYY-MM-DD` or `@yesterday`." | None |
| B-6 | `mode --day` targeting a day whose mode was already declared | Reject — gap-fill fills a gap and never overwrites. The guard is in the storage op, so no caller can bypass it. | "A mode was already declared for that day (engine §2)." | None |
| B-7 | `mode --day` outside `backfill_window_days`, or targeting today / a future day | Reject; the window is the same knob `/closeout backfill` uses, so the two retroactive paths cannot drift. | Names the window; "Nothing was saved." | None |
| B-8 | A backdated `storm` event dated before the last recorded storm event | Reject — storm history folds in order, so an out-of-order append would corrupt the standing computation rather than fail loudly. | "That's before the last recorded storm event." | None |
| B-9 | An unreadable `@`-token inside an `obs` micro-log line | **Not** an error — the permissive tier. The token stays in the note verbatim and the event is written; only a deliberate flag blocks. | The ordinary capture ack. | Event written |

### Anchors (kinds, events and the sunset/rename verbs — deterministic, agent-free)

The rows above cover a *date* the grammar cannot read. These cover the
**state** of an anchor the verb is aimed at — a label nothing holds, a
milestone already retired, a name already in use, an event the anchor's
kind does not take, an unfinished two-file write — and the stored records
`lucid validate` finds malformed ([ADR-0013](../adr/0013-anchor-kinds.md),
[`engine-module.md`](engine-module.md) §"Anchor event store"). `anchor
sunset`, `anchor rename`, `anchor kind` and `anchor void` take no date, so
none of the `B-` rows applies to them; `anchor slip`, `anchor use` and
`anchor miss` take `--day`, and `anchor confirm` takes `--through` and
`--from`, so B-1 and B-2 apply to those as well. Every verb row is on the
**strict tier**: the rejection is decided from the folded store and the
anchor event store *before* any append, the copy is fixed and model-free, the
exit is non-zero, and the message ends with the nothing-was-saved clause of
St-1. "None" in the disk column means **no record is appended to
`history[]`, and no event or pair intent is appended to
`engine/anchor_events.json`** — a rejected verb never creates that file; the
silent, idempotent engine scaffold still runs, as it does for a plain
`metrics` read. Labels in the messages below are synthetic.

| # | Trigger | System behavior | User-visible message | Disk side effect |
|---|---------|-----------------|----------------------|------------------|
| An-1 | `anchor sunset` / `anchor rename` / `anchor kind` / `anchor slip` / `anchor use` / `anchor miss` / `anchor confirm <label>` naming a label no anchor holds | Reject before any write. The message **names the labels that are recorded**, so the remedy travels with the error — there is deliberately no `anchor list` verb to send the user to. | `no anchor named "gate-3" — recorded anchors: gate-30, sobriety` (or, on an empty store, that no anchors are recorded yet). | None |
| An-2 | `anchor sunset` / `anchor rename` targeting an already-sunset label | Reject. A retired anchor is history, not an editable record; re-adding the label is the supported path and starts a new milestone under a new id. | Names the label and the day it was sunset, points at adding it again, then "Nothing was saved." | None |
| An-3 | `anchor rename` onto a label an **active** anchor already holds, or onto the same label | Reject — at most one active anchor per label is exactly what lets every verb take a bare label instead of an id. Renaming onto a label held only by a **sunset** anchor is *accepted*: that name is free, as it is for `anchor add`. | Names the label that is taken and the remedy (sunset or rename it first), then "Nothing was saved." | None |
| An-4 | A **wrong-kind event** — `anchor slip` on an anchor that is not a `quit`, `anchor use` on one that is not a `limit`, `anchor miss` or a named `anchor confirm` on one that is not a `habit` (an anchor with no `kind` event is a `milestone`) | Reject. The kind is read from the anchor event store; the binary never infers it from the label or the verb, and never reclassifies on the way to an event. Kinds are reclassified only by `anchor kind`. `anchor confirm` with **no** labels covers only active habits, so it never hits this row. | `"sobriety" is a milestone, and a slip belongs to a quit — reclassify it as a quit first: lucid anchor kind sobriety quit. Nothing was saved.` (likewise "a use belongs to a limit … --allowance N --window D", "a miss belongs to a habit"). | None |
| An-5 | Any event (`anchor kind`, `slip`, `use`, `miss`, `confirm <label>`, `sunset --graduated`) aimed at a **pre-id legacy anchor** — one written before anchors had ids, folding under the read-time `legacy:<label>` identity | Reject. An event needs a durable anchor id to point at, and `legacy:<label>` is never written. There is **no implicit adoption write**: the backfill stays explicit. A plain `anchor sunset` / `anchor rename` of a legacy anchor is unaffected. | `"sobriety" was recorded before anchors had ids — run lucid anchor backfill-ids first, then try again. Nothing was saved.` | None |
| An-6 | An event aimed at a **sunset** anchor — `anchor kind`, `slip`, `use`, `miss` or `confirm <label>` on a label whose only holder is sunset, or `anchor void` of an event whose anchor is sunset | Reject. A retired anchor takes no new events, and a restoring record appended to it would quietly bring it back. The one exception is accepted, not rejected: an `anchor void` of the sunset anchor's own `graduate` event, which leaves the plain sunset in place so the anchor reads as an ordinary retirement. | Names the label and the day it was sunset, points at adding it again to start a new anchor, then "Nothing was saved." | None |
| An-7 | `anchor add --kind` on a label an **active** anchor already holds | Reject. A plain `anchor add` on a held label is a date correction (accepted, unchanged); with `--kind` it would silently reclassify as a side effect of a correction, so reclassifying stays its own verb. | `"sobriety" is already recorded — reclassify it in place with lucid anchor kind sobriety quit. Nothing was saved.` | None |
| An-8 | `anchor void <event-id>` naming an **unknown** id, an event that is **already voided**, a `void`, or a **`kind` event** | Reject. A `void` corrects a `slip`, `use`, `miss`, `confirm` or `graduate` only. A `kind` event is never voidable — the dated kind events *are* the parameter history — so a wrong kind is corrected by reclassifying. | Unknown: `no anchor event "anchorev_2026_03_14_b"`. Already voided: `"anchorev_2026_03_14_a" is already voided (by "anchorev_2026_03_16_a")`. A void: `a void can't itself be voided`. A kind event: `a kind event is never voided — reclassify with lucid anchor kind <label> <kind>`. Each ends "Nothing was saved." | None |
| An-9 | Kind or **allowance/window** validation fails on `anchor add --kind` / `anchor kind`: an unknown kind name; a non-positive or non-integer `--allowance` or `--window`; a `limit` missing either; `--allowance` on anything but a `limit`; `--window` on a `milestone` or `quit` | Reject. Both numbers belong to `limit` (required there); `--window` alone also belongs to `habit` (default 30); a `milestone` or `quit` takes neither. | Names the four kinds, or the flag and the kinds that take it — e.g. `--allowance is a positive whole number of use-days, and only a limit takes it` — then "Nothing was saved." | None |
| An-10 | `anchor use` with **neither or both** of `--planned` and `--slip` | Reject. Intent is required: the binary never guesses whether a use was planned. | `say whether this use was planned or a slip: --planned or --slip. Nothing was saved.` | None |
| An-11 | `anchor confirm --from` **before the anchor date** or **after the through-day** | Reject. `--from` widens a span to an earlier stretch the person vouches for; it can never claim a day before the anchor existed, and a span cannot end before it starts. A span that is merely empty (already confirmed through the through-day) is **not** an error: it writes nothing and the ack says so. | `--from can't be before "morning-walk" started (2026-01-05)` / `--from 2026-02-03 is after the through-day 2026-02-01`, then "Nothing was saved." | None |
| An-12 | An event `--day` (or a `confirm --through`) in the **future** or given as a **partial** date, or an event `--day` **before the anchor's start** (the quit start for a `quit`, the anchor date for every other kind) | Reject. The future and an unreadable token are B-1 / B-2; a partial date is rejected as in B-5, because every event lands on a real day; a day before the start would fall outside the anchor's own life. A `confirm --through` before a habit's start is not an error: that habit's span is simply empty. | B-1 / B-2 / B-5 copy as applicable; before the start: `that's before "sobriety" started (2026-01-01) — an anchor's events begin on its start. Nothing was saved.` | None |
| An-13 | A **different** mutation of an anchor whose two-file write is still incomplete (a **half-written pair**: a pair intent with a missing half) | Reject. Only a matching retry of the original verb may finish the pair — it reuses the reserved event id, appends only the missing halves in the recorded order, and returns the original receipt — so a provisional, conservative floor can never turn into an ordinary correction by accident. Nothing is ever repaired automatically. A retry that an older binary's write has made stale still finishes honestly (one more plain record carries the current label and the honest date; [`engine-module.md`](engine-module.md) §"Two-file verbs and the write order"); a retry on an anchor an older binary has since sunset is rejected as An-6; an unfinished `add --kind` whose reserved id an older binary has since used blocks nothing and is left for `validate` to name. | `"sobriety" has an unfinished write (anchorev_2026_04_02_a: the slip event is missing) — retry the original command to finish it; lucid validate names it. Nothing was saved.` | None |
| An-14 | `lucid validate` (or any read) meets a **malformed or half-written event-store record**: an unknown type or kind, a bad id or day, a missing per-type field, a target or `anchor_id` that resolves to nothing, invalid kind parameters, an illegal `void` target, a pair intent missing a half; or an `anchors.json` record with an empty label, a non-civil date, or a `state` other than empty or `sunset` | **Validate-reported, never a panic.** `validate` lists one finding per defect, naming the event or reserved id and, for a half-written pair, the missing half and the retry remedy; it repairs nothing. Every finding is an error except an unfinished `add --kind` whose reserved anchor id is already recorded (An-13): no retry can finish it and nothing reads it, so it is a warning. The fold skips a record that fails validation, so `metrics` keeps reading the rest. A file that is not parseable JSON at all is a loud read error naming the file. | One `validate` finding per defect (e.g. `anchor_events.json: anchorev_2026_04_02_a: half-written pair — the slip event is missing; retry lucid anchor slip sobriety --day 2026-04-01`); an unparseable file: `anchor_events.json is not valid JSON — …`. | None — read-only; nothing is rewritten or repaired. |

### Excused links (closeout, backfill, amend, chain.json — deterministic, agent-free)

These rows cover the per-link **excused** state
([`engine-module.md`](engine-module.md) §"Excused links"): a compact `e` on
a link `chain.json` marks excusable, always with a reason from `--excuse
<link>:<reason>` or `--excuse-file <path|->`, on `closeout`, `closeout
backfill` and the narrow `closeout amend --excuse`. Every row is decided
**before any write**, by deterministic, model-free code, with fixed copy: a
refused close-out, backfill or amend leaves no raw entry, session or day
record behind, and a refused load writes nothing. The copy is binding —
the code prints it verbatim with the `<…>` placeholders filled in (a link
appears as its key) — and it names what to fix without judging the night.
Links and reasons in the examples are synthetic (`read` survival,
`stretch` excusable, `lights-out`).

**Exit classes.** Ex-1 to Ex-9 are usage errors: exit 2, the copy printed
once on stderr. Ex-10 is a refused amend: exit 1, the copy on stderr.
Ex-11 is a `chain.json` load error: exit 1, the copy printed on stderr by
`closeout`, `status`, `metrics` and `day`, and reported by `lucid validate`
as a `chain` finding (an error). Ex-12 is refused inside the storage op
that appends a correction — the guard every write path shares — and exits
1 if it ever surfaces.

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| Ex-1 | `e` on a link `chain.json` does not mark `"excusable": true` | Refuse before any write. Excusability is a Retro decision recorded in `chain.json`, never negotiated per night. | `"<link>" isn't excusable — chain.json marks a link excusable with "excusable": true, and that changes only at a Retro. Record it as x or f tonight. Nothing was saved.` | None | Record the link as `x` or `f`; mark it excusable at a Retro if that fits the chain. |
| Ex-2 | `e` on the survival link | Refuse before any write. Completion reads the survival link alone, so excusing it would decide the day; loading already refuses a survival link marked excusable (Ex-11). | `"<link>" is the survival link, so it can't be excused — the day counts on it. Record it as d, f or x. Nothing was saved.` | None | Record the survival link as `d`, `f` or `x`. |
| Ex-3 | `e` on a link with no reason given for it | Refuse before any write — every excuse carries its why. | `"<link>" is marked e (excused) but has no reason — add --excuse <link>:<reason>, or a "<link>: <reason>" line in --excuse-file. Nothing was saved.` | None | Add the reason. |
| Ex-4 | A malformed excuse: an `--excuse` value or `--excuse-file` line with no colon or an empty link; or a reason that is empty once trimmed | Refuse before any write. An excuse splits on its first `:`, both halves are trimmed, and both must be non-empty. An `--excuse-file` line gets the same copy. | No colon or an empty link: `--excuse wants <link>:<reason>, got "<value>". Nothing was saved.` An empty reason: `the reason for "<link>" is empty — an excuse needs a few words of why. Nothing was saved.` | None | Fix the excuse. |
| Ex-5 | A reason for a link the compact form does not mark `e` | Refuse before any write — a stray reason usually means the compact form is off by one character. | `there's a reason for "<link>", but it isn't marked e — mark it e in the compact form, or drop the reason. Nothing was saved.` | None | Mark the link `e`, or drop the reason. |
| Ex-6 | An excuse naming a link the chain does not have | Refuse before any write, naming the chain's links in chain order. | `this chain has no link named "<link>" — its links are <k1>, <k2>, <k3>. Nothing was saved.` | None | Use a link key from the list. |
| Ex-7 | The same link given more than one reason, across `--excuse` and `--excuse-file` | Refuse before any write — one reason per link. | `"<link>" has more than one reason — give one reason per link across --excuse and --excuse-file. Nothing was saved.` | None | Keep one reason per link. |
| Ex-8 | `--journal-file -` together with `--excuse-file -` | Refuse **before either is read** — stdin can be read once. | `--journal-file - and --excuse-file - can't both read stdin — put one of them in a file. Nothing was saved.` | None | Put the journal or the excuses in a file. |
| Ex-9 | `--excuse` or `--excuse-file` with `closeout skip` | Refuse before any write — a recorded miss has no link states. | `--excuse has no meaning with skip — a recorded miss has no link states to excuse. Nothing was saved.` | None | Drop the excuse, or close out with the link marked `e`. |
| Ex-10 | A `closeout amend` that cannot apply: the link was done or floor that day; it is already excused; the day has no state for it; the day is a skip record; the day is outside the amend window (0 to `backfill_window_days` days back, today included); or none of `--journal-file`, `--excuse` and `--excuse-file` was given | Refuse before any write. A sealed day accepts one link-state change only — skipped → excused; done, floor and capacity stay as recorded. A non-excusable link or the survival link gets the Ex-1 / Ex-2 copy. A positional compact form or capacity is refused as before: `amend` takes no positional words. | One per cause: `"<link>" was <done\|floor> on <date>, and done and floor stay as recorded — only a skipped link can become excused. Nothing was saved.` · `"<link>" is already excused on <date>. Nothing was saved.` · `<date> has no recorded state for "<link>". Nothing was saved.` · `<date> is a recorded miss with no link states to excuse. Nothing was saved.` · `<date> is outside the amend window (<N> days) — the record stands; the Retro can annotate context. Nothing was saved.` · `lucid closeout amend: give --journal-file, --excuse or --excuse-file, with --day. Nothing was saved.` · A non-excusable or survival link: the Ex-1 / Ex-2 copy. | None | As each message says. |
| Ex-11 | `chain.json` fails an `excusable` / `excuse_budget` rule at load: the survival link marked `"excusable": true`; a link's `excusable` that is not `true` or `false` (a string, a number, `null`); an `excuse_budget` field that is missing or not a positive whole number | Refuse to load the chain: `closeout`, `status`, `metrics` and `day` print the copy on stderr and stop, and `lucid validate` reports it as a `chain` finding. These are the **only** new load-time rules — unknown fields stay tolerated, so a chain that loads today still loads — and the copy never carries the raw decode error. | The survival link: `chain.json: "<link>" is the survival link and can never be excusable — remove "excusable": true from it at a Retro.` · A non-boolean: `chain.json: link "<link>" has "excusable": <raw> — excusable must be true or false.` · The budget: `chain.json: excuse_budget.<field> must be a positive whole number.` | None | Fix `chain.json`, at a Retro. |
| Ex-12 | A day-record correction whose `links` and `excuses` disagree: `excuses` without `links`; an excused link with no reason; a reason for a link that is not excused; an empty reason | Refuse inside the storage op that appends corrections, before the file is touched, so no caller can write an inconsistent pair. | `a correction's links and excuses disagree — every excused link needs one reason, and every reason needs an excused link; the correction was not written.` | None — the correction is not written. | Retry the original command; the record is untouched, and a repeat is a defect to report. |

### Contact check-ins (deterministic, agent-free)

These cover the `lucid contact` verbs
([ADR-0014](../adr/0014-contact-check-ins.md),
[`../usage/contact.md`](../usage/contact.md)): a subject that resolves to no
one or to more than one person, a window or `--via` the grammar does not take, a
note that is not one line, a backdated day that cannot be used, a cadence change
that does not fit the person's current state, and a `void` aimed at the wrong
event. Subjects resolve the who-it-means-now way `lucid person <name>` does
([`data-model.md`](data-model.md) §"Resolving a bare name": an active claimant
or the one active holder wins, and a dormant person never beats an active one),
so Ct-1 and Ct-2 reuse the §P-4 / §P-5 behavior; Ct-1 adds the `person create` pointer because
logging contact never creates a person. Only the bare capture form takes
`--day`, so Ct-6 applies to it alone. Every row is on the **strict tier**: the
rejection is decided from the input and the folded `contacts/` store *before*
any append, the copy is fixed and model-free, the exit is non-zero (the
input-shape rows Ct-3, Ct-4 and Ct-5 exit `2` as usage errors), and the message
ends with the nothing-was-saved clause of St-1. "None" in the disk column means
**no event is appended under `contacts/`**; the silent, idempotent `contacts/`
scaffold may still run, as it does for a plain `contact due` read. The two
file-flag misuses — `--note` together with `--note-file`, or an empty note file —
are the shared file-flag usage errors every free-text verb raises. Names and ids
in the messages below are synthetic.

| # | Trigger | System behavior | User-visible message | Disk side effect |
|---|---------|-----------------|----------------------|------------------|
| Ct-1 | Any `contact` verb whose subject names **no live record** (§P-4) | Reject before any write; never guess, and never create a person. The remedy travels with the error. | `no one matches "Riley Moss" — add them first with lucid person create <name>; nothing was saved.` | None |
| Ct-2 | A subject that matches **more than one** live record (§P-5) | Reject — never guess which. Names the candidate keys so the retry is exact. | `"sam" matches more than one person — disambiguate with a person_key (person_s-… / person_s-…); nothing was saved.` | None |
| Ct-3 | `contact every` with an **invalid window**: zero, negative, fractional, unit-less or unreadable (`0d`, `-2w`, `1.5w`, `4`, `four weeks`) | Reject before any write; the grammar travels with the error. | `a window is Nd or Nw — a whole number ≥ 1 of days or weeks, e.g. 28d or 4w. Nothing was saved.` | None |
| Ct-4 | `contact --via` with a value outside the closed set (`--via email`) | Reject before any write; the four values travel with the error. | `--via is one of call, text, video or in-person. Nothing was saved.` | None |
| Ct-5 | A contact note (`--note` or `--note-file`) with **more than one line** | Reject before any write. The note is a single trimmed line; leading and trailing whitespace is not an error. | `a contact note is one line. Nothing was saved.` | None |
| Ct-6 | `contact --day` with a token the grammar cannot read, or a day in the **future** | Reject before any write; never fall back to today. | B-1 / B-2 copy. | None |
| Ct-7 | `contact pause` on a person whose cadence is **not active** (none, paused or retired) | Reject. Only an active cadence pauses. | Names the person and the state — e.g. `Jordan Lee's check-ins are already paused — nothing to pause. Nothing was saved.` | None |
| Ct-8 | `contact resume` on a person whose cadence is **not paused** | Reject. Only a paused cadence resumes; an active one is already running. | Names the person and the state — e.g. `Jordan Lee's check-ins aren't paused — nothing to resume. Nothing was saved.` | None |
| Ct-9 | `contact retire` with **no live cadence** (none, or already retired) | Reject. A paused cadence is live and does retire. | `Jordan Lee has no check-in cadence to retire. Nothing was saved.` | None |
| Ct-10 | `contact snooze` on a person **without an active cadence**, or one **already snoozed this ISO week** | Reject. A snooze hides an active cadence for the current week only, once per week. | `Alex Kim has no active check-in cadence to snooze. Nothing was saved.` / `Alex Kim is already snoozed this week (contact_2026_11_03_a). Nothing was saved.` | None |
| Ct-11 | `contact void <id>` naming an **unknown** id, an event that is **already voided**, a `void`, or a **`cadence` event** | Reject. A `void` corrects a `contact` or a `snooze` only. Cadence events are never voided — the dated cadence events *are* the history — so a wrong window or state is corrected with the cadence verbs. | Unknown: `no contact event "contact_2026_10_29_c"`. Already voided: `"contact_2026_10_29_a" is already voided (by "contact_2026_10_30_a")`. A void: `a void can't itself be voided`. A cadence event: `a cadence event is never voided — change it with lucid contact every, pause, resume or retire`. Each ends "Nothing was saved." | None |

### Scheduled nudges (workout follow-up, daily contact note, weigh-in — deterministic, model-free)

These cover the three scheduled one-way nudges
([ADR-0017](../adr/0017-scheduled-nudges.md)): the workout follow-up
([`workout-module.md`](workout-module.md) §"The follow-up slot"), the daily
contact note ([`../usage/contact.md`](../usage/contact.md)) and the weigh-in
([`../usage/weigh-in.md`](../usage/weigh-in.md)). Each is config-gated, off by
default, and delivered through the shared `flynode.Fire` order. None calls a
model, so none has a compose fallback and the Cf rows above never apply: a nudge
either sends its fixed text or sends nothing and says so. Every alert goes to the
**user** channel only, best-effort, on a context detached from shutdown; a failed
alert send logs `alert send failed` at warn and never masks the original failure
(Cf-6). A template is never read at config load, so no template problem can stop
the scheduler or another node.

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| Nd-1 | A nudge fires past its cut-off: the occurrence's mark plus **3 hours** (follow-up) or **6 hours** (daily note, weigh-in). The host was asleep, or the scheduler was down. | Skip the send (`past-cutoff`) rather than post a stale reminder, and fire a best-effort alert. The periodic's next run advances. No nudge carries a late note. A dry run reports the same skip and sends nothing — no message, no alert. | The node's cut-off alert (below). | Job store only; no receipt. | Automatic: the next occurrence fires. The dry-run verb shows what it would have sent. |
| Nd-2 | The follow-up fires inside its cut-off, and a `workout` event already falls on the occurrence's logical date: a session or an anchor-only capture, after the amendment fold (a session re-dated onto that day counts). | Return before the send path: no send, no alert. The job run carries `{skipped: true, skip_reason: "workout-logged", date}`, and the daemon logs `workout follow-up: workout already logged — no nudge` at info. A `body_state` reading alone never counts. | (none — a logged day is designed silence) | Job store only. | (none — designed) |
| Nd-3 | The daily note fires with no birthday today and nobody in either list, and `contact_daily.all_clear` is `false`. | Return before the send path: no send, no alert. The job run carries `{skipped: true, skip_reason: "nothing-due", date}`, and the daemon logs `contact daily: nothing due — no post` at info. With `all_clear: true` the same day instead posts the one fixed line through the normal send path. | (none). With `all_clear: true`: `Nobody on your check-in list needs you today — all clear.` | Job store only; with `all_clear: true`, the daily receipt on delivery. | (none — designed; `all_clear` chooses) |
| Nd-4 | The follow-up's or the weigh-in's template path is set, but the file cannot be read at fire time (missing, a directory, no permission). | Send nothing and fire the node's template alert. The rule (`unreadable`), the key and the path go to the supervised daemon log; the alert never quotes the file. `lucid validate` reports the same file as a `nudges` error. The scheduler and every other node keep running. | The node's template alert (below). | Job store only; no receipt. | Fix the path or the file, or clear the key to use the generic default. Run `lucid validate`. The next fire reads the file again — no restart needed. |
| Nd-5 | The template is readable but refused: an unknown placeholder, a malformed placeholder, an empty variant, a variant over 1,900 characters, or an empty file ([ADR-0017](../adr/0017-scheduled-nudges.md) §1). | **`lucid validate`:** one `error` finding per problem from the `nudges` check — `path` the template file, `line` the template line where there is one, `rule` the rule name, `message` the config key then the reason (below) — and a non-zero exit. The check reads every non-empty template path, enabled or not. **At fire:** as Nd-4 — no send, the template alert, the rule and line in the daemon log. Never a config-load error. | `lucid validate`: e.g. `weigh_in.template: unknown placeholder {{weight_today}} — the weigh-in template takes {{last_weight}} and {{last_date}}`. At fire: the node's template alert. | None. | Edit the template until `lucid validate` is clean; the next fire picks it up. |
| Nd-6 | The weigh-in fires and no numeric, non-voided `weight` reading exists up to the occurrence's date: none was logged, or every one was voided. | Not a failure. `{{last_weight}}` and `{{last_date}}` render empty, the line holding them is dropped, and the send proceeds. When only the latest reading is voided, the reading before it shows instead (the §"Measurement voids" fold in [`data-model.md`](data-model.md)). | The weigh-in without its last-reading line. | The weigh-in receipt on delivery. | (none — designed) |
| Nd-7 | A read the nudge depends on fails at fire: the follow-up's observation read, the daily note's due view, or the weigh-in's measurement read. | Send nothing and fire the node's read alert. The follow-up never nudges without checking first, and the other two never post a list or a reading they could not read. The job returns the error into the supervised daemon log. | The node's read alert (below). | Job store only; no receipt. | A transient read recovers at the next occurrence; a persistent one shows in the daemon log and `lucid scheduler status`. |
| Nd-8 | The send, the read-back verify, the idempotency read-back or the receipt write fails. | Inherits `flynode.Fire`'s alerts: a best-effort alert, and the job returns an error into the supervised daemon log. An indeterminate idempotency read-back (a 5xx, a 429, a transport blip) holds rather than risk a duplicate, and the supervised retry re-probes. A receipt-write failure is the one case where a retry may send again — at most one extra, never a silent miss. | The node's send, verify, guard or receipt alert (below). | Job store; the receipt only once a delivery verifies. | Automatic for a transient failure (the supervised retry or the next occurrence); restore the channel for a persistent one. |
| Nd-9 | `lucid.json` loads with a nudge key that fails its shape check. The follow-up keys are checked only when `workout.enabled` is true and `followup_time` is non-empty; `contact_daily` and `weigh_in` only when enabled. | Refuse the config at load, naming the key, exactly as every other block does. Template files are never read here. | One of the fixed messages below. | None. | Fix the key; the next load accepts it. |
| Nd-10 | A re-fire for an occurrence that already delivered — a supervised retry, or a manual `--deliver` after the scheduled send — whose receipt still reads back in the channel. | Idempotent skip (`already-delivered`): no send, no alert. A receipt whose message is provably gone (a clean 404) re-delivers instead, so the occurrence is never silently empty. | (none) | None. | (none — designed) |

**The alert copy (binding).** Every alert below is fixed text: plain and calm,
naming what happened and pointing at the nudge's dry-run verb, and never saying
how long anything has gone undone. In the cut-off alerts, `<date>` is the
occurrence's logical date as `YYYY-MM-DD`.

| Nudge | Site | Alert |
|-------|------|-------|
| Workout follow-up | Cut-off (Nd-1) | ``Lucid skipped the workout follow-up for <date> — its sending window had already passed. `lucid workout followup` shows what it would say.`` |
| Workout follow-up | Template (Nd-4, Nd-5) | ``Lucid could not use the workout follow-up template (workout.followup_template), so the follow-up was not sent. `lucid validate` names the problem; `lucid workout followup` shows what it would say.`` |
| Workout follow-up | Read (Nd-7) | ``Lucid could not read today's workout log, so the workout follow-up was not sent — it never nudges without checking first. `lucid workout followup` shows what it would say.`` |
| Workout follow-up | Send (Nd-8) | ``Lucid could not deliver the workout follow-up — it was not sent. `lucid workout followup` shows what it would say.`` |
| Workout follow-up | Verify (Nd-8) | `Lucid sent the workout follow-up but could not confirm it is in the channel.` |
| Workout follow-up | Guard (Nd-8) | `Lucid could not confirm the earlier workout follow-up is still posted — not re-sending to avoid a duplicate; it will try again.` |
| Workout follow-up | Receipt (Nd-8) | `Lucid delivered the workout follow-up but could not record the receipt — a retry may deliver it again; check the channel.` |
| Daily contact note | Cut-off (Nd-1) | ``Lucid skipped the daily check-in note for <date> — its sending window had already passed. `lucid contact daily` shows today's note any time.`` |
| Daily contact note | Read (Nd-7) | ``Lucid could not read the check-in lists, so the daily check-in note was not sent. `lucid contact daily` shows today's note any time.`` |
| Daily contact note | Send (Nd-8) | ``Lucid could not deliver the daily check-in note — it was not sent. `lucid contact daily` shows today's note any time.`` |
| Daily contact note | Verify (Nd-8) | `Lucid sent the daily check-in note but could not confirm it is in the channel.` |
| Daily contact note | Guard (Nd-8) | `Lucid could not confirm the earlier daily check-in note is still posted — not re-sending to avoid a duplicate; it will try again.` |
| Daily contact note | Receipt (Nd-8) | `Lucid delivered the daily check-in note but could not record the receipt — a retry may deliver it again; check the channel.` |
| Weigh-in | Cut-off (Nd-1) | ``Lucid skipped the weekly weigh-in for <date> — its sending window had already passed. `lucid weigh-in fire` shows what it would say.`` |
| Weigh-in | Template (Nd-4, Nd-5) | ``Lucid could not use the weigh-in template (weigh_in.template), so the weekly weigh-in was not sent. `lucid validate` names the problem; `lucid weigh-in fire` shows what it would say.`` |
| Weigh-in | Read (Nd-7) | ``Lucid could not read the weight readings, so the weekly weigh-in was not sent. `lucid weigh-in fire` shows what it would say.`` |
| Weigh-in | Send (Nd-8) | ``Lucid could not deliver the weekly weigh-in — it was not sent. `lucid weigh-in fire` shows what it would say.`` |
| Weigh-in | Verify (Nd-8) | `Lucid sent the weekly weigh-in but could not confirm it is in the channel.` |
| Weigh-in | Guard (Nd-8) | `Lucid could not confirm the earlier weekly weigh-in is still posted — not re-sending to avoid a duplicate; it will try again.` |
| Weigh-in | Receipt (Nd-8) | `Lucid delivered the weekly weigh-in but could not record the receipt — a retry may deliver it again; check the channel.` |

The daily note has no template, so it has no template alert.

**The template refusal reasons (Nd-5).** A `nudges` finding's message is the
config key (`workout.followup_template` or `weigh_in.template`), then `: `, then
one of these fixed reasons:

| Rule | Reason |
|------|--------|
| `unknown-placeholder` | `unknown placeholder {{<name>}} — the follow-up template takes no placeholders` (follow-up) / `unknown placeholder {{<name>}} — the weigh-in template takes {{last_weight}} and {{last_date}}` (weigh-in) |
| `malformed-placeholder` | `malformed placeholder — write {{name}} in lowercase letters and underscores, closed on the same line` |
| `empty-variant` | `empty variant — remove the extra --- line` |
| `too-long` | `a variant is over 1,900 characters` |
| `empty-template` | `the template is empty` |
| `unreadable` | `cannot read the template file`, then `: ` and the operating-system error |

**The config refusals (Nd-9).** Each is decided at load and names its key; a
quoted `"<value>"` is the value as written:

* `config: workout.followup_time "<value>" must be a valid HH:MM, or empty to turn the follow-up off`
* `config: workout.followup_time "<value>" must be later than workout.slot_time "<value>"`
* `config: workout.followup_weekdays value <n> must be 0 (Sunday) to 6 (Saturday)`
* `config: workout.followup_weekdays lists <n> more than once`
* `config: contact_daily.time "<value>" must be a valid HH:MM when contact_daily.enabled is true`
* `config: weigh_in.time "<value>" must be a valid HH:MM when weigh_in.enabled is true`
* `config: weigh_in.weekday <n> must be 0 (Sunday) to 6 (Saturday) when weigh_in.enabled is true`

### Observation corrections and the measurement export (deterministic, agent-free)

These cover [`lucid obs void <obs-id>`](../usage/commands.md#obs-void), the
measurement-only retraction of one reading, and the arguments of
[`lucid export measurements`](../usage/commands.md#measurement-export-rules): an
id that names nothing or the wrong thing, a reading already retracted, a kind the
verb does not correct, a window the grammar does not take, and a `--metric` that
cannot be one slug. Every row is on the **strict tier**: the rejection is decided
from the input and the observation store *before* any append, the copy is fixed
and model-free, and nothing reaches the Ledger. The `obs void` refusals Ov-1..Ov-5
exit non-zero with the reason on stderr, prefixed `lucid obs void:` once, and end
with the nothing-was-saved clause of St-1. The enable gate (Ov-6) is checked first,
before the id is read, and behaves like a disabled micro-log: the hint and exit
`0`. Ov-7 and Mx-1..Mx-4 are usage errors — exit `2`, the reason on stderr in the
usage-error form, then the `--help` pointer. "None" in the disk column means **no
event is appended under `observations/`**; the export rows write **no
`measurements.csv` and no `projections/exports.log` line**. Ids in the messages
below are synthetic.

| # | Trigger | System behavior | User-visible message | Disk side effect |
|---|---------|-----------------|----------------------|------------------|
| Ov-1 | `obs void` with an unparseable id, or an id no event holds | Reject before any write; never guess a nearby reading. | `lucid obs void: no observation "obs_2026_03_04_009"; nothing was saved.` | None |
| Ov-2 | `obs void` naming an id that is itself a void | Reject. A void can't be voided; to restore a reading, log it again. | `lucid obs void: "obs_2026_03_05_001" is itself a void — a void can't be voided; log the reading again to restore it; nothing was saved.` | None |
| Ov-3 | `obs void` naming a reading that is already voided | Reject — a reading is retracted once; the message names the void that did it. | `lucid obs void: "obs_2026_03_04_002" is already voided (by "obs_2026_03_05_001"); nothing was saved.` | None |
| Ov-4 | `obs void` naming a `workout` or `memory` id | Reject, naming the amend verb — those kinds correct by overlay, never by void. | `lucid obs void: "obs_…" is a workout observation — correct it with lucid workout amend; nothing was saved.` (memory → `lucid memory amend`) | None |
| Ov-5 | `obs void` naming any other non-measurement kind (`pain`, `mood`, `med`, …) | Reject; not voidable yet. | `lucid obs void: "obs_…" is a pain observation — only measurement readings can be voided yet; nothing was saved.` | None |
| Ov-6 | `obs void` while the `measurement` kind is disabled (checked first, before the id is read) | The enable hint, exit `0`, exactly like a disabled micro-log. | "`measurement` isn't enabled — add it to observations/config.json" | None |
| Ov-7 | `obs void` with no id, more than one id, or `--day` | Usage error, exit `2`, with the `--help` pointer. A void files under the current logical day, so it takes no `--day`. | The cobra arity / unknown-flag reason. | None |
| Mx-1 | `export measurements` with a window argument that is neither `@YYYY-MM-DD` nor `all` | Usage error, decided before any write. | `measurements window must be @YYYY-MM-DD or all, got "<arg>"` | No file, no log line |
| Mx-2 | `export measurements` with more than one window argument | Usage error. | `lucid export measurements takes at most one window argument` | No file, no log line |
| Mx-3 | `--metric` given empty, or holding whitespace or a control character | Usage error — a captured slug never holds one, and a tab would break the tab-separated `exports.log`. | `--metric needs one slug with no spaces` | No file, no log line |
| Mx-4 | `--metric` on `export series` or `export packet clinician` | Usage error — the filter belongs to the measurement export only. | ``--metric applies only to `lucid export measurements` `` | No file, no log line |

Two measurement-export paths are deliberately **not** refusals: an unknown
`--metric` slug and an empty Ledger both write a header-only `measurements.csv`
(E-7 below), and a non-numeric or partial reading is skipped from the rows, never
an error.

### Scheduler daemon (the send schedule — deterministic, agent-free)

The rows above cover a *message* that fails. These cover the **schedule**
that carries it: the durable periodics that drive the bell, the tripwire,
and the evening backstop. The full behavior lives in
[`engine-module.md`](engine-module.md) §"Durability of the schedule
itself"; the rows below record it in this page's unified format. The
dividing principle follows "no silent state" above, sharpened by P10: a
send that fails is loud and recoverable, but a send that quietly stops
being *scheduled* is the one failure the user would never see — so every
path here either self-heals or names its remedy. No LLM is reachable
from any of it.

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| Sc-1 | A scheduled send's delivery fails until its retries are exhausted (transport timeout, channel unreachable) | The **job** is discarded; the parent periodic stays active and its next run advances. A transport failure costs one send, never the schedule. | (none directly — `lucid scheduler status` reports the missed window as an error) | Job store only; the Ledger is untouched. | Automatic (the next occurrence fires); the day's record is repaired with `/closeout backfill`. |
| Sc-2 | A periodic that is *intended active* is found parked — inactive, paused, or with its next run stuck in the past | Re-armed by the reconcile pass `lucid scheduler run` performs at startup; the missed occurrence fires. A paused periodic is released instead and resumes at its next occurrence, so what the pause held back is not sent. Idempotent on a healthy store. | `scheduler status` reports an error naming the slug **and** the exact repair command. | Job store only. | `lucid scheduler reconcile [--slug <slug>]` on demand — never a hand edit of the job store. |
| Sc-3 | A periodic that is *intended inactive* is inactive (companion-suppressed bell; `bell.enabled: false`) | Left alone by every reconcile pass — the guard is derived from configuration per slug, so repair never fights a deliberate setting. | `scheduler status` reports it as *suppressed by companion (intended)* — OK, never a fault. | None. | (none — this is designed behavior, not a failure) |
| Sc-4 | The companion owns the evening window and left no verified `night` receipt for that logical day by the backstop mark | The evening backstop fires the pre-committed bell template verbatim, so the window is not silent. | The ordinary bell prompt, late. | Job store only. | (none — the backstop *is* the recovery) |
| Sc-5 | The companion already delivered a verified `night` receipt for that logical day | The backstop is a no-op: at most one evening send per day, by construction. | (none) | None. | (none — designed) |
| Sc-6 | The daemon receives a stop signal (SIGINT/SIGTERM) while an outbound send's HTTP request is in flight | The run's context is canceled and threaded into the outbound POST and read-back GET, so the request aborts promptly rather than blocking up to its 10s transport timeout. The job ends; the periodic's next run advances. A canceled send costs one send, never the schedule (as Sc-1). The one exception is the best-effort **loud alert**: it runs on a context detached from that cancellation (`context.WithoutCancel`, with its own bounded deadline), so the "never silent" floor still reaches the channel even as the run is torn down mid-send. | (none — a clean shutdown) | Job store only; no receipt is written for the aborted send. | Automatic (the next occurrence fires); repaired with `/closeout backfill` if it was the day's only window. |
| Sc-7 | `lucid scheduler install` renders an artifact that fails its `deploy` lint (a malformed plist, an unresolved template field, an empty secret scope) | Abort before writing or loading anything — the lint is the dry-run gate (ADR-0005), so an artifact that skipped it is never emitted. | "lucid scheduler install: … lint failed: …" (the specific lint failure). | None — nothing is written or loaded. | Fix the offending input (path/flag) and re-run; the default print mode mutates nothing while you iterate. |
| Sc-8 | `lucid scheduler install --apply` runs on a non-macOS host | Return an unsupported-host error and print the manual guidance (place the rendered files, then run `hush supervise <path>` under the init system of choice) instead of a half-install. | "schedinstall: host install is supported only on macOS" + the manual steps. | The rendered files may be written (with `--out`); no launchd load is attempted. | Follow the manual guidance, or run the render/print path (portable) and wire supervision yourself. |
| Sc-9 | `lucid scheduler install --apply` finds the launchd job already loaded (a prior install) and `--force` was not given | Refuse rather than silently reload — a running daemon is left exactly as found. | "lucid scheduler install: launchd job … is already loaded; pass --force to replace it". | None — the existing job and its plist are untouched. | Re-run with `--force` (bootout then bootstrap), or `lucid scheduler uninstall` first. |
| Sc-10 | `launchctl bootstrap` (install) or `bootout` (uninstall) exits non-zero | Surface the launchctl failure; a bootstrap failure leaves the written plist in place (so a re-run can retry), a bootout that reports "not loaded" is tolerated as a clean no-op. | "lucid scheduler install: launchctl bootstrap: …" / "lucid scheduler uninstall: launchctl bootout: …". | Plist written (install) or removed (uninstall); the launchd registration is the part that failed. | Resolve the launchctl error (e.g. a stale registration) and re-run; uninstall is idempotent. |
| Sc-11 | `hush` is not on `PATH` at install time | Still render and lay down (or print) the artifacts, but print provisioning steps and **do not** claim success — a launchd job with no hush to run cannot inject the token, so it is not a working install. | "lucid scheduler install: hush not found on PATH — …" + the provisioning steps. | Artifacts written/printed; no working supervision. | Install/provision hush, then re-run `install --apply`. |
| Sc-12 | `lucid scheduler install`/`uninstall` is given a `--label` that is not a plain reverse-DNS token (empty, contains `..`, a path separator, or an off-charset character) | Refuse before deriving any plist path or shelling out to launchctl, so a free-form label can never resolve a plist path outside `~/Library/LaunchAgents/` (and the uninstall `os.Remove` can never delete a file elsewhere). | "schedinstall: invalid launchd label … (must be reverse-DNS: letters, digits, '.', '-', '_')". | None — nothing is written, loaded, booted out, or removed. | Re-run with a reverse-DNS label (the default is `com.lucid.scheduler`). |
| Sc-13 | The **contact weekly post** ([ADR-0014](../adr/0014-contact-check-ins.md) §8) is still undelivered past its cut-off — the scheduled mark plus 48 hours (a host asleep through the bounded late attempt) | Skip the send rather than post a list for a week already days gone, and fire a best-effort alert to the user channel. The periodic's next run advances; next Monday's list carries everyone forward on its own. | A short, calm note to the **user** channel naming the week and pointing at `lucid contact due` for this week's list. | Job store only; no weekly receipt is written. | Automatic (next Monday fires); `lucid contact due` shows the list any time. |
| Sc-14 | The contact weekly post fires on a week with **nothing to post** — both lists and the birthdays line are empty | Return before the send path: no send and no alert. The job run carries a `nothing-due` skip marker (`{skipped: true, skip_reason: "nothing-due", week}`) and the daemon logs `contact weekly: nothing due — no post` at info. | (none — an empty week is designed silence) | Job store only. | (none — this is designed behavior, not a failure) |
| Sc-15 | The contact weekly post's **send**, **read-back verify** or **receipt write** fails | Inherits `flynode.Fire`'s alerts: a best-effort loud alert to the user channel, and the job returns an error into the supervised daemon log. A retry the same ISO week re-checks the weekly receipt (`contacts/weekly_receipt.json`): a message that still reads back is an idempotent skip, a message that is gone is re-delivered. The post and every alert go only to the user channel. | The alert names what failed (send, verify or receipt). | Job store; the weekly receipt only once a delivery verifies. | Automatic retry within the cut-off; past it, Sc-13. |
| Sc-16 | `lucid scheduler status` reads a job store an older `lucid` created and this one has not migrated yet (the binary was upgraded, the daemon not restarted) | Report the store as older than this binary instead of surfacing a raw missing-column error. `status` never migrates: the read stays read-only. | An error line naming the store, its path, and the remedy: restart the scheduler daemon. A companion store left behind while the companion is **disabled** is only noted, never a fault: no daemon opens it. | None. | Restart the scheduler daemon; it migrates each store it opens at boot. |
| Sc-17 | `scheduler run`, `reconcile` or `status` opens a job store `lucid` v0.46.2 or older created, which this version cannot migrate | Leave the store untouched. `run` and `reconcile` fail; `status` reports the store in place of Sc-16's restart advice. | "… created by lucid v0.46.2 or older, which this version cannot migrate — stop the scheduler, move the job store away, and start it again". | None. | Do what the line says; the daemon creates a new store from configuration. |

## Storage failures

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| St-1 | `write_raw` fails — disk full or permission denied | Surface the failure to the user immediately; do not retry silently. | "I couldn't write to `~/.lucid/raw/` — check disk space and permissions, then try again. Nothing was saved." | None. | User clears the underlying issue and retries. |
| St-2 | Same-minute id collision (`raw_YYYY_MM_DD_HH_MM` already exists) | Append `_SS` (zero-padded seconds) and retry per [`data-model.md`](data-model.md) §"Same-minute id collision rule". If `_SS` collides too, append a small monotonic counter `_SSS`. | (none — the user sees the final id in the ack) | `raw/<id>_SS.md` (or `_SSS`). | (none — automatic) |
| St-3 | `write_processed` fails after Structuring succeeded | Treat the raw entry as captured but unprocessed. The next Structuring run (post-MVP `lucid replay`) is the recovery. | "Saved as `raw_<id>` — I'll catch up on the rest later." | `raw/<id>.md` exists; `processed/<id>.json` does not. | Manual replay or next session retry. |
| St-4 | `update_person` fails (wordlist missing, permission) | Abort `write_processed`; surface fallback per S-5. | (see S-5) | (see S-5) | Restore wordlist; replay. |
| St-5 | `write_insight` lacks required provenance | Validator raises before write. The router then treats Reflection's response as a generic acknowledgement (no insight stored). | "I held that — let me ask the validation question again." | None. | Router re-prompts the user. |
| St-6 | Concurrent writes within the same session/thread | Storage adapter serializes per-session writes; second writer waits. If the wait exceeds the harness timeout, the second write is rejected with St-1 messaging. | (typically invisible) | First write lands; second waits or rejects. | Retry. |
| Bk-1 | `lucid backup` cannot write the archive — the `--out` target already exists, is inside `~/.lucid/`, or the write fails (disk full, permission) | Refuse before or during the write; the archive is created with `O_EXCL` so an existing file is never clobbered, and a mid-write failure removes the partial archive. The Ledger is only ever read. | "lucid backup: refusing to write inside the Ledger home …" / "create …: file exists" / the underlying write error. | None (a partial archive is removed); the Ledger is untouched. | User names a fresh path outside `~/.lucid/` and retries. |
| Rs-1 | `lucid restore` targets an **occupied** home (a backup-set root holds a non-`.keep` file) without `--force` | Refuse before writing anything; restore is opt-in over existing data so it never silently overwrites a live Ledger. A scaffolded-but-empty home (only `lucid.json` + `.keep`) is treated as empty and restores. | "lucid restore: … holds data; pass --force to overlay a backup onto it". | None. | Re-run with `--force` to overlay, or restore into an empty home. |
| Rs-2 | The archive carries a hostile entry — an absolute path, a `..` traversal (Zip-Slip), or a top-level component outside the backup-set roots (`processed/…`) | The entry is rejected before any file is created: the path is validated against the home and its first component checked against the manifest-root allowlist. | "lucid restore: path traversal attempt in archive" / "… archive entry outside the backup roots". | None (the offending entry is never written). | Restore from a trusted `lucid backup` archive. |
| Rs-3 | The archive is corrupt or not a gzip stream | The gzip/tar reader errors; restore returns the failure rather than panicking, leaving whatever earlier entries were already written in place (overlay semantics). | "lucid restore: gzip reader: …" / "read archive: …". | Partial overlay up to the corruption point; nothing deleted. | Re-run with an intact archive. |
| Rs-4 | A single archived file exceeds the 500 MiB per-file cap (a zip-bomb defense, mirroring `upgrade`) | The over-cap file is truncated and removed and restore stops with the cap error. | "lucid restore: … exceeds 524288000 bytes". | The offending file is removed; earlier entries remain. | Restore from a legitimate archive. |

## Network / LLM transport failures

These are independent of payload shape — the call itself fails.

| # | Trigger | System behavior | User-visible message | Disk side effect | Recovery |
|---|---------|-----------------|----------------------|------------------|----------|
| N-1 | Rate limit (HTTP 429 or equivalent) | Wait per the provider's `Retry-After` if given, else 5 seconds; retry once. If the retry also fails, treat as N-3. | (none on the first retry) | (none) | Automatic retry. |
| N-2 | Timeout (no response within agent-specific budget) | Retry once. Each agent has its own budget — Intake: 20s, Structuring: 30s, Reflection: 30s, Safety: 10s. | (none on the first retry) | (none) | Automatic retry. |
| N-3 | Transport failure persists after one retry | Surface a transient-failure message; do not retry again automatically. | "I'm having trouble reaching my model right now — want to try again?" | (none) | User retries the command. |
| N-4 | Provider returns an empty response body | Treat as malformed payload (see I-1, S-1, R-1, R-11). | (per-agent fallback) | (per-agent) | Automatic retry once. |

## Empty-state and first-run paths

These are not failures — they are valid states the system handles
explicitly so the user never sees an empty UI.

| # | State | System behavior | User-visible message | Disk side effect |
|---|-------|-----------------|----------------------|------------------|
| E-1 | First-ever entry (no recent window) | Reflection returns `no_pattern` without an LLM call (R-3). | "Saved as `raw_<id>`. I don't have enough yet to look for patterns — keep going?" | `raw/<id>.md`, `processed/<id>.json` only. |
| E-2 | `/reflect` with 0 validated insights this week | Router falls back to most recent two regardless of age + `/log` prompt (R-7). | (see Voice across paths in [`steel-thread.md`](steel-thread.md)) | None until user responds. |
| E-3 | `/reflect` with 0 validated insights anywhere | Router returns "Nothing validated yet — try `/checkin` first." | (as quoted) | None. |
| E-4 | `/ask` over an empty store | Reflection returns `outcome: "insufficient"` without an LLM call (R-10). | "I don't have anything validated yet — try `/checkin` or `/log` first." | None. |
| E-5 | `/bootstrap` mode active | Reflection.propose suppressed; ack-only at capture. | "Saved as `raw_<id>` (bootstrap)." | `raw/<id>.md` with `bootstrap: true`. |
| E-6 | `/bootstrap done` exit | `lucid.json` flips `bootstrap_mode: false`. **No** consolidation pass runs (deferred). | "Done. Pattern proposals will resume on the next `/checkin`." | `lucid.json` updated. |
| E-7 | `lucid export measurements` over an empty Ledger, with an unknown `--metric` slug, or with a window that holds no reading | Not an error: write a header-only `measurements.csv` (`logical_date,metric,value,unit,id` and a newline) and print its path, exactly as for a full export. | The path only. | `projections/measurements.csv` (header only) + one `projections/exports.log` line. |

## Cross-references

* Per-agent failure handling lives in
  [`agent-contracts.md`](agent-contracts.md) §1–§4. This page is the
  user-facing companion to that contract surface.
* Voice for fallback messages is constrained by
  [`product-principles.md`](product-principles.md) §6 and the phrase
  blocklist regex therein. Any new fallback string here must pass the
  blocklist.
* Empty-state and first-run paths are also illustrated in
  [`steel-thread.md`](steel-thread.md) §"Voice across paths".
* Storage failure semantics map to the named ops in
  [`architecture.md`](architecture.md) §4.

If a failure mode appears in code that is not on this page, the next
phase is a doc edit, not a code change.
