package clockmark

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParse_Valid pins the full derived surface of every accepted mark: the
// hour/minute split, minutes-since-midnight, the canonical zero-padded String,
// and the daily Cron rendering. The "7:5", "+7:30", and " 07:30 " rows lock the
// three leniencies Parse inherits from strconv.Atoi and the outer trim.
func TestParse_Valid(t *testing.T) {
	tests := []struct {
		name       string
		in         string
		hour, min  int
		minutes    int
		wantString string
		wantCron   string
	}{
		{"midnight", "00:00", 0, 0, 0, "00:00", "0 0 * * *"},
		{"morning", "07:30", 7, 30, 450, "07:30", "30 7 * * *"},
		{"evening bell", "21:30", 21, 30, 1290, "21:30", "30 21 * * *"},
		{"last minute", "23:59", 23, 59, 1439, "23:59", "59 23 * * *"},
		{"unpadded canonicalizes", "7:5", 7, 5, 425, "07:05", "5 7 * * *"},
		{"outer whitespace trimmed", " 07:30 ", 7, 30, 450, "07:30", "30 7 * * *"},
		{"leading plus accepted", "+7:30", 7, 30, 450, "07:30", "30 7 * * *"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := Parse(tc.in)
			require.NoError(t, err)
			assert.Equal(t, tc.hour, m.Hour(), "Hour()")
			assert.Equal(t, tc.min, m.Minute(), "Minute()")
			assert.Equal(t, tc.minutes, m.Minutes(), "Minutes()")
			assert.Equal(t, tc.wantString, m.String(), "String()")
			assert.Equal(t, tc.wantCron, m.Cron(), "Cron()")
		})
	}
}

// TestParse_Invalid covers every rejection branch: wrong shape, an extra colon,
// out-of-range or negative fields, non-numeric fields, and — the canonical
// tightening this package introduces — inner whitespace.
func TestParse_Invalid(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{"empty", ""},
		{"blank", "   "},
		{"no colon", "12"},
		{"missing minute", "12:"},
		{"missing hour", ":30"},
		{"extra colon", "12:30:00"},
		{"hour too large", "24:00"},
		{"minute too large", "12:60"},
		{"negative hour", "-1:00"},
		{"negative minute", "12:-5"},
		{"non-numeric", "aa:bb"},
		{"non-numeric minute", "12:xx"},
		{"inner whitespace both", "12 : 30"},
		{"inner whitespace hour", "12 :30"},
		{"inner whitespace minute", "12: 30"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.in)
			require.Error(t, err, "expected %q to be rejected", tc.in)
		})
	}
}

// TestMark_At places the mark on now's calendar date and location, reading
// nothing from now but its year/month/day and zone: the same mark resolves the
// same civil time whatever the wall time or day the fire runs on.
func TestMark_At(t *testing.T) {
	m, err := Parse("06:30")
	require.NoError(t, err)

	// A fire at any wall time on 2026-07-06 resolves 06:30 that day.
	now := time.Date(2026, 7, 6, 15, 42, 17, 999, time.UTC)
	assert.Equal(t, time.Date(2026, 7, 6, 6, 30, 0, 0, time.UTC), m.At(now),
		"the mark lands on now's date with seconds and nanoseconds zeroed")

	// The zero mark is midnight of now's date.
	var midnight Mark
	assert.Equal(t, time.Date(2026, 7, 6, 0, 0, 0, 0, time.UTC), midnight.At(now))

	// now's location is preserved, not flattened to UTC.
	loc := time.FixedZone("test", 5*3600)
	got := m.At(time.Date(2026, 3, 1, 9, 0, 0, 0, loc))
	assert.Equal(t, time.Date(2026, 3, 1, 6, 30, 0, 0, loc), got)
	assert.Equal(t, loc, got.Location(), "the mark keeps now's location")
}

// TestCronOfMinutes renders minutes since midnight as a daily cron, and matches
// Mark.Cron for every mark so the two renderings can never drift.
func TestCronOfMinutes(t *testing.T) {
	cases := []struct {
		total int
		want  string
	}{
		{0, "0 0 * * *"},
		{450, "30 7 * * *"},
		{1290, "30 21 * * *"},
		{1439, "59 23 * * *"},
	}
	for _, tc := range cases {
		assert.Equalf(t, tc.want, CronOfMinutes(tc.total), "CronOfMinutes(%d)", tc.total)
	}

	// Mark.Cron delegates to CronOfMinutes, so the two agree for every mark.
	for h := range 24 {
		for mm := range 60 {
			m := Mark{hour: h, minute: mm}
			assert.Equalf(t, CronOfMinutes(m.Minutes()), m.Cron(), "Cron vs CronOfMinutes for %02d:%02d", h, mm)
		}
	}
}

// TestMark_ZeroValueIsMidnight documents that the zero Mark is a usable 00:00.
func TestMark_ZeroValueIsMidnight(t *testing.T) {
	var m Mark
	assert.Equal(t, 0, m.Hour())
	assert.Equal(t, 0, m.Minute())
	assert.Equal(t, 0, m.Minutes())
	assert.Equal(t, "00:00", m.String())
	assert.Equal(t, "0 0 * * *", m.Cron())
}

// TestParse_RoundTrip proves String is the exact inverse of Parse for every
// valid mark: Parse(m.String()) recovers m.
func TestParse_RoundTrip(t *testing.T) {
	for h := range 24 {
		for mm := range 60 {
			want := Mark{hour: h, minute: mm}
			got, err := Parse(want.String())
			require.NoErrorf(t, err, "String()=%q should re-parse", want.String())
			assert.Equalf(t, want, got, "round-trip of %02d:%02d", h, mm)
		}
	}
}

// TestMostRecentMark pins the occurrence resolver the scheduled nudges key on
// (ADR-0017 §2): the latest mark at or before now on an allowed weekday,
// resolved by calendar date so a daylight-saving change never moves its
// wall-clock time.
func TestMostRecentMark(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	monSat := []int{1, 2, 3, 4, 5, 6}
	four := Mark{hour: 16}

	t.Run("today_after_mark", func(t *testing.T) {
		// Wednesday 2026-07-22 17:30 → today's 16:00.
		now := time.Date(2026, 7, 22, 17, 30, 0, 0, time.UTC)
		assert.Equal(t, time.Date(2026, 7, 22, 16, 0, 0, 0, time.UTC), MostRecent(now, four, monSat))
		assert.Equal(t, time.Date(2026, 7, 22, 16, 0, 0, 0, time.UTC), MostRecent(now, four, nil),
			"an empty weekday list is every day")
	})

	t.Run("exactly_at_mark_is_today", func(t *testing.T) {
		now := time.Date(2026, 7, 22, 16, 0, 0, 0, time.UTC)
		assert.Equal(t, now, MostRecent(now, four, monSat), "the mark itself is at-or-before now")
	})

	t.Run("before_mark_uses_previous_day", func(t *testing.T) {
		// Wednesday 09:00 is before the mark → Tuesday's 16:00.
		now := time.Date(2026, 7, 22, 9, 0, 0, 0, time.UTC)
		assert.Equal(t, time.Date(2026, 7, 21, 16, 0, 0, 0, time.UTC), MostRecent(now, four, monSat))
	})

	t.Run("sunday_resolves_to_saturday", func(t *testing.T) {
		// Sunday 2026-07-26 at 17:00 under Monday–Saturday → Saturday 2026-07-25 16:00.
		now := time.Date(2026, 7, 26, 17, 0, 0, 0, time.UTC)
		require.Equal(t, time.Sunday, now.Weekday())
		got := MostRecent(now, four, monSat)
		assert.Equal(t, time.Date(2026, 7, 25, 16, 0, 0, 0, time.UTC), got)
		assert.Equal(t, time.Saturday, got.Weekday())

		// Monday before the mark walks past Sunday as well.
		mon := time.Date(2026, 7, 27, 8, 0, 0, 0, time.UTC)
		assert.Equal(t, time.Date(2026, 7, 25, 16, 0, 0, 0, time.UTC), MostRecent(mon, four, monSat))
	})

	t.Run("single_weekday_walks_back_a_week", func(t *testing.T) {
		// A Saturday-only 09:00 mark, asked on Saturday 08:00, is last Saturday.
		nine := Mark{hour: 9}
		now := time.Date(2026, 7, 25, 8, 0, 0, 0, time.UTC)
		assert.Equal(t, time.Date(2026, 7, 18, 9, 0, 0, 0, time.UTC), MostRecent(now, nine, []int{6}))
	})

	t.Run("invalid_weekdays_ignored", func(t *testing.T) {
		now := time.Date(2026, 7, 26, 17, 0, 0, 0, time.UTC) // Sunday
		assert.Equal(t, time.Date(2026, 7, 26, 16, 0, 0, 0, time.UTC), MostRecent(now, four, []int{-1, 9}),
			"a list holding no valid day reads as every day")
		assert.Equal(t, time.Date(2026, 7, 25, 16, 0, 0, 0, time.UTC), MostRecent(now, four, []int{7, 6}),
			"out-of-range values are dropped, the valid ones kept")
	})

	t.Run("dst_boundary", func(t *testing.T) {
		// DST starts Sunday 2026-03-08 in New York. Monday 2026-03-09 10:00 EDT,
		// before the mark, resolves to Sunday 16:00 EDT — the wall-clock 16:00 on
		// the calendar day, not "24 hours before today's mark".
		now := time.Date(2026, 3, 9, 10, 0, 0, 0, ny)
		got := MostRecent(now, four, nil)
		assert.Equal(t, time.Date(2026, 3, 8, 16, 0, 0, 0, ny), got)
		assert.Equal(t, 16, got.Hour())

		// DST ends Sunday 2026-11-01. Monday 2026-11-02 10:00 EST resolves to
		// Sunday 16:00 EST; Saturday's 16:00 EDT across the change is 25 hours
		// before Sunday's.
		now = time.Date(2026, 11, 2, 10, 0, 0, 0, ny)
		got = MostRecent(now, four, nil)
		assert.Equal(t, time.Date(2026, 11, 1, 16, 0, 0, 0, ny), got)
		sat := MostRecent(got.Add(-time.Minute), four, nil)
		assert.Equal(t, time.Date(2026, 10, 31, 16, 0, 0, 0, ny), sat)
		assert.Equal(t, 25*time.Hour, got.Sub(sat), "calendar-day stepping keeps 16:00 across the change")
	})
}

// FuzzParse asserts Parse never panics and that every accepted mark satisfies
// the type's invariants: in-range fields, Minutes == h*60+m, and a String that
// re-parses to the same Mark.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{"", "12", "07:30", "12 : 30", "24:00", "23:59", " 1:2 ", "aa:bb", "12:30:99", "+7:-0"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		m, err := Parse(s)
		if err != nil {
			return
		}
		assert.GreaterOrEqual(t, m.Hour(), 0)
		assert.LessOrEqual(t, m.Hour(), 23)
		assert.GreaterOrEqual(t, m.Minute(), 0)
		assert.LessOrEqual(t, m.Minute(), 59)
		assert.Equal(t, m.Hour()*60+m.Minute(), m.Minutes())
		reparsed, err := Parse(m.String())
		require.NoError(t, err, "canonical String must re-parse")
		assert.Equal(t, m, reparsed, "String round-trip")
	})
}
