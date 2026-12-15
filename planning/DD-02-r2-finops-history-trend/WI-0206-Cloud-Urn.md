# WI-0206 — Cloud URN

## Outcome

History starts on the cloud URN from [D-071](../DECISIONS.md#d-071). `lz-tree` and `map` write
`dom`, the OU path, and the workload account id before any command takes `--save`.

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
  sibling `taxonomy-domain-count` (error).
- A service `name` is the billing name. Two entries with one `name` or one `code` are
  `taxonomy-duplicate-code`.

### Cloud URN

`record/urn` checks a cloud segment with `^[a-z0-9.+=@_/-]{3,30}$` and a cloud URN with
`^[a-z0-9.:+=@_/-]{11,353}$`.

| Level | Id |
|---|---|
| `dom` | `domain.code` |
| `lzc` | the landing-zone code, lowercased |
| `org` | the OU path: each segment slugged (D-053), joined with `/`, leading `/` dropped; the root is `root` |
| `wkl` | the account name and id, as D-071: `<slug>-<account id>`, the account id kept whole, the slug shortened from the end to fit 30 |
| `svc` | the service `code` whose `name` is the cost row's `service`; the slug of that name when it matches the id rule and no entry does |

`lz_urn` is `urn:tnt:<tenant>:dom:<domain>:lzc:<lz>`. `ou_urn` appends `:org:<path>`.
`account_urn` appends `:wkl:<workload>`. `service_urn` appends `:svc:<service code>`.

A segment that breaks the id rule stops the command with `urn-id-invalid`, naming the level and
the value. Two nodes with one URN still stop the command (D-059).

`geo`, `cat`, `grs` and `usg` are not written here.

### `node`

`lz-tree` writes a `dom` node, then the LZ, OU and account nodes with these types and URNs.
An account node's `code` is its `wkl` id. Its `ref_id` stays the account id. An OU node's `code`
stays its taxonomy code, and its URN uses the path.

## WO-0206-A — Cloud URN

**Assignee:** open
**Depends on:** Release 1
**Packages:**
- `record/urn/` and `record/taxonomy/`
- `record/schema/` (the `dom` node type)
- `xops/enrich/` (`lz-tree`) and `finops/enrich/` (`map`)
- the demo taxonomy, `templates/taxonomy.yaml`, and `docs/user/` (`taxonomy.md`, `records.md`)

**Reference cases.** The planner puts the expected cloud URNs on a branch before dispatch. Merge
that branch. Don't edit `testdata/cases/`.

**Goal.** *Taxonomy*, *Cloud URN* and *`node`* above.

**In scope.**
- `domain`, `services`, and the two validate findings.
- The id check, the four URN fields, and `urn-id-invalid`.
- `wkl` for a name that fits, a name that must be shortened, and an account with no name.
- An OU path with more than one segment, and the root.
- A service whose billing slug is longer than 30, resolved through `services`.
- The `dom` node in `lz-tree` and `report tree`.

**Out of scope.** `geo`, `cat`, `grs`, `usg`. `--save`. Changing a Project Component URN.

**Done when.**
- The production sketch's account id is `wkl:production-app1-111222333444` when the name is
  `ProductionApp1` and the account id is `111222333444`.
- On the mock pipeline, every cloud URN matches the id rule, `service_urn` ends in `:svc:ec2`
  for `Amazon Elastic Compute Cloud - Compute`, and no URN segment is longer than 30
  (shown in the PR).
- `go run -tags=no_duckdb_arrow ./scripts/check` all PASS, with `docs PASS`.

**Verify.** `go run -tags=no_duckdb_arrow ./scripts/check`
