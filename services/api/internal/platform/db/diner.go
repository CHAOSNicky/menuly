package db

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// InDinerTx runs a diner's request: the restaurant transaction of
// InTenantTx, then SET LOCAL ROLE app_diner, so the database limits the
// request to that restaurant's ordering tables and menu. The role ends with
// the transaction, so a pooled connection never keeps it.
func InDinerTx(ctx context.Context, pool Beginner, restaurantID uuid.UUID, fn func(pgx.Tx) error) error {
	if restaurantID == uuid.Nil {
		return ErrNoRestaurant
	}
	return InTenantTx(ctx, pool, Scope{RestaurantID: restaurantID}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL ROLE app_diner`); err != nil {
			return fmt.Errorf("switch to the diner role: %w", err)
		}
		return fn(tx)
	})
}
