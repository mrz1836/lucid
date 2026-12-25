package cli

import (
	"github.com/spf13/cobra"
)

// newMetricsCmd wires `lucid metrics` (engine-module.md §Commands): the
// read-only practice-quality rollup. Human-first prose by default; the derived
// metrics projection verbatim under --json for scripts (ADR-0007) — current and
// longest streak, adherence over the 30-day window plus the 30/60/90 gate
// rollups, misses in that window, the error budget, and each active anchor's
// number in its kind's language (ADR-0013). It writes nothing beyond the
// idempotent engine-tree scaffold.
func newMetricsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "metrics",
		Short: "Show the derived practice metrics (streak, adherence, days-since)",
		Long: `metrics reports the committed chain's quality: current and longest
streak, adherence over the trailing 30-day window (with the 30/60/90 gate
rollups under --json), misses in that window, the isolated-miss error budget,
and one line per active anchor in its kind's language: days since a milestone,
days since a quit's last slip, a limit's use-days against its allowance, a
habit's days running beside its kept days out of the accounted days in its
window. Every number comes from the engine, so a harness reads one
deterministic surface and never recomputes downstream.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := bootedRouter(cmd)
			if err != nil {
				return emitChainRule(cmd, err)
			}
			res, err := r.Metrics(clockNow())
			if err != nil {
				return emitChainRule(cmd, err)
			}
			return emit(cmd, res.Metrics, res.Lines)
		},
	}
}
