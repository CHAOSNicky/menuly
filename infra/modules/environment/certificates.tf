# Viewer certificate for CloudFront (us-east-1): the environment apex and its
# wildcard (doc 03 §4; D-45 for staging). ACM public certificates are free.

resource "aws_acm_certificate" "viewer" {
  provider                  = aws.us_east_1
  domain_name               = local.apex_host
  subject_alternative_names = [local.wildcard_host]
  validation_method         = "DNS"
  key_algorithm             = "EC_prime256v1"
  tags = {
    component = "cdn"
  }
  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_route53_record" "viewer_validation" {
  for_each = {
    for o in aws_acm_certificate.viewer.domain_validation_options : o.domain_name => {
      name   = o.resource_record_name
      type   = o.resource_record_type
      record = o.resource_record_value
    }
  }
  zone_id         = data.aws_route53_zone.root.zone_id
  name            = each.value.name
  type            = each.value.type
  ttl             = 300
  records         = [each.value.record]
  allow_overwrite = true
}

resource "aws_acm_certificate_validation" "viewer" {
  provider                = aws.us_east_1
  certificate_arn         = aws_acm_certificate.viewer.arn
  validation_record_fqdns = [for r in aws_route53_record.viewer_validation : r.fqdn]
}
