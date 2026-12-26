package workout

// This file owns the workout module's **afternoon follow-up** — an optional
// second periodic in the workout node, beside the daily card. Later in the day
// it sends a short, fixed nudge asking whether today's workout happened, and
// only when nothing is logged yet. Unlike the card it is **model-free**: the
// text is a variant of an operator-authored (or the generic built-in) template
// from internal/nudge, rendered with no values. No provider is built, no prompt
// is read, and this file imports no provider, agent, compose or model package
// (followup_purity_test.go enforces it). See ADR-0017 §2 and
// docs/mvp/workout-module.md §"The follow-up slot".

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	flywheel "github.com/mrz1836/go-flywheel"
	"github.com/mrz1836/go-foundation/clock"

	"github.com/mrz1836/lucid/internal/clockmark"
	"github.com/mrz1836/lucid/internal/config"
	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/flynode"
	"github.com/mrz1836/lucid/internal/nudge"
	"github.com/mrz1836/lucid/internal/observations"
	"github.com/mrz1836/lucid/internal/storage"
)

// Follow-up runtime identifiers. The follow-up shares the workout node's queue
// and job DB (workout.db) with the daily slot; its kind and slug are its own, so
// the two periodics reconcile independently by slug.
const (
	kindFollowup = "lucid_workout_followup"
	slugFollowup = "lucid-workout-followup"

	// followupReceiptWindow keys the follow-up's delivery receipt in the shared
	// companion receipt tree (engine/companion/receipt_workout_followup.json),
	// dated on the occurrence's logical date: one verified message per day.
	followupReceiptWindow = "workout_followup"

	// followupCutoff is how long after its mark a follow-up still sends. Past it
	// a "did you train today?" reads as stale, so the fire skips and alerts. It
	// is a worker constant, not config, like the card's cut-off.
	followupCutoff = 3 * time.Hour

	// followupOffCron is the sentinel cron an off follow-up is declared under,
	// inactive. [followupCron] never builds it (it always names the weekday
	// field as "*" or a list, never a day of month), so turning the follow-up
	// back on is always a schedule change and the job store re-seeds its next
	// run at the next mark — it never fires on the spot from a stale cursor.
	followupOffCron = "0 0 1 1 *"

	// followupTemplateKey names the config key in every template error and log
	// line, so the operator knows which file to fix.
	followupTemplateKey = "workout.followup_template"
)

// SkipWorkoutLogged is the follow-up's skip reason for a day that already has a
// workout logged: designed silence — no send and no alert. It sits beside
// flynode's [flynode.SkipPastCutoff] and [flynode.SkipAlreadyDelivered].
const SkipWorkoutLogged = "workout-logged"

// The follow-up's alerts (docs/mvp/error-states.md §"Scheduled nudges", the
// binding copy), all to the user channel. They name what happened and point at
// the dry-run verb; none says how long anything has gone undone. In the cut-off
// alert the %s is the occurrence's logical date.
const (
	alertFollowupCutoff   = "Lucid skipped the workout follow-up for %s — its sending window had already passed. `lucid workout followup` shows what it would say."
	alertFollowupTemplate = "Lucid could not use the workout follow-up template (workout.followup_template), so the follow-up was not sent. `lucid validate` names the problem; `lucid workout followup` shows what it would say."
	alertFollowupRead     = "Lucid could not read today's workout log, so the workout follow-up was not sent — it never nudges without checking first. `lucid workout followup` shows what it would say."
	alertFollowupSend     = "Lucid could not deliver the workout follow-up — it was not sent. `lucid workout followup` shows what it would say."
	alertFollowupVerify   = "Lucid sent the workout follow-up but could not confirm it is in the channel."
	alertFollowupGuard    = "Lucid could not confirm the earlier workout follow-up is still posted — not re-sending to avoid a duplicate; it will try again."
	alertFollowupReceipt  = "Lucid delivered the workout follow-up but could not record the receipt — a retry may deliver it again; check the channel."
)

// FollowupRunner decides and delivers the afternoon follow-up. [FollowupRunner.Fire]
// is the scheduled (and `--deliver`) path: resolve the occurrence, refuse a
// stale send, skip a day with a workout logged, then deliver once per day with
// read-back through a receipt. [FollowupRunner.Preview] runs the same decisions
// with no send, no receipt, no channel read and no alert — the dry-run verb.
type FollowupRunner struct {
	obs     ObservationsReader
	deliver Deliverer
	store   *storage.Adapter
	cfg     config.WorkoutConfig
	// log receives the runner's own lines (the workout-logged note, a failed
	// alert). It is nil in production — [FollowupRunner.logger] then uses
	// slog.Default(), the supervised daemon log — and injected by tests.
	log *slog.Logger
}

// NewFollowupRunner wires a follow-up runner over the observation reader the
// skip rule reads, the delivery transport, the Ledger store that holds the
// receipt, and the workout config that carries the follow-up's time, weekdays
// and template path. deliver may be nil for a runner that only previews.
func NewFollowupRunner(obs ObservationsReader, deliver Deliverer, store *storage.Adapter, cfg config.WorkoutConfig) *FollowupRunner {
	return &FollowupRunner{obs: obs, deliver: deliver, store: store, cfg: cfg}
}

// FollowupOutcome records how one follow-up decision resolved. Date is the
// occurrence's logical date (YYYY-MM-DD). It is exactly one of: a send — Text
// set, and on [FollowupRunner.Fire] Delivered with its MessageID — or Skipped
// with SkipReason [SkipWorkoutLogged], [flynode.SkipPastCutoff], or (Fire only)
// [flynode.SkipAlreadyDelivered].
type FollowupOutcome struct {
	Date       string
	Delivered  bool
	MessageID  string
	Skipped    bool
	SkipReason string
	Text       string
}

// Preview runs the follow-up's decisions at now with zero side effect: the
// occurrence, the cut-off, the already-logged check and the template render. It
// never sends, never writes a receipt, never reads the channel (so it can never
// report already-delivered) and never alerts. A failed observation read or an
// unusable template is returned as an error.
func (r *FollowupRunner) Preview(_ context.Context, now time.Time) (FollowupOutcome, error) {
	markAt, day, err := r.occurrence(now)
	if err != nil {
		return FollowupOutcome{}, err
	}
	out := FollowupOutcome{Date: engine.DateString(day)}
	if !now.Before(markAt.Add(followupCutoff)) {
		out.Skipped, out.SkipReason = true, flynode.SkipPastCutoff
		return out, nil
	}
	logged, err := r.workoutLogged(now, day)
	if err != nil {
		return FollowupOutcome{}, err
	}
	if logged {
		out.Skipped, out.SkipReason = true, SkipWorkoutLogged
		return out, nil
	}
	text, err := r.compose(day)
	if err != nil {
		return FollowupOutcome{}, err
	}
	out.Text = text
	return out, nil
}

// Fire decides and delivers the follow-up at now, in the one order that keeps
// "never a silent miss" true: resolve the occurrence; inside the cut-off, read
// the observations and skip a day that already has a workout (no send, no
// alert — a failed read alerts and sends nothing, so it never nudges without
// checking); then run [flynode.Fire] to the user channel — refuse a stale send
// past the cut-off (alert), skip an occurrence whose receipt still reads back,
// render the template (an unusable one alerts), send, read back, and persist the
// receipt dated on the occurrence's logical date. No late note: a follow-up
// sends as written or not at all.
func (r *FollowupRunner) Fire(ctx context.Context, now time.Time) (FollowupOutcome, error) {
	markAt, day, err := r.occurrence(now)
	if err != nil {
		return FollowupOutcome{}, err
	}
	date := engine.DateString(day)
	cutoffAt := markAt.Add(followupCutoff)

	if now.Before(cutoffAt) {
		logged, lerr := r.workoutLogged(now, day)
		if lerr != nil {
			r.alert(ctx, alertFollowupRead)
			return FollowupOutcome{}, lerr
		}
		if logged {
			return FollowupOutcome{Date: date, Skipped: true, SkipReason: SkipWorkoutLogged}, nil
		}
	}

	fired, err := flynode.Fire(ctx, now, flynode.Delivery[string]{
		Channel:  engine.ChannelUser,
		CutoffAt: cutoffAt,
		Guard: func(_ context.Context, _ time.Time) (flynode.Receipt, error) {
			rec, ok, rerr := r.store.ReadCompanionReceipt(followupReceiptWindow)
			if rerr != nil {
				return flynode.Receipt{}, fmt.Errorf("workout: read follow-up receipt: %w", rerr)
			}
			if ok && rec.Date == date && rec.MessageID != "" {
				return flynode.Receipt{MessageID: rec.MessageID, Channel: engine.ChannelUser, Found: true}, nil
			}
			return flynode.Receipt{}, nil
		},
		Compose: func(context.Context, time.Time) (string, error) {
			return r.compose(day)
		},
		Send: func(sctx context.Context, channel, text string) (string, error) {
			id, serr := r.deliver.SendReturningID(sctx, channel, text)
			if serr != nil {
				return "", fmt.Errorf("workout: deliver follow-up: %w", serr)
			}
			return id, nil
		},
		Verify: func(vctx context.Context, channel, id string) error {
			if verr := r.deliver.VerifyPresent(vctx, channel, id); verr != nil {
				return fmt.Errorf("workout: verify follow-up delivery: %w", verr)
			}
			return nil
		},
		WriteReceipt: func(wnow time.Time, channel, id string) error {
			if werr := r.store.WriteCompanionReceipt(storage.CompanionReceipt{
				Date:        date,
				Window:      followupReceiptWindow,
				MessageID:   id,
				ChannelID:   channel,
				Verified:    true,
				DeliveredAt: wnow.Format(time.RFC3339),
			}); werr != nil {
				return fmt.Errorf("workout: write follow-up receipt: %w", werr)
			}
			return nil
		},
		Alert:        func(text string) { r.alert(ctx, text) },
		CutoffAlert:  fmt.Sprintf(alertFollowupCutoff, date),
		ComposeAlert: alertFollowupTemplate,
		SendAlert:    alertFollowupSend,
		VerifyAlert:  alertFollowupVerify,
		GuardAlert:   alertFollowupGuard,
		ReceiptAlert: alertFollowupReceipt,
	})
	if err != nil {
		return FollowupOutcome{}, err
	}

	out := FollowupOutcome{
		Date:       date,
		Delivered:  fired.Delivered,
		MessageID:  fired.MessageID,
		Skipped:    fired.Skipped,
		SkipReason: fired.SkipReason,
	}
	if fired.Delivered {
		out.Text = fired.Payload
	}
	return out, nil
}

// occurrence resolves the fire's occurrence: the most recent configured mark at
// or before now on an allowed weekday ([clockmark.MostRecent]), and that mark's
// logical date (04:00 rollover). The cut-off, the receipt and the skip rule all
// key off it, so a catch-up on an off day resolves to the last allowed day's
// mark — long past its cut-off — and can never post a "today" nudge on the
// wrong day. An unset follow-up time (the follow-up is off) resolves to now, to
// the minute, so the on-demand verb previews what it would say right now; the
// scheduled periodic is inactive then and never dispatches.
func (r *FollowupRunner) occurrence(now time.Time) (markAt, logicalDate time.Time, err error) {
	if strings.TrimSpace(r.cfg.FollowupTime) == "" {
		markAt = now.Truncate(time.Minute)
	} else {
		mark, perr := clockmark.Parse(r.cfg.FollowupTime)
		if perr != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("workout: invalid followup_time: %w", perr)
		}
		markAt = clockmark.MostRecent(now, mark, r.cfg.FollowupWeekdays)
	}
	return markAt, observations.LogicalBaseDate(markAt, observations.DefaultRolloverMin), nil
}

// workoutLogged reports whether a workout already falls on the occurrence's
// logical date (ADR-0017 §2, the D2 rule). It reads the composer's own 28-day
// window and folds workout amendments first, so a session re-dated onto the
// day counts on it and one re-dated off it does not. Any `workout` event counts
// — a session or an anchor-only capture ("did real work today", the streak's
// rule); a `body_state` reading never does. A nil reader is a read error: the
// follow-up never nudges without checking.
func (r *FollowupRunner) workoutLogged(now, day time.Time) (bool, error) {
	if r.obs == nil {
		return false, fmt.Errorf("workout: follow-up: %w", errNoObservations)
	}
	events, err := r.obs.RecentObservations(now, defaultTrendWindowDays)
	if err != nil {
		return false, fmt.Errorf("workout: follow-up: read observations: %w", err)
	}
	return workoutOnDay(events, day, now.Location()), nil
}

// workoutOnDay is the pure skip rule behind [FollowupRunner.workoutLogged]:
// after the amendment fold, does any `workout` event's logical day equal day?
func workoutOnDay(events []observations.Event, day time.Time, loc *time.Location) bool {
	y, m, d := day.Date()
	for _, ev := range observations.FoldWorkoutAmendments(events) {
		if ev.Kind != observations.KindWorkout {
			continue
		}
		evDay, ok := eventLogicalDay(ev, loc)
		if !ok {
			continue
		}
		if ey, em, ed := evDay.Date(); ey == y && em == m && ed == d {
			return true
		}
	}
	return false
}

// compose renders the follow-up text for the occurrence's logical date: the
// configured template (or the generic built-in when the path is empty), read
// fresh on every fire, its variant for the date, rendered with no values. A
// template that cannot be read or is refused returns an error naming the key,
// the path and the rule — for the supervised daemon log; the alert never quotes
// the file.
func (r *FollowupRunner) compose(day time.Time) (string, error) {
	path := r.cfg.FollowupTemplate
	tpl, err := nudge.Load(nudge.KindWorkoutFollowup, path)
	if err != nil {
		return "", fmt.Errorf("workout: %s %s: %w", followupTemplateKey, templateLabel(path), err)
	}
	text, err := nudge.Render(tpl.Pick(day), nil)
	if err != nil {
		return "", fmt.Errorf("workout: %s %s: %w", followupTemplateKey, templateLabel(path), err)
	}
	return text, nil
}

// templateLabel names a template path in an error: the quoted path, or the
// built-in default when the key is empty.
func templateLabel(path string) string {
	if path == "" {
		return "(built-in default)"
	}
	return strconv.Quote(path)
}

// alert posts a best-effort ping to the user channel when a follow-up cannot go
// out — the "never silent" floor. Like [Runner.alert] it runs on a context
// detached from the run's cancellation with its own deadline, and a failed
// alert is logged at warn and never masks the error the caller returns.
func (r *FollowupRunner) alert(ctx context.Context, text string) {
	if r.deliver == nil {
		return
	}
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), alertTimeout)
	defer cancel()
	if err := r.deliver.Send(actx, engine.ChannelUser, text); err != nil {
		r.logger().WarnContext(ctx, "alert send failed", "daemon", "workout-followup", "error", err)
	}
}

// logger returns the runner's injected logger, or slog.Default() when none was
// set (production).
func (r *FollowupRunner) logger() *slog.Logger {
	if r.log != nil {
		return r.log
	}
	return slog.Default()
}

// FollowupSkipMarker is the job-run output of a follow-up skipped because the
// day already has a workout logged, so the job store records why no message
// went out: {skipped: true, skip_reason: "workout-logged", date}.
type FollowupSkipMarker struct {
	Skipped    bool   `json:"skipped"`
	SkipReason string `json:"skip_reason"`
	Date       string `json:"date"`
}

// followupWorker fires the afternoon follow-up.
type followupWorker struct {
	r     *FollowupRunner
	clock clock.Clock
}

// Kind names the worker dispatched for kindFollowup.
func (followupWorker) Kind() string { return kindFollowup }

// Work fires the follow-up for now. A day with a workout already logged logs
// one info line and returns the [FollowupSkipMarker] as the job run's output;
// every other outcome returns the empty result, and an error fails the job into
// the supervised log. A job that reaches a worker whose follow-up is off (one
// enqueued before the follow-up was turned off and the daemon restarted) sends
// nothing — the off periodic itself is inactive and never enqueues.
func (w followupWorker) Work(ctx context.Context, job *flywheel.Job[workoutArgs]) (flywheel.Result, error) {
	logger := w.r.logger()
	if job != nil && job.Logger != nil {
		logger = job.Logger
	}
	if !w.r.cfg.FollowupOn() {
		logger.InfoContext(ctx, "workout follow-up: off — no nudge")
		return flywheel.Result{}, nil
	}
	out, err := w.r.Fire(ctx, w.clock.Now(ctx))
	if err != nil {
		return flywheel.Result{}, err
	}
	if out.SkipReason != SkipWorkoutLogged {
		return flywheel.Result{}, nil
	}
	logger.InfoContext(ctx, "workout follow-up: workout already logged — no nudge", "date", out.Date)
	return flywheel.Result{Output: FollowupSkipMarker{Skipped: true, SkipReason: SkipWorkoutLogged, Date: out.Date}}, nil
}

// followupCron builds the follow-up's cron from its time and weekdays: the
// minute and hour of followup_time, and the weekday field as the sorted,
// de-duplicated list — "16:00" with [1,2,3,4,5,6] is "0 16 * * 1,2,3,4,5,6" (no
// Sunday) — or "*" when the list is empty. A malformed time or an out-of-range
// weekday is rejected rather than silently mis-scheduled.
func followupCron(cfg config.WorkoutConfig) (string, error) {
	mark, err := clockmark.Parse(cfg.FollowupTime)
	if err != nil {
		return "", fmt.Errorf("workout: invalid followup_time: %w", err)
	}
	days := "*"
	if len(cfg.FollowupWeekdays) > 0 {
		sorted := slices.Clone(cfg.FollowupWeekdays)
		slices.Sort(sorted)
		sorted = slices.Compact(sorted)
		parts := make([]string, 0, len(sorted))
		for _, d := range sorted {
			if d < 0 || d > 6 {
				return "", fmt.Errorf("workout: invalid followup weekday %d: want 0..6", d)
			}
			parts = append(parts, strconv.Itoa(d))
		}
		days = strings.Join(parts, ",")
	}
	return fmt.Sprintf("%d %d * * %s", mark.Minute(), mark.Hour(), days), nil
}

// upsertFollowupPeriodic reconciles the follow-up periodic (ADR-0017 §5). On,
// it is declared active on [followupCron]; off, it is declared inactive under
// the [followupOffCron] sentinel, so a later re-enable is always a schedule
// change and re-seeds the cursor at the next mark instead of replaying a stale
// one. It is idempotent by slug, safe on every boot, and always goes through
// [flynode.DeclarePeriodic] for the bounded catch-up.
func upsertFollowupPeriodic(ctx context.Context, db flywheel.Executor, cfg config.WorkoutConfig) error {
	p := flynode.Periodic{Slug: slugFollowup, Kind: kindFollowup, Queue: queueName, Cron: followupOffCron, Active: false}
	if cfg.FollowupOn() {
		cron, err := followupCron(cfg)
		if err != nil {
			return err
		}
		p.Cron, p.Active = cron, true
	}
	if err := flynode.DeclarePeriodic(ctx, db, p); err != nil {
		return fmt.Errorf("workout: upsert follow-up periodic: %w", err)
	}
	return nil
}
