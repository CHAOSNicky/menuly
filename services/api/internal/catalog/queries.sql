-- Queries of the catalog module (doc 03 §5: a module queries only its own
-- tables). Every statement runs in a transaction scoped to one restaurant
-- (db.InRestaurantTx), so row-level security applies; the restaurant_id
-- conditions are the second layer, not the only one.

-- name: InsertDefaultMenu :exec
-- The menu is created by the first catalog write (D-15). A concurrent first
-- write waits for the first commit and then does nothing.
INSERT INTO menus (id, restaurant_id) VALUES (@id, @restaurant_id)
ON CONFLICT (restaurant_id) WHERE is_default DO NOTHING;

-- name: LockDefaultMenu :one
-- The menu row is the lock that serializes the writes of a restaurant's
-- categories, so a new category's position is never taken twice.
SELECT id FROM menus WHERE restaurant_id = @restaurant_id AND is_default FOR UPDATE;

-- name: NextCategoryOrder :one
SELECT (coalesce(max(sort_order), 0) + 1)::int AS sort_order
FROM menu_categories
WHERE restaurant_id = @restaurant_id AND menu_id = @menu_id AND archived_at IS NULL;

-- name: InsertCategory :one
INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order, created_at, updated_at)
VALUES (@id, @restaurant_id, @menu_id, @name_en, @sort_order, @now, @now)
RETURNING id, name_en, sort_order, visibility, version;

-- name: CategoryForUpdate :one
-- An unarchived category of the restaurant, locked until the transaction ends.
SELECT id, menu_id, name_en, sort_order, visibility, version
FROM menu_categories
WHERE restaurant_id = @restaurant_id AND id = @id AND archived_at IS NULL
FOR UPDATE;

-- name: RenameCategory :exec
UPDATE menu_categories
SET name_en = @name_en, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: SetCategoryVisibility :exec
UPDATE menu_categories
SET visibility = @visibility, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: ArchiveCategory :exec
UPDATE menu_categories
SET archived_at = @now, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: CountCategoryItems :one
SELECT count(*) FROM menu_items
WHERE restaurant_id = @restaurant_id AND category_id = @category_id AND archived_at IS NULL;

-- name: LockCategoryOrder :many
-- The unarchived categories in order, each locked until the transaction ends.
SELECT id, sort_order FROM menu_categories
WHERE restaurant_id = @restaurant_id AND menu_id = @menu_id AND archived_at IS NULL
ORDER BY sort_order, id
FOR UPDATE;

-- name: SetCategoryOrder :exec
-- A new position does not change the category's version: that version guards
-- the name and the visibility, which a reorder does not touch.
UPDATE menu_categories SET sort_order = @sort_order, updated_at = @now
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: ListMenuCategories :many
SELECT id, name_en, sort_order, visibility, version
FROM menu_categories
WHERE restaurant_id = @restaurant_id AND archived_at IS NULL
ORDER BY sort_order, id;

-- name: ListMenuItems :many
SELECT id, category_id, sort_order, price_mode, availability, unavailable_display, visibility, version
FROM menu_items
WHERE restaurant_id = @restaurant_id AND archived_at IS NULL
ORDER BY sort_order, id;

-- name: ListMenuPriceEntries :many
SELECT e.id, e.item_id, e.label_code, e.label_custom, e.amount_paise
FROM menu_item_price_entries e
JOIN menu_items i ON i.restaurant_id = e.restaurant_id AND i.id = e.item_id
WHERE e.restaurant_id = @restaurant_id AND i.archived_at IS NULL
ORDER BY e.item_id, e.sort_order;

-- name: ItemForUpdate :one
-- An unarchived item of the restaurant, locked until the transaction ends. The
-- lock serializes the item's price, availability and draft writes.
-- NO KEY UPDATE: an order line's foreign key must still be able to read the dish.
SELECT id, category_id, sort_order, price_mode, availability, unavailable_display, visibility, approved_revision_id, version
FROM menu_items
WHERE restaurant_id = @restaurant_id AND id = @id AND archived_at IS NULL
FOR NO KEY UPDATE;

-- name: NextItemOrder :one
SELECT (coalesce(max(sort_order), 0) + 1)::int AS sort_order
FROM menu_items
WHERE restaurant_id = @restaurant_id AND category_id = @category_id AND archived_at IS NULL;

-- name: InsertItem :one
INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode, created_at, updated_at)
VALUES (@id, @restaurant_id, @category_id, @sort_order, @price_mode, @now, @now)
RETURNING id, version;

-- name: InsertPriceEntry :exec
INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, label_code, label_custom, amount_paise, sort_order)
VALUES (@id, @restaurant_id, @item_id, @label_code, @label_custom, @amount_paise, @sort_order);

-- name: MoveItem :exec
UPDATE menu_items
SET category_id = @category_id, sort_order = @sort_order, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: LockItemOrder :many
-- The unarchived items of a category in order, each locked until the
-- transaction ends.
-- NO KEY UPDATE: an order line's foreign key must still be able to read the dish.
SELECT id, sort_order FROM menu_items
WHERE restaurant_id = @restaurant_id AND category_id = @category_id AND archived_at IS NULL
ORDER BY sort_order, id
FOR NO KEY UPDATE;

-- name: SetItemOrder :exec
-- A new position does not change the item's version: that version guards the
-- fast-update fields, which a reorder does not touch.
UPDATE menu_items SET sort_order = @sort_order, updated_at = @now
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: ArchiveItem :exec
UPDATE menu_items
SET archived_at = @now, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: ListItemPriceEntries :many
SELECT id, label_code, label_custom, amount_paise, sort_order
FROM menu_item_price_entries
WHERE restaurant_id = @restaurant_id AND item_id = @item_id
ORDER BY sort_order, id;

-- name: UpdatePriceEntry :exec
UPDATE menu_item_price_entries
SET label_code = @label_code, label_custom = @label_custom, amount_paise = @amount_paise, sort_order = @sort_order
WHERE restaurant_id = @restaurant_id AND item_id = @item_id AND id = @id;

-- name: DeletePriceEntry :exec
DELETE FROM menu_item_price_entries WHERE restaurant_id = @restaurant_id AND item_id = @item_id AND id = @id;

-- name: SetItemPriceMode :exec
UPDATE menu_items SET price_mode = @price_mode, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: SetItemAvailability :exec
UPDATE menu_items SET availability = @availability, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: SetItemUnavailableDisplay :exec
UPDATE menu_items SET unavailable_display = @unavailable_display, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: SetItemVisibility :exec
UPDATE menu_items SET visibility = @visibility, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: DishNames :many
-- Every English name a dish of the menu has or is being given.
SELECT i.id AS item_id, r.name_en
FROM menu_items i
JOIN menu_item_revisions r ON r.restaurant_id = i.restaurant_id AND r.item_id = i.id
WHERE i.restaurant_id = @restaurant_id AND i.archived_at IS NULL AND r.state NOT IN ('superseded','discarded')
ORDER BY i.sort_order, i.id;

-- name: PairableItems :many
SELECT id, (archived_at IS NOT NULL)::boolean AS archived FROM menu_items
WHERE restaurant_id = @restaurant_id AND id = ANY(@ids::uuid[]);

-- Going back to an earlier version of the live menu (D-197): every category and
-- dish of the restaurant, the archived ones included.

-- name: CategoryIDs :many
SELECT id FROM menu_categories WHERE restaurant_id = @restaurant_id ORDER BY id;

-- name: ItemIDs :many
SELECT id FROM menu_items WHERE restaurant_id = @restaurant_id ORDER BY id;

-- name: LockAllCategories :many
SELECT id, name_en, sort_order, (archived_at IS NOT NULL)::bool AS archived
FROM menu_categories
WHERE restaurant_id = @restaurant_id
ORDER BY id
FOR NO KEY UPDATE;

-- name: LockAllItems :many
-- NO KEY UPDATE: an order line's foreign key must still be able to read the dish.
SELECT id, category_id, sort_order, (archived_at IS NOT NULL)::bool AS archived,
       (approved_revision_id IS NOT NULL)::bool AS approved
FROM menu_items
WHERE restaurant_id = @restaurant_id
ORDER BY id
FOR NO KEY UPDATE;

-- name: UnarchiveCategory :exec
UPDATE menu_categories
SET archived_at = NULL, name_en = @name_en, sort_order = @sort_order, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;

-- name: UnarchiveItem :exec
UPDATE menu_items
SET archived_at = NULL, category_id = @category_id, sort_order = @sort_order, updated_at = @now, version = version + 1
WHERE restaurant_id = @restaurant_id AND id = @id;
