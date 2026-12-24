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

-- name: TableHasVisit :one
SELECT EXISTS (SELECT 1 FROM table_visits
  WHERE restaurant_id = @restaurant_id AND table_id = @table_id AND state <> 'closed');

-- name: LockTable :one
-- Every change at a table starts here, so two of them never run at once. The
-- order of locks: the table, its visit, its phones, orders, lines, the feed.
SELECT id, label, removed_at FROM dining_tables
WHERE restaurant_id = @restaurant_id AND id = @id FOR NO KEY UPDATE;

-- name: TableByCode :one
SELECT t.id, t.label, r.display_name FROM dining_tables t JOIN restaurants r ON r.id = t.restaurant_id
WHERE t.restaurant_id = @restaurant_id AND t.qr_code = @qr_code AND t.removed_at IS NULL;

-- name: CurrentVisit :one
SELECT id, main_phone_id FROM table_visits
WHERE restaurant_id = @restaurant_id AND table_id = @table_id AND state <> 'closed' FOR NO KEY UPDATE;

-- name: TablePhones :many
SELECT id, state, pin_round, waiting_since, asked_at, connected_at FROM visit_devices
WHERE restaurant_id = @restaurant_id AND table_id = @table_id
  AND state IN ('waiting_for_pin', 'asking_main_phone', 'connected')
ORDER BY id FOR NO KEY UPDATE;

-- name: SetPhone :exec
UPDATE visit_devices SET state = @state, pin_round = @pin_round, waiting_since = @waiting_since, asked_at = @asked_at
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: SetMainPhone :exec
UPDATE table_visits SET main_phone_id = @main_phone_id WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: CancelWaitingLines :many
-- The lines a phone sent that nobody has let through yet.
UPDATE order_lines l SET state = 'cancelled', cancelled_by_kind = 'system', cancel_reason = @reason
FROM orders o
WHERE l.restaurant_id = @restaurant_id AND l.state = 'waiting_for_table'
  AND o.restaurant_id = l.restaurant_id AND o.id = l.order_id AND o.device_id = @device_id
RETURNING l.id, l.order_id;

-- name: BumpFeed :one
UPDATE order_feed SET change_no = change_no + 1 WHERE restaurant_id = @restaurant_id RETURNING change_no;

-- name: StampVisits :exec
UPDATE table_visits SET change_no = @change_no WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]);

-- name: StampPhones :exec
UPDATE visit_devices SET change_no = @change_no WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]);

-- name: StampOrders :exec
UPDATE orders SET change_no = @change_no WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]);

-- name: StampCalls :exec
UPDATE waiter_calls SET change_no = @change_no WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]);
