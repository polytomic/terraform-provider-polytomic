---
page_title: "polytomic_awsathena_connection Resource - terraform-provider-polytomic"
subcategory: "Connections"
description: |-
  AWS Athena Connection
---

# polytomic_awsathena_connection (Resource)

AWS Athena Connection

For detailed configuration guidance, see the [AWS Athena connection guide](https://apidocs.polytomic.com/guides/configuring-your-connections/connections/awsathena).

## Example Usage

```terraform
resource "polytomic_awsathena_connection" "awsathena" {
  name = "example"
  configuration = {
    access_id         = "AKIAIOSFODNN7EXAMPLE"
    auth_mode         = "access_key_and_secret"
    outputbucket      = "s3://polytomic-athena-results/customer-dataset"
    region            = "us-east-1"
    secret_access_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
  }
}
```

## Schema

### Required

- `name` (String)
- `configuration` (Attributes) See [below for nested schema](#nestedatt--configuration).

### Optional

- `organization` (String) Organization ID.
- `force_destroy` (Boolean) Indicates whether dependent models, syncs, and bulk syncs should be
cascade-deleted when this connection is destroyed.

    This only deletes other resources when the connection is destroyed, not when
setting this parameter to `true`. Once this parameter is set to `true`, there
must be a successful `terraform apply` run before a destroy is required to
update this value in the resource state. Without a successful `terraform apply`
after this parameter is set, this flag will have no effect. If setting this
field in the same operation that would require replacing the connection or
destroying the connection, this flag will not work. Additionally when importing
a connection, a successful `terraform apply` is required to set this value in
state before it will take effect on a destroy operation.

### Read-Only

- `id` (String) AWS Athena Connection identifier.

<a id="nestedatt--configuration"></a>
### Nested Schema for `configuration`

#### Required

- `auth_mode` (String) Authentication method

    How to authenticate with AWS. Defaults to Access Key and Secret Valid values: <code>access_key_and_secret</code> (Access Key and Secret), <code>iam_role</code> (IAM role). Default: <code>access_key_and_secret</code>.
- `outputbucket` (String) AWS S3 output bucket

    A pre-existing bucket (folder optional) that AWS can use to store query results. ex: s3://polytomic-athena-results/customer-dataset
- `region` (String) AWS region

#### Optional

- `access_id` (String) AWS access key ID
- `external_id` (String) External ID

    External ID for the IAM role
- `iam_role_arn` (String) IAM role ARN
- `secret_access_key` (String, Sensitive) AWS secret access key
- `tags` (Map of String) Additional tags to apply during role assumption

#### Read-Only

- `aws_user` (String) User ARN


