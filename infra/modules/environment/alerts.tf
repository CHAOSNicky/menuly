# Alerts (doc 09 §7.2): CloudWatch alarms, RDS event notifications, function
# failure destinations and EventBridge rules publish to one SNS topic per
# environment, emailed to the primary support contact and the founder.
# The alarms themselves are in the runtime module: they exist only while the
# environment's compute exists (D-92).

resource "aws_sns_topic" "alerts" {
  name = "${local.name}-alerts"
  tags = {
    component = "observability"
  }
}

resource "aws_sns_topic_subscription" "email" {
  for_each  = toset(var.alert_emails)
  topic_arn = aws_sns_topic.alerts.arn
  protocol  = "email"
  endpoint  = each.value
}

data "aws_iam_policy_document" "alerts" {
  statement {
    sid       = "AccountPublish"
    actions   = ["sns:Publish"]
    resources = [aws_sns_topic.alerts.arn]
    principals {
      type        = "AWS"
      identifiers = ["arn:aws:iam::${local.account_id}:root"]
    }
  }
  statement {
    sid       = "EventBridgeRules"
    actions   = ["sns:Publish"]
    resources = [aws_sns_topic.alerts.arn]
    principals {
      type        = "Service"
      identifiers = ["events.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [local.account_id]
    }
  }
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
  statement {
    sid       = "RdsEvents"
    actions   = ["sns:Publish"]
    resources = [aws_sns_topic.alerts.arn]
    principals {
      type        = "Service"
      identifiers = ["events.rds.amazonaws.com"]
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
  policy = data.aws_iam_policy_document.alerts.json
}

# Design §2.3: a change to the origin secret's resource policy raises an
# alert (CloudTrail management event -> EventBridge -> SNS).
resource "aws_cloudwatch_event_rule" "origin_secret_policy_change" {
  name        = "${local.name}-origin-secret-policy-change"
  description = "Resource policy of the Menuly ${var.env} origin certificate secret changed"
  event_pattern = jsonencode({
    source        = ["aws.secretsmanager"]
    "detail-type" = ["AWS API Call via CloudTrail"]
    detail = {
      eventSource = ["secretsmanager.amazonaws.com"]
      eventName   = ["PutResourcePolicy", "DeleteResourcePolicy"]
      requestParameters = {
        secretId = [aws_secretsmanager_secret.origin_tls.arn, aws_secretsmanager_secret.origin_tls.name]
      }
    }
  })
  tags = {
    component = "origin-tls"
  }
}

resource "aws_cloudwatch_event_target" "origin_secret_policy_change" {
  rule      = aws_cloudwatch_event_rule.origin_secret_policy_change.name
  target_id = "alerts"
  arn       = aws_sns_topic.alerts.arn
}
