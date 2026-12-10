# 06 — Phased Implementation Plan

**Status:** Draft for founder review. No calendar dates are committed. Sizes are relative (S/M/L) for one small team and will be re-estimated after Stage 0.

---

## 1. Approach

The handover's suggested sequence (§20) builds by layer: foundation → menu → photography → public menu → translation/analytics/billing. **Recommendation:** build a thin **vertical slice** first, so a real restaurant menu can be published on a subdomain early, and then deepen each area. This reduces integration risk (the publishing snapshot touches every module) and lets the pilot start earlier (C1, D-29). All confirmed Phase 1 scope remains in the plan.

Every stage ships with: migrations, OpenAPI updates, unit + integration tests, tenant-isolation tests for new endpoints, audit events, docs updates, and a staging deploy.

## 2. Stages

### Stage 0 — Design closure (current)
**Goal:** approve this design and close blocking decisions.
- Founder review of docs 01–07.
- Close decisions marked "blocks Stage 1" in the register.
- Write ADR-001…008 (see `03-system-architecture.md` §17).
- Produce the OpenAPI contract for Stage 1–2 endpoints.
- Define the pilot success thresholds (founder).
**Exit:** written approval of scope, architecture and the Stage 1 decisions.

### Stage 1 — Platform foundation (M)
- Monorepo: pnpm workspaces, Go module, lint/format, `docker-compose` (Postgres, MinIO, Mailpit), Makefile/task runner, CLAUDE.md.
- CI (GitHub Actions): Go tests with Postgres container, TS typecheck/lint/test, OpenAPI lint, migration check, RLS-coverage check.
- Go API skeleton: config, logging, errors (problem+json), router, middleware, health checks, `serve`/`worker`/`migrate` modes, River setup.
- Identity: users, sessions, login/logout, password reset, invitations, throttling, CSRF.
- Tenancy: restaurants, memberships, internal roles, permission checks, `TenantScope`, RLS helpers.
- Audit writer.
- Admin dashboard shell (login, restaurant list/create, invite owner) and restaurant dashboard shell (login, accept invite, member management).
- Isolation test harness (generic "A cannot touch B" test per endpoint).
- Terraform for staging: VPC, RDS, ECS, ALB, S3, CloudFront (app/admin), SES, Secrets.
**Exit:** staging environment where admin creates a restaurant, invites an owner, owner logs in and invites staff; isolation and permission tests green.
**Decisions needed:** D-01 (can use placeholder domain), D-06, D-07, D-08, D-09, D-24, D-26.

### Stage 2 — Vertical slice: menu → publish → public menu (L)
- Catalog: categories, items, live fields, price model (per D-14), sort order, availability/visibility rules, featured sections.
- Revisions with owner self-approval path (D-11) and basic owner approval (in-app).
- Platform vocabularies (dietary, allergens, tags) with English labels.
- Publishing: snapshot builder + schema + allow-list tests, debounced republish job, publication history.
- Public menu app: host resolution, **one** template, landing, categories, item detail, unavailable/hidden handling, English only, performance budget in CI (Lighthouse CI against a fixture restaurant).
- Wildcard CloudFront + DNS on staging; caching headers.
- QR: code generation, `/q/{code}` redirect (per D-03), PNG/SVG download.
- Draft preview using `menu-render`.
**Exit:** a manually entered restaurant is published at `{slug}.{menu-domain}` on staging, reachable by QR; price change visible ≤ 60 s; no draft leakage (automated tests).
**Decisions needed:** D-02, D-03, D-10, D-11, D-13, D-14, D-15, D-16, D-32.

### Stage 3 — Content operations and photography (L)
- Media upload pipeline: presign, quarantine, validation job, HEIC support, derivatives.
- Photography jobs, photo tasks, versions, integrity checklist, assignment.
- Review requests (batched), per-target decisions, changes-requested loop, recorded-on-behalf approvals with evidence (D-12).
- Email notifications for review requests and decisions (D-35).
- Branding: logo/cover upload, colours with contrast enforcement, font catalog (Latin + Indic fallbacks).
- Admin work queues and failed-job list.
**Exit:** both photo intake paths run end to end on staging with approval and publication; owner can approve a batch from a phone.
**Decisions needed:** D-12, D-21, D-22, D-30, D-35, D-37 (fonts).

### Stage 4 — AI import and translations (M–L)
- AI provider integration (D-25) behind `Extractor`/`Translator` interfaces, `ai_runs` logging, cost caps.
- Menu import: upload, extraction job, review UI with source side-by-side, flags, apply (idempotent).
- Translations: draft generation per locale, internal review queue per language, owner approval per language, staleness on revision change, fallback (D-18).
- Platform vocabulary translations reviewed in kn/hi/ta.
- Public menu: language selector, per-script font loading, cross-script search.
**Exit:** a real pilot menu PDF is extracted, reviewed and applied; four languages published with correct fallback.
**Decisions needed:** D-17, D-18, D-25.

### Stage 5 — Presentation completeness, analytics and commercial records (M–L)
- Remaining templates (to 3–5 total) and template configuration UI (D-37).
- Search, filters (D-19), featured sections polish, grid/list.
- Analytics: event ingestion, bot filtering, rollups (IST), dashboard reports with definitions (D-23), retention purge.
- Subscriptions: plans as data, trial start/expiry (D-05), reminders, public behaviour on expiry (D-04).
- Service orders, photography packages, manual payment records.
- Printable QR poster PDF.
**Exit:** a restaurant's full lifecycle (onboard → trial → active/expired) works on staging; analytics numbers reconcile with a scripted traffic test.
**Decisions needed:** D-04, D-05, D-19, D-20, D-23, D-34, D-38.

### Stage 6 — Pilot readiness (M)
- Production infrastructure (Terraform), WAF, alarms, error tracking, uptime checks.
- End-to-end tests (Playwright) for core journeys on mobile viewports.
- Security pass: upload fuzzing, authz review, dependency scan, headers/CSP check.
- Performance verification on real mid-range Android over throttled network.
- Backup restore drill (documented), runbooks, support process.
- Legal pages in place (privacy notice, terms, allergen disclaimer) after legal review.
- Onboard pilot restaurants (D-29 may allow earlier starts).
**Exit:** pilot readiness checklist (§4) complete.

## 3. Dependency view

```mermaid
flowchart LR
  S0[Stage 0<br/>Design closure] --> S1[Stage 1<br/>Foundation]
  S1 --> S2[Stage 2<br/>Vertical slice]
  S2 --> S3[Stage 3<br/>Content ops & photos]
  S2 --> S4[Stage 4<br/>AI import & translations]
  S3 --> S5[Stage 5<br/>Templates, analytics, billing]
  S4 --> S5
  S5 --> S6[Stage 6<br/>Pilot readiness]
  S3 -. optional early pilot (D-29) .-> P[(First pilot<br/>restaurants)]
```

Stages 3 and 4 can run in parallel if there are two developers.

## 4. Pilot readiness checklist

- [ ] All Phase 1 functional requirements implemented or explicitly deferred by the founder
- [ ] Tenant isolation suite: 100% of tenant endpoints covered, green
- [ ] Permission matrix tests green
- [ ] No-draft-leak tests green (snapshot allow-list, hidden/archived/unapproved)
- [ ] Upload security tests green (oversize, wrong type, polyglot, decompression bomb, HEIC)
- [ ] Public menu meets performance budget on reference device/network
- [ ] Accessibility check (WCAG 2.1 AA) on each template
- [ ] Backup restore drill completed and documented
- [ ] Runbooks written and reviewed
- [ ] Monitoring, alerting, error tracking live
- [ ] Privacy notice, terms, allergen disclaimer reviewed by counsel
- [ ] Pilot success thresholds defined by founder
- [ ] Support process and contact defined

## 5. Testing strategy

| Level | Tooling | Focus |
|---|---|---|
| Unit (Go) | `go test` | state machines, snapshot builder, slug rules, price formatting, permission sets |
| Integration (Go) | `testcontainers-go` Postgres, MinIO | stores with RLS, transactions, jobs, isolation suite |
| Contract | OpenAPI lint + generated types compile | API drift |
| Frontend unit | Vitest + Testing Library | components, templates with long Kannada/Tamil fixtures |
| E2E | Playwright (mobile viewports) | onboarding → approval → publish → public menu → QR |
| Performance | Lighthouse CI | public menu budget |
| Security | upload fuzz corpus, authz matrix tests, dependency scanning | |

## 6. What I need from you to start Stage 1

The decisions marked **blocks Stage 1** in [`07-decision-register.md`](07-decision-register.md), plus approval of:
1. The live-fields vs governed-content model (PRD §4).
2. Publication snapshots as the only public data source (C10).
3. The vertical-slice stage order in this document.
4. The infrastructure direction (ECS Fargate, RDS, Terraform, GitHub Actions).
