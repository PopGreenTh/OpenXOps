# AWS setup

Use a read-only IAM policy on the management account (or a delegated administrator) that matches
what OpenXOps calls. Activate cost allocation tags and Cost Explorer history before monthly runs.

## IAM policy

The commands need exactly these actions (no write access):

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "OpenXOpsRelease1ReadOnly",
      "Effect": "Allow",
      "Action": [
        "ce:GetCostAndUsage",
        "organizations:DescribeOrganization",
        "organizations:ListRoots",
        "organizations:ListOrganizationalUnitsForParent",
        "organizations:ListAccountsForParent"
      ],
      "Resource": "*"
    }
  ]
}
```

- **Organizations** (`xops sense aws-accounts`, and `DescribeOrganization` when `--taxonomy` is used
  on cost): list the organization tree read-only.
- **Cost Explorer** (`finops sense aws-cost`): `ce:GetCostAndUsage` only.
- **FOCUS export** (`finops sense aws-focus`): `s3:ListBucket` on the export's bucket and `s3:GetObject`
  on its prefix, see [the FOCUS export](#the-focus-export).

Attach the policy to the role or user whose credentials you pass with `--profile` or the
default chain.

## The FOCUS export

`finops sense aws-focus` reads an AWS FOCUS export, which you create once; OpenXOps does not create it.
In **Billing and Cost Management → Data Exports**, create a standard data export of the FOCUS 1.0 table
as **Parquet** files, delivered to an S3 bucket you choose. AWS writes the files under
`<prefix>/<export name>/data/BILLING_PERIOD=YYYY-MM/`. Put the bucket and the `data/` folder in the LZ's
taxonomy entry:

```yaml
lzs:
  - code: main
    focus: { bucket: my-focus-bucket, prefix: exports/focus/my-export/data }
```

Grant the role that runs `aws-focus` these two actions on that bucket and prefix (no write access):

```json
{
  "Version": "2012-10-17",
  "Statement": [
    { "Sid": "OpenXOpsFocusList", "Effect": "Allow", "Action": "s3:ListBucket",
      "Resource": "arn:aws:s3:::my-focus-bucket",
      "Condition": { "StringLike": { "s3:prefix": "exports/focus/my-export/data/*" } } },
    { "Sid": "OpenXOpsFocusGet", "Effect": "Allow", "Action": "s3:GetObject",
      "Resource": "arn:aws:s3:::my-focus-bucket/exports/focus/my-export/data/*" }
  ]
}
```

The tag keys you use for App, Project and Feature appear in the export's `Tags` column when they are
active cost allocation tags (next section). A month the export has no files for is skipped.

## Cost allocation tags

In **Billing → Cost allocation tags**, activate the tag keys you use for App and Project (defaults
`App` and `Project`, or the keys in your taxonomy `tags` section). Untagged usage appears as empty
tag values in cost records.

## Cost Explorer history

Enable **Cost Explorer** and turn on multi-year data (at least **24 months** for monthly
granularity). If history is shorter than requested, `finops sense aws-cost` emits a
`cost-history-short` finding and returns what AWS provides.

## Credentials

Export credentials or use `~/.aws/credentials` with `AWS_PROFILE`. Region defaults to `us-east-1`
for Organizations; Cost Explorer is global but the SDK still uses the configured region.
