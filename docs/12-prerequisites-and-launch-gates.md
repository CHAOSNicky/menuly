# 12 — Implementation Prerequisites and Launch Gates

**Last updated:** 2026-12-10.
**Status:** For founder approval. This is the single consolidated list. Items marked **Open** are not approved (`07-decision-register.md`).

---

## 1. Implementation prerequisites (before writing application code)

| # | Prerequisite | Owner | Status | Blocks roadmap step |
|---|---|---|---|---|
| P1 | Founder approval of updated docs 01–12 | Founder | **Pending** | T0 → everything |
| P2 | Infrastructure decision (D-24): compute, database class, staging approach, WAF, IaC tool; prices verified in the AWS Pricing Calculator | Founder | **Open** (doc 10) | T1, T3 |
| P3 | Permission matrix approved (D-41), including which internal roles publish and record external approvals | Founder | **Open** | T5 |
| P4 | Platform Owner 2FA break-glass procedure (D-50) | Founder | **Open** | T5 |
| P5 | Staging hostnames (D-45) | Founder | **Open** | T3 |
| P6 | Backup targets: PITR window, RPO/RTO (D-27) | Founder | **Open** | T3 |
| P7 | AWS account: root MFA, no root keys, IAM Identity Center with MFA, billing alerts | Founder | Not started | T1 |
| P8 | `menuly.co.in` registered, delegated to Route 53, registrar lock and account 2FA on | Founder | Not started | T1 |
| P9 | GitHub: branch protection, required reviews for `main`, protected `production` environment, OIDC role for CI | Founder | Not started | T2 |
| P10 | Company Google Workspace account (plan verified per D-48), 2-step verification enforced, external sharing restricted | Founder + Pilot Operations Owner | **Open** (doc 11 §D) | T13 (workbook) |
| P11 | Legal review started (DPDP, CERT-In, privacy notices, consent, retention, processors, incident obligations) | Founder | Arranged by founder (D-71) | T15 (must finish before launch) |
| P12 | Error tracking decision (D-26) | Founder | **Open** (doc 11 §A) | T4 |
| P13 | Slug rules and reserved list (D-02) | Founder | **Open** | T6 |
| P14 | Price-label vocabulary and limit (D-43); field classification (D-44); allergen list and dietary taxonomy (D-16); single menu (D-15) | Founder | **Open** | T7, T8 |
| P15 | Publish scope (D-42) and `stale-if-error` window (D-46) | Founder | **Open** | T11 |
| P16 | Template and fonts for the thin release (D-37); photo placeholder (D-52); preview delivery (D-21) | Founder | **Open** | T9, T10, T12 |
| P17 | Photo rights and payment timing; photography agreement wording (D-22) | Founder + counsel | **Open** | Publishing any pilot photo |
| P18 | English-only first pilot confirmed (D-53) | Founder | **Open** | Thin-release freeze |
| P19 | Notification channel for reviews (D-35) | Founder | **Open** | T8 |
| P20 | ON-4 scope with photography in the pilot (D-73) | Founder | **Open** | First restaurant onboarding |

## 2. Launch gates (before the first pilot restaurant's QR is placed in public)

All gates must be signed off by the founder. Improvement metrics are **not** launch gates (D-65).

### G1 — Decisions closed for launch
- [ ] All prerequisites P1–P20 resolved.
- [ ] D-47: out-of-hours emergency contact named and tested (call or message received).
- [ ] D-54: main website placeholder content (with privacy notice link) approved.
- [ ] D-34 and D-38 decided (indexing; "Powered by" mark).
- [ ] D-04 trial/subscription expiry behaviour: **may launch without it**, but it must be decided before the first restaurant reaches day 30 after first publication. Until then the system only records dates; nothing pauses automatically.

### G2 — Legal (D-71, launch prerequisite)
- [ ] Counsel's written review covering DPDP Act and Rules (as in force on launch date), CERT-In Directions, privacy notices (public menu, dashboards, main website), consent (usability sessions, team time log notice), retention (doc 11 §C), processors and transfers (AWS, Google, GitHub, Sentry if used), incident and breach obligations.
- [ ] Privacy notice, terms and allergen disclaimer published with counsel-approved wording.
- [ ] Photography agreement wording (ownership after payment, usage, source files) approved (D-22).
- [ ] Incident procedure includes the CERT-In and DPDP reporting assessment.
- [ ] No document or page claims legal compliance unless counsel confirmed it.

### G3 — Security
- [ ] Mandatory TOTP enforced for every internal account; recovery codes issued; recovery and break-glass procedures rehearsed once.
- [ ] Tenant-isolation suite covers 100% of tenant endpoints; permission (capability) suite green.
- [ ] Cookie and CSRF tests across `app.`, `admin.` and restaurant subdomains pass (no cookie scoped to `.menuly.co.in`; Origin + header enforced).
- [ ] Upload test corpus passes (oversize, wrong type, polyglot, decompression bomb, HEIC).
- [ ] CSP and security headers verified on all hosts; HSTS on.
- [ ] AWS root MFA, least-privilege roles, CloudTrail on; secrets only in SSM/Secrets Manager.
- [ ] Dependency scan clean of known critical issues.

### G4 — Product correctness (must-pass criteria, doc 08)
- [ ] All M criteria in doc 08 met, including PB-1…PB-6, PB-9, PB-10 (no draft or approved-but-unpublished content public; fast updates isolated; approval never publishes), PH-1…PH-4 (photo retention, release only at publish, integrity checklist, upload validation), QR-1…QR-6, UP-1, UP-2, ME-1, ME-2, ON-1, ON-2, RV-1, RV-2, OP-1, BG-1…BG-4.
- [ ] Price entries, "price on request" and tax display render correctly; no selectable price control exists.
- [ ] Allergen states render correctly; `not_provided` never shown as "none".
- [ ] Trial start recorded at first successful publication (30 days) and never reset by later publications (test).

### G5 — Observability (doc 09 §13)
- [ ] Checklist F1–F34 complete with evidence.
- [ ] Every alarm triggered once and received.
- [ ] Dry-run weekly report imported by the Pilot Operations Owner; re-run produces identical CSVs.
- [ ] Test/demo/internal exclusion verified.

### G6 — Reliability and recovery
- [ ] Four restore drills complete (doc 09 §8.4) with timings.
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
