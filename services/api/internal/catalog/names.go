package catalog

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/catalog/store"
)

// DishName is one name of a dish on the menu.
type DishName struct {
	ItemID uuid.UUID
	Name   string
}

// DishNames returns the English names of the restaurant's dishes, drafts
// included, in the caller's transaction.
func DishNames(ctx context.Context, tx pgx.Tx, rid uuid.UUID) ([]DishName, error) {
	rows, err := store.New(tx).DishNames(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("read the dish names: %w", err)
	}
	out := make([]DishName, len(rows))
	for i, r := range rows {
		out[i] = DishName{ItemID: r.ItemID, Name: r.NameEn}
	}
	return out, nil
}
