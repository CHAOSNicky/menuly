-- Queries of the content module (doc 03 §5: a module queries only its own
-- tables). They run in the catalog's restaurant transaction (db.InRestaurantTx),
-- with the item row locked by the caller.

-- name: NextRevisionNo :one
SELECT (coalesce(max(revision_no), 0) + 1)::int AS revision_no
FROM menu_item_revisions
WHERE restaurant_id = @restaurant_id AND item_id = @item_id;

-- name: InsertDraft :one
INSERT INTO menu_item_revisions (
  id, restaurant_id, item_id, revision_no, based_on_revision_id,
  name_en, description_en, ingredients_en, dietary_class, jain_friendly, vegan,
  allergen_state, allergen_codes, portion_en, offer_valid_from, offer_valid_to, provenance, content_sha256,
  cook_minutes, spice_level, serves_min, serves_max, calories_kcal, highlight,
  created_by, editors, created_at)
VALUES (
  @id, @restaurant_id, @item_id, @revision_no, @based_on_revision_id,
  @name_en, @description_en, @ingredients_en, @dietary_class, @jain_friendly, @vegan,
  @allergen_state, @allergen_codes, @portion_en, @offer_valid_from, @offer_valid_to, @provenance, @content_sha256,
  @cook_minutes, @spice_level, @serves_min, @serves_max, @calories_kcal, @highlight,
  @created_by, @editors, @now)
RETURNING id, revision_no, version;

-- name: OpenDraftForUpdate :one
-- The item's open revision (one at most: one_open_draft_per_item), locked until
-- the transaction ends, with its offers (entry IDs and amounts, in entry ID order).
SELECT r.id, r.revision_no, r.version, r.state, r.name_en, r.description_en, r.ingredients_en, r.dietary_class, r.jain_friendly, r.vegan,
       r.allergen_state, r.allergen_codes, r.portion_en, r.offer_valid_from, r.offer_valid_to, r.provenance, r.content_sha256, r.editors, r.review_comment,
       ARRAY(SELECT o.price_entry_id FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::uuid[] AS offer_entry_ids,
       ARRAY(SELECT o.offer_amount_paise FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::bigint[] AS offer_amounts,
       r.cook_minutes, r.spice_level, r.serves_min, r.serves_max, r.calories_kcal, r.highlight,
       ARRAY(SELECT p.item_id FROM menu_item_revision_pairs p
             WHERE p.restaurant_id = r.restaurant_id AND p.revision_id = r.id ORDER BY p.position)::uuid[] AS pair_item_ids,
       r.dietary_confirmed_by, r.dietary_confirmed_at, r.dietary_confirmed_via, r.dietary_recorded_by
FROM menu_item_revisions r
WHERE r.restaurant_id = @restaurant_id AND r.item_id = @item_id
  AND r.state IN ('draft', 'internal_review', 'awaiting_approval', 'changes_requested')
FOR UPDATE OF r;

-- name: SaveDraft :execrows
UPDATE menu_item_revisions
SET name_en = @name_en, description_en = @description_en, ingredients_en = @ingredients_en,
    dietary_class = @dietary_class, jain_friendly = @jain_friendly, vegan = @vegan,
    allergen_state = @allergen_state, allergen_codes = @allergen_codes, portion_en = @portion_en,
    offer_valid_from = @offer_valid_from, offer_valid_to = @offer_valid_to, provenance = @provenance, content_sha256 = @content_sha256, editors = @editors,
    cook_minutes = @cook_minutes, spice_level = @spice_level, serves_min = @serves_min, serves_max = @serves_max,
    calories_kcal = @calories_kcal, highlight = @highlight,
    version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id AND state = 'draft' AND version = @version;

-- name: ListOpenDrafts :many
-- Every open revision of the restaurant's unarchived items, for the menu read,
-- with its offers as two arrays in entry ID order (no query per revision).
SELECT r.id, r.item_id, r.revision_no, r.version, r.state, r.name_en, r.description_en, r.ingredients_en, r.dietary_class,
       r.jain_friendly, r.vegan, r.allergen_state, r.allergen_codes, r.portion_en, r.offer_valid_from, r.offer_valid_to,
       r.provenance, r.content_sha256, r.review_comment,
       ARRAY(SELECT o.price_entry_id FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::uuid[] AS offer_entry_ids,
       ARRAY(SELECT o.offer_amount_paise FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::bigint[] AS offer_amounts,
       r.cook_minutes, r.spice_level, r.serves_min, r.serves_max, r.calories_kcal, r.highlight,
       ARRAY(SELECT p.item_id FROM menu_item_revision_pairs p
             WHERE p.restaurant_id = r.restaurant_id AND p.revision_id = r.id ORDER BY p.position)::uuid[] AS pair_item_ids,
       r.dietary_confirmed_by, r.dietary_confirmed_at, r.dietary_confirmed_via, r.dietary_recorded_by
FROM menu_item_revisions r
JOIN menu_items i ON i.restaurant_id = r.restaurant_id AND i.id = r.item_id
WHERE r.restaurant_id = @restaurant_id AND i.archived_at IS NULL
  AND r.state IN ('draft', 'internal_review', 'awaiting_approval', 'changes_requested');

-- name: ListApprovedRevisions :many
-- The approved revision of every unarchived item of the restaurant that has one,
-- for the menu read, with its offers as two arrays in entry ID order.
SELECT r.id, r.item_id, r.revision_no, r.name_en, r.description_en, r.ingredients_en, r.dietary_class,
       r.jain_friendly, r.vegan, r.allergen_state, r.allergen_codes, r.portion_en, r.offer_valid_from, r.offer_valid_to,
       r.content_sha256,
       ARRAY(SELECT o.price_entry_id FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::uuid[] AS offer_entry_ids,
       ARRAY(SELECT o.offer_amount_paise FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::bigint[] AS offer_amounts,
       r.cook_minutes, r.spice_level, r.serves_min, r.serves_max, r.calories_kcal, r.highlight,
       ARRAY(SELECT p.item_id FROM menu_item_revision_pairs p
             WHERE p.restaurant_id = r.restaurant_id AND p.revision_id = r.id ORDER BY p.position)::uuid[] AS pair_item_ids,
       r.dietary_confirmed_by, r.dietary_confirmed_at, r.dietary_confirmed_via, r.dietary_recorded_by
FROM menu_items i
JOIN menu_item_revisions r ON r.restaurant_id = i.restaurant_id AND r.id = i.approved_revision_id
WHERE i.restaurant_id = @restaurant_id AND i.archived_at IS NULL;

-- name: RevisionsByID :many
-- The revisions of the restaurant with these IDs, whatever their state: the
-- ones a version of the live menu holds.
SELECT r.id, r.item_id, r.revision_no, r.name_en, r.description_en, r.ingredients_en, r.dietary_class,
       r.jain_friendly, r.vegan, r.allergen_state, r.allergen_codes, r.portion_en, r.offer_valid_from, r.offer_valid_to,
       r.content_sha256,
       ARRAY(SELECT o.price_entry_id FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::uuid[] AS offer_entry_ids,
       ARRAY(SELECT o.offer_amount_paise FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::bigint[] AS offer_amounts,
       r.cook_minutes, r.spice_level, r.serves_min, r.serves_max, r.calories_kcal, r.highlight,
       ARRAY(SELECT p.item_id FROM menu_item_revision_pairs p
             WHERE p.restaurant_id = r.restaurant_id AND p.revision_id = r.id ORDER BY p.position)::uuid[] AS pair_item_ids,
       r.dietary_confirmed_by, r.dietary_confirmed_at, r.dietary_confirmed_via, r.dietary_recorded_by
FROM menu_item_revisions r
WHERE r.restaurant_id = @restaurant_id AND r.id = ANY (@ids::uuid[]);

-- name: DeleteRevisionOffers :exec
-- A draft save replaces the revision's offers: app_tenant has no UPDATE on them.
DELETE FROM menu_item_revision_offers WHERE restaurant_id = @restaurant_id AND revision_id = @revision_id;

-- name: InsertRevisionOffer :exec
INSERT INTO menu_item_revision_offers (restaurant_id, revision_id, price_entry_id, offer_amount_paise)
VALUES (@restaurant_id, @revision_id, @price_entry_id, @offer_amount_paise);

-- name: DeleteRevisionPairs :exec
DELETE FROM menu_item_revision_pairs WHERE restaurant_id = @restaurant_id AND revision_id = @revision_id;

-- name: InsertRevisionPair :exec
INSERT INTO menu_item_revision_pairs (restaurant_id, revision_id, position, item_id)
VALUES (@restaurant_id, @revision_id, @position, @item_id);

-- name: RevisionItem :one
-- The item of a revision, read without a lock: callers lock the requests and the
-- item first, then the revision (lock order, T8 plan).
SELECT item_id FROM menu_item_revisions WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: LockItem :one
-- The item row, locked until the transaction ends: every change of a revision's
-- state or of the approved-revision pointer holds it (the deferred rule of
-- migration 00010 takes FOR SHARE locks on the item at commit).
-- NO KEY UPDATE: an order line's foreign key must still be able to read the dish.
SELECT id, approved_revision_id
FROM menu_items
WHERE restaurant_id = @restaurant_id AND id = @id AND archived_at IS NULL
FOR NO KEY UPDATE;

-- name: LockOpenRequestsOf :many
-- The sent review requests that hold a pending target on the revision, locked
-- in ID order.
SELECT r.id
FROM review_requests r
WHERE r.restaurant_id = @restaurant_id AND r.state = 'sent_to_owner'
  AND EXISTS (SELECT 1 FROM review_targets t
              WHERE t.restaurant_id = r.restaurant_id AND t.review_request_id = r.id
                AND t.target_type = 'item_revision' AND t.target_id = @revision_id AND t.decision = 'pending')
ORDER BY r.id
FOR UPDATE OF r;

-- name: RevisionForUpdate :one
-- A revision with its offers, locked until the transaction ends.
SELECT r.id, r.item_id, r.revision_no, r.version, r.state, r.name_en, r.description_en, r.ingredients_en, r.dietary_class,
       r.jain_friendly, r.vegan, r.allergen_state, r.allergen_codes, r.portion_en, r.offer_valid_from, r.offer_valid_to,
       r.provenance, r.content_sha256, r.editors, r.submitted_at, r.created_at,
       ARRAY(SELECT o.price_entry_id FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::uuid[] AS offer_entry_ids,
       ARRAY(SELECT o.offer_amount_paise FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::bigint[] AS offer_amounts,
       r.cook_minutes, r.spice_level, r.serves_min, r.serves_max, r.calories_kcal, r.highlight,
       ARRAY(SELECT p.item_id FROM menu_item_revision_pairs p
             WHERE p.restaurant_id = r.restaurant_id AND p.revision_id = r.id ORDER BY p.position)::uuid[] AS pair_item_ids,
       r.dietary_confirmed_by, r.dietary_confirmed_at, r.dietary_confirmed_via, r.dietary_recorded_by
FROM menu_item_revisions r
WHERE r.restaurant_id = @restaurant_id AND r.id = @id
FOR UPDATE OF r;

-- name: MoveRevision :execrows
-- Moves a revision from one state to another (approve, supersede, discard).
UPDATE menu_item_revisions SET state = @to_state
WHERE restaurant_id = @restaurant_id AND id = @id AND state = @from_state;

-- name: MoveRevisionWith :execrows
-- Moves a revision and sets its submission time (kept when null) and its
-- comment (replaced: a submit clears the earlier round's comment).
UPDATE menu_item_revisions
SET state = @to_state, submitted_at = coalesce(sqlc.narg(submitted_at)::timestamptz, submitted_at), review_comment = sqlc.narg(review_comment)::text
WHERE restaurant_id = @restaurant_id AND id = @id AND state = @from_state;

-- name: SupersedeApproved :many
-- Every approved revision of the item becomes superseded (one at most: the
-- one_approved_revision_per_item index), before the next one is approved.
UPDATE menu_item_revisions SET state = 'superseded'
WHERE restaurant_id = @restaurant_id AND item_id = @item_id AND state = 'approved'
RETURNING id;

-- name: PointItemAt :execrows
UPDATE menu_items SET approved_revision_id = @revision_id, updated_at = @now
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: InsertApproval :exec
INSERT INTO approvals (id, restaurant_id, target_type, target_id, target_content_sha256, approver_user_id, approver_capacity, approved_at,
  channel, recorded_by_user_id, recorded_at, evidence_method, evidence_agreed_by_user_id, evidence_agreed_at, evidence_note, review_target_id,
  change_request_id)
VALUES (@id, @restaurant_id, 'item_revision', @target_id, @target_content_sha256, @approver_user_id, @approver_capacity, @approved_at,
  @channel, @recorded_by_user_id, @recorded_at, @evidence_method, @evidence_agreed_by_user_id, @evidence_agreed_at, @evidence_note, @review_target_id,
  @change_request_id);

-- Review requests (T8 Task 5, design notes 7, 9 and 13).

-- name: InsertReview :exec
-- locale is set for a request of one language's translations (D-113).
INSERT INTO review_requests (id, restaurant_id, title, created_by, assigned_to, target_count, pending_count, locale)
VALUES (@id, @restaurant_id, @title, @created_by, @assigned_to, @target_count, @target_count, sqlc.narg(locale));

-- name: GetReviewRow :one
SELECT * FROM review_requests WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: LockReview :one
-- The review request, locked until the transaction ends: the first lock of
-- every change of a request (lock order, T8 plan).
SELECT * FROM review_requests WHERE restaurant_id = @restaurant_id AND id = @id FOR UPDATE;

-- name: UpdateReviewFields :one
-- Every change of a request raises its version. The counts are those of the
-- targets: pending_count is the number of targets that are not decided.
UPDATE review_requests
SET title = @title, assigned_to = @assigned_to, target_count = @target_count, pending_count = @pending_count, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id
RETURNING *;

-- name: SendReviewRow :one
UPDATE review_requests SET state = 'sent_to_owner', sent_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id
RETURNING *;

-- name: CancelReviewRow :one
UPDATE review_requests SET state = 'cancelled', closed_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id
RETURNING *;

-- name: InsertReviewTarget :exec
INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256)
VALUES (@id, @restaurant_id, @review_request_id, 'item_revision', @target_id, @target_content_sha256)
ON CONFLICT (review_request_id, target_type, target_id) DO UPDATE SET target_content_sha256 = EXCLUDED.target_content_sha256;

-- name: DeleteReviewTargetsExcept :exec
-- Removes the targets of a draft request that are not in the list (the
-- database refuses it for any other request, migration 00011).
DELETE FROM review_targets
WHERE restaurant_id = @restaurant_id AND review_request_id = @review_request_id AND NOT (target_id = ANY (@keep::uuid[]));

-- name: FreezeTargetHashes :exec
-- At send, each target takes the hash of its revision: the content the
-- restaurant is asked to decide.
UPDATE review_targets t SET target_content_sha256 = r.content_sha256
FROM menu_item_revisions r
WHERE t.restaurant_id = @restaurant_id AND t.review_request_id = @review_request_id AND t.target_type = 'item_revision'
  AND r.restaurant_id = t.restaurant_id AND r.id = t.target_id;

-- name: ReviewRevisions :many
-- The revisions a request names or may name, as the transaction sees them now:
-- state, item, whether the item is archived, and whether the revision is a
-- pending target of a sent request other than except_request.
SELECT r.id, r.item_id, r.state, r.content_sha256, (i.archived_at IS NOT NULL)::boolean AS archived,
       EXISTS (SELECT 1 FROM review_targets t
               JOIN review_requests q ON q.restaurant_id = t.restaurant_id AND q.id = t.review_request_id
               WHERE t.restaurant_id = r.restaurant_id AND t.target_type = 'item_revision' AND t.target_id = r.id
                 AND t.decision = 'pending' AND q.state = 'sent_to_owner' AND q.id <> @except_request::uuid)::boolean AS held
FROM menu_item_revisions r
JOIN menu_items i ON i.restaurant_id = r.restaurant_id AND i.id = r.item_id
WHERE r.restaurant_id = @restaurant_id AND r.id = ANY (@ids::uuid[]);

-- name: LockItemsOfRevisions :many
-- The unarchived items of the revisions, locked in ascending ID order (lock
-- order, T8 plan: the rows are locked in the order they are returned).
-- NO KEY UPDATE: an order line's foreign key must still be able to read the dish.
SELECT i.id FROM menu_items i
WHERE i.restaurant_id = @restaurant_id AND i.archived_at IS NULL
  AND i.id IN (SELECT r.item_id FROM menu_item_revisions r WHERE r.restaurant_id = @restaurant_id AND r.id = ANY (@ids::uuid[]))
ORDER BY i.id
FOR NO KEY UPDATE OF i;

-- name: LockRevisionsForSend :many
-- The revisions, locked in ascending ID order, after their items.
SELECT id, item_id, state, content_sha256 FROM menu_item_revisions
WHERE restaurant_id = @restaurant_id AND id = ANY (@ids::uuid[])
ORDER BY id
FOR UPDATE;

-- name: OpenRequestsOf :many
-- The sent requests that hold a pending target on the revision, not locked:
-- the check after the item lock that a request sent meanwhile was not missed.
SELECT r.id
FROM review_requests r
WHERE r.restaurant_id = @restaurant_id AND r.state = 'sent_to_owner'
  AND EXISTS (SELECT 1 FROM review_targets t
              WHERE t.restaurant_id = r.restaurant_id AND t.review_request_id = r.id
                AND t.target_type = 'item_revision' AND t.target_id = @revision_id AND t.decision = 'pending')
ORDER BY r.id;

-- name: ReviewTargetsForDecision :many
SELECT t.id, t.target_id AS revision_id, t.decision, t.target_content_sha256, r.item_id
FROM review_targets t
JOIN menu_item_revisions r ON r.restaurant_id = t.restaurant_id AND r.id = t.target_id
WHERE t.restaurant_id = @restaurant_id AND t.review_request_id = @review_request_id AND t.target_type = 'item_revision'
ORDER BY t.id;

-- name: PendingTargetOf :one
-- The pending target a sent request holds on the revision (one at most).
SELECT t.id FROM review_targets t
JOIN review_requests q ON q.restaurant_id = t.restaurant_id AND q.id = t.review_request_id
WHERE t.restaurant_id = @restaurant_id AND t.target_type = 'item_revision' AND t.target_id = @revision_id
  AND t.decision = 'pending' AND q.state = 'sent_to_owner';

-- name: DecidePendingTargets :many
-- Decides the pending targets of sent requests on the revision (design note 7).
UPDATE review_targets t
SET decision = @decision, approval_id = @approval_id, comment = @comment, decided_at = @now, decided_by = @decided_by
FROM review_requests q
WHERE t.restaurant_id = @restaurant_id AND t.target_type = 'item_revision' AND t.target_id = @revision_id AND t.decision = 'pending'
  AND q.restaurant_id = t.restaurant_id AND q.id = t.review_request_id AND q.state = 'sent_to_owner'
RETURNING t.id, t.review_request_id;

-- name: ApplyTargetDecision :one
-- Moves one target from pending to approved or changes_requested in the
-- request's counts; the request closes when nothing is pending: completed when
-- no target had changes requested (every target was approved or set aside
-- because its item was archived), otherwise partially_completed.
UPDATE review_requests
SET pending_count = pending_count - 1,
    approved_count = approved_count + @approved::int,
    changes_requested_count = changes_requested_count + @changes::int,
    version = version + 1,
    state = CASE WHEN pending_count - 1 = 0 AND kind <> 'onboarding'
                 THEN CASE WHEN changes_requested_count + @changes::int = 0 THEN 'completed' ELSE 'partially_completed' END
                 ELSE state END,
    closed_at = CASE WHEN pending_count - 1 = 0 AND kind <> 'onboarding' THEN @now ELSE closed_at END
WHERE restaurant_id = @restaurant_id AND id = @id
RETURNING state, sent_at, approved_count, changes_requested_count, pending_count, archived_count;

-- name: LockRequestsOfItems :many
-- The sent review requests that hold a pending target on a revision, a
-- translation or a photo of any of the items, locked in ID order: the first
-- locks of an archive or a save of photos (lock order, T8 plan).
SELECT r.id
FROM review_requests r
WHERE r.restaurant_id = @restaurant_id AND r.state = 'sent_to_owner'
  AND EXISTS (SELECT 1 FROM review_targets t
              LEFT JOIN menu_item_revisions v ON t.target_type = 'item_revision' AND v.restaurant_id = t.restaurant_id AND v.id = t.target_id
              LEFT JOIN translations tr ON t.target_type IN ('item_translation','text_translation') AND tr.restaurant_id = t.restaurant_id AND tr.id = t.target_id
              LEFT JOIN photo_versions p ON t.target_type = 'photo_version' AND p.restaurant_id = t.restaurant_id AND p.id = t.target_id
              WHERE t.restaurant_id = r.restaurant_id AND t.review_request_id = r.id AND t.decision = 'pending'
                AND (v.item_id = ANY (@item_ids::uuid[]) OR tr.item_id = ANY (@item_ids::uuid[]) OR p.item_id = ANY (@item_ids::uuid[])))
ORDER BY r.id
FOR UPDATE OF r;

-- name: SetAsideTargetsOfItem :many
-- Sets aside the pending targets of sent requests on revisions, translations and
-- photos of the item (decision item_archived) and returns the request of each.
UPDATE review_targets t
SET decision = 'item_archived', decided_at = @now
FROM review_requests q
WHERE t.restaurant_id = @restaurant_id AND t.decision = 'pending'
  AND q.restaurant_id = t.restaurant_id AND q.id = t.review_request_id AND q.state = 'sent_to_owner'
  AND ((t.target_type = 'item_revision' AND t.target_id IN (
          SELECT v.id FROM menu_item_revisions v WHERE v.restaurant_id = @restaurant_id AND v.item_id = @item_id::uuid))
    OR (t.target_type IN ('item_translation','text_translation') AND t.target_id IN (
          SELECT tr.id FROM translations tr WHERE tr.restaurant_id = @restaurant_id AND tr.item_id = @item_id::uuid))
    OR (t.target_type = 'photo_version' AND t.target_id IN (
          SELECT p.id FROM photo_versions p WHERE p.restaurant_id = @restaurant_id AND p.item_id = @item_id::uuid)))
RETURNING t.review_request_id;

-- name: LockBrandingRequests :many
-- The sent requests with a pending target on a branding version or on a
-- translation of the restaurant's words, locked in ID order: what a Save of
-- the branding locks before it moves them.
SELECT r.id
FROM review_requests r
WHERE r.restaurant_id = @restaurant_id AND r.state = 'sent_to_owner'
  AND EXISTS (SELECT 1 FROM review_targets t
              LEFT JOIN translations v ON t.target_type = 'text_translation' AND v.restaurant_id = t.restaurant_id AND v.id = t.target_id
              WHERE t.restaurant_id = r.restaurant_id AND t.review_request_id = r.id AND t.decision = 'pending'
                AND (t.target_type = 'branding_revision' OR v.subject_type = 'restaurant'))
ORDER BY r.id
FOR UPDATE OF r;

-- name: SetAsideBrandingTargets :many
-- Sets aside the pending targets of sent requests on branding versions that a
-- Save replaces (decision replaced), and returns the request of each.
UPDATE review_targets t
SET decision = 'replaced', decided_at = @now
FROM review_requests q
WHERE t.restaurant_id = @restaurant_id AND t.decision = 'pending' AND t.target_type = 'branding_revision' AND t.target_id = ANY (@ids::uuid[])
  AND q.restaurant_id = t.restaurant_id AND q.id = t.review_request_id AND q.state = 'sent_to_owner'
RETURNING t.review_request_id;

-- name: ApplyArchivedTargets :one
-- Moves n targets of the request from pending to archived; the request closes
-- when nothing is pending, as ApplyTargetDecision closes it.
UPDATE review_requests
SET pending_count = pending_count - @n::int,
    archived_count = archived_count + @n::int,
    version = version + 1,
    state = CASE WHEN pending_count - @n::int = 0 AND kind <> 'onboarding'
                 THEN CASE WHEN changes_requested_count = 0 THEN 'completed' ELSE 'partially_completed' END
                 ELSE state END,
    closed_at = CASE WHEN pending_count - @n::int = 0 AND kind <> 'onboarding' THEN @now ELSE closed_at END
WHERE restaurant_id = @restaurant_id AND id = @id
RETURNING state, sent_at, approved_count, changes_requested_count, pending_count, archived_count;

-- name: ReviewTargetRows :many
-- The targets of a request with the content of their revisions and offers.
SELECT t.id AS target_id, t.decision, t.comment, t.decided_at, t.decided_by,
       r.id AS revision_id, r.item_id, r.revision_no, r.state AS revision_state, r.content_sha256,
       r.name_en, r.description_en, r.ingredients_en, r.dietary_class, r.jain_friendly, r.vegan, r.allergen_state, r.allergen_codes,
       r.portion_en, r.offer_valid_from, r.offer_valid_to,
       ARRAY(SELECT o.price_entry_id FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::uuid[] AS offer_entry_ids,
       ARRAY(SELECT o.offer_amount_paise FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::bigint[] AS offer_amounts,
       r.cook_minutes, r.spice_level, r.serves_min, r.serves_max, r.calories_kcal, r.highlight,
       ARRAY(SELECT p.item_id FROM menu_item_revision_pairs p
             WHERE p.restaurant_id = r.restaurant_id AND p.revision_id = r.id ORDER BY p.position)::uuid[] AS pair_item_ids
FROM review_targets t
JOIN menu_item_revisions r ON r.restaurant_id = t.restaurant_id AND r.id = t.target_id
WHERE t.restaurant_id = @restaurant_id AND t.review_request_id = @review_request_id AND t.target_type = 'item_revision'
ORDER BY t.id;

-- name: ApprovedRevisionsOf :many
-- The approved revision of each of the items that has one, with its offers.
SELECT r.id, r.item_id, r.revision_no, r.name_en, r.description_en, r.ingredients_en, r.dietary_class,
       r.jain_friendly, r.vegan, r.allergen_state, r.allergen_codes, r.portion_en, r.offer_valid_from, r.offer_valid_to, r.content_sha256,
       ARRAY(SELECT o.price_entry_id FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::uuid[] AS offer_entry_ids,
       ARRAY(SELECT o.offer_amount_paise FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::bigint[] AS offer_amounts,
       r.cook_minutes, r.spice_level, r.serves_min, r.serves_max, r.calories_kcal, r.highlight,
       ARRAY(SELECT p.item_id FROM menu_item_revision_pairs p
             WHERE p.restaurant_id = r.restaurant_id AND p.revision_id = r.id ORDER BY p.position)::uuid[] AS pair_item_ids,
       r.dietary_confirmed_by, r.dietary_confirmed_at, r.dietary_confirmed_via, r.dietary_recorded_by
FROM menu_items i
JOIN menu_item_revisions r ON r.restaurant_id = i.restaurant_id AND r.id = i.approved_revision_id
WHERE i.restaurant_id = @restaurant_id AND i.id = ANY (@item_ids::uuid[]);

-- name: PriceEntriesOf :many
-- The price entries of the items, for the offers of a review screen.
SELECT id, item_id, label_code, label_custom, amount_paise
FROM menu_item_price_entries
WHERE restaurant_id = @restaurant_id AND item_id = ANY (@item_ids::uuid[])
ORDER BY item_id, sort_order, id;

-- name: ListReviewRows :many
-- A restaurant's requests in the given states, the latest first.
SELECT * FROM review_requests
WHERE restaurant_id = @restaurant_id AND state = ANY (@states::text[])
ORDER BY coalesce(sent_at, created_at) DESC, id DESC
LIMIT 100;

-- name: ListReviewQueue :many
-- The requests of every restaurant the transaction's access mode shows
-- (internal_read, design note 13). assignee_filter is '' (any), 'none' or 'id'.
SELECT * FROM review_requests
WHERE state = ANY (@states::text[])
  AND (@assignee_filter::text = ''
       OR (@assignee_filter::text = 'none' AND assigned_to IS NULL)
       OR (@assignee_filter::text = 'id' AND assigned_to = @assignee_id::uuid))
ORDER BY coalesce(sent_at, created_at) DESC, id DESC
LIMIT 200;

-- name: MarkReviewViewed :one
-- Sets first_viewed_at on the first open; no row when it was set before.
UPDATE review_requests SET first_viewed_at = @now
WHERE restaurant_id = @restaurant_id AND id = @id AND first_viewed_at IS NULL
  AND state IN ('sent_to_owner', 'completed', 'partially_completed')
RETURNING sent_at;

-- name: RevisionEditors :one
SELECT editors FROM menu_item_revisions WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: LockTranslationRequests :many
-- The sent requests with a pending translation target on these items or
-- categories, locked in ID order.
SELECT r.id
FROM review_requests r
WHERE r.restaurant_id = @restaurant_id AND r.state = 'sent_to_owner'
  AND EXISTS (SELECT 1 FROM review_targets t
              JOIN translations v ON v.restaurant_id = t.restaurant_id AND v.id = t.target_id
              WHERE t.restaurant_id = r.restaurant_id AND t.review_request_id = r.id
                AND t.target_type IN ('item_translation','text_translation') AND t.decision = 'pending'
                AND (v.item_id = ANY (@items::uuid[]) OR v.category_id = ANY (@categories::uuid[])))
ORDER BY r.id
FOR UPDATE OF r;

-- name: TranslationRequestsOf :many
-- The same, not locked: the check after the subject's lock that a request sent
-- meanwhile was not missed.
SELECT r.id
FROM review_requests r
WHERE r.restaurant_id = @restaurant_id AND r.state = 'sent_to_owner'
  AND EXISTS (SELECT 1 FROM review_targets t
              JOIN translations v ON v.restaurant_id = t.restaurant_id AND v.id = t.target_id
              WHERE t.restaurant_id = r.restaurant_id AND t.review_request_id = r.id
                AND t.target_type IN ('item_translation','text_translation') AND t.decision = 'pending'
                AND (v.item_id = ANY (@items::uuid[]) OR v.category_id = ANY (@categories::uuid[])))
ORDER BY r.id;

-- name: LockRequestsOfDecision :many
-- What a decision on a revision locks before the item, in one ID order: the
-- sent requests that hold the revision and those that hold a translation of
-- its item.
SELECT r.id
FROM review_requests r
WHERE r.restaurant_id = @restaurant_id AND r.state = 'sent_to_owner'
  AND EXISTS (SELECT 1 FROM review_targets t
              LEFT JOIN translations v ON v.restaurant_id = t.restaurant_id AND v.id = t.target_id
              WHERE t.restaurant_id = r.restaurant_id AND t.review_request_id = r.id AND t.decision = 'pending'
                AND ((t.target_type = 'item_revision' AND t.target_id = @revision_id::uuid)
                  OR (t.target_type IN ('item_translation','text_translation') AND v.item_id = @item_id::uuid)))
ORDER BY r.id
FOR UPDATE OF r;

-- name: ItemsOfTargets :many
-- The items of the revisions that these targets of the request name.
SELECT DISTINCT r.item_id
FROM review_targets t
JOIN menu_item_revisions r ON r.restaurant_id = t.restaurant_id AND r.id = t.target_id
WHERE t.restaurant_id = @restaurant_id AND t.review_request_id = @review_request_id AND t.target_type = 'item_revision'
  AND t.id = ANY (@target_ids::uuid[]);

-- name: LockDecisionRequests :many
-- The decided request and the translation requests of the decided items,
-- locked in ID order.
SELECT r.id
FROM review_requests r
WHERE r.restaurant_id = @restaurant_id
  AND (r.id = @id::uuid OR (r.state = 'sent_to_owner' AND EXISTS (
        SELECT 1 FROM review_targets t
        JOIN translations v ON v.restaurant_id = t.restaurant_id AND v.id = t.target_id
        WHERE t.restaurant_id = r.restaurant_id AND t.review_request_id = r.id
          AND t.target_type IN ('item_translation','text_translation') AND t.decision = 'pending'
          AND v.item_id = ANY (@items::uuid[]))))
ORDER BY r.id
FOR UPDATE OF r;

-- name: SetAsideTranslationTargets :many
-- Sets aside the pending targets of sent requests on these translations and
-- returns the request of each.
UPDATE review_targets t
SET decision = @decision, decided_at = @now
FROM review_requests q
WHERE t.restaurant_id = @restaurant_id AND t.target_type IN ('item_translation','text_translation')
  AND t.target_id = ANY (@ids::uuid[]) AND t.decision = 'pending'
  AND q.restaurant_id = t.restaurant_id AND q.id = t.review_request_id AND q.state = 'sent_to_owner'
RETURNING t.review_request_id;

-- name: InsertTranslationTarget :exec
INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256)
VALUES (@id, @restaurant_id, @review_request_id, @target_type, @target_id, @target_content_sha256);

-- name: TranslationTargets :many
SELECT id, target_id, target_type, decision, comment, decided_at, decided_by, target_content_sha256
FROM review_targets
WHERE restaurant_id = @restaurant_id AND review_request_id = @review_request_id AND target_type IN ('item_translation','text_translation')
ORDER BY id;

-- name: DecideTarget :execrows
UPDATE review_targets
SET decision = @decision, approval_id = @approval_id, comment = @comment, decided_at = @now, decided_by = @decided_by
WHERE restaurant_id = @restaurant_id AND review_request_id = @review_request_id AND id = @id AND decision = 'pending';

-- name: SetDietaryConfirmation :exec
-- Sets who confirmed the diet details of a revision; all null clears it.
UPDATE menu_item_revisions
SET dietary_confirmed_by = @confirmed_by, dietary_confirmed_at = @confirmed_at, dietary_confirmed_via = @confirmed_via,
    dietary_recorded_by = @recorded_by
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: ItemsOfRevisions :many
-- The unarchived items of the revisions, in item ID order: the lock order.
SELECT DISTINCT r.item_id
FROM menu_item_revisions r
JOIN menu_items i ON i.restaurant_id = r.restaurant_id AND i.id = r.item_id
WHERE r.restaurant_id = @restaurant_id AND r.id = ANY (@ids::uuid[]) AND i.archived_at IS NULL
ORDER BY r.item_id;

-- name: SetAsideRevisionTargets :many
-- Sets aside the pending targets of sent requests on a revision that a Save
-- replaced, and returns the request of each.
UPDATE review_targets t
SET decision = 'replaced', decided_at = @now
FROM review_requests q
WHERE t.restaurant_id = @restaurant_id AND t.decision = 'pending' AND t.target_type = 'item_revision' AND t.target_id = @revision_id
  AND q.restaurant_id = t.restaurant_id AND q.id = t.review_request_id AND q.state = 'sent_to_owner'
RETURNING t.review_request_id;

-- name: UnconfirmedDietary :many
-- The approved versions of unarchived items that have diet or allergen details
-- nobody confirmed, in menu order.
SELECT r.id, r.item_id, r.name_en, r.dietary_class, r.jain_friendly, r.vegan, r.allergen_state, r.allergen_codes, r.content_sha256
FROM menu_items i
JOIN menu_item_revisions r ON r.restaurant_id = i.restaurant_id AND r.id = i.approved_revision_id
JOIN menu_categories c ON c.restaurant_id = i.restaurant_id AND c.id = i.category_id
WHERE i.restaurant_id = @restaurant_id AND i.archived_at IS NULL AND r.dietary_confirmed_by IS NULL
  AND (r.dietary_class IS NOT NULL OR r.jain_friendly OR r.vegan OR r.allergen_state <> 'not_provided')
ORDER BY c.sort_order, c.id, i.sort_order, i.id;

-- name: OnboardingRestaurant :one
-- What the approval of the whole menu needs of the restaurant.
SELECT status, onboarding_approved_at, unavailable_default, tax_display, enabled_locales, assigned_to
FROM restaurants WHERE id = @id;

-- name: LockOnboardingRestaurant :one
-- The same, locked first (lock order): no change of the menu passes it, since
-- each takes this row before anything else.
SELECT status, onboarding_approved_at, unavailable_default, tax_display, enabled_locales, assigned_to
FROM restaurants WHERE id = @id FOR NO KEY UPDATE;

-- name: PreviewWords :many
-- The words of the diet and allergen details and of the standard price labels.
-- A word of another language than English counts only once a Platform Owner
-- approved it (D-114).
SELECT t.kind, t.code, l.locale, l.label
FROM vocab_terms t JOIN vocab_labels l ON l.kind = t.kind AND l.code = t.code
WHERE t.kind IN ('dietary', 'dietary_attribute', 'allergen', 'price_label') AND t.active
  AND (l.locale = 'en' OR l.reviewed_at IS NOT NULL)
ORDER BY t.kind, t.sort_order, t.code, l.locale;

-- name: PreviewPlace :many
SELECT locality, city FROM restaurant_profiles WHERE restaurant_id = @restaurant_id;

-- name: PreviewName :one
SELECT display_name FROM restaurants WHERE id = @id;

-- name: LockAllOpenRequests :many
SELECT * FROM review_requests
WHERE restaurant_id = @restaurant_id AND state IN ('draft','sent_to_owner')
ORDER BY id
FOR UPDATE;

-- name: LockDefaultMenu :many
SELECT id FROM menus WHERE restaurant_id = @restaurant_id AND is_default FOR UPDATE;

-- name: LockMenuCategories :many
SELECT id FROM menu_categories WHERE restaurant_id = @restaurant_id AND archived_at IS NULL ORDER BY id FOR UPDATE;

-- name: LockMenuItems :many
-- NO KEY UPDATE: an order line's foreign key must still be able to read the dish.
SELECT id FROM menu_items WHERE restaurant_id = @restaurant_id AND archived_at IS NULL ORDER BY id FOR NO KEY UPDATE;

-- name: ApprovalCategories :many
SELECT id, name_en, visibility FROM menu_categories
WHERE restaurant_id = @restaurant_id AND archived_at IS NULL
ORDER BY sort_order, id;

-- name: ApprovalItems :many
-- With the approved photo of each dish, which the approval shows when a waiting
-- one is not in its request.
SELECT i.id, i.category_id, i.price_mode, i.availability, i.unavailable_display, i.visibility,
       p.id AS photo_id, p.content_sha256 AS photo_sha256
FROM menu_items i
LEFT JOIN photo_versions p ON p.restaurant_id = i.restaurant_id AND p.id = i.approved_photo_version_id
WHERE i.restaurant_id = @restaurant_id AND i.archived_at IS NULL
ORDER BY i.sort_order, i.id;

-- name: ApprovalPrices :many
SELECT e.id, e.item_id, e.label_code, e.label_custom, e.amount_paise
FROM menu_item_price_entries e
JOIN menu_items i ON i.restaurant_id = e.restaurant_id AND i.id = e.item_id
WHERE e.restaurant_id = @restaurant_id AND i.archived_at IS NULL
ORDER BY e.item_id, e.sort_order, e.id;

-- name: RequestTargets :many
SELECT id, target_type, target_id, target_content_sha256, decision FROM review_targets
WHERE restaurant_id = @restaurant_id AND review_request_id = @review_request_id
ORDER BY target_id;

-- name: InsertOnboardingReview :exec
INSERT INTO review_requests (id, restaurant_id, title, created_by, assigned_to, target_count, pending_count, kind)
VALUES (@id, @restaurant_id, @title, @created_by, @assigned_to, @target_count, @target_count, 'onboarding');

-- name: CloseOnboardingReview :one
UPDATE review_requests SET state = @state, closed_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id
RETURNING *;

-- name: EndOnboarding :exec
UPDATE restaurants SET onboarding_approved_at = @now, onboarding_approved_by = @approved_by WHERE id = @id;

-- name: OpenOnboardingReview :one
SELECT * FROM review_requests WHERE restaurant_id = @restaurant_id AND kind = 'onboarding' AND state = 'sent_to_owner';

-- Photos of dishes (Photos plan). The item's row lock guards its versions.

-- name: LockPhotoItems :many
-- The unarchived items of a save of photos, locked in ascending ID order.
-- NO KEY UPDATE: an order line's foreign key must still be able to read the dish.
SELECT id FROM menu_items
WHERE restaurant_id = @restaurant_id AND id = ANY (@ids::uuid[]) AND archived_at IS NULL
ORDER BY id
FOR NO KEY UPDATE;

-- name: CurrentPhotosOfItems :many
-- The open and the approved version of each item's photo.
SELECT id, item_id, state, source FROM photo_versions
WHERE restaurant_id = @restaurant_id AND item_id = ANY (@item_ids::uuid[])
  AND state IN ('waiting', 'changes_requested', 'approved');

-- name: LastPhotoNumbers :many
SELECT item_id, max(version_no)::int AS last_no FROM photo_versions
WHERE restaurant_id = @restaurant_id AND item_id = ANY (@item_ids::uuid[])
GROUP BY item_id;

-- name: ShownPhotos :many
-- The photo each unarchived dish shows: its open version, else its approved one.
SELECT DISTINCT ON (p.item_id) p.id, p.item_id, p.state, p.review_comment, p.content_sha256
FROM photo_versions p
JOIN menu_items i ON i.restaurant_id = p.restaurant_id AND i.id = p.item_id
WHERE p.restaurant_id = @restaurant_id AND i.archived_at IS NULL AND p.state IN ('waiting', 'changes_requested', 'approved')
ORDER BY p.item_id, (p.state = 'approved');

-- name: ShownPhotoOfItem :one
-- ShownPhotos for one dish. The caller guarantees that the dish is not
-- archived: this query does not check it.
SELECT id, item_id, state, review_comment, content_sha256 FROM photo_versions
WHERE restaurant_id = @restaurant_id AND item_id = @item_id AND state IN ('waiting', 'changes_requested', 'approved')
ORDER BY (state = 'approved')
LIMIT 1;

-- name: SupersedePhotos :exec
UPDATE photo_versions SET state = 'superseded' WHERE restaurant_id = @restaurant_id AND id = ANY (@ids::uuid[]);

-- name: SupersedeOpenPhotos :many
-- Every version of the restaurant that still waits or was sent back.
UPDATE photo_versions SET state = 'superseded'
WHERE restaurant_id = @restaurant_id AND state IN ('waiting', 'changes_requested')
RETURNING id, item_id;

-- name: SetAsidePhotoTargets :many
-- Sets aside the pending targets of sent requests on photos that a save
-- replaces or removes (decision replaced), and returns the request of each.
UPDATE review_targets t
SET decision = 'replaced', decided_at = @now
FROM review_requests q
WHERE t.restaurant_id = @restaurant_id AND t.decision = 'pending' AND t.target_type = 'photo_version' AND t.target_id = ANY (@ids::uuid[])
  AND q.restaurant_id = t.restaurant_id AND q.id = t.review_request_id AND q.state = 'sent_to_owner'
RETURNING t.review_request_id;

-- name: InsertPhotoVersion :exec
INSERT INTO photo_versions (id, restaurant_id, item_id, version_no, source, source_asset_id, edited_asset_id, content_sha256,
  integrity_checklist, state, confirmed_by, confirmed_at, confirmed_via, created_by, created_at)
VALUES (@id, @restaurant_id, @item_id, @version_no, @source, @source_asset_id, @edited_asset_id, @content_sha256,
  @integrity_checklist, @state, @confirmed_by, @confirmed_at, sqlc.narg(confirmed_via), @created_by, @now);

-- name: PointItemAtPhoto :exec
-- version_id null: the dish has no approved photo.
UPDATE menu_items SET approved_photo_version_id = @version_id, updated_at = @now
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: InsertPhotoApproval :exec
INSERT INTO approvals (id, restaurant_id, target_type, target_id, target_content_sha256, approver_user_id, approver_capacity, approved_at,
  channel, recorded_at, review_target_id, change_request_id)
VALUES (@id, @restaurant_id, 'photo_version', @target_id, @target_content_sha256, @approver_user_id, @approver_capacity, @now,
  @channel, @now, @review_target_id, @change_request_id);

-- name: InsertPhotoTarget :exec
INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256)
VALUES (@id, @restaurant_id, @review_request_id, 'photo_version', @target_id, @target_content_sha256);

-- name: ApproveWaitingPhoto :execrows
-- The confirmation of a waiting version that the onboarding approval approves.
UPDATE photo_versions SET state = 'approved', confirmed_by = @confirmed_by, confirmed_at = @now, confirmed_via = sqlc.narg(confirmed_via)
WHERE restaurant_id = @restaurant_id AND id = @id AND state = 'waiting';

-- name: SendBackPhoto :one
-- Returns who uploaded the version, to tell them.
UPDATE photo_versions SET state = 'changes_requested', review_comment = @comment
WHERE restaurant_id = @restaurant_id AND id = @id AND state = 'waiting'
RETURNING created_by;

-- name: OffersNotShown :one
-- Which approved offers of the dish that have not ended are not shown to
-- diners: one that is not below its price entry, or one whose entry is gone.
SELECT coalesce(bool_or(e.id IS NOT NULL), false)::boolean AS not_below_price,
       coalesce(bool_or(e.id IS NULL), false)::boolean AS price_gone
  FROM menu_items i
  JOIN menu_item_revisions r ON r.restaurant_id = i.restaurant_id AND r.id = i.approved_revision_id
  JOIN menu_item_revision_offers o ON o.restaurant_id = r.restaurant_id AND o.revision_id = r.id
  LEFT JOIN menu_item_price_entries e ON e.restaurant_id = i.restaurant_id AND e.item_id = i.id AND e.id = o.price_entry_id
  WHERE i.restaurant_id = @restaurant_id AND i.id = @item_id
    AND (e.id IS NULL OR o.offer_amount_paise >= e.amount_paise)
    AND (r.offer_valid_to IS NULL OR r.offer_valid_to > @now::timestamptz);

-- Going back to an earlier version of the live menu (D-197).

-- name: ApprovedPointers :many
SELECT id, approved_revision_id, approved_photo_version_id FROM menu_items
WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]);

-- name: RevisionProvenances :many
SELECT id, provenance FROM menu_item_revisions
WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]);

-- name: PhotoVersionsByID :many
SELECT id, source, source_asset_id, edited_asset_id, content_sha256, integrity_checklist FROM photo_versions
WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]);
