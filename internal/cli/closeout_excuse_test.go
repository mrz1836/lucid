package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/router"
	"github.com/mrz1836/lucid/internal/storage"
)

// The excused-link CLI tests run against a synthetic chain: read is the
// survival link, stretch is marked excusable and lights-out is not. A variant
// marks lights-out excusable too, for the cases that excuse two links at once.
// Reasons are the generic "travel" and "guest room".

// excuseCLIChainOpts shapes the synthetic chain.json a test writes.
type excuseCLIChainOpts struct {
	lightsOutExcusable bool
	budget             string // the raw excuse_budget member, e.g. `{"per_link": 1, "window_days": 30}`
	readExtra          string // extra JSON members on the read link, e.g. `"excusable": true`
	stretchExcusable   string // the raw excusable value on stretch; "true" when empty
}

// excuseCLIChain renders the synthetic chain.json for opts.
func excuseCLIChain(opts excuseCLIChainOpts) string {
	stretch := opts.stretchExcusable
	if stretch == "" {
		stretch = "true"
	}
	read := `{ "key": "read", "name": "Read in bed", "floor": "one page" }`
	if opts.readExtra != "" {
		read = `{ "key": "read", "name": "Read in bed", "floor": "one page", ` + opts.readExtra + ` }`
	}
	lightsOut := `{ "key": "lights-out", "name": "Lights out", "floor": "lights off by midnight" }`
	if opts.lightsOutExcusable {
		lightsOut = `{ "key": "lights-out", "name": "Lights out", "floor": "lights off by midnight", "excusable": true }`
	}
	budget := ""
	if opts.budget != "" {
		budget = `"excuse_budget": ` + opts.budget + ",\n  "
	}
	return `{
  "version": 1,
  "chain_id": "evening_chain",
  "label": "Read. Stretch. Lights out.",
  "bell_time": "19:00",
  "rollover": "04:00",
  "backfill_window_days": 7,
  "links": [
    ` + read + `,
    { "key": "stretch", "name": "Stretch", "floor": "one stretch", "excusable": ` + stretch + ` },
    ` + lightsOut + `
  ],
  "survival_link": "read",
  ` + budget + `"chain_start": null,
  "footprint_cap_minutes": 30,
  "slo": { "isolated_miss_budget_per_30d": 4, "gate_threshold": 0.85, "gates": [30, 60, 90] },
  "bell": { "enabled": true },
  "escalation": { "l1_enabled": true, "l2_enabled": false, "tripwire_time": "06:00" },
  "away_mode": null,
  "profiles": {}
}
`
}

// excuseCLIHome scaffolds an isolated Ledger through the CLI and writes the
// synthetic chain over the default — the sanctioned hand-edit — with the clock
// pinned to the evening of 2026-12-20, after the bell.
func excuseCLIHome(t *testing.T, opts excuseCLIChainOpts) string {
	t.Helper()
	t.Setenv("LUCID_REFUSE_REAL_HOME", "1")
	t.Setenv("LUCID_NO_UPDATE_CHECK", "1")
	home := isolatedHome(t)
	withClock(t, time.Date(2026, time.December, 20, 22, 0, 0, 0, time.UTC))
	_, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, "day")
	require.NoErrorf(t, err, "scaffold: %s", stderr)
	require.NoError(t, os.WriteFile(filepath.Join(home, "engine", "chain.json"), []byte(excuseCLIChain(opts)), 0o600))
	return home
}

// excuseCLIHashes maps every file under home to its sha256 — the "nothing was
// saved" witness every refusal is held to.
func excuseCLIHashes(t *testing.T, home string) map[string]string {
	t.Helper()
	sums := map[string]string{}
	err := filepath.WalkDir(home, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil || d.IsDir() {
			return werr
		}
		b, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		rel, rerr := filepath.Rel(home, path)
		if rerr != nil {
			return rerr
		}
		sum := sha256.Sum256(b)
		sums[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	require.NoError(t, err)
	return sums
}

// excuseCLIDay reads a day record, folded, through the storage adapter.
func excuseCLIDay(t *testing.T, dayID string) engine.DayRecord {
	t.Helper()
	store, err := storage.Open()
	require.NoError(t, err)
	rec, found, err := store.ReadEngineDayFolded(dayID)
	require.NoError(t, err)
	require.Truef(t, found, "day %s should exist", dayID)
	return rec
}

// excuseCLIFile writes text to a temp file and returns its path.
func excuseCLIFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "excuses.txt")
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	return path
}

// excuseCLIRun runs one lucid command and returns stdout, stderr and the exit
// code.
func excuseCLIRun(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	stdout, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, args...)
	return stdout, stderr, exitCodeForError(err)
}

// TestCloseoutExcuseFlags covers the accepted excused close-outs: one excuse
// from --excuse, several, from a file or stdin, both sources at once, a
// shell-hostile reason through a file, a close-out over its excuse budget,
// the sealed-day hint, and the today and --day forms.
func TestCloseoutExcuseFlags(t *testing.T) {
	t.Run("e_accepted", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{})
		out, errOut, code := excuseCLIRun(t, "closeout", "dex", "4", "quiet", "night", "away", "--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Equal(t, "Closed out 2026-12-20 — streak 1. Excused: stretch.\n", out)
		rec := excuseCLIDay(t, "day_2026_12_20")
		assert.Equal(t, engine.StatusExcused, rec.Links["stretch"])
		assert.Equal(t, map[string]string{"stretch": "travel"}, rec.Excuses)
		assert.False(t, rec.FloorDay)
	})

	t.Run("repeatable_excuse", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{lightsOutExcusable: true})
		out, errOut, code := excuseCLIRun(t, "closeout", "dee", "4", "away",
			"--excuse", "stretch:travel", "--excuse", "lights-out: guest room")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Equal(t, "Closed out 2026-12-20 — streak 1. Excused: stretch, lights-out.\n", out)
		assert.Equal(t, map[string]string{"stretch": "travel", "lights-out": "guest room"},
			excuseCLIDay(t, "day_2026_12_20").Excuses)
	})

	t.Run("excuse_file_path", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{})
		f := excuseCLIFile(t, "\nstretch: guest room\n\n")
		_, errOut, code := excuseCLIRun(t, "closeout", "dex", "4", "away", "--excuse-file", f)
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Equal(t, map[string]string{"stretch": "guest room"}, excuseCLIDay(t, "day_2026_12_20").Excuses)
	})

	t.Run("excuse_file_stdin", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{})
		_, errOut, err := runRootWithStdin(t, "stretch: travel\n", "closeout", "dex", "4", "away", "--excuse-file", "-")
		require.NoErrorf(t, err, "stderr: %s", errOut)
		assert.Equal(t, map[string]string{"stretch": "travel"}, excuseCLIDay(t, "day_2026_12_20").Excuses)
	})

	t.Run("mixed_sources", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{lightsOutExcusable: true})
		f := excuseCLIFile(t, "lights-out: guest room\n")
		journal := excuseCLIFile(t, "away for the night\n")
		out, errOut, code := excuseCLIRun(t, "closeout", "dee", "3", "--journal-file", journal,
			"--excuse", "stretch:travel", "--excuse-file", f)
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Contains(t, out, "Excused: stretch, lights-out.")
		assert.Equal(t, map[string]string{"stretch": "travel", "lights-out": "guest room"},
			excuseCLIDay(t, "day_2026_12_20").Excuses)
	})

	t.Run("shell_hostile_reason_via_file", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{})
		reason := `guest room; no floor & no mat | "quiet" 'house' (late) $(none) ` + "`x`" + ` a:b`
		f := excuseCLIFile(t, "stretch: "+reason+"\n")
		_, errOut, code := excuseCLIRun(t, "closeout", "dex", "4", "away", "--excuse-file", f)
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Equal(t, reason, excuseCLIDay(t, "day_2026_12_20").Excuses["stretch"],
			"every metacharacter, and a second colon, arrives whole")
	})

	t.Run("over_budget_still_accepted", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{budget: `{"per_link": 1, "window_days": 30}`})
		withClock(t, time.Date(2026, time.December, 18, 22, 0, 0, 0, time.UTC))
		_, errOut, code := excuseCLIRun(t, "closeout", "dex", "4", "away", "--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		withClock(t, time.Date(2026, time.December, 19, 22, 0, 0, 0, time.UTC))
		_, errOut, code = excuseCLIRun(t, "closeout", "dex", "4", "away", "--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		withClock(t, time.Date(2026, time.December, 20, 22, 0, 0, 0, time.UTC))
		out, errOut, code := excuseCLIRun(t, "closeout", "dex", "4", "away", "--excuse", "stretch:guest room")
		require.Equalf(t, ExitOK, code, "an over-budget close-out is accepted: %s", errOut)
		assert.Equal(t, "Closed out 2026-12-20 — streak 3. Excused: stretch.\n", out)
		assert.Equal(t, "guest room", excuseCLIDay(t, "day_2026_12_20").Excuses["stretch"])
	})

	t.Run("idempotent_hint", func(t *testing.T) {
		home := excuseCLIHome(t, excuseCLIChainOpts{})
		_, errOut, code := excuseCLIRun(t, "closeout", "dxd", "4", "home")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		before := excuseCLIHashes(t, home)
		out, errOut, code := excuseCLIRun(t, "closeout", "dex", "4", "home", "--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Equal(t, "Already closed out — streak 1. To excuse a skipped link on a sealed day: "+
			"lucid closeout amend --day 2026-12-20 --excuse <link>:<reason>.\n", out)
		assert.Equal(t, before, excuseCLIHashes(t, home), "a sealed day is never re-recorded")
	})

	t.Run("today_and_day_forms", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{})
		out, errOut, code := excuseCLIRun(t, "closeout", "today", "dex", "4", "away", "--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Contains(t, out, "Closed out 2026-12-20")
		assert.Equal(t, "travel", excuseCLIDay(t, "day_2026_12_20").Excuses["stretch"])

		out, errOut, code = excuseCLIRun(t, "closeout", "--day", "2026-12-18", "dex", "3", "away",
			"--excuse", "stretch:guest room")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Contains(t, out, "Backfilled 2026-12-18")
		assert.Contains(t, out, "Excused: stretch.")
		rec := excuseCLIDay(t, "day_2026_12_18")
		assert.True(t, rec.Backfilled)
		assert.Equal(t, "guest room", rec.Excuses["stretch"])
	})
}

// TestCloseoutExcuseRefusals proves every excused-link refusal on the CLI: it
// is a usage error (exit 2) whose fixed copy reaches stderr, ends with
// "Nothing was saved.", and leaves every Ledger byte where it was. The compact
// char-count mismatch keeps today's behavior (exit 1, silent), and writes
// nothing either.
func TestCloseoutExcuseRefusals(t *testing.T) {
	tests := []struct {
		name  string
		stdin string
		file  string // written to a temp file and passed as --excuse-file
		args  []string
		want  string
	}{
		{
			name: "e_without_reason",
			args: []string{"closeout", "dex", "4", "away"},
			want: `"stretch" is marked e (excused) but has no reason — add --excuse <link>:<reason>, ` +
				`or a "<link>: <reason>" line in --excuse-file. Nothing was saved.`,
		},
		{
			name: "e_on_survival",
			args: []string{"closeout", "exd", "4", "away", "--excuse", "read:travel"},
			want: `"read" is the survival link, so it can't be excused — the day counts on it. ` +
				`Record it as d, f or x. Nothing was saved.`,
		},
		{
			name: "e_on_non_excusable",
			args: []string{"closeout", "dde", "4", "away", "--excuse", "lights-out:travel"},
			want: `"lights-out" isn't excusable — chain.json marks a link excusable with "excusable": true, ` +
				`and that changes only at a Retro. Record it as x or f tonight. Nothing was saved.`,
		},
		{
			name: "reason_without_e",
			args: []string{"closeout", "dxd", "4", "home", "--excuse", "stretch:travel"},
			want: `there's a reason for "stretch", but it isn't marked e — mark it e in the compact form, ` +
				`or drop the reason. Nothing was saved.`,
		},
		{
			name: "unknown_link",
			args: []string{"closeout", "dex", "4", "away", "--excuse", "stretch:travel", "--excuse", "journal:guest room"},
			want: `this chain has no link named "journal" — its links are read, stretch, lights-out. Nothing was saved.`,
		},
		{
			name: "empty_reason",
			args: []string{"closeout", "dex", "4", "away", "--excuse", "stretch:   "},
			want: `the reason for "stretch" is empty — an excuse needs a few words of why. Nothing was saved.`,
		},
		{
			name: "same_link_twice",
			file: "stretch: guest room\n",
			args: []string{"closeout", "dex", "4", "away", "--excuse", "stretch:travel"},
			want: `"stretch" has more than one reason — give one reason per link across --excuse ` +
				`and --excuse-file. Nothing was saved.`,
		},
		{
			name:  "both_stdin",
			stdin: "stretch: travel\n",
			args:  []string{"closeout", "dex", "4", "--journal-file", "-", "--excuse-file", "-"},
			want:  `--journal-file - and --excuse-file - can't both read stdin — put one of them in a file. Nothing was saved.`,
		},
		{
			name: "excuse_with_skip",
			args: []string{"closeout", "skip", "--excuse", "stretch:travel"},
			want: `--excuse has no meaning with skip — a recorded miss has no link states to excuse. Nothing was saved.`,
		},
		{
			name: "char_count_mismatch",
			args: []string{"closeout", "de", "4", "away", "--excuse", "stretch:travel"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			home := excuseCLIHome(t, excuseCLIChainOpts{})
			before := excuseCLIHashes(t, home)
			args := tc.args
			if tc.file != "" {
				args = append(append([]string{}, args...), "--excuse-file", excuseCLIFile(t, tc.file))
			}
			stdout, stderr, err := runRootWithStdin(t, tc.stdin, args...)
			code := exitCodeForError(err)

			assert.Empty(t, stdout)
			if tc.want == "" {
				assert.Equal(t, ExitErr, code, "the compact parse error keeps today's exit")
				assert.Empty(t, stderr, "the compact parse error keeps today's silent stderr")
			} else {
				assert.Equal(t, ExitUsage, code)
				assert.Contains(t, stderr, tc.want)
				assert.Contains(t, stderr, "Nothing was saved.")
				assert.Equal(t, 1, strings.Count(stderr, tc.want), "the refusal renders once")
			}
			assert.Equal(t, before, excuseCLIHashes(t, home), "a refused close-out writes nothing")
		})
	}
}

// excuseCopyDenyList is the non-shaming deny-list every refusal copy is
// checked against: the copy names what to fix, never judges the night.
func excuseCopyDenyList() []string {
	return []string{"fail", "lapse", "cheat", "lazy", "should have", "shame", "guilt", "broke"}
}

// TestExcuseRefusalCopy renders every excused-link refusal for the synthetic
// chain and checks its shape: each Ex-1 to Ex-10 copy ends with "Nothing was
// saved." (Ex-11 names the file, Ex-12 the correction instead), each carries
// its remedy, Ex-1 names the excusable field and the Retro, and none uses a
// word from the non-shaming deny-list.
func TestExcuseRefusalCopy(t *testing.T) {
	links := []string{"read", "stretch", "lights-out"}
	cases := []struct {
		id     string
		err    error
		remedy string
		saved  bool
	}{
		{"Ex-1", &engine.ExcuseError{Code: engine.ExcuseNotExcusable, Link: "lights-out"}, "Record it as x or f tonight", true},
		{"Ex-2", &engine.ExcuseError{Code: engine.ExcuseSurvivalLink, Link: "read"}, "Record it as d, f or x", true},
		{"Ex-3", &engine.ExcuseError{Code: engine.ExcuseNoReason, Link: "stretch"}, "add --excuse <link>:<reason>", true},
		{"Ex-4", &engine.ExcuseError{Code: engine.ExcuseMalformed, Value: "stretch travel"}, "--excuse wants <link>:<reason>", true},
		{"Ex-4", &engine.ExcuseError{Code: engine.ExcuseEmptyReason, Link: "stretch"}, "needs a few words of why", true},
		{"Ex-5", &engine.ExcuseError{Code: engine.ExcuseReasonWithoutE, Link: "stretch"}, "mark it e in the compact form, or drop the reason", true},
		{"Ex-6", &engine.ExcuseError{Code: engine.ExcuseUnknownLink, Link: "journal", Links: links}, "its links are read, stretch, lights-out", true},
		{"Ex-7", &engine.ExcuseError{Code: engine.ExcuseDuplicate, Link: "stretch"}, "give one reason per link", true},
		{"Ex-8", &engine.ExcuseError{Code: engine.ExcuseBothStdin}, "put one of them in a file", true},
		{"Ex-9", &engine.ExcuseError{Code: engine.ExcuseWithSkip}, "no link states to excuse", true},
		{"Ex-10", &engine.AmendExcuseError{Cause: engine.AmendDoneOrFloor, Link: "stretch", State: engine.StatusDone, Date: "2026-12-18"}, "only a skipped link can become excused", true},
		{"Ex-10", &engine.AmendExcuseError{Cause: engine.AmendAlreadyExcused, Link: "stretch", Date: "2026-12-18"}, "is already excused on 2026-12-18", true},
		{"Ex-10", &engine.AmendExcuseError{Cause: engine.AmendNoState, Link: "stretch", Date: "2026-12-18"}, `has no recorded state for "stretch"`, true},
		{"Ex-10", &engine.AmendExcuseError{Cause: engine.AmendSkipRecord, Date: "2026-12-18"}, "no link states to excuse", true},
		{"Ex-10", &engine.AmendExcuseError{Cause: engine.AmendOutsideWindow, Date: "2026-12-10", Window: 7}, "the Retro can annotate context", true},
		{"Ex-10", &engine.AmendExcuseError{Cause: engine.AmendNoSource}, "give --journal-file, --excuse or --excuse-file, with --day", true},
		{"Ex-11", engine.NewSurvivalExcusableError("read"), `remove "excusable": true from it at a Retro`, false},
		{"Ex-11", engine.NewExcusableTypeError("stretch", `"yes"`), "excusable must be true or false", false},
		{"Ex-11", engine.NewExcuseBudgetError(engine.ExcuseBudgetFieldPerLink), "must be a positive whole number", false},
		{"Ex-12", &engine.CorrectionExcusesError{Cause: engine.CorrectionExcusedWithoutReason, Link: "stretch"}, "every excused link needs one reason", false},
	}
	for _, tc := range cases {
		t.Run(tc.id+"/"+tc.remedy, func(t *testing.T) {
			msg := tc.err.Error()
			assert.Contains(t, msg, tc.remedy)
			if tc.saved {
				assert.True(t, strings.HasSuffix(msg, "Nothing was saved."), "%s ends with Nothing was saved.: %q", tc.id, msg)
			} else {
				assert.NotContains(t, msg, "Nothing was saved.")
			}
			if tc.id == "Ex-1" {
				assert.Contains(t, msg, `"excusable": true`)
				assert.Contains(t, msg, "Retro")
			}
			lower := strings.ToLower(msg)
			for _, w := range excuseCopyDenyList() {
				assert.NotContainsf(t, lower, w, "%s copy uses the deny-listed word %q", tc.id, w)
			}
		})
	}
}

// TestCloseoutBackfillExcused covers `closeout backfill` with excused links:
// an unrecorded day is created, a partial day and a recorded miss are
// completed by a correction that carries the reasons, a day beyond the
// window is rejected with nothing written, and a completed day stays an
// idempotent no-op that names the amend path.
func TestCloseoutBackfillExcused(t *testing.T) {
	morning := time.Date(2026, time.December, 21, 9, 0, 0, 0, time.UTC)

	t.Run("unrecorded_day", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{})
		withClock(t, morning)
		out, errOut, code := excuseCLIRun(t, "closeout", "backfill", "2026-12-19", "dex", "3", "away",
			"--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Equal(t, "Backfilled 2026-12-19 — streak 1. Excused: stretch.\n", out)
		rec := excuseCLIDay(t, "day_2026_12_19")
		assert.True(t, rec.Backfilled)
		assert.Equal(t, map[string]string{"stretch": "travel"}, rec.Excuses)
	})

	t.Run("partial_day", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{})
		// The CLI has no interrupted flow, so the partial is written the way a
		// chat harness would: through the router.
		store, err := storage.Open()
		require.NoError(t, err)
		_, err = router.New(store).Closeout(router.CloseoutRequest{
			Now: time.Date(2026, time.December, 19, 22, 0, 0, 0, time.UTC), Partial: true,
			Links: map[string]string{"stretch": engine.StatusDone}, Journal: "partial",
		})
		require.NoError(t, err)

		withClock(t, morning)
		out, errOut, code := excuseCLIRun(t, "closeout", "backfill", "2026-12-19", "dex", "3", "away",
			"--excuse", "stretch:guest room")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Contains(t, out, "Excused: stretch.")
		rec := excuseCLIDay(t, "day_2026_12_19")
		assert.True(t, rec.Completed)
		assert.Equal(t, map[string]string{"stretch": "guest room"}, rec.Excuses)
	})

	t.Run("skipped_day", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{})
		withClock(t, time.Date(2026, time.December, 19, 22, 0, 0, 0, time.UTC))
		_, errOut, code := excuseCLIRun(t, "closeout", "skip")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)

		withClock(t, morning)
		out, errOut, code := excuseCLIRun(t, "closeout", "--day", "2026-12-19", "dex", "3", "away",
			"--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Contains(t, out, "Backfilled 2026-12-19")
		assert.Contains(t, out, "Excused: stretch.")
		rec := excuseCLIDay(t, "day_2026_12_19")
		assert.True(t, rec.Completed)
		assert.False(t, rec.Missed)
		assert.Equal(t, map[string]string{"stretch": "travel"}, rec.Excuses)
	})

	t.Run("outside_window_rejected", func(t *testing.T) {
		home := excuseCLIHome(t, excuseCLIChainOpts{})
		withClock(t, morning)
		before := excuseCLIHashes(t, home)
		out, errOut, code := excuseCLIRun(t, "closeout", "backfill", "2026-12-01", "dex", "3", "away",
			"--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Contains(t, out, "outside the backfill window (7 days)")
		assert.Equal(t, before, excuseCLIHashes(t, home))
	})

	t.Run("completed_day_idempotent", func(t *testing.T) {
		home := excuseCLIHome(t, excuseCLIChainOpts{})
		withClock(t, time.Date(2026, time.December, 19, 22, 0, 0, 0, time.UTC))
		_, errOut, code := excuseCLIRun(t, "closeout", "dxd", "4", "home")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)

		withClock(t, morning)
		before := excuseCLIHashes(t, home)
		out, errOut, code := excuseCLIRun(t, "closeout", "backfill", "2026-12-19", "dex", "3", "away",
			"--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Equal(t, "Already closed out — streak 1. To excuse a skipped link on a sealed day: "+
			"lucid closeout amend --day 2026-12-19 --excuse <link>:<reason>.\n", out)
		assert.Equal(t, before, excuseCLIHashes(t, home))
	})
}

// TestChainRuleErrorPrinted proves a chain.json that breaks an excused-link
// rule (error-states.md Ex-11) is refused with its fixed copy on stderr, and
// exit 1, by every verb that loads the chain — never a silent exit and never
// the raw decode error.
func TestChainRuleErrorPrinted(t *testing.T) {
	chains := []struct {
		name string
		opts excuseCLIChainOpts
		want string
	}{
		{
			name: "survival_excusable",
			opts: excuseCLIChainOpts{readExtra: `"excusable": true`},
			want: `chain.json: "read" is the survival link and can never be excusable — remove "excusable": true from it at a Retro.`,
		},
		{
			name: "excusable_not_boolean",
			opts: excuseCLIChainOpts{stretchExcusable: `"yes"`},
			want: `chain.json: link "stretch" has "excusable": "yes" — excusable must be true or false.`,
		},
		{
			name: "excuse_budget_invalid",
			opts: excuseCLIChainOpts{budget: `{"per_link": 0, "window_days": 30}`},
			want: `chain.json: excuse_budget.per_link must be a positive whole number.`,
		},
	}
	verbs := map[string][]string{
		"closeout": {"closeout", "ddd", "4", "home"},
		"status":   {"status"},
		"metrics":  {"metrics"},
		"day":      {"day", "2026-12-20"},
	}
	for _, c := range chains {
		for _, verb := range []string{"closeout", "status", "metrics", "day"} {
			t.Run(c.name+"/"+verb, func(t *testing.T) {
				home := excuseCLIHome(t, c.opts)
				before := excuseCLIHashes(t, home)
				stdout, stderr, code := excuseCLIRun(t, verbs[verb]...)
				assert.Equal(t, ExitErr, code)
				assert.Empty(t, stdout)
				assert.Equal(t, c.want+"\n", stderr)
				assert.NotContains(t, stderr, "cannot unmarshal")
				assert.Equal(t, before, excuseCLIHashes(t, home), "a refused load writes nothing")
			})
		}
	}
}
