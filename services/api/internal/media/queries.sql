-- Queries of the media package (doc 05 §3.6).

-- name: InsertAsset :exec
INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, original_filename, byte_size, uploaded_by, created_at)
VALUES (@id, @restaurant_id, @purpose, @bucket, @storage_key, @original_filename, @byte_size, @uploaded_by, @created_at);

-- name: LockUploadCount :exec
-- One request of a restaurant at a time counts its uploads and adds to them.
SELECT pg_advisory_xact_lock(hashtextextended('media.uploads:' || (@restaurant_id::uuid)::text, 0));

-- name: UploadsSince :one
-- Every upload asked for, whatever became of it.
SELECT count(*) FROM media_assets
WHERE restaurant_id = @restaurant_id AND purpose = ANY(@purposes::text[]) AND created_at > @since;

-- name: Asset :one
SELECT id, validation_state, rejection_reason, page_count
FROM media_assets
WHERE restaurant_id = @restaurant_id AND id = @id AND purpose = ANY(@purposes::text[]) AND deleted_at IS NULL;

-- name: CompleteAsset :execrows
-- One row only the first time, and only before the check has decided.
UPDATE media_assets SET completed_at = @completed_at::timestamptz
WHERE restaurant_id = @restaurant_id AND id = @id AND purpose = ANY(@purposes::text[]) AND deleted_at IS NULL
  AND completed_at IS NULL AND validation_state = 'pending';

-- name: AssetToCheck :one
-- The worker (app_platform) bypasses row security, so every statement below
-- names the restaurant.
SELECT storage_key, validation_state, purpose
FROM media_assets
WHERE restaurant_id = @restaurant_id AND id = @id AND deleted_at IS NULL;

-- name: SetAssetValid :execrows
UPDATE media_assets
SET validation_state = 'valid', storage_key = @storage_key, detected_type = @detected_type,
    byte_size = @byte_size, sha256 = @sha256, width = @width, height = @height, page_count = @page_count
WHERE restaurant_id = @restaurant_id AND id = @id AND validation_state = 'pending';

-- name: SetAssetRejected :execrows
UPDATE media_assets
SET validation_state = 'rejected', rejection_reason = @rejection_reason,
    detected_type = @detected_type, byte_size = @byte_size
WHERE restaurant_id = @restaurant_id AND id = @id AND validation_state = 'pending';

-- name: InsertPage :exec
INSERT INTO media_pages (restaurant_id, asset_id, page_no, storage_key, width, height)
VALUES (@restaurant_id, @asset_id, @page_no, @storage_key, @width, @height);

-- name: AssetStates :many
SELECT id, validation_state FROM media_assets
WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]) AND purpose = @purpose AND deleted_at IS NULL;

-- name: PagesOfAssets :many
SELECT asset_id, page_no, storage_key, width, height FROM media_pages
WHERE restaurant_id = @restaurant_id AND asset_id = ANY(@ids::uuid[])
ORDER BY asset_id, page_no;

-- name: InsertRendition :exec
INSERT INTO media_renditions (id, restaurant_id, asset_id, format, width, height, byte_size, storage_key)
VALUES (@id, @restaurant_id, @asset_id, @format, @width, @height, @byte_size, @storage_key);

-- name: ValidAssets :many
SELECT id, sha256 FROM media_assets
WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]) AND purpose = @purpose
  AND validation_state = 'valid' AND sha256 IS NOT NULL AND deleted_at IS NULL;

-- name: WebPRendition :one
-- The narrowest of at least the width, else the widest there is.
SELECT storage_key FROM media_renditions
WHERE restaurant_id = @restaurant_id AND asset_id = @asset_id AND format = 'webp'
ORDER BY width < @width::int, CASE WHEN width < @width::int THEN -width ELSE width END
LIMIT 1;
