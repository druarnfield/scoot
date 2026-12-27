# Values with no default come from ~/ssas/terraform.tfvars, never from the repo.

variable "subscription_id" {
  description = "Azure subscription the VM is built in."
  type        = string
}

variable "location" {
  description = "Azure region. Australia East offers this subscription only ARM sizes, which cannot run SQL Server."
  type        = string
  default     = "australiasoutheast"
}

variable "name" {
  description = "Prefix for every resource name."
  type        = string
  default     = "scoot-ssas"
}

variable "allowed_ip" {
  description = "Public IPv4 address of the dev machine. The only address the firewall lets in."
  type        = string

  validation {
    condition     = can(cidrhost("${var.allowed_ip}/32", 0)) && !strcontains(var.allowed_ip, "/")
    error_message = "allowed_ip must be one IPv4 address with no prefix length."
  }
}

variable "allowed_ports" {
  description = "TCP ports open to allowed_ip: 2382 is the instance lookup, 2383 the Tabular default instance, 2384 the Multidimensional named instance, 3389 remote desktop."
  type        = list(string)
  default     = ["2382", "2383", "2384", "3389"]
}

variable "vm_size" {
  description = "VM size. The region's quota for this family is shared with infra/dev-servers. Changing it needs the VM deallocated first."
  type        = string
  default     = "Standard_D4as_v5"
}

variable "admin_username" {
  description = "Windows administrator account on the VM."
  type        = string
}

variable "shutdown_time" {
  description = "Daily time the VM is deallocated if it is still running, as HHmm in shutdown_timezone."
  type        = string
  default     = "2130"
}

variable "shutdown_timezone" {
  description = "Windows time zone name for shutdown_time. This one is Brisbane."
  type        = string
  default     = "E. Australia Standard Time"
}

variable "alert_email" {
  description = "Address that gets the budget alerts."
  type        = string
}

variable "budget_amount" {
  description = "Monthly budget for the whole subscription, in its billing currency."
  type        = number
  default     = 250
}
