output "origin_ip" {
  value = aws_eip.origin.public_ip
}

output "eip_allocation_id" {
  value = aws_eip.origin.allocation_id
}

output "asg_name" {
  value = aws_autoscaling_group.this.name
}

output "launch_template_id" {
  value = aws_launch_template.this.id
}

output "final_snapshot_identifier" {
  value = aws_db_instance.this.final_snapshot_identifier
}

output "db_endpoint" {
  value = aws_db_instance.this.address
}

output "alarm_names" {
  value = sort([for a in aws_cloudwatch_metric_alarm.this : a.alarm_name])
}
