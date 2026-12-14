-- name: SlugKnown :one
-- Whether a slug belongs to a restaurant now or did before (slugs are never
-- reused, D-02). Run on the app_public pool: both tables are readable there.
SELECT COALESCE(
    EXISTS (SELECT 1 FROM restaurants r WHERE r.slug = @slug::text)
    OR EXISTS (SELECT 1 FROM restaurant_slug_history h WHERE h.slug = @slug::text),
    false)::boolean AS known;
