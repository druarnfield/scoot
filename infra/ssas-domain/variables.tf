# subscription_id and admin_username have no default. They are the two that
# ~/ssas/terraform.tfvars already holds for infra/ssas-vm, so that file is the
# var-file here too; Terraform warns about its other values and ignores them.

variable "subscription_id" {
  description = "Azure subscription the SSAS VM is in."
  type        = string
}

variable "admin_username" {
  description = "Windows administrator of both new VMs. On the domain controller it becomes the domain's administrator."
  type        = string
}

variable "name" {
  description = "Prefix for every resource name made here."
  type        = string
  default     = "scoot-ssas-domain"
}

variable "ssas_name" {
  description = "The `name` of infra/ssas-vm: its resource group, network and VM are found by it."
  type        = string
  default     = "scoot-ssas"
}

variable "ssas_computer_name" {
  description = "Windows name of the SSAS VM, as infra/ssas-vm sets it."
  type        = string
  default     = "scoot-ssas"
}

variable "domain_name" {
  description = "DNS name of the domain. Under .test, which is reserved and resolves nowhere else."
  type        = string
  default     = "ad.scoot.test"
}

variable "domain_netbios_name" {
  description = "Short name of the domain, as in SCOOTAD\\user."
  type        = string
  default     = "SCOOTAD"
}

variable "dc_private_ip" {
  description = "Fixed private address of the domain controller, in the SSAS VM's subnet (10.20.0.0/27; Azure keeps .0 to .3). Each member asks it for the domain's names."
  type        = string
  default     = "10.20.0.10"
}

variable "vm_size" {
  description = "Size of both VMs. The burstable sizes are closed to this subscription in this region, and the Dasv5 family's quota is taken by infra/ssas-vm and infra/dev-servers; Dsv4 has a quota of its own."
  type        = string
  default     = "Standard_D2s_v4"
}

variable "peer_dev_servers" {
  description = "Join this network to the one of infra/dev-servers, so that the client reaches the target SQL Server on its private address. Only while those servers exist: set it false and apply before they are destroyed."
  type        = bool
  default     = false
}

variable "dev_servers_name" {
  description = "The `name` of infra/dev-servers."
  type        = string
  default     = "scoot-dev"
}

variable "shutdown_time" {
  description = "Daily time each VM is deallocated if it is still running, as HHmm in shutdown_timezone."
  type        = string
  default     = "2130"
}

variable "shutdown_timezone" {
  description = "Windows time zone name for shutdown_time. This one is Brisbane."
  type        = string
  default     = "E. Australia Standard Time"
}
