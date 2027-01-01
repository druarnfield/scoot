# Both machines sit in the SSAS VM's subnet, under its firewall. That firewall
# admits the dev machine alone, and only on the SSAS ports and remote desktop;
# inside the subnet Azure's default rules let the three machines reach each
# other on every port, which is what a domain needs. No rule is added here.

# DNS: a member keeps Azure's resolver, as the SSAS VM has today, and no
# network interface of a member is changed. Inside Windows one rule sends the
# domain's own names to the domain controller (scripts/join.ps1). So a member
# starts and resolves every other name with the domain controller deallocated.

# The client alone has a public address: the owner reaches it over remote
# desktop through the dev machine, as the SSAS VM, and it downloads the
# Microsoft client. The domain controller has none and needs none.
resource "azurerm_public_ip" "client" {
  name                = "${var.name}-client-ip"
  location            = azurerm_resource_group.this.location
  resource_group_name = azurerm_resource_group.this.name
  allocation_method   = "Static"
  sku                 = "Standard"
}

resource "azurerm_network_interface" "dc" {
  name                = "${var.name}-dc-nic"
  location            = azurerm_resource_group.this.location
  resource_group_name = azurerm_resource_group.this.name

  # Itself, and nothing beside it: a domain controller that can fall back to
  # another resolver loses sight of its own records. Other names go through
  # its DNS server to Azure's resolver (scripts/accounts.ps1).
  dns_servers = [var.dc_private_ip]

  ip_configuration {
    name                          = "primary"
    subnet_id                     = data.azurerm_subnet.ssas.id
    private_ip_address_allocation = "Static"
    private_ip_address            = var.dc_private_ip
  }
}

resource "azurerm_network_interface" "client" {
  name                = "${var.name}-client-nic"
  location            = azurerm_resource_group.this.location
  resource_group_name = azurerm_resource_group.this.name

  ip_configuration {
    name                          = "primary"
    subnet_id                     = data.azurerm_subnet.ssas.id
    private_ip_address_allocation = "Dynamic"
    public_ip_address_id          = azurerm_public_ip.client.id
  }
}

# --- The way to the dev servers, for a run that loads the target SQL Server
# from the client. Off unless asked for: those servers are destroyed between
# rounds of measuring. Their firewall is not changed: Azure's default rule
# admits a joined network, on every port, to all three of them.
data "azurerm_virtual_network" "dev" {
  count = var.peer_dev_servers ? 1 : 0

  name                = "${var.dev_servers_name}-vnet"
  resource_group_name = "${var.dev_servers_name}-rg"
}

resource "azurerm_virtual_network_peering" "to_dev" {
  count = var.peer_dev_servers ? 1 : 0

  name                      = "${var.ssas_name}-to-${var.dev_servers_name}"
  resource_group_name       = data.azurerm_resource_group.ssas.name
  virtual_network_name      = data.azurerm_virtual_network.ssas.name
  remote_virtual_network_id = data.azurerm_virtual_network.dev[0].id
}

resource "azurerm_virtual_network_peering" "from_dev" {
  count = var.peer_dev_servers ? 1 : 0

  name                      = "${var.dev_servers_name}-to-${var.ssas_name}"
  resource_group_name       = data.azurerm_virtual_network.dev[0].resource_group_name
  virtual_network_name      = data.azurerm_virtual_network.dev[0].name
  remote_virtual_network_id = data.azurerm_virtual_network.ssas.id
}
