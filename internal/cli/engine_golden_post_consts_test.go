package cli

// The goldens written after the excused-link change.
//
// First, the additions TestEngineGolden_NoExcuseLedger (engine_golden_test.go)
// holds the surfaces that gained content to. engine_golden_consts_test.go stays
// frozen: each surface here must equal its frozen golden once its addition
// below is removed, so these constants pin exactly what was added and nothing
// else can move.
//
// Then the goldens of TestEngineGolden_ExcusedLedger: a Ledger with excused
// links, every surface compared exactly.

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

// Day view additions over the same Ledger: the Links: line that follows the
// Engine: line, in chain order. `day --json` already carried the record's links
// map, so it stays exact.
const (
	// engGoldenDayFullHumanAdded: the Links: line `day 2026-12-10` gained.
	engGoldenDayFullHumanAdded = `Links: read done, stretch done, lights-out done
`

	// engGoldenDayFloorHumanAdded: the Links: line `day 2026-12-11` gained.
	engGoldenDayFloorHumanAdded = `Links: read done, stretch floor, lights-out skipped
`

	// engGoldenDaySkipHumanAdded: nothing — a skip record has no link states, so
	// `day 2026-12-14` prints no Links: line and reads exactly as frozen.
	engGoldenDaySkipHumanAdded = ``
)

// Inputs for TestEngineGolden_ExcusedLedger.
const (
	// engGoldenExcusedChainFixture is the synthetic chain with stretch marked
	// excusable and an excuse budget of 2 per link in 30 days.
	engGoldenExcusedChainFixture = `{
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
  "excuse_budget": { "per_link": 2, "window_days": 30 },
  "chain_start": null,
  "footprint_cap_minutes": 30,
  "slo": { "isolated_miss_budget_per_30d": 4, "gate_threshold": 0.85, "gates": [30, 60, 90] },
  "bell": { "enabled": true },
  "escalation": { "l1_enabled": true, "l2_enabled": false, "tripwire_time": "06:00" },
  "away_mode": null,
  "profiles": {
    "nights": { "bell_time": "08:30", "tripwire_time": "17:00", "rollover": "12:00" }
  }
}
`

	// engGoldenExcusedExcuseFile is the --excuse-file `closeout amend` reads.
	engGoldenExcusedExcuseFile = `stretch: guest room
`
)

// Write acks for TestEngineGolden_ExcusedLedger (engine_golden_test.go).
const (
	// engGoldenExcusedCloseoutAck: `closeout dex 4 quiet night away --excuse
	// stretch:travel` on 2026-11-30, an excused close-out within the budget.
	engGoldenExcusedCloseoutAck = `exit 0
--- stdout
Closed out 2026-11-30 — streak 1. Excused: stretch.
--- stderr
`

	// engGoldenExcusedOverBudgetAck: `closeout ded 4 … --excuse stretch:travel` on
	// 2026-12-02, the third excuse in 30 days against a budget of 2 — accepted
	// all the same.
	engGoldenExcusedOverBudgetAck = `exit 0
--- stdout
Closed out 2026-12-02 — streak 3. Excused: stretch.
--- stderr
`

	// engGoldenExcusedBackfillAck: `closeout backfill yesterday dex 3 … --excuse
	// stretch:travel` filling 2026-12-03 from the evening of 2026-12-04.
	engGoldenExcusedBackfillAck = `exit 0
--- stdout
Backfilled 2026-12-03 — streak 5. Excused: stretch.
--- stderr
`

	// engGoldenExcusedAmendAck: `closeout amend --day @yesterday --excuse-file …`
	// on the morning of 2026-12-21, turning 2026-12-20's skipped stretch into
	// excused.
	engGoldenExcusedAmendAck = `exit 0
--- stdout
Excused stretch for 2026-12-20.
--- stderr
`
)

// Write --json receipts.
const (
	// engGoldenExcusedCloseoutJSON: engGoldenExcusedCloseoutAck's write under --json.
	engGoldenExcusedCloseoutJSON = `exit 0
--- stdout
{
  "receipt_id": "raw_2026_11_30_22_00",
  "logical_date": "2026-11-30"
}
--- stderr
`

	// engGoldenExcusedOverBudgetJSON: engGoldenExcusedOverBudgetAck's write under --json.
	engGoldenExcusedOverBudgetJSON = `exit 0
--- stdout
{
  "receipt_id": "raw_2026_12_02_22_00",
  "logical_date": "2026-12-02"
}
--- stderr
`

	// engGoldenExcusedBackfillJSON: engGoldenExcusedBackfillAck's write under --json.
	engGoldenExcusedBackfillJSON = `exit 0
--- stdout
{
  "receipt_id": "raw_2026_12_04_22_10",
  "logical_date": "2026-12-03"
}
--- stderr
`

	// engGoldenExcusedAmendJSON: engGoldenExcusedAmendAck's write under --json: an
	// excuse-only amend writes no raw entry, so the receipt is the day record.
	engGoldenExcusedAmendJSON = `exit 0
--- stdout
{
  "receipt_id": "day_2026_12_20",
  "logical_date": "2026-12-20"
}
--- stderr
`
)

// The unpinned close-outs.
const (
	// engGoldenExcusedFillerAcks: every unpinned close-out in clock order — its instant
	// and arguments, then its transcript. 2026-12-01 is the second excuse in the
	// budget window, 2026-12-08 an honest miss, 2026-12-05 and 2026-12-27 skip the
	// survival link, and 2026-12-20 records the skipped stretch the amend excuses.
	engGoldenExcusedFillerAcks = `2026-12-01 22:00 closeout ded 3 Reading on the train. --excuse stretch:travel
exit 0
--- stdout
Closed out 2026-12-01 — streak 2. Excused: stretch.
--- stderr
2026-12-04 22:00 closeout ddd 4 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-04 — streak 1.
--- stderr
2026-12-05 22:00 closeout xxd 2/tired An ordinary evening.
exit 0
--- stdout
Recorded 2026-12-05 — the survival link didn't run, so it's a miss.
--- stderr
2026-12-06 22:00 closeout ddd 4 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-06 — streak 1.
--- stderr
2026-12-07 22:00 closeout ffd 3 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-07 — streak 2.
--- stderr
2026-12-08 22:00 closeout skip
exit 0
--- stdout
Recorded a miss for 2026-12-08.
--- stderr
2026-12-09 22:00 closeout ddd 4 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-09 — streak 1.
--- stderr
2026-12-10 22:00 closeout ddd 5 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-10 — streak 2.
--- stderr
2026-12-11 22:00 closeout fff 2/sore An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-11 — streak 3.
--- stderr
2026-12-12 22:00 closeout ddd 4 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-12 — streak 4.
--- stderr
2026-12-13 22:00 closeout ddd 4 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-13 — streak 5.
--- stderr
2026-12-14 22:00 closeout fxd 3 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-14 — streak 6.
--- stderr
2026-12-15 22:00 closeout ddd 4 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-15 — streak 7.
--- stderr
2026-12-16 22:00 closeout ddd 5 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-16 — streak 8.
--- stderr
2026-12-17 22:00 closeout ddd 4 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-17 — streak 9.
--- stderr
2026-12-18 22:00 closeout ffd 3 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-18 — streak 10.
--- stderr
2026-12-19 22:00 closeout ddd 4 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-19 — streak 11.
--- stderr
2026-12-20 22:00 closeout dxd 3 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-20 — streak 12.
--- stderr
2026-12-21 22:00 closeout ddd 4 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-21 — streak 13.
--- stderr
2026-12-22 22:00 closeout ddd 4 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-22 — streak 14.
--- stderr
2026-12-23 22:00 closeout fdf 3 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-23 — streak 15.
--- stderr
2026-12-25 22:00 closeout ddd 5 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-25 — streak 1.
--- stderr
2026-12-26 22:00 closeout ddd 4 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-26 — streak 2.
--- stderr
2026-12-27 22:00 closeout xxx 1/sick An ordinary evening.
exit 0
--- stdout
Recorded 2026-12-27 — the survival link didn't run, so it's a miss.
--- stderr
2026-12-28 22:00 closeout ddd 3 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-28 — streak 1.
--- stderr
2026-12-29 22:00 closeout ffd 3 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-29 — streak 2.
--- stderr
2026-12-30 22:00 closeout ddd 4 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-30 — streak 3.
--- stderr
2026-12-31 22:00 closeout ddd 4 An ordinary evening.
exit 0
--- stdout
Closed out 2026-12-31 — streak 4.
--- stderr
`
)

// Ledger bytes.
const (
	// engGoldenExcusedDayFiles: every file under engine/days as "path sha256", sorted by
	// path, after the writes.
	engGoldenExcusedDayFiles = `engine/days/2026/11/day_2026_11_30.json 9570705d9a36661b72558801696ffd6be33261cffc856dd27f2e4d9d3848b89d
engine/days/2026/12/day_2026_12_01.json c1685ef957f66e17f026a8db4516159467d43d3fd8ee689e8d8b114dffbb6fdf
engine/days/2026/12/day_2026_12_02.json 66e745c87e94097eb11905eea1590bafb3ef1f79c0ac540de037d09b298fe0c0
engine/days/2026/12/day_2026_12_03.json 2c9990cb221dffb3936e61479bb53f01cb5c4b36ae2159cbdeba4fd2d584f4ba
engine/days/2026/12/day_2026_12_04.json 43d157b48f73474626bd554de24f5451c7a36d47fd27cdec393b8f02cd127404
engine/days/2026/12/day_2026_12_05.json 2eb00f8502a10f9f0edfbc0e9f238c2712ecd9a6741685d3f14402ba5ce9d832
engine/days/2026/12/day_2026_12_06.json 130e8b660f6a34caeca8a9770ee193253a8f94d0d05dc435ad56905b55f9d511
engine/days/2026/12/day_2026_12_07.json 3d198d5bd6246d60a86805fcfa3fdbf2020c79149a7aa02cc6a888ade49864aa
engine/days/2026/12/day_2026_12_08.json b4b811754486e770781a0ce2417e7934ebd740b412d74ea3655d4554d2cc9cd4
engine/days/2026/12/day_2026_12_09.json 766f0eebc5a8a6dcaf57c1a63d4fa12b9b9e2a779f2e7f3b420136506dc9d048
engine/days/2026/12/day_2026_12_10.json 183a76559660e9f1d64cba7b5b8a062af11b521a9aa330d9f5ecb654d5c83932
engine/days/2026/12/day_2026_12_11.json c0d8c01723e2801abed20874fcb54e08168d06db7765028c5b380d978d4df4b0
engine/days/2026/12/day_2026_12_12.json 3cb34e77e0734e25adc76e0562fec3e0236a041757875f5df3530296b8473b52
engine/days/2026/12/day_2026_12_13.json c21f08e5b26b6687c7e2ffcde17aecf387e8aa15c64a87c6e76250ac17c87c97
engine/days/2026/12/day_2026_12_14.json e3aec25c9285db46a538baf667db2e9901b49c574039e0a134e97c1ac07016b5
engine/days/2026/12/day_2026_12_15.json ebe0bcbdacd9b86ea1f9e0a865b622ce5a0d833bc18bce64488d7f5e7a1eab81
engine/days/2026/12/day_2026_12_16.json bd7ffe443ffa72311fc8f0f9125a0438d9e1b6801e09c63694c4dca3bd826064
engine/days/2026/12/day_2026_12_17.json 9c07503785f492390234bf1eb7b37a36098f1cf6329f0248dd7445d95fc84075
engine/days/2026/12/day_2026_12_18.json fb3a56d6161368286f3a26aba62143633e52ed9f361954202e6fd18748c0164e
engine/days/2026/12/day_2026_12_19.json 49da16f2580d1b189f3e3dd4430ff3a23c9407f7f8284fb33711c4e497fb3b6f
engine/days/2026/12/day_2026_12_20.json 2ff2548e28dc3671313f3ce80d08684ce30dfb9fd206dc0cbd1edc9be5546c3d
engine/days/2026/12/day_2026_12_21.json ca604ee1a5e364c40cd8be6c6531829c74edb1bc477957a0119876786de54467
engine/days/2026/12/day_2026_12_22.json d4e73283d74a004437ed0b5cdd8188fc9ca6a9df4d90eafb6746cd778e58bb15
engine/days/2026/12/day_2026_12_23.json bdd63610aacf574b8346a75e57c7026a35979100394059f39bcbb1197b79f771
engine/days/2026/12/day_2026_12_25.json c4d99e153212505a85eccec91e716e0ca35b4d6e74e6f27a8844d7341e91ef1f
engine/days/2026/12/day_2026_12_26.json 4ccc9957b86b6791a067cf89aef464c97854b3a17caaf9fe6b9a6cbcd7ebc460
engine/days/2026/12/day_2026_12_27.json 568013811ae67001feac0bdf7a5265747116c27f6f0907845c95a2b9e5aff16a
engine/days/2026/12/day_2026_12_28.json 1564389497a7faab3c41c31da3ce5b78e0140dcb3779f50abe13527dc371f3e2
engine/days/2026/12/day_2026_12_29.json edfe073aa6db758464ac51ab23d02f0d7ee942e19482acaf63c39574be82febd
engine/days/2026/12/day_2026_12_30.json 299a5160faa7f1ae964021551759a8af705ceb1356c3332c2623a55245229f61
engine/days/2026/12/day_2026_12_31.json 03320225bc41731fb30fa10f118cff74b058e66aa23a726767e6b1e329afef84
`

	// engGoldenExcusedDayCloseoutFile: engine/days/2026/12/day_2026_12_02.json, the
	// over-budget excused close-out: excuses follows links.
	engGoldenExcusedDayCloseoutFile = `{
  "day_id": "day_2026_12_02",
  "logical_date": "2026-12-02",
  "recorded_at": "2026-12-02T22:00:00Z",
  "mode": "green",
  "mode_declared_at": "",
  "links": {
    "lights-out": "done",
    "read": "done",
    "stretch": "excused"
  },
  "excuses": {
    "stretch": "travel"
  },
  "floor_day": false,
  "completed": true,
  "missed": false,
  "partial": false,
  "capacity": 4,
  "limiter_tag": "",
  "raw_entry_id": "raw_2026_12_02_22_00",
  "backfilled": false,
  "storm": false,
  "profile": "default",
  "corrections": []
}
`

	// engGoldenExcusedDayBackfillFile: engine/days/2026/12/day_2026_12_03.json, the
	// excused backfill.
	engGoldenExcusedDayBackfillFile = `{
  "day_id": "day_2026_12_03",
  "logical_date": "2026-12-03",
  "recorded_at": "2026-12-04T22:10:00Z",
  "mode": "green",
  "mode_declared_at": "",
  "links": {
    "lights-out": "skipped",
    "read": "done",
    "stretch": "excused"
  },
  "excuses": {
    "stretch": "travel"
  },
  "floor_day": false,
  "completed": true,
  "missed": false,
  "partial": false,
  "capacity": 3,
  "limiter_tag": "",
  "raw_entry_id": "raw_2026_12_04_22_10",
  "backfilled": true,
  "storm": false,
  "profile": "default",
  "corrections": []
}
`

	// engGoldenExcusedDayAmendFile: engine/days/2026/12/day_2026_12_20.json: the body
	// still reads stretch skipped, and the one appended correction carries the full
	// links and excuses maps.
	engGoldenExcusedDayAmendFile = `{
  "day_id": "day_2026_12_20",
  "logical_date": "2026-12-20",
  "recorded_at": "2026-12-20T22:00:00Z",
  "mode": "green",
  "mode_declared_at": "",
  "links": {
    "lights-out": "done",
    "read": "done",
    "stretch": "skipped"
  },
  "floor_day": false,
  "completed": true,
  "missed": false,
  "partial": false,
  "capacity": 3,
  "limiter_tag": "",
  "raw_entry_id": "raw_2026_12_20_22_00",
  "backfilled": false,
  "storm": false,
  "profile": "default",
  "corrections": [
    {
      "at": "2026-12-21T09:00:00Z",
      "fields": {
        "excuses": {
          "stretch": "guest room"
        },
        "links": {
          "lights-out": "done",
          "read": "done",
          "stretch": "excused"
        }
      },
      "reason": "skipped link excused via closeout amend",
      "source": "user"
    }
  ]
}
`

	// engGoldenExcusedChainFile: engine/chain.json after the writes: the chain_start
	// stamp keeps excusable and excuse_budget.
	engGoldenExcusedChainFile = `{
  "version": 1,
  "chain_id": "evening_chain",
  "label": "Read. Stretch. Lights out.",
  "bell_time": "19:00",
  "rollover": "04:00",
  "backfill_window_days": 7,
  "links": [
    {
      "key": "read",
      "name": "Read in bed",
      "floor": "one page"
    },
    {
      "key": "stretch",
      "name": "Stretch",
      "floor": "one stretch",
      "excusable": true
    },
    {
      "key": "lights-out",
      "name": "Lights out",
      "floor": "lights off by midnight"
    }
  ],
  "survival_link": "read",
  "excuse_budget": {
    "per_link": 2,
    "window_days": 30
  },
  "chain_start": "2026-11-30",
  "footprint_cap_minutes": 30,
  "slo": {
    "isolated_miss_budget_per_30d": 4,
    "gate_threshold": 0.85,
    "gates": [
      30,
      60,
      90
    ]
  },
  "bell": {
    "enabled": true
  },
  "escalation": {
    "l1_enabled": true,
    "l2_enabled": false,
    "tripwire_time": "06:00"
  },
  "away_mode": null,
  "profiles": {
    "nights": {
      "bell_time": "08:30",
      "tripwire_time": "17:00",
      "rollover": "12:00"
    }
  }
}
`

	// engGoldenExcusedStatusFile: engine/status.json after the writes, with
	// excused_30d last.
	engGoldenExcusedStatusFile = `{
  "current_streak": 4,
  "longest_streak": 15,
  "chain_start": "2026-11-30",
  "raw_days_accounted": 31,
  "adherence_7d": {
    "length": 7,
    "adherence": 0.8571428571428571,
    "completed": 6,
    "decided": 7,
    "floor_days": 1,
    "floor_day_ratio": 0.14285714285714285,
    "days_accounted": 7
  },
  "adherence_30d": {
    "length": 30,
    "adherence": 0.896551724137931,
    "completed": 26,
    "decided": 29,
    "floor_days": 6,
    "floor_day_ratio": 0.20689655172413793,
    "days_accounted": 29
  },
  "error_budget": {
    "budget": 4,
    "burn": 3,
    "remaining": 1,
    "exceeded": false
  },
  "consecutive_misses": 0,
  "escalation_state": "none",
  "storm_state": "none",
  "storm_through": null,
  "stake_owed": false,
  "witness_lapsed": false,
  "active_profile": "default",
  "days_to_next_gate": 29,
  "excused_30d": {
    "count": 3,
    "reasons": [
      {
        "date": "2026-12-02",
        "link": "stretch",
        "reason": "travel"
      },
      {
        "date": "2026-12-03",
        "link": "stretch",
        "reason": "travel"
      },
      {
        "date": "2026-12-20",
        "link": "stretch",
        "reason": "guest room"
      }
    ]
  }
}
`
)

// Reads over the finished Ledger (2026-12-31 22:30).
const (
	// engGoldenExcusedStatusHuman: `status`, with the excused line after the error budget.
	engGoldenExcusedStatusHuman = `exit 0
--- stdout
Streak: 4 (longest 15).
7-day adherence: 86% (6/7 decided, 7 accounted; floor-days 1, 14% floor).
30-day adherence: 90% (26/29 decided, 29 accounted; floor-days 6, 21% floor).
Error budget: 3/4 isolated misses spent (1 left).
Excused (30 days): 3 — 2026-12-02 stretch (travel); 2026-12-03 stretch (travel); 2026-12-20 stretch (guest room).
Days to next gate: 29.
--- stderr
`

	// engGoldenExcusedStatusJSON: `status --json`, with excused_30d.
	engGoldenExcusedStatusJSON = `exit 0
--- stdout
{
  "current_streak": 4,
  "longest_streak": 15,
  "chain_start": "2026-11-30",
  "raw_days_accounted": 31,
  "adherence_7d": {
    "length": 7,
    "adherence": 0.8571428571428571,
    "completed": 6,
    "decided": 7,
    "floor_days": 1,
    "floor_day_ratio": 0.14285714285714285,
    "days_accounted": 7
  },
  "adherence_30d": {
    "length": 30,
    "adherence": 0.896551724137931,
    "completed": 26,
    "decided": 29,
    "floor_days": 6,
    "floor_day_ratio": 0.20689655172413793,
    "days_accounted": 29
  },
  "error_budget": {
    "budget": 4,
    "burn": 3,
    "remaining": 1,
    "exceeded": false
  },
  "consecutive_misses": 0,
  "escalation_state": "none",
  "storm_state": "none",
  "storm_through": null,
  "stake_owed": false,
  "witness_lapsed": false,
  "active_profile": "default",
  "days_to_next_gate": 29,
  "excused_30d": {
    "count": 3,
    "reasons": [
      {
        "date": "2026-12-02",
        "link": "stretch",
        "reason": "travel"
      },
      {
        "date": "2026-12-03",
        "link": "stretch",
        "reason": "travel"
      },
      {
        "date": "2026-12-20",
        "link": "stretch",
        "reason": "guest room"
      }
    ]
  }
}
--- stderr
`

	// engGoldenExcusedMetricsHuman: `metrics`, with the per-link block and the budget
	// watch-out.
	engGoldenExcusedMetricsHuman = `exit 0
--- stdout
Streak: 4 (longest 15).
30-day adherence: 90% (26/29 decided, 29 accounted; floor-days 6, 21% floor).
60-day gate adherence: 90% (28/31 decided, 31 accounted; floor-days 6, 19% floor).
90-day gate adherence: 90% (28/31 decided, 31 accounted; floor-days 6, 19% floor).
Error budget: 3/4 isolated misses spent (1 left).
Links, last 30 days:
  read — done 20, floor 6, skipped 2, excused 0; adherence 93% (26 of 28).
  stretch — done 18, floor 4, skipped 3, excused 3; adherence 88% (22 of 25).
    excused 2026-12-02: travel
    excused 2026-12-03: travel
    excused 2026-12-20: guest room
  lights-out — done 24, floor 2, skipped 2, excused 0; adherence 93% (26 of 28).
Excuse budget: stretch over — 3 excused in the last 30 days against a budget of 2 (a Retro watch-out).
--- stderr
`

	// engGoldenExcusedMetricsJSON: `metrics --json`, with links[] and each row's
	// excuse_budget.
	engGoldenExcusedMetricsJSON = `exit 0
--- stdout
{
  "current_streak": 4,
  "longest_streak": 15,
  "adherence": {
    "length": 30,
    "adherence": 0.896551724137931,
    "completed": 26,
    "decided": 29,
    "floor_days": 6,
    "floor_day_ratio": 0.20689655172413793,
    "days_accounted": 29
  },
  "misses_in_window": 3,
  "error_budget": {
    "budget": 4,
    "burn": 3,
    "remaining": 1,
    "exceeded": false
  },
  "gates": [
    {
      "length": 30,
      "adherence": {
        "length": 30,
        "adherence": 0.896551724137931,
        "completed": 26,
        "decided": 29,
        "floor_days": 6,
        "floor_day_ratio": 0.20689655172413793,
        "days_accounted": 29
      }
    },
    {
      "length": 60,
      "adherence": {
        "length": 60,
        "adherence": 0.9032258064516129,
        "completed": 28,
        "decided": 31,
        "floor_days": 6,
        "floor_day_ratio": 0.1935483870967742,
        "days_accounted": 31
      }
    },
    {
      "length": 90,
      "adherence": {
        "length": 90,
        "adherence": 0.9032258064516129,
        "completed": 28,
        "decided": 31,
        "floor_days": 6,
        "floor_day_ratio": 0.1935483870967742,
        "days_accounted": 31
      }
    }
  ],
  "links": [
    {
      "key": "read",
      "name": "Read in bed",
      "in_chain": true,
      "excusable": false,
      "recorded": 28,
      "done": 20,
      "floor": 6,
      "skipped": 2,
      "excused": 0,
      "adherence": 0.9285714285714286,
      "excuses": [],
      "excuse_budget": {
        "per_link": 2,
        "window_days": 30,
        "used": 0,
        "over": false
      }
    },
    {
      "key": "stretch",
      "name": "Stretch",
      "in_chain": true,
      "excusable": true,
      "recorded": 28,
      "done": 18,
      "floor": 4,
      "skipped": 3,
      "excused": 3,
      "adherence": 0.88,
      "excuses": [
        {
          "date": "2026-12-02",
          "reason": "travel"
        },
        {
          "date": "2026-12-03",
          "reason": "travel"
        },
        {
          "date": "2026-12-20",
          "reason": "guest room"
        }
      ],
      "excuse_budget": {
        "per_link": 2,
        "window_days": 30,
        "used": 3,
        "over": true
      }
    },
    {
      "key": "lights-out",
      "name": "Lights out",
      "in_chain": true,
      "excusable": false,
      "recorded": 28,
      "done": 24,
      "floor": 2,
      "skipped": 2,
      "excused": 0,
      "adherence": 0.9285714285714286,
      "excuses": [],
      "excuse_budget": {
        "per_link": 2,
        "window_days": 30,
        "used": 0,
        "over": false
      }
    }
  ],
  "anchors": [],
  "anchors_sunset": [],
  "ref": "2026-12-31"
}
--- stderr
`

	// engGoldenExcusedDayCloseoutHuman: `day 2026-12-02`, an excused close-out.
	engGoldenExcusedDayCloseoutHuman = `exit 0
--- stdout
Day 2026-12-02
Engine: closed out, mode green, capacity 4
Links: read done, stretch excused (travel), lights-out done
Entries: raw_2026_12_02_22_00
--- stderr
`

	// engGoldenExcusedDayCloseoutJSON: `day 2026-12-02 --json`.
	engGoldenExcusedDayCloseoutJSON = `exit 0
--- stdout
{
  "Date": "2026-12-02",
  "EngineDay": {
    "day_id": "day_2026_12_02",
    "logical_date": "2026-12-02",
    "recorded_at": "2026-12-02T22:00:00Z",
    "mode": "green",
    "mode_declared_at": "",
    "links": {
      "lights-out": "done",
      "read": "done",
      "stretch": "excused"
    },
    "excuses": {
      "stretch": "travel"
    },
    "floor_day": false,
    "completed": true,
    "missed": false,
    "partial": false,
    "capacity": 4,
    "limiter_tag": "",
    "raw_entry_id": "raw_2026_12_02_22_00",
    "backfilled": false,
    "storm": false,
    "profile": "default",
    "corrections": []
  },
  "Obs": {
    "Date": "2026-12-02",
    "Events": [],
    "RangeEvents": null
  },
  "RawEntryIDs": [
    "raw_2026_12_02_22_00"
  ],
  "Media": null
}
--- stderr
`

	// engGoldenExcusedDayAmendHuman: `day 2026-12-20`, the amended skip read folded.
	engGoldenExcusedDayAmendHuman = `exit 0
--- stdout
Day 2026-12-20
Engine: closed out, mode green, capacity 3
Links: read done, stretch excused (guest room), lights-out done
Entries: raw_2026_12_20_22_00
--- stderr
`

	// engGoldenExcusedDayAmendJSON: `day 2026-12-20 --json`.
	engGoldenExcusedDayAmendJSON = `exit 0
--- stdout
{
  "Date": "2026-12-20",
  "EngineDay": {
    "day_id": "day_2026_12_20",
    "logical_date": "2026-12-20",
    "recorded_at": "2026-12-20T22:00:00Z",
    "mode": "green",
    "mode_declared_at": "",
    "links": {
      "lights-out": "done",
      "read": "done",
      "stretch": "excused"
    },
    "excuses": {
      "stretch": "guest room"
    },
    "floor_day": false,
    "completed": true,
    "missed": false,
    "partial": false,
    "capacity": 3,
    "limiter_tag": "",
    "raw_entry_id": "raw_2026_12_20_22_00",
    "backfilled": false,
    "storm": false,
    "profile": "default",
    "corrections": [
      {
        "at": "2026-12-21T09:00:00Z",
        "fields": {
          "excuses": {
            "stretch": "guest room"
          },
          "links": {
            "lights-out": "done",
            "read": "done",
            "stretch": "excused"
          }
        },
        "reason": "skipped link excused via closeout amend",
        "source": "user"
      }
    ]
  },
  "Obs": {
    "Date": "2026-12-20",
    "Events": [],
    "RangeEvents": null
  },
  "RawEntryIDs": [
    "raw_2026_12_20_22_00"
  ],
  "Media": null
}
--- stderr
`
)
