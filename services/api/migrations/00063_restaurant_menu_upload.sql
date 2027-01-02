-- +goose Up
-- The restaurant's own menu upload (D-116, D-137): an import belongs to the
-- side that made it, a person can type a dish's diet and allergens while
-- checking, and the restaurant's files have a purpose of their own.
ALTER TABLE menu_imports ADD COLUMN side text NOT NULL DEFAULT 'team'
  CONSTRAINT menu_imports_side_check CHECK (side IN ('team','restaurant'));
ALTER TABLE menu_import_rows ADD COLUMN dietary jsonb; -- typed by an Owner or Manager; NULL: none
ALTER TABLE menu_import_rows ADD CONSTRAINT menu_import_rows_dietary_item CHECK (dietary IS NULL OR kind = 'item');

ALTER TABLE media_assets DROP CONSTRAINT media_assets_purpose_check;
ALTER TABLE media_assets ADD CONSTRAINT media_assets_purpose_check
  CHECK (purpose IN ('menu_source', 'menu_source_own', 'dish_photo', 'change_request_proof', 'logo', 'cover'));

-- +goose Down
-- The narrower check comes back NOT VALID, so no upload made meanwhile is
-- deleted.
ALTER TABLE media_assets DROP CONSTRAINT media_assets_purpose_check;
ALTER TABLE media_assets ADD CONSTRAINT media_assets_purpose_check
  CHECK (purpose IN ('menu_source', 'dish_photo', 'change_request_proof', 'logo', 'cover')) NOT VALID;
ALTER TABLE menu_import_rows DROP CONSTRAINT menu_import_rows_dietary_item;
ALTER TABLE menu_import_rows DROP COLUMN dietary;
ALTER TABLE menu_imports DROP COLUMN side;
