# Secrets and configuration (D-24b, D-24c, D-87; design §2).
#
# - Origin certificate and key: one Secrets Manager secret, created here
#   WITHOUT a value; the renewal function writes every version. Readable only
#   by the API task role, writable only by the renewal function role, which
#   learns the expiry from the secret's `menuly:not-after` tag (DescribeSecret)
#   and never reads the key.
# - Application configuration and secrets: SSM Parameter Store under
#   /menuly/<env>/{api,worker,migrator,shared}/..., each task reading its own
#   path with its own role. Values are added by an administrator or by T4+
#   code paths, never committed.
# - Database master password: generated without entering OpenTofu state
#   (ephemeral value, write-only argument) and stored as a SecureString that
#   only the migrator role and administrators can read.

resource "aws_secretsmanager_secret" "origin_tls" {
  name                    = "menuly/${var.env}/origin-tls"
  description             = "Origin TLS certificate chain and private key for ${local.origin_host} (D-24c). Written only by the renewal function."
  kms_key_id              = data.aws_kms_key.env.arn
  recovery_window_in_days = 7
  tags = {
    component = "origin-tls"
  }
}

data "aws_iam_policy_document" "origin_tls" {
  statement {
    sid    = "DenyReadExceptApiTask"
    effect = "Deny"
    actions = [
      "secretsmanager:GetSecretValue",
    ]
    resources = ["*"]
    principals {
      type        = "*"
      identifiers = ["*"]
    }
    condition {
      test     = "ArnNotEquals"
      variable = "aws:PrincipalArn"
      values   = [aws_iam_role.task["api"].arn]
    }
  }
  statement {
    sid    = "DenyWriteExceptRenewal"
    effect = "Deny"
    actions = [
      "secretsmanager:PutSecretValue",
      "secretsmanager:UpdateSecret",
      "secretsmanager:UpdateSecretVersionStage",
      "secretsmanager:TagResource",
      "secretsmanager:UntagResource",
    ]
    resources = ["*"]
    principals {
      type        = "*"
      identifiers = ["*"]
    }
    condition {
      test     = "ArnNotEquals"
      variable = "aws:PrincipalArn"
      values   = [aws_iam_role.lambda["origincert"].arn]
    }
  }
  # Changing this policy needs an administrator (and raises an alert,
  # alerts.tf).
  statement {
    sid    = "DenyPolicyChangeExceptAdmins"
    effect = "Deny"
    actions = [
      "secretsmanager:PutResourcePolicy",
      "secretsmanager:DeleteResourcePolicy",
      "secretsmanager:DeleteSecret",
    ]
    resources = ["*"]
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
}

resource "aws_secretsmanager_secret_policy" "origin_tls" {
  secret_arn          = aws_secretsmanager_secret.origin_tls.arn
  policy              = data.aws_iam_policy_document.origin_tls.json
  block_public_policy = true
}

# Secret shared with CloudFront: the API rejects requests without it.
resource "aws_ssm_parameter" "origin_verify" {
  name        = "${local.ssm_prefix}/api/origin-verify-header"
  description = "Value of X-Menuly-Origin-Verify sent by CloudFront to the API origin"
  type        = "SecureString"
  key_id      = data.aws_kms_key.env.arn
  value       = random_password.origin_verify.result
  tags = {
    component = "api"
  }
}

ephemeral "random_password" "db_master" {
  length           = 40
  special          = true
  override_special = "-_.~"
}

resource "aws_ssm_parameter" "db_master_password" {
  name             = "${local.ssm_prefix}/migrator/db-master-password"
  description      = "RDS master password (break-glass and migrations until T4 adds narrower database roles)"
  type             = "SecureString"
  key_id           = data.aws_kms_key.env.arn
  value_wo         = ephemeral.random_password.db_master.result
  value_wo_version = 1
  tags = {
    component = "database"
  }
}

# Uptime check targets (D-92): JSON list maintained by the team.
resource "aws_ssm_parameter" "uptime_targets" {
  count       = var.uptime_check_enabled ? 1 : 0
  name        = "${local.ssm_prefix}/uptime/targets"
  description = "Uptime check targets: [{\"restaurant_id\",\"slug\",\"qr_code\",\"expected_name\"}]"
  type        = "String"
  value       = "[]"
  tags = {
    component = "observability"
  }
  lifecycle {
    ignore_changes = [value]
  }
}

# Non-secret outputs the runtime stack and the workflows read (so they need
# no access to this stack's state).
resource "aws_ssm_parameter" "outputs" {
  name        = "${local.ssm_prefix}/infra/outputs"
  description = "Menuly ${var.env} environment outputs for the runtime stack and workflows"
  type        = "String"
  tier        = "Standard"
  value = jsonencode({
    env                     = var.env
    account_id              = local.account_id
    env_domain              = local.env_domain
    origin_host             = local.origin_host
    zone_id                 = data.aws_route53_zone.root.zone_id
    vpc_id                  = aws_vpc.this.id
    public_subnet_ids       = aws_subnet.public[*].id
    origin_security_group   = aws_security_group.origin.id
    database_security_group = aws_security_group.database.id
    db_subnet_group         = aws_db_subnet_group.this.name
    db_parameter_group      = aws_db_parameter_group.this.name
    db_identifier           = local.db_identifier
    db_master_password_ssm  = aws_ssm_parameter.db_master_password.name
    kms_key_arn             = data.aws_kms_key.env.arn
    ecs_cluster_name        = aws_ecs_cluster.this.name
    ecs_cluster_arn         = aws_ecs_cluster.this.arn
    asg_name                = local.asg_name
    instance_profile_arn    = aws_iam_instance_profile.instance.arn
    instance_role_arn       = aws_iam_role.instance.arn
    task_role_arns          = { for k, r in aws_iam_role.task : k => r.arn }
    alerts_topic_arn        = aws_sns_topic.alerts.arn
    metric_namespace        = local.metric_namespace
    runwatch_function_arn   = aws_lambda_function.ops["runwatch"].arn
    scheduler_role_arn      = aws_iam_role.scheduler.arn
    log_groups              = { for k, g in aws_cloudwatch_log_group.app : k => g.name }
    rds_log_group           = aws_cloudwatch_log_group.rds.name
    replacement_run_param   = "${local.ssm_prefix}/replacement/run"
    buckets                 = local.bucket
    distribution_ids        = { for k, d in aws_cloudfront_distribution.this : k => d.id }
    ecr_repository_url      = var.ecr_repository_url
  })
  tags = {
    component = "infra"
  }
}
