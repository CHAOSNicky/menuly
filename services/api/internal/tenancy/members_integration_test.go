package tenancy_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
)

// TestConcurrentOwnerChangesKeepOneOwner runs 20 requests at once on one
// restaurant: ownership transfers, and demotions and removals aimed at the
// membership that is the Owner when the test starts. However they interleave,
// the restaurant ends with exactly one active Owner whose flag and role
// agree, and the Owner's membership is never the target of a change that
// succeeds while it is the Owner: a demotion or removal of the original Owner
// succeeds only after a transfer made them a Manager.
func TestConcurrentOwnerChangesKeepOneOwner(t *testing.T) {
	e := newMemberEnv(t)
	_, ownerM, _ := e.restaurantUser(restA, "owner")
	var cands []uuid.UUID
	for i := 0; i < 4; i++ {
		u, _, _ := e.restaurantUser(restA, "manager")
		cands = append(cands, u)
	}
	actor, _, _ := e.restaurantUser(restA, "manager")
	members := &tenancy.Members{Pool: e.d.Pools.Tenant}
	ctx := audit.WithSource(context.Background(), "admin")

	var wg sync.WaitGroup
	type result struct {
		transfer bool
		err      error
	}
	results := make(chan result, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch i % 4 {
			case 0, 1: // a transfer, with the Owner's version as read now
				var v int32
				err := e.d.Pools.Platform.QueryRow(ctx,
					`SELECT version FROM restaurant_memberships WHERE restaurant_id = $1 AND is_owner AND status = 'active'`, restA).Scan(&v)
				if err != nil {
					results <- result{true, err}
					return
				}
				results <- result{true, members.TransferOwnership(ctx, restA, actor, tenancy.TransferInput{
					NewOwnerUserID: cands[i%len(cands)], Evidence: "Agreed by phone", Version: v})}
			case 2: // a demotion of the original Owner
				results <- result{false, members.ChangeRole(ctx, restA, actor, ownerM, "staff", 1)}
			case 3: // a removal of the original Owner
				results <- result{false, members.Remove(ctx, restA, actor, ownerM)}
			}
		}()
	}
	wg.Wait()
	close(results)
	transfers := 0
	for r := range results {
		var ae *apperr.Error
		switch {
		case r.err == nil && r.transfer:
			transfers++
		case r.err == nil: // the original Owner was a Manager by then
		case errors.As(r.err, &ae): // owner_protected, version_conflict, already_owner, not_active_member
		default:
			t.Errorf("unexpected error: %v", r.err)
		}
	}
	if n := e.activeOwners(restA); n != 1 {
		t.Fatalf("active owners: %d, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM restaurant_memberships m JOIN roles ro ON ro.id = m.role_id
		WHERE m.restaurant_id = $1 AND (m.is_owner) <> (ro.key = 'owner')`, restA); n != 0 {
		t.Fatalf("%d memberships whose Owner flag and role disagree", n)
	}
	if ev := e.events("membership.ownership_transferred", restA); len(ev) != transfers {
		t.Errorf("%d transfer events for %d transfers", len(ev), transfers)
	}
	// The original Owner kept their role unless a transfer moved the Owner on.
	if role, _, _, _ := e.membership(ownerM); transfers == 0 && role != "owner" {
		t.Errorf("no transfer succeeded, yet the original Owner is %s", role)
	}
}

// TestChangeRoleAndRemoveRefuseTheOwnerAtTheService: the protection holds in
// the service, not only in the route's capability.
func TestChangeRoleAndRemoveRefuseTheOwnerAtTheService(t *testing.T) {
	e := newMemberEnv(t)
	_, ownerM, _ := e.restaurantUser(restA, "owner")
	actor, _, _ := e.restaurantUser(restA, "manager")
	members := &tenancy.Members{Pool: e.d.Pools.Tenant}
	ctx := context.Background()
	for name, err := range map[string]error{
		"ChangeRole to manager": members.ChangeRole(ctx, restA, actor, ownerM, "manager", 1),
		"ChangeRole to owner":   members.ChangeRole(ctx, restA, actor, ownerM, "owner", 1),
		"Remove":                members.Remove(ctx, restA, actor, ownerM),
	} {
		var ae *apperr.Error
		if name == "ChangeRole to owner" {
			if !errors.Is(err, tenancy.ErrInvalidRole) {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if !errors.As(err, &ae) || ae.Code != "owner_protected" {
			t.Errorf("%s: %v, want owner_protected", name, err)
		}
	}
}
