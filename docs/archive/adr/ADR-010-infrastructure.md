# ADR-010 — Infrastructure

**Status:** **Superseded by [ADR-012](ADR-012-lean-phase1-infrastructure.md)** (R27, D-95, confirmed R28). Previously accepted (2026-12-11, R25), written after gate V1 passed (R20). **Founder-confirmed:** AWS direction (D-24) and gate sequence (D-24a); infrastructure details (D-24b, D-24c); one account separated by VPC and IAM (D-80); ECS on EC2 with per-task roles (D-81) and service-update deploys (D-75a); phase-1 cost reductions (D-91) and the ₹6,000/month target (D-92, confirmed R25). **Validation:** V1 passed; V2–V7 open. **Technical recommendations [R]:** module layout and resource details in the OpenTofu code.
**Detail:** [`../10-aws-infrastructure-options.md`](../10-aws-infrastructure-options.md); [`../prep/origin-resilience-design.md`](../prep/origin-resilience-design.md); [`../prep/v1-calculator-results.md`](../prep/v1-calculator-results.md).

## Context
The pilot needs a reliable, low-cost platform in Mumbai (`ap-south-1`) that a small team can run, with a monthly AWS bill below ₹6,000 including GST.

## Decision
- CloudFront in front of a single EC2 `t4g.small` instance as a direct origin (no load balancer), with an Elastic IP; API and worker as ECS tasks on it.
- RDS PostgreSQL `db.t4g.micro` Single-AZ with 14-day point-in-time recovery; private S3 buckets; SES; SSM Parameter Store for secrets; the origin certificate (Let's Encrypt DNS-01) in Secrets Manager.
- OpenTofu for all resources; GitHub Actions with OIDC roles per environment; manual approval for production; immutable image digests.
- Staging has production's shape and is created on demand and destroyed when idle; staging and production share one account, separated by VPC, IAM, tags and state.
- Observability within the cost target: CloudWatch Logs (30 days plus S3 exports kept 180 days), 9 custom metrics, 12 alarms, a Lambda uptime check every 5 minutes.
- At production launch, after V3, a 1-year no-upfront EC2 Savings Plan and RDS reservation (D-92).

## Consequences
- Single-AZ and a single instance accept short outages, covered by the stale cache, the S3 menu fallback and readiness-gated instance replacement (D-83, D-84, D-86).
- Provisioning waits for T1 (AWS account and domain) and T3's resumption; production needs every gate V1–V7 with evidence.

## Alternatives considered
Fargate or a load balancer (rejected on cost for the pilot); Multi-AZ RDS (revisited after the pilot, D-27); separate AWS accounts (accepted residual risk, D-80).
