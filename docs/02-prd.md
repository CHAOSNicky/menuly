# 02 — Product Requirements Document

**Product:** Menuly (domain `menuly.co.in`; customer-facing brand Menuly; no registered company for now, D-33)
**Phases:** 1 (the menu) and 2 (roles and one Save, ordering, bills, phone login, AI menu reader, plans; D-115 to D-142). Phase 2 is built before the first restaurant. The finished tasks follow the phase 1 approval flow until Roles and one Save is built ([`STATUS.md`](STATUS.md))
Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Legend:** **[C]** confirmed · **[R]** technical recommendation (implementation detail, not a founder decision). Legal work is deferred until scaling, except the advice of D-141 (D-96); gates are in doc 07 §2. "Open question" means the list in [`STATUS.md`](STATUS.md).
**Build marker:** each epic shows **Thin release: Yes / Partial / Later**, or **Phase 2** with the task that builds it. "Later" means still in Phase 1, built after the pilot validates the core workflow. Nothing is removed from Phase 1 (D-29).

Requirements are numbered `FR-<epic>.<n>`. Acceptance criteria (AC) are written so they can become automated tests.

---

## 1. Problem, goals and non-goals

### 1.1 Problem
Restaurant customers in Bengaluru often cannot tell what a dish looks like or contains, menus are frequently printed in one language, and printed menus go stale when prices or availability change. Owners lack the time and skills to produce good photographs, accurate descriptions and translations.

### 1.2 Goals
1. Give each pilot restaurant a branded, mobile-friendly, four-language digital menu reachable via one permanent QR. **[C]**
2. Make menu content trustworthy: real or faithful photos, content reviewed by Menuly, dietary and allergen information confirmed by an Owner or Manager, nothing unreviewed or unpublished shown publicly. **[C]**
3. Let authorized restaurant users maintain prices and availability themselves without waiting for the team. **[C]**
4. Give the internal team an operational system for onboarding, photography, content preparation, approvals and publishing. **[C]**
5. Measure the pilot accurately (docs 08 and 09). **[C]**
6. Let diners order from their table, the kitchen see the order, and staff bill the table, also when the internet drops for a short time. **[C]** D-121 to D-134

### 1.3 Non-goals
**[C]** no automatic AI image enhancement, no automatic background replacement, no in-app AI image generation (images made with an outside tool are allowed under D-99), no customization builder with priced extras (a cooking request is free of charge, D-125), no multi-branch management, no ordering from outside the restaurant, no payment handled by Menuly (the UPI button opens the diner's own app, D-130), no service charge (D-131), no automatic import of delivery orders, no POS integration, no native customer app, no loyalty/CRM, no marketing automation, no AR/3D, no voice/chat assistant, no complex enterprise analytics.

### 1.4 Later candidates (not commitments)
In-app AI image generation from the dish details; AI image enhancement with human approval; background replacement within integrity rules; multi-branch accounts; customization options; custom domains; SMS login codes (after DLT registration); automatic import of delivery orders; the AI menu reader for Owners; advanced analytics; AI menu assistant; more templates and branding controls; more content-operations automation; a CDN, a managed database or staging if the pilot needs them (doc 10 §8).

## 2. Pilot success metrics
Accepted pilot criteria, targets and review rules are in [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md) **[C]** (D-65). Measurement is specified in [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md).

## 3. Personas

| Persona | Description | Primary needs |
|---|---|---|
| **Platform Owner (super admin)** | Founder; technical escalation owner | Full control, visibility into all restaurants and operations |
| **Internal team member** | Onboarding, content, photography, support, publishing | Clear work queues, fast editing tools, approval and publish tracking |
| **Pilot Operations Owner** | Founder's nominee; runs weekly reporting | Reliable weekly CSVs, scorecards, completeness checks |
| **Restaurant owner** | Owns one outlet; often mobile-only, busy, may have no email | Quick updates with one Save, a report of what others changed, correct bills |
| **Restaurant manager** | Holds the same access as the owner | Everything the owner does, except changing the Owner and the role switches |
| **Restaurant staff** | Delegated users | Mark items sold out, update prices, take and confirm orders, answer waiter calls, make bills |
| **Kitchen** | Uses a screen, printed tickets or both; signs in with a Staff account | See each order at once, in the kitchen's language |
| **Photographer / Support (internal)** | Narrow internal roles (D-41a) | Assigned photography jobs; restaurant-requested price and availability updates |
| **Diner (customer)** | No account, on a phone, possibly weak signal | Fast load, clear photos, dietary clarity, own language, easy ordering, a clear bill |

## 4. Content governance model (cross-cutting)

### 4.1 Three classes of data

| Class | Fields | Who changes | Goes public | Status |
|---|---|---|---|---|
| **Fast-update fields** | Price entries (incl. "price on request"), availability | Owner, Manager and Staff (D-41); internal team (Menuly Admin, Support) on their behalf | Immediately through the fast-update workflow, applied only to items already in the published baseline (target ≤ 60 s) | **[C]** D-44, D-63 |
| **Governed content** | Item name, description, ingredients, dietary/allergen information, portion information, photographs, translations, branding (logo, cover, colours, font, template) | Owner, Manager or the team | Only after Menuly's review and an internal publish. Dietary and allergen details also need an Owner's or Manager's confirmation | **[C]** D-116, D-117, D-120 |
| **Other fields** | See §4.2 | — | — | **[C]** D-44 |

### 4.2 Classification of the remaining fields **[C]** D-44

D-44 (field ownership) is confirmed: the platform defines the fields and validation; restaurant users edit content within their permissions; publishing status, reviews, translations and audit metadata are Menuly-managed. "Governed" means Menuly's review (D-116). The classification below was confirmed by the founder on 2026-12-10. Offer prices (D-20) are governed content.

| Field | Class | Reason |
|---|---|---|
| Unavailable display mode (hide vs show as unavailable) | Fast update | Part of availability behaviour; never reveals unpublished content |
| Visibility (hide/show an item or a category) | Fast update for items and categories already in the published baseline (D-106) | Hiding only removes content; showing only reveals already-published content |
| Tax display (inclusive / exclusive / not specified) | Fast update | Affects how prices read; changes rarely |
| Category names, category order, item order, moving items between categories | Basic: no review, goes public at the next internal publish | Structural; low risk |
| Featured sections and their items | Basic | Presentation choice |
| Contact details, address, social links | Basic | Factual business info the owner controls |
| Restaurant description | Governed | It is a description; treated like item descriptions |
| Offers (offer price, validity dates; D-20) | Governed | Changes what the customer is told they pay; needs Menuly's review |
| Creating a new item or category | Basic structure; a new item becomes public only at a full publish once its governed content is accepted | Prevents half-prepared items going live |

### 4.3 Review rules **[C]** D-116, D-117, D-120
- An Owner or Manager edits and presses one **Save**. The change goes to Menuly's review. Prices, availability and the other fast-update fields in the same save go live at once (D-63).
- Menuly accepts the change, or sends it back with a comment. The restaurant sees the comment in the dashboard.
- What the Menuly team enters, translations included, needs only Menuly's review. Who may review their own entry is open question 3.
- **Dietary and allergen details** are the exception: an Owner or Manager confirms them, whoever entered them. An Owner or Manager who edits them confirms with the same Save **[R]**. Unconfirmed values are never public; the last confirmed value stays, or "not provided" is shown **[R]**.
- Each review records the reviewer, the time and the exact version (revision ID and content hash); each confirmation records the same. History is kept.
- Translations: the restaurant picks the languages its menu shows; Menuly approves every translation. English is canonical; a change of the English text marks its translations outdated until they are approved again (D-17, D-111).

### 4.4 Publishing rules **[C]**
- Only a Platform Owner or Menuly Admin puts content live. Whether accepting also publishes is open question 2; until it is answered, accepting alone changes nothing on the public menu.
- A publication includes all currently approved content together and excludes content waiting for Menuly's review; changes are reviewed before publishing; the live menu stays unchanged until the new publication succeeds (D-42).
- Every publication creates an immutable, versioned snapshot; the public menu reads only the latest one; earlier snapshots are retained for rollback (D-62).
- Drafts and approved-but-unpublished content never appear publicly, including through the fast-update workflow (D-62, D-63).

## 5. Functional requirements by epic

### E1 — Identity and access — Thin release: **Yes**

- FR-1.1 The Menuly team signs in with email and password; restaurant users sign in by phone (E19). Until Phone login is built, restaurant users sign in with email and password. **[C]** D-135. Argon2id hashing. **[R]**
- FR-1.2 Server-side sessions; session token in `__Host-` prefixed, `Secure`, `HttpOnly`, host-only cookies. Separate cookies and session scopes for `app.menuly.co.in` and `admin.menuly.co.in`; no cookie is ever scoped to `.menuly.co.in`. **[C]** D-01
- FR-1.3 Password reset by emailed single-use link (60 min expiry), for the Menuly team, and for restaurant users until Phone login. **[C]** D-100, D-135
- FR-1.4 Invitation flow: internal team invites owner; the Owner or a Manager invites Managers and Staff; single-use link (7-day expiry, **[C]** D-100). The Menuly team is invited by email; restaurant users by phone number (FR-19.5). **[C]** D-06, D-136
- FR-1.5 Login throttling per account and per IP (limits **[C]** D-100); generic error messages. **[C]**
- FR-1.6 Authorization by permission capabilities. Roles are fixed permission sets stored as data; code checks capabilities only. **[C]** D-07, D-41, D-41a, D-115. **Owner and Manager:** every restaurant permission; a Manager cannot change the Owner (ownership changes only by a Menuly Admin or a Platform Owner, with evidence, D-101) or the role switches. **Staff:** availability and prices, taking orders and the counter work, as the switches allow; no governed content. **Platform Owner:** everything, including the role switches. **Menuly Admin:** restaurant setup, review, publishing, member management, every fast update, pause and reactivation. **Photographer:** assigned photography jobs and uploads only. **Support:** read all restaurants, update prices and availability on request.
- FR-1.13 **Role switches:** about eight on/off switches per restaurant for what each role may do, changed only by the Owner and the Platform Owner, effective at once, checked on the server and audited. **[C]** D-115. The list is open question 1.
- FR-1.7 All internal users can access all restaurants; the backend supports restricting internal users to assigned restaurants later without code changes to endpoints. **[C]** D-08
- FR-1.8 Mandatory TOTP 2FA for all internal users at every login; 10 single-use recovery codes (shown once, stored hashed); recovery by Platform Owner after identity verification, with session revocation and audit. **[C]** D-09. At least two Platform Owners with MFA; offline emergency recovery codes; audited administrative recovery procedure; super-admin credentials never shared. **[C]** D-50
- FR-1.9 Every protected action authorized server-side. **[C]**
- FR-1.10 Google login and public self-registration are out of the thin release. **[C]**
- FR-1.11 Everything a person sees exists in English, Kannada, Hindi and Tamil; each dashboard user chooses the UI language. Claude writes the text, and a native speaker checks it before launch. **[C]** D-139
- FR-1.12 A restaurant user can add a second step: a 6-digit PIN with Phone login (FR-19.3). Until then the optional authenticator app (TOTP) stays available. **[C]** D-135

**AC**
- A user without access to restaurant X receives 404 for any `/api/restaurants/X/...` endpoint.
- A Staff user cannot invoke a capability their role lacks, even via direct API calls.
- An internal user without enrolled TOTP cannot reach any admin endpoint except enrollment.
- A restaurant user with a second step (PIN or enrolled TOTP) cannot reach any restaurant endpoint until the second factor is verified in that session.
- A restaurant user of a restaurant whose recovery period has ended, or that is churned, cannot start or keep a dashboard session (D-04, D-31).
- An `admin.menuly.co.in` session cookie is never sent to `app.menuly.co.in` or to any restaurant subdomain.

### E2 — Restaurant accounts and onboarding — Thin release: **Yes**

- FR-2.1 Internal team creates a restaurant (name, slug, contact, `kind`) and invites the owner. **[C]** D-06
- FR-2.2 Slug **[C]** D-02: created and changed only by Menuly Admin; lowercase letters, digits and hyphens; unique; checked against the reserved list; a changed slug permanently redirects the old URL to the new one; old slugs are never reused, even after closure; 3–40 characters, no leading, trailing or consecutive hyphens.
- FR-2.3 Restaurant `kind`: `pilot`, `test`, `demo`, `internal`; only `pilot` counts in pilot metrics. **[C]** D-70
- FR-2.4 Restaurant status: `onboarding`, `active`, `paused`, `churned`. A paused restaurant's QR shows a neutral paused page and its dashboard is read-only; data and photos are kept. After the 30-day recovery period, restaurant users have no dashboard access until a Menuly Admin reactivates the restaurant. **[C]** D-04.
- FR-2.5 One outlet per account. **[C]**
- FR-2.7 Onboarding also sets: where orders go (D-122), kitchen screen or tickets and the kitchen's language (D-128), whether a split is offered (D-129), GST number, FSSAI number and tax type (D-131), the UPI ID (D-130), the menu languages (D-120) and the role switches (D-115). **[C]**
- FR-2.6 Onboarding checklist UI: **Later** (onboarding milestones are tracked from events and the roster sheet in the pilot, doc 09).

**AC**
- Reserved or duplicate slug fails with a field-level error.
- A restaurant without a successful publication shows the neutral "menu not found" page.

### E3 — Profile, branding and templates — Thin release: **Partial** (two templates)

- FR-3.1 Branding (logo, cover, colours, font from a catalog, template) is **governed**: changes go public after Menuly's review and an internal publish. **[C]** D-116
- FR-3.2 Profile fields: restaurant description and display name are governed (Menuly's review, D-116); contacts, address and social links go public at the next internal publish without review. **[C]** D-44
- FR-3.3 Templates: 3–5 in Phase 1, designs supplied by the founder's team; **two** built before the pilot (thin release), the rest after. **[C]** D-37. Each template is code with a validated configuration schema.
- FR-3.4 Colour safety: contrast computed; text colour adjusted or combination rejected below WCAG 2.1 AA. **[R]**
- FR-3.5 Each template's Latin font is paired with tested Kannada, Devanagari and Tamil fonts **[C]** D-37; both thin-release templates support all four scripts (D-53).
- FR-3.6 Logo/cover uploads: JPEG, PNG, WebP, HEIC; no SVG. **[R]**
- FR-3.7 Branding or template changes never change the QR. **[C]**

### E4 — Menu management — Thin release: **Yes**

- FR-4.1 One menu per restaurant; categories cover sections such as breakfast or beverages. **[C]** D-15
- FR-4.2 Category CRUD with sort order and visibility.
- FR-4.3 Item fields: name (required), category (required), price entries (required unless "price on request"), description, ingredients, dietary classification, allergen state, portion information, primary photo, availability, display status. **[C]** Language variants (Kannada, Hindi, Tamil) per E8, in the thin release (D-53).
- FR-4.4 **Price entries** **[C]** D-14, D-43: each item has 1–6 entries, each with a label and an amount in paise, or `price_on_request`. Labels come from the standard list (Half, Full, Regular, Large, Plate, Single, Double) or are restaurant-defined free text, and are shown as chosen. Every entry needs a valid price: an amount above ₹0. A single entry may be unlabelled (a plain price); with 2–6 entries every entry has a label. A diner picks one entry when ordering from a table (D-121); on the plain menu entries are display-only. An amount is at most ₹10,00,000 (a typing guard), and a custom label cannot repeat another label on the same item, standard or custom.
- FR-4.5 Restaurant tax display setting: `inclusive`, `exclusive`, `not_specified`, shown as a note on the public menu. **[C]** D-14
- FR-4.6 Dietary classification: veg, non-veg or egg, shown with shape + colour + text. "Jain-friendly" and "Vegan" are extra attributes set only when an Owner or Manager confirms them. **[C]** D-16, D-117
- FR-4.7 Allergens from a centrally maintained, reviewed list — the FSSAI labelling groups: cereals containing gluten, crustaceans, milk, eggs, fish, peanuts, tree nuts, soybeans, sulphites (≥ 10 mg/kg); counsel's check of the list against current regulations is deferred until Menuly scales beyond the pilot (D-96) — with three states **[C]** D-16:
  - `contains` — one or more tracked allergens selected;
  - `none_confirmed` — restaurant explicitly confirms none of the tracked allergens;
  - `not_provided` — information not provided or not confirmed (the default).
  `not_provided` is shown as "Allergen information not provided — please ask staff" and is never shown as "no allergens".
- FR-4.8 Each governed field records provenance (`team_entered`, `restaurant_provided`, `ai_extracted`) and its review. **[C]**
- FR-4.9 Availability `available` / `unavailable`; unavailable display rule `hide` / `show_as_unavailable` with restaurant default. **[C]** The display rule is a fast-update field (D-44).
- FR-4.10 Visibility `visible` / `hidden`. **[C]**
- FR-4.11 Mobile-first quick availability screen. **[R]**
- FR-4.12 Optimistic concurrency: stale saves return a conflict, never overwrite silently. **[R]**
- FR-4.13 Archive (soft delete); archived items are never published. Archiving removes the item from Menuly's review queue **[R]**.
- FR-4.14 Taste tags for filters from a platform-maintained vocabulary, translated once: **Later**, with filters. **[C]** D-19
- FR-4.15 **Offers (thin release):** an item or combo can carry an offer showing the original price and the offer price, with optional validity dates; an expired offer is hidden automatically; offer prices are governed (Menuly's review, then internal publish). How an offer counts in an order is open question 6. An item has at most one offer per price entry, keyed by the entry's ID: an offer price above ₹0 and below the entry's price, and optional start and end times (end after start, set in India time); an item priced on request has none. The offer is part of the revision's content and hash and is reviewed with it. **[C]** D-20. Mechanism **[R]**: the worker renders a new public snapshot from the current baseline when an offer starts or ends.

**AC**
- Changing an item's price entries changes the public menu within the propagation target only if the item is in the published baseline; otherwise the change waits for the next publish.
- An item with allergen state `not_provided` never renders an empty allergen list or "none".
- On the plain menu (the restaurant's one QR) no UI element lets a customer choose a price entry or order.

### E5 — AI menu reader — **Phase 2** (AI menu reader) **[C]** D-137

- FR-5.1 A Platform Owner or Menuly Admin uploads photos or a PDF of a printed menu; AI drafts categories, items, price entries and descriptions. Owners get this later.
- FR-5.2 It reads printed menus in English, Kannada, Hindi and Tamil. Handwritten boards are typed in by the team.
- FR-5.3 A menu without English also gets an English draft, because English is the base text (D-17). The printed Kannada, Hindi or Tamil text is kept as a translation draft **[R]**.
- FR-5.4 The draft is shown beside the source, with the text as read and doubtful prices and names marked **[R]**. A person accepts, corrects or rejects each row; only accepted rows become items.
- FR-5.5 AI never marks dietary or allergen details as confirmed (D-117). Nothing publishes itself (D-64).
- FR-5.6 A provider failure or a reached spending limit shows a clear message; typing the menu in by hand always works **[R]**.

**AC**
- An accepted row is an unreviewed item: nothing is public until Menuly's review and publish.
- An item created by the reader has no confirmed dietary class or allergen state.
- Accepting twice creates one item.

### E6 — Content workflow (one Save, review) — Thin release: **Yes**; built in its final form by Roles and one Save

- FR-6.1 Governed item content is stored as revisions; an item points separately to its **accepted** revision and its **published** revision. **[R]**
- FR-6.2 Revision states: [doc 04 §5.1](04-domain-model.md#51-item-revision-governed-content). There is no `published` state; publication is recorded on the publication itself. **[R]**
- FR-6.3 The Owner's and a Manager's editing screen has one Save button, and shows after saving that Menuly will review the change. **[C]** D-116
- FR-6.4 A second Save while the first waits replaces the waiting version; the earlier one is kept as history. **[R]**
- FR-6.5 Menuly's review queue lists every waiting change of all restaurants with what changed, and filters by restaurant and assignee (D-40). The reviewer accepts, or sends back with a required comment. **[C]** D-116
- FR-6.6 A change sent back stays visible with its comment; the next Save makes a new version. **[C]** D-116, mechanism **[R]**
- FR-6.7 Dietary and allergen details entered by the team or the AI menu reader wait for an Owner's or Manager's confirmation, shown as a task in the restaurant dashboard. Confirmation outside the app is open question 4. **[C]** D-117
- FR-6.8 The Owner's report of changes: every change made by others (who, what, old and new value, when), daily or weekly as the Owner chooses, daily by default, only when there are changes; in the Owner's language. **[C]** D-118, D-139. An Owner without email is open question 9.

**AC**
- A Save by an Owner or Manager changes no governed field on the public menu before Menuly's review.
- Sending back without a comment is refused.
- A revision whose dietary or allergen details are unconfirmed never shows them publicly.
- A Manager can neither change the Owner nor a role switch, also by a direct API call.

### E7 — Photography and media operations — Thin release: **Yes** **[C]** D-66

- FR-7.1 Photography jobs with intake `restaurant_supplied`, `on_site` or `ai_generated`; all supported in the pilot. `ai_generated` is only for an item without an original photo (FR-7.15). **[C]** D-66, D-99
- FR-7.2 On-site jobs: schedule, location notes, assigned photographer, status.
- FR-7.3 Per-item photo tasks: `awaiting_source` → `received` → `editing` → `preview_ready` → `approved` | `changes_requested` (→ `editing`); `cancelled`.
- FR-7.4 Each edit round is a photo version (source asset + edited asset + notes + integrity checklist). All versions retained.
- FR-7.5 Originals and edited masters stored privately; never served publicly. **[C]**
- FR-7.6 Approved photo derivatives (WebP + JPEG, several widths) are generated into private storage at approval and copied to public delivery **only when included in a publication**. **[R]** (implements D-62)
- FR-7.7 One primary photo per item. **[C]**
- FR-7.8 Image-integrity checklist recorded on every version. Original photos: actual dish; no added/removed ingredients; no enlarged portions; no material change in appearance. AI-generated images: matches the dish description; no ingredient the dish does not contain; closely resembles the actual dish. **[C]** D-66, D-99
- FR-7.9 Upload validation: size limit at upload, magic-byte sniff, full decode with pixel limit, metadata stripped on derivatives, HEIC accepted. **[C]**
- FR-7.10 **[C]** D-22: in the pilot there is **no written photography agreement** and **no usage-rights record for Menuly-shot photos** (both before scaling or when needed, D-96). Payment status is recorded; photos may be uploaded and reviewed before payment but are not published until the payment requirement is met; any exception needs explicit founder approval and an audit record. Restaurant ownership after payment is **business intent only**. Restaurant-supplied photos need the restaurant's recorded rights confirmation with evidence (e.g. accepted onboarding terms); no payment gate unless editing is a paid service. **[C]** D-22
- FR-7.11 Previews in the restaurant dashboard plus expiring signed preview links; photos need Menuly's review only. **[C]** D-21, D-116
- FR-7.12 Items may go live without a photo using a neutral graphic placeholder, or with an approved AI-generated image; never a stock image. **[C]** D-52, D-99
- FR-7.13 Derivatives are WebP with JPEG fallback; AVIF only by a later founder decision after benchmarks. **[C]** D-30
- FR-7.14 Photography jobs, review requests and restaurants carry an assignee; queues filter by assignee. **[C]** D-40
- FR-7.15 AI-generated images: allowed only for an item without an original photo; the team creates the image with an outside tool from the dish's details (name, description, ingredients and, where available, the restaurant's description of how it looks) and uploads it with the source `ai_generated`; it follows the same review and publishing workflow; an original photo can replace it at any time. In-app generation is a later candidate. **[C]** D-99
- FR-7.16 Every photo version stores its source: `restaurant_original`, `menuly_original` or `ai_generated`. The source is not shown in the dashboards for now, and never on the public menu. **[C]** D-99, D-119
- FR-7.17 The "AI image" badge and the list of items without an original photo are left out for now. **[C]** D-119

**AC**
- No public URL points to an original, an edited master, or a derivative of an unpublished version.
- Requesting changes keeps the reviewed version and creates a new version on the next edit.

### E8 — Translations — Thin release: **Yes** (D-53)

- FR-8.1 Locales `en`, `kn`, `hi`, `ta` in Phase 1, including the thin release. **[C]** D-53. English is the canonical source language; the others are separate translations. **[C]** D-17 The team translates approved English only: items, category names and custom price labels, beside the English, in the admin dashboard. **[C]** D-111
- FR-8.2 AI translations are drafts only and never auto-publish; an unapproved AI translation is never displayed. **[C]** D-18, D-64. The AI provider is chosen through a bake-off on real menus and translations; until then drafts are prepared by the team. **[C]** D-25
- FR-8.3 The Owner, a Manager or the team picks the languages the menu shows. Menuly reviews and approves every translation; each language has its own approval status; only approved translations are published. **[C]** D-120
- FR-8.4 A change to English source content marks affected translations as potentially outdated; they must be reviewed and approved again before publication. **[C]** D-17. Only a change of the English text (name, description, ingredients, portion) does this, not a price, offer, dietary or allergen change; Menuly can confirm an outdated translation as "Still correct" without retyping it. **[C]** D-111, D-120. Binding each translation to the English text it translates **[R]**.
- FR-8.5 If a translation is not approved (or is outdated), the English dish name is shown; no automatic transliteration; manually reviewed transliteration allowed where appropriate. **[C]** D-18. An outdated or unapproved translation is excluded from the next publication and the item shows English in that language; publication is not blocked (derived, D-17/D-18/D-42).
- FR-8.6 Platform vocabulary (allergens, dietary labels, "Jain-friendly", "Vegan", price labels) is translated once by the platform; a label can be public only after a Platform Owner approves it. **[C]** D-114. The public menu's interface words follow the same rule when the public menu is built. **[R]**
- FR-8.7 Manual language selector; no browser-language detection. **[C]**

### E9 — Publishing — Thin release: **Yes**

- FR-9.1 **Full publish** (internal, only content Menuly accepted, D-116): builds a new published content baseline from all accepted content (excluding content waiting for review and unconfirmed dietary or allergen details, D-117) plus basic fields **[C]** D-42, then renders a public snapshot with current fast-update fields. Shows the publisher a diff against the current publication and requires confirmation. **[C]** D-42
- FR-9.2 **Fast update**: a price/availability change renders a new public snapshot from the **current published baseline** plus current fast-update fields. It never reads drafts or accepted-but-unpublished revisions; items not in the baseline are unaffected. **[C]** D-63
- FR-9.3 Every full publish and every fast update creates an immutable, versioned record. **[C]** D-62
- FR-9.4 Snapshot builder uses an explicit allow-list of public fields and validates against a schema; a failure leaves the current public snapshot live. **[R]**
- FR-9.5 Rollback (internal): re-activates an earlier published baseline, rendered with current fast-update fields; the exact earlier public snapshots remain stored for reference. **[R]**
- FR-9.6 Draft preview renders unpublished content through the same templates, watermarked, never cached publicly. **[C]**
- FR-9.7 Unpublish/pause menu (internal). **[C]**
- FR-9.8 The first successful full publish records `first_published_at` and starts the 30-day trial. **[C]** D-05
- FR-9.10 Emergency correction: a Menuly Admin corrects a wrong or harmful menu by fast update or publication rollback; it reaches visitors within about a minute (browser cache ≤ 30 s). There is no CDN and therefore no cache purge in phase 1. **[C]** D-46
- FR-9.11 The Owner's report of changes is FR-6.8. **[C]** D-118
- FR-9.12 Restaurant emergency path: Owners and Managers can hide an item already on the public menu instantly with a fast update (item visibility), and every restaurant role can mark it unavailable with the "hide" display rule; Menuly then corrects the content and publishes after its own review; no cache purge exists or is needed (browser cache ≤ 30 s, D-46). **[C]** D-94, D-116
- *(FR-9.9 is not used; requirement IDs are stable and never renumbered.)*

**AC**
- After Menuly accepts a description, the public snapshot is unchanged until it is published (open question 2).
- A fast update on item A does not change any governed field of any item, even if newer accepted revisions exist.
- A price change on an item not yet published does not create a public entry for that item.

### E10 — Public menu — Thin release: **Partial**

- FR-10.1 Served at `{slug}.menuly.co.in`; unknown or unpublished slug shows a neutral "menu not found" page; a retired slug redirects permanently to the current one (D-02). **[C]**
- FR-10.2 Landing with logo, cover, description, restaurant info and a clear path to categories. **[C]**
- FR-10.3 Category navigation; item list/grid per template; item detail with photo, name, price entries, description, ingredients, dietary labels, allergen state, portion info. **[C]**
- FR-10.4 Price entries shown as labelled amounts or "Price on request", with the tax display note. **[C]**
- FR-10.5 Opened through the restaurant's one QR or its address, the menu is for browsing: no cart, add buttons or quantities. Opened through a table's QR, it offers ordering (E15). **[C]** D-121
- FR-10.6 No stock food images; AI-generated images only under D-99, shown without an AI label. **[C]** D-66, D-99. Items without an approved photo shown with a neutral graphic placeholder. **[C]** D-52
- FR-10.7 Footer: privacy notice, allergen disclaimer **[C]** (Menuly's own plain wording in the pilot, in the four languages (D-139), no compliance claim; counsel review before scaling, D-96); small "Powered by Menuly" mark linking to `menuly.co.in` **[C]** D-38.
- FR-10.8 Manual language selector (English, Kannada, Hindi, Tamil) and an offers section (FR-4.15) in the thin release **[C]** D-53, D-20. **Later in Phase 1:** search, filters, other featured sections, templates 3–5.
- FR-10.9 Indexable by default with a per-restaurant setting; paused or unpublished menus are never indexed. **[C]** D-34
- FR-10.10 A paused restaurant's QR and subdomain show a neutral paused page (no menu, no other restaurant, no error). **[C]** D-04
- FR-10.11 Rendering: single-page app reading the published snapshot, with a pre-rendered fallback page. **[C]** D-32

### E11 — QR — Thin release: **Yes**

- FR-11.1 One permanent QR per restaurant encoding `https://menuly.co.in/q/{code}`, for browsing. **[C]** D-03
- FR-11.6 One permanent QR per table, with its own code; it opens the menu for that table. A removed table's code is never given to another table. **[C]** D-121, mechanism **[R]**
- FR-11.2 The redirect resolves the code to the restaurant's current menu URL and responds `302` with `Cache-Control: no-store`; it is logged as a QR open. **[C]**
- FR-11.3 QR identity survives slug, branding and template changes; codes are never reassigned. **[C]**
- FR-11.4 Downloads: PNG (high resolution) and SVG. Printable poster PDF: **Later**. **[R]**
- FR-11.5 After trial expiry the same QR shows the neutral paused page **[C]** D-04; the QR identity is never broken or reassigned **[C]**.

### E12 — Analytics — Thin release: **Partial**

- FR-12.1 First pilot: restaurant-level QR opens and menu visits only, from the API log and the web-server access log. The day's sales of a restaurant (E17) are shown to that restaurant, not used as analytics. No dish, category or language views; no cross-restaurant or advertising profiles. Questions about language usage and dish-detail browsing are answered through interviews only. **[C]** D-23
- FR-12.2 Later Phase 1 metrics (unique visitors, most-viewed dishes/categories, language preferences) require legal review before any collection. Unique visitors are estimated with device-local first-visit flags; no identifier leaves the device. **[C]** D-23
- FR-12.3 Reporting time zone Asia/Kolkata; weeks Monday–Sunday. **[R]**
- FR-12.4 Restaurant-facing analytics dashboard: **Later**. Pilot reporting runs through weekly scorecards (doc 09).

### E13 — Subscription and service records — Thin release: **Partial**

- FR-13.1 Plans configured as data: a QR menu plan and a QR menu with ordering plan. Menuly can change prices and switch a feature on or off for one restaurant. **[C]** D-138. Names, contents, prices and who may change them are open; until then the subscription price is ₹1,000 per month, with no GST in Phase 1 (D-93). Trial length 30 days stored as data. **[C]** D-05
- FR-13.8 The server refuses a feature that is off. Switching ordering off never loses an open bill **[R]**. The automatic pause at a restaurant that takes orders is open question 12.
- FR-13.2 Trial starts at first successful full publish; later publications do not restart it. **[C]**
- FR-13.3 Trial expiry **[C]** D-04: after the 30-day trial the public menu is paused (neutral paused page via the same QR), the dashboard becomes read-only, data and photos are preserved; a 30-day recovery period follows in which the restaurant can subscribe and reactivate without rebuilding; permanent deletion follows a separate retention and legal policy. No deletion is implemented (D-31). The pause is **automatic at day 30, always, with no extensions**; when the recovery period ends without a subscription the menu stays paused, restaurant users lose dashboard access (sessions revoked; login shows a paused notice), data is kept, export is offered on request (D-31), and a Menuly Admin can still reactivate, which restores access (D-04). A lapsed paid subscription gets a 7-day grace period with the menu live and notices to the owner, then the same pause. **[C]** D-04. The owner sees the trial end date in the dashboard.
- FR-13.4 Photography service records with separate payment status and usage-rights status, agreement reference, and founder-approved exceptions. **[C]** D-22
- FR-13.5 Payments and subscription status recorded manually; gateway and recurring billing chosen after pricing and terms are set. **[C]** D-39. Setup/photography packages and reminders: **Later**.
- FR-13.6 Pilot terms: pilot restaurants get the standard free trial: ₹0 for 30 days from their first successful publication; at day 30 the menu pauses automatically unless a subscription is recorded (D-04). No separate pilot plan or pilot subscription. **[C]** D-93
- FR-13.7 `churned` is set only manually by a Menuly Admin, with a reason, when a restaurant leaves; it behaves like a paused restaurant after its recovery period (neutral paused page, no restaurant dashboard access, data kept); a Menuly Admin can reactivate. **[C]** D-31

### E14 — Platform operations — Thin release: **Yes**

- FR-14.1 Admin dashboard: restaurant list; queues for photos to edit, **changes waiting for Menuly's review**, accepted content awaiting publish; failed background jobs. **[C]**
- FR-14.2 Internal accounts with roles (Platform Owner, Menuly Admin, Photographer, Support) and mandatory 2FA. **[C]** D-41a
- FR-14.3 Internal users act within any restaurant; each access and action is audited. **[C]**
- FR-14.4 Audit log for important changes, viewable by internal users. **[C]**
- FR-14.5 Template, vocabulary and plan management (minimal in thin release: seeded data managed by migrations/CLI). **[R]**
- FR-14.6 Payment, subscription and trial status shown to internal users and the owner; reminders before trial end and during paid-lapse grace. **[C]** D-04, D-39

### E15 — Tables and ordering — **Phase 2** (Tables and ordering, Ordering on the diner's phone, Offline ordering)

- FR-15.1 The Owner, a Manager or the team sets up tables; each has a name or number and its own QR (FR-11.6). **[C]** D-121
- FR-15.2 Staff open a table and close it. A closed table cannot send an order straight to the kitchen. **[C]** D-123. Making the bill stops new orders, and the paid bill closes the table **[R]**.
- FR-15.3 A diner picks dishes, a price entry and a quantity, and sends the order. No account is needed. An unavailable or hidden dish cannot be ordered **[R]**. **[C]** D-121
- FR-15.4 Orders go straight to the kitchen or to staff first, per restaurant. With staff first, an unconfirmed order keeps sounding an alert and the diner sees "Waiting for staff". **[C]** D-122
- FR-15.5 A cooking request per item: ready-made choices in four languages plus free text of limited length. Free text reaches the kitchen as written. **[C]** D-125
- FR-15.6 Call waiter alerts staff or the Manager with the table number until someone taps "On my way". **[C]** D-124
- FR-15.7 Staff enter orders taken by hand; they join the table's bill. **[C]** D-126
- FR-15.8 Staff cancel an item with a reason until the bill is made. **[C]** D-126
- FR-15.9 The price of a line is taken on the server when the order arrives and does not change later **[R]**; price on request and offers: open question 6.
- FR-15.10 **Internet drops:** the order waits on the diner's phone or the staff tablet with "Not sent yet, you can also tell the staff". Within 5 minutes it sends by itself; after that it asks "Still want to send this order?". The restaurant keeps a printed menu. **[C]** D-127. It sends itself only while the page is open **[R]**.
- FR-15.11 Limits per phone and table protect against floods of orders and calls. **[R]**

**AC**
- An order sent twice (double tap, retry after a lost connection) exists once.
- A photo of a table's QR, used while the table is closed, never reaches the kitchen without staff.
- A diner's phone can read and change only its own table's open visit, never an earlier visit or another table.
- The plain QR offers no ordering.

### E16 — Kitchen — **Phase 2** (Kitchen screen, Kitchen printing) **[C]** D-128

- FR-16.1 The restaurant chooses a screen, printed tickets or both.
- FR-16.2 The screen shows new orders at once with table, time, items, price entry, quantity and requests, and marks them being made and ready **[R]**.
- FR-16.3 80 mm printers that fetch tickets from the server by themselves; one model at first.
- FR-16.4 The restaurant picks the kitchen's language. A typed request stays as the diner wrote it. Tickets in Indian scripts print as an image.
- FR-16.5 Staff see a warning when a printer or screen has stopped fetching. **[R]**

**AC**
- After a lost connection the screen shows every order it missed.
- A ticket printed again is marked as a copy.

### E17 — Bills and payments — **Phase 2** (Bills and payments, Split bill, Delivery orders, WhatsApp bills)

- FR-17.1 One bill per table by default. A restaurant can turn on a split, where each phone pays for what it ordered. **[C]** D-129. Items entered by hand in a split: open question 7.
- FR-17.2 Three bill types from the restaurant's tax type: regular GST, composition (a "Bill of Supply", no GST added) and not registered. The CA confirms the format before it is built. **[C]** D-131, D-141
- FR-17.3 GST number, FSSAI number (required on every bill) and tax type are set at onboarding. The tax rate: open question 5. No service charge. **[C]** D-131
- FR-17.4 Bill numbers run in order per restaurant, at most 16 characters, never repeated. A wrong bill: open question 8; numbers after a restore: open question 14. **[C]** D-131
- FR-17.5 The bill shows on the diner's screen in the chosen language, with tax words also in English, and a Download bill button. **[C]** D-131
- FR-17.6 Pay with UPI opens the payment app with the amount filled in. The counter still takes QR, card and cash. Staff mark the bill paid and how. Menuly takes and checks no payment. **[C]** D-130
- FR-17.7 The diner may give a phone number while ordering or at billing, with a clear agreement line naming Menuly and the restaurant; it is used only to send the bill and deleted 30 days after the bill. Without a number the bill stays on screen. **[C]** D-132. The box appears once WhatsApp bills is built **[R]**.
- FR-17.8 The WhatsApp message holds a link and the total, never the item list. **[C]** D-133
- FR-17.9 Delivery orders (Swiggy, Zomato, other) are entered by hand with the app's name, stay apart from table bills, get no GST bill, and count in the day's sales. **[C]** D-134
- FR-17.10 The day's sales: table bills by way of paying, and delivery orders, shown apart. **[R]**

**AC**
- A bill never changes after it is made.
- Two staff billing at the same moment get two different numbers.
- The parts of a split add up to the table's total exactly.
- A cancelled item is not on the bill.
- A phone number is gone 30 days after its bill.

### E18 — Subscription plans
See FR-13.1 and FR-13.8.

### E19 — Phone login for restaurants — **Phase 2** (Phone login) **[C]** D-135, D-136

- FR-19.1 Owners, Managers and Staff sign in with a phone number and a code on WhatsApp.
- FR-19.2 The backup at launch is a code by email. The Menuly team helps anyone without an email. SMS comes later.
- FR-19.3 An optional second step is a 6-digit PIN the user sets.
- FR-19.4 Limits for codes and PINs, and a forgotten PIN: open question 10.
- FR-19.5 Restaurant invitations go to a phone number. How the invitation reaches the person: open question 9.
- FR-19.6 The Menuly team keeps email, password and the required two-step login.

**AC**
- A code works once and only for the number it was sent to.
- The answer does not reveal whether a number has an account.
- An invitation can be accepted only from the invited number.

## 6. Non-functional requirements

### 6.1 Public menu performance budget **[C]** (doc 08)
Mid-range Android, throttled slow 4G: LCP ≤ 2.5 s; first-load JS ≤ 120 KB gzip; snapshot ≤ 60 KB gzip for 150 items; a 300-item test menu also passes with snapshot ≤ 120 KB gzip, total first-load transfer ≤ 360 KB and LCP ≤ 2.5 s (D-65); total first-load transfer ≤ 300 KB for the 150-item menu, with first-viewport images ≤ 100 KB (D-92); lazy responsive images; fast-update propagation p95 ≤ 60 s.

### 6.2 Accessibility
WCAG 2.1 AA for the public menu; touch targets ≥ 44 px; dietary markers use shape + colour + text.

### 6.3 Browser support
Chrome Android, Safari iOS, Samsung Internet (last two majors); in-app browsers of common QR scanners and UPI apps; dashboards on current desktop and mobile browsers.

### 6.4 Security **[C]**
Capability-based authorization; tenant isolation; mandatory internal 2FA; an optional second step for restaurant users (D-135); secure uploads; HTTPS/HSTS; rate limiting; host-only cookies; separate admin and app auth boundaries; audit logs; private originals; least-privilege IAM; no secrets in logs.

### 6.5 Reliability **[C]**
Hourly database dumps and daily volume snapshots, monthly long-term copies, restore drills before launch. During an outage of the single server the menu is unavailable; short downtime for deploys, patching and recovery is accepted; deploys run outside meal times (D-95, D-140). During an outage the restaurant works with its printed menu and by hand. Availability target 99.5% monthly during pilot (D-65).

### 6.6 Privacy **[C]**
Minimal customer data (D-23): the only personal detail of a diner is an optional phone number, kept 30 days after the bill (D-132); short advice on it comes before the first restaurant (D-141); full legal review before Menuly scales beyond the 5–10 restaurant pilot, not before the pilot launch (D-71); no compliance claims based on technical controls alone.

### 6.7 Observability **[C]**
As in doc 09: event IDs, server timestamps, restaurant IDs, actor and role, source app, release version; alerts tested before launch.

### 6.8 Support **[C]** D-67
Monday–Saturday, 9 AM–9 PM IST; designated primary support contact; founder as technical escalation owner; out-of-hours emergency contact is the founder by phone, tested before launch. **[C]** D-47

### 6.9 Recovery objectives D-27
PostgreSQL on the single server with hourly dumps to S3 (kept 14 days) and daily volume snapshots (kept 7 days); RPO ≤ 1 hour; RTO ≤ 4 hours; a managed database revisited after the pilot.

## 7. Assumptions (to be confirmed)

1. Pilot restaurants have fewer than ~300 items each. The performance budget (§6.1) is tested at 150 items and with a 300-item test menu (D-65).
2. INR is the only currency.
3. The internal team is small (≤ 10 people) during the pilot.
4. Every restaurant user has a phone with WhatsApp, or an email address for the backup code.
5. All pilot restaurants are in Bengaluru (Asia/Kolkata).

## 8. External dependencies and prerequisites
See [`12-prerequisites-and-launch-gates.md`](12-prerequisites-and-launch-gates.md).
