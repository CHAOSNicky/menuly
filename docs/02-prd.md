# 02 — Product Requirements Document

**Product:** Menuly (domain `menuly.co.in`; customer-facing brand Menuly; no registered company for now, D-33)
**Phases:** 1 (the menu) and 2 (roles and one Save, ordering, bills, phone login, AI menu reader, plans; D-115 to D-181). Phase 2 is built before the first restaurant ([`STATUS.md`](STATUS.md) says which tasks are built)
Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Legend:** **[C]** confirmed · **[R]** technical recommendation (implementation detail, not a founder decision). Legal work is deferred until scaling, except the advice of D-141 (D-96); gates are in doc 07 §2.
**Build marker:** each epic shows **Thin release: Yes / Partial / Later**, or **Phase 2** with the task that builds it. "Later" means still in Phase 1, built after the pilot validates the core workflow. Nothing is removed from Phase 1 (D-29).

Requirements are numbered `FR-<epic>.<n>`. Acceptance criteria (AC) are written so they can become automated tests.

---

## 1. Problem, goals and non-goals

### 1.1 Problem
Restaurant customers in Bengaluru often cannot tell what a dish looks like or contains, menus are frequently printed in one language, and printed menus go stale when prices or availability change. Owners lack the time and skills to produce good photographs, accurate descriptions and translations.

### 1.2 Goals
1. Give each pilot restaurant a branded, mobile-friendly, four-language digital menu reachable via one permanent QR. **[C]**
2. Make menu content trustworthy: real or faithful photos, content put live or approved by the restaurant or changed at its request, dietary and allergen information confirmed by an Owner or Manager, AI output checked by a person, no draft shown publicly. **[C]**
3. Let the restaurant run its own menu, prices and availability included, without waiting for the team. **[C]**
4. Give the internal team an operational system for onboarding, dish photos, content preparation, the onboarding approval and changes on request. **[C]**
5. Measure the pilot accurately (docs 08 and 09). **[C]**
6. Let diners order from their table, the kitchen see the order, and staff bill the table, also when the internet drops for a short time. Take takeaway orders at the table, at the counter and from home, and count delivery app orders in the sales. **[C]** D-121 to D-134, D-146 to D-154, D-159, D-170 to D-176
7. Bring customers back with coupons for their spend and with offers on WhatsApp. **[C]** D-177 to D-179

### 1.3 Non-goals
**[C]** no automatic AI image enhancement, no automatic background replacement, no in-app AI image generation (images made with an outside tool are allowed under D-99), no customization builder: the only priced choice beside the price entries is a dish's paid add-ons (D-193), and a cooking request is free of charge (D-125), no multi-branch management, no delivery by the restaurant from Menuly (ordering from home is for pickup, D-148), no payment handled by Menuly (the UPI button opens the diner's own app, D-130), no service charge (D-131), no direct connection to delivery apps (their orders are uploaded, D-154), no POS integration, no native customer app, no Windows app for billing (D-159), no loyalty points and no customer database beyond the coupons, saved spend and offers of D-177 to D-179, no marketing sent by itself except the earned coupon, no AR/3D, no voice/chat assistant, no complex enterprise analytics.

### 1.4 Later candidates (not commitments)
In-app AI image generation from the dish details; AI image enhancement with human approval; background replacement within integrity rules; multi-branch accounts; customization options beyond paid add-ons; custom domains; SMS login codes (after DLT registration); a payment gateway on the restaurant's own account (D-155); a direct connection to delivery apps (D-156); Wangoz (D-157); advanced analytics; AI menu assistant; more templates and branding controls; more content-operations automation; a CDN, a managed database or staging if the pilot needs them (doc 10 §8).

## 2. Pilot success metrics
Accepted pilot criteria, targets and review rules are in [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md) **[C]** (D-65). Measurement is specified in [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md).

## 3. Personas

| Persona | Description | Primary needs |
|---|---|---|
| **Platform Owner (super admin)** | Founder; technical escalation owner | Full control, visibility into all restaurants and operations |
| **Internal team member** | Onboarding, content, dish photos, support, publishing | Clear work queues, fast editing tools, approval and publish tracking |
| **Pilot Operations Owner** | Founder's nominee; runs weekly reporting | Reliable weekly CSVs, scorecards, completeness checks |
| **Restaurant owner** | Owns one outlet; often mobile-only, busy, may have no email | Quick updates with one Save, the own menu from a photo, a report of what others changed, correct bills |
| **Restaurant manager** | Holds the same access as the owner | Everything the owner does, except changing the Owner and the role switches |
| **Restaurant staff** | Delegated users | Mark items sold out, update prices, take and confirm orders, answer waiter calls, make bills |
| **Kitchen** | Uses a screen, printed tickets or both; signs in with a Staff account | See each order at once, in the kitchen's language |
| **Photographer / Support (internal)** | Narrow internal roles (D-41a) | Photographer: no work in this phase (D-182). Support: restaurant-requested price and availability updates |
| **Diner (customer)** | No account, on a phone, possibly weak signal | Fast load, clear photos, dietary clarity, own language, easy ordering, a clear bill |

## 4. Content governance model (cross-cutting)

### 4.1 Three classes of data

| Class | Fields | Who changes | Goes public | Status |
|---|---|---|---|---|
| **Fast-update fields** | Price entries (incl. "price on request"), availability | Owner, Manager and Staff (D-41, D-115); the team when the restaurant asks, with proof (D-144) | Immediately through the fast-update workflow, applied only to items already in the published baseline (target ≤ 60 s) | **[C]** D-44, D-63 |
| **Governed content** | Item name, description, ingredients, dietary/allergen information, portion information, photographs, translations, branding (name, slogan, description, logo, cover, colours, effects, template, Google rating) | Owner, Manager or the team | By the menu rules of §4.3. Dietary and allergen details also need an Owner's or Manager's confirmation | **[C]** D-116, D-117, D-143, D-144 |
| **Other fields** | See §4.2 | — | — | **[C]** D-44 |

### 4.2 Classification of the remaining fields **[C]** D-44

D-44 (field ownership) is confirmed: the platform defines the fields and validation; restaurant users edit content within their permissions; publishing status and audit metadata are managed by the system. "Governed" means that each version is kept with who put it live or approved it (D-116, D-143, D-144). The classification below was confirmed by the founder on 2026-12-10. Offer prices (D-20) are governed content.

| Field | Class | Reason |
|---|---|---|
| Unavailable display mode (hide vs show as unavailable) | Fast update | Part of availability behaviour; never reveals unpublished content |
| Visibility (hide/show an item or a category) | Fast update for items and categories already in the published baseline (D-106) | Hiding only removes content; showing only reveals already-published content |
| Tax display (inclusive / exclusive / not specified) | Fast update | Affects how prices read; changes rarely |
| Category names, category order, item order, moving items between categories | Basic: goes live with the Save | Structural; low risk |
| Featured sections and their items | Basic | Presentation choice |
| Contact details, address, social links | Basic | Factual business info the owner controls |
| Restaurant description | Governed | It is a description; treated like item descriptions |
| Offers (offer price, validity dates; D-20) | Governed | Changes what the customer is told they pay |
| Creating a new item or category | Basic structure; a new item becomes public with the Save of its content on a live menu, or with the first publication | Prevents half-prepared items going live |

### 4.3 Menu rules **[C]** D-116, D-117, D-143 to D-145
- **The restaurant does it.** An Owner or Manager uploads a menu photo or PDF, checks what the AI read, corrects it and publishes. Their later edits, photos and translations go live with one **Save**. Menuly reviews none of this. **[C]** D-116
- **Menuly does it at onboarding.** The team photographs or uploads the menu and corrects the draft. An Owner or Manager approves it, and only then does it go live. **[C]** D-143. The approval covers the whole menu, translations, photos and branding included; the Owner or Manager can also correct it themselves or leave a comment **[C]**. Onboarding ends at the first publication **[C]**.
- **Menuly changes it after onboarding, when the restaurant asks.** The change goes live without the restaurant's approval. Before saving, the team records proof: a screenshot or call note, who asked, how and when. The Owner is told after each such change. **[C]** D-144. Prices and availability are part of the menu, so this holds for them too. One record can cover several changes asked for together **[C]**.
- **AI output** is always checked by a person before it goes live. **[C]** D-145
- **Dietary and allergen details** are confirmed by an Owner or Manager, whoever entered them: in the app, or by phone or WhatsApp to the team, which records who confirmed, how and when; the Owner is told. AI never confirms them. Unconfirmed details show as "not provided". **[C]** D-117. An Owner's or Manager's own Save confirms the details they set in it; when they check an AI draft or approve the onboarding menu, the details are shown apart and confirmed by a tick **[C]**. A changed detail that is not yet confirmed shows as "not provided", not as the old value **[C]**.
- **Menuly can hide a wrong item or pause a menu** at any time, without a request. **[C]** D-144. The Owner is told **[C]**.
- Each version that goes live records who put it live or approved it, when, and the exact version (revision ID and content hash); a change on request also names its proof. History is kept.
- Translations: the restaurant picks the languages its menu shows (D-120). English is canonical; a change of the English text marks its translations outdated until someone allowed to edit them saves them again or confirms "Still correct" (D-17, D-111).

### 4.4 Publishing rules **[C]**
- The menu goes live for the first time when an Owner or Manager publishes it or approves the team's menu (D-116, D-143). After that a Save puts its own change live. The live menu stays unchanged until the new publication succeeds (D-42).
- Every publication creates an immutable, versioned snapshot; the public menu reads only the latest one; earlier snapshots are retained for rollback (D-62). A rollback by the team follows the rule for changes on request **[C]**.
- Drafts, uploaded menus that nobody published and unapproved onboarding content never appear publicly, including through the fast-update workflow (D-62, D-63).

## 5. Functional requirements by epic

### E1 — Identity and access — Thin release: **Yes**

- FR-1.1 The Menuly team signs in with email and password; restaurant users sign in by phone (E19). Until Phone login is built, restaurant users sign in with email and password. **[C]** D-135. Argon2id hashing. **[C]**
- FR-1.2 Server-side sessions; session token in `__Host-` prefixed, `Secure`, `HttpOnly`, host-only cookies. Separate cookies and session scopes for `app.menuly.co.in` and `admin.menuly.co.in`; no cookie is ever scoped to `.menuly.co.in`. **[C]** D-01
- FR-1.3 Password reset by emailed single-use link (60 min expiry), for the Menuly team, and for restaurant users until Phone login. **[C]** D-100, D-135
- FR-1.4 Invitation flow: internal team invites owner; the Owner or a Manager invites Managers and Staff; single-use link (7-day expiry, **[C]** D-100). The Menuly team is invited by email; restaurant users by phone number (FR-19.5). **[C]** D-06, D-136
- FR-1.5 Login throttling per account and per IP (limits **[C]** D-100); generic error messages. **[C]**
- FR-1.6 Authorization by permission capabilities. Roles are fixed permission sets stored as data; code checks capabilities only. **[C]** D-07, D-41, D-41a, D-115. **Owner and Manager:** every restaurant permission; a Manager cannot change the Owner (ownership changes only by a Menuly Admin or a Platform Owner, with evidence, D-101), the role switches or the cancel setting. **Staff:** availability and prices, taking orders and the counter work, as the switches allow; no governed content. **Platform Owner:** everything, including the role switches. **Menuly Admin:** restaurant setup, preparing the menu at onboarding, changes on request with proof, member management, every fast update, pause and reactivation. **Photographer:** no work in this phase (D-182). **Support:** read all restaurants, update prices and availability on request, with proof.
- FR-1.13 **Role switches:** seven on/off switches per restaurant for what each role may do, changed only by the Owner and the Platform Owner, effective at once, checked on the server and audited. Managers: invite and remove members; change restaurant and bill details. Staff: change prices; mark dishes sold out; take and confirm orders; make bills and mark them paid; see the day's sales. All on at the start, except the day's sales for Staff. **[C]** D-115. Who may cancel an ordered item is a separate setting (FR-15.8).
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
- FR-2.7 Onboarding also sets: where orders go (D-122), who may cancel an ordered item (D-126), kitchen screen or tickets and the kitchen's language (D-128), GST number, FSSAI number, tax type and tax rate (D-131). **[C]** Also whether a split is offered (D-129), the UPI ID (D-130), the menu languages (D-120) and the role switches (D-115); and, where used, takeaway from home with opening hours, advance percentage and minutes before pickup (D-148 to D-150), and the packing charge (D-153) **[C]**; who gets Counter access (D-176), and whether the restaurant uses coupons and offers (D-179) **[C]**.
- FR-2.6 Onboarding checklist UI: **Later** (onboarding milestones are tracked from events and the roster sheet in the pilot, doc 09).

**AC**
- Reserved or duplicate slug fails with a field-level error.
- A restaurant without a successful publication shows the neutral "menu not found" page.

### E3 — Profile, branding and templates — Thin release: **Partial** (two templates)

- FR-3.1 Branding (name, slogan, description, logo, cover, main and accent colour, moving effects, template, Google rating) is **governed**: changes go live by the menu rules (§4.3). Background, text colours and fonts belong to the template. **[C]** D-116, D-143, D-144, D-192, D-194. The Google rating is typed in with the number of reviews; Menuly does not check it.
- FR-3.2 Profile fields: restaurant description and display name are governed (§4.3); contacts, address and social links go live with the Save. **[C]** D-44, D-116
- FR-3.3 Templates: 3–5 in Phase 1, designs supplied by the founder's team; **two** built before the pilot (thin release), the rest after. **[C]** D-37, D-190. Each template is code.
- FR-3.4 Colour safety: contrast computed; text colour adjusted or combination rejected below WCAG 2.1 AA. **[R]** A main colour with less than 3:1 against the design's background is refused. Text on a button is white and the button is darkened to 4.5:1; where that takes more than 20 points of lightness, dark text stands on the chosen colour. Accent text is mixed towards the design's text colour to 4.5:1.
- FR-3.5 A template's fonts are part of the template (D-194). Each Latin font is paired with tested Kannada, Devanagari and Tamil fonts **[C]** D-37; both thin-release templates support all four scripts (D-53).
- FR-3.6 Logo/cover uploads: JPEG, PNG, WebP; no SVG, no HEIC (D-181). **[R]**
- FR-3.7 Branding or template changes never change the QR. **[C]**

### E4 — Menu management — Thin release: **Yes**

- FR-4.1 One menu per restaurant; categories cover sections such as breakfast or beverages. **[C]** D-15
- FR-4.2 Category CRUD with sort order and visibility.
- FR-4.3 Item fields: name (required), category (required), price entries (required unless "price on request"), description, ingredients, dietary classification, allergen state, portion information, primary photo, availability, display status. Optional: cooking time, spice level, how many it serves, calories, a mark "Bestseller" or "Top pick", and up to three "Pairs well with" dishes (D-191). **[C]** One end of "how many it serves" alone means exactly that many. Language variants (Kannada, Hindi, Tamil) per E8, in the thin release (D-53).
- FR-4.4 **Price entries** **[C]** D-14, D-43: each item has 1–6 entries, each with a label and an amount in paise, or `price_on_request`. Labels come from the standard list (Half, Full, Regular, Large, Plate, Single, Double) or are restaurant-defined free text, and are shown as chosen. Every entry needs a valid price: an amount above ₹0. A single entry may be unlabelled (a plain price); with 2–6 entries every entry has a label. A customer picks one entry when ordering from a table (D-121) or from home (D-148); where neither is offered, entries are display-only. An amount is at most ₹10,00,000 (a typing guard), and a custom label cannot repeat another label on the same item, standard or custom.
- FR-4.5 Restaurant tax display setting: `inclusive`, `exclusive`, `not_specified`, shown as a note on the public menu. **[C]** D-14
- FR-4.6 Dietary classification: veg, non-veg or egg, shown with shape + colour + text. "Jain-friendly" and "Vegan" are extra attributes set only when an Owner or Manager confirms them. **[C]** D-16, D-117
- FR-4.7 Allergens from a centrally maintained, reviewed list — the FSSAI labelling groups: cereals containing gluten, crustaceans, milk, eggs, fish, peanuts, tree nuts, soybeans, sulphites (≥ 10 mg/kg); counsel's check of the list against current regulations is deferred until Menuly scales beyond the pilot (D-96) — with three states **[C]** D-16:
  - `contains` — one or more tracked allergens selected;
  - `none_confirmed` — restaurant explicitly confirms none of the tracked allergens;
  - `not_provided` — information not provided or not confirmed (the default).
  `not_provided` is shown as "Allergen information not provided — please ask staff" and is never shown as "no allergens".
- FR-4.8 Each governed field records provenance (`team_entered`, `restaurant_provided`, `ai_extracted`) and who put it live or approved it. **[C]**
- FR-4.9 Availability `available` / `unavailable`; unavailable display rule `hide` / `show_as_unavailable` with restaurant default. **[C]** The display rule is a fast-update field (D-44).
- FR-4.10 Visibility `visible` / `hidden`. **[C]**
- FR-4.11 Mobile-first quick availability screen. **[R]**
- FR-4.12 Optimistic concurrency: stale saves return a conflict, never overwrite silently. **[R]**
- FR-4.13 Archive (soft delete); archived items are never published. Archiving on a live menu takes the item off the public menu at once **[C]**.
- FR-4.14 Taste tags for filters from a platform-maintained vocabulary, translated once: **Later**, with filters. **[C]** D-19
- FR-4.15 **Offers (thin release):** an item or combo can carry an offer showing the original price and the offer price, with optional validity dates; an expired offer is hidden automatically; offer prices are governed (§4.3). An offer price counts in an order while the offer is valid (D-121). An item has at most one offer per price entry, keyed by the entry's ID: an offer price above ₹0 and below the entry's price, and optional start and end times (end after start, set in India time); an item priced on request has none. The offer is part of the revision's content and hash and goes live with it. **[C]** D-20. Mechanism **[C]**: the worker renders a new public snapshot from the current baseline when an offer starts or ends.

**AC**
- Changing an item's price entries changes the public menu within the propagation target only if the item is in the published baseline; otherwise it shows when the item goes live.
- An item with allergen state `not_provided` never renders an empty allergen list or "none".
- On the menu of the restaurant's one QR no UI element lets a customer choose a price entry or order, unless the restaurant has takeaway from home on (E20).

### E5 — AI menu reader — **Phase 2** (AI menu reader) **[C]** D-137

- FR-5.1 Someone uploads photos or a PDF of a printed menu; AI drafts categories, items, price entries and descriptions. The Menuly team does this in the admin dashboard, and Owners and Managers in the restaurant dashboard; each side sees only its own uploads. **[C]** D-116, D-202.
- FR-5.2 It reads printed menus in English, Kannada, Hindi and Tamil. Handwritten boards are typed in.
- FR-5.3 Each dish or section without printed English gets an English draft, also on a mixed menu, because English is the base text (D-17); the page tells the person so. Text printed in Kannada, Hindi or Tamil is kept as a translation draft and is not translated again. **[C]** D-137
- FR-5.3a Before the reading starts, the person ticks the languages this menu needs; the restaurant's saved menu languages are ticked at the start. AI drafts are made only for the ticked languages, and at onboarding from English that a person has checked; they go live only with the Owner's or a Manager's approval of the whole menu (D-143). The page shows the estimated number of pages and characters first. **[C]** D-137
- FR-5.4 The draft is shown beside the source, with the text as read. Fields read with low confidence are highlighted. **[C]** D-137. A person accepts, corrects or rejects each row; only accepted rows become items **[C]**.
- FR-5.5 AI never confirms dietary or allergen details (D-117). Nothing publishes itself (D-64, D-145).
- FR-5.6 Each restaurant may have 30 pages read a day. **[C]** D-137. Of its own uploads it may have at most 100 menu files and 200,000 translated characters in 24 hours. **[C]** D-202. A provider failure or a reached limit shows a clear message; typing the menu in by hand always works **[C]**.
- FR-5.7 The provider is Sarvam AI, Document AI Extract, with a JSON schema; it stays replaceable. **[C]** D-25. How it is used: doc 03 §11.
- FR-5.8 A restaurant's upload never changes a live menu by itself: the draft goes live when the Owner or Manager publishes it. **[C]** D-116. Dishes that are already on the menu are shown as possible doubles, and nothing is replaced without a choice **[C]**.

**AC**
- An accepted row is public only after the restaurant publishes it, approves it at onboarding, or asked for it (§4.3).
- The reader never suggests diet or allergen details. A person may type them for a dish while checking the restaurant's own upload, and only the Owner's or a Manager's tick before adding confirms them; without it, and in every dish the team uploads, none is confirmed (D-117).
- Accepting twice creates one item.
- An upload over the daily page limit is refused before any page is sent to the provider.

### E6 — Content workflow (one Save, onboarding approval, changes on request) — Thin release: **Yes**; built in its final form by Roles and one Save

- FR-6.1 Governed item content is stored as revisions; an item points separately to its **approved** revision and its **published** revision. **[R]**
- FR-6.2 Revision states: [doc 04 §5.1](04-domain-model.md#51-item-revision-governed-content). There is no `published` state; publication is recorded on the publication itself. **[R]**
- FR-6.3 The Owner's and a Manager's editing screen has one Save button. On a live menu it says that the change is live; before the first publication it says that the menu is not live yet. **[C]** D-116, wording **[C]**
- FR-6.4 A Save on a version that someone else changed meanwhile is refused with a clear message, never overwritten (FR-4.12). **[C]**
- FR-6.5 **Onboarding approval:** the team sends the prepared menu to the Owner and the Managers; one of them approves it and it goes live. They can correct it or comment first **[C]**. The menu is not live before that. **[C]** D-143
- FR-6.6 **Change on request:** after onboarding the team cannot save a change without its proof: who asked, how, when, and a screenshot or call note. The change goes live with the save, and the Owner is told what changed. **[C]** D-144
- FR-6.7 Dietary and allergen details entered by the team or the AI menu reader wait for confirmation, shown as a task in the restaurant dashboard. The team may record a confirmation given by phone or WhatsApp, with who confirmed, how and when; the Owner is told. **[C]** D-117
- FR-6.8 The Owner's report of changes: every change made by others (who, what, old and new value, when), daily or weekly as the Owner chooses, daily by default, only when there are changes; in the Owner's language. It always shows in the dashboard, and goes by email when the Owner has one. **[C]** D-118, D-139. A change by the team is told at once (FR-6.6) and is in the report too **[C]**.

**AC**
- A Save by an Owner or Manager on a live menu is public within the propagation target, with no step by Menuly.
- A menu prepared by the team is not public before an Owner's or Manager's approval.
- A change by the team after onboarding is refused without its proof, also by a direct API call; hiding an item or pausing the menu is not.
- After a change by the team the Owner has a notice that names the change and who asked.
- Unconfirmed dietary or allergen details show as "not provided".
- A Manager can neither change the Owner nor a role switch, also by a direct API call.

### E7 — Dish photos — Thin release: **Yes** **[C]** D-66

- FR-7.1 Dish photos come from the restaurant, or are AI-generated images made by the team. `ai_generated` is only for an item without an original photo (FR-7.15). Photos taken by Menuly, with jobs, schedules and payment, come with the photography package in the next phase. **[C]** D-66, D-99, D-182
- FR-7.2 A photo is added on the dish's own page, with its one Save, or on a Photos page that lists every dish and takes several files at once. **[C]** D-116, D-182
- FR-7.3 States of a photo: `waiting` (for the onboarding approval) → `approved` or `changes_requested`; `superseded` when another photo replaces it or it is removed. An Owner's or Manager's photo, and the team's on a recorded request, is `approved` at once. **[C]** D-116, D-143, D-144
- FR-7.4 Each new photo of a dish is a photo version (the file as received, the edited file if the team edited it, the integrity checklist). All versions retained.
- FR-7.5 Originals and edited masters stored privately; never served publicly. **[C]**
- FR-7.6 Photo derivatives (WebP + JPEG, several widths) are made in private storage when an upload is checked, and copied to public delivery **only when included in a publication**. **[R]** (implements D-62)
- FR-7.7 One primary photo per item. **[C]**
- FR-7.8 Image-integrity checklist recorded on every version. Original photos: actual dish; no added/removed ingredients; no enlarged portions; no material change in appearance. AI-generated images: matches the dish description; no ingredient the dish does not contain; closely resembles the actual dish. **[C]** D-66, D-99
- FR-7.9 Upload validation: size limit at upload, magic-byte sniff, full decode with pixel limit, metadata stripped on derivatives, HEIC refused with a clear message (D-181). **[C]**
- FR-7.10 **[C]** D-22, D-183: an Owner or Manager confirms with one tick that the photos show the real dishes, unchanged, and that the restaurant may use them. For photos sent to the team, the onboarding approval carries that confirmation; after onboarding the recorded request does. There is no payment rule for photos in this phase (D-182).
- FR-7.11 Previews in the two dashboards, after login only. The address of a picture asks for the login each time and leads to a storage link that works for 15 minutes (doc 03 §8); no link to a photo is given out or sent. A photo goes live by the menu rules (§4.3). **[C]** D-184, D-116, D-143, D-144
- FR-7.12 Items may go live without a photo using a neutral graphic placeholder, or with an approved AI-generated image; never a stock image. **[C]** D-52, D-99
- FR-7.13 Derivatives are WebP with JPEG fallback; AVIF only by a later founder decision after benchmarks. **[C]** D-30
- FR-7.14 The onboarding approval and restaurants carry an assignee; queues filter by assignee. **[C]** D-40
- FR-7.15 AI-generated images: allowed only for an item without an original photo; the team creates the image with an outside tool from the dish's details (name, description, ingredients and, where available, the restaurant's description of how it looks) and uploads it with the source `ai_generated`; it goes live by the same rules; an original photo can replace it at any time. In-app generation is a later candidate. **[C]** D-99
- FR-7.16 Every photo version stores its source: `restaurant_original` or `ai_generated` (`menuly_original` comes with the photography package). The source is not shown in the dashboards for now, and never on the public menu. **[C]** D-99, D-119, D-182
- FR-7.17 The "AI image" badge and the list of items without an original photo are left out for now. **[C]** D-119

**AC**
- No public URL points to an original, an edited master, or a derivative of an unpublished version.
- A new edit creates a new version and keeps the earlier one.

### E8 — Translations — Thin release: **Yes** (D-53)

- FR-8.1 Locales `en`, `kn`, `hi`, `ta` in Phase 1, including the thin release. **[C]** D-53. English is the canonical source language; the others are separate translations. **[C]** D-17 The team translates items, category names, custom price labels and the restaurant's name, description and slogan, beside the English, in the admin dashboard, and translates approved English only. **[C]** D-111. Until onboarding ends it may also translate its own English draft, only into the picked languages; both are approved together. **[C]** D-161. Owners and Managers translate their own menu the same way on the restaurant's routes: the picked languages only, approved English only, and each save is approved by that person and live at once on a published menu. **[C]** D-202.
- FR-8.2 AI translations are drafts only and never auto-publish; an unapproved AI translation is never displayed. **[C]** D-18, D-64. AI drafts are made only for the languages the menu needs: for a ticked language at a menu upload, for a language picked later (only dishes that do not have it), and for one dish after its English text is edited. **[C]** D-120, D-137. The last two come with the task Adding a language later; until then a person types them. A person can always write a translation instead.
- FR-8.3 The Owner or a Manager picks the languages the menu shows; the team can set them at onboarding and, on request, later (D-101 (c), D-144) **[C]**. An Owner's or Manager's own translation goes live with their Save; the team's follows the menu rules (§4.3). Each language has its own status; only approved translations are published. **[C]** D-120
- FR-8.4 A change to English source content marks affected translations as potentially outdated; they must be saved again or confirmed before publication. **[C]** D-17. Only a change of the English text (name, description, ingredients, portion) does this, not a price, offer, dietary or allergen change; an Owner, a Manager or the team can confirm an outdated translation as "Still correct" without retyping it. **[C]** D-111, D-120. Binding each translation to the English text it translates **[R]**.
- FR-8.5 If a translation is not approved (or is outdated), the English dish name is shown; no automatic transliteration; manually reviewed transliteration allowed where appropriate. **[C]** D-18. An outdated or unapproved translation is excluded from the next publication and the item shows English in that language; publication is not blocked (derived, D-17/D-18/D-42).
- FR-8.6 Platform vocabulary (allergens, dietary labels, "Jain-friendly", "Vegan", price labels) is translated once by the platform; a label can be public only after a Platform Owner approves it. **[C]** D-114. The public menu's interface words are kept in the code and need no approval. **[C]** D-200.
- FR-8.7 Manual language selector; no browser-language detection. **[C]**

### E9 — Publishing — Thin release: **Yes**

- FR-9.1 **Publish:** the first publication, by an Owner's or Manager's Publish or approval, builds the published content baseline from all approved content (unconfirmed dietary or allergen details as "not provided", D-117) plus basic fields, then renders a public snapshot with current fast-update fields. Before it, the person sees the menu as diners will see it **[C]**. On a live menu each Save builds the next baseline from the current one plus that change **[C]**. **[C]** D-42, D-116, D-143, D-144
- FR-9.2 **Fast update**: a price/availability change renders a new public snapshot from the **current published baseline** plus current fast-update fields. It never reads drafts or approved-but-unpublished revisions; items not in the baseline are unaffected. **[C]** D-63
- FR-9.3 Every publish and every fast update creates an immutable, versioned record. **[C]** D-62
- FR-9.4 Snapshot builder uses an explicit allow-list of public fields and validates against a schema; a failure leaves the current public snapshot live. **[R]**
- FR-9.5 Rollback (internal, on the restaurant's recorded request **[C]**): goes back to the content of an earlier version, stored again as a new published baseline (D-197, [doc 04 §5.6](04-domain-model.md#56-publication-baseline-and-public-snapshot)), and renders it with current fast-update fields; the last public snapshot of each version stays stored for reference. **[R]**
- FR-9.6 Draft preview renders unpublished content through the same templates, watermarked, never cached publicly. **[C]**
- FR-9.7 Unpublish/pause menu (internal). **[C]**
- FR-9.8 The first successful publication records `first_published_at` and starts the 30-day trial. **[C]** D-05
- FR-9.10 Emergency correction: a wrong or harmful item is hidden, or the menu paused, at once by the restaurant (item) or by Menuly (item or menu); the content is then corrected by the restaurant, or by the team on request, by fast update, Save or rollback. It reaches visitors within about a minute (browser cache ≤ 30 s). There is no CDN and therefore no cache purge in phase 1. **[C]** D-46, D-144
- FR-9.11 The Owner's report of changes is FR-6.8. **[C]** D-118
- FR-9.12 Restaurant emergency path: Owners and Managers can hide an item already on the public menu instantly with a fast update (item visibility), and every restaurant role can mark it unavailable with the "hide" display rule; the Owner or a Manager then corrects it themselves, or asks the team; no cache purge exists or is needed (browser cache ≤ 30 s, D-46). **[C]** D-94, D-116, D-144
- *(FR-9.9 is not used; requirement IDs are stable and never renumbered.)*

**AC**
- A menu that nobody published or approved is not public, whatever the team saved.
- A fast update on item A does not change any governed field of any item, even if newer approved revisions exist.
- A price change on an item not yet published does not create a public entry for that item.

### E10 — Public menu — Thin release: **Partial**

- FR-10.1 Served at `{slug}.menuly.co.in`; unknown or unpublished slug shows a neutral "menu not found" page; a retired slug redirects permanently to the current one (D-02). **[C]**
- FR-10.2 Landing with logo, cover, description, restaurant info and a clear path to categories. **[C]**
- FR-10.3 Category navigation; item list/grid per template; item detail with photo, name, price entries, description, ingredients, dietary labels, allergen state, portion info. **[C]**
- FR-10.4 Price entries shown as labelled amounts or "Price on request", with the tax display note. **[C]**
- FR-10.5 Opened through the restaurant's one QR or its address, the menu is for browsing, without a cart, add buttons or quantities, unless the restaurant has takeaway from home on (E20). It never orders for a table. Opened through a table's QR, it offers ordering at that table (E15). **[C]** D-121, D-148
- FR-10.6 No stock food images; AI-generated images only under D-99, shown without an AI label. **[C]** D-66, D-99. Items without an approved photo shown with a neutral graphic placeholder. **[C]** D-52
- FR-10.7 Footer: privacy notice (at `menuly.co.in/privacy/`, four languages), allergen disclaimer **[C]** (Menuly's own plain wording in the pilot, in the four languages (D-139), no compliance claim; counsel review before scaling, D-96); small "Powered by Menuly" mark linking to `menuly.co.in` **[C]** D-38.
- FR-10.8 Manual language selector (English, Kannada, Hindi, Tamil) and an offers section (FR-4.15), a search by dish name, a "Veg only" switch, and the dishes marked "Bestseller" or "Top pick" in the thin release **[C]** D-53, D-20, D-191, D-195. A dish shows stars only from real diners' ratings, and the restaurant's own rating is shown as "Google" **[C]** D-192. **Built in the designs:** the slides at the top show dishes with a photo, on offer first, then "Bestseller", then "Top pick", at most six, else the cover; a category shows the photo of its first dish that has one; "Veg only" leaves out egg dishes and dishes without a confirmed class (D-117); search looks in the name on screen and in the English one; the design without offers in its list has a "Today's offers" row. No text claims what Menuly does not measure, such as "Most ordered". **Later in Phase 1:** other filters, other featured sections, templates 3–5.
- FR-10.9 Indexable by default with a per-restaurant setting; paused or unpublished menus are never indexed. **[C]** D-34
- FR-10.10 A paused restaurant's QR and subdomain show a neutral paused page (no menu, no other restaurant, no error). **[C]** D-04
- FR-10.11 Rendering: single-page app reading the published snapshot, with a pre-rendered fallback page. **[C]** D-32
- **Built:** FR-10.1 to FR-10.11 for the two designs, except ordering at a table through its QR (FR-10.5), which comes with Ordering on the diner's phone; the first page and the language choice as in doc 03 §7.3. An address that no restaurant holds gets no certificate until the wildcard certificate is built (D-201), so the browser shows its own error there.

### E11 — QR — Thin release: **Yes**

- FR-11.1 One permanent QR per restaurant encoding `https://menuly.co.in/q/{code}`, which opens the online menu. **[C]** D-03
- FR-11.6 One permanent QR per table, with its own code; it opens the menu for that table. A removed table's code is never given to another table. **[C]** D-121, mechanism **[C]**
- FR-11.2 The redirect resolves the code to the restaurant's current menu URL and responds `302` with `Cache-Control: no-store`; it is logged as a QR open. **[C]**
- FR-11.3 QR identity survives slug, branding and template changes; codes are never reassigned. **[C]**
- FR-11.4 Downloads: PNG (high resolution) and SVG, from the restaurant dashboard (every role) and the restaurant's page in the admin dashboard. Printable poster PDF: **Later**. **[R]**
- FR-11.5 After trial expiry the same QR shows the neutral paused page **[C]** D-04; the QR identity is never broken or reassigned **[C]**.

### E12 — Analytics — Thin release: **Partial**

- FR-12.1 First pilot: restaurant-level QR opens and menu visits only, from the API log and the web-server access log. The day's sales of a restaurant (E17) are shown to that restaurant, not used as analytics. No dish, category or language views; no cross-restaurant or advertising profiles. Questions about language usage and dish-detail browsing are answered through interviews only. **[C]** D-23
- FR-12.2 Later Phase 1 metrics (unique visitors, most-viewed dishes/categories, language preferences) require legal review before any collection. Unique visitors are estimated with device-local first-visit flags; no identifier leaves the device. **[C]** D-23
- FR-12.3 Reporting time zone Asia/Kolkata; weeks Monday–Sunday. **[R]**
- FR-12.4 Restaurant-facing analytics dashboard: **Later**. Pilot reporting runs through weekly scorecards (doc 09).

### E13 — Subscription and service records — Thin release: **Partial**

- FR-13.1 Plans configured as data: a QR menu plan and a QR menu with ordering plan. Menuly can switch a feature on or off for one restaurant; only a Platform Owner changes a restaurant's subscription price. **[C]** D-138. Names, contents and prices are the founder's to decide; until then the subscription price is ₹1,000 per month, with no GST in Phase 1 (D-93). Trial length 30 days stored as data. **[C]** D-05
- FR-13.8 The server refuses a feature that is off. Switching ordering off never loses an open bill **[C]**. At a restaurant that takes orders the automatic pause comes at 5 in the morning, never during service, and staff can finish open bills. **[C]** D-04
- FR-13.2 Trial starts at the first successful publication; later publications do not restart it. **[C]**
- FR-13.3 Trial expiry **[C]** D-04: after the 30-day trial the public menu is paused (neutral paused page via the same QR), the dashboard becomes read-only, data and photos are preserved; a 30-day recovery period follows in which the restaurant can subscribe and reactivate without rebuilding; permanent deletion follows a separate retention and legal policy. No deletion is implemented (D-31). The pause is **automatic at day 30, always, with no extensions**; when the recovery period ends without a subscription the menu stays paused, restaurant users lose dashboard access (sessions revoked; login shows a paused notice), data is kept, export is offered on request (D-31), and a Menuly Admin can still reactivate, which restores access (D-04). A lapsed paid subscription gets a 7-day grace period with the menu live and notices to the owner, then the same pause. **[C]** D-04. The owner sees the trial end date in the dashboard.
- FR-13.4 Photography service records, their payment status and payment exceptions: **Later**, with the photography package. **[C]** D-22, D-182
- FR-13.5 Payments and subscription status recorded manually; gateway and recurring billing chosen after pricing and terms are set. **[C]** D-39. Setup/photography packages and reminders: **Later**.
- FR-13.6 Pilot terms: pilot restaurants get the standard free trial: ₹0 for 30 days from their first successful publication; at day 30 the menu pauses automatically unless a subscription is recorded (D-04). No separate pilot plan or pilot subscription. **[C]** D-93
- FR-13.7 `churned` is set only manually by a Menuly Admin, with a reason, when a restaurant leaves; it behaves like a paused restaurant after its recovery period (neutral paused page, no restaurant dashboard access, data kept); a Menuly Admin can reactivate. **[C]** D-31

### E14 — Platform operations — Thin release: **Yes**

- FR-14.1 Admin dashboard: restaurant list; queues for **menus waiting for the restaurant's approval**, dietary details waiting for confirmation, the log of changes on request; failed background jobs. **[C]**
- FR-14.2 Internal accounts with roles (Platform Owner, Menuly Admin, Photographer, Support) and mandatory 2FA. **[C]** D-41a
- FR-14.3 Internal users act within any restaurant; each access and action is audited. **[C]**
- FR-14.4 Audit log for important changes, viewable by internal users. **[C]**
- FR-14.5 Template, vocabulary and plan management (minimal in thin release: seeded data managed by migrations/CLI). **[R]**
- FR-14.6 Payment, subscription and trial status shown to internal users and the owner; reminders before trial end and during paid-lapse grace. **[C]** D-04, D-39

### E15 — Tables and ordering — **Phase 2** (Tables and ordering, Ordering on the diner's phone, Offline ordering)

- FR-15.1 The Owner, a Manager or the team sets up tables; each has a name or number and its own QR (FR-11.6). **[C]** D-121
- FR-15.2 **Table PIN:** browsing needs no PIN. A phone's first order at a table waits and the phone shows its own 4-digit PIN. The waiter reads it at the table and enters it for that table on their own phone; the order then goes to the kitchen, and the phone becomes the main phone. An order staff enter by hand opens the table without a PIN. **[C]** D-170. Making the bill stops new orders, and the paid bill closes the table and disconnects all phones. **[C]** D-171, D-172
- FR-15.3 A diner picks dishes, a price entry and a quantity, and sends the order. No account is needed. An unavailable or hidden dish cannot be ordered **[C]**. **[C]** D-121
- FR-15.4 Table orders go to the dashboard and the kitchen at once, or to staff first, per restaurant. With staff first, an unconfirmed order keeps sounding an alert and the diner sees "Waiting for staff". **[C]** D-122. The PIN confirms the first order in both cases; with staff first, staff confirm every later one, also the first order of a phone that joined. **[C]** D-170, D-171
- FR-15.5 A cooking request per item: ready-made choices in four languages plus free text of limited length. Free text reaches the kitchen as written. **[C]** D-125
- FR-15.6 Call waiter alerts staff or the Manager with the table number until someone taps "On my way". **[C]** D-124. Only a connected phone can call. **[C]** D-171
- FR-15.7 Staff enter orders taken by hand; they open the table and join its bill. **[C]** D-126, D-170. It connects no phone, so the first phone that orders there still needs a PIN. The order counts as confirmed and goes to the kitchen. **[C]** D-187
- FR-15.8 Cancelling an ordered item is possible only until the bill is made and always saves the name and the reason. Who may do it is a setting per restaurant: (a) Staff, Manager and Owner; (b) Manager and Owner only; (c) Staff until the kitchen starts cooking, then Manager and Owner only. The default is (c); it is set at onboarding and the Owner can change it later. **[C]** D-126. Someone with Counter access cancels like a Manager, under every setting (D-176), and every cancel asks for a second confirmation (D-173). **[C]** The kitchen has started cooking when it marks the item as being made; with printed tickets only, when the ticket was fetched by the printer **[C]**. A cancel asks for a reason (sold out, ordered by mistake, customer changed their mind, or other with a text), and a dish of a served order counts as cooked. **[C]** D-187
- FR-15.9 The price of a line is taken on the server when the order arrives and does not change later. A diner cannot order a dish with price on request; staff add it and type the price. An offer price counts while the offer is valid. **[C]** D-121
- FR-15.10 **Internet drops:** the order waits on the diner's phone or the staff tablet with "Not sent yet, you can also tell the staff". Within 5 minutes it sends by itself; after that it asks "Still want to send this order?". The restaurant keeps a printed menu. **[C]** D-127. It sends itself only while the page is open **[C]**.
- FR-15.11 Limits per phone and table protect against floods of orders and calls: 50 lines and 50 of one dish per order, 200 characters of a request, 10 orders in 5 minutes per connected phone, 60 orders, calls and answers a minute per internet address, one waiter call at a time per table and 100 tables per restaurant. **[C]** D-187
- FR-15.12 **Live orders:** every order appears on the dashboard at once with a sound: table, takeaway and home orders, and orders entered by hand. Each shows its type, table or customer name, items, cooking requests, status and payment. **[C]** D-146. The browser plays a sound only after one tap on the page, so the page says when the sound is off **[C]**. Everyone with the page open hears the sound, and the page keeps the screen on where the browser allows it. Served is one optional tap per order and can be undone; nothing depends on it. **[C]** D-187 Nothing else depends on Served, except that it takes the order off the kitchen screen (D-196).
- FR-15.13 **Takeaway at the table:** in the cart the diner marks the whole order or single items as takeaway and can split a quantity; staff can mark items too. Everything stays on the table's bill. **[C]** D-147. Staff can change the mark until the kitchen starts cooking the item **[C]**.
- FR-15.14 Staff enter a takeaway order from the counter or a phone call with a name and no table; the customer pays at the counter, without an advance. **[C]** D-152
- FR-15.15 Every order has a source and can hold an outside order number. **[C]** D-158
- FR-15.16 **Waiting for the PIN:** after 5 minutes the phone shows "Call the staff"; after 15 minutes the order is cancelled and never reaches the kitchen. **[C]** D-170. The live orders page shows that a phone waits at a table, with one sound per table, but never its PIN, so nobody can enter it without going to the table. After "Call the staff" the sound repeats until someone responds. **[C]** D-187. A phone has one waiting order at a time **[R]**. At most 4 phones wait at a table; a fifth sees "Please ask the staff to take your order", and staff clear all waiting phones of a table with one tap. After 5 wrong PINs in a row by one staff member at one table, that person waits 1 minute there. **[C]** D-187
- FR-15.17 **Other phones:** they need a Yes to "Allow this phone?" on the main phone, also when they were already waiting. A No drops the order; the phone may ask again after 1 minute. Without an answer in 30 seconds the phone shows a new PIN, with the 5 and 15 minutes counted again **[R]**. The main phone sees one question at a time, and a late Yes counts until the PIN is entered. **[C]** D-171, D-187
- FR-15.18 **Main phone:** staff choose any connected phone at any time; the main phone can hand over itself; when it is removed and nobody is chosen, the phone that joined next follows. Staff remove one phone or all at once. A removed phone's dishes stay on the bill until staff cancel them. **[C]** D-171
- FR-15.19 **Moving and joining tables:** staff move the open table with its orders and phones to a free table, or join tables into one bill. **[C]** D-175. After joining, the main phone of the table that stays is the main phone; the kitchen sees the new table **[R]**. Whoever may take orders may move and join **[R]**.

**AC**
- An order sent twice (double tap, retry after a lost connection) exists once.
- With setting (c), Staff without Counter access cannot cancel an item the kitchen has started, also by a direct API call; a Manager and Counter access can.
- A photo of a table's QR, used from outside, never reaches the kitchen: without the PIN entered or the main phone's Yes the order is cancelled after 15 minutes.
- A PIN works once, only for its own phone and table, and not after the main phone was asked, the order was cancelled or the bill was paid.
- Two waiters who enter two PINs at one table at the same moment get one main phone; the other phone is asked for on it.
- The next customers at a table see nothing of the earlier ones, and an earlier phone cannot order any more without a new PIN or Yes.
- A diner's phone can read and change only its own table's open visit, never an earlier visit or another table.
- The restaurant's one QR never orders for a table, and offers takeaway only where the restaurant has it on.
- With one order of three portions, one of them takeaway, the kitchen sees which one to pack and the bill has all three.
- An order reaches an open dashboard with a sound without reloading, and again after a lost connection.

### E16 — Kitchen — **Phase 2** (Kitchen screen, Kitchen printing) **[C]** D-128

- FR-16.1 The restaurant chooses a screen, printed tickets or both.
- FR-16.2 The screen shows new orders at once with table, time, items, price entry, quantity and requests, and marks them being made and ready **[C]**. The screen and the tickets clearly mark items to pack. **[C]** D-147
- FR-16.3 80 mm printers that fetch tickets from the server by themselves; one model at first.
- FR-16.4 The restaurant picks the kitchen's language. A typed request stays as the diner wrote it. Tickets in Indian scripts print as an image.
- FR-16.5 Staff see a warning when a printer or screen has stopped fetching. **[C]**
- **The kitchen screen** **[C]** D-196: orders stand oldest first by the time they reached the kitchen. A dish is started and marked ready, and each step can be undone while the order is on the screen. A cancelled dish stays until the kitchen presses Seen, or until 24 hours after its order was placed. An order leaves the screen when it is served, when its table closes, 30 minutes after its last dish was ready, or, for a counter or phone order, a day after it was placed. The live orders page warns when a screen used that day, or in the last 2 hours, has not asked for a minute while a dish that reached the kitchen in the last 2 hours is not ready.

**AC**
- After a lost connection the screen shows every order it missed.
- A ticket printed again is marked as a copy.

### E17 — Bills and payments — **Phase 2** (Bills and payments, Split bill, Bill corrections and refunds, Cash count, Printed bills, WhatsApp bills)

- FR-17.1 One bill per table by default. A restaurant can turn on a split, where each phone pays for what it ordered. **[C]** D-129. Staff put items entered by hand on one of the phones or on a separate part paid at the counter; each part is its own numbered bill.
- FR-17.2 Three bill types from the restaurant's tax type: regular GST, composition (a "Bill of Supply", no GST added) and not registered. The CA confirms the format before the first restaurant. **[C]** D-131, D-141
- FR-17.3 GST number, FSSAI number (required on every bill) and tax type are set at onboarding, and the tax rate after the CA confirms it. Ordering can be switched on only when the menu says whether prices include tax. No service charge. **[C]** D-131
- FR-17.4 Bill numbers run in order per restaurant, at most 16 characters, never repeated. An Owner, a Manager or someone with Counter access cancels a wrong bill with a reason; its number stays used, and the new bill gets the next number. After a restore from a backup, bills start a new series with its own letter. **[C]** D-131
- FR-17.5 The bill shows on the diner's screen in the chosen language, with tax words also in English, and a Download bill button. **[C]** D-131
- FR-17.6 Pay with UPI opens the payment app with the amount filled in. The counter still takes QR, card and cash. Staff mark the bill paid and how: they see the amount, tap Mark as paid, and confirm on a second screen with the amount and the way of paying. Menuly takes and checks no payment. **[C]** D-130, D-173
- FR-17.7 At a restaurant without coupons and offers, the diner at a table may give a phone number while ordering or at billing, with a clear agreement line naming Menuly and the restaurant; it is used only to send the bill and deleted 30 days after the bill. With coupons and offers, E22 applies. At the counter, staff may type in the customer's number to send the bill, by the same 30 days (D-178). Without a number the bill stays on screen. **[C]** D-132. The box appears once WhatsApp bills is built **[C]**.
- FR-17.8 The WhatsApp message holds a link and the total, never the item list. **[C]** D-133
- FR-17.9 Delivery app orders are uploaded, or typed in as a backup (E21). They stay apart from the restaurant's own bills, get no GST bill, and count in the sales of the day they were placed. **[C]** D-134
- FR-17.10 The day's sales: the restaurant's own bills by way of paying, and delivery orders per app, shown apart. **[C]**
- FR-17.11 An optional packing charge, one flat amount set by the restaurant at onboarding or later, charged at most once per bill and, with a split, once on each part that has takeaway. It applies to every kind of takeaway in Menuly. **[C]** D-153, D-189. The restaurant chooses **automatic** (added when the customer or staff mark takeaway; the customer sees it and confirms first) or **manual** (staff add it at billing; the customer's phone says nothing). It is its own line on the bill; whoever may edit the bill can remove it and add it back before the bill is made, and after that only by the correction of a wrong bill. In the manual setting a bill the customer makes with takeaway dishes waits until staff add or skip the charge. Takeaway from home always includes it. **[C]** D-189
- FR-17.12 **Printed bills:** staff can print any bill: table, split, takeaway, home and counter. Printing is optional. **[C]** D-159. Whoever may make bills may print them **[C]**.
- FR-17.13 Two ways to print: the browser's print window on the counter computer, to any printer installed on it; or a counter printer of the kitchen printer's type, which fetches the bill from the server. **[C]** D-159. The restaurant sets up a counter printer apart from its kitchen printer, and one printer can do both jobs **[C]**. Staff see a warning when it has stopped fetching **[C]**.
- FR-17.14 The paper holds the same details as the bill on screen, the GST and FSSAI numbers and the bill number included. It fits 80 mm paper and also prints on A4. The languages follow FR-17.5, and Indian scripts print clearly. **[C]** D-159. On a counter printer they print as an image, like kitchen tickets **[C]**. A bill no diner opened on a phone prints in the language staff pick **[C]**. A takeaway customer's name and phone number are not printed **[C]**.
- FR-17.15 Printing again shows "Duplicate" on the paper and keeps the bill number. A cancelled bill prints with "Cancelled". **[C]** D-159. The first press of Print counts as the first printing, in both ways, because the browser does not tell Menuly whether paper came out; after a paper jam or a closed print window the next one says "Duplicate" **[C]**. A cancelled bill printed again shows both words **[C]**.
- FR-17.16 **Generate bill:** the main phone, or with the split each phone for its own part, shows the dishes and the total; the customer adds a coupon if they have one and confirms. The bill is made, ordering stops (for that part, with the split) and the waiter gets an alert. Staff can also make the bill. **[C]** D-172. Orders still waiting for a PIN, a Yes or staff are shown first and settled or dropped before the bill is made **[R]**. The other phones of the table see the bill **[R]**.
- FR-17.17 **Undo paid:** Owner, Manager or Counter access, with a reason. The bill is unpaid again with the same number. **[C]** D-173. When the next customers already sit at the table, it shows in a list of unpaid bills, apart from the table; their visit, phones and bill are not touched **[R]**.
- FR-17.18 **Corrected bill:** editing a bill that is made cancels it and makes a corrected bill with the next number; both stay on record and name each other **[R]**. **[C]** D-174. A coupon or discount of the old bill moves to the corrected one **[R]**. When the old bill was paid, staff take or give back the difference and record it **[R]**.
- FR-17.19 **Refunds, discount, part payments:** a refund of a paid table bill, whole or in part **[R]**; a manual discount as an amount or a percentage **[R]**, before the bill is made, with a reason; payment in parts, such as cash and UPI, that add up to the total. **[C]** D-174. Refunds and discounts need Counter access. **[C]** D-176. The restaurant gives the money back itself; Menuly records it.
- FR-17.20 **Rounding off** has its own line on the bill. **[C]** D-174. To the nearest rupee, if the CA agrees **[R]**.
- FR-17.21 **Second confirmation** before a refund, cancelling a bill and cancelling a dish. **[C]** D-173
- FR-17.22 **Cash count at closing:** the page shows the cash expected from the bills, staff type what they counted, and the difference is saved with name and time. **[C]** D-175. It starts from the cash put in at opening, and a later undo or refund shows as a change after the count **[R]**. Owner, Manager and Counter access count **[R]**.
- FR-17.23 **Counter access** is a switch per staff member, turned on by the Owner or a Manager. Every edit saves name, time and reason and shows in the Owner's report. **[C]** D-176

**AC**
- A bill's content never changes after it is made; only its state does: paid, unpaid again, refunded, cancelled.
- Two staff billing at the same moment get two different numbers.
- The parts of a split add up to the table's total exactly.
- A cancelled item is not on the bill.
- Undo paid works while the next customers sit at the table, and changes nothing for them.
- Staff without Counter access cannot undo a payment, refund, discount or correct a bill, also by a direct API call.
- One tap never marks a bill paid, refunds, or cancels a bill or a dish.
- Parts of a payment that do not add up to the total are refused.
- The phone number of a customer who did not join is gone 30 days after the bill.
- Printing a bill twice, by either way or by two staff at the same moment, gives one paper without "Duplicate" and the same bill number on both.
- A long bill with Kannada, Hindi and Tamil dish names is readable on 80 mm paper and on A4, with nothing cut off.

### E18 — Subscription plans
See FR-13.1 and FR-13.8.

### E19 — Phone login for restaurants — **Phase 2** (Phone login) **[C]** D-135, D-136

- FR-19.1 Owners, Managers and Staff sign in with a phone number and a code on WhatsApp.
- FR-19.2 The backup at launch is a code by email. The Menuly team helps anyone without an email. SMS comes later.
- FR-19.3 An optional second step is a 6-digit PIN the user sets.
- FR-19.4 A code lasts 10 minutes. 5 wrong codes or PINs lock the login for 15 minutes. At most 5 codes are sent to one number in an hour. The Menuly team resets a forgotten PIN, or gives a one-time code, after calling the person back on their registered number.
- FR-19.5 Restaurant invitations go to a phone number. The inviter gets a link to share themselves; only the invited number can sign in with it.
- FR-19.6 The Menuly team keeps email, password and the required two-step login.

**AC**
- A code works once and only for the number it was sent to.
- The answer does not reveal whether a number has an account.
- An invitation can be accepted only from the invited number.

### E20 — Takeaway from home — **Phase 2** (Takeaway from home) **[C]** D-148 to D-151

- FR-20.1 On the online menu a customer orders for pickup without a table. The restaurant can switch this off, or pause it when busy. The Owner and Managers switch it; Staff can pause it too **[C]**.
- FR-20.2 A name and phone number are required, without a code; what they are for stands beside the box (D-132).
- FR-20.3 Pickup "as soon as possible", or a time that day during opening hours. The restaurant's opening hours are a new setting **[C]**; outside them the page takes no order **[C]**.
- FR-20.4 **Advance:** the restaurant's percentage, 30% to start, of the total with tax and packing charge **[C]**. The page shows the amount, a Pay with UPI button and the UPI ID to copy, and asks for the UPI reference number. The order is sent with it. Dishes and prices are fixed when the customer goes to pay **[C]**.
- FR-20.5 Before payment the page shows the refund rule. Where the kitchen has only printed tickets, it says plainly that an "as soon as possible" order can no longer be cancelled with a refund once its ticket is printed, which can be moments after staff accept.
- FR-20.6 The alert sounds until staff answer. Staff check that the money arrived and accept in one step, with the pickup time or a new one, reject, or mark "Payment not found". A reference number the restaurant has already seen shows a warning. Nothing reaches the kitchen before staff accept, whatever the setting in FR-15.4.
- FR-20.7 **Changed time:** the order goes to the kitchen only after the customer agrees on the page or staff record their yes from a call. After 10 minutes without an answer staff are alerted to call; if they cannot reach the customer they can cancel. A refusal and this cancellation bring a full refund.
- FR-20.8 A later order waits on the dashboard and goes to the kitchen the restaurant's chosen number of minutes before pickup; staff can send it sooner.
- FR-20.9 At closing time an unanswered order is rejected automatically, the customer is told on the page, and the refund is listed. An order still waiting for the customer's answer about a new time ends the same way **[C]**.
- FR-20.10 **Refunds:** due when the restaurant rejects or cancels, or the customer cancels before cooking starts, which is when the kitchen starts the first dish **[C]**; not after that, and not when the customer never comes. The restaurant sends them itself by UPI. The dashboard lists refunds due, with amount, phone number and UPI reference **[C]**, until an Owner, a Manager or someone with Counter access marks them done, with a second confirmation; the name and time are saved. D-173, D-176. If staff never checked the money (an early cancellation, or closing time), the list says "payment not checked", and an Owner, a Manager or someone with Counter access can close the entry as "Payment not found", with name and time **[R]**.
- FR-20.11 The customer follows the order's status on the page and pays the rest at pickup. The bill shows the advance; its form follows the CA's advice (D-141).
- FR-20.12 Staff mark an order nobody collects "Not collected"; the advance is kept.
- FR-20.13 The advance is stored so that a payment gateway can confirm it later without a rebuild. D-155

**AC**
- No order from home reaches the kitchen before staff accepted it, by any setting, retry or direct API call.
- The order's page opens only with its private key and shows no other order.
- A cancellation by the customer and the start of cooking at the same moment end in one clear result.
- A second order with the same reference number shows the warning.
- The name and phone number are gone 30 days after the bill or the end of the order (cancelled, rejected, "Payment not found" or "Not collected").

### E21 — Delivery app orders — **Phase 2** (Delivery orders) **[C]** D-134, D-154

- FR-21.1 The restaurant uploads a report (Excel, CSV or PDF) or screenshots from Swiggy, Zomato or Zaaroz. More apps can be added.
- FR-21.2 Excel and CSV are read directly. PDFs and screenshots are read by Sarvam AI, with a daily page limit of their own: 20 pages a day per restaurant. **[C]** D-154. A screenshot is one page **[C]**.
- FR-21.3 Staff check and correct the list before saving; doubtful fields are highlighted. A row without an order number, date or amount cannot be saved until it is filled in **[C]**.
- FR-21.4 Orders already saved are skipped by app and order number. If the amount or status now differs, the page shows it and staff choose whether to update it, so that an order cancelled later does not stay a sale **[C]**.
- FR-21.5 Orders count in the India-time day they were placed. Cancelled orders do not count. They bring no alert and never reach the kitchen.
- FR-21.6 By hand, as a backup: one order with its order number **[C]**, or one total per app and day. An upload replaces that day's typed total for that app. The page shows the typed total beside the uploaded one before saving, because an incomplete upload would make the day too low **[C]**. A day with saved orders of an app takes no typed total for it **[C]**.
- FR-21.7 Customer names, phone numbers and addresses are never saved, also not in the reader's raw answer **[C]**. The page asks for screenshots without them **[C]**. The file is deleted once the orders are saved; a file whose list is never saved is deleted after 1 day **[C]**.

**AC**
- The same file uploaded twice changes nothing the second time.
- A day with a typed total and then an upload counts only the upload.
- After saving, the file cannot be found in storage, older versions included.
- A spreadsheet's formulas and macros are never run.

### E22 — Coupons, saved spend and offers — **Phase 2** (Coupons and saved spend, WhatsApp offers) **[C]** D-177 to D-179

- FR-22.1 The restaurant switches coupons and offers on at onboarding or later. While they are off, nobody is asked to join. One switch covers both **[R]**.
- FR-22.2 When the menu opens through a table's QR, the page asks for a WhatsApp number to earn coupons, with a Skip button. The menu always works without it. A clear line beside the box names Menuly and the restaurant and says that the number is for the bill, coupons and offers; there is no tick box. The question is not repeated on the same phone during a visit **[R]**.
- FR-22.3 A number joins when its first bill is paid, so a number typed by a stranger or from outside gets no offers **[R]**. A number that never gets a paid bill is deleted when the visit ends **[R]**.
- FR-22.4 **Saved spend:** the paid total after discounts **[R]** of each table bill adds to the number's spend at that restaurant only. At the target a one-time code goes to WhatsApp and the count restarts at zero. A shared bill counts for the number of the main phone at that moment, also after a change of the main phone; it is shown before the bill is confirmed, when it can be changed. With the split, each part counts for its own number.
- FR-22.5 Undo paid, a cancelled bill or a refund takes the spend back; a refund of a part takes back that part **[R]**. An unused coupon from it stops working. If it was used, the discount stays and the missing spend is subtracted from the next count.
- FR-22.6 The Owner, a Manager or someone with Counter access sets the target, the amount or percentage, the minimum bill, the end date and the number of coupons, and adds or removes coupons. The terms of a coupon already sent do not change **[R]**.
- FR-22.7 One coupon per bill, checked again when the bill is made. A coupon of a bill that is cancelled without a corrected one can be used again **[R]**. Coupons work only on table bills.
- FR-22.8 **Offers:** the restaurant sends joined customers news of an offer, a discount, a new dish or an event. It fills in a text form that Meta has approved, sees how many people get it and how many messages are left this month, and confirms **[R]**. Whoever may set coupons may send offers **[R]**.
- FR-22.9 Each plan has a number of offer messages a month. At the limit offers stop until the next month; earned coupons are still sent, and count.
- FR-22.10 Every offer message has an easy way to stop: a link that names the restaurant, because one Menuly number may write for many restaurants **[R]**. Stopping ends coupons and offers messages; leaving also deletes the number and the spend **[R]**.
- FR-22.11 A joined customer's number is kept until they ask to leave or have not visited for 12 months.

**AC**
- The menu, ordering and the bill work the same after Skip.
- The same coupon used on two bills at the same moment works once.
- Spend and coupons of one restaurant never show at another.
- After stopping, no offer reaches the number, also from a send that has already started.
- A number from takeaway from home or from the counter never gets an offer.
- Numbers never show in a list to the restaurant's staff **[R]**.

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
Minimal customer data (D-23): at a table the only personal detail is an optional phone number; takeaway from home needs a name and phone number, and takeaway entered by staff a name, with an optional number for the bill. A customer who joined for coupons is kept, with the spend at that restaurant, until they leave or have not visited for 12 months (D-178). All other details are deleted 30 days after the bill or the end of the order (cancelled, rejected, "Payment not found" or "Not collected") (D-132; the names **[C]**). No detail of a delivery app's customer is saved (D-154). Short advice on consent and on keeping phone numbers comes before the first restaurant (D-141); full legal review before Menuly scales beyond the 5–10 restaurant pilot, not before the pilot launch (D-71); no compliance claims based on technical controls alone.

### 6.7 Observability **[C]**
As in doc 09: event IDs, server timestamps, restaurant IDs, actor and role, source app, release version; alerts tested before launch.

### 6.8 Support **[C]** D-67
Monday–Saturday, 9 AM–9 PM IST; designated primary support contact; founder as technical escalation owner; out-of-hours emergency contact is the founder by phone, tested before launch. **[C]** D-47. When orders or bills stop outside support hours, the restaurant calls the founder and works by hand until it is fixed. **[C]** D-67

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
