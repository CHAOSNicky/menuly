package tenancy

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy/store"
)

var (
	errSwitchNotFound = apperr.New(apperr.NotFound, "not_found", "No such switch.")
	errSwitchVersion  = apperr.New(apperr.Conflict, "version_conflict", "The switch changed since it was read; reload and try again.")
)

// Switches reads and sets a restaurant's role switches (D-115). What a switch
// removes is applied by the view member_capabilities on every request, so a
// change takes effect with the next one, without a new login.
type Switches struct {
	Pool *pgxpool.Pool    // app_tenant
	Now  func() time.Time // nil: time.Now
}

// SwitchState is one switch as the screens show it.
type SwitchState struct {
	Key       string
	Role      string
	IsOn      bool
	Available bool
}

func switchState(s authz.Switch, on bool) SwitchState {
	return SwitchState{Key: s.Key, Role: s.Role, IsOn: on, Available: s.Available}
}

// List returns every switch with the restaurant's setting or its default.
func (s *Switches) List(ctx context.Context, rid, actor uuid.UUID) ([]SwitchState, error) {
	var out []SwitchState
	err := db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		stored, err := storedSwitches(ctx, store.New(tx), rid)
		if err != nil {
			return err
		}
		for _, sw := range authz.Switches {
			on, ok := stored[sw.Key]
			if !ok {
				on = sw.DefaultOn
			}
			out = append(out, switchState(sw, on))
		}
		return nil
	})
	return out, err
}

// Set turns a switch on or off. from is the setting the caller saw: another
// setting means somebody else changed it, and nothing happens
// (version_conflict). Setting what is already set records nothing.
func (s *Switches) Set(ctx context.Context, rid, actor uuid.UUID, key string, from, to bool) (SwitchState, error) {
	i := slices.IndexFunc(authz.Switches, func(sw authz.Switch) bool { return sw.Key == key })
	if i < 0 {
		return SwitchState{}, errSwitchNotFound
	}
	sw := authz.Switches[i]
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	err := db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.LockRestaurant(ctx, rid); err != nil {
			return fmt.Errorf("lock restaurant: %w", err)
		}
		stored, err := storedSwitches(ctx, q, rid)
		if err != nil {
			return err
		}
		current, ok := stored[key]
		if !ok {
			current = sw.DefaultOn
		}
		if current != from {
			return errSwitchVersion
		}
		if current == to {
			return nil
		}
		if err := q.SetRoleSwitch(ctx, store.SetRoleSwitchParams{
			RestaurantID: rid, SwitchKey: key, IsOn: to, ChangedBy: actor, ChangedAt: ts(now()),
		}); err != nil {
			return fmt.Errorf("set role switch: %w", err)
		}
		_, err = audit.Record(ctx, tx, audit.Event{
			Name: "restaurant.role_switch_changed", RestaurantID: rid, TargetType: "restaurant", TargetID: rid,
			Payload: map[string]any{"switch_key": key, "from": from, "to": to},
		})
		return err
	})
	if err != nil {
		return SwitchState{}, err
	}
	return switchState(sw, to), nil
}

func storedSwitches(ctx context.Context, q *store.Queries, rid uuid.UUID) (map[string]bool, error) {
	rows, err := q.RoleSwitchSettings(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("load role switches: %w", err)
	}
	out := make(map[string]bool, len(rows))
	for _, r := range rows {
		out[r.SwitchKey] = r.IsOn
	}
	return out, nil
}
