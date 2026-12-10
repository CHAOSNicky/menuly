# Menuly — Design Documents

Phase 1 design package. **Status: documentation only. No application code or infrastructure has been built, and no implementation (including T1 and T2) is authorized until the founder's separate go-ahead.** P1 (documentation approval) was approved on 2026-12-10 against baseline commit `3b9d9f6`; later founder decisions are recorded in the register. Decision status lives in the decision register; where any document conflicts with it, the register wins.

| # | Document | Contents |
|---|---|---|
| 00 | [Project overview and handover](00-handover.md) | Current project overview with decision statuses; changelog |
| — | [Original handover (archive)](archive/00-handover-original.md) | Original founder handover, verbatim (historical) |
| 01 | [Discovery review](01-discovery-review.md) | First review, challenges and their outcomes (historical) |
| 02 | [PRD](02-prd.md) | Phase 1 requirements with thin-release markers |
| 03 | [System architecture](03-system-architecture.md) | Hosts and cookies, modules, authorization, publishing and fast updates, media, security |
| 04 | [Domain model](04-domain-model.md) | Entities, state machines, permission matrix (D-41), invariants |
| 05 | [Database design](05-database-design.md) | PostgreSQL schema (illustrative DDL), RLS, retention, backups |
| 06 | [Implementation roadmap](06-implementation-plan.md) | Thin-release steps T0–T15 (incl. T8a translations) in dependency order; later Phase 1 stages |
| 07 | [Decision register](07-decision-register.md) | Confirmed decisions, open decisions, validation gates, superseded statements (authoritative) |
| 08 | [Pilot success criteria](08-pilot-success-criteria.md) | Accepted must-pass gates and improvement metrics |
| 09 | [Pilot observability plan](09-pilot-observability-plan.md) | Events, sources, scorecards, alerts, retention, privacy, costs, checklist F |
| 10 | [AWS infrastructure](10-aws-infrastructure-options.md) | Confirmed direction (D-24), validation gates V1–V7 (not completed), operations decisions, residual risks, comparison history |
| 11 | [Open decision proposals](11-open-decision-proposals.md) | A Sentry · B analytics privacy · C retention · D Workspace · E trial expiry (core decided as D-04) |
| 12 | [Prerequisites and launch gates](12-prerequisites-and-launch-gates.md) | Consolidated prerequisites, stage-specific decisions and launch gates |

Legend: **[C]** confirmed · **[R]** recommendation awaiting approval · **[D-xx]** open decision.
