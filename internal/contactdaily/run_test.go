package contactdaily

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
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
	"github.com/mrz1836/lucid/internal/contact"
	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/flynode"
	"github.com/mrz1836/lucid/internal/lucidtest"
	"github.com/mrz1836/lucid/internal/storage"
)

// --- test doubles -----------------------------------------------------------

// fakeDue is a scripted DueReader: it returns a fixed view (or an error) and
// records every call, so a test can assert the node reads the full view (never
// the wrap) at the moment it fires.
type fakeDue struct {
	view  contact.DueView
	err   error
	calls int
	wraps []bool
	nows  []time.Time
}

func (f *fakeDue) ContactDue(now time.Time, wrap bool) (contact.DueView, error) {
	f.calls++
	f.wraps = append(f.wraps, wrap)
	f.nows = append(f.nows, now)
	if f.err != nil {
		return contact.DueView{}, f.err
	}
	return f.view, nil
}

// The daily note delivers text, so its tests drive the shared
// lucidtest.FakeDeliverer (SendReturningID / VerifyPresent / Send): Sends holds
// the notes, Alerts the alerts, Verifies every read-back id.

// --- fixtures ---------------------------------------------------------------

// dailyMark is the default 07:30 mark on Wednesday 2026-11-04.
func dailyMark() time.Time { return time.Date(2026, 11, 4, 7, 30, 0, 0, time.UTC) }

const today = "2026-11-04"

// sampleView is a synthetic day with a birthday today, a birthday later this
// week, one person due this week, one still open from before, and one coming up
// next week.
func sampleView() contact.DueView {
	return contact.DueView{
		Day: today, Week: "2026-W45", WeekStart: "2026-11-02", WeekEnd: "2026-11-08",
		DueThisWeek: []contact.DueRow{{
			PersonKey: "person_s-rivera", DisplayName: "Sam Rivera", Cadence: "4w", CadenceDays: 28,
			Human: "every 4 weeks", LastContact: "2026-09-28", WindowCloses: "2026-11-05",
		}},
		StillOpen: []contact.DueRow{{
			PersonKey: "person_a-kim", DisplayName: "Alex Kim", Cadence: "2w", CadenceDays: 14,
			Human: "every 2 weeks", WindowCloses: "2026-10-28",
		}},
		ComingUp: []contact.DueRow{{
			PersonKey: "person_c-park", DisplayName: "Casey Park", Cadence: "3w", CadenceDays: 21,
			Human: "every 3 weeks", LastContact: "2026-10-20", WindowCloses: "2026-11-10",
		}},
		Birthdays: []contact.BirthdayRow{
			{PersonKey: "person_j-lee", DisplayName: "Jordan Lee", Date: today},
			{PersonKey: "person_r-moss", DisplayName: "Riley Moss", Date: "2026-11-06"},
		},
	}
}

// sampleNote is sampleView's note, exactly as the usage doc's daily-note
// section lays it out: today's birthday, then still open, then due.
const sampleNote = `🎂 Birthday today: Jordan Lee — a good day to reach out.

**Still open from before**
- Alex Kim (every 2 weeks), not logged yet

**Due this week**
- Sam Rivera (every 4 weeks), last caught up Sep 28`

// emptyView is a day with nothing to post: someone coming up next week and a
// birthday later this week only.
func emptyView() contact.DueView {
	v := sampleView()
	v.DueThisWeek, v.StillOpen = []contact.DueRow{}, []contact.DueRow{}
	v.Birthdays = []contact.BirthdayRow{{PersonKey: "person_r-moss", DisplayName: "Riley Moss", Date: "2026-11-06"}}
	return v
}

// runStore builds a scaffolded, isolated Ledger for the daily receipt.
func runStore(t *testing.T) *storage.Adapter {
	t.Helper()
	_, store := lucidtest.Ledger(t, lucidtest.NestedHome(), lucidtest.WithEngine())
	return store
}

// newRunner wires a Runner over a scripted due reader + deliverer and a real
// store on the default 07:30 mark, all-clear off.
func newRunner(t *testing.T, due DueReader, del Deliverer) (*Runner, *storage.Adapter) {
	t.Helper()
	store := runStore(t)
	return &Runner{due: due, deliver: del, store: store, markHM: config.DefaultContactDailyTime}, store
}

// ctxAt returns a context carrying a fixed clock at t.
func ctxAt(t time.Time) context.Context {
	return clock.WithClock(context.Background(), clock.NewFixedClock(t))
}

// newJobDB opens and migrates a throwaway job DB.
func newJobDB(t *testing.T) flywheel.Executor {
	t.Helper()
	db, _ := lucidtest.JobDB(t, flynode.JobDBDSN(filepath.Join(t.TempDir(), "contact-daily.db")))
	require.NoError(t, flywheel.Migrate(t.Context(), db))
	return db
}

// --- the periodic -------------------------------------------------------------

// TestContactDailyPeriodic: reconciling the default block registers exactly one
// daily periodic — 07:30 every day, active on the node's own queue — and a
// moved mark builds its own daily cron and moves the one periodic in place.
func TestContactDailyPeriodic(t *testing.T) {
	cron, err := dailyCron(config.DefaultContactDaily().Time)
	require.NoError(t, err)
	assert.Equal(t, "30 7 * * *", cron, "the default mark is 07:30 every day")

	cron, err = dailyCron("10:15")
	require.NoError(t, err)
	assert.Equal(t, "15 10 * * *", cron)

	for _, bad := range []string{"", "24:00", "7:60", "nope"} {
		_, err = dailyCron(bad)
		require.Error(t, err, bad)
	}

	db := newJobDB(t)
	ctx := ctxAt(dailyMark().Add(-time.Hour))
	require.NoError(t, upsertDailyPeriodic(ctx, db, config.DefaultContactDaily()))
	require.NoError(t, upsertDailyPeriodic(ctx, db, config.DefaultContactDaily()), "a restart reconcile is idempotent")

	views, err := flywheel.ListPeriodics(ctx, db)
	require.NoError(t, err)
	require.Len(t, views, 1, "exactly one daily periodic, never a duplicate")
	assert.Equal(t, "lucid-contact-daily", views[0].Slug)
	assert.Equal(t, kindDaily, views[0].Kind)
	assert.Equal(t, "30 7 * * *", views[0].Cron)
	assert.Equal(t, queueName, views[0].Queue)
	assert.True(t, views[0].Active)

	require.NoError(t, upsertDailyPeriodic(ctx, db, config.ContactDailyConfig{Enabled: true, Time: "10:15"}))
	views, err = flywheel.ListPeriodics(ctx, db)
	require.NoError(t, err)
	require.Len(t, views, 1)
	assert.Equal(t, "15 10 * * *", views[0].Cron, "a moved mark updates the one periodic")

	require.Error(t, upsertDailyPeriodic(ctx, db, config.ContactDailyConfig{Enabled: true, Time: "25:00"}),
		"a malformed mark is rejected at reconcile rather than scheduled")
}

// --- Fire: on-time delivery + receipt ----------------------------------------

// TestContactDailyFire_DeliversWithReceipt: a fire at the daily mark reads the
// full due view (never the wrap) at that moment, posts the fixed note to the
// user channel, reads it back, and persists a verified receipt keyed on the
// occurrence's logical date. A fire later inside the window posts the same
// text.
func TestContactDailyFire_DeliversWithReceipt(t *testing.T) {
	due := &fakeDue{view: sampleView()}
	del := &lucidtest.FakeDeliverer{}
	r, store := newRunner(t, due, del)

	out, err := r.Fire(context.Background(), dailyMark())
	require.NoError(t, err)

	assert.True(t, out.Delivered)
	assert.False(t, out.Skipped)
	assert.Equal(t, today, out.Date)
	assert.Equal(t, engine.ChannelUser, out.Channel)
	assert.Equal(t, sampleNote, out.Text)
	require.Len(t, del.Sends, 1)
	assert.Equal(t, engine.ChannelUser, del.Sends[0].Channel)
	assert.Equal(t, sampleNote, del.Sends[0].Text, "the note is the fixed template, byte for byte")
	assert.NotContains(t, del.Sends[0].Text, "Casey Park", "coming up next week never shows")
	assert.NotContains(t, del.Sends[0].Text, "Riley Moss", "a birthday later this week is left to the Monday post")
	assert.Equal(t, []string{out.MessageID}, del.Verifies, "the delivered id is read back")
	assert.Empty(t, del.Alerts, "a clean delivery raises no alert")
	assert.Equal(t, []bool{false}, due.wraps, "the note reads the full view, not the wrap")
	assert.Equal(t, []time.Time{dailyMark()}, due.nows, "the view is read for the moment of the fire")

	rec, ok, err := store.ReadContactDailyReceipt()
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, storage.ContactDailyReceipt{
		Date: today, MessageID: out.MessageID, ChannelID: engine.ChannelUser, Verified: true,
		DeliveredAt: dailyMark().Format(time.RFC3339),
	}, rec)

	// A host asleep at the mark still gets the note inside the 6-hour window.
	late := &lucidtest.FakeDeliverer{}
	lr, lstore := newRunner(t, &fakeDue{view: sampleView()}, late)
	lout, err := lr.Fire(context.Background(), dailyMark().Add(5*time.Hour+59*time.Minute))
	require.NoError(t, err)
	assert.True(t, lout.Delivered)
	assert.Equal(t, today, lout.Date, "a late fire belongs to the morning it was scheduled for")
	require.Len(t, late.Sends, 1)
	assert.Equal(t, sampleNote, late.Sends[0].Text, "no late note: it sends as written")
	assert.Empty(t, late.Alerts)
	rec, ok, err = lstore.ReadContactDailyReceipt()
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, today, rec.Date)
}

// TestContactDailyFire_PostsOnlyToUserChannel: across every path — a delivery,
// a stale skip, a failed send, a failed read-back, an unreadable due view, an
// empty day — the node touches only the user channel, alerts included.
func TestContactDailyFire_PostsOnlyToUserChannel(t *testing.T) {
	cases := map[string]struct {
		del *lucidtest.FakeDeliverer
		due *fakeDue
		at  time.Time
	}{
		"on time":          {&lucidtest.FakeDeliverer{}, &fakeDue{view: sampleView()}, dailyMark()},
		"past the cut-off": {&lucidtest.FakeDeliverer{}, &fakeDue{view: sampleView()}, dailyMark().Add(7 * time.Hour)},
		"send fails":       {&lucidtest.FakeDeliverer{SendErr: errors.New("discord 503")}, &fakeDue{view: sampleView()}, dailyMark()},
		"read-back fails":  {&lucidtest.FakeDeliverer{VerifyErr: errors.New("discord 503")}, &fakeDue{view: sampleView()}, dailyMark()},
		"due view unread":  {&lucidtest.FakeDeliverer{}, &fakeDue{err: errors.New("people tree unreadable")}, dailyMark()},
		"nothing to post":  {&lucidtest.FakeDeliverer{}, &fakeDue{view: emptyView()}, dailyMark()},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r, _ := newRunner(t, tc.due, tc.del)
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

// TestContactDailyFire_IdempotentSameDay: a second fire for the same occurrence,
// whose receipt's message still reads back, is an idempotent skip — no second
// send, no alert. The next day's fire posts again, and the receipt then names
// the new day.
func TestContactDailyFire_IdempotentSameDay(t *testing.T) {
	del := &lucidtest.FakeDeliverer{}
	r, store := newRunner(t, &fakeDue{view: sampleView()}, del)

	first, err := r.Fire(context.Background(), dailyMark())
	require.NoError(t, err)
	require.True(t, first.Delivered)

	again, err := r.Fire(context.Background(), dailyMark().Add(2*time.Hour))
	require.NoError(t, err)
	assert.True(t, again.Skipped)
	assert.Equal(t, flynode.SkipAlreadyDelivered, again.SkipReason)
	assert.Equal(t, today, again.Date)
	assert.Equal(t, first.MessageID, again.MessageID)
	assert.Len(t, del.Sends, 1, "the retry re-uses the receipt; no second post")
	assert.Empty(t, del.Alerts)

	next, err := r.Fire(context.Background(), dailyMark().AddDate(0, 0, 1))
	require.NoError(t, err)
	assert.True(t, next.Delivered, "the receipt guards only its own day")
	assert.Equal(t, "2026-11-05", next.Date)
	assert.Len(t, del.Sends, 2)
	rec, _, err := store.ReadContactDailyReceipt()
	require.NoError(t, err)
	assert.Equal(t, "2026-11-05", rec.Date, "the receipt now names the new day")
}

// TestContactDailyFire_ReceiptMessageGone_ReDelivers: a receipt whose message
// is provably gone (a clean 404) falls through to a fresh post, so the day is
// never left silently empty.
func TestContactDailyFire_ReceiptMessageGone_ReDelivers(t *testing.T) {
	del := &lucidtest.FakeDeliverer{VerifyErrFor: map[string]error{}}
	r, store := newRunner(t, &fakeDue{view: sampleView()}, del)

	first, err := r.Fire(context.Background(), dailyMark())
	require.NoError(t, err)

	del.VerifyErrFor[first.MessageID] = fmt.Errorf("404 unknown message: %w", flynode.ErrMessageAbsent)
	again, err := r.Fire(context.Background(), dailyMark().Add(time.Hour))
	require.NoError(t, err)
	assert.True(t, again.Delivered)
	assert.NotEqual(t, first.MessageID, again.MessageID)
	assert.Len(t, del.Sends, 2, "a receipt whose message is gone re-delivers")

	rec, _, err := store.ReadContactDailyReceipt()
	require.NoError(t, err)
	assert.Equal(t, again.MessageID, rec.MessageID, "the receipt names the fresh post")
}

// TestContactDailyFire_ReceiptReadBackUnknown_AlertsWithoutReposting: a receipt
// whose read-back is indeterminate (a transport blip) is neither honored nor
// re-posted — the node alerts and returns the retryable error.
func TestContactDailyFire_ReceiptReadBackUnknown_AlertsWithoutReposting(t *testing.T) {
	del := &lucidtest.FakeDeliverer{VerifyErrFor: map[string]error{}}
	r, _ := newRunner(t, &fakeDue{view: sampleView()}, del)

	first, err := r.Fire(context.Background(), dailyMark())
	require.NoError(t, err)

	del.VerifyErrFor[first.MessageID] = errors.New("discord 503")
	_, err = r.Fire(context.Background(), dailyMark().Add(time.Hour))
	require.Error(t, err)
	assert.Len(t, del.Sends, 1, "an unknown read-back never re-posts")
	require.Len(t, del.Alerts, 1)
	assert.Equal(t, alertGuard, del.Alerts[0].Text)
}

// --- Fire: the cut-off -------------------------------------------------------------

// TestContactDailyFire_PastCutoffAlerts: past the cut-off (the mark + 6h) the
// node refuses to post a stale morning note — it skips, sends one calm alert to
// the user channel naming the occurrence's date and pointing at the dry-run
// verb, and writes no receipt. A fire before the day's mark resolves to the
// previous day's occurrence, long past its cut-off.
func TestContactDailyFire_PastCutoffAlerts(t *testing.T) {
	for _, at := range []time.Duration{6 * time.Hour, 6*time.Hour + time.Minute, 12 * time.Hour} {
		t.Run(at.String(), func(t *testing.T) {
			del := &lucidtest.FakeDeliverer{}
			r, store := newRunner(t, &fakeDue{view: sampleView()}, del)

			out, err := r.Fire(context.Background(), dailyMark().Add(at))
			require.NoError(t, err)
			assert.True(t, out.Skipped)
			assert.Equal(t, flynode.SkipPastCutoff, out.SkipReason)
			assert.Equal(t, today, out.Date)
			assert.Empty(t, del.Sends, "no stale note is posted past the cut-off")
			require.Len(t, del.Alerts, 1, "past the cut-off the user is told instead of left silent")
			assert.Equal(t, engine.ChannelUser, del.Alerts[0].Channel)
			assert.Equal(t, fmt.Sprintf(alertCutoff, today), del.Alerts[0].Text)
			assert.Contains(t, del.Alerts[0].Text, "`lucid contact daily`", "the alert points at the dry-run verb")

			_, ok, err := store.ReadContactDailyReceipt()
			require.NoError(t, err)
			assert.False(t, ok, "a skipped day writes no receipt")
		})
	}

	t.Run("before_the_mark_is_yesterdays_occurrence", func(t *testing.T) {
		del := &lucidtest.FakeDeliverer{}
		r, _ := newRunner(t, &fakeDue{view: sampleView()}, del)
		out, err := r.Fire(context.Background(), dailyMark().Add(-time.Hour)) // 06:30
		require.NoError(t, err)
		assert.Equal(t, flynode.SkipPastCutoff, out.SkipReason)
		assert.Equal(t, "2026-11-03", out.Date, "before 07:30 the occurrence is yesterday's mark")
		assert.Empty(t, del.Sends, "a fire before the mark never posts today's note early")
		require.Len(t, del.Alerts, 1)
		assert.Equal(t, fmt.Sprintf(alertCutoff, "2026-11-03"), del.Alerts[0].Text)
	})
}

// --- Fire: the empty day ------------------------------------------------------------

// TestContactDailyFire_NothingDueSkips: with no birthday today, both lists
// empty and the all-clear line off, the node returns before the send path — no
// send, no alert, no receipt, even past the cut-off (there was nothing to post)
// — and the job run records the nothing-due marker and one info line.
func TestContactDailyFire_NothingDueSkips(t *testing.T) {
	due := &fakeDue{view: emptyView()}
	del := &lucidtest.FakeDeliverer{}
	r, store := newRunner(t, due, del)

	out, err := r.Fire(context.Background(), dailyMark())
	require.NoError(t, err)
	assert.True(t, out.Skipped)
	assert.Equal(t, SkipNothingDue, out.SkipReason)
	assert.Equal(t, today, out.Date)
	assert.False(t, out.Delivered)
	assert.Empty(t, del.Sends, "an empty day posts nothing")
	assert.Empty(t, del.Alerts, "an empty day is designed silence, not an alert")
	assert.Empty(t, del.Verifies, "the channel is never read")
	_, ok, err := store.ReadContactDailyReceipt()
	require.NoError(t, err)
	assert.False(t, ok, "an empty day writes no receipt")

	out, err = r.Fire(context.Background(), dailyMark().Add(8*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, SkipNothingDue, out.SkipReason, "past the cut-off an empty day is still silent")
	assert.Empty(t, del.Alerts)

	var buf bytes.Buffer
	r.log = slog.New(slog.NewJSONHandler(&buf, nil))
	res, err := dailyWorker{r: r, clock: clock.NewFixedClock(dailyMark())}.Work(ctxAt(dailyMark()), nil)
	require.NoError(t, err)
	b, err := json.Marshal(res.Output)
	require.NoError(t, err)
	assert.JSONEq(t, `{"skipped": true, "skip_reason": "nothing-due", "date": "2026-11-04"}`, string(b))
	assert.Contains(t, buf.String(), `"level":"INFO"`)
	assert.Contains(t, buf.String(), `"msg":"contact daily: nothing due — no post"`)
	assert.Contains(t, buf.String(), `"date":"2026-11-04"`)

	var jobBuf bytes.Buffer
	job := &flywheel.Job[dailyArgs]{Logger: slog.New(slog.NewJSONHandler(&jobBuf, nil))}
	_, err = dailyWorker{r: r, clock: clock.NewFixedClock(dailyMark())}.Work(ctxAt(dailyMark()), job)
	require.NoError(t, err)
	assert.Contains(t, jobBuf.String(), "contact daily: nothing due — no post", "the job's own logger carries the line")
	assert.Empty(t, del.Sends)
}

// TestContactDailyFire_AllClearPosts: with the all-clear line on, the same
// empty day posts exactly the one fixed line through the normal send path —
// read back, receipt written — and the job run records no skip marker.
func TestContactDailyFire_AllClearPosts(t *testing.T) {
	del := &lucidtest.FakeDeliverer{}
	r, store := newRunner(t, &fakeDue{view: emptyView()}, del)
	r.allClear = true

	out, err := r.Fire(context.Background(), dailyMark())
	require.NoError(t, err)
	assert.True(t, out.Delivered)
	assert.Equal(t, contact.DailyAllClear, out.Text)
	require.Len(t, del.Sends, 1)
	assert.Equal(t, "Nobody on your check-in list needs you today — all clear.", del.Sends[0].Text)
	assert.Equal(t, engine.ChannelUser, del.Sends[0].Channel)
	assert.Equal(t, []string{out.MessageID}, del.Verifies)
	assert.Empty(t, del.Alerts)
	rec, ok, err := store.ReadContactDailyReceipt()
	require.NoError(t, err)
	require.True(t, ok, "an all-clear post is a delivery and writes its receipt")
	assert.Equal(t, today, rec.Date)

	// A day with something on it ignores the all-clear choice.
	busy := &lucidtest.FakeDeliverer{}
	br, _ := newRunner(t, &fakeDue{view: sampleView()}, busy)
	br.allClear = true
	_, err = br.Fire(context.Background(), dailyMark())
	require.NoError(t, err)
	require.Len(t, busy.Sends, 1)
	assert.Equal(t, sampleNote, busy.Sends[0].Text)

	// Past the cut-off the all-clear line is a post that would have gone out,
	// so the skip alerts like any other.
	stale := &lucidtest.FakeDeliverer{}
	sr, _ := newRunner(t, &fakeDue{view: emptyView()}, stale)
	sr.allClear = true
	sout, err := sr.Fire(context.Background(), dailyMark().Add(7*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, flynode.SkipPastCutoff, sout.SkipReason)
	assert.Empty(t, stale.Sends)
	require.Len(t, stale.Alerts, 1)

	res, err := dailyWorker{r: r, clock: clock.NewFixedClock(dailyMark().AddDate(0, 0, 1))}.Work(ctxAt(dailyMark()), nil)
	require.NoError(t, err)
	assert.Nil(t, res.Output, "a delivered all-clear records no skip marker")
}

// --- Fire: never silent -------------------------------------------------------------

// TestContactDailyFire_DueReadErrorAlerts: a due view that cannot be read
// alerts and errors rather than posting nothing in silence (Nd-7).
func TestContactDailyFire_DueReadErrorAlerts(t *testing.T) {
	del := &lucidtest.FakeDeliverer{}
	r, store := newRunner(t, &fakeDue{err: errors.New("people tree unreadable")}, del)

	_, err := r.Fire(context.Background(), dailyMark())
	require.ErrorContains(t, err, "people tree unreadable")
	assert.Empty(t, del.Sends)
	require.Len(t, del.Alerts, 1)
	assert.Equal(t, alertRead, del.Alerts[0].Text)
	assert.Equal(t, engine.ChannelUser, del.Alerts[0].Channel)
	_, ok, rerr := store.ReadContactDailyReceipt()
	require.NoError(t, rerr)
	assert.False(t, ok)

	_, err = dailyWorker{r: r, clock: clock.NewFixedClock(dailyMark())}.Work(ctxAt(dailyMark()), nil)
	require.Error(t, err, "the job returns the error into the supervised log")
}

// TestContactDailyFire_SendAndVerifyErrorsAlert: a total send failure and a
// post that will not read back are each a loud failure — the matching alert, an
// error, and no receipt, so a retry posts again. A failed alert is logged,
// never masking the error.
func TestContactDailyFire_SendAndVerifyErrorsAlert(t *testing.T) {
	sendDel := &lucidtest.FakeDeliverer{SendErr: errors.New("discord 503")}
	r, store := newRunner(t, &fakeDue{view: sampleView()}, sendDel)
	_, err := r.Fire(context.Background(), dailyMark())
	require.Error(t, err)
	require.Len(t, sendDel.Alerts, 1)
	assert.Equal(t, alertSend, sendDel.Alerts[0].Text)
	_, ok, rerr := store.ReadContactDailyReceipt()
	require.NoError(t, rerr)
	assert.False(t, ok, "a failed send writes no receipt")

	var buf bytes.Buffer
	sendDel.AlertErr = errors.New("alert channel down")
	r.log = slog.New(slog.NewJSONHandler(&buf, nil))
	_, err = r.Fire(context.Background(), dailyMark())
	require.ErrorContains(t, err, "discord 503")
	assert.Contains(t, buf.String(), "alert send failed")

	verifyDel := &lucidtest.FakeDeliverer{VerifyErr: errors.New("404 after send")}
	vr, vstore := newRunner(t, &fakeDue{view: sampleView()}, verifyDel)
	_, err = vr.Fire(context.Background(), dailyMark())
	require.Error(t, err)
	require.Len(t, verifyDel.Alerts, 1)
	assert.Equal(t, alertVerify, verifyDel.Alerts[0].Text)
	_, ok, rerr = vstore.ReadContactDailyReceipt()
	require.NoError(t, rerr)
	assert.False(t, ok, "an unverified post writes no receipt")
}

// TestContactDailyFire_MalformedMark_Errors: a Runner with a malformed clock
// mark rejects the fire and the preview rather than mis-computing the cut-off.
func TestContactDailyFire_MalformedMark_Errors(t *testing.T) {
	r, _ := newRunner(t, &fakeDue{view: sampleView()}, &lucidtest.FakeDeliverer{})
	r.markHM = "nope"
	_, err := r.Fire(context.Background(), dailyMark())
	require.Error(t, err)
	_, err = r.Preview(context.Background(), dailyMark())
	require.Error(t, err)
}

// --- Preview -------------------------------------------------------------------------

// TestContactDailyPreview_NoSideEffects: the dry-run path makes the same
// decisions as a fire — the note inside the window, past-cutoff outside it,
// nothing-due on an empty day — but never sends, never reads the channel, never
// writes a receipt and never alerts, even with no notifier at all. A due view
// that cannot be read is returned as an error, without an alert.
func TestContactDailyPreview_NoSideEffects(t *testing.T) {
	store := runStore(t)
	preview := func(v contact.DueView, allClear bool, at time.Time) (Outcome, error) {
		r := NewRunner(Options{Store: store, Config: config.ContactDailyConfig{Time: "07:30", AllClear: allClear}, Due: &fakeDue{view: v}})
		return r.Preview(context.Background(), at)
	}

	out, err := preview(sampleView(), false, dailyMark().Add(time.Hour))
	require.NoError(t, err)
	assert.False(t, out.Skipped)
	assert.False(t, out.Delivered)
	assert.Equal(t, today, out.Date)
	assert.Equal(t, sampleNote, out.Text)

	out, err = preview(sampleView(), false, dailyMark().Add(6*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, flynode.SkipPastCutoff, out.SkipReason)
	assert.Empty(t, out.Text)

	out, err = preview(emptyView(), false, dailyMark())
	require.NoError(t, err)
	assert.Equal(t, SkipNothingDue, out.SkipReason)

	out, err = preview(emptyView(), true, dailyMark())
	require.NoError(t, err)
	assert.Equal(t, contact.DailyAllClear, out.Text)

	_, ok, err := store.ReadContactDailyReceipt()
	require.NoError(t, err)
	assert.False(t, ok, "a preview writes no receipt")

	del := &lucidtest.FakeDeliverer{}
	r := &Runner{due: &fakeDue{err: errors.New("people tree unreadable")}, deliver: del, store: store, markHM: "07:30"}
	_, err = r.Preview(context.Background(), dailyMark())
	require.ErrorContains(t, err, "people tree unreadable")
	assert.Empty(t, del.Alerts, "a dry run never alerts")
	assert.Empty(t, del.Sends)
	assert.Empty(t, del.Verifies)
}

// calmDeny is a local copy of the contact ethos deny-list (internal/contact's
// render tests own the full one): no alert may speak of lateness, misses, or
// failure as a judgment.
var calmDeny = regexp.MustCompile(`(?i)\b(overdue|late|behind|missed|failed|neglect|streak|score|forgot)s?\b|%|days ago|should have`)

// TestContactDailyAlertCopy_IsCalm: every alert the node can send reads calmly,
// names who is speaking, and the ones that can be acted on point at the
// dry-run verb.
func TestContactDailyAlertCopy_IsCalm(t *testing.T) {
	for _, a := range []string{
		fmt.Sprintf(alertCutoff, today), alertRead, alertSend, alertVerify, alertGuard, alertReceipt,
	} {
		assert.Empty(t, calmDeny.FindAllString(a, -1), "alert copy: %q", a)
		assert.True(t, strings.HasPrefix(a, "Lucid "), "alerts name who is speaking: %q", a)
	}
	for _, a := range []string{alertCutoff, alertRead, alertSend} {
		assert.Contains(t, a, "`lucid contact daily` shows today's note any time.")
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

func newRig(t *testing.T, clk clock.Clock, due DueReader) *rig {
	t.Helper()
	store := runStore(t)
	db := newJobDB(t)
	del := &lucidtest.FakeDeliverer{}
	r := &Runner{due: due, deliver: del, store: store, markHM: config.DefaultContactDailyTime}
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

// TestContactDailyRun_PeriodicFiresAndDelivers: a periodic declared before the
// mark enqueues once at the mark and the runner posts the note to the user
// channel; a further tick that day enqueues nothing.
func TestContactDailyRun_PeriodicFiresAndDelivers(t *testing.T) {
	now := dailyMark().Add(5 * time.Minute)
	g := newRig(t, clock.NewFixedClock(now), &fakeDue{view: sampleView()})
	require.NoError(t, upsertDailyPeriodic(ctxAt(dailyMark().Add(-time.Hour)), g.db, config.DefaultContactDaily()))

	n, err := g.sched.Tick(ctxAt(now))
	require.NoError(t, err)
	require.Equal(t, 1, n, "the due daily periodic enqueues once")
	require.NoError(t, g.runner.RunUntilIdle(ctxAt(now)))

	require.Len(t, g.del.Sends, 1)
	assert.Equal(t, engine.ChannelUser, g.del.Sends[0].Channel)
	assert.Equal(t, sampleNote, g.del.Sends[0].Text)
	rec, ok, err := g.store.ReadContactDailyReceipt()
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, today, rec.Date)

	n, err = g.sched.Tick(ctxAt(now.Add(5 * time.Minute)))
	require.NoError(t, err)
	assert.Zero(t, n, "nothing more is enqueued until tomorrow's mark")
}

// TestContactDailyRun_FreshPeriodicNeverFiresOnTheSpot: turning the note on
// after the day's mark never posts on the spot — a freshly declared periodic is
// seeded at its next mark, tomorrow, so the cutover can never double a note the
// old sender already posted today.
func TestContactDailyRun_FreshPeriodicNeverFiresOnTheSpot(t *testing.T) {
	now := dailyMark().Add(2 * time.Hour) // 09:30, inside today's window
	g := newRig(t, clock.NewFixedClock(now), &fakeDue{view: sampleView()})
	require.NoError(t, upsertDailyPeriodic(ctxAt(now), g.db, config.DefaultContactDaily()))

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

// TestContactDailyRun_ReconcilesThenDrainsCleanly exercises the production Run
// wiring: DB open/migrate, engine scaffold, periodic reconcile, node build/run,
// then a cancel drains it to a clean nil. Missing dependencies are refused.
func TestContactDailyRun_ReconcilesThenDrainsCleanly(t *testing.T) {
	store := runStore(t)
	dbPath := filepath.Join(t.TempDir(), "contact-daily.db")

	require.ErrorIs(t, Run(context.Background(), Options{}), errNoStore)
	require.ErrorIs(t, Run(context.Background(), Options{Store: store}), errNoNotifier)
	require.ErrorIs(t, Run(context.Background(), Options{Store: store, Notifier: &lucidtest.FakeDeliverer{}}), errNoDue)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, Options{
			Store:    store,
			Config:   config.ContactDailyConfig{Enabled: true, Time: "07:30"},
			Due:      &fakeDue{view: emptyView()},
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
		return lerr == nil && len(views) == 1 && views[0].Slug == slugDaily && views[0].Cron == "30 7 * * *"
	}, 5*time.Second, 25*time.Millisecond, "Run reconciles the daily periodic")

	cancel()
	select {
	case rerr := <-done:
		require.NoError(t, rerr, "a canceled node drains cleanly")
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancellation")
	}
}

// TestContactDailyDefaultDBPath: an explicit path wins, then the env override,
// then contact-daily.db under the user-config dir — never the Monday post's.
func TestContactDailyDefaultDBPath(t *testing.T) {
	got, err := DefaultDBPath("/tmp/explicit.db")
	require.NoError(t, err)
	assert.Equal(t, "/tmp/explicit.db", got)

	t.Setenv(envContactDailyDB, "/tmp/from-env.db")
	got, err = DefaultDBPath("")
	require.NoError(t, err)
	assert.Equal(t, "/tmp/from-env.db", got)

	t.Setenv(envContactDailyDB, "")
	got, err = DefaultDBPath("")
	require.NoError(t, err)
	assert.Equal(t, "contact-daily.db", filepath.Base(got))
}
