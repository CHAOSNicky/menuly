// Package db holds the database roles, the connection pools and the
// transaction helpers (doc 05 §2, doc 03 §4).
package db

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5"
)

//go:embed roles.sql
var rolesSQL string

// rolesLockKey names the advisory lock that serialises EnsureRoles. Roles are
// cluster-wide, so the lock lives in the maintenance database "postgres", not
// in the target database (advisory locks are per database).
const rolesLockKey = "menuly_roles"

// EnsureRoles creates or updates the application roles and the per-database
// settings, in one transaction. admin is a superuser connection to database.
// A non-empty password is set on the login roles (local and CI only).
// It is safe to run repeatedly and concurrently.
func EnsureRoles(ctx context.Context, admin *pgx.Conn, database, password string) error {
	lockCfg := admin.Config().Copy()
	lockCfg.Database = "postgres"
	lockConn, err := pgx.ConnectConfig(ctx, lockCfg)
	if err != nil {
		return fmt.Errorf("connect for the roles lock: %w", err)
	}
	defer func() { _ = lockConn.Close(context.WithoutCancel(ctx)) }()
	lockTx, err := lockConn.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = lockTx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := lockTx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, rolesLockKey); err != nil {
		return fmt.Errorf("take the roles lock: %w", err)
	}

	tx, err := admin.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	// roles.sql has several statements: the simple protocol runs them in the
	// transaction opened above.
	if _, err := tx.Conn().PgConn().Exec(ctx, rolesSQL).ReadAll(); err != nil {
		return fmt.Errorf("roles.sql: %w", err)
	}
	perDatabase := []string{
		fmt.Sprintf("ALTER DATABASE %s OWNER TO app_migrator", pgx.Identifier{database}.Sanitize()),
		"REVOKE CREATE ON SCHEMA public FROM PUBLIC",
		// Objects that exist already are not moved by ALTER DATABASE ... OWNER.
		// goose's table (created by a T2 database's login) must belong to the
		// migrator, or `migrate up` as app_migrator cannot write to it.
		"ALTER TABLE IF EXISTS public.goose_db_version OWNER TO app_migrator",
	}
	for _, stmt := range perDatabase {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("%s: %w", stmt, err)
		}
	}
	if password != "" {
		for _, role := range []string{"app_migrator", "app_tenant", "app_platform", "app_public"} {
			var stmt string
			if err := tx.QueryRow(ctx, `SELECT format('ALTER ROLE %I PASSWORD %L', $1::text, $2::text)`, role, password).Scan(&stmt); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, stmt); err != nil {
				return fmt.Errorf("set password of %s: %w", role, err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return lockTx.Commit(ctx)
}
