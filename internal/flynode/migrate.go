package flynode

import (
	"context"
	"errors"

	flywheel "github.com/mrz1836/go-flywheel"
)

// ErrJobStoreTooOld reports a job store last migrated before go-flywheel recorded
// a schema version, which it refuses to migrate. The store is disposable, so the
// remedy is a new one.
var ErrJobStoreTooOld = errors.New("created by lucid v0.46.2 or older, which this version cannot migrate — stop the scheduler, move the job store away, and start it again")

// MigrateJobStore migrates a disposable Lucid job store with index
// reconciliation ON: a drifted index is dropped and recreated at the runtime's
// definition rather than failing the migration.
//
// It exists because flywheel defaults Reconcile off — deliberately, since the
// rebuild takes a table-wide exclusive lock and an uninvited lock on every start
// is a stall under load. Lucid's job stores are the opposite case: single-writer
// local SQLite files holding tens of rows, where the rebuild is microseconds and
// a refused migration is a crash-looping daemon. On 2026-07-30 a flywheel bump
// drifted jobs_ready and jobs_unique_active_key in all four stores and every
// scheduler node crash-looped on boot until they were corrected by hand.
//
// Every production migrate path routes through here so a scheduler node added
// later inherits reconciliation by construction; TestNoDirectFlywheelMigrate
// fails the build if one does not.
func MigrateJobStore(ctx context.Context, db flywheel.Executor) error {
	err := flywheel.MigrateWithOptions(ctx, db, flywheel.MigrateOpts{Reconcile: true})
	if errors.Is(err, flywheel.ErrSchemaUnversioned) {
		return ErrJobStoreTooOld
	}
	return err
}
