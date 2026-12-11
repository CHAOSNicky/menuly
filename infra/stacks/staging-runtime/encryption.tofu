# OpenTofu client-side state encryption with the staging KMS key (bootstrap
# stack). The state holds the CloudFront origin-verify header value; it never
# holds the origin private key or the database password (write-only values).
# Terraform ignores .tofu files; this stack is applied with OpenTofu only.
terraform {
  encryption {
    key_provider "aws_kms" "staging" {
      kms_key_id = "alias/menuly-staging"
      region     = "ap-south-1"
      key_spec   = "AES_256"
    }
    method "aes_gcm" "staging" {
      keys = key_provider.aws_kms.staging
    }
    state {
      method   = method.aes_gcm.staging
      enforced = true
    }
    plan {
      method   = method.aes_gcm.staging
      enforced = true
    }
  }
}
