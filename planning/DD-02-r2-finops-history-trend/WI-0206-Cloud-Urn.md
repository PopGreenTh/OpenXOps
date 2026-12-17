# WI-0206 — Cloud URN

## Outcome

History starts on the estate URN of [D-072](../DECISIONS.md#d-072), which replaces
[D-071](../DECISIONS.md#d-071)'s grammar. `lz-tree` and `map` write `lzc`, `org`, `wkl` and `svc`
before any command takes `--save`. **Rewritten 2026-12-17 (D-072); dispatch waits on
[Q-011](../DECISIONS.md#q-011).**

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
| `lzc` | the CSP, `aws`; the landing-zone code stays the node's `lz` field |
| `org` | the last OU segment, slugged (D-053); the root is `root`; the full path stays the node's `ou_path` field |
| `wkl` | the account label: the account's taxonomy `code` lowercased, else its slugged name, else the account id |
| `svc` | the service `code` whose `name` is the cost row's `service`; the slug of that name when it matches the id rule and no entry does |

`lz_urn` is `urn:tnt:<tenant>:lzc:<csp>`. `ou_urn` appends `:org:<last OU>`.
`account_urn` appends `:wkl:<label>`. `service_urn` appends `:svc:<service code>`.
Two accounts with one label under one OU are `urn-id-invalid`, naming both account ids.

A segment that breaks the id rule stops the command with `urn-id-invalid`, naming the level and
the value. Two nodes with one URN still stop the command (D-059).

`geo`, `cat`, `grs` and `usg` are not written here.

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
- The id check, the four URN fields, and `urn-id-invalid`.
- `wkl` from a taxonomy code, from a name, and from the account id alone; two accounts with
  one label under one OU.
- An OU path with more than one segment (last segment in the URN, path in `ou_path`), and
  the root.
- A service whose billing slug is longer than 30, resolved through `services`.
- `lz-tree` and `report tree` without a `dom` node.

**Out of scope.** `geo`, `cat`, `grs`, `usg`. `--save`. Changing a Project Component URN.

**Done when.**
- The production sketch's account URN is
  `urn:tnt:cloudinfra:lzc:aws:org:production:wkl:productionapp1` for account `ProductionApp1`
  (`111222333444`) under `/Workload/Production`, matching Cloudtinuum's.
- On the mock pipeline, every cloud URN matches the id rule, `service_urn` ends in `:svc:ec2`
  for `Amazon Elastic Compute Cloud - Compute`, and no URN segment is longer than 30
  (shown in the PR).
- `go run -tags=no_duckdb_arrow ./scripts/check` all PASS, with `docs PASS`.

**Verify.** `go run -tags=no_duckdb_arrow ./scripts/check`
