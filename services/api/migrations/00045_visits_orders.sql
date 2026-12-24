-- Visits, phones, orders and waiter calls (D-124 to D-126, D-146, D-170, D-171;
-- doc 04 §5.11 to §5.13, doc 05 §3.13), and what the database role of a diner
-- may touch. Expand-only (D-75): new tables only.

-- +goose Up

CREATE TABLE table_visits (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  table_id      uuid NOT NULL,
  state         text NOT NULL DEFAULT 'open' CHECK (state IN ('open','bill_made','closed')),
  opened_by     uuid NOT NULL REFERENCES users(id),  -- who entered the first PIN or the first order by hand
  main_phone_id uuid,                                -- a connected phone of this visit (invariant 44)
  opened_at     timestamptz NOT NULL,
  closed_at     timestamptz,
  change_no     bigint NOT NULL DEFAULT 0,
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, table_id) REFERENCES dining_tables (restaurant_id, id),
  CHECK ((state = 'closed') = (closed_at IS NOT NULL))
);
CREATE UNIQUE INDEX one_current_visit ON table_visits (restaurant_id, table_id) WHERE state <> 'closed';
CREATE INDEX table_visits_change_idx ON table_visits (restaurant_id, change_no);

-- A diner's phone at one table. No personal data: only the hash of its key.
CREATE TABLE visit_devices (
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL REFERENCES restaurants(id),
  table_id         uuid NOT NULL,
  visit_id         uuid,                               -- set when it is connected
  key_hash         bytea NOT NULL CHECK (octet_length(key_hash) = 32),
  state            text NOT NULL CHECK (state IN
                   ('waiting_for_pin','asking_main_phone','connected','refused','expired','turned_away','removed','ended')),
  pin_round        int NOT NULL DEFAULT 0,             -- the PIN is worked out from it, never stored
  waiting_since    timestamptz,                        -- 5 and 15 minutes (D-170)
  staff_called_at  timestamptz,
  staff_answered_at timestamptz,
  asked_at         timestamptz,                        -- when the main phone was asked; 30 seconds (D-171)
  refused_at       timestamptz,                        -- after a No it waits 1 minute
  connected_at     timestamptz,
  connected_by     uuid REFERENCES users(id),          -- who entered the PIN; NULL after a Yes
  created_at       timestamptz NOT NULL,
  change_no        bigint NOT NULL DEFAULT 0,
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, table_id) REFERENCES dining_tables (restaurant_id, id),
  FOREIGN KEY (restaurant_id, visit_id) REFERENCES table_visits (restaurant_id, id),
  CHECK (state <> 'connected' OR (visit_id IS NOT NULL AND connected_at IS NOT NULL)),
  CHECK (state <> 'waiting_for_pin' OR waiting_since IS NOT NULL)
);
-- A phone that starts again after No, expiry or removal gets a new row.
CREATE UNIQUE INDEX visit_devices_live_key ON visit_devices (restaurant_id, key_hash)
  WHERE state IN ('waiting_for_pin','asking_main_phone','connected');
CREATE INDEX visit_devices_key_idx ON visit_devices (restaurant_id, key_hash, created_at DESC);
CREATE INDEX visit_devices_table_idx ON visit_devices (restaurant_id, table_id, state);
CREATE INDEX visit_devices_change_idx ON visit_devices (restaurant_id, change_no);

-- Invariant 44: the main phone is a connected phone of the visit. Checked at
-- commit, so one transaction can change the phone and the visit together.
-- +goose StatementBegin
CREATE FUNCTION visit_main_phone_connected() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
DECLARE
  visit uuid;
BEGIN
  IF TG_TABLE_NAME = 'table_visits' THEN
    visit := NEW.id;
  ELSE
    visit := OLD.visit_id;
  END IF;
  IF EXISTS (
    SELECT 1 FROM table_visits v
    WHERE v.restaurant_id = NEW.restaurant_id AND v.main_phone_id IS NOT NULL
      AND v.id = visit
      AND NOT EXISTS (SELECT 1 FROM visit_devices d WHERE d.restaurant_id = v.restaurant_id
                      AND d.id = v.main_phone_id AND d.visit_id = v.id AND d.state = 'connected')
  ) THEN
    RAISE EXCEPTION 'the main phone of a visit must be a connected phone of it' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER table_visits_main_phone AFTER INSERT OR UPDATE ON table_visits
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION visit_main_phone_connected();
CREATE CONSTRAINT TRIGGER visit_devices_main_phone AFTER UPDATE OF state, visit_id ON visit_devices
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (OLD.state = 'connected')
  EXECUTE FUNCTION visit_main_phone_connected();

-- Wrong PINs of one staff member at one table (5 in a row: wait a minute).
CREATE TABLE table_pin_tries (
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  table_id      uuid NOT NULL,
  user_id       uuid NOT NULL REFERENCES users(id),
  wrong_count   int NOT NULL DEFAULT 0,
  locked_until  timestamptz,
  PRIMARY KEY (restaurant_id, table_id, user_id),
  FOREIGN KEY (restaurant_id, table_id) REFERENCES dining_tables (restaurant_id, id)
);

CREATE TABLE orders (
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL REFERENCES restaurants(id),
  source           text NOT NULL REFERENCES order_sources(code),
  outside_order_no text,
  placed_at        timestamptz NOT NULL,
  client_order_id  uuid,                               -- made on the device before sending (D-127)
  table_id         uuid,
  visit_id         uuid,
  device_id        uuid,                               -- a diner's phone; NULL when staff brought the order
  taken_by         uuid REFERENCES users(id),
  confirmed_at     timestamptz,
  confirmed_by     uuid REFERENCES users(id),
  served_at        timestamptz,
  served_by        uuid REFERENCES users(id),
  change_no        bigint NOT NULL DEFAULT 0,
  UNIQUE (restaurant_id, id),
  UNIQUE (restaurant_id, client_order_id),
  UNIQUE (restaurant_id, source, outside_order_no),
  CHECK ((source = 'table') = (table_id IS NOT NULL)),
  FOREIGN KEY (restaurant_id, table_id) REFERENCES dining_tables (restaurant_id, id),
  FOREIGN KEY (restaurant_id, visit_id) REFERENCES table_visits (restaurant_id, id),
  FOREIGN KEY (restaurant_id, device_id) REFERENCES visit_devices (restaurant_id, id)
);
CREATE INDEX orders_change_idx ON orders (restaurant_id, change_no);
CREATE INDEX orders_visit_idx ON orders (restaurant_id, visit_id);
CREATE INDEX orders_device_idx ON orders (restaurant_id, device_id);
CREATE INDEX orders_placed_idx ON orders (restaurant_id, placed_at);

-- Names and prices are copies: a later menu change does not touch an order.
CREATE TABLE order_lines (
  id                uuid PRIMARY KEY,
  restaurant_id     uuid NOT NULL REFERENCES restaurants(id),
  order_id          uuid NOT NULL,
  position          int NOT NULL,
  item_id           uuid NOT NULL,
  price_entry_id    uuid,                              -- the variant; no FK, it may be removed later (D-158)
  item_name_en      text NOT NULL,
  price_label       text,
  names             jsonb NOT NULL,                    -- the approved names in the four languages at that moment
  unit_paise        bigint NOT NULL CHECK (unit_paise > 0),
  quantity          int NOT NULL CHECK (quantity > 0),
  takeaway          boolean NOT NULL DEFAULT false,    -- to pack (D-147); a split quantity is two lines
  request_note      text CHECK (char_length(request_note) <= 200),
  state             text NOT NULL CHECK (state IN
                    ('waiting_for_table','waiting_for_staff','confirmed','in_kitchen','being_made','ready','cancelled')),
  cancelled_by_kind text CHECK (cancelled_by_kind IN ('staff','customer','system')),
  cancelled_by      uuid REFERENCES users(id),
  cancel_reason     text CHECK (cancel_reason IN
                    ('sold_out','ordered_by_mistake','changed_mind','other','no_pin','refused','turned_away','ordering_off')),
  cancel_note       text CHECK (char_length(cancel_note) <= 200),
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, order_id) REFERENCES orders (restaurant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id),
  CHECK ((state = 'cancelled') = (cancel_reason IS NOT NULL)),
  CHECK ((state = 'cancelled') = (cancelled_by_kind IS NOT NULL)),
  CHECK ((cancelled_by_kind IS NOT DISTINCT FROM 'staff') = (cancelled_by IS NOT NULL))
);
CREATE INDEX order_lines_order_idx ON order_lines (restaurant_id, order_id, position);

-- The ready-made cooking requests of a line (D-114).
CREATE TABLE order_line_requests (
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  line_id       uuid NOT NULL,
  kind          text NOT NULL DEFAULT 'cooking_request' CHECK (kind = 'cooking_request'),
  code          text NOT NULL,
  PRIMARY KEY (line_id, code),
  FOREIGN KEY (restaurant_id, line_id) REFERENCES order_lines (restaurant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (kind, code) REFERENCES vocab_terms (kind, code)
);

-- The only place for a takeaway customer's name and number (D-132).
CREATE TABLE order_contacts (
  order_id      uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  customer_name text NOT NULL CHECK (char_length(customer_name) BETWEEN 1 AND 100),
  phone         text,
  delete_after  timestamptz,
  FOREIGN KEY (restaurant_id, order_id) REFERENCES orders (restaurant_id, id) ON DELETE CASCADE
);
CREATE INDEX order_contacts_delete_idx ON order_contacts (delete_after);

CREATE TABLE waiter_calls (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  visit_id      uuid NOT NULL,
  called_at     timestamptz NOT NULL,
  answered_at   timestamptz,                         -- also set when the visit closes
  answered_by   uuid REFERENCES users(id),
  change_no     bigint NOT NULL DEFAULT 0,
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, visit_id) REFERENCES table_visits (restaurant_id, id)
);
CREATE UNIQUE INDEX one_open_waiter_call ON waiter_calls (restaurant_id, visit_id) WHERE answered_at IS NULL;
CREATE INDEX waiter_calls_change_idx ON waiter_calls (restaurant_id, change_no);

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['table_visits','visit_devices','table_pin_tries','orders','order_lines',
                           'order_line_requests','order_contacts','waiter_calls'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant_isolation ON %I TO app_tenant
      USING (restaurant_id = app_current_restaurant())
      WITH CHECK (restaurant_id = app_current_restaurant())', t);
    EXECUTE format('CREATE POLICY migrator_all ON %I TO app_migrator USING (true) WITH CHECK (true)', t);
    EXECUTE format('CREATE POLICY readonly_read ON %I FOR SELECT TO app_readonly USING (true)', t);
    EXECUTE format('GRANT SELECT ON %I TO app_platform, app_readonly', t);
  END LOOP;

  -- A diner: one restaurant's ordering tables and the menu, nothing else.
  FOREACH t IN ARRAY ARRAY['dining_tables','table_visits','visit_devices','orders','order_lines',
                           'order_line_requests','waiter_calls','ordering_settings','order_feed',
                           'menu_categories','menu_items','menu_item_price_entries',
                           'menu_item_revisions','menu_item_revision_offers','translations'] LOOP
    EXECUTE format('CREATE POLICY diner_isolation ON %I TO app_diner
      USING (restaurant_id = app_current_restaurant())
      WITH CHECK (restaurant_id = app_current_restaurant())', t);
  END LOOP;
END
$$;
-- +goose StatementEnd
CREATE POLICY diner_isolation ON restaurants FOR SELECT TO app_diner USING (id = app_current_restaurant());
-- The words of the platform: price labels and cooking requests.
CREATE POLICY diner_read ON vocab_labels FOR SELECT TO app_diner USING (true);
CREATE POLICY diner_insert ON audit_logs FOR INSERT TO app_diner
  WITH CHECK (restaurant_id = app_current_restaurant() AND actor_kind IN ('customer','system'));

GRANT SELECT, INSERT, UPDATE ON table_visits, visit_devices, orders, order_lines, waiter_calls TO app_tenant;
GRANT SELECT, INSERT, DELETE ON order_line_requests, order_contacts, table_pin_tries TO app_tenant;
GRANT UPDATE ON order_contacts, table_pin_tries TO app_tenant;
-- The worker deletes what is past its date.
GRANT DELETE ON order_contacts, visit_devices, waiter_calls TO app_platform;
GRANT UPDATE ON table_visits, visit_devices, orders, order_lines, waiter_calls, order_feed, order_contacts TO app_platform;
GRANT INSERT ON order_line_requests, order_lines TO app_platform;
-- The worker locks a table to drop what waited too long.
GRANT UPDATE (locked_at) ON dining_tables TO app_platform;

GRANT USAGE ON SCHEMA public TO app_diner;
GRANT SELECT ON dining_tables, table_visits, visit_devices, orders, order_lines, order_line_requests, waiter_calls,
  ordering_settings, order_feed, order_sources, menu_categories, menu_items, menu_item_price_entries,
  menu_item_revisions, menu_item_revision_offers, translations, vocab_terms, vocab_labels TO app_diner;
GRANT SELECT (id, slug, display_name, kind, status, dashboard_access, tax_display, unavailable_default, enabled_locales)
  ON restaurants TO app_diner;
GRANT INSERT ON visit_devices, orders, order_lines, order_line_requests, waiter_calls, audit_logs TO app_diner;
GRANT UPDATE (state, visit_id, pin_round, waiting_since, staff_called_at, staff_answered_at, asked_at, refused_at,
  connected_at, change_no) ON visit_devices TO app_diner;
GRANT UPDATE (main_phone_id, change_no) ON table_visits TO app_diner;
GRANT UPDATE (visit_id, change_no) ON orders TO app_diner;
GRANT UPDATE (state, cancelled_by_kind, cancel_reason) ON order_lines TO app_diner;
GRANT UPDATE (change_no, answered_at) ON waiter_calls TO app_diner;
GRANT UPDATE (change_no) ON order_feed TO app_diner;
GRANT UPDATE (locked_at) ON dining_tables TO app_diner;
GRANT EXECUTE ON FUNCTION app_current_restaurant() TO app_diner;

-- +goose Down
DROP TABLE waiter_calls;
DROP TABLE order_contacts;
DROP TABLE order_line_requests;
DROP TABLE order_lines;
DROP TABLE orders;
DROP TABLE table_pin_tries;
DROP TABLE visit_devices;
DROP TABLE table_visits;
DROP FUNCTION visit_main_phone_connected();
DROP POLICY diner_insert ON audit_logs;
DROP POLICY diner_read ON vocab_labels;
DROP POLICY diner_isolation ON restaurants;
-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['dining_tables','ordering_settings','order_feed','menu_categories','menu_items',
                           'menu_item_price_entries','menu_item_revisions','menu_item_revision_offers','translations'] LOOP
    EXECUTE format('DROP POLICY diner_isolation ON %I', t);
  END LOOP;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM app_diner;
REVOKE ALL (locked_at) ON dining_tables FROM app_diner, app_platform;
