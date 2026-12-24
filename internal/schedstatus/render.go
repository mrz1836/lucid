package schedstatus

import (
	"fmt"
	"strings"
	"time"
)

// timeLayout is the layout [FormatTime] prints a job-store time in —
// minute-resolution with the zone named, calm to scan.
const timeLayout = "2006-01-02 15:04 MST"

// TextLines renders the report as the calm, human-first output the command
// prints by default. It leads with the one-word verdict, then one short section
// per group (companion, provider, chain, engine periodics, companion periodics,
// job stores, receipts, recent runs, recent compose fallbacks, host). A healthy
// report stays terse; every warning or error is repeated in a closing issues
// block so a reader sees exactly what to act on without re-scanning. Compose
// fallbacks are informational and never reach that block. The JSON form (the
// marshaled [Report]) carries the same data for automation.
func (r Report) TextLines() []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }

	add("Scheduler status: %s", strings.ToUpper(r.Verdict))
	add("")

	// Companion + provider.
	if r.Companion.Enabled {
		add("Companion: enabled")
	} else {
		add("Companion: disabled")
	}
	add("Provider: %s / %s", orDash(r.Companion.ProviderBackend), orDash(r.Companion.ProviderModel))
	for _, p := range r.Companion.Prompts {
		add("  %s prompt: %s (%s)", p.Role, orDash(p.Path), existsMark(p.Exists))
	}

	// Chain marks.
	add("Chain: bell %s, tripwire %s", orDash(r.Chain.BellTime), orDash(r.Chain.TripwireTime))

	// Engine + companion periodics.
	out = append(out, dbLines("Engine periodics", r.Engine)...)
	out = append(out, dbLines("Companion periodics", r.CompanionJobs)...)

	// Every disposable job store, named together (see jobStoreLines).
	out = append(out, jobStoreLines(r.JobStores)...)

	// Receipts.
	add("Receipts:")
	if len(r.Receipts) == 0 {
		add("  (none — no companion send has been recorded yet)")
	}
	for _, rec := range r.Receipts {
		out = append(out, receiptLine(rec))
	}

	// Recent runs.
	if r.Runs.FailureCount == 0 {
		add("Recent runs: no recent failures")
	} else {
		add("Recent runs: %d recent failure(s)", r.Runs.FailureCount)
		for _, f := range r.Runs.Failures {
			add("  %s: %s %s", orDash(f.Kind), orDash(f.ErrorClass), f.Message)
		}
	}

	// Recent compose fallbacks — delivered but degraded sends (see
	// composeFallbackLines).
	out = append(out, composeFallbackLines(r.ComposeFallbacks)...)

	// Host / supervisor.
	add("Host:")
	if len(r.Host) == 0 {
		add("  (no host checks)")
	}
	for _, c := range r.Host {
		add("  %s: %s%s", hostLabel(c.Name), c.State, detailSuffix(c.Detail))
	}

	// Closing issues block: every non-ok check, most severe first.
	issues := issueLines(r)
	if len(issues) > 0 {
		add("")
		add("Issues:")
		out = append(out, issues...)
	}

	return out
}

// dbLines renders a job DB's header (with its resolved path and state detail) and
// one line per periodic. The resolved path is always shown so an env/launchd path
// drift is visible rather than silently green.
func dbLines(label string, db DBReport) []string {
	var out []string
	header := fmt.Sprintf("%s (%s):", label, orDash(db.Path))
	if db.State != Ok && db.Detail != "" {
		header += " " + db.Detail
	}
	out = append(out, header)
	if db.State != Ok {
		// A missing/unreadable DB has no trustworthy periodics to list.
		if len(db.Periodics) == 0 {
			return out
		}
	}
	if len(db.Periodics) == 0 {
		out = append(out, "  (no periodics registered)")
	}
	for _, p := range db.Periodics {
		out = append(out, periodicLine(p))
	}
	return out
}

// jobStoreLines renders the informational job-store block: every disposable job
// store the supervised scheduler writes to, each with the environment variable
// that relocates it. It classifies nothing and never lowers the verdict.
//
// It exists because the scheduler runs several independent job stores and only
// the Engine one is pinned into the launchd plist — the rest resolve their own
// default under the OS user-config dir. Nothing about a single path reveals
// that, so an index-drift repair, a relocation, or a backup keyed on the Engine
// store alone reads as complete while leaving the others untouched, which is
// exactly how one such repair left three daemons still failing on boot. Listing
// the whole set costs five lines and removes the guesswork.
//
// The count is rendered rather than asserted so the header can never claim more
// stores than it lists, and an unresolvable path degrades to a dash rather than
// dropping its row: this is the command you reach for when things are broken.
func jobStoreLines(stores []JobStorePath) []string {
	out := []string{fmt.Sprintf("Job stores (%d; only the Engine store is pinned by the launchd plist):", len(stores))}
	if len(stores) == 0 {
		return append(out, "  (none resolved)")
	}
	for _, s := range stores {
		out = append(out, fmt.Sprintf("  %-16s %s  (%s)", s.Name, orDash(s.Path), orDash(s.Env)))
	}
	return out
}

// composeFallbackLines renders the informational recent-compose-fallback
// section: a header counting the entries in the scan window, one
// `<time>  <kind>  <reason>` line per entry, then one `note:` line per store that
// could not be scanned. It classifies nothing and never lowers the verdict.
//
// A fallback run succeeded — the deterministic message did go out — so no
// failure view lists it, yet the send was degraded. This section is the one
// place a reader asking "is the scheduler healthy?" sees that. The marker's
// provider error detail is deliberately left to the JSON form: the reason alone
// answers the reader's question. The header counts the entries it lists, so it
// can never claim more than it shows.
func composeFallbackLines(cf ComposeFallbacks) []string {
	out := make([]string, 0, 1+len(cf.Entries)+len(cf.Notes))
	window := composeFallbackWindowText()
	if len(cf.Entries) == 0 {
		out = append(out, "Recent compose fallbacks: none in the last "+window)
	} else {
		out = append(out, fmt.Sprintf("Recent compose fallbacks: %d in the last %s", len(cf.Entries), window))
	}
	for _, e := range cf.Entries {
		out = append(out, fmt.Sprintf("  %s  %s  %s", FormatTime(e.At), orDash(e.Kind), orDash(e.Reason)))
	}
	for _, note := range cf.Notes {
		out = append(out, "  note: "+note)
	}
	return out
}

// periodicLine renders one periodic: its slug, active/inactive/missing marker,
// cron, next-run / last-enqueue timestamps, and — when classification set one —
// the note explaining why it is deliberately off, so a suppressed send reads as
// intended right where a reader sees it is inactive.
func periodicLine(p PeriodicStatus) string {
	state := "active"
	switch {
	case !p.Present:
		state = "MISSING"
	case !p.Active:
		state = "inactive"
	}
	return fmt.Sprintf("  %-24s %-8s cron=%s next=%s last=%s%s",
		p.Slug, state, orDash(p.Cron), FormatTime(p.NextRun), FormatTime(p.LastEnqueue), noteSuffix(p.Note))
}

// noteSuffix renders " [<note>]" when a periodic carries a classification note,
// else "". It brackets rather than em-dashes the note so it cannot be misread as
// part of the timestamp it follows (an unset timestamp is itself an em dash).
func noteSuffix(note string) string {
	if note == "" {
		return ""
	}
	return " [" + note + "]"
}

// receiptLine renders one window's last delivery receipt, or a "no receipt yet"
// placeholder when the window has never fired.
func receiptLine(rec ReceiptStatus) string {
	if !rec.Present {
		return fmt.Sprintf("  %-8s (no receipt yet)", rec.Window)
	}
	verified := "unverified"
	if rec.Verified {
		verified = "verified"
	}
	return fmt.Sprintf("  %-8s %s  msg=%s  %s  delivered=%s",
		rec.Window, orDash(rec.Date), orDash(rec.MessageID), verified, orDash(rec.DeliveredAt))
}

// issueLines returns one line per non-ok check (checks then host), errors before
// warnings, so the closing block reads worst-first.
func issueLines(r Report) []string {
	all := make([]Check, 0, len(r.Checks)+len(r.Host))
	all = append(all, r.Checks...)
	all = append(all, r.Host...)

	var errs, warns []string
	for _, c := range all {
		switch c.State {
		case Error:
			errs = append(errs, "  [error] "+c.Detail)
		case Warn:
			warns = append(warns, "  [warn]  "+c.Detail)
		case Ok, Unknown:
			// not an issue
		}
	}
	return append(errs, warns...)
}

// hostLabel trims the machine "host." prefix from a host check name for display.
func hostLabel(name string) string {
	return strings.TrimPrefix(name, "host.")
}

// detailSuffix renders " — <detail>" when a detail is present, else "".
func detailSuffix(detail string) string {
	if detail == "" {
		return ""
	}
	return " — " + detail
}

// existsMark renders a present/missing marker for a prompt path.
func existsMark(exists bool) string {
	if exists {
		return "ok"
	}
	return "MISSING"
}

// FormatTime renders an optional job-store time for a person, in the host's local
// zone, or an em dash when unset. The job store hands every time back in UTC, so
// each text surface, `scheduler reconcile` included, prints its times through
// here; the JSON forms keep UTC.
func FormatTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format(timeLayout) //nolint:gosmopolitan // a person reads the report in the host's local zone
}

// orDash returns s, or an em dash when s is empty, so an unset field reads as a
// deliberate blank rather than a formatting gap.
func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
