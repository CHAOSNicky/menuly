# Network (doc 10 §3, D-24): one VPC, two Availability Zones; public subnets
# for the instance (public IPv4, no NAT gateway); private subnets for RDS;
# S3 gateway endpoint (no charge). ECR, SSM, CloudWatch and SES are reached
# over the internet gateway.

locals {
  azs = slice(data.aws_availability_zones.available.names, 0, 2)
}

resource "aws_vpc" "this" {
  cidr_block           = var.vpc_cidr
  enable_dns_support   = true
  enable_dns_hostnames = true
  tags = {
    Name      = local.name
    component = "network"
  }
}

resource "aws_internet_gateway" "this" {
  vpc_id = aws_vpc.this.id
  tags = {
    Name      = local.name
    component = "network"
  }
}

resource "aws_subnet" "public" {
  count                   = 2
  vpc_id                  = aws_vpc.this.id
  availability_zone       = local.azs[count.index]
  cidr_block              = cidrsubnet(var.vpc_cidr, 4, count.index)
  map_public_ip_on_launch = false # the launch template assigns the address (design §3.8.3)
  tags = {
    Name      = "${local.name}-public-${local.azs[count.index]}"
    component = "network"
    tier      = "public"
  }
}

resource "aws_subnet" "private" {
  count             = 2
  vpc_id            = aws_vpc.this.id
  availability_zone = local.azs[count.index]
  cidr_block        = cidrsubnet(var.vpc_cidr, 4, count.index + 8)
  tags = {
    Name      = "${local.name}-private-${local.azs[count.index]}"
    component = "network"
    tier      = "private"
  }
}

resource "aws_route_table" "public" {
  vpc_id = aws_vpc.this.id
  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = aws_internet_gateway.this.id
  }
  tags = {
    Name      = "${local.name}-public"
    component = "network"
  }
}

resource "aws_route_table_association" "public" {
  count          = 2
  subnet_id      = aws_subnet.public[count.index].id
  route_table_id = aws_route_table.public.id
}

# Private subnets have no route to the internet.
resource "aws_route_table" "private" {
  vpc_id = aws_vpc.this.id
  tags = {
    Name      = "${local.name}-private"
    component = "network"
  }
}

resource "aws_route_table_association" "private" {
  count          = 2
  subnet_id      = aws_subnet.private[count.index].id
  route_table_id = aws_route_table.private.id
}

resource "aws_vpc_endpoint" "s3" {
  vpc_id            = aws_vpc.this.id
  service_name      = "com.amazonaws.${local.region}.s3"
  vpc_endpoint_type = "Gateway"
  route_table_ids   = [aws_route_table.public.id]
  tags = {
    Name      = "${local.name}-s3"
    component = "network"
  }
}

# The default security group of the VPC admits nothing.
resource "aws_default_security_group" "this" {
  vpc_id = aws_vpc.this.id
}

data "aws_ec2_managed_prefix_list" "cloudfront_origin_facing" {
  name = "com.amazonaws.global.cloudfront.origin-facing"
}

# Origin instance: HTTPS only from CloudFront's origin-facing addresses
# (doc 10 §6.5); no SSH (Session Manager only). Outbound open: ECR, SSM,
# CloudWatch, SES, S3 and RDS are reached from here.
resource "aws_security_group" "origin" {
  name        = "${local.name}-origin"
  description = "Menuly ${var.env} origin instance: HTTPS from CloudFront only"
  vpc_id      = aws_vpc.this.id
  tags = {
    Name      = "${local.name}-origin"
    component = "compute"
  }
}

resource "aws_vpc_security_group_ingress_rule" "origin_https_from_cloudfront" {
  security_group_id = aws_security_group.origin.id
  description       = "HTTPS from CloudFront origin-facing servers"
  ip_protocol       = "tcp"
  from_port         = 443
  to_port           = 443
  prefix_list_id    = data.aws_ec2_managed_prefix_list.cloudfront_origin_facing.id
}

resource "aws_vpc_security_group_egress_rule" "origin_all" {
  security_group_id = aws_security_group.origin.id
  description       = "Outbound to AWS service endpoints, package repositories and RDS"
  ip_protocol       = "-1"
  cidr_ipv4         = "0.0.0.0/0"
}

resource "aws_security_group" "database" {
  name        = "${local.name}-database"
  description = "Menuly ${var.env} RDS: PostgreSQL from the origin instance only"
  vpc_id      = aws_vpc.this.id
  tags = {
    Name      = "${local.name}-database"
    component = "database"
  }
}

resource "aws_vpc_security_group_ingress_rule" "database_from_origin" {
  security_group_id            = aws_security_group.database.id
  description                  = "PostgreSQL from the origin instance"
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
  referenced_security_group_id = aws_security_group.origin.id
}

resource "aws_db_subnet_group" "this" {
  name        = local.name
  description = "Menuly ${var.env} private database subnets"
  subnet_ids  = aws_subnet.private[*].id
  tags = {
    component = "database"
  }
}

# Logging per doc 09 §7.4: connections, disconnections and DDL; TLS required.
resource "aws_db_parameter_group" "this" {
  name        = "${local.name}-pg17"
  family      = "postgres17"
  description = "Menuly ${var.env} PostgreSQL 17"
  parameter {
    name  = "log_connections"
    value = "1"
  }
  parameter {
    name  = "log_disconnections"
    value = "1"
  }
  parameter {
    name  = "log_statement"
    value = "ddl"
  }
  parameter {
    name  = "rds.force_ssl"
    value = "1"
  }
  tags = {
    component = "database"
  }
}
