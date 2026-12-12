# All public hostnames point at the Elastic IP (D-01; no CDN, D-95). The
# wildcard covers {slug}.menuly.co.in; Caddy issues each certificate on
# demand after the API confirms the slug.

resource "aws_route53_record" "web" {
  for_each = toset(["", "app.", "admin.", "*."])
  zone_id  = data.aws_route53_zone.root.zone_id
  name     = "${each.key}${local.domain}"
  type     = "A"
  ttl      = 300
  records  = [aws_eip.this.public_ip]
}

# Only Let's Encrypt may issue certificates for the domain.
resource "aws_route53_record" "caa" {
  zone_id = data.aws_route53_zone.root.zone_id
  name    = local.domain
  type    = "CAA"
  ttl     = 3600
  records = ["0 issue \"letsencrypt.org\"", "0 issuewild \";\""]
}
