-- name: PhotoAsset :one
-- The file a photo version shows: the edited one, else the received one.
SELECT coalesce(edited_asset_id, source_asset_id)::uuid AS asset_id FROM photo_versions
WHERE restaurant_id = @restaurant_id AND id = @id;
