package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/contact"
	"github.com/mrz1836/lucid/internal/contactdaily"
	"github.com/mrz1836/lucid/internal/storage"
)

// setContactDaily turns the contact_daily block on in the isolated home at the
// default 07:30 mark, with the all-clear line as given.
func setContactDaily(t *testing.T, home string, allClear bool) {
	t.Helper()
	a := storage.New(home)
	cfg, err := a.LoadConfig()
	require.NoError(t, err)
	cfg.ContactDaily.Enabled = true
	cfg.ContactDaily.Time = "07:30"
	cfg.ContactDaily.AllClear = allClear
	require.NoError(t, a.SaveConfig(cfg))
}

// decodeContactDailyJSON decodes the verb's --json object and asserts its key
// set is exactly {date, would_send, skip_reason, text}.
func decodeContactDailyJSON(t *testing.T, out string) contactDailyJSON {
	t.Helper()
	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(out), &raw), "output: %s", out)
	assert.Len(t, raw, 4, "exactly {date, would_send, skip_reason, text}")
	for _, k := range []string{"date", "would_send", "skip_reason", "text"} {
		assert.Contains(t, raw, k)
	}
	var got contactDailyJSON
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	return got
}

// TestContactDailyCmd covers the verb's binding behaviors on the usage doc's
// week, read on Wednesday 2026-11-04 at 10:00 — inside the 6-hour window after
// the 07:30 mark: a dry run prints the fixed note and emits the documented JSON,
// and an empty day without the all-clear line reports the nothing-due skip.
func TestContactDailyCmd(t *testing.T) {
	nov4 := ctClock(time.November, 4)
	wantNote := `🎂 Birthday today: Jordan Lee — a good day to reach out.

**Still open from before**
- Alex Kim (every 2 weeks), not logged yet

**Due this week**
- Sam Rivera (every 4 weeks), not logged yet`

	t.Run("dry_run_json", func(t *testing.T) {
		home := isolatedHome(t)
		seedDueWeek(t)
		setContactDaily(t, home, false)
		withFailingProvider(t) // the note never builds a provider

		out, stderr, err := runContact(t, nov4, "contact", "daily", "--json")
		require.NoError(t, err, stderr)
		assert.Empty(t, stderr, "an enabled note warns nothing")
		assert.Equal(t, contactDailyJSON{Date: "2026-11-04", WouldSend: true, Text: wantNote}, decodeContactDailyJSON(t, out))

		human, _, err := runContact(t, nov4, "contact", "daily", "--dry-run")
		require.NoError(t, err)
		assert.Equal(t, wantNote+"\n", human, "a dry run prints exactly the note it would send")
		assert.NotContains(t, human, "Coming up", "coming up next week never shows")

		_, err = os.Stat(filepath.Join(home, "contacts", "daily_receipt.json"))
		assert.True(t, os.IsNotExist(err), "a dry run writes no receipt")
	})

	t.Run("nothing_due_without_all_clear", func(t *testing.T) {
		home := isolatedHome(t)
		seedPeople(t, "Riley Moss=1990-11-06") // a birthday later this week only
		setContactDaily(t, home, false)

		out, _, err := runContact(t, nov4, "contact", "daily", "--json")
		require.NoError(t, err, "a skip is not an error")
		assert.Equal(t, contactDailyJSON{Date: "2026-11-04", SkipReason: contactdaily.SkipNothingDue}, decodeContactDailyJSON(t, out))

		human, _, err := runContact(t, nov4, "contact", "daily")
		require.NoError(t, err)
		assert.Equal(t, "skipped: nothing-due\n", human)

		setContactDaily(t, home, true)
		out, _, err = runContact(t, nov4, "contact", "daily", "--json")
		require.NoError(t, err)
		assert.Equal(t, contactDailyJSON{Date: "2026-11-04", WouldSend: true, Text: contact.DailyAllClear},
			decodeContactDailyJSON(t, out), "with all_clear on the same day posts the one fixed line")
	})
}

// TestContactDailyCmd_PastCutoff: outside the 6-hour window after the mark the
// dry run reports the past-cutoff skip; it never alerts and never reads the
// channel.
func TestContactDailyCmd_PastCutoff(t *testing.T) {
	home := isolatedHome(t)
	seedDueWeek(t)
	setContactDaily(t, home, false)

	evening := time.Date(2026, 11, 4, 20, 0, 0, 0, time.FixedZone("EDT", -4*3600))
	out, _, err := runContact(t, evening, "contact", "daily")
	require.NoError(t, err)
	assert.Equal(t, "skipped: past-cutoff\n", out)
}

// TestContactDailyCmd_OffWarns: with contact_daily off the verb still previews,
// warning on stderr that the scheduler will not send the note.
func TestContactDailyCmd_OffWarns(t *testing.T) {
	isolatedHome(t)
	seedDueWeek(t)

	out, stderr, err := runContact(t, ctClock(time.November, 4), "contact", "daily")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(out, contact.DailyBirthdayPrefix+"Jordan Lee"), "the preview still renders: %q", out)
	assert.Equal(t, "warning: contact_daily.enabled is false — the scheduler will not send the daily note\n", stderr)
}

// TestContactDailyCmd_FlagsAndArgs: --deliver with --dry-run, and any argument,
// are usage errors (exit 2); `daily` is a subcommand, so it shadows a person
// literally named "daily".
func TestContactDailyCmd_FlagsAndArgs(t *testing.T) {
	isolatedHome(t)
	nov4 := ctClock(time.November, 4)

	_, _, err := runContact(t, nov4, "contact", "daily", "--deliver", "--dry-run")
	require.Error(t, err)
	assert.Equal(t, ExitUsage, exitCodeForError(err), "--deliver and --dry-run are mutually exclusive")

	_, _, err = runContact(t, nov4, "contact", "daily", "Sam Rivera")
	require.Error(t, err)
	assert.Equal(t, ExitUsage, exitCodeForError(err), "daily takes no subject")

	root := newRootCmd(BuildInfo{Version: "dev"})
	cmd, _, err := root.Find([]string{"contact", "daily"})
	require.NoError(t, err)
	assert.Equal(t, "daily", cmd.Name(), "`contact daily` always runs the daily note")
	assert.NotNil(t, cmd.Flags().Lookup(flagContactDeliver))
	assert.NotNil(t, cmd.Flags().Lookup(flagContactDryRun))
}

// TestContactDailyCmd_DeliverNeedsTransport: --deliver without the Discord
// environment fails before any send, prints the reason on stderr, and writes no
// receipt.
func TestContactDailyCmd_DeliverNeedsTransport(t *testing.T) {
	home := isolatedHome(t)
	seedDueWeek(t)
	setContactDaily(t, home, false)
	t.Setenv("LUCID_HARNESS_TOKEN", "")
	t.Setenv("LUCID_USER_CHANNEL_ID", "")
	t.Setenv("LUCID_WITNESS_CHANNEL_ID", "")

	_, stderr, err := runContact(t, ctClock(time.November, 4), "contact", "daily", "--deliver")
	require.Error(t, err)
	assert.Equal(t, ExitErr, exitCodeForError(err))
	assert.Contains(t, stderr, "lucid contact daily:", "a runtime error is reported on stderr")
	_, serr := os.Stat(filepath.Join(home, "contacts", "daily_receipt.json"))
	assert.True(t, os.IsNotExist(serr), "a failed deliver writes no receipt")
}
