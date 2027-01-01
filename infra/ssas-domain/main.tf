# A Windows domain beside the SSAS test VM: a domain controller and a client.
# infra/ssas-vm stays a configuration of its own, with its own state, so that
# nothing applied or destroyed here can touch the SSAS VM. What is shared is
# looked up, not managed.

data "azurerm_resource_group" "ssas" {
  name = "${var.ssas_name}-rg"
}

data "azurerm_virtual_network" "ssas" {
  name                = "${var.ssas_name}-vnet"
  resource_group_name = data.azurerm_resource_group.ssas.name
}

data "azurerm_subnet" "ssas" {
  name                 = "${var.ssas_name}-subnet"
  virtual_network_name = data.azurerm_virtual_network.ssas.name
  resource_group_name  = data.azurerm_resource_group.ssas.name
}

# A group of its own: destroying this configuration leaves nothing behind, and
# the domain's cost shows apart from the SSAS VM's.
resource "azurerm_resource_group" "this" {
  name     = "${var.name}-rg"
  location = data.azurerm_resource_group.ssas.location

  tags = {
    project = "scoot"
    purpose = "ssas-login-test-domain"
  }
}

# Looked up for its private address alone: the domain's DNS server is given a
# record for each member by hand (domain.sh).
data "azurerm_network_interface" "ssas" {
  name                = "${var.ssas_name}-nic"
  resource_group_name = data.azurerm_resource_group.ssas.name
}

locals {
  machines = {
    dc     = { computer_name = "scoot-dc" }
    client = { computer_name = "scoot-client" }
  }
}
