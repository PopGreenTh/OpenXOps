# Record kinds

Every line is one flat JSON object with a `kind` field and a `tenant` field. Schemas are enforced
on declared inputs (D-037). Every record a command reads that has `tenant` must equal its
`--tenant`, whatever the kind ([commands.md](commands.md)). Optional fields appear in output when a command sets them (for example `lz` with
`--taxonomy`).

## `ou`

Organizational unit in an AWS Organization.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `kind` | string | yes | Always `ou`. |
| `tenant` | string | yes | Tenant id, the `--tenant` of the command that wrote the record (D-045). |
| `csp` | string | yes | Cloud provider (`aws`). |
| `org_id` | string | yes | Organization ID. |
| `management_account` | string | yes | Management account ID. |
| `id` | string | yes | OU ID. |
| `name` | string | yes | Display name. |
| `parent_id` | string | yes | Parent OU ID (`""` for the root). |
| `path` | string | yes | Human path from root (`/Workloads/Checkout`). |
| `id_path` | string | yes | ID path from root. |
| `has_children` | bool | yes | Whether the OU has child OUs. |
| `lz` | string | no | The tenant's landing zone code, when `--taxonomy` is used (`--lz` defaults to it). |

## `account`

Member account in an AWS Organization.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `kind` | string | yes | Always `account`. |
| `tenant` | string | yes | Tenant id, the `--tenant` of the command that wrote the record (D-045). |
| `csp` | string | yes | Cloud provider (`aws`). |
| `org_id` | string | yes | Organization ID. |
| `management_account` | string | yes | Management account ID. |
| `id` | string | yes | Account ID. |
| `name` | string | yes | Account name. |
| `email` | string | yes | Root email. |
| `status` | string | yes | Account status (`ACTIVE`, …). |
| `parent_id` | string | yes | Parent OU ID. |
| `ou_path` | string | yes | Parent OU human path. |
| `ou_id_path` | string | yes | Parent OU ID path. |
| `joined_at` | string | no | When the account joined the organization: AWS `JoinedTimestamp` in RFC 3339 UTC, to the second (`2021-04-12T03:15:27Z`). It is the account's creation time only when `joined_method` is `CREATED`; for an `INVITED` account it is when the account accepted the invitation. `aws-accounts` always writes it, as `""` when AWS gives none. |
| `joined_method` | string | no | How the account joined: `CREATED` or `INVITED`, as AWS gives it. `aws-accounts` always writes it, as `""` when AWS gives none. |
| `lz` | string | no | The tenant's landing zone code, when `--taxonomy` is used (`--lz` defaults to it). |

## `project_tag_cost`

Project tag total from Cost Explorer (level 1).

| Field | Type | Required | Meaning |
|---|---|---|---|
| `kind` | string | yes | Always `project_tag_cost`. |
| `tenant` | string | yes | Tenant id, the `--tenant` of the command that wrote the record (D-045). |
| `csp` | string | yes | Cloud provider (`aws`). |
| `management_account` | string | yes | Management account ID. |
| `granularity` | string | yes | `monthly` or `daily`. |
| `period` | string | yes | Period key (`YYYY-MM` or `YYYY-MM-DD`). |
| `metric` | string | yes | Cost metric name. |
| `amount` | number | yes | Cost amount. |
| `currency` | string | yes | Currency code. |
| `estimated` | bool | yes | Whether Cost Explorer marked the value estimated. |
| `account_id` | string | yes | Linked account ID. |
| `project_tag` | string | yes | Project tag value (`""` = untagged). |
| `lz` | string | no | The tenant's landing zone code, when `--taxonomy` is used (`--lz` defaults to it). |
| `source` | string | no | `focus` when `xops sense focus-cost` wrote the record; not set by `aws-cost`. |

## `cost`

Service and App tag cost from Cost Explorer (level 2), or enriched after `map` / `share`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `kind` | string | yes | Always `cost`. |
| `tenant` | string | yes | Tenant id, the `--tenant` of the command that wrote the record (D-045). |
| `csp` | string | yes | Cloud provider (`aws`). |
| `management_account` | string | yes | Management account ID. |
| `granularity` | string | yes | `monthly` or `daily`. |
| `period` | string | yes | Period key. |
| `metric` | string | yes | Cost metric name. |
| `amount` | number | yes | Cost amount. |
| `currency` | string | yes | Currency code. |
| `estimated` | bool | yes | Estimated flag from Cost Explorer. |
| `account_id` | string | yes | Linked account ID. |
| `service` | string | yes | AWS service name. |
| `app_tag` | string | yes | App tag value on the row (`""` = untagged). |
| `region` | string | no | The cloud region (`us-east-1`), `""` when the row has none. Set by `xops sense focus-cost` from FOCUS `RegionId`; `aws-cost` does not set it. |
| `feature_tag` | string | no | The Feature tag value (`""` = none). Set by `xops sense focus-cost`. |
| `source` | string | no | `focus` when `xops sense focus-cost` wrote the record; not set by `aws-cost`. |
| `lz` | string | no | The tenant's landing zone code, when `--taxonomy` is used (`--lz` defaults to it). |
| `app` | string | no | Resolved App id after `map` / `share` (`unalloc`, or `invalid` for a tag that names no App the account serves). |
| `project` | string | no | Resolved Project code. |
| `environment` | string | no | Resolved Environment code. |
| `business_unit` | string | no | Business unit code. |
| `cost_center` | string | no | Cost center code. |
| `business_unit_urn` | string | no | URN of the Business unit, `urn:tnt:<tenant>:bzu:<id>`. `""` on a shared account's row until `share`. |
| `cost_center_urn` | string | no | URN of the Cost center, under the cost center's own Business unit: `urn:tnt:<tenant>:bzu:<id>:cct:<id>`. `""` on a shared account's row until `share`. |
| `project_urn` | string | no | URN of the Project, `urn:tnt:<tenant>:prj:<id>`. `""` on a shared account's row until `share`. |
| `app_urn` | string | no | URN of the App, `urn:tnt:<tenant>:prj:<id>:app:<id>`. `""` on a shared account's row until `share`. |
| `environment_urn` | string | no | URN of the Environment under its App, `…:app:<id>:env:<id>`. `""` on a shared account's row until `share`. |
| `lz_urn` | string | no | URN of the landing zone, `urn:tnt:<tenant>:dom:<domain>:lzc:<lz>` (D-071). |
| `ou_urn` | string | no | URN of the OU, `<lz_urn>:org:<path>`. The path is each segment slugged and joined with `/`, with no leading `/`; the root is `root`. An account missing from the inventory is `org:unknown`. |
| `account_urn` | string | no | URN of the account, `<ou_urn>:wkl:<slugged name>-<account id>`. The account id is kept whole. A name that makes the segment longer than 30 characters is shortened from the end. An account with no name uses the account id alone. |
| `service_urn` | string | no | URN of the service, `<account_urn>:svc:<service code>`. The code is the taxonomy service whose name is the billing service, or the slug of that name when the slug matches the id rule. |

## `allocation`

One row per account (and App) after `map`: who owns cost in that account.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `kind` | string | yes | Always `allocation`. |
| `tenant` | string | yes | Tenant id, the `--tenant` of the command that wrote the record (D-045). |
| `account_id` | string | yes | Account ID. |
| `account_name` | string | yes | Account name. |
| `lz` | string | yes | Landing zone code. |
| `ou_path` | string | yes | OU path for the account. |
| `project` | string | yes | Project code. |
| `app` | string | yes | App id (`unalloc` when no App rule matched). |
| `environment` | string | yes | Environment id (`unalloc`, or `unspec` when the account is known but no Environment rule matched). |
| `business_unit` | string | yes | Business unit code. |
| `cost_center` | string | yes | Cost center code. |
| `business_unit_urn` | string | yes | URN of the Business unit, `urn:tnt:<tenant>:bzu:<id>`. |
| `cost_center_urn` | string | yes | URN of the Cost center, under the cost center's own Business unit: `urn:tnt:<tenant>:bzu:<id>:cct:<id>`. |
| `project_urn` | string | yes | URN of the Project, `urn:tnt:<tenant>:prj:<id>`. |
| `app_urn` | string | yes | URN of the App, `urn:tnt:<tenant>:prj:<id>:app:<id>`. |
| `environment_urn` | string | yes | URN of the Environment under its App, `…:app:<id>:env:<id>`. |
| `lz_urn` | string | yes | URN of the landing zone, `urn:tnt:<tenant>:dom:<domain>:lzc:<lz>` (D-071). |
| `ou_urn` | string | yes | URN of the OU, `<lz_urn>:org:<path>`; the root is `root`. |
| `account_urn` | string | yes | URN of the account, `<ou_urn>:wkl:<slugged name>-<account id>`. |
| `app_rule` | string | yes | How App was resolved (rule name). |
| `environment_rule` | string | yes | How Environment was resolved. |
| `shared` | bool | yes | Whether the account is treated as shared. |

## `change`

Month-on-month mapping change from `finops analyze changes`.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `kind` | string | yes | Always `change`. |
| `tenant` | string | yes | Tenant id, the `--tenant` of the command that wrote the record (D-045). |
| `subject_type` | string | yes | `account` or `allocation`. |
| `subject` | string | yes | Subject identifier. |
| `change` | string | yes | Change type (`added`, `removed`, …). |
| `field` | string | yes | Field that changed. |
| `old` | string | yes | Previous value. |
| `new` | string | yes | New value. |
| `cost_moved` | number or null | yes | Cost affected when applicable. |
| `currency` | string | yes | Currency for `cost_moved`. |
| `period_from` | string | yes | Start period for the comparison. |
| `period_to` | string | yes | End period. |

## `node`

One node of the tenant's cloud tree, written by `xops enrich lz-tree` (D-054): the domain, the
landing zone, every OU and every account (D-071). Nodes are named by the same URNs `finops enrich
map` writes as `lz_urn`, `ou_urn` and `account_urn` ([taxonomy.md](taxonomy.md#urns-d-046)).
WO-0206-A is what makes the commands write these URNs. Until it merges, they write the Release 1
shapes: no `dom`, `org` as the OU code, and `acc` as the account code.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `kind` | string | yes | Always `node`. |
| `tenant` | string | yes | Tenant id, the `--tenant` of the command that wrote the record (D-045). |
| `csp` | string | yes | Cloud provider (`aws`): the LZ's, or the `ou` or `account` record's. |
| `type` | string | yes | The URN type of the level: `dom` (the domain), `lzc` (the LZ), `org` (an OU) or `wkl` (an account). |
| `urn` | string | yes | The node's URN: `urn:tnt:<tenant>:dom:<domain>`, `…:lzc:<lz>`, `…:org:<path>` or `<parent OU URN>:wkl:<slugged name>-<account id>`. A cloud URN matches `^[a-z0-9.:+=@_/-]{11,353}$`. Each segment matches `^[a-z0-9.+=@_/-]{3,30}$`. |
| `parent_urn` | string | yes | The parent's URN: `""` for the domain, the domain for the LZ, the LZ for the root OU, otherwise the parent OU. |
| `code` | string | yes | The domain code, the LZ code, the OU's taxonomy code, or the account's `wkl` id (`production-app1-111222333444`). It is never empty. The OU's URN uses its path, not this code. |
| `name` | string | yes | The tenant's name for the node: the LZ's taxonomy `name`; an OU's or account's taxonomy `name` when the taxonomy lists it, else the name the cloud gave (`Root` for a root with none) (D-070). |
| `ref_name` | string | yes | The name the cloud uses (D-070): the taxonomy's `ref_name` when it gives one, else the discovered name (for the LZ, its management account's name). `""` only when nothing is discovered and the taxonomy gives none. When the taxonomy's differs from the discovered name, the taxonomy's is kept and `ref-name-mismatch` is written. |
| `ref_id` | string | yes | The id of the cloud resource the node stands for: the LZ's management account, the AWS OU or root id (`ou-6ibz-…`, `r-6ibz`), or the account id. |
| `path` | string | yes | `""` for the LZ; the OU's `path`; the account's `ou_path`. |
| `status` | string | yes | The account's `status`; `""` for the LZ and OUs. |
| `joined_at` | string | yes | The account's `joined_at` (RFC 3339 UTC, [`account`](#account)), or `""` when the record has none; `""` for the LZ and OUs (D-055). |
| `joined_method` | string | yes | The account's `joined_method` (`CREATED` or `INVITED`), or `""` when the record has none; `""` for the LZ and OUs (D-055). |
| `alias` | string | no | Node alias if defined in the taxonomy. |

## `finding`

Validation or mapping issue emitted as a record (stdout); severity `error` makes `validate` exit 1.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `kind` | string | yes | Always `finding`. |
| `tenant` | string | yes | Tenant id, the `--tenant` of the command that wrote the record (D-045). |
| `severity` | string | yes | `error` or `warning`. |
| `code` | string | yes | Stable code (see [findings.md](findings.md)). |
| `subject` | string | yes | What the finding refers to. |
| `message` | string | yes | Human-readable detail. |
| `command` | string | yes | Command that emitted the finding. |

## `focus_file`

A FOCUS export file on disk (D-014, D-038). `finops sense aws-focus` writes one record per file it
cached for a month, and `xops sense focus-cost` reads the files they name.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `kind` | string | yes | Always `focus_file`. |
| `tenant` | string | yes | Tenant id, the `--tenant` of the command that wrote the record (D-045). |
| `csp` | string | yes | Cloud provider (`aws`). |
| `lz` | string | yes | The tenant's landing zone code. |
| `management_account` | string | yes | Management account ID the export belongs to. |
| `period` | string | yes | Month the file was fetched for, `YYYY-MM`. |
| `path` | string | yes | Local path of the file, ending `.parquet` or `.csv`. |
| `bytes` | number | yes | Size of the file in bytes. |
| `closed` | bool | yes | `true` when the month is complete, so its files are not fetched again. |
