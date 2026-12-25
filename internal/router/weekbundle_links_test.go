package router

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/provider"
)

// weekLinkBlockLines returns the per-link lines weekNumbers appends after its
// five fixed numbers, checking the fixed numbers are still first, in order.
func weekLinkBlockLines(t *testing.T, b WeekBundle) []string {
	t.Helper()
	lines := weekNumbers(b)
	require.GreaterOrEqual(t, len(lines), 5)
	for i, prefix := range []string{
		"current streak: ", "longest streak: ", "raw entries this week: ",
		"body signals this week: ", "accepted insights in window: ",
	} {
		assert.Truef(t, strings.HasPrefix(lines[i], prefix), "fixed number %d kept first: %q", i, lines[i])
	}
	return lines[5:]
}

// TestWeekBundleLinkBlock covers the weekly reflection's per-link block: the
// bundle carries the metrics per-link rows through the Metrics projection, and
// the numbers the deep dive states gain one line per link — excused days
// labeled apart from misses — then each excuse with its date and reason, then
// a Retro watch-out per link over its excuse budget.
func TestWeekBundleLinkBlock(t *testing.T) {
	now := excuseReadsNow()

	t.Run("per_link_lines", func(t *testing.T) {
		r, _, _ := excuseReadsRouter(t, nil)
		b, err := r.BuildWeekBundle(now, weekWindow(t, r, now))
		require.NoError(t, err)

		mr, err := r.Metrics(now)
		require.NoError(t, err)
		assert.Equal(t, mr.Metrics.Links, b.Metrics.Links, "copied from the metrics projection, never recomputed")

		assert.Equal(t, []string{
			"link read, last 30 days: done 3, floor 1, skipped 0, excused 0; adherence 100%",
			"link stretch, last 30 days: done 1, floor 0, skipped 1, excused 2 (deliberate, with a reason — not misses); adherence 50%",
			"link lights-out, last 30 days: done 2, floor 1, skipped 1, excused 0; adherence 75%",
			"excused stretch 2026-12-01: travel",
			"excused stretch 2026-12-04: guest room",
		}, weekLinkBlockLines(t, b))
	})

	t.Run("reasons_listed", func(t *testing.T) {
		r, _, _ := excuseReadsRouter(t, nil)
		b, err := r.BuildWeekBundle(now, weekWindow(t, r, now))
		require.NoError(t, err)

		var reasons []string
		for _, l := range weekLinkBlockLines(t, b) {
			if strings.HasPrefix(l, "excused ") {
				reasons = append(reasons, l)
			}
		}
		assert.Equal(t, []string{"excused stretch 2026-12-01: travel", "excused stretch 2026-12-04: guest room"},
			reasons, "each excuse with its link, date and verbatim reason, oldest first")

		// The deep dive states them among its honest numbers.
		fake := &provider.Fake{Script: []provider.Exchange{deepWeekReply("", "", "")}}
		_, err = r.ReflectWeek(context.Background(), ReflectWeekRequest{Now: now, Provider: fake})
		require.NoError(t, err)
		require.NotEmpty(t, fake.Requests, "the week has entries, so the deep dive runs")
		var prompt strings.Builder
		for _, m := range fake.Requests[0].Messages {
			prompt.WriteString(m.Content)
		}
		assert.Contains(t, prompt.String(), "- excused stretch 2026-12-04: guest room\n")
		assert.Contains(t, prompt.String(), "(deliberate, with a reason — not misses)")
	})

	t.Run("excuse_budget_watch_out", func(t *testing.T) {
		r, _, _ := excuseReadsRouter(t, &engine.ExcuseBudget{PerLink: 1, WindowDays: 30})
		b, err := r.BuildWeekBundle(now, weekWindow(t, r, now))
		require.NoError(t, err)

		lines := weekLinkBlockLines(t, b)
		require.NotEmpty(t, lines)
		assert.Equal(t,
			"Excuse budget: stretch over — 2 excused in the last 30 days against a budget of 1 (a Retro watch-out).",
			lines[len(lines)-1], "the watch-out follows the per-link lines and reasons")
		watch := 0
		for _, l := range lines {
			if strings.HasPrefix(l, "Excuse budget:") {
				watch++
			}
		}
		assert.Equal(t, 1, watch, "only the link over budget is flagged")
	})

	t.Run("no_budget_no_watch_out", func(t *testing.T) {
		r, _, _ := excuseReadsRouter(t, nil)
		b, err := r.BuildWeekBundle(now, weekWindow(t, r, now))
		require.NoError(t, err)
		for _, l := range weekNumbers(b) {
			assert.NotContains(t, l, "Excuse budget", "no budget, no watch-out")
		}
	})

	t.Run("no_excuses_no_label", func(t *testing.T) {
		r, _, _ := excuseTestRouter(t)
		excuseReadsSeed(t, r, 1, excuseLinks(engine.StatusDone, engine.StatusSkipped, engine.StatusDone), nil)
		b, err := r.BuildWeekBundle(now, weekWindow(t, r, now))
		require.NoError(t, err)
		assert.Equal(t, []string{
			"link read, last 30 days: done 1, floor 0, skipped 0, excused 0; adherence 100%",
			"link stretch, last 30 days: done 0, floor 0, skipped 1, excused 0; adherence 0%",
			"link lights-out, last 30 days: done 1, floor 0, skipped 0, excused 0; adherence 100%",
		}, weekLinkBlockLines(t, b), "with nothing excused there is no excused label and no reason line")
	})
}
