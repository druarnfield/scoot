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

  # State holds every password of the domain and the client's public IP, so it
  # is kept outside the repo. The path is given at init time: see README.md.
  backend "local" {}
}

provider "azurerm" {
  features {}

  # As infra/ssas-vm: the providers this needs (Compute, Network, DevTestLab)
  # are registered on the subscription already.
  resource_provider_registrations = "none"
  subscription_id                 = var.subscription_id
}
