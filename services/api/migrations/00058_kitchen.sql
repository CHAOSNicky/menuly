-- The kitchen screen (doc 06 §1.1, D-128, D-196): the kitchen's language, when
-- an order reached the kitchen, what a dish needs on that screen, and when the
-- screen last asked. Expand-only (D-75): the release before this one keeps working.

-- +goose Up
ALTER TABLE ordering_settings ADD COLUMN kitchen_locale text NOT NULL DEFAULT 'en'
  CHECK (kitchen_locale IN ('en','kn','hi','ta'));

-- When the order's first dish went to the kitchen. NULL for orders of the
-- release before this one: readers fall back to confirmed_at, then placed_at.
ALTER TABLE orders ADD COLUMN kitchen_at timestamptz;

ALTER TABLE order_lines
  ADD COLUMN ready_at      timestamptz,
  ADD COLUMN pack_changed  boolean NOT NULL DEFAULT false,
  ADD COLUMN cancel_unseen boolean NOT NULL DEFAULT false,
  ADD CONSTRAINT order_lines_cancel_unseen_check CHECK (NOT cancel_unseen OR state = 'cancelled');

-- Not part of the change counter: it changes while nothing on a screen does.
CREATE TABLE kitchen_screens (
  restaurant_id uuid PRIMARY KEY REFERENCES restaurants(id),
  seen_at       timestamptz NOT NULL
);
ALTER TABLE kitchen_screens ENABLE ROW LEVEL SECURITY;
ALTER TABLE kitchen_screens FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON kitchen_screens TO app_tenant
  USING (restaurant_id = app_current_restaurant())
  WITH CHECK (restaurant_id = app_current_restaurant());
CREATE POLICY migrator_all ON kitchen_screens TO app_migrator USING (true) WITH CHECK (true);
CREATE POLICY readonly_read ON kitchen_screens FOR SELECT TO app_readonly USING (true);

GRANT SELECT, INSERT, UPDATE ON kitchen_screens TO app_tenant;
GRANT SELECT ON kitchen_screens TO app_platform, app_readonly;

-- A main phone's Yes can send an order to the kitchen.
GRANT UPDATE (kitchen_at) ON orders TO app_diner;

-- +goose Down
REVOKE UPDATE (kitchen_at) ON orders FROM app_diner;
DROP TABLE kitchen_screens;
ALTER TABLE order_lines DROP CONSTRAINT order_lines_cancel_unseen_check;
ALTER TABLE order_lines DROP COLUMN ready_at, DROP COLUMN pack_changed, DROP COLUMN cancel_unseen;
ALTER TABLE orders DROP COLUMN kitchen_at;
ALTER TABLE ordering_settings DROP COLUMN kitchen_locale;
