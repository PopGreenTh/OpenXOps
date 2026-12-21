# Commands

Every command is `<binary> <stage> <thing>`. Stages: **Sense › Enrich › Analyze › Enforce › Report**.
All commands accept `--log-level` on stderr; records go to stdout (except `report table` without
`--out`).

**Tenant (D-045).** Every command except `version` takes a required `--tenant ID`, a code of 3 to
50 characters from letters, digits and `. + = @ _ -` (`^[A-Za-z0-9.+=@_-]{3,50}$`, for example
`testtnt`, `Acme_Retail` or `acme-retail`; D-056). A missing or malformed id stops the command
before it reads anything. Records hold the tenant as written; URNs hold it in lowercase.

- Every record a command writes has `tenant` set to `--tenant`. Records passed through are
  unchanged.
- Every record a command reads that has a `tenant` field must equal `--tenant`, whatever its
  kind; otherwise the command stops with an error naming the file (or `stdin`), the line and both
  tenants.
- `validate`, `map`, `share` and `aws-cost --taxonomy` stop when the taxonomy's `tenant` differs
  from `--tenant` ([taxonomy.md](taxonomy.md)).
- Every command that takes `--taxonomy` reads it through one loader in the nested layout. A key it
  does not know, or a file in the earlier flat layout, stops the command with an error naming the
  file and the key.
- The Cost Explorer cache stays keyed by management account, not by tenant.

## Chaining and Pipelines (D-004)

OpenXOps commands are designed to chain via standard pipes (`|`) or via intermediate JSON Lines files:
- **Sense** commands emit raw records (`ou`, `account`, `project_tag_cost`, `cost`; `focus-cost` turns FOCUS files into the same `cost` records, and `aws-focus` downloads those files from S3 and emits `focus_file` records).
- **Enrich** commands read records from stdin (or `--from-<kind>`) and stream enriched records to stdout.
- **Analyze** and **Enforce** evaluate changes or rule violations.
- **Report** commands format records into terminal tables, CSV directories, Excel workbooks, or nested YAML trees.

### Common Pipelines

**1. Cloud Hierarchy & Scaffolding Pipeline:**
```bash
xops sense aws-accounts --tenant <tenant> | \
  xops enrich lz-tree --tenant <tenant> --taxonomy taxonomy.yaml | \
  xops report tree --tenant <tenant> --out tree.yaml
```

**2. FinOps Cost Pipeline:**
```bash
# Sense accounts once
xops sense aws-accounts --tenant <tenant> > accounts.jsonl

# Fetch cost, map ownership, share costs, and report to Excel
finops sense aws-cost --tenant <tenant> --taxonomy taxonomy.yaml > cost.jsonl
finops enrich map --tenant <tenant> --taxonomy taxonomy.yaml \
  --from-accounts accounts.jsonl --from-cost cost.jsonl > map.jsonl
finops enrich share --tenant <tenant> --taxonomy taxonomy.yaml --from-cost map.jsonl > shared.jsonl
xops report excel --tenant <tenant> --from-cost shared.jsonl --out finops.xlsx
```

## `xops version`

Print version, commit and build date.

**Example:** `go run ./xops version`

## `finops version`

Same for the FinOps binary.

**Example:** `go run ./finops version`

## `xops sense aws-accounts`

List an AWS Organization as `ou` and `account` records (OUs first, then accounts, each sorted by
`id`).

**Flags:** `--tenant ID` (required), `--mock`, `--profile`, `--region` (default `us-east-1`), `--taxonomy` with an optional `--lz`. With `--taxonomy`, the records carry the taxonomy's one LZ as `lz` (D-052); a `--lz` that names another code stops the command with both codes in the error, and `--lz` without `--taxonomy` is an error.

**Reads:** nothing (live AWS or mock).

**Writes:** `ou`, `account`; may emit `finding` (`ou-path-ambiguous`).

**Example:** `go run ./xops sense aws-accounts --tenant testtnt --mock > accounts.jsonl`

## `xops sense focus-cost`

Turn FOCUS cost files (D-014) into the `project_tag_cost` and `cost` records `aws-cost` writes, with
the region and a Feature tag added. FOCUS is opt-in: `aws-cost` stays the default source of cost.
The command reads the files with DuckDB, so it needs a C compiler to build ([develop.md](../develop.md)).

**Flags:** `--tenant ID` (required), `--file PATH` (repeatable) or `--from-focus FILE` for
`focus_file` records (from a pipe, or a file), `--metric` (`UnblendedCost` reads `BilledCost`,
the default; `AmortizedCost` reads `EffectiveCost`; any other metric is an error), `--app-tag`
(`App`), `--project-tag` (`Project`) and `--feature-tag` (`Feature`), the keys read from the `Tags`
column. `--file` is an input of its own: stdin is read only when neither `--file` nor
`--from-focus` is given.

**Reads:** FOCUS 1.0 files ending `.parquet` or `.csv`, any other extension is an error naming the
file. The columns used are `BillingAccountId`, `SubAccountId`, `ProviderName`, `ChargePeriodStart`,
`ServiceName`, `RegionId`, `BillingCurrency`, `BilledCost`, `EffectiveCost` and `Tags` (a JSON
object); a file without one is an error naming the file and the column. Rows are grouped by the
month of `ChargePeriodStart` (monthly only), and the cost is summed exactly.

**Writes:** `project_tag_cost` (one per account, Project tag value and period), then `cost` (one per
account, service, region, App tag value, Feature tag value and period), in `aws-cost`'s order.
`management_account` is `BillingAccountId`, `csp` is `ProviderName` in lower case, tag values are
trimmed and a missing tag is `""`. Every record has `source: focus`; `cost` also has `region` and
`feature_tag`. The month of today is `estimated`. The `service_urn` and the other URN fields are
`map`'s to add, and the region is not in the URN. Every input `focus_file` record passes through
after the output, and one of another tenant stops the command.

**Example:** `go run -tags=no_duckdb_arrow ./xops sense focus-cost --tenant testtnt --file xops/sense/testdata/focus/2026-09.csv`

The mock export is one file per month for 25 months (`xops/sense/testdata/focus/`). For every month
its totals equal the ones `aws-cost --mock` gives.

## `finops sense aws-focus`

Download an AWS FOCUS export (D-014) from S3 into the cache and write one `focus_file` record per
file, so `xops sense focus-cost` can read the files. It reads S3 only and changes nothing in AWS. How
to create the export is in [aws-setup.md](aws-setup.md).

**Flags:** `--tenant ID` (required), `--taxonomy FILE` (required; its `tenant` must be `--tenant`) with an
optional `--lz` that must name its one LZ, `--from` / `--to` (`YYYY-MM`, inclusive; default the 24 complete
months before this one and this one), `--refresh`, `--profile`, `--region` (the bucket's region, default
`us-east-1`) and `--mock`.

**Reads:** the LZ's `focus` entry in the taxonomy (`bucket` and `prefix`, see [taxonomy.md](taxonomy.md)).
The month `YYYY-MM` is the folder `<prefix>/BILLING_PERIOD=YYYY-MM/`. Only `.parquet` and `.csv` files are
downloaded; other files are skipped with a warning, and a month that has files but none of those two kinds
(for example only `.csv.gz`) is an error naming them. Create the export as Parquet.

**Cache:** `data/cache/aws/focus/<management account>/<YYYY-MM>/<file name>`.
- A closed month (before the current one) is downloaded once and not again.
- The open month is downloaded on every run into a new `<YYYY-MM>@<UTC time>/` folder, and the newest is
  used. Older ones are kept.
- `--refresh` downloads every month in range again into new `@` folders. A closed month's plain folder is
  never overwritten, and the newest folder is used from then on.
- A month the export has no files for is skipped, and listed again on the next run.
- A failed download leaves no partial month in the cache.

**Writes:** one `focus_file` record per file in the cache used for each month in range, sorted by period
and then path. stderr shows the number of files downloaded in this run and their size, whatever
`--log-level` is.

**Example:** `go run -tags=no_duckdb_arrow ./finops sense aws-focus --tenant testtnt --mock --taxonomy finops/enrich/testdata/demo-taxonomy.yaml | go run -tags=no_duckdb_arrow ./xops sense focus-cost --tenant testtnt > focus-cost.jsonl`

`--mock` copies the 25 mock files (the same ones as `xops/sense/testdata/focus/`) into
`data/mock/cache/aws/focus/` and makes no AWS call; the taxonomy needs no `focus` entry for it.

## `finops sense aws-cost`

Two-level Cost Explorer read: `project_tag_cost` then `cost` records.

**Flags:** `--tenant ID` (required), `--mock`, `--profile`, `--region`, `--granularity monthly|daily`, `--metric`,
`--from` / `--to`, `--app-tag`, `--project-tag`, `--taxonomy` (its `tenant` must be `--tenant`)
with an optional `--lz` that defaults to its one LZ, `--refresh`.

**Reads:** nothing (live AWS or mock).

**Writes:** `project_tag_cost`, `cost`; may emit `finding` (`cost-history-short`).

**Example:** `go run ./finops sense aws-cost --tenant testtnt --mock > cost.jsonl`

## `finops enrich validate`

Check a taxonomy YAML file and print `finding` records.

**Flags:** `--tenant ID` (required), `--taxonomy FILE` (required).

**Reads:** taxonomy file.

**Writes:** `finding` (taxonomy codes); exits 1 on severity `error`.

**Example:** `go run ./finops enrich validate --tenant testtnt --taxonomy finops/enrich/testdata/demo-taxonomy.yaml`

## `finops enrich map`

Apply taxonomy to accounts and optional cost; pass through inventory; write `allocation` rows.

**Flags:** `--tenant ID` (required), `--taxonomy FILE` (required), `--from-accounts`, `--from-cost`, `--from-finding`, …

**Reads:** `ou`, `account`, optional `cost`, optional upstream `finding`.

**Writes:** pass-through inventory, `allocation`, enriched optional `cost`, mapping `finding`
records. `allocation` and `cost` carry the node ids and the `*_urn` fields ([taxonomy.md](taxonomy.md#urns-d-046),
[records.md](records.md)); a shared account's `cost` leaves the App-level URNs `""` for `share`.

**Example:**

```bash
go run ./finops enrich map --tenant testtnt --taxonomy finops/enrich/testdata/demo-taxonomy.yaml \
  --from-accounts finops/enrich/testdata/demo-accounts.jsonl \
  --from-cost finops/enrich/testdata/demo-cost.jsonl
```

## `finops enrich share`

Split shared-account `cost` by App tag using `allocation` rows from `map`.

**Flags:** `--tenant ID` (required), `--taxonomy FILE` (required), `--from-cost`, `--from-allocation`, …

**Reads:** `cost`, `allocation`, pass-through kinds from `map`.

**Writes:** updated `cost` rows with `app` / `project` / `environment` and every `*_urn` field
filled from the App each row lands on; share `finding` records.

**Example:**

```bash
go run ./finops enrich share --tenant testtnt --taxonomy finops/enrich/testdata/demo-taxonomy.yaml \
  --from-cost map.jsonl
```

## `finops analyze changes`

Compare a previous map output to the current one; emit `change` records, then pass through input.

**Flags:** `--tenant ID` (required), `--before FILE` (required), `--from-map FILE` or stdin.

**Reads:** prior and current map (or share) output.

**Writes:** `change`, then pass-through records from current input.

**Example:** `go run ./finops analyze changes --tenant testtnt --before before.jsonl --from-map now.jsonl`

## `xops enrich lz-tree`

Turn `ou` and `account` records into one flat `node` record per node of the tenant's cloud
hierarchy: the landing zone, every OU and every account (D-054). While `xops sense aws-accounts`
outputs flat cloud provider inventory records, `lz-tree` resolves them into a structured,
URN-addressable tree linked by `parent_urn`, attaching any node `alias` from the taxonomy (an OU entry's by its `ref_id`, else its `path`; an
account entry's by its `ref_id`).
The LZ is the taxonomy's one LZ (D-052). URNs are built as `finops enrich map` builds `lz_urn`, `ou_urn`
and `account_urn`, so the two agree. From WO-0206-A (D-071) the tree is `dom` › `lzc` › `org` ›
`wkl`: the OU segment is the path, and the account segment is the slugged name plus the account id.
Until that Work Order merges, the command writes `lzc`, `org` and `acc` as Release 1 did.

**Flags:** `--tenant ID` (required), `--taxonomy FILE` (required; its `tenant` must be `--tenant`
and it must have exactly one LZ), `--from-accounts FILE` or stdin.

**Reads:** `ou` and `account` records. Every one's `management_account` must be the LZ's, or the
command stops with the file (or `stdin`), the line and both accounts.

**Writes:** the `node` records: the LZ node, then the OU nodes sorted by `urn`, then the account
nodes sorted by `urn`, then any `ref-name-mismatch` findings. Input records are not passed through.
The same input gives the same output. A node's `name` is the tenant's, and `ref_name` the cloud's
([taxonomy.md](taxonomy.md#cloud-names-d-070)).
Every node has a non-empty `code`, `urn` and `name` ([records.md](records.md#node)). From
WO-0206-A the account `code` is its `wkl` id, the OU URN uses the path, and `ref_id` stays the
cloud id (D-071).

- A node whose cloud URN breaks `^[a-z0-9.:+=@_/-]{11,353}$`, or a segment that breaks
  `^[a-z0-9.+=@_/-]{3,30}$`, or that has an empty
  `code` or `name`, stops the command, naming the node. Nothing is written.
- Two OUs, or two accounts, with one URN stop the command with both OU paths or both account ids
  (two unlisted OUs named `Prod` under different parents; two accounts of one name in one OU).
  List one of them under `ou_paths` or `accounts` with a `code` of its own. `finops enrich map`
  stops the same way.
- A cloud segment that breaks the id rule stops the command with `urn-id-invalid` (D-071). An
  OU named `IT` slugs to `it`, which is two characters, so it does not become a URN segment.

**Example:**

```bash
go run ./xops sense aws-accounts --tenant testtnt --mock > accounts.jsonl
go run ./xops enrich lz-tree --tenant testtnt --taxonomy xops/enrich/testdata/demo-taxonomy.yaml \
  --from-accounts accounts.jsonl > tree.jsonl
```

## `xops report tree`

Write the `node` records as a nested YAML document. Each node shows `type`, `code`, `name`, `ref_name`,
`urn` and `ref_id`, then `alias` when it has one (D-056, D-057, D-070).

**Formats:**
- `--format tree` (default): Human-readable tree view with the LZ at the top and every node's `children`
  under it (OUs before accounts, each group in `code` order). A node without children has no `children` key.
  An account also shows its `status`, `joined_at` and `joined_method` (D-055); a field that is `""`
  is left out, and the LZ and OUs never show the join fields.
- `--format taxonomy`: Scaffolds a hierarchical landing zone connection tree (`lz_conns`) in the
  nested taxonomy layout ([taxonomy.md](taxonomy.md)), under a `tenant` mapping whose name is its
  code. Only leaf OUs containing accounts are emitted under `ou_paths`. Each node emits `code`,
  `urn` (constructed from codes), `name`, `ref_id` (cloud resource ID, e.g. AWS account ID or OU ID),
  `path` (OUs), and `alias` (when set).

**Flags:** `--tenant ID` (required), `--from-node FILE` or stdin, `--format tree|taxonomy` (default `tree`), `--out FILE` (the YAML goes to
stdout when it is not given). An existing `--out` file is replaced: a tree is a snapshot, not a log.

**Reads:** `node` records.

**Writes:** one YAML document. The command fails, writing nothing, when there isn't exactly one
`lzc` node, when two nodes have the same `urn`, or when a node's `parent_urn` names no node; the
error names the file (or `stdin`), the line and the URN.

**Examples:**

```bash
# View human-readable hierarchy
go run ./xops report tree --tenant testtnt --from-node tree.jsonl --out tree.yaml

# Scaffold taxonomy lz_conns block directly from discovered accounts
go run ./xops report tree --tenant testtnt --from-node tree.jsonl --format taxonomy --out lz-conns.yaml
```

## `xops report table`

Print aligned tables per record kind (stdout or append with `--out`).

**Flags:** `--tenant ID` (required), `--from-cost`, `--from-change`, `--from-allocation`, `--from-finding`,
`--from-accounts`, `--kinds`, `--out`.

**Reads:** declared record kinds from files or stdin (pipe rule applies).

**Writes:** text tables.

**Example:** `go run ./xops report table --tenant testtnt --from-cost xops/report/testdata/mixed.jsonl`

## `xops report csv`

Write one CSV per kind under a directory.

**Flags:** `--tenant ID` (required), `--out DIR` (required), `--from-*`, `--kinds`.

**Reads:** same as `report table`.

**Writes:** `DIR/<kind>.csv`.

**Example:** `go run ./xops report csv --tenant testtnt --out /tmp/report --from-cost xops/report/testdata/mixed.jsonl`

## `xops report excel`

Write one sheet per kind to an `.xlsx` file.

**Flags:** `--tenant ID` (required), `--out FILE.xlsx` (required), `--from-*`, `--kinds`.

**Reads:** same as `report table`.

**Writes:** Excel workbook.

**Example:** `go run ./xops report excel --tenant testtnt --out finops.xlsx --from-cost shared.jsonl`
