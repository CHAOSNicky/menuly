# Staging only (D-92): the role of the staging create/destroy workflow. It
# can create and destroy exactly the resources of the runtime module, named
# menuly-staging* or tagged env=staging, and read and write only the
# staging-runtime state.

locals {
  runtime_role_enabled = var.env == "staging"
  state_bucket_arn     = "arn:aws:s3:::menuly-tfstate-${local.account_id}"
}

data "aws_iam_policy_document" "ci_runtime" {
  count = local.runtime_role_enabled ? 1 : 0

  statement {
    sid       = "StateObjects"
    actions   = ["s3:GetObject", "s3:PutObject", "s3:DeleteObject"]
    resources = ["${local.state_bucket_arn}/${var.env}-runtime/*"]
  }
  statement {
    sid       = "StateList"
    actions   = ["s3:ListBucket"]
    resources = [local.state_bucket_arn]
    condition {
      test     = "StringLike"
      variable = "s3:prefix"
      values   = ["${var.env}-runtime/*"]
    }
  }
  # Client-side state encryption and the RDS storage key.
  statement {
    sid       = "StateEncryption"
    actions   = ["kms:GenerateDataKey", "kms:Decrypt", "kms:DescribeKey"]
    resources = [data.aws_kms_key.env.arn]
  }
  statement {
    sid       = "RdsStorageKey"
    actions   = ["kms:CreateGrant", "kms:ReEncrypt*", "kms:GenerateDataKey*", "kms:Decrypt", "kms:DescribeKey"]
    resources = [data.aws_kms_key.env.arn]
    condition {
      test     = "StringEquals"
      variable = "kms:ViaService"
      values   = ["rds.${local.region}.amazonaws.com"]
    }
  }
  statement {
    sid     = "ReadInputs"
    actions = ["ssm:GetParameter", "ssm:GetParameters"]
    resources = [
      "${local.ssm_param_arn}/infra/outputs",
      "${local.ssm_param_arn}/migrator/db-master-password",
      "arn:aws:ssm:${local.region}::parameter/aws/service/ecs/optimized-ami/amazon-linux-2023/arm64/*",
    ]
  }
  statement {
    sid       = "DecryptMasterPassword"
    actions   = ["kms:Decrypt"]
    resources = [data.aws_kms_key.env.arn]
    condition {
      test     = "StringEquals"
      variable = "kms:ViaService"
      values   = ["ssm.${local.region}.amazonaws.com"]
    }
  }
  statement {
    sid = "Describe"
    actions = [
      "ec2:Describe*",
      "autoscaling:Describe*",
      "rds:Describe*",
      "rds:ListTagsForResource",
      "ecs:Describe*",
      "ecs:List*",
      "cloudwatch:DescribeAlarms",
      "cloudwatch:ListTagsForResource",
      "route53:GetChange",
      "route53:GetHostedZone",
      "route53:ListResourceRecordSets",
      "scheduler:GetSchedule",
      "sns:GetTopicAttributes",
    ]
    resources = ["*"]
  }

  # Compute: launch template, group, lifecycle hook, Elastic IP.
  statement {
    sid       = "CreateTaggedEc2"
    actions   = ["ec2:CreateLaunchTemplate", "ec2:AllocateAddress", "ec2:CreateTags"]
    resources = ["*"]
    condition {
      test     = "StringEquals"
      variable = "aws:RequestTag/env"
      values   = [var.env]
    }
  }
  statement {
    sid = "ManageTaggedEc2"
    actions = [
      "ec2:CreateLaunchTemplateVersion",
      "ec2:ModifyLaunchTemplate",
      "ec2:DeleteLaunchTemplate",
      "ec2:DeleteLaunchTemplateVersions",
      "ec2:ReleaseAddress",
      "ec2:DisassociateAddress",
      "ec2:CreateTags",
      "ec2:DeleteTags",
    ]
    resources = ["*"]
    condition {
      test     = "StringEquals"
      variable = "aws:ResourceTag/env"
      values   = [var.env]
    }
  }
  # Creating the group validates the launch template against the caller.
  statement {
    sid       = "LaunchFromTemplate"
    actions   = ["ec2:RunInstances"]
    resources = ["*"]
    condition {
      test     = "Bool"
      variable = "ec2:IsLaunchTemplateResource"
      values   = ["true"]
    }
  }
  statement {
    sid       = "PassInstanceRole"
    actions   = ["iam:PassRole"]
    resources = [aws_iam_role.instance.arn]
    condition {
      test     = "StringEquals"
      variable = "iam:PassedToService"
      values   = ["ec2.amazonaws.com"]
    }
  }
  statement {
    sid = "Group"
    actions = [
      "autoscaling:CreateAutoScalingGroup",
      "autoscaling:UpdateAutoScalingGroup",
      "autoscaling:DeleteAutoScalingGroup",
      "autoscaling:PutLifecycleHook",
      "autoscaling:DeleteLifecycleHook",
      "autoscaling:EnableMetricsCollection",
      "autoscaling:DisableMetricsCollection",
      "autoscaling:CreateOrUpdateTags",
      "autoscaling:DeleteTags",
      "autoscaling:SetInstanceProtection",
    ]
    resources = [local.asg_arn]
  }

  # Database: restore from the latest staging snapshot, delete with a final
  # snapshot, prune old snapshots (keep the last 2).
  statement {
    sid = "Database"
    actions = [
      "rds:CreateDBInstance",
      "rds:RestoreDBInstanceFromDBSnapshot",
      "rds:ModifyDBInstance",
      "rds:DeleteDBInstance",
      "rds:CreateDBSnapshot",
      "rds:DeleteDBSnapshot",
      "rds:AddTagsToResource",
      "rds:RemoveTagsFromResource",
      "rds:CreateEventSubscription",
      "rds:ModifyEventSubscription",
      "rds:DeleteEventSubscription",
    ]
    resources = [
      "arn:aws:rds:${local.region}:${local.account_id}:db:${local.db_identifier}",
      "arn:aws:rds:${local.region}:${local.account_id}:snapshot:${local.db_identifier}-*",
      "arn:aws:rds:${local.region}:${local.account_id}:subgrp:${aws_db_subnet_group.this.name}",
      "arn:aws:rds:${local.region}:${local.account_id}:pg:${aws_db_parameter_group.this.name}",
      "arn:aws:rds:${local.region}:${local.account_id}:og:default:postgres-17",
      "arn:aws:rds:${local.region}:${local.account_id}:es:${local.name}-*",
    ]
  }

  statement {
    sid       = "OriginRecord"
    actions   = ["route53:ChangeResourceRecordSets"]
    resources = ["arn:aws:route53:::hostedzone/${data.aws_route53_zone.root.zone_id}"]
    condition {
      test     = "ForAllValues:StringEquals"
      variable = "route53:ChangeResourceRecordSetsNormalizedRecordNames"
      values   = [local.origin_host]
    }
    condition {
      test     = "ForAllValues:StringEquals"
      variable = "route53:ChangeResourceRecordSetsRecordTypes"
      values   = ["A"]
    }
  }

  statement {
    sid       = "Alarms"
    actions   = ["cloudwatch:PutMetricAlarm", "cloudwatch:DeleteAlarms", "cloudwatch:TagResource", "cloudwatch:UntagResource"]
    resources = ["arn:aws:cloudwatch:${local.region}:${local.account_id}:alarm:${local.name}-*"]
  }

  statement {
    sid       = "Services"
    actions   = ["ecs:CreateService", "ecs:UpdateService", "ecs:DeleteService", "ecs:TagResource"]
    resources = ["arn:aws:ecs:${local.region}:${local.account_id}:service/${local.ecs_cluster_name}/*"]
  }

  statement {
    sid       = "RunWatchSchedule"
    actions   = ["scheduler:CreateSchedule", "scheduler:UpdateSchedule", "scheduler:DeleteSchedule", "scheduler:TagResource"]
    resources = ["arn:aws:scheduler:${local.region}:${local.account_id}:schedule/default/${local.name}-*"]
  }
  statement {
    sid       = "PassSchedulerRole"
    actions   = ["iam:PassRole"]
    resources = [aws_iam_role.scheduler.arn]
    condition {
      test     = "StringEquals"
      variable = "iam:PassedToService"
      values   = ["scheduler.amazonaws.com"]
    }
  }
}

resource "aws_iam_role_policy" "ci_runtime" {
  count  = local.runtime_role_enabled ? 1 : 0
  name   = "runtime"
  role   = aws_iam_role.ci["runtime"].id
  policy = data.aws_iam_policy_document.ci_runtime[0].json
}
