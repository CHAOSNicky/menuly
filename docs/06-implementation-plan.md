# 06 — Implementation Roadmap (Thin Release First)

**Last updated:** 2026-12-10, after the founder's second consolidated response and corrections (statuses per `07-decision-register.md`).
**Status:** Planning document. **No implementation, infrastructure provisioning, T1 or T2 work is authorized** until the founder gives a separate go-ahead. No calendar dates are committed.

**Build order (D-29, confirmed):** the thin end-to-end release comes first: internal team creates the restaurant → team enters the menu → owner reviews and approves → Menuly team publishes → customer scans the QR and views the menu. Photography (D-66) and the four Phase 1 languages (D-53) are included. After the pilot validates the workflow, the remaining Phase 1 features follow. Nothing is removed from Phase 1.

---

## 1. Thin-release steps in dependency order

Each step lists what it depends on, the open decisions that must be closed before it starts, and its exit check. Every step ships with migrations, OpenAPI updates, tests (including isolation and permission tests for new endpoints), domain events (doc 09) and documentation.

| Step | Name | Depends on | Decisions needed before starting | Exit check |
|---|---|---|---|---|
| T0 | **Documentation approval** | — | P1 only: founder approval of docs 01–12 (scope in doc 12 §1.1). Stage-specific decisions are listed on the step that needs them | Approved docs; ADRs written as their decisions close (ADR-010 after D-24) |
| T1 | **Accounts and foundations outside code** | T0 | None (actions P7, P8; Workspace account waits for D-48 and is needed only in T13) | AWS account with root MFA and IAM Identity Center; `menuly.co.in` registered and delegated to Route 53; GitHub repo settings and branch protection; company Google Workspace account; legal review started (D-71) |
| T2 | **Repository and CI skeleton** | T0 | — | Monorepo (pnpm workspaces + Go module), lint/format, docker compose (Postgres, MinIO, Mailpit), CI running Go and TS tests, OpenAPI lint, RLS-coverage check, event-registry check |
| T3 | **Infrastructure baseline (staging)** | T1, T2 | D-24 gates per the approved sequence (**D-24a open**: R2 says cost verification and technical validation are mandatory before infrastructure work; the R3-selected sequence puts V1 and a doc 10 §6 desk review before T3); D-80 (environment separation), D-45a (staging main/QR host); D-27 values not needed for staging (proposed values may be used as test settings) | OpenTofu for the D-24 direction: VPC (public app subnet with Elastic IP, private DB subnets), EC2 `t4g.small`, RDS PostgreSQL Single-AZ with PITR, private S3 buckets (private, published images, web, logs), CloudFront distributions (apex, app, admin, wildcard), certificates incl. `*.staging.menuly.co.in`, SES, secrets; ECR with image scanning; GitHub OIDC roles per environment; SSM Run Command deploy to staging; Budgets and cost tags (D-74–D-79) |
| T4 | **Platform core and observability foundations** | T2, T3 | None (CloudWatch logging regardless; Sentry integration waits for D-26, needed in T13) | Config, structured logging with EMF metrics, error handling, River jobs, `audit_logs` event registry with schema validation, DB roles + RLS helpers, `restaurants.kind`, `release.deployed` event |
| T5 | **Identity, 2FA and capability authorization** | T4 | D-41 and D-50 confirmed; D-41a (internal role seeding) and D-41b (Staff "permitted menu details") open | Login/logout, sessions with host-only `__Host-` cookies per app, CSRF (token + Origin + header), strict CORS allowlist, Host validation per route group, duplicate-cookie rejection, password reset, invitations, mandatory internal TOTP with recovery codes, Platform Owner recovery procedure (≥ 2 Platform Owners, offline codes, audited), role/capability tables seeded per D-41 (Staff without price capability), internal access policy `all_restaurants`; isolation + permission suites green |
| T6 | **Tenancy and admin shell** | T5 | D-02 confirmed; D-02a (length/hyphen rules) open | Admin creates restaurant (with `kind`) and slug (Menuly Admin only), slug change with permanent redirect and no reuse, reserved-word check; invites owner; owner accepts and invites manager/staff; admin and restaurant dashboard shells |
| T7 | **Catalog and fast-update fields** | T6 | D-43 and D-44 confirmed; D-43a (valid price, labels), D-44a (field classification), D-15, D-16 (allergen list, dietary taxonomy) open | Categories, items, price entries collection (max 6, standard and custom labels), price on request, tax display, availability, visibility, allergen three-state with central list; quick availability screen |
| T8 | **Governed content and approvals** | T7 | D-35 (notifications), D-44a | Item revisions with content hashes, owner "Save Changes & Approve" / "Save as Draft", manager/staff submit, review requests, per-target decisions, external approval recording with evidence (recorder ≠ approver), email notifications |
| T8a | **Translations (Kannada, Hindi, Tamil)** | T8 | D-17, D-18, D-51, D-53 confirmed; D-25 open (team drafts until decided) | Owner language selection at onboarding (audited); translation drafting and Menuly review; per-language approval routing (owner-selected vs Menuly); outdated marking on English changes; English fallback; text translations for category names, restaurant description, custom price labels; platform vocabulary translations |
| T9 | **Media and photography** | T8 (approvals), T3 (buckets) | D-22 confirmed (agreement before shoot, separate payment and usage-rights status, publish gate, founder exceptions); D-22a (restaurant-supplied photos), D-21, D-30, D-40 open; V3 image benchmark | Upload pipeline (presign, quarantine, validation, HEIC), photography jobs (both intakes), photo tasks/versions, integrity checklist, previews in review requests, private renditions on approval, originals and masters retained, service record with separate payment and usage-rights status, agreement reference, founder-exception records |
| T10 | **Branding (governed) and one template** | T8, T9 | D-37 (which template, fonts), D-52 (photo placeholder) | Branding revisions (logo, cover, colours, font, template, description) with approval; `menu-render` package with one template supporting Latin, Kannada, Devanagari and Tamil scripts; contrast enforcement |
| T11 | **Publishing, fast updates and rollback** | T7–T10, T8a | D-42, D-46 confirmed; D-04a–b open (pause trigger, post-recovery state) | Baseline builder with diff + confirm (internal only, only Owner-approved content, approved translations frozen per locale, D-22 photo gate), public snapshot renderer with allow-list and schema, fast-update render from current baseline, rendition copy at publish, rollback, pause/resume with neutral paused page and read-only dashboard (D-04), `first_published_at` + trial dates (30 days), expiry and recovery-period flags and alerts, cache headers incl. 24 h `stale-if-error`, targeted audited emergency purge (D-46) and runbook |
| T12 | **Public menu and QR** | T11 | D-34, D-38, D-54, D-32 | Host resolution, not-found page, neutral paused page, old-slug 301 redirect, landing, categories, item detail with price entries, allergen states, tax note; manual language selector (EN/KN/HI/TA) with English fallback; `menuly.co.in/q/{code}` redirect (`no-store`, logged); PNG/SVG downloads; placeholder main website with privacy notice; draft preview in dashboards |
| T13 | **Pilot observability (must-haves)** | T4 onward; completes after T12 | D-26, D-48, D-49 (provisional 180 days in place) | Checklist in doc 09 §13 complete: alarms tested, canary, probe, reconciliation, CDN rollup, weekly report job, Sheets workbook, GitHub templates, CloudTrail, break-glass procedure |
| T14 | **Hardening and drills** | T12, T13 | D-27 targets for pass/fail of restore drills (drills measure actual RPO/RTO either way) | Security pass incl. G3 cookie/CORS/Host tests (including a staging subdomain), upload fuzzing, Dependabot and ECR scan findings triaged, performance budget on reference device, accessibility check, Playwright critical journeys, k6 load and stress tests, four restore drills with measured RPO/RTO, eight failure drills, D-24 gates V2–V6 on staging, runbooks |
| T15 | **Production and launch gates** | T14 + legal review | All D-24 gates V1–V7 passed with evidence; D-27 (production backup settings), D-47 (explicitly confirmed contact), legal sign-off (D-71), D-22 agreement reviewed by counsel before the first photo publication; D-04a–b before the first trial reaches day 30 | Production environment (manual deployment approval, SSM Run Command, separate migration job); all launch gates in doc 12 signed off |
| P | **Pilot** | T15 | — | Restaurants onboarded; weekly scorecards; final review when every restaurant has ≥ 4 weeks live from its own first publication (D-65) |

```mermaid
flowchart TD
  T0[T0 Docs + decisions] --> T1[T1 Accounts, domain, Workspace]
  T0 --> T2[T2 Repo + CI]
  T1 --> T3[T3 Staging infra]
  T2 --> T3
  T2 --> T4[T4 Platform core + events]
  T3 --> T4
  T4 --> T5[T5 Identity, 2FA, capabilities]
  T5 --> T6[T6 Tenancy + admin shell]
  T6 --> T7[T7 Catalog + fast-update fields]
  T7 --> T8[T8 Governed content + approvals]
  T8 --> T9[T9 Media + photography]
  T8 --> T8a[T8a Translations]
  T8a --> T11
  T8 --> T10[T10 Branding + one template]
  T9 --> T10
  T10 --> T11[T11 Publishing, fast updates, rollback]
  T9 --> T11
  T11 --> T12[T12 Public menu + QR]
  T4 -.-> T13[T13 Observability must-haves]
  T12 --> T13
  T12 --> T14[T14 Hardening + drills]
  T13 --> T14
  T14 --> T15[T15 Production + launch gates]
  T15 --> P[Pilot]
```

**Parallel work** (if two people): T9 media pipeline can start once T8's approval model is merged; T13 observability tasks run alongside T5–T12; legal review (T1) runs in parallel with all engineering.

## 2. Remaining Phase 1 work (after pilot validation; order to be revisited with pilot findings)

| Stage | Content | Key decisions |
|---|---|---|
| L1 | AI translation drafts (translations themselves ship in T8a) | D-25 |
| L2 | AI-assisted menu import (PDF/image extraction, review, apply) | D-25 |
| L3 | Remaining templates (to 3–5), template configuration, search, filters, featured sections | D-37, D-19, D-20 |
| L4 | Customer analytics beyond QR opens and visits (only after privacy decision and legal review) and the restaurant-facing analytics dashboard | D-23 (B) |
| L5 | Subscription lifecycle automation (paid periods, reminders, lapsed-subscription policy), setup/photography packages, payment records, gateway | D-04a–c, D-39 |
| L6 | Onboarding checklist UI, printable QR poster, notifications beyond email | D-35 |

## 3. Testing strategy

| Level | Tooling | Focus |
|---|---|---|
| Unit (Go) | `go test` | State machines, approval rules (recorder ≠ approver), snapshot allow-list, fast-update isolation from drafts, price entries, allergen states, capability checks |
| Integration (Go) | `testcontainers-go` Postgres, MinIO | RLS, transactions + events, jobs, rendition release at publish, isolation suite |
| Contract | OpenAPI lint, generated types | API drift |
| Frontend | Vitest + Testing Library | Forms ("Save Changes & Approve" vs "Save as Draft"), templates |
| End-to-end | Playwright critical journeys (D-77), mobile viewports | Create restaurant → enter menu → translations → photo review → owner approval → internal publish → QR → public menu (each language) → fast update → pause page |
| Load | k6 (D-77) | Public menu API and dashboards on staging |
| Smoke | Staging smoke tests after each deploy (D-77) | Health, login, public menu, QR redirect |
| Performance | Lighthouse CI | Public menu budget |
| Security | Upload fuzz corpus, authz matrix (incl. Staff cannot change prices), cookie/CSRF tests across subdomains, Dependabot, ECR image scanning (D-76) | |

## 4. Launch gates and prerequisites
Consolidated in [`12-prerequisites-and-launch-gates.md`](12-prerequisites-and-launch-gates.md).
