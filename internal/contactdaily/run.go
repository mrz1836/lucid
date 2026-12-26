package contactdaily

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	flywheel "github.com/mrz1836/go-flywheel"
	"github.com/mrz1836/go-foundation/clock"

	"github.com/mrz1836/lucid/internal/clockmark"
	"github.com/mrz1836/lucid/internal/config"
	"github.com/mrz1836/lucid/internal/contact"
	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/flynode"
	"github.com/mrz1836/lucid/internal/storage"
)

// Job runtime identifiers. The daily note runs its own disposable flywheel node
// beside the Engine's and the other nodes', so its queue, kind, and slug are
// distinct: the single daily periodic never collides with theirs (the Monday
// post's included), and a restart reconciles it by slug without duplicating.
const (
	queueName = "lucid-contact-daily"
	kindDaily = "lucid_contact_daily"
	slugDaily = "lucid-contact-daily"

	// envContactDailyDB overrides the job-DB path when no explicit path is
	// passed. Like the other nodes' job DBs it is disposable machinery, not
	// Ledger truth, so it lives outside ~/.lucid by default.
	envContactDailyDB = "LUCID_CONTACT_DAILY_DB"

	// staleAfter is the missed-fire cut-off: a note not delivered within this
	// long after its scheduled mark is skipped, with an alert, rather than
	// posting a morning note at dinner time. It is a worker constant, not a
	// config key, like the Monday post's.
	staleAfter = 6 * time.Hour
)

// SkipNothingDue is the skip reason of a day with nothing to post and the
// all-clear line off: no birthday today and both lists empty. It sits beside
// flynode's [flynode.SkipPastCutoff] and [flynode.SkipAlreadyDelivered].
const SkipNothingDue = "nothing-due"

var (
	errNoStore    = errors.New("contactdaily: store is required")
	errNoNotifier = errors.New("contactdaily: notifier is required")
	errNoDue      = errors.New("contactdaily: due reader is required")
)

// The alerts (docs/mvp/error-states.md §"Scheduled nudges", the binding copy),
// all to the user channel, in plain and calm words. They name what happened and
// point at the dry-run verb; none says how long anyone has gone without
// contact. In the cut-off alert the %s is the occurrence's logical date.
// There is no template alert: the daily note has no template.
const (
	alertCutoff  = "Lucid skipped the daily check-in note for %s — its sending window had already passed. `lucid contact daily` shows today's note any time."
	alertRead    = "Lucid could not read the check-in lists, so the daily check-in note was not sent. `lucid contact daily` shows today's note any time."
	alertSend    = "Lucid could not deliver the daily check-in note — it was not sent. `lucid contact daily` shows today's note any time."
	alertVerify  = "Lucid sent the daily check-in note but could not confirm it is in the channel."
	alertGuard   = "Lucid could not confirm the earlier daily check-in note is still posted — not re-sending to avoid a duplicate; it will try again."
	alertReceipt = "Lucid delivered the daily check-in note but could not record the receipt — a retry may deliver it again; check the channel."
)

// DueReader reads the due view for a moment. *router.Router satisfies it — the
// same seam `lucid contact due` and the Monday post read — so the note and the
// read view share one grouping, one fold, and one off-limits rule.
type DueReader interface {
	ContactDue(now time.Time, wrap bool) (contact.DueView, error)
}

// Deliverer is the notifier surface the note delivers through: the plain-text
// send returns the created id, the read-back verify gives both the "a real
// Discord id reappears in the channel" proof and the idempotency the receipt
// keys on, and the plain Send carries the alert when a fire cannot deliver.
// *notify.Discord satisfies all three.
type Deliverer interface {
	SendReturningID(ctx context.Context, channel, text string) (string, error)
	VerifyPresent(ctx context.Context, channel, messageID string) error
	Send(ctx context.Context, channel, text string) error
}

// Runner renders and delivers one day's note with the Monday post's
// reliability guarantees on a daily rhythm: a bounded missed-fire cut-off,
// idempotency and read-back through a per-day receipt, and an alert on any
// total miss. [Runner.Fire] is the scheduled (and `--deliver`) path;
// [Runner.Preview] runs the same decisions with no side effect — the dry-run
// verb.
type Runner struct {
	due      DueReader
	deliver  Deliverer
	store    *storage.Adapter
	markHM   string // "HH:MM" local daily mark
	allClear bool   // post [contact.DailyAllClear] on an empty day
	// log receives the runner's own lines (the nothing-due note, a failed
	// alert). It is nil in production — [Runner.logger] then uses
	// slog.Default(), which lands in the supervised daemon log — and injected by
	// tests to capture the lines.
	log *slog.Logger
}

// NewRunner wires a Runner over the due reader, the delivery transport, and
// the Ledger store that holds the per-day receipt, on the configured mark and
// all-clear choice. A Runner that only previews may carry a nil Notifier.
func NewRunner(o Options) *Runner {
	return &Runner{
		due:      o.Due,
		deliver:  o.Notifier,
		store:    o.Store,
		markHM:   o.Config.Time,
		allClear: o.Config.AllClear,
	}
}

// Outcome records how one fire resolved. Date is the occurrence's logical date
// (YYYY-MM-DD). A fire is exactly one of: a send — Text set, and on
// [Runner.Fire] Delivered with a MessageID and the Channel — or Skipped
// (SkipReason [SkipNothingDue] for an empty day with the all-clear line off,
// [flynode.SkipPastCutoff] for a stale occurrence, and on [Runner.Fire] only
// [flynode.SkipAlreadyDelivered] for the idempotent path).
type Outcome struct {
	Date       string
	Delivered  bool
	MessageID  string
	Channel    string
	Text       string
	Skipped    bool
	SkipReason string
}

// Preview runs the note's decisions at now with zero side effect: the
// occurrence, the due view, the render and the cut-off. It never sends, never
// writes a receipt, never reads the channel (so it can never report
// already-delivered) and never alerts. A due view that cannot be read is
// returned as an error. The decisions run in [Runner.Fire]'s order, so an empty
// day reports nothing-due even past the cut-off, exactly as a fire would.
func (r *Runner) Preview(_ context.Context, now time.Time) (Outcome, error) {
	markAt, date, err := r.occurrence(now)
	if err != nil {
		return Outcome{}, err
	}
	view, err := r.due.ContactDue(now, false)
	if err != nil {
		return Outcome{}, fmt.Errorf("contactdaily: read due view: %w", err)
	}
	text, ok := contact.RenderDailyNote(view, r.allClear)
	if !ok {
		return Outcome{Date: date, Skipped: true, SkipReason: SkipNothingDue}, nil
	}
	if !now.Before(markAt.Add(staleAfter)) {
		return Outcome{Date: date, Skipped: true, SkipReason: flynode.SkipPastCutoff}, nil
	}
	return Outcome{Date: date, Text: text}, nil
}

// Fire renders and delivers the note for the occurrence at now. It reads the
// due view first and renders the fixed template; an empty day with the
// all-clear line off returns a [SkipNothingDue] skip before the send path — no
// send, no alert. Otherwise it runs [flynode.Fire] to the user channel: refuse a
// stale send past the cut-off (alert instead), skip an occurrence whose receipt
// still reads back, send, read back, and persist the receipt dated on the
// occurrence's logical date. A due view that cannot be read alerts and returns
// the error — never a silent miss. No late note: the note sends as written or
// not at all.
func (r *Runner) Fire(ctx context.Context, now time.Time) (Outcome, error) {
	markAt, date, err := r.occurrence(now)
	if err != nil {
		return Outcome{}, err
	}

	view, err := r.due.ContactDue(now, false)
	if err != nil {
		r.alert(ctx, alertRead)
		return Outcome{}, fmt.Errorf("contactdaily: read due view: %w", err)
	}
	text, ok := contact.RenderDailyNote(view, r.allClear)
	if !ok {
		return Outcome{Date: date, Skipped: true, SkipReason: SkipNothingDue}, nil
	}

	fired, err := flynode.Fire(ctx, now, flynode.Delivery[string]{
		Channel:  engine.ChannelUser,
		CutoffAt: markAt.Add(staleAfter),
		Guard: func(_ context.Context, _ time.Time) (flynode.Receipt, error) {
			rec, found, rerr := r.store.ReadContactDailyReceipt()
			if rerr != nil {
				return flynode.Receipt{}, fmt.Errorf("contactdaily: read receipt: %w", rerr)
			}
			if found && rec.Date == date && rec.MessageID != "" {
				return flynode.Receipt{MessageID: rec.MessageID, Channel: engine.ChannelUser, Found: true}, nil
			}
			return flynode.Receipt{}, nil
		},
		Compose: func(context.Context, time.Time) (string, error) {
			return text, nil
		},
		Send: func(sctx context.Context, channel, note string) (string, error) {
			id, serr := r.deliver.SendReturningID(sctx, channel, note)
			if serr != nil {
				return "", fmt.Errorf("contactdaily: deliver: %w", serr)
			}
			return id, nil
		},
		Verify: func(vctx context.Context, channel, id string) error {
			if verr := r.deliver.VerifyPresent(vctx, channel, id); verr != nil {
				return fmt.Errorf("contactdaily: verify delivery: %w", verr)
			}
			return nil
		},
		WriteReceipt: func(wnow time.Time, channel, id string) error {
			if werr := r.store.WriteContactDailyReceipt(storage.ContactDailyReceipt{
				Date:        date,
				MessageID:   id,
				ChannelID:   channel,
				Verified:    true,
				DeliveredAt: wnow.Format(time.RFC3339),
			}); werr != nil {
				return fmt.Errorf("contactdaily: write receipt: %w", werr)
			}
			return nil
		},
		Alert:        func(msg string) { r.alert(ctx, msg) },
		CutoffAlert:  fmt.Sprintf(alertCutoff, date),
		ComposeAlert: alertRead,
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

// occurrence resolves the fire's occurrence: the most recent configured daily
// mark at or before now ([clockmark.MostRecent]) and that mark's logical date
// (the 04:00 rollover), as YYYY-MM-DD. The cut-off and the receipt both key off
// it, so a catch-up after the mark still belongs to the morning it was
// scheduled for. A malformed mark is rejected rather than silently
// mis-scheduled.
func (r *Runner) occurrence(now time.Time) (markAt time.Time, date string, err error) {
	mark, err := clockmark.Parse(r.markHM)
	if err != nil {
		return time.Time{}, "", fmt.Errorf("contactdaily: %w", err)
	}
	markAt = clockmark.MostRecent(now, mark, nil)
	return markAt, contact.LogicalDay(markAt), nil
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
		r.logger().WarnContext(ctx, "alert send failed", "daemon", "contact-daily", "error", err)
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

// Options configures a daily-note daemon run. Store, Notifier, and Due are
// required; DBPath and Clock default when zero (the disposable job DB outside
// ~/.lucid, and the real clock). Config carries the daily mark and the
// all-clear choice.
type Options struct {
	Store    *storage.Adapter
	Config   config.ContactDailyConfig
	Due      DueReader
	Notifier Deliverer
	DBPath   string
	Clock    clock.Clock
}

// SkipMarker is the job-run output of a day with nothing to post, so the job
// store records why no message went out: {skipped: true, skip_reason:
// "nothing-due", date}.
type SkipMarker struct {
	Skipped    bool   `json:"skipped"`
	SkipReason string `json:"skip_reason"`
	Date       string `json:"date"`
}

// dailyArgs is the empty typed payload for the periodic: the note is a pure
// function of the Ledger at fire time. Its JSON form is the empty object the
// scheduler enqueues.
type dailyArgs struct{}

// dailyWorker fires the daily note.
type dailyWorker struct {
	r     *Runner
	clock clock.Clock
}

// Kind names the worker dispatched for kindDaily.
func (dailyWorker) Kind() string { return kindDaily }

// Work fires the note for now. A day with nothing to post logs one info line
// and returns the [SkipMarker] as the job run's output; every other outcome
// returns the empty result, and an error fails the job into the supervised log.
func (w dailyWorker) Work(ctx context.Context, job *flywheel.Job[dailyArgs]) (flywheel.Result, error) {
	out, err := w.r.Fire(ctx, w.clock.Now(ctx))
	if err != nil {
		return flywheel.Result{}, err
	}
	if out.SkipReason != SkipNothingDue {
		return flywheel.Result{}, nil
	}
	logger := w.r.logger()
	if job != nil && job.Logger != nil {
		logger = job.Logger
	}
	logger.InfoContext(ctx, "contact daily: nothing due — no post", "date", out.Date)
	return flywheel.Result{Output: SkipMarker{Skipped: true, SkipReason: SkipNothingDue, Date: out.Date}}, nil
}

// Run opens the disposable job DB, migrates it, registers the daily worker,
// reconciles the single daily periodic from the config Time, and runs the
// flywheel node until ctx is canceled. It returns nil on a clean drain. It runs
// beside the Engine and the other nodes in the same process, config-gated, so
// it is up whenever the scheduler is and contact_daily is enabled.
func Run(ctx context.Context, o Options) error {
	if o.Store == nil {
		return errNoStore
	}
	if o.Notifier == nil {
		return errNoNotifier
	}
	if o.Due == nil {
		return errNoDue
	}

	clk := flynode.ResolveClock(ctx, o.Clock)

	dbPath, err := DefaultDBPath(o.DBPath)
	if err != nil {
		return err
	}

	runner := NewRunner(o)
	reg := buildRegistry(runner, clk)

	return flynode.Boot(ctx, flynode.BootConfig{
		Pkg:      "contactdaily",
		Queue:    queueName,
		DBPath:   dbPath,
		Clock:    clk,
		Store:    o.Store,
		Registry: reg,
		Reconcile: func(ctx context.Context, db flywheel.Executor) error {
			return upsertDailyPeriodic(ctx, db, o.Config)
		},
	})
}

// buildRegistry registers the single daily worker over one runner.
func buildRegistry(r *Runner, clk clock.Clock) *flywheel.Registry {
	reg := flywheel.NewRegistry()
	flywheel.Register(reg, dailyWorker{r: r, clock: clk})
	return reg
}

// upsertDailyPeriodic reconciles the one daily periodic from the config Time —
// 07:30 by default. It is idempotent by slug, safe to call on every boot, and
// goes through [flynode.DeclarePeriodic] for the bounded catch-up: a fresh
// periodic is seeded at its next mark and never fires on the spot.
func upsertDailyPeriodic(ctx context.Context, db flywheel.Executor, cfg config.ContactDailyConfig) error {
	cron, err := dailyCron(cfg.Time)
	if err != nil {
		return err
	}
	if err := flynode.DeclarePeriodic(ctx, db, flynode.Periodic{
		Slug: slugDaily, Kind: kindDaily, Cron: cron, Queue: queueName, Active: true,
	}); err != nil {
		return fmt.Errorf("contactdaily: upsert daily periodic: %w", err)
	}
	return nil
}

// dailyCron turns an "HH:MM" mark into a daily 5-field cron expression:
// "07:30" -> "30 7 * * *". A malformed mark is rejected rather than silently
// mis-scheduled.
func dailyCron(hm string) (string, error) {
	mark, err := clockmark.Parse(hm)
	if err != nil {
		return "", fmt.Errorf("contactdaily: %w", err)
	}
	return mark.Cron(), nil
}

// DefaultDBPath resolves the disposable daily-note job-DB path: an explicit
// override wins, then the LUCID_CONTACT_DAILY_DB env override, then the default
// contact-daily.db under the OS user-config dir (outside the ~/.lucid Ledger,
// and distinct from every other node's job DB, the Monday post's included). It
// is exported so a read-only inspector resolves the exact same path the daemon
// writes to.
func DefaultDBPath(dbPath string) (string, error) {
	return flynode.ResolveDBPath(dbPath, envContactDailyDB, "contact-daily.db")
}
