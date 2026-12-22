package tenancy

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy/store"
)

// ActiveApprover reports whether user uid has an active account and an active
// membership of restaurant rid whose role holds content.approve: an Owner or a Manager.
// Evidence of an agreement outside the app and an external approval name such
// a user (D-11, D-12, D-108). It reads through the caller's transaction, so the
// caller's restaurant scope and RLS apply; a user who is not a member, an
// internal user or a removed member is not an approver.
func ActiveApprover(ctx context.Context, tx pgx.Tx, rid, uid uuid.UUID) (bool, error) {
	return ActiveMemberWith(ctx, tx, rid, uid, authz.ContentApprove)
}

// ActiveMemberWith is ActiveApprover for another approval capability: whether
// the role of the active member holds c.
func ActiveMemberWith(ctx context.Context, tx pgx.Tx, rid, uid uuid.UUID, c authz.Capability) (bool, error) {
	ok, err := store.New(tx).ActiveApprover(ctx, store.ActiveApproverParams{RestaurantID: rid, UserID: uid, Capability: string(c)})
	if err != nil {
		return false, fmt.Errorf("check approver: %w", err)
	}
	return ok, nil
}

// ActiveApprovers lists the users with an active account and an active
// membership of restaurant rid
// whose role holds content.approve, in ID order: the Owner and every active
// Manager, who are emailed when a review request is sent (D-35).
func ActiveApprovers(ctx context.Context, tx pgx.Tx, rid uuid.UUID) ([]uuid.UUID, error) {
	got, err := store.New(tx).ActiveApprovers(ctx, store.ActiveApproversParams{RestaurantID: rid, Capability: string(authz.ContentApprove)})
	if err != nil {
		return nil, fmt.Errorf("list approvers: %w", err)
	}
	return got, nil
}
