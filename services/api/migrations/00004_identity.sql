-- Identity (T5): users, sessions, tokens, TOTP, roles, memberships, internal
-- assignments and platform settings (doc 05 §3.1, §3.2), the access columns of
-- restaurants, and the RLS policies keyed on app.user_id and app.internal_access.
--
-- The identity tables have no restaurant_id and no RLS: app_tenant reads and
-- writes them under the grants below. The reads that span restaurants have their
-- own policies (restaurant_memberships.self_read, restaurants.member_read and
-- internal_read, internal_restaurant_assignments.self_read), so the API needs no
-- BYPASSRLS role. Expand-only (D-75): the new restaurants columns have defaults,
-- and the T4 release does not touch the new tables.

-- +goose Up

-- +goose StatementBegin
CREATE FUNCTION app_current_user() RETURNS uuid
LANGUAGE sql STABLE AS $$
  SELECT NULLIF(current_setting('app.user_id', true), '')::uuid
$$;
-- +goose StatementEnd

CREATE TABLE users (
  id                uuid PRIMARY KEY,
  email             citext NOT NULL UNIQUE,
  email_verified_at timestamptz,
  password_hash     text,                         -- argon2id PHC string; NULL until the invitation is accepted
  full_name         text NOT NULL CHECK (char_length(full_name) <= 120),
  phone             text,                         -- optional contact, not a login identifier (D-36)
  kind              text NOT NULL CHECK (kind IN ('internal','restaurant')),
  status            text NOT NULL DEFAULT 'invited' CHECK (status IN ('invited','active','disabled')),
  ui_locale         text NOT NULL DEFAULT 'en' CHECK (ui_locale IN ('en','kn')),   -- D-28
  last_login_at     timestamptz,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
  id                  uuid PRIMARY KEY,
  user_id             uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash          bytea NOT NULL UNIQUE,      -- sha256 of the cookie token
  app                 text NOT NULL CHECK (app IN ('admin','restaurant')),   -- separate auth boundaries (D-01)
  mfa_verified_at     timestamptz,
  created_at          timestamptz NOT NULL DEFAULT now(),
  last_seen_at        timestamptz NOT NULL DEFAULT now(),
  idle_expires_at     timestamptz NOT NULL,
  absolute_expires_at timestamptz NOT NULL,
  revoked_at          timestamptz,
  device_class        text CHECK (device_class IN ('mobile','tablet','desktop'))
);
CREATE INDEX ON sessions (user_id) WHERE revoked_at IS NULL;

CREATE TABLE auth_tokens (                        -- password reset, email verification, invitation acceptance
  id             uuid PRIMARY KEY,
  user_id        uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  purpose        text NOT NULL CHECK (purpose IN ('password_reset','email_verify','invitation')),
  token_hash     bytea UNIQUE,                    -- NULL until the notify job mints the token
  membership_ids uuid[] NOT NULL DEFAULT '{}',    -- the invited memberships an invitation activates
  expires_at     timestamptz NOT NULL,
  used_at        timestamptz,
  sent_at        timestamptz,
  created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON auth_tokens (user_id, purpose);

CREATE TABLE auth_failures (                      -- throttling without Redis
  key          text NOT NULL,                     -- 'user:<user_id>', 'email:<email_hash>', 'ip:<IPPrefixHash>', or 'lock:<key>' (a 15-minute lock)
  window_start timestamptz NOT NULL,
  count        int NOT NULL,
  PRIMARY KEY (key, window_start)
);

CREATE TABLE totp_factors (
  user_id          uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  secret_encrypted bytea NOT NULL,
  enrolled_at      timestamptz,                   -- NULL = enrolment pending
  last_used_step   bigint                         -- prevents code replay within a time step
);

CREATE TABLE recovery_codes (
  id         uuid PRIMARY KEY,
  user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  code_hash  text NOT NULL,                       -- argon2id PHC string
  used_at    timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON recovery_codes (user_id);

CREATE TABLE roles (
  id        uuid PRIMARY KEY,
  key       text NOT NULL UNIQUE,                 -- synced from code by `menuly migrate up` (D-41, D-41a)
  scope     text NOT NULL CHECK (scope IN ('restaurant','internal')),
  is_system boolean NOT NULL DEFAULT true,
  name      text NOT NULL
);
CREATE TABLE role_capabilities (
  role_id    uuid NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  capability text NOT NULL,
  PRIMARY KEY (role_id, capability)
);
CREATE TABLE internal_role_assignments (
  user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role_id    uuid NOT NULL REFERENCES roles(id),
  granted_by uuid REFERENCES users(id),
  granted_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, role_id)
);

CREATE TABLE platform_settings (                  -- single row
  id                   boolean PRIMARY KEY DEFAULT true CHECK (id),
  internal_access_mode text NOT NULL DEFAULT 'all_restaurants'
                       CHECK (internal_access_mode IN ('all_restaurants','assigned_restaurants'))  -- D-08
);
INSERT INTO platform_settings (id, internal_access_mode) VALUES (true, 'all_restaurants');

-- restaurants: access columns (doc 05 §3.2). All have defaults (expand-only).
ALTER TABLE restaurants
  ADD COLUMN dashboard_access text NOT NULL DEFAULT 'full'
    CHECK (dashboard_access IN ('full','read_only','none')),
  ADD COLUMN dashboard_access_reason text
    CHECK (dashboard_access_reason IN ('trial_ended','paid_lapse','recovery_ended','churned')),
  ADD COLUMN churned_at timestamptz,
  ADD COLUMN churn_reason text CHECK (char_length(churn_reason) <= 500),
  ADD CONSTRAINT restaurants_access_reason_check
    CHECK ((dashboard_access = 'full') = (dashboard_access_reason IS NULL)),
  ADD CONSTRAINT restaurants_churn_check
    CHECK ((status = 'churned') = (churned_at IS NOT NULL AND churn_reason IS NOT NULL)),
  ADD CONSTRAINT restaurants_churn_access_check
    CHECK (status <> 'churned' OR dashboard_access = 'none');

CREATE TABLE restaurant_memberships (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  user_id       uuid NOT NULL REFERENCES users(id),
  role_id       uuid NOT NULL REFERENCES roles(id),   -- scope = 'restaurant' (trigger)
  is_owner      boolean NOT NULL DEFAULT false,       -- denormalised for the one-owner rule
  status        text NOT NULL DEFAULT 'active' CHECK (status IN ('invited','active','removed')),
  invited_by    uuid REFERENCES users(id),
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  version       int NOT NULL DEFAULT 1,
  UNIQUE (restaurant_id, user_id),
  UNIQUE (restaurant_id, id)
);
CREATE UNIQUE INDEX one_owner_per_restaurant
  ON restaurant_memberships (restaurant_id) WHERE is_owner AND status = 'active';
CREATE INDEX ON restaurant_memberships (user_id);

-- +goose StatementBegin
CREATE FUNCTION restaurant_memberships_role_scope() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF (SELECT scope FROM roles WHERE id = NEW.role_id) IS DISTINCT FROM 'restaurant' THEN
    RAISE EXCEPTION 'a restaurant membership needs a role of scope restaurant' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER restaurant_memberships_role_scope
  BEFORE INSERT OR UPDATE OF role_id ON restaurant_memberships
  FOR EACH ROW EXECUTE FUNCTION restaurant_memberships_role_scope();

CREATE TABLE internal_restaurant_assignments (    -- used when internal_access_mode = 'assigned_restaurants' (D-08)
  user_id       uuid NOT NULL REFERENCES users(id),
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  PRIMARY KEY (user_id, restaurant_id)
);
CREATE INDEX ON internal_restaurant_assignments (restaurant_id);

-- +goose StatementBegin
CREATE FUNCTION app_internal_user_sees(rid uuid) RETURNS boolean
LANGUAGE sql STABLE SECURITY INVOKER AS $$
  SELECT CASE current_setting('app.internal_access', true)
    WHEN 'all_restaurants' THEN true
    WHEN 'assigned_restaurants' THEN EXISTS (
      SELECT 1 FROM internal_restaurant_assignments a
      WHERE a.user_id = app_current_user() AND a.restaurant_id = rid)
    ELSE false
  END
$$;
-- +goose StatementEnd

-- Row-level security on the two tables with a restaurant_id.
ALTER TABLE restaurant_memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE restaurant_memberships FORCE ROW LEVEL SECURITY;
ALTER TABLE internal_restaurant_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE internal_restaurant_assignments FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON restaurant_memberships TO app_tenant
  USING (restaurant_id = app_current_restaurant())
  WITH CHECK (restaurant_id = app_current_restaurant());
CREATE POLICY tenant_isolation ON internal_restaurant_assignments TO app_tenant
  USING (restaurant_id = app_current_restaurant())
  WITH CHECK (restaurant_id = app_current_restaurant());
CREATE POLICY migrator_all ON restaurant_memberships TO app_migrator USING (true) WITH CHECK (true);
CREATE POLICY migrator_all ON internal_restaurant_assignments TO app_migrator USING (true) WITH CHECK (true);
CREATE POLICY readonly_read ON restaurant_memberships FOR SELECT TO app_readonly USING (true);
CREATE POLICY readonly_read ON internal_restaurant_assignments FOR SELECT TO app_readonly USING (true);

-- Reads that span restaurants, keyed on app.user_id and app.internal_access.
CREATE POLICY self_read ON restaurant_memberships FOR SELECT TO app_tenant
  USING (user_id = app_current_user());
CREATE POLICY self_read ON internal_restaurant_assignments FOR SELECT TO app_tenant
  USING (user_id = app_current_user());
CREATE POLICY member_read ON restaurants FOR SELECT TO app_tenant
  USING (EXISTS (SELECT 1 FROM restaurant_memberships m
                 WHERE m.restaurant_id = restaurants.id
                   AND m.user_id = app_current_user()
                   AND m.status = 'active'));
CREATE POLICY internal_read ON restaurants FOR SELECT TO app_tenant
  USING (app_internal_user_sees(id));

-- Platform events (restaurant_id NULL) from the API; never another restaurant's.
CREATE POLICY platform_insert ON audit_logs FOR INSERT TO app_tenant
  WITH CHECK (restaurant_id IS NULL);

-- Grants.
GRANT SELECT, INSERT, UPDATE ON users, sessions, auth_tokens, auth_failures, totp_factors, recovery_codes TO app_tenant;
GRANT DELETE ON recovery_codes, totp_factors, auth_failures TO app_tenant;
GRANT SELECT, INSERT, UPDATE ON restaurant_memberships TO app_tenant;
GRANT SELECT ON roles, role_capabilities, platform_settings, internal_restaurant_assignments TO app_tenant;
GRANT SELECT, INSERT, UPDATE, DELETE ON internal_role_assignments TO app_tenant;

GRANT SELECT, INSERT, UPDATE ON users, sessions, auth_tokens, auth_failures, totp_factors, recovery_codes TO app_platform;
GRANT DELETE ON recovery_codes, totp_factors, sessions, auth_tokens, auth_failures TO app_platform;
GRANT SELECT, INSERT, UPDATE ON restaurant_memberships TO app_platform;
GRANT SELECT ON roles, role_capabilities, platform_settings, internal_restaurant_assignments TO app_platform;
GRANT SELECT, INSERT, UPDATE, DELETE ON internal_role_assignments TO app_platform;

-- users: every column except password_hash (the hash is never readable through app_readonly).
GRANT SELECT (id, email, email_verified_at, full_name, phone, kind, status, ui_locale, last_login_at, created_at, updated_at)
  ON users TO app_readonly;
GRANT SELECT ON auth_failures, roles, role_capabilities, internal_role_assignments, platform_settings,
  restaurant_memberships, internal_restaurant_assignments TO app_readonly;

-- +goose Down
DROP POLICY platform_insert ON audit_logs;
DROP POLICY internal_read ON restaurants;
DROP POLICY member_read ON restaurants;
DROP TABLE internal_restaurant_assignments;
DROP FUNCTION app_internal_user_sees(uuid);
DROP TABLE restaurant_memberships;
DROP FUNCTION restaurant_memberships_role_scope();
ALTER TABLE restaurants
  DROP CONSTRAINT restaurants_churn_access_check,
  DROP CONSTRAINT restaurants_churn_check,
  DROP CONSTRAINT restaurants_access_reason_check,
  DROP COLUMN churn_reason,
  DROP COLUMN churned_at,
  DROP COLUMN dashboard_access_reason,
  DROP COLUMN dashboard_access;
DROP TABLE platform_settings;
DROP TABLE internal_role_assignments;
DROP TABLE role_capabilities;
DROP TABLE roles;
DROP TABLE recovery_codes;
DROP TABLE totp_factors;
DROP TABLE auth_failures;
DROP TABLE auth_tokens;
DROP TABLE sessions;
DROP TABLE users;
DROP FUNCTION app_current_user();
