# GitHub Actions authenticate with OpenID Connect; no long-lived keys (D-74).
#   menuly-release            main branch: upload release packages
#   menuly-production-deploy  protected `production` environment (P9):
#                             run Menuly-Deploy on the instance

resource "aws_iam_openid_connect_provider" "github" {
  url            = "https://token.actions.githubusercontent.com"
  client_id_list = ["sts.amazonaws.com"]
}

# The subject claim names the owner and repository with their immutable IDs
# (repo:owner@id/name@id:...), so a renamed or re-created repository with
# the same name cannot assume these roles.
data "aws_iam_policy_document" "github_trust" {
  for_each = {
    release = "repo:${var.github_repository}:ref:refs/heads/main"
    deploy  = "repo:${var.github_repository}:environment:production"
  }
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]
    principals {
      type        = "Federated"
      identifiers = [aws_iam_openid_connect_provider.github.arn]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = [each.value]
    }
  }
}

resource "aws_iam_role" "release" {
  name                 = "menuly-release"
  description          = "GitHub Actions on main: upload release packages"
  assume_role_policy   = data.aws_iam_policy_document.github_trust["release"].json
  max_session_duration = 3600
}

data "aws_iam_policy_document" "release" {
  statement {
    actions   = ["s3:PutObject", "s3:GetObject"]
    resources = ["${aws_s3_bucket.data.arn}/releases/*"]
  }
  # Lighthouse CI and axe summaries per build (doc 09 §5.3), kept indefinitely.
  statement {
    sid       = "CiMetrics"
    actions   = ["s3:PutObject"]
    resources = ["${aws_s3_bucket.data.arn}/reports/ci/*"]
  }
}

resource "aws_iam_role_policy" "release" {
  name   = "release"
  role   = aws_iam_role.release.id
  policy = data.aws_iam_policy_document.release.json
}

resource "aws_iam_role" "deploy" {
  name                 = "menuly-production-deploy"
  description          = "GitHub Actions (environment production): run Menuly-Deploy"
  assume_role_policy   = data.aws_iam_policy_document.github_trust["deploy"].json
  max_session_duration = 3600
}

data "aws_iam_policy_document" "deploy" {
  statement {
    sid     = "RunDeployDocumentOnTheInstance"
    actions = ["ssm:SendCommand"]
    resources = [
      aws_ssm_document.deploy.arn,
      aws_instance.this.arn,
    ]
  }
  statement {
    sid       = "CommandResults"
    actions   = ["ssm:GetCommandInvocation", "ssm:ListCommandInvocations"]
    resources = ["*"]
  }
  statement {
    sid       = "CheckRelease"
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.data.arn}/releases/*"]
  }
  statement {
    sid       = "CurrentRelease"
    actions   = ["ssm:GetParameter"]
    resources = ["${local.param_arn}/release/current"]
  }
}

resource "aws_iam_role_policy" "deploy" {
  name   = "deploy"
  role   = aws_iam_role.deploy.id
  policy = data.aws_iam_policy_document.deploy.json
}
