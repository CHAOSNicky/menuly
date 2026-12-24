package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
)

// Sizes are the maximum connections per pool. A zero size leaves the pool
// unopened (nil): the API opens Tenant and Public, the worker only Platform.
type Sizes struct{ Tenant, Platform, Public int }

// Pools holds one pool per database role (doc 05 §2).
type Pools struct {
	Tenant   *pgxpool.Pool // app_tenant: subject to RLS
	Platform *pgxpool.Pool // app_platform: BYPASSRLS; internal repositories only
	Public   *pgxpool.Pool // app_public: column-level SELECT
}

// Open creates the pools. It does not connect: readiness checks report an
// unreachable database.
func Open(ctx context.Context, cfg config.Config, sizes Sizes) (*Pools, error) {
	p := &Pools{}
	var err error
	open := func(role config.Role, size int) (*pgxpool.Pool, error) {
		if size <= 0 {
			return nil, nil
		}
		url, err := cfg.DatabaseURLFor(role)
		if err != nil {
			return nil, err
		}
		pc, err := pgxpool.ParseConfig(url)
		if err != nil {
			// The pgx error can echo the URL; never wrap it.
			return nil, fmt.Errorf("database URL for %s is invalid", role)
		}
		pc.MaxConns = int32(size) //nolint:gosec // G115: pool sizes are small constants.
		pc.ConnConfig.RuntimeParams["application_name"] = "menuly-" + string(role)
		return pgxpool.NewWithConfig(ctx, pc)
	}
	if p.Tenant, err = open(config.RoleTenant, sizes.Tenant); err != nil {
		return nil, err
	}
	if p.Platform, err = open(config.RolePlatform, sizes.Platform); err != nil {
		p.Close()
		return nil, err
	}
	if p.Public, err = open(config.RolePublic, sizes.Public); err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}

// Close closes every open pool.
func (p *Pools) Close() {
	for _, pool := range []*pgxpool.Pool{p.Tenant, p.Platform, p.Public} {
		if pool != nil {
			pool.Close()
		}
	}
}

// Internal access modes (D-08), the values of app.internal_access.
const (
	InternalAccessAll      = "all_restaurants"
	InternalAccessAssigned = "assigned_restaurants"
)

// Scope names who a transaction acts for: the restaurant (app.restaurant_id),
// the user (app.user_id) and, for an internal user who may reach
// restaurants, the internal access mode (app.internal_access). A zero field
// leaves its setting unset, so the policies keyed on it see nothing.
type Scope struct {
	RestaurantID, UserID uuid.UUID
	InternalAccess       string
}

// ErrEmptyScope is returned when a tenant transaction names neither a
// restaurant nor a user, or an internal access mode without a user or with an
// unknown value.
var ErrEmptyScope = errors.New("db: tenant transaction needs a restaurant or a user")

// ErrNoRestaurant is returned by InRestaurantTx for a scope without a
// restaurant.
var ErrNoRestaurant = errors.New("db: restaurant transaction needs a restaurant")

// Beginner is the part of a pool that InTx needs.
type Beginner interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}

// InTx runs fn in a transaction: commit when fn returns nil, otherwise
// rollback. A panic in fn also rolls back.
func InTx(ctx context.Context, pool Beginner, fn func(pgx.Tx) error) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }() // no-op after Commit
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// InTenantTx is InTx with the scope's settings set for the transaction only
// (set_config(…, true) is SET LOCAL), so a pooled connection never carries a
// restaurant or a user into its next transaction. Only the non-zero fields
// are set. It rejects a scope with neither a restaurant nor a user.
func InTenantTx(ctx context.Context, pool Beginner, scope Scope, fn func(pgx.Tx) error) error {
	if scope.RestaurantID == uuid.Nil && scope.UserID == uuid.Nil {
		return ErrEmptyScope
	}
	switch scope.InternalAccess {
	case "":
	case InternalAccessAll, InternalAccessAssigned:
		if scope.UserID == uuid.Nil {
			return ErrEmptyScope
		}
	default:
		return ErrEmptyScope
	}
	return InTx(ctx, pool, func(tx pgx.Tx) error {
		for _, set := range []struct{ name, value string }{
			{"app.restaurant_id", uuidOrEmpty(scope.RestaurantID)},
			{"app.user_id", uuidOrEmpty(scope.UserID)},
			{"app.internal_access", scope.InternalAccess},
		} {
			if set.value == "" {
				continue
			}
			if _, err := tx.Exec(ctx, `SELECT set_config($1, $2, true)`, set.name, set.value); err != nil {
				return fmt.Errorf("set %s: %w", set.name, err)
			}
		}
		return fn(tx)
	})
}

// InRestaurantTx is InTenantTx for a store that reads or writes a
// restaurant's data: the scope must name the restaurant, otherwise it returns
// ErrNoRestaurant and fn is not called. RLS would fail closed on a missing
// restaurant; this makes the mistake loud (t7-4).
func InRestaurantTx(ctx context.Context, pool Beginner, scope Scope, fn func(pgx.Tx) error) error {
	if scope.RestaurantID == uuid.Nil {
		return ErrNoRestaurant
	}
	return InTenantTx(ctx, pool, scope, fn)
}

// InRestaurantSnapshotTx is InRestaurantTx that reads one moment of the
// database: REPEATABLE READ and read only, so several queries agree.
func InRestaurantSnapshotTx(ctx context.Context, pool Beginner, scope Scope, fn func(pgx.Tx) error) error {
	return InRestaurantTx(ctx, snapshot{pool}, scope, fn)
}

// snapshot begins every transaction of its pool as a read-only snapshot.
type snapshot struct{ Beginner }

func (s snapshot) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return s.Beginner.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
}

// InVocabularyTx is InTx for a change to the platform vocabulary by user: it
// sets app.user_id and app.vocabulary_write for the transaction only. No
// restaurant and no internal access is set, so the transaction sees no
// restaurant's data.
func InVocabularyTx(ctx context.Context, pool Beginner, user uuid.UUID, fn func(pgx.Tx) error) error {
	if user == uuid.Nil {
		return ErrEmptyScope
	}
	return InTenantTx(ctx, pool, Scope{UserID: user}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.vocabulary_write', 'on', true)`); err != nil {
			return fmt.Errorf("set app.vocabulary_write: %w", err)
		}
		return fn(tx)
	})
}

func uuidOrEmpty(id uuid.UUID) string {
	if id == uuid.Nil {
		return ""
	}
	return id.String()
}

// Ping checks every open pool.
func (p *Pools) Ping(ctx context.Context) error {
	for name, pool := range map[string]*pgxpool.Pool{"tenant": p.Tenant, "platform": p.Platform, "public": p.Public} {
		if pool == nil {
			continue
		}
		if err := pool.Ping(ctx); err != nil {
			return fmt.Errorf("%s pool: %w", name, err)
		}
	}
	return nil
}
