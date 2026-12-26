package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/mrz1836/lucid/internal/notify"
	"github.com/mrz1836/lucid/internal/weighin"
)

// Flags on `lucid weigh-in fire`: --deliver actually posts the weigh-in; the
// default is a dry run with zero side effect, and --dry-run says so
// explicitly. They are mutually exclusive.
const (
	weighInFlagDeliver = "deliver"
	weighInFlagDryRun  = "dry-run"
)

// newWeighInCmd wires the `lucid weigh-in` group: the optional, config-gated
// weekly weigh-in (ADR-0017 §4). The scheduler posts it on its weekly mark; the
// one subcommand, `fire`, runs it on demand.
func newWeighInCmd() *cobra.Command {
	parent := &cobra.Command{
		Use:   "weigh-in",
		Short: "Preview or post the weekly weigh-in",
		Long: `weigh-in groups the optional weekly weigh-in: a model-free prompt to step on
the scale that shows your last weight reading, posted to your own channel. It
fires automatically inside ` + "`lucid scheduler run`" + ` on the weigh_in block's
weekday and time (Saturday 09:00 by default) when weigh_in.enabled is true;
` + "`weigh-in fire`" + ` runs it on demand.`,
		Args: cobra.NoArgs,
	}
	parent.AddCommand(newWeighInFireCmd())
	return parent
}

// newWeighInFireCmd wires `lucid weigh-in fire [--dry-run|--deliver]`: the
// operator's view of the weigh-in. It runs the scheduled weigh-in's decisions
// now — the most recent configured weekday and time, the 6-hour window after
// it, the last weight reading and the template — through the same
// [weighin.Runner] the scheduled periodic uses. A dry run (the default) prints
// the message or `skipped: <reason>` and touches nothing: no send, no receipt,
// no channel read, no alert. --deliver posts through the scheduled path,
// honoring the window and the read-back-verified receipt. It is model-free on
// both paths: no provider is built.
func newWeighInFireCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fire",
		Short: "Preview the weekly weigh-in now (dry-run by default)",
		Long: `fire runs the weigh-in's decisions now: the most recent configured weekday
and time (weigh_in.weekday at weigh_in.time) at or before now, the 6-hour window
after it, the last weight reading on or before that day (voided readings never
count), and the template (weigh_in.template, or the generic built-in). With no
reading, the line holding {{last_weight}} and {{last_date}} is dropped and the
weigh-in still sends. It is model-free — the text is a fixed template variant.

By default it is a dry run: it prints the message it would send, or
"skipped: <reason>", and sends nothing, writes no receipt and never reads the
channel. Pass --deliver to post it now through the scheduled path, so it honors
the window and the delivery receipt exactly as a scheduled fire would — use it
only in place of a scheduled weigh-in. --json emits
{date, would_send, skip_reason, text}.`,
		Args: cobra.NoArgs,
		Example: `  # What would the weigh-in say now?
  lucid weigh-in fire

  # The same, machine-readable.
  lucid weigh-in fire --json

  # Post it now, exactly as the scheduler would.
  lucid weigh-in fire --deliver`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			deliver, _ := cmd.Flags().GetBool(weighInFlagDeliver)
			return runWeighInFire(cmd, deliver)
		},
	}
	cmd.Flags().Bool(weighInFlagDeliver, false, "Post the weigh-in (default: dry run with no side effect)")
	cmd.Flags().Bool(weighInFlagDryRun, false, "Preview the weigh-in without posting it (the default)")
	cmd.MarkFlagsMutuallyExclusive(weighInFlagDeliver, weighInFlagDryRun)
	return cmd
}

// weighInJSON is the `lucid weigh-in fire --json` shape, identical in both
// modes: the occurrence's logical date, whether the weigh-in would send (dry
// run) or was sent (--deliver), the skip reason ("" when it sends), and the
// message text ("" on a skip).
type weighInJSON struct {
	Date       string `json:"date"`
	WouldSend  bool   `json:"would_send"`
	SkipReason string `json:"skip_reason"`
	Text       string `json:"text"`
}

// runWeighInFire boots the Ledger + router and either previews the weigh-in (no
// side effect) or delivers it through the shared [weighin.Runner]. The deliver
// path needs the env-injected Discord transport. With weigh_in off it still
// runs, warning on stderr that the scheduler will not send it. A runtime error
// is printed to stderr and exits non-zero.
func runWeighInFire(cmd *cobra.Command, deliver bool) error {
	r, err := bootedRouter(cmd)
	if err != nil {
		return err
	}
	cfg := r.Config().WeighIn
	if !cfg.Enabled {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "warning: weigh_in.enabled is false — the scheduler will not send the weigh-in")
	}

	opts := weighin.Options{Store: r.Store(), Config: cfg, Measurements: r.Store()}
	var out weighin.Outcome
	if deliver {
		discord, derr := notify.NewDiscordFromEnv()
		if derr != nil {
			return emitErr(cmd, fmt.Errorf("lucid weigh-in fire: %w", derr))
		}
		opts.Notifier = discord
		out, err = weighin.NewRunner(opts).Fire(cmd.Context(), clockNow())
	} else {
		out, err = weighin.NewRunner(opts).Preview(cmd.Context(), clockNow())
	}
	if err != nil {
		return emitErr(cmd, fmt.Errorf("lucid weigh-in fire: %w", err))
	}

	if asJSON, _ := cmd.Flags().GetBool(jsonFlag); asJSON {
		return writeJSON(cmd.OutOrStdout(), weighInJSON{
			Date:       out.Date,
			WouldSend:  !out.Skipped,
			SkipReason: out.SkipReason,
			Text:       out.Text,
		})
	}
	return renderWeighIn(cmd.OutOrStdout(), out)
}

// renderWeighIn prints a weigh-in outcome for a person: the message (with the
// delivered id under --deliver), or "skipped: <reason>".
func renderWeighIn(w io.Writer, o weighin.Outcome) error {
	if o.Skipped {
		_, _ = fmt.Fprintf(w, "skipped: %s\n", o.SkipReason)
		return nil
	}
	_, _ = fmt.Fprintln(w, o.Text)
	if o.Delivered {
		_, _ = fmt.Fprintf(w, "(delivered — message %s)\n", o.MessageID)
	}
	return nil
}
