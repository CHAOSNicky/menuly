# 02 — Product Requirements Document (Phase 1)

**Product:** Menuly (domain `menuly.co.in`; customer-facing brand Menuly; no registered company for now, D-33)
**Phase:** 1 (built thin release first, D-29)
Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Legend:** **[C]** confirmed · **[R]** technical recommendation (implementation detail, not a founder decision). Legal work is deferred until scaling (D-96); gates are in doc 07 §2.
**Build marker:** each epic shows **Thin release: Yes / Partial / Later**. "Later" means still in Phase 1, built after the pilot validates the core workflow. Nothing is removed from Phase 1 (D-29).

Requirements are numbered `FR-<epic>.<n>`. Acceptance criteria (AC) are written so they can become automated tests.

---

## 1. Problem, goals and non-goals

### 1.1 Problem
Restaurant customers in Bengaluru often cannot tell what a dish looks like or contains, menus are frequently printed in one language, and printed menus go stale when prices or availability change. Owners lack the time and skills to produce good photographs, accurate descriptions and translations.

### 1.2 Goals (Phase 1)
1. Give each pilot restaurant a branded, mobile-friendly, four-language digital menu reachable via one permanent QR. **[C]**
2. Make menu content trustworthy: real or faithful photos, content approved by the Owner or a Manager, verified dietary/allergen information, nothing unapproved or unpublished shown publicly. **[C]**
3. Let authorized restaurant users maintain prices and availability themselves without waiting for the team. **[C]**
4. Give the internal team an operational system for onboarding, photography, content preparation, approvals and publishing. **[C]**
5. Measure the pilot accurately (docs 08 and 09). **[C]**

### 1.3 Non-goals (Phase 1)
**[C]** no automatic AI image enhancement, no automatic background replacement, no in-app AI image generation (images made with an outside tool are allowed under D-99), no customization builder (sugar/ice/topping/filling/size/spice selection), no customer-side size selection, no multi-branch management, no table-specific QR codes, no online ordering, no cart/checkout, no online payment for food, no POS integration, no native customer app, no loyalty/CRM, no marketing automation, no AR/3D, no voice/chat assistant, no complex enterprise analytics.

### 1.4 Phase 2 candidates (not commitments)
In-app AI image generation from the dish details; AI image enhancement with human approval; background replacement within integrity rules; multi-branch accounts; customization options; table-specific QR codes; custom domains; advanced analytics; AI menu assistant; more templates and branding controls; more content-operations automation; a CDN, a managed database or staging if the pilot needs them (doc 10 §8).

## 2. Pilot success metrics
Accepted pilot criteria, targets and review rules are in [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md) **[C]** (D-65). Measurement is specified in [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md).

## 3. Personas

| Persona | Description | Primary needs |
|---|---|---|
| **Platform Owner (super admin)** | Founder; technical escalation owner | Full control, visibility into all restaurants and operations |
| **Internal team member** | Onboarding, content, photography, support, publishing | Clear work queues, fast editing tools, approval and publish tracking |
| **Pilot Operations Owner** | Founder's nominee; runs weekly reporting | Reliable weekly CSVs, scorecards, completeness checks |
| **Restaurant owner** | Owns one outlet; often mobile-only, busy | Quick price/availability updates, simple approvals, confidence in content |
| **Restaurant manager** | Holds the same access as the owner | Everything the owner does, including approvals and managing members |
| **Restaurant staff** | Delegated users | Mark items sold out and update prices |
| **Photographer / Support (internal)** | Narrow internal roles (D-41a) | Assigned photography jobs; restaurant-requested price and availability updates |
| **Customer** | Anonymous, on a phone, possibly weak signal | Fast load, clear photos, dietary clarity, own language (English, Kannada, Hindi or Tamil) |

## 4. Content governance model (cross-cutting)

### 4.1 Three classes of data

| Class | Fields | Who changes | Goes public | Status |
|---|---|---|---|---|
| **Fast-update fields** | Price entries (incl. "price on request"), availability | Owner, Manager and Staff (D-41); internal team (Menuly Admin, Support) on their behalf | Immediately through the fast-update workflow, applied only to items already in the published baseline (target ≤ 60 s) | **[C]** D-10, D-63 |
| **Governed content** | Item name, description, ingredients, dietary/allergen information, portion information, photographs, translations, branding (logo, cover, colours, font, template) | Drafted by team or restaurant users | Only after approval **and** an explicit publish by an authorized internal team member. Translations in languages the restaurant did not select are approved by Menuly (D-51) | **[C]** D-10, D-11, D-13, D-51 |
| **Other fields** | See §4.2 | — | — | **[C]** D-44 |

### 4.2 Classification of the remaining fields **[C]** D-44

D-44 (field ownership) is confirmed: the platform defines the fields and validation; restaurant users edit content within their permissions; publishing status, translation approval and audit metadata are Menuly-managed. The classification below was confirmed by the founder on 2026-12-10. Offer prices (D-20) are governed content.

| Field | Class | Reason |
|---|---|---|
| Unavailable display mode (hide vs show as unavailable) | Fast update | Part of availability behaviour; never reveals unpublished content |
| Visibility (hide/show an item or a category) | Fast update for items and categories already in the published baseline (D-106) | Hiding only removes content; showing only reveals already-published content |
| Tax display (inclusive / exclusive / not specified) | Fast update | Affects how prices read; changes rarely |
| Category names, category order, item order, moving items between categories | Basic: no Owner or Manager approval, goes public at next internal publish | Structural; low risk |
| Featured sections and their items | Basic | Presentation choice |
| Contact details, address, social links | Basic | Factual business info the owner controls |
| Restaurant description | Governed | It is a description; treated like item descriptions |
| Offers (offer price, validity dates; D-20) | Governed | Changes what the customer is told they pay; needs Owner or Manager approval |
| Creating a new item or category | Basic structure; a new item becomes public only at a full publish once its governed content is approved | Prevents half-prepared items going live |

### 4.3 Approval rules **[C]**
- The Owner, a Manager or the internal team prepares governed changes as drafts; drafts go to the Owner or a Manager for approval; Staff do not edit governed content (D-41).
- When an **Owner or Manager** edits governed content, they choose **"Save Changes & Approve"** (approves that exact version) or **"Save as Draft"** (D-11).
- Each approval records: approver identity, timestamp, the exact approved version (revision ID + content hash), channel, and audit history.
- **External approvals** (e.g. WhatsApp) may be recorded by authorized internal employees with evidence. The Owner or Manager who approved is recorded as approver; the employee is recorded as recorder and is never the approver, nor an editor of the revision (D-12, D-110). A Platform Owner or Menuly Admin may also approve on the restaurant's behalf, dietary and allergen data included, only with evidence of the restaurant's agreement (who agreed, how, when) and recorded as approver (D-101).
- Translations: during onboarding the Owner or a Manager selects the languages the restaurant will review and approve; the Menuly team approves the remaining languages; status is per language and changes to the selection are audited (D-51, D-64). English is canonical; an English change marks affected translations outdated until re-approved (D-17).

### 4.4 Publishing rules **[C]**
- Approval never publishes. An authorized internal team member publishes explicitly, only after approval by the Owner or a Manager or on their behalf with evidence, except that a Platform Owner's own edit is approved by the Platform Owner in the same save, with no separate approval, and carries evidence of the restaurant's agreement only when it sets or changes dietary or allergen data (D-13, D-41, D-101, D-109).
- A publication includes all currently approved content together and excludes content awaiting Owner, Manager or Menuly approval; changes are reviewed before publishing; the live menu stays unchanged until the new publication succeeds (D-42).
- Every publication creates an immutable, versioned snapshot; the public menu reads only the latest one; earlier snapshots are retained for rollback (D-62).
- Drafts and approved-but-unpublished content never appear publicly, including through the fast-update workflow (D-62, D-63).

## 5. Functional requirements by epic

### E1 — Identity and access — Thin release: **Yes**

- FR-1.1 Email/password authentication for internal and restaurant users; the only login method in Phase 1 (phone OTP revisited after the pilot). **[C]** D-36. Argon2id hashing. **[R]**
- FR-1.2 Server-side sessions; session token in `__Host-` prefixed, `Secure`, `HttpOnly`, host-only cookies. Separate cookies and session scopes for `app.menuly.co.in` and `admin.menuly.co.in`; no cookie is ever scoped to `.menuly.co.in`. **[C]** D-01
- FR-1.3 Password reset by emailed single-use link (60 min expiry). **[C]** D-100
- FR-1.4 Invitation flow: internal team invites owner; the Owner or a Manager invites Managers and Staff; single-use link (7-day expiry, **[C]** D-100) → set password. **[C]** D-06
- FR-1.5 Login throttling per account and per IP (limits **[C]** D-100); generic error messages. **[C]**
- FR-1.6 Authorization by permission capabilities. Roles are named permission sets stored as data; code checks capabilities only. **[C]** D-07, D-41, D-41a. Restaurant roles: Owner and Manager — the same full restaurant access, incl. pricing, members, approval of all governed content (dietary and allergen data included) and publishing approval; a Manager cannot remove, demote or replace the Owner (ownership changes only by a Menuly Admin or a Platform Owner, with evidence, D-101); Staff — availability (and the unavailable display rule) and prices, cannot publish, approve or edit governed content. Internal roles: Platform Owner; Menuly Admin — restaurant setup, content and translation review, publication only after approval (Owner, Manager, or the Menuly team on their behalf with evidence, D-101), approval on behalf of a restaurant with evidence, member management, every fast update, pause and reactivation; Photographer — assigned photography jobs and uploads only; Support — read all restaurants, update prices and availability on a restaurant's request.
- FR-1.7 All internal users can access all restaurants; the backend supports restricting internal users to assigned restaurants later without code changes to endpoints. **[C]** D-08
- FR-1.8 Mandatory TOTP 2FA for all internal users at every login; 10 single-use recovery codes (shown once, stored hashed); recovery by Platform Owner after identity verification, with session revocation and audit. **[C]** D-09. At least two Platform Owners with MFA; offline emergency recovery codes; audited administrative recovery procedure; super-admin credentials never shared. **[C]** D-50
- FR-1.9 Every protected action authorized server-side. **[C]**
- FR-1.10 Google login and public self-registration are out of the thin release. **[C]**
- FR-1.11 Both dashboards (restaurant and admin) are available in English, Kannada, Hindi and Tamil before the pilot; the user chooses the UI language. Every email exists in the same four languages. Claude writes the text, and a native speaker checks it before launch. **[C]** D-28, D-103, D-104
- FR-1.12 Every restaurant user (Owner, Manager, Staff) can enrol an optional authenticator-app second factor (TOTP, RFC 6238) with 10 single-use recovery codes, using the same implementation as FR-1.8; once enrolled it is required at every login of that user. Recovery by a Platform Owner after identity verification, with session revocation and audit **[R]**. **[C]** D-36

**AC**
- A user without access to restaurant X receives 404 for any `/api/restaurants/X/...` endpoint.
- A Staff user cannot invoke a capability their role lacks, even via direct API calls.
- An internal user without enrolled TOTP cannot reach any admin endpoint except enrollment.
- A restaurant user with an enrolled TOTP factor cannot reach any restaurant endpoint until the second factor is verified in that session.
- A restaurant user of a restaurant whose recovery period has ended, or that is churned, cannot start or keep a dashboard session (D-04, D-31).
- An `admin.menuly.co.in` session cookie is never sent to `app.menuly.co.in` or to any restaurant subdomain.

### E2 — Restaurant accounts and onboarding — Thin release: **Yes**

- FR-2.1 Internal team creates a restaurant (name, slug, contact, `kind`) and invites the owner. **[C]** D-06
- FR-2.2 Slug **[C]** D-02: created and changed only by Menuly Admin; lowercase letters, digits and hyphens; unique; checked against the reserved list; a changed slug permanently redirects the old URL to the new one; old slugs are never reused, even after closure; 3–40 characters, no leading, trailing or consecutive hyphens.
- FR-2.3 Restaurant `kind`: `pilot`, `test`, `demo`, `internal`; only `pilot` counts in pilot metrics. **[C]** D-70
- FR-2.4 Restaurant status: `onboarding`, `active`, `paused`, `churned`. A paused restaurant's QR shows a neutral paused page and its dashboard is read-only; data and photos are kept. After the 30-day recovery period, restaurant users have no dashboard access until a Menuly Admin reactivates the restaurant. **[C]** D-04.
- FR-2.5 One outlet per account. **[C]**
- FR-2.6 Onboarding checklist UI: **Later** (onboarding milestones are tracked from events and the roster sheet in the pilot, doc 09).

**AC**
- Reserved or duplicate slug fails with a field-level error.
- A restaurant without a successful publication shows the neutral "menu not found" page.

### E3 — Profile, branding and templates — Thin release: **Partial** (two templates)

- FR-3.1 Branding (logo, cover, colours, font from a catalog, template) is **governed**: changes are drafts until Owner or Manager approval and internal publish. **[C]** D-10
- FR-3.2 Profile fields: restaurant description is governed (Owner or Manager approval); contacts, address and social links go public at the next internal publish without Owner or Manager approval. **[C]** D-44
- FR-3.3 Templates: 3–5 in Phase 1, designs supplied by the founder's team; **two** built before the pilot (thin release), the rest after. **[C]** D-37. Each template is code with a validated configuration schema.
- FR-3.4 Colour safety: contrast computed; text colour adjusted or combination rejected below WCAG 2.1 AA. **[R]**
- FR-3.5 Each template's Latin font is paired with tested Kannada, Devanagari and Tamil fonts **[C]** D-37; both thin-release templates support all four scripts (D-53).
- FR-3.6 Logo/cover uploads: JPEG, PNG, WebP, HEIC; no SVG. **[R]**
- FR-3.7 Branding or template changes never change the QR. **[C]**

### E4 — Menu management — Thin release: **Yes**

- FR-4.1 One menu per restaurant; categories cover sections such as breakfast or beverages. **[C]** D-15
- FR-4.2 Category CRUD with sort order and visibility.
- FR-4.3 Item fields: name (required), category (required), price entries (required unless "price on request"), description, ingredients, dietary classification, allergen state, portion information, primary photo, availability, display status. **[C]** Language variants (Kannada, Hindi, Tamil) per E8, in the thin release (D-53).
- FR-4.4 **Price entries** **[C]** D-14, D-43: each item has 1–6 entries, each with a label and an amount in paise, or `price_on_request`. Labels come from the standard list (Half, Full, Regular, Large, Plate, Single, Double) or are restaurant-defined free text, and are shown as chosen. Every entry needs a valid price: an amount above ₹0. A single entry may be unlabelled (a plain price); with 2–6 entries every entry has a label. Entries are display-only and never selectable. An amount is at most ₹10,00,000 (a typing guard), and a custom label cannot repeat another label on the same item, standard or custom.
- FR-4.5 Restaurant tax display setting: `inclusive`, `exclusive`, `not_specified`, shown as a note on the public menu. **[C]** D-14
- FR-4.6 Dietary classification: veg, non-veg or egg, shown with shape + colour + text. "Jain-friendly" and "Vegan" are extra attributes set only when the restaurant confirms them (Owner or Manager approval). **[C]** D-16
- FR-4.7 Allergens from a centrally maintained, reviewed list — the FSSAI labelling groups: cereals containing gluten, crustaceans, milk, eggs, fish, peanuts, tree nuts, soybeans, sulphites (≥ 10 mg/kg); counsel's check of the list against current regulations is deferred until Menuly scales beyond the pilot (D-96) — with three states **[C]** D-16:
  - `contains` — one or more tracked allergens selected;
  - `none_confirmed` — restaurant explicitly confirms none of the tracked allergens;
  - `not_provided` — information not provided or not confirmed (the default).
  `not_provided` is shown as "Allergen information not provided — please ask staff" and is never shown as "no allergens".
- FR-4.8 Each governed field records provenance (`team_entered`, `restaurant_provided`, later `ai_extracted`) and approval. **[C]**
- FR-4.9 Availability `available` / `unavailable`; unavailable display rule `hide` / `show_as_unavailable` with restaurant default. **[C]** The display rule is a fast-update field (D-44).
- FR-4.10 Visibility `visible` / `hidden`. **[C]**
- FR-4.11 Mobile-first quick availability screen. **[R]**
- FR-4.12 Optimistic concurrency: stale saves return a conflict, never overwrite silently. **[R]**
- FR-4.13 Archive (soft delete); archived items are never published. Archiving leaves the item out of the review requests sent with it ([doc 04 §5.3](04-domain-model.md#53-review-request)).
- FR-4.14 Taste tags for filters from a platform-maintained vocabulary, translated once: **Later**, with filters. **[C]** D-19
- FR-4.15 **Offers (thin release):** an item or combo can carry a display-only offer showing the original price and the offer price, with optional validity dates; an expired offer is hidden automatically; offer prices are governed (Owner or Manager approval, then internal publish); no ordering or selection. An item has at most one offer per price entry, keyed by the entry's ID: an offer price above ₹0 and below the entry's price, and optional start and end times (end after start, set in India time); an item priced on request has none. The offer is part of the revision's content and hash and is approved with it. **[C]** D-20. Mechanism **[R]**: the worker renders a new public snapshot from the current baseline when an offer starts or ends.

**AC**
- Changing an item's price entries changes the public menu within the propagation target only if the item is in the published baseline; otherwise the change waits for the next publish.
- An item with allergen state `not_provided` never renders an empty allergen list or "none".
- No UI element allows a customer to choose a price entry.

### E5 — Menu import (AI-assisted extraction) — Thin release: **Later**
Requirements: uploads become draft imports; verbatim source values kept; human review; apply creates unverified items; nothing auto-publishes. **[C]** Built after pilot validation (D-29). The thin release uses manual entry, which also establishes the data-entry baseline (doc 08 ME-3).

### E6 — Content workflow (revisions, review requests, approvals) — Thin release: **Yes**

- FR-6.1 Governed item content is stored as revisions; an item points separately to its **approved** revision and its **published** revision. **[R]**
- FR-6.2 Revision states: `draft` → `internal_review` (optional) → `awaiting_approval` → `approved` | `changes_requested`; plus `superseded`, `discarded`. A revision with changes requested stays as it was submitted and is never edited: the next save makes a new revision and discards it. A team member withdraws any open revision, and the restaurant withdraws a draft or a revision with changes requested, to `discarded`; neither while the revision is a pending target of a sent review request. A save on a revision in internal review or awaiting approval is refused. There is no `published` state; publication is recorded on the publication itself. **[R]**
- FR-6.3 The Owner and Manager editing UI offers "Save Changes & Approve" and "Save as Draft". **[C]** D-11
- FR-6.4 Review requests batch targets (item revisions, photo versions, branding revisions, or the translations of one language) for one Owner or Manager session; the Owner or Manager approves all, approves individually, or requests changes with a comment. A request of translations holds one language only, is sent from the translation sheet, and the restaurant comments without editing the text (D-113). **[C]** approval and translations, **[R]** batching
- FR-6.5 Approval record: approver, recorder (only for an external approval), capacity and channel, evidence, approval time, recorded time, approved revision ID and content hash. Capacity and channel pair as: `restaurant_approver` with `in_app_save_and_approve`, `in_app_review` or `external_recorded`; `menuly_on_behalf` (Platform Owner or Menuly Admin on the restaurant's behalf) with `internal_on_behalf`; `platform_owner_own_edit` with `in_app_save_and_approve`; for a translation in a language Menuly approves, `menuly_language_approver` with `in_app_review`. Evidence is text (method WhatsApp, phone, in person or email; who agreed, an active Owner or Manager; when; a note of 1 to 2,000 characters) and is required for `external_recorded` and `internal_on_behalf`, and for a Platform Owner's own edit that sets or changes dietary or allergen data. An external approval is refused for dietary and allergen changes and for a recorder who edited the revision; an on-behalf approver is never an editor of the revision. For an external approval the approver is who agreed and the approval time is the time of agreement; otherwise it is the recording time. **[C]** D-11, D-12, D-101, D-108, D-109, D-110
- FR-6.6 External approvals are recorded only by Platform Owners and Menuly Admins (D-12, D-41a); the recorder can never be stored as approver.
- FR-6.7 Changes requested keep the revision as submitted, with the comment, and notify its editors other than the person who decided. The next save makes a new revision from the saved content, based on the one with changes requested, with its editors plus the saver; the earlier revision becomes `discarded`. **[R]**
- FR-6.8 The Owner and every Manager of the restaurant are notified by email when a review request is waiting; WhatsApp/SMS reconsidered after the pilot. **[C]** D-35
- FR-6.9 A revision that sets or changes the dietary class, the Jain-friendly or Vegan attributes, the allergen state or allergen codes is approved by an Owner or Manager, or by the Platform Owner or Menuly Admin on their behalf with evidence of the restaurant's agreement; a Platform Owner's own edit of that data is approved by the Platform Owner with the same evidence. An approval without that evidence is refused. **[C]** D-12, D-16, D-101, D-109

**AC**
- Approving a revision changes nothing on the public menu until an internal user publishes.
- An external approval without evidence, or with the recorder as approver, is rejected.
- An approval on behalf of the restaurant, by the Platform Owner or a Menuly Admin, of a revision that sets or changes dietary or allergen data is refused without evidence of the restaurant's agreement. **[C]** D-101
- Editing an approved revision creates a new draft; the approval does not carry over.

### E7 — Photography and media operations — Thin release: **Yes** **[C]** D-66

- FR-7.1 Photography jobs with intake `restaurant_supplied`, `on_site` or `ai_generated`; all supported in the pilot. `ai_generated` is only for an item without an original photo (FR-7.15). **[C]** D-66, D-99
- FR-7.2 On-site jobs: schedule, location notes, assigned photographer, status.
- FR-7.3 Per-item photo tasks: `awaiting_source` → `received` → `editing` → `preview_ready` → `client_review` → `approved` | `changes_requested` (→ `editing`); `cancelled`.
- FR-7.4 Each edit round is a photo version (source asset + edited asset + notes + integrity checklist). All versions retained.
- FR-7.5 Originals and edited masters stored privately; never served publicly. **[C]**
- FR-7.6 Approved photo derivatives (WebP + JPEG, several widths) are generated into private storage at approval and copied to public delivery **only when included in a publication**. **[R]** (implements D-62)
- FR-7.7 One primary photo per item. **[C]**
- FR-7.8 Image-integrity checklist recorded on every version. Original photos: actual dish; no added/removed ingredients; no enlarged portions; no material change in appearance. AI-generated images: matches the dish description; no ingredient the dish does not contain; closely resembles the actual dish. **[C]** D-66, D-99
- FR-7.9 Upload validation: size limit at upload, magic-byte sniff, full decode with pixel limit, metadata stripped on derivatives, HEIC accepted. **[C]**
- FR-7.10 **[C]** D-22: in the pilot there is **no written photography agreement** and **no usage-rights record for Menuly-shot photos** (both before scaling or when needed, D-96). Payment status is recorded; photos may be uploaded and reviewed before payment but are not published until the payment requirement is met; any exception needs explicit founder approval and an audit record. Restaurant ownership after payment is **business intent only**. Restaurant-supplied photos need the restaurant's recorded rights confirmation with evidence (e.g. accepted onboarding terms); no payment gate unless editing is a paid service. **[C]** D-22
- FR-7.11 Previews in the restaurant dashboard plus expiring signed preview links; approval only in the dashboard or through the D-12 external-approval process. **[C]** D-21
- FR-7.12 Items may go live without a photo using a neutral graphic placeholder, or with an approved AI-generated image; never a stock image. **[C]** D-52, D-99
- FR-7.13 Derivatives are WebP with JPEG fallback; AVIF only by a later founder decision after benchmarks. **[C]** D-30
- FR-7.14 Photography jobs, review requests and restaurants carry an assignee; queues filter by assignee. **[C]** D-40
- FR-7.15 AI-generated images: allowed only for an item without an original photo; the team creates the image with an outside tool from the dish's details (name, description, ingredients and, where available, the restaurant's description of how it looks) and uploads it with the source `ai_generated`; it follows the same review, Owner or Manager approval and publishing workflow; an original photo can replace it at any time. In-app generation is phase 2. **[C]** D-99
- FR-7.16 Every photo version carries a source: `restaurant_original` ("Original (restaurant)"), `menuly_original` ("Original (Menuly photo)") or `ai_generated` ("AI-generated"); the label is shown in both dashboards and never on the public menu. **[C]** D-99
- FR-7.17 The restaurant dashboard shows an "AI image" badge on items with an AI-generated image and a list of items without an original photo (AI-generated or no photo); the admin dashboard shows the same list per restaurant. **[C]** D-99

**AC**
- No public URL points to an original, an edited master, or a derivative of an unpublished version.
- Requesting changes keeps the reviewed version and creates a new version on the next edit.

### E8 — Translations — Thin release: **Yes** (D-53)

- FR-8.1 Locales `en`, `kn`, `hi`, `ta` in Phase 1, including the thin release. **[C]** D-53. English is the canonical source language; the others are separate translations. **[C]** D-17 The team translates approved English only: items, category names and custom price labels, beside the English, in the admin dashboard. **[C]** D-111
- FR-8.2 AI translations are drafts only and never auto-publish; an unapproved AI translation is never displayed. **[C]** D-18, D-64. The AI provider is chosen through a bake-off on real menus and translations; until then drafts are prepared by the team. **[C]** D-25
- FR-8.3 During onboarding the Owner or a Manager selects the languages the restaurant can review and approve; Menuly reviews all translations and approves the remaining languages; each language has its own approval status; changes to the selection are audited; only approved languages are published. A language the restaurant selected is decided through one review request per language (D-113). **[C]** D-51
- FR-8.4 A change to English source content marks affected translations as potentially outdated; they must be reviewed and approved again before publication. **[C]** D-17. Only a change of the English text (name, description, ingredients, portion) does this, not a price, offer, dietary or allergen change; whoever approves the language can confirm an outdated translation as "Still correct" without retyping it. **[C]** D-111. In a language the restaurant approves, the team confirms it and the Owner or a Manager approves it in a review request. **[R]** Binding each translation to the English text it translates **[R]**.
- FR-8.5 If a translation is not approved (or is outdated), the English dish name is shown; no automatic transliteration; manually reviewed transliteration allowed where appropriate. **[C]** D-18. An outdated or unapproved translation is excluded from the next publication and the item shows English in that language; publication is not blocked (derived, D-17/D-18/D-42).
- FR-8.6 Platform vocabulary (allergens, dietary labels, "Jain-friendly", "Vegan", price labels) is translated once by the platform; a label can be public only after a Platform Owner approves it. **[C]** D-114. The public menu's interface words follow the same rule when the public menu is built. **[R]**
- FR-8.7 Manual language selector; no browser-language detection. **[C]**

### E9 — Publishing — Thin release: **Yes**

- FR-9.1 **Full publish** (internal, explicit, only after Owner or Manager approval or an on-behalf approval with evidence, except for a Platform Owner's own edit, which needs no separate approval, D-101): builds a new published content baseline from all currently approved content (excluding content awaiting Owner, Manager or Menuly approval) plus basic fields **[C]** D-42, then renders a public snapshot with current fast-update fields. Shows the publisher a diff against the current publication and requires confirmation. **[C]** D-13
- FR-9.2 **Fast update**: a price/availability change renders a new public snapshot from the **current published baseline** plus current fast-update fields. It never reads drafts or approved-but-unpublished revisions; items not in the baseline are unaffected. **[C]** D-63
- FR-9.3 Every full publish and every fast update creates an immutable, versioned record. **[C]** D-62
- FR-9.4 Snapshot builder uses an explicit allow-list of public fields and validates against a schema; a failure leaves the current public snapshot live. **[R]**
- FR-9.5 Rollback (internal): re-activates an earlier published baseline, rendered with current fast-update fields; the exact earlier public snapshots remain stored for reference. **[R]**
- FR-9.6 Draft preview renders unpublished content through the same templates, watermarked, never cached publicly. **[C]**
- FR-9.7 Unpublish/pause menu (internal). **[C]**
- FR-9.8 The first successful full publish records `first_published_at` and starts the 30-day trial. **[C]** D-05
- FR-9.10 Emergency correction: a Menuly Admin corrects a wrong or harmful menu by fast update or publication rollback; it reaches visitors within about a minute (browser cache ≤ 30 s). There is no CDN and therefore no cache purge in phase 1. **[C]** D-46
- FR-9.11 Daily price digest: each morning the Owner receives an email listing the previous day's price changes made by anyone else: Staff, Managers and the Menuly team (Support, Menuly Admin, Platform Owner) (item, label, old and new price, who, when); no email on days without such changes. **[C]** D-41; schedule **[R]**
- FR-9.12 Restaurant emergency path: Owners and Managers can hide an item already on the public menu instantly with a fast update (item visibility), and every restaurant role can mark it unavailable with the "hide" display rule; Menuly then corrects the content and publishes after Owner or Manager approval; no cache purge exists or is needed (browser cache ≤ 30 s, D-46). **[C]** D-94
- *(FR-9.9 is not used; requirement IDs are stable and never renumbered.)*

**AC**
- After an Owner or Manager approves a description, the public snapshot is unchanged until an internal user publishes.
- A fast update on item A does not change any governed field of any item, even if newer approved revisions exist.
- A price change on an item not yet published does not create a public entry for that item.

### E10 — Public menu — Thin release: **Partial**

- FR-10.1 Served at `{slug}.menuly.co.in`; unknown or unpublished slug shows a neutral "menu not found" page; a retired slug redirects permanently to the current one (D-02). **[C]**
- FR-10.2 Landing with logo, cover, description, restaurant info and a clear path to categories. **[C]**
- FR-10.3 Category navigation; item list/grid per template; item detail with photo, name, price entries, description, ingredients, dietary labels, allergen state, portion info. **[C]**
- FR-10.4 Price entries shown as labelled amounts or "Price on request", with the tax display note. **[C]**
- FR-10.5 No cart, add buttons, quantity or selection controls. **[C]**
- FR-10.6 No stock food images; AI-generated images only under D-99, shown without an AI label. **[C]** D-66, D-99. Items without an approved photo shown with a neutral graphic placeholder. **[C]** D-52
- FR-10.7 Footer: privacy notice, allergen disclaimer **[C]** (Menuly's own plain wording in the pilot, no compliance claim; counsel review before scaling, D-96); small "Powered by Menuly" mark linking to `menuly.co.in` **[C]** D-38.
- FR-10.8 Manual language selector (English, Kannada, Hindi, Tamil) and an offers section with display-only offers (FR-4.15) in the thin release **[C]** D-53, D-20. **Later in Phase 1:** search, filters, other featured sections, templates 3–5.
- FR-10.9 Indexable by default with a per-restaurant setting; paused or unpublished menus are never indexed. **[C]** D-34
- FR-10.10 A paused restaurant's QR and subdomain show a neutral paused page (no menu, no other restaurant, no error). **[C]** D-04
- FR-10.11 Rendering: single-page app reading the published snapshot, with a pre-rendered fallback page. **[C]** D-32

### E11 — QR — Thin release: **Yes**

- FR-11.1 One permanent QR per restaurant encoding `https://menuly.co.in/q/{code}`. **[C]** D-03
- FR-11.2 The redirect resolves the code to the restaurant's current menu URL and responds `302` with `Cache-Control: no-store`; it is logged as a QR open. **[C]**
- FR-11.3 QR identity survives slug, branding and template changes; codes are never reassigned. **[C]**
- FR-11.4 Downloads: PNG (high resolution) and SVG. Printable poster PDF: **Later**. **[R]**
- FR-11.5 After trial expiry the same QR shows the neutral paused page **[C]** D-04; the QR identity is never broken or reassigned **[C]**.

### E12 — Analytics — Thin release: **Partial**

- FR-12.1 First pilot: restaurant-level QR opens and menu visits only, from the API log and the web-server access log. No dish, category or language views; no cross-restaurant or advertising profiles. Questions about language usage and dish-detail browsing are answered through interviews only. **[C]** D-23
- FR-12.2 Later Phase 1 metrics (unique visitors, most-viewed dishes/categories, language preferences) require legal review before any collection. Unique visitors are estimated with device-local first-visit flags; no identifier leaves the device. **[C]** D-23
- FR-12.3 Reporting time zone Asia/Kolkata; weeks Monday–Sunday. **[R]**
- FR-12.4 Restaurant-facing analytics dashboard: **Later**. Pilot reporting runs through weekly scorecards (doc 09).

### E13 — Subscription and service records — Thin release: **Partial**

- FR-13.1 Plan configured as data; the subscription price is ₹1,000 per month, with no GST in Phase 1 (D-93); trial length 30 days stored as data. **[C]** D-05, D-93
- FR-13.2 Trial starts at first successful full publish; later publications do not restart it. **[C]**
- FR-13.3 Trial expiry **[C]** D-04: after the 30-day trial the public menu is paused (neutral paused page via the same QR), the dashboard becomes read-only, data and photos are preserved; a 30-day recovery period follows in which the restaurant can subscribe and reactivate without rebuilding; permanent deletion follows a separate retention and legal policy. No deletion is implemented (D-31). The pause is **automatic at day 30, always, with no extensions**; when the recovery period ends without a subscription the menu stays paused, restaurant users lose dashboard access (sessions revoked; login shows a paused notice), data is kept, export is offered on request (D-31), and a Menuly Admin can still reactivate, which restores access (D-04). A lapsed paid subscription gets a 7-day grace period with the menu live and notices to the owner, then the same pause. **[C]** D-04. The owner sees the trial end date in the dashboard.
- FR-13.4 Photography service records with separate payment status and usage-rights status, agreement reference, and founder-approved exceptions. **[C]** D-22
- FR-13.5 Payments and subscription status recorded manually; gateway and recurring billing chosen after pricing and terms are set. **[C]** D-39. Setup/photography packages and reminders: **Later**.
- FR-13.6 Pilot terms: pilot restaurants get the standard free trial: ₹0 for 30 days from their first successful publication; at day 30 the menu pauses automatically unless a subscription is recorded (D-04). No separate pilot plan or pilot subscription. **[C]** D-93
- FR-13.7 `churned` is set only manually by a Menuly Admin, with a reason, when a restaurant leaves; it behaves like a paused restaurant after its recovery period (neutral paused page, no restaurant dashboard access, data kept); a Menuly Admin can reactivate. **[C]** D-31

### E14 — Platform operations — Thin release: **Yes**

- FR-14.1 Admin dashboard: restaurant list; queues for photos to edit, reviews awaiting the Owner or a Manager, **approved content awaiting publish**; failed background jobs. **[C]**
- FR-14.2 Internal accounts with roles (Platform Owner, Menuly Admin, Photographer, Support) and mandatory 2FA. **[C]** D-41a
- FR-14.3 Internal users act within any restaurant; each access and action is audited. **[C]**
- FR-14.4 Audit log for important changes, viewable by internal users. **[C]**
- FR-14.5 Template, vocabulary and plan management (minimal in thin release: seeded data managed by migrations/CLI). **[R]**
- FR-14.6 Payment, subscription and trial status shown to internal users and the owner; reminders before trial end and during paid-lapse grace. **[C]** D-04, D-39

## 6. Non-functional requirements

### 6.1 Public menu performance budget **[C]** (doc 08)
Mid-range Android, throttled slow 4G: LCP ≤ 2.5 s; first-load JS ≤ 120 KB gzip; snapshot ≤ 60 KB gzip for 150 items; a 300-item test menu also passes with snapshot ≤ 120 KB gzip, total first-load transfer ≤ 360 KB and LCP ≤ 2.5 s (D-65); total first-load transfer ≤ 300 KB for the 150-item menu, with first-viewport images ≤ 100 KB (D-92); lazy responsive images; fast-update propagation p95 ≤ 60 s.

### 6.2 Accessibility
WCAG 2.1 AA for the public menu; touch targets ≥ 44 px; dietary markers use shape + colour + text.

### 6.3 Browser support
Chrome Android, Safari iOS, Samsung Internet (last two majors); in-app browsers of common QR scanners and UPI apps; dashboards on current desktop and mobile browsers.

### 6.4 Security **[C]**
Capability-based authorization; tenant isolation; mandatory internal 2FA; optional 2FA for restaurant users (D-36); secure uploads; HTTPS/HSTS; rate limiting; host-only cookies; separate admin and app auth boundaries; audit logs; private originals; least-privilege IAM; no secrets in logs.

### 6.5 Reliability **[C]**
Hourly database dumps and daily volume snapshots, monthly long-term copies, restore drills before launch. During an outage of the single server the menu is unavailable; short downtime for deploys, patching and recovery is accepted in phase 1 (D-95). Availability target 99.5% monthly during pilot (D-65).

### 6.6 Privacy **[C]**
Minimal customer data (D-23); legal review before Menuly scales beyond the 5–10 restaurant pilot, not before the pilot launch (D-71); no compliance claims based on technical controls alone.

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
4. Email is acceptable for invitations, password reset and review notifications.
5. All pilot restaurants are in Bengaluru (Asia/Kolkata).

## 8. External dependencies and prerequisites
See [`12-prerequisites-and-launch-gates.md`](12-prerequisites-and-launch-gates.md).
