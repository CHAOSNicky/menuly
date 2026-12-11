# GitHub Actions roles of this environment (D-74, D-80; design §3.3-3.6).
# Each trusts only jobs that run in the GitHub environment of the same name
# (protected environments, P9). No role can read the origin secret.
#
#   deploy   ECS service-update deploys, migrations, image pre-pull and
#            cleanup, error pages and app bundles to S3
#   ops      planned instance replacement and reconciliation
#   runtime  staging only: create and destroy the on-demand runtime stack
#            (D-92); production's runtime is applied by an administrator

locals {
  ecs_cluster_arn = "arn:aws:ecs:${local.region}:${local.account_id}:cluster/${local.ecs_cluster_name}"
  asg_arn         = "arn:aws:autoscaling:${local.region}:${local.account_id}:autoScalingGroup:*:autoScalingGroupName/${local.asg_name}"
  ssm_documents   = ["Menuly-PullImage", "Menuly-ReadinessCheck", "Menuly-PruneImages"]
  ci_roles        = var.env == "staging" ? ["deploy", "ops", "runtime"] : ["deploy", "ops"]
}

data "aws_iam_policy_document" "github_trust" {
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]
    principals {
      type        = "Federated"
      identifiers = [var.github_oidc_provider_arn]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = ["repo:${var.github_repository}:environment:${var.env}"]
    }
  }
}

resource "aws_iam_role" "ci" {
  for_each             = toset(local.ci_roles)
  name                 = "${local.name}-${each.key}"
  description          = "GitHub Actions (environment ${var.env}): ${each.key}"
  assume_role_policy   = data.aws_iam_policy_document.github_trust.json
  max_session_duration = 3600
  tags = {
    component = "ci"
  }
}

# Shared by deploy and ops: read outputs, run the Menuly SSM documents on
# this environment's instances, notify.
data "aws_iam_policy_document" "ci_common" {
  statement {
    sid       = "ReadOutputs"
    actions   = ["ssm:GetParameter"]
    resources = ["${local.ssm_param_arn}/infra/outputs"]
  }
  statement {
    sid       = "RunMenulyDocuments"
    actions   = ["ssm:SendCommand"]
    resources = [for d in local.ssm_documents : "arn:aws:ssm:${local.region}:${local.account_id}:document/${d}"]
  }
  statement {
    sid       = "OnlyThisEnvironmentsInstances"
    actions   = ["ssm:SendCommand"]
    resources = ["arn:aws:ec2:${local.region}:${local.account_id}:instance/*"]
    condition {
      test     = "StringEquals"
      variable = "ssm:resourceTag/aws:autoscaling:groupName"
      values   = [local.asg_name]
    }
  }
  statement {
    sid       = "CommandResults"
    actions   = ["ssm:GetCommandInvocation", "ssm:ListCommandInvocations", "ssm:ListCommands"]
    resources = ["*"]
  }
  statement {
    sid = "ReadEcs"
    actions = [
      "ecs:DescribeServices",
      "ecs:DescribeTasks",
      "ecs:ListTasks",
      "ecs:DescribeContainerInstances",
      "ecs:ListContainerInstances",
      "ecs:DescribeTaskDefinition",
      "ecs:ListTaskDefinitions",
      "ec2:DescribeInstances",
      "ec2:DescribeAddresses",
      "ec2:DescribeNetworkInterfaces",
      "autoscaling:DescribeAutoScalingGroups",
      "autoscaling:DescribeScalingActivities",
      "autoscaling:DescribeLifecycleHooks",
    ]
    resources = ["*"]
  }
  statement {
    sid       = "Notify"
    actions   = ["sns:Publish"]
    resources = [aws_sns_topic.alerts.arn]
  }
}

data "aws_iam_policy_document" "ci_deploy" {
  source_policy_documents = [data.aws_iam_policy_document.ci_common.json]
  statement {
    sid       = "EcrLogin"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"]
  }
  # Records the deploy on the image (deployed-<env>-<n> tag keeps it in the
  # ECR retention window).
  statement {
    sid       = "TagDeployedImage"
    actions   = ["ecr:BatchGetImage", "ecr:DescribeImages", "ecr:PutImage"]
    resources = [var.ecr_repository_arn]
  }
  statement {
    sid       = "RegisterTaskDefinitions"
    actions   = ["ecs:RegisterTaskDefinition"]
    resources = ["*"]
  }
  # The task definitions carry app/env/component tags (infra/ecs/*.json).
  statement {
    sid       = "TagNewTaskDefinitions"
    actions   = ["ecs:TagResource"]
    resources = ["arn:aws:ecs:${local.region}:${local.account_id}:task-definition/${local.name}-*:*"]
    condition {
      test     = "StringEquals"
      variable = "ecs:CreateAction"
      values   = ["RegisterTaskDefinition"]
    }
  }
  statement {
    sid       = "UpdateServices"
    actions   = ["ecs:UpdateService"]
    resources = ["arn:aws:ecs:${local.region}:${local.account_id}:service/${local.ecs_cluster_name}/*"]
  }
  statement {
    sid       = "RunMigration"
    actions   = ["ecs:RunTask"]
    resources = ["arn:aws:ecs:${local.region}:${local.account_id}:task-definition/${local.name}-migrate:*"]
    condition {
      test     = "ArnEquals"
      variable = "ecs:cluster"
      values   = [local.ecs_cluster_arn]
    }
  }
  statement {
    sid       = "PassTaskRoles"
    actions   = ["iam:PassRole"]
    resources = [for r in aws_iam_role.task : r.arn]
    condition {
      test     = "StringEquals"
      variable = "iam:PassedToService"
      values   = ["ecs-tasks.amazonaws.com"]
    }
  }
  statement {
    sid       = "WebBundlesAndErrorPages"
    actions   = ["s3:PutObject", "s3:DeleteObject", "s3:GetObject"]
    resources = ["${aws_s3_bucket.this["web"].arn}/*"]
  }
  statement {
    sid       = "ListWeb"
    actions   = ["s3:ListBucket"]
    resources = [aws_s3_bucket.this["web"].arn]
  }
  statement {
    sid       = "InvalidateAfterWebDeploy"
    actions   = ["cloudfront:CreateInvalidation", "cloudfront:GetInvalidation"]
    resources = [for d in aws_cloudfront_distribution.this : d.arn]
  }
  # Deploy diagnostics: the application's shutdown and listening log lines
  # (design §3.9).
  statement {
    sid       = "ReadApiLogs"
    actions   = ["logs:FilterLogEvents"]
    resources = ["${aws_cloudwatch_log_group.app["api"].arn}:*"]
  }
  statement {
    sid       = "CiMetrics"
    actions   = ["s3:PutObject"]
    resources = ["${aws_s3_bucket.this["private"].arn}/ci-metrics/*"]
  }
}

data "aws_iam_policy_document" "ci_ops" {
  source_policy_documents = [data.aws_iam_policy_document.ci_common.json]
  statement {
    sid = "DriveTheGroup"
    actions = [
      "autoscaling:UpdateAutoScalingGroup",
      "autoscaling:SetInstanceProtection",
      "autoscaling:SuspendProcesses",
      "autoscaling:ResumeProcesses",
      "autoscaling:TerminateInstanceInAutoScalingGroup",
      "autoscaling:CompleteLifecycleAction",
      "autoscaling:RecordLifecycleActionHeartbeat",
    ]
    resources = [local.asg_arn]
  }
  statement {
    sid       = "EcsDuringReplacement"
    actions   = ["ecs:UpdateService"]
    resources = ["arn:aws:ecs:${local.region}:${local.account_id}:service/${local.ecs_cluster_name}/*"]
  }
  statement {
    sid       = "DrainContainerInstances"
    actions   = ["ecs:UpdateContainerInstancesState"]
    resources = ["arn:aws:ecs:${local.region}:${local.account_id}:container-instance/${local.ecs_cluster_name}/*"]
  }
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
    sid       = "GroupInstances"
    actions   = ["ec2:AssociateAddress", "ec2:CreateTags"]
    resources = ["arn:aws:ec2:${local.region}:${local.account_id}:instance/*"]
    condition {
      test     = "StringEquals"
      variable = "aws:ResourceTag/aws:autoscaling:groupName"
      values   = [local.asg_name]
    }
  }
  # Step 1 of a planned replacement: a new launch template version (new AMI
  # or instance type) becomes the default.
  statement {
    sid = "LaunchTemplateVersions"
    actions = [
      "ec2:CreateLaunchTemplateVersion",
      "ec2:ModifyLaunchTemplate",
    ]
    resources = ["arn:aws:ec2:${local.region}:${local.account_id}:launch-template/*"]
    condition {
      test     = "StringEquals"
      variable = "aws:ResourceTag/env"
      values   = [var.env]
    }
  }
  statement {
    sid       = "ReadLaunchTemplates"
    actions   = ["ec2:DescribeLaunchTemplates", "ec2:DescribeLaunchTemplateVersions", "ec2:DescribeImages"]
    resources = ["*"]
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
    sid       = "RecommendedAmi"
    actions   = ["ssm:GetParameter", "ssm:GetParameters"]
    resources = ["arn:aws:ssm:${local.region}::parameter/aws/service/ecs/optimized-ami/amazon-linux-2023/arm64/*"]
  }
  # Run record (design §3.8.4), written before each mutating step.
  statement {
    sid       = "RunRecord"
    actions   = ["ssm:GetParameter", "ssm:PutParameter", "ssm:DeleteParameter"]
    resources = ["${local.ssm_param_arn}/replacement/run"]
  }
}

resource "aws_iam_role_policy" "ci_deploy" {
  name   = "deploy"
  role   = aws_iam_role.ci["deploy"].id
  policy = data.aws_iam_policy_document.ci_deploy.json
}

resource "aws_iam_role_policy" "ci_ops" {
  name   = "ops"
  role   = aws_iam_role.ci["ops"].id
  policy = data.aws_iam_policy_document.ci_ops.json
}
