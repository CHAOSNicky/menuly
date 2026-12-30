-- Versions of the live menu (doc 05 §3.8; D-62, D-63, D-116, D-143, D-197):
-- the publications, the rows each holds from one version to another, the public
-- documents made of them and the public copies of pictures. Expand-only (D-75):
-- new tables, nullable columns and a wider check. The release before writes
-- none of it.

-- +goose Up

-- One row for each version of the live menu. It never changes.
CREATE TABLE publications (
  restaurant_id        uuid NOT NULL REFERENCES restaurants(id),
  version_no           int  NOT NULL CHECK (version_no >= 1),
  kind                 text NOT NULL CHECK (kind IN ('first','save','restore')),
  actor_user_id        uuid NOT NULL REFERENCES users(id),
  change_request_id    uuid,
  restored_from        int,
  branding_revision_id uuid,
  changes              jsonb NOT NULL,          -- counts and IDs, no text of the menu
  created_at           timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (restaurant_id, version_no),
  FOREIGN KEY (restaurant_id, change_request_id) REFERENCES change_requests (restaurant_id, id),
  FOREIGN KEY (restaurant_id, restored_from) REFERENCES publications (restaurant_id, version_no),
  FOREIGN KEY (restaurant_id, branding_revision_id) REFERENCES branding_revisions (restaurant_id, id),
  CHECK ((kind = 'restore') = (restored_from IS NOT NULL)),
  CHECK (restored_from < version_no)
);

-- A dish, a category or a translation as versions hold it: from the version
-- that brought the row to the first version without it (to_version; NULL while
-- the newest version has it).
--
-- publication_items.category_id and publication_translations.translation_id
-- have no foreign key: its check would lock a category or a translation that
-- another Save holds while that Save waits for the publish lock. Rows of both
-- are never deleted; menu_items checks the category, and a translation's ID is
-- copied from its table in the statement that writes it.
-- The other keys stay: a gap left by an older release (D-75) is closed once.
CREATE TABLE publication_items (
  restaurant_id    uuid NOT NULL,
  item_id          uuid NOT NULL,
  from_version     int  NOT NULL,
  to_version       int,
  revision_id      uuid NOT NULL,
  photo_version_id uuid,
  category_id      uuid NOT NULL,
  sort_order       int  NOT NULL,
  PRIMARY KEY (restaurant_id, item_id, from_version),
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id),
  FOREIGN KEY (restaurant_id, revision_id) REFERENCES menu_item_revisions (restaurant_id, id),
  FOREIGN KEY (restaurant_id, photo_version_id) REFERENCES photo_versions (restaurant_id, id),
  FOREIGN KEY (restaurant_id, from_version) REFERENCES publications (restaurant_id, version_no),
  FOREIGN KEY (restaurant_id, to_version) REFERENCES publications (restaurant_id, version_no),
  CHECK (to_version > from_version)
);
CREATE UNIQUE INDEX one_open_publication_item ON publication_items (restaurant_id, item_id) WHERE to_version IS NULL;

CREATE TABLE publication_categories (
  restaurant_id uuid NOT NULL,
  category_id   uuid NOT NULL,
  from_version  int  NOT NULL,
  to_version    int,
  name_en       text NOT NULL,
  sort_order    int  NOT NULL,
  PRIMARY KEY (restaurant_id, category_id, from_version),
  FOREIGN KEY (restaurant_id, category_id) REFERENCES menu_categories (restaurant_id, id),
  FOREIGN KEY (restaurant_id, from_version) REFERENCES publications (restaurant_id, version_no),
  FOREIGN KEY (restaurant_id, to_version) REFERENCES publications (restaurant_id, version_no),
  CHECK (to_version > from_version)
);
CREATE UNIQUE INDEX one_open_publication_category ON publication_categories (restaurant_id, category_id)
  WHERE to_version IS NULL;

CREATE TABLE publication_translations (
  restaurant_id  uuid NOT NULL,
  translation_id uuid NOT NULL,
  locale         text NOT NULL CHECK (locale IN ('kn','hi','ta')),
  subject_type   text NOT NULL CHECK (subject_type IN ('item','category_name','price_label_custom','restaurant')),
  subject_key    text NOT NULL,                 -- translations.subject_key
  from_version   int  NOT NULL,
  to_version     int,
  PRIMARY KEY (restaurant_id, subject_type, subject_key, locale, from_version),
  FOREIGN KEY (restaurant_id, from_version) REFERENCES publications (restaurant_id, version_no),
  FOREIGN KEY (restaurant_id, to_version) REFERENCES publications (restaurant_id, version_no),
  CHECK (to_version > from_version)
);
CREATE UNIQUE INDEX one_open_publication_translation ON publication_translations (restaurant_id, subject_type, subject_key, locale)
  WHERE to_version IS NULL;

-- A row is closed once. The grants let nothing else of it change.
-- +goose StatementBegin
CREATE FUNCTION publication_row_closes_once() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  IF OLD.to_version IS NOT NULL THEN
    RAISE EXCEPTION 'publication_row_closed' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER publication_row_closes_once BEFORE UPDATE ON publication_items
  FOR EACH ROW EXECUTE FUNCTION publication_row_closes_once();
CREATE TRIGGER publication_row_closes_once BEFORE UPDATE ON publication_categories
  FOR EACH ROW EXECUTE FUNCTION publication_row_closes_once();
CREATE TRIGGER publication_row_closes_once BEFORE UPDATE ON publication_translations
  FOR EACH ROW EXECUTE FUNCTION publication_row_closes_once();

-- What diners receive, made by the worker from one version and today's prices.
CREATE TABLE public_snapshots (
  id              uuid PRIMARY KEY,
  restaurant_id   uuid NOT NULL REFERENCES restaurants(id),
  version_no      int  NOT NULL,
  trigger         text NOT NULL CHECK (trigger IN ('publish','change','restore','scheduled')),
  source_event_id uuid,                         -- the audit event of the change that asked
  schema_version  int  NOT NULL CHECK (schema_version >= 1),
  document        jsonb NOT NULL,               -- public fields only
  sha256          bytea NOT NULL CHECK (octet_length(sha256) = 32),
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, version_no) REFERENCES publications (restaurant_id, version_no)
);
CREATE INDEX public_snapshots_history_idx ON public_snapshots (restaurant_id, created_at DESC);

-- The live menu of a restaurant: the pointer to its document and how the last
-- render went. Only the worker writes it, so no Save holds it.
CREATE TABLE public_menus (
  restaurant_id      uuid PRIMARY KEY REFERENCES restaurants(id),
  snapshot_id        uuid,
  version_no         int,
  first_published_at timestamptz,
  checked_at         timestamptz,
  failed_at          timestamptz,
  failed_code        text CHECK (char_length(failed_code) BETWEEN 1 AND 100),
  FOREIGN KEY (restaurant_id, snapshot_id) REFERENCES public_snapshots (restaurant_id, id),
  FOREIGN KEY (restaurant_id, version_no) REFERENCES publications (restaurant_id, version_no)
);

-- The trial counts from the first publication (D-05), so its time is set once
-- (doc 04 invariant 9).
-- +goose StatementBegin
CREATE FUNCTION first_published_set_once() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  IF OLD.first_published_at IS NOT NULL AND NEW.first_published_at IS DISTINCT FROM OLD.first_published_at THEN
    RAISE EXCEPTION 'first_published_set_once' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER first_published_set_once BEFORE UPDATE ON public_menus
  FOR EACH ROW EXECUTE FUNCTION first_published_set_once();

-- The public copy of a small picture: its name under media/published/, when it
-- was copied and since when no live menu has used it.
ALTER TABLE media_renditions
  ADD COLUMN published_name text UNIQUE,
  ADD COLUMN published_at   timestamptz,
  ADD COLUMN unused_since   timestamptz;

ALTER TABLE team_changes DROP CONSTRAINT team_changes_kind_check;
ALTER TABLE team_changes ADD CONSTRAINT team_changes_kind_check CHECK (kind IN
  ('text','price','availability','structure','visibility','settings','translation','languages','dietary','photo','branding','restored','contacts'));

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['publications', 'publication_items', 'publication_categories', 'publication_translations',
      'public_snapshots', 'public_menus'] LOOP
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

-- The public read path sees every pointer, and of the documents only the ones
-- a restaurant points to.
CREATE POLICY public_read ON public_menus FOR SELECT TO app_public USING (true);
CREATE POLICY public_current ON public_snapshots FOR SELECT TO app_public
  USING (EXISTS (SELECT 1 FROM public_menus m
                 WHERE m.restaurant_id = public_snapshots.restaurant_id AND m.snapshot_id = public_snapshots.id));

-- The API writes versions and closes their rows. The worker (app_platform)
-- reads them and what they name, and alone writes the public documents, the
-- pointer and the public copies of pictures.
GRANT SELECT, INSERT ON publications, publication_items, publication_categories, publication_translations TO app_tenant;
GRANT UPDATE (to_version) ON publication_items, publication_categories, publication_translations TO app_tenant;
GRANT SELECT ON public_menus TO app_tenant;
GRANT SELECT ON publications, publication_items, publication_categories, publication_translations,
  photo_versions, branding_revisions TO app_platform;
GRANT SELECT, INSERT, UPDATE, DELETE ON public_snapshots, public_menus TO app_platform;
GRANT UPDATE (published_name, published_at, unused_since) ON media_renditions TO app_platform;
GRANT SELECT (restaurant_id, snapshot_id) ON public_menus TO app_public;
GRANT SELECT (id, restaurant_id, sha256, document) ON public_snapshots TO app_public;
GRANT SELECT ON publications, publication_items, publication_categories, publication_translations,
  public_snapshots, public_menus TO app_readonly;

-- +goose Down
-- The narrower check comes back NOT VALID, so no notice made meanwhile is
-- deleted.
REVOKE SELECT ON photo_versions, branding_revisions FROM app_platform;
ALTER TABLE team_changes DROP CONSTRAINT team_changes_kind_check;
ALTER TABLE team_changes ADD CONSTRAINT team_changes_kind_check CHECK (kind IN
  ('text','price','availability','structure','visibility','settings','translation','languages','dietary','photo','branding')) NOT VALID;
REVOKE UPDATE (published_name, published_at, unused_since) ON media_renditions FROM app_platform;
ALTER TABLE media_renditions DROP COLUMN published_name, DROP COLUMN published_at, DROP COLUMN unused_since;
DROP POLICY public_current ON public_snapshots;           -- it reads public_menus
DROP TABLE public_menus;
DROP TABLE public_snapshots;
DROP TABLE publication_translations;
DROP TABLE publication_categories;
DROP TABLE publication_items;
DROP TABLE publications;
DROP FUNCTION publication_row_closes_once();
DROP FUNCTION first_published_set_once();
