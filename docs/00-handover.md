# Menuly — Project Overview and Handover (Current State)

**Last updated:** 2026-12-11, after the founder's answers to the R24 review questions (R25). Every founder decision is confirmed; two inputs remain: the legal entity name (D-33) and the pilot terms (D-93). Gate V1 has passed (R20); the other validation gates and the legal and verification gates remain (§22).
**Purpose:** the current project overview and handover for anyone (person or Claude session) joining the project. It replaces the original founder handover as the starting point.
**Authority:** [`07-decision-register.md`](07-decision-register.md) is the authoritative source for decision status. If this overview and the register ever differ, the register wins and this document must be corrected.
**History:** the original founder handover ("Menu Content Studio — Product & Engineering Handover") is preserved verbatim in [`archive/00-handover-original.md`](archive/00-handover-original.md). What changed since then is listed in the changelog at the end and in the register §3. [`01-discovery-review.md`](01-discovery-review.md) is kept as a historical review.
**Implementation status:** T2 (repository and CI skeleton) was authorized by the founder on 2026-12-10, together with preparation work, and is **completed** (commit `66edcfa`; the health endpoints, static error pages and private-key scan were added under the same authorization in `590490d`). The three origin-resilience designs are approved as design only (D-90). **T3 (infrastructure baseline, staging) was authorized by the founder on 2026-12-11 (R23)**, after its pre-conditions (D-24a) were met: the doc 10 §6 desk review (R17) and the V1 Pricing Calculator figures (R20; ₹6,000/month target R22, D-92, Expected about 50 USD, [`prep/v1-calculator-results.md`](prep/v1-calculator-results.md)). **T3 cannot provision anything yet:** it depends on T1, and the AWS account (P7) and the `menuly.co.in` domain in Route 53 (P8) are founder actions not yet started; the workflows also need the protected GitHub environments of P9. T3 work was paused by the founder for the documentation review (R24) and **resumed by the founder on 2026-12-11 (R26)**. The infrastructure code is in [`../infra/`](../infra/), written and checked without AWS; nothing is applied or provisioned. **Not authorized:** T1 is the founder's own actions; production (T15), application feature development (T4 onward) and every later step each need a separate go-ahead.

**Status labels used here** (matching the register):
- **Confirmed** — explicitly confirmed by the founder (in the original handover or later).
- **Partly confirmed** — the confirmed part is stated; the rest is open.
- **Open** — not decided. Any option shown is a recommendation or the founder's not-yet-approved selection.
- **Recommendation** — a proposal by the planning team; never a decision.

---

## 1. How to work on this project

1. Treat the decision register as authoritative. Preserve every **Confirmed** decision; do not change one silently.
2. Keep confirmed requirements, recommendations, assumptions and open items clearly separate. A recommendation is not a decision; a selected architecture direction does not complete its validation gates.
3. Do not invent pricing, legal terms, integrations, customer numbers or business commitments.
4. Before resolving an open item, explain the options and ask the founder.
5. Keep Phase 1 focused; do not build Phase 2 capabilities because they are convenient.
6. Modular monolith; no premature microservices.
7. Design tenant isolation, authorization, auditability and image ownership carefully from the start.
8. Food images show the actual dish; never generate substitute food images or misrepresenting edits.
9. Ingredient, dietary and allergen information must be verified and approved by the restaurant. AI output is a draft.
10. Tests, migrations, API contracts, documentation and runbooks are part of each implementation step.
11. Do not start implementation without the founder's explicit go-ahead.

## 2. Product overview

| Item | Current state | Status |
|---|---|---|
| Product name | **Menuly** is the customer-facing product and brand name (domain `menuly.co.in`); the original working name was "Menu Content Studio". The legal entity name is an input still to be supplied before legal documents and agreements | Partly confirmed (D-33: brand confirmed; entity name open) |
| One-line description | Branded, mobile-friendly, multilingual, browse-only digital menus for restaurants, delivered as SaaS plus a managed photography and content service | Confirmed (handover) |
| Vision | Every restaurant in Bengaluru, of any type, can offer a trustworthy digital menu with real food photos, verified dietary and allergen information and menus in English, Kannada, Hindi and Tamil, without needing design or technical skills | Confirmed (handover; languages D-53) |
| Value proposition | Software plus a managed content service: the Menuly team onboards, photographs, prepares content and translations, and publishes; owners approve content and keep prices and availability current | Confirmed (handover; D-10, D-13) |

## 3. Decision summary

| Topic | Current state | Status | ID |
|---|---|---|---|
| Initial market | Bengaluru, India | Confirmed | handover |
| Target customers | All restaurant types | Confirmed | handover |
| Product model | SaaS + optional managed photography/content service | Confirmed | handover |
| Restaurant identity | Each restaurant has an individually branded menu | Confirmed | handover |
| Templates | 3–5 in Phase 1, designs supplied by the founder's team; two built before the pilot; each template's Latin font paired with Kannada, Devanagari and Tamil fonts | Confirmed | handover; D-37 |
| Domains | `menuly.co.in` main site; `app.` dashboard; `admin.` internal; `{slug}.menuly.co.in` public menus; HTTPS everywhere; host-only cookies; separate auth boundaries | Confirmed | D-01 |
| Slugs | Menuly Admin creates and changes; unique; reserved words; lowercase letters, numbers, hyphens; 3–40 characters; no leading, trailing or consecutive hyphens; old URL permanently redirects; old slugs never reused | Confirmed | D-02 |
| Custom domains | Not part of the initial launch | Confirmed | handover |
| Customer app | No native app | Confirmed | handover |
| Ordering | Browse-only; no cart, checkout, payment or POS | Confirmed | handover |
| Languages | English, Kannada, Hindi, Tamil in Phase 1, included in the thin release; English canonical; owner approves the languages they select, Menuly the rest; English fallback, no automatic transliteration | Confirmed | D-53, D-17, D-18, D-51, D-64 |
| Pilot | 5–10 restaurants in Bengaluru; thin end-to-end release first | Confirmed | handover; D-29 |
| Pricing | To be decided after pilot validation; never hard-coded | Confirmed | handover |
| Trial | 30 days from the first successful menu publication; never restarted | Confirmed | D-05 |
| Trial expiry | Menu paused **automatically at day 30, always, no extensions**; same QR shows a neutral paused page; dashboard read-only; data and photos kept; 30-day recovery period; reactivation without rebuilding; after the recovery period the menu stays paused and restaurant users lose dashboard access (Menuly Admin can reactivate); deletion per separate policy | Confirmed (D-04b amended R25) | D-04 |
| Pilot terms | Founder sets pilot terms (a pilot price, or ₹0 for a fixed pilot period) before the first pilot publication; recorded per restaurant as a subscription, so agreed pilot restaurants do not pause at day 30 | Confirmed; terms themselves an open input | D-93 |
| `churned` status | Set only manually by a Menuly Admin, with a reason; behaves like paused after recovery; Admin can reactivate | Confirmed (R25) | D-31 |
| Paid subscription lapse | 7-day grace with the menu live and notices to the owner, then the same pause flow | Confirmed | D-04 |
| Billing | Payments and subscription status recorded manually; gateway and recurring billing after pricing and terms | Confirmed | D-39 |
| Subscription | One simple plan initially; setup fee and optional photography packages | Confirmed | handover |
| Photography | Restaurant-supplied and Menuly-captured; manual editing; real food only; owner approval before publication | Confirmed | handover; D-66 |
| Photo rights and payment | Agreement before a shoot; payment and usage-rights status recorded separately; no publication until both satisfied; founder-approved exceptions only; ownership after payment is business intent only; restaurant-supplied photos need a rights confirmation with evidence | Confirmed (counsel review of the agreement is a legal gate) | D-22 |
| AI image enhancement | Phase 2 | Confirmed | handover |
| Branches | Single outlet per account in Phase 1 | Confirmed | handover |
| Customization builder | Phase 2 | Confirmed | handover |
| QR | One permanent restaurant QR: `menuly.co.in/q/{code}`, redirecting to the current menu URL; survives slug, branding and template changes | Confirmed | handover; D-03 |
| Content approval | Owner approves governed content ("Save Changes & Approve" / "Save as Draft"; external approvals recorded with evidence by an employee who is never the approver; dietary and allergen data approved in-app only, R25) | Confirmed | D-10, D-11, D-12 |
| Restaurant emergency path | Publishing stays with Menuly; a restaurant hides a wrong item instantly by a fast update; Menuly corrects and publishes | Confirmed (R25) | D-94 |
| Publishing | Separate from approval; only authorized Menuly internal users publish, only after Owner approval; all approved content published together; immutable versioned snapshots; rollback | Confirmed | D-13, D-41, D-42, D-62 |
| Fast updates | Price and availability changes go live without exposing drafts | Confirmed | D-63 |
| Offers | Display-only discounts in the thin release: original and offer price, optional validity dates, hidden automatically when expired; offer prices governed | Confirmed | D-20 |
| Permissions | Owner, Manager, Staff (availability and prices; daily email digest of Staff and Manager price changes to the Owner, R25), Platform Owner, Menuly Admin, Photographer, Support as in §5.4 | Confirmed | D-41, D-41a, D-50 |
| Dashboard languages | Restaurant and admin dashboards in English and Kannada before the pilot | Confirmed | D-28 |
| Analytics (first pilot) | Restaurant-level QR opens and menu visits only; language and dish questions answered through interviews only | Confirmed | D-23 |
| Technology | Go modular monolith, React + TypeScript, PostgreSQL, S3, CloudFront, AWS Mumbai, Redis only on need, monorepo | Confirmed | D-57–D-61 |
| Infrastructure | EC2 `t4g.small` direct origin, RDS `db.t4g.micro` (D-91) Single-AZ, private S3, OpenTofu, GitHub OIDC, SSM Parameter Store, WAF deferred, one AWS account separated by VPC/IAM; mandatory validation gates: V1 **passed** (R20), V2–V7 **not completed** | Confirmed; V1 passed, V2–V7 pending | D-24, D-24a, D-24b, D-80, D-91 |
| Phase-1 cost reductions (R19) | RDS `db.t4g.micro` (production and staging); uptime canary every 15 min and about 12 custom metrics (both superseded by D-92); 12 alarms; no custom CloudWatch dashboard in phase 1; staging Elastic IP only while staging runs. logs 30 days in CloudWatch Logs plus daily S3 exports kept 180 days (CERT-In) | Confirmed (items 1–7 R19; item 8 R20) | D-91 |
| Cost target ₹6,000/month (R22, delegated; confirmed R25) | AWS bill below ₹6,000/month incl. GST at ₹100/USD (Expected ≈ 50 USD): EC2 Savings Plan and RDS reservation (1 year, no upfront) at production launch; Lambda uptime check every 5 min instead of the Synthetics canary; 9 custom metrics; public-menu page-weight budget (≤ 300 KB first load); ECR last 10 releases; staging created on demand (60 h/month) | Confirmed (R25; 1-year purchases only at T15 after V3) | D-92 |
| Origin resilience (R6, R7) | API and worker as ECS tasks on the instance with separate task roles, at no extra cost versus plain EC2; deploys by ECS service update; brief deploy outage only if measured ≤ 30 s; replacement ≤ 10 min, 60-photo batch ≤ 15 min, API p95 < 1.5 s under defined conditions; origin certificate and key in Secrets Manager; `/health/live` and `/health/ready` with readiness-gated replacement; static error pages in S3 (English wording confirmed); public menu fallback copy in S3 with CloudFront failover, QR fallback page during outages; private keys never in the repository. The replacement, hosting and fallback mechanisms are approved as design (D-90, R14), not built and not validated | Confirmed; design approved (D-90), not built; cost condition: V1 part passed (no ECS charge), V3 part open | D-81–D-87, D-24c, D-75a |

## 4. Target customers and pilot

- **Geography:** Bengaluru. **Segments:** all restaurant types. (Confirmed, handover.)
- **Pilot:** 5–10 restaurants, onboarded by the Menuly team (D-06). Accounts are created only by the internal team during the pilot.
- **Pilot validation:** what the pilot must show, its must-pass criteria and improvement metrics are in [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md) (Confirmed, D-65, including the criteria added later: PB-9, PB-10, PH-1–PH-4 must-pass; PH-5–PH-10, RV-8 improvement metrics). The final review happens only after every restaurant has been live for at least four weeks from its own first publication.
- **Do not assume** pilot success or a conversion rate.

## 5. Users, applications and roles

### 5.1 Public menu
Restaurant subdomain; branding (two templates in the thin release); categories and item details; offers section with display-only offers (D-20); manual language selector (English, Kannada, Hindi, Tamil) in the thin release (D-53); works in a mobile browser without an app; no ordering or payment; neutral paused page when a restaurant is paused (D-04). Search, filters and other featured sections are Phase 1 but come after the pilot validates the core workflow (D-29). Customers have no accounts.

### 5.2 Restaurant dashboard
Owners and authorized staff: view and maintain the menu within their permissions; update prices and availability (by role, §5.4); prepare drafts; review and approve content, photos, branding and owner-selected translations; select the languages they will approve (D-51); preview the public menu; download the QR; manage members (owner). Menu import from PDF/images and the restaurant analytics dashboard come later in Phase 1. The dashboard UI is available in English and Kannada before the pilot; each user chooses (Confirmed, D-28). During a pause the dashboard is read-only (D-04).

### 5.3 Internal admin dashboard
Menuly team: create restaurants and slugs; onboarding; menu entry; translations; photography jobs and editing; review requests; record external approvals with evidence; publish approved content; roll back; reactivate paused menus; targeted emergency purge (D-46); trial, service, payment and rights records (manual, D-39); assignee fields and queues (D-40); audit history. English and Kannada UI (D-28).

### 5.4 Roles and permissions (D-41, D-41a, D-50)

| Role | Permissions | Status |
|---|---|---|
| Owner | Full restaurant access, including pricing, users, approvals and publishing approval | Confirmed |
| Manager | Manage menu, prices, availability and photos; cannot publish or approve | Confirmed |
| Staff | Update availability (and the unavailable display rule) and prices; cannot publish, approve or edit governed content | Confirmed (D-41 amended in R5) |
| Menuly Admin | Restaurant setup (incl. slugs), review content and translations, record external approvals, execute publication **only after Owner approval**; cannot bypass owner approval; targeted emergency purge; reactivate paused menus | Confirmed |
| Photographer (internal) | Assigned photography jobs only: uploads, editing versions, integrity checklist; no publishing, approvals or price changes | Confirmed (D-41a) |
| Support (internal) | Read all restaurants; update prices and availability on a restaurant's request (audited); no publishing, approvals or governed-content edits | Confirmed (D-41a) |
| Platform Owner | Super admin; at least two, MFA mandatory, offline recovery codes, audited recovery procedure, credentials never shared | Confirmed |
| Customer | Anonymous browsing | Confirmed |

Each user has an individual account; login is email/password in Phase 1, with an optional authenticator-app second factor for Owners (D-36, amended R25); sensitive changes and publication are audited; authorization uses capabilities, not hard-coded role checks (D-07). Internal users must use authenticator-app 2FA (D-09). The capability matrix is in [`04-domain-model.md`](04-domain-model.md) §6.

## 6. Onboarding and menu-content workflow

### 6.1 Onboarding flow (thin release)
1. Menuly Admin creates the restaurant (name, slug, contact, `kind`) and invites the owner (D-06, D-02).
2. Owner sets up access and selects the languages they will personally approve (D-51).
3. The team collects the menu and enters it manually (AI-assisted extraction comes later; provider chosen by a bake-off, D-25).
4. The team prepares descriptions, dietary and allergen information, and translations (team-drafted until the AI provider bake-off; Menuly reviews all translations).
5. Photography: restaurant-supplied photos and/or an on-site shoot (agreement signed before a shoot, D-22); manual editing; previews.
6. Owner reviews and approves (in the app, or externally with evidence recorded by an employee). Menuly approves translations in the languages the owner did not select.
7. A Menuly Admin reviews the changes and publishes all approved content together (D-13, D-42).
8. The permanent QR is provided and placed.
9. The first successful publication starts the 30-day trial (D-05); the menu pauses automatically at day 30 unless a subscription is recorded (D-04). The owner is told this at onboarding.

### 6.2 Menu source ingestion
Thin release: manual entry. Later in Phase 1: PDF/image upload with AI-assisted extraction, preserving source values, with human review; nothing auto-publishes (Confirmed, handover; D-29).

### 6.3 Menu item information

| Field | Rule | Status |
|---|---|---|
| Item name, category | Required | Confirmed |
| Price | A collection of up to six display-only price entries with standard (Half, Full, Regular, Large, Plate, Single, Double) or custom labels, shown as chosen; or "price on request"; every amount above ₹0; a single entry may be unlabelled, 2–6 entries are all labelled | Confirmed (D-14, D-43) |
| Offer | Optional display-only offer price per entry with optional validity dates; governed | Confirmed (D-20) |
| Tax display | Inclusive, exclusive or not specified, per restaurant | Confirmed (D-14) |
| Description, ingredients, portion | Where supplied and verified; governed (owner approval) | Confirmed (D-10) |
| Dietary classification | Veg, non-veg, egg; "Jain-friendly" and "Vegan" are extra attributes set only when the restaurant confirms (owner approval) | Confirmed (D-16) |
| Allergens | FSSAI groups (cereals containing gluten, crustaceans, milk, eggs, fish, peanuts, tree nuts, soybeans, sulphites ≥ 10 mg/kg); three states: contains / confirmed none / not provided (never shown as "none"); counsel check is a legal gate | Confirmed (D-16) |
| Photo | One primary approved photo per item; neutral graphic placeholder for items without one | Confirmed (handover; D-52) |
| Availability, visibility | Available/unavailable; hide or show as unavailable; visible/hidden | Confirmed (handover) |
| Language variants | English canonical; Kannada, Hindi, Tamil translations | Confirmed (D-53, D-17) |
| Other fields' publication rules | Display mode, visibility and tax display are fast updates; categories, order, featured sections, contacts and new item structure are basic fields (public at the next internal publish); restaurant description and offers are governed | Confirmed (D-44; table in doc 02 §4.2) |
| Menus per restaurant | One menu; categories cover sections such as breakfast or beverages | Confirmed (D-15) |

### 6.4 No customization builders in Phase 1
No interactive selection of sugar, ice, toppings, fillings, sizes, spice levels or other variants (Confirmed, handover; D-14).

## 7. Photography and image operations

- **Paths:** restaurant-supplied images and on-site photography by the Menuly team; same review, approval and publishing workflow (Confirmed, D-66).
- **Style and output:** consistent hybrid style; one primary photo per item; originals and edited images retained (Confirmed, handover).
- **Integrity:** preserve the actual dish; no added or removed ingredients; no enlarged portions; no material changes; no synthetic images; no publication before owner approval (Confirmed).
- **Rights and payment (D-22, Confirmed as business direction):** agreement signed before a shoot (usage rights, ownership or licensing, editing permissions, permitted publication); payment status and usage-rights status recorded separately; photos may be uploaded and reviewed before payment but are not published until payment and usage-rights requirements are met; exceptions need explicit founder approval and an audit record. Restaurant ownership after payment is **business intent only**, subject to the signed agreement and counsel. **Legal gate:** counsel reviews the agreement before the first pilot photography publication. Restaurant-supplied photos need the restaurant's recorded rights confirmation with evidence (e.g. accepted onboarding terms); no payment gate unless editing is a paid service (Confirmed, D-22).
- **Storage and delivery:** originals and edited masters private; renditions released publicly only when included in a publication (D-62); WebP with JPEG fallback; AVIF only by a later founder decision (Confirmed, D-30).
- **Previews and assignment:** previews in the dashboard plus expiring signed links (D-21); photography jobs carry an assignee; Photographers see only their assigned jobs (D-40, D-41a).
- **Phase 2:** automatic AI enhancement and background replacement (Confirmed, handover).

## 8. Public menu experience

- Branded landing page, categories, item detail (photo, name, price entries, description, ingredients, dietary labels, allergen state, portion) (Confirmed).
- Unavailable items hidden or shown as unavailable, per owner choice (Confirmed).
- Languages: manual selector; English canonical; only approved translations shown; outdated or unapproved translations fall back to English; no automatic transliteration; manually reviewed transliteration allowed; unapproved AI translations never shown (Confirmed, D-17, D-18, D-51, D-53).
- Paused restaurants: neutral paused page through the same QR (Confirmed, D-04).
- During an origin outage the last published menu is served for up to 24 hours (Confirmed, D-46).
- Offers section with display-only discounts in the thin release (Confirmed, D-20).
- Search, filters and other featured sections later in Phase 1; filters use a platform-maintained vocabulary (Confirmed, D-19).
- Indexable by default with a per-restaurant setting; paused or unpublished menus never indexed (Confirmed, D-34). Small "Powered by Menuly" footer mark (Confirmed, D-38). Single-page app with a pre-rendered fallback (Confirmed, D-32). Main website: static placeholder (Confirmed, D-54).
- Browse-only (Confirmed).

## 9. QR codes, URLs and analytics

- **URLs:** `{slug}.menuly.co.in` (Confirmed, D-01, D-02). Staging: `{slug}.staging.menuly.co.in`, `app.staging.menuly.co.in`, `admin.staging.menuly.co.in` with their own wildcard certificate; `staging` reserved; staging main site and QR links `staging.menuly.co.in` and `staging.menuly.co.in/q/{code}` (Confirmed, D-45).
- **QR:** `menuly.co.in/q/{code}`, permanent, never reassigned (Confirmed, D-03).
- **Branding:** governed: owner approval, then Menuly publish (Confirmed, D-10).
- **First-pilot analytics:** restaurant-level QR opens and menu visits only; no dish, category or language views; no cross-restaurant or advertising profiles; language usage and dish-detail browsing answered through interviews only (Confirmed, D-23).
- **Later analytics** (unique visitors, most-viewed dishes and categories, language preferences, restaurant analytics dashboard): Phase 1 goals from the handover; unique visitors via device-local first-visit flags without a persistent identifier (Confirmed, D-23 B), collected only after legal review.

## 10. Subscription and commercial model

- Revenue: setup fee, simple recurring subscription, optional photography packages priced by item count (Confirmed, handover). Prices TBD after the pilot.
- Trial: 30 days from first successful publication (D-05); automatic pause at day 30, no extensions; paid-lapse grace 7 days (D-04, §3). Because prices are still TBD, the founder sets pilot terms before the first pilot publication and they are recorded as a subscription (D-93, R25).
- Billing: payments and subscription status recorded manually; gateway and recurring billing after pricing and terms (Confirmed, D-39); photography package bands and prices TBD.

## 11. Phase 1 scope and the thin release

Phase 1 scope is the confirmed MVP list from the original handover (§11.1 there): accounts and onboarding, menu management, AI-assisted extraction, photography and content operations, branding and 3–5 templates, translations in four languages, public menu with search, filters and featured sections, permanent QR, analytics (subject to D-23), subscription and service records, platform operations. **The build order is a thin end-to-end release first** (D-29); nothing is removed from Phase 1. What each epic ships in the thin release is in [`02-prd.md`](02-prd.md).

Explicit Phase 1 exclusions (Confirmed, handover): AI image enhancement, AI background replacement, AI-generated food images, customization builders, size selection, multi-branch management, table-specific QR codes, online ordering, cart and checkout, online food payments, POS integration, native customer app, loyalty/CRM, marketing automation, AR/3D, voice/chat assistant, complex enterprise analytics.

## 12. Phase 2 candidates (not commitments)
AI image enhancement with human approval; automated background replacement within integrity rules; multi-branch accounts; customization options; table-specific QR codes; custom domains; advanced analytics; AI menu assistant; more templates and branding controls; more content-operations automation (Confirmed as candidates, handover).

## 13. Technology and infrastructure

| Layer | Current state | Status |
|---|---|---|
| Backend | Go modular monolith; API and worker modes in one binary | Confirmed (D-57) |
| Frontend | React + TypeScript (Vite) | Confirmed (D-58) |
| Database | PostgreSQL | Confirmed (D-58) |
| Storage and CDN | S3 (private buckets), CloudFront | Confirmed (D-58, D-24) |
| Region | AWS Mumbai `ap-south-1` | Confirmed (D-59) |
| Cache | Redis only on demonstrated need | Confirmed (D-60) |
| Repository | Monorepo | Confirmed (D-61) |
| Local object storage | SeaweedFS for local development and integration tests; AWS staging and production use real S3 | Confirmed (D-88) |
| Authentication | Email/password in Phase 1; optional TOTP for Owners (R25); mandatory TOTP for internal users (D-09); Google login later; phone OTP revisited after the pilot | Confirmed (handover; D-36 amended R25) |
| AI | Vision-capable LLM for extraction and translation drafts; provider chosen by a bake-off on real menus; team drafts until then | Confirmed (handover; D-25) |
| Compute | EC2 `t4g.small`, single-AZ, CloudFront direct origin, no ALB initially; public app subnet with Elastic IP; API and worker as ECS tasks with separate roles; origin certificate from Let's Encrypt (DNS-01), stored in Secrets Manager | Confirmed (D-24, D-24b, D-24c, D-81) |
| Database hosting | RDS PostgreSQL `db.t4g.micro` (D-91) Single-AZ, private subnet | Confirmed (D-24, D-24b, D-91) |
| Secrets | Application secrets in SSM Parameter Store (`SecureString`); origin certificate and key in Secrets Manager, readable only by the API task role | Confirmed (D-24b, D-24c) |
| Staging | Same shape as production; created on demand and destroyed when idle (D-92) | Confirmed (D-24b, D-92) |
| IaC and CI/CD | OpenTofu; GitHub Actions with OIDC | Confirmed direction (D-24) |
| WAF | Deferred during the pilot | Confirmed direction (D-24) |
| AWS operations | IAM Identity Center with MFA, no shared credentials, OIDC roles per environment (D-74); deploys by ECS service update (D-75a; SSM Run Command for operations), no SSH, immutable ECR digests, manual production approval, separate migration job, expand/contract (D-75); ECR scanning, Dependabot, Patch Manager; GuardDuty, Inspector, Config, Cost Anomaly Detection deferred (D-76); smoke, Playwright, k6 tests (D-77); CloudWatch, incident procedures, cost tags, monthly review, Budgets (D-78); no routine EBS snapshots, rebuild from IaC and images (D-79) | Confirmed |
| Validation gates | V1 Pricing Calculator; V2 technical validation; V3 benchmark; V4 EC2 replacement incl. Elastic IP and origin HTTPS; V5 database recovery with measured RPO/RTO; V6 rollback; V7 residual risks — mandatory; **V1 passed (R20)**, V2–V7 not completed; sequence: V1 + checklist desk review before staging (both done), V2–V6 on staging, all seven before production | Sequence confirmed (D-24a); V1 passed; V2–V7 not completed |
| Environment separation | One AWS account; staging and production separated by VPC, IAM roles, tags, OpenTofu state and OIDC roles; residual risk recorded | Confirmed (D-80) |
| Backups | RDS PITR 14 days, RPO ≤ 15 min, RTO ≤ 4 h, Single-AZ; Multi-AZ revisited after the pilot | Confirmed (D-27) |

Details: [`03-system-architecture.md`](03-system-architecture.md), [`10-aws-infrastructure-options.md`](10-aws-infrastructure-options.md).

## 14. Domain model
Multi-tenant shared database with tenant-aware access, PostgreSQL row-level security and composite tenant keys. Governed content is stored as revisions with content hashes; approvals reference exact versions; publications freeze approved content (including approved translations) into immutable baselines; public snapshots are rendered from a baseline plus current fast-update fields. Details: [`04-domain-model.md`](04-domain-model.md), [`05-database-design.md`](05-database-design.md).

## 15. API and workflows
Contract-first REST (OpenAPI 3.1). State machines are explicit; there is no "published" state on revisions or photos: publication is recorded on the publication itself. Details: [`03-system-architecture.md`](03-system-architecture.md) and [`04-domain-model.md`](04-domain-model.md) §5.

## 16. Security, privacy and reliability

- Capability-based authorization; tenant isolation; mandatory internal 2FA; secure uploads; HTTPS everywhere; host-only `__Host-` cookies; CSRF, CORS and Host validation on the shared parent domain; rate limiting; audit logs; private originals; least-privilege IAM (Confirmed: D-01, D-07, D-09 and handover §16; mitigation details are recommendations in doc 03 §4).
- Platform Owner recovery per D-50 (Confirmed).
- Backups with tested restores; four restore drills before launch measuring actual RPO and RTO against the D-27 targets (Confirmed, D-70, D-27).
- Log retention 180 days and audit trails at least 3 years as working values; final values after counsel (Confirmed as working values, D-49). Restaurant data kept until a counsel-approved policy exists; export on request (Confirmed, D-31).
- Error tracking: free Sentry plan only if its terms and data location are verified, else CloudWatch only (Confirmed, D-26; verification pending). Out-of-hours emergency contact: the founder by phone; alarm emails to a dedicated alert address with high-priority push on the founder's phone, tested before launch (Confirmed, D-47; alarm delivery R25).
- Legal review (DPDP, CERT-In, privacy notices, consent, retention, processors, incident obligations) is a launch prerequisite; no compliance claims from technical controls alone (Confirmed, D-71).

## 17. Non-functional requirements
Public menu: LCP ≤ 2.5 s on a mid-range Android over throttled slow 4G, first-load JS ≤ 120 KB gzip, snapshot ≤ 60 KB gzip for 150 items (a 300-item test menu also passes with ≤ 120 KB and LCP ≤ 2.5 s, R25), total first-load transfer ≤ 300 KB (D-92), fast-update propagation p95 ≤ 60 s (Confirmed via D-65); WCAG 2.1 AA; availability target 99.5% monthly in the pilot. Details: [`02-prd.md`](02-prd.md) §6.

## 18. Analytics definitions
First pilot: QR opens counted when `menuly.co.in/q/{code}` is opened (camera scans that never open the link are not counted) and menu visits per restaurant; Asia/Kolkata reporting (Recommendation); nothing more (D-23, D-03). Later definitions (first-visit flags, D-23 B) after legal review.

## 19. Pilot validation plan

Measurement, targets and review rules: [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md) and [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md). The original pilot questions remain, with these methods:

| Question | How it is answered in the first pilot |
|---|---|
| Do owners value a branded visual menu? Will they pay for setup, subscription and photography? | Owner interviews; conversion after trial |
| Which menu types benefit most? | Per-restaurant scorecards |
| Do customers browse item details? | **Interviews only** (D-23); no dish-view analytics |
| Which languages are actually used? | **Interviews only** (D-23); no language-preference analytics |
| Is one primary image per dish sufficient? | Owner interviews; support feedback |
| How much team time does onboarding require? | Team time log (onboarding vs recurring, D-65; ON-4 covers menu entry only, photography and translation reported separately, D-73) |
| How many image-editing revisions are typical? | Photo version counts |
| Do restaurants maintain prices and availability themselves? | Fast-update events by actor |
| Which photography package structure is viable? | Time logs and owner interviews |

## 20. Development sequence
Thin-release steps T0–T15 (including T8a translations) and the later Phase 1 stages are in [`06-implementation-plan.md`](06-implementation-plan.md). Prerequisites, stage-specific decisions and launch gates are in [`12-prerequisites-and-launch-gates.md`](12-prerequisites-and-launch-gates.md). T2 is authorized and completed. T3 is authorized (R23), resumed after the review pause (R26) and waits for T1 before anything is provisioned. Every other step needs the founder's separate go-ahead.

## 21. Testing and acceptance
Testing strategy: [`06-implementation-plan.md`](06-implementation-plan.md) §3. Launch gates G1–G8 (security, product correctness, observability, recovery, operations): [`12-prerequisites-and-launch-gates.md`](12-prerequisites-and-launch-gates.md) §2.

## 22. What remains open (full list in the register §2)

No founder decision is open; the R24 review questions were answered in R25. What remains is two inputs, gates and verifications; V1 has passed (R20), the rest are not completed:
- **Inputs:** legal entity name (D-33; the brand Menuly is confirmed); pilot terms before the first pilot publication (D-93).
- **Design approved, not built (D-90, R14):** the three mechanisms in `prep/origin-resilience-design.md` (ECS deploy, rollback and readiness-gated replacement; error-page hosting; menu and QR fallback). Their assumptions A1–A19 and the gates that test them remain open; the T4 shutdown change (20 s → 10 s) is required.
- **Cost condition (D-75a, D-81):** ECS must not cost more than plain EC2; checked in V1 (no ECS charge) and V3 (agent overhead fits `t4g.small`).
- **Validation gates (D-24, sequence D-24a):** V1 Pricing Calculator (**passed**, R20); V2 technical validation; V3 benchmark; V4 EC2 replacement incl. Elastic IP, the origin certificate from Secrets Manager and the menu fallback; V5 database recovery with measured RPO/RTO; V6 rollback; V7 residual risks.
- **Legal gates:** legal review (D-71); photography agreement and onboarding terms (D-22); FSSAI allergen list and disclaimer check (D-16); final retention values (D-49, D-31); entity name in contracts and notices (D-33); later analytics only after legal review (D-23 B); Sentry data transfer, if used (D-26).
- **Verifications:** Sentry free-plan terms (D-26); Google Workspace plan and price (D-48); Let's Encrypt DNS-01 issuance and renewal (D-24b, in V4).
- **Inputs from the founder's team:** the two pre-pilot template designs (D-37).

Consequences to keep in view: pilot restaurants pause automatically at day 30 unless a subscription is recorded, so the pilot terms (D-93) must be set before the first pilot publication; Kannada dashboards add UI-string translation work to every dashboard step (D-28); offers add a scheduled re-render job and an offers section to the thin release (D-20).

## 23. Product guardrails
1. Not an ordering platform: no cart, checkout, food-order payment or POS integration.
2. No automated image enhancement in Phase 1.
3. No AI-generated or stock substitute food images.
4. Never publish unapproved content, drafts or approved-but-unpublished content; publishing only by Menuly after Owner approval.
5. AI-extracted ingredients and allergens are never treated as verified; AI translations never auto-publish.
6. No multi-branch management or customization builders in Phase 1.
7. No premature microservices.
8. Never hard-code pricing.
9. Never invalidate or reassign a QR code; never reuse a slug.
10. Support optional fields and configurable presentation.
11. Do not over-collect customer data; no dish, category or language analytics in the first pilot.
12. Do not describe technical controls as legal compliance.

## 24. Summary for a new session

Menuly is a multi-tenant SaaS with a managed content service, launching in Bengaluru with a 5–10 restaurant pilot. Each restaurant gets a branded, browse-only menu at `{slug}.menuly.co.in`, reached through one permanent QR (`menuly.co.in/q/{code}`), in English, Kannada, Hindi and Tamil. The Menuly team onboards restaurants, enters menus, prepares translations and photographs (restaurant-supplied or shot on site, edited manually, real food only). Owners approve governed content; Menuly approves translations in languages the owner did not select; only Menuly publishes, only after Owner approval, as immutable versioned snapshots. Owners, Managers and Staff update prices and availability directly through fast updates; internal Photographer and Support roles have narrow scopes. Display-only offers, two templates and English/Kannada dashboards are in the thin release. The 30-day trial starts at the first successful publication; at day 30 the menu pauses automatically behind a neutral page (no extensions), the dashboard becomes read-only and data is kept; after a 30-day recovery period restaurant users lose dashboard access while data is still kept and a Menuly Admin can reactivate; lapsed paid subscriptions get 7 days' grace. Pilot terms set by the founder are recorded as subscriptions so agreed pilot restaurants do not pause (D-93). The stack is a Go modular monolith, React + TypeScript, PostgreSQL, S3 and CloudFront in AWS Mumbai; the infrastructure (EC2 `t4g.small`, RDS `db.t4g.micro` (D-91) Single-AZ, OpenTofu, SSM Parameter Store, one separated AWS account) is confirmed; validation gate V1 has passed (R20) and V2–V7 are not completed. Legal review is a launch prerequisite. Check the decision register before acting on anything, and do not start implementation without the founder's go-ahead.

---

## Changelog

| Date | Change |
|---|---|
| 2026-12-10 | Original founder handover "Menu Content Studio — Product & Engineering Handover" added to the repository. |
| 2026-12-10 | Repository note added: decision register takes precedence; 7-day trial superseded by 30 days. |
| 2026-12-10 | Rewritten as the current project overview after the founder's second consolidated response and corrections. Original archived verbatim in `archive/00-handover-original.md`. |
| 2026-12-10 | Updated for the founder's final decision round (R5): all remaining founder decisions confirmed (incl. Staff price updates, four internal roles, automatic pause at day 30, paid-lapse grace, offers in the pilot, two templates before the pilot, English/Kannada dashboards, FSSAI allergen list, infrastructure details D-24a/b and D-80, D-27 targets); only the legal entity name remains open. |
| 2026-12-10 | Updated for the founder's R6 answers: D-81 (ECS on EC2, per-task roles), D-82 (deploy outage ≤ 30 s), D-83 (initial test targets, partly confirmed), requirements D-84–D-87 (health endpoints and readiness gating, static error pages, public menu fallback, private-key handling); open items D-24c, D-75a and the R6 parts of D-83, D-85, D-86. |
| 2026-12-10 | Updated for the founder's R7 answers: D-24c (Secrets Manager for the origin certificate and key), D-75a (ECS service-update deploys, on condition that ECS costs no more than plain EC2), D-83 measurement conditions (targets now pass/fail), English error-page wording (D-85), QR fallback page during outages (D-86). No founder decision open except the legal entity name. |
| 2026-12-11 | Updated for the founder's R8 message: D-88 (SeaweedFS for local development and integration tests; real S3 in AWS). Review fixes before design approval: ECS deploy, rollback, replacement and readiness clarified; fallback write guarantees; CloudFront no longer forwards the viewer `Host` (origin certificate and S3 fallback); cost estimates de-duplicated (production ≈ 79–103); CloudTrail data-events inconsistency opened (register §2.4). |
| 2026-12-11 | Updated for the founder's R9 decisions: D-89 (CloudTrail `GetObject` data events only on the CDN and origin log prefixes); D-82 amended (≤ 30 s limit also for planned instance replacements, old instance serving until the new one is ready, failed cutover rolled back). No T3 authorization. |
| 2026-12-11 | Design clarified for the founder's final review (R10): planned-replacement guarantees (task placement, Elastic IP cutover and probe measurement, old-instance protection on rollback, reconciliation of interrupted runs); temporary replacement capacity priced as V1 lines P1b and S1b. No decision changed; V1 not completed; no T3 authorization. |
| 2026-12-11 | Design clarified for the founder's final review (R11): instances use only the primary network interface, with no secondary interfaces or private addresses for Elastic IPs; every replacement run and V4 check the old instance's outbound access after the move; deploy outage budget separated from the 30 s `stopTimeout` (expected shutdown ≤ 2 s, application deadline 10 s) and V6 measurement covering shutdown, ECS restart, startup, readiness and CloudFront reconnection; error-caching TTL 0 s on dashboard distributions. No decision changed; staging assumptions and gates remain open; V1 not completed; no T3 authorization. |
| 2026-12-11 | Final design corrections (R12): the old instance's new public address is awaited with a polling deadline (provisionally 10 min, then set from V4 evidence) instead of a fixed 2 min; interruption measured as N − L, with overlapping probe requests documented and the estimate corrected to approximately 6–17 s; new instances must still pull from ECR, and with the agent's image cleanup disabled by `prefer-cached` a disk alarm and a cleanup that keeps the running and rollback images are added (V1: 31 metrics, 23 alarms; staging 11 and 6); the 20 s shutdown wait recorded as a required T4 change to 10 s, validated in V6. No decision changed; A12, A16–A19 and all staging gates remain open; V1 not completed; no T3 authorization. |
| 2026-12-11 | Interruption measure clarified (R13): `N.c` − `L.s` (completion time of the first stable new-node response minus send time of the last old-node success), so the measure never understates the gap; send order selects the probe sequence; out-of-order responses, invalid runs and the early-fail boundary defined consistently for replacements and deploys; estimate approximately 6–18 s. No decision changed; staging assumptions and gates remain open; V1 not completed; no T3 authorization. |
| 2026-12-11 | Founder approved the three origin-resilience designs (R14, D-90) at commit `f29e4f8`. Design approval only: no T3, provisioning or feature development authorized; assumptions A1–A19 and all validation gates remain open; V1 not completed. |
| 2026-12-11 | Documentation corrections (R15): V6 test runs in design §3.9 recorded as approved test requirements under D-90 (not run); implementation status corrected: T2 authorized and completed; T3 blocked until the founder explicitly accepts the V1 evidence and the doc 10 §6 desk review. No decision changed; V1 not completed; no T3 authorization. |
| 2026-12-11 | Correction pass on the V1 inputs and the doc 10 §6 desk review (R16), before founder acceptance. Desk review: §1 summary at 17 covered, 18 partly covered, 0 gaps, 2 not applicable; items 6.1-2, 6.4-2 (D-83), 6.5-4 (D-81), 6.1-6 and 6.7-2 and F1–F4 show the confirmed decisions, with the review-time status kept; no staging evidence for any item. V1: CloudTrail data events per environment (P12b production, S10 staging); billable Route 53 queries separated from alias queries; production and staging KMS keys explicit; monitoring and edge inventory (35 custom metrics, 24 production alarms, 6 staging alarms; canary Lambda P17b); free tiers outside the baseline. Inconsistency reported: no publisher designated for the replacement run-record age metric (design §3.8.4). No decision changed; V1 not completed; T3 blocked. |
| 2026-12-11 | Founder accepted the doc 10 §6 desk review as the pre-T3 desk review (R17; content of commit `f218e00`). V1 corrected: the canary's 3 default Synthetics metrics (`SuccessPercent`, `Duration`, `Failed`) are chargeable custom metrics, so 38 in production; canary artifact writes added to S3 PUTs (150,000/month); each canary cost counted once. Doc 09 §10 matched. V1 not completed; T3 blocked; no T3 authorization. |
| 2026-12-11 | Founder accepted the V1 input specification (R18, commit `9a98d9e`). Calculator estimate, exports, comparison and acceptance of the figures outstanding; V1 not completed; T3 blocked. |
| 2026-12-11 | V1 calculator evidence produced (`prep/v1-calculator-results.md`, exports in `prep/v1-evidence/r18-inputs/`): Low, Expected and High estimates with share links and CSV/PDF/JSON exports, compared with doc 10 §0. Baseline totals 108.86 / 120.35 / 163.13 USD/month (production 92.89 / 100.27 / 134.18; staging 15.97 / 20.08 / 28.96). **Awaiting founder acceptance; V1 not completed; T3 blocked.** |
| 2026-12-11 | Founder asked for a cost-effective phase 1 and accepted cost reductions R1–R8 (R19, D-91): RDS `db.t4g.micro` in production and staging, canary every 15 min, about 12 custom metrics, 12 alarms, no custom dashboard in phase 1, staging Elastic IP only while staging runs. PostgreSQL on the instance considered and rejected. Item R8 (30-day log retention) held: conflicts with CERT-In 180-day retention (register §2.4). V1 re-run with the R19 inputs: baseline totals 63.58 / 73.50 / 113.00 USD/month (production 52.82 / 60.19 / 94.10; staging 10.76 / 13.31 / 18.91; exports in `prep/v1-evidence/r19-inputs/`); awaiting founder acceptance; T3 blocked. |
| 2026-12-11 | Founder accepted the V1 figures for the R19 inputs (R20): **V1 passed**. Log retention decided: 30 days in CloudWatch Logs plus daily S3 exports kept 180 days (D-91 item 8). T3 not authorized. |
| 2026-12-11 | `cloudwatch/` (CloudWatch Logs exports) added to the D-89 `GetObject` data events (R21). T3 not authorized. |
| 2026-12-11 | Founder set a cost target of **below ₹6,000/month** and delegated the changes (R22, D-92): 1-year no-upfront EC2 Savings Plan and RDS reservation at production launch, Lambda uptime check every 5 min replacing the Synthetics canary, 9 custom metrics, page-weight budget (CloudFront 36 GB Expected), ECR last 10 releases, staging created on demand (60 h/month). Calculator re-run: Expected ≈ 50.2 USD ≈ ₹5,920 with GST at ₹100/USD. Nothing bought or provisioned; T3 not authorized. |
| 2026-12-11 | Founder **authorized T3** (R23): the D-24a gate is complete. T3 depends on T1 (P7 AWS account, P8 domain), which is not done, so nothing is provisioned; T3 work starts with the infrastructure code (`infra/`), checked without AWS. Production and later steps not authorized. |
| 2026-12-11 | Founder's documentation review (R24): **T3 work paused** (no infrastructure code committed); stale statuses corrected (V1 passed in R20; T3 authorized; origin-resilience designs approved, D-90); references corrected (FR-10.7 privacy notice, role names, D-30 WebP, D-75a deploys, D-92 uptime Lambda and 9 metrics, 90-day `fast_update` snapshots); design fixes recorded as recommendations: offers keyed by price entry, a separate `app_public` database role for public reads, `stale-while-revalidate` 15 s so cached menus meet the 60 s update target, `offer_window` snapshot trigger, an explicit hide-item capability for Owner and Manager; D-92 relabelled as delegated pending founder confirmation; open questions listed in the register §2.4. |
| 2026-12-11 | Founder answered the R24 questions (R25, all option A; entity name not yet available): pilot terms set by the founder and recorded as subscriptions (D-93); restaurant users lose dashboard access when the recovery period ends (D-04b); daily price digest to the Owner (D-41); restaurant emergency path by hiding the item (D-94); optional Owner TOTP (D-36); D-92 confirmed; dietary and allergen data approved in-app only (D-12); alarm emails with high-priority push on the founder's phone (D-47); ADRs written in `adr/`; 300-item performance test (D-65); `churned` as a manual Menuly Admin status (D-31). T3 stays paused. |
| 2026-12-11 | Founder resumed T3 (R26). Infrastructure code in `infra/` (OpenTofu, checked without AWS); nothing applied or provisioned; provisioning waits for T1. |
| 2026-12-11 | T3 code completed without AWS (R26): operations Lambda, API image, deploy with automatic api rollback and outage probe, manual rollback, planned replacement with reconcile, staging create/destroy, infra CI job; runbook `infra/README.md`. Nothing applied or provisioned; V2–V7 open. |

**Main changes from the original handover** (history kept in the archive and in register §3):
- Name: "Menu Content Studio" → working name "Menuly"; parent domain `menuly.co.in` decided.
- Trial: 7 days → 30 days from first successful publication, plus the D-04 expiry policy.
- Translations: owner approves only the languages they select; Menuly approves the rest; English canonical with fallback.
- Branding: owner-managed → governed (owner approval, Menuly publish).
- Publishing: owner approval → separate explicit publish by Menuly after Owner approval.
- Roles: TBD → D-41 permission model (Staff may update prices since R5) and four internal roles (D-41a); Platform Owner recovery D-50.
- Dashboard language: English only (earlier recommendation) → English and Kannada before the pilot (D-28).
- Offers: later → display-only offers in the thin release (D-20).
- Photo ownership after payment: confirmed statement → business intent subject to agreement and counsel.
- Analytics: full list in Phase 1 → first pilot limited to QR opens and menu visits; other analytics after legal review.
- Development sequence: Stages 0–6 → thin-release steps T0–T15.
- Open TBD list: resolved except the legal entity name and the pilot terms (D-93); remaining gates in §22 and the register.
