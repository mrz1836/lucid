package validate

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/engine"
)

// chainFixture returns a full synthetic chain.json as a JSON-ready map: read
// (the survival link), stretch and lights-out, no excused-link field
// anywhere. Tests mutate it, then render it with chainBytes.
func chainFixture() map[string]any {
	return map[string]any{
		"version":              1,
		"chain_id":             "night_chain",
		"label":                "Read. Stretch. Lights out.",
		"bell_time":            "19:00",
		"rollover":             "04:00",
		"backfill_window_days": 7,
		"links": []any{
			map[string]any{"key": "read", "name": "Read in bed", "floor": "one page"},
			map[string]any{"key": "stretch", "name": "Stretch", "floor": "one stretch"},
			map[string]any{"key": "lights-out", "name": "Lights out", "floor": "lights off by midnight"},
		},
		"survival_link":         "read",
		"chain_start":           nil,
		"footprint_cap_minutes": 30,
		"slo":                   map[string]any{"isolated_miss_budget_per_30d": 4, "gate_threshold": 0.85, "gates": []int{30, 60, 90}},
		"bell":                  map[string]any{"enabled": true},
		"escalation":            map[string]any{"l1_enabled": true, "l2_enabled": false, "tripwire_time": "06:00"},
		"away_mode":             nil,
		"profiles": map[string]any{
			"nights": map[string]any{"bell_time": "08:30", "tripwire_time": "17:00", "rollover": "12:00"},
		},
	}
}

// fixtureLink returns the i-th link object of a chain fixture for mutation.
func fixtureLink(m map[string]any, i int) map[string]any {
	return m["links"].([]any)[i].(map[string]any) //nolint:forcetypeassert // test fixture built above
}

// chainBytes renders a chain fixture as chain.json bytes.
func chainBytes(t *testing.T, m map[string]any) []byte {
	t.Helper()
	b, err := json.MarshalIndent(m, "", "  ")
	require.NoError(t, err)
	return b
}

// chainFindings runs the chain check over raw and asserts every finding is
// a chain finding against engine/chain.json.
func chainFindings(t *testing.T, raw []byte) []Finding {
	t.Helper()
	found := CheckChainFile(&fakeLedger{chainRaw: raw})
	for _, f := range found {
		assert.Equal(t, CheckChain, f.Check)
		assert.Equal(t, "engine/chain.json", f.Path)
		assert.Zero(t, f.Line)
	}
	return found
}

// ruleMessages renders findings as "severity rule: message" lines.
func ruleMessages(found []Finding) []string {
	out := make([]string, 0, len(found))
	for _, f := range found {
		out = append(out, string(f.Severity)+" "+f.Rule+": "+f.Message)
	}
	return out
}

func TestCheckChainFile(t *testing.T) {
	t.Run("clean", func(t *testing.T) {
		m := chainFixture()
		fixtureLink(m, 1)["excusable"] = true
		fixtureLink(m, 2)["excusable"] = false
		m["excuse_budget"] = map[string]any{"per_link": 2, "window_days": 30}
		assert.Empty(t, chainFindings(t, chainBytes(t, m)))

		// The scaffolded default chain is clean too.
		def, err := json.MarshalIndent(engine.DefaultChain(), "", "  ")
		require.NoError(t, err)
		assert.Empty(t, chainFindings(t, def))
	})

	t.Run("missing_is_clean", func(t *testing.T) {
		assert.Empty(t, CheckChainFile(&fakeLedger{}))
	})

	t.Run("unknown_field_warns", func(t *testing.T) {
		m := chainFixture()
		m["theme"] = "blue"
		fixtureLink(m, 1)["excusible"] = true
		m["slo"].(map[string]any)["extra"] = 1                                          //nolint:forcetypeassert // fixture built above
		m["profiles"].(map[string]any)["nights"].(map[string]any)["bel_time"] = "08:30" //nolint:forcetypeassert // fixture built above
		m["excuse_budget"] = map[string]any{"per_link": 2, "window_days": 30, "grace": 1}

		found := chainFindings(t, chainBytes(t, m))
		assert.Equal(t, []string{
			"warn chain-unknown-field: excuse_budget.grace is not a chain.json field, so the loader ignores it",
			"warn chain-unknown-field: links[1].excusible is not a chain.json field, so the loader ignores it",
			"warn chain-unknown-field: profiles.nights.bel_time is not a chain.json field, so the loader ignores it",
			"warn chain-unknown-field: slo.extra is not a chain.json field, so the loader ignores it",
			"warn chain-unknown-field: theme is not a chain.json field, so the loader ignores it",
		}, ruleMessages(found))
		assert.True(t, Report{Findings: found}.OK(), "a warning never fails the sweep")
	})

	t.Run("case_insensitive_key_is_known", func(t *testing.T) {
		m := chainFixture()
		delete(m, "label")
		m["Label"] = "Read. Stretch. Lights out." // the loader reads it into label
		assert.Empty(t, chainFindings(t, chainBytes(t, m)))
	})

	t.Run("survival_link_names_no_link", func(t *testing.T) {
		m := chainFixture()
		m["survival_link"] = "journal"
		assert.Equal(t, []string{
			`error chain-survival-link: survival_link "journal" names no link in the chain — its links are read, stretch, lights-out`,
		}, ruleMessages(chainFindings(t, chainBytes(t, m))))

		m["links"] = []any{}
		assert.Equal(t, []string{
			`error chain-survival-link: survival_link "journal" names no link in the chain — the chain has no links`,
		}, ruleMessages(chainFindings(t, chainBytes(t, m))))
	})

	t.Run("duplicate_link_keys", func(t *testing.T) {
		m := chainFixture()
		fixtureLink(m, 2)["key"] = "stretch"
		assert.Equal(t, []string{
			`error chain-duplicate-link: links[1] and links[2] share the key "stretch" — each link needs its own key`,
		}, ruleMessages(chainFindings(t, chainBytes(t, m))))

		m["links"] = append(m["links"].([]any), map[string]any{"key": "stretch", "name": "Stretch", "floor": "one stretch"}) //nolint:forcetypeassert // fixture built above
		assert.Equal(t, []string{
			`error chain-duplicate-link: links[1], links[2] and links[3] share the key "stretch" — each link needs its own key`,
		}, ruleMessages(chainFindings(t, chainBytes(t, m))))
	})

	t.Run("survival_excusable", func(t *testing.T) {
		m := chainFixture()
		fixtureLink(m, 0)["excusable"] = true
		assert.Equal(t, []string{
			`error chain-survival-excusable: chain.json: "read" is the survival link and can never be excusable — remove "excusable": true from it at a Retro.`,
		}, ruleMessages(chainFindings(t, chainBytes(t, m))))
	})

	t.Run("excusable_not_boolean", func(t *testing.T) {
		m := chainFixture()
		fixtureLink(m, 1)["excusable"] = "yes"
		fixtureLink(m, 2)["excusable"] = nil
		found := chainFindings(t, chainBytes(t, m))
		assert.Equal(t, []string{
			`error chain-excusable-type: chain.json: link "stretch" has "excusable": "yes" — excusable must be true or false.`,
			`error chain-excusable-type: chain.json: link "lights-out" has "excusable": null — excusable must be true or false.`,
		}, ruleMessages(found))
		for _, f := range found {
			assert.NotContains(t, f.Message, "cannot unmarshal")
		}
	})

	t.Run("excuse_budget_invalid", func(t *testing.T) {
		m := chainFixture()
		m["excuse_budget"] = map[string]any{"per_link": 0}
		assert.Equal(t, []string{
			`error chain-excuse-budget: chain.json: excuse_budget.per_link must be a positive whole number.`,
			`error chain-excuse-budget: chain.json: excuse_budget.window_days must be a positive whole number.`,
		}, ruleMessages(chainFindings(t, chainBytes(t, m))))

		m["excuse_budget"] = map[string]any{"per_link": "2", "window_days": 30}
		assert.Equal(t, []string{
			`error chain-excuse-budget: chain.json: excuse_budget.per_link must be a positive whole number.`,
		}, ruleMessages(chainFindings(t, chainBytes(t, m))))
	})

	t.Run("unreadable", func(t *testing.T) {
		found := chainFindings(t, []byte(`{"links": [`))
		require.Len(t, found, 1)
		assert.Equal(t, SeverityError, found[0].Severity)
		assert.Equal(t, "chain-read", found[0].Rule)
		assert.Contains(t, found[0].Message, "chain.json is not valid JSON — ")

		m := chainFixture()
		m["bell_time"] = 5
		found = chainFindings(t, chainBytes(t, m))
		require.Len(t, found, 1)
		assert.Equal(t, "chain-read", found[0].Rule)
		assert.Contains(t, found[0].Message, "chain.json does not have the file's shape — ")

		found = CheckChainFile(&fakeLedger{chainErr: errors.New("storage: read chain.json: permission denied")})
		require.Len(t, found, 1)
		assert.Equal(t, "chain-read", found[0].Rule)
		assert.Equal(t, "chain.json could not be read — storage: read chain.json: permission denied", found[0].Message)
	})

	t.Run("runs_after_anchors", func(t *testing.T) {
		m := chainFixture()
		m["survival_link"] = "journal"
		rep, err := Run(Options{Ledger: &fakeLedger{chainRaw: chainBytes(t, m)}})
		require.NoError(t, err)
		assert.Equal(t, []string{CheckSchema, CheckPeopleRedirects, CheckAnchors, CheckChain, CheckNudges}, rep.Ran)
		assert.False(t, rep.OK())
		assert.Equal(t, 1, rep.Errors())
	})
}
