package router

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/observations"
	"github.com/mrz1836/lucid/internal/storage"
)

// Engine command verbs stamped on the journal raw entry (engine-module.md
// §Commands: `command: /closeout`, `command: /closeout backfill`). The amend
// verb writes a fresh raw entry carrying the corrected journal text, which a
// correction then supersedes the sealed day's displayed entry with.
const (
	commandCloseout      = "/closeout"
	commandBackfill      = "/closeout backfill"
	commandCloseoutAmend = "/closeout amend"
)

// User-facing copy that is fixed by the spec (engine-module.md §Error
// states). These are matched verbatim by tests.
const (
	partialAckCopy   = "Saved what we got — floor still counts if the survival link ran."
	profileRejectMsg = "No profile by that name — profiles are defined in chain.json, at a Retro (engine §2)."
)

// CloseoutRequest carries one close-out's gathered inputs (from the guided
// flow or the compact form — they build identical requests). Links maps
// each chain link key to done/floor/skipped/excused; it is empty for Skip.
// Excuses maps each excused link key to its reason (engine-module.md
// §"Excused links"); the router re-resolves it against Links and the chain
// before anything is written.
type CloseoutRequest struct {
	Now            time.Time
	Links          map[string]string
	Excuses        map[string]string
	Capacity       int
	LimiterTag     string
	Journal        string
	Mode           string
	ModeDeclaredAt time.Time
	ForceToday     bool // `/closeout today`
	Skip           bool // `/closeout skip`
	Partial        bool // interrupted flow
	Source         string
	Harness        string
	ChannelID      string
	ThreadID       string
}

// CloseoutResult reports what a close-out wrote and the one-line ack.
type CloseoutResult struct {
	DayID       string
	LogicalDate string
	RawID       string
	Completed   bool
	Missed      bool
	Partial     bool
	Idempotent  bool
	Streak      int
	Ack         string
}

// Closeout executes `/closeout` (engine-module.md §"/closeout sequence").
// It resolves the logical day under the governing clock profile, writes
// the journal line to raw/ via the storage adapter (the Engine module
// never touches raw/ — P3), writes or corrects the engine day record, and
// rebuilds status.json. Idempotent on an already-completed day; an
// interrupted partial is completed by an appended correction. `/closeout
// skip` records an honest miss and writes no journal line.
func (r *Router) Closeout(req CloseoutRequest) (CloseoutResult, error) {
	now := whenOr(req.Now)
	loc := now.Location()
	if err := r.prepareEngine(); err != nil {
		return CloseoutResult{}, err
	}
	chain, err := r.store.ReadChainConfig()
	if err != nil {
		return CloseoutResult{}, err
	}
	// Excuses are decided before any read that could lead to a write, so a
	// refused excuse leaves no raw entry, session or day record behind.
	excuses, err := resolveRequestExcuses(chain, req.Links, req.Excuses, req.Skip)
	if err != nil {
		return CloseoutResult{}, err
	}

	logicalDay, profileName, err := r.resolveLogicalDay(chain, now, req.ForceToday)
	if err != nil {
		return CloseoutResult{}, err
	}
	dayID := engine.DayID(logicalDay)

	existing, found, err := r.store.ReadEngineDayFolded(dayID)
	if err != nil {
		return CloseoutResult{}, err
	}
	if found && existing.Completed {
		streak, err := r.currentStreak(loc)
		if err != nil {
			return CloseoutResult{}, err
		}
		return CloseoutResult{
			DayID: dayID, LogicalDate: existing.LogicalDate, Completed: true,
			Idempotent: true, Streak: streak,
			Ack: fmt.Sprintf("Already closed out — streak %d.", streak) +
				sealedExcuseHint(existing.LogicalDate, len(req.Excuses) > 0),
		}, nil
	}

	if req.Skip {
		return r.closeoutSkip(chain, req, logicalDay, profileName, found, loc)
	}
	return r.closeoutRecord(chain, req, excuses, logicalDay, profileName, found, loc)
}

// resolveRequestExcuses re-decides a write's excuses against the chain as it
// stands at write time (engine-module.md §"Excused links"): every excused
// link carries one reason, every reason names an excused link, and only a
// link the chain marks excusable — never the survival link — is excused. It
// returns the reasons to store (nil when no link is excused) or the
// refusal as an *engine.ExcuseError. A skip carries no link states, so any
// excuse on it is refused (Ex-9). The CLI resolves the same rules first;
// this second pass guards every other caller.
func resolveRequestExcuses(chain engine.ChainConfig, links, excuses map[string]string, skip bool) (map[string]string, error) {
	if skip && len(excuses) > 0 {
		return nil, &engine.ExcuseError{Code: engine.ExcuseWithSkip}
	}
	specs := make([]engine.ExcuseSpec, 0, len(excuses))
	for _, k := range slices.Sorted(maps.Keys(excuses)) {
		specs = append(specs, engine.ExcuseSpec{Link: k, Reason: excuses[k]})
	}
	return engine.ResolveExcuses(chain, links, specs)
}

// excusedAckSuffix is the " Excused: <keys>." tail a close-out or backfill
// ack gains when at least one link is excused — link keys only, in chain
// order (engine-module.md §"Excused links": Acks). It is empty otherwise,
// so an ack without excuses is byte-identical.
func excusedAckSuffix(chain engine.ChainConfig, rec engine.DayRecord) string {
	var keys []string
	for _, k := range chain.LinkKeys() {
		if rec.Links[k] == engine.StatusExcused {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return ""
	}
	return " Excused: " + strings.Join(keys, ", ") + "."
}

// sealedExcuseHint is the tail an idempotent "Already closed out" ack gains
// when the request carried excuses: a sealed day is never re-recorded, so it
// names the one path that excuses a skipped link there. It is empty when no
// excuse was given.
func sealedExcuseHint(logicalDate string, excused bool) string {
	if !excused {
		return ""
	}
	return " To excuse a skipped link on a sealed day: lucid closeout amend --day " +
		logicalDate + " --excuse <link>:<reason>."
}

// resolveLogicalDay picks the logical day a close-out at now answers, under
// the profile governing now's wall date, applying the night-shift back-
// attribution when the previous logical day is unrecorded.
func (r *Router) resolveLogicalDay(chain engine.ChainConfig, now time.Time, forceToday bool) (day time.Time, profile string, err error) {
	state, err := r.store.ReadProfileState()
	if err != nil {
		return time.Time{}, "", err
	}
	profile = engine.GoverningProfile(now, state.History, now.Location())
	clocks, err := chain.ClocksFor(profile)
	if err != nil {
		return time.Time{}, "", err
	}
	base := clocks.BaseLogicalDate(now)
	prevID := engine.DayID(engine.AddDays(base, -1))
	_, prevFound, err := r.store.ReadEngineDay(prevID)
	if err != nil {
		return time.Time{}, "", err
	}
	return clocks.ResolveLogicalDay(now, prevFound, forceToday), profile, nil
}

// closeoutSkip records an explicit miss for the logical day (honest zero).
// It writes no journal line — a miss carries no reflection.
func (r *Router) closeoutSkip(chain engine.ChainConfig, req CloseoutRequest, logicalDay time.Time, profile string, existing bool, loc *time.Location) (CloseoutResult, error) {
	if existing {
		streak, err := r.currentStreak(loc)
		if err != nil {
			return CloseoutResult{}, err
		}
		return CloseoutResult{
			DayID: engine.DayID(logicalDay), LogicalDate: engine.DateString(logicalDay),
			Idempotent: true, Streak: streak,
			Ack: fmt.Sprintf("Already recorded for %s.", engine.DateString(logicalDay)),
		}, nil
	}
	rec := engine.BuildDayRecord(chain, engine.CloseoutInput{
		LogicalDay: logicalDay, RecordedAt: whenOr(req.Now), Profile: profile, Skip: true,
	})
	if err := r.store.WriteEngineDay(rec); err != nil {
		return CloseoutResult{}, err
	}
	status, err := r.store.RebuildEngineStatus(loc)
	if err != nil {
		return CloseoutResult{}, err
	}
	return CloseoutResult{
		DayID: rec.DayID, LogicalDate: rec.LogicalDate, Missed: true, Streak: status.CurrentStreak,
		Ack: fmt.Sprintf("Recorded a miss for %s.", rec.LogicalDate),
	}, nil
}

// closeoutRecord writes (or completes) a full close-out: the journal line
// to raw/, then a fresh day record or a completing correction, then a
// status rebuild.
func (r *Router) closeoutRecord(chain engine.ChainConfig, req CloseoutRequest, excuses map[string]string, logicalDay time.Time, profile string, existing bool, loc *time.Location) (CloseoutResult, error) {
	rawID, err := r.writeJournal(req, commandCloseout, whenOr(req.Now), storage.PrecisionExact, nil)
	if err != nil {
		return CloseoutResult{}, err
	}

	in := engine.CloseoutInput{
		LogicalDay:     logicalDay,
		RecordedAt:     whenOr(req.Now),
		Links:          req.Links,
		Excuses:        excuses,
		Capacity:       req.Capacity,
		LimiterTag:     req.LimiterTag,
		RawEntryID:     rawID,
		Mode:           engine.Mode(req.Mode),
		ModeDeclaredAt: formatDeclared(req.ModeDeclaredAt),
		Profile:        profile,
		Partial:        req.Partial,
	}
	rec := engine.BuildDayRecord(chain, in)

	if existing {
		if err = r.store.AppendEngineCorrection(rec.DayID, completingCorrection(rec, whenOr(req.Now))); err != nil {
			return CloseoutResult{}, err
		}
	} else if err = r.store.WriteEngineDay(rec); err != nil {
		return CloseoutResult{}, err
	}

	status, err := r.store.RebuildEngineStatus(loc)
	if err != nil {
		return CloseoutResult{}, err
	}
	return CloseoutResult{
		DayID: rec.DayID, LogicalDate: rec.LogicalDate, RawID: rawID,
		Completed: rec.Completed, Missed: rec.Missed, Partial: rec.Partial,
		Streak: status.CurrentStreak, Ack: closeoutAck(rec, status.CurrentStreak) + excusedAckSuffix(chain, rec),
	}, nil
}

// completingCorrection folds a prior partial (or otherwise incomplete) day
// record up to the freshly gathered close-out — the "/closeout again
// appends corrections" path (engine-module.md §Error states). Every field
// it names is foldable. excuses rides along only when the record has any
// (it folds with links), so a correction without excuses is byte-identical.
func completingCorrection(rec engine.DayRecord, at time.Time) engine.Correction {
	fields := map[string]any{
		"links":        rec.Links,
		"floor_day":    rec.FloorDay,
		"completed":    rec.Completed,
		"missed":       rec.Missed,
		"partial":      rec.Partial,
		"capacity":     rec.Capacity,
		"limiter_tag":  rec.LimiterTag,
		"raw_entry_id": rec.RawEntryID,
	}
	if len(rec.Excuses) > 0 {
		fields["excuses"] = rec.Excuses
	}
	return engine.Correction{
		At:     at.Format(time.RFC3339),
		Fields: fields,
		Reason: "close-out completed after an interrupted flow",
		Source: "user",
	}
}

// closeoutAck builds the one-line streak ack — no celebration theater
// (engine-module.md step 7). A partial reuses the fixed interrupted-flow
// copy.
func closeoutAck(rec engine.DayRecord, streak int) string {
	if rec.Partial {
		return partialAckCopy
	}
	if rec.Completed {
		return fmt.Sprintf("Closed out %s — streak %d.", rec.LogicalDate, streak)
	}
	return fmt.Sprintf("Recorded %s — the survival link didn't run, so it's a miss.", rec.LogicalDate)
}

// writeJournal writes the close-out journal line as one immutable raw
// entry plus its session record, exactly like /log — the Engine never
// reads it back (P3). occurredEnd is nil except where a range applies.
func (r *Router) writeJournal(req CloseoutRequest, command string, occurredAt time.Time, precision string, occurredEnd *time.Time) (string, error) {
	now := whenOr(req.Now)
	res, err := r.store.WriteRaw(storage.RawEntry{
		RecordedAt:          now,
		OccurredAt:          occurredAt,
		OccurredAtPrecision: precision,
		OccurredAtEnd:       occurredEnd,
		Source:              orDefaultSource(req.Source),
		Command:             command,
		Body:                req.Journal,
	})
	if err != nil {
		return "", fmt.Errorf("could not write the close-out journal line; nothing was saved: %w", err)
	}
	if _, err := r.store.WriteSession(storage.Session{
		ID:            res.SessionID,
		StartedAt:     now,
		EndedAt:       now,
		Harness:       orDefaultSource(req.Harness),
		ChannelID:     req.ChannelID,
		ThreadID:      req.ThreadID,
		Command:       command,
		RawEntryIDs:   []string{res.RawID},
		AgentVersions: r.cfg.AgentVersions,
	}); err != nil {
		return "", fmt.Errorf("could not write the session record for %s: %w", res.RawID, err)
	}
	return res.RawID, nil
}

// currentStreak reads the folded day records and computes the current
// streak without writing — used for the idempotent acks.
func (r *Router) currentStreak(loc *time.Location) (int, error) {
	records, err := r.store.ReadEngineDays()
	if err != nil {
		return 0, err
	}
	return engine.ComputeStreaks(records, loc).Current, nil
}

// Chain returns the chain config, scaffolding the engine tree first so a
// fresh Ledger resolves a default chain rather than erroring. It is the
// read the CLI uses to parse the compact close-out form against the
// chain's link order.
func (r *Router) Chain() (engine.ChainConfig, error) {
	if err := r.store.ScaffoldEngine(); err != nil {
		return engine.ChainConfig{}, err
	}
	return r.store.ReadChainConfig()
}

// whenOr returns t, or the wall clock when t is zero.
func whenOr(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now()
	}
	return t
}

// formatDeclared renders a mode-declaration timestamp, or "" when unset.
func formatDeclared(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

// AmendCloseoutRequest carries the inputs for an amendment. DayArg is the
// `--day` grammar naming an already-sealed day. Journal is the corrected
// journal text: required (non-empty) for a journal-only amend, optional when
// Excuses is given. Excuses, when non-empty, turns each named skipped
// excusable link into excused with its reason (engine-module.md §"Excused
// links"). Source and Harness identify the caller, exactly as on a
// close-out.
type AmendCloseoutRequest struct {
	Now     time.Time
	DayArg  string // resolved via observations.ResolveDay
	Journal string // the corrected journal text; required without Excuses
	Excuses []engine.ExcuseSpec
	Source  string
	Harness string
}

// AmendCloseoutResult reports what the amendment wrote: the day it landed on,
// the superseded (old) raw entry, and the freshly written (new) one — empty
// for an excuse-only amend, which writes no journal. Excused lists the links
// the amend excused, in chain order.
type AmendCloseoutResult struct {
	DayID       string
	LogicalDate string
	OldRawID    string
	NewRawID    string
	Excused     []string
	Ack         string
}

// AmendCloseout appends a journal correction to an existing sealed closeout.
// It writes a new raw entry with the corrected text, then appends a correction
// setting only raw_entry_id to the new entry — the last-write-wins fold makes
// the corrected text display while the original stays traceable in history (the
// base record's raw_entry_id and the original raw file are never rewritten).
// Engine-critical fields (links, capacity, completed, missed, streak) are never
// touched: the correction carries a single foldable field and no status rebuild
// runs, because the amend changes only which journal the day displays. It
// refuses if the journal is empty, the day does not exist, the day is a skip
// record (no journal was written), or DayArg resolves to a future date.
func (r *Router) AmendCloseout(req AmendCloseoutRequest) (AmendCloseoutResult, error) {
	if len(req.Excuses) > 0 {
		return r.amendExcuses(req)
	}
	now := whenOr(req.Now)
	if strings.TrimSpace(req.Journal) == "" {
		return AmendCloseoutResult{}, fmt.Errorf("journal text is required for amend")
	}
	if err := r.prepareEngine(); err != nil {
		return AmendCloseoutResult{}, err
	}

	// The day is read through the shared strict grammar; a future day is
	// refused before anything is written (error-states.md §B-2).
	target, err := resolveAmendDay(req.DayArg, now)
	if err != nil {
		return AmendCloseoutResult{}, err
	}
	dayID := engine.DayID(target)
	logicalDate := engine.DateString(target)

	// The record must already exist and carry a journal — a skip wrote none, so
	// there is nothing to supersede. Folding resolves the currently-displayed
	// raw entry, which may itself be a prior amendment.
	existing, found, err := r.store.ReadEngineDayFolded(dayID)
	if err != nil {
		return AmendCloseoutResult{}, err
	}
	if !found {
		return AmendCloseoutResult{}, fmt.Errorf("no closeout record found for %s", logicalDate)
	}
	if existing.RawEntryID == "" {
		return AmendCloseoutResult{}, fmt.Errorf("cannot amend a skip record — no journal was written")
	}

	newRawID, err := r.writeAmendJournal(req, now, target)
	if err != nil {
		return AmendCloseoutResult{}, err
	}

	// A single-field correction supersedes only the displayed raw_entry_id;
	// AppendEngineCorrection rejects any immutable field, so this cannot reach an
	// Engine-critical value even if the map were widened by mistake.
	corr := engine.Correction{
		At:     now.Format(time.RFC3339),
		Fields: map[string]any{"raw_entry_id": newRawID},
		Reason: "journal amended via closeout amend",
		Source: "user",
	}
	if err = r.store.AppendEngineCorrection(dayID, corr); err != nil {
		return AmendCloseoutResult{}, err
	}

	return AmendCloseoutResult{
		DayID:       dayID,
		LogicalDate: logicalDate,
		OldRawID:    existing.RawEntryID,
		NewRawID:    newRawID,
		Ack:         fmt.Sprintf("Amended the journal for %s.", logicalDate),
	}, nil
}

// amendExcuses executes `closeout amend --excuse` (engine-module.md §"Excused
// links"): it turns each named skipped excusable link on a sealed day into
// excused, with its reason, by appending one correction that carries the full
// new links and excuses maps (plus raw_entry_id when a corrected journal is
// also given), then rebuilds status.json. It is the only link-state change a
// sealed day accepts, and every refusal is decided before anything is
// written, in this order: the day (unreadable or future), the amend window
// (today back to backfill_window_days), each excuse against the chain
// (malformed Ex-4, unknown Ex-6, twice Ex-7, the survival link Ex-2, not
// excusable Ex-1), then the record — a missing day or link state, a recorded
// miss, and a link that was done, floor or already excused (Ex-10).
// Completion, the streak, floor_day and capacity cannot change: the survival
// link is never excusable, and excused is neutral for floor_day exactly as
// skipped is.
func (r *Router) amendExcuses(req AmendCloseoutRequest) (AmendCloseoutResult, error) {
	now := whenOr(req.Now)
	loc := now.Location()
	if req.Journal != "" && strings.TrimSpace(req.Journal) == "" {
		return AmendCloseoutResult{}, fmt.Errorf("journal text is required for amend")
	}
	if err := r.prepareEngine(); err != nil {
		return AmendCloseoutResult{}, err
	}
	chain, err := r.store.ReadChainConfig()
	if err != nil {
		return AmendCloseoutResult{}, err
	}
	target, err := resolveAmendDay(req.DayArg, now)
	if err != nil {
		return AmendCloseoutResult{}, err
	}
	dayID := engine.DayID(target)
	logicalDate := engine.DateString(target)

	today, err := r.baseLogicalDay(chain, now)
	if err != nil {
		return AmendCloseoutResult{}, err
	}
	if !engine.AmendInWindow(target, today, chain.BackfillWindowDays) {
		return AmendCloseoutResult{}, &engine.AmendExcuseError{
			Cause: engine.AmendOutsideWindow, Date: logicalDate, Window: chain.BackfillWindowDays,
		}
	}

	reasons, err := amendExcuseReasons(chain, req.Excuses)
	if err != nil {
		return AmendCloseoutResult{}, err
	}
	keys := orderedExcusedKeys(chain, reasons)

	existing, found, err := r.store.ReadEngineDayFolded(dayID)
	if err != nil {
		return AmendCloseoutResult{}, err
	}
	if err = checkAmendable(existing, found, keys, logicalDate); err != nil {
		return AmendCloseoutResult{}, err
	}

	corr := engine.Correction{
		At:     now.Format(time.RFC3339),
		Fields: amendedLinkFields(existing, reasons),
		Reason: "skipped link excused via closeout amend",
		Source: "user",
	}
	// The storage op refuses an inconsistent pair too; checking it here, before
	// the journal is written, keeps a refusal from leaving a raw entry behind.
	if err = engine.ValidateCorrectionExcuses(corr); err != nil {
		return AmendCloseoutResult{}, err
	}

	var newRawID string
	if req.Journal != "" {
		newRawID, err = r.writeAmendJournal(req, now, target)
		if err != nil {
			return AmendCloseoutResult{}, err
		}
		corr.Fields["raw_entry_id"] = newRawID
	}
	if err = r.store.AppendEngineCorrection(dayID, corr); err != nil {
		return AmendCloseoutResult{}, err
	}
	if _, err = r.store.RebuildEngineStatus(loc); err != nil {
		return AmendCloseoutResult{}, err
	}

	names := strings.Join(keys, ", ")
	ack := fmt.Sprintf("Excused %s for %s.", names, logicalDate)
	if newRawID != "" {
		ack = fmt.Sprintf("Amended the journal and excused %s for %s.", names, logicalDate)
	}
	return AmendCloseoutResult{
		DayID: dayID, LogicalDate: logicalDate, OldRawID: existing.RawEntryID,
		NewRawID: newRawID, Excused: keys, Ack: ack,
	}, nil
}

// writeAmendJournal writes an amend's corrected journal as a fresh immutable
// raw entry recorded now, its occurred_at attributed to the amended day
// (approximate) — the same shape a backfill uses for a past day's journal.
func (r *Router) writeAmendJournal(req AmendCloseoutRequest, now, target time.Time) (string, error) {
	return r.writeJournal(CloseoutRequest{
		Now: now, Journal: req.Journal, Source: req.Source, Harness: req.Harness,
	}, commandCloseoutAmend, target.Add(12*time.Hour), storage.PrecisionApproximate, nil)
}

// resolveAmendDay reads an amend's `--day` through the shared strict grammar:
// a future day, or one the grammar cannot read, is refused before anything is
// written (error-states.md §B-1, §B-2).
func resolveAmendDay(dayArg string, now time.Time) (time.Time, error) {
	res, err := observations.ResolveDay(dayArg, now, observations.DayOptions{AllowPartial: true})
	switch {
	case errors.Is(err, observations.ErrDayFuture):
		return time.Time{}, fmt.Errorf("cannot amend a future date")
	case err != nil:
		return time.Time{}, fmt.Errorf(
			"could not read the day %q (want %s)", dayArg, observations.AcceptedDayForms,
		)
	}
	return engine.DateOf(res.OccurredAt), nil
}

// baseLogicalDay is the logical day now falls in under the profile governing
// it — the "today" an amend window counts back from, so tonight's sealed day
// is inside it.
func (r *Router) baseLogicalDay(chain engine.ChainConfig, now time.Time) (time.Time, error) {
	state, err := r.store.ReadProfileState()
	if err != nil {
		return time.Time{}, err
	}
	clocks, err := chain.ClocksFor(engine.GoverningProfile(now, state.History, now.Location()))
	if err != nil {
		return time.Time{}, err
	}
	return clocks.BaseLogicalDate(now), nil
}

// amendExcuseReasons checks an amend's excuses against the chain with the
// close-out's own resolver, as if each named link were marked e: a malformed
// excuse (Ex-4), an unknown link (Ex-6), a link named twice (Ex-7), the
// survival link (Ex-2) and a link the chain does not mark excusable (Ex-1)
// are refused, in that order. It returns the reasons keyed by link.
func amendExcuseReasons(chain engine.ChainConfig, specs []engine.ExcuseSpec) (map[string]string, error) {
	marked := make(map[string]string, len(specs))
	for _, sp := range specs {
		marked[strings.TrimSpace(sp.Link)] = engine.StatusExcused
	}
	return engine.ResolveExcuses(chain, marked, specs)
}

// orderedExcusedKeys returns the keys of reasons in chain order.
func orderedExcusedKeys(chain engine.ChainConfig, reasons map[string]string) []string {
	keys := make([]string, 0, len(reasons))
	for _, k := range chain.LinkKeys() {
		if _, ok := reasons[k]; ok {
			keys = append(keys, k)
		}
	}
	return keys
}

// checkAmendable decides whether every link an amend names can turn from
// skipped to excused on the folded record (error-states.md Ex-10): the day
// must be recorded, carry link states (a recorded miss has none), and hold
// each link as skipped — done and floor stay as recorded, and an excused
// link is already excused. Links are checked in chain order and the first
// refusal wins.
func checkAmendable(rec engine.DayRecord, found bool, keys []string, date string) error {
	if !found {
		return &engine.AmendExcuseError{Cause: engine.AmendNoState, Link: keys[0], Date: date}
	}
	if len(rec.Links) == 0 {
		return &engine.AmendExcuseError{Cause: engine.AmendSkipRecord, Date: date}
	}
	for _, k := range keys {
		switch state, ok := rec.Links[k]; {
		case !ok:
			return &engine.AmendExcuseError{Cause: engine.AmendNoState, Link: k, Date: date}
		case state == engine.StatusDone || state == engine.StatusFloor:
			return &engine.AmendExcuseError{Cause: engine.AmendDoneOrFloor, Link: k, State: state, Date: date}
		case state == engine.StatusExcused:
			return &engine.AmendExcuseError{Cause: engine.AmendAlreadyExcused, Link: k, Date: date}
		case state != engine.StatusSkipped:
			return &engine.AmendExcuseError{Cause: engine.AmendNoState, Link: k, Date: date}
		}
	}
	return nil
}

// amendedLinkFields builds the excuse amend's correction fields: the folded
// record's full links map with each excused link set to excused, and its
// excuses map with the new reasons added. Both are carried whole because a
// correction naming links replaces both maps (excuses folds with links).
func amendedLinkFields(rec engine.DayRecord, reasons map[string]string) map[string]any {
	links := maps.Clone(rec.Links)
	excuses := maps.Clone(rec.Excuses)
	if excuses == nil {
		excuses = make(map[string]string, len(reasons))
	}
	for k, reason := range reasons {
		links[k] = engine.StatusExcused
		excuses[k] = reason
	}
	return map[string]any{"links": links, "excuses": excuses}
}
