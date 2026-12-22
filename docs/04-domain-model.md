# 04 — Domain Model, State Machines and Permissions

Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Legend:** **[C]** confirmed · **[R]** technical recommendation (implementation detail, not a founder decision).

---

## 1. Modules and entity ownership

| Module | Owns |
|---|---|
| identity | User, Session, AuthToken, TotpFactor, RecoveryCode |
| authz | Capability (code registry), Role, RoleCapability, InternalAccessPolicy, InternalRestaurantAssignment |
| tenancy | Restaurant, RestaurantProfile, Membership, InternalRoleAssignment, SlugHistory (old slugs redirect, never reused) |
| catalog | Menu, Category, Item (structure + fast-update fields), ItemPriceEntry, FeaturedSection (later) |
| content | ItemRevision, ReviewRequest, ReviewTarget, Approval |
| branding | BrandingRevision, MenuTemplate |
| media | MediaAsset, MediaRendition |
| photography | PhotographyJob, PhotoTask, PhotoVersion, PhotoServiceRecord |
| publishing | Publication (baseline), PublicationItem, PublicSnapshot |
| qr | QrCode |
| billing | Plan, TrialRecord/Subscription |
| audit | AuditLog (domain events) |
| translation | RestaurantLanguageApprover, Translation (of an item, a category name or a custom price label), platform vocabulary labels (thin release, D-53) |
| later | MenuImport, analytics |

## 2. Glossary

- **Restaurant** — the tenant; one outlet. **[C]**
- **Capability** — a single permitted action checked by the backend. **[C]** D-07
- **Role** — a named set of capabilities: restaurant roles Owner, Manager, Staff; internal roles Platform Owner, Menuly Admin, Photographer, Support. **[C]** D-41, D-41a
- **Fast-update field** — price entries, availability, unavailable display mode, visibility of baseline items and categories and tax display; public through fast updates. **[C]** D-63, D-44, D-106
- **Offer** — a display-only discount on an item: original price, offer price, optional validity dates; governed content; hidden automatically after it expires. **[C]** D-20. An offer is attached to one price entry by that entry's ID, not by its position **[R]**.
- **Dietary class and attributes** — veg, non-veg or egg; plus "Jain-friendly" and "Vegan" attributes set only on restaurant confirmation, recorded by the restaurant's approval or by an internal approval on its behalf with evidence. **[C]** D-16, D-101
- **Governed content** — content needing approval before publication: item name, description, ingredients, dietary/allergen information, portion, photographs, translations, branding. The Owner or a Manager approves, or the Platform Owner or a Menuly Admin on their behalf with evidence of the restaurant's agreement; translations in languages the restaurant did not select are approved by Menuly. **[C]** D-10, D-51, D-101
- **Canonical language** — English; Kannada, Hindi and Tamil are translations of it. **[C]** D-17
- **Outdated translation** — an approved translation whose own English text (name, description, ingredients, portion) changed; a price, offer, dietary or allergen change does not count. It is approved again before publication, and English is shown meanwhile. **[C]** D-17, D-18, D-111
- **Platform Owner / Menuly Admin / Photographer / Support** — internal roles (D-41, D-41a, D-50).
- **Paid-lapse grace** — 7 days after a paid subscription lapses during which the menu stays live and the owner is notified; then the menu pauses. **[C]** D-04
- **Revision** — an immutable-once-submitted version of governed content, identified by ID and content hash.
- **Approval** — a recorded decision that a specific revision (by hash) is accepted. Never publishes. It carries the approver, its capacity (`restaurant_approver`, `menuly_on_behalf`, `platform_owner_own_edit`), the channel (`in_app_save_and_approve`, `in_app_review`, `external_recorded`, `internal_on_behalf`) and, for an external or on-behalf approval and for a Platform Owner's own edit that sets or changes dietary or allergen data (D-109), evidence: method (WhatsApp, phone, in person, email), who agreed, when, and a note of 1 to 2,000 characters. **[C]** D-108
- **External approval** — an Owner or Manager approval given outside the app and recorded by an internal employee with evidence. **[C]** D-12. It is never recorded for a revision that sets or changes dietary or allergen data, nor by an employee who edited the revision. **[C]** D-12, D-110. An internal approval on the restaurant's behalf (Platform Owner or Menuly Admin) always carries the evidence of the restaurant's agreement, dietary and allergen data included. **[C]** D-101
- **Published baseline** — what an explicit full publish froze. **[C]** D-62
- **Public snapshot** — the public document rendered from one baseline plus current fast-update fields.

## 3. Core relationships

```mermaid
erDiagram
  RESTAURANT ||--o{ MEMBERSHIP : has
  USER ||--o{ MEMBERSHIP : holds
  ROLE ||--o{ MEMBERSHIP : grants
  ROLE ||--o{ ROLE_CAPABILITY : contains
  RESTAURANT ||--o{ MENU : has
  MENU ||--o{ CATEGORY : contains
  CATEGORY ||--o{ ITEM : contains
  ITEM ||--|{ ITEM_PRICE_ENTRY : "priced by (unless on request)"
  ITEM ||--o{ ITEM_REVISION : versions
  ITEM ||--o| ITEM_REVISION : approved_revision
  RESTAURANT ||--o{ BRANDING_REVISION : versions
  RESTAURANT ||--o{ PHOTOGRAPHY_JOB : has
  PHOTOGRAPHY_JOB ||--o{ PHOTO_TASK : contains
  PHOTO_TASK }o--|| ITEM : for
  PHOTO_TASK ||--o{ PHOTO_VERSION : iterations
  PHOTO_VERSION }o--|| MEDIA_ASSET : source
  PHOTO_VERSION }o--o| MEDIA_ASSET : edited_master
  MEDIA_ASSET ||--o{ MEDIA_RENDITION : renditions
  RESTAURANT ||--o{ REVIEW_REQUEST : has
  REVIEW_REQUEST ||--o{ REVIEW_TARGET : includes
  REVIEW_TARGET ||--o| APPROVAL : decided_by
  RESTAURANT ||--o{ PUBLICATION : baselines
  PUBLICATION ||--o{ PUBLICATION_ITEM : freezes
  PUBLICATION ||--o{ PUBLIC_SNAPSHOT : renders
  RESTAURANT ||--o| PUBLIC_SNAPSHOT : current
  RESTAURANT ||--|| QR_CODE : has
```

## 4. Key modelling decisions

1. **Item = identity + structure + fast-update fields.** `menu_items` holds category, order, availability, unavailable display rule, visibility, `price_mode` (`listed` | `on_request`), and pointers to the latest **approved** revision. Price entries live in `menu_item_price_entries` (1..N, display-only). **[C]** D-14
2. **Governed content in revisions.** Each revision has a content hash (SHA-256 of its canonical JSON). Approvals reference revision ID + hash. Editing creates a new revision; approval never carries over. **[C]** D-11
3. **Approval ≠ publication.** `approved_revision_id` on the item says what is approved. What is public is decided only by the current **baseline** (`publication_items` rows freeze revision, photo version and price-display data). **[C]** D-13, D-62
4. **Fast updates use the baseline.** A public snapshot = render(current baseline, current fast-update fields of items in that baseline). **[C]** D-63
5. **Allergen state has three explicit values**: `contains`, `none_confirmed`, `not_provided` (default). Codes only with `contains`. **[C]** D-16
6. **Branding is revisioned** like item content (`branding_revisions`), approved by the Owner or a Manager and published by the team. **[C]** D-10
7. **External approvals separate approver from recorder.** `approver_user_id` is the Owner or a Manager, an internal approver for translations the team approves, or the Platform Owner or Menuly Admin approving on the restaurant's behalf (D-101); `recorded_by_user_id` is the employee. An on-behalf approver and the recorder of an external approval are never one of the revision's editors (D-110); a revision made after changes were requested keeps the earlier editors. Evidence is mandatory for every external or on-behalf approval. A Platform Owner's own edit is approved by the Platform Owner with the capacity `platform_owner_own_edit`, only when they are the revision's only editor, and carries evidence only when it sets or changes dietary or allergen data (D-101 (h), D-109); "never the editor" does not apply to it. In a language Menuly approves, the approver of a translation may be its translator (D-112). **[C]** D-12, D-101, D-109, D-110, D-112
8. **Photo renditions are released at publish.** Approved renditions stay private until a baseline includes that photo version. **[R]** implementing D-62
9. **Capabilities, not roles, in code.** **[C]** D-07
10. **Every tenant row carries `restaurant_id`.**

## 5. State machines

Transitions not listed are rejected by the service layer. Each transition writes a domain event (doc 09).

### 5.1 Item revision (governed content)

```mermaid
stateDiagram-v2
  [*] --> draft
  draft --> internal_review: submit (team, optional)
  draft --> awaiting_approval: submit (Owner, Manager or team)
  internal_review --> draft: team returns
  internal_review --> awaiting_approval: team sends to Owner or Manager
  draft --> approved: "Save Changes & Approve" (Owner or Manager; Platform Owner for their own edit, D-109)
  awaiting_approval --> approved: Owner or Manager approves in-app, or an external or on-behalf approval is recorded with evidence (D-101)
  awaiting_approval --> changes_requested: Owner or Manager requests changes, or the team on their behalf with evidence (comment required; D-101)
  approved --> superseded: newer revision of same item approved
  draft --> discarded: withdraw
  internal_review --> discarded: withdraw (team)
  awaiting_approval --> discarded: withdraw (team)
  changes_requested --> discarded: withdraw, or the next save makes a new revision
```

A revision with changes requested is never edited: the next save makes a new revision from the saved content, based on it, with its editors plus the saver, and discards it. A save on a revision in `internal_review` or `awaiting_approval` is refused. The restaurant withdraws a `draft` or `changes_requested` revision, the team any open revision; neither while the revision is a pending target of a sent review request.

There is no `published` state: a revision is published when the current baseline references it.

### 5.2 Branding revision
Same states and rules as 5.1 (Owner or Manager approval, or on-behalf approval with evidence, D-101; team publish).

### 5.3 Review request
`draft → sent_to_owner → (completed | partially_completed)`; `draft | sent_to_owner → cancelled`. A sent request closes when no target is pending: `completed` when no target had changes requested, otherwise `partially_completed`. A target is decided `approved` or `changes_requested`; when its item (or category) is archived while the request is sent, it is set aside as `item_archived` and needs no decision (the founder's decision of 2026-12-20; archiving is allowed at any time, FR-4.13). A translation whose English changes while it waits is set aside as `source_changed` (D-111); both count as set aside, so the request still closes. A request with a `locale` holds translations of that language only (D-113): it is created and sent in one step, so it has no draft, and cancelling it returns its waiting translations to `checked`. It stays decidable when the language selection changes after the send.

### 5.4 Photography job **[C]** D-66, D-99
`requested → scheduled (on_site) → in_progress → in_review → completed`; non-completed → `cancelled`. Intake `restaurant_supplied`, `on_site` or `ai_generated` (the team creates AI images with an outside tool for items without an original photo).

### 5.5 Photo task
`awaiting_source → received → editing → preview_ready → client_review → approved | changes_requested (→ editing)`; `approved → editing` for a replacement; `awaiting_source | received → cancelled`.

### 5.6 Publication (baseline) and public snapshot
- Baseline: `building → active | failed`; an `active` baseline becomes `superseded` when a newer one activates; rollback makes a superseded baseline `active` again (recorded as a new activation event). Rows are never edited.
- Public snapshot: created `live`; becomes `replaced` when a newer one goes live. Never edited.

### 5.7 Restaurant
`onboarding → active (first successful full publish) → paused ⇄ active`; `active | paused → churned` (manual, Menuly Admin) `→ active` (reactivation by a Menuly Admin). When paused (e.g. after trial expiry), the QR and subdomain show a neutral paused page, the restaurant dashboard is read-only, and data and photos are kept; reactivation restores the latest public snapshot without rebuilding **[C]** D-04. The pause is automatic (trial end at day 30, or end of the paid-lapse grace); after the recovery period the restaurant stays `paused` and restaurant users lose dashboard access (sessions revoked; login shows a paused notice); a Menuly Admin can reactivate it, which restores access **[C]** D-04. No destructive transition exists in Phase 1 (D-31). `churned` is set only manually by a Menuly Admin, with a reason, when a restaurant leaves; it behaves like `paused` after the recovery period (neutral paused page, no restaurant dashboard access, data kept), and a Menuly Admin can reactivate (`churned → active`) **[C]** D-31. Pilot restaurants follow the same rule: the menu pauses at day 30 unless a subscription is recorded **[C]** D-04, D-93.

### 5.8 Trial and subscription **[C]** D-05, D-04
`not_started → trialing` at first successful full publish (30 days, never restarted, **no extensions**) `→ trial_ended` automatically at day 30 (menu paused, dashboard read-only) `→ active` on a recorded subscription within or after the 30-day recovery period. After the recovery period the state stays `trial_ended` (menu paused, no restaurant dashboard access, D-04); a Menuly Admin can reactivate on subscription. Paid subscription: `active → grace` when the paid period lapses (7 days, menu live, owner notices) `→ lapsed` (menu paused, dashboard read-only; same recovery rules) `→ active` on renewal. Payments are recorded manually (D-39). **[C]** D-04

### 5.9 Translation (thin release, D-53)
`draft → checked` (Menuly's check, D-64) `→ approved` in a language Menuly approves (the approval is also the check, D-112), or `→ awaiting_approval → approved | changes_requested` in a language the restaurant selected (D-51, D-113). In such a language the Platform Owner's own text, with no other editor, is approved directly (D-13, D-101 (h)), and an approval given outside the app is recorded on the request (D-12, D-110). An edit returns a checked translation to `draft`; text that was sent is never changed, a new row replaces it (D-11). `changes_requested`, `draft` and `checked` rows can be `discarded`. A change of a subject's own English text, by an approval, a save and approve or a category rename, makes an approved translation `outdated` in the same transaction and returns a `checked` or waiting one to `draft`; a price, offer, dietary, allergen or order change does not (D-111). Going back to the earlier wording does not approve it again: "Still correct" or a new translation does, and the old one becomes `superseded`. Only an `approved` translation written for the current English of a subject still on the menu can be published. **[C]** D-17. Drafts are prepared by the team until an AI provider is chosen (D-25); AI drafts never auto-publish. An unapproved or outdated translation is never published; the item shows English in that language **[C]** D-18.

## 6. Permission matrix (**[C]** D-41, D-41a)

Capabilities are checked individually; the tables show the predefined sets. Confirmed by D-41: Owner and Manager have the same full restaurant access, including pricing, members, approval of all governed content and publishing approval; **Staff update availability (and the unavailable display rule) and prices**, and cannot publish, approve or edit governed content; Menuly Admin publishes **only after approval** by the Owner or a Manager or on their behalf with evidence (D-101), and cannot bypass it. Confirmed by D-41a: four internal roles with narrow scopes for Photographer and Support. Cells marked **[R]** are technical recommendations inside that model.

### 6.1 Internal roles **[C]** D-41a, D-50

| Capability | Platform Owner | Menuly Admin | Photographer | Support |
|---|:-:|:-:|:-:|:-:|
| Access all restaurants (D-08) | ✓ | ✓ | assigned jobs only | ✓ (read) |
| Create restaurants, set their kind (D-105) and assignee (D-40, **[R]**), invite owners | ✓ | ✓ | ✗ | ✗ |
| Create and change slugs (D-02) | ✓ | ✓ | ✗ | ✗ |
| Edit a restaurant's contact details, address and maps link (basic fields, D-44, D-101) | ✓ | ✓ | ✗ | ✗ |
| Manage internal users, roles, 2FA resets and recovery (D-50) | ✓ | ✗ | ✗ | ✗ |
| Templates, vocabularies, plans, platform settings | ✓ | [R] not granted | ✗ | ✗ |
| Edit item drafts, categories, structure | ✓ | ✓ | ✗ | ✗ |
| Update prices/availability on a restaurant's request (audited) | ✓ | ✓ | ✗ | ✓ |
| Prepare branding drafts | ✓ | ✓ | ✗ | ✗ |
| Fast updates on a restaurant: unavailable display rule (including hide), item and category visibility, tax display (D-44, D-101, D-106) | ✓ | ✓ | ✗ | ✗ |
| Manage a restaurant's members (invite, change roles, remove; never the Owner, D-41, D-101) | ✓ | ✓ | ✗ | ✗ |
| Approve governed content on a restaurant's behalf, including dietary and allergen data, and approve or request changes on reviews, with evidence (D-101) | ✓ | ✓ | ✗ | ✗ |
| Approve their own edit without a separate approval; dietary and allergen data with evidence (D-101 (h), D-109) | ✓ | ✗ | ✗ | ✗ |
| Approve translations in restaurant-selected languages on a restaurant's behalf, with evidence (D-101) | ✓ | ✓ | ✗ | ✗ |
| Approve branding on a restaurant's behalf, with evidence (D-101) | ✓ | ✓ | ✗ | ✗ |
| Approve photos, including AI-generated images, on a restaurant's behalf, with evidence (D-101) | ✓ | ✓ | ✗ | ✗ |
| Set "Jain-friendly" / "Vegan" attributes on a restaurant's behalf, with evidence (D-101) | ✓ | ✓ | ✗ | ✗ |
| Select the languages the restaurant will approve, on its behalf (D-51, D-101) | ✓ | ✓ | ✗ | ✗ |
| Upload restaurant-supplied photos and record usage-rights evidence on a restaurant's behalf (D-22, D-101) | ✓ | ✓ | ✗ | ✗ |
| Photography jobs; upload sources, edited versions and AI-generated images (D-99); integrity checklist | ✓ | ✓ | ✓ (assigned jobs) | ✗ |
| Review content and translations (D-41) | ✓ | ✓ | ✗ | ✗ |
| Create/send review requests | ✓ | ✓ | ✗ | ✗ |
| Record external Owner or Manager approvals with evidence (D-12) | ✓ | ✓ | ✗ | ✗ |
| Approve translations in languages the restaurant did not select (D-51) | ✓ | ✓ | ✗ | ✗ |
| **Publish / roll back** — only approved content (D-13, D-41, D-101) | ✓ | ✓ | ✗ | ✗ |
| Pause and reactivate a menu (D-04, D-101) | ✓ | ✓ | ✗ | ✗ |
| Transfer restaurant ownership, with evidence (D-41) | ✓ | ✓ | ✗ | ✗ |
| Trial dates, service, payment and rights records (D-22, D-39) | ✓ | ✓ | ✗ | read |
| Record a founder-approved D-22 exception | ✓ (founder approval evidence required) | records only, with founder approval evidence | ✗ | ✗ |
| View audit log | ✓ | ✓ | ✗ | ✓ |

**[R]** (code mapping; D-101 decides the parts marked with it). The Platform Owner holds every capability of this table; the Menuly Admin holds every row except the Platform Owner's four (internal users and 2FA resets, platform settings, approving their own edit). Internal work on a restaurant has its own capabilities (named `restaurants.*`): the Platform Owner and Menuly Admin can make every change and fast update an Owner or Manager can make to a restaurant's details, but hold no restaurant-role capability, so every approval they give on a restaurant's behalf is its own capability, requires the evidence of the restaurant's agreement, and publication stays approval-gated (D-13, D-41; D-101), except that a Platform Owner's own edit needs no separate approval and a Menuly Admin's own edit is approved by the Owner or a Manager, in the app (D-101). Ownership transfer is held by the Platform Owner and Menuly Admin (D-101). Support holds only price and availability updates among these (D-41a). A row has one capability, except these rows, which have one capability per action because the actions differ in who holds them or in read versus write: internal users and 2FA resets, publish and roll back, content and translation review, price and availability on request, the three fast updates (unavailable rule, visibility, tax display), photo upload and rights evidence, billing records view and manage, photography job and version upload, and pause and reactivate (both held by the Platform Owner and Menuly Admin). Each approval-on-behalf row (governed content and reviews, translations, branding, photos, Jain-friendly and Vegan attributes) and member management is its own capability; the Owner changes only through ownership transfer. The Menuly Admin's pause and reactivation are built in T11. The automatic pause (D-04) is performed by the worker, not by a role. Photographer and Support never publish, approve, or edit governed content; Photographer never changes prices.

### 6.2 Restaurant roles

| Capability | Owner | Manager | Staff |
|---|:-:|:-:|:-:|
| View dashboard, menu, preview | ✓ | ✓ | ✓ |
| Update availability | ✓ | ✓ | ✓ |
| Unavailable display rule (fast update, D-44) | ✓ | ✓ | ✓ |
| Update price entries and price on request | ✓ | ✓ | ✓ (D-41) |
| Tax display setting and the restaurant's unavailable default (fast update, D-44, D-107) | ✓ | ✓ | ✗ |
| Hide or show categories and items already in the published baseline (fast update, D-44, D-106; emergency path D-94) | ✓ | ✓ | ✗ (**[C]** categories D-106, items D-94) |
| Reorder items/categories, manage categories | ✓ | ✓ | ✗ |
| Create items (structure) | ✓ | ✓ | ✗ |
| Edit governed content (incl. offers, D-20): "Save as Draft" / submit for approval | ✓ | ✓ | ✗ |
| "Save Changes & Approve"; approve/request changes on reviews | ✓ | ✓ | ✗ |
| Select the languages the restaurant will approve (D-51) | ✓ | ✓ | ✗ |
| Approve translations in restaurant-selected languages | ✓ | ✓ | ✗ |
| Edit branding drafts | ✓ | ✓ | ✗ |
| Approve branding | ✓ | ✓ | ✗ |
| Upload restaurant-supplied photos | ✓ | ✓ | ✗ |
| Approve photos, including AI-generated images (D-99) | ✓ | ✓ | ✗ |
| See photo source tags, the "AI image" badge and the list of items without an original photo (D-99) | ✓ | ✓ | ✓ |
| Confirm usage rights for restaurant-supplied photos, with evidence (D-22) | ✓ | ✓ | ✗ |
| Set "Jain-friendly" / "Vegan" attributes (approval of governed content, D-16) | ✓ | ✓ | ✗ |
| Choose dashboard UI language (English / Kannada, D-28): a per-user setting of every signed-in user, internal users included, not a capability (D-101) | ✓ | ✓ | ✓ |
| Download QR | ✓ | ✓ | ✓ |
| Manage members (invite, change roles, remove; never the Owner, D-41) | ✓ | ✓ | ✗ |
| Edit contact details, address and maps link (basic fields, D-44) | ✓ | ✓ | ✗ |
| View trial/subscription status | ✓ | ✓ | ✗ |
| View restaurant audit history | ✓ | ✓ | ✗ |
| Publish | — | — | — (internal only, D-13) |

The dashboard UI languages are English, Kannada, Hindi and Tamil (D-28). The row above names the two that are built; the row and the test that quotes it change in Four languages.

While a restaurant is paused after trial expiry or after a paid lapse's grace, every restaurant role is read-only (D-04). After the recovery period ends, or when the restaurant is `churned`, restaurant users have no dashboard access (D-04 and D-31). The Owner receives a daily email digest of the price changes made by anyone else (Staff, Managers and the Menuly team: Support, Menuly Admin, Platform Owner), only on days with such changes (D-41).

Invariants: exactly one Owner per restaurant; a Manager cannot remove, demote or replace the Owner; ownership transfer is an internal action by a Platform Owner or Menuly Admin (capability `members.ownership_transfer`), with evidence of at most 2,000 characters **[R]**, audited; the former Owner becomes a Manager and the restaurant keeps exactly one Owner (D-41, D-101); an Owner cannot remove their own role.

## 7. Domain invariants (tested)

1. Every tenant row's `restaurant_id` equals its parent's.
2. `approved_revision_id` references an `approved` revision of the same item.
3. A public snapshot contains only content referenced by its baseline; no draft, `awaiting_approval`, `changes_requested`, or approved-but-not-in-baseline revision ever appears.
4. A fast-update render never changes governed fields relative to its baseline.
5. Hidden and archived categories, hidden and archived items, and `hide`-when-unavailable items are absent from the public snapshot.
6. `allergen_state = not_provided` is never rendered as "none"; codes exist only with `contains`.
7. Every approval has an approver; an external approval has evidence and a recorder different from the approver; a revision that sets or changes dietary or allergen data is approved by the Owner or a Manager, or on their behalf by the Platform Owner or Menuly Admin with evidence (D-12, D-101); an internal approval without evidence is refused; an approval on behalf is by a Platform Owner or Menuly Admin other than any editor of the revision, the recorder of an external approval is not an editor either (D-110), and a Platform Owner's own edit is approved by the Platform Owner alone, with evidence only for dietary or allergen data (D-101, D-109).
8. Published images are only renditions of photo versions referenced by some baseline.
9. `first_published_at` is set once and never changes; trial end = `first_published_at + plan.trial_days`.
10. One QR code per restaurant with `revoked_at IS NULL`; codes are never reassigned.
11. Audit rows are never updated or deleted by the application.
12. No capability check is written as a role-name comparison (lint rule).
13. A slug is unique across current and retired slugs; a retired slug is never assigned again (D-02).
14. An item has at most six price entries; `price_mode = on_request` has none (D-43).
15. A photo version is published only if its payment and usage-rights requirements are met, or a founder-approved exception is recorded (D-22).
16. A public snapshot never contains a translation that is not approved or is outdated (D-17, D-18).
17. Staff hold only availability, unavailable-display-rule and price-update capabilities among write capabilities; Photographer and Support hold no publish, approve or governed-content capability (D-41, D-41a).
18. Every governed change in a publication has Owner or Manager approval (or an on-behalf approval with evidence, D-101), except translations in languages the restaurant did not select, which Menuly approves (D-10, D-13, D-51), and the Platform Owner's own edit, which needs no separate approval (D-101 (h)). Fields that need no approval (D-44: category names, order, featured sections, contact details) and fast-update fields (D-63) are published without it.
19. An offer appears in a public snapshot only if it is in the baseline and the render time is inside its validity window; an offer price is above ₹0 (D-20, D-43) and below the original price **[R]**. An offer references its price entry by ID; a fast update changes entries in place and keeps their IDs, and an offer whose entry was removed or whose price is no longer above the offer price is not rendered and is flagged for review **[R]**.
20. A paused restaurant's public snapshot is the paused page and carries `noindex`; menus are never paused manually by restaurant roles (D-04, D-34).
21. No restaurant user holds a dashboard session for a restaurant whose recovery period has ended or that is `churned` (D-04, D-31).
22. A restaurant user with an enrolled TOTP factor has no session with access to restaurant endpoints before the second factor is verified (D-36).
23. Every photo version has a source (`restaurant_original`, `menuly_original` or `ai_generated`); the public snapshot never carries it, so no AI label appears on the public menu (D-99).
24. An `ai_generated` photo version is submitted only with its AI integrity checklist complete: matches the dish description, no ingredient the dish does not contain, closely resembles the actual dish (D-99).
25. An Owner invitation never makes a second Owner: it is refused when an active Owner exists, when it is sent and again when it is accepted (the accept takes the restaurant's member lock; the unique index is the last guard, never the one that fires). At most one Owner invitation is pending per restaurant.

## 8. Domain events
The authoritative event catalogue is [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md) §4.
