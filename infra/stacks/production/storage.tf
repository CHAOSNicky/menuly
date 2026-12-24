# One private bucket (D-95). Prefixes:
#   media/       photo originals, masters, private previews and published
#                renditions (media/published/ is mirrored to the instance disk;
#                media/quarantine/ holds unvalidated uploads for 1 day)
#   backups/db/  hourly pg_dump files, 14 days (D-27 amended)
#   logs/        daily journal archives, 180 days (D-49)
#   releases/    release packages and their SHA-256 files, 180 days
#   cloudtrail/  CloudTrail files, 1 year (doc 09 §8.1)
#   reports/     weekly pilot CSVs (reports/pilot/), CI metrics (reports/ci/)
#                and manual archives (reports/archive/); kept

resource "aws_s3_bucket" "data" {
  # checkov:skip=CKV2_AWS_62: no consumer for S3 event notifications
  # checkov:skip=CKV_AWS_18: no S3 server access logs; CloudTrail records management events and access logs cost extra (D-95)
  # checkov:skip=CKV_AWS_144: single region ap-south-1 (D-59, D-49); a second-region copy doubles storage cost (D-95)
  # checkov:skip=CKV_AWS_145: SSE-S3 encryption; no customer-managed KMS key (D-95; doc 10 deliberately not built)
  bucket = local.bucket
  lifecycle {
    prevent_destroy = true
  }
  tags = {
    component = "storage"
  }
}

resource "aws_s3_bucket_ownership_controls" "data" {
  bucket = aws_s3_bucket.data.id
  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_public_access_block" "data" {
  bucket                  = aws_s3_bucket.data.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# The dashboards upload straight into media/quarantine/ with a signed form and
# read page pictures through signed links (doc 03 §8). No other origin may.
resource "aws_s3_bucket_cors_configuration" "data" {
  bucket = aws_s3_bucket.data.id
  cors_rule {
    allowed_methods = ["GET", "POST"]
    allowed_origins = ["https://admin.${local.domain}", "https://app.${local.domain}"]
    max_age_seconds = 3600
  }
}

resource "aws_s3_bucket_versioning" "data" {
  bucket = aws_s3_bucket.data.id
  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "data" {
  bucket = aws_s3_bucket.data.id
  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

locals {
  expiring_prefixes = {
    "media/quarantine/" = 1
    "backups/db/"       = 14
    "logs/"             = 180
    "releases/"         = 180
    "cloudtrail/"       = 365
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "data" {
  bucket = aws_s3_bucket.data.id

  dynamic "rule" {
    for_each = local.expiring_prefixes
    content {
      id     = "expire-${trimsuffix(replace(rule.key, "/", "-"), "-")}"
      status = "Enabled"
      filter {
        prefix = rule.key
      }
      expiration {
        days = rule.value
      }
      noncurrent_version_expiration {
        noncurrent_days = 1
      }
    }
  }

  # Photos: current versions are kept (D-31); overwritten or deleted versions
  # stay recoverable for 30 days.
  rule {
    id     = "media-noncurrent"
    status = "Enabled"
    filter {
      prefix = "media/"
    }
    noncurrent_version_expiration {
      noncurrent_days = 30
    }
  }

  rule {
    id     = "abort-multipart"
    status = "Enabled"
    filter {}
    abort_incomplete_multipart_upload {
      days_after_initiation = 1
    }
  }
}

data "aws_iam_policy_document" "data_bucket" {
  statement {
    sid       = "DenyInsecureTransport"
    effect    = "Deny"
    actions   = ["s3:*"]
    resources = [aws_s3_bucket.data.arn, "${aws_s3_bucket.data.arn}/*"]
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

  statement {
    sid       = "CloudTrailAclCheck"
    actions   = ["s3:GetBucketAcl"]
    resources = [aws_s3_bucket.data.arn]
    principals {
      type        = "Service"
      identifiers = ["cloudtrail.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "aws:SourceArn"
      values   = ["arn:aws:cloudtrail:${local.region}:${local.account_id}:trail/${local.name}"]
    }
  }

  statement {
    sid       = "CloudTrailWrite"
    actions   = ["s3:PutObject"]
    resources = ["${aws_s3_bucket.data.arn}/cloudtrail/AWSLogs/${local.account_id}/*"]
    principals {
      type        = "Service"
      identifiers = ["cloudtrail.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "aws:SourceArn"
      values   = ["arn:aws:cloudtrail:${local.region}:${local.account_id}:trail/${local.name}"]
    }
    condition {
      test     = "StringEquals"
      variable = "s3:x-amz-acl"
      values   = ["bucket-owner-full-control"]
    }
  }
}

resource "aws_s3_bucket_policy" "data" {
  bucket = aws_s3_bucket.data.id
  policy = data.aws_iam_policy_document.data_bucket.json
}

# Daily EBS snapshot of the root volume, 7 kept (D-27 amended). Crash-
# consistent; the hourly dumps are the primary database backup.
data "aws_iam_policy_document" "dlm_trust" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["dlm.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "dlm" {
  name               = "${local.name}-dlm"
  assume_role_policy = data.aws_iam_policy_document.dlm_trust.json
}

resource "aws_iam_role_policy_attachment" "dlm" {
  role       = aws_iam_role.dlm.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSDataLifecycleManagerServiceRole"
}

resource "aws_dlm_lifecycle_policy" "daily" {
  description        = "Menuly production daily root volume snapshot - 7 kept"
  execution_role_arn = aws_iam_role.dlm.arn
  state              = "ENABLED"
  policy_details {
    resource_types = ["VOLUME"]
    target_tags = {
      "menuly:backup" = "daily"
    }
    schedule {
      name      = "daily"
      copy_tags = true
      create_rule {
        interval      = 24
        interval_unit = "HOURS"
        times         = ["21:30"] # 03:00 IST
      }
      retain_rule {
        count = 7
      }
    }
  }
}
