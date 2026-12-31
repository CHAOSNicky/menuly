# 08 — Pilot Success Criteria (Thin End-to-End Release)

**Status:** accepted by the founder (D-65), including the targets. Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Scope guard:** This document adds **no product features**. The approval criteria measure the onboarding approval, diet confirmations and changes on request (D-116, D-117, D-143, D-144). Criteria marked **[C]** are new or reworded for phase 2 and accepted by the founder (D-160). Every measurement uses data the thin release already produces (audit log, workflow timestamps, publications, structured logs) or internal operations tooling (scripts, spreadsheets, web-server access logs, an issue tracker).

---

## 1. What the thin pilot release contains (confirmed, D-29 and D-66)

| In the thin release | Later in Phase 1 (after pilot validation) |
|---|---|
| Internal team creates restaurant, invites owner; the Owner or a Manager invites managers and staff | |
| Manual category/item entry and the AI menu reader, for the team and for the restaurant (D-137); price entries (Half/Full etc.), price on request, tax display | |
| **Translations: English and the picked languages of Kannada, Hindi and Tamil, with AI drafts that a person checks; English fallback** (D-53, D-120, D-137, D-18) | |
| Fast updates of price and availability by Owner, Manager and Staff (D-41) | Customer-side analytics beyond QR opens and visits |
| Governed content and branding with one Save that goes live at once, the onboarding approval, and changes by the team on request (D-116, D-143, D-144); dietary and allergen details confirmed by an Owner or Manager (D-117); role switches and the Owner's report of changes (D-115, D-118) | Restaurant analytics dashboard |
| **Photos: restaurant-supplied photos, AI-generated images for items without an original photo (D-99), editing, previews in the dashboards (D-182 to D-184)** | Payment gateway and recurring billing (D-39) |
| **First publication by an Owner's or Manager's Publish or approval**; immutable snapshots; rollback | Templates 3–5, filters by taste tag, other featured sections |
| **Two** public templates with a manual language selector, on `{slug}.menuly.co.in` (D-37); offers section (D-20); search, "Veg only", best sellers and top picks (D-195) | Printable QR poster |
| **Coupons, saved spend and offers on WhatsApp** (D-177 to D-179) | |
| **Table QR codes, table PIN, ordering by phone, order taking by staff, live orders, call waiter, moving and joining tables, short internet drops** (D-121 to D-127, D-146, D-170, D-171, D-175) | Direct connection to delivery apps; Wangoz (D-156, D-157) |
| **Takeaway at the table, at the counter and from home with an advance; packing charge** (D-147 to D-153) | Payment gateway on the restaurant's own account (D-155) |
| **Kitchen screen and printed tickets; bills with UPI button, split, corrections, refunds, discounts, printing at the counter, WhatsApp; cash count; Counter access; delivery app orders by upload** (D-128 to D-134, D-154, D-159, D-172 to D-176) | |
| **Restaurant login by phone; plans with and without ordering** (D-135, D-138) | SMS login codes |
| Permanent QR `menuly.co.in/q/{code}` and PNG/SVG download | |
| Trial: automatic pause at day 30 with a neutral paused page, read-only dashboard, no dashboard access after the 30-day recovery period, 7-day grace for lapsed paid subscriptions; pilot restaurants on the standard trial, pause at day 30 unless subscribed (D-93); payments recorded manually (D-04, D-39) | |
| Everything a person sees in English, Kannada, Hindi and Tamil (D-139) | |

### 1.1 Questions the pilot answers

| Question | How the pilot answers it |
|---|---|
| Do owners value a branded visual menu, and will they pay? | Owner interviews; conversion after the trial |
| Which menu types benefit most? | Per-restaurant scorecards |
| Do customers browse item details? Which languages are used? | Interviews only (D-23) |
| Is one primary image per dish enough? | Owner interviews; support feedback |
| How much team time does onboarding take? | Team time log (ON-4 covers menu entry; photos and translation separately, D-73) |
| How many editing revisions are typical? | Photo version counts |
| Do restaurants keep prices and availability current themselves? | Fast-update events by actor |
| Would restaurants pay for a photography package (next phase, D-182)? | Owner interviews |
| Do diners order by phone, and does it help the staff? | Orders by phone against orders taken by hand; staff and owner interviews |
| Does the Pay with UPI button work on real phones? | The UPI test page, then staff feedback |

## 2. How to read the criteria

- **Must-pass launch criteria (M):** hard gates. Each must be met **before the first pilot restaurant's QR is placed in public**, and must keep holding during the pilot. A breach of an M criterion during the pilot triggers the stop rules in §6.
- **Improvement metrics (I):** measured during the pilot to learn and to decide what to build next. Missing an I target does not stop the pilot; it produces a finding with a cause.
- **Onboarding vs recurring effort:** initial onboarding effort (ON-4, ON-5, and onboarding-phase photo editing time PH-5) is always reported separately from recurring operational effort after go-live (OP-2, OP-3).
- **Small-sample rule:** with 5–10 restaurants (D-29), report per-restaurant values and medians, not percentages with false precision. Use counts like "4 of 5 owners". One outlier restaurant should not drive a decision; investigate it instead.

## 3. Measurement setup (no new product features)

Full event names, fields, sources and retention are specified in [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md).

| Source | Already in design? | Used for |
|---|---|---|
| `audit_logs` (actor, action, target, timestamp) | Yes | onboarding timestamps, who made updates, approval records |
| Workflow state timestamps (revisions, review targets, publications) | Yes | review turnaround, publish latency |
| `publications` table | Yes | version history, correctness checks |
| Structured API/worker logs and job metrics | Yes | job success, errors, latency |
| QR redirect logs (API, authoritative for QR opens) and the Caddy access log (journald on the instance, daily archives in S3 kept 180 days as the D-49 working value, final value after counsel, restricted access; D-95) | Ops config | QR opens (`menuly.co.in/q/*`), menu loads, error rates. The Caddy access log holds no client IP address and no query string; aggregate for counting only |
| Uptime check (scheduled Lambda every 5 min, D-92 item 1, kept by D-95) and propagation probe (`ops.propagation_probe`) | Ops tooling | uptime, propagation probe |
| Reconciliation script (read-only SQL + snapshot comparison) | Ops tooling | version correctness |
| Lighthouse in the browser journeys + manual device test matrix | Ops tooling | performance, accessibility, QR scanning |
| Team time log (shared spreadsheet: person, restaurant, activity, minutes) | Process | operational effort |
| Issue tracker with severity labels (e.g. GitHub Issues) | Process | bugs, failure scenarios |
| Support log (spreadsheet: channel, restaurant, category, time to resolve) | Process | support load |
| Observed usability sessions (script in §7) and short interviews with the Owner or Manager | Process | review/approval and update experience |

Team time log activity categories: `account_setup`, `data_collection`, `data_entry`, `content_writing`, `photo_editing`, `translation`, `review_chasing`, `external_approval_recording`, `publishing`, `qr_print_install`, `support`, `bug_workaround`, `other`. Each entry is also tagged `phase = onboarding` (before first publication) or `phase = recurring` (after), so the two kinds of effort are reported separately.

## 4. Criteria by area

### 4.1 Restaurant onboarding time

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| ON-1 | M | **[C]** Account setup completes end to end (create restaurant, invite owner, owner signs in with a code) without engineer help or direct DB edits | 100% of pilot restaurants | Audit log + team time log `account_setup`; any engineer involvement logged as an issue | Proves the foundation works without hand-holding; any DB edit is an unsupported workflow |
| ON-2 | M | **[C]** Login codes delivered on WhatsApp and by email; team invitation and password-reset emails delivered | 100% delivered within 5 min in launch testing (WhatsApp on Android and iPhone; Gmail, Outlook, one Indian ISP mailbox) | Scripted test before launch; delivery status during the pilot | Nobody can work if the code never arrives |
| ON-3 | I | Elapsed time from `restaurant.created` to first publication | Median ≤ 5 working days; no restaurant > 10 working days | Audit log timestamps | Shows how fast restaurants see value; the 30-day trial starts at first publication (D-05) |
| ON-4 | I | Team active time to first publication | Median ≤ 4 h for a menu of ≤ 60 items; report minutes per item for larger menus | Team time log until first publication. **D-73 (confirmed):** the four-hour target covers menu entry only; photo work (`photo_editing`, reported under PH-5) and translation (`translation`) are excluded and reported separately; total onboarding effort is also reported | Main input for the setup fee and team capacity planning |
| ON-5 | I | Owner active time to first publication | Median ≤ 60 min | Owner self-report at exit interview + observed sessions | High owner effort predicts drop-out during onboarding |
| ON-6 | I | Waiting time attributable to the restaurant (missing info, slow replies) | Recorded for every restaurant; no target | Team notes per blocker with dates | Separates product delays from restaurant delays when reading ON-3 |

### 4.2 Menu creation and data-entry effort

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| ME-1 | M | No lost edits: every save either persists or shows a clear conflict/error | 0 lost edits in launch testing (including session expiry mid-edit, two editors on one item, network drop) | Scripted test cases before launch; issue tracker during pilot | Lost work destroys trust in the dashboard immediately |
| ME-2 | M | Published prices match the restaurant's confirmed price list | 100% of items checked before go-live (second person compares public menu to the source the owner confirmed) | Pre-launch checklist per restaurant, signed off in the time log | A wrong price causes counter disputes; this is the highest customer-visible risk |
| ME-3 | I | **[C]** Team data-entry time per item (name, category, price, short description) | Median ≤ 2 min/item | Team time log `data_entry` ÷ items created | Compares menus drafted by the AI menu reader with menus typed by hand |
| ME-4 | I | **[C]** Items corrected after they were entered or drafted by AI | ≤ 15% of items | Rows corrected in the AI menu reader and items corrected in the onboarding approval, ÷ items | Measures data-collection and AI quality |
| ME-5 | I | Items published with a description | Report per restaurant; no target | Snapshot inspection | Tells us how much content the team must write vs collect, an input to service pricing |
| ME-6 | I | Data-entry friction issues logged by team | Trend down week over week | Issue tracker label `entry-ux` | Cheap usability fixes before scaling the team |

### 4.3 The restaurant's approval and confirmation, and changes on request

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| RV-1 | M | **[C]** All governed content on the public menu has a record of who put it live: an Owner's or Manager's Save, Publish or onboarding approval, or a team change with its proof and a notice to the Owner. Every public dietary or allergen detail has a recorded confirmation by an Owner or Manager | 100%, checked by the reconciliation script before launch and daily during the pilot | Reconciliation script (§3) | The restaurant answers for its menu, and can see what others changed (D-116, D-117, D-143, D-144) |
| RV-2 | M | **[C]** Owners or Managers can edit with one Save and confirm dietary details on their own phone | In ≥ 4 of the first 5 restaurants, the observed task (§7, task T3) is done without help | Observed sessions | If they cannot, the team does all the work |
| RV-3 | I | **[C]** Time from sending the onboarding menu to the Owner's or Manager's approval | Median ≤ 1 working day | Workflow timestamps | The menu cannot open before it |
| RV-4 | I | **[C]** Owner or Manager active time to confirm dietary details of ~30 items | Median ≤ 15 min | Observed sessions + self-report | Long lists lead to confirming without reading |
| RV-5 | I | **[C]** Share of menu changes after onboarding made by the restaurant itself | Report only | Audit log: restaurant users ÷ (restaurant users + team) | Shows whether the editing screens are clear enough |
| RV-8 | I | **[C]** Changes the team makes on request after onboarding, per restaurant and month | Report only | Change requests | Shows how much the restaurant still leaves to the team; the turnaround is UP-6 |
| RV-6 | I | **[C]** Reminders needed per dietary confirmation | Median ≤ 1 | Team time log `review_chasing` entries | Hidden cost of confirmations |
| RV-7 | I | **[C]** Owner or Manager ease rating for editing and confirming | Median ≥ 4 on a 1–5 scale | One question at exit interview | Simple, comparable signal across restaurants |

### 4.4 Publishing reliability and version correctness

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| PB-1 | M | Unapproved, unconfirmed (diet, allergens), hidden, archived or draft content appearing publicly | 0 occurrences: automated tests green before launch; daily reconciliation during pilot | Test suite + reconciliation script | Core trust guarantee |
| PB-2 | M | Cross-tenant exposure (one restaurant's data shown for another host or user) | 0: isolation suite green for 100% of tenant endpoints; host-swap test on public API | Automated tests; manual host-swap test per restaurant at go-live | Severe trust and legal risk |
| PB-3 | M | Current publication matches database state (approved content + live fields) after the debounce window | 0 unexplained mismatches per daily reconciliation run | Reconciliation script compares current snapshot with what the builder would produce now | Detects silent republish failures that tests do not catch |
| PB-4 | M | Failed publication leaves the previous version live | Proven in launch testing (forced builder failure, forced schema-validation failure) | Failure drill | A broken publish must never blank the menu |
| PB-5 | M | Rollback to a previous publication | ≤ 5 min from decision to live, rehearsed before launch | Timed drill, recorded in runbook | Fast recovery from a bad publish |
| PB-6 | M | Change-to-public propagation for price/availability | p95 ≤ 60 s, maximum ≤ 5 min | Synthetic probe: change a price on a test restaurant in production hourly, poll the public endpoint | Stale prices create disputes at the counter |
| PB-7 | I | Publication jobs succeeding on first attempt | ≥ 99% (retries recover the rest; 0 permanently failed) | Job metrics | Early warning of fragile jobs |
| PB-8 | I | Publication history explains every public change | 100% of sampled public changes trace to a public snapshot with trigger, baseline and actor | Weekly sample of 10 changes | Needed to answer "who changed my menu?" support questions |
| PB-9 | M | A fast update never exposes drafts or approved-but-unpublished content | 0 occurrences: automated tests (approve a newer revision, then fast-update a price; public governed fields unchanged) + daily reconciliation | Test suite + reconciliation check `fast_update_matches_baseline` | Confirmed requirement D-63 |
| PB-10 | M | **[C]** Governed content becomes public only by an Owner's or Manager's Save, Publish or approval, or by a team change with its recorded request. Prices, availability and visibility change only by a role that is allowed to, and by the team only with a recorded request; hiding, pausing and an offer that starts or ends need none | Proven in launch testing; daily reconciliation | Test + reconciliation | D-63, D-115, D-116, D-143, D-144 |

### 4.5 QR accessibility and mobile performance

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| QR-1 | M | QR resolves to the correct restaurant across scanners | 100% on the test matrix: ≥ 5 Android phones (including one low-cost model), ≥ 2 iPhones; default camera, Google Lens and at least two UPI-app scanners | Manual test matrix before launch, repeated for each printed format | Customers use whatever scanner they already have; UPI apps are a common scanner in India |
| QR-2 | M | Printed QR readability in the restaurant | 100% scan success at 30–60 cm in the actual seating light, for every print placement | In-venue check at installation, recorded per placement | A QR that fails in dim lighting is a failed menu |
| QR-3 | M | QR survives branding, template and slug change | Proven in launch testing | Scripted test | Confirmed requirement: the printed QR never breaks |
| QR-4 | M | Lab performance on the reference profile (mid-range Android, throttled slow 4G) | LCP ≤ 2.5 s; first-load JS ≤ 120 KB gzip; snapshot ≤ 60 KB gzip for 150 items; **a 300-item test menu also passes with snapshot ≤ 120 KB gzip, total first-load transfer ≤ 360 KB and LCP ≤ 2.5 s (D-65)**; **total first-load transfer ≤ 300 KB for the 150-item menu, first-viewport images ≤ 100 KB (WebP with JPEG fallback, D-30), other images lazy-loaded (D-92)** | Lighthouse in the browser journeys on every pull request; a failed budget fails the run | Enforces the budget before real users see regressions |
| QR-5 | M | Accessibility of the template | 0 serious/critical axe violations; text contrast ≥ 4.5:1; touch targets ≥ 44 px | axe in CI + manual check | Readability on small screens in bright or dim light |
| QR-6 | M | Public menu availability | ≥ 99.5% per month; monitor in place before launch | Uptime check every 5 min covering every pilot restaurant (doc 09 §5.5, D-92; a failed run counts as 5 min unavailable) | Menu down = restaurant has no menu |
| QR-7 | I | Field time-to-menu in each restaurant (scan → menu readable) on a low-cost Android phone using the venue's real mobile signal | Median ≤ 4 s, worst ≤ 8 s over 5 scans per restaurant | Team performs scans at installation and in week 3; screen-recorded timing | Lab numbers miss basements, crowded networks and in-app browsers |
| QR-8 | I | Menu loads per restaurant per week and share arriving via QR | Report only; no target | API QR log and Caddy access log (`/q/*` vs direct) | First evidence that customers actually scan (§1.1) |
| QR-9 | I | Error rate on public endpoints | < 0.5% 5xx responses | Caddy access log (`public_traffic_daily`) | Detects problems users do not report |

**[R]** QR-4's snapshot size is measured on what a diner receives, the menu in English plus one language, not on the stored snapshot, which holds every language.

**[R]** QR-4 is measured by `e2e/journeys/menu-budget.spec.ts`: Lighthouse's phone on simulated slow 4G, through the web server with its compression, on made-up menus of 150 and 300 dishes with pictures in both designs, the median of three runs. Page weight, script, pictures and speed are held to the budgets on the English page; the pictures counted are all that the page loads before anyone scrolls. The pages in Kannada, Hindi and Tamil are measured, and the run does not fail on their page weight: the budget is not met there yet (doc 06 §1, "Left by Public menu and QR").

### 4.6 Menu update and republishing workflow

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| UP-1 | M | Staff can mark an item sold out from a phone | ≥ 4 of 5 observed staff complete in ≤ 30 s without help | Observed task T4 (§7) | Availability is the most frequent real-world update |
| UP-2 | M | Concurrent edits never overwrite silently | Proven in launch testing (owner edits price while team edits content) | Scripted test | Prevents lost or contradictory changes |
| UP-3 | I | Price/availability changes made by restaurant users, not the team | ≥ 70% by week 4 | Audit log `actor_kind` on `item.prices_updated` and `item.availability_updated` | Tests the core self-service hypothesis; if low, the subscription value is weaker and team cost is higher |
| UP-4 | I | Restaurants making at least one self-update per week | ≥ half of pilot restaurants from week 3 | Audit log | Signals ongoing engagement rather than one-time setup |
| UP-5 | I | Reports of an outdated public menu (from owner, staff or customers) | ≤ 1 per restaurant per month | Support log category `menu_outdated` | Direct measure of menu freshness |
| UP-6 | I | Turnaround when the team makes a change on request | Median ≤ 4 working hours | Support log (request time → audit timestamp) | Sets the service level we can promise |

### 4.6a Ordering, kitchen and bills **[C]**

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| OR-1 | M | Orders lost, doubled or shown at the wrong table | 0 in launch testing, internet drops included; 0 known during the pilot | Scripted tests; reconciliation of orders against bills; issue tracker | One lost order costs a restaurant's trust |
| OR-2 | M | An order of a phone without its PIN entered or the main phone's Yes reaches the kitchen, at any restaurant | 0 | Automated test; daily check | Fake orders (D-170, D-171) |
| OR-3 | M | Bills with a wrong total, a wrong tax line, or a repeated number | 0: automated tests with the CA's examples; daily check during the pilot | Test suite + reconciliation | Money and tax documents |
| OR-4 | M | A phone number kept past its time (30 days after the bill or the end of the order, D-132; a joined customer's 12 months after the last visit, D-178), or used for anything it was not given for | 0 | Daily check of the deletion jobs | D-132, D-178 |
| OR-5 | M | Kitchen tickets lost, or a copy not marked as a copy | 0 in launch testing with the chosen printer | Scripted test: paper out, power off, network off | A lost ticket is a lost order |
| OR-6 | I | Time from the diner's send to the kitchen screen | Report only until measured | Order timestamps | Shows whether one server is enough (D-140) |
| OR-7 | I | Orders by phone against orders taken by hand | Report per restaurant | Orders sent by a phone against orders entered by staff | Do diners use it? |
| OR-8 | I | Bills where the UPI button was used, and staff reports of it failing | Report only | Payment method marked by staff; support log | Decides how strongly to offer the button |
| OR-9 | I | Items cancelled, with reasons | Report only | Order lines | Wrong orders or misuse |
| OR-14 | M | Printed bills that differ from the bill on screen, or a second print without "Duplicate" | 0 in launch testing, in both ways of printing | Scripted test with real printers | A second original could be paid or claimed twice (D-159) |
| OR-10 | M | Takeaway orders from home that reached the kitchen before staff accepted them | 0 | Automated tests; daily check | The restaurant would cook without payment (D-149) |
| OR-11 | M | Delivery app sales counted twice, or an order saved twice | 0 | Automated tests; daily check | The day's sales must be right (D-154) |
| OR-12 | I | Refunds due and not marked done after one day | Report per restaurant | Refund list | Customers waiting for their money (D-151) |
| OR-13 | I | Takeaway from home: accepted, rejected, "Payment not found", "Not collected" | Report only | Home orders | Shows whether the advance works |
| OR-15 **[R]** | I | Time from a phone's first order to its PIN entered, and first orders cancelled after 15 minutes | Report only until measured | Phone events (`table_phone.connected` and `table_phone.expired`) and order timestamps | Shows whether the PIN slows the service (D-170) |
| OR-16 **[R]** | I | Undone payments, refunds, discounts and corrected bills, per person | Report per restaurant, in the Owner's report | Audit log | Mistakes or misuse (D-176) |
| OR-17 **[R]** | M | A coupon used twice, or a coupon or offer sent to a number that did not join or has stopped | 0 | Automated tests; daily check | Money and trust (D-177, D-178) |
| OR-18 **[R]** | I | Customers who joined, skipped, stopped; coupons earned and used | Report per restaurant, as numbers only | Joined customers, coupons | Do coupons bring customers back? |

### 4.7 Operational effort from the Menuly team

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| OP-1 | M | Routine operations possible without an engineer or DB access: onboard, edit, publish, roll back, take menu offline, reset a login, remove a staff member, close a stuck table | 100%, each covered by a runbook and rehearsed once | Runbook drills before launch | Engineers must not be the operations team; also limits risky direct DB access |
| OP-2 | I | Ongoing team time per live restaurant after first publication | Median ≤ 1 h per restaurant per week by week 4 | Team time log after go-live | Decides whether the subscription can cover service cost |
| OP-3 | I | Support contacts per restaurant | ≤ 2 per week by week 3, trending down | Support log | Support load scales linearly with restaurants |
| OP-4 | I | Engineer interventions (anything needing code, scripts or DB access) | ≤ 1 per restaurant over the pilot; each produces an issue | Issue tracker label `engineer-intervention` | Each one is a missing admin capability or a bug |
| OP-5 | I | Share of team time by activity category | Report only | Team time log | Shows which step to automate first (extraction, review chasing, data collection) |

### 4.7a Photos (D-65; photos in the pilot, D-66, D-99; none taken by Menuly, D-182)

| ID | Type | Metric | Target | How to measure | Why it matters |
|---|---|---|---|---|---|
| PH-1 | M | Originals and edited masters retained for every published photo | 100%: each published photo version has a valid source asset (original or AI-generated file) and, for an edited original, its edited asset in private storage with matching checksum | Reconciliation check `photo_assets_retained` | Confirmed requirement (D-66) |
| PH-2 | M | Only approved, published photo versions are publicly reachable | 0 public URLs for originals, masters, or unpublished renditions | Test suite + reconciliation `published_images_match_baselines` | Approved-but-unpublished content never public (D-62) |
| PH-3 | M | Image-integrity checklist completed for every published photo | 100% | `photo_versions.integrity_checklist` | Original photos show the actual dish; AI-generated images match the dish description (D-66, D-99) |
| PH-4 | M | Upload validation | Oversize, wrong type, polyglot, decompression-bomb and HEIC test files all handled correctly | Upload test corpus before launch | Security requirement |
| PH-5 | I | Team editing time per photo | Median ≤ 20 min | Time log `photo_editing` ÷ photos edited | Input to photography package pricing |
| PH-6 | I | Revision rounds per approved photo | Median ≤ 1 change request | Photo versions per dish | Shows editing quality and owner expectations |
| PH-7 | I | **[C]** Source received → photo approved or live | Median ≤ 5 working days | Upload and approval times of photo versions | Collecting the photos is likely the longest onboarding step |
| PH-8 | I | Items live with an original photo, an AI-generated image or the placeholder at first publication | Report per restaurant; no target | Baseline contents and `photo_versions.source` | Tells us how many items still lack an original photo (D-52, D-99) |
| PH-9 | I | On-site shoot time per item photographed (next phase, D-182) | Report only | Not measured in this phase | Input to on-site pricing and travel decisions |
| PH-10 | I | Owner rating of photos | Median ≥ 4 on a 1–5 scale | Exit interview | Whether the photos help the restaurant |

### 4.8 Critical bugs, failure scenarios and support

**Severity definitions**

| Severity | Definition | Examples |
|---|---|---|
| S1 — critical | Data exposure, wrong public data at scale, or menu unavailable | Cross-tenant leak, unapproved content public, wrong prices on many items, wrong bills, menu down, data loss |
| S2 — major | Core workflow blocked for a restaurant, no workaround | Cannot log in, cannot publish, cannot mark items sold out, orders do not reach the kitchen, cannot make a bill |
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
2. Database restored from the newest hourly dump into a scratch database (D-27) → app works against it; isolation tests pass; RPO ≤ 1 h and RTO ≤ 4 h measured.
3. API unavailable → Caddy serves the static error page on menu and dashboard hosts, never a raw error (D-85); instance stopped → the uptime alarm fires within 15 min. There is no stale menu or fallback copy during an outage (D-95).
4. Worker stopped for 15 min → jobs resume and catch up; the menu-consistency alert fires (doc 09 §7.2).
5. Bad deploy → rolled back to the previous release within 15 min.
6. Unknown, mistyped or retired slug → neutral page, no data from another restaurant.
7. Revoked or expired session mid-edit → user re-authenticates without losing the unsaved form contents or the error is explicit.
8. Compromised owner account → team can revoke sessions and reset access via admin UI.
9. Internet off at the restaurant for 2 and for 10 minutes during service → orders wait, send or ask as decided, and none is doubled (D-127).
10. Kitchen printer off → staff are warned, and the tickets print after it is back.
11. WhatsApp not available → login by email code works, and the bill stays on screen.
12. Server down during service → the restaurant goes on with the printed menu and by hand; after a restart, the open tables are still there. After a restore from a backup, up to one hour of orders and bills is missing (D-27), staff compare with their paper, and bills start a new series with its own letter, so no number is given twice (D-131).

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
| Two or more Owners or Managers unable to edit or confirm without help (RV-2 trend) | Stop adding restaurants; fix the screens first |
| A wrong bill or a lost order caused by the system (OR-1, OR-3) | Switch ordering off at that restaurant, go on by hand; fix + regression test before switching it on again |

## 7. Observed usability session script

Run with the Owner or a Manager in each of the first 5 restaurants and at least one staff member per restaurant, on **their own phone**, in their language of comfort (dashboards are available in English, Kannada, Hindi and Tamil, D-139; the facilitator may translate verbally for other languages). Record which UI language each participant used. Record success (unaided / with hint / failed), time, and comments. No coaching unless the participant is stuck for 60 s.

| Task | Participant | Success measure |
|---|---|---|
| T1 Accept invitation and log in | Owner or Manager | Unaided, ≤ 3 min |
| T2 Find an item and change its price | Owner or Manager | Unaided, ≤ 1 min; change visible on the public menu |
| T3 Check the dietary and allergen details of ~10 dishes: confirm 8, correct 2 and save | Owner or Manager | Unaided; correct confirmations recorded |
| T4 Mark an item sold out, then available again; change one price | Staff | Unaided, ≤ 30 s each |
| T5 Preview the public menu and find the QR download | Owner or Manager | Unaided, ≤ 2 min |
| T6 Scan the printed QR at a table and find a named dish | Customer stand-in (staff or friend) | Unaided, ≤ 30 s from scan to dish |
| T7 Add a photo to a dish and save | Owner or Manager | Unaided |
| T8 Edit a description and press Save | Owner or Manager | Unaided; the participant understands that the change is live at once |
| T9 Enter the PIN of a waiting phone, add an order by hand, cancel one item with a reason, make the bill and mark it paid | Staff | Unaided |
| T10 Scan a table's QR, order two dishes with a cooking request, show the PIN to the waiter, call the waiter, make the bill | Customer stand-in | Unaided |

Exit interview (5 minutes): ease rating (1–5) for updating prices, editing content, and ordering, and the public menu; "What would stop you using this?"; "What did you ask the Menuly team to do for you?"

**Language usage and dish-detail browsing (D-23):** these pilot research questions are answered **through interviews only** — owner and staff are asked which menu languages customers used or asked about, and whether customers open dish details. No language-preference or dish-view analytics are collected in the first pilot. Answers are recorded per restaurant in the review notes, not as metrics.

## 8. Decisions and prerequisites

The targets, the final review timing (every restaurant live at least 4 weeks), the must-pass and improvement split, photos in the pilot (none taken by Menuly, D-182), support hours and roles, the issue tracker (GitHub Issues) and the time log (Google Sheets, Pilot Operations Owner) are confirmed (D-65, D-66, D-67, D-68, D-69). The four Phase 1 languages are in the pilot (D-53), and the time-log category `translation` reports translation effort separately. Out-of-hours contact is the founder by phone (D-47); ON-4 covers menu entry only, excluding photography and translation (D-73).

No founder decision in this document remains open. The exit rule in §5 is still labelled "proposed" as written in the accepted document; it applies at the exit review and is not a launch gate.
