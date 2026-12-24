package lucidtest

import (
	"testing"
	"time"
)

// EST is a zone five hours behind UTC all year, for a test that tells a time
// shown in local time from the same time in UTC.
func EST() *time.Location { return time.FixedZone("EST", -5*60*60) }

// LocalZone makes loc the host's local zone until the test ends, so what a
// person would read is asserted exactly on any machine. It changes the whole
// process, so the test must not run in parallel with others.
func LocalZone(t *testing.T, loc *time.Location) {
	t.Helper()
	was := time.Local                      //nolint:gosmopolitan // the host's zone is what this helper stands in for
	time.Local = loc                       //nolint:gosmopolitan // see above
	t.Cleanup(func() { time.Local = was }) //nolint:gosmopolitan // see above
}
