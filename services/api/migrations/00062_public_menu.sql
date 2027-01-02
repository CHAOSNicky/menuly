-- The restaurant's permanent QR code and the search engine setting (D-03,
-- D-34; doc 05 §3.2). Expand-only (D-75): two columns with defaults, so the
-- release before keeps working and makes restaurants that have a code.

-- +goose Up

-- The default is worked out for each row, so every restaurant gets its own
-- code. The first 12 digits of a version 4 UUID are random; 0, 1, 8 and 9 are
-- not in the code's alphabet (a-z, 2-7). The code opens a public page, so it
-- need not be secret.
ALTER TABLE restaurants
  ADD COLUMN qr_code text NOT NULL UNIQUE
    DEFAULT translate(left(replace(gen_random_uuid()::text, '-', ''), 12), '0189', 'ghij')
    CHECK (qr_code ~ '^[a-z2-7]{12}$'),
  ADD COLUMN search_indexable boolean NOT NULL DEFAULT true;

-- What the public page needs to know: a search engine lists only a real
-- restaurant's menu that has the setting on. app_public reads this and not the
-- restaurant's kind.
ALTER TABLE restaurants
  ADD COLUMN listed_in_search boolean GENERATED ALWAYS AS (search_indexable AND kind = 'pilot') STORED;

GRANT SELECT (qr_code, listed_in_search) ON restaurants TO app_public;
GRANT UPDATE (search_indexable) ON restaurants TO app_tenant;

-- A printed code outlives everything. app_platform may update every column of
-- restaurants, so a trigger refuses a new code.
-- +goose StatementBegin
CREATE FUNCTION restaurant_qr_code_is_permanent() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  IF NEW.qr_code IS DISTINCT FROM OLD.qr_code THEN
    RAISE EXCEPTION 'qr_code_is_permanent' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER restaurant_qr_code_is_permanent BEFORE UPDATE OF qr_code ON restaurants
  FOR EACH ROW EXECUTE FUNCTION restaurant_qr_code_is_permanent();

-- +goose Down
DROP TRIGGER restaurant_qr_code_is_permanent ON restaurants;
DROP FUNCTION restaurant_qr_code_is_permanent();
ALTER TABLE restaurants DROP COLUMN listed_in_search, DROP COLUMN qr_code, DROP COLUMN search_indexable;
