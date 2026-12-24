package tenancy

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy/store"
)

// counterRole is the role whose members can be given Counter access (D-176).
// The role is data: the key selects the rows, it is never a permission check.
const counterRole = "staff"

var (
	errNotStaff       = apperr.New(apperr.Conflict, "not_staff", "Only Staff can be given Counter access.")
	errCounterVersion = apperr.New(apperr.Conflict, "version_conflict", "It changed since it was read; reload and try again.")
)

// CounterAccess is one Staff member and whether they hold Counter access.
type CounterAccess struct {
	ID   uuid.UUID // the membership
	IsOn bool
}

// CounterAccessList lists the restaurant's Staff with their Counter access.
func (m *Members) CounterAccessList(ctx context.Context, rid, actor uuid.UUID) ([]CounterAccess, error) {
	var out []CounterAccess
	err := db.InRestaurantTx(ctx, m.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		rows, err := store.New(tx).StaffForCounterAccess(ctx, store.StaffForCounterAccessParams{RoleKey: counterRole, RestaurantID: rid})
		if err != nil {
			return fmt.Errorf("list staff: %w", err)
		}
		out = make([]CounterAccess, 0, len(rows))
		for _, r := range rows {
			out = append(out, CounterAccess{ID: r.ID, IsOn: r.CounterAccess})
		}
		return nil
	})
	return out, err
}

// SetCounterAccess gives or takes Counter access. from is what the caller saw.
func (m *Members) SetCounterAccess(ctx context.Context, rid, actor, membershipID uuid.UUID, from, to bool) (CounterAccess, error) {
	err := db.InRestaurantTx(ctx, m.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockRestaurantMembers(ctx, rid); err != nil {
			return fmt.Errorf("lock members: %w", err)
		}
		cur, err := q.CounterAccessForUpdate(ctx, store.CounterAccessForUpdateParams{RestaurantID: rid, ID: membershipID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errMemberNotFound
		}
		if err != nil {
			return fmt.Errorf("lock member: %w", err)
		}
		if cur.RoleKey != counterRole {
			return errNotStaff
		}
		if cur.CounterAccess != from {
			return errCounterVersion
		}
		if from == to {
			return nil
		}
		if err := q.SetCounterAccess(ctx, store.SetCounterAccessParams{
			RestaurantID: rid, ID: membershipID, IsOn: to, Actor: actor, At: ts(m.now()),
		}); err != nil {
			return fmt.Errorf("set counter access: %w", err)
		}
		_, err = audit.Record(audit.WithActor(ctx, actorOf(ctx, actor)), tx, audit.Event{
			Name: "member.counter_access_changed", RestaurantID: rid, TargetType: "membership", TargetID: membershipID,
			Payload: map[string]any{"membership_id": membershipID.String(), "from": from, "to": to},
		})
		return err
	})
	if err != nil {
		return CounterAccess{}, err
	}
	return CounterAccess{ID: membershipID, IsOn: to}, nil
}
