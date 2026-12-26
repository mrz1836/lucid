package weighin

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/nudge"
	"github.com/mrz1836/lucid/internal/observations"
)

// measEvent builds a KindMeasurement reading with the payload shape
// `lucid obs measurement <metric> <value> [<unit>]` writes. An empty unit is
// left out of the payload, as the parser leaves it out.
func measEvent(id, date, metric, value, unit string) observations.Event {
	payload := map[string]any{"metric": metric, "value": value}
	if unit != "" {
		payload["unit"] = unit
	}
	return observations.Event{ID: id, Kind: observations.KindMeasurement, LogicalDate: date, Payload: payload}
}

// measVoid builds the void `lucid obs void <target>` writes, filed under date.
func measVoid(id, date, target string) observations.Event {
	return observations.Event{
		ID: id, Kind: observations.KindMeasurement, LogicalDate: date,
		Payload: map[string]any{}, Tags: []string{},
		Refs: map[string]any{observations.RefCorrects: target, observations.RefVoid: true},
	}
}

// weighDay is Saturday 2026-01-03, the weigh-in's logical date in these tests.
func weighDay() time.Time { return time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC) }

// TestLastWeight pins the fold-aware last reading (ADR-0017 §4, D7): the last
// weight row of the measurement export's builder on or before today, rendered
// as the value and unit as recorded and the day as "Jan 2" — with the year when
// it falls in another year than today's.
func TestLastWeight(t *testing.T) {
	t.Run("reading", func(t *testing.T) {
		got, ok := LastWeight([]observations.Event{
			measEvent("obs_2026_01_01_001", "2026-01-01", "weight", "168.9", "lb"),
			measEvent("obs_2026_01_02_001", "2026-01-02", "weight", "170.2", "lb"),
		}, weighDay())
		require.True(t, ok)
		assert.Equal(t, Reading{Weight: "170.2 lb", Date: "Jan 2", LogicalDate: "2026-01-02", ID: "obs_2026_01_02_001"}, got)
		assert.Equal(t, map[string]string{
			nudge.PlaceholderLastWeight: "170.2 lb",
			nudge.PlaceholderLastDate:   "Jan 2",
		}, got.values())
	})

	t.Run("no_reading", func(t *testing.T) {
		got, ok := LastWeight(nil, weighDay())
		assert.False(t, ok)
		assert.Equal(t, Reading{}, got)
		assert.Equal(t, map[string]string{
			nudge.PlaceholderLastWeight: "",
			nudge.PlaceholderLastDate:   "",
		}, got.values(), "with no reading both placeholders are empty, so the line drops")
	})

	t.Run("voided_latest_uses_previous", func(t *testing.T) {
		got, ok := LastWeight([]observations.Event{
			measEvent("obs_2026_01_01_001", "2026-01-01", "weight", "168.9", "lb"),
			measEvent("obs_2026_01_02_001", "2026-01-02", "weight", "170.2", "lb"),
			// The void is filed later than the reading it retracts.
			measVoid("obs_2026_01_03_001", "2026-01-03", "obs_2026_01_02_001"),
		}, weighDay())
		require.True(t, ok)
		assert.Equal(t, "168.9 lb", got.Weight, "a voided latest reading never shows; the one before it does")
		assert.Equal(t, "Jan 1", got.Date)
	})

	t.Run("void_and_reentry_uses_reentry", func(t *testing.T) {
		got, ok := LastWeight([]observations.Event{
			measEvent("obs_2026_01_02_001", "2026-01-02", "weight", "170.2", "lb"),
			measVoid("obs_2026_01_02_002", "2026-01-02", "obs_2026_01_02_001"),
			measEvent("obs_2026_01_02_003", "2026-01-02", "weight", "170.4", "lb"),
		}, weighDay())
		require.True(t, ok)
		assert.Equal(t, "170.4 lb", got.Weight, "the re-logged value on its day is the one shown")
		assert.Equal(t, "obs_2026_01_02_003", got.ID)
	})

	t.Run("other_metrics_ignored", func(t *testing.T) {
		got, ok := LastWeight([]observations.Event{
			measEvent("obs_2026_01_01_001", "2026-01-01", "weight", "168.9", "lb"),
			measEvent("obs_2026_01_02_001", "2026-01-02", "bp-systolic", "121", "mmHg"),
			measEvent("obs_2026_01_02_002", "2026-01-02", "weight", "heavy", "lb"), // non-numeric: skipped
			measEvent("obs_2026_01_04_001", "2026-01-04", "weight", "171.0", "lb"), // after today: never shown
			{ID: "obs_2026_01_02_003", Kind: observations.KindWorkout, LogicalDate: "2026-01-02", Payload: map[string]any{"metric": "weight", "value": "1"}},
		}, weighDay())
		require.True(t, ok)
		assert.Equal(t, "168.9 lb", got.Weight)
		assert.Equal(t, "Jan 1", got.Date)
	})

	t.Run("prior_year_date_has_year", func(t *testing.T) {
		got, ok := LastWeight([]observations.Event{
			measEvent("obs_2025_12_27_001", "2025-12-27", "weight", "169.5", "lb"),
		}, weighDay())
		require.True(t, ok)
		assert.Equal(t, "Dec 27, 2025", got.Date, "a reading from another year carries its year")

		same, ok := LastWeight([]observations.Event{
			measEvent("obs_2025_12_27_001", "2025-12-27", "weight", "169.5", "lb"),
		}, time.Date(2025, 12, 27, 0, 0, 0, 0, time.UTC))
		require.True(t, ok)
		assert.Equal(t, "Dec 27", same.Date, "a reading in today's year does not")
	})

	t.Run("unit_missing", func(t *testing.T) {
		got, ok := LastWeight([]observations.Event{
			measEvent("obs_2026_01_02_001", "2026-01-02", "weight", "77.1", ""),
		}, weighDay())
		require.True(t, ok)
		assert.Equal(t, "77.1", got.Weight, "a reading logged with no unit shows the value alone")
	})
}

// TestReadingDay_UnparseableDateIsEmpty: a date that does not parse renders
// empty rather than a wrong day, so the line drops.
func TestReadingDay_UnparseableDateIsEmpty(t *testing.T) {
	assert.Empty(t, readingDay("not-a-date", weighDay()))
}
