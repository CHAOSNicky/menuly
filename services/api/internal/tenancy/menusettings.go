package tenancy

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/tenancy/store"
)

// Settings are a restaurant's two menu settings (doc 05 §3.2): how prices
// show tax and what an unavailable item does by default. Version is the
// restaurant's, which guards both.
type Settings struct {
	TaxDisplay         string // inclusive | exclusive | not_specified
	UnavailableDefault string // hide | show_as_unavailable
	Version            int32
}

// MenuSettings reads the settings of restaurant rid in the caller's
// transaction, which the catalog opens for that restaurant. The restaurant
// table is the tenancy module's, so the catalog reads it through here
// (doc 03 §5).
func MenuSettings(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (Settings, error) {
	row, err := store.New(tx).GetMenuSettings(ctx, rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return Settings{}, errRestaurantNotFound
	}
	if err != nil {
		return Settings{}, fmt.Errorf("load menu settings: %w", err)
	}
	return Settings{TaxDisplay: row.TaxDisplay, UnavailableDefault: row.UnavailableDefault, Version: row.Version}, nil
}
