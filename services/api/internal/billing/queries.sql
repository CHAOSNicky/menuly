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

-- name: RestaurantsDue :many
-- The restaurants whose next time has come: the trial's end, the paid time's and
-- that of its extra days, the pause and the end of the dashboard's access. With
-- reminders on, also those whose pause is near or has come. today and grace_over
-- are dates of India. A restaurant that left is passed by. The worker reads past
-- row-level security, so it returns IDs only.
SELECT s.restaurant_id
FROM subscriptions s
JOIN restaurants r ON r.id = s.restaurant_id
WHERE r.churned_at IS NULL
  AND ((s.state = 'trialing' AND s.trial_ends_at <= @now::timestamptz)
    OR (s.state = 'active' AND s.paid_until < @today::date)
    OR (s.state = 'grace' AND s.paid_until < @grace_over::date)
    OR (s.paused_at IS NULL AND s.pauses_at <= @now::timestamptz)
    OR (r.dashboard_access <> 'none' AND s.access_ends_at <= @now::timestamptz)
    OR (@reminders::boolean AND r.dashboard_access <> 'none'
        AND (s.paused_at IS NOT NULL OR s.pauses_at <= @pause_before::timestamptz)))
ORDER BY s.restaurant_id;

-- name: InsertNotice :execrows
-- A reminder that is there already is left as it is.
INSERT INTO owner_notices (id, restaurant_id, kind, due_on, event_on, skipped_at)
VALUES (@id, @restaurant_id, @kind, @due_on, @event_on, sqlc.narg(skipped_at))
ON CONFLICT DO NOTHING;

-- name: ReviveNotice :one
-- A reminder that is due, was skipped and never sent: the date it is about moved
-- away and has come back. One that a later reminder replaced is never due again.
UPDATE owner_notices SET skipped_at = NULL
WHERE restaurant_id = @restaurant_id AND kind = @kind AND event_on = @event_on
  AND skipped_at IS NOT NULL AND emailed_at IS NULL
RETURNING id;

-- name: MenulyPauseUntold :one
-- Whether Menuly's pause is on and no email of it was sent since it began.
SELECT EXISTS (
  SELECT 1 FROM restaurants r
  WHERE r.id = @restaurant_id AND r.menuly_paused_at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM owner_notices n
      WHERE n.restaurant_id = r.id AND n.kind = 'menuly_paused' AND n.emailed_at >= r.menuly_paused_at)
);

-- name: MenulyResumeUntold :one
-- Whether the last email of Menuly's pause or its end that was sent said the
-- menu was paused. Asked when the menu has gone live, so Menuly's pause is off.
SELECT coalesce((
  SELECT n.kind = 'menuly_paused' FROM owner_notices n
  WHERE n.restaurant_id = @restaurant_id AND n.kind IN ('menuly_paused', 'menuly_resumed') AND n.emailed_at IS NOT NULL
  ORDER BY n.emailed_at DESC, n.id DESC
  LIMIT 1), false)::boolean;
