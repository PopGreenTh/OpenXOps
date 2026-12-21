# WI-0203 — `finops analyze trend`

## Outcome

How each node of a hierarchy moved this month against its own recent past, compared on **average
daily cost** so months of different lengths compare fairly (D-035).

## Contracts

### `finops analyze trend --tenant ID --hierarchy cost|project [--as-of DATE] [--from-cost FILE] [--save]`

Reads `cost` records after `map` or `share`, from the pipe or `--from-cost`. It needs their URN
fields (WI-0109): a `cost` record without the ones its hierarchy uses stops the command, naming
the file and line. Writes `trend` records, then findings, then the input records (pass-through).

### Hierarchies and nodes (D-010, D-041, D-067)

| `--hierarchy` | Levels, top to bottom | Level fields | Node URN |
|---|---|---|---|
| `cost` | `ou` › `account` › `region` › `service` | `ou_urn`, `account_id`, `region`, `service` | `ou_urn`; `account_urn`; `<account node>:geo:<slug of region>`; `<parent node>:csc:<short category>/<service>` ([D-075](../DECISIONS.md#d-075)) |
| `project` | `project` › `app` › `environment` › `feature` | `project`, `app`, `environment`, `feature_tag` | `project_urn`; `app_urn`; `environment_urn`; `<environment node>:ftr:<slug of feature_tag>` |

- `region` and `feature` are levels only when at least one input `cost` record has a non-empty
  `region` / `feature_tag` (that is, FOCUS input); otherwise they are skipped.
- A **node** is one combination of the fields from the top level down to its level. Its `node`
  field is its URN ([D-067](../DECISIONS.md#d-067)): `urn:tnt:testtnt:prj:shop:app:chk`. A `cost`
  record counts towards one node at every level.
- Without a region level, a service node's URN is the `cost` record's `service_urn`
  (`<account_urn>:csc:<short category>/<service code>`). With one, the region sits between them, as in the cloud
  tree ([D-075](../DECISIONS.md#d-075)). From WO-0206-A the account URN is the
  estate `wkl` URN. A `csc` id that breaks the id rule is not used.
- Nodes are kept apart by `metric` and `currency`, never summed across them.

### Trend records

One `trend` record per node, level, metric, currency and **period in which the node has cost**:

| Field | Value |
|---|---|
| `hierarchy`, `level`, `node` | as above |
| the level fields | the node's values down to its level; lower ones `""` |
| `period`, `metric`, `currency` | |
| `amount` | the node's cost in the period |
| `days` | the days counted: the month's length for a closed month; for the open month (the month of `--as-of`), the days before `--as-of` (`--as-of` 2026-10-11 → 10). An open month with 0 days gets no record |
| `open` | true for the open month |
| `daily_avg` | `amount` ÷ `days` |
| `baseline_periods` | how many of the node's previous periods form the baseline: the up to **3** most recent earlier periods **in which it has cost** (0 to 3) |
| `baseline_daily_avg` | the mean of those periods' `daily_avg`; `null` when `baseline_periods` is 0 |
| `factor` | `daily_avg` ÷ `baseline_daily_avg`; `null` when there is no baseline or it is 0 |

- `--as-of` (`YYYY-MM-DD`) defaults to today (UTC), read from a clock tests can set.
- Months later than `--as-of`'s month are an error naming the record.
- Sorted by `hierarchy`, `metric`, `currency`, level (top first), `node`, `period`.
- **Finding** `trend-no-baseline` (info, subject the node URN) for each node whose latest
  period has no baseline (D-035); its trend records still appear, with `factor` `null`.

### Reference cases

`finops/analyze/testdata/cases/trend/*.yaml`, written by Claude, refreshed for D-067: `args`
(`hierarchy`, `as_of`), input `records` (run with `--tenant testtnt`; records may leave out
`tenant`), and `expect.trends`: the trend records to find, matched on `level`, `node`,
`metric`, `currency` and `period` and compared on the fields listed (numbers within `1e-6`, `null`
as written); trend records not listed are not checked. `expect.findings` (`code`, `subject`) is
the full set of findings. The test reads every case in place.

## WO-0203-A — Trend

**Assignee:** open
**Depends on:** WO-0201-A (for `--save`), WO-0105-A (share output as input)
**Packages:** `finops/analyze/` (the package then has at most 5 non-test files), `record/schema/`
(the `trend` schema),
`finops/analyze/testdata/` (new fixtures only, not `cases/`), `Taskfile.yml`,
`.vscode/launch.json`, `README.md`

**Goal.** `trend` as specified.

**In scope.**
- The command, both hierarchies, `--as-of`, `--save` (with `record/history`).
- Debug logging (`record.LogStart`); deterministic output; pass-through.
- Tests: every trend reference case; months later than `--as-of` are an error; two currencies stay
  apart.
- Task and launch entry on a fixture of `share` output.
- README: trend, with an example of why a short month doesn't read as a drop.

**Out of scope.** Daily trend (D-035). Grading (WI-0204).

**Done when.**
- Every `cases/trend/` case passes, unchanged.
- `finops analyze trend --tenant testtnt --hierarchy project` on the fixture prints trend
  records whose `daily_avg` for a 28-day February and a 31-day March of equal daily spend are equal (shown in the
  PR).

**Verify.** `go run -tags=no_duckdb_arrow ./scripts/check`
