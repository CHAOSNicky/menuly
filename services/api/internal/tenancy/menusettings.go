package tenancy

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/ordering/orderingstate"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy/store"
)

// Settings are a restaurant's menu settings (doc 05 §3.2): how prices show
// tax, what an unavailable item does by default and whether search engines may
// list the menu (D-34). Version is the restaurant's, which guards them all.
type Settings struct {
	TaxDisplay         string // inclusive | exclusive | not_specified
	UnavailableDefault string // hide | show_as_unavailable
	SearchIndexable    bool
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
	return Settings{TaxDisplay: row.TaxDisplay, UnavailableDefault: row.UnavailableDefault,
		SearchIndexable: row.SearchIndexable, Version: row.Version}, nil
}

// ErrVersionConflict is returned by the setters below when the restaurant's
// version is not the caller's: another change came first.
var ErrVersionConflict = errRestaurantVersion

var errOrderingOn = apperr.New(apperr.Conflict, "ordering_on",
	"Switch ordering off first: bills need to say whether prices include tax.")

// Values of the two settings (doc 05 §3.2).
var (
	taxDisplays         = []string{"inclusive", "exclusive", "not_specified"}
	unavailableDefaults = []string{"hide", "show_as_unavailable"}
)

// lockSettings loads the settings under a row lock and checks the caller's
// version. On a stale version it returns the current one with
// ErrVersionConflict.
func lockSettings(ctx context.Context, tx pgx.Tx, rid uuid.UUID, version int32) (store.MenuSettingsForUpdateRow, error) {
	cur, err := store.New(tx).MenuSettingsForUpdate(ctx, rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return cur, errRestaurantNotFound
	}
	if err != nil {
		return cur, fmt.Errorf("lock menu settings: %w", err)
	}
	if cur.Version != version {
		return cur, ErrVersionConflict
	}
	return cur, nil
}

// SetTaxDisplay sets how prices show tax (a fast-update field, D-44) in the
// caller's transaction and bumps the restaurant's version. It returns the
// value it replaced and the new version; a value that is already set changes
// nothing (from equals value, the version stays). On ErrVersionConflict the
// returned version is the current one. An unknown value is a field error.
func SetTaxDisplay(ctx context.Context, tx pgx.Tx, rid uuid.UUID, value string, version int32) (from string, newVersion int32, err error) {
	if !slices.Contains(taxDisplays, value) {
		return "", version, apperr.Invalid("validation", map[string]string{"tax_display": "tax_display_invalid"})
	}
	cur, err := lockSettings(ctx, tx, rid, version)
	if err != nil {
		return "", cur.Version, err
	}
	if cur.TaxDisplay == value {
		return value, version, nil
	}
	// A bill says whether prices include tax, so the setting stays while
	// guests can order (D-131, invariant 36). The restaurant row is locked,
	// as it is when ordering is switched on.
	if value == "not_specified" {
		on, err := orderingstate.IsOn(ctx, tx, rid)
		if err != nil {
			return "", version, err
		}
		if on {
			return "", version, errOrderingOn
		}
	}
	if err := store.New(tx).SetTaxDisplay(ctx, store.SetTaxDisplayParams{ID: rid, TaxDisplay: value}); err != nil {
		return "", version, fmt.Errorf("set tax display: %w", err)
	}
	return cur.TaxDisplay, version + 1, nil
}

// SetUnavailableDefault sets what an unavailable item does by default (hide,
// or show as unavailable), as SetTaxDisplay does for the tax display.
func SetUnavailableDefault(ctx context.Context, tx pgx.Tx, rid uuid.UUID, value string, version int32) (from string, newVersion int32, err error) {
	if !slices.Contains(unavailableDefaults, value) {
		return "", version, apperr.Invalid("validation", map[string]string{"unavailable_default": "unavailable_default_invalid"})
	}
	cur, err := lockSettings(ctx, tx, rid, version)
	if err != nil {
		return "", cur.Version, err
	}
	if cur.UnavailableDefault == value {
		return value, version, nil
	}
	if err := store.New(tx).SetUnavailableDefault(ctx, store.SetUnavailableDefaultParams{ID: rid, UnavailableDefault: value}); err != nil {
		return "", version, fmt.Errorf("set unavailable default: %w", err)
	}
	return cur.UnavailableDefault, version + 1, nil
}

// SetSearchIndexing sets whether search engines may list the menu (D-34), as
// SetTaxDisplay does for the tax display.
func SetSearchIndexing(ctx context.Context, tx pgx.Tx, rid uuid.UUID, value bool, version int32) (from bool, newVersion int32, err error) {
	cur, err := lockSettings(ctx, tx, rid, version)
	if err != nil {
		return false, cur.Version, err
	}
	if cur.SearchIndexable == value {
		return value, version, nil
	}
	if err := store.New(tx).SetSearchIndexable(ctx, store.SetSearchIndexableParams{ID: rid, SearchIndexable: value}); err != nil {
		return false, version, fmt.Errorf("set search indexing: %w", err)
	}
	return cur.SearchIndexable, version + 1, nil
}
