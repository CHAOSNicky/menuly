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
  allergen_state, allergen_codes, portion_en, provenance, content_sha256,
  created_by, editors, created_at)
VALUES (
  @id, @restaurant_id, @item_id, @revision_no, @based_on_revision_id,
  @name_en, @description_en, @ingredients_en, @dietary_class, @jain_friendly, @vegan,
  @allergen_state, @allergen_codes, @portion_en, @provenance, @content_sha256,
  @created_by, @editors, @now)
RETURNING id, revision_no, version;

-- name: OpenDraftForUpdate :one
-- The item's open revision (one at most: one_open_draft_per_item), locked until
-- the transaction ends.
SELECT id, revision_no, version, state, name_en, description_en, ingredients_en, dietary_class, jain_friendly, vegan,
       allergen_state, allergen_codes, portion_en, provenance, content_sha256, editors
FROM menu_item_revisions
WHERE restaurant_id = @restaurant_id AND item_id = @item_id
  AND state IN ('draft', 'internal_review', 'awaiting_approval', 'changes_requested')
FOR UPDATE;

-- name: SaveDraft :execrows
UPDATE menu_item_revisions
SET name_en = @name_en, description_en = @description_en, ingredients_en = @ingredients_en,
    dietary_class = @dietary_class, jain_friendly = @jain_friendly, vegan = @vegan,
    allergen_state = @allergen_state, allergen_codes = @allergen_codes, portion_en = @portion_en,
    provenance = @provenance, content_sha256 = @content_sha256, editors = @editors,
    version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id AND state = 'draft' AND version = @version;

-- name: ListOpenDrafts :many
-- Every open revision of the restaurant's unarchived items, for the menu read.
SELECT r.id, r.item_id, r.revision_no, r.version, r.name_en, r.description_en, r.ingredients_en, r.dietary_class,
       r.jain_friendly, r.vegan, r.allergen_state, r.allergen_codes, r.portion_en, r.provenance, r.content_sha256
FROM menu_item_revisions r
JOIN menu_items i ON i.restaurant_id = r.restaurant_id AND i.id = r.item_id
WHERE r.restaurant_id = @restaurant_id AND i.archived_at IS NULL
  AND r.state IN ('draft', 'internal_review', 'awaiting_approval', 'changes_requested');
