# 07 — Decision Register

**Last updated:** 2026-12-10, after the founder's consolidated response.
**Rule:** an item is **Confirmed** only when the founder confirmed it explicitly. Everything else stays **Open** with a recommendation. "Partly confirmed" means the confirmed part is listed and the remainder is still open. "Source #" refers to the numbered items in the founder's consolidated response of 2026-12-10.

Status values: **Confirmed** · **Partly confirmed** · **Open** · **Superseded**.

**P1 (documentation approval):** **Approved** by the founder on 2026-12-10. Approved documentation baseline: commit `3b9d9f6e091a0fd4c9fd7ab551f43958c2fd6446` on branch `claude/awesome-sagan-zkbsm5`. Scope as defined in `12-prerequisites-and-launch-gates.md` §1.1: documented requirements and Confirmed decisions only.

---

## 1. Confirmed decisions

### 1.1 Onboarding, access and security

| ID | Decision | Status | Source # |
|---|---|---|---|
| D-06 | Only the Menuly internal team creates restaurant accounts during the 5–10 restaurant pilot. Owners receive invitations and set up their own access. Public self-registration can be added later without redesigning tenant management | Confirmed | 1–3 |
| D-07 | Initial restaurant roles: Owner, Manager, Staff, with predefined permissions. Authorization is based on permission capabilities, never on hard-coded role checks, so custom permissions can be added later | Confirmed (the exact permission sets are open, D-41) | 4–5 |
| D-08 | Platform Owner/Super Admin can access all restaurants. All internal team members can access all restaurants initially. The architecture supports future restaurant-level assignments and restrictions, enforced by backend APIs | Confirmed | 6–7 |
| D-09 | Mandatory authenticator-app TOTP two-factor authentication for all internal team members, with secure recovery codes and recovery procedures | Confirmed (Platform Owner break-glass procedure open, D-50) | 8 |

### 1.2 Technology and architecture

| ID | Decision | Status | Source # |
|---|---|---|---|
| D-57 | Go backend as a modular monolith; no premature microservices | Confirmed | 9 |
| D-58 | React + TypeScript, PostgreSQL, S3 and CloudFront as the preferred technology direction | Confirmed | 10 |
| D-59 | Target AWS Mumbai (`ap-south-1`) | Confirmed | 11 |
| D-60 | Redis only on a demonstrated need | Confirmed | 12 |
| D-61 | Monorepo | Confirmed | 13 |

### 1.3 Domains, cookies and QR

| ID | Decision | Status | Source # |
|---|---|---|---|
| D-01 | Parent domain `menuly.co.in`. Main website `menuly.co.in`; restaurant dashboard `app.menuly.co.in`; internal dashboard `admin.menuly.co.in`; public menus `{restaurant-slug}.menuly.co.in`. HTTPS everywhere. Secure, host-only, HttpOnly cookies. Restaurant-dashboard and internal authentication boundaries are separate. Dashboard cookies are never shared with public restaurant subdomains. (My earlier recommendation of a separate domain for public menus was **not** adopted; mitigations are in `03-system-architecture.md` §4) | Confirmed | 16–21 |
| D-03 | Permanent short QR links (`menuly.co.in/q/{code}`) that redirect to the current menu URL. QR identity is permanent even if the menu URL changes. Visits are counted when the redirect link is opened; camera scans that never open the link are not counted | Confirmed | 39–41 |

### 1.4 Menu, pricing and allergens

| ID | Decision | Status | Source # |
|---|---|---|---|
| D-14 | Each item has a **collection** of non-selectable price entries (e.g. Half, Full, Regular, Large, Plate), not a single price field. "Price on request" is supported. Restaurant tax display setting: inclusive, exclusive or not specified. No customer-side size selection, customization or ordering in Phase 1 | Confirmed (label vocabulary and limits open, D-43) | 22–26 |
| D-16 | Centrally maintained, reviewed allergen list with three explicit states: (1) contains selected tracked allergens; (2) restaurant explicitly confirms none of the tracked allergens; (3) information not provided or not confirmed. Missing information is never shown as "no allergens" | Partly confirmed (the exact allergen list and dietary taxonomy, including how Jain is modelled, remain open) | 49–50 |

### 1.5 Content approval and publishing

| ID | Decision | Status | Source # |
|---|---|---|---|
| D-10 | Content-sensitive changes need owner approval: item names, descriptions, ingredients, dietary/allergen information, portion information, photographs, translations and branding. Authorized restaurant users update prices and availability directly | Partly confirmed (classification of the remaining fields is open, D-44) | 27–28 |
| D-11 | Owner edits also need explicit approval. The owner chooses "Save Changes & Approve" or "Save as Draft". Approver identity, timestamp, the exact approved version and audit history are recorded | Confirmed (supersedes my earlier "owner's save = approval" recommendation) | 29–30 |
| D-13 | Approval and publishing are separate operations. Owner approval never publishes automatically. An authorized Menuly internal team member explicitly publishes an approved menu | Confirmed (supersedes my earlier "auto-publish" recommendation; publish scope open, D-42; which internal roles may publish is part of D-41) | 31–33 |
| D-62 | Every publication creates an immutable, versioned snapshot. Public menus read only the latest published snapshot. Drafts and approved-but-unpublished content never become public. Previous snapshots are retained for rollback | Confirmed | 34–36 |
| D-63 | A separate fast-update workflow publishes price and availability changes without leaking unrelated drafts or approved-but-unpublished content | Confirmed (design in `03-system-architecture.md` §7; scope beyond price and availability open, D-44) | 37 |
| D-12 | Authorized internal employees can record external approvals (including WhatsApp) with supporting evidence. The record holds the owner's identity (the approver), the evidence, the approval time, the exact approved version and the employee who recorded it. The employee is never the approver | Confirmed | 38 |

### 1.6 Languages

| ID | Decision | Status | Source # |
|---|---|---|---|
| D-64 | Support English, Kannada, Hindi and Tamil. AI translations are drafts only and never auto-publish. The Menuly team reviews translations. Owners approve the languages they understand; the Menuly team approves the remaining languages. Per-language approval status and audit history are kept | Confirmed (how a restaurant's owner-approved languages are recorded is open, D-51) | 43–47 |
| D-18 | English is displayed when a translation is not approved | Partly confirmed (dish-name transliteration policy open) | 48 |

### 1.7 Build order, trial and pilot

| ID | Decision | Status | Source # |
|---|---|---|---|
| D-29 | Thin end-to-end release first: internal team creates the restaurant account → team enters the menu manually → owner reviews and approves → Menuly team publishes → customer scans the QR and views the menu. Validate it before building the remaining features. This is a build-order decision, not a scope cancellation: all agreed Phase 1 requirements stay on the roadmap | Confirmed | 51–53 |
| D-05 | Free trial is **30 days**. It starts on the restaurant's **first successful menu publication**, not account creation. Later publications do not restart it. The first-publication timestamp is recorded | Confirmed (expiry behaviour open, D-04) | 54–57 |
| D-65 | Pilot success criteria in `08-pilot-success-criteria.md` accepted, including the proposed targets. Must-pass launch criteria stay separate from improvement metrics. Initial onboarding effort is reported separately from recurring operational effort. Improvement metrics never become launch blockers; missing them produces findings, not automatic failure. Report counts and medians. The final review happens only after every restaurant has been live for at least four weeks, each counted from its own first successful publication | Confirmed | 59–66 |
| D-66 | Photography is included in the pilot, through both paths: restaurant-supplied images and photography captured by the Menuly team. The team edits and optimises images, shares previews, obtains owner approval and uploads approved images. Originals and edited images are retained. Images must show the actual food; no AI-generated substitute images | Confirmed (photo rights and payment timing open, D-22) | 67–71 |

### 1.8 Pilot operations, tracking and legal

| ID | Decision | Status | Source # |
|---|---|---|---|
| D-67 | Support hours Monday–Saturday, 9 AM–9 PM IST. A designated Menuly team member is the primary support contact. The founder is the technical escalation owner. Critical incidents are escalated immediately during support hours | Confirmed (out-of-hours emergency contact open, D-47) | 72–75 |
| D-68 | GitHub Issues for bugs, tasks, incidents and pilot feedback. Google Sheets for team time logs, weekly scorecards and operational tracking | Confirmed | 76–77 |
| D-69 | A Pilot Operations Owner (the founder's nominee) imports weekly reports, maintains scorecards, checks data completeness, flags unusual results and prepares weekly summaries. The founder keeps product and technical decisions | Confirmed | 78–80 |
| D-70 | Observability approach in `09-pilot-observability-plan.md` accepted, including: one source of truth per event category; unique event IDs, server timestamps, restaurant IDs, actor and role, source app, release version; separation of pilot/test/demo/internal data; CloudWatch dashboard, weekly CSV reports, scorecards and programme summary; every alert tested before launch; incident records, audit trails, controlled database access; point-in-time recovery, monthly portable exports, four restore drills before launch; `stale-if-error` caching when the cached response is still valid and safe; reproducible reports without double counting | Confirmed (open parts: A, B, C, F in §2) | 81–89, 92 |
| D-49 | Application and operational logs kept 180 days provisionally; audit trails at least 3 years, subject to legal review | Partly confirmed (provisional; final values after counsel, see D-49 in §2) | 90–91 |
| D-23 | The first pilot collects restaurant-level QR opens and menu visits only. No dish, category or language views. No cross-restaurant visitor profiles or advertising profiles. Minimal customer data, under applicable Indian privacy requirements | Partly confirmed (unique-visitor method for later stages open, see B) | 93–96 |
| D-71 | Legal review (DPDP, CERT-In, privacy notices, consent, retention, data processing, incident obligations) is arranged by the founder and is a **launch prerequisite**. Technical controls alone are never described as legal compliance | Confirmed | 97–99 |
| D-72 | The pilot workbook is owned by a company-managed Google account, not personal Gmail. Sheets holds reports, scorecards and operational logs only; menu data lives in PostgreSQL, photos in S3, application logs in AWS logging, backups in AWS. Prefer the lowest-cost suitable plan; upgrade only on demonstrated need | Confirmed (exact plan open, D-48) | 100–104 |

## 2. Open decisions and investigations

Proposals for A–E are in [`11-open-decision-proposals.md`](11-open-decision-proposals.md). G is in [`10-aws-infrastructure-options.md`](10-aws-infrastructure-options.md). F is the implementation checklist in [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md) §13.

### 2.1 Founder-listed investigations (A–G)

| Ref | ID | Question | Recommendation (not approved) | Needed before |
|---|---|---|---|---|
| A | D-26 | Sentry free tier: sufficient, and at no cost? | Use the free Developer plan alongside CloudWatch **only if** its current limits and terms are verified and the privacy check passes; otherwise CloudWatch only. No paid plan without approval | Error-tracking integration (roadmap step T13); CloudWatch logging in T4 does not wait |
| B | D-23 | Unique visitors in later stages: daily counts vs anonymous browser identifier | Prefer "first-visit flags" stored on the device with no identifier sent; never a cross-restaurant ID. Decide after legal review. First-pilot restriction stays in force | Any customer-side analytics (after pilot) |
| C | D-49 | Final log and record retention per data category | Keep 180 days technical setting; counsel to confirm the categories listed in doc 11 §C | Launch (legal gate) |
| D | D-48 | Exact lowest-cost company Google Workspace plan, storage, account setup | Verify the plan named "Base" on Google's India page; fall back to the lowest plan that supports a custom domain, admin-enforced 2-step verification and restricted external sharing | Setting up the pilot workbook |
| E | D-04 | Behaviour at trial and subscription expiry | Grace period, then a neutral "menu paused" page reached through the same QR; read-only dashboard; no deletion; manual pause during pilot | First trial expiry (≈30 days after the first restaurant's first publication) |
| F | — | Observability implementation checklist and costs | Checklist in doc 09 §13 | Launch |
| G | D-24 | AWS infrastructure: ECS Fargate vs EC2, database hosting, networking, monitoring, operations; Terraform and GitHub Actions | Comparison in doc 10, with equivalent-assumption cost bases and a technical validation checklist; all costs are estimates until verified in the AWS Pricing Calculator; decision stays open until reviewed | Staging infrastructure (roadmap step T3) |

### 2.2 Other open decisions

| ID | Question | Options | Recommendation (not approved) | Needed before |
|---|---|---|---|---|
| D-41 | Exact permission sets for Owner, Manager, Staff and internal roles (including which internal roles may publish and record external approvals) | As proposed in `04-domain-model.md` §6 | Approve the proposed matrix | Identity and authorization build |
| D-50 | Platform Owner 2FA break-glass recovery | (a) Second super admin (b) Sealed offline recovery codes + audited CLI reset via AWS access (c) both | (c) | Internal 2FA build |
| D-02 | Slug rules, reserved list, who may change a slug | Rules in PRD FR-2.2; reserved list in doc 03 §4 | Admin-only slug changes with permanent redirect from the old slug, which is never reused | Tenancy build |
| D-44 | Classification of remaining fields | See table in `02-prd.md` §4.2 | As tabled there | Catalog and governance build |
| D-42 | Publish scope | (a) Publish all currently approved content for the restaurant, after a diff review (b) Selective per-item publish | (a) for Phase 1 | Publishing build |
| D-43 | Price-label vocabulary and limits | (a) Platform vocabulary (Half, Full, Regular, Large, Plate, Single, Double, …) plus free-text custom labels (b) Free text only. Limit per item | (a), up to 6 entries per item | Catalog build |
| D-46 | Maximum `stale-if-error` window and emergency purge | 1 h / 24 h / 72 h | 24 h, plus a documented CloudFront invalidation for emergencies | Publishing/caching build |
| D-45 | Non-production hostnames | (a) `*.staging.menuly.co.in` with its own wildcard certificate (b) separate staging domain | (a); reserve `staging` as a slug | Infrastructure build |
| D-22 | Photo rights and payment timing: may photos be published before the photography order is paid? When do rights transfer? Agreement wording | Business + legal | Founder + counsel; the system records payment and rights status either way | Publishing the first pilot photos |
| D-52 | May items go live without an approved photo? | Yes with template placeholder / No | Yes; placeholder is a neutral graphic, never a stock food image | Public menu build |
| D-53 | Languages in the first pilot | English-only thin release; translations after validation / include translations now | English-only thin release (build order, D-29). **Open: not confirmed** | Thin-release scope freeze (before T12) |
| D-37 | Templates and font catalog (thin release needs exactly one template) | Founder choice | Pick one template suited to mixed restaurant types; choose the remaining 2–4 after the pilot | Public menu build |
| D-73 | Scope of ON-4 ("team time to first publish ≤ 4 h for ≤ 60 items") now that photography is in the pilot | (a) Four-hour target covers menu entry only; photography reported separately (b) Include photography and revise the target | **Open.** Founder instruction (2026-12-10): photography effort is **measured separately** from the four-hour menu-entry target while this stays open. How the target is finally defined and how total onboarding effort is reported are not decided | Before the first restaurant onboards |
| D-47 | Out-of-hours emergency contact | Founder / rota / named team member | Founder by phone until a rota exists. **Open until the founder explicitly confirms the named contact**; this recommendation is not a confirmation | Launch (T15) |
| D-27 | Backup retention, RPO/RTO, Multi-AZ | PITR window; RPO; RTO; when to move to Multi-AZ | **Proposed values, not approved:** PITR 14 days, RPO ≤ 15 min, RTO ≤ 4 h, single-AZ for pilot. Restore drills measure actual RPO and RTO; results are compared with targets only after the founder confirms them | Production backup configuration (T15); drill pass/fail (T14) |
| D-17 | English as canonical content language (implied by D-18, not explicitly confirmed) | | Confirm English canonical | Translations stage |
| D-51 | How each restaurant's owner-approved languages are recorded | | Owner selects the languages they will approve during onboarding; changes audited | Translations stage |
| D-15 | Multiple menus per restaurant | One menu / several | One menu in Phase 1 | Catalog build |
| D-21 | Client preview delivery | Dashboard only / signed links too | Both; approval only in the dashboard or via D-12 | Photo review build |
| D-30 | AVIF images | | WebP + JPEG only for now | Media build |
| D-32 | Public menu rendering | SPA + snapshot / pre-render / SSR | SPA + snapshot, pre-render fallback | Public menu build |
| D-35 | Owner notifications | Email / WhatsApp / SMS | Email in pilot | Review build |
| D-36 | Phone OTP login for owners | Email/password (confirmed) only / add OTP later | Keep email/password; revisit after pilot | — |
| D-28 | Dashboard UI language | | English only in Phase 1 | — |
| D-54 | Content of the main website at `menuly.co.in` | Placeholder / marketing site | Simple static placeholder with contact and privacy notice; full site outside engineering scope | Launch |
| D-19 | Filter and tag vocabulary | | Platform list | After pilot |
| D-20 | "Combos and offers" | Section only / discount pricing | Section only | After pilot |
| D-25 | AI provider/model | | Bake-off on real menus | AI extraction stage |
| D-31 | Media and analytics retention on churn | | See doc 11 §C and §E | Before first churn |
| D-33 | Final brand and legal name | "Menuly" is used with `menuly.co.in` | Confirm | — |
| D-34 | Search-engine indexing of public menus | | Per-restaurant setting, default indexable | Public menu build |
| D-38 | "Powered by Menuly" mark | | Small footer mark | Public menu build |
| D-39 | Payment gateway and recurring billing | | Manual records; choose after pricing | After pilot |
| D-40 | Internal work assignment | | Assignee fields only | Photography build |

## 3. Superseded statements

| Where | Old statement | Replaced by |
|---|---|---|
| `00-handover.md` §3, §6.1, §10.2, §11.1, §20, §24 | 7-day free trial | 30-day trial starting at first successful publication (D-05). Note: the founder's response refers to a "previous 15-day decision". No 15-day value appears in any repository document; the documents previously said 7 days |
| `01-discovery-review.md` C7 and earlier PRD FR-13.1, DB `plans.trial_days DEFAULT 7` | 7-day trial | 30 days; DB default updated |
| Earlier D-11 recommendation | Owner's save is the approval | Explicit "Save Changes & Approve" / "Save as Draft" |
| Earlier D-13 recommendation | Auto-publish on approval | Explicit publish by an authorized internal team member |
| Earlier PRD §4.1 | Branding, template and contacts are live fields | Branding is governed (D-10); contacts pending D-44 |
| Earlier `03-system-architecture.md` §4 | Separate registrable domain for public menus | Single parent domain `menuly.co.in` (D-01) with mitigations |
| Earlier `03` §3, §14 and `06` Stage 1 | ECS Fargate assumed | Infrastructure open (D-24, doc 10) |
| Earlier `08` §1 | Photos excluded from the first pilot | Photography included (D-66) |
| Earlier `09` L1 | Customer-side views "a scope decision for the founder" | Decided: not collected in the first pilot (D-23) |
| Earlier `05` `menu_items.price_paise` | Single price field | Price collection table (D-14) |
| Earlier allergen model | Two states (`not_provided`, `declared`) | Three explicit states (D-16) |
| Earlier `04` §6 matrix | Owner can publish | Only authorized internal team members publish (D-13) |
| Earlier `02` FR-7.6 | Derivatives become public on approval | Derivatives stay private until the photo is included in a publication (D-62) |
| Earlier D-29 recommendation | Pilot after Stage 3 | Thin end-to-end release including photography (D-29, D-66) |
