-- Counter access (D-176; doc 05 §3.13): a flag on one Staff member's
-- membership that lets them handle orders and cancel dishes, also where the
-- Staff switch for orders is off. Expand-only (D-75): new columns with
-- defaults, a new table and a view with the same columns.

-- +goose Up

ALTER TABLE restaurant_memberships
  ADD COLUMN counter_access boolean NOT NULL DEFAULT false,
  ADD COLUMN counter_access_by uuid REFERENCES users(id),
  ADD COLUMN counter_access_at timestamptz,
  ADD CONSTRAINT memberships_counter_access CHECK (NOT counter_access OR (counter_access_by IS NOT NULL AND counter_access_at IS NOT NULL));

-- Counter access belongs to a Staff member as they are: a new role or a new
-- status takes it away, whichever release makes the change.
-- +goose StatementBegin
CREATE FUNCTION memberships_end_counter_access() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.role_id <> OLD.role_id OR NEW.status <> OLD.status THEN
    NEW.counter_access := false;
    NEW.counter_access_by := NULL;
    NEW.counter_access_at := NULL;
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER memberships_end_counter_access BEFORE UPDATE OF role_id, status ON restaurant_memberships
  FOR EACH ROW EXECUTE FUNCTION memberships_end_counter_access();

-- What Counter access adds, written only by `menuly migrate up` from the code
-- (authz.CounterCapabilities).
CREATE TABLE counter_capabilities (
  capability text PRIMARY KEY
);

CREATE OR REPLACE VIEW member_capabilities WITH (security_invoker = true) AS
SELECT m.restaurant_id, m.user_id, m.role_id, rc.capability
FROM restaurant_memberships m
JOIN role_capabilities rc ON rc.role_id = m.role_id
WHERE NOT EXISTS (
  SELECT 1
  FROM role_switches s
  JOIN role_switch_capabilities c ON c.switch_key = s.key
  LEFT JOIN restaurant_role_switches r ON r.restaurant_id = m.restaurant_id AND r.switch_key = s.key
  WHERE s.role_id = m.role_id AND c.capability = rc.capability AND NOT coalesce(r.is_on, s.default_on))
UNION
SELECT m.restaurant_id, m.user_id, m.role_id, c.capability
FROM restaurant_memberships m
CROSS JOIN counter_capabilities c
WHERE m.counter_access;

GRANT UPDATE (counter_access, counter_access_by, counter_access_at) ON restaurant_memberships TO app_tenant;
GRANT SELECT ON counter_capabilities TO app_tenant, app_platform, app_readonly;

-- +goose Down
CREATE OR REPLACE VIEW member_capabilities WITH (security_invoker = true) AS
SELECT m.restaurant_id, m.user_id, m.role_id, rc.capability
FROM restaurant_memberships m
JOIN role_capabilities rc ON rc.role_id = m.role_id
WHERE NOT EXISTS (
  SELECT 1
  FROM role_switches s
  JOIN role_switch_capabilities c ON c.switch_key = s.key
  LEFT JOIN restaurant_role_switches r ON r.restaurant_id = m.restaurant_id AND r.switch_key = s.key
  WHERE s.role_id = m.role_id AND c.capability = rc.capability AND NOT coalesce(r.is_on, s.default_on));
DROP TABLE counter_capabilities;
DROP TRIGGER memberships_end_counter_access ON restaurant_memberships;
DROP FUNCTION memberships_end_counter_access();
ALTER TABLE restaurant_memberships
  DROP CONSTRAINT memberships_counter_access,
  DROP COLUMN counter_access,
  DROP COLUMN counter_access_by,
  DROP COLUMN counter_access_at;
