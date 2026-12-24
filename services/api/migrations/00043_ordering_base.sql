-- Tables and ordering, the base (D-121, D-122, D-158, D-170; doc 05 §3.13):
-- order sources, the restaurant's ordering settings, its tables and the change
-- counter of its live screens. Also two widened checks: the audit actor
-- "customer" and the cooking requests of the platform vocabulary. Expand-only
-- (D-75): the earlier release reads none of the new tables.

-- +goose Up

-- Platform data: a new delivery app is a new row (D-158).
CREATE TABLE order_sources (
  code   text PRIMARY KEY CHECK (code ~ '^[a-z][a-z0-9_]{1,19}$'),
  kind   text NOT NULL CHECK (kind IN ('own','outside')),
  live   boolean NOT NULL,   -- false: a sales record only, no alert and no kitchen (D-134)
  in_use boolean NOT NULL
);
INSERT INTO order_sources (code, kind, live, in_use) VALUES
  ('table', 'own', true, true), ('takeaway', 'own', true, true), ('home', 'own', true, true),
  ('counter', 'own', true, true), ('swiggy', 'outside', false, true), ('zomato', 'outside', false, true),
  ('zaaroz', 'outside', false, true), ('wangoz', 'outside', false, false);

-- No row means the defaults: off, staff first, Staff until cooking starts.
CREATE TABLE ordering_settings (
  restaurant_id uuid PRIMARY KEY REFERENCES restaurants(id),
  ordering_on   boolean NOT NULL DEFAULT false,
  order_route   text NOT NULL DEFAULT 'staff_first' CHECK (order_route IN ('staff_first','kitchen')),
  cancel_rule   text NOT NULL DEFAULT 'until_cooking' CHECK (cancel_rule IN ('staff','managers','until_cooking'))
);

CREATE TABLE dining_tables (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  label         text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 20),
  -- 60 random bits; never reused, because a removed table keeps its row
  qr_code       text NOT NULL UNIQUE CHECK (qr_code ~ '^[a-z2-7]{12}$'),
  created_at    timestamptz NOT NULL DEFAULT now(),
  removed_at    timestamptz,
  -- only so that a role that may not change the table can still lock the row
  locked_at     timestamptz,
  UNIQUE (restaurant_id, id)
);
CREATE UNIQUE INDEX dining_tables_label_uq ON dining_tables (restaurant_id, lower(label)) WHERE removed_at IS NULL;

-- One row per restaurant, taken by the last statement of every change that a
-- live screen shows: the number then follows the order of commits.
CREATE TABLE order_feed (
  restaurant_id uuid PRIMARY KEY REFERENCES restaurants(id),
  change_no     bigint NOT NULL DEFAULT 0
);

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['ordering_settings', 'dining_tables', 'order_feed'] LOOP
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

-- The public path resolves a table's QR link.
CREATE POLICY public_read ON dining_tables FOR SELECT TO app_public USING (true);
GRANT SELECT (restaurant_id, qr_code, removed_at) ON dining_tables TO app_public;

GRANT SELECT ON order_sources TO app_tenant, app_platform, app_readonly;
GRANT SELECT, INSERT, UPDATE ON ordering_settings, dining_tables, order_feed TO app_tenant;
GRANT SELECT ON ordering_settings, dining_tables, order_feed TO app_platform, app_readonly;

-- A diner in the audit log, without any detail of the person.
ALTER TABLE audit_logs DROP CONSTRAINT audit_logs_actor_kind_check;
ALTER TABLE audit_logs ADD CONSTRAINT audit_logs_actor_kind_check
  CHECK (actor_kind IN ('internal','restaurant','system','customer'));

-- The ready-made cooking requests (D-114). The Kannada, Hindi and Tamil words
-- are drafts until a Platform Owner approves them.
ALTER TABLE vocab_terms DROP CONSTRAINT vocab_terms_kind_check;
ALTER TABLE vocab_terms ADD CONSTRAINT vocab_terms_kind_check CHECK (kind IN
  ('dietary','allergen','price_label','taste_tag','featured_type','dietary_attribute','cooking_request'));
INSERT INTO vocab_terms (kind, code, sort_order) VALUES
  ('cooking_request', 'less_spicy', 1), ('cooking_request', 'extra_spicy', 2),
  ('cooking_request', 'no_onion', 3), ('cooking_request', 'no_garlic', 4),
  ('cooking_request', 'less_oil', 5), ('cooking_request', 'less_salt', 6),
  ('cooking_request', 'no_sugar', 7), ('cooking_request', 'no_ice', 8);
INSERT INTO vocab_labels (kind, code, locale, label)
SELECT 'cooking_request', v.code, l.locale, l.label
FROM (VALUES
  ('less_spicy',  'Less spicy',  'ಖಾರ ಕಡಿಮೆ',        'तीखा कम',        'காரம் குறைவாக'),
  ('extra_spicy', 'Extra spicy', 'ಖಾರ ಹೆಚ್ಚು',        'ज़्यादा तीखा',     'காரம் அதிகமாக'),
  ('no_onion',    'No onion',    'ಈರುಳ್ಳಿ ಬೇಡ',        'प्याज़ के बिना',    'வெங்காயம் வேண்டாம்'),
  ('no_garlic',   'No garlic',   'ಬೆಳ್ಳುಳ್ಳಿ ಬೇಡ',       'लहसुन के बिना',   'பூண்டு வேண்டாம்'),
  ('less_oil',    'Less oil',    'ಎಣ್ಣೆ ಕಡಿಮೆ',        'तेल कम',         'எண்ணெய் குறைவாக'),
  ('less_salt',   'Less salt',   'ಉಪ್ಪು ಕಡಿಮೆ',        'नमक कम',         'உப்பு குறைவாக'),
  ('no_sugar',    'No sugar',    'ಸಕ್ಕರೆ ಬೇಡ',        'चीनी के बिना',     'சர்க்கரை வேண்டாம்'),
  ('no_ice',      'No ice',      'ಐಸ್ ಬೇಡ',          'बर्फ़ के बिना',     'ஐஸ் வேண்டாம்')
) AS v(code, en, kn, hi, ta)
CROSS JOIN LATERAL (VALUES ('en', v.en), ('kn', v.kn), ('hi', v.hi), ('ta', v.ta)) AS l(locale, label);

-- +goose Down
DELETE FROM vocab_labels WHERE kind = 'cooking_request';
DELETE FROM vocab_terms WHERE kind = 'cooking_request';
ALTER TABLE vocab_terms DROP CONSTRAINT vocab_terms_kind_check;
ALTER TABLE vocab_terms ADD CONSTRAINT vocab_terms_kind_check CHECK (kind IN
  ('dietary','allergen','price_label','taste_tag','featured_type','dietary_attribute'));
ALTER TABLE audit_logs DROP CONSTRAINT audit_logs_actor_kind_check;
ALTER TABLE audit_logs ADD CONSTRAINT audit_logs_actor_kind_check
  CHECK (actor_kind IN ('internal','restaurant','system')) NOT VALID;
DROP TABLE order_feed;
DROP TABLE dining_tables;
DROP TABLE ordering_settings;
DROP TABLE order_sources;
