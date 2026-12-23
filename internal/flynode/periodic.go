package flynode

import (
	"context"
	"fmt"

	flywheel "github.com/mrz1836/go-flywheel"
)

// Periodic is one scheduled send as a daemon declares it: its stable slug, the
// worker kind it fires, the queue the job lands on, its 5-field cron, and whether
// configuration wants it running.
type Periodic struct {
	Slug   string
	Kind   string
	Queue  string
	Cron   string
	Active bool
}

// DeclarePeriodic declares p in the job store, idempotently by slug: a missing
// periodic is created, a changed one updated, and an unchanged one keeps its next
// run. Active is written on every call, so a configuration toggle takes effect on
// the next boot in either direction.
//
// Every periodic Lucid schedules goes through it, because it is where the bounded
// catch-up lives (engine-module.md §"Durability of the schedule itself"): however
// many occurrences a down daemon missed, only the most recent one fires. Declared
// without that policy a periodic would replay up to ten of them.
// TestNoDirectPeriodicDeclaration fails the build if a daemon routes around it.
func DeclarePeriodic(ctx context.Context, db flywheel.Executor, p Periodic) error {
	if err := flywheel.UpsertPeriodic(ctx, db, flywheel.PeriodicSpec{
		Slug:    p.Slug,
		Kind:    p.Kind,
		Queue:   p.Queue,
		Cron:    p.Cron,
		Active:  p.Active,
		CatchUp: flywheel.CatchUpLatest,
	}); err != nil {
		return fmt.Errorf("declare periodic %q: %w", p.Slug, err)
	}
	return nil
}
