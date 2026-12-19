-- Catalog (T7): one menu per restaurant with categories, items, price entries
-- and the draft revisions of the governed item content, the three platform
-- vocabularies, and the restaurant's two menu settings (doc 05 §3.2, §3.3).
-- Expand-only (D-75): every change adds a table or a column with a default, and
-- the T6 release neither reads nor writes any of it.
--
-- The catalog tables have no internal_read policy (doc 05 §2): the admin
-- routes open a restaurant transaction for the restaurant in the path, so an
-- ID taken from a request can never find a row of another restaurant.
-- Offers (menu_item_revision_offers) and the approved-photo reference arrive
-- with the steps that first use them (T8, T9).

-- +goose Up

CREATE TABLE menus (                             -- one per restaurant in Phase 1 (D-15 [C])
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  name          text NOT NULL DEFAULT 'Menu' CHECK (char_length(name) BETWEEN 1 AND 80),
  is_default    boolean NOT NULL DEFAULT true,
  created_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id)
);
CREATE UNIQUE INDEX one_default_menu ON menus (restaurant_id) WHERE is_default;

CREATE TABLE menu_categories (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL,
  menu_id       uuid NOT NULL,
  name_en       text NOT NULL CHECK (char_length(name_en) BETWEEN 1 AND 80),
  sort_order    int NOT NULL,
  visibility    text NOT NULL DEFAULT 'visible' CHECK (visibility IN ('visible','hidden')),   -- fast update (D-44)
  archived_at   timestamptz,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  version       int NOT NULL DEFAULT 1,
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, menu_id) REFERENCES menus (restaurant_id, id)
);
CREATE INDEX menu_categories_order_idx ON menu_categories (restaurant_id, menu_id, sort_order) WHERE archived_at IS NULL;

CREATE TABLE menu_items (
  id                 uuid PRIMARY KEY,
  restaurant_id      uuid NOT NULL,
  category_id        uuid NOT NULL,
  sort_order         int NOT NULL,
  -- fast-update fields (D-63); classification of display rule and visibility: D-44
  price_mode         text NOT NULL DEFAULT 'listed' CHECK (price_mode IN ('listed','on_request')),   -- D-14
  availability       text NOT NULL DEFAULT 'available' CHECK (availability IN ('available','unavailable')),
  unavailable_display text CHECK (unavailable_display IN ('hide','show_as_unavailable')),   -- NULL = restaurant default
  visibility         text NOT NULL DEFAULT 'visible' CHECK (visibility IN ('visible','hidden')),
  -- latest approved governed content (approval does not publish; D-13); set from T8
  approved_revision_id uuid,
  archived_at        timestamptz,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  version            int NOT NULL DEFAULT 1,
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, category_id) REFERENCES menu_categories (restaurant_id, id)
);
CREATE INDEX menu_items_order_idx ON menu_items (restaurant_id, category_id, sort_order) WHERE archived_at IS NULL;

-- Price collection (D-14): display-only, never selectable by customers.
CREATE TABLE menu_item_price_entries (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL,
  item_id       uuid NOT NULL,
  label_code    text,                            -- vocabulary 'price_label' (D-43)
  label_custom  text CHECK (char_length(label_custom) BETWEEN 1 AND 30 AND label_custom = btrim(label_custom)),   -- restaurant-defined, trimmed, shown as entered (D-43)
  amount_paise  bigint NOT NULL CHECK (amount_paise > 0),                  -- D-43 [C]: a valid price is above ₹0
  sort_order    int NOT NULL,
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id) ON DELETE CASCADE,
  CHECK (label_code IS NULL OR label_custom IS NULL)
);
CREATE INDEX menu_item_price_entries_item_idx ON menu_item_price_entries (item_id, sort_order);

-- D-14 and D-43 [C] at commit: price_mode 'listed' has 1 to 6 entries,
-- 'on_request' has none, and with two or more entries every entry has a
-- label. The trigger is deferred so one transaction can change the mode and
-- the entries together. It runs as the caller: the rows it reads belong to
-- the caller's restaurant.
-- +goose StatementBegin
CREATE FUNCTION price_entries_rule() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
DECLARE
  target uuid;
  targets uuid[] := '{}';
  mode text;
  entries int;
  unlabelled int;
BEGIN
  IF TG_TABLE_NAME = 'menu_items' THEN
    targets := ARRAY[NEW.id];
  ELSE
    IF TG_OP <> 'DELETE' THEN targets := targets || NEW.item_id; END IF;
    IF TG_OP <> 'INSERT' AND (TG_OP = 'DELETE' OR OLD.item_id <> NEW.item_id) THEN targets := targets || OLD.item_id; END IF;
  END IF;
  FOREACH target IN ARRAY targets
  LOOP
    SELECT price_mode INTO mode FROM menu_items WHERE id = target;
    IF NOT FOUND THEN
      CONTINUE;
    END IF;
    SELECT count(*), count(*) FILTER (WHERE label_code IS NULL AND label_custom IS NULL)
      INTO entries, unlabelled FROM menu_item_price_entries WHERE item_id = target;
    IF (mode = 'listed' AND entries NOT BETWEEN 1 AND 6) OR (mode = 'on_request' AND entries <> 0) THEN
      RAISE EXCEPTION 'price_entries_count' USING ERRCODE = 'check_violation';
    END IF;
    IF entries >= 2 AND unlabelled > 0 THEN
      RAISE EXCEPTION 'price_entries_label' USING ERRCODE = 'check_violation';
    END IF;
  END LOOP;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER price_entries_rule_item
  AFTER INSERT OR UPDATE OF price_mode ON menu_items
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION price_entries_rule();
CREATE CONSTRAINT TRIGGER price_entries_rule_entry
  AFTER INSERT OR UPDATE OR DELETE ON menu_item_price_entries
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION price_entries_rule();

-- Platform vocabularies (no restaurant_id, no RLS). The public labels in
-- Kannada, Hindi and Tamil arrive with the translations (T8a).
CREATE TABLE vocab_terms (
  kind  text NOT NULL CHECK (kind IN ('dietary','allergen','price_label','taste_tag','featured_type')),
  code  text NOT NULL,
  sort_order int NOT NULL DEFAULT 0,
  active boolean NOT NULL DEFAULT true,
  PRIMARY KEY (kind, code)
);
CREATE TABLE vocab_labels (
  kind text NOT NULL, code text NOT NULL,
  locale text NOT NULL CHECK (locale IN ('en','kn','hi','ta')),
  label text NOT NULL,
  reviewed_by uuid REFERENCES users(id), reviewed_at timestamptz,
  PRIMARY KEY (kind, code, locale),
  FOREIGN KEY (kind, code) REFERENCES vocab_terms (kind, code)
);

INSERT INTO vocab_terms (kind, code, sort_order) VALUES
  ('dietary', 'veg', 1), ('dietary', 'non_veg', 2), ('dietary', 'egg', 3),
  -- the FSSAI allergen groups (D-16 [C])
  ('allergen', 'gluten_cereals', 1), ('allergen', 'crustaceans', 2), ('allergen', 'milk', 3),
  ('allergen', 'eggs', 4), ('allergen', 'fish', 5), ('allergen', 'peanuts', 6),
  ('allergen', 'tree_nuts', 7), ('allergen', 'soybeans', 8), ('allergen', 'sulphites', 9),
  -- the standard price labels (D-43 [C])
  ('price_label', 'half', 1), ('price_label', 'full', 2), ('price_label', 'regular', 3),
  ('price_label', 'large', 4), ('price_label', 'plate', 5), ('price_label', 'single', 6),
  ('price_label', 'double', 7);
INSERT INTO vocab_labels (kind, code, locale, label) VALUES
  ('dietary', 'veg', 'en', 'Veg'), ('dietary', 'non_veg', 'en', 'Non-veg'), ('dietary', 'egg', 'en', 'Egg'),
  ('allergen', 'gluten_cereals', 'en', 'Gluten (cereals)'), ('allergen', 'crustaceans', 'en', 'Crustaceans'),
  ('allergen', 'milk', 'en', 'Milk'), ('allergen', 'eggs', 'en', 'Eggs'), ('allergen', 'fish', 'en', 'Fish'),
  ('allergen', 'peanuts', 'en', 'Peanuts'), ('allergen', 'tree_nuts', 'en', 'Tree nuts'),
  ('allergen', 'soybeans', 'en', 'Soybeans'), ('allergen', 'sulphites', 'en', 'Sulphites'),
  ('price_label', 'half', 'en', 'Half'), ('price_label', 'full', 'en', 'Full'),
  ('price_label', 'regular', 'en', 'Regular'), ('price_label', 'large', 'en', 'Large'),
  ('price_label', 'plate', 'en', 'Plate'), ('price_label', 'single', 'en', 'Single'),
  ('price_label', 'double', 'en', 'Double');

-- Governed item content (D-10). T7 writes the 'draft' state only; the other
-- states and the approval flow arrive with T8 on the same rows.
CREATE TABLE menu_item_revisions (
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL,
  item_id          uuid NOT NULL,
  revision_no      int NOT NULL,
  based_on_revision_id uuid,
  name_en          text NOT NULL CHECK (char_length(name_en) BETWEEN 1 AND 100),
  description_en   text CHECK (char_length(description_en) <= 500),
  ingredients_en   text[] NOT NULL DEFAULT '{}',
  dietary_class    text CHECK (dietary_class IN ('veg','non_veg','egg')),   -- D-16 [C]
  jain_friendly    boolean NOT NULL DEFAULT false,   -- D-16 [C]: set only when the restaurant confirms (approval of this revision)
  vegan            boolean NOT NULL DEFAULT false,   -- D-16 [C]: same rule
  allergen_state   text NOT NULL DEFAULT 'not_provided'
                   CHECK (allergen_state IN ('contains','none_confirmed','not_provided')),   -- D-16
  allergen_codes   text[] NOT NULL DEFAULT '{}',     -- vocabulary 'allergen'
  offer_valid_from timestamptz,                      -- D-20 [C]: optional offer validity window
  offer_valid_to   timestamptz,
  CHECK (offer_valid_to IS NULL OR offer_valid_from IS NULL OR offer_valid_to > offer_valid_from),
  portion_en       text CHECK (char_length(portion_en) <= 80),
  provenance       jsonb NOT NULL DEFAULT '{}'::jsonb,   -- per field: team_entered | restaurant_provided | ai_extracted
  content_sha256   bytea NOT NULL CHECK (octet_length(content_sha256) = 32),   -- hash of canonical content; approvals reference it (D-11)
  state            text NOT NULL DEFAULT 'draft' CHECK (state IN
                   ('draft','internal_review','awaiting_approval','changes_requested','approved','superseded','discarded')),
  created_by       uuid NOT NULL REFERENCES users(id),
  editors          uuid[] NOT NULL DEFAULT '{}',     -- every user who saved the revision, once each (D-101, invariant 7)
  version          int NOT NULL DEFAULT 1,           -- optimistic concurrency of a draft save (FR-4.12)
  submitted_at     timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id),
  UNIQUE (item_id, revision_no),
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id),
  FOREIGN KEY (restaurant_id, based_on_revision_id) REFERENCES menu_item_revisions (restaurant_id, id),
  CHECK ((allergen_state = 'contains') = (cardinality(allergen_codes) > 0))
);
CREATE UNIQUE INDEX one_open_draft_per_item ON menu_item_revisions (item_id)
  WHERE state IN ('draft','internal_review','awaiting_approval','changes_requested');

ALTER TABLE menu_items ADD FOREIGN KEY (restaurant_id, approved_revision_id)
  REFERENCES menu_item_revisions (restaurant_id, id);

-- Content is immutable once a revision leaves 'draft': when the row was not a
-- draft before, or is not one after, no content column and no editor changes,
-- so one UPDATE cannot change content and leave 'draft' in the same stroke.
-- state, submitted_at and version still change, but a revision returns to
-- 'draft' only from 'internal_review' (the team returns it, doc 04 §5.1):
-- otherwise two UPDATEs, back to 'draft' and then a content change, would
-- rewrite content an approval references (D-11).
-- +goose StatementBegin
CREATE FUNCTION revision_content_immutable() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  IF NEW.state = 'draft' AND OLD.state NOT IN ('draft','internal_review') THEN
    RAISE EXCEPTION 'revision_content_immutable' USING ERRCODE = 'check_violation';
  END IF;
  IF (OLD.state <> 'draft' OR NEW.state <> 'draft') AND (
       ROW(NEW.restaurant_id, NEW.item_id, NEW.revision_no, NEW.based_on_revision_id, NEW.name_en,
           NEW.description_en, NEW.ingredients_en, NEW.dietary_class, NEW.jain_friendly, NEW.vegan,
           NEW.allergen_state, NEW.allergen_codes, NEW.offer_valid_from, NEW.offer_valid_to,
           NEW.portion_en, NEW.provenance, NEW.content_sha256, NEW.created_by, NEW.editors)
       IS DISTINCT FROM
       ROW(OLD.restaurant_id, OLD.item_id, OLD.revision_no, OLD.based_on_revision_id, OLD.name_en,
           OLD.description_en, OLD.ingredients_en, OLD.dietary_class, OLD.jain_friendly, OLD.vegan,
           OLD.allergen_state, OLD.allergen_codes, OLD.offer_valid_from, OLD.offer_valid_to,
           OLD.portion_en, OLD.provenance, OLD.content_sha256, OLD.created_by, OLD.editors)) THEN
    RAISE EXCEPTION 'revision_content_immutable' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER revision_content_immutable
  BEFORE UPDATE ON menu_item_revisions
  FOR EACH ROW EXECUTE FUNCTION revision_content_immutable();

-- The restaurant's two menu settings (doc 05 §3.2): fast update (D-44).
ALTER TABLE restaurants
  ADD COLUMN unavailable_default text NOT NULL DEFAULT 'show_as_unavailable'
    CHECK (unavailable_default IN ('hide','show_as_unavailable')),
  ADD COLUMN tax_display text NOT NULL DEFAULT 'not_specified'
    CHECK (tax_display IN ('inclusive','exclusive','not_specified'));

-- Row-level security (doc 05 §2): tenant_isolation, migrator_all and
-- readonly_read, and no internal_read.
-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['menus', 'menu_categories', 'menu_items', 'menu_item_price_entries', 'menu_item_revisions'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant_isolation ON %I TO app_tenant
      USING (restaurant_id = app_current_restaurant())
      WITH CHECK (restaurant_id = app_current_restaurant())', t);
    EXECUTE format('CREATE POLICY migrator_all ON %I TO app_migrator USING (true) WITH CHECK (true)', t);
    EXECUTE format('CREATE POLICY readonly_read ON %I FOR SELECT TO app_readonly USING (true)', t);
  END LOOP;
END
$$;
-- +goose StatementEnd

-- Grants. app_tenant and app_platform (the seed) read and write the catalog;
-- only price entries are ever deleted (a removed entry, doc 05 §3.3); items,
-- categories and revisions are archived or change state. app_public gets
-- nothing before the public read path (T11).
GRANT SELECT, INSERT, UPDATE ON menus, menu_categories, menu_items, menu_item_revisions TO app_tenant, app_platform;
GRANT SELECT, INSERT, UPDATE, DELETE ON menu_item_price_entries TO app_tenant, app_platform;
GRANT SELECT ON menus, menu_categories, menu_items, menu_item_price_entries, menu_item_revisions TO app_readonly;
GRANT SELECT ON vocab_terms, vocab_labels TO app_tenant, app_platform, app_readonly;
GRANT UPDATE (unavailable_default, tax_display) ON restaurants TO app_tenant;

-- +goose Down
REVOKE UPDATE (unavailable_default, tax_display) ON restaurants FROM app_tenant;
ALTER TABLE restaurants DROP COLUMN tax_display, DROP COLUMN unavailable_default;
ALTER TABLE menu_items DROP COLUMN approved_revision_id;
DROP TABLE menu_item_revisions;
DROP FUNCTION revision_content_immutable();
DROP TABLE vocab_labels;
DROP TABLE vocab_terms;
DROP TABLE menu_item_price_entries;
DROP TABLE menu_items;
DROP FUNCTION price_entries_rule();
DROP TABLE menu_categories;
DROP TABLE menus;
