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
  created_by, editors, created_at)
VALUES (
  @id, @restaurant_id, @item_id, @revision_no, @based_on_revision_id,
  @name_en, @description_en, @ingredients_en, @dietary_class, @jain_friendly, @vegan,
  @allergen_state, @allergen_codes, @portion_en, @offer_valid_from, @offer_valid_to, @provenance, @content_sha256,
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
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::bigint[] AS offer_amounts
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
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::bigint[] AS offer_amounts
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
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::bigint[] AS offer_amounts
FROM menu_items i
JOIN menu_item_revisions r ON r.restaurant_id = i.restaurant_id AND r.id = i.approved_revision_id
WHERE i.restaurant_id = @restaurant_id AND i.archived_at IS NULL;

-- name: DeleteRevisionOffers :exec
-- A draft save replaces the revision's offers: app_tenant has no UPDATE on them.
DELETE FROM menu_item_revision_offers WHERE restaurant_id = @restaurant_id AND revision_id = @revision_id;

-- name: InsertRevisionOffer :exec
INSERT INTO menu_item_revision_offers (restaurant_id, revision_id, price_entry_id, offer_amount_paise)
VALUES (@restaurant_id, @revision_id, @price_entry_id, @offer_amount_paise);

-- name: RevisionItem :one
-- The item of a revision, read without a lock: callers lock the requests and the
-- item first, then the revision (lock order, T8 plan).
SELECT item_id FROM menu_item_revisions WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: LockItem :one
-- The item row, locked until the transaction ends: every change of a revision's
-- state or of the approved-revision pointer holds it (the deferred rule of
-- migration 00010 takes FOR SHARE locks on the item at commit).
SELECT id, approved_revision_id
FROM menu_items
WHERE restaurant_id = @restaurant_id AND id = @id AND archived_at IS NULL
FOR UPDATE;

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
       r.provenance, r.content_sha256, r.editors, r.submitted_at,
       ARRAY(SELECT o.price_entry_id FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::uuid[] AS offer_entry_ids,
       ARRAY(SELECT o.offer_amount_paise FROM menu_item_revision_offers o
             WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id ORDER BY o.price_entry_id)::bigint[] AS offer_amounts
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
  channel, recorded_by_user_id, recorded_at, evidence_method, evidence_agreed_by_user_id, evidence_agreed_at, evidence_note, review_target_id)
VALUES (@id, @restaurant_id, 'item_revision', @target_id, @target_content_sha256, @approver_user_id, @approver_capacity, @approved_at,
  @channel, @recorded_by_user_id, @recorded_at, @evidence_method, @evidence_agreed_by_user_id, @evidence_agreed_at, @evidence_note, @review_target_id);
