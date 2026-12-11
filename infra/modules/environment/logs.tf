# CloudWatch Logs (doc 09 §5.2, D-91 item 8): every group keeps 30 days and is
# exported daily to the logs bucket under cloudwatch/, where it is kept 180
# days. Groups are created here, before the services that write to them, so
# their retention is always set.

resource "aws_cloudwatch_log_group" "app" {
  for_each          = toset(["api", "worker", "migrate"])
  name              = "/menuly/${var.env}/${each.key}"
  retention_in_days = 30
  tags = {
    component = each.key
  }
}

# RDS publishes its PostgreSQL log here (connections, disconnections, DDL).
resource "aws_cloudwatch_log_group" "rds" {
  name              = "/aws/rds/instance/${local.db_identifier}/postgresql"
  retention_in_days = 30
  tags = {
    component = "database"
  }
}

resource "aws_cloudwatch_log_group" "function" {
  for_each          = local.enabled_functions
  name              = "/aws/lambda/${local.name}-${each.key}"
  retention_in_days = 30
  tags = {
    component = each.key
  }
}

locals {
  export_log_groups = concat(
    [for g in aws_cloudwatch_log_group.app : g.name],
    [aws_cloudwatch_log_group.rds.name],
    [for g in aws_cloudwatch_log_group.function : g.name],
    var.extra_export_log_groups,
  )
}

# Saved Logs Insights queries replace a custom dashboard in phase 1
# (doc 09 §6.1, D-91). Field names follow doc 09 §5.2; the application emits
# them from T4.
resource "aws_cloudwatch_query_definition" "this" {
  for_each = merge(var.uptime_check_enabled ? {
    "uptime-check-failures" = {
      groups = ["/aws/lambda/${local.name}-uptime"]
      query  = <<-EOT
        fields @timestamp, restaurant_id, check, status, duration_ms
        | filter outcome = "fail"
        | sort @timestamp desc
        | limit 200
      EOT
    }
    } : {}, {
    "api-requests-by-route" = {
      groups = [aws_cloudwatch_log_group.app["api"].name]
      query  = <<-EOT
        fields route, status, duration_ms
        | filter ispresent(route)
        | stats count(*) as requests, sum(status >= 500) as errors_5xx, pct(duration_ms, 50) as p50_ms, pct(duration_ms, 95) as p95_ms by route
        | sort requests desc
      EOT
    }
    "api-p95-latency-5min" = {
      groups = [aws_cloudwatch_log_group.app["api"].name]
      query  = <<-EOT
        fields duration_ms
        | filter ispresent(duration_ms)
        | stats pct(duration_ms, 95) as p95_ms, count(*) as requests by bin(5m)
      EOT
    }
    "login-failures-and-throttles" = {
      groups = [aws_cloudwatch_log_group.app["api"].name]
      query  = <<-EOT
        fields @timestamp, msg, route, status
        | filter route like /\/api\/auth\// and (status = 401 or status = 429)
        | stats count(*) as events by status, bin(1h)
      EOT
    }
    "job-failures" = {
      groups = [aws_cloudwatch_log_group.app["worker"].name]
      query  = <<-EOT
        fields @timestamp, msg, job_kind, error
        | filter level = "ERROR"
        | stats count(*) as failures by job_kind, bin(1h)
      EOT
    }
    "publishing-and-consistency" = {
      groups = [aws_cloudwatch_log_group.app["worker"].name]
      query  = <<-EOT
        fields @timestamp, event_type, restaurant_id, outcome, latency_ms
        | filter event_type like /^(publication|public_snapshot|ops\.probe|ops\.reconciliation)/
        | sort @timestamp desc
        | limit 200
      EOT
    }
  })
  name            = "menuly/${var.env}/${each.key}"
  log_group_names = each.value.groups
  query_string    = each.value.query
}
