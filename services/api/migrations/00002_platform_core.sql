-- Platform core (T4): the RLS helper, the audit log, the minimal tenant root and
-- the grants of the application roles (doc 05 §2, §3.2, §3.11).
--
-- restaurants and restaurant_slug_history hold only the columns T4 needs; the
-- other doc 05 §3.2 columns and the slug no-reuse triggers are added by expand
-- migrations in T5 and T6. The roles come from `menuly db roles`, which runs
-- before this migration.

-- +goose Up

-- +goose StatementBegin
CREATE FUNCTION app_current_restaurant() RETURNS uuid
LANGUAGE sql STABLE AS $$
  SELECT NULLIF(current_setting('app.restaurant_id', true), '')::uuid
$$;
-- +goose StatementEnd

CREATE TABLE restaurants (
  id           uuid PRIMARY KEY,
  slug         text NOT NULL UNIQUE
               CHECK (slug ~ '^[a-z0-9](?:[a-z0-9]|-(?=[a-z0-9])){2,39}$'),  -- D-02: a–z, 0–9, hyphen; 3–40 characters; no leading, trailing or consecutive hyphens
  display_name text NOT NULL CHECK (char_length(display_name) <= 120),
  kind         text NOT NULL DEFAULT 'test' CHECK (kind IN ('pilot','test','demo','internal')),  -- metrics filter (D-70)
  status       text NOT NULL DEFAULT 'onboarding'
               CHECK (status IN ('onboarding','active','paused','churned')),
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  version      int NOT NULL DEFAULT 1
);

CREATE TABLE restaurant_slug_history (
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  slug          text NOT NULL UNIQUE,
  retired_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (restaurant_id, slug)
);

CREATE TABLE audit_logs (
  id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  event_id       uuid NOT NULL UNIQUE,
  event_name     text NOT NULL,
  event_version  int  NOT NULL DEFAULT 1,
  occurred_at    timestamptz NOT NULL DEFAULT clock_timestamp(),
  restaurant_id  uuid,
  actor_kind     text NOT NULL CHECK (actor_kind IN ('internal','restaurant','system')),
  actor_user_id  uuid,
  actor_role     text,
  source_app     text NOT NULL CHECK (source_app IN ('admin','restaurant','public','worker','cli')),
  device_class   text CHECK (device_class IN ('mobile','tablet','desktop')),
  request_id     text,
  correlation_id uuid,
  target_type    text,
  target_id      uuid,
  channel        text CHECK (channel IN ('in_app_save_and_approve','in_app_review','external_recorded','system')),
  app_version    text NOT NULL,
  payload        jsonb NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX ON audit_logs (restaurant_id, occurred_at DESC);
CREATE INDEX ON audit_logs (event_name, occurred_at DESC);
CREATE INDEX ON audit_logs (target_type, target_id);

-- Row-level security. FORCE applies the policies to the owner as well.
ALTER TABLE restaurants ENABLE ROW LEVEL SECURITY;
ALTER TABLE restaurants FORCE ROW LEVEL SECURITY;
ALTER TABLE restaurant_slug_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE restaurant_slug_history FORCE ROW LEVEL SECURITY;
ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_logs FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON restaurants TO app_tenant
  USING (id = app_current_restaurant())
  WITH CHECK (id = app_current_restaurant());
CREATE POLICY tenant_isolation ON restaurant_slug_history TO app_tenant
  USING (restaurant_id = app_current_restaurant())
  WITH CHECK (restaurant_id = app_current_restaurant());
CREATE POLICY tenant_isolation ON audit_logs TO app_tenant
  USING (restaurant_id = app_current_restaurant())
  WITH CHECK (restaurant_id = app_current_restaurant());

-- app_platform has BYPASSRLS, so it needs no policy. app_public reads the
-- allow-listed columns of every row; app_readonly reads everything.
CREATE POLICY public_read ON restaurants FOR SELECT TO app_public USING (true);
CREATE POLICY public_read ON restaurant_slug_history FOR SELECT TO app_public USING (true);
CREATE POLICY readonly_read ON restaurants FOR SELECT TO app_readonly USING (true);
CREATE POLICY readonly_read ON restaurant_slug_history FOR SELECT TO app_readonly USING (true);
CREATE POLICY readonly_read ON audit_logs FOR SELECT TO app_readonly USING (true);

-- Grants. Write grants for app_tenant on the restaurant tables come with the
-- endpoints that use them (T6). The audit log is append-only for everyone.
GRANT SELECT ON restaurants, restaurant_slug_history TO app_tenant;
GRANT INSERT ON audit_logs TO app_tenant;
GRANT SELECT, INSERT, UPDATE ON restaurants, restaurant_slug_history TO app_platform;
GRANT SELECT, INSERT ON audit_logs TO app_platform;
GRANT SELECT ON goose_db_version TO app_platform;
GRANT SELECT (id, slug, status) ON restaurants TO app_public;
GRANT SELECT (restaurant_id, slug) ON restaurant_slug_history TO app_public;
GRANT SELECT ON restaurants, restaurant_slug_history, audit_logs TO app_readonly;
REVOKE UPDATE, DELETE ON audit_logs FROM app_tenant, app_platform;

-- +goose Down
DROP TABLE audit_logs;
DROP TABLE restaurant_slug_history;
DROP TABLE restaurants;
-- CASCADE also drops the river_job policy that uses the function (migrations.RiverUp).
DROP FUNCTION app_current_restaurant() CASCADE;
