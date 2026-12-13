# 11 — Proposals for Decisions A–E (all decided 2026-12-10)

**Status:** **All five proposals were decided by the founder on 2026-12-10** (R5, recorded in `07-decision-register.md`); this document is kept as the reasoning behind those decisions. **R27 note:** the infrastructure named here (CloudWatch Logs, CDN and load-balancer logs, RDS point-in-time recovery) is that of the time. Under D-95 (R27, confirmed R28) logs are kept in journald on the instance and as daily archives in S3 for 180 days, traffic comes from the Caddy access log, and the database is backed up by hourly dumps (14 days) and daily snapshots (7 days); "CloudWatch only" in D-26 now means the application logs only. Doc 09 and the register are current. A: D-26 confirmed (free Sentry if verified, else CloudWatch only; verification pending). B: D-23 B confirmed (first-visit flags in later stages, after legal review). C: D-49 confirmed as working values (180 days / ≥ 3 years; final values after counsel). D: D-48 confirmed (cheapest verified plan, 2–3 seats; price to verify). E: D-04 confirmed including the automatic pause, no extensions, post-recovery state and the paid-lapse grace. Each section ends with its decision status. Periods proposed in §C and §E are inputs for counsel, not deletion periods (D-31). Legal points are my understanding, not legal advice; counsel confirms them before Menuly scales beyond the pilot (D-71 amended by D-96, R29). **R29:** D-26 decided as the application logs only (no Sentry in the pilot).

---

## A. Sentry cost (D-26)

### Findings (checked 2026-12-10)
- Sentry offers a free **Developer** plan for **one user**, with error monitoring and email alerts. Several sources report **5,000 errors per month** included. The official pricing page excerpt I could see did not show the quota directly, so it must be confirmed on [sentry.io/pricing](https://sentry.io/pricing/) before relying on it.
- Paid plans reported: Team from about **26 USD/month** (annual billing), Business about **80 USD/month**.
- Sources: [Sentry pricing](https://sentry.io/pricing/), [Sentry pricing docs](https://docs.sentry.io/pricing), [last9 breakdown](https://last9.io/blog/sentry-pricing/), [Capterra](https://www.capterra.com/p/165426/Sentry/pricing/).

### Expected pilot usage
| Source | Expected errors/month | Notes |
|---|---|---|
| API and worker | 50–500 | Mostly validation edge cases; a bad release could spike |
| Restaurant and admin dashboards | 50–500 | Few users |
| Public menu | 100–2,000 normally | ~3,000 loads/day across 10 restaurants. A single broken release could produce thousands per day |

Normal use fits within 5,000/month. The risk is a burst from the public menu.

### Proposal
1. Use the free Developer plan **only if** (a) the 5,000 errors/month quota and one-user limit are confirmed on the official page, (b) the plan's terms allow this use, and (c) the privacy check passes. The privacy settings are: default PII sending off, IP address storage disabled, request bodies and cookies scrubbed, an EU or US data region (no India region; counsel to accept the transfer).
2. Protect the quota: send public-menu errors at a 10–25% sample rate; client-side rate limit; inbound filters for browser extensions and known noise; Sentry's spike protection if available on the free plan.
3. One user is enough: the founder is the technical escalation owner. The Pilot Operations Owner does not need Sentry access.
4. CloudWatch remains the primary source for alarms (doc 09). Sentry adds stack traces, grouping and frontend errors.
5. **If any check fails, or if the quota is exceeded two months running: use CloudWatch only.** Frontend errors then go to a small `/api/client-errors` endpoint that writes structured logs (no new service). No paid plan without founder approval.

**Decision (R5, D-26 confirmed):** free Sentry if the checks pass, otherwise CloudWatch only. **R29:** the founder chose the application logs only; Sentry is not used in the pilot.

---

## B. Customer analytics privacy: unique visitors (D-23, later stages only)

The first-pilot restriction stays in force: only restaurant-level QR opens and menu visits; no dish, category or language views; no cross-restaurant or advertising profiles (confirmed). This section is for a **later** decision.

### Options

| Option | How it works | What it can count | Accuracy in India | Privacy implications |
|---|---|---|---|---|
| **0. No unique counting** (first pilot) | Count QR opens and menu loads only | Visits, not people | Exact for what it measures | Lowest; only access logs |
| **1. Daily salted hash (server-side)** | Hash of (truncated IP + user agent + restaurant + daily random salt); salt destroyed each day | Daily unique visitors only; weekly/monthly cannot be combined | **Poor**: mobile carriers in India widely use carrier-grade NAT, so many phones share an IP; similar phones share user agents. Undercounts | Processes IP addresses (likely personal data) transiently; nothing stored on the device |
| **2. Anonymous random ID in browser storage** | Random ID in `localStorage` for that restaurant's subdomain, rotated every 30 days, sent with events | Daily, weekly and monthly uniques (approximate) | Over-counts when storage is cleared; QR-scanner in-app browsers often clear storage | A persistent pseudonymous identifier on the device. Under the DPDP Act it is safest to treat it as personal data. It can be seen as **tracking**, which the Act restricts for children, whose age we cannot know. Needs notice and legal review |
| **3. First-visit flags (recommended for later)** | The browser stores only the dates it last visited this restaurant's menu (e.g. `last_day`, `last_week`, `last_month`). It sends booleans (`first_visit_today`, `first_visit_this_week`, `first_visit_this_month`), never an identifier | Daily, weekly and monthly uniques (approximate), per restaurant | Same storage-clearing over-count as option 2 | No identifier leaves the device; the server cannot link visits together. Lowest-risk way to estimate uniques. Still disclose in the privacy notice; counsel to confirm whether storing dates on the device needs consent |

### Practical implications
- `localStorage` is separate per subdomain, so options 2 and 3 can never produce cross-restaurant profiles. This satisfies confirmed decision 95 by design.
- No option should use cookies on `.menuly.co.in` or any third-party analytics script.
- Report uniques as **estimates** with a visible definition, as doc 08 requires.

### Applicable Indian requirements (to be confirmed by counsel)
- DPDP Act, 2023 and DPDP Rules, 2025 (phased commencement; check what is in force at launch): notice, lawful basis/consent, purpose limitation, security safeguards, breach intimation, erasure, grievance contact. The restriction on tracking and behavioural monitoring of children applies.
- CERT-In Directions (2022): access logs are ICT logs and must be retained (see C), which is separate from analytics.

**Recommendation:** first pilot: option 0 (as confirmed). Later: option 3, after legal review. Do not adopt option 2 unless counsel confirms its basis and a clear need appears.
**Decision (R5, D-23 B confirmed):** option 3 (first-visit flags) for later stages, only after legal review; option 0 in the first pilot.

---

## C. Log retention and statutory retention by data category (D-49)

The technical setting is **180 days** for application and operational logs, and audit trails at least **3 years**, as confirmed working values (D-49, R5); final values after counsel. Categories that may carry **different** legal obligations, for counsel to confirm. The "proposed technical setting" column is input for counsel; no deletion period applies until counsel confirms it (D-31):

| Data category | Where | Possible obligation (to confirm) | Proposed technical setting until confirmed |
|---|---|---|---|
| Application, CDN, load-balancer and database logs (contain IPs) | CloudWatch Logs, S3 logs bucket | **CERT-In Directions (2022):** ICT system logs kept for a rolling **180 days within Indian jurisdiction**. **DPDP Rules, 2025:** reported to include retention of certain personal data, traffic data and processing logs for **at least one year** for specified purposes | 180 days in `ap-south-1`; raise to 1 year for the categories counsel identifies |
| Security logs (auth events, CloudTrail, break-glass access) | DB events, CloudTrail, RDS logs | CERT-In 180 days minimum; incident investigations may need longer | CloudTrail 1 year; auth events with audit trail (≥ 3 years) |
| Audit trail and approval records (including external approval evidence) | `audit_logs`, `approvals`, evidence in S3 | No specific statute identified; contract disputes are generally subject to the Limitation Act, 1963 (typically 3 years for contract claims) | ≥ 3 years (confirmed minimum), subject to legal review |
| Invoices, payments, GST records | Billing tables (later), accounting system | **CGST Act, 2017:** accounts and records generally kept for about 6 years (72 months from the annual return due date). **Companies Act, 2013:** books of account for 8 years | Retain for the period counsel/CA specifies; never auto-purge |
| Photography contracts and rights records | `service_records`, contracts | Contract/limitation periods; ownership or licensing terms in the signed agreement (D-22) | Life of account + 3 years (proposal) |
| Restaurant account data (owners, staff) | DB | DPDP: erase when the purpose ends, unless law requires retention | Life of account; then per D-31 |
| Restaurant menu content and photos | DB, S3 | Contract with the restaurant; restaurant ownership after payment is business intent only, subject to the signed agreement and counsel (D-22) | Life of account; deletion only by explicit, approved process (see E) |
| Team time logs and support logs | Google Sheets | DPDP purpose limitation (employee/contractor data) | Life of pilot + 3 years, then review |
| Customer access-log data (IP, user agent) | Logs bucket | CERT-In vs DPDP minimisation | 180 days; aggregates only after that |
| Backups | Hourly database dumps (14 days) and daily EBS snapshots (7 days) since D-95 (written as RDS PITR at the time), monthly exports | Backups contain all of the above; erasure requests interact with backup retention | PITR 14 days; monthly exports 12 months; document how erasure applies to backups |
| Incident records | GitHub Issues | CERT-In 6-hour reporting; DPDP breach intimation | Permanent (no personal data in issues) |

**Decision (R5, D-49 confirmed as working values):** 180 days for logs and ≥ 3 years for audit and approvals now; counsel confirms each row before Menuly scales beyond the pilot (D-96, R29). Until a counsel-approved policy exists, restaurant data is kept and exported on request (D-31, confirmed).

---

## D. Google Workspace (D-48)

### Findings (checked 2026-12-10)
- Google's India page lists the **Starter** tier at about **₹270 per user per month** with a one-year commitment, plus an introductory price for new customers (reported ₹160.65 for the first 20 users). Prices exclude 18% GST.
- Google appears to have **restructured its India plan names in 2026**. One reseller lists a lower **"Base"** tier at about **₹99 per user per month**. I could not confirm "Base", its storage, or its admin features on a Google page.
- Reported Starter storage: **30 GB pooled per user**.
- Sources: [Google Workspace India (business)](https://workspace.google.com/intl/en_in/lp/business/), [Google Workspace AI features and pricing update](https://knowledge.workspace.google.com/admin/billing/ai-features-and-pricing-updates-for-google-workspace-business-editions), [IT for SMEs India pricing](https://itforsme.in/pricing/google-workspace-india), [Unico Connect](https://unicoconnect.com/google-workspace-pricing-india).

### Requirements for the pilot workbook
1. Company-owned account on `menuly.co.in` (confirmed).
2. Admin-enforced 2-step verification for all users.
3. Ability to restrict sharing outside the organisation (the roster tab holds personal data).
4. Sheets version history.
5. Storage: Sheets use very little; < 1 GB expected.

### Proposal
- Seats: **2–3** (founder, Pilot Operations Owner, primary support contact). Avoid sharing the workbook with personal Gmail accounts.
- Plan: the **lowest tier that meets requirements 1–4**. If "Base" exists for `menuly.co.in` and supports custom-domain accounts, enforced 2-step verification and external-sharing controls, use it. Otherwise use Starter.
- Verification steps before purchase: (1) open the India pricing page signed in as an admin of `menuly.co.in`; (2) confirm plan name, price, storage and commitment term; (3) confirm in the plan's admin feature list that 2-step verification enforcement and external sharing controls exist; (4) record the result in the decision register.
- Upgrade only on a demonstrated storage or collaboration need (confirmed).

**Decision (R5, D-48 confirmed):** requirements 1–4 and 2–3 seats approved; the cheapest plan verified to meet them is bought. Price and feature verification is pending (doc 07 §2.3).

---

## E. Trial expiry and subscription expiry (D-04)

> **Decided (D-04, confirmed 2026-12-10):** after the 30-day trial the public menu is paused; the same QR shows a neutral paused page; the dashboard is read-only; data and photos are preserved; a 30-day recovery period follows in which the restaurant can subscribe and reactivate without rebuilding; permanent deletion follows a separate retention and legal policy. **This supersedes the grace period, the 12-month paused retention and the deletion procedure proposed below.** **Decided in R5:** the pause is automatic at day 30, always, with no extensions — including during the pilot, which supersedes the "pilot-specific recommendation" below (D-04a); after the recovery period the menu stays paused and the dashboard read-only, and a Menuly Admin can still reactivate (D-04b); a lapsed paid subscription gets a 7-day grace period with the menu live and notices, then the same pause (D-04c). The text below is history. **Later amendments (R25):** when the recovery period ends, restaurant users lose dashboard access (D-04b); pilot terms are set by the founder and recorded as subscriptions (D-93).

### Constraints (confirmed)
30-day trial from the first successful publication, never restarted (D-05). No destructive deletion. Never silently break permanent QR identities. Consider customer experience, data preservation, billing, reactivation and accidental data loss.

### Proposed lifecycle

| Phase | When | Public menu (via the same QR) | Restaurant dashboard | Data |
|---|---|---|---|---|
| Trial | Day 0–30 from `first_published_at` | Normal | Normal; banner from day 23 | Kept |
| Grace | Day 30–37 (7 days, configurable) | **Normal** (customers unaffected) | Normal + clear banner; owner and team notified on day 23, 27, 30, 35 | Kept |
| Paused | After grace, **only after an explicit internal action** during the pilot | Neutral page: restaurant name and "This menu is temporarily unavailable. Please ask staff for the menu." No other restaurant, no error, no aggressive advertising; optional small "Powered by Menuly" | Read-only: view content, download QR, view history; editing and publishing disabled; billing/contact actions available | **Kept in full** |
| Reactivated | On payment or team decision | Latest public snapshot served again immediately; no republish needed | Normal | Unchanged |
| Retention after pause | 12 months in paused state (proposal) | Neutral page | Read-only | Kept; restaurant can request an export at any time |
| Deletion (only if ever needed) | After 12 months, **only** after two written notices 30 days apart, an export offered, founder approval recorded, then a 30-day soft-delete period | QR code is retired but **never reassigned**; it keeps returning the neutral page or a "menu no longer available" page | — | Legal-retention categories (doc §C) kept as required |

The same flow applies to paid subscriptions that lapse: `past_due` → grace → paused (explicit action) → reactivation.

### Why this design
- **Customers** never see a broken page or another business's menu at a table.
- **Restaurants** get warnings, a grace period and instant reactivation with nothing lost.
- **Billing:** the grace period covers slow manual payments (no gateway yet, D-39).
- **Accidental data loss** is prevented: no automatic deletion exists; pausing is reversible; deletion needs founder approval and notices.
- **QR identity** is permanent: codes and old slugs are never reused.

### Pilot-specific recommendation
During the pilot, the system **records** trial dates and **shows** expiry status to internal users and the owner. It does not pause any menu automatically. Pausing is a manual, audited internal action (`menu.paused`), because pricing is still TBD and pilot restaurants may be converted, extended or kept free by agreement.

### Open sub-questions for the founder
1. Grace length (proposal 7 days).
2. Whether a paused menu shows the neutral page or keeps showing the menu with a "subscription inactive" notice to staff only.
3. Retention period in paused state (proposal 12 months), subject to counsel.
4. Whether pilot restaurants get an extended trial by agreement (the 30-day rule would still be recorded).

**Decision status:** core lifecycle decided (D-04). Sub-questions 1 and 3 are superseded by D-04 (no grace period before the pause; recovery period 30 days; deletion per the retention policy). Sub-question 2 is answered by D-04 (neutral paused page). Sub-question 4 is answered by D-04 in R5 (no extensions; automatic pause). Lapsed paid subscriptions: 7-day grace, then pause (D-04, R5).
