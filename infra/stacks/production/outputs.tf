output "instance_id" {
  value = aws_instance.this.id
}

output "public_ip" {
  value = aws_eip.this.public_ip
}

output "bucket" {
  value = aws_s3_bucket.data.bucket
}

output "alerts_topic_arn" {
  value = aws_sns_topic.alerts.arn
}

output "github_role_arns" {
  value = {
    release = aws_iam_role.release.arn
    deploy  = aws_iam_role.deploy.arn
  }
}
