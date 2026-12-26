# Architecture Decision Records

One file per decision that shapes the implementation, in the classic
ADR format (status, context, decision, consequences). Specs say what
the system *is*; ADRs record why the build went one way when it could
have gone another — so future contributors inherit the reasoning, not
just the ruling. Statuses: **Proposed** → **Accepted** → possibly
**Superseded by ADR-NNNN**. Amending an accepted ADR means writing a
new one; records are append-only, like everything else here
(architecture P8).

| ADR | Title | Status |
|-----|-------|--------|
| [0001](0001-implementation-language.md) | Implementation language: Go | Accepted for MVP; lock-in reviewed at post-MVP retro |
| [0002](0002-storage.md) | Storage: plain files first, SQLite as a projection later | Accepted |
| [0003](0003-runtime-surface.md) | Runtime surface: one core binary, thin surfaces | Accepted |
| [0004](0004-core-dependencies.md) | Core dependencies: `go-flywheel` (job runtime) and `go-foundation` (base layer) | Accepted |
| [0005](0005-secrets-management.md) | Secrets: `hush` vault with spawn-time injection, never plaintext | Accepted |
| [0006](0006-model-access.md) | Model access: OAuth'd vendor CLIs and local models, never API keys | Accepted |
| [0007](0007-cli-conventions.md) | CLI conventions: the house style (`hush`) | Accepted |
| [0008](0008-harness-skill.md) | Harness integration: one managed `lucid` skill | Accepted |
| [0009](0009-workout-companion.md) | Workout companion: a config-gated, deterministic-core Mirror surface | Accepted |
| [0010](0010-life-archive-excavation.md) | Life-archive excavation: build the deferred Mirror surface on the frozen foundation | Accepted |
| [0011](0011-person-alias-resolution.md) | Person alias resolution: extend the redirect-tombstone mechanism, tighten reconcile precision | Accepted |
| [0012](0012-gratitude-semantic-matching.md) | Gratitude by-meaning matching and outward expression: three tiers behind the canonical-key seam, an opt-in judge, a tally-neutral "expressed" record | Accepted |
| [0013](0013-anchor-kinds.md) | Anchor kinds: milestone, quit, limit, habit — each kind its own honest number, kinds and events in a separate append-only store | Proposed |
| [0014](0014-contact-check-ins.md) | Contact check-ins: per-person cadences in a separate append-only store, a native Monday who's-due post, and the Sunday wrap as a read view | Accepted |
| [0015](0015-witness-week-notes.md) | Witness week notes: one operator-approved file, rendered verbatim and handed to the model as labeled grounding | Accepted |
| [0016](0016-person-status-and-name-claims.md) | Person status and name claims: an append-only identity log consulted before slug resolution, folded on read | Accepted |
| [0017](0017-scheduled-nudges.md) | Scheduled one-way nudges and the deterministic message-template seam: a workout follow-up, a daily contact note and a weigh-in, all model-free | Accepted |
