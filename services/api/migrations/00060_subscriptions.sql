-- The trial and the subscription of a restaurant (doc 05 §3.10; D-04, D-31,
-- D-198, D-199): when the menu pauses, how long the dashboard stays, Menuly's
-- own pause, and the reminders to the Owner. Expand-only (D-75): a nullable
-- column, new tables and new functions. The release before writes none of it.

-- +goose Up

-- Menuly's own pause (D-198), apart from the trial and the subscription.
ALTER TABLE restaurants ADD COLUMN menuly_paused_at timestamptz;

-- One row for each restaurant that has been live. The stored standing is what
-- billing.Settle worked out; the facts are the trial's end, the date paid until
-- and, once it took effect, the time of the automatic pause.
CREATE TABLE subscriptions (
  restaurant_id   uuid PRIMARY KEY REFERENCES restaurants(id),
  state           text NOT NULL CHECK (state IN ('trialing','trial_ended','active','grace','lapsed')),
  trial_starts_at timestamptz NOT NULL,     -- the first publication (D-05)
  trial_ends_at   timestamptz NOT NULL,
  paid_until      date,                     -- the last day paid for, India time
  pauses_at       timestamptz,
  paused_at       timestamptz,
  access_ends_at  timestamptz,
  updated_at      timestamptz NOT NULL DEFAULT now()
);

-- A notice to the Owner (D-198, D-199). A reminder of the trial or subscription
-- is written once per restaurant, kind and date it is about; Menuly's own pause
-- and its end are told each time.
CREATE TABLE owner_notices (
  id            uuid PRIMARY KEY,
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  kind          text NOT NULL CHECK (kind IN ('trial_7','trial_3','trial_1','trial_paused','grace_started',
                  'grace_last','lapse_paused','access_7','menuly_paused','menuly_resumed')),
  due_on        date NOT NULL,
  event_on      date NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  emailed_at    timestamptz,
  skipped_at    timestamptz
);
CREATE UNIQUE INDEX owner_notices_once ON owner_notices (restaurant_id, kind, event_on)
  WHERE kind NOT IN ('menuly_paused','menuly_resumed');

-- +goose StatementBegin
DO $$
DECLARE
  t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['subscriptions', 'owner_notices'] LOOP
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

-- The restaurants that are live already: their trial counts from their first
-- publication. billing.Settle corrects the state and the time of the pause.
INSERT INTO subscriptions (restaurant_id, state, trial_starts_at, trial_ends_at, pauses_at)
SELECT restaurant_id,
       CASE WHEN first_published_at + interval '720 hours' > now() THEN 'trialing' ELSE 'trial_ended' END,
       first_published_at, first_published_at + interval '720 hours', first_published_at + interval '720 hours'
FROM public_menus
WHERE first_published_at IS NOT NULL;

-- The API writes a restaurant's standing only here, and only for the Menuly
-- team: app_tenant has no right to update status, dashboard access or
-- subscriptions. The worker (app_platform) writes the same columns itself.
-- +goose StatementBegin
CREATE FUNCTION set_restaurant_standing(
  p_restaurant_id uuid, p_status text, p_access text, p_access_reason text,
  p_menuly_paused_at timestamptz, p_churned_at timestamptz, p_churn_reason text,
  p_state text, p_trial_ends_at timestamptz, p_paid_until date,
  p_pauses_at timestamptz, p_paused_at timestamptz, p_access_ends_at timestamptz,
  p_now timestamptz
) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  -- Never back to onboarding, and only a test restaurant's trial moves (D-04).
  IF p_restaurant_id IS DISTINCT FROM public.app_current_restaurant() OR p_status = 'onboarding'
      OR EXISTS (SELECT 1 FROM public.subscriptions s JOIN public.restaurants r ON r.id = s.restaurant_id
        WHERE s.restaurant_id = p_restaurant_id AND r.kind <> 'test'
          AND s.trial_ends_at IS DISTINCT FROM p_trial_ends_at) THEN
    RAISE EXCEPTION 'standing_not_allowed' USING ERRCODE = 'insufficient_privilege';
  END IF;
  -- An active Platform Owner or Menuly Admin: the roles that hold these
  -- capabilities.
  IF NOT EXISTS (SELECT 1 FROM public.users u
      JOIN public.internal_role_assignments a ON a.user_id = u.id
      JOIN public.role_capabilities c ON c.role_id = a.role_id
      WHERE u.id = public.app_current_user() AND u.kind = 'internal' AND u.status = 'active'
        AND c.capability IN ('menu.pause', 'menu.reactivate', 'billing.records.manage')) THEN
    RAISE EXCEPTION 'standing_not_allowed' USING ERRCODE = 'insufficient_privilege';
  END IF;
  UPDATE public.restaurants SET status = p_status, dashboard_access = p_access,
      dashboard_access_reason = p_access_reason, menuly_paused_at = p_menuly_paused_at,
      churned_at = p_churned_at, churn_reason = p_churn_reason, updated_at = p_now
    WHERE id = p_restaurant_id;
  UPDATE public.subscriptions SET state = p_state, trial_ends_at = p_trial_ends_at, paid_until = p_paid_until,
      pauses_at = p_pauses_at, paused_at = p_paused_at, access_ends_at = p_access_ends_at, updated_at = p_now
    WHERE restaurant_id = p_restaurant_id;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'standing_without_subscription';
  END IF;
END
$$;
-- +goose StatementEnd

-- Ends the restaurant sessions of the members of a restaurant whose dashboard
-- access is closed and who belong to no other open restaurant (D-04). It does
-- nothing while the restaurant is open. It reads memberships of other
-- restaurants, which the API's role cannot.
-- +goose StatementBegin
CREATE FUNCTION end_closed_restaurant_sessions(p_restaurant_id uuid, p_now timestamptz) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
  ended bigint;
BEGIN
  IF NOT EXISTS (SELECT 1 FROM public.restaurants r WHERE r.id = p_restaurant_id AND r.dashboard_access = 'none') THEN
    RETURN 0;
  END IF;
  -- Two restaurants of one member may close at once, and neither transaction
  -- sees the other's. Both hold the member's row, in ID order, so the second
  -- looks only after the first is done. NO KEY UPDATE lets the foreign keys on
  -- users through.
  PERFORM 1 FROM public.users u
    WHERE u.id IN (SELECT m.user_id FROM public.restaurant_memberships m
                   WHERE m.restaurant_id = p_restaurant_id AND m.status = 'active')
    ORDER BY u.id FOR NO KEY UPDATE;
  UPDATE public.sessions s SET revoked_at = p_now
    WHERE s.app = 'restaurant' AND s.revoked_at IS NULL
      AND s.user_id IN (SELECT m.user_id FROM public.restaurant_memberships m
                        WHERE m.restaurant_id = p_restaurant_id AND m.status = 'active')
      AND NOT EXISTS (SELECT 1 FROM public.restaurant_memberships o
                      JOIN public.restaurants r ON r.id = o.restaurant_id
                      WHERE o.user_id = s.user_id AND o.status = 'active' AND r.dashboard_access <> 'none');
  GET DIAGNOSTICS ended = ROW_COUNT;
  RETURN ended;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION set_restaurant_standing(uuid, text, text, text, timestamptz, timestamptz, text, text,
  timestamptz, date, timestamptz, timestamptz, timestamptz, timestamptz),
  end_closed_restaurant_sessions(uuid, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION set_restaurant_standing(uuid, text, text, text, timestamptz, timestamptz, text, text,
  timestamptz, date, timestamptz, timestamptz, timestamptz, timestamptz) TO app_tenant;
GRANT EXECUTE ON FUNCTION end_closed_restaurant_sessions(uuid, timestamptz) TO app_tenant, app_platform;

GRANT SELECT ON subscriptions TO app_tenant;
GRANT SELECT, INSERT ON owner_notices TO app_tenant;
GRANT SELECT, INSERT, UPDATE ON subscriptions, owner_notices TO app_platform;
GRANT SELECT ON subscriptions, owner_notices TO app_readonly;

-- +goose Down
DROP FUNCTION end_closed_restaurant_sessions(uuid, timestamptz);
DROP FUNCTION set_restaurant_standing(uuid, text, text, text, timestamptz, timestamptz, text, text,
  timestamptz, date, timestamptz, timestamptz, timestamptz, timestamptz);
DROP TABLE owner_notices;
DROP TABLE subscriptions;
ALTER TABLE restaurants DROP COLUMN menuly_paused_at;
