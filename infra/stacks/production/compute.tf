# The single instance (D-95): Caddy, the API, the worker and PostgreSQL.
# User data installs the base system once; every release then installs the
# current instance files (infra/instance) through menuly-deploy.

data "aws_ssm_parameter" "al2023_arm64" {
  name = "/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-arm64"
}

resource "aws_instance" "this" {
  # checkov:skip=CKV_AWS_126: basic 5-minute metrics are enough; detailed monitoring costs extra (D-95)
  ami                     = nonsensitive(data.aws_ssm_parameter.al2023_arm64.value)
  instance_type           = var.instance_type
  subnet_id               = aws_subnet.public.id
  vpc_security_group_ids  = [aws_security_group.instance.id]
  iam_instance_profile    = aws_iam_instance_profile.instance.name
  disable_api_termination = true
  ebs_optimized           = true  # t4g is EBS-optimized by default; stated for Checkov
  monitoring              = false # basic 5-minute metrics are enough (no charge)

  metadata_options {
    http_tokens                 = "required"
    http_put_response_hop_limit = 1
    instance_metadata_tags      = "disabled"
  }

  root_block_device {
    volume_type           = "gp3"
    volume_size           = var.root_volume_gb
    encrypted             = true  # AWS-managed key (no customer-managed KMS key, D-95)
    delete_on_termination = false # a replaced instance leaves its volume for recovery
    tags = {
      Name            = "${local.name}-root"
      "menuly:backup" = "daily"
    }
  }

  user_data = templatefile("${path.module}/user-data.sh.tftpl", {
    domain        = local.domain
    bucket        = aws_s3_bucket.data.bucket
    alerts_topic  = aws_sns_topic.alerts.arn
    ssm_prefix    = local.ssm_prefix
    acme_email    = var.acme_email
    deploy_script = file("${path.module}/../../instance/bin/menuly-deploy")
    env_script    = file("${path.module}/../../instance/bin/menuly-env")
  })

  tags = {
    Name      = local.name
    component = "compute"
  }

  # The AMI is patched in place (dnf-automatic) and user data runs only at
  # first boot: neither change should replace the instance by itself. A
  # rebuild is an explicit `tofu apply -replace=aws_instance.this` (runbook).
  lifecycle {
    ignore_changes = [ami, user_data]
  }
}

resource "aws_eip" "this" {
  domain = "vpc"
  tags = {
    Name = local.name
  }
}

resource "aws_eip_association" "this" {
  allocation_id = aws_eip.this.id
  instance_id   = aws_instance.this.id
}

# Recovery (doc 10 §4.3): a failed system status check moves the instance to
# new hardware; a failed instance status check reboots it. Both notify.
resource "aws_cloudwatch_metric_alarm" "system_status" {
  alarm_name          = "${local.name}-system-status"
  alarm_description   = "System status check failed: EC2 recovers the instance (doc 10 §4.3)"
  namespace           = "AWS/EC2"
  metric_name         = "StatusCheckFailed_System"
  dimensions          = { InstanceId = aws_instance.this.id }
  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 2
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1
  treat_missing_data  = "missing"
  alarm_actions       = ["arn:aws:automate:${local.region}:ec2:recover", aws_sns_topic.alerts.arn]
  ok_actions          = [aws_sns_topic.alerts.arn]
}

resource "aws_cloudwatch_metric_alarm" "instance_status" {
  alarm_name          = "${local.name}-instance-status"
  alarm_description   = "Instance status check failed: the instance is rebooted (doc 10 §4.3)"
  namespace           = "AWS/EC2"
  metric_name         = "StatusCheckFailed_Instance"
  dimensions          = { InstanceId = aws_instance.this.id }
  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 3
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1
  treat_missing_data  = "missing"
  alarm_actions       = ["arn:aws:automate:${local.region}:ec2:reboot", aws_sns_topic.alerts.arn]
  ok_actions          = [aws_sns_topic.alerts.arn]
}
