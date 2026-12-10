# 07 — Decision Register

**Last updated:** 2026-12-10, after the founder's second consolidated response, the follow-up selections and the founder's corrections of the same day.
**Rule:** an item is **Confirmed** only when the founder confirmed it explicitly. Everything else stays **Open** with a recommendation. "Partly confirmed" means the confirmed part is listed and the remainder is still open. A recommendation is never a decision, and a selected architecture direction does not complete its validation gates.

**Sources:**
- **R1 #n** — numbered item *n* in the founder's first consolidated response (2026-12-10).
- **R2** — the founder's second consolidated response, "Consolidated Founder Decisions and Instructions" (2026-12-10), quoted by decision ID or section.
- **R3** — the founder's selections in the follow-up questions (2026-12-10). Per the founder's corrections (R4), an R3 selection that goes beyond an approved decision is recorded as **Open, with the selected option shown**, until the founder approves it explicitly.
- **R4** — the founder's corrections of 2026-12-10 (D-41, D-04, D-22, D-02, D-45, D-24, D-23).
- **Derived** — follows directly from the wording of confirmed decisions; no new founder choice is implied.

Status values: **Confirmed** · **Partly confirmed** · **Open** · **Superseded**.

**This register is the authoritative source for decision status.** Other documents, including the project overview in `00-handover.md`, must match it.

**P1 (documentation approval):** **Approved** by the founder on 2026-12-10. Approved documentation baseline: commit `3b9d9f6e091a0fd4c9fd7ab551f43958c2fd6446` on branch `claude/awesome-sagan-zkbsm5`. Scope as defined in `12-prerequisites-and-launch-gates.md` §1.1: documented requirements and Confirmed decisions only. The decisions confirmed later (R2, R4) are recorded below; they are documentation decisions and **do not authorize implementation**. No implementation, infrastructure provisioning or T1/T2 work is authorized until the founder gives a separate go-ahead.

---

## 1. Confirmed decisions

### 1.1 Onboarding, access and security

| ID | Decision | Status | Source |
|---|---|---|---|
| D-06 | Only the Menuly internal team creates restaurant accounts during the 5–10 restaurant pilot. Owners receive invitations and set up their own access. Public self-registration can be added later without redesigning tenant management | Confirmed | R1 #1–3 |
| D-07 | Initial restaurant roles: Owner, Manager, Staff, with predefined permissions. Authorization is based on permission capabilities, never on hard-coded role checks, so custom permissions can be added later | Confirmed (permission sets in D-41) | R1 #4–5 |
| D-41 | **Phase 1 permission model.** **Owner:** full restaurant access, including pricing, users, approvals and publishing approval. **Manager:** manage menu, prices, availability and photos; cannot publish independently. **Staff:** update availability and permitted menu details only; **cannot change prices or publish**. **Menuly Admin:** manage restaurant setup, review content and translations, and execute publication **only after Owner approval**. Menuly Admin cannot bypass owner approval. Sensitive changes and publication actions are audited. Each user has an individual account. Authorization uses capabilities, not hard-coded role checks | Partly confirmed: the model is confirmed (R2, R4). **Open:** which "permitted menu details" Staff may change (§2.4, D-41b) | R2 D-41; R4 |
| D-41a | **Internal roles.** Menuly Admin (D-41) and Platform Owner (D-08, D-50) exist. Confirmed by wording: Menuly Admin controls slugs (D-02) and triggers emergency purges (D-46); Platform Owners have full platform administration and mandatory MFA (D-08, D-50); authorized internal employees record external approvals (D-12); Menuly approves the languages the owner did not select (D-51) | Partly confirmed. **Open (recommendation):** seed exactly these two internal roles in Phase 1; give Menuly Admin the D-12 recording, D-51 language-approval and menu pause/resume capabilities; Platform Owner = Menuly Admin + internal user/role management, 2FA recovery and platform settings; add narrower roles (photographer, support) later as data | R2; Derived |
| D-08 | Platform Owner/Super Admin can access all restaurants. All internal team members can access all restaurants initially. The architecture supports future restaurant-level assignments and restrictions, enforced by backend APIs | Confirmed | R1 #6–7 |
| D-09 | Mandatory authenticator-app TOTP two-factor authentication for all internal team members, with secure recovery codes and recovery procedures | Confirmed (Platform Owner recovery: D-50) | R1 #8 |
| D-50 | **Platform Owner account recovery.** At least two authorised Platform Owners. MFA mandatory for both. Emergency recovery codes stored securely offline. Recovery uses an audited administrative procedure. Super-admin credentials are never shared | Confirmed | R2 D-50 |

### 1.2 Technology, architecture and AWS operations

| ID | Decision | Status | Source |
|---|---|---|---|
| D-57 | Go backend as a modular monolith; no premature microservices | Confirmed | R1 #9 |
| D-58 | React + TypeScript, PostgreSQL, S3 and CloudFront | Confirmed | R1 #10 |
| D-59 | AWS Mumbai (`ap-south-1`) | Confirmed | R1 #11 |
| D-60 | Redis only on a demonstrated need | Confirmed | R1 #12 |
| D-61 | Monorepo | Confirmed | R1 #13 |
| D-24 | **AWS architecture direction:** EC2 `t4g.small` initially, single-AZ, CloudFront → instance as a direct origin (no ALB initially); public application subnet with Elastic IP; RDS PostgreSQL Single-AZ in a private database subnet; CloudFront in front of the application; private S3 buckets; OpenTofu; GitHub Actions with OIDC; AWS WAF deferred during the pilot; staging and production resources separated. **Mandatory gates (confirmed):** cost verification in the AWS Pricing Calculator and technical validation (V1–V7, §2.2) must pass; they are production gates, and R2 also states they are mandatory before infrastructure work | **Partly confirmed:** direction and gates confirmed; **gates not completed**; gate sequencing open (§2.2); how staging and production are separated open (D-80). The direction is **not** permission to provision infrastructure | R2 §3; R4 |
| D-74 | **AWS identity and access:** IAM Identity Center with individual identities and mandatory MFA; no shared human credentials; GitHub OIDC with separate staging and production roles | Confirmed | R2 §3 |
| D-75 | **Deployment:** production deployments through SSM Run Command; no SSH deployment; immutable ECR image digests; manual production deployment approval; database migrations as a controlled, separate migration job; backward-compatible expand/contract migrations | Confirmed | R2 §3 |
| D-76 | **Security maintenance:** ECR image scanning; Dependabot; Systems Manager Patch Manager. GuardDuty, Inspector, AWS Config and Cost Anomaly Detection are **deferred** | Confirmed | R2 §3 |
| D-77 | **Testing:** staging smoke tests, Playwright critical journeys, k6 load and stress testing | Confirmed | R2 §3 |
| D-78 | **Monitoring, incidents and cost:** CloudWatch monitoring and alerting; incident response and recovery procedures; cost tagging, monthly cost review and AWS Budgets | Confirmed | R2 §3 |
| D-79 | **Persistence:** no routine EBS snapshots for application instances; instances are rebuilt from infrastructure definitions and versioned images; persistent application data lives only in RDS and S3 | Confirmed | R2 §3 |

Note on D-74–D-79: the founder described these as previously agreed. No earlier record existed in this repository, so they are recorded from R2.

### 1.3 Domains, URLs, cookies and QR

| ID | Decision | Status | Source |
|---|---|---|---|
| D-01 | Parent domain `menuly.co.in`. Main website `menuly.co.in`; restaurant dashboard `app.menuly.co.in`; internal dashboard `admin.menuly.co.in`; public menus `{restaurant-slug}.menuly.co.in`. HTTPS everywhere. Secure, host-only, HttpOnly cookies. Restaurant-dashboard and internal authentication boundaries are separate. Dashboard cookies are never shared with public restaurant subdomains. (The earlier recommendation of a separate domain for public menus was **not** adopted; mitigations in `03-system-architecture.md` §4) | Confirmed | R1 #16–21 |
| D-03 | Permanent short QR links (`menuly.co.in/q/{code}`) that redirect to the current menu URL. QR identity is permanent even if the menu URL changes. Visits are counted when the redirect link is opened; camera scans that never open the link are not counted | Confirmed | R1 #39–41 |
| D-02 | **Slugs.** Menuly Admin controls slug creation and changes. Slugs are unique and checked against a reserved-word list. Allowed characters: lowercase letters, numbers and hyphens. A changed slug permanently redirects the old URL to the new URL. Old slugs are never reused, including after restaurant closure | Confirmed. **Recommendation (not approved):** 3–40 characters; no leading, trailing or consecutive hyphens (§2.4) | R2 D-02; R4 |
| D-45 | **Staging hostnames.** Public menu `{slug}.staging.menuly.co.in`; dashboard `app.staging.menuly.co.in`; admin `admin.staging.menuly.co.in`. Staging has its own wildcard TLS certificate. `staging` is a reserved restaurant slug | Confirmed. **Open:** staging main-site and QR short-link host (§2.4) | R2 D-45; R4 |

### 1.4 Menu, pricing, fields and allergens

| ID | Decision | Status | Source |
|---|---|---|---|
| D-14 | Each item has a **collection** of non-selectable price entries, not a single price field. "Price on request" is supported. Restaurant tax display setting: inclusive, exclusive or not specified. No customer-side size selection, customization or ordering in Phase 1 | Confirmed (labels and limits: D-43) | R1 #22–26 |
| D-43 | **Price labels.** Standard labels Half, Full, Regular, Large, Plate, Single and Double, plus restaurant-defined custom free-text labels. Maximum **six** price/variant entries per item. Every entry requires a valid price. The restaurant's chosen labels are preserved on the public menu. "Variant" means a display-only labelled price, never a customer selection (D-14) | Confirmed. **Open:** definition of a valid price and when labels are required (§2.4) | R2 D-43 |
| D-44 | **Field ownership.** Core menu structure is platform-controlled (the platform defines the fields and validation): item name, description, category, price, variants, availability and photo references. Restaurant users edit their content within defined validation rules and their permissions (D-41). Publishing status, translation approval and audit metadata are Menuly-managed | Confirmed. **Open:** classification of the remaining fields (`02-prd.md` §4.2; §2.4) | R2 D-44 |
| D-16 | Centrally maintained, reviewed allergen list with three explicit states: (1) contains selected tracked allergens; (2) restaurant explicitly confirms none of the tracked allergens; (3) information not provided or not confirmed. Missing information is never shown as "no allergens" | Partly confirmed (the exact allergen list and dietary taxonomy, including how Jain is modelled, remain open) | R1 #49–50 |

### 1.5 Content approval and publishing

| ID | Decision | Status | Source |
|---|---|---|---|
| D-10 | Content-sensitive changes need owner approval: item names, descriptions, ingredients, dietary/allergen information, portion information, photographs, translations and branding. Authorized restaurant users update prices and availability directly. **For translations**, languages the owner did not select are approved by Menuly (D-51) | Partly confirmed (classification of the remaining fields open, D-44) | R1 #27–28; R2 D-51 |
| D-11 | Owner edits also need explicit approval. The owner chooses "Save Changes & Approve" or "Save as Draft". Approver identity, timestamp, the exact approved version and audit history are recorded | Confirmed | R1 #29–30 |
| D-13 | Approval and publishing are separate operations. Owner approval never publishes automatically. An authorized Menuly internal team member explicitly publishes approved content, only after Owner approval (D-41) | Confirmed | R1 #31–33; R4 |
| D-42 | **Publishing scope.** A publication includes all currently approved restaurant content together. Content awaiting owner or Menuly approval is excluded. Changes are reviewed before publication. The existing live menu stays unchanged until the new publication succeeds. Publication versions and audit history are recorded | Confirmed | R2 D-42 |
| D-62 | Every publication creates an immutable, versioned snapshot. Public menus read only the latest published snapshot. Drafts and approved-but-unpublished content never become public. Previous snapshots are retained for rollback | Confirmed | R1 #34–36 |
| D-63 | A separate fast-update workflow publishes price and availability changes without leaking unrelated drafts or approved-but-unpublished content | Confirmed (whether other fields are fast updates is part of the open D-44 classification) | R1 #37 |
| D-12 | Authorized internal employees can record external approvals (including WhatsApp) with supporting evidence. The record holds the owner's identity (the approver), the evidence, the approval time, the exact approved version and the employee who recorded it. The employee is never the approver | Confirmed | R1 #38 |
| D-46 | **Stale menu and emergency purge.** During an origin outage, the last successfully published cached menu is served for up to **24 hours**. Menuly Admin can trigger a **targeted** CloudFront invalidation for emergencies such as incorrect prices, harmful content or serious compliance issues. Emergency purges are audited. Broad `/*` invalidation is not the normal process | Confirmed | R2 D-46 |

### 1.6 Languages

| ID | Decision | Status | Source |
|---|---|---|---|
| D-64 | Support English, Kannada, Hindi and Tamil. AI translations are drafts only and never auto-publish. The Menuly team reviews translations. Per-language approval status and audit history are kept | Confirmed | R1 #43–47 |
| D-53 | **English, Kannada, Hindi and Tamil are Phase 1 languages.** The earlier English-only recommendation (which concerned the thin release / first pilot) is superseded. Multilingual support is not removed from Phase 1 and is not treated as a later-phase feature; the documents therefore include translations in the thin release | Confirmed | R2 D-53 |
| D-17 | English is the canonical source language. Kannada, Hindi and Tamil are separate translations. A change to English source content marks the affected translations as potentially outdated; they must be reviewed and approved again before publication | Confirmed | R2 D-17 |
| D-18 | If a translation is not approved, the English dish name is displayed. No automatic transliteration of dish names. Manually reviewed transliteration is allowed where appropriate. An unapproved AI translation is never displayed. **Derived (D-17 + D-18 + D-42):** an outdated or unapproved translation is excluded from the next publication and that item shows English in that language; publication itself is not blocked | Confirmed | R2 D-18 |
| D-51 | During onboarding the restaurant owner selects the languages they can personally review and approve. Menuly reviews and approves the remaining languages. Each language has its own approval status. Changes to the language selection are recorded in the audit history. Only approved languages can be published | Confirmed | R2 D-51 |

### 1.7 Build order, trial, pilot and photography

| ID | Decision | Status | Source |
|---|---|---|---|
| D-29 | Thin end-to-end release first: internal team creates the restaurant account → team enters the menu manually → owner reviews and approves → Menuly team publishes → customer scans the QR and views the menu. This build order does not cancel the remaining Phase 1 requirements | Confirmed | R1 #51–53 |
| D-05 | Free trial is **30 days**, starting on the restaurant's **first successful menu publication**, not account creation. Later publications do not restart it. The first-publication timestamp is recorded | Confirmed | R1 #54–57 |
| D-04 | **Trial expiry and recovery.** After the 30-day trial the public menu is paused. The existing QR link keeps working and shows a neutral paused page. The restaurant dashboard becomes read-only. Restaurant data and photographs are preserved. A **30-day recovery period** follows expiry; the restaurant can subscribe and reactivate without rebuilding its menu. Permanent deletion is governed by a separate retention and legal policy | Confirmed. **Open (§2.4):** how the pause is triggered during and after the pilot; extensions; state after the recovery period; policy for lapsed paid subscriptions | R2 D-04; R4 |
| D-65 | Pilot success criteria in `08-pilot-success-criteria.md` accepted, including the proposed targets. Must-pass launch criteria stay separate from improvement metrics. Initial onboarding effort is reported separately from recurring operational effort. Improvement metrics never become launch blockers. Report counts and medians. The final review happens only after every restaurant has been live for at least four weeks, each counted from its own first successful publication | Confirmed (criteria remain as documented, R2 §2) | R1 #59–66 |
| D-66 | Photography is included in the pilot, through both paths: restaurant-supplied images and photography captured by the Menuly team. The team edits and optimises images, shares previews, obtains owner approval and uploads approved images. Originals and edited images are retained. Images must show the actual food; no AI-generated substitute images | Confirmed | R1 #67–71 |
| D-22 | **Photography rights and payment.** A photography agreement is signed before a shoot; it defines usage rights, ownership or licensing, editing permissions and permitted publication. Payment status and usage-rights status are recorded separately. Photos may be uploaded and reviewed before payment, but cannot be published until payment and usage-rights requirements are satisfied. Any exception requires explicit founder approval and an audit record. Restaurant ownership of photographs after payment is recorded **only as business intent**, subject to the signed agreement and legal counsel | Confirmed as business direction (R2, R4). **Legal gate (open):** counsel reviews the agreement wording and rights before the first pilot photography publication. **Open:** rights requirement for restaurant-supplied photos (§2.4) | R2 D-22; R4 |

### 1.8 Pilot operations, tracking, privacy and legal

| ID | Decision | Status | Source |
|---|---|---|---|
| D-67 | Support hours Monday–Saturday, 9 AM–9 PM IST. A designated Menuly team member is the primary support contact. The founder is the technical escalation owner. Critical incidents are escalated immediately during support hours | Confirmed (out-of-hours contact: D-47) | R1 #72–75 |
| D-68 | GitHub Issues for bugs, tasks, incidents and pilot feedback. Google Sheets for team time logs, weekly scorecards and operational tracking | Confirmed | R1 #76–77 |
| D-69 | A Pilot Operations Owner (the founder's nominee) imports weekly reports, maintains scorecards, checks data completeness, flags unusual results and prepares weekly summaries. The founder keeps product and technical decisions | Confirmed | R1 #78–80 |
| D-70 | Observability approach in `09-pilot-observability-plan.md` accepted (one source of truth per event category; unique event IDs, server timestamps, restaurant IDs, actor and role, source app, release version; separation of pilot/test/demo/internal data; CloudWatch dashboard, weekly CSV reports, scorecards and programme summary; every alert tested before launch; incident records, audit trails, controlled database access; point-in-time recovery, monthly portable exports, four restore drills before launch; `stale-if-error`; reproducible reports). The implementation checklist (F) is **not** complete | Confirmed (open parts: A, B, C, F in §2) | R1 #81–89, 92 |
| D-49 | Application and operational logs kept 180 days provisionally; audit trails at least 3 years, subject to legal review | Partly confirmed (provisional; final values after counsel, §2) | R1 #90–91; R2 |
| D-23 | The first pilot collects restaurant-level QR opens and menu visits only. No dish, category or language views. No cross-restaurant visitor profiles or advertising profiles. Minimal customer data. The pilot research questions about language usage and dish-detail browsing are answered **through interviews only**; no language-preference or dish-view analytics are added to the first pilot | Partly confirmed (later-stage unique-visitor method open, §2) | R1 #93–96; R4 |
| D-71 | Legal review (DPDP, CERT-In, privacy notices, consent, retention, data processing, incident obligations) is arranged by the founder and is a **launch prerequisite**. Technical controls alone are never described as legal compliance | Confirmed | R1 #97–99 |
| D-72 | The pilot workbook is owned by a company-managed Google account, not personal Gmail. Sheets holds reports, scorecards and operational logs only; menu data lives in PostgreSQL, photos in S3, application logs in AWS logging, backups in AWS. Prefer the lowest-cost suitable plan; upgrade only on demonstrated need | Confirmed (exact plan: D-48) | R1 #100–104 |

## 2. Open decisions, validation gates and investigations

Proposals for A–D are in [`11-open-decision-proposals.md`](11-open-decision-proposals.md). F is the implementation checklist in [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md) §13. Infrastructure validation is in [`10-aws-infrastructure-options.md`](10-aws-infrastructure-options.md).

### 2.1 Founder-listed investigations (A–G)

| Ref | ID | Status | Question | Recommendation (not approved) | Needed before |
|---|---|---|---|---|---|
| A | D-26 | Open | Sentry free tier: sufficient, and at no cost? | Free Developer plan alongside CloudWatch **only if** current limits, terms and privacy requirements are verified; otherwise CloudWatch only. No paid plan without founder approval. CloudWatch logging does not wait | Error-tracking integration (T13) |
| B | D-23 | Open (later stages) | Unique-visitor method after the first pilot | Device-local first-visit flags, no persistent identifier transmitted; revisit only after legal review. First-pilot restriction stays | Any customer-side analytics after the pilot |
| C | D-49 | Open (final values) | Final log and record retention per data category | Technical logs 180 days and audit trails ≥ 3 years provisionally; counsel reviews retention by category; final policy is a legal launch gate | Launch |
| D | D-48 | Open | Lowest-cost suitable Google Workspace plan in India | Verify current plans and prices; must support custom domain, administrator-enforced 2-step verification and restricted external sharing; company-managed account; no personal Gmail for company records | Pilot workbook (T13) |
| E | D-04 | Partly confirmed (§1.7) | Trial expiry: core policy confirmed; operational details open (§2.4) | See D-04 rows in §2.4 | First restaurant reaching day 30 |
| F | — | Open | Observability implementation checklist and costs | Checklist in doc 09 §13; not marked complete | Launch |
| G | D-24 | Partly confirmed | AWS infrastructure: direction and mandatory gates confirmed; gates not completed | Gates V1–V7 (§2.2) | All gates before production |

### 2.2 Infrastructure validation gates (D-24) — none completed

**Confirmed (R2, R4):** all seven checks are mandatory; cost verification and technical validation are production gates; R2 states they are mandatory before infrastructure work. Completing a check requires recorded evidence.

**Open — sequencing (R3 selection, not approved):** V1 and a desk review of the doc 10 §6 checklist before staging is built (T3); V2–V6 executed on staging during T3–T14, because they need running infrastructure; production only after all seven pass. Until the founder approves a sequence, R2's wording applies: no infrastructure work starts before the gates are satisfied, and the founder decides how checks that need running infrastructure are performed.

| Gate | Validation (confirmed) | Proposed timing (not approved) |
|---|---|---|
| V1 | Verify estimated costs in the AWS Pricing Calculator for `ap-south-1` | Before T3 |
| V2 | Complete technical validation (doc 10 §6 checklist) | Desk review before T3; executed on staging T3–T14 |
| V3 | Benchmark the application and the image-processing workload on `t4g.small` | Staging (T3, T9) |
| V4 | Test EC2 replacement and recovery, including Elastic IP reassociation and origin HTTPS certificate handling | Staging (T3, T14) |
| V5 | Test database recovery, measuring actual RPO and RTO | Staging (T14) |
| V6 | Test application rollback | Staging (T14) |
| V7 | Document residual risks | Before production (T15) |

### 2.3 Legal validation gates — none completed

| Gate | Decision | When |
|---|---|---|
| Legal review: DPDP, CERT-In, privacy notices, consent, processors and transfers, incident obligations | D-71 | Launch (G2) |
| Retention by data category | D-49, D-31 | Launch / before first churn |
| Photography agreement wording and rights | D-22 | Before the first pilot photography publication |
| Final legal entity and contracting name | D-33 | Before legal documents and agreements are finalised |
| Deletion policy after the D-04 recovery period | D-04, D-31 | Before any deletion |
| Later-stage analytics method | D-23 (B) | Before any later customer analytics |
| Sentry data transfer, if used | D-26 | Before Sentry is enabled |

### 2.4 Other open decisions

| ID | Question | Recommendation or R3 selection (not approved) | Needed before |
|---|---|---|---|
| D-41b | Which "permitted menu details" may Staff change? (Staff cannot change prices or publish, D-41) | Recommendation: availability and the unavailable display rule only | T5 (capability seeding) |
| D-41a (rest) | Internal role seeding and capability split | See D-41a in §1.1 | T5 |
| D-04a | How the pause is triggered at trial expiry (during and after the pilot), and whether a pilot restaurant can be extended | R3 selection: during the pilot the system flags expiry and alerts; a Menuly Admin pauses with an audited action; extension only by a recorded agreement (trial never restarted); automatic pause after the pilot once pricing and billing exist | Before the first restaurant reaches day 30 |
| D-04b | What happens when the 30-day recovery period ends without a subscription | R3 selection: menu stays paused and dashboard read-only; data kept; reactivation by a Menuly Admin; deletion only under the retention policy | Before the first recovery period ends |
| D-04c | Policy for a lapsed paid subscription | Needs its own documented policy (founder, R4). Recommendation to consider: grace period, notices, then pause with the same neutral page, read-only dashboard and data preservation | Before the first paid subscription |
| D-02a | Slug length and hyphen placement | Recommendation: 3–40 characters; no leading, trailing or consecutive hyphens | T6 |
| D-45a | Staging main-site and QR short-link host | Recommendation: `staging.menuly.co.in` and `staging.menuly.co.in/q/{code}` (mirrors the production QR host `menuly.co.in/q/{code}`, D-03; `staging` is already a reserved slug, D-45) | T3 |
| D-80 | How staging and production resources are separated | R3 selection: one AWS account, separated by VPC, resources, tags, IAM roles and boundaries, and separate OpenTofu state (residual risk: an IAM mistake could reach production). Alternative: separate accounts in one AWS Organization (doc 10 §12) | T3 |
| D-24a | Sequencing of the D-24 validation gates | R3 selection: §2.2 proposed timing | T3 |
| D-24b | Remaining infrastructure details: staging operating approach (always on / stopped when idle / database in a container), RDS instance class, secrets store (SSM Parameter Store vs Secrets Manager), origin TLS certificate source and renewal | Doc 10 §0 and §5; RDS `db.t4g.small` assumed in estimates | T3 |
| D-43a | What counts as a valid price; when labels are required | R3 selection: amount above ₹0; a single entry may be unlabelled; with 2–6 entries every entry has a label | T7 |
| D-44a | Classification of the remaining fields | R3 selection: adopt the `02-prd.md` §4.2 table | T7 (and T8) |
| D-22a | Rights requirement for restaurant-supplied photos | R3 selection: the restaurant's recorded rights confirmation with evidence; no payment gate | Publishing the first restaurant-supplied photo |
| D-27 | Backup retention, RPO/RTO, Multi-AZ | **Proposed values, not approved:** RDS PITR 14 days; RPO ≤ 15 min; RTO ≤ 4 h; single-AZ for the pilot; reconsider Multi-AZ after the pilot on measured needs; test restore and recovery before launch; compare actual measurements with targets | Production backup configuration (T15); drill pass/fail (T14) |
| D-47 | Out-of-hours emergency contact | Founder by phone until a rota exists. **Open until the founder explicitly confirms the named contact** | Launch (T15) |
| D-52 | Items without approved photographs | Allow publication with a neutral graphic placeholder; never stock food images | T10 |
| D-37 | Templates and font catalogue | One template suited to mixed restaurant types for the thin release (with tested Kannada, Devanagari and Tamil fonts); select 2–4 more after the pilot | T10 |
| D-73 | Photography and onboarding effort (ON-4) | Four-hour target = team menu-entry effort for menus of up to 60 items, excluding photography; report photography effort separately; also report total onboarding effort. **Founder instruction in force:** photography is measured separately from the four-hour menu-entry target while this stays open | First restaurant onboarding |
| D-15 | Multiple menus per restaurant | One menu per restaurant in Phase 1 | T7 |
| D-21 | Client preview delivery | Previews in the dashboard plus signed links; approval only in the dashboard or by the D-12 process | T9 |
| D-30 | AVIF | WebP primary with JPEG fallback; AVIF only if real benchmarks show meaningful efficiency and compatibility is handled | T9 |
| D-32 | Public menu rendering | SPA with published snapshots and a pre-rendered fallback; the published snapshot stays the source of truth | T12 |
| D-35 | Owner notifications | Email for the pilot; reconsider WhatsApp/SMS after the pilot | T8 |
| D-36 | Owner login | Email/password stays the confirmed initial approach; revisit phone OTP after the pilot; no OTP in Phase 1 without approval | — |
| D-28 | Dashboard UI language | English-only dashboard UI in Phase 1 (does not affect the multilingual public menu) | — |
| D-54 | Main website content | Simple static placeholder with contact and privacy information; full marketing site outside the engineering thin release | T12 |
| D-19 | Filter and tag vocabulary | Platform-maintained vocabulary; revisit after the pilot | After pilot |
| D-20 | Combos and offers | Section-only support; no discount-pricing logic in Phase 1 | After pilot |
| D-25 | AI provider/model | Bake-off on real restaurant menus; AI output reviewable and never silently published. Until decided, translation drafts are prepared by the team | AI drafting (translations, extraction) |
| D-31 | Media and analytics retention on churn | Align with the legally reviewed retention policy; no deletion periods before counsel confirms them | Before first churn or deletion |
| D-33 | Final brand and legal name | "Menuly" is the working product/brand name; confirm the legal entity and contracting name | Legal documents and agreements |
| D-34 | Search-engine indexing | Indexable by default with a per-restaurant setting; paused or unpublished menus are never indexed | T12 |
| D-38 | "Powered by Menuly" | Small footer mark on public menus | T12 |
| D-39 | Payment gateway and recurring billing | Manual payment/subscription records first; choose a gateway after pricing and commercial terms | After pilot |
| D-40 | Internal work assignment | Simple assignee fields | T9 |
| D-16 (rest) | Allergen list and dietary taxonomy (incl. Jain) | Central reviewed list; Jain as a dietary attribute | T7 |

## 3. Superseded statements

| Where | Old statement | Replaced by |
|---|---|---|
| Original handover (`archive/00-handover-original.md`) §3, §6.1, §10.2, §11.1, §20, §24 | 7-day free trial | 30-day trial from first successful publication (D-05) and the D-04 expiry policy. Note: the first founder response referred to a "previous 15-day decision"; no 15-day value appears in any repository document |
| `01-discovery-review.md` C7, earlier PRD FR-13.1, DB `plans.trial_days DEFAULT 7` | 7-day trial | 30 days; DB default updated |
| Original handover §1 | The handover is "the current source of truth" | This register is authoritative for decision status; `00-handover.md` is the current overview (rewritten 2026-12-10); the original is archived verbatim |
| Original handover §7.2, §24 (and earlier PRD FR-7.10 "[C]") | Restaurant owns the photographs after payment (confirmed) | Business intent only, subject to the signed agreement and legal counsel (D-22) |
| Original handover §8.6, §11.1 | Restaurant owner approves all translations | Owner approves the languages they select; Menuly approves the rest (D-51) |
| Original handover §22 | Open: are descriptions required in all four languages before publication? | No: English fallback (D-18) |
| Earlier D-11 recommendation | Owner's save is the approval | Explicit "Save Changes & Approve" / "Save as Draft" |
| Earlier D-13 recommendation | Auto-publish on approval | Explicit publish by an authorized internal team member after Owner approval |
| Earlier D-53 recommendation, `08` §1, `12` P18 | English-only thin release / first pilot | Four Phase 1 languages, included in the thin release (D-53) |
| Earlier `06` L1 | Translations after the pilot | Translations in the thin release (step T8a); only AI drafting waits for D-25 |
| `11` §E proposal | 7-day grace period before pause; 12 months in paused state; deletion procedure | D-04: pause after the 30-day trial, 30-day recovery period, deletion only per the retention policy. Operational details open (D-04a–c) |
| Earlier `04` §6.1 proposal | Five internal roles (Platform Owner, Operations, Content editor, Photographer, Support) | D-41 / D-50 name Menuly Admin and Platform Owner; exact seeding open (D-41a) |
| Earlier `03` §7.3 | Emergency purge invalidates `/api/public/*` for every host | Targeted, audited purge (D-46) |
| Earlier D-24 (open) and doc 10 comparison | ECS Fargate vs EC2; Terraform/OpenTofu or CDK; B1 sized on `t4g.medium` | EC2 `t4g.small` direct origin, OpenTofu (D-24 direction); comparison kept in doc 10 as history |
| Earlier PRD FR-10.6 "[C]" | Missing photo → placeholder (marked confirmed) | Placeholder remains open (D-52); "no stock food images" stays confirmed (D-66) |
| Earlier PRD §4.1 | Branding, template and contacts are live fields | Branding governed (D-10); contacts per the open D-44 classification |
| Earlier `03-system-architecture.md` §4 | Separate registrable domain for public menus | Single parent domain `menuly.co.in` (D-01) with mitigations |
| Earlier `08` §1 | Photos excluded from the first pilot | Photography included (D-66) |
| Earlier `09` L1 | Customer-side views "a scope decision for the founder" | Not collected in the first pilot (D-23) |
| Earlier `05` `menu_items.price_paise` | Single price field | Price collection table (D-14, D-43) |
| Earlier allergen model | Two states (`not_provided`, `declared`) | Three explicit states (D-16) |
| Earlier `04` §6 matrix | Owner can publish | Only authorized internal team members publish (D-13) |
| Earlier `02` FR-7.6 | Derivatives become public on approval | Derivatives stay private until included in a publication (D-62) |
| Earlier D-29 recommendation | Pilot after Stage 3 | Thin end-to-end release including photography (D-29, D-66) |
