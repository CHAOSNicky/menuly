# Staging runtime (D-92): the billed part of staging, created on demand and
# destroyed when idle by the staging workflow (infra/README.md). It reads
# the persistent staging stack's outputs from SSM, so it needs no access to
# that stack's state.
#
#   create:  tofu apply -var restore_snapshot_identifier=<latest final snapshot> \
#                       -var final_snapshot_identifier=menuly-staging-final-<UTC timestamp>
#   destroy: tofu destroy: RDS first takes the final snapshot named at create
#            (the name is kept in the state; output final_snapshot_identifier).

terraform {
  required_version = ">= 1.11.0"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
  backend "s3" {
    region       = "ap-south-1"
    key          = "staging-runtime/terraform.tfstate"
    use_lockfile = true
    encrypt      = true
    # bucket: -backend-config="bucket=menuly-tfstate-<account>"
  }
}

provider "aws" {
  region              = "ap-south-1"
  allowed_account_ids = [var.account_id]
  default_tags {
    tags = {
      app        = "menuly"
      env        = "staging"
      managed-by = "opentofu"
    }
  }
}

variable "account_id" {
  type = string
}

variable "restore_snapshot_identifier" {
  description = "Latest staging final snapshot (empty on the very first run: empty database)."
  type        = string
  default     = ""
}

variable "final_snapshot_identifier" {
  description = "Name of the snapshot taken at destroy, e.g. menuly-staging-final-20261211T1830Z."
  type        = string
  validation {
    condition     = can(regex("^menuly-staging-final-[0-9]{8}T[0-9]{4}Z$", var.final_snapshot_identifier))
    error_message = "Use menuly-staging-final-<yyyymmdd>T<hhmm>Z."
  }
}

variable "readiness_gate" {
  description = "false only before the application can start in AWS (T4); then the Elastic IP moves without readiness."
  type        = bool
  default     = true
}

variable "services_enabled" {
  description = "false until the deploy workflow has registered the api and worker task definitions."
  type        = bool
  default     = true
}

data "aws_ssm_parameter" "outputs" {
  name = "/menuly/staging/infra/outputs"
}

module "runtime" {
  source = "../../modules/runtime"

  env                         = "staging"
  outputs                     = jsondecode(nonsensitive(data.aws_ssm_parameter.outputs.value))
  alarm_set                   = "staging"
  restore_snapshot_identifier = var.restore_snapshot_identifier
  final_snapshot_identifier   = var.final_snapshot_identifier
  deletion_protection         = false # destroyed when idle (D-92); the final snapshot keeps the data
  readiness_gate              = var.readiness_gate
  services_enabled            = var.services_enabled
}

output "runtime" {
  value = {
    origin_ip                 = module.runtime.origin_ip
    asg_name                  = module.runtime.asg_name
    db_endpoint               = module.runtime.db_endpoint
    final_snapshot_identifier = module.runtime.final_snapshot_identifier
    alarm_names               = module.runtime.alarm_names
  }
}

# Read by the staging workflow's destroy step (top-level for tofu output -raw).
output "final_snapshot_identifier" {
  value = var.final_snapshot_identifier
}

output "restore_snapshot_identifier" {
  value = var.restore_snapshot_identifier
}
