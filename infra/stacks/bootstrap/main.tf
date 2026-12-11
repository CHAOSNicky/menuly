# Bootstrap (T3): the OpenTofu state bucket and the staging KMS key.
#
# Applied once by an administrator signed in through IAM Identity Center
# (D-74), with local state first; the state is then moved into the bucket it
# creates (infra/README.md, "Bootstrap"). Nothing here runs in CI.
#
# The staging KMS key lives here rather than in the staging stack because the
# staging stacks encrypt their own state with it (encryption.tofu): it must
# exist before they run. It is the one customer managed key of the staging
# environment counted in V1 (S7); it also encrypts SSM SecureString
# parameters, the origin-certificate secret and RDS storage of staging
# (D-24b, D-24c). The production key is added here at T15.

terraform {
  required_version = ">= 1.11.0"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

provider "aws" {
  region              = "ap-south-1"
  allowed_account_ids = [var.account_id]
  default_tags {
    tags = {
      app        = "menuly"
      env        = "shared"
      component  = "bootstrap"
      managed-by = "opentofu"
    }
  }
}

variable "account_id" {
  description = "The Menuly AWS account (P7). Guards against applying to another account."
  type        = string
  validation {
    condition     = can(regex("^[0-9]{12}$", var.account_id))
    error_message = "account_id must be a 12-digit AWS account ID."
  }
}

variable "state_role_names" {
  description = "IAM roles (names) of CI workflows that read and write state, besides administrators."
  type        = list(string)
  default     = ["menuly-staging-runtime"]
}

variable "admin_role_arn_patterns" {
  description = "IAM Identity Center administrator role ARN patterns allowed to administer the state bucket and the keys, e.g. arn:aws:iam::<account>:role/aws-reserved/sso.amazonaws.com/ap-south-1/AWSReservedSSO_AdministratorAccess_*"
  type        = list(string)
  validation {
    condition     = length(var.admin_role_arn_patterns) > 0
    error_message = "At least one administrator role pattern is required."
  }
}

locals {
  state_bucket = "menuly-tfstate-${var.account_id}"
}

# ---------------------------------------------------------------- state bucket

resource "aws_s3_bucket" "state" {
  bucket = local.state_bucket
  lifecycle {
    prevent_destroy = true
  }
}

resource "aws_s3_bucket_ownership_controls" "state" {
  bucket = aws_s3_bucket.state.id
  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_public_access_block" "state" {
  bucket                  = aws_s3_bucket.state.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_versioning" "state" {
  bucket = aws_s3_bucket.state.id
  versioning_configuration {
    status = "Enabled"
  }
}

# SSE-S3: the state of the environment stacks is additionally encrypted on
# the client with the environment's KMS key (encryption.tofu), so a second
# key for the bucket would add cost without adding protection.
resource "aws_s3_bucket_server_side_encryption_configuration" "state" {
  bucket = aws_s3_bucket.state.id
  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "state" {
  bucket = aws_s3_bucket.state.id
  rule {
    id     = "expire-old-state-versions"
    status = "Enabled"
    filter {}
    noncurrent_version_expiration {
      noncurrent_days           = 90
      newer_noncurrent_versions = 20
    }
    abort_incomplete_multipart_upload {
      days_after_initiation = 1
    }
  }
}

data "aws_iam_policy_document" "state" {
  # Only administrators and the named CI roles can touch state.
  statement {
    sid     = "DenyOtherPrincipals"
    effect  = "Deny"
    actions = ["s3:*"]
    resources = [
      aws_s3_bucket.state.arn,
      "${aws_s3_bucket.state.arn}/*",
    ]
    principals {
      type        = "*"
      identifiers = ["*"]
    }
    condition {
      test     = "ArnNotLike"
      variable = "aws:PrincipalArn"
      values = concat(
        var.admin_role_arn_patterns,
        [for r in var.state_role_names : "arn:aws:iam::${var.account_id}:role/${r}"],
      )
    }
  }

  statement {
    sid     = "DenyInsecureTransport"
    effect  = "Deny"
    actions = ["s3:*"]
    resources = [
      aws_s3_bucket.state.arn,
      "${aws_s3_bucket.state.arn}/*",
    ]
    principals {
      type        = "*"
      identifiers = ["*"]
    }
    condition {
      test     = "Bool"
      variable = "aws:SecureTransport"
      values   = ["false"]
    }
  }
}

resource "aws_s3_bucket_policy" "state" {
  bucket = aws_s3_bucket.state.id
  policy = data.aws_iam_policy_document.state.json
}

# ----------------------------------------------------------- staging KMS key

data "aws_iam_policy_document" "staging_key" {
  # Key administration by administrators only; the account root principal is
  # named so that IAM policies in this account can grant use of the key, and
  # each role's own policy then scopes that use (environment module).
  statement {
    sid       = "AccountIAMPolicies"
    actions   = ["kms:*"]
    resources = ["*"]
    principals {
      type        = "AWS"
      identifiers = ["arn:aws:iam::${var.account_id}:root"]
    }
  }
}

resource "aws_kms_key" "staging" {
  description             = "Menuly staging: state, SSM SecureString, origin certificate secret, RDS"
  enable_key_rotation     = true
  deletion_window_in_days = 30
  policy                  = data.aws_iam_policy_document.staging_key.json
  tags = {
    env       = "staging"
    component = "kms"
  }
  lifecycle {
    prevent_destroy = true
  }
}

resource "aws_kms_alias" "staging" {
  name          = "alias/menuly-staging"
  target_key_id = aws_kms_key.staging.key_id
}

output "state_bucket" {
  value = aws_s3_bucket.state.id
}

output "staging_kms_key_arn" {
  value = aws_kms_key.staging.arn
}
