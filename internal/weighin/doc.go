// Package weighin is the weekly weigh-in (ADR-0017 §4): a config-gated scheduler
// node that, once a week, posts a prompt to step on the scale to the user's own
// channel, showing the last `weight` reading so the message is useful on its
// own.
//
// It keeps the shape of the other scheduled nudges (internal/contactweekly,
// internal/contactdaily): its own disposable flywheel node and job DB
// (weigh-in.db), one weekly periodic reconciled by slug, and delivery through
// the shared [flynode.Fire] reliability order (cut-off, idempotency, compose,
// send, read-back, receipt), with a 6-hour cut-off after the weekly mark and a
// per-occurrence receipt in the companion receipt tree
// (engine/companion/receipt_weigh_in.json). Each fire resolves its own
// occurrence — the most recent configured weekday and time at or before now —
// and keys the cut-off and the receipt off that mark's logical date, so a
// catch-up on another day of the week never posts a weigh-in on the wrong day.
//
// The text is a variant of an operator-authored template (weigh_in.template) or
// the generic built-in, from internal/nudge, filled with two values: the last
// reading's value and unit ({{last_weight}}) and its day ({{last_date}}). The
// reading is read at fire time from the Ledger's measurements through the
// measurement export's fold ([exports.BuildMeasurementRows]), so a voided
// reading never shows. With no reading both values are empty and the line
// holding them is dropped — not a failure.
//
// What it leaves out is the model: no provider is built and no prompt is read.
// purity_test.go enforces that no provider, agent, compose or model SDK package
// is imported. Every send and every alert goes only to the user channel.
package weighin
