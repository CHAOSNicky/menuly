# Instance role (D-95). API and worker share it (no containers, so no
# per-process roles): it is kept narrow and the accepted risk is in doc 10 §7.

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
  assume_role_policy = data.aws_iam_policy_document.ec2_trust.json
}

resource "aws_iam_instance_profile" "instance" {
  name = "${local.name}-instance"
  role = aws_iam_role.instance.name
}

# Session Manager and Run Command (no SSH, D-74).
resource "aws_iam_role_policy_attachment" "ssm_core" {
  role       = aws_iam_role.instance.name
  policy_arn = "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore"
}

locals {
  param_arn = "arn:aws:ssm:${local.region}:${local.account_id}:parameter${local.ssm_prefix}"
}

data "aws_iam_policy_document" "instance" {
  # Application settings and keys (SecureString with the AWS-managed key).
  statement {
    sid       = "ReadParameters"
    actions   = ["ssm:GetParameter", "ssm:GetParameters", "ssm:GetParametersByPath"]
    resources = ["${local.param_arn}/app", "${local.param_arn}/app/*", "${local.param_arn}/release/current"]
  }
  statement {
    sid       = "RecordCurrentRelease"
    actions   = ["ssm:PutParameter"]
    resources = ["${local.param_arn}/release/current"]
  }

  statement {
    sid       = "ListOwnPrefixes"
    actions   = ["s3:ListBucket"]
    resources = [aws_s3_bucket.data.arn]
    condition {
      test     = "StringLike"
      variable = "s3:prefix"
      values   = ["media/*", "backups/db/*", "releases/*", "reports/*"]
    }
  }
  statement {
    sid       = "Media"
    actions   = ["s3:GetObject", "s3:PutObject", "s3:DeleteObject"]
    resources = ["${aws_s3_bucket.data.arn}/media/*"]
  }
  statement {
    sid       = "DatabaseDumps"
    actions   = ["s3:GetObject", "s3:PutObject"]
    resources = ["${aws_s3_bucket.data.arn}/backups/db/*"]
  }
  statement {
    sid       = "LogArchives"
    actions   = ["s3:PutObject"]
    resources = ["${aws_s3_bucket.data.arn}/logs/*"]
  }
  statement {
    sid       = "Reports"
    actions   = ["s3:GetObject", "s3:PutObject"]
    resources = ["${aws_s3_bucket.data.arn}/reports/*"]
  }
  statement {
    sid       = "Releases"
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.data.arn}/releases/*"]
  }

  statement {
    sid       = "SendMail"
    actions   = ["ses:SendEmail", "ses:SendRawEmail"]
    resources = [aws_sesv2_email_identity.this.arn]
  }
  statement {
    sid       = "Alerts"
    actions   = ["sns:Publish"]
    resources = [aws_sns_topic.alerts.arn]
  }
}

resource "aws_iam_role_policy" "instance" {
  name   = "menuly"
  role   = aws_iam_role.instance.id
  policy = data.aws_iam_policy_document.instance.json
}
