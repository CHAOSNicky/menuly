variable "account_id" {
  description = "The Menuly AWS account (P7). Guards against applying to another account."
  type        = string
  validation {
    condition     = can(regex("^[0-9]{12}$", var.account_id))
    error_message = "account_id must be a 12-digit AWS account ID."
  }
}

variable "root_domain" {
  description = "Parent domain (D-01); its Route 53 hosted zone exists (P8)."
  type        = string
  default     = "menuly.co.in"
}

variable "github_repository" {
  description = "owner@owner_id/name@repository_id of the repository whose workflows may release and deploy: the immutable form GitHub puts in the OIDC subject claim (the IDs are public, from the GitHub API)."
  type        = string
  default     = "CHAOSNicky@141477215/menuly@1491207846"
  validation {
    condition     = can(regex("^[A-Za-z0-9-]+@[0-9]+/[A-Za-z0-9._-]+@[0-9]+$", var.github_repository))
    error_message = "Use owner@owner_id/name@repository_id, as in the OIDC subject claim GitHub sends."
  }
}

variable "alert_emails" {
  description = "Alert addresses (D-47: the dedicated alert address). Each subscription must be confirmed by e-mail."
  type        = list(string)
  validation {
    condition     = length(var.alert_emails) > 0
    error_message = "At least one alert address is required."
  }
}

variable "acme_email" {
  description = "Contact address for Let's Encrypt account notices (Caddy)."
  type        = string
}

variable "instance_type" {
  description = "t4g.small by default (D-95); t4g.medium is the upgrade path if V3 needs it."
  type        = string
  default     = "t4g.small"
  validation {
    condition     = contains(["t4g.small", "t4g.medium"], var.instance_type)
    error_message = "Phase 1 allows t4g.small or t4g.medium (D-95)."
  }
}

variable "availability_zone" {
  type    = string
  default = "ap-south-1a"
}

variable "root_volume_gb" {
  type    = number
  default = 30
}

variable "monthly_budget_usd" {
  description = "Pre-GST equivalent of the Rs 4,000 target at Rs 100/USD with 18 % GST is 33.9 USD (D-95)."
  type        = number
  default     = 33
}

variable "uptime_lambda_zip" {
  description = "Built by `make uptime-lambda`."
  type        = string
  default     = "../../ops/dist/uptime-lambda.zip"
}
