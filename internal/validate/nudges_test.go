package validate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/config"
	"github.com/mrz1836/lucid/internal/nudge"
)

// nudgeSource is a fixed NudgeTemplateSource: the templates a config names, or
// a read error.
type nudgeSource struct {
	tpls []NudgeTemplate
	err  error
}

func (s nudgeSource) NudgeTemplates() ([]NudgeTemplate, error) { return s.tpls, s.err }

// writeTemplate writes body to name under dir and returns its path.
func writeTemplate(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(p, []byte(body), 0o600))
	return p
}

// TestCheckNudgeTemplates pins the nudges check (ADR-0017 §1; error-states.md
// Nd-4, Nd-5): every non-empty configured template is read, enabled or not;
// each unreadable file and each refusal is one error finding whose message is
// the config key then the fixed reason; empty paths are skipped; and a config
// that cannot be loaded yields nothing (the schema check reports it).
func TestCheckNudgeTemplates(t *testing.T) {
	dir := t.TempDir()

	t.Run("clean_template_passes", func(t *testing.T) {
		follow := writeTemplate(t, dir, "followup.md", "Workout in yet?\n---\nAny training today?\n")
		weigh := writeTemplate(t, dir, "weigh.md", "Weigh-in time.\nLast: {{last_weight}} ({{last_date}})\n")
		src := nudgeSource{tpls: []NudgeTemplate{
			{Key: KeyWorkoutFollowupTemplate, Kind: nudge.KindWorkoutFollowup, Path: follow},
			{Key: KeyWeighInTemplate, Kind: nudge.KindWeighIn, Path: weigh},
		}}
		assert.Empty(t, CheckNudgeTemplates(src))

		rep, err := Run(Options{Ledger: &fakeLedger{nudges: src.tpls}})
		require.NoError(t, err)
		assert.True(t, rep.OK())
		assert.Contains(t, rep.Ran, CheckNudges)
	})

	t.Run("unknown_placeholder_is_error", func(t *testing.T) {
		weigh := writeTemplate(t, dir, "unknown.md", "Weigh-in time.\nToday: {{weight_today}}\n")
		src := nudgeSource{tpls: []NudgeTemplate{{Key: KeyWeighInTemplate, Kind: nudge.KindWeighIn, Path: weigh}}}
		found := CheckNudgeTemplates(src)
		require.Len(t, found, 1)
		assert.Equal(t, Finding{
			Check:    CheckNudges,
			Severity: SeverityError,
			Path:     weigh,
			Line:     2,
			Rule:     nudge.RuleUnknownPlaceholder,
			Message:  "weigh_in.template: unknown placeholder {{weight_today}} — the weigh-in template takes {{last_weight}} and {{last_date}}",
		}, found[0], "the documented validate line (error-states.md Nd-5)")

		rep, err := Run(Options{Ledger: &fakeLedger{nudges: src.tpls}})
		require.NoError(t, err)
		assert.False(t, rep.OK(), "an unknown placeholder fails validate")
		assert.Equal(t, 1, rep.Errors())
	})

	t.Run("unreadable_is_error", func(t *testing.T) {
		missing := filepath.Join(dir, "nope", "followup.md")
		found := CheckNudgeTemplates(nudgeSource{tpls: []NudgeTemplate{
			{Key: KeyWorkoutFollowupTemplate, Kind: nudge.KindWorkoutFollowup, Path: missing},
		}})
		require.Len(t, found, 1)
		f := found[0]
		assert.Equal(t, CheckNudges, f.Check)
		assert.Equal(t, SeverityError, f.Severity)
		assert.Equal(t, missing, f.Path)
		assert.Zero(t, f.Line)
		assert.Equal(t, nudge.RuleUnreadable, f.Rule)
		assert.True(t, strings.HasPrefix(f.Message, "workout.followup_template: cannot read the template file: "), f.Message)

		found = CheckNudgeTemplates(nudgeSource{tpls: []NudgeTemplate{
			{Key: KeyWeighInTemplate, Kind: nudge.KindWeighIn, Path: dir},
		}})
		require.Len(t, found, 1, "a directory is unreadable as a template")
		assert.Equal(t, nudge.RuleUnreadable, found[0].Rule)
	})

	t.Run("empty_path_skipped", func(t *testing.T) {
		src := nudgeSource{tpls: NudgeTemplatesOf(config.Default())}
		require.Len(t, src.tpls, 2, "both template keys are listed, empty or not")
		assert.Empty(t, CheckNudgeTemplates(src), "an empty path uses the built-in and is not read")

		rep, err := Run(Options{Ledger: &fakeLedger{}})
		require.NoError(t, err)
		assert.True(t, rep.OK())
		assert.Contains(t, rep.Ran, CheckNudges, "the check always runs, with nothing to check")
	})

	t.Run("disabled_block_still_checked", func(t *testing.T) {
		cfg := config.Default()
		require.False(t, cfg.WeighIn.Enabled)
		require.False(t, cfg.Workout.Enabled)
		cfg.WeighIn.Template = writeTemplate(t, dir, "staged-weigh.md", "Hi {{Last Weight}}")
		cfg.Workout.FollowupTemplate = writeTemplate(t, dir, "staged-follow.md", "Hi {{last_weight}}")

		found := CheckNudgeTemplates(nudgeSource{tpls: NudgeTemplatesOf(cfg)})
		require.Len(t, found, 2, "a template staged before its feature is on is checked too")
		byKey := map[string]Finding{}
		for _, f := range found {
			byKey[strings.SplitN(f.Message, ":", 2)[0]] = f
		}
		assert.Equal(t, nudge.RuleMalformedPlaceholder, byKey[KeyWeighInTemplate].Rule)
		assert.Equal(t, nudge.RuleUnknownPlaceholder, byKey[KeyWorkoutFollowupTemplate].Rule)
		assert.Equal(t,
			"workout.followup_template: unknown placeholder {{last_weight}} — the follow-up template takes no placeholders",
			byKey[KeyWorkoutFollowupTemplate].Message)
	})

	t.Run("one_finding_per_problem", func(t *testing.T) {
		weigh := writeTemplate(t, dir, "many.md", "{{a}}\n---\n---\n"+strings.Repeat("x", nudge.MaxVariantRunes+1))
		found := CheckNudgeTemplates(nudgeSource{tpls: []NudgeTemplate{{Key: KeyWeighInTemplate, Kind: nudge.KindWeighIn, Path: weigh}}})
		rules := make([]string, 0, len(found))
		for _, f := range found {
			rules = append(rules, f.Rule)
			assert.True(t, strings.HasPrefix(f.Message, KeyWeighInTemplate+": "), f.Message)
		}
		assert.Equal(t, []string{nudge.RuleUnknownPlaceholder, nudge.RuleEmptyVariant, nudge.RuleTooLong}, rules)
	})

	t.Run("source_error_yields_nothing", func(t *testing.T) {
		assert.Empty(t, CheckNudgeTemplates(nudgeSource{err: errSentinel}),
			"a config that cannot load is the schema check's finding, never double-reported")
	})
}
