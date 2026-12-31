---
page_title: "polytomic_appsflyer_data_locker_connection Resource - terraform-provider-polytomic"
subcategory: "Connections"
description: |-
  AppsFlyer Data Locker Connection
---

# polytomic_appsflyer_data_locker_connection (Resource)

AppsFlyer Data Locker Connection

For detailed configuration guidance, see the [AppsFlyer Data Locker connection guide](https://apidocs.polytomic.com/guides/configuring-your-connections/connections/appsflyer_data_locker).

## Example Usage

```terraform
resource "polytomic_appsflyer_data_locker_connection" "appsflyer_data_locker" {
  name = "example"
  configuration = {
    account_name          = "account"
    auth_mode             = "access_key_and_secret"
    aws_access_key_id     = "AKIAIOSFODNN7EXAMPLE"
    aws_secret_access_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
    bucket                = "my-bucket"
    cloud_bucket_type     = "s3"
    container_name        = "container"
    oauth_refresh_token   = "dasfdasz62px8lqeoakuea2ccl4rxm13i6tbyorxhu1i20kc8ruvksmzxq"
    s3_bucket_name        = "s3://polytomic/dataset"
    s3_bucket_region      = "us-east-1"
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

- `id` (String) AppsFlyer Data Locker Connection identifier.

<a id="nestedatt--configuration"></a>
### Nested Schema for `configuration`

#### Optional

- `access_key` (String, Sensitive) Access key

    Azure storage account access key or SAS token.
- `account_name` (String) Account name

    Azure storage account name.
- `auth_method` (String) Authentication method

    How to authenticate with Azure. Defaults to access_key. Valid values: <code>access_key</code> (Access key), <code>client_credentials</code> (Client credentials), <code>oauth</code> (OAuth). Default: <code>access_key</code>.
- `auth_mode` (String) Authentication method

    How to authenticate with AWS. Defaults to access_key_and_secret. Valid values: <code>access_key_and_secret</code> (Access Key and Secret), <code>iam_role</code> (IAM role). Default: <code>access_key_and_secret</code>.
- `aws_access_key_id` (String) AWS access key ID

    AWS access key ID with permission to list and read the bucket.
- `aws_secret_access_key` (String, Sensitive) AWS secret access key

    Secret for the AWS access key.
- `bucket` (String) Include the path to the folder that contains the t= report folders, for example my-bucket/data-locker.
- `client_id` (String) Client ID

    Azure client ID. Can be used with auth_method oauth to use custom oauth.
- `client_secret` (String, Sensitive) Client secret

    Azure client secret. Can be used with auth_method oauth to use custom oauth.
- `cloud_bucket_type` (String) Cloud bucket type

    Storage service that holds the Data Locker reports: s3 or gcs. Defaults to s3. Valid values: <code>s3</code> (Amazon S3), <code>gcs</code> (Google Cloud Storage). Default: <code>s3</code>.
- `container_name` (String) Container name

    Include the path to the folder that contains the t= report folders, for example my-container/data-locker.
- `iam_role_arn` (String) IAM role ARN

    ARN of the IAM role to assume when auth_mode is iam_role.
- `oauth_refresh_token` (String, Sensitive) Can be used with auth_method oauth to use custom oauth.
- `s3_bucket_name` (String) S3 bucket name

    Include the path to the folder that contains the t= report folders, for example s3://my-bucket/home-folder/data-locker.
- `s3_bucket_region` (String) S3 bucket region

    AWS region of the bucket.
- `service_account` (String, Sensitive) Service account key

    JSON service account key with permission to list and read objects in the bucket.
- `tenant_id` (String) Tenant ID

    Azure tenant ID, for client_credentials.

#### Read-Only

- `aws_user` (String) User ARN
- `client_email` (String) Service account identity
- `external_id` (String) External ID

    External ID for the IAM role
- `project_id` (String) Service account project ID


