# 08 — Pilot Success Criteria (Thin End-to-End Release)

**Status:** **Accepted by the founder on 2026-12-10** (D-65), including the targets. Updated the same day for the confirmed decisions (photography in the pilot, approval separate from publishing, fast updates, support hours, per-restaurant four-week windows). Updated again on 2026-12-10 for the second founder response: the four Phase 1 languages are in the thin release (D-53). **Final decision round (R5, 2026-12-10):** the criteria added in the first update are confirmed (D-65) — PB-9, PB-10 and PH-1–PH-4 are must-pass launch criteria; PH-5–PH-10 and RV-8 are improvement metrics; usability tasks T7–T8 are part of the script. ON-4 scope confirmed (D-73). The thin release now also contains two templates, display-only offers and English/Kannada dashboards (D-37, D-20, D-28); no criterion targets changed. **R19 (2026-12-11, D-91):** the QR-6 measurement method follows the phase-1 uptime canary, every 15 minutes across all pilot restaurants; the ≥ 99.5 % target is unchanged. Before R19 this row said every 1 minute while doc 09 said every 5 minutes, an inconsistency that this change resolves; at 15-minute resolution each failed run counts as 15 minutes unavailable, so one failed run uses about 7 % of the monthly 99.5 % allowance (about 216 minutes). **R22 (D-92):** the check is now a Lambda uptime check every 5 minutes (each failed run counts as 5 minutes, about 2 % of the allowance), and QR-4 adds a total first-load transfer budget of 300 KB; targets otherwise unchanged. **R25 (D-65):** QR-4 is also run with a 300-item test menu (snapshot ≤ 120 KB gzip, LCP ≤ 2.5 s). **R27 (D-95, confirmed R28):** no CDN; public traffic is measured from the Caddy access log on the instance and the BG-2 outage drill changes (no stale menu or fallback copy, D-86 superseded). No target changed. QR-6 stays at ≥ 99.5 % (D-65); with one instance and downtime accepted, a full rebuild (up to 4 h) in a month would miss it, and such a miss is recorded and reviewed with the founder.
**Scope guard:** This document adds **no product features**. Every measurement uses data the thin release already produces (audit log, workflow timestamps, publications, structured logs) or internal operations tooling (scripts, spreadsheets, web-server access logs, an issue tracker).

---

## 1. What the thin pilot release contains (confirmed, D-29 and D-66)

| In the thin release | Later in Phase 1 (after pilot validation) |
|---|---|
| Internal team creates restaurant, invites owner; owner invites manager/staff | AI menu extraction |
| Manual category/item entry; price entries (Half/Full etc.), price on request, tax display | AI translation drafts and AI menu extraction (D-25) |
| **Translations: English, Kannada, Hindi, Tamil; owner-selected languages approved by the owner, others by Menuly; English fallback** (D-53, D-51, D-18) | |
| Fast updates of price and availability by Owner, Manager and Staff (D-41) | Customer-side analytics beyond QR opens and visits |
| Governed content and branding approved by the owner ("Save Changes & Approve" / "Save as Draft"; external approvals recorded with evidence; dietary and allergen data in-app only, D-12 R25) | Restaurant analytics dashboard |
| **Photography: restaurant-supplied and team-captured photos, editing, previews, owner approval** | Payment gateway and recurring billing (D-39) |
| **Explicit publish by an authorized Menuly team member**; immutable snapshots; rollback | Templates 3–5, search, filters, other featured sections |
| **Two** public templates with a manual language selector, on `{slug}.menuly.co.in` (D-37); display-only offers section (D-20) | Printable QR poster |
| Permanent QR `menuly.co.in/q/{code}` and PNG/SVG download | |
| Trial: automatic pause at day 30 with a neutral paused page, read-only dashboard, no dashboard access after the 30-day recovery period, 7-day grace for lapsed paid subscriptions; pilot restaurants on the standard trial, pause at day 30 unless subscribed (D-93, R30); payments recorded manually (D-04, D-39) | |
| Restaurant and admin dashboards in English and Kannada (D-28) | |

## 2. How to read the criteria

- **Must-pass launch criteria (M):** hard gates. Each must be met **before the first pilot restaurant's QR is placed in public**, and must keep holding during the pilot. A breach of an M criterion during the pilot triggers the stop rules in §6.
- **Improvement metrics (I):** measured during the pilot to learn and to decide what to build next. Missing an I target does not stop the pilot; it produces a finding with a cause.
- **Onboarding vs recurring effort:** initial onboarding effort (ON-4, ON-5, and onboarding-phase photography time PH-5, PH-9) is always reported separately from recurring operational effort after go-live (OP-2, OP-3).
- **Small-sample rule:** with 10–15 restaurants (D-29 amended, R29), report per-restaurant values and medians, not percentages with false precision. Use counts like "4 of 5 owners". One outlier restaurant should not drive a decision; investigate it instead.

## 3. Measurement setup (no new product features)

Full event names, fields, sources and retention are specified in [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md).

| Source | Already in design? | Used for |
|---|---|---|
| `audit_logs` (actor, action, target, timestamp) | Yes | onboarding timestamps, who made updates, approval records |
| Workflow state timestamps (revisions, review targets, publications) | Yes | review turnaround, publish latency |
| `publications` table | Yes | version history, correctness checks |
| Structured API/worker logs and job metrics | Yes | job success, errors, latency |
| QR redirect logs (API, authoritative for QR opens) and the Caddy access log (journald on the instance, daily archives in S3 kept 180 days as the D-49 working value, final value after counsel, restricted access; D-95) | Ops config | QR opens (`menuly.co.in/q/*`), menu loads, error rates. Logs contain IP addresses: aggregate for counting only |
| Uptime check (scheduled Lambda every 5 min, D-92 item 2, kept by D-95) and propagation probe (`ops.propagation_probe`) | Ops tooling | uptime, propagation probe |
| Reconciliation script (read-only SQL + snapshot comparison) | Ops tooling | version correctness |
| Lighthouse CI + manual device test matrix | Ops tooling | performance, accessibility, QR scanning |
| Team time log (shared spreadsheet: person, restaurant, activity, minutes) | Process | operational effort |
| Issue tracker with severity labels (e.g. GitHub Issues) | Process | bugs, failure scenarios |
| Support log (spreadsheet: channel, restaurant, category, time to resolve) | Process | support load |
| Observed usability sessions (script in §7) and short owner interviews | Process | review/approval and update experience |

Team time log activity categories: `account_setup`, `data_collection`, `data_entry`, `content_writing`, `photo_shoot`, `photo_editing`, `photo_travel`, `translation`, `review_chasing`, `external_approval_recording`, `publishing`, `qr_print_install`, `support`, `bug_workaround`, `other`. Each entry is also tagged `phase = onboarding` (before first publication) or `phase = recurring` (after), so the two kinds of effort are reported separately.

## 4. Criteria by area

### 4.1 Restaurant onboarding time

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| ON-1 | M | Account setup completes end to end (create restaurant, invite owner, owner sets password and logs in) without engineer help or direct DB edits | 100% of pilot restaurants | Audit log + team time log `account_setup`; any engineer involvement logged as an issue | Proves the foundation works without hand-holding; any DB edit is an unsupported workflow |
| ON-2 | M | Invitation and password-reset emails delivered | 100% delivered within 5 min in launch testing (Gmail, Outlook, one Indian ISP mailbox) | Scripted test before launch; SES delivery metrics during pilot | Owners cannot start if the email never arrives or lands in spam |
| ON-3 | I | Elapsed time from `restaurant.created` to first publication | Median ≤ 5 working days; no restaurant > 10 working days | Audit log timestamps | Shows how fast restaurants see value; the 30-day trial starts at first publication (D-05) |
| ON-4 | I | Team active time to first publication | Median ≤ 4 h for a menu of ≤ 60 items; report minutes per item for larger menus | Team time log until first publication. **D-73 (confirmed):** the four-hour target covers menu entry only; photography (`photo_shoot`, `photo_editing`, `photo_travel`, reported under PH-5/PH-9) and translation (`translation`) are excluded and reported separately; total onboarding effort is also reported | Main input for the setup fee and team capacity planning |
| ON-5 | I | Owner active time to first publication | Median ≤ 60 min | Owner self-report at exit interview + observed sessions | High owner effort predicts drop-out during onboarding |
| ON-6 | I | Waiting time attributable to the restaurant (missing info, slow replies) | Recorded for every restaurant; no target | Team notes per blocker with dates | Separates product delays from restaurant delays when reading ON-3 |

### 4.2 Menu creation and data-entry effort

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| ME-1 | M | No lost edits: every save either persists or shows a clear conflict/error | 0 lost edits in launch testing (including session expiry mid-edit, two editors on one item, network drop) | Scripted test cases before launch; issue tracker during pilot | Lost work destroys trust in the dashboard immediately |
| ME-2 | M | Published prices match the restaurant's confirmed price list | 100% of items checked before go-live (second person compares public menu to the source the owner confirmed) | Pre-launch checklist per restaurant, signed off in the time log | A wrong price causes counter disputes; this is the highest customer-visible risk |
| ME-3 | I | Team data-entry time per item (name, category, price, short description) | Median ≤ 2 min/item | Team time log `data_entry` ÷ items created | **Baseline for the AI extraction business case**: AI import (later stage L2) is worth building only if it beats this materially |
| ME-4 | I | Items needing correction after owner review | ≤ 15% of items | Review decisions = `changes_requested` ÷ items reviewed | Measures data-collection quality and how much owner attention entry errors consume |
| ME-5 | I | Items published with a description | Report per restaurant; no target | Snapshot inspection | Tells us how much content the team must write vs collect, an input to service pricing |
| ME-6 | I | Data-entry friction issues logged by team | Trend down week over week | Issue tracker label `entry-ux` | Cheap usability fixes before scaling the team |

### 4.3 Owner review and approval experience

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| RV-1 | M | Every governed field on the public menu has a recorded approval (actor, timestamp, channel) | 100%, checked by the reconciliation script before launch and daily during the pilot | Reconciliation script (§3) | Confirmed principle: nothing unapproved is published; also the restaurant's accountability record for allergen/dietary data |
| RV-2 | M | Owners can complete a review on their own phone | ≥ 4 of the first 5 owners complete the observed review task (§7, task T3) without help | Observed sessions | If owners cannot approve unaided, the whole content workflow depends on the team |
| RV-3 | I | Time from review sent to owner decision | Median ≤ 2 days; no review > 5 days | Workflow timestamps | Approval latency is the most likely bottleneck in the managed service |
| RV-4 | I | Owner active time per review of ~30 items | Median ≤ 15 min | Observed sessions + self-report | Long reviews lead to rubber-stamping or abandonment |
| RV-5 | I | Approvals made in-app by the owner vs recorded externally by the team (D-12) | ≥ 60% in-app | `approvals.channel` | Shows how much the team depends on WhatsApp approvals and the evidence workload |
| RV-8 | I | Time from owner approval to internal publish | Median ≤ 1 working day | Approval timestamps vs baseline `activated_at` | Approval and publishing are separate (D-13); this measures the team's publish turnaround |
| RV-6 | I | Reminders needed per review | Median ≤ 1 | Team time log `review_chasing` entries | Measures hidden operational cost of approvals |
| RV-7 | I | Owner ease rating for reviewing and approving | Median ≥ 4 on a 1–5 scale | One question at exit interview | Simple, comparable signal across restaurants |

### 4.4 Publishing reliability and version correctness

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| PB-1 | M | Unapproved, hidden, archived or draft content appearing publicly | 0 occurrences: automated tests green before launch; daily reconciliation during pilot | Test suite + reconciliation script | Core trust guarantee |
| PB-2 | M | Cross-tenant exposure (one restaurant's data shown for another host or user) | 0: isolation suite green for 100% of tenant endpoints; host-swap test on public API | Automated tests; manual host-swap test per restaurant at go-live | Severe trust and legal risk |
| PB-3 | M | Current publication matches database state (approved content + live fields) after the debounce window | 0 unexplained mismatches per daily reconciliation run | Reconciliation script compares current snapshot with what the builder would produce now | Detects silent republish failures that tests do not catch |
| PB-4 | M | Failed publication leaves the previous version live | Proven in launch testing (forced builder failure, forced schema-validation failure) | Failure drill | A broken publish must never blank the menu |
| PB-5 | M | Rollback to a previous publication | ≤ 5 min from decision to live, rehearsed before launch | Timed drill, recorded in runbook | Fast recovery from a bad publish |
| PB-6 | M | Change-to-public propagation for price/availability | p95 ≤ 60 s, maximum ≤ 5 min | Synthetic probe: change a price on a test restaurant in production hourly, poll the public endpoint | Stale prices create disputes at the counter (risk R3) |
| PB-7 | I | Publication jobs succeeding on first attempt | ≥ 99% (retries recover the rest; 0 permanently failed) | Job metrics | Early warning of fragile jobs |
| PB-8 | I | Publication history explains every public change | 100% of sampled public changes trace to a public snapshot with trigger, baseline and actor | Weekly sample of 10 changes | Needed to answer "who changed my menu?" support questions |
| PB-9 | M | A fast update never exposes drafts or approved-but-unpublished content | 0 occurrences: automated tests (approve a newer revision, then fast-update a price; public governed fields unchanged) + daily reconciliation | Test suite + reconciliation check `fast_update_matches_baseline` | Confirmed requirement D-63 |
| PB-10 | M | Approval alone never changes the public menu | Proven in launch testing; daily reconciliation | Test + reconciliation | Confirmed requirement D-13 |

### 4.5 QR accessibility and mobile performance

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| QR-1 | M | QR resolves to the correct restaurant across scanners | 100% on the test matrix: ≥ 5 Android phones (including one low-cost model), ≥ 2 iPhones; default camera, Google Lens and at least two UPI-app scanners | Manual test matrix before launch, repeated for each printed format | Customers use whatever scanner they already have; UPI apps are a common scanner in India |
| QR-2 | M | Printed QR readability in the restaurant | 100% scan success at 30–60 cm in the actual seating light, for every print placement | In-venue check at installation, recorded per placement | A QR that fails in dim lighting is a failed menu |
| QR-3 | M | QR survives branding, template and slug change | Proven in launch testing | Scripted test | Confirmed requirement: the printed QR never breaks |
| QR-4 | M | Lab performance on the reference profile (mid-range Android, throttled slow 4G) | LCP ≤ 2.5 s; first-load JS ≤ 120 KB gzip; snapshot ≤ 60 KB gzip for 150 items; **a 300-item test menu also passes with snapshot ≤ 120 KB gzip and LCP ≤ 2.5 s (D-65, R25)**; **total first-load transfer ≤ 300 KB, first-viewport images ≤ 100 KB (WebP with JPEG fallback, D-30), other images lazy-loaded (D-92)** | Lighthouse CI on every build; budget failure blocks deploy | Enforces the budget before real users see regressions |
| QR-5 | M | Accessibility of the template | 0 serious/critical axe violations; text contrast ≥ 4.5:1; touch targets ≥ 44 px | axe in CI + manual check | Readability on small screens in bright or dim light |
| QR-6 | M | Public menu availability | ≥ 99.5% per month; monitor in place before launch | Uptime check every 5 min covering every pilot restaurant (doc 09 §5.5, D-92; a failed run counts as 5 min unavailable) | Menu down = restaurant has no menu |
| QR-7 | I | Field time-to-menu in each restaurant (scan → menu readable) on a low-cost Android phone using the venue's real mobile signal | Median ≤ 4 s, worst ≤ 8 s over 5 scans per restaurant | Team performs scans at installation and in week 3; screen-recorded timing | Lab numbers miss basements, crowded networks and in-app browsers |
| QR-8 | I | Menu loads per restaurant per week and share arriving via QR | Report only; no target | API QR log and Caddy access log (`/q/*` vs direct) | First evidence that customers actually scan (handover §19) |
| QR-9 | I | Error rate on public endpoints | < 0.5% 5xx responses | Caddy access log (`public_traffic_daily`) | Detects problems users do not report |

### 4.6 Menu update and republishing workflow

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| UP-1 | M | Staff can mark an item sold out from a phone | ≥ 4 of 5 observed staff complete in ≤ 30 s without help | Observed task T4 (§7) | Availability is the most frequent real-world update |
| UP-2 | M | Concurrent edits never overwrite silently | Proven in launch testing (owner edits price while team edits content) | Scripted test | Prevents lost or contradictory changes |
| UP-3 | I | Price/availability changes made by restaurant users, not the team | ≥ 70% by week 4 | Audit log `actor_kind` on `item.prices_updated` and `item.availability_updated` | Tests the core self-service hypothesis; if low, the subscription value is weaker and team cost is higher |
| UP-4 | I | Restaurants making at least one self-update per week | ≥ half of pilot restaurants from week 3 | Audit log | Signals ongoing engagement rather than one-time setup |
| UP-5 | I | Reports of an outdated public menu (from owner, staff or customers) | ≤ 1 per restaurant per month | Support log category `menu_outdated` | Direct measure of menu freshness |
| UP-6 | I | Turnaround when the team makes a change on request | Median ≤ 4 working hours | Support log (request time → audit timestamp) | Sets the service level we can promise |

### 4.7 Operational effort from the Menuly team

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| OP-1 | M | Routine operations possible without an engineer or DB access: onboard, edit, publish, roll back, take menu offline, reset password, remove a staff member | 100%, each covered by a runbook and rehearsed once | Runbook drills before launch | Engineers must not be the operations team; also limits risky direct DB access |
| OP-2 | I | Ongoing team time per live restaurant after first publication | Median ≤ 1 h per restaurant per week by week 4 | Team time log after go-live | Decides whether the subscription can cover service cost |
| OP-3 | I | Support contacts per restaurant | ≤ 2 per week by week 3, trending down | Support log | Support load scales linearly with restaurants |
| OP-4 | I | Engineer interventions (anything needing code, scripts or DB access) | ≤ 1 per restaurant over the pilot; each produces an issue | Issue tracker label `engineer-intervention` | Each one is a missing admin capability or a bug |
| OP-5 | I | Share of team time by activity category | Report only | Team time log | Shows which step to automate first (extraction, review chasing, data collection) |

### 4.7a Photography (confirmed in R5, D-65; photography in the pilot, D-66)

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| PH-1 | M | Originals and edited masters retained for every published photo | 100%: each published photo version has a valid source asset and edited asset in private storage with matching checksum | Reconciliation check `photo_assets_retained` | Confirmed requirement (D-66); restaurant ownership after payment |
| PH-2 | M | Only approved, published photo versions are publicly reachable | 0 public URLs for originals, masters, or unpublished renditions | Test suite + reconciliation `published_images_match_baselines` | Approved-but-unpublished content never public (D-62) |
| PH-3 | M | Image-integrity checklist completed for every published photo | 100% | `photo_versions.integrity_checklist` | Food images must show the actual dish (D-66) |
| PH-4 | M | Upload validation | Oversize, wrong type, polyglot, decompression-bomb and HEIC test files all handled correctly | Upload test corpus before launch | Security requirement |
| PH-5 | I | Team editing time per photo | Median ≤ 20 min | Time log `photo_editing` ÷ photos edited | Input to photography package pricing |
| PH-6 | I | Revision rounds per approved photo | Median ≤ 1 change request | Photo versions per task | Shows editing quality and owner expectations |
| PH-7 | I | Source received → owner approval | Median ≤ 5 working days | Photo task timestamps | Photography is likely the longest onboarding step |
| PH-8 | I | Items live with an approved photo at first publication | Report per restaurant; no target | Baseline contents | Tells us whether restaurants go live before photos are complete (D-52) |
| PH-9 | I | On-site shoot time per item photographed | Report only | Time log `photo_shoot` ÷ items | Input to on-site pricing and travel decisions |
| PH-10 | I | Owner rating of photos | Median ≥ 4 on a 1–5 scale | Exit interview | Value of the photography service |

### 4.8 Critical bugs, failure scenarios and support

**Severity definitions**

| Severity | Definition | Examples |
|---|---|---|
| S1 — critical | Data exposure, wrong public data at scale, or menu unavailable | Cross-tenant leak, unapproved content public, wrong prices on many items, menu down, data loss |
| S2 — major | Core workflow blocked for a restaurant, no workaround | Cannot log in, cannot publish, cannot mark items sold out |
| S3 — minor | Workflow impaired, workaround exists | Sort order wrong, confusing error message |
| S4 — cosmetic | Visual or wording issue | Alignment, typo |

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| BG-1 | M | Open S1/S2 bugs at launch | 0 | Issue tracker | Basic launch hygiene |
| BG-2 | M | Failure drills passed before launch (list below) | 100% | Drill log in the runbook | Proves recovery works before a real incident |
| BG-3 | M | Monitoring and alerting live: uptime, 5xx rate, job failures, publish propagation probe, error tracking | All alerts tested by triggering them once | Alert drill | Problems must be found by us before restaurants report them |
| BG-4 | M | Support coverage communicated: Monday–Saturday 9 AM–9 PM IST, named primary support contact, founder as technical escalation owner (D-67), out-of-hours emergency contact: the founder by phone, tested before launch (D-47) | Communicated to each restaurant at onboarding | Onboarding checklist | Owners must know whom to call when the menu is wrong at dinner time |
| BG-5 | I | S1 response during support hours | Acknowledge ≤ 30 min, mitigate ≤ 4 h | Incident log | Limits the damage of the worst failures |
| BG-6 | I | S2 resolution | ≤ 2 working days | Issue tracker | Keeps restaurants able to operate |
| BG-7 | I | S1 incidents during pilot | 0 target; every one gets a written post-incident review and regression test | Incident log | Learning loop before scaling |
| BG-8 | I | New S3/S4 bugs per week | Trending down from week 2 | Issue tracker | Indicates stabilisation |

**Failure drills required for BG-2**

1. Publication builder fails → previous publication stays live.
2. Database restored from the newest hourly dump into a scratch database (D-27 as amended by D-95) → app works against it; isolation tests pass; RPO ≤ 1 h and RTO ≤ 4 h measured.
3. API unavailable → Caddy serves the static error page on menu and dashboard hosts, never a raw error (D-85); instance stopped → the uptime alarm fires within 15 min. There is no stale menu or fallback copy during an outage (D-86 superseded by D-95).
4. Worker stopped for 15 min → jobs resume and catch up; the menu-consistency alert fires (doc 09 §7.2).
5. Bad deploy → rolled back to the previous release within 15 min.
6. Unknown, mistyped or retired slug → neutral page, no data from another restaurant.
7. Revoked or expired session mid-edit → user re-authenticates without losing the unsaved form contents or the error is explicit.
8. Compromised owner account → team can revoke sessions and reset access via admin UI.

## 5. Pilot cadence

| Checkpoint | When | Output |
|---|---|---|
| Launch gate | Before the first QR is placed in public | All M criteria checked and signed off by founder |
| Per-restaurant go-live check | Each restaurant, before its QR is installed | ME-2, QR-2, PB-2 host-swap test, BG-4 communication |
| Weekly review | Every week of the pilot | M criteria still holding; I metrics table per restaurant; top 5 issues |
| Exit review | Only when **every** pilot restaurant has been live ≥ 4 weeks, each counted from its own first successful publication (D-65) | Go / fix-first / rethink decision for the remaining features |

**Proposed exit rule:** proceed to the remaining Phase 1 features when (a) every M criterion held throughout the pilot, or each breach was fixed with a regression test and post-incident review, and (b) each of the eight areas has its primary I metric met or a documented cause the founder accepts. The primary I metrics are ON-4, ME-3, RV-3, PB-7, QR-7, UP-3, OP-2, BG-6 and PH-7 (PH-7 is a confirmed improvement metric; its use as a primary exit metric is part of this proposed rule). Missing an improvement target produces a finding and an explanation, never an automatic pilot failure (D-65).

## 6. Stop rules during the pilot

| Trigger | Action |
|---|---|
| Any cross-tenant exposure or unapproved content public (PB-1, PB-2) | Pause onboarding of new restaurants; take affected menus to last known-good publication; fix + regression test + post-incident review before resuming |
| Wrong prices on a public menu caused by the system | Roll back affected publication; notify owner; root cause before next publish of that restaurant |
| Public menu availability below 99% in any week | Freeze feature work; fix reliability first |
| Propagation p95 above 60 s for 2 consecutive days | Investigate before any further deploys |
| Two or more owners unable to approve without help (RV-2 trend) | Stop adding restaurants; fix the review UX first |

## 7. Observed usability session script

Run with each of the first 5 owners and at least one staff member per restaurant, on **their own phone**, in their language of comfort (dashboards are available in English and Kannada, D-28; the facilitator may translate verbally for other languages). Record which UI language each participant used. Record success (unaided / with hint / failed), time, and comments. No coaching unless the participant is stuck for 60 s.

| Task | Participant | Success measure |
|---|---|---|
| T1 Accept invitation and log in | Owner | Unaided, ≤ 3 min |
| T2 Find an item and change its price | Owner | Unaided, ≤ 1 min; change visible on the public menu |
| T3 Review a prepared batch of ~10 items, approve 8, request a change on 2 with a comment | Owner | Unaided; correct decisions recorded |
| T4 Mark an item sold out, then available again; change one price | Staff | Unaided, ≤ 30 s each |
| T5 Preview the public menu and find the QR download | Owner | Unaided, ≤ 2 min |
| T6 Scan the printed QR at a table and find a named dish | Customer stand-in (staff or friend) | Unaided, ≤ 30 s from scan to dish |
| T7 Review 5 photo previews: approve 4, request a change on 1 | Owner | Unaided; correct decisions recorded |
| T8 Edit a description and choose "Save Changes & Approve"; confirm the public menu is unchanged until the team publishes | Owner | Unaided; owner understands that publishing is separate |

Exit interview (5 minutes): ease rating (1–5) for updating prices, reviewing content, and the public menu; "What would stop you using this?"; "What did you ask the Menuly team to do for you?"

**Language usage and dish-detail browsing (D-23):** these pilot research questions are answered **through interviews only** — owner and staff are asked which menu languages customers used or asked about, and whether customers open dish details. No language-preference or dish-view analytics are collected in the first pilot. Answers are recorded per restaurant in the review notes, not as metrics.

## 8. Decisions and prerequisites

Resolved on 2026-12-10: targets accepted; final review after every restaurant has ≥ 4 weeks live; photography included; support hours and roles; issue tracker (GitHub Issues) and time log (Google Sheets, Pilot Operations Owner).

Resolved since: four Phase 1 languages in the pilot (D-53); time-log category `translation` added so translation effort is reported, not hidden (a measurement detail, not a new criterion). Resolved in R5: PH-1…PH-10, RV-8, PB-9, PB-10 and usability tasks T7–T8 confirmed (D-65); out-of-hours contact is the founder by phone (D-47); ON-4 covers menu entry only, excluding photography and translation (D-73).

No founder decision in this document remains open. The exit rule in §5 is still labelled "proposed" as written in the accepted document; it applies at the exit review and is not a launch gate.
