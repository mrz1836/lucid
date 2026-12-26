package weighin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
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
	"github.com/mrz1836/lucid/internal/observations"
	"github.com/mrz1836/lucid/internal/storage"
)

// --- test doubles -----------------------------------------------------------

// fakeMeasurements is a scripted MeasurementReader: it returns fixed events (or
// an error) and records every kind it was asked for, so a test can assert the
// node reads the measurement kind — readings and voids together.
type fakeMeasurements struct {
	events []observations.Event
	err    error
	kinds  []observations.Kind
}

func (f *fakeMeasurements) ReadObservationsKind(kind observations.Kind) ([]observations.Event, error) {
	f.kinds = append(f.kinds, kind)
	if f.err != nil {
		return nil, f.err
	}
	return f.events, nil
}

// The weigh-in delivers text, so its tests drive the shared
// lucidtest.FakeDeliverer (SendReturningID / VerifyPresent / Send): Sends holds
// the weigh-ins, Alerts the alerts, Verifies every read-back id.

// --- fixtures ---------------------------------------------------------------

// weighMark is the default Saturday 09:00 mark on 2026-01-03.
func weighMark() time.Time { return time.Date(2026, 1, 3, 9, 0, 0, 0, time.UTC) }

const today = "2026-01-03"

// readings is a synthetic history: 168.9 lb on Jan 1, 170.2 lb on Jan 2.
func readings() []observations.Event {
	return []observations.Event{
		measEvent("obs_2026_01_01_001", "2026-01-01", "weight", "168.9", "lb"),
		measEvent("obs_2026_01_02_001", "2026-01-02", "weight", "170.2", "lb"),
	}
}

// defaultText is the generic built-in template rendered with readings().
const defaultText = `Weekly weigh-in — step on the scale before breakfast.
Last reading: 170.2 lb (Jan 2)
Log it with: lucid obs measurement weight <value> <unit>`

// defaultNoReading is the generic built-in with its last-reading line dropped.
const defaultNoReading = `Weekly weigh-in — step on the scale before breakfast.
Log it with: lucid obs measurement weight <value> <unit>`

// runStore builds a scaffolded, isolated Ledger for the weigh-in receipt.
func runStore(t *testing.T) *storage.Adapter {
	t.Helper()
	_, store := lucidtest.Ledger(t, lucidtest.NestedHome(), lucidtest.WithEngine())
	return store
}

// newRunner wires a Runner over a scripted reader + deliverer and a real store
// on the default Saturday 09:00 mark with the generic built-in template.
func newRunner(t *testing.T, m MeasurementReader, del Deliverer) (*Runner, *storage.Adapter) {
	t.Helper()
	store := runStore(t)
	return &Runner{measurements: m, deliver: del, store: store, cfg: config.DefaultWeighIn()}, store
}

// writeTemplate writes a synthetic template file and returns its path.
func writeTemplate(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "weigh-in.md")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return path
}

// readReceipt reads the weigh-in receipt from the store.
func readReceipt(t *testing.T, store *storage.Adapter) (storage.CompanionReceipt, bool) {
	t.Helper()
	rec, ok, err := store.ReadCompanionReceipt(receiptWindow)
	require.NoError(t, err)
	return rec, ok
}

// ctxAt returns a context carrying a fixed clock at t.
func ctxAt(t time.Time) context.Context {
	return clock.WithClock(context.Background(), clock.NewFixedClock(t))
}

// newJobDB opens and migrates a throwaway job DB.
func newJobDB(t *testing.T) flywheel.Executor {
	t.Helper()
	db, _ := lucidtest.JobDB(t, flynode.JobDBDSN(filepath.Join(t.TempDir(), "weigh-in.db")))
	require.NoError(t, flywheel.Migrate(t.Context(), db))
	return db
}

// --- the periodic -------------------------------------------------------------

// TestWeighInPeriodic: reconciling the default block registers exactly one
// weekly periodic — Saturday 09:00, active on the node's own queue — and a
// moved weekday or time builds its own weekly cron and moves the one periodic in
// place.
func TestWeighInPeriodic(t *testing.T) {
	cron, err := weeklyCron(config.DefaultWeighIn())
	require.NoError(t, err)
	assert.Equal(t, "0 9 * * 6", cron, "the default mark is Saturday 09:00")

	cron, err = weeklyCron(config.WeighInConfig{Weekday: 0, Time: "18:45"})
	require.NoError(t, err)
	assert.Equal(t, "45 18 * * 0", cron)

	for _, bad := range []config.WeighInConfig{
		{Weekday: 6, Time: ""},
		{Weekday: 6, Time: "24:00"},
		{Weekday: 6, Time: "nope"},
		{Weekday: 7, Time: "09:00"},
		{Weekday: -1, Time: "09:00"},
	} {
		_, err = weeklyCron(bad)
		require.Errorf(t, err, "%+v", bad)
	}

	db := newJobDB(t)
	ctx := ctxAt(weighMark().Add(-time.Hour))
	require.NoError(t, upsertWeeklyPeriodic(ctx, db, config.DefaultWeighIn()))
	require.NoError(t, upsertWeeklyPeriodic(ctx, db, config.DefaultWeighIn()), "a restart reconcile is idempotent")

	views, err := flywheel.ListPeriodics(ctx, db)
	require.NoError(t, err)
	require.Len(t, views, 1, "exactly one weekly periodic, never a duplicate")
	assert.Equal(t, "lucid-weigh-in", views[0].Slug)
	assert.Equal(t, kindWeighIn, views[0].Kind)
	assert.Equal(t, "0 9 * * 6", views[0].Cron)
	assert.Equal(t, queueName, views[0].Queue)
	assert.True(t, views[0].Active)

	require.NoError(t, upsertWeeklyPeriodic(ctx, db, config.WeighInConfig{Enabled: true, Weekday: 0, Time: "08:15"}))
	views, err = flywheel.ListPeriodics(ctx, db)
	require.NoError(t, err)
	require.Len(t, views, 1)
	assert.Equal(t, "15 8 * * 0", views[0].Cron, "a moved mark updates the one periodic")

	require.Error(t, upsertWeeklyPeriodic(ctx, db, config.WeighInConfig{Enabled: true, Weekday: 6, Time: "25:00"}),
		"a malformed mark is rejected at reconcile rather than scheduled")
}

// --- Fire: on-time delivery + receipt ----------------------------------------

// TestWeighInFire_DeliversWithReceipt: a fire at the weekly mark reads the
// measurement kind, renders the template with the last reading (value and unit
// as recorded, and its day), posts it to the user channel, reads it back, and
// persists a verified receipt keyed on the occurrence's logical date. A fire
// later inside the window posts the same text, and an operator template renders
// with the same values.
func TestWeighInFire_DeliversWithReceipt(t *testing.T) {
	m := &fakeMeasurements{events: readings()}
	del := &lucidtest.FakeDeliverer{}
	r, store := newRunner(t, m, del)

	out, err := r.Fire(context.Background(), weighMark())
	require.NoError(t, err)

	assert.True(t, out.Delivered)
	assert.False(t, out.Skipped)
	assert.Equal(t, today, out.Date)
	assert.Equal(t, engine.ChannelUser, out.Channel)
	assert.Equal(t, defaultText, out.Text)
	require.Len(t, del.Sends, 1)
	assert.Equal(t, engine.ChannelUser, del.Sends[0].Channel)
	assert.Contains(t, del.Sends[0].Text, "170.2 lb")
	assert.Contains(t, del.Sends[0].Text, "Jan 2")
	assert.Equal(t, defaultText, del.Sends[0].Text, "the weigh-in is the template, byte for byte")
	assert.Equal(t, []string{out.MessageID}, del.Verifies, "the delivered id is read back")
	assert.Empty(t, del.Alerts, "a clean delivery raises no alert")
	assert.Equal(t, []observations.Kind{observations.KindMeasurement}, m.kinds, "the node reads the measurement kind")

	rec, ok := readReceipt(t, store)
	require.True(t, ok)
	assert.Equal(t, storage.CompanionReceipt{
		Date: today, Window: "weigh_in", MessageID: out.MessageID, ChannelID: engine.ChannelUser, Verified: true,
		DeliveredAt: weighMark().Format(time.RFC3339),
	}, rec)

	// A host asleep at the mark still gets the weigh-in inside the 6-hour window.
	late := &lucidtest.FakeDeliverer{}
	lr, _ := newRunner(t, &fakeMeasurements{events: readings()}, late)
	lout, err := lr.Fire(context.Background(), weighMark().Add(5*time.Hour+59*time.Minute))
	require.NoError(t, err)
	assert.True(t, lout.Delivered)
	assert.Equal(t, today, lout.Date, "a late fire belongs to the morning it was scheduled for")
	require.Len(t, late.Sends, 1)
	assert.Equal(t, defaultText, late.Sends[0].Text, "no late note: it sends as written")

	// An operator template renders with the same two values.
	custom := &lucidtest.FakeDeliverer{}
	cr, _ := newRunner(t, &fakeMeasurements{events: readings()}, custom)
	cr.cfg.Template = writeTemplate(t, "Scale time.\n\nLast one: **{{last_weight}}** ({{last_date}})\nReply with the number.\n")
	_, err = cr.Fire(context.Background(), weighMark())
	require.NoError(t, err)
	require.Len(t, custom.Sends, 1)
	assert.Equal(t, "Scale time.\n\nLast one: **170.2 lb** (Jan 2)\nReply with the number.", custom.Sends[0].Text)
}

// TestWeighInFire_NoReadingDropsLine: with no weight reading — none logged, or
// every one voided — both placeholders render empty, the line holding them is
// dropped, and the weigh-in still sends with no alert (Nd-6).
func TestWeighInFire_NoReadingDropsLine(t *testing.T) {
	for name, events := range map[string][]observations.Event{
		"none logged": nil,
		"all voided": append(readings(),
			measVoid("obs_2026_01_02_002", "2026-01-02", "obs_2026_01_02_001"),
			measVoid("obs_2026_01_02_003", "2026-01-02", "obs_2026_01_01_001"),
		),
	} {
		t.Run(name, func(t *testing.T) {
			del := &lucidtest.FakeDeliverer{}
			r, store := newRunner(t, &fakeMeasurements{events: events}, del)

			out, err := r.Fire(context.Background(), weighMark())
			require.NoError(t, err)
			assert.True(t, out.Delivered, "no reading is not a failure")
			require.Len(t, del.Sends, 1)
			assert.Equal(t, defaultNoReading, del.Sends[0].Text)
			assert.NotContains(t, del.Sends[0].Text, "Last reading")
			assert.Empty(t, del.Alerts, "no reading raises no alert")
			_, ok := readReceipt(t, store)
			assert.True(t, ok, "the weigh-in receipt is written on delivery")
		})
	}

	t.Run("voided latest shows the one before", func(t *testing.T) {
		del := &lucidtest.FakeDeliverer{}
		r, _ := newRunner(t, &fakeMeasurements{events: append(readings(),
			measVoid("obs_2026_01_03_001", "2026-01-03", "obs_2026_01_02_001"),
		)}, del)
		_, err := r.Fire(context.Background(), weighMark())
		require.NoError(t, err)
		require.Len(t, del.Sends, 1)
		assert.Contains(t, del.Sends[0].Text, "Last reading: 168.9 lb (Jan 1)")
		assert.NotContains(t, del.Sends[0].Text, "170.2")
	})
}

// TestWeighInFire_PostsOnlyToUserChannel: across every path — a delivery, a
// stale skip, a failed send, a failed read-back, an unreadable measurement
// store, a refused template — the node touches only the user channel, alerts
// included.
func TestWeighInFire_PostsOnlyToUserChannel(t *testing.T) {
	cases := map[string]struct {
		del *lucidtest.FakeDeliverer
		m   *fakeMeasurements
		at  time.Time
	}{
		"on time":             {&lucidtest.FakeDeliverer{}, &fakeMeasurements{events: readings()}, weighMark()},
		"past the cut-off":    {&lucidtest.FakeDeliverer{}, &fakeMeasurements{events: readings()}, weighMark().Add(7 * time.Hour)},
		"send fails":          {&lucidtest.FakeDeliverer{SendErr: errors.New("discord 503")}, &fakeMeasurements{events: readings()}, weighMark()},
		"read-back fails":     {&lucidtest.FakeDeliverer{VerifyErr: errors.New("discord 503")}, &fakeMeasurements{events: readings()}, weighMark()},
		"measurements unread": {&lucidtest.FakeDeliverer{}, &fakeMeasurements{err: errors.New("observations unreadable")}, weighMark()},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r, _ := newRunner(t, tc.m, tc.del)
			_, _ = r.Fire(context.Background(), tc.at)
			for _, s := range tc.del.Sends {
				assert.Equal(t, engine.ChannelUser, s.Channel)
			}
			for _, a := range tc.del.Alerts {
				assert.Equal(t, engine.ChannelUser, a.Channel)
			}
		})
	}
}

// --- Fire: idempotency -----------------------------------------------------------

// TestWeighInFire_IdempotentSameDay: a second fire for the same occurrence,
// whose receipt's message still reads back, is an idempotent skip — no second
// send, no alert. The next week's fire posts again, and the receipt then names
// the new date.
func TestWeighInFire_IdempotentSameDay(t *testing.T) {
	del := &lucidtest.FakeDeliverer{}
	r, store := newRunner(t, &fakeMeasurements{events: readings()}, del)

	first, err := r.Fire(context.Background(), weighMark())
	require.NoError(t, err)
	require.True(t, first.Delivered)

	again, err := r.Fire(context.Background(), weighMark().Add(2*time.Hour))
	require.NoError(t, err)
	assert.True(t, again.Skipped)
	assert.Equal(t, flynode.SkipAlreadyDelivered, again.SkipReason)
	assert.Equal(t, today, again.Date)
	assert.Equal(t, first.MessageID, again.MessageID)
	assert.Len(t, del.Sends, 1, "the retry re-uses the receipt; no second post")
	assert.Empty(t, del.Alerts)

	next, err := r.Fire(context.Background(), weighMark().AddDate(0, 0, 7))
	require.NoError(t, err)
	assert.True(t, next.Delivered, "the receipt guards only its own weigh-in")
	assert.Equal(t, "2026-01-10", next.Date)
	assert.Len(t, del.Sends, 2)
	rec, _ := readReceipt(t, store)
	assert.Equal(t, "2026-01-10", rec.Date, "the receipt now names the new weigh-in")
}

// TestWeighInFire_ReceiptMessageGone_ReDelivers: a receipt whose message is
// provably gone (a clean 404) falls through to a fresh post, so the weigh-in is
// never left silently empty.
func TestWeighInFire_ReceiptMessageGone_ReDelivers(t *testing.T) {
	del := &lucidtest.FakeDeliverer{VerifyErrFor: map[string]error{}}
	r, store := newRunner(t, &fakeMeasurements{events: readings()}, del)

	first, err := r.Fire(context.Background(), weighMark())
	require.NoError(t, err)

	del.VerifyErrFor[first.MessageID] = fmt.Errorf("404 unknown message: %w", flynode.ErrMessageAbsent)
	again, err := r.Fire(context.Background(), weighMark().Add(time.Hour))
	require.NoError(t, err)
	assert.True(t, again.Delivered)
	assert.NotEqual(t, first.MessageID, again.MessageID)
	assert.Len(t, del.Sends, 2, "a receipt whose message is gone re-delivers")
	rec, _ := readReceipt(t, store)
	assert.Equal(t, again.MessageID, rec.MessageID, "the receipt names the fresh post")
}

// TestWeighInFire_ReceiptReadBackUnknown_AlertsWithoutReposting: a receipt whose
// read-back is indeterminate (a transport blip) is neither honored nor
// re-posted — the node alerts and returns the retryable error.
func TestWeighInFire_ReceiptReadBackUnknown_AlertsWithoutReposting(t *testing.T) {
	del := &lucidtest.FakeDeliverer{VerifyErrFor: map[string]error{}}
	r, _ := newRunner(t, &fakeMeasurements{events: readings()}, del)

	first, err := r.Fire(context.Background(), weighMark())
	require.NoError(t, err)

	del.VerifyErrFor[first.MessageID] = errors.New("discord 503")
	_, err = r.Fire(context.Background(), weighMark().Add(time.Hour))
	require.Error(t, err)
	assert.Len(t, del.Sends, 1, "an unknown read-back never re-posts")
	require.Len(t, del.Alerts, 1)
	assert.Equal(t, alertGuard, del.Alerts[0].Text)
}

// --- Fire: the cut-off -------------------------------------------------------------

// TestWeighInFire_PastCutoffAlerts: past the cut-off (the mark + 6h) the node
// refuses to post a stale before-breakfast prompt — it skips, sends one calm
// alert to the user channel naming the occurrence's date and pointing at the
// dry-run verb, never reads the measurements, and writes no receipt. A catch-up
// on another day of the week, or before the week's mark, resolves to the last
// weigh-in's mark, long past its cut-off, so it never posts on the wrong day.
func TestWeighInFire_PastCutoffAlerts(t *testing.T) {
	for _, at := range []time.Duration{6 * time.Hour, 6*time.Hour + time.Minute, 12 * time.Hour} {
		t.Run(at.String(), func(t *testing.T) {
			m := &fakeMeasurements{events: readings()}
			del := &lucidtest.FakeDeliverer{}
			r, store := newRunner(t, m, del)

			out, err := r.Fire(context.Background(), weighMark().Add(at))
			require.NoError(t, err)
			assert.True(t, out.Skipped)
			assert.Equal(t, flynode.SkipPastCutoff, out.SkipReason)
			assert.Equal(t, today, out.Date)
			assert.Empty(t, del.Sends, "no stale weigh-in is posted past the cut-off")
			require.Len(t, del.Alerts, 1, "past the cut-off the user is told instead of left silent")
			assert.Equal(t, engine.ChannelUser, del.Alerts[0].Channel)
			assert.Equal(t, fmt.Sprintf(alertCutoff, today), del.Alerts[0].Text)
			assert.Contains(t, del.Alerts[0].Text, "`lucid weigh-in fire`", "the alert points at the dry-run verb")
			assert.Empty(t, m.kinds, "a stale weigh-in never reads the measurements")

			_, ok := readReceipt(t, store)
			assert.False(t, ok, "a skipped weigh-in writes no receipt")
		})
	}

	t.Run("sunday_catch_up_is_saturdays_occurrence", func(t *testing.T) {
		del := &lucidtest.FakeDeliverer{}
		r, _ := newRunner(t, &fakeMeasurements{events: readings()}, del)
		out, err := r.Fire(context.Background(), weighMark().Add(24*time.Hour)) // Sunday 09:00
		require.NoError(t, err)
		assert.Equal(t, flynode.SkipPastCutoff, out.SkipReason)
		assert.Equal(t, today, out.Date, "a Sunday catch-up resolves to Saturday's mark")
		assert.Empty(t, del.Sends, "a catch-up never posts a weigh-in on the wrong day")
	})

	t.Run("before_the_mark_is_last_weeks_occurrence", func(t *testing.T) {
		del := &lucidtest.FakeDeliverer{}
		r, _ := newRunner(t, &fakeMeasurements{events: readings()}, del)
		out, err := r.Fire(context.Background(), weighMark().Add(-time.Hour)) // Saturday 08:00
		require.NoError(t, err)
		assert.Equal(t, flynode.SkipPastCutoff, out.SkipReason)
		assert.Equal(t, "2025-12-27", out.Date, "before 09:00 the occurrence is last Saturday's mark")
		assert.Empty(t, del.Sends, "a fire before the mark never posts this week's weigh-in early")
		require.Len(t, del.Alerts, 1)
		assert.Equal(t, fmt.Sprintf(alertCutoff, "2025-12-27"), del.Alerts[0].Text)
	})
}

// --- Fire: never silent -------------------------------------------------------------

// TestWeighInFire_TemplateErrorAlertsNoSend: a template that cannot be read, is
// refused, or renders empty sends nothing — the template alert to the user
// channel, an error naming the key for the supervised log, and no receipt
// (Nd-4, Nd-5). The alert never quotes the file.
func TestWeighInFire_TemplateErrorAlertsNoSend(t *testing.T) {
	cases := map[string]struct {
		path   func(t *testing.T) string
		events []observations.Event
		want   string
	}{
		"unknown placeholder": {
			path:   func(t *testing.T) string { return writeTemplate(t, "Weigh in.\nToday: {{weight_today}}\n") },
			events: readings(),
			want:   "unknown-placeholder",
		},
		"missing file": {
			path:   func(t *testing.T) string { return filepath.Join(t.TempDir(), "absent.md") },
			events: readings(),
			want:   "unreadable",
		},
		"renders empty with no reading": {
			path: func(t *testing.T) string { return writeTemplate(t, "{{last_weight}} ({{last_date}})\n") },
			want: "empty",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			del := &lucidtest.FakeDeliverer{}
			r, store := newRunner(t, &fakeMeasurements{events: tc.events}, del)
			path := tc.path(t)
			r.cfg.Template = path

			_, err := r.Fire(context.Background(), weighMark())
			require.Error(t, err)
			assert.Contains(t, err.Error(), "weigh_in.template", "the error names the key for the daemon log")
			assert.Contains(t, err.Error(), tc.want)
			assert.Empty(t, del.Sends, "an unusable template sends nothing")
			require.Len(t, del.Alerts, 1)
			assert.Equal(t, alertTemplate, del.Alerts[0].Text)
			assert.Equal(t, engine.ChannelUser, del.Alerts[0].Channel)
			assert.NotContains(t, del.Alerts[0].Text, path, "the alert never quotes the file")
			_, ok := readReceipt(t, store)
			assert.False(t, ok)

			_, err = weighInWorker{r: r, clock: clock.NewFixedClock(weighMark())}.Work(ctxAt(weighMark()), nil)
			require.Error(t, err, "the job returns the error into the supervised log")
		})
	}
}

// TestWeighInFire_ReadErrorAlertsNoSend: a measurement read that fails sends
// nothing — the read alert (not the template alert), an error, and no receipt
// (Nd-7). A runner with no reader at all is the same read failure.
func TestWeighInFire_ReadErrorAlertsNoSend(t *testing.T) {
	del := &lucidtest.FakeDeliverer{}
	r, store := newRunner(t, &fakeMeasurements{err: errors.New("observations unreadable")}, del)

	_, err := r.Fire(context.Background(), weighMark())
	require.ErrorContains(t, err, "observations unreadable")
	require.ErrorIs(t, err, errReadMeasurements)
	assert.Empty(t, del.Sends)
	require.Len(t, del.Alerts, 1)
	assert.Equal(t, alertRead, del.Alerts[0].Text)
	_, ok := readReceipt(t, store)
	assert.False(t, ok)

	nilDel := &lucidtest.FakeDeliverer{}
	nr, _ := newRunner(t, nil, nilDel)
	_, err = nr.Fire(context.Background(), weighMark())
	require.ErrorIs(t, err, errNoMeasurements)
	require.Len(t, nilDel.Alerts, 1)
	assert.Equal(t, alertRead, nilDel.Alerts[0].Text)
}

// TestWeighInFire_SendAndVerifyErrorsAlert: a total send failure and a post that
// will not read back are each a loud failure — the matching alert, an error,
// and no receipt, so a retry posts again. A failed alert is logged, never
// masking the error.
func TestWeighInFire_SendAndVerifyErrorsAlert(t *testing.T) {
	sendDel := &lucidtest.FakeDeliverer{SendErr: errors.New("discord 503")}
	r, store := newRunner(t, &fakeMeasurements{events: readings()}, sendDel)
	_, err := r.Fire(context.Background(), weighMark())
	require.Error(t, err)
	require.Len(t, sendDel.Alerts, 1)
	assert.Equal(t, alertSend, sendDel.Alerts[0].Text)
	_, ok := readReceipt(t, store)
	assert.False(t, ok, "a failed send writes no receipt")

	var buf bytes.Buffer
	sendDel.AlertErr = errors.New("alert channel down")
	r.log = slog.New(slog.NewJSONHandler(&buf, nil))
	_, err = r.Fire(context.Background(), weighMark())
	require.ErrorContains(t, err, "discord 503")
	assert.Contains(t, buf.String(), "alert send failed")

	verifyDel := &lucidtest.FakeDeliverer{VerifyErr: errors.New("404 after send")}
	vr, vstore := newRunner(t, &fakeMeasurements{events: readings()}, verifyDel)
	_, err = vr.Fire(context.Background(), weighMark())
	require.Error(t, err)
	require.Len(t, verifyDel.Alerts, 1)
	assert.Equal(t, alertVerify, verifyDel.Alerts[0].Text)
	_, ok = readReceipt(t, vstore)
	assert.False(t, ok, "an unverified post writes no receipt")
}

// TestWeighInFire_MalformedMark_Errors: a Runner with a malformed time or an
// out-of-range weekday rejects the fire and the preview rather than
// mis-computing the cut-off.
func TestWeighInFire_MalformedMark_Errors(t *testing.T) {
	for _, cfg := range []config.WeighInConfig{{Weekday: 6, Time: "nope"}, {Weekday: 9, Time: "09:00"}} {
		r, _ := newRunner(t, &fakeMeasurements{events: readings()}, &lucidtest.FakeDeliverer{})
		r.cfg = cfg
		_, err := r.Fire(context.Background(), weighMark())
		require.Error(t, err)
		_, err = r.Preview(context.Background(), weighMark())
		require.Error(t, err)
	}
}

// --- Preview -------------------------------------------------------------------------

// TestWeighInPreview_NoSideEffects: the dry-run path makes the same decisions as
// a fire — the weigh-in inside the window, past-cutoff outside it, the line
// dropped with no reading — but never sends, never reads the channel, never
// writes a receipt and never alerts, even with no notifier at all. A failed read
// or an unusable template is returned as an error, without an alert.
func TestWeighInPreview_NoSideEffects(t *testing.T) {
	store := runStore(t)
	preview := func(m MeasurementReader, cfg config.WeighInConfig, at time.Time) (Outcome, error) {
		return NewRunner(Options{Store: store, Config: cfg, Measurements: m}).Preview(context.Background(), at)
	}

	out, err := preview(&fakeMeasurements{events: readings()}, config.DefaultWeighIn(), weighMark().Add(time.Hour))
	require.NoError(t, err)
	assert.False(t, out.Skipped)
	assert.False(t, out.Delivered)
	assert.Equal(t, today, out.Date)
	assert.Equal(t, defaultText, out.Text)

	out, err = preview(&fakeMeasurements{events: readings()}, config.DefaultWeighIn(), weighMark().Add(6*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, flynode.SkipPastCutoff, out.SkipReason)
	assert.Empty(t, out.Text)

	out, err = preview(&fakeMeasurements{}, config.DefaultWeighIn(), weighMark())
	require.NoError(t, err)
	assert.Equal(t, defaultNoReading, out.Text)

	_, ok := readReceipt(t, store)
	assert.False(t, ok, "a preview writes no receipt")

	del := &lucidtest.FakeDeliverer{}
	r := &Runner{measurements: &fakeMeasurements{err: errors.New("observations unreadable")}, deliver: del, store: store, cfg: config.DefaultWeighIn()}
	_, err = r.Preview(context.Background(), weighMark())
	require.ErrorContains(t, err, "observations unreadable")

	r = &Runner{
		measurements: &fakeMeasurements{events: readings()}, deliver: del, store: store,
		cfg: config.WeighInConfig{Weekday: 6, Time: "09:00", Template: writeTemplate(t, "{{weight_today}}\n")},
	}
	_, err = r.Preview(context.Background(), weighMark())
	require.ErrorContains(t, err, "weigh_in.template")

	assert.Empty(t, del.Alerts, "a dry run never alerts")
	assert.Empty(t, del.Sends)
	assert.Empty(t, del.Verifies)
}

// calmDeny is a local copy of the nudge ethos deny-list: no alert may speak of
// lateness, misses, or failure as a judgment, or count how long anything has
// gone undone.
var calmDeny = regexp.MustCompile(`(?i)\b(overdue|late|behind|missed|failed|neglect|streak|score|forgot)s?\b|%|days ago|should have`)

// TestWeighInAlertCopy_IsCalm: every alert the node can send reads calmly, names
// who is speaking, and the ones that can be acted on point at the dry-run verb.
func TestWeighInAlertCopy_IsCalm(t *testing.T) {
	for _, a := range []string{
		fmt.Sprintf(alertCutoff, today), alertTemplate, alertRead, alertSend, alertVerify, alertGuard, alertReceipt,
	} {
		assert.Empty(t, calmDeny.FindAllString(a, -1), "alert copy: %q", a)
		assert.True(t, strings.HasPrefix(a, "Lucid "), "alerts name who is speaking: %q", a)
	}
	for _, a := range []string{alertCutoff, alertTemplate, alertRead, alertSend} {
		assert.Contains(t, a, "`lucid weigh-in fire` shows what it would say.")
	}
}

// --- Node wiring: end-to-end through the flywheel machinery -----------------------------

// rig is a flywheel runtime over an isolated Ledger and a throwaway job DB:
// the scheduler and a runner share one registry.
type rig struct {
	db     flywheel.Executor
	store  *storage.Adapter
	del    *lucidtest.FakeDeliverer
	sched  *flywheel.Scheduler
	runner *flywheel.Runner
}

func newRig(t *testing.T, clk clock.Clock, m MeasurementReader) *rig {
	t.Helper()
	store := runStore(t)
	db := newJobDB(t)
	del := &lucidtest.FakeDeliverer{}
	r := &Runner{measurements: m, deliver: del, store: store, cfg: config.DefaultWeighIn()}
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
	return &rig{db: db, store: store, del: del, sched: sched, runner: runner}
}

// TestWeighInRun_PeriodicFiresAndDelivers: a periodic declared before the mark
// enqueues once at the mark and the runner posts the weigh-in to the user
// channel; a further tick that day enqueues nothing.
func TestWeighInRun_PeriodicFiresAndDelivers(t *testing.T) {
	now := weighMark().Add(5 * time.Minute)
	g := newRig(t, clock.NewFixedClock(now), &fakeMeasurements{events: readings()})
	require.NoError(t, upsertWeeklyPeriodic(ctxAt(weighMark().Add(-time.Hour)), g.db, config.DefaultWeighIn()))

	n, err := g.sched.Tick(ctxAt(now))
	require.NoError(t, err)
	require.Equal(t, 1, n, "the due weekly periodic enqueues once")
	require.NoError(t, g.runner.RunUntilIdle(ctxAt(now)))

	require.Len(t, g.del.Sends, 1)
	assert.Equal(t, engine.ChannelUser, g.del.Sends[0].Channel)
	assert.Equal(t, defaultText, g.del.Sends[0].Text)
	rec, ok := readReceipt(t, g.store)
	require.True(t, ok)
	assert.Equal(t, today, rec.Date)

	n, err = g.sched.Tick(ctxAt(now.Add(5 * time.Minute)))
	require.NoError(t, err)
	assert.Zero(t, n, "nothing more is enqueued until next week's mark")
}

// TestWeighInRun_FreshPeriodicNeverFiresOnTheSpot: turning the weigh-in on after
// the week's mark never posts on the spot — a freshly declared periodic is
// seeded at its next mark, next week, so the cutover can never double a
// weigh-in the old sender already posted.
func TestWeighInRun_FreshPeriodicNeverFiresOnTheSpot(t *testing.T) {
	now := weighMark().Add(2 * time.Hour) // 11:00, inside this week's window
	g := newRig(t, clock.NewFixedClock(now), &fakeMeasurements{events: readings()})
	require.NoError(t, upsertWeeklyPeriodic(ctxAt(now), g.db, config.DefaultWeighIn()))

	n, err := g.sched.Tick(ctxAt(now))
	require.NoError(t, err)
	assert.Zero(t, n, "a fresh periodic waits for its next mark")
	require.NoError(t, g.runner.RunUntilIdle(ctxAt(now)))
	assert.Empty(t, g.del.Sends)

	views, err := flywheel.ListPeriodics(ctxAt(now), g.db)
	require.NoError(t, err)
	require.Len(t, views, 1)
	require.NotNil(t, views[0].NextRunAt)
	assert.True(t, views[0].NextRunAt.After(now), "the next run is after now")
}

// --- Run: production wiring --------------------------------------------------------------

// TestWeighInRun_ReconcilesThenDrainsCleanly exercises the production Run
// wiring: DB open/migrate, engine scaffold, periodic reconcile, node build/run,
// then a cancel drains it to a clean nil. Missing dependencies are refused.
func TestWeighInRun_ReconcilesThenDrainsCleanly(t *testing.T) {
	store := runStore(t)
	dbPath := filepath.Join(t.TempDir(), "weigh-in.db")

	require.ErrorIs(t, Run(context.Background(), Options{}), errNoStore)
	require.ErrorIs(t, Run(context.Background(), Options{Store: store}), errNoNotifier)
	require.ErrorIs(t, Run(context.Background(), Options{Store: store, Notifier: &lucidtest.FakeDeliverer{}}), errNoMeasurements)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, Options{
			Store:        store,
			Config:       config.WeighInConfig{Enabled: true, Weekday: 6, Time: "09:00"},
			Measurements: &fakeMeasurements{},
			Notifier:     &lucidtest.FakeDeliverer{},
			DBPath:       dbPath,
		})
	}()

	require.Eventually(t, func() bool {
		db, sqlDB, oerr := lucidtest.OpenJobDB(dbPath)
		if oerr != nil {
			return false
		}
		defer func() { _ = sqlDB.Close() }()
		views, lerr := flywheel.ListPeriodics(context.Background(), db)
		return lerr == nil && len(views) == 1 && views[0].Slug == slugWeighIn && views[0].Cron == "0 9 * * 6"
	}, 5*time.Second, 25*time.Millisecond, "Run reconciles the weekly periodic")

	cancel()
	select {
	case rerr := <-done:
		require.NoError(t, rerr, "a canceled node drains cleanly")
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancellation")
	}
}

// TestWeighInDefaultDBPath: an explicit path wins, then the env override, then
// weigh-in.db under the user-config dir — never another node's.
func TestWeighInDefaultDBPath(t *testing.T) {
	got, err := DefaultDBPath("/tmp/explicit.db")
	require.NoError(t, err)
	assert.Equal(t, "/tmp/explicit.db", got)

	t.Setenv(envWeighInDB, "/tmp/from-env.db")
	got, err = DefaultDBPath("")
	require.NoError(t, err)
	assert.Equal(t, "/tmp/from-env.db", got)

	t.Setenv(envWeighInDB, "")
	got, err = DefaultDBPath("")
	require.NoError(t, err)
	assert.Equal(t, "weigh-in.db", filepath.Base(got))
}
