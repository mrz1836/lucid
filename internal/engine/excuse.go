package engine

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Chain rules for the excused-link fields of chain.json (engine-module.md
// §"Excused links", error-states.md Ex-11). The values double as the
// `lucid validate` chain-check rule names, so a load-time refusal and a
// validate finding name the same rule.
const (
	// ChainRuleSurvivalExcusable: the survival link is marked excusable.
	ChainRuleSurvivalExcusable = "chain-survival-excusable"
	// ChainRuleExcusableType: a link's excusable is not true or false.
	ChainRuleExcusableType = "chain-excusable-type"
	// ChainRuleExcuseBudget: an excuse_budget field is missing or not a
	// positive whole number.
	ChainRuleExcuseBudget = "chain-excuse-budget"
)

// Excuse budget field names, as they appear in chain.json and in the
// Ex-11 copy.
const (
	ExcuseBudgetFieldPerLink    = "per_link"
	ExcuseBudgetFieldWindowDays = "window_days"
)

// ChainRuleError is a chain.json load refusal for one of the excused-link
// rules (error-states.md Ex-11). Msg is the fixed user copy and is all
// Error returns — never a raw decode error. Rule is one of the ChainRule*
// constants; Link names the link the rule is about and Field the
// excuse_budget field, each only when it applies.
type ChainRuleError struct {
	Rule  string
	Link  string
	Field string
	Msg   string
}

// NewSurvivalExcusableError is the Ex-11 refusal for a survival link marked
// "excusable": true.
func NewSurvivalExcusableError(link string) *ChainRuleError {
	return &ChainRuleError{
		Rule: ChainRuleSurvivalExcusable,
		Link: link,
		Msg: fmt.Sprintf(`chain.json: "%s" is the survival link and can never be excusable — `+
			`remove "excusable": true from it at a Retro.`, link),
	}
}

// NewExcusableTypeError is the Ex-11 refusal for a link whose excusable is
// not true or false. raw is the value as written in the file (the storage
// pre-pass supplies it; the engine never decodes JSON).
func NewExcusableTypeError(link, raw string) *ChainRuleError {
	return &ChainRuleError{
		Rule: ChainRuleExcusableType,
		Link: link,
		Msg: fmt.Sprintf(`chain.json: link "%s" has "excusable": %s — excusable must be true or false.`,
			link, raw),
	}
}

// NewExcuseBudgetError is the Ex-11 refusal for an excuse_budget field that
// is missing or not a positive whole number.
func NewExcuseBudgetError(field string) *ChainRuleError {
	return &ChainRuleError{
		Rule:  ChainRuleExcuseBudget,
		Field: field,
		Msg:   fmt.Sprintf(`chain.json: excuse_budget.%s must be a positive whole number.`, field),
	}
}

// Error returns the Ex-11 copy.
func (e *ChainRuleError) Error() string { return e.Msg }

// ValidateExcuses checks the excused-link rules a decoded chain must meet
// (engine-module.md §"Excused links"): the survival link is never
// excusable, and an excuse_budget, when present, has both fields as
// positive whole numbers. It returns the first broken rule as a
// *ChainRuleError, or nil. These are the only load-time rules the feature
// adds — unknown fields and the other hygiene checks stay with `lucid
// validate`, so a chain that loads today still loads.
func (c ChainConfig) ValidateExcuses() error {
	for _, l := range c.Links {
		if l.Key == c.SurvivalLink && l.Excusable {
			return NewSurvivalExcusableError(l.Key)
		}
	}
	if b := c.ExcuseBudget; b != nil {
		if b.PerLink <= 0 {
			return NewExcuseBudgetError(ExcuseBudgetFieldPerLink)
		}
		if b.WindowDays <= 0 {
			return NewExcuseBudgetError(ExcuseBudgetFieldWindowDays)
		}
	}
	return nil
}

// Excuse sources, as named in an ExcuseSpec. Both are parsed by the same
// rules (engine-module.md §"Excused links").
const (
	// ExcuseSourceFlag is a repeatable --excuse <link>:<reason>.
	ExcuseSourceFlag = "--excuse"
	// ExcuseSourceFile is one "link: reason" line of --excuse-file.
	ExcuseSourceFile = "--excuse-file"
)

// ExcuseSpec is one excuse as given: a link key and its reason, both
// trimmed, and the source it came from (ExcuseSourceFlag or
// ExcuseSourceFile).
type ExcuseSpec struct {
	Link   string
	Reason string
	Source string
}

// ExcuseCode names one excused-link refusal (error-states.md Ex-1 to
// Ex-9). Ex-4 has two codes, one per copy variant.
type ExcuseCode string

// The excuse refusal codes, each mapped to its error-states.md row by
// ExcuseError.ID and to its fixed copy by ExcuseError.Error.
const (
	ExcuseNotExcusable   ExcuseCode = "not-excusable"    // Ex-1
	ExcuseSurvivalLink   ExcuseCode = "survival-link"    // Ex-2
	ExcuseNoReason       ExcuseCode = "no-reason"        // Ex-3
	ExcuseMalformed      ExcuseCode = "malformed"        // Ex-4, no colon or an empty link
	ExcuseEmptyReason    ExcuseCode = "empty-reason"     // Ex-4, an empty reason
	ExcuseReasonWithoutE ExcuseCode = "reason-without-e" // Ex-5
	ExcuseUnknownLink    ExcuseCode = "unknown-link"     // Ex-6
	ExcuseDuplicate      ExcuseCode = "duplicate"        // Ex-7
	ExcuseBothStdin      ExcuseCode = "both-stdin"       // Ex-8
	ExcuseWithSkip       ExcuseCode = "with-skip"        // Ex-9
)

// ExcuseError is an excused-link refusal decided before any write
// (error-states.md Ex-1 to Ex-9). Error returns the fixed, non-shaming
// copy with its placeholders filled: Link is the link key, Value the
// malformed excuse as given, and Links the chain's link keys in chain
// order (for an unknown link).
type ExcuseError struct {
	Code  ExcuseCode
	Link  string
	Value string
	Links []string
}

// ID returns the error-states.md row the refusal belongs to ("Ex-1" …
// "Ex-9"), or "" for an unrecognized code.
func (e *ExcuseError) ID() string {
	switch e.Code {
	case ExcuseNotExcusable:
		return "Ex-1"
	case ExcuseSurvivalLink:
		return "Ex-2"
	case ExcuseNoReason:
		return "Ex-3"
	case ExcuseMalformed, ExcuseEmptyReason:
		return "Ex-4"
	case ExcuseReasonWithoutE:
		return "Ex-5"
	case ExcuseUnknownLink:
		return "Ex-6"
	case ExcuseDuplicate:
		return "Ex-7"
	case ExcuseBothStdin:
		return "Ex-8"
	case ExcuseWithSkip:
		return "Ex-9"
	default:
		return ""
	}
}

// Error returns the error-states.md copy for the refusal. Every variant
// ends with "Nothing was saved." because each is decided before any write.
func (e *ExcuseError) Error() string {
	switch e.Code {
	case ExcuseNotExcusable:
		return fmt.Sprintf(`"%s" isn't excusable — chain.json marks a link excusable with "excusable": true, `+
			`and that changes only at a Retro. Record it as x or f tonight. Nothing was saved.`, e.Link)
	case ExcuseSurvivalLink:
		return fmt.Sprintf(`"%s" is the survival link, so it can't be excused — the day counts on it. `+
			`Record it as d, f or x. Nothing was saved.`, e.Link)
	case ExcuseNoReason:
		return fmt.Sprintf(`"%s" is marked e (excused) but has no reason — add --excuse <link>:<reason>, `+
			`or a "<link>: <reason>" line in --excuse-file. Nothing was saved.`, e.Link)
	case ExcuseMalformed:
		return fmt.Sprintf(`--excuse wants <link>:<reason>, got "%s". Nothing was saved.`, e.Value)
	case ExcuseEmptyReason:
		return fmt.Sprintf(`the reason for "%s" is empty — an excuse needs a few words of why. Nothing was saved.`, e.Link)
	case ExcuseReasonWithoutE:
		return fmt.Sprintf(`there's a reason for "%s", but it isn't marked e — mark it e in the compact form, `+
			`or drop the reason. Nothing was saved.`, e.Link)
	case ExcuseUnknownLink:
		return fmt.Sprintf(`this chain has no link named "%s" — its links are %s. Nothing was saved.`,
			e.Link, strings.Join(e.Links, ", "))
	case ExcuseDuplicate:
		return fmt.Sprintf(`"%s" has more than one reason — give one reason per link across --excuse `+
			`and --excuse-file. Nothing was saved.`, e.Link)
	case ExcuseBothStdin:
		return `--journal-file - and --excuse-file - can't both read stdin — put one of them in a file. Nothing was saved.`
	case ExcuseWithSkip:
		return `--excuse has no meaning with skip — a recorded miss has no link states to excuse. Nothing was saved.`
	default:
		return "the excuse could not be recorded. Nothing was saved."
	}
}

// ParseExcuseSpec parses one excuse, "<link>:<reason>", from source
// (engine-module.md §"Excused links"). It splits on the first ":", so a
// reason may itself hold a colon; both halves are trimmed, and both must be
// non-empty. A value with no colon or an empty link, and an empty reason,
// are refused (Ex-4).
func ParseExcuseSpec(s, source string) (ExcuseSpec, error) {
	link, reason, ok := strings.Cut(s, ":")
	link = strings.TrimSpace(link)
	if !ok || link == "" {
		return ExcuseSpec{}, &ExcuseError{Code: ExcuseMalformed, Value: s}
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ExcuseSpec{}, &ExcuseError{Code: ExcuseEmptyReason, Link: link}
	}
	return ExcuseSpec{Link: link, Reason: reason, Source: source}, nil
}

// ParseExcuseFile parses an --excuse-file body: one "link: reason" per
// line, each split by ParseExcuseSpec's rules. Blank lines are skipped and
// a trailing carriage return is dropped with the surrounding whitespace.
// The first malformed line refuses the whole file (Ex-4), quoting the
// trimmed line.
func ParseExcuseFile(body string) ([]ExcuseSpec, error) {
	var specs []ExcuseSpec
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		spec, err := ParseExcuseSpec(line, ExcuseSourceFile)
		if err != nil {
			return nil, err
		}
		specs = append(specs, spec)
	}
	return specs, nil
}

// ResolveExcuses decides whether a close-out's excused links and the
// excuses given for them agree with the chain, before anything is written
// (engine-module.md §"Excused links"). links is the parsed link-state map
// (ParseCompact's output) and specs every excuse from --excuse and
// --excuse-file. It returns the reasons keyed by link — nil when no link is
// excused — or the first refusal as an *ExcuseError, checking in this order
// and in chain order within each step:
//
//  1. a malformed excuse — an empty link or reason (Ex-4);
//  2. an excuse naming a link the chain does not have (Ex-6);
//  3. the same link given more than one reason (Ex-7);
//  4. e on the survival link (Ex-2);
//  5. e on a link the chain does not mark excusable (Ex-1);
//  6. a reason for a link not marked e (Ex-5);
//  7. e with no reason (Ex-3).
//
// Reasons are stored trimmed and otherwise verbatim. No link key is
// hardcoded: every rule reads the chain as it stands at write time.
func ResolveExcuses(chain ChainConfig, links map[string]string, specs []ExcuseSpec) (map[string]string, error) {
	keys := chain.LinkKeys()
	reasons, err := groupExcuseSpecs(keys, specs)
	if err != nil {
		return nil, err
	}
	if err := checkExcusedStates(chain, keys, links, reasons); err != nil {
		return nil, err
	}
	var out map[string]string
	for _, k := range keys { // 7. an e without a reason
		if links[k] != StatusExcused {
			continue
		}
		if len(reasons[k]) == 0 {
			return nil, &ExcuseError{Code: ExcuseNoReason, Link: k}
		}
		if out == nil {
			out = make(map[string]string)
		}
		out[k] = reasons[k][0]
	}
	return out, nil
}

// groupExcuseSpecs runs ResolveExcuses' spec-only steps — malformed (1),
// unknown link (2), the same link twice (3) — and returns the trimmed
// reasons grouped by link.
func groupExcuseSpecs(keys []string, specs []ExcuseSpec) (map[string][]string, error) {
	ordered := orderSpecs(keys, specs)
	for _, sp := range ordered { // 1. malformed
		if sp.Link == "" {
			return nil, &ExcuseError{Code: ExcuseMalformed, Value: sp.Link + ":" + sp.Reason}
		}
		if sp.Reason == "" {
			return nil, &ExcuseError{Code: ExcuseEmptyReason, Link: sp.Link}
		}
	}
	reasons := make(map[string][]string, len(ordered))
	for _, sp := range ordered { // 2. unknown link
		if !slices.Contains(keys, sp.Link) {
			return nil, &ExcuseError{Code: ExcuseUnknownLink, Link: sp.Link, Links: keys}
		}
		reasons[sp.Link] = append(reasons[sp.Link], sp.Reason)
	}
	for _, k := range keys { // 3. the same link twice
		if len(reasons[k]) > 1 {
			return nil, &ExcuseError{Code: ExcuseDuplicate, Link: k}
		}
	}
	return reasons, nil
}

// checkExcusedStates runs ResolveExcuses' state steps — e on the survival
// link (4), e on a link not marked excusable (5), a reason without an e (6).
func checkExcusedStates(chain ChainConfig, keys []string, links map[string]string, reasons map[string][]string) error {
	if links[chain.SurvivalLink] == StatusExcused { // 4. the survival link
		return &ExcuseError{Code: ExcuseSurvivalLink, Link: chain.SurvivalLink}
	}
	for _, k := range keys { // 5. a link not marked excusable
		if links[k] == StatusExcused && !chain.LinkExcusable(k) {
			return &ExcuseError{Code: ExcuseNotExcusable, Link: k}
		}
	}
	for _, k := range keys { // 6. a reason without an e
		if len(reasons[k]) > 0 && links[k] != StatusExcused {
			return &ExcuseError{Code: ExcuseReasonWithoutE, Link: k}
		}
	}
	return nil
}

// orderSpecs returns the specs trimmed and stably sorted into chain order;
// specs naming a link the chain does not have keep their given order after
// the chain's links.
func orderSpecs(keys []string, specs []ExcuseSpec) []ExcuseSpec {
	out := make([]ExcuseSpec, len(specs))
	for i, sp := range specs {
		out[i] = ExcuseSpec{Link: strings.TrimSpace(sp.Link), Reason: strings.TrimSpace(sp.Reason), Source: sp.Source}
	}
	pos := func(link string) int {
		if i := slices.Index(keys, link); i >= 0 {
			return i
		}
		return len(keys)
	}
	slices.SortStableFunc(out, func(a, b ExcuseSpec) int { return pos(a.Link) - pos(b.Link) })
	return out
}

// CorrectionExcusesCause names why a correction's links and excuses
// disagree (error-states.md Ex-12). Every cause shares the one fixed copy;
// the cause is for diagnostics and tests.
type CorrectionExcusesCause string

// The Ex-12 causes, in the order ValidateCorrectionExcuses checks them.
const (
	// CorrectionExcusesWithoutLinks: excuses named without links.
	CorrectionExcusesWithoutLinks CorrectionExcusesCause = "excuses-without-links"
	// CorrectionExcusesIllTyped: excuses is not a map of link key to reason.
	CorrectionExcusesIllTyped CorrectionExcusesCause = "excuses-ill-typed"
	// CorrectionExcusedWithoutReason: an excused link has no reason.
	CorrectionExcusedWithoutReason CorrectionExcusesCause = "excused-without-reason"
	// CorrectionReasonWithoutExcused: a reason names a link that is not
	// excused.
	CorrectionReasonWithoutExcused CorrectionExcusesCause = "reason-without-excused"
	// CorrectionEmptyReason: an excused link's reason is empty.
	CorrectionEmptyReason CorrectionExcusesCause = "empty-reason"
)

// CorrectionExcusesError is the refusal for a day-record correction whose
// links and excuses disagree (error-states.md Ex-12). The storage op that
// appends corrections returns it before the file is touched. Link names the
// link the cause is about, when one applies.
type CorrectionExcusesError struct {
	Cause CorrectionExcusesCause
	Link  string
}

// ID returns the error-states.md row, "Ex-12".
func (e *CorrectionExcusesError) ID() string { return "Ex-12" }

// Error returns the Ex-12 copy, the same for every cause.
func (e *CorrectionExcusesError) Error() string {
	return "a correction's links and excuses disagree — every excused link needs one reason, " +
		"and every reason needs an excused link; the correction was not written."
}

// ValidateCorrectionExcuses checks that a correction keeps a day record's
// links and excuses consistent (engine-module.md §corrections[]: "excuses
// folds with links"). A correction naming neither is legal. excuses is
// legal only alongside links; the links it names that are excused must be
// exactly the keys of excuses, and every reason must be non-empty. The
// first broken rule is returned as a *CorrectionExcusesError, checking in
// this order and in sorted key order within each step: excuses without
// links, an ill-typed excuses, an excused link with no reason, a reason for
// a link that is not excused, an empty reason.
//
// Values may be Go-native (built in-process) or JSON-decoded, as in the
// fold. A links value that is not a map of strings is not this check's
// concern (the fold ignores it); it is read as excusing no link.
func ValidateCorrectionExcuses(c Correction) error {
	rawLinks, hasLinks := c.Fields[foldLinks]
	rawExcuses, hasExcuses := c.Fields[foldExcuses]
	if !hasLinks && !hasExcuses {
		return nil
	}
	if !hasLinks {
		return &CorrectionExcusesError{Cause: CorrectionExcusesWithoutLinks}
	}
	links, _ := toStringMap(rawLinks)
	excuses := map[string]string{}
	if hasExcuses {
		m, ok := toStringMap(rawExcuses)
		if !ok {
			return &CorrectionExcusesError{Cause: CorrectionExcusesIllTyped}
		}
		excuses = m
	}
	for _, k := range slices.Sorted(maps.Keys(links)) {
		if links[k] != StatusExcused {
			continue
		}
		if _, ok := excuses[k]; !ok {
			return &CorrectionExcusesError{Cause: CorrectionExcusedWithoutReason, Link: k}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(excuses)) {
		if links[k] != StatusExcused {
			return &CorrectionExcusesError{Cause: CorrectionReasonWithoutExcused, Link: k}
		}
		if strings.TrimSpace(excuses[k]) == "" {
			return &CorrectionExcusesError{Cause: CorrectionEmptyReason, Link: k}
		}
	}
	return nil
}

// AmendExcuseCause names why a `closeout amend --excuse` cannot apply
// (error-states.md Ex-10). Each cause has its own fixed copy.
type AmendExcuseCause string

// The Ex-10 causes. A non-excusable link and the survival link are refused
// with the Ex-1 / Ex-2 copy (an *ExcuseError), not with one of these.
const (
	// AmendDoneOrFloor: the link was done or floor that day.
	AmendDoneOrFloor AmendExcuseCause = "done-or-floor"
	// AmendAlreadyExcused: the link is already excused that day.
	AmendAlreadyExcused AmendExcuseCause = "already-excused"
	// AmendNoState: the day has no recorded state for the link.
	AmendNoState AmendExcuseCause = "no-state"
	// AmendSkipRecord: the day is a recorded miss with no link states.
	AmendSkipRecord AmendExcuseCause = "skip-record"
	// AmendOutsideWindow: the day is outside the amend window.
	AmendOutsideWindow AmendExcuseCause = "outside-window"
	// AmendNoSource: none of --journal-file, --excuse or --excuse-file was
	// given (or --day is missing alongside an excuse).
	AmendNoSource AmendExcuseCause = "no-source"
)

// AmendExcuseError is a `closeout amend` refusal decided before any write
// (error-states.md Ex-10): a sealed day accepts one link-state change only,
// skipped → excused, within the amend window. Link is the link key, Date the
// day's logical date, State the link's recorded state (done or floor) and
// Window the amend window in days, each only where its cause uses it.
type AmendExcuseError struct {
	Cause  AmendExcuseCause
	Link   string
	Date   string
	State  string
	Window int
}

// ID returns the error-states.md row, "Ex-10".
func (e *AmendExcuseError) ID() string { return "Ex-10" }

// Error returns the Ex-10 copy for the cause. Every variant ends with
// "Nothing was saved." because each is decided before any write.
func (e *AmendExcuseError) Error() string {
	switch e.Cause {
	case AmendDoneOrFloor:
		return fmt.Sprintf(`"%s" was %s on %s, and done and floor stay as recorded — only a skipped link `+
			`can become excused. Nothing was saved.`, e.Link, e.State, e.Date)
	case AmendAlreadyExcused:
		return fmt.Sprintf(`"%s" is already excused on %s. Nothing was saved.`, e.Link, e.Date)
	case AmendNoState:
		return fmt.Sprintf(`%s has no recorded state for "%s". Nothing was saved.`, e.Date, e.Link)
	case AmendSkipRecord:
		return fmt.Sprintf(`%s is a recorded miss with no link states to excuse. Nothing was saved.`, e.Date)
	case AmendOutsideWindow:
		return fmt.Sprintf(`%s is outside the amend window (%d days) — the record stands; the Retro can `+
			`annotate context. Nothing was saved.`, e.Date, e.Window)
	case AmendNoSource:
		return `lucid closeout amend: give --journal-file, --excuse or --excuse-file, with --day. Nothing was saved.`
	default:
		return "the amend could not be applied. Nothing was saved."
	}
}
