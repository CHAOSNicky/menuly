# 12 — Implementation Prerequisites, Stage-Specific Decisions and Launch Gates

Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Scope:** the single consolidated list of prerequisites and launch gates. The founder decisions for phase 2 are D-115 to D-180. What is finished and what the founder still has to do: [`STATUS.md`](STATUS.md). Confirming a decision does **not** authorize implementation: every task needs the founder's go-ahead.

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

### 1.2a What phase 2 needs from outside

Dates and progress: [`STATUS.md`](STATUS.md), "Founder still has to do".

| # | What | Needed before |
|---|---|---|
| X1 | Sarvam AI account with credit, and the key in the parameter store; five real printed menus for the test, at least one in Kannada. To check in Sarvam's terms: whether uploaded files are stored or used for training, delivery app files with customer details included (D-25, D-137, D-154) | AI menu reader |
| X2 | WhatsApp business account with Meta: phone number, payment in rupees, business verification, approved message texts in four languages (D-133, D-135), the offer messages included: the earned coupon, an offer or discount, a new dish, an event (D-177, D-179). To confirm with Meta: accepted documents without a registered company, one number for many restaurants, messages about restaurants that serve alcohol, whether giving the number with a clear line and no tick box is enough agreement for offers, how stopping must work, the price of an offer message | Phone login, WhatsApp bills; the points on offers: Coupons and saved spend, WhatsApp offers |
| X3 | The CA's written advice (if it is late, bills are built for trying only and corrected before the first restaurant): the three bill types and their format on screen and printed (80 mm and A4, the words "Duplicate" and "Cancelled"), numbering and the financial year, tax rate, rounding, corrections, numbers after a restore, delivery orders without a GST bill, the tax on the packing charge and on takeaway, how to bill an advance, a kept advance and a refund, how long bills are kept, the tax on a manual discount and on a coupon, refunds of a paid table bill, corrected bills (also after payment and after the month is reported), undoing a payment, rounding off, and whether a customer may make the bill on their phone (D-141, D-172 to D-174, D-177) | Bills and payments; corrections and refunds: Bill corrections and refunds; coupons: Coupons and saved spend; advances: Takeaway from home |
| X4 | Short advice on customers' phone numbers: whether one agreement without a tick box may cover the bill, coupons and offers; the agreement line; stopping and leaving; keeping a joined customer's number and spend for 12 months; customers under 18; the required name and number of takeaway from home; 30 days; backups (D-141, D-178) | Coupons and saved spend; Launch checks |
| X5 | A UPI ID and two or three phones for the UPI test page | Bills and payments; Takeaway from home |
| X6 | One 80 mm printer that supports Server Direct Print (D-128). For bills from the browser: a computer with an 80 mm printer installed, which can be the same printer if the seller confirms it, and any A4 printer (D-159) | Kitchen printing; Printed bills |
| X7 | Screenshots of both menu designs (D-37) | Branding and menu designs |
| X8 | Plans, what each includes, their prices, and the number of offer messages a month of each (D-138, D-179) | Subscription plans; WhatsApp offers |
| X9 | Native speakers for Kannada, Hindi and Tamil (D-139) | Wording fixes |
| X10 | One real report file and one screenshot each from Swiggy, Zomato and Zaaroz, without customer details and never in the repository (D-154) | Delivery orders |

### 1.3 Stage-specific decisions (each blocks only its task)

| # | Decision | Status | Needed before |
|---|---|---|---|
| P2 | Infrastructure (D-95): production only; one EC2 `t4g.small` with Caddy, the API, the worker and PostgreSQL 17; one S3 bucket; SSM Parameter Store; OpenTofu and GitHub OIDC; below ₹4,000/month | Confirmed; V1 passed, V2–V7 not completed | First `tofu apply` (V1); pilot launch (all gates) |
| P6 | Backups (D-27): hourly `pg_dump` to S3 (14 days), daily EBS snapshots (7), RPO ≤ 1 h, RTO ≤ 4 h | Confirmed | Restore drill (Testing and rehearsal) |
| P12 | Error tracking (D-26): the application logs only | Confirmed | Monitoring |
| P3 | Permission model (D-41, D-41a, D-115 to D-117, D-126, D-143, D-144) | Confirmed | Roles and one Save |
| P4 | Platform Owner recovery (D-50): two Platform Owners (the second named by the founder), MFA, offline recovery codes, audited procedure | Confirmed | Login and roles |
| P24 | Restaurant login by phone (D-135, D-136) and four languages everywhere (D-139) | Confirmed | Phone login; Four languages |
| P13 | Slug rules (D-02) | Confirmed | Restaurants and teams |
| P14 | Catalog rules (D-15, D-43, D-44, D-16, D-20) | Confirmed | Menu editing |
| P19 | Report of changes to the Owner (D-118) | Confirmed | Owner report |
| P16 | Templates (D-37: two before the pilot, from the founder's screenshots), placeholder (D-52), previews (D-21, D-184), images (D-30), assignment (D-40) | Confirmed; the screenshots are an input from the founder | Photos, Branding and menu designs |
| P15 | Who puts a menu live (D-116, D-143, D-144); publish scope (D-42); emergency corrections (D-46) | Confirmed | Publishing |
| P17 | Photo rights (D-22, D-182, D-183): photos only from the restaurant or AI images made by the team; how the restaurant confirms them; no payment rule in this phase | Confirmed | Publishing any pilot photo |
| P23 | Trial and subscription (D-04, D-05, D-31, D-39) | Confirmed | Publishing |
| P26 | Pilot terms (D-93): the standard trial, ₹0 for 30 days | Confirmed. The subscription price is ₹1,000 per month with no GST in Phase 1 (D-93), until the plans of D-138 are decided | Pilot launch (Launch checks) |
| P21 | Rendering (D-32), indexing (D-34), footer mark (D-38), main website (D-54) | Confirmed | Public menu and QR |
| P18 | Phase 1 languages (D-53) | Confirmed | — |
| P20 | ON-4 scope (D-73) | Confirmed | First onboarding |
| P22 | Out-of-hours contact (D-47): the founder by phone; alarms to `alerts@menuly.co.in` with high-priority push | Confirmed; tested before launch (G1) | Launch checks |
| P11 | Legal review (D-71) | Deferred until scaling (D-96), except X3 and X4 | Scaling |
| P25 | Legal entity name (D-33) | Deferred until scaling (D-96) | Scaling |

## 2. Launch gates (before the first pilot restaurant's QR is placed in public)

All gates must be signed off by the founder. Improvement metrics are **not** launch gates (D-65).

### G1 — Decisions closed for launch
- [ ] No founder decision is open (register §2.4); the plans and prices the founder decided (D-138) are entered as data.
- [ ] Gates V1–V7 passed with recorded evidence (register §2.1, D-95).
- [ ] 1-year no-upfront EC2 Instance Savings Plan bought for the instance size confirmed by V3 (D-92 item 2, D-95; no RDS reservation); production uptime check live (D-92 item 1).
- [ ] Verifications in register §2.3 recorded (Workspace plan, Caddy certificate issuance and renewal, PostgreSQL packaging, `t4g.small` memory).
- [ ] D-47 (P22): out-of-hours path to the founder by phone tested: a test alarm outside support hours raises an audible high-priority push on the founder's phone (F35b).

### G2 — Legal (deferred until scaling, D-96)

The founder runs the pilot with 5–10 restaurants without legal counsel, without a written photography agreement and without a registered company; the items below are **not** pilot launch gates. They must be done **before Menuly scales beyond the pilot**. The laws (DPDP, CERT-In, FSSAI) apply regardless of size; the pilot keeps the technical controls already designed and publishes Menuly's own plain privacy notice and allergen disclaimer. These items are pilot launch gates:

- [ ] No document or page claims legal compliance.
- [ ] The CA's advice on bills is in hand, and the sample bills of all three types follow it (D-141).
- [ ] The advice on consent and on keeping phone numbers, 30 days and 12 months, is in hand and followed (D-141, D-178).
- [ ] The privacy notice and the allergen note are published in the four languages, and the notice names the phone number and, for takeaway from home, the required name and number, their use and the 30 days, and for customers who join for coupons the saved spend, the offers, how to stop and leave, and the 12 months (D-132, D-139, D-178).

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
- [ ] Restaurant login by phone (D-135, D-136): a code works once, only for its number, and only within the limits; the answer never shows whether a number has an account; the optional PIN is asked at every login; the email code works while WhatsApp is off; an invitation is accepted only from the invited number; no restaurant user can still sign in with a password; the team's help for a user without an email is rehearsed and audited.
- [ ] Until Phone login is released, optional TOTP for restaurant users: an Owner, a Manager and a Staff user can each enrol it and receive recovery codes; once enrolled, that user reaches no restaurant endpoint until the second factor is verified at every login; a recovery code works once; a user who has not enrolled logs in with email and password. Evidence: `TestEnrolledRestaurantUserNeedsCodeAtEveryLogin`, `TestRecoveryCodeWorksOnce` (`services/api/internal/identity`); journey `restaurant-optional-totp`.
- [ ] Session ID rotated at login and at 2FA completion; logout and password/2FA changes revoke sessions. Evidence (`services/api/internal/identity`): `TestLoginSetsRotatedCookie`, `TestVerifyRotatesSession`, `TestRotateRevokesOld`, `TestLogoutRevokes`, `TestPasswordChangeRevokesOtherSessions`, `TestResetRevokesAllSessions`, `TestTOTPResetRevokesSessionsAndForcesEnrolment`.

**Authorization and isolation**
- [ ] Tenant-isolation suite covers 100% of tenant endpoints; permission (capability) suite green, including: Staff can update prices and availability but cannot edit governed content, approve or publish; Manager holds the Owner's capabilities, publishing included, but cannot change the Owner, a role switch or the cancel setting (D-115, D-126); each role switch, on and off, is enforced on the server; before the first publication nothing is public without an Owner's or Manager's Publish or approval (D-116, D-143); after it no team member can save a change without its proof (D-144); no internal user confirms dietary or allergen details in their own name, and a confirmation they record names who, how and when (D-117); Photographer reaches only assigned jobs and cannot change prices, approve or publish; Support can read and update prices and availability (audited, with proof) but cannot approve, publish or edit governed content (D-41a). A diner's phone reaches only the visit it is connected to: not another table, an earlier or later visit, another restaurant or a dashboard endpoint; a phone that is not connected or was removed sends nothing to the kitchen (D-121, D-170, D-171). Staff without Counter access cannot undo a payment, refund, discount, correct a bill or change coupons (D-176). A home order's page opens only with its own key and shows no other order (D-148). Evidence: `TestIsolationSuite`, `TestPermissionSuite`, `TestEveryRouteHasARule` (`services/api/internal/authz`); `TestStaffWriteCapabilities`, `TestPhotographerAndSupportNeverPublishOrApprove`, (`services/api/internal/authz`); Roles and one Save adds the tests of the new rules; `TestManagerCannotChangeOwner`, `TestOtherRestaurantMemberIs404` (`services/api/internal/tenancy`).

**Cookies (shared parent domain `menuly.co.in`)**
- [ ] Session cookies use the `__Host-` prefix, `Secure`, `HttpOnly`, `Path=/`, no `Domain` attribute; separate names for `app.` and `admin.`; no cookie is ever set with `Domain=.menuly.co.in`. Evidence: `TestCookieAttributes`, `TestSessionLimitsFollowD100` (`services/api/internal/identity`); journey `admin-cookie-not-on-app`.
- [ ] `SameSite` set deliberately and documented. Recommendation (not approved): `SameSite=Strict` for the admin session; `SameSite=Lax` for the restaurant session, so Owners and Managers arriving from invitation or review emails are recognised; never `SameSite=None`. Because restaurant subdomains are same-site, `SameSite` is **not** treated as CSRF protection. Evidence: `TestCookieAttributes` (`services/api/internal/identity`).
- [ ] **Duplicate cookie names:** a request carrying more than one cookie with the session cookie name (or any `__Host-menuly_*` name) is treated as unauthenticated and logged; it never picks the "first" or "last" value. Evidence: `TestDuplicateSessionCookieIsUnauthenticated`, `TestOnlyExactHostCookieNameIsRead` (`services/api/internal/identity`), `TestDuplicateCookieIsLogged` (`services/api/internal/authz`); journey `cookie-tossing`.
- [ ] **Cookie shadowing / tossing tests** (automated browser tests in Chromium, WebKit and Firefox): a page on a test restaurant subdomain tries to set (a) a cookie with the same base name and `Domain=.menuly.co.in`, (b) the same name with a narrower `Path=/api`, (c) a `__Host-`-prefixed cookie with a `Domain` attribute. Expected: (c) is rejected by the browser; (a) and (b) are ignored by the server, which reads only the exact `__Host-` names; no session fixation or logout-forcing is possible. Evidence: journey `cookie-tossing`.

**CSRF, CORS, Host and Origin validation**
- [ ] CSRF protection on every state-changing request: per-session CSRF token (synchronizer or signed double-submit) **plus** exact `Origin` match **plus** the custom request header. Requests with a missing or unexpected `Origin` on unsafe methods are rejected. Evidence: `TestUnsafeMethodNeedsOriginHeaderAndToken` (`services/api/internal/authz`), `TestCSRFTokenBoundToSession` (`services/api/internal/identity`).
- [ ] Strict CORS allowlist: the dashboards call the API same-origin through Caddy, so the API sends **no** `Access-Control-Allow-*` headers by default. Any cross-origin need is an explicit allowlist entry (exact scheme + host), never a wildcard, never a reflected `Origin`, and never `Access-Control-Allow-Credentials` for public endpoints. Tests: preflight and simple requests from a restaurant subdomain, `menuly.co.in`, `null` and an external origin are refused. Evidence: `TestNoCORSHeaders` (`services/api/internal/httpserver`).
- [ ] Host validation: each API route group accepts only its expected hosts (`admin.menuly.co.in` for `/api/admin/*`; `app.menuly.co.in` for restaurant APIs; `{slug}.menuly.co.in` for `/api/public/*`; `menuly.co.in` for `/q/*`). Requests with other or missing hosts are rejected. The check uses the `Host` header that Caddy forwards (D-95: no CDN); Caddy routes only the configured hosts, the API listens only on `127.0.0.1`, so no request reaches the API without passing Caddy; a test sends requests with an unexpected `Host` and a forged `X-Forwarded-Host` and confirms both are rejected or ignored. Evidence: `TestGroupOf`, `TestForwardedHostNeverChangesGroup` (`services/api/internal/httpx`), `TestRouteOutsideGroupIs404` (`services/api/internal/httpserver`).
- [ ] Tests: admin API called from `app.` host and from a restaurant subdomain is rejected; restaurant API from `admin.` is rejected; public API never returns a different restaurant for a forged `Host` (PB-2). Evidence: `TestAdminAPIFromRestaurantHostOrApexIs404`, `TestRouteOutsideGroupIs404` (`services/api/internal/httpserver`), `TestPublicMenuOfItsOwnHostOnly`, `TestPageOfItsOwnHostOnly` (`services/api/internal/publicmenu`).

**Ordering, bills and outside services**
- [ ] Prices and totals are computed on the server; a changed request from the phone cannot change a price.
- [ ] Floods of orders, waiter calls and login codes from one phone or address are limited, and so are wrong table PINs, wrong coupon codes and phones waiting at one table. A PIN is never in a log, an event or on a staff screen.
- [ ] A bill's link cannot be guessed, shows only that bill, and is not indexed.
- [ ] A printer's key fetches only that printer's tickets and bills, and can be withdrawn.
- [ ] Messages arriving from Meta are accepted only with a valid signature; the WhatsApp and AI keys are only in the parameter store.
- [ ] A menu file with instructions written in it does not change what the AI menu reader does.
- [ ] Phone numbers appear in no log, event or export (D-132).
- [ ] The UPI test page is gone.

**Other**
- [ ] Upload test corpus passes (oversize, wrong type, polyglot, decompression bomb, HEIC).
- [ ] CSP and security headers verified on all hosts; HSTS on.
- [ ] AWS root MFA, least-privilege roles, CloudTrail on, with `GetObject` data events only on the `logs/` prefix (D-89); application secrets only in SSM Parameter Store (D-95); TLS keys only on the instance, readable only by the Caddy user, never in GitHub, state or S3 (D-87, D-95); instance reachable only on ports 80 and 443 and through Session Manager.
- [ ] Dependency scan clean of known critical issues.

### G4 — Product correctness (must-pass criteria, doc 08)
- [ ] All accepted M criteria in doc 08 met: PB-1…PB-6, QR-1…QR-6, UP-1, UP-2, ME-1, ME-2, ON-1, ON-2, RV-1, RV-2, OP-1, BG-1…BG-4.
- [ ] M criteria PB-9, PB-10 (fast updates isolated; nothing public without a chosen publish) and PH-1…PH-4 (photo retention, release only at publish, integrity checklist, upload validation) met (launch criteria, D-65).
- [ ] Price entries, "price on request" and tax display render correctly; the restaurant's one QR never orders for a table, and offers takeaway only where it is on (D-148); an amount of ₹0 is rejected; with 2–6 entries every entry is labelled (D-43).
- [ ] Offers (D-20): original and offer price shown; an offer outside its validity window is not shown; an offer goes live by the same rules as the rest of the menu.
- [ ] Dietary class and attributes: they, and allergen details, appear only after an Owner's or Manager's confirmation, and show as "not provided" without it (D-117); FSSAI allergen list in use (D-16).
- [ ] Trial and subscription (D-04): back-dated test restaurants show the automatic pause at day 30 with a read-only dashboard during the 30-day recovery period; after the recovery period ends, restaurant users have no dashboard access (sessions revoked, login shows the paused notice) until a Menuly Admin reactivates the restaurant, which restores access; and the 7-day paid-lapse grace followed by the pause. At a restaurant that takes orders the pause comes at 5 in the morning, and an open bill can still be finished.
- [ ] Every place listed in D-139 is complete in English, Kannada, Hindi and Tamil; the language switch works per user.
- [ ] A native speaker of each language has checked the Kannada, Hindi and Tamil text, and the corrections are in (D-139). The speakers get one file with every screen, email and error page text side by side: `make texts-list` writes `texts-for-review.csv`, which opens in a spreadsheet and is made again from the code whenever it is needed.
- [ ] Two templates render all four scripts with their paired fonts (D-37); items without a photo show the neutral placeholder (D-52); AI-generated images show no label on the public menu (D-99).
- [ ] Indexing: per-restaurant setting honoured; paused and unpublished menus send `noindex` (D-34).
- [ ] Allergen states render correctly; `not_provided` never shown as "none".
- [ ] Trial start recorded at first successful publication (30 days) and never reset by later publications (test).
- [ ] Paused restaurant: the same QR shows the neutral paused page, the dashboard is read-only, data and photos are intact, reactivation restores the menu without rebuilding (D-04).
- [ ] Price entries: at most six; standard and custom labels shown as entered (D-43).
- [ ] Slug change: old host redirects permanently; a retired slug cannot be assigned again (D-02).
- [ ] Languages: only approved translations are published; an English change marks translations outdated; unapproved or outdated translations fall back to English; no automatic transliteration; only the languages the restaurant picked are shown (D-17, D-18, D-120).
- [ ] Photos: a photo without its confirmation is never published (D-183); an AI-generated image is published only with its AI integrity checklist (D-99), and every photo goes live by the menu rules (D-116, D-143, D-144).
- [ ] Emergency correction: a wrong price fixed by fast update reaches the public menu within 60 s, with no CDN purge (D-46).

- [ ] Menu rules: an Owner's Save is live at once; a menu the team prepared is not public before the approval; a team change after onboarding is refused without proof, and the Owner is told after it; hiding and pausing work without a request (D-116, D-143, D-144).
- [ ] AI menu reader: five real menus read, at least one in Kannada, and the mistakes accepted by the founder (accepted on 2026-12-24; two photos of paper menus, one in Kannada, are still to be tried after the deploy); low-confidence fields highlighted; only the ticked languages are translated, and never text the paper already has; the limit of 30 pages a day stops an upload before a page is sent; no diet or allergen detail is confirmed by AI; the restaurant's own upload goes from photo to live menu without the team (D-25, D-137, D-145).
- [ ] Restaurant's own menu upload: an Owner uploads a menu photographed with a phone (on a real iPhone once from the camera and once from the library), corrects it, publishes it and opens the public menu; on a live menu nothing changes before Publish; Staff are refused (D-116, D-202).
- [ ] Owner's report: daily, weekly, and nothing on a period without changes (D-118).
- [ ] Ordering (doc 08 OR-1, OR-2): both routes, waiter call, cooking requests, orders by hand, cancelling under each of the three settings, and internet off for 2 and 10 minutes, on Android and iPhone (D-121 to D-127). The table PIN: the first phone, a second phone with Yes, No and no answer for 30 seconds, a phone already waiting, 5 and 15 minutes, both routes, an order by hand first, handing over and removing the main phone, removing all phones, moving and joining tables, the next customers after payment, and four waiting phones with a fifth turned away and then cleared (D-170, D-171, D-175, D-187). Ordering cannot be switched on while the menu does not say whether prices include tax (D-131); a dish with price on request is added only by staff, and a price stays as it was when the order was sent (D-121).
- [ ] Kitchen: screen and tickets in each of the four languages with the chosen printer (doc 08 OR-5, D-128).
- [ ] Bills (doc 08 OR-3, OR-4): three bill types, numbering, a cancelled wrong bill, the new series after a restore, split, UPI button on the tested phones, WhatsApp bill, the phone number deleted after 30 days on a back-dated bill (D-129 to D-133). Also: the bill made on the main phone and per part, both steps of Mark as paid, undo paid while the next customers sit at the table, a corrected bill, a refund, a discount, cash and UPI on one bill, rounding off and the cash count (D-172 to D-175). Undo paid, a corrected or cancelled bill, a refund and a discount are refused to Staff without Counter access (D-176).
- [ ] Coupons and offers (doc 08 OR-17): Skip; the target reached and the code received; a changed number before the bill; the split; undo paid with an unused and a used coupon; the minimum bill, end date and number of coupons; stop and leave; the monthly limit; a number deleted after 12 months on a back-dated visit; nothing sent to takeaway numbers (D-177 to D-179).
- [ ] Printed bills (doc 08 OR-14): a table, split, counter and home bill printed from the browser on 80 mm and A4 and on the counter printer; the same details as on screen; "Duplicate" on the second print with the same bill number; "Cancelled" on a cancelled bill; each of the four languages readable (D-159).
- [ ] Live orders: every kind of order appears on the dashboard with a sound, also after a lost connection (D-146).
- [ ] Takeaway at the table and at the counter (the counter bill on paper, and on WhatsApp with a number, D-178): a split quantity, the pack mark on screen and ticket, one table bill, the packing charge in the cart (automatic setting) and on the bill, added or removed by staff (D-147, D-152, D-153, D-189).
- [ ] Takeaway from home (doc 08 OR-10), with small real payments: nothing in the kitchen before staff accept; repeated reference number; "Payment not found"; changed time agreed, refused and unanswered; a later pickup; cancel before and after cooking starts, on screen and with printed tickets only; closing time; "Not collected"; refund marked done; pause and off; name and number deleted after 30 days on back-dated orders (D-148 to D-151).
- [ ] Delivery orders (doc 08 OR-11): a real report of each app and screenshots read; the limit of 20 pages a day stops an upload before a page is sent; the same file twice changes nothing; a typed total replaced by an upload; cancelled orders no sale; no customer detail saved; the file and its older versions gone; no bill number, no alert, nothing in the kitchen (D-134, D-154).
- [ ] Plans: a feature that is off is refused by the server; switching ordering off keeps open bills (D-138).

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
- [ ] All failure drills complete (doc 08 §4.8), including the API-down and instance-down drill.
- [ ] **Static error pages (D-85, served by Caddy):** with the API stopped, dashboards and public menus show the static page within about 6 s, with no hang; the page loads no external resource (CSP checked). There is no public-menu fallback during an outage (D-95).
- [ ] **Instance recovery (D-95, V4):** a reboot and a forced instance-status alarm bring the service back by themselves; a full rebuild with OpenTofu and restore from S3 completes within the 4 h RTO.
- [ ] **Deploy (D-95, V6):** a deploy, a rollback to the previous release and a deliberately failing release that switches back by itself; deploy downtime recorded (no pass limit).
- [ ] A full restaurant ordering at once on the one server, while a photo batch runs: no lost order, and the result accepted by the founder (D-140).
- [ ] Deploys run outside meal times: the hours are written in the runbook (D-140).
- [ ] Rollback to a previous publication ≤ 5 min (rehearsed).
- [ ] Runbooks: server or internet down during service, printer stopped, WhatsApp stopped, restore, deploy rollback, publication rollback, pause menu, secret rotation, compromised account, instance rebuild (`infra/README.md`), Platform Owner recovery (D-50).

### G7 — Operations
- [ ] Support hours (Mon–Sat, 9 AM–9 PM IST), primary support contact and escalation path documented and rehearsed (D-67); the first restaurant knows that outside them it calls the founder and works by hand until the problem is fixed; out-of-hours contact is the founder by phone (D-47).
- [ ] Trial terms communicated to each pilot restaurant at onboarding: the menu pauses automatically at day 30 unless a subscription is recorded; no extensions (D-04).
- [ ] Pilot Operations Owner onboarded: workbook, weekly routine, completeness checks, summary template (D-69).
- [ ] GitHub labels/templates in place; restaurant codes (R01…) assigned in the restricted roster.
- [ ] Usability session script (T1–T10) and consent form ready.

### G8 — Per-restaurant go-live (for each restaurant)
- [ ] `kind = pilot`; owner account active; managers and staff invited as needed; the menu languages picked (D-120); the role switches (D-115), the cancel setting (D-126) and Counter access (D-176) set; coupons and offers on or off as the restaurant wants (D-179); internal assignee set (D-40).
- [ ] Menu entered; prices double-checked against the owner-confirmed list (ME-2).
- [ ] The Owner's or a Manager's approval of the whole menu recorded (D-143), or the menu published by them (D-116); dietary and allergen details confirmed by the Owner or a Manager (D-117); photos with the integrity checklist.
- [ ] For a restaurant with ordering: tables created, each table's QR printed and scanned at its table; where orders go, kitchen screen or printer and kitchen language set and tried; if the restaurant prints bills, one printed at the counter; GST number, FSSAI number, tax type, tax rate and UPI ID checked against the restaurant's papers; one full test order from scan and PIN to paid bill; staff trained, the PIN and the two steps of Mark as paid included; the printed menu in the house (D-121 to D-131). Where used: opening hours, advance percentage, minutes before pickup and packing charge set, and one order from home tried (D-148 to D-153).
- [ ] The trial terms (D-93: ₹0 for 30 days from the first publication, then an automatic pause unless subscribed) communicated to the owner before the first publication.
- [ ] The menu is live; host-swap test passed (PB-2); QR printed, placed and scan-tested in venue lighting (QR-2).
- [ ] Support contacts and hours communicated (BG-4).
- [ ] First publication timestamp and trial end date shown to the owner.
