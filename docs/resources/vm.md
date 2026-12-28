---
page_title: "virtfoundry_vm Resource - virtfoundry"
subcategory: ""
description: |-
  Manages a VirtFoundry virtual machine (KubeVirt).
---

# virtfoundry_vm (Resource)

Manages a virtual machine in a VirtFoundry tenant. VMs are backed by KubeVirt and support private networking and cloud-init SSH keys.

> **Linux guest auth:** Creating a Linux VM requires `ssh_key_id` (recommended) or an explicit `cloud_init_password` via the API. There is **no** default guest password (e.g. `ubuntu`). Omitting both returns HTTP 400.

## Example Usage

```hcl
data "virtfoundry_service_offerings" "catalog" {}

resource "tls_private_key" "web" {
  algorithm = "ED25519"
}

resource "virtfoundry_ssh_key" "web" {
  name       = "web-admin"
  public_key = tls_private_key.web.public_key_openssh
}

resource "virtfoundry_vm" "web" {
  name                = "web-01"
  display_name        = "Web server"
  template_id         = var.template_id
  service_offering_id = [for o in data.virtfoundry_service_offerings.catalog.offerings : o.id if o.name == "small"][0]
  ssh_key_id          = virtfoundry_ssh_key.web.id
  desired_state       = "running"
}
```

## Argument Reference

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `name` | String | yes | VM name (slug) within the tenant namespace. Forces replacement. |
| `display_name` | String | no | Human-readable name. Optional and computed: defaults to the VM name. |
| `template_id` | String | no | VM template UUID. Forces replacement. |
| `service_offering_id` | String | no | Service offering UUID. Names such as `small` are not accepted: look the UUID up with [`virtfoundry_service_offerings`](../data-sources/service_offerings.md). Forces replacement. |
| `public_ip` | Boolean | no | Attach shared public network (requires `security_group_ids`). Refused with HTTP 400 with operator reconcile (the default). |
| `network_ids` | List(String) | no | Private network UUIDs. Default VPC subnet is used when omitted. |
| `security_group_ids` | List(String) | no | Security group UUIDs. Required when `public_ip = true`. VirtFoundry does not enforce security groups on VM networks yet. With operator reconcile (the default), versions after 0.13 refuse them with HTTP 400; earlier versions ignore them. Removing the attribute from an existing VM keeps the VM (provider versions after 0.4.1; older ones recreate it). |
| `ssh_key_id` | String | no* | SSH key UUID for cloud-init. *Required for Linux unless the API receives `cloud_init_password` (not exposed as a provider attribute — prefer SSH keys). |
| `data_volume_id` | String | no | Extra data volume UUID. |
| `expose_ssh` | Boolean | no | Expose SSH via NodePort on the cluster, once the VM has an IP. If it fails when the VM is created (for example, the port is in use), the VM is kept, apply shows a warning and a later apply tries again. |
| `ssh_node_port` | Number | no | NodePort for SSH. Assigned by Kubernetes when omitted. Setting or changing it forces replacement. |
| `desired_state` | String | no | `running` or `stopped`. Default: `running`. Removing it from a stopped VM starts the VM. |
| `tenant_id` | String | no | Tenant UUID. Defaults to provider `tenant_id`. |

## Attribute Reference

| Name | Description |
|------|-------------|
| `id` | VM UUID. |
| `state` | Current power state (`running`, `stopped`, …). |
| `ip` | Primary IP address. |
| `cpu` | vCPU count. |
| `memory_mi` | Memory in MiB. |
| `ssh_node_port` | NodePort in use, also when it was assigned by Kubernetes. |
| `ssh_exposed` | Whether SSH NodePort exposure is active. |

## Failed creation

If a step after the creation fails (for example, the VM does not start in 15 minutes), the VM stays in the state as tainted and the next apply replaces it. To keep the VM, run `terraform untaint virtfoundry_vm.web` before the next apply.

## Import

```shell
terraform import virtfoundry_vm.web <name>               # when the provider sets tenant_id
terraform import virtfoundry_vm.web <tenant_id>/<name>   # when the resource sets tenant_id
```

Use the form that matches the configuration: a `tenant_id` that is only in the state, or only in the configuration, plans a replacement.

Import reads `template_id`, `service_offering_id` and `ssh_key_id` as UUIDs (provider versions after 0.4.1). Set the same values in the configuration, because a different or missing value plans a replacement. This includes an offering name such as `small` instead of its UUID. Run `terraform plan` before the first apply and check that it does not replace the VM.

The API does not return `network_ids`, `security_group_ids`, `public_ip` and `data_volume_id`, nor `ssh_key_id` without operator reconcile. If the configuration sets one of them, keep the VM with:

```hcl
lifecycle {
  ignore_changes = [network_ids]
}
```

With `expose_ssh = true` in the configuration, the first plan shows an in-place update.

Import sets `desired_state` to `running`, whatever the current power state is. To keep an imported VM stopped, set `desired_state = "stopped"`.
