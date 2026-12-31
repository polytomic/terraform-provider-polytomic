---
page_title: "polytomic_snapchat_ads_connection Resource - terraform-provider-polytomic"
subcategory: "Connections"
description: |-
  Snapchat Ads Connection
---

# polytomic_snapchat_ads_connection (Resource)

Snapchat Ads Connection

For detailed configuration guidance, see the [Snapchat Ads connection guide](https://apidocs.polytomic.com/guides/configuring-your-connections/connections/snapchat_ads).

## Example Usage

```terraform
resource "polytomic_snapchat_ads_connection" "snapchat_ads" {
  name = "example"
  configuration = {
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

- `id` (String) Snapchat Ads Connection identifier.

<a id="nestedatt--configuration"></a>
### Nested Schema for `configuration`

#### Optional

- `client_id` (String, Sensitive) Client ID
- `client_secret` (String, Sensitive) Client secret
- `conversions_token` (String, Sensitive) Conversions API token

    The organization’s long-lived Snapchat Conversions API token.
- `oauth_refresh_token` (String, Sensitive)
- `organizations` (Attributes Set) See [below for nested schema](#nestedatt--configuration--organizations).

#### Read-Only

- `connected_user` (String) Connected user


<a id="nestedatt--configuration--organizations"></a>
### Nested Schema for `configuration.organizations`

#### Optional

- `label` (String)
- `value` (String)


