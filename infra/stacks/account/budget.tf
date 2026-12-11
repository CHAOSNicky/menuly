# D-92 (R22): account-level monthly cost budget at the Rs 6,000 target
# (D-78 budgets). Tax is excluded: the limit is the pre-GST equivalent.

resource "aws_budgets_budget" "monthly_target" {
  name         = "menuly-monthly-target"
  budget_type  = "COST"
  limit_amount = format("%.2f", var.monthly_budget_usd)
  limit_unit   = "USD"
  time_unit    = "MONTHLY"

  cost_types {
    include_tax          = false
    include_support      = true
    include_subscription = true
    include_upfront      = true
    include_recurring    = true
    include_refund       = false
    include_credit       = false # credits and free tiers stay outside the baseline (D-92)
  }

  notification {
    comparison_operator        = "GREATER_THAN"
    threshold                  = 80
    threshold_type             = "PERCENTAGE"
    notification_type          = "ACTUAL"
    subscriber_email_addresses = var.budget_alert_emails
  }

  notification {
    comparison_operator        = "GREATER_THAN"
    threshold                  = 100
    threshold_type             = "PERCENTAGE"
    notification_type          = "FORECASTED"
    subscriber_email_addresses = var.budget_alert_emails
  }
}
