-- name: LockRestaurant :one
-- Serialises a restaurant's table and ordering setting changes, and keeps the
-- tax display still while ordering is switched on.
SELECT status FROM restaurants WHERE id = @id FOR UPDATE;

-- name: GetSettings :one
SELECT ordering_on, order_route, cancel_rule FROM ordering_settings WHERE restaurant_id = @restaurant_id;

-- name: SaveSettings :exec
INSERT INTO ordering_settings (restaurant_id, ordering_on, order_route, cancel_rule)
VALUES (@restaurant_id, @ordering_on, @order_route, @cancel_rule)
ON CONFLICT (restaurant_id) DO UPDATE
SET ordering_on = EXCLUDED.ordering_on, order_route = EXCLUDED.order_route, cancel_rule = EXCLUDED.cancel_rule;

-- name: EnsureFeed :exec
INSERT INTO order_feed (restaurant_id) VALUES (@restaurant_id) ON CONFLICT (restaurant_id) DO NOTHING;

-- name: ListTables :many
SELECT id, label, qr_code FROM dining_tables
WHERE restaurant_id = @restaurant_id AND removed_at IS NULL
ORDER BY lower(label), label, id;

-- name: CountTables :one
SELECT count(*) FROM dining_tables WHERE restaurant_id = @restaurant_id AND removed_at IS NULL;

-- name: InsertTable :exec
INSERT INTO dining_tables (id, restaurant_id, label, qr_code) VALUES (@id, @restaurant_id, @label, @qr_code);

-- name: TableForUpdate :one
SELECT id, label, qr_code FROM dining_tables
WHERE restaurant_id = @restaurant_id AND id = @id AND removed_at IS NULL FOR UPDATE;

-- name: GetTable :one
SELECT id, label, qr_code FROM dining_tables
WHERE restaurant_id = @restaurant_id AND id = @id AND removed_at IS NULL;

-- name: RenameTable :exec
UPDATE dining_tables SET label = @label WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: RemoveTable :exec
UPDATE dining_tables SET removed_at = @removed_at WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: SlugOfTableCode :one
-- The current address of the restaurant of a table code (app_public: only
-- these columns are granted).
SELECT r.slug FROM dining_tables t JOIN restaurants r ON r.id = t.restaurant_id
WHERE t.qr_code = @qr_code AND t.removed_at IS NULL;
