# IAM for the instance, the ECS tasks and the environment's functions
# (D-81; design §2.3, §3.2, §3.5). Each ECS task has its own role; the
# instance role is reachable only from the host (IMDSv2, hop limit 1, plus
# the DOCKER-USER rule in the boot script).

locals {
  ssm_param_arn = "arn:aws:ssm:${local.region}:${local.account_id}:parameter${local.ssm_prefix}"
}

# ------------------------------------------------------------------ instance

data "aws_iam_policy_document" "ec2_trust" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["ec2.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "instance" {
  name               = "${local.name}-instance"
  description        = "Menuly ${var.env} ECS container instance (host only)"
  assume_role_policy = data.aws_iam_policy_document.ec2_trust.json
  tags = {
    component = "compute"
  }
}

# Design §3.5: the AWS managed ECS instance policy (agent, image pull,
# container logs) and Session Manager / Run Command / Patch Manager.
resource "aws_iam_role_policy_attachment" "instance_managed" {
  for_each = toset([
    "arn:aws:iam::aws:policy/service-role/AmazonEC2ContainerServiceforEC2Role",
    "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore",
  ])
  role       = aws_iam_role.instance.name
  policy_arn = each.value
}

data "aws_iam_policy_document" "instance" {
  # Readiness-gated Elastic IP move after an unplanned replacement (D-84).
  # The address carries menuly:role=origin and menuly:env=<env> (runtime).
  statement {
    sid       = "MoveOriginAddress"
    actions   = ["ec2:AssociateAddress"]
    resources = ["arn:aws:ec2:${local.region}:${local.account_id}:elastic-ip/*"]
    condition {
      test     = "StringEquals"
      variable = "aws:ResourceTag/menuly:role"
      values   = ["origin"]
    }
    condition {
      test     = "StringEquals"
      variable = "aws:ResourceTag/menuly:env"
      values   = [var.env]
    }
  }
  statement {
    sid       = "MoveOriginAddressToGroupInstance"
    actions   = ["ec2:AssociateAddress"]
    resources = ["arn:aws:ec2:${local.region}:${local.account_id}:instance/*"]
    condition {
      test     = "StringEquals"
      variable = "aws:ResourceTag/aws:autoscaling:groupName"
      values   = [local.asg_name]
    }
  }
  statement {
    sid       = "CompleteOwnLaunch"
    actions   = ["autoscaling:CompleteLifecycleAction"]
    resources = ["arn:aws:autoscaling:${local.region}:${local.account_id}:autoScalingGroup:*:autoScalingGroupName/${local.asg_name}"]
  }
  # Boot step 4: detect a planned replacement (another live container
  # instance, or a replacement run record).
  statement {
    sid       = "DetectPlannedReplacement"
    actions   = ["ecs:ListContainerInstances"]
    resources = ["arn:aws:ecs:${local.region}:${local.account_id}:cluster/${local.ecs_cluster_name}"]
  }
  statement {
    sid       = "DescribeClusterInstances"
    actions   = ["ecs:DescribeContainerInstances"]
    resources = ["arn:aws:ecs:${local.region}:${local.account_id}:container-instance/${local.ecs_cluster_name}/*"]
  }
  statement {
    sid       = "ReadReplacementRunRecord"
    actions   = ["ssm:GetParameter"]
    resources = ["${local.ssm_param_arn}/replacement/run"]
  }
  statement {
    sid       = "AbandonNotice"
    actions   = ["sns:Publish"]
    resources = [aws_sns_topic.alerts.arn]
  }
  # CloudWatch agent: memory and root-disk metrics (doc 09 §6; design §3.3).
  statement {
    sid       = "HostMetrics"
    actions   = ["cloudwatch:PutMetricData"]
    resources = ["*"]
    condition {
      test     = "StringEquals"
      variable = "cloudwatch:namespace"
      values   = [local.metric_namespace]
    }
  }
}

resource "aws_iam_role_policy" "instance" {
  name   = "menuly-host"
  role   = aws_iam_role.instance.id
  policy = data.aws_iam_policy_document.instance.json
}

resource "aws_iam_instance_profile" "instance" {
  name = "${local.name}-instance"
  role = aws_iam_role.instance.name
}

# --------------------------------------------------------------- ECS tasks

data "aws_iam_policy_document" "ecs_tasks_trust" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["ecs-tasks.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [local.account_id]
    }
    condition {
      test     = "ArnLike"
      variable = "aws:SourceArn"
      values   = ["arn:aws:ecs:${local.region}:${local.account_id}:*"]
    }
  }
}

locals {
  task_roles = {
    api      = "API service: configuration, origin certificate, presigned uploads, previews, email, emergency purge"
    worker   = "Worker: media pipeline, publishing copies, menu fallback copy, CDN log rollup, email"
    migrator = "One-off migration task: database master credential"
  }
}

resource "aws_iam_role" "task" {
  for_each           = local.task_roles
  name               = "${local.name}-${each.key}"
  description        = "Menuly ${var.env} ${each.value}"
  assume_role_policy = data.aws_iam_policy_document.ecs_tasks_trust.json
  tags = {
    component = each.key
  }
}

data "aws_iam_policy_document" "task_config" {
  for_each = local.task_roles
  statement {
    sid     = "OwnConfiguration"
    actions = ["ssm:GetParameter", "ssm:GetParameters", "ssm:GetParametersByPath"]
    resources = each.key == "migrator" ? [
      "${local.ssm_param_arn}/migrator",
      "${local.ssm_param_arn}/migrator/*",
      ] : [
      "${local.ssm_param_arn}/${each.key}",
      "${local.ssm_param_arn}/${each.key}/*",
      "${local.ssm_param_arn}/shared",
      "${local.ssm_param_arn}/shared/*",
    ]
  }
  statement {
    sid       = "DecryptThroughSsmAndSecretsManager"
    actions   = ["kms:Decrypt"]
    resources = [data.aws_kms_key.env.arn]
    condition {
      test     = "StringEquals"
      variable = "kms:ViaService"
      values = each.key == "api" ? [
        "ssm.${local.region}.amazonaws.com",
        "secretsmanager.${local.region}.amazonaws.com",
      ] : ["ssm.${local.region}.amazonaws.com"]
    }
  }
}

resource "aws_iam_role_policy" "task_config" {
  for_each = local.task_roles
  name     = "configuration"
  role     = aws_iam_role.task[each.key].id
  policy   = data.aws_iam_policy_document.task_config[each.key].json
}

data "aws_iam_policy_document" "task_api" {
  statement {
    sid       = "OriginCertificate"
    actions   = ["secretsmanager:GetSecretValue"]
    resources = [aws_secretsmanager_secret.origin_tls.arn]
  }
  # Presigned uploads go only to quarantine/ (doc 10 §6.5).
  statement {
    sid       = "PresignUploads"
    actions   = ["s3:PutObject"]
    resources = ["${aws_s3_bucket.this["private"].arn}/quarantine/*"]
  }
  # Expiring signed preview links and evidence downloads (D-21).
  statement {
    sid     = "SignedPreviews"
    actions = ["s3:GetObject"]
    resources = [
      "${aws_s3_bucket.this["private"].arn}/renditions/*",
      "${aws_s3_bucket.this["private"].arn}/evidence/*",
    ]
  }
  statement {
    sid       = "SendEmail"
    actions   = ["ses:SendEmail", "ses:SendRawEmail"]
    resources = [aws_sesv2_email_identity.this.arn]
  }
  # Targeted, audited emergency purge (D-46).
  statement {
    sid       = "EmergencyPurge"
    actions   = ["cloudfront:CreateInvalidation", "cloudfront:GetInvalidation"]
    resources = [aws_cloudfront_distribution.this["menus"].arn]
  }
}

data "aws_iam_policy_document" "task_worker" {
  statement {
    sid = "MediaPipeline"
    actions = [
      "s3:GetObject",
      "s3:PutObject",
      "s3:DeleteObject",
    ]
    resources = ["${aws_s3_bucket.this["private"].arn}/*"]
  }
  statement {
    sid       = "ListPrivate"
    actions   = ["s3:ListBucket"]
    resources = [aws_s3_bucket.this["private"].arn]
  }
  statement {
    sid       = "PublishRenditions"
    actions   = ["s3:GetObject", "s3:PutObject"]
    resources = ["${aws_s3_bucket.this["published"].arn}/img/*"]
  }
  # Menu fallback copy (design §5.3): conditional writes, HEAD, slug-change
  # deletes, reconciliation.
  statement {
    sid       = "FallbackCopy"
    actions   = ["s3:GetObject", "s3:PutObject", "s3:DeleteObject"]
    resources = ["${aws_s3_bucket.this["fallback"].arn}/fallback/*"]
  }
  statement {
    sid       = "ListFallback"
    actions   = ["s3:ListBucket"]
    resources = [aws_s3_bucket.this["fallback"].arn]
    condition {
      test     = "StringLike"
      variable = "s3:prefix"
      values   = ["fallback/*"]
    }
  }
  # Nightly CDN rollup (doc 09 §5.4); each read is a CloudTrail data event.
  statement {
    sid       = "ReadCdnLogs"
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.this["logs"].arn}/cloudfront/*"]
  }
  statement {
    sid       = "ListCdnLogs"
    actions   = ["s3:ListBucket"]
    resources = [aws_s3_bucket.this["logs"].arn]
    condition {
      test     = "StringLike"
      variable = "s3:prefix"
      values   = ["cloudfront/*"]
    }
  }
  statement {
    sid       = "SendEmail"
    actions   = ["ses:SendEmail", "ses:SendRawEmail"]
    resources = [aws_sesv2_email_identity.this.arn]
  }
}

resource "aws_iam_role_policy" "task_api" {
  name   = "api"
  role   = aws_iam_role.task["api"].id
  policy = data.aws_iam_policy_document.task_api.json
}

resource "aws_iam_role_policy" "task_worker" {
  name   = "worker"
  role   = aws_iam_role.task["worker"].id
  policy = data.aws_iam_policy_document.task_worker.json
}

# ---------------------------------------------------------------- functions

data "aws_iam_policy_document" "lambda_trust" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["lambda.amazonaws.com"]
    }
  }
}

locals {
  functions = {
    origincert = "Origin certificate renewal (Let's Encrypt DNS-01)"
    logexport  = "Daily CloudWatch Logs export to S3"
    runwatch   = "Replacement run-record age metric"
    uptime     = "5-minute uptime check (D-92)"
  }
  enabled_functions = { for k, v in local.functions : k => v if k != "uptime" || var.uptime_check_enabled }
}

resource "aws_iam_role" "lambda" {
  for_each           = local.enabled_functions
  name               = "${local.name}-fn-${each.key}"
  description        = "Menuly ${var.env} function: ${each.value}"
  assume_role_policy = data.aws_iam_policy_document.lambda_trust.json
  tags = {
    component = each.key
  }
}

data "aws_iam_policy_document" "lambda_logs" {
  for_each = local.enabled_functions
  statement {
    actions   = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["${aws_cloudwatch_log_group.function[each.key].arn}:*"]
  }
}

data "aws_iam_policy_document" "lambda_origincert" {
  source_policy_documents = [data.aws_iam_policy_document.lambda_logs["origincert"].json]
  statement {
    sid       = "WriteSecretVersions"
    actions   = ["secretsmanager:DescribeSecret", "secretsmanager:PutSecretValue", "secretsmanager:TagResource"]
    resources = [aws_secretsmanager_secret.origin_tls.arn]
  }
  statement {
    sid       = "EncryptSecret"
    actions   = ["kms:GenerateDataKey", "kms:Encrypt"]
    resources = [data.aws_kms_key.env.arn]
    condition {
      test     = "StringEquals"
      variable = "kms:ViaService"
      values   = ["secretsmanager.${local.region}.amazonaws.com"]
    }
  }
  # DNS-01: only the TXT record _acme-challenge.<origin host> (design §2.3).
  statement {
    sid       = "AcmeChallengeRecord"
    actions   = ["route53:ChangeResourceRecordSets"]
    resources = ["arn:aws:route53:::hostedzone/${data.aws_route53_zone.root.zone_id}"]
    condition {
      test     = "ForAllValues:StringEquals"
      variable = "route53:ChangeResourceRecordSetsNormalizedRecordNames"
      values   = ["_acme-challenge.${local.origin_host}"]
    }
    condition {
      test     = "ForAllValues:StringEquals"
      variable = "route53:ChangeResourceRecordSetsRecordTypes"
      values   = ["TXT"]
    }
  }
  statement {
    sid       = "AcmeChallengeStatus"
    actions   = ["route53:GetChange"]
    resources = ["arn:aws:route53:::change/*"]
  }
  statement {
    sid       = "AcmeChallengeLookup"
    actions   = ["route53:ListResourceRecordSets"]
    resources = ["arn:aws:route53:::hostedzone/${data.aws_route53_zone.root.zone_id}"]
  }
}

data "aws_iam_policy_document" "lambda_logexport" {
  source_policy_documents = [data.aws_iam_policy_document.lambda_logs["logexport"].json]
  statement {
    sid       = "ExportLogGroups"
    actions   = ["logs:CreateExportTask"]
    resources = [for g in local.export_log_groups : "arn:aws:logs:${local.region}:${local.account_id}:log-group:${g}:*"]
  }
  statement {
    sid       = "WatchExportTasks"
    actions   = ["logs:DescribeExportTasks"]
    resources = ["*"]
  }
}

data "aws_iam_policy_document" "lambda_runwatch" {
  source_policy_documents = [data.aws_iam_policy_document.lambda_logs["runwatch"].json]
  statement {
    sid       = "ReadRunRecord"
    actions   = ["ssm:GetParameter"]
    resources = ["${local.ssm_param_arn}/replacement/run"]
  }
  statement {
    sid       = "PublishAge"
    actions   = ["cloudwatch:PutMetricData"]
    resources = ["*"]
    condition {
      test     = "StringEquals"
      variable = "cloudwatch:namespace"
      values   = [local.metric_namespace]
    }
  }
}

data "aws_iam_policy_document" "lambda_uptime" {
  count                   = var.uptime_check_enabled ? 1 : 0
  source_policy_documents = [data.aws_iam_policy_document.lambda_logs["uptime"].json]
  statement {
    sid       = "ReadTargets"
    actions   = ["ssm:GetParameter"]
    resources = ["${local.ssm_param_arn}/uptime/targets"]
  }
  statement {
    sid       = "PublishFailures"
    actions   = ["cloudwatch:PutMetricData"]
    resources = ["*"]
    condition {
      test     = "StringEquals"
      variable = "cloudwatch:namespace"
      values   = [local.metric_namespace]
    }
  }
}

resource "aws_iam_role_policy" "lambda" {
  for_each = local.enabled_functions
  name     = each.key
  role     = aws_iam_role.lambda[each.key].id
  policy = {
    origincert = data.aws_iam_policy_document.lambda_origincert.json
    logexport  = data.aws_iam_policy_document.lambda_logexport.json
    runwatch   = data.aws_iam_policy_document.lambda_runwatch.json
    uptime     = var.uptime_check_enabled ? data.aws_iam_policy_document.lambda_uptime[0].json : ""
  }[each.key]
}

# ---------------------------------------------------------------- scheduler

data "aws_iam_policy_document" "scheduler_trust" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["scheduler.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [local.account_id]
    }
  }
}

resource "aws_iam_role" "scheduler" {
  name               = "${local.name}-scheduler"
  description        = "EventBridge Scheduler: start the Menuly ${var.env} functions"
  assume_role_policy = data.aws_iam_policy_document.scheduler_trust.json
  tags = {
    component = "observability"
  }
}

data "aws_iam_policy_document" "scheduler" {
  statement {
    actions   = ["lambda:InvokeFunction"]
    resources = [for f in aws_lambda_function.ops : f.arn]
  }
}

resource "aws_iam_role_policy" "scheduler" {
  name   = "invoke-functions"
  role   = aws_iam_role.scheduler.id
  policy = data.aws_iam_policy_document.scheduler.json
}
