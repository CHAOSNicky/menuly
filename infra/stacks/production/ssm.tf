# Parameters and the deploy document (D-95). Values that are secrets are
# write-only: generated at apply, never stored in OpenTofu state.

ephemeral "random_password" "app_key" {
  for_each = toset(["session-key", "totp-key"])
  length   = 64
  special  = false
}

resource "aws_ssm_parameter" "app_key" {
  # checkov:skip=CKV_AWS_337: SecureString with the AWS-managed key, no customer-managed KMS key (D-95; doc 10 deliberately not built)
  for_each         = toset(["session-key", "totp-key"])
  name             = "${local.ssm_prefix}/app/${each.key}"
  description      = "Menuly production application key (${each.key}); T4 adds the other settings under /app/"
  type             = "SecureString" # AWS-managed key alias/aws/ssm
  value_wo         = ephemeral.random_password.app_key[each.key].result
  value_wo_version = 1
}

# Written by menuly-deploy after each successful deploy; read by a rebuilt
# instance at first boot.
resource "aws_ssm_parameter" "current_release" {
  # checkov:skip=CKV2_AWS_34: not a secret: a git SHA
  name        = "${local.ssm_prefix}/release/current"
  description = "Release ID (git SHA) running on the instance"
  type        = "String"
  value       = "none"
  lifecycle {
    ignore_changes = [value]
  }
}

# Uptime check targets (doc 09 §5.5), maintained by the team as restaurants
# go live: [{"restaurant_id","slug","qr_code","expected_name"}].
resource "aws_ssm_parameter" "uptime_targets" {
  # checkov:skip=CKV2_AWS_34: not a secret: public menu slugs and QR codes
  name        = "${local.ssm_prefix}/uptime/targets"
  description = "Restaurants checked by the uptime function"
  type        = "String"
  value       = "[]"
  lifecycle {
    ignore_changes = [value]
  }
}

resource "aws_ssm_document" "deploy" {
  name            = "Menuly-Deploy"
  document_type   = "Command"
  document_format = "YAML"
  content         = file("${path.module}/../../ssm-documents/deploy.yaml")
}
