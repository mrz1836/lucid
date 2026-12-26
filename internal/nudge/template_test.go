package nudge

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// weighInDefaultText is the generic weigh-in default, verbatim as
// usage/weigh-in.md and ADR-0017 §1 quote it.
const weighInDefaultText = "Weekly weigh-in — step on the scale before breakfast.\n" +
	"Last reading: {{last_weight}} ({{last_date}})\n" +
	"Log it with: lucid obs measurement weight <value> <unit>"

// requireRefusal asserts err is a *TemplateError with the given rule and line,
// and returns its reason.
func requireRefusal(t *testing.T, err error, rule string, line int) string {
	t.Helper()
	require.Error(t, err)
	var te *TemplateError
	require.ErrorAs(t, err, &te)
	assert.Equal(t, rule, te.Rule)
	assert.Equal(t, line, te.Line)
	return te.Msg
}

// day returns a 2026 civil date at local noon in loc.
func day(m time.Month, d int, loc *time.Location) time.Time {
	return time.Date(2026, m, d, 12, 0, 0, 0, loc)
}

// TestParseTemplate pins the file format and every parse-time refusal
// (ADR-0017 §1; error-states.md Nd-5), including the fixed reason wording the
// `lucid validate` nudges check prints.
func TestParseTemplate(t *testing.T) {
	t.Run("single_variant", func(t *testing.T) {
		tpl, err := Parse(KindWeighIn, []byte("\n\n"+weighInDefaultText+"\n\n"))
		require.NoError(t, err)
		assert.Equal(t, KindWeighIn, tpl.Kind())
		assert.Equal(t, []string{weighInDefaultText}, tpl.Variants(), "blank lines around a variant are trimmed")
	})

	t.Run("three_variants", func(t *testing.T) {
		src := "\ufeffFirst line\r\n  keeps inner indentation\r\n---\r\n\r\nSecond\r\n\r\n  ---  \nThird {single} braces and a lone }} stay text\n"
		tpl, err := Parse(KindWorkoutFollowup, []byte(src))
		require.NoError(t, err)
		assert.Equal(t, []string{
			"First line\n  keeps inner indentation",
			"Second",
			"Third {single} braces and a lone }} stay text",
		}, tpl.Variants(), "--- (after trimming) separates; a BOM and CRLF endings are normalized")
	})

	t.Run("unknown_placeholder_rejected", func(t *testing.T) {
		_, err := Parse(KindWeighIn, []byte("Weigh-in\nToday: {{weight_today}}\n"))
		msg := requireRefusal(t, err, RuleUnknownPlaceholder, 2)
		assert.Equal(t, "unknown placeholder {{weight_today}} — the weigh-in template takes {{last_weight}} and {{last_date}}", msg)

		_, err = Parse(KindWorkoutFollowup, []byte("Workout? Last weight was {{last_weight}}"))
		msg = requireRefusal(t, err, RuleUnknownPlaceholder, 1)
		assert.Equal(t, "unknown placeholder {{last_weight}} — the follow-up template takes no placeholders", msg,
			"the follow-up takes no placeholders at all, the weigh-in's included")
	})

	t.Run("malformed_placeholder_rejected", func(t *testing.T) {
		for name, src := range map[string]string{
			"spaces and capitals": "Last: {{Last Weight}}",
			"empty name":          "Last: {{}}",
			"unclosed on line":    "Last: {{last_weight\n}}",
			"hyphen in name":      "Last: {{last-weight}}",
			"digit in name":       "Last: {{weight2}}",
			"triple brace":        "Last: {{{last_weight}}}",
		} {
			t.Run(name, func(t *testing.T) {
				_, err := Parse(KindWeighIn, []byte(src))
				msg := requireRefusal(t, err, RuleMalformedPlaceholder, 1)
				assert.Equal(t, "malformed placeholder — write {{name}} in lowercase letters and underscores, closed on the same line", msg)
			})
		}
	})

	t.Run("empty_variant_rejected", func(t *testing.T) {
		for name, tc := range map[string]struct {
			src  string
			line int
		}{
			"two separators in a row": {"A\n---\n---\nB", 3},
			"separator at the start":  {"---\nA", 1},
			"separator at the end":    {"A\n---\n", 2},
			"whitespace-only variant": {"A\n---\n   \n\t\n---\nB", 5},
		} {
			t.Run(name, func(t *testing.T) {
				_, err := Parse(KindWorkoutFollowup, []byte(tc.src))
				msg := requireRefusal(t, err, RuleEmptyVariant, tc.line)
				assert.Equal(t, "empty variant — remove the extra --- line", msg)
			})
		}
	})

	t.Run("too_long_rejected", func(t *testing.T) {
		// "é" is two bytes, so a 1,900-rune variant is 3,800 bytes: the limit
		// counts runes, not bytes.
		atLimit := strings.Repeat("é", MaxVariantRunes)
		_, err := Parse(KindWorkoutFollowup, []byte(atLimit))
		require.NoError(t, err, "exactly 1,900 runes is allowed")

		_, err = Parse(KindWorkoutFollowup, []byte("Short one\n---\n\n"+atLimit+"é"))
		msg := requireRefusal(t, err, RuleTooLong, 4)
		assert.Equal(t, "a variant is over 1,900 characters", msg)
	})

	t.Run("empty_template_rejected", func(t *testing.T) {
		for _, src := range []string{"", "   \n\n\t\n", "\ufeff\r\n"} {
			_, err := Parse(KindWeighIn, []byte(src))
			msg := requireRefusal(t, err, RuleEmptyTemplate, 0)
			assert.Equal(t, "the template is empty", msg)
		}
	})

	t.Run("unknown_kind_rejected", func(t *testing.T) {
		_, err := Parse(Kind("no-such-kind"), []byte("hi"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unknown template kind")
	})
}

// TestCheckReportsEveryProblem: Check (the validate view) reports every refusal
// in file order — one finding per problem — while Parse stops at the first.
func TestCheckReportsEveryProblem(t *testing.T) {
	src := "Line {{nope}} and {{Bad}}\n---\n---\nLast {{last_date}} then {{also_nope\n"
	problems := Check(KindWeighIn, []byte(src))
	require.Len(t, problems, 4)
	got := make([]string, len(problems))
	for i, p := range problems {
		got[i] = fmt.Sprintf("%s@%d", p.Rule, p.Line)
	}
	assert.Equal(t, []string{
		RuleUnknownPlaceholder + "@1",
		RuleMalformedPlaceholder + "@1",
		RuleEmptyVariant + "@3",
		RuleMalformedPlaceholder + "@4",
	}, got)

	_, err := Parse(KindWeighIn, []byte(src))
	requireRefusal(t, err, RuleUnknownPlaceholder, 1)

	assert.Nil(t, Check(KindWeighIn, []byte(weighInDefaultText)), "a clean template has no problems")
	require.Len(t, Check(Kind("nope"), []byte("x")), 1, "an unknown kind is reported, never silently clean")
}

// TestRender pins rendering (ADR-0017 §1): substitution, the whole-line drop
// when a placeholder has no value, literal values, and the empty-result error.
func TestRender(t *testing.T) {
	values := map[string]string{PlaceholderLastWeight: "170.2 lb", PlaceholderLastDate: "Jan 3"}

	t.Run("substitutes_values", func(t *testing.T) {
		got, err := Render(weighInDefaultText, values)
		require.NoError(t, err)
		assert.Equal(t, "Weekly weigh-in — step on the scale before breakfast.\n"+
			"Last reading: 170.2 lb (Jan 3)\n"+
			"Log it with: lucid obs measurement weight <value> <unit>", got)
	})

	t.Run("drops_line_with_empty_placeholder", func(t *testing.T) {
		want := "Weekly weigh-in — step on the scale before breakfast.\n" +
			"Log it with: lucid obs measurement weight <value> <unit>"
		for name, vals := range map[string]map[string]string{
			"no values":         nil,
			"both empty":        {PlaceholderLastWeight: "", PlaceholderLastDate: ""},
			"one empty":         {PlaceholderLastWeight: "170.2 lb", PlaceholderLastDate: ""},
			"whitespace values": {PlaceholderLastWeight: "  ", PlaceholderLastDate: "Jan 3"},
		} {
			t.Run(name, func(t *testing.T) {
				got, err := Render(weighInDefaultText, vals)
				require.NoError(t, err)
				assert.Equal(t, want, got)
			})
		}
	})

	t.Run("keeps_plain_lines", func(t *testing.T) {
		variant := "Afternoon check-in.\n\n  Indented {braces} and a lone }} stay.\nDone."
		got, err := Render(variant, nil)
		require.NoError(t, err)
		assert.Equal(t, variant, got, "a variant with no placeholders renders unchanged")
	})

	t.Run("values_are_literal", func(t *testing.T) {
		got, err := Render("Last: {{last_weight}}", map[string]string{PlaceholderLastWeight: "{{last_date}}"})
		require.NoError(t, err)
		assert.Equal(t, "Last: {{last_date}}", got, "a value is inserted once and never re-scanned")
	})

	t.Run("empty_result_is_error", func(t *testing.T) {
		_, err := Render("{{last_weight}}\n\n{{last_date}}", nil)
		require.ErrorIs(t, err, ErrEmptyRender)
		_, err = Render("  \n\t", nil)
		require.ErrorIs(t, err, ErrEmptyRender)
	})
}

// TestPickVariant pins the date rotation (ADR-0017 §1): index = (days since
// 1970-01-01) mod (variant count), on the civil date alone.
func TestPickVariant(t *testing.T) {
	three, err := Parse(KindWorkoutFollowup, []byte("first\n---\nsecond\n---\nthird"))
	require.NoError(t, err)
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	t.Run("same_date_same_variant", func(t *testing.T) {
		base := three.Pick(day(time.March, 14, time.UTC))
		assert.Equal(t, base, three.Pick(time.Date(2026, time.March, 14, 0, 0, 0, 0, time.UTC)))
		assert.Equal(t, base, three.Pick(time.Date(2026, time.March, 14, 23, 59, 59, 0, ny)),
			"only the civil date matters, not the time of day or the location")
		assert.Equal(t, base, three.Pick(day(time.March, 14, time.UTC)), "picking is stable")
	})

	t.Run("consecutive_days_rotate", func(t *testing.T) {
		// The worked example in ADR-0017 §1 and usage/workout.md: Monday
		// 2026-01-05 is day 20458.
		assert.Equal(t, "second", three.Pick(day(time.January, 5, ny)))
		assert.Equal(t, "third", three.Pick(day(time.January, 6, ny)))
		assert.Equal(t, "first", three.Pick(day(time.January, 7, ny)))
		assert.Equal(t, "second", three.Pick(day(time.January, 8, ny)))
		// Rotation runs on across a month and a year boundary, and before 1970.
		assert.Equal(t, 0, variantIndex(time.Date(1970, time.January, 1, 0, 0, 0, 0, time.UTC), 3))
		assert.Equal(t, 2, variantIndex(time.Date(1969, time.December, 31, 0, 0, 0, 0, time.UTC), 3))
	})

	t.Run("single_variant_always", func(t *testing.T) {
		one, perr := Parse(KindWorkoutFollowup, []byte("only one"))
		require.NoError(t, perr)
		for d := 1; d <= 10; d++ {
			assert.Equal(t, "only one", one.Pick(day(time.February, d, ny)))
		}
		assert.Empty(t, Template{}.Pick(day(time.February, 1, ny)), "the zero value picks nothing")
	})
}

// TestLoad pins the file seam: an empty path is the embedded default, an
// explicit path is read exactly, and an unreadable path is an unreadable
// refusal carrying the operating-system error.
func TestLoad(t *testing.T) {
	def, err := Load(KindWeighIn, "")
	require.NoError(t, err)
	assert.Equal(t, []string{weighInDefaultText}, def.Variants(), "an empty path uses the generic default")

	dir := t.TempDir()
	path := filepath.Join(dir, "followup.md")
	require.NoError(t, os.WriteFile(path, []byte("Mine, one\n---\nMine, two\n"), 0o600))
	got, err := Load(KindWorkoutFollowup, path)
	require.NoError(t, err)
	assert.Equal(t, []string{"Mine, one", "Mine, two"}, got.Variants(), "an explicit path is read as written")

	_, err = Load(KindWorkoutFollowup, filepath.Join(dir, "missing.md"))
	msg := requireRefusal(t, err, RuleUnreadable, 0)
	assert.True(t, strings.HasPrefix(msg, "cannot read the template file: "), msg)

	_, err = Load(KindWeighIn, dir)
	requireRefusal(t, err, RuleUnreadable, 0)

	bad := filepath.Join(dir, "bad.md")
	require.NoError(t, os.WriteFile(bad, []byte("{{weight_today}}"), 0o600))
	_, err = Load(KindWeighIn, bad)
	requireRefusal(t, err, RuleUnknownPlaceholder, 1)

	_, err = Load(Kind("nope"), "")
	require.Error(t, err)
}

// TestCheckFile pins the validate-side read: one unreadable problem for a file
// that cannot be read, every refusal for one that can, and nil when clean.
func TestCheckFile(t *testing.T) {
	dir := t.TempDir()
	assert.Nil(t, CheckFile(KindWeighIn, ""), "the embedded default is clean")

	problems := CheckFile(KindWeighIn, filepath.Join(dir, "missing.md"))
	require.Len(t, problems, 1)
	assert.Equal(t, RuleUnreadable, problems[0].Rule)

	two := filepath.Join(dir, "two.md")
	require.NoError(t, os.WriteFile(two, []byte("{{a}}\n{{b}}\n"), 0o600))
	assert.Len(t, CheckFile(KindWorkoutFollowup, two), 2)

	clean := filepath.Join(dir, "clean.md")
	require.NoError(t, os.WriteFile(clean, []byte("Hi\n---\nHello"), 0o600))
	assert.Nil(t, CheckFile(KindWorkoutFollowup, clean))
}

// TestDefaultTemplatesParseClean: every embedded generic default parses with no
// refusal, so an empty template path always renders.
func TestDefaultTemplatesParseClean(t *testing.T) {
	for _, kind := range []Kind{KindWorkoutFollowup, KindWeighIn} {
		t.Run(string(kind), func(t *testing.T) {
			raw := Default(kind)
			require.NotEmpty(t, raw)
			assert.Nil(t, Check(kind, raw))
			tpl, err := Parse(kind, raw)
			require.NoError(t, err)
			for _, v := range tpl.Variants() {
				rendered, rerr := Render(v, map[string]string{PlaceholderLastWeight: "170.2 lb", PlaceholderLastDate: "Jan 3"})
				require.NoError(t, rerr)
				assert.NotEmpty(t, rendered)
			}
		})
	}

	follow, err := Parse(KindWorkoutFollowup, Default(KindWorkoutFollowup))
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(follow.Variants()), 2, "the follow-up default rotates")
	for _, v := range follow.Variants() {
		assert.Contains(t, v, "lucid workout log", "each follow-up variant points at the log verb")
		assert.NotContains(t, strings.ToLower(v), "streak")
	}

	assert.Equal(t, weighInDefaultText+"\n", string(Default(KindWeighIn)), "the weigh-in default matches the documented text")
	assert.Nil(t, Default(Kind("nope")))

	copyA := Default(KindWeighIn)
	copyA[0] = 'X'
	assert.Equal(t, byte('W'), Default(KindWeighIn)[0], "Default returns a copy")
}

// TestPlaceholdersAndErrors pins the closed placeholder sets and the log
// rendering of a refusal.
func TestPlaceholdersAndErrors(t *testing.T) {
	assert.Equal(t, []string{"last_weight", "last_date"}, Placeholders(KindWeighIn))
	assert.Empty(t, Placeholders(KindWorkoutFollowup))
	assert.Empty(t, Placeholders(Kind("nope")))
	p := Placeholders(KindWeighIn)
	p[0] = "mutated"
	assert.Equal(t, "last_weight", Placeholders(KindWeighIn)[0], "Placeholders returns a copy")

	withLine := &TemplateError{Line: 4, Rule: RuleTooLong, Msg: "a variant is over 1,900 characters"}
	assert.Equal(t, "nudge: too-long at line 4: a variant is over 1,900 characters", withLine.Error())
	noLine := &TemplateError{Rule: RuleEmptyTemplate, Msg: "the template is empty"}
	assert.Equal(t, "nudge: empty-template: the template is empty", noLine.Error())
	assert.NotErrorIs(t, withLine, ErrEmptyRender)
}
