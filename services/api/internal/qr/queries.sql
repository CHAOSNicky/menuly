-- name: TargetOfCode :one
-- Where a printed code goes: a restaurant's own code, or the code of a table
-- that is not removed (app_public: only these columns are granted).
SELECT r.id, r.slug, r.status, false AS is_table FROM restaurants r WHERE r.qr_code = @code
UNION ALL
SELECT r.id, r.slug, r.status, true FROM dining_tables t JOIN restaurants r ON r.id = t.restaurant_id
WHERE t.qr_code = @code AND t.removed_at IS NULL
LIMIT 1;

-- name: RestaurantCode :one
-- The restaurant's own code and address (app_tenant, inside its scope).
SELECT qr_code, slug FROM restaurants WHERE id = @id;
