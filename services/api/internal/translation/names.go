package translation

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/translation/store"
)

// DishName is a translated name of a dish on the menu.
type DishName struct {
	ItemID uuid.UUID
	Name   string
}

// DishNames returns the Kannada, Hindi and Tamil names of the restaurant's
// dishes, in the caller's transaction.
func DishNames(ctx context.Context, tx pgx.Tx, rid uuid.UUID) ([]DishName, error) {
	rows, err := store.New(tx).DishTranslationNames(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("read the translated dish names: %w", err)
	}
	out := make([]DishName, len(rows))
	for i, r := range rows {
		out[i] = DishName{ItemID: r.ItemID, Name: r.Name.String}
	}
	return out, nil
}
