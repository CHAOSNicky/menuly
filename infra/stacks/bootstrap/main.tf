# Bootstrap (T3, D-95): the OpenTofu state bucket only.
#
# Applied by an administrator signed in through IAM Identity Center (D-74).
# Its state lives in the bucket it creates (infra/README.md, "First apply").
# Nothing here runs in CI.

terraform {
  required_version = ">= 1.11.0"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
  # In a new account the bucket does not exist yet: remove this block for the
  # first apply, then restore it and run `tofu init -migrate-state`.
  backend "s3" {
    region       = "ap-south-1"
    key          = "bootstrap/terraform.tfstate"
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
      environment = "shared"
      component   = "bootstrap"
      managed-by  = "opentofu"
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

variable "admin_role_arn_patterns" {
  description = "IAM Identity Center administrator role ARN patterns allowed to administer the state bucket, e.g. arn:aws:iam::<account>:role/aws-reserved/sso.amazonaws.com/ap-south-1/AWSReservedSSO_AdministratorAccess_*"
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
  # checkov:skip=CKV2_AWS_62: no consumer for S3 event notifications
  # checkov:skip=CKV_AWS_18: no S3 server access logs; CloudTrail records management events and access logs cost extra (D-95)
  # checkov:skip=CKV_AWS_144: single region ap-south-1 (D-59, D-49); a second-region copy doubles storage cost (D-95)
  # checkov:skip=CKV_AWS_145: SSE-S3 encryption; no customer-managed KMS key (D-95; doc 10 deliberately not built)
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

# SSE-S3 (no customer-managed key, D-95): the state holds no secret; the
# database uses peer authentication and application keys are write-only.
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
  # Only administrators can touch state; no CI workflow applies OpenTofu.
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
      values   = var.admin_role_arn_patterns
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

output "state_bucket" {
  value = aws_s3_bucket.state.bucket
}
