-- Tenancy (T6): the slug rules of D-02 in the database, the restaurant columns
-- the Menuly team needs, the contact details of a restaurant and the grants
-- that let the API (app_tenant) create and change restaurants (doc 05 §2,
-- §3.2). Expand-only (D-75): every new column is nullable or has a default,
-- and the T5 release neither reads nor writes any of it.
--
-- Each later restaurants column of doc 05 §3.2 arrives with the step that
-- first uses it.

-- +goose Up

ALTER TABLE restaurants
  ADD COLUMN assigned_to uuid REFERENCES users(id),   -- internal account owner (D-40)
  ADD COLUMN created_by  uuid REFERENCES users(id);
CREATE INDEX restaurants_assigned_to_idx ON restaurants (assigned_to);
CREATE INDEX restaurants_created_at_idx ON restaurants (created_at DESC, id);

-- Platform data, no restaurant_id, no RLS: the words that are never a slug
-- (doc 03 §4 item 5 [R], D-02 [C]: staging is reserved).
CREATE TABLE reserved_slugs (slug text PRIMARY KEY, reason text);
INSERT INTO reserved_slugs (slug, reason)
SELECT w, 'doc 03 §4' FROM unnest(ARRAY[
  'www', 'app', 'admin', 'api', 'q', 'static', 'assets', 'cdn', 'img', 'mail', 'email',
  'smtp', 'status', 'help', 'support', 'docs', 'blog', 'staging', 'stage', 'dev', 'test',
  'demo', 'beta', 'auth', 'login', 'account', 'billing', 'pay', 'menuly', 'security',
  'legal', 'privacy']) AS w;

-- D-02: a slug is never reused. Both functions take one advisory lock per slug
-- (held to the end of the transaction), so two transactions that claim or
-- retire the same slug run one after the other; the second sees the first's
-- committed rows because every statement of a volatile function takes a fresh
-- snapshot (READ COMMITTED). They are SECURITY DEFINER, owned by app_migrator
-- (whose migrator_all policies see every row), because the slugs they check
-- belong to other restaurants. The messages slug_reserved and slug_taken are
-- mapped to field errors by the tenancy module.
-- +goose StatementBegin
CREATE FUNCTION restaurants_slug_rules() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  IF TG_OP = 'UPDATE' AND NEW.slug = OLD.slug THEN
    RETURN NEW;
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('slug:' || NEW.slug, 0));
  IF EXISTS (SELECT 1 FROM public.reserved_slugs WHERE slug = NEW.slug) THEN
    RAISE EXCEPTION 'slug_reserved';
  END IF;
  IF EXISTS (SELECT 1 FROM public.restaurant_slug_history WHERE slug = NEW.slug)
     OR EXISTS (SELECT 1 FROM public.restaurants WHERE slug = NEW.slug AND id <> NEW.id) THEN
    RAISE EXCEPTION 'slug_taken';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION restaurant_slug_history_no_reuse() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  PERFORM pg_advisory_xact_lock(hashtextextended('slug:' || NEW.slug, 0));
  -- A restaurant may retire its own slug (it holds it until the same
  -- transaction renames it); another restaurant's current slug is never
  -- retired for it (doc 05 §3.2).
  IF EXISTS (SELECT 1 FROM public.restaurants WHERE slug = NEW.slug AND id <> NEW.restaurant_id) THEN
    RAISE EXCEPTION 'slug_taken';
  END IF;
  -- In a restaurant transaction (app_tenant writes only there) the retired
  -- slug is the restaurant's current one: never an unheld slug or a reserved
  -- word, which would become its old slug for good (a certificate and a 301).
  -- The e2e seed (app_platform, no restaurant scope) writes old slugs itself.
  IF public.app_current_restaurant() IS NOT NULL
     AND NOT EXISTS (SELECT 1 FROM public.restaurants WHERE id = NEW.restaurant_id AND slug = NEW.slug) THEN
    RAISE EXCEPTION 'slug_taken';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION restaurants_slug_rules(), restaurant_slug_history_no_reuse() FROM PUBLIC;

CREATE TRIGGER restaurants_slug_rules
  BEFORE INSERT OR UPDATE OF slug ON restaurants
  FOR EACH ROW EXECUTE FUNCTION restaurants_slug_rules();
CREATE TRIGGER restaurant_slug_history_no_reuse
  BEFORE INSERT ON restaurant_slug_history
  FOR EACH ROW EXECUTE FUNCTION restaurant_slug_history_no_reuse();

-- Contact details and address (D-44 basic fields). The description is held in
-- branding revisions and social links come with T10. Phone and WhatsApp are
-- Indian mobile numbers in E.164 form.
CREATE TABLE restaurant_profiles (
  restaurant_id uuid PRIMARY KEY REFERENCES restaurants(id),
  phone         text CHECK (phone ~ '^\+91[6-9][0-9]{9}$'),
  whatsapp      text CHECK (whatsapp ~ '^\+91[6-9][0-9]{9}$'),
  email         text CHECK (char_length(email) <= 254),
  address_line1 text CHECK (char_length(address_line1) <= 200),
  address_line2 text CHECK (char_length(address_line2) <= 200),
  locality      text CHECK (char_length(locality) <= 200),
  city          text NOT NULL DEFAULT 'Bengaluru' CHECK (char_length(city) <= 80),
  pincode       text CHECK (pincode ~ '^[1-9][0-9]{5}$'),
  maps_url      text CHECK (maps_url ~ '^https://' AND char_length(maps_url) <= 500),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  version       int NOT NULL DEFAULT 1
);

ALTER TABLE restaurant_profiles ENABLE ROW LEVEL SECURITY;
ALTER TABLE restaurant_profiles FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON restaurant_profiles TO app_tenant
  USING (restaurant_id = app_current_restaurant())
  WITH CHECK (restaurant_id = app_current_restaurant());
CREATE POLICY internal_read ON restaurant_profiles FOR SELECT TO app_tenant
  USING (app_internal_user_sees(restaurant_id));
CREATE POLICY migrator_all ON restaurant_profiles TO app_migrator USING (true) WITH CHECK (true);
CREATE POLICY readonly_read ON restaurant_profiles FOR SELECT TO app_readonly USING (true);
-- The team's list and detail read slug history across restaurants.
CREATE POLICY internal_read ON restaurant_slug_history FOR SELECT TO app_tenant
  USING (app_internal_user_sees(restaurant_id));

-- Grants. app_tenant never updates status or dashboard_access (those belong
-- to the trial and billing steps), and inserts only the columns the create
-- endpoint sets; the others take their defaults.
GRANT INSERT (id, slug, display_name, kind, assigned_to, created_by) ON restaurants TO app_tenant;
GRANT UPDATE (slug, kind, assigned_to, updated_at, version) ON restaurants TO app_tenant;
GRANT INSERT ON restaurant_slug_history TO app_tenant;
GRANT SELECT, INSERT, UPDATE ON restaurant_profiles TO app_tenant;
GRANT SELECT, INSERT, UPDATE ON restaurant_profiles TO app_platform;
GRANT SELECT ON restaurant_profiles TO app_readonly;
GRANT SELECT ON reserved_slugs TO app_tenant, app_readonly;

-- +goose Down
DROP TABLE restaurant_profiles;
DROP TRIGGER restaurant_slug_history_no_reuse ON restaurant_slug_history;
DROP TRIGGER restaurants_slug_rules ON restaurants;
DROP FUNCTION restaurant_slug_history_no_reuse();
DROP FUNCTION restaurants_slug_rules();
DROP TABLE reserved_slugs;
DROP POLICY internal_read ON restaurant_slug_history;
REVOKE INSERT ON restaurant_slug_history FROM app_tenant;
REVOKE INSERT (id, slug, display_name, kind, assigned_to, created_by) ON restaurants FROM app_tenant;
REVOKE UPDATE (slug, kind, assigned_to, updated_at, version) ON restaurants FROM app_tenant;
DROP INDEX restaurants_created_at_idx;
DROP INDEX restaurants_assigned_to_idx;
ALTER TABLE restaurants DROP COLUMN created_by, DROP COLUMN assigned_to;
