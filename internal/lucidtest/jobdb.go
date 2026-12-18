package lucidtest

import (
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
