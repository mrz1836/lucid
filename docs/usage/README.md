# Using Lucid

This directory is the practical, run-it guide for Lucid — how to install the
binary, run your first day, and look up every command. It complements the
conceptual docs: read [`../architecture.md`](../architecture.md) for the design
and [`../vision.md`](../vision.md) for the why; read here to actually drive it.

Lucid is a local-first personal operating system with two cooperating halves —
the **Mirror** (capture, patterns, self-understanding — never enforcement) and
the **Engine** (one committed daily practice with real accountability — never
content) — both writing one user-owned, append-only Ledger under `~/.lucid/`.
Everything below runs on your own host; nothing syncs to a cloud.

## The pages

| Page | What it covers |
|------|----------------|
| [`install.md`](install.md) | Prerequisites, the three install paths (source, `go install`, release binary), verifying the build, and first-run setup (`lucid init`, `LUCID_HOME`). |
| [`getting-started.md`](getting-started.md) | The mental model, the daily morning/evening rhythm, a synthetic first-week walkthrough, config, data & privacy, and what's not yet built. |
| [`commands.md`](commands.md) | The full command reference — every `lucid` CLI command and sub-form, plus the chat/harness slash commands — with synopsis, flags, and examples. |
| [`companion.md`](companion.md) | The optional daily companion — the model-composed morning and night messages: what it is, the two windows, the `companion` config block, testing a fire, and how fallback / missed-fire / alerting keep it never-silent. |
| [`workout.md`](workout.md) | The optional workout companion — the deterministic recommender (rotation, recovery windows, pain hard stops) the model only phrases, the two capture paths, the `workout` config block, the on-demand `lucid workout` command, the configurable daily slot, and the optional model-free afternoon follow-up (`lucid workout followup`), skipped when a workout is already logged. |
| [`weekly-reflection.md`](weekly-reflection.md) | The read-only weekly deep-dive (`lucid reflect week`) — the catch-up window that covers every day since your last reflection (with its range overrides, cap, and `reflect week close` cursor), the projection-only bundle, the frameworks/lens layer and `provenance.framework` labeling, and the resonance-gated `reflect week apply` path that turns a confirmed pattern into a tracked insight. |
| [`witness-report.md`](witness-report.md) | The optional weekly witness report — the friend-facing accountability post (`lucid witness report`): the witness channel's purpose, the Monday cadence, the structural privacy boundary, the deterministic numbers + model prose split, the `witness_report` config block, the preview→auto gate, and the rich-embed layout that retires the monthly heartbeat. |
| [`contact.md`](contact.md) | Staying in touch — contact check-ins (`lucid contact`): per-person cadences (`every` / `pause` / `resume` / `retire`), logging contact with `--via` / `--note` / `--day`, the one-week snooze and `void`, the Monday–Sunday due view and its `--json`, birthdays, the Sunday wrap (`due --wrap`), and the config-gated, off-by-default Monday post and daily note (`lucid contact daily`) to your own channel. |
| [`weigh-in.md`](weigh-in.md) | The optional weekly weigh-in — a model-free prompt to step on the scale that shows your last `weight` reading (voids folded out): the `weigh_in` config block, the template and its `{{last_weight}}` / `{{last_date}}` placeholders, the no-reading line drop, corrections with `lucid obs void`, and `lucid weigh-in fire`. |
| [`life-archive.md`](life-archive.md) | Excavating the past — the injury/body-history and fun/story tracks: the write verbs (`lucid injury`/`era`/`thread`/`memory`, with backdating and optional `lucid attach` media) and the read-only `lucid excavate` selection + `lucid recall` browse, plus the harness-driven excavation ritual. |
| [`natural-language.md`](natural-language.md) | The voice-first / talk-instead-of-type surface — how a chat harness maps plain language onto the exact documented command, the reads-run / writes-confirm posture, the night close-out step by step, and synthetic side-by-side examples. |
| [`harness-setup.md`](harness-setup.md) | Operator guide for driving the deterministic loop from a chat harness (Path A): install, reachability, loading the skill, channel routing, secrets posture, and end-to-end verification. |

## Two surfaces

Lucid has one core (the `lucid` Go binary) reachable two ways:

- **The CLI** — the deterministic verbs you run directly in a terminal
  (`lucid log`, `lucid closeout`, `lucid status`, …). Agent-free and scriptable.
- **The chat/harness surface** — a thin skill ([`../../skills/lucid/SKILL.md`](../../skills/lucid/SKILL.md))
  that maps chat messages to the same router intents and adds the agentic Mirror
  verbs (`/checkin`, `/reflect`, `/ask`, …). The harness invokes the binary; it
  never reimplements Lucid logic. See [`../mvp/local-runtime.md`](../mvp/local-runtime.md).

New to Lucid? Start with [`install.md`](install.md), then walk
[`getting-started.md`](getting-started.md).
