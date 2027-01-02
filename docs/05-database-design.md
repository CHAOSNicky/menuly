# 05 — Database Design (PostgreSQL)

**Status:** the schema is a technical recommendation (**[R]**), not a founder decision (doc 12 §1.1). It is a design, not a migration: the DDL is illustrative and is split into `goose` migrations during implementation. §3.1–§3.12 show the tables as built or designed for phase 1; **what phase 2 adds and changes is §3.13**, and migration numbers are reserved in [doc 06 §1.1](06-implementation-plan.md#11-two-sessions-side-by-side-r). **(D-xx)** references point to [`07-decision-register.md`](07-decision-register.md). Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).

---

## 1. Conventions **[R]**

| Topic | Convention |
|---|---|
| IDs | `uuid`, UUIDv7 generated in the application (time-ordered, index-friendly). Analytics/audit use `bigint identity`. |
| Tenancy | Every tenant-owned table has `restaurant_id uuid NOT NULL`. Parents declare `UNIQUE (restaurant_id, id)`; children use composite FKs `(restaurant_id, parent_id)`. |
| Timestamps | `timestamptz`, stored UTC, `created_at`/`updated_at` default `now()`. Reporting converts to Asia/Kolkata. |
| Money | `bigint` paise (`amount_paise`, `price_paise`), INR only. Never floats. |
| Enumerations | `text` + `CHECK` constraint (easier to evolve than PG enums). |
| Soft delete | `archived_at timestamptz` for catalog data; hard delete only for retention purges. |
| Concurrency | `version int NOT NULL DEFAULT 1` on editable aggregates; `UPDATE ... WHERE id = $1 AND version = $2`. |
| Text | `citext` for emails. Free text length-limited with `CHECK (char_length(x) <= n)`. The service refuses control and invisible format characters, except the zero-width joiner and non-joiner that Indian scripts need. |
| Locales | `text CHECK (locale IN ('en','kn','hi','ta'))`. |
| Naming | snake_case, plural tables, `_id` FKs, `_at` timestamps, `_paise` money. |
| Migrations | `goose` SQL files, forward-only in production, expand/contract for breaking changes. |
| Queries | `sqlc` generated, no ORM. |

## 2. Tenant isolation in the database

```sql
-- Roles: created and kept current by `menuly db roles` (idempotent; run on each deploy, D-95)
-- Login roles have no password in production: peer authentication maps the operating-system
-- users to them (pg_ident.conf). Locally and in CI they get the password of DATABASE_URL.
-- app_migrator: owns all objects; used only by `menuly migrate up`
-- app_tenant:   RLS enforced, used for tenant-scoped requests
-- app_platform: BYPASSRLS, used only by the worker and the `menuly admin` commands (never by the API or the public read path;
--               no peer mapping lets the API's operating-system user open it, D-75)
-- app_public:   public read path only [R]; no BYPASSRLS; SELECT on the allow-listed columns of
--               restaurants, restaurant_slug_history, dining_tables, public_menus and public_snapshots, with RLS policies (§3.8);
--               dining_tables for the link behind a table's QR code
-- app_diner:    a guest at a table; NOLOGIN, the API switches to it with SET LOCAL ROLE inside the restaurant
--               transaction; RLS enforced by diner_isolation policies; only the ordering tables and the menu
-- app_readonly: SELECT on every table except users.password_hash (and the secret identity tables, §3.1) for
--               support/reporting; NOLOGIN until a reporting login is mapped

-- Helper used by all policies
CREATE FUNCTION app_current_restaurant() RETURNS uuid
LANGUAGE sql STABLE AS $$
  SELECT NULLIF(current_setting('app.restaurant_id', true), '')::uuid
$$;

-- Per-user helper: the signed-in user, set by the access middleware (NULL when unset)
CREATE FUNCTION app_current_user() RETURNS uuid
LANGUAGE sql STABLE AS $$
  SELECT NULLIF(current_setting('app.user_id', true), '')::uuid
$$;

-- Pattern applied to every tenant-owned table
ALTER TABLE menu_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE menu_items FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON menu_items
  USING (restaurant_id = app_current_restaurant())
  WITH CHECK (restaurant_id = app_current_restaurant());
-- FORCE applies the policies to the owner too: app_migrator gets its own, so a
-- backfill in an expand migration (D-75) reaches every row
CREATE POLICY migrator_all ON menu_items TO app_migrator USING (true) WITH CHECK (true);
```

The API opens a transaction per request and runs `SET LOCAL app.restaurant_id = '<uuid>'` after authorization. With no setting, `app_current_restaurant()` is NULL and every tenant query returns zero rows (fail closed). The identity tables of §3.1 have no `restaurant_id` and no RLS: `app_tenant` reads and writes them under table grants, so the API holds no BYPASSRLS role. The reads that span restaurants have their own policies, keyed on `app.user_id` and `app.internal_access` (both `SET LOCAL`, NULL or empty when unset, so they return no rows):

| Policy | On | Rows |
| --- | --- | --- |
| `self_read` (SELECT, `app_tenant`) | `restaurant_memberships` | `user_id = app_current_user()`: the user's own memberships at login |
| `self_read` (SELECT, `app_tenant`) | `internal_restaurant_assignments` | `user_id = app_current_user()` |
| `member_read` (SELECT, `app_tenant`) | `restaurants` | restaurants where the user has an `active` membership |
| `member_read` (SELECT, `app_tenant`) | `restaurant_role_switches` | the switches of restaurants where the user has an `active` membership: the access check runs without a restaurant scope |
| `internal_read` (SELECT, `app_tenant`) | `restaurants` | `app_internal_user_sees(id)` |
| `internal_read` (SELECT, `app_tenant`) | `restaurant_slug_history`, `restaurant_profiles` | `app_internal_user_sees(restaurant_id)` |
| `internal_read` (SELECT, `app_tenant`) | `review_requests` | `app_internal_user_sees(restaurant_id)`: the team's cross-restaurant review queue (§3.5) |

The platform vocabulary `vocab_labels` has RLS too, enabled and forced: `app_tenant`, `app_platform` and `app_readonly` read every row (`vocab_read`); `app_tenant` updates a row only in a transaction that sets `app.vocabulary_write = 'on'`, and never an English one (`vocab_write`). No restaurant or internal transaction sets it; the transaction that approves vocabulary labels sets it and `app.user_id` only, so it reaches no restaurant (D-114).

`app_internal_user_sees(rid uuid)` (`STABLE`, `SECURITY INVOKER`) returns true when `app.internal_access` is `all_restaurants`, or when it is `assigned_restaurants` and `internal_restaurant_assignments` holds `(app_current_user(), rid)`; otherwise false. The access middleware sets `app.internal_access` only after loading an internal user's session with completed TOTP and only when the user holds `restaurants.access_all`. Policies of one table are permissive and combine with OR, so these add to `tenant_isolation`. The catalog tables of §3.3 and the other tables of §3.5 have no `internal_read` policy: the admin routes open a restaurant transaction for the restaurant in the path, so an ID from a request never finds a row of another restaurant. A CI check (`rlscheck`) asserts every table with a `restaurant_id` column, and `restaurants`, has RLS enabled and forced, a policy, and the `migrator_all` policy.

## 3. Schema

### 3.1 Identity and authorization

```sql
CREATE TABLE users (
  id               uuid PRIMARY KEY,
  email            citext NOT NULL UNIQUE,
  email_verified_at timestamptz,
  password_hash    text,                         -- argon2id; NULL until invitation accepted
  full_name        text NOT NULL CHECK (char_length(full_name) <= 120),
  phone            text,                         -- optional contact, not a login identifier (D-36)
  kind             text NOT NULL CHECK (kind IN ('internal','restaurant')),
  status           text NOT NULL DEFAULT 'invited' CHECK (status IN ('invited','active','disabled')),
  ui_locale        text NOT NULL DEFAULT 'en' CHECK (ui_locale IN ('en','kn','hi','ta')),   -- dashboard UI language (D-139)
  last_login_at    timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
  id           uuid PRIMARY KEY,
  user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash   bytea NOT NULL UNIQUE,            -- sha256 of cookie token
  app          text NOT NULL CHECK (app IN ('admin','restaurant')),   -- separate auth boundaries (D-01)
  mfa_verified_at timestamptz,                   -- required before any admin endpoint (D-09), and before any restaurant
                                                 -- endpoint for a user with an enrolled factor (restaurant-user TOTP, D-36)
  created_at   timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz NOT NULL DEFAULT now(),
  idle_expires_at     timestamptz NOT NULL,
  absolute_expires_at timestamptz NOT NULL,
  revoked_at   timestamptz,
  device_class text CHECK (device_class IN ('mobile','tablet','desktop'))
);
CREATE INDEX ON sessions (user_id) WHERE revoked_at IS NULL;

CREATE TABLE auth_tokens (                       -- password reset, email verification, invitation acceptance
  id          uuid PRIMARY KEY,
  user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  purpose     text NOT NULL CHECK (purpose IN ('password_reset','email_verify','invitation')),
  token_hash  bytea UNIQUE,                      -- sha256; NULL until the notify job mints the token (the raw token is never stored)
  membership_ids uuid[] NOT NULL DEFAULT '{}',   -- the invited memberships an invitation activates
  expires_at  timestamptz NOT NULL,
  used_at     timestamptz,
  sent_at     timestamptz,
  expired_at  timestamptz,                       -- set when an invitation ends: by identity.expire_invitations (it records user.invitation_expired) or when a re-invite or a disable cuts it short (no event)
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE auth_failures (                     -- throttling without Redis
  key          text NOT NULL,                    -- 'user:<id>', 'email:<hash>', 'ip:<hash>', or 'lock:<key>' (a 15-minute lock)
  window_start timestamptz NOT NULL,
  count        int NOT NULL,
  PRIMARY KEY (key, window_start)
);

-- TOTP: mandatory for every internal user (D-09); optional for every restaurant user (Owner, Manager, Staff), required at every login once enrolled (D-36)
CREATE TABLE totp_factors (
  user_id          uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  secret_encrypted bytea NOT NULL,               -- envelope-encrypted with a KMS/app key
  enrolled_at      timestamptz,                  -- NULL = enrollment pending (only enrollment endpoints allowed)
  last_used_step   bigint                        -- prevents code replay within a time step
);
CREATE TABLE recovery_codes (
  id         uuid PRIMARY KEY,
  user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  code_hash  text NOT NULL,                      -- argon2id PHC string
  used_at    timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

-- Capability-based authorization (D-07). Capabilities are code constants; roles are data.
CREATE TABLE roles (
  id         uuid PRIMARY KEY,
  key        text NOT NULL UNIQUE,               -- seeded: 'owner','manager','staff' (D-41); 'platform_owner','menuly_admin','photographer','support' (D-41a)
  scope      text NOT NULL CHECK (scope IN ('restaurant','internal')),
  is_system  boolean NOT NULL DEFAULT true,      -- predefined; custom roles later
  name       text NOT NULL
);
CREATE TABLE role_capabilities (
  role_id    uuid NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  capability text NOT NULL,                      -- validated against the code registry at startup
  PRIMARY KEY (role_id, capability)
);
CREATE TABLE internal_role_assignments (
  user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role_id    uuid NOT NULL REFERENCES roles(id),
  granted_by uuid REFERENCES users(id),
  granted_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, role_id)
);
CREATE TABLE platform_settings (                 -- single-row settings
  id                   boolean PRIMARY KEY DEFAULT true CHECK (id),
  internal_access_mode text NOT NULL DEFAULT 'all_restaurants'
                       CHECK (internal_access_mode IN ('all_restaurants','assigned_restaurants'))  -- D-08
);
-- The migration inserts the one row ('all_restaurants'). Roles and role_capabilities are not seeded by
-- SQL: `menuly migrate up` syncs them from the code (authz.SystemRoles).

-- Role switches (D-115). role_switches and role_switch_capabilities are platform data, synced from the code like roles.
CREATE TABLE role_switches (
  key        text PRIMARY KEY CHECK (char_length(key) BETWEEN 1 AND 60),
  role_id    uuid NOT NULL REFERENCES roles(id),
  default_on boolean NOT NULL
);
CREATE TABLE role_switch_capabilities (
  switch_key text NOT NULL REFERENCES role_switches(key) ON DELETE CASCADE,
  capability text NOT NULL,
  PRIMARY KEY (switch_key, capability)
);
CREATE TABLE restaurant_role_switches (          -- a missing row means the default
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  switch_key    text NOT NULL CHECK (char_length(switch_key) BETWEEN 1 AND 60),
  is_on         boolean NOT NULL,
  changed_by    uuid NOT NULL REFERENCES users(id),
  changed_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (restaurant_id, switch_key)
);
-- RLS: tenant_isolation, member_read (an active member reads the switches of their restaurant), migrator_all, readonly_read.
-- The view member_capabilities (security_invoker) is each membership's role capabilities without those of its
-- restaurant's turned-off switches, plus those of counter_capabilities for a Staff member with Counter
-- access (D-176). It is the only way to read a member's capabilities.
```

Grants (`app_tenant`, the API): `SELECT, INSERT, UPDATE` on `users`, `sessions`, `auth_tokens`, `auth_failures`, `totp_factors`, `recovery_codes`; `DELETE` also on `recovery_codes`, `totp_factors`, `auth_failures`; `SELECT` on `roles`, `role_capabilities`, `platform_settings`; `SELECT, INSERT, UPDATE, DELETE` on `internal_role_assignments`. `app_platform` (worker, admin commands) has the same and `DELETE` on `sessions`, `auth_tokens` and `auth_failures` for the purge (§6). `app_readonly` has `SELECT` on every table of this section except `sessions`, `auth_tokens`, `totp_factors` and `recovery_codes`, and on `users` only through a column-level grant of every column except `password_hash` (a read of `password_hash`, or `SELECT *` on `users`, fails with permission denied). The policies on these tables' readers are in §2.

### 3.2 Tenancy and profile

```sql
CREATE TABLE restaurants (
  id              uuid PRIMARY KEY,
  slug            text NOT NULL UNIQUE
                  CHECK (slug ~ '^[a-z0-9](?:[a-z0-9]|-(?=[a-z0-9])){2,39}$'),  -- D-02 [C]: a–z, 0–9, hyphen; 3–40 characters; no leading, trailing or consecutive hyphens
  display_name    text NOT NULL CHECK (char_length(display_name) <= 120),
  kind            text NOT NULL DEFAULT 'test' CHECK (kind IN ('pilot','test','demo','internal')),  -- metrics filter (D-70)
  status          text NOT NULL DEFAULT 'onboarding'
                  CHECK (status IN ('onboarding','active','paused','churned')),   -- paused: neutral page via QR, data kept (D-04); churned: manual, Menuly Admin (D-31)
  timezone        text NOT NULL DEFAULT 'Asia/Kolkata',
  enabled_locales text[] NOT NULL DEFAULT ARRAY['en'],   -- the languages the menu shows: English always, kn/hi/ta as picked (D-53, D-120); only approved translations are shown
  onboarding_approved_at timestamptz,            -- set by the onboarding approval or a first Publish (D-143); with _by, both or neither
  onboarding_approved_by uuid REFERENCES users(id),
  unavailable_default text NOT NULL DEFAULT 'show_as_unavailable'
                  CHECK (unavailable_default IN ('hide','show_as_unavailable')),
  tax_display     text NOT NULL DEFAULT 'not_specified'
                  CHECK (tax_display IN ('inclusive','exclusive','not_specified')),   -- D-14; fast update (D-44)
  search_indexable boolean NOT NULL DEFAULT true,  -- D-34 [C]: per-restaurant setting; paused/unpublished menus are noindex regardless
  listed_in_search boolean GENERATED ALWAYS AS (search_indexable AND kind = 'pilot') STORED,  -- what app_public reads of it
  qr_code         text NOT NULL UNIQUE           -- D-03: the printed code at menuly.co.in/q/{code}; random, permanent (FR-11.3)
                  DEFAULT translate(left(replace(gen_random_uuid()::text, '-', ''), 12), '0189', 'ghij')
                  CHECK (qr_code ~ '^[a-z2-7]{12}$'),  -- a trigger refuses any new value
  dashboard_access text NOT NULL DEFAULT 'full' CHECK (dashboard_access IN ('full','read_only','none')),
                                                 -- D-04: read_only while paused (trial ended, paid lapse);
                                                 -- none after the recovery period or when churned (D-04, D-31)
  dashboard_access_reason text CHECK (dashboard_access_reason IN ('trial_ended','paid_lapse','recovery_ended','churned')),
  churned_at      timestamptz,                   -- set only by a Menuly Admin (D-31)
  churn_reason    text CHECK (char_length(churn_reason) <= 500),
  menuly_paused_at timestamptz,                  -- Menuly's own pause (D-198; §3.10)
  approved_branding_revision_id uuid,            -- latest approved branding (not necessarily published)
  assigned_to     uuid REFERENCES users(id),     -- internal account owner (D-40 [C])
  created_by      uuid REFERENCES users(id),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  version         int NOT NULL DEFAULT 1,
  CHECK ((dashboard_access = 'full') = (dashboard_access_reason IS NULL)),
  CHECK ((status = 'churned') = (churned_at IS NOT NULL AND churn_reason IS NOT NULL)),
  CHECK (status <> 'churned' OR dashboard_access = 'none')
);
-- Tenant root: RLS policy uses id = app_current_restaurant(). The live menu and the time of the first publication
-- are in public_menus (§3.8).
-- The built table holds id, slug, display_name, kind, status, created_at, updated_at and version, plus
-- dashboard_access, dashboard_access_reason, churned_at, churn_reason, menuly_paused_at, assigned_to and created_by and the
-- three table checks above, plus unavailable_default, tax_display, enabled_locales and the two onboarding
-- columns; each other column is added by an expand migration in the step that first uses it.
-- Policies for app_tenant: tenant_isolation (id = app_current_restaurant()), member_read and internal_read (§2).
-- Grants for app_tenant: SELECT; INSERT on (id, slug, display_name, kind, assigned_to, created_by); UPDATE on
-- (slug, kind, assigned_to, updated_at, version, unavailable_default, tax_display, enabled_locales,
-- onboarding_approved_at, onboarding_approved_by). Never status or dashboard_access: billing writes those, for the
-- API through set_restaurant_standing (§3.10); display_name goes live by the menu rules (D-116, D-143, D-144); its task adds the grant.
-- Trigger restaurants_slug_rules (BEFORE INSERT or UPDATE OF slug) rejects a slug in reserved_slugs
-- ('slug_reserved') and a slug that is in restaurant_slug_history or held by another restaurant ('slug_taken').

CREATE TABLE reserved_slugs (slug text PRIMARY KEY, reason text);   -- seeded from doc 03 §4

-- D-02 [C]: a slug is never reused. A trigger on restaurants (insert/slug update) rejects any slug present in
-- restaurant_slug_history, and a trigger on restaurant_slug_history rejects a slug used by another restaurant.
-- Both trigger functions take pg_advisory_xact_lock on the slug first, so two transactions that claim or retire
-- one slug run one after the other, and they are SECURITY DEFINER (owned by app_migrator) so they see every
-- restaurant's rows. In a restaurant transaction the history trigger also requires the retired slug to be that
-- restaurant's current slug ('slug_taken' otherwise), so a tenant never retires an unheld or reserved slug.
-- app_tenant has SELECT on reserved_slugs and INSERT on restaurant_slug_history.
-- Slug changes need the capability tenancy.slug.change and are audited (restaurant.slug_changed).
CREATE TABLE restaurant_slug_history (           -- old slugs redirect permanently (301) to the current slug; never reused (D-02)
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  slug          text NOT NULL UNIQUE,
  retired_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (restaurant_id, slug)
);

CREATE TABLE restaurant_memberships (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  user_id       uuid NOT NULL REFERENCES users(id),
  role_id       uuid NOT NULL REFERENCES roles(id),        -- scope = 'restaurant' (checked by trigger)
  is_owner      boolean NOT NULL DEFAULT false,            -- denormalised for the one-owner rule
  status        text NOT NULL DEFAULT 'active' CHECK (status IN ('invited','active','removed')),
  invited_by    uuid REFERENCES users(id),
  invited_name  text CHECK (char_length(invited_name) <= 120),  -- the name the inviter typed; listed while status = 'invited'
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  version       int NOT NULL DEFAULT 1,
  UNIQUE (restaurant_id, user_id),
  UNIQUE (restaurant_id, id)
);
CREATE UNIQUE INDEX one_owner_per_restaurant
  ON restaurant_memberships (restaurant_id) WHERE is_owner AND status = 'active';
-- Trigger restaurant_memberships_role_scope rejects (check_violation) a role whose scope is not 'restaurant'.
-- RLS: tenant_isolation, migrator_all, readonly_read and self_read (§2). app_tenant: SELECT, INSERT, UPDATE.

CREATE TABLE internal_restaurant_assignments (   -- used only when internal_access_mode = 'assigned_restaurants' (D-08)
  user_id       uuid NOT NULL REFERENCES users(id),
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  PRIMARY KEY (user_id, restaurant_id)
);
-- RLS: tenant_isolation, migrator_all, readonly_read and self_read (§2). app_tenant and app_platform: SELECT only.

CREATE TABLE restaurant_profiles (               -- classification of these fields: D-44
  restaurant_id uuid PRIMARY KEY REFERENCES restaurants(id),
  phone         text,
  whatsapp      text,
  email         text,
  address_line1 text, address_line2 text, locality text,
  city          text NOT NULL DEFAULT 'Bengaluru',
  pincode       text CHECK (pincode ~ '^[1-9][0-9]{5}$'),
  maps_url      text,
  social_links  jsonb NOT NULL DEFAULT '{}'::jsonb,   -- added with branding in T10; not in the built table
  updated_at    timestamptz NOT NULL DEFAULT now(),
  version       int NOT NULL DEFAULT 1
);
-- Restaurant description is held in branding_revisions (governed, D-44 [C]). Contacts, address and social links
-- are basic fields: live with their Save (D-44, D-116).
-- The built table limits the columns: phone and whatsapp match ^\+91[6-9][0-9]{9}$ (an Indian mobile number),
-- email ≤ 254, address_line1, address_line2 and locality ≤ 200, city ≤ 80, maps_url starts with https:// and is
-- ≤ 500 characters. RLS: tenant_isolation, internal_read (§2), migrator_all and readonly_read. app_tenant has
-- SELECT, INSERT and UPDATE.

CREATE TABLE menu_templates (                    -- platform data, no RLS; `ember` and `blossom` seeded (D-37, D-190)
  id            uuid PRIMARY KEY,
  key           text NOT NULL UNIQUE,
  name          text NOT NULL,
  status        text NOT NULL DEFAULT 'active' CHECK (status IN ('active','retired')),
  sort_order    int NOT NULL DEFAULT 0
);

-- Branding is governed content: it goes live by the menu rules (D-116, D-143, D-144). The states and the
-- frozen content follow photo_versions. The API (app_tenant) changes restaurants.display_name or
-- approved_branding_revision_id only to the name of an approved version (a deferred trigger). RLS:
-- tenant_isolation, migrator_all, readonly_read; app_tenant has SELECT, INSERT and UPDATE, app_platform SELECT.
CREATE TABLE branding_revisions (
  id              uuid PRIMARY KEY,
  restaurant_id   uuid NOT NULL REFERENCES restaurants(id),
  revision_no     int NOT NULL,
  template_key    text NOT NULL REFERENCES menu_templates(key),
  display_name    text NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 120),
  slogan_en       text CHECK (char_length(slogan_en) <= 60),
  description_en  text CHECK (char_length(description_en) <= 600),
  main_colour     text CHECK (main_colour ~ '^#[0-9a-f]{6}$'),
  accent_colour   text CHECK (accent_colour ~ '^#[0-9a-f]{6}$'),
  effects         boolean NOT NULL DEFAULT true,
  logo_asset_id   uuid,
  cover_asset_id  uuid,
  google_rating   numeric(2,1) CHECK (google_rating BETWEEN 1.0 AND 5.0),
  google_reviews  int CHECK (google_reviews >= 1),  -- set exactly when google_rating is
  content_sha256  bytea NOT NULL,                -- hash of canonical content; approvals reference it
  state           text NOT NULL CHECK (state IN ('waiting','changes_requested','approved','superseded')),
  review_comment  text,
  confirmed_by    uuid REFERENCES users(id),
  confirmed_at    timestamptz,
  confirmed_via   text CHECK (confirmed_via IN ('in_app','onboarding_approval','change_request')),
  created_by      uuid NOT NULL REFERENCES users(id),
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id),
  UNIQUE (restaurant_id, revision_no)
);

-- Dish details of D-191: nullable columns on menu_item_revisions (cook_minutes, spice_level, serves_min,
-- serves_max, calories_kcal, highlight 'bestseller' | 'top_pick'), frozen with the revision, and
-- menu_item_revision_pairs (restaurant_id, revision_id, position 1 to 3, item_id).
```

### 3.3 Catalog

```sql
CREATE TABLE menus (                             -- one per restaurant in Phase 1 (D-15 [C])
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  name          text NOT NULL DEFAULT 'Menu',
  is_default    boolean NOT NULL DEFAULT true,
  created_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id)
);
CREATE UNIQUE INDEX one_default_menu ON menus (restaurant_id) WHERE is_default;

CREATE TABLE menu_categories (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL,
  menu_id       uuid NOT NULL,
  name_en       text NOT NULL CHECK (char_length(name_en) BETWEEN 1 AND 80),
  sort_order    int NOT NULL,
  visibility    text NOT NULL DEFAULT 'visible' CHECK (visibility IN ('visible','hidden')),
  archived_at   timestamptz,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  version       int NOT NULL DEFAULT 1,
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, menu_id) REFERENCES menus (restaurant_id, id)
);
-- Category visibility is a fast-update field, like item visibility (D-44).

CREATE TABLE menu_items (
  id                 uuid PRIMARY KEY,
  restaurant_id      uuid NOT NULL,
  category_id        uuid NOT NULL,
  sort_order         int NOT NULL,
  -- fast-update fields (D-63); classification of display rule and visibility: D-44
  price_mode         text NOT NULL DEFAULT 'listed' CHECK (price_mode IN ('listed','on_request')),   -- D-14
  availability       text NOT NULL DEFAULT 'available' CHECK (availability IN ('available','unavailable')),
  unavailable_display text CHECK (unavailable_display IN ('hide','show_as_unavailable')),  -- NULL = restaurant default
  visibility         text NOT NULL DEFAULT 'visible' CHECK (visibility IN ('visible','hidden')),
  -- latest approved governed content (on a live menu a Save also writes the new baseline; D-116)
  approved_revision_id       uuid,
  approved_photo_version_id  uuid,
  archived_at        timestamptz,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  version            int NOT NULL DEFAULT 1,
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, category_id) REFERENCES menu_categories (restaurant_id, id)
);
CREATE INDEX ON menu_items (restaurant_id, category_id, sort_order) WHERE archived_at IS NULL;

-- Price collection (D-14); a customer picks one entry when ordering (D-121, D-148)
CREATE TABLE menu_item_price_entries (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL,
  item_id       uuid NOT NULL,
  label_code    text,                            -- vocab 'price_label' (Half, Full, Regular, Large, Plate...) (D-43)
  label_custom  text CHECK (char_length(label_custom) <= 30),   -- restaurant-defined free-text label (D-43), shown as entered
  amount_paise  bigint NOT NULL CHECK (amount_paise > 0),    -- D-43 [C]: a valid price is above ₹0
  sort_order    int NOT NULL,
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id) ON DELETE CASCADE,
  CHECK (label_code IS NULL OR label_custom IS NULL)
);
CREATE INDEX ON menu_item_price_entries (item_id, sort_order);
-- Fast updates [R]: an edit changes amount, label or sort_order in place and keeps the entry id; only an entry
-- the user removes is deleted, and a new entry gets a new id. Offers depend on stable ids (menu_item_revision_offers).
-- Deferred constraint trigger price_entries_rule (D-43 [C]), on menu_items and on the entries: price_mode = 'listed'
-- requires 1..6 entries; 'on_request' requires none (price_entries_count).
-- D-43 [C] label rule (same trigger): a single entry may be unlabelled; with 2–6 entries every entry has
-- label_code or label_custom (price_entries_label). label_custom is trimmed, 1–30 characters.

-- Platform vocabularies (no restaurant_id; vocab_labels has the policies of §2)
CREATE TABLE vocab_terms (
  kind  text NOT NULL CHECK (kind IN ('dietary','allergen','price_label','taste_tag','featured_type','dietary_attribute',
                                      'cooking_request')),
  code  text NOT NULL,
  sort_order int NOT NULL DEFAULT 0,
  active boolean NOT NULL DEFAULT true,
  PRIMARY KEY (kind, code)
);
CREATE TABLE vocab_labels (
  kind text NOT NULL, code text NOT NULL,
  locale text NOT NULL CHECK (locale IN ('en','kn','hi','ta')),
  label text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 60),
  reviewed_by uuid REFERENCES users(id), reviewed_at timestamptz,   -- NULL: a draft, never public (D-114)
  PRIMARY KEY (kind, code, locale),
  FOREIGN KEY (kind, code) REFERENCES vocab_terms (kind, code)
);

CREATE TABLE menu_item_revisions (               -- governed content (D-10)
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL,
  item_id          uuid NOT NULL,
  revision_no      int NOT NULL,
  based_on_revision_id uuid,
  name_en          text NOT NULL CHECK (char_length(name_en) BETWEEN 1 AND 100),
  description_en   text CHECK (char_length(description_en) <= 500),
  ingredients_en   text[] NOT NULL DEFAULT '{}',
  dietary_class    text CHECK (dietary_class IN ('veg','non_veg','egg')),   -- D-16 [C]
  jain_friendly    boolean NOT NULL DEFAULT false, -- D-16 [C]: set only when the restaurant confirms (Owner or Manager approval of this revision)
  vegan            boolean NOT NULL DEFAULT false, -- D-16 [C]: same rule
  allergen_state   text NOT NULL DEFAULT 'not_provided'
                   CHECK (allergen_state IN ('contains','none_confirmed','not_provided')),   -- D-16
  allergen_codes   text[] NOT NULL DEFAULT '{}',  -- vocab 'allergen': FSSAI groups (gluten_cereals, crustaceans, milk, eggs,
                                                  -- fish, peanuts, tree_nuts, soybeans, sulphites); counsel check is a gate (D-16)
  offer_valid_from timestamptz,                   -- D-20 [C]: optional offer validity window (governed with the revision)
  offer_valid_to   timestamptz,
  CHECK (offer_valid_to IS NULL OR offer_valid_from IS NULL OR offer_valid_to > offer_valid_from),
  portion_en       text CHECK (char_length(portion_en) <= 80),
  cook_minutes     smallint CHECK (cook_minutes BETWEEN 1 AND 240),    -- D-191: these six are optional, governed with
  spice_level      smallint CHECK (spice_level BETWEEN 1 AND 5),       -- the revision and part of content_sha256
  serves_min       smallint CHECK (serves_min BETWEEN 1 AND 50),       -- (left out of the hash when absent)
  serves_max       smallint CHECK (serves_max BETWEEN 1 AND 50),
  calories_kcal    int CHECK (calories_kcal BETWEEN 1 AND 5000),
  highlight        text CHECK (highlight IN ('bestseller','top_pick')),
  CHECK ((serves_min IS NULL) = (serves_max IS NULL) AND serves_min <= serves_max),
  provenance       jsonb NOT NULL DEFAULT '{}'::jsonb,   -- per field: team_entered | restaurant_provided | ai_extracted
  content_sha256   bytea NOT NULL,                -- hash of canonical content; approvals reference it (D-11)
  state            text NOT NULL DEFAULT 'draft' CHECK (state IN
                   ('draft','internal_review','awaiting_approval','changes_requested','approved','superseded','discarded')),
  created_by       uuid NOT NULL REFERENCES users(id),
  editors          uuid[] NOT NULL DEFAULT '{}',  -- every user who saved the revision, once each: who is emailed when changes are requested
  version          int NOT NULL DEFAULT 1,        -- optimistic concurrency of a draft save (FR-4.12)
  submitted_at     timestamptz,
  dietary_confirmed_by  uuid REFERENCES users(id),   -- the Owner or Manager who confirmed diet and allergens (D-117)
  dietary_confirmed_at  timestamptz,
  dietary_confirmed_via text CHECK (dietary_confirmed_via IN ('app','phone','whatsapp')),
  dietary_recorded_by   uuid REFERENCES users(id),   -- the team member; set exactly when via is not app, never the confirmer
  review_comment   text CHECK (char_length(review_comment) <= 1000),   -- the changes-requested comment; not content, the immutability trigger ignores it
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id),
  UNIQUE (item_id, revision_no),
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id),
  FOREIGN KEY (restaurant_id, based_on_revision_id) REFERENCES menu_item_revisions (restaurant_id, id),
  CHECK ((allergen_state = 'contains') = (cardinality(allergen_codes) > 0)),
  CHECK (octet_length(content_sha256) = 32)
);
CREATE UNIQUE INDEX one_open_draft_per_item ON menu_item_revisions (item_id)
  WHERE state IN ('draft','internal_review','awaiting_approval','changes_requested');
-- Content fields are immutable once state leaves 'draft' (trigger revision_content_immutable, which compares OLD.state):
-- when the row was not a draft before or is not one after the UPDATE, no content column and no editors change; state,
-- submitted_at and version still do, so one UPDATE cannot change content and leave 'draft' together. A revision returns
-- to 'draft' only from 'internal_review' (old rows), so two UPDATEs cannot do it either.

ALTER TABLE menu_items ADD FOREIGN KEY (restaurant_id, approved_revision_id)
  REFERENCES menu_item_revisions (restaurant_id, id);

-- Offers (D-20 [C], thin release): display-only discount; the offer price is governed content, so it lives
-- in the item revision and is frozen by the baseline. The original price is the current fast-update price entry
-- with the same id ([R]: keyed by entry id, not position, so a reorder or a removed entry can never move an
-- offer to another price). Rendering [R]: an offer is shown only inside its validity window, only while its entry
-- exists and only while the offer amount is below the entry's current amount; otherwise it is hidden and flagged
-- for review (reconciliation check offer_entry_valid). publishing.due re-renders the public snapshot
-- when a window opens or closes.
CREATE TABLE menu_item_revision_offers (
  restaurant_id      uuid NOT NULL,
  revision_id        uuid NOT NULL,
  price_entry_id     uuid NOT NULL,              -- menu_item_price_entries.id; no FK: the entry may later be removed
                                                 -- by a fast update while this revision row stays immutable
  offer_amount_paise bigint NOT NULL CHECK (offer_amount_paise > 0),
  PRIMARY KEY (revision_id, price_entry_id),
  FOREIGN KEY (restaurant_id, revision_id) REFERENCES menu_item_revisions (restaurant_id, id) ON DELETE CASCADE
);
-- Immutable once the revision leaves 'draft' (trigger revision_offer_immutable: INSERT, UPDATE and DELETE only while the
-- parent revision is a draft, else check_violation revision_content_immutable); included in content_sha256.
-- app_tenant has no UPDATE on offers: a draft save deletes and inserts them again.
-- At most one approved revision per item (unique index one_approved_revision_per_item, WHERE state = 'approved').
-- Deferred constraint trigger approved_revision_rule, on menu_items (INSERT, UPDATE OF approved_revision_id) and on
-- menu_item_revisions (UPDATE OF state): at commit, a non-null approved_revision_id names a revision with the same
-- item_id and restaurant_id and state = 'approved' (doc 04 invariant 2). It re-reads the item's pointer at commit, so the
-- order of the statements of an approval does not matter: supersede the old revision, approve the new one, move the pointer.
-- Both triggers read the parent revision (offers) or the item and the pointed revision (the rule) with FOR SHARE, so a
-- concurrent transaction that has not committed makes the check wait and one that has is seen.

-- "Pairs well with" (D-191): at most three dishes of the menu, in order; part of content_sha256. The dish itself is
-- never one of them (the API refuses it). A dish archived later keeps its row, which is what was approved; the menu read
-- leaves it out and the next Save drops it. Immutable and granted like the offers (trigger revision_pair_immutable).
CREATE TABLE menu_item_revision_pairs (
  restaurant_id uuid     NOT NULL,
  revision_id   uuid     NOT NULL,
  position      smallint NOT NULL CHECK (position BETWEEN 1 AND 3),
  item_id       uuid     NOT NULL,
  PRIMARY KEY (revision_id, position),
  UNIQUE (revision_id, item_id),
  FOREIGN KEY (restaurant_id, revision_id) REFERENCES menu_item_revisions (restaurant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id)
);

-- Featured sections: later stage (Phase 1, after pilot validation). The thin-release offers section (D-20) is
-- derived from items with a current offer and needs no table.
CREATE TABLE featured_sections (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  type          text NOT NULL,
  enabled       boolean NOT NULL DEFAULT true,
  sort_order    int NOT NULL,
  UNIQUE (restaurant_id, type),
  UNIQUE (restaurant_id, id)
);
CREATE TABLE featured_section_items (
  restaurant_id uuid NOT NULL,
  section_id    uuid NOT NULL,
  item_id       uuid NOT NULL,
  sort_order    int NOT NULL,
  PRIMARY KEY (section_id, item_id),
  FOREIGN KEY (restaurant_id, section_id) REFERENCES featured_sections (restaurant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id)
);
```

**Built tables (T7).** `menus`, `menu_categories`, `menu_items`, `menu_item_price_entries`, `menu_item_revisions`, `vocab_terms` and `vocab_labels`, seeded with the `dietary`, `allergen`, `price_label` and `dietary_attribute` (`jain_friendly`, `vegan`; the columns of an item that carry those words) terms, their English labels and Claude's draft Kannada, Hindi and Tamil labels (D-114). `menu_items.approved_photo_version_id` is in §3.6. The five tenant tables have RLS enabled and forced with `tenant_isolation`, `migrator_all` and `readonly_read`, and no `internal_read` (§2). `app_tenant` and `app_platform` have `SELECT`, `INSERT` and `UPDATE` on them and `DELETE` on `menu_item_price_entries` only; `app_readonly` has `SELECT`; `app_public` has nothing until the public read path (T11). `app_tenant`, `app_platform` and `app_readonly` have `SELECT` on the vocabularies; `app_tenant` also has `UPDATE` of `label`, `reviewed_by` and `reviewed_at` under the policy of §2; only `app_migrator` adds or removes terms and labels. Further indexes: `menu_categories (restaurant_id, menu_id, sort_order) WHERE archived_at IS NULL`.

**Built tables (T8).** `menu_item_revision_offers` and `menu_item_revisions.review_comment`, with the trigger `revision_offer_immutable`, the index `one_approved_revision_per_item` and the deferred constraint trigger `approved_revision_rule` described above. The offer table has RLS enabled and forced with `tenant_isolation`, `migrator_all` and `readonly_read`, and no `internal_read`. `app_tenant` and `app_platform` have `SELECT`, `INSERT` and `DELETE` on it; `app_readonly` has `SELECT`. The validity dates of an offer are the two columns `offer_valid_from` and `offer_valid_to` of the revision. The rest of the workflow tables are in §3.5.

### 3.4 Translations (thin release; D-53, D-64, D-17, D-18, D-51, D-111 to D-114 confirmed)

English is canonical (D-17) and `en` is never a translation locale. `restaurants.enabled_locales` holds the languages the menu shows, and every change is audited (`restaurant.languages_changed`, D-120). Until onboarding ends the team translates its English draft, else the approved English, into those languages; afterwards translations are of approved English only (D-111, D-161). One table holds the three subject types, since their states, checks and approvals are the same. A translation becomes `outdated` when its own English text changes; only `approved` translations of the current English can be published, otherwise English is shown (D-18). Until AI translation drafts exist, `origin = 'human'`.

```sql
CREATE TABLE restaurant_language_approvers (     -- no longer written; kept for history (D-120)
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  locale        text NOT NULL CHECK (locale IN ('kn','hi','ta')),
  approver_kind text NOT NULL CHECK (approver_kind IN ('restaurant','menuly_team')),   -- restaurant = Owner or Manager (D-41, D-51)
  set_by        uuid NOT NULL REFERENCES users(id),
  set_at        timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (restaurant_id, locale)
);

CREATE TABLE translations (
  id                 uuid PRIMARY KEY,
  restaurant_id      uuid NOT NULL REFERENCES restaurants(id),
  locale             text NOT NULL CHECK (locale IN ('kn','hi','ta')),
  subject_type       text NOT NULL CHECK (subject_type IN ('item','category_name','price_label_custom')),
  item_id            uuid,
  category_id        uuid,
  label_text         text,                        -- the custom price label itself: one translation per distinct text
  subject_key        text GENERATED ALWAYS AS (coalesce(item_id::text, category_id::text, label_text)) STORED,
  source_revision_id uuid,                        -- the approved revision an item translation was written for
  source_sha256      bytea NOT NULL,              -- hash of the English text only, not of prices, offers or dietary data
  name               text,                        -- at most 150 (item), 120 (category name), 45 (price label)
  description        text CHECK (char_length(description) <= 750),
  ingredients        text[] NOT NULL DEFAULT '{}', -- at most 90 characters each
  portion            text CHECK (char_length(portion) <= 120),
  origin             text NOT NULL CHECK (origin IN ('ai_draft','human')), -- from a menu upload: ai_draft unless a person typed every text of it
  content_sha256     bytea NOT NULL,              -- the exact version a check, an approval and a decision name (D-11)
  state              text NOT NULL DEFAULT 'draft' CHECK (state IN
                     ('draft','checked','awaiting_approval','changes_requested','approved','outdated','superseded','discarded')),
  editors            uuid[] NOT NULL DEFAULT '{}',
  review_comment     text CHECK (char_length(review_comment) <= 1000),
  checked_by         uuid REFERENCES users(id),   -- Menuly's check (D-64, D-143); set together with checked_at
  checked_at         timestamptz,
  submitted_at       timestamptz,                 -- set at the first send, never cleared
  created_by         uuid NOT NULL REFERENCES users(id),
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  version            int NOT NULL DEFAULT 1,
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id),
  FOREIGN KEY (restaurant_id, category_id) REFERENCES menu_categories (restaurant_id, id),
  FOREIGN KEY (restaurant_id, source_revision_id) REFERENCES menu_item_revisions (restaurant_id, id)
);
-- Checks: exactly the subject column of the type is set; an item translation, and only that, names its source revision;
-- a row has a name unless it is a draft or discarded; the lengths above; both hashes are 32 bytes.
CREATE UNIQUE INDEX one_open_translation ON translations (restaurant_id, subject_type, subject_key, locale)
  WHERE state IN ('draft','checked','awaiting_approval','changes_requested');
CREATE UNIQUE INDEX one_live_translation ON translations (restaurant_id, subject_type, subject_key, locale)
  WHERE state IN ('approved','outdated');
CREATE INDEX ON translations (restaurant_id, locale, state);
-- Approvals of translations are rows in `approvals` (§3.5): item_translation or text_translation.
```

The trigger `translation_immutable` keeps the subject, locale and creator of a row; lets the text, the source and the editors change only in a row that was never sent, was a draft or checked, and is a draft afterwards; never clears `submitted_at`; and allows only these state changes: `draft → checked | approved | discarded`, `checked → draft | approved | awaiting_approval | discarded`, `awaiting_approval → approved | changes_requested | checked | draft`, `changes_requested → discarded`, `approved → outdated | superseded`, `outdated → superseded`. Both tables have RLS enabled and forced with `tenant_isolation`, `migrator_all` and `readonly_read`, and no `internal_read`; `app_tenant` and `app_platform` have `SELECT`, `INSERT` and `UPDATE`; `app_readonly` has `SELECT`.

### 3.5 Content workflow and approvals

```sql
CREATE TABLE review_requests (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  title         text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100 AND title = btrim(title)),
  state         text NOT NULL DEFAULT 'draft' CHECK (state IN
                ('draft','sent_to_owner','completed','partially_completed','cancelled')),
  created_by    uuid NOT NULL REFERENCES users(id),
  assigned_to   uuid REFERENCES users(id),       -- internal owner of the follow-up (D-40 [C])
  sent_at       timestamptz,
  first_viewed_at timestamptz,
  closed_at     timestamptz,
  version       int NOT NULL DEFAULT 1,          -- optimistic concurrency (FR-4.12)
  kind          text NOT NULL DEFAULT 'items' CHECK (kind IN ('items','onboarding')),  -- onboarding: the whole menu (D-143), one open per restaurant
  locale        text CHECK (locale IN ('kn','hi','ta')),  -- a request of one language holds its translations (D-113); NULL: item revisions
  target_count            int NOT NULL DEFAULT 0 CHECK (target_count >= 0),     -- the counts are kept in the
  pending_count           int NOT NULL DEFAULT 0 CHECK (pending_count >= 0),    -- transaction that changes the targets,
  approved_count          int NOT NULL DEFAULT 0 CHECK (approved_count >= 0),   -- so the queue reads no targets
  changes_requested_count int NOT NULL DEFAULT 0 CHECK (changes_requested_count >= 0),
  archived_count          int NOT NULL DEFAULT 0 CHECK (archived_count >= 0),   -- targets set aside: subject archived, or its English changed
  created_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id)
);
CREATE INDEX ON review_requests (assigned_to, state);

-- One row per approval decision (D-11, D-12, D-64, D-108 to D-110, D-143, D-144). An Owner's or Manager's Save and
-- onboarding approval are restaurant_approver rows; the team's Save after onboarding is menuly_on_request and names
-- its change request. The other capacities, the evidence columns and their channels are for old rows only.
CREATE TABLE approvals (
  id                    uuid PRIMARY KEY,
  restaurant_id         uuid NOT NULL REFERENCES restaurants(id),
  target_type           text NOT NULL CHECK (target_type IN ('item_revision','photo_version','branding_revision','item_translation','text_translation')),
  target_id             uuid NOT NULL,
  target_content_sha256 bytea NOT NULL CHECK (octet_length(target_content_sha256) = 32),   -- the exact approved version
  approver_user_id      uuid NOT NULL REFERENCES users(id),   -- the Owner or Manager; the internal approver on behalf or for an own edit
  approver_capacity     text NOT NULL CHECK (approver_capacity IN
                        ('restaurant_approver','menuly_language_approver','menuly_on_behalf','platform_owner_own_edit','menuly_on_request')),
  change_request_id     uuid,                    -- set exactly when the capacity is menuly_on_request (change_requests below)
  approved_at           timestamptz NOT NULL,    -- external: the time the approver agreed (evidence_agreed_at); otherwise the recording time
  channel               text NOT NULL CHECK (channel IN
                        ('in_app_save_and_approve','in_app_review','external_recorded','internal_on_behalf')),
  recorded_by_user_id   uuid REFERENCES users(id),       -- employee who recorded an external approval
  recorded_at           timestamptz NOT NULL DEFAULT now(),
  evidence_method             text CHECK (evidence_method IN ('whatsapp','phone','in_person','email')),   -- D-108
  evidence_agreed_by_user_id  uuid REFERENCES users(id),    -- an active Owner or Manager (service rule)
  evidence_agreed_at          timestamptz,
  evidence_note               text CHECK (char_length(evidence_note) BETWEEN 1 AND 2000 AND evidence_note = btrim(evidence_note)),
  review_target_id      uuid,
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, review_target_id) REFERENCES review_targets (restaurant_id, id),
  -- the four evidence columns are all null or all set
  CONSTRAINT approvals_evidence_all_or_none CHECK ((evidence_method IS NULL) = (evidence_agreed_by_user_id IS NULL)
    AND (evidence_method IS NULL) = (evidence_agreed_at IS NULL) AND (evidence_method IS NULL) = (evidence_note IS NULL)),
  -- capacity and channel pair as: restaurant_approver with in_app_save_and_approve, in_app_review or external_recorded;
  -- menuly_on_behalf with internal_on_behalf; platform_owner_own_edit and menuly_on_request with in_app_save_and_approve;
  -- menuly_language_approver with in_app_review (T8a)
  CONSTRAINT approvals_capacity_channel CHECK (
    (approver_capacity = 'restaurant_approver' AND channel IN ('in_app_save_and_approve','in_app_review','external_recorded'))
    OR (approver_capacity = 'menuly_on_behalf' AND channel = 'internal_on_behalf')
    OR (approver_capacity = 'platform_owner_own_edit' AND channel = 'in_app_save_and_approve')
    OR (approver_capacity = 'menuly_language_approver' AND channel = 'in_app_review')
    OR (approver_capacity = 'menuly_on_request' AND channel = 'in_app_save_and_approve')),
  -- evidence is set exactly when the channel is external_recorded or internal_on_behalf; a Platform Owner's own edit may carry it (D-109)
  CONSTRAINT approvals_evidence_by_channel CHECK (
    CASE WHEN channel IN ('external_recorded','internal_on_behalf') THEN evidence_method IS NOT NULL
         WHEN approver_capacity = 'platform_owner_own_edit' THEN true
         ELSE evidence_method IS NULL END),
  CONSTRAINT approvals_recorder_by_channel CHECK ((recorded_by_user_id IS NOT NULL) = (channel = 'external_recorded')),
  CONSTRAINT approvals_recorder_not_approver CHECK (recorded_by_user_id IS NULL OR recorded_by_user_id <> approver_user_id),
  CONSTRAINT approvals_language_approver_target CHECK (approver_capacity <> 'menuly_language_approver' OR target_type IN ('item_translation','text_translation'))
);
CREATE INDEX ON approvals (restaurant_id, target_type, target_id);

CREATE TABLE review_targets (
  id                uuid PRIMARY KEY,
  restaurant_id     uuid NOT NULL,
  review_request_id uuid NOT NULL,
  target_type       text NOT NULL CHECK (target_type IN ('item_revision','photo_version','branding_revision','item_translation','text_translation')),
  target_id         uuid NOT NULL,
  target_content_sha256 bytea NOT NULL CHECK (octet_length(target_content_sha256) = 32),   -- exact version under review
  decision          text NOT NULL DEFAULT 'pending' CHECK (decision IN ('pending','approved','changes_requested','item_archived','source_changed','replaced')),  -- the last three: set aside, the item archived, its English changed or a save replaced the version
  approval_id       uuid,                        -- set when approved
  comment           text CHECK (char_length(comment) <= 1000),
  decided_at        timestamptz,
  decided_by        uuid REFERENCES users(id),
  UNIQUE (restaurant_id, id),
  UNIQUE (review_request_id, target_type, target_id),
  FOREIGN KEY (restaurant_id, review_request_id) REFERENCES review_requests (restaurant_id, id),
  FOREIGN KEY (restaurant_id, approval_id) REFERENCES approvals (restaurant_id, id),
  CHECK (decision <> 'changes_requested' OR comment IS NOT NULL)
);
CREATE INDEX ON review_targets (restaurant_id, target_type, target_id) WHERE decision = 'pending';
-- Service rule (D-41): approver_capacity = 'restaurant_approver' requires an active Owner or Manager membership at approved_at.
-- Service rule (D-12, D-110): an item_revision whose dietary class, attributes, allergen state or allergen codes differ from the
-- item's approved revision (or that sets them for the first time) accepts only the channels in_app_save_and_approve,
-- in_app_review and internal_on_behalf; external_recorded is refused for it.
-- Service rule: a revision is a pending target of at most one review request in state sent_to_owner.
-- Approvals are append-only (no UPDATE or DELETE grant).

CREATE TABLE change_requests (                   -- D-144: proof that the restaurant asked; insert only
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  asked_by      text NOT NULL CHECK (char_length(asked_by) BETWEEN 1 AND 100),   -- never in a log or an event
  asked_via     text NOT NULL CHECK (asked_via IN ('phone','whatsapp','email','in_person')),
  asked_at      timestamptz NOT NULL,
  note          text CHECK (char_length(note) BETWEEN 1 AND 2000),               -- never in a log or an event
  screenshot_asset_id uuid,                      -- private; FOREIGN KEY (restaurant_id, screenshot_asset_id) to media_assets
  recorded_by   uuid NOT NULL REFERENCES users(id),
  recorded_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id),
  CHECK (note IS NOT NULL OR screenshot_asset_id IS NOT NULL)
);
CREATE TABLE team_changes (                      -- what the Owner is told: every change by the team after onboarding, and a diet confirmation it records at any time
  id                uuid PRIMARY KEY,
  restaurant_id     uuid NOT NULL REFERENCES restaurants(id),
  change_request_id uuid,                        -- NULL for a change that needs none (a hide)
  event_id          uuid NOT NULL,               -- the audit event of the change
  kind              text NOT NULL CHECK (kind IN
                    ('text','price','availability','structure','visibility','settings','translation','languages','dietary','photo','branding','restored','contacts')),
  subject_type      text NOT NULL,
  subject_id        uuid NOT NULL,
  detail            jsonb NOT NULL DEFAULT '{}', -- old and new value where short: a price in paise
  made_by           uuid NOT NULL REFERENCES users(id),
  made_at           timestamptz NOT NULL,
  emailed_at        timestamptz,                 -- NULL until the Owner was emailed; the worker sets it
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, change_request_id) REFERENCES change_requests (restaurant_id, id)
);
-- Both: RLS with tenant_isolation, migrator_all and readonly_read; app_tenant has SELECT and INSERT, app_platform
-- SELECT and UPDATE of team_changes.emailed_at. The service rule (D-144): a change by the team after onboarding names
-- a request recorded by that person in the last 24 hours, in the same transaction; hiding needs none.
```

**Built tables (T8).** `review_requests`, `review_targets` and `approvals`, as above, with RLS enabled and forced (`tenant_isolation`, `migrator_all`, `readonly_read`); `review_requests` also has `internal_read` (§2), the other two none. `app_tenant` and `app_platform` have `SELECT`, `INSERT` and `UPDATE` on `review_requests` and `review_targets` (and `DELETE` on `review_targets`, which a trigger refuses unless the request is a draft), and `SELECT` and `INSERT` on `approvals`. A second trigger keeps a target as evidence: its request, type and target never change; while the request is a draft only its hash changes (the send freezes it); once the request is sent a pending target is decided once, and a decided target, or any target of a closed or cancelled request, never changes; `app_readonly` has `SELECT` on all three; `app_public` has nothing. There is no `evidence_asset_id`: a screenshot belongs to the change request and is reached through `change_request_id` (§3.13). The trigger `translations_reopen_on_cancel` returns the waiting translations of a cancelled request of one language to `checked`, whoever cancels it.

### 3.6 Media and photos (in the thin release, D-66)

```sql
CREATE TABLE media_assets (
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL REFERENCES restaurants(id),
  purpose          text NOT NULL CHECK (purpose IN
                   ('dish_photo','change_request_proof','logo','cover','approval_evidence','menu_source','menu_source_own')),
                                                 -- the migrations allow a purpose from the task that builds its upload
  bucket           text NOT NULL,                -- always the private bucket
  storage_key      text NOT NULL UNIQUE,
  original_filename text,
  detected_type    text,                         -- from magic bytes, not client MIME
  byte_size        bigint,
  sha256           bytea,
  width            int, height int, page_count int,
  validation_state text NOT NULL DEFAULT 'pending' CHECK (validation_state IN ('pending','valid','rejected')),
  rejection_reason text,
  uploaded_by      uuid NOT NULL REFERENCES users(id),
  created_at       timestamptz NOT NULL DEFAULT now(),
  completed_at     timestamptz,                  -- the uploader said the file is there; the check is enqueued once
  deleted_at       timestamptz,
  UNIQUE (restaurant_id, id)
);
CREATE INDEX ON media_assets (restaurant_id, sha256);
CREATE INDEX ON media_assets (restaurant_id, purpose, created_at);  -- the count of the photo limit (D-186)
-- app_tenant may insert and set completed_at only; the worker writes the result of the check.

CREATE TABLE media_pages (                       -- clean page pictures of a menu source (D-137)
  restaurant_id uuid NOT NULL,
  asset_id      uuid NOT NULL,
  page_no       int NOT NULL CHECK (page_no >= 1),
  storage_key   text NOT NULL UNIQUE,
  width         int NOT NULL, height int NOT NULL,
  PRIMARY KEY (asset_id, page_no),
  FOREIGN KEY (restaurant_id, asset_id) REFERENCES media_assets (restaurant_id, id)
);

CREATE TABLE media_renditions (                  -- small pictures of a dish photo, made when the file is checked
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL,
  asset_id      uuid NOT NULL,
  format        text NOT NULL CHECK (format IN ('webp','jpeg')),   -- D-30 [C]; AVIF only by a later founder decision (new migration)
  width         int NOT NULL, height int NOT NULL,
  byte_size     bigint NOT NULL,
  storage_key   text NOT NULL UNIQUE,            -- private
  created_at    timestamptz NOT NULL DEFAULT now(),
  published_name text UNIQUE,                    -- the public copy under media/published/: {32 hex}-{width}.webp or .jpg
  published_at  timestamptz,                     -- when it was copied for the public menu
  unused_since  timestamptz,                     -- since when no live menu has used it
  -- app_tenant reads; only the worker (app_platform) writes.
  FOREIGN KEY (restaurant_id, asset_id) REFERENCES media_assets (restaurant_id, id),
  UNIQUE (asset_id, format, width)
);

-- photography_jobs and photo_tasks belong to the photography package.
CREATE TABLE photography_jobs (                -- next phase, D-182: not built
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL REFERENCES restaurants(id),
  intake           text NOT NULL CHECK (intake IN ('restaurant_supplied','on_site','ai_generated')),  -- D-66, D-99 [C]
  state            text NOT NULL DEFAULT 'requested' CHECK (state IN
                   ('requested','scheduled','in_progress','in_review','completed','cancelled')),
  scheduled_start  timestamptz,
  location_notes   text,
  assigned_to      uuid REFERENCES users(id),    -- D-40 [C]; a Photographer sees only jobs assigned to them (D-41a)
  service_record_id uuid,
  created_by       uuid NOT NULL REFERENCES users(id),
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id)
);

CREATE TABLE photo_tasks (                     -- next phase, D-182: not built
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL,
  job_id           uuid NOT NULL,
  item_id          uuid NOT NULL,
  state            text NOT NULL DEFAULT 'awaiting_source' CHECK (state IN
                   ('awaiting_source','received','editing','preview_ready','client_review',
                    'changes_requested','approved','cancelled')),
  assigned_editor  uuid REFERENCES users(id),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  version          int NOT NULL DEFAULT 1,
  UNIQUE (restaurant_id, id),
  UNIQUE (job_id, item_id),
  FOREIGN KEY (restaurant_id, job_id) REFERENCES photography_jobs (restaurant_id, id),
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id)
);

CREATE TABLE photo_versions (                    -- the photo of a dish, governed content (doc 04 §5.5)
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL,
  item_id          uuid NOT NULL,
  version_no       int NOT NULL CHECK (version_no >= 1),
  source           text NOT NULL CHECK (source IN ('restaurant_original','ai_generated')),
                                                 -- D-99, D-119 [C]: stored, not shown in the dashboards; never in the public snapshot
  source_asset_id  uuid NOT NULL,                -- the photo as received, or the AI image (D-66)
  edited_asset_id  uuid,                         -- the edited photo, when the team changed it (D-66)
  content_sha256   bytea NOT NULL,               -- hash of the shown file (edited, else as received); approvals reference it
  integrity_checklist jsonb NOT NULL,            -- originals: actual_dish, no_added_or_removed_ingredients, no_portion_change,
                                                 -- no_material_change; ai_generated: matches_description,
                                                 -- no_absent_ingredients, resembles_actual_dish
  state            text NOT NULL CHECK (state IN ('waiting','changes_requested','approved','superseded')),
  review_comment   text CHECK (char_length(review_comment) <= 1000),
  confirmed_by     uuid REFERENCES users(id),    -- D-183 [C]: who, when and how, set together; always on an approved version.
                                                 -- change_request: the team member who recorded it; the approval names the request
  confirmed_at     timestamptz,
  confirmed_via    text CHECK (confirmed_via IN ('in_app','onboarding_approval','change_request')),
  created_by       uuid NOT NULL REFERENCES users(id),
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id),
  UNIQUE (item_id, version_no),
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id),
  FOREIGN KEY (restaurant_id, source_asset_id) REFERENCES media_assets (restaurant_id, id),
  FOREIGN KEY (restaurant_id, edited_asset_id) REFERENCES media_assets (restaurant_id, id)
);
-- At most one open (waiting, changes_requested) and one approved version per item (partial unique indexes).
-- Trigger photo_version_frozen: only state and review_comment change, and confirmed_* are set once.

ALTER TABLE menu_items ADD FOREIGN KEY (restaurant_id, approved_photo_version_id)
  REFERENCES photo_versions (restaurant_id, id);
-- Deferred constraint trigger approved_photo_rule, as approved_revision_rule: at commit the pointer names an
-- approved version of the same item.
```

`photo_versions` has RLS enabled and forced (`tenant_isolation`, `migrator_all`, `readonly_read`) and no `internal_read`; `app_tenant` has `SELECT`, `INSERT` and `UPDATE`, `app_readonly` and `app_platform` `SELECT`. On `media_renditions`, `app_platform` has `SELECT`, `INSERT` and `UPDATE` of the three public-copy columns, `app_tenant` and `app_readonly` `SELECT`.

### 3.7 Menu import (AI menu reader, D-137)

```sql
CREATE TABLE menu_imports (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  side          text NOT NULL DEFAULT 'team' CHECK (side IN ('team','restaurant')),  -- who made it; each sees its own
  state         text NOT NULL DEFAULT 'uploaded' CHECK (state IN
                ('uploaded','reading','ready','failed','applied','discarded')),   -- doc 04 §5.10
  locales       text[] NOT NULL CHECK (locales <@ ARRAY['en','kn','hi','ta'] AND 'en' = ANY (locales)),
  created_by    uuid NOT NULL REFERENCES users(id),
  created_at    timestamptz NOT NULL DEFAULT now(),
  applied_at    timestamptz,
  applied_by    uuid REFERENCES users(id),
  translate_until timestamptz,                   -- set while the translating job runs; past means it stopped
  translate_error text,
  UNIQUE (restaurant_id, id)
);
CREATE TABLE menu_import_sources (
  restaurant_id uuid NOT NULL,
  import_id     uuid NOT NULL,
  asset_id      uuid NOT NULL,
  sort_order    int NOT NULL,
  PRIMARY KEY (import_id, asset_id),
  FOREIGN KEY (restaurant_id, import_id) REFERENCES menu_imports (restaurant_id, id),
  FOREIGN KEY (restaurant_id, asset_id) REFERENCES media_assets (restaurant_id, id)
);
CREATE TABLE menu_import_pages (                 -- one per page to read, so a failed page is sent again alone
  restaurant_id uuid NOT NULL,
  import_id     uuid NOT NULL,
  seq           int NOT NULL,                    -- the page's place in the import
  asset_id      uuid NOT NULL,
  page_no       int NOT NULL,
  state         text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','done','failed')),
  error         text,
  PRIMARY KEY (import_id, seq),
  FOREIGN KEY (restaurant_id, import_id) REFERENCES menu_imports (restaurant_id, id),
  FOREIGN KEY (restaurant_id, asset_id) REFERENCES media_assets (restaurant_id, id)
);
CREATE TABLE ai_runs (                           -- shared by extraction and translation
  id             uuid PRIMARY KEY,
  restaurant_id  uuid NOT NULL REFERENCES restaurants(id),
  purpose        text NOT NULL CHECK (purpose IN ('extraction','translation')),   -- 'delivery_orders' comes with Delivery orders;
                                                 -- its raw_output keeps only the fields of D-154
  provider       text NOT NULL,
  model          text NOT NULL,
  provider_job_id text,                          -- Extract runs as a job that is asked for its result
  prompt_version text NOT NULL,                  -- the version of the JSON schema and its instructions
  input_ref      jsonb NOT NULL,
  raw_output     jsonb,
  error          text,
  pages          int,                            -- counted per purpose for the restaurant's daily page limits (D-137, D-154)
  input_tokens   int, output_tokens int,
  started_at     timestamptz NOT NULL DEFAULT now(),
  finished_at    timestamptz,
  UNIQUE (restaurant_id, id)
);
CREATE TABLE menu_import_rows (
  id              uuid PRIMARY KEY,
  restaurant_id   uuid NOT NULL,
  import_id       uuid NOT NULL,
  ai_run_id       uuid,
  kind            text NOT NULL CHECK (kind IN ('category','item')),
  parent_row_id   uuid,
  sort_order      int NOT NULL,                  -- follows the pages, also for a page read later
  page_seq        int,                           -- NULL: added by a person
  source_ref      jsonb,                         -- {asset_id, page_no, box, price_box}
  flags           text[] NOT NULL DEFAULT '{}',  -- price_missing, price_unclear, several_prices, possible_double,
                                                 -- category_unsure, indic_text, no_english
  price_mode      text CHECK (price_mode IN ('listed','on_request')),
  prices          jsonb NOT NULL DEFAULT '[]',   -- [{label_code, amount_paise}]; any other label is a text of the row
  price_printed   text,                          -- as read
  price_confidence real,
  double_of       jsonb,                         -- {name, item_id | row_id} of the dish it may repeat (FR-5.8)
  dietary         jsonb,                         -- a dish's diet and allergens typed by an Owner or Manager; NULL: none
                                                 -- CHECK (dietary IS NULL OR kind = 'item')
  review_state    text NOT NULL DEFAULT 'pending' CHECK (review_state IN ('pending','accepted','rejected')),
  applied_entity_id uuid,                        -- idempotent apply
  corrected       boolean NOT NULL DEFAULT false,  -- a person changed what was read (ME-4)
  version         int NOT NULL DEFAULT 1,        -- optimistic concurrency of a check
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, import_id) REFERENCES menu_imports (restaurant_id, id),
  FOREIGN KEY (restaurant_id, ai_run_id) REFERENCES ai_runs (restaurant_id, id),
  FOREIGN KEY (restaurant_id, parent_row_id) REFERENCES menu_import_rows (restaurant_id, id)
);
CREATE TABLE menu_import_texts (
  restaurant_id uuid NOT NULL,
  row_id        uuid NOT NULL,
  field         text NOT NULL CHECK (field IN ('name','description','price_label')),
  position      int NOT NULL DEFAULT 0,          -- of the price a label belongs to
  locale        text NOT NULL CHECK (locale IN ('en','kn','hi','ta')),
  text          text NOT NULL,
  origin        text NOT NULL CHECK (origin IN ('printed','ai_draft','human')),
  made_from     text,                            -- a draft: the locale it was translated from; set for ai_draft only
  confidence    real,                            -- from the provider; low values are highlighted (D-137)
  box           jsonb,                           -- NULL for a printed text: no place on the page, so it is highlighted
  state         text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','accepted')),
  PRIMARY KEY (row_id, field, position, locale),
  FOREIGN KEY (restaurant_id, row_id) REFERENCES menu_import_rows (restaurant_id, id)
);
```

### 3.8 Publishing and QR (D-62, D-63, D-116, D-143, D-144, D-03)

```sql
-- Versions of the live menu (the published baseline, doc 03 §7). A version is written by the first
-- publication, by each Save on a live menu and by going back to an earlier version. It never changes.
CREATE TABLE publications (
  restaurant_id        uuid NOT NULL REFERENCES restaurants(id),
  version_no           int NOT NULL,
  kind                 text NOT NULL CHECK (kind IN ('first','save','restore')),
  actor_user_id        uuid NOT NULL REFERENCES users(id),   -- an Owner or Manager, or the team on request (D-116, D-143, D-144)
  change_request_id    uuid,                     -- the restaurant's recorded request the team saved on
  restored_from        int,                      -- the version gone back to; set exactly when kind = 'restore'
  branding_revision_id uuid,                     -- the approved branding of this version
  changes              jsonb NOT NULL,           -- IDs of dishes and categories added, changed and removed; no text
  created_at           timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (restaurant_id, version_no),
  FOREIGN KEY (restaurant_id, change_request_id) REFERENCES change_requests (restaurant_id, id),
  FOREIGN KEY (restaurant_id, restored_from) REFERENCES publications (restaurant_id, version_no),
  FOREIGN KEY (restaurant_id, branding_revision_id) REFERENCES branding_revisions (restaurant_id, id)
);

-- What a version holds. A row holds from from_version up to to_version, the first version without it
-- (NULL while the newest version has it), so a Save writes only what it changed. A partial unique index
-- keeps one open row for each subject. A row is closed once (a trigger). Prices, sold-out marks and
-- hidden dishes are not part of a version (D-63). from_version and to_version name versions.
CREATE TABLE publication_items (
  restaurant_id    uuid NOT NULL,
  item_id          uuid NOT NULL,
  from_version     int NOT NULL,
  to_version       int,
  revision_id      uuid NOT NULL,                -- an approved revision
  photo_version_id uuid,                         -- approved photo version, confirmed (D-183)
  category_id      uuid NOT NULL,                -- no foreign key: its check would lock a category that another Save
                                                 -- holds while it waits for the publish lock; menu_items checks the ID
  sort_order       int NOT NULL,
  PRIMARY KEY (restaurant_id, item_id, from_version),
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id),
  FOREIGN KEY (restaurant_id, revision_id) REFERENCES menu_item_revisions (restaurant_id, id),
  FOREIGN KEY (restaurant_id, photo_version_id) REFERENCES photo_versions (restaurant_id, id)
);

CREATE TABLE publication_categories (
  restaurant_id uuid NOT NULL,
  category_id   uuid NOT NULL,
  from_version  int NOT NULL,
  to_version    int,
  name_en       text NOT NULL,
  sort_order    int NOT NULL,
  PRIMARY KEY (restaurant_id, category_id, from_version),
  FOREIGN KEY (restaurant_id, category_id) REFERENCES menu_categories (restaurant_id, id)
);

-- Approved translations of a version (D-51, D-17). Absent row => English shown for that locale (D-18).
-- translation_id has no foreign key, for the reason category_id has none; rows of translations are
-- never deleted, and the ID is copied from that table in the statement that writes the row.
CREATE TABLE publication_translations (
  restaurant_id  uuid NOT NULL,
  translation_id uuid NOT NULL,                  -- an 'approved' translation of the published English
  locale         text NOT NULL CHECK (locale IN ('kn','hi','ta')),
  subject_type   text NOT NULL CHECK (subject_type IN ('item','category_name','price_label_custom','restaurant')),
  subject_key    text NOT NULL,                  -- translations.subject_key: an ID, or the label text
  from_version   int NOT NULL,
  to_version     int,
  PRIMARY KEY (restaurant_id, subject_type, subject_key, locale, from_version)
);

-- What customers receive: always rendered from one version + current fast-update fields
CREATE TABLE public_snapshots (
  id              uuid PRIMARY KEY,
  restaurant_id   uuid NOT NULL REFERENCES restaurants(id),
  version_no      int NOT NULL,                  -- the version it was rendered from
  trigger         text NOT NULL CHECK (trigger IN ('publish','change','restore','scheduled')),
  source_event_id uuid,                          -- the audit event of the change that caused it
  schema_version  int NOT NULL,
  document        jsonb NOT NULL,                -- public-safe document only (allow-listed fields)
  sha256          bytea NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, version_no) REFERENCES publications (restaurant_id, version_no)
);

-- The live menu of a restaurant and how its last render went. Only the worker writes it, so no Save
-- holds it: restaurants carries no pointer to the live version.
CREATE TABLE public_menus (
  restaurant_id      uuid PRIMARY KEY REFERENCES restaurants(id),
  snapshot_id        uuid,                       -- what customers receive
  version_no         int,
  first_published_at timestamptz,                -- set once (a trigger); starts the trial (D-05)
  checked_at         timestamptz,
  failed_at          timestamptz,
  failed_code        text CHECK (char_length(failed_code) BETWEEN 1 AND 100),
  FOREIGN KEY (restaurant_id, snapshot_id) REFERENCES public_snapshots (restaurant_id, id),
  FOREIGN KEY (restaurant_id, version_no) REFERENCES publications (restaurant_id, version_no)
);

ALTER TABLE restaurants ADD FOREIGN KEY (id, approved_branding_revision_id) REFERENCES branding_revisions (restaurant_id, id);
```

The six publishing tables have RLS enabled and forced (`tenant_isolation`, `migrator_all`, `readonly_read`) and no `internal_read`. `app_tenant` (the API) has `SELECT` and `INSERT` on the four `publication` tables, `UPDATE (to_version)` on the three row tables and `SELECT` on `public_menus`. `app_platform` (the worker) has `SELECT` on the `publication` tables and on what a render reads, `photo_versions` and `branding_revisions` included, and `SELECT, INSERT, UPDATE, DELETE` on `public_snapshots` and `public_menus`. `app_readonly` has `SELECT`; `app_diner` nothing.

The render (doc 03 §7.2) takes `pg_advisory_xact_lock` on `render:{restaurant}`, one render at a time, never the publish lock. It names the restaurant in every statement. `public_menus.version_no` is the version the live answer was last built from, so "the newest version is live" reads `version_no` = the newest; a newer version whose answer is equal keeps the snapshot, whose own `version_no` stays the one it was made from. `checked_at` is the time taken before that version was read. `document` holds every language of the menu, and `sha256` is of it as compact JSON. A diner receives English plus one language of it, as compact JSON (not as the `jsonb` column prints it, with spaces); the size limits (QR-4) are of that answer.

The public read path uses its own role `app_public` **[R]** and a read-only repository. It selects only `restaurants (id, slug, status, qr_code, listed_in_search)`, `restaurant_slug_history`, `dining_tables (restaurant_id, qr_code, removed_at)`, `public_menus (restaurant_id, snapshot_id)` and `public_snapshots (id, restaurant_id, sha256, document)`, through column-level `SELECT` grants and RLS policies for that role: a `public_snapshots` row is visible only when its restaurant's `public_menus.snapshot_id` points to it; `restaurant_slug_history` for redirects. `app_public` has no grant on revisions, approvals, baselines, users or any other table, so a bug in the public path cannot read them.

Going back to an earlier version (D-197) is one transaction, in the lock order: the restaurant row (the change gate, so no other write of the menu runs), the open review requests, the menu, every category and dish, archived ones included (`FOR NO KEY UPDATE`, so that table orders, whose lines refer to dishes, go on), and the publish lock last. It unarchives the version's categories and dishes and archives what was added since; stores differing content as new approved rows (approvals with capacity `menuly_on_request` and the change request; a translation that returns is a copy, so approved rows never come back to life); and writes one `publications` row with `kind = 'restore'`. No old row changes its content.

Retention **[R]**: versions and their rows are kept for the life of the account (rollback history, D-62). Snapshots over 90 days old that are neither live nor the last of their version are removed by `publishing.due` (each is reproducible from its version and the audit log).

### 3.9 Analytics

First pilot (D-23, confirmed): only restaurant-level QR opens and menu visits, aggregated from the API log and the Caddy access log into `public_traffic_daily` (§3.11a). **No customer-side event table exists in the thin release.**

Later Phase 1 analytics (dish/category/language views, unique visitors) will add an event table only after legal review. Unique visitors use device-local first-visit flags (D-23, confirmed): the browser sends only a boolean "first visit today/this week"; no identifier is stored or sent. The design keeps events per restaurant origin, with no cross-restaurant identifier and no IP or user-agent storage.

### 3.10 Trial, billing and service records

The trial and subscription as built (migration 00060):

```sql
ALTER TABLE restaurants ADD COLUMN menuly_paused_at timestamptz;   -- Menuly's own pause (D-198)

CREATE TABLE subscriptions (                   -- one row for each restaurant that has been live
  restaurant_id   uuid PRIMARY KEY REFERENCES restaurants(id),
  state           text NOT NULL CHECK (state IN ('trialing','trial_ended','active','grace','lapsed')),
  trial_starts_at timestamptz NOT NULL,        -- = public_menus.first_published_at; never reset (D-05)
  trial_ends_at   timestamptz NOT NULL,        -- 30 days later; movable only on a test restaurant
  paid_until      date,                        -- the last day paid for, India time
  pauses_at       timestamptz,                 -- when the automatic pause comes or came
  paused_at       timestamptz,                 -- set once it took effect
  access_ends_at  timestamptz,                 -- 30 days after paused_at
  updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE owner_notices (                   -- notices to the Owner (D-198, D-199), each emailed by the worker
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  kind          text NOT NULL CHECK (kind IN ('trial_7','trial_3','trial_1','trial_paused','grace_started',
                  'grace_last','lapse_paused','access_7','menuly_paused','menuly_resumed')),
  due_on        date NOT NULL,
  event_on      date NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  emailed_at    timestamptz,
  skipped_at    timestamptz                    -- replaced or no longer true: not sent
);
-- A reminder is written once; Menuly's pause and its end are told each time.
CREATE UNIQUE INDEX owner_notices_once ON owner_notices (restaurant_id, kind, event_on)
  WHERE kind NOT IN ('menuly_paused','menuly_resumed');
```

**The rule** (`billing.Work`, no database). The trial ends 30 days after the first publication, a lapsed paid time has 7 more days, and at a restaurant that takes orders the automatic pause comes at 05:00 India time **[C]** D-04, D-31, D-198. How the rule works this out is **[R]**. A paid time runs to the end of the `paid_until` day in India; the later of the two counts, and gives the state and the cause of the pause: where a test restaurant's trial was moved past the paid time, it is the trial's. The pause comes then, or, at a restaurant that takes orders, at the next 05:00 India time; once it took effect it stays until something is paid. It never starts before the menu was really paused: when table orders are switched off before the planned 05:00, it starts when the standing is next worked out. No pause starts or ends while the restaurant has left; one taken before is kept.

| Facts | `status` | `dashboard_access` |
| --- | --- | --- |
| Live, trial running or paid | `active` | `full` |
| Paused by Menuly only | `paused` | `full` |
| Trial ended, or 7 extra days over | `paused` | `read_only` for 30 days (`trial_ended` or `paid_lapse`), then `none` (`recovery_ended`) |
| Left Menuly | `churned` | `none` |

`app_tenant` reads `subscriptions` and writes a standing only through `set_restaurant_standing` (`SECURITY DEFINER`; the transaction's restaurant, by an active Platform Owner or Menuly Admin; never back to `onboarding`, and a trial's end changes only at a test restaurant); it may read and add `owner_notices`. `app_platform` writes both. `app_public` and `app_diner` have no access. `end_closed_restaurant_sessions` (`SECURITY DEFINER`) revokes the restaurant sessions of members of a closed restaurant who have no other open one; it holds those members' rows first, so two restaurants closing at once cannot both miss a session.

Plans, prices and service records are not built yet (subscription price ₹1,000 per month, D-93; plans D-138):

```sql
CREATE TABLE plans (
  id             uuid PRIMARY KEY,
  name           text NOT NULL,
  price_paise    bigint CHECK (price_paise > 0),    -- set by the founder, editable by a Menuly Admin; never hard-coded (subscription price ₹1,000 per month = 100000 paise, no GST in Phase 1, D-93)
  billing_period text CHECK (billing_period IN ('monthly','quarterly','yearly')),
  trial_days     int NOT NULL DEFAULT 30,        -- D-05
  active         boolean NOT NULL DEFAULT true,
  created_at     timestamptz NOT NULL DEFAULT now()
);
-- Subscription plans adds the plan and price of a subscription to the table above.

-- Payment and usage-rights status of a service (D-22), with the photography package
CREATE TABLE service_records (                 -- next phase, D-182: not built
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  kind          text NOT NULL CHECK (kind IN ('setup','photography')),
  intake        text CHECK (intake IN ('restaurant_supplied','on_site','ai_generated')),  -- D-66, D-99
  item_count    int,
  amount_paise  bigint,                          -- agreed amount for this service; NULL until agreed (not the subscription price: ₹1,000 per month, D-93)
  payment_state text NOT NULL DEFAULT 'unpaid' CHECK (payment_state IN ('unpaid','partially_paid','paid','waived','not_applicable')),
  agreement_ref        text,                    -- photography agreement, when one exists (none in the pilot, D-22)
  agreement_signed_at  timestamptz,
  usage_rights_status  text NOT NULL DEFAULT 'pending'
                       CHECK (usage_rights_status IN ('pending','granted','restricted','not_applicable')),
  usage_rights_evidence_key text,               -- private S3 key (agreement, or the restaurant's rights confirmation, e.g. accepted onboarding terms, D-22)
  ownership_terms      text,                    -- as stated in an agreement; intent: restaurant owns after payment (business intent only, D-22)
  exception_id         uuid,                    -- founder-approved exception (D-22); required for payment_state = 'waived'
  CHECK (payment_state <> 'waived' OR exception_id IS NOT NULL),
  notes         text,
  created_by    uuid NOT NULL REFERENCES users(id),
  created_at    timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE photography_jobs ADD FOREIGN KEY (service_record_id) REFERENCES service_records(id);

-- Founder-approved exceptions to the D-22 publication gate (audited)
CREATE TABLE founder_exceptions (              -- next phase, D-182: not built
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL REFERENCES restaurants(id),
  subject_type     text NOT NULL CHECK (subject_type IN ('service_record','photo_version')),
  subject_id       uuid NOT NULL,
  rule             text NOT NULL CHECK (rule IN ('photo_payment','photo_usage_rights')),
  reason           text NOT NULL,
  approved_by      uuid NOT NULL REFERENCES users(id),   -- the founder
  approval_evidence_key text NOT NULL,
  recorded_by      uuid NOT NULL REFERENCES users(id),
  created_at       timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE service_records ADD FOREIGN KEY (exception_id) REFERENCES founder_exceptions(id);
-- Publish rule for photos in this phase (D-182, D-183): only an approved photo version, which records who
-- confirmed it, when and how, is included in a baseline. There is no payment rule.
-- Next phase, D-182: a photo taken by Menuly is included only if its service record has
-- payment_state IN ('paid','not_applicable') AND usage_rights_status IN ('granted','not_applicable'), or a
-- founder_exceptions row covers it (D-22).

-- Later Phase 1: photography_packages, payment_records (manual), gateway integration after pricing (D-39)
```

### 3.11 Audit and domain events

The audit log is also the pilot's domain event log. Event names, payloads and guarantees are specified in [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md) §3–4.

```sql
CREATE TABLE audit_logs (
  id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  event_id       uuid NOT NULL UNIQUE,            -- generated once by the app; deduplication key
  event_name     text NOT NULL,                   -- registered name, e.g. 'item.prices_updated'
  event_version  int  NOT NULL DEFAULT 1,
  occurred_at    timestamptz NOT NULL DEFAULT clock_timestamp(),
  restaurant_id  uuid,                            -- NULL only for events registered as platform events
  actor_kind     text NOT NULL CHECK (actor_kind IN ('internal','restaurant','system')),
  actor_user_id  uuid,
  actor_role     text,                            -- role at the time of the action
  source_app     text NOT NULL CHECK (source_app IN ('admin','restaurant','public','worker','cli')),
  device_class   text CHECK (device_class IN ('mobile','tablet','desktop')),
  request_id     text,
  correlation_id uuid,
  target_type    text,
  target_id      uuid,
  channel        text CHECK (channel IN ('in_app_save_and_approve','in_app_review','external_recorded','system')),
  app_version    text NOT NULL,                   -- git SHA
  payload        jsonb NOT NULL DEFAULT '{}'::jsonb   -- validated against registry schema; no secrets
);
CREATE INDEX ON audit_logs (restaurant_id, occurred_at DESC);
CREATE INDEX ON audit_logs (event_name, occurred_at DESC);
CREATE INDEX ON audit_logs (target_type, target_id);
REVOKE UPDATE, DELETE ON audit_logs FROM app_tenant, app_platform;
```

Row-level security is enabled and forced on `audit_logs`. `app_tenant` has `INSERT` only, under the policy `restaurant_id = app_current_restaurant()` (a tenant transaction can write its own restaurant's events, never another restaurant's) and a second policy `platform_insert` (`FOR INSERT TO app_tenant WITH CHECK (restaurant_id IS NULL)`), so the API and `menuly event` (which also reads `goose_db_version`, granted to `app_tenant` for it) write platform events without a BYPASSRLS role. `app_platform` has `SELECT, INSERT` (BYPASSRLS, no policy). `app_readonly` has `SELECT` with a policy `USING (true)`. `app_public` has no access.

### 3.11a Pilot operations tables (internal, no personal data)

```sql
CREATE TABLE ops_probe_runs (
  id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  ran_at        timestamptz NOT NULL DEFAULT now(),
  probe         text NOT NULL,                    -- 'propagation'
  restaurant_id uuid NOT NULL,
  latency_ms    int,
  outcome       text NOT NULL CHECK (outcome IN ('ok','slow','failed')),
  detail        jsonb
);

CREATE TABLE ops_reconciliation_runs (
  id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  ran_at        timestamptz NOT NULL DEFAULT now(),
  restaurant_id uuid NOT NULL,
  check_name    text NOT NULL,                    -- 'snapshot_matches_state', 'governed_fields_approved', ...
  outcome       text NOT NULL CHECK (outcome IN ('ok','mismatch','error')),
  detail        jsonb
);

CREATE TABLE public_traffic_daily (               -- rolled up nightly from the Caddy access log and API log; aggregates only
  restaurant_id         uuid NOT NULL,
  day_ist               date NOT NULL,
  menu_loads            int NOT NULL,
  qr_redirects          int NOT NULL,
  bot_requests_excluded int NOT NULL,
  status_5xx            int NOT NULL,
  bytes                 bigint NOT NULL,
  p50_ms                int, p95_ms int,
  source_log_files      int NOT NULL,
  computed_at           timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (restaurant_id, day_ist)
);
```

### 3.12 Jobs
River's own tables live in the schema `river`, created by River's migration tool inside `menuly migrate up` (after the goose migrations, as `app_migrator`). Access:

- `app_platform` (the worker) has full DML on the schema.
- `app_tenant` has `USAGE` on the schema and `SELECT, INSERT, UPDATE` on `river.river_job`, so a job is enqueued in the tenant's own transaction. `river_job` has row-level security enabled and forced with the policy `tenant_isolation TO app_tenant`: `river.job_restaurant(args) = app_current_restaurant()` and `kind <> 'notify.auth_email'`, for reading and writing; the function returns the args' `restaurant_id` as a UUID, or NULL when it is not one, so a malformed row cannot make tenant queries fail. Every job enqueued in a tenant transaction therefore carries `restaurant_id` in its args, and a tenant transaction can neither read nor change another restaurant's jobs. Job args hold identifiers only. One job kind belongs to no restaurant: `notify.auth_email {token_id}`, enqueued by the API with the auth token it writes. `tenant_isolation` admits no job of this kind, so the policy `auth_email TO app_tenant` is the only way for `app_tenant` to reach it: it allows the job only when the args are exactly `{"token_id": …}` equal to the transaction's `app.auth_token_id` setting (set by the enqueueing code), for reading and writing, so a transaction sees no other such job, whatever its `app.current_restaurant`.
- `app_migrator` owns the tables and has its own policy on `river_job`, because `FORCE` applies the policies to the owner.
- Default privileges give `app_platform` access to tables a later River version adds. A River upgrade is an expand change (D-75).

### 3.13 Phase 2 additions and changes (D-115 to D-180) **[C]**

A starting point for each task's plan, not final DDL. Every table below has `restaurant_id` with RLS enabled and forced, `tenant_isolation`, `migrator_all`, `UNIQUE (restaurant_id, id)` and composite foreign keys (§1, §2), unless a comment says otherwise. Common columns (`id`, `created_at`, `version`) are left out.

**Changes to existing tables**

| Table | Change | Task |
|---|---|---|
| `users` | `email` becomes optional for `kind = 'restaurant'`; `login_phone` unique, `+91` and ten digits, with `login_phone_verified_at`; at least one of the two is set | Phone login |
| `auth_tokens` | An invitation can name a phone number instead of an email | Phone login |
| `media_assets` | New purpose `delivery_file`; it keeps no `original_filename` | Delivery orders |
| `change_requests` | `screenshot_asset_id` takes only a checked upload of purpose `change_request_proof` of the same restaurant; a request holds a note, a screenshot or both, and an empty note is stored as none | Photos |
| `approvals`, `review_targets` | `target_type` `photo_version` is used; the pending target of a waiting photo that is replaced or removed is decided `replaced`, of an archived dish `item_archived` | Photos |
| `team_changes` | `kind` accepts `photo`: one for each dish whose photo the team changed after onboarding | Photos |
| `team_changes` | `kind` accepts `branding` (subject: the restaurant): one for each save of the branding by the team after onboarding | Branding and menu designs |
| `audit_logs` | `actor_kind` accepts `customer`, without any detail of the person | Tables and ordering |
| `restaurant_memberships` | `counter_access boolean NOT NULL DEFAULT false`, with who set it and when; only for Staff (D-176); a change of role or status takes it away (built) | Tables and ordering |
| `plans`, `subscriptions` | Several plans; the price at subscription stays in `price_paise_snapshot` | Subscription plans |

**Reports and import**

```sql
CREATE TABLE owner_report_settings (             -- D-118
  restaurant_id uuid PRIMARY KEY REFERENCES restaurants(id),
  frequency     text NOT NULL DEFAULT 'daily' CHECK (frequency IN ('daily','weekly')),
  last_covered_until timestamptz                 -- the next report starts here, so no change is lost or sent twice
);
-- The report reads audit_logs; it has no table of changes. Menu import: §3.7.
```

**Tables and orders** (built by Tables and ordering, except the parts named for later tasks; the migrations 00043 to 00045 and 00058 are the exact form. As built: `dining_tables` also has `locked_at`, only so that a role may lock the row; `order_feed` holds one change number per restaurant, and visits, phones, orders and calls carry the number of their last change; `visit_devices` keeps a `pin_round` instead of a PIN hash and has the states of doc 04 §5.11; `table_pin_tries` counts wrong PINs; `ordering_settings` has `ordering_on`, `order_route`, `cancel_rule` and `kitchen_locale` only; an order keeps `confirmed_at`, `served_at` and who did it; a cancelled line keeps a fixed reason code and an optional text. Kitchen screen (migration 00058) adds `ordering_settings.kitchen_locale`, `orders.kitchen_at`, `order_lines.ready_at`, `pack_changed` and `cancel_unseen`, and the table `kitchen_screens` (when the screen last asked). A guest's transaction runs as `app_diner`.)

```sql
CREATE TABLE ordering_settings (                 -- D-122, D-128, D-129
  restaurant_id   uuid PRIMARY KEY REFERENCES restaurants(id),
  ordering_on     boolean NOT NULL DEFAULT false,
  order_route     text NOT NULL DEFAULT 'staff_first' CHECK (order_route IN ('staff_first','kitchen')),
  kitchen_output  text NOT NULL DEFAULT 'screen' CHECK (kitchen_output IN ('screen','print','both')),
  kitchen_locale  text NOT NULL DEFAULT 'en' CHECK (kitchen_locale IN ('en','kn','hi','ta')),
  split_allowed   boolean NOT NULL DEFAULT false,
  cancel_rule     text NOT NULL DEFAULT 'until_cooking'       -- D-126: (a) staff, (b) managers, (c) until_cooking
                  CHECK (cancel_rule IN ('staff','managers','until_cooking'))
);
CREATE TABLE order_sources (                     -- D-158; platform data, no restaurant_id, no RLS; a new app is a new row
  code         text PRIMARY KEY,                 -- table, takeaway, home, counter, swiggy, zomato, zaaroz, wangoz
  kind         text NOT NULL CHECK (kind IN ('own','outside')),
  live         boolean NOT NULL,                 -- false: a sales record only, no alert and no kitchen (D-134)
  in_use       boolean NOT NULL                  -- wangoz is false until it is built (D-157)
);
CREATE TABLE dining_tables (                     -- D-121
  label      text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 20),
  qr_code    text NOT NULL UNIQUE,               -- random, never reused, also after the table is removed
  removed_at timestamptz
);
CREATE TABLE table_visits (                      -- D-170; doc 04 §5.11
  table_id   uuid NOT NULL,                      -- changes when the visit moves to another table (D-175)
  state      text NOT NULL CHECK (state IN ('open','bill_made','closed')),
  opened_by  uuid NOT NULL REFERENCES users(id), -- who entered the first PIN or the first order by hand
  main_phone_id uuid,                            -- a connected phone of this visit; NULL when none is connected (D-171)
  joined_into uuid,                              -- the visit this one was joined into (D-175)
  opened_at  timestamptz NOT NULL, closed_at timestamptz
);
CREATE UNIQUE INDEX one_current_visit ON table_visits (restaurant_id, table_id) WHERE state <> 'closed';
CREATE TABLE visit_devices (                     -- a diner's phone at one table; no personal data
  visit_id   uuid,                               -- NULL until it is connected
  table_id   uuid NOT NULL,
  key_hash   bytea NOT NULL UNIQUE,              -- sha256 of the phone's random key
  state      text NOT NULL CHECK (state IN ('waiting_for_pin','asking_main_phone','connected','refused','expired','removed','ended')),
  pin_hash   bytea,                              -- keyed hash; NULL unless waiting_for_pin; unique per table among waiting phones
  waiting_since timestamptz, staff_called_at timestamptz, asked_at timestamptz,   -- 5 and 15 minutes; 30 seconds (D-170, D-171)
  connected_at timestamptz, connected_by uuid REFERENCES users(id),   -- by whom the PIN was entered; NULL after a Yes
  label_no   int,                                -- "Phone 1", "Phone 2" for a split
  CHECK ((state = 'waiting_for_pin') = (pin_hash IS NOT NULL))
);
-- the server compares times itself on every request; a job only cleans up, so a late job never lets an order through
CREATE TABLE orders (                            -- one table for every source (D-158); delivery app orders included
  source       text NOT NULL REFERENCES order_sources(code),
  outside_order_no text,                         -- the number of the outside platform
  placed_at    timestamptz NOT NULL,             -- a sales record counts in this India-time day
  kitchen_at   timestamptz,                      -- when the first dish went to the kitchen
  client_order_id uuid,                          -- made on the device before sending (D-127); NULL for an uploaded order
  table_id     uuid,                             -- required for source 'table', NULL for every other
  visit_id     uuid,
  device_id    uuid,                             -- a diner's phone; NULL when staff or a file brought the order
  taken_by     uuid REFERENCES users(id),        -- the staff member who took or saved it
  packing_mode text, packing_rate_paise bigint CHECK (packing_rate_paise >= 0),   -- the rate is fixed when the order is sent; the
                                                 -- charge is once per bill, when it has takeaway lines not cancelled (D-153, D-189)
  record_total_paise bigint CHECK (record_total_paise >= 0),   -- sales records only (D-134); 0 only if cancelled
  record_state text CHECK (record_state IN ('done','cancelled','other')),   -- sales records only; only 'done' is a sale [C]
  UNIQUE (restaurant_id, client_order_id),
  UNIQUE (restaurant_id, source, outside_order_no),
  CHECK ((source = 'table') = (table_id IS NOT NULL)),
  CHECK ((record_total_paise IS NULL) = (record_state IS NULL)),
  CHECK (record_total_paise > 0 OR record_state = 'cancelled')
);
-- a trigger keeps record_* to sources with live = false, and refuses order_lines, alerts and print jobs for them
CREATE TABLE order_record_lines (                -- dishes of a delivery app order, as its file names them; no menu link
  order_id uuid NOT NULL, name text NOT NULL, quantity int NOT NULL CHECK (quantity > 0), amount_paise bigint
);
CREATE TABLE order_lines (                       -- doc 04 §5.12
  order_id     uuid NOT NULL,
  item_id      uuid NOT NULL,
  item_name_en text NOT NULL, price_label text,  -- copies, so later menu changes do not touch the order
  names        jsonb NOT NULL,                   -- the approved names in the four languages at that moment
  unit_paise   bigint NOT NULL CHECK (unit_paise > 0),   -- read on the server, never from the phone
  quantity     int NOT NULL CHECK (quantity > 0),
  price_entry_id uuid,                           -- permanent id of the variant; no FK, it may be removed later (D-158)
  takeaway     boolean NOT NULL DEFAULT false,   -- to pack (D-147); a split quantity is two lines
  request_note text CHECK (char_length(request_note) <= 200),   -- as the diner wrote it
  state        text NOT NULL CHECK (state IN ('waiting_for_table','waiting_for_staff','confirmed','in_kitchen','being_made','ready','served','cancelled')),
  ready_at     timestamptz,                      -- when the kitchen marked it ready
  pack_changed boolean NOT NULL DEFAULT false,   -- the takeaway mark changed after the dish reached the kitchen
  cancel_unseen boolean NOT NULL DEFAULT false,  -- cancelled after reaching the kitchen, not yet seen there
  cancelled_by_kind text CHECK (cancelled_by_kind IN ('staff','customer','system')),   -- the last two for home orders (D-151) and a first order without PIN or Yes (D-170)
  cancelled_by uuid REFERENCES users(id), cancel_reason text,
  CHECK ((state = 'cancelled') = (cancel_reason IS NOT NULL)),
  CHECK ((state = 'cancelled') = (cancelled_by_kind IS NOT NULL)),
  CHECK ((cancelled_by_kind IS NOT DISTINCT FROM 'staff') = (cancelled_by IS NOT NULL))
);
-- order_line_requests (line_id, term_id): the ready-made cooking requests, terms of the platform vocabulary (D-114)
CREATE TABLE kitchen_screens (restaurant_id uuid PRIMARY KEY REFERENCES restaurants(id), seen_at timestamptz NOT NULL);  -- outside the change counter
```

**Takeaway** (`order_contacts` comes with Tables and ordering, the packing columns with Bills and payments, the rest with Takeaway from home)

```sql
CREATE TABLE takeaway_settings (                 -- D-148 to D-150, D-153
  restaurant_id  uuid PRIMARY KEY REFERENCES restaurants(id),
  home_on        boolean NOT NULL DEFAULT false, home_paused boolean NOT NULL DEFAULT false,
  advance_pct    int NOT NULL DEFAULT 30 CHECK (advance_pct BETWEEN 1 AND 100),
  lead_minutes   int,                            -- minutes before pickup that a later order goes to the kitchen; home_on needs it,
                                                 -- opening hours and bill_settings.upi_id
  packing_mode   text NOT NULL DEFAULT 'none' CHECK (packing_mode IN ('none','automatic','manual')),  -- D-189
  packing_paise  bigint NOT NULL DEFAULT 0 CHECK (packing_paise >= 0)
);
CREATE TABLE opening_hours (                     -- a day may have several rows; closing may be after midnight
  weekday int NOT NULL CHECK (weekday BETWEEN 1 AND 7), opens time NOT NULL, closes time NOT NULL
);
CREATE TABLE home_orders (                       -- doc 04 §5.17
  order_id     uuid PRIMARY KEY,
  key_hash     bytea NOT NULL UNIQUE,            -- sha256 of the customer's private key
  state        text NOT NULL,
  pickup_at    timestamptz,                      -- NULL: as soon as possible
  asked_pickup_at timestamptz, asked_at timestamptz,          -- the new time staff proposed
  time_agreed_via text CHECK (time_agreed_via IN ('page','call')), time_agreed_recorded_by uuid REFERENCES users(id),
  kitchen_at   timestamptz                       -- when it goes to the kitchen
);
CREATE TABLE order_contacts (                    -- D-132; the only place for a takeaway customer's name and number
  order_id uuid PRIMARY KEY, customer_name text NOT NULL, phone text,   -- required for source 'home'; optional for counter and phone-call orders (D-178)
  delete_after timestamptz                       -- 30 days after the bill or the end of the order; every ended order has it
);
CREATE TABLE advances (                          -- D-149; a record, Menuly holds no money
  order_id uuid NOT NULL UNIQUE, amount_paise bigint NOT NULL CHECK (amount_paise > 0),
  confirmed_through text NOT NULL DEFAULT 'staff' CHECK (confirmed_through IN ('staff')),   -- a gateway is one more value (D-155)
  payment_ref text,                              -- the UPI reference number; not unique, because a repeat warns and does not block
  confirmed_by uuid REFERENCES users(id), confirmed_at timestamptz,
  outcome text CHECK (outcome IN ('on_bill','kept','refund_due','not_found'))
);
CREATE TABLE refunds (                           -- D-151
  order_id uuid NOT NULL, amount_paise bigint NOT NULL CHECK (amount_paise > 0),
  state text NOT NULL DEFAULT 'due' CHECK (state IN ('due','done','not_found')),   -- not_found: only if staff never checked the money
  closed_by uuid REFERENCES users(id), closed_at timestamptz,   -- Owner, Manager or Counter access (D-176)
  CHECK ((state = 'due') = (closed_by IS NULL)), CHECK ((closed_by IS NULL) = (closed_at IS NULL))
);
CREATE TABLE waiter_calls (                      -- D-124
  visit_id uuid NOT NULL, called_at timestamptz NOT NULL,
  answered_by uuid REFERENCES users(id), answered_at timestamptz
);
```

**Kitchen printing and printed bills**

```sql
CREATE TABLE printers (                          -- D-128, D-159
  name text NOT NULL, model text NOT NULL,
  for_kitchen boolean NOT NULL, for_bills boolean NOT NULL, CHECK (for_kitchen OR for_bills),
  key_hash bytea NOT NULL UNIQUE,                -- the printer's own key; it can only fetch its own tickets and bills
  last_seen_at timestamptz, removed_at timestamptz
);
CREATE TABLE print_jobs (
  printer_id uuid NOT NULL, order_id uuid, bill_print_id uuid UNIQUE,   -- a kitchen ticket or a bill
  state text NOT NULL CHECK (state IN ('queued','fetched','printed','failed')),
  copy_no int NOT NULL DEFAULT 1,
  UNIQUE (printer_id, order_id, copy_no),
  CHECK ((order_id IS NULL) <> (bill_print_id IS NULL))
);
CREATE TABLE bill_prints (                       -- D-159; written before anything is printed; insert only
  bill_id uuid NOT NULL,
  print_no int NOT NULL CHECK (print_no > 0),    -- 1 is the original, from 2 on the paper says "Duplicate"
  via text NOT NULL CHECK (via IN ('browser','printer')),
  printed_by uuid NOT NULL REFERENCES users(id), locale text NOT NULL,
  UNIQUE (bill_id, print_no)                     -- two staff at the same moment get 1 and 2; "Cancelled" comes from bills.state
);
```

**Bills**

```sql
CREATE TABLE bill_settings (                     -- D-130, D-131; set at onboarding
  restaurant_id uuid PRIMARY KEY REFERENCES restaurants(id),
  tax_type      text NOT NULL CHECK (tax_type IN ('gst_regular','gst_composition','not_registered')),
  gstin         text, fssai_no text NOT NULL,
  legal_name    text NOT NULL, bill_address text NOT NULL,
  tax_rate_bp   int,                             -- hundredths of a percent; per restaurant, after the CA confirms it
  upi_id        text,
  CHECK ((tax_type = 'not_registered') = (gstin IS NULL))
);
CREATE TABLE bill_counters (                     -- locked in the transaction that makes a bill: no gap, no repeat
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  series        text NOT NULL,                   -- a new one with its own letter after a restore (D-131), and per
                                                 -- financial year if the CA asks for it
  next_no       bigint NOT NULL DEFAULT 1,
  PRIMARY KEY (restaurant_id, series)
);
CREATE TABLE bills (                             -- frozen: no UPDATE of content, by trigger
  visit_id     uuid, order_id uuid,              -- a table visit, or one takeaway order without a table
  part_no int NOT NULL DEFAULT 1,
  bill_no      text NOT NULL CHECK (char_length(bill_no) <= 16),
  tax_type     text NOT NULL, details jsonb NOT NULL,   -- the restaurant's numbers and address at that time
  subtotal_paise bigint NOT NULL, packing_paise bigint NOT NULL DEFAULT 0, discount_paise bigint NOT NULL DEFAULT 0, tax_paise bigint NOT NULL, rounding_paise bigint NOT NULL, total_paise bigint NOT NULL,
  state        text NOT NULL CHECK (state IN ('made','paid','cancelled')),
  cancelled_by uuid REFERENCES users(id), cancel_reason text,   -- Owner, Manager or Counter access; the number stays used (D-131, D-176)
  replaces_bill_id uuid,                         -- a corrected bill names the cancelled one (D-174)
  made_by      uuid REFERENCES users(id), made_by_device uuid,   -- staff, or the customer's phone (D-172): exactly one;
                                                 -- no FK, like orders.device_id: the phone's row goes after 30 days, the bill stays
  discount_kind text CHECK (discount_kind IN ('manual','coupon')), coupon_id uuid,   -- both on one bill: decided in the task's plan
  discount_by uuid REFERENCES users(id), discount_reason text,   -- both required for 'manual' (D-176)
  link_hash    bytea UNIQUE,                     -- sha256 of the random part of the bill's link
  UNIQUE (restaurant_id, bill_no),               -- and one bill per (visit_id, part_no) or order_id that is not cancelled (partial index)
  CHECK ((made_by IS NULL) <> (made_by_device IS NULL)),
  CHECK ((state = 'cancelled') = (cancelled_by IS NOT NULL AND cancel_reason IS NOT NULL)),
  CHECK ((visit_id IS NULL) <> (order_id IS NULL)),
  CHECK (total_paise = subtotal_paise + packing_paise - discount_paise + tax_paise + rounding_paise)   -- the advance follows the CA's advice (D-141)
);
-- bill_lines: copies of the order lines; a line is on at most one bill that is not cancelled (checked in the billing transaction)
CREATE TABLE payments (                          -- a record by staff; Menuly moves no money (D-130)
  bill_id uuid NOT NULL, method text NOT NULL CHECK (method IN ('upi','card','cash')),
  amount_paise bigint NOT NULL CHECK (amount_paise > 0),
  marked_by uuid NOT NULL REFERENCES users(id),
  undone_by uuid REFERENCES users(id), undone_at timestamptz, undo_reason text   -- undo paid (D-173); the row stays
);
-- several rows are a payment in parts (D-174); those not undone add up to the total when the bill becomes paid
CREATE TABLE bill_refunds (                      -- D-174; a record, the restaurant gives the money back itself; insert only
  bill_id uuid NOT NULL, method text NOT NULL CHECK (method IN ('upi','card','cash')),
  amount_paise bigint NOT NULL CHECK (amount_paise > 0), reason text NOT NULL,
  refunded_by uuid NOT NULL REFERENCES users(id)
);
CREATE TABLE cash_counts (                       -- D-175
  opening_paise bigint NOT NULL, expected_paise bigint NOT NULL, counted_paise bigint NOT NULL, note text,
  counted_by uuid NOT NULL REFERENCES users(id), counted_at timestamptz NOT NULL
);
CREATE TABLE bill_contacts (                     -- D-132: the number of a diner at a table who has not joined (D-178)
  visit_id uuid NOT NULL, bill_id uuid,
  phone text NOT NULL, agreed_at timestamptz NOT NULL, agreement_version text NOT NULL,
  delete_after timestamptz NOT NULL              -- 30 days after the bill; without a bill, when the visit closes
);
-- Delivery app orders are rows of orders with a source whose live is false (D-134, D-158). No customer detail is kept.
CREATE TABLE delivery_day_totals (               -- D-154: one typed total per app and day
  source text NOT NULL REFERENCES order_sources(code), day_ist date NOT NULL,
  total_paise bigint NOT NULL CHECK (total_paise > 0), entered_by uuid NOT NULL REFERENCES users(id),
  UNIQUE (restaurant_id, source, day_ist)        -- removed by the upload that brings orders of that day
);
CREATE TABLE delivery_uploads (                  -- doc 04 §5.19
  source text NOT NULL REFERENCES order_sources(code), state text NOT NULL,
  file_kind text NOT NULL CHECK (file_kind IN ('xlsx','csv','pdf','screenshot')),
  uploaded_by uuid NOT NULL REFERENCES users(id)
);
CREATE TABLE delivery_upload_files (             -- one report, or several screenshots checked and saved as one list
  upload_id uuid NOT NULL, asset_id uuid, file_deleted_at timestamptz   -- every version, once the orders are saved
);
CREATE TABLE delivery_upload_rows (              -- the list staff check; only the fields of D-154
  upload_id uuid NOT NULL, read jsonb NOT NULL, confidence jsonb, corrected jsonb,
  outcome text CHECK (outcome IN ('new','already_saved','changed','left_out')), order_id uuid
);
```

**Coupons, saved spend and offers** (Coupons and saved spend; `offer_sends` with WhatsApp offers)

```sql
CREATE TABLE loyalty_settings (                  -- D-177, D-179
  restaurant_id uuid PRIMARY KEY REFERENCES restaurants(id),
  is_on boolean NOT NULL DEFAULT false,
  target_paise bigint CHECK (target_paise > 0),
  reward_kind text CHECK (reward_kind IN ('amount','percent')), reward_value bigint CHECK (reward_value > 0),
  min_bill_paise bigint, valid_days int, coupons_left int   -- the end date and number of coupons; the form is set in the task's plan
);
CREATE TABLE joined_customers (                  -- D-178; with bill_contacts and order_contacts the only place for a number
  phone text NOT NULL, joined_at timestamptz,    -- NULL until the first paid bill
  agreed_at timestamptz NOT NULL, agreement_version text NOT NULL,
  agreed_bill boolean NOT NULL, agreed_coupons boolean NOT NULL, agreed_offers boolean NOT NULL,
                                                 -- set together today; kept apart in case the legal advice asks for a tick box
  stopped_at timestamptz, last_visit_at timestamptz NOT NULL,   -- deleted 12 months after the last visit
  UNIQUE (restaurant_id, phone)
);
CREATE TABLE spend_entries (                     -- insert only; negative when taken back (D-177)
  customer_id uuid NOT NULL, bill_id uuid NOT NULL, amount_paise bigint NOT NULL CHECK (amount_paise <> 0),
  cause text NOT NULL CHECK (cause IN ('paid','undo_paid','bill_cancelled','refund','coupon_earned','coupon_withdrawn'))
);
CREATE TABLE coupons (
  code_hash bytea NOT NULL, customer_id uuid,    -- NULL for a coupon the restaurant added itself
  kind text NOT NULL CHECK (kind IN ('amount','percent')), value bigint NOT NULL CHECK (value > 0),
  min_bill_paise bigint, ends_on date, uses_left int NOT NULL DEFAULT 1 CHECK (uses_left >= 0),
  earned_by_bill uuid, withdrawn_at timestamptz,
  UNIQUE (restaurant_id, code_hash)              -- locked when a bill uses it, so one coupon works once
);
CREATE TABLE offer_sends (                       -- D-179
  template_key text NOT NULL, fields jsonb NOT NULL, state text NOT NULL,
  sent_by uuid NOT NULL REFERENCES users(id), recipients int NOT NULL
);
-- the month's number comes from the plan (plan_features); every coupon and offer message counts once, in the sending transaction
```

**Login, messages, plans**

```sql
CREATE TABLE login_codes (                       -- D-135; no restaurant_id, like the tables of §3.1
  user_id uuid REFERENCES users(id), channel text NOT NULL CHECK (channel IN ('whatsapp','email','team')),
  code_hash bytea NOT NULL, expires_at timestamptz NOT NULL, used_at timestamptz,
  failed_tries int NOT NULL DEFAULT 0            -- 10 minutes, 5 tries, then 15 minutes locked, 5 codes an hour (D-135)
);
CREATE TABLE user_pins (                         -- argon2id, never the PIN itself; no restaurant_id
  user_id uuid PRIMARY KEY REFERENCES users(id), pin_hash text NOT NULL, set_at timestamptz NOT NULL
);
CREATE TABLE outbound_messages (                 -- WhatsApp; holds no phone number and no text (D-132)
  purpose text NOT NULL CHECK (purpose IN ('login_code','bill','coupon','offer')),
  bill_contact_id uuid, order_contact_id uuid, login_code_id uuid, joined_customer_id uuid,   -- exactly one; order_contact_id for a takeaway bill
  provider_ref text, state text NOT NULL CHECK (state IN ('queued','sent','delivered','failed')), error_code text
);
CREATE TABLE plan_features (                     -- D-138; platform data, no RLS
  plan_id uuid NOT NULL REFERENCES plans(id), feature_key text NOT NULL, PRIMARY KEY (plan_id, feature_key)
);
CREATE TABLE restaurant_features (               -- one restaurant's exception to its plan
  restaurant_id uuid NOT NULL REFERENCES restaurants(id), feature_key text NOT NULL, is_on boolean NOT NULL,
  changed_by uuid NOT NULL REFERENCES users(id), PRIMARY KEY (restaurant_id, feature_key)
);
```

**Access for a diner's phone.** The public menu keeps its read-only role `app_public`. Orders, calls and bills need writes, so they go through their own route group as the role `app_diner` (§2): a phone that is not connected can only write its one waiting order and, after 5 minutes, its call for the staff; the server finds the restaurant from the table's code, the phone's key or, for takeaway from home, the menu's host, then opens a restaurant transaction and switches to `app_diner`. RLS limits it to that restaurant; its grants cover only the ordering tables, the menu it may read and the columns it may change. The API, not the database, limits it to the phone's own visit and order.

**Load.** Orders and waiter calls are small, but screens ask often. Each screen asks only for what changed since its last answer; the rehearsal tests a full restaurant ordering at once on the one server (D-140).

## 4. Indexing notes

- Every tenant table: leading `restaurant_id` in its main access index.
- Partial indexes exclude archived rows for the hot dashboard lists.
- `publications (restaurant_id, version_no)` (its primary key) and `public_snapshots (restaurant_id, created_at DESC)` for history.
- Work queues: `review_targets (decision)` for menus waiting for the onboarding approval — platform-scoped queries via `app_platform` in the worker and the `menuly admin` commands; the API reads them through `internal_read`-style RLS policies keyed on `app.user_id`, which each queue adds.

## 5. Size and growth estimate (pilot)

| Data | Pilot volume (10 restaurants) | Notes |
|---|---|---|
| Items | ~1,500 | trivial |
| Revisions + translations | ~10,000 rows | trivial |
| Media originals | ~3,000 files, ~12–15 GB | All photo files (originals, edited masters, resized copies) ≈ 20–25 GB, as in doc 10 §1; S3 cost negligible |
| Public snapshots | one per publish or fast update; ~100 KB each | retention policy in §3.8 |
| Domain events (`audit_logs`) | a few thousand/day | trivial |
| Orders, bills | to be measured with the first restaurants | small rows; no photos |
| Public traffic aggregates | one row per restaurant per day | trivial |

## 6. Retention and deletion (D-31, D-49 confirmed as working values; final values after counsel)

D-31 [C]: churned and paused restaurants' data is kept until a counsel-approved retention policy exists; export on request. Nothing is deleted automatically except the technical items and the customer details below.

| Data | Working retention |
|---|---|
| Customer analytics events | none collected in the first pilot (D-23) |
| Public traffic daily aggregates | see doc 09 §8 |
| **Customer's phone number and name** (`bill_contacts`, `order_contacts`) | deleted 30 days after the bill or the end of the order (cancelled, rejected, "Payment not found" or "Not collected") by a daily job (D-132); until Bills and payments exists, 30 days after a takeaway order, or after it was marked served or cancelled when that is later (D-187); for an order never sent, the next day **[C]**. The hourly dumps and snapshots that still hold them expire within 14 days more; the monthly exports leave both tables out **[C]**. Logs and events never hold it |
| **Joined customers** (`joined_customers`, `spend_entries`, unused `coupons`) | until the customer asks to leave, or 12 months after the last visit, by a daily job (D-178); an entered number without a paid bill, when the visit ends **[R]**. The monthly exports leave the numbers out **[R]** |
| `bill_refunds`, `cash_counts` | as billing records |
| `visit_devices`, `waiter_calls`, `print_jobs`, `outbound_messages` | 30 days after the visit, or after a takeaway order ends **[C]** |
| `home_orders`, `advances`, `refunds` | as billing records; the customer's UPI reference number is removed with the phone number unless the CA asks to keep it **[C]** |
| `delivery_uploads` and their rows | 30 days after saving; the saved orders stay as sales records **[C]** |
| Delivery app files (reports, screenshots) | deleted, every version, once the orders are saved; 1 day if the list is never saved **[C]** (D-154). The monthly exports leave them out |
| Bills, their lines, payments and print records | as billing records, below; the CA confirms the period (D-141) |
| Menu files for the AI menu reader, the pictures of their pages (`media/menu-pages/`), the reader's answers (`ai_runs`) and the checked rows and texts of an import; screenshots of change requests | life of account, like photo originals **[C]** |
| Quarantine uploads | 1 day |
| Rejected uploads | deleted immediately (metadata 30 days) |
| Originals and edited masters | life of account; preserved while paused and during the D-04 recovery period; afterwards per the retention and legal policy (D-04, D-22, D-31) |
| Audit logs and approvals | ≥ 3 years (D-49 working value; final value after counsel) |
| Billing and payment records | statutory period per counsel and accountant (CGST Act about 6 years; Companies Act 8 years for books of account) |
| Logs, ops tables, pilot exports | See [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md) §8 |
| Sessions, auth tokens and `auth_failures` rows | purged 30 days after expiry by the daily job `identity.purge_expired` (03:00 IST). A session expires at the earliest of its idle expiry, absolute expiry and revocation; a throttle row when its 15-minute window ends. An unused invitation token is kept until `identity.expire_invitations` has recorded its expiry |

## 7. Backups and restore

PostgreSQL runs on the EC2 instance (D-95). An hourly `pg_dump` (custom format) goes to S3 and is kept 14 days, a dump is taken before every production migration, and a daily EBS snapshot of the volume is kept 7 days: RPO ≤ 1 h and RTO ≤ 4 h (D-27; a managed database with point-in-time recovery is the phase-2 option). S3 versioning on the bucket. After a real restore every restaurant starts a new bill series before billing is allowed again (D-131). A restore drill (restore a dump into a scratch database, run integrity checks and the isolation test suite against it) is a launch gate (`12-prerequisites-and-launch-gates.md`) and is repeated quarterly; monthly portable exports are described in doc 09 §8.
