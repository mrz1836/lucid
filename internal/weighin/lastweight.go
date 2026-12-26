package weighin

import (
	"time"

	"github.com/mrz1836/lucid/internal/nudge"
	"github.com/mrz1836/lucid/internal/observations"
	"github.com/mrz1836/lucid/internal/observations/exports"
)

// metricWeight is the one measurement metric the weigh-in reads. It is fixed,
// not config: the weigh-in asks for a weight, so it shows the last weight.
const metricWeight = "weight"

// The day layouts of {{last_date}}: "Jan 2" for a reading in the occurrence's
// year, "Jan 2, 2006" for one in another year, so an old reading's age is
// visible rather than misleading.
const (
	dayLayout     = "Jan 2"
	yearDayLayout = "Jan 2, 2006"
	rowDateLayout = "2006-01-02"
)

// Reading is the last weight reading, rendered for the template. Weight is the
// value and unit as recorded ("170.2 lb", or the value alone when no unit was
// recorded); Date is its day as "Jan 2" or "Jan 2, 2006". LogicalDate and ID
// trace it back to the Ledger event it came from.
type Reading struct {
	Weight      string
	Date        string
	LogicalDate string
	ID          string
}

// LastWeight returns the last `weight` reading on or before today's logical
// date, and false when there is none. It is the last row of
// [exports.BuildMeasurementRows] — the same builder the measurement export and
// the clinician packet use — so every void's target is dropped from the whole
// history first, non-numeric values are skipped, and rows order by logical
// date, then id. A reading dated after today is never shown. events should be
// the Ledger's measurement events (voids are measurement events too, so they
// fold); any other kind is ignored.
func LastWeight(events []observations.Event, today time.Time) (Reading, bool) {
	rows := exports.BuildMeasurementRows(events, exports.MeasurementFilter{
		Metric: metricWeight,
		End:    observations.DateString(today),
	})
	if len(rows) == 0 {
		return Reading{}, false
	}
	last := rows[len(rows)-1]
	weight := last.Value
	if last.Unit != "" {
		weight += " " + last.Unit
	}
	return Reading{
		Weight:      weight,
		Date:        readingDay(last.Date, today),
		LogicalDate: last.Date,
		ID:          last.ID,
	}, true
}

// readingDay renders a row's YYYY-MM-DD logical date as "Jan 2", adding the
// year when it differs from today's. A date that does not parse (the builder
// only keeps stored logical dates, so this is defensive) renders empty, which
// drops the line rather than showing a wrong day.
func readingDay(date string, today time.Time) string {
	d, err := time.Parse(rowDateLayout, date)
	if err != nil {
		return ""
	}
	if d.Year() != today.Year() {
		return d.Format(yearDayLayout)
	}
	return d.Format(dayLayout)
}

// values is the placeholder map the weigh-in template renders with: the
// reading's weight and day, or both empty with no reading — so the line holding
// them is dropped.
func (r Reading) values() map[string]string {
	return map[string]string{
		nudge.PlaceholderLastWeight: r.Weight,
		nudge.PlaceholderLastDate:   r.Date,
	}
}
