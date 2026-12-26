// Package contactdaily is the daily contact note (ADR-0017 §3): a config-gated
// scheduler node that, once a day, posts today's birthdays and the two check-in
// lists — who is still open from before and who is due this week — to the
// user's own channel.
//
// It is the daily sibling of internal/contactweekly and keeps that node's shape:
// its own disposable flywheel node and job DB (contact-daily.db), one periodic
// reconciled by slug, and delivery through the shared [flynode.Fire] reliability
// order (cut-off, idempotency, compose, send, read-back, receipt), with a
// 6-hour cut-off after the daily mark and a per-day receipt
// (contacts/daily_receipt.json). Each fire resolves its own occurrence — the
// most recent configured mark at or before now — and keys the cut-off and the
// receipt off that mark's logical date.
//
// What it leaves out is the model: the note is the fixed template
// internal/contact renders from the same deterministic due view as the Monday
// post, so friend names never reach a model provider (P9). purity_test.go
// enforces that no provider, agent, compose or model SDK package is imported.
//
// An empty day — no birthday today and both lists empty — posts one fixed
// all-clear line when contact_daily.all_clear is on, and otherwise nothing: the
// node returns before the send path, records a nothing-due skip marker on the
// job run, and logs one info line — no send, no alert. Every send and every
// alert goes only to the user channel; no code path here addresses a friend.
package contactdaily
