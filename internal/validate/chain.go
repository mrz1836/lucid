package validate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/storage"
)

// chainFilePath is the Ledger-relative path the chain check reports against.
const chainFilePath = "engine/chain.json"

// The chain sub-rules (engine-module.md §chain.json; the usage reference §validate).
// The three load-time rules reuse the engine's names
// (engine.ChainRuleSurvivalExcusable, engine.ChainRuleExcusableType,
// engine.ChainRuleExcuseBudget), so a load refusal and a validate finding
// name the same rule; the rest are hygiene the loader never enforces.
const (
	ruleChainRead          = "chain-read"
	ruleChainSurvivalLink  = "chain-survival-link"
	ruleChainDuplicateLink = "chain-duplicate-link"
	ruleChainUnknownField  = "chain-unknown-field"
)

// CheckChainFile validates the Engine's chain.json, read-only (the
// [CheckChain] gate; engine-module.md §chain.json). It reports, as errors,
// the excused-link rules loading enforces — the survival link marked
// excusable, an excusable that is not true or false, an excuse_budget field
// that is missing or not a positive whole number — each with the load
// refusal's own copy (error-states.md Ex-11), plus two the loader tolerates:
// a survival_link that names no link, and two links sharing a key. Every
// key the schema does not know is a warning, one per key path: the loader
// ignores it, so a typo silently does nothing.
//
// It never fails and never panics. A missing chain.json is clean — a Ledger
// whose Engine tree was never scaffolded has none — and a present file that
// cannot be read or is not valid JSON is one chain-read finding, with the
// checks that need its content skipped. Nothing is ever rewritten.
func CheckChainFile(src LedgerSource) []Finding {
	raw, err := src.ReadChainRawErr()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var s chainSweep
	if err != nil {
		s.add(SeverityError, ruleChainRead, "chain.json could not be read — %v", err)
		return s.findings
	}
	if _, perr := storage.ParseChainConfig(raw); perr != nil {
		var rule *engine.ChainRuleError
		if !errors.As(perr, &rule) {
			s.unreadable(perr)
			return s.findings
		}
	}
	rules, _ := storage.ChainRuleViolations(raw)
	for _, r := range rules {
		s.add(SeverityError, r.Rule, "%s", r.Msg)
	}
	s.checkLinkKeys(raw)
	for _, path := range unknownChainFields(raw) {
		s.add(SeverityWarn, ruleChainUnknownField,
			"%s is not a chain.json field, so the loader ignores it", path)
	}
	return s.findings
}

// chainSweep accumulates the chain check's findings.
type chainSweep struct {
	findings []Finding
}

// add records one finding against chain.json under rule.
func (s *chainSweep) add(sev Severity, rule, format string, args ...any) {
	s.findings = append(s.findings, Finding{
		Check:    CheckChain,
		Severity: sev,
		Path:     chainFilePath,
		Rule:     rule,
		Message:  fmt.Sprintf(format, args...),
	})
}

// unreadable records a present chain.json whose body the decode refused: not
// JSON at all, or not the file's shape.
func (s *chainSweep) unreadable(err error) {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntaxErr):
		s.add(SeverityError, ruleChainRead, "chain.json is not valid JSON — %v", syntaxErr)
	case errors.As(err, &typeErr):
		s.add(SeverityError, ruleChainRead, "chain.json does not have the file's shape — %v", typeErr)
	default:
		s.add(SeverityError, ruleChainRead, "chain.json could not be parsed — %v", err)
	}
}

// chainKeyShape is the slice of chain.json the key checks read: each link's
// key and the survival link. Decoding it the way the loader does keeps the
// checks in step with what the Engine reads (field names match
// case-insensitively; unknown fields are ignored).
type chainKeyShape struct {
	Links []struct {
		Key string `json:"key"`
	} `json:"links"`
	SurvivalLink string `json:"survival_link"`
}

// checkLinkKeys reports links that share a key and a survival_link that names
// no link. A links array the loader could not read is skipped — the load
// refusal is the finding that matters there.
func (s *chainSweep) checkLinkKeys(raw []byte) {
	var shape chainKeyShape
	if err := json.Unmarshal(raw, &shape); err != nil {
		return
	}
	keys := make([]string, 0, len(shape.Links))
	at := map[string][]int{}
	for i, l := range shape.Links {
		if _, seen := at[l.Key]; !seen {
			keys = append(keys, l.Key)
		}
		at[l.Key] = append(at[l.Key], i)
	}
	for _, k := range keys {
		if idx := at[k]; len(idx) > 1 {
			s.add(SeverityError, ruleChainDuplicateLink,
				"%s share the key %q — each link needs its own key", linkPositions(idx), k)
		}
	}
	if _, ok := at[shape.SurvivalLink]; !ok {
		where := "the chain has no links"
		if len(keys) > 0 {
			where = "its links are " + strings.Join(keys, ", ")
		}
		s.add(SeverityError, ruleChainSurvivalLink,
			"survival_link %q names no link in the chain — %s", shape.SurvivalLink, where)
	}
}

// linkPositions renders link indices as "links[0] and links[2]" (or
// "links[0], links[1] and links[2]").
func linkPositions(idx []int) string {
	parts := make([]string, len(idx))
	for i, n := range idx {
		parts[i] = fmt.Sprintf("links[%d]", n)
	}
	last := len(parts) - 1
	return strings.Join(parts[:last], ", ") + " and " + parts[last]
}

// unknownChainFields returns every key path in raw that the chain.json schema
// (engine.ChainConfig) does not name, in a stable order: object keys sorted,
// array elements in order. Paths read like "excusible",
// "links[1].excusible" or "profiles.nights.bel_time". A key matching a
// field case-insensitively is known — the loader reads it — and a value of
// the wrong type is not walked; a scalar has no keys to check.
func unknownChainFields(raw []byte) []string {
	var out []string
	walkUnknownFields(raw, reflect.TypeFor[engine.ChainConfig](), "", &out)
	return out
}

// walkUnknownFields walks one raw JSON value against the Go type it decodes
// into, appending each unknown object key's path to out.
func walkUnknownFields(raw json.RawMessage, t reflect.Type, path string, out *[]string) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() { //nolint:exhaustive // only containers have keys to check; every scalar kind is a leaf
	case reflect.Struct:
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			return
		}
		fields := jsonFields(t)
		for _, k := range slices.Sorted(maps.Keys(obj)) {
			ft, ok := matchField(fields, k)
			if !ok {
				*out = append(*out, joinPath(path, k))
				continue
			}
			walkUnknownFields(obj[k], ft, joinPath(path, k), out)
		}
	case reflect.Slice, reflect.Array:
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return
		}
		for i, item := range items {
			walkUnknownFields(item, t.Elem(), fmt.Sprintf("%s[%d]", path, i), out)
		}
	case reflect.Map:
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			return
		}
		for _, k := range slices.Sorted(maps.Keys(obj)) {
			walkUnknownFields(obj[k], t.Elem(), joinPath(path, k), out)
		}
	}
}

// jsonFields maps each exported field's JSON name to its type.
func jsonFields(t reflect.Type) map[string]reflect.Type {
	fields := make(map[string]reflect.Type, t.NumField())
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		fields[name] = f.Type
	}
	return fields
}

// matchField finds the field a JSON key decodes into, as encoding/json
// matches it: an exact name first, otherwise a case-insensitive one.
func matchField(fields map[string]reflect.Type, key string) (reflect.Type, bool) {
	if t, ok := fields[key]; ok {
		return t, true
	}
	for name, t := range fields {
		if strings.EqualFold(name, key) {
			return t, true
		}
	}
	return nil, false
}

// joinPath appends an object key to a key path.
func joinPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}
