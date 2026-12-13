# 07 — Decision Register

**Last updated:** 2026-12-13 (R32: cleaned; history moved to [`archive/07-decision-register-history.md`](archive/07-decision-register-history.md)).

**This register is the authoritative source for decision status.** Every other document, including the overview in `00-handover.md`, must match it; where they differ, this register wins.

**Rules**
- A decision is **Confirmed** only when the founder confirmed it explicitly. A recommendation is never a decision.
- Confirming a decision does not complete its gates (§2) and does not authorize implementation. Each implementation step needs the founder's separate go-ahead.
- This register holds only what is in force. Superseded decisions, the round-by-round history (R1–R31) and the superseded-statements table are in the archive file above. Decision IDs are never renumbered or reused, so gaps in the numbering are decisions that were superseded.

**Status values:** **Confirmed** · **Partly confirmed** (the open part is stated) · **Deferred** (the founder moved it to a later stage) · **Open**.

**Sources:** `R1 #n` is item *n* of the founder's first consolidated response (2026-12-10); `R2`–`R32` are the later founder rounds (2026-12-10 to 2026-12-13), listed in the archive. "Handover" is the original founder handover ([`archive/00-handover-original.md`](archive/00-handover-original.md)).

**Approval and authorization**
- **P1 (documentation approval):** approved by the founder on 2026-12-10 (baseline commit `3b9d9f6e091a0fd4c9fd7ab551f43958c2fd6446`); scope in doc 12 §1.1. Decisions confirmed later are recorded below.
- **Authorized steps:** T2 (repository and CI skeleton), completed; T3 (infrastructure baseline), code written and checked without AWS, provisioning waits for T1. Nothing else is authorized.

---

## 1. Decisions in force

### 1.1 Onboarding, access and security

| ID | Decision | Status | Source |
|---|---|---|---|
| D-06 | Only the Menuly internal team creates restaurant accounts during the pilot (10–15 restaurants). Owners receive invitations and set up their own access. Public self-registration can be added later without redesigning tenant management | Confirmed | R1 #1–3; R29 |
| D-07 | Restaurant roles Owner, Manager and Staff with predefined permissions. Authorization uses permission capabilities, never hard-coded role checks, so custom permissions can be added later | Confirmed | R1 #4–5 |
| D-41 | **Phase 1 permission model.** **Owner:** full restaurant access, including pricing, users, approvals and publishing approval. **Manager:** manage menu, prices, availability and photos; cannot publish or approve governed content. **Staff:** update availability (and the unavailable display rule) and prices as audited fast updates; cannot publish, approve or edit governed content. **Menuly Admin:** restaurant setup, review of content and translations, publication **only after Owner approval**; cannot bypass owner approval. The Owner receives a **daily email digest** of price changes made by Staff and Managers (nothing on days without changes). Sensitive changes and publication are audited; each user has an individual account | Confirmed | R2; R4; R5; R25 |
| D-41a | **Internal roles seeded in Phase 1.** **Platform Owner:** all capabilities, plus internal users and roles, 2FA recovery and platform settings. **Menuly Admin:** restaurant setup and slugs (D-02), content and translation review, recording external approvals (D-12), approving the languages Menuly approves (D-51), publication and rollback only after Owner approval, pause and resume (D-04), emergency corrections by fast update or publication (D-46), trial, service, payment and rights records. **Photographer:** photography jobs assigned to them, source and edited photo uploads, the integrity checklist; no publishing, approvals or price changes. **Support:** read all restaurants; update prices and availability on a restaurant's request (audited); no publishing, approvals or content edits | Confirmed | R5; R27 |
| D-08 | The Platform Owner (super admin) can access all restaurants; all internal team members can access all restaurants initially. The architecture supports later restaurant-level assignments, enforced by the backend | Confirmed | R1 #6–7 |
| D-09 | Mandatory authenticator-app TOTP for all internal team members, with secure recovery codes and recovery procedures | Confirmed | R1 #8 |
| D-50 | **Platform Owner recovery:** at least two Platform Owners, MFA mandatory for both, emergency recovery codes stored offline, recovery through an audited procedure, super-admin credentials never shared. The second Platform Owner is named by the founder (kept out of this public repository) | Confirmed | R2; R29 |
| D-36 | **Owner login:** email and password in Phase 1; Owners can enrol an **optional** authenticator-app second factor (TOTP, same implementation as D-09), required at every login once enrolled; phone OTP revisited after the pilot | Confirmed | R5; R25 |

### 1.2 Technology, infrastructure and operations

| ID | Decision | Status | Source |
|---|---|---|---|
| D-57 | Go backend as a modular monolith; no premature microservices | Confirmed | R1 #9 |
| D-58 | React + TypeScript, PostgreSQL and S3. No CDN (CloudFront) in phase 1 (D-95); reconsidered in phase 2 (doc 10 §8) | Confirmed | R1 #10; R27 |
| D-59 | AWS Mumbai (`ap-south-1`). The founder considered Hyderabad and kept Mumbai (R31) | Confirmed | R1 #11; R31 |
| D-60 | Redis only on a demonstrated need | Confirmed | R1 #12 |
| D-61 | Monorepo | Confirmed | R1 #13 |
| D-95 | **Lean phase-1 infrastructure, total AWS cost below ₹4,000 a month.** (1) **Target:** the whole monthly AWS bill at Expected pilot usage stays below ₹4,000 including 18 % GST at a planning rate of ₹100/USD (≤ 33.9 USD before GST); free tiers and credits stay outside the baseline; estimate ≈ 20.8 USD ≈ ₹2,450 for 15 restaurants (doc 10 §0). (2) **One environment:** production only, in one AWS account; no staging; development and tests run locally (docker compose, SeaweedFS) and in CI; gates V2–V6 run in a **pre-launch rehearsal** on the production environment with test data. (3) **Compute:** one EC2 `t4g.small` (Amazon Linux 2023 arm64), one Availability Zone, public subnet, Elastic IP, 30 GB gp3, 2 GiB swap, running **Caddy, the API and the worker (systemd services) and PostgreSQL 17**; no containers or load balancer; `t4g.medium` is the upgrade path. (4) **No CDN:** Caddy terminates HTTPS with Let's Encrypt (HTTP challenge for the fixed hosts, on-demand TLS for restaurant subdomains the API allows), serves the static files and published photo renditions; menu snapshots are sent with `max-age=30` and an `ETag`. (5) **Database** on the instance, Unix socket only, peer authentication (backups D-27). (6) **Storage and secrets:** one private S3 bucket (photos, dumps, log archives, release packages, reports, CloudTrail files); SSM Parameter Store `SecureString` with the AWS-managed key. (7) **Deploys** (D-75): a few seconds of downtime per deploy accepted; rollback by release ID. (8) **Downtime and recovery:** downtime is accepted for deploys, reboots, patching and recovery; EC2 automatic recovery and a reboot alarm; full rebuild with OpenTofu and restore within the 4 h RTO; no public-menu fallback while the instance is down; `dnf-automatic` security updates with a weekly reboot window. (9) **Monitoring and logs** (D-70, D-78, D-92). (10) **Commitment:** a 1-year EC2 Instance Savings Plan, no upfront, for the confirmed instance size at pilot launch after V3. Design: doc 10; code: `infra/` | Confirmed (decided by Claude under the founder's R27 delegation, confirmed R28). Gates V1–V7 not completed (§2.1) | R27; R28; R29 |
| D-74 | **AWS identity and access:** IAM Identity Center with individual identities and mandatory MFA; no shared human credentials; GitHub OIDC roles `menuly-release` (main branch) and `menuly-production-deploy` (protected `production` environment) | Confirmed | R2 §3; R27 |
| D-75 | **Deployment:** release packages (binary, web apps, Caddy, instance files) verified by SHA-256 in S3; GitHub Actions with OIDC and manual approval in the protected `production` environment runs the SSM document `Menuly-Deploy` (no SSH): verify, back up, migrate, switch, restart, readiness check, automatic switch-back on failure. Migrations run as a separate step before the switch and are backward-compatible (expand/contract) | Confirmed | R2 §3; R27 |
| D-76 | **Security maintenance:** Dependabot, `govulncheck`, OS security updates by `dnf-automatic`. GuardDuty, Inspector, AWS Config and Cost Anomaly Detection deferred | Confirmed | R2 §3; R27 |
| D-77 | **Testing:** a smoke test after every production deploy; Playwright critical journeys against the local stack in CI; k6 load and stress tests in the pre-launch rehearsal | Confirmed | R2 §3; R27 |
| D-78 | **Monitoring, incidents and cost:** CloudWatch alarms (3) and 1 custom metric plus on-instance checks; incident response and recovery procedures; cost-allocation tags `project` and `environment`; monthly cost review; an AWS Budgets monthly budget of 33 USD (before GST) with alerts at 50 % and 80 % actual and 100 % forecast | Confirmed | R2 §3; R22; R27; R29 |
| D-27 | **Backup and recovery:** hourly `pg_dump` to S3 kept 14 days and a daily EBS snapshot kept 7 days; **RPO ≤ 1 h, RTO ≤ 4 h**; single AZ for the pilot; a managed database reconsidered after the pilot on measured needs; restore drills compare measured RPO and RTO with these targets | Confirmed | R5; R27 |
| D-83 | **Performance targets (pass/fail in V3, pre-launch rehearsal, directly against the instance with PostgreSQL on it):** (1) **60-photo batch ≤ 15 min**: 40 × 12 MP JPEG, 15 × 24 MP HEIC, 5 × 48–50 MP HEIC uploaded together by one user, measured from the last confirmed upload to the last stored rendition, once with a full and once with an empty CPU credit balance; both must pass. (2) **API p95 < 1.5 s during the batch**: k6 at 5 requests/s on dashboard read endpoints for the whole batch, uploads excluded, cross-checked in the API logs. Recovery expectations: doc 10 §4.3 | Confirmed | R6; R7 #4; R27 |
| D-84 | **Health endpoints:** `/health/live` (process alive) and `/health/ready` (ready, critical dependencies available). A deploy keeps a release only after `/health/ready` succeeds | Confirmed (endpoints built) | R6; R27 |
| D-85 | **Static error pages**, served by Caddy when the API does not answer; while the whole instance is down nothing can be shown (accepted). English wording confirmed; Kannada, Hindi and Tamil versions reviewed before the pilot by a reviewer the founder has arranged | Confirmed (pages built) | R6; R7 #1; R27; R29 |
| D-87 | **TLS keys:** created and kept by Caddy on the instance, readable only by the Caddy user; never in GitHub, OpenTofu state or S3; private keys never in the repository (CI check `make secrets-scan`) | Confirmed | R6; R7 #2; R27 |
| D-89 | **CloudTrail:** management events, plus read-only `GetObject` data events only on the `logs/` prefix of the bucket (the log archives contain visitor IP addresses); no object-level logging elsewhere | Confirmed | R9 #1; R21; R27 |
| D-88 | **Local S3-compatible storage:** SeaweedFS for local development and integration tests; real Amazon S3 in AWS. S3 behaviour that matters for security or correctness (presigned upload limits, versioning, conditional writes) is proven against real S3 in the pre-launch rehearsal | Confirmed | R8; R27 |
| D-26 | **Error tracking:** the application logs only; no Sentry in the pilot; no paid tool without founder approval | Confirmed | R2; R5; R29 |
| D-91 | **No custom CloudWatch dashboard** in phase 1; saved log queries on the instance instead (doc 09 §6.1) | Confirmed (item 4 of D-91; the rest superseded) | R19; R27 |
| D-92 | **Kept from the ₹6,000 round:** (2) **uptime check:** a scheduled Lambda function every 5 min requests `/q/{code}` and the menu snapshot of every pilot restaurant, retries once, publishes one metric (failing restaurants per run) with one alarm; (5) the **1-year no-upfront EC2 Instance Savings Plan** at pilot launch after V3 (also D-95 item 10); (6) **public-menu page weight:** ≤ 300 KB transferred on first load (within it JS ≤ 120 KB and snapshot ≤ 60 KB gzip; first-viewport images ≤ 100 KB as WebP with JPEG fallback; other images lazy-loaded), and average bytes per menu visit ≤ 400 KB, checked weekly from the Caddy access log | Confirmed (items 2, 5, 6; the rest superseded) | R22; R25; R27 |
| D-97 | **GitHub repository and approvals:** (1) the repository `CHAOSNicky/menuly` is **public**; everything committed is public, so no secret, private key, personal contact detail, `.env` or `dev/seaweedfs/s3.json` is ever committed; (2) `main` is the default branch and receives work only through pull requests; (3) the **founder is the only approver** of pull requests and production deploys; (4) ruleset `main`: pull request required (0 approvals, since GitHub does not let an author approve their own pull request), the four CI checks required, no force push, no deletion, no bypass; (5) the `production` environment: the founder as required reviewer, deployments from `main` only | Confirmed. Ruleset and default branch verified through the API (2026-12-13); `production` environment reported done by the founder | R29; R30; R31 |
| D-98 | **AWS account, domain and tags:** (1) a **personal** Indian AWS account (AISPL, billed in INR with GST) in the founder's name, account name Menuly, paid by credit card, no GSTIN; root email a `menuly.co.in` mailbox; (2) `menuly.co.in` registered by the founder, DNS in a Route 53 hosted zone, registrar lock and 2FA; **no DNSSEC in phase 1**, CAA record kept; (3) cost-allocation tags `project` and `environment` (OpenTofu default tags); (4) the budget stays at 33 USD | Confirmed. Account created and domain registered (R30); evidence not yet checked (doc 12 P7, P8) | R29; R30 |

### 1.3 Domains, URLs and QR

| ID | Decision | Status | Source |
|---|---|---|---|
| D-01 | Parent domain `menuly.co.in`. Main website `menuly.co.in`; restaurant dashboard `app.menuly.co.in`; internal dashboard `admin.menuly.co.in`; public menus `{restaurant-slug}.menuly.co.in`. HTTPS everywhere. Secure, host-only, HttpOnly cookies; restaurant and internal authentication boundaries are separate; dashboard cookies are never shared with restaurant subdomains (doc 03 §4) | Confirmed | R1 #16–21 |
| D-02 | **Slugs.** Menuly Admin controls slug creation and changes. Unique; checked against a reserved-word list (which includes `staging`). Lowercase letters, numbers and hyphens; 3–40 characters; no leading, trailing or consecutive hyphens. A changed slug permanently redirects the old URL to the new one. Old slugs are never reused, including after closure | Confirmed | R2; R5 |
| D-03 | Permanent short QR links (`menuly.co.in/q/{code}`) that redirect to the current menu URL; QR identity is permanent even if the menu URL changes. Visits are counted when the link is opened; camera scans that never open it are not counted. While the instance is down the link fails (accepted, D-95) | Confirmed | R1 #39–41; R27 |
| D-54 | **Main website:** a simple static placeholder at `menuly.co.in` with contact details and the privacy notice | Confirmed | R5 |
| D-34 | **Indexing:** public menus indexable by default with a per-restaurant setting; paused or unpublished menus are never indexed | Confirmed | R5 |
| D-38 | A small, unobtrusive "Powered by Menuly" footer mark on public menus, linking to `menuly.co.in` | Confirmed | R5 |

### 1.4 Menu, prices, fields, offers and allergens

| ID | Decision | Status | Source |
|---|---|---|---|
| D-14 | Each item has a **collection** of non-selectable price entries; "price on request" is supported; restaurant tax display setting: inclusive, exclusive or not specified. No customer-side size selection, customization or ordering in Phase 1 | Confirmed | R1 #22–26 |
| D-43 | **Price labels:** standard labels Half, Full, Regular, Large, Plate, Single, Double, plus custom free-text labels; at most **six** entries per item; every amount above ₹0; a single entry may be unlabelled, 2–6 entries are all labelled; labels shown as chosen. "Variant" means a display-only labelled price, never a customer selection | Confirmed | R2; R5 |
| D-44 | **Field ownership.** The platform defines the core fields and validation (name, description, category, price, variants, availability, photo references); restaurant users edit within validation rules and permissions; publishing status, translation approval and audit metadata are Menuly-managed. Visibility of already-published items, unavailable display mode and tax display are fast-update fields; category names, order, moving items, featured sections and contact details need no owner approval and go public at the next internal publish; the restaurant description is governed; a new item or category becomes public only at a full publish once its governed content is approved | Confirmed | R2; R5 |
| D-15 | **One menu per restaurant** in Phase 1; categories cover sections such as breakfast or beverages | Confirmed | R5 |
| D-16 | A central, reviewed allergen list with three explicit states: contains / restaurant confirms none / not provided (never shown as "no allergens"). Tracked list: the FSSAI labelling groups — cereals containing gluten, crustaceans, milk, eggs, fish, peanuts, tree nuts, soybeans, sulphites (≥ 10 mg/kg). Dietary class veg / non-veg / egg; "Jain-friendly" and "Vegan" are extra attributes set only when the restaurant confirms them (owner approval) | Confirmed. Counsel check of the list deferred until scaling (D-96) | R1 #49–50; R5; R29 |
| D-19 | **Filter and taste tags:** a platform-maintained vocabulary (e.g. spicy, sweet), translated once; filters ship later in Phase 1; revisited after the pilot | Confirmed | R5 |
| D-20 | **Offers, display only, in the thin release:** original and offer price, optional validity dates, hidden automatically when expired; no ordering or selection; offer prices are governed (owner approval, then internal publish) | Confirmed | R5 |

### 1.5 Content approval and publishing

| ID | Decision | Status | Source |
|---|---|---|---|
| D-10 | Content-sensitive changes need owner approval: item names, descriptions, ingredients, dietary and allergen information, portion information, photographs, translations, branding and offer prices. Authorized restaurant users update prices and availability directly. Translations in languages the owner did not select are approved by Menuly (D-51). Other fields per D-44 | Confirmed | R1 #27–28; R2; R5 |
| D-11 | Owner edits need explicit approval ("Save Changes & Approve" or "Save as Draft"); approver, timestamp, exact approved version and audit history are recorded | Confirmed | R1 #29–30 |
| D-12 | Authorized internal employees record external approvals (including WhatsApp) with evidence: owner as approver, evidence, time, exact version, recording employee; the employee is never the approver. Dietary and allergen data are approved **only in-app by the Owner** | Confirmed | R1 #38; R25 |
| D-13 | Approval and publishing are separate; owner approval never publishes. A Platform Owner or Menuly Admin publishes explicitly, only after Owner approval | Confirmed | R1 #31–33; R4 |
| D-42 | **Publishing scope:** all currently approved content together; content awaiting approval excluded; changes reviewed before publication; the live menu unchanged until the new publication succeeds; versions and audit history recorded | Confirmed | R2 |
| D-62 | Every publication creates an immutable, versioned snapshot; public menus read only the latest one; drafts and approved-but-unpublished content never become public; earlier snapshots are kept for rollback | Confirmed | R1 #34–36 |
| D-63 | Fast updates publish price and availability changes (and the other fast-update fields of D-44) without exposing drafts or approved-but-unpublished content | Confirmed | R1 #37; R5 |
| D-46 | **Emergency corrections:** there is no CDN, stale menu or purge. Snapshot responses are cached by browsers for at most 30 s, so a correction by fast update, rollback or publication reaches visitors within about a minute | Confirmed | R2; R27 |
| D-94 | **Restaurant emergency path:** publishing stays with Menuly. Out of hours a restaurant hides a wrong or harmful item at once with a fast update (item visibility, or unavailable with the "hide" display rule); Menuly then corrects the content and publishes after Owner approval. Which roles hold item visibility is a technical recommendation (Owner and Manager, doc 04 §6.2) | Confirmed | R25; R27 |
| D-21 | **Previews:** in the restaurant dashboard plus expiring signed links; approval only in the dashboard or through the recorded external-approval process (D-12) | Confirmed | R5 |
| D-35 | **Owner notifications:** email in the pilot; WhatsApp or SMS reconsidered after the pilot | Confirmed | R5 |
| D-40 | **Internal work assignment:** simple assignee fields on photography jobs, review requests and restaurants; queues filter by assignee | Confirmed | R5 |

### 1.6 Languages and templates

| ID | Decision | Status | Source |
|---|---|---|---|
| D-53 | English, Kannada, Hindi and Tamil are Phase 1 languages, included in the thin release (step T8a) | Confirmed | R2 |
| D-64 | AI translations are drafts only and never auto-publish; the Menuly team reviews translations; per-language approval status and audit history are kept | Confirmed | R1 #43–47 |
| D-17 | English is the canonical source language. An English change marks the affected translations as possibly outdated; they must be approved again before publication | Confirmed | R2 |
| D-18 | Without an approved translation the English text is shown. No automatic transliteration; manually reviewed transliteration allowed. An unapproved or outdated translation is excluded from the next publication and the item shows English in that language; publication is not blocked | Confirmed | R2 |
| D-51 | At onboarding the owner selects the languages they can personally approve; Menuly approves the rest. Each language has its own approval status; changes to the selection are audited; only approved languages are published | Confirmed | R2 |
| D-28 | **Dashboard UI language:** both dashboards (restaurant and admin) in English and Kannada before the pilot | Confirmed | R5 |
| D-25 | **AI provider:** chosen by a bake-off on real menus and translations; AI output always reviewed, never auto-published; the team drafts translations until then | Confirmed | R5 |
| D-37 | **Templates:** 3–5 in Phase 1, two built before the pilot. The founder supplies screenshots of each design and Claude reproduces them in code (T10). Each template's fonts are paired with tested Kannada, Devanagari and Tamil fonts | Confirmed | Handover; R5; R29 |
| D-32 | **Public menu rendering:** a single-page app reading the published snapshot, with a pre-rendered fallback page | Confirmed | R5 |

### 1.7 Build order, trial, subscription, pilot and photography

| ID | Decision | Status | Source |
|---|---|---|---|
| D-29 | **Pilot of 10–15 restaurants** in Bengaluru, with a thin end-to-end release first: the team creates the restaurant → enters the menu → owner approves → Menuly publishes → customer scans the QR and views the menu. The build order does not cancel the rest of Phase 1. Onboarding starts when the application is finished | Confirmed | R1 #51–53; R29; R30 |
| D-05 | A **30-day free trial** from the restaurant's first successful publication; later publications do not restart it; the first-publication time is recorded | Confirmed | R1 #54–57 |
| D-04 | **Trial expiry and recovery.** At day 30 the public menu **pauses automatically, always, with no extensions**; the QR keeps working and shows a neutral paused page; the dashboard becomes read-only; data and photos are kept; a 30-day recovery period follows in which the restaurant can subscribe and reactivate without rebuilding. **After the recovery period** without a subscription the menu stays paused, restaurant users lose dashboard access (sessions revoked, login shows a paused notice), data is kept, export is offered on request, and a Menuly Admin can still reactivate. **Lapsed paid subscription:** 7 days' grace with the menu live and notices, then the same pause | Confirmed | R2; R5; R25 |
| D-93 | **Pilot terms:** pilot restaurants get the standard trial — ₹0 for 30 days from their first publication, then the automatic pause unless a subscription is recorded (D-04). There is no separate pilot plan | Confirmed. **Open input:** a subscription price, if a pilot restaurant is to stay live after its day 30 (§2.4) | R25; R29; R30 |
| D-39 | **Billing:** payments and subscription status recorded manually; a payment gateway and recurring billing after prices and terms are set. Prices are never hard-coded | Confirmed | Handover; R5 |
| D-65 | The pilot success criteria in doc 08 are accepted, including the targets: must-pass criteria separate from improvement metrics (PB-9, PB-10 and PH-1–PH-4 are must-pass; PH-5–PH-10 and RV-8 are improvement metrics); onboarding effort separate from recurring effort; improvement metrics never block launch; counts and medians; QR-4 also passes for a 300-item test menu (snapshot ≤ 120 KB gzip, LCP ≤ 2.5 s); the final review after every restaurant has been live at least 4 weeks from its own first publication | Confirmed | R1 #59–66; R5; R25 |
| D-73 | **ON-4 scope:** the four-hour target is team menu-entry effort for menus up to 60 items, excluding photography and translation, which are reported separately with the total | Confirmed | R5 |
| D-66 | Photography in the pilot through both paths (restaurant-supplied and Menuly-captured); the team edits, previews, gets owner approval and uploads; originals and edited images kept; actual food only; no AI-generated substitutes | Confirmed | R1 #67–71 |
| D-22 | **Photography rights and payment.** In the pilot there is **no written photography agreement** and **no usage-rights record for Menuly-shot photos**; both are added before scaling (D-96) or when needed. Payment status is recorded; a photo is not published until its payment requirement is met, unless the founder approves an audited exception. Restaurant-supplied photos need the restaurant's recorded rights confirmation with evidence (e.g. accepted onboarding terms); no payment gate unless editing is a paid service. Restaurant ownership after payment is business intent only | Confirmed | R2; R4; R5; R29; R30 |
| D-52 | Items without an approved photo may be published with a neutral graphic placeholder; never a stock or AI food image | Confirmed | R5 |
| D-30 | **Image formats:** WebP with JPEG fallback; AVIF only by a later founder decision after benchmarks | Confirmed | R5 |

### 1.8 Pilot operations, privacy and legal

| ID | Decision | Status | Source |
|---|---|---|---|
| D-67 | Support hours Monday–Saturday, 9 AM–9 PM IST; a designated primary support contact; the founder is the technical escalation owner; critical incidents escalated immediately during support hours | Confirmed | R1 #72–75 |
| D-47 | **Out-of-hours emergency contact:** the founder by phone until a rota exists. Alarm emails go to `alerts@menuly.co.in` with a high-priority push notification on the founder's phone; the Let's Encrypt contact is `admin@menuly.co.in`. The out-of-hours path is tested before launch | Confirmed | R5; R25; R29 |
| D-68 | GitHub Issues for bugs, tasks, incidents and pilot feedback; Google Sheets for time logs, scorecards and operational tracking | Confirmed | R1 #76–77 |
| D-69 | A Pilot Operations Owner (the founder's nominee) runs weekly reporting, scorecards, completeness checks and summaries; the founder keeps product and technical decisions | Confirmed | R1 #78–80 |
| D-70 | The observability approach in doc 09 is accepted: logs in journald on the instance (14 days) plus daily archives in S3 (180 days); 1 custom metric, 3 CloudWatch alarms and an on-instance check (`menuly-watch`); no custom dashboard. The implementation checklist F is not complete | Confirmed | R1 #81–89, 92; R19; R22; R27 |
| D-49 | **Retention working values:** technical logs 180 days in `ap-south-1`; audit trails and approvals at least 3 years; billing and GST records per counsel and accountant | Confirmed as working values; counsel confirms them before scaling (D-96) | R1 #90–91; R5; R27; R29 |
| D-31 | **Churn and retention:** no deletion of restaurant data or photos until a counsel-approved retention policy exists; export on request. The `churned` status is set only manually by a Menuly Admin, with a reason; it behaves like a paused restaurant after its recovery period; a Menuly Admin can reactivate | Confirmed | R5; R25; R29 |
| D-23 | First pilot: restaurant-level QR opens and menu visits only; no dish, category or language views; no cross-restaurant or advertising profiles; minimal customer data; language use and dish browsing answered through interviews. **Later:** unique visitors estimated with device-local first-visit flags (no identifier leaves the device), only after a legal review | Confirmed | R1 #93–96; R4; R5 |
| D-71 | A legal review (DPDP, CERT-In, privacy notices, consent, retention, processors, incident obligations) is done **before Menuly scales beyond the pilot**, not before the pilot launch (D-96). Technical controls are never described as legal compliance | Confirmed | R1 #97–99; R29 |
| D-96 | **Pilot without legal review:** the founder runs the 10–15 restaurant pilot without legal counsel, a written photography agreement or a registered company. All legal work (the D-71 review, the D-22 agreement, the D-16 allergen check, final retention D-49 and D-31, the entity name D-33, terms) is done before scaling. Unchanged: no page or document claims legal compliance; later analytics still need a legal review first (D-23); the technical privacy and security controls stay; the public menu and the main site carry Menuly's own plain privacy notice and allergen disclaimer. The DPDP Act, CERT-In Directions and FSSAI rules apply regardless of size | Confirmed | R29 |
| D-72 | The pilot workbook is owned by a company-managed Google account; Sheets for reports and logs only; the lowest-cost suitable plan | Confirmed | R1 #100–104 |
| D-48 | **Google Workspace** for `menuly.co.in` on the lowest plan verified to support the domain, enforced 2-step verification and restricted external sharing: 2 seats (the founder and the Pilot Operations Owner) and free group addresses `alerts@`, `admin@`, `support@`; upgrade only on need | Confirmed. Set up by the founder (R30) | R5; R29; R30 |
| D-33 | **Brand:** "Menuly" is the product and brand name. No company is registered for now; the legal entity name comes with the legal work before scaling (D-96) | Confirmed (brand); entity name **Deferred** | R5; R29 |

## 2. Gates, checks and open items

### 2.1 Infrastructure validation gates (D-95)

| Gate | Validation | When | Status |
|---|---|---|---|
| V1 | The D-95 estimate entered in the AWS Pricing Calculator for `ap-south-1` and accepted by the founder (below ₹4,000 a month including GST; evidence in `prep/v1-d95/`) | Before the first `tofu apply` | Not completed |
| V2 | Technical validation (doc 10 §6) | Pre-launch rehearsal, after the first apply | Not completed |
| V3 | Benchmark on `t4g.small` with PostgreSQL on the instance: D-83 targets, QR-4 page budget, memory | Pre-launch rehearsal | Not completed |
| V4 | Recovery: reboot, EC2 automatic recovery, full rebuild with OpenTofu and restore within the 4 h RTO, Caddy certificate issuance (doc 10 §4.3) | Pre-launch rehearsal (T14) | Not completed |
| V5 | Database restore drill measuring RPO (≤ 1 h) and RTO (≤ 4 h) | Pre-launch rehearsal (T14); then quarterly | Not completed |
| V6 | Deploy, rollback and the automatic switch-back on a failed readiness check; deploy downtime recorded (no limit) | Pre-launch rehearsal (T14) | Not completed |
| V7 | Residual risks (doc 10 §7) signed off by the founder | Before the pilot launch (T15) | Not completed; the QR-6 availability risk is accepted (R29) |

### 2.2 Legal work (before scaling, D-96)

None of these is a pilot launch gate; each is done before Menuly scales beyond the pilot: the legal review (D-71); final retention by data category (D-49, D-31); a photography agreement and its review (D-22); the FSSAI allergen list and disclaimer check (D-16); the legal entity name in contracts and notices (D-33); later customer analytics (D-23, before any collection).

### 2.3 Verifications required by decisions

| Check | Decision | When |
|---|---|---|
| Google Workspace plan, price and admin features for `menuly.co.in` | D-48 | Done by the founder (R30); evidence with P10 |
| Caddy issues certificates for the apex, `app.` and `admin.`, and on demand only for slugs the API allows; renewal works; keys readable only by the Caddy user | D-95, D-87 | V2 |
| PostgreSQL 17 is packaged for Amazon Linux 2023 arm64 (otherwise 16); it listens on no network address; peer authentication only | D-95 | V2 |
| `t4g.small` memory and CPU credits hold during the D-83 photo batch; otherwise `t4g.medium` (still below the target) | D-95 | V3 |
| The uptime check detects a stopped API, a broken snapshot and a wrong restaurant name; its alarm fires on missing data | D-92 | V2 |
| CloudTrail records a `GetObject` on `logs/` and nothing for other prefixes | D-89 | V2 |
| Hourly dumps and daily snapshots exist; a restore meets RPO ≤ 1 h and RTO ≤ 4 h | D-27 | V5 |
| The Savings Plan covers the confirmed instance size before purchase | D-95 | T15 |
| The monthly bill stays below ₹4,000 including GST in the first pilot months | D-95 | Pilot |

### 2.4 Open items

| Item | Why it is open | Needed before |
|---|---|---|
| A subscription price, if a pilot restaurant is to stay live after its day 30 (D-93, D-39) | Without a recorded subscription the menu pauses at day 30; prices were planned after pilot validation | The first pilot restaurant's day 30 |
| T4 authorization | Recommended after the first `tofu apply` | T4 |
| Who writes and reviews the Kannada dashboard strings (D-28) | Both dashboards ship in Kannada before the pilot; no author or reviewer is named yet | T5 (first dashboard screens) |

No other founder decision is open. New questions found during implementation are added here and brought to the founder.
