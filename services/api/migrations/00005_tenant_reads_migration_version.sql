-- The API stops connecting as app_platform (T5). `menuly event release-deployed`
-- runs as app_tenant and reads the applied migration version, so app_tenant
-- gets SELECT on goose's version table. The grant is deliberate: the table
-- holds only the migration numbers, so it exposes nothing else. Nothing else widens.

-- +goose Up
GRANT SELECT ON goose_db_version TO app_tenant;

-- +goose Down
REVOKE SELECT ON goose_db_version FROM app_tenant;
