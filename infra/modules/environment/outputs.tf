output "env_domain" {
  value = local.env_domain
}

output "distribution_ids" {
  value = { for k, d in aws_cloudfront_distribution.this : k => d.id }
}

output "buckets" {
  value = local.bucket
}

output "ci_role_arns" {
  value = { for k, r in aws_iam_role.ci : k => r.arn }
}

output "alerts_topic_arn" {
  value = aws_sns_topic.alerts.arn
}

output "origin_tls_secret_arn" {
  value = aws_secretsmanager_secret.origin_tls.arn
}

output "retired_slugs_kvs_arn" {
  value = aws_cloudfront_key_value_store.retired_slugs.arn
}

output "outputs_parameter" {
  value = aws_ssm_parameter.outputs.name
}
