# 12 — Implementation Prerequisites, Stage-Specific Decisions and Launch Gates

**Last updated:** 2026-12-11, after the founder's R27 instruction (lean phase-1 infrastructure below ₹4,000/month, **D-95, Delegated**).
**Status:** The single consolidated list. Every stage-specific founder decision is **Confirmed** (the R24 review questions were answered in R25); D-95 (R27) is **Delegated**, a working decision until the founder confirms or changes it; what remains are actions, validation gates V1–V7 (V1 passed in R20 for the superseded configuration and is **reopened** for D-95), legal gates, verifications and two inputs: the legal entity name (D-33) and the pilot terms (D-93, P26). Confirming a decision here does **not** authorize implementation; each step waits for the founder's separate go-ahead (T2 authorized 2026-12-10 and completed; **T3 authorized 2026-12-11, R23**, paused for the documentation review in R24, resumed in R26 and rescoped to the single production environment by R27, waiting for the T1 actions P7 and P8).

---

## 1. Implementation prerequisites and stage-specific decisions

Each item blocks **only** the roadmap step named in "Needed before" (`06-implementation-plan.md`). Decisions needed for later steps do not block earlier steps. The step dependencies in doc 06 are unchanged.

### 1.1 Scope of P1 (document approval)

Approving documents 01–12 (P1) approves **only**:
- the documented requirements, and
- the decisions marked **Confirmed** (or the confirmed part of a **Partly confirmed** decision) in `07-decision-register.md`.

P1 does **not** approve:
- any decision marked **Open**, or the open part of a partly confirmed decision;
- any recommendation (marked **[R]**, "Recommendation", "Proposed" or "not approved");
- any estimated price or cost (all costs remain estimates until verified, doc 10);
- any proposed implementation detail (schema, technology choice, configuration value, sizing) that is not itself recorded as Confirmed.

Those items are approved only when the founder confirms them individually and the register is updated. Decisions the founder confirmed after P1 (second response R2, corrections R4 and the final decision round R5, 2026-12-10) are recorded in the register as Confirmed. In R5 the founder confirmed every item that was still open, except the legal entity name (D-33), which is an input still to be supplied. Technical recommendations marked **[R]** in docs 03–05 remain implementation details, not founder decisions.

### 1.2 Needed before initial development (T0–T2)

| # | Prerequisite or decision | Owner | Status | Needed before |
|---|---|---|---|---|
| P1 | Founder approval of docs 01–12, with the scope in §1.1 | Founder | **Approved** by the founder on 2026-12-10. Approved documentation baseline: commit `3b9d9f6e091a0fd4c9fd7ab551f43958c2fd6446` on branch `claude/awesome-sagan-zkbsm5` | T0 exit (and so every later step) |
| P7 | AWS account: root MFA, no root keys, IAM Identity Center with individual identities and MFA (D-74), cost-allocation tags activated (D-78) (action, not a decision). The 33 USD monthly AWS Budgets budget for the ₹4,000 target (D-95) is created by T3's OpenTofu | Founder | Not started; **blocks all T3 provisioning** (T3 authorized R23) | T1 |
| P8 | `menuly.co.in` registered, delegated to Route 53, registrar lock and registrar-account 2FA (action) | Founder | Not started; **blocks all T3 provisioning** (DNS, certificates, SES) | T1 |
| P9 | GitHub: branch protection, required reviews for `main`, protected `production` environment with the founder as required reviewer (action). The OIDC provider and roles are created by T3's OpenTofu (`infra/`); the repository variables `AWS_ACCOUNT_ID`, `MENULY_INSTANCE_ID` and `MENULY_DOMAIN` are set after the first apply (`infra/README.md`). No `staging` environment (D-95) | Founder | Not started; needed before the *Release* and *Deploy* workflows run | T2 (environment: T3) |

With P1 approved, **T2 (repository and CI skeleton) can start**; it needs no other decision. T1 needs only the actions P7–P8.

### 1.3 Stage-specific decisions (block only their step)

| # | Decision | Owner | Status | Needed before | Does not block |
|---|---|---|---|---|---|
| P2 | Infrastructure (D-95, which supersedes the D-24 direction, D-24b, D-24c and the staging part of D-80): production only, no staging; one EC2 `t4g.small` with Elastic IP running Caddy (Let's Encrypt), the API, the worker and PostgreSQL 17; one private S3 bucket; SSM Parameter Store; OpenTofu, GitHub OIDC; WAF deferred; total AWS cost below ₹4,000/month. **Gate V1 reopened for D-95; V2–V7 not completed** (V1 before the first `tofu apply`; V2–V6 in the pre-launch rehearsal; all seven before the pilot launch) | Founder (delegated to Claude, R27) | **Delegated (D-95)**; V1–V7 pending | First `tofu apply` (V1); pilot launch (T15) after all gates | T0–T2 |
| P5 | Staging hostnames (D-45) | Founder | **Superseded** by D-95 (R27): no staging environment; `staging` stays a reserved slug | — | — |
| P6 | Backup targets (D-27 as amended by D-95): hourly `pg_dump` to S3 (14 days) and daily EBS snapshots (7), RPO ≤ 1 h, RTO ≤ 4 h, single AZ; a managed database revisited after the pilot | Founder (amendment delegated, R27) | **Confirmed** (D-27), amended by D-95 (Delegated) | Restore-drill pass/fail (T14); production configuration (T15) | T0–T13 |
| P12 | Error tracking (D-26): free Sentry only if quota, terms and data location are verified, else the application logs only. Logging to journald proceeds in T4 regardless | Founder | **Confirmed**; verification pending (doc 07 §2.3) | Error-tracking item F15 (T13) | T4 platform core |
| P3 | Permission model (D-41 amended in R5: Staff update availability and prices, with a daily digest of their price changes to the Owner, R25; D-41a: four internal roles Platform Owner, Menuly Admin, Photographer, Support) | Founder | **Confirmed** | T5 | T0–T4 |
| P4 | Platform Owner recovery (D-50) | Founder | **Confirmed** (≥ 2 Platform Owners, MFA, offline recovery codes, audited procedure, no shared credentials) | T5 | T0–T4 |
| P24 | Login method (D-36: email/password; optional Owner TOTP, amended R25) and dashboard languages (D-28: English and Kannada, both dashboards, before the pilot) | Founder | **Confirmed** | T5 | T0–T4 |
| P13 | Slug rules (D-02): a–z, 0–9, hyphen; 3–40 characters; clean hyphens; reserved list (content is a technical list, doc 03 §4) | Founder | **Confirmed** | T6 | T0–T5 |
| P14 | Catalog rules: one menu (D-15); price entries 1–6, amount > ₹0, single entry may be unlabelled, 2–6 all labelled (D-43); field classification (D-44); FSSAI allergen list, veg/non-veg/egg plus Jain-friendly and Vegan attributes on restaurant confirmation (D-16); display-only offers in the pilot (D-20) | Founder | **Confirmed**; allergen list subject to the counsel check (G2) | T7 (offers also T8, T11) | T0–T6 |
| P19 | Review notification channel (D-35: email in the pilot) | Founder | **Confirmed** | T8 | T0–T7 |
| P16 | Templates (D-37: 3–5 in Phase 1, two before the pilot, designs from the founder's team, script-paired fonts); photo placeholder (D-52: neutral graphic); previews (D-21: dashboard + signed links); images (D-30: WebP + JPEG); work assignment (D-40: assignee fields) | Founder | **Confirmed**; the two template designs are an input from the founder's team | T9 (D-21, D-30, D-40), T10 (D-37, D-52) | T0–T8 |
| P15 | Publish scope (D-42); emergency corrections (D-46 as amended by D-95: no CDN, so no stale window and no purge; corrections by fast update or rollback reach visitors within a minute) | Founder | **Confirmed** (D-46 amended by D-95, Delegated) | T11 | T0–T10 |
| P17 | Photography rights and payment (D-22): agreement before a shoot; payment and usage-rights status separate; no publication until both are satisfied; founder-approved, audited exceptions; ownership after payment is business intent only; restaurant-supplied photos need a rights confirmation with evidence, no payment gate unless editing is paid | Founder + counsel | **Confirmed**; counsel review of the agreement wording is a legal gate | Publishing any pilot photo | Building the photography workflow (T9) |
| P21 | Rendering (D-32: SPA + pre-render fallback); indexing (D-34: indexable by default, per-restaurant setting); "Powered by Menuly" footer mark (D-38); main website static placeholder (D-54) | Founder | **Confirmed** | T12 | T0–T11 |
| P10 | Company Google Workspace account (D-48: cheapest verified plan, 2–3 seats), 2-step verification enforced, external sharing restricted | Founder + Pilot Operations Owner | **Confirmed**; price and feature verification pending | Pilot workbook in T13 | T0–T12 |
| P11 | Legal review (DPDP, CERT-In, privacy notices, consent, retention, processors, incident obligations) | Founder | Arranged by founder (D-71) | Started before T12 (privacy notice text); completed before T15 | Engineering T0–T14 |
| P25 | Legal entity name (D-33); customer-facing brand is Menuly (confirmed) | Founder | **Open input** | Contracts, privacy notice and terms (G2) | All engineering steps |
| P18 | Phase 1 languages (D-53): English, Kannada, Hindi, Tamil, included in the thin release | Founder | **Confirmed** | — | — |
| P20 | ON-4 scope (D-73): menu entry for menus up to 60 items, excluding photography and translation; both reported separately, plus total | Founder | **Confirmed** | First restaurant onboarding | All engineering steps |
| P22 | Out-of-hours emergency contact (D-47): the founder by phone; alarm emails to a dedicated alert address with high-priority push on the founder's phone (R25) | Founder | **Confirmed**; must be tested before launch (G1) | T15 / launch | All engineering steps |
| P23 | Trial and subscription (D-04): automatic pause at day 30, always, no extensions; neutral paused page via the same QR; read-only dashboard; data and photos kept; 30-day recovery period; after it the menu stays paused and restaurant users lose dashboard access (D-04b, amended R25), Menuly Admin can reactivate; `churned` only as a manual Menuly Admin status (D-31, R25); paid lapse: 7-day grace with the menu live and notices, then the same pause; payments recorded manually (D-39) | Founder | **Confirmed** | T11 (built before launch) | T0–T10 |
| P26 | Pilot terms (D-93, R25): a pilot price, or ₹0 for a fixed pilot period, recorded per pilot restaurant as a subscription so it does not pause at day 30 | Founder | **Open input** (decision confirmed; terms to be set) | Before the first pilot publication (G8) | All engineering steps |

## 2. Launch gates (before the first pilot restaurant's QR is placed in public)

All gates must be signed off by the founder. Improvement metrics are **not** launch gates (D-65).

### G1 — Decisions closed for launch
- [ ] No founder decision is open (register §2.4); the legal entity name (D-33) has been supplied before contracts and notices are finalised; the pilot terms (D-93) are set.
- [ ] Gates V1–V7 passed with recorded evidence (register §2.1, D-95). V1 passed in R20 for the superseded configuration and is reopened for D-95; V2–V7 open.
- [ ] 1-year no-upfront EC2 Instance Savings Plan bought for the instance size confirmed by V3 (D-92 item 5, D-95; no RDS reservation); production uptime check live (D-92 item 2).
- [ ] Verifications in register §2.3 recorded (Sentry terms if used, Workspace plan, Caddy certificate issuance and renewal, PostgreSQL packaging, `t4g.small` memory).
- [ ] D-47 (P22): out-of-hours path to the founder by phone tested: a test alarm outside support hours raises an audible high-priority push on the founder's phone (F35b, R25).

### G2 — Legal (D-71, launch prerequisite)
- [ ] Counsel's written review covering DPDP Act and Rules (as in force on launch date), CERT-In Directions, privacy notices (public menu, dashboards, main website), consent (usability sessions, team time log notice), retention (doc 11 §C), processors and transfers (AWS, Google, GitHub, Sentry if used), incident and breach obligations.
- [ ] Privacy notice, terms and allergen disclaimer published with counsel-approved wording.
- [ ] Photography agreement wording (usage rights, ownership or licensing, editing permissions, permitted publication, source files) reviewed by counsel before the first pilot photography publication (D-22); onboarding terms carrying the rights confirmation for restaurant-supplied photos reviewed too.
- [ ] Allergen list (FSSAI groups) and the allergen and dietary disclaimer checked by counsel against current FSSAI regulations (D-16).
- [ ] Retention working values (D-49) and the keep-until-policy rule (D-31) confirmed or replaced by counsel.
- [ ] Legal entity name (D-33) used in contracts, privacy notice and terms.
- [ ] Incident procedure includes the CERT-In and DPDP reporting assessment.
- [ ] No document or page claims legal compliance unless counsel confirmed it.

### G3 — Security
**Authentication and accounts**
- [ ] Mandatory TOTP enforced for every internal account; recovery codes issued; recovery and break-glass procedures rehearsed once.
- [ ] Session ID rotated at login and at 2FA completion; logout and password/2FA changes revoke sessions.

**Authorization and isolation**
- [ ] Tenant-isolation suite covers 100% of tenant endpoints; permission (capability) suite green, including: Staff can update prices and availability but cannot edit governed content, approve or publish; Manager cannot approve or publish; Menuly Admin cannot publish content without Owner approval (D-41); Photographer reaches only assigned jobs and cannot change prices, approve or publish; Support can read and update prices and availability (audited) but cannot approve, publish or edit governed content (D-41a).

**Cookies (shared parent domain `menuly.co.in`)**
- [ ] Session cookies use the `__Host-` prefix, `Secure`, `HttpOnly`, `Path=/`, no `Domain` attribute; separate names for `app.` and `admin.`; no cookie is ever set with `Domain=.menuly.co.in`.
- [ ] `SameSite` set deliberately and documented. Recommendation (not approved): `SameSite=Strict` for the admin session; `SameSite=Lax` for the restaurant session, so owners arriving from invitation or review emails are recognised; never `SameSite=None`. Because restaurant subdomains are same-site, `SameSite` is **not** treated as CSRF protection.
- [ ] **Duplicate cookie names:** a request carrying more than one cookie with the session cookie name (or any `__Host-menuly_*` name) is treated as unauthenticated and logged; it never picks the "first" or "last" value.
- [ ] **Cookie shadowing / tossing tests** (automated browser tests in Chromium, WebKit and Firefox): a page on a test restaurant subdomain tries to set (a) a cookie with the same base name and `Domain=.menuly.co.in`, (b) the same name with a narrower `Path=/api`, (c) a `__Host-`-prefixed cookie with a `Domain` attribute. The same test runs from a staging subdomain (`*.staging.menuly.co.in`) against production cookie names. Expected: (c) is rejected by the browser; (a) and (b) are ignored by the server, which reads only the exact `__Host-` names; no session fixation or logout-forcing is possible.

**CSRF, CORS, Host and Origin validation**
- [ ] CSRF protection on every state-changing request: per-session CSRF token (synchronizer or signed double-submit) **plus** exact `Origin` match **plus** the custom request header. Requests with a missing or unexpected `Origin` on unsafe methods are rejected.
- [ ] Strict CORS allowlist: the dashboards call the API same-origin through Caddy, so the API sends **no** `Access-Control-Allow-*` headers by default. Any cross-origin need is an explicit allowlist entry (exact scheme + host), never a wildcard, never a reflected `Origin`, and never `Access-Control-Allow-Credentials` for public endpoints. Tests: preflight and simple requests from a restaurant subdomain, `menuly.co.in`, `null` and an external origin are refused.
- [ ] Host validation: each API route group accepts only its expected hosts (`admin.menuly.co.in` for `/api/admin/*`; `app.menuly.co.in` for restaurant APIs; `{slug}.menuly.co.in` for `/api/public/*`; `menuly.co.in` for `/q/*`). Requests with other or missing hosts are rejected. The check uses the viewer host passed by the CloudFront Function in `X-Menuly-Viewer-Host`, because the viewer `Host` is not forwarded to the origin (design §5.4); a test sends a forged `X-Menuly-Viewer-Host` from the viewer and confirms the function overwrites it. The origin accepts traffic only from CloudFront (network rule plus a secret origin header), so a forged host cannot reach it directly.
- [ ] Tests: admin API called from `app.` host and from a restaurant subdomain is rejected; restaurant API from `admin.` is rejected; public API never returns a different restaurant for a forged `Host` (PB-2).

**Other**
- [ ] Upload test corpus passes (oversize, wrong type, polyglot, decompression bomb, HEIC).
- [ ] CSP and security headers verified on all hosts; HSTS on.
- [ ] AWS root MFA, least-privilege roles, CloudTrail on, with `GetObject` data events only on the `logs/` prefix (D-89 amended by D-95); application secrets only in SSM Parameter Store (D-24b); TLS keys only on the instance, readable only by the Caddy user, never in GitHub, state or S3 (D-87, D-95); instance reachable only on ports 80 and 443 and through Session Manager.
- [ ] Dependency scan clean of known critical issues.

### G4 — Product correctness (must-pass criteria, doc 08)
- [ ] All accepted M criteria in doc 08 met: PB-1…PB-6, QR-1…QR-6, UP-1, UP-2, ME-1, ME-2, ON-1, ON-2, RV-1, RV-2, OP-1, BG-1…BG-4.
- [ ] M criteria PB-9, PB-10 (fast updates isolated; approval never publishes) and PH-1…PH-4 (photo retention, release only at publish, integrity checklist, upload validation) met (confirmed as launch criteria in R5, D-65).
- [ ] Price entries, "price on request" and tax display render correctly; no selectable price control exists; an amount of ₹0 is rejected; with 2–6 entries every entry is labelled (D-43).
- [ ] Offers (D-20): original and offer price shown; an offer outside its validity window is not shown; an offer change needs owner approval and an internal publish.
- [ ] Dietary class and attributes: Jain-friendly and Vegan appear only after owner approval; FSSAI allergen list in use (D-16).
- [ ] Trial and subscription (D-04): back-dated test restaurants show the automatic pause at day 30, the post-recovery read-only state with Menuly Admin reactivation, and the 7-day paid-lapse grace followed by the pause.
- [ ] Both dashboards complete in English and Kannada; language switch works per user (D-28).
- [ ] Two templates render all four scripts with their paired fonts (D-37); items without a photo show the neutral placeholder (D-52).
- [ ] Indexing: per-restaurant setting honoured; paused and unpublished menus send `noindex` (D-34).
- [ ] Allergen states render correctly; `not_provided` never shown as "none".
- [ ] Trial start recorded at first successful publication (30 days) and never reset by later publications (test).
- [ ] Paused restaurant: the same QR shows the neutral paused page, the dashboard is read-only, data and photos are intact, reactivation restores the menu without rebuilding (D-04).
- [ ] Price entries: at most six; standard and custom labels shown as entered (D-43).
- [ ] Slug change: old host redirects permanently; a retired slug cannot be assigned again (D-02).
- [ ] Languages: only approved translations are published; an English change marks translations outdated; unapproved or outdated translations fall back to English; no automatic transliteration; owner-selected vs Menuly-approved languages routed correctly and changes audited (D-17, D-18, D-51).
- [ ] Photos: an unpaid or rights-pending photo is never published unless a founder-approved exception is recorded (D-22).
- [ ] Emergency correction: a wrong price fixed by fast update reaches the public menu within 60 s, with no CDN purge (D-46 amended by D-95).

### G5 — Observability (doc 09 §13)
- [ ] Checklist F1–F37 complete with evidence.
- [ ] Every alert in doc 09 §7.2 triggered once and received.
- [ ] Dry-run weekly report imported by the Pilot Operations Owner; re-run produces identical CSVs.
- [ ] Test/demo/internal exclusion verified.

### G6 — Reliability and recovery
- [ ] Restore drills complete (doc 09 §8.4). Each database restore drill **measures actual RPO and RTO**, not just backup availability:
  - **Measured RPO:** a marker row is written every minute before the simulated failure; RPO = time between the chosen failure point and the newest marker present after restore.
  - **Measured RTO:** time from declaring the incident to the application serving correct data again, verified by the isolation suite and a reconciliation run.
  - Results are recorded with timestamps and pass only if RPO ≤ 1 h and RTO ≤ 4 h (P6, D-27 as amended by D-95).
- [ ] Eight failure drills complete (doc 08 §4.8), including the API-down and instance-down drill.
- [ ] **Static error pages (D-85, served by Caddy under D-95):** with the API stopped, dashboards and public menus show the static page within about 6 s, with no hang; the page loads no external resource (CSP checked). There is no public-menu fallback during an outage (D-86 superseded by D-95).
- [ ] **Instance recovery (D-95, V4):** a reboot and a forced instance-status alarm bring the service back by themselves; a full rebuild with OpenTofu and restore from S3 completes within the 4 h RTO.
- [ ] **Deploy (D-95, V6):** a deploy, a rollback to the previous release and a deliberately failing release that switches back by itself; deploy downtime recorded (no pass limit; D-82 superseded).
- [ ] Rollback to a previous publication ≤ 5 min (rehearsed).
- [ ] Runbooks: restore, deploy rollback, publication rollback, pause menu, secret rotation, compromised account, instance rebuild (`infra/README.md`), Platform Owner recovery (D-50).

### G7 — Operations
- [ ] Support hours (Mon–Sat, 9 AM–9 PM IST), primary support contact and escalation path documented and rehearsed (D-67); out-of-hours contact is the founder by phone (D-47).
- [ ] Trial terms communicated to each pilot restaurant at onboarding: the menu pauses automatically at day 30 unless a subscription is recorded; no extensions (D-04).
- [ ] Pilot Operations Owner onboarded: workbook, weekly routine, completeness checks, summary template (D-69).
- [ ] GitHub labels/templates in place; restaurant codes (R01…) assigned in the restricted roster.
- [ ] Usability session script (T1–T8) and consent form ready.

### G8 — Per-restaurant go-live (for each restaurant)
- [ ] `kind = pilot`; owner account active; manager/staff invited as needed; owner's language selection recorded (D-51); internal assignee set (D-40).
- [ ] Menu entered; prices double-checked against the owner-confirmed list (ME-2).
- [ ] Owner approvals recorded (in-app or external with evidence; dietary and allergen data in-app only, D-12 R25); photos approved with integrity checklist.
- [ ] Pilot terms (D-93, P26) recorded as the restaurant's subscription before its first publication.
- [ ] Internal publish done; host-swap test passed (PB-2); QR printed, placed and scan-tested in venue lighting (QR-2).
- [ ] Support contacts and hours communicated (BG-4).
- [ ] First publication timestamp and trial end date shown to the owner.
