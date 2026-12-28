resource "virtfoundry_role" "this" {
  provider = virtfoundry

  for_each = local.resolved_roles

  tenant_id   = var.tenant_id
  name        = each.key
  description = each.value.description
  permissions = each.value.permissions
}

resource "virtfoundry_user" "this" {
  provider = virtfoundry

  # Map keys are not secret; for_each refuses the sensitive var.users itself.
  for_each = nonsensitive(toset(keys(var.users)))

  tenant_id = var.tenant_id
  username  = var.users[each.key].username
  password  = var.users[each.key].password
  email     = var.users[each.key].email != "" ? var.users[each.key].email : null
  role_id   = local.user_role_ids[each.key]
  state     = var.users[each.key].state
}

resource "virtfoundry_api_key" "this" {
  provider = virtfoundry

  for_each = var.api_keys

  tenant_id       = var.tenant_id
  name            = each.value.name
  user_id         = coalesce(each.value.user_id, try(virtfoundry_user.this[each.value.user_key].id, null))
  expires_in_days = each.value.expires_in_days
  scopes          = each.value.scopes
}
