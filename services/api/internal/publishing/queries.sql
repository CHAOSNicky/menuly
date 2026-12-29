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

-- name: MenuStanding :one
-- Where the live menu of a restaurant stands: its status, the newest version
-- (0: none) and what the worker last wrote.
SELECT r.status, m.snapshot_id, m.version_no, m.first_published_at, m.failed_at,
       coalesce((SELECT max(p.version_no) FROM publications p WHERE p.restaurant_id = r.id), 0)::int AS newest
FROM restaurants r
LEFT JOIN public_menus m ON m.restaurant_id = r.id
WHERE r.id = @restaurant_id;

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

-- The reads of one version of the live menu. A row holds in version n when
-- from_version <= n and to_version is NULL or above n. Prices, marks, tax and
-- languages are today's.

-- name: VersionRestaurant :one
SELECT tax_display, unavailable_default, enabled_locales FROM restaurants WHERE id = @restaurant_id;

-- name: VersionBranding :one
SELECT branding_revision_id FROM publications WHERE restaurant_id = @restaurant_id AND version_no = @version_no;

-- name: VersionCategories :many
SELECT p.category_id, p.name_en, c.visibility
FROM publication_categories p
JOIN menu_categories c ON c.restaurant_id = p.restaurant_id AND c.id = p.category_id
WHERE p.restaurant_id = @restaurant_id AND p.from_version <= @version_no::int
  AND (p.to_version IS NULL OR p.to_version > @version_no::int)
ORDER BY p.sort_order, p.category_id;

-- name: VersionDishes :many
SELECT p.item_id, p.category_id, p.revision_id, p.photo_version_id, i.price_mode, i.availability, i.unavailable_display,
       i.visibility
FROM publication_items p
JOIN menu_items i ON i.restaurant_id = p.restaurant_id AND i.id = p.item_id
WHERE p.restaurant_id = @restaurant_id AND p.from_version <= @version_no::int
  AND (p.to_version IS NULL OR p.to_version > @version_no::int)
ORDER BY p.sort_order, p.item_id;

-- name: VersionPrices :many
SELECT id, item_id, label_code, label_custom, amount_paise
FROM menu_item_price_entries
WHERE restaurant_id = @restaurant_id AND item_id = ANY(@item_ids::uuid[])
ORDER BY item_id, sort_order, id;

-- name: VersionTranslations :many
SELECT translation_id FROM publication_translations
WHERE restaurant_id = @restaurant_id AND from_version <= @version_no::int
  AND (to_version IS NULL OR to_version > @version_no::int);

-- name: VersionPhotos :many
-- The file each photo of the version is made of.
SELECT v.id AS photo_version_id, coalesce(v.edited_asset_id, v.source_asset_id)::uuid AS asset_id
FROM publication_items p
JOIN photo_versions v ON v.restaurant_id = p.restaurant_id AND v.id = p.photo_version_id
WHERE p.restaurant_id = @restaurant_id AND p.from_version <= @version_no::int
  AND (p.to_version IS NULL OR p.to_version > @version_no::int);

-- name: Renditions :many
SELECT id, asset_id, format, width, height, byte_size, storage_key, published_name
FROM media_renditions
WHERE restaurant_id = @restaurant_id AND asset_id = ANY(@asset_ids::uuid[])
ORDER BY asset_id, width, format;

-- The writes of the renderer. It alone writes the public documents, the pointer
-- and the public copies of pictures.

-- name: RenderLock :exec
-- One render of a restaurant at a time. It is not the publish lock: no Save
-- waits for a render.
SELECT pg_advisory_xact_lock(hashtextextended('render:' || (@restaurant_id::uuid)::text, 0));

-- name: PictureCopyLock :exec
-- The copy and the removal of the public files of one asset never run at once.
-- Copies share the lock: they write the same files.
SELECT pg_advisory_xact_lock_shared(hashtextextended('picture:' || (@asset_id::uuid)::text, 0));

-- name: PictureRemovalLock :exec
-- A removal holds the lock alone. A transaction that takes several takes them
-- in the order of the asset IDs.
SELECT pg_advisory_xact_lock(hashtextextended('picture:' || (@asset_id::uuid)::text, 0));

-- name: MarkPublished :exec
UPDATE media_renditions SET published_name = @published_name::text, published_at = @now::timestamptz, unused_since = NULL
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: MarkUsed :exec
UPDATE media_renditions SET unused_since = NULL
WHERE restaurant_id = @restaurant_id AND asset_id = ANY(@asset_ids::uuid[]) AND unused_since IS NOT NULL;

-- name: LiveSnapshot :one
SELECT s.sha256 FROM public_menus m
JOIN public_snapshots s ON s.restaurant_id = m.restaurant_id AND s.id = m.snapshot_id
WHERE m.restaurant_id = @restaurant_id;

-- name: InsertSnapshot :exec
INSERT INTO public_snapshots (id, restaurant_id, version_no, trigger, source_event_id, schema_version, document, sha256, created_at)
VALUES (@id, @restaurant_id, @version_no, @trigger, @source_event_id, @schema_version, @document, @sha256, @created_at);

-- name: PointPublicMenu :exec
INSERT INTO public_menus (restaurant_id, snapshot_id, version_no, checked_at)
VALUES (@restaurant_id, @snapshot_id, @version_no::int, @checked_at::timestamptz)
ON CONFLICT (restaurant_id) DO UPDATE SET snapshot_id = EXCLUDED.snapshot_id, version_no = EXCLUDED.version_no,
  checked_at = EXCLUDED.checked_at, failed_at = NULL, failed_code = NULL;

-- name: MarkChecked :exec
-- The live answer is also that of version_no, though its snapshot was made from
-- an earlier one.
UPDATE public_menus SET version_no = @version_no::int, checked_at = @checked_at::timestamptz,
  failed_at = NULL, failed_code = NULL
WHERE restaurant_id = @restaurant_id;

-- name: MarkFailed :exec
-- Not over a render that succeeded after the failed attempt began.
INSERT INTO public_menus (restaurant_id, failed_at, failed_code)
VALUES (@restaurant_id, @failed_at::timestamptz, @failed_code::text)
ON CONFLICT (restaurant_id) DO UPDATE SET failed_at = EXCLUDED.failed_at, failed_code = EXCLUDED.failed_code
WHERE public_menus.checked_at IS NULL OR public_menus.checked_at <= @began::timestamptz;

-- name: SetFirstPublished :execrows
UPDATE public_menus SET first_published_at = @now::timestamptz
WHERE restaurant_id = @restaurant_id AND first_published_at IS NULL;

-- name: ActivateRestaurant :exec
-- Only out of onboarding: a render never switches a paused or closed restaurant
-- back on.
UPDATE restaurants SET status = 'active', updated_at = @now::timestamptz
WHERE id = @restaurant_id AND status = 'onboarding';

-- name: ChangeTime :one
-- When the change that asked for a render was recorded.
SELECT occurred_at FROM audit_logs WHERE restaurant_id = @restaurant_id::uuid AND event_id = @event_id;

-- name: ItemInNewestVersion :one
-- Whether the newest version holds the dish.
SELECT EXISTS (SELECT 1 FROM publication_items
  WHERE restaurant_id = @restaurant_id AND item_id = @item_id AND to_version IS NULL);

-- What publishing.due does on the worker's role: scans over all live menus that
-- return IDs only, then work on one restaurant at a time.

-- name: MenusWithSomethingNew :many
-- The live menus with an offer that started or ended since they were checked,
-- or a word of Menuly's lists approved since. The time of an approval is taken
-- before it commits, so a check just after that time may not have seen the word:
-- a minute is allowed for it. A failed menu waits for the retry.
SELECT m.restaurant_id FROM public_menus m
WHERE m.snapshot_id IS NOT NULL AND m.failed_at IS NULL
  AND (EXISTS (SELECT 1 FROM vocab_labels l WHERE l.locale <> 'en' AND l.reviewed_at > m.checked_at - interval '1 minute')
    OR EXISTS (SELECT 1 FROM publication_items p
         JOIN menu_item_revisions r ON r.restaurant_id = p.restaurant_id AND r.id = p.revision_id
         WHERE p.restaurant_id = m.restaurant_id AND p.to_version IS NULL
           AND (r.offer_valid_from > m.checked_at AND r.offer_valid_from <= @now::timestamptz
             OR r.offer_valid_to > m.checked_at AND r.offer_valid_to <= @now::timestamptz)
           AND EXISTS (SELECT 1 FROM menu_item_revision_offers o
                 WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id)))
ORDER BY m.restaurant_id;

-- name: MenusToTryAgain :many
-- The restaurants whose last render failed, or whose newest version was written
-- before @written_before and is not the live one.
SELECT p.restaurant_id FROM publications p
LEFT JOIN public_menus m ON m.restaurant_id = p.restaurant_id
WHERE p.version_no = (SELECT max(n.version_no) FROM publications n WHERE n.restaurant_id = p.restaurant_id)
  AND (m.failed_at IS NOT NULL
    OR p.created_at <= @written_before::timestamptz AND m.version_no IS DISTINCT FROM p.version_no)
ORDER BY p.restaurant_id;

-- name: CheckedAt :one
SELECT checked_at FROM public_menus WHERE restaurant_id = @restaurant_id;

-- name: OfferWindows :many
-- The offer windows of the dishes of a version that opened or closed after
-- @since and not after @now.
SELECT p.item_id, r.offer_valid_from, r.offer_valid_to FROM publication_items p
JOIN menu_item_revisions r ON r.restaurant_id = p.restaurant_id AND r.id = p.revision_id
WHERE p.restaurant_id = @restaurant_id AND p.from_version <= @version_no::int
  AND (p.to_version IS NULL OR p.to_version > @version_no::int)
  AND (r.offer_valid_from > @since::timestamptz AND r.offer_valid_from <= @now::timestamptz
    OR r.offer_valid_to > @since::timestamptz AND r.offer_valid_to <= @now::timestamptz)
  AND EXISTS (SELECT 1 FROM menu_item_revision_offers o WHERE o.restaurant_id = r.restaurant_id AND o.revision_id = r.id)
ORDER BY p.item_id;

-- name: RestaurantsWithPublicPictures :many
SELECT DISTINCT restaurant_id FROM media_renditions WHERE published_name IS NOT NULL ORDER BY restaurant_id;

-- name: LiveVersions :one
-- The version of the live menu and that of the document it shows; 0: none.
SELECT coalesce(m.version_no, 0)::int AS checked, coalesce(s.version_no, 0)::int AS shown
FROM public_menus m
LEFT JOIN public_snapshots s ON s.restaurant_id = m.restaurant_id AND s.id = m.snapshot_id
WHERE m.restaurant_id = @restaurant_id;

-- name: MarkUnused :exec
-- The day of a picture starts when no live menu uses it any more.
UPDATE media_renditions SET unused_since = @now::timestamptz
WHERE restaurant_id = @restaurant_id AND published_name IS NOT NULL AND unused_since IS NULL
  AND NOT asset_id = ANY(@used_asset_ids::uuid[]);

-- name: ExpiredPictures :many
SELECT id, asset_id, published_name FROM media_renditions
WHERE restaurant_id = @restaurant_id AND published_name IS NOT NULL AND unused_since <= @unused_before::timestamptz
ORDER BY asset_id, id;

-- name: ClearPublished :exec
UPDATE media_renditions SET published_name = NULL, published_at = NULL, unused_since = NULL
WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]);

-- name: RestaurantsWithOldSnapshots :many
SELECT DISTINCT restaurant_id FROM public_snapshots WHERE created_at < @before::timestamptz ORDER BY restaurant_id;

-- name: DeleteOldSnapshots :execrows
-- The snapshots made before @before that are neither live nor the last of their
-- version.
DELETE FROM public_snapshots s
WHERE s.restaurant_id = @restaurant_id AND s.created_at < @before::timestamptz
  AND NOT EXISTS (SELECT 1 FROM public_menus m WHERE m.restaurant_id = s.restaurant_id AND m.snapshot_id = s.id)
  AND EXISTS (SELECT 1 FROM public_snapshots n
        WHERE n.restaurant_id = s.restaurant_id AND n.version_no = s.version_no AND (n.created_at, n.id) > (s.created_at, s.id));

-- Going back to an earlier version (D-197). The restaurant row is held, so no
-- version is written meanwhile.

-- name: VersionDishPlaces :many
SELECT item_id, category_id, sort_order, revision_id, photo_version_id FROM publication_items
WHERE restaurant_id = @restaurant_id AND from_version <= @version_no::int
  AND (to_version IS NULL OR to_version > @version_no::int)
ORDER BY item_id;

-- name: VersionCategoryPlaces :many
SELECT category_id, name_en, sort_order FROM publication_categories
WHERE restaurant_id = @restaurant_id AND from_version <= @version_no::int
  AND (to_version IS NULL OR to_version > @version_no::int)
ORDER BY category_id;

-- name: DefaultMenu :one
SELECT id FROM menus WHERE restaurant_id = @restaurant_id AND is_default;

-- name: Versions :many
-- The versions before @before, newest first.
SELECT p.version_no, p.kind, p.created_at, p.restored_from, p.changes,
       (p.change_request_id IS NOT NULL)::bool AS on_request, u.full_name AS actor_name,
       (u.kind = 'internal')::bool AS by_team
FROM publications p
JOIN users u ON u.id = p.actor_user_id
WHERE p.restaurant_id = @restaurant_id AND p.version_no < @before::int
ORDER BY p.version_no DESC
LIMIT @page::int;
