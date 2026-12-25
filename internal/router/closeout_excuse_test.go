package router

import (
	"bytes"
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
	"github.com/mrz1836/lucid/internal/storage"
)

// excuseTestChain is the synthetic excused-link chain the router tests share:
// read is the survival link, stretch is marked excusable, lights-out is not.
// It sets no excuse_budget (a test that wants one sets ExcuseBudget on the
// result). Every other field is the shipped default, so the clocks and the
// backfill window are unchanged.
func excuseTestChain() engine.ChainConfig {
	c := engine.DefaultChain()
	c.Links = []engine.Link{
		{Key: "read", Name: "Read", Floor: "one page"},
		{Key: "stretch", Name: "Stretch", Floor: "one stretch", Excusable: true},
		{Key: "lights-out", Name: "Lights out", Floor: "lights off by midnight"},
	}
	c.SurvivalLink = "read"
	return c
}

// excuseTestRouter boots a router over a fresh Ledger holding the synthetic
// excused-link chain.
func excuseTestRouter(t *testing.T) (*Router, *storage.Adapter, string) {
	t.Helper()
	r, a, home := newBootedRouter(t)
	require.NoError(t, a.ScaffoldEngine())
	require.NoError(t, a.WriteChainConfig(excuseTestChain()))
	return r, a, home
}

// excuseLinks builds a read/stretch/lights-out link map from three statuses.
func excuseLinks(read, stretch, lightsOut string) map[string]string {
	return map[string]string{"read": read, "stretch": stretch, "lights-out": lightsOut}
}

// excuseLedgerHashes maps every file under home to its sha256, keyed by its
// slash path relative to home — the "nothing was written" witness a refusal
// is held to.
func excuseLedgerHashes(t *testing.T, home string) map[string]string {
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

// excuseDayBytes returns a day record's file bytes as written on disk.
func excuseDayBytes(t *testing.T, home, dayID string) []byte {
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

// excuseRefusalCases are the invalid link/excuse pairs every write path
// refuses before anything is written, with the refusal code each one gets.
func excuseRefusalCases() []struct {
	name    string
	links   map[string]string
	excuses map[string]string
	code    engine.ExcuseCode
} {
	return []struct {
		name    string
		links   map[string]string
		excuses map[string]string
		code    engine.ExcuseCode
	}{
		{
			name:  "e_without_reason",
			links: excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
			code:  engine.ExcuseNoReason,
		},
		{
			name:    "e_on_survival",
			links:   excuseLinks(engine.StatusExcused, engine.StatusDone, engine.StatusDone),
			excuses: map[string]string{"read": "travel"},
			code:    engine.ExcuseSurvivalLink,
		},
		{
			name:    "e_on_non_excusable",
			links:   excuseLinks(engine.StatusDone, engine.StatusDone, engine.StatusExcused),
			excuses: map[string]string{"lights-out": "travel"},
			code:    engine.ExcuseNotExcusable,
		},
		{
			name:    "reason_without_e",
			links:   excuseLinks(engine.StatusDone, engine.StatusSkipped, engine.StatusDone),
			excuses: map[string]string{"stretch": "travel"},
			code:    engine.ExcuseReasonWithoutE,
		},
		{
			name:    "unknown_link",
			links:   excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
			excuses: map[string]string{"stretch": "travel", "journal": "guest room"},
			code:    engine.ExcuseUnknownLink,
		},
		{
			name:    "empty_reason",
			links:   excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
			excuses: map[string]string{"stretch": "   "},
			code:    engine.ExcuseEmptyReason,
		},
	}
}

// TestRouterCloseoutExcuses covers a close-out's excused links at the router:
// the reasons land on the day record after links, the ack names the excused
// keys, a completing correction carries them, a sealed day names the amend
// path, and every invalid pair is refused with no raw entry, session or day
// record written.
func TestRouterCloseoutExcuses(t *testing.T) {
	night := atUTC(2026, 12, 20, 22, 0)

	t.Run("records_excuses", func(t *testing.T) {
		r, a, home := excuseTestRouter(t)
		res, err := r.Closeout(CloseoutRequest{
			Now: night, Links: excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
			Excuses: map[string]string{"stretch": "travel"}, Capacity: 4, Journal: "quiet night away",
		})
		require.NoError(t, err)
		assert.Equal(t, "Closed out 2026-12-20 — streak 1. Excused: stretch.", res.Ack)

		rec := readDay(t, a, "day_2026_12_20")
		assert.Equal(t, engine.StatusExcused, rec.Links["stretch"])
		assert.Equal(t, map[string]string{"stretch": "travel"}, rec.Excuses)
		assert.True(t, rec.Completed)
		assert.False(t, rec.FloorDay, "a d+e day is a full day")

		raw := excuseDayBytes(t, home, "day_2026_12_20")
		links := bytes.Index(raw, []byte(`"links"`))
		excuses := bytes.Index(raw, []byte(`"excuses"`))
		require.Positive(t, links)
		assert.Greater(t, excuses, links, "excuses is written right after links")
		assert.Contains(t, string(raw), `"stretch": "travel"`)
	})

	t.Run("reason_kept_verbatim_after_trim", func(t *testing.T) {
		r, a, _ := excuseTestRouter(t)
		_, err := r.Closeout(CloseoutRequest{
			Now: night, Links: excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
			Excuses: map[string]string{"stretch": "  guest room; no floor space  "}, Capacity: 3, Journal: "j",
		})
		require.NoError(t, err)
		assert.Equal(t, "guest room; no floor space", readDay(t, a, "day_2026_12_20").Excuses["stretch"])
	})

	t.Run("no_excuse_ack_and_record_unchanged", func(t *testing.T) {
		r, a, home := excuseTestRouter(t)
		res, err := r.Closeout(CloseoutRequest{
			Now: night, Links: excuseLinks(engine.StatusDone, engine.StatusSkipped, engine.StatusDone),
			Capacity: 4, Journal: "j",
		})
		require.NoError(t, err)
		assert.Equal(t, "Closed out 2026-12-20 — streak 1.", res.Ack)
		assert.Nil(t, readDay(t, a, "day_2026_12_20").Excuses)
		assert.NotContains(t, string(excuseDayBytes(t, home, "day_2026_12_20")), `"excuses"`)
	})

	for _, tc := range excuseRefusalCases() {
		t.Run("refused_"+tc.name, func(t *testing.T) {
			r, _, home := excuseTestRouter(t)
			before := excuseLedgerHashes(t, home)
			_, err := r.Closeout(CloseoutRequest{
				Now: night, Links: tc.links, Excuses: tc.excuses, Capacity: 3, Journal: "j",
			})
			var ee *engine.ExcuseError
			require.ErrorAs(t, err, &ee)
			assert.Equal(t, tc.code, ee.Code)
			assert.Contains(t, err.Error(), "Nothing was saved.")
			assert.Equal(t, before, excuseLedgerHashes(t, home), "a refused close-out writes nothing")
			assert.Zero(t, countFiles(t, home, "raw"))
			assert.Zero(t, countFiles(t, home, "sessions"))
			assert.Zero(t, countFiles(t, home, filepath.Join("engine", "days")))
		})
	}

	t.Run("skip_with_excuse_refused", func(t *testing.T) {
		r, _, home := excuseTestRouter(t)
		before := excuseLedgerHashes(t, home)
		_, err := r.Closeout(CloseoutRequest{Now: night, Skip: true, Excuses: map[string]string{"stretch": "travel"}})
		var ee *engine.ExcuseError
		require.ErrorAs(t, err, &ee)
		assert.Equal(t, engine.ExcuseWithSkip, ee.Code)
		assert.Equal(t, before, excuseLedgerHashes(t, home))
	})

	t.Run("completing_correction_carries_excuses", func(t *testing.T) {
		r, a, _ := excuseTestRouter(t)
		_, err := r.Closeout(CloseoutRequest{
			Now: night, Partial: true, Links: map[string]string{"stretch": engine.StatusDone}, Journal: "partial",
		})
		require.NoError(t, err)
		res, err := r.Closeout(CloseoutRequest{
			Now: night.Add(5 * time.Minute), Links: excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusFloor),
			Excuses: map[string]string{"stretch": "guest room"}, Capacity: 3, Journal: "complete",
		})
		require.NoError(t, err)
		assert.Equal(t, "Closed out 2026-12-20 — streak 1. Excused: stretch.", res.Ack)

		base, found, err := a.ReadEngineDay("day_2026_12_20")
		require.NoError(t, err)
		require.True(t, found)
		require.Len(t, base.Corrections, 1)
		assert.Contains(t, base.Corrections[0].Fields, "excuses")
		folded := readDay(t, a, "day_2026_12_20")
		assert.Equal(t, map[string]string{"stretch": "guest room"}, folded.Excuses)
		assert.True(t, folded.FloorDay, "an f+e day is a floor day")
	})

	t.Run("completing_correction_without_excuses_omits_the_field", func(t *testing.T) {
		r, a, _ := excuseTestRouter(t)
		_, err := r.Closeout(CloseoutRequest{
			Now: night, Partial: true, Links: map[string]string{"stretch": engine.StatusDone}, Journal: "partial",
		})
		require.NoError(t, err)
		_, err = r.Closeout(CloseoutRequest{
			Now: night.Add(5 * time.Minute), Links: excuseLinks(engine.StatusDone, engine.StatusDone, engine.StatusDone),
			Capacity: 3, Journal: "complete",
		})
		require.NoError(t, err)
		base, _, err := a.ReadEngineDay("day_2026_12_20")
		require.NoError(t, err)
		require.Len(t, base.Corrections, 1)
		assert.NotContains(t, base.Corrections[0].Fields, "excuses")
	})

	t.Run("sealed_day_names_the_amend_path", func(t *testing.T) {
		r, _, home := excuseTestRouter(t)
		_, err := r.Closeout(CloseoutRequest{
			Now: night, Links: excuseLinks(engine.StatusDone, engine.StatusSkipped, engine.StatusDone), Capacity: 3, Journal: "j",
		})
		require.NoError(t, err)
		before := excuseLedgerHashes(t, home)

		res, err := r.Closeout(CloseoutRequest{
			Now: night.Add(5 * time.Minute), Links: excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
			Excuses: map[string]string{"stretch": "travel"}, Capacity: 3, Journal: "again",
		})
		require.NoError(t, err)
		assert.True(t, res.Idempotent)
		assert.Equal(t, "Already closed out — streak 1. To excuse a skipped link on a sealed day: "+
			"lucid closeout amend --day 2026-12-20 --excuse <link>:<reason>.", res.Ack)
		assert.Equal(t, before, excuseLedgerHashes(t, home))

		plain, err := r.Closeout(CloseoutRequest{
			Now: night.Add(6 * time.Minute), Links: excuseLinks(engine.StatusDone, engine.StatusDone, engine.StatusDone), Journal: "x",
		})
		require.NoError(t, err)
		assert.Equal(t, "Already closed out — streak 1.", plain.Ack, "no excuse, no hint")
	})
}

// TestRouterBackfillExcuses covers a backfill's excused links: an unrecorded
// day is created with its reasons, a partial day is completed by a correction
// that carries them, a sealed day names the amend path, and every invalid
// pair is refused with nothing written.
func TestRouterBackfillExcuses(t *testing.T) {
	morning := atUTC(2026, 12, 21, 9, 0)
	target := atUTC(2026, 12, 19, 0, 0)

	t.Run("creates_with_excuses", func(t *testing.T) {
		r, a, _ := excuseTestRouter(t)
		res, err := r.Backfill(BackfillRequest{
			Now: morning, Target: &target, Links: excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
			Excuses: map[string]string{"stretch": "travel"}, Capacity: 3, Journal: "ran it away from home",
		})
		require.NoError(t, err)
		assert.True(t, res.Created)
		assert.Equal(t, "Backfilled 2026-12-19 — streak 1. Excused: stretch.", res.Ack)
		rec := readDay(t, a, "day_2026_12_19")
		assert.True(t, rec.Backfilled)
		assert.Equal(t, map[string]string{"stretch": "travel"}, rec.Excuses)
	})

	t.Run("corrects_partial_with_excuses", func(t *testing.T) {
		r, a, _ := excuseTestRouter(t)
		_, err := r.Closeout(CloseoutRequest{
			Now: atUTC(2026, 12, 19, 22, 0), Partial: true, Links: map[string]string{"stretch": engine.StatusDone}, Journal: "partial",
		})
		require.NoError(t, err)
		res, err := r.Backfill(BackfillRequest{
			Now: morning, Target: &target, Links: excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
			Excuses: map[string]string{"stretch": "guest room"}, Capacity: 3, Journal: "complete it",
		})
		require.NoError(t, err)
		assert.True(t, res.Corrected)
		folded := readDay(t, a, "day_2026_12_19")
		assert.True(t, folded.Completed)
		assert.Equal(t, map[string]string{"stretch": "guest room"}, folded.Excuses)
	})

	t.Run("completed_day_names_the_amend_path", func(t *testing.T) {
		r, _, home := excuseTestRouter(t)
		_, err := r.Closeout(CloseoutRequest{
			Now: atUTC(2026, 12, 19, 22, 0), Links: excuseLinks(engine.StatusDone, engine.StatusSkipped, engine.StatusDone), Journal: "j",
		})
		require.NoError(t, err)
		before := excuseLedgerHashes(t, home)
		res, err := r.Backfill(BackfillRequest{
			Now: morning, Target: &target, Links: excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
			Excuses: map[string]string{"stretch": "travel"}, Capacity: 3, Journal: "again",
		})
		require.NoError(t, err)
		assert.True(t, res.Idempotent)
		assert.Contains(t, res.Ack, "lucid closeout amend --day 2026-12-19 --excuse <link>:<reason>.")
		assert.Equal(t, before, excuseLedgerHashes(t, home))
	})

	for _, tc := range excuseRefusalCases() {
		t.Run("refused_"+tc.name, func(t *testing.T) {
			r, _, home := excuseTestRouter(t)
			before := excuseLedgerHashes(t, home)
			_, err := r.Backfill(BackfillRequest{
				Now: morning, Target: &target, Links: tc.links, Excuses: tc.excuses, Capacity: 3, Journal: "j",
			})
			var ee *engine.ExcuseError
			require.ErrorAs(t, err, &ee)
			assert.Equal(t, tc.code, ee.Code)
			assert.Equal(t, before, excuseLedgerHashes(t, home), "a refused backfill writes nothing")
		})
	}
}

// TestRouterAmendExcuses covers the router's `closeout amend --excuse` path:
// a skipped excusable link becomes excused through one appended correction,
// with or without a corrected journal; each refusal is the documented one,
// in the documented order; and an amend that would leave a record's links and
// excuses disagreeing is refused before the journal is written.
func TestRouterAmendExcuses(t *testing.T) {
	night := atUTC(2026, 12, 20, 22, 0)
	seed := func(t *testing.T, r *Router, day int, links map[string]string, excuses map[string]string) {
		t.Helper()
		_, err := r.Closeout(CloseoutRequest{
			Now: atUTC(2026, 12, day, 22, 0), Links: links, Excuses: excuses, Capacity: 3, Journal: "seeded",
		})
		require.NoError(t, err)
	}
	spec := func(link, reason string) []engine.ExcuseSpec {
		return []engine.ExcuseSpec{{Link: link, Reason: reason, Source: engine.ExcuseSourceFlag}}
	}

	t.Run("excuse_only", func(t *testing.T) {
		r, a, home := excuseTestRouter(t)
		seed(t, r, 18, excuseLinks(engine.StatusDone, engine.StatusSkipped, engine.StatusDone), nil)
		raws := countFiles(t, home, "raw")
		res, err := r.AmendCloseout(AmendCloseoutRequest{Now: night, DayArg: "2026-12-18", Excuses: spec("stretch", "travel")})
		require.NoError(t, err)
		assert.Equal(t, "Excused stretch for 2026-12-18.", res.Ack)
		assert.Equal(t, []string{"stretch"}, res.Excused)
		assert.Empty(t, res.NewRawID)
		assert.Equal(t, raws, countFiles(t, home, "raw"))

		base, _, err := a.ReadEngineDay("day_2026_12_18")
		require.NoError(t, err)
		require.Len(t, base.Corrections, 1)
		assert.Equal(t, "skipped link excused via closeout amend", base.Corrections[0].Reason)
		assert.Len(t, base.Corrections[0].Fields, 2, "links and excuses only")
		folded := readDay(t, a, "day_2026_12_18")
		assert.Equal(t, engine.StatusExcused, folded.Links["stretch"])
		assert.Equal(t, map[string]string{"stretch": "travel"}, folded.Excuses)
		assert.Equal(t, res.OldRawID, folded.RawEntryID)
	})

	t.Run("journal_and_excuse", func(t *testing.T) {
		r, a, _ := excuseTestRouter(t)
		seed(t, r, 18, excuseLinks(engine.StatusDone, engine.StatusSkipped, engine.StatusDone), nil)
		res, err := r.AmendCloseout(AmendCloseoutRequest{
			Now: night, DayArg: "2026-12-18", Journal: "guest room night", Excuses: spec("stretch", "guest room"),
		})
		require.NoError(t, err)
		assert.Equal(t, "Amended the journal and excused stretch for 2026-12-18.", res.Ack)
		require.NotEmpty(t, res.NewRawID)
		assert.Equal(t, res.NewRawID, readDay(t, a, "day_2026_12_18").RawEntryID)
		doc, err := a.ReadRaw(res.NewRawID)
		require.NoError(t, err)
		assert.Equal(t, "/closeout amend", doc.Fields["command"])
	})

	refusals := []struct {
		name  string
		setup func(t *testing.T, r *Router, a *storage.Adapter)
		req   AmendCloseoutRequest
		check func(t *testing.T, err error)
	}{
		{
			name: "outside_window",
			setup: func(t *testing.T, r *Router, _ *storage.Adapter) {
				t.Helper()
				seed(t, r, 10, excuseLinks(engine.StatusDone, engine.StatusSkipped, engine.StatusDone), nil)
			},
			req: AmendCloseoutRequest{DayArg: "2026-12-10", Excuses: spec("journal", "travel")},
			check: func(t *testing.T, err error) {
				t.Helper()
				var ae *engine.AmendExcuseError
				require.ErrorAs(t, err, &ae, "the window is checked before the excuses")
				assert.Equal(t, engine.AmendOutsideWindow, ae.Cause)
				assert.Equal(t, 7, ae.Window)
			},
		},
		{
			name: "unknown_before_record",
			req:  AmendCloseoutRequest{DayArg: "2026-12-18", Excuses: spec("journal", "travel")},
			check: func(t *testing.T, err error) {
				t.Helper()
				var ee *engine.ExcuseError
				require.ErrorAs(t, err, &ee)
				assert.Equal(t, engine.ExcuseUnknownLink, ee.Code)
			},
		},
		{
			name: "same_link_twice",
			setup: func(t *testing.T, r *Router, _ *storage.Adapter) {
				t.Helper()
				seed(t, r, 18, excuseLinks(engine.StatusDone, engine.StatusSkipped, engine.StatusDone), nil)
			},
			req: AmendCloseoutRequest{DayArg: "2026-12-18", Excuses: append(spec("stretch", "travel"), spec("stretch", "guest room")...)},
			check: func(t *testing.T, err error) {
				t.Helper()
				var ee *engine.ExcuseError
				require.ErrorAs(t, err, &ee)
				assert.Equal(t, engine.ExcuseDuplicate, ee.Code)
			},
		},
		{
			name: "no_record",
			req:  AmendCloseoutRequest{DayArg: "2026-12-18", Excuses: spec("stretch", "travel")},
			check: func(t *testing.T, err error) {
				t.Helper()
				var ae *engine.AmendExcuseError
				require.ErrorAs(t, err, &ae)
				assert.Equal(t, engine.AmendNoState, ae.Cause)
				assert.Equal(t, "stretch", ae.Link)
			},
		},
		{
			name: "link_without_state",
			setup: func(t *testing.T, r *Router, _ *storage.Adapter) {
				t.Helper()
				_, err := r.Closeout(CloseoutRequest{
					Now: atUTC(2026, 12, 18, 22, 0), Partial: true,
					Links: map[string]string{"read": engine.StatusDone}, Journal: "partial",
				})
				require.NoError(t, err)
			},
			req: AmendCloseoutRequest{DayArg: "2026-12-18", Excuses: spec("stretch", "travel")},
			check: func(t *testing.T, err error) {
				t.Helper()
				var ae *engine.AmendExcuseError
				require.ErrorAs(t, err, &ae)
				assert.Equal(t, engine.AmendNoState, ae.Cause)
			},
		},
		{
			name: "unrecognized_state",
			setup: func(t *testing.T, _ *Router, a *storage.Adapter) {
				t.Helper()
				rec := engine.BuildDayRecord(excuseTestChain(), engine.CloseoutInput{
					LogicalDay: atUTC(2026, 12, 18, 0, 0), RecordedAt: atUTC(2026, 12, 18, 22, 0), Profile: engine.DefaultProfile,
					Links: excuseLinks(engine.StatusDone, "pending", engine.StatusDone), Capacity: 3, RawEntryID: "raw_seed",
				})
				require.NoError(t, a.WriteEngineDay(rec))
			},
			req: AmendCloseoutRequest{DayArg: "2026-12-18", Excuses: spec("stretch", "travel")},
			check: func(t *testing.T, err error) {
				t.Helper()
				var ae *engine.AmendExcuseError
				require.ErrorAs(t, err, &ae)
				assert.Equal(t, engine.AmendNoState, ae.Cause)
			},
		},
		{
			name: "whitespace_journal",
			setup: func(t *testing.T, r *Router, _ *storage.Adapter) {
				t.Helper()
				seed(t, r, 18, excuseLinks(engine.StatusDone, engine.StatusSkipped, engine.StatusDone), nil)
			},
			req: AmendCloseoutRequest{DayArg: "2026-12-18", Journal: "   ", Excuses: spec("stretch", "travel")},
			check: func(t *testing.T, err error) {
				t.Helper()
				assert.ErrorContains(t, err, "journal text is required for amend")
			},
		},
		{
			name: "future_day",
			req:  AmendCloseoutRequest{DayArg: "2026-12-25", Excuses: spec("stretch", "travel")},
			check: func(t *testing.T, err error) {
				t.Helper()
				assert.ErrorContains(t, err, "cannot amend a future date")
			},
		},
		{
			name: "unreadable_day",
			req:  AmendCloseoutRequest{DayArg: "not-a-day", Excuses: spec("stretch", "travel")},
			check: func(t *testing.T, err error) {
				t.Helper()
				assert.ErrorContains(t, err, "could not read the day")
			},
		},
		{
			name: "inconsistent_record_refused_before_the_journal",
			setup: func(t *testing.T, _ *Router, a *storage.Adapter) {
				t.Helper()
				require.NoError(t, a.WriteChainConfig(func() engine.ChainConfig {
					c := excuseTestChain()
					c.Links[2].Excusable = true
					return c
				}()))
				// A hand-edited record: stretch excused with no reason on file.
				rec := engine.BuildDayRecord(excuseTestChain(), engine.CloseoutInput{
					LogicalDay: atUTC(2026, 12, 18, 0, 0), RecordedAt: atUTC(2026, 12, 18, 22, 0), Profile: engine.DefaultProfile,
					Links: excuseLinks(engine.StatusDone, engine.StatusExcused, engine.StatusSkipped), Capacity: 3, RawEntryID: "raw_seed",
				})
				require.NoError(t, a.WriteEngineDay(rec))
			},
			req: AmendCloseoutRequest{DayArg: "2026-12-18", Journal: "never written", Excuses: spec("lights-out", "travel")},
			check: func(t *testing.T, err error) {
				t.Helper()
				var ce *engine.CorrectionExcusesError
				require.ErrorAs(t, err, &ce)
				assert.Equal(t, "Ex-12", ce.ID())
			},
		},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			r, a, home := excuseTestRouter(t)
			if tc.setup != nil {
				tc.setup(t, r, a)
			}
			before := excuseLedgerHashes(t, home)
			req := tc.req
			req.Now = night
			_, err := r.AmendCloseout(req)
			require.Error(t, err)
			tc.check(t, err)
			assert.Equal(t, before, excuseLedgerHashes(t, home), "a refused amend writes nothing")
		})
	}
}
