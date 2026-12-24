// Package orderingstate answers the one question other modules ask about a
// restaurant's ordering: is it on? It is apart from package ordering so that
// tenancy, which ordering imports, can ask it.
package orderingstate

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// IsOn reports whether ordering is on for rid, in the caller's transaction of
// that restaurant. No settings row means off.
func IsOn(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (bool, error) {
	var on bool
	err := tx.QueryRow(ctx, `SELECT ordering_on FROM ordering_settings WHERE restaurant_id = $1`, rid).Scan(&on)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load ordering state: %w", err)
	}
	return on, nil
}
