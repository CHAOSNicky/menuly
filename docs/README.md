# Menuly — Design Documents

**Last updated:** 2026-12-13. Start with [`00-handover.md`](00-handover.md) §0. Decision status lives in the [decision register](07-decision-register.md); where any document conflicts with it, the register wins.

| # | Document | Contents |
|---|---|---|
| 00 | [Project overview and handover](00-handover.md) | Current state, next steps, decision summary |
| 02 | [PRD](02-prd.md) | Phase 1 requirements with thin-release markers |
| 03 | [System architecture](03-system-architecture.md) | Hosts and cookies, modules, authorization, publishing and fast updates, media, jobs, security, API conventions |
| 04 | [Domain model](04-domain-model.md) | Entities, state machines, permission matrix, invariants |
| 05 | [Database design](05-database-design.md) | PostgreSQL schema (illustrative DDL), RLS, retention, backups |
| 06 | [Implementation roadmap](06-implementation-plan.md) | Thin-release steps T0–T15 in dependency order; testing strategy; later Phase 1 stages |
| 07 | [Decision register](07-decision-register.md) | Decisions in force, gates, verifications and open items (authoritative) |
| 08 | [Pilot success criteria](08-pilot-success-criteria.md) | Must-pass criteria and improvement metrics |
| 09 | [Pilot observability plan](09-pilot-observability-plan.md) | Events, sources, scorecards, alerts, retention, privacy, costs, checklist F |
| 10 | [AWS infrastructure](10-aws-infrastructure-options.md) | D-95: one EC2 instance with Caddy and PostgreSQL, one S3 bucket, no staging, below ₹4,000/month; estimate, operations, security, validation checklist, residual risks, phase-2 path |
| 12 | [Prerequisites and launch gates](12-prerequisites-and-launch-gates.md) | Founder actions, stage-specific decisions, launch gates G1–G8 |
| adr | [Architecture decision records](adr/README.md) | ADR-001–ADR-009, ADR-011, ADR-012 |
| prep | `prep/v1-d95/` | Evidence for gate V1 (AWS Pricing Calculator exports), added when V1 is run |
| archive | [`archive/`](archive/) | History, kept unchanged: original founder handover, discovery review (01), decision proposals (11), full register history, doc 00 changelog, superseded infrastructure design and its preparation files, ADR-010 |

Legend: **[C]** confirmed · **[R]** technical recommendation (implementation detail, not a founder decision).
