# Architecture — how OpenXOps fits together

Read this after [`AGENTS.md`](../AGENTS.md) and before any Work Item. It explains the concepts
behind the decisions and contracts in one place, so a new agent can find its way around.

**This file explains and links; it does not decide.** The source of truth is
[`DECISIONS.md`](DECISIONS.md) for rules and each Work Item's **Contracts** for interfaces and
record fields. If this file disagrees with either, they win. Report the mismatch so Claude can
fix this file. Release order and scope are in [`RELEASES.md`](RELEASES.md).

## 1. The idea in one paragraph

OpenXOps is a set of small command-line tools for cloud operations, run for one **tenant** at
a time. Each command does one job, reads and writes flat JSON Lines records, and chains with
the others through `|` or through files. One run of a pipeline answers questions such as "who
owns every dollar of our AWS bill?". Cost (FinOps) on AWS comes first; security (SecOps),
operations (CloudOps) and other clouds use the same design later
([D-001](DECISIONS.md#d-001), [D-004](DECISIONS.md#d-004), [D-045](DECISIONS.md#d-045)).

## 2. Five stages, several binaries

Every command is `<binary> <stage> <thing>`, and each stage feeds the next
([D-004](DECISIONS.md#d-004)):

```mermaid
flowchart LR
  S[Sense<br/>read a cloud or --mock] --> E[Enrich<br/>add ownership]
  E --> A[Analyze<br/>compare over time]
  A --> F[Enforce<br/>flag rule breaks]
  F --> R[Report<br/>tables people read]
```

| Stage | Job | Never does |
|---|---|---|
| Sense | Reads a cloud (or `--mock`) and emits raw records | Interpret ownership |
| Enrich | Adds taxonomy context: who owns the cost, how shared cost splits | Call a cloud |
| Analyze | Compares and grades over time | Change amounts |
| Enforce | Flags what breaks a rule: what, where, the cost it touches, the action, the owner. Release 4 ([D-062](DECISIONS.md#d-062)) | **Change the cloud** ([D-010](DECISIONS.md#d-010)) |
| Report | Turns records into table, CSV or Excel, and the cloud tree into YAML | Sum or group ([WI-0106](DD-01-r1-finops-aws/WI-0106-Report.md)) |

| Binary | Holds | Examples |
|---|---|---|
| `xops` | Commands every domain shares | `xops sense aws-accounts`, `xops enrich lz-tree`, `xops report excel`, `xops report tree` |
| `finops` | Cost | `finops sense aws-cost`, `finops enrich map`, `finops analyze changes` |
| `secops`, `cloudops` | Later domains | — |

**The cloud is part of the thing's name** (`aws-accounts`, later `azure-…`). Every cloud's Sense
command emits the same record kinds, so every stage after Sense works for any cloud
([D-005](DECISIONS.md#d-005)).

## 3. Records: the only interface between commands

Commands know nothing about each other. They agree only on records
([D-006](DECISIONS.md#d-006), [WI-0101 Contracts](DD-01-r1-finops-aws/WI-0101-Skeleton.md#records-d-006)):

- **UTF-8 JSON Lines, flat.** One object per line, values are scalars only (no nested objects
  or arrays), `snake_case` field names, and a `kind` and a `tenant` on every record
  ([D-045](DECISIONS.md#d-045)).
- **Pass-through.** A command passes on every record whose `kind` it doesn't handle, unchanged
  and in order, after its own output. That lets one stream carry several kinds down a pipeline.
- **Inputs.** Records come in through the pipe, through `--from-<kind> FILE`, or both. If the
  same kind arrives both ways, that is an error. `--from-history FILE` is the command's own
  earlier output.
- **Findings, not failures.** Data problems become `finding` records (`severity`, `code`,
  `subject`, `message`, `command`), and the command still exits 0. Only bad input or a bug
  exits 1, with an error that names the file and line number.
- **Only Report** writes anything other than JSON Lines.

### Record kinds (Release 1)

| `kind` | Written by | Read by | One per | Contract |
|---|---|---|---|---|
| `ou` | `xops sense aws-accounts` | `map`, passes through | OU (root included) | [WI-0102](DD-01-r1-finops-aws/WI-0102-Aws-Accounts.md#records) |
| `account` | `xops sense aws-accounts` | `map`, `changes` | account | [WI-0102](DD-01-r1-finops-aws/WI-0102-Aws-Accounts.md#records) |
| `project_tag_cost` | `finops sense aws-cost` | `map` (checks it, then drops it) | account × Project tag × period | [WI-0103](DD-01-r1-finops-aws/WI-0103-Aws-Cost.md#records) |
| `cost` | `finops sense aws-cost`; fields added by `map` and `share` | `map`, `share`, `changes`, `report` | account × service × App tag × period | [WI-0103](DD-01-r1-finops-aws/WI-0103-Aws-Cost.md#records) |
| `allocation` | `finops enrich map` | `share`, `changes` | account × App | [WI-0104](DD-01-r1-finops-aws/WI-0104-Enrich-Map.md#finops-enrich-map---taxonomy-file---from-accounts-file---from-cost-file) |
| `node` | `xops enrich lz-tree` | `xops report tree` | domain, LZ, OU or account in the cloud tree (D-071). Release 1 writes the LZ, OU and account | [WI-0110](DD-01-r1-finops-aws/WI-0110-Lz-Tree.md) |
| `change` | `finops analyze changes` | `report` | difference between two `map` outputs | [WI-0107](DD-01-r1-finops-aws/WI-0107-Analyze-Changes.md#contracts) |
| `finding` | any command | `report` | problem found | [WI-0101](DD-01-r1-finops-aws/WI-0101-Skeleton.md#records-d-006) |

A `cost` record gains fields as it moves down the pipeline, and its `amount` changes only
where `share` splits it:

```
aws-cost : tenant account_id service app_tag period metric amount currency estimated …
+ map    : lz environment environment_rule shared   (+ project app business_unit cost_center app_rule if not shared)
           lz_urn ou_urn account_urn service_urn     (+ the five ownership URNs if not shared)
+ share  : the five ownership fields and URNs for shared accounts, share, share_rule, source_amount
```

After `share`, every `cost` record carries nine URNs: `lz_urn`, `ou_urn`, `account_urn`,
`service_urn`, `business_unit_urn`, `cost_center_urn`, `project_urn`, `app_urn` and
`environment_urn` ([WI-0109](DD-01-r1-finops-aws/WI-0109-Tenant-Urn.md)). The four cloud URNs
follow [D-071](DECISIONS.md#d-071) from
[WO-0206-A](DD-02-r2-finops-history-trend/WI-0206-Cloud-Urn.md):

| Field | URN |
|---|---|
| `lz_urn` | `urn:tnt:<tenant>:dom:<domain>:lzc:<lz>` |
| `ou_urn` | `<lz_urn>:org:<ou path>` |
| `account_urn` | `<ou_urn>:wkl:<slugged name>-<account id>` |
| `service_urn` | `<account_urn>:csc:<short category>/<service code>` ([D-075](DECISIONS.md#d-075)) |

Each segment matches `^[a-z0-9.+=@_/-]{3,30}$`, and the whole cloud URN is at most 353
characters. `geo` and `csc` are inserted between the account and the resource levels in Release 3
([WI-0301](DD-03-r3-finops-forecast-plan/WI-0301-Service-Category.md)); `grs` and `usg` follow
`csc` when those levels are built. A cost row's URN stops at the deepest level it has.
Release 1's merged commands still write `lzc` / `org:<OU code>` / `acc:<account code>` until
WO-0206-A.

## 4. Release 1 data flow

```mermaid
flowchart LR
  ORG[(AWS Organizations)] --> ACC[xops sense aws-accounts]
  CE[(Cost Explorer)] --> CACHE[[data/cache]] --> COST[finops sense aws-cost]
  TAX[/taxonomy.yaml/] --> MAP
  ACC -- ou, account --> MAP[finops enrich map]
  COST -- cost, project_tag_cost --> MAP
  MAP -- ou, account, allocation, cost --> SHARE[finops enrich share]
  TAX --> SHARE
  SHARE -- allocation, cost --> CHG[finops analyze changes]
  PREV[/last month's map output/] --> CHG
  CHG -- change + input --> REP[xops report excel]
  REP --> XLSX[/finops.xlsx/]
  ACC -- ou, account --> TREE[xops enrich lz-tree]
  TAX --> TREE
  TREE -- node --> RTREE[xops report tree]
  RTREE --> YAML[/tree.yaml or a taxonomy scaffold/]
```

`lz-tree` and `report tree` show the cloud tree as URNs before any cost is mapped, and can
scaffold the taxonomy's `lz_conns` block from a real Organization
([D-054](DECISIONS.md#d-054)). From WO-0206-A the tree is `dom` › `lzc` › `org` › `wkl`
([D-071](DECISIONS.md#d-071)): the OU id is its path, and the account id is the slugged name
plus the account id. `geo`, `cat`, `svc`, `grs` and `usg` are cost levels under the account,
not inventory nodes.

The same pipeline runs offline with `--mock` on every Sense command. That is release
criterion 2 in [DD-01](DD-01-r1-finops-aws/DELIVERABLE.md#release-criteria).

## 5. The ownership model (FinOps)

Cost is owned through a **taxonomy**, one nested YAML file per tenant
([WI-0111](DD-01-r1-finops-aws/WI-0111-Nested-Taxonomy.md#taxonomy-file-d-060)). One loader
in `record/taxonomy/` reads it for every command ([D-058](DECISIONS.md#d-058)).

```
tenant
├─ business_units ─► cost_centers                           (Business Value)
├─ projects ─► apps ─► environments                         (Project Component; an App points at its CostCenter)
└─ domain ─► lzs ─► ou_paths ─► accounts                    (Cloud; one domain and one LZ per tenant, D-052, D-071)
```

- **Codes and URNs** ([D-046](DECISIONS.md#d-046), [D-056](DECISIONS.md#d-056),
  [D-071](DECISIONS.md#d-071)). A taxonomy code is 3 to 50 characters, `A-Za-z0-9.+=@_-`.
  A Project Component URN is built from those codes, lowercased:
  `urn:tnt:testtnt:prj:shop:app:chk:env:prod`. A cloud URN segment is
  `^[a-z0-9.+=@_/-]{3,30}$`, and the cloud tree is `tnt › dom › lzc › org › wkl › geo › cat ›
  svc › grs › usg`. The OU segment is its path, and the account segment is the account name
  plus its id (`wkl:production-app1-111222333444`). Two nodes with one URN is an error
  ([D-059](DECISIONS.md#d-059)). Release 1's merged commands still emit the earlier cloud URN
  until [WO-0206-A](DD-02-r2-finops-history-trend/WI-0206-Cloud-Urn.md).
- **The mapping wins over tags** ([D-009](DECISIONS.md#d-009)). An account's App and
  Environment come from the taxonomy, through `ref_urn_apps` and `ref_urn_env` on its account
  or OU entry. A `Project` tag that disagrees only raises a finding.
- **Resolution, first answer wins** ([D-015](DECISIONS.md#d-015),
  [D-061](DECISIONS.md#d-061)): the account's own entry › the deepest OU that names one ›
  the LZ default › the global default › `unalloc`. App and Environment resolve separately,
  nothing is guessed from names, and every result records the rule that made it (`account`,
  `ou:<path>`, `lz-default`, `default`, `unalloc`).
- **Shared accounts** serve several Apps, named on the account or on an OU above it. `share`
  splits their cost by the `App` tag: untagged cost splits equally, multi-App tags split
  equally, and wrong tags go to `invalid`. Total cost in always equals total cost out
  ([D-016](DECISIONS.md#d-016), [D-021](DECISIONS.md#d-021)).
- **System nodes** use reserved codes: `unalloc` (nothing matched), `unspec` (App known,
  Environment not) and `invalid` (a tag points at the wrong App), with URNs built the same
  way. The taxonomy file may not use them. Every system node comes with a finding that says
  why.

## 6. Code layout

([D-012](DECISIONS.md#d-012), [WI-0101 Layout](DD-01-r1-finops-aws/WI-0101-Skeleton.md#layout-d-012))

```
xops/main.go, finops/main.go   the binaries: build the root command, add each stage's Commands()
<binary>/<stage>/              a stage's commands, its plain logic functions, its testdata/
record/                        JSON Lines reader and writer, input assembly, findings, common flags
aws/                           AWS config, retry wrapper, clients behind interfaces, mock data
scripts/check/                 the Verify command: build, vet, gofmt -l, test
```

```mermaid
flowchart TD
  BIN[xops/ · finops/<br/>main.go] --> STAGE[binary/stage/<br/>commands + logic]
  STAGE --> REC[record/]
  STAGE -- Sense only --> AWS[aws/]
  AWS --> SDK[(AWS SDK)]
```

Each stage package has two layers ([D-013](DECISIONS.md#d-013)):

1. **Logic.** Plain functions: records in, records out, no I/O, no globals. Tests and the
   reference cases call these directly.
2. **Command.** Reads flags and files, calls the logic, and writes records to stdout and logs
   to stderr. Nothing else.

There is no `cmd/`, no `internal/` and no top-level `testdata/`. A package has at most 5
non-test `.go` files. The CLI library is `spf13/cobra` (chosen in WO-0101-A).

## 7. Cross-cutting rules

| Concern | Rule | Source |
|---|---|---|
| Debugging | Every command runs alone from `--from-<kind>` files and `--mock`, and has a Task and a `.vscode/launch.json` entry | [D-013](DECISIONS.md#d-013) |
| Logging | `log/slog` to **stderr** with `--log-level` (default `warn`); stdout carries records only | [D-013](DECISIONS.md#d-013) |
| Cloud calls | Through the provider folder's retry wrapper; read every page; at most 5 at once | [AGENTS.md §5](../AGENTS.md#5-engineering-rules) |
| Cost Explorer | Every call goes through the cache (each costs $0.01). A closed period is fetched once; an open one is reused for 12 h | [D-007](DECISIONS.md#d-007), [WI-0103](DD-01-r1-finops-aws/WI-0103-Aws-Cost.md#cache-d-007) |
| Storage | Local and embedded only, under gitignored `data/`. No database servers. DuckDB arrives in Release 2 | [D-007](DECISIONS.md#d-007), [D-022](DECISIONS.md#d-022) |
| Offline | Every cloud command has `--mock`, fed by deterministic fixtures embedded in the binary | [AGENTS.md §5](../AGENTS.md#5-engineering-rules) |
| Determinism | The same input gives the same output, byte for byte (golden files) | [WI-0102](DD-01-r1-finops-aws/WI-0102-Aws-Accounts.md#records) |
| Tenancy | Multi-tenant: `--tenant` on every command, `tenant` on every record, one taxonomy per tenant; nodes named by URN | [D-045](DECISIONS.md#d-045), [D-046](DECISIONS.md#d-046) |
| Platform | Linux first; Windows CI is an optional early warning | [D-025](DECISIONS.md#d-025), [D-026](DECISIONS.md#d-026) |
| Licence | PolyForm Shield 1.0.0: own use free, no commercial use by others, no change date; no code under a conflicting licence | [D-023](DECISIONS.md#d-023), [D-074](DECISIONS.md#d-074) |

## 8. How the design grows

New work always starts as a decision and a Work Order ([`README.md`](README.md)). These are the
shapes the design was built for:

- **A new cloud.** Add a provider folder (`azure/`) with its own retry wrapper, clients and
  mock, plus Sense commands named for that cloud (`xops sense azure-…`). They emit the existing
  kinds (`ou`, `account`, `cost`), so Enrich, Analyze and Report work unchanged.
- **Cost from FOCUS.** `xops sense focus-cost` turns any cloud's FOCUS export into `cost`
  records, so later stages don't care where cost came from ([D-014](DECISIONS.md#d-014)).
  Release 2 ([DD-02](DD-02-r2-finops-history-trend/DELIVERABLE.md)).
- **History, trend and impact.** A history store under `data/` keeps each run, and Analyze
  compares URN nodes over months (Release 2).
- **Forecast and plan.** New kinds `forecast` and `plan` sit beside `cost` (actuals) on the
  same URN nodes, and `variance` grades actual and forecast against the plan frozen at the
  month's start (Release 3, [DD-03](DD-03-r3-finops-forecast-plan/DELIVERABLE.md),
  [D-062](DECISIONS.md#d-062) to [D-069](DECISIONS.md#d-069)).
- **A new rule or check.** One Enforce command per rule (Release 4). It emits records with the problem,
  the cost it touches, the action and the owner, and several such commands can run in one
  pipeline ([D-010](DECISIONS.md#d-010)).
- **A new domain.** A new binary (`secops/`) with the same five stages, reading `xops` Sense
  output and writing through `xops report`.
- **A new kind.** Only when no existing kind fits. It is defined once, in the Contracts section
  of the Work Item that writes it, and added to the table in §3.

## 9. Glossary

| Term | Meaning |
|---|---|
| Tenant | One customer or organization; one taxonomy and its own records; from Release 2, its own history under `data/history/<tenant>/` |
| Code | A node's short id in the taxonomy (D-056). A cloud URN segment is `^[a-z0-9.+=@_/-]{3,30}$` (D-071) |
| URN | A node's full name, `urn:tnt:<tenant>:…`. The cloud (estate) hierarchy is `lzc › org › wkl › geo › cat › svc › grs › usg`, Cloudtinuum's estate URN without the billing month (D-072, replacing D-071). Business Value and Project Component become one Business tree (D-072; its URN is Q-011) |
| LZ | Landing zone: one cloud organization, identified by its management account |
| OU | Organizational unit in AWS Organizations; named by ID (`ou-…`) or path (`/Workloads/Checkout`) |
| Shared account | An account whose taxonomy entry lists two or more Apps; `share` splits its cost |
| Finding | A record reporting a data problem; the command still succeeds |
| Reference case | Input plus expected output for a rule, in a package's `testdata/cases/`; tests read it unchanged |
| Closed / open period | A period whose cost no longer changes (cached for good), or one that can still change (reused for 12 h) |
| FOCUS | FinOps Open Cost and Usage Specification, a common billing export format |
