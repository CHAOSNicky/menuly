# Staging environment, persistent part (T3). Applied by an administrator after
# review of `tofu plan` (infra/README.md). The on-demand compute and database
# are in ../staging-runtime (D-92).

terraform {
  required_version = ">= 1.11.0"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.7"
    }
  }
  backend "s3" {
    region       = "ap-south-1"
    key          = "staging/terraform.tfstate"
    use_lockfile = true
    encrypt      = true
    # bucket: -backend-config="bucket=menuly-tfstate-<account>"
  }
}

locals {
  default_tags = {
    app        = "menuly"
    env        = "staging"
    managed-by = "opentofu"
  }
}

provider "aws" {
  region              = "ap-south-1"
  allowed_account_ids = [var.account_id]
  default_tags {
    tags = local.default_tags
  }
}

provider "aws" {
  alias               = "us_east_1"
  region              = "us-east-1"
  allowed_account_ids = [var.account_id]
  default_tags {
    tags = local.default_tags
  }
}

variable "account_id" {
  type = string
}

variable "alert_emails" {
  type = list(string)
}

variable "admin_role_arn_patterns" {
  type = list(string)
}

variable "ops_lambda_zip" {
  description = "Built by `make -C infra ops-lambda`."
  type        = string
  default     = "../../ops/dist/ops-lambda.zip"
}

data "aws_iam_openid_connect_provider" "github" {
  url = "https://token.actions.githubusercontent.com"
}

data "aws_ecr_repository" "api" {
  name = "menuly/api"
}

module "environment" {
  source = "../../modules/environment"
  providers = {
    aws           = aws
    aws.us_east_1 = aws.us_east_1
  }

  env                      = "staging"
  account_id               = var.account_id
  kms_key_alias            = "alias/menuly-staging"
  github_oidc_provider_arn = data.aws_iam_openid_connect_provider.github.arn
  ecr_repository_arn       = data.aws_ecr_repository.api.arn
  ecr_repository_url       = data.aws_ecr_repository.api.repository_url
  alert_emails             = var.alert_emails
  admin_role_arn_patterns  = var.admin_role_arn_patterns
  vpc_cidr                 = "10.20.0.0/16"
  ops_lambda_zip           = var.ops_lambda_zip
  error_pages_dir          = "${path.root}/../../../static/error-pages"
  uptime_check_enabled     = false
  log_export_hour_ist      = 2 # production exports at 01:00 IST (T15)
  extra_export_log_groups  = ["/menuly/shared/ssm-sessions"]
}

output "environment" {
  value = {
    env_domain       = module.environment.env_domain
    distribution_ids = module.environment.distribution_ids
    buckets          = module.environment.buckets
    ci_role_arns     = module.environment.ci_role_arns
    alerts_topic_arn = module.environment.alerts_topic_arn
  }
}
