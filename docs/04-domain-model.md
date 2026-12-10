# 04 — Domain Model, State Machines and Permissions

**Status:** Draft for founder review. **[C]** confirmed · **[R]** recommendation · **[D-xx]** open decision.

---

## 1. Modules and entity ownership

| Module | Owns (aggregates) |
|---|---|
| identity | User, Session, PasswordReset, Invitation, MfaFactor |
| tenancy | Restaurant, RestaurantProfile, Membership, InternalRoleAssignment, InternalRestaurantAssignment, SlugHistory |
| catalog | Menu, Category, Item (live fields), ItemPriceOption, ItemRevision (governed content), FeaturedSection |
| importer | MenuImport, ImportSource, ImportRow |
| content | ReviewRequest, ReviewTarget (decision), ReviewComment |
| media | MediaAsset, MediaDerivative |
| photography | PhotographyJob, PhotoTask, PhotoVersion |
| translation | ItemTranslation, CategoryTranslation, ProfileTranslation; platform vocabulary labels |
| publishing | Publication |
| branding (in tenancy or own module) | RestaurantBranding, MenuTemplate |
| qr | QrCode |
| analytics | AnalyticsEvent, daily aggregates |
| billing | Plan, Subscription, PhotographyPackage, ServiceOrder, PaymentRecord |
| audit | AuditLog |

## 2. Glossary

- **Restaurant** — the tenant. One outlet in Phase 1. **[C]**
- **Membership** — a user's role within one restaurant (Owner, Manager, Staff).
- **Internal user** — a company team member with platform roles; reaches restaurants through internal access, never through memberships.
- **Live field** — data the restaurant changes directly and that goes live without approval (price, availability, visibility, branding, contacts). **[C]**
- **Governed content** — data that needs owner approval before it can be published (descriptions, ingredients, dietary, allergens, portions, photos, translations). **[C]**
- **Revision** — an immutable-once-submitted version of an item's governed content.
- **Review request** — a batch of targets sent to the owner for decision.
- **Publication** — an immutable snapshot of everything the public menu shows, versioned per restaurant.
- **Provenance** — where a value came from: `ai_extracted`, `team_entered`, `restaurant_provided`.
- **Verification** — explicit owner confirmation that a sensitive value is correct.

## 3. Core relationships

```mermaid
erDiagram
  RESTAURANT ||--o{ MEMBERSHIP : has
  USER ||--o{ MEMBERSHIP : holds
  RESTAURANT ||--|| RESTAURANT_PROFILE : has
  RESTAURANT ||--|| RESTAURANT_BRANDING : has
  MENU_TEMPLATE ||--o{ RESTAURANT_BRANDING : used_by
  RESTAURANT ||--o{ MENU : has
  MENU ||--o{ CATEGORY : contains
  CATEGORY ||--o{ ITEM : contains
  ITEM ||--o{ ITEM_PRICE_OPTION : "has (D-14)"
  ITEM ||--o{ ITEM_REVISION : versions
  ITEM ||--o| ITEM_REVISION : "approved_revision"
  ITEM_REVISION ||--o{ ITEM_TRANSLATION : "translated as"
  ITEM ||--o| PHOTO_VERSION : "primary_photo"
  RESTAURANT ||--o{ PHOTOGRAPHY_JOB : has
  PHOTOGRAPHY_JOB ||--o{ PHOTO_TASK : contains
  PHOTO_TASK }o--|| ITEM : for
  PHOTO_TASK ||--o{ PHOTO_VERSION : iterations
  PHOTO_VERSION }o--|| MEDIA_ASSET : source
  PHOTO_VERSION }o--o| MEDIA_ASSET : edited
  MEDIA_ASSET ||--o{ MEDIA_DERIVATIVE : renditions
  RESTAURANT ||--o{ REVIEW_REQUEST : has
  REVIEW_REQUEST ||--o{ REVIEW_TARGET : includes
  RESTAURANT ||--o{ PUBLICATION : publishes
  RESTAURANT ||--|| QR_CODE : has
  RESTAURANT ||--o{ SUBSCRIPTION : has
  RESTAURANT ||--o{ SERVICE_ORDER : has
  SERVICE_ORDER ||--o| PHOTOGRAPHY_JOB : funds
  RESTAURANT ||--o{ MENU_IMPORT : has
  MENU_IMPORT ||--o{ IMPORT_ROW : stages
```

## 4. Key modelling decisions **[R]**

1. **Item = identity + live fields.** `menu_items` holds category, sort order, price(s), availability, visibility, unavailable-display rule, and pointers to the approved revision and primary photo version. Live fields are edited in place (with `version` for optimistic locking and an audit row).
2. **Governed content in revisions.** `menu_item_revisions` holds English name **[D-10]**, description, ingredients, dietary class, Jain qualifier, allergen status + codes, portion text, taste tags, per-field provenance, verification. Drafts never overwrite the approved revision; approval moves the item's `approved_revision_id`.
3. **Translations bind to a revision.** `menu_item_translations` rows reference `source_revision_id`. If the item's approved revision changes, existing translations become stale (not published) and a new draft is generated.
4. **"Published" is derived.** A record is published if the restaurant's current publication snapshot includes it. Content state machines end at `approved`.
5. **Allergen unknown ≠ none.** `allergen_status ∈ {not_provided, declared}`; codes only meaningful when `declared`.
6. **Controlled vocabularies are platform data.** Dietary classes, allergens, taste tags, featured-section types, with platform-reviewed translations.
7. **Photos are tasks with versions.** One `photo_task` per (job, item). Each edit round is a `photo_version`. On approval, the item's `primary_photo_version_id` points to that version.
8. **Every tenant row carries `restaurant_id`.** Including child rows (e.g. translations, derivatives), to make RLS simple and uniform.

## 5. State machines

Transitions not listed are rejected by the service layer (and, where cheap, by DB check constraints). Each transition writes an audit row.

### 5.1 Item revision (governed content)

```mermaid
stateDiagram-v2
  [*] --> draft
  draft --> internal_review: submit (team or staff)
  draft --> owner_review: submit (internal review skipped per D-11)
  draft --> approved: owner saves own change (D-11)
  internal_review --> draft: team returns
  internal_review --> owner_review: team sends to owner
  owner_review --> approved: owner approves / recorded on behalf (D-12)
  owner_review --> changes_requested: owner requests changes
  changes_requested --> draft: preparer edits (creates new draft from it)
  approved --> superseded: newer revision approved
  draft --> discarded
  internal_review --> discarded
```

| From | To | Actor | Guard |
|---|---|---|---|
| draft | internal_review | team, manager, staff | required fields present |
| internal_review | owner_review | team | in a review request |
| owner_review | approved | owner, or team with evidence (D-12) | dietary/allergen fields verified if present |
| owner_review | changes_requested | owner | comment required |
| approved | superseded | system | another revision for same item approved |

### 5.2 Review request

`draft → sent_to_owner → (completed | partially_completed) ; draft|sent_to_owner → cancelled`
`completed` when every target has a decision; `partially_completed` when the owner has closed the session with some targets still pending (pending ones can be moved to a new request).

### 5.3 Photo task **[C]** (handover §7.4, `published` derived)

```mermaid
stateDiagram-v2
  [*] --> awaiting_source
  awaiting_source --> received: source uploaded & validated
  received --> editing: editor starts
  editing --> preview_ready: edited version uploaded
  preview_ready --> client_review: added to review request
  client_review --> approved: owner approves
  client_review --> changes_requested: owner requests changes
  changes_requested --> editing: editor starts next version
  approved --> editing: replacement requested (new version)
  awaiting_source --> cancelled
  received --> cancelled
```

### 5.4 Photography job

`requested → scheduled (on_site only) → in_progress → in_review → completed ; any non-completed → cancelled`
`in_progress` starts when the first source is received; `completed` when every task is `approved` or `cancelled`.

### 5.5 Translation (per item × locale × source revision)

`draft_generated → internal_review → owner_review → approved | changes_requested → internal_review`; any non-approved → `stale` when source revision is superseded; `approved → stale` likewise.
Human-written translations start at `internal_review` with `origin = human`.

### 5.6 Menu import

`uploaded → extracting → extracted → in_review → applied`; `extracting → failed` (retryable → `extracting`); any before `applied` → `discarded`.

### 5.7 Subscription **[R]** (trigger per D-05, expiry behaviour per D-04)

`not_started → trialing → active | expired`; `active → past_due → active | expired`; `trialing|active|past_due → cancelled`; `expired → active` (reactivation).

### 5.8 Restaurant

`onboarding → active (first publication) → suspended ⇄ active → churned`. Public menu visible only in `active` (and possibly grace states, D-04).

## 6. Permission matrix

Permissions are checked individually in code; roles are named sets. **[C]** role concepts, **[R]** sets, **[D-07]** (fixed vs custom restaurant roles), **[D-08]** (internal access scope).

### 6.1 Internal roles **[R]**

| Permission | Platform admin | Operations | Content editor | Photographer | Support (read-mostly) |
|---|:-:|:-:|:-:|:-:|:-:|
| Create/suspend restaurants, change slug | ✓ | ✓ | | | |
| Manage internal users and roles | ✓ | | | | |
| Manage templates, vocabularies, font catalog, plans | ✓ | | | | |
| Edit restaurant profile/branding on behalf | ✓ | ✓ | ✓ | | |
| Run/review/apply menu imports | ✓ | ✓ | ✓ | | |
| Create/edit item drafts and categories | ✓ | ✓ | ✓ | | |
| Edit live fields on behalf (price, availability) | ✓ | ✓ | ✓ | | |
| Create/manage photography jobs | ✓ | ✓ | | ✓ (assigned) | |
| Upload sources/edited versions | ✓ | ✓ | ✓ | ✓ | |
| Review/edit translations | ✓ | ✓ | ✓ | | |
| Create/send review requests | ✓ | ✓ | ✓ | | |
| Record owner approval on behalf (with evidence) | ✓ | ✓ | | | |
| Publish / roll back / unpublish | ✓ | ✓ | (D-13) | | |
| Service orders, payment records, subscriptions | ✓ | ✓ | | | |
| View audit logs | ✓ | ✓ | own actions | own actions | ✓ |
| View any restaurant (read) | ✓ | ✓ | per D-08 | per D-08 | ✓ |

### 6.2 Restaurant roles **[R]**

| Permission | Owner | Manager | Staff |
|---|:-:|:-:|:-:|
| View dashboard, menu, preview | ✓ | ✓ | ✓ |
| Toggle availability / hide-show | ✓ | ✓ | ✓ |
| Edit prices | ✓ | ✓ | |
| Reorder items/categories, featured sections | ✓ | ✓ | |
| Create items / categories (D-10) | ✓ | ✓ | |
| Edit governed content as draft and submit | ✓ (self-approves per D-11) | ✓ | |
| Approve governed content, photos, translations | ✓ | | |
| Verify dietary/allergen information | ✓ | | |
| Upload menu sources / restaurant-supplied photos | ✓ | ✓ | |
| Edit profile, contacts, social links | ✓ | ✓ | |
| Edit branding and template | ✓ | | |
| Publish (D-13) | ✓ | | |
| Download QR | ✓ | ✓ | ✓ |
| View analytics | ✓ | ✓ | |
| Manage members | ✓ | | |
| View subscription and service records | ✓ | | |
| View restaurant audit log | ✓ | | |

Invariants:
- Exactly one Owner per restaurant in Phase 1 (ownership transfer is an admin action). **[R]**
- An owner cannot remove their own Owner role.
- Internal users never appear as members; their actions are audited with `actor_kind = internal`.

## 7. Domain invariants (tested)

1. Every tenant-owned row's `restaurant_id` equals its parent's `restaurant_id`.
2. An item's `approved_revision_id` references a revision of the same item in state `approved`.
3. An item's `primary_photo_version_id` references an approved photo version of a task for the same item.
4. A publication snapshot contains no revision, translation or photo that is not approved, and no item that is archived or hidden (and no unavailable item whose rule is `hide`).
5. Dietary class, allergens and ingredients appear in a snapshot only if verified.
6. A translation appears in a snapshot only if `approved` and `source_revision_id = item.approved_revision_id`.
7. A restaurant has at most one QR code with `revoked_at IS NULL`.
8. Plan prices are never read from code constants.
9. Analytics events contain no IP, user agent string, or personal identifiers.
10. Audit rows are never updated or deleted by the application.

## 8. Audit event catalogue (initial)

> Superseded for naming and payloads by [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md) §4. The list below is kept as the original outline.

`auth.login`, `auth.login_failed`, `auth.password_reset`, `member.invited`, `member.role_changed`, `member.removed`, `restaurant.created`, `restaurant.status_changed`, `restaurant.slug_changed`, `branding.updated`, `template.changed`, `category.*`, `item.created`, `item.archived`, `item.live_updated` (price/availability/visibility, with before/after), `revision.*` (each transition), `review.decision` (with channel, evidence id), `photo_version.*`, `translation.*`, `import.applied`, `publication.created`, `publication.rolled_back`, `menu.unpublished`, `qr.created`, `qr.revoked`, `subscription.*`, `service_order.*`, `payment.recorded`, `internal.access` (internal user opened a restaurant workspace).
