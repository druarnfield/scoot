resource "azurerm_resource_group" "this" {
  name     = "${var.name}-rg"
  location = var.location

  tags = {
    project = "scoot"
    purpose = "ssas-test-instance"
  }
}
