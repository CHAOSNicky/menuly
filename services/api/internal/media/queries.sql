-- Queries of the media package (doc 05 §3.6).

-- name: InsertAsset :exec
INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, original_filename, byte_size, uploaded_by, created_at)
VALUES (@id, @restaurant_id, @purpose, @bucket, @storage_key, @original_filename, @byte_size, @uploaded_by, @created_at);

-- name: Asset :one
SELECT id, validation_state, rejection_reason, page_count
FROM media_assets
WHERE restaurant_id = @restaurant_id AND id = @id AND deleted_at IS NULL;

-- name: CompleteAsset :execrows
-- One row only the first time, and only before the check has decided.
UPDATE media_assets SET completed_at = @completed_at::timestamptz
WHERE restaurant_id = @restaurant_id AND id = @id AND deleted_at IS NULL
  AND completed_at IS NULL AND validation_state = 'pending';
