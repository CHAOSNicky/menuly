variable "env" {
  description = "Environment name."
  type        = string
  validation {
    condition     = contains(["staging", "production"], var.env)
    error_message = "env must be staging or production."
  }
}

variable "account_id" {
  type = string
}

variable "root_domain" {
  description = "Registered domain with its Route 53 hosted zone (P8)."
  type        = string
  default     = "menuly.co.in"
}

variable "kms_key_alias" {
  description = "The environment's customer managed key (bootstrap stack)."
  type        = string
}

variable "github_repository" {
  type    = string
  default = "CHAOSNicky/menuly"
}

variable "github_oidc_provider_arn" {
  type = string
}

variable "ecr_repository_arn" {
  type = string
}

variable "ecr_repository_url" {
  type = string
}

variable "alert_emails" {
  description = "Alarm recipients (doc 09 §7.2): the dedicated alert address that the founder's phone notifies with high priority (D-47, R25) and the primary support contact. Each must confirm the SNS subscription email."
  type        = list(string)
}

variable "admin_role_arn_patterns" {
  description = "IAM Identity Center administrator role ARN patterns (platform-admin), allowed to delete log objects and administer secrets."
  type        = list(string)
}

variable "vpc_cidr" {
  type = string
}

variable "ops_lambda_zip" {
  description = "Path to the zip of the infra/ops Lambda binary (built by `make -C infra ops-lambda`)."
  type        = string
}

variable "error_pages_dir" {
  description = "Directory of the static error pages; their style hashes go into the /errors/* Content-Security-Policy."
  type        = string
}

variable "uptime_check_enabled" {
  description = "Run the 5-minute Lambda uptime check (D-92). Production at T15; staging only for tests."
  type        = bool
  default     = false
}

variable "extra_export_log_groups" {
  description = "Account-level log groups this environment's daily export also copies (e.g. Session Manager)."
  type        = list(string)
  default     = []
}

variable "log_export_hour_ist" {
  description = "Hour (IST) of the daily log export; staging and production use different hours because CloudWatch Logs runs one export task per account at a time."
  type        = number
}

variable "acme_directory_url" {
  description = "ACME directory for the origin certificate (Let's Encrypt production: CloudFront requires a publicly trusted origin certificate)."
  type        = string
  default     = "https://acme-v02.api.letsencrypt.org/directory"
}
