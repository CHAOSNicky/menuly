# 02 — Product Requirements Document (Phase 1)

**Product:** Menu Content Studio (working name)
**Phase:** 1 (pilot)
**Status:** Draft for founder review
**Legend:** **[C]** confirmed in handover · **[R]** recommendation awaiting approval · **[D-xx]** open decision, see [`07-decision-register.md`](07-decision-register.md)

Requirements are numbered `FR-<epic>.<n>`. Acceptance criteria (AC) are written so they can become automated tests.

---

## 1. Problem, goals and non-goals

### 1.1 Problem
Restaurant customers in Bengaluru often cannot tell what a dish looks like or contains, menus are frequently printed in one language, and printed menus go stale when prices or availability change. Owners lack the time and skills to produce good photographs, accurate descriptions and translations.

### 1.2 Goals (Phase 1)
1. Give each pilot restaurant a branded, mobile-friendly, four-language digital menu reachable via one permanent QR. **[C]**
2. Make menu content trustworthy: real photos, owner-verified dietary/allergen/ingredient information, nothing unapproved published. **[C]**
3. Let owners maintain prices and availability themselves without waiting for the team. **[C]**
4. Give the internal team an operational system for onboarding, extraction review, photography, translation and approvals. **[C]**
5. Produce evidence for the pilot questions in handover §19, including team time per restaurant. **[R]**

### 1.3 Non-goals (Phase 1)
Exactly the exclusions in handover §11.2 **[C]**: no automatic AI image enhancement, no automatic background replacement, no AI-generated food images, no customization builder (sugar/ice/topping/filling/size/spice selection), no multi-branch management, no table-specific QR codes, no online ordering, no cart/checkout, no online payment for food, no POS integration, no native customer app, no loyalty/CRM, no marketing automation, no AR/3D, no voice/chat assistant, no complex enterprise analytics.

## 2. Pilot success metrics

Thresholds are **not** set here; the founder must set them before the pilot (handover §4). Detailed, measurable pilot criteria for the thin end-to-end release are in [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md). Proposed metrics the system will be able to report:

| Metric | Source | Threshold |
|---|---|---|
| Restaurants published / recruited | Admin | TBD by founder |
| Median team-hours to first publication per restaurant | Workflow timestamps | TBD |
| Median editing revision rounds per photo | Photo versions | TBD |
| % of price/availability changes made by restaurant users (vs team) | Audit log | TBD |
| QR-originated visits per restaurant per week | Analytics (D-23) | TBD |
| % of sessions opening at least one item detail | Analytics | TBD |
| Language distribution of sessions | Analytics | Informational |
| Trial → paid conversion | Subscriptions | TBD |

## 3. Personas

| Persona | Description | Primary needs |
|---|---|---|
| **Platform owner (super admin)** | Founder | Full control, visibility into all restaurants and operations |
| **Internal team member** | Onboarding/content/photography/support staff | Clear work queues, fast editing tools, approval tracking |
| **Restaurant owner** | Owns one outlet; often mobile-only, busy | Quick price/availability updates, simple approvals, confidence in content |
| **Restaurant staff** | Manager or counter staff | Mark items sold out; limited editing per role |
| **Customer** | Anonymous, on a phone, possibly weak signal | Fast load, own language, clear photos, dietary clarity |

## 4. Content governance model (cross-cutting)

This model drives most epics, so it is defined once here.

### 4.1 Two classes of restaurant data **[C + R]**

| Class | Fields | Who edits | Goes live |
|---|---|---|---|
| **Live fields** **[C]** | Price(s), availability, hide/show, unavailable display mode, sort order, featured-section membership **[R]**, restaurant contact details, address, social links, branding, template | Owner; other roles per permission matrix | Immediately via automatic re-publication (target ≤ 60 s) **[R]** |
| **Governed content** **[C]** | Item description, ingredients, dietary class, allergens, portion info, primary photo, translations; item name **[D-10]** | Drafted by team or restaurant user | Only after owner approval and publication |

Open classification questions: item name, new items, category names, restaurant description (D-10).

### 4.2 Who approves owner-authored changes **[D-11]**
Recommendation: when the **owner** edits governed English content, the owner's save is the approval (they are the authority on their own food); the change is published and translations are queued, with English fallback until translations are approved. When **staff** edit governed content, it is submitted for owner approval. The internal team can review either for quality but is not a mandatory gate for owner-authored content.

### 4.3 Approval channels **[D-12]**
In-app approval by the owner, or approval recorded by an internal user on the owner's behalf with mandatory evidence attachment. Both record actor, channel, timestamp and target.

## 5. Functional requirements by epic

### E1 — Identity and access

**Stories**
- As a team member, I log in to the admin dashboard with email and password.
- As an owner, I accept an email invitation, set a password and log in to the restaurant dashboard.
- As an owner, I invite staff and assign them a role.

**Requirements**
- FR-1.1 Email/password authentication for internal and restaurant users. **[C]** Passwords hashed with Argon2id. **[R]**
- FR-1.2 Server-side sessions stored in the database; session token in a `Secure`, `HttpOnly`, `SameSite=Lax`, host-only cookie. Separate sessions for admin and restaurant apps. **[R]**
- FR-1.3 Password reset by emailed single-use, expiring link (≤ 60 minutes). **[R]**
- FR-1.4 Invitation flow: invite by email → single-use link (expires in 7 days **[R]**) → set password. **[R]**
- FR-1.5 Login throttling per account and per IP; generic error messages. **[C]** (rate limiting)
- FR-1.6 Internal roles and restaurant roles per the permission matrix (`04-domain-model.md` §5). **[C]** concepts; exact sets **[D-07]**, **[D-08]**.
- FR-1.7 Every protected action authorised server-side. **[C]**
- FR-1.8 Optional TOTP MFA for internal accounts, mandatory for super admin. **[D-09]**
- FR-1.9 Users can belong to more than one restaurant membership (e.g. a consultant), but Phase 1 UI assumes one restaurant per login and shows a switcher only if there are several. **[R]**
- FR-1.10 Google login is out of Phase 1. **[C]**

**AC**
- A user without a membership for restaurant X receives 404 (not 403, to avoid confirming existence) for any `/restaurants/X/...` endpoint.
- A Staff user cannot invoke owner-only actions even by calling the API directly.
- Reset and invite tokens are single use, stored hashed, and expire.

### E2 — Restaurant accounts and onboarding

**Requirements**
- FR-2.1 Internal admin creates a restaurant (name, slug, contact) and invites the owner. **[C]** Public self-serve signup is **[D-06]** (recommend: not in pilot).
- FR-2.2 Slug validation: lowercase `a–z`, `0–9`, hyphen; 3–40 chars; no leading/trailing/double hyphen; not in the reserved list; unique. **[D-02]** for final rules and mutability.
- FR-2.3 Onboarding checklist per restaurant visible to team and owner: profile, branding, template, menu source, extraction review, missing info, photography, content, translations, owner review, publish, QR, trial. **[C]** (handover §6.1) Each step has status and timestamps. **[R]**
- FR-2.4 Restaurant status: `onboarding`, `active`, `suspended`, `churned`. **[R]** Public behaviour per status **[D-04]**.
- FR-2.5 One outlet per restaurant account. **[C]**

**AC**
- Creating a restaurant with a reserved or duplicate slug fails with a field-level error.
- An `onboarding` restaurant has no public menu (unknown-host page) until first publication.

### E3 — Profile, branding and templates

**Requirements**
- FR-3.1 Owner manages logo, cover/banner, brand colours, font from a supported catalog, template, description, contact details, address, social links. **[C]**
- FR-3.2 3–5 templates **[C]**, each implemented in code with a validated configuration schema (e.g. grid vs list, card style, header style). The exact templates are **[D-37]**.
- FR-3.3 Colour safety: the system computes contrast for text on brand colours and either adjusts text colour automatically or rejects combinations below WCAG 2.1 AA (4.5:1 body, 3:1 large text). **[C]** intent, **[R]** method.
- FR-3.4 Font catalog: each Latin font paired with tested fallbacks for Kannada, Devanagari and Tamil. **[R]** Catalog content **[D-37]**.
- FR-3.5 Logo and cover uploads: JPEG, PNG, WebP, HEIC; no SVG in Phase 1 **[R]**; minimum dimensions enforced.
- FR-3.6 Branding and template changes are live fields: they re-publish automatically and never change the QR. **[C]**
- FR-3.7 Owner can preview the public menu with draft branding before saving. **[C]** (public preview)
- FR-3.8 Restaurant description is translatable governed content **[D-10]**.

**AC**
- Switching templates five times does not change the QR target or the public URL.
- A brand colour that would produce < 4.5:1 body-text contrast is never rendered with failing contrast.

### E4 — Menu management

**Requirements**
- FR-4.1 One menu per restaurant in Phase 1; schema supports more. **[D-15]**
- FR-4.2 Category CRUD with sort order, visibility. **[C]**
- FR-4.3 Item fields **[C]** (handover §6.3): name (required), category (required), price (required, see FR-4.4), description, ingredients, dietary class, allergens, portion info, primary photo, availability, display status, language variants.
- FR-4.4 Price model **[D-14]**. Recommendation: `fixed` (one price) | `options` (2–4 display-only labelled prices, e.g. Half/Full) | `on_request`. Money stored as integer paise, INR only.
- FR-4.5 Dietary class from a fixed list: `veg`, `non_veg`, `egg`, plus `jain` qualifier **[C]** values; exact taxonomy **[D-16]**. Displayed with shape + colour markers (not colour alone).
- FR-4.6 Allergens from a fixed platform list **[R]**; `allergen_status` = `not_provided` | `declared` **[R]**.
- FR-4.7 Each governed field records provenance and verification (who, when). Unverified dietary/allergen/ingredient data is never published. **[C]**
- FR-4.8 Availability `available` | `unavailable`; per item display rule when unavailable: `hide` | `show_as_unavailable`, with a restaurant-level default. **[C]**
- FR-4.9 Visibility `visible` | `hidden` independent of availability. **[C]**
- FR-4.10 Mobile-first "quick availability" screen for staff: list of items with a sold-out toggle and search. **[R]**
- FR-4.11 Taste/attribute tags from a platform vocabulary (e.g. spicy, sweet) for filters. **[C]** intent; vocabulary **[D-19]**.
- FR-4.12 Restaurant-level tax display note (e.g. "Prices exclusive of GST"). **[D-14]**
- FR-4.13 Optimistic concurrency: saving a stale version returns a conflict, never silently overwrites. **[R]**
- FR-4.14 Archive (soft delete) items and categories; archived items are never published.

**AC**
- Marking an item unavailable with `hide` removes it from the public menu within the propagation target; with `show_as_unavailable` it remains visible, labelled, and is visually de-emphasised without suggesting it can be ordered.
- A hidden item never appears in public search, filters or featured sections.
- Allergens with status `not_provided` render the "ask staff" message, never an empty list.

### E5 — Menu import (upload and AI-assisted extraction)

**Requirements**
- FR-5.1 Upload PDF or images (JPEG/PNG/WebP/HEIC), multiple files per import, size and page limits **[R]** (e.g. 25 MB/file, 20 pages).
- FR-5.2 Extraction runs as a background job and produces a **draft import**, never menu records directly. **[C]**
- FR-5.3 Each extracted row stores the raw source text (verbatim price string, original-language text), page reference, and flags for uncertain/missing fields. **[C]**
- FR-5.4 Review UI: side-by-side source page and extracted rows; edit, accept, reject, merge rows; mark price uncertain. **[C]**
- FR-5.5 "Apply" creates categories and items from accepted rows. Item governed fields created this way have provenance `ai_extracted` and remain unverified until the owner verifies. **[C]**
- FR-5.6 Extracted ingredients/allergens are never marked verified automatically. **[C]**
- FR-5.7 Each run stores provider, model id, prompt version, duration, cost estimate and raw output. **[R]**
- FR-5.8 Extraction can be re-run; earlier runs are kept. **[R]**

**AC**
- No public or management menu record changes until "Apply" is invoked by an authorised user.
- Applying an import twice does not duplicate items (idempotent by import row).

### E6 — Content workflow (revisions, review requests, approvals)

**Requirements**
- FR-6.1 Governed item content is stored as **revisions**. An item points to its current approved revision; drafts never overwrite it. **[R]**
- FR-6.2 Revision states: `draft` → `internal_review` → `owner_review` → `approved` | `changes_requested` (→ `draft`), plus `superseded` and `discarded`. **[C]** states, **[R]** refinement (no `published` state on revisions; see `01` C10).
- FR-6.3 Review requests group many targets (item revisions, photo versions, translations) for one owner decision session. **[R]**
- FR-6.4 Owner can approve all, approve individually, or request changes with a comment per target. **[C]**
- FR-6.5 Approval records actor, channel (`in_app` | `recorded_on_behalf`), evidence (if on behalf), timestamp. **[C]** + **[D-12]**
- FR-6.6 Changes requested return the target to `draft` with the comment attached and notify the preparer. **[C]**
- FR-6.7 Owner receives a notification when a review request is waiting **[D-35]**.
- FR-6.8 Dietary/allergen verification is an owner-only permission. **[R]**

**AC**
- An `owner_review` revision is not visible on the public menu or in public preview links unless the preview is explicitly a draft preview.
- After "changes requested", the revision state is `draft`, the comment is retained, and the audit log contains the decision.

### E7 — Photography and media operations

**Requirements**
- FR-7.1 Photography jobs with intake type `restaurant_supplied` or `on_site`. **[C]**
- FR-7.2 On-site jobs: scheduled date/time, location notes, assigned photographer, status. **[C]**
- FR-7.3 Per-item photo tasks with states `awaiting_source` → `received` → `editing` → `preview_ready` → `client_review` → `approved` | `changes_requested` (→ `editing`). **[C]** (handover §7.4; `published` derived from publication) 
- FR-7.4 Each edit round is a photo version (source asset + edited asset + notes). All versions retained. **[C]**
- FR-7.5 Originals stored privately and never served publicly. **[C]**
- FR-7.6 On approval, the system generates public derivatives (WebP + JPEG fallback, several widths; AVIF **[D-30]**) and sets the item's primary photo. **[C]**
- FR-7.7 One primary photo per item. **[C]**
- FR-7.8 Image-integrity checklist shown to editors and recorded on each version (no added/removed ingredients, no portion enlargement, actual dish). **[R]**
- FR-7.9 Upload validation: size limit enforced at upload, magic-byte sniff, full decode with pixel limit, EXIF stripped on derivatives, HEIC accepted. **[C]** intent.
- FR-7.10 Photography job linked to a service order; rights status recorded (`company_held` / `transferred`). **[R]** Publication of unpaid photos **[D-22]**.
- FR-7.11 Client preview delivery: in-dashboard review, and optionally signed expiring preview links **[D-21]**.

**AC**
- The public menu only ever references derivative files of an approved photo version.
- Requesting changes on a photo version keeps that version and creates a new version on the next edit.

### E8 — Translations

**Requirements**
- FR-8.1 Locales: `en`, `kn`, `hi`, `ta`. **[C]** English is canonical **[D-17]**.
- FR-8.2 Translatable restaurant-entered text: item name **[D-18 transliteration policy]**, description, ingredients, portion text, category names, restaurant description, featured-section custom titles (if any).
- FR-8.3 Platform vocabulary (dietary labels, allergens, tags, UI strings, featured-section types) is translated once by the platform and reviewed. **[R]**
- FR-8.4 AI drafts translations per item and locale as a background job. **[C]**
- FR-8.5 Translation states: `draft_generated` → `internal_review` → `owner_review` → `approved` | `changes_requested`. **[C]** (no `published` state; see C10)
- FR-8.6 A translation is bound to the English revision it translates; when the English revision changes, the translation becomes **stale** and is not published. **[R]**
- FR-8.7 Internal reviewer per language recorded. **[R]**
- FR-8.8 Fallback when no approved translation exists **[D-18]** (recommend: per-field fallback to English, no machine text).
- FR-8.9 Manual language selector, always visible; choice remembered on the device. **[C]** No browser-language auto-detection. **[C]**

**AC**
- An unapproved or stale translation is never present in a publication snapshot.
- Switching to Tamil with no approved Tamil description shows the English description.

### E9 — Publishing

**Requirements**
- FR-9.1 Publication = immutable snapshot of approved governed content + current live fields + branding + template config, per restaurant, versioned. **[R]**
- FR-9.2 Content publish action by authorised users **[D-13]**. Live-field changes and approvals of owner-authored content trigger automatic re-publication (debounced, e.g. 5 s). **[R]**
- FR-9.3 Snapshot builder uses an explicit allow-list of public fields. **[R]**
- FR-9.4 Draft preview: authorised users can render an unsaved/unapproved snapshot through the same templates, clearly watermarked "Preview — not published". **[C]** (preview)
- FR-9.5 Publication history with who/when/what changed; ability to roll back to a previous publication. **[R]**
- FR-9.6 Unpublish (take menu offline) by admin. **[C]** (handover §15)

**AC**
- Snapshot JSON validated against a schema before being stored; invalid snapshot fails publication without affecting the live one.
- Price change appears on the public menu within the propagation target (default proposal 60 s).

### E10 — Public menu

**Requirements**
- FR-10.1 Resolved by host `{slug}.{menu-domain}`; unknown or unpublished slug shows a neutral "menu not found" page without leaking existence of drafts. **[C]**
- FR-10.2 Branded landing: logo, cover, description, featured sections, restaurant info, clear path to categories. **[C]**
- FR-10.3 Category navigation (sticky tabs/chips), grid or list per template. **[C]**
- FR-10.4 Client-side search over the snapshot; matches English and the active language. **[R]**
- FR-10.5 Filters: dietary class, category, price range, taste tags; only filters with at least one matching item are shown. **[C]** dimensions, **[D-19]** taxonomy.
- FR-10.6 Featured sections: bestsellers, chef's recommendations, new arrivals, today's specials, combos and offers; owner-configured membership and order; never computed from analytics. **[C]** "Offers" = section only, no discount pricing **[D-20]**.
- FR-10.7 Item detail (modal or page) with photo, name, price(s), description, ingredients, dietary labels, allergens, portion info. **[C]**
- FR-10.8 Language selector, visible on every screen. **[C]**
- FR-10.9 No cart, add buttons, quantity controls or anything implying online ordering. **[C]**
- FR-10.10 Graceful handling of missing photo (template placeholder, not a stock food image) and missing translation. **[C]**
- FR-10.11 Footer: privacy notice link, "Powered by" mark (**[D-38]**), allergen disclaimer.
- FR-10.12 Indexing policy **[D-34]**.

**AC**
- No network request from the public menu returns draft, hidden, archived or unapproved data (tested by inspecting the snapshot and API).
- Requesting `other-slug.{domain}` never returns data for another restaurant (host is the only tenant input).

### E11 — QR

**Requirements**
- FR-11.1 One permanent QR per restaurant. **[C]**
- FR-11.2 QR target URL **[D-03]** (recommend stable `/q/{code}` redirect).
- FR-11.3 Download as PNG (high resolution), SVG and a printable PDF table-tent/poster with the restaurant name. **[R]**
- FR-11.4 QR never changes with branding, template or (if D-03 adopted) slug changes. **[C]**

**AC**
- After changing template, branding and (if allowed) slug, the previously downloaded QR resolves to the same restaurant's menu.

### E12 — Analytics

**Requirements** (definitions per **[D-23]**)
- FR-12.1 Metrics: QR visits, total visits, unique visitors, most-viewed dishes, most-viewed categories, language preferences, daily/weekly/monthly traffic. **[C]**
- FR-12.2 Events collected: `menu_open` (with source `qr` | `direct`), `category_view`, `item_view`, `language_select`. Nothing else in Phase 1. **[R]**
- FR-12.3 No IP addresses, full user agents or personal identifiers stored with events. **[C]** intent.
- FR-12.4 Reporting time zone Asia/Kolkata **[D-23]**; daily aggregates; dashboard charts for day/week/month.
- FR-12.5 Bot filtering (known bot user agents excluded before storage).
- FR-12.6 Retention: raw events N days, aggregates longer **[D-23]**.
- FR-12.7 Each metric shows its definition in the dashboard.

### E13 — Subscription and service records

**Requirements**
- FR-13.1 Plan configured as data (name, price TBD, billing period, trial days = 7). No price constants in code. **[C]**
- FR-13.2 Subscription states: `not_started` → `trialing` → `active` | `expired`; `active` → `past_due` → `expired`; `cancelled`. **[R]**
- FR-13.3 Trial start trigger **[D-05]**.
- FR-13.4 Service orders for setup and photography; photography packages by item-count band (bands and prices TBD). **[C]**
- FR-13.5 Manual payment records (UPI, bank transfer, cash, etc.) entered by admin; no gateway in Phase 1 until D-39 is decided. **[R]**
- FR-13.6 Trial-ending reminders to owner and team. **[R]**
- FR-13.7 Public menu behaviour on expiry **[D-04]**.

### E14 — Platform operations

**Requirements**
- FR-14.1 Admin dashboard: restaurant list with onboarding status, work queues (extraction to review, photos to edit, translations to review, reviews awaiting owner), failed background jobs. **[C]**
- FR-14.2 Internal team accounts and roles. **[C]**
- FR-14.3 "Act within restaurant" mode for team with audit `actor = internal user, restaurant = X`. **[R]**
- FR-14.4 Audit log for important changes: actor, tenant, action, target, timestamp, before/after for governed fields, request id. **[C]** Viewable by admin; owners see their restaurant's log **[R]**.
- FR-14.5 Template and platform settings management (vocabularies, font catalog, plans). **[C]**
- FR-14.6 Work assignment **[D-40]** (recommend: simple assignee field on jobs/tasks in Phase 1).

## 6. Non-functional requirements

### 6.1 Public menu performance budget **[R]**
Measured on a mid-range Android device profile over a throttled "slow 4G" connection:

| Metric | Target |
|---|---|
| Largest Contentful Paint (landing) | ≤ 2.5 s |
| Total JS transferred (gzip) on first load | ≤ 120 KB |
| Snapshot JSON transferred (gzip), 150-item menu | ≤ 60 KB |
| Images | Lazy-loaded below the fold; responsive `srcset`; list thumbnails ≤ 30 KB each |
| Fonts | Only active script loaded; subset where possible |
| Price/availability propagation | ≤ 60 s from save |

### 6.2 Accessibility
WCAG 2.1 AA for the public menu; touch targets ≥ 44×44 px; dietary markers use shape + colour + text; supports system font scaling. **[C]** intent, **[R]** level.

### 6.3 Browser support
Last two major versions of Chrome Android, Safari iOS, Samsung Internet; in-app browsers launched by common QR scanners; dashboards: current Chrome, Safari, Edge, Firefox on desktop and mobile. **[R]**

### 6.4 Security **[C]** (handover §16)
RBAC; tenant isolation; secure upload validation; HTTPS everywhere (HSTS); rate limiting; secure sessions; audit logs; private originals; signed upload URLs; secrets in AWS Secrets Manager; least-privilege IAM; no passwords/tokens in logs. Details in `03-system-architecture.md` §10.

### 6.5 Reliability
RDS automated backups with point-in-time recovery; documented and rehearsed restore; S3 versioning on private bucket. RPO/RTO **[D-27]** (recommend RPO ≤ 15 min, RTO ≤ 4 h for pilot). Public menu availability target 99.5% monthly during pilot **[R]**.

### 6.6 Privacy
No customer accounts; minimal analytics; no personal data in analytics events; privacy notice on public menu; DPDP Act, 2023 review before launch (no compliance claims until reviewed). **[C]**

### 6.7 Observability
Structured JSON logs with request ID, tenant ID and actor ID; error tracking (**[D-26]**); uptime monitoring of public menu and APIs; alert on job failures. **[C]** intent.

### 6.8 Maintainability **[C]**
Typed API contract (OpenAPI) shared with frontends; validated inputs; migrations; automated tenant-isolation and permission tests; developer setup docs.

## 7. Assumptions (to be confirmed)

1. Pilot restaurants have fewer than ~300 items each, so the whole menu can be one client-side snapshot. **[R]**
2. INR is the only currency.
3. The internal team is small (≤ 10 people) during the pilot.
4. Email is acceptable for invitations and password reset during pilot (see D-36).
5. All pilot restaurants are in Bengaluru, time zone Asia/Kolkata.

## 8. External dependencies
Domain registration (D-01), AWS account, email sending (Amazon SES in `ap-south-1`, needs production access), AI provider account (D-25), legal review for privacy notice, photo-rights terms and allergen disclaimer.
