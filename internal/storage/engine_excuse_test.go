package storage

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/engine"
)

// The excused-link storage tests use one synthetic chain: read (the
// survival link), stretch and lights-out, with generic reasons only.

// excuseChainMap returns a full synthetic chain.json as a JSON-ready map:
// read / stretch / lights-out with read as the survival link, no excusable
// field anywhere and no excuse_budget. Tests mutate it, then write it with
// writeChainMap.
func excuseChainMap() map[string]any {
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
		"profiles":              map[string]any{},
	}
}

// chainLink returns the i-th link object of a chain map for mutation.
func chainLink(m map[string]any, i int) map[string]any {
	return m["links"].([]any)[i].(map[string]any) //nolint:forcetypeassert // test fixture built above
}

// writeChainMap writes m as engine/chain.json and returns the bytes written.
func writeChainMap(t *testing.T, a *Adapter, m map[string]any) []byte {
	t.Helper()
	b, err := json.MarshalIndent(m, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(a.chainPath(), b, 0o600))
	return b
}

// requireChainRule asserts err is the Ex-11 refusal for rule with exactly
// the documented copy, and that no raw decode text leaked into it.
func requireChainRule(t *testing.T, err error, rule, wantMsg string) engine.ChainRuleError {
	t.Helper()
	require.Error(t, err)
	var ce *engine.ChainRuleError
	require.ErrorAs(t, err, &ce)
	assert.Equal(t, rule, ce.Rule)
	assert.Equal(t, wantMsg, err.Error())
	assert.NotContains(t, err.Error(), "cannot unmarshal")
	assert.NotContains(t, err.Error(), "invalid character")
	assert.NotContains(t, err.Error(), "storage:")
	return *ce
}

func TestReadChainConfig_ExcusableRules(t *testing.T) {
	t.Run("survival_excusable", func(t *testing.T) {
		a := newEngineAdapter(t)
		m := excuseChainMap()
		chainLink(m, 0)["excusable"] = true
		writeChainMap(t, a, m)

		_, err := a.ReadChainConfig()
		ce := requireChainRule(t, err, engine.ChainRuleSurvivalExcusable,
			`chain.json: "read" is the survival link and can never be excusable — remove "excusable": true from it at a Retro.`)
		assert.Equal(t, "read", ce.Link)
	})

	t.Run("excusable_not_boolean", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			v    any
			raw  string
		}{
			{"string", "yes", `"yes"`},
			{"number", 1, `1`},
			{"object", map[string]any{"on": true}, `{"on":true}`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				a := newEngineAdapter(t)
				m := excuseChainMap()
				chainLink(m, 1)["excusable"] = tc.v
				writeChainMap(t, a, m)

				_, err := a.ReadChainConfig()
				ce := requireChainRule(t, err, engine.ChainRuleExcusableType,
					`chain.json: link "stretch" has "excusable": `+tc.raw+` — excusable must be true or false.`)
				assert.Equal(t, "stretch", ce.Link)
			})
		}
	})

	t.Run("excusable_null", func(t *testing.T) {
		a := newEngineAdapter(t)
		m := excuseChainMap()
		chainLink(m, 2)["excusable"] = nil
		writeChainMap(t, a, m)

		_, err := a.ReadChainConfig()
		requireChainRule(t, err, engine.ChainRuleExcusableType,
			`chain.json: link "lights-out" has "excusable": null — excusable must be true or false.`)
	})

	t.Run("excuse_budget_invalid", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			budget any
			field  string
		}{
			{"per_link_zero", map[string]any{"per_link": 0, "window_days": 30}, "per_link"},
			{"per_link_negative", map[string]any{"per_link": -2, "window_days": 30}, "per_link"},
			{"window_days_negative", map[string]any{"per_link": 2, "window_days": -1}, "window_days"},
			{"window_days_missing", map[string]any{"per_link": 2}, "window_days"},
			{"per_link_string", map[string]any{"per_link": "2", "window_days": 30}, "per_link"},
			{"per_link_fraction", map[string]any{"per_link": 2.5, "window_days": 30}, "per_link"},
			{"window_days_too_large", map[string]any{"per_link": 2, "window_days": json.RawMessage(`100000000000000000000`)}, "window_days"},
			{"not_an_object", 5, "per_link"},
			{"empty_object", map[string]any{}, "per_link"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				a := newEngineAdapter(t)
				m := excuseChainMap()
				m["excuse_budget"] = tc.budget
				writeChainMap(t, a, m)

				_, err := a.ReadChainConfig()
				ce := requireChainRule(t, err, engine.ChainRuleExcuseBudget,
					`chain.json: excuse_budget.`+tc.field+` must be a positive whole number.`)
				assert.Equal(t, tc.field, ce.Field)
			})
		}
	})

	t.Run("stray_unknown_field_still_loads", func(t *testing.T) {
		a := newEngineAdapter(t)
		m := excuseChainMap()
		m["theme"] = "blue"
		chainLink(m, 1)["excusible"] = true    // a typo: tolerated, and it opts nothing in
		m["slo"].(map[string]any)["extra"] = 1 //nolint:forcetypeassert // test fixture built above
		writeChainMap(t, a, m)

		c, err := a.ReadChainConfig()
		require.NoError(t, err)
		assert.Equal(t, []string{"read", "stretch", "lights-out"}, c.LinkKeys())
		assert.False(t, c.Links[1].Excusable)
		assert.False(t, c.LinkExcusable("stretch"))
		assert.Nil(t, c.ExcuseBudget)
	})

	t.Run("absent_excusable_loads_unchanged", func(t *testing.T) {
		a := newEngineAdapter(t)
		raw := writeChainMap(t, a, excuseChainMap())

		// The pre-change loader was a plain lenient decode; the new one must
		// read a chain with no excused-link fields exactly the same.
		var want engine.ChainConfig
		require.NoError(t, json.Unmarshal(raw, &want))
		got, err := a.ReadChainConfig()
		require.NoError(t, err)
		assert.Equal(t, want, got)
		for _, l := range got.Links {
			assert.False(t, l.Excusable, l.Key)
		}
		assert.Nil(t, got.ExcuseBudget)

		// The scaffolded default chain still loads as the default.
		def := newEngineAdapter(t)
		c, err := def.ReadChainConfig()
		require.NoError(t, err)
		assert.Equal(t, engine.DefaultChain(), c)
	})

	t.Run("excusable_and_budget_load", func(t *testing.T) {
		a := newEngineAdapter(t)
		m := excuseChainMap()
		chainLink(m, 1)["excusable"] = true
		chainLink(m, 2)["excusable"] = false
		m["excuse_budget"] = map[string]any{"per_link": 2, "window_days": 30}
		writeChainMap(t, a, m)

		c, err := a.ReadChainConfig()
		require.NoError(t, err)
		assert.True(t, c.LinkExcusable("stretch"))
		assert.False(t, c.LinkExcusable("lights-out"))
		assert.False(t, c.LinkExcusable("read"))
		assert.Equal(t, &engine.ExcuseBudget{PerLink: 2, WindowDays: 30}, c.ExcuseBudget)
	})

	t.Run("excuse_budget_null_is_off", func(t *testing.T) {
		a := newEngineAdapter(t)
		m := excuseChainMap()
		m["excuse_budget"] = nil
		writeChainMap(t, a, m)

		c, err := a.ReadChainConfig()
		require.NoError(t, err)
		assert.Nil(t, c.ExcuseBudget)
	})

	t.Run("malformed_json_keeps_the_decode_error", func(t *testing.T) {
		a := newEngineAdapter(t)
		require.NoError(t, os.WriteFile(a.chainPath(), []byte(`{"links": [`), 0o600))
		_, err := a.ReadChainConfig()
		require.Error(t, err)
		var ce *engine.ChainRuleError
		assert.NotErrorAs(t, err, &ce)
		assert.Contains(t, err.Error(), "storage: parse chain.json")
	})
}

func TestParseChainConfig_ReportsFirstRuleOfMany(t *testing.T) {
	m := excuseChainMap()
	chainLink(m, 0)["excusable"] = true
	chainLink(m, 1)["excusable"] = "yes"
	m["excuse_budget"] = map[string]any{"per_link": 0}
	raw, err := json.Marshal(m)
	require.NoError(t, err)

	rules, ok := ChainRuleViolations(raw)
	require.True(t, ok)
	got := make([]string, 0, len(rules))
	for _, r := range rules {
		got = append(got, r.Rule+":"+r.Link+r.Field)
	}
	assert.Equal(t, []string{
		engine.ChainRuleExcusableType + ":stretch",
		engine.ChainRuleSurvivalExcusable + ":read",
		engine.ChainRuleExcuseBudget + ":per_link",
		engine.ChainRuleExcuseBudget + ":window_days",
	}, got)

	_, err = ParseChainConfig(raw)
	var ce *engine.ChainRuleError
	require.ErrorAs(t, err, &ce)
	assert.Equal(t, engine.ChainRuleExcusableType, ce.Rule)

	_, ok = ChainRuleViolations([]byte(`[1, 2]`))
	assert.False(t, ok)
}

func TestWriteChainConfig_PreservesExcusable(t *testing.T) {
	a := newEngineAdapter(t)
	m := excuseChainMap()
	chainLink(m, 1)["excusable"] = true
	chainLink(m, 2)["excusable"] = false
	m["excuse_budget"] = map[string]any{"per_link": 2, "window_days": 30}
	writeChainMap(t, a, m)

	// A completed day on the survival link makes the rebuild stamp
	// chain_start, which rewrites chain.json through the struct.
	d := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	require.NoError(t, a.WriteEngineDay(engine.DayRecord{
		DayID:       engine.DayID(d),
		LogicalDate: "2026-12-10",
		RecordedAt:  "2026-12-10T22:00:00Z",
		Mode:        engine.ModeGreen,
		Links:       map[string]string{"read": engine.StatusDone, "stretch": engine.StatusDone, "lights-out": engine.StatusDone},
		Completed:   true,
		Capacity:    4,
		Profile:     engine.DefaultProfile,
		Corrections: []engine.Correction{},
	}))
	_, err := a.RebuildEngineStatus(time.UTC)
	require.NoError(t, err)

	raw, err := os.ReadFile(a.chainPath())
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"chain_start": "2026-12-10"`)
	assert.Contains(t, string(raw), `"excusable": true`)
	assert.Contains(t, string(raw), `"excuse_budget": {`)
	assert.NotContains(t, string(raw), `"excusable": false`, "an explicit false is dropped: absent and false mean the same")

	c, err := a.ReadChainConfig()
	require.NoError(t, err)
	require.NotNil(t, c.ChainStart)
	assert.Equal(t, "2026-12-10", *c.ChainStart)
	assert.True(t, c.Links[1].Excusable)
	assert.False(t, c.Links[2].Excusable)
	assert.Equal(t, &engine.ExcuseBudget{PerLink: 2, WindowDays: 30}, c.ExcuseBudget)
}

// preExcuseDayRecord is a test-local copy of the day record exactly as it
// stood before excused links existed — what an older binary decodes and
// writes.
type preExcuseDayRecord struct {
	DayID          string              `json:"day_id"`
	LogicalDate    string              `json:"logical_date"`
	RecordedAt     string              `json:"recorded_at"`
	Mode           engine.Mode         `json:"mode"`
	ModeDeclaredAt string              `json:"mode_declared_at"`
	Links          map[string]string   `json:"links"`
	FloorDay       bool                `json:"floor_day"`
	Completed      bool                `json:"completed"`
	Missed         bool                `json:"missed"`
	Partial        bool                `json:"partial"`
	Capacity       int                 `json:"capacity"`
	LimiterTag     string              `json:"limiter_tag"`
	RawEntryID     string              `json:"raw_entry_id"`
	Backfilled     bool                `json:"backfilled"`
	Storm          bool                `json:"storm"`
	Profile        string              `json:"profile"`
	Corrections    []engine.Correction `json:"corrections"`
}

// toDayRecord lifts an older binary's decode into the current struct (no
// excuses), so the current streak math can score what the older binary saw.
func (p preExcuseDayRecord) toDayRecord() engine.DayRecord {
	return engine.DayRecord{
		DayID: p.DayID, LogicalDate: p.LogicalDate, RecordedAt: p.RecordedAt, Mode: p.Mode,
		ModeDeclaredAt: p.ModeDeclaredAt, Links: p.Links, FloorDay: p.FloorDay, Completed: p.Completed,
		Missed: p.Missed, Partial: p.Partial, Capacity: p.Capacity, LimiterTag: p.LimiterTag,
		RawEntryID: p.RawEntryID, Backfilled: p.Backfilled, Storm: p.Storm, Profile: p.Profile,
		Corrections: p.Corrections,
	}
}

// excuseDay builds a completed synthetic day record; excused links, if any,
// carry reasons from excuses.
func excuseDay(date string, links, excuses map[string]string) engine.DayRecord {
	d, _ := time.Parse("2006-01-02", date)
	return engine.DayRecord{
		DayID:       engine.DayID(d),
		LogicalDate: date,
		RecordedAt:  date + "T22:00:00Z",
		Mode:        engine.ModeGreen,
		Links:       links,
		Excuses:     excuses,
		Completed:   links["read"] == engine.StatusDone || links["read"] == engine.StatusFloor,
		Missed:      links["read"] == engine.StatusSkipped,
		Capacity:    3,
		Profile:     engine.DefaultProfile,
		Corrections: []engine.Correction{},
	}
}

// readDayBytes returns a day record file's bytes.
func readDayBytes(t *testing.T, a *Adapter, dayID string) []byte {
	t.Helper()
	path, err := a.engineDayPath(dayID)
	require.NoError(t, err)
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return b
}

func TestEngineDay_OldAndNewShapesRoundTrip(t *testing.T) {
	t.Run("old_shape", func(t *testing.T) {
		a := newEngineAdapter(t)
		rec := excuseDay("2026-12-11",
			map[string]string{"read": engine.StatusDone, "stretch": engine.StatusSkipped, "lights-out": engine.StatusDone}, nil)
		require.NoError(t, a.WriteEngineDay(rec))

		// A record without excuses writes exactly what the pre-change struct
		// wrote: no excuses key, byte for byte.
		old := preExcuseDayRecord{
			DayID: rec.DayID, LogicalDate: rec.LogicalDate, RecordedAt: rec.RecordedAt, Mode: rec.Mode,
			Links: rec.Links, Completed: rec.Completed, Capacity: rec.Capacity, Profile: rec.Profile,
			Corrections: rec.Corrections,
		}
		want, err := marshalJSON(old)
		require.NoError(t, err)
		got := readDayBytes(t, a, rec.DayID)
		assert.Equal(t, string(want), string(got))
		assert.NotContains(t, string(got), "excuses")

		back, found, err := a.ReadEngineDay(rec.DayID)
		require.NoError(t, err)
		require.True(t, found)
		assert.Equal(t, rec, back)
		assert.Nil(t, back.Excuses)

		// An old-shape file written by an older binary reads with no
		// migration, and re-marshals to the same bytes.
		prior := old
		prior.DayID, prior.LogicalDate, prior.RecordedAt = "day_2026_12_10", "2026-12-10", "2026-12-10T22:00:00Z"
		priorBytes, err := marshalJSON(prior)
		require.NoError(t, err)
		path, err := a.engineDayPath(prior.DayID)
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, priorBytes, 0o600))

		days, err := a.ReadEngineDays()
		require.NoError(t, err)
		require.Len(t, days, 2)
		assert.Equal(t, "2026-12-10", days[0].LogicalDate)
		assert.Nil(t, days[0].Excuses)
		again, err := marshalJSON(days[0])
		require.NoError(t, err)
		assert.Equal(t, string(priorBytes), string(again))
	})

	t.Run("new_shape", func(t *testing.T) {
		a := newEngineAdapter(t)
		rec := excuseDay("2026-12-12",
			map[string]string{"read": engine.StatusDone, "stretch": engine.StatusExcused, "lights-out": engine.StatusDone},
			map[string]string{"stretch": "guest room"})
		require.NoError(t, a.WriteEngineDay(rec))

		got := string(readDayBytes(t, a, rec.DayID))
		assert.Contains(t, got, "\"excuses\": {\n    \"stretch\": \"guest room\"\n  }")
		links, excuses, floor := strings.Index(got, `"links"`), strings.Index(got, `"excuses"`), strings.Index(got, `"floor_day"`)
		assert.Less(t, links, excuses, "excuses sits right after links")
		assert.Less(t, excuses, floor)

		back, found, err := a.ReadEngineDay(rec.DayID)
		require.NoError(t, err)
		require.True(t, found)
		assert.Equal(t, rec, back)

		days, err := a.ReadEngineDays()
		require.NoError(t, err)
		require.Len(t, days, 1)
		assert.Equal(t, map[string]string{"stretch": "guest room"}, days[0].Excuses)
		assert.Equal(t, engine.StatusExcused, days[0].Links["stretch"])
	})

	t.Run("older_binary_decode", func(t *testing.T) {
		a := newEngineAdapter(t)
		for _, rec := range []engine.DayRecord{
			excuseDay("2026-12-13", map[string]string{"read": engine.StatusDone, "stretch": engine.StatusExcused, "lights-out": engine.StatusDone},
				map[string]string{"stretch": "travel"}),
			excuseDay("2026-12-14", map[string]string{"read": engine.StatusFloor, "stretch": engine.StatusExcused, "lights-out": engine.StatusSkipped},
				map[string]string{"stretch": "guest room"}),
			excuseDay("2026-12-15", map[string]string{"read": engine.StatusDone, "stretch": engine.StatusDone, "lights-out": engine.StatusDone}, nil),
			excuseDay("2026-12-17", map[string]string{"read": engine.StatusDone, "stretch": engine.StatusExcused, "lights-out": engine.StatusExcused},
				map[string]string{"stretch": "travel", "lights-out": "travel"}),
		} {
			require.NoError(t, a.WriteEngineDay(rec))
		}
		current, err := a.ReadEngineDays()
		require.NoError(t, err)
		require.Len(t, current, 4)

		// An older binary decodes every new record without error: it ignores
		// excuses and sees excused as an unrecognized non-survival status, so
		// completion and the streak are unchanged.
		older := make([]engine.DayRecord, 0, len(current))
		for _, rec := range current {
			var old preExcuseDayRecord
			require.NoError(t, json.Unmarshal(readDayBytes(t, a, rec.DayID), &old))
			assert.Equal(t, rec.Completed, old.Completed, rec.LogicalDate)
			assert.Equal(t, rec.Missed, old.Missed, rec.LogicalDate)
			assert.Equal(t, rec.Links, old.Links, rec.LogicalDate)
			older = append(older, old.toDayRecord())
		}
		assert.Equal(t, engine.ComputeStreaks(current, time.UTC), engine.ComputeStreaks(older, time.UTC))
		assert.Equal(t, engine.Streaks{Current: 1, Longest: 3}, engine.ComputeStreaks(current, time.UTC))
	})
}

// ex12Copy is the fixed Ex-12 refusal copy (error-states.md).
const ex12Copy = "a correction's links and excuses disagree — every excused link needs one reason, " +
	"and every reason needs an excused link; the correction was not written."

func TestAppendEngineCorrection_RefusesExcusesMismatch(t *testing.T) {
	excusedLinks := map[string]string{"read": engine.StatusDone, "stretch": engine.StatusExcused, "lights-out": engine.StatusDone}
	for _, tc := range []struct {
		name   string
		fields map[string]any
		cause  engine.CorrectionExcusesCause
	}{
		{"excuses_without_links", map[string]any{"excuses": map[string]string{"stretch": "travel"}}, engine.CorrectionExcusesWithoutLinks},
		{"excused_without_reason", map[string]any{"links": excusedLinks}, engine.CorrectionExcusedWithoutReason},
		{"reason_without_excused", map[string]any{
			"links":   map[string]string{"read": engine.StatusDone, "stretch": engine.StatusSkipped, "lights-out": engine.StatusDone},
			"excuses": map[string]string{"stretch": "travel"},
		}, engine.CorrectionReasonWithoutExcused},
		{"empty_reason", map[string]any{"links": excusedLinks, "excuses": map[string]string{"stretch": "  "}}, engine.CorrectionEmptyReason},
		{"ill_typed", map[string]any{"links": excusedLinks, "excuses": "travel"}, engine.CorrectionExcusesIllTyped},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newEngineAdapter(t)
			rec := excuseDay("2026-12-12",
				map[string]string{"read": engine.StatusDone, "stretch": engine.StatusSkipped, "lights-out": engine.StatusDone}, nil)
			require.NoError(t, a.WriteEngineDay(rec))
			before := readDayBytes(t, a, rec.DayID)

			err := a.AppendEngineCorrection(rec.DayID, engine.Correction{
				At: "2026-12-13T09:00:00Z", Fields: tc.fields, Reason: "test", Source: "closeout amend",
			})
			require.Error(t, err)
			var ce *engine.CorrectionExcusesError
			require.ErrorAs(t, err, &ce)
			assert.Equal(t, tc.cause, ce.Cause)
			assert.Equal(t, ex12Copy, err.Error())
			assert.Equal(t, string(before), string(readDayBytes(t, a, rec.DayID)), "the record is untouched")
		})
	}

	t.Run("refused_before_the_record_is_read", func(t *testing.T) {
		a := newEngineAdapter(t)
		err := a.AppendEngineCorrection("day_2026_12_20", engine.Correction{
			Fields: map[string]any{"excuses": map[string]string{"stretch": "travel"}},
		})
		var ce *engine.CorrectionExcusesError
		require.ErrorAs(t, err, &ce, "the consistency check runs before the missing record is noticed")
		path, perr := a.engineDayPath("day_2026_12_20")
		require.NoError(t, perr)
		_, serr := os.Stat(path)
		assert.ErrorIs(t, serr, fs.ErrNotExist)
	})
}

func TestCorrectionsAppendOnly_Excuses(t *testing.T) {
	a := newEngineAdapter(t)
	rec := excuseDay("2026-12-12",
		map[string]string{"read": engine.StatusDone, "stretch": engine.StatusSkipped, "lights-out": engine.StatusDone}, nil)
	require.NoError(t, a.WriteEngineDay(rec))
	require.NoError(t, a.AppendEngineCorrection(rec.DayID, engine.Correction{
		At: "2026-12-12T23:00:00Z", Fields: map[string]any{"raw_entry_id": "raw_2026_12_12_b"},
		Reason: "journal amended", Source: "closeout amend",
	}))
	before := readDayBytes(t, a, rec.DayID)

	excuse := engine.Correction{
		At: "2026-12-13T09:00:00Z",
		Fields: map[string]any{
			"links":   map[string]string{"read": engine.StatusDone, "stretch": engine.StatusExcused, "lights-out": engine.StatusDone},
			"excuses": map[string]string{"stretch": "guest room"},
		},
		Reason: "excused a skipped link", Source: "closeout amend",
	}
	require.NoError(t, a.AppendEngineCorrection(rec.DayID, excuse))
	after := readDayBytes(t, a, rec.DayID)

	var b, f map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(before, &b))
	require.NoError(t, json.Unmarshal(after, &f))
	require.Len(t, f, len(b))
	for k, v := range b {
		if k == "corrections" {
			continue
		}
		assert.Equal(t, string(v), string(f[k]), "body field %s is never rewritten", k)
	}
	var bc, fc []json.RawMessage
	require.NoError(t, json.Unmarshal(b["corrections"], &bc))
	require.NoError(t, json.Unmarshal(f["corrections"], &fc))
	require.Len(t, bc, 1)
	require.Len(t, fc, 2)
	assert.Equal(t, string(bc[0]), string(fc[0]), "an earlier correction is byte-identical")

	var last engine.Correction
	require.NoError(t, json.Unmarshal(fc[1], &last))
	assert.Equal(t, excuse.At, last.At)
	assert.Equal(t, excuse.Source, last.Source)
	assert.Equal(t, map[string]any{"stretch": "guest room"}, last.Fields["excuses"])

	folded, found, err := a.ReadEngineDayFolded(rec.DayID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, engine.StatusExcused, folded.Links["stretch"])
	assert.Equal(t, map[string]string{"stretch": "guest room"}, folded.Excuses)
	assert.Equal(t, "raw_2026_12_12_b", folded.RawEntryID)
	assert.Equal(t, rec.Completed, folded.Completed)
	assert.Equal(t, rec.Capacity, folded.Capacity)
}
