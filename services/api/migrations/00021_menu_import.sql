-- The import of a printed menu (doc 05 §3.7, D-137): the reading of its pages
-- and the rows a person checks. Expand-only (D-75): six new tables.

-- +goose Up

CREATE TABLE menu_imports (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  state         text NOT NULL DEFAULT 'uploaded'
                CHECK (state IN ('uploaded','reading','ready','failed','applied','discarded')),
  -- The languages the menu needs; English is the base text (D-17).
  locales       text[] NOT NULL CHECK (locales <@ ARRAY['en','kn','hi','ta'] AND 'en' = ANY (locales)),
  created_by    uuid NOT NULL REFERENCES users(id),
  created_at    timestamptz NOT NULL DEFAULT now(),
  applied_at    timestamptz,
  applied_by    uuid REFERENCES users(id),
  -- Set while the translating job runs; a time in the past means it stopped.
  translate_until timestamptz,
  translate_error text,
  UNIQUE (restaurant_id, id)
);
CREATE INDEX menu_imports_recent_idx ON menu_imports (restaurant_id, created_at DESC);

CREATE TABLE menu_import_sources (
  restaurant_id uuid NOT NULL,
  import_id     uuid NOT NULL,
  asset_id      uuid NOT NULL,
  sort_order    int  NOT NULL,
  PRIMARY KEY (import_id, asset_id),
  FOREIGN KEY (restaurant_id, import_id) REFERENCES menu_imports (restaurant_id, id),
  FOREIGN KEY (restaurant_id, asset_id) REFERENCES media_assets (restaurant_id, id)
);
CREATE INDEX menu_import_sources_restaurant_idx ON menu_import_sources (restaurant_id, import_id);

-- One row per page to read, so that one failed page is sent again alone.
CREATE TABLE menu_import_pages (
  restaurant_id uuid NOT NULL,
  import_id     uuid NOT NULL,
  seq           int  NOT NULL CHECK (seq >= 1),   -- the page's place in the import
  asset_id      uuid NOT NULL,
  page_no       int  NOT NULL,
  state         text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','done','failed')),
  error         text,
  PRIMARY KEY (import_id, seq),
  FOREIGN KEY (restaurant_id, import_id) REFERENCES menu_imports (restaurant_id, id),
  FOREIGN KEY (restaurant_id, asset_id) REFERENCES media_assets (restaurant_id, id)
);
CREATE INDEX menu_import_pages_restaurant_idx ON menu_import_pages (restaurant_id, state);

-- Every call to the AI provider. The daily page limit is counted here (D-137).
CREATE TABLE ai_runs (
  id              uuid PRIMARY KEY,
  restaurant_id   uuid NOT NULL REFERENCES restaurants(id),
  purpose         text NOT NULL CHECK (purpose IN ('extraction','translation')),
  provider        text NOT NULL,
  model           text NOT NULL,
  provider_job_id text,
  prompt_version  text NOT NULL,                  -- of the JSON schema and its instructions
  input_ref       jsonb NOT NULL,
  raw_output      jsonb,
  error           text,
  pages           int  CHECK (pages >= 0),
  input_tokens    int,
  output_tokens   int,
  started_at      timestamptz NOT NULL DEFAULT now(),
  finished_at     timestamptz,
  UNIQUE (restaurant_id, id)
);
CREATE INDEX ai_runs_day_idx ON ai_runs (restaurant_id, purpose, started_at);

CREATE TABLE menu_import_rows (
  id                uuid PRIMARY KEY,
  restaurant_id     uuid NOT NULL,
  import_id         uuid NOT NULL,
  ai_run_id         uuid,
  kind              text NOT NULL CHECK (kind IN ('category','item')),
  parent_row_id     uuid,
  sort_order        int  NOT NULL,
  page_seq          int,                          -- NULL: added by a person
  source_ref        jsonb,                        -- {asset_id, page_no, box, price_box}
  flags             text[] NOT NULL DEFAULT '{}',
  price_mode        text CHECK (price_mode IN ('listed','on_request')),
  prices            jsonb NOT NULL DEFAULT '[]',  -- [{label_code, amount_paise}]; other labels are texts
  price_printed     text,
  price_confidence  real,
  double_of         jsonb,                        -- {name, item_id | row_id} of the dish it may repeat
  review_state      text NOT NULL DEFAULT 'pending' CHECK (review_state IN ('pending','accepted','rejected')),
  applied_entity_id uuid,                         -- adding is done once
  corrected         boolean NOT NULL DEFAULT false,  -- a person changed what was read (ME-4)
  version           int  NOT NULL DEFAULT 1,
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, import_id) REFERENCES menu_imports (restaurant_id, id),
  FOREIGN KEY (restaurant_id, ai_run_id) REFERENCES ai_runs (restaurant_id, id),
  FOREIGN KEY (restaurant_id, parent_row_id) REFERENCES menu_import_rows (restaurant_id, id)
);
CREATE INDEX menu_import_rows_order_idx ON menu_import_rows (restaurant_id, import_id, sort_order);

CREATE TABLE menu_import_texts (
  restaurant_id uuid NOT NULL,
  row_id        uuid NOT NULL,
  field         text NOT NULL CHECK (field IN ('name','description','price_label')),
  position      int  NOT NULL DEFAULT 0,          -- of the price a label belongs to
  locale        text NOT NULL CHECK (locale IN ('en','kn','hi','ta')),
  text          text NOT NULL,
  origin        text NOT NULL CHECK (origin IN ('printed','ai_draft','human')),
  made_from     text,                             -- a draft: the locale it was translated from
  confidence    real,
  box           jsonb,                            -- NULL for a printed text: no place on the page
  state         text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','accepted')),
  CHECK ((origin = 'ai_draft') = (made_from IS NOT NULL)),
  PRIMARY KEY (row_id, field, position, locale),
  FOREIGN KEY (restaurant_id, row_id) REFERENCES menu_import_rows (restaurant_id, id)
);
CREATE INDEX menu_import_texts_restaurant_idx ON menu_import_texts (restaurant_id, row_id);

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['menu_imports', 'menu_import_sources', 'menu_import_pages', 'ai_runs',
                           'menu_import_rows', 'menu_import_texts'] LOOP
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

-- The API starts, checks, retries and discards an import; only the worker
-- (app_platform) calls the provider and records it.
GRANT SELECT, INSERT, UPDATE ON menu_imports, menu_import_pages, menu_import_rows, menu_import_texts TO app_tenant, app_platform;
GRANT DELETE ON menu_import_texts TO app_tenant, app_platform;
GRANT SELECT, INSERT ON menu_import_sources TO app_tenant;
GRANT SELECT ON ai_runs TO app_tenant;
GRANT SELECT ON menu_import_sources TO app_platform;
GRANT SELECT, INSERT, UPDATE ON ai_runs TO app_platform;
GRANT SELECT ON menu_imports, menu_import_sources, menu_import_pages, ai_runs, menu_import_rows, menu_import_texts TO app_readonly;

-- +goose Down
DROP TABLE menu_import_texts;
DROP TABLE menu_import_rows;
DROP TABLE ai_runs;
DROP TABLE menu_import_pages;
DROP TABLE menu_import_sources;
DROP TABLE menu_imports;
