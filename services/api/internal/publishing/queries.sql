-- Queries of the versions of the live menu. They read what other modules
-- approved: the live menu is made of it. Every statement names the restaurant:
-- the worker's role passes by row-level security.

-- name: PublishLock :exec
-- The last lock of a transaction: versions of one restaurant are written one
-- after the other.
SELECT pg_advisory_xact_lock(hashtextextended('publish:' || (@restaurant_id::uuid)::text, 0));

-- name: LatestPublication :one
SELECT version_no, branding_revision_id FROM publications
WHERE restaurant_id = @restaurant_id
ORDER BY version_no DESC
LIMIT 1;

-- name: ApprovedItems :many
SELECT id, approved_revision_id, approved_photo_version_id, category_id, sort_order FROM menu_items
WHERE restaurant_id = @restaurant_id AND archived_at IS NULL AND approved_revision_id IS NOT NULL;

-- name: ApprovedCategories :many
SELECT id, name_en, sort_order FROM menu_categories
WHERE restaurant_id = @restaurant_id AND archived_at IS NULL;

-- name: ApprovedBranding :one
SELECT approved_branding_revision_id FROM restaurants WHERE id = @restaurant_id;

-- name: OpenItems :many
SELECT item_id, revision_id, photo_version_id, category_id, sort_order FROM publication_items
WHERE restaurant_id = @restaurant_id AND to_version IS NULL;

-- name: OpenCategories :many
SELECT category_id, name_en, sort_order FROM publication_categories
WHERE restaurant_id = @restaurant_id AND to_version IS NULL;

-- name: OpenTranslations :many
SELECT translation_id, locale, subject_type, subject_key FROM publication_translations
WHERE restaurant_id = @restaurant_id AND to_version IS NULL;

-- name: InsertPublication :exec
INSERT INTO publications (restaurant_id, version_no, kind, actor_user_id, change_request_id, restored_from,
  branding_revision_id, changes, created_at)
VALUES (@restaurant_id, @version_no, @kind, @actor_user_id, @change_request_id, @restored_from,
  @branding_revision_id, @changes, @created_at);

-- name: CloseItems :exec
UPDATE publication_items SET to_version = @version_no::int
WHERE restaurant_id = @restaurant_id AND to_version IS NULL AND item_id = ANY(@ids::uuid[]);

-- name: CloseCategories :exec
UPDATE publication_categories SET to_version = @version_no::int
WHERE restaurant_id = @restaurant_id AND to_version IS NULL AND category_id = ANY(@ids::uuid[]);

-- name: CloseTranslations :exec
UPDATE publication_translations SET to_version = @version_no::int
WHERE restaurant_id = @restaurant_id AND to_version IS NULL AND translation_id = ANY(@ids::uuid[]);

-- name: OpenItemRows :exec
INSERT INTO publication_items (restaurant_id, item_id, from_version, revision_id, photo_version_id, category_id, sort_order)
SELECT m.restaurant_id, m.id, @version_no::int, m.approved_revision_id, m.approved_photo_version_id, m.category_id, m.sort_order
FROM menu_items m
WHERE m.restaurant_id = @restaurant_id AND m.id = ANY(@ids::uuid[]);

-- name: OpenCategoryRows :exec
INSERT INTO publication_categories (restaurant_id, category_id, from_version, name_en, sort_order)
SELECT c.restaurant_id, c.id, @version_no::int, c.name_en, c.sort_order
FROM menu_categories c
WHERE c.restaurant_id = @restaurant_id AND c.id = ANY(@ids::uuid[]);

-- name: OpenTranslationRows :exec
INSERT INTO publication_translations (restaurant_id, translation_id, locale, subject_type, subject_key, from_version)
SELECT t.restaurant_id, t.id, t.locale, t.subject_type, t.subject_key, @version_no::int
FROM translations t
WHERE t.restaurant_id = @restaurant_id AND t.id = ANY(@ids::uuid[]);
