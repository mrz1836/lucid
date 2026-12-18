package flynode

import (
	"context"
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
	require.NoError(t, MigrateJobStore(seed))
	seedParked(t, seed, slug, seedAt)
	_ = seedSQL.Close()
	return path
}

// queryOnlyDB reopens an existing job store with writes disabled at the
// connection level (PRAGMA query_only), so a SELECT (ListPeriodics) still
// succeeds while any write (SetPeriodicActive, the reset transaction) fails.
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

// TestReconcile_NoFireResetError_IsPropagated: the NoFire re-arm rewrites the
// cursor inside a transaction; a store that rejects the write surfaces the
// tagged reset error rather than half-applying it.
func TestReconcile_NoFireResetError_IsPropagated(t *testing.T) {
	t.Parallel()
	now := reconcileNow()
	path := seededStorePath(t, "seam-periodic", now.Add(-24*time.Hour))
	db := queryOnlyDB(t, path)

	_, err := Reconcile(ctxAt(now), db, ReconcileOptions{Pkg: "seam", Intended: alwaysActive, NoFire: true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "seam: reset periodic")
}

// TestReconcile_NoFireResetsAnIntervalPeriodic covers the interval arm of the
// cursor reset: an every-N periodic is re-declared from its own interval (not a
// cron) and resumes at a future occurrence, the missed one skipped.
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

// TestNextRunOf_MissingSlugAfterRearm: the cursor read-back names the package
// and the slug when the periodic it expects is not in the store — the "missing
// after re-arm" invariant a corrupted store would otherwise hide.
func TestNextRunOf_MissingSlugAfterRearm(t *testing.T) {
	t.Parallel()
	now := reconcileNow()
	db, _ := newSeamDB(t)
	seedParked(t, db, "present", now.Add(-24*time.Hour))

	_, err := nextRunOf(ctxAt(now), db, "absent", "seam")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `seam: periodic "absent" missing after re-arm`)
}

// TestNextRunOf_ListError_IsTagged: a store that cannot be listed surfaces the
// tagged list error from the cursor read-back too, not only from the top-level
// scan.
func TestNextRunOf_ListError_IsTagged(t *testing.T) {
	t.Parallel()
	now := reconcileNow()
	db, sqlDB := newSeamDB(t)
	_ = sqlDB.Close()

	_, err := nextRunOf(ctxAt(now), db, "any", "seam")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "seam: list periodics")
}

// TestReconcile_NoFireResetNeedsThePool: the cursor reset runs its delete and
// re-declare in a transaction of its own, which only the store's pool can begin.
// Handed an executor over a transaction already open, the pass refuses before
// writing anything, so a half-applied reset can never land inside someone
// else's transaction.
func TestReconcile_NoFireResetNeedsThePool(t *testing.T) {
	t.Parallel()
	const slug = "seam-periodic"
	now := reconcileNow()
	db, sqlDB := newSeamDB(t)
	seedParked(t, db, slug, now.Add(-24*time.Hour))

	tx, err := sqlDB.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	inTxStore := flywheel.WrapSQL(tx, flywheel.WithDialect(flywheel.DialectSQLite))
	_, err = Reconcile(ctxAt(now), inTxStore, ReconcileOptions{Pkg: "seam", Intended: alwaysActive, NoFire: true})
	require.ErrorIs(t, err, errCannotBegin)
	assert.Contains(t, err.Error(), "seam: reset periodic")
	require.NoError(t, tx.Rollback())

	assert.False(t, activeOf(t, db, slug, now), "the refused reset wrote nothing")
}
