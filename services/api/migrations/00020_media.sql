-- Uploaded files (doc 05 §3.6, D-137): a signed upload into quarantine, and
-- the clean page pictures the worker makes of a checked file. Expand-only
-- (D-75): two new tables.

-- +goose Up

CREATE TABLE media_assets (
  id                uuid PRIMARY KEY,
  restaurant_id     uuid NOT NULL REFERENCES restaurants(id),
  -- Photos widens the list.
  purpose           text NOT NULL CHECK (purpose IN ('menu_source')),
  bucket            text NOT NULL,                -- always the private bucket
  storage_key       text NOT NULL UNIQUE,
  original_filename text CHECK (char_length(original_filename) <= 255),
  detected_type     text,                         -- from the first bytes, not the client's type
  byte_size         bigint,                       -- declared at the request, the true size after the check
  sha256            bytea CHECK (octet_length(sha256) = 32),
  width             int, height int, page_count int,
  validation_state  text NOT NULL DEFAULT 'pending' CHECK (validation_state IN ('pending','valid','rejected')),
  rejection_reason  text,
  uploaded_by       uuid NOT NULL REFERENCES users(id),
  created_at        timestamptz NOT NULL DEFAULT now(),
  completed_at      timestamptz,                  -- the uploader said the file is there; the check is enqueued once
  deleted_at        timestamptz,
  UNIQUE (restaurant_id, id)
);
CREATE INDEX media_assets_sha256_idx ON media_assets (restaurant_id, sha256);

CREATE TABLE media_pages (
  restaurant_id uuid NOT NULL,
  asset_id      uuid NOT NULL,
  page_no       int  NOT NULL CHECK (page_no >= 1),
  storage_key   text NOT NULL UNIQUE,
  width         int  NOT NULL CHECK (width > 0),
  height        int  NOT NULL CHECK (height > 0),
  PRIMARY KEY (asset_id, page_no),
  FOREIGN KEY (restaurant_id, asset_id) REFERENCES media_assets (restaurant_id, id)
);
CREATE INDEX media_pages_restaurant_idx ON media_pages (restaurant_id, asset_id);

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['media_assets', 'media_pages'] LOOP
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

-- The API requests and confirms an upload; only the worker (app_platform) says
-- what a file is and makes its pages.
GRANT SELECT, INSERT ON media_assets TO app_tenant;
GRANT UPDATE (completed_at) ON media_assets TO app_tenant;
GRANT SELECT ON media_pages TO app_tenant;
GRANT SELECT, INSERT, UPDATE ON media_assets, media_pages TO app_platform;
GRANT SELECT ON media_assets, media_pages TO app_readonly;

-- +goose Down
DROP TABLE media_pages;
DROP TABLE media_assets;
