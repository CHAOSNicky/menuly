-- Translations (T8a): the languages a restaurant approves, the translations of
-- its items, category names and custom price labels, review requests of one
-- language, and the platform vocabulary in Kannada, Hindi and Tamil (doc 05
-- §3.3 to §3.5; D-17, D-18, D-51, D-64, D-111 to D-114).
-- Expand-only (D-75): new tables, a nullable column, wider checks, a new term
-- kind and row-level security that lets every reader of the earlier release
-- keep reading. The earlier release does not know translations, so a trigger
-- returns the waiting translations of a request it cancels to 'checked'.

-- +goose Up

-- Who approves each language for a restaurant (D-51). No row means the Menuly
-- team (D-112).
CREATE TABLE restaurant_language_approvers (
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  locale        text NOT NULL CHECK (locale IN ('kn','hi','ta')),
  approver_kind text NOT NULL CHECK (approver_kind IN ('restaurant','menuly_team')),
  set_by        uuid NOT NULL REFERENCES users(id),
  set_at        timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (restaurant_id, locale)
);

-- A CHECK cannot loop over text[]; no element is null or longer than max_length.
CREATE FUNCTION translation_ingredients_within(items text[], max_length int) RETURNS boolean
LANGUAGE sql IMMUTABLE SET search_path = pg_catalog AS
$$ SELECT coalesce(bool_and(item IS NOT NULL AND char_length(item) <= max_length), true) FROM unnest(items) AS item $$;

-- One table for the three subject types: they share the states, the checks and
-- the approvals. The length limits are one and a half times the English ones,
-- since Indic text counts combining signs.
CREATE TABLE translations (
  id                 uuid PRIMARY KEY,
  restaurant_id      uuid NOT NULL REFERENCES restaurants(id),
  locale             text NOT NULL CHECK (locale IN ('kn','hi','ta')),
  subject_type       text NOT NULL CHECK (subject_type IN ('item','category_name','price_label_custom')),
  item_id            uuid,
  category_id        uuid,
  label_text         text,                 -- the custom price label itself (one translation per distinct text)
  subject_key        text GENERATED ALWAYS AS (coalesce(item_id::text, category_id::text, label_text)) STORED,
  source_revision_id uuid,                 -- the approved revision an item translation was written for
  source_sha256      bytea NOT NULL CHECK (octet_length(source_sha256) = 32),   -- hash of the English text
  name               text,
  description        text CHECK (char_length(description) <= 750),
  ingredients        text[] NOT NULL DEFAULT '{}',
  portion            text CHECK (char_length(portion) <= 120),
  origin             text NOT NULL CHECK (origin IN ('ai_draft','human')),
  content_sha256     bytea NOT NULL CHECK (octet_length(content_sha256) = 32),  -- approvals reference it (D-11)
  state              text NOT NULL DEFAULT 'draft' CHECK (state IN
                     ('draft','checked','awaiting_approval','changes_requested','approved','outdated','superseded','discarded')),
  editors            uuid[] NOT NULL DEFAULT '{}',
  review_comment     text CHECK (char_length(review_comment) <= 1000),
  checked_by         uuid REFERENCES users(id),
  checked_at         timestamptz,
  submitted_at       timestamptz,          -- set at the first send, never cleared
  created_by         uuid NOT NULL REFERENCES users(id),
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  version            int NOT NULL DEFAULT 1,
  UNIQUE (restaurant_id, id),
  FOREIGN KEY (restaurant_id, item_id) REFERENCES menu_items (restaurant_id, id),
  FOREIGN KEY (restaurant_id, category_id) REFERENCES menu_categories (restaurant_id, id),
  FOREIGN KEY (restaurant_id, source_revision_id) REFERENCES menu_item_revisions (restaurant_id, id),
  CONSTRAINT translations_subject CHECK (
    (item_id IS NOT NULL) = (subject_type = 'item')
    AND (category_id IS NOT NULL) = (subject_type = 'category_name')
    AND (label_text IS NOT NULL) = (subject_type = 'price_label_custom')),
  CONSTRAINT translations_source_revision CHECK ((source_revision_id IS NOT NULL) = (subject_type = 'item')),
  CONSTRAINT translations_name_length CHECK (
    char_length(name) BETWEEN 1 AND CASE subject_type WHEN 'item' THEN 150 WHEN 'category_name' THEN 120 ELSE 45 END),
  CONSTRAINT translations_name_required CHECK (name IS NOT NULL OR state IN ('draft','discarded')),
  CONSTRAINT translations_ingredients CHECK (translation_ingredients_within(ingredients, 90)),
  CONSTRAINT translations_checked CHECK ((checked_by IS NULL) = (checked_at IS NULL))
);
CREATE UNIQUE INDEX one_open_translation ON translations (restaurant_id, subject_type, subject_key, locale)
  WHERE state IN ('draft','checked','awaiting_approval','changes_requested');
CREATE UNIQUE INDEX one_live_translation ON translations (restaurant_id, subject_type, subject_key, locale)
  WHERE state IN ('approved','outdated');
CREATE INDEX translations_locale_state_idx ON translations (restaurant_id, locale, state);

-- The subject, the locale and the creator of a row never change. Its text, the
-- English it was written for and its editors change only in a row that was
-- never sent and is a draft afterwards, so a check, an approval and a review
-- request always show exactly what was seen (D-11). The states move only along
-- the list below.
-- +goose StatementBegin
CREATE FUNCTION translation_immutable() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  IF ROW(NEW.id, NEW.restaurant_id, NEW.locale, NEW.subject_type, NEW.item_id, NEW.category_id, NEW.label_text, NEW.created_by, NEW.created_at)
     IS DISTINCT FROM
     ROW(OLD.id, OLD.restaurant_id, OLD.locale, OLD.subject_type, OLD.item_id, OLD.category_id, OLD.label_text, OLD.created_by, OLD.created_at) THEN
    RAISE EXCEPTION 'translation_immutable' USING ERRCODE = 'check_violation';
  END IF;
  IF ROW(NEW.source_revision_id, NEW.source_sha256, NEW.name, NEW.description, NEW.ingredients, NEW.portion, NEW.origin, NEW.content_sha256, NEW.editors)
     IS DISTINCT FROM
     ROW(OLD.source_revision_id, OLD.source_sha256, OLD.name, OLD.description, OLD.ingredients, OLD.portion, OLD.origin, OLD.content_sha256, OLD.editors)
     AND NOT (OLD.submitted_at IS NULL AND OLD.state IN ('draft','checked') AND NEW.state = 'draft') THEN
    RAISE EXCEPTION 'translation_immutable' USING ERRCODE = 'check_violation';
  END IF;
  IF OLD.submitted_at IS NOT NULL AND NEW.submitted_at IS NULL THEN
    RAISE EXCEPTION 'translation_immutable' USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.state <> OLD.state AND NOT (
       (OLD.state = 'draft' AND NEW.state IN ('checked','approved','discarded'))
    OR (OLD.state = 'checked' AND NEW.state IN ('draft','approved','awaiting_approval','discarded'))
    OR (OLD.state = 'awaiting_approval' AND NEW.state IN ('approved','changes_requested','checked','draft'))
    OR (OLD.state = 'changes_requested' AND NEW.state = 'discarded')
    OR (OLD.state = 'approved' AND NEW.state IN ('outdated','superseded'))
    OR (OLD.state = 'outdated' AND NEW.state = 'superseded')) THEN
    RAISE EXCEPTION 'translation_immutable' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER translation_immutable BEFORE UPDATE ON translations
  FOR EACH ROW EXECUTE FUNCTION translation_immutable();

-- A review request of one language (D-113); NULL is a request of item revisions.
ALTER TABLE review_requests ADD COLUMN locale text CHECK (locale IN ('kn','hi','ta'));

-- source_changed: the target was set aside because its English changed.
ALTER TABLE review_targets DROP CONSTRAINT review_targets_decision_check;
ALTER TABLE review_targets ADD CONSTRAINT review_targets_decision_check
  CHECK (decision IN ('pending','approved','changes_requested','item_archived','source_changed'));

-- The application returns the translations of a cancelled request to 'checked'
-- itself, before it cancels the request; this covers the earlier release.
-- +goose StatementBegin
CREATE FUNCTION translations_reopen_on_cancel() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  UPDATE translations SET state = 'checked', updated_at = now(), version = version + 1
  WHERE restaurant_id = NEW.restaurant_id AND state = 'awaiting_approval' AND id IN (
    SELECT target_id FROM review_targets
    WHERE restaurant_id = NEW.restaurant_id AND review_request_id = NEW.id AND decision = 'pending'
      AND target_type IN ('item_translation','text_translation'));
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER translations_reopen_on_cancel AFTER UPDATE OF state ON review_requests
  FOR EACH ROW WHEN (NEW.locale IS NOT NULL AND NEW.state = 'cancelled' AND OLD.state <> 'cancelled')
  EXECUTE FUNCTION translations_reopen_on_cancel();

-- Row-level security (doc 05 §2): tenant_isolation, migrator_all and
-- readonly_read, and no internal_read.
-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['restaurant_language_approvers', 'translations'] LOOP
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

-- Nothing is deleted: a translation changes state.
GRANT SELECT, INSERT, UPDATE ON restaurant_language_approvers, translations TO app_tenant, app_platform;
GRANT SELECT ON restaurant_language_approvers, translations TO app_readonly;

-- "Jain-friendly" and "Vegan" are columns of an item; their public words are
-- vocabulary terms like the others (D-114).
ALTER TABLE vocab_terms DROP CONSTRAINT vocab_terms_kind_check;
ALTER TABLE vocab_terms ADD CONSTRAINT vocab_terms_kind_check
  CHECK (kind IN ('dietary','allergen','price_label','taste_tag','featured_type','dietary_attribute'));
INSERT INTO vocab_terms (kind, code, sort_order) VALUES
  ('dietary_attribute', 'jain_friendly', 1), ('dietary_attribute', 'vegan', 2);
INSERT INTO vocab_labels (kind, code, locale, label) VALUES
  ('dietary_attribute', 'jain_friendly', 'en', 'Jain-friendly'), ('dietary_attribute', 'vegan', 'en', 'Vegan');

ALTER TABLE vocab_labels ADD CONSTRAINT vocab_labels_label_length CHECK (char_length(label) BETWEEN 1 AND 60);

-- Draft labels, written by Claude. They are public only after a Platform Owner
-- approves them: reviewed_at stays NULL until then (D-114).
INSERT INTO vocab_labels (kind, code, locale, label)
SELECT v.kind, v.code, l.locale, l.label
FROM (VALUES
  ('dietary', 'veg', 'ಸಸ್ಯಾಹಾರ', 'शाकाहारी', 'சைவம்'),
  ('dietary', 'non_veg', 'ಮಾಂಸಾಹಾರ', 'मांसाहारी', 'அசைவம்'),
  ('dietary', 'egg', 'ಮೊಟ್ಟೆ', 'अंडा', 'முட்டை'),
  ('dietary_attribute', 'jain_friendly', 'ಜೈನರಿಗೆ ಸೂಕ್ತ', 'जैन-अनुकूल', 'ஜைனர்களுக்கு ஏற்றது'),
  ('dietary_attribute', 'vegan', 'ವೀಗನ್', 'वीगन', 'வீகன்'),
  ('allergen', 'gluten_cereals', 'ಗ್ಲುಟನ್ (ಧಾನ್ಯಗಳು)', 'ग्लूटेन (अनाज)', 'குளூட்டன் (தானியங்கள்)'),
  ('allergen', 'crustaceans', 'ಕಠಿಣಚರ್ಮಿಗಳು (ಸೀಗಡಿ, ಏಡಿ)', 'क्रस्टेशियन (झींगा, केकड़ा)', 'ஓட்டுமீன்கள் (இறால், நண்டு)'),
  ('allergen', 'milk', 'ಹಾಲು', 'दूध', 'பால்'),
  ('allergen', 'eggs', 'ಮೊಟ್ಟೆ', 'अंडे', 'முட்டை'),
  ('allergen', 'fish', 'ಮೀನು', 'मछली', 'மீன்'),
  ('allergen', 'peanuts', 'ಕಡಲೆಕಾಯಿ', 'मूंगफली', 'வேர்க்கடலை'),
  ('allergen', 'tree_nuts', 'ಮರದ ಬೀಜಗಳು (ಬಾದಾಮಿ, ಗೋಡಂಬಿ)', 'मेवे (बादाम, काजू)', 'மரக்கொட்டைகள் (பாதாம், முந்திரி)'),
  ('allergen', 'soybeans', 'ಸೋಯಾಬೀನ್', 'सोयाबीन', 'சோயாபீன்ஸ்'),
  ('allergen', 'sulphites', 'ಸಲ್ಫೈಟ್‌ಗಳು', 'सल्फाइट', 'சல்பைட்டுகள்'),
  ('price_label', 'half', 'ಅರ್ಧ', 'आधा', 'அரை'),
  ('price_label', 'full', 'ಪೂರ್ಣ', 'पूरा', 'முழு'),
  ('price_label', 'regular', 'ಸಾಮಾನ್ಯ', 'सामान्य', 'சாதாரண'),
  ('price_label', 'large', 'ದೊಡ್ಡದು', 'बड़ा', 'பெரியது'),
  ('price_label', 'plate', 'ಪ್ಲೇಟ್', 'प्लेट', 'பிளேட்'),
  ('price_label', 'single', 'ಸಿಂಗಲ್', 'सिंगल', 'சிங்கிள்'),
  ('price_label', 'double', 'ಡಬಲ್', 'डबल', 'டபுள்')
) AS v (kind, code, kn, hi, ta)
CROSS JOIN LATERAL (VALUES ('kn', v.kn), ('hi', v.hi), ('ta', v.ta)) AS l (locale, label);

-- The vocabulary is platform data. Everyone who read it still does; only a
-- transaction that sets app.vocabulary_write changes a label, never an English
-- one. Restaurant and internal transactions never set it.
ALTER TABLE vocab_labels ENABLE ROW LEVEL SECURITY;
ALTER TABLE vocab_labels FORCE ROW LEVEL SECURITY;
CREATE POLICY vocab_read ON vocab_labels FOR SELECT TO app_tenant, app_platform, app_readonly USING (true);
CREATE POLICY vocab_write ON vocab_labels FOR UPDATE TO app_tenant
  USING (current_setting('app.vocabulary_write', true) = 'on' AND locale <> 'en')
  WITH CHECK (current_setting('app.vocabulary_write', true) = 'on' AND locale <> 'en');
CREATE POLICY migrator_all ON vocab_labels TO app_migrator USING (true) WITH CHECK (true);
GRANT UPDATE (label, reviewed_by, reviewed_at) ON vocab_labels TO app_tenant;

-- +goose Down
REVOKE UPDATE (label, reviewed_by, reviewed_at) ON vocab_labels FROM app_tenant;
DROP POLICY migrator_all ON vocab_labels;
DROP POLICY vocab_write ON vocab_labels;
DROP POLICY vocab_read ON vocab_labels;
ALTER TABLE vocab_labels NO FORCE ROW LEVEL SECURITY;
ALTER TABLE vocab_labels DISABLE ROW LEVEL SECURITY;
DELETE FROM vocab_labels WHERE locale <> 'en' OR kind = 'dietary_attribute';
ALTER TABLE vocab_labels DROP CONSTRAINT vocab_labels_label_length;
DELETE FROM vocab_terms WHERE kind = 'dietary_attribute';
ALTER TABLE vocab_terms DROP CONSTRAINT vocab_terms_kind_check;
ALTER TABLE vocab_terms ADD CONSTRAINT vocab_terms_kind_check
  CHECK (kind IN ('dietary','allergen','price_label','taste_tag','featured_type'));

-- What T8 cannot hold: approvals of translations, and requests of a language
-- with their targets. The rules that refuse changes to decided targets and
-- deletes outside a draft are switched off for these statements.
ALTER TABLE review_targets DISABLE TRIGGER review_targets_update_rule;
ALTER TABLE review_targets DISABLE TRIGGER review_targets_delete_rule;
UPDATE approvals SET review_target_id = NULL WHERE target_type IN ('item_translation','text_translation');
DELETE FROM review_targets WHERE target_type IN ('item_translation','text_translation')
  OR review_request_id IN (SELECT id FROM review_requests WHERE locale IS NOT NULL);
ALTER TABLE review_targets ENABLE TRIGGER review_targets_update_rule;
ALTER TABLE review_targets ENABLE TRIGGER review_targets_delete_rule;
DELETE FROM approvals WHERE target_type IN ('item_translation','text_translation');
DELETE FROM review_requests WHERE locale IS NOT NULL;

DROP TRIGGER translations_reopen_on_cancel ON review_requests;
DROP FUNCTION translations_reopen_on_cancel();
ALTER TABLE review_requests DROP COLUMN locale;
ALTER TABLE review_targets DROP CONSTRAINT review_targets_decision_check;
ALTER TABLE review_targets ADD CONSTRAINT review_targets_decision_check
  CHECK (decision IN ('pending','approved','changes_requested','item_archived'));
DROP TABLE translations;
DROP FUNCTION translation_immutable();
DROP FUNCTION translation_ingredients_within(text[], int);
DROP TABLE restaurant_language_approvers;
