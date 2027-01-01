output "resource_group" {
  value = azurerm_resource_group.this.name
}

output "vm_names" {
  description = "Azure name of each VM made here, by machine."
  value       = { for k, v in azurerm_windows_virtual_machine.this : k => v.name }
}

output "ssas_resource_group" {
  value = data.azurerm_resource_group.ssas.name
}

output "ssas_vm_name" {
  value = "${var.ssas_name}-vm"
}

output "ssas_computer_name" {
  value = var.ssas_computer_name
}

output "domain_name" {
  value = var.domain_name
}

output "domain_netbios_name" {
  value = var.domain_netbios_name
}

output "private_ips" {
  description = "Private address of each of the three machines."
  value = {
    dc     = var.dc_private_ip
    client = azurerm_network_interface.client.private_ip_address
    ssas   = data.azurerm_network_interface.ssas.private_ip_address
  }
}

output "client_public_ip" {
  description = "Address the dev machine reaches the client's remote desktop on."
  value       = azurerm_public_ip.client.ip_address
}

output "admin_username" {
  value = var.admin_username
}

output "admin_passwords" {
  description = "Password of the Windows administrator, by machine. The domain controller's is the domain administrator's."
  value       = { for k, v in random_password.admin : k => v.result }
  sensitive   = true
}

output "domain_passwords" {
  description = "Passwords of the domain: dsrm, join and reader."
  value       = { for k, v in random_password.domain : k => v.result }
  sensitive   = true
}
