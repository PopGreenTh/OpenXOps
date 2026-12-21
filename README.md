# OpenXOps

Standalone multi-tenant command-line tools for cloud operations. Commands chain with `|`. Every
command runs for one tenant, named with `--tenant`, and every record says which tenant it belongs
to.

**Licence:** FSL-1.1-Apache-2.0 — free for your own use; contact the licensor for commercial use.

Two binaries:

- **`xops`** — shared commands (`xops sense aws-accounts`, which lists OUs and accounts with
  each account's join time, and `xops report excel`)
- **`finops`** — cost (first); `secops` and `cloudops` later

Stages: **Sense › Enrich › Analyze › Enforce › Report**. Records are flat JSON Lines; only Report
writes other formats.

## Quick start (`--mock`)

Needs [Go 1.22+](https://go.dev/dl/) and, for the FOCUS reader, a C compiler (`build-essential` on
Debian and Ubuntu; see [docs/develop.md](docs/develop.md)). From the repo root:

```bash
go run -tags=no_duckdb_arrow ./scripts/check
go run ./xops sense aws-accounts --tenant testtnt --mock > accounts.jsonl
go run ./finops sense aws-cost --tenant testtnt --mock > cost.jsonl
go run ./finops enrich map --tenant testtnt --taxonomy finops/enrich/testdata/demo-taxonomy.yaml \
  --from-accounts accounts.jsonl --from-cost cost.jsonl > map.jsonl
go run ./finops enrich share --tenant testtnt --taxonomy finops/enrich/testdata/demo-taxonomy.yaml \
  --from-cost map.jsonl > shared.jsonl
go run ./xops report excel --tenant testtnt --from-cost shared.jsonl --out finops.xlsx
```

Optionally, see the cloud hierarchy as URNs: `xops enrich lz-tree` turns `accounts.jsonl` into
`node` records and `xops report tree` writes them as nested YAML:

```bash
go run ./xops enrich lz-tree --tenant testtnt --taxonomy xops/enrich/testdata/demo-taxonomy.yaml \
  --from-accounts accounts.jsonl > tree.jsonl
go run ./xops report tree --tenant testtnt --from-node tree.jsonl --out tree.yaml
```

Cost with region and a Feature tag can come from a FOCUS export instead of Cost Explorer.
`xops sense focus-cost` turns FOCUS `.csv` or `.parquet` files into the same `cost` records, so
`map` and `share` work on them unchanged (the mock export has 25 months):

```bash
go run -tags=no_duckdb_arrow ./xops sense focus-cost --tenant testtnt \
  --file xops/sense/testdata/focus/2026-09.csv > focus-cost.jsonl
go run ./finops enrich map --tenant testtnt --taxonomy finops/enrich/testdata/demo-taxonomy.yaml \
  --from-accounts accounts.jsonl --from-cost focus-cost.jsonl > focus-map.jsonl
```

A real export is in S3. You create it once, in AWS Billing and Cost Management, under Data Exports:
a standard export of the FOCUS 1.0 table as Parquet files, to a bucket you own. AWS writes it as
`<prefix>/<export name>/data/BILLING_PERIOD=YYYY-MM/<files>`. Put the bucket and the `data/` folder
in the LZ's taxonomy entry, `focus: { bucket: ..., prefix: ... }`. Grant the role `s3:ListBucket` on
the bucket and `s3:GetObject` on the prefix (the policy is in [docs/user/aws-setup.md](docs/user/aws-setup.md)).

`finops sense aws-focus` then downloads the months in range into `data/cache/aws/focus/` (a closed
month once, the open month on every run) and writes one `focus_file` record per file, which
`focus-cost` reads from the pipe. With `--mock` it copies the mock export instead and calls no AWS:

```bash
go run -tags=no_duckdb_arrow ./finops sense aws-focus --tenant testtnt --mock \
  --taxonomy finops/enrich/testdata/demo-taxonomy.yaml |
  go run -tags=no_duckdb_arrow ./xops sense focus-cost --tenant testtnt > focus-cost.jsonl
```

## Documentation

| Audience | Start here |
|---|---|
| Users | [docs/user/getting-started.md](docs/user/getting-started.md) — full walkthrough, AWS setup, taxonomy, commands, records, findings |
| Developers | [docs/develop.md](docs/develop.md) — build, debug, add commands (Linux-first) |

Run `go run -tags=no_duckdb_arrow ./scripts/check` (or `task check`) before opening a pull request.
