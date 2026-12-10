# 12 — Implementation Prerequisites, Stage-Specific Decisions and Launch Gates

**Last updated:** 2026-12-10 (refined after founder review of docs 07, 10 and 12).
**Status:** For founder approval. This is the single consolidated list. Items marked **Open** are not approved (`07-decision-register.md`).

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

Those items are approved only when the founder confirms them individually and the register is updated.

### 1.2 Needed before initial development (T0–T2)

| # | Prerequisite or decision | Owner | Status | Needed before |
|---|---|---|---|---|
| P1 | Founder approval of docs 01–12, with the scope in §1.1 | Founder | **Approved** by the founder on 2026-12-10. Approved documentation baseline: commit `3b9d9f6e091a0fd4c9fd7ab551f43958c2fd6446` on branch `claude/awesome-sagan-zkbsm5` | T0 exit (and so every later step) |
| P7 | AWS account: root MFA, no root keys, IAM Identity Center with MFA, billing alerts (action, not a decision) | Founder | Not started | T1 |
| P8 | `menuly.co.in` registered, delegated to Route 53, registrar lock and registrar-account 2FA (action) | Founder | Not started | T1 |
| P9 | GitHub: branch protection, required reviews for `main`, protected `production` environment, OIDC role for CI (action) | Founder | Not started | T2 |

With P1 approved, **T2 (repository and CI skeleton) can start**; it needs no other decision. T1 needs only the actions P7–P8.

### 1.3 Stage-specific decisions (block only their step)

| # | Decision | Owner | Status | Needed before | Does not block |
|---|---|---|---|---|---|
| P2 | Infrastructure (D-24): compute, database class, staging approach, WAF, IaC tool; prices verified in the AWS Pricing Calculator for `ap-south-1`; technical validation checklist (doc 10 §6) planned | Founder | **Open** (doc 10) | T3 | T0–T2 |
| P5 | Staging hostnames (D-45) | Founder | **Open** | T3 | T0–T2 |
| P6 | Backup targets: PITR window, RPO, RTO, Multi-AZ timing (D-27). The values in doc 07 are **proposals, not approved**. Recommendation (not approved): staging may use the proposed values as test settings; production settings wait for confirmation | Founder | **Open** | Production backup configuration (T15) and the restore-drill pass/fail criteria (T14) | T0–T13 development |
| P12 | Error tracking (D-26). CloudWatch logging proceeds in T4 regardless; only the Sentry integration waits | Founder | **Open** (doc 11 §A) | Error-tracking item F15 (T13) | T4 platform core |
| P3 | Permission matrix (D-41), incl. which internal roles publish and record external approvals | Founder | **Open** | T5 | T0–T4 |
| P4 | Platform Owner 2FA break-glass procedure (D-50) | Founder | **Open** | T5 | T0–T4 |
| P13 | Slug rules and reserved list (D-02) | Founder | **Open** | T6 | T0–T5 |
| P14 | Price-label vocabulary and limit (D-43); field classification (D-44); allergen list and dietary taxonomy (D-16); single menu (D-15) | Founder | **Open** | T7 (D-44 also T8) | T0–T6 |
| P19 | Review notification channel (D-35) | Founder | **Open** | T8 | T0–T7 |
| P16 | Template and fonts (D-37); photo placeholder (D-52); preview delivery (D-21); AVIF (D-30); work assignment (D-40) | Founder | **Open** | T9 (D-21, D-30, D-40), T10 (D-37, D-52) | T0–T8 |
| P15 | Publish scope (D-42); `stale-if-error` window (D-46) | Founder | **Open** | T11 | T0–T10 |
| P17 | Photo rights and payment timing; photography agreement wording (D-22) | Founder + counsel | **Open** | Publishing any pilot photo (T11 in production, T15) | Building the photography workflow (T9) |
| P21 | Indexing (D-34), "Powered by" mark (D-38), main website placeholder (D-54) | Founder | **Open** | T12 | T0–T11 |
| P10 | Company Google Workspace account (plan verified per D-48), 2-step verification enforced, external sharing restricted | Founder + Pilot Operations Owner | **Open** (doc 11 §D) | Pilot workbook in T13 | T0–T12 |
| P11 | Legal review (DPDP, CERT-In, privacy notices, consent, retention, processors, incident obligations) | Founder | Arranged by founder (D-71) | Started before T12 (privacy notice text); completed before T15 | Engineering T0–T14 |
| P18 | English-only first pilot (D-53) | Founder | **Open** | Thin-release scope freeze (before T12) | T0–T11 |
| P20 | ON-4 scope with photography in the pilot (D-73) | Founder | **Open** | First restaurant onboarding | All engineering steps |
| P22 | Out-of-hours emergency contact (D-47) | Founder | **Open** until explicitly confirmed | T15 / launch | All engineering steps |
| P23 | Trial/subscription expiry behaviour (D-04) | Founder | **Open** (doc 11 §E) | The first restaurant reaching day 30 after its first publication | Launch (nothing pauses automatically until decided) |

## 2. Launch gates (before the first pilot restaurant's QR is placed in public)

All gates must be signed off by the founder. Improvement metrics are **not** launch gates (D-65).

### G1 — Decisions closed for launch
- [ ] P1–P22 resolved (P23, D-04, may remain open at launch; it must be decided before the first restaurant reaches day 30 after first publication, and until then the system only records dates and nothing pauses automatically).
- [ ] D-47 (P22): out-of-hours emergency contact **explicitly confirmed by the founder**, then tested (call or message received).

### G2 — Legal (D-71, launch prerequisite)
- [ ] Counsel's written review covering DPDP Act and Rules (as in force on launch date), CERT-In Directions, privacy notices (public menu, dashboards, main website), consent (usability sessions, team time log notice), retention (doc 11 §C), processors and transfers (AWS, Google, GitHub, Sentry if used), incident and breach obligations.
- [ ] Privacy notice, terms and allergen disclaimer published with counsel-approved wording.
- [ ] Photography agreement wording (ownership after payment, usage, source files) approved (D-22).
- [ ] Incident procedure includes the CERT-In and DPDP reporting assessment.
- [ ] No document or page claims legal compliance unless counsel confirmed it.

### G3 — Security
**Authentication and accounts**
- [ ] Mandatory TOTP enforced for every internal account; recovery codes issued; recovery and break-glass procedures rehearsed once.
- [ ] Session ID rotated at login and at 2FA completion; logout and password/2FA changes revoke sessions.

**Authorization and isolation**
- [ ] Tenant-isolation suite covers 100% of tenant endpoints; permission (capability) suite green.

**Cookies (shared parent domain `menuly.co.in`)**
- [ ] Session cookies use the `__Host-` prefix, `Secure`, `HttpOnly`, `Path=/`, no `Domain` attribute; separate names for `app.` and `admin.`; no cookie is ever set with `Domain=.menuly.co.in`.
- [ ] `SameSite` set deliberately and documented. Recommendation (not approved): `SameSite=Strict` for the admin session; `SameSite=Lax` for the restaurant session, so owners arriving from invitation or review emails are recognised; never `SameSite=None`. Because restaurant subdomains are same-site, `SameSite` is **not** treated as CSRF protection.
- [ ] **Duplicate cookie names:** a request carrying more than one cookie with the session cookie name (or any `__Host-menuly_*` name) is treated as unauthenticated and logged; it never picks the "first" or "last" value.
- [ ] **Cookie shadowing / tossing tests** (automated browser tests in Chromium, WebKit and Firefox): a page on a test restaurant subdomain tries to set (a) a cookie with the same base name and `Domain=.menuly.co.in`, (b) the same name with a narrower `Path=/api`, (c) a `__Host-`-prefixed cookie with a `Domain` attribute. Expected: (c) is rejected by the browser; (a) and (b) are ignored by the server, which reads only the exact `__Host-` names; no session fixation or logout-forcing is possible.

**CSRF, CORS, Host and Origin validation**
- [ ] CSRF protection on every state-changing request: per-session CSRF token (synchronizer or signed double-submit) **plus** exact `Origin` match **plus** the custom request header. Requests with a missing or unexpected `Origin` on unsafe methods are rejected.
- [ ] Strict CORS allowlist: the dashboards call the API same-origin through CloudFront, so the API sends **no** `Access-Control-Allow-*` headers by default. Any cross-origin need is an explicit allowlist entry (exact scheme + host), never a wildcard, never a reflected `Origin`, and never `Access-Control-Allow-Credentials` for public endpoints. Tests: preflight and simple requests from a restaurant subdomain, `menuly.co.in`, `null` and an external origin are refused.
- [ ] Host validation: each API route group accepts only its expected hosts (`admin.menuly.co.in` for `/api/admin/*`; `app.menuly.co.in` for restaurant APIs; `{slug}.menuly.co.in` for `/api/public/*`; `menuly.co.in` for `/q/*`). Requests with other or missing `Host` values are rejected. The origin accepts traffic only from CloudFront (network rule plus a secret origin header), so a forged `Host` cannot reach it directly.
- [ ] Tests: admin API called from `app.` host and from a restaurant subdomain is rejected; restaurant API from `admin.` is rejected; public API never returns a different restaurant for a forged `Host` (PB-2).

**Other**
- [ ] Upload test corpus passes (oversize, wrong type, polyglot, decompression bomb, HEIC).
- [ ] CSP and security headers verified on all hosts; HSTS on.
- [ ] AWS root MFA, least-privilege roles, CloudTrail on; secrets only in SSM/Secrets Manager.
- [ ] Dependency scan clean of known critical issues.

### G4 — Product correctness (must-pass criteria, doc 08)
- [ ] All accepted M criteria in doc 08 met: PB-1…PB-6, QR-1…QR-6, UP-1, UP-2, ME-1, ME-2, ON-1, ON-2, RV-1, RV-2, OP-1, BG-1…BG-4.
- [ ] Proposed M criteria PB-9, PB-10 (fast updates isolated; approval never publishes) and PH-1…PH-4 (photo retention, release only at publish, integrity checklist, upload validation): **launch-gate status pending founder confirmation** (doc 08 §8). The underlying behaviours are confirmed requirements (D-13, D-62, D-63, D-66) and are tested either way.
- [ ] Price entries, "price on request" and tax display render correctly; no selectable price control exists.
- [ ] Allergen states render correctly; `not_provided` never shown as "none".
- [ ] Trial start recorded at first successful publication (30 days) and never reset by later publications (test).

### G5 — Observability (doc 09 §13)
- [ ] Checklist F1–F34 complete with evidence.
- [ ] Every alarm triggered once and received.
- [ ] Dry-run weekly report imported by the Pilot Operations Owner; re-run produces identical CSVs.
- [ ] Test/demo/internal exclusion verified.

### G6 — Reliability and recovery
- [ ] Four restore drills complete (doc 09 §8.4). Each database restore drill **measures actual RPO and RTO**, not just backup availability:
  - **Measured RPO:** a marker row is written every minute before the simulated failure; RPO = time between the chosen failure point and the newest marker present after restore.
  - **Measured RTO:** time from declaring the incident to the application serving correct data again, verified by the isolation suite and a reconciliation run.
  - Results are recorded with timestamps and compared with the P6 targets **once the founder has confirmed them**; until then they are reported as measurements only.
- [ ] Eight failure drills complete (doc 08 §4.8), including `stale-if-error` origin-down drill.
- [ ] Rollback to a previous publication ≤ 5 min (rehearsed).
- [ ] Runbooks: restore, deploy rollback, publication rollback, pause menu, secret rotation, compromised account, emergency CloudFront purge.

### G7 — Operations
- [ ] Support hours (Mon–Sat, 9 AM–9 PM IST), primary support contact and escalation path documented and rehearsed (D-67).
- [ ] Pilot Operations Owner onboarded: workbook, weekly routine, completeness checks, summary template (D-69).
- [ ] GitHub labels/templates in place; restaurant codes (R01…) assigned in the restricted roster.
- [ ] Usability session script (T1–T8) and consent form ready.

### G8 — Per-restaurant go-live (for each restaurant)
- [ ] `kind = pilot`; owner account active; manager/staff invited as needed.
- [ ] Menu entered; prices double-checked against the owner-confirmed list (ME-2).
- [ ] Owner approvals recorded (in-app or external with evidence); photos approved with integrity checklist.
- [ ] Internal publish done; host-swap test passed (PB-2); QR printed, placed and scan-tested in venue lighting (QR-2).
- [ ] Support contacts and hours communicated (BG-4).
- [ ] First publication timestamp and trial end date shown to the owner.
