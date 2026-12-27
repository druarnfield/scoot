output "public_ips" {
  description = "Address the dev machine reaches each server on, by server."
  value       = { for k, v in azurerm_public_ip.this : k => v.ip_address }
}

output "private_ips" {
  description = "Address a runner reaches each server on, by server."
  value       = { for k, v in azurerm_network_interface.this : k => v.private_ip_address }
}

output "admin_username" {
  value = var.admin_username
}

output "database_passwords" {
  description = "Password of `sa` on target and mssql, and of `system` on oracle."
  value       = { for k, v in random_password.database : k => v.result }
  sensitive   = true
}
