package witnessreport

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/config"
	"github.com/mrz1836/lucid/internal/engine"
	"github.com/mrz1836/lucid/internal/provider"
	"github.com/mrz1836/lucid/internal/router"
)

// excuseCanary is the excuse reason the firewall test plants in both readers.
// It is unique enough that any appearance in an output is a leak.
const excuseCanary = "zz-canary-excuse-reason"

// excuseNow is the instant the excused-link witness tests build at: the
// Monday after six synthetic evenings (2026-12-01..06).
func excuseNow() time.Time { return time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC) }

// excuseChain is the synthetic chain the excused-link witness tests use: read
// is the survival link, stretch is excusable, and lights-out is excusable only
// when asked — so one test can excuse two links. withLightsOut false drops
// lights-out from the chain, so a record that still names it reads as a link
// no longer in the chain.
func excuseChain(lightsOutExcusable, withLightsOut bool) engine.ChainConfig {
	c := engine.DefaultChain()
	c.Links = []engine.Link{
		{Key: "read", Name: "Read", Floor: "one page"},
		{Key: "stretch", Name: "Stretch", Floor: "one stretch", Excusable: true},
	}
	if withLightsOut {
		c.Links = append(c.Links, engine.Link{
			Key: "lights-out", Name: "Lights out", Floor: "lights out", Excusable: lightsOutExcusable,
		})
	}
	c.SurvivalLink = "read"
	return c
}

// excuseDay builds the folded day record one close-out on 2026-12-<day> writes
// for the given link states and excuse reasons.
func excuseDay(chain engine.ChainConfig, day int, links, excuses map[string]string) engine.DayRecord {
	d := time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC)
	return engine.BuildDayRecord(chain, engine.CloseoutInput{
		LogicalDay: d,
		RecordedAt: d.Add(22 * time.Hour),
		Links:      links,
		Excuses:    excuses,
		Capacity:   3,
	}).Folded()
}

// excuseLinkStates maps the three synthetic links to the given states.
func excuseLinkStates(read, stretch, lightsOut string) map[string]string {
	return map[string]string{"read": read, "stretch": stretch, "lights-out": lightsOut}
}

// excuseReaders folds records through the real metrics projection over chain
// — exactly as the CLI and the scheduler do — and returns the two seams. The
// metrics result also carries human lines, which on the real router print
// every reason, so the canary test can prove the report drops them too.
func excuseReaders(t *testing.T, chain engine.ChainConfig, records []engine.DayRecord, lines []string) (fakeNumbers, fakeRecords) {
	t.Helper()
	clocks, err := chain.ClocksFor(engine.DefaultProfile)
	require.NoError(t, err)
	m := engine.BuildMetrics(engine.MetricsInput{
		Records: records,
		Chain:   chain,
		Now:     excuseNow(),
		Clocks:  clocks,
		Loc:     time.UTC,
	})
	return fakeNumbers{result: router.MetricsResult{Metrics: m, Lines: lines}}, fakeRecords{days: records}
}

// excuseWeek is six evenings with stretch excused twice (travel, guest room)
// and lights-out excused once (travel):
//
//	read:       d d d f d d
//	stretch:    e e d x d d → excused 2
//	lights-out: d e d d x d → excused 1
func excuseWeek(chain engine.ChainConfig) []engine.DayRecord {
	return []engine.DayRecord{
		excuseDay(chain, 1, excuseLinkStates(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
			map[string]string{"stretch": "travel"}),
		excuseDay(chain, 2, excuseLinkStates(engine.StatusDone, engine.StatusExcused, engine.StatusExcused),
			map[string]string{"stretch": "guest room", "lights-out": "travel"}),
		excuseDay(chain, 3, excuseLinkStates(engine.StatusDone, engine.StatusDone, engine.StatusDone), nil),
		excuseDay(chain, 4, excuseLinkStates(engine.StatusFloor, engine.StatusSkipped, engine.StatusDone), nil),
		excuseDay(chain, 5, excuseLinkStates(engine.StatusDone, engine.StatusDone, engine.StatusSkipped), nil),
		excuseDay(chain, 6, excuseLinkStates(engine.StatusDone, engine.StatusDone, engine.StatusDone), nil),
	}
}

// metricsResultJSON marshals every field of a metrics result — the projection,
// the human lines and the thresholds — so a test can search all of it.
func metricsResultJSON(t *testing.T, mr router.MetricsResult) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"metrics": mr.Metrics, "lines": mr.Lines, "thresholds": mr.Thresholds,
	})
	require.NoError(t, err)
	return string(raw)
}

// excuseRenders is every surface a built report reaches: its --json, the model
// digest, the embed batch and the markdown fallback.
func excuseRenders(t *testing.T, r Report) map[string]string {
	t.Helper()
	raw, err := json.Marshal(r)
	require.NoError(t, err)
	var embeds strings.Builder
	for _, e := range RenderEmbeds(r) {
		embeds.WriteString(embedJSON(t, e))
	}
	return map[string]string{
		"json":     string(raw),
		"digest":   reportDigest(r),
		"embed":    embedJSON(t, RenderEmbed(r)),
		"embeds":   embeds.String(),
		"markdown": RenderMarkdown(r),
	}
}

// TestWitnessReport_ExcusedCountsOnly pins what the witness sees of excused
// links: one count per link excused in the metrics window, in the per-link
// block's order (chain links first, then a key no longer in the chain), as
// links_excused in --json and as one counts-only line in the model digest, the
// embed's streak field and the markdown. With nothing excused the field and
// the line are absent and every surface is byte-identical to a report built
// from a projection with no per-link block at all — the shape before excused
// links existed.
func TestWitnessReport_ExcusedCountsOnly(t *testing.T) {
	t.Run("counts_in_block_order", func(t *testing.T) {
		chain := excuseChain(true, true)
		numbers, records := excuseReaders(t, chain, excuseWeek(chain), nil)

		r, err := BuildReport(excuseNow(), numbers, records)
		require.NoError(t, err)

		assert.Equal(t, []LinkExcused{{Link: "stretch", Excused: 2}, {Link: "lights-out", Excused: 1}}, r.LinksExcused,
			"chain order, not alphabetical; read was never excused, so it has no entry")

		const line = "Excused (last 30 days, counts only): stretch 2, lights-out 1."
		out := excuseRenders(t, r)
		assert.Contains(t, out["json"], `"links_excused":[{"link":"stretch","excused":2},{"link":"lights-out","excused":1}]`)
		assert.Contains(t, strings.Split(out["digest"], "\n"), line, "the digest carries the line on its own line")
		assert.Contains(t, out["markdown"], "\n"+line+"\n", "the markdown carries the line under the streak")

		e := RenderEmbed(r)
		require.NotEmpty(t, e.Fields)
		assert.Equal(t, fieldStreak, e.Fields[0].Name)
		assert.Equal(t, streakLine(r)+"\n"+line, e.Fields[0].Value, "the line follows the 30-day streak line")
		for _, f := range e.Fields[1:] {
			assert.NotContains(t, f.Value, "Excused (", "the line appears once, in the streak field")
		}
	})

	t.Run("single_link", func(t *testing.T) {
		chain := excuseChain(false, true)
		records := []engine.DayRecord{
			excuseDay(chain, 1, excuseLinkStates(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
				map[string]string{"stretch": "travel"}),
			excuseDay(chain, 2, excuseLinkStates(engine.StatusDone, engine.StatusDone, engine.StatusDone), nil),
		}
		numbers, recs := excuseReaders(t, chain, records, nil)

		r, err := BuildReport(excuseNow(), numbers, recs)
		require.NoError(t, err)

		assert.Equal(t, []LinkExcused{{Link: "stretch", Excused: 1}}, r.LinksExcused)
		assert.Equal(t, "Excused (last 30 days, counts only): stretch 1.", excusedLine(r))
	})

	t.Run("retired_link_after_chain_links", func(t *testing.T) {
		// lights-out was removed from the chain at a Retro, but its past
		// excused day stays excused and is counted after the chain's links.
		chain := excuseChain(false, false)
		numbers, records := excuseReaders(t, chain, excuseWeek(excuseChain(true, true)), nil)

		r, err := BuildReport(excuseNow(), numbers, records)
		require.NoError(t, err)

		assert.Equal(t, []LinkExcused{{Link: "stretch", Excused: 2}, {Link: "lights-out", Excused: 1}}, r.LinksExcused)
	})

	t.Run("omitted_when_none", func(t *testing.T) {
		chain := excuseChain(true, true)
		records := []engine.DayRecord{
			excuseDay(chain, 1, excuseLinkStates(engine.StatusDone, engine.StatusSkipped, engine.StatusDone), nil),
			excuseDay(chain, 2, excuseLinkStates(engine.StatusDone, engine.StatusDone, engine.StatusFloor), nil),
			excuseDay(chain, 3, excuseLinkStates(engine.StatusFloor, engine.StatusDone, engine.StatusDone), nil),
		}
		numbers, recs := excuseReaders(t, chain, records, nil)
		require.NotEmpty(t, numbers.result.Metrics.Links, "the projection still carries the per-link block")

		r, err := BuildReport(excuseNow(), numbers, recs)
		require.NoError(t, err)
		assert.Nil(t, r.LinksExcused)
		assert.Empty(t, excusedLine(r))

		got := excuseRenders(t, r)
		assert.NotContains(t, got["json"], "links_excused")
		for name, s := range got {
			assert.NotContainsf(t, s, "Excused (", "%s carries no excused line when nothing was excused", name)
		}

		// Byte-identical to the same week read from a projection with no
		// per-link block — the report as it rendered before excused links.
		bare := numbers
		bare.result.Metrics.Links = nil
		before, err := BuildReport(excuseNow(), bare, recs)
		require.NoError(t, err)
		assert.Equal(t, excuseRenders(t, before), got)
	})
}

// TestWitnessReport_NeverSeesExcuseReasons is the excuse-reason firewall: the
// witness sees how often each link was excused, never why. Both readers carry
// a canary reason — the metrics projection in its per-link rows and its human
// lines, the day records in their excuses map and in an amend-style
// correction — and the canary appears nowhere the report reaches: its --json,
// the model digest, the embed batch, the markdown, and every byte of the
// request the composer sends the provider. BuildReport strips the reasons on
// copies, so the readers' own values keep them. A reflect walk proves no type
// reachable from Report can hold a reason at all.
func TestWitnessReport_NeverSeesExcuseReasons(t *testing.T) {
	chain := excuseChain(true, true)
	canaryReaders := func(t *testing.T) (fakeNumbers, fakeRecords) {
		t.Helper()
		amended := excuseDay(chain, 4, excuseLinkStates(engine.StatusFloor, engine.StatusSkipped, engine.StatusDone), nil)
		amended.Corrections = append(amended.Corrections, engine.Correction{
			At: "2026-12-05T09:00:00Z",
			Fields: map[string]any{
				"links":   excuseLinkStates(engine.StatusFloor, engine.StatusExcused, engine.StatusDone),
				"excuses": map[string]string{"stretch": excuseCanary},
			},
			Reason: "skipped link excused via closeout amend",
			Source: "closeout",
		})
		records := []engine.DayRecord{
			excuseDay(chain, 1, excuseLinkStates(engine.StatusDone, engine.StatusExcused, engine.StatusDone),
				map[string]string{"stretch": excuseCanary}),
			excuseDay(chain, 2, excuseLinkStates(engine.StatusDone, engine.StatusDone, engine.StatusExcused),
				map[string]string{"lights-out": excuseCanary}),
			excuseDay(chain, 3, excuseLinkStates(engine.StatusDone, engine.StatusDone, engine.StatusDone), nil),
			amended.Folded(),
		}
		lines := []string{"Links, last 30 days:", "    excused 2026-12-01: " + excuseCanary}
		numbers, recs := excuseReaders(t, chain, records, lines)

		// The test is only real if the canary is in both readers' values.
		raw, err := json.Marshal(numbers.result.Metrics)
		require.NoError(t, err)
		require.Contains(t, string(raw), excuseCanary, "the projection's per-link rows carry the canary")
		rawDays, err := json.Marshal(recs.days)
		require.NoError(t, err)
		require.Contains(t, string(rawDays), excuseCanary, "the day records carry the canary")
		require.Equal(t, excuseCanary, recs.days[3].Excuses["stretch"], "the amend correction folded the canary in")
		return numbers, recs
	}

	t.Run("report_and_renders", func(t *testing.T) {
		numbers, records := canaryReaders(t)
		r, err := BuildReport(excuseNow(), numbers, records)
		require.NoError(t, err)

		assert.Equal(t, []LinkExcused{{Link: "stretch", Excused: 2}, {Link: "lights-out", Excused: 1}}, r.LinksExcused,
			"the counts still reach the witness")
		for name, s := range excuseRenders(t, r) {
			assert.NotContainsf(t, s, excuseCanary, "the canary reason leaked into the %s", name)
		}
	})

	t.Run("seam_strips_both_inputs", func(t *testing.T) {
		// The input seam itself: what BuildReport folds holds no reason, while
		// every count and link state it needs survives the strip.
		numbers, records := canaryReaders(t)

		mr := withoutExcuseReasons(numbers.result)
		assert.NotContains(t, metricsResultJSON(t, mr), excuseCanary, "the stripped metrics result holds no reason")
		assert.Nil(t, mr.Lines, "the human lines, which print the reasons, are dropped")
		require.Len(t, mr.Metrics.Links, len(numbers.result.Metrics.Links))
		for i, row := range mr.Metrics.Links {
			want := numbers.result.Metrics.Links[i]
			assert.Empty(t, row.Excuses, row.Key)
			assert.Equal(t, want.Excused, row.Excused, row.Key)
			assert.Equal(t, want.Recorded, row.Recorded, row.Key)
			assert.Equal(t, want.Adherence, row.Adherence, row.Key)
		}

		days := daysWithoutExcuses(records.days)
		rawDays, err := json.Marshal(days)
		require.NoError(t, err)
		assert.NotContains(t, string(rawDays), excuseCanary, "the stripped day records hold no reason")
		require.Len(t, days, len(records.days))
		for i, d := range days {
			assert.Equal(t, records.days[i].Links, d.Links, "link states survive the strip")
			assert.Len(t, d.Corrections, len(records.days[i].Corrections), "corrections are kept, minus their reasons")
		}
		assert.Equal(t, engine.WeekWindow(records.days, excuseNow(), time.UTC), engine.WeekWindow(days, excuseNow(), time.UTC),
			"the 7-day window folds exactly as before the strip")
	})

	t.Run("readers_never_mutated", func(t *testing.T) {
		numbers, records := canaryReaders(t)
		before := metricsResultJSON(t, numbers.result)
		beforeDays, err := json.Marshal(records.days)
		require.NoError(t, err)

		_, err = BuildReport(excuseNow(), numbers, records)
		require.NoError(t, err)

		after := metricsResultJSON(t, numbers.result)
		afterDays, err := json.Marshal(records.days)
		require.NoError(t, err)
		assert.JSONEq(t, before, after, "the metrics reader's result is untouched")
		assert.JSONEq(t, string(beforeDays), string(afterDays), "the day records reader's records are untouched")
	})

	t.Run("compose_request", func(t *testing.T) {
		numbers, records := canaryReaders(t)
		dir := t.TempDir()
		fake := &provider.Fake{Script: []provider.Exchange{{Content: wellFormedReply}}}
		c := New(Deps{
			SystemPrompt: writeFile(t, dir, "system.md", "You are the witness-report voice."),
			Template:     writeFile(t, dir, "template.md", "Weekly witness report template."),
			Provider:     config.ProviderConfig{Backend: "fake"},
			Numbers:      numbers,
			Records:      records,
			Build:        func(config.ProviderConfig) (provider.Provider, error) { return fake, nil },
		})

		r, err := c.Compose(context.Background(), excuseNow())
		require.NoError(t, err)
		require.True(t, r.UsedLLM)

		require.Len(t, fake.Requests, 1, "exactly one model call")
		req := fake.Requests[0]
		sent := make([]string, 0, 2+2*len(req.Messages))
		sent = append(sent, req.Intent, req.System)
		for _, m := range req.Messages {
			sent = append(sent, string(m.Role), m.Content)
		}
		assert.NotContains(t, strings.Join(sent, "\n"), excuseCanary, "the canary reason leaked into the provider request")
		assert.Contains(t, requestBody(t, fake), "Excused (last 30 days, counts only): stretch 2, lights-out 1.",
			"the model is grounded on the counts")
		for name, s := range excuseRenders(t, r) {
			assert.NotContainsf(t, s, excuseCanary, "the canary reason leaked into the composed %s", name)
		}
	})

	t.Run("no_report_type_holds_a_reason", func(t *testing.T) {
		assertNoExcuseReasonType(t, reflect.TypeOf(Report{}))
	})
}

// excuseReasonTypes are the engine and router types that carry excuse
// reasons: the per-link row and its dated reasons, the status summary, the
// day record and its corrections, and the projections that hold them.
//
//nolint:gochecknoglobals // a fixed test table
var excuseReasonTypes = []reflect.Type{
	reflect.TypeOf(engine.LinkExcuse{}),
	reflect.TypeOf(engine.LinkWindow{}),
	reflect.TypeOf(engine.ExcusedReason{}),
	reflect.TypeOf(engine.ExcusedSummary{}),
	reflect.TypeOf(engine.DayRecord{}),
	reflect.TypeOf(engine.Correction{}),
	reflect.TypeOf(engine.Metrics{}),
	reflect.TypeOf(engine.Status{}),
	reflect.TypeOf(router.MetricsResult{}),
}

// assertNoExcuseReasonType walks every type reachable from root — struct
// fields, pointers, slices, arrays and maps — and fails on any excuse-reason
// type, any field named Excuses or tagged excuses / reasons, and any interface
// field, which could hold anything. Only Lucid's own types are walked into, so
// the walk ends at the standard library (time.Time and the like).
func assertNoExcuseReasonType(t *testing.T, root reflect.Type) {
	t.Helper()
	forbidden := map[reflect.Type]bool{}
	for _, ft := range excuseReasonTypes {
		forbidden[ft] = true
	}
	seen := map[reflect.Type]bool{}
	var walk func(typ reflect.Type, path string)
	walk = func(typ reflect.Type, path string) {
		switch typ.Kind() { //nolint:exhaustive // only container and struct kinds lead to more types
		case reflect.Pointer, reflect.Slice, reflect.Array:
			walk(typ.Elem(), path+"[]")
			return
		case reflect.Map:
			walk(typ.Key(), path+"{key}")
			walk(typ.Elem(), path+"{}")
			return
		case reflect.Interface:
			assert.Failf(t, "interface field", "%s is an interface — it could carry an excuse reason", path)
			return
		case reflect.Struct:
		default:
			return
		}
		assert.Falsef(t, forbidden[typ], "%s is %s, which carries excuse reasons", path, typ)
		if seen[typ] || !strings.HasPrefix(typ.PkgPath(), "github.com/mrz1836/lucid/") {
			return
		}
		seen[typ] = true
		for i := range typ.NumField() {
			f := typ.Field(i)
			tag := strings.Split(f.Tag.Get("json"), ",")[0]
			fp := path + "." + f.Name
			assert.NotEqualf(t, "Excuses", f.Name, "%s is an excuses field", fp)
			assert.NotContainsf(t, []string{"excuses", "reasons"}, tag, "%s is tagged %q", fp, tag)
			walk(f.Type, fp)
		}
	}
	walk(root, root.Name())
	assert.Truef(t, seen[reflect.TypeOf(LinkExcused{})], "the walk reached LinkExcused, so it covers the excused counts")
}
