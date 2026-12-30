# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.5.0] - 2026-12-30

### Upgrade notes

- `virtfoundry_tenant` and the `tenant` module need `slug`. A configuration without it now fails at plan; the API always refused it.
- `terraform import` of a `virtfoundry_vm` reads more attributes. Check the plan after an import: a configuration that leaves out a value the VM has now plans a replacement.
- Upgrade the provider before VirtFoundry 0.14. With 0.4.1, removing `security_group_ids` recreates the VM, and replacing a VM can fail with HTTP 409.

### Fixed

- `virtfoundry_ssh_key`: a `public_key` with a comment, such as the content of `~/.ssh/id_ed25519.pub`, failed with "inconsistent result after apply", so a VM that uses the key was not created.
- `virtfoundry_vm`: omitting `desired_state` failed with "Provider produced inconsistent result after apply" and left the VM tainted, so the next apply recreated it. It now defaults to `running`. To keep a VM already tainted by this bug, run `terraform untaint` before the next apply.
- `virtfoundry_vm`: creating with `desired_state = "stopped"` waited 15 minutes and failed, because the VM was never stopped. Any other value than `running` or `stopped` is now refused before the VM is created.
- `virtfoundry_vm`: when the API could not return the SSH details at creation, apply failed and left the VM tainted or out of the state.
- `virtfoundry_vm`: `expose_ssh = true` without `ssh_node_port` failed with "inconsistent result after apply", and the next apply recreated the VM.
- `virtfoundry_vm`: `expose_ssh = true` at creation did not expose SSH with operator reconcile (the VirtFoundry default), and later applies did not notice. Without operator reconcile, `ssh_node_port` was ignored at creation and left the VM tainted. SSH is now exposed after the VM starts, with the configured port. If that fails, the VM is kept, apply shows a warning and a later apply tries again. This also repairs VMs created by earlier versions, with an in-place update.
- `virtfoundry_vm`: when a step after the creation failed (waiting for the VM, stopping it), the VM existed in VirtFoundry but not in the state. It is now saved as tainted, so the next apply replaces it; run `terraform untaint` first to keep it.
- `virtfoundry_vm`: destroying waits until the VM is gone. A replacement reused the name while the old VM was still being deleted, so the new VM could be lost, or refused with HTTP 409 by VirtFoundry 0.14 and newer.
- `virtfoundry_vm`: `terraform import` now reads `template_id`, `service_offering_id` and `ssh_key_id`. A configuration that sets them planned a replacement of the imported VM. A configuration that leaves out a value the VM has now plans a replacement instead.
- `tenant-iam` module: any configuration with `users` failed at plan with "Invalid for_each argument", because the sensitive `users` map was used as `for_each`.
- `virtfoundry_user`: omitting `role_id` or `state` failed with "Provider produced inconsistent result after apply" and left the user tainted. Both, and `email`, are now optional and computed.
- `virtfoundry_user`: changing `role_name` had no effect on the user, and `state = "disabled"` was ignored at creation.
- `virtfoundry_role`: removing all `permissions` did not revoke them.
- `virtfoundry_security_group`: removing all `rule` blocks or the `description` did not clear them (removing all rules also needs VirtFoundry 0.14 or newer), and a rule without ports (`icmp`) failed with "inconsistent result after apply".
- `virtfoundry_security_group`: a group without `rule` blocks failed with "inconsistent result after apply", because the API adds default rules. It is now created with no rules.
- `virtfoundry_vm_template`: omitting `display_name`, `source_type` or `os_type` failed with "inconsistent result after apply".
- `virtfoundry_role`: a role without `permissions` failed with "Value Conversion Error".
- `virtfoundry_tenant` and the `tenant` module: `slug` is now required. The docs said it was derived from `name`, but the API always refused a tenant without it.
- `virtfoundry_vm`: removing `security_group_ids` updates the VM in place. It destroyed and recreated the VM. Adding or changing groups still recreates it.
- `virtfoundry_role`: removing `description` failed with "inconsistent result after apply". The current value is now kept, because the API cannot clear it.

### Documentation

- `virtfoundry_vm`: `security_group_ids` is documented as not enforced on VM networks yet. VirtFoundry 0.14 and newer refuse it with HTTP 400, and `public_ip` is refused already, so the `vm` and `full-stack` examples no longer set them.
- `virtfoundry_vm`: `service_offering_id` takes the UUID only. The docs and examples used the name (`small`), which VirtFoundry 0.13 and later refuse with HTTP 400; earlier versions ignored it and created a VM with 1 vCPU and 1024 MiB. They now look the UUID up, and the `vm` example takes `service_offering_name` instead of `service_offering_id`. A name that does not exist fails the plan.
- `virtfoundry_vm`: the import section lists what the API does not return (`network_ids` and others) and how to keep the VM in that case.
- `tenant-iam` module and `virtfoundry_user` examples used role names with `_` and permissions with `*`, which the API refuses.

## [0.4.1] - 2026-10-07

### Fixed

- `virtfoundry_vm`: applying a VM without `display_name` (the README and docs examples) failed with "Provider produced inconsistent result after apply" and left the VM tainted. `display_name` is now optional and computed (defaults to the VM name).

### Documentation

- `insecure` also allows a plain `http://` endpoint, which the provider refuses otherwise.

## [0.4.0] - 2026-10-06

### Added

- `virtfoundry_vks_cluster` resource and `virtfoundry_vks_kubeconfig` data source for VKS clusters. Requires VirtFoundry **0.10.0** or newer (REST `/api/v1/vks/clusters`).

### Security

- Client no longer echoes raw API error bodies.
- CodeQL, Scorecard, Dependabot (grouped monthly) and dependency review.

### Documentation

- Kind is Linux-only for KubeVirt; examples pin `~> 0.4`.

## [0.3.1] - 2026-10-01

### Fixed

- Delete volumes via API; align list data sources with API JSON keys.
- Keep SSH `public_key` whitespace in state; trim on write to match API.
- Mark IAM secrets sensitive and tighten examples.
- Allow insecure HTTP in full-stack lab test examples.

### Documentation

- Require SSH key in Linux VM examples.
- AGENTS.md for Cursor Team Kit.

## [0.3.0] - 2026-09-19

### Security

- **BREAKING:** `virtfoundry_user.password` and `virtfoundry_tenant.admin_password` are now `WriteOnly` (TF >=1.11, framework v1.16+) — never written to state/plan. See `README.md` Security — State Encryption.
- `virtfoundry_api_key.secret` and `virtfoundry_ssh_key.private_key_pem` are write-once (managed) — set only on `Create`, nulled on `Read`/`Refresh` so `terraform show -json` after refresh is `null`. Prefer BYO `public_key`/`tls_private_key` over `generate = true`.
- Add ephemeral resources `virtfoundry_api_key` and `virtfoundry_ssh_key` (TF >=1.10) — secrets only in memory, auto-deleted on `Close`.
- Examples: `full-stack` now uses `tls_private_key` BYO, removed default `http`/`virtfoundry` passwords, bumped `required_version` to `>=1.11` and provider `~>0.3`.

### Changed

- Documentation: `README.md` `Security — State Encryption` section + state encryption example, `docs/resources` security warnings, `docs/ephemeral-resources` for ephemeral keys.

## [0.2.0] - 2026-08-04

### Added

- Full resource coverage: tenant, VPC, network, security group, volume, snapshots, VM template, VM, SSH key, IAM (user, role, API key)
- Data sources: service offerings, VM templates, VPCs, networks, security groups, SSH keys, users, roles
- Registry documentation (`docs/`) with examples for every resource and data source
- Example stacks: `provider`, `vm`, `full-stack`, `tenant-with-iam`
- Reusable modules: `tenant`, `tenant-iam`
- Integration test scripts for VM and full-stack workflows

### Changed

- Professional README and Registry overview with quick-start examples
- Example provider configurations updated to `~> 0.2`

## [0.1.0] - 2026-08-04

### Added

- Initial Terraform Registry release
- `virtfoundry_vm` resource

[Unreleased]: https://github.com/virtfoundry/terraform-provider-virtfoundry/compare/v0.5.0...HEAD
[0.5.0]: https://github.com/virtfoundry/terraform-provider-virtfoundry/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/virtfoundry/terraform-provider-virtfoundry/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/virtfoundry/terraform-provider-virtfoundry/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/virtfoundry/terraform-provider-virtfoundry/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/virtfoundry/terraform-provider-virtfoundry/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/virtfoundry/terraform-provider-virtfoundry/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/virtfoundry/terraform-provider-virtfoundry/releases/tag/v0.1.0
