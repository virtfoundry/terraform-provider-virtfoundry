---
page_title: "virtfoundry_service_offerings Data Source - virtfoundry"
subcategory: ""
description: |-
  Lists VirtFoundry service offerings (CPU/memory catalog).
---

# virtfoundry_service_offerings (Data Source)

Returns the platform service offering catalog for VM sizing.

## Example Usage

```hcl
data "virtfoundry_service_offerings" "catalog" {}

locals {
  # virtfoundry_vm.service_offering_id takes the UUID, not the name
  small_id = one([for o in data.virtfoundry_service_offerings.catalog.offerings : o.id if o.name == "small"])
}
```

## Argument Reference

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `tenant_id` | String | no | Tenant UUID. Defaults to provider `tenant_id`. |

## Attribute Reference

| Name | Description |
|------|-------------|
| `offerings` | List of objects with `id`, `name`, `cpu`, `memory_mi`. |
