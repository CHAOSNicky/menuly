-- name: LockRestaurant :one
-- Serialises a restaurant's table and ordering setting changes, and keeps the
-- tax display still while ordering is switched on.
-- NO KEY UPDATE: an order's foreign key must still be able to read the row.
SELECT status FROM restaurants WHERE id = @id FOR NO KEY UPDATE;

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

-- name: MenuRestaurant :one
SELECT tax_display, unavailable_default, enabled_locales FROM restaurants WHERE id = @id;

-- name: MenuDishes :many
-- The dishes a guest or a waiter may see: approved content only, in a visible
-- category. Names and descriptions come from the approved revision.
SELECT c.id AS category_id, c.name_en AS category_name, i.id AS item_id, i.price_mode, i.availability,
       i.unavailable_display, r.name_en, r.dietary_class, r.offer_valid_from, r.offer_valid_to
FROM menu_items i
JOIN menu_categories c ON c.restaurant_id = i.restaurant_id AND c.id = i.category_id
JOIN menu_item_revisions r ON r.restaurant_id = i.restaurant_id AND r.id = i.approved_revision_id
WHERE i.restaurant_id = @restaurant_id AND i.archived_at IS NULL AND i.visibility = 'visible'
  AND c.archived_at IS NULL AND c.visibility = 'visible'
ORDER BY c.sort_order, c.id, i.sort_order, i.id;

-- name: MenuPrices :many
-- Every dish's prices as they are now, each with its approved offer, if any.
SELECT e.id, e.item_id, e.label_code, e.label_custom, e.amount_paise, o.offer_amount_paise
FROM menu_item_price_entries e
JOIN menu_items i ON i.restaurant_id = e.restaurant_id AND i.id = e.item_id
LEFT JOIN menu_item_revision_offers o ON o.restaurant_id = e.restaurant_id
  AND o.revision_id = i.approved_revision_id AND o.price_entry_id = e.id
WHERE e.restaurant_id = @restaurant_id AND i.archived_at IS NULL
ORDER BY e.item_id, e.sort_order;

-- name: MenuTranslations :many
SELECT locale, subject_type, item_id, category_id, label_text, name FROM translations
WHERE restaurant_id = @restaurant_id AND state = 'approved';

-- name: MenuWords :many
-- The platform's words for price labels and cooking requests. A word of
-- another language than English counts only once a Platform Owner approved it.
SELECT t.kind, t.code, l.locale, l.label
FROM vocab_terms t JOIN vocab_labels l ON l.kind = t.kind AND l.code = t.code
WHERE t.kind IN ('price_label', 'cooking_request') AND t.active AND (l.locale = 'en' OR l.reviewed_at IS NOT NULL)
ORDER BY t.kind, t.sort_order, t.code;

-- name: LockAllTables :many
SELECT id, label, removed_at FROM dining_tables
WHERE restaurant_id = @restaurant_id AND removed_at IS NULL ORDER BY id FOR NO KEY UPDATE;

-- name: RestaurantKind :one
SELECT kind FROM restaurants WHERE id = @id;

-- name: PhoneByKey :one
-- The phone's latest record.
SELECT id, table_id, state, pin_round, waiting_since, staff_called_at, staff_answered_at, asked_at, refused_at, connected_at
FROM visit_devices WHERE restaurant_id = @restaurant_id AND key_hash = @key_hash
ORDER BY created_at DESC, id DESC LIMIT 1;

-- name: PhoneTable :one
SELECT table_id FROM visit_devices WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: InsertPhone :exec
INSERT INTO visit_devices (id, restaurant_id, table_id, key_hash, state, pin_round, waiting_since, created_at)
VALUES (@id, @restaurant_id, @table_id, @key_hash, @state, @pin_round, @waiting_since, @created_at);

-- name: ConnectPhoneByPIN :exec
UPDATE visit_devices SET state = 'connected', visit_id = @visit_id, connected_at = @connected_at,
  connected_by = @connected_by, asked_at = NULL
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: ConnectPhoneByYes :exec
UPDATE visit_devices SET state = 'connected', visit_id = @visit_id, connected_at = @connected_at, asked_at = NULL
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: SetRefusedAt :exec
UPDATE visit_devices SET refused_at = @refused_at WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: SetStaffCalled :exec
UPDATE visit_devices SET staff_called_at = @staff_called_at WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: AnswerStaffCalls :many
UPDATE visit_devices SET staff_answered_at = @staff_answered_at
WHERE restaurant_id = @restaurant_id AND table_id = @table_id AND state IN ('waiting_for_pin', 'asking_main_phone')
  AND staff_called_at IS NOT NULL AND staff_answered_at IS NULL
RETURNING id;

-- name: InsertVisit :exec
INSERT INTO table_visits (id, restaurant_id, table_id, opened_by, opened_at)
VALUES (@id, @restaurant_id, @table_id, @opened_by, @opened_at);

-- name: CloseVisit :exec
UPDATE table_visits SET state = 'closed', closed_at = @closed_at, main_phone_id = NULL
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: AnswerVisitCalls :many
UPDATE waiter_calls SET answered_at = @answered_at, answered_by = @answered_by
WHERE restaurant_id = @restaurant_id AND visit_id = @visit_id AND answered_at IS NULL
RETURNING id;

-- name: VisitHasDishes :one
SELECT EXISTS (SELECT 1 FROM order_lines l JOIN orders o ON o.restaurant_id = l.restaurant_id AND o.id = l.order_id
  WHERE o.restaurant_id = @restaurant_id AND o.visit_id = @visit_id AND l.state <> 'cancelled');

-- name: MoveWaitingLines :many
-- A phone was let in: what it sent goes on.
UPDATE order_lines l SET state = @state
FROM orders o
WHERE l.restaurant_id = @restaurant_id AND l.state = 'waiting_for_table'
  AND o.restaurant_id = l.restaurant_id AND o.id = l.order_id AND o.device_id = @device_id
RETURNING l.id, l.order_id;

-- name: SetOrdersVisit :many
UPDATE orders SET visit_id = @visit_id
WHERE restaurant_id = @restaurant_id AND device_id = @device_id AND visit_id IS NULL
RETURNING id;

-- name: PinTries :one
SELECT wrong_count, locked_until FROM table_pin_tries
WHERE restaurant_id = @restaurant_id AND table_id = @table_id AND user_id = @user_id;

-- name: SaveTries :exec
INSERT INTO table_pin_tries (restaurant_id, table_id, user_id, wrong_count, locked_until)
VALUES (@restaurant_id, @table_id, @user_id, @wrong_count, @locked_until)
ON CONFLICT (restaurant_id, table_id, user_id) DO UPDATE
SET wrong_count = EXCLUDED.wrong_count, locked_until = EXCLUDED.locked_until;

-- name: ClearTries :exec
DELETE FROM table_pin_tries WHERE restaurant_id = @restaurant_id AND table_id = @table_id AND user_id = @user_id;

-- name: OrderByClientID :one
SELECT o.id, o.taken_by, d.key_hash FROM orders o
LEFT JOIN visit_devices d ON d.restaurant_id = o.restaurant_id AND d.id = o.device_id
WHERE o.restaurant_id = @restaurant_id AND o.client_order_id = @client_order_id;

-- name: InsertOrder :one
-- No row: the device sent this order before.
INSERT INTO orders (id, restaurant_id, source, placed_at, client_order_id, table_id, visit_id, device_id,
  taken_by, confirmed_at, confirmed_by)
VALUES (@id, @restaurant_id, @source, @placed_at, @client_order_id, @table_id, @visit_id, @device_id,
  @taken_by, @confirmed_at, @confirmed_by)
ON CONFLICT (restaurant_id, client_order_id) DO NOTHING
RETURNING id;

-- name: InsertLine :exec
INSERT INTO order_lines (id, restaurant_id, order_id, position, item_id, price_entry_id, item_name_en, price_label, names,
  unit_paise, quantity, takeaway, request_note, state, cancelled_by_kind, cancel_reason)
VALUES (@id, @restaurant_id, @order_id, @position, @item_id, @price_entry_id, @item_name_en, @price_label, @names,
  @unit_paise, @quantity, @takeaway, @request_note, @state, @cancelled_by_kind, @cancel_reason);

-- name: InsertLineRequest :exec
INSERT INTO order_line_requests (restaurant_id, line_id, code) VALUES (@restaurant_id, @line_id, @code);

-- name: InsertContact :exec
INSERT INTO order_contacts (order_id, restaurant_id, customer_name, delete_after)
VALUES (@order_id, @restaurant_id, @customer_name, @delete_after);

-- name: CountPhoneOrdersSince :one
SELECT count(*) FROM orders WHERE restaurant_id = @restaurant_id AND device_id = @device_id AND placed_at > @since;

-- name: PhoneOrderLines :many
SELECT o.id AS order_id, o.placed_at, l.names, l.quantity, l.unit_paise, l.state, l.takeaway
FROM orders o JOIN order_lines l ON l.restaurant_id = o.restaurant_id AND l.order_id = o.id
WHERE o.restaurant_id = @restaurant_id AND o.device_id = @device_id
ORDER BY o.placed_at, o.id, l.position;
