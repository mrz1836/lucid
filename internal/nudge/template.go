package nudge

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Kind names one nudge's template: it selects the closed placeholder set, the
// refusal wording and the embedded default.
type Kind string

// The two template kinds (ADR-0017 §1).
const (
	// KindWorkoutFollowup is the afternoon workout follow-up's template
	// (workout.followup_template). It takes no placeholders.
	KindWorkoutFollowup Kind = "workout-followup"
	// KindWeighIn is the weigh-in's template (weigh_in.template). It takes
	// {{last_weight}} and {{last_date}}.
	KindWeighIn Kind = "weigh-in"
)

// The weigh-in's placeholder names.
const (
	// PlaceholderLastWeight is the last reading's value and unit as recorded
	// ("170.2 lb").
	PlaceholderLastWeight = "last_weight"
	// PlaceholderLastDate is the last reading's day ("Jan 2", or "Jan 2, 2006"
	// in another year).
	PlaceholderLastDate = "last_date"
)

// MaxVariantRunes is the longest a variant may be, counted in runes — safely
// under Discord's 2,000-character message limit.
const MaxVariantRunes = 1900

// The refusal rules a [TemplateError] names (ADR-0017 §1; error-states.md
// Nd-4, Nd-5).
const (
	// RuleUnknownPlaceholder: a well-formed placeholder outside the kind's set.
	RuleUnknownPlaceholder = "unknown-placeholder"
	// RuleMalformedPlaceholder: a {{ with no }} on its line, or a name outside
	// [a-z_]+.
	RuleMalformedPlaceholder = "malformed-placeholder"
	// RuleEmptyVariant: a variant with no text left after trimming.
	RuleEmptyVariant = "empty-variant"
	// RuleTooLong: a variant over [MaxVariantRunes].
	RuleTooLong = "too-long"
	// RuleEmptyTemplate: a file holding no text at all.
	RuleEmptyTemplate = "empty-template"
	// RuleUnreadable: the configured path cannot be read.
	RuleUnreadable = "unreadable"

	// ruleUnknownKind is a programming error, never a template refusal: kinds
	// come from the constants above, not from config.
	ruleUnknownKind = "unknown-kind"
)

// The fixed refusal reasons (error-states.md Nd-5). The unknown-placeholder
// reason is built per kind from [kindSpec.takes]; the unreadable reason is
// followed by ": " and the operating-system error.
const (
	reasonMalformed     = "malformed placeholder — write {{name}} in lowercase letters and underscores, closed on the same line"
	reasonEmptyVariant  = "empty variant — remove the extra --- line"
	reasonTooLong       = "a variant is over 1,900 characters"
	reasonEmptyTemplate = "the template is empty"
	reasonUnreadable    = "cannot read the template file"
)

// separator is the line, after trimming, that splits two variants.
const separator = "---"

// kindSpec is one kind's closed placeholder set, the tail of its
// unknown-placeholder reason, and its embedded default's file name.
type kindSpec struct {
	placeholders []string
	takes        string
	defaultFile  string
}

// kindSpecs is the closed registry of template kinds.
var kindSpecs = map[Kind]kindSpec{ //nolint:gochecknoglobals // a fixed, read-only registry of the two template kinds
	KindWorkoutFollowup: {
		takes:       "the follow-up template takes no placeholders",
		defaultFile: "workout-followup.md",
	},
	KindWeighIn: {
		placeholders: []string{PlaceholderLastWeight, PlaceholderLastDate},
		takes:        "the weigh-in template takes {{last_weight}} and {{last_date}}",
		defaultFile:  "weigh-in.md",
	},
}

// ErrEmptyRender is returned by [Render] when every line was dropped or blank:
// an empty result is an error, never an empty send.
var ErrEmptyRender = errors.New("nudge: the rendered message is empty")

// TemplateError is one template refusal: the rule it broke, the 1-based template
// line where there is one (0 otherwise), and the fixed, user-facing reason. The
// `lucid validate` nudges check prefixes Msg with the config key; the fire-time
// path logs Error() and sends the node's fixed template alert instead.
type TemplateError struct {
	Line int
	Rule string
	Msg  string
}

// Error renders the refusal for a log line: the rule, the line when known, and
// the reason.
func (e *TemplateError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("nudge: %s at line %d: %s", e.Rule, e.Line, e.Msg)
	}
	return fmt.Sprintf("nudge: %s: %s", e.Rule, e.Msg)
}

// unknownKindError reports a kind outside the registry.
func unknownKindError(kind Kind) *TemplateError {
	return &TemplateError{Rule: ruleUnknownKind, Msg: fmt.Sprintf("unknown template kind %q", kind)}
}

// Placeholders returns kind's closed placeholder set, in documented order, or
// nil for a kind that takes none (or an unknown kind). The slice is a copy.
func Placeholders(kind Kind) []string {
	return slices.Clone(kindSpecs[kind].placeholders)
}

// Template is a parsed, refusal-free template: one or more non-empty variants,
// each already trimmed of leading and trailing blank lines. The zero value has
// no variants and picks "".
type Template struct {
	kind     Kind
	variants []string
}

// Kind returns the kind the template was parsed as.
func (t Template) Kind() Kind { return t.kind }

// Variants returns a copy of the template's variants, in file order.
func (t Template) Variants() []string { return slices.Clone(t.variants) }

// Pick returns the variant for logicalDate: index (days since 1970-01-01 of the
// date) mod (number of variants), counting from zero. Only the civil date
// matters — its time of day and location are ignored — so the same logical day
// always renders the same variant and consecutive days rotate in file order. A
// one-variant template always returns that variant; the zero value returns "".
func (t Template) Pick(logicalDate time.Time) string {
	n := len(t.variants)
	if n == 0 {
		return ""
	}
	return t.variants[variantIndex(logicalDate, n)]
}

// variantIndex is the day-of-epoch rotation behind [Template.Pick]. A civil
// date at UTC midnight is an exact multiple of a day, so the division is exact
// on either side of 1970; the modulo is normalized to [0, n).
func variantIndex(date time.Time, n int) int {
	y, m, d := date.Date()
	days := time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / int64(24*time.Hour/time.Second)
	i := days % int64(n)
	if i < 0 {
		i += int64(n)
	}
	return int(i)
}

// Parse reads a template of the given kind. It refuses the template whole on
// the first problem in file order, returned as a *[TemplateError]; [Check]
// reports every problem. A leading UTF-8 byte-order mark is ignored and CRLF line
// endings read as LF.
func Parse(kind Kind, data []byte) (Template, error) {
	spec, ok := kindSpecs[kind]
	if !ok {
		return Template{}, unknownKindError(kind)
	}
	variants, problems := parse(spec, data)
	if len(problems) > 0 {
		return Template{}, problems[0]
	}
	return Template{kind: kind, variants: variants}, nil
}

// Check reports every refusal in a template of the given kind, in file order,
// or nil when it parses clean — the `lucid validate` view, one finding per
// problem.
func Check(kind Kind, data []byte) []*TemplateError {
	spec, ok := kindSpecs[kind]
	if !ok {
		return []*TemplateError{unknownKindError(kind)}
	}
	_, problems := parse(spec, data)
	return problems
}

// numberedLine is one template line with its 1-based file line number.
type numberedLine struct {
	no   int
	text string
}

// rawVariant is the lines between two separators, with the separators' line
// numbers (0 when the variant starts or ends the file).
type rawVariant struct {
	lines     []numberedLine
	sepBefore int
	sepAfter  int
}

// parse splits data into variants and collects every refusal. It is the shared
// body of [Parse] and [Check].
func parse(spec kindSpec, data []byte) ([]string, []*TemplateError) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if strings.TrimSpace(text) == "" {
		return nil, []*TemplateError{{Rule: RuleEmptyTemplate, Msg: reasonEmptyTemplate}}
	}

	var raws []rawVariant
	cur := rawVariant{}
	for i, l := range strings.Split(text, "\n") {
		no := i + 1
		if strings.TrimSpace(l) == separator {
			cur.sepAfter = no
			raws = append(raws, cur)
			cur = rawVariant{sepBefore: no}
			continue
		}
		cur.lines = append(cur.lines, numberedLine{no: no, text: l})
	}
	raws = append(raws, cur)

	var (
		problems      []*TemplateError
		variants      []string
		emptyReported = map[int]bool{}
	)
	for _, rv := range raws {
		body := trimBlankLines(rv.lines)
		if len(body) == 0 {
			at := rv.sepAfter
			if at == 0 {
				at = rv.sepBefore
			}
			if !emptyReported[at] {
				emptyReported[at] = true
				problems = append(problems, &TemplateError{Line: at, Rule: RuleEmptyVariant, Msg: reasonEmptyVariant})
			}
			continue
		}
		for _, l := range body {
			problems = append(problems, checkLine(spec, l)...)
		}
		joined := joinLines(body)
		if utf8.RuneCountInString(joined) > MaxVariantRunes {
			problems = append(problems, &TemplateError{Line: body[0].no, Rule: RuleTooLong, Msg: reasonTooLong})
		}
		variants = append(variants, joined)
	}
	slices.SortStableFunc(problems, func(a, b *TemplateError) int { return a.Line - b.Line })
	return variants, problems
}

// checkLine reports every placeholder problem on one line: a {{ with no }} after
// it on the line (malformed, and the rest of the line is not scanned), a name
// outside [a-z_]+ (malformed), or a well-formed name outside the kind's set
// (unknown). Single braces and a lone }} are plain text.
func checkLine(spec kindSpec, l numberedLine) []*TemplateError {
	var out []*TemplateError
	s := l.text
	for {
		open := strings.Index(s, "{{")
		if open < 0 {
			return out
		}
		rest := s[open+2:]
		closeAt := strings.Index(rest, "}}")
		if closeAt < 0 {
			return append(out, &TemplateError{Line: l.no, Rule: RuleMalformedPlaceholder, Msg: reasonMalformed})
		}
		name := rest[:closeAt]
		switch {
		case !validName(name):
			out = append(out, &TemplateError{Line: l.no, Rule: RuleMalformedPlaceholder, Msg: reasonMalformed})
		case !slices.Contains(spec.placeholders, name):
			out = append(out, &TemplateError{
				Line: l.no,
				Rule: RuleUnknownPlaceholder,
				Msg:  "unknown placeholder {{" + name + "}} — " + spec.takes,
			})
		}
		s = rest[closeAt+2:]
	}
}

// validName reports whether name is a well-formed placeholder name: one or more
// lowercase ASCII letters or underscores.
func validName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && r != '_' {
			return false
		}
	}
	return true
}

// trimBlankLines drops the leading and trailing lines that are empty or
// whitespace-only.
func trimBlankLines(lines []numberedLine) []numberedLine {
	start, end := 0, len(lines)
	for start < end && strings.TrimSpace(lines[start].text) == "" {
		start++
	}
	for end > start && strings.TrimSpace(lines[end-1].text) == "" {
		end--
	}
	return lines[start:end]
}

// joinLines joins the lines' text with newlines.
func joinLines(lines []numberedLine) string {
	parts := make([]string, len(lines))
	for i, l := range lines {
		parts[i] = l.text
	}
	return strings.Join(parts, "\n")
}

// Render fills one variant (from [Template.Pick]) with values. Every
// placeholder is replaced by its value; a line holding any placeholder whose
// value is missing, empty or whitespace-only is dropped whole; the result is
// trimmed. Values are inserted literally and never re-scanned. An empty result
// is [ErrEmptyRender], never an empty send. Render trusts a parsed variant: text
// that is not a well-formed placeholder is left as written.
func Render(variant string, values map[string]string) (string, error) {
	lines := strings.Split(variant, "\n")
	kept := make([]string, 0, len(lines))
	for _, l := range lines {
		if out, keep := renderLine(l, values); keep {
			kept = append(kept, out)
		}
	}
	res := strings.TrimSpace(strings.Join(kept, "\n"))
	if res == "" {
		return "", ErrEmptyRender
	}
	return res, nil
}

// renderLine substitutes one line's placeholders, reporting false when the line
// holds a placeholder with no value and must be dropped.
func renderLine(line string, values map[string]string) (string, bool) {
	var b strings.Builder
	s := line
	for {
		open := strings.Index(s, "{{")
		if open < 0 {
			b.WriteString(s)
			return b.String(), true
		}
		rest := s[open+2:]
		closeAt := strings.Index(rest, "}}")
		if closeAt < 0 {
			b.WriteString(s)
			return b.String(), true
		}
		name := rest[:closeAt]
		if !validName(name) {
			b.WriteString(s[:open+2+closeAt+2])
			s = rest[closeAt+2:]
			continue
		}
		v := values[name]
		if strings.TrimSpace(v) == "" {
			return "", false
		}
		b.WriteString(s[:open])
		b.WriteString(v)
		s = rest[closeAt+2:]
	}
}
