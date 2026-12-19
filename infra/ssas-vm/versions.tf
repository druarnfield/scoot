terraform {
  required_version = ">= 1.9"

  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "~> 4.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.6"
    }
  }

  # State holds the admin password and the public IP, so it is kept outside the
  # repo. The path is given at init time: see README.md.
  backend "local" {}
}

provider "azurerm" {
  features {}

  # Without this the provider registers about 70 resource providers on the
  # subscription the first time it runs, even for a plan. The three this
  # configuration needs (Compute, Network, DevTestLab) are registered by hand.
  resource_provider_registrations = "none"
  subscription_id                 = var.subscription_id
}
