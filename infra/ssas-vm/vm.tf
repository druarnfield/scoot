# Generated once and kept only in the state file in ~/ssas. Print it with
# `terraform output -raw admin_password`.
resource "random_password" "admin" {
  length           = 24
  min_lower        = 2
  min_upper        = 2
  min_numeric      = 2
  min_special      = 2
  override_special = "!#%*-_=+"
}

resource "azurerm_windows_virtual_machine" "this" {
  name                  = "${var.name}-vm"
  computer_name         = "scoot-ssas"
  location              = azurerm_resource_group.this.location
  resource_group_name   = azurerm_resource_group.this.name
  size                  = var.vm_size
  admin_username        = var.admin_username
  admin_password        = random_password.admin.result
  network_interface_ids = [azurerm_network_interface.this.id]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
  }

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter-azure-edition"
    version   = "latest"
  }
}

# The spend guard for a forgotten VM. This deallocates, which stops the compute
# charge; shutting Windows down from inside the VM does not.
resource "azurerm_dev_test_global_vm_shutdown_schedule" "this" {
  virtual_machine_id    = azurerm_windows_virtual_machine.this.id
  location              = azurerm_resource_group.this.location
  enabled               = true
  daily_recurrence_time = var.shutdown_time
  timezone              = var.shutdown_timezone

  notification_settings {
    enabled = false
  }
}

# Password of the local account the XMLA client logs in with. Letters and digits
# only, so it passes through a shell and `az vm run-command` unchanged.
resource "random_password" "ssas" {
  length      = 28
  special     = false
  min_lower   = 2
  min_upper   = 2
  min_numeric = 2
}
