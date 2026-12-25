package engine

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// excuseChain is the synthetic excused-link chain the docs use: read is the
// survival link, stretch is excusable, lights-out is not.
func excuseChain() ChainConfig {
	c := DefaultChain()
	c.Links = []Link{
		{Key: "read", Name: "Read in bed", Floor: "one page"},
		{Key: "stretch", Name: "Stretch", Floor: "one stretch", Excusable: true},
		{Key: "lights-out", Name: "Lights out", Floor: "lights off by midnight"},
	}
	c.SurvivalLink = "read"
	return c
}

// chainRule unwraps err into a *ChainRuleError, failing the test otherwise.
func chainRule(t *testing.T, err error) *ChainRuleError {
	t.Helper()
	var cre *ChainRuleError
	require.ErrorAs(t, err, &cre)
	return cre
}

// TestChainExcusableDefaults: excusable is opt-in. An absent field reads as
// false, an explicit false re-marshals as absent, and the scaffolded default
// chain marshals with neither new field, so it is byte-identical to the
// chain.json written before the fields existed.
func TestChainExcusableDefaults(t *testing.T) {
	t.Run("absent_reads_false", func(t *testing.T) {
		var c ChainConfig
		require.NoError(t, json.Unmarshal([]byte(`{
			"links": [{"key": "read", "name": "Read", "floor": "one page"}],
			"survival_link": "read"
		}`), &c))
		require.Len(t, c.Links, 1)
		assert.False(t, c.Links[0].Excusable)
		assert.Nil(t, c.ExcuseBudget)
		require.NoError(t, c.ValidateExcuses())
	})

	t.Run("default_marshal_unchanged", func(t *testing.T) {
		def := DefaultChain()
		for _, l := range def.Links {
			assert.Falsef(t, l.Excusable, "default link %q must not be excusable", l.Key)
		}
		assert.Nil(t, def.ExcuseBudget)
		b, err := json.Marshal(def)
		require.NoError(t, err)
		assert.NotContains(t, string(b), "excusable")
		assert.NotContains(t, string(b), "excuse_budget")
	})

	t.Run("explicit_false_marshals_as_absent", func(t *testing.T) {
		withFalse := []byte(`{"key":"stretch","name":"Stretch","floor":"one stretch","excusable":false}`)
		var l Link
		require.NoError(t, json.Unmarshal(withFalse, &l))
		out, err := json.Marshal(l)
		require.NoError(t, err)
		assert.JSONEq(t, `{"key":"stretch","name":"Stretch","floor":"one stretch"}`, string(out))
		assert.NotContains(t, string(out), "excusable")
	})

	t.Run("true_and_budget_round_trip", func(t *testing.T) {
		c := excuseChain()
		c.ExcuseBudget = &ExcuseBudget{PerLink: 2, WindowDays: 30}
		b, err := json.Marshal(c)
		require.NoError(t, err)
		assert.Contains(t, string(b), `"excusable":true`)
		assert.Contains(t, string(b), `"excuse_budget":{"per_link":2,"window_days":30}`)
		var back ChainConfig
		require.NoError(t, json.Unmarshal(b, &back))
		assert.Equal(t, c.Links, back.Links)
		assert.Equal(t, c.ExcuseBudget, back.ExcuseBudget)
	})

	cases := []struct {
		name  string
		chain func() ChainConfig
		key   string
		want  bool
	}{
		{"excusable_link", excuseChain, "stretch", true},
		{"absent_field_link", excuseChain, "lights-out", false},
		{"survival_link", excuseChain, "read", false},
		{"unknown_link", excuseChain, "nap", false},
		{"survival_marked_excusable_still_false", func() ChainConfig {
			c := excuseChain()
			c.Links[0].Excusable = true
			return c
		}, "read", false},
		{"default_chain_link", DefaultChain, "dock", false},
	}
	for _, tc := range cases {
		t.Run("link_excusable/"+tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.chain().LinkExcusable(tc.key))
		})
	}
}

// TestValidateChainExcuses: the survival link can never be excusable, and
// the refusal carries the Ex-11 copy, not a decode error.
func TestValidateChainExcuses(t *testing.T) {
	cases := []struct {
		name     string
		chain    func() ChainConfig
		wantRule string
		wantLink string
		wantMsg  string
	}{
		{name: "default_chain_passes", chain: DefaultChain},
		{name: "excusable_non_survival_passes", chain: excuseChain},
		{name: "every_non_survival_excusable_passes", chain: func() ChainConfig {
			c := excuseChain()
			c.Links[2].Excusable = true
			return c
		}},
		{
			name: "survival_excusable_refused",
			chain: func() ChainConfig {
				c := excuseChain()
				c.Links[0].Excusable = true
				return c
			},
			wantRule: ChainRuleSurvivalExcusable,
			wantLink: "read",
			wantMsg: `chain.json: "read" is the survival link and can never be excusable — ` +
				`remove "excusable": true from it at a Retro.`,
		},
		{
			name: "survival_in_last_position_refused",
			chain: func() ChainConfig {
				c := excuseChain()
				c.SurvivalLink = "lights-out"
				c.Links[2].Excusable = true
				return c
			},
			wantRule: ChainRuleSurvivalExcusable,
			wantLink: "lights-out",
			wantMsg: `chain.json: "lights-out" is the survival link and can never be excusable — ` +
				`remove "excusable": true from it at a Retro.`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.chain().ValidateExcuses()
			if tc.wantRule == "" {
				require.NoError(t, err)
				return
			}
			cre := chainRule(t, err)
			assert.Equal(t, tc.wantRule, cre.Rule)
			assert.Equal(t, tc.wantLink, cre.Link)
			assert.Equal(t, tc.wantMsg, cre.Error())
			assert.NotContains(t, cre.Error(), "unmarshal")
		})
	}

	t.Run("excusable_type_copy", func(t *testing.T) {
		cre := NewExcusableTypeError("stretch", `"yes"`)
		assert.Equal(t, ChainRuleExcusableType, cre.Rule)
		assert.Equal(t, "stretch", cre.Link)
		assert.Equal(t, `chain.json: link "stretch" has "excusable": "yes" — excusable must be true or false.`, cre.Error())
	})
}

// TestExcuseBudgetValidation: excuse_budget is optional (nil is off); when
// present both fields must be positive whole numbers, per_link checked
// first.
func TestExcuseBudgetValidation(t *testing.T) {
	cases := []struct {
		name      string
		budget    *ExcuseBudget
		wantField string
	}{
		{name: "nil_is_off", budget: nil},
		{name: "valid_budget", budget: &ExcuseBudget{PerLink: 2, WindowDays: 30}},
		{name: "minimum_values", budget: &ExcuseBudget{PerLink: 1, WindowDays: 1}},
		{name: "zero_per_link", budget: &ExcuseBudget{PerLink: 0, WindowDays: 30}, wantField: ExcuseBudgetFieldPerLink},
		{name: "negative_per_link", budget: &ExcuseBudget{PerLink: -1, WindowDays: 30}, wantField: ExcuseBudgetFieldPerLink},
		{name: "missing_window_days", budget: &ExcuseBudget{PerLink: 2}, wantField: ExcuseBudgetFieldWindowDays},
		{name: "negative_window_days", budget: &ExcuseBudget{PerLink: 2, WindowDays: -30}, wantField: ExcuseBudgetFieldWindowDays},
		{name: "both_zero_reports_per_link", budget: &ExcuseBudget{}, wantField: ExcuseBudgetFieldPerLink},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := excuseChain()
			c.ExcuseBudget = tc.budget
			err := c.ValidateExcuses()
			if tc.wantField == "" {
				require.NoError(t, err)
				return
			}
			cre := chainRule(t, err)
			assert.Equal(t, ChainRuleExcuseBudget, cre.Rule)
			assert.Equal(t, tc.wantField, cre.Field)
			assert.Equal(t, "chain.json: excuse_budget."+tc.wantField+" must be a positive whole number.", cre.Error())
		})
	}

	t.Run("decoded_missing_window_days", func(t *testing.T) {
		c := excuseChain()
		require.NoError(t, json.Unmarshal([]byte(`{"excuse_budget": {"per_link": 2}}`), &c))
		cre := chainRule(t, c.ValidateExcuses())
		assert.Equal(t, ExcuseBudgetFieldWindowDays, cre.Field)
	})
}
