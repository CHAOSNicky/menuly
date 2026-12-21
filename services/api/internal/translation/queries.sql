-- Queries of the translation package (T8a, doc 05 §3.4). The package reads the
-- approved English it translates from the catalog's tables (doc 03 §5).

-- name: RestaurantForShare :one
-- Holds the restaurant's language selection until the transaction ends.
SELECT id FROM restaurants WHERE id = @id FOR SHARE;

-- name: RestaurantForUpdate :one
-- Locks the restaurant to change its language selection.
SELECT id FROM restaurants WHERE id = @id FOR UPDATE;

-- name: ApproverKind :one
SELECT approver_kind FROM restaurant_language_approvers WHERE restaurant_id = @restaurant_id AND locale = @locale;

-- name: Approvers :many
SELECT locale, approver_kind FROM restaurant_language_approvers WHERE restaurant_id = @restaurant_id;

-- name: SaveApprover :exec
INSERT INTO restaurant_language_approvers (restaurant_id, locale, approver_kind, set_by, set_at)
VALUES (@restaurant_id, @locale, @approver_kind, @set_by, @set_at)
ON CONFLICT (restaurant_id, locale) DO UPDATE SET approver_kind = excluded.approver_kind, set_by = excluded.set_by, set_at = excluded.set_at;

-- name: ItemSources :many
-- The approved English of every unarchived item that has one.
SELECT i.id, r.name_en, r.description_en, r.ingredients_en, r.portion_en
FROM menu_items i
JOIN menu_item_revisions r ON r.restaurant_id = i.restaurant_id AND r.id = i.approved_revision_id
WHERE i.restaurant_id = @restaurant_id AND i.archived_at IS NULL;

-- name: CategorySources :many
SELECT id, name_en FROM menu_categories WHERE restaurant_id = @restaurant_id AND archived_at IS NULL;

-- name: LabelSources :many
-- The distinct custom price labels of the unarchived items.
SELECT DISTINCT p.label_custom::text AS label
FROM menu_item_price_entries p
JOIN menu_items i ON i.restaurant_id = p.restaurant_id AND i.id = p.item_id
WHERE p.restaurant_id = @restaurant_id AND p.label_custom IS NOT NULL AND i.archived_at IS NULL;

-- name: CurrentTranslations :many
-- The open and the live rows of every subject and locale.
SELECT locale, subject_type, subject_key::text AS subject_key, state, source_sha256
FROM translations
WHERE restaurant_id = @restaurant_id AND state IN ('draft','checked','awaiting_approval','changes_requested','approved','outdated');
