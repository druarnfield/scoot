resource "azurerm_resource_group" "this" {
  name     = "${var.name}-rg"
  location = var.location

  tags = {
    project = "scoot"
    purpose = "dev-servers"
  }
}

locals {
  # The database servers. `kind` picks the install script in cloud-init/ and
  # the port the firewall opens.
  databases = {
    target = { kind = "sqlserver", size = var.target_size, disk_gb = var.target_disk_gb }
    mssql  = { kind = "sqlserver", size = var.mssql_source_size, disk_gb = var.mssql_source_disk_gb }
    oracle = { kind = "oracle", size = var.oracle_source_size, disk_gb = var.oracle_source_disk_gb }
  }

  # Every VM: the databases, and the runner when it is asked for.
  servers = merge(
    { for k, v in local.databases : k => v.size },
    var.runner ? { runner = var.runner_size } : {},
  )

  custom_data = {
    target = templatefile("${path.module}/cloud-init/sqlserver.sh.tftpl", {
      sa_password = random_password.database["target"].result
    })
    mssql = templatefile("${path.module}/cloud-init/sqlserver.sh.tftpl", {
      sa_password = random_password.database["mssql"].result
    })
    oracle = templatefile("${path.module}/cloud-init/oracle.sh.tftpl", {
      oracle_password = random_password.database["oracle"].result
      oracle_image    = var.oracle_image
    })
  }
}
