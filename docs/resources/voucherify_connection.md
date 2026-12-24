---
page_title: "polytomic_voucherify_connection Resource - terraform-provider-polytomic"
subcategory: "Connections"
description: |-
  Voucherify Connection
---

# polytomic_voucherify_connection (Resource)

Voucherify Connection

For detailed configuration guidance, see the [Voucherify connection guide](https://apidocs.polytomic.com/guides/configuring-your-connections/connections/voucherify).

## Example Usage

```terraform
resource "polytomic_voucherify_connection" "voucherify" {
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

- `id` (String) Voucherify Connection identifier.

<a id="nestedatt--configuration"></a>
### Nested Schema for `configuration`

#### Required

- `application_id` (String) Application ID
- `region` (String) Valid values: <code>na</code> (North America), <code>eu</code> (Europe), <code>asia</code> (Asia). Default: <code>na</code>.
- `secret_key` (String, Sensitive) Application secret key

#### Optional

- `management_id` (String) Management API ID
- `management_token` (String, Sensitive) Management API token
- `ratelimit_rpm` (Number) Maximum requests per minute

    The maximum number of Voucherify API requests per minute Polytomic should make. When omitted, it is set to 70% of the project's limit, or 50 if that limit cannot be read.


