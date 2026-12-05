---
page_title: "polytomic_salesforce_marketing_cloud_connection Resource - terraform-provider-polytomic"
subcategory: "Connections"
description: |-
  Salesforce Marketing Cloud Connection
---

# polytomic_salesforce_marketing_cloud_connection (Resource)

Salesforce Marketing Cloud Connection

For detailed configuration guidance, see the [Salesforce Marketing Cloud connection guide](https://apidocs.polytomic.com/guides/configuring-your-connections/connections/salesforce_marketing_cloud).

## Example Usage

```terraform
resource "polytomic_salesforce_marketing_cloud_connection" "salesforce_marketing_cloud" {
  name = "example"
  configuration = {
    auth_base_uri = "https://mc-example.auth.marketingcloudapis.com/"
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

- `id` (String) Salesforce Marketing Cloud Connection identifier.

<a id="nestedatt--configuration"></a>
### Nested Schema for `configuration`

#### Required

- `auth_base_uri` (String) Authentication Base URI

    The tenant-specific HTTPS authentication base URI for Salesforce Marketing Cloud.
- `client_id` (String) Client ID

    The client ID for the server-to-server API integration.
- `client_secret` (String, Sensitive) Client secret

    The client secret for the server-to-server API integration.


