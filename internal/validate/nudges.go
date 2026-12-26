package validate

import (
	"github.com/mrz1836/lucid/internal/config"
	"github.com/mrz1836/lucid/internal/nudge"
)

// The config keys that name a nudge template — the prefix of every nudges
// finding's message.
const (
	KeyWorkoutFollowupTemplate = "workout.followup_template"
	KeyWeighInTemplate         = "weigh_in.template"
)

// NudgeTemplate is one configured nudge template the nudges check reads: the
// config key that names it (workout.followup_template, weigh_in.template), the
// template kind that selects its closed placeholder set, and the path exactly
// as written in lucid.json.
type NudgeTemplate struct {
	Key  string
	Kind nudge.Kind
	Path string
}

// NudgeTemplatesOf lists the nudge templates a config names, in a stable
// order, with each path exactly as written and empty paths included. It ignores
// whether each feature is enabled: a template staged before its feature is
// switched on is checked too, so turning the feature on never surprises.
func NudgeTemplatesOf(cfg config.Config) []NudgeTemplate {
	return []NudgeTemplate{
		{Key: KeyWorkoutFollowupTemplate, Kind: nudge.KindWorkoutFollowup, Path: cfg.Workout.FollowupTemplate},
		{Key: KeyWeighInTemplate, Kind: nudge.KindWeighIn, Path: cfg.WeighIn.Template},
	}
}

// NudgeTemplateSource is the one read [CheckNudgeTemplates] needs: the template
// paths the loaded config names. [LedgerSource] satisfies it.
type NudgeTemplateSource interface {
	NudgeTemplates() ([]NudgeTemplate, error)
}

// CheckNudgeTemplates is the nudges check (ADR-0017 §1; error-states.md Nd-4,
// Nd-5): it reads every configured nudge template with a non-empty path —
// whether or not its feature is enabled, so a template staged before the switch
// is checked too — and reports each unreadable file and each template refusal as
// an error finding. A finding's Path is the template file, Line the template line
// where there is one, Rule the refusal rule, and Message the config key, ": ",
// then the fixed reason. An empty path uses the generic built-in, which is known
// clean, so it is skipped. Templates are never read at config load; this check
// and the fire-time render are the two places that read them.
//
// A config that cannot be loaded yields no nudges findings: the schema check
// already reports it, so the source returns no templates (or an error, read the
// same way).
func CheckNudgeTemplates(src NudgeTemplateSource) []Finding {
	tpls, err := src.NudgeTemplates()
	if err != nil {
		return nil
	}
	var findings []Finding
	for _, tpl := range tpls {
		if tpl.Path == "" {
			continue
		}
		for _, p := range nudge.CheckFile(tpl.Kind, tpl.Path) {
			findings = append(findings, Finding{
				Check:    CheckNudges,
				Severity: SeverityError,
				Path:     tpl.Path,
				Line:     p.Line,
				Rule:     p.Rule,
				Message:  tpl.Key + ": " + p.Msg,
			})
		}
	}
	return findings
}
