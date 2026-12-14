-- Migrations run as app_migrator, which owns the tables. FORCE ROW LEVEL
-- SECURITY applies the policies to the owner too, so without a policy of its
-- own a backfill in an expand migration (D-75) changes no row and a seed
-- INSERT fails. Every tenant table has this policy; rlscheck requires it.

-- +goose Up
CREATE POLICY migrator_all ON restaurants TO app_migrator USING (true) WITH CHECK (true);
CREATE POLICY migrator_all ON restaurant_slug_history TO app_migrator USING (true) WITH CHECK (true);
CREATE POLICY migrator_all ON audit_logs TO app_migrator USING (true) WITH CHECK (true);

-- +goose Down
DROP POLICY migrator_all ON audit_logs;
DROP POLICY migrator_all ON restaurant_slug_history;
DROP POLICY migrator_all ON restaurants;
