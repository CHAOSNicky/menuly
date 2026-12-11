# 07 — Decision Register

**Last updated:** 2026-12-11, after the founder's decisions R9 (CloudTrail data events; D-82 extended to planned replacements).
**Rule:** an item is **Confirmed** only when the founder confirmed it explicitly. A selected direction does not complete its validation or legal gates; those are listed separately in §2 and are **not completed**.

**Sources:**
- **R1 #n** — numbered item *n* in the founder's first consolidated response (2026-12-10).
- **R2** — the founder's second consolidated response, "Consolidated Founder Decisions and Instructions" (2026-12-10).
- **R3** — the founder's first follow-up selections (2026-12-10). Superseded by R4/R5 where they differ.
- **R4** — the founder's corrections (2026-12-10).
- **R5** — the founder's final decision round (2026-12-10). Every R5 question stated that the chosen answer would be recorded as **Confirmed**; where an answer changed an earlier confirmed decision, the founder was asked to confirm the change explicitly.
- **R6** — the founder's answers to F1–F3 of the doc 10 §6 desk review (`prep/doc10-s6-desk-review.md`) and the four "small design gaps" requirements (2026-12-10). The designs that apply them are drafts for review in `prep/origin-resilience-design.md`.
- **R7** — the founder's answers on the five items R6 left open (2026-12-10): error-page wording, origin-certificate storage, deploy mechanism (with a cost condition), measurement conditions and QR behaviour during an outage.
- **R8** — the founder's message of 2026-12-11: SeaweedFS confirmed for local development and integration tests, and review questions on the three origin-resilience designs (which remain proposals until the founder approves them).
- **R9** — the founder's decisions of 2026-12-11: CloudTrail S3 data events kept, scoped to read-only `GetObject` on the CDN and origin log prefixes (D-89); the D-82 ≤ 30 s limit extended to planned instance replacements, with the old instance serving until the replacement is healthy and ready (D-82 amended). No T3 authorization.
- **R14** — the founder's approval of the three origin-resilience designs (2026-12-11), after clarification rounds R10–R13 (D-90). No T3 authorization.
- **R15** — the founder's documentation corrections (2026-12-11): the V6 test runs in design §3.9 are approved test requirements under D-90 (not run); T2 recorded as authorized and completed; T3 stays blocked until the founder has reviewed and explicitly accepted the V1 evidence and the doc 10 §6 desk review (D-24a).
- **R17** — the founder's acceptance of the doc 10 §6 desk review as the pre-T3 desk review (2026-12-11), and a V1 correction: the canary's three default Synthetics metrics are chargeable custom metrics. V1 not completed; T3 still blocked; no T3 authorization.
- **R18** — the founder's acceptance of the V1 input specification (2026-12-11, commit `9a98d9e`), with the instruction to run the calculator (Low, Expected, High), export the link and CSV/PDF and complete the comparison. Acceptance covers inputs only; V1 not completed; T3 still blocked; no T3 authorization.
- **V1 run (2026-12-11, not a founder round)** — the calculator evidence requested in R18 was produced: Low, Expected and High estimates with share links, CSV/PDF/JSON exports in `prep/v1-evidence/r18-inputs/` and the comparison with doc 10 §0 (`prep/v1-calculator-results.md`; inputs §7). Baseline totals Low 108.86, Expected 120.35, High 163.13 USD/month (calculator alone 105.24 / 116.21 / 151.50). **Awaiting the founder's review and acceptance; V1 not completed; T3 blocked; no T3 authorization.**
- **R19** — the founder's acceptance (2026-12-11) of the cost reductions R1–R8 proposed after the R18 calculator run, asking for a cost-effective phase 1: recorded as D-91. Item R8 (30-day log retention) is **held, not applied**, because it conflicts with the 180-day CERT-In retention that D-49 rests on (§2.4). The R18 calculator run is superseded as V1 evidence by a run with the R19 inputs. No T3 authorization.
- **R20** — the founder's acceptance (2026-12-11) of the V1 figures for the R19 inputs (`prep/v1-calculator-results.md`, commit `1fbbdd9`): **V1 passed**. D-91 item 8 decided as the cost-optimised compliant option: 30 days in CloudWatch Logs plus a daily export to S3 kept 180 days. No T3 authorization.

Status values: **Confirmed** · **Partly confirmed** · **Open** · **Superseded**.

**This register is the authoritative source for decision status.** Other documents, including the project overview in `00-handover.md`, must match it.

**P1 (documentation approval):** **Approved** by the founder on 2026-12-10. Approved documentation baseline: commit `3b9d9f6e091a0fd4c9fd7ab551f43958c2fd6446` on branch `claude/awesome-sagan-zkbsm5`. Scope as defined in `12-prerequisites-and-launch-gates.md` §1.1. Decisions confirmed later (R2, R4, R5) are recorded below. They are documentation decisions and **do not authorize implementation**. No implementation, infrastructure provisioning or T1/T2 work starts until the founder gives a separate go-ahead.

---

## 1. Confirmed decisions

### 1.1 Onboarding, access and security

| ID | Decision | Status | Source |
|---|---|---|---|
| D-06 | Only the Menuly internal team creates restaurant accounts during the 5–10 restaurant pilot. Owners receive invitations and set up their own access. Public self-registration can be added later without redesigning tenant management | Confirmed | R1 #1–3 |
| D-07 | Initial restaurant roles: Owner, Manager, Staff, with predefined permissions. Authorization is based on permission capabilities, never on hard-coded role checks, so custom permissions can be added later | Confirmed | R1 #4–5 |
| D-41 | **Phase 1 permission model.** **Owner:** full restaurant access, including pricing, users, approvals and publishing approval. **Manager:** manage menu, prices, availability and photos; cannot publish independently; cannot approve governed content. **Staff:** update **availability (and the unavailable display rule) and prices** (fast updates, audited); cannot publish, approve or edit governed content. **Menuly Admin:** manage restaurant setup, review content and translations, execute publication **only after Owner approval**; cannot bypass owner approval. Sensitive changes and publication actions are audited. Each user has an individual account. Authorization uses capabilities, not hard-coded role checks | Confirmed. **Amended by the founder in R5** (Staff may update prices), after an explicit question noting that this reverses the R4 correction | R2; R4; R5 |
| D-41a | **Internal roles seeded in Phase 1:** **Platform Owner** — all capabilities, plus internal users and roles, 2FA recovery and platform settings. **Menuly Admin** — restaurant setup and slugs (D-02), content and translation review, recording external approvals (D-12), approving the languages Menuly approves (D-51), publication and rollback only after Owner approval, pause/resume (D-04), targeted emergency purge (D-46), trial/service/payment/rights records. **Photographer** — photography jobs assigned to them, upload source and edited photos, complete the integrity checklist; no publish, approval or price changes. **Support** — read all restaurants; update prices and availability on a restaurant's request (audited); no publish, approval or content edits | Confirmed | R5 |
| D-08 | Platform Owner/Super Admin can access all restaurants. All internal team members can access all restaurants initially. The architecture supports future restaurant-level assignments and restrictions, enforced by backend APIs | Confirmed | R1 #6–7 |
| D-09 | Mandatory authenticator-app TOTP two-factor authentication for all internal team members, with secure recovery codes and recovery procedures | Confirmed | R1 #8 |
| D-50 | **Platform Owner account recovery.** At least two authorised Platform Owners. MFA mandatory for both. Emergency recovery codes stored securely offline. Recovery uses an audited administrative procedure. Super-admin credentials are never shared | Confirmed | R2 |
| D-36 | **Owner login:** email/password only in Phase 1; revisit phone OTP after the pilot with evidence | Confirmed | R5 |

### 1.2 Technology, architecture and AWS operations

| ID | Decision | Status | Source |
|---|---|---|---|
| D-57 | Go backend as a modular monolith; no premature microservices | Confirmed | R1 #9 |
| D-58 | React + TypeScript, PostgreSQL, S3 and CloudFront | Confirmed | R1 #10 |
| D-59 | AWS Mumbai (`ap-south-1`) | Confirmed | R1 #11 |
| D-60 | Redis only on a demonstrated need | Confirmed | R1 #12 |
| D-61 | Monorepo | Confirmed | R1 #13 |
| D-24 | **AWS architecture direction:** EC2 `t4g.small` initially, single-AZ, CloudFront → instance as a direct origin (no ALB initially); public application subnet with Elastic IP; RDS PostgreSQL Single-AZ in a private database subnet; CloudFront in front; private S3 buckets; OpenTofu; GitHub Actions with OIDC; AWS WAF deferred during the pilot; staging and production separated (D-80). Cost verification and technical validation (V1–V7) are **mandatory production gates** | Confirmed. **Gates V1–V7 not completed** (§2.1). The direction is not permission to provision | R2; R4 |
| D-24a | **Gate sequence:** V1 (Pricing Calculator) and a desk review of the doc 10 §6 checklist before staging is built (T3); V2–V6 executed on staging during T3–T14; production only after all seven gates pass with evidence | Confirmed. **Status (R15):** T3 is blocked. The founder has not yet accepted the V1 evidence (none exists yet) or the doc 10 §6 desk review (`prep/doc10-s6-desk-review.md`, draft); both need the founder's review and explicit acceptance, and T3 then still needs its own authorization. **Status (R17):** the doc 10 §6 desk review is **accepted** (2026-12-11, content of commit `f218e00`). V1 is still not completed or accepted, so **T3 remains blocked** and still needs its own authorization. **Status (R18):** the V1 input specification is accepted (commit `9a98d9e`); the calculator figures, exports, comparison and their acceptance are outstanding; T3 remains blocked. **Status (V1 run, 2026-12-11):** the calculator figures, exports and comparison now exist (`prep/v1-calculator-results.md`) and **await the founder's acceptance**; V1 is not completed; T3 remains blocked. **Status (R19):** the founder did not accept the R18-input figures and asked for phase-1 cost reductions (D-91); V1 was re-run with the R19 inputs (baseline totals 63.58 / 73.50 / 113.00 USD/month, `prep/v1-calculator-results.md`). **Status (R20):** the founder **accepted the V1 figures: V1 passed.** Both pre-T3 items (V1 and the §6 desk review) are now accepted; **T3 still needs the founder's separate explicit authorization** and is not authorized | R5; R15; R17; R18 |
| D-24b | **Infrastructure details:** staging has the same shape as production (EC2 + RDS) and is **stopped when idle**; production RDS class **`db.t4g.small`**; application secrets in **SSM Parameter Store** (SecureString, KMS); origin HTTPS certificate from **Let's Encrypt via DNS-01 through Route 53** on an origin hostname, cached in SSM so a replacement instance reuses it, renewal monitored (validated in V4) | Confirmed. **Amended by D-24c (R7):** the origin certificate and key are stored in Secrets Manager, not SSM. **Amended by D-91 (R19):** production and staging RDS class `db.t4g.micro` (was `db.t4g.small`); the staging Elastic IP is allocated only while staging runs | R5; R19 |
| D-24c | **Origin certificate and private key storage:** **AWS Secrets Manager**, one secret per environment (certificate chain and key together), encrypted with the environment's KMS key; readable only by the API task role and writable only by the certificate-renewal function (ACME DNS-01, Route 53 permission limited to the `_acme-challenge` record); a resource policy denies every other principal; OpenTofu creates the secret without a value, so the key is never in GitHub or OpenTofu state. Other application secrets stay in SSM Parameter Store (D-24b). Design: `prep/origin-resilience-design.md` §2 | Confirmed | R7 #2 |
| D-80 | **Environment separation:** staging and production in **one AWS account**, separated by VPC, resources, tags, IAM roles and boundaries, separate OpenTofu state and separate GitHub OIDC roles. Residual risk accepted for recording: an IAM or OpenTofu mistake could reach production (doc 10 §12–13) | Confirmed | R5 |
| D-74 | **AWS identity and access:** IAM Identity Center with individual identities and mandatory MFA; no shared human credentials; GitHub OIDC with separate staging and production roles | Confirmed | R2 §3 |
| D-75 | **Deployment:** production deployments through SSM Run Command; no SSH deployment; immutable ECR image digests; manual production deployment approval; database migrations as a controlled, separate migration job; backward-compatible expand/contract migrations | Confirmed. **Amended by D-75a (R7)** for the deploy mechanism | R2 §3 |
| D-75a | **Deploy mechanism under ECS on EC2 (D-81):** GitHub Actions (OIDC, manual approval for production) registers a task definition pinned to the image digest and updates the ECS service; migrations run as a one-off ECS task before the new version; SSM Run Command remains for operations and the post-deploy readiness check. No SSH; all other D-75 terms unchanged. **Condition set by the founder:** ECS must not cost more than running the same containers on plain EC2 (verification in §2.3) | Confirmed, with the cost condition | R7 #3 |
| D-76 | **Security maintenance:** ECR image scanning; Dependabot; Systems Manager Patch Manager. GuardDuty, Inspector, AWS Config and Cost Anomaly Detection deferred | Confirmed | R2 §3 |
| D-77 | **Testing:** staging smoke tests, Playwright critical journeys, k6 load and stress testing | Confirmed | R2 §3 |
| D-78 | **Monitoring, incidents and cost:** CloudWatch monitoring and alerting; incident response and recovery procedures; cost tagging, monthly cost review and AWS Budgets | Confirmed | R2 §3 |
| D-79 | **Persistence:** no routine EBS snapshots for application instances; instances rebuilt from infrastructure definitions and versioned images; persistent data only in RDS and S3 | Confirmed | R2 §3 |
| D-27 | **Backup and recovery targets:** RDS point-in-time recovery 14 days; RPO ≤ 15 min; RTO ≤ 4 h; Single-AZ for the pilot; Multi-AZ reconsidered after the pilot on measured needs; restore drills compare measured RPO/RTO with these targets | Confirmed | R5 |
| D-81 | **Container runtime on the instance:** API and worker run as two **ECS tasks on the EC2 instance** (ECS on EC2; no Fargate, no load balancer), each with its own IAM task role; instance metadata hop limit 1 so containers cannot use the instance role. Applies D-24; resolves desk review F1. **Cost condition (R7):** no extra cost compared with plain EC2 | Confirmed (cost condition verified in V1/V3, §2.3) | R6 (F1); R7 #3 |
| D-82 | **Outage limit for deploys and planned instance replacements:** a brief dashboard outage is accepted **only if the measured outage is ≤ 30 s**. **Deploys:** if longer, a local container switch (start new, check readiness, switch, keep old for rollback) is built; measured in V6. **Planned instance replacements (R9):** the old instance keeps serving traffic until the replacement is healthy and ready; the one-instance Auto Scaling group temporarily runs two instances (launch before terminate) and is returned to one afterwards; a replacement whose measured cutover outage exceeds 30 s, or that does not become ready, is rolled back to the old instance and is **not** a successful replacement; measured in V4. Unplanned replacements (instance failure) cannot keep the old instance serving and use the D-83 target instead. Mechanism: `prep/origin-resilience-design.md` §3.5 **[R]**, including applying reboot-requiring OS patches by planned replacement. Resolves desk review F2 | Confirmed (amended R9; measurements pending, V4/V6) | R6 (F2); R9 #2 |
| D-83 | **Performance and recovery targets (pass/fail for V3 and V4):** (1) **instance replacement ≤ 10 min**, measured on staging with production shape and the image already in ECR, from instance termination (or failed status check) until `/health/ready` returns 200 on the new instance **and** a dashboard API request through CloudFront returns 200; 3 runs, pass if the maximum ≤ 10 min. (2) **60-photo batch ≤ 15 min**: 40 × 12 MP JPEG, 15 × 24 MP HEIC, 5 × 48–50 MP HEIC uploaded together by one user, from the last upload confirmed until the last rendition stored; run once with a full and once with an empty CPU credit balance; pass if both ≤ 15 min. (3) **API p95 < 1.5 s during the batch**: k6 at 5 requests/s on dashboard read endpoints through CloudFront for the whole batch, uploads excluded, cross-checked in the API metrics | Confirmed | R6 (F3); R7 #4 |
| D-84 | **Health endpoints:** `/health/live` confirms the application process is alive; `/health/ready` confirms the application is ready to receive requests and its critical dependencies are available. The replacement mechanism verifies readiness before it considers a new instance healthy | Confirmed (requirement). Endpoints built in the repository; replacement design approved (D-90), not built; validated in V4 | R6 |
| D-85 | **Static error page** hosted separately from the EC2 application (S3, served through CloudFront), so customers and restaurant owners see a clear message when the origin is unavailable | Confirmed (requirement). Pages built in the repository; hosting design approved (D-90), not built. English wording as drafted confirmed (R7); Kannada, Hindi and Tamil versions to be reviewed before the pilot **[R]** (D-17/D-51) | R6; R7 #1 |
| D-86 | **Public menu fallback:** preserve the last successfully published menu snapshot; appropriate CloudFront caching and error handling; evaluate stale-content serving during origin failures; test with an intentionally expired or evicted cache entry; serve the public menu during an origin outage where technically supported. Extends D-46 | Confirmed (requirement). Design (S3 fallback copy + CloudFront origin failover) approved (D-90), not built; tests in doc 12 G6. **QR during an outage (R7, accepted):** `/q/{code}` serves a fallback page that leads to the current menu instead of the 302 in D-03, and those opens are counted from CloudFront logs instead of the API log | R6; R7 #5 |
| D-87 | **Origin certificate and private key:** access restricted to the required deployment and application processes; private keys never in GitHub repositories or source code (CI check `make secrets-scan`). Storage: Secrets Manager (D-24c) | Confirmed | R6; R7 #2 |
| D-91 | **Phase-1 cost reductions (R19):** (1) production RDS class **`db.t4g.micro`** instead of `db.t4g.small` (amends D-24b); V3 checks memory, connections and CPU credits, and an instance-class change to `db.t4g.small` is the upgrade path; (2) uptime canary every **15 min** instead of 5 (doc 09 §5.5; doc 08 QR-6 measured with it); (3) about **12 custom metrics** (V1 inputs §2d); other measurements stay as structured log fields and ops-table rows; (4) **no custom CloudWatch dashboard** in phase 1: saved Logs Insights queries and the automatic service dashboards instead (doc 09 §6.1); a dashboard is a phase 2 item; (5) **12 CloudWatch alarms** instead of 24 (doc 09 §7.2); backups are alerted by an RDS event notification instead of an alarm; (6) the **staging Elastic IP is allocated when staging starts and released when it stops**, and the `origin.staging.` record is updated at start; while staging runs, the D-84 reassociation and the V4 rehearsals are unchanged (amends D-24b and, for staging only, the D-90 design; design §1); (7) staging RDS `db.t4g.micro`, so staging keeps the production shape. Considered and rejected in the same round: PostgreSQL on the instance (high maintenance, own backups and PITR, conflicts with the replaceable instances of D-90). (8) CloudWatch log retention **30 days**, with a **daily export to the environment's logs bucket in S3 (`cloudwatch/` prefix, 180-day lifecycle, `ap-south-1`)** so a rolling 180 days stays available in India (D-49, CERT-In; doc 09 §5.2); first held because 30 days alone conflicted with D-49, then decided in R20 as the cost-optimised compliant option | Confirmed (items 1–7 R19; item 8 R20). R19 V1 run: Expected total 73.50 USD/month (was 120.35), accepted by the founder (R20; V1 passed) | R19 |
| D-90 | **Origin-resilience designs approved:** the three mechanisms in `prep/origin-resilience-design.md` at commit `f29e4f870738ee92cc49d1de807793e75f2847e3`: (1) ECS operations and readiness verification (§3: ECS layout, deploy, rollback, unplanned and planned instance replacement with the 30 s cutover gate, placement, probe measurement `N.c` − `L.s`, old-instance protection, reconciliation, network-interface rule, deploy outage budget and V6 measurement, image cache and cleanup); (2) error-page hosting (§4.2); (3) public menu and QR fallback (§5). **Design approval only:** no T3, provisioning, production deployment or feature development is authorized; assumptions A1–A19 and all validation gates (V1–V7, G6) stay open until their tests pass; the required T4 shutdown change (20 s → 10 s) is still to be made. The V6 test requirements in §3.9 (staging with production shape, k6 dashboard load at 5 requests/s, 3 runs, each ≤ 30 s) are approved test requirements under D-90 (clarified R15); they have not been run. **Amended for staging by D-91 item 6 (R19):** the staging Elastic IP exists only while staging runs (design §1, R19 row) | Confirmed (design); not built, not validated | R14; R15; R19 |
| D-89 | **CloudTrail S3 data events:** kept, **read-only `GetObject` only**, scoped by advanced event selectors to the CDN and origin log prefixes (`cloudfront/`, `origin/`) of each environment's logs bucket, because those logs contain visitor IP addresses and every access must be auditable. **No** object-level logging on any other bucket or prefix (not account-wide, not the trail's own `cloudtrail/` files). Management events as before (D-70) | Confirmed | R9 #1 |
| D-88 | **Local S3-compatible storage:** **SeaweedFS** for local development and integration tests (docker compose; `testcontainers-go`). AWS staging and production use **real Amazon S3**. S3 behaviour that matters for security or correctness (presigned upload limits, versioning, origin access control, origin failover, conditional writes) is proven on staging against real S3, never only locally. Resolves desk review F4 | Confirmed | R8 |
| D-26 | **Error tracking:** Sentry free Developer plan alongside CloudWatch **only if** current limits, terms and privacy settings are verified (one user, PII off, sampling); otherwise CloudWatch only. No paid plan without founder approval. CloudWatch logging does not wait | Confirmed (verification pending, §2.3) | R2; R5 |

Note on D-74–D-79: the founder described these as previously agreed. No earlier record existed in this repository, so they are recorded from R2.

### 1.3 Domains, URLs, cookies and QR

| ID | Decision | Status | Source |
|---|---|---|---|
| D-01 | Parent domain `menuly.co.in`. Main website `menuly.co.in`; restaurant dashboard `app.menuly.co.in`; internal dashboard `admin.menuly.co.in`; public menus `{restaurant-slug}.menuly.co.in`. HTTPS everywhere. Secure, host-only, HttpOnly cookies. Restaurant-dashboard and internal authentication boundaries are separate. Dashboard cookies are never shared with public restaurant subdomains (mitigations in `03-system-architecture.md` §4) | Confirmed | R1 #16–21 |
| D-03 | Permanent short QR links (`menuly.co.in/q/{code}`) that redirect to the current menu URL. QR identity is permanent even if the menu URL changes. Visits are counted when the redirect link is opened; camera scans that never open the link are not counted | Confirmed. Outage exception: D-86 (R7) | R1 #39–41 |
| D-02 | **Slugs.** Menuly Admin controls slug creation and changes. Unique; checked against a reserved-word list. Lowercase letters, numbers and hyphens; **3–40 characters; no leading, trailing or consecutive hyphens**. A changed slug permanently redirects the old URL to the new URL. Old slugs are never reused, including after restaurant closure | Confirmed | R2; R5 |
| D-45 | **Staging hostnames.** Public menu `{slug}.staging.menuly.co.in`; dashboard `app.staging.menuly.co.in`; admin `admin.staging.menuly.co.in`; main site and QR links **`staging.menuly.co.in`** and **`staging.menuly.co.in/q/{code}`**. Staging has its own wildcard TLS certificate (covering `staging.menuly.co.in` too). `staging` is a reserved restaurant slug | Confirmed | R2; R5 |
| D-54 | **Main website:** simple static placeholder at `menuly.co.in` with contact details and privacy notice; a full marketing site is outside the engineering thin release | Confirmed | R5 |
| D-34 | **Indexing:** public menus indexable by default with a per-restaurant setting; paused or unpublished menus are never indexed | Confirmed | R5 |
| D-38 | **"Powered by Menuly":** small, unobtrusive footer mark on public menus linking to `menuly.co.in` | Confirmed | R5 |

### 1.4 Menu, pricing, fields, offers and allergens

| ID | Decision | Status | Source |
|---|---|---|---|
| D-14 | Each item has a **collection** of non-selectable price entries, not a single price field. "Price on request" is supported. Restaurant tax display setting: inclusive, exclusive or not specified. No customer-side size selection, customization or ordering in Phase 1 | Confirmed | R1 #22–26 |
| D-43 | **Price labels.** Standard labels Half, Full, Regular, Large, Plate, Single, Double, plus restaurant-defined custom free-text labels. Maximum **six** entries per item. Every entry requires a valid price: **an amount above ₹0**. **A single entry may be unlabelled; with 2–6 entries every entry has a label.** Chosen labels are preserved on the public menu. "Variant" means a display-only labelled price, never a customer selection | Confirmed | R2; R5 |
| D-44 | **Field ownership.** Core menu structure is platform-controlled (the platform defines fields and validation): item name, description, category, price, variants, availability and photo references. Restaurant users edit content within validation rules and their permissions. Publishing status, translation approval and audit metadata are Menuly-managed. **Classification of the remaining fields (PRD §4.2):** visibility of items already in the published baseline, unavailable display mode and tax display are fast-update fields; category names, category and item order, moving items between categories, featured sections and contact details/address/social links need no owner approval and go public at the next internal publish; the restaurant description is governed (owner approval); a new item or category becomes public only at a full publish once its governed content is approved | Confirmed | R2; R5 |
| D-15 | **One menu per restaurant** in Phase 1; categories cover sections such as breakfast or beverages | Confirmed | R5 |
| D-16 | Central, reviewed allergen list with three explicit states: contains tracked allergens / restaurant confirms none / not provided (never shown as "no allergens"). **Tracked list:** the allergen groups in India's FSSAI labelling regulations — cereals containing gluten, crustaceans, milk, eggs, fish, peanuts, tree nuts, soybeans, sulphites (≥ 10 mg/kg). **Dietary classification:** veg / non-veg / egg. **"Jain-friendly" and "Vegan"** are extra attributes, set only when the restaurant confirms them (owner approval) | Confirmed. **Check (open):** counsel confirms the list against the regulations in force (§2.2) | R1 #49–50; R5 |
| D-19 | **Filter and taste tags:** platform-maintained vocabulary (e.g. spicy, sweet), translated once; revisit after the pilot. Filters ship later in Phase 1 | Confirmed | R5 |
| D-20 | **Combos and offers — discount pricing, display only, in the pilot (thin release):** an offer shows the original price and the offer price, with optional validity dates, and is hidden automatically when it expires. No ordering or selection. Offer prices are governed content (owner approval, then internal publish) | Confirmed | R5 |

### 1.5 Content approval and publishing

| ID | Decision | Status | Source |
|---|---|---|---|
| D-10 | Content-sensitive changes need owner approval: item names, descriptions, ingredients, dietary/allergen information, portion information, photographs, translations and branding (and offer prices, D-20). Authorized restaurant users update prices and availability directly. Translations in languages the owner did not select are approved by Menuly (D-51). Remaining fields per D-44 | Confirmed | R1 #27–28; R2; R5 |
| D-11 | Owner edits also need explicit approval: "Save Changes & Approve" or "Save as Draft". Approver identity, timestamp, exact approved version and audit history are recorded | Confirmed | R1 #29–30 |
| D-13 | Approval and publishing are separate. Owner approval never publishes automatically. An authorized Menuly internal user (Platform Owner or Menuly Admin) explicitly publishes, only after Owner approval | Confirmed | R1 #31–33; R4 |
| D-42 | **Publishing scope:** all currently approved content together; content awaiting owner or Menuly approval excluded; changes reviewed before publication; the live menu unchanged until the new publication succeeds; versions and audit history recorded | Confirmed | R2 |
| D-62 | Every publication creates an immutable, versioned snapshot. Public menus read only the latest published snapshot. Drafts and approved-but-unpublished content never become public. Previous snapshots are retained for rollback | Confirmed | R1 #34–36 |
| D-63 | A fast-update workflow publishes price and availability changes (and the other fast-update fields in D-44) without leaking drafts or approved-but-unpublished content | Confirmed | R1 #37; R5 |
| D-12 | Authorized internal employees record external approvals (including WhatsApp) with evidence: owner as approver, evidence, approval time, exact approved version, recording employee. The employee is never the approver | Confirmed | R1 #38 |
| D-46 | **Stale menu and emergency purge:** during an origin outage the last published cached menu is served for up to **24 hours**. Menuly Admin can trigger a **targeted**, audited CloudFront invalidation for emergencies (incorrect prices, harmful content, serious compliance issues). Broad `/*` invalidation is not the normal process | Confirmed | R2 |
| D-21 | **Preview delivery:** previews in the restaurant dashboard plus expiring signed links; approval only in the dashboard or through the recorded external-approval process (D-12) | Confirmed | R5 |
| D-35 | **Owner notifications:** email for the pilot; WhatsApp/SMS reconsidered after the pilot | Confirmed | R5 |
| D-40 | **Internal work assignment:** simple assignee fields on photography jobs, review requests and restaurants; queues filter by assignee | Confirmed | R5 |

### 1.6 Languages and templates

| ID | Decision | Status | Source |
|---|---|---|---|
| D-64 | English, Kannada, Hindi and Tamil. AI translations are drafts only and never auto-publish. The Menuly team reviews translations. Per-language approval status and audit history are kept | Confirmed | R1 #43–47 |
| D-53 | English, Kannada, Hindi and Tamil are Phase 1 languages; the English-only recommendation is superseded; multilingual support is not a later-phase feature. The documents include translations in the thin release (step T8a) | Confirmed | R2 |
| D-17 | English is the canonical source language. Kannada, Hindi and Tamil are separate translations. An English change marks affected translations as potentially outdated; they must be reviewed and approved again before publication | Confirmed | R2 |
| D-18 | If a translation is not approved, the English dish name is shown. No automatic transliteration; manually reviewed transliteration allowed. An unapproved AI translation is never shown. An outdated or unapproved translation is excluded from the next publication and the item shows English in that language; publication is not blocked (derived from D-17, D-18, D-42) | Confirmed | R2 |
| D-51 | During onboarding the owner selects the languages they can personally review and approve. Menuly reviews and approves the rest. Each language has its own approval status. Changes to the selection are audited. Only approved languages are published | Confirmed | R2 |
| D-28 | **Dashboard UI language:** **both dashboards (restaurant and admin) in English and Kannada, before the pilot** (thin release). Public menus stay in four languages | Confirmed | R5 |
| D-25 | **AI provider:** chosen through a bake-off on real restaurant menus and translations; AI output always reviewed and never auto-published; the team drafts translations until a provider is chosen | Confirmed | R5 |
| D-37 | **Templates:** Phase 1 has **3–5 templates**, designs supplied by the founder's team; **two are built before the pilot** (thin release), the rest after; each template's fonts are paired with tested Kannada, Devanagari and Tamil fonts | Confirmed | handover; R5 |
| D-32 | **Public menu rendering:** single-page app reading the published snapshot, with a pre-rendered fallback page; the snapshot stays the source of truth | Confirmed | R5 |

### 1.7 Build order, trial, subscription, pilot and photography

| ID | Decision | Status | Source |
|---|---|---|---|
| D-29 | Thin end-to-end release first: internal team creates the restaurant account → team enters the menu → owner reviews and approves → Menuly publishes → customer scans the QR and views the menu. The build order does not cancel the remaining Phase 1 requirements | Confirmed | R1 #51–53 |
| D-05 | Free trial of **30 days** from the restaurant's **first successful menu publication**; later publications do not restart it; the first-publication timestamp is recorded | Confirmed | R1 #54–57 |
| D-04 | **Trial expiry and recovery.** After the 30-day trial the public menu is paused; the existing QR keeps working and shows a neutral paused page; the dashboard becomes read-only; data and photographs are preserved; a **30-day recovery period** follows in which the restaurant can subscribe and reactivate without rebuilding; permanent deletion follows a separate retention and legal policy (D-31). **D-04a:** the pause is **automatic at day 30, always** (including the pilot); **no extensions**. **D-04b:** when the recovery period ends without a subscription, the menu **stays paused** and the dashboard read-only, data is kept, and a Menuly Admin can still reactivate; deletion only under the retention policy. **D-04c (lapsed paid subscription):** a **7-day grace period** with the menu live and notices to the owner, then the same pause as trial expiry (neutral page, read-only dashboard, data kept, 30-day recovery) | Confirmed | R2; R5 |
| D-39 | **Billing:** payments and subscription status recorded manually first; a payment gateway and recurring billing are chosen after pricing and terms are set | Confirmed | R5 |
| D-65 | Pilot success criteria in `08-pilot-success-criteria.md` accepted, including the targets. Must-pass criteria separate from improvement metrics; onboarding effort separate from recurring effort; improvement metrics never block launch; counts and medians; final review after every restaurant has been live ≥ 4 weeks from its own first publication. **R5:** the newly proposed criteria are confirmed — PB-9, PB-10 and PH-1–PH-4 are must-pass launch criteria; PH-5–PH-10 and RV-8 are improvement metrics; usability tasks T7–T8 are part of the script | Confirmed | R1 #59–66; R5 |
| D-73 | **ON-4 scope:** the four-hour target = team menu-entry effort for menus of up to 60 items, **excluding photography and translation**; photography and translation effort are reported separately; total onboarding effort is also reported | Confirmed | R5 |
| D-66 | Photography in the pilot through both paths (restaurant-supplied and Menuly-captured); team edits, previews, obtains owner approval and uploads; originals and edited images retained; actual food only; no AI-generated substitutes | Confirmed | R1 #67–71 |
| D-22 | **Photography rights and payment.** Agreement signed before a shoot (usage rights, ownership or licensing, editing permissions, permitted publication). Payment status and usage-rights status recorded separately. Photos may be uploaded and reviewed before payment, but are not published until payment and usage-rights requirements are met. Exceptions need explicit founder approval and an audit record (a waived payment is an exception). Restaurant ownership after payment is **business intent only**, subject to the signed agreement and counsel. **D-22a (restaurant-supplied photos):** the restaurant's recorded confirmation that it holds the rights, with evidence (e.g. accepted onboarding terms); no payment gate unless editing is a paid service | Confirmed as business direction. **Legal gate (open):** counsel reviews the agreement wording and rights before the first pilot photography publication | R2; R4; R5 |
| D-52 | **Items without an approved photo** may be published with a neutral graphic placeholder; never a stock or AI food image | Confirmed | R5 |
| D-30 | **Image formats:** WebP primary with JPEG fallback. AVIF only by a new founder decision after real benchmarks show meaningful savings and compatibility is handled | Confirmed | R5 |

### 1.8 Pilot operations, tracking, privacy and legal

| ID | Decision | Status | Source |
|---|---|---|---|
| D-67 | Support hours Monday–Saturday, 9 AM–9 PM IST; designated primary support contact; founder is technical escalation owner; critical incidents escalated immediately during support hours | Confirmed | R1 #72–75 |
| D-47 | **Out-of-hours emergency contact:** the founder by phone for critical incidents until a rota exists; tested before launch | Confirmed | R5 |
| D-68 | GitHub Issues for bugs, tasks, incidents and pilot feedback; Google Sheets for time logs, scorecards and operational tracking | Confirmed | R1 #76–77 |
| D-69 | A Pilot Operations Owner (founder's nominee) runs weekly reporting, scorecards, completeness checks and summaries; the founder keeps product and technical decisions | Confirmed | R1 #78–80 |
| D-70 | Observability approach in `09-pilot-observability-plan.md` accepted. The implementation checklist (F) is **not** complete | Confirmed. **Amended by D-91 (R19):** canary every 15 min, about 12 custom metrics, 12 alarms, no custom dashboard in phase 1 | R1 #81–89, 92; R19 |
| D-49 | **Retention working values:** technical logs 180 days in `ap-south-1`; audit trails and approvals at least 3 years; billing/GST records per counsel and CA | Confirmed as working values. **Legal gate (open):** counsel confirms final retention by data category before launch. **R20:** technical logs still kept 180 days in `ap-south-1`: CloudWatch Logs holds 30 days and a daily export keeps 180 days in S3 (D-91 item 8) | R1 #90–91; R5; R19; R20 |
| D-31 | **Churn retention:** no deletion of restaurant data or photos until a counsel-approved retention policy exists; export offered on request | Confirmed | R5 |
| D-23 | First pilot: restaurant-level QR opens and menu visits only; no dish, category or language views; no cross-restaurant or advertising profiles; minimal customer data; language usage and dish-detail browsing answered **through interviews only**. **Later stages (D-23 B):** unique visitors estimated with device-local first-visit flags (no identifier leaves the device), **only after legal review** | Confirmed | R1 #93–96; R4; R5 |
| D-71 | Legal review (DPDP, CERT-In, privacy notices, consent, retention, data processing, incident obligations) is arranged by the founder and is a **launch prerequisite**. Technical controls alone are never described as legal compliance | Confirmed | R1 #97–99 |
| D-72 | Pilot workbook owned by a company-managed Google account; Sheets for reports and logs only; prefer the lowest-cost suitable plan | Confirmed | R1 #100–104 |
| D-48 | **Google Workspace:** 2–3 seats on the lowest plan **verified** to support the `menuly.co.in` domain, enforced 2-step verification and restricted external sharing; upgrade only on need | Confirmed (verification pending, §2.3) | R5 |
| D-33 | **Brand:** "Menuly" is the product and brand name | Partly confirmed. **Open input:** legal entity and contracting name, supplied before legal documents and agreements are finalised | R5 |

## 2. Gates, checks and remaining inputs (none completed)

### 2.1 Infrastructure validation gates (D-24, sequence D-24a)

| Gate | Validation | When |
|---|---|---|
| V1 | Verify estimated costs in the AWS Pricing Calculator for `ap-south-1` | Before T3. **Passed (R20, 2026-12-11):** the founder accepted the R19-input figures in `prep/v1-calculator-results.md` (Expected 73.50 USD/month); the R18-input evidence is superseded |
| V2 | Technical validation (doc 10 §6) | Desk review before T3; executed on staging T3–T14 |
| V3 | Benchmark the application and image processing on `t4g.small` | Staging (T3, T9) |
| V4 | EC2 replacement and recovery against the D-83 target, incl. readiness-gated Elastic IP reassociation (D-84), origin HTTPS certificate from Secrets Manager (D-24b, D-24c) and public menu fallback during the outage (D-86) | Staging (T3, T14) |
| V5 | Database recovery measuring actual RPO and RTO against D-27 | Staging (T14) |
| V6 | Application rollback | Staging (T14) |
| V7 | Residual risks documented (doc 10 §13) | Before production (T15) |

### 2.2 Legal gates

| Gate | Decision | When |
|---|---|---|
| Legal review: DPDP, CERT-In, privacy notices, consent, processors and transfers, incident obligations | D-71 | Launch (G2) |
| Final retention by data category | D-49, D-31 | Launch |
| Photography agreement wording and rights | D-22 | Before the first pilot photography publication |
| Allergen list against current FSSAI regulations; allergen disclaimer wording | D-16 | Before T7 build freeze / launch |
| Legal entity and contracting name | D-33 | Before legal documents and agreements |
| Later-stage analytics (first-visit flags) | D-23 B | Before any later customer analytics |
| Sentry data transfer, if Sentry is used | D-26 | Before Sentry is enabled |

### 2.3 Verifications required by confirmed decisions

| Check | Decision | When |
|---|---|---|
| Sentry free plan: current limits, terms and privacy settings verified; otherwise CloudWatch only | D-26 | Before T13 error-tracking integration |
| Google Workspace plan, price and admin features verified for `menuly.co.in` | D-48 | Before the pilot workbook (T13) |
| Let's Encrypt DNS-01 issuance, renewal by the rotation function, pickup without restart, and denial for every role except the API task role | D-24b, D-24c | V4 |
| ECS adds no AWS charge compared with plain EC2: EC2 launch type only (no Fargate, no ECS Managed Instances), no load balancer, Container Insights off, ECS-optimized AMI. The AWS pricing page states no additional charge for the EC2 launch type (checked 2026-12-10); confirm in the calculator | D-75a, D-81 | V1 |
| The ECS agent's memory and CPU overhead fits on `t4g.small` together with the API and worker; if it would force a larger instance, the cost condition fails and the choice returns to the founder | D-75a, D-81 | V3 |
| Measured deploy outage ≤ 30 s by the independent probe through CloudFront, covering old-task shutdown, ECS stop-to-start, startup, readiness and CloudFront reconnection (3 runs; design §3.9), otherwise build the local container switch | D-82 | V6 |
| Planned replacement: old instance serves until the new one is ready; measured cutover ≤ 30 s (3 runs); a forced failure (readiness timeout, cutover over 30 s) rolls back to the old instance and leaves the group at one instance; a run interrupted at each phase is reconciled to the steady state; instances use only their primary network interface, and the old instance keeps outbound access after the Elastic IP moves (design §3.8) | D-82 | V4 |
| CloudTrail records a `GetObject` on `cloudfront/` and `origin/` and records nothing for objects in other buckets or prefixes | D-89 | V2, F17 |
| Origin failover to the menu fallback copy with a warm, an expired and an evicted cache entry | D-86 | V4, G6 |

### 2.4 Open decisions

- **D-89 scope for exported application logs (raised R20).** The daily export (D-91 item 8) puts application, RDS and Session Manager logs in the logs bucket under `cloudwatch/`. They contain user and restaurant IDs and, on authentication endpoints, IP addresses. D-89 records read-only `GetObject` data events only on `cloudfront/` and `origin/` and says no other prefix. By D-89's own reason (logs with IP addresses must have auditable access), `cloudwatch/` should be added; cost is negligible (reads happen only during investigations). **Recommendation: add `cloudwatch/` to the D-89 selectors.** Founder to decide; until then D-89 stands as written.

Otherwise none, except the open input in D-33 (legal entity name). The CloudTrail data-events question raised in R8 was decided in R9 (D-89). New questions found during implementation are added here and brought to the founder.

## 3. Superseded statements

| Where | Old statement | Replaced by |
|---|---|---|
| Original handover (`archive/00-handover-original.md`) §3, §6.1, §10.2, §11.1, §20, §24 | 7-day free trial | 30-day trial from first successful publication (D-05) and D-04. Note: the first founder response referred to a "previous 15-day decision"; no 15-day value appears in any repository document |
| `01-discovery-review.md` C7, earlier PRD FR-13.1, DB `plans.trial_days DEFAULT 7` | 7-day trial | 30 days |
| Original handover §1 | The handover is "the current source of truth" | This register is authoritative; `00-handover.md` is the current overview; the original is archived verbatim |
| Original handover §7.2, §24 (and earlier PRD FR-7.10 "[C]") | Restaurant owns the photographs after payment (confirmed) | Business intent only, subject to the signed agreement and counsel (D-22) |
| Original handover §8.6, §11.1 | Owner approves all translations | Owner approves selected languages; Menuly the rest (D-51) |
| Original handover §22 | Are descriptions required in all four languages before publication? | No: English fallback (D-18) |
| Original handover §3 "Owner can manage branding settings" | Branding changes directly by owner | Branding governed: owner approval, Menuly publish (D-10) |
| Earlier D-11 / D-13 recommendations | Owner's save is approval; auto-publish on approval | Explicit approval choices; explicit internal publish after Owner approval |
| Earlier D-53 recommendation, `08` §1, `12` P18 | English-only thin release | Four languages in the thin release (D-53) |
| Earlier D-28 recommendation | English-only dashboards | Both dashboards in English and Kannada before the pilot (D-28) |
| Earlier D-37 recommendation | One template in the thin release | Two templates before the pilot; 3–5 in Phase 1 (D-37) |
| Earlier D-20 recommendation | Combos and offers as a section only, after the pilot | Display-only discount offers in the pilot (D-20) |
| Earlier `06` L1 | Translations after the pilot | Translations in the thin release (T8a); AI drafts after the bake-off (D-25) |
| `11` §E proposal; R3 selection for D-04a | Grace period before pause; manual pause in the pilot; extensions by agreement; 12 months paused | Automatic pause at day 30, no extensions, 30-day recovery, then stay paused (D-04) |
| R2 D-41 wording and R4 correction | Staff cannot change prices | Staff may update prices (D-41 amended, R5) |
| Earlier `04` §6.1 proposal | Five internal roles incl. Operations and Content editor | Four seeded roles: Platform Owner, Menuly Admin, Photographer, Support (D-41a) |
| Earlier `03` §7.3 | Emergency purge of `/api/public/*` for every host | Targeted, audited purge (D-46) |
| Earlier D-24 (open) and doc 10 comparison | ECS Fargate vs EC2; Terraform/OpenTofu or CDK; `t4g.medium` sizing | EC2 `t4g.small`, OpenTofu (D-24); comparison kept as history |
| Earlier PRD FR-10.6 "[C]" | Placeholder marked confirmed early | Placeholder confirmed by the founder (D-52, R5) |
| Earlier `03` §4 | Separate registrable domain for public menus | Single parent domain (D-01) |
| D-24b "cached in SSM" (origin certificate) | Origin certificate and key cached in SSM Parameter Store | Secrets Manager, readable only by the API task role (D-24c, R7) |
| D-75 "through SSM Run Command" | Production deploys through SSM Run Command | ECS service update to a digest-pinned task definition; SSM Run Command for operations (D-75a, R7) |
| D-82 (deploys only) | ≤ 30 s outage limit for deploys | Also planned instance replacements, old instance serving until the new one is ready (D-82 amended, R9) |
| Doc 09 §7.4 "S3 data events on the logs bucket" (all events) | Data events on the whole logs bucket | Read-only `GetObject` on `cloudfront/` and `origin/` only (D-89, R9) |
| Doc 06 T2 and test strategy "MinIO" | MinIO for local object storage | SeaweedFS locally; real S3 in AWS (D-88, R8) |
| D-03 during an origin outage | Every QR open is a 302 logged by the API | During an origin outage only: fallback page, counted from CloudFront logs (D-86, R7) |
| D-24b production and staging RDS class | `db.t4g.small` | `db.t4g.micro` (D-91, R19) |
| D-24b staging Elastic IP; V1 S2 | Allocated permanently (billed 730 h while staging is stopped) | Allocated at staging start, released at stop (D-91, R19) |
| Doc 09 §5.5 and M5, doc 08 QR-6 | Canary every 5 min (doc 09); check every 1 min (doc 08) | Canary every 15 min (D-91, R19) |
| Doc 09 §6.1, F14 | CloudWatch ops dashboard | No custom dashboard in phase 1; saved Logs Insights queries (D-91, R19) |
| Doc 09 §7.2, V1 §2d | 24 production alarms, 38 custom metrics | 12 alarms, 12 custom metrics (D-91, R19) |
| D-49 working value, doc 09 §5.2 and §8.1 | Technical logs kept 180 days in CloudWatch Logs | 30 days in CloudWatch Logs plus a daily export to S3 kept 180 days; still 180 days in `ap-south-1` (D-91 item 8, R20) |
| Earlier `08` §1 | Photos excluded from the first pilot | Photography included (D-66) |
| Earlier `05` `menu_items.price_paise` | Single price field | Price collection (D-14, D-43) |
| Earlier allergen model | Two states | Three explicit states and the FSSAI list (D-16) |
| Earlier `04` §6 matrix | Owner can publish | Only internal users publish (D-13) |
| Earlier `02` FR-7.6 | Derivatives public on approval | Released only at publication (D-62) |
| Earlier D-29 recommendation | Pilot after Stage 3 | Thin end-to-end release incl. photography (D-29, D-66) |
