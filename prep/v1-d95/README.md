# V1 — AWS Pricing Calculator estimate for D-95

**Status:** **passed**: estimate entered and accepted by the founder on 2026-12-14 (register V1, doc 12 §1.2).

The doc 10 §0 line items, entered in the AWS Pricing Calculator for **Asia Pacific (Mumbai) `ap-south-1`**, Expected pilot usage for 10 restaurants (doc 10 §1). Exports: [`estimate.csv`](estimate.csv), [`estimate.json`](estimate.json), [`estimate.pdf`](estimate.pdf). Online copy (read-only, no personal data): https://calculator.aws/#/estimate?id=1a261765ba31973228f758c7c1618e8739abe298

## Result

| Calculator line      | Inputs                                                                                                                                                 | USD/month |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ | --------- |
| Amazon EC2           | 1 × `t4g.small`, Linux, EC2 Instance Savings Plan 1 year no upfront; 30 GB gp3; daily snapshots, 1 GB changed per day; 36 GB/month out to the internet | 14.11     |
| Public IPv4 (VPC)    | 1 in-use address (the Elastic IP)                                                                                                                      | 3.65      |
| Amazon S3            | 34 GB Standard; 30,000 PUT/LIST and 200,000 GET a month                                                                                                | 1.08      |
| Amazon Route 53      | 1 hosted zone; 250,000 standard queries a month                                                                                                        | 0.60      |
| Amazon CloudWatch    | 1 custom metric; 3 standard alarms; 0.1 GB of logs                                                                                                     | 0.67      |
| AWS Lambda           | Arm; 8,640 invocations a month                                                                                                                         | 0.00      |
| **Calculator total** |                                                                                                                                                        | **20.10** |

Not entered in the calculator (each ≈ 0 at pilot volume, priced from the doc 10 §0 lines): SES (≈ 1,000 messages, ≈ 0.10), CloudTrail `GetObject` data events on `logs/` (≈ 0.01), EventBridge Scheduler, SNS email, SSM Parameter Store standard, AWS-managed KMS keys, Data Lifecycle Manager, the CloudTrail management trail (first copy) and one AWS Budget.

| Case                                                    | USD/month before GST | ₹/month with 18 % GST at ₹100/USD |
| ------------------------------------------------------- | -------------------- | --------------------------------- |
| Expected, Savings Plan                                  | ≈ 20.2               | ≈ 2,380                           |
| Expected, On-Demand (EC2 instance 8.18 instead of 5.18) | ≈ 23.2               | ≈ 2,740                           |
| **D-95 ceiling**                                        | **≤ 33.9**           | **< 4,000**                       |

## Differences from the doc 10 §0 estimate (≈ 18.4 USD)

- The EC2 line is 14.11 against doc 10's 12.3 for instance, volume, snapshots and data transfer together. The instance (5.18 Savings Plan, 8.18 On-Demand) matches doc 10. The calculator bills a first full snapshot of the 30 GB volume plus the daily changes, where doc 10 assumed about 10 GB billed; the real figure depends on the used space and is measured after launch.
- The calculator's prices exclude the free tiers, like doc 10.
