package cli

import (
	"github.com/spf13/cobra"

	"github.com/mrz1836/lucid/internal/companion"
	"github.com/mrz1836/lucid/internal/contactdaily"
	"github.com/mrz1836/lucid/internal/contactweekly"
	"github.com/mrz1836/lucid/internal/schedrun"
	"github.com/mrz1836/lucid/internal/schedstatus"
	"github.com/mrz1836/lucid/internal/weighin"
	"github.com/mrz1836/lucid/internal/witnessreport"
	"github.com/mrz1836/lucid/internal/workout"
)

// Flag names for `lucid scheduler status`. The two DB overrides mirror the
// daemon's own resolution seam so an operator can point the inspector at the
// exact disposable job store the supervised daemon writes to.
const (
	statusFlagSchedulerDB = "scheduler-db"
	statusFlagCompanionDB = "companion-db"
)

// The environment variables that relocate each disposable job store, reported
// beside the path each one resolves to so an operator sees which knob moves
// which store. They are spelled here rather than imported because each daemon
// package keeps its own unexported constant; a divergence would surface as a
// wrong name printed beside a right path, which is visible rather than silent.
const (
	envSchedulerDB     = "LUCID_SCHEDULER_DB"
	envCompanionDB     = "LUCID_COMPANION_DB"
	envWitnessReportDB = "LUCID_WITNESS_REPORT_DB"
	envWorkoutDB       = "LUCID_WORKOUT_DB"
	envContactWeeklyDB = "LUCID_CONTACT_WEEKLY_DB"
	envContactDailyDB  = "LUCID_CONTACT_DAILY_DB"
	envWeighInDB       = "LUCID_WEIGH_IN_DB"
)

// newHostProbe builds the best-effort host/supervisor probe for a resolved
// scheduler DB path. It is a package var seam — production wires the real
// platform probe ([schedstatus.NewHostProbe], a macOS launchd/Hush inspector or
// the portable all-Unknown default), while a test overrides it with a fake so
// `scheduler status` behaves identically on every platform under test.
//
//nolint:gochecknoglobals // a single injected host-probe seam so the host-dependent status command is deterministic under test
var newHostProbe = schedstatus.NewHostProbe

// newSchedulerStatusCmd wires `lucid scheduler status` — the read-only health
// surface that answers one plain question: "is the autonomous scheduler healthy,
// what fires next, and what happened last?" It aggregates the lucid.json
// companion/provider block, the chain bell/tripwire marks, the two disposable
// job DBs' periodics and recent failures, the companion delivery receipts, and a
// best-effort host/supervisor probe, classifies each against the documented
// verdict thresholds, and renders a calm human report by default or a stable
// `--json` document under the inherited persistent --json flag. It also lists
// the recent compose fallbacks — scheduled sends delivered as the deterministic
// fallback — read from the companion, workout, and witness-report job stores;
// they are informational and never move the verdict or the exit code.
//
// It is deliberately credential-dumb: it reads local config/state/DB/process/log
// metadata only and never constructs the Discord notifier
// ([notify.NewDiscordFromEnv]) nor calls Hush, so it needs no token, socket, or
// secret to report status. The command owns its 3-tier exit code (0 ok / 1 warn
// / 2 error, identical in text and JSON) by returning an [ExitCoder] error after
// the report is rendered, so the output is always emitted first and a health
// cron can gate on the exit code alone.
func newSchedulerStatusCmd() *cobra.Command {
	var schedulerDB, companionDB string
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Report scheduler health: what fires next, what happened last, and what is broken",
		Long: `status is the read-only health surface for the autonomous Engine
scheduler. It reports the companion enabled/disabled state and its provider and
prompt paths, the chain bell and tripwire times, the Engine and companion
periodics (with their next run and last enqueue), the last companion delivery
receipt per window, a bounded recent-run summary, and a best-effort
host/supervisor probe — then rolls the checks into one verdict. It also lists
the recent compose fallbacks (scheduled sends from the last 7 days that were
delivered as the deterministic fallback), which are informational and never
change the verdict or the exit code.

It never sends, never renews a secret, and never reads a prompt body: it inspects
local config, the disposable job stores, delivery receipts, and process metadata
only. The verdict maps to a 3-tier exit code identical in text and --json output:
0 (ok), 1 (warn), or 2 (error). Host/supervisor checks are best-effort — a signal
this platform cannot inspect is reported "unknown" and never lowers the verdict;
only a positively detected problem does.`,
		Args: cobra.NoArgs,
		Example: `  # Human-readable health summary (run before the morning/night windows).
  lucid scheduler status

  # Machine-readable verdict for a health cron or agent.
  lucid scheduler status --json

  # Inspect explicit disposable job-store paths (default: the daemon's).
  lucid scheduler status --scheduler-db /usr/local/var/lucid/flywheel.db`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runSchedulerStatus(cmd, schedulerDB, companionDB)
		},
	}
	cmd.Flags().StringVar(&schedulerDB, statusFlagSchedulerDB, "", "Override the Engine job-store path to inspect (default: LUCID_SCHEDULER_DB or the daemon's default)")
	cmd.Flags().StringVar(&companionDB, statusFlagCompanionDB, "", "Override the companion job-store path to inspect (default: LUCID_COMPANION_DB or the daemon's default)")
	return cmd
}

// runSchedulerStatus is the impure gathering the cobra layer delegates to: boot
// the router (for the companion/provider config and the same Ledger the daemon
// reads), resolve the two inspected disposable job-DB paths exactly as the
// daemon does (flag -> env -> default) and the workout and witness-report paths
// through their own resolvers, gather all local state read-only, run the
// best-effort host probe, classify, and render. It returns nil for an ok verdict or an
// [ExitCoder] error for warn/error — always after rendering, so the report is
// emitted whatever the verdict. A genuine runtime failure (an unresolvable
// Ledger, or an unreadable chain config every scaffold writes) is returned
// unwrapped and maps to the normal runtime exit.
func runSchedulerStatus(cmd *cobra.Command, schedulerDBFlag, companionDBFlag string) error {
	r, err := bootedRouter(cmd)
	if err != nil {
		return err
	}

	// Scaffold the engine tree idempotently so chain.json (the bell/tripwire
	// marks the report reads) exists even on a host where only `scheduler status`
	// has ever run — the same lazy engine-tree scaffold every engine-touching
	// command performs. It writes the default chain.json only if absent and never
	// disturbs an existing one.
	if err = r.Store().ScaffoldEngine(); err != nil {
		return err
	}

	// Resolve the disposable job-DB paths through the daemon's own resolver so the
	// inspector reads the exact stores the supervised daemon writes to; the host
	// probe additionally flags a launchd/env path drift against these.
	schedulerDB, err := schedrun.DefaultDBPath(schedulerDBFlag)
	if err != nil {
		return err
	}
	companionDB, err := companion.DefaultDBPath(companionDBFlag)
	if err != nil {
		return err
	}

	// The witness-report and workout stores have no flags: they are read only
	// for the compose-fallback scan. Each is resolved once, so the path the scan
	// reads is exactly the path the job-store block prints; a resolver that
	// cannot answer blanks both (the scan skips a blank path).
	witnessReportDB := resolvedPathOrBlank(witnessreport.DefaultDBPath)
	workoutDB := resolvedPathOrBlank(workout.DefaultDBPath)
	// The contact-weekly, contact-daily and weigh-in stores are listed for their
	// paths alone: each sends fixed, model-free text with no model compose, so
	// none has fallbacks to scan.
	contactWeeklyDB := resolvedPathOrBlank(contactweekly.DefaultDBPath)
	contactDailyDB := resolvedPathOrBlank(contactdaily.DefaultDBPath)
	weighInDB := resolvedPathOrBlank(weighin.DefaultDBPath)

	stores := jobStorePaths(jobStoreSet{
		scheduler:     schedulerDB,
		companion:     companionDB,
		witnessReport: witnessReportDB,
		workout:       workoutDB,
		contactWeekly: contactWeeklyDB,
		contactDaily:  contactDailyDB,
		weighIn:       weighInDB,
	})

	// One instant anchors both the compose-fallback scan window and the
	// classification, so the two can never disagree about "recent".
	now := clockNow()

	inputs, err := schedstatus.Gather(cmd.Context(), schedstatus.GatherParams{
		Config:          r.Config(),
		Store:           r.Store(),
		SchedulerDB:     schedulerDB,
		CompanionDB:     companionDB,
		WorkoutDB:       workoutDB,
		WitnessReportDB: witnessReportDB,
		JobStores:       stores,
		Probe:           newHostProbe(schedulerDB),
		Now:             now,
	})
	if err != nil {
		return err
	}

	report := schedstatus.Assemble(inputs, now)

	if err := emit(cmd, report, report.TextLines()); err != nil {
		return err
	}

	// The report is now printed; carry the verdict's non-zero code out through the
	// ExitCoder seam so text and --json exit identically without re-printing.
	if code := report.ExitCode(); code != ExitOK {
		return statusExitError{verdict: report.Verdict, code: code}
	}
	return nil
}

// jobStoreSet carries the resolved path of every disposable job store the
// supervised scheduler writes to. Named fields rather than seven positional
// strings, so a store can never be printed beside another store's path.
type jobStoreSet struct {
	scheduler, companion, witnessReport, workout, contactWeekly, contactDaily, weighIn string
}

// jobStorePaths lists every disposable job store the supervised scheduler
// writes to, resolved through each daemon's own DefaultDBPath so a printed path
// is exactly the file that daemon opens. All seven paths are resolved once by the
// caller and reused here: the Engine and companion stores are the two this
// report fully inspects, the witness-report and workout stores are the two
// read only by the compose-fallback scan — so each printed path is exactly the
// one that was read — and the contact-weekly, contact-daily and weigh-in stores
// are listed for their paths alone. The workout follow-up lives in the workout
// store beside the daily slot, so it adds no row.
//
// The report names all seven because only the Engine store is pinned into the
// launchd plist (`LUCID_SCHEDULER_DB`); the other six each resolve their own
// default under the OS user-config dir. A repair or a backup keyed on the
// pinned path alone therefore reads as complete while covering a seventh of the
// surface — the asymmetry is invisible from any single path and costs real time
// to rediscover from a crash loop.
//
// A resolver that cannot answer blanks its own row (rendered as a dash) instead
// of failing the command: `status` is what you run when things are already
// broken, so it must not become the next broken thing.
func jobStorePaths(s jobStoreSet) []schedstatus.JobStorePath {
	return []schedstatus.JobStorePath{
		{Name: "engine", Path: s.scheduler, Env: envSchedulerDB},
		{Name: "companion", Path: s.companion, Env: envCompanionDB},
		{Name: "witness-report", Path: s.witnessReport, Env: envWitnessReportDB},
		{Name: "workout", Path: s.workout, Env: envWorkoutDB},
		{Name: "contact-weekly", Path: s.contactWeekly, Env: envContactWeeklyDB},
		{Name: "contact-daily", Path: s.contactDaily, Env: envContactDailyDB},
		{Name: "weigh-in", Path: s.weighIn, Env: envWeighInDB},
	}
}

// resolvedPathOrBlank runs a daemon's default-path resolver with no override and
// returns "" when it cannot resolve, so one unresolvable store blanks its own
// row rather than failing the whole report.
func resolvedPathOrBlank(resolve func(string) (string, error)) string {
	path, err := resolve("")
	if err != nil {
		return ""
	}
	return path
}

// statusExitError carries a scheduler-status verdict's non-zero exit code out through
// cobra's RunE without printing anything itself — the report is already rendered
// and the root command has SilenceErrors set. It implements the [ExitCoder] seam
// that exitCodeForError honors, so a warn verdict exits 1 and an error verdict
// exits 2, identically in text and --json.
type statusExitError struct {
	verdict string
	code    int
}

// Error names the verdict so a stray log line stays legible; it is never printed
// on the normal path.
func (e statusExitError) Error() string { return "scheduler status: " + e.verdict }

// ExitCode returns the verdict's process exit code (1 warn / 2 error).
func (e statusExitError) ExitCode() int { return e.code }
