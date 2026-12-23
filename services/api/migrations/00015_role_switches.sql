-- Role switches (D-115; doc 05 §3.13): the Owner turns parts of what Managers
-- and Staff may do off and on. A switch removes capabilities of its role; it
-- never adds one. Expand-only (D-75): three new tables and a view. The earlier
-- release reads role_capabilities and does not know the switches.

-- +goose Up

-- The switches and the capabilities each removes, written only by
-- `menuly migrate up` from the code (authz.Switches), like the system roles.
CREATE TABLE role_switches (
  key        text PRIMARY KEY CHECK (char_length(key) BETWEEN 1 AND 60),
  role_id    uuid NOT NULL REFERENCES roles(id),
  default_on boolean NOT NULL
);
CREATE TABLE role_switch_capabilities (
  switch_key text NOT NULL REFERENCES role_switches(key) ON DELETE CASCADE,
  capability text NOT NULL,
  PRIMARY KEY (switch_key, capability)
);

-- A restaurant's own settings; no row means the default.
CREATE TABLE restaurant_role_switches (
  restaurant_id uuid NOT NULL REFERENCES restaurants(id),
  switch_key    text NOT NULL CHECK (char_length(switch_key) BETWEEN 1 AND 60),
  is_on         boolean NOT NULL,
  changed_by    uuid NOT NULL REFERENCES users(id),
  changed_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (restaurant_id, switch_key)
);

ALTER TABLE restaurant_role_switches ENABLE ROW LEVEL SECURITY;
ALTER TABLE restaurant_role_switches FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON restaurant_role_switches TO app_tenant
  USING (restaurant_id = app_current_restaurant())
  WITH CHECK (restaurant_id = app_current_restaurant());
-- The access check reads a member's capabilities with only the user set. A
-- switch it could not see would count as on, so a member reads the switches of
-- their restaurants as they read the restaurants (restaurants.member_read).
CREATE POLICY member_read ON restaurant_role_switches FOR SELECT TO app_tenant
  USING (EXISTS (SELECT 1 FROM restaurant_memberships m
                 WHERE m.restaurant_id = restaurant_role_switches.restaurant_id
                   AND m.user_id = app_current_user()
                   AND m.status = 'active'));
CREATE POLICY migrator_all ON restaurant_role_switches TO app_migrator USING (true) WITH CHECK (true);
CREATE POLICY readonly_read ON restaurant_role_switches FOR SELECT TO app_readonly USING (true);

-- What each member may do: the capabilities of the member's role, without
-- those of a switch that is off. security_invoker: the caller's own rights and
-- row-level security apply. Every read of a member's capabilities uses it.
CREATE VIEW member_capabilities WITH (security_invoker = true) AS
SELECT m.restaurant_id, m.user_id, m.role_id, rc.capability
FROM restaurant_memberships m
JOIN role_capabilities rc ON rc.role_id = m.role_id
WHERE NOT EXISTS (
  SELECT 1
  FROM role_switches s
  JOIN role_switch_capabilities c ON c.switch_key = s.key
  LEFT JOIN restaurant_role_switches r ON r.restaurant_id = m.restaurant_id AND r.switch_key = s.key
  WHERE s.role_id = m.role_id AND c.capability = rc.capability AND NOT coalesce(r.is_on, s.default_on));

GRANT SELECT, INSERT, UPDATE ON restaurant_role_switches TO app_tenant;
GRANT SELECT ON restaurant_role_switches TO app_platform, app_readonly;
GRANT SELECT ON role_switches, role_switch_capabilities, member_capabilities TO app_tenant, app_platform, app_readonly;

-- +goose Down
DROP VIEW member_capabilities;
DROP TABLE restaurant_role_switches;
DROP TABLE role_switch_capabilities;
DROP TABLE role_switches;
