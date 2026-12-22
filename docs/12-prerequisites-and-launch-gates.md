# 12 — Implementation Prerequisites, Stage-Specific Decisions and Launch Gates

Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Scope:** the single consolidated list of prerequisites and launch gates. Every stage-specific founder decision is confirmed. What is finished, what the founder still has to do and the open questions: [`STATUS.md`](STATUS.md). Confirming a decision does **not** authorize implementation: every task needs the founder's go-ahead.

---

## 1. Implementation prerequisites and stage-specific decisions

Each item blocks **only** the roadmap task named in "Needed before" (`06-implementation-plan.md`).

### 1.1 Scope of P1 (document approval)

Approving the documents (P1, 2026-12-10) approves **only** the documented requirements and the decisions marked **Confirmed** in `07-decision-register.md`. It does **not** approve any open decision, any recommendation (marked **[R]**, "Recommendation" or "Proposed"), any estimated price or cost (estimates until verified, doc 10), or any proposed implementation detail (schema, technology choice, configuration value, sizing) not itself recorded as Confirmed.

### 1.2 Founder actions before provisioning (Accounts and domain)

| # | Action | Status | Needed before |
|---|---|---|---|
| P1 | Approval of the documents, scope §1.1 | **Approved** 2026-12-10 (baseline commit `3b9d9f6e091a0fd4c9fd7ab551f43958c2fd6446`) | Every task |
| P7 | AWS account (D-98, D-74, D-78): personal Indian account (AISPL, INR, credit card), account name Menuly; root MFA on two devices, no root access keys; alternate contacts; billing access for IAM users; billing preferences; IAM Identity Center in `ap-south-1` with the founder's own user, MFA and `AdministratorAccess`; after the first apply, the cost-allocation tags `project` and `environment` activated. OpenTofu creates the budget, roles, buckets and alarms — not created by hand | Done. Standalone account billed by AWS India in INR; root MFA, no root access keys, alternate contacts, billing access and billing preferences, and IAM Identity Center in `ap-south-1` with the founder's user, MFA and `AdministratorAccess` (founder, 2026-12-14; console and CLI sign-in confirmed); cost-allocation tags activated (2026-12-20) | First `tofu apply` |
| P8 | `menuly.co.in` (D-98): registered; a Route 53 public hosted zone; the Google Workspace DNS records copied into it **before** the registrar's name servers are changed to the zone's four servers; registrar lock and registrar-account 2FA; no DNSSEC. OpenTofu adds the web, CAA and SES records | Done. Hosted zone created, Google Workspace records (MX, SPF, DKIM, verification CNAME) copied, name servers switched to Route 53 and mail tested both ways; registrar lock and registrar-account 2FA on (2026-12-14) | First `tofu apply` |
| P9 | GitHub (D-97): public repository; `main` default branch; ruleset `main` (pull request, the four CI checks, no force push, no deletion); `production` environment (the founder as required reviewer, deployments from `main` only); Actions settings (approval for external contributors, read-only workflow permissions). After the first apply: repository variables `AWS_ACCOUNT_ID`, `MENULY_INSTANCE_ID`, `MENULY_DOMAIN` | Done: ruleset, default branch, `production` environment, Actions settings and repository variables | *Release* and *Deploy* workflows |
| P10 | Google Workspace (D-48): `menuly.co.in`, 2-step verification enforced, external sharing restricted; `alerts@` and `admin@` accept mail from outside the domain (AWS, Let's Encrypt) | Set up by the founder; mail to `alerts@` and `admin@` from outside received (2026-12-14) | First `tofu apply` (SNS e-mail confirmation) |
| V1 | AWS Pricing Calculator for `ap-south-1` with the doc 10 §0 line items; exports in `prep/v1-d95/`; accepted by the founder | **Passed:** ≈ 20.2 USD, ≈ ₹2,380 a month with GST ([`../prep/v1-d95/`](../prep/v1-d95/README.md)); accepted by the founder 2026-12-14 | First `tofu apply` |

### 1.3 Stage-specific decisions (each blocks only its task)

| # | Decision | Status | Needed before |
|---|---|---|---|
| P2 | Infrastructure (D-95): production only; one EC2 `t4g.small` with Caddy, the API, the worker and PostgreSQL 17; one S3 bucket; SSM Parameter Store; OpenTofu and GitHub OIDC; below ₹4,000/month | Confirmed; V1 passed, V2–V7 not completed | First `tofu apply` (V1); pilot launch (all gates) |
| P6 | Backups (D-27): hourly `pg_dump` to S3 (14 days), daily EBS snapshots (7), RPO ≤ 1 h, RTO ≤ 4 h | Confirmed | Restore drill (Testing and rehearsal) |
| P12 | Error tracking (D-26): the application logs only | Confirmed | Monitoring |
| P3 | Permission model (D-41, D-41a) | Confirmed | Login and roles |
| P4 | Platform Owner recovery (D-50): two Platform Owners (the second named by the founder), MFA, offline recovery codes, audited procedure | Confirmed | Login and roles |
| P24 | Login (D-36) and dashboard languages (D-28: English, Kannada, Hindi and Tamil) | Confirmed | Login and roles; Hindi and Tamil: Four languages |
| P13 | Slug rules (D-02) | Confirmed | Restaurants and teams |
| P14 | Catalog rules (D-15, D-43, D-44, D-16, D-20) | Confirmed | Menu editing |
| P19 | Review notifications by email (D-35) | Confirmed | Approvals |
| P16 | Templates (D-37: two before the pilot, from the founder's screenshots), placeholder (D-52), previews (D-21), images (D-30), assignment (D-40) | Confirmed; the screenshots are an input from the founder | Photos, Branding and menu designs |
| P15 | Publish scope (D-42); emergency corrections (D-46) | Confirmed | Publishing |
| P17 | Photography rights and payment (D-22): no written agreement and no usage-rights record for Menuly-shot photos in the pilot; payment gate; rights confirmation for restaurant-supplied photos | Confirmed | Publishing any pilot photo |
| P23 | Trial and subscription (D-04, D-05, D-31, D-39) | Confirmed | Publishing |
| P26 | Pilot terms (D-93): the standard trial, ₹0 for 30 days | Confirmed. The subscription price is ₹1,000 per month with no GST in Phase 1, editable (D-93) | Pilot launch (Launch checks) |
| P21 | Rendering (D-32), indexing (D-34), footer mark (D-38), main website (D-54) | Confirmed | Public menu and QR |
| P18 | Phase 1 languages (D-53) | Confirmed | — |
| P20 | ON-4 scope (D-73) | Confirmed | First onboarding |
| P22 | Out-of-hours contact (D-47): the founder by phone; alarms to `alerts@menuly.co.in` with high-priority push | Confirmed; tested before launch (G1) | Launch checks |
| P11 | Legal review (D-71) | Deferred until scaling (D-96) | Scaling |
| P25 | Legal entity name (D-33) | Deferred until scaling (D-96) | Scaling |

## 2. Launch gates (before the first pilot restaurant's QR is placed in public)

All gates must be signed off by the founder. Improvement metrics are **not** launch gates (D-65).

### G1 — Decisions closed for launch
- [ ] No founder decision is open (register §2.4); the subscription price (₹1,000 per month, D-93) is entered in the plan record.
- [ ] Gates V1–V7 passed with recorded evidence (register §2.1, D-95).
- [ ] 1-year no-upfront EC2 Instance Savings Plan bought for the instance size confirmed by V3 (D-92 item 2, D-95; no RDS reservation); production uptime check live (D-92 item 1).
- [ ] Verifications in register §2.3 recorded (Workspace plan, Caddy certificate issuance and renewal, PostgreSQL packaging, `t4g.small` memory).
- [ ] D-47 (P22): out-of-hours path to the founder by phone tested: a test alarm outside support hours raises an audible high-priority push on the founder's phone (F35b).

### G2 — Legal (deferred until scaling, D-96)

The founder runs the pilot with 5–10 restaurants without legal counsel, without a written photography agreement and without a registered company; the items below are **not** pilot launch gates. They must be done **before Menuly scales beyond the pilot**. The laws (DPDP, CERT-In, FSSAI) apply regardless of size; the pilot keeps the technical controls already designed and publishes Menuly's own plain privacy notice and allergen disclaimer. One item stays a pilot launch gate:

- [ ] No document or page claims legal compliance.

**Before scaling:**
- [ ] Counsel's written review covering DPDP Act and Rules (as in force on launch date), CERT-In Directions, privacy notices (public menu, dashboards, main website), consent (usability sessions, team time log notice), retention, processors and transfers (AWS, Google, GitHub), incident and breach obligations.
- [ ] Privacy notice, terms and allergen disclaimer published with counsel-approved wording.
- [ ] Photography agreement wording (usage rights, ownership or licensing, editing permissions, permitted publication, source files) reviewed by counsel (D-22); onboarding terms carrying the rights confirmation for restaurant-supplied photos reviewed too.
- [ ] Showing AI-generated images on the public menu without a label (D-99) reviewed by counsel.
- [ ] Allergen list (FSSAI groups) and the allergen and dietary disclaimer checked by counsel against current FSSAI regulations (D-16).
- [ ] Retention working values (D-49) and the keep-until-policy rule (D-31) confirmed or replaced by counsel.
- [ ] Legal entity name (D-33) used in contracts, privacy notice and terms.
- [ ] Incident procedure includes the CERT-In and DPDP reporting assessment.
- [ ] After counsel's review: compliance statements only where counsel confirmed them.

### G3 — Security
**Authentication and accounts**
- [ ] Mandatory TOTP enforced for every internal account; recovery codes issued; recovery and break-glass procedures rehearsed once. Evidence pointers: the procedure is in `infra/README.md` (Platform Owner recovery and break-glass); tests `TestCannotLeaveFewerThanTwoPlatformOwners`, `TestPlatformOwnerMinimumHoldsUnderConcurrency`, `TestTOTPResetRevokesSessionsAndForcesEnrolment`, `TestInviteInternalUserAcceptsAtAdmin` (`services/api/internal/identity`), `TestInvitePlatformOwnerCommand`, `TestBreakGlassRecordsEvents` (`services/api/cmd/menuly`); events `auth.totp_reset`, `auth.break_glass_used`, `user.disabled`, `user.internal_roles_changed` in doc 09 §4.4. Enforcement and recovery codes: `TestInternalLoginForcesEnrolment`, `TestRecoveryCodeWorksOnceConcurrently` (`services/api/internal/identity`); journey `internal-first-login`.
- [ ] Optional TOTP for restaurant users (D-36): an Owner, a Manager and a Staff user can each enrol it and receive recovery codes; once enrolled, that user reaches no restaurant endpoint until the second factor is verified at every login; a recovery code works once; a user who has not enrolled logs in with email and password. Evidence: `TestEnrolledRestaurantUserNeedsCodeAtEveryLogin`, `TestRecoveryCodeWorksOnce` (`services/api/internal/identity`); journey `restaurant-optional-totp`.
- [ ] Session ID rotated at login and at 2FA completion; logout and password/2FA changes revoke sessions. Evidence (`services/api/internal/identity`): `TestLoginSetsRotatedCookie`, `TestVerifyRotatesSession`, `TestRotateRevokesOld`, `TestLogoutRevokes`, `TestPasswordChangeRevokesOtherSessions`, `TestResetRevokesAllSessions`, `TestTOTPResetRevokesSessionsAndForcesEnrolment`.

**Authorization and isolation**
- [ ] Tenant-isolation suite covers 100% of tenant endpoints; permission (capability) suite green, including: Staff can update prices and availability but cannot edit governed content, approve or publish; Manager holds the Owner's capabilities (approve, select languages, manage members), cannot remove, demote or replace the Owner, and cannot publish; Menuly Admin cannot publish content without Owner or Manager approval (D-41), except that a Menuly Admin may approve on the restaurant's behalf, with evidence, an edit made by someone else and then publish it (D-101 f), and never approves their own edit (D-101 h); a Platform Owner's own edit needs no separate approval (D-101 h); Photographer reaches only assigned jobs and cannot change prices, approve or publish; Support can read and update prices and availability (audited) but cannot approve, publish or edit governed content (D-41a). Evidence: `TestIsolationSuite`, `TestPermissionSuite`, `TestEveryRouteHasARule` (`services/api/internal/authz`); `TestStaffWriteCapabilities`, `TestPhotographerAndSupportNeverPublishOrApprove`, `TestApproveOnBehalfOnlyForPlatformOwnerAndMenulyAdmin`, `TestOwnerAndManagerSame` (`services/api/internal/authz`); `TestManagerCannotChangeOwner`, `TestOtherRestaurantMemberIs404` (`services/api/internal/tenancy`).

**Cookies (shared parent domain `menuly.co.in`)**
- [ ] Session cookies use the `__Host-` prefix, `Secure`, `HttpOnly`, `Path=/`, no `Domain` attribute; separate names for `app.` and `admin.`; no cookie is ever set with `Domain=.menuly.co.in`. Evidence: `TestCookieAttributes`, `TestSessionLimitsFollowD100` (`services/api/internal/identity`); journey `admin-cookie-not-on-app`.
- [ ] `SameSite` set deliberately and documented. Recommendation (not approved): `SameSite=Strict` for the admin session; `SameSite=Lax` for the restaurant session, so Owners and Managers arriving from invitation or review emails are recognised; never `SameSite=None`. Because restaurant subdomains are same-site, `SameSite` is **not** treated as CSRF protection. Evidence: `TestCookieAttributes` (`services/api/internal/identity`).
- [ ] **Duplicate cookie names:** a request carrying more than one cookie with the session cookie name (or any `__Host-menuly_*` name) is treated as unauthenticated and logged; it never picks the "first" or "last" value. Evidence: `TestDuplicateSessionCookieIsUnauthenticated`, `TestOnlyExactHostCookieNameIsRead` (`services/api/internal/identity`), `TestDuplicateCookieIsLogged` (`services/api/internal/authz`); journey `cookie-tossing`.
- [ ] **Cookie shadowing / tossing tests** (automated browser tests in Chromium, WebKit and Firefox): a page on a test restaurant subdomain tries to set (a) a cookie with the same base name and `Domain=.menuly.co.in`, (b) the same name with a narrower `Path=/api`, (c) a `__Host-`-prefixed cookie with a `Domain` attribute. Expected: (c) is rejected by the browser; (a) and (b) are ignored by the server, which reads only the exact `__Host-` names; no session fixation or logout-forcing is possible. Evidence: journey `cookie-tossing`.

**CSRF, CORS, Host and Origin validation**
- [ ] CSRF protection on every state-changing request: per-session CSRF token (synchronizer or signed double-submit) **plus** exact `Origin` match **plus** the custom request header. Requests with a missing or unexpected `Origin` on unsafe methods are rejected. Evidence: `TestUnsafeMethodNeedsOriginHeaderAndToken` (`services/api/internal/authz`), `TestCSRFTokenBoundToSession` (`services/api/internal/identity`).
- [ ] Strict CORS allowlist: the dashboards call the API same-origin through Caddy, so the API sends **no** `Access-Control-Allow-*` headers by default. Any cross-origin need is an explicit allowlist entry (exact scheme + host), never a wildcard, never a reflected `Origin`, and never `Access-Control-Allow-Credentials` for public endpoints. Tests: preflight and simple requests from a restaurant subdomain, `menuly.co.in`, `null` and an external origin are refused. Evidence: `TestNoCORSHeaders` (`services/api/internal/httpserver`).
- [ ] Host validation: each API route group accepts only its expected hosts (`admin.menuly.co.in` for `/api/admin/*`; `app.menuly.co.in` for restaurant APIs; `{slug}.menuly.co.in` for `/api/public/*`; `menuly.co.in` for `/q/*`). Requests with other or missing hosts are rejected. The check uses the `Host` header that Caddy forwards (D-95: no CDN); Caddy routes only the configured hosts, the API listens only on `127.0.0.1`, so no request reaches the API without passing Caddy; a test sends requests with an unexpected `Host` and a forged `X-Forwarded-Host` and confirms both are rejected or ignored. Evidence: `TestGroupOf`, `TestForwardedHostNeverChangesGroup` (`services/api/internal/httpx`), `TestRouteOutsideGroupIs404` (`services/api/internal/httpserver`).
- [ ] Tests: admin API called from `app.` host and from a restaurant subdomain is rejected; restaurant API from `admin.` is rejected; public API never returns a different restaurant for a forged `Host` (PB-2). Evidence: `TestAdminAPIFromRestaurantHostOrApexIs404`, `TestRouteOutsideGroupIs404` (`services/api/internal/httpserver`); the public-menu part is built in Public menu and QR.

**Other**
- [ ] Upload test corpus passes (oversize, wrong type, polyglot, decompression bomb, HEIC).
- [ ] CSP and security headers verified on all hosts; HSTS on.
- [ ] AWS root MFA, least-privilege roles, CloudTrail on, with `GetObject` data events only on the `logs/` prefix (D-89); application secrets only in SSM Parameter Store (D-95); TLS keys only on the instance, readable only by the Caddy user, never in GitHub, state or S3 (D-87, D-95); instance reachable only on ports 80 and 443 and through Session Manager.
- [ ] Dependency scan clean of known critical issues.

### G4 — Product correctness (must-pass criteria, doc 08)
- [ ] All accepted M criteria in doc 08 met: PB-1…PB-6, QR-1…QR-6, UP-1, UP-2, ME-1, ME-2, ON-1, ON-2, RV-1, RV-2, OP-1, BG-1…BG-4.
- [ ] M criteria PB-9, PB-10 (fast updates isolated; approval never publishes) and PH-1…PH-4 (photo retention, release only at publish, integrity checklist, upload validation) met (launch criteria, D-65).
- [ ] Price entries, "price on request" and tax display render correctly; no selectable price control exists; an amount of ₹0 is rejected; with 2–6 entries every entry is labelled (D-43).
- [ ] Offers (D-20): original and offer price shown; an offer outside its validity window is not shown; an offer change needs Owner or Manager approval and an internal publish.
- [ ] Dietary class and attributes: Jain-friendly and Vegan appear only after Owner or Manager approval; FSSAI allergen list in use (D-16).
- [ ] Trial and subscription (D-04): back-dated test restaurants show the automatic pause at day 30 with a read-only dashboard during the 30-day recovery period; after the recovery period ends, restaurant users have no dashboard access (sessions revoked, login shows the paused notice) until a Menuly Admin reactivates the restaurant, which restores access; and the 7-day paid-lapse grace followed by the pause.
- [ ] Both dashboards and every email complete in English, Kannada, Hindi and Tamil; language switch works per user (D-28, D-103).
- [ ] A native speaker of each language has checked the Kannada, Hindi and Tamil text of the dashboards and emails, and the corrections are in (D-104).
- [ ] Two templates render all four scripts with their paired fonts (D-37); items without a photo show the neutral placeholder (D-52); AI-generated images show no label on the public menu, and both dashboards show the source tag, the "AI image" badge and the list of items without an original photo (D-99).
- [ ] Indexing: per-restaurant setting honoured; paused and unpublished menus send `noindex` (D-34).
- [ ] Allergen states render correctly; `not_provided` never shown as "none".
- [ ] Trial start recorded at first successful publication (30 days) and never reset by later publications (test).
- [ ] Paused restaurant: the same QR shows the neutral paused page, the dashboard is read-only, data and photos are intact, reactivation restores the menu without rebuilding (D-04).
- [ ] Price entries: at most six; standard and custom labels shown as entered (D-43).
- [ ] Slug change: old host redirects permanently; a retired slug cannot be assigned again (D-02).
- [ ] Languages: only approved translations are published; an English change marks translations outdated; unapproved or outdated translations fall back to English; no automatic transliteration; restaurant-selected vs Menuly-approved languages routed correctly and changes audited (D-17, D-18, D-51).
- [ ] Photos: an unpaid or rights-pending photo is never published unless a founder-approved exception is recorded (D-22); an AI-generated image is published only with its AI integrity checklist and Owner or Manager approval (D-99).
- [ ] Emergency correction: a wrong price fixed by fast update reaches the public menu within 60 s, with no CDN purge (D-46).

### G5 — Observability (doc 09 §13)
- [ ] Checklist F1–F37 complete with evidence.
- [ ] Every alert in doc 09 §7.2 triggered once and received.
- [ ] Dry-run weekly report imported by the Pilot Operations Owner; re-run produces identical CSVs.
- [ ] Test/demo/internal exclusion verified.

### G6 — Reliability and recovery
- [ ] Restore drills complete (doc 09 §8.4). Each database restore drill **measures actual RPO and RTO**, not just backup availability:
  - **Measured RPO:** a marker row is written every minute before the simulated failure; RPO = time between the chosen failure point and the newest marker present after restore.
  - **Measured RTO:** time from declaring the incident to the application serving correct data again, verified by the isolation suite and a reconciliation run.
  - Results are recorded with timestamps and pass only if RPO ≤ 1 h and RTO ≤ 4 h (P6, D-27).
- [ ] Eight failure drills complete (doc 08 §4.8), including the API-down and instance-down drill.
- [ ] **Static error pages (D-85, served by Caddy):** with the API stopped, dashboards and public menus show the static page within about 6 s, with no hang; the page loads no external resource (CSP checked). There is no public-menu fallback during an outage (D-95).
- [ ] **Instance recovery (D-95, V4):** a reboot and a forced instance-status alarm bring the service back by themselves; a full rebuild with OpenTofu and restore from S3 completes within the 4 h RTO.
- [ ] **Deploy (D-95, V6):** a deploy, a rollback to the previous release and a deliberately failing release that switches back by itself; deploy downtime recorded (no pass limit).
- [ ] Rollback to a previous publication ≤ 5 min (rehearsed).
- [ ] Runbooks: restore, deploy rollback, publication rollback, pause menu, secret rotation, compromised account, instance rebuild (`infra/README.md`), Platform Owner recovery (D-50).

### G7 — Operations
- [ ] Support hours (Mon–Sat, 9 AM–9 PM IST), primary support contact and escalation path documented and rehearsed (D-67); out-of-hours contact is the founder by phone (D-47).
- [ ] Trial terms communicated to each pilot restaurant at onboarding: the menu pauses automatically at day 30 unless a subscription is recorded; no extensions (D-04).
- [ ] Pilot Operations Owner onboarded: workbook, weekly routine, completeness checks, summary template (D-69).
- [ ] GitHub labels/templates in place; restaurant codes (R01…) assigned in the restricted roster.
- [ ] Usability session script (T1–T8) and consent form ready.

### G8 — Per-restaurant go-live (for each restaurant)
- [ ] `kind = pilot`; owner account active; managers and staff invited as needed; the restaurant's language selection recorded (D-51); internal assignee set (D-40).
- [ ] Menu entered; prices double-checked against the owner-confirmed list (ME-2).
- [ ] Owner or Manager approvals recorded (in-app or external with evidence; dietary and allergen data approved in the app by the Owner or a Manager, or on their behalf by a Platform Owner or Menuly Admin with evidence, D-12, D-101); photos approved with integrity checklist.
- [ ] The trial terms (D-93: ₹0 for 30 days from the first publication, then an automatic pause unless subscribed) communicated to the owner before the first publication.
- [ ] Internal publish done; host-swap test passed (PB-2); QR printed, placed and scan-tested in venue lighting (QR-2).
- [ ] Support contacts and hours communicated (BG-4).
- [ ] First publication timestamp and trial end date shown to the owner.
