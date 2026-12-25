package cli

// The frozen goldens for TestEngineGolden_NoExcuseLedger (engine_golden_test.go).
// This file holds constants only and is never edited after it lands: a change
// that moves any of these bytes is a behavior change, not a stale golden. A
// surface that is meant to gain content pins its additions in a separate file
// and keeps every line frozen here.
//
// Transcripts are "exit <code>", then "--- stdout" and "--- stderr" with the
// streams verbatim, and the Ledger's temp path replaced by $LUCID_HOME.

// Inputs.
const (
	// engGoldenChainFixture is the synthetic chain.json written over the scaffolded
	// default as the sanctioned hand-edit: read is the survival link, then stretch
	// and lights-out. It carries no excusable field.
	engGoldenChainFixture = `{
  "version": 1,
  "chain_id": "evening_chain",
  "label": "Read. Stretch. Lights out.",
  "bell_time": "19:00",
  "rollover": "04:00",
  "backfill_window_days": 7,
  "links": [
    { "key": "read", "name": "Read in bed", "floor": "one page" },
    { "key": "stretch", "name": "Stretch", "floor": "one stretch" },
    { "key": "lights-out", "name": "Lights out", "floor": "lights off by midnight" }
  ],
  "survival_link": "read",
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

	// engGoldenAmendJournal is the corrected journal `closeout amend` reads from
	// --journal-file.
	engGoldenAmendJournal = `Read two chapters, then a short stretch before lights out.
`
)

// Scaffold and pure Engine values.
const (
	// engGoldenScaffoldChainFile is engine/chain.json as the scaffold writes it.
	engGoldenScaffoldChainFile = `{
  "version": 1,
  "chain_id": "night_chain",
  "label": "Journal. Dock. Read.",
  "bell_time": "19:00",
  "rollover": "04:00",
  "backfill_window_days": 7,
  "links": [
    {
      "key": "journal",
      "name": "One journal line",
      "floor": "one line, spoken or typed"
    },
    {
      "key": "dock",
      "name": "Phone to charger",
      "floor": "phone on charger"
    },
    {
      "key": "read",
      "name": "Read in bed",
      "floor": "one page"
    }
  ],
  "survival_link": "journal",
  "chain_start": null,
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

	// engGoldenDefaultChain is engine.DefaultChain(), marshaled with two-space
	// indentation and a trailing newline.
	engGoldenDefaultChain = `{
  "version": 1,
  "chain_id": "night_chain",
  "label": "Journal. Dock. Read.",
  "bell_time": "19:00",
  "rollover": "04:00",
  "backfill_window_days": 7,
  "links": [
    {
      "key": "journal",
      "name": "One journal line",
      "floor": "one line, spoken or typed"
    },
    {
      "key": "dock",
      "name": "Phone to charger",
      "floor": "phone on charger"
    },
    {
      "key": "read",
      "name": "Read in bed",
      "floor": "one page"
    }
  ],
  "survival_link": "journal",
  "chain_start": null,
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

	// engGoldenGuidedPrompts is engine.GuidedPrompts for the synthetic chain, one
	// prompt per line.
	engGoldenGuidedPrompts = `Read in bed — done / floor / skipped?
Stretch — done / floor / skipped?
Lights out — done / floor / skipped?
Capacity (1–5) and an optional one-word limiter?
One journal line?
`
)

// Write acks.
const (
	// engGoldenCloseoutFullAck: `closeout ddd 4 …` on 2026-12-10, a full day.
	engGoldenCloseoutFullAck = `exit 0
--- stdout
Closed out 2026-12-10 — streak 1.
--- stderr
`

	// engGoldenCloseoutFloorAck: `closeout dfx 3/sore …` on 2026-12-11, a floor day.
	engGoldenCloseoutFloorAck = `exit 0
--- stdout
Closed out 2026-12-11 — streak 2.
--- stderr
`

	// engGoldenCloseoutSkippedLinkAck: `closeout dxd 4 …` on 2026-12-13, a completed
	// day with a skipped link.
	engGoldenCloseoutSkippedLinkAck = `exit 0
--- stdout
Closed out 2026-12-13 — streak 1.
--- stderr
`

	// engGoldenBackfillAck: `closeout backfill yesterday ddf 3 …` filling 2026-12-12.
	engGoldenBackfillAck = `exit 0
--- stdout
Backfilled 2026-12-12 — streak 4.
--- stderr
`

	// engGoldenSkipAck: `closeout skip` on 2026-12-14, an honest miss.
	engGoldenSkipAck = `exit 0
--- stdout
Recorded a miss for 2026-12-14.
--- stderr
`

	// engGoldenAmendAck: `closeout amend --day 2026-12-11 --journal-file …`.
	engGoldenAmendAck = `exit 0
--- stdout
Amended the journal for 2026-12-11.
--- stderr
`
)

// Write --json receipts.
const (
	// engGoldenCloseoutFullJSON is engGoldenCloseoutFullAck's write under --json.
	engGoldenCloseoutFullJSON = `exit 0
--- stdout
{
  "receipt_id": "raw_2026_12_10_22_00",
  "logical_date": "2026-12-10"
}
--- stderr
`

	// engGoldenCloseoutFloorJSON is engGoldenCloseoutFloorAck's write under --json.
	engGoldenCloseoutFloorJSON = `exit 0
--- stdout
{
  "receipt_id": "raw_2026_12_11_22_00",
  "logical_date": "2026-12-11"
}
--- stderr
`

	// engGoldenCloseoutSkippedLinkJSON is engGoldenCloseoutSkippedLinkAck's write
	// under --json.
	engGoldenCloseoutSkippedLinkJSON = `exit 0
--- stdout
{
  "receipt_id": "raw_2026_12_13_22_00",
  "logical_date": "2026-12-13"
}
--- stderr
`

	// engGoldenBackfillJSON is engGoldenBackfillAck's write under --json.
	engGoldenBackfillJSON = `exit 0
--- stdout
{
  "receipt_id": "raw_2026_12_13_22_10",
  "logical_date": "2026-12-12"
}
--- stderr
`

	// engGoldenSkipJSON is engGoldenSkipAck's write under --json.
	engGoldenSkipJSON = `exit 0
--- stdout
{
  "receipt_id": "day_2026_12_14",
  "logical_date": "2026-12-14"
}
--- stderr
`

	// engGoldenAmendJSON is engGoldenAmendAck's write under --json.
	engGoldenAmendJSON = `exit 0
--- stdout
{
  "receipt_id": "raw_2026_12_15_09_00",
  "logical_date": "2026-12-11"
}
--- stderr
`
)

// Ledger bytes.
const (
	// engGoldenDayFiles lists every file under engine/days as "path sha256",
	// sorted by path, after the writes.
	engGoldenDayFiles = `engine/days/2026/12/day_2026_12_10.json 9a9963a34bbd759f82108f8ad08a4abadebbac52942e2534a9d5c7c8e05ce1ca
engine/days/2026/12/day_2026_12_11.json a5e8930b7ab7806f107870fe2d84d99508afc643bc882bb1150e944a6d71532a
engine/days/2026/12/day_2026_12_12.json 12613850183ce1f6cfbdbe6def3596320edb73d86af0c3e39efe7a9326080bf5
engine/days/2026/12/day_2026_12_13.json e461ba5618cb77cfdaf084e84f7522270881b1c93e5e69f17115c8e7178f6c9a
engine/days/2026/12/day_2026_12_14.json 5c38144ac5ba00c15ebc7a613e0d7cdb34f4f222d0f8d259e4b409427dfabb64
`

	// engGoldenChainFile is engine/chain.json after the writes (the first completed
	// close-out stamps chain_start).
	engGoldenChainFile = `{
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
      "floor": "one stretch"
    },
    {
      "key": "lights-out",
      "name": "Lights out",
      "floor": "lights off by midnight"
    }
  ],
  "survival_link": "read",
  "chain_start": "2026-12-10",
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

	// engGoldenStatusFile is engine/status.json after the writes.
	engGoldenStatusFile = `{
  "current_streak": 4,
  "longest_streak": 4,
  "chain_start": "2026-12-10",
  "raw_days_accounted": 5,
  "adherence_7d": {
    "length": 7,
    "adherence": 0.8,
    "completed": 4,
    "decided": 5,
    "floor_days": 2,
    "floor_day_ratio": 0.4,
    "days_accounted": 5
  },
  "adherence_30d": {
    "length": 30,
    "adherence": 0.8,
    "completed": 4,
    "decided": 5,
    "floor_days": 2,
    "floor_day_ratio": 0.4,
    "days_accounted": 5
  },
  "error_budget": {
    "budget": 4,
    "burn": 1,
    "remaining": 3,
    "exceeded": false
  },
  "consecutive_misses": 1,
  "escalation_state": "none",
  "storm_state": "none",
  "storm_through": null,
  "stake_owed": false,
  "witness_lapsed": false,
  "active_profile": "default",
  "days_to_next_gate": 26
}
`
)

// Refusal.
const (
	// engGoldenCharCountRefusal: `closeout dd 3 …` gives two link marks for a
	// three-link chain. It exits 1, prints nothing, and writes nothing.
	engGoldenCharCountRefusal = `exit 1
--- stdout
--- stderr
`
)

// Reads.
const (
	// engGoldenStatusHuman: `status` over the finished Ledger.
	engGoldenStatusHuman = `exit 0
--- stdout
Streak: 4 (longest 4).
7-day adherence: 80% (4/5 decided, 5 accounted; floor-days 2, 40% floor).
30-day adherence: 80% (4/5 decided, 5 accounted; floor-days 2, 40% floor).
Error budget: 1/4 isolated misses spent (3 left).
Consecutive misses: 1.
Days to next gate: 26.
--- stderr
`

	// engGoldenStatusJSON: `status --json` over the finished Ledger.
	engGoldenStatusJSON = `exit 0
--- stdout
{
  "current_streak": 4,
  "longest_streak": 4,
  "chain_start": "2026-12-10",
  "raw_days_accounted": 5,
  "adherence_7d": {
    "length": 7,
    "adherence": 0.8,
    "completed": 4,
    "decided": 5,
    "floor_days": 2,
    "floor_day_ratio": 0.4,
    "days_accounted": 5
  },
  "adherence_30d": {
    "length": 30,
    "adherence": 0.8,
    "completed": 4,
    "decided": 5,
    "floor_days": 2,
    "floor_day_ratio": 0.4,
    "days_accounted": 5
  },
  "error_budget": {
    "budget": 4,
    "burn": 1,
    "remaining": 3,
    "exceeded": false
  },
  "consecutive_misses": 1,
  "escalation_state": "none",
  "storm_state": "none",
  "storm_through": null,
  "stake_owed": false,
  "witness_lapsed": false,
  "active_profile": "default",
  "days_to_next_gate": 26
}
--- stderr
`

	// engGoldenMetricsHuman: `metrics` over the finished Ledger.
	engGoldenMetricsHuman = `exit 0
--- stdout
Streak: 4 (longest 4).
30-day adherence: 80% (4/5 decided, 5 accounted; floor-days 2, 40% floor).
60-day gate adherence: 80% (4/5 decided, 5 accounted; floor-days 2, 40% floor).
90-day gate adherence: 80% (4/5 decided, 5 accounted; floor-days 2, 40% floor).
Error budget: 1/4 isolated misses spent (3 left).
--- stderr
`

	// engGoldenMetricsJSON: `metrics --json` over the finished Ledger.
	engGoldenMetricsJSON = `exit 0
--- stdout
{
  "current_streak": 4,
  "longest_streak": 4,
  "adherence": {
    "length": 30,
    "adherence": 0.8,
    "completed": 4,
    "decided": 5,
    "floor_days": 2,
    "floor_day_ratio": 0.4,
    "days_accounted": 5
  },
  "misses_in_window": 1,
  "error_budget": {
    "budget": 4,
    "burn": 1,
    "remaining": 3,
    "exceeded": false
  },
  "gates": [
    {
      "length": 30,
      "adherence": {
        "length": 30,
        "adherence": 0.8,
        "completed": 4,
        "decided": 5,
        "floor_days": 2,
        "floor_day_ratio": 0.4,
        "days_accounted": 5
      }
    },
    {
      "length": 60,
      "adherence": {
        "length": 60,
        "adherence": 0.8,
        "completed": 4,
        "decided": 5,
        "floor_days": 2,
        "floor_day_ratio": 0.4,
        "days_accounted": 5
      }
    },
    {
      "length": 90,
      "adherence": {
        "length": 90,
        "adherence": 0.8,
        "completed": 4,
        "decided": 5,
        "floor_days": 2,
        "floor_day_ratio": 0.4,
        "days_accounted": 5
      }
    }
  ],
  "anchors": [],
  "anchors_sunset": [],
  "ref": "2026-12-14"
}
--- stderr
`

	// engGoldenDayFullHuman: `day 2026-12-10`, the full day.
	engGoldenDayFullHuman = `exit 0
--- stdout
Day 2026-12-10
Engine: closed out, mode green, capacity 4
Entries: raw_2026_12_10_22_00
--- stderr
`

	// engGoldenDayFullJSON: `day 2026-12-10 --json`.
	engGoldenDayFullJSON = `exit 0
--- stdout
{
  "Date": "2026-12-10",
  "EngineDay": {
    "day_id": "day_2026_12_10",
    "logical_date": "2026-12-10",
    "recorded_at": "2026-12-10T22:00:00Z",
    "mode": "green",
    "mode_declared_at": "",
    "links": {
      "lights-out": "done",
      "read": "done",
      "stretch": "done"
    },
    "floor_day": false,
    "completed": true,
    "missed": false,
    "partial": false,
    "capacity": 4,
    "limiter_tag": "",
    "raw_entry_id": "raw_2026_12_10_22_00",
    "backfilled": false,
    "storm": false,
    "profile": "default",
    "corrections": []
  },
  "Obs": {
    "Date": "2026-12-10",
    "Events": [],
    "RangeEvents": null
  },
  "RawEntryIDs": [
    "raw_2026_12_10_22_00"
  ],
  "Media": null
}
--- stderr
`

	// engGoldenDayFloorHuman: `day 2026-12-11`, the floor day with its amended journal.
	engGoldenDayFloorHuman = `exit 0
--- stdout
Day 2026-12-11
Engine: closed out, mode green, capacity 3
Entries: raw_2026_12_15_09_00, raw_2026_12_11_22_00
--- stderr
`

	// engGoldenDayFloorJSON: `day 2026-12-11 --json`.
	engGoldenDayFloorJSON = `exit 0
--- stdout
{
  "Date": "2026-12-11",
  "EngineDay": {
    "day_id": "day_2026_12_11",
    "logical_date": "2026-12-11",
    "recorded_at": "2026-12-11T22:00:00Z",
    "mode": "green",
    "mode_declared_at": "",
    "links": {
      "lights-out": "skipped",
      "read": "done",
      "stretch": "floor"
    },
    "floor_day": true,
    "completed": true,
    "missed": false,
    "partial": false,
    "capacity": 3,
    "limiter_tag": "sore",
    "raw_entry_id": "raw_2026_12_15_09_00",
    "backfilled": false,
    "storm": false,
    "profile": "default",
    "corrections": [
      {
        "at": "2026-12-15T09:00:00Z",
        "fields": {
          "raw_entry_id": "raw_2026_12_15_09_00"
        },
        "reason": "journal amended via closeout amend",
        "source": "user"
      }
    ]
  },
  "Obs": {
    "Date": "2026-12-11",
    "Events": [],
    "RangeEvents": null
  },
  "RawEntryIDs": [
    "raw_2026_12_15_09_00",
    "raw_2026_12_11_22_00"
  ],
  "Media": null
}
--- stderr
`

	// engGoldenDaySkipHuman: `day 2026-12-14`, the skip day.
	engGoldenDaySkipHuman = `exit 0
--- stdout
Day 2026-12-14
Engine: missed, mode green
--- stderr
`

	// engGoldenDaySkipJSON: `day 2026-12-14 --json`.
	engGoldenDaySkipJSON = `exit 0
--- stdout
{
  "Date": "2026-12-14",
  "EngineDay": {
    "day_id": "day_2026_12_14",
    "logical_date": "2026-12-14",
    "recorded_at": "2026-12-14T22:00:00Z",
    "mode": "green",
    "mode_declared_at": "",
    "links": {},
    "floor_day": false,
    "completed": false,
    "missed": true,
    "partial": false,
    "capacity": 0,
    "limiter_tag": "",
    "raw_entry_id": "",
    "backfilled": false,
    "storm": false,
    "profile": "default",
    "corrections": []
  },
  "Obs": {
    "Date": "2026-12-14",
    "Events": [],
    "RangeEvents": null
  },
  "RawEntryIDs": [],
  "Media": null
}
--- stderr
`
)
