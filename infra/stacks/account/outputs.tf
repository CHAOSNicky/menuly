output "github_oidc_provider_arn" {
  value = aws_iam_openid_connect_provider.github.arn
}

output "ecr_repository_url" {
  value = aws_ecr_repository.api.repository_url
}

output "ecr_repository_arn" {
  value = aws_ecr_repository.api.arn
}

output "ci_image_role_arn" {
  value = aws_iam_role.ci_image.arn
}

output "ssm_session_log_group" {
  value = aws_cloudwatch_log_group.ssm_sessions.name
}
