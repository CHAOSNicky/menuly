# CloudFront (doc 03 §4 and §7.3; design §4.2, §5.4): four distributions per
# environment.
#
#   menus  *.<env domain>        public menus; /api/public/menus/* through the
#                                origin group API -> S3 fallback (D-86)
#   apex   <env domain>          main website; /q/* through the origin group
#   app    app.<env domain>      restaurant dashboard; /api/* -> API
#   admin  admin.<env domain>    internal dashboard; /api/* -> API
#
# The viewer Host is never forwarded to the API: the viewer-request function
# sends X-Menuly-Viewer-Host instead, and the API origin carries the secret
# X-Menuly-Origin-Verify header (doc 03 §4 item 3d). Error pages come from S3
# for 500/502/503/504 (D-85). WAF deferred (D-24).

locals {
  managed_cache_policy = {
    caching_optimized = "658327ea-f89d-4fab-a63d-7e88639e58f6"
    caching_disabled  = "4135ea2d-6df8-44a3-9df3-4b5a84be39ad"
  }
  managed_origin_request_policy = {
    all_viewer_except_host = "b689b0a8-53d0-40ab-baf2-68738e2966ac"
  }

  error_pages = {
    menus = "menu-unavailable.html"
    apex  = "menu-unavailable.html"
    app   = "service-unavailable.html"
    admin = "service-unavailable.html"
  }

  # Error-caching TTL (design §4.2, R11): 10 s for menus and QR links, 0 s for
  # dashboards so a cached 502 never outlasts a deploy or cutover.
  error_caching_ttl = {
    menus = 10
    apex  = 10
    app   = 0
    admin = 0
  }

  distributions = {
    menus = {
      alias        = local.wildcard_host
      web_path     = "/public-menu"
      function     = "menus"
      logging      = true
      comment      = "Menuly ${var.env} public menus"
      api_origin   = "api-fast"
      api_patterns = []
    }
    apex = {
      alias        = local.apex_host
      web_path     = "/site"
      function     = "apex"
      logging      = true
      comment      = "Menuly ${var.env} main site and QR links"
      api_origin   = "api-fast"
      api_patterns = []
    }
    app = {
      alias        = local.app_host
      web_path     = "/restaurant-dashboard"
      function     = "dashboard"
      logging      = false
      comment      = "Menuly ${var.env} restaurant dashboard"
      api_origin   = "api-dashboard"
      api_patterns = ["/api/*"]
    }
    admin = {
      alias        = local.admin_host
      web_path     = "/admin-dashboard"
      function     = "dashboard"
      logging      = false
      comment      = "Menuly ${var.env} internal dashboard"
      api_origin   = "api-dashboard"
      api_patterns = ["/api/*"]
    }
  }

  # Style hashes of the error pages, for their Content-Security-Policy
  # (the same values `pnpm error-pages:check` prints).
  error_page_style_hashes = [
    for f in ["menu-unavailable.html", "service-unavailable.html"] :
    "'sha256-${base64sha256(regex("(?s)<style>(.*?)</style>", file("${var.error_pages_dir}/${f}"))[0])}'"
  ]
}

resource "random_password" "origin_verify" {
  length  = 48
  special = false
}

resource "aws_cloudfront_origin_access_control" "s3" {
  name                              = "${local.name}-s3"
  description                       = "Menuly ${var.env}: CloudFront to private S3 buckets"
  origin_access_control_origin_type = "s3"
  signing_behavior                  = "always"
  signing_protocol                  = "sigv4"
}

# Retired slug -> current slug (D-02), read by the menus function.
resource "aws_cloudfront_key_value_store" "retired_slugs" {
  name    = "${local.name}-retired-slugs"
  comment = "Menuly ${var.env}: retired restaurant slug -> current slug (301 at the edge)"
}

resource "aws_cloudfront_function" "this" {
  for_each = {
    menus     = templatefile("${path.module}/functions/menus.js", { kvs_id = aws_cloudfront_key_value_store.retired_slugs.id, env_domain = local.env_domain })
    apex      = file("${path.module}/functions/apex.js")
    dashboard = file("${path.module}/functions/dashboard.js")
  }
  name                         = "${local.name}-${each.key}"
  runtime                      = "cloudfront-js-2.0"
  comment                      = "Menuly ${var.env} viewer request (${each.key})"
  publish                      = true
  code                         = each.value
  key_value_store_associations = each.key == "menus" ? [aws_cloudfront_key_value_store.retired_slugs.arn] : null
}

# Menu snapshot: path-only cache key; TTLs from the response
# (s-maxage=30, stale-while-revalidate=60, stale-if-error=86400; D-46).
resource "aws_cloudfront_cache_policy" "menu_api" {
  name        = "${local.name}-menu-api"
  comment     = "Public menu snapshot: path-only key, TTL from Cache-Control"
  min_ttl     = 0
  default_ttl = 0
  max_ttl     = 86400
  parameters_in_cache_key_and_forwarded_to_origin {
    enable_accept_encoding_brotli = true
    enable_accept_encoding_gzip   = true
    cookies_config {
      cookie_behavior = "none"
    }
    headers_config {
      header_behavior = "none"
    }
    query_strings_config {
      query_string_behavior = "none"
    }
  }
}

# Menu and QR origin requests carry only the viewer host header.
resource "aws_cloudfront_origin_request_policy" "viewer_host" {
  name    = "${local.name}-viewer-host"
  comment = "Forward only X-Menuly-Viewer-Host (no Host, cookies or query strings)"
  cookies_config {
    cookie_behavior = "none"
  }
  headers_config {
    header_behavior = "whitelist"
    headers {
      items = ["X-Menuly-Viewer-Host"]
    }
  }
  query_strings_config {
    query_string_behavior = "none"
  }
}

resource "aws_cloudfront_response_headers_policy" "errors" {
  name    = "${local.name}-errors"
  comment = "Static error pages (design §4.2)"
  security_headers_config {
    content_security_policy {
      content_security_policy = "default-src 'none'; style-src ${join(" ", local.error_page_style_hashes)}; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
      override                = true
    }
    content_type_options {
      override = true
    }
  }
  custom_headers_config {
    items {
      header   = "Cache-Control"
      value    = "no-store"
      override = true
    }
  }
}

# Baseline headers for every other response. Application CSPs are added with
# the apps (T5, T12).
resource "aws_cloudfront_response_headers_policy" "baseline" {
  name    = "${local.name}-baseline"
  comment = "HSTS, nosniff, referrer policy, frame denial"
  security_headers_config {
    strict_transport_security {
      access_control_max_age_sec = 31536000
      include_subdomains         = false # doc 03 §10: once every subdomain is HTTPS
      override                   = true
    }
    content_type_options {
      override = true
    }
    referrer_policy {
      referrer_policy = "strict-origin-when-cross-origin"
      override        = true
    }
    frame_options {
      frame_option = "DENY"
      override     = true
    }
  }
}

resource "aws_cloudfront_distribution" "this" {
  for_each = local.distributions

  enabled             = true
  comment             = each.value.comment
  aliases             = [each.value.alias]
  price_class         = "PriceClass_200" # includes India edge locations
  http_version        = "http2and3"
  is_ipv6_enabled     = true
  default_root_object = "index.html"
  wait_for_deployment = false

  viewer_certificate {
    acm_certificate_arn      = aws_acm_certificate_validation.viewer.certificate_arn
    ssl_support_method       = "sni-only"
    minimum_protocol_version = "TLSv1.2_2021"
  }

  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }

  dynamic "logging_config" {
    for_each = each.value.logging ? [1] : []
    content {
      bucket          = aws_s3_bucket.this["logs"].bucket_regional_domain_name
      prefix          = "cloudfront/${each.key}/"
      include_cookies = false
    }
  }

  # ---- origins

  origin {
    origin_id                = "web"
    domain_name              = aws_s3_bucket.this["web"].bucket_regional_domain_name
    origin_path              = each.value.web_path
    origin_access_control_id = aws_cloudfront_origin_access_control.s3.id
  }

  origin {
    origin_id                = "errors"
    domain_name              = aws_s3_bucket.this["web"].bucket_regional_domain_name
    origin_access_control_id = aws_cloudfront_origin_access_control.s3.id
  }

  # API origin. Menus and QR: connection 3 s x 2 attempts, response 4 s
  # (design §5.4). Dashboards: response 30 s (design §4.2).
  origin {
    origin_id           = each.value.api_origin
    domain_name         = local.origin_host
    connection_attempts = 2
    connection_timeout  = 3
    custom_origin_config {
      http_port                = 80
      https_port               = 443
      origin_protocol_policy   = "https-only"
      origin_ssl_protocols     = ["TLSv1.2"]
      origin_read_timeout      = each.value.api_origin == "api-fast" ? 4 : 30
      origin_keepalive_timeout = 5
    }
    custom_header {
      name  = "X-Menuly-Origin-Verify"
      value = random_password.origin_verify.result
    }
  }

  dynamic "origin" {
    for_each = contains(["menus", "apex"], each.key) ? [1] : []
    content {
      origin_id                = "fallback"
      domain_name              = aws_s3_bucket.this["fallback"].bucket_regional_domain_name
      origin_path              = "/fallback"
      origin_access_control_id = aws_cloudfront_origin_access_control.s3.id
    }
  }

  dynamic "origin" {
    for_each = each.key == "menus" ? [1] : []
    content {
      origin_id                = "published"
      domain_name              = aws_s3_bucket.this["published"].bucket_regional_domain_name
      origin_access_control_id = aws_cloudfront_origin_access_control.s3.id
    }
  }

  # Origin failover (D-86): 500, 502, 503 (includes connection failure) and
  # 504 (includes response timeout) move the request to the S3 copy.
  dynamic "origin_group" {
    for_each = contains(["menus", "apex"], each.key) ? [1] : []
    content {
      origin_id = "api-with-fallback"
      failover_criteria {
        status_codes = [500, 502, 503, 504]
      }
      member {
        origin_id = "api-fast"
      }
      member {
        origin_id = "fallback"
      }
    }
  }

  # ---- behaviours

  default_cache_behavior {
    target_origin_id           = "web"
    viewer_protocol_policy     = "redirect-to-https"
    allowed_methods            = ["GET", "HEAD"]
    cached_methods             = ["GET", "HEAD"]
    compress                   = true
    cache_policy_id            = local.managed_cache_policy.caching_optimized
    response_headers_policy_id = aws_cloudfront_response_headers_policy.baseline.id
    function_association {
      event_type   = "viewer-request"
      function_arn = aws_cloudfront_function.this[each.value.function].arn
    }
  }

  ordered_cache_behavior {
    path_pattern               = "/errors/*"
    target_origin_id           = "errors"
    viewer_protocol_policy     = "redirect-to-https"
    allowed_methods            = ["GET", "HEAD"]
    cached_methods             = ["GET", "HEAD"]
    compress                   = true
    cache_policy_id            = local.managed_cache_policy.caching_optimized
    response_headers_policy_id = aws_cloudfront_response_headers_policy.errors.id
  }

  dynamic "ordered_cache_behavior" {
    for_each = each.key == "menus" ? ["/api/public/menus/*"] : []
    content {
      path_pattern               = ordered_cache_behavior.value
      target_origin_id           = "api-with-fallback"
      viewer_protocol_policy     = "https-only"
      allowed_methods            = ["GET", "HEAD"]
      cached_methods             = ["GET", "HEAD"]
      compress                   = true
      cache_policy_id            = aws_cloudfront_cache_policy.menu_api.id
      origin_request_policy_id   = aws_cloudfront_origin_request_policy.viewer_host.id
      response_headers_policy_id = aws_cloudfront_response_headers_policy.baseline.id
      function_association {
        event_type   = "viewer-request"
        function_arn = aws_cloudfront_function.this["menus"].arn
      }
    }
  }

  dynamic "ordered_cache_behavior" {
    for_each = each.key == "menus" ? ["/img/*"] : []
    content {
      path_pattern               = ordered_cache_behavior.value
      target_origin_id           = "published"
      viewer_protocol_policy     = "redirect-to-https"
      allowed_methods            = ["GET", "HEAD"]
      cached_methods             = ["GET", "HEAD"]
      compress                   = true
      cache_policy_id            = local.managed_cache_policy.caching_optimized
      response_headers_policy_id = aws_cloudfront_response_headers_policy.baseline.id
    }
  }

  # QR links: no caching, every open reaches the API (D-03); failover to the
  # fallback page during an outage (D-86).
  dynamic "ordered_cache_behavior" {
    for_each = each.key == "apex" ? ["/q/*"] : []
    content {
      path_pattern               = ordered_cache_behavior.value
      target_origin_id           = "api-with-fallback"
      viewer_protocol_policy     = "redirect-to-https"
      allowed_methods            = ["GET", "HEAD"]
      cached_methods             = ["GET", "HEAD"]
      compress                   = true
      cache_policy_id            = local.managed_cache_policy.caching_disabled
      origin_request_policy_id   = aws_cloudfront_origin_request_policy.viewer_host.id
      response_headers_policy_id = aws_cloudfront_response_headers_policy.baseline.id
      function_association {
        event_type   = "viewer-request"
        function_arn = aws_cloudfront_function.this["apex"].arn
      }
    }
  }

  # Dashboard API: no caching; cookies, query strings and every viewer header
  # except Host are forwarded.
  dynamic "ordered_cache_behavior" {
    for_each = each.value.api_patterns
    content {
      path_pattern               = ordered_cache_behavior.value
      target_origin_id           = "api-dashboard"
      viewer_protocol_policy     = "https-only"
      allowed_methods            = ["GET", "HEAD", "OPTIONS", "PUT", "POST", "PATCH", "DELETE"]
      cached_methods             = ["GET", "HEAD"]
      compress                   = true
      cache_policy_id            = local.managed_cache_policy.caching_disabled
      origin_request_policy_id   = local.managed_origin_request_policy.all_viewer_except_host
      response_headers_policy_id = aws_cloudfront_response_headers_policy.baseline.id
      function_association {
        event_type   = "viewer-request"
        function_arn = aws_cloudfront_function.this["dashboard"].arn
      }
    }
  }

  # Error pages (D-85): 403 and 404 are not mapped, so API errors such as an
  # unknown slug reach the apps unchanged.
  dynamic "custom_error_response" {
    for_each = [500, 502, 503, 504]
    content {
      error_code            = custom_error_response.value
      response_code         = custom_error_response.value
      response_page_path    = "/errors/${local.error_pages[each.key]}"
      error_caching_min_ttl = local.error_caching_ttl[each.key]
    }
  }

  tags = {
    component = "cdn"
    name      = each.key
  }

  depends_on = [aws_s3_bucket_ownership_controls.this]
}

# ------------------------------------------------------------------ DNS

resource "aws_route53_record" "distribution" {
  for_each = {
    for pair in setproduct(keys(local.distributions), ["A", "AAAA"]) :
    "${pair[0]}-${pair[1]}" => { key = pair[0], type = pair[1] }
  }
  zone_id = data.aws_route53_zone.root.zone_id
  name    = local.distributions[each.value.key].alias
  type    = each.value.type
  alias {
    name                   = aws_cloudfront_distribution.this[each.value.key].domain_name
    zone_id                = aws_cloudfront_distribution.this[each.value.key].hosted_zone_id
    evaluate_target_health = false
  }
}
