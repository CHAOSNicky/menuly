# Menuly — Project Overview and Handover (Current State)

**Last updated:** 2026-12-13, after the founder's **R30 answers**: pilot restaurants get the standard 30-day trial from their first publication, then the automatic pause unless subscribed (D-93); no usage-rights record for Menuly-shot photos in the pilot (D-22); a personal AWS account named Menuly (D-98); onboarding starts when the application is finished. T1 progress: AWS account created (activation pending), domain registered, ruleset on `main` and the work merged, Workspace addresses created. Open: the region (the founder plans Hyderabad, D-59 says Mumbai, Q-R30-1). Earlier: R29 (D-96 to D-98), D-95 confirmed in R28.
**Purpose:** the current project overview and handover for anyone (person or Claude session) joining the project. It replaces the original founder handover as the starting point.
**Authority:** [`07-decision-register.md`](07-decision-register.md) is the authoritative source for decision status. If this overview and the register ever differ, the register wins and this document must be corrected.
**History:** the original founder handover ("Menu Content Studio — Product & Engineering Handover") is preserved verbatim in [`archive/00-handover-original.md`](archive/00-handover-original.md). What changed since then is listed in the changelog at the end and in the register §3. [`01-discovery-review.md`](01-discovery-review.md) is kept as a historical review.
**Implementation status:** T2 (repository and CI skeleton) was authorized by the founder on 2026-12-10, together with preparation work, and is **completed** (commit `66edcfa`; the health endpoints, static error pages and private-key scan were added under the same authorization in `590490d`). **T3 (infrastructure baseline) was authorized by the founder on 2026-12-11 (R23)**, paused for the documentation review (R24), resumed (R26) and **rescoped by R27 to the single production environment of D-95** (one EC2 instance with Caddy, the API, the worker and PostgreSQL; one S3 bucket; no staging; doc 10). **T3 cannot provision anything yet:** it depends on T1, and the AWS account (P7) and the `menuly.co.in` domain in Route 53 (P8) are founder actions not yet started; the deploy workflow also needs the protected GitHub `production` environment of P9. The infrastructure code is in [`../infra/`](../infra/), written and checked without AWS; nothing is applied or provisioned. **Not authorized:** T1 is the founder's own actions; the pilot launch (T15), application feature development (T4 onward) and every later step each need a separate go-ahead.

**Status labels used here** (matching the register):
- **Confirmed** — explicitly confirmed by the founder (in the original handover or later).
- **Partly confirmed** — the confirmed part is stated; the rest is open.
- **Open** — not decided. Any option shown is a recommendation or the founder's not-yet-approved selection.
- **Delegated** — decided by Claude under an explicit founder delegation; a working decision until the founder confirms or changes it (no decision has this status since R28; D-95 had it from R27 to R28).
- **Recommendation** — a proposal by the planning team; never a decision.

---

## 0. Start here (state on 2026-12-13, R30)

**Where things stand**
- **Repository:** `CHAOSNicky/menuly` is **public** (D-97): never commit a secret, private key, personal contact detail, `.env` or `dev/seaweedfs/s3.json`. `main` holds all work (PR #1 and #3 merged, R30) and is protected by the ruleset `main` (pull request, the four CI checks, no force push, no deletion). Work continues on `claude/awesome-sagan-zkbsm5` and reaches `main` by pull request. **To do by the founder:** make `main` the default branch (GitHub settings; this session cannot change it).
- **Done:** T0, T2, T3 code (checked without AWS). R29 and R30 answers recorded (register §2.4).
- **T1 progress (R30, reported by the founder; evidence not yet checked):** AWS account created, activation pending (up to 24 h); `menuly.co.in` registered, not yet in Route 53; Workspace addresses `alerts@`, `admin@`, `nicky@`, `support@` created.
- **Decided:** every founder decision; D-95 infrastructure (estimate ≈ 20.8 USD ≈ ₹2,450/month for 15 restaurants); pilot of 10–15 restaurants on the standard trial (D-93); legal work before scaling (D-96).
- **Not done:** the rest of P7 (root MFA, Identity Center, billing settings), P8 (hosted zone and name servers), P9 (`production` environment, default branch), V1, the first `tofu apply`, T4–T15, gates V1–V7 and G1, G3–G8.

**Next steps, in order**
1. Founder answers Q-R30-1 (region).
2. Founder sets `main` as the default branch and creates the `production` environment (doc 12 P9).
3. After AWS activation: founder finishes P7 and sends the evidence.
4. Founder finishes P8: copy the Workspace DNS records into a new Route 53 hosted zone, then switch the name servers; sends the evidence.
5. V1: the estimate in the AWS Pricing Calculator for the confirmed region, exports in `prep/v1-evidence/r29-inputs/`, accepted by the founder.
6. New session: first `tofu apply` by the founder (`infra/README.md` "First apply"), then the GitHub variables and the cost-allocation tags.
7. Founder authorizes T4 onward; build T4 → T13; T14 rehearsal (V2–V6); T15 launch gates (V7, Savings Plan); then onboarding starts.

**Open questions for the founder (register §2.4)**
1. Q-R30-1: Hyderabad (`ap-south-2`) or Mumbai (`ap-south-1`, D-59)? The code and the estimate use Mumbai.
2. The subscription price, if a pilot restaurant is to stay live after its day 30.
3. T4 authorization (recommended after the first apply).

**When to start a new session:** start a new session for the first `tofu apply` once P7, P8, P9 and V1 are done and checked; start another for T4 once the founder authorizes it. Each new session starts from this section and the register.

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
| Pilot | 10–15 restaurants in Bengaluru (R29; was 5–10); thin end-to-end release first | Confirmed | handover; D-29 (amended R29) |
| Pricing | To be decided after pilot validation; never hard-coded | Confirmed | handover |
| Trial | 30 days from the first successful menu publication; never restarted | Confirmed | D-05 |
| Trial expiry | Menu paused **automatically at day 30, always, no extensions**; same QR shows a neutral paused page; dashboard read-only; data and photos kept; 30-day recovery period; reactivation without rebuilding; after the recovery period the menu stays paused and restaurant users lose dashboard access (Menuly Admin can reactivate); deletion per separate policy | Confirmed (D-04b amended R25) | D-04 |
| Pilot terms | The standard trial: ₹0 for 30 days from each restaurant's first publication, then the automatic pause unless a subscription is recorded (R29, R30); no separate pilot subscription | Confirmed (amended R30) | D-93 |
| `churned` status | Set only manually by a Menuly Admin, with a reason; behaves like paused after recovery; Admin can reactivate | Confirmed (R25) | D-31 |
| Paid subscription lapse | 7-day grace with the menu live and notices to the owner, then the same pause flow | Confirmed | D-04 |
| Billing | Payments and subscription status recorded manually; gateway and recurring billing after pricing and terms | Confirmed | D-39 |
| Subscription | One simple plan initially; setup fee and optional photography packages | Confirmed | handover |
| Photography | Restaurant-supplied and Menuly-captured; manual editing; real food only; owner approval before publication | Confirmed | handover; D-66 |
| Photo rights and payment | No written agreement in the pilot (R29); payment and usage-rights status recorded separately; no publication until both satisfied; founder-approved exceptions only; restaurant-supplied photos need a rights confirmation with evidence; agreement and counsel review before scaling | Confirmed (amended by D-96, R29); no usage-rights record for Menuly-shot photos in the pilot (R30) | D-22, D-96 |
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
| Technology | Go modular monolith, React + TypeScript, PostgreSQL, S3, AWS Mumbai, Redis only on need, monorepo; CloudFront is not used in phase 1 (D-95) | Confirmed (CloudFront amended by D-95) | D-57–D-61, D-95 |
| Infrastructure (R27, R28) | **Below ₹4,000/month in total** (estimate ≈ ₹2,450 for 15 restaurants, R29). Production only, no staging. One EC2 `t4g.small` with Elastic IP running Caddy (Let's Encrypt HTTPS, static files), the Go API and worker (systemd) and PostgreSQL 17; one private S3 bucket; hourly database dumps and daily snapshots (RPO ≤ 1 h, RTO ≤ 4 h); deploys of release packages through SSM Run Command with a few seconds of downtime; downtime accepted; uptime Lambda, 3 alarms, on-instance checks; logs in journald plus 180 days in S3; OpenTofu, GitHub OIDC; EC2 Savings Plan at launch. Gates: V1 reopened, V2–V7 not completed (run in a pre-launch rehearsal) | **Confirmed** (R27 delegation, confirmed R28) | D-95 (supersedes D-24, D-24a, D-24b, D-24c, D-75a, D-79, D-80, D-81, D-82, D-86, D-90, D-91, most of D-92) |
| Earlier cost rounds (R19, R22) | RDS `db.t4g.micro`, CloudWatch Logs with daily export, 12 alarms (D-91); ₹6,000 target with staging on demand, RDS reservation and the Lambda uptime check (D-92) | Superseded by D-95, except the uptime check, the EC2 Savings Plan, the page-weight budget and the absence of a custom dashboard | D-91, D-92 |
| Kept from earlier rounds | Lambda uptime check every 5 min (D-92 item 2); public-menu page-weight budget ≤ 300 KB first load (D-92 item 6); `/health/live` and `/health/ready` (D-84); static error pages, now served by Caddy (D-85); private keys never in the repository (D-87); D-83 photo-batch and API p95 targets | Confirmed (amended by D-95 where noted) | D-83–D-85, D-87, D-92 |
| Origin resilience (R6, R7, R14) | ECS tasks, 30 s deploy and replacement limits, readiness-gated replacement, Secrets Manager origin certificate, menu fallback in S3 with CloudFront failover, QR fallback page (D-81, D-82, D-86, D-24c, D-75a, D-90) | Superseded by D-95 (R27): downtime accepted, no fallback | D-81–D-87, D-90 |

## 4. Target customers and pilot

- **Geography:** Bengaluru. **Segments:** all restaurant types. (Confirmed, handover.)
- **Pilot:** 10–15 restaurants (R29), onboarded by the Menuly team (D-06). Accounts are created only by the internal team during the pilot.
- **Pilot validation:** what the pilot must show, its must-pass criteria and improvement metrics are in [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md) (Confirmed, D-65, including the criteria added later: PB-9, PB-10, PH-1–PH-4 must-pass; PH-5–PH-10, RV-8 improvement metrics). The final review happens only after every restaurant has been live for at least four weeks from its own first publication.
- **Do not assume** pilot success or a conversion rate.

## 5. Users, applications and roles

### 5.1 Public menu
Restaurant subdomain; branding (two templates in the thin release); categories and item details; offers section with display-only offers (D-20); manual language selector (English, Kannada, Hindi, Tamil) in the thin release (D-53); works in a mobile browser without an app; no ordering or payment; neutral paused page when a restaurant is paused (D-04). Search, filters and other featured sections are Phase 1 but come after the pilot validates the core workflow (D-29). Customers have no accounts.

### 5.2 Restaurant dashboard
Owners and authorized staff: view and maintain the menu within their permissions; update prices and availability (by role, §5.4); prepare drafts; review and approve content, photos, branding and owner-selected translations; select the languages they will approve (D-51); preview the public menu; download the QR; manage members (owner). Menu import from PDF/images and the restaurant analytics dashboard come later in Phase 1. The dashboard UI is available in English and Kannada before the pilot; each user chooses (Confirmed, D-28). During a pause the dashboard is read-only (D-04).

### 5.3 Internal admin dashboard
Menuly team: create restaurants and slugs; onboarding; menu entry; translations; photography jobs and editing; review requests; record external approvals with evidence; publish approved content; roll back; reactivate paused menus; emergency corrections by fast update or publication (no purge, D-46 amended by D-95); trial, service, payment and rights records (manual, D-39); assignee fields and queues (D-40); audit history. English and Kannada UI (D-28).

### 5.4 Roles and permissions (D-41, D-41a, D-50)

| Role | Permissions | Status |
|---|---|---|
| Owner | Full restaurant access, including pricing, users, approvals and publishing approval | Confirmed |
| Manager | Manage menu, prices, availability and photos; cannot publish or approve | Confirmed |
| Staff | Update availability (and the unavailable display rule) and prices; cannot publish, approve or edit governed content | Confirmed (D-41 amended in R5) |
| Menuly Admin | Restaurant setup (incl. slugs), review content and translations, record external approvals, execute publication **only after Owner approval**; cannot bypass owner approval; emergency corrections by fast update or publication (no purge since D-95); reactivate paused menus | Confirmed |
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
| Allergens | FSSAI groups (cereals containing gluten, crustaceans, milk, eggs, fish, peanuts, tree nuts, soybeans, sulphites ≥ 10 mg/kg); three states: contains / confirmed none / not provided (never shown as "none"); counsel check before scaling (D-96, R29) | Confirmed (D-16) |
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
- **Rights and payment (D-22, Confirmed as business direction; amended by D-96, R29: no written agreement and no counsel review in the pilot, both before scaling):** agreement signed before a shoot (usage rights, ownership or licensing, editing permissions, permitted publication); payment status and usage-rights status recorded separately; photos may be uploaded and reviewed before payment but are not published until payment and usage-rights requirements are met; exceptions need explicit founder approval and an audit record. Restaurant ownership after payment is **business intent only**, subject to the signed agreement and counsel. **Legal gate:** counsel reviews the agreement before the first pilot photography publication. Restaurant-supplied photos need the restaurant's recorded rights confirmation with evidence (e.g. accepted onboarding terms); no payment gate unless editing is a paid service (Confirmed, D-22).
- **Storage and delivery:** originals and edited masters private; renditions released publicly only when included in a publication (D-62); WebP with JPEG fallback; AVIF only by a later founder decision (Confirmed, D-30).
- **Previews and assignment:** previews in the dashboard plus expiring signed links (D-21); photography jobs carry an assignee; Photographers see only their assigned jobs (D-40, D-41a).
- **Phase 2:** automatic AI enhancement and background replacement (Confirmed, handover).

## 8. Public menu experience

- Branded landing page, categories, item detail (photo, name, price entries, description, ingredients, dietary labels, allergen state, portion) (Confirmed).
- Unavailable items hidden or shown as unavailable, per owner choice (Confirmed).
- Languages: manual selector; English canonical; only approved translations shown; outdated or unapproved translations fall back to English; no automatic transliteration; manually reviewed transliteration allowed; unapproved AI translations never shown (Confirmed, D-17, D-18, D-51, D-53).
- Paused restaurants: neutral paused page through the same QR (Confirmed, D-04).
- No stale-menu fallback: while the instance is down the menu is unavailable (D-46 amended and D-86 superseded by D-95, R27). Corrections reach visitors within a minute (browser cache ≤ 30 s, no purge).
- Offers section with display-only discounts in the thin release (Confirmed, D-20).
- Search, filters and other featured sections later in Phase 1; filters use a platform-maintained vocabulary (Confirmed, D-19).
- Indexable by default with a per-restaurant setting; paused or unpublished menus never indexed (Confirmed, D-34). Small "Powered by Menuly" footer mark (Confirmed, D-38). Single-page app with a pre-rendered fallback (Confirmed, D-32). Main website: static placeholder (Confirmed, D-54).
- Browse-only (Confirmed).

## 9. QR codes, URLs and analytics

- **URLs:** `{slug}.menuly.co.in` (Confirmed, D-01, D-02). There are no staging hostnames (D-45 superseded by D-95, R27); `staging` stays a reserved slug.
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
| Storage and delivery | One private S3 bucket; no CDN in phase 1 (Caddy on the instance serves files and photos) | D-58 amended by D-95 (R27, confirmed R28) |
| Region | AWS Mumbai `ap-south-1`; the founder plans Hyderabad `ap-south-2` (R30, open question Q-R30-1) | Confirmed (D-59); change open |
| Cache | Redis only on demonstrated need | Confirmed (D-60) |
| Repository | Monorepo | Confirmed (D-61) |
| Local object storage | SeaweedFS for local development and integration tests; production in AWS uses real S3 | Confirmed (D-88) |
| Authentication | Email/password in Phase 1; optional TOTP for Owners (R25); mandatory TOTP for internal users (D-09); Google login later; phone OTP revisited after the pilot | Confirmed (handover; D-36 amended R25) |
| AI | Vision-capable LLM for extraction and translation drafts; provider chosen by a bake-off on real menus; team drafts until then | Confirmed (handover; D-25) |
| Cost | Total AWS bill below ₹4,000/month including GST (estimate ≈ 20.8 USD ≈ ₹2,450 for 15 restaurants, R29); AWS Budgets 33 USD with alerts | Confirmed (D-95, R28; budget kept R29) |
| Environments | Production only; local development and CI; pre-launch rehearsal for V2–V6 | Confirmed (D-95, R28) |
| Compute | One EC2 `t4g.small` (Amazon Linux 2023 arm64), single AZ, Elastic IP, no load balancer; Caddy (Let's Encrypt, on-demand TLS for restaurant hosts), API and worker as systemd services; `t4g.medium` upgrade path | Confirmed (D-95, R28) |
| Database hosting | PostgreSQL 17 on the same instance, Unix socket only | Confirmed (D-95, R28) |
| Secrets | SSM Parameter Store (`SecureString`, AWS-managed key); TLS keys kept by Caddy on the instance | Confirmed (D-95, R28); D-87 |
| IaC and CI/CD | OpenTofu; GitHub Actions with OIDC; release packages in S3; deploy through SSM Run Command with the founder's approval | D-74, D-75 (amended by D-95) |
| WAF | Deferred | D-95 |
| AWS operations | IAM Identity Center with MFA, no shared credentials (D-74); no SSH; Dependabot, `govulncheck`, `dnf-automatic` (D-76 amended); smoke tests after deploys, Playwright in CI, k6 in the rehearsal (D-77 amended); 3 CloudWatch alarms, on-instance checks, Budgets, cost tags (D-78 amended) | Confirmed; amended by D-95 |
| Validation gates | V1 Pricing Calculator (reopened for D-95); V2 technical validation; V3 benchmark; V4 recovery and rebuild; V5 database restore with measured RPO/RTO; V6 deploy and rollback; V7 residual risks — all before the pilot launch, V2–V6 in the pre-launch rehearsal | Not completed (register §2.1) |
| Backups | Hourly `pg_dump` to S3 (14 days), daily EBS snapshots (7); RPO ≤ 1 h, RTO ≤ 4 h | D-27 amended by D-95 |

Details: [`03-system-architecture.md`](03-system-architecture.md), [`10-aws-infrastructure-options.md`](10-aws-infrastructure-options.md).

## 14. Domain model
Multi-tenant shared database with tenant-aware access, PostgreSQL row-level security and composite tenant keys. Governed content is stored as revisions with content hashes; approvals reference exact versions; publications freeze approved content (including approved translations) into immutable baselines; public snapshots are rendered from a baseline plus current fast-update fields. Details: [`04-domain-model.md`](04-domain-model.md), [`05-database-design.md`](05-database-design.md).

## 15. API and workflows
Contract-first REST (OpenAPI 3.1). State machines are explicit; there is no "published" state on revisions or photos: publication is recorded on the publication itself. Details: [`03-system-architecture.md`](03-system-architecture.md) and [`04-domain-model.md`](04-domain-model.md) §5.

## 16. Security, privacy and reliability

- Capability-based authorization; tenant isolation; mandatory internal 2FA; secure uploads; HTTPS everywhere; host-only `__Host-` cookies; CSRF, CORS and Host validation on the shared parent domain; rate limiting; audit logs; private originals; least-privilege IAM (Confirmed: D-01, D-07, D-09 and handover §16; mitigation details are recommendations in doc 03 §4).
- Platform Owner recovery per D-50 (Confirmed).
- Backups with tested restores; four restore drills before launch measuring actual RPO and RTO against the D-27 targets (Confirmed, D-70, D-27).
- Log retention 180 days and audit trails at least 3 years as working values; final values after counsel, before scaling (D-96) (Confirmed as working values, D-49). Restaurant data kept until a counsel-approved policy exists; export on request (Confirmed, D-31).
- Error tracking: application logs only; no Sentry in the pilot (Confirmed, D-26, R29). Out-of-hours emergency contact: the founder by phone; alarm emails to a dedicated alert address with high-priority push on the founder's phone, tested before launch (Confirmed, D-47; alarm delivery R25; addresses `alerts@menuly.co.in` and, for Let's Encrypt, `admin@menuly.co.in`, R29).
- Legal review (DPDP, CERT-In, privacy notices, consent, retention, processors, incident obligations) is done **before Menuly scales beyond the 10–15 restaurant pilot**, not before the pilot launch (D-71 amended by D-96, R29). The laws apply regardless of size; the technical controls stay; no compliance claims (guardrail 12).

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

No founder decision is open except the four R29 questions; what remains is those questions, gates and verifications, none completed:
- **Open questions (R30, register §2.4):** Q-R30-1 region (Hyderabad or Mumbai); the subscription price if a pilot restaurant is to stay live after day 30; the T4 authorization.
- **Founder actions (T1):** P7 AWS account (created, activation pending, R30), P8 domain (registered, not yet in Route 53), P9 GitHub settings (ruleset active and work merged; default branch and `production` environment to do), P10 Workspace (addresses created, R30).
- **Validation gates (D-95):** V1 Pricing Calculator for the D-95 configuration (**reopened**; it passed in R20 for the superseded one); V2 technical validation; V3 benchmark with PostgreSQL on the instance; V4 recovery and rebuild; V5 database restore with measured RPO/RTO; V6 deploy and rollback; V7 residual risks (the QR-6 risk accepted in R29; the full sign-off open). V2–V6 run in the pre-launch rehearsal.
- **Deferred until scaling (D-96, R29):** legal review (D-71); photography agreement and its review (D-22); FSSAI allergen list and disclaimer check (D-16); final retention values (D-49, D-31); legal entity name (D-33); later analytics only after legal review (D-23 B).
- **Verifications:** Google Workspace plan and price (D-48); Caddy certificate issuance and renewal, PostgreSQL 17 packaging and `t4g.small` memory (D-95, in V2/V3).
- **Required T4 change:** the API's graceful-shutdown deadline from 20 s to 10 s (doc 06 T4).
- **Inputs from the founder:** screenshots of the two pre-pilot template designs (D-37).

Consequences to keep in view: a pilot restaurant pauses automatically at day 30 unless a subscription is recorded, so a subscription price is needed before then for any restaurant that should stay live (D-93 amended R30); Kannada dashboards add UI-string translation work to every dashboard step (D-28); offers add a scheduled re-render job and an offers section to the thin release (D-20).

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

Menuly is a multi-tenant SaaS with a managed content service, launching in Bengaluru with a 10–15 restaurant pilot. Each restaurant gets a branded, browse-only menu at `{slug}.menuly.co.in`, reached through one permanent QR (`menuly.co.in/q/{code}`), in English, Kannada, Hindi and Tamil. The Menuly team onboards restaurants, enters menus, prepares translations and photographs (restaurant-supplied or shot on site, edited manually, real food only). Owners approve governed content; Menuly approves translations in languages the owner did not select; only Menuly publishes, only after Owner approval, as immutable versioned snapshots. Owners, Managers and Staff update prices and availability directly through fast updates; internal Photographer and Support roles have narrow scopes. Display-only offers, two templates and English/Kannada dashboards are in the thin release. The 30-day trial starts at the first successful publication; at day 30 the menu pauses automatically behind a neutral page (no extensions), the dashboard becomes read-only and data is kept; after a 30-day recovery period restaurant users lose dashboard access while data is still kept and a Menuly Admin can reactivate; lapsed paid subscriptions get 7 days' grace. Pilot restaurants get the standard trial: ₹0 for 30 days from their first publication, then the automatic pause unless subscribed (D-93, R30). The stack is a Go modular monolith, React + TypeScript, PostgreSQL and S3 in AWS Mumbai; the infrastructure (D-95, confirmed R28) is one EC2 `t4g.small` running Caddy, the API, the worker and PostgreSQL, with one S3 bucket, OpenTofu, SSM Parameter Store and no staging, below ₹4,000 a month; validation gate V1 is reopened for it and V2–V7 are not completed. Start with §0. Legal work is deferred until Menuly scales beyond the pilot (D-96); no compliance claims. Check the decision register before acting on anything, and do not start implementation without the founder's go-ahead.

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
| 2026-12-11 | Founder's R27 instruction: total AWS cost below ₹4,000/month, no staging, cut everything not needed, downtime and very low latency not concerns, decide without asking. Recorded as **D-95 (confirmed R28)**: production only; one EC2 `t4g.small` with Caddy, API, worker and PostgreSQL; one S3 bucket; no RDS, ECS, ECR, CloudFront, Secrets Manager or CloudWatch Logs; hourly dumps (RPO ≤ 1 h); estimate ≈ ₹2,180/month. Supersedes or amends D-24 and the decisions built on it (register §1, §3). Doc 10 rewritten (old version archived); the infrastructure code rewritten; V1 reopened; V2–V6 move to a pre-launch rehearsal. Nothing applied or provisioned. |
| 2026-12-12 | Founder confirmed D-95 (R28): status Delegated → Confirmed in the register and all documents; ADR-012 marked founder-confirmed. §0 "Start here" added with the state, next steps and the open questions for the next session. No gate completed; nothing provisioned. |
| 2026-12-12 | Founder's R29 answers recorded: repository public and `main` created (D-97); pilot of 10–15 restaurants (D-29); pilot terms ₹0 for 30 days (D-93); no legal review, photography agreement or company for the pilot, legal work before scaling (D-96); `alerts@` and `admin@` addresses (D-47); application logs only (D-26); Workspace 2 seats (D-48); second Platform Owner named (D-50); QR-6 risk accepted; tags `project` and `environment` and no DNSSEC (D-98, code updated); estimate ≈ ₹2,450 for 15 restaurants; stale CDN, purge and staging text removed from docs 00, 02, 11 and 12. Open: Q-R29-1 to Q-R29-4. Nothing provisioned. |
| 2026-12-13 | Founder's R30 answers recorded: the standard trial for pilot restaurants (D-93 amended); no usage-rights record for Menuly-shot photos (D-22); personal AWS account named Menuly (D-98); onboarding after the application is finished; T1 progress (account created, domain registered, ruleset active, work merged, Workspace addresses). Hyderabad region raised as Q-R30-1 (D-59 unchanged). Nothing provisioned. |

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
- Open TBD list: resolved; the legal entity name is deferred until scaling (D-96, R29), the pilot terms are set (D-93, R29); four R29 questions and the remaining gates in §0, §22 and the register.
