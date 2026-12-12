# Menuly production (T3, D-95): the only AWS environment in phase 1. One EC2
# instance runs Caddy, the API, the worker and PostgreSQL; one private S3
# bucket holds photos, database dumps, log archives and release packages.
# There is no staging environment (R27). Applied by an administrator after
# review of `tofu plan` (infra/README.md); no CI workflow applies OpenTofu.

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
    key          = "production/terraform.tfstate"
    use_lockfile = true
    encrypt      = true
    # bucket: -backend-config="bucket=menuly-tfstate-<account>"
  }
}

provider "aws" {
  region              = "ap-south-1"
  allowed_account_ids = [var.account_id]
  default_tags {
    tags = {
      project     = "menuly"
      environment = "production"
      managed-by  = "opentofu"
    }
  }
}

data "aws_route53_zone" "root" {
  name = var.root_domain # created with the domain (P8)
}

locals {
  name       = "menuly-production"
  region     = "ap-south-1"
  account_id = var.account_id
  domain     = var.root_domain
  ssm_prefix = "/menuly/production"
  bucket     = "menuly-${var.account_id}-production"
  namespace  = "Menuly/production"
}
