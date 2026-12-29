-- Queries of a restaurant's standing. Every statement names the restaurant: the
-- worker's role passes by row-level security. The restaurant row is tenancy's,
-- whose standing columns billing alone writes.

-- name: LockRestaurant :one
-- Everyone who writes a standing holds the restaurant row, so two of them go one
-- after the other. NO KEY UPDATE: a table order's foreign keys must still be
-- able to read the row.
SELECT id FROM restaurants WHERE id = @id FOR NO KEY UPDATE;

-- name: StoredStanding :one
SELECT r.kind, r.status, r.dashboard_access, r.dashboard_access_reason, r.menuly_paused_at, r.churned_at, r.churn_reason,
       s.state, s.trial_starts_at, s.trial_ends_at, s.paid_until, s.pauses_at, s.paused_at, s.access_ends_at
FROM restaurants r
JOIN subscriptions s ON s.restaurant_id = r.id
WHERE r.id = @restaurant_id;

-- name: InsertSubscription :execrows
INSERT INTO subscriptions (restaurant_id, state, trial_starts_at, trial_ends_at, pauses_at, updated_at)
VALUES (@restaurant_id, 'trialing', @starts_at::timestamptz, @ends_at::timestamptz, @ends_at::timestamptz,
  @starts_at::timestamptz)
ON CONFLICT (restaurant_id) DO NOTHING;

-- name: MayWriteStanding :one
-- The worker writes the standing itself; the API's role only through
-- set_restaurant_standing.
SELECT has_table_privilege('subscriptions', 'UPDATE')::boolean;

-- name: WriteRestaurantStanding :exec
UPDATE restaurants SET status = @status, dashboard_access = @dashboard_access,
  dashboard_access_reason = sqlc.narg(dashboard_access_reason), menuly_paused_at = sqlc.narg(menuly_paused_at),
  churned_at = sqlc.narg(churned_at), churn_reason = sqlc.narg(churn_reason), updated_at = @now::timestamptz
WHERE id = @restaurant_id;

-- name: WriteSubscription :exec
UPDATE subscriptions SET state = @state, trial_ends_at = @trial_ends_at, paid_until = sqlc.narg(paid_until),
  pauses_at = sqlc.narg(pauses_at), paused_at = sqlc.narg(paused_at), access_ends_at = sqlc.narg(access_ends_at),
  updated_at = @now::timestamptz
WHERE restaurant_id = @restaurant_id;

-- name: SetRestaurantStanding :exec
SELECT set_restaurant_standing(@restaurant_id::uuid, @status::text, @dashboard_access::text,
  sqlc.narg(dashboard_access_reason)::text, sqlc.narg(menuly_paused_at)::timestamptz, sqlc.narg(churned_at)::timestamptz,
  sqlc.narg(churn_reason)::text, @state::text, @trial_ends_at::timestamptz, sqlc.narg(paid_until)::date,
  sqlc.narg(pauses_at)::timestamptz, sqlc.narg(paused_at)::timestamptz, sqlc.narg(access_ends_at)::timestamptz,
  @now::timestamptz);
