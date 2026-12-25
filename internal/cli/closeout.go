package cli

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/observations"
	"github.com/mrz1836/lucid/internal/router"
	"github.com/mrz1836/lucid/internal/storage"
)

// flagJournalFile names the off-command-line source for a close-out's journal
// line. When set, the journal text is read from the given file (or stdin, when
// the path is "-") instead of trailing positional words, so a journal
// containing shell metacharacters never has to reach the command line. The
// `amend` subcommand requires it; every other close-out form treats it as an
// optional override of the positional journal.
const flagJournalFile = "journal-file"

// flagExcuse and flagExcuseFile carry the reasons for links the compact form
// marks e (excused) — engine-module.md §"Excused links". --excuse is
// repeatable, one <link>:<reason> each; --excuse-file reads one
// "link: reason" per line from a file (or stdin, when the path is "-"), so a
// reason never meets the shell. Both are parsed by the same rules and
// combine.
const (
	flagExcuse     = "excuse"
	flagExcuseFile = "excuse-file"
)

// closeoutInputs is a close-out's off-command-line input, resolved once up
// front in dispatchCloseout: stdin can be drained only once, so every
// sub-form shares this single read rather than re-reading a flag. journal is
// the --journal-file body when hasJournal is true; specs are every excuse
// from --excuse and --excuse-file, parsed but not yet checked against the
// chain.
type closeoutInputs struct {
	journal    string
	hasJournal bool
	specs      []engine.ExcuseSpec
}

// bootedRouter opens the Ledger, scaffolds it idempotently, and boots the
// router so config clip warnings surface once — the shared setup every
// stateful command runs before dispatch.
func bootedRouter(cmd *cobra.Command) (*router.Router, error) {
	store, err := storage.Open()
	if err != nil {
		return nil, fmt.Errorf("resolve home: %w", err)
	}
	if _, err = store.Scaffold(); err != nil {
		return nil, err
	}
	r := router.New(store)
	warnings, err := r.Boot()
	if err != nil {
		return nil, err
	}
	for _, w := range warnings {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", w)
	}
	return r, nil
}

// newCloseoutCmd wires `lucid closeout` (engine-module.md §"/closeout
// sequence"). The CLI is the deterministic compact-form entry point; the
// guided multi-prompt flow belongs to a chat harness. Sub-forms:
//
//	lucid closeout dfx 3/wrist <journal>   compact close-out
//	lucid closeout today dfx 3 <journal>   force current-logical-day
//	lucid closeout skip                    record an honest miss
//	lucid closeout backfill [yesterday|<YYYY-MM-DD>] dfx 3/tag <journal>
//	lucid closeout --day @yesterday dfx 3/tag <journal>
//	lucid closeout amend --day <grammar> --journal-file <path>   correct a sealed journal
//	lucid closeout dex 4 <journal> --excuse stretch:travel       an excused link
//
// It scaffolds the Ledger on first use so capture never blocks on setup.
//
// `--day` is an additive alias for the backfill target: it routes onto the same
// path as the positional form, so the window, the `backfilled: true` stamp, and
// the future/today rejection are whatever the router already enforces. The
// positional form is untouched.
func newCloseoutCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "closeout [today|skip|backfill|amend] [compact form...]",
		Short: "Record the day's committed practice",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := bootedRouter(cmd)
			if err != nil {
				return emitChainRule(cmd, err)
			}
			return closeoutRefusal(cmd, dispatchCloseout(cmd, r, args))
		},
	}
	cmd.Flags().String(
		flagDay, "",
		"Backfill target day, e.g. @yesterday or YYYY-MM-DD "+
			"(same window as `closeout backfill`; today and future days are rejected)",
	)
	cmd.Flags().String(
		flagJournalFile, "",
		"Read the journal line from this file (or - for stdin) instead of positional "+
			"words, so shell metacharacters (& ; | ...) never reach the command line",
	)
	cmd.Flags().StringArray(
		flagExcuse, nil,
		"Reason for a link marked e (excused), as <link>:<reason>; repeatable, one per "+
			"excused link, split on the first colon",
	)
	cmd.Flags().String(
		flagExcuseFile, "",
		"Read excuses from this file (or - for stdin), one \"link: reason\" per line, "+
			"so a reason never meets the shell; combines with --excuse",
	)
	return cmd
}

// closeoutRefusal renders a close-out's typed refusals: an excused-link
// refusal (error-states.md Ex-1 to Ex-9) is a usage error the root prints
// once with the --help pointer, and a chain.json rule refusal (Ex-11) is
// printed on stderr. Every other error passes through unchanged.
func closeoutRefusal(cmd *cobra.Command, err error) error {
	var excuse *engine.ExcuseError
	if errors.As(err, &excuse) {
		return newUsageError(cmd, err)
	}
	return emitChainRule(cmd, err)
}

// refuseExcuseConflicts refuses, before either file is read, the excuse
// combinations that can never apply: --journal-file - with --excuse-file -
// (stdin is read once, Ex-8), and any excuse with `skip`, which records no
// link states (Ex-9).
func refuseExcuseConflicts(cmd *cobra.Command, args []string) error {
	flags := cmd.Flags()
	if flags.Changed(flagJournalFile) && flags.Changed(flagExcuseFile) {
		journalPath, _ := flags.GetString(flagJournalFile)
		excusePath, _ := flags.GetString(flagExcuseFile)
		if journalPath == stdinPath && excusePath == stdinPath {
			return &engine.ExcuseError{Code: engine.ExcuseBothStdin}
		}
	}
	excused := flags.Changed(flagExcuse) || flags.Changed(flagExcuseFile)
	if excused && len(args) > 0 && args[0] == "skip" {
		return &engine.ExcuseError{Code: engine.ExcuseWithSkip}
	}
	return nil
}

// readCloseoutInputs reads the journal file, then the excuse file, then
// parses every excuse — the --excuse values first, then the file's lines. A
// malformed excuse is refused here (Ex-4); whether the excuses agree with the
// compact form and the chain is decided later, before any write.
func readCloseoutInputs(cmd *cobra.Command) (closeoutInputs, error) {
	journal, hasJournal, err := closeoutJournalOverride(cmd)
	if err != nil {
		return closeoutInputs{}, err
	}
	var fileBody string
	hasFile := cmd.Flags().Changed(flagExcuseFile)
	if hasFile {
		path, _ := cmd.Flags().GetString(flagExcuseFile)
		if fileBody, err = readBodyFile(flagExcuseFile, path, cmd.InOrStdin()); err != nil {
			return closeoutInputs{}, fmt.Errorf("lucid closeout: %w", err)
		}
	}
	values, _ := cmd.Flags().GetStringArray(flagExcuse)
	specs := make([]engine.ExcuseSpec, 0, len(values))
	for _, v := range values {
		spec, perr := engine.ParseExcuseSpec(v, engine.ExcuseSourceFlag)
		if perr != nil {
			return closeoutInputs{}, perr
		}
		specs = append(specs, spec)
	}
	if hasFile {
		fileSpecs, perr := engine.ParseExcuseFile(fileBody)
		if perr != nil {
			return closeoutInputs{}, perr
		}
		specs = append(specs, fileSpecs...)
	}
	return closeoutInputs{journal: journal, hasJournal: hasJournal, specs: specs}, nil
}

// dispatchCloseout parses the leading sub-word and routes to the matching
// router call. `--day` outranks the sub-words that name their own day, and
// combining the two is a usage error rather than a silent pick between them.
func dispatchCloseout(cmd *cobra.Command, r *router.Router, args []string) error {
	now := clockNow()
	// The excuse combinations that can never apply are refused before either
	// file is read (Ex-8, Ex-9).
	if err := refuseExcuseConflicts(cmd, args); err != nil {
		return err
	}
	// Read --journal-file and --excuse-file once, up front: stdin can only be
	// drained once, so every sub-form must share this single resolution rather
	// than re-read it.
	in, err := readCloseoutInputs(cmd)
	if err != nil {
		return err
	}
	// `amend` is detected before the --day branch and every other sub-word: it
	// requires --day, so leaving it later would route the request into
	// runFlagBackfill and the amend path would be unreachable.
	if len(args) > 0 && args[0] == "amend" {
		return runCloseoutAmend(cmd, r, args, now, in)
	}
	if in.hasJournal && len(args) > 0 && args[0] == "skip" {
		return fmt.Errorf(
			"lucid closeout: --%s has no meaning with `skip` — a recorded miss carries no journal",
			flagJournalFile,
		)
	}
	if dayArg, _ := cmd.Flags().GetString(flagDay); strings.TrimSpace(dayArg) != "" {
		return runFlagBackfill(cmd, r, args, dayArg, now, in)
	}
	if len(args) > 0 && args[0] == "skip" {
		return runCloseout(cmd, r, router.CloseoutRequest{Now: now, Skip: true, Source: sourceCLI, Harness: sourceCLI})
	}
	if len(args) > 0 && args[0] == "backfill" {
		return runPositionalBackfill(cmd, r, args[1:], now, in)
	}
	forceToday := len(args) > 0 && args[0] == "today"
	if forceToday {
		args = args[1:]
	}
	c, err := parseCompactArgs(r, args, in.specs)
	if err != nil {
		return err
	}
	journal, err := applyJournalOverride(c.journal, in.journal, in.hasJournal)
	if err != nil {
		return err
	}
	return runCloseout(cmd, r, router.CloseoutRequest{
		Now: now, Links: c.links, Excuses: c.excuses, Capacity: c.capacity, LimiterTag: c.tag, Journal: journal,
		ForceToday: forceToday, Source: sourceCLI, Harness: sourceCLI,
	})
}

// closeoutJournalOverride reads --journal-file when the flag was given, routing
// the value through the shared off-command-line reader. present is false when
// the flag is absent (the positional journal stands); when true, journal is the
// exact file body. Reading here, once, is deliberate: a "-" path drains stdin
// and can only be read a single time.
func closeoutJournalOverride(cmd *cobra.Command) (journal string, present bool, err error) {
	if !cmd.Flags().Changed(flagJournalFile) {
		return "", false, nil
	}
	path, _ := cmd.Flags().GetString(flagJournalFile)
	body, err := readBodyFile(flagJournalFile, path, cmd.InOrStdin())
	if err != nil {
		return "", false, fmt.Errorf("lucid closeout: %w", err)
	}
	return body, true, nil
}

// applyJournalOverride reconciles the parsed positional journal with an
// optional --journal-file override. When the flag is absent the positional
// journal stands. When it is present the file is the single source, so a
// positional journal alongside it is a conflict the CLI refuses rather than
// silently choosing one — the exact silent-truncation class this surface
// exists to close.
func applyJournalOverride(parsed, override string, present bool) (string, error) {
	if !present {
		return parsed, nil
	}
	if strings.TrimSpace(parsed) != "" {
		return "", fmt.Errorf(
			"lucid closeout: give the journal via --%s or as positional text, not both",
			flagJournalFile,
		)
	}
	return override, nil
}

// runCloseout executes a close-out request and renders its receipt.
func runCloseout(cmd *cobra.Command, r *router.Router, req router.CloseoutRequest) error {
	res, err := r.Closeout(req)
	if err != nil {
		return err
	}
	// A `skip` (and an already-recorded idempotent close-out) writes no journal
	// raw entry, so RawID is empty; the day-record id is the stable receipt in
	// that case, so --json never emits an empty receipt_id.
	id := res.RawID
	if id == "" {
		id = res.DayID
	}
	return emitReceipt(cmd, id, res.LogicalDate, res.Ack)
}

// runCloseoutAmend backs `lucid closeout amend --day <grammar>` with
// `--journal-file <path>`, `--excuse <link>:<reason>` / `--excuse-file`, or
// both. A journal amend supersedes a sealed day's displayed journal; an excuse
// amend turns a skipped excusable link into excused (engine-module.md
// §"Excused links") — the only link-state change a sealed day accepts. Done,
// floor and capacity stay immutable: `amend` takes no positional words, so no
// compact form or capacity can reach it. The corrected journal and the
// excuses arrive off the command line through the shared reader (so no shell
// metacharacter can truncate them), and the day is named explicitly rather
// than inferred. in carries the inputs already resolved once up in
// dispatchCloseout: a "-" path drains stdin and cannot be read twice.
//
// A refused amend (error-states.md Ex-10) and the router's other reasons
// (missing day, skip record, future date) are emitted to stderr with exit 1,
// because the root sets SilenceErrors. An excused-link refusal (Ex-1, Ex-2,
// Ex-4, Ex-6, Ex-7) and a chain.json rule (Ex-11) are left to the command's
// refusal tail, which renders each once.
func runCloseoutAmend(cmd *cobra.Command, r *router.Router, args []string, now time.Time, in closeoutInputs) error {
	dayArg, _ := cmd.Flags().GetString(flagDay)
	hasDay := strings.TrimSpace(dayArg) != ""
	excused := len(in.specs) > 0
	switch {
	case !in.hasJournal && !excused:
		return emitErr(cmd, &engine.AmendExcuseError{Cause: engine.AmendNoSource})
	case !hasDay && !excused:
		return emitErr(cmd, fmt.Errorf(
			"lucid closeout amend: --%s and --%s are both required", flagDay, flagJournalFile,
		))
	case !hasDay:
		return emitErr(cmd, &engine.AmendExcuseError{Cause: engine.AmendNoSource})
	}
	// The corrected journal comes from --journal-file; trailing words after
	// `amend` are an unexpected second source, so refuse rather than ignore them.
	if len(args) > 1 {
		return emitErr(cmd, fmt.Errorf(
			"lucid closeout amend: the corrected journal comes from --%s, so `amend` takes no positional words",
			flagJournalFile,
		))
	}
	res, err := r.AmendCloseout(router.AmendCloseoutRequest{
		Now: now, DayArg: dayArg, Journal: in.journal, Excuses: in.specs, Source: sourceCLI, Harness: sourceCLI,
	})
	if err != nil {
		return emitAmendErr(cmd, err)
	}
	// An excuse-only amend writes no journal raw entry, so the day-record id is
	// the stable receipt, as for a skip.
	id := res.NewRawID
	if id == "" {
		id = res.DayID
	}
	return emitReceipt(cmd, id, res.LogicalDate, res.Ack)
}

// emitAmendErr prints an amend's runtime refusal on stderr, leaving the typed
// refusals the command's tail renders — an excused-link refusal and a
// chain.json rule — unprinted here, so none is printed twice.
func emitAmendErr(cmd *cobra.Command, err error) error {
	var excuse *engine.ExcuseError
	var rule *engine.ChainRuleError
	if errors.As(err, &excuse) || errors.As(err, &rule) {
		return err
	}
	return emitErr(cmd, err)
}

// runPositionalBackfill parses an optional leading target then executes the
// backfill — the `closeout backfill [yesterday|<date>] …` form, unchanged.
func runPositionalBackfill(cmd *cobra.Command, r *router.Router, args []string, now time.Time, in closeoutInputs) error {
	var target *time.Time
	var yesterday bool
	if len(args) > 0 {
		switch args[0] {
		case "yesterday":
			// The router resolves "yesterday" against the logical day (the
			// rollover boundary), so the CLI just forwards the intent — a naive
			// calendar date computed here would collide with the in-progress day
			// before the rollover and read as out-of-window.
			yesterday = true
			args = args[1:]
		default:
			if t, ok := parseBackfillDate(args[0]); ok {
				target = t
				args = args[1:]
			}
		}
	}
	return runBackfill(cmd, r, args, target, yesterday, now, in)
}

// runFlagBackfill executes the `--day` alias. It rejects every combination that
// would name a second day — `skip` and `today` are their own targets, and a
// positional backfill target alongside the flag is two targets for one intent —
// rather than quietly preferring one of them. The bare `backfill` sub-word is
// allowed through as redundant-but-consistent: it names the path the flag
// already routes onto, without naming a day.
func runFlagBackfill(cmd *cobra.Command, r *router.Router, args []string, dayArg string, now time.Time, in closeoutInputs) error {
	if len(args) > 0 {
		switch args[0] {
		case "skip", "today":
			return fmt.Errorf(
				"lucid closeout: --day names a backfill target, so it cannot be combined with `%s`", args[0],
			)
		case "backfill":
			args = args[1:]
			if len(args) > 0 && positionalBackfillTarget(args[0]) {
				return fmt.Errorf(
					"lucid closeout: --day and `backfill %s` both name a target — give one or the other", args[0],
				)
			}
		}
	}
	target, yesterday, err := resolveCloseoutDay(dayArg, now)
	if err != nil {
		// The fixed reason on stderr, then the error for its exit code: Execute
		// renders no returned error, so a refusal nobody printed is a bare
		// non-zero exit the user has to guess at.
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), err.Error())
		return err
	}
	return runBackfill(cmd, r, args, target, yesterday, now, in)
}

// positionalBackfillTarget reports whether tok is the target slot of the
// positional form rather than the head of the compact form.
func positionalBackfillTarget(tok string) bool {
	if tok == "yesterday" {
		return true
	}
	_, ok := parseBackfillDate(tok)
	return ok
}

// resolveCloseoutDay reads `--day` through the shared grammar on the strict
// tier: an unreadable token or a future day is a clean error and nothing is
// written (error-states.md §B-1, §B-2).
//
// A *relative* token forwards the `yesterday` intent rather than a date
// computed here, so the router still resolves it against the rollover boundary
// — the same reason the positional keyword does. Computing a calendar date
// CLI-side would collide with the in-progress day before the rollover and read
// as out-of-window. An explicit or partial date is literal, so it can be passed
// as the target directly.
func resolveCloseoutDay(dayArg string, now time.Time) (target *time.Time, yesterday bool, err error) {
	res, err := observations.ResolveDay(dayArg, now, observations.DayOptions{AllowPartial: true})
	switch {
	case errors.Is(err, observations.ErrDayFuture):
		// The ceiling stays in ResolveDay; this second pass only recovers the
		// day the value resolved to, so the refusal can name it.
		future, _ := observations.ResolveDay(dayArg, now, observations.DayOptions{
			AllowFuture: true, AllowPartial: true,
		})
		return nil, false, fmt.Errorf(
			"lucid closeout: cannot backfill %s — that day has not happened yet; nothing was saved",
			future.LogicalDate,
		)
	case err != nil:
		return nil, false, fmt.Errorf(
			"lucid closeout: could not read the day %q (want %s); nothing was saved",
			dayArg, observations.AcceptedDayForms,
		)
	}
	if res.Relative {
		return nil, true, nil
	}
	occurred := res.OccurredAt
	return &occurred, false, nil
}

// runBackfill executes a resolved backfill and prints its ack — the shared tail
// of the positional form and the `--day` alias, so the two cannot drift.
func runBackfill(
	cmd *cobra.Command, r *router.Router, args []string,
	target *time.Time, yesterday bool, now time.Time, in closeoutInputs,
) error {
	c, err := parseCompactArgs(r, args, in.specs)
	if err != nil {
		return err
	}
	journal, err := applyJournalOverride(c.journal, in.journal, in.hasJournal)
	if err != nil {
		return err
	}
	res, err := r.Backfill(router.BackfillRequest{
		Now: now, Target: target, Yesterday: yesterday, Links: c.links, Excuses: c.excuses, Capacity: c.capacity,
		LimiterTag: c.tag, Journal: journal, Source: sourceCLI, Harness: sourceCLI,
	})
	if err != nil {
		return err
	}
	return emitReceipt(cmd, res.RawID, res.LogicalDate, res.Ack)
}

// parseBackfillDate resolves an explicit YYYY-MM-DD backfill target in the
// host's own zone (data-model.md trusts the host clock). Anything else is
// treated as the start of the compact form (ok=false); the "yesterday"
// keyword is handled by the caller and resolved in the router.
func parseBackfillDate(tok string) (*time.Time, bool) {
	if d, err := time.ParseInLocation("2006-01-02", tok, time.Now().Location()); err == nil {
		return &d, true
	}
	return nil, false
}

// compactClose is a parsed compact form with its excuses resolved: the link
// states, the capacity and its optional limiter tag, the positional journal,
// and the reasons for the excused links (nil when none is excused).
type compactClose struct {
	links    map[string]string
	capacity int
	tag      string
	journal  string
	excuses  map[string]string
}

// parseCompactArgs joins the remaining args, parses the compact form, and
// resolves the excuses against the parsed link states and the chain
// (engine-module.md §"Excused links"), so an excused-link refusal is decided
// before the router writes anything. Empty args (a bare `lucid closeout`)
// yield no links — a caller that wants a real record supplies the compact
// form.
func parseCompactArgs(r *router.Router, args []string, specs []engine.ExcuseSpec) (compactClose, error) {
	joined := strings.TrimSpace(strings.Join(args, " "))
	if joined == "" {
		return compactClose{}, fmt.Errorf(
			"lucid closeout: supply the compact form, e.g. `closeout dfx 3/wrist <journal line>`",
		)
	}
	chain, err := r.Chain()
	if err != nil {
		return compactClose{}, err
	}
	links, capacity, tag, journal, err := engine.ParseCompact(chain, joined)
	if err != nil {
		return compactClose{}, err
	}
	excuses, err := engine.ResolveExcuses(chain, links, specs)
	if err != nil {
		return compactClose{}, err
	}
	return compactClose{links: links, capacity: capacity, tag: tag, journal: journal, excuses: excuses}, nil
}
