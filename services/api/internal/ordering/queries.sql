-- name: LockRestaurant :one
-- Serialises a restaurant's table and ordering setting changes, and keeps the
-- tax display still while ordering is switched on.
-- NO KEY UPDATE: an order's foreign key must still be able to read the row.
SELECT status FROM restaurants WHERE id = @id FOR NO KEY UPDATE;

-- name: GetSettings :one
SELECT ordering_on, order_route, cancel_rule, kitchen_locale FROM ordering_settings WHERE restaurant_id = @restaurant_id;

-- name: SaveSettings :exec
INSERT INTO ordering_settings (restaurant_id, ordering_on, order_route, cancel_rule, kitchen_locale)
VALUES (@restaurant_id, @ordering_on, @order_route, @cancel_rule, @kitchen_locale)
ON CONFLICT (restaurant_id) DO UPDATE
SET ordering_on = EXCLUDED.ordering_on, order_route = EXCLUDED.order_route, cancel_rule = EXCLUDED.cancel_rule,
  kitchen_locale = EXCLUDED.kitchen_locale;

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
       i.unavailable_display, r.name_en,
       -- nothing about diet that nobody confirmed (D-117)
       coalesce(CASE WHEN r.dietary_confirmed_by IS NOT NULL THEN r.dietary_class END, '')::text AS dietary_class,
       r.offer_valid_from, r.offer_valid_to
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
SELECT o.id, o.table_id, o.taken_by, d.key_hash FROM orders o
LEFT JOIN visit_devices d ON d.restaurant_id = o.restaurant_id AND d.id = o.device_id
WHERE o.restaurant_id = @restaurant_id AND o.client_order_id = @client_order_id;

-- name: OrderTotal :one
-- What the server priced an order at, as it was sent.
SELECT coalesce(sum(unit_paise * quantity), 0)::bigint AS total_paise FROM order_lines
WHERE restaurant_id = @restaurant_id AND order_id = @order_id;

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

-- name: OrderTable :one
-- The table of an order, without a lock: NULL for an order without one.
SELECT table_id FROM orders WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: LockOrder :one
SELECT o.id, o.source, o.confirmed_at, o.served_at, v.state AS visit_state
FROM orders o LEFT JOIN table_visits v ON v.restaurant_id = o.restaurant_id AND v.id = o.visit_id
WHERE o.restaurant_id = @restaurant_id AND o.id = @id FOR NO KEY UPDATE OF o;

-- name: LockLines :many
SELECT id, position, state, quantity, takeaway, cancel_unseen FROM order_lines
WHERE restaurant_id = @restaurant_id AND order_id = @order_id ORDER BY id FOR NO KEY UPDATE;

-- name: SendLinesToKitchen :exec
UPDATE order_lines SET state = 'in_kitchen'
WHERE restaurant_id = @restaurant_id AND order_id = @order_id AND state IN ('waiting_for_staff', 'confirmed');

-- name: SetConfirmed :exec
UPDATE orders SET confirmed_at = @confirmed_at, confirmed_by = @confirmed_by
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: SetKitchenAt :exec
-- Keeps the moment an order first reached the kitchen.
UPDATE orders SET kitchen_at = @kitchen_at
WHERE restaurant_id = @restaurant_id AND id = ANY(@order_ids::uuid[]) AND kitchen_at IS NULL;

-- name: SetServedAt :exec
UPDATE orders SET served_at = @served_at, served_by = @served_by
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: KeepContactUntil :exec
-- A takeaway customer's name is kept 30 days past the latest of the order,
-- its serving and its cancellation (D-132).
UPDATE order_contacts SET delete_after = greatest(delete_after, @delete_after::timestamptz)
WHERE restaurant_id = @restaurant_id AND order_id = @order_id;

-- name: SetLine :exec
UPDATE order_lines SET quantity = @quantity, takeaway = @takeaway, pack_changed = pack_changed OR @pack_changed::boolean
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: CopyLine :exec
-- The portions of a line that are to pack, as a line of their own.
INSERT INTO order_lines (id, restaurant_id, order_id, position, item_id, price_entry_id, item_name_en, price_label, names,
  unit_paise, quantity, takeaway, request_note, state, pack_changed)
SELECT @new_id::uuid, l.restaurant_id, l.order_id, @position::int, l.item_id, l.price_entry_id, l.item_name_en, l.price_label, l.names,
  l.unit_paise, @quantity::int, @takeaway::boolean, l.request_note, l.state, l.pack_changed OR @pack_changed::boolean
FROM order_lines l WHERE l.restaurant_id = @restaurant_id AND l.id = @id;

-- name: CopyLineRequests :exec
INSERT INTO order_line_requests (restaurant_id, line_id, code)
SELECT r.restaurant_id, @new_id::uuid, r.code FROM order_line_requests r
WHERE r.restaurant_id = @restaurant_id AND r.line_id = @line_id;

-- name: CancelLine :exec
UPDATE order_lines SET state = 'cancelled', cancelled_by_kind = 'staff', cancelled_by = @cancelled_by,
  cancel_reason = @cancel_reason, cancel_note = @cancel_note, cancel_unseen = @cancel_unseen
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: VisitOrders :many
SELECT id FROM orders WHERE restaurant_id = @restaurant_id AND visit_id = @visit_id;

-- name: LatestCall :one
SELECT id, called_at, answered_at FROM waiter_calls
WHERE restaurant_id = @restaurant_id AND visit_id = @visit_id
ORDER BY called_at DESC, id DESC LIMIT 1;

-- name: InsertCall :exec
INSERT INTO waiter_calls (id, restaurant_id, visit_id, called_at) VALUES (@id, @restaurant_id, @visit_id, @called_at);

-- name: CallTable :one
SELECT v.table_id FROM waiter_calls c JOIN table_visits v ON v.restaurant_id = c.restaurant_id AND v.id = c.visit_id
WHERE c.restaurant_id = @restaurant_id AND c.id = @id;

-- name: AnswerCall :execrows
UPDATE waiter_calls SET answered_at = @answered_at, answered_by = @answered_by
WHERE restaurant_id = @restaurant_id AND id = @id AND answered_at IS NULL;

-- name: OverdueTables :many
-- The tables where time has something to do: a phone waited past @expired, or
-- the main phone's question is older than @asked. Ascending, the lock order.
SELECT DISTINCT d.table_id FROM visit_devices d
JOIN dining_tables t ON t.restaurant_id = d.restaurant_id AND t.id = d.table_id
WHERE d.restaurant_id = @restaurant_id AND t.removed_at IS NULL
  AND ((d.state IN ('waiting_for_pin', 'asking_main_phone') AND d.waiting_since <= @expired::timestamptz)
    OR (d.state = 'asking_main_phone' AND d.asked_at <= @asked::timestamptz))
ORDER BY d.table_id;

-- name: OverdueRestaurants :many
SELECT DISTINCT restaurant_id FROM visit_devices
WHERE state IN ('waiting_for_pin', 'asking_main_phone') AND waiting_since <= @expired::timestamptz
ORDER BY restaurant_id;

-- name: FeedNumber :one
SELECT change_no FROM order_feed WHERE restaurant_id = @restaurant_id;

-- name: LiveTableIDs :many
-- since = 0: the tables with an open visit or a phone; else those where either changed.
SELECT v.table_id FROM table_visits v
WHERE v.restaurant_id = @restaurant_id
  AND CASE WHEN @since::bigint = 0 THEN v.state <> 'closed' ELSE v.change_no > @since::bigint END
UNION
SELECT d.table_id FROM visit_devices d
WHERE d.restaurant_id = @restaurant_id
  AND CASE WHEN @since::bigint = 0 THEN d.state IN ('waiting_for_pin', 'asking_main_phone', 'connected')
      ELSE d.change_no > @since::bigint END;

-- name: LiveTables :many
SELECT id, label FROM dining_tables WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[])
ORDER BY lower(label), label, id;

-- name: LiveVisits :many
SELECT id, table_id, opened_at, main_phone_id FROM table_visits
WHERE restaurant_id = @restaurant_id AND state <> 'closed' AND table_id = ANY(@table_ids::uuid[]);

-- name: LivePhones :many
SELECT id, table_id, state, waiting_since, connected_at, staff_called_at, staff_answered_at FROM visit_devices
WHERE restaurant_id = @restaurant_id AND table_id = ANY(@table_ids::uuid[])
  AND state IN ('waiting_for_pin', 'asking_main_phone', 'connected')
ORDER BY table_id, coalesce(connected_at, waiting_since), id;

-- name: LiveOrders :many
-- since = 0: the open orders. A table's orders are open while its visit is, or
-- while they wait for a phone to be let in; an order without a table for a day.
-- Else: the orders that changed, open or closed within the last day.
SELECT o.id, o.source, o.table_id, t.label AS table_label, c.customer_name, o.device_id, o.placed_at,
  o.confirmed_at, o.served_at, v.state AS visit_state
FROM orders o
LEFT JOIN dining_tables t ON t.restaurant_id = o.restaurant_id AND t.id = o.table_id
LEFT JOIN table_visits v ON v.restaurant_id = o.restaurant_id AND v.id = o.visit_id
LEFT JOIN order_contacts c ON c.restaurant_id = o.restaurant_id AND c.order_id = o.id
WHERE o.restaurant_id = @restaurant_id AND CASE WHEN @since::bigint = 0 THEN
    (o.visit_id IS NOT NULL AND v.state <> 'closed')
    OR (o.visit_id IS NULL AND o.table_id IS NOT NULL AND EXISTS (SELECT 1 FROM order_lines l
        WHERE l.restaurant_id = o.restaurant_id AND l.order_id = o.id AND l.state = 'waiting_for_table'))
    OR (o.table_id IS NULL AND o.placed_at > @day_ago::timestamptz)
  -- what changed, but never the history: an open order, or one of the last day
  ELSE o.change_no > @since::bigint
    AND (o.placed_at > @day_ago::timestamptz OR v.state <> 'closed' OR v.closed_at > @day_ago::timestamptz) END
ORDER BY o.placed_at, o.id;

-- name: LiveLines :many
SELECT id, order_id, names, quantity, unit_paise, takeaway, state, request_note, cancel_reason, cancel_note
FROM order_lines WHERE restaurant_id = @restaurant_id AND order_id = ANY(@order_ids::uuid[])
ORDER BY order_id, position, id;

-- name: LiveRequests :many
SELECT line_id, code FROM order_line_requests
WHERE restaurant_id = @restaurant_id AND line_id = ANY(@line_ids::uuid[])
ORDER BY line_id, code;

-- name: LiveCalls :many
-- since = 0: the open calls; else those that changed.
SELECT c.id, v.table_id, t.label AS table_label, c.called_at, c.answered_at
FROM waiter_calls c
JOIN table_visits v ON v.restaurant_id = c.restaurant_id AND v.id = c.visit_id
JOIN dining_tables t ON t.restaurant_id = v.restaurant_id AND t.id = v.table_id
WHERE c.restaurant_id = @restaurant_id
  AND CASE WHEN @since::bigint = 0 THEN c.answered_at IS NULL ELSE c.change_no > @since::bigint END
ORDER BY c.called_at, c.id;

-- name: DeleteContacts :execrows
-- The worker (app_platform), across restaurants.
DELETE FROM order_contacts WHERE delete_after <= @now::timestamptz;

-- name: ForgetPhones :exec
-- Unlinks orders from the phones DeletePhones is about to delete.
UPDATE orders o SET device_id = NULL
FROM visit_devices d
LEFT JOIN table_visits v ON v.restaurant_id = d.restaurant_id AND v.id = d.visit_id
WHERE o.restaurant_id = d.restaurant_id AND o.device_id = d.id
  AND d.state NOT IN ('waiting_for_pin', 'asking_main_phone', 'connected')
  AND coalesce(v.closed_at, d.created_at) <= @cutoff::timestamptz;

-- name: DeletePhones :execrows
DELETE FROM visit_devices d
WHERE d.state NOT IN ('waiting_for_pin', 'asking_main_phone', 'connected')
  AND coalesce((SELECT v.closed_at FROM table_visits v WHERE v.restaurant_id = d.restaurant_id AND v.id = d.visit_id),
        d.created_at) <= @cutoff::timestamptz;

-- name: DeleteCalls :execrows
DELETE FROM waiter_calls c USING table_visits v
WHERE v.restaurant_id = c.restaurant_id AND v.id = c.visit_id AND v.closed_at <= @cutoff::timestamptz;

-- name: TouchKitchenScreen :exec
-- Notes that a kitchen screen asked, unless one did after @older.
INSERT INTO kitchen_screens (restaurant_id, seen_at) VALUES (@restaurant_id, @seen_at)
ON CONFLICT (restaurant_id) DO UPDATE SET seen_at = EXCLUDED.seen_at
WHERE kitchen_screens.seen_at <= @older::timestamptz;

-- name: KitchenOrders :many
-- since = 0: the orders that may be on the kitchen screen; else those that
-- changed, as LiveOrders. What shows of each is decided in Go.
SELECT o.id, o.source, o.table_id, t.label AS table_label, c.customer_name, o.placed_at, o.served_at,
  coalesce(o.kitchen_at, o.confirmed_at, o.placed_at)::timestamptz AS kitchen_at, v.state AS visit_state
FROM orders o
LEFT JOIN dining_tables t ON t.restaurant_id = o.restaurant_id AND t.id = o.table_id
LEFT JOIN table_visits v ON v.restaurant_id = o.restaurant_id AND v.id = o.visit_id
LEFT JOIN order_contacts c ON c.restaurant_id = o.restaurant_id AND c.order_id = o.id
WHERE o.restaurant_id = @restaurant_id AND CASE WHEN @since::bigint = 0 THEN
    (o.placed_at > @day_ago::timestamptz OR v.state <> 'closed')
    AND EXISTS (SELECT 1 FROM order_lines l WHERE l.restaurant_id = o.restaurant_id AND l.order_id = o.id
      AND (l.state IN ('in_kitchen', 'being_made', 'ready') OR l.cancel_unseen))
  ELSE o.change_no > @since::bigint
    AND (o.placed_at > @day_ago::timestamptz OR v.state <> 'closed' OR v.closed_at > @day_ago::timestamptz) END
ORDER BY kitchen_at, o.id;

-- name: KitchenLines :many
SELECT id, order_id, names, quantity, takeaway, pack_changed, cancel_unseen, state, ready_at, request_note
FROM order_lines WHERE restaurant_id = @restaurant_id AND order_id = ANY(@order_ids::uuid[])
ORDER BY order_id, position, id;

-- name: SilentKitchen :one
-- When a kitchen screen last asked, if that was before @silent_before and an
-- order that is not served still has a dish to make which reached the kitchen
-- after @recent. No row: nothing to warn about.
SELECT k.seen_at FROM kitchen_screens k
WHERE k.restaurant_id = @restaurant_id AND k.seen_at < @silent_before::timestamptz
  AND EXISTS (SELECT 1 FROM orders o
    JOIN order_lines l ON l.restaurant_id = o.restaurant_id AND l.order_id = o.id
    LEFT JOIN table_visits v ON v.restaurant_id = o.restaurant_id AND v.id = o.visit_id
    WHERE o.restaurant_id = k.restaurant_id AND o.placed_at > @day_ago::timestamptz AND o.served_at IS NULL
      AND (o.table_id IS NULL OR v.state <> 'closed')
      AND coalesce(o.kitchen_at, o.confirmed_at, o.placed_at) > @recent::timestamptz
      AND l.state IN ('in_kitchen', 'being_made'));

-- name: MarkLines :exec
-- A ready dish keeps when it became ready; a started one is no longer "changed".
UPDATE order_lines SET state = @state,
  ready_at = CASE WHEN @state::text = 'ready' THEN @now::timestamptz END,
  pack_changed = pack_changed AND @state::text <> 'being_made'
WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]);

-- name: SeeCancelled :exec
UPDATE order_lines SET cancel_unseen = false WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]);
