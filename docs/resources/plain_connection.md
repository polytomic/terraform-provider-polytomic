---
page_title: "polytomic_plain_connection Resource - terraform-provider-polytomic"
subcategory: "Connections"
description: |-
  Plain Connection
---

# polytomic_plain_connection (Resource)

Plain Connection

For detailed configuration guidance, see the [Plain connection guide](https://apidocs.polytomic.com/guides/configuring-your-connections/connections/plain).

## Example Usage

```terraform
resource "polytomic_plain_connection" "plain" {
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

- `id` (String) Plain Connection identifier.

<a id="nestedatt--configuration"></a>
### Nested Schema for `configuration`

#### Required

- `api_key` (String, Sensitive) API key

    The API key for your Plain machine user.

#### Optional

- `enforce_api_limits` (Boolean) Enforce API limits

    If true, Polytomic applies the per-minute operation limit in minute_api_calls.
- `minute_api_calls` (Number) Per-minute call limit

    The maximum number of Plain operations Polytomic may send per minute across all syncs using this connection. Each top-level GraphQL query or mutation field, including aliases, counts as one operation. Connection setup and health checks are excluded.

#### Read-Only

- `workspace_public_name` (String) Workspace name


