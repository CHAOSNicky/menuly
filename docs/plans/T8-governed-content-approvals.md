# T8 Governed content and approvals: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: use superpowers:subagent-driven-development (CLAUDE.md: T8 is a subagent-driven step). The session runs on Opus at `medium`; each task's implementer subagent runs on Sonnet 5.6 at the effort its **Model** line names (doc 13 §6.6), never Haiku; the session reviews each task before the next. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** governed item content goes through approval. Owners and Managers choose "Save Changes & Approve" or "Save as Draft" and submit drafts for approval. The Menuly team sends review requests with an assignee; the Owner and every Manager are emailed and decide each item. The team records external approvals with evidence (never for dietary or allergen changes), and the Platform Owner or a Menuly Admin approves on the restaurant's behalf with evidence. Offers (offer price per price entry, optional validity dates) are governed revision content. The database checks that an item's approved revision is an approved revision of that item. Nothing is public until T11; approval never publishes (D-13).

**Architecture:** the `content` module owns the revision state machine, approvals, review requests and offers, on the rows T7 created; every write runs in the catalog's `db.InRestaurantTx` with the item row locked, as T7's draft saves do. `tenancy` answers "is this user an active Owner or Manager of the restaurant" through a function that takes the caller's `pgx.Tx`. Emails go through River jobs in `notify`, like the auth emails. Every endpoint exists in the restaurant group and the admin group where both apply, with shared handlers. The front ends get a new package `@menuly/approvals` (review screen, revision diff, evidence fields); the item form in `@menuly/menu-editor` gains offers and the approval actions; the admin dashboard gets the review queue and the request builder.

**Tech stack:** as T7; no new dependency is expected. Go, `chi` v5, `pgx/v5`, `sqlc`, `goose`, River; React 19 + TypeScript, `react-router`, `@menuly/api-client`, `@menuly/i18n`, `@menuly/dashboard-shell`, `@menuly/menu-editor`; Playwright with `@axe-core/playwright`, Mailpit.

**Spec:** doc 06 row T8 (with the items required from T5 and T7); doc 02 §4.2, §4.3, E4 FR-4.15, E6 (FR-6.1 to FR-6.9 and AC); doc 03 §5, §7, the routes table ("Content"), the jobs table (`notify.email`); doc 04 §2, §4 items 2, 3, 7, §5.1, §5.3, §6.1, §6.2, §7 invariants 2, 7, 11, 12, 17, 19; doc 05 §2, §3.3 (revisions, offers), §3.5; doc 09 §4.5, §4.6; D-10, D-11, D-12, D-13, D-16, D-20, D-35, D-40, D-41, D-41a, D-43, D-44, D-101, D-103, D-28, D-104; design notes 1 to 3 below (founder, 2026-12-19).

## Global Constraints

- The repository is public: test values are placeholders (`owner@example.test`, `Masala Dosa`); no real names, emails or phone numbers.
- **Approval never publishes (D-13):** nothing in T8 touches a public path; `menu_items.approved_revision_id` says what is approved, nothing else.
- **Revision states (doc 04 §5.1, with design note 5):** `draft`, `internal_review`, `awaiting_approval`, `changes_requested`, `approved`, `superseded`, `discarded`. Allowed transitions, and nothing else:
  - `draft → internal_review` (team), `draft → awaiting_approval` (submit), `draft → approved` (Save Changes & Approve);
  - `internal_review → draft` (team returns), `internal_review → awaiting_approval` (team sends);
  - `awaiting_approval → approved`, `awaiting_approval → changes_requested`;
  - `approved → superseded` (a newer revision of the item is approved);
  - `draft | internal_review | awaiting_approval | changes_requested → discarded` (withdraw).
- **Content is immutable once a revision leaves `draft`** (T7 trigger); offer rows follow the same rule (Task 1).
- **Approval references revision ID and content hash (D-11):** every approval request carries the `content_sha256` the approver saw (hex); a different current hash is 409 `content_changed`, nothing written.
- **Who approves (D-11, D-12, D-41, D-101):**
  - an Owner or Manager in the app: capacity `restaurant_approver`, channel `in_app_save_and_approve` or `in_app_review`;
  - an external approval recorded by the team: the Owner or Manager is the approver, the internal user is `recorded_by_user_id`, channel `external_recorded`, evidence required; refused (422 `external_not_allowed_dietary`) when the revision sets or changes dietary or allergen data; refused (409 `own_edit`) when the recorder is in the revision's `editors` (design note 3); a Menuly Admin's edit may be approved this way by a recorder who did not edit it;
  - an approval on the restaurant's behalf by the Platform Owner or a Menuly Admin: the internal user is the approver, capacity `menuly_on_behalf`, channel `internal_on_behalf`, evidence required (dietary and allergen data included); refused (409 `own_edit`) when the approver is in the revision's `editors` (a Menuly Admin never approves their own edit);
  - a Platform Owner's own edit: "Save Changes & Approve" with capacity `platform_owner_own_edit`, only when the Platform Owner is the revision's only editor (otherwise 409 `not_own_edit`); evidence required (422 `evidence_required`) only when the revision sets or changes dietary or allergen data (design note 2).
- **Dietary or allergen change:** the revision differs from the item's approved revision (or, with none, from empty content: no class, `jain_friendly` and `vegan` false, `not_provided`, no codes) in `dietary_class`, `jain_friendly`, `vegan`, `allergen_state` or `allergen_codes`.
- **Jain-friendly and Vegan (D-16):** approving a revision that sets or changes `jain_friendly` or `vegan` also needs, from the user who acts, `content.dietary_attributes.set` (restaurant) or `restaurants.dietary_attributes.set` (internal); without it 403. (An external approval of such a revision is already refused as a dietary change.)
- **Evidence (design note 1):** `method` ∈ `whatsapp`, `phone`, `in_person`, `email`; `note` trimmed, 1–2,000 characters, the plain-text rule (422 `note_invalid`); `agreed_at` not after now (422 `agreed_at_invalid`). On behalf: `agreed_by_user_id` an active Owner or Manager of the restaurant (422 `agreed_by_invalid`) and `agreed_at` not before the revision's `submitted_at` (the restaurant agrees to the version it was sent). External: the request names `approver_user_id` and carries no `agreed_by_user_id` (the approver is who agreed; 400 if both are sent); `agreed_at` not before `submitted_at`. A Platform Owner's own dietary edit (design note 2): `agreed_by_user_id` as on behalf, `agreed_at` not after now, no lower bound (the restaurant tells the Platform Owner what to enter). `evidence_asset_id` stays null until T9.
- **Offers (D-20, doc 04 §2, invariant 19):** at most one offer per price entry, keyed by the entry's ID; the entry belongs to the item (422 `offer_entry_unknown`); `offer_amount_paise > 0` and below the entry's current amount at save (422 `offer_not_below_price`); an item with `price_mode = on_request` has none; `offer_valid_from` and `offer_valid_to` optional, `to > from` (422 `offer_dates_invalid`), dates without an offer are 422 `offer_dates_without_offer`. Display-only: no customer selection.
- **Comments:** a changes-requested comment is required, trimmed, 1–1,000 characters, plain-text rule (422 `comment_required`, `comment_invalid`).
- **Review requests:** title trimmed 1–100; 1–300 targets, item revisions of the restaurant only (other target types arrive in T8a, T9, T10); `assigned_to` null or an active internal user holding `content.review` (422 `assignee_invalid`); a revision is a pending target of at most one `sent_to_owner` request (409 `target_in_open_review`); every rule on "pending targets" counts only targets of `sent_to_owner` requests; a decision on a request that is not `sent_to_owner` is 409 `review_closed`.
- **Who withdraws:** restaurant users withdraw `draft` and `changes_requested` revisions; the team (`restaurants.draft.edit`) withdraws any open revision; neither while it is a pending target of a sent request.
- **Emails are English only (D-103):** a sent request is emailed to the Owner and every active Manager (D-35); changes requested are emailed to the revision's editors other than the decider (FR-6.7). Emails carry the restaurant's display name and a link, never item content.
- **Capabilities:** every check is by capability, never by role name (invariant 12). One new capability, `restaurants.own_edit.approve` (Platform Owner only, Task 4). Every other capability was seeded in T5.
- Restaurant routes answer 404 without access, 403 without the capability, 403 `restaurant_read_only` on unsafe methods while `dashboard_access = 'read_only'`; admin routes use `InternalRestaurant`, the cross-restaurant queue uses `Internal`.
- **Optimistic concurrency (FR-4.12):** draft saves and submits carry the draft's `version`; review requests carry their `version`; a stale one is 409 `version_conflict` with `edit.conflict_detected`.
- **Lock order** (no deadlock between saves, approvals and review decisions): review request rows in ascending ID order, then item rows in ascending ID order, then their revisions. Every approve or request-changes path, inside a request or not, first locks the `sent_to_owner` requests that hold a pending target on the revision (`content.LockOpenRequestsOf`), then the item.
- **Editors carry over:** a revision created from a `changes_requested` revision starts with that revision's `editors` plus the new editor, so neither the author of the rejected content nor a later editor can approve it on behalf or as an own edit.
- **Field errors:** 422 problem `validation` with the `errors` map; `edit.validation_failed` carries field names and codes only.
- Every new endpoint is in `openapi.yaml`, declared through `authz.Routes` with a rule, and every handler test checks responses with `openapitest.Check`. Every new event is registered in `internal/audit/events.go` with a closed schema and listed in doc 09.
- Every new dashboard string exists in English and Kannada; Claude writes the Kannada (D-28, D-104). Every view has loading, empty and error states; journeys run axe.
- Migrations are expand-only (D-75); the T7 release stays a working switch-back target.
- Never touch `.github/workflows/release.yml` or `deploy.yml`; no `tofu`, no AWS command, no deploy.

## Review Focus

1. **Approving what was not seen:** the Owner opens a review, the team edits the draft in another tab (before send) or a second approval lands first: the approval names the hash it saw, and a different hash or a non-`awaiting_approval` state is 409, never an approval of other content. Tests: Task 3 `TestApproveStaleHashConflicts`, Task 5 `TestDecisionOnChangedTargetConflicts`.
2. **Recorder or editor becomes approver:** an internal user records an external approval naming themselves or of a revision they edited, approves on behalf a revision they edited (or one revised from it after changes were requested), or a Platform Owner "approves own edit" on a revision a Menuly Admin also edited: refused every time. Tests: Task 1 `TestRecorderNeverApprover` (table check), Task 3 `TestOnBehalfRefusedForEditor`, `TestExternalRefusedForEditorRecorder`, `TestEditorsCarryOverAfterChangesRequested`, `TestOwnEditOnlyWhenSoleEditor`.
3. **Dietary and allergen safety:** a WhatsApp approval recorded for a revision that changes `allergen_state` from `contains` to `none_confirmed` is refused; the same on behalf without evidence is refused; a first revision that only sets `jain_friendly` counts as a change. Tests: Task 2 `TestDietaryChanged` table, Task 3 `TestExternalRefusedForDietaryChange`, `TestOnBehalfNeedsEvidence`.
4. **Two approvals race:** two Managers approve two revisions of one item, or an approval and a draft save run together: the item lock serializes them, exactly one approved revision is pointed to, the older is `superseded`, and the database trigger refuses any pointer to a non-approved revision. Tests: Task 1 `TestApprovedRevisionRule`, Task 3 `TestConcurrentApprovalsLeaveOneApproved`.
5. **Offers keyed on entry IDs:** an offer for another item's entry, an offer not below the price, an offer on a price-on-request item, dates without an offer: all 422; reordering entries keeps each offer on its entry. Tests: Task 2 `TestValidateOffers`, Task 3 `TestOfferFollowsEntryAfterReorder`.

---

## Design notes

Decisions of the founder in the plan phase (2026-12-19), recorded in the register in Task 1 (each qualifies the decisions it names; D-101 and D-13 stay unedited):

1. **Evidence is text in T8 (D-108):** an external approval and an approval on the restaurant's behalf carry structured evidence: who agreed (an active Owner or Manager), how (WhatsApp, phone, in person, email), when, and a note of up to 2,000 characters. T9 adds an optional screenshot (`evidence_asset_id`). Doc 05 §3.5 changes from a required asset to the evidence columns.
2. **A Platform Owner's own edit (D-109):** the Platform Owner has "Save Changes & Approve" on their own edit, with no evidence, except when the edit sets or changes dietary class, Jain-friendly, Vegan or allergen data: then the restaurant's agreement is recorded as evidence (D-12, D-16, D-101 (h)). The approval is not an approval on behalf: its capacity is `platform_owner_own_edit`, so invariant 7's "other than the editor" does not apply to it.
3. **External approval of a Menuly Admin's edit (D-110):** the team may record the Owner's or a Manager's approval given outside the app (D-12) of a revision a Menuly Admin edited, read with D-101 (h); the recorder is never one of the revision's editors. Dietary and allergen changes stay in-app or on behalf (D-12).

Calls made in the plan **[R]** (the founder may override):

4. **Approval columns:** `approver_capacity` gains `menuly_on_behalf` and `platform_owner_own_edit` (doc 06 row T8 asks for the on-behalf value); `channel` gains `internal_on_behalf`. Evidence columns `evidence_method`, `evidence_agreed_by_user_id`, `evidence_agreed_at`, `evidence_note`, and table checks: the four are all null or all set; capacity and channel pair as `restaurant_approver` with `in_app_save_and_approve`, `in_app_review` or `external_recorded`; `menuly_on_behalf` with `internal_on_behalf`; `platform_owner_own_edit` with `in_app_save_and_approve`; `menuly_language_approver` with `in_app_review` (T8a); evidence is set exactly when the channel is `external_recorded` or `internal_on_behalf`, or the capacity is `platform_owner_own_edit` (where it may be null); `recorded_by_user_id` is set exactly when `external_recorded`. A partial unique index allows one `approved` revision per item. `approved_at` is `evidence_agreed_at` for an external approval, otherwise the recording time.
5. **Revising after changes requested:** the submitted revision stays immutable. A save (draft or Save Changes & Approve) on an item whose open revision is `changes_requested` creates a new revision from the request's content, `based_on_revision_id` = the `changes_requested` revision, its `editors` plus the saver (Global Constraints, "Editors carry over"), and moves that revision to `discarded` in the same transaction. A save on an item whose open revision is `internal_review` or `awaiting_approval` is 409 `revision_locked`. Withdraw moves an open revision to `discarded` (who: Global Constraints); it is refused (409 `in_open_review`) while the revision is a pending target of a sent request. Doc 04 §5.1 adds `awaiting_approval → discarded`, `changes_requested → discarded` and the Platform Owner's `draft → approved`, and replaces `changes_requested → draft` with "a new revision"; doc 02 FR-6.2 and FR-6.7 follow.
6. **Changes-requested comment:** stored on the revision as `review_comment` (not content: the immutability trigger ignores it) and, through a review request, also on the target.
7. **One decision path:** approving or requesting changes on a revision, inside a review request or not, decides every pending target of a sent request on that revision; a request closes when no target is pending: `completed` when all are approved, otherwise `partially_completed`. `review_requests` keeps `target_count`, `pending_count`, `approved_count` and `changes_requested_count`, kept in the transaction that changes the targets, so the queue reads them without reading targets (design note 13).
8. **Who can act on a revision outside a review request:** the Owner and Managers approve or request changes on any `awaiting_approval` revision (channel `in_app_review`, `review_target_id` null); the team does the same on behalf with evidence.
9. **Review request lifecycle:** `draft` (title, assignee and targets editable, targets may be `draft`, `internal_review` or `awaiting_approval`), `sent_to_owner` on send (each `draft` or `internal_review` target moves to `awaiting_approval` with `submitted_at`; each target's hash is frozen then; a target that is no longer open, or is a pending target of another sent request, makes the send 409 `target_not_open` or `target_in_open_review` and nothing changes), `completed`, `partially_completed`, `cancelled` (from `draft` or `sent_to_owner`; targets keep their state, pending targets stay pending and are no longer shown to the restaurant). The restaurant sees sent and closed requests only. The first open by a restaurant user with `content.approve` sets `first_viewed_at`.
10. **Notifications:** one River job per recipient, `notify.review_email {review_request_id, user_id}` and `notify.changes_requested_email {revision_id, user_id}`, unique by args, enqueued in the transaction that sends or decides. The worker checks at send time that the request is still `sent_to_owner` (or the revision still `changes_requested`) and the user still qualifies, then records `email.sent`. Templates `review_requested.txt` (link `{app origin}/r/{rid}/reviews/{id}`) and `changes_requested.txt` (link to the item in the dashboard of the recipient's kind).
11. **The menu read:** each item gains `approved` (`revision_id`, `revision_no`, `content`, for draft editors only, like `draft`) and the open revision gains `state` and `review_comment`; `name` is the open revision's name, otherwise the approved revision's, otherwise `null`. Offers appear in `content`.
12. **Hash of offers:** `offers` in the canonical JSON is `[{"amount_paise": n, "price_entry_id": "<uuid>"}]` sorted by `price_entry_id`; `offer_valid_from` and `offer_valid_to` are RFC 3339 in UTC with seconds (`2026-12-20T00:00:00Z`) or `null`. An offer-less revision keeps its T7 hash (Task 2 golden test).
13. **Cross-restaurant queue:** `review_requests` gets an `internal_read` policy (`app_internal_user_sees(restaurant_id)`), so `GET /api/admin/review-requests` lists every restaurant's requests with `assignee=me|unassigned|any` and `state=open|closed`, with the counts of design note 7 and the restaurant's display name (`restaurants` has `internal_read`); the other new tables have none (doc 05 §2).
14. **The approver check:** `tenancy.ActiveApprover(ctx, tx, rid, uid) (bool, error)` is true when the user has an `active` membership of the restaurant whose role holds `content.approve`. The approval of a restaurant user is also checked by the route capability; the function guards external approvals and evidence.

**Routes** (paths relative to `/api/restaurants/{rid}` in the app group and `/api/admin/restaurants/{rid}` in the admin group; "—": no such route in that group):

| Method and path | Restaurant capability | Internal capability |
|---|---|---|
| `POST /items/{iid}/revisions` `action: save_and_approve` (`content`, `draft_id`, `version`, optional `evidence`) | route `content.draft.edit`; handler `content.approve` | route `restaurants.draft.edit`; handler `restaurants.own_edit.approve` |
| `POST /revisions/{rev}/submit` (`version`): `draft → awaiting_approval` | `content.draft.edit` | `restaurants.draft.edit` |
| `POST /revisions/{rev}/internal-review` (`version`) | — | `restaurants.draft.edit` |
| `POST /revisions/{rev}/return` (`comment` optional), `POST /revisions/{rev}/send` | — | `content.review` |
| `POST /revisions/{rev}/withdraw` | `content.draft.edit` | `restaurants.draft.edit` |
| `POST /revisions/{rev}/approve` (`content_sha256`) | `content.approve` | — |
| `POST /revisions/{rev}/approve-on-behalf` (`content_sha256`, `evidence`) | — | `restaurants.content.approve` |
| `POST /revisions/{rev}/request-changes` (`content_sha256`, `comment`; admin: plus `evidence`) | `content.approve` | `restaurants.content.approve` |
| `POST /revisions/{rev}/external-approvals` (`content_sha256`, `approver_user_id`, `evidence`) | — | `content.external_approval.record` |
| `GET /review-requests`, `GET /review-requests/{id}` | `content.approve` | `restaurants.access_all` |
| `POST /review-requests`, `PATCH /review-requests/{id}`, `POST /review-requests/{id}/send`, `POST /review-requests/{id}/cancel` | — | `review.request.send` |
| `POST /review-requests/{id}/decisions` (admin: plus `evidence`) | `content.approve` | `restaurants.content.approve` |
| `GET /api/admin/review-requests` (all restaurants) | — | `content.review` (`Internal`) |
| `GET /api/admin/review-assignees` | — | `review.request.send` (`Internal`) |

The handler adds the dietary attribute capability when the approved content has `jain_friendly` or `vegan` true. The external approval form lists approvers from the existing `GET /api/admin/restaurants/{rid}/members`.

**Screens and what they must know** (session: `memberships[].capabilities`, `internal_capabilities`, user ID; endpoints as above):

| Screen | Needs |
|---|---|
| Item form (both dashboards) | the menu read's `draft` (with `state`, `review_comment`, `content.offers`) and `approved`; the item's price entries with IDs and amounts; capabilities `content.approve` / `restaurants.own_edit.approve`, the dietary attribute capabilities, `content.review`, `restaurants.content.approve`, `content.external_approval.record` |
| Evidence fields (admin) | the restaurant's members with role and status (existing members endpoint) |
| Review request (restaurant; admin read and on-behalf decide) | `GET /review-requests/{id}`: request state, targets with `target_id`, `decision`, `comment`, item ID, the target revision's content and hash, the approved content or `null`, `changed_fields`, the item's price entries (label, amount) for offers |
| Reviews list (restaurant) | `GET /review-requests`: sent and closed requests with title, state, `sent_at`, pending count |
| Review queue (admin) | `GET /api/admin/review-requests`: restaurant ID and display name, title, state, assignee, counts, `sent_at` |
| Request builder (admin) | the menu read (items with open revisions and their state), `GET /api/admin/review-assignees` |

Landing pages changed: the restaurant home gains a "Reviews" link with the pending count, fetched only with `content.approve`, so Staff never see an error state (Task 8): journeys `restaurant-invitation`, `restaurant-onboarding` (Staff included), `password-reset`, `restaurant-optional-totp`, `ui-language` (Kannada, axe) and `menu-entry` land there and are rerun. The admin navigation gains "Reviews" (Task 9): `internal-first-login` and `restaurant-onboarding` are rerun. The item form's buttons change (Task 7): `menu-entry` is rerun.

## File structure

```text
services/api/migrations/00010_content_workflow.sql   # review_requests, review_targets, approvals, offers, review_comment, triggers, RLS, grants
services/api/internal/content/                       # content.go (+offers, DietaryChanged), evidence.go, states.go, workflow.go (submit, withdraw,
                                                     # approve, request changes), reviews.go (review requests), handlers.go, queries.sql, store/
services/api/internal/catalog/                       # items.go (save path), handlers.go (menu read, save_and_approve), queries
services/api/internal/tenancy/approver.go            # ActiveApprover
services/api/internal/notify/                        # review_job.go, templates/{review_requested,changes_requested}.txt
services/api/internal/authz/{capabilities,roles}.go  # restaurants.own_edit.approve
services/api/internal/httpserver/server.go           # contentRoutes, adminContentRoutes, reviewQueueRoutes; worker registration in cmd/menuly
services/api/internal/audit/events.go
services/api/openapi/openapi.yaml
packages/approvals/                                  # ReviewScreen, RevisionDiff, EvidenceFields, ReviewList, approvalsApi
packages/menu-editor/src/                            # ItemForm (offers, actions), OfferEditor.tsx, RevisionActions.tsx, MenuScreen (status)
apps/restaurant-dashboard/src/                       # routes.tsx, RestaurantHome.tsx, ReviewRoutes.tsx
apps/admin-dashboard/src/reviews/                    # Queue.tsx, RequestBuilder.tsx; routes.tsx
packages/i18n/src/en.ts, kn.ts
e2e/journeys/approval.spec.ts, e2e/lib/db.ts
docs 02, 03, 04, 05, 06, 07 (D-108, D-109), 09
```

## Tasks

Rounds for the build (`/handoff` between rounds): **A** Tasks 1–3, **B** Tasks 4–6, **C** Tasks 7–9, **D** Task 10 and the build-phase end checks.

### Task 1: Content workflow migration

**Model:** Sonnet 5.6, `high` (RLS, triggers and grants).

**Files:** Create `services/api/migrations/00010_content_workflow.sql`, `services/api/internal/content/migration_integration_test.go`. Modify `services/api/internal/authz/access_test.go` (`snapshot()` adds the four new tables of restaurant B), doc 05 §2 (the `internal_read` row for `review_requests`), §3.3 (offers built, `review_comment`, the approved-revision rule), §3.5 (as built: evidence columns, capacities, channels and their pairing checks, `review_requests.version` and the four counts, `review_targets.decided_at` and `decided_by`, the indexes, and the dietary service rule allowing `in_app_*` and `internal_on_behalf`), doc 07 (D-108, D-109, D-110 from design notes 1 to 3, each saying which decisions it qualifies; "Last updated").

**Interfaces:** Produces (SQL):
- `menu_item_revisions.review_comment text CHECK (char_length(review_comment) <= 1000)`.
- `menu_item_revision_offers` (doc 05 §3.3) with trigger `revision_offer_immutable`: INSERT, UPDATE and DELETE only while the parent revision is `draft` (`check_violation` `revision_content_immutable`).
- `review_requests` (doc 05 §3.5, plus `version int NOT NULL DEFAULT 1`, `title` trimmed 1–100, `target_count`, `pending_count`, `approved_count`, `changes_requested_count` int NOT NULL DEFAULT 0), `review_targets` (plus `decided_at timestamptz`, `decided_by uuid`), `approvals` per design notes 1 and 4 (all its checks); `CHECK (recorded_by_user_id IS NULL OR recorded_by_user_id <> approver_user_id)` stays.
- `CREATE UNIQUE INDEX one_approved_revision_per_item ON menu_item_revisions (item_id) WHERE state = 'approved'`.
- Deferred constraint trigger `approved_revision_rule`, on `menu_items` (INSERT or UPDATE of `approved_revision_id`) and on `menu_item_revisions` (UPDATE of `state`): at commit, every non-null `approved_revision_id` names a revision with the same `item_id` and `restaurant_id` and `state = 'approved'`, raising `check_violation` `approved_revision_rule` (doc 04 invariant 2; doc 06 row T8, required from T7).
- RLS enabled and forced with `tenant_isolation`, `migrator_all`, `readonly_read` on the four tables; `internal_read` (SELECT, `app_tenant`) on `review_requests` only.
- Grants: `app_tenant` and `app_platform`: `SELECT, INSERT, UPDATE` on `review_requests`, `review_targets`; `SELECT, INSERT` on `approvals` (append-only, no UPDATE or DELETE); `SELECT, INSERT, DELETE` on `menu_item_revision_offers`; `UPDATE (review_comment)` is covered by the existing table grant. `app_readonly`: `SELECT` on all four.
- Indexes: `approvals (restaurant_id, target_type, target_id)`; `review_targets (restaurant_id, target_type, target_id) WHERE decision = 'pending'`; `review_requests (assigned_to, state)`.

- [ ] **Step 1: failing tests.**
  - `TestApprovedRevisionRule` (as `app_tenant` in a restaurant transaction): pointing an item at a `draft`, `discarded` or `superseded` revision, or at an approved revision of another item, on UPDATE and on INSERT of `menu_items`, or moving the pointed revision to `superseded` without moving the pointer, fails at commit; approving B, superseding A and moving the pointer in one transaction passes.
  - `TestOneApprovedRevisionPerItem`: a second `approved` revision of one item fails.
  - `TestOfferRowsImmutableAfterDraft`: insert, update and delete of an offer row fail when the revision is `awaiting_approval`; they pass on a `draft`.
  - `TestApprovalsAppendOnly`: `app_tenant` cannot UPDATE or DELETE an approval.
  - `TestApprovalEvidenceCheck` (table): `external_recorded` or `internal_on_behalf` without any one evidence column fails; three of four evidence columns fails; evidence on `in_app_review` fails; each unpaired capacity and channel (`menuly_on_behalf` + `in_app_review`, `platform_owner_own_edit` + `external_recorded`, …) fails; `external_recorded` without `recorded_by_user_id`, or `recorded_by_user_id` on another channel, fails; each allowed pair passes.
  - `TestRecorderNeverApprover`: `recorded_by_user_id = approver_user_id` fails.
  - `TestReviewRequestsInternalRead`: a transaction with `app.internal_access = 'all_restaurants'` and no restaurant reads review requests of A and B, and no `review_targets`, `approvals` or offers.
  - `TestContentWorkflowIsolation`: a tenant transaction for B reads and writes none of A's rows in the four tables.
- [ ] **Step 2–3:** write the migration → `make migrate`, `make rlscheck`, the tests PASS.
- [ ] **Step 4:** `make check`; commit `feat(db): approvals, review requests, offers and the approved-revision rule (D-11, D-12, D-20, D-108 to D-110)`; push.

### Task 2: Content rules: offers, dietary change, evidence, states (pure Go)

**Model:** Sonnet 5.6, `high` (the canonical hash and money).

**Files:** Modify `services/api/internal/content/content.go`, `content_test.go`. Create `services/api/internal/content/evidence.go`, `states.go`, `evidence_test.go`, `states_test.go`.

**Interfaces:**
- Consumes: T7 `content.ItemContent`, `Validate`, `Hash`, `ChangedFields`.
- Produces:
  - `content.Offer{PriceEntryID uuid.UUID; AmountPaise int64}`; `ItemContent` gains `Offers []Offer`, `OfferValidFrom, OfferValidTo *time.Time`. `Validate` normalizes offers (sorted by `PriceEntryID`, times truncated to the second in UTC) and checks dates (`offer_dates_invalid`, `offer_dates_without_offer`, `offer_duplicate`).
  - `content.ValidateOffers(c ItemContent, entries map[uuid.UUID]int64, priceMode string) error`: `offer_entry_unknown`, `offer_not_below_price`, `offer_amount_invalid`, `offers_not_allowed` (on request); field names `offers[i].amount_paise`, `offers[i].price_entry_id`.
  - `ChangedFields` adds `offers`, `offer_valid_from`, `offer_valid_to` after `allergen_codes`.
  - `content.DietaryChanged(approved *ItemContent, c ItemContent) bool` (Global Constraints definition).
  - `content.Evidence{Method string; AgreedBy uuid.UUID; AgreedAt time.Time; Note string}`; `content.ValidateEvidence(e Evidence, notBefore *time.Time, now time.Time) (Evidence, error)` (codes of the Global Constraints except `agreed_by_invalid`, which needs the database; `notBefore` is the revision's `submitted_at`, or nil for a Platform Owner's own edit).
  - `content.CanTransition(from, to string) bool` over the Global Constraints list; state constants `StateDraft` … `StateDiscarded`.
  - `content.ValidateComment(string) (string, error)`.

- [ ] **Step 1: failing tests.** `TestHashOfferLessUnchanged` (the T7 golden hex of `TestHashCanonical` still holds); `TestHashOffers` (offer order and time zone do not change the hash; amount does); `TestValidateOffers` (table: each code above; reordered entries keep offers on their IDs); `TestDietaryChanged` (table: no approved and only `jain_friendly` → true; no approved and empty dietary → false; codes reordered → false; `contains` to `none_confirmed` → true; name change only → false); `TestValidateEvidence` (each method; agreed in the future or before `notBefore`; no lower bound with nil; empty or 2,001-character note; control character); `TestCanTransition` (every pair of the seven states against the list); `TestValidateComment`; extend `FuzzValidateContent` with offers.
- [ ] **Step 2–3:** implement → `go test -race ./internal/content/...` PASS; fuzz 15 s clean.
- [ ] **Step 4:** commit `feat(api): offer, evidence and revision state rules (D-16, D-20, D-108)`; push.

### Task 3: Revision workflow service

**Model:** Sonnet 5.6, `high` (approval rules, concurrency, a pattern the code does not have yet).

**Files:** Create `services/api/internal/content/workflow.go`, `workflow_integration_test.go`, `services/api/internal/tenancy/approver.go`, `approver_integration_test.go`. Modify `services/api/internal/content/drafts.go` (offers in `CreateDraft` and `SaveDraft`, the `changes_requested` path), `queries.sql`, `store/` (regenerate), `services/api/internal/catalog/items.go` (`SaveItemDraft` passes entries for `ValidateOffers`, handles `revision_locked`), `services/api/internal/audit/events.go`, doc 04 §4 item 7 and §7 invariant 7 ("never the editor" applies to on-behalf and external approvals; D-109's own edit), §5.1 (design note 5); doc 02 §4.4, FR-6.2, FR-6.7; doc 03 §7 (the D-109 exception); doc 09 §4.5, §4.6 (`approval.recorded` fields; `review.changes_requested.review_request_id` null outside a request).

**Interfaces:**
- Consumes: Task 2 functions; T7 `content.OpenDraft`, `CreateDraft`, `SaveDraft`; `catalog.lockItem`.
- Produces:
  - `tenancy.ActiveApprover(ctx context.Context, tx pgx.Tx, rid, uid uuid.UUID) (bool, error)` (design note 14).
  - `content.Approver{UserID uuid.UUID; Internal bool; HasDietary bool}`.
  - `content.ApproveInput{Revision uuid.UUID; SHA256 [32]byte; Approver Approver; Capacity, Channel string; RecordedBy *uuid.UUID; Evidence *Evidence; ReviewTarget *uuid.UUID}`.
  - `content.LockOpenRequestsOf(ctx, tx, rid, rev uuid.UUID) ([]uuid.UUID, error)`: locks, in ID order, the `sent_to_owner` requests with a pending target on the revision; every caller of `Approve` and `RequestChanges` calls it before locking the item (Global Constraints, lock order).
  - `content.Approve(ctx, tx, rid uuid.UUID, in ApproveInput, now time.Time) (approvalID uuid.UUID, err error)`: the caller holds the request locks and the item lock; checks state, hash, the capacity rules of the Global Constraints, evidence (with `ActiveApprover` for `agreed_by`), the editor rule, dietary capability; inserts the approval; supersedes the previous approved revision; sets `menu_items.approved_revision_id`; decides pending targets (design note 7, through a function Task 5 fills in; in this task a no-op hook `decideTargets`); records `revision.state_changed` and `approval.recorded`.
  - `content.RequestChanges(ctx, tx, rid uuid.UUID, rev uuid.UUID, sha [32]byte, by Approver, comment string, ev *Evidence, now time.Time) error`.
  - `content.Submit(ctx, tx, rid, rev uuid.UUID, version int32, to string, now time.Time) error` (`to` is `awaiting_approval` or `internal_review`), `content.Return(ctx, tx, rid, rev uuid.UUID, comment string) error`, `content.Send(ctx, tx, rid, rev uuid.UUID, now time.Time) error`, `content.Withdraw(ctx, tx, rid, rev uuid.UUID) error`.
  - Errors (`apperr`): 409 `content_changed`, `revision_state`, `revision_locked`, `own_edit`, `not_own_edit`, `in_open_review`; 422 `external_not_allowed_dietary`, `evidence_required`, `agreed_by_invalid`, `approver_invalid`; 403 `forbidden_capability` for the dietary attribute rule.
  - The external approval request: `{content_sha256, approver_user_id, evidence: {method, agreed_at, note}}` (`agreed_by_user_id` absent, 400 if present).
  - Events: `revision.state_changed {from, to, comment_present}`; `approval.recorded` with doc 09's fields, `evidence_asset_id` null, plus `approval_id`, `evidence_method` (null without evidence), `agreed_by_user_id` (null without evidence); no evidence note in the event.

- [ ] **Step 1: failing tests** (integration, both restaurant and internal approvers where they apply):
  - `TestSaveAndApproveByOwner` (no draft and with a draft; previous approved becomes `superseded`; pointer moves); `TestApproveStaleHashConflicts`; `TestApproveWrongStateConflicts`.
  - `TestExternalRecordedApproval` (approver = the named Manager, recorder = the internal user, `approved_at` = `agreed_at`); `TestExternalRefusedForDietaryChange`; `TestExternalApproverMustBeActiveOwnerOrManager` (Staff, removed Manager, internal user → 422).
  - `TestOnBehalfNeedsEvidence` (an allergen change and a name change, each without evidence → 422); `TestOnBehalfRefusedForEditor` (a Menuly Admin and a Platform Owner who saved the draft → 409 `own_edit`); `TestExternalRefusedForEditorRecorder` (D-110); `TestExternalOfAdminEditByOtherRecorder` (D-110: accepted); `TestEditorsCarryOverAfterChangesRequested` (Admin A writes n, changes requested, Admin B saves n+1: A's on-behalf approval and a Platform Owner's own-edit approval of n+1 are refused).
  - `TestOwnEditOnlyWhenSoleEditor` (Platform Owner alone: approved without evidence; Admin also in `editors` → 409 `not_own_edit`); `TestOwnEditDietaryNeedsEvidence`.
  - `TestJainVeganNeedsDietaryCapability`.
  - `TestRequestChangesThenRevise` (comment stored; next save creates revision n+1 based on it; old one `discarded`); `TestSaveOnLockedRevisionConflicts` (`awaiting_approval`, `internal_review`).
  - `TestSubmitByManager` (`draft → awaiting_approval`, `submitted_at` set); `TestSubmitStaleVersionConflicts`; `TestWithdraw` (restaurant user on `draft` and `changes_requested` only; team on any open state; refused while a pending target); `TestInternalReviewReturnAndSend`.
  - `TestOfferFollowsEntryAfterReorder`; `TestOfferNotBelowPriceRefused`.
  - `TestConcurrentApprovalsLeaveOneApproved` (two goroutines with the REVIEW.md item 8 sentinel pattern; one wins, the other 409 `revision_state` or `content_changed`; the trigger never fires).
- [ ] **Step 2–3:** implement → `go test -race ./internal/content/... ./internal/catalog/... ./internal/tenancy/...` PASS (with `MENULY_TEST_DATABASE_URL`; check with `-v` that the database tests ran).
- [ ] **Step 4:** `make check`; commit `feat(content): revision approval, changes requested, external and on-behalf approvals (D-11, D-12, D-101)`; push.

### Task 4: Revision workflow endpoints, capability and menu read

**Model:** Sonnet 5.6, `high` (permissions in both route groups, a new capability).

**Files:** Create `services/api/internal/content/handlers.go`, `handlers_test.go`. Modify `services/api/internal/authz/capabilities.go`, `roles.go`, `authz_test.go` (permission suite rows), `services/api/internal/catalog/handlers.go` (`save_and_approve`, offers in `contentRequest`, the menu read of design note 11), `catalog.go`, `services/api/internal/httpserver/server.go`, `services/api/openapi/openapi.yaml`, `packages/api-client/src/schema.d.ts` (`pnpm api-client:generate`), doc 04 §6.1 (new row "Approve their own edit without a separate approval; dietary and allergen data with evidence (D-101 (h), D-109)": Platform Owner ✓, Menuly Admin ✗, Photographer ✗, Support ✗; the mapping paragraph's "the Platform Owner's three" becomes four), doc 03 routes table ("Content", "Catalog").

**Interfaces:**
- Consumes: Task 3 functions.
- Produces: `authz.RestaurantsOwnEditApprove Capability = "restaurants.own_edit.approve"` (scope internal, Platform Owner only); `content.Handlers{Pool; Now; Logger}` with methods for each revision route of the routes table; request field `evidence` = `{method, agreed_by_user_id, agreed_at, note}`; `content_sha256` as 64 lowercase hex characters (400 otherwise); menu read fields of design note 11 (`draft.state`, `draft.review_comment`, `approved`, `content.offers[] {price_entry_id, amount_paise}`, `content.offer_valid_from`, `content.offer_valid_to`).

- [x] **Step 1: failing tests** (each with `openapitest.Check`): `TestSaveAndApproveCapability` (Owner, Manager 200; Staff 403; Menuly Admin 403; Platform Owner 200); `TestRevisionRoutesPermissionMatrix` (every route of the table × Owner, Manager, Staff, Platform Owner, Menuly Admin, Photographer, Support); `TestForeignRevisionIsNotFound` (B's revision through A's path, both groups, with a positive control); `TestReadOnlyRestaurantRefusesApproval`; `TestMenuReadApprovedAndName` (name from draft, else approved, else null; per role: `approved` and `draft` for Owner, Manager, Platform Owner, Menuly Admin; null for Staff and Support; Photographer 403); `TestContentHashFormat`; `TestEveryCapabilityHasMatrixRow` and `TestPermissionSuite` pass with the new capability.
- [x] **Step 2–3:** implement → tests PASS; `pnpm api-client:generate`; `make check`.
- [x] **Step 4:** commit `feat(api): revision approval endpoints and the Platform Owner's own-edit approval (D-101, D-109)`; push.

### Task 5: Review requests

**Model:** Sonnet 5.6, `high` (cross-restaurant read, batch decisions, concurrency).

**Files:** Create `services/api/internal/content/reviews.go`, `reviews_integration_test.go`, `reviews_handlers_test.go`. Modify `content/queries.sql`, `store/`, `workflow.go` (`decideTargets`), `handlers.go`, `httpserver/server.go`, `openapi.yaml`, `schema.d.ts`, `audit/events.go`, doc 09 §4.6 (`review_request.assignee_changed {from, to}`; `review_request.closed` with `state` `cancelled`; `review.changes_requested` from the batch path), doc 03 routes table.

**Interfaces:**
- Consumes: Task 3 `Approve`, `RequestChanges`; Task 4 handlers and `evidence` shape.
- Produces:
  - `content.CreateReview(ctx, tx, rid uuid.UUID, by uuid.UUID, title string, assignee *uuid.UUID, revisions []uuid.UUID) (ReviewRequest, error)`, `UpdateReview(…, version int32, …)`, `SendReview(ctx, tx, rid, id uuid.UUID, version int32, now time.Time) (recipients []uuid.UUID, err error)`, `CancelReview`, `DecideReview(ctx, tx, rid, id uuid.UUID, by Approver, ev *Evidence, decisions []Decision, now time.Time) error` with `content.Decision{TargetID uuid.UUID; Decision string; SHA256 [32]byte; Comment string}`; `ListReviews`, `GetReview` (targets with approved content, revision content and `changed_fields`), `ListReviewQueue(ctx, tx, viewer uuid.UUID, assignee, state string)`, `ReviewAssignees`.
  - `SendReview` returns the Owner and active Managers; `DecideReview` returns the editors to notify; the handlers enqueue the Task 6 jobs through an interface `content.Notifier{ReviewSent(ctx, tx, rid, id uuid.UUID, users []uuid.UUID) error; ChangesRequested(ctx, tx, rid, rev uuid.UUID, users []uuid.UUID) error}` (a no-op in this task's tests).
  - Events: `review_request.created`, `review_request.sent`, `review_request.viewed`, `review.changes_requested`, `review_request.assignee_changed`, `review_request.closed`.

- [x] **Step 1: failing tests:** `TestReviewLifecycle` (create with draft targets, send moves them to `awaiting_approval` and freezes hashes, decide all → `completed`); `TestPartialCompletion`; `TestDecisionOnChangedTargetConflicts`; `TestDecisionsAreAtomic` (one invalid decision → nothing written); `TestApproveOutsideRequestDecidesTarget` (design note 7); `TestTargetInOneOpenRequestOnly`; `TestSendRefusesWithdrawnTarget`; `TestCancelHidesFromRestaurant`; `TestFirstViewRecordedOnceByRestaurantUser` (internal open does not set it); `TestAssigneeMustHoldContentReview`; `TestReviewQueueAcrossRestaurants` (assignee filters `me`, `unassigned`, `any`; Support and Photographer 403); `TestOnBehalfDecisionsNeedEvidence`; `TestOnBehalfDecisionRefusedForEditor`; `TestDecisionOnCancelledRequestConflicts` (409 `review_closed`); `TestApproveOutsideAndDecideDoNotDeadlock` (an outside approval and a batch decision on the same target in two goroutines, sentinel pattern: one decides, the other 409, no deadlock); `TestQueueCountsMatchTargets`; `TestReviewRoutesPermissionMatrix`; `TestForeignReviewRequestIsNotFound`; `TestStaleReviewVersionConflicts`.
- [x] **Step 2–3:** implement → tests PASS; regenerate the client; `make check`.
- [x] **Step 4:** commit `feat(content): review requests with assignee and per-target decisions (D-35, D-40)`; push.

### Task 6: Review emails

**Model:** Sonnet 5.6, `medium` (follows the auth email job).

**Files:** Create `services/api/internal/notify/review_job.go`, `review_job_test.go`, `templates/review_requested.txt`, `templates/changes_requested.txt`. Modify `notify/templates.go` (template data gains `RestaurantName`, `Count`), `notify/queries.sql`, `store/`, the worker registration in `services/api/cmd/menuly`, `httpserver/server.go` (the `content.Notifier` implementation that enqueues), `audit/events.go` (`email.sent.template` enum gains `review_requested`, `changes_requested`), doc 09 §4.4 (the same enum), doc 03 jobs table (`notify.review_email`, `notify.changes_requested_email`).

**Interfaces:**
- Consumes: Task 5 `content.Notifier`.
- Produces: River args `ReviewEmailArgs{ReviewRequestID, UserID uuid.UUID}` (kind `notify.review_email`) and `ChangesRequestedEmailArgs{RevisionID, UserID uuid.UUID}` (kind `notify.changes_requested_email`), unique by args; workers skip (logged reason, no error) when the request is no longer `sent_to_owner`, the revision no longer `changes_requested`, or the user is no longer an active Owner or Manager (review email) or is disabled; on send they record `email.sent {template, provider_message_id}` with the user as target.

- [x] **Step 1: failing tests:** `TestReviewEmailSentToOwnerAndManagers` (Staff and a removed Manager get none); `TestReviewEmailSkippedAfterCancel`; `TestChangesRequestedEmailToEditors` (the decider excluded); `TestReviewTemplatesRender` (English, subject line, link to `/r/{rid}/reviews/{id}`, no item content); `TestReviewEmailJobUniqueByArgs` (sending twice in one transaction enqueues one job per recipient). A retry after a send whose record failed may send twice, as for the auth emails (accepted).
- [x] **Step 2–3:** implement → tests PASS; `make check`.
- [x] **Step 4:** commit `feat(notify): review request and changes-requested emails (D-35, D-103)`; push.

### Task 7: Item form: offers and approval actions

**Model:** Sonnet 5.6, `medium` (screens like T7's; the evidence fields are shared with Task 8).

**Files:** Create `packages/menu-editor/src/OfferEditor.tsx`, `RevisionActions.tsx`, `offers.test.tsx`, `actions.test.tsx`. Modify `ItemForm.tsx`, `MenuScreen.tsx` (status per item: Draft, In internal review, Awaiting approval, Changes requested, Approved), `access.ts` (actions `approve`, `own_approve`, `on_behalf`, `external`, `review`, `dietary`), `menuApi.ts`, `fixtures.tsx`, `packages/i18n/src/en.ts`, `kn.ts`. Create `packages/approvals/` (package skeleton like `packages/menu-editor`) with `EvidenceFields.tsx`, `evidence.test.tsx`, exported for Tasks 7–9.

**Interfaces:**
- Consumes: Task 4 endpoints and menu read.
- Produces: `<EvidenceFields value onChange members />` (`method`, `agreed_by_user_id`, `agreed_at` as `datetime-local` in Asia/Kolkata, `note`) with `toEvidence(value): EvidenceRequest | FieldErrors`; `<RevisionActions item api rid onDone />`.

Behaviour: a `draft` or no open revision shows the form with "Save as Draft", "Save Changes & Approve" (`approve`, or `own_approve` on admin, with the evidence fields shown when `DietaryChanged` on the client is true; the server decides) and "Submit for approval" (enabled when the form has no unsaved change). `changes_requested` shows the comment above an editable form. `internal_review` and `awaiting_approval` show the content read-only with the actions the user holds: Approve / Request changes (restaurant), Approve on behalf / Request changes on behalf / Record external approval (admin, evidence required), Send to Owner / Return (admin, `content.review`), Withdraw. The offer editor shows one optional offer price per price entry (rupee input as T7) and optional start and end in IST; "Price on request" hides it.

- [x] **Step 1: failing tests:** `offer must be below the price`; `offers hidden for price on request`; `submit disabled with unsaved changes`; `save and approve sends the content with the draft ID and version`; `evidence fields appear for a dietary change on own approval`; `locked revision shows actions, not the form`; `changes requested shows the comment`; `stale hash reloads the item` (409 `content_changed`); `every new string has a Kannada entry` (existing i18n test); label-in-name tests for the new buttons in both languages.
- [x] **Step 2–3:** implement → `pnpm --filter @menuly/menu-editor test`, `pnpm --filter @menuly/approvals test` PASS; `pnpm check`.
- [x] **Step 4:** commit `feat(web): offers and approval actions in the item form (D-11, D-20)`; push.

### Task 8: Review screens in the restaurant dashboard

**Model:** Sonnet 5.6, `medium`.

**Files:** Create `packages/approvals/src/{ReviewScreen,RevisionDiff,ReviewList,approvalsApi}.tsx`, `review.test.tsx`; `apps/restaurant-dashboard/src/ReviewRoutes.tsx`. Modify `apps/restaurant-dashboard/src/routes.tsx` (`/r/:rid/reviews`, `/r/:rid/reviews/:id`, capability `content.approve`, nav key `reviews.title`), `RestaurantHome.tsx` (link with the pending count), `routes.test.tsx`, i18n.

**Interfaces:**
- Consumes: Task 5 `GET /review-requests`, `GET /review-requests/{id}`, `POST /review-requests/{id}/decisions`; Task 7 `EvidenceFields`.
- Produces: `<ReviewScreen api rid id />` (used by Task 9 with `api="admin"`, which adds the evidence fields); `<RevisionDiff approved revision entries />` (changed fields marked; allergens never shown as "none" for `not_provided`; offers as "₹120 → ₹99, until 31 Dec").

Behaviour: each pending item shows its changes against the approved content (or "New item"), with Approve and Request changes (comment box); "Approve all" sends one request with every pending item; decided items show their decision; a 409 reloads the request and says which item changed.

- [x] **Step 1: failing tests:** `shows only changed fields for an edited item`; `new item shows all fields`; `not provided is never shown as none`; `approve all sends every pending target with its hash`; `request changes needs a comment`; `reloads on 409`; route test `reviews hidden without content.approve` (Staff); `home shows waiting reviews`; `home makes no review request without content.approve` (Staff: no fetch, no error state).
- [x] **Step 2–3:** implement → tests PASS; `pnpm check`.
- [x] **Step 4:** commit `feat(web): review requests in the restaurant dashboard (D-35, FR-6.4)`; push.

### Task 9: Review queue and request builder in the admin dashboard

**Model:** Sonnet 5.6, `medium`.

**Files:** Create `apps/admin-dashboard/src/reviews/{Queue,RequestBuilder,ReviewRoutes}.tsx`, `reviews.test.tsx`. Modify `apps/admin-dashboard/src/routes.tsx` (`/reviews` with capability `content.review`; `/restaurants/:rid/reviews/new`, `/restaurants/:rid/reviews/:id` with `review.request.send`), `restaurants/Detail.tsx` (link to the restaurant's requests), i18n.

**Interfaces:** Consumes Task 5 endpoints, Task 8 `ReviewScreen`, Task 7 `EvidenceFields`.

Behaviour: the queue filters by assignee (Me, Unassigned, Everyone) and state (Open, Closed), newest first; the builder lists the restaurant's items with an open revision and their state, with checkboxes, a title, an assignee picker, Save and Send; a sent request shows its targets read-only with on-behalf decisions; Cancel asks for confirmation.

- [x] **Step 1: failing tests:** `queue filters by assignee`; `builder lists only items with an open revision`; `send needs at least one item`; `stale version reloads`; `on-behalf decision needs evidence`; route tests for Support and Photographer (no link, 403 screen).
- [x] **Step 2–3:** implement → tests PASS; `pnpm check`.
- [x] **Step 4:** commit `feat(admin): review queue by assignee and review request builder (D-40)`; push.

### Task 10: Approval journeys and documents

**Model:** Sonnet 5.6, `medium`.

**Files:** Create `e2e/journeys/approval.spec.ts`. Modify `e2e/lib/db.ts` (helpers to read approvals), `menu-entry.spec.ts` if the new buttons need it; doc 02 E6 (FR-6.5 channels and capacities as built, FR-4.15 offers; FR-6.2, FR-6.7 and §4.4 are Task 3's), doc 04 §2 ("External approval", "Approval": evidence fields), doc 06 row T8 status line (at the close).

- [x] **Step 1: journeys (desktop and 360 px, axe WCAG 2.1 A and AA):**
  - `team request, owner approves by email link`: a Menuly Admin creates two items, builds and sends a review request; Mailpit holds one email for the Owner and one for the Manager; the Owner opens the link, approves one item and requests changes on the other with a comment; the admin queue shows the request `partially_completed`; the menu read shows the approved name.
  - `owner saves and approves`: the Owner edits an approved item's description and chooses Save Changes & Approve; the item shows Approved.
  - `external approval refused for allergens, on behalf with evidence accepted`: a Menuly Admin's allergen change cannot be recorded as a WhatsApp approval (the error is shown); a second Menuly Admin approves it on behalf with evidence; the approval names that admin as approver.
  - `offer on a price entry`: the Owner adds an offer below the Full price with an end date and approves.
- [x] **Step 2:** run the journeys with the local stack (T7 handoff "Traps" for the environment) → PASS; rerun the journeys of "Landing pages changed" above.
- [x] **Step 3:** docs as listed; `make check`.
- [x] **Step 4:** commit `test(e2e): approval journeys; docs for T8`; push.

### Build-phase end checks

- [x] `make check` with `MENULY_TEST_DATABASE_URL` (check with `go test -v` that the database tests ran); `make migrate` and `make rlscheck` on a fresh database; the journeys of Task 10, those of "Landing pages changed" and `quick-update`; record results and anything not run in Progress.

## Exit check (doc 06 T8) and evidence

| Item | Evidence |
|---|---|
| Item revisions with content hashes | `TestHashOfferLessUnchanged`, `TestHashOffers`, `TestApproveStaleHashConflicts` |
| Owner or Manager "Save Changes & Approve" / "Save as Draft" | `TestSaveAndApproveByOwner`, `TestSaveAndApproveCapability`; journey `owner saves and approves` |
| Submit for approval | `TestSubmitByManager`, `TestSubmitStaleVersionConflicts`, `TestInternalReviewReturnAndSend`, `TestReviewLifecycle`; `submit disabled with unsaved changes` |
| Review requests with assignee | `TestReviewLifecycle`, `TestAssigneeMustHoldContentReview`, `TestReviewQueueAcrossRestaurants`; journey `team request, owner approves by email link` |
| Per-target decisions | `TestPartialCompletion`, `TestDecisionsAreAtomic`, `TestApproveOutsideRequestDecidesTarget` |
| External approval with evidence, recorder ≠ approver, refused for dietary and allergen changes (D-12, D-110) | `TestExternalRecordedApproval`, `TestRecorderNeverApprover`, `TestExternalRefusedForEditorRecorder`, `TestExternalOfAdminEditByOtherRecorder`, `TestExternalRefusedForDietaryChange`, `TestApprovalEvidenceCheck`; journey `external approval refused …` |
| Email notifications (D-35) | `TestReviewEmailSentToOwnerAndManagers`, `TestChangesRequestedEmailToEditors`; journey (Mailpit) |
| Offers as governed revision content | `TestValidateOffers`, `TestOfferRowsImmutableAfterDraft`, `TestOfferFollowsEntryAfterReorder`; journey `offer on a price entry` |
| From T5: approval on behalf (D-101 (f)), its `approver_capacity`, refused without evidence | `TestOnBehalfNeedsEvidence`, `TestOnBehalfRefusedForEditor`, `TestOnBehalfDecisionsNeedEvidence` |
| From T7: `approved_revision_id` names an approved revision of the same item | `TestApprovedRevisionRule`, `TestOneApprovedRevisionPerItem`, `TestConcurrentApprovalsLeaveOneApproved` |
| Platform Owner's own edit (D-101 (h), D-109) | `TestOwnEditOnlyWhenSoleEditor`, `TestOwnEditDietaryNeedsEvidence` |
| Isolation and permission suites green | `TestIsolationSuite`, `TestContentWorkflowIsolation`, `TestPermissionSuite`, `TestForeignRevisionIsNotFound`, `TestForeignReviewRequestIsNotFound` |

## Progress

| Task | State | Commit |
|---|---|---|
| 1 Content workflow migration | done 2026-12-19. `TestApprovedRevisionRule`, `TestOneApprovedRevisionPerItem`, `TestOfferRowsImmutableAfterDraft`, `TestApprovalsAppendOnly`, `TestApprovalEvidenceCheck`, `TestRecorderNeverApprover`, `TestReviewRequestsInternalRead`, `TestContentWorkflowIsolation`, a grants test and `TestContentWorkflowMigrationDownAndUp` RED (relation missing, no rule or index) then GREEN, no skips; after the task review the triggers lock rows `FOR SHARE`: `TestOfferInsertWaitsForConcurrentSubmit` and `TestApprovedRevisionRuleUnderConcurrentSupersede` RED (not blocked) then GREEN three runs in a row; `TestIsolationSuite` green with the new tables in its snapshot; `make migrate` (10 migrations) and `make rlscheck` OK on a fresh database; `make check` exit 0 with `MENULY_TEST_DATABASE_URL` set. For Task 3: every path that changes a revision's state or moves the pointer locks the item `FOR UPDATE` first (the rule's `FOR SHARE` on the item at commit otherwise deadlocks); the concurrent-supersede test does not yet check which error it gets | `7886e83`, `bb835c3` |
| 2 Content rules | done 2026-12-19. `TestHashOfferLessUnchanged` (T7 golden hex unchanged), `TestHashOffers`, `TestValidateOffers`, `TestDietaryChanged`, `TestValidateEvidence`, `TestCanTransition` (49 pairs), `TestValidateComment`, `ChangedFields` with offers RED (types missing: compile failure) then GREEN under `-race`; `FuzzValidateContent` with offers 15 s and `FuzzValidateEvidenceAndComment` 10 s clean; `make check` exit 0 (database tests skipped: none in this task). For Task 3: `offer_duplicate` indexes follow the client's order and `ValidateOffers` the sorted order, so map them back; evidence and comment errors use bare field keys | `08e8d70` |
| 3 Revision workflow service | done 2026-12-19. Every test the task lists RED (`content.ApproveInput` and `tenancy.ActiveApprover` undefined; the catalog save answered `version_conflict`, not `revision_locked`) then GREEN; `go test -race -v` on content, catalog and tenancy: 175 passed, no skips; `TestApprovedRevisionRuleUnderConcurrentSupersede` now asserts `40P01` or `approved_revision_rule`. After the task review: `TestPrefixedKeepsPlainErrors`, `TestReviseDraftOfAnotherStateIsStale` and a locked save with a bad offer RED then GREEN; the internal Jain and Vegan refusals, `TestApprovalRacesDraftSave` (12 rounds, sentinel pattern) and the recorder field check added; `make check` exit 0 with `MENULY_TEST_DATABASE_URL` set. Calls: `Withdraw` takes the actor; `LockForDecision` locks the requests, then the item; the Jain and Vegan capability is needed when either flag differs from the approved revision; offer errors name rows in the client's order; evidence errors are `evidence.*` fields. For Task 4: 400 when an external approval carries `agreed_by_user_id`; the 422 field codes in OpenAPI. For Task 5: a request sent while a withdraw or decision waits on the item lock is missed by `LockOpenRequestsOf`, so re-check pending targets after the item lock | `92309c9`, `276dece` |
| 4 Revision endpoints, capability, menu read | done 2026-12-19. RED: `authz.RestaurantsOwnEditApprove` undefined; `TestSaveAndApproveCapability` 422 `action_invalid`, `TestMenuReadApprovedAndName` 400 (offer fields unknown), `TestMenuReadQueryCount` 5 queries; `TestRevisionRoutesPermissionMatrix`, `TestContentHashFormat`, `TestApproveInApp` routes not in the OpenAPI contract; then GREEN. `go test -race -v` on authz, catalog, content, tenancy and httpserver, no skips; `make check` exit 0 with `MENULY_TEST_DATABASE_URL` set. After the task review: the offer 422 codes in both `postItemRevision` descriptions, `TestRevisionActionValidation` (missing `action` 400, unknown 422), request schemas matching the handlers (`evidence` allowed and answered 422 `evidence_not_allowed`, `comment` answered 422 `comment_required`, `/return` without a body), `TestSaveAndApproveJainVeganNeedsDietaryCapability`, `encoding/hex` in `ParseSHA256`; these tests cover existing behaviour and passed first run; `make check` exit 0 (one rerun for the known menu-editor flake). Calls: Photographer on the menu read gets 404 (no `restaurants.access_all`), not 403; the menu read runs 6 queries; `save_and_approve` answers 200 `{approval_id, revision}`, the other approvals 200 `{approval_id}`, state moves 204; `SaveAndApprove` takes only the item lock (a draft is never a target of a sent request; Task 5 keeps that true). Minor, kept: the permission matrix checks each route against its own group's roles (44 pairs; the other group is covered by the absent-route checks); the app `postItemRevision` description repeats the offer codes | `6d6f491`, `2c15917` |
| 5 Review requests | done 2026-12-20. The service tests the task lists RED (review functions undefined) then GREEN; the handler tests (`TestReviewRoutesPermissionMatrix` over 12 routes × 7 roles, `TestForeignReviewRequestIsNotFound`, `TestCancelHidesFromRestaurant`, `TestFirstViewRecordedOnceByRestaurantUser`, `TestReviewQueueAcrossRestaurants`) were written after the routes and have no failing-first run; `go test -race -v` with the database: 1246 passed, the only skip `TestSMTPToMailpit`; `make check` exit 0. The send race of Task 3 is closed in two halves: `SendReview` locks the request, then its targets' items in ID order, then the revisions; `Withdraw` and `LockForDecision` re-read the sent requests after the item lock and answer 409 `in_open_review`; `TestSendWaitsForDecisionLocks` runs the six interleavings and fails with either half removed. Migration `00011_review_target_delete.sql` grants `DELETE` on `review_targets` with a trigger that allows it only in a draft request (00010 gave none, so a target could not be removed from a draft); doc 05 updated. After the task review: one item-content JSON shape in `content/contentjson.go` used by catalog; `TestQueueCountsMatchTargets`; `TestReviewTargetDeleteMigrationDownAndUp`; a decision on an archived target's item answers 409 `target_not_open`; a restaurant decision on a request cancelled as a draft answers 404; the review handlers in `content/reviews_handlers.go`; `make check` exit 0 (one rerun for an `auth-ui` flake). Calls: `DecideReview` returns `([]ChangesNotice, error)` (the editors to notify); the revision-level request-changes also calls `content.Notifier` (nil until Task 6); a restaurant decision on a draft request answers 404 (the service answers 409 `review_closed`). Minor, kept: `UpdateReview` raises `version` for a patch that changes nothing and each restaurant decision raises it; `TestDecisionsLockItemsInOrder` adds little contention | `e0f7b69`, `467f561` |
| 6 Review emails | done 2026-12-20. The code came before the tests: in place of a RED run, removing the state and approver checks made `TestReviewEmailSentToOwnerAndManagers` and `TestReviewEmailSkippedAfterCancel` fail, and restoring them made them pass; `TestReviewEmailsEndToEnd` drives the real routes and queue; `go test -race -v` with the database on notify, content, httpserver and `cmd/menuly`; `make check` exit 0. After the task review: both workers share one `notify.ReviewMailer`; an internal editor without a role holding `restaurants.draft.edit` is skipped (`not_an_editor`; the test failed with the check removed); `TestAPIRoutesFailsWithoutReviewQueue`; `TestChangesRequestedEmailToEditors` asserts the decider is excluded; the emails are checked to carry no item name; `make check` exit 0. Calls: the job args also carry `restaurant_id` (the `river_job` tenant policy requires it; uniqueness is still one job per request or revision and user); the changes-requested worker also skips a restaurant editor who is no longer an active member; the count is the pending items when the email is sent; doc 03's `notify.email` row is replaced by the two job rows | `a260819`, `b3569da` |
| 7 Item form | done 2026-12-20. Every test the task lists RED (21 failing) then GREEN; menu-editor 96, approvals 8, i18n 9 passed; `make check` exit 0; no new dependency. After the task review: the field errors `evidence: external_not_allowed_dietary` and `evidence: evidence_required` have their own messages (the dietary one says to approve in the app or on the restaurant's behalf); a Save Changes & Approve answered `evidence_required` shows the evidence fields; `approver_invalid` marks the "Who approved" select; an unknown 409 reloads with the version-conflict message; Approve and Approve on behalf are disabled with an explanation for Jain-friendly or Vegan content without the dietary capability; Withdraw asks for confirmation; offers compare in paise; Kannada label-in-name tests for every new button; 15 tests RED then GREEN; menu-editor 112, approvals 9, i18n 9; `make check` exit 0. Calls: an admin action "Send to internal review" for a draft (`POST /revisions/{rev}/internal-review`, `restaurants.draft.edit`), since no other screen moves an item into `internal_review` and Send to Owner and Return would never show; `toEvidence` returns `{evidence} | {errors}`; `RevisionActions` takes an extra `onConflict`. Not run: a browser, axe and 360 px check of the new screens (jsdom only; `menu-entry` runs in Task 10) | `6255d66`, `a362c46` |
| 8 Restaurant review screens | done 2026-12-20. Every test the task lists RED (modules missing) then GREEN; approvals 28 and restaurant-dashboard 27 passed; `make check` exit 0; no new dependency. After the task review: a 409 reloads the request and names every target whose decision changed under the `target_decided` message (the hash a decision is checked against is frozen at send, so a hash change cannot be the cause); decided items read "Approved." / "Changes requested." / "Comment: …" (the response does not say who decided); the Kannada screens use ಪರಿಶೀಲನೆ for review, as the existing strings do; one `formatRupees` in `@menuly/approvals`, used by menu-editor; two tests RED then GREEN; approvals 29; `make check` exit 0. Calls: `ReviewScreen` takes `backTo` and `RevisionDiff` takes the server's `changedFields`; "Approve all" shows with two or more pending items; the admin `ReviewScreen` (evidence fields) is built and tested, routed in Task 9. Not run: a browser, axe and 360 px check (jsdom only). Minor, kept: an unknown 409 code (reload and the generic message) has no test; the review screens do not yet show the read-only dashboard state (T11) | `f360ea8`, `beb6ae6` |
| 9 Admin queue and builder | done 2026-12-20. Every test the task lists RED then GREEN; approvals 31, admin-dashboard 48; `make check` exit 0 (two reruns for the known flakes). From the Task 8 review: the admin `ReviewScreen` keeps the evidence across decisions and shows `actions.members_failed` when the members read fails. After the task review: the request view takes its state and version from `ReviewScreen`'s reads (`onLoaded`), so a Cancel after a decision sends the raised version and Cancel is hidden once the request is closed; a failed send after a new request is saved keeps its message on the saved draft; `target_not_open` and `target_in_open_review` reload the item list with messages that hold in both languages; the restaurant's request list and its Detail link need `review.request.send`; the members read has a retry; the Support and Photographer tests use the real role capabilities, with the 403 on a request; 9 tests RED then GREEN; approvals 32, admin-dashboard 61; `make check` exit 0. Calls: the request's assignee field is `assigned_to` (the brief says `assignee_user_id`); admin-dashboard depends on `@menuly/approvals`; a route `/restaurants/:rid/reviews` lists one restaurant's requests. Known limit: the server names no item for `target_not_open` and `target_in_open_review`, so the builder cannot say which item to remove. Not run: a browser, axe and 360 px check (jsdom only). Minor, kept: one extra read at load chooses between the builder and the review screen | `f5c7216`, `f249ad5` |
| 10 Journeys and documents | done 2026-12-20. `approval.spec.ts`: the four journeys at desktop and 360 px with axe WCAG 2.1 A and AA on Chromium, 8 passed (the database checks name the approver, capacity, channel and evidence); the journeys of "Landing pages changed" (`restaurant-invitation`, `restaurant-onboarding` with Staff, `password-reset`, `restaurant-optional-totp`, `ui-language` in Kannada, `menu-entry`, `internal-first-login`) 16 passed; doc 02 FR-6.5 and FR-4.15 and doc 04 §2 follow the code; `make check` exit 0. After the task review: the Mailpit helpers fail on a bad response; the journey marks the known limit below with a comment and a `test.fixme` (skipped at both sizes). The emailed review link survives login since the follow-up below; the `test.fixme` became a real test. Calls: journey 3 waits for the next minute so that `agreed_at` is not before `submitted_at` (the form takes minutes). Not run: Firefox and WebKit (Chromium build 1243 from `/opt/pw-browsers`; the pull request runs the other browsers) | `97f8c5a`, `1ce5d2c` |

Build-phase end checks (2026-12-20): `make migrate` (11 migrations, River, 7 system roles) and `make rlscheck` (`schema "public" OK`) on a fresh database; `make check` with `MENULY_TEST_DATABASE_URL` set exit 0, and `go test -v` on content, catalog and notify ran the database tests (one skip, `TestSMTPToMailpit`, which needs a Mailpit server); journeys on Chromium: `approval` 8 passed, the "Landing pages changed" list 16 passed, `quick-update` 2 passed. Not run: Firefox, WebKit and CI (GitHub shows no runs for this branch).

Follow-up, the founder's decision of 2026-12-20 (login return path): after login, including the TOTP verify and enrolment steps, both dashboards return to the page the signed-out visitor asked for, else `/`. The path travels in router state only, is never sent to the server or logged, and `safeReturnPath` (`packages/auth-ui/src/returnPath.ts`) accepts only a same-app path. It checks the path when it is captured and when it is used, on the normalised form: no `//`, no scheme or host, no backslash, encoded leading slash or control character, at most 2,048 characters, never an auth path. Any move to signed out drops the path, so the next login on the tab lands on `/`. The tests failed first and then passed: auth-ui 102, with a table of `safeReturnPath` cases; `approval` (including "the review link survives login"), `restaurant-invitation`, `restaurant-onboarding`, `password-reset`, `restaurant-optional-totp`, `internal-first-login` and `ui-language` passed on Chromium; `make check` exit 0. The security review found three Low issues (the checks ran before normalisation; logout from the "access closed" screen kept the path; tests that could not fail) and all three were fixed. The re-review approved. Minor, kept: no test of the signed in → error → retry → signed out path; the `/` branch could also drop a path after a lost session. Commits `5ccd73f`, `3d5918b`.

## Review phase

Reviews run on 2026-12-20 over the whole branch against `main` (merge base `badef8e`): `/code-review high`, `security-reviewer`, `spec-reviewer`. No Critical, High or Medium finding. Findings, merged where two reviews found the same thing (CR code review, SR security review, SP spec review):

| ID | Finding | Source | Proposed |
|---|---|---|---|
| R1 | A sent request with a pending target whose item is archived never closes; "Approve all" always answers `target_not_open` (`content/reviews.go` `DecideReview`; archive is allowed at any time, FR-4.13) | CR | Fix; the behaviour is a founder question |
| R2 | `tenancy.ActiveApprover` and `ActiveApprovers` ignore `users.status` (no current impact: restaurant accounts are not disabled today) | CR, SP L8 | Fix |
| R3 | The "Who agreed" and "Who approved" pickers filter members by role name, not by `content.approve` (`EvidenceFields.tsx`, `RevisionActions.tsx`) | CR, SR, SP L1 | Fix: members carry a server-computed `can_approve` |
| R4 | The decisions body is capped at 16 KiB, so a batch above about 100 targets is a 400; `too_many_decisions` is unreachable | SR | Fix: a larger limit on the decisions route, test with 300 targets |
| R5 | `review_targets` of a sent or closed request can be updated in the database (only `DELETE` is guarded) | SR, SP L7 | Fix: a `BEFORE UPDATE` trigger and a test |
| R6 | `Approve` and `RequestChanges` trust the stored `content_sha256` and do not recompute it from the loaded content (unconfirmed; a T7 switch-back save could make them drift) | SR | Fix: refuse when `Hash(content)` differs |
| R7 | The changes-requested email ignores current access (an internal editor no longer assigned, a restaurant editor without `content.draft.edit`) | SR | Fix |
| R8 | The review email says "Nothing is shown on your public menu until you approve", which suggests approval publishes (D-13) | SP L2 | Fix the wording, assert it in the template test |
| R9 | Docs 02 FR-6.9 and doc 04 §2 and §5.1 leave out the Platform Owner's own edit with evidence (D-109) and the team's request for changes on behalf | SP L3 | Fix the documents |
| R10 | RV-5 (doc 08) and `in_app_decision_pct` (doc 09) do not say how `internal_on_behalf` and `platform_owner_own_edit` count | SP L4 | Doc 09 classification; doc 08 is a founder question |
| R11 | `notify` and `content` queries read or write other modules' tables, against doc 03 §5 | SP L5 | Record the exceptions in doc 03 §5 |
| R12 | The login return path is described only in this plan, in no design document and not in the register | SP L6 | Describe it in doc 03; a register entry is a founder question |

Founder decisions (2026-12-20): R1, an archived item leaves the open review requests sent with it (its target becomes `item_archived` and needs no decision); R10, on-behalf and own-edit approvals are reported apart and count in neither class of RV-5, doc 08 unchanged; R12, doc 03 only, no register entry.

Outcomes:

| ID | Outcome | Commit |
|---|---|---|
| R1 | Fixed: migration 00013, `item_archived` decision, `archived_count`; archive locks the item's open requests first | `a9cc1b9` |
| R2 | Fixed: approver queries require an active account | `baf11e9` |
| R3 | Fixed: `Member.can_approve` from the server; both pickers use it | `7cad1ad` |
| R4 | Fixed: 64 KiB limit on the decisions route; 300 decisions accepted, 301 refused with `too_many_decisions` | `53329bb` |
| R5 | Fixed: migration 00012 `BEFORE UPDATE` trigger on `review_targets` | `8ac409e` |
| R6 | Fixed: decisions refuse a revision whose stored hash differs from its content | `baf11e9` |
| R7 | Fixed: the email goes only to editors who still hold access | `dfe5382` |
| R8 | Fixed: "Approving does not change your public menu; the Menuly team publishes approved changes." | `4582f38` |
| R9 | Fixed: doc 02 FR-6.9, doc 04 §2 and §5.1 | this commit |
| R10 | Fixed: doc 09 §6.3 defines `in_app_decision_pct` | this commit |
| R11 | Fixed: doc 03 §5 names the exceptions | this commit |
| R12 | Fixed: doc 03 §13 describes the return path | this commit |

claude-security "scan changes" (2026-12-21, medium effort, `44fd0fa` against `main`, 141 files): 0 findings, verification status `verified`, 7 of 7 researchers returned.

`/run` on the real stack (2026-12-21; PostgreSQL 16, Mailpit, Caddy; Chromium only, 1280 px and 360 px): all 38 journeys pass, axe included. Firefox and WebKit: not run here (not installed in the cloud image; `browser.yml` runs them in CI). It found two things, both fixed:

- The journeys' database reset cleared `review_targets.approval_id` before it switched the table's triggers off, which the trigger of migration 00012 refuses. The reset now switches them off first; the trigger is unchanged.
- The text of an archived target ran into the corners of its badge. It is plain text now.

The archived target (R1) was also checked by hand-driven browser steps at 360 px in English and Kannada: the item shows as archived with no buttons, the other item can still be approved, the request then closes as Completed, and there is no overflow and no axe finding.

## Handoff

- **Goal:** T8 governed content and approvals (doc 06 row T8).
- **Status:** build phase done; every task reviewed and pushed:
  - Tasks 1–3 (round A): `7886e83`, `bb835c3`, `08e8d70`, `92309c9`, `276dece`.
  - Task 4, revision endpoints, capability and menu read: `6d6f491`, `2c15917`.
  - Task 5, review requests: `e0f7b69`, `467f561`.
  - Task 6, review emails: `a260819`, `b3569da`.
  - Task 7, item form: `6255d66`, `a362c46`.
  - Task 8, restaurant review screens: `f360ea8`, `beb6ae6`.
  - Task 9, admin queue and builder: `f5c7216`, `f249ad5`.
  - Task 10, journeys and documents: `97f8c5a`, `1ce5d2c`.
  - Login return path follow-up: `5ccd73f`, `3d5918b`.
  - Progress commits are listed in the table above.

  Next phase: review.
- **Files changed (round B onward):**
  - Go: `services/api/internal/content/` (`handlers.go`, `reviews.go`, `reviews_handlers.go`, `contentjson.go`, tests), `catalog/`, `authz/` (`restaurants.own_edit.approve`), `tenancy/` (`review_support.go`, approver lookups), `notify/` (`review_job.go`, two templates), `httpserver/server.go`, `audit/events.go`, `cmd/menuly`.
  - Migration `00011_review_target_delete.sql`.
  - API contract: `openapi.yaml` and `packages/api-client/src/schema.d.ts`.
  - Web: `packages/menu-editor` (offers, approval actions), the new `packages/approvals`, `packages/auth-ui` (`returnPath.ts`, `AuthGate.tsx`, `TOTPEnrolScreen.tsx`), `packages/i18n` (English and Kannada), `apps/restaurant-dashboard` (reviews), `apps/admin-dashboard` (reviews, Detail link).
  - E2E: `e2e/journeys/approval.spec.ts`, `e2e/lib/db.ts`, `e2e/lib/mail.ts`.
  - Docs 02, 03, 04, 05, 09.
- **Decisions made:**
  - The founder's decision (2026-12-20): the review link survives login, fixed in T8.
  - Calls made in the build (the Progress rows list them; the founder may override):
    - Photographer gets 404 on the menu read.
    - Migration 00011 grants `DELETE` on `review_targets` only for a draft request.
    - The send race is closed in two halves: `SendReview` locks the items, and the decision paths re-check after the item lock.
    - The email jobs carry `restaurant_id`.
    - An admin action "Send to internal review".
    - Neutral wording on decided items.
    - The Kannada term ಪರಿಶೀಲನೆ for review.
    - The assignee field is `assigned_to`.
    - The return path travels in router state only.
- **Questions for the founder:** none open. One known limit to accept or schedule, below: send conflicts name no item.
- **Commands and tests run:**
  - With `MENULY_TEST_DATABASE_URL` set: `make check` exit 0 after each task. `go test -race -v` on the touched Go packages ran the database tests; the only skip is `TestSMTPToMailpit`, which needs a Mailpit server.
  - Build-phase end checks on a fresh database: `make migrate` (11 migrations, River, 7 system roles) and `make rlscheck` (`schema "public" OK`).
  - Journeys on Chromium, desktop and 360 px, with axe:
    - `approval` 10 passed, including "the review link survives login".
    - The "Landing pages changed" list passed: `restaurant-invitation`, `restaurant-onboarding`, `password-reset`, `restaurant-optional-totp`, `ui-language`, `menu-entry`, `internal-first-login`.
    - `quick-update` 2 passed.
    - auth-ui 102 tests.
  - Not run: Firefox, WebKit and CI. GitHub shows no check runs for this branch's commits; CI runs on the pull request.
- **Review results:**
  - Each task got a task review, and each fix round a scoped re-review; all approved.
  - The login return path got a security review (three Low findings, all fixed) and a security re-review (approved).
  - Not run yet: the review phase (`security-reviewer` and `spec-reviewer` on the whole diff), and a whole-branch review.
  - Minor findings kept for the review phase:
    - Task 4: the permission matrix checks each route against its own group's roles; the app `postItemRevision` description repeats the offer codes.
    - Task 5: `UpdateReview` raises `version` for a patch that changes nothing, and each restaurant decision raises it; `TestDecisionsLockItemsInOrder` adds little contention.
    - Task 8: an unknown 409 on the review screen has no test.
    - Task 9: one extra read at load chooses between the builder and the review screen.
    - Login return path: no test of signed in → error → retry → signed out; the `/` branch could also drop a path after a lost session.
- **Open issues and known limits:**
  - A send that fails with `target_not_open` or `target_in_open_review` names no item. The builder reloads and asks the admin to check; naming the item needs the problem to carry revision IDs.
  - The review screens do not show the read-only dashboard state; T11 owns that.
  - The handler tests of Task 5 and the code of Task 6 were written before their tests. Mutation checks stood in for the failing-first run.
  - Still as in the plan phase: an email may be sent twice after a River retry, and a fast price update below an offer is not blocked until T11.
  - Known flakes in `make check`: menu-editor `item.test.tsx` "saves the prices twice in a row", and an auth-ui `window.location.hash` test.
- **Traps found:**
  - `/security-review` fails in this checkout, because `origin/HEAD` is not set. Use the `security-reviewer` subagent on a written diff instead.
  - The e2e environment needs PostgreSQL 16 (`pg_ctlcluster 16 main start`), the three `*.menuly.localhost` hosts in `/etc/hosts`, a Mailpit binary (`E2E_MAILPIT_BIN`), `PLAYWRIGHT_CHROMIUM_EXECUTABLE=/opt/pw-browsers/chromium-1243/…/chrome` (it works, although Playwright expects build 1259), `E2E_BROWSERS=chromium` and a superuser `DATABASE_URL`. A reset container loses the hosts and the cluster.
  - A review decision is checked against the hash frozen at send, so a 409 after a decision is `target_decided`, never a changed hash.
  - Every decision raises the request's `version`, so a screen that keeps an old read gets a false `version_conflict`.
  - The `river_job` tenant policy refuses a job whose args lack `restaurant_id`.
  - A subagent stopped by a usage limit can be resumed; one stopped by the founder cannot, and needs a new dispatch.
- **Lessons** (candidates; the founder approves rule changes):
  1. A `REVIEW.md` line: "A trigger that checks another row at commit locks that row `FOR SHARE`, and a concurrency test proves it" (from round A).
  2. A `REVIEW.md` line: "A screen that shows a record another actor can change takes its version from its latest read, and a 409 test scripts the conflict the server can really produce" (Tasks 8 and 9).
  3. A doc 13 §8 check: "Every emailed link is opened signed out in a journey" (the lost review link).
  4. A plan check: "Every state transition the routes table offers has a screen that triggers it" (Task 7's missing internal-review action).
- **Next action:** `/clear`, `/model opus`, `/effort high`, `/start T8`: the review phase.
