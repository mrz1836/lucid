package workout

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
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
	"github.com/mrz1836/lucid/internal/observations"
	"github.com/mrz1836/lucid/internal/provider"
	"github.com/mrz1836/lucid/internal/storage"
)

// followupText is the synthetic one-variant follow-up template the runner tests
// render; no personal copy ever enters a test.
const followupText = "Afternoon check: did today's session happen?"

// writeFollowupTemplate writes a follow-up template under a temp dir and
// returns its explicit path, the opaque path the config names.
func writeFollowupTemplate(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "followup.md")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return path
}

// followupConfig returns an enabled workout config with the follow-up on at
// 16:00 Monday–Saturday over the synthetic one-variant template.
func followupConfig(t *testing.T) config.WorkoutConfig {
	t.Helper()
	return config.WorkoutConfig{
		Enabled:          true,
		SlotTime:         "12:00",
		FollowupTime:     "16:00",
		FollowupWeekdays: []int{1, 2, 3, 4, 5, 6},
		FollowupTemplate: writeFollowupTemplate(t, followupText+"\n"),
	}
}

// newFollowup wires a FollowupRunner over a scripted observation reader, a fake
// deliverer and a real scaffolded store, returning the store so a test can read
// the receipt back.
func newFollowup(t *testing.T, obs ObservationsReader, del *lucidtest.FakeDeliverer, cfg config.WorkoutConfig) (*FollowupRunner, *storage.Adapter) {
	t.Helper()
	store := newStore(t)
	return NewFollowupRunner(obs, del, store, cfg), store
}

// redate builds a re-date correction of base onto day, recorded after it.
func redate(id string, base observations.Event, day string) observations.Event {
	return observations.Event{
		ID: id, Schema: observations.Schema, Kind: observations.KindWorkout,
		RecordedAt: "2026-07-20T15:00:00.5Z", OccurredAt: day + "T00:00:00Z",
		OccurredAtPrecision: observations.PrecisionApproximate, LogicalDate: day,
		Payload: map[string]any{},
		Refs:    map[string]any{observations.RefCorrects: base.ID, observations.RefRedate: true},
	}
}

// followupRig is a workout flywheel runtime whose registry carries both
// workers, over an isolated Ledger and a throwaway job DB.
type followupRig struct {
	db     flywheel.Executor
	store  *storage.Adapter
	del    *lucidtest.FakeDeliverer
	sched  *flywheel.Scheduler
	runner *flywheel.Runner
}

func newFollowupRig(t *testing.T, clk clock.Clock, o Options) *followupRig {
	t.Helper()
	db := newJobDB(t)
	daily, follow := runnersFor(o)
	reg := buildRegistry(daily, follow, clk)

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
	del, _ := o.Notifier.(*lucidtest.FakeDeliverer)
	return &followupRig{db: db, store: o.Store, del: del, sched: sched, runner: runner}
}

// followupView returns the follow-up periodic's view from db.
func followupView(t *testing.T, db flywheel.Executor) flywheel.PeriodicView {
	t.Helper()
	views, err := flywheel.ListPeriodics(t.Context(), db)
	require.NoError(t, err)
	for _, v := range views {
		if v.Slug == slugFollowup {
			return v
		}
	}
	t.Fatalf("no %s periodic declared", slugFollowup)
	return flywheel.PeriodicView{}
}

// --- the periodic and its cron (AC-F1, AC-F3, AC-F4) --------------------------

func TestFollowupPeriodic(t *testing.T) {
	t.Run("off_when_time_empty", func(t *testing.T) {
		store := newStore(t)
		cfg := followupConfig(t)
		cfg.FollowupTime = ""
		r := newFollowupRig(t, clock.NewFixedClock(at(2026, 7, 20, 16, 5)), Options{
			Store: store, Config: cfg, Metrics: fakeMetrics{}, Observations: &fakeObs{},
			Notifier: &lucidtest.FakeDeliverer{},
		})
		require.NoError(t, upsertFollowupPeriodic(ctxAt(at(2026, 7, 20, 10, 0)), r.db, cfg))

		v := followupView(t, r.db)
		assert.False(t, v.Active, "an empty followup_time declares the follow-up inactive")
		assert.Equal(t, followupOffCron, v.Cron, "under the sentinel cron")
		assert.Equal(t, kindFollowup, v.Kind)
		assert.Equal(t, queueName, v.Queue)

		// No fire: ticks across a week — and past the sentinel's own Jan 1 mark —
		// enqueue nothing for an inactive periodic.
		for _, tick := range []time.Time{at(2026, 7, 20, 16, 5), at(2026, 7, 25, 16, 5), at(2027, 1, 1, 0, 5)} {
			n, err := r.sched.Tick(ctxAt(tick))
			require.NoError(t, err)
			assert.Zero(t, n, "an off follow-up never enqueues (tick %s)", tick)
		}
		require.NoError(t, r.runner.RunUntilIdle(ctxAt(at(2027, 1, 1, 0, 5))))
		assert.Empty(t, r.del.Sends)

		// The workout feature off is off too, whatever the time says.
		disabled := followupConfig(t)
		disabled.Enabled = false
		db := newJobDB(t)
		require.NoError(t, upsertFollowupPeriodic(ctxAt(at(2026, 7, 20, 10, 0)), db, disabled))
		assert.False(t, followupView(t, db).Active)
	})

	t.Run("on_declares_cron", func(t *testing.T) {
		db := newJobDB(t)
		ctx := ctxAt(at(2026, 7, 20, 10, 0))
		require.NoError(t, upsertFollowupPeriodic(ctx, db, followupConfig(t)))

		v := followupView(t, db)
		assert.True(t, v.Active)
		assert.Equal(t, "0 16 * * 1,2,3,4,5,6", v.Cron)
		assert.Equal(t, kindFollowup, v.Kind)
		assert.Equal(t, queueName, v.Queue)
		assert.Equal(t, at(2026, 7, 20, 16, 0), v.NextRunAt.UTC(), "a fresh declaration seeds the next mark")

		// Idempotent by slug: a restart reconcile neither duplicates nor moves it.
		require.NoError(t, upsertFollowupPeriodic(ctxAt(at(2026, 7, 20, 11, 0)), db, followupConfig(t)))
		views, err := flywheel.ListPeriodics(ctx, db)
		require.NoError(t, err)
		assert.Len(t, views, 1)
	})

	t.Run("malformed_time_rejected", func(t *testing.T) {
		cfg := followupConfig(t)
		cfg.FollowupTime = "25:00"
		require.Error(t, upsertFollowupPeriodic(ctxAt(at(2026, 7, 20, 10, 0)), newJobDB(t), cfg))
	})
}

func TestFollowupCron(t *testing.T) {
	cfg := func(hm string, days ...int) config.WorkoutConfig {
		return config.WorkoutConfig{Enabled: true, FollowupTime: hm, FollowupWeekdays: days}
	}
	t.Run("mon_sat_excludes_sunday", func(t *testing.T) {
		got, err := followupCron(cfg("16:00", 1, 2, 3, 4, 5, 6))
		require.NoError(t, err)
		assert.Equal(t, "0 16 * * 1,2,3,4,5,6", got)
	})
	t.Run("empty_is_every_day", func(t *testing.T) {
		got, err := followupCron(cfg("16:00"))
		require.NoError(t, err)
		assert.Equal(t, "0 16 * * *", got)
	})
	t.Run("unsorted_list_sorts", func(t *testing.T) {
		got, err := followupCron(cfg("09:45", 6, 0, 3, 3))
		require.NoError(t, err)
		assert.Equal(t, "45 9 * * 0,3,6", got)
	})
	t.Run("never_the_sentinel", func(t *testing.T) {
		got, err := followupCron(cfg("00:00"))
		require.NoError(t, err)
		assert.NotEqual(t, followupOffCron, got, "a midnight follow-up still differs from the off sentinel")
	})
	t.Run("rejects_bad_input", func(t *testing.T) {
		_, err := followupCron(cfg("nope"))
		require.Error(t, err)
		_, err = followupCron(cfg("16:00", 7))
		require.Error(t, err)
	})
}

// --- the skip rule (AC-F2) ---------------------------------------------------

func TestFollowupSkipRule(t *testing.T) {
	now := at(2026, 7, 20, 16, 30) // Monday, inside the 16:00 window

	twoDaysAgo := sessionEvent("obs_2026_07_18_001", "2026-07-18", "18:00:00", map[string]any{"type": "pull"})
	today := sessionEvent("obs_2026_07_20_001", "2026-07-20", "09:00:00", map[string]any{"type": "legs"})

	cases := []struct {
		name     string
		events   []observations.Event
		wantSkip bool
	}{
		{"logged_session_skips", []observations.Event{workoutEvent("2026-07-20T09:00:00Z", "legs", []string{"quads"}, 7)}, true},
		{"logged_anchor_only_skips", []observations.Event{anchorEvent("2026-07-20T07:30:00Z")}, true},
		{"body_state_only_sends", []observations.Event{bodyStateEvent("knee", 3)}, false},
		{"nothing_logged_sends", nil, false},
		{"yesterday_session_sends", []observations.Event{workoutEvent("2026-07-19T18:00:00Z", "push", nil, 6)}, false},
		{"after_midnight_session_is_yesterday", []observations.Event{workoutEvent("2026-07-20T02:00:00Z", "push", nil, 6)}, false},
		{"redated_onto_today_skips", []observations.Event{twoDaysAgo, redate("obs_2026_07_20_002", twoDaysAgo, "2026-07-20")}, true},
		{"redated_off_today_sends", []observations.Event{today, redate("obs_2026_07_17_001", today, "2026-07-17")}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			obs := &fakeObs{events: tc.events}
			r, _ := newFollowup(t, obs, &lucidtest.FakeDeliverer{}, followupConfig(t))

			out, err := r.Preview(context.Background(), now)
			require.NoError(t, err)
			assert.Equal(t, "2026-07-20", out.Date)
			assert.Equal(t, defaultTrendWindowDays, obs.window, "the skip rule reads the composer's 28-day window")
			if tc.wantSkip {
				assert.True(t, out.Skipped)
				assert.Equal(t, SkipWorkoutLogged, out.SkipReason)
				assert.Empty(t, out.Text)
				return
			}
			assert.False(t, out.Skipped)
			assert.Equal(t, followupText, out.Text)
		})
	}
}

// --- Fire: delivery, idempotency, skips and alerts ---------------------------

func TestFollowupFire_DeliversWithReceipt(t *testing.T) {
	del := &lucidtest.FakeDeliverer{}
	r, store := newFollowup(t, &fakeObs{}, del, followupConfig(t))

	now := at(2026, 7, 20, 16, 5)
	out, err := r.Fire(context.Background(), now)
	require.NoError(t, err)

	assert.True(t, out.Delivered)
	assert.False(t, out.Skipped)
	assert.Equal(t, "2026-07-20", out.Date)
	assert.Equal(t, followupText, out.Text)
	require.Len(t, del.Sends, 1)
	assert.Equal(t, engine.ChannelUser, del.Sends[0].Channel)
	assert.Equal(t, followupText, del.Sends[0].Text, "the follow-up sends as written — no late note")
	assert.Equal(t, []string{out.MessageID}, del.Verifies, "the delivered id is read back")
	assert.Empty(t, del.Alerts)

	rec, ok, err := store.ReadCompanionReceipt(followupReceiptWindow)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "2026-07-20", rec.Date, "the receipt is dated on the occurrence's logical date")
	assert.Equal(t, followupReceiptWindow, rec.Window)
	assert.Equal(t, out.MessageID, rec.MessageID)
	assert.True(t, rec.Verified)
	assert.Equal(t, now.Format(time.RFC3339), rec.DeliveredAt)

	// The card's own receipt is untouched: the two windows never share a guard.
	_, cardOK, err := store.ReadCompanionReceipt(receiptWindow)
	require.NoError(t, err)
	assert.False(t, cardOK)
}

func TestFollowupFire_IdempotentSameDay(t *testing.T) {
	del := &lucidtest.FakeDeliverer{}
	r, _ := newFollowup(t, &fakeObs{}, del, followupConfig(t))

	first, err := r.Fire(context.Background(), at(2026, 7, 20, 16, 5))
	require.NoError(t, err)
	require.True(t, first.Delivered)

	second, err := r.Fire(context.Background(), at(2026, 7, 20, 17, 30))
	require.NoError(t, err)
	assert.True(t, second.Skipped)
	assert.Equal(t, flynode.SkipAlreadyDelivered, second.SkipReason)
	assert.Equal(t, first.MessageID, second.MessageID)
	assert.Len(t, del.Sends, 1, "one follow-up per logical day")
	assert.Empty(t, del.Alerts)

	// The next scheduled day is a fresh occurrence.
	third, err := r.Fire(context.Background(), at(2026, 7, 21, 16, 5))
	require.NoError(t, err)
	assert.True(t, third.Delivered)
	assert.Len(t, del.Sends, 2)
}

func TestFollowupFire_SkipsWhenLogged(t *testing.T) {
	obs := &fakeObs{events: []observations.Event{anchorEvent("2026-07-20T08:00:00Z")}}
	del := &lucidtest.FakeDeliverer{}
	r, store := newFollowup(t, obs, del, followupConfig(t))
	var logs bytes.Buffer
	r.log = slog.New(slog.NewTextHandler(&logs, nil))

	now := at(2026, 7, 20, 16, 5)
	out, err := r.Fire(context.Background(), now)
	require.NoError(t, err)
	assert.True(t, out.Skipped)
	assert.Equal(t, SkipWorkoutLogged, out.SkipReason)
	assert.Equal(t, "2026-07-20", out.Date)
	assert.Empty(t, del.Sends, "a logged day sends nothing")
	assert.Empty(t, del.Alerts, "a logged day alerts nothing")
	_, ok, err := store.ReadCompanionReceipt(followupReceiptWindow)
	require.NoError(t, err)
	assert.False(t, ok, "and writes no receipt")

	// The scheduled worker records the skip marker on the job run and logs it.
	res, err := followupWorker{r: r, clock: clock.NewFixedClock(now)}.Work(context.Background(), nil)
	require.NoError(t, err)
	assert.Equal(t, FollowupSkipMarker{Skipped: true, SkipReason: SkipWorkoutLogged, Date: "2026-07-20"}, res.Output)
	assert.Contains(t, logs.String(), "workout follow-up: workout already logged — no nudge")
	assert.Empty(t, del.Sends)
}

func TestFollowupFire_SundayNeverDelivers(t *testing.T) {
	obs := &fakeObs{}
	del := &lucidtest.FakeDeliverer{}
	r, _ := newFollowup(t, obs, del, followupConfig(t))

	// A catch-up or manual fire at Sunday 16:05 resolves to Saturday's 16:00 —
	// a day past its 3-hour window — and never posts a "today" follow-up.
	sunday := at(2026, 7, 26, 16, 5)
	require.Equal(t, time.Sunday, sunday.Weekday())

	preview, err := r.Preview(context.Background(), sunday)
	require.NoError(t, err)
	assert.True(t, preview.Skipped)
	assert.Equal(t, flynode.SkipPastCutoff, preview.SkipReason)
	assert.Equal(t, "2026-07-25", preview.Date, "the occurrence is Saturday's")
	assert.Empty(t, del.Alerts, "a preview never alerts")

	out, err := r.Fire(context.Background(), sunday)
	require.NoError(t, err)
	assert.True(t, out.Skipped)
	assert.Equal(t, flynode.SkipPastCutoff, out.SkipReason)
	assert.Empty(t, del.Sends, "Sunday never delivers")
	assert.Zero(t, obs.calls, "a stale occurrence is refused before any read")

	for _, hm := range [][2]int{{0, 30}, {9, 0}, {23, 59}} {
		o, ferr := r.Fire(context.Background(), at(2026, 7, 26, hm[0], hm[1]))
		require.NoError(t, ferr)
		assert.False(t, o.Delivered, "Sunday %02d:%02d never delivers", hm[0], hm[1])
	}
	assert.Empty(t, del.Sends)
}

func TestFollowupFire_PastCutoffAlerts(t *testing.T) {
	obs := &fakeObs{}
	del := &lucidtest.FakeDeliverer{}
	r, store := newFollowup(t, obs, del, followupConfig(t))

	// 19:00 is exactly mark + 3h: past the window.
	out, err := r.Fire(context.Background(), at(2026, 7, 20, 19, 0))
	require.NoError(t, err)
	assert.True(t, out.Skipped)
	assert.Equal(t, flynode.SkipPastCutoff, out.SkipReason)
	assert.Empty(t, del.Sends)
	require.Len(t, del.Alerts, 1)
	assert.Equal(t, engine.ChannelUser, del.Alerts[0].Channel)
	assert.Equal(t, fmt.Sprintf(alertFollowupCutoff, "2026-07-20"), del.Alerts[0].Text)
	assert.Contains(t, del.Alerts[0].Text, "Lucid skipped the workout follow-up for 2026-07-20")
	assert.Zero(t, obs.calls)
	_, ok, err := store.ReadCompanionReceipt(followupReceiptWindow)
	require.NoError(t, err)
	assert.False(t, ok)

	// One minute inside the window still sends.
	r2, _ := newFollowup(t, &fakeObs{}, &lucidtest.FakeDeliverer{}, followupConfig(t))
	in, err := r2.Fire(context.Background(), at(2026, 7, 20, 18, 59))
	require.NoError(t, err)
	assert.True(t, in.Delivered)
}

func TestFollowupFire_ReadErrorAlertsNoSend(t *testing.T) {
	del := &lucidtest.FakeDeliverer{}
	r, _ := newFollowup(t, &fakeObs{err: errors.New("disk gone")}, del, followupConfig(t))

	_, err := r.Fire(context.Background(), at(2026, 7, 20, 16, 5))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disk gone")
	assert.Empty(t, del.Sends, "it never nudges without checking first")
	require.Len(t, del.Alerts, 1)
	assert.Equal(t, alertFollowupRead, del.Alerts[0].Text)

	// A preview surfaces the same error without alerting.
	pdel := &lucidtest.FakeDeliverer{}
	p, _ := newFollowup(t, &fakeObs{err: errors.New("disk gone")}, pdel, followupConfig(t))
	_, err = p.Preview(context.Background(), at(2026, 7, 20, 16, 5))
	require.Error(t, err)
	assert.Empty(t, pdel.Alerts)

	// An unwired reader is a read failure too, never a silent "nothing logged".
	ndel := &lucidtest.FakeDeliverer{}
	n, _ := newFollowup(t, nil, ndel, followupConfig(t))
	_, err = n.Fire(context.Background(), at(2026, 7, 20, 16, 5))
	require.ErrorIs(t, err, errNoObservations)
	assert.Empty(t, ndel.Sends)
	require.Len(t, ndel.Alerts, 1)
}

func TestFollowupFire_TemplateErrorAlertsNoSend(t *testing.T) {
	for name, path := range map[string]func(t *testing.T) string{
		"unknown_placeholder": func(t *testing.T) string { return writeFollowupTemplate(t, "Did you train, {{name}}?\n") },
		"unreadable":          func(t *testing.T) string { return filepath.Join(t.TempDir(), "missing.md") },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := followupConfig(t)
			cfg.FollowupTemplate = path(t)
			del := &lucidtest.FakeDeliverer{}
			r, store := newFollowup(t, &fakeObs{}, del, cfg)

			_, err := r.Fire(context.Background(), at(2026, 7, 20, 16, 5))
			require.Error(t, err)
			assert.Contains(t, err.Error(), followupTemplateKey, "the daemon log names the key")
			assert.Contains(t, err.Error(), cfg.FollowupTemplate, "and the path")
			assert.Empty(t, del.Sends)
			require.Len(t, del.Alerts, 1)
			assert.Equal(t, alertFollowupTemplate, del.Alerts[0].Text)
			assert.NotContains(t, del.Alerts[0].Text, cfg.FollowupTemplate, "the alert never quotes the file")
			_, ok, rerr := store.ReadCompanionReceipt(followupReceiptWindow)
			require.NoError(t, rerr)
			assert.False(t, ok)

			_, err = r.Preview(context.Background(), at(2026, 7, 20, 16, 5))
			require.Error(t, err, "a preview reports the same template problem")
			assert.Len(t, del.Alerts, 1, "without alerting")
		})
	}
}

func TestFollowupFire_SendAndVerifyFailuresAlert(t *testing.T) {
	sendDel := &lucidtest.FakeDeliverer{SendErr: errors.New("channel down")}
	r, _ := newFollowup(t, &fakeObs{}, sendDel, followupConfig(t))
	_, err := r.Fire(context.Background(), at(2026, 7, 20, 16, 5))
	require.Error(t, err)
	require.Len(t, sendDel.Alerts, 1)
	assert.Equal(t, alertFollowupSend, sendDel.Alerts[0].Text)

	verifyDel := &lucidtest.FakeDeliverer{VerifyErr: errors.New("not found yet")}
	r, store := newFollowup(t, &fakeObs{}, verifyDel, followupConfig(t))
	_, err = r.Fire(context.Background(), at(2026, 7, 20, 16, 5))
	require.Error(t, err)
	require.Len(t, verifyDel.Alerts, 1)
	assert.Equal(t, alertFollowupVerify, verifyDel.Alerts[0].Text)
	_, ok, err := store.ReadCompanionReceipt(followupReceiptWindow)
	require.NoError(t, err)
	assert.False(t, ok, "an unverified send writes no receipt")
}

func TestFollowupFire_FailedAlertIsLogged(t *testing.T) {
	del := &lucidtest.FakeDeliverer{AlertErr: errors.New("alert channel down")}
	r, _ := newFollowup(t, &fakeObs{}, del, followupConfig(t))
	var logs bytes.Buffer
	r.log = slog.New(slog.NewTextHandler(&logs, nil))

	out, err := r.Fire(context.Background(), at(2026, 7, 20, 20, 0))
	require.NoError(t, err, "a failed alert never replaces the outcome")
	assert.Equal(t, flynode.SkipPastCutoff, out.SkipReason)
	assert.Contains(t, logs.String(), "alert send failed")
	assert.Contains(t, logs.String(), "workout-followup")
}

func TestFollowupFire_NeverBuildsProvider(t *testing.T) {
	store := newStore(t)
	del := &lucidtest.FakeDeliverer{}
	workerNow := at(2026, 7, 20, 16, 5)
	cfg := followupConfig(t)
	r := newFollowupRig(t, clock.NewFixedClock(workerNow), Options{
		Store:        store,
		Config:       cfg,
		Provider:     config.ProviderConfig{},
		Metrics:      fakeMetrics{},
		Observations: &fakeObs{},
		Notifier:     del,
		Build: func(config.ProviderConfig) (provider.Provider, error) {
			t.Fatal("the follow-up must never build a provider")
			return nil, errors.New("unreachable")
		},
	})
	require.NoError(t, upsertFollowupPeriodic(ctxAt(at(2026, 7, 20, 10, 0)), r.db, cfg))

	n, err := r.sched.Tick(ctxAt(workerNow))
	require.NoError(t, err)
	require.Equal(t, 1, n, "the due follow-up enqueues once")
	require.NoError(t, r.runner.RunUntilIdle(ctxAt(workerNow)))

	require.Len(t, del.Sends, 1, "the scheduled follow-up delivers")
	assert.Equal(t, followupText, del.Sends[0].Text)
	assert.Empty(t, del.Alerts)

	// The on-demand paths take the same provider-free runner.
	_, follow := runnersFor(Options{
		Store: store, Config: cfg, Observations: &fakeObs{}, Notifier: del,
		Build: func(config.ProviderConfig) (provider.Provider, error) {
			t.Fatal("the follow-up must never build a provider")
			return nil, errors.New("unreachable")
		},
	})
	out, err := follow.Preview(context.Background(), at(2026, 7, 21, 16, 5))
	require.NoError(t, err)
	assert.Equal(t, followupText, out.Text)
}

// --- the toggle and the schedule cursor (AC-F4) -------------------------------

func TestFollowupToggle_ReenableDoesNotFireImmediately(t *testing.T) {
	store := newStore(t)
	on := followupConfig(t)
	off := on
	off.FollowupTime = ""
	r := newFollowupRig(t, clock.NewFixedClock(at(2026, 7, 23, 17, 0)), Options{
		Store: store, Config: on, Metrics: fakeMetrics{}, Observations: &fakeObs{},
		Notifier: &lucidtest.FakeDeliverer{},
	})

	// Monday morning: declared on, its cursor at Monday 16:00.
	require.NoError(t, upsertFollowupPeriodic(ctxAt(at(2026, 7, 20, 10, 0)), r.db, on))
	require.Equal(t, at(2026, 7, 20, 16, 0), followupView(t, r.db).NextRunAt.UTC())

	// Monday 11:00: turned off — inactive under the sentinel; its old cursor is
	// stranded in the past while it sleeps through Monday–Wednesday.
	require.NoError(t, upsertFollowupPeriodic(ctxAt(at(2026, 7, 20, 11, 0)), r.db, off))
	for _, tick := range []time.Time{at(2026, 7, 20, 16, 5), at(2026, 7, 22, 16, 5)} {
		n, err := r.sched.Tick(ctxAt(tick))
		require.NoError(t, err)
		require.Zero(t, n, "an off follow-up never enqueues")
	}

	// Thursday 17:00, three days later: turned back on. The sentinel makes this
	// a schedule change, so the cursor re-seeds at the next mark (Friday 16:00)
	// rather than replaying a stale one on the spot.
	reenableAt := at(2026, 7, 23, 17, 0)
	require.NoError(t, upsertFollowupPeriodic(ctxAt(reenableAt), r.db, on))
	v := followupView(t, r.db)
	assert.True(t, v.Active)
	assert.True(t, v.NextRunAt.After(reenableAt), "next_run_at %s is after the re-enable", v.NextRunAt)
	assert.Equal(t, at(2026, 7, 24, 16, 0), v.NextRunAt.UTC())

	n, err := r.sched.Tick(ctxAt(reenableAt))
	require.NoError(t, err)
	assert.Zero(t, n, "nothing is enqueued at re-enable")
	require.NoError(t, r.runner.RunUntilIdle(ctxAt(reenableAt)))
	assert.Empty(t, r.del.Sends)
}

// --- the remaining decision paths ---------------------------------------------

// TestFollowupPreview_NoSideEffects proves the dry run touches nothing: no send,
// no read-back, no receipt — and, never reading the channel, it reports the
// would-send even after the day's follow-up was delivered.
func TestFollowupPreview_NoSideEffects(t *testing.T) {
	del := &lucidtest.FakeDeliverer{}
	r, store := newFollowup(t, &fakeObs{}, del, followupConfig(t))

	out, err := r.Preview(context.Background(), at(2026, 7, 20, 16, 5))
	require.NoError(t, err)
	assert.False(t, out.Skipped)
	assert.False(t, out.Delivered)
	assert.Equal(t, followupText, out.Text)
	assert.Empty(t, del.Sends)
	assert.Empty(t, del.Verifies)
	assert.Empty(t, del.Alerts)
	_, ok, err := store.ReadCompanionReceipt(followupReceiptWindow)
	require.NoError(t, err)
	assert.False(t, ok)

	_, err = r.Fire(context.Background(), at(2026, 7, 20, 16, 10))
	require.NoError(t, err)
	again, err := r.Preview(context.Background(), at(2026, 7, 20, 16, 20))
	require.NoError(t, err)
	assert.False(t, again.Skipped, "a dry run never reads the channel, so never reports already-delivered")
	assert.Len(t, del.Verifies, 1, "only the real delivery read back")
}

// TestFollowupVariantsRotateByDate proves a multi-variant template picks one
// variant per logical date: the same day always the same one, consecutive days
// rotating in file order.
func TestFollowupVariantsRotateByDate(t *testing.T) {
	cfg := followupConfig(t)
	cfg.FollowupTemplate = writeFollowupTemplate(t, "Variant A\n---\nVariant B\n---\nVariant C\n")
	r, _ := newFollowup(t, &fakeObs{}, &lucidtest.FakeDeliverer{}, cfg)

	seen := map[string]bool{}
	var prev string
	for d := 20; d <= 22; d++ {
		out, err := r.Preview(context.Background(), at(2026, 7, d, 16, 5))
		require.NoError(t, err)
		again, err := r.Preview(context.Background(), at(2026, 7, d, 18, 0))
		require.NoError(t, err)
		assert.Equal(t, out.Text, again.Text, "the same day renders the same variant")
		assert.NotEqual(t, prev, out.Text, "consecutive days rotate")
		prev = out.Text
		seen[out.Text] = true
	}
	assert.Len(t, seen, 3)
}

// TestFollowupDefaultTemplate proves an empty followup_template renders the
// generic built-in — never an empty send.
func TestFollowupDefaultTemplate(t *testing.T) {
	cfg := followupConfig(t)
	cfg.FollowupTemplate = ""
	r, _ := newFollowup(t, &fakeObs{}, &lucidtest.FakeDeliverer{}, cfg)
	out, err := r.Preview(context.Background(), at(2026, 7, 20, 16, 5))
	require.NoError(t, err)
	assert.Contains(t, out.Text, "lucid workout log")
}

// TestFollowupOccurrence covers the unset time (the verb previews "now") and a
// malformed time (refused, never mis-scheduled).
func TestFollowupOccurrence(t *testing.T) {
	cfg := followupConfig(t)
	cfg.FollowupTime = ""
	r, _ := newFollowup(t, &fakeObs{}, &lucidtest.FakeDeliverer{}, cfg)
	out, err := r.Preview(context.Background(), at(2026, 7, 26, 10, 30)) // a Sunday
	require.NoError(t, err)
	assert.False(t, out.Skipped, "an unset time previews what it would say right now")
	assert.Equal(t, "2026-07-26", out.Date)

	early, err := r.Preview(context.Background(), at(2026, 7, 26, 2, 30))
	require.NoError(t, err)
	assert.Equal(t, "2026-07-25", early.Date, "before the 04:00 rollover the logical date is the day before")

	bad := followupConfig(t)
	bad.FollowupTime = "16"
	b, _ := newFollowup(t, &fakeObs{}, &lucidtest.FakeDeliverer{}, bad)
	_, err = b.Preview(context.Background(), at(2026, 7, 20, 16, 5))
	require.Error(t, err)
	_, err = b.Fire(context.Background(), at(2026, 7, 20, 16, 5))
	require.Error(t, err)
}

// TestFollowupWorker_OffSendsNothing: a job reaching a worker whose follow-up is
// off (enqueued before it was turned off) sends nothing.
func TestFollowupWorker_OffSendsNothing(t *testing.T) {
	cfg := followupConfig(t)
	cfg.FollowupTime = ""
	del := &lucidtest.FakeDeliverer{}
	r, _ := newFollowup(t, &fakeObs{}, del, cfg)
	res, err := followupWorker{r: r, clock: clock.NewFixedClock(at(2026, 7, 20, 16, 5))}.Work(context.Background(), nil)
	require.NoError(t, err)
	assert.Nil(t, res.Output)
	assert.Empty(t, del.Sends)

	// On, a delivered fire returns the empty result; an error fails the job.
	on, _ := newFollowup(t, &fakeObs{}, del, followupConfig(t))
	res, err = followupWorker{r: on, clock: clock.NewFixedClock(at(2026, 7, 20, 16, 5))}.Work(context.Background(), nil)
	require.NoError(t, err)
	assert.Nil(t, res.Output)
	assert.Len(t, del.Sends, 1)

	failing, _ := newFollowup(t, &fakeObs{err: errors.New("boom")}, &lucidtest.FakeDeliverer{}, followupConfig(t))
	_, err = followupWorker{r: failing, clock: clock.NewFixedClock(at(2026, 7, 20, 16, 5))}.Work(context.Background(), nil)
	require.Error(t, err)
}
