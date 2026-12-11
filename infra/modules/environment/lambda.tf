# Operations functions (one Go binary, infra/ops; the MENULY_FUNCTION
# variable selects the handler). arm64, provided.al2023, outside the VPC.

locals {
  function_settings = {
    origincert = {
      memory  = 256
      timeout = 600
      env = {
        SECRET_ID          = aws_secretsmanager_secret.origin_tls.arn
        ORIGIN_HOST        = local.origin_host
        HOSTED_ZONE_ID     = data.aws_route53_zone.root.zone_id
        ACME_DIRECTORY_URL = var.acme_directory_url
        RENEW_BEFORE_DAYS  = "30"
      }
    }
    logexport = {
      memory  = 128
      timeout = 900
      env = {
        LOG_GROUPS  = jsonencode(local.export_log_groups)
        BUCKET      = local.bucket.logs
        PREFIX      = "cloudwatch"
        DAY_ZONE    = "Asia/Kolkata"
        ENVIRONMENT = var.env
      }
    }
    runwatch = {
      memory  = 128
      timeout = 30
      env = {
        RUN_RECORD_PARAM = "${local.ssm_prefix}/replacement/run"
        METRIC_NAMESPACE = local.metric_namespace
        ASG_NAME         = local.asg_name
      }
    }
    uptime = {
      memory  = 256
      timeout = 120
      env = {
        TARGETS_PARAM    = "${local.ssm_prefix}/uptime/targets"
        METRIC_NAMESPACE = local.metric_namespace
        APEX_HOST        = local.apex_host
        ENV_DOMAIN       = local.env_domain
        USER_AGENT       = "MenulyUptimeCheck/1.0 (+excluded-from-pilot-traffic)"
      }
    }
  }
}

resource "aws_lambda_function" "ops" {
  for_each         = local.enabled_functions
  function_name    = "${local.name}-${each.key}"
  description      = "Menuly ${var.env}: ${each.value}"
  role             = aws_iam_role.lambda[each.key].arn
  runtime          = "provided.al2023"
  handler          = "bootstrap"
  architectures    = ["arm64"]
  filename         = var.ops_lambda_zip
  source_code_hash = filebase64sha256(var.ops_lambda_zip)
  memory_size      = local.function_settings[each.key].memory
  timeout          = local.function_settings[each.key].timeout
  environment {
    variables = merge(local.function_settings[each.key].env, {
      MENULY_FUNCTION = each.key
      MENULY_ENV      = var.env
    })
  }
  logging_config {
    log_format = "Text"
    log_group  = aws_cloudwatch_log_group.function[each.key].name
  }
  tags = {
    component = each.key
  }
}

# Failures of the scheduled (asynchronous) invocations reach the alerts
# topic: a missed log export sends an email (doc 09 §5.2), and so does a
# failed certificate renewal (in addition to alarm 8).
resource "aws_lambda_function_event_invoke_config" "ops" {
  for_each                     = local.enabled_functions
  function_name                = aws_lambda_function.ops[each.key].function_name
  maximum_retry_attempts       = each.key == "logexport" || each.key == "origincert" ? 2 : 0
  maximum_event_age_in_seconds = 3600
  dynamic "destination_config" {
    for_each = contains(["logexport", "origincert"], each.key) ? [1] : []
    content {
      on_failure {
        destination = aws_sns_topic.alerts.arn
      }
    }
  }
}

data "aws_iam_policy_document" "lambda_failure_destination" {
  for_each = toset(["logexport", "origincert"])
  statement {
    actions   = ["sns:Publish"]
    resources = [aws_sns_topic.alerts.arn]
  }
}

resource "aws_iam_role_policy" "lambda_failure_destination" {
  for_each = toset(["logexport", "origincert"])
  name     = "failure-destination"
  role     = aws_iam_role.lambda[each.key].id
  policy   = data.aws_iam_policy_document.lambda_failure_destination[each.key].json
}

# Schedules. The renewal runs daily and renews when fewer than 30 days remain.
# The log export runs once a day for the previous IST day. The uptime check
# runs every 5 minutes (D-92). The run-record watch is scheduled by the
# runtime module, so it runs only while the environment's compute exists.
resource "aws_scheduler_schedule" "origincert" {
  name                         = "${local.name}-origincert"
  description                  = "Daily origin certificate check and renewal"
  schedule_expression          = "cron(15 3 * * ? *)"
  schedule_expression_timezone = "Asia/Kolkata"
  flexible_time_window {
    mode = "OFF"
  }
  target {
    arn      = aws_lambda_function.ops["origincert"].arn
    role_arn = aws_iam_role.scheduler.arn
    retry_policy {
      maximum_retry_attempts = 0
    }
  }
}

resource "aws_scheduler_schedule" "logexport" {
  name                         = "${local.name}-logexport"
  description                  = "Daily export of the previous IST day's logs to S3"
  schedule_expression          = "cron(0 ${var.log_export_hour_ist} * * ? *)"
  schedule_expression_timezone = "Asia/Kolkata"
  flexible_time_window {
    mode = "OFF"
  }
  target {
    arn      = aws_lambda_function.ops["logexport"].arn
    role_arn = aws_iam_role.scheduler.arn
    retry_policy {
      maximum_retry_attempts = 0
    }
  }
}

resource "aws_scheduler_schedule" "uptime" {
  count                        = var.uptime_check_enabled ? 1 : 0
  name                         = "${local.name}-uptime"
  description                  = "Uptime check of every pilot restaurant through CloudFront (D-92)"
  schedule_expression          = "rate(5 minutes)"
  schedule_expression_timezone = "Asia/Kolkata"
  flexible_time_window {
    mode = "OFF"
  }
  target {
    arn      = aws_lambda_function.ops["uptime"].arn
    role_arn = aws_iam_role.scheduler.arn
    retry_policy {
      maximum_retry_attempts = 0
    }
  }
}
