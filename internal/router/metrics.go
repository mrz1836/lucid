package router

import (
	"fmt"
	"strings"
	"time"

	"github.com/mrz1836/lucid/internal/engine"
)

// MetricsResult is the read-only `lucid metrics` surface: the derived Metrics
// projection plus the human-readable lines rendered from it. The CLI prints the
// lines for a person and the Metrics as JSON for a script (a harness), so the
// practice's real numbers are read from one place and never recomputed
// downstream. Thresholds are the effective anchors thresholds the per-kind math
// read (defaults applied), so a downstream signal — the witness report's habit
// watch-out — judges a miss run against the same miss_alarm the projection
// used. They are never serialized: the CLI emits Metrics and Lines only.
type MetricsResult struct {
	Metrics    engine.Metrics
	Lines      []string
	Thresholds engine.AnchorThresholds
}

// Metrics executes `lucid metrics` (engine-module.md §Commands): the read-only
// practice-quality rollup. It reads the folded day records, the chain config
// (for the SLO budget and gate marks), the active profile's clocks, the
// append-only anchors store and the anchor event store, then folds them
// through [engine.BuildMetrics] with the lucid.json anchors thresholds.
// Streak/adherence/misses reuse the existing chain folds; the anchor numbers
// are the per-kind math (ADR-0013). A Ledger with no event store projects
// exactly as it did before kinds existed. It writes nothing beyond the
// idempotent engine-tree scaffold, and no model is reachable from this path
// (Sanctuary).
func (r *Router) Metrics(now time.Time) (MetricsResult, error) {
	now = whenOr(now)
	loc := now.Location()
	if err := r.prepareEngine(); err != nil {
		return MetricsResult{}, err
	}

	days, err := r.store.ReadEngineDays()
	if err != nil {
		return MetricsResult{}, err
	}
	chain, err := r.store.ReadChainConfig()
	if err != nil {
		return MetricsResult{}, err
	}
	profile, err := r.store.ReadProfileState()
	if err != nil {
		return MetricsResult{}, err
	}
	anchorLog, err := r.store.ReadAnchors()
	if err != nil {
		return MetricsResult{}, err
	}
	events, err := r.store.ReadAnchorEvents()
	if err != nil {
		return MetricsResult{}, err
	}

	// Resolve the active profile's clocks for the rollover boundary days-since
	// counts against. A blank or undefined active profile (e.g. a hand-edited
	// profile.json) falls back to the default clocks rather than failing the read.
	clocks, err := chain.ClocksFor(profile.Active)
	if err != nil {
		clocks, err = chain.ClocksFor(engine.DefaultProfile)
		if err != nil {
			return MetricsResult{}, err
		}
	}

	thresholds := r.anchorThresholds()
	m := engine.BuildMetrics(engine.MetricsInput{
		Records:    days,
		Chain:      chain,
		Anchors:    engine.LatestAnchors(anchorLog),
		Now:        now,
		Clocks:     clocks,
		Loc:        loc,
		AnchorLog:  anchorLog,
		Events:     events,
		Thresholds: thresholds,
	})
	return MetricsResult{Metrics: m, Lines: metricsLines(m), Thresholds: thresholds.WithDefaults()}, nil
}

// metricsLines renders the honest-number-paired practice-quality surface,
// mirroring statusLines: the streak, the default 30-day adherence window with
// its floor-day and accounted co-numbers, the longer gate windows, the
// error-budget burn, the per-link block and any excuse-budget watch-outs
// (linkBlockLines), and one line per active anchor in its kind's language
// (anchorMetricsLine). No score theater, one line each.
// windowLine/budgetLine/percent are shared with the status surface (same
// package).
func metricsLines(m engine.Metrics) []string {
	lines := []string{
		fmt.Sprintf("Streak: %d (longest %d).", m.CurrentStreak, m.LongestStreak),
		fmt.Sprintf("%d-day ", m.Adherence.Length) + windowLine(m.Adherence),
	}
	// The default window already surfaces the 30-day gate; print only the longer
	// gate rollups so no window is reported twice.
	for _, g := range m.Gates {
		if g.Length == m.Adherence.Length {
			continue
		}
		lines = append(lines, fmt.Sprintf("%d-day gate ", g.Length)+windowLine(g.Adherence))
	}
	lines = append(lines, budgetLine(m.ErrorBudget))
	lines = append(lines, linkBlockLines(m.Links)...)
	for _, a := range m.Anchors {
		lines = append(lines, anchorMetricsLine(a))
	}
	return lines
}

// linkBlockLines renders the per-link block (the usage reference §metrics): the
// `Links, last 30 days:` header, one indented line per row in block order with
// each excuse's date and reason indented under its link, oldest first, then one
// `Excuse budget:` line per row over the chain's optional budget. With no rows
// there is no block. The block is read as recorded, never re-scored against the
// current chain, so a key no longer in the chain keeps its row.
func linkBlockLines(rows []engine.LinkWindow) []string {
	if len(rows) == 0 {
		return nil
	}
	lines := []string{fmt.Sprintf("Links, last %d days:", engine.LinkWindowDays)}
	for _, w := range rows {
		lines = append(lines, "  "+linkRowLine(w))
		for _, e := range w.Excuses {
			lines = append(lines, "    excused "+excuseDated(e.Date, e.Reason))
		}
	}
	for _, w := range rows {
		if w.ExcuseBudget != nil && w.ExcuseBudget.Over {
			lines = append(lines, excuseBudgetLine(w.Key, *w.ExcuseBudget))
		}
	}
	return lines
}

// linkRowLine renders one per-link row: the key (marked when it is no longer
// in the chain), the four counts, and the per-link adherence with its own
// numerator and denominator. A row whose every recorded day is excused reads
// "adherence n/a", never a hollow or divide-by-zero figure, and a chain link
// with nothing recorded in the window says so.
func linkRowLine(w engine.LinkWindow) string {
	label := w.Key
	if !w.InChain {
		label += " (no longer in the chain)"
	}
	if w.Recorded == 0 {
		return label + " — no recorded days."
	}
	counts := fmt.Sprintf("done %d, floor %d, skipped %d, excused %d", w.Done, w.Floor, w.Skipped, w.Excused)
	if w.Adherence == nil {
		return fmt.Sprintf("%s — %s; adherence n/a — every recorded day excused.", label, counts)
	}
	return fmt.Sprintf("%s — %s; adherence %s (%d of %d).",
		label, counts, percent(*w.Adherence), w.Done+w.Floor, w.Recorded-w.Excused)
}

// excuseDated renders one excused day as "<date>: <reason>", the reason
// verbatim (proseReason); the metrics block and the weekly bundle each prefix
// it. A reason left empty by a hand-edited record renders the date alone
// rather than a dangling colon.
func excuseDated(date, reason string) string {
	reason = proseReason(reason)
	if reason == "" {
		return date
	}
	return date + ": " + reason
}

// proseReason renders a verbatim excuse reason for a one-line prose surface:
// any line break becomes a space, so a reason can never split the line it sits
// in. The stored reason — and every JSON surface — keeps it verbatim.
func proseReason(reason string) string {
	return strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(reason)
}

// excuseBudgetLine renders one link over its excuse budget — a Retro
// watch-out, never a refusal.
func excuseBudgetLine(key string, b engine.LinkExcuseBudget) string {
	return fmt.Sprintf("Excuse budget: %s over — %d excused in the last %s against a budget of %d (a Retro watch-out).",
		key, b.Used, countOf(b.WindowDays, "day"), b.PerLink)
}

// anchorMetricsLine renders one active anchor in its kind's language — the copy
// usage/commands.md §metrics fixes. A milestone line is byte-for-byte the line
// every anchor printed before kinds existed, so a Ledger with no kind events
// prints exactly what it printed before. The label is verbatim; a count takes
// its singular at exactly 1.
func anchorMetricsLine(a engine.AnchorDaysSince) string {
	switch {
	case a.Quit != nil:
		return quitMetricsLine(a.Label, *a.Quit)
	case a.Limit != nil:
		return limitMetricsLine(a.Label, *a.Limit)
	case a.Habit != nil:
		return habitMetricsLine(a)
	}
	return fmt.Sprintf("Days since %s: %d.", a.Label, a.DaysSince)
}

// quitMetricsLine: days since the last slip, with the longest clean run and
// the slip count beside it. With no slips the run is exactly a milestone's
// count, and the line says so rather than printing a longest equal to it.
func quitMetricsLine(label string, q engine.QuitStats) string {
	if q.Slips == 0 {
		return fmt.Sprintf("Days since %s: %d (no slips).", label, q.CurrentRun)
	}
	return fmt.Sprintf("Days since %s: %d (longest %d, %s).",
		label, q.CurrentRun, q.LongestRun, countOf(q.Slips, "slip"))
}

// limitMetricsLine: use-days spent against the allowance over the rolling
// window, split by intent, then the days since the last use. A planned use is
// spend, never failure; only going past the allowance is called out.
func limitMetricsLine(label string, l engine.LimitStats) string {
	line := fmt.Sprintf("%s: %d of %d in the last %s (%d planned, %s); ",
		label, l.Used, l.Allowance, countOf(l.WindowDays, "day"), l.Planned, countOf(l.Slips, "slip"))
	if l.DaysSinceLastUse == nil {
		line += "no uses yet"
	} else {
		line += countOf(*l.DaysSinceLastUse, "day") + " since last"
	}
	if l.OverAllowance {
		line += " — over allowance"
	}
	return line + "."
}

// habitMetricsLine: how long the habit has been running — elapsed time since
// the anchor date, labeled as such and never a kept count — then kept days out
// of accounted days over the named rolling window, then how far the habit is
// confirmed, then the two signals worth a look — a miss run at the alarm and
// graduation eligibility. A habit with nothing accounted says so, never a
// hollow 100%: an unconfirmed day is unaccounted, not kept.
func habitMetricsLine(a engine.AnchorDaysSince) string {
	h := *a.Habit
	parts := make([]string, 0, 5)
	parts = append(parts, habitRunningSegment(a.Date, a.DaysSince, h.HabitSince))
	if h.Accounted == 0 {
		parts = append(parts, "no accounted days yet")
	} else {
		parts = append(parts, fmt.Sprintf("last %s: kept %d of %d accounted, %s",
			countOf(h.WindowDays, "day"), h.Kept, h.Accounted, countOfPlural(h.Misses, "miss", "misses")))
	}
	if h.LastConfirmed == "" {
		parts = append(parts, "first confirm pending")
	} else {
		parts = append(parts, "confirmed through "+h.LastConfirmed)
	}
	if h.Alarm {
		parts = append(parts, fmt.Sprintf("missed %d days in a row", h.CurrentMissRun))
	}
	if h.GraduationEligible {
		parts = append(parts, "eligible to graduate")
	}
	return a.Label + ": " + strings.Join(parts, "; ") + "."
}

// habitRunningSegment: the days since the anchor date — days_since, exactly
// what --json reports — with the date beside it, and the day it became a habit
// when that differs. Day 0 reads "started today" and a future date "starts
// in", so a negative count is never printed.
func habitRunningSegment(date string, daysSince int, habitSince string) string {
	dates := date
	if habitSince != "" && habitSince != date {
		dates += "; a habit since " + habitSince
	}
	switch {
	case daysSince > 0:
		return fmt.Sprintf("running %s (since %s)", countOf(daysSince, "day"), dates)
	case daysSince == 0:
		return fmt.Sprintf("started today (%s)", dates)
	default:
		return fmt.Sprintf("starts in %s (on %s)", countOf(-daysSince, "day"), dates)
	}
}

// countOfPlural is countOf for a noun whose plural is not noun+"s".
func countOfPlural(n int, singular, plural string) string {
	if n == 1 {
		return "1 " + singular
	}
	return fmt.Sprintf("%d %s", n, plural)
}
