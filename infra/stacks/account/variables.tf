variable "account_id" {
  description = "The Menuly AWS account (P7)."
  type        = string
  validation {
    condition     = can(regex("^[0-9]{12}$", var.account_id))
    error_message = "account_id must be a 12-digit AWS account ID."
  }
}

variable "github_repository" {
  description = "GitHub owner/repository whose workflows may assume CI roles (case as in the OIDC sub claim)."
  type        = string
  default     = "CHAOSNicky/menuly"
}

variable "budget_alert_emails" {
  description = "Recipients of AWS Budgets alerts (founder and primary support contact, D-78)."
  type        = list(string)
  validation {
    condition     = length(var.budget_alert_emails) > 0
    error_message = "At least one budget alert recipient is required."
  }
}

variable "monthly_budget_usd" {
  description = "D-92 target: below Rs 6,000 including 18% GST at Rs 100/USD, i.e. about 50.8 USD before tax."
  type        = number
  default     = 50.8
}

variable "activate_cost_allocation_tags" {
  description = "Activate the env/app/component cost allocation tags (D-78). Works only after AWS has seen the tags on billed resources; set true on a later apply."
  type        = bool
  default     = false
}
