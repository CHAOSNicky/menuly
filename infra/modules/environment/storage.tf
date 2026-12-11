# S3 buckets (doc 03 §8, design §4.2 and §5.3, doc 09 §5.4). All private,
# Block Public Access on, TLS-only, SSE-S3 (no KMS request charges).
#
#   web        app bundles (public-menu/, restaurant-dashboard/,
#              admin-dashboard/, site/) and error pages (errors/); CI writes
#   published  renditions of published photo versions (img/); worker writes
#   private    quarantine/, originals/, masters/, renditions/, evidence/,
#              archive/, exports/, ci-metrics/; versioned
#   fallback   fallback/ public snapshot and QR copies (D-86); versioned;
#              worker writes
#   logs       cloudfront/, origin/, cloudwatch/ (180 days, D-49, D-91)

locals {
  # Administrators may delete what lifecycle rules would otherwise keep.
  admin_principal_patterns = var.admin_role_arn_patterns
}

resource "aws_s3_bucket" "this" {
  for_each = local.bucket
  bucket   = each.value
  tags = {
    component = "storage"
    purpose   = each.key
  }
}

resource "aws_s3_bucket_public_access_block" "this" {
  for_each                = aws_s3_bucket.this
  bucket                  = each.value.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# The logs bucket keeps ACLs enabled: CloudFront standard logging (legacy,
# no delivery charge) writes through an ACL grant. Every other bucket is
# bucket-owner-enforced.
resource "aws_s3_bucket_ownership_controls" "this" {
  for_each = aws_s3_bucket.this
  bucket   = each.value.id
  rule {
    object_ownership = each.key == "logs" ? "BucketOwnerPreferred" : "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "this" {
  for_each = aws_s3_bucket.this
  bucket   = each.value.id
  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

resource "aws_s3_bucket_versioning" "this" {
  for_each = { for k, v in aws_s3_bucket.this : k => v if contains(["private", "fallback", "logs"], k) }
  bucket   = each.value.id
  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "private" {
  bucket     = aws_s3_bucket.this["private"].id
  depends_on = [aws_s3_bucket_versioning.this]
  rule {
    id     = "quarantine-1-day"
    status = "Enabled"
    filter {
      prefix = "quarantine/"
    }
    expiration {
      days = 1
    }
    noncurrent_version_expiration {
      noncurrent_days = 1
    }
  }
  rule {
    id     = "noncurrent-30-days"
    status = "Enabled"
    filter {}
    noncurrent_version_expiration {
      noncurrent_days = 30
    }
    abort_incomplete_multipart_upload {
      days_after_initiation = 1
    }
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "fallback" {
  bucket     = aws_s3_bucket.this["fallback"].id
  depends_on = [aws_s3_bucket_versioning.this]
  rule {
    id     = "noncurrent-30-days"
    status = "Enabled"
    filter {}
    noncurrent_version_expiration {
      noncurrent_days = 30
    }
  }
}

# 180 days in ap-south-1 (D-49 working value, CERT-In; D-91 item 8), then
# deleted with their noncurrent versions (doc 09 §5.4).
resource "aws_s3_bucket_lifecycle_configuration" "logs" {
  bucket     = aws_s3_bucket.this["logs"].id
  depends_on = [aws_s3_bucket_versioning.this]
  dynamic "rule" {
    for_each = ["cloudfront/", "origin/", "cloudwatch/"]
    content {
      id     = "${trimsuffix(rule.value, "/")}-180-days"
      status = "Enabled"
      filter {
        prefix = rule.value
      }
      expiration {
        days = 180
      }
      noncurrent_version_expiration {
        noncurrent_days = 1
      }
    }
  }
  rule {
    id     = "cleanup"
    status = "Enabled"
    filter {}
    expiration {
      expired_object_delete_marker = true
    }
    abort_incomplete_multipart_upload {
      days_after_initiation = 1
    }
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "web" {
  bucket = aws_s3_bucket.this["web"].id
  rule {
    id     = "abort-multipart"
    status = "Enabled"
    filter {}
    abort_incomplete_multipart_upload {
      days_after_initiation = 1
    }
  }
}

# Browser uploads go straight to quarantine/ with presigned POSTs (doc 03 §8).
resource "aws_s3_bucket_cors_configuration" "private" {
  bucket = aws_s3_bucket.this["private"].id
  cors_rule {
    allowed_methods = ["POST", "PUT"]
    allowed_origins = ["https://${local.app_host}", "https://${local.admin_host}"]
    allowed_headers = ["*"]
    max_age_seconds = 3600
  }
}

# ------------------------------------------------------------ bucket policies

data "aws_iam_policy_document" "tls_only" {
  for_each = aws_s3_bucket.this
  statement {
    sid       = "DenyInsecureTransport"
    effect    = "Deny"
    actions   = ["s3:*"]
    resources = [each.value.arn, "${each.value.arn}/*"]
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

data "aws_iam_policy_document" "web" {
  source_policy_documents = [data.aws_iam_policy_document.tls_only["web"].json]
  statement {
    sid       = "CloudFrontRead"
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.this["web"].arn}/*"]
    principals {
      type        = "Service"
      identifiers = ["cloudfront.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "AWS:SourceArn"
      values   = [for d in aws_cloudfront_distribution.this : d.arn]
    }
  }
  # A missing asset returns 404 instead of 403.
  statement {
    sid       = "CloudFrontList"
    actions   = ["s3:ListBucket"]
    resources = [aws_s3_bucket.this["web"].arn]
    principals {
      type        = "Service"
      identifiers = ["cloudfront.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "AWS:SourceArn"
      values   = [for d in aws_cloudfront_distribution.this : d.arn]
    }
  }
}

data "aws_iam_policy_document" "published" {
  source_policy_documents = [data.aws_iam_policy_document.tls_only["published"].json]
  statement {
    sid       = "CloudFrontReadImages"
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.this["published"].arn}/img/*"]
    principals {
      type        = "Service"
      identifiers = ["cloudfront.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "AWS:SourceArn"
      values   = [aws_cloudfront_distribution.this["menus"].arn]
    }
  }
}

# Design §5.5: CloudFront (wildcard and apex) reads fallback/ and may list
# it (so a missing key is a 404); only the worker task role writes.
data "aws_iam_policy_document" "fallback" {
  source_policy_documents = [data.aws_iam_policy_document.tls_only["fallback"].json]
  statement {
    sid       = "CloudFrontReadFallback"
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.this["fallback"].arn}/fallback/*"]
    principals {
      type        = "Service"
      identifiers = ["cloudfront.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "AWS:SourceArn"
      values   = [aws_cloudfront_distribution.this["menus"].arn, aws_cloudfront_distribution.this["apex"].arn]
    }
  }
  statement {
    sid       = "CloudFrontListFallback"
    actions   = ["s3:ListBucket"]
    resources = [aws_s3_bucket.this["fallback"].arn]
    principals {
      type        = "Service"
      identifiers = ["cloudfront.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "AWS:SourceArn"
      values   = [aws_cloudfront_distribution.this["menus"].arn, aws_cloudfront_distribution.this["apex"].arn]
    }
    condition {
      test     = "StringLike"
      variable = "s3:prefix"
      values   = ["fallback/*"]
    }
  }
  statement {
    sid       = "OnlyWorkerWrites"
    effect    = "Deny"
    actions   = ["s3:PutObject", "s3:DeleteObject", "s3:DeleteObjectVersion"]
    resources = ["${aws_s3_bucket.this["fallback"].arn}/*"]
    principals {
      type        = "*"
      identifiers = ["*"]
    }
    condition {
      test     = "ArnNotLike"
      variable = "aws:PrincipalArn"
      values   = concat([aws_iam_role.task["worker"].arn], local.admin_principal_patterns)
    }
  }
}

data "aws_iam_policy_document" "private" {
  source_policy_documents = [data.aws_iam_policy_document.tls_only["private"].json]
  # Deletes need the platform-admin role (doc 10 §6.3), except quarantine/,
  # which the worker clears after validation.
  statement {
    sid     = "DeleteOnlyByAdmins"
    effect  = "Deny"
    actions = ["s3:DeleteObject", "s3:DeleteObjectVersion"]
    not_resources = [
      "${aws_s3_bucket.this["private"].arn}/quarantine/*",
    ]
    principals {
      type        = "*"
      identifiers = ["*"]
    }
    condition {
      test     = "ArnNotLike"
      variable = "aws:PrincipalArn"
      values   = local.admin_principal_patterns
    }
  }
}

data "aws_iam_policy_document" "logs" {
  source_policy_documents = [data.aws_iam_policy_document.tls_only["logs"].json]
  # Daily CloudWatch Logs export (doc 09 §5.2).
  statement {
    sid       = "CloudWatchLogsExportAcl"
    actions   = ["s3:GetBucketAcl"]
    resources = [aws_s3_bucket.this["logs"].arn]
    principals {
      type        = "Service"
      identifiers = ["logs.${local.region}.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [local.account_id]
    }
  }
  statement {
    sid       = "CloudWatchLogsExportWrite"
    actions   = ["s3:PutObject"]
    resources = ["${aws_s3_bucket.this["logs"].arn}/cloudwatch/*"]
    principals {
      type        = "Service"
      identifiers = ["logs.${local.region}.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "s3:x-amz-acl"
      values   = ["bucket-owner-full-control"]
    }
    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [local.account_id]
    }
  }
  statement {
    sid     = "DeleteOnlyByAdmins"
    effect  = "Deny"
    actions = ["s3:DeleteObject", "s3:DeleteObjectVersion", "s3:PutLifecycleConfiguration"]
    resources = [
      aws_s3_bucket.this["logs"].arn,
      "${aws_s3_bucket.this["logs"].arn}/*",
    ]
    principals {
      type        = "*"
      identifiers = ["*"]
    }
    condition {
      test     = "ArnNotLike"
      variable = "aws:PrincipalArn"
      values   = local.admin_principal_patterns
    }
  }
}

resource "aws_s3_bucket_policy" "this" {
  for_each = {
    web       = data.aws_iam_policy_document.web.json
    published = data.aws_iam_policy_document.published.json
    private   = data.aws_iam_policy_document.private.json
    fallback  = data.aws_iam_policy_document.fallback.json
    logs      = data.aws_iam_policy_document.logs.json
  }
  bucket     = aws_s3_bucket.this[each.key].id
  policy     = each.value
  depends_on = [aws_s3_bucket_public_access_block.this]
}
