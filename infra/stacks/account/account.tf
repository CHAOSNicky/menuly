# Account-level guard rails at no charge.

resource "aws_s3_account_public_access_block" "this" {
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# New EBS volumes are encrypted with the AWS managed key (no key charge).
resource "aws_ebs_encryption_by_default" "this" {
  enabled = true
}

# IMDSv2 only, hop limit 1 for instances launched without explicit settings
# (the launch template also sets both, D-81).
resource "aws_ec2_instance_metadata_defaults" "this" {
  http_tokens                 = "required"
  http_put_response_hop_limit = 1
  http_endpoint               = "enabled"
  instance_metadata_tags      = "disabled"
}

# Session Manager is the only administrative access (no SSH, doc 10 §6.5).
# Sessions are logged to CloudWatch Logs (30 days, then the daily export).
resource "aws_cloudwatch_log_group" "ssm_sessions" {
  name              = "/menuly/shared/ssm-sessions"
  retention_in_days = 30
  tags = {
    component = "ssm"
  }
}

resource "aws_ssm_document" "session_preferences" {
  name            = "SSM-SessionManagerRunShell"
  document_type   = "Session"
  document_format = "JSON"
  content = jsonencode({
    schemaVersion = "1.0"
    description   = "Menuly Session Manager preferences: sessions logged to CloudWatch Logs"
    sessionType   = "Standard_Stream"
    inputs = {
      cloudWatchLogGroupName      = aws_cloudwatch_log_group.ssm_sessions.name
      cloudWatchEncryptionEnabled = false
      cloudWatchStreamingEnabled  = true
      s3BucketName                = ""
      kmsKeyId                    = ""
      runAsEnabled                = true
      runAsDefaultUser            = "ssm-user"
      idleSessionTimeout          = "20"
      maxSessionDuration          = "60"
      shellProfile = {
        linux   = ""
        windows = ""
      }
    }
  })
}

# Cost allocation tags (D-78). Enable after the first billed resources carry
# the tags; activation fails for tags AWS has not seen yet.
resource "aws_ce_cost_allocation_tag" "this" {
  for_each = var.activate_cost_allocation_tags ? toset(["app", "env", "component"]) : toset([])
  tag_key  = each.key
  status   = "Active"
}
