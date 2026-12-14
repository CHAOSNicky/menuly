# One VPC, one public subnet in one Availability Zone (D-95). No NAT gateway,
# no private subnets, no interface endpoints; S3 through a gateway endpoint.

resource "aws_vpc" "this" {
  # checkov:skip=CKV2_AWS_11: no VPC flow logs; Caddy access logs cover web traffic and flow logs cost extra (D-95)
  cidr_block           = "10.20.0.0/16"
  enable_dns_support   = true
  enable_dns_hostnames = true
  tags = {
    Name = local.name
  }
}

# The VPC's default security group is unused; with no rules it allows nothing.
resource "aws_default_security_group" "this" {
  vpc_id = aws_vpc.this.id
  tags = {
    Name = "${local.name}-default-unused"
  }
}

resource "aws_internet_gateway" "this" {
  vpc_id = aws_vpc.this.id
  tags = {
    Name = local.name
  }
}

resource "aws_subnet" "public" {
  vpc_id                  = aws_vpc.this.id
  cidr_block              = "10.20.0.0/24"
  availability_zone       = var.availability_zone
  map_public_ip_on_launch = false # the instance uses the Elastic IP
  tags = {
    Name = "${local.name}-public"
  }
}

resource "aws_route_table" "public" {
  vpc_id = aws_vpc.this.id
  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = aws_internet_gateway.this.id
  }
  tags = {
    Name = "${local.name}-public"
  }
}

resource "aws_route_table_association" "public" {
  subnet_id      = aws_subnet.public.id
  route_table_id = aws_route_table.public.id
}

resource "aws_vpc_endpoint" "s3" {
  vpc_id            = aws_vpc.this.id
  service_name      = "com.amazonaws.${local.region}.s3"
  vpc_endpoint_type = "Gateway"
  route_table_ids   = [aws_route_table.public.id]
  tags = {
    Name = "${local.name}-s3"
  }
}

# Inbound HTTP and HTTPS only; no SSH (Session Manager instead).
resource "aws_security_group" "instance" {
  name        = "${local.name}-instance"
  description = "Menuly production instance: HTTP and HTTPS in, all out"
  vpc_id      = aws_vpc.this.id
  tags = {
    Name = "${local.name}-instance"
  }
}

resource "aws_vpc_security_group_ingress_rule" "web" {
  # checkov:skip=CKV_AWS_260: port 80 serves the ACME HTTP challenge and redirects to HTTPS (doc 10: inbound 80 and 443 only)
  for_each          = toset(["80", "443"])
  security_group_id = aws_security_group.instance.id
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "tcp"
  from_port         = tonumber(each.key)
  to_port           = tonumber(each.key)
  description       = "Public web traffic (Caddy)"
}

resource "aws_vpc_security_group_egress_rule" "all" {
  security_group_id = aws_security_group.instance.id
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "-1"
  description       = "Package repositories, AWS APIs, Lets Encrypt (ACME)"
}
