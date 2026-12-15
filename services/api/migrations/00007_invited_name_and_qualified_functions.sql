-- An invited member is listed with the name the inviter typed until they
-- accept (T5). The column is added empty and nullable: the T4 and earlier T5
-- releases never read or write it, so the switch back keeps working (D-75).
-- The two functions below are re-created with schema-qualified table names,
-- with the same behaviour as in 00004.

-- +goose Up
ALTER TABLE restaurant_memberships
  ADD COLUMN invited_name text CHECK (char_length(invited_name) <= 120);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION restaurant_memberships_role_scope() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF (SELECT scope FROM public.roles WHERE id = NEW.role_id) IS DISTINCT FROM 'restaurant' THEN
    RAISE EXCEPTION 'a restaurant membership needs a role of scope restaurant' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION app_internal_user_sees(rid uuid) RETURNS boolean
LANGUAGE sql STABLE SECURITY INVOKER AS $$
  SELECT CASE current_setting('app.internal_access', true)
    WHEN 'all_restaurants' THEN true
    WHEN 'assigned_restaurants' THEN EXISTS (
      SELECT 1 FROM public.internal_restaurant_assignments a
      WHERE a.user_id = app_current_user() AND a.restaurant_id = rid)
    ELSE false
  END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION app_internal_user_sees(rid uuid) RETURNS boolean
LANGUAGE sql STABLE SECURITY INVOKER AS $$
  SELECT CASE current_setting('app.internal_access', true)
    WHEN 'all_restaurants' THEN true
    WHEN 'assigned_restaurants' THEN EXISTS (
      SELECT 1 FROM internal_restaurant_assignments a
      WHERE a.user_id = app_current_user() AND a.restaurant_id = rid)
    ELSE false
  END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION restaurant_memberships_role_scope() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF (SELECT scope FROM roles WHERE id = NEW.role_id) IS DISTINCT FROM 'restaurant' THEN
    RAISE EXCEPTION 'a restaurant membership needs a role of scope restaurant' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

ALTER TABLE restaurant_memberships DROP COLUMN invited_name;
