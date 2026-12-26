-- Uploads of the Photos task (doc 05 §3.6, §3.13): dish photos with their
-- small pictures, and the screenshot of a restaurant's request. Expand-only
-- (D-75): a new table, a new foreign key and checks that accept everything the
-- release before writes.

-- +goose Up

ALTER TABLE media_assets DROP CONSTRAINT media_assets_purpose_check;
ALTER TABLE media_assets ADD CONSTRAINT media_assets_purpose_check
  CHECK (purpose IN ('menu_source', 'dish_photo', 'change_request_proof'));
-- The count of a restaurant's dish photos in 24 hours (D-186).
CREATE INDEX media_assets_day_idx ON media_assets (restaurant_id, purpose, created_at);

-- The small pictures of a dish photo (D-30), made by the worker when it checks
-- the file. Publishing adds its own columns.
CREATE TABLE media_renditions (
  id            uuid PRIMARY KEY,
  restaurant_id uuid   NOT NULL,
  asset_id      uuid   NOT NULL,
  format        text   NOT NULL CHECK (format IN ('webp', 'jpeg')),
  width         int    NOT NULL CHECK (width > 0),
  height        int    NOT NULL CHECK (height > 0),
  byte_size     bigint NOT NULL CHECK (byte_size > 0),
  storage_key   text   NOT NULL UNIQUE,
  created_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (asset_id, format, width),
  FOREIGN KEY (restaurant_id, asset_id) REFERENCES media_assets (restaurant_id, id)
);
CREATE INDEX media_renditions_restaurant_idx ON media_renditions (restaurant_id, asset_id);

ALTER TABLE media_renditions ENABLE ROW LEVEL SECURITY;
ALTER TABLE media_renditions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON media_renditions TO app_tenant
  USING (restaurant_id = app_current_restaurant())
  WITH CHECK (restaurant_id = app_current_restaurant());
CREATE POLICY migrator_all ON media_renditions TO app_migrator USING (true) WITH CHECK (true);
CREATE POLICY readonly_read ON media_renditions FOR SELECT TO app_readonly USING (true);

GRANT SELECT ON media_renditions TO app_tenant, app_readonly;
GRANT SELECT, INSERT ON media_renditions TO app_platform;

ALTER TABLE change_requests ADD CONSTRAINT change_requests_screenshot_fk
  FOREIGN KEY (restaurant_id, screenshot_asset_id) REFERENCES media_assets (restaurant_id, id);

-- The Owner is told of a changed photo as of the team's other changes.
ALTER TABLE team_changes DROP CONSTRAINT team_changes_kind_check;
ALTER TABLE team_changes ADD CONSTRAINT team_changes_kind_check CHECK (kind IN
  ('text','price','availability','structure','visibility','settings','translation','languages','dietary','photo'));

-- +goose Down
-- The narrower checks come back NOT VALID, so no upload or notice made
-- meanwhile is deleted. Such a check also applies to updates: after a Down, a
-- kept row of a new purpose or kind cannot be updated.
ALTER TABLE team_changes DROP CONSTRAINT team_changes_kind_check;
ALTER TABLE team_changes ADD CONSTRAINT team_changes_kind_check CHECK (kind IN
  ('text','price','availability','structure','visibility','settings','translation','languages','dietary')) NOT VALID;
ALTER TABLE change_requests DROP CONSTRAINT change_requests_screenshot_fk;
DROP TABLE media_renditions;
DROP INDEX media_assets_day_idx;
ALTER TABLE media_assets DROP CONSTRAINT media_assets_purpose_check;
ALTER TABLE media_assets ADD CONSTRAINT media_assets_purpose_check CHECK (purpose IN ('menu_source')) NOT VALID;
