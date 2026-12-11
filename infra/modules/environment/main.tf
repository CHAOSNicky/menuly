# One Menuly environment: everything that persists while the environment's
# compute and database are absent (D-92 staging on demand). It costs almost
# nothing on its own; the runtime module adds the billed hours.
#
# Naming: resources are `menuly-<env>-...`; buckets add the account ID for
# global uniqueness. Tags: env, app, component (D-78).

locals {
  env        = var.env
  name       = "menuly-${var.env}"
  account_id = var.account_id
  region     = "ap-south-1"

  # Hostnames (D-01, D-45). Staging lives under staging.<root>.
  env_domain    = var.env == "production" ? var.root_domain : "staging.${var.root_domain}"
  apex_host     = local.env_domain
  app_host      = "app.${local.env_domain}"
  admin_host    = "admin.${local.env_domain}"
  wildcard_host = "*.${local.env_domain}"
  origin_host   = "origin.${local.env_domain}"

  ssm_prefix = "/menuly/${var.env}"

  bucket = {
    web       = "${local.name}-web-${local.account_id}"
    published = "${local.name}-published-${local.account_id}"
    private   = "${local.name}-private-${local.account_id}"
    fallback  = "${local.name}-fallback-${local.account_id}"
    logs      = "${local.name}-logs-${local.account_id}"
  }

  ecs_cluster_name = local.name
  asg_name         = local.name
  db_identifier    = local.name

  # Custom metrics namespace: environment in the namespace, so the metrics
  # need no environment dimension (V1 inputs §2d).
  metric_namespace = "Menuly/${var.env}"
}

data "aws_route53_zone" "root" {
  name         = var.root_domain
  private_zone = false
}

data "aws_kms_key" "env" {
  key_id = var.kms_key_alias
}

data "aws_availability_zones" "available" {
  state = "available"
}
