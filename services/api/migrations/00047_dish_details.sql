-- The details of a dish (D-191): cooking time, spice level, how many it serves,
-- calories, a mark and "Pairs well with". They are part of the governed content
-- of a revision. Expand-only (D-75): nullable columns and a new table. The
-- release before neither reads nor writes them.

-- +goose Up

ALTER TABLE menu_item_revisions
  ADD COLUMN cook_minutes  smallint CHECK (cook_minutes BETWEEN 1 AND 240),
  ADD COLUMN spice_level   smallint CHECK (spice_level BETWEEN 1 AND 5),
  ADD COLUMN serves_min    smallint CHECK (serves_min BETWEEN 1 AND 50),
  ADD COLUMN serves_max    smallint CHECK (serves_max BETWEEN 1 AND 50),
  ADD COLUMN calories_kcal int      CHECK (calories_kcal BETWEEN 1 AND 5000),
  ADD COLUMN highlight     text     CHECK (highlight IN ('bestseller', 'top_pick'));
ALTER TABLE menu_item_revisions ADD CONSTRAINT menu_item_revisions_serves
  CHECK ((serves_min IS NULL) = (serves_max IS NULL) AND serves_min <= serves_max);

-- "Pairs well with": at most three dishes of the menu, in order. A dish
-- archived later keeps its row, which is what was approved; reads leave it out.
CREATE TABLE menu_item_revision_pairs (
  restaurant_id uuid     NOT NULL,
  revision_id   uuid     NOT NULL,
  position      smallint NOT NULL CHECK (position BETWEEN 1 AND 3),
  item_id       uuid     NOT NULL,
  PRIMARY KEY (revision_id, position),
  UNIQUE (revision_id, item_id),
  FOREIGN KEY (restaurant_id, revision_id) REFERENCES menu_item_revisions (restaurant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id)
);

-- The rows change only while the revision is a draft, as its offers do.
CREATE TRIGGER revision_pair_immutable
  BEFORE INSERT OR UPDATE OR DELETE ON menu_item_revision_pairs
  FOR EACH ROW EXECUTE FUNCTION revision_offer_immutable();

ALTER TABLE menu_item_revision_pairs ENABLE ROW LEVEL SECURITY;
ALTER TABLE menu_item_revision_pairs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON menu_item_revision_pairs TO app_tenant
  USING (restaurant_id = app_current_restaurant())
  WITH CHECK (restaurant_id = app_current_restaurant());
CREATE POLICY migrator_all ON menu_item_revision_pairs TO app_migrator USING (true) WITH CHECK (true);
CREATE POLICY readonly_read ON menu_item_revision_pairs FOR SELECT TO app_readonly USING (true);

GRANT SELECT, INSERT, DELETE ON menu_item_revision_pairs TO app_tenant, app_platform;
GRANT SELECT ON menu_item_revision_pairs TO app_readonly;

-- Migration 00009's rule, with the details among the content columns.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION revision_content_immutable() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  IF NEW.state = 'draft' AND OLD.state NOT IN ('draft','internal_review') THEN
    RAISE EXCEPTION 'revision_content_immutable' USING ERRCODE = 'check_violation';
  END IF;
  IF (OLD.state <> 'draft' OR NEW.state <> 'draft') AND (
       ROW(NEW.restaurant_id, NEW.item_id, NEW.revision_no, NEW.based_on_revision_id, NEW.name_en,
           NEW.description_en, NEW.ingredients_en, NEW.dietary_class, NEW.jain_friendly, NEW.vegan,
           NEW.allergen_state, NEW.allergen_codes, NEW.offer_valid_from, NEW.offer_valid_to,
           NEW.portion_en, NEW.provenance, NEW.content_sha256, NEW.created_by, NEW.editors,
           NEW.cook_minutes, NEW.spice_level, NEW.serves_min, NEW.serves_max, NEW.calories_kcal, NEW.highlight)
       IS DISTINCT FROM
       ROW(OLD.restaurant_id, OLD.item_id, OLD.revision_no, OLD.based_on_revision_id, OLD.name_en,
           OLD.description_en, OLD.ingredients_en, OLD.dietary_class, OLD.jain_friendly, OLD.vegan,
           OLD.allergen_state, OLD.allergen_codes, OLD.offer_valid_from, OLD.offer_valid_to,
           OLD.portion_en, OLD.provenance, OLD.content_sha256, OLD.created_by, OLD.editors,
           OLD.cook_minutes, OLD.spice_level, OLD.serves_min, OLD.serves_max, OLD.calories_kcal, OLD.highlight)) THEN
    RAISE EXCEPTION 'revision_content_immutable' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION revision_content_immutable() RETURNS trigger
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
DROP TABLE menu_item_revision_pairs;
ALTER TABLE menu_item_revisions DROP CONSTRAINT menu_item_revisions_serves;
ALTER TABLE menu_item_revisions DROP COLUMN cook_minutes, DROP COLUMN spice_level, DROP COLUMN serves_min,
  DROP COLUMN serves_max, DROP COLUMN calories_kcal, DROP COLUMN highlight;
