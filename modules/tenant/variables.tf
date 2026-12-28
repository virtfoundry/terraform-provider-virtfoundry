variable "name" {
  type        = string
  description = "Tenant display name."
}

variable "slug" {
  type        = string
  description = "URL-safe slug."
}

variable "admin_password" {
  type        = string
  default     = null
  sensitive   = true
  description = "Initial password for the tenant admin user. The API requires it to create a tenant."
}
