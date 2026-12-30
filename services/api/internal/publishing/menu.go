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

// State is where the live menu of the restaurant stands, in the words of
// CurrentOf: diners see a Save only of a live one.
func State(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (string, error) {
	row, err := store.New(tx).MenuStanding(ctx, rid)
	if err != nil {
		return "", fmt.Errorf("load the live menu: %w", err)
	}
	return stateOf(row), nil
}
