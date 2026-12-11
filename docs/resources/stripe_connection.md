---
page_title: "polytomic_stripe_connection Resource - terraform-provider-polytomic"
subcategory: "Connections"
description: |-
  Stripe Connection
---

# polytomic_stripe_connection (Resource)

Stripe Connection

For detailed configuration guidance, see the [Stripe connection guide](https://apidocs.polytomic.com/guides/configuring-your-connections/connections/stripe).

## Example Usage

```terraform
resource "polytomic_stripe_connection" "stripe" {
  name = "example"
  configuration = {
    api_key = "secret"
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

- `id` (String) Stripe Connection identifier.

<a id="nestedatt--configuration"></a>
### Nested Schema for `configuration`

#### Required

- `api_key` (String, Sensitive) Secret API key

#### Optional

- `enable_bulk_ingestion` (Boolean) Enable incremental updates for bulk syncs

    Enable incremental updates for eligible Stripe objects in new and existing bulk syncs on this connection. Disabled by default. Default: <code>false</code>.
- `use_v2_objects` (Boolean) Use v2 objects

    Use Stripe API v2 instead of v1 for supported bulk source schemas, currently Accounts. Available fields and account coverage differ from v1, which may affect existing bulk syncs. Disabled by default. Default: <code>false</code>.


