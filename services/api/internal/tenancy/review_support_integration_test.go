package tenancy_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
)

// TestReviewSupport: the lookups the review requests of the content module need
// (T8): the people a sent request is emailed to, who may be an assignee, names
// for the queue. Each reads through the caller's transaction.
func TestReviewSupport(t *testing.T) {
	e := newMemberEnv(t)
	owner, _, _ := e.restaurantUser(restA, "owner")
	manager, _, _ := e.restaurantUser(restA, "manager")
	e.restaurantUser(restA, "staff")
	removed := e.user("restaurant")
	e.member(removed, restA, "manager", "removed")
	invited := e.user("restaurant")
	e.member(invited, restA, "manager", "invited")
	otherManager, _, _ := e.restaurantUser(restB, "manager")
	disabledManager, _, _ := e.restaurantUser(restA, "manager")
	e.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, disabledManager)
	admin, support, photographer := e.user("internal"), e.user("internal"), e.user("internal")
	for user, role := range map[uuid.UUID]string{admin: "menuly_admin", support: "support", photographer: "photographer"} {
		e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, user, e.roles[role])
	}
	e.exec(`UPDATE users SET status = 'active', full_name = 'Asha Admin' WHERE id = $1`, admin)
	e.exec(`UPDATE users SET status = 'active' WHERE id = ANY($1)`, []uuid.UUID{support, photographer})
	disabled := e.user("internal")
	e.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, disabled)
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, disabled, e.roles["menuly_admin"])

	in := func(fn func(ctx context.Context, tx pgx.Tx) error) {
		t.Helper()
		ctx := context.Background()
		if err := db.InTenantTx(ctx, e.d.Pools.Tenant, db.Scope{RestaurantID: restA, UserID: admin, InternalAccess: db.InternalAccessAll}, func(tx pgx.Tx) error { return fn(ctx, tx) }); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("active approvers", func(t *testing.T) {
		in(func(ctx context.Context, tx pgx.Tx) error {
			got, err := tenancy.ActiveApprovers(ctx, tx, restA)
			want := []uuid.UUID{owner, manager}
			slices.SortFunc(want, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("ActiveApprovers = %v, %v; want the Owner and the active Manager %v (not Staff, a removed or invited Manager, a disabled account %v, or another restaurant's %v)", got, err, want, disabledManager, otherManager)
			}
			return nil
		})
	})

	t.Run("holder of a capability", func(t *testing.T) {
		in(func(ctx context.Context, tx pgx.Tx) error {
			for name, c := range map[string]struct {
				user uuid.UUID
				want bool
			}{"Menuly Admin": {admin, true}, "Support": {support, false}, "Photographer": {photographer, false}, "disabled admin": {disabled, false}, "restaurant user": {owner, false}} {
				got, err := tenancy.HoldsInternalCapability(ctx, tx, c.user, authz.ContentReview)
				if err != nil || got != c.want {
					t.Errorf("%s: HoldsInternalCapability(content.review) = %v, %v; want %v", name, got, err, c.want)
				}
			}
			list, err := tenancy.InternalHolders(ctx, tx, authz.ContentReview)
			if err != nil || len(list) != 1 || list[0].ID != admin || list[0].FullName != "Asha Admin" {
				t.Errorf("InternalHolders = %v, %v; want only the active Menuly Admin", list, err)
			}
			return nil
		})
	})

	t.Run("names", func(t *testing.T) {
		in(func(ctx context.Context, tx pgx.Tx) error {
			got, err := tenancy.InternalNames(ctx, tx, []uuid.UUID{admin, owner, uuid.New()})
			if err != nil || len(got) != 1 || got[admin] != "Asha Admin" {
				t.Errorf("InternalNames = %v, %v; want the internal user only", got, err)
			}
			names, err := tenancy.RestaurantNames(ctx, tx, []uuid.UUID{restA, restB, uuid.New()})
			if err != nil || names[restA] != "Test alpha" || names[restB] != "Test bravo" || len(names) != 2 {
				t.Errorf("RestaurantNames = %v, %v", names, err)
			}
			return nil
		})
	})

	t.Run("internal access mode", func(t *testing.T) {
		in(func(ctx context.Context, tx pgx.Tx) error {
			mode, err := tenancy.InternalAccessMode(ctx, tx)
			if err != nil || (mode != db.InternalAccessAll && mode != db.InternalAccessAssigned) {
				t.Errorf("InternalAccessMode = %q, %v", mode, err)
			}
			return nil
		})
	})
}
