# Menuly — Project Overview and Handover

**Last updated:** 2026-12-22.
**Purpose:** the starting point for anyone (person or Claude session) joining the project.
**Authority:** [`07-decision-register.md`](07-decision-register.md) is authoritative for decision status. If this overview and the register differ, the register wins and this document is corrected.

**Status labels:** **Confirmed** (the founder confirmed it) · **Partly confirmed** · **Deferred** (moved to a later stage) · **Open** · **Recommendation** (a proposal, never a decision).

---

## 0. Start here (state on 2026-12-22)

**Where things stand**
- **Repository:** `CHAOSNicky/menuly` is **public** (D-97): never commit a secret, private key, personal contact detail, `.env` or `dev/seaweedfs/s3.json`. `main` is the default branch, protected by the ruleset `main` (pull request, the four CI checks of D-97, no force push, no deletion); the founder has also added the `security.yml` checks `zizmor`, `pnpm audit` and `Checkov` (doc 13 §3.9 item 6), and Actions requires every action to be pinned to a full-length commit SHA (doc 13 §3.9 item 5). Each cloud session works on the branch it is given; work reaches `main` by a pull request the founder merges.
- **Done:** T0 (documents, P1 approved), T2 (repository and CI skeleton), T3 (OpenTofu stacks, instance files, *Release* and *Deploy* workflows, runbook [`../infra/README.md`](../infra/README.md)), provisioned on 2026-12-14 by the founder: both stacks match the code (`tofu plan` shows no changes); the instance's first boot completed (PostgreSQL 17, swap, automatic updates); DNS, the SES identity, alarms, the budget and the uptime check are in place; the SNS subscription is confirmed; the GitHub variables `AWS_ACCOUNT_ID` and `MENULY_INSTANCE_ID` are set. Development tooling (doc 13 §3): [`../CLAUDE.md`](../CLAUDE.md), [`../REVIEW.md`](../REVIEW.md), `.claude/` (rules, subagents `security-reviewer` and `spec-reviewer`, skills `/start` and `/handoff`, hooks and permissions), `.mcp.json` (Chrome DevTools MCP), gitleaks and knip in CI, `security.yml`, and the setup script of the cloud environment `menuly`.
- **T4 completed in code** (platform core: config, JSON logging with redaction, error handling, River jobs and `menuly worker`, the `audit_logs` event registry, database roles, RLS helpers and `pg_ident.conf` mappings, `restaurants.kind`, `release.deployed`, `GET /internal/tls/allowed`, 10 s graceful shutdown). Plan, exit-check evidence and handoff: [`plans/T4-platform-core.md`](plans/T4-platform-core.md). CI is green on `main`.
- **T5 completed in code** (identity, 2FA and capability authorization: login and logout, `__Host-` session cookies per app, CSRF, Host validation per route group, password reset, invitations, internal TOTP with recovery codes and optional TOTP for restaurant users, Owner protection, Platform Owner recovery and break-glass, roles and capabilities per D-41, D-41a and D-101, `@menuly/i18n` with English and Kannada and a per-user UI language, the `@menuly/auth-ui` screens, Playwright journeys with axe in `browser.yml`; the API opens only `app_tenant` and `app_public`; the Caddy access log drops the query string and the client IP; the worker and the migration step read their own env files). Plan, exit-check evidence, review findings and handoff: [`plans/T5-identity-2fa-capabilities.md`](plans/T5-identity-2fa-capabilities.md). Merged to `main` with pull request #18 and deployed (below).
- **T6 completed in code** (tenancy and admin shell: the Menuly team creates restaurants with `kind`, slug, contacts, assignee and an optional Owner invitation; slug change with a permanent redirect, no reuse and the reserved-word check enforced in the database; the Owner accepts, and the Owner or a Manager invites Managers and Staff; the team manages a restaurant's members and the internal team (D-101 (e)); contacts edited by the team, the Owner and Managers (D-105); restaurant writes run in a transaction scoped to the restaurant; the loopback `GET /internal/host-check` behind Caddy's `forward_auth` answers `200` for a current slug and `301` for a retired one; the D-75 contract step removes the `menuly → app_platform` mapping and `menuly.env`; `@menuly/dashboard-shell` gives both dashboards one shell, in English and Kannada). Plan, exit-check evidence, review findings and handoff: [`plans/T6-tenancy-admin-shell.md`](plans/T6-tenancy-admin-shell.md). Merged to `main` with pull request #19.
- **Known limits accepted for T6:** after the T6 deploy, production cannot switch back to the T4 release (its API opens `app_platform`); the T5 release or later is the rollback target (doc 10). When the host check answers 503 (database down), Caddy may pass the API's problem body to the visitor instead of `menu-unavailable.html` (checked in the T14 rehearsal). `dev/Caddyfile` answers a current slug with a one-line page until T12; the display name is edited from T10 (D-105).
- **T7 completed in code** (catalog and fast-update fields: one menu per restaurant created by the first write, categories, items with price entries (1 to 6, amount above ₹0, the label rule with standard and custom labels), price on request, tax display and the restaurant-wide unavailable default (D-107), availability with the unavailable display rule, item and category visibility (D-106), item content as draft revisions with a content hash, dietary class with Jain-friendly and Vegan, the three allergen states with the FSSAI list; the quick availability and price screen for Staff; `@menuly/menu-editor` in both dashboards, in English and Kannada). Plan, exit-check evidence, review findings and handoff: [`plans/T7-catalog-fast-update.md`](plans/T7-catalog-fast-update.md). Merged to `main` with pull request #25 and deployed (below).
- **T8 completed in code** (governed content and approvals: "Save Changes & Approve" and "Save as Draft" for Owners and Managers, submit for approval, review requests with an assignee and a decision per item, external approvals with evidence, approval on the restaurant's behalf with evidence (D-101 (f)), the Platform Owner's own edit (D-109), offers as governed content, the review emails, the review queue and request builder in the admin dashboard, `@menuly/approvals` in both dashboards, in English and Kannada; the database checks that an item's approved revision is an approved revision of that item; after login a visitor returns to the page they asked for). Approval never publishes (D-13). Plan, exit-check evidence, review findings and handoff: [`plans/T8-governed-content-approvals.md`](plans/T8-governed-content-approvals.md). Merged to `main` with pull requests #26 and #27 and deployed (below).
- **T8a built and reviewed** (translations into Kannada, Hindi and Tamil: the Owner or a Manager selects the languages the restaurant approves; the team drafts, checks and approves or sends translations for approval; an English text change marks a translation outdated; review emails; the platform's fixed words; the Languages screen, the translation sheet and translation review in the dashboards, in English and Kannada; migration 00014). Nothing publishes. Plan, exit-check evidence, review findings, open questions and handoff: [`plans/T8a-translations.md`](plans/T8a-translations.md). Not yet merged or deployed; CI runs on its pull request.
- **Known limits of T8:** a review request that cannot be sent does not name the item that stops it; the review screens do not show the read-only state of a paused restaurant until T11.
- **Known limits accepted for T7:** item archive, move and reorder have an API and no screen; the settings screen is reached from the home page only.
- **Known limits accepted for T5:** a Manager can tell from the member list that an invited email belongs to a Menuly team member or a disabled account (F1, doc 03 §12); `internal.restaurant_accessed` may be recorded again after an API restart (the set is in memory); whether access logs without visitor IPs meet the CERT-In log rule is a counsel question before scaling (D-96).
- **Production runs the T8 release** `9facad1` (merge of pull request #27; _Release_ and _Deploy_ succeeded on 2026-12-21). The T4 release `a949864` (deployed 2026-12-14) applied migrations 1–3 and River's schema on PostgreSQL 17 through the peer mappings, `release.deployed` in the deploy log, `menuly-api`, `menuly-worker` and the timers enabled, Let's Encrypt certificates for the apex, `app.` and `admin.`, and the smoke test passing (`app.` and `admin.` answer 200). In place: the GitHub OIDC trust names the owner and repository with their IDs (`repo:CHAOSNicky@141477215/menuly@1491207846:…`, the subject GitHub sends); `menuly-db-setup` and user data install `postgresql17-contrib` (`citext`); `app.` and `admin.` use `tls force_automate` (the on-demand wildcard `*.menuly.co.in` covers them); the smoke test retries for about two minutes; the uptime function package is reproducible (`-buildvcs=false`); the provider lock files carry the checksums for every platform. Still for the T14 rehearsal: an on-demand certificate through Caddy's `ask` call for a restaurant host, and the instance side of the D-75 contract step (doc 06 row T14).
- **T1 in progress (founder):** standalone AWS account billed by AWS India in INR, root, billing and IAM Identity Center done (P7); `menuly.co.in` served by the Route 53 hosted zone with the Google Workspace records, mail tested both ways, registrar lock on (P8, P10); GitHub ruleset, default branch, `production` environment and Actions settings done (P9). **V1 passed:** ≈ ₹2,380 a month with GST, accepted by the founder ([`../prep/v1-d95/`](../prep/v1-d95/README.md)).
- **T3 follow-ups (founder):** activate the cost-allocation tags `project` and `environment` once Billing lists them; SES has production access (granted 2026-12-15). The founder reports the tags when done. The production stack matches the code (`tofu plan` on 2026-12-15: no changes).
- **Not done:** the application from T9 (T9–T13), the rehearsal and launch (T14–T15), gates V2–V7 and G1–G8.

**Next steps, in order**
1. **Founder:** if not yet done, invite two Platform Owners with `menuly admin invite-platform-owner` (runbook "Platform Owner recovery and break-glass" in [`../infra/README.md`](../infra/README.md)), each enrolling the second factor and storing the recovery codes offline (D-50). T8a then reaches `main` by a pull request the founder merges.
2. T9 → T13, each step with the founder's go-ahead; each step's plan starts from its doc 06 row, which carries the items required from earlier steps; T14 rehearsal (V2–V6); T15 launch gates (V7, Savings Plan); then onboarding starts.
3. **At the start of T10:** remind the founder to set up Impeccable (doc 13 §2.5). Its skills download from `impeccable.style`, which the cloud environment `menuly` does not allow yet: the founder approves adding that host, then Claude reads the skills before installing them at project scope, with telemetry off.

**Open items (register §2.4)**
None. The subscription price is ₹1,000 per month with no GST in Phase 1, editable by a Menuly Admin (D-93). The build runs step by step, each step with the founder's go-ahead.

**When to start a new session:** start one for the next step (T9; T11 needs T8a and T9) once the founder has merged T8a and given the go-ahead, with `/start T9` (models and effort in doc 13 §6.6). Its first check: the setup script ran in the fresh container (Node 24, `tofu`, `gopls` on the path; no setup-failure notice). Each new session starts from this section and the register; doc 13 §6 recommends how sessions start and end without losing context.

## 1. How to work on this project

1. Treat the decision register as authoritative. Preserve every **Confirmed** decision; never change one silently.
2. Keep confirmed requirements, recommendations, assumptions and open items separate. A recommendation is not a decision; a decided direction does not complete its gates.
3. Do not invent pricing, legal terms, integrations, customer numbers or business commitments.
4. Before resolving an open item, explain the options and ask the founder.
5. Keep Phase 1 focused; do not build Phase 2 capabilities because they are convenient.
6. Modular monolith; no premature microservices.
7. Design tenant isolation, authorization, auditability and image ownership carefully from the start.
8. Food images show the actual dish. An AI-generated image is allowed only for an item without an original photo, must closely resemble the actual dish, is tagged in both dashboards and needs Owner or Manager approval (D-99). No misrepresenting edits.
9. Ingredient, dietary and allergen information must be verified and approved by the restaurant. AI output is a draft.
10. Tests, migrations, API contracts, documentation and runbooks are part of each implementation step.
11. Do not start implementation without the founder's explicit go-ahead.

## 2. Product overview

| Item | Current state | Status |
|---|---|---|
| Name | **Menuly**, the customer-facing product and brand (domain `menuly.co.in`). No company is registered for now | Confirmed; entity name Deferred (D-33) |
| One line | Branded, mobile-friendly, multilingual, browse-only digital menus for restaurants, delivered as SaaS plus a managed photography and content service | Confirmed (handover) |
| Vision | Every restaurant in Bengaluru, of any type, can offer a trustworthy digital menu with real food photos, verified dietary and allergen information and menus in English, Kannada, Hindi and Tamil, without design or technical skills | Confirmed (handover; D-53) |
| Value | Software plus a managed content service: the Menuly team onboards, photographs, prepares content and translations, and publishes; Owners and Managers approve content and keep prices and availability current | Confirmed (handover; D-10, D-13) |

## 3. Decision summary

| Topic | Current state | ID |
|---|---|---|
| Market and customers | Bengaluru; all restaurant types | handover |
| Product model | SaaS + optional managed photography and content service; one individually branded menu per restaurant | handover |
| Pilot | 5–10 restaurants, onboarded by the Menuly team once the application is finished; thin end-to-end release first | D-06, D-29 |
| Domains | `menuly.co.in` main site and `/q/{code}`; `app.` restaurant dashboard; `admin.` internal; `{slug}.menuly.co.in` public menus; HTTPS everywhere; host-only cookies; separate auth boundaries | D-01 |
| Slugs | Set by Menuly Admin; unique; reserved words; a–z, 0–9, hyphen; 3–40 characters; no leading, trailing or double hyphens; old URL redirects permanently; old slugs never reused | D-02 |
| QR | One permanent QR per restaurant: `menuly.co.in/q/{code}` redirecting to the current menu | D-03 |
| Ordering | Browse-only: no cart, checkout, payment, POS or native app; no custom domains at launch | handover |
| Languages | English, Kannada, Hindi, Tamil in the thin release; English canonical with fallback; Owner or Manager approves the languages they select, Menuly the rest; no automatic transliteration | D-53, D-17, D-18, D-51, D-64 |
| Dashboard languages | Both dashboards in English and Kannada before the pilot | D-28 |
| Templates | 3–5 in Phase 1, two before the pilot, reproduced in code from the founder's screenshots; fonts paired for Kannada, Devanagari and Tamil | D-37 |
| Trial | 30 days from the first successful publication, never restarted; automatic pause at day 30 unless a subscription is recorded, no extensions; neutral paused page via the same QR; read-only dashboard; data kept; 30-day recovery; after it no restaurant dashboard access (Menuly Admin can reactivate) | D-05, D-04 |
| Pilot terms | The standard trial (₹0 for 30 days); no separate pilot plan | D-93 |
| Paid lapse | 7 days' grace with the menu live, then the same pause | D-04 |
| `churned` | Manual Menuly Admin status with a reason; behaves like paused after recovery | D-31 |
| Billing | Manual records; gateway after prices and terms; prices never hard-coded; the subscription price ₹1,000 per month, no GST in Phase 1, editable (D-93), other prices after the pilot | D-39, handover |
| Content approval | The Owner or a Manager approves governed content ("Save Changes & Approve" / "Save as Draft"); external approvals recorded with evidence by an employee who is never the approver; dietary and allergen data approved in the app by the Owner or a Manager, or on their behalf by a Platform Owner or Menuly Admin with evidence | D-10, D-11, D-12 |
| Publishing | Only Menuly internal users publish, only after Owner or Manager approval; all approved content together; immutable versioned snapshots; rollback | D-13, D-41, D-42, D-62 |
| Fast updates | Prices and availability go live without exposing drafts, within about a minute | D-63, D-46 |
| Emergency path | A restaurant hides a wrong item instantly; Menuly corrects and publishes | D-94 |
| Offers | Display-only: original and offer price, optional validity dates, hidden when expired; governed | D-20 |
| Photography | Restaurant originals, Menuly-shot originals, or an AI-generated image for an item without an original photo; source tag shown in both dashboards, not on the public menu; manual editing; Owner or Manager approval before publication; no written agreement in the pilot | D-66, D-99, D-22 |
| Analytics (pilot) | QR opens and menu visits per restaurant only | D-23 |
| Technology | Go modular monolith, React + TypeScript, PostgreSQL, S3, AWS Mumbai, Redis only on need, monorepo | D-57–D-61 |
| Infrastructure | One EC2 `t4g.small` with Caddy, the API, the worker and PostgreSQL 17; one S3 bucket; no staging, no CDN; below ₹4,000/month (estimate ≈ ₹2,170) | D-95 |
| Legal | No legal review, photography agreement or company for the pilot; all legal work before scaling; no compliance claims | D-96, D-71 |

## 4. Target customers and pilot

- **Geography:** Bengaluru. **Segments:** all restaurant types.
- **Pilot:** 5–10 restaurants, accounts created only by the internal team (D-06, D-29). Onboarding starts when the application is finished; the shortlist is being prepared.
- **Validation:** must-pass criteria and improvement metrics in [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md) (D-65); the final review after every restaurant has been live at least four weeks from its own first publication.
- **Do not assume** pilot success or a conversion rate.

## 5. Users, applications and roles

### 5.1 Public menu
Restaurant subdomain; branding (two templates in the thin release); categories and item details; display-only offers (D-20); manual language selector (English, Kannada, Hindi, Tamil); works in a mobile browser; no ordering or payment; neutral paused page when a restaurant is paused (D-04). Search, filters and featured sections come later in Phase 1 (D-29). Customers have no accounts.

### 5.2 Restaurant dashboard (`app.`)
Owners, Managers and Staff, within their permissions: maintain the menu; update prices and availability; prepare drafts; review and approve content, photos, branding and restaurant-selected translations; select the languages they approve (D-51); see which items have an AI-generated image or no original photo (D-99); preview the public menu; download the QR; manage members (Owner and Manager). English and Kannada (D-28). Read-only during a pause (D-04). Menu import and restaurant analytics come later in Phase 1.

### 5.3 Internal dashboard (`admin.`)
Menuly team: create restaurants and slugs; onboarding; menu entry; translations; photography jobs and editing; review requests; external approvals with evidence; publish approved content; roll back; pause and reactivate; emergency corrections by fast update or publication; trial, service, payment and rights records (D-39); the list of items without an original photo (D-99); assignee fields and queues (D-40); audit history. English and Kannada (D-28).

### 5.4 Roles and permissions (D-41, D-41a, D-50)

| Role | Permissions |
|---|---|
| Owner | Full restaurant access: menu, prices, availability, photos, approval of all governed content (including dietary and allergen data), language selection, publishing approval, members, trial status and audit history; a daily email of price changes made by anyone else (Staff, Managers, Menuly team), sent only on days with changes |
| Manager | The same full restaurant access as the Owner, including approvals, publishing approval and managing members; cannot remove, demote or replace the Owner (ownership changes only by a Menuly Admin) |
| Staff | Availability (and the unavailable display rule) and prices; cannot publish, approve or edit governed content |
| Menuly Admin | Restaurant setup and slugs, review of content and translations, external approvals, publication only after Owner or Manager approval, rollback, pause and reactivation, emergency corrections |
| Photographer (internal) | Assigned photography jobs only: uploads (original, edited and AI-generated images), integrity checklist |
| Support (internal) | Read all restaurants; prices and availability on a restaurant's request (audited) |
| Platform Owner | Super admin; at least two, MFA mandatory, offline recovery codes, audited recovery, credentials never shared |
| Customer | Anonymous browsing |

Each user has an individual account; email and password login, with optional authenticator-app TOTP for every restaurant user (D-36) and mandatory TOTP for internal users (D-09). Authorization uses capabilities, not role checks (D-07); the capability matrix is in [`04-domain-model.md`](04-domain-model.md) §6.

## 6. Onboarding and menu content

### 6.1 Onboarding flow (thin release)
1. A Menuly Admin creates the restaurant (name, slug, contact, `kind`) and invites the owner (D-06, D-02).
2. The Owner sets up access (D-06); the Owner or a Manager selects the languages the restaurant will approve (D-51).
3. The team collects the menu and enters it by hand (AI-assisted extraction later, provider chosen by a bake-off, D-25).
4. The team prepares descriptions, dietary and allergen information and translations.
5. Photography: restaurant-supplied photos and/or an on-site shoot; manual editing; previews (D-66, D-22).
6. The Owner or a Manager reviews and approves (in the app, or externally with recorded evidence, except dietary and allergen data). Menuly approves the languages the restaurant did not select.
7. A Menuly Admin reviews the diff and publishes all approved content together (D-13, D-42).
8. The permanent QR is provided and placed.
9. The first successful publication starts the 30-day trial; the menu pauses automatically at day 30 unless a subscription is recorded (D-05, D-04). The owner is told this at onboarding.

### 6.2 Menu source
Thin release: manual entry. Later in Phase 1: PDF or image upload with AI-assisted extraction and human review; nothing auto-publishes.

### 6.3 Menu item information

| Field | Rule | ID |
|---|---|---|
| Item name, category | Required | handover |
| Price | Up to six display-only price entries with standard (Half, Full, Regular, Large, Plate, Single, Double) or custom labels; or "price on request"; every amount above ₹0; one entry may be unlabelled, 2–6 are all labelled | D-14, D-43 |
| Offer | Optional display-only offer price per entry with optional validity dates; governed | D-20 |
| Tax display | Inclusive, exclusive or not specified, per restaurant | D-14 |
| Description, ingredients, portion | Where supplied and verified; governed | D-10 |
| Dietary class | Veg, non-veg, egg; "Jain-friendly" and "Vegan" only when the restaurant confirms | D-16 |
| Allergens | FSSAI groups; three states: contains / confirmed none / not provided (never shown as "none") | D-16 |
| Photo | One primary approved photo (original or AI-generated); neutral placeholder otherwise | D-52, D-99 |
| Availability, visibility | Available or unavailable; hide or show as unavailable; visible or hidden | handover |
| Languages | English canonical; Kannada, Hindi, Tamil translations | D-53, D-17 |
| Other fields | Display mode, visibility and tax display are fast updates; categories, order, featured sections and contacts go public at the next publish; restaurant description and offers are governed | D-44 |
| Menus per restaurant | One | D-15 |

No customization builders (sugar, toppings, sizes, spice levels) in Phase 1.

## 7. Photography and images

- **Sources (D-66):** the restaurant's original photos, original photos taken by the Menuly team, or an AI-generated image for an item without an original photo (D-99). All three follow the same review, approval and publishing workflow.
- **AI-generated images (D-99):** the team creates them with an outside tool from the dish's details so that they closely resemble the actual dish, and uploads them with the `AI-generated` tag; in-app generation is phase 2. An original photo can replace one at any time.
- **Source tags:** every photo is tagged "Original (restaurant)", "Original (Menuly photo)" or "AI-generated" in both dashboards. The restaurant dashboard shows an "AI image" badge and a list of items without an original photo; the admin dashboard shows the same list. The public menu shows no AI label.
- **Integrity:** original photos show the actual dish with no added or removed ingredients and no enlarged portions; an AI-generated image matches the dish description and shows no ingredient the dish does not contain; no publication before Owner or Manager approval.
- **Rights and payment (D-22):** no written agreement and no usage-rights record for Menuly-shot photos in the pilot; payment status recorded and a photo published only when its payment requirement is met, unless the founder approves an audited exception; restaurant-supplied photos need a recorded rights confirmation with evidence.
- **Storage and delivery:** originals and edited masters private; renditions made public only when included in a publication (D-62); WebP with JPEG fallback (D-30).
- **Previews and assignment:** dashboard previews plus expiring signed links (D-21); Photographers see only assigned jobs (D-40, D-41a).
- **Phase 2:** in-app AI image generation; automatic AI enhancement and background replacement.

## 8. Public menu experience

- Branded landing page, categories and item details (photo, name, price entries, description, ingredients, dietary labels, allergen state, portion).
- Unavailable items hidden or shown as unavailable, per owner choice.
- Languages: manual selector; only approved translations; English fallback (D-17, D-18, D-51).
- Paused restaurants: neutral paused page through the same QR (D-04).
- While the server is down the menu is unavailable (accepted, D-95); corrections reach visitors within about a minute (D-46).
- Indexable by default with a per-restaurant setting; paused or unpublished menus never indexed (D-34). "Powered by Menuly" footer mark (D-38). Single-page app with a pre-rendered fallback (D-32). Main website: static placeholder (D-54).

## 9. QR codes, URLs and analytics

- **URLs:** `{slug}.menuly.co.in` (D-01, D-02).
- **QR:** `menuly.co.in/q/{code}`, permanent, never reassigned (D-03).
- **Pilot analytics:** QR opens (counted when the link is opened) and menu visits per restaurant only; no dish, category or language views; no cross-restaurant or advertising profiles (D-23).
- **Later analytics:** unique visitors by device-local first-visit flags, most-viewed dishes, language preferences, restaurant analytics dashboard — only after a legal review (D-23).

## 10. Subscription and commercial model

- Revenue: setup fee, a simple recurring subscription, optional photography packages by item count (handover). The subscription price is ₹1,000 per month with no GST in Phase 1, editable (D-93); other prices are set after the pilot.
- Payments recorded manually; a gateway later (D-39).

## 11. Phase 1 scope and the thin release

Phase 1 scope is the MVP list of the original handover: accounts and onboarding, menu management, AI-assisted extraction, photography and content operations, branding and 3–5 templates, translations in four languages, public menu with search, filters and featured sections, permanent QR, analytics (D-23), subscription and service records, platform operations. **The build order is a thin end-to-end release first** (D-29); what each epic ships in it is in [`02-prd.md`](02-prd.md).

Excluded from Phase 1: AI image enhancement and background replacement, in-app AI image generation (AI-generated images made with an outside tool are allowed, D-99), customization builders, size selection, multi-branch management, table-specific QR codes, online ordering, cart and checkout, online payments, POS integration, native app, loyalty and CRM, marketing automation, AR/3D, voice or chat assistant, complex enterprise analytics.

## 12. Phase 2 candidates (not commitments)
In-app AI image generation from the dish details; AI image enhancement with human approval; background replacement within integrity rules; multi-branch accounts; customization options; table-specific QR codes; custom domains; advanced analytics; AI menu assistant; more templates and branding controls; more content-operations automation; a CDN, a managed database or staging if the pilot needs them (doc 10 §8).

## 13. Technology and infrastructure

| Layer | Current state | ID |
|---|---|---|
| Backend | Go modular monolith; API and worker modes in one binary | D-57 |
| Frontend | React + TypeScript (Vite): public menu, restaurant dashboard, admin dashboard | D-58 |
| Database | PostgreSQL 17 on the server, Unix socket only, row-level security | D-58, D-95 |
| Files | One private S3 bucket; published photos also on the server disk, served by Caddy | D-95 |
| Region | AWS Mumbai `ap-south-1` | D-59 |
| Local development | docker compose: PostgreSQL, SeaweedFS (S3-compatible), Mailpit | D-88 |
| Authentication | Email and password; optional TOTP for restaurant users; mandatory TOTP for internal users | D-36, D-09 |
| AI | Vision-capable LLM for extraction and translation drafts, chosen by a bake-off; team drafts until then | D-25 |
| Compute | One EC2 `t4g.small` (Amazon Linux 2023 arm64), one AZ, Elastic IP; Caddy (Let's Encrypt, on-demand TLS for restaurant hosts), API and worker as systemd services; `t4g.medium` upgrade path | D-95 |
| Secrets | SSM Parameter Store `SecureString`; TLS keys kept by Caddy on the server | D-95, D-87 |
| IaC and CI/CD | OpenTofu; GitHub Actions with OIDC; release packages in S3; deploys through SSM Run Command with the founder's approval | D-74, D-75 |
| Environments | Production only, plus local development and CI; a pre-launch rehearsal for V2–V6 | D-95 |
| Operations | IAM Identity Center with MFA; Session Manager, no SSH; Dependabot, `govulncheck`, `dnf-automatic`; smoke test after each deploy; 3 alarms, on-server checks, AWS Budgets 33 USD | D-74, D-76, D-77, D-78 |
| Backups | Hourly database dumps (14 days), daily EBS snapshots (7); RPO ≤ 1 h, RTO ≤ 4 h | D-27 |
| Cost | Below ₹4,000/month including GST; estimate ≈ 18.4 USD ≈ ₹2,170 for 10 restaurants | D-95 |

Details: [`03-system-architecture.md`](03-system-architecture.md), [`10-aws-infrastructure-options.md`](10-aws-infrastructure-options.md).

## 14. Domain model
Multi-tenant shared database with tenant-aware access, PostgreSQL row-level security and composite tenant keys. Governed content is stored as revisions with content hashes; approvals reference exact versions; publications freeze approved content (including translations) into immutable baselines; public snapshots are rendered from a baseline plus the current fast-update fields. Details: [`04-domain-model.md`](04-domain-model.md), [`05-database-design.md`](05-database-design.md).

## 15. API and workflows
Contract-first REST (OpenAPI 3.1, `services/api/openapi/openapi.yaml`). State machines are explicit; publication is recorded on the publication itself, never as a "published" state on revisions or photos. Details: [`03-system-architecture.md`](03-system-architecture.md) §12 and [`04-domain-model.md`](04-domain-model.md) §5.

## 16. Security, privacy and reliability

- Capability-based authorization; tenant isolation; mandatory internal 2FA; secure uploads; HTTPS everywhere; host-only `__Host-` cookies; CSRF, CORS and Host validation on the shared parent domain; rate limiting; audit logs; private originals; least-privilege IAM (D-01, D-07, D-09; details in doc 03 §4 and §10).
- Platform Owner recovery per D-50.
- Backups with tested restores; restore drills measure actual RPO and RTO against D-27.
- Log retention 180 days and audit trails at least 3 years as working values (D-49); restaurant data kept until a counsel-approved policy exists; export on request (D-31).
- Error tracking: the application logs only (D-26). Out-of-hours contact: the founder by phone; alarms to `alerts@menuly.co.in` with high-priority push on the founder's phone, tested before launch (D-47).
- Legal work is done before scaling (D-96); the DPDP Act, CERT-In and FSSAI rules apply regardless of size; no compliance claims.

## 17. Non-functional requirements
Public menu: LCP ≤ 2.5 s on a mid-range Android over throttled slow 4G; first-load JS ≤ 120 KB gzip; snapshot ≤ 60 KB gzip for 150 items (a 300-item menu passes with ≤ 120 KB, total first-load transfer ≤ 360 KB and LCP ≤ 2.5 s); total first-load transfer ≤ 300 KB for 150 items (D-92); fast-update propagation p95 ≤ 60 s; WCAG 2.1 AA; availability target 99.5 % a month in the pilot (QR-6; one server, risk accepted). Details: [`02-prd.md`](02-prd.md) §6.

## 18. Analytics definitions
Pilot: QR opens counted when `menuly.co.in/q/{code}` is opened, and menu visits per restaurant; Asia/Kolkata reporting (Recommendation); nothing more (D-23, D-03).

## 19. Pilot validation plan

Measurement and review rules: [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md) and [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md).

| Question | How the pilot answers it |
|---|---|
| Do owners value a branded visual menu, and will they pay? | Owner interviews; conversion after the trial |
| Which menu types benefit most? | Per-restaurant scorecards |
| Do customers browse item details? Which languages are used? | Interviews only (D-23) |
| Is one primary image per dish enough? | Owner interviews; support feedback |
| How much team time does onboarding take? | Team time log (ON-4 covers menu entry; photography and translation separately, D-73) |
| How many editing revisions are typical? | Photo version counts |
| Do restaurants keep prices and availability current themselves? | Fast-update events by actor |
| Which photography package works? | Time logs and owner interviews |

## 20. Development sequence
Thin-release steps T0–T15 (with T8a translations) are in [`06-implementation-plan.md`](06-implementation-plan.md); prerequisites and launch gates in [`12-prerequisites-and-launch-gates.md`](12-prerequisites-and-launch-gates.md). T2 and T3 are completed (T3 provisioned); every other step needs the founder's go-ahead.

## 21. Testing and acceptance
Testing strategy: [`06-implementation-plan.md`](06-implementation-plan.md) §3. Launch gates G1–G8: [`12-prerequisites-and-launch-gates.md`](12-prerequisites-and-launch-gates.md) §2.

## 22. What remains open (full list in the register §2)

- **Open items:** none.
- **Founder actions (T1):** finish P7 (AWS) and P8 (Route 53); evidence for P7–P10.
- **Validation gates (D-95):** V1 Pricing Calculator; V2 technical validation; V3 benchmark; V4 recovery and rebuild; V5 database restore; V6 deploy and rollback; V7 residual risks (the QR-6 risk accepted). V2–V6 run in the pre-launch rehearsal.
- **Verifications:** Caddy certificate issuance and renewal, PostgreSQL 17 packaging and `t4g.small` memory (V2, V3).
- **Required T4 change:** the API's graceful-shutdown deadline from 20 s to 10 s (doc 06 T4).
- **Inputs from the founder:** screenshots of the two pre-pilot templates (T10).
- **Before scaling (D-96):** legal review, photography agreement, allergen check, final retention, entity name.

Consequences to keep in view: pilot restaurants pause automatically at day 30 unless a subscription is recorded; Kannada dashboards add UI-string work to every dashboard step, written by Claude (D-28, D-104); offers add a scheduled re-render job and an offers section (D-20).

## 23. Product guardrails
1. Not an ordering platform: no cart, checkout, food-order payment or POS integration.
2. No automated image enhancement in Phase 1.
3. No stock food images. AI-generated images only under D-99: items without an original photo, closely resembling the dish, tagged in the dashboards, approved by the Owner or a Manager.
4. Never publish unapproved content, drafts or approved-but-unpublished content; publishing only by Menuly after Owner or Manager approval.
5. AI-extracted ingredients and allergens are never treated as verified; AI translations never auto-publish.
6. No multi-branch management or customization builders in Phase 1.
7. No premature microservices.
8. Never hard-code pricing.
9. Never invalidate or reassign a QR code; never reuse a slug.
10. Support optional fields and configurable presentation.
11. Do not over-collect customer data; no dish, category or language analytics in the pilot.
12. Do not describe technical controls as legal compliance.

## 24. Summary for a new session

Menuly is a multi-tenant SaaS with a managed content service, starting in Bengaluru with a 5–10 restaurant pilot. Each restaurant gets a branded, browse-only menu at `{slug}.menuly.co.in`, reached through one permanent QR (`menuly.co.in/q/{code}`), in English, Kannada, Hindi and Tamil. The Menuly team onboards restaurants, enters menus, prepares translations and photographs (originals, or an approved AI-generated image for an item without an original photo). Owners and Managers approve governed content; only Menuly publishes, after Owner or Manager approval, as immutable versioned snapshots; owners and staff update prices and availability directly through fast updates. The 30-day trial starts at the first publication and the menu pauses automatically at day 30 unless a subscription is recorded. The stack is a Go modular monolith, React + TypeScript, PostgreSQL and S3; the infrastructure is one EC2 `t4g.small` in Mumbai running Caddy, the API, the worker and PostgreSQL, with one S3 bucket and no staging, below ₹4,000 a month. Legal work is deferred until scaling. Start with §0, check the register before acting, and do not start implementation without the founder's go-ahead.
