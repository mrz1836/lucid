package weighin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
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

// Job runtime identifiers. The weigh-in runs its own disposable flywheel node
// beside the Engine's and the other nodes', so its queue, kind, and slug are
// distinct: the single weekly periodic never collides with theirs, and a restart
// reconciles it by slug without duplicating.
const (
	queueName   = "lucid-weigh-in"
	kindWeighIn = "lucid_weigh_in"
	slugWeighIn = "lucid-weigh-in"

	// envWeighInDB overrides the job-DB path when no explicit path is passed.
	// Like the other nodes' job DBs it is disposable machinery, not Ledger
	// truth, so it lives outside ~/.lucid by default.
	envWeighInDB = "LUCID_WEIGH_IN_DB"

	// receiptWindow keys the weigh-in's delivery receipt in the shared companion
	// receipt tree (engine/companion/receipt_weigh_in.json), dated on the
	// occurrence's logical date: one verified message per weigh-in.
	receiptWindow = "weigh_in"

	// staleAfter is the missed-fire cut-off: a weigh-in not delivered within
	// this long after its mark is skipped, with an alert, rather than posting a
	// before-breakfast prompt in the evening. It is a worker constant, not a
	// config key, like the other nudges'.
	staleAfter = 6 * time.Hour

	// templateKey names the config key in every template error, so the
	// operator knows which file to fix.
	templateKey = "weigh_in.template"
)

var (
	errNoStore        = errors.New("weighin: store is required")
	errNoNotifier     = errors.New("weighin: notifier is required")
	errNoMeasurements = errors.New("weighin: measurement reader is required")
)

// The alerts (docs/mvp/error-states.md §"Scheduled nudges", the binding copy),
// all to the user channel, in plain and calm words. They name what happened and
// point at the dry-run verb; none says how long anything has gone undone. In
// the cut-off alert the %s is the occurrence's logical date.
const (
	alertCutoff   = "Lucid skipped the weekly weigh-in for %s — its sending window had already passed. `lucid weigh-in fire` shows what it would say."
	alertTemplate = "Lucid could not use the weigh-in template (weigh_in.template), so the weekly weigh-in was not sent. `lucid validate` names the problem; `lucid weigh-in fire` shows what it would say."
	alertRead     = "Lucid could not read the weight readings, so the weekly weigh-in was not sent. `lucid weigh-in fire` shows what it would say."
	alertSend     = "Lucid could not deliver the weekly weigh-in — it was not sent. `lucid weigh-in fire` shows what it would say."
	alertVerify   = "Lucid sent the weekly weigh-in but could not confirm it is in the channel."
	alertGuard    = "Lucid could not confirm the earlier weekly weigh-in is still posted — not re-sending to avoid a duplicate; it will try again."
	alertReceipt  = "Lucid delivered the weekly weigh-in but could not record the receipt — a retry may deliver it again; check the channel."
)

// errReadMeasurements marks a compose failure that came from the measurement
// read rather than the template, so the fire raises the read alert (Nd-7)
// instead of the template alert (Nd-4, Nd-5).
var errReadMeasurements = errors.New("weighin: read measurements")

// MeasurementReader reads the Ledger's observations of one kind across every
// day. *storage.Adapter satisfies it. The weigh-in reads
// [observations.KindMeasurement], which carries both the readings and the
// voids that retract them, so the fold sees both.
type MeasurementReader interface {
	ReadObservationsKind(kind observations.Kind) ([]observations.Event, error)
}

// Deliverer is the notifier surface the weigh-in delivers through: the
// plain-text send returns the created id, the read-back verify gives both the
// "a real Discord id reappears in the channel" proof and the idempotency the
// receipt keys on, and the plain Send carries the alert when a fire cannot
// deliver. *notify.Discord satisfies all three.
type Deliverer interface {
	SendReturningID(ctx context.Context, channel, text string) (string, error)
	VerifyPresent(ctx context.Context, channel, messageID string) error
	Send(ctx context.Context, channel, text string) error
}

// Runner renders and delivers one weigh-in with the other nudges' reliability
// guarantees on a weekly rhythm: a bounded missed-fire cut-off, idempotency and
// read-back through a per-occurrence receipt, and an alert on any total miss.
// [Runner.Fire] is the scheduled (and `--deliver`) path; [Runner.Preview] runs
// the same decisions with no side effect — the dry-run verb.
type Runner struct {
	measurements MeasurementReader
	deliver      Deliverer
	store        *storage.Adapter
	cfg          config.WeighInConfig
	// log receives the runner's own lines (a failed alert). It is nil in
	// production — [Runner.logger] then uses slog.Default(), which lands in the
	// supervised daemon log — and injected by tests to capture the lines.
	log *slog.Logger
}

// NewRunner wires a Runner over the measurement reader, the delivery transport,
// and the Ledger store that holds the receipt, on the configured weekday, time
// and template. A Runner that only previews may carry a nil Notifier.
func NewRunner(o Options) *Runner {
	return &Runner{
		measurements: o.Measurements,
		deliver:      o.Notifier,
		store:        o.Store,
		cfg:          o.Config,
	}
}

// Outcome records how one fire resolved. Date is the occurrence's logical date
// (YYYY-MM-DD). A fire is exactly one of: a send — Text set, and on
// [Runner.Fire] Delivered with a MessageID and the Channel — or Skipped
// (SkipReason [flynode.SkipPastCutoff] for a stale occurrence, and on
// [Runner.Fire] only [flynode.SkipAlreadyDelivered] for the idempotent path). A
// weigh-in with no reading still sends.
type Outcome struct {
	Date       string
	Delivered  bool
	MessageID  string
	Channel    string
	Text       string
	Skipped    bool
	SkipReason string
}

// Preview runs the weigh-in's decisions at now with zero side effect: the
// occurrence, the cut-off, the last reading and the template render. It never
// sends, never writes a receipt, never reads the channel (so it can never
// report already-delivered) and never alerts. A failed measurement read or an
// unusable template is returned as an error.
func (r *Runner) Preview(_ context.Context, now time.Time) (Outcome, error) {
	markAt, day, err := r.occurrence(now)
	if err != nil {
		return Outcome{}, err
	}
	out := Outcome{Date: engine.DateString(day)}
	if !now.Before(markAt.Add(staleAfter)) {
		out.Skipped, out.SkipReason = true, flynode.SkipPastCutoff
		return out, nil
	}
	text, err := r.compose(day)
	if err != nil {
		return Outcome{}, err
	}
	out.Text = text
	return out, nil
}

// Fire renders and delivers the weigh-in for the occurrence at now through
// [flynode.Fire] to the user channel: refuse a stale send past the cut-off
// (alert instead), skip an occurrence whose receipt still reads back, read the
// measurements and render the template (a failed read raises the read alert, an
// unusable template the template alert — neither sends), send, read back, and
// persist the receipt dated on the occurrence's logical date. No late note: the
// weigh-in sends as written or not at all.
func (r *Runner) Fire(ctx context.Context, now time.Time) (Outcome, error) {
	markAt, day, err := r.occurrence(now)
	if err != nil {
		return Outcome{}, err
	}
	date := engine.DateString(day)

	// flynode.Fire raises one fixed ComposeAlert for any compose failure; the
	// weigh-in's compose has two causes with their own copy, so the alert hook
	// swaps in the read alert when the measurement read is what failed.
	var readFailed bool
	fired, err := flynode.Fire(ctx, now, flynode.Delivery[string]{
		Channel:  engine.ChannelUser,
		CutoffAt: markAt.Add(staleAfter),
		Guard: func(_ context.Context, _ time.Time) (flynode.Receipt, error) {
			rec, ok, rerr := r.store.ReadCompanionReceipt(receiptWindow)
			if rerr != nil {
				return flynode.Receipt{}, fmt.Errorf("weighin: read receipt: %w", rerr)
			}
			if ok && rec.Date == date && rec.MessageID != "" {
				return flynode.Receipt{MessageID: rec.MessageID, Channel: engine.ChannelUser, Found: true}, nil
			}
			return flynode.Receipt{}, nil
		},
		Compose: func(context.Context, time.Time) (string, error) {
			text, cerr := r.compose(day)
			readFailed = errors.Is(cerr, errReadMeasurements)
			return text, cerr
		},
		Send: func(sctx context.Context, channel, text string) (string, error) {
			id, serr := r.deliver.SendReturningID(sctx, channel, text)
			if serr != nil {
				return "", fmt.Errorf("weighin: deliver: %w", serr)
			}
			return id, nil
		},
		Verify: func(vctx context.Context, channel, id string) error {
			if verr := r.deliver.VerifyPresent(vctx, channel, id); verr != nil {
				return fmt.Errorf("weighin: verify delivery: %w", verr)
			}
			return nil
		},
		WriteReceipt: func(wnow time.Time, channel, id string) error {
			if werr := r.store.WriteCompanionReceipt(storage.CompanionReceipt{
				Date:        date,
				Window:      receiptWindow,
				MessageID:   id,
				ChannelID:   channel,
				Verified:    true,
				DeliveredAt: wnow.Format(time.RFC3339),
			}); werr != nil {
				return fmt.Errorf("weighin: write receipt: %w", werr)
			}
			return nil
		},
		Alert: func(text string) {
			if text == alertTemplate && readFailed {
				text = alertRead
			}
			r.alert(ctx, text)
		},
		CutoffAlert:  fmt.Sprintf(alertCutoff, date),
		ComposeAlert: alertTemplate,
		SendAlert:    alertSend,
		VerifyAlert:  alertVerify,
		GuardAlert:   alertGuard,
		ReceiptAlert: alertReceipt,
	})
	if err != nil {
		return Outcome{}, err
	}

	out := Outcome{
		Date:       date,
		Delivered:  fired.Delivered,
		MessageID:  fired.MessageID,
		Channel:    fired.Channel,
		Skipped:    fired.Skipped,
		SkipReason: fired.SkipReason,
	}
	if fired.Delivered {
		out.Text = fired.Payload
	}
	return out, nil
}

// occurrence resolves the fire's occurrence: the most recent configured weekday
// and time at or before now ([clockmark.MostRecent]) and that mark's logical
// date (the 04:00 rollover). The cut-off, the receipt and the reading's "on or
// before" bound all key off it, so a catch-up on another day of the week
// resolves to the last weigh-in's mark — already past its window — and never
// posts on the wrong day. A malformed time is rejected rather than silently
// mis-scheduled.
func (r *Runner) occurrence(now time.Time) (markAt, logicalDate time.Time, err error) {
	mark, err := clockmark.Parse(r.cfg.Time)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("weighin: invalid weigh_in.time: %w", err)
	}
	if r.cfg.Weekday < 0 || r.cfg.Weekday > 6 {
		return time.Time{}, time.Time{}, fmt.Errorf("weighin: invalid weigh_in.weekday %d: want 0..6", r.cfg.Weekday)
	}
	markAt = clockmark.MostRecent(now, mark, []int{r.cfg.Weekday})
	return markAt, observations.LogicalBaseDate(markAt, observations.DefaultRolloverMin), nil
}

// compose renders the weigh-in text for the occurrence's logical date: it reads
// the measurements, takes the last weight reading on or before that date, loads
// the configured template (or the generic built-in when the path is empty),
// fresh on every fire, and renders its variant for the date with the reading's
// values — empty with no reading, which drops the line holding them. A failed
// read returns an error wrapping [errReadMeasurements]; a template that cannot
// be read or is refused returns an error naming the key, the path and the rule —
// for the supervised daemon log; the alert never quotes the file.
func (r *Runner) compose(day time.Time) (string, error) {
	if r.measurements == nil {
		return "", fmt.Errorf("%w: %w", errReadMeasurements, errNoMeasurements)
	}
	events, err := r.measurements.ReadObservationsKind(observations.KindMeasurement)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errReadMeasurements, err)
	}
	reading, _ := LastWeight(events, day)

	path := r.cfg.Template
	tpl, err := nudge.Load(nudge.KindWeighIn, path)
	if err != nil {
		return "", fmt.Errorf("weighin: %s %s: %w", templateKey, templateLabel(path), err)
	}
	text, err := nudge.Render(tpl.Pick(day), reading.values())
	if err != nil {
		return "", fmt.Errorf("weighin: %s %s: %w", templateKey, templateLabel(path), err)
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

// alertTimeout bounds a detached best-effort alert: above the notifier's own
// ~20s HTTP budget, while still bounding how long a wedged channel can delay a
// shutdown.
const alertTimeout = 30 * time.Second

// alert posts a best-effort ping to the user channel — never any other. A stop
// signal mid-send cancels the Fire ctx, so the alert runs on a context detached
// from that cancellation with its own deadline. A failed alert is logged at
// warn and never masks the error the caller returns.
func (r *Runner) alert(ctx context.Context, text string) {
	if r.deliver == nil {
		return
	}
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), alertTimeout)
	defer cancel()
	if err := r.deliver.Send(actx, engine.ChannelUser, text); err != nil {
		r.logger().WarnContext(ctx, "alert send failed", "daemon", "weigh-in", "error", err)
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

// Options configures a weigh-in daemon run. Store, Notifier, and Measurements
// are required; DBPath and Clock default when zero (the disposable job DB
// outside ~/.lucid, and the real clock). Config carries the weekly mark and the
// template path.
type Options struct {
	Store        *storage.Adapter
	Config       config.WeighInConfig
	Measurements MeasurementReader
	Notifier     Deliverer
	DBPath       string
	Clock        clock.Clock
}

// weighInArgs is the empty typed payload for the periodic: the weigh-in is a
// pure function of the Ledger at fire time. Its JSON form is the empty object
// the scheduler enqueues.
type weighInArgs struct{}

// weighInWorker fires the weigh-in.
type weighInWorker struct {
	r     *Runner
	clock clock.Clock
}

// Kind names the worker dispatched for kindWeighIn.
func (weighInWorker) Kind() string { return kindWeighIn }

// Work fires the weigh-in for now. Every outcome returns the empty result; an
// error fails the job into the supervised log.
func (w weighInWorker) Work(ctx context.Context, _ *flywheel.Job[weighInArgs]) (flywheel.Result, error) {
	if _, err := w.r.Fire(ctx, w.clock.Now(ctx)); err != nil {
		return flywheel.Result{}, err
	}
	return flywheel.Result{}, nil
}

// Run opens the disposable job DB, migrates it, registers the weigh-in worker,
// reconciles the single weekly periodic from the config weekday and time, and
// runs the flywheel node until ctx is canceled. It returns nil on a clean
// drain. It runs beside the Engine and the other nodes in the same process,
// config-gated, so it is up whenever the scheduler is and weigh_in is enabled.
func Run(ctx context.Context, o Options) error {
	if o.Store == nil {
		return errNoStore
	}
	if o.Notifier == nil {
		return errNoNotifier
	}
	if o.Measurements == nil {
		return errNoMeasurements
	}

	clk := flynode.ResolveClock(ctx, o.Clock)

	dbPath, err := DefaultDBPath(o.DBPath)
	if err != nil {
		return err
	}

	runner := NewRunner(o)
	reg := buildRegistry(runner, clk)

	return flynode.Boot(ctx, flynode.BootConfig{
		Pkg:      "weighin",
		Queue:    queueName,
		DBPath:   dbPath,
		Clock:    clk,
		Store:    o.Store,
		Registry: reg,
		Reconcile: func(ctx context.Context, db flywheel.Executor) error {
			return upsertWeeklyPeriodic(ctx, db, o.Config)
		},
	})
}

// buildRegistry registers the single weigh-in worker over one runner.
func buildRegistry(r *Runner, clk clock.Clock) *flywheel.Registry {
	reg := flywheel.NewRegistry()
	flywheel.Register(reg, weighInWorker{r: r, clock: clk})
	return reg
}

// upsertWeeklyPeriodic reconciles the one weekly periodic from the config
// weekday and time — Saturday 09:00 by default. It is idempotent by slug, safe
// to call on every boot, and goes through [flynode.DeclarePeriodic] for the
// bounded catch-up: a fresh periodic is seeded at its next mark and never fires
// on the spot.
func upsertWeeklyPeriodic(ctx context.Context, db flywheel.Executor, cfg config.WeighInConfig) error {
	cron, err := weeklyCron(cfg)
	if err != nil {
		return err
	}
	if err := flynode.DeclarePeriodic(ctx, db, flynode.Periodic{
		Slug: slugWeighIn, Kind: kindWeighIn, Cron: cron, Queue: queueName, Active: true,
	}); err != nil {
		return fmt.Errorf("weighin: upsert weekly periodic: %w", err)
	}
	return nil
}

// weeklyCron turns the weekday and "HH:MM" time into a weekly 5-field cron
// expression: Saturday "09:00" -> "0 9 * * 6". A malformed time or an
// out-of-range weekday is rejected rather than silently mis-scheduled.
func weeklyCron(cfg config.WeighInConfig) (string, error) {
	mark, err := clockmark.Parse(cfg.Time)
	if err != nil {
		return "", fmt.Errorf("weighin: invalid weigh_in.time: %w", err)
	}
	if cfg.Weekday < 0 || cfg.Weekday > 6 {
		return "", fmt.Errorf("weighin: invalid weigh_in.weekday %d: want 0..6", cfg.Weekday)
	}
	return fmt.Sprintf("%d %d * * %d", mark.Minute(), mark.Hour(), cfg.Weekday), nil
}

// DefaultDBPath resolves the disposable weigh-in job-DB path: an explicit
// override wins, then the LUCID_WEIGH_IN_DB env override, then the default
// weigh-in.db under the OS user-config dir (outside the ~/.lucid Ledger, and
// distinct from every other node's job DB). It is exported so a read-only
// inspector resolves the exact same path the daemon writes to.
func DefaultDBPath(dbPath string) (string, error) {
	return flynode.ResolveDBPath(dbPath, envWeighInDB, "weigh-in.db")
}
