# 02 — Product Requirements Document (Phase 1)

**Product:** Menuly (domain `menuly.co.in`; final brand/legal name open, D-33)
**Phase:** 1 (built thin release first, D-29)
**Last updated:** 2026-12-10, after the founder's consolidated response
**Legend:** **[C]** confirmed (handover or founder response; see `07-decision-register.md`) · **[R]** recommendation awaiting approval · **[D-xx]** open decision
**Build marker:** each epic shows **Thin release: Yes / Partial / Later**. "Later" means still in Phase 1, built after the pilot validates the core workflow. Nothing is removed from Phase 1 (D-29).

Requirements are numbered `FR-<epic>.<n>`. Acceptance criteria (AC) are written so they can become automated tests.

---

## 1. Problem, goals and non-goals

### 1.1 Problem
Restaurant customers in Bengaluru often cannot tell what a dish looks like or contains, menus are frequently printed in one language, and printed menus go stale when prices or availability change. Owners lack the time and skills to produce good photographs, accurate descriptions and translations.

### 1.2 Goals (Phase 1)
1. Give each pilot restaurant a branded, mobile-friendly, four-language digital menu reachable via one permanent QR. **[C]**
2. Make menu content trustworthy: real photos, owner-approved content, verified dietary/allergen information, nothing unapproved or unpublished shown publicly. **[C]**
3. Let authorized restaurant users maintain prices and availability themselves without waiting for the team. **[C]**
4. Give the internal team an operational system for onboarding, photography, content preparation, approvals and publishing. **[C]**
5. Measure the pilot accurately (docs 08 and 09). **[C]**

### 1.3 Non-goals (Phase 1)
Exactly the exclusions in handover §11.2 **[C]**: no automatic AI image enhancement, no automatic background replacement, no AI-generated food images, no customization builder (sugar/ice/topping/filling/size/spice selection), no customer-side size selection, no multi-branch management, no table-specific QR codes, no online ordering, no cart/checkout, no online payment for food, no POS integration, no native customer app, no loyalty/CRM, no marketing automation, no AR/3D, no voice/chat assistant, no complex enterprise analytics.

## 2. Pilot success metrics
Accepted pilot criteria, targets and review rules are in [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md) **[C]** (D-65). Measurement is specified in [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md).

## 3. Personas

| Persona | Description | Primary needs |
|---|---|---|
| **Platform Owner (super admin)** | Founder; technical escalation owner | Full control, visibility into all restaurants and operations |
| **Internal team member** | Onboarding, content, photography, support, publishing | Clear work queues, fast editing tools, approval and publish tracking |
| **Pilot Operations Owner** | Founder's nominee; runs weekly reporting | Reliable weekly CSVs, scorecards, completeness checks |
| **Restaurant owner** | Owns one outlet; often mobile-only, busy | Quick price/availability updates, simple approvals, confidence in content |
| **Restaurant manager / staff** | Delegated users | Mark items sold out; prepare drafts per permissions |
| **Customer** | Anonymous, on a phone, possibly weak signal | Fast load, clear photos, dietary clarity, own language (later) |

## 4. Content governance model (cross-cutting)

### 4.1 Three classes of data

| Class | Fields | Who changes | Goes public | Status |
|---|---|---|---|---|
| **Fast-update fields** | Price entries (incl. "price on request"), availability | Authorized restaurant users; internal team on their behalf | Immediately through the fast-update workflow, applied only to items already in the published baseline (target ≤ 60 s) | **[C]** D-10, D-63 |
| **Governed content** | Item name, description, ingredients, dietary/allergen information, portion information, photographs, translations, branding (logo, cover, colours, font, template) | Drafted by team or restaurant users | Only after owner approval **and** an explicit publish by an authorized internal team member | **[C]** D-10, D-11, D-13 |
| **Fields not yet classified** | See §4.2 | — | — | **[D-44]** |

### 4.2 Fields awaiting classification (D-44, open)

| Field | Recommendation (not approved) | Reason |
|---|---|---|
| Unavailable display mode (hide vs show as unavailable) | Fast update | Part of availability behaviour; never reveals unpublished content |
| Visibility (hide/show an item) | Fast update for items already in the published baseline | Hiding only removes content; showing only reveals already-published content |
| Tax display (inclusive / exclusive / not specified) | Fast update | Affects how prices read; changes rarely |
| Category names, category order, item order, moving items between categories | Basic: no owner approval, goes public at next internal publish | Structural; low risk |
| Featured sections and their items | Basic | Presentation choice |
| Contact details, address, social links | Basic | Factual business info the owner controls |
| Restaurant description | Governed | It is a description; treated like item descriptions |
| Creating a new item or category | Basic structure; a new item becomes public only at a full publish once its governed content is approved | Prevents half-prepared items going live |

### 4.3 Approval rules **[C]**
- Restaurant staff/manager or the internal team prepare governed changes as drafts and submit them for owner approval.
- When the **owner** edits governed content, they choose **"Save Changes & Approve"** (approves that exact version) or **"Save as Draft"** (D-11).
- Each approval records: approver identity, timestamp, the exact approved version (revision ID + content hash), channel, and audit history.
- **External approvals** (e.g. WhatsApp) may be recorded by authorized internal employees with evidence. The owner is recorded as approver; the employee is recorded as recorder and is never the approver (D-12).
- Translations: the owner approves languages they understand; the Menuly team approves the remaining languages; status is per language (D-64).

### 4.4 Publishing rules **[C]**
- Approval never publishes. An authorized internal team member publishes explicitly (D-13).
- Every publication creates an immutable, versioned snapshot; the public menu reads only the latest one; earlier snapshots are retained for rollback (D-62).
- Drafts and approved-but-unpublished content never appear publicly, including through the fast-update workflow (D-62, D-63).

## 5. Functional requirements by epic

### E1 — Identity and access — Thin release: **Yes**

- FR-1.1 Email/password authentication for internal and restaurant users. **[C]** Argon2id hashing. **[R]**
- FR-1.2 Server-side sessions; session token in `__Host-` prefixed, `Secure`, `HttpOnly`, host-only cookies. Separate cookies and session scopes for `app.menuly.co.in` and `admin.menuly.co.in`; no cookie is ever scoped to `.menuly.co.in`. **[C]** D-01
- FR-1.3 Password reset by emailed single-use link (≤ 60 min expiry). **[R]**
- FR-1.4 Invitation flow: internal team invites owner; owner invites manager/staff; single-use link (7-day expiry **[R]**) → set password. **[C]** D-06
- FR-1.5 Login throttling per account and per IP; generic error messages. **[C]**
- FR-1.6 Authorization by permission capabilities. Roles (Owner, Manager, Staff; internal roles) are named permission sets stored as data; code checks capabilities only. **[C]** D-07. Exact sets **[D-41]**.
- FR-1.7 All internal users can access all restaurants; the backend supports restricting internal users to assigned restaurants later without code changes to endpoints. **[C]** D-08
- FR-1.8 Mandatory TOTP 2FA for all internal users at every login; 10 single-use recovery codes (shown once, stored hashed); recovery by Platform Owner after identity verification, with session revocation and audit. **[C]** D-09. Platform Owner break-glass **[D-50]**.
- FR-1.9 Every protected action authorized server-side. **[C]**
- FR-1.10 Google login and public self-registration are out of the thin release. **[C]**

**AC**
- A user without access to restaurant X receives 404 for any `/api/restaurants/X/...` endpoint.
- A Staff user cannot invoke a capability their role lacks, even via direct API calls.
- An internal user without enrolled TOTP cannot reach any admin endpoint except enrollment.
- An `admin.menuly.co.in` session cookie is never sent to `app.menuly.co.in` or to any restaurant subdomain.

### E2 — Restaurant accounts and onboarding — Thin release: **Yes**

- FR-2.1 Internal team creates a restaurant (name, slug, contact, `kind`) and invites the owner. **[C]** D-06
- FR-2.2 Slug: lowercase `a–z`, `0–9`, hyphen; 3–40 chars; no leading/trailing/double hyphen; not reserved; unique; old slugs never reused. **[R]** Final rules **[D-02]**.
- FR-2.3 Restaurant `kind`: `pilot`, `test`, `demo`, `internal`; only `pilot` counts in pilot metrics. **[C]** D-70
- FR-2.4 Restaurant status: `onboarding`, `active`, `paused`, `churned`. Public behaviour when paused **[D-04]**.
- FR-2.5 One outlet per account. **[C]**
- FR-2.6 Onboarding checklist UI: **Later** (onboarding milestones are tracked from events and the roster sheet in the pilot, doc 09).

**AC**
- Reserved or duplicate slug fails with a field-level error.
- A restaurant without a successful publication shows the neutral "menu not found" page.

### E3 — Profile, branding and templates — Thin release: **Partial** (one template)

- FR-3.1 Branding (logo, cover, colours, font from a catalog, template) is **governed**: changes are drafts until owner approval and internal publish. **[C]** D-10
- FR-3.2 Profile fields (description, contacts, address, social links): classification **[D-44]**.
- FR-3.3 Templates: 3–5 in Phase 1 **[C]**; **one** in the thin release **[D-37]**. Each template is code with a validated configuration schema.
- FR-3.4 Colour safety: contrast computed; text colour adjusted or combination rejected below WCAG 2.1 AA. **[R]**
- FR-3.5 Font catalog pairs each Latin font with tested Kannada, Devanagari and Tamil fallbacks **[R]**; thin release needs English only.
- FR-3.6 Logo/cover uploads: JPEG, PNG, WebP, HEIC; no SVG. **[R]**
- FR-3.7 Branding or template changes never change the QR. **[C]**

### E4 — Menu management — Thin release: **Yes**

- FR-4.1 One menu per restaurant **[R]** (D-15 open).
- FR-4.2 Category CRUD with sort order and visibility.
- FR-4.3 Item fields: name (required), category (required), price entries (required unless "price on request"), description, ingredients, dietary classification, allergen state, portion information, primary photo, availability, display status. **[C]** Language variants: **Later**.
- FR-4.4 **Price entries** **[C]** D-14: each item has a collection of 1..N entries, each with an optional label (e.g. Half, Full, Regular, Large, Plate) and an amount in paise; or `price_on_request`. Entries are display-only and never selectable. Label vocabulary and maximum N **[D-43]**.
- FR-4.5 Restaurant tax display setting: `inclusive`, `exclusive`, `not_specified`, shown as a note on the public menu. **[C]** D-14
- FR-4.6 Dietary classification from a controlled list (veg, non-veg, egg; Jain modelling open) **[D-16]**, shown with shape + colour + text.
- FR-4.7 Allergens from a centrally maintained, reviewed list with three states **[C]** D-16:
  - `contains` — one or more tracked allergens selected;
  - `none_confirmed` — restaurant explicitly confirms none of the tracked allergens;
  - `not_provided` — information not provided or not confirmed (the default).
  `not_provided` is shown as "Allergen information not provided — please ask staff" and is never shown as "no allergens".
- FR-4.8 Each governed field records provenance (`team_entered`, `restaurant_provided`, later `ai_extracted`) and approval. **[C]**
- FR-4.9 Availability `available` / `unavailable`; unavailable display rule `hide` / `show_as_unavailable` with restaurant default. **[C]** (fast-update classification of the display rule **[D-44]**)
- FR-4.10 Visibility `visible` / `hidden`. **[C]**
- FR-4.11 Mobile-first quick availability screen. **[R]**
- FR-4.12 Optimistic concurrency: stale saves return a conflict, never overwrite silently. **[R]**
- FR-4.13 Archive (soft delete); archived items are never published.
- FR-4.14 Taste tags for filters: **Later** (D-19).

**AC**
- Changing an item's price entries changes the public menu within the propagation target only if the item is in the published baseline; otherwise the change waits for the next publish.
- An item with allergen state `not_provided` never renders an empty allergen list or "none".
- No UI element allows a customer to choose a price entry.

### E5 — Menu import (AI-assisted extraction) — Thin release: **Later**
Requirements unchanged from the original PRD: uploads become draft imports; verbatim source values kept; human review; apply creates unverified items; nothing auto-publishes. **[C]** Built after pilot validation (D-29). The thin release uses manual entry, which also establishes the data-entry baseline (doc 08 ME-3).

### E6 — Content workflow (revisions, review requests, approvals) — Thin release: **Yes**

- FR-6.1 Governed item content is stored as revisions; an item points separately to its **approved** revision and its **published** revision. **[R]**
- FR-6.2 Revision states: `draft` → `internal_review` (optional) → `owner_review` → `approved` | `changes_requested`; plus `superseded`, `discarded`. There is no `published` state; publication is recorded on the publication itself. **[R]**
- FR-6.3 Owner editing UI offers "Save Changes & Approve" and "Save as Draft". **[C]** D-11
- FR-6.4 Review requests batch targets (item revisions, photo versions, branding revisions) for one owner session; owner approves all, approves individually, or requests changes with a comment. **[C]** approval, **[R]** batching
- FR-6.5 Approval record: approver, recorder (if different), channel (`in_app`, `external_recorded`), evidence (required for external), approval time, recorded time, approved revision ID and content hash. **[C]** D-11, D-12
- FR-6.6 External approval recording is limited to internal users with the capability to record it **[D-41]**; the recorder can never be stored as approver.
- FR-6.7 Changes requested return the target to `draft` with the comment, and notify the preparer.
- FR-6.8 Owner is notified (email) when a review request is waiting **[D-35]** (email recommended for pilot).
- FR-6.9 Dietary/allergen verification is an owner approval (in-app or external with evidence). **[C]**

**AC**
- Approving a revision changes nothing on the public menu until an internal user publishes.
- An external approval without evidence, or with the recorder as approver, is rejected.
- Editing an approved revision creates a new draft; the approval does not carry over.

### E7 — Photography and media operations — Thin release: **Yes** **[C]** D-66

- FR-7.1 Photography jobs with intake `restaurant_supplied` or `on_site`; both supported in the pilot.
- FR-7.2 On-site jobs: schedule, location notes, assigned photographer, status.
- FR-7.3 Per-item photo tasks: `awaiting_source` → `received` → `editing` → `preview_ready` → `client_review` → `approved` | `changes_requested` (→ `editing`); `cancelled`.
- FR-7.4 Each edit round is a photo version (source asset + edited asset + notes + integrity checklist). All versions retained.
- FR-7.5 Originals and edited masters stored privately; never served publicly. **[C]**
- FR-7.6 Approved photo derivatives (WebP + JPEG, several widths) are generated into private storage at approval and copied to public delivery **only when included in a publication**. **[R]** (implements D-62)
- FR-7.7 One primary photo per item. **[C]**
- FR-7.8 Image-integrity checklist recorded on every version: actual dish; no added/removed ingredients; no enlarged portions; no material change in appearance; no synthetic imagery. **[C]**
- FR-7.9 Upload validation: size limit at upload, magic-byte sniff, full decode with pixel limit, metadata stripped on derivatives, HEIC accepted. **[C]**
- FR-7.10 Photography job linked to a service record with payment and rights status. Whether unpaid photos may be published **[D-22]**; restaurant owns photos after payment **[C]**.
- FR-7.11 Previews shared through review requests in the dashboard; signed preview links **[D-21]**.
- FR-7.12 Items may go live without a photo using a neutral placeholder **[D-52]**.

**AC**
- No public URL points to an original, an edited master, or a derivative of an unpublished version.
- Requesting changes keeps the reviewed version and creates a new version on the next edit.

### E8 — Translations — Thin release: **Later** (D-53 open)

- FR-8.1 Locales `en`, `kn`, `hi`, `ta`. **[C]** English canonical **[D-17]**.
- FR-8.2 AI drafts only; never auto-publish. **[C]**
- FR-8.3 Menuly team reviews; owner approves languages they understand; Menuly team approves the others; per-language status and audit history. **[C]** How owner languages are recorded **[D-51]**.
- FR-8.4 Translations bind to the English revision they translate; stale when it changes. **[R]**
- FR-8.5 English fallback when a translation is not approved. **[C]** Dish-name transliteration **[D-18]**.
- FR-8.6 Platform vocabulary (allergens, dietary labels, price labels, UI) translated once by the platform and reviewed. **[R]**
- FR-8.7 Manual language selector; no browser-language detection. **[C]**

### E9 — Publishing — Thin release: **Yes**

- FR-9.1 **Full publish** (internal, explicit): builds a new published content baseline from the currently approved governed content plus basic fields **[D-42 scope]**, then renders a public snapshot with current fast-update fields. Shows the publisher a diff against the current publication and requires confirmation. **[C]** D-13
- FR-9.2 **Fast update**: a price/availability change renders a new public snapshot from the **current published baseline** plus current fast-update fields. It never reads drafts or approved-but-unpublished revisions; items not in the baseline are unaffected. **[C]** D-63
- FR-9.3 Every full publish and every fast update creates an immutable, versioned record. **[C]** D-62
- FR-9.4 Snapshot builder uses an explicit allow-list of public fields and validates against a schema; a failure leaves the current public snapshot live. **[R]**
- FR-9.5 Rollback (internal): re-activates an earlier published baseline, rendered with current fast-update fields; the exact earlier public snapshots remain stored for reference. **[R]**
- FR-9.6 Draft preview renders unpublished content through the same templates, watermarked, never cached publicly. **[C]**
- FR-9.7 Unpublish/pause menu (internal). **[C]**
- FR-9.8 The first successful full publish records `first_published_at` and starts the 30-day trial. **[C]** D-05

**AC**
- After an owner approves a description, the public snapshot is unchanged until an internal user publishes.
- A fast update on item A does not change any governed field of any item, even if newer approved revisions exist.
- A price change on an item not yet published does not create a public entry for that item.

### E10 — Public menu — Thin release: **Partial**

- FR-10.1 Served at `{slug}.menuly.co.in`; unknown, unpublished or retired slug shows a neutral "menu not found" page. **[C]**
- FR-10.2 Landing with logo, cover, description, restaurant info and a clear path to categories. **[C]**
- FR-10.3 Category navigation; item list/grid per template; item detail with photo, name, price entries, description, ingredients, dietary labels, allergen state, portion info. **[C]**
- FR-10.4 Price entries shown as labelled amounts or "Price on request", with the tax display note. **[C]**
- FR-10.5 No cart, add buttons, quantity or selection controls. **[C]**
- FR-10.6 Missing photo → neutral placeholder; no stock food images. **[C]**
- FR-10.7 Footer: privacy notice, allergen disclaimer **[C]** (wording after legal review); "Powered by" mark **[D-38]**.
- FR-10.8 **Later:** search, filters, featured sections, language selector, additional templates. **[C]** Phase 1
- FR-10.9 Indexing policy **[D-34]**.

### E11 — QR — Thin release: **Yes**

- FR-11.1 One permanent QR per restaurant encoding `https://menuly.co.in/q/{code}`. **[C]** D-03
- FR-11.2 The redirect resolves the code to the restaurant's current menu URL and responds `302` with `Cache-Control: no-store`; it is logged as a QR open. **[C]**
- FR-11.3 QR identity survives slug, branding and template changes; codes are never reassigned. **[C]**
- FR-11.4 Downloads: PNG (high resolution) and SVG. Printable poster PDF: **Later**. **[R]**
- FR-11.5 Behaviour after trial/subscription expiry **[D-04]**; never breaks the QR identity **[C]**.

### E12 — Analytics — Thin release: **Partial**

- FR-12.1 First pilot: restaurant-level QR opens and menu visits only, from server/CDN logs. No dish, category or language views; no cross-restaurant or advertising profiles. **[C]** D-23
- FR-12.2 Later Phase 1 metrics (unique visitors, most-viewed dishes/categories, language preferences) require D-23 (B) and legal review before any collection.
- FR-12.3 Reporting time zone Asia/Kolkata; weeks Monday–Sunday. **[R]**
- FR-12.4 Restaurant-facing analytics dashboard: **Later**. Pilot reporting runs through weekly scorecards (doc 09).

### E13 — Subscription and service records — Thin release: **Partial**

- FR-13.1 Plan configured as data; price TBD; trial length 30 days stored as data. **[C]** D-05
- FR-13.2 Trial starts at first successful full publish; later publications do not restart it. **[C]**
- FR-13.3 Thin release: record trial start/end dates and show them to internal users. Automated expiry behaviour is **not** implemented until D-04 is decided; no automatic pause or deletion. **[C]** (no destructive behaviour)
- FR-13.4 Photography service records with payment and rights status (needed for D-22). **[R]**
- FR-13.5 Setup service records, packages, payment records, reminders: **Later**.

### E14 — Platform operations — Thin release: **Yes**

- FR-14.1 Admin dashboard: restaurant list; queues for photos to edit, reviews awaiting owner, **approved content awaiting publish**; failed background jobs. **[C]**
- FR-14.2 Internal accounts with roles and mandatory 2FA. **[C]**
- FR-14.3 Internal users act within any restaurant; each access and action is audited. **[C]**
- FR-14.4 Audit log for important changes, viewable by internal users. **[C]**
- FR-14.5 Template, vocabulary and plan management (minimal in thin release: seeded data managed by migrations/CLI). **[R]**

## 6. Non-functional requirements

### 6.1 Public menu performance budget **[C]** (doc 08)
Mid-range Android, throttled slow 4G: LCP ≤ 2.5 s; first-load JS ≤ 120 KB gzip; snapshot ≤ 60 KB gzip for 150 items; lazy responsive images; fast-update propagation p95 ≤ 60 s.

### 6.2 Accessibility
WCAG 2.1 AA for the public menu; touch targets ≥ 44 px; dietary markers use shape + colour + text.

### 6.3 Browser support
Chrome Android, Safari iOS, Samsung Internet (last two majors); in-app browsers of common QR scanners and UPI apps; dashboards on current desktop and mobile browsers.

### 6.4 Security **[C]**
RBAC via capabilities; tenant isolation; mandatory internal 2FA; secure uploads; HTTPS/HSTS; rate limiting; host-only cookies; separate admin and app auth boundaries; audit logs; private originals; least-privilege IAM; no secrets in logs.

### 6.5 Reliability **[C]**
Point-in-time recovery, monthly portable exports, four restore drills before launch; `stale-if-error` so customers keep seeing the last published menu during an outage, within a bounded window **[D-46]**. Availability target 99.5% monthly during pilot.

### 6.6 Privacy **[C]**
Minimal customer data (D-23); legal review before launch (D-71); no compliance claims based on technical controls alone.

### 6.7 Observability **[C]**
As in doc 09: event IDs, server timestamps, restaurant IDs, actor and role, source app, release version; alerts tested before launch.

### 6.8 Support **[C]** D-67
Monday–Saturday, 9 AM–9 PM IST; designated primary support contact; founder as technical escalation owner; out-of-hours emergency contact **[D-47]**.

## 7. Assumptions (to be confirmed)

1. Pilot restaurants have fewer than ~300 items each.
2. INR is the only currency.
3. The internal team is small (≤ 10 people) during the pilot.
4. Email is acceptable for invitations, password reset and review notifications.
5. All pilot restaurants are in Bengaluru (Asia/Kolkata).

## 8. External dependencies and prerequisites
See [`12-prerequisites-and-launch-gates.md`](12-prerequisites-and-launch-gates.md).
