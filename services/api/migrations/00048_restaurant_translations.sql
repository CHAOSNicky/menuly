-- The restaurant itself as a translation subject (D-139, D-143): its name,
-- description and slogan, held in the name, description and portion columns.
-- A restaurant subject has no item, category or label, so subject_key is the
-- restaurant's ID and one language keeps one open and one live row. Expand-only
-- (D-75): wider checks; subject_key is derived, and it is made again with the
-- same values because PostgreSQL 16 (D-95) cannot change its expression.

-- +goose Up
ALTER TABLE translations DROP CONSTRAINT translations_subject_type_check;
ALTER TABLE translations ADD CONSTRAINT translations_subject_type_check
  CHECK (subject_type IN ('item','category_name','price_label_custom','restaurant'));
ALTER TABLE translations DROP CONSTRAINT translations_description_check;
ALTER TABLE translations ADD CONSTRAINT translations_description_check
  CHECK (char_length(description) <= CASE subject_type WHEN 'restaurant' THEN 900 ELSE 750 END);
ALTER TABLE translations DROP CONSTRAINT translations_name_length;
ALTER TABLE translations ADD CONSTRAINT translations_name_length CHECK (
  char_length(name) BETWEEN 1 AND CASE subject_type
    WHEN 'restaurant' THEN 180 WHEN 'item' THEN 150 WHEN 'category_name' THEN 120 ELSE 45 END);

-- Dropping the column drops the two unique indexes on it.
ALTER TABLE translations DROP COLUMN subject_key;
ALTER TABLE translations ADD COLUMN subject_key text GENERATED ALWAYS AS (
  coalesce(item_id::text, category_id::text, label_text, CASE WHEN subject_type = 'restaurant' THEN restaurant_id::text END)) STORED;
CREATE UNIQUE INDEX one_open_translation ON translations (restaurant_id, subject_type, subject_key, locale)
  WHERE state IN ('draft','checked','awaiting_approval','changes_requested');
CREATE UNIQUE INDEX one_live_translation ON translations (restaurant_id, subject_type, subject_key, locale)
  WHERE state IN ('approved','outdated');

-- +goose Down
-- The narrower checks come back NOT VALID, so no translation made meanwhile is
-- deleted. The column keeps the wider expression: the release before ignores a
-- row of a subject it does not know, and a restaurant row without a key could
-- be opened twice.
ALTER TABLE translations DROP CONSTRAINT translations_name_length;
ALTER TABLE translations ADD CONSTRAINT translations_name_length CHECK (
  char_length(name) BETWEEN 1 AND CASE subject_type WHEN 'item' THEN 150 WHEN 'category_name' THEN 120 ELSE 45 END) NOT VALID;
ALTER TABLE translations DROP CONSTRAINT translations_description_check;
ALTER TABLE translations ADD CONSTRAINT translations_description_check CHECK (char_length(description) <= 750) NOT VALID;
ALTER TABLE translations DROP CONSTRAINT translations_subject_type_check;
ALTER TABLE translations ADD CONSTRAINT translations_subject_type_check
  CHECK (subject_type IN ('item','category_name','price_label_custom')) NOT VALID;
