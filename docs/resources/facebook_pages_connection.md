---
page_title: "polytomic_facebook_pages_connection Resource - terraform-provider-polytomic"
subcategory: "Connections"
description: |-
  Facebook Pages Connection
---

# polytomic_facebook_pages_connection (Resource)

Facebook Pages Connection

For detailed configuration guidance, see the [Facebook Pages connection guide](https://apidocs.polytomic.com/guides/configuring-your-connections/connections/facebook_pages).

## Example Usage

```terraform
resource "polytomic_facebook_pages_connection" "facebook_pages" {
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

- `id` (String) Facebook Pages Connection identifier.

<a id="nestedatt--configuration"></a>
### Nested Schema for `configuration`

#### Optional

- `access_token` (String, Sensitive) Access token

    A Facebook user or system-user access token with access to the selected Pages.
- `auth_method` (String) Authentication method

    The authentication method. Supplying an access token without a method selects token authentication. Valid values: <code>oauth</code> (OAuth), <code>token</code> (Token).
- `pages` (Attributes Set) The Facebook Pages to sync from this connection. See [below for nested schema](#nestedatt--configuration--pages).

#### Read-Only

- `user_name` (String) Connected as

    The Facebook user or business portfolio connected through OAuth.


<a id="nestedatt--configuration--pages"></a>
### Nested Schema for `configuration.pages`

#### Optional

- `label` (String)
- `value` (String)


