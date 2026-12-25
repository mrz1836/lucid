package cli

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/engine"
)

// excuseAmendSeed records one day through the CLI: a --day backfill for a
// past day, or a plain close-out for the evening the clock is pinned to
// (2026-12-20). extra is appended to the arguments (an --excuse, say).
func excuseAmendSeed(t *testing.T, day, compact string, extra ...string) {
	t.Helper()
	args := []string{"closeout", compact, "3", "seeded", "night"}
	if day != "2026-12-20" {
		args = append([]string{"closeout", "--day", day}, args[1:]...)
	}
	args = append(args, extra...)
	_, stderr, code := excuseCLIRun(t, args...)
	require.Equalf(t, ExitOK, code, "seed %s %s: %s", day, compact, stderr)
}

// excuseAmendDayFile returns a day record's bytes exactly as stored.
func excuseAmendDayFile(t *testing.T, home, dayID string) []byte {
	t.Helper()
	var found string
	_ = filepath.WalkDir(filepath.Join(home, "engine", "days"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasPrefix(d.Name(), dayID) {
			found = path
		}
		return nil
	})
	require.NotEmptyf(t, found, "day record %s should exist", dayID)
	b, err := os.ReadFile(found)
	require.NoError(t, err)
	return b
}

// excuseAmendRawCount counts the raw entries under home.
func excuseAmendRawCount(t *testing.T, home string) int {
	t.Helper()
	var n int
	_ = filepath.WalkDir(filepath.Join(home, "raw"), func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(d.Name()) == ".md" {
			n++
		}
		return nil
	})
	return n
}

// excuseAmendStreaks reads the current and longest streak from status --json.
func excuseAmendStreaks(t *testing.T) (current, longest float64) {
	t.Helper()
	out, stderr, code := excuseCLIRun(t, "status", "--json")
	require.Equalf(t, ExitOK, code, "status: %s", stderr)
	var st map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &st))
	current, _ = st["current_streak"].(float64)
	longest, _ = st["longest_streak"].(float64)
	return current, longest
}

// TestCloseoutAmendExcuse covers `closeout amend --excuse`: a skipped
// excusable link on a sealed day becomes excused within the window — today's
// sealed day included — with the journal optional or combined, status.json
// rebuilt, the day's completion, streak, floor-day and capacity unchanged,
// and the correction appended after everything already on the record.
func TestCloseoutAmendExcuse(t *testing.T) {
	t.Run("x_to_e_within_window", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{})
		excuseAmendSeed(t, "2026-12-18", "dxd")
		out, errOut, code := excuseCLIRun(t, "closeout", "amend", "--day", "2026-12-18", "--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Equal(t, "Excused stretch for 2026-12-18.\n", out)
		rec := excuseCLIDay(t, "day_2026_12_18")
		assert.Equal(t, engine.StatusExcused, rec.Links["stretch"])
		assert.Equal(t, engine.StatusDone, rec.Links["lights-out"])
		assert.Equal(t, map[string]string{"stretch": "travel"}, rec.Excuses)
	})

	t.Run("today_sealed_day", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{})
		excuseAmendSeed(t, "2026-12-20", "dxd")
		f := excuseCLIFile(t, "stretch: guest room\n")
		out, errOut, code := excuseCLIRun(t, "closeout", "amend", "--day", "2026-12-20", "--excuse-file", f)
		require.Equalf(t, ExitOK, code, "tonight's sealed day is inside the window: %s", errOut)
		assert.Equal(t, "Excused stretch for 2026-12-20.\n", out)
		assert.Equal(t, "guest room", excuseCLIDay(t, "day_2026_12_20").Excuses["stretch"])
	})

	t.Run("journal_optional", func(t *testing.T) {
		home := excuseCLIHome(t, excuseCLIChainOpts{})
		excuseAmendSeed(t, "2026-12-18", "dxd")
		raws := excuseAmendRawCount(t, home)
		out, errOut, code := excuseCLIRun(t, "closeout", "amend", "--day", "2026-12-18",
			"--excuse", "stretch:travel", "--json")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		var receipt writeReceiptView
		require.NoError(t, json.Unmarshal([]byte(out), &receipt))
		assert.Equal(t, "day_2026_12_18", receipt.ReceiptID, "no journal written, so the day id is the receipt")
		assert.Equal(t, "2026-12-18", receipt.LogicalDate)
		assert.Equal(t, raws, excuseAmendRawCount(t, home), "an excuse-only amend writes no raw entry")
		base, err := excuseCLIBase(t, "day_2026_12_18")
		require.NoError(t, err)
		require.Len(t, base.Corrections, 1)
		assert.NotContains(t, base.Corrections[0].Fields, "raw_entry_id")
	})

	t.Run("journal_and_excuse", func(t *testing.T) {
		home := excuseCLIHome(t, excuseCLIChainOpts{})
		excuseAmendSeed(t, "2026-12-18", "dxd")
		raws := excuseAmendRawCount(t, home)
		jf := writeJournalFile(t, "slept in the guest room; stretched nothing\n")
		out, errOut, code := excuseCLIRun(t, "closeout", "amend", "--day", "2026-12-18",
			"--journal-file", jf, "--excuse", "stretch:guest room")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Equal(t, "Amended the journal and excused stretch for 2026-12-18.\n", out)
		assert.Equal(t, raws+1, excuseAmendRawCount(t, home))
		assert.Contains(t, rawEntryBodies(t, home), "slept in the guest room; stretched nothing")

		base, err := excuseCLIBase(t, "day_2026_12_18")
		require.NoError(t, err)
		require.Len(t, base.Corrections, 1, "the journal and the excuse land in one correction")
		newRaw, _ := base.Corrections[0].Fields["raw_entry_id"].(string)
		assert.NotEmpty(t, newRaw)
		assert.Equal(t, newRaw, excuseCLIDay(t, "day_2026_12_18").RawEntryID)
	})

	t.Run("journal_and_excuse_json_receipt", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{})
		excuseAmendSeed(t, "2026-12-18", "dxd")
		jf := writeJournalFile(t, "away for the night\n")
		out, errOut, code := excuseCLIRun(t, "closeout", "amend", "--day", "2026-12-18",
			"--journal-file", jf, "--excuse", "stretch:travel", "--json")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		var receipt writeReceiptView
		require.NoError(t, json.Unmarshal([]byte(out), &receipt))
		assert.True(t, strings.HasPrefix(receipt.ReceiptID, "raw_"), "the new raw entry is the receipt: %q", receipt.ReceiptID)
		assert.Equal(t, excuseCLIDay(t, "day_2026_12_18").RawEntryID, receipt.ReceiptID)
	})

	t.Run("several_links", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{lightsOutExcusable: true})
		excuseAmendSeed(t, "2026-12-18", "dxx")
		f := excuseCLIFile(t, "lights-out: guest room\n")
		out, errOut, code := excuseCLIRun(t, "closeout", "amend", "--day", "2026-12-18",
			"--excuse-file", f, "--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Equal(t, "Excused stretch, lights-out for 2026-12-18.\n", out)
		assert.Equal(t, map[string]string{"stretch": "travel", "lights-out": "guest room"},
			excuseCLIDay(t, "day_2026_12_18").Excuses)
	})

	t.Run("keeps_earlier_excuses", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{lightsOutExcusable: true})
		excuseAmendSeed(t, "2026-12-18", "dex", "--excuse", "stretch:travel")
		_, errOut, code := excuseCLIRun(t, "closeout", "amend", "--day", "2026-12-18", "--excuse", "lights-out:guest room")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		assert.Equal(t, map[string]string{"stretch": "travel", "lights-out": "guest room"},
			excuseCLIDay(t, "day_2026_12_18").Excuses)
	})

	t.Run("status_rebuilt", func(t *testing.T) {
		home := excuseCLIHome(t, excuseCLIChainOpts{})
		excuseAmendSeed(t, "2026-12-18", "dxd")
		statusPath := filepath.Join(home, "engine", "status.json")
		require.NoError(t, os.Remove(statusPath))
		_, errOut, code := excuseCLIRun(t, "closeout", "amend", "--day", "2026-12-18", "--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		_, err := os.Stat(statusPath)
		require.NoError(t, err, "an excuse amend rebuilds status.json")
	})

	t.Run("completion_and_streak_unchanged", func(t *testing.T) {
		excuseCLIHome(t, excuseCLIChainOpts{})
		excuseAmendSeed(t, "2026-12-18", "dxf")
		excuseAmendSeed(t, "2026-12-19", "ddd")
		excuseAmendSeed(t, "2026-12-20", "dxd")
		before := excuseCLIDay(t, "day_2026_12_18")
		current, longest := excuseAmendStreaks(t)
		require.InDelta(t, 3, current, 0)

		_, errOut, code := excuseCLIRun(t, "closeout", "amend", "--day", "2026-12-18", "--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)

		after := excuseCLIDay(t, "day_2026_12_18")
		assert.Equal(t, before.Completed, after.Completed)
		assert.Equal(t, before.Missed, after.Missed)
		assert.Equal(t, before.FloorDay, after.FloorDay)
		assert.True(t, after.FloorDay, "the floor link still makes it a floor day")
		assert.Equal(t, before.Capacity, after.Capacity)
		assert.Equal(t, before.LimiterTag, after.LimiterTag)
		assert.Equal(t, before.RawEntryID, after.RawEntryID)
		gotCurrent, gotLongest := excuseAmendStreaks(t)
		assert.InDelta(t, current, gotCurrent, 0)
		assert.InDelta(t, longest, gotLongest, 0)
	})

	t.Run("corrections_append_only", func(t *testing.T) {
		home := excuseCLIHome(t, excuseCLIChainOpts{})
		excuseAmendSeed(t, "2026-12-18", "dxd")
		jf := writeJournalFile(t, "a corrected line\n")
		_, errOut, code := excuseCLIRun(t, "closeout", "amend", "--day", "2026-12-18", "--journal-file", jf)
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		var before map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(excuseAmendDayFile(t, home, "day_2026_12_18"), &before))

		_, errOut, code = excuseCLIRun(t, "closeout", "amend", "--day", "2026-12-18", "--excuse", "stretch:travel")
		require.Equalf(t, ExitOK, code, "stderr: %s", errOut)
		var after map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(excuseAmendDayFile(t, home, "day_2026_12_18"), &after))

		for k, v := range before {
			if k == "corrections" {
				continue
			}
			assert.JSONEqf(t, string(v), string(after[k]), "the record body's %q is never rewritten", k)
		}
		var prev, next []json.RawMessage
		require.NoError(t, json.Unmarshal(before["corrections"], &prev))
		require.NoError(t, json.Unmarshal(after["corrections"], &next))
		require.Len(t, next, len(prev)+1)
		for i := range prev {
			assert.JSONEq(t, string(prev[i]), string(next[i]), "earlier corrections stay byte-for-byte")
		}
		var last engine.Correction
		require.NoError(t, json.Unmarshal(next[len(next)-1], &last))
		assert.Contains(t, last.Fields, "links")
		assert.Contains(t, last.Fields, "excuses")
	})
}

// excuseCLIBase reads a day record's stored body, unfolded, with its
// corrections.
func excuseCLIBase(t *testing.T, dayID string) (engine.DayRecord, error) {
	t.Helper()
	home := os.Getenv("LUCID_HOME")
	var rec engine.DayRecord
	err := json.Unmarshal(excuseAmendDayFile(t, home, dayID), &rec)
	return rec, err
}

// TestCloseoutAmendExcuseRefusals proves every amend the excuse path refuses
// leaves the Ledger byte-for-byte as it was and says why: done and floor
// stay as recorded, an excused link is already excused, a non-excusable or
// survival link gets the Ex-1 / Ex-2 copy, positional words (a compact form
// or capacity) are refused, a day beyond the window, a recorded miss, an
// unknown link and an amend with no source each get their copy.
func TestCloseoutAmendExcuseRefusals(t *testing.T) {
	tests := []struct {
		name  string
		seed  func(t *testing.T)
		args  []string
		code  int
		want  string
		usage bool
	}{
		{
			name: "done_link",
			seed: func(t *testing.T) { t.Helper(); excuseAmendSeed(t, "2026-12-18", "ddx") },
			args: []string{"--excuse", "stretch:travel", "--journal-file", "JOURNAL"},
			code: ExitErr,
			want: `"stretch" was done on 2026-12-18, and done and floor stay as recorded — only a skipped link ` +
				`can become excused. Nothing was saved.`,
		},
		{
			name: "floor_link",
			seed: func(t *testing.T) { t.Helper(); excuseAmendSeed(t, "2026-12-18", "dfx") },
			args: []string{"--excuse", "stretch:travel"},
			code: ExitErr,
			want: `"stretch" was floor on 2026-12-18, and done and floor stay as recorded — only a skipped link ` +
				`can become excused. Nothing was saved.`,
		},
		{
			name: "already_excused",
			seed: func(t *testing.T) {
				t.Helper()
				excuseAmendSeed(t, "2026-12-18", "dex", "--excuse", "stretch:travel")
			},
			args: []string{"--excuse", "stretch:guest room"},
			code: ExitErr,
			want: `"stretch" is already excused on 2026-12-18. Nothing was saved.`,
		},
		{
			name: "non_excusable",
			seed: func(t *testing.T) { t.Helper(); excuseAmendSeed(t, "2026-12-18", "dxx") },
			args: []string{"--excuse", "lights-out:travel"},
			code: ExitUsage, usage: true,
			want: `"lights-out" isn't excusable — chain.json marks a link excusable with "excusable": true, ` +
				`and that changes only at a Retro. Record it as x or f tonight. Nothing was saved.`,
		},
		{
			name: "survival_link",
			seed: func(t *testing.T) { t.Helper(); excuseAmendSeed(t, "2026-12-18", "xxd") },
			args: []string{"--excuse", "read:travel"},
			code: ExitUsage, usage: true,
			want: `"read" is the survival link, so it can't be excused — the day counts on it. ` +
				`Record it as d, f or x. Nothing was saved.`,
		},
		{
			name: "positional_compact_refused",
			seed: func(t *testing.T) { t.Helper(); excuseAmendSeed(t, "2026-12-18", "dxd") },
			args: []string{"dex", "5", "--excuse", "stretch:travel"},
			code: ExitErr,
			want: "`amend` takes no positional words",
		},
		{
			name: "outside_window",
			seed: func(t *testing.T) {
				t.Helper()
				withClock(t, time.Date(2026, time.December, 10, 22, 0, 0, 0, time.UTC))
				_, stderr, code := excuseCLIRun(t, "closeout", "dxd", "3", "seeded")
				require.Equalf(t, ExitOK, code, "seed: %s", stderr)
				withClock(t, time.Date(2026, time.December, 20, 22, 0, 0, 0, time.UTC))
			},
			args: []string{"--day", "2026-12-10", "--excuse", "stretch:travel"},
			code: ExitErr,
			want: `2026-12-10 is outside the amend window (7 days) — the record stands; the Retro can ` +
				`annotate context. Nothing was saved.`,
		},
		{
			name: "skip_record",
			seed: func(t *testing.T) {
				t.Helper()
				withClock(t, time.Date(2026, time.December, 18, 22, 0, 0, 0, time.UTC))
				_, stderr, code := excuseCLIRun(t, "closeout", "skip")
				require.Equalf(t, ExitOK, code, "seed: %s", stderr)
				withClock(t, time.Date(2026, time.December, 20, 22, 0, 0, 0, time.UTC))
			},
			args: []string{"--excuse", "stretch:travel"},
			code: ExitErr,
			want: `2026-12-18 is a recorded miss with no link states to excuse. Nothing was saved.`,
		},
		{
			name: "unknown_link",
			seed: func(t *testing.T) { t.Helper(); excuseAmendSeed(t, "2026-12-18", "dxd") },
			args: []string{"--excuse", "journal:travel"},
			code: ExitUsage, usage: true,
			want: `this chain has no link named "journal" — its links are read, stretch, lights-out. Nothing was saved.`,
		},
		{
			name: "no_journal_no_excuse",
			seed: func(t *testing.T) { t.Helper(); excuseAmendSeed(t, "2026-12-18", "dxd") },
			args: []string{},
			code: ExitErr,
			want: `lucid closeout amend: give --journal-file, --excuse or --excuse-file, with --day. Nothing was saved.`,
		},
		{
			name: "no_recorded_state",
			seed: func(t *testing.T) { t.Helper() },
			args: []string{"--excuse", "stretch:travel"},
			code: ExitErr,
			want: `2026-12-18 has no recorded state for "stretch". Nothing was saved.`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			home := excuseCLIHome(t, excuseCLIChainOpts{})
			tc.seed(t)
			before := excuseCLIHashes(t, home)

			args := []string{"closeout", "amend"}
			if !hasDayFlag(tc.args) {
				args = append(args, "--day", "2026-12-18")
			}
			for _, a := range tc.args {
				if a == "JOURNAL" {
					a = writeJournalFile(t, "should never be written\n")
				}
				args = append(args, a)
			}
			stdout, stderr, code := excuseCLIRun(t, args...)

			assert.Empty(t, stdout)
			assert.Equal(t, tc.code, code)
			assert.Contains(t, stderr, tc.want)
			assert.Equal(t, 1, strings.Count(stderr, tc.want), "the refusal renders once")
			if tc.usage {
				assert.Contains(t, stderr, "Run 'lucid closeout --help' for usage.")
			}
			assert.Equal(t, before, excuseCLIHashes(t, home), "a refused amend writes nothing")
		})
	}
}

// hasDayFlag reports whether args already name --day.
func hasDayFlag(args []string) bool {
	for _, a := range args {
		if a == "--day" {
			return true
		}
	}
	return false
}
