package engine

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// linkRef is the reference logical day the per-link tests anchor to.
const linkRef = "2026-12-20"

// linkDay builds a folded day record for date from a compact string in
// chain's order (d done, f floor, x skipped, e excused), with the given
// reasons. It goes through ParseCompact and BuildDayRecord, so the record
// is exactly what a close-out would write.
func linkDay(t *testing.T, chain ChainConfig, date, chars string, excuses map[string]string) DayRecord {
	t.Helper()
	links, capacity, _, _, err := ParseCompact(chain, chars+" 3")
	require.NoError(t, err)
	d := excuseDay(t, date)
	return BuildDayRecord(chain, CloseoutInput{
		LogicalDay: d, RecordedAt: d.Add(22 * time.Hour),
		Links: links, Excuses: excuses, Capacity: capacity,
	})
}

// daysBack returns the YYYY-MM-DD n days before linkRef.
func daysBack(t *testing.T, n int) string {
	t.Helper()
	return DateString(AddDays(excuseDay(t, linkRef), -n))
}

// rowByKey returns the row for key, failing the test when it is absent.
func rowByKey(t *testing.T, rows []LinkWindow, key string) LinkWindow {
	t.Helper()
	for _, r := range rows {
		if r.Key == key {
			return r
		}
	}
	require.Failf(t, "missing row", "no per-link row for %q", key)
	return LinkWindow{}
}

// rowKeys returns the rows' keys in block order.
func rowKeys(rows []LinkWindow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Key
	}
	return out
}

// requireAdherence asserts a row's adherence is the given rate.
func requireAdherence(t *testing.T, want float64, row LinkWindow) {
	t.Helper()
	require.NotNilf(t, row.Adherence, "%s adherence must be set", row.Key)
	assert.InDeltaf(t, want, *row.Adherence, 1e-12, "%s adherence", row.Key)
}

// TestLinkWindowStats: the per-link block counts each link's states over
// the window, scores adherence as (done + floor) / (recorded − excused), and
// lists current links in chain order, then retired keys — reading every
// record as written.
func TestLinkWindowStats(t *testing.T) {
	ref := excuseDay(t, linkRef)

	t.Run("formula", func(t *testing.T) {
		chain := excuseChain() // read (survival), stretch (excusable), lights-out
		recs := []DayRecord{
			linkDay(t, chain, daysBack(t, 3), "ddx", nil),
			linkDay(t, chain, daysBack(t, 2), "dfx", nil),
			linkDay(t, chain, daysBack(t, 1), "fed", map[string]string{"stretch": "travel"}),
			linkDay(t, chain, daysBack(t, 0), "xxd", nil),
		}
		rows := LinkWindows(recs, chain, ref, 30, time.UTC)
		require.Equal(t, []string{"read", "stretch", "lights-out"}, rowKeys(rows))

		read := rows[0]
		assert.Equal(t, LinkWindow{
			Key: "read", Name: "Read in bed", InChain: true, Excusable: false,
			Recorded: 4, Done: 2, Floor: 1, Skipped: 1, Excused: 0,
			Adherence: read.Adherence, Excuses: []LinkExcuse{},
		}, read)
		requireAdherence(t, 3.0/4.0, read)

		stretch := rows[1]
		assert.Equal(t, "Stretch", stretch.Name)
		assert.True(t, stretch.InChain)
		assert.True(t, stretch.Excusable)
		assert.Equal(t, [5]int{4, 1, 1, 1, 1},
			[5]int{stretch.Recorded, stretch.Done, stretch.Floor, stretch.Skipped, stretch.Excused})
		requireAdherence(t, 2.0/3.0, stretch) // excused leaves the denominator
		assert.Equal(t, []LinkExcuse{{Date: daysBack(t, 1), Reason: "travel"}}, stretch.Excuses)

		lights := rows[2]
		assert.False(t, lights.Excusable)
		assert.Equal(t, 2, lights.Done)
		assert.Equal(t, 2, lights.Skipped)
		requireAdherence(t, 0.5, lights)
		assert.Nil(t, lights.ExcuseBudget, "no budget set, so no budget on the row")
	})

	t.Run("all_excused_is_not_applicable", func(t *testing.T) {
		chain := excuseChain()
		recs := []DayRecord{
			linkDay(t, chain, daysBack(t, 2), "ded", map[string]string{"stretch": "travel"}),
			linkDay(t, chain, daysBack(t, 1), "ded", map[string]string{"stretch": "guest room"}),
		}
		stretch := rowByKey(t, LinkWindows(recs, chain, ref, 30, time.UTC), "stretch")
		assert.Equal(t, 2, stretch.Recorded)
		assert.Equal(t, 2, stretch.Excused)
		assert.Nil(t, stretch.Adherence, "every recorded day excused: adherence n/a, never 0/0")
		b, err := json.Marshal(stretch)
		require.NoError(t, err)
		assert.Contains(t, string(b), `"adherence":null`)
	})

	t.Run("zero_recorded", func(t *testing.T) {
		chain := excuseChain()
		for name, recs := range map[string][]DayRecord{
			"no_records":    nil,
			"outside_range": {linkDay(t, chain, daysBack(t, 40), "ddd", nil)},
		} {
			rows := LinkWindows(recs, chain, ref, 30, time.UTC)
			require.Equalf(t, []string{"read", "stretch", "lights-out"}, rowKeys(rows), name)
			for _, r := range rows {
				assert.Zerof(t, r.Recorded, "%s/%s", name, r.Key)
				assert.Nilf(t, r.Adherence, "%s/%s", name, r.Key)
				assert.NotNilf(t, r.Excuses, "%s/%s excuses must render []", name, r.Key)
			}
		}
		// A zero ref (no recorded day at all) still lists every chain link.
		rows := LinkWindows(nil, chain, time.Time{}, 30, time.UTC)
		require.Len(t, rows, 3)
		b, err := json.Marshal(rows[0])
		require.NoError(t, err)
		assert.JSONEq(t, `{"key":"read","name":"Read in bed","in_chain":true,"excusable":false,
			"recorded":0,"done":0,"floor":0,"skipped":0,"excused":0,"adherence":null,"excuses":[]}`, string(b))
	})

	t.Run("link_added_mid_window", func(t *testing.T) {
		before := shapedChain([]string{"read", "stretch"}, "read", "stretch")
		after := shapedChain([]string{"read", "stretch", "lights-out"}, "read", "stretch")
		var recs []DayRecord
		for n := 9; n >= 5; n-- {
			recs = append(recs, linkDay(t, before, daysBack(t, n), "dd", nil))
		}
		for n := 4; n >= 0; n-- {
			recs = append(recs, linkDay(t, after, daysBack(t, n), "ddx", nil))
		}
		rows := LinkWindows(recs, after, ref, 30, time.UTC)
		require.Equal(t, []string{"read", "stretch", "lights-out"}, rowKeys(rows))
		assert.Equal(t, 10, rows[0].Recorded)
		lights := rows[2]
		assert.Equal(t, 5, lights.Recorded, "scored over the days it existed")
		assert.Equal(t, 5, lights.Skipped)
		requireAdherence(t, 0, lights)
	})

	t.Run("link_removed_mid_window", func(t *testing.T) {
		before := shapedChain([]string{"read", "stretch", "lights-out"}, "read", "stretch", "lights-out")
		after := shapedChain([]string{"read", "stretch"}, "read", "stretch")
		recs := []DayRecord{
			linkDay(t, before, daysBack(t, 6), "dde", map[string]string{"lights-out": "travel"}),
			linkDay(t, before, daysBack(t, 5), "ddd", nil),
			linkDay(t, before, daysBack(t, 4), "ddf", nil),
			linkDay(t, after, daysBack(t, 3), "dd", nil),
			linkDay(t, after, daysBack(t, 2), "dd", nil),
		}
		rows := LinkWindows(recs, after, ref, 30, time.UTC)
		require.Equal(t, []string{"read", "stretch", "lights-out"}, rowKeys(rows))
		retired := rows[2]
		assert.False(t, retired.InChain)
		assert.Equal(t, "lights-out", retired.Name, "a retired key's name is its key")
		assert.False(t, retired.Excusable)
		assert.Equal(t, 3, retired.Recorded)
		assert.Equal(t, 1, retired.Excused, "a past excused stays excused")
		assert.Equal(t, []LinkExcuse{{Date: daysBack(t, 6), Reason: "travel"}}, retired.Excuses)
		requireAdherence(t, 1, retired)
		assert.Equal(t, 5, rows[0].Recorded)
	})

	t.Run("reordered_chain", func(t *testing.T) {
		chain := excuseChain()
		recs := []DayRecord{
			linkDay(t, chain, daysBack(t, 2), "dex", map[string]string{"stretch": "travel"}),
			linkDay(t, chain, daysBack(t, 1), "fdd", nil),
		}
		reordered := excuseChain()
		reordered.Links = []Link{chain.Links[2], chain.Links[0], chain.Links[1]}
		orig := LinkWindows(recs, chain, ref, 30, time.UTC)
		rows := LinkWindows(recs, reordered, ref, 30, time.UTC)
		require.Equal(t, []string{"lights-out", "read", "stretch"}, rowKeys(rows))
		for _, key := range []string{"read", "stretch", "lights-out"} {
			assert.Equal(t, rowByKey(t, orig, key), rowByKey(t, rows, key), key)
		}
	})

	t.Run("skip_day_counts_nothing", func(t *testing.T) {
		chain := excuseChain()
		skip := BuildDayRecord(chain, CloseoutInput{LogicalDay: excuseDay(t, daysBack(t, 1)), Skip: true})
		require.Empty(t, skip.Links)
		recs := []DayRecord{skip, linkDay(t, chain, daysBack(t, 0), "ddd", nil)}
		for _, r := range LinkWindows(recs, chain, ref, 30, time.UTC) {
			assert.Equalf(t, 1, r.Recorded, "%s: the skip record adds nothing", r.Key)
		}
	})

	t.Run("partial_day_counts_present_links", func(t *testing.T) {
		chain := excuseChain()
		d := excuseDay(t, daysBack(t, 1))
		partial := BuildDayRecord(chain, CloseoutInput{
			LogicalDay: d, RecordedAt: d, Partial: true,
			Links: map[string]string{"read": StatusFloor},
		})
		rows := LinkWindows([]DayRecord{partial}, chain, ref, 30, time.UTC)
		assert.Equal(t, 1, rows[0].Recorded)
		assert.Equal(t, 1, rows[0].Floor)
		assert.Zero(t, rows[1].Recorded)
		assert.Zero(t, rows[2].Recorded)
	})

	t.Run("excuses_sorted_by_date", func(t *testing.T) {
		chain := excuseChain()
		recs := []DayRecord{ // deliberately out of date order
			linkDay(t, chain, daysBack(t, 1), "ded", map[string]string{"stretch": "guest room"}),
			linkDay(t, chain, daysBack(t, 12), "ded", map[string]string{"stretch": "travel"}),
			linkDay(t, chain, daysBack(t, 5), "ded", map[string]string{"stretch": "travel"}),
		}
		stretch := rowByKey(t, LinkWindows(recs, chain, ref, 30, time.UTC), "stretch")
		assert.Equal(t, []LinkExcuse{
			{Date: daysBack(t, 12), Reason: "travel"},
			{Date: daysBack(t, 5), Reason: "travel"},
			{Date: daysBack(t, 1), Reason: "guest room"},
		}, stretch.Excuses)
	})

	t.Run("window_bounds", func(t *testing.T) {
		chain := excuseChain()
		recs := []DayRecord{
			linkDay(t, chain, daysBack(t, 30), "ddd", nil), // one day before the window
			linkDay(t, chain, daysBack(t, 29), "ddd", nil), // first day in it
			linkDay(t, chain, daysBack(t, 0), "ddd", nil),  // ref
			linkDay(t, chain, daysBack(t, -1), "ddd", nil), // after ref
		}
		assert.Equal(t, 2, LinkWindows(recs, chain, ref, 30, time.UTC)[0].Recorded)
		w := windowStats(recs, ref, 30, time.UTC)
		assert.Equal(t, 2, w.DaysAccounted, "same bounds as the day-level window")
	})

	t.Run("unrecognized_state_ignored", func(t *testing.T) {
		chain := excuseChain()
		r := linkDay(t, chain, daysBack(t, 1), "ddd", nil)
		r.Links["stretch"] = "bogus"
		r.Links["journal"] = "bogus"
		rows := LinkWindows([]DayRecord{r}, chain, ref, 30, time.UTC)
		require.Equal(t, []string{"read", "stretch", "lights-out"}, rowKeys(rows))
		assert.Zero(t, rows[1].Recorded)
	})
}

// TestLinkWindowStats_ChainShapes: the per-link block works for any chain
// length and order — 1, 3 and 5 links, excusable links anywhere — with no
// link key hardcoded.
func TestLinkWindowStats_ChainShapes(t *testing.T) {
	ref := excuseDay(t, linkRef)
	cases := []struct {
		name     string
		chain    ChainConfig
		days     []string // compact strings, oldest first, ending at ref
		excusals map[string]string
	}{
		{
			name:  "one_link",
			chain: shapedChain([]string{"read"}, "read"),
			days:  []string{"d", "f", "x", "d"},
		},
		{
			name:     "three_links_excusable_first",
			chain:    shapedChain([]string{"stretch", "read", "lights-out"}, "read", "stretch"),
			days:     []string{"edd", "ddx", "efd", "xdd"},
			excusals: map[string]string{"stretch": "travel"},
		},
		{
			name:     "three_links_excusable_last",
			chain:    shapedChain([]string{"lights-out", "read", "stretch"}, "read", "stretch"),
			days:     []string{"dde", "xdd", "fde"},
			excusals: map[string]string{"stretch": "guest room"},
		},
		{
			name: "five_links_excusable_middle_and_last",
			chain: shapedChain([]string{"journal", "read", "stretch", "dock", "lights-out"},
				"read", "stretch", "lights-out"),
			days:     []string{"ddedd", "fdxde", "xdddd", "ddeex"},
			excusals: map[string]string{"stretch": "travel", "lights-out": "guest room"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			keys := tc.chain.LinkKeys()
			want, recs := shapeLedger(t, tc.chain, tc.days, tc.excusals)
			rows := LinkWindows(recs, tc.chain, ref, 30, time.UTC)
			require.Equal(t, keys, rowKeys(rows), "rows follow chain order")
			for _, r := range rows {
				assertShapeRow(t, tc.chain, *want[r.Key], tc.excusals[r.Key], r)
			}
		})
	}
}

// shapeLedger builds one record per compact string (oldest first, ending
// at linkRef) and tallies, independently of LinkWindows, each link's
// recorded / done / floor / skipped / excused days.
func shapeLedger(t *testing.T, chain ChainConfig, days []string, excusals map[string]string) (map[string]*[5]int, []DayRecord) {
	t.Helper()
	keys := chain.LinkKeys()
	want := map[string]*[5]int{}
	for _, k := range keys {
		want[k] = &[5]int{}
	}
	recs := make([]DayRecord, 0, len(days))
	for i, chars := range days {
		excuses := map[string]string{}
		for j, c := range chars {
			w := want[keys[j]]
			w[0]++
			switch c {
			case 'd':
				w[1]++
			case 'f':
				w[2]++
			case 'x':
				w[3]++
			case 'e':
				w[4]++
				excuses[keys[j]] = excusals[keys[j]]
			}
		}
		recs = append(recs, linkDay(t, chain, daysBack(t, len(days)-1-i), chars, excuses))
	}
	return want, recs
}

// assertShapeRow checks one row against its independent tally.
func assertShapeRow(t *testing.T, chain ChainConfig, want [5]int, reason string, r LinkWindow) {
	t.Helper()
	assert.Equalf(t, want, [5]int{r.Recorded, r.Done, r.Floor, r.Skipped, r.Excused}, r.Key)
	assert.Equal(t, r.Recorded, r.Done+r.Floor+r.Skipped+r.Excused)
	assert.Equal(t, chain.LinkExcusable(r.Key), r.Excusable)
	assert.Len(t, r.Excuses, r.Excused)
	for _, ex := range r.Excuses {
		assert.Equal(t, reason, ex.Reason)
	}
	if denom := r.Recorded - r.Excused; denom > 0 {
		requireAdherence(t, float64(r.Done+r.Floor)/float64(denom), r)
	} else {
		assert.Nil(t, r.Adherence)
	}
}

// TestExcuseBudgetFlag: an excuse budget flags a link whose excused days in
// its own trailing window exceed per_link — a flag only; with no budget
// nothing is flagged.
func TestExcuseBudgetFlag(t *testing.T) {
	ref := excuseDay(t, linkRef)
	withBudget := func(perLink, windowDays int) ChainConfig {
		c := excuseChain()
		c.ExcuseBudget = &ExcuseBudget{PerLink: perLink, WindowDays: windowDays}
		return c
	}
	excusedOn := func(chain ChainConfig, back ...int) []DayRecord {
		recs := make([]DayRecord, 0, len(back)+1)
		for _, n := range back {
			recs = append(recs, linkDay(t, chain, daysBack(t, n), "ded", map[string]string{"stretch": "travel"}))
		}
		return append(recs, linkDay(t, chain, daysBack(t, 25), "ddd", nil))
	}

	t.Run("over", func(t *testing.T) {
		chain := withBudget(2, 30)
		rows := LinkWindows(excusedOn(chain, 1, 3, 9), chain, ref, 30, time.UTC)
		assert.Equal(t, &LinkExcuseBudget{PerLink: 2, WindowDays: 30, Used: 3, Over: true},
			rowByKey(t, rows, "stretch").ExcuseBudget)
		assert.Equal(t, &LinkExcuseBudget{PerLink: 2, WindowDays: 30, Used: 0, Over: false},
			rowByKey(t, rows, "read").ExcuseBudget, "every row carries the budget")
		assert.False(t, rowByKey(t, rows, "lights-out").ExcuseBudget.Over)
	})

	t.Run("exactly_at_budget", func(t *testing.T) {
		chain := withBudget(2, 30)
		b := rowByKey(t, LinkWindows(excusedOn(chain, 1, 3), chain, ref, 30, time.UTC), "stretch").ExcuseBudget
		require.NotNil(t, b)
		assert.Equal(t, 2, b.Used)
		assert.False(t, b.Over, "at the budget is not over it")
	})

	t.Run("no_budget", func(t *testing.T) {
		chain := excuseChain()
		rows := LinkWindows(excusedOn(chain, 1, 3, 9, 12), chain, ref, 30, time.UTC)
		for _, r := range rows {
			assert.Nilf(t, r.ExcuseBudget, "%s: no budget, nothing flagged", r.Key)
			b, err := json.Marshal(r)
			require.NoError(t, err)
			assert.NotContains(t, string(b), "excuse_budget")
		}
	})

	t.Run("window_shorter_than_30", func(t *testing.T) {
		chain := withBudget(1, 7)
		recs := excusedOn(chain, 20, 10, 3)
		stretch := rowByKey(t, LinkWindows(recs, chain, ref, 30, time.UTC), "stretch")
		assert.Equal(t, 3, stretch.Excused, "the block still counts the 30-day window")
		assert.Equal(t, &LinkExcuseBudget{PerLink: 1, WindowDays: 7, Used: 1, Over: false}, stretch.ExcuseBudget)

		recs = append(recs, linkDay(t, chain, daysBack(t, 0), "ded", map[string]string{"stretch": "guest room"}))
		stretch = rowByKey(t, LinkWindows(recs, chain, ref, 30, time.UTC), "stretch")
		assert.Equal(t, &LinkExcuseBudget{PerLink: 1, WindowDays: 7, Used: 2, Over: true}, stretch.ExcuseBudget)
	})

	t.Run("retired_row_carries_budget", func(t *testing.T) {
		old := shapedChain([]string{"read", "stretch", "lights-out"}, "read", "lights-out")
		chain := shapedChain([]string{"read", "stretch"}, "read")
		chain.ExcuseBudget = &ExcuseBudget{PerLink: 1, WindowDays: 30}
		recs := []DayRecord{
			linkDay(t, old, daysBack(t, 2), "dde", map[string]string{"lights-out": "travel"}),
			linkDay(t, old, daysBack(t, 1), "dde", map[string]string{"lights-out": "travel"}),
		}
		retired := rowByKey(t, LinkWindows(recs, chain, ref, 30, time.UTC), "lights-out")
		assert.False(t, retired.InChain)
		assert.Equal(t, &LinkExcuseBudget{PerLink: 1, WindowDays: 30, Used: 2, Over: true}, retired.ExcuseBudget)
	})

	t.Run("evaluate_direct", func(t *testing.T) {
		chain := excuseChain()
		recs := excusedOn(chain, 0, 6, 7)
		assert.Equal(t, LinkExcuseBudget{PerLink: 1, WindowDays: 7, Used: 2, Over: true},
			EvaluateExcuseBudget(recs, ExcuseBudget{PerLink: 1, WindowDays: 7}, "stretch", ref, nil))
		assert.Equal(t, LinkExcuseBudget{PerLink: 1, WindowDays: 7, Used: 0, Over: false},
			EvaluateExcuseBudget(recs, ExcuseBudget{PerLink: 1, WindowDays: 7}, "read", ref, time.UTC))
	})
}

// TestStatusExcusedSummary: the status summary counts excused link-days in
// the trailing window, sorted by date then chain order (retired keys last),
// and is nil when nothing was excused.
func TestStatusExcusedSummary(t *testing.T) {
	ref := excuseDay(t, linkRef)
	old := shapedChain([]string{"read", "stretch", "lights-out", "journal"}, "read", "stretch", "lights-out", "journal")
	chain := excuseChain()
	chain.Links[2].Excusable = true

	t.Run("count_and_order", func(t *testing.T) {
		recs := []DayRecord{
			linkDay(t, old, daysBack(t, 2), "deee", map[string]string{
				"stretch": "travel", "lights-out": "travel", "journal": "guest room",
			}),
			linkDay(t, chain, daysBack(t, 0), "ded", map[string]string{"stretch": "guest room"}),
			linkDay(t, chain, daysBack(t, 8), "ddd", nil),
			linkDay(t, chain, daysBack(t, 9), "dde", map[string]string{"lights-out": "travel"}),
		}
		s := ExcusedSummaryFor(recs, chain, ref, 30, time.UTC)
		require.NotNil(t, s)
		assert.Equal(t, 5, s.Count)
		assert.Equal(t, []ExcusedReason{
			{Date: daysBack(t, 9), Link: "lights-out", Reason: "travel"},
			{Date: daysBack(t, 2), Link: "stretch", Reason: "travel"},
			{Date: daysBack(t, 2), Link: "lights-out", Reason: "travel"},
			{Date: daysBack(t, 2), Link: "journal", Reason: "guest room"}, // retired: last on its date
			{Date: daysBack(t, 0), Link: "stretch", Reason: "guest room"},
		}, s.Reasons)
	})

	t.Run("json_shape", func(t *testing.T) {
		recs := []DayRecord{
			linkDay(t, chain, daysBack(t, 1), "ded", map[string]string{"stretch": "travel"}),
		}
		b, err := json.Marshal(ExcusedSummaryFor(recs, chain, ref, 30, time.UTC))
		require.NoError(t, err)
		assert.JSONEq(t, `{"count":1,"reasons":[{"date":"`+daysBack(t, 1)+`","link":"stretch","reason":"travel"}]}`,
			string(b))
	})

	t.Run("trailing_window_only", func(t *testing.T) {
		recs := []DayRecord{
			linkDay(t, chain, daysBack(t, 30), "ded", map[string]string{"stretch": "travel"}),
			linkDay(t, chain, daysBack(t, 29), "ded", map[string]string{"stretch": "guest room"}),
		}
		s := ExcusedSummaryFor(recs, chain, ref, 30, time.UTC)
		require.NotNil(t, s)
		assert.Equal(t, 1, s.Count)
		assert.Equal(t, daysBack(t, 29), s.Reasons[0].Date)
	})

	t.Run("nil_when_none", func(t *testing.T) {
		assert.Nil(t, ExcusedSummaryFor(nil, chain, ref, 30, time.UTC))
		assert.Nil(t, ExcusedSummaryFor(nil, chain, time.Time{}, 30, nil))
		recs := []DayRecord{
			linkDay(t, chain, daysBack(t, 1), "dxd", nil),
			linkDay(t, chain, daysBack(t, 40), "ded", map[string]string{"stretch": "travel"}),
		}
		assert.Nil(t, ExcusedSummaryFor(recs, chain, ref, 30, time.UTC))
	})

	t.Run("excused_stays_after_chain_change", func(t *testing.T) {
		recs := []DayRecord{linkDay(t, chain, daysBack(t, 1), "ded", map[string]string{"stretch": "travel"})}
		later := excuseChain()
		later.Links[1].Excusable = false
		s := ExcusedSummaryFor(recs, later, ref, 30, time.UTC)
		require.NotNil(t, s)
		assert.Equal(t, []ExcusedReason{{Date: daysBack(t, 1), Link: "stretch", Reason: "travel"}}, s.Reasons)
	})
}
