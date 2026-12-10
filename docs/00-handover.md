# Menuly — Project Overview and Handover (Current State)

**Last updated:** 2026-12-10, after the founder's second consolidated response and corrections.
**Purpose:** the current project overview and handover for anyone (person or Claude session) joining the project. It replaces the original founder handover as the starting point.
**Authority:** [`07-decision-register.md`](07-decision-register.md) is the authoritative source for decision status. If this overview and the register ever differ, the register wins and this document must be corrected.
**History:** the original founder handover ("Menu Content Studio — Product & Engineering Handover") is preserved verbatim in [`archive/00-handover-original.md`](archive/00-handover-original.md). What changed since then is listed in the changelog at the end and in the register §3. [`01-discovery-review.md`](01-discovery-review.md) is kept as a historical review.
**Implementation status:** documentation only. No application development, infrastructure provisioning, T1 or T2 work is authorized until the founder gives a separate go-ahead.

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
| Product name | **Menuly** is the working product and brand name (domain `menuly.co.in`). The original working name was "Menu Content Studio". Final brand and legal entity name to be confirmed before legal documents and agreements | Open (D-33) |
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
| Templates | 3–5 in Phase 1; one in the thin release; which template and fonts open | Partly confirmed | handover; D-37 |
| Domains | `menuly.co.in` main site; `app.` dashboard; `admin.` internal; `{slug}.menuly.co.in` public menus; HTTPS everywhere; host-only cookies; separate auth boundaries | Confirmed | D-01 |
| Slugs | Menuly Admin creates and changes; unique; reserved words; lowercase letters, numbers, hyphens; old URL permanently redirects; old slugs never reused. Length and hyphen placement open | Confirmed (details open) | D-02, D-02a |
| Custom domains | Not part of the initial launch | Confirmed | handover |
| Customer app | No native app | Confirmed | handover |
| Ordering | Browse-only; no cart, checkout, payment or POS | Confirmed | handover |
| Languages | English, Kannada, Hindi, Tamil in Phase 1, included in the thin release; English canonical; owner approves the languages they select, Menuly the rest; English fallback, no automatic transliteration | Confirmed | D-53, D-17, D-18, D-51, D-64 |
| Pilot | 5–10 restaurants in Bengaluru; thin end-to-end release first | Confirmed | handover; D-29 |
| Pricing | To be decided after pilot validation; never hard-coded | Confirmed | handover |
| Trial | 30 days from the first successful menu publication; never restarted | Confirmed | D-05 |
| Trial expiry | Menu paused; same QR shows a neutral paused page; dashboard read-only; data and photos kept; 30-day recovery period; reactivation without rebuilding; deletion per separate policy. Pause trigger, extensions, post-recovery state and paid-lapse policy open | Partly confirmed | D-04, D-04a–c |
| Subscription | One simple plan initially; setup fee and optional photography packages | Confirmed | handover |
| Photography | Restaurant-supplied and Menuly-captured; manual editing; real food only; owner approval before publication | Confirmed | handover; D-66 |
| Photo rights and payment | Agreement before a shoot; payment and usage-rights status recorded separately; no publication until both satisfied; founder-approved exceptions only; ownership after payment is business intent only | Confirmed (legal gate open) | D-22 |
| AI image enhancement | Phase 2 | Confirmed | handover |
| Branches | Single outlet per account in Phase 1 | Confirmed | handover |
| Customization builder | Phase 2 | Confirmed | handover |
| QR | One permanent restaurant QR: `menuly.co.in/q/{code}`, redirecting to the current menu URL; survives slug, branding and template changes | Confirmed | handover; D-03 |
| Content approval | Owner approves governed content ("Save Changes & Approve" / "Save as Draft"; external approvals recorded with evidence by an employee who is never the approver) | Confirmed | D-10, D-11, D-12 |
| Publishing | Separate from approval; only authorized Menuly internal users publish, only after Owner approval; all approved content published together; immutable versioned snapshots; rollback | Confirmed | D-13, D-41, D-42, D-62 |
| Fast updates | Price and availability changes go live without exposing drafts | Confirmed | D-63 |
| Permissions | Owner, Manager, Staff, Menuly Admin (and Platform Owners) as in §5.4 | Confirmed (details open) | D-41, D-50 |
| Analytics (first pilot) | Restaurant-level QR opens and menu visits only; language and dish questions answered through interviews only | Confirmed | D-23 |
| Technology | Go modular monolith, React + TypeScript, PostgreSQL, S3, CloudFront, AWS Mumbai, Redis only on need, monorepo | Confirmed | D-57–D-61 |
| Infrastructure | EC2 `t4g.small` direct origin, RDS Single-AZ, private S3, OpenTofu, GitHub OIDC, WAF deferred; mandatory validation gates not completed | Partly confirmed | D-24 |

## 4. Target customers and pilot

- **Geography:** Bengaluru. **Segments:** all restaurant types. (Confirmed, handover.)
- **Pilot:** 5–10 restaurants, onboarded by the Menuly team (D-06). Accounts are created only by the internal team during the pilot.
- **Pilot validation:** what the pilot must show, its must-pass criteria and improvement metrics are in [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md) (Confirmed, D-65; some newly proposed criteria await confirmation). The final review happens only after every restaurant has been live for at least four weeks from its own first publication.
- **Do not assume** pilot success or a conversion rate.

## 5. Users, applications and roles

### 5.1 Public menu
Restaurant subdomain; branding; categories and item details; manual language selector (English, Kannada, Hindi, Tamil) in the thin release (D-53); works in a mobile browser without an app; no ordering or payment; neutral paused page when a restaurant is paused (D-04). Search, filters and featured sections are Phase 1 but come after the pilot validates the core workflow (D-29). Customers have no accounts.

### 5.2 Restaurant dashboard
Owners and authorized staff: view and maintain the menu within their permissions; update prices and availability (by role, §5.4); prepare drafts; review and approve content, photos, branding and owner-selected translations; select the languages they will approve (D-51); preview the public menu; download the QR; manage members (owner). Menu import from PDF/images and the restaurant analytics dashboard come later in Phase 1. The dashboard UI is English-only in Phase 1 (Recommendation, D-28). During a pause after trial expiry the dashboard is read-only (D-04).

### 5.3 Internal admin dashboard
Menuly team: create restaurants and slugs; onboarding; menu entry; translations; photography jobs and editing; review requests; record external approvals with evidence; publish approved content; roll back; pause/resume; targeted emergency purge (D-46); trial, service, payment and rights records; audit history.

### 5.4 Roles and permissions (D-41, D-50)

| Role | Permissions | Status |
|---|---|---|
| Owner | Full restaurant access, including pricing, users, approvals and publishing approval | Confirmed |
| Manager | Manage menu, prices, availability and photos; cannot publish independently | Confirmed |
| Staff | Availability and permitted menu details only; **cannot change prices or publish**. Which "menu details" are permitted is open | Confirmed (D-41b open) |
| Menuly Admin | Restaurant setup (incl. slugs), review content and translations, execute publication **only after Owner approval**; cannot bypass owner approval; targeted emergency purge | Confirmed |
| Platform Owner | Super admin; at least two, MFA mandatory, offline recovery codes, audited recovery procedure, credentials never shared | Confirmed |
| Customer | Anonymous browsing | Confirmed |

Each user has an individual account; sensitive changes and publication are audited; authorization uses capabilities, not hard-coded role checks (D-07). Internal users must use authenticator-app 2FA (D-09). Internal role seeding and the exact capability split are open (D-41a).

## 6. Onboarding and menu-content workflow

### 6.1 Onboarding flow (thin release)
1. Menuly Admin creates the restaurant (name, slug, contact, `kind`) and invites the owner (D-06, D-02).
2. Owner sets up access and selects the languages they will personally approve (D-51).
3. The team collects the menu and enters it manually (AI-assisted extraction comes later; provider open, D-25).
4. The team prepares descriptions, dietary and allergen information, and translations (team-drafted until an AI provider is chosen; Menuly reviews all translations).
5. Photography: restaurant-supplied photos and/or an on-site shoot (agreement signed before a shoot, D-22); manual editing; previews.
6. Owner reviews and approves (in the app, or externally with evidence recorded by an employee). Menuly approves translations in the languages the owner did not select.
7. A Menuly Admin reviews the changes and publishes all approved content together (D-13, D-42).
8. The permanent QR is provided and placed.
9. The first successful publication starts the 30-day trial (D-05); expiry follows D-04.

### 6.2 Menu source ingestion
Thin release: manual entry. Later in Phase 1: PDF/image upload with AI-assisted extraction, preserving source values, with human review; nothing auto-publishes (Confirmed, handover; D-29).

### 6.3 Menu item information

| Field | Rule | Status |
|---|---|---|
| Item name, category | Required | Confirmed |
| Price | A collection of up to six display-only price entries with standard (Half, Full, Regular, Large, Plate, Single, Double) or custom labels, shown as chosen; or "price on request"; each entry needs a valid price. Definition of a valid price and when labels are required are open | Confirmed (D-14, D-43; D-43a open) |
| Tax display | Inclusive, exclusive or not specified, per restaurant | Confirmed (D-14) |
| Description, ingredients, portion | Where supplied and verified; governed (owner approval) | Confirmed (D-10) |
| Dietary classification | Veg, non-veg, egg; Jain modelling open | Partly confirmed (D-16) |
| Allergens | Three states: contains / confirmed none / not provided (never shown as "none") | Partly confirmed (D-16; list open) |
| Photo | One primary approved photo per item; placeholder for items without one is open | Confirmed (handover); D-52 open |
| Availability, visibility | Available/unavailable; hide or show as unavailable; visible/hidden | Confirmed (handover) |
| Language variants | English canonical; Kannada, Hindi, Tamil translations | Confirmed (D-53, D-17) |
| Other fields' publication rules (visibility, display mode, tax display, categories and order, featured sections, contacts, restaurant description, new items) | Classification open | Open (D-44a) |

### 6.4 No customization builders in Phase 1
No interactive selection of sugar, ice, toppings, fillings, sizes, spice levels or other variants (Confirmed, handover; D-14).

## 7. Photography and image operations

- **Paths:** restaurant-supplied images and on-site photography by the Menuly team; same review, approval and publishing workflow (Confirmed, D-66).
- **Style and output:** consistent hybrid style; one primary photo per item; originals and edited images retained (Confirmed, handover).
- **Integrity:** preserve the actual dish; no added or removed ingredients; no enlarged portions; no material changes; no synthetic images; no publication before owner approval (Confirmed).
- **Rights and payment (D-22, Confirmed as business direction):** agreement signed before a shoot (usage rights, ownership or licensing, editing permissions, permitted publication); payment status and usage-rights status recorded separately; photos may be uploaded and reviewed before payment but are not published until payment and usage-rights requirements are met; exceptions need explicit founder approval and an audit record. Restaurant ownership after payment is **business intent only**, subject to the signed agreement and counsel. **Legal gate:** counsel reviews the agreement before the first pilot photography publication. **Open:** rights requirement for restaurant-supplied photos (D-22a).
- **Storage and delivery:** originals and edited masters private; renditions released publicly only when included in a publication (D-62); WebP with JPEG fallback (Recommendation); AVIF open (D-30).
- **Phase 2:** automatic AI enhancement and background replacement (Confirmed, handover).

## 8. Public menu experience

- Branded landing page, categories, item detail (photo, name, price entries, description, ingredients, dietary labels, allergen state, portion) (Confirmed).
- Unavailable items hidden or shown as unavailable, per owner choice (Confirmed).
- Languages: manual selector; English canonical; only approved translations shown; outdated or unapproved translations fall back to English; no automatic transliteration; manually reviewed transliteration allowed; unapproved AI translations never shown (Confirmed, D-17, D-18, D-51, D-53).
- Paused restaurants: neutral paused page through the same QR (Confirmed, D-04).
- During an origin outage the last published menu is served for up to 24 hours (Confirmed, D-46).
- Search, filters and featured sections later in Phase 1; filter vocabulary (D-19) and combos/offers (D-20) open.
- Indexing (D-34), "Powered by Menuly" (D-38), rendering approach (D-32): open.
- Browse-only (Confirmed).

## 9. QR codes, URLs and analytics

- **URLs:** `{slug}.menuly.co.in` (Confirmed, D-01, D-02). Staging: `{slug}.staging.menuly.co.in`, `app.staging.menuly.co.in`, `admin.staging.menuly.co.in` with their own wildcard certificate; `staging` reserved (Confirmed, D-45). Staging main-site and QR host open (D-45a; recommendation `staging.menuly.co.in`).
- **QR:** `menuly.co.in/q/{code}`, permanent, never reassigned (Confirmed, D-03).
- **Branding:** governed: owner approval, then Menuly publish (Confirmed, D-10).
- **First-pilot analytics:** restaurant-level QR opens and menu visits only; no dish, category or language views; no cross-restaurant or advertising profiles; language usage and dish-detail browsing answered through interviews only (Confirmed, D-23).
- **Later analytics** (unique visitors, most-viewed dishes and categories, language preferences, restaurant analytics dashboard): Phase 1 goals from the handover, but the method is open (D-23 B) and needs legal review first. Recommendation: device-local first-visit flags without a persistent identifier.

## 10. Subscription and commercial model

- Revenue: setup fee, simple recurring subscription, optional photography packages priced by item count (Confirmed, handover). Prices TBD after the pilot.
- Trial: 30 days from first successful publication (D-05); expiry per D-04 (§3).
- Billing: manual records first (Recommendation); gateway and recurring billing open (D-39); photography package bands and prices TBD.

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
| Authentication | Email/password; Google login later; phone OTP not in Phase 1 without approval | Confirmed (handover); D-36 open |
| AI | Vision-capable LLM for extraction and translation drafts; provider open (bake-off recommended) | Partly confirmed (handover; D-25) |
| Compute | EC2 `t4g.small`, single-AZ, CloudFront direct origin, no ALB initially; public app subnet with Elastic IP | Partly confirmed (D-24) |
| Database hosting | RDS PostgreSQL Single-AZ, private subnet; instance class open | Partly confirmed (D-24, D-24b) |
| IaC and CI/CD | OpenTofu; GitHub Actions with OIDC | Confirmed direction (D-24) |
| WAF | Deferred during the pilot | Confirmed direction (D-24) |
| AWS operations | IAM Identity Center with MFA, no shared credentials, OIDC roles per environment (D-74); SSM Run Command deploys, no SSH, immutable ECR digests, manual production approval, separate migration job, expand/contract (D-75); ECR scanning, Dependabot, Patch Manager; GuardDuty, Inspector, Config, Cost Anomaly Detection deferred (D-76); smoke, Playwright, k6 tests (D-77); CloudWatch, incident procedures, cost tags, monthly review, Budgets (D-78); no routine EBS snapshots, rebuild from IaC and images (D-79) | Confirmed |
| Validation gates | V1 Pricing Calculator; V2 technical validation; V3 benchmark; V4 EC2 replacement incl. Elastic IP and origin HTTPS; V5 database recovery with measured RPO/RTO; V6 rollback; V7 residual risks — mandatory, **none completed**; sequencing open | Partly confirmed (D-24, D-24a) |
| Environment separation | Staging and production separated; method open (one account vs separate accounts) | Open (D-80) |
| Backups | RDS PITR; values proposed (14 days, RPO ≤ 15 min, RTO ≤ 4 h), not approved | Open (D-27) |

Details: [`03-system-architecture.md`](03-system-architecture.md), [`10-aws-infrastructure-options.md`](10-aws-infrastructure-options.md).

## 14. Domain model
Multi-tenant shared database with tenant-aware access, PostgreSQL row-level security and composite tenant keys. Governed content is stored as revisions with content hashes; approvals reference exact versions; publications freeze approved content (including approved translations) into immutable baselines; public snapshots are rendered from a baseline plus current fast-update fields. Details: [`04-domain-model.md`](04-domain-model.md), [`05-database-design.md`](05-database-design.md).

## 15. API and workflows
Contract-first REST (OpenAPI 3.1). State machines are explicit; there is no "published" state on revisions or photos: publication is recorded on the publication itself. Details: [`03-system-architecture.md`](03-system-architecture.md) and [`04-domain-model.md`](04-domain-model.md) §5.

## 16. Security, privacy and reliability

- Capability-based authorization; tenant isolation; mandatory internal 2FA; secure uploads; HTTPS everywhere; host-only `__Host-` cookies; CSRF, CORS and Host validation on the shared parent domain; rate limiting; audit logs; private originals; least-privilege IAM (Confirmed: D-01, D-07, D-09 and handover §16; mitigation details are recommendations in doc 03 §4).
- Platform Owner recovery per D-50 (Confirmed).
- Backups with tested restores; four restore drills before launch measuring actual RPO and RTO (Confirmed, D-70); targets open (D-27).
- Log retention 180 days and audit trails at least 3 years, provisional (Partly confirmed, D-49).
- Legal review (DPDP, CERT-In, privacy notices, consent, retention, processors, incident obligations) is a launch prerequisite; no compliance claims from technical controls alone (Confirmed, D-71).

## 17. Non-functional requirements
Public menu: LCP ≤ 2.5 s on a mid-range Android over throttled slow 4G, first-load JS ≤ 120 KB gzip, snapshot ≤ 60 KB gzip, fast-update propagation p95 ≤ 60 s (Confirmed via D-65); WCAG 2.1 AA; availability target 99.5% monthly in the pilot. Details: [`02-prd.md`](02-prd.md) §6.

## 18. Analytics definitions
First pilot: QR opens counted when `menuly.co.in/q/{code}` is opened (camera scans that never open the link are not counted) and menu visits per restaurant; Asia/Kolkata reporting (Recommendation); nothing more (D-23, D-03). Later definitions after D-23 (B) and legal review.

## 19. Pilot validation plan

Measurement, targets and review rules: [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md) and [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md). The original pilot questions remain, with these methods:

| Question | How it is answered in the first pilot |
|---|---|
| Do owners value a branded visual menu? Will they pay for setup, subscription and photography? | Owner interviews; conversion after trial |
| Which menu types benefit most? | Per-restaurant scorecards |
| Do customers browse item details? | **Interviews only** (D-23); no dish-view analytics |
| Which languages are actually used? | **Interviews only** (D-23); no language-preference analytics |
| Is one primary image per dish sufficient? | Owner interviews; support feedback |
| How much team time does onboarding require? | Team time log (onboarding vs recurring, D-65; photography measured separately while D-73 is open) |
| How many image-editing revisions are typical? | Photo version counts |
| Do restaurants maintain prices and availability themselves? | Fast-update events by actor |
| Which photography package structure is viable? | Time logs and owner interviews |

## 20. Development sequence
Thin-release steps T0–T15 (including T8a translations) and the later Phase 1 stages are in [`06-implementation-plan.md`](06-implementation-plan.md). Prerequisites, stage-specific decisions and launch gates are in [`12-prerequisites-and-launch-gates.md`](12-prerequisites-and-launch-gates.md). **No step is authorized to start** until the founder's separate go-ahead.

## 21. Testing and acceptance
Testing strategy: [`06-implementation-plan.md`](06-implementation-plan.md) §3. Launch gates G1–G8 (security, product correctness, observability, recovery, operations): [`12-prerequisites-and-launch-gates.md`](12-prerequisites-and-launch-gates.md) §2.

## 22. Open decisions (summary; full list in the register §2)

None of these is approved. Main items:
- **Permissions:** Staff "permitted menu details" (D-41b); internal role seeding (D-41a).
- **Trial expiry details:** pause trigger and extensions (D-04a); state after the recovery period (D-04b); lapsed paid subscriptions (D-04c).
- **Menu rules:** valid price and label rule (D-43a); field classification (D-44a); allergen list and Jain modelling (D-16); one menu per restaurant (D-15); slug length and hyphens (D-02a).
- **Photography:** restaurant-supplied photo rights (D-22a); placeholder (D-52); preview delivery (D-21); AVIF (D-30); work assignment (D-40).
- **Infrastructure:** gate sequencing (D-24a); remaining details (D-24b); environment separation (D-80); staging main/QR host (D-45a); backup targets (D-27).
- **Operations:** out-of-hours emergency contact (D-47); Google Workspace plan (D-48); Sentry (D-26); final retention (D-49); ON-4 scope (D-73).
- **Product:** template and fonts (D-37); rendering (D-32); notifications (D-35); owner login OTP (D-36); dashboard language (D-28); main website (D-54); filters (D-19); combos (D-20); AI provider (D-25); churn retention (D-31); brand and legal name (D-33); indexing (D-34); "Powered by" (D-38); billing (D-39); later analytics (D-23 B).
- **Legal gates:** legal review (D-71); photography agreement (D-22); retention (D-49, D-31); legal name (D-33).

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

Menuly is a multi-tenant SaaS with a managed content service, launching in Bengaluru with a 5–10 restaurant pilot. Each restaurant gets a branded, browse-only menu at `{slug}.menuly.co.in`, reached through one permanent QR (`menuly.co.in/q/{code}`), in English, Kannada, Hindi and Tamil. The Menuly team onboards restaurants, enters menus, prepares translations and photographs (restaurant-supplied or shot on site, edited manually, real food only). Owners approve governed content; Menuly approves translations in languages the owner did not select; only Menuly publishes, only after Owner approval, as immutable versioned snapshots. Owners and Managers update prices and availability directly through fast updates; Staff update availability only (other permitted details open). The 30-day trial starts at the first successful publication; after it the menu pauses behind a neutral page, the dashboard becomes read-only and data is kept for a 30-day recovery period. The stack is a Go modular monolith, React + TypeScript, PostgreSQL, S3 and CloudFront in AWS Mumbai; the infrastructure direction (EC2 `t4g.small`, RDS Single-AZ, OpenTofu) is confirmed but its validation gates are not completed. Legal review is a launch prerequisite. Check the decision register before acting on anything, and do not start implementation without the founder's go-ahead.

---

## Changelog

| Date | Change |
|---|---|
| 2026-12-10 | Original founder handover "Menu Content Studio — Product & Engineering Handover" added to the repository. |
| 2026-12-10 | Repository note added: decision register takes precedence; 7-day trial superseded by 30 days. |
| 2026-12-10 | Rewritten as the current project overview after the founder's second consolidated response and corrections. Original archived verbatim in `archive/00-handover-original.md`. |

**Main changes from the original handover** (history kept in the archive and in register §3):
- Name: "Menu Content Studio" → working name "Menuly"; parent domain `menuly.co.in` decided.
- Trial: 7 days → 30 days from first successful publication, plus the D-04 expiry policy.
- Translations: owner approves only the languages they select; Menuly approves the rest; English canonical with fallback.
- Branding: owner-managed → governed (owner approval, Menuly publish).
- Publishing: owner approval → separate explicit publish by Menuly after Owner approval.
- Roles: TBD → D-41 permission model; Platform Owner recovery D-50.
- Photo ownership after payment: confirmed statement → business intent subject to agreement and counsel.
- Analytics: full list in Phase 1 → first pilot limited to QR opens and menu visits; other analytics after legal review.
- Development sequence: Stages 0–6 → thin-release steps T0–T15.
- Open TBD list: largely resolved; remaining items in §22 and the register.
