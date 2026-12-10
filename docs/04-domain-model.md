# 04 — Domain Model, State Machines and Permissions

**Last updated:** 2026-12-10, after the founder's second consolidated response and corrections (statuses per `07-decision-register.md`).
**Legend:** **[C]** confirmed · **[R]** recommendation · **[D-xx]** open decision.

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
| translation | RestaurantLanguageApprover, ItemTranslation, TextTranslation (thin release, D-53) |
| cdn | CdnInvalidation (targeted emergency purge, D-46) |
| later | MenuImport, analytics |

## 2. Glossary

- **Restaurant** — the tenant; one outlet. **[C]**
- **Capability** — a single permitted action checked by the backend. **[C]** D-07
- **Role** — a named set of capabilities (Owner, Manager, Staff; internal roles). **[C]**
- **Fast-update field** — price entries and availability; public through fast updates. **[C]** D-63. Further fields per the open classification D-44a.
- **Governed content** — content needing approval before publication: item name, description, ingredients, dietary/allergen information, portion, photographs, translations, branding. The owner approves; translations in languages the owner did not select are approved by Menuly. **[C]** D-10, D-51
- **Canonical language** — English; Kannada, Hindi and Tamil are translations of it. **[C]** D-17
- **Outdated translation** — a translation whose English source changed; it must be re-approved before publication, and English is shown meanwhile. **[C]** D-17, D-18
- **Menuly Admin / Platform Owner** — internal roles (D-41, D-50).
- **Revision** — an immutable-once-submitted version of governed content, identified by ID and content hash.
- **Approval** — a recorded decision that a specific revision (by hash) is accepted. Never publishes.
- **External approval** — an owner approval given outside the app and recorded by an internal employee with evidence. **[C]** D-12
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
6. **Branding is revisioned** like item content (`branding_revisions`), approved by the owner and published by the team. **[C]** D-10
7. **External approvals separate approver from recorder.** `approver_user_id` is always the owner (or, for translations the team approves, an internal approver); `recorded_by_user_id` is the employee; evidence is mandatory. **[C]** D-12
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
  draft --> owner_review: submit (manager/staff/team)
  internal_review --> draft: team returns
  internal_review --> owner_review: team sends to owner
  draft --> approved: owner "Save Changes & Approve"
  owner_review --> approved: owner approves (in-app) or external approval recorded with evidence
  owner_review --> changes_requested: owner requests changes (comment required)
  changes_requested --> draft: preparer revises (new revision)
  approved --> superseded: newer revision of same item approved
  draft --> discarded
  internal_review --> discarded
```

There is no `published` state: a revision is published when the current baseline references it.

### 5.2 Branding revision
Same states and rules as 5.1 (owner approval; team publish).

### 5.3 Review request
`draft → sent_to_owner → (completed | partially_completed)`; `draft | sent_to_owner → cancelled`.

### 5.4 Photography job **[C]** D-66
`requested → scheduled (on_site) → in_progress → in_review → completed`; non-completed → `cancelled`.

### 5.5 Photo task
`awaiting_source → received → editing → preview_ready → client_review → approved | changes_requested (→ editing)`; `approved → editing` for a replacement; `awaiting_source | received → cancelled`.

### 5.6 Publication (baseline) and public snapshot
- Baseline: `building → active | failed`; an `active` baseline becomes `superseded` when a newer one activates; rollback makes a superseded baseline `active` again (recorded as a new activation event). Rows are never edited.
- Public snapshot: created `live`; becomes `replaced` when a newer one goes live. Never edited.

### 5.7 Restaurant
`onboarding → active (first successful full publish) → paused ⇄ active → churned`. When paused (e.g. after trial expiry), the QR and subdomain show a neutral paused page, the restaurant dashboard is read-only, and data and photos are kept; reactivation restores the latest public snapshot without rebuilding **[C]** D-04. How the pause is triggered **[D-04a]**; state after the recovery period **[D-04b]**. No destructive transition exists in Phase 1.

### 5.8 Trial and subscription **[C]** D-05, D-04
`not_started → trialing` at first successful full publish (30 days, never restarted) `→ trial_ended` at day 30 (menu paused, dashboard read-only) `→ active` on subscription within or after the 30-day recovery period. Recovery-period end is recorded. Pause trigger and extensions **[D-04a]**; state after the recovery period **[D-04b]**; lapsed paid subscriptions need their own policy **[D-04c]**.

### 5.9 Translation (thin release, D-53)
`draft → internal_review → awaiting_approval → approved | changes_requested (→ internal_review)`; `stale` ("potentially outdated") when the English source changes, after which it must be reviewed and approved again **[C]** D-17. Drafts are prepared by the team until an AI provider is chosen (D-25); AI drafts never auto-publish. Approver: the owner for the languages the owner selected; otherwise Menuly **[C]** D-51. An unapproved or outdated translation is never published; the item shows English in that language **[C]** D-18.

## 6. Permission matrix (**[C]** D-41; open parts marked)

Capabilities are checked individually; the tables show the predefined sets. Confirmed by D-41: Owner has full restaurant access including pricing, users, approvals and publishing approval; Manager manages menu, prices, availability and photos and cannot publish; Staff updates availability and permitted menu details only and **cannot change prices or publish**; Menuly Admin publishes **only after Owner approval** and cannot bypass it. Cells marked **[R]** are recommendations inside that model.

### 6.1 Internal roles (D-41, D-50; seeding **[D-41a]** open)

| Capability | Platform Owner | Menuly Admin |
|---|:-:|:-:|
| Access all restaurants (D-08) | ✓ | ✓ |
| Create restaurants, invite owners | ✓ | ✓ (D-41 "restaurant setup") |
| Create and change slugs (D-02) | ✓ | ✓ |
| Manage internal users, roles, 2FA resets and recovery (D-50) | ✓ | |
| Templates, vocabularies, plans, platform settings | ✓ | [R] |
| Edit item drafts, categories, structure | ✓ | ✓ |
| Update prices/availability on behalf of a restaurant | ✓ | ✓ [R] |
| Prepare branding drafts | ✓ | ✓ |
| Photography jobs; upload sources and edited versions | ✓ | ✓ |
| Review content and translations (D-41) | ✓ | ✓ |
| Create/send review requests | ✓ | ✓ |
| Record external owner approvals with evidence (D-12) | ✓ | ✓ [R] (D-41a) |
| Approve translations in languages the owner did not select (D-51) | ✓ | ✓ [R] (D-41a) |
| **Publish / roll back** — only content the Owner approved (D-13, D-41) | ✓ | ✓ |
| Pause / resume a menu (D-04) | ✓ | ✓ [R] (D-41a; trigger D-04a) |
| Targeted emergency CDN purge, audited (D-46) | ✓ | ✓ |
| Trial dates, service, payment and rights records (D-22) | ✓ | ✓ |
| Record a founder-approved D-22 exception | ✓ (founder approval evidence required) | records only, with founder approval evidence |
| View audit log | ✓ | ✓ |

Narrower internal roles (photographer, support) are not seeded in Phase 1 **[R]**; they can be added later as data (D-07).

### 6.2 Restaurant roles

| Capability | Owner | Manager | Staff |
|---|:-:|:-:|:-:|
| View dashboard, menu, preview | ✓ | ✓ | ✓ |
| Update availability | ✓ | ✓ | ✓ |
| Unavailable display rule (classification D-44a) | ✓ | ✓ | ✓ [R] |
| Update price entries and price on request | ✓ | ✓ | **✗** (D-41) |
| Tax display setting (classification D-44a) | ✓ | ✓ [R] | ✗ |
| Other "permitted menu details" | — | — | **[D-41b]** open |
| Reorder items/categories, manage categories | ✓ | ✓ | ✗ |
| Create items (structure) | ✓ | ✓ | ✗ |
| Edit governed content: "Save as Draft" / submit for approval | ✓ | ✓ | ✗ unless D-41b permits |
| "Save Changes & Approve"; approve/request changes on reviews | ✓ | ✗ | ✗ |
| Select the languages the owner will approve (D-51) | ✓ | ✗ | ✗ |
| Approve translations in owner-selected languages | ✓ | ✗ | ✗ |
| Edit branding drafts | ✓ | ✓ [R] | ✗ |
| Approve branding | ✓ | ✗ | ✗ |
| Upload restaurant-supplied photos | ✓ | ✓ | ✗ |
| Confirm rights for restaurant-supplied photos (D-22a) | ✓ [R] | ✗ | ✗ |
| Download QR | ✓ | ✓ | ✓ |
| Manage members (users) | ✓ | ✗ | ✗ |
| View trial/subscription status | ✓ | ✗ | ✗ |
| View restaurant audit history | ✓ | ✗ | ✗ |
| Publish | — | — | — (internal only, D-13) |

While a restaurant is paused after trial expiry, every restaurant role is read-only (D-04).

Invariants: exactly one Owner per restaurant; ownership transfer is an internal action; an Owner cannot remove their own role.

## 7. Domain invariants (tested)

1. Every tenant row's `restaurant_id` equals its parent's.
2. `approved_revision_id` references an `approved` revision of the same item.
3. A public snapshot contains only content referenced by its baseline; no draft, `owner_review`, `changes_requested`, or approved-but-not-in-baseline revision ever appears.
4. A fast-update render never changes governed fields relative to its baseline.
5. Hidden, archived, and `hide`-when-unavailable items are absent from the public snapshot.
6. `allergen_state = not_provided` is never rendered as "none"; codes exist only with `contains`.
7. Every approval has an approver; an external approval has evidence and a recorder different from the approver.
8. Published images are only renditions of photo versions referenced by some baseline.
9. `first_published_at` is set once and never changes; trial end = `first_published_at + plan.trial_days`.
10. One QR code per restaurant with `revoked_at IS NULL`; codes are never reassigned.
11. Audit rows are never updated or deleted by the application.
12. No capability check is written as a role-name comparison (lint rule).
13. A slug is unique across current and retired slugs; a retired slug is never assigned again (D-02).
14. An item has at most six price entries; `price_mode = on_request` has none (D-43).
15. A photo version is published only if its payment and usage-rights requirements are met, or a founder-approved exception is recorded (D-22).
16. A public snapshot never contains a translation that is not approved or is outdated (D-17, D-18).
17. Staff hold no price-update capability (D-41).
18. Every publication follows Owner approval of the content it adds; Menuly approval applies only to translations in languages the owner did not select (D-13, D-41, D-51).

## 8. Domain events
The authoritative event catalogue is [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md) §4.
