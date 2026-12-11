# Patch Manager (D-76; doc 10 §6.5): patches that need no reboot are
# installed in a weekly window outside support hours (Mon-Sat 9 AM-9 PM IST).
# Packages whose update would restart the container runtime, the ECS agent or
# need a reboot are rejected here: they arrive as a newer ECS-optimized AMI
# through a planned replacement (design §3.5), because restarting them in
# place would interrupt traffic for more than 30 s (D-82).

resource "aws_ssm_patch_baseline" "this" {
  name             = "${local.name}-al2023"
  description      = "Menuly ${var.env}: security and bug-fix patches without container runtime, agent or kernel"
  operating_system = "AMAZON_LINUX_2023"

  approval_rule {
    approve_after_days  = 7
    compliance_level    = "HIGH"
    enable_non_security = false
    patch_filter {
      key    = "CLASSIFICATION"
      values = ["Security", "Bugfix"]
    }
    patch_filter {
      key    = "SEVERITY"
      values = ["Critical", "Important", "Medium"]
    }
  }

  rejected_patches = [
    "kernel*",
    "docker*",
    "containerd*",
    "runc*",
    "ecs-init*",
    "amazon-ecs-init*",
    "systemd*",
    "glibc*",
  ]
  rejected_patches_action = "BLOCK"
  tags = {
    component = "compute"
  }
}

resource "aws_ssm_patch_group" "this" {
  baseline_id = aws_ssm_patch_baseline.this.id
  patch_group = local.name
}

resource "aws_ssm_maintenance_window" "patch" {
  name                       = "${local.name}-patch"
  description                = "Weekly no-reboot patching, Sunday 22:00 IST"
  schedule                   = "cron(0 22 ? * SUN *)"
  schedule_timezone          = "Asia/Kolkata"
  duration                   = 2
  cutoff                     = 1
  allow_unassociated_targets = false
  tags = {
    component = "compute"
  }
}

resource "aws_ssm_maintenance_window_target" "patch" {
  window_id     = aws_ssm_maintenance_window.patch.id
  name          = "${local.name}-instances"
  resource_type = "INSTANCE"
  targets {
    key    = "tag:Patch Group"
    values = [local.name]
  }
}

resource "aws_ssm_maintenance_window_task" "patch" {
  window_id       = aws_ssm_maintenance_window.patch.id
  name            = "install-no-reboot"
  task_type       = "RUN_COMMAND"
  task_arn        = "AWS-RunPatchBaseline"
  priority        = 1
  max_concurrency = "1"
  max_errors      = "1"
  cutoff_behavior = "CANCEL_TASK"
  targets {
    key    = "WindowTargetIds"
    values = [aws_ssm_maintenance_window_target.patch.id]
  }
  task_invocation_parameters {
    run_command_parameters {
      timeout_seconds = 3600
      parameter {
        name   = "Operation"
        values = ["Install"]
      }
      parameter {
        name   = "RebootOption"
        values = ["NoReboot"]
      }
    }
  }
}
