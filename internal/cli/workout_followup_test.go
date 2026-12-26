package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/config"
	"github.com/mrz1836/lucid/internal/storage"
	"github.com/mrz1836/lucid/internal/workout"
)

// followupCLIText is the synthetic follow-up template the verb tests render; no
// personal copy ever enters a test.
const followupCLIText = "Afternoon check: did today's session happen?"

// enableFollowupSurface sets up the workout surface with the afternoon
// follow-up on at 16:00 every day over a synthetic one-variant template, and
// pins the CLI clock to Monday 2026-07-20 16:05 — inside the window.
func enableFollowupSurface(t *testing.T) string {
	t.Helper()
	home := enableWorkoutSurface(t)
	tpl := filepath.Join(t.TempDir(), "followup.md")
	require.NoError(t, os.WriteFile(tpl, []byte(followupCLIText+"\n"), 0o600))

	a := storage.New(home)
	cfg, err := a.LoadConfig()
	require.NoError(t, err)
	cfg.Workout.FollowupTime = "16:00"
	cfg.Workout.FollowupTemplate = tpl
	require.NoError(t, a.SaveConfig(cfg))

	pinClock(t, time.Date(2026, 7, 20, 16, 5, 0, 0, time.UTC))
	return home
}

// pinClock fixes the CLI clock seam at now for the test.
func pinClock(t *testing.T, now time.Time) {
	t.Helper()
	prev := clockNow
	clockNow = func() time.Time { return now }
	t.Cleanup(func() { clockNow = prev })
}

// decodeFollowupJSON decodes the verb's --json object.
func decodeFollowupJSON(t *testing.T, out string) workoutFollowupJSON {
	t.Helper()
	var got workoutFollowupJSON
	require.NoError(t, json.Unmarshal([]byte(out), &got), "output: %s", out)
	return got
}

// TestWorkoutFollowupCmd covers the verb's three binding behaviors: a dry run
// that would send prints the message, a logged day reports the workout-logged
// skip under --json, and --deliver with --dry-run is a usage error.
func TestWorkoutFollowupCmd(t *testing.T) {
	t.Run("dry_run_would_send", func(t *testing.T) {
		enableFollowupSurface(t)
		withFailingProvider(t) // the follow-up never builds a provider

		out, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, "workout", "followup")
		require.NoError(t, err)
		assert.Equal(t, followupCLIText+"\n", out, "a dry run prints exactly the message it would send")
		assert.Empty(t, stderr, "an on follow-up warns nothing")

		jout, _, err := runRoot(t, BuildInfo{Version: "dev"}, "workout", "followup", "--dry-run", "--json")
		require.NoError(t, err)
		got := decodeFollowupJSON(t, jout)
		assert.Equal(t, workoutFollowupJSON{Date: "2026-07-20", WouldSend: true, Text: followupCLIText}, got)
	})

	t.Run("dry_run_logged_skip_json", func(t *testing.T) {
		enableFollowupSurface(t)
		_, _, err := runRoot(t, BuildInfo{Version: "dev"}, "workout", "log", "--type", "legs", "--duration", "30")
		require.NoError(t, err)

		out, _, err := runRoot(t, BuildInfo{Version: "dev"}, "workout", "followup", "--json")
		require.NoError(t, err)
		assert.Equal(t, workoutFollowupJSON{Date: "2026-07-20", WouldSend: false, SkipReason: workout.SkipWorkoutLogged}, decodeFollowupJSON(t, out))

		var raw map[string]any
		require.NoError(t, json.Unmarshal([]byte(out), &raw))
		assert.Len(t, raw, 4, "exactly {date, would_send, skip_reason, text}")
		assert.Contains(t, raw, "text")

		human, _, err := runRoot(t, BuildInfo{Version: "dev"}, "workout", "followup")
		require.NoError(t, err)
		assert.Equal(t, "skipped: workout-logged\n", human)
	})

	t.Run("deliver_and_dry_run_exclusive", func(t *testing.T) {
		enableFollowupSurface(t)
		_, _, err := runRoot(t, BuildInfo{Version: "dev"}, "workout", "followup", "--deliver", "--dry-run")
		require.Error(t, err)
	})
}

// TestWorkoutFollowupCmd_Registered proves `followup` is wired under `workout`
// with the deliver/dry-run flags.
func TestWorkoutFollowupCmd_Registered(t *testing.T) {
	root := newRootCmd(BuildInfo{Version: "dev"})
	cmd, _, err := root.Find([]string{"workout", "followup"})
	require.NoError(t, err)
	assert.Equal(t, "followup", cmd.Name())
	assert.NotNil(t, cmd.Flags().Lookup(workoutFlagDeliver))
	assert.NotNil(t, cmd.Flags().Lookup(workoutFlagDryRun))

	root.SetArgs([]string{"workout", "followup", "extra"})
	require.Error(t, root.Execute(), "followup takes no arguments")
}

// TestWorkoutFollowupCmd_PastCutoff: outside the 3-hour window the dry run
// reports the past-cutoff skip and never alerts.
func TestWorkoutFollowupCmd_PastCutoff(t *testing.T) {
	enableFollowupSurface(t)
	pinClock(t, time.Date(2026, 7, 20, 20, 0, 0, 0, time.UTC))

	out, _, err := runRoot(t, BuildInfo{Version: "dev"}, "workout", "followup")
	require.NoError(t, err)
	assert.Equal(t, "skipped: past-cutoff\n", out)
}

// TestWorkoutFollowupCmd_OffWarns: with the follow-up off the verb still
// previews, warning on stderr that the scheduler will not send it.
func TestWorkoutFollowupCmd_OffWarns(t *testing.T) {
	home := enableFollowupSurface(t)
	a := storage.New(home)
	cfg, err := a.LoadConfig()
	require.NoError(t, err)
	cfg.Workout.FollowupTime = ""
	require.NoError(t, a.SaveConfig(cfg))

	out, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, "workout", "followup")
	require.NoError(t, err)
	assert.Equal(t, followupCLIText+"\n", out)
	assert.Contains(t, stderr, "workout.followup_time is empty — the scheduler will not send the follow-up")

	cfg.Workout = config.WorkoutConfig{}
	require.NoError(t, a.SaveConfig(cfg))
	_, stderr, err = runRoot(t, BuildInfo{Version: "dev"}, "workout", "followup")
	require.NoError(t, err)
	assert.Contains(t, stderr, "workout.enabled is false — the scheduler will not send the follow-up")
}

// TestWorkoutFollowupCmd_TemplateErrorFails: an unusable template is a runtime
// error naming the key, and nothing is sent.
func TestWorkoutFollowupCmd_TemplateErrorFails(t *testing.T) {
	home := enableFollowupSurface(t)
	a := storage.New(home)
	cfg, err := a.LoadConfig()
	require.NoError(t, err)
	cfg.Workout.FollowupTemplate = filepath.Join(t.TempDir(), "missing.md")
	require.NoError(t, a.SaveConfig(cfg))

	_, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, "workout", "followup")
	require.Error(t, err)
	assert.Equal(t, 1, exitCodeForError(err), "a template failure is a runtime error")
	assert.Contains(t, err.Error(), "workout.followup_template")
	assert.Contains(t, stderr, "lucid workout followup:", "a runtime error is reported on stderr")
	assert.Contains(t, stderr, "workout.followup_template", "the stderr reason names the key")
}

// TestWorkoutFollowupCmd_DeliverWithoutEnv_Errors proves --deliver fails loudly
// when the Discord transport cannot be built from the environment.
func TestWorkoutFollowupCmd_DeliverWithoutEnv_Errors(t *testing.T) {
	enableFollowupSurface(t)
	t.Setenv("LUCID_HARNESS_TOKEN", "")
	t.Setenv("LUCID_USER_CHANNEL_ID", "")

	_, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, "workout", "followup", "--deliver")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "lucid workout followup:")
	assert.Contains(t, stderr, "lucid workout followup:", "the transport failure is reported on stderr")
}

// TestWorkoutFollowupCmd_BootError proves the verb surfaces a boot failure
// before it decides anything.
func TestWorkoutFollowupCmd_BootError(t *testing.T) {
	unscaffoldableHome(t)
	_, _, err := runRoot(t, BuildInfo{Version: "dev"}, "workout", "followup")
	require.Error(t, err)
}

// TestRenderWorkoutFollowup covers the human renderings of each outcome.
func TestRenderWorkoutFollowup(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, renderWorkoutFollowup(&buf, workout.FollowupOutcome{Skipped: true, SkipReason: "already-delivered"}))
	assert.Equal(t, "skipped: already-delivered\n", buf.String())

	buf.Reset()
	require.NoError(t, renderWorkoutFollowup(&buf, workout.FollowupOutcome{Delivered: true, MessageID: "msg-7", Text: "hello"}))
	assert.Equal(t, "hello\n(delivered — message msg-7)\n", buf.String())
}
