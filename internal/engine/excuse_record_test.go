package engine

import (
	"encoding/json"
	"maps"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ex12Copy is the fixed Ex-12 copy from error-states.md §"Excused links".
const ex12Copy = "a correction's links and excuses disagree — every excused link needs one reason, " +
	"and every reason needs an excused link; the correction was not written."

// excuseDay parses a YYYY-MM-DD logical date in UTC for the record tests.
func excuseDay(t *testing.T, date string) time.Time {
	t.Helper()
	d, err := time.ParseInLocation(dateLayout, date, time.UTC)
	require.NoError(t, err)
	return d
}

// TestDayRecordExcusesRoundTrip: the excuses map is an additive field. A
// record written before it existed re-marshals byte-for-byte, a record with
// excuses round-trips with the map right after links, and an empty map is
// omitted — so a record with no excused link is byte-identical to today's.
func TestDayRecordExcusesRoundTrip(t *testing.T) {
	t.Run("old_shape_byte_identical", func(t *testing.T) {
		old := `{"day_id":"day_2026_12_20","logical_date":"2026-12-20","recorded_at":"2026-12-20T22:10:00Z",` +
			`"mode":"green","mode_declared_at":"","links":{"lights-out":"skipped","read":"done","stretch":"floor"},` +
			`"floor_day":true,"completed":true,"missed":false,"partial":false,"capacity":3,"limiter_tag":"sore",` +
			`"raw_entry_id":"raw_1","backfilled":false,"storm":false,"profile":"default",` +
			`"corrections":[{"at":"2026-12-21T09:00:00Z","fields":{"capacity":4},"reason":"typo","source":"user"}]}`
		var r DayRecord
		require.NoError(t, json.Unmarshal([]byte(old), &r))
		assert.Nil(t, r.Excuses)
		out, err := json.Marshal(r)
		require.NoError(t, err)
		assert.Equal(t, old, string(out))
	})

	t.Run("new_shape_round_trips", func(t *testing.T) {
		r := DayRecord{
			DayID:       "day_2026_12_20",
			LogicalDate: "2026-12-20",
			Mode:        ModeGreen,
			Links:       map[string]string{"read": StatusDone, "stretch": StatusExcused, "lights-out": StatusSkipped},
			Excuses:     map[string]string{"stretch": "guest room"},
			Completed:   true,
			Profile:     DefaultProfile,
			Corrections: []Correction{},
		}
		b, err := json.Marshal(r)
		require.NoError(t, err)
		assert.Contains(t, string(b),
			`"links":{"lights-out":"skipped","read":"done","stretch":"excused"},"excuses":{"stretch":"guest room"},"floor_day":false`)
		var back DayRecord
		require.NoError(t, json.Unmarshal(b, &back))
		assert.Equal(t, r, back)
	})

	t.Run("empty_map_omitted", func(t *testing.T) {
		for name, ex := range map[string]map[string]string{"nil": nil, "empty": {}} {
			r := DayRecord{Links: map[string]string{"read": StatusDone}, Excuses: ex, Corrections: []Correction{}}
			b, err := json.Marshal(r)
			require.NoError(t, err)
			assert.NotContainsf(t, string(b), "excuses", "%s excuses map must be omitted", name)
		}
	})
}

// TestBuildDayRecordExcusedFloorDayNeutral: an excused link is neutral for
// floor_day and never touches completion — a d + e day is a full day, an
// f + e day is a floor day. Reasons are copied only when given.
func TestBuildDayRecordExcusedFloorDayNeutral(t *testing.T) {
	chain := excuseChain() // read (survival), stretch (excusable), lights-out
	day := excuseDay(t, "2026-12-20")
	build := func(t *testing.T, compact string, excuses map[string]string) DayRecord {
		t.Helper()
		links, capacity, tag, _, err := ParseCompact(chain, compact+" 4")
		require.NoError(t, err)
		return BuildDayRecord(chain, CloseoutInput{
			LogicalDay: day, RecordedAt: day.Add(22 * time.Hour),
			Links: links, Excuses: excuses, Capacity: capacity, LimiterTag: tag,
		})
	}

	t.Run("d_e_x_is_full_day", func(t *testing.T) {
		r := build(t, "dex", map[string]string{"stretch": "travel"})
		assert.True(t, r.Completed)
		assert.False(t, r.Missed)
		assert.False(t, r.FloorDay, "an excused link is neutral for floor_day")
		assert.Equal(t, map[string]string{"read": StatusDone, "stretch": StatusExcused, "lights-out": StatusSkipped}, r.Links)
		assert.Equal(t, map[string]string{"stretch": "travel"}, r.Excuses)
	})

	t.Run("f_e_d_is_floor_day", func(t *testing.T) {
		r := build(t, "fed", map[string]string{"stretch": "guest room"})
		assert.True(t, r.Completed)
		assert.True(t, r.FloorDay)
		assert.Equal(t, map[string]string{"stretch": "guest room"}, r.Excuses)
	})

	t.Run("d_e_d_matches_d_x_d", func(t *testing.T) {
		withE := build(t, "ded", map[string]string{"stretch": "travel"})
		withX := build(t, "dxd", nil)
		assert.Equal(t, withX.Completed, withE.Completed)
		assert.Equal(t, withX.Missed, withE.Missed)
		assert.Equal(t, withX.FloorDay, withE.FloorDay)
	})

	t.Run("no_excuses_marshals_unchanged", func(t *testing.T) {
		for name, ex := range map[string]map[string]string{"nil": nil, "empty": {}} {
			r := build(t, "dxd", ex)
			assert.Nilf(t, r.Excuses, "%s excuses must not create a map", name)
			b, err := json.Marshal(r)
			require.NoError(t, err)
			assert.NotContains(t, string(b), "excuses")
		}
	})

	t.Run("input_map_is_copied", func(t *testing.T) {
		in := map[string]string{"stretch": "travel"}
		r := build(t, "dex", in)
		in["stretch"] = "changed"
		assert.Equal(t, "travel", r.Excuses["stretch"])
	})

	t.Run("skip_ignores_excuses", func(t *testing.T) {
		r := BuildDayRecord(chain, CloseoutInput{
			LogicalDay: day, RecordedAt: day, Skip: true,
			Excuses: map[string]string{"stretch": "travel"},
		})
		assert.True(t, r.Missed)
		assert.Empty(t, r.Links)
		assert.Nil(t, r.Excuses)
	})
}

// TestFoldExcusesWithLinks: excuses folds with links. A correction naming
// links replaces both maps (absent excuses = none excused); its excuses, if
// any, set the reasons — regardless of map iteration order. The record body
// is never mutated.
func TestFoldExcusesWithLinks(t *testing.T) {
	body := func() DayRecord {
		return DayRecord{
			LogicalDate: "2026-12-20",
			Links:       map[string]string{"read": StatusDone, "stretch": StatusSkipped, "lights-out": StatusDone},
			Completed:   true,
			Corrections: []Correction{},
		}
	}
	excused := map[string]string{"read": StatusDone, "stretch": StatusExcused, "lights-out": StatusDone}

	t.Run("links_and_excuses_set_both", func(t *testing.T) {
		r := body()
		r.Corrections = append(r.Corrections, Correction{Fields: map[string]any{
			"links": excused, "excuses": map[string]string{"stretch": "travel"},
		}})
		f := r.Folded()
		assert.Equal(t, excused, f.Links)
		assert.Equal(t, map[string]string{"stretch": "travel"}, f.Excuses)
	})

	t.Run("json_decoded_types", func(t *testing.T) {
		var r DayRecord
		require.NoError(t, json.Unmarshal([]byte(`{"logical_date":"2026-12-20",
			"links":{"read":"done","stretch":"skipped","lights-out":"done"},"completed":true,
			"corrections":[{"at":"","fields":{"excuses":{"stretch":"guest room"},
			"links":{"read":"done","stretch":"excused","lights-out":"done"}},"reason":"","source":"user"}]}`), &r))
		f := r.Folded()
		assert.Equal(t, excused, f.Links)
		assert.Equal(t, map[string]string{"stretch": "guest room"}, f.Excuses)
	})

	t.Run("order_independent", func(t *testing.T) {
		r := body()
		r.Corrections = append(r.Corrections, Correction{Fields: map[string]any{
			"excuses": map[string]string{"stretch": "travel"}, "links": excused,
			"capacity": 4, "limiter_tag": "sore", "partial": false,
		}})
		for range 64 { // map iteration is randomized; the result must not be
			f := r.Folded()
			require.Equal(t, map[string]string{"stretch": "travel"}, f.Excuses)
			require.Equal(t, excused, f.Links)
		}
	})

	t.Run("links_without_excuses_clears_reasons", func(t *testing.T) {
		r := body()
		r.Links = maps.Clone(excused)
		r.Excuses = map[string]string{"stretch": "travel"}
		r.Corrections = append(r.Corrections, Correction{Fields: map[string]any{
			"links": map[string]string{"read": StatusDone, "stretch": StatusDone, "lights-out": StatusDone},
		}})
		f := r.Folded()
		assert.Equal(t, StatusDone, f.Links["stretch"])
		assert.Nil(t, f.Excuses)
	})

	t.Run("body_excuses_kept_without_corrections", func(t *testing.T) {
		r := body()
		r.Links = maps.Clone(excused)
		r.Excuses = map[string]string{"stretch": "travel"}
		r.Corrections = append(r.Corrections, Correction{Fields: map[string]any{"capacity": 2}})
		f := r.Folded()
		assert.Equal(t, map[string]string{"stretch": "travel"}, f.Excuses)
		assert.Equal(t, 2, f.Capacity)
	})

	t.Run("later_correction_wins", func(t *testing.T) {
		r := body()
		r.Corrections = append(r.Corrections,
			Correction{Fields: map[string]any{"links": excused, "excuses": map[string]string{"stretch": "travel"}}},
			Correction{Fields: map[string]any{"links": excused, "excuses": map[string]string{"stretch": "guest room"}}},
		)
		assert.Equal(t, map[string]string{"stretch": "guest room"}, r.Folded().Excuses)
	})

	t.Run("empty_excuses_folds_to_nil", func(t *testing.T) {
		r := body()
		r.Corrections = append(r.Corrections, Correction{Fields: map[string]any{
			"links": body().Links, "excuses": map[string]any{},
		}})
		assert.Nil(t, r.Folded().Excuses)
	})

	t.Run("ill_typed_excuses_ignored", func(t *testing.T) {
		r := body()
		r.Links = maps.Clone(excused)
		r.Excuses = map[string]string{"stretch": "travel"}
		r.Corrections = append(r.Corrections, Correction{Fields: map[string]any{"excuses": "travel"}})
		assert.Equal(t, map[string]string{"stretch": "travel"}, r.Folded().Excuses)
	})

	t.Run("body_untouched", func(t *testing.T) {
		r := body()
		r.Links = maps.Clone(excused)
		r.Excuses = map[string]string{"stretch": "travel"}
		r.Corrections = append(r.Corrections, Correction{Fields: map[string]any{
			"links": excused, "excuses": map[string]string{"stretch": "guest room"},
		}})
		f := r.Folded()
		f.Excuses["stretch"] = "mutated"
		assert.Equal(t, map[string]string{"stretch": "travel"}, r.Excuses)
		g := r.Folded()
		assert.Equal(t, "guest room", g.Excuses["stretch"])

		plain := body()
		plain.Excuses = map[string]string{"stretch": "travel"}
		pf := plain.Folded()
		pf.Excuses["stretch"] = "mutated"
		assert.Equal(t, "travel", plain.Excuses["stretch"], "Folded must deep-copy Excuses")
	})

	t.Run("excuses_is_foldable", func(t *testing.T) {
		assert.True(t, FoldableField("excuses"))
		assert.Empty(t, ImmutableCorrectionFields(Correction{Fields: map[string]any{
			"links": excused, "excuses": map[string]string{"stretch": "travel"},
		}}))
	})
}

// TestValidateCorrectionExcuses: a correction may not leave links and
// excuses disagreeing (Ex-12). Every refusal carries the one fixed copy.
func TestValidateCorrectionExcuses(t *testing.T) {
	excused := map[string]string{"read": StatusDone, "stretch": StatusExcused, "lights-out": StatusSkipped}
	cases := []struct {
		name      string
		fields    map[string]any
		wantCause CorrectionExcusesCause
		wantLink  string
	}{
		{name: "neither_field", fields: map[string]any{"capacity": 3}},
		{name: "no_fields", fields: nil},
		{name: "links_without_excused", fields: map[string]any{
			"links": map[string]string{"read": StatusDone, "stretch": StatusSkipped},
		}},
		{name: "valid_pair", fields: map[string]any{
			"links": excused, "excuses": map[string]string{"stretch": "travel"},
		}},
		{name: "valid_pair_json_decoded", fields: map[string]any{
			"links":   map[string]any{"read": "done", "stretch": "excused", "lights-out": "excused"},
			"excuses": map[string]any{"stretch": "travel", "lights-out": "guest room"},
		}},
		{name: "excuses_without_links", fields: map[string]any{
			"excuses": map[string]string{"stretch": "travel"},
		}, wantCause: CorrectionExcusesWithoutLinks},
		{name: "excused_without_reason", fields: map[string]any{
			"links": excused,
		}, wantCause: CorrectionExcusedWithoutReason, wantLink: "stretch"},
		{name: "excused_without_reason_other_link", fields: map[string]any{
			"links":   map[string]string{"read": StatusDone, "stretch": StatusExcused, "lights-out": StatusExcused},
			"excuses": map[string]string{"stretch": "travel"},
		}, wantCause: CorrectionExcusedWithoutReason, wantLink: "lights-out"},
		{name: "reason_for_non_excused", fields: map[string]any{
			"links":   excused,
			"excuses": map[string]string{"stretch": "travel", "lights-out": "guest room"},
		}, wantCause: CorrectionReasonWithoutExcused, wantLink: "lights-out"},
		{name: "empty_reason", fields: map[string]any{
			"links": excused, "excuses": map[string]string{"stretch": ""},
		}, wantCause: CorrectionEmptyReason, wantLink: "stretch"},
		{name: "blank_reason", fields: map[string]any{
			"links": excused, "excuses": map[string]string{"stretch": "   "},
		}, wantCause: CorrectionEmptyReason, wantLink: "stretch"},
		{name: "ill_typed_excuses", fields: map[string]any{
			"links": excused, "excuses": "travel",
		}, wantCause: CorrectionExcusesIllTyped},
		{name: "ill_typed_reason", fields: map[string]any{
			"links": excused, "excuses": map[string]any{"stretch": 3},
		}, wantCause: CorrectionExcusesIllTyped},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateCorrectionExcuses(Correction{Fields: tc.fields})
			if tc.wantCause == "" {
				require.NoError(t, err)
				return
			}
			var ce *CorrectionExcusesError
			require.ErrorAs(t, err, &ce)
			assert.Equal(t, tc.wantCause, ce.Cause)
			assert.Equal(t, tc.wantLink, ce.Link)
			assert.Equal(t, "Ex-12", ce.ID())
			assert.Equal(t, ex12Copy, err.Error())
			assert.NotContains(t, err.Error(), "Nothing was saved.")
		})
	}
}

// TestAmendInWindow: the narrow amend reaches 0 to window days back —
// today included (tonight's sealed day), the future excluded.
func TestAmendInWindow(t *testing.T) {
	today := excuseDay(t, "2026-12-25")
	cases := []struct {
		name   string
		target time.Time
		window int
		want   bool
	}{
		{"today_ok", today, 7, true},
		{"today_late_evening_ok", today.Add(23 * time.Hour), 7, true},
		{"yesterday_ok", AddDays(today, -1), 7, true},
		{"n_days_ok", AddDays(today, -7), 7, true},
		{"n_plus_one_refused", AddDays(today, -8), 7, false},
		{"future_refused", AddDays(today, 1), 7, false},
		{"window_zero_today_only", today, 0, true},
		{"window_zero_yesterday_refused", AddDays(today, -1), 0, false},
		{"custom_window", AddDays(today, -3), 3, true},
		{"custom_window_beyond", AddDays(today, -4), 3, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, AmendInWindow(tc.target, today, tc.window))
		})
	}
	// Backfill keeps its own rule: today is out of window there.
	assert.False(t, BackfillInWindow(today, today, 7))
}

// TestStreakUnaffectedByExcused: the same days recorded with x versus e on
// non-survival links give identical completion, streaks, adherence windows,
// error budget and status — excused links count days, not links.
func TestStreakUnaffectedByExcused(t *testing.T) {
	chain := excuseChain()
	chain.Links[2].Excusable = true // lights-out excusable too, for the e/x swap
	type day struct {
		date    string
		compact string // with x on the swappable non-survival links
	}
	days := []day{
		{"2026-11-20", "dxd"},
		{"2026-11-21", "dxx"},
		{"2026-11-22", "xdd"}, // survival skipped: a miss
		{"2026-11-23", "fxd"},
		{"2026-11-24", "dxx"},
		{"2026-11-26", "dxd"}, // gap on the 25th
		{"2026-11-27", "xxx"},
		{"2026-11-28", "xdx"},
		{"2026-11-29", "dfx"},
		{"2026-12-01", "dxd"},
		{"2026-12-02", "dxx"},
		{"2026-12-03", "fxx"},
	}
	build := func(t *testing.T, excuse bool) []DayRecord {
		t.Helper()
		out := make([]DayRecord, 0, len(days))
		for _, d := range days {
			compact := d.compact
			excuses := map[string]string{}
			if excuse {
				runes := []rune(compact)
				for i := 1; i < len(runes); i++ { // never the survival link
					if runes[i] == 'x' {
						runes[i] = 'e'
						excuses[chain.Links[i].Key] = "travel"
					}
				}
				compact = string(runes)
			}
			links, capacity, _, _, err := ParseCompact(chain, compact+" 3")
			require.NoError(t, err)
			specs := make([]ExcuseSpec, 0, len(excuses))
			for k, v := range excuses {
				specs = append(specs, ExcuseSpec{Link: k, Reason: v, Source: ExcuseSourceFlag})
			}
			resolved, err := ResolveExcuses(chain, links, specs)
			require.NoError(t, err)
			ld := excuseDay(t, d.date)
			out = append(out, BuildDayRecord(chain, CloseoutInput{
				LogicalDay: ld, RecordedAt: ld.Add(22 * time.Hour),
				Links: links, Excuses: resolved, Capacity: capacity,
			}))
		}
		return out
	}
	withX, withE := build(t, false), build(t, true)
	require.Len(t, withE, len(withX))

	sawExcused := false
	for i := range withX {
		assert.Equal(t, withX[i].Completed, withE[i].Completed, withX[i].LogicalDate)
		assert.Equal(t, withX[i].Missed, withE[i].Missed, withX[i].LogicalDate)
		assert.Equal(t, withX[i].FloorDay, withE[i].FloorDay, withX[i].LogicalDate)
		sawExcused = sawExcused || len(withE[i].Excuses) > 0
	}
	require.True(t, sawExcused, "the e ledger must actually carry excused links")

	assert.Equal(t, ComputeStreaks(withX, time.UTC), ComputeStreaks(withE, time.UTC))
	ref := excuseDay(t, "2026-12-03")
	for _, length := range []int{7, 30, 60, 90} {
		assert.Equal(t, windowStats(withX, ref, length, time.UTC), windowStats(withE, ref, length, time.UTC))
	}
	assert.Equal(t, errorBudget(withX, ref, 2, time.UTC), errorBudget(withE, ref, 2, time.UTC))
	assert.Equal(t, consecutiveMisses(withX, ref, time.UTC), consecutiveMisses(withE, ref, time.UTC))

	statusOf := func(recs []DayRecord) Status {
		return BuildStatus(StatusInput{Records: recs, Chain: chain, Loc: time.UTC})
	}
	// The excused summary is the one status field an excused link adds; every
	// streak, window, budget and gate number is identical.
	stX, stE := statusOf(withX), statusOf(withE)
	assert.Nil(t, stX.Excused30d, "no excuse, no summary")
	require.NotNil(t, stE.Excused30d, "the e ledger reports its excuses")
	stE.Excused30d = nil
	assert.Equal(t, stX, stE)
}
