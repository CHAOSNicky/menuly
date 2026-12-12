# Phase-1 monitoring (D-95, doc 09 §7.2): the alerts topic, the uptime check
# (D-92 item 2, kept) with its one metric and alarm, and the account budget.
# The two EC2 status alarms are in compute.tf; on-instance checks publish to
# the same topic (menuly-watch).

resource "aws_sns_topic" "alerts" {
  name = "${local.name}-alerts"
}

resource "aws_sns_topic_subscription" "alerts" {
  for_each  = toset(var.alert_emails)
  topic_arn = aws_sns_topic.alerts.arn
  protocol  = "email"
  endpoint  = each.value
}

data "aws_iam_policy_document" "alerts_topic" {
  statement {
    sid       = "CloudWatchAlarms"
    actions   = ["sns:Publish"]
    resources = [aws_sns_topic.alerts.arn]
    principals {
      type        = "Service"
      identifiers = ["cloudwatch.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [local.account_id]
    }
  }
}

resource "aws_sns_topic_policy" "alerts" {
  arn    = aws_sns_topic.alerts.arn
  policy = data.aws_iam_policy_document.alerts_topic.json
}

# ------------------------------------------------------------ uptime check

data "aws_iam_policy_document" "lambda_trust" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["lambda.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "uptime" {
  name               = "${local.name}-uptime"
  assume_role_policy = data.aws_iam_policy_document.lambda_trust.json
}

resource "aws_cloudwatch_log_group" "uptime" {
  name              = "/aws/lambda/${local.name}-uptime"
  retention_in_days = 7
}

data "aws_iam_policy_document" "uptime" {
  statement {
    actions   = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["${aws_cloudwatch_log_group.uptime.arn}:*"]
  }
  statement {
    actions   = ["ssm:GetParameter"]
    resources = [aws_ssm_parameter.uptime_targets.arn]
  }
  statement {
    actions   = ["cloudwatch:PutMetricData"]
    resources = ["*"]
    condition {
      test     = "StringEquals"
      variable = "cloudwatch:namespace"
      values   = [local.namespace]
    }
  }
}

resource "aws_iam_role_policy" "uptime" {
  name   = "uptime"
  role   = aws_iam_role.uptime.id
  policy = data.aws_iam_policy_document.uptime.json
}

resource "aws_lambda_function" "uptime" {
  function_name    = "${local.name}-uptime"
  description      = "Menuly production: 5-minute uptime check (doc 09 §5.5)"
  role             = aws_iam_role.uptime.arn
  runtime          = "provided.al2023"
  handler          = "bootstrap"
  architectures    = ["arm64"]
  filename         = var.uptime_lambda_zip
  source_code_hash = filebase64sha256(var.uptime_lambda_zip)
  memory_size      = 256
  timeout          = 120
  environment {
    variables = {
      TARGETS_PARAM    = aws_ssm_parameter.uptime_targets.name
      METRIC_NAMESPACE = local.namespace
      APEX_HOST        = local.domain
      ENV_DOMAIN       = local.domain
      USER_AGENT       = "MenulyUptimeCheck/1.0 (+excluded-from-pilot-traffic)"
    }
  }
  logging_config {
    log_format = "Text"
    log_group  = aws_cloudwatch_log_group.uptime.name
  }
}

data "aws_iam_policy_document" "scheduler_trust" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["scheduler.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "scheduler" {
  name               = "${local.name}-scheduler"
  assume_role_policy = data.aws_iam_policy_document.scheduler_trust.json
}

resource "aws_iam_role_policy" "scheduler" {
  name = "invoke-uptime"
  role = aws_iam_role.scheduler.id
  policy = jsonencode({
    Version   = "2012-10-17"
    Statement = [{ Effect = "Allow", Action = "lambda:InvokeFunction", Resource = aws_lambda_function.uptime.arn }]
  })
}

resource "aws_scheduler_schedule" "uptime" {
  name                = "${local.name}-uptime"
  schedule_expression = "rate(5 minutes)"
  flexible_time_window {
    mode = "OFF"
  }
  target {
    arn      = aws_lambda_function.uptime.arn
    role_arn = aws_iam_role.scheduler.arn
    retry_policy {
      maximum_retry_attempts = 0
    }
  }
}

# Alarm 1 (doc 09 §7.2): at least one restaurant failing in 2 of 3 runs, or
# the check silent (missing data counts as breaching).
resource "aws_cloudwatch_metric_alarm" "public_menu_down" {
  alarm_name          = "${local.name}-public-menu-down"
  alarm_description   = "Public menu or QR link failing for at least one restaurant, or the uptime check is silent (doc 09 §7.2 #1)"
  namespace           = local.namespace
  metric_name         = "UptimeFailingRestaurants"
  statistic           = "Maximum"
  period              = 300
  evaluation_periods  = 3
  datapoints_to_alarm = 2
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1
  treat_missing_data  = "breaching"
  alarm_actions       = [aws_sns_topic.alerts.arn]
  ok_actions          = [aws_sns_topic.alerts.arn]
}

# ---------------------------------------------------------------- budget

resource "aws_budgets_budget" "monthly" {
  name         = "menuly-monthly-target"
  budget_type  = "COST"
  limit_amount = format("%.2f", var.monthly_budget_usd)
  limit_unit   = "USD"
  time_unit    = "MONTHLY"

  cost_types {
    include_tax     = false # the limit is the pre-GST equivalent of Rs 4,000
    include_credit  = false # credits and free tiers stay outside the baseline
    include_refund  = false
    include_upfront = true
  }

  dynamic "notification" {
    for_each = [
      { threshold = 50, type = "ACTUAL" },
      { threshold = 80, type = "ACTUAL" },
      { threshold = 100, type = "FORECASTED" },
    ]
    content {
      comparison_operator        = "GREATER_THAN"
      threshold                  = notification.value.threshold
      threshold_type             = "PERCENTAGE"
      notification_type          = notification.value.type
      subscriber_email_addresses = var.alert_emails
    }
  }
}
