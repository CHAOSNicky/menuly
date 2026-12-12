# Menuly — Design Documents

Phase 1 design package. **Status:** the founder authorized T2 (repository and CI skeleton) and preparation work; T2 is built. **T3 (infrastructure baseline) was authorized on 2026-12-11 (R23)** but waits for T1 (AWS account and domain, founder actions), so no infrastructure has been provisioned. T3 was paused for the documentation review (R24), resumed (R26) and, after the founder's R27 instruction (total AWS cost below ₹4,000 a month, no staging, decided by Claude under delegation), rewritten for the single production environment of **D-95 (confirmed R28)**; its code is in `../infra/`. The pilot launch and later steps are not authorized. P1 (documentation approval) was approved on 2026-12-10 against baseline commit `3b9d9f6`; later founder decisions are recorded in the register. Every other founder decision is confirmed; the founder's R29 answers are recorded (pilot of 10–15 restaurants, pilot terms set, legal work deferred until scaling, D-96; repository public, D-97); four R29 questions remain open; gate V1 is reopened for D-95; validation gates V1–V7 and verifications remain (register §2). Decision status lives in the decision register; where any document conflicts with it, the register wins.

| # | Document | Contents |
|---|---|---|
| 00 | [Project overview and handover](00-handover.md) | Current project overview with decision statuses; changelog |
| — | [Original handover (archive)](archive/00-handover-original.md) | Original founder handover, verbatim (historical) |
| 01 | [Discovery review](01-discovery-review.md) | First review, challenges and their outcomes (historical) |
| 02 | [PRD](02-prd.md) | Phase 1 requirements with thin-release markers |
| 03 | [System architecture](03-system-architecture.md) | Hosts and cookies, modules, authorization, publishing and fast updates, media, security |
| 04 | [Domain model](04-domain-model.md) | Entities, state machines, permission matrix (D-41, D-41a), invariants |
| 05 | [Database design](05-database-design.md) | PostgreSQL schema (illustrative DDL), RLS, retention, backups |
| 06 | [Implementation roadmap](06-implementation-plan.md) | Thin-release steps T0–T15 (incl. T8a translations) in dependency order; later Phase 1 stages |
| 07 | [Decision register](07-decision-register.md) | Confirmed decisions, remaining gates and inputs, superseded statements (authoritative) |
| 08 | [Pilot success criteria](08-pilot-success-criteria.md) | Accepted must-pass gates and improvement metrics |
| 09 | [Pilot observability plan](09-pilot-observability-plan.md) | Events, sources, scorecards, alerts, retention, privacy, costs, checklist F |
| 10 | [AWS infrastructure](10-aws-infrastructure-options.md) | Lean phase-1 infrastructure below ₹4,000/month (D-95, confirmed R28): one EC2 instance with Caddy and PostgreSQL, one S3 bucket, no staging; estimate, operations, security, validation checklist (V1 reopened, V2–V7 not completed), residual risks, phase-2 path |
| — | [AWS infrastructure, R26 version (archive)](archive/10-aws-infrastructure-options-r26.md) | The superseded D-24 design with staging, RDS, ECS and CloudFront (historical) |
| 11 | [Decision proposals A–E](11-open-decision-proposals.md) | A Sentry · B analytics privacy · C retention · D Workspace · E trial expiry — all decided 2026-12-10; kept as reasoning (infrastructure mentions predate D-95) |
| 12 | [Prerequisites and launch gates](12-prerequisites-and-launch-gates.md) | Consolidated prerequisites, stage-specific decisions and launch gates |
| adr | [Architecture decision records](adr/README.md) | ADR-001–ADR-011 (R25) and ADR-012 (R27, D-95, superseding ADR-010): founder-confirmed and technical-recommendation parts marked separately |
| prep | [V1 Pricing Calculator inputs](prep/v1-pricing-calculator-inputs.md) | **Superseded by D-95 (R27)** (historical): input specification for the D-24 configuration, accepted R18, amended R19; V1 passed on it in R20. V1 for D-95 uses doc 10 §0 |
| prep | [V1 Pricing Calculator results](prep/v1-calculator-results.md) | **Superseded by D-95 (R27)** (historical): evidence for the ₹6,000/month target of D-92 and the R19/R18 runs; V1 is reopened for D-95 |
| prep | [Doc 10 §6 desk review](prep/doc10-s6-desk-review.md) | **Superseded by D-95 (R27)** (historical): desk review of the D-24 checklist, accepted R17; the D-95 checklist is doc 10 §6 |
| prep | [Origin resilience design](prep/origin-resilience-design.md) | **Superseded by D-95 (R27)** (historical): the approved D-90 design for ECS deploys, readiness-gated replacement, menu and QR fallback and the origin certificate; never built |

Legend: **[C]** confirmed · **[R]** technical recommendation (implementation detail, not a founder decision) · **[D-xx]** open decision (none; open inputs: D-33 entity name, D-93 pilot terms).
