# 04 — Domain Model, State Machines and Permissions

**Last updated:** 2026-12-10, after the founder's consolidated response.
**Legend:** **[C]** confirmed · **[R]** recommendation · **[D-xx]** open decision.

---

## 1. Modules and entity ownership

| Module | Owns |
|---|---|
| identity | User, Session, AuthToken, TotpFactor, RecoveryCode |
| authz | Capability (code registry), Role, RoleCapability, InternalAccessPolicy, InternalRestaurantAssignment |
| tenancy | Restaurant, RestaurantProfile, Membership, InternalRoleAssignment, SlugHistory |
| catalog | Menu, Category, Item (structure + fast-update fields), ItemPriceEntry, FeaturedSection (later) |
| content | ItemRevision, ReviewRequest, ReviewTarget, Approval |
| branding | BrandingRevision, MenuTemplate |
| media | MediaAsset, MediaRendition |
| photography | PhotographyJob, PhotoTask, PhotoVersion, PhotoServiceRecord |
| publishing | Publication (baseline), PublicationItem, PublicSnapshot |
| qr | QrCode |
| billing | Plan, TrialRecord/Subscription |
| audit | AuditLog (domain events) |
| later | MenuImport, ItemTranslation, TextTranslation, RestaurantLanguageApprover, analytics |

## 2. Glossary

- **Restaurant** — the tenant; one outlet. **[C]**
- **Capability** — a single permitted action checked by the backend. **[C]** D-07
- **Role** — a named set of capabilities (Owner, Manager, Staff; internal roles). **[C]**
- **Fast-update field** — price entries and availability; public through fast updates. **[C]** D-63
- **Governed content** — content needing owner approval: item name, description, ingredients, dietary/allergen information, portion, photographs, translations, branding. **[C]** D-10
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
`onboarding → active (first successful full publish) → paused ⇄ active → churned`. Pause behaviour and triggers **[D-04]**. No destructive transition exists in Phase 1.

### 5.8 Trial and subscription **[C]** D-05, expiry **[D-04]**
`not_started → trialing` at first successful full publish (30 days, never restarted). After that: `active` (paid) or the expiry path proposed in doc 11 §E (open). Thin release records dates only.

### 5.9 Translation (later)
`draft_generated → internal_review → awaiting_approval → approved | changes_requested (→ internal_review)`; `stale` when the source English revision is superseded. Approver is the owner for owner-approved languages, otherwise an internal approver. **[C]** D-64

## 6. Permission matrix (proposed, **[D-41]** open)

Capabilities are checked individually; the tables show the proposed predefined sets.

### 6.1 Internal roles

| Capability | Platform Owner | Operations | Content editor | Photographer | Support |
|---|:-:|:-:|:-:|:-:|:-:|
| Access all restaurants (D-08) | ✓ | ✓ | ✓ | ✓ | ✓ (read) |
| Create restaurants, invite owners, change slug | ✓ | ✓ | | | |
| Manage internal users, roles, 2FA resets | ✓ | | | | |
| Templates, vocabularies, plans | ✓ | | | | |
| Edit item drafts, categories, structure | ✓ | ✓ | ✓ | | |
| Update prices/availability on behalf | ✓ | ✓ | ✓ | | ✓ |
| Prepare branding drafts | ✓ | ✓ | ✓ | | |
| Photography jobs (create, schedule, assign) | ✓ | ✓ | | ✓ (assigned) | |
| Upload sources and edited versions | ✓ | ✓ | ✓ | ✓ | |
| Create/send review requests | ✓ | ✓ | ✓ | | |
| Record external owner approvals (with evidence) | ✓ | ✓ | | | |
| Approve translations for languages the team approves (later) | ✓ | ✓ | ✓ (reviewer ≠ approver) | | |
| **Publish / roll back / pause menu** | ✓ | ✓ | | | |
| Trial dates, service and payment records | ✓ | ✓ | | | |
| View audit log | ✓ | ✓ | ✓ | own actions | ✓ |

### 6.2 Restaurant roles

| Capability | Owner | Manager | Staff |
|---|:-:|:-:|:-:|
| View dashboard, menu, preview | ✓ | ✓ | ✓ |
| Update availability (and display rule, D-44) | ✓ | ✓ | ✓ |
| Update price entries | ✓ | ✓ | |
| Reorder items/categories, manage categories (D-44) | ✓ | ✓ | |
| Create items (structure) | ✓ | ✓ | |
| Edit governed content: "Save as Draft" / submit for approval | ✓ | ✓ | |
| "Save Changes & Approve"; approve/request changes on reviews | ✓ | | |
| Approve translations in owner-approved languages (later) | ✓ | | |
| Edit branding drafts | ✓ | ✓ | |
| Approve branding | ✓ | | |
| Upload restaurant-supplied photos | ✓ | ✓ | |
| Download QR | ✓ | ✓ | ✓ |
| Manage members | ✓ | | |
| View trial/subscription status | ✓ | | |
| View restaurant audit history | ✓ | | |
| Publish | — | — | — (internal only, D-13) |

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

## 8. Domain events
The authoritative event catalogue is [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md) §4.
