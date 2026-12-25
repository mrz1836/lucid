package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/storage"
)

// TestExcuseCopyMatchesDocs holds every excused-link refusal to the fixed copy
// docs/mvp/error-states.md §"Excused links" documents for it. It reads the
// Ex-1 to Ex-12 rows, takes every backticked copy in each row's user-visible
// message column, fills its placeholders with the case's synthetic values,
// and drives the case through the CLI (or, for Ex-12, the storage op that
// guards every correction): the message printed must equal one of that row's
// documented copies. It also checks the other direction — every documented
// copy is printed by at least one case — so neither side can drift alone.
//
// A usage refusal (Ex-1 to Ex-9) is printed once as "lucid closeout: <copy>"
// followed by the help pointer; an amend refusal (Ex-10) and a chain.json load
// refusal (Ex-11) are printed as the copy alone. The pair "<link>:<reason>"
// (and "<link>: <reason>") is the --excuse / --excuse-file syntax a copy
// shows the reader, so it is never filled.
func TestExcuseCopyMatchesDocs(t *testing.T) {
	rows := excuseCopyDocRows(t)
	home := excuseCopyLedger(t)
	excuseFile := filepath.Join(t.TempDir(), "excuses.txt")
	require.NoError(t, os.WriteFile(excuseFile, []byte("stretch: guest room\n"), 0o600))

	stretch := map[string]string{"<link>": "stretch"}
	cases := []excuseCopyCase{
		{
			name: "ex1_closeout", row: "Ex-1", vals: map[string]string{"<link>": "lights-out"}, usage: true,
			args: []string{"closeout", "dde", "3", "--excuse", "lights-out:travel"},
		},
		{
			name: "ex2_closeout", row: "Ex-2", vals: map[string]string{"<link>": "read"}, usage: true,
			args: []string{"closeout", "edd", "3", "--excuse", "read:travel"},
		},
		{
			name: "ex3_no_reason", row: "Ex-3", vals: stretch, usage: true,
			args: []string{"closeout", "ded", "3"},
		},
		{
			name: "ex4_no_colon", row: "Ex-4", vals: map[string]string{"<value>": "stretch travel"}, usage: true,
			args: []string{"closeout", "ded", "3", "--excuse", "stretch travel"},
		},
		{
			name: "ex4_empty_reason", row: "Ex-4", vals: stretch, usage: true,
			args: []string{"closeout", "ded", "3", "--excuse", "stretch:   "},
		},
		{
			name: "ex5_reason_without_e", row: "Ex-5", vals: stretch, usage: true,
			args: []string{"closeout", "ddd", "3", "--excuse", "stretch:travel"},
		},
		{
			name: "ex6_unknown_link", row: "Ex-6", usage: true,
			vals: map[string]string{"<link>": "dock", "<k1>": "read", "<k2>": "stretch", "<k3>": "lights-out"},
			args: []string{"closeout", "ded", "3", "--excuse", "stretch:travel", "--excuse", "dock:travel"},
		},
		{
			name: "ex7_same_link_twice", row: "Ex-7", vals: stretch, usage: true,
			args: []string{"closeout", "ded", "3", "--excuse", "stretch:travel", "--excuse-file", excuseFile},
		},
		{
			name: "ex8_both_stdin", row: "Ex-8", usage: true,
			args: []string{"closeout", "ded", "3", "--journal-file", "-", "--excuse-file", "-"},
		},
		{
			name: "ex9_excuse_with_skip", row: "Ex-9", usage: true,
			args: []string{"closeout", "skip", "--excuse", "stretch:travel"},
		},
		{
			name: "ex10_done", row: "Ex-10",
			vals: map[string]string{"<link>": "stretch", "<done|floor>": "done", "<date>": "2026-12-14"},
			args: []string{"closeout", "amend", "--day", "2026-12-14", "--excuse", "stretch:travel"},
		},
		{
			name: "ex10_floor", row: "Ex-10",
			vals: map[string]string{"<link>": "stretch", "<done|floor>": "floor", "<date>": "2026-12-15"},
			args: []string{"closeout", "amend", "--day", "2026-12-15", "--excuse", "stretch:travel"},
		},
		{
			name: "ex10_already_excused", row: "Ex-10", vals: map[string]string{"<link>": "stretch", "<date>": "2026-12-16"},
			args: []string{"closeout", "amend", "--day", "2026-12-16", "--excuse-file", excuseFile},
		},
		{
			name: "ex10_no_state", row: "Ex-10", vals: map[string]string{"<link>": "stretch", "<date>": "2026-12-18"},
			args: []string{"closeout", "amend", "--day", "2026-12-18", "--excuse", "stretch:travel"},
		},
		{
			name: "ex10_skip_record", row: "Ex-10", vals: map[string]string{"<date>": "2026-12-17"},
			args: []string{"closeout", "amend", "--day", "2026-12-17", "--excuse", "stretch:travel"},
		},
		{
			name: "ex10_outside_window", row: "Ex-10", vals: map[string]string{"<date>": "2026-12-05", "<N>": "7"},
			args: []string{"closeout", "amend", "--day", "2026-12-05", "--excuse", "stretch:travel"},
		},
		{
			name: "ex10_no_source", row: "Ex-10",
			args: []string{"closeout", "amend", "--day", "2026-12-14"},
		},
		{
			name: "ex10_non_excusable_is_ex1", row: "Ex-1", vals: map[string]string{"<link>": "lights-out"}, usage: true,
			args: []string{"closeout", "amend", "--day", "2026-12-14", "--excuse", "lights-out:travel"},
		},
		{
			name: "ex10_survival_is_ex2", row: "Ex-2", vals: map[string]string{"<link>": "read"}, usage: true,
			args: []string{"closeout", "amend", "--day", "2026-12-14", "--excuse", "read:travel"},
		},
		{
			name: "ex11_survival_excusable", row: "Ex-11", vals: map[string]string{"<link>": "read"},
			chain: excuseCopyChainVariant(t, excuseCopyReadLink, excuseCopyReadLinkExcusable),
			args:  []string{"metrics"},
		},
		{
			name: "ex11_excusable_not_boolean", row: "Ex-11", vals: map[string]string{"<link>": "stretch", "<raw>": `"yes"`},
			chain: excuseCopyChainVariant(t, `"excusable": true`, `"excusable": "yes"`),
			args:  []string{"metrics"},
		},
		{
			name: "ex11_excuse_budget", row: "Ex-11", vals: map[string]string{"<field>": "per_link"},
			chain: excuseCopyChainVariant(t, `"survival_link": "read",`,
				`"survival_link": "read", "excuse_budget": { "per_link": 0, "window_days": 30 },`),
			args: []string{"metrics"},
		},
	}

	covered := map[string][]bool{}
	for id, copies := range rows {
		covered[id] = make([]bool, len(copies))
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := excuseCopyRun(t, home, c)
			excuseCopyMatch(t, rows, covered, c.row, c.vals, got)
		})
	}
	t.Run("ex12_correction_mismatch", func(t *testing.T) {
		got := excuseCopyCorrectionRefusal(t, home)
		excuseCopyMatch(t, rows, covered, "Ex-12", nil, got)
	})

	for _, id := range excuseCopyRowIDs() {
		for i, ok := range covered[id] {
			assert.Truef(t, ok, "%s copy %d is documented but no case printed it: %q", id, i+1, rows[id][i])
		}
	}
}

// excuseCopyCase is one refusal: the Ex row whose copy it must print, the
// placeholder values that fill that copy, the command, and an optional
// chain.json to load for it (restored afterwards).
type excuseCopyCase struct {
	name  string
	row   string
	vals  map[string]string
	usage bool
	chain string
	args  []string
}

// excuseCopyChain is the synthetic chain the cases run against: read is the
// survival link, stretch is excusable, lights-out is not.
const excuseCopyChain = `{
  "version": 1,
  "chain_id": "evening_chain",
  "label": "Read. Stretch. Lights out.",
  "bell_time": "19:00",
  "rollover": "04:00",
  "backfill_window_days": 7,
  "links": [
    { "key": "read", "name": "Read in bed", "floor": "one page" },
    { "key": "stretch", "name": "Stretch", "floor": "one stretch", "excusable": true },
    { "key": "lights-out", "name": "Lights out", "floor": "lights off by midnight" }
  ],
  "survival_link": "read",
  "chain_start": null,
  "slo": { "isolated_miss_budget_per_30d": 4, "gate_threshold": 0.85, "gates": [30, 60, 90] },
  "escalation": { "l1_enabled": true, "l2_enabled": false, "tripwire_time": "06:00" }
}
`

// The read link as excuseCopyChain writes it, and marked excusable.
const (
	excuseCopyReadLink          = `{ "key": "read", "name": "Read in bed", "floor": "one page" }`
	excuseCopyReadLinkExcusable = `{ "key": "read", "name": "Read in bed", "floor": "one page", "excusable": true }`
)

// excuseCopyRowIDs is every row the section must hold, in order.
func excuseCopyRowIDs() []string {
	ids := make([]string, 0, 12)
	for i := 1; i <= 12; i++ {
		ids = append(ids, "Ex-"+strconv.Itoa(i))
	}
	return ids
}

// excuseCopyBacktick matches one backticked span.
var excuseCopyBacktick = regexp.MustCompile("`([^`]+)`")

// excuseCopyDocRows reads the Ex rows of error-states.md and returns each
// row's documented copies — the backticked spans of its user-visible message
// column, with the table's escaped pipes restored.
func excuseCopyDocRows(t *testing.T) map[string][]string {
	t.Helper()
	b, err := os.ReadFile("../../docs/mvp/error-states.md")
	require.NoError(t, err)
	doc := string(b)
	start := strings.Index(doc, "\n### Excused links")
	require.GreaterOrEqual(t, start, 0, "error-states.md has no Excused links section")
	section := doc[start+1:]
	if end := strings.Index(section, "\n### "); end >= 0 {
		section = section[:end]
	}

	rows := map[string][]string{}
	for line := range strings.SplitSeq(section, "\n") {
		if !strings.HasPrefix(line, "| Ex-") {
			continue
		}
		cols := excuseCopySplitRow(line)
		require.Lenf(t, cols, 8, "row %q does not have the six documented columns", line)
		id := strings.TrimSpace(cols[1])
		for _, m := range excuseCopyBacktick.FindAllStringSubmatch(cols[4], -1) {
			rows[id] = append(rows[id], strings.ReplaceAll(m[1], `\|`, "|"))
		}
	}
	for _, id := range excuseCopyRowIDs() {
		require.NotEmptyf(t, rows[id], "error-states.md documents no copy for %s", id)
	}
	require.Len(t, rows, 12, "error-states.md has rows beyond Ex-1 to Ex-12")
	return rows
}

// excuseCopySplitRow splits a Markdown table row on its unescaped pipes.
func excuseCopySplitRow(line string) []string {
	var cols []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		if line[i] == '|' && (i == 0 || line[i-1] != '\\') {
			cols = append(cols, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(line[i])
	}
	return append(cols, cur.String())
}

// excuseCopyPlaceholder matches one <placeholder> left in a copy.
var excuseCopyPlaceholder = regexp.MustCompile(`<[A-Za-z0-9|]+>`)

// excuseCopyFill fills a documented copy's placeholders from vals, keeping the
// --excuse syntax pair "<link>:<reason>" / "<link>: <reason>" as written. It
// reports false when a placeholder is left without a value.
func excuseCopyFill(tmpl string, vals map[string]string) (string, bool) {
	hints := []string{"<link>:<reason>", "<link>: <reason>"}
	s := tmpl
	for i, h := range hints {
		s = strings.ReplaceAll(s, h, "\x00"+strconv.Itoa(i+1)+"\x00")
	}
	for k, v := range vals {
		s = strings.ReplaceAll(s, k, v)
	}
	complete := !excuseCopyPlaceholder.MatchString(s)
	for i, h := range hints {
		s = strings.ReplaceAll(s, "\x00"+strconv.Itoa(i+1)+"\x00", h)
	}
	return s, complete
}

// excuseCopyMatch asserts got equals one of row's documented copies once
// filled with vals, and marks that copy covered.
func excuseCopyMatch(t *testing.T, rows map[string][]string, covered map[string][]bool, row string, vals map[string]string, got string) {
	t.Helper()
	var tried []string
	for i, tmpl := range rows[row] {
		want, complete := excuseCopyFill(tmpl, vals)
		if !complete {
			continue
		}
		tried = append(tried, want)
		if got == want {
			covered[row][i] = true
			return
		}
	}
	assert.Failf(t, "printed copy is not documented", "%s prints %q;\nits filled documented copies are %q", row, got, tried)
}

// excuseCopyLedger builds the Ledger the amend cases need, through the CLI
// with a pinned clock: 2026-12-14 stretch done, 2026-12-15 stretch floor,
// 2026-12-16 stretch excused, 2026-12-17 a recorded miss, and nothing on
// 2026-12-18. The cases then run on the evening of 2026-12-20.
func excuseCopyLedger(t *testing.T) string {
	t.Helper()
	t.Setenv("LUCID_REFUSE_REAL_HOME", "1")
	t.Setenv("LUCID_NO_UPDATE_CHECK", "1")
	home := isolatedHome(t)
	withClock(t, time.Date(2026, time.December, 13, 12, 0, 0, 0, time.UTC))
	_, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, "day")
	require.NoErrorf(t, err, "lucid day: %s", stderr)
	require.NoError(t, os.WriteFile(filepath.Join(home, "engine", "chain.json"), []byte(excuseCopyChain), 0o600))

	writes := []struct {
		day  int
		args []string
	}{
		{14, []string{"closeout", "ddd", "4", "An ordinary evening."}},
		{15, []string{"closeout", "dfd", "3", "A short stretch."}},
		{16, []string{"closeout", "ded", "3", "Away tonight.", "--excuse", "stretch:travel"}},
		{17, []string{"closeout", "skip"}},
	}
	for _, w := range writes {
		withClock(t, time.Date(2026, time.December, w.day, 22, 0, 0, 0, time.UTC))
		_, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, w.args...)
		require.NoErrorf(t, err, "lucid %s: %s", strings.Join(w.args, " "), stderr)
	}
	withClock(t, time.Date(2026, time.December, 20, 22, 30, 0, 0, time.UTC))
	return home
}

// excuseCopyChainVariant returns excuseCopyChain with one span replaced.
func excuseCopyChainVariant(t *testing.T, old, replacement string) string {
	t.Helper()
	require.Equal(t, 1, strings.Count(excuseCopyChain, old), "chain variant anchor %q", old)
	return strings.Replace(excuseCopyChain, old, replacement, 1)
}

// excuseCopyRun runs one case and returns the copy it printed. A usage
// refusal must exit 2 and print "lucid closeout: <copy>" then the help
// pointer; any other refusal must exit 1 and print the copy alone. A case
// with its own chain.json loads it for the run and restores the chain after.
func excuseCopyRun(t *testing.T, home string, c excuseCopyCase) string {
	t.Helper()
	chainPath := filepath.Join(home, "engine", "chain.json")
	if c.chain != "" {
		saved, err := os.ReadFile(chainPath)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(chainPath, []byte(c.chain), 0o600))
		t.Cleanup(func() { require.NoError(t, os.WriteFile(chainPath, saved, 0o600)) })
	}
	stdout, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, c.args...)
	assert.Emptyf(t, stdout, "a refusal prints nothing on stdout")
	if c.usage {
		require.Equalf(t, 2, exitCodeForError(err), "usage refusal exit code; stderr %q", stderr)
		const prefix, pointer = "lucid closeout: ", "Run 'lucid closeout --help' for usage.\n"
		require.Truef(t, strings.HasPrefix(stderr, prefix) && strings.HasSuffix(stderr, "\n"+pointer),
			"usage refusal shape; stderr %q", stderr)
		return strings.TrimSuffix(strings.TrimPrefix(stderr, prefix), "\n"+pointer)
	}
	require.Equalf(t, 1, exitCodeForError(err), "refusal exit code; stderr %q", stderr)
	require.Truef(t, strings.HasSuffix(stderr, "\n") && strings.Count(stderr, "\n") == 1,
		"refusal prints one line; stderr %q", stderr)
	return strings.TrimSuffix(stderr, "\n")
}

// excuseCopyCorrectionRefusal appends a correction whose links and excuses
// disagree (a reason for a link that is not excused) through the storage op
// every write path shares, and returns the copy it refused with. The record
// must be untouched.
func excuseCopyCorrectionRefusal(t *testing.T, home string) string {
	t.Helper()
	path := filepath.Join(home, "engine", "days", "2026", "12", "day_2026_12_14.json")
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	err = storage.New(home).AppendEngineCorrection("day_2026_12_14", engine.Correction{
		At: "2026-12-20T22:30:00Z",
		Fields: map[string]any{
			"links":   map[string]any{"read": "done", "stretch": "skipped", "lights-out": "done"},
			"excuses": map[string]any{"stretch": "travel"},
		},
		Reason: "a mismatched correction",
		Source: "user",
	})
	require.Error(t, err)
	after, rerr := os.ReadFile(path)
	require.NoError(t, rerr)
	assert.True(t, slices.Equal(before, after), "a refused correction changed the record")
	return err.Error()
}
