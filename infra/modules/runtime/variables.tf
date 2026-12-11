variable "env" {
  type = string
  validation {
    condition     = contains(["staging", "production"], var.env)
    error_message = "env must be staging or production."
  }
}

variable "outputs" {
  description = "Decoded /menuly/<env>/infra/outputs parameter of the environment stack."
  type        = any
}

variable "instance_type" {
  type    = string
  default = "t4g.small" # D-24
}

variable "ami_id" {
  description = "ECS-optimized Amazon Linux 2023 arm64 AMI; empty uses the current recommended image."
  type        = string
  default     = ""
}

variable "db_instance_class" {
  type    = string
  default = "db.t4g.micro" # D-91
}

variable "db_allocated_storage" {
  type    = number
  default = 20
}

variable "restore_snapshot_identifier" {
  description = "Staging (D-92): the latest staging snapshot to restore; empty creates an empty database."
  type        = string
  default     = ""
}

variable "final_snapshot_identifier" {
  description = "Snapshot taken when the database is destroyed (menuly-<env>-<suffix>)."
  type        = string
}

variable "deletion_protection" {
  type    = bool
  default = true
}

variable "alarm_set" {
  description = "staging: the 6 staging alarms (V1 inputs §2d); production: all 12 of doc 09 §7.2."
  type        = string
  validation {
    condition     = contains(["staging", "production"], var.alarm_set)
    error_message = "alarm_set must be staging or production."
  }
}

variable "readiness_gate" {
  description = "Move the Elastic IP only after the API passes readiness (D-84). false only for an infrastructure-only staging run before the application can start in AWS (T4)."
  type        = bool
  default     = true
}

variable "services_enabled" {
  description = "Create the api and worker ECS services (needs registered task definitions)."
  type        = bool
  default     = true
}
