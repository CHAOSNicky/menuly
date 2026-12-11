# ECS on the EC2 launch type (D-81, D-75a): a cluster with no capacity
# provider and Container Insights off (no extra charge, design §1). Task
# definitions are registered by the deploy workflow from infra/ecs/*.json;
# the services are part of the runtime module.

resource "aws_ecs_cluster" "this" {
  name = local.ecs_cluster_name
  setting {
    name  = "containerInsights"
    value = "disabled"
  }
  tags = {
    component = "compute"
  }
}
