locals {
  nics = {
    dc     = azurerm_network_interface.dc.id
    client = azurerm_network_interface.client.id
  }
}

# Each VM's Windows administrator. The domain controller's becomes the
# domain's administrator when it is promoted. Kept only in the state file.
resource "random_password" "admin" {
  for_each = local.machines

  length           = 24
  min_lower        = 2
  min_upper        = 2
  min_numeric      = 2
  min_special      = 2
  override_special = "!#%*-_=+"
}

resource "azurerm_windows_virtual_machine" "this" {
  for_each = local.machines

  name                  = "${var.name}-${each.key}"
  computer_name         = each.value.computer_name
  location              = azurerm_resource_group.this.location
  resource_group_name   = azurerm_resource_group.this.name
  size                  = var.vm_size
  admin_username        = var.admin_username
  admin_password        = random_password.admin[each.key].result
  network_interface_ids = [local.nics[each.key]]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
  }

  # The 30 GB image: a quarter of the usual disk, and of its monthly charge.
  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter-azure-edition-smalldisk"
    version   = "latest"
  }
}

# The spend guard for a forgotten VM, as on the SSAS VM.
resource "azurerm_dev_test_global_vm_shutdown_schedule" "this" {
  for_each = local.machines

  virtual_machine_id    = azurerm_windows_virtual_machine.this[each.key].id
  location              = azurerm_resource_group.this.location
  enabled               = true
  daily_recurrence_time = var.shutdown_time
  timezone              = var.shutdown_timezone

  notification_settings {
    enabled = false
  }
}

# --- The domain's passwords. Letters and digits only, so each passes through a
# shell and `az vm run-command` unchanged.
resource "random_password" "domain" {
  # dsrm: the domain controller's recovery password, asked for at promotion.
  # join: the ordinary user that joins a machine to the domain. It owns the
  # computer account of each machine it joined.
  # reader: the ordinary user that scoot runs as on the client.
  for_each = toset(["dsrm", "join", "reader"])

  length      = 28
  special     = false
  min_lower   = 2
  min_upper   = 2
  min_numeric = 2
}
