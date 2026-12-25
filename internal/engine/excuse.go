package engine

import (
	"fmt"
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
