package router

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/observations"
	"github.com/mrz1836/lucid/internal/storage"
)

// DayViewResult is the `/day` read-only join surface: the rendered lines for a
// person and the assembled view for a script.
type DayViewResult struct {
	Date  string
	Lines []string
	Empty bool
	View  storage.DayView
}

// DayView executes `/day [date|yesterday]` (observations-module.md §Commands):
// a read-only join of the engine day record, the day's observations (plus any
// spanning range event), and the raw entry ids for one logical day — raw
// entries grouped by the logical day of their occurred_at under the top-level
// chain.json rollover (observations.md §2). It writes nothing. An empty day is
// honest — "No record for <date>." — never a hollow zero. The render is
// deterministic, so repeated calls are byte-stable.
func (r *Router) DayView(dateArg string, now time.Time) (DayViewResult, error) {
	now = whenOr(now)
	loc := now.Location()
	if err := r.prepareObservations(); err != nil {
		return DayViewResult{}, err
	}
	if err := r.prepareEngine(); err != nil {
		return DayViewResult{}, err
	}
	chainKeys, err := r.dayChainKeys()
	if err != nil {
		return DayViewResult{}, err
	}

	rolloverMin := r.logicalRolloverMin()
	date, err := resolveDayArg(dateArg, now, rolloverMin)
	if err != nil {
		return DayViewResult{}, err
	}
	view, err := r.store.ReadDayView(date, loc, rolloverMin)
	if err != nil {
		return DayViewResult{}, err
	}

	empty := view.EngineDay == nil && view.Obs.Empty() &&
		len(view.RawEntryIDs) == 0 && len(view.Media) == 0
	if empty {
		lines := []string{fmt.Sprintf("No record for %s.", date)}
		return DayViewResult{Date: date, Empty: true, View: view, Lines: lines}, nil
	}
	lines := dayLines(date, view, chainKeys)
	if note, err := r.noLocationNote(date, view); err != nil {
		return DayViewResult{}, err
	} else if note != "" {
		lines = append(lines, note)
	}
	return DayViewResult{Date: date, View: view, Lines: lines}, nil
}

// noLocationNote returns the one-time "no location on file" note for a day
// (observations-module.md §Error states: "Enricher config lacks coordinates →
// skip that enricher; /day shows 'no location on file' once"). It fires only
// when the weather enricher is enabled, the day carries no weather event, and
// no location was on file on or before the day — so the user learns why weather
// is absent without any push.
func (r *Router) noLocationNote(date string, view storage.DayView) (string, error) {
	cfg, err := r.store.ReadObservationsConfig()
	if err != nil {
		return "", err
	}
	weatherOn := false
	for _, e := range cfg.Enrichers {
		if e.Name == observations.EnricherWeather && e.Enabled {
			weatherOn = true
		}
	}
	if !weatherOn || dayHasWeather(view) {
		return "", nil
	}
	onFile, err := r.store.LocationOnFile(date)
	if err != nil {
		return "", err
	}
	if onFile {
		return "", nil
	}
	return "weather: no location on file", nil
}

// dayHasWeather reports whether the day view already carries a weather
// enricher event (so the note is suppressed once weather is present).
func dayHasWeather(view storage.DayView) bool {
	src := observations.EnricherSource(observations.EnricherWeather)
	return slices.ContainsFunc(view.Obs.Events, func(e observations.Event) bool {
		return e.Kind == observations.KindContextDay && e.Source == src
	})
}

// dayChainKeys reads chain.json for the day view: the current link keys, in
// chain order, that the `Links:` line lists first. It returns a broken
// excused-link rule (error-states.md Ex-11) as the refusal, so `lucid day`
// names the rule like the other verbs that load the chain. Any other read
// failure — a missing or unparseable file — stays the rollover fallback's
// concern: it returns no keys and no error, and the `Links:` line then lists
// the record's keys sorted.
func (r *Router) dayChainKeys() ([]string, error) {
	chain, err := r.store.ReadChainConfig()
	if err == nil {
		return chain.LinkKeys(), nil
	}
	var rule *engine.ChainRuleError
	if errors.As(err, &rule) {
		return nil, rule
	}
	// A missing or unparseable chain.json is the rollover fallback's case, not
	// a day-view failure.
	return nil, nil
}

// logicalRolloverMin resolves the rollover boundary, in minutes since local
// midnight, that `lucid log` and `lucid day` attribute raw entries on
// (observations.md §2): the top-level chain.json rollover — the default
// profile's clock. Per-profile overrides are deliberately not consulted here.
// A missing or unreadable chain.json, or a top-level clock that does not
// parse, falls back to the documented 04:00 default.
func (r *Router) logicalRolloverMin() int {
	chain, err := r.store.ReadChainConfig()
	if err != nil {
		return observations.DefaultRolloverMin
	}
	clocks, err := chain.ClocksFor(engine.DefaultProfile)
	if err != nil {
		return observations.DefaultRolloverMin
	}
	return clocks.RolloverMin
}

// resolveDayArg maps the optional `/day` argument to a logical date: empty is
// today's logical day, "yesterday" is the logical day before, and anything
// else is taken as the given YYYY-MM-DD (the storage read validates it). It
// resolves "today"/"yesterday" through the shared derivation on rolloverMin —
// the same boundary the day's raw entries are grouped on — so a pre-rollover
// `/day` shows the day just lived, not an empty new one.
func resolveDayArg(arg string, now time.Time, rolloverMin int) (string, error) {
	today := observations.DeriveLogicalDate(now, observations.PrecisionExact, rolloverMin)
	switch strings.TrimSpace(arg) {
	case "":
		return today, nil
	case "yesterday":
		base, err := observations.ParseDate(today, now.Location())
		if err != nil {
			return "", err
		}
		return observations.DateString(base.AddDate(0, 0, -1)), nil
	default:
		return strings.TrimSpace(arg), nil
	}
}

// dayLines renders the joined day view as deterministic, inventory-only lines:
// the engine record's practice facts and its link states (chainKeys orders
// them), the observation events, and the raw entry ids — no adherence theater,
// no evaluative language.
func dayLines(date string, view storage.DayView, chainKeys []string) []string {
	lines := []string{fmt.Sprintf("Day %s", date)}
	if view.EngineDay != nil {
		lines = append(lines, engineDayLine(*view.EngineDay))
		if l := dayLinksLine(*view.EngineDay, chainKeys); l != "" {
			lines = append(lines, l)
		}
	}
	obs := view.Obs.Lines()
	if len(obs) > 0 {
		lines = append(lines, "Observations:")
		for _, l := range obs {
			lines = append(lines, "  "+l)
		}
	}
	if len(view.RawEntryIDs) > 0 {
		lines = append(lines, "Entries: "+strings.Join(view.RawEntryIDs, ", "))
	}
	if len(view.Media) > 0 {
		lines = append(lines, "Media:")
		for _, m := range view.Media {
			lines = append(lines, "  "+mediaLine(m))
		}
	}
	return lines
}

// mediaLine renders one stored attachment as an inventory line: the stored
// filename and its caption when present — never the referencing raw body,
// never a score. It matches the day view's inventory-only voice: what was
// attached, not a judgment of it.
func mediaLine(rec storage.MediaRecord) string {
	if strings.TrimSpace(rec.Caption) == "" {
		return rec.ID
	}
	return rec.ID + " — " + rec.Caption
}

// engineDayLine renders the practice facts of a folded engine day record as
// one inventory line (completed/missed, mode, capacity) — never a score.
func engineDayLine(rec engine.DayRecord) string {
	state := "recorded"
	switch {
	case rec.Completed:
		state = "closed out"
	case rec.Missed:
		state = "missed"
	case rec.Partial:
		state = "partial"
	}
	parts := []string{fmt.Sprintf("Engine: %s", state)}
	if rec.Mode != "" {
		parts = append(parts, "mode "+string(rec.Mode))
	}
	if rec.Capacity > 0 {
		parts = append(parts, fmt.Sprintf("capacity %d", rec.Capacity))
	}
	return strings.Join(parts, ", ")
}

// dayLinksLine renders a folded day record's link states as one inventory line
// (the usage reference §day): each link and its recorded state, the current
// chain's links first in chain order, then any key no longer in the chain,
// sorted. An excused link carries its reason in parentheses. The record is read
// as written, never re-scored against the current chain, so a past excuse
// always reads as excused. A record with no link states — a skip record —
// renders no line ("").
func dayLinksLine(rec engine.DayRecord, chainKeys []string) string {
	if len(rec.Links) == 0 {
		return ""
	}
	order := make([]string, 0, len(rec.Links))
	listed := make(map[string]bool, len(rec.Links))
	for _, k := range chainKeys {
		if _, ok := rec.Links[k]; ok && !listed[k] {
			order = append(order, k)
			listed[k] = true
		}
	}
	rest := make([]string, 0, len(rec.Links))
	for k := range rec.Links {
		if !listed[k] {
			rest = append(rest, k)
		}
	}
	slices.Sort(rest)
	order = append(order, rest...)

	parts := make([]string, 0, len(order))
	for _, k := range order {
		part := k + " " + rec.Links[k]
		if rec.Links[k] == engine.StatusExcused {
			if reason := proseReason(rec.Excuses[k]); reason != "" {
				part += " (" + reason + ")"
			}
		}
		parts = append(parts, part)
	}
	return "Links: " + strings.Join(parts, ", ")
}
