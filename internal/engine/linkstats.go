package engine

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

// LinkWindowDays is the trailing window, in days, of the per-link block in
// metrics and of the status excused summary — the same 30 days as the metrics
// adherence window (engine-module.md §"Excused links").
const LinkWindowDays = 30

// LinkExcuse is one excused day for a link: its logical date and the
// verbatim reason recorded with it (engine-module.md §"Excused links").
type LinkExcuse struct {
	Date   string `json:"date"`
	Reason string `json:"reason"`
}

// LinkExcuseBudget is one link's standing against chain.json's optional
// excuse_budget (engine-module.md §"Excused links"): Used is the link's
// excused days in the trailing WindowDays ending at the reference day, and
// Over is Used > PerLink. It only flags — a Retro watch-out, never a
// refusal.
type LinkExcuseBudget struct {
	PerLink    int  `json:"per_link"`
	WindowDays int  `json:"window_days"`
	Used       int  `json:"used"`
	Over       bool `json:"over"`
}

// LinkWindow is one row of the per-link block (engine-module.md §"Excused
// links"; usage `metrics`): a link's done / floor / skipped / excused days
// over a window, its per-link adherence, and its dated excuse reasons.
//
// Recorded counts the days on which the link has one of the four states;
// any other value is ignored. Adherence is (done + floor) / (recorded −
// excused), nil (JSON null, "adherence n/a") when that denominator is 0 — an
// excused day is neither done nor a miss. A key found only in past records
// has InChain false, its key as its Name, and Excusable false. Excuses is
// never nil, so the JSON renders [] when there are none; ExcuseBudget is
// set on every row only when the chain sets a budget.
type LinkWindow struct {
	Key          string            `json:"key"`
	Name         string            `json:"name"`
	InChain      bool              `json:"in_chain"`
	Excusable    bool              `json:"excusable"`
	Recorded     int               `json:"recorded"`
	Done         int               `json:"done"`
	Floor        int               `json:"floor"`
	Skipped      int               `json:"skipped"`
	Excused      int               `json:"excused"`
	Adherence    *float64          `json:"adherence"`
	Excuses      []LinkExcuse      `json:"excuses"`
	ExcuseBudget *LinkExcuseBudget `json:"excuse_budget,omitempty"`
}

// ExcusedReason is one excused link-day in an ExcusedSummary: the logical
// date, the link key and the verbatim reason.
type ExcusedReason struct {
	Date   string `json:"date"`
	Link   string `json:"link"`
	Reason string `json:"reason"`
}

// ExcusedSummary is the status excused summary (engine-module.md
// §status.json `excused_30d`): the count of excused link-days over the
// window and each one's reason, sorted by date, then chain order, with keys
// no longer in the chain last.
type ExcusedSummary struct {
	Count   int             `json:"count"`
	Reasons []ExcusedReason `json:"reasons"`
}

// inWindow reports whether r's logical date falls in the length-day window
// ending at ref (inclusive), returning the parsed date. It uses exactly the
// bounds windowStats uses, so the per-link block and the day-level
// adherence always cover the same days.
func inWindow(r DayRecord, ref time.Time, length int, loc *time.Location) (time.Time, bool) {
	d, ok := dateInLoc(r.LogicalDate, loc)
	if !ok || length <= 0 {
		return time.Time{}, false
	}
	start := AddDays(ref, -(length - 1))
	if d.Before(start) || d.After(ref) {
		return time.Time{}, false
	}
	return d, true
}

// countedLinkStatus reports whether status is one of the four link states
// the per-link block counts.
func countedLinkStatus(status string) bool {
	switch status {
	case StatusDone, StatusFloor, StatusSkipped, StatusExcused:
		return true
	default:
		return false
	}
}

// LinkWindows computes the per-link block over the length-day window ending
// at ref (engine-module.md §"Excused links"). records are expected folded;
// the window bounds are windowStats' bounds. Rows are every current chain
// link in chain order — always listed, even with nothing recorded — then
// every key found only in the window's records, sorted, with InChain false.
// A record is read as written, never re-scored against the current chain,
// so a past excused stays excused after its link changes at a Retro. No
// link key is hardcoded. With no recorded day (a zero ref) every chain link
// is listed with nothing recorded.
//
// When the chain sets an excuse_budget every row carries its
// LinkExcuseBudget (EvaluateExcuseBudget). It is pure: the same inputs
// always yield the same rows.
func LinkWindows(records []DayRecord, chain ChainConfig, ref time.Time, length int, loc *time.Location) []LinkWindow {
	if loc == nil {
		loc = time.UTC
	}
	rows := orderLinkRows(chain, tallyLinks(records, ref, length, loc))
	for i := range rows {
		rows[i].finish()
		if chain.ExcuseBudget != nil {
			b := EvaluateExcuseBudget(records, *chain.ExcuseBudget, rows[i].Key, ref, loc)
			rows[i].ExcuseBudget = &b
		}
	}
	return rows
}

// tallyLinks counts every link key's four states over the window's
// records, keyed by link. A key appears only once it has a counted state.
func tallyLinks(records []DayRecord, ref time.Time, length int, loc *time.Location) map[string]*LinkWindow {
	byKey := map[string]*LinkWindow{}
	for _, r := range records {
		d, ok := inWindow(r, ref, length, loc)
		if !ok {
			continue
		}
		for k, st := range r.Links {
			if !countedLinkStatus(st) {
				continue
			}
			w := byKey[k]
			if w == nil {
				w = &LinkWindow{Key: k}
				byKey[k] = w
			}
			w.count(st, DateString(d), r.Excuses[k])
		}
	}
	return byKey
}

// orderLinkRows lays the tallies out in block order: every current chain
// link in chain order (listed even with no tally), then every key found
// only in the records, sorted, with InChain false and its key as its name.
func orderLinkRows(chain ChainConfig, byKey map[string]*LinkWindow) []LinkWindow {
	rows := make([]LinkWindow, 0, len(chain.Links)+len(byKey))
	inChain := make(map[string]bool, len(chain.Links))
	for _, l := range chain.Links {
		if inChain[l.Key] {
			continue
		}
		inChain[l.Key] = true
		row := LinkWindow{Key: l.Key}
		if w := byKey[l.Key]; w != nil {
			row = *w
		}
		row.Name = cmp.Or(l.Name, l.Key)
		row.InChain = true
		row.Excusable = chain.LinkExcusable(l.Key)
		rows = append(rows, row)
	}
	for _, k := range slices.Sorted(maps.Keys(byKey)) {
		if inChain[k] {
			continue
		}
		row := *byKey[k]
		row.Name = k
		rows = append(rows, row)
	}
	return rows
}

// count adds one day's state for the link; an excused day also records its
// date and reason.
func (w *LinkWindow) count(status, date, reason string) {
	w.Recorded++
	switch status {
	case StatusDone:
		w.Done++
	case StatusFloor:
		w.Floor++
	case StatusSkipped:
		w.Skipped++
	case StatusExcused:
		w.Excused++
		w.Excuses = append(w.Excuses, LinkExcuse{Date: date, Reason: reason})
	}
}

// finish derives the row's adherence and puts its excuses in date order,
// leaving Excuses non-nil.
func (w *LinkWindow) finish() {
	if denom := w.Recorded - w.Excused; denom > 0 {
		a := float64(w.Done+w.Floor) / float64(denom)
		w.Adherence = &a
	}
	if w.Excuses == nil {
		w.Excuses = []LinkExcuse{}
	}
	slices.SortStableFunc(w.Excuses, func(a, b LinkExcuse) int { return cmp.Compare(a.Date, b.Date) })
}

// EvaluateExcuseBudget is one link's standing against an excuse budget
// (engine-module.md §"Excused links"): the distinct days in the trailing
// budget.WindowDays ending at ref on which the link is excused, and whether
// that exceeds budget.PerLink. It never refuses anything — the result is a
// flag for metrics and the weekly bundle.
func EvaluateExcuseBudget(records []DayRecord, budget ExcuseBudget, key string, ref time.Time, loc *time.Location) LinkExcuseBudget {
	if loc == nil {
		loc = time.UTC
	}
	days := map[string]bool{}
	for _, r := range records {
		d, ok := inWindow(r, ref, budget.WindowDays, loc)
		if ok && r.Links[key] == StatusExcused {
			days[DateString(d)] = true
		}
	}
	used := len(days)
	return LinkExcuseBudget{
		PerLink:    budget.PerLink,
		WindowDays: budget.WindowDays,
		Used:       used,
		Over:       used > budget.PerLink,
	}
}

// ExcusedSummaryFor computes the status excused summary over the length-day
// window ending at ref (engine-module.md §status.json `excused_30d`; status
// passes 30). records are expected folded. It returns nil when no link was
// excused in the window, so the summary — and the status field — is absent
// for a Ledger with no excuses. Reasons are sorted by date, then chain
// order, with keys no longer in the chain last (sorted among themselves).
func ExcusedSummaryFor(records []DayRecord, chain ChainConfig, ref time.Time, length int, loc *time.Location) *ExcusedSummary {
	if loc == nil {
		loc = time.UTC
	}
	var reasons []ExcusedReason
	for _, r := range records {
		d, ok := inWindow(r, ref, length, loc)
		if !ok {
			continue
		}
		for k, st := range r.Links {
			if st == StatusExcused {
				reasons = append(reasons, ExcusedReason{Date: DateString(d), Link: k, Reason: r.Excuses[k]})
			}
		}
	}
	if len(reasons) == 0 {
		return nil
	}
	keys := chain.LinkKeys()
	pos := func(k string) int {
		if i := slices.Index(keys, k); i >= 0 {
			return i
		}
		return len(keys)
	}
	slices.SortFunc(reasons, func(a, b ExcusedReason) int {
		return cmp.Or(
			cmp.Compare(a.Date, b.Date),
			cmp.Compare(pos(a.Link), pos(b.Link)),
			cmp.Compare(a.Link, b.Link),
		)
	})
	return &ExcusedSummary{Count: len(reasons), Reasons: reasons}
}
