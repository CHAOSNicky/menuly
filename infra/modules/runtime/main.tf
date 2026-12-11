# The runtime of one environment (D-24, D-81, D-84, D-92): the instance group
# with its launch template and Elastic IP, the origin DNS record, the RDS
# instance, the ECS services and the alarms. Staging creates and destroys this
# on demand; production keeps it.

locals {
  o                = var.outputs
  name             = "menuly-${var.env}"
  hook_name        = "${local.name}-launch-readiness"
  ami_id           = var.ami_id != "" ? var.ami_id : nonsensitive(data.aws_ssm_parameter.recommended_ami.value)
  metric_namespace = local.o.metric_namespace
}

data "aws_ssm_parameter" "recommended_ami" {
  name = "/aws/service/ecs/optimized-ami/amazon-linux-2023/arm64/recommended/image_id"
}

# ------------------------------------------------------------ origin address

resource "aws_eip" "origin" {
  domain = "vpc"
  tags = {
    Name          = "${local.name}-origin"
    component     = "compute"
    "menuly:role" = "origin"
    "menuly:env"  = var.env
  }
}

resource "aws_route53_record" "origin" {
  zone_id = local.o.zone_id
  name    = local.o.origin_host
  type    = "A"
  ttl     = 60
  records = [aws_eip.origin.public_ip]
}

# --------------------------------------------------------------- instances

resource "aws_launch_template" "this" {
  name                   = local.name
  description            = "Menuly ${var.env} ECS container instance"
  image_id               = local.ami_id
  instance_type          = var.instance_type
  update_default_version = false # planned replacements move the default (design §3.5)
  ebs_optimized          = true

  iam_instance_profile {
    arn = local.o.instance_profile_arn
  }

  # IMDSv2 only, hop limit 1: containers cannot reach the instance role (D-81).
  metadata_options {
    http_endpoint               = "enabled"
    http_tokens                 = "required"
    http_put_response_hop_limit = 1
    instance_metadata_tags      = "disabled"
  }

  # Exactly one network interface, one private IPv4 address and an
  # auto-assigned public IPv4 address (design §3.8.3, A12).
  network_interfaces {
    device_index                = 0
    associate_public_ip_address = true
    delete_on_termination       = true
    security_groups             = [local.o.origin_security_group]
  }

  # 30 GiB: the ECS-optimized AMI's root snapshot size (design §1, A6).
  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size           = 30
      volume_type           = "gp3"
      encrypted             = true
      delete_on_termination = true # D-79
    }
  }

  # Burstable CPU in unlimited mode (AWS default for t4g): surplus credits
  # are charged instead of throttling; AWS Budgets alerts on the cost (D-78)
  # and V3 measures credit use.
  credit_specification {
    cpu_credits = "unlimited"
  }

  user_data = base64encode(templatefile("${path.module}/user-data.sh.tftpl", {
    env               = var.env
    cluster           = local.o.ecs_cluster_name
    asg_name          = local.o.asg_name
    hook_name         = local.hook_name
    eip_allocation_id = aws_eip.origin.allocation_id
    alerts_topic_arn  = local.o.alerts_topic_arn
    metric_namespace  = local.metric_namespace
    run_record_param  = local.o.replacement_run_param
    readiness_gate    = var.readiness_gate
  }))

  tag_specifications {
    resource_type = "instance"
    tags = {
      Name          = local.name
      env           = var.env
      app           = "menuly"
      component     = "compute"
      "Patch Group" = local.name
    }
  }
  tag_specifications {
    resource_type = "volume"
    tags = {
      Name      = "${local.name}-root"
      env       = var.env
      app       = "menuly"
      component = "compute"
    }
  }
  tags = {
    component = "compute"
  }
}

resource "aws_autoscaling_group" "this" {
  name                      = local.o.asg_name
  min_size                  = 1
  max_size                  = 1
  desired_capacity          = 1
  vpc_zone_identifier       = local.o.public_subnet_ids
  health_check_type         = "EC2"
  health_check_grace_period = 300
  capacity_rebalance        = false
  wait_for_capacity_timeout = "0" # the instance waits in Pending:Wait until ready

  launch_template {
    id      = aws_launch_template.this.id
    version = "$Default"
  }

  # Readiness gate (D-84, design §3.5): new instances wait here until the boot
  # script (unplanned) or the replacement workflow (planned) completes the
  # action; the default result ABANDON removes an instance nobody completed.
  initial_lifecycle_hook {
    name                 = local.hook_name
    lifecycle_transition = "autoscaling:EC2_INSTANCE_LAUNCHING"
    heartbeat_timeout    = 900
    default_result       = "ABANDON"
  }

  # Group metrics drive the interrupted-replacement alarm (design §3.8.4).
  enabled_metrics = [
    "GroupDesiredCapacity",
    "GroupMaxSize",
    "GroupInServiceInstances",
    "GroupPendingInstances",
    "GroupTotalInstances",
  ]
  metrics_granularity = "1Minute"

  dynamic "tag" {
    for_each = {
      Name          = local.name
      env           = var.env
      app           = "menuly"
      component     = "compute"
      "Patch Group" = local.name
    }
    content {
      key                 = tag.key
      value               = tag.value
      propagate_at_launch = true
    }
  }

  # The replacement workflow changes capacity and suspends processes during
  # a run and restores them at the end (design §3.5, §3.8.4).
  lifecycle {
    ignore_changes = [desired_capacity, max_size, suspended_processes]
  }
}

# ----------------------------------------------------------------- database

# The master password lives in SSM (environment stack, write-only value). It
# is read ephemerally and passed write-only, so it is never in the state.
ephemeral "aws_ssm_parameter" "db_master_password" {
  arn             = "arn:aws:ssm:ap-south-1:${local.o.account_id}:parameter${local.o.db_master_password_ssm}"
  with_decryption = true
}

resource "aws_db_instance" "this" {
  identifier     = local.o.db_identifier
  engine         = "postgres"
  engine_version = "17"
  instance_class = var.db_instance_class # D-91
  multi_az       = false                 # D-27: Single-AZ in the pilot

  snapshot_identifier = var.restore_snapshot_identifier != "" ? var.restore_snapshot_identifier : null
  db_name             = var.restore_snapshot_identifier != "" ? null : "menuly"
  username            = var.restore_snapshot_identifier != "" ? null : "menuly_master"
  password_wo         = ephemeral.aws_ssm_parameter.db_master_password.value
  password_wo_version = 1

  allocated_storage     = var.db_allocated_storage
  max_allocated_storage = 0 # no autoscaling; the free-storage alarm watches it
  storage_type          = "gp3"
  storage_encrypted     = true
  kms_key_id            = local.o.kms_key_arn

  db_subnet_group_name   = local.o.db_subnet_group
  parameter_group_name   = local.o.db_parameter_group
  vpc_security_group_ids = [local.o.database_security_group]
  publicly_accessible    = false
  ca_cert_identifier     = "rds-ca-ecc384-g1"

  backup_retention_period  = 14                    # D-27: 14-day point-in-time recovery
  backup_window            = "20:30-21:00"         # 02:00-02:30 IST
  maintenance_window       = "sun:21:30-sun:22:30" # Monday 03:00-04:00 IST
  copy_tags_to_snapshot    = true
  delete_automated_backups = var.env == "staging" # staging keeps only its final snapshot (D-92)

  enabled_cloudwatch_logs_exports = ["postgresql"]
  performance_insights_enabled    = false
  monitoring_interval             = 0
  auto_minor_version_upgrade      = true
  apply_immediately               = false

  deletion_protection       = var.deletion_protection
  skip_final_snapshot       = false
  final_snapshot_identifier = var.final_snapshot_identifier

  tags = {
    component = "database"
  }

  lifecycle {
    # A restored staging database keeps the snapshot it came from; later
    # runs pass a newer snapshot without replacing a running instance.
    ignore_changes = [snapshot_identifier]
  }
}

# Backups missing: an RDS event notification instead of an alarm (doc 09 §7.2).
resource "aws_db_event_subscription" "backup" {
  name             = "${local.name}-backup"
  sns_topic        = local.o.alerts_topic_arn
  source_type      = "db-instance"
  source_ids       = [aws_db_instance.this.identifier]
  event_categories = ["backup", "failure", "low storage"]
  tags = {
    component = "database"
  }
}

# ------------------------------------------------------------- ECS services

# Task definitions are registered by the deploy workflow (D-75a); a service
# refers to its family and the workflow moves it to new revisions, so the
# revision is ignored here (design §3.2, §3.3).
resource "aws_ecs_service" "this" {
  for_each = var.services_enabled ? {
    api    = { distinct = true }
    worker = { distinct = false }
  } : {}

  name                               = each.key
  cluster                            = local.o.ecs_cluster_arn
  task_definition                    = "${local.name}-${each.key}"
  desired_count                      = 1
  launch_type                        = "EC2"
  scheduling_strategy                = "REPLICA"
  deployment_minimum_healthy_percent = 0 # one instance, host port 443: stop then start
  deployment_maximum_percent         = 100
  availability_zone_rebalancing      = "DISABLED" # design §3.8.1
  enable_ecs_managed_tags            = true
  propagate_tags                     = "SERVICE"
  wait_for_steady_state              = false

  deployment_circuit_breaker {
    enable   = true
    rollback = true
  }

  # Design §3.8.1: never two api tasks on one instance.
  dynamic "placement_constraints" {
    for_each = each.value.distinct ? [1] : []
    content {
      type = "distinctInstance"
    }
  }

  tags = {
    component = each.key
  }

  lifecycle {
    ignore_changes = [task_definition, desired_count]
  }

  depends_on = [aws_autoscaling_group.this]
}

# ------------------------------------------------ replacement run-record age

# Design §3.8.4 needs the age of the run record as a metric; nothing in the
# approved design published it (V1 inputs §2d). T3 resolution [R]: the
# runwatch function, every 5 min, while the runtime exists.
resource "aws_scheduler_schedule" "runwatch" {
  name                         = "${local.name}-runwatch"
  schedule_expression          = "rate(5 minutes)"
  schedule_expression_timezone = "Asia/Kolkata"
  flexible_time_window {
    mode = "OFF"
  }
  target {
    arn      = local.o.runwatch_function_arn
    role_arn = local.o.scheduler_role_arn
    retry_policy {
      maximum_retry_attempts = 0
    }
  }
}
