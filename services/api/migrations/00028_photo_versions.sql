-- The photo of a dish as governed content (doc 05 §3.6; D-66, D-99, D-116,
-- D-143, D-144, D-183): its versions, the approved one of each dish, and the
-- rules the database keeps. Expand-only (D-75): a new table, a nullable column
-- and triggers. The release before writes no photo; of the triggers, only the
-- one on menu_items fires for it, on each new dish, and returns at once.

-- +goose Up

-- A version of a dish's photo. A photo is confirmed by a person (who, when and
-- how, D-183) and every approved version has that confirmation.
CREATE TABLE photo_versions (
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL,
  item_id          uuid NOT NULL,
  version_no       int  NOT NULL CHECK (version_no >= 1),
  source           text NOT NULL CHECK (source IN ('restaurant_original', 'ai_generated')),  -- D-99, D-119: never shown
  source_asset_id  uuid NOT NULL,                -- the photo as received, or the AI image (D-66)
  edited_asset_id  uuid,                         -- the edited photo, when the team changed it
  content_sha256   bytea NOT NULL CHECK (octet_length(content_sha256) = 32),  -- the shown file; approvals reference it
  integrity_checklist jsonb NOT NULL,
  state            text NOT NULL CHECK (state IN ('waiting', 'changes_requested', 'approved', 'superseded')),
  review_comment   text CHECK (char_length(review_comment) <= 1000),
  confirmed_by     uuid REFERENCES users(id),
  confirmed_at     timestamptz,
  confirmed_via    text CHECK (confirmed_via IN ('in_app', 'onboarding_approval', 'change_request')),
  created_by       uuid NOT NULL REFERENCES users(id),
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id),
  UNIQUE (item_id, version_no),
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id),
  FOREIGN KEY (restaurant_id, source_asset_id) REFERENCES media_assets (restaurant_id, id),
  FOREIGN KEY (restaurant_id, edited_asset_id) REFERENCES media_assets (restaurant_id, id),
  CHECK ((confirmed_by IS NULL) = (confirmed_at IS NULL) AND (confirmed_by IS NULL) = (confirmed_via IS NULL)),
  CHECK (state <> 'approved' OR confirmed_by IS NOT NULL)
);
CREATE INDEX photo_versions_item_idx ON photo_versions (restaurant_id, item_id);
CREATE UNIQUE INDEX one_open_photo_per_item ON photo_versions (item_id) WHERE state IN ('waiting', 'changes_requested');
CREATE UNIQUE INDEX one_approved_photo_per_item ON photo_versions (item_id) WHERE state = 'approved';

-- A version is evidence of what was confirmed: only its state and comment
-- change, and its confirmation is set once.
-- +goose StatementBegin
CREATE FUNCTION photo_version_frozen() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  IF ROW(NEW.id, NEW.restaurant_id, NEW.item_id, NEW.version_no, NEW.source, NEW.source_asset_id, NEW.edited_asset_id,
         NEW.content_sha256, NEW.integrity_checklist, NEW.created_by, NEW.created_at)
     IS DISTINCT FROM
     ROW(OLD.id, OLD.restaurant_id, OLD.item_id, OLD.version_no, OLD.source, OLD.source_asset_id, OLD.edited_asset_id,
         OLD.content_sha256, OLD.integrity_checklist, OLD.created_by, OLD.created_at)
     OR (OLD.confirmed_by IS NOT NULL AND ROW(NEW.confirmed_by, NEW.confirmed_at, NEW.confirmed_via)
         IS DISTINCT FROM ROW(OLD.confirmed_by, OLD.confirmed_at, OLD.confirmed_via)) THEN
    RAISE EXCEPTION 'photo_version_frozen' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER photo_version_frozen BEFORE UPDATE ON photo_versions
  FOR EACH ROW EXECUTE FUNCTION photo_version_frozen();

ALTER TABLE menu_items ADD COLUMN approved_photo_version_id uuid;
ALTER TABLE menu_items ADD FOREIGN KEY (restaurant_id, approved_photo_version_id)
  REFERENCES photo_versions (restaurant_id, id);

-- At commit, every approved_photo_version_id names an approved version of the
-- same dish and restaurant: the rule of approved_revision_rule (migration
-- 00010), with the same locking reads.
-- +goose StatementBegin
CREATE FUNCTION approved_photo_rule() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
DECLARE
  target uuid;
  pointer uuid;
  rid uuid;
BEGIN
  IF TG_TABLE_NAME = 'menu_items' THEN
    target := NEW.id;
  ELSE
    target := NEW.item_id;
  END IF;
  SELECT approved_photo_version_id, restaurant_id INTO pointer, rid FROM menu_items WHERE id = target FOR SHARE;
  IF NOT FOUND OR pointer IS NULL THEN
    RETURN NULL;
  END IF;
  PERFORM 1 FROM photo_versions
    WHERE id = pointer AND item_id = target AND restaurant_id = rid AND state = 'approved' FOR SHARE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'approved_photo_rule' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER approved_photo_rule_item
  AFTER INSERT OR UPDATE OF approved_photo_version_id ON menu_items
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION approved_photo_rule();
CREATE CONSTRAINT TRIGGER approved_photo_rule_version
  AFTER UPDATE OF state ON photo_versions
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION approved_photo_rule();

-- Row-level security as menu_item_revisions.
ALTER TABLE photo_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE photo_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON photo_versions TO app_tenant
  USING (restaurant_id = app_current_restaurant())
  WITH CHECK (restaurant_id = app_current_restaurant());
CREATE POLICY migrator_all ON photo_versions TO app_migrator USING (true) WITH CHECK (true);
CREATE POLICY readonly_read ON photo_versions FOR SELECT TO app_readonly USING (true);

-- The API alone writes versions; the worker (app_platform) has no part in them.
GRANT SELECT, INSERT, UPDATE ON photo_versions TO app_tenant;
GRANT SELECT ON photo_versions TO app_readonly;

-- +goose Down
-- The versions go with their table. Targets and approvals of photos stay, as
-- the record of what was asked and agreed.
DROP TRIGGER approved_photo_rule_version ON photo_versions;
DROP TRIGGER approved_photo_rule_item ON menu_items;
DROP FUNCTION approved_photo_rule();
ALTER TABLE menu_items DROP COLUMN approved_photo_version_id;
DROP TABLE photo_versions;
DROP FUNCTION photo_version_frozen();
