package flynode_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	flywheel "github.com/mrz1836/go-flywheel"
	"github.com/mrz1836/go-foundation/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/flynode"
	"github.com/mrz1836/lucid/internal/lucidtest"
)

// These tests boot a real node on the real clock, because what they pin is timing
// the fixed-clock rigs cannot see: who leads after a crash, and what starts a due
// job.

const (
	nodeKind  = "flynode-node-test"
	nodeQueue = "flynode-node-test"

	// farCron next fires on New Year's Day; everyMinute is due as soon as it is
	// declared as of a few minutes ago (see dueNow).
	farCron     = "0 0 1 1 *"
	everyMinute = "* * * * *"
)

type nodeArgs struct{}

// signalWorker reports each run on fired.
type signalWorker struct{ fired chan time.Time }

func (signalWorker) Kind() string { return nodeKind }

func (w signalWorker) Work(context.Context, *flywheel.Job[nodeArgs]) (flywheel.Result, error) {
	w.fired <- time.Now()
	return flywheel.Result{}, nil
}

type noScaffold struct{}

func (noScaffold) ScaffoldEngine() error { return nil }

func periodic(cron string) flynode.Periodic {
	return flynode.Periodic{Slug: nodeKind, Kind: nodeKind, Queue: nodeQueue, Cron: cron, Active: true}
}

// dueNow declares the node's periodic as of ten minutes ago on an every-minute
// cron, so it is overdue on the real clock.
func dueNow(ctx context.Context, db flywheel.Executor) error {
	past := clock.WithClock(ctx, clock.NewFixedClock(time.Now().Add(-10*time.Minute)))
	return flynode.DeclarePeriodic(past, db, periodic(everyMinute))
}

// startNode boots a node over dbPath and returns the channel its worker reports
// on and the store its hook was handed. The node is drained when the test ends.
func startNode(t *testing.T, dbPath string, hook func(context.Context, flywheel.Executor) error) (<-chan time.Time, flywheel.Executor) {
	t.Helper()
	fired := make(chan time.Time, 100)
	reg := flywheel.NewRegistry()
	flywheel.Register(reg, signalWorker{fired: fired})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	booted := make(chan flywheel.Executor, 1)
	go func() {
		done <- flynode.Boot(ctx, flynode.BootConfig{
			Pkg: "nodetest", Queue: nodeQueue, DBPath: dbPath, Store: noScaffold{}, Registry: reg,
			Reconcile: func(ctx context.Context, db flywheel.Executor) error {
				if err := hook(ctx, db); err != nil {
					return err
				}
				booted <- db
				return nil
			},
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			assert.NoError(t, err, "the node drains cleanly")
		case <-time.After(20 * time.Second):
			t.Error("the node did not drain")
		}
	})

	select {
	case db := <-booted:
		return fired, db
	case <-time.After(20 * time.Second):
		t.Fatal("the node did not boot")
		return nil, nil
	}
}

// TestBoot_LeadsAtOnceOverALiveLease: a daemon killed outright leaves its
// scheduler lease unexpired. Its replacement takes the lease on its first
// campaign and fires what is due, instead of standing by until the lease runs
// out — here an hour away, so waiting would fail the test.
func TestBoot_LeadsAtOnceOverALiveLease(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "job.db")
	seed, seedSQL := lucidtest.JobDB(t, dbPath)
	require.NoError(t, flynode.MigrateJobStore(t.Context(), seed))
	now := time.Now().UTC()
	_, err := seed.Exec(context.Background(),
		`INSERT INTO job_leaders (name, holder, executor_id, fence, acquired_at, renewed_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"scheduler", "crashed", "host:1", 7, now, now, now.Add(time.Hour))
	require.NoError(t, err)
	lease, err := flywheel.SchedulerLeader(context.Background(), seed)
	require.NoError(t, err)
	require.Equal(t, "crashed", lease.Holder)
	require.False(t, lease.Expired, "the fixture is a live lease")
	require.NoError(t, seedSQL.Close())

	fired, db := startNode(t, dbPath, dueNow)
	select {
	case <-fired:
	case <-time.After(20 * time.Second):
		t.Fatal("the node waited for a dead process's lease")
	}
	lease, err = flywheel.SchedulerLeader(context.Background(), db)
	require.NoError(t, err)
	assert.NotEqual(t, "crashed", lease.Holder, "the lease passed to the new node")
	assert.Greater(t, lease.Fence, int64(7), "under a higher fence, so the old holder cannot finish a pass")
}

// TestBoot_DuePeriodicWakesTheRunner: the idle runner polls only every five
// seconds, so a send leaves on its mark because the enqueue wakes it. The
// periodic comes due a moment after the runner's first empty poll; the scheduler
// notices within its one-second tick, and polling alone would take about four.
func TestBoot_DuePeriodicWakesTheRunner(t *testing.T) {
	t.Parallel()
	fired, db := startNode(t, filepath.Join(t.TempDir(), "job.db"), func(ctx context.Context, db flywheel.Executor) error {
		return flynode.DeclarePeriodic(ctx, db, periodic(farCron))
	})
	time.Sleep(750 * time.Millisecond) // let the runner settle into its idle wait

	start := time.Now()
	require.NoError(t, dueNow(context.Background(), db))
	select {
	case at := <-fired:
		assert.Less(t, at.Sub(start), 3*time.Second, "a due job starts on the wake-up, not on the next poll")
	case <-time.After(20 * time.Second):
		t.Fatal("the due periodic never fired")
	}
}

// TestJobStoreTooOldNamesTheRemedy: a store lucid v0.46.2 or older left is refused
// by the daemon and by reconcile, untouched, with the store's path and what to do.
func TestJobStoreTooOldNamesTheRemedy(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "job.db")
	seed, seedSQL := lucidtest.JobDB(t, dbPath)
	require.NoError(t, flynode.MigrateJobStore(t.Context(), seed))
	lucidtest.UnversionJobStore(t, seed)
	require.NoError(t, seedSQL.Close())

	err := flynode.Boot(t.Context(), flynode.BootConfig{Pkg: "nodetest", DBPath: dbPath, Store: noScaffold{}})
	require.ErrorIs(t, err, flynode.ErrJobStoreTooOld)
	assert.Contains(t, err.Error(), dbPath)

	_, err = flynode.ReconcileStore(t.Context(), dbPath, flynode.ReconcileOptions{Pkg: "nodetest"})
	require.ErrorIs(t, err, flynode.ErrJobStoreTooOld)
	assert.Contains(t, err.Error(), dbPath)
}

// TestBoot_UpgradesAnOlderStoreInPlace: the store a v0.46 daemon left behind
// migrates on the first boot of this one, and its periodic keeps its next run and
// takes the catch-up policy the daemon declares.
func TestBoot_UpgradesAnOlderStoreInPlace(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "job.db")
	seed, seedSQL := lucidtest.JobDB(t, dbPath)
	require.NoError(t, flynode.MigrateJobStore(t.Context(), seed))
	require.NoError(t, flynode.DeclarePeriodic(ctx, seed, periodic(farCron)))
	before, err := flywheel.ListPeriodics(ctx, seed)
	require.NoError(t, err)
	require.Len(t, before, 1)
	lucidtest.RewindJobStore(t, seed)
	drift, err := flywheel.InspectSchema(ctx, seed)
	require.NoError(t, err)
	require.Len(t, drift, 8, "the fixture lacks exactly the policy, continuation, and interrupted columns")
	require.NoError(t, seedSQL.Close())

	_, db := startNode(t, dbPath, func(ctx context.Context, db flywheel.Executor) error {
		return flynode.DeclarePeriodic(ctx, db, periodic(farCron))
	})
	drift, err = flywheel.InspectSchema(ctx, db)
	require.NoError(t, err)
	assert.Empty(t, drift, "the boot migrated the store")
	after, err := flywheel.ListPeriodics(ctx, db)
	require.NoError(t, err)
	require.Len(t, after, 1, "the periodic survived the upgrade")
	assert.Equal(t, before[0].NextRunAt, after[0].NextRunAt, "with its next run intact")
	assert.Equal(t, flywheel.CatchUpLatest, after[0].CatchUp)
}
