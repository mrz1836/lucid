package flynode

import (
	"net/url"
	"path/filepath"
	"testing"
	"time"

	flywheel "github.com/mrz1836/go-flywheel"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// alwaysActive is the intended-active guard the re-arm error cases use: every
// slug is owned and should be running, so a parked row is always a repair
// candidate and the pass reaches the write it is meant to fail on.
func alwaysActive(string) (bool, bool) { return true, true }

// seededStorePath seeds a single parked periodic into a fresh job store on disk
// and returns its path with the seeding pool fully closed — so a test can
// reopen it however it needs (query-only, say) the way the command layer does.
// database/sql's Close is idempotent, so the cleanup's later close is a no-op.
func seededStorePath(t *testing.T, slug string, seedAt time.Time) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "job.db")
	seed, seedSQL := openTestStore(t, path)
	require.NoError(t, MigrateJobStore(t.Context(), seed))
	seedParked(t, seed, slug, seedAt)
	_ = seedSQL.Close()
	return path
}

// queryOnlyDB reopens an existing job store with writes disabled at the
// connection level (PRAGMA query_only), so a SELECT (ListPeriodics) still
// succeeds while any write (SetPeriodicActive), and any transaction, which takes
// the write lock as it begins (SkipMissedFires, ResumePeriodic), fails.
// That isolates the re-arm write failures without corrupting the store or
// depending on file-mode behavior that is a no-op as root.
func queryOnlyDB(t *testing.T, path string) flywheel.Executor {
	t.Helper()
	u := url.URL{Scheme: "file", Path: path}
	q := url.Values{}
	q.Set("_pragma", "query_only(1)")
	u.RawQuery = q.Encode()
	db, _ := openTestStore(t, u.String())
	return db
}

// TestReconcile_ListPeriodicsError_IsTagged: when the store cannot even be
// listed (here, the pool is closed under it), the pass fails loudly with the
// caller's package tag rather than silently reporting a clean scan.
func TestReconcile_ListPeriodicsError_IsTagged(t *testing.T) {
	t.Parallel()
	now := reconcileNow()
	db, sqlDB := newSeamDB(t)
	seedParked(t, db, "seam-periodic", now.Add(-24*time.Hour))
	_ = sqlDB.Close() // the list below now runs against a closed pool

	_, err := Reconcile(ctxAt(now), db, ReconcileOptions{Pkg: "seam", Intended: alwaysActive})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "seam: list periodics")
}

// TestReconcile_RearmWriteError_IsPropagated: the default re-arm flips the
// active flag with a single write; when that write cannot land the pass returns
// the tagged error rather than reporting a repair that never happened.
func TestReconcile_RearmWriteError_IsPropagated(t *testing.T) {
	t.Parallel()
	now := reconcileNow()
	path := seededStorePath(t, "seam-periodic", now.Add(-24*time.Hour))
	db := queryOnlyDB(t, path)

	_, err := Reconcile(ctxAt(now), db, ReconcileOptions{Pkg: "seam", Intended: alwaysActive})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "seam: re-arm periodic")
}

// TestReconcile_NoFireSkipError_IsPropagated: the NoFire re-arm moves the cursor
// first; a store that rejects the write surfaces the tagged error, and the
// periodic is left switched off rather than armed with its stale cursor.
func TestReconcile_NoFireSkipError_IsPropagated(t *testing.T) {
	t.Parallel()
	now := reconcileNow()
	path := seededStorePath(t, "seam-periodic", now.Add(-24*time.Hour))
	db := queryOnlyDB(t, path)

	_, err := Reconcile(ctxAt(now), db, ReconcileOptions{Pkg: "seam", Intended: alwaysActive, NoFire: true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "seam: skip missed fires of periodic")
}

// TestReconcile_NoFireResetsAnIntervalPeriodic covers the interval arm of the
// skip: an every-N periodic keeps its own interval (not a cron) and resumes at a future occurrence, the missed one skipped.
func TestReconcile_NoFireResetsAnIntervalPeriodic(t *testing.T) {
	t.Parallel()
	const slug = "seam-interval"
	now := reconcileNow()
	db, _ := newSeamDB(t)
	seedAt := now.Add(-24 * time.Hour)
	require.NoError(t, flywheel.UpsertPeriodic(ctxAt(seedAt), db, flywheel.PeriodicSpec{
		Slug: slug, Kind: slug, Every: 6 * time.Hour, Queue: reconcileQueue, Active: true,
	}))
	require.NoError(t, flywheel.SetPeriodicActive(ctxAt(seedAt), db, slug, false))

	report, err := Reconcile(ctxAt(now), db, ReconcileOptions{Pkg: "seam", Intended: alwaysActive, NoFire: true})
	require.NoError(t, err)
	require.Len(t, report.Reconciled, 1)
	assert.False(t, report.Reconciled[0].FiresMissed, "the missed interval bucket is skipped, not backfilled")
	assert.True(t, report.Reconciled[0].NextRun.After(now), "the cursor advanced to a future occurrence")
	assert.True(t, activeOf(t, db, slug, now), "the interval periodic is armed again")
}

// TestReconcile_ResumeError_IsPropagated: a pause that cannot be released (here, a
// trigger refuses it, while the skip before it goes through) surfaces the tagged
// error rather than a repair that never happened.
func TestReconcile_ResumeError_IsPropagated(t *testing.T) {
	t.Parallel()
	const slug = "seam-periodic"
	now := reconcileNow()
	db, _ := newSeamDB(t)
	seedActive(t, db, slug, now)
	require.NoError(t, flywheel.PausePeriodic(ctxAt(now), db, slug))
	_, err := db.Exec(t.Context(), `CREATE TRIGGER refuse_resume BEFORE UPDATE OF paused_at ON job_periodics
		BEGIN SELECT RAISE(ABORT, 'refused'); END`)
	require.NoError(t, err)

	_, err = Reconcile(ctxAt(now), db, ReconcileOptions{Pkg: "seam", Intended: alwaysActive})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "seam: resume periodic")
}

// TestReconcile_PausedPeriodicResumesAtItsNextOccurrence: a paused periodic never
// fires however active its declaration says it is, so repair releases it. What the
// pause held back is not sent, with or without NoFire, and a definition that was
// switched off as well comes back armed.
func TestReconcile_PausedPeriodicResumesAtItsNextOccurrence(t *testing.T) {
	t.Parallel()
	const slug = "seam-periodic"
	cases := []struct {
		name             string
		noFire, inactive bool
	}{
		{name: "paused"},
		{name: "paused, with NoFire", noFire: true},
		{name: "paused and switched off", inactive: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			now := reconcileNow()
			seedAt := now.Add(-72 * time.Hour)
			db, _ := newSeamDB(t)
			seedActive(t, db, slug, seedAt)
			require.NoError(t, flywheel.PausePeriodic(ctxAt(seedAt), db, slug))
			if tc.inactive {
				require.NoError(t, flywheel.SetPeriodicActive(ctxAt(seedAt), db, slug, false))
			}

			report, err := Reconcile(ctxAt(now), db, ReconcileOptions{Pkg: "seam", Intended: alwaysActive, NoFire: tc.noFire})
			require.NoError(t, err)
			require.Len(t, report.Reconciled, 1)
			entry := report.Reconciled[0]
			assert.False(t, entry.WasActive, "a paused periodic was not running")
			assert.False(t, entry.FiresMissed, "what a pause held back is not sent")

			got := viewOf(t, db, slug, now)
			assert.True(t, Running(got), "it is active and no longer paused")
			assert.True(t, got.NextRunAt.After(now), "it resumes at a future occurrence")
			assert.Equal(t, entry.NextRun, got.NextRunAt)
		})
	}
}

// TestReconcile_NoFireKeepsHistoryAndDefinition: skipping the missed occurrence
// moves the row's cursor in place, so what the periodic already fired, and the
// policy it was declared with, survive the repair.
func TestReconcile_NoFireKeepsHistoryAndDefinition(t *testing.T) {
	t.Parallel()
	const slug = "seam-periodic"
	now := reconcileNow()
	seedAt := now.Add(-72 * time.Hour)
	db, _ := newSeamDB(t)
	seedActive(t, db, slug, seedAt)
	jobID, err := flywheel.TriggerPeriodic(ctxAt(seedAt), flywheel.NewClient(db), slug)
	require.NoError(t, err)
	require.NoError(t, flywheel.SetPeriodicActive(ctxAt(seedAt), db, slug, false))

	_, err = Reconcile(ctxAt(now), db, ReconcileOptions{Pkg: "seam", Intended: alwaysActive, NoFire: true})
	require.NoError(t, err)

	fires, err := flywheel.PeriodicHistory(ctxAt(now), db, slug)
	require.NoError(t, err)
	require.Len(t, fires, 1, "the repair keeps the periodic's history")
	assert.Equal(t, jobID, fires[0].JobID)
	assert.Equal(t, flywheel.CatchUpLatest, viewOf(t, db, slug, now).CatchUp, "and its catch-up policy")
}
