output "public_ip" {
  description = "Address the dev machine connects to."
  value       = azurerm_public_ip.this.ip_address
}

output "admin_username" {
  value = azurerm_windows_virtual_machine.this.admin_username
}

output "admin_password" {
  value     = random_password.admin.result
  sensitive = true
}

output "ssas_password" {
  description = "Password of the NTLM account that install.ps1 creates."
  value       = random_password.ssas.result
  sensitive   = true
}
