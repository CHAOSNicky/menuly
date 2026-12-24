package migrations

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
)

// SyncSystemRoles makes the system roles in roles and role_capabilities match
// authz.SystemRoles (D-41, D-41a), and the role switches match authz.Switches
// (D-115). It is idempotent and runs inside tx, as
// app_migrator, after the goose migrations: `menuly migrate up` does.
//
//   - A role is matched by key and keeps its id (memberships and internal role
//     assignments reference it); a new key gets a UUIDv7. A role is never
//     deleted.
//   - Only the capabilities of system roles are replaced: rows not in code are
//     deleted, missing rows inserted, rows already right left alone.
//   - A capability rename keeps the old name for one release (see the registry),
//     because the sync deletes stored capabilities that code no longer lists.
//   - A role with is_system = false is never touched. A custom role that
//     already uses a system key stops the sync with an error.
func SyncSystemRoles(ctx context.Context, tx pgx.Tx) error {
	for _, r := range authz.SystemRoles {
		var id string
		err := tx.QueryRow(ctx, `
INSERT INTO roles (id, key, scope, is_system, name) VALUES ($1, $2, $3, true, $4)
ON CONFLICT (key) DO UPDATE SET scope = EXCLUDED.scope, name = EXCLUDED.name
  WHERE roles.is_system
RETURNING id`, ids.New(), r.Key, r.Scope, r.Name).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("sync system roles: role key %q is used by a custom role", r.Key)
		}
		if err != nil {
			return fmt.Errorf("sync system role %q: %w", r.Key, err)
		}

		caps := make([]string, len(r.Capabilities))
		for i, c := range r.Capabilities {
			caps[i] = string(c)
		}
		if _, err := tx.Exec(ctx,
			`DELETE FROM role_capabilities WHERE role_id = $1 AND capability <> ALL ($2::text[])`, id, caps); err != nil {
			return fmt.Errorf("sync capabilities of %q: %w", r.Key, err)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO role_capabilities (role_id, capability)
SELECT $1, unnest($2::text[]) ON CONFLICT DO NOTHING`, id, caps); err != nil {
			return fmt.Errorf("sync capabilities of %q: %w", r.Key, err)
		}
	}
	if err := syncSwitches(ctx, tx); err != nil {
		return err
	}
	return syncCounter(ctx, tx)
}

// syncCounter stores authz.CounterCapabilities, for the view
// member_capabilities.
func syncCounter(ctx context.Context, tx pgx.Tx) error {
	caps := make([]string, len(authz.CounterCapabilities))
	for i, c := range authz.CounterCapabilities {
		caps[i] = string(c)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM counter_capabilities WHERE capability <> ALL ($1::text[])`, caps); err != nil {
		return fmt.Errorf("sync Counter access: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO counter_capabilities (capability) SELECT unnest($1::text[]) ON CONFLICT DO NOTHING`, caps); err != nil {
		return fmt.Errorf("sync Counter access: %w", err)
	}
	return nil
}

// syncSwitches stores authz.Switches and their capabilities, for the view
// member_capabilities. A restaurant's own settings are not touched.
func syncSwitches(ctx context.Context, tx pgx.Tx) error {
	keys := make([]string, len(authz.Switches))
	for i, s := range authz.Switches {
		keys[i] = s.Key
		caps := make([]string, len(s.Capabilities))
		for j, c := range s.Capabilities {
			caps[j] = string(c)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO role_switches (key, role_id, default_on) SELECT $1, id, $3 FROM roles WHERE key = $2 AND is_system
ON CONFLICT (key) DO UPDATE SET role_id = EXCLUDED.role_id, default_on = EXCLUDED.default_on`, s.Key, s.Role, s.DefaultOn); err != nil {
			return fmt.Errorf("sync role switch %q: %w", s.Key, err)
		}
		if _, err := tx.Exec(ctx,
			`DELETE FROM role_switch_capabilities WHERE switch_key = $1 AND capability <> ALL ($2::text[])`, s.Key, caps); err != nil {
			return fmt.Errorf("sync capabilities of switch %q: %w", s.Key, err)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO role_switch_capabilities (switch_key, capability)
SELECT $1, unnest($2::text[]) ON CONFLICT DO NOTHING`, s.Key, caps); err != nil {
			return fmt.Errorf("sync capabilities of switch %q: %w", s.Key, err)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM role_switches WHERE key <> ALL ($1::text[])`, keys); err != nil {
		return fmt.Errorf("sync role switches: %w", err)
	}
	return nil
}
