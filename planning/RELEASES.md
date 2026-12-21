# Releases — what ships when

Read this to know which release a piece of work belongs to and what is still undecided. Concepts
are in [`ARCHITECTURE.md`](ARCHITECTURE.md). Live progress is in [`STATUS.md`](STATUS.md).

**This file summarizes; it does not decide.** A release is decided by the decisions it cites
and specified in its `DD-NN-<slug>/DELIVERABLE.md`. If this file disagrees with them, they
win.

## How a release works

1. **Grill.** Claude asks the repo owner 3–5 questions per turn, then records the answers as
   decisions ([`README.md`](README.md#grill-before-spec)).
2. **Specify.** Claude writes the Deliverable and its Work Items, with Contracts and reference
   cases.
3. **Build.** Work Orders are dispatched as issues, claimed, built, reviewed and merged one PR at
   a time ([`AGENTS.md` §4](../AGENTS.md#4-the-loop-for-one-work-order)).
4. **Close.** When the last Work Order merges, the release criteria are checked, Claude writes
   each Work Item's `Delivered (as built)` section, and the repo owner tags the release.

A release is only specified once the one before it is fully decided. Anything beyond the next
release is direction, not a commitment.

## Overview

| Release | Deliverable | Theme | State |
|---|---|---|---|
| 1 | [DD-01](DD-01-r1-finops-aws/DELIVERABLE.md) | AWS cost owned by Project › App › Environment, in Excel | WO-0111-D (D-070) to build; tag waits for it and criterion 6 (the real Organization) |
| 2 | [DD-02](DD-02-r2-finops-history-trend/DELIVERABLE.md) | FOCUS, history, trend and impact | Specified; the estate URN and single Business tree (D-072, WO-0206-A rewritten, WO-0206-B to write after Q-011) come before history is saved; dispatch after Release 1 tag |
| 3 | [DD-03](DD-03-r3-finops-forecast-plan/DELIVERABLE.md) | Service categories and the full cost URN (plan, forecast and variance withdrawn by D-072) | WO-0301-A and WO-0305-A to rewrite to D-072; dispatch after Release 2 |
| 4 | not written yet | Enforce | First rules decided (D-033) |
| Later | — | More clouds, SecOps, CloudOps | Direction only |

## Release 1 — AWS cost owned by Project › App › Environment

**Decided by** [D-018](DECISIONS.md#d-018), [D-021](DECISIONS.md#d-021) and
[D-022](DECISIONS.md#d-022). **Specified in** [DD-01](DD-01-r1-finops-aws/DELIVERABLE.md).

A FinOps analyst goes from AWS to an Excel workbook in which every dollar is owned by
Project › App › Environment. Shared accounts are split by the App tag, unmapped cost shows as
`UNALLOC` with the reason, and month-on-month mapping changes are listed.

| Work Order | Delivers | Depends on |
|---|---|---|
| [WO-0101-A](DD-01-r1-finops-aws/WI-0101-Skeleton.md) | `xops`, `finops`, `record/`, `scripts/check`, CI, Task, VS Code, `docs/develop.md` | — |
| [WO-0101-B](DD-01-r1-finops-aws/WI-0101-Skeleton.md) | D-030 pipe rule, D-037 schema checks, review follow-ups | 0103, 0105, 0107 |
| [WO-0101-C](DD-01-r1-finops-aws/WI-0101-Skeleton.md) | D-043 stdin order (piped and file runs byte-identical) | 0101-B |
| [WO-0102-A](DD-01-r1-finops-aws/WI-0102-Aws-Accounts.md) | `xops sense aws-accounts`, demo organization | 0101 |
| [WO-0102-B](DD-01-r1-finops-aws/WI-0102-Aws-Accounts.md) | Account `joined_at`, `joined_method` (D-051) | 0109-B |
| [WO-0103-A](DD-01-r1-finops-aws/WI-0103-Aws-Cost.md) | `finops sense aws-cost`, two-level Cost Explorer, cache, mock | 0102 |
| [WO-0104-A](DD-01-r1-finops-aws/WI-0104-Enrich-Map.md) | Taxonomy, `finops enrich validate` and `map` | 0101 |
| [WO-0105-A](DD-01-r1-finops-aws/WI-0105-Enrich-Share.md) | `finops enrich share` | 0104 |
| [WO-0105-B](DD-01-r1-finops-aws/WI-0105-Enrich-Share.md) | `share` pass-through fix | 0105 |
| [WO-0106-A](DD-01-r1-finops-aws/WI-0106-Report.md) | `xops report table\|csv\|excel` with appending | 0101 |
| [WO-0107-A](DD-01-r1-finops-aws/WI-0107-Analyze-Changes.md) | `finops analyze changes` | 0104 |
| [WO-0108-A](DD-01-r1-finops-aws/WI-0108-Docs.md) | User docs, doc check (D-044) | 0101-C |
| [WO-0108-B](DD-01-r1-finops-aws/WI-0108-Docs.md) | Developer and contributor docs (D-044) | 0101-C |
| [WO-0109-A](DD-01-r1-finops-aws/WI-0109-Tenant-Urn.md) | Tenant: `--tenant`, `tenant` on every record (D-045) | 0108-B |
| [WO-0109-B](DD-01-r1-finops-aws/WI-0109-Tenant-Urn.md) | Taxonomy ids and URN fields (D-046 to D-049) | 0109-A |
| [WO-0109-C](DD-01-r1-finops-aws/WI-0109-Tenant-Urn.md) | CamelCase slugs, one LZ per tenant (D-052, D-053) | 0109-B, 0102-B |
| [WO-0110-A](DD-01-r1-finops-aws/WI-0110-Lz-Tree.md) | `xops enrich lz-tree`, `xops report tree` YAML (D-054) | 0109-C |
| [WO-0110-B](DD-01-r1-finops-aws/WI-0110-Lz-Tree.md) | Codes, URNs, names and `ref_id` on every node (D-056) | 0110-A |
| [WO-0111-A](DD-01-r1-finops-aws/WI-0111-Nested-Taxonomy.md) | Green `main`: a committed nested-taxonomy fixture (D-057) | — |
| [WO-0111-B](DD-01-r1-finops-aws/WI-0111-Nested-Taxonomy.md) | One loader for the nested taxonomy (D-058, D-060, D-061) | 0111-A, 0110-B |
| [WO-0111-C](DD-01-r1-finops-aws/WI-0111-Nested-Taxonomy.md) | Cloud URNs from OU and account codes (D-059) | 0111-B |
| [WO-0111-D](DD-01-r1-finops-aws/WI-0111-Nested-Taxonomy.md) | The cloud's own name in `ref_name` (D-070) | 0111-C |

```mermaid
flowchart LR
  A[0101 skeleton] --> B[0102 aws-accounts] --> C[0103 aws-cost]
  A --> D[0104 map] --> E[0105 share]
  D --> G[0107 changes]
  A --> F[0106 report]
```

Once WO-0101-A merges, three Work Orders can run at once: 0102, 0104 and 0106 touch different
packages. Release 1 is done when all eight
[release criteria](DD-01-r1-finops-aws/DELIVERABLE.md#release-criteria) hold: a mock pipeline
from a clean clone, every reference case passing unchanged, cost conserved after `share`, zero
Cost Explorer calls on a cached rerun, the user and developer docs with a passing doc check
(D-044, WI-0108), and a run against the real Organization with read-only permissions.

**Not in Release 1:** DuckDB, FOCUS, trend, impact, Enforce, the history store,
`--as-reported`, and any cloud but AWS.

## Release 2 — FOCUS, history, trend and impact

**Scope decided by** [D-032](DECISIONS.md#d-032) to [D-036](DECISIONS.md#d-036), with
[D-014](DECISIONS.md#d-014), [D-017](DECISIONS.md#d-017) and [D-022](DECISIONS.md#d-022). **Specified in** [DD-02](DD-02-r2-finops-history-trend/DELIVERABLE.md).

| Capability | Command | Already decided |
|---|---|---|
| FOCUS export | `finops sense aws-focus` | Opt-in; reads the FOCUS export from the bucket and prefix in the LZ's `focus` entry ([D-014](DECISIONS.md#d-014), [D-035](DECISIONS.md#d-035)) |
| FOCUS to cost | `xops sense focus-cost` | Any cloud's FOCUS rows become `cost` records, adding region, `Feature` and other tags ([D-014](DECISIONS.md#d-014)) |
| History | `data/history/<command>/<run>.jsonl`, `--as-reported` | Record files, written once, kept forever; DuckDB reads them ([D-034](DECISIONS.md#d-034), [D-007](DECISIONS.md#d-007)) |
| Trend | `finops analyze trend` | Monthly, on **average daily cost**; 3-month baseline, or fewer; `trend-no-baseline` with none ([D-035](DECISIONS.md#d-035)); nodes named by URN ([D-067](DECISIONS.md#d-067)) |
| Impact | `finops analyze impact` | Floor 30; levels at factor ≥ 2, 4, 8, 16, on average daily cost; new, ongoing or resolved against history ([D-017](DECISIONS.md#d-017), [D-035](DECISIONS.md#d-035)) |
| Embedded SQL | DuckDB, CGO, build tag `no_duckdb_arrow` | Arrives with FOCUS ([D-022](DECISIONS.md#d-022)) |

`aws-cost` stays the default source of cost; FOCUS adds detail when asked for.

Also decided: FOCUS files cached once per closed month ([D-038](DECISIONS.md#d-038)), history
saved with `--save` on `map`, `share`, `trend` and `impact` ([D-039](DECISIONS.md#d-039)) and `aws-accounts`
([D-068](DECISIONS.md#d-068): `first_seen` and `last_changed`),
`--as-reported` in Release 2 ([D-040](DECISIONS.md#d-040)), trend depth
([D-041](DECISIONS.md#d-041)), and the DD-02 planner defaults ([D-042](DECISIONS.md#d-042)).

## Release 3 — Monthly forecast and plan vs actual

> **Mostly withdrawn by [D-072](DECISIONS.md#d-072):** OpenXOps handles actuals only. Only service categories, the full cost URN and the URN lookup stay; the rest of this section is history.

**Decided by** [D-062](DECISIONS.md#d-062) to [D-065](DECISIONS.md#d-065). For each month and node,
actual `cost` beside a run-rate and a manual `forecast` and a `plan`, with variance graded as
`impact` grades movement.

| Capability | Command (working name) | Already decided |
|---|---|---|
| Plan and manual forecast | `finops sense plan-lines` | Read-only from Directus, tenant filtered on the server; `--from-file`, `--mock` ([D-062](DECISIONS.md#d-062)) |
| Run-rate forecast | `finops analyze forecast` | Average daily cost × days in the month, planned changes on top ([D-062](DECISIONS.md#d-062)) |
| Kinds | `forecast`, `plan` | `cost` stays actuals; one line per month and node ([D-063](DECISIONS.md#d-063), [D-065](DECISIONS.md#d-065)) |
| Service category | `map` | `service_categories` in the taxonomy; `cat` in the cloud tree, `geo:global` without a region ([D-064](DECISIONS.md#d-064), [D-071](DECISIONS.md#d-071)) |
| Variance and report | `finops analyze variance`, `xops report excel` | Plan as saved before the month began ([D-065](DECISIONS.md#d-065)) |
| Directus lookup | to name | Valid URNs from the taxonomy and the `lz-tree` nodes ([D-062](DECISIONS.md#d-062)) |

**Specified in** [DD-03](DD-03-r3-finops-forecast-plan/DELIVERABLE.md); its planner defaults are settled in
[D-069](DECISIONS.md#d-069).

## Release 4 — Enforce

**Decided by** [D-032](DECISIONS.md#d-032) and [D-033](DECISIONS.md#d-033); moved from Release 3
by [D-062](DECISIONS.md#d-062). One command per rule, flags only, never changes the cloud
([D-010](DECISIONS.md#d-010)). First rules: untagged shared cost, unallocated cost above a
threshold, and Project tag mismatch, each with its action and owner. Thresholds and record
format are grilled when Release 4 starts.

## Later — direction only

These follow from the design ([D-004](DECISIONS.md#d-004), [D-005](DECISIONS.md#d-005)), but
none has a decided scope, order or date:

- **Other clouds:** `azure/`, `gcp/`, `oci/` provider folders, with Sense commands emitting the
  existing kinds; FOCUS (`focus-cost`) is the shortest path for cost.
- **SecOps** (`secops`) and **CloudOps** (`cloudops`): new binaries with the same five stages.
- **Commercial packaging** (a hosted version, commercial licences): kept open by
  [D-023](DECISIONS.md#d-023) and [D-074](DECISIONS.md#d-074); needs a CLA first.

Each item becomes a release only after its own grill and decisions.
