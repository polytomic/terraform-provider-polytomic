---
page_title: "polytomic_openrouter_connection Resource - terraform-provider-polytomic"
subcategory: "Connections"
description: |-
  OpenRouter Connection
---

# polytomic_openrouter_connection (Resource)

OpenRouter Connection

For detailed configuration guidance, see the [OpenRouter connection guide](https://apidocs.polytomic.com/guides/configuring-your-connections/connections/openrouter).

## Example Usage

```terraform
resource "polytomic_openrouter_connection" "openrouter" {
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

- `id` (String) OpenRouter Connection identifier.

<a id="nestedatt--configuration"></a>
### Nested Schema for `configuration`

#### Required

- `api_key` (String, Sensitive) API key

    The OpenRouter API key used to authenticate requests.

#### Optional

- `auto_add_workspaces` (Boolean) Automatically add new workspaces

    Whether workspaces created later are added automatically.
- `include_content` (Boolean) Include prompt and response content

    Whether prompt and response content is included in the exported traces. Default: <code>false</code>.
- `sampling_rate` (Number) Sampling rate

    Sampling rate between 0.0001 and 1, where 1 is 100%. Default: <code>1</code>.
- `workspaces` (Attributes Set) The OpenRouter workspaces to include. See [below for nested schema](#nestedatt--configuration--workspaces).


<a id="nestedatt--configuration--workspaces"></a>
### Nested Schema for `configuration.workspaces`

#### Optional

- `label` (String)
- `value` (String)


