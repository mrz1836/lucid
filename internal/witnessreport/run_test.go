package witnessreport

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	flywheel "github.com/mrz1836/go-flywheel"
	"github.com/mrz1836/go-foundation/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/config"
	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/flynode"
	"github.com/mrz1836/lucid/internal/lucidtest"
	"github.com/mrz1836/lucid/internal/notify"
	"github.com/mrz1836/lucid/internal/storage"
)

// --- test doubles -----------------------------------------------------------

// runFakeComposer is a scripted ReportComposer: it returns a fixed Report (or an
// error) so the node's missed-fire, idempotency, and alert logic is exercised
// without a live provider. It counts calls so a test can assert an idempotent or
// past-cut-off path never composed.
type runFakeComposer struct {
	report Report
	err    error
	calls  int
}

func (f *runFakeComposer) Compose(_ context.Context, _ time.Time) (Report, error) {
	f.calls++
	if f.err != nil {
		return Report{}, f.err
	}
	return f.report, nil
}

// The witness-report daemon delivers an embed, so its tests drive the shared
// embed-capable lucidtest.FakeDeliverer (its Deliverer interface —
// SendEmbedReturningID / VerifyPresent / Send — is satisfied structurally): the
// capture slices (Embeds / Alerts / Verifies) and the failure steering (SendErr
// / VerifyErr / VerifyErrFor) that used to be re-implemented here now live once
// in internal/lucidtest.

// --- fixtures ---------------------------------------------------------------

// runStore builds a scaffolded Ledger with the engine tree so the weekly
// receipt reads/writes land under engine/witness/.
func runStore(t *testing.T) *storage.Adapter {
	t.Helper()
	_, store := lucidtest.Ledger(t, lucidtest.NestedHome(), lucidtest.WithEngine())
	return store
}

// newRunner wires a Runner over a scripted composer + deliverer and a real
// scaffolded store in preview mode on the default Monday-09:00 mark, and returns
// the store so a test can read back the receipt.
func newRunner(t *testing.T, comp ReportComposer, del Deliverer) (*Runner, *storage.Adapter) {
	t.Helper()
	store := runStore(t)
	return &Runner{
		compose: comp, deliver: del, store: store,
		mode: config.WitnessReportModePreview, weekday: 1, markHM: "09:00",
	}, store
}

// sampleReport is a minimal non-fallback Report the fakes deliver.
func sampleReport() Report { return Report{ISOWeek: "2026-W29", Streak: 5} }

// ctxAt returns a context carrying a fixed clock at t.
func ctxAt(t time.Time) context.Context {
	return clock.WithClock(context.Background(), clock.NewFixedClock(t))
}

// newJobDB opens and migrates a throwaway weekly-report job DB.
func newJobDB(t *testing.T) flywheel.Executor {
	t.Helper()
	db, _ := lucidtest.JobDB(t, flynode.JobDBDSN(filepath.Join(t.TempDir(), "witness-report.db")))
	require.NoError(t, flywheel.Migrate(t.Context(), db))
	return db
}

// --- Fire: on-time delivery + receipt (AC-1) --------------------------------

// TestFire_OnTime_DeliversAndWritesReceipt: a fire at the Monday mark delivers
// the composed embed to the preview (user) channel, reads it back, and persists a
// verified receipt keyed on the ISO week.
func TestFire_OnTime_DeliversAndWritesReceipt(t *testing.T) {
	comp := &runFakeComposer{report: sampleReport()}
	del := &lucidtest.FakeDeliverer{}
	r, store := newRunner(t, comp, del)

	out, err := r.Fire(context.Background(), reportNow())
	require.NoError(t, err)

	assert.True(t, out.Delivered)
	assert.Equal(t, "2026-W29", out.Week)
	require.Len(t, del.Embeds, 1)
	assert.Equal(t, engine.ChannelUser, del.Embeds[0].Channel, "preview mode posts to the user channel")
	assert.Empty(t, del.Alerts, "a clean delivery raises no alert")
	assert.Equal(t, []string{out.MessageID}, del.Verifies, "the delivered id is read back")

	rec, ok, rerr := store.ReadWitnessReportReceipt()
	require.NoError(t, rerr)
	require.True(t, ok)
	assert.Equal(t, "2026-W29", rec.Week)
	assert.Equal(t, out.MessageID, rec.MessageID)
	assert.Equal(t, engine.ChannelUser, rec.ChannelID)
	assert.True(t, rec.Verified)
}

// TestFire_AutoModePostsToWitness: in auto mode the report posts to the
// friend-facing witness channel — flipping preview → auto is a mode change only.
func TestFire_AutoModePostsToWitness(t *testing.T) {
	comp := &runFakeComposer{report: sampleReport()}
	del := &lucidtest.FakeDeliverer{}
	r, _ := newRunner(t, comp, del)
	r.mode = config.WitnessReportModeAuto

	out, err := r.Fire(context.Background(), reportNow())
	require.NoError(t, err)
	assert.True(t, out.Delivered)
	require.Len(t, del.Embeds, 1)
	assert.Equal(t, engine.ChannelWitness, del.Embeds[0].Channel)
	assert.Equal(t, engine.ChannelWitness, out.Channel)
}

// --- Fire: idempotency (AC-1) -----------------------------------------------

// TestFire_RetrySameWeek_IsIdempotentSkip: a second fire in the same ISO week
// with a receipt whose message still reads back is an idempotent skip — no second
// send, no re-compose.
func TestFire_RetrySameWeek_IsIdempotentSkip(t *testing.T) {
	comp := &runFakeComposer{report: sampleReport()}
	del := &lucidtest.FakeDeliverer{}
	r, _ := newRunner(t, comp, del)

	_, err := r.Fire(context.Background(), reportNow())
	require.NoError(t, err)

	out2, err := r.Fire(context.Background(), reportNow().Add(2*time.Hour))
	require.NoError(t, err)
	assert.True(t, out2.Skipped)
	assert.Equal(t, flynode.SkipAlreadyDelivered, out2.SkipReason)
	assert.Len(t, del.Embeds, 1, "the retry re-uses the receipt; no second send")
	assert.Equal(t, 1, comp.calls, "the retry does not re-compose")
}

// TestFire_ReceiptMessageGone_ReDelivers: a receipt whose message no longer reads
// back (deleted, or never really landed) falls through to a fresh delivery so the
// week is never left silently empty.
func TestFire_ReceiptMessageGone_ReDelivers(t *testing.T) {
	comp := &runFakeComposer{report: sampleReport()}
	del := &lucidtest.FakeDeliverer{VerifyErrFor: map[string]error{}}
	r, _ := newRunner(t, comp, del)

	out1, err := r.Fire(context.Background(), reportNow())
	require.NoError(t, err)

	// The first message is provably gone (a clean 404 → ErrMessageAbsent): the
	// idempotency read-back on the next fire proves absence, so the week
	// re-delivers rather than skipping into silence.
	del.VerifyErrFor[out1.MessageID] = fmt.Errorf("404 unknown message: %w", flynode.ErrMessageAbsent)
	out2, err := r.Fire(context.Background(), reportNow().Add(3*time.Hour))
	require.NoError(t, err)

	assert.True(t, out2.Delivered)
	assert.NotEqual(t, out1.MessageID, out2.MessageID)
	assert.Len(t, del.Embeds, 2, "a receipt whose message is gone re-delivers")
}

// --- Fire: missed-fire cut-off (AC-1) ---------------------------------------

// TestFire_PastCutoff_SkipsAndAlerts: past the missed-fire cut-off (the Monday
// mark + 48h ⇒ Wednesday morning) the fire refuses to post a stale report — it
// skips, alerts the user, never composes, and writes no receipt.
func TestFire_PastCutoff_SkipsAndAlerts(t *testing.T) {
	comp := &runFakeComposer{report: sampleReport()}
	del := &lucidtest.FakeDeliverer{}
	r, store := newRunner(t, comp, del)

	// Monday 09:00 + 49h = Wednesday 10:00, past the 48h cut-off.
	out, err := r.Fire(context.Background(), reportNow().Add(49*time.Hour))
	require.NoError(t, err)
	assert.True(t, out.Skipped)
	assert.Equal(t, flynode.SkipPastCutoff, out.SkipReason)
	assert.Empty(t, del.Embeds, "no stale report is posted past the cut-off")
	require.Len(t, del.Alerts, 1, "past the cut-off the user is alerted instead of left silent")
	assert.Equal(t, engine.ChannelUser, del.Alerts[0].Channel)
	assert.Contains(t, del.Alerts[0].Text, "cut-off")
	assert.Equal(t, 0, comp.calls, "past the cut-off there is no compose")

	_, ok, _ := store.ReadWitnessReportReceipt()
	assert.False(t, ok, "a skipped week writes no receipt")
}

// TestFire_WithinCutoff_StillDelivers: a Tuesday fire (mark + ~24h, still inside
// the 48h window) is a healthy backfill after an overnight outage — it delivers.
func TestFire_WithinCutoff_StillDelivers(t *testing.T) {
	comp := &runFakeComposer{report: sampleReport()}
	del := &lucidtest.FakeDeliverer{}
	r, _ := newRunner(t, comp, del)

	out, err := r.Fire(context.Background(), reportNow().Add(24*time.Hour))
	require.NoError(t, err)
	assert.True(t, out.Delivered)
	require.Len(t, del.Embeds, 1)
}

// --- Fire: never silent -----------------------------------------------------

// TestFire_DeliveryError_AlertsAndErrors: a total send failure fires a loud alert
// and returns a loud error — and writes no receipt, so a retry re-sends.
func TestFire_DeliveryError_AlertsAndErrors(t *testing.T) {
	comp := &runFakeComposer{report: sampleReport()}
	del := &lucidtest.FakeDeliverer{SendErr: errors.New("discord 503")}
	r, store := newRunner(t, comp, del)

	_, err := r.Fire(context.Background(), reportNow())
	require.Error(t, err)
	require.Len(t, del.Alerts, 1, "a total send failure fires a loud alert")

	_, ok, _ := store.ReadWitnessReportReceipt()
	assert.False(t, ok, "a failed delivery writes no receipt")
}

// TestFire_VerifyError_AlertsAndErrors: a send that will not read back is a loud
// failure — the alert fires and the error surfaces, and no receipt is written.
func TestFire_VerifyError_AlertsAndErrors(t *testing.T) {
	comp := &runFakeComposer{report: sampleReport()}
	del := &lucidtest.FakeDeliverer{VerifyErr: errors.New("404 after send")}
	r, store := newRunner(t, comp, del)

	_, err := r.Fire(context.Background(), reportNow())
	require.Error(t, err)
	require.Len(t, del.Alerts, 1)

	_, ok, _ := store.ReadWitnessReportReceipt()
	assert.False(t, ok, "an unverified send writes no receipt")
}

// TestFire_ComposeError_AlertsAndErrors: a loud compose failure (a missing prompt
// file, an unreadable projection) alerts and errors rather than sending an empty
// report.
func TestFire_ComposeError_AlertsAndErrors(t *testing.T) {
	comp := &runFakeComposer{err: errors.New("prompt file missing")}
	del := &lucidtest.FakeDeliverer{}
	r, _ := newRunner(t, comp, del)

	_, err := r.Fire(context.Background(), reportNow())
	require.Error(t, err)
	require.Len(t, del.Alerts, 1)
	assert.Empty(t, del.Embeds, "no report goes out on a compose failure")
}

// TestFire_SafetyTripped_DeliversAndAlerts: a report whose model prose tripped the
// witness-safe scan still delivers the metrics-only card, but alerts the operator
// to review — the send is never blocked, and the trip is never silent.
func TestFire_SafetyTripped_DeliversAndAlerts(t *testing.T) {
	rep := sampleReport()
	rep.SafetyTripped = true
	rep.Fallback = true
	comp := &runFakeComposer{report: rep}
	del := &lucidtest.FakeDeliverer{}
	r, store := newRunner(t, comp, del)

	out, err := r.Fire(context.Background(), reportNow())
	require.NoError(t, err)
	assert.True(t, out.Delivered, "the metrics-only report still lands")
	assert.True(t, out.SafetyTripped)
	require.Len(t, del.Embeds, 1)
	require.Len(t, del.Alerts, 1, "a tripped scan alerts the operator to review")
	assert.Contains(t, del.Alerts[0].Text, "witness-safe scan")

	_, ok, _ := store.ReadWitnessReportReceipt()
	assert.True(t, ok, "a delivered report writes its receipt even when the scan tripped")
}

// TestFire_FallbackFlagPropagates: a deterministic-fallback report still delivers
// and the Outcome records the fallback (only the warmth was lost) with no extra
// alert.
func TestFire_FallbackFlagPropagates(t *testing.T) {
	rep := sampleReport()
	rep.Fallback = true
	comp := &runFakeComposer{report: rep}
	del := &lucidtest.FakeDeliverer{}
	r, _ := newRunner(t, comp, del)

	out, err := r.Fire(context.Background(), reportNow())
	require.NoError(t, err)
	assert.True(t, out.Delivered)
	assert.True(t, out.Fallback)
	assert.Empty(t, del.Alerts, "a plain fallback is not an alert — only the warmth was lost")
}

// TestFire_UnknownMode_Errors rejects a Runner built with a bogus mode before any
// send.
func TestFire_UnknownMode_Errors(t *testing.T) {
	r, _ := newRunner(t, &runFakeComposer{report: sampleReport()}, &lucidtest.FakeDeliverer{})
	r.mode = "bogus"
	_, err := r.Fire(context.Background(), reportNow())
	require.Error(t, err)
}

// TestFire_MalformedMark_Errors: a Runner with a malformed clock mark rejects the
// fire rather than mis-scheduling the cut-off.
func TestFire_MalformedMark_Errors(t *testing.T) {
	r, _ := newRunner(t, &runFakeComposer{report: sampleReport()}, &lucidtest.FakeDeliverer{})
	r.markHM = "nope"
	_, err := r.Fire(context.Background(), reportNow())
	require.Error(t, err)
}

// --- markFor / channelForMode ------------------------------------------------

// TestMarkFor: the scheduled mark is the configured weekday of now's ISO week at
// the configured time, regardless of which day the (possibly backfilled) fire
// actually runs.
func TestMarkFor(t *testing.T) {
	monday := &Runner{weekday: 1, markHM: "09:00"}
	// A Wednesday fire still resolves the Monday-09:00 mark of the same ISO week.
	got, err := monday.markFor(reportNow().Add(48 * time.Hour))
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 7, 13, 9, 0, 0, 0, time.UTC), got, "the mark is this week's Monday 09:00")

	// Weekday 0 (Sunday) resolves the end of the ISO week.
	sunday := &Runner{weekday: 0, markHM: "18:30"}
	got, err = sunday.markFor(reportNow())
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 7, 19, 18, 30, 0, 0, time.UTC), got, "the mark is this week's Sunday 18:30")
}

// TestChannelForMode covers the preview/auto routing and the unknown-mode error.
func TestChannelForMode(t *testing.T) {
	c, err := ChannelForMode(config.WitnessReportModePreview)
	require.NoError(t, err)
	assert.Equal(t, engine.ChannelUser, c)

	c, err = ChannelForMode(config.WitnessReportModeAuto)
	require.NoError(t, err)
	assert.Equal(t, engine.ChannelWitness, c)

	_, err = ChannelForMode("bogus")
	require.Error(t, err)
}

// --- Node wiring: the weekly Monday periodic (AC-11) ------------------------

// TestUpsertWeeklyPeriodic_RegistersMondayCron: reconciling the default block
// registers exactly one weekly periodic on the Monday-09:00 mark (`0 9 * * 1`),
// active on the witness-report queue.
func TestUpsertWeeklyPeriodic_RegistersMondayCron(t *testing.T) {
	db := newJobDB(t)
	ctx := ctxAt(reportNow())

	cfg := config.WitnessReportConfig{Enabled: true, Mode: config.WitnessReportModePreview, Time: "09:00", Weekday: 1}
	require.NoError(t, upsertWeeklyPeriodic(ctx, db, cfg))

	views, err := flywheel.ListPeriodics(ctx, db)
	require.NoError(t, err)
	require.Len(t, views, 1)
	assert.Equal(t, slugWeekly, views[0].Slug)
	assert.Equal(t, kindWeekly, views[0].Kind)
	assert.Equal(t, "0 9 * * 1", views[0].Cron, "the report rides the Monday 09:00 weekly mark")
	assert.Equal(t, queueName, views[0].Queue)
	assert.True(t, views[0].Active)
}

// TestUpsertWeeklyPeriodic_IsIdempotentAcrossRestart: re-reconciling neither
// duplicates the definition nor changes its cadence.
func TestUpsertWeeklyPeriodic_IsIdempotentAcrossRestart(t *testing.T) {
	db := newJobDB(t)
	cfg := config.WitnessReportConfig{Enabled: true, Mode: config.WitnessReportModePreview, Time: "09:00", Weekday: 1}

	require.NoError(t, upsertWeeklyPeriodic(ctxAt(reportNow()), db, cfg))
	require.NoError(t, upsertWeeklyPeriodic(ctxAt(reportNow().Add(7*24*time.Hour)), db, cfg))

	views, err := flywheel.ListPeriodics(ctxAt(reportNow()), db)
	require.NoError(t, err)
	assert.Len(t, views, 1, "no duplicate definition after a restart reconcile")
}

// TestUpsertWeeklyPeriodic_RejectsMalformedConfig: a bogus time or weekday is
// rejected at reconcile rather than scheduled.
func TestUpsertWeeklyPeriodic_RejectsMalformedConfig(t *testing.T) {
	db := newJobDB(t)
	badTime := config.WitnessReportConfig{Time: "24:61", Weekday: 1}
	require.Error(t, upsertWeeklyPeriodic(ctxAt(reportNow()), db, badTime))
	badDay := config.WitnessReportConfig{Time: "09:00", Weekday: 9}
	require.Error(t, upsertWeeklyPeriodic(ctxAt(reportNow()), db, badDay))
}

// --- Node wiring: end-to-end fire through the flywheel machinery -------------

// rig is a weekly-report flywheel runtime over an isolated Ledger and throwaway
// job DB: the scheduler and a deterministic runner share one
// registry, and the fake deliverer captures the sends.
type rig struct {
	db     flywheel.Executor
	store  *storage.Adapter
	del    *lucidtest.FakeDeliverer
	comp   *runFakeComposer
	sched  *flywheel.Scheduler
	runner *flywheel.Runner
}

func newRig(t *testing.T, clk clock.Clock) *rig {
	t.Helper()
	store := runStore(t)
	db := newJobDB(t)
	del := &lucidtest.FakeDeliverer{}
	comp := &runFakeComposer{report: sampleReport()}
	r := &Runner{compose: comp, deliver: del, store: store, mode: config.WitnessReportModePreview, weekday: 1, markHM: "09:00"}
	reg := buildRegistry(r, clk)

	driver, err := flywheel.NewSQLiteDriver(db)
	require.NoError(t, err)
	sched, err := flywheel.NewScheduler(flywheel.SchedulerConfig{
		DB: db, Client: flywheel.NewClient(db), Driver: driver,
	})
	require.NoError(t, err)
	runner, err := flywheel.NewRunner(flywheel.RunnerConfig{
		DB: db, Driver: driver, Registry: reg,
		Queues: []string{queueName}, ClaimAnyClass: true, Concurrency: 1,
	})
	require.NoError(t, err)
	return &rig{db: db, store: store, del: del, comp: comp, sched: sched, runner: runner}
}

// TestRun_WeeklyPeriodicFiresAndDelivers drives a due weekly periodic all the way
// through the machinery: the scheduler enqueues it and the runner fires the
// worker, which composes and delivers to the preview channel.
func TestRun_WeeklyPeriodicFiresAndDelivers(t *testing.T) {
	workerNow := reportNow().Add(5 * time.Minute) // Monday 09:05
	r := newRig(t, clock.NewFixedClock(workerNow))
	require.NoError(t, flynode.DeclarePeriodic(ctxAt(reportNow().Add(-time.Hour)), r.db, flynode.Periodic{
		Slug: slugWeekly, Kind: kindWeekly, Cron: "0 9 * * 1", Queue: queueName, Active: true,
	}))

	tickCtx := ctxAt(workerNow)
	n, err := r.sched.Tick(tickCtx)
	require.NoError(t, err)
	require.Equal(t, 1, n, "the due weekly periodic enqueues once")

	require.NoError(t, r.runner.RunUntilIdle(tickCtx))

	require.Len(t, r.del.Embeds, 1, "the weekly report delivers")
	assert.Equal(t, engine.ChannelUser, r.del.Embeds[0].Channel)

	rec, ok, err := r.store.ReadWitnessReportReceipt()
	require.NoError(t, err)
	require.True(t, ok, "the fired report persists its receipt")
	assert.Equal(t, "2026-W29", rec.Week)
}

// TestUpsertWeeklyPeriodic_MissedWeeksCatchUpOnce: a node down for weeks comes
// back to one report, never one for every Monday it slept through.
func TestUpsertWeeklyPeriodic_MissedWeeksCatchUpOnce(t *testing.T) {
	wake := reportNow().Add(5 * time.Minute)
	r := newRig(t, clock.NewFixedClock(wake))
	cfg := config.WitnessReportConfig{Enabled: true, Time: "09:00", Weekday: 1}
	require.NoError(t, upsertWeeklyPeriodic(ctxAt(reportNow().AddDate(0, 0, -22)), r.db, cfg))

	n, err := r.sched.Tick(ctxAt(wake))
	require.NoError(t, err)
	require.Equal(t, 1, n, "four missed Mondays catch up as one")
	require.NoError(t, r.runner.RunUntilIdle(ctxAt(wake)))
	assert.Len(t, r.del.Embeds, 1)
}

// --- Run: production wiring --------------------------------------------------

// TestRun_ReconcilesThenDrainsCleanly exercises the production Run wiring end to
// end: DB open/migrate, engine scaffold, periodic reconcile, node build/run. It
// waits until the weekly periodic is reconciled, then cancels and asserts the
// node drains to a clean nil return.
func TestRun_ReconcilesThenDrainsCleanly(t *testing.T) {
	store := runStore(t)
	dbPath := filepath.Join(t.TempDir(), "witness-report.db")
	cfg := config.WitnessReportConfig{
		Enabled: true, Mode: config.WitnessReportModePreview, Time: "09:00", Weekday: 1,
		SystemPrompt: "system.md", Template: "template.md",
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, Options{
			Store:    store,
			Config:   cfg,
			Numbers:  fakeNumbers{},
			Records:  fakeRecords{},
			Notifier: &lucidtest.FakeDeliverer{},
			DBPath:   dbPath,
		})
	}()

	require.Eventually(t, func() bool {
		db, sqlDB, oerr := lucidtest.OpenJobDB(dbPath)
		if oerr != nil {
			return false
		}
		defer func() { _ = sqlDB.Close() }()
		views, lerr := flywheel.ListPeriodics(context.Background(), db)
		return lerr == nil && len(views) == 1
	}, 5*time.Second, 25*time.Millisecond, "Run reconciles the weekly periodic")

	cancel()
	select {
	case rerr := <-done:
		require.NoError(t, rerr, "a canceled node drains cleanly")
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancellation")
	}
}

// TestRun_RejectsMissingCollaborators guards the required-field errors.
func TestRun_RejectsMissingCollaborators(t *testing.T) {
	require.ErrorIs(t, Run(context.Background(), Options{
		Notifier: &lucidtest.FakeDeliverer{}, Numbers: fakeNumbers{}, Records: fakeRecords{},
	}), errNoStore)
	require.ErrorIs(t, Run(context.Background(), Options{
		Store: runStore(t), Numbers: fakeNumbers{}, Records: fakeRecords{},
	}), errNoNotifier)
	require.ErrorIs(t, Run(context.Background(), Options{
		Store: runStore(t), Notifier: &lucidtest.FakeDeliverer{}, Records: fakeRecords{},
	}), errNoNumbers)
	require.ErrorIs(t, Run(context.Background(), Options{
		Store: runStore(t), Notifier: &lucidtest.FakeDeliverer{}, Numbers: fakeNumbers{},
	}), errNoRecords)
}

// --- helpers -----------------------------------------------------------------

// TestWeeklyCron tables the mark+weekday to cron translation and its rejections.
func TestWeeklyCron(t *testing.T) {
	cases := []struct {
		hm      string
		weekday int
		want    string
		wantErr bool
	}{
		{hm: "09:00", weekday: 1, want: "0 9 * * 1"},
		{hm: "21:30", weekday: 0, want: "30 21 * * 0"},
		{hm: "06:05", weekday: 6, want: "5 6 * * 6"},
		{hm: "", weekday: 1, wantErr: true},
		{hm: "24:00", weekday: 1, wantErr: true},
		{hm: "09:60", weekday: 1, wantErr: true},
		{hm: "09:00", weekday: -1, wantErr: true},
		{hm: "09:00", weekday: 7, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s/%d", tc.hm, tc.weekday), func(t *testing.T) {
			got, err := weeklyCron(tc.hm, tc.weekday)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// TestDefaultDBPath covers the explicit > env > default precedence and that the
// default lands outside the ~/.lucid Ledger, distinct from the sibling job DBs.
func TestDefaultDBPath(t *testing.T) {
	explicit := filepath.Join(t.TempDir(), "custom.db")
	got, err := DefaultDBPath(explicit)
	require.NoError(t, err)
	assert.Equal(t, explicit, got, "an explicit path wins")

	envPath := filepath.Join(t.TempDir(), "env.db")
	t.Setenv(envWitnessReportDB, envPath)
	got, err = DefaultDBPath("")
	require.NoError(t, err)
	assert.Equal(t, envPath, got, "the env override is next")

	t.Setenv(envWitnessReportDB, "")
	got, err = DefaultDBPath("")
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(got, filepath.Join("lucid", "witness-report.db")), "the default lands under the config dir, got %q", got)
	assert.NotContains(t, got, filepath.Join(".lucid"), "the job DB is outside the Ledger")
}

// --- Fire: multi-message full anchor detail (lossless delivery) ------------

// flakyDeliverer is the shared fake with one extra steer: failSend fails the
// Nth embed send (1-based, counted across fires) once, before it reaches the
// fake, so a test can stop a batch at a chosen part.
type flakyDeliverer struct {
	lucidtest.FakeDeliverer

	failSend map[int]error
	attempts int
}

func (f *flakyDeliverer) SendEmbedReturningID(ctx context.Context, channel string, e notify.Embed) (string, error) {
	f.attempts++
	if err, ok := f.failSend[f.attempts]; ok {
		return "", err
	}
	return f.FakeDeliverer.SendEmbedReturningID(ctx, channel, e)
}

// multipartReport is a report whose full anchor detail spans several messages.
func multipartReport(t *testing.T) (Report, []notify.Embed) {
	t.Helper()
	rep := oversizedDetailReport()
	rep.ISOWeek = "2026-W29"
	parts := RenderEmbeds(rep)
	require.Greater(t, len(parts), 2, "the fixture spans several messages")
	return rep, parts
}

// sentEmbeds returns the embeds a fake received, in order.
func sentEmbeds(del *lucidtest.FakeDeliverer) []notify.Embed {
	out := make([]notify.Embed, 0, len(del.Embeds))
	for _, e := range del.Embeds {
		out = append(out, e.Embed)
	}
	return out
}

// TestAnchorDetailMultipartDelivery: the scheduled runner sends every ordered
// part of an oversized report through the existing notifier to the one
// resolved channel, reads each part back, and only then marks the week
// delivered — the receipt keeps every part's frozen payload, message id and
// read-back, with part 1 (the report card) as the week's message.
func TestAnchorDetailMultipartDelivery(t *testing.T) {
	rep, parts := multipartReport(t)
	comp := &runFakeComposer{report: rep}
	del := &lucidtest.FakeDeliverer{}
	r, store := newRunner(t, comp, del)

	out, err := r.Fire(context.Background(), reportNow())
	require.NoError(t, err)

	assert.True(t, out.Delivered)
	assert.Equal(t, len(parts), out.Parts)
	assert.Equal(t, parts, sentEmbeds(del), "every part is sent, in order, exactly as rendered")
	for _, e := range del.Embeds {
		assert.Equal(t, engine.ChannelUser, e.Channel, "every part goes to the one resolved channel")
	}
	wantIDs := make([]string, 0, len(parts))
	for i := range parts {
		wantIDs = append(wantIDs, fmt.Sprintf("msg-%d", i+1))
	}
	assert.Equal(t, wantIDs, del.Verifies, "every part is read back, once")
	assert.Empty(t, del.Alerts)

	rec, ok, err := store.ReadWitnessReportReceipt()
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "msg-1", rec.MessageID, "the report card is the week's message")
	assert.True(t, rec.Verified)
	assert.False(t, rec.Pending())
	require.Len(t, rec.Parts, len(parts))
	for i, p := range rec.Parts {
		assert.Equal(t, wantIDs[i], p.MessageID)
		assert.True(t, p.Verified)
		assert.Equal(t, parts[i], thawEmbed(p.Embed), "the frozen payload is the part as rendered")
	}

	again, err := r.Fire(context.Background(), reportNow().Add(time.Hour))
	require.NoError(t, err)
	assert.True(t, again.Skipped, "a delivered multi-part week is an idempotent skip")
	assert.Len(t, del.Embeds, len(parts), "nothing is re-sent")
}

// TestAnchorDetailPartialDeliveryResumes: a batch that stops partway — a part
// that cannot be read back, or a send that fails — is a loud partial failure
// (one alert naming how many parts verified, and an error), and the week stays
// incomplete: no week message, unverified. The next fire resumes the frozen
// batch without re-composing and without re-sending a verified part; a part
// sent but unconfirmed is re-probed first, and re-sent only when provably gone.
// A legacy single-message receipt still reads and still guards its week.
func TestAnchorDetailPartialDeliveryResumes(t *testing.T) {
	t.Run("an indeterminate read-back stops the batch, the retry re-probes", func(t *testing.T) {
		rep, parts := multipartReport(t)
		n := len(parts)
		comp := &runFakeComposer{report: rep}
		del := &lucidtest.FakeDeliverer{VerifyErrFor: map[string]error{"msg-2": errors.New("discord 503")}}
		r, store := newRunner(t, comp, del)

		_, err := r.Fire(context.Background(), reportNow())
		require.Error(t, err)
		assert.Contains(t, err.Error(), fmt.Sprintf("partial delivery — 1 of %d parts verified: verify part 2 of %d", n, n))
		require.Len(t, del.Alerts, 1, "exactly one loud alert")
		assert.Contains(t, del.Alerts[0].Text, fmt.Sprintf("incomplete — 1 of %d messages verified", n))
		assert.Equal(t, engine.ChannelUser, del.Alerts[0].Channel)
		assert.Len(t, del.Embeds, 2, "the batch stopped at the unconfirmed part")

		rec, ok, rerr := store.ReadWitnessReportReceipt()
		require.NoError(t, rerr)
		require.True(t, ok)
		assert.True(t, rec.Pending(), "a partial delivery stays incomplete")
		assert.Empty(t, rec.MessageID)
		assert.False(t, rec.Verified)
		require.Len(t, rec.Parts, n, "the whole batch was frozen before the first send")
		assert.True(t, rec.Parts[0].Verified)
		assert.Equal(t, "msg-2", rec.Parts[1].MessageID)
		assert.False(t, rec.Parts[1].Verified)
		assert.Empty(t, rec.Parts[2].MessageID, "later parts were never sent")

		delete(del.VerifyErrFor, "msg-2")
		out, err := r.Fire(context.Background(), reportNow().Add(time.Hour))
		require.NoError(t, err)
		assert.True(t, out.Delivered)
		assert.Equal(t, n, out.Parts)
		assert.Equal(t, 1, comp.calls, "the retry resumes the frozen batch, never re-composes")
		assert.Equal(t, parts, sentEmbeds(del), "no part was sent twice")
		assert.Equal(t, "msg-2", del.Verifies[2], "the unconfirmed part is re-probed before anything else")

		rec, _, rerr = store.ReadWitnessReportReceipt()
		require.NoError(t, rerr)
		assert.False(t, rec.Pending())
		assert.Equal(t, "msg-1", rec.MessageID)
		assert.True(t, rec.Verified)
		assert.Equal(t, n, rec.PartsVerified())
	})

	t.Run("a failed send stops the batch, the retry sends only what is left", func(t *testing.T) {
		rep, parts := multipartReport(t)
		n := len(parts)
		comp := &runFakeComposer{report: rep}
		del := &flakyDeliverer{failSend: map[int]error{3: errors.New("discord 500")}}
		r, store := newRunner(t, comp, del)

		_, err := r.Fire(context.Background(), reportNow())
		require.Error(t, err)
		assert.Contains(t, err.Error(), fmt.Sprintf("partial delivery — 2 of %d parts verified: deliver part 3 of %d", n, n))
		require.Len(t, del.Alerts, 1)
		assert.Contains(t, del.Alerts[0].Text, fmt.Sprintf("2 of %d messages verified", n))

		rec, _, rerr := store.ReadWitnessReportReceipt()
		require.NoError(t, rerr)
		assert.Equal(t, 2, rec.PartsVerified())
		assert.Empty(t, rec.Parts[2].MessageID)

		out, err := r.Fire(context.Background(), reportNow().Add(time.Hour))
		require.NoError(t, err)
		assert.True(t, out.Delivered)
		assert.Equal(t, 1, comp.calls)
		assert.Equal(t, parts, sentEmbeds(&del.FakeDeliverer), "every part landed exactly once, in order")
	})

	t.Run("a part provably gone is sent again", func(t *testing.T) {
		rep, parts := multipartReport(t)
		n := len(parts)
		comp := &runFakeComposer{report: rep}
		absent := fmt.Errorf("404: %w", flynode.ErrMessageAbsent)
		del := &lucidtest.FakeDeliverer{VerifyErrFor: map[string]error{"msg-2": absent}}
		r, _ := newRunner(t, comp, del)

		_, err := r.Fire(context.Background(), reportNow())
		require.Error(t, err)

		out, err := r.Fire(context.Background(), reportNow().Add(time.Hour))
		require.NoError(t, err)
		assert.True(t, out.Delivered)
		require.Len(t, del.Embeds, n+1, "only the vanished part is sent a second time")
		assert.Equal(t, parts[1], del.Embeds[2].Embed, "the re-send is the frozen part 2")
	})

	t.Run("a mode change starts the report afresh in the new channel", func(t *testing.T) {
		rep, _ := multipartReport(t)
		comp := &runFakeComposer{report: rep}
		del := &lucidtest.FakeDeliverer{VerifyErrFor: map[string]error{"msg-2": errors.New("discord 503")}}
		r, store := newRunner(t, comp, del)
		_, err := r.Fire(context.Background(), reportNow())
		require.Error(t, err)

		delete(del.VerifyErrFor, "msg-2")
		r.mode = config.WitnessReportModeAuto
		out, err := r.Fire(context.Background(), reportNow().Add(time.Hour))
		require.NoError(t, err)
		assert.True(t, out.Delivered)
		assert.Equal(t, engine.ChannelWitness, out.Channel)
		assert.Equal(t, 2, comp.calls, "the new audience gets the whole report, freshly composed")
		rec, _, rerr := store.ReadWitnessReportReceipt()
		require.NoError(t, rerr)
		assert.Equal(t, engine.ChannelWitness, rec.ChannelID)
	})

	t.Run("a legacy single-message receipt still guards its week", func(t *testing.T) {
		comp := &runFakeComposer{report: sampleReport()}
		del := &lucidtest.FakeDeliverer{}
		r, store := newRunner(t, comp, del)
		require.NoError(t, store.WriteWitnessReportReceipt(storage.WitnessReportReceipt{
			Week: "2026-W29", MessageID: "msg-legacy", ChannelID: engine.ChannelUser, Verified: true,
			DeliveredAt: "2026-07-13T09:00:00Z",
		}))

		out, err := r.Fire(context.Background(), reportNow())
		require.NoError(t, err)
		assert.True(t, out.Skipped)
		assert.Equal(t, flynode.SkipAlreadyDelivered, out.SkipReason)
		assert.Zero(t, comp.calls)
		assert.Empty(t, del.Embeds)
	})
}
