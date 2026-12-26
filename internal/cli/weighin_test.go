package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/observations"
	"github.com/mrz1836/lucid/internal/storage"
)

// weighInCLIMark is Saturday 2026-01-03 09:30 — inside the 6-hour window after
// the default Saturday 09:00 mark.
func weighInCLIMark() time.Time { return time.Date(2026, 1, 3, 9, 30, 0, 0, time.UTC) }

// weighInCLIText is the generic built-in weigh-in rendered with the synthetic
// 170.2 lb reading on Jan 2.
const weighInCLIText = `Weekly weigh-in — step on the scale before breakfast.
Last reading: 170.2 lb (Jan 2)
Log it with: lucid obs measurement weight <value> <unit>`

// enableWeighIn scaffolds an isolated home, turns the weigh_in block on at the
// default Saturday 09:00 mark with the generic built-in template, and pins the
// CLI clock inside the window. It returns the home.
func enableWeighIn(t *testing.T) string {
	t.Helper()
	home := isolatedHome(t)
	_, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, "init")
	require.NoError(t, err, stderr)

	a := storage.New(home)
	cfg, err := a.LoadConfig()
	require.NoError(t, err)
	cfg.WeighIn.Enabled = true
	require.NoError(t, a.SaveConfig(cfg))

	pinClock(t, weighInCLIMark())
	return home
}

// appendWeight hand-appends one synthetic weight reading on its logical date.
func appendWeight(t *testing.T, home, date, value string) {
	t.Helper()
	at := date + "T08:00:00Z"
	_, err := storage.New(home).AppendObservation(observations.Event{
		Schema:              observations.Schema,
		Kind:                observations.KindMeasurement,
		RecordedAt:          at,
		OccurredAt:          at,
		OccurredAtPrecision: observations.PrecisionExact,
		LogicalDate:         date,
		Source:              observations.SourceMicrolog,
		Payload:             map[string]any{"metric": "weight", "value": value, "unit": "lb"},
	})
	require.NoError(t, err)
}

// decodeWeighInJSON decodes the verb's --json object and asserts its key set is
// exactly {date, would_send, skip_reason, text}.
func decodeWeighInJSON(t *testing.T, out string) weighInJSON {
	t.Helper()
	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(out), &raw), "output: %s", out)
	assert.Len(t, raw, 4, "exactly {date, would_send, skip_reason, text}")
	for _, k := range []string{"date", "would_send", "skip_reason", "text"} {
		assert.Contains(t, raw, k)
	}
	var got weighInJSON
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	return got
}

// TestWeighInCmd covers the verb's binding behaviors: a dry run prints the
// weigh-in with the last reading and emits the documented JSON, touching
// nothing; and --deliver with --dry-run is a usage error.
func TestWeighInCmd(t *testing.T) {
	t.Run("dry_run_json", func(t *testing.T) {
		home := enableWeighIn(t)
		withFailingProvider(t) // the weigh-in never builds a provider
		appendWeight(t, home, "2026-01-01", "168.9")
		appendWeight(t, home, "2026-01-02", "170.2")

		out, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, "weigh-in", "fire", "--json")
		require.NoError(t, err, stderr)
		assert.Empty(t, stderr, "an enabled weigh-in warns nothing")
		assert.Equal(t, weighInJSON{Date: "2026-01-03", WouldSend: true, Text: weighInCLIText}, decodeWeighInJSON(t, out))

		human, _, err := runRoot(t, BuildInfo{Version: "dev"}, "weigh-in", "fire", "--dry-run")
		require.NoError(t, err)
		assert.Equal(t, weighInCLIText+"\n", human, "a dry run prints exactly the message it would send")

		_, err = os.Stat(filepath.Join(home, "engine", "companion", "receipt_weigh_in.json"))
		assert.True(t, os.IsNotExist(err), "a dry run writes no receipt")
	})

	t.Run("deliver_and_dry_run_exclusive", func(t *testing.T) {
		enableWeighIn(t)

		_, _, err := runRoot(t, BuildInfo{Version: "dev"}, "weigh-in", "fire", "--deliver", "--dry-run")
		require.Error(t, err)
		assert.Equal(t, ExitUsage, exitCodeForError(err), "--deliver and --dry-run are mutually exclusive")

		_, _, err = runRoot(t, BuildInfo{Version: "dev"}, "weigh-in", "fire", "extra")
		require.Error(t, err)
		assert.Equal(t, ExitUsage, exitCodeForError(err), "fire takes no argument")

		root := newRootCmd(BuildInfo{Version: "dev"})
		cmd, _, err := root.Find([]string{"weigh-in", "fire"})
		require.NoError(t, err)
		assert.Equal(t, "fire", cmd.Name())
		assert.NotNil(t, cmd.Flags().Lookup(weighInFlagDeliver))
		assert.NotNil(t, cmd.Flags().Lookup(weighInFlagDryRun))
	})
}

// TestWeighInCmd_NoReadingDropsLine: with no weight reading the last-reading
// line is dropped and the weigh-in still would send.
func TestWeighInCmd_NoReadingDropsLine(t *testing.T) {
	enableWeighIn(t)

	out, _, err := runRoot(t, BuildInfo{Version: "dev"}, "weigh-in", "fire", "--json")
	require.NoError(t, err)
	assert.Equal(t, weighInJSON{
		Date: "2026-01-03", WouldSend: true,
		Text: "Weekly weigh-in — step on the scale before breakfast.\nLog it with: lucid obs measurement weight <value> <unit>",
	}, decodeWeighInJSON(t, out))
}

// TestWeighInCmd_PastCutoff: outside the 6-hour window after the mark the dry
// run reports the past-cutoff skip; it never alerts and never reads the
// channel.
func TestWeighInCmd_PastCutoff(t *testing.T) {
	enableWeighIn(t)
	pinClock(t, time.Date(2026, 1, 3, 20, 0, 0, 0, time.UTC))

	out, _, err := runRoot(t, BuildInfo{Version: "dev"}, "weigh-in", "fire")
	require.NoError(t, err, "a skip is not an error")
	assert.Equal(t, "skipped: past-cutoff\n", out)

	jout, _, err := runRoot(t, BuildInfo{Version: "dev"}, "weigh-in", "fire", "--json")
	require.NoError(t, err)
	assert.Equal(t, weighInJSON{Date: "2026-01-03", SkipReason: "past-cutoff"}, decodeWeighInJSON(t, jout))
}

// TestWeighInCmd_OffWarns: with weigh_in off the verb still previews, warning on
// stderr that the scheduler will not send the weigh-in.
func TestWeighInCmd_OffWarns(t *testing.T) {
	home := enableWeighIn(t)
	a := storage.New(home)
	cfg, err := a.LoadConfig()
	require.NoError(t, err)
	cfg.WeighIn.Enabled = false
	require.NoError(t, a.SaveConfig(cfg))

	out, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, "weigh-in", "fire")
	require.NoError(t, err)
	assert.Contains(t, out, "Weekly weigh-in", "the preview still renders")
	assert.Equal(t, "warning: weigh_in.enabled is false — the scheduler will not send the weigh-in\n", stderr)
}

// TestWeighInCmd_TemplateErrorOnStderr: a refused template is a runtime error —
// exit 1, the reason (naming the key) on stderr, nothing sent.
func TestWeighInCmd_TemplateErrorOnStderr(t *testing.T) {
	home := enableWeighIn(t)
	tpl := filepath.Join(t.TempDir(), "weigh-in.md")
	require.NoError(t, os.WriteFile(tpl, []byte("Today: {{weight_today}}\n"), 0o600))
	a := storage.New(home)
	cfg, err := a.LoadConfig()
	require.NoError(t, err)
	cfg.WeighIn.Template = tpl
	require.NoError(t, a.SaveConfig(cfg))

	out, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, "weigh-in", "fire")
	require.Error(t, err)
	assert.Equal(t, ExitErr, exitCodeForError(err))
	assert.Empty(t, out)
	assert.Contains(t, stderr, "lucid weigh-in fire:")
	assert.Contains(t, stderr, "weigh_in.template")
	assert.Contains(t, stderr, "unknown-placeholder")
}

// TestWeighInCmd_DeliverNeedsTransport: --deliver without the Discord
// environment fails before any send, prints the reason on stderr, and writes no
// receipt.
func TestWeighInCmd_DeliverNeedsTransport(t *testing.T) {
	home := enableWeighIn(t)
	t.Setenv("LUCID_HARNESS_TOKEN", "")
	t.Setenv("LUCID_USER_CHANNEL_ID", "")
	t.Setenv("LUCID_WITNESS_CHANNEL_ID", "")

	_, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, "weigh-in", "fire", "--deliver")
	require.Error(t, err)
	assert.Equal(t, ExitErr, exitCodeForError(err))
	assert.Contains(t, stderr, "lucid weigh-in fire:", "a runtime error is reported on stderr")
	_, serr := os.Stat(filepath.Join(home, "engine", "companion", "receipt_weigh_in.json"))
	assert.True(t, os.IsNotExist(serr), "a failed deliver writes no receipt")
}
