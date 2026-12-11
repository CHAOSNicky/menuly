# Menuly — Design Documents

Phase 1 design package. **Status:** the founder authorized T2 (repository and CI skeleton) and preparation work; T2 is built. **T3 (staging infrastructure) was authorized on 2026-12-11 (R23)** but waits for T1 (AWS account and domain, founder actions), so no infrastructure has been provisioned. **T3 work is paused** by the founder (R24) and resumes only on the founder's word; no T3 code is in the repository yet. Production and later steps are not authorized. P1 (documentation approval) was approved on 2026-12-10 against baseline commit `3b9d9f6`; later founder decisions are recorded in the register. Every founder decision is confirmed (the R24 review questions were answered in R25); two inputs remain: the legal entity name (D-33) and the pilot terms (D-93); gate V1 passed (R20); validation gates V2–V7, legal gates and verifications remain (register §2). Decision status lives in the decision register; where any document conflicts with it, the register wins.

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
| 10 | [AWS infrastructure](10-aws-infrastructure-options.md) | Confirmed infrastructure (D-24, D-24a, D-24b, D-80), validation gates V1–V7 (V1 passed, V2–V7 not completed), operations decisions, residual risks, comparison history |
| 11 | [Decision proposals A–E](11-open-decision-proposals.md) | A Sentry · B analytics privacy · C retention · D Workspace · E trial expiry — all decided 2026-12-10; kept as reasoning |
| 12 | [Prerequisites and launch gates](12-prerequisites-and-launch-gates.md) | Consolidated prerequisites, stage-specific decisions and launch gates |
| adr | [Architecture decision records](adr/README.md) | ADR-001–ADR-011 (R25): founder-confirmed parts and technical recommendations marked separately |
| prep | [V1 Pricing Calculator inputs](prep/v1-pricing-calculator-inputs.md) | Input specification **accepted** (R18), amended for the phase-1 cost reductions (R19, D-91); §7 result sheet for the R19 run; **V1 passed** (R20) |
| prep | [V1 Pricing Calculator results](prep/v1-calculator-results.md) | Current evidence for the ₹6,000/month target (R22, D-92; exports in `prep/v1-evidence/r22-inputs/`); V1 passed in R20 on the R19 figures (`r19-inputs/`); R18 run superseded (`r18-inputs/`) |
| prep | [Doc 10 §6 desk review](prep/doc10-s6-desk-review.md) | Desk review required by D-24a before T3: **accepted** by the founder (2026-12-11, R17); no gate passed |
| prep | [Origin resilience design](prep/origin-resilience-design.md) | **Approved design** (D-90, 2026-12-11; not built, not validated): health, ECS deploy/rollback/replacement, error pages, menu and QR fallback, origin certificate (D-81–D-88, D-24c, D-75a) |

Legend: **[C]** confirmed · **[R]** technical recommendation (implementation detail, not a founder decision) · **[D-xx]** open decision (none; open inputs: D-33 entity name, D-93 pilot terms).
