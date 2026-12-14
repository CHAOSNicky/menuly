# One trail (D-89 amended by D-95): management events, plus read-only
# GetObject data events on the logs/ prefix only, because the log archives
# contain visitor IP addresses and every read must be auditable. Nothing is
# logged for other prefixes.

resource "aws_cloudtrail" "this" {
  # checkov:skip=CKV_AWS_35: log files use S3 encryption with the AWS-managed key, no customer-managed KMS key (D-95; doc 10 deliberately not built)
  # checkov:skip=CKV_AWS_252: no per-delivery SNS notifications; nobody consumes them (D-95)
  # checkov:skip=CKV2_AWS_10: no CloudWatch Logs; the trail stays in S3 (doc 10 §8, D-95 cost)
  name                          = local.name
  s3_bucket_name                = aws_s3_bucket.data.bucket
  s3_key_prefix                 = "cloudtrail"
  include_global_service_events = true
  is_multi_region_trail         = true
  enable_log_file_validation    = true

  advanced_event_selector {
    name = "Management events"
    field_selector {
      field  = "eventCategory"
      equals = ["Management"]
    }
  }

  advanced_event_selector {
    name = "Reads of log archives"
    field_selector {
      field  = "eventCategory"
      equals = ["Data"]
    }
    field_selector {
      field  = "resources.type"
      equals = ["AWS::S3::Object"]
    }
    field_selector {
      field  = "eventName"
      equals = ["GetObject"]
    }
    field_selector {
      field       = "resources.ARN"
      starts_with = ["${aws_s3_bucket.data.arn}/logs/"]
    }
  }

  depends_on = [aws_s3_bucket_policy.data]
}
