# 05 — Database Design (PostgreSQL)

**Status:** Draft for founder review. This is a design, not a migration. DDL below is illustrative and will be split into `goose` migrations in Stage 1+. Tables marked **(D-xx)** depend on open decisions.

---

## 1. Conventions **[R]**

| Topic | Convention |
|---|---|
| IDs | `uuid`, UUIDv7 generated in the application (time-ordered, index-friendly). Analytics/audit use `bigint identity`. |
| Tenancy | Every tenant-owned table has `restaurant_id uuid NOT NULL`. Parents declare `UNIQUE (restaurant_id, id)`; children use composite FKs `(restaurant_id, parent_id)`. |
| Timestamps | `timestamptz`, stored UTC, `created_at`/`updated_at` default `now()`. Reporting converts to Asia/Kolkata. |
| Money | `bigint` paise (`price_paise`), INR only. Never floats. |
| Enumerations | `text` + `CHECK` constraint (easier to evolve than PG enums). |
| Soft delete | `archived_at timestamptz` for catalog data; hard delete only for retention purges. |
| Concurrency | `version int NOT NULL DEFAULT 1` on editable aggregates; `UPDATE ... WHERE id = $1 AND version = $2`. |
| Text | `citext` for emails. Free text length-limited with `CHECK (char_length(x) <= n)`. |
| Locales | `text CHECK (locale IN ('en','kn','hi','ta'))`. |
| Naming | snake_case, plural tables, `_id` FKs, `_at` timestamps, `_paise` money. |
| Migrations | `goose` SQL files, forward-only in production, expand/contract for breaking changes. |
| Queries | `sqlc` generated, no ORM. |

## 2. Tenant isolation in the database

```sql
-- Roles (created once by infrastructure)
-- app_migrator: owns all tables
-- app_tenant:   RLS enforced, used for tenant-scoped requests
-- app_platform: BYPASSRLS, used only by platform repositories
-- app_readonly: SELECT for support/reporting

-- Helper used by all policies
CREATE FUNCTION app_current_restaurant() RETURNS uuid
LANGUAGE sql STABLE AS $$
  SELECT NULLIF(current_setting('app.restaurant_id', true), '')::uuid
$$;

-- Pattern applied to every tenant-owned table
ALTER TABLE menu_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE menu_items FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON menu_items
  USING (restaurant_id = app_current_restaurant())
  WITH CHECK (restaurant_id = app_current_restaurant());
```

The API opens a transaction per request and runs `SET LOCAL app.restaurant_id = '<uuid>'` after authorization. With no setting, `app_current_restaurant()` is NULL and every tenant query returns zero rows (fail closed). A CI check asserts every table with a `restaurant_id` column has RLS enabled and forced.

## 3. Schema

### 3.1 Identity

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
  last_login_at    timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
  id           uuid PRIMARY KEY,
  user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash   bytea NOT NULL UNIQUE,            -- sha256 of cookie token
  app          text NOT NULL CHECK (app IN ('admin','restaurant')),
  created_at   timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz NOT NULL DEFAULT now(),
  idle_expires_at     timestamptz NOT NULL,
  absolute_expires_at timestamptz NOT NULL,
  revoked_at   timestamptz,
  user_agent_summary text                         -- e.g. "Chrome on Android", for "your sessions" UI
);
CREATE INDEX ON sessions (user_id) WHERE revoked_at IS NULL;

CREATE TABLE auth_tokens (                       -- password reset, email verification, invitation acceptance
  id          uuid PRIMARY KEY,
  user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  purpose     text NOT NULL CHECK (purpose IN ('password_reset','email_verify','invitation')),
  token_hash  bytea NOT NULL UNIQUE,
  expires_at  timestamptz NOT NULL,
  used_at     timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE auth_failures (                     -- throttling without Redis
  key          text NOT NULL,                    -- 'email:<hash>' or 'ip:<prefix>'
  window_start timestamptz NOT NULL,
  count        int NOT NULL,
  PRIMARY KEY (key, window_start)
);

CREATE TABLE mfa_totp (                          -- (D-09)
  user_id          uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  secret_encrypted bytea NOT NULL,
  enabled_at       timestamptz,
  recovery_codes_hashed bytea[]
);

CREATE TABLE internal_roles (
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role    text NOT NULL CHECK (role IN ('platform_admin','operations','content_editor','photographer','support')),
  granted_by uuid REFERENCES users(id),
  granted_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, role)
);
```

### 3.2 Tenancy, profile and branding

```sql
CREATE TABLE restaurants (
  id              uuid PRIMARY KEY,
  slug            text NOT NULL UNIQUE
                  CHECK (slug ~ '^[a-z0-9](?:[a-z0-9]|-(?=[a-z0-9])){2,39}$'),  -- final rules D-02
  display_name    text NOT NULL CHECK (char_length(display_name) <= 120),
  status          text NOT NULL DEFAULT 'onboarding'
                  CHECK (status IN ('onboarding','active','suspended','churned')),
  kind            text NOT NULL DEFAULT 'test' CHECK (kind IN ('pilot','test','demo','internal')),  -- metrics filter, doc 09 §4.3
  timezone        text NOT NULL DEFAULT 'Asia/Kolkata',
  enabled_locales text[] NOT NULL DEFAULT ARRAY['en','kn','hi','ta'],
  unavailable_default text NOT NULL DEFAULT 'show_as_unavailable'
                  CHECK (unavailable_default IN ('hide','show_as_unavailable')),
  tax_display     text CHECK (tax_display IN ('inclusive','exclusive','none')),  -- (D-14)
  current_publication_id uuid,                   -- FK added after publications
  first_published_at timestamptz,
  created_by      uuid REFERENCES users(id),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  version         int NOT NULL DEFAULT 1
);
-- restaurants is the tenant root: RLS policy uses id = app_current_restaurant()

CREATE TABLE reserved_slugs (slug text PRIMARY KEY, reason text);

CREATE TABLE restaurant_slug_history (           -- redirects if slugs may change (D-02)
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  slug          text NOT NULL UNIQUE,            -- an old slug is never reused by another tenant
  retired_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (restaurant_id, slug)
);

CREATE TABLE restaurant_memberships (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  user_id       uuid NOT NULL REFERENCES users(id),
  role          text NOT NULL CHECK (role IN ('owner','manager','staff')),     -- (D-07)
  status        text NOT NULL DEFAULT 'active' CHECK (status IN ('invited','active','removed')),
  invited_by    uuid REFERENCES users(id),
  created_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, user_id)
);
CREATE UNIQUE INDEX one_owner_per_restaurant
  ON restaurant_memberships (restaurant_id) WHERE role = 'owner' AND status = 'active';

CREATE TABLE internal_restaurant_assignments (   -- (D-08) only if access is assignment-based
  user_id       uuid NOT NULL REFERENCES users(id),
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  PRIMARY KEY (user_id, restaurant_id)
);

CREATE TABLE restaurant_profiles (
  restaurant_id uuid PRIMARY KEY REFERENCES restaurants(id),
  description_en text CHECK (char_length(description_en) <= 600),   -- governed? (D-10)
  phone         text,
  whatsapp      text,
  email         text,
  address_line1 text, address_line2 text, locality text,
  city          text NOT NULL DEFAULT 'Bengaluru',
  pincode       text CHECK (pincode ~ '^[1-9][0-9]{5}$'),
  maps_url      text,
  social_links  jsonb NOT NULL DEFAULT '{}'::jsonb,   -- {instagram, facebook, website, ...} validated in app
  updated_at    timestamptz NOT NULL DEFAULT now(),
  version       int NOT NULL DEFAULT 1
);

CREATE TABLE menu_templates (                    -- platform data, no RLS
  id            uuid PRIMARY KEY,
  key           text NOT NULL UNIQUE,            -- matches code in packages/menu-render
  name          text NOT NULL,
  config_schema jsonb NOT NULL,                  -- JSON Schema for template_config
  status        text NOT NULL DEFAULT 'active' CHECK (status IN ('active','retired')),
  sort_order    int NOT NULL DEFAULT 0
);

CREATE TABLE restaurant_branding (
  restaurant_id   uuid PRIMARY KEY REFERENCES restaurants(id),
  template_id     uuid NOT NULL REFERENCES menu_templates(id),
  template_config jsonb NOT NULL DEFAULT '{}'::jsonb,   -- validated against config_schema
  primary_color   text CHECK (primary_color ~ '^#[0-9a-f]{6}$'),
  accent_color    text CHECK (accent_color ~ '^#[0-9a-f]{6}$'),
  font_key        text NOT NULL DEFAULT 'default',     -- from font catalog in code
  logo_asset_id   uuid,
  cover_asset_id  uuid,
  updated_at      timestamptz NOT NULL DEFAULT now(),
  version         int NOT NULL DEFAULT 1
);
```

### 3.3 Catalog

```sql
CREATE TABLE menus (                             -- one per restaurant in Phase 1 (D-15)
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
CREATE INDEX ON menu_categories (restaurant_id, menu_id, sort_order) WHERE archived_at IS NULL;

CREATE TABLE menu_items (
  id                 uuid PRIMARY KEY,
  restaurant_id      uuid NOT NULL,
  category_id        uuid NOT NULL,
  sort_order         int NOT NULL,
  -- live fields
  price_type         text NOT NULL DEFAULT 'fixed' CHECK (price_type IN ('fixed','options','on_request')), -- (D-14)
  price_paise        bigint CHECK (price_paise >= 0),
  availability       text NOT NULL DEFAULT 'available' CHECK (availability IN ('available','unavailable')),
  unavailable_display text CHECK (unavailable_display IN ('hide','show_as_unavailable')), -- NULL = restaurant default
  visibility         text NOT NULL DEFAULT 'visible' CHECK (visibility IN ('visible','hidden')),
  -- pointers to governed content
  approved_revision_id     uuid,
  primary_photo_version_id uuid,
  archived_at        timestamptz,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  version            int NOT NULL DEFAULT 1,
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, category_id) REFERENCES menu_categories (restaurant_id, id),
  CHECK (price_type <> 'fixed' OR price_paise IS NOT NULL)
);
CREATE INDEX ON menu_items (restaurant_id, category_id, sort_order) WHERE archived_at IS NULL;

CREATE TABLE menu_item_price_options (           -- (D-14) display-only, no selection
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL,
  item_id       uuid NOT NULL,
  label_en      text NOT NULL CHECK (char_length(label_en) <= 30),   -- 'Half', 'Full'
  price_paise   bigint NOT NULL CHECK (price_paise >= 0),
  sort_order    int NOT NULL,
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id) ON DELETE CASCADE
);

-- Platform vocabularies (no RLS)
CREATE TABLE vocab_terms (
  kind  text NOT NULL CHECK (kind IN ('dietary','allergen','taste_tag','featured_type','price_option_label')),
  code  text NOT NULL,
  sort_order int NOT NULL DEFAULT 0,
  active boolean NOT NULL DEFAULT true,
  PRIMARY KEY (kind, code)
);
CREATE TABLE vocab_labels (
  kind text NOT NULL, code text NOT NULL,
  locale text NOT NULL CHECK (locale IN ('en','kn','hi','ta')),
  label text NOT NULL,
  reviewed_by uuid REFERENCES users(id), reviewed_at timestamptz,
  PRIMARY KEY (kind, code, locale),
  FOREIGN KEY (kind, code) REFERENCES vocab_terms (kind, code)
);

CREATE TABLE menu_item_revisions (
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL,
  item_id          uuid NOT NULL,
  revision_no      int NOT NULL,
  based_on_revision_id uuid,
  name_en          text NOT NULL CHECK (char_length(name_en) BETWEEN 1 AND 100),
  original_name    text,                          -- verbatim from source menu (any script)
  description_en   text CHECK (char_length(description_en) <= 500),
  ingredients_en   text[] NOT NULL DEFAULT '{}',
  dietary_class    text CHECK (dietary_class IN ('veg','non_veg','egg')),          -- (D-16)
  jain_option      boolean NOT NULL DEFAULT false,                                 -- (D-16)
  allergen_status  text NOT NULL DEFAULT 'not_provided' CHECK (allergen_status IN ('not_provided','declared')),
  allergen_codes   text[] NOT NULL DEFAULT '{}',  -- validated against vocab_terms(kind='allergen') in app
  portion_en       text CHECK (char_length(portion_en) <= 80),
  taste_tags       text[] NOT NULL DEFAULT '{}',
  provenance       jsonb NOT NULL DEFAULT '{}'::jsonb,   -- {"description":"ai_extracted","dietary_class":"restaurant_provided",...}
  sensitive_verified_by uuid REFERENCES users(id),       -- owner verification of dietary/allergens/ingredients
  sensitive_verified_at timestamptz,
  state            text NOT NULL DEFAULT 'draft' CHECK (state IN
                   ('draft','internal_review','owner_review','changes_requested','approved','superseded','discarded')),
  created_by       uuid NOT NULL REFERENCES users(id),
  submitted_at     timestamptz,
  decided_by       uuid REFERENCES users(id),
  decided_at       timestamptz,
  decision_channel text CHECK (decision_channel IN ('in_app','recorded_on_behalf','owner_self')),
  created_at       timestamptz NOT NULL DEFAULT now(),
  version          int NOT NULL DEFAULT 1,
  UNIQUE (restaurant_id, id),
  UNIQUE (item_id, revision_no),
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id),
  CHECK (allergen_status = 'declared' OR cardinality(allergen_codes) = 0)
);
CREATE UNIQUE INDEX one_open_draft_per_item ON menu_item_revisions (item_id)
  WHERE state IN ('draft','internal_review','owner_review','changes_requested');

ALTER TABLE menu_items ADD FOREIGN KEY (restaurant_id, approved_revision_id)
  REFERENCES menu_item_revisions (restaurant_id, id);

CREATE TABLE featured_sections (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  type          text NOT NULL,                   -- vocab featured_type: bestseller, chefs_pick, new, todays_special, combos_offers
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

### 3.4 Translations

```sql
CREATE TABLE menu_item_translations (
  id                 uuid PRIMARY KEY,
  restaurant_id      uuid NOT NULL,
  item_id            uuid NOT NULL,
  source_revision_id uuid NOT NULL,
  locale             text NOT NULL CHECK (locale IN ('kn','hi','ta')),
  name               text,
  description        text,
  ingredients        text[] NOT NULL DEFAULT '{}',
  portion            text,
  origin             text NOT NULL CHECK (origin IN ('ai_draft','human')),
  ai_run_id          uuid,
  state              text NOT NULL CHECK (state IN
                     ('draft_generated','internal_review','owner_review','changes_requested','approved','stale')),
  internal_reviewer_id uuid REFERENCES users(id),
  internal_reviewed_at timestamptz,
  decided_by         uuid REFERENCES users(id),
  decided_at         timestamptz,
  decision_channel   text CHECK (decision_channel IN ('in_app','recorded_on_behalf')),
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  version            int NOT NULL DEFAULT 1,
  UNIQUE (restaurant_id, id),
  UNIQUE (source_revision_id, locale),
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id),
  FOREIGN KEY (restaurant_id, source_revision_id) REFERENCES menu_item_revisions (restaurant_id, id)
);

-- Same shape, smaller: category names, price-option labels (if free text), restaurant description
CREATE TABLE text_translations (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  subject_type  text NOT NULL CHECK (subject_type IN ('category_name','profile_description','price_option_label')),
  subject_id    uuid NOT NULL,
  source_hash   bytea NOT NULL,                  -- sha256 of English source; mismatch => stale
  locale        text NOT NULL CHECK (locale IN ('kn','hi','ta')),
  text          text NOT NULL,
  origin        text NOT NULL CHECK (origin IN ('ai_draft','human')),
  state         text NOT NULL,                   -- same states as above
  decided_by    uuid REFERENCES users(id),
  decided_at    timestamptz,
  UNIQUE (subject_type, subject_id, locale, source_hash)
);
```

### 3.5 Content workflow

```sql
CREATE TABLE review_requests (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  title         text NOT NULL,
  state         text NOT NULL DEFAULT 'draft' CHECK (state IN
                ('draft','sent_to_owner','completed','partially_completed','cancelled')),
  created_by    uuid NOT NULL REFERENCES users(id),
  sent_at       timestamptz,
  closed_at     timestamptz,
  UNIQUE (restaurant_id, id)
);

CREATE TABLE review_targets (
  id                uuid PRIMARY KEY,
  restaurant_id     uuid NOT NULL,
  review_request_id uuid NOT NULL,
  target_type       text NOT NULL CHECK (target_type IN ('item_revision','photo_version','item_translation','text_translation')),
  target_id         uuid NOT NULL,
  decision          text NOT NULL DEFAULT 'pending' CHECK (decision IN ('pending','approved','changes_requested')),
  comment           text,
  decided_by        uuid REFERENCES users(id),
  decided_at        timestamptz,
  decision_channel  text CHECK (decision_channel IN ('in_app','recorded_on_behalf')),
  evidence_asset_id uuid,                         -- required when recorded_on_behalf (D-12)
  FOREIGN KEY (restaurant_id, review_request_id) REFERENCES review_requests (restaurant_id, id),
  UNIQUE (review_request_id, target_type, target_id),
  CHECK (decision_channel IS DISTINCT FROM 'recorded_on_behalf' OR evidence_asset_id IS NOT NULL),
  CHECK (decision <> 'changes_requested' OR comment IS NOT NULL)
);
```

### 3.6 Media and photography

```sql
CREATE TABLE media_assets (
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL REFERENCES restaurants(id),
  purpose          text NOT NULL CHECK (purpose IN
                   ('menu_source','photo_source','photo_edited','logo','cover','approval_evidence')),
  bucket           text NOT NULL,
  storage_key      text NOT NULL UNIQUE,
  original_filename text,
  detected_type    text,                          -- from magic bytes, not client MIME
  byte_size        bigint,
  sha256           bytea,
  width            int, height int, page_count int,
  validation_state text NOT NULL DEFAULT 'pending' CHECK (validation_state IN ('pending','valid','rejected')),
  rejection_reason text,
  uploaded_by      uuid NOT NULL REFERENCES users(id),
  created_at       timestamptz NOT NULL DEFAULT now(),
  deleted_at       timestamptz,
  UNIQUE (restaurant_id, id)
);
CREATE INDEX ON media_assets (restaurant_id, sha256);   -- duplicate detection

CREATE TABLE media_derivatives (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL,
  asset_id      uuid NOT NULL,
  format        text NOT NULL CHECK (format IN ('webp','jpeg','avif')),   -- avif (D-30)
  width         int NOT NULL, height int NOT NULL,
  byte_size     bigint NOT NULL,
  public_key    text NOT NULL UNIQUE,
  created_at    timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (restaurant_id, asset_id) REFERENCES media_assets (restaurant_id, id),
  UNIQUE (asset_id, format, width)
);

CREATE TABLE photography_jobs (
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL REFERENCES restaurants(id),
  intake           text NOT NULL CHECK (intake IN ('restaurant_supplied','on_site')),
  state            text NOT NULL DEFAULT 'requested' CHECK (state IN
                   ('requested','scheduled','in_progress','in_review','completed','cancelled')),
  scheduled_start  timestamptz,
  location_notes   text,
  assigned_to      uuid REFERENCES users(id),
  service_order_id uuid,
  rights_status    text NOT NULL DEFAULT 'company_held' CHECK (rights_status IN ('company_held','transferred')), -- (D-22)
  rights_transferred_at timestamptz,
  created_by       uuid NOT NULL REFERENCES users(id),
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id)
);

CREATE TABLE photo_tasks (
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

CREATE TABLE photo_versions (
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL,
  task_id          uuid NOT NULL,
  version_no       int NOT NULL,
  source_asset_id  uuid NOT NULL,
  edited_asset_id  uuid,
  edit_notes       text,
  integrity_checklist jsonb,                     -- {"actual_dish":true,"no_added_ingredients":true,...}
  state            text NOT NULL DEFAULT 'editing' CHECK (state IN
                   ('editing','preview_ready','client_review','changes_requested','approved','superseded')),
  created_by       uuid NOT NULL REFERENCES users(id),
  decided_by       uuid REFERENCES users(id),
  decided_at       timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, id),
  UNIQUE (task_id, version_no),
  FOREIGN KEY (restaurant_id, task_id) REFERENCES photo_tasks (restaurant_id, id),
  FOREIGN KEY (restaurant_id, source_asset_id) REFERENCES media_assets (restaurant_id, id),
  FOREIGN KEY (restaurant_id, edited_asset_id) REFERENCES media_assets (restaurant_id, id)
);

ALTER TABLE menu_items ADD FOREIGN KEY (restaurant_id, primary_photo_version_id)
  REFERENCES photo_versions (restaurant_id, id);
```

### 3.7 Menu import

```sql
CREATE TABLE menu_imports (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  state         text NOT NULL DEFAULT 'uploaded' CHECK (state IN
                ('uploaded','extracting','extracted','in_review','applied','failed','discarded')),
  created_by    uuid NOT NULL REFERENCES users(id),
  created_at    timestamptz NOT NULL DEFAULT now(),
  applied_at    timestamptz,
  applied_by    uuid REFERENCES users(id),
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
CREATE TABLE ai_runs (                           -- shared by extraction and translation
  id             uuid PRIMARY KEY,
  restaurant_id  uuid NOT NULL REFERENCES restaurants(id),
  purpose        text NOT NULL CHECK (purpose IN ('extraction','translation')),
  provider       text NOT NULL,
  model          text NOT NULL,
  prompt_version text NOT NULL,
  input_ref      jsonb NOT NULL,
  raw_output     jsonb,
  error          text,
  input_tokens   int, output_tokens int,
  started_at     timestamptz NOT NULL DEFAULT now(),
  finished_at    timestamptz
);
CREATE TABLE menu_import_rows (
  id              uuid PRIMARY KEY,
  restaurant_id   uuid NOT NULL,
  import_id       uuid NOT NULL,
  ai_run_id       uuid REFERENCES ai_runs(id),
  kind            text NOT NULL CHECK (kind IN ('category','item')),
  parent_row_id   uuid,
  sort_order      int NOT NULL,
  extracted       jsonb NOT NULL,                -- verbatim: name_raw, price_raw, description_raw, language
  source_ref      jsonb,                         -- {asset_id, page, bbox}
  flags           text[] NOT NULL DEFAULT '{}',  -- price_uncertain, name_unclear, multiple_prices, ...
  reviewed        jsonb,                         -- values after human edit
  review_state    text NOT NULL DEFAULT 'pending' CHECK (review_state IN ('pending','accepted','rejected')),
  applied_entity_id uuid,                        -- idempotent apply
  FOREIGN KEY (restaurant_id, import_id) REFERENCES menu_imports (restaurant_id, id)
);
```

### 3.8 Publishing and QR

```sql
CREATE TABLE publications (
  id             uuid PRIMARY KEY,
  restaurant_id  uuid NOT NULL REFERENCES restaurants(id),
  version_no     int NOT NULL,
  schema_version int NOT NULL,
  snapshot       jsonb NOT NULL,                 -- public-safe document only
  snapshot_sha256 bytea NOT NULL,
  trigger        text NOT NULL CHECK (trigger IN ('content_publish','live_update','branding_change','rollback','manual')),
  published_by   uuid REFERENCES users(id),      -- NULL for system-triggered
  change_summary jsonb,                          -- diff summary for history UI
  created_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE (restaurant_id, version_no),
  UNIQUE (restaurant_id, id)
);
ALTER TABLE restaurants ADD FOREIGN KEY (id, current_publication_id)
  REFERENCES publications (restaurant_id, id);

CREATE TABLE qr_codes (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  code          text NOT NULL UNIQUE,            -- short random, e.g. 8 chars base32 (D-03)
  created_at    timestamptz NOT NULL DEFAULT now(),
  revoked_at    timestamptz
);
CREATE UNIQUE INDEX one_active_qr ON qr_codes (restaurant_id) WHERE revoked_at IS NULL;
```

Public host resolution (`slug → restaurant_id → current_publication_id → snapshot`) runs through `app_platform` in a dedicated read-only repository that selects **only** from `restaurants` (id, slug, status, current_publication_id), `restaurant_slug_history` and `publications.snapshot`.

Publication retention **[R]**: keep all `content_publish`/`manual`/`rollback` publications; keep `live_update` publications for 30 days except the current one.

### 3.9 Analytics (definitions per D-23)

```sql
CREATE TABLE analytics_events (
  id            bigint GENERATED ALWAYS AS IDENTITY,
  restaurant_id uuid NOT NULL,
  occurred_at   timestamptz NOT NULL,
  event_type    text NOT NULL CHECK (event_type IN ('menu_open','category_view','item_view','language_select')),
  source        text CHECK (source IN ('qr','direct')),
  visitor_key   bytea,                           -- privacy-preserving identifier (D-23); never raw IP/UA
  session_key   bytea,
  locale        text,
  item_id       uuid,
  category_id   uuid,
  PRIMARY KEY (id, occurred_at)
) PARTITION BY RANGE (occurred_at);              -- monthly partitions; drop partitions past retention

CREATE TABLE analytics_daily (                   -- one row per restaurant per IST day
  restaurant_id   uuid NOT NULL,
  day             date NOT NULL,                 -- Asia/Kolkata calendar day
  menu_opens      int NOT NULL DEFAULT 0,
  qr_opens        int NOT NULL DEFAULT 0,
  unique_visitors int NOT NULL DEFAULT 0,
  PRIMARY KEY (restaurant_id, day)
);
CREATE TABLE analytics_daily_items (restaurant_id uuid, day date, item_id uuid, views int, PRIMARY KEY (restaurant_id, day, item_id));
CREATE TABLE analytics_daily_categories (restaurant_id uuid, day date, category_id uuid, views int, PRIMARY KEY (restaurant_id, day, category_id));
CREATE TABLE analytics_daily_locales (restaurant_id uuid, day date, locale text, sessions int, PRIMARY KEY (restaurant_id, day, locale));
-- Weekly/monthly unique visitors: computed from raw events while within retention,
-- or stored as additional rollups; exact approach depends on the identifier chosen in D-23.
```

Analytics tables are written only by the ingestion endpoint and rollup jobs (`app_platform`), and read by tenant-scoped report queries (RLS on aggregate tables).

### 3.10 Billing and services

```sql
CREATE TABLE plans (
  id             uuid PRIMARY KEY,
  name           text NOT NULL,
  price_paise    bigint,                         -- NULL until decided; never hard-coded
  billing_period text CHECK (billing_period IN ('monthly','quarterly','yearly')),
  trial_days     int NOT NULL DEFAULT 7,
  active         boolean NOT NULL DEFAULT true,
  created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE subscriptions (
  id                   uuid PRIMARY KEY,
  restaurant_id        uuid NOT NULL REFERENCES restaurants(id),
  plan_id              uuid NOT NULL REFERENCES plans(id),
  state                text NOT NULL DEFAULT 'not_started' CHECK (state IN
                       ('not_started','trialing','active','past_due','expired','cancelled')),
  trial_starts_at      timestamptz,
  trial_ends_at        timestamptz,
  current_period_start timestamptz,
  current_period_end   timestamptz,
  price_paise_snapshot bigint,                   -- price agreed at activation
  cancelled_at         timestamptz,
  notes                text,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX one_live_subscription ON subscriptions (restaurant_id)
  WHERE state IN ('not_started','trialing','active','past_due');

CREATE TABLE photography_packages (
  id          uuid PRIMARY KEY,
  name        text NOT NULL,
  intake      text CHECK (intake IN ('restaurant_supplied','on_site')),  -- NULL = either
  min_items   int NOT NULL, max_items int,
  price_paise bigint,                            -- TBD
  revision_rounds_included int,                  -- TBD
  active      boolean NOT NULL DEFAULT true
);

CREATE TABLE service_orders (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  kind          text NOT NULL CHECK (kind IN ('setup','photography')),
  package_id    uuid REFERENCES photography_packages(id),
  item_count    int,
  amount_paise  bigint,                          -- agreed amount for this order
  state         text NOT NULL DEFAULT 'quoted' CHECK (state IN ('quoted','confirmed','completed','cancelled')),
  payment_state text NOT NULL DEFAULT 'unpaid' CHECK (payment_state IN ('unpaid','partially_paid','paid','waived')),
  notes         text,
  created_by    uuid NOT NULL REFERENCES users(id),
  created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE payment_records (                   -- manual records; gateway later (D-39)
  id               uuid PRIMARY KEY,
  restaurant_id    uuid NOT NULL REFERENCES restaurants(id),
  service_order_id uuid REFERENCES service_orders(id),
  subscription_id  uuid REFERENCES subscriptions(id),
  amount_paise     bigint NOT NULL CHECK (amount_paise > 0),
  method           text NOT NULL CHECK (method IN ('upi','bank_transfer','cash','card','cheque','other')),
  reference        text,
  received_at      timestamptz NOT NULL,
  recorded_by      uuid NOT NULL REFERENCES users(id),
  created_at       timestamptz NOT NULL DEFAULT now(),
  CHECK ((service_order_id IS NOT NULL) <> (subscription_id IS NOT NULL))
);
```

### 3.11 Audit and domain events

The audit log is also the pilot's domain event log. Event names, payloads and guarantees are specified in [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md) §3–4.

```sql
CREATE TABLE audit_logs (
  id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  event_id       uuid NOT NULL UNIQUE,            -- generated once by the app; deduplication key
  event_name     text NOT NULL,                   -- registered name, e.g. 'item.live_updated'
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
  channel        text CHECK (channel IN ('in_app','recorded_on_behalf','owner_self','system')),
  app_version    text NOT NULL,                   -- git SHA
  payload        jsonb NOT NULL DEFAULT '{}'::jsonb   -- validated against registry schema; no secrets
);
CREATE INDEX ON audit_logs (restaurant_id, occurred_at DESC);
CREATE INDEX ON audit_logs (event_name, occurred_at DESC);
CREATE INDEX ON audit_logs (target_type, target_id);
REVOKE UPDATE, DELETE ON audit_logs FROM app_tenant, app_platform;
```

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

CREATE TABLE public_traffic_daily (               -- rolled up nightly from CDN/API logs; aggregates only
  restaurant_id         uuid NOT NULL,
  day_ist               date NOT NULL,
  menu_loads            int NOT NULL,
  qr_redirects          int NOT NULL,
  bot_requests_excluded int NOT NULL,
  status_5xx            int NOT NULL,
  cache_hits            int NOT NULL,
  bytes                 bigint NOT NULL,
  p50_ms                int, p95_ms int,
  source_log_files      int NOT NULL,
  computed_at           timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (restaurant_id, day_ist)
);
```

### 3.12 Jobs
River's own tables, created by River's migration tool and tracked alongside goose migrations.

## 4. Indexing notes

- Every tenant table: leading `restaurant_id` in its main access index.
- Partial indexes exclude archived rows for the hot dashboard lists.
- `publications (restaurant_id, version_no DESC)` for history.
- Work queues: `photo_tasks (state, assigned_editor)`, `menu_item_translations (state, locale)`, `review_targets (decision)` — platform-scoped queries via `app_platform`.

## 5. Size and growth estimate (pilot)

| Data | Pilot volume (10 restaurants) | Notes |
|---|---|---|
| Items | ~1,500 | trivial |
| Revisions + translations | ~10,000 rows | trivial |
| Media originals | ~3,000 files, ~10–20 GB | S3 cost negligible |
| Publications | depends on edit frequency; ~100 KB each | retention policy in §3.8 |
| Analytics events | ~10–50k/day (estimate, depends on traffic) | monthly partitions; Postgres is ample |

## 6. Retention and deletion (to be confirmed, D-31)

| Data | Proposed retention |
|---|---|
| Raw analytics events | 90 days, then aggregates only |
| Daily aggregates | life of account + 12 months |
| Quarantine uploads | 1 day |
| Rejected uploads | deleted immediately (metadata 30 days) |
| Originals and edited masters | life of account; on churn per contract (D-22/D-31) |
| Audit logs | ≥ 3 years (legal review) |
| Logs, ops tables, pilot exports | See [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md) §8 |
| Sessions/tokens | purge 30 days after expiry |

## 7. Backups and restore

RDS automated backups with PITR (retention per D-27, suggested 14 days) plus a manual snapshot before every production migration. S3 versioning on the private bucket. A restore drill (restore to a new instance, run integrity checks and the isolation test suite against it) is part of Stage 6 and is repeated quarterly.
