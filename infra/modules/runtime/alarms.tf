# CloudWatch alarms (doc 09 §7.2; V1 inputs §2d). Production: all 12.
# Staging: the 6 that apply without real traffic (group capacity, run-record
# age, root disk, certificate expiry, rotation failure, fallback write).
#
# Metric contract (namespace Menuly/<env>; no dimensions unless stated). The
# publishers are built in T4 (EMF from the API and worker) and in infra/ops:
#   ApiErrorRate              percent of API requests answered 5xx in the minute (API, EMF)
#   OldestJobAgeSeconds       age of the oldest available job (worker, EMF)
#   MenuConsistencyFailures   publication failed without later success, probe
#                             slow (> 60 s) or failed, reconciliation mismatch,
#                             fallback lag > 60 s (worker, EMF)
#   OriginCertDaysToExpiry    days until the origin certificate expires (API)
#   FallbackWriteFailures     fallback copy writes failed after retries (worker)
#   ReplacementRunAgeMinutes  age of /menuly/<env>/replacement/run, 0 if absent (runwatch)
#   UptimeFailingRestaurants  restaurants failing after one retry (uptime; production)
#   mem_used_percent, disk_used_percent  CloudWatch agent; AutoScalingGroupName
#                             (disk also path=/ and fstype=xfs)

locals {
  ns = local.metric_namespace

  alarm_defs = {
    public_menu_down = {
      sets        = ["production"]
      description = "S1: public menu down - uptime check failing or silent (doc 09 §7.2 #1)"
      namespace   = local.ns
      metric      = "UptimeFailingRestaurants"
      dimensions  = {}
      statistic   = "Maximum"
      period      = 300
      evaluations = 3
      datapoints  = 2
      operator    = "GreaterThanOrEqualToThreshold"
      threshold   = 1
      missing     = "breaching"
    }
    api_errors = {
      sets        = ["production"]
      description = "S1: API 5xx above 1% for 10 min (#2)"
      namespace   = local.ns
      metric      = "ApiErrorRate"
      dimensions  = {}
      statistic   = "Average"
      period      = 60
      evaluations = 10
      datapoints  = 10
      operator    = "GreaterThanThreshold"
      threshold   = 1
      missing     = "notBreaching"
    }
    menu_consistency = {
      sets        = ["production"]
      description = "S1 until triaged: publication, propagation, reconciliation or fallback-lag failure (#3); the logs say which"
      namespace   = local.ns
      metric      = "MenuConsistencyFailures"
      dimensions  = {}
      statistic   = "Sum"
      period      = 300
      evaluations = 1
      datapoints  = 1
      operator    = "GreaterThanThreshold"
      threshold   = 0
      missing     = "notBreaching"
    }
    job_backlog = {
      sets        = ["production"]
      description = "S2: oldest job older than 10 min (#4)"
      namespace   = local.ns
      metric      = "OldestJobAgeSeconds"
      dimensions  = {}
      statistic   = "Maximum"
      period      = 300
      evaluations = 1
      datapoints  = 1
      operator    = "GreaterThanThreshold"
      threshold   = 600
      missing     = "notBreaching"
    }
    rds_cpu = {
      sets        = ["production"]
      description = "S2: RDS CPU above 80% for 15 min (#5)"
      namespace   = "AWS/RDS"
      metric      = "CPUUtilization"
      dimensions  = { DBInstanceIdentifier = aws_db_instance.this.identifier }
      statistic   = "Average"
      period      = 300
      evaluations = 3
      datapoints  = 3
      operator    = "GreaterThanThreshold"
      threshold   = 80
      missing     = "notBreaching"
    }
    rds_storage = {
      sets        = ["production"]
      description = "S2: RDS free storage below 20% (#6)"
      namespace   = "AWS/RDS"
      metric      = "FreeStorageSpace"
      dimensions  = { DBInstanceIdentifier = aws_db_instance.this.identifier }
      statistic   = "Minimum"
      period      = 300
      evaluations = 1
      datapoints  = 1
      operator    = "LessThanThreshold"
      threshold   = var.db_allocated_storage * 1073741824 * 0.2
      missing     = "notBreaching"
    }
    origin_cert_expiry = {
      sets        = ["production", "staging"]
      description = "S2: origin certificate expires in under 20 days (#7, design §2.3)"
      namespace   = local.ns
      metric      = "OriginCertDaysToExpiry"
      dimensions  = {}
      statistic   = "Minimum"
      period      = 3600
      evaluations = 1
      datapoints  = 1
      operator    = "LessThanThreshold"
      threshold   = 20
      missing     = "notBreaching"
    }
    origin_cert_rotation = {
      sets        = ["production", "staging"]
      description = "S2: origin certificate rotation function failed (#8, design §2.3)"
      namespace   = "AWS/Lambda"
      metric      = "Errors"
      dimensions  = { FunctionName = "${local.name}-origincert" }
      statistic   = "Sum"
      period      = 3600
      evaluations = 1
      datapoints  = 1
      operator    = "GreaterThanThreshold"
      threshold   = 0
      missing     = "notBreaching"
    }
    fallback_write = {
      sets        = ["production", "staging"]
      description = "S2: menu fallback copy write failed (#9, design §5.3)"
      namespace   = local.ns
      metric      = "FallbackWriteFailures"
      dimensions  = {}
      statistic   = "Sum"
      period      = 300
      evaluations = 1
      datapoints  = 1
      operator    = "GreaterThanThreshold"
      threshold   = 0
      missing     = "notBreaching"
    }
    replacement_stuck = {
      sets        = ["production", "staging"]
      description = "S2: Auto Scaling group above 1 instance for 30 min (#10, design §3.8.4)"
      namespace   = "AWS/AutoScaling"
      metric      = "GroupMaxSize"
      dimensions  = { AutoScalingGroupName = aws_autoscaling_group.this.name }
      statistic   = "Maximum"
      period      = 300
      evaluations = 6
      datapoints  = 6
      operator    = "GreaterThanThreshold"
      threshold   = 1
      missing     = "notBreaching"
    }
    replacement_interrupted = {
      sets        = ["production", "staging"]
      description = "S2: replacement run record older than 60 min (#11, design §3.8.4)"
      namespace   = local.ns
      metric      = "ReplacementRunAgeMinutes"
      dimensions  = {}
      statistic   = "Maximum"
      period      = 300
      evaluations = 1
      datapoints  = 1
      operator    = "GreaterThanThreshold"
      threshold   = 60
      missing     = "notBreaching"
    }
    root_disk = {
      sets        = ["production", "staging"]
      description = "S2: root file system above 75% for 15 min (#12, design §3.3); run Menuly-PruneImages"
      namespace   = local.ns
      metric      = "disk_used_percent"
      dimensions  = { AutoScalingGroupName = aws_autoscaling_group.this.name, path = "/", fstype = "xfs" }
      statistic   = "Maximum"
      period      = 300
      evaluations = 3
      datapoints  = 3
      operator    = "GreaterThanThreshold"
      threshold   = 75
      missing     = "notBreaching"
    }
  }

  alarms = { for k, a in local.alarm_defs : k => a if contains(a.sets, var.alarm_set) }
}

resource "aws_cloudwatch_metric_alarm" "this" {
  for_each = local.alarms

  alarm_name          = "${local.name}-${replace(each.key, "_", "-")}"
  alarm_description   = each.value.description
  namespace           = each.value.namespace
  metric_name         = each.value.metric
  dimensions          = each.value.dimensions
  statistic           = each.value.statistic
  period              = each.value.period
  evaluation_periods  = each.value.evaluations
  datapoints_to_alarm = each.value.datapoints
  comparison_operator = each.value.operator
  threshold           = each.value.threshold
  treat_missing_data  = each.value.missing
  alarm_actions       = [local.o.alerts_topic_arn]
  ok_actions          = [local.o.alerts_topic_arn]
  tags = {
    component = "observability"
  }
}
