package engine

import (
	"encoding/json"
	"slices"
	"strings"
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
		{"unknown_link", excuseChain, "journal", false},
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

// excuseErr unwraps err into an *ExcuseError, failing the test otherwise.
func excuseErr(t *testing.T, err error) *ExcuseError {
	t.Helper()
	var ee *ExcuseError
	require.ErrorAs(t, err, &ee)
	return ee
}

// shapedChain builds a synthetic chain from keys in the given order, with
// the survival link and the excusable links named explicitly — so the same
// tests run against chains of any length and ordering.
func shapedChain(keys []string, survival string, excusable ...string) ChainConfig {
	c := DefaultChain()
	c.Links = make([]Link, len(keys))
	for i, k := range keys {
		c.Links[i] = Link{Key: k, Name: k, Floor: "a little", Excusable: slices.Contains(excusable, k)}
	}
	c.SurvivalLink = survival
	return c
}

// TestParseCompactExcused: the compact parser maps e to excused on any link
// (ResolveExcuses decides whether it may stand), and still refuses a wrong
// character count or an unknown character.
func TestParseCompactExcused(t *testing.T) {
	chain := excuseChain()

	t.Run("e_parses_to_excused", func(t *testing.T) {
		links, capacity, tag, journal, err := ParseCompact(chain, "dex 4/travel Quiet night away.")
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"read": StatusDone, "stretch": StatusExcused, "lights-out": StatusSkipped}, links)
		assert.Equal(t, 4, capacity)
		assert.Equal(t, "travel", tag)
		assert.Equal(t, "Quiet night away.", journal)
	})

	t.Run("e_on_any_link_parses", func(t *testing.T) {
		links, _, _, _, err := ParseCompact(chain, "eee 3")
		require.NoError(t, err)
		for _, k := range chain.LinkKeys() {
			assert.Equal(t, StatusExcused, links[k])
		}
	})

	refusals := []struct {
		name    string
		in      string
		wantErr string
	}{
		{"char_count_too_few", "de 3", "compact form has 2 link chars, chain has 3 links"},
		{"char_count_too_many", "dexd 3", "compact form has 4 link chars, chain has 3 links"},
		{"unknown_char", "dez 3", `unknown link char "z" (want d/f/x/e)`},
		{"uppercase_e_unknown", "dEx 3", `unknown link char "E" (want d/f/x/e)`},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			links, _, _, _, err := ParseCompact(chain, tc.in)
			require.Error(t, err)
			assert.Nil(t, links)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

// TestParseCompactExcused_ChainShapes: e works for any chain length and
// order, with the excusable link first, in the middle or last — no link
// key or position is hardcoded.
func TestParseCompactExcused_ChainShapes(t *testing.T) {
	cases := []struct {
		name      string
		chain     ChainConfig
		compact   string
		specs     []ExcuseSpec
		want      map[string]string
		wantCode  ExcuseCode
		wantLink  string
		wantState map[string]string
	}{
		{
			name:     "one_link_survival_only",
			chain:    shapedChain([]string{"lights-out"}, "lights-out"),
			compact:  "e 3",
			specs:    []ExcuseSpec{{Link: "lights-out", Reason: "travel"}},
			wantCode: ExcuseSurvivalLink, wantLink: "lights-out",
			wantState: map[string]string{"lights-out": StatusExcused},
		},
		{
			name:      "one_link_no_excuse",
			chain:     shapedChain([]string{"lights-out"}, "lights-out"),
			compact:   "d 3",
			wantState: map[string]string{"lights-out": StatusDone},
		},
		{
			name:      "three_links_excusable_first",
			chain:     shapedChain([]string{"stretch", "read", "lights-out"}, "read", "stretch"),
			compact:   "edd 4",
			specs:     []ExcuseSpec{{Link: "stretch", Reason: "travel"}},
			want:      map[string]string{"stretch": "travel"},
			wantState: map[string]string{"stretch": StatusExcused, "read": StatusDone, "lights-out": StatusDone},
		},
		{
			name:      "three_links_excusable_middle",
			chain:     shapedChain([]string{"read", "stretch", "lights-out"}, "read", "stretch"),
			compact:   "dex 4",
			specs:     []ExcuseSpec{{Link: "stretch", Reason: "guest room"}},
			want:      map[string]string{"stretch": "guest room"},
			wantState: map[string]string{"read": StatusDone, "stretch": StatusExcused, "lights-out": StatusSkipped},
		},
		{
			name:      "three_links_excusable_last",
			chain:     shapedChain([]string{"lights-out", "read", "stretch"}, "read", "stretch"),
			compact:   "fde 2",
			specs:     []ExcuseSpec{{Link: "stretch", Reason: "travel"}},
			want:      map[string]string{"stretch": "travel"},
			wantState: map[string]string{"lights-out": StatusFloor, "read": StatusDone, "stretch": StatusExcused},
		},
		{
			name:      "three_links_reordered_non_excusable_refused",
			chain:     shapedChain([]string{"lights-out", "read", "stretch"}, "read", "stretch"),
			compact:   "edd 2",
			specs:     []ExcuseSpec{{Link: "lights-out", Reason: "travel"}},
			wantCode:  ExcuseNotExcusable,
			wantLink:  "lights-out",
			wantState: map[string]string{"lights-out": StatusExcused, "read": StatusDone, "stretch": StatusDone},
		},
		{
			name:    "five_links_excusable_first_and_last",
			chain:   shapedChain([]string{"journal", "stretch", "dock", "read", "lights-out"}, "dock", "journal", "lights-out"),
			compact: "eddde 5",
			specs: []ExcuseSpec{
				{Link: "lights-out", Reason: "guest room", Source: ExcuseSourceFile},
				{Link: "journal", Reason: "travel", Source: ExcuseSourceFlag},
			},
			want: map[string]string{"journal": "travel", "lights-out": "guest room"},
			wantState: map[string]string{
				"journal": StatusExcused, "stretch": StatusDone, "dock": StatusDone,
				"read": StatusDone, "lights-out": StatusExcused,
			},
		},
		{
			name:     "five_links_middle_non_excusable_refused",
			chain:    shapedChain([]string{"journal", "stretch", "dock", "read", "lights-out"}, "dock", "journal", "lights-out"),
			compact:  "ddxed 5",
			specs:    []ExcuseSpec{{Link: "read", Reason: "travel"}},
			wantCode: ExcuseNotExcusable, wantLink: "read",
			wantState: map[string]string{
				"journal": StatusDone, "stretch": StatusDone, "dock": StatusSkipped,
				"read": StatusExcused, "lights-out": StatusDone,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			links, _, _, _, err := ParseCompact(tc.chain, tc.compact)
			require.NoError(t, err)
			assert.Equal(t, tc.wantState, links)

			got, err := ResolveExcuses(tc.chain, links, tc.specs)
			if tc.wantCode != "" {
				ee := excuseErr(t, err)
				assert.Equal(t, tc.wantCode, ee.Code)
				assert.Equal(t, tc.wantLink, ee.Link)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// TestParseExcuseSpecs: an excuse splits on its first colon, both halves are
// trimmed and must be non-empty; --excuse-file lines follow the same rules
// with blank lines skipped.
func TestParseExcuseSpecs(t *testing.T) {
	specCases := []struct {
		name     string
		in       string
		want     ExcuseSpec
		wantCode ExcuseCode
		wantMsg  string
	}{
		{name: "simple", in: "stretch:travel", want: ExcuseSpec{Link: "stretch", Reason: "travel", Source: ExcuseSourceFlag}},
		{name: "first_colon_split", in: "stretch:a:b", want: ExcuseSpec{Link: "stretch", Reason: "a:b", Source: ExcuseSourceFlag}},
		{name: "trimmed", in: "  stretch :  guest room  ", want: ExcuseSpec{Link: "stretch", Reason: "guest room", Source: ExcuseSourceFlag}},
		{name: "inner_spaces_kept", in: "lights-out:guest  room, travel", want: ExcuseSpec{Link: "lights-out", Reason: "guest  room, travel", Source: ExcuseSourceFlag}},
		{
			name: "no_colon", in: "stretch", wantCode: ExcuseMalformed,
			wantMsg: `--excuse wants <link>:<reason>, got "stretch". Nothing was saved.`,
		},
		{
			name: "empty_link", in: ":travel", wantCode: ExcuseMalformed,
			wantMsg: `--excuse wants <link>:<reason>, got ":travel". Nothing was saved.`,
		},
		{
			name: "blank_link", in: "   :travel", wantCode: ExcuseMalformed,
			wantMsg: `--excuse wants <link>:<reason>, got "   :travel". Nothing was saved.`,
		},
		{
			name: "empty_reason", in: "stretch:", wantCode: ExcuseEmptyReason,
			wantMsg: `the reason for "stretch" is empty — an excuse needs a few words of why. Nothing was saved.`,
		},
		{
			name: "blank_reason", in: "stretch:   ", wantCode: ExcuseEmptyReason,
			wantMsg: `the reason for "stretch" is empty — an excuse needs a few words of why. Nothing was saved.`,
		},
		{name: "empty_value", in: "", wantCode: ExcuseMalformed, wantMsg: `--excuse wants <link>:<reason>, got "". Nothing was saved.`},
	}
	for _, tc := range specCases {
		t.Run("spec/"+tc.name, func(t *testing.T) {
			got, err := ParseExcuseSpec(tc.in, ExcuseSourceFlag)
			if tc.wantCode != "" {
				ee := excuseErr(t, err)
				assert.Equal(t, tc.wantCode, ee.Code)
				assert.Equal(t, "Ex-4", ee.ID())
				assert.Equal(t, tc.wantMsg, ee.Error())
				assert.Equal(t, ExcuseSpec{}, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}

	fileCases := []struct {
		name     string
		body     string
		want     []ExcuseSpec
		wantCode ExcuseCode
		wantMsg  string
	}{
		{name: "empty_body", body: "", want: nil},
		{name: "only_blank_lines", body: "\n   \n\t\n", want: nil},
		{
			name: "file_lines",
			body: "stretch: guest room\nlights-out: travel\n",
			want: []ExcuseSpec{
				{Link: "stretch", Reason: "guest room", Source: ExcuseSourceFile},
				{Link: "lights-out", Reason: "travel", Source: ExcuseSourceFile},
			},
		},
		{
			name: "blank_lines_skipped",
			body: "\n\nstretch: guest room\n\n   \nlights-out: travel",
			want: []ExcuseSpec{
				{Link: "stretch", Reason: "guest room", Source: ExcuseSourceFile},
				{Link: "lights-out", Reason: "travel", Source: ExcuseSourceFile},
			},
		},
		{
			name: "crlf_lines",
			body: "stretch: guest room\r\nlights-out: travel\r\n",
			want: []ExcuseSpec{
				{Link: "stretch", Reason: "guest room", Source: ExcuseSourceFile},
				{Link: "lights-out", Reason: "travel", Source: ExcuseSourceFile},
			},
		},
		{
			name: "shell_metacharacters_arrive_whole",
			body: "stretch: guest room; & | \"travel\" (guest room) $HOME `travel`\n",
			want: []ExcuseSpec{
				{Link: "stretch", Reason: "guest room; & | \"travel\" (guest room) $HOME `travel`", Source: ExcuseSourceFile},
			},
		},
		{
			name: "first_colon_split", body: "stretch: guest room: travel",
			want: []ExcuseSpec{{Link: "stretch", Reason: "guest room: travel", Source: ExcuseSourceFile}},
		},
		{
			name: "malformed_line_refused", body: "stretch: travel\nlights-out travel\n", wantCode: ExcuseMalformed,
			wantMsg: `--excuse wants <link>:<reason>, got "lights-out travel". Nothing was saved.`,
		},
		{
			name: "empty_reason_line_refused", body: "stretch:\n", wantCode: ExcuseEmptyReason,
			wantMsg: `the reason for "stretch" is empty — an excuse needs a few words of why. Nothing was saved.`,
		},
	}
	for _, tc := range fileCases {
		t.Run("file/"+tc.name, func(t *testing.T) {
			got, err := ParseExcuseFile(tc.body)
			if tc.wantCode != "" {
				ee := excuseErr(t, err)
				assert.Equal(t, tc.wantCode, ee.Code)
				assert.Equal(t, tc.wantMsg, ee.Error())
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// TestResolveExcuses: one deterministic resolver decides every excuse
// refusal, with the error-states.md copy, before anything is written.
func TestResolveExcuses(t *testing.T) {
	chain := excuseChain()
	links := func(read, stretch, lightsOut string) map[string]string {
		return map[string]string{"read": read, "stretch": stretch, "lights-out": lightsOut}
	}
	flag := func(link, reason string) ExcuseSpec {
		return ExcuseSpec{Link: link, Reason: reason, Source: ExcuseSourceFlag}
	}
	file := func(link, reason string) ExcuseSpec {
		return ExcuseSpec{Link: link, Reason: reason, Source: ExcuseSourceFile}
	}

	cases := []struct {
		name     string
		chain    ChainConfig
		links    map[string]string
		specs    []ExcuseSpec
		want     map[string]string
		wantCode ExcuseCode
		wantID   string
		wantMsg  string
	}{
		{
			name:  "e_accepted",
			links: links(StatusDone, StatusExcused, StatusSkipped),
			specs: []ExcuseSpec{flag("stretch", "travel")},
			want:  map[string]string{"stretch": "travel"},
		},
		{
			name:  "e_accepted_from_file_trimmed",
			links: links(StatusDone, StatusExcused, StatusDone),
			specs: []ExcuseSpec{file("  stretch ", "  guest room  ")},
			want:  map[string]string{"stretch": "guest room"},
		},
		{
			name:  "no_e_no_excuses",
			links: links(StatusDone, StatusSkipped, StatusFloor),
			want:  nil,
		},
		{
			name:  "skip_record_no_excuses",
			links: map[string]string{},
			want:  nil,
		},
		{
			name: "every_link_excusable_two_excused",
			chain: func() ChainConfig {
				c := excuseChain()
				c.Links[2].Excusable = true
				return c
			}(),
			links: links(StatusFloor, StatusExcused, StatusExcused),
			specs: []ExcuseSpec{file("lights-out", "guest room"), flag("stretch", "travel")},
			want:  map[string]string{"stretch": "travel", "lights-out": "guest room"},
		},
		{
			name:     "e_without_reason",
			links:    links(StatusDone, StatusExcused, StatusDone),
			wantCode: ExcuseNoReason, wantID: "Ex-3",
			wantMsg: `"stretch" is marked e (excused) but has no reason — add --excuse <link>:<reason>, ` +
				`or a "<link>: <reason>" line in --excuse-file. Nothing was saved.`,
		},
		{
			name:     "e_on_survival",
			links:    links(StatusExcused, StatusDone, StatusDone),
			specs:    []ExcuseSpec{flag("read", "travel")},
			wantCode: ExcuseSurvivalLink, wantID: "Ex-2",
			wantMsg: `"read" is the survival link, so it can't be excused — the day counts on it. ` +
				`Record it as d, f or x. Nothing was saved.`,
		},
		{
			name: "e_on_survival_marked_excusable",
			chain: func() ChainConfig {
				c := excuseChain()
				c.Links[0].Excusable = true
				return c
			}(),
			links:    links(StatusExcused, StatusDone, StatusDone),
			specs:    []ExcuseSpec{flag("read", "travel")},
			wantCode: ExcuseSurvivalLink, wantID: "Ex-2",
			wantMsg: `"read" is the survival link, so it can't be excused — the day counts on it. ` +
				`Record it as d, f or x. Nothing was saved.`,
		},
		{
			name:     "e_on_non_excusable",
			links:    links(StatusDone, StatusDone, StatusExcused),
			specs:    []ExcuseSpec{flag("lights-out", "travel")},
			wantCode: ExcuseNotExcusable, wantID: "Ex-1",
			wantMsg: `"lights-out" isn't excusable — chain.json marks a link excusable with "excusable": true, ` +
				`and that changes only at a Retro. Record it as x or f tonight. Nothing was saved.`,
		},
		{
			name:     "reason_without_e",
			links:    links(StatusDone, StatusSkipped, StatusDone),
			specs:    []ExcuseSpec{flag("stretch", "travel")},
			wantCode: ExcuseReasonWithoutE, wantID: "Ex-5",
			wantMsg: `there's a reason for "stretch", but it isn't marked e — mark it e in the compact form, ` +
				`or drop the reason. Nothing was saved.`,
		},
		{
			name:     "reason_on_skip_record",
			links:    map[string]string{},
			specs:    []ExcuseSpec{flag("stretch", "travel")},
			wantCode: ExcuseReasonWithoutE, wantID: "Ex-5",
			wantMsg: `there's a reason for "stretch", but it isn't marked e — mark it e in the compact form, ` +
				`or drop the reason. Nothing was saved.`,
		},
		{
			name:     "unknown_link",
			links:    links(StatusDone, StatusExcused, StatusDone),
			specs:    []ExcuseSpec{flag("stretch", "travel"), flag("journal", "travel")},
			wantCode: ExcuseUnknownLink, wantID: "Ex-6",
			wantMsg: `this chain has no link named "journal" — its links are read, stretch, lights-out. Nothing was saved.`,
		},
		{
			name:     "empty_reason",
			links:    links(StatusDone, StatusExcused, StatusDone),
			specs:    []ExcuseSpec{flag("stretch", "   ")},
			wantCode: ExcuseEmptyReason, wantID: "Ex-4",
			wantMsg: `the reason for "stretch" is empty — an excuse needs a few words of why. Nothing was saved.`,
		},
		{
			name:     "empty_link",
			links:    links(StatusDone, StatusExcused, StatusDone),
			specs:    []ExcuseSpec{flag("", "travel")},
			wantCode: ExcuseMalformed, wantID: "Ex-4",
			wantMsg: `--excuse wants <link>:<reason>, got ":travel". Nothing was saved.`,
		},
		{
			name:     "same_link_twice",
			links:    links(StatusDone, StatusExcused, StatusDone),
			specs:    []ExcuseSpec{flag("stretch", "travel"), file("stretch", "guest room")},
			wantCode: ExcuseDuplicate, wantID: "Ex-7",
			wantMsg: `"stretch" has more than one reason — give one reason per link across --excuse ` +
				`and --excuse-file. Nothing was saved.`,
		},
		{
			name:     "same_link_twice_same_reason",
			links:    links(StatusDone, StatusExcused, StatusDone),
			specs:    []ExcuseSpec{flag("stretch", "travel"), flag("stretch", "travel")},
			wantCode: ExcuseDuplicate, wantID: "Ex-7",
			wantMsg: `"stretch" has more than one reason — give one reason per link across --excuse ` +
				`and --excuse-file. Nothing was saved.`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.chain
			if c.Links == nil {
				c = chain
			}
			got, err := ResolveExcuses(c, tc.links, tc.specs)
			if tc.wantCode == "" {
				require.NoError(t, err)
				assert.Equal(t, tc.want, got)
				return
			}
			ee := excuseErr(t, err)
			assert.Equal(t, tc.wantCode, ee.Code)
			assert.Equal(t, tc.wantID, ee.ID())
			assert.Equal(t, tc.wantMsg, ee.Error())
			assert.Nil(t, got)
		})
	}

	// precedence pins the PD4 order: each pair breaks two rules and the
	// earlier step wins; within a step, chain order wins over spec order.
	precedence := []struct {
		name     string
		chain    ChainConfig
		links    map[string]string
		specs    []ExcuseSpec
		wantCode ExcuseCode
		wantLink string
	}{
		{
			name:     "malformed_before_unknown",
			links:    links(StatusDone, StatusExcused, StatusDone),
			specs:    []ExcuseSpec{flag("journal", "travel"), flag("stretch", " ")},
			wantCode: ExcuseEmptyReason, wantLink: "stretch",
		},
		{
			name:     "unknown_before_duplicate",
			links:    links(StatusDone, StatusExcused, StatusDone),
			specs:    []ExcuseSpec{flag("stretch", "travel"), file("stretch", "guest room"), flag("dock", "travel")},
			wantCode: ExcuseUnknownLink, wantLink: "dock",
		},
		{
			name:     "duplicate_before_survival",
			links:    links(StatusExcused, StatusExcused, StatusDone),
			specs:    []ExcuseSpec{flag("read", "travel"), flag("stretch", "travel"), file("stretch", "guest room")},
			wantCode: ExcuseDuplicate, wantLink: "stretch",
		},
		{
			name:     "survival_before_non_excusable",
			links:    links(StatusExcused, StatusDone, StatusExcused),
			specs:    []ExcuseSpec{flag("lights-out", "travel"), flag("read", "travel")},
			wantCode: ExcuseSurvivalLink, wantLink: "read",
		},
		{
			name:     "non_excusable_before_reason_without_e",
			links:    links(StatusDone, StatusSkipped, StatusExcused),
			specs:    []ExcuseSpec{flag("stretch", "travel"), flag("lights-out", "travel")},
			wantCode: ExcuseNotExcusable, wantLink: "lights-out",
		},
		{
			name: "reason_without_e_before_no_reason",
			chain: func() ChainConfig {
				c := excuseChain()
				c.Links[2].Excusable = true
				return c
			}(),
			links:    links(StatusDone, StatusExcused, StatusDone),
			specs:    []ExcuseSpec{flag("lights-out", "travel")},
			wantCode: ExcuseReasonWithoutE, wantLink: "lights-out",
		},
		{
			name: "chain_order_within_a_step",
			chain: shapedChain([]string{"journal", "read", "stretch", "lights-out"}, "read",
				"stretch"),
			links: map[string]string{
				"journal": StatusExcused, "read": StatusDone, "stretch": StatusDone, "lights-out": StatusExcused,
			},
			specs:    []ExcuseSpec{flag("lights-out", "travel"), flag("journal", "travel")},
			wantCode: ExcuseNotExcusable, wantLink: "journal",
		},
		{
			name:  "duplicates_reported_in_chain_order",
			chain: shapedChain([]string{"journal", "read", "stretch"}, "read", "journal", "stretch"),
			links: map[string]string{"journal": StatusExcused, "read": StatusDone, "stretch": StatusExcused},
			specs: []ExcuseSpec{
				flag("stretch", "travel"), file("stretch", "guest room"),
				flag("journal", "travel"), file("journal", "guest room"),
			},
			wantCode: ExcuseDuplicate, wantLink: "journal",
		},
	}
	t.Run("precedence", func(t *testing.T) {
		for _, tc := range precedence {
			t.Run(tc.name, func(t *testing.T) {
				c := tc.chain
				if c.Links == nil {
					c = chain
				}
				got, err := ResolveExcuses(c, tc.links, tc.specs)
				ee := excuseErr(t, err)
				assert.Equal(t, tc.wantCode, ee.Code)
				assert.Equal(t, tc.wantLink, ee.Link)
				assert.Nil(t, got)
			})
		}
	})
}

// TestExcuseErrorCopy pins the copy and row id of the refusals the CLI
// raises before parsing (Ex-8, Ex-9), and that every code maps to a row.
func TestExcuseErrorCopy(t *testing.T) {
	assert.Equal(t,
		`--journal-file - and --excuse-file - can't both read stdin — put one of them in a file. Nothing was saved.`,
		(&ExcuseError{Code: ExcuseBothStdin}).Error())
	assert.Equal(t, "Ex-8", (&ExcuseError{Code: ExcuseBothStdin}).ID())
	assert.Equal(t,
		`--excuse has no meaning with skip — a recorded miss has no link states to excuse. Nothing was saved.`,
		(&ExcuseError{Code: ExcuseWithSkip}).Error())
	assert.Equal(t, "Ex-9", (&ExcuseError{Code: ExcuseWithSkip}).ID())

	for _, code := range []ExcuseCode{
		ExcuseNotExcusable, ExcuseSurvivalLink, ExcuseNoReason, ExcuseMalformed, ExcuseEmptyReason,
		ExcuseReasonWithoutE, ExcuseUnknownLink, ExcuseDuplicate, ExcuseBothStdin, ExcuseWithSkip,
	} {
		e := &ExcuseError{Code: code, Link: "stretch", Value: "stretch", Links: []string{"read", "stretch"}}
		assert.NotEmptyf(t, e.ID(), "code %q has no error-states row", code)
		assert.Truef(t, strings.HasSuffix(e.Error(), "Nothing was saved."), "code %q copy: %s", code, e.Error())
	}
	unknown := &ExcuseError{Code: "nope"}
	assert.Empty(t, unknown.ID())
	assert.True(t, strings.HasSuffix(unknown.Error(), "Nothing was saved."))
}

// TestAmendExcuseErrorCopy pins the Ex-10 copy for every cause of a
// `closeout amend --excuse` that cannot apply.
func TestAmendExcuseErrorCopy(t *testing.T) {
	cases := []struct {
		err  *AmendExcuseError
		want string
	}{
		{
			&AmendExcuseError{Cause: AmendDoneOrFloor, Link: "stretch", State: StatusFloor, Date: "2026-12-18"},
			`"stretch" was floor on 2026-12-18, and done and floor stay as recorded — only a skipped link ` +
				`can become excused. Nothing was saved.`,
		},
		{
			&AmendExcuseError{Cause: AmendAlreadyExcused, Link: "stretch", Date: "2026-12-18"},
			`"stretch" is already excused on 2026-12-18. Nothing was saved.`,
		},
		{
			&AmendExcuseError{Cause: AmendNoState, Link: "stretch", Date: "2026-12-18"},
			`2026-12-18 has no recorded state for "stretch". Nothing was saved.`,
		},
		{
			&AmendExcuseError{Cause: AmendSkipRecord, Date: "2026-12-18"},
			`2026-12-18 is a recorded miss with no link states to excuse. Nothing was saved.`,
		},
		{
			&AmendExcuseError{Cause: AmendOutsideWindow, Date: "2026-12-10", Window: 7},
			`2026-12-10 is outside the amend window (7 days) — the record stands; the Retro can ` +
				`annotate context. Nothing was saved.`,
		},
		{
			&AmendExcuseError{Cause: AmendNoSource},
			`lucid closeout amend: give --journal-file, --excuse or --excuse-file, with --day. Nothing was saved.`,
		},
		{&AmendExcuseError{Cause: "nope"}, "the amend could not be applied. Nothing was saved."},
	}
	for _, tc := range cases {
		t.Run(string(tc.err.Cause), func(t *testing.T) {
			assert.Equal(t, tc.want, tc.err.Error())
			assert.Equal(t, "Ex-10", tc.err.ID())
		})
	}
}

// TestGuidedPromptsExcusable: an excusable link offers excused with its
// reason inline, every other prompt is unchanged, and the plan plus the one
// follow-up stays within the links + 3 two-minute budget for any number of
// excusable links.
func TestGuidedPromptsExcusable(t *testing.T) {
	const (
		plain     = " — done / floor / skipped?"
		excusable = " — done / floor / skipped / excused (say why)?"
	)
	noneExcusable := func() ChainConfig {
		c := excuseChain()
		for i := range c.Links {
			c.Links[i].Excusable = false
		}
		return c
	}
	allExcusable := func() ChainConfig {
		c := excuseChain()
		for i := range c.Links {
			c.Links[i].Excusable = true // the survival link stays plain anyway
		}
		return c
	}
	cases := []struct {
		name  string
		chain ChainConfig
		want  []string
	}{
		{
			name:  "none_excusable",
			chain: noneExcusable(),
			want:  []string{"Read in bed" + plain, "Stretch" + plain, "Lights out" + plain},
		},
		{
			name:  "one_excusable",
			chain: excuseChain(),
			want:  []string{"Read in bed" + plain, "Stretch" + excusable, "Lights out" + plain},
		},
		{
			name:  "all_excusable_survival_stays_plain",
			chain: allExcusable(),
			want:  []string{"Read in bed" + plain, "Stretch" + excusable, "Lights out" + excusable},
		},
		{
			name: "five_links_excusable_first_and_last",
			chain: shapedChain([]string{"journal", "stretch", "dock", "read", "lights-out"},
				"dock", "journal", "lights-out"),
			want: []string{
				"journal" + excusable, "stretch" + plain, "dock" + plain, "read" + plain, "lights-out" + excusable,
			},
		},
		{
			name:  "default_chain_unchanged",
			chain: DefaultChain(),
			want:  []string{"One journal line" + plain, "Phone to charger" + plain, "Read in bed" + plain},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prompts := GuidedPrompts(tc.chain)
			require.Len(t, prompts, len(tc.chain.Links)+2)
			assert.Equal(t, tc.want, prompts[:len(tc.chain.Links)])
			assert.Equal(t, []string{"Capacity (1–5) and an optional one-word limiter?", "One journal line?"},
				prompts[len(tc.chain.Links):])
			assert.LessOrEqual(t, len(prompts)+1, PromptBudget(tc.chain),
				"the prompt plan plus the one excuse follow-up must fit links + 3")
		})
	}

	followUps := []struct {
		name  string
		names []string
		want  string
	}{
		{"none_missing", nil, ""},
		{"one_missing", []string{"Stretch"}, "Reason for excusing Stretch?"},
		{"two_missing", []string{"Stretch", "Lights out"}, "Reasons for excusing Stretch and Lights out?"},
		{"three_missing", []string{"One journal line", "Stretch", "Lights out"}, "Reasons for excusing One journal line, Stretch and Lights out?"},
	}
	for _, tc := range followUps {
		t.Run("follow_up/"+tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, GuidedExcuseFollowUp(tc.names))
		})
	}
}
