package workout

// This file owns the workout module's **daily-slot daemon** — the configurable-
// time periodic that delivers the workout recommendation once a day. It mirrors
// internal/companion/run.go exactly: a disposable flywheel node beside the Engine
// and the companion, delivery idempotency + read-back through a persisted
// receipt, a bounded missed-fire catch-up, a deterministic fallback on a
// provider outage, and a loud alert on any total miss — never a silent empty
// send. The only shape difference is that the workout has a single window (not a
// morning/night pair) and its fire time is the operator's configurable
// WorkoutConfig.SlotTime (default midday) rather than a chain mark. See
// docs/mvp/workout-module.md §"Surfaces" and §"The daily slot".

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	flywheel "github.com/mrz1836/go-flywheel"
	"github.com/mrz1836/go-foundation/clock"

	"github.com/mrz1836/lucid/internal/clockmark"
	"github.com/mrz1836/lucid/internal/composekit"
	"github.com/mrz1836/lucid/internal/config"
	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/flynode"
	"github.com/mrz1836/lucid/internal/storage"
)

// Job runtime identifiers. The workout slot runs its own disposable flywheel
// node beside the Engine's and the companion's, so its queue, kind, and slug are
// distinct: the three periodic sets never collide, and a restart reconciles the
// workout slot by slug without duplicating.
const (
	queueName = "lucid-workout"
	kindDaily = "lucid_workout_daily"
	slugDaily = "lucid-workout-daily"

	// envWorkoutDB overrides the job-DB path when --db is not passed. Like the
	// Engine's flywheel.db and the companion's companion.db it is disposable
	// machinery, not Ledger truth, so it lives outside ~/.lucid by default.
	envWorkoutDB = "LUCID_WORKOUT_DB"

	// receiptWindow keys the workout slot's delivery receipt in the shared
	// companion receipt tree (engine/companion/receipt_workout.json). The single
	// daily slot reuses the companion receipt machinery, so its idempotency guard
	// is byte-identical to the morning/night windows'.
	receiptWindow = "workout"

	// defaultSlot is the slot's fallback fire time when WorkoutConfig.SlotTime is
	// empty — midday, aligned to the default midday workout. Config validation
	// requires a slot_time whenever the feature is enabled, so this only guards a
	// direct programmatic Run started with an unset slot.
	defaultSlot = "12:00"

	// lateGrace is how long after the slot mark a fire still counts as on-time.
	// Beyond it the fire was almost certainly a backfill after the host was
	// asleep, so the message carries the honest late note; a fire within the grace
	// (a healthy on-time tick) carries none.
	lateGrace = 30 * time.Minute

	// cutoffWindow is how long after the slot mark a fire still delivers. Past it
	// the host was down long enough that "today's session" would read as stale, so
	// the slot skips the send and alerts instead. A midday (12:00) slot therefore
	// rides until 18:00 local. It is a worker constant, not config: the staleness
	// horizon is fixed by the contract, not tuned per instance.
	cutoffWindow = 6 * time.Hour

	// lateNote prefixes a message delivered materially after its slot mark — an
	// honest "this is late, the machine was down" rather than a silent slip.
	lateNote = "(late — host was asleep)"
)

var (
	errNoStore    = errors.New("workout: store is required")
	errNoNotifier = errors.New("workout: notifier is required")
	errNoMetrics  = errors.New("workout: metrics reader is required")

	// errNoObservations is the follow-up's refusal to decide without its
	// observation reader: the skip rule must read before it nudges.
	errNoObservations = errors.New("observations reader is required")
)

// MessageComposer composes the day's workout message. *Composer satisfies it;
// the node tests inject a scripted fake so the missed-fire, idempotency, and
// alerting logic is exercised without a live provider.
type MessageComposer interface {
	Compose(ctx context.Context, now time.Time) (Result, error)
}

// Deliverer is the notifier surface the slot delivers through. The
// message-id-returning send plus the read-back verify give the "a real Discord
// id reappears in the channel" guarantee and the idempotency the receipt keys
// on; the plain Send carries the loud alert when a fire cannot deliver its real
// message. *notify.Discord satisfies all three.
type Deliverer interface {
	SendReturningID(ctx context.Context, channel, text string) (string, error)
	VerifyPresent(ctx context.Context, channel, messageID string) error
	Send(ctx context.Context, channel, text string) error
}

// Runner delivers one composed workout recommendation for the day with the
// life-critical guarantees layered on top of [Composer]: a bounded missed-fire
// catch-up, delivery idempotency + read-back through a persisted receipt, and a
// loud alert on any total miss — never a silent empty send. The node worker and
// the `lucid workout fire` verb share it so an on-demand fire and a scheduled
// fire take the exact same path.
type Runner struct {
	compose MessageComposer
	deliver Deliverer
	store   *storage.Adapter
	slot    string
	// log receives the runner's own warn lines (a failed alert). It is nil in
	// production — [Runner.logger] then uses slog.Default(), which lands in the
	// supervised daemon log — and injected by tests to capture the lines.
	log *slog.Logger
}

// NewRunner wires a Runner over the compose dependencies, the delivery
// transport, and the Ledger store that holds the delivery receipts. The slot
// mark is read from the workout config so an on-demand `fire` uses the same
// configured fire time the scheduled node does.
func NewRunner(d Deps, deliver Deliverer, store *storage.Adapter) *Runner {
	return &Runner{compose: New(d), deliver: deliver, store: store, slot: d.Workout.SlotTime}
}

// Outcome records how one fire resolved so the CLI and the tests can report it.
// A fire is exactly one of: Delivered (with a MessageID and, on a late/backfill
// fire, Late), or Skipped (SkipReason "already-delivered" for the idempotent
// path, "past-cutoff" for the stale-window refusal). Fallback records the
// deterministic path fired (the provider was unreachable — only warmth was
// lost); Text carries the delivered body for logging. FallbackReason,
// FallbackError, and FallbackDetail carry the composer's record of why a
// fallback fired (see [Result]) up to the scheduled worker, which reports it.
type Outcome struct {
	Delivered      bool
	MessageID      string
	Late           bool
	Fallback       bool
	Skipped        bool
	SkipReason     string
	Text           string
	FallbackReason string
	FallbackError  string
	FallbackDetail string
}

// Fire composes and delivers the day's workout message at `now`, honoring the
// whole reliability contract in order: refuse a stale send past the cut-off
// (alert instead), skip an already-delivered day idempotently (a verified
// receipt that still reads back), compose (deterministic fallback on a provider
// outage, loud on any other failure), prefix the late note on a backfilled fire,
// deliver with read-back, and persist the receipt. Any total send failure fires
// a best-effort alert and returns a loud error — silence is the one outcome it
// never produces.
func (r *Runner) Fire(ctx context.Context, now time.Time) (Outcome, error) {
	markAt, err := atClock(now, slotOrDefault(r.slot))
	if err != nil {
		return Outcome{}, err
	}
	cutoffAt := markAt.Add(cutoffWindow)

	fired, err := flynode.Fire(ctx, now, flynode.Delivery[Result]{
		Channel:  engine.ChannelUser,
		CutoffAt: cutoffAt,
		LateAt:   markAt.Add(lateGrace),
		Guard: func(_ context.Context, gnow time.Time) (flynode.Receipt, error) {
			rec, ok, rerr := r.store.ReadCompanionReceipt(receiptWindow)
			if rerr != nil {
				return flynode.Receipt{}, fmt.Errorf("workout: read receipt: %w", rerr)
			}
			if ok && rec.Date == engine.DateString(engine.DateOf(gnow)) && rec.MessageID != "" {
				return flynode.Receipt{MessageID: rec.MessageID, Channel: engine.ChannelUser, Found: true}, nil
			}
			return flynode.Receipt{}, nil
		},
		Compose: func(cctx context.Context, cnow time.Time) (Result, error) {
			return r.compose.Compose(cctx, cnow)
		},
		LatePrefix: func(res Result) Result {
			res.Text = lateNote + "\n\n" + res.Text
			return res
		},
		Send: func(sctx context.Context, channel string, res Result) (string, error) {
			id, serr := r.deliver.SendReturningID(sctx, channel, res.Text)
			if serr != nil {
				return "", fmt.Errorf("workout: deliver: %w", serr)
			}
			return id, nil
		},
		Verify: func(vctx context.Context, channel, id string) error {
			if verr := r.deliver.VerifyPresent(vctx, channel, id); verr != nil {
				return fmt.Errorf("workout: verify delivery: %w", verr)
			}
			return nil
		},
		WriteReceipt: func(wnow time.Time, channel, id string) error {
			if werr := r.store.WriteCompanionReceipt(storage.CompanionReceipt{
				Date:        engine.DateString(engine.DateOf(wnow)),
				Window:      receiptWindow,
				MessageID:   id,
				ChannelID:   channel,
				Verified:    true,
				DeliveredAt: wnow.Format(time.RFC3339),
			}); werr != nil {
				return fmt.Errorf("workout: write receipt: %w", werr)
			}
			return nil
		},
		Alert:        func(text string) { r.alert(ctx, text) },
		CutoffAlert:  fmt.Sprintf("Lucid workout slot skipped — it is past the %s delivery window (the host was asleep at the slot time). No stale recommendation was posted.", cutoffAt.Format("15:04")),
		ComposeAlert: "Lucid workout slot could not compose a recommendation — the scheduled send did not go out.",
		SendAlert:    "Lucid workout slot failed to deliver — the scheduled send did not go out.",
		VerifyAlert:  "Lucid workout slot sent a message that could not be verified in the channel.",
		GuardAlert:   "Lucid workout slot could not confirm the earlier delivery is still posted — not re-sending to avoid a duplicate; it will retry.",
		ReceiptAlert: "Lucid workout slot delivered but could not record the receipt — a retry may re-post; check the channel.",
	})
	if err != nil {
		return Outcome{}, err
	}

	return Outcome{
		Delivered:      fired.Delivered,
		MessageID:      fired.MessageID,
		Late:           fired.Late,
		Skipped:        fired.Skipped,
		SkipReason:     fired.SkipReason,
		Fallback:       fired.Payload.Fallback,
		Text:           fired.Payload.Text,
		FallbackReason: fired.Payload.FallbackReason,
		FallbackError:  fired.Payload.FallbackError,
		FallbackDetail: fired.Payload.FallbackDetail,
	}, nil
}

// fallbackDaemon names the workout slot in a fallback report's log line, job-run
// marker, and once-a-day ping receipt; fallbackKind names the message in the
// user-channel ping.
const (
	fallbackDaemon = "workout"
	fallbackKind   = "workout card"
)

// reportFallback makes a delivered scheduled fallback loud. It runs only in the
// scheduled worker, after Fire returned delivered with its receipt persisted —
// never inside the shared fire path — so the on-demand `lucid workout fire`
// keeps its printed note and never pings, and nothing here can delay, fail, or
// unwind the send.
//
// A model-phrased send or a skipped fire returns the empty result (no
// compose_fallback marker). A delivered fallback is handed to
// [flynode.ReportFallback] as daemon workout: it always logs the warn line and
// returns the marker, and pings the user channel once per local day across
// every daemon, claimed through the store's ping receipt.
func (r *Runner) reportFallback(ctx context.Context, logger *slog.Logger, out Outcome, now time.Time) flywheel.Result {
	if !out.Delivered || !out.Fallback {
		return flywheel.Result{}
	}
	return flynode.ReportFallback(ctx, logger, flynode.FallbackReport{
		Daemon: fallbackDaemon,
		Reason: out.FallbackReason,
		Error:  out.FallbackError,
		Day:    engine.DateString(engine.DateOf(now)),
		Ping:   composekit.FallbackPing(fallbackKind, out.FallbackReason, out.FallbackDetail),
		Claim: func(fr flynode.FallbackReport) (bool, error) {
			return r.store.ClaimComposeFallbackPing(storage.ComposeFallbackPing{
				Date:     fr.Day,
				Daemon:   fr.Daemon,
				Reason:   fr.Reason,
				PingedAt: now.Format(time.RFC3339),
			})
		},
		Alert: func(text string) { r.alert(ctx, text) },
	})
}

// loggerOf returns the attempt's job logger (flywheel's, carrying job_id / kind
// / run_id), or nil when the job or its logger is unset — which
// [flynode.ReportFallback] resolves to slog.Default(), so a bare job never
// panics.
func loggerOf(job *flywheel.Job[workoutArgs]) *slog.Logger {
	if job == nil {
		return nil
	}
	return job.Logger
}

// alertTimeout bounds a detached best-effort alert: it sits above the notifier's
// own ~20s HTTP budget so a legitimately slow (cold-start) alert is never cut
// short, while still bounding how long a wedged channel can delay a shutdown.
const alertTimeout = 30 * time.Second

// alert posts a best-effort loud ping to the user channel when a workout fire
// cannot deliver its real message — the "never silent" floor. It is deliberately
// best-effort: if the channel itself is unreachable the returned error from
// [Runner.Fire] is the loud signal (it fails the job and lands in the supervised
// daemon log), and a failed alert must not mask that original error. A failed
// alert is itself logged at warn ("alert send failed") rather than silently
// dropped, and still never replaces the error the caller returns.
//
// The alert runs on a context DETACHED from the run's cancellation
// (context.WithoutCancel): a stop signal mid-send (error-states Sc-6) cancels
// the Fire ctx, and reusing it here would abort the alert POST at the transport
// exactly when a run is torn down — the loud floor going silent at the one
// moment it matters most. A bounded deadline still keeps a wedged channel from
// hanging shutdown.
func (r *Runner) alert(ctx context.Context, text string) {
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), alertTimeout)
	defer cancel()
	if err := r.deliver.Send(actx, engine.ChannelUser, text); err != nil {
		r.logger().WarnContext(ctx, "alert send failed", "daemon", "workout", "error", err)
	}
}

// logger returns the runner's injected logger, or slog.Default() when none was
// set (production).
func (r *Runner) logger() *slog.Logger {
	if r.log != nil {
		return r.log
	}
	return slog.Default()
}

// Options configures a workout daemon run. Store, Notifier, and Metrics are
// required; DBPath and Clock default when zero (the disposable job DB outside
// ~/.lucid, and the real clock). Config selects the slot time + the operator's
// opaque program/prompt files and the afternoon follow-up's keys, Provider
// selects the card's compose backend, and Observations/Injuries are the bounded
// enrichment readers (a nil reader leaves the recommendation on its
// plain-calendar path rather than failing it). Observations is also the
// follow-up's skip-rule read, which a nil reader fails loudly — it never nudges
// without checking. Build overrides the card's provider builder for tests; the
// follow-up never builds a provider.
type Options struct {
	Store        *storage.Adapter
	Config       config.WorkoutConfig
	Provider     config.ProviderConfig
	Metrics      MetricsReader
	Observations ObservationsReader
	Injuries     InjuryReader
	Notifier     Deliverer
	DBPath       string
	Clock        clock.Clock
	Build        composekit.ProviderBuilder
}

// workoutArgs is the empty typed payload for the daily periodic: it carries no
// input — the message is a pure function of the Ledger + program/prompt files at
// fire time. Its JSON form is the empty object the scheduler enqueues.
type workoutArgs struct{}

// dailyWorker fires the workout slot.
type dailyWorker struct {
	r     *Runner
	clock clock.Clock
}

// Kind names the worker dispatched for kindDaily.
func (dailyWorker) Kind() string { return kindDaily }

// Work composes and delivers the workout recommendation for `now`, then reports
// a delivered fallback (log, job-run marker, deduped ping).
func (w dailyWorker) Work(ctx context.Context, job *flywheel.Job[workoutArgs]) (flywheel.Result, error) {
	now := w.clock.Now(ctx)
	out, err := w.r.Fire(ctx, now)
	if err != nil {
		return flywheel.Result{}, err
	}
	return w.r.reportFallback(ctx, loggerOf(job), out, now), nil
}

// Run opens the disposable job DB, migrates it, registers the daily and
// follow-up workers, reconciles the daily periodic from the configured slot time
// and the follow-up periodic from its keys (active when on, the inactive
// sentinel when off), and runs the flywheel node until ctx is canceled
// (SIGINT/SIGTERM upstream). It returns nil
// on a clean drain. It runs beside the Engine and the companion in the same
// process (config-gated), so it is up whenever the scheduler is and the feature
// is enabled.
func Run(ctx context.Context, o Options) error {
	if o.Store == nil {
		return errNoStore
	}
	if o.Notifier == nil {
		return errNoNotifier
	}
	if o.Metrics == nil {
		return errNoMetrics
	}

	clk := flynode.ResolveClock(ctx, o.Clock)

	dbPath, err := DefaultDBPath(o.DBPath)
	if err != nil {
		return err
	}

	daily, followup := runnersFor(o)
	reg := buildRegistry(daily, followup, clk)

	return flynode.Boot(ctx, flynode.BootConfig{
		Pkg:      "workout",
		Queue:    queueName,
		DBPath:   dbPath,
		Clock:    clk,
		Store:    o.Store,
		Registry: reg,
		Reconcile: func(ctx context.Context, db flywheel.Executor) error {
			if err := upsertPeriodic(ctx, db, o.Config.SlotTime); err != nil {
				return err
			}
			return upsertFollowupPeriodic(ctx, db, o.Config)
		},
	})
}

// runnersFor builds the node's two runners from one Options: the daily card's
// [Runner] over the compose dependencies (the only path that may build a
// provider), and the afternoon follow-up's [FollowupRunner], which takes only
// the observation reader, the notifier, the store and the config — never the
// provider config or its builder, so the follow-up cannot reach a model.
func runnersFor(o Options) (*Runner, *FollowupRunner) {
	deps := Deps{
		Workout:      o.Config,
		Provider:     o.Provider,
		Metrics:      o.Metrics,
		Observations: o.Observations,
		Injuries:     o.Injuries,
		Build:        o.Build,
	}
	return NewRunner(deps, o.Notifier, o.Store), NewFollowupRunner(o.Observations, o.Notifier, o.Store, o.Config)
}

// buildRegistry registers the node's two workers: the daily card over its
// runner and the afternoon follow-up over its own. Both are always registered;
// whether the follow-up's periodic is active is the reconcile's concern.
func buildRegistry(r *Runner, f *FollowupRunner, clk clock.Clock) *flywheel.Registry {
	reg := flywheel.NewRegistry()
	flywheel.Register(reg, dailyWorker{r: r, clock: clk})
	flywheel.Register(reg, followupWorker{r: f, clock: clk})
	return reg
}

// upsertPeriodic reconciles the daily periodic from the configured slot time
// (WorkoutConfig.SlotTime, default midday). It is idempotent by slug, safe to
// call on every boot; a malformed slot is rejected here rather than silently
// mis-scheduled.
func upsertPeriodic(ctx context.Context, db flywheel.Executor, slot string) error {
	cron, err := cronFromHM(slotOrDefault(slot))
	if err != nil {
		return err
	}
	if err := flynode.DeclarePeriodic(ctx, db, flynode.Periodic{
		Slug: slugDaily, Kind: kindDaily, Cron: cron, Queue: queueName, Active: true,
	}); err != nil {
		return fmt.Errorf("workout: upsert daily periodic: %w", err)
	}
	return nil
}

// slotOrDefault returns the configured slot time, or the midday default when it
// is empty — the single place the default midday fire time is applied.
func slotOrDefault(slot string) string {
	if strings.TrimSpace(slot) == "" {
		return defaultSlot
	}
	return slot
}

// atClock builds the instant at the "HH:MM" wall-clock mark on now's calendar
// date, in now's location — the reference the missed-fire window compares
// against. A malformed mark is rejected rather than silently mis-scheduled.
func atClock(now time.Time, hm string) (time.Time, error) {
	mark, err := clockmark.Parse(hm)
	if err != nil {
		return time.Time{}, fmt.Errorf("workout: invalid slot time: %w", err)
	}
	return mark.At(now), nil
}

// cronFromHM turns an "HH:MM" slot mark into a daily 5-field cron expression:
// "12:00" -> "0 12 * * *". A malformed mark is rejected rather than silently
// mis-scheduled.
func cronFromHM(hm string) (string, error) {
	mark, err := clockmark.Parse(hm)
	if err != nil {
		return "", fmt.Errorf("workout: invalid slot time: %w", err)
	}
	return mark.Cron(), nil
}

// DefaultDBPath resolves the disposable workout job-DB path: an explicit
// override wins, then the LUCID_WORKOUT_DB env override, then the default
// workout.db under the OS user-config dir (outside the ~/.lucid Ledger, and
// distinct from the Engine's flywheel.db and the companion's companion.db). It is
// exported so a read-only inspector resolves the exact same path the daemon
// writes to.
func DefaultDBPath(dbPath string) (string, error) {
	return flynode.ResolveDBPath(dbPath, envWorkoutDB, "workout.db")
}
