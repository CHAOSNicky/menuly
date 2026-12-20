package tenancy_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
)

// TestActiveApprover: only a user with an active membership of the restaurant
// whose role holds content.approve is an approver (design note 14). The
// answer is read through the caller's own transaction, under RLS.
func TestActiveApprover(t *testing.T) {
	e := newMemberEnv(t)
	owner, _, _ := e.restaurantUser(restA, "owner")
	manager, _, _ := e.restaurantUser(restA, "manager")
	staff, _, _ := e.restaurantUser(restA, "staff")
	removed := e.user("restaurant")
	e.member(removed, restA, "manager", "removed")
	invited := e.user("restaurant")
	e.member(invited, restA, "manager", "invited")
	otherRestaurant, _, _ := e.restaurantUser(restB, "manager")
	disabledAccount, _, _ := e.restaurantUser(restA, "manager")
	e.exec(`UPDATE users SET status = 'disabled' WHERE id = $1`, disabledAccount)
	internal := e.user("internal")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, internal, e.roles["menuly_admin"])

	cases := []struct {
		name string
		user uuid.UUID
		want bool
	}{
		{"Owner", owner, true},
		{"Manager", manager, true},
		{"Staff", staff, false},
		{"removed Manager", removed, false},
		{"invited Manager", invited, false},
		{"Manager of another restaurant", otherRestaurant, false},
		{"active Manager with a disabled account", disabledAccount, false},
		{"internal user", internal, false},
		{"unknown user", uuid.New(), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got bool
			err := db.InRestaurantTx(context.Background(), e.d.Pools.Tenant, db.Scope{RestaurantID: restA, UserID: owner}, func(tx pgx.Tx) error {
				var err error
				got, err = tenancy.ActiveApprover(context.Background(), tx, restA, c.user)
				return err
			})
			if err != nil || got != c.want {
				t.Errorf("ActiveApprover = %v, %v; want %v", got, err, c.want)
			}
		})
	}
}
