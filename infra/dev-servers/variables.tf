# Values with no default come from ~/dev-servers/terraform.tfvars, never from
# the repo. terraform.tfvars.example shows the shape, with made-up values.

variable "subscription_id" {
  description = "Azure subscription the servers are built in."
  type        = string
}

variable "location" {
  description = "Azure region. Australia East does not offer this subscription the sizes below."
  type        = string
  default     = "australiasoutheast"
}

variable "name" {
  description = "Prefix for every resource name."
  type        = string
  default     = "scoot-dev"
}

variable "allowed_ip" {
  description = "Public IPv4 address of the dev machine. The only address the firewall lets in."
  type        = string

  validation {
    condition     = can(cidrhost("${var.allowed_ip}/32", 0)) && !strcontains(var.allowed_ip, "/")
    error_message = "allowed_ip must be one IPv4 address with no prefix length."
  }
}

variable "admin_username" {
  description = "Linux account on every server. It logs in by SSH key only."
  type        = string
}

variable "ssh_public_key" {
  description = "The dev machine's SSH public key, as one line of text."
  type        = string
}

# The three sizes add up to 14 vCPUs of the DASv5 family, and the runner makes
# 16. The subscription's quota in the region is 20 for the family, which the
# SSAS VM's 4 share whenever it runs.

variable "target_size" {
  description = "VM size of the SQL Server target."
  type        = string
  default     = "Standard_D8as_v5"
}

variable "target_disk_gb" {
  description = "Size of the target's data disk, which holds data, log and tempdb."
  type        = number
  default     = 256
}

variable "mssql_source_size" {
  description = "VM size of the SQL Server source."
  type        = string
  default     = "Standard_D4as_v5"
}

variable "mssql_source_disk_gb" {
  description = "Size of the SQL Server source's data disk."
  type        = number
  default     = 128
}

variable "oracle_source_size" {
  description = "VM size of the Oracle source. Oracle Free uses 2 threads and 2 GB of memory whatever it is given."
  type        = string
  default     = "Standard_D2as_v5"
}

variable "oracle_source_disk_gb" {
  description = "Size of the Oracle source's data disk. Oracle Free holds 12 GB of user data at most."
  type        = number
  default     = 64
}

variable "oracle_image" {
  description = "Oracle Free image, by digest: the one the oracle-codepage service in compose.yaml uses."
  type        = string
  default     = "container-registry.oracle.com/database/free@sha256:f5a1791bf5628fd1a97e07584ff5ac5537da5021c23e70f5083f48c8fcd6476e"
}

variable "runner" {
  description = "Adds a VM inside the network for scoot to run on. Off: scoot runs on the dev machine."
  type        = bool
  default     = false
}

variable "runner_size" {
  description = "VM size of the runner."
  type        = string
  default     = "Standard_D2as_v5"
}

variable "shutdown_time" {
  description = "Daily time every server is deallocated if it is still running, as HHmm in shutdown_timezone."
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
  description = "Monthly budget for this resource group, in the subscription's billing currency."
  type        = number
  default     = 200
}
