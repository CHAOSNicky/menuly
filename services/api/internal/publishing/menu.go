package publishing

// What the writers of the menu read about its live versions.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/publishing/store"
)

// Published reports whether the newest version holds the dish.
func Published(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID) (bool, error) {
	ok, err := store.New(tx).ItemInNewestVersion(ctx, store.ItemInNewestVersionParams{RestaurantID: rid, ItemID: item})
	if err != nil {
		return false, fmt.Errorf("look for the dish in the newest version: %w", err)
	}
	return ok, nil
}

// Live reports whether diners see a menu of the restaurant, so that a Save
// reaches them.
func Live(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (bool, error) {
	ok, err := store.New(tx).MenuIsLive(ctx, rid)
	if err != nil {
		return false, fmt.Errorf("look for the live menu: %w", err)
	}
	return ok, nil
}
