# Account-wide resources shared by staging and production (T3; D-74, D-76,
# D-78, D-80, D-89, D-92). Applied by an administrator (IAM Identity Center,
# MFA) after review of `tofu plan`; infra/README.md lists the order.

terraform {
  required_version = ">= 1.11.0"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
  backend "s3" {
    region       = "ap-south-1"
    key          = "account/terraform.tfstate"
    use_lockfile = true
    encrypt      = true
    # bucket: passed at init, -backend-config="bucket=menuly-tfstate-<account>"
  }
}

provider "aws" {
  region              = "ap-south-1"
  allowed_account_ids = [var.account_id]
  default_tags {
    tags = {
      app        = "menuly"
      env        = "shared"
      managed-by = "opentofu"
    }
  }
}

locals {
  account_id = var.account_id
  # Logs buckets of each environment (environment module naming). Production's
  # is listed now so that its data events are recorded from its first day (T15).
  environment_logs_buckets = {
    staging    = "menuly-staging-logs-${var.account_id}"
    production = "menuly-production-logs-${var.account_id}"
  }
}
