# 06 — Implementation Roadmap (Thin Release First)

**Last updated:** 2026-12-11, after the founder's answers to the R24 questions (R25; statuses per `07-decision-register.md`). What remains: validation gates V2–V7 (V1 passed in R20), legal gates and verifications (doc 07 §2), and two inputs: the legal entity name (D-33) and the pilot terms (D-93).
**Status:** Planning document. **T2 was authorized (2026-12-10) and is completed** (commits `66edcfa`, `590490d`). **T3 was authorized on 2026-12-11 (R23)**; it depends on T1 (P7 AWS account, P8 domain, founder actions not yet done), so until T1 is done T3 work is limited to infrastructure code written and checked without AWS. T3 work was paused for the documentation review (R24) and **resumed by the founder (R26)**; its code is in `infra/` (stacks, operations Lambda, image, deploy, rollback, planned-replacement and staging create/destroy workflows, runbook `infra/README.md`). It is checked without AWS only: **nothing is applied or provisioned, and no validation gate is passed by it**. **No other implementation is authorized** (T1 is the founder's own actions; T4 onward and production need a separate go-ahead). No calendar dates are committed.

**Build order (D-29, confirmed):** the thin end-to-end release comes first: internal team creates the restaurant → team enters the menu → owner reviews and approves → Menuly team publishes → customer scans the QR and views the menu. Photography (D-66) and the four Phase 1 languages (D-53) are included. After the pilot validates the workflow, the remaining Phase 1 features follow. Nothing is removed from Phase 1.

---

## 1. Thin-release steps in dependency order

Each step lists what it depends on, the decisions and gates it relies on, and its exit check. Both dashboards ship English and Kannada UI strings from T5 onward (D-28): every new dashboard screen adds both string sets. Every step ships with migrations, OpenAPI updates, tests (including isolation and permission tests for new endpoints), domain events (doc 09) and documentation.

| Step | Name | Depends on | Decisions and gates | Exit check |
|---|---|---|---|---|
| T0 | **Documentation approval** | — | P1 only: founder approval of docs 01–12 (scope in doc 12 §1.1) | Approved docs (done, P1); ADRs written (done, R25: [`adr/`](adr/README.md); ADR-010 after V1, which passed in R20) |
| T1 | **Accounts and foundations outside code** | T0 | None (actions P7, P8; Workspace: cheapest verified plan with 2–3 seats, D-48; price verified before purchase) | AWS account with root MFA and IAM Identity Center; `menuly.co.in` registered and delegated to Route 53; GitHub repo settings and branch protection; company Google Workspace account; legal review started (D-71) |
| T2 | **Repository and CI skeleton** | T0 | — | Monorepo (pnpm workspaces + Go module), lint/format, docker compose (Postgres, S3-compatible object storage, Mailpit; SeaweedFS for local development and integration tests, **D-88**; AWS uses real S3), `/health/live` and `/health/ready` (D-84), static error pages and their check (D-85), private-key scan (D-87), CI running Go and TS tests, OpenAPI lint, RLS-coverage check, event-registry check |
| T3 | **Infrastructure baseline (staging)** | T1, T2 | **Gate before start (D-24a):** the founder's review and **explicit acceptance** of the V1 Pricing Calculator evidence and of the doc 10 §6 desk review, then a separate T3 authorization. **Authorized (R23, 2026-12-11):** the desk review was accepted on 2026-12-11 (R17) and the V1 figures on 2026-12-11 (R20, `prep/v1-calculator-results.md`), and the founder then authorized T3. **Provisioning waits for T1** (P7, P8) and the protected GitHub environments (P9). Paused for the documentation review (R24), resumed (R26); the OpenTofu code is in `infra/`. Confirmed: D-24b (staging created on demand and destroyed when idle per D-92, `db.t4g.micro` per D-91, SSM Parameter Store, Let's Encrypt DNS-01 origin certificate), D-24c (origin certificate in Secrets Manager), D-75a (ECS deploys, cost condition), D-83 (targets and conditions), D-80 (one account, separated), D-45 (staging hostnames incl. `staging.menuly.co.in`), D-27 values | OpenTofu for D-24: VPC (public app subnet with Elastic IP, private DB subnets), EC2 `t4g.small`, RDS PostgreSQL `db.t4g.micro` (D-91) Single-AZ with 14-day PITR, private S3 buckets (private, published images, web, logs), CloudFront distributions (apex, app, admin, wildcard), certificates incl. `*.staging.menuly.co.in` and `staging.menuly.co.in`, origin certificate via Let's Encrypt DNS-01 stored in Secrets Manager by a renewal function (D-24c), SES, SSM Parameter Store secrets, staging create/destroy workflow (D-92: OpenTofu creates the staging compute, root volume, RDS from the latest snapshot, alarms and Elastic IP, updates `origin.staging.`, and destroys them after a final snapshot when idle; D-91 Elastic IP rule included); Lambda uptime check with EventBridge Scheduler (D-92, production in T15); account-level budget at the ₹6,000/month target (D-92); separate OpenTofu state and OIDC roles per environment in one account; ECR with image scanning; GitHub OIDC roles per environment; ECS service-update deploy to staging (D-75a); Budgets and cost tags (D-74–D-79). **R6 additions:** ECS on EC2 with separate API and worker task roles, IMDS hop limit 1 (D-81); readiness-gated replacement (D-84); error pages in S3 with CloudFront custom error responses (D-85); fallback bucket and CloudFront origin groups with the viewer-host header function, no `Host` forwarding (D-86; design §5.4). ECS without extra cost: EC2 launch type, bridge networking, Container Insights off (D-75a). **R9:** `replace-instance` workflow for planned replacements with temporary capacity and the 30 s cutover gate (D-82); CloudTrail `GetObject` data events on the CDN and origin log prefixes and `cloudwatch/` only (D-89, R21) |
| T4 | **Platform core and observability foundations** | T2, T3 | None (CloudWatch logging regardless; Sentry free tier only if its terms and data location are verified, else CloudWatch only, D-26) | Config, structured logging with EMF metrics, error handling, River jobs, `audit_logs` event registry with schema validation, DB roles + RLS helpers, `restaurants.kind`, `release.deployed` event; **required change:** API graceful-shutdown deadline from the T2 skeleton's 20 s to 10 s, with a test (origin-resilience design §3.2; validated in V6) |
| T5 | **Identity, 2FA and capability authorization** | T4 | D-41 (amended R5), D-41a, D-50, D-36 (amended R25), D-28 confirmed | Email/password login/logout, sessions with host-only `__Host-` cookies per app, CSRF (token + Origin + header), strict CORS allowlist, Host validation per route group, duplicate-cookie rejection, password reset, invitations, mandatory internal TOTP with recovery codes, optional Owner TOTP with the same code path (D-36, R25), Platform Owner recovery procedure (≥ 2 Platform Owners, offline codes, audited), role/capability tables seeded per D-41 (Staff: availability and price capabilities) and D-41a (Platform Owner, Menuly Admin, Photographer, Support), internal access policy `all_restaurants`; `i18n` package with English and Kannada dashboard strings and a per-user UI language; isolation + permission suites green |
| T6 | **Tenancy and admin shell** | T5 | D-02 confirmed (3–40 characters, clean hyphens), D-40 | Admin creates restaurant (with `kind`) and slug (Menuly Admin only), slug change with permanent redirect and no reuse, reserved-word check; invites owner; owner accepts and invites manager/staff; restaurant assignee; admin and restaurant dashboard shells |
| T7 | **Catalog and fast-update fields** | T6 | D-14, D-15, D-16, D-43, D-44 confirmed; FSSAI allergen list subject to the counsel check (legal gate, doc 07 §2.2) | One menu per restaurant; categories, items, price entries collection (1–6, amount > ₹0, label rule, standard and custom labels), price on request, tax display, availability, visibility, dietary class (veg/non-veg/egg) with Jain-friendly and Vegan attributes, allergen three-state with the FSSAI list; quick availability and price screen for Staff |
| T8 | **Governed content and approvals** | T7 | D-11, D-12 (amended R25), D-20, D-35, D-40, D-44 confirmed | Item revisions with content hashes, owner "Save Changes & Approve" / "Save as Draft", manager submit, review requests with assignee, per-target decisions, external approval recording with evidence (recorder ≠ approver; rejected for dietary and allergen changes, D-12 R25), email notifications; offers as governed revision content (offer price entries, optional validity dates) |
| T8a | **Translations (Kannada, Hindi, Tamil)** | T8 | D-17, D-18, D-51, D-53 confirmed; D-25 confirmed (bake-off first; team drafts until then) | Owner language selection at onboarding (audited); translation drafting and Menuly review; per-language approval routing (owner-selected vs Menuly); outdated marking on English changes; English fallback; text translations for category names, restaurant description, custom price labels; platform vocabulary translations |
| T9 | **Media and photography** | T8 (approvals), T3 (buckets) | D-22 confirmed (agreement before shoot, separate payment and usage-rights status, publish gate, founder exceptions); rights confirmation with evidence for restaurant-supplied photos; D-21, D-30, D-40, D-41a confirmed; V3 image benchmark; counsel review of the agreement before the first photo publication | Upload pipeline (presign, quarantine, validation, HEIC), WebP + JPEG renditions, photography jobs (both intakes) with assignee and Photographer access to assigned jobs only, photo tasks/versions, integrity checklist, previews in the dashboard plus expiring signed preview links, private renditions on approval, originals and masters retained, service record with separate payment and usage-rights status, agreement reference, founder-exception records |
| T10 | **Branding (governed) and two templates** | T8, T9 | D-37, D-52 confirmed; template designs supplied by the founder's team (input) | Branding revisions (logo, cover, colours, font, template, description) with approval; `menu-render` package with **two** templates, each pairing its Latin font with tested Kannada, Devanagari and Tamil fonts; neutral graphic photo placeholder; offers section; contrast enforcement |
| T11 | **Publishing, fast updates and rollback** | T7–T10, T8a | D-04 (D-04b amended R25), D-20, D-31 (R25), D-41 (R25), D-42, D-46, D-93, D-94 confirmed | Baseline builder with diff + confirm (internal only, only Owner-approved content, approved translations frozen per locale, D-22 photo gate), public snapshot renderer with allow-list and schema, fast-update render from current baseline, rendition copy at publish, rollback, pause/resume with neutral paused page and read-only dashboard (D-04), `first_published_at` + trial dates (30 days), trial reminders, **automatic pause at day 30** (no extensions), closing of restaurant dashboard access after the recovery period, manual `churned` status, Menuly Admin reactivation (D-04b, D-31), pilot plan and pilot subscriptions (D-93), item visibility as the restaurant emergency path (D-94), daily price digest to the Owner (D-41), 7-day paid-lapse grace then pause (D-04), offer-window re-render job (D-20), cache headers incl. 24 h `stale-if-error`, targeted audited emergency purge (D-46) and runbook, S3 fallback copy of each rendered snapshot with reconciliation (D-86) |
| T12 | **Public menu and QR** | T11 | D-32, D-34, D-38, D-54 confirmed | SPA with pre-rendered fallback page; host resolution, not-found page, neutral paused page (`noindex`), old-slug 301 redirect, landing, categories, offers section (original and offer price), item detail with price entries, dietary class and attributes, allergen states, tax note; manual language selector (EN/KN/HI/TA) with English fallback; per-restaurant indexing setting; footer "Powered by Menuly" mark; `menuly.co.in/q/{code}` redirect (`no-store`, logged); PNG/SVG downloads; placeholder main website with privacy notice; draft preview in dashboards |
| T13 | **Pilot observability (must-haves)** | T4 onward; completes after T12 | D-26, D-48 confirmed (each subject to verification); D-49 working values (180 days / ≥ 3 years; final values after counsel) | Checklist in doc 09 §13 complete: alarms tested, uptime check (D-92), probe, reconciliation, CDN rollup, weekly report job, Sheets workbook, GitHub templates, CloudTrail, break-glass procedure |
| T14 | **Hardening and drills** | T12, T13 | D-27 confirmed: drills pass at RPO ≤ 15 min and RTO ≤ 4 h | Security pass incl. G3 cookie/CORS/Host tests (including a staging subdomain), upload fuzzing, Dependabot and ECR scan findings triaged, performance budget on reference device, accessibility check, Playwright critical journeys, k6 load and stress tests, four restore drills with measured RPO/RTO, eight failure drills, D-24 gates V2–V6 on staging, runbooks |
| T15 | **Production and launch gates** | T14 + legal review | All D-24 gates V1–V7 passed with evidence (D-24a); at launch, after V3, the 1-year no-upfront EC2 Instance Savings Plan and RDS reservation for the confirmed production sizes (D-92) and the production Lambda uptime check (D-92); D-27 settings applied; D-47 out-of-hours contact (founder by phone; alarm emails to a dedicated address with high-priority push on the founder's phone, R25) tested; pilot terms set and recorded (D-93); legal sign-off (D-71) and the other legal gates in doc 07 §2.2; D-22 agreement reviewed by counsel before the first photo publication; legal entity name (D-33) before contracts and the privacy notice | Production environment (manual deployment approval, deploys by ECS service update to a digest-pinned task definition, SSM Run Command only for operations and checks, separate migration job; D-75a); all launch gates in doc 12 signed off |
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
  T8 --> T10[T10 Branding + two templates]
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
| L1 | AI translation drafts (translations themselves ship in T8a), after the provider bake-off | D-25 |
| L2 | AI-assisted menu import (PDF/image extraction, review, apply) | D-25 |
| L3 | Remaining templates (3–5 in total), template configuration, search, filters with the platform taste-tag vocabulary, other featured sections | D-37, D-19 |
| L4 | Customer analytics beyond QR opens and visits (device-local first-visit flags for uniques; only after legal review) and the restaurant-facing analytics dashboard | D-23 |
| L5 | Payment gateway and recurring billing after pricing and terms are set; setup/photography packages; payment records beyond the manual pilot records | D-39 |
| L6 | Onboarding checklist UI, printable QR poster, notifications beyond email | D-35 |

## 3. Testing strategy

| Level | Tooling | Focus |
|---|---|---|
| Unit (Go) | `go test` | State machines (incl. automatic pause at day 30, paid-lapse grace, post-recovery state), approval rules (recorder ≠ approver), snapshot allow-list, fast-update isolation from drafts, price entries, offer windows, allergen states, capability checks |
| Integration (Go) | `testcontainers-go` Postgres, SeaweedFS (D-88); S3 behaviour SeaweedFS may not match (presigned upload limits, conditional writes, versioning) is tested on staging against real S3 | RLS, transactions + events, jobs, rendition release at publish, isolation suite |
| Contract | OpenAPI lint, generated types | API drift |
| Frontend | Vitest + Testing Library | Forms ("Save Changes & Approve" vs "Save as Draft"), templates, English/Kannada UI string completeness |
| End-to-end | Playwright critical journeys (D-77), mobile viewports | Create restaurant → enter menu → translations → photo review → owner approval → internal publish → QR → public menu (each language) → Staff price/availability update → offer appears and expires → automatic pause page |
| Load | k6 (D-77) | Public menu API and dashboards on staging |
| Smoke | Staging smoke tests after each deploy (D-77) | Health, login, public menu, QR redirect |
| Performance | Lighthouse CI | Public menu budget with a 150-item and a 300-item test menu (doc 08 QR-4; D-65, R25) |
| Security | Upload fuzz corpus, authz matrix (incl. Staff can update prices and availability but cannot edit governed content, publish or approve; Photographer and Support scopes), cookie/CSRF tests across subdomains, Dependabot, ECR image scanning (D-76) | |

## 4. Launch gates and prerequisites
Consolidated in [`12-prerequisites-and-launch-gates.md`](12-prerequisites-and-launch-gates.md).
