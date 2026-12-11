# GitHub Actions authenticates to AWS with OpenID Connect; no long-lived keys
# (D-24, D-74). Environment roles (deploy, operations, staging runtime) are in
# the environment module and trust only their GitHub environment.

resource "aws_iam_openid_connect_provider" "github" {
  url            = "https://token.actions.githubusercontent.com"
  client_id_list = ["sts.amazonaws.com"]
  tags = {
    component = "ci"
  }
}

# Builds on main push images to ECR. No environment, so the token's subject is
# the branch ref.
data "aws_iam_policy_document" "ci_image_trust" {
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
      values   = ["repo:${var.github_repository}:ref:refs/heads/main"]
    }
  }
}

resource "aws_iam_role" "ci_image" {
  name                 = "menuly-ci-image"
  description          = "GitHub Actions on main: build and push the API image"
  assume_role_policy   = data.aws_iam_policy_document.ci_image_trust.json
  max_session_duration = 3600
  tags = {
    component = "ci"
  }
}

data "aws_iam_policy_document" "ci_image" {
  statement {
    sid       = "EcrLogin"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"]
  }
  statement {
    sid = "PushApiImage"
    actions = [
      "ecr:BatchCheckLayerAvailability",
      "ecr:BatchGetImage",
      "ecr:CompleteLayerUpload",
      "ecr:DescribeImages",
      "ecr:InitiateLayerUpload",
      "ecr:PutImage",
      "ecr:UploadLayerPart",
    ]
    resources = [aws_ecr_repository.api.arn]
  }
}

resource "aws_iam_role_policy" "ci_image" {
  name   = "push-api-image"
  role   = aws_iam_role.ci_image.id
  policy = data.aws_iam_policy_document.ci_image.json
}
