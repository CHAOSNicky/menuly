package ordering

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
)

// Where orders go (D-122).
const (
	RouteStaffFirst = "staff_first"
	RouteKitchen    = "kitchen"
)

// Who may cancel an ordered item (D-126).
const (
	RuleStaff        = "staff"
	RuleManagers     = "managers"
	RuleUntilCooking = "until_cooking"
)

var (
	routesKnown = []string{RouteStaffFirst, RouteKitchen}
	rulesKnown  = []string{RuleStaff, RuleManagers, RuleUntilCooking}
	// The languages of the product (D-139).
	kitchenLocales = []string{"en", "kn", "hi", "ta"}

	errTaxDisplayMissing = apperr.New(apperr.Conflict, "tax_display_missing",
		"Say first whether your prices include tax.")
	errVersion = apperr.New(apperr.Conflict, "version_conflict",
		"Something changed since this was read; reload and try again.")
	errOnboardingEnded = apperr.New(apperr.Conflict, "onboarding_ended",
		"After onboarding only the Owner changes who may cancel.")
)

// Settings are a restaurant's ordering settings.
type Settings struct {
	On         bool
	Route      string
	CancelRule string
	// KitchenLocale is the language of the kitchen screen (D-128).
	KitchenLocale string
}

// SettingsView is Settings with what the screen needs to explain them.
type SettingsView struct {
	Settings
	TaxDisplaySet bool // the menu says whether prices include tax
}

var defaultSettings = Settings{Route: RouteStaffFirst, CancelRule: RuleUntilCooking, KitchenLocale: "en"}

// LoadSettings reads the settings of rid in the caller's transaction, the
// defaults when nothing was ever saved.
func LoadSettings(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (Settings, error) {
	row, err := store.New(tx).GetSettings(ctx, rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultSettings, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("load ordering settings: %w", err)
	}
	return Settings{On: row.OrderingOn, Route: row.OrderRoute, CancelRule: row.CancelRule, KitchenLocale: row.KitchenLocale}, nil
}

func saveSettings(ctx context.Context, q *store.Queries, rid uuid.UUID, v Settings) error {
	if err := q.SaveSettings(ctx, store.SaveSettingsParams{
		RestaurantID: rid, OrderingOn: v.On, OrderRoute: v.Route, CancelRule: v.CancelRule, KitchenLocale: v.KitchenLocale,
	}); err != nil {
		return fmt.Errorf("save ordering settings: %w", err)
	}
	if err := q.EnsureFeed(ctx, rid); err != nil {
		return fmt.Errorf("create the change counter: %w", err)
	}
	return nil
}

func view(ctx context.Context, tx pgx.Tx, rid uuid.UUID, v Settings) (SettingsView, error) {
	menu, err := tenancy.MenuSettings(ctx, tx, rid)
	if err != nil {
		return SettingsView{}, err
	}
	return SettingsView{Settings: v, TaxDisplaySet: menu.TaxDisplay != "not_specified"}, nil
}

// Settings reads the restaurant's ordering settings.
func (s *Service) Settings(ctx context.Context, scope db.Scope) (SettingsView, error) {
	var out SettingsView
	err := s.inRestaurant(ctx, scope, func(tx pgx.Tx, _ *store.Queries) error {
		v, err := LoadSettings(ctx, tx, scope.RestaurantID)
		if err != nil {
			return err
		}
		out, err = view(ctx, tx, scope.RestaurantID, v)
		return err
	})
	return out, err
}

// Ordering is one save of "ordering on" and "where orders go".
type Ordering struct {
	On    bool
	Route string
}

// SetOrdering switches ordering on or off and sets where orders go. from is
// what the form was opened on.
func (s *Service) SetOrdering(ctx context.Context, scope db.Scope, a teamchange.Actor, from, to Ordering) (SettingsView, error) {
	if !slices.Contains(routesKnown, to.Route) {
		return SettingsView{}, apperr.Invalid("validation", map[string]string{"order_route": "order_route_invalid"})
	}
	rid := scope.RestaurantID
	var out SettingsView
	err := s.inRestaurant(ctx, scope, func(tx pgx.Tx, q *store.Queries) error {
		now := s.now()
		pass, err := teamPass(ctx, tx, rid, a, now)
		if err != nil {
			return err
		}
		cur, err := LoadSettings(ctx, tx, rid)
		if err != nil {
			return err
		}
		if cur.On != from.On || cur.Route != from.Route {
			return errVersion
		}
		next := cur
		next.On, next.Route = to.On, to.Route
		out, err = view(ctx, tx, rid, next)
		if err != nil {
			return err
		}
		if next == cur {
			return nil
		}
		if next.On && !cur.On && !out.TaxDisplaySet {
			return errTaxDisplayMissing
		}
		// Switching off drops the orders that still wait for a PIN. The tables are
		// locked first, so no phone sends one meanwhile.
		var tables []store.LockAllTablesRow
		if cur.On && !next.On {
			if tables, err = q.LockAllTables(ctx, rid); err != nil {
				return fmt.Errorf("lock the tables: %w", err)
			}
		}
		if err := saveSettings(ctx, q, rid, next); err != nil {
			return err
		}
		if err := s.dropWaiting(ctx, tx, rid, tables, now); err != nil {
			return err
		}
		event, err := record(ctx, tx, rid, "ordering_settings.changed", "restaurant", rid,
			map[string]any{"ordering_on": next.On, "order_route": next.Route})
		if err != nil {
			return err
		}
		if next.On != cur.On {
			d := teamchange.Detail{Fields: []string{"ordering"}, From: onOff(cur.On), To: onOff(next.On)}
			if err := tell(ctx, tx, rid, a, pass, event, d, now); err != nil {
				return err
			}
		}
		if next.Route != cur.Route {
			d := teamchange.Detail{Fields: []string{"order_route"}, From: cur.Route, To: next.Route}
			if err := tell(ctx, tx, rid, a, pass, event, d, now); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// SetCancelRule sets who may cancel an ordered item (D-126). The team sets it
// only while the restaurant is onboarding.
func (s *Service) SetCancelRule(ctx context.Context, scope db.Scope, a teamchange.Actor, from, to string) (SettingsView, error) {
	if !slices.Contains(rulesKnown, to) {
		return SettingsView{}, apperr.Invalid("validation", map[string]string{"cancel_rule": "cancel_rule_invalid"})
	}
	rid := scope.RestaurantID
	var out SettingsView
	err := s.inRestaurant(ctx, scope, func(tx pgx.Tx, q *store.Queries) error {
		if _, err := q.LockRestaurant(ctx, rid); err != nil {
			return fmt.Errorf("lock restaurant: %w", err)
		}
		if a.Internal {
			ended, err := teamchange.Ended(ctx, tx, rid)
			if err != nil {
				return err
			}
			if ended {
				return errOnboardingEnded
			}
		}
		cur, err := LoadSettings(ctx, tx, rid)
		if err != nil {
			return err
		}
		if cur.CancelRule != from {
			return errVersion
		}
		next := cur
		next.CancelRule = to
		out, err = view(ctx, tx, rid, next)
		if err != nil || next == cur {
			return err
		}
		if err := saveSettings(ctx, q, rid, next); err != nil {
			return err
		}
		_, err = record(ctx, tx, rid, "cancel_rule.changed", "restaurant", rid, map[string]any{"from": from, "to": to})
		return err
	})
	return out, err
}

// SetKitchenLocale sets the language of the kitchen screen (D-128). from is
// what the form was opened on.
func (s *Service) SetKitchenLocale(ctx context.Context, scope db.Scope, a teamchange.Actor, from, to string) (SettingsView, error) {
	if !slices.Contains(kitchenLocales, to) {
		return SettingsView{}, apperr.Invalid("validation", map[string]string{"kitchen_locale": "kitchen_locale_invalid"})
	}
	rid := scope.RestaurantID
	var out SettingsView
	err := s.inRestaurant(ctx, scope, func(tx pgx.Tx, q *store.Queries) error {
		now := s.now()
		pass, err := teamPass(ctx, tx, rid, a, now)
		if err != nil {
			return err
		}
		cur, err := LoadSettings(ctx, tx, rid)
		if err != nil {
			return err
		}
		if cur.KitchenLocale != from {
			return errVersion
		}
		next := cur
		next.KitchenLocale = to
		out, err = view(ctx, tx, rid, next)
		if err != nil || next == cur {
			return err
		}
		if err := saveSettings(ctx, q, rid, next); err != nil {
			return err
		}
		event, err := record(ctx, tx, rid, "kitchen_locale.changed", "restaurant", rid, map[string]any{"from": from, "to": to})
		if err != nil {
			return err
		}
		return tell(ctx, tx, rid, a, pass, event,
			teamchange.Detail{Fields: []string{"kitchen_locale"}, From: from, To: to}, now)
	})
	return out, err
}
