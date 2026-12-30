package lucidtest

import (
	"context"
	"database/sql"
	"testing"

	flywheel "github.com/mrz1836/go-flywheel"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/flynode"
)

// JobDB opens the go-flywheel job store dsn names, for a test to seed, read, or
// hand a runtime: go-flywheel's executor over the store's pool, and the pool
// itself. The pool is closed when the test ends; a test may close it sooner, to
// read a store a daemon then reopens or to drive a closed-store failure.
func JobDB(t *testing.T, dsn string) (flywheel.Executor, *sql.DB) {
	t.Helper()
	db, sqlDB, err := OpenJobDB(dsn)
	require.NoError(t, err, "open job db")
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db, sqlDB
}

// OpenJobDB is [JobDB] for a caller that must not fail the test: a poll loop's
// condition, which runs on a goroutine of its own and reads a store a daemon may
// still be creating. It returns the open error instead, and the caller closes
// the pool. It opens the store the way the daemons do, through
// [flynode.OpenJobDB].
func OpenJobDB(dsn string) (flywheel.Executor, *sql.DB, error) {
	sqlDB, err := flynode.OpenJobDB(dsn)
	if err != nil {
		return nil, nil, err
	}
	return flywheel.WrapSQL(sqlDB), sqlDB, nil
}

// RewindJobStore takes a migrated job store back to the schema go-flywheel
// v0.46.0 left on disk: job_periodics without the three per-schedule policy
// columns, jobs with the two barrier columns in place of the three continuation
// ones, job_stats_hourly without its count of interrupted attempts, and no
// record of the migrations that change them. It is the store an upgraded binary
// finds before the daemon has restarted.
//
// Every migration after the second is forgotten, so each one go-flywheel adds
// needs its changes undone here, or replaying it fails.
func RewindJobStore(t *testing.T, db flywheel.Executor) {
	t.Helper()
	for _, stmt := range []string{
		`DROP INDEX jobs_source`,
		`ALTER TABLE jobs DROP COLUMN source_job_id`,
		`ALTER TABLE jobs DROP COLUMN on_children_end`,
		`ALTER TABLE jobs DROP COLUMN on_end`,
		`ALTER TABLE job_kinds DROP COLUMN on_end`,
		`ALTER TABLE jobs ADD COLUMN barrier_kind text`,
		`ALTER TABLE jobs ADD COLUMN barrier_spec JSON`,
		`ALTER TABLE job_periodics DROP COLUMN overlap_policy`,
		`ALTER TABLE job_periodics DROP COLUMN catch_up_policy`,
		`ALTER TABLE job_periodics DROP COLUMN max_catch_up`,
		`ALTER TABLE job_stats_hourly DROP COLUMN interrupted`,
		`DELETE FROM job_schema_migrations WHERE version >= 3`,
	} {
		_, err := db.Exec(context.Background(), stmt)
		require.NoError(t, err, "rewind the job store: %s", stmt)
	}
}

// UnversionJobStore takes a migrated job store back to what lucid v0.46.2 left on
// disk, as far as a migration can tell: no scheduler lease table, and no record of
// a schema version.
func UnversionJobStore(t *testing.T, db flywheel.Executor) {
	t.Helper()
	for _, table := range []string{"job_leaders", "job_schema_migrations"} {
		_, err := db.Exec(context.Background(), "DROP TABLE "+table)
		require.NoError(t, err, "drop %s", table)
	}
}
