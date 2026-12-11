# One image repository for both environments: production deploys the exact
# digest that staging tested (D-75, design §3.3). Tags are immutable; images
# are referenced by digest.

resource "aws_ecr_repository" "api" {
  name                 = "menuly/api"
  image_tag_mutability = "IMMUTABLE"
  image_scanning_configuration {
    scan_on_push = true # basic scanning, no charge (D-76)
  }
  encryption_configuration {
    encryption_type = "AES256"
  }
  tags = {
    component = "ecr"
  }
}

# Retention (D-92: the last 10 releases). An image that matches a rule cannot
# be expired by a rule of lower priority, so an image deployed to an
# environment is kept while it is among that environment's last 10 deploys,
# however many newer builds exist. Deploy workflows add the
# `deployed-<env>-<n>` tag (a new tag on an existing image is allowed with
# immutable tags).
resource "aws_ecr_lifecycle_policy" "api" {
  repository = aws_ecr_repository.api.name
  policy = jsonencode({
    rules = [
      {
        rulePriority = 1
        description  = "Keep the last 10 production deploys"
        selection = {
          tagStatus     = "tagged"
          tagPrefixList = ["deployed-production-"]
          countType     = "imageCountMoreThan"
          countNumber   = 10
        }
        action = { type = "expire" }
      },
      {
        rulePriority = 2
        description  = "Keep the last 10 staging deploys"
        selection = {
          tagStatus     = "tagged"
          tagPrefixList = ["deployed-staging-"]
          countType     = "imageCountMoreThan"
          countNumber   = 10
        }
        action = { type = "expire" }
      },
      {
        rulePriority = 3
        description  = "Keep the last 10 builds of main"
        selection = {
          tagStatus     = "tagged"
          tagPrefixList = ["sha-"]
          countType     = "imageCountMoreThan"
          countNumber   = 10
        }
        action = { type = "expire" }
      },
      {
        rulePriority = 4
        description  = "Remove untagged images after 1 day"
        selection = {
          tagStatus   = "untagged"
          countType   = "sinceImagePushed"
          countUnit   = "days"
          countNumber = 1
        }
        action = { type = "expire" }
      },
    ]
  })
}
