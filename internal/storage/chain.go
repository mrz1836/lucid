package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/mrz1836/lucid/internal/engine"
)

// chain.json field names the excused-link pre-pass reads from the raw file.
// They mirror the engine.ChainConfig / engine.Link / engine.ExcuseBudget json
// tags.
const (
	chainFieldLinks        = "links"
	chainFieldKey          = "key"
	chainFieldExcusable    = "excusable"
	chainFieldSurvivalLink = "survival_link"
	chainFieldExcuseBudget = "excuse_budget"
)

// ParseChainConfig decodes a chain.json body (engine-module.md §chain.json),
// enforcing the excused-link load rules with their fixed copy
// (error-states.md Ex-11). It runs in three steps:
//
//  1. a raw pre-pass over the new fields: each link's excusable must be
//     true or false (null, a string, a number are refused, naming the
//     link), the survival link must not be excusable, and an excuse_budget
//     must be an object whose per_link and window_days are positive whole
//     numbers;
//  2. the lenient decode — unknown fields are still ignored, so a chain
//     that loads today still loads;
//  3. engine.ChainConfig.ValidateExcuses, the same rules on the decoded
//     chain.
//
// A broken excused-link rule is returned as the *engine.ChainRuleError
// itself, so its Error is exactly the Ex-11 copy and never raw decode text.
// A body that is not JSON, or whose other fields do not fit the schema,
// fails the decode exactly as before.
func ParseChainConfig(raw []byte) (engine.ChainConfig, error) {
	if rules, ok := ChainRuleViolations(raw); ok && len(rules) > 0 {
		return engine.ChainConfig{}, rules[0]
	}
	var c engine.ChainConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return engine.ChainConfig{}, err
	}
	if err := c.ValidateExcuses(); err != nil {
		return engine.ChainConfig{}, err
	}
	return c, nil
}

// ChainRuleViolations returns every excused-link load rule a chain.json body
// breaks (error-states.md Ex-11), in check order: each link's excusable type
// in chain order, then the survival link marked excusable, then the
// excuse_budget fields (per_link before window_days). ParseChainConfig
// refuses on the first; `lucid validate` reports them all. ok is false when
// the body is not a JSON object, which leaves the decode to report it; the
// rules read nothing else, so any other shape defect is the decode's to
// report too.
func ChainRuleViolations(raw []byte) (rules []*engine.ChainRuleError, ok bool) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil || top == nil {
		return nil, false
	}
	survival := rawString(top, chainFieldSurvivalLink)
	var survivalExcusable *engine.ChainRuleError
	for i, link := range rawLinkObjects(top) {
		key := rawString(link, chainFieldKey)
		name := key
		if name == "" {
			name = fmt.Sprintf("links[%d]", i)
		}
		v, present := lookupField(link, chainFieldExcusable)
		if !present {
			continue
		}
		switch strings.TrimSpace(string(v)) {
		case "true":
			if key != "" && key == survival && survivalExcusable == nil {
				survivalExcusable = engine.NewSurvivalExcusableError(key)
			}
		case "false":
		default:
			rules = append(rules, engine.NewExcusableTypeError(name, compactRaw(v)))
		}
	}
	if survivalExcusable != nil {
		rules = append(rules, survivalExcusable)
	}
	return append(rules, excuseBudgetViolations(top)...), true
}

// excuseBudgetViolations checks the raw excuse_budget. Absent or null means
// off (a nil budget, as the decode reads it). Anything else must be an
// object whose two fields are each a positive whole number written as an
// integer that fits an int — so the decode never meets a value it would
// refuse with raw decode text. A budget that is not an object names
// per_link, the first field it lacks.
func excuseBudgetViolations(top map[string]json.RawMessage) []*engine.ChainRuleError {
	v, present := lookupField(top, chainFieldExcuseBudget)
	if !present || isJSONNull(v) {
		return nil
	}
	var budget map[string]json.RawMessage
	if err := json.Unmarshal(v, &budget); err != nil || budget == nil {
		return []*engine.ChainRuleError{engine.NewExcuseBudgetError(engine.ExcuseBudgetFieldPerLink)}
	}
	var out []*engine.ChainRuleError
	for _, field := range []string{engine.ExcuseBudgetFieldPerLink, engine.ExcuseBudgetFieldWindowDays} {
		fv, ok := lookupField(budget, field)
		if !ok || !positiveWholeNumber(fv) {
			out = append(out, engine.NewExcuseBudgetError(field))
		}
	}
	return out
}

// positiveWholeNumber reports whether a raw JSON value is an integer literal
// greater than zero that fits an int.
func positiveWholeNumber(v json.RawMessage) bool {
	n, err := strconv.ParseInt(strings.TrimSpace(string(v)), 10, strconv.IntSize)
	return err == nil && n > 0
}

// rawLinkObjects returns the raw link objects of chain.json's links array,
// in chain order. A links value that is not an array of objects yields
// what it can (nothing, for a non-array); the decode reports the shape.
func rawLinkObjects(top map[string]json.RawMessage) []map[string]json.RawMessage {
	v, ok := lookupField(top, chainFieldLinks)
	if !ok {
		return nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(v, &items); err != nil {
		return nil
	}
	out := make([]map[string]json.RawMessage, 0, len(items))
	for _, item := range items {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(item, &obj); err != nil {
			obj = nil
		}
		out = append(out, obj)
	}
	return out
}

// rawString returns the string value of a field of a raw object, or "" when
// it is absent or not a string.
func rawString(obj map[string]json.RawMessage, name string) string {
	v, ok := lookupField(obj, name)
	if !ok {
		return ""
	}
	var s string
	if err := json.Unmarshal(v, &s); err != nil {
		return ""
	}
	return s
}

// lookupField finds a field in a raw JSON object the way encoding/json
// matches it to a struct field: an exact key first, otherwise a
// case-insensitive one (the first in sorted key order, so the choice is
// deterministic). It keeps the pre-pass in step with what the decode will
// actually read.
func lookupField(obj map[string]json.RawMessage, name string) (json.RawMessage, bool) {
	if v, ok := obj[name]; ok {
		return v, true
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if strings.EqualFold(k, name) {
			return obj[k], true
		}
	}
	return nil, false
}

// isJSONNull reports whether a raw JSON value is the literal null.
func isJSONNull(v json.RawMessage) bool { return strings.TrimSpace(string(v)) == "null" }

// compactRaw renders a raw JSON value on one line, as the Ex-11 copy quotes
// it ("yes", 1, null).
func compactRaw(v json.RawMessage) string {
	var buf bytes.Buffer
	if err := json.Compact(&buf, v); err != nil {
		return strings.TrimSpace(string(v))
	}
	return buf.String()
}

// ReadChainRaw returns chain.json's bytes as written, for the read-only
// `lucid validate` chain check. A missing file is an error wrapping
// fs.ErrNotExist.
func (a *Adapter) ReadChainRaw() ([]byte, error) {
	b, err := os.ReadFile(a.chainPath())
	if err != nil {
		return nil, fmt.Errorf("storage: read chain.json: %w", err)
	}
	return b, nil
}
