-- Branding as governed content (doc 05 §3.3; D-116, D-143, D-144, D-190 to
-- D-194): the menu designs, a restaurant's branding versions, the approved one
-- and the name it gives the restaurant. Expand-only (D-75): new tables, a
-- nullable column, a wider grant and wider checks. The release before writes
-- neither a display name nor branding, so the new triggers never fire for it.

-- +goose Up

-- The menu designs: platform data, the same for every restaurant.
CREATE TABLE menu_templates (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  key        text NOT NULL UNIQUE,
  name       text NOT NULL,
  status     text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'retired')),
  sort_order int  NOT NULL DEFAULT 0
);
INSERT INTO menu_templates (key, name, sort_order) VALUES ('ember', 'Ember', 1), ('blossom', 'Blossom', 2);
GRANT SELECT ON menu_templates TO app_tenant, app_platform, app_readonly;

-- A version of a restaurant's branding. States and frozen content are those of
-- photo_versions (migration 00028).
CREATE TABLE branding_revisions (
  id             uuid PRIMARY KEY,
  restaurant_id  uuid NOT NULL REFERENCES restaurants(id),
  revision_no    int  NOT NULL CHECK (revision_no >= 1),
  template_key   text NOT NULL REFERENCES menu_templates(key),
  display_name   text NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 120),
  slogan_en      text CHECK (char_length(slogan_en) <= 60),
  description_en text CHECK (char_length(description_en) <= 600),
  main_colour    text CHECK (main_colour ~ '^#[0-9a-f]{6}$'),
  accent_colour  text CHECK (accent_colour ~ '^#[0-9a-f]{6}$'),
  effects        boolean NOT NULL,
  logo_asset_id  uuid,
  cover_asset_id uuid,
  google_rating  numeric(2,1) CHECK (google_rating BETWEEN 1.0 AND 5.0),
  google_reviews int  CHECK (google_reviews >= 1),
  content_sha256 bytea NOT NULL CHECK (octet_length(content_sha256) = 32),  -- approvals reference it (D-11)
  state          text NOT NULL CHECK (state IN ('waiting', 'changes_requested', 'approved', 'superseded')),
  review_comment text CHECK (char_length(review_comment) <= 1000),
  confirmed_by   uuid REFERENCES users(id),
  confirmed_at   timestamptz,
  confirmed_via  text CHECK (confirmed_via IN ('in_app', 'onboarding_approval', 'change_request')),
  created_by     uuid NOT NULL REFERENCES users(id),
  created_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id),
  UNIQUE (restaurant_id, revision_no),
  FOREIGN KEY (restaurant_id, logo_asset_id) REFERENCES media_assets (restaurant_id, id),
  FOREIGN KEY (restaurant_id, cover_asset_id) REFERENCES media_assets (restaurant_id, id),
  CHECK ((google_rating IS NULL) = (google_reviews IS NULL)),
  CHECK ((confirmed_by IS NULL) = (confirmed_at IS NULL) AND (confirmed_by IS NULL) = (confirmed_via IS NULL)),
  CHECK (state <> 'approved' OR confirmed_by IS NOT NULL)
);
CREATE UNIQUE INDEX one_open_branding ON branding_revisions (restaurant_id) WHERE state IN ('waiting', 'changes_requested');
CREATE UNIQUE INDEX one_approved_branding ON branding_revisions (restaurant_id) WHERE state = 'approved';

-- A version is evidence of what was confirmed: only its state and comment
-- change, and its confirmation is set once.
-- +goose StatementBegin
CREATE FUNCTION branding_revision_frozen() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  IF ROW(NEW.id, NEW.restaurant_id, NEW.revision_no, NEW.template_key, NEW.display_name, NEW.slogan_en, NEW.description_en,
         NEW.main_colour, NEW.accent_colour, NEW.effects, NEW.logo_asset_id, NEW.cover_asset_id, NEW.google_rating,
         NEW.google_reviews, NEW.content_sha256, NEW.created_by, NEW.created_at)
     IS DISTINCT FROM
     ROW(OLD.id, OLD.restaurant_id, OLD.revision_no, OLD.template_key, OLD.display_name, OLD.slogan_en, OLD.description_en,
         OLD.main_colour, OLD.accent_colour, OLD.effects, OLD.logo_asset_id, OLD.cover_asset_id, OLD.google_rating,
         OLD.google_reviews, OLD.content_sha256, OLD.created_by, OLD.created_at)
     OR (OLD.confirmed_by IS NOT NULL AND ROW(NEW.confirmed_by, NEW.confirmed_at, NEW.confirmed_via)
         IS DISTINCT FROM ROW(OLD.confirmed_by, OLD.confirmed_at, OLD.confirmed_via)) THEN
    RAISE EXCEPTION 'branding_revision_frozen' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER branding_revision_frozen BEFORE UPDATE ON branding_revisions
  FOR EACH ROW EXECUTE FUNCTION branding_revision_frozen();

ALTER TABLE restaurants ADD COLUMN approved_branding_revision_id uuid;
ALTER TABLE restaurants ADD FOREIGN KEY (id, approved_branding_revision_id)
  REFERENCES branding_revisions (restaurant_id, id);

-- At commit, approved_branding_revision_id names an approved version of the
-- restaurant, and the API (app_tenant) changes the name or the pointer only to
-- the name of that version. A migration may still backfill names.
-- +goose StatementBegin
CREATE FUNCTION approved_branding_rule() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
DECLARE
  rid uuid;
  pointer uuid;
  shown text;
  approved text;
  named boolean := false;
BEGIN
  IF TG_TABLE_NAME = 'restaurants' THEN
    rid := NEW.id;
    named := current_user = 'app_tenant' AND ROW(NEW.display_name, NEW.approved_branding_revision_id)
      IS DISTINCT FROM ROW(OLD.display_name, OLD.approved_branding_revision_id);
  ELSE
    rid := NEW.restaurant_id;
  END IF;
  SELECT approved_branding_revision_id, display_name INTO pointer, shown FROM restaurants WHERE id = rid FOR SHARE;
  IF NOT FOUND THEN
    RETURN NULL;
  END IF;
  IF pointer IS NOT NULL THEN
    SELECT display_name INTO approved FROM branding_revisions
      WHERE id = pointer AND restaurant_id = rid AND state = 'approved' FOR SHARE;
    IF NOT FOUND THEN
      RAISE EXCEPTION 'approved_branding_rule' USING ERRCODE = 'check_violation';
    END IF;
  END IF;
  IF named AND (pointer IS NULL OR shown IS DISTINCT FROM approved) THEN
    RAISE EXCEPTION 'approved_branding_name' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER approved_branding_rule_restaurant
  AFTER UPDATE OF display_name, approved_branding_revision_id ON restaurants
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION approved_branding_rule();
CREATE CONSTRAINT TRIGGER approved_branding_rule_version
  AFTER UPDATE OF state ON branding_revisions
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION approved_branding_rule();

ALTER TABLE branding_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE branding_revisions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON branding_revisions TO app_tenant
  USING (restaurant_id = app_current_restaurant())
  WITH CHECK (restaurant_id = app_current_restaurant());
CREATE POLICY migrator_all ON branding_revisions TO app_migrator USING (true) WITH CHECK (true);
CREATE POLICY readonly_read ON branding_revisions FOR SELECT TO app_readonly USING (true);

GRANT SELECT, INSERT, UPDATE ON branding_revisions TO app_tenant;
GRANT SELECT ON branding_revisions TO app_readonly;
GRANT UPDATE (display_name, approved_branding_revision_id) ON restaurants TO app_tenant;

-- A logo and a cover are uploads of their own purposes, and the Owner is told
-- of the team's change of the branding.
ALTER TABLE media_assets DROP CONSTRAINT media_assets_purpose_check;
ALTER TABLE media_assets ADD CONSTRAINT media_assets_purpose_check
  CHECK (purpose IN ('menu_source', 'dish_photo', 'change_request_proof', 'logo', 'cover'));
ALTER TABLE team_changes DROP CONSTRAINT team_changes_kind_check;
ALTER TABLE team_changes ADD CONSTRAINT team_changes_kind_check CHECK (kind IN
  ('text','price','availability','structure','visibility','settings','translation','languages','dietary','photo','branding'));

-- +goose Down
-- The narrower checks come back NOT VALID, so no upload or notice made
-- meanwhile is deleted. Display names stay as they are.
ALTER TABLE team_changes DROP CONSTRAINT team_changes_kind_check;
ALTER TABLE team_changes ADD CONSTRAINT team_changes_kind_check CHECK (kind IN
  ('text','price','availability','structure','visibility','settings','translation','languages','dietary','photo')) NOT VALID;
ALTER TABLE media_assets DROP CONSTRAINT media_assets_purpose_check;
ALTER TABLE media_assets ADD CONSTRAINT media_assets_purpose_check
  CHECK (purpose IN ('menu_source', 'dish_photo', 'change_request_proof')) NOT VALID;
REVOKE UPDATE (display_name, approved_branding_revision_id) ON restaurants FROM app_tenant;
DROP TRIGGER approved_branding_rule_version ON branding_revisions;
DROP TRIGGER approved_branding_rule_restaurant ON restaurants;
DROP FUNCTION approved_branding_rule();
ALTER TABLE restaurants DROP COLUMN approved_branding_revision_id;
DROP TABLE branding_revisions;
DROP FUNCTION branding_revision_frozen();
DROP TABLE menu_templates;
