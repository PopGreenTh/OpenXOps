# WI-0206 — Cloud URN

## Outcome

History starts on the estate URN of [D-072](../DECISIONS.md#d-072), which replaces
[D-071](../DECISIONS.md#d-071)'s grammar. `lz-tree` and `map` write `lzc`, `org` and `wkl`
before any command takes `--save`. **Rewritten 2026-12-17 (D-072, D-073). The service level is
`csc` ([D-075](../DECISIONS.md#d-075)) and is written by WO-0301-A, not here.**

## Contracts

### Taxonomy

The nested taxonomy gains one `domain` and a `services` list:

```yaml
domain:
  code: cloudinfra
  name: CloudInfra
services:
  - code: ec2
    name: Amazon Elastic Compute Cloud - Compute
```

- `domain.code` and each service `code` match `^[a-z0-9.+=@_/-]{3,30}$`. `validate` reports a
  break as `taxonomy-invalid-id`. A missing `domain`, or a second one, is `taxonomy-lz-count`'s
  sibling `taxonomy-domain-count` (error). The domain is a node field, not a URN segment
  (D-072).
- A service `name` is the billing name. Two entries with one `name` or one `code` are
  `taxonomy-duplicate-code`.

### Cloud URN

`record/urn` checks a cloud segment with `^[a-z0-9.+=@_/-]{3,30}$` and a cloud URN with
`^[a-z0-9.:+=@_/-]{11,353}$`.

| Level | Id |
|---|---|
| `lzc` | `<csp>-<lz code>` (`aws-nsap`), or the bare CSP (`aws`) when the landing zone has no code ([D-073](../DECISIONS.md#d-073)) |
| `org` | the last OU segment, slugged (D-053); the root is `root`; the full path stays the node's `ou_path` field |
| `wkl` | the account label: the account's taxonomy `code` lowercased, else its slugged name, else the account id |
| `csc` | `<short category>/<service>` ([D-075](../DECISIONS.md#d-075)). The short category is the category `code`. Written by WO-0301-A, not by this Work Item. The whole id matches the id rule; a longer id is `urn-id-invalid`. |

`lz_urn` is `urn:tnt:<tenant>:lzc:<lzc>`. `ou_urn` appends `:org:<last OU>`.
`account_urn` appends `:wkl:<label>`. This Work Item does not write `service_urn`.
Two accounts with one label under one OU are `urn-id-invalid`, naming both account ids.

A segment that breaks the id rule stops the command with `urn-id-invalid`, naming the level and
the value. Two nodes with one URN still stop the command (D-059).

`geo`, `csc`, `grs` and `usg` are not written here.

### `node`

`lz-tree` writes the LZ, OU and account nodes with these types and URNs, and no `dom` node.
An account node's `code` is its `wkl` id. Its `ref_id` stays the account id. An OU node's `code`
stays its taxonomy code; its URN uses the last segment and `ou_path` holds the path.

## WO-0206-A — Cloud URN

**Assignee:** open
**Depends on:** Release 1
**Packages:**
- `record/urn/` and `record/taxonomy/`
- `record/schema/` (the `lz` and `ou_path` fields)
- `xops/enrich/` (`lz-tree`) and `finops/enrich/` (`map`)
- the demo taxonomy, `templates/taxonomy.yaml`, and `docs/user/` (`taxonomy.md`, `records.md`)

**Reference cases.** The planner puts the expected cloud URNs on a branch before dispatch. Merge
that branch. Don't edit `testdata/cases/`.

**Goal.** *Taxonomy*, *Cloud URN* and *`node`* above.

**In scope.**
- `domain`, `services`, and the two validate findings.
- The id check, the three URN fields (`lz_urn`, `ou_urn`, `account_urn`), and `urn-id-invalid`.
- `wkl` from a taxonomy code, from a name, and from the account id alone; two accounts with
  one label under one OU.
- An OU path with more than one segment (last segment in the URN, path in `ou_path`), and
  the root.
- `lz-tree` and `report tree` without a `dom` node.

**Out of scope.** `geo`, `csc`, `grs`, `usg`. `--save`. Changing a Project Component URN.

**Done when.**
- The production sketch's account URN is
  `urn:tnt:cloudinfra:lzc:aws-nsap:org:production:wkl:productionapp1` for account
  `ProductionApp1` (`111222333444`) under `/Workload/Production` in landing zone `nsap`, and the
  prefix up to `:wkl:productionapp1` of `record/urn/testdata/cases/estate-urn-01.yaml` matches.
- On the mock pipeline, every cloud URN matches the id rule, the cost URN stops at `wkl`, and
  no URN segment is longer than 30 (shown in the PR).
- `go run -tags=no_duckdb_arrow ./scripts/check` all PASS, with `docs PASS`.

**Verify.** `go run -tags=no_duckdb_arrow ./scripts/check`

## WO-0206-B — One Business tree

**Assignee:** open
**Depends on:** WO-0206-A
**Packages:**
- `record/taxonomy/` and `record/urn/`
- `record/schema/` (the `team_urn` field, `zone_split`)
- `finops/enrich/` (`validate`, `map`, `share`) and `xops/enrich/` (`lz-tree`)
- `xops/report/` (`tree`), the demo taxonomies, fixtures and golden files whose URNs change
- `templates/taxonomy.yaml`, `templates/geo-regions.yaml` (new), `docs/user/` (`taxonomy.md`,
  `records.md`, `findings.md`)

**Reference cases.** The planner puts the expected Business tree URNs on a branch before
dispatch. Merge that branch. Don't edit `testdata/cases/`.

**Goal.** The taxonomy is one chain, BusinessUnit › Project › CostCenter › App › OwnerTeam ›
Environment, named by one Business tree URN ([D-072](../DECISIONS.md#d-072),
[D-073](../DECISIONS.md#d-073)).

**In scope.**
- The nested taxonomy reads the single chain. `owner_teams` under cost centers, `ref_urn_cct`
  and `ref_urn_ont` are gone; a file that still has them is `taxonomy-invalid` (error), naming
  the key.
- OwnerTeam: `code`, `name`, optional `contact_email`. One `code` under several Apps is one
  team; a differing `name` or `contact_email` is `taxonomy-team-mismatch` (error).
- Codes 3–30 characters (`taxonomy-invalid-id`).
- `urn:tnt:<t>:bzu:…:prj:…:cct:…:app:…:ont:…:env:…`; `env_urn` and its prefixes on `cost`.
- `zone_split` on an account; `templates/geo-regions.yaml`; `geo-unmapped` (error).

**Out of scope.** `geo`, `cat`, `grs`, `usg` in the cost URN (WO-0301-A and later). `--save`.

**Done when.**
- `templates/taxonomy.yaml`, rewritten to the single chain with tenant `testtnt`, validates, and
  its production Environment's URN is
  `urn:tnt:testtnt:bzu:eng:prj:core:cct:cc-core:app:api:ont:platform:env:prod`. The demo
  taxonomies are rewritten too and the mock pipeline still runs (shown in the PR).
- A file with `ref_urn_cct`, a team with two names, and a 31-character code each stop
  `validate` with their finding (tests).
- `go run -tags=no_duckdb_arrow ./scripts/check` all PASS, with `docs PASS`.

**Verify.** `go run -tags=no_duckdb_arrow ./scripts/check`
