# 06 — Implementation Roadmap (Thin Release First)

**Last updated:** 2026-12-13. Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Status:** planning document. **T2 is completed** (commits `66edcfa`, `590490d`). **T3 is completed**: its code is in `infra/`, and the founder provisioned both stacks on 2026-12-14; of the validation gates only V1 is passed. **T4 is completed** in code (build and review phases; exit-check evidence in [`plans/T4-platform-core.md`](plans/T4-platform-core.md)); its release runs in production (doc 00 §0); the on-demand certificate for a restaurant host is checked in the T14 rehearsal. Every other step needs the founder's separate go-ahead. No calendar dates are committed.

**Build order (D-29, confirmed):** the thin end-to-end release comes first: internal team creates the restaurant → team enters the menu → Owner or Manager reviews and approves → Menuly team publishes → customer scans the QR and views the menu. Photography (D-66) and the four Phase 1 languages (D-53) are included. After the pilot validates the workflow, the remaining Phase 1 features follow. Nothing is removed from Phase 1.

---

## 1. Thin-release steps in dependency order

Each step lists what it depends on, the decisions and gates it relies on, and its exit check. Both dashboards ship English and Kannada UI strings from T5 onward (D-28): every new dashboard screen adds both string sets; the founder writes and reviews the Kannada strings. Every step ships with migrations, OpenAPI updates, tests (including isolation and permission tests for new endpoints), domain events (doc 09) and documentation.

| Step | Name | Depends on | Decisions and gates | Exit check |
|---|---|---|---|---|
| T0 | **Documentation approval** | — | P1 only: founder approval of the documentation (scope in doc 12 §1.1) | Approved docs (done, P1) |
| T1 | **Accounts and foundations outside code** | T0 | None (actions P7, P8; Workspace with 2 seats, D-48) | AWS account with root MFA and IAM Identity Center; `menuly.co.in` registered and delegated to Route 53; GitHub repo settings and branch protection; company Google Workspace account (2 seats; groups `alerts@`, `admin@`, `support@`). No legal review in the pilot (D-96) |
| T2 | **Repository and CI skeleton** | T0 | — | Monorepo (pnpm workspaces + Go module), lint/format, docker compose (Postgres, S3-compatible object storage, Mailpit; SeaweedFS for local development and integration tests, **D-88**; AWS uses real S3), `/health/live` and `/health/ready` (D-84), static error pages and their check (D-85), private-key scan (D-87), CI running Go and TS tests, OpenAPI lint, RLS-coverage check, event-registry check |
| T3 | **Infrastructure baseline (production environment, D-95)** | T1, T2 | **Completed**: provisioned 2026-12-14 (V1 passed); SES has production access (2026-12-15); the founder activates the cost-allocation tags. Code in `infra/` | OpenTofu `bootstrap` (state bucket) and `production` stacks for D-95: VPC with one public subnet and the S3 gateway endpoint, security group 80/443 only; EC2 `t4g.small` (IMDSv2, hop limit 1, encrypted 30 GB gp3, termination protection) with Elastic IP; user data that installs PostgreSQL, Caddy, the services, timers and swap; EC2 recovery and reboot alarms; one private S3 bucket with prefix lifecycles; daily EBS snapshots (Data Lifecycle Manager); SSM Parameter Store keys; the `Menuly-Deploy` SSM document; Route 53 records and CAA; SES with DKIM, SPF and DMARC; the Lambda uptime check with EventBridge Scheduler and its alarm (D-92 item 1); SNS alerts; AWS Budgets at 33 USD (D-95); CloudTrail management events and `GetObject` on `logs/` (D-89); GitHub OIDC roles for release upload and production deploy. On the instance: Caddyfile (Let's Encrypt, on-demand TLS), systemd units, deploy, backup, restore, log upload, health watch and reboot-window scripts. Workflows: *Release* and *Deploy*. Checked by `make infra-check` without AWS |
| T4 | **Platform core and observability foundations** | T2, T3 | **Completed** in code; evidence in [`plans/T4-platform-core.md`](plans/T4-platform-core.md). None (journald logging; no Sentry in the pilot, application logs only, D-26 decided) | Config, structured JSON logging to journald, error handling, River jobs, `audit_logs` event registry with schema validation, DB roles + RLS helpers (with `pg_ident.conf` mappings for peer authentication, D-95), `restaurants.kind`, `release.deployed` event; the internal endpoint `GET /internal/tls/allowed` for Caddy's on-demand TLS (D-95); **required change:** API graceful-shutdown deadline from the T2 skeleton's 20 s to 10 s, with a test (keeps deploy restarts short; validated in V6) |
| T5 | **Identity, 2FA and capability authorization** | T4 | D-41, D-41a, D-50, D-36, D-28 confirmed | Email/password login/logout, sessions with host-only `__Host-` cookies per app, CSRF (token + Origin + header), strict CORS allowlist, Host validation per route group, duplicate-cookie rejection, password reset, invitations, mandatory internal TOTP with recovery codes, optional TOTP for every restaurant user with the same code path (D-36), the Owner protected from removal or demotion by Managers (D-41), Platform Owner recovery procedure (≥ 2 Platform Owners, offline codes, audited), role/capability tables seeded per D-41 (Staff: availability and price capabilities) and D-41a (Platform Owner, Menuly Admin, Photographer, Support), internal access policy `all_restaurants`; `i18n` package with English and Kannada dashboard strings and a per-user UI language; isolation + permission suites green. **Required from the T4 security review:** Caddy's access log drops the query string and the client IP (a `format filter` in `infra/instance/Caddyfile`) before any link with a token exists, and no token is ever placed in a URL query; the worker and the migration step read an env file that holds only the variables they need, not the API's keys (`session-key`, `totp-key`) or every other SSM secret in `menuly.env`, and `menuly-deploy`, `menuly-env` and `infra/README.md` are updated; the plan phase puts to the founder how the API stops holding `app_platform` (the OS user `menuly` maps to `app_tenant`, `app_platform` and `app_public`), or records the limit as accepted by the founder |
| T6 | **Tenancy and admin shell** | T5 | D-02 confirmed (3–40 characters, clean hyphens), D-40 | Admin creates restaurant (with `kind`) and slug (Menuly Admin only), slug change with permanent redirect and no reuse, reserved-word check; invites owner; owner accepts; the Owner or a Manager invites Managers and Staff; restaurant assignee; admin and restaurant dashboard shells |
| T7 | **Catalog and fast-update fields** | T6 | D-14, D-15, D-16, D-43, D-44 confirmed; FSSAI allergen list as decided; counsel check deferred until scaling (D-96) | One menu per restaurant; categories, items, price entries collection (1–6, amount > ₹0, label rule, standard and custom labels), price on request, tax display, availability, visibility, dietary class (veg/non-veg/egg) with Jain-friendly and Vegan attributes, allergen three-state with the FSSAI list; quick availability and price screen for Staff |
| T8 | **Governed content and approvals** | T7 | D-11, D-12, D-20, D-35, D-40, D-44 confirmed | Item revisions with content hashes, Owner or Manager "Save Changes & Approve" / "Save as Draft", submit for approval, review requests with assignee, per-target decisions, external approval recording with evidence (recorder ≠ approver; rejected for dietary and allergen changes, D-12), email notifications; offers as governed revision content (offer price entries, optional validity dates) |
| T8a | **Translations (Kannada, Hindi, Tamil)** | T8 | D-17, D-18, D-51, D-53 confirmed; D-25 confirmed (bake-off first; team drafts until then) | Language selection by the Owner or a Manager at onboarding (audited); translation drafting and Menuly review; per-language approval routing (restaurant-selected vs Menuly); outdated marking on English changes; English fallback; text translations for category names, restaurant description, custom price labels; platform vocabulary translations |
| T9 | **Media and photography** | T8 (approvals), T3 (buckets) | D-22 confirmed (no written agreement and no usage-rights record for Menuly-shot photos in the pilot; payment gate; founder exceptions); rights confirmation with evidence for restaurant-supplied photos; D-21, D-30, D-40, D-41a, D-66, D-99 confirmed; V3 image benchmark | Upload pipeline (presign, quarantine, validation, HEIC), WebP + JPEG renditions, photography jobs (restaurant-supplied, on-site and AI-generated intakes) with assignee and Photographer access to assigned jobs only, photo tasks/versions with a source tag, integrity checklist per source, "AI image" badge and the list of items without an original photo in both dashboards, previews in the dashboard plus expiring signed preview links, private renditions on approval, originals and masters retained, service record with payment status and rights confirmation, founder-exception records |
| T10 | **Branding (governed) and two templates** | T8, T9 | D-37, D-52 confirmed; template designs supplied by the founder's team (input) | Branding revisions (logo, cover, colours, font, template, description) with approval; `menu-render` package with **two** templates, each pairing its Latin font with tested Kannada, Devanagari and Tamil fonts; neutral graphic photo placeholder; offers section; contrast enforcement |
| T11 | **Publishing, fast updates and rollback** | T7–T10, T8a | D-04, D-20, D-31, D-41, D-42, D-46, D-93, D-94 confirmed | Baseline builder with diff + confirm (internal only, only Owner- or Manager-approved content, approved translations frozen per locale, D-22 photo gate), public snapshot renderer with allow-list and schema, fast-update render from current baseline, rendition copy at publish, rollback, pause/resume with neutral paused page and read-only dashboard (D-04), `first_published_at` + trial dates (30 days), trial reminders, **automatic pause at day 30** (no extensions), closing of restaurant dashboard access after the recovery period, manual `churned` status, Menuly Admin reactivation (D-04, D-31), pilot restaurants on the standard trial (D-93, no pilot plan), item visibility as the restaurant emergency path (D-94), daily price digest to the Owner (D-41), 7-day paid-lapse grace then pause (D-04), offer-window re-render job (D-20), cache headers (`max-age=30` with `ETag`; D-46: no CDN purge, corrections by fast update or rollback), published renditions written to S3 and the instance disk, with removal of renditions no published baseline references |
| T12 | **Public menu and QR** | T11 | D-32, D-34, D-38, D-54 confirmed | SPA with pre-rendered fallback page; host resolution, not-found page, neutral paused page (`noindex`), old-slug 301 redirect (the API's `GET /internal/host-check` used by Caddy, D-02, D-95), landing, categories, offers section (original and offer price), item detail with price entries, dietary class and attributes, allergen states, tax note; manual language selector (EN/KN/HI/TA) with English fallback; per-restaurant indexing setting; footer "Powered by Menuly" mark; `menuly.co.in/q/{code}` redirect (`no-store`, logged); PNG/SVG downloads; placeholder main website with privacy notice; draft preview in dashboards. **Required from the T4 security review:** `GET /internal/host-check` is not wrapped in `LoopbackOnly` (`forward_auth` sends the visitor's Host) and is not served as a public path; a test covers both |
| T13 | **Pilot observability (must-haves)** | T4 onward; completes after T12 | D-26 (application logs only) and D-48 (Workspace set up; plan and price verified by the founder, evidence with P10); D-49 working values (180 days / ≥ 3 years; counsel review before scaling, D-96) | Checklist in doc 09 §13 complete: alarms tested, uptime check (D-92), on-instance check (`menuly-watch`), probe, reconciliation, traffic roll-up from the Caddy access logs, the class A event `migration.applied` recorded by `menuly migrate up` (doc 09 §4.10), weekly report job, Sheets workbook, GitHub templates, CloudTrail, break-glass procedure. |
| T14 | **Hardening and drills** | T12, T13 | D-27: drills pass at RPO ≤ 1 h and RTO ≤ 4 h | Security pass incl. G3 cookie/CORS/Host tests, upload fuzzing, Dependabot and `govulncheck` findings triaged, performance budget on reference device, accessibility check, Playwright critical journeys, k6 load and stress tests, restore drills with measured RPO/RTO, failure drills (doc 09 §8), runbooks. Gates V2–V6 run in the **pre-launch rehearsal** on the production environment with test data (D-95; doc 10 §6) |
| T15 | **Pilot launch gates** | T14 | All gates V1–V7 passed with evidence (D-95); test data removed from the rehearsal; at launch, after V3, the 1-year no-upfront EC2 Instance Savings Plan for the confirmed instance size (D-92 item 2, D-95; no RDS reservation); D-27 settings applied (hourly dumps, daily snapshots); D-47 out-of-hours contact (founder by phone; alarm emails to a dedicated address with high-priority push on the founder's phone) tested; pilot terms (D-93: ₹0 for 30 days from each restaurant's first publication) recorded; no legal sign-off for the pilot (D-96: the legal gates are done before scaling); Menuly's own privacy notice and allergen disclaimer published, without compliance claims | Production opened to pilot restaurants (deploys through *Deploy* with manual approval, SSM Run Command, D-75); all launch gates in doc 12 signed off |
| P | **Pilot** | T15 | — | Restaurants onboarded; weekly scorecards; final review when every restaurant has ≥ 4 weeks live from its own first publication (D-65) |

```mermaid
flowchart TD
  T0[T0 Docs + decisions] --> T1[T1 Accounts, domain, Workspace]
  T0 --> T2[T2 Repo + CI]
  T1 --> T3[T3 Production infra code]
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
  T14 --> T15[T15 Launch gates]
  T15 --> P[Pilot]
```

**Parallel work** (if two people): T9 media pipeline can start once T8's approval model is merged; T13 observability tasks run alongside T5–T12; there is no legal review during the pilot (D-96).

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
| Integration (Go) | PostgreSQL from the local stack or the CI service (`MENULY_TEST_DATABASE_URL`, one fresh database per test), SeaweedFS (D-88); S3 behaviour SeaweedFS may not match (presigned upload limits, conditional writes, versioning) is tested against real S3 in the pre-launch rehearsal (D-95) | RLS, transactions + events, jobs, rendition release at publish, isolation suite |
| Contract | OpenAPI lint, generated types, response validation in handler tests (`openapitest`) | API drift |
| Frontend | Vitest + Testing Library | Forms ("Save Changes & Approve" vs "Save as Draft"), templates, English/Kannada UI string completeness |
| End-to-end | Playwright critical journeys (D-77), mobile viewports | Create restaurant → enter menu → translations → photo review → Owner or Manager approval → internal publish → QR → public menu (each language) → Staff price/availability update → offer appears and expires → automatic pause page |
| Load | k6 (D-77) | Public menu API and dashboards on the production environment during the pre-launch rehearsal only (D-95) |
| Smoke | Smoke tests after each production deploy (D-77) | Health, login, public menu, QR redirect |
| Performance | Lighthouse CI | Public menu budget with a 150-item and a 300-item test menu (doc 08 QR-4; D-65) |
| Security | Upload fuzz corpus, authz matrix (incl. Staff can update prices and availability but cannot edit governed content, publish or approve; Photographer and Support scopes), cookie/CSRF tests across subdomains, Dependabot, `govulncheck` (D-76) | |

## 4. Launch gates and prerequisites
Consolidated in [`12-prerequisites-and-launch-gates.md`](12-prerequisites-and-launch-gates.md).
