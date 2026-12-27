# One password for each database's administrator (`sa`, or Oracle's `system`),
# kept only in the state file in ~/dev-servers. Letters and digits only, so it
# passes through a shell, a connection string and an env file unchanged.
resource "random_password" "database" {
  for_each = local.databases

  length      = 28
  special     = false
  min_lower   = 2
  min_upper   = 2
  min_numeric = 2
}

resource "azurerm_linux_virtual_machine" "this" {
  for_each = local.servers

  name                  = "${var.name}-${each.key}"
  location              = azurerm_resource_group.this.location
  resource_group_name   = azurerm_resource_group.this.name
  size                  = each.value
  admin_username        = var.admin_username
  network_interface_ids = [azurerm_network_interface.this[each.key].id]

  disable_password_authentication = true

  admin_ssh_key {
    username   = var.admin_username
    public_key = var.ssh_public_key
  }

  # The install script. It runs once, on the first boot, so a change to it
  # replaces the VM. The runner gets none: it is a bare Ubuntu.
  custom_data = contains(keys(local.databases), each.key) ? base64encode(local.custom_data[each.key]) : null

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
  }

  source_image_reference {
    publisher = "Canonical"
    offer     = "0001-com-ubuntu-server-jammy"
    sku       = "22_04-lts-gen2"
    version   = "latest"
  }

  lifecycle {
    # `latest` moves; a new image is no reason to rebuild a server.
    ignore_changes = [source_image_reference]
  }
}

# Each database keeps its files on a disk of its own, attached as LUN 0. The
# install script waits for it, formats it and mounts it.
resource "azurerm_managed_disk" "data" {
  for_each = local.databases

  name                 = "${var.name}-${each.key}-data"
  location             = azurerm_resource_group.this.location
  resource_group_name  = azurerm_resource_group.this.name
  storage_account_type = "Premium_LRS"
  create_option        = "Empty"
  disk_size_gb         = each.value.disk_gb
}

resource "azurerm_virtual_machine_data_disk_attachment" "data" {
  for_each = local.databases

  managed_disk_id    = azurerm_managed_disk.data[each.key].id
  virtual_machine_id = azurerm_linux_virtual_machine.this[each.key].id
  lun                = 0
  # The transaction log is on this disk, and a log wants no host cache.
  caching = "None"
}

# The spend guard for a forgotten server. This deallocates, which stops the
# compute charge; shutting Linux down from inside the VM does not.
resource "azurerm_dev_test_global_vm_shutdown_schedule" "this" {
  for_each = local.servers

  virtual_machine_id    = azurerm_linux_virtual_machine.this[each.key].id
  location              = azurerm_resource_group.this.location
  enabled               = true
  daily_recurrence_time = var.shutdown_time
  timezone              = var.shutdown_timezone

  notification_settings {
    enabled = false
  }
}
