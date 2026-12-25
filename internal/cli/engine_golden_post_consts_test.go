package cli

// The additions TestEngineGolden_NoExcuseLedger (engine_golden_test.go) holds
// the surfaces that gained content to. engine_golden_consts_test.go stays
// frozen: each surface here must equal its frozen golden once its addition
// below is removed, so these constants pin exactly what was added and nothing
// else can move.

// Per-link block additions over the no-excuse Ledger (read is the survival
// link, then stretch and lights-out; no link is excusable and nothing is
// excused). The block follows the error-budget line.
const (
	// engGoldenMetricsHumanAdded: the per-link block `metrics` gained.
	engGoldenMetricsHumanAdded = `Links, last 30 days:
  read — done 4, floor 0, skipped 0, excused 0; adherence 100% (4 of 4).
  stretch — done 2, floor 1, skipped 1, excused 0; adherence 75% (3 of 4).
  lights-out — done 2, floor 1, skipped 1, excused 0; adherence 75% (3 of 4).
`

	// engGoldenMetricsJSONAdded: the `links` key `metrics --json` gained, between
	// gates and anchors.
	engGoldenMetricsJSONAdded = `  "links": [
    {
      "key": "read",
      "name": "Read in bed",
      "in_chain": true,
      "excusable": false,
      "recorded": 4,
      "done": 4,
      "floor": 0,
      "skipped": 0,
      "excused": 0,
      "adherence": 1,
      "excuses": []
    },
    {
      "key": "stretch",
      "name": "Stretch",
      "in_chain": true,
      "excusable": false,
      "recorded": 4,
      "done": 2,
      "floor": 1,
      "skipped": 1,
      "excused": 0,
      "adherence": 0.75,
      "excuses": []
    },
    {
      "key": "lights-out",
      "name": "Lights out",
      "in_chain": true,
      "excusable": false,
      "recorded": 4,
      "done": 2,
      "floor": 1,
      "skipped": 1,
      "excused": 0,
      "adherence": 0.75,
      "excuses": []
    }
  ],
`
)
