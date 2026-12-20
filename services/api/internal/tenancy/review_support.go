package tenancy

// Lookups the review requests of the content module need (T8, doc 03 §5: a
// module reads another module's tables through that module). Each one reads
// through the caller's transaction, so its scope and RLS apply.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy/store"
)

// HoldsInternalCapability reports whether user uid is an active internal user
// who holds capability c through one of their roles.
func HoldsInternalCapability(ctx context.Context, tx pgx.Tx, uid uuid.UUID, c authz.Capability) (bool, error) {
	ok, err := store.New(tx).AssigneeEligible(ctx, store.AssigneeEligibleParams{UserID: uid, Capability: string(c)})
	if err != nil {
		return false, fmt.Errorf("check capability holder: %w", err)
	}
	return ok, nil
}

// InternalHolders lists the active internal users who hold capability c, by name.
func InternalHolders(ctx context.Context, tx pgx.Tx, c authz.Capability) ([]Assignee, error) {
	rows, err := store.New(tx).ListAssignees(ctx, string(c))
	if err != nil {
		return nil, fmt.Errorf("list capability holders: %w", err)
	}
	out := make([]Assignee, 0, len(rows))
	for _, r := range rows {
		out = append(out, Assignee{ID: r.ID, FullName: r.FullName})
	}
	return out, nil
}

// InternalNames returns the names of the internal users among ids; any other
// ID is absent from the map.
func InternalNames(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := store.New(tx).InternalNames(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read internal names: %w", err)
	}
	out := make(map[uuid.UUID]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.FullName
	}
	return out, nil
}

// RestaurantNames returns the display names of the restaurants among ids that
// the transaction sees.
func RestaurantNames(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := store.New(tx).RestaurantNames(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read restaurant names: %w", err)
	}
	out := make(map[uuid.UUID]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.DisplayName
	}
	return out, nil
}

// InternalAccessMode is the platform setting that says which restaurants an
// internal user sees (D-08): db.InternalAccessAll or db.InternalAccessAssigned.
func InternalAccessMode(ctx context.Context, tx pgx.Tx) (string, error) {
	mode, err := store.New(tx).InternalAccessMode(ctx)
	if err != nil {
		return "", fmt.Errorf("load internal access mode: %w", err)
	}
	return mode, nil
}
