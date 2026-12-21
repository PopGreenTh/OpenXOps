# Decisions

Newest last. A decision is changed only by a later decision that says so. D-001 to D-012 were
agreed by the repo owner on 2026-10-27, in the session that closed OpenLZ.

## D-001

**OpenXOps is a fresh start.**

- A standalone, single-tenant tool for cloud operations, open source (changed to
  source-available by D-023).
- Nothing is carried over from OpenLZ: no code, no plans, no reference cases. OpenLZ is archived
  and read for intent only.
- Go, embedded storage only (DuckDB allowed), no database servers.

## D-002

**Four co-creators with fixed roles.** The repo owner decides and approves; Claude Code plans and
reviews and never writes implementation code; Antigravity and Cursor implement. Work Orders are
dispatched as GitHub issues, `Assignee: open` by default, and claimed by comment (AGENTS.md §4).

## D-003

**Planning hierarchy.** Deliverable (one release) › Work Item (one domain stage, or one piece of
work at the same level) › Work Order (one PR) › Task (the implementer's own, never written down).
Decisions stay in their own file.

## D-004

**Several binaries; commands are `<binary> <stage> <thing>`.**

- `xops` holds commands shared by every domain, such as `xops sense aws-accounts` and
  `xops report …`. `finops` is the first domain binary; `secops` and `cloudops` come later.
- The five stages run **Sense › Enrich › Analyze › Enforce › Report**. Spelling: `analyze`.

| Stage | Job |
|---|---|
| Sense | Read a cloud (or `--mock`) and emit raw records |
| Enrich | Add taxonomy context: who owns the cost, how shared cost splits |
| Analyze | Compare and grade over time |
| Enforce | Flag what breaks a rule, with the action to take |
| Report | Turn records into tables people read |

## D-005

**The cloud is part of the thing's name.** `aws-accounts`, `aws-cost`, `aws-focus`; later
`azure-…`, `gcp-…`, `oci-…`. Each command has its own cloud's flags (`--profile`, …) and
`--lz CODE` narrows a run to one landing zone. Every cloud's command emits the same record
kinds, so every stage after Sense works for any cloud.

## D-006

**Records and inputs.**

- Records are flat JSON Lines: one object per line, no nested objects or arrays, a `kind` on
  every record. Only Report writes other formats.
- `--from-<kind> FILE` reads a record file (`--from-cost cost.jsonl`). Records can also come
  through the pipe; a command knows them by `kind`. The same kind from both the pipe and a flag
  is an error.
- `--from-history FILE` is the same command's own earlier output, used as its baseline.
- `--taxonomy FILE` names the taxonomy YAML.

## D-007

**History and cache.**

- Local only, under `data/` (gitignored). Runs happen by hand and by cron.
- Cost Explorer answers are cached: a closed month is fetched once, the open month is reused for
  12 hours. Each call costs $0.01, so every call goes through the cache.
- Cost history reaches back at least 24 months (monthly), which needs multi-year data turned on
  in AWS Billing.
- Restated by default (today's taxonomy for every period); `--as-reported` uses the taxonomy and
  organization saved for each period, so Enrich saves a copy of each taxonomy it uses.

## D-008

**Reading AWS cost.**

- **Cost Explorer, two levels** (CE groups by at most two dimensions per call): one call by
  account × `Project` tag, then one call per account by service × `App` tag. Monthly defaults to
  `UnblendedCost`, daily to `AmortizedCost`; `--metric` overrides.
- **FOCUS** for everything Cost Explorer can't give in those two calls (region, `Feature` and
  other tags): `finops sense aws-focus` reads AWS's FOCUS export, and `finops sense focus-cost`
  turns FOCUS rows into the same `cost` records that `map` and later stages read. Confirmed by
  D-014.
- `Feature` comes from a resource tag, like `App` and `Project`.

## D-009

**The taxonomy mapping wins over tags.** An account's Project, App and Environment come from the
taxonomy mapping (YAML in git). A `Project` tag that disagrees is reported, not used.

## D-010

**Enrich, Analyze and Enforce commands.**

- **Enrich:** `map` (who owns each account) and `share` (how a shared account's cost splits) are
  separate commands.
- **Analyze:** `trend` (how cost moved against its baseline), `changes` (what moved in the
  mapping) and `impact`, which reads both, applies a floor and a factor, grades levels and marks
  each new, ongoing or resolved against `--from-history`.
- **Two hierarchies** for `trend` and `impact`, chosen with `--hierarchy cost|project`:
  cost = OU › account › region › service; project = Project › App › Environment › Feature.
  `--floor-factor FILE` holds the floor and factor for each hierarchy, the most specific node
  winning.
- **Enforce** flags records that break a rule, with what is wrong, the cost it touches, the
  action and the owner. It never changes the cloud; one command per rule, several per run.

## D-011

**Report** (`xops report`) writes a table, CSV or Excel, one table per record kind. Writing to an
existing file appends rows under the existing header.

## D-012

**Layout.** One folder per binary and stage (`finops/enrich/`), cloud clients in `aws/`, the
shared record code in `record/`; each package keeps its own `testdata/`, reference cases
included. No `cmd/` or `internal/`.

## Q-001

**Closed** by [D-014](#d-014) to [D-018](#d-018). What the first release needs.

1. FOCUS: is D-008's reading right — `aws-focus` reads the export from S3, `focus-cost` turns any
   FOCUS file into `cost` records? Is `focus-cost` shared (`xops`), since FOCUS is the same for
   every cloud?
2. Account mapping rules: as worked out in OpenLZ (an account has one Environment and may serve
   several Apps; OU links inherited, deepest OU wins; account entry › OU › LZ default › global
   default › `UNALLOC`)? Or decided again here?
3. `share`: a shared account's cost splits by the App tag; untagged cost split equally between
   its Apps; a wrong tag to `APP-INVALID` — as in OpenLZ?
4. `impact` levels: still four, doubling from the floor (factor ≥ 2, 4, 8, 16), with the floor-factor
   file overriding floor and factor per node?
5. First release scope: all of Sense, Enrich, Analyze, Enforce and Report for FinOps on AWS, or a
   smaller first slice (for example Sense and Enrich only)?

## D-013

**Developers can run, debug and change any command on its own** (repo owner, 2026-10-27; the
details are the planner's, Q-002 confirms them).

- **Every command runs alone from files.** With `--from-<kind> FILE` and `--mock`, any command
  can be started in a debugger with no pipe and no cloud access.
- **Stage logic is plain functions**: records in, records out, no I/O, no globals. The command
  code only reads flags and files and calls them. A breakpoint in the logic needs no AWS and no
  CLI setup.
- **Ready-made debug setups**: `.vscode/launch.json` has one entry per command, fed by the
  package's `testdata/` fixtures, with the right build tags, so Delve works on Windows, macOS and
  Linux.
- **Logs go to stderr, data to stdout.** `--log-level debug|info|warn|error` (default `warn`,
  Go `log/slog`) on every command; at `debug` each command logs its inputs, its major parameters
  and every cloud or cache call. Errors name the file and line number of the record that failed.
- **One task runner** for the common steps (build, test, run a command on the mock, debug), and
  `docs/develop.md`: how to build, run, debug, add a command, and add a reference case.
- **Plain Go**: no code generation, no reflection-driven frameworks, no hidden init order. Small
  files; a package has at most 5 non-test `.go` files.

## Q-002

**Closed** by [D-019](#d-019) (items 1–3) and [D-020](#d-020) (item 4). Developer setup.

1. Editor: VS Code (with `launch.json`), GoLand, or both?
2. Your OS for development: Windows, macOS or Linux? (Decides how the DuckDB/CGO build is set up.)
3. Task runner: `Taskfile.yml` (Task, as OpenLZ v1 used), a `Makefile`, or plain `go run ./scripts/...`?
4. A dev container (Docker, with Go, DuckDB and the AWS CLI ready), or local installs only?

## D-014

**`focus-cost` is shared** (repo owner, 2026-10-27; Q-001 item 1). `finops sense aws-focus` reads
AWS's FOCUS export from S3; `xops sense focus-cost` turns any FOCUS file, from any cloud, into
`cost` records. FOCUS is the same for every cloud, so the command sits in `xops`.

## D-015

**Account mapping rules** (repo owner, 2026-10-27; Q-001 item 2: keep the rules worked out
before). Stated here in full; nothing refers back to OpenLZ.

- **Landing zone.** An organization's LZ is the taxonomy LZ whose management account matches.
  None → `LZ-UNALLOC`, and all its accounts are `UNALLOC`.
- **OU links.** An OU is named by ID (`ou-…`) or by name path (`/Workloads/Checkout`; a value
  starting with `/` is a path). A link may set an App (only on an OU that has child OUs) and an
  Environment (any OU). Links are inherited down the tree; the deepest OU that says something
  wins. The OU tree is never flattened.
- **App**, first answer wins: the account's own entry › the deepest OU with an App link › the
  LZ default › the global default › `APP-UNALLOC` (Project `PRJ-UNALLOC`).
- **Environment**, resolved separately in the same order; nothing found → `ENV-UNSPEC` if the
  App resolved, `ENV-UNALLOC` if not. An Environment must be defined under the App it is used
  with, else `ENV-UNSPEC`.
- **One Environment per account; an account may serve several Apps** (only through its own
  entry). Such an account is **shared**: its cost is split by `share` (D-016).
- Project = the App's Project; BusinessUnit = the Project's; CostCenter = the App's.
- Every decision records the rule that made it (`account`, `ou:<path>`, `lz-default`,
  `default`, `unalloc`), and every miss raises a finding saying why.

## D-016

**Share rules** (repo owner, 2026-10-27; Q-001 item 3).

- Only a **shared** account's cost is split; a single-App account's cost goes whole to its App,
  whatever its tags.
- The `App` tag value is matched to the account's App codes ignoring case and surrounding
  spaces (`app-chk` = `APP-CHK`).
- **Several Apps in one tag:** a value may list Apps separated by `,` or `__`
  (`APP-A,APP-B`, `APP-A__APP-B`). The row is split equally between the listed values, and each
  value is then judged on its own as below (confirmed by D-021).
- A value matching one of the account's Apps → that App. **Untagged** → split equally between
  all the account's Apps, with finding `shared-untagged`. A value naming a real App the account
  doesn't serve → `APP-INVALID` (finding `shared-tag-wrong-app`); naming no App at all →
  `APP-INVALID` (finding `shared-tag-unknown`).
- In every equal split the Apps are ordered by code and the last takes the remainder, so the
  parts add back up exactly. Total cost in equals total cost out for every period, metric and
  currency, or the command fails.

## D-017

**Impact levels** (repo owner, 2026-10-27; Q-001 item 4). Baseline = average of the 3 periods
before; factor = amount ÷ baseline. A movement counts only when it is at least the **floor**
above the baseline (default 30). Four levels: factor ≥ 2, ≥ 4, ≥ 8, ≥ 16. The floor-factor file
overrides floor and factor per hierarchy node, the most specific node winning.

## D-018

**Release 1 is a smaller first slice** (repo owner, 2026-10-27; Q-001 item 5). *Planner's
proposal*, Q-003 item 2 confirms it:

- **Release 1:** the skeleton and developer setup, `xops sense aws-accounts`,
  `finops sense aws-cost`, `finops enrich map`, `finops enrich share`, `xops report`.
  Result: AWS cost owned by Project › App › Environment, in Excel.
- **Release 2:** FOCUS (`aws-focus`, `focus-cost`), Analyze (`trend`, `changes`, `impact`),
  Enforce, history and `--as-reported`.

## Q-003

**Closed** by [D-021](#d-021). Confirm the split and the slice.

1. A tag `APP-A,APP-B` splits the row equally (half each), each half then judged alone, so
   `APP-A,APP-WRONG` gives half to APP-A and half to `APP-INVALID`. Right?
2. Release 1 = skeleton, `aws-accounts`, `aws-cost`, `map`, `share`, `report`; Release 2 =
   FOCUS, Analyze, Enforce, history. Right?

## D-019

**VS Code on Windows first; Task as the task runner** (repo owner, 2026-10-27; Q-002 items 1–3).

- **Editor:** VS Code. `.vscode/launch.json` (one debug entry per command), `settings.json` and
  `extensions.json` (the Go extension) are part of the repository. Other editors aren't
  configured, but nothing stops them.
- **OS:** Windows first, then Linux and macOS. Every Work Order's `Verify` must pass on Windows;
  CI runs it on Windows and Linux (macOS when a Work Order needs it). The DuckDB/CGO build and
  Delve debugging must work on Windows, with the toolchain written down in `docs/develop.md`.
- **Task runner:** Task (`Taskfile.yml`), with tasks that work in PowerShell and in bash: at
  least `build`, `check` (the Verify command), `test`, `run:<command>` on the mock, and `clean`.

## D-020

**A dev container as an optional extra** (repo owner, 2026-10-27; Q-002 item 4). Native Windows
stays the main path (D-019); `.devcontainer/` gives a ready Linux environment (Go, Task, AWS
CLI, Delve) for VS Code "Reopen in Container" and GitHub Codespaces.

## D-021

**Multi-App tags split equally; Release 1 adds `analyze changes`** (repo owner, 2026-10-27;
Q-003).

- `APP-A,APP-B` splits the row equally, each part judged on its own: `APP-A,APP-WRONG` gives
  half to `APP-A` and half to `APP-INVALID`.
- Release 1 = D-018's slice **plus `finops analyze changes`**: what changed between two `map`
  outputs (accounts added, removed, moved between OUs, remapped to another App or Environment)
  and the cost that moved with it. Trend, impact, Enforce, FOCUS and the history store stay in
  Release 2.

## D-022

**Release 1 links no DuckDB** (planner, 2026-10-27). Nothing in Release 1 needs SQL or Parquet:
the Cost Explorer cache is JSON files under `data/cache/`. DuckDB, its CGO toolchain and the
`no_duckdb_arrow` tag arrive with FOCUS in Release 2, so Release 1 builds with plain `go build`
on Windows.

## D-023

**Free to use for every organization, closed to resale; the repo owner keeps the right to sell**
(repo owner, 2026-10-27).

- Anyone may contribute. Any person or company may use OpenXOps free of charge for their own
  organization's clouds.
- Nobody may sell OpenXOps, or offer it or a product built from it as a paid product or hosted
  service, without the repo owner's permission.
- The repo owner keeps the right to sell it in future (a hosted version, commercial licences),
  so outside contributions will need a contributor licence agreement (CLA) before the first
  one is merged.
- This makes OpenXOps **source-available**, not open source in the OSI sense; it supersedes
  D-001's "open source". The licence is D-024.

## Q-004

**Closed** by [D-024](#d-024). The licence (planner, 2026-10-27). BSL 1.1 parameters: Licensor, Additional Use Grant
wording, Change Date (years until each version becomes open source), Change License (Apache 2.0
or another); and when the CLA is set up.

## D-024

**Licence: Functional Source License 1.1, Apache 2.0 future licence (`FSL-1.1-Apache-2.0`)**
(repo owner, 2026-10-27; answers Q-004).

- Licensor: **Chanin Sainumkheaw**. Copyright line: `Copyright 2026 Chanin Sainumkheaw`.
- Any purpose is permitted except a Competing Use (making OpenXOps, or something substantially
  similar, available commercially as a product or service). Internal use and professional
  services for a client (consultants) are permitted.
- Each released version becomes Apache 2.0 two years after it is made available.
- The repo owner adds `LICENSE` with the published FSL-1.1-Apache-2.0 text, unchanged except for
  the licensor and year. The README says in one line: free for your own use; contact the
  licensor for commercial use.
- A contributor licence agreement is set up before the first outside contribution is merged
  (D-023).

## D-025

**Linux first, developed with Cursor; Windows and the dev container are not required for now**
(repo owner, 2026-10-27). Supersedes D-019's "Windows first" and D-020.

- Development and debugging happen on Linux, with Cursor. A Work Order's `Verify` must pass on
  Linux; CI keeps its Windows job as a free early warning, but nothing waits on a person
  checking Windows.
- No Done-when asks for a Windows walkthrough or a dev container run. Existing `.devcontainer/`
  files may stay as an unverified extra.
- VS Code debug entries, Task and `docs/develop.md` stay (D-013, D-019); `docs/develop.md`
  covers Linux first.

## D-026

**The Windows CI job is optional** (repo owner, 2026-10-27; makes D-025 explicit in CI).

- CI runs `scripts/check` on `ubuntu-latest` (required) and on `windows-latest` (optional): the
  Windows job is marked `continue-on-error: true` and named `check (windows-latest, optional)`,
  so a Windows failure shows as a warning and never blocks a PR.
- If branch protection lists required checks, only the Linux job is required.

## D-027

**One state protocol for every agent** (repo owner, 2026-10-27). `AGENTS.md` §7 is the rule. The
repo owner's text was adjusted to fit the existing rules:

- **Covers Cursor too.** The owner's text named Claude Code and Antigravity (`agy-argon`); Cursor
  is an implementer (D-002), so it gets `agent` `cursor`.
- **Doesn't change roles.** Claude logs its planning and review steps but still writes no
  implementation code, and the issue claim still decides who builds a Work Order.
- **Stale locks.** A `RUNNING` record from a crashed run would lock its files for good. The repo
  owner releases it, or the same agent does with the owner's go-ahead, by appending `FAILED`
  with `stale lock`.
- **Local only.** `.state/tasks.jsonl` is never committed: a log shared through git would
  conflict on every branch. So it locks within one checkout. Across machines, the issue claim
  and the one-Work-Order-per-package rule remain the lock, and the issue, branch and PR remain
  the record across sessions.
- **Fixed field names**: `ts`, `task_id`, `agent`, `status`, `files`, `exit_code`, `hash`,
  `error`.

This replaces the first draft of D-027 (an implementer-only protocol), which was never merged.

## D-028

**A Cursor rule that holds Composer 2.5 to execution** (repo owner, 2026-10-27).
`.cursor/rules/implementor.mdc` is applied to every Cursor request. It points to `AGENTS.md` §4
and §7, which win, and narrows execution: no repository-wide search, minimal diffs, logged
state, stop after each task. Claude writes `.cursor/rules/`; implementers don't edit it. The
repo owner's text was adjusted to fit the existing rules:

- **Agent names stay as in §7.** The owner's text used `cursor-composer-2.5` and
  `agy-gemini-3.8-flash`. The rule uses `agent` `cursor` with `model` `composer-2.5` (§7 now
  allows a `model` field). Every active lock counts, including another Cursor run's.
- **The spec is always read.** Besides the task's files: `AGENTS.md`, the Work Order, its
  Contracts and its reference cases.
- **The issue claim comes first.** Logging `RUNNING` doesn't replace claiming the Work Order on
  its GitHub issue (§4.2). If no `PENDING` task is logged yet, the implementer logs the Work
  Order's steps first.
- **`Verify` still runs in full.** The 50-line cap is for targeted tests; the full `Verify`
  runs uncapped before the PR, and its output goes in the PR.

## D-029

**`AGENTS.md` in three parts; Antigravity can stand in as planner and reviewer** (repo owner,
2026-10-27).

- **One file, three parts**: A for everyone (§1–7), B for the planner and reviewer (§8), C for
  implementers (§9). `CLAUDE.md`, `GEMINI.md` and `CURSOR.md` point to the
  parts their agent needs. A real split into separate files waits until Part B or C passes about
  100 lines. `CURSOR.md` holds the summary of §9 (which wins), and
  `.cursor/rules/implementor.mdc`, the file Cursor applies to every request, only points to it
  (amends D-028).
- **Stand-in** (amends D-002): Antigravity (`agy-argon`) takes the planner and reviewer role
  when the repo owner says so, for a named scope. While standing in, it follows Part B, writes
  what Claude writes and writes no implementation code. It never reviews a PR it implemented,
  and a Work Order it specified or dispatched is implemented by Cursor unless the owner says
  otherwise. Its reviews, decisions and state records say it is standing in. Claude resumes from
  `STATUS.md`, `DECISIONS.md` and the open issues and PRs, without re-reviewing unless asked.
- **Confirmed by the repo owner (2026-10-27):** the stand-in never reviews its own PR.
  *Planner's defaults, still to confirm:* a stand-in starts on the owner's word in any channel,
  and Cursor implements what the stand-in specified.

## D-030

**When a command reads stdin** (repo owner, 2026-10-27; amends D-006 and WI-0101's *Inputs*). A
command reads stdin only when it is given no `--from-<kind>` flag, or when a flag's `FILE` is
`-`. A command whose inputs all come from files never touches stdin, so an open, empty stdin
(cron, CI) can't make it hang. Mixing a pipe with files is explicit:
`… | finops enrich map --from-accounts a.jsonl --from-cost -`. Found while testing WO-0104-A.
Built by WO-0101-B.

## D-031

**One follow-up Work Order for the review notes** (repo owner, 2026-10-27). WO-0101-B carries
D-030 and the non-blocking notes from the WO-0102-A, WO-0104-A and WO-0106-A reviews. It is
dispatched after WO-0103-A, WO-0105-A and WO-0107-A merge, because it touches `record/`, which
they all use.

## Q-005

**Release 2 scope** (planner, 2026-10-27). **Closed** by [D-032](#d-032) to [D-036](#d-036).

1. Enforce: which rules come first, and what is each rule's action and owner?
2. History store: record files per run, DuckDB tables, or both? How long is history kept?
3. FOCUS: where does the export live? Does `aws-cost` stay alongside FOCUS, or does FOCUS
   replace it for detailed views?
4. Trend: monthly only, or daily too? Which baseline when fewer than 3 periods exist?
5. Release 2 slice: all of it in one release, or split?

## D-032

**Release 2 is FOCUS, history, trend and impact; Release 3 is Enforce** (repo owner, 2026-10-27;
Q-005 item 5; amends D-018 and D-021). Enforce moves to Release 3 because it grades better once
impact exists.

## D-033

**The first Enforce rules, for Release 3** (repo owner, 2026-10-27; Q-005 item 1). **Moved to
Release 4 by [D-062](#d-062)** (2026-11-03). Each rule is
its own command and flags only (D-010):

| Rule | Flags | Action | Owner |
|---|---|---|---|
| untagged shared cost | a shared account's cost with no App tag | tag the resources | the account's Apps |
| unallocated cost | `UNALLOC` cost above a threshold | map the account in the taxonomy | FinOps |
| Project tag mismatch | a `Project` tag that disagrees with the taxonomy | fix the tag or the taxonomy | the Project |

Thresholds and the record format are decided when Release 3 is grilled.

## D-034

**History is record files; DuckDB reads them** (repo owner, 2026-10-27; Q-005 item 2; amends
D-007). Each saved run is a JSON Lines file, `data/history/<command>/<run timestamp>.jsonl`,
written once and never edited. DuckDB (Release 2, D-022) reads them on demand; no table is kept
in step. History is kept forever.

## D-035

**FOCUS is opt-in; trend is monthly on average daily cost** (repo owner, 2026-10-27; Q-005
items 3 and 4).

- **FOCUS:** `finops sense aws-cost` stays the default. `aws-focus` and `focus-cost` are opt-in,
  for region and `Feature` detail. Each LZ in the taxonomy gets an optional `focus` entry
  naming the export's bucket and prefix.
- **Trend is monthly only** in Release 2, and compares **average daily cost**: a month's amount
  divided by its number of days, so months of different lengths compare fairly. The open
  (current) month divides by the days that have cost so far. The baseline is the average of the
  3 months before, as daily averages (D-017); with fewer, the months there are; with none,
  finding `trend-no-baseline` and no grade. `impact` grades the same daily averages.

## D-036

**Release 2 scope, in sum** (planner, 2026-10-27; from D-032 to D-035). `finops sense
aws-focus`, `xops sense focus-cost`, DuckDB with `no_duckdb_arrow`, the history files and
`--as-reported`, `finops analyze trend` (monthly, average daily cost) and `finops analyze impact`.
Not in Release 2: Enforce (Release 3), daily trend, other clouds.

## D-037

**Every input record is checked against its kind's schema** (repo owner, 2026-10-27).

- One schema per record kind, a plain Go table in `record/` (field, type, required). Each Work
  Item's Contracts table stays the readable source; a test asserts every kind there has a schema.
- A missing required field or a value of the wrong type stops the command, naming the file (or
  `stdin`), the line and the field. **Extra fields are allowed**, because records gain fields
  down the pipeline.
- Only the kinds a command reads are checked; other kinds pass through unchecked.
- The check is the same for the pipe and for `--from-<kind>` files.
- Built in WO-0101-B with the D-030 pipe rule, after WO-0103-A, WO-0105-A and WO-0107-A merge.

## D-038

**FOCUS files are cached locally** (repo owner, 2026-10-27; Release 2). `aws-focus` downloads
each closed month's FOCUS Parquet files once into `data/cache/aws/focus/`; DuckDB reads them
from there. The open month is fetched again on each run, as for the Cost Explorer cache (D-007).

## D-039

**History is saved with `--save`** (repo owner, 2026-10-27; Release 2; with D-034). `map`,
`share`, `trend` and `impact` take `--save`, which writes the run's output to
`data/history/<command>/<run timestamp>.jsonl` as well as stdout. Reading history stays
`--from-history FILE`.

## D-040

**`--as-reported` is in Release 2** (repo owner, 2026-10-27; D-007). It uses the taxonomy and
organization saved for each period instead of today's.

## D-041

**How deep trend goes** (repo owner, 2026-10-27; Release 2; D-010). Cost hierarchy: OU ›
account › region › service, with region only when FOCUS is the input. Project hierarchy:
Project › App › Environment from `aws-cost`, and › Feature only when FOCUS is the input.

## Q-006

**Planner defaults in DD-02, to confirm** (planner, 2026-10-27). **Closed** by [D-042](#d-042).

1. **Impact floor unit:** the floor (default 30) applies to the monthly equivalent of the rise:
   (`daily_avg` − baseline) × the calendar days of the month (WI-0204).
2. **Trend baseline:** a node's baseline uses only earlier periods in which the node has cost; a
   node whose latest period has none gets `trend-no-baseline` (WI-0203).
3. **FOCUS hand-off:** `aws-focus` emits `focus_file` records (local cached paths), not FOCUS rows;
   `focus-cost` reads the files with DuckDB; the mock FOCUS data is CSV (WI-0202).
4. **Change explains impact:** a change touches a cost node through its account, and a project node
   when its `old` or `new` value equals the node's value for the changed field (WI-0204).
5. **As reported:** a period uses the newest snapshot saved before its end; `allocation` records are
   written per snapshot used, and `share` matches on `snapshot` (WI-0205).

## D-042

**The DD-02 planner defaults stand** (repo owner, 2026-10-27; closes Q-006). All five items of
[Q-006](#q-006) are decided as written there:

1. The impact floor applies to the monthly equivalent of the rise: (`daily_avg` − baseline) ×
   the calendar days of the month (WI-0204).
2. A node's trend baseline uses only earlier periods in which the node has cost (WI-0203).
3. `aws-focus` emits `focus_file` records; `focus-cost` reads the files with DuckDB; the mock
   FOCUS data is CSV (WI-0202).
4. A change touches a cost node through its account, and a project node when its `old` or `new`
   equals the node's value for the changed field (WI-0204).
5. As reported, a period uses the newest snapshot saved before its end; `allocation` records are
   written per snapshot, and `share` matches on `snapshot` (WI-0205).

DD-02 Work Orders are dispatched once Release 1 and WO-0101-B have merged, on the repo owner's
go-ahead.

## Q-007

**Drop the stdin sort by kind?** (raised by Cursor, kept by the repo owner, 2026-10-27; blocked the
Release 1 tag until WO-0101-C merged). WI-0101 *Inputs* said "Records from stdin are sorted by `kind`". As a result, a
piped run passes records through in kind order and a file run in file order: the same records,
in a different order. Dropping the sort would make piped and file runs byte-identical. **Closed** by [D-043](#d-043).

## Q-008

**`scripts/check` leaves a mock cache in `data/mock/`** (raised by Cursor, kept by the repo owner,
2026-10-27). The cache is gitignored and harmless, but a check run is not side-effect free.
Options: point the check's mock runs at a temporary cache, or accept it. Open.

## D-043

**Records from stdin keep their input order** (repo owner, 2026-10-27; closes Q-007; amends
D-030 and WI-0101 *Inputs*). The sort of stdin records by `kind` is dropped, so a piped run and
the same steps run through files print the same bytes. Built by WO-0101-C (#41, `0dbec3d`).
Q-007 blocked the Release 1 tag until WO-0101-C merged; what the tag still waits on is in
[D-044](#d-044).

## D-044

**User and developer docs are part of Release 1, in English only** (repo owner, 2026-10-27).
Implementers write them under a Work Order the planner specifies (`AGENTS.md` §2): WI-0108,
with WO-0108-A (user docs and a doc check that keeps the references in step with the code) and
WO-0108-B (developer and contributor docs). Built by WO-0108-A (#48, `816973f`) and WO-0108-B
(#49, `7802af5`); Release 1 criterion 7 passes on `main` at `7802af5`. The Release 1 tag now
waits only on criterion 6 (real-Organization run).

## D-045

**OpenXOps is multi-tenant, one taxonomy per tenant** (repo owner, 2026-10-30; reverses the
"single-tenant" of [D-001](#d-001) and `AGENTS.md` §1 and §5).

- A tenant has an id (the id rule of [D-047](#d-047)) and its own taxonomy file, which starts
  with `tenant: <id>`.
- **Every command takes a required `--tenant ID`** (`version` aside). A command that reads a
  taxonomy stops if the taxonomy's `tenant` differs from `--tenant`.
- Every record a command writes carries a `tenant` field. A command stops, naming the file and
  line, when a record it reads has a `tenant` other than `--tenant`.
- Release 2's history is kept per tenant: `data/history/<tenant>/<command>/…`. The Cost Explorer
  cache stays keyed by management account, since it holds the cloud's data.

## D-046

**Every node has a URN, in three hierarchies** (repo owner, 2026-10-30). A URN is `urn:tnt:<tenant>`
followed by `:<type>:<id>` for each level down to the node. Types:

| Hierarchy | Levels, top down |
|---|---|
| Business value | `tnt` Tenant › `bzu` BusinessUnit › `cct` CostCenter › `ont` OwnerTeam › `pdl` ProductLine › `cst` Customer |
| Project component | `tnt` Tenant › `prj` Project › `app` App › `env` Environment › `ftr` Feature › `fnc` Function |
| Cloud cost | `tnt` Tenant › `lzc` LZ or connection (one CSP, one billing currency) › `org` OU path › `acc` Account › `geo` Region or AZ › `svc` Service › `rsg` Resource or resource group › `sus` Usage type |

Cross-references: a Project must name a BusinessUnit, an App must name a CostCenter; an
Environment may name an OwnerTeam, a Feature a ProductLine, a Function a Customer. Example:
`urn:tnt:testtnt:prj:testprj:app:billing:env:prod`.

## D-047

**Taxonomy codes become URN ids** (repo owner, 2026-10-30; amends [D-015](#d-015) and the
WI-0104 Contracts).

- An id is lowercase `[a-z0-9]` words joined by single `-` (`billing`, `online-shop`). Codes
  such as `PRJ-SHOP` are replaced by ids such as `shop`.
- System nodes use the reserved ids `unalloc`, `unspec` and `invalid` (today's `*-UNALLOC`,
  `ENV-UNSPEC`, `APP-INVALID`). `validate` rejects them in the file.
- Names from the cloud become ids by the **slug rule**: lowercase, every run of characters
  outside `[a-z0-9]` becomes one `-`, trimmed at both ends. Account ids stay as digits.
- An OU is one `org` segment holding its slugged path from the root, joined by `/`
  (`org:workloads/checkout/prod`). The root itself is `org:root`.

## D-048

**Records keep their id fields and gain URN fields** (repo owner, 2026-10-30). The fields
`project`, `app`, `environment`, `business_unit`, `cost_center` and `lz` keep their names and now
hold ids. Each also gets a `<field>_urn` field, and the cloud levels get `ou_urn`, `account_urn`
and, on `cost`, `service_urn`.

## D-049

**Release 1 builds tenancy and URNs for the levels it already has** (repo owner, 2026-10-30).
These are `tnt`, `bzu`, `cct`, `prj`, `app`, `env`, `lzc`, `org`, `acc` and `svc`. OwnerTeam,
ProductLine, Customer, Feature, Function, Region, Resource and Usage type, with their
cross-references, come in Release 2 or later. The Release 1 tag waits for WI-0109.

## D-050

**A Claude Code implementer session** (repo owner, 2026-10-30; amends `AGENTS.md` §2, §4, §7 and
§9). When Antigravity and Cursor can't take work, the planner may start, on the repo owner's
go-ahead, a separate Claude Code session as an implementer. It follows Part C like any
implementer, logs as `claude-impl`, never edits planning files and never reviews.

- **GitHub users.** The implementer works as `chaninsai`, and the planner should work as
  `PopGreenTh`. A Claude session posts as the GitHub user its claude.ai account is connected
  to. Today the planner's account is connected to `chaninsai` too, so its reviews are still
  posted as `chaninsai` until the planner runs from an account connected to `PopGreenTh`.
- **No one reviews their own work** still holds: the planner session reviews, the implementer
  session builds.

## D-051

**Account join time now; OU and change times from history later** (repo owner, 2026-10-31;
amends the WI-0102 Contracts). The repo owner asked for created and updated datetimes on `ou`
and `account` records. AWS Organizations gives an account's `JoinedTimestamp` and
`JoinedMethod` in the `ListAccountsForParent` response that `aws-accounts` already reads. It
gives no timestamp for an OU, and no last-updated time for either.

- **Release 1:** every `account` record gets `joined_at` (RFC 3339 UTC, seconds:
  `2021-04-12T03:15:27Z`) and `joined_method` (`CREATED` or `INVITED`, as AWS gives it). For a
  `CREATED` account, `joined_at` is when the account was created. These need no extra call or
  permission. They are optional strings in `record/schema`, so older account files and the
  reference cases stay valid; `aws-accounts` always writes them. Specified as WO-0102-B, and
  the Release 1 tag waits for it.
- **Release 2:** `ou` and `account` records get `first_seen` and `last_changed`, worked out by
  OpenXOps from its own history store (WI-0201), not from AWS. Which fields count as a change
  is decided when WI-0201 is grilled.
- **Not done:** no CloudTrail lookups (90 days only, an extra permission, slow), and no
  `collected_at` run time on records.

## D-052

**One LZ per tenant** (repo owner, 2026-10-31; amends [D-015](#d-015) and the WI-0104
Contracts). A tenant's taxonomy has exactly one entry under `lzs`; `validate` rejects any other
count with `taxonomy-lz-count` (error). With `--taxonomy`, `--lz` becomes optional on
`aws-accounts` and `aws-cost`: the LZ is the taxonomy's one LZ, and a `--lz` that names another
code is an error. The key stays `lzs`, a list, so files keep their shape.

## D-053

**The slug rule splits CamelCase** (repo owner, 2026-10-31; amends [D-047](#d-047)). Before the
D-047 slug rule runs, a word break is put:

- between a lowercase letter or a digit and the uppercase letter after it (`SharedServices` →
  `shared-services`, `NonProd` → `non-prod`, `Ec2Prod` → `ec2-prod`);
- between two uppercase letters when the second is followed by a lowercase letter
  (`AWSConfig` → `aws-config`, `AmazonEC2` → `amazon-ec2`).

A letter followed by a digit is not split (`Hub2` → `hub2`). The rule applies to every slug: OU
names and services alike. Names that are already lowercase are unchanged (`Spoke-SIT` →
`spoke-sit`).

## D-054

**The cloud tree is its own command, and a report renders it as YAML** (repo owner,
2026-10-31). As FOCUS is read and then converted into usable cost, `xops sense aws-accounts`
stays raw and a second command, `xops enrich lz-tree`, turns its `ou` and `account` records
into the tenant's cloud tree. It writes one flat `node` record per node: the LZ, every OU and
every account, each with its URN and its parent's URN. `xops report tree` writes those records
as a nested YAML file that people can read (D-006: only Report writes other formats). `map`
keeps building its own URNs with `record/urn`; it doesn't read the tree.

## Q-009

**Two OUs whose names slug to the same id would share one URN** (raised by the planner,
2026-10-31; parked by the repo owner to revise later). **Closed by [D-059](#d-059)** (2026-11-03): a shared URN is an error. `ou-path-ambiguous` catches only identical
sibling names, not `Hub-SIT` next to `Hub SIT`. A finding such as `ou-urn-collision` in
`lz-tree` is one option. The repo owner's real Organization has no collision today.

## D-055

**Account nodes carry their join time** (repo owner, 2026-11-01; amends [D-054](#d-054) and the
WI-0110 Contracts). Reviewing the real tree, the repo owner asked that each account show its
name and join datetime. The `node` record gains `joined_at` and `joined_method`, copied from the
account's record (D-051), `""` on LZ and OU nodes and when the account record has none. The YAML
tree shows them on accounts and leaves them out when empty. Built in WO-0110-A before PR #71
merges, not as a new Work Order.

## D-056

**Every tree node has a code, a URN and a name; cloud nodes have a `ref_id`** (repo owner,
2026-11-02; amends [D-047](#d-047), [D-054](#d-054) and the WI-0109 and WI-0110 Contracts). The
repo owner restated the three hierarchies of [D-046](#d-046) with these rules for every node:

- **Code**: `^[A-Za-z0-9.+=@_-]{3,50}$`. The repo owner first gave `{3,30}` and widened it
  to 50 after seeing that real service names slug to 34–38 characters (`Amazon Elastic Compute
  Cloud - Compute`). It binds `--tenant`, the taxonomy's `tenant` and every taxonomy `code`.
  Codes that differ only in case are duplicates, because App tags already match codes in any
  case. Reserved ids match in any case too.
- **URN id**: the code lowercased (`PRJ_Shop` → `prj_shop`). Names from the cloud keep the slug
  rule ([D-053](#d-053)).
- **URN**: `^[a-z0-9.:+=@_/-]{11,250}$`.
- **Name**: every node has a non-empty `name`. The tenant has no node in Release 1, so its name
  waits for the tenant node.
- **Cloud nodes**: on the `node` record, `id` becomes `code` and `source_id` becomes `ref_id`,
  the id of the cloud resource the node stands for. The values don't change, except an OU's.
  An OU's `code` is the slug of its own name (`hub-sit`, `root`). Its full path stays in `path`,
  and its URN keeps the slugged path from the root, as before.
- **A cloud slug outside the code rule**, for example an OU named `IT`, is kept as it is, and
  `lz-tree` logs a warning naming the node. Recorded by the planner; the repo owner can change it.
- Release 1, as WO-0110-B; the Release 1 tag waits for it. The reference cases with codes
  shorter than 3 (`a`, `b`, `c`, `qa`) are renamed on `claude/cases-code`.

## D-057

**Commit `793fbf8` stays on `main`, specified after the fact** (repo owner, 2026-11-03). It went
to `main` without a Work Order, an issue or a PR, and its CI failed: a test reads the gitignored
`data/real/cvie-taxonomy.yaml`. It added a nested taxonomy layout, `alias` on every node, a
`taxonomy-duplicate-alias` finding and `xops report tree --format taxonomy`. Asked whether to
revert it, the repo owner kept it and asked for the spec to follow. This decision, D-058 to
D-061 and WI-0111 are that spec. Where the commit and the spec disagree, the spec wins.

- **Release 1 keeps `alias`**: optional on every node, unique among nodes of one type in the
  tenant, compared in any case, with `taxonomy-duplicate-alias` (error).
- **Read but not used in Release 1**: `owner_teams`, `ref_urn_ont`, an LZ's `ref_urn_prjs` and
  an account's `contact`. The file may hold them; nothing is built from them. OwnerTeam stays a
  Release 2 level ([D-049](#d-049)).
- **`lz_conns`** is read as the LZ list, the nested name for `lzs`; a file holds one of the
  two keys, not both. The one-LZ rule ([D-052](#d-052)) applies to it. Recorded by the planner:
  the repo owner kept `lzs` as the key and asked that the nested file load, and it has no other
  list of LZs.
- **`xops report tree --format taxonomy`** stays as built, documented as it is, with no further
  work in Release 1.
- Codes allow 3–50 characters ([D-056](#d-056)), not the 3–30 that the commit's docs say.

## D-058

**URNs are built from codes; a URN written in the taxonomy must match** (repo owner,
2026-11-03). `record/urn` builds every URN from codes (D-046, D-056). A `urn` on a taxonomy
node, or a `ref_urn_*` reference, is a check, not a source: `validate` reports a written `urn`
that differs from the one built from the codes as `taxonomy-urn-mismatch` (error), and a
`ref_urn_*` that names no node in the file as `taxonomy-unknown-reference`. A node may leave
out its `urn`. In the repo owner's file, App `CVD-Spoke` has the URN `…:app:cvd-spk`, which is
an error.

## D-059

**Cloud URNs use the OU's own code and the account's code** (repo owner, 2026-11-03; amends
[D-047](#d-047), [D-056](#d-056) and the WI-0109 and WI-0110 Contracts; closes
[Q-009](#q-009)).

- An OU is `org:<OU code>`, one segment, not its path from the root:
  `urn:tnt:cvd:lzc:cvd:org:hub-production`. The root stays `org:root`.
- An account is `<its OU's urn>:acc:<account code>`, not its account id:
  `…:org:finance:acc:cvd-fin-finops-sha`. The account id stays in `account_id` and `ref_id`.
- An OU's or account's code is its `code` in the taxonomy when the taxonomy lists it, else
  the slug of its name as discovered (D-053). Renaming an account in AWS therefore changes its
  URN unless the taxonomy gives it a code; the repo owner accepted that.
- **Two nodes with one URN are an error**: two OUs with one code in an LZ, or two accounts with
  one code in an OU. `validate` reports it for codes in the file (`taxonomy-duplicate-code`);
  `map` and `lz-tree` stop with an error that names both OU paths or both account ids. The fix
  is a distinct `code` in the taxonomy.
- `map` and `lz-tree` build these URNs with the same function, so they always agree.

## D-060

**The nested taxonomy replaces the flat one, before the Release 1 tag** (repo owner,
2026-11-03; amends the WI-0104 Contracts). One layout, read by one loader in one package and
used by every command that reads a taxonomy. The flat reader is removed. The planner converts
the demo taxonomy and every reference case. The Release 1 tag waits for WI-0111, so Release 2's
history starts on the URNs it keeps.

## D-061

**How the nested taxonomy maps accounts** (repo owner, 2026-11-03; amends D-015 as written in
the WI-0104 Contracts).

- **An OU's apps** (`ref_urn_apps`): one App maps the OU's accounts to it, as an `ou_links`
  App did. Several Apps make every account under that OU shared between them, as a multi-App
  account entry does, unless the account's own `ref_urn_env` names one App.
- **Apps on any OU**: an App on an OU with no child OUs applies; `app-on-leaf-ou` is dropped.
  The deepest OU on the account's chain with an App still wins.
- **No guessing**: an OU gets an Environment only from its own `ref_urn_env`, and an account
  only from its own. Otherwise the LZ and global defaults apply, then `unspec`. The build's
  match of Environment names inside OU names goes.
- **Discovery wins**: a taxonomy account is matched to a discovered one by `ref_id`. When the
  discovered account sits under another OU than the file lists, its `ref_urn_env` still applies,
  its URN follows the discovered OU, and `map` writes `account-ou-mismatch` (warning, subject
  the account id) naming both OUs.

## D-062

**Release 3 is monthly forecast and plan vs actual; Enforce moves to Release 4** (repo owner,
2026-11-03; amends [D-033](#d-033), whose rules now belong to Release 4). The repo owner's brief
asks for one monthly view per node that sets actual, a run-rate forecast, a manual forecast and
a plan side by side, so a FinOps analyst sees variance by BusinessUnit, CostCenter, Project, App,
Environment, account, service category and service. The brief decided:

- **Plan** is both a budget and planned changes (new projects, ramp-ups).
- **Run-rate forecast** is the average daily cost × the days in the month, with the planned
  changes added on top. The open month uses the days elapsed, the rule `trend` uses
  ([D-035](#d-035)).
- **Nodes** for comparison include the account level and the service level.
- **Service category, Project, App, BusinessUnit and CostCenter** come from the taxonomy, not
  from FOCUS.
- **Directus** holds the plan and manual forecast lines: one row per month, nodes as URNs, and a
  `tenant` column. A new Sense command reads them, read-only. Directus offers only valid URNs
  from a lookup, and filters by tenant on the server. FinOps computes the run-rate forecast
  itself.
- Nothing is written back to any cloud or to Directus. `--tenant`, flat records, `--mock` and the
  5-file limit apply as everywhere.

## D-063

**`cost` stays actuals; forecast and plan are their own kinds** (repo owner, 2026-11-03). `share`
checks totals against Cost Explorer's and `trend` keeps metrics apart, so `cost` holds actuals
only.

- **`forecast`**: one record per month and node, with `source` `runrate` (computed by FinOps
  from actuals) or `manual` (from Directus).
- **`plan`**: one record per month and node, from Directus.
- Both carry the brief's line fields: `tenant`, `month_start` (`2026-11-01`), `period`
  (`2026-11`), the URN columns, `service_category`, `service`, `currency`, `metric` (the cost
  metric, as on `cost`), `amount` (the month), `daily_cost` (`amount` ÷ `days_in_month`) and
  `days_in_month`.
- Reports and variance compare `cost` with `forecast` and `plan` by period and node.
- **New projects** are planned with one Directus row per month from their go-live month (M+0 or
  M+1); nothing is generated from a go-live date or a ramp.

## D-064

**The cloud tree gains `sct`, the service category** (repo owner, 2026-11-03; amends
[D-046](#d-046)). The cloud cost hierarchy becomes:

`tnt` › `lzc` › `org` › `acc` › `geo` › `sct` › `svc` › `rsg` › `sus`

- `sct` is the service category (`compute`), from a new tenant-level `service_categories` list
  in the taxonomy: `{ code: compute, name: Compute, services: [...] }`, naming the services as the
  source spells them. A service in no category is `sct:other`, with a warning finding.
- A cost record without a region (`aws-cost` has none; FOCUS does) is under `geo:global`.
- `service_urn` becomes `<account_urn>:geo:<region or global>:sct:<category>:svc:<service slug>`
  **from Release 3**, together with the category mapping. Releases 1 and 2 keep
  `<account_urn>:svc:<service slug>`.

## D-065

**A forecast or plan line names one node; variance uses the plan saved before the month**
(repo owner, 2026-11-03).

- A line names its deepest node, for example a new Project's `app_urn` with no account. The URN
  columns above that node are filled and checked against the taxonomy; those below are blank.
  Variance rolls actuals up to that node.
- Each read of Directus is kept with `--save` ([D-034](#d-034)). A closed month is compared with
  the last plan saved **before the month began**, so later edits in Directus don't rewrite it.

## D-066

**DD-02 is brought up to date before DD-03 is written** (repo owner, 2026-11-03). DD-02 was
written before tenants and URNs (D-045 to D-049), the code rules (D-056) and the nested
taxonomy (D-057 to D-061). The planner refreshes its Contracts and reference cases to them, and
then writes DD-03 for Release 3 on top.

## D-067

**`trend` and `impact` name nodes by URN** (repo owner, 2026-11-03; amends the WI-0203 and
WI-0204 Contracts, refreshed by [D-066](#d-066)).

- A trend node's `node` is its URN ([D-046](#d-046)), taken from the URN fields `map` writes on
  `cost` (`ou_urn`, `account_urn`, `project_urn`, `app_urn`, `environment_urn`). The levels below
  them are added as children: `geo:<region>` and `svc:<service>` in the cost hierarchy, and
  `ftr:<Feature tag>` in the project hierarchy, each slugged. History and `impact` match on it.
- The floor-factor file chooses nodes by **URN prefix**: an entry `{ urn: …, floor: …, factor: … }`
  applies to the node with that URN and every node under it. The most specific is the longest
  matching URN, chosen separately for floor and for factor.

## D-068

**`first_seen` and `last_changed` come from `aws-accounts`' own history** (repo owner,
2026-11-03; specifies the Release 2 part of [D-051](#d-051); amends [D-039](#d-039), which listed
the commands that take `--save`).

- `xops sense aws-accounts` takes `--save`, and `--from-history FILE`, an earlier saved run.
- With `--from-history`, each `ou` and `account` record gets `first_seen` and `last_changed`
  (RFC 3339 UTC, to the second). They carry over from the history record with the same id. They
  become this run's start for a node the history doesn't have, and `last_changed` becomes it
  when the node's **name** or **parent** (`parent_id`, so a move) differs from the history's.
- Status and email changes don't count. Without `--from-history`, both fields are `""`.

## Q-010

**Planner defaults in DD-03, to confirm** (planner, 2026-11-03). **Closed by [D-069](#d-069)** (2026-11-03): items 1, 2, 5 and 6 stand; items 3 and 4 changed. DD-03 needs these, and the brief
and D-062 to D-065 don't settle them:

1. **Directus:** a collection `finops_lines`, one row per month and node, with
   `line_type` `budget`, `change` or `forecast`. The URL and token come from
   `OPENXOPS_DIRECTUS_URL` and `OPENXOPS_DIRECTUS_TOKEN`, and the token is never logged. Requests
   are paged with `GET` only. `--from-file` reads a Directus JSON or CSV export. Service lines
   give `service_category` and `service` as codes, and `plan-lines` builds their URNs from the
   line's account (WI-0302).
2. **Plan vs planned change:** `plan` records carry `plan_type` `budget` or `change`. Only a
   `change` is added on top of the run rate, as its own `forecast` record with `basis`
   `planned_change`, at the node it names. Variance's `plan` sums both types (WI-0303,
   WI-0304).
3. **Run-rate base:** the open month's cost so far ÷ its days elapsed. With 0 days elapsed (the
   1st), the last closed month's daily cost. The forecast has one line per `service_urn` node
   over 12 months from the open month (WI-0303).
4. **Variance grading:** a closed month compares actual with plan; the open and later months
   compare the run rate with plan. Gaps are in money and in percent of plan. The leading gap is
   graded with `impact`'s floor-factor file and levels, on `factor` = (plan + gap) ÷ plan, so
   with the default base factor 2 only an overrun of 100% or more is graded (WI-0304).
5. **Lookup export:** `xops report urn-lookup`, CSV by default or JSON, listing the business,
   project and service-category nodes from the taxonomy and the cloud nodes from `lz-tree`
   (WI-0305).
6. **Packages:** the new commands sit in subpackages (`finops/sense/planlines/`,
   `finops/analyze/forecast/`, `finops/analyze/variance/`, `xops/report/lookup/`), and the
   Directus client in a new top-level `directus/`, because the stage packages reach the 5-file
   limit in Release 2.


## D-069

**The DD-03 planner defaults, as the repo owner settled them** (repo owner, 2026-11-03; closes
[Q-010](#q-010)).

- **Items 1, 2, 5 and 6 stand as written** in Q-010:
  - the Directus collection, fields, environment variables, `GET` only, and the JSON or CSV
    export;
  - `plan_type` `budget` or `change`, with only a `change` added on top of the run rate;
  - `xops report urn-lookup`;
  - the subpackages and `directus/`.
- **Item 3, the run-rate base**, is `trend`'s baseline ([D-035](#d-035), WI-0203): the mean
  daily cost of the node's up to **3** most recent closed months in which it has cost. Recorded
  by the planner to make it complete:
  - a node with cost only in the open month uses its cost so far ÷ the days elapsed;
  - a node with no cost in the last closed month and none so far in the open month has stopped,
    so it gets no line, and `forecast-no-base` (info) names it.
- **Item 4, variance grading**, keeps `impact`'s floor and floor-factor file but has its own
  default base factor, **1.1**. Levels 1 to 4 fall at an overrun of 10%, 20%, 40% and 80% of
  plan, that is (`f` − 1) × 1, 2, 4 and 8 over plan. An overrun under 10%, a gap under plan, or a
  gap below the floor is level 0.

## D-070

**Cloud nodes keep the cloud's own name in `ref_name`** (repo owner, 2026-11-06; amends
[D-056](#d-056) and the WI-0110 and WI-0111 Contracts).

- **Where.** The `node` record gains `ref_name`. The taxonomy may give `ref_name` on `lzs`,
  `ou_paths` and `accounts`, and `xops report tree --format taxonomy` writes it into the
  scaffold, so the file shows the name the cloud uses next to the tenant's own `name`.
- **What `name` means.** A node's `name` is its taxonomy `name` when the taxonomy lists it, else
  the discovered name. `ref_name` is the taxonomy's `ref_name` when given, else the discovered
  name: an OU's or account's name in AWS Organizations, and for an LZ, its management account's
  name.
- **A mismatch.** When the taxonomy's `ref_name` and the discovered name are both set and
  differ (an account was renamed in AWS), **the taxonomy wins** and `map` and `lz-tree` write
  `ref-name-mismatch` (warning, subject the node's `ref_id`, message naming both). Codes and
  URNs don't change: an unlisted node's code is still the slug of its discovered name (D-059).
- **When.** Release 1, as WO-0111-D, before the tag, so the scaffold for the repo owner's real
  taxonomy already carries the cloud names.

## D-071

**The cloud URN and its id rule** (repo owner, 2026-12-15; amends [D-046](#d-046),
[D-056](#d-056), [D-059](#d-059) and [D-064](#d-064)). The full cloud URN is:

```text
urn:tnt:<tenant>:dom:<domain>:lzc:<lz>:org:<ou-path>:wkl:<workload-account>:geo:<geo>:cat:<service-category>:svc:<service-code>:grs:<group-resource>:usg:<usage-spec>
```

A record's URN stops at its deepest level. `geo`, `cat`, `grs` and `usg` are absent until the
Work Item that builds them. Business Value and Project Component URNs are unchanged.

- **Id rule.** Every segment of this URN matches `^[a-z0-9.+=@_/-]{3,30}$`. The colon is only
  the separator between a type and an id, and between levels. A segment that breaks the rule is
  `urn-id-invalid` (error): the command stops and names the level and the value.
- **URN rule.** A cloud URN matches `^[a-z0-9.:+=@_/-]{11,353}$`. 353 is ten ids of 30 characters
  plus the fixed text: `urn:tnt:` and nine `:typ:` markers whose types are three letters.
- **`dom`.** The taxonomy gains one `domain`, with `code` and `name`. Its code is the `dom` id.
  One landing zone per tenant still holds ([D-052](#d-052)), so the URN has one domain and one
  `lzc`.
- **`lzc`.** The landing-zone code. The CSP stays the node's `csp` field.
- **`org`.** The OU path. Each segment is slugged ([D-053](#d-053)), the segments join with `/`,
  and the leading `/` is dropped (`/Workload/Production` → `workload/production`). The root is
  `root`. The OU's taxonomy `code` stays the code; it is not the URN segment. This puts the path
  back into the URN.
- **`wkl`.** The account name and the account id, the account id kept whole.
  - Slug the name (D-053). `unknown` or an empty slug uses the account id alone when that id
    matches the id rule.
  - Otherwise use `<slug>-<account id>` when that matches the id rule.
  - When it is longer than 30, keep the whole account id and shorten the slug from the end so
    `<name>-<account id>` is 30 characters. A 12-digit id leaves 17 characters for the name.
    Trim a trailing `-` or `/` from the shortened name. An empty name leaves the account id.
  - The account id stays in `account_id` and `ref_id`.
  - `ProductionApp1` / `111222333444` → `production-app1-111222333444`. `StagingApp1` /
    `111222333445` → `staging-app1-111222333445`.
- **`geo`.** `<iso3166-2>-<zone>` when the row has a zone, otherwise `<iso3166-2>-<region>`,
  otherwise `global` when it has no region. The ISO 3166-2 code is lowercased. The taxonomy maps
  a cloud region or zone to that code. `SG-01` and `ap-southeast-1a` → `sg-01-ap-southeast-1a`.
  The zone name already carries the region, so the ISO code, the region and the zone are not
  three pieces in one id.
- **`cat`.** The service-category code. The type is `cat`.
- **`svc`.** A service code from the taxonomy. The billing name stays the `name`. The taxonomy
  lists `services` as `{ code, name }`, matched on `name` as the cost source spells it. A slug
  of that name is the id only when the slug matches the id rule. `Amazon Elastic Compute Cloud -
  Compute` slugs to 36 characters, so its code is a short id such as `ec2`.
- **`grs`.** Optional. One group and one resource name, each slugged, joined with `/` when both
  are present (`backend/ec2-prd-app1`). The cloud resource id (`i-…`, `vol-…`) stays in `ref_id`.
- **`usg`.** Optional. The usage type, then `-` and a specification when the result still matches
  the id rule (`boxusage.linux-c6i.xlarge`). Amount, unit and rate stay on the cost record.
- **One URN each.** Two nodes with one URN remain an error (D-059).
- **When.** [WO-0206-A](DD-02-r2-finops-history-trend/WI-0206-Cloud-Urn.md), before any `--save`
  ([WO-0201-A](DD-02-r2-finops-history-trend/WI-0201-History.md)), so history stores these URNs.
  Release 1's merged commands keep the D-056 and D-059 URNs until that Work Order.

The sketch's production EC2 line is:

```text
urn:tnt:cloudinfra:dom:cloudinfra:lzc:nsap:org:workload/production:wkl:production-app1-111222333444:geo:sg-01-ap-southeast-1a:cat:compute:svc:ec2:grs:backend/ec2-prd-app1:usg:boxusage.linux
```

## D-072

**Actuals only; Cloudtinuum's Business tree and estate URN** (repo owner, 2026-12-17, in the
Cloudtinuum planning session: "change openxops to match", "openxops will work on actual not
plan and billing", "revise openxops", then "Yes"; recorded in Cloudtinuum-Plan
[D-094](https://github.com/chaninsai/Cloudtinuum-Plan/blob/main/planning/decisions/D-094.md)).
Amends [D-049](#d-049), [D-056](#d-056), [D-057](#d-057) to [D-061](#d-061) and
[D-071](#d-071); withdraws the plan half of Release 3 ([D-062](#d-062) to [D-065](#d-065),
[D-069](#d-069)). Open details are [Q-011](#q-011).

- **Actuals only.** OpenXOps senses, enriches, analyzes and reports actual cost and inventory.
  Plan, budget, forecast, variance against plan, prices and billing belong to Cloudtinuum.
  Withdrawn, closed unbuilt: WO-0302-A (plan lines), WO-0303-A (forecast), WO-0304-A and -B
  (variance). Release 3 keeps WO-0301-A (service categories and the full cost URN) and
  WO-0305-A (URN lookup), both rewritten to this decision before dispatch. `analyze trend`
  and `impact` (Release 2) compare actual months and stay.
- **Files only.** Cloudtinuum imports OpenXOps's JSON Lines. OpenXOps never calls Cloudtinuum,
  holds none of its data, and has no Directus input. Cloudtinuum's first import is
  `xops sense aws-accounts` (account id, name, OU path, `joined_at`).
- **One Business tree.** The taxonomy becomes one chain: BusinessUnit › Project › CostCenter ›
  App › OwnerTeam › Environment. `owner_teams` under cost centers, an App's `ref_urn_cct` and an
  Environment's `ref_urn_ont` go. An OwnerTeam is a team: `code`, `name`, optional
  `contact_email` (a team mailbox, never a person's). One OwnerTeam `code` under several Apps is
  one team; its `name` and `contact_email` must match. Codes are 3–30 characters (amends
  D-056's 3–50).
- **Estate URN (replaces D-071's grammar).** The cloud URN is Cloudtinuum's estate URN without
  the billing month:

  ```text
  urn:tnt:<tenant>:lzc:<csp>:org:<last-ou>:wkl:<account-label>:geo:<iso>:cat:<category>:svc:<service>:grs:<group>/<resource>:usg:<usage>
  ```

  - No `dom` segment; the domain stays a field on the node.
  - `lzc` is Cloudtinuum's landing-zone code: `<csp>-<lz code>` (`aws-nsap`), or the bare CSP
    (`aws`) for a tenant whose landing zone has no code (corrected by [D-073](#d-073)).
  - `org` is the last OU segment, slugged (D-053); the full path stays in a field. The root is
    `root`.
  - `wkl` is the account label: the account's taxonomy `code`, lowercased, else the slugged
    account name, else the account id. The account id stays in `account_id` and `ref_id`.
    Two accounts with one label under one OU are `urn-id-invalid` (error), naming both ids.
  - `geo` is the ISO 3166-2 code from Cloudtinuum's region table (`ap-southeast-1` →
    `sg-01`); `<iso>/<zone suffix>` (`sg-01/1a`) only for an account split by zone; `global`
    for rows with no region.
  - `cat`, `svc`, `grs` (`<group>/<resource>`) and `usg` take the values Cloudtinuum's import
    gives the same row.
  - Cloudtinuum's billing URN for the same resource is this URN with `bill:<YYYY-MM>:` after
    the tenant.
- **When.** Before any history is saved: WO-0206-A is rewritten to this grammar and the single
  chain gets its own Work Order before WO-0201-A. Release 1 is tagged as built, on the old
  taxonomy and URNs.

The sketch's production EC2 line becomes:

```text
urn:tnt:cloudinfra:lzc:aws-nsap:org:production:wkl:productionapp1:geo:sg-01/1a:cat:compute:svc:ec2:grs:backend/prdapp1:usg:boxusage.c6i.xlarge.linux
```

## Q-011

**D-072's open details** (planner, 2026-12-17). Leanings in brackets. **Closed by [D-073](#d-073)** (repo owner, 2026-12-18: "Accept the leanings").

1. **Business tree URN.** The Business Value and Project Component URNs become one. [One chain
   with the existing tags: `urn:tnt:<t>:bzu:<bu>:prj:<p>:cct:<cc>:app:<a>:ont:<team>:env:<e>`.
   A cost record's `env_urn` is that URN; `bu_urn` and the rest are its prefixes.]
2. **Zone split.** [An account in the taxonomy carries `zone_split: true` to file its rows by
   zone; otherwise the zone stays on the record.]
3. **Region table.** [`templates/geo-regions.yaml`, region → ISO code, copied from
   Cloudtinuum's `geo_regions` migration; a region missing from it is `geo-unmapped` (error),
   naming it. Cloudtinuum's table stays the source.]
4. **`usg` and `grs` values.** [Pinned by one shared reference case: the sketch's EC2 row, its
   cost-file fields, and the URN both tools give it. Cloudtinuum's planner writes it; both
   repos copy it byte for byte.]
5. **Work Orders.** [WO-0206-A rewritten (estate URN to `wkl`, plus `svc`); a new WO-0206-B
   for the single-chain taxonomy and the Business tree URN, after WO-0206-A and before
   WO-0201-A; WO-0301-A rewritten for `geo`, `cat`, `grs`, `usg`.]

## D-073

**D-072's details: one Business tree URN, zone split, region table, a shared URN case, and the
Work Orders** (repo owner, 2026-12-18: "Accept the leanings" on [Q-011](#q-011)). Corrects D-072's
`lzc`.

- **Business tree URN.** The Business Value and Project Component URNs become one chain with the
  existing tags: `urn:tnt:<t>:bzu:<bu>:prj:<project>:cct:<cc>:app:<app>:ont:<team>:env:<env>`.
  A `cost` record's `env_urn` is that URN; `bu_urn`, `project_urn`, `cc_urn`, `app_urn` and
  `team_urn` are its prefixes. `UNALLOC` keeps its D-021 meaning at whichever level it stops.
- **`lzc` corrected.** D-072 said "the CSP". Cloudtinuum codes a landing zone `<csp>-<suffix>`
  (its D-071 §2), so `lzc` is `<csp>-<lz code>` (`aws-nsap`), or the bare CSP when the
  taxonomy's landing zone has no code. The CSP stays the node's `csp` field.
- **Zone split.** An account carries `zone_split: true` in the taxonomy to file its rows under
  `<iso>/<zone suffix>`; otherwise the zone stays on the record as `availability_zone`.
- **Region table.** `templates/geo-regions.yaml` (`csp`, `region`, `geo_code`, `name`), copied from
  Cloudtinuum's `geo_regions` migration, which stays the source. A row whose region is missing is
  `geo-unmapped` (error), naming the region; a row with no region is `global`.
- **`grs` and `usg` values** follow Cloudtinuum's import rules, pinned by one shared case,
  `record/urn/testdata/cases/estate-urn-01.yaml`, written by Cloudtinuum's planner and copied
  byte for byte (Cloudtinuum-Plan `planning/reference/shared-cases/`). `grs` and `usg` need a
  resource-level source (FOCUS, Release 2); Cost Explorer rows stop at `svc`.
- **Work Orders.** WO-0206-A (estate URN to `svc`) as rewritten; a new WO-0206-B (the single
  chain, OwnerTeam as a team, 30-character codes, the Business tree URN, `zone_split`, the region
  table) after WO-0206-A and before WO-0201-A; WO-0301-A rewritten for `geo` from the region
  table, `cat` and `svc`. `grs` and `usg` get their own Work Order once FOCUS lands.

## D-074

**Licence: free for anyone's own use, never a commercial product or service, and Cloudtinuum
supported** (repo owner, 2026-12-21: "OXO will be any run for their purpose but still keeps to
support Cloudtinuum and cannot be used as commercial part", then "accept the leanings"). Amends
[D-023](#d-023); supersedes [D-024](#d-024)'s choice of licence. D-072's "actuals only, files
only" boundary with Cloudtinuum is unchanged.

- **Own use is free, for anyone.** A person or a company may run OpenXOps on its own clouds, for
  its own purposes, at no charge. That includes a company running it internally to manage its
  own cost.
- **No commercial use by others.** Nobody may, without the licensor's written permission:
  sell OpenXOps, embed it in a paid product, offer it as a hosted or managed service, or run it
  for a fee on someone else's clouds in competition with what the licensor provides using it
  (Cloudtinuum's managed cloud operations and billing).
- **No conversion to an open licence.** D-024's two-year change to Apache 2.0 is dropped: it
  would make every version over two years old free for commercial use, which this rule forbids.
- **The licence is PolyForm Shield 1.0.0** (`PolyForm-Shield-1.0.0`), published text unchanged.
  Any purpose is permitted except providing a product, goods or services, that competes with
  OpenXOps or with any product the licensor or the licensor's affiliates provide using it; it
  has no change date. The one gap from the rule above: paid work for someone else that competes
  with nothing the licensor offers is allowed. A narrower custom licence is not written, because
  an unpublished licence text needs a lawyer.
- **Cloudtinuum.** The licensor, **Chanin Sainumkheaw**, is not bound by the licence and uses
  OpenXOps for Cloudtinuum freely. If Cloudtinuum is run by a company, the licensor gives that
  company a written commercial licence; it is noted in Cloudtinuum-Plan, not here. OpenXOps
  keeps supporting Cloudtinuum through the files of D-072.
- **Binding only once published.** The repo owner adds `LICENSE` with the PolyForm Shield 1.0.0
  text and the required notice `Required Notice: Copyright 2026 Chanin Sainumkheaw
  (https://github.com/PopGreenTh/OpenXOps)` and the line `Licensor Line of Business: Cloudtinuum
  managed cloud operations, FinOps and billing services`, and changes the README's licence line to: free for
  your own use; no commercial product, hosted service or paid use for others without the
  licensor's permission. Until `LICENSE` is in the public repository, the code is all rights
  reserved.
- **Line of Business line** (repo owner, 2026-12-21: "Keep it and amend D-074"). The licence's
  *Discontinued Products* clause lets anyone compete with a product the licensor has stopped
  providing, unless `LICENSE` names that line of business. Naming Cloudtinuum's line keeps the ban
  on competing with Cloudtinuum even if Cloudtinuum pauses. It names Cloudtinuum publicly.
- **Contributions.** The CLA of D-023 and D-024 stands: no outside contribution is merged without
  one. Dependencies stay under licences that allow this use (MIT, BSD, Apache 2.0 and the like).
- This is the planner's recording of the owner's rule, not legal advice; the owner may have a
  lawyer read it before `LICENSE` is added.

## D-075

**Category and service are one estate-URN segment, `csc:<short category>/<svc>`** (repo owner,
2026-12-21: "we combine cat and svc together as csc:<cat>/<svc>", then "`<cat>` is short
category"). Supersedes the separate `cat` and `svc` segments of [D-072](#d-072) and
[D-073](#d-073). The other estate-URN segments are unchanged.

The cloud URN is:

```text
urn:tnt:<tenant>:lzc:<csp[-lz-code]>:org:<last-ou>:wkl:<account-label>:geo:<iso>:csc:<short-category>/<svc>:grs:<group>/<resource>:usg:<usage>
```

Cloudtinuum's billing URN for the same resource stays this URN with `bill:<YYYY-MM>:` after the
tenant.

Example, the D-072 production EC2 line:

```text
urn:tnt:cloudinfra:lzc:aws-nsap:org:production:wkl:productionapp1:geo:sg-01/1a:csc:compute/ec2:grs:backend/prdapp1:usg:boxusage.c6i.xlarge.linux
```

- **`csc`.** One segment. Its id is `<short category>/<service>`. The short category is the
  category's taxonomy `code` (`compute`), not its display `name` (`Compute`). The service is the
  service `code` (`ec2`). There is no separate `cat` segment and no separate `svc` segment. A
  slash inside the id is already legal under the id rule `^[a-z0-9.+=@_/-]{3,30}$`.
- **Length.** The short category is still a code under that id rule, so it may be up to 30
  characters, and the service code may be up to 30. `<short category>/<svc>` can therefore be up
  to 61. The whole `csc` id must still match the id rule. A `csc` id longer than 30, shorter
  than 3, or otherwise outside the rule is `urn-id-invalid` (error): the command stops and names
  the level and the value. The id is not cut and not hashed.
- **`service_urn`.** When the service level is written, `service_urn` ends in
  `:csc:<short category>/<service>`. `service_category_urn` is no longer a cloud URN prefix: the
  short category is inside `csc`, not a parent segment.
- **When it is written.** `csc` needs both the category and the service. WO-0206-A does not write
  `geo` or a category, so it stops the cost URN at `wkl`. WO-0301-A writes `geo` and `csc`.
  `grs` and `usg` stay with their later Work Order. Cost Explorer rows stop at `wkl` until
  WO-0301-A.
- **Shared case.** `record/urn/testdata/cases/estate-urn-01.yaml` is copied byte for byte from
  Cloudtinuum and is not edited here. Its expected URNs still have `:cat:compute:svc:ec2`. A new
  shared copy must use `:csc:compute/ec2` before that case can pin this grammar.
- **Work Orders.** WO-0206-A's Done-when lines that name `:svc:ec2` change: the account URN still
  ends at `:wkl:productionapp1`, and the service segment is not this Work Order's. WO-0301-A's
  Done-when changes from `:cat:<category>:svc:<service>` to `:csc:<short category>/<service>`.
