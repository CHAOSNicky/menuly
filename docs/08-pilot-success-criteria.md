# 08 — Pilot Success Criteria (Thin End-to-End Release)

**Status:** Draft for founder review. Targets are proposals; the founder sets the final values before the first restaurant goes live (handover §4, PRD §2).
**Scope guard:** This document adds **no product features**. Every measurement uses data the thin release already produces (audit log, workflow timestamps, publications, structured logs) or internal operations tooling (scripts, spreadsheets, CDN logs, an issue tracker).

---

## 1. What the thin pilot release contains (assumption to confirm)

Based on the agreed vertical-slice approach (`06-implementation-plan.md`, Stages 1–2):

| In the thin release | Not in the thin release (measured later) |
|---|---|
| Admin creates restaurant, invites owner; owner invites staff | AI menu extraction |
| Manual category/item entry by team or restaurant | Photography workflow and image pipeline |
| Live fields: price, availability, hide/show | Translations (English only) |
| Governed content with owner approval in the restaurant dashboard | Analytics dashboard |
| Publication snapshots, history, rollback | Subscription/trial automation |
| One public template, English, on `{slug}.{menu-domain}` | Additional templates, search/filter polish |
| Permanent QR (`/q/{code}` per D-03) and download | |

If the founder decides to include part of the photo workflow in the first pilot (D-29), photo-specific criteria will be added then. They are not assumed here.

## 2. How to read the criteria

- **Must-pass launch criteria (M):** hard gates. Each must be met **before the first pilot restaurant's QR is placed in public**, and must keep holding during the pilot. A breach of an M criterion during the pilot triggers the stop rules in §6.
- **Improvement metrics (I):** measured during the pilot to learn and to decide what to build next. Missing an I target does not stop the pilot; it produces a finding with a cause.
- **Small-sample rule:** with 5–10 restaurants, report per-restaurant values and medians, not percentages with false precision. Use counts like "4 of 5 owners". One outlier restaurant should not drive a decision; investigate it instead.

## 3. Measurement setup (no new product features)

Full event names, fields, sources and retention are specified in [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md).

| Source | Already in design? | Used for |
|---|---|---|
| `audit_logs` (actor, action, target, timestamp) | Yes | onboarding timestamps, who made updates, approval records |
| Workflow state timestamps (revisions, review targets, publications) | Yes | review turnaround, publish latency |
| `publications` table | Yes | version history, correctness checks |
| Structured API/worker logs and job metrics | Yes | job success, errors, latency |
| CloudFront standard logs (S3, 30-day retention, restricted access) | Ops config | QR redirects (`/q/*`), menu loads, error rates. Logs contain IP addresses: use for counting only, keep retention short |
| Synthetic monitor (scheduled script or CloudWatch Synthetics) | Ops tooling | uptime, propagation probe |
| Reconciliation script (read-only SQL + snapshot comparison) | Ops tooling | version correctness |
| Lighthouse CI + manual device test matrix | Ops tooling | performance, accessibility, QR scanning |
| Team time log (shared spreadsheet: person, restaurant, activity, minutes) | Process | operational effort |
| Issue tracker with severity labels (e.g. GitHub Issues) | Process | bugs, failure scenarios |
| Support log (spreadsheet: channel, restaurant, category, time to resolve) | Process | support load |
| Observed usability sessions (script in §7) and short owner interviews | Process | review/approval and update experience |

Team time log activity categories: `account_setup`, `data_collection`, `data_entry`, `content_writing`, `review_chasing`, `publishing`, `qr_print_install`, `support`, `bug_workaround`, `other`.

## 4. Criteria by area

### 4.1 Restaurant onboarding time

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| ON-1 | M | Account setup completes end to end (create restaurant, invite owner, owner sets password and logs in) without engineer help or direct DB edits | 100% of pilot restaurants | Audit log + team time log `account_setup`; any engineer involvement logged as an issue | Proves the foundation works without hand-holding; any DB edit is an unsupported workflow |
| ON-2 | M | Invitation and password-reset emails delivered | 100% delivered within 5 min in launch testing (Gmail, Outlook, one Indian ISP mailbox) | Scripted test before launch; SES delivery metrics during pilot | Owners cannot start if the email never arrives or lands in spam |
| ON-3 | I | Elapsed time from `restaurant.created` to first publication | Median ≤ 5 working days; no restaurant > 10 working days | Audit log timestamps | Determines whether a 7-day trial can start at publication (D-05) and how fast restaurants see value |
| ON-4 | I | Team active time to first publication | Median ≤ 4 h for a menu of ≤ 60 items; report minutes per item for larger menus | Team time log, all categories, until first publication | Main input for the setup fee and team capacity planning |
| ON-5 | I | Owner active time to first publication | Median ≤ 60 min | Owner self-report at exit interview + observed sessions | High owner effort predicts drop-out during onboarding |
| ON-6 | I | Waiting time attributable to the restaurant (missing info, slow replies) | Recorded for every restaurant; no target | Team notes per blocker with dates | Separates product delays from restaurant delays when reading ON-3 |

### 4.2 Menu creation and data-entry effort

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| ME-1 | M | No lost edits: every save either persists or shows a clear conflict/error | 0 lost edits in launch testing (including session expiry mid-edit, two editors on one item, network drop) | Scripted test cases before launch; issue tracker during pilot | Lost work destroys trust in the dashboard immediately |
| ME-2 | M | Published prices match the restaurant's confirmed price list | 100% of items checked before go-live (second person compares public menu to the source the owner confirmed) | Pre-launch checklist per restaurant, signed off in the time log | A wrong price causes counter disputes; this is the highest customer-visible risk |
| ME-3 | I | Team data-entry time per item (name, category, price, short description) | Median ≤ 2 min/item | Team time log `data_entry` ÷ items created | **Baseline for the AI extraction business case**: Stage 4 is worth building only if it beats this materially |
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
| RV-5 | I | Approvals made in-app by the owner (vs owner asking the team to do it) | ≥ 60% of decisions | Approval channel field / audit actor | Tests the WhatsApp-reality assumption (C2) and decides whether D-12 (recorded-on-behalf approvals) is needed |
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
| PB-8 | I | Publication history explains every public change | 100% of sampled public changes trace to a publication with trigger and actor | Weekly sample of 10 changes | Needed to answer "who changed my menu?" support questions |

### 4.5 QR accessibility and mobile performance

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| QR-1 | M | QR resolves to the correct restaurant across scanners | 100% on the test matrix: ≥ 5 Android phones (including one low-cost model), ≥ 2 iPhones; default camera, Google Lens and at least two UPI-app scanners | Manual test matrix before launch, repeated for each printed format | Customers use whatever scanner they already have; UPI apps are a common scanner in India |
| QR-2 | M | Printed QR readability in the restaurant | 100% scan success at 30–60 cm in the actual seating light, for every print placement | In-venue check at installation, recorded per placement | A QR that fails in dim lighting is a failed menu |
| QR-3 | M | QR survives branding, template and slug change | Proven in launch testing | Scripted test | Confirmed requirement: the printed QR never breaks |
| QR-4 | M | Lab performance on the reference profile (mid-range Android, throttled slow 4G) | LCP ≤ 2.5 s; first-load JS ≤ 120 KB gzip; snapshot ≤ 60 KB gzip for 150 items | Lighthouse CI on every build; budget failure blocks deploy | Enforces the budget before real users see regressions |
| QR-5 | M | Accessibility of the template | 0 serious/critical axe violations; text contrast ≥ 4.5:1; touch targets ≥ 44 px | axe in CI + manual check | Readability on small screens in bright or dim light |
| QR-6 | M | Public menu availability | ≥ 99.5% per month; monitor in place before launch | Synthetic check every 1 min per pilot restaurant | Menu down = restaurant has no menu |
| QR-7 | I | Field time-to-menu in each restaurant (scan → menu readable) on a low-cost Android phone using the venue's real mobile signal | Median ≤ 4 s, worst ≤ 8 s over 5 scans per restaurant | Team performs scans at installation and in week 3; screen-recorded timing | Lab numbers miss basements, crowded networks and in-app browsers |
| QR-8 | I | Menu loads per restaurant per week and share arriving via QR | Report only; no target | CloudFront logs (`/q/*` vs direct) | First evidence that customers actually scan (handover §19) |
| QR-9 | I | Error rate on public endpoints | < 0.5% 5xx responses | CloudFront/ALB logs | Detects problems users do not report |

### 4.6 Menu update and republishing workflow

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| UP-1 | M | Staff can mark an item sold out from a phone | ≥ 4 of 5 observed staff complete in ≤ 30 s without help | Observed task T4 (§7) | Availability is the most frequent real-world update |
| UP-2 | M | Concurrent edits never overwrite silently | Proven in launch testing (owner edits price while team edits content) | Scripted test | Prevents lost or contradictory changes |
| UP-3 | I | Price/availability changes made by restaurant users, not the team | ≥ 70% by week 4 | Audit log `actor_kind` on `item.live_updated` | Tests the core self-service hypothesis; if low, the subscription value is weaker and team cost is higher |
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
| BG-4 | M | Support coverage defined: channel, hours, named on-call person | Documented and communicated to each restaurant at onboarding | Onboarding checklist | Owners must know whom to call when the menu is wrong at dinner time |
| BG-5 | I | S1 response during support hours | Acknowledge ≤ 30 min, mitigate ≤ 4 h | Incident log | Limits the damage of the worst failures |
| BG-6 | I | S2 resolution | ≤ 2 working days | Issue tracker | Keeps restaurants able to operate |
| BG-7 | I | S1 incidents during pilot | 0 target; every one gets a written post-incident review and regression test | Incident log | Learning loop before scaling |
| BG-8 | I | New S3/S4 bugs per week | Trending down from week 2 | Issue tracker | Indicates stabilisation |

**Failure drills required for BG-2**

1. Publication builder fails → previous publication stays live.
2. Database restored from backup to a new instance (point-in-time) → app works against it; isolation tests pass.
3. API origin unavailable → public menu keeps serving the last cached snapshot (requires `stale-if-error` on the snapshot response, a configuration detail of the existing caching design) and shows no raw error page.
4. Worker stopped for 15 min → jobs resume and catch up; propagation alert fires.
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
| Exit review | When every pilot restaurant has been live ≥ 4 weeks (proposal) | Go / fix-first / rethink decision for the remaining features |

**Proposed exit rule:** proceed to the remaining Phase 1 features when (a) every M criterion held throughout the pilot, or each breach was fixed with a regression test and post-incident review, and (b) each of the eight areas has its primary I metric met or a documented cause the founder accepts. The primary I metrics are ON-4, ME-3, RV-3, PB-7, QR-7, UP-3, OP-2 and BG-6.

## 6. Stop rules during the pilot

| Trigger | Action |
|---|---|
| Any cross-tenant exposure or unapproved content public (PB-1, PB-2) | Pause onboarding of new restaurants; take affected menus to last known-good publication; fix + regression test + post-incident review before resuming |
| Wrong prices on a public menu caused by the system | Roll back affected publication; notify owner; root cause before next publish of that restaurant |
| Public menu availability below 99% in any week | Freeze feature work; fix reliability first |
| Propagation p95 above 60 s for 2 consecutive days | Investigate before any further deploys |
| Two or more owners unable to approve without help (RV-2 trend) | Stop adding restaurants; fix the review UX first |

## 7. Observed usability session script

Run with each of the first 5 owners and at least one staff member per restaurant, on **their own phone**, in their language of comfort (the facilitator may translate verbally; the UI stays English in the thin release). Record success (unaided / with hint / failed), time, and comments. No coaching unless the participant is stuck for 60 s.

| Task | Participant | Success measure |
|---|---|---|
| T1 Accept invitation and log in | Owner | Unaided, ≤ 3 min |
| T2 Find an item and change its price | Owner | Unaided, ≤ 1 min; change visible on the public menu |
| T3 Review a prepared batch of ~10 items, approve 8, request a change on 2 with a comment | Owner | Unaided; correct decisions recorded |
| T4 Mark an item sold out, then available again | Staff | Unaided, ≤ 30 s each |
| T5 Preview the public menu and find the QR download | Owner | Unaided, ≤ 2 min |
| T6 Scan the printed QR at a table and find a named dish | Customer stand-in (staff or friend) | Unaided, ≤ 30 s from scan to dish |

Exit interview (5 minutes): ease rating (1–5) for updating prices, reviewing content, and the public menu; "What would stop you using this?"; "What did you ask the Menuly team to do for you?"

## 8. Decisions needed from the founder

1. Confirm or adjust each target, especially ON-3, ON-4, RV-3, UP-3 and OP-2.
2. Confirm the pilot length for the exit review (proposal: every restaurant live ≥ 4 weeks).
3. Confirm the thin-release contents in §1, in particular that photos are excluded from the first pilot.
4. Define support hours and the on-call person (BG-4).
5. Choose the issue tracker and who maintains the team time log.
