# Menuly — Design Documents

Phase 1 design package. **Status: awaiting founder approval of the 2026-12-10 update. No application code or infrastructure has been built.** Decision status lives in the decision register; where any document conflicts with it, the register wins.

| # | Document | Contents |
|---|---|---|
| 00 | [Handover](00-handover.md) | Original founder handover (historical; some decisions superseded) |
| 01 | [Discovery review](01-discovery-review.md) | First review, challenges and their outcomes |
| 02 | [PRD](02-prd.md) | Phase 1 requirements with thin-release markers |
| 03 | [System architecture](03-system-architecture.md) | Hosts and cookies, modules, authorization, publishing and fast updates, media, security |
| 04 | [Domain model](04-domain-model.md) | Entities, state machines, proposed permission matrix, invariants |
| 05 | [Database design](05-database-design.md) | PostgreSQL schema (illustrative DDL), RLS, retention, backups |
| 06 | [Implementation roadmap](06-implementation-plan.md) | Thin-release steps T0–T15 in dependency order; later Phase 1 stages |
| 07 | [Decision register](07-decision-register.md) | Confirmed decisions, open decisions, superseded statements |
| 08 | [Pilot success criteria](08-pilot-success-criteria.md) | Accepted must-pass gates and improvement metrics |
| 09 | [Pilot observability plan](09-pilot-observability-plan.md) | Events, sources, scorecards, alerts, retention, privacy, costs, checklist F |
| 10 | [AWS infrastructure options](10-aws-infrastructure-options.md) | Cost-optimised comparison (decision open) |
| 11 | [Open decision proposals](11-open-decision-proposals.md) | A Sentry · B analytics privacy · C retention · D Workspace · E trial/subscription expiry |
| 12 | [Prerequisites and launch gates](12-prerequisites-and-launch-gates.md) | Consolidated prerequisites and launch gates |

Legend: **[C]** confirmed · **[R]** recommendation awaiting approval · **[D-xx]** open decision.
