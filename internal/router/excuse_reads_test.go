package router

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/storage"
)

// The excused-link read surfaces over a synthetic Ledger: read is the survival
// link, stretch is excusable, lights-out is not (excuseTestChain). Every
// close-out goes through the router, so each test reads what a real close-out
// wrote.

// excuseReadsSeed closes out one December 2026 evening with the given link
// states and reasons.
func excuseReadsSeed(t *testing.T, r *Router, day int, links, excuses map[string]string) {
	t.Helper()
	_, err := r.Closeout(CloseoutRequest{
		Now: atUTC(2026, 12, day, 22, 0), Links: links, Excuses: excuses, Capacity: 3, Journal: "seeded",
	})
	require.NoError(t, err)
}

// excuseReadsRouter boots the synthetic Ledger, optionally with an excuse
// budget, and seeds four evenings: stretch is excused on the 1st (travel) and
// the 4th (guest room) and skipped on the 2nd; lights-out is skipped on the
// 4th.
//
//	read:       d d f d → done 3, floor 1            → 100% (4 of 4)
//	stretch:    e x d e → done 1, skipped 1, exc. 2  → 50% (1 of 2)
//	lights-out: d f d x → done 2, floor 1, skipped 1 → 75% (3 of 4)
func excuseReadsRouter(t *testing.T, budget *engine.ExcuseBudget) (*Router, *storage.Adapter, string) {
	t.Helper()
	r, a, home := newBootedRouter(t)
	require.NoError(t, a.ScaffoldEngine())
	chain := excuseTestChain()
	chain.ExcuseBudget = budget
	require.NoError(t, a.WriteChainConfig(chain))

	excuseReadsSeed(t, r, 1, excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
		map[string]string{"stretch": "travel"})
	excuseReadsSeed(t, r, 2, excuseLinks(engine.StatusDone, engine.StatusSkipped, engine.StatusFloor), nil)
	excuseReadsSeed(t, r, 3, excuseLinks(engine.StatusFloor, engine.StatusDone, engine.StatusDone), nil)
	excuseReadsSeed(t, r, 4, excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusSkipped),
		map[string]string{"stretch": "guest room"})
	return r, a, home
}

// excuseReadsNow is the instant every read in these tests runs at.
func excuseReadsNow() time.Time { return atUTC(2026, 12, 5, 9, 0) }

// afterLine returns the lines that follow the first line with the given
// prefix, failing the test when there is none.
func afterLine(t *testing.T, lines []string, prefix string) []string {
	t.Helper()
	for i, l := range lines {
		if strings.HasPrefix(l, prefix) {
			return lines[i+1:]
		}
	}
	require.Failf(t, "line not found", "no line starting %q in %q", prefix, lines)
	return nil
}

// metricsLinkRows decodes the links[] rows of a metrics projection as the JSON
// a script reads, keeping each row's raw fields so an absent key is visible.
func metricsLinkRows(t *testing.T, m engine.Metrics) []map[string]json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(m)
	require.NoError(t, err)
	var top map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &top))
	require.Contains(t, top, "links")
	var rows []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(top["links"], &rows))
	return rows
}

// TestMetricsLinksBlock covers the metrics per-link block: the prose block
// right after the error-budget line, its JSON rows, the excuse-budget
// watch-out (flag only), a key no longer in the chain, and the n/a adherence of
// a link whose every recorded day is excused.
func TestMetricsLinksBlock(t *testing.T) {
	t.Run("human", func(t *testing.T) {
		r, _, _ := excuseReadsRouter(t, nil)
		res, err := r.Metrics(excuseReadsNow())
		require.NoError(t, err)
		assert.Equal(t, []string{
			"Links, last 30 days:",
			"  read — done 3, floor 1, skipped 0, excused 0; adherence 100% (4 of 4).",
			"  stretch — done 1, floor 0, skipped 1, excused 2; adherence 50% (1 of 2).",
			"    excused 2026-12-01: travel",
			"    excused 2026-12-04: guest room",
			"  lights-out — done 2, floor 1, skipped 1, excused 0; adherence 75% (3 of 4).",
		}, afterLine(t, res.Lines, "Error budget:"), "the block follows the error-budget line")
	})

	t.Run("json", func(t *testing.T) {
		r, _, _ := excuseReadsRouter(t, nil)
		res, err := r.Metrics(excuseReadsNow())
		require.NoError(t, err)

		rows := metricsLinkRows(t, res.Metrics)
		require.Len(t, rows, 3)
		assert.JSONEq(t, `{"key":"read","name":"Read","in_chain":true,"excusable":false,"recorded":4,`+
			`"done":3,"floor":1,"skipped":0,"excused":0,"adherence":1,"excuses":[]}`, mustJSON(t, rows[0]))
		assert.JSONEq(t, `{"key":"stretch","name":"Stretch","in_chain":true,"excusable":true,"recorded":4,`+
			`"done":1,"floor":0,"skipped":1,"excused":2,"adherence":0.5,`+
			`"excuses":[{"date":"2026-12-01","reason":"travel"},{"date":"2026-12-04","reason":"guest room"}]}`,
			mustJSON(t, rows[1]))
		assert.JSONEq(t, `{"key":"lights-out","name":"Lights out","in_chain":true,"excusable":false,"recorded":4,`+
			`"done":2,"floor":1,"skipped":1,"excused":0,"adherence":0.75,"excuses":[]}`, mustJSON(t, rows[2]))

		// The block sits between gates and anchors in the projection.
		raw, err := json.Marshal(res.Metrics)
		require.NoError(t, err)
		s := string(raw)
		assert.Less(t, strings.Index(s, `"gates":`), strings.Index(s, `"links":`))
		assert.Less(t, strings.Index(s, `"links":`), strings.Index(s, `"anchors":`))
	})

	t.Run("excuse_budget_over", func(t *testing.T) {
		r, _, home := excuseReadsRouter(t, &engine.ExcuseBudget{PerLink: 1, WindowDays: 30})
		before := excuseLedgerHashes(t, home)
		res, err := r.Metrics(excuseReadsNow())
		require.NoError(t, err)
		assert.Equal(t, before, excuseLedgerHashes(t, home), "metrics writes nothing")

		tail := afterLine(t, res.Lines, "  lights-out — ")
		assert.Equal(t, []string{
			"Excuse budget: stretch over — 2 excused in the last 30 days against a budget of 1 (a Retro watch-out).",
		}, tail, "one watch-out, for the link over budget, after the block")

		rows := metricsLinkRows(t, res.Metrics)
		require.Len(t, rows, 3)
		assert.JSONEq(t, `{"per_link":1,"window_days":30,"used":0,"over":false}`, string(rows[0]["excuse_budget"]))
		assert.JSONEq(t, `{"per_link":1,"window_days":30,"used":2,"over":true}`, string(rows[1]["excuse_budget"]))
		assert.JSONEq(t, `{"per_link":1,"window_days":30,"used":0,"over":false}`, string(rows[2]["excuse_budget"]))
	})

	t.Run("no_budget_no_flag", func(t *testing.T) {
		r, _, _ := excuseReadsRouter(t, nil)
		res, err := r.Metrics(excuseReadsNow())
		require.NoError(t, err)
		for _, l := range res.Lines {
			assert.NotContains(t, l, "Excuse budget", "no budget, no watch-out")
		}
		for _, row := range metricsLinkRows(t, res.Metrics) {
			assert.NotContains(t, row, "excuse_budget", "no budget, no per-link budget field")
		}
	})

	t.Run("retired_link_listed", func(t *testing.T) {
		r, a, _ := excuseReadsRouter(t, nil)
		chain := excuseTestChain()
		chain.Links = chain.Links[:2] // lights-out leaves the chain at a Retro
		require.NoError(t, a.WriteChainConfig(chain))

		res, err := r.Metrics(excuseReadsNow())
		require.NoError(t, err)
		assert.Equal(t, []string{
			"Links, last 30 days:",
			"  read — done 3, floor 1, skipped 0, excused 0; adherence 100% (4 of 4).",
			"  stretch — done 1, floor 0, skipped 1, excused 2; adherence 50% (1 of 2).",
			"    excused 2026-12-01: travel",
			"    excused 2026-12-04: guest room",
			"  lights-out (no longer in the chain) — done 2, floor 1, skipped 1, excused 0; adherence 75% (3 of 4).",
		}, afterLine(t, res.Lines, "Error budget:"))

		rows := metricsLinkRows(t, res.Metrics)
		require.Len(t, rows, 3)
		assert.JSONEq(t, `{"key":"lights-out","name":"lights-out","in_chain":false,"excusable":false,"recorded":4,`+
			`"done":2,"floor":1,"skipped":1,"excused":0,"adherence":0.75,"excuses":[]}`, mustJSON(t, rows[2]))
	})

	t.Run("not_applicable", func(t *testing.T) {
		r, _, _ := excuseTestRouter(t)
		excuseReadsSeed(t, r, 1, excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
			map[string]string{"stretch": "travel"})
		excuseReadsSeed(t, r, 2, excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusFloor),
			map[string]string{"stretch": "guest room"})

		res, err := r.Metrics(excuseReadsNow())
		require.NoError(t, err)
		assert.Contains(t, res.Lines,
			"  stretch — done 0, floor 0, skipped 0, excused 2; adherence n/a — every recorded day excused.")
		rows := metricsLinkRows(t, res.Metrics)
		require.Len(t, rows, 3)
		assert.Equal(t, "null", string(rows[1]["adherence"]), "n/a is JSON null, never a divide-by-zero")
		assert.Equal(t, "2", string(rows[1]["excused"]))
	})

	t.Run("no_recorded_days", func(t *testing.T) {
		r, _, _ := excuseTestRouter(t)
		res, err := r.Metrics(excuseReadsNow())
		require.NoError(t, err)
		assert.Equal(t, []string{
			"Links, last 30 days:",
			"  read — no recorded days.",
			"  stretch — no recorded days.",
			"  lights-out — no recorded days.",
		}, afterLine(t, res.Lines, "Error budget:"), "every chain link is listed, even with nothing recorded")
		for _, row := range metricsLinkRows(t, res.Metrics) {
			assert.Equal(t, "null", string(row["adherence"]))
			assert.Equal(t, "0", string(row["recorded"]))
		}
	})
}

// TestStatusExcusedLine covers the status excused summary: one line right
// after the error-budget line and the excused_30d field, both present only when
// a link was excused in the trailing 30 days.
func TestStatusExcusedLine(t *testing.T) {
	t.Run("human_line_present", func(t *testing.T) {
		r, _, _ := excuseReadsRouter(t, nil)
		res, err := r.Status(excuseReadsNow())
		require.NoError(t, err)
		tail := afterLine(t, res.Lines, "Error budget:")
		require.NotEmpty(t, tail)
		assert.Equal(t, "Excused (30 days): 2 — 2026-12-01 stretch (travel); 2026-12-04 stretch (guest room).", tail[0],
			"the summary sits right after the error-budget line")
	})

	t.Run("json_field", func(t *testing.T) {
		r, _, home := excuseReadsRouter(t, nil)
		res, err := r.Status(excuseReadsNow())
		require.NoError(t, err)
		const want = `"excused_30d":{"count":2,"reasons":[` +
			`{"date":"2026-12-01","link":"stretch","reason":"travel"},` +
			`{"date":"2026-12-04","link":"stretch","reason":"guest room"}]}}`
		raw, err := json.Marshal(res.Status)
		require.NoError(t, err)
		assert.True(t, strings.HasSuffix(string(raw), want), "excused_30d is the last field: %s", raw)

		onDisk, err := os.ReadFile(filepath.Join(home, "engine", "status.json"))
		require.NoError(t, err)
		assert.Contains(t, string(onDisk), `"excused_30d": {`, "status.json carries the summary")
		assert.Contains(t, string(onDisk), `"reason": "guest room"`)
	})

	t.Run("absent_when_none", func(t *testing.T) {
		r, _, home := excuseTestRouter(t)
		excuseReadsSeed(t, r, 1, excuseLinks(engine.StatusDone, engine.StatusSkipped, engine.StatusDone), nil)
		excuseReadsSeed(t, r, 2, excuseLinks(engine.StatusDone, engine.StatusFloor, engine.StatusSkipped), nil)

		res, err := r.Status(excuseReadsNow())
		require.NoError(t, err)
		for _, l := range res.Lines {
			assert.False(t, strings.HasPrefix(l, "Excused"), "no excuse, no line: %q", l)
		}
		assert.Nil(t, res.Status.Excused30d)
		raw, err := json.Marshal(res.Status)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "excused_30d")
		onDisk, err := os.ReadFile(filepath.Join(home, "engine", "status.json"))
		require.NoError(t, err)
		assert.NotContains(t, string(onDisk), "excused_30d", "a no-excuse status.json is unchanged")
	})
}

// dayViewLines reads `lucid day <date>` through the router.
func dayViewLines(t *testing.T, r *Router, date string) DayViewResult {
	t.Helper()
	res, err := r.DayView(date, excuseReadsNow().Add(48*time.Hour))
	require.NoError(t, err)
	return res
}

// linksLineOf returns the day view's Links: line, checking it follows the
// Engine: line, or "" when the view has none.
func linksLineOf(t *testing.T, lines []string) string {
	t.Helper()
	for i, l := range lines {
		if strings.HasPrefix(l, "Links: ") {
			require.Positive(t, i)
			assert.True(t, strings.HasPrefix(lines[i-1], "Engine: "), "Links: follows the Engine: line")
			return l
		}
	}
	return ""
}

// TestDayLinksLine covers the day view's Links: line: each link's state in
// chain order, then any key no longer in the chain, an excused link's reason in
// parentheses, no line for a skip record, and the record's excuses under
// --json.
func TestDayLinksLine(t *testing.T) {
	t.Run("chain_order", func(t *testing.T) {
		r, _, _ := excuseReadsRouter(t, nil)
		assert.Equal(t, "Links: read done, stretch skipped, lights-out floor",
			linksLineOf(t, dayViewLines(t, r, "2026-12-02").Lines), "chain order, not key order")
	})

	t.Run("retired_link", func(t *testing.T) {
		r, a, _ := excuseReadsRouter(t, nil)
		chain := excuseTestChain()
		chain.Links = []engine.Link{chain.Links[0], chain.Links[2]} // stretch leaves the chain
		require.NoError(t, a.WriteChainConfig(chain))
		assert.Equal(t, "Links: read done, lights-out floor, stretch skipped",
			linksLineOf(t, dayViewLines(t, r, "2026-12-02").Lines), "a key no longer in the chain follows, sorted")
	})

	t.Run("excuse_reason", func(t *testing.T) {
		r, _, _ := excuseReadsRouter(t, nil)
		assert.Equal(t, "Links: read done, stretch excused (guest room), lights-out skipped",
			linksLineOf(t, dayViewLines(t, r, "2026-12-04").Lines))
	})

	t.Run("skip_record_no_line", func(t *testing.T) {
		r, _, _ := excuseReadsRouter(t, nil)
		_, err := r.Closeout(CloseoutRequest{Now: atUTC(2026, 12, 6, 22, 0), Skip: true})
		require.NoError(t, err)
		res := dayViewLines(t, r, "2026-12-06")
		assert.Contains(t, res.Lines, "Engine: missed, mode green")
		assert.Empty(t, linksLineOf(t, res.Lines), "a skip record has no link states, so no Links: line")
	})

	t.Run("json_carries_excuses", func(t *testing.T) {
		r, _, _ := excuseReadsRouter(t, nil)
		res := dayViewLines(t, r, "2026-12-04")
		require.NotNil(t, res.View.EngineDay)
		assert.Equal(t, map[string]string{"stretch": "guest room"}, res.View.EngineDay.Excuses)
		// `day --json` emits the view with the folded record under EngineDay.
		raw, err := json.Marshal(res.View.EngineDay)
		require.NoError(t, err)
		assert.Contains(t, string(raw), `"excuses":{"stretch":"guest room"}`)
		assert.Contains(t, string(raw), `"stretch":"excused"`)

		plain := dayViewLines(t, r, "2026-12-02")
		require.NotNil(t, plain.View.EngineDay)
		raw, err = json.Marshal(plain.View.EngineDay)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), `"excuses"`, "a day with no excuse carries no excuses map")
	})
}

// excuseDayRecordHashes is the engine/days slice of excuseLedgerHashes: the
// day records a read must never rewrite.
func excuseDayRecordHashes(t *testing.T, home string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for k, v := range excuseLedgerHashes(t, home) {
		if strings.HasPrefix(k, "engine/days/") {
			out[k] = v
		}
	}
	require.NotEmpty(t, out)
	return out
}

// TestPastExcusedNeverReinterpreted proves D4: a recorded excuse is read as
// written, never re-scored against a later chain. After stretch loses
// excusable, leaves the chain, or moves, metrics, the status summary and the day
// view still show its two excused days with their reasons, and no day record
// changes.
func TestPastExcusedNeverReinterpreted(t *testing.T) {
	cases := []struct {
		name     string
		edit     func(c *engine.ChainConfig)
		rowLabel string
		inChain  bool
		dayLine  string
	}{
		{
			name:     "link_loses_excusable",
			edit:     func(c *engine.ChainConfig) { c.Links[1].Excusable = false },
			rowLabel: "stretch",
			inChain:  true,
			dayLine:  "Links: read done, stretch excused (guest room), lights-out skipped",
		},
		{
			name:     "link_removed",
			edit:     func(c *engine.ChainConfig) { c.Links = []engine.Link{c.Links[0], c.Links[2]} },
			rowLabel: "stretch (no longer in the chain)",
			inChain:  false,
			dayLine:  "Links: read done, lights-out skipped, stretch excused (guest room)",
		},
		{
			name:     "link_reordered",
			edit:     func(c *engine.ChainConfig) { c.Links = []engine.Link{c.Links[1], c.Links[2], c.Links[0]} },
			rowLabel: "stretch",
			inChain:  true,
			dayLine:  "Links: stretch excused (guest room), lights-out skipped, read done",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, a, home := excuseReadsRouter(t, nil)
			records := excuseDayRecordHashes(t, home)

			chain := excuseTestChain()
			tc.edit(&chain)
			require.NoError(t, a.WriteChainConfig(chain))

			// metrics: the row keeps both excused days and their reasons.
			mr, err := r.Metrics(excuseReadsNow())
			require.NoError(t, err)
			block := afterLine(t, mr.Lines, "Links, last 30 days:")
			row := "  " + tc.rowLabel + " — done 1, floor 0, skipped 1, excused 2; adherence 50% (1 of 2)."
			i := indexOf(block, row)
			require.GreaterOrEqualf(t, i, 0, "row %q in %q", row, block)
			require.Greater(t, len(block), i+2)
			assert.Equal(t, []string{"    excused 2026-12-01: travel", "    excused 2026-12-04: guest room"}, block[i+1:i+3])
			var stretch *engine.LinkWindow
			for k := range mr.Metrics.Links {
				if mr.Metrics.Links[k].Key == "stretch" {
					stretch = &mr.Metrics.Links[k]
				}
			}
			require.NotNil(t, stretch)
			assert.Equal(t, tc.inChain, stretch.InChain)
			assert.Equal(t, 2, stretch.Excused)
			assert.Equal(t, []engine.LinkExcuse{{Date: "2026-12-01", Reason: "travel"}, {Date: "2026-12-04", Reason: "guest room"}},
				stretch.Excuses)

			// status: a rebuild against the edited chain keeps the summary.
			_, err = a.RebuildEngineStatus(time.UTC)
			require.NoError(t, err)
			sr, err := r.Status(excuseReadsNow())
			require.NoError(t, err)
			require.NotNil(t, sr.Status.Excused30d)
			assert.Equal(t, []engine.ExcusedReason{
				{Date: "2026-12-01", Link: "stretch", Reason: "travel"},
				{Date: "2026-12-04", Link: "stretch", Reason: "guest room"},
			}, sr.Status.Excused30d.Reasons)
			assert.Contains(t, sr.Lines,
				"Excused (30 days): 2 — 2026-12-01 stretch (travel); 2026-12-04 stretch (guest room).")

			// day: the excused state and its reason read as recorded.
			assert.Equal(t, tc.dayLine, linksLineOf(t, dayViewLines(t, r, "2026-12-04").Lines))

			assert.Equal(t, records, excuseDayRecordHashes(t, home), "no day record changed")
		})
	}
}

// indexOf returns the index of want in lines, or -1.
func indexOf(lines []string, want string) int {
	for i, l := range lines {
		if l == want {
			return i
		}
	}
	return -1
}

// mustJSON re-encodes a decoded JSON object for a JSONEq comparison.
func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}
