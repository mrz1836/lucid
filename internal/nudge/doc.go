// Package nudge is the deterministic message-template seam for Lucid's
// scheduled one-way nudges (ADR-0017 §1): the afternoon workout follow-up and
// the weekly weigh-in. It parses an operator-authored template, picks one
// variant by logical date, and renders it with a closed set of named
// placeholders — no model, no agent, no Ledger read.
//
// A template is a UTF-8 file of one or more variants separated by a line that
// is exactly "---" after trimming. A placeholder is {{name}} with name in
// [a-z_]+, closed on the same line, and each [Kind] accepts a closed set of
// names ([Placeholders]). Parsing refuses a template whole, naming the rule and
// line ([TemplateError]): an unknown or malformed placeholder, an empty variant,
// a variant over [MaxVariantRunes], or an empty file. Rendering substitutes each
// placeholder and drops, whole, any line holding a placeholder whose value is
// empty — which is how the weigh-in's last-reading line disappears when there is
// no reading. The variant is picked by (days since 1970-01-01) mod (variant
// count), so the same day always renders the same variant and consecutive days
// rotate.
//
// The seam is the OSS/personal firewall: [Load] opens exactly the configured
// path — no ~ expansion, no directory walk, no filename convention — and an
// empty path uses the generic default embedded in the binary ([Default]), so
// the repository ships generic copy and the operator's own wording stays in the
// operator's own file. Templates are never read at config load: `lucid validate`
// (its nudges check, via [CheckFile]) and the fire-time render read them, so a
// template typo can never stop the scheduler. purity_test.go enforces that no
// provider, agent, compose, model SDK or network package is imported.
package nudge
