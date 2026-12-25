package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/engine"
)

// The engine characterization goldens freeze, byte for byte, everything a Ledger
// with no excused links shows today: every close-out, backfill, skip and amend
// ack and --json receipt, the day records on disk, chain.json and status.json,
// and the status, metrics and day read surfaces. They are written against the
// code as it stands, so a later change to the close-out grammar or the read
// surfaces can prove that a Ledger it never touched still reads the same.
//
// The golden constants live in engine_golden_consts_test.go, which is never
// edited after it lands: a later change that moves any of those bytes is a
// behavior change, not a stale golden. A surface that is meant to gain content
// pins its additions in a separate file (engine_golden_post_consts_test.go) and
// keeps every frozen line (engGoldenAssertPreserved).
//
// The Ledger is built entirely through the CLI with a pinned clock and a
// synthetic three-link chain (read is the survival link, then stretch and
// lights-out), written over the scaffolded default as the sanctioned hand-edit.
// The same Ledger is built twice: once printing the human acks and once printing
// the --json receipts. A flag that only changes the output must not change what
// lands on disk, so both builds are held to the same Ledger and read goldens.
//
// Every captured output is a transcript (exit code, stdout, stderr) with the
// Ledger's temp path replaced by $LUCID_HOME. Day records are pinned as a
// relative-path → sha256 listing. Every read is followed by a check that the
// Ledger bytes did not move.
//
// The file is self-contained: it relies only on the cobra root (runRoot), the
// clock seam (withClock), an isolated LUCID_HOME (isolatedHome) and
// LUCID_REFUSE_REAL_HOME=1.

// engGoldenPin is one pinned surface: the golden constant's name, its frozen
// bytes, and the bytes this run produced.
type engGoldenPin struct {
	name string
	want string
	got  string
}

// engGoldenWrite is one Ledger write the build runs: the clock instant, the
// arguments, and the goldens for its human ack and its --json receipt.
type engGoldenWrite struct {
	at       time.Time
	args     []string
	ackName  string
	ack      string
	jsonName string
	json     string
}

// engGoldenAt is an instant in the fixed golden month (December 2026, UTC).
func engGoldenAt(day, hour, minute int) time.Time {
	return time.Date(2026, time.December, day, hour, minute, 0, 0, time.UTC)
}

// engGoldenEnv isolates the run: a fresh Ledger under t.TempDir, the real-home
// refusal, no update check, no provenance inherited from the caller's env, and
// the host zone pinned to UTC.
func engGoldenEnv(t *testing.T) string {
	t.Helper()
	t.Setenv("LUCID_REFUSE_REAL_HOME", "1")
	t.Setenv("LUCID_NO_UPDATE_CHECK", "1")
	for _, k := range []string{"LUCID_SOURCE", "LUCID_HARNESS", "LUCID_AGENT", "LUCID_MODEL", "LUCID_CHANNEL", "LUCID_THREAD"} {
		t.Setenv(k, "")
	}
	engGoldenPinHostZone(t)
	return isolatedHome(t)
}

// engGoldenPinHostZone pins the host zone to UTC until the test ends. `lucid
// day` groups a day's raw entries in the host clock's zone rather than the clock
// seam's, so without the pin the entries a day lists would depend on the
// machine's zone. No test in this package runs in parallel, so the swap is safe.
//
//nolint:gosmopolitan // the day view reads its grouping zone from the host clock, so the golden pins it to UTC
func engGoldenPinHostZone(t *testing.T) {
	t.Helper()
	prev := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = prev })
}

// engGoldenRun executes one lucid command and returns its normalized transcript.
func engGoldenRun(t *testing.T, home string, args ...string) string {
	t.Helper()
	stdout, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, args...)
	s := fmt.Sprintf("exit %d\n--- stdout\n%s--- stderr\n%s", exitCodeForError(err), stdout, stderr)
	return strings.ReplaceAll(s, home, "$LUCID_HOME")
}

// engGoldenFile reads one Ledger file verbatim, keyed by its slash-separated
// path relative to home.
func engGoldenFile(t *testing.T, home, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(rel)))
	require.NoError(t, err)
	return string(b)
}

// engGoldenTree hashes every file under root, keyed by slash-separated path
// relative to home.
func engGoldenTree(t *testing.T, home, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, werr error) error {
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
		files[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	require.NoError(t, err)
	return files
}

// engGoldenListing renders a hash map as sorted "path sha256" lines, the form
// a golden constant can hold.
func engGoldenListing(files map[string]string) string {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b strings.Builder
	for _, p := range paths {
		b.WriteString(p + " " + files[p] + "\n")
	}
	return b.String()
}

// engGoldenScaffold scaffolds the Ledger through the CLI, pins the scaffolded
// default chain.json, and replaces it with the synthetic chain — the sanctioned
// hand-edit, carrying no excusable field.
func engGoldenScaffold(t *testing.T, home string) engGoldenPin {
	t.Helper()
	withClock(t, engGoldenAt(9, 12, 0))
	_, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, "day")
	require.NoErrorf(t, err, "lucid day: %s", stderr)
	pin := engGoldenPin{"engGoldenScaffoldChainFile", engGoldenScaffoldChainFile, engGoldenFile(t, home, "engine/chain.json")}
	require.NoError(t, os.WriteFile(filepath.Join(home, "engine", "chain.json"), []byte(engGoldenChainFixture), 0o600))
	return pin
}

// engGoldenWrites is the build's write script: three close-outs (a full day, a
// floor day, and a completed day with a skipped link), one positional backfill
// of the day left open, one honest miss, and one journal amend. Each close-out
// lands after the evening bell, so it answers its own day.
func engGoldenWrites(journalFile string) []engGoldenWrite {
	return []engGoldenWrite{
		{
			at:      engGoldenAt(10, 22, 0),
			args:    []string{"closeout", "ddd", "4", "Read two chapters and turned in early."},
			ackName: "engGoldenCloseoutFullAck", ack: engGoldenCloseoutFullAck,
			jsonName: "engGoldenCloseoutFullJSON", json: engGoldenCloseoutFullJSON,
		},
		{
			at:      engGoldenAt(11, 22, 0),
			args:    []string{"closeout", "dfx", "3/sore", "A short stretch tonight."},
			ackName: "engGoldenCloseoutFloorAck", ack: engGoldenCloseoutFloorAck,
			jsonName: "engGoldenCloseoutFloorJSON", json: engGoldenCloseoutFloorJSON,
		},
		{
			at:      engGoldenAt(13, 22, 0),
			args:    []string{"closeout", "dxd", "4", "No stretch, lights out on time."},
			ackName: "engGoldenCloseoutSkippedLinkAck", ack: engGoldenCloseoutSkippedLinkAck,
			jsonName: "engGoldenCloseoutSkippedLinkJSON", json: engGoldenCloseoutSkippedLinkJSON,
		},
		{
			at:      engGoldenAt(13, 22, 10),
			args:    []string{"closeout", "backfill", "yesterday", "ddf", "3", "Filled in the evening I forgot."},
			ackName: "engGoldenBackfillAck", ack: engGoldenBackfillAck,
			jsonName: "engGoldenBackfillJSON", json: engGoldenBackfillJSON,
		},
		{
			at:      engGoldenAt(14, 22, 0),
			args:    []string{"closeout", "skip"},
			ackName: "engGoldenSkipAck", ack: engGoldenSkipAck,
			jsonName: "engGoldenSkipJSON", json: engGoldenSkipJSON,
		},
		{
			at:      engGoldenAt(15, 9, 0),
			args:    []string{"closeout", "amend", "--day", "2026-12-11", "--journal-file", journalFile},
			ackName: "engGoldenAmendAck", ack: engGoldenAmendAck,
			jsonName: "engGoldenAmendJSON", json: engGoldenAmendJSON,
		},
	}
}

// engGoldenBuild runs the write script, printing the human acks or the --json
// receipts, and returns one pin per write.
func engGoldenBuild(t *testing.T, home string, asJSON bool) []engGoldenPin {
	t.Helper()
	journalFile := filepath.Join(t.TempDir(), "amended-journal.txt")
	require.NoError(t, os.WriteFile(journalFile, []byte(engGoldenAmendJournal), 0o600))

	writes := engGoldenWrites(journalFile)
	pins := make([]engGoldenPin, 0, len(writes))
	for _, w := range writes {
		withClock(t, w.at)
		args, name, want := w.args, w.ackName, w.ack
		if asJSON {
			args, name, want = append(slices.Clone(w.args), "--json"), w.jsonName, w.json
		}
		pins = append(pins, engGoldenPin{name, want, engGoldenRun(t, home, args...)})
	}
	return pins
}

// engGoldenLedger pins the Ledger's Engine bytes: every day record by hash, and
// chain.json and status.json verbatim.
func engGoldenLedger(t *testing.T, home string) []engGoldenPin {
	t.Helper()
	days := engGoldenTree(t, home, filepath.Join(home, "engine", "days"))
	return []engGoldenPin{
		{"engGoldenDayFiles", engGoldenDayFiles, engGoldenListing(days)},
		{"engGoldenChainFile", engGoldenChainFile, engGoldenFile(t, home, "engine/chain.json")},
		{"engGoldenStatusFile", engGoldenStatusFile, engGoldenFile(t, home, "engine/status.json")},
	}
}

// engGoldenRefusal pins a compact form whose character count does not match the
// chain: it exits non-zero, prints nothing, and leaves the Ledger untouched.
func engGoldenRefusal(t *testing.T, home string) engGoldenPin {
	t.Helper()
	withClock(t, engGoldenAt(15, 22, 0))
	before := engGoldenTree(t, home, home)
	got := engGoldenRun(t, home, "closeout", "dd", "3", "Two marks for three links.")
	assert.Equal(t, before, engGoldenTree(t, home, home), "a refused close-out changed the Ledger")
	return engGoldenPin{"engGoldenCharCountRefusal", engGoldenCharCountRefusal, got}
}

// engGoldenReads pins the read surfaces over the finished Ledger — status,
// metrics, and the day view of a full day, a floor day and a skip day, each in
// prose and as --json — and checks that no read moved a Ledger byte.
func engGoldenReads(t *testing.T, home string) []engGoldenPin {
	t.Helper()
	withClock(t, engGoldenAt(15, 22, 30))
	reads := []struct {
		name string
		want string
		args []string
	}{
		{"engGoldenStatusHuman", engGoldenStatusHuman, []string{"status"}},
		{"engGoldenStatusJSON", engGoldenStatusJSON, []string{"status", "--json"}},
		{"engGoldenMetricsHuman", engGoldenMetricsHuman, []string{"metrics"}},
		{"engGoldenMetricsJSON", engGoldenMetricsJSON, []string{"metrics", "--json"}},
		{"engGoldenDayFullHuman", engGoldenDayFullHuman, []string{"day", "2026-12-10"}},
		{"engGoldenDayFullJSON", engGoldenDayFullJSON, []string{"day", "2026-12-10", "--json"}},
		{"engGoldenDayFloorHuman", engGoldenDayFloorHuman, []string{"day", "2026-12-11"}},
		{"engGoldenDayFloorJSON", engGoldenDayFloorJSON, []string{"day", "2026-12-11", "--json"}},
		{"engGoldenDaySkipHuman", engGoldenDaySkipHuman, []string{"day", "2026-12-14"}},
		{"engGoldenDaySkipJSON", engGoldenDaySkipJSON, []string{"day", "2026-12-14", "--json"}},
	}
	pins := make([]engGoldenPin, 0, len(reads))
	for _, rd := range reads {
		before := engGoldenTree(t, home, home)
		got := engGoldenRun(t, home, rd.args...)
		assert.Equalf(t, before, engGoldenTree(t, home, home), "lucid %s changed the Ledger", strings.Join(rd.args, " "))
		pins = append(pins, engGoldenPin{rd.name, rd.want, got})
	}
	return pins
}

// engGoldenAssert compares every captured surface with its golden: exactly, or
// — for a surface that gains content (engGoldenPreservedAdditions) — as the
// frozen bytes plus its pinned addition.
func engGoldenAssert(t *testing.T, pins []engGoldenPin) {
	t.Helper()
	adds := engGoldenPreservedAdditions()
	for _, p := range pins {
		if added, ok := adds[p.name]; ok {
			engGoldenAssertPreserved(t, p, added)
			continue
		}
		assert.Equalf(t, p.want, p.got, "golden %s", p.name)
	}
}

// engGoldenPreservedAdditions maps each frozen golden whose surface is meant to
// gain content to the exact bytes it gains (pinned in
// engine_golden_post_consts_test.go). Every golden not named here is compared
// exactly. The metrics surfaces gained the per-link block for every Ledger;
// the day view gained a Links: line for a day with link states (a skip record
// has none, so its addition is empty and it still reads exactly).
func engGoldenPreservedAdditions() map[string]string {
	return map[string]string{
		"engGoldenMetricsHuman":  engGoldenMetricsHumanAdded,
		"engGoldenMetricsJSON":   engGoldenMetricsJSONAdded,
		"engGoldenDayFullHuman":  engGoldenDayFullHumanAdded,
		"engGoldenDayFloorHuman": engGoldenDayFloorHumanAdded,
		"engGoldenDaySkipHuman":  engGoldenDaySkipHumanAdded,
	}
}

// engGoldenAssertPreserved holds a surface that gains content to its frozen
// golden: the run must contain the pinned addition exactly once (an empty
// addition means the surface gains nothing here), and removing it must leave
// the frozen bytes — so every frozen line or key survives, in order, and the
// addition is the only change.
func engGoldenAssertPreserved(t *testing.T, p engGoldenPin, added string) {
	t.Helper()
	if added == "" {
		assert.Equalf(t, p.want, p.got, "golden %s (preserved, nothing added)", p.name)
		return
	}
	if !assert.Equalf(t, 1, strings.Count(p.got, added), "golden %s: the pinned addition appears exactly once", p.name) {
		t.Logf("golden %s got:\n%s", p.name, p.got)
		return
	}
	assert.Equalf(t, p.want, strings.Replace(p.got, added, "", 1), "golden %s: every frozen byte is preserved", p.name)
}

// engGoldenCapture builds one Ledger end to end — scaffold, writes, refusal,
// reads — and returns every pin in order.
func engGoldenCapture(t *testing.T, asJSON bool) []engGoldenPin {
	t.Helper()
	home := engGoldenEnv(t)
	pins := []engGoldenPin{engGoldenScaffold(t, home)}
	pins = append(pins, engGoldenBuild(t, home, asJSON)...)
	pins = append(pins, engGoldenLedger(t, home)...)
	pins = append(pins, engGoldenRefusal(t, home))
	return append(pins, engGoldenReads(t, home)...)
}

// engGoldenEngine pins the pure Engine values a Ledger with no excused links
// depends on: the guided close-out prompts for the synthetic chain and the
// scaffold's default chain, marshaled.
func engGoldenEngine(t *testing.T) []engGoldenPin {
	t.Helper()
	var chain engine.ChainConfig
	require.NoError(t, json.Unmarshal([]byte(engGoldenChainFixture), &chain))
	def, err := json.MarshalIndent(engine.DefaultChain(), "", "  ")
	require.NoError(t, err)
	return []engGoldenPin{
		{"engGoldenGuidedPrompts", engGoldenGuidedPrompts, strings.Join(engine.GuidedPrompts(chain), "\n") + "\n"},
		{"engGoldenDefaultChain", engGoldenDefaultChain, string(def) + "\n"},
	}
}

// TestEngineGolden_NoExcuseLedger freezes every Engine surface of a Ledger with
// no excused links, built once with human acks and once with --json receipts.
func TestEngineGolden_NoExcuseLedger(t *testing.T) {
	t.Run("acks", func(t *testing.T) {
		engGoldenAssert(t, engGoldenCapture(t, false))
	})
	t.Run("receipts", func(t *testing.T) {
		engGoldenAssert(t, engGoldenCapture(t, true))
	})
	t.Run("engine", func(t *testing.T) {
		engGoldenAssert(t, engGoldenEngine(t))
	})
}

// The excused-ledger golden pins what a Ledger with excused links shows, after
// the excused-link change: an excused close-out, a close-out over the excuse
// budget, an excused backfill, and a skipped link turned excused by `closeout
// amend`, then the status, metrics and day read surfaces over the result.
//
// The chain is the same synthetic three links with stretch marked excusable
// and an excuse budget of 2 per link in 30 days. The build runs from 2026-11-30
// to 2026-12-31, so the metrics window (2026-12-02 to 2026-12-31) holds 28 days
// with link states, one honest miss and one unrecorded day — the per-link block
// and the budget line the usage reference shows. Two excuses fall before that
// window: they still count against the budget when the 2026-12-02 close-out
// lands (its third excuse in 30 days), and the final reads no longer see them.
//
// Like the no-excuse golden, the Ledger is built twice — human acks, then
// --json receipts on the pinned writes — and both builds are held to the same
// Ledger and read goldens. The unpinned close-outs (one per remaining night)
// never take --json; their acks are pinned together as one transcript.

// engGoldenExcusedAt is an instant in the excused build (UTC).
func engGoldenExcusedAt(month time.Month, day, hour, minute int) time.Time {
	return time.Date(2026, month, day, hour, minute, 0, 0, time.UTC)
}

// engGoldenExcusedNight is one unpinned close-out: the December night it
// answers (at 22:00) and its compact form.
type engGoldenExcusedNight struct {
	day     int
	compact []string
}

// engGoldenExcusedFiller is the build's unpinned close-outs, one per night the
// pinned writes leave open (2026-12-03 is backfilled, 2026-12-24 stays
// unrecorded). Each line is the night's link marks, capacity and journal.
func engGoldenExcusedFiller() []engGoldenExcusedNight {
	line := func(day int, marks, capacity string) engGoldenExcusedNight {
		return engGoldenExcusedNight{day: day, compact: []string{marks, capacity, "An ordinary evening."}}
	}
	return []engGoldenExcusedNight{
		{day: 1, compact: []string{"ded", "3", "Reading on the train.", "--excuse", "stretch:travel"}},
		line(4, "ddd", "4"), line(5, "xxd", "2/tired"), line(6, "ddd", "4"), line(7, "ffd", "3"),
		{day: 8, compact: []string{"skip"}},
		line(9, "ddd", "4"), line(10, "ddd", "5"), line(11, "fff", "2/sore"), line(12, "ddd", "4"),
		line(13, "ddd", "4"), line(14, "fxd", "3"), line(15, "ddd", "4"), line(16, "ddd", "5"),
		line(17, "ddd", "4"), line(18, "ffd", "3"), line(19, "ddd", "4"), line(20, "dxd", "3"),
		line(21, "ddd", "4"), line(22, "ddd", "4"), line(23, "fdf", "3"), line(25, "ddd", "5"),
		line(26, "ddd", "4"), line(27, "xxx", "1/sick"), line(28, "ddd", "3"), line(29, "ffd", "3"),
		line(30, "ddd", "4"), line(31, "ddd", "4"),
	}
}

// engGoldenExcusedWrites is the build's full write script in clock order: the
// pinned writes (with goldens) interleaved with the unpinned nights (no names).
func engGoldenExcusedWrites(excuseFile string) []engGoldenWrite {
	pinned := []engGoldenWrite{
		{
			at:      engGoldenExcusedAt(time.November, 30, 22, 0),
			args:    []string{"closeout", "dex", "4", "quiet", "night", "away", "--excuse", "stretch:travel"},
			ackName: "engGoldenExcusedCloseoutAck", ack: engGoldenExcusedCloseoutAck,
			jsonName: "engGoldenExcusedCloseoutJSON", json: engGoldenExcusedCloseoutJSON,
		},
		{
			at:      engGoldenExcusedAt(time.December, 2, 22, 0),
			args:    []string{"closeout", "ded", "4", "Last night away.", "--excuse", "stretch:travel"},
			ackName: "engGoldenExcusedOverBudgetAck", ack: engGoldenExcusedOverBudgetAck,
			jsonName: "engGoldenExcusedOverBudgetJSON", json: engGoldenExcusedOverBudgetJSON,
		},
		{
			at: engGoldenExcusedAt(time.December, 4, 22, 10),
			args: []string{
				"closeout", "backfill", "yesterday", "dex", "3", "ran", "it", "away", "from", "home",
				"--excuse", "stretch:travel",
			},
			ackName: "engGoldenExcusedBackfillAck", ack: engGoldenExcusedBackfillAck,
			jsonName: "engGoldenExcusedBackfillJSON", json: engGoldenExcusedBackfillJSON,
		},
		{
			at:      engGoldenExcusedAt(time.December, 21, 9, 0),
			args:    []string{"closeout", "amend", "--day", "@yesterday", "--excuse-file", excuseFile},
			ackName: "engGoldenExcusedAmendAck", ack: engGoldenExcusedAmendAck,
			jsonName: "engGoldenExcusedAmendJSON", json: engGoldenExcusedAmendJSON,
		},
	}
	writes := slices.Clone(pinned)
	for _, n := range engGoldenExcusedFiller() {
		writes = append(writes, engGoldenWrite{
			at:   engGoldenExcusedAt(time.December, n.day, 22, 0),
			args: append([]string{"closeout"}, n.compact...),
		})
	}
	slices.SortStableFunc(writes, func(a, b engGoldenWrite) int { return a.at.Compare(b.at) })
	return writes
}

// engGoldenExcusedBuild scaffolds the Ledger, writes the excusable chain, and
// runs the write script. A pinned write prints its human ack, or its --json
// receipt when asJSON; the unpinned nights always print their ack, and those
// acks are pinned together as one transcript.
func engGoldenExcusedBuild(t *testing.T, home string, asJSON bool) []engGoldenPin {
	t.Helper()
	withClock(t, engGoldenExcusedAt(time.November, 29, 12, 0))
	_, stderr, err := runRoot(t, BuildInfo{Version: "dev"}, "day")
	require.NoErrorf(t, err, "lucid day: %s", stderr)
	require.NoError(t, os.WriteFile(filepath.Join(home, "engine", "chain.json"), []byte(engGoldenExcusedChainFixture), 0o600))

	excuseFile := filepath.Join(t.TempDir(), "excuses.txt")
	require.NoError(t, os.WriteFile(excuseFile, []byte(engGoldenExcusedExcuseFile), 0o600))

	var pins []engGoldenPin
	var filler strings.Builder
	for _, w := range engGoldenExcusedWrites(excuseFile) {
		withClock(t, w.at)
		if w.ackName == "" {
			filler.WriteString(w.at.Format("2006-01-02 15:04") + " " + strings.Join(w.args, " ") + "\n")
			filler.WriteString(engGoldenRun(t, home, w.args...))
			continue
		}
		args, name, want := w.args, w.ackName, w.ack
		if asJSON {
			args, name, want = append(slices.Clone(w.args), "--json"), w.jsonName, w.json
		}
		pins = append(pins, engGoldenPin{name, want, engGoldenRun(t, home, args...)})
	}
	return append(pins, engGoldenPin{"engGoldenExcusedFillerAcks", engGoldenExcusedFillerAcks, filler.String()})
}

// engGoldenExcusedLedger pins the Ledger's Engine bytes: every day record by
// hash, the three days with an excused link verbatim (a close-out, a backfill,
// and an amended skip with its correction), and chain.json and status.json.
func engGoldenExcusedLedger(t *testing.T, home string) []engGoldenPin {
	t.Helper()
	days := engGoldenTree(t, home, filepath.Join(home, "engine", "days"))
	return []engGoldenPin{
		{"engGoldenExcusedDayFiles", engGoldenExcusedDayFiles, engGoldenListing(days)},
		{"engGoldenExcusedDayCloseoutFile", engGoldenExcusedDayCloseoutFile, engGoldenFile(t, home, "engine/days/2026/12/day_2026_12_02.json")},
		{"engGoldenExcusedDayBackfillFile", engGoldenExcusedDayBackfillFile, engGoldenFile(t, home, "engine/days/2026/12/day_2026_12_03.json")},
		{"engGoldenExcusedDayAmendFile", engGoldenExcusedDayAmendFile, engGoldenFile(t, home, "engine/days/2026/12/day_2026_12_20.json")},
		{"engGoldenExcusedChainFile", engGoldenExcusedChainFile, engGoldenFile(t, home, "engine/chain.json")},
		{"engGoldenExcusedStatusFile", engGoldenExcusedStatusFile, engGoldenFile(t, home, "engine/status.json")},
	}
}

// engGoldenExcusedReads pins status, metrics and two day views (the
// over-budget close-out and the amended skip), in prose and as --json, and
// checks that no read moved a Ledger byte.
func engGoldenExcusedReads(t *testing.T, home string) []engGoldenPin {
	t.Helper()
	withClock(t, engGoldenExcusedAt(time.December, 31, 22, 30))
	reads := []struct {
		name string
		want string
		args []string
	}{
		{"engGoldenExcusedStatusHuman", engGoldenExcusedStatusHuman, []string{"status"}},
		{"engGoldenExcusedStatusJSON", engGoldenExcusedStatusJSON, []string{"status", "--json"}},
		{"engGoldenExcusedMetricsHuman", engGoldenExcusedMetricsHuman, []string{"metrics"}},
		{"engGoldenExcusedMetricsJSON", engGoldenExcusedMetricsJSON, []string{"metrics", "--json"}},
		{"engGoldenExcusedDayCloseoutHuman", engGoldenExcusedDayCloseoutHuman, []string{"day", "2026-12-02"}},
		{"engGoldenExcusedDayCloseoutJSON", engGoldenExcusedDayCloseoutJSON, []string{"day", "2026-12-02", "--json"}},
		{"engGoldenExcusedDayAmendHuman", engGoldenExcusedDayAmendHuman, []string{"day", "2026-12-20"}},
		{"engGoldenExcusedDayAmendJSON", engGoldenExcusedDayAmendJSON, []string{"day", "2026-12-20", "--json"}},
	}
	pins := make([]engGoldenPin, 0, len(reads))
	for _, rd := range reads {
		before := engGoldenTree(t, home, home)
		got := engGoldenRun(t, home, rd.args...)
		assert.Equalf(t, before, engGoldenTree(t, home, home), "lucid %s changed the Ledger", strings.Join(rd.args, " "))
		pins = append(pins, engGoldenPin{rd.name, rd.want, got})
	}
	return pins
}

// engGoldenExcusedCapture builds the excused Ledger end to end and returns
// every pin in order.
func engGoldenExcusedCapture(t *testing.T, asJSON bool) []engGoldenPin {
	t.Helper()
	home := engGoldenEnv(t)
	pins := engGoldenExcusedBuild(t, home, asJSON)
	pins = append(pins, engGoldenExcusedLedger(t, home)...)
	return append(pins, engGoldenExcusedReads(t, home)...)
}

// TestEngineGolden_ExcusedLedger pins every Engine surface of a Ledger with
// excused links, built once with human acks and once with --json receipts.
// Every pin is compared exactly.
func TestEngineGolden_ExcusedLedger(t *testing.T) {
	t.Run("acks", func(t *testing.T) {
		engGoldenAssert(t, engGoldenExcusedCapture(t, false))
	})
	t.Run("receipts", func(t *testing.T) {
		engGoldenAssert(t, engGoldenExcusedCapture(t, true))
	})
}
