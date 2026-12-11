# The three Menuly SSM Command documents (design §3.3, §3.6). Account-wide:
# document names are unique per account and Region, and each environment's
# CI roles may run them only on that environment's instances (ci-roles.tf).
# Each parameter has an allowed pattern, so a caller cannot inject commands.

locals {
  ssm_documents = {
    "Menuly-ReadinessCheck" = "readiness-check.yaml"
    "Menuly-PullImage"      = "pull-image.yaml"
    "Menuly-PruneImages"    = "prune-images.yaml"
  }
}

resource "aws_ssm_document" "menuly" {
  for_each        = local.ssm_documents
  name            = each.key
  document_type   = "Command"
  document_format = "YAML"
  target_type     = "/AWS::EC2::Instance"
  content         = file("${path.module}/../../ssm-documents/${each.value}")
  tags = {
    component = "compute"
  }
}
