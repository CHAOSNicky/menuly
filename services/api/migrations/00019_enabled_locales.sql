-- The languages a restaurant shows (D-120). The onboarding approval covers the
-- translations in them. Backfilled with the languages the restaurant approves
-- itself and every language that has an open, approved or outdated
-- translation, so none that could be shown today is switched off.
-- Expand-only (D-75): a column with a default.

-- +goose Up
CREATE FUNCTION locales_distinct(locales text[]) RETURNS boolean
LANGUAGE sql IMMUTABLE SET search_path = pg_catalog AS
$$ SELECT count(DISTINCT l) = count(*) FROM unnest(locales) AS l $$;

ALTER TABLE restaurants ADD COLUMN enabled_locales text[] NOT NULL DEFAULT '{en}'
  CONSTRAINT restaurants_enabled_locales CHECK (
    'en' = ANY (enabled_locales) AND enabled_locales <@ ARRAY['en','kn','hi','ta']
    AND array_position(enabled_locales, NULL) IS NULL AND locales_distinct(enabled_locales));

UPDATE restaurants r SET enabled_locales = ARRAY['en'] || ARRAY(
  SELECT l FROM unnest(ARRAY['kn','hi','ta']) AS l
  WHERE EXISTS (SELECT 1 FROM restaurant_language_approvers a
                WHERE a.restaurant_id = r.id AND a.locale = l AND a.approver_kind = 'restaurant')
     OR EXISTS (SELECT 1 FROM translations t WHERE t.restaurant_id = r.id AND t.locale = l
                AND t.state IN ('draft','checked','awaiting_approval','changes_requested','approved','outdated')));

GRANT UPDATE (enabled_locales) ON restaurants TO app_tenant;

-- +goose Down
REVOKE UPDATE (enabled_locales) ON restaurants FROM app_tenant;
ALTER TABLE restaurants DROP COLUMN enabled_locales;
DROP FUNCTION locales_distinct(text[]);
