package ordering

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// maxMarked is the most dishes of one tap: an order of MaxLines lines grows
// when portions are split.
const maxMarked = 200

var (
	errOrderServed  = apperr.New(apperr.Conflict, "order_served", "This order is served.")
	errNotInKitchen = apperr.New(apperr.Conflict, "not_in_kitchen", "This dish is not in the kitchen.")
)

// The steps the kitchen takes, one at a time, forward and back (D-196).
var kitchenSteps = map[[2]string]bool{
	{lineInKitchen, lineBeingMade}: true, {lineBeingMade, lineReady}: true,
	{lineBeingMade, lineInKitchen}: true, {lineReady, lineBeingMade}: true,
}

const (
	// readyShown is how long a ready dish stays on the kitchen screen while
	// nobody marks its order as served (D-196).
	readyShown = 30 * time.Minute
	// seenEvery limits how often "a kitchen screen asked" is written.
	seenEvery = 15 * time.Second
	// The live orders page warns once a screen is silent for silentAfter, if it
	// was used that day in India or within screenUsed (service past midnight),
	// and a dish of the last silentOrders is still to make.
	silentAfter  = time.Minute
	screenUsed   = 2 * time.Hour
	silentOrders = 2 * time.Hour
)

// A fixed offset equals Asia/Kolkata and needs no zone database.
var ist = time.FixedZone("IST", 5*3600+30*60)

// KitchenView is what the kitchen screen shows: with since = 0 everything that
// is to make, else the orders that changed. It holds no price, phone or PIN,
// and no dish that still waits (D-170).
type KitchenView struct {
	ChangeNo int64     `json:"change_no"`
	Now      time.Time `json:"now"`
	// Locale is in every answer, so a new language reaches an open screen.
	Locale string         `json:"locale"`
	Orders []KitchenOrder `json:"orders"`
}

// KitchenOrder is one order's card. Closed: it left the screen, and nothing but
// its ID is told.
type KitchenOrder struct {
	ID           uuid.UUID     `json:"id"`
	Closed       bool          `json:"closed"`
	Source       string        `json:"source,omitempty"`
	TableLabel   string        `json:"table_label,omitempty"`
	CustomerName string        `json:"customer_name,omitempty"`
	KitchenAt    *time.Time    `json:"kitchen_at,omitempty"`
	Lines        []KitchenLine `json:"lines,omitempty"`
}

// KitchenLine is one dish to make, being made, ready, or cancelled and not yet
// seen.
type KitchenLine struct {
	ID          uuid.UUID           `json:"id"`
	Names       map[string]LineName `json:"names"`
	Quantity    int32               `json:"quantity"`
	Takeaway    bool                `json:"takeaway"`
	PackChanged bool                `json:"pack_changed"`
	State       string              `json:"state"`
	Requests    []Choice            `json:"requests"`
	Note        string              `json:"note,omitempty"`
}

// Kitchen answers the kitchen screen and notes that one asked.
func (s *Service) Kitchen(ctx context.Context, scope db.Scope, since int64) (KitchenView, error) {
	rid, now := scope.RestaurantID, s.now()
	if err := s.inRestaurant(ctx, scope, func(_ pgx.Tx, q *store.Queries) error {
		return q.TouchKitchenScreen(ctx, store.TouchKitchenScreenParams{
			RestaurantID: rid, SeenAt: tsOf(now), Older: tsOf(now.Add(-seenEvery))})
	}); err != nil {
		return KitchenView{}, fmt.Errorf("note the kitchen screen: %w", err)
	}
	out := KitchenView{Now: now, Orders: []KitchenOrder{}}
	err := db.InRestaurantSnapshotTx(ctx, s.Pool, scope, func(tx pgx.Tx) error {
		q := store.New(tx)
		n, err := q.FeedNumber(ctx, rid)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read the change number: %w", err)
		}
		out.ChangeNo = n
		settings, err := LoadSettings(ctx, tx, rid)
		if err != nil {
			return err
		}
		out.Locale = settings.KitchenLocale
		if since > n {
			since = 0 // a number from before a restore: send everything
		}
		if since != 0 && since == n {
			return nil
		}
		return kitchenOrders(ctx, tx, rid, since, &out)
	})
	return out, err
}

func kitchenOrders(ctx context.Context, tx pgx.Tx, rid uuid.UUID, since int64, out *KitchenView) error {
	q, dayAgo := store.New(tx), out.Now.Add(-openWithoutTable)
	orders, err := q.KitchenOrders(ctx, store.KitchenOrdersParams{RestaurantID: rid, Since: since, DayAgo: tsOf(dayAgo)})
	if err != nil {
		return fmt.Errorf("load the orders: %w", err)
	}
	if len(orders) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(orders))
	for i, o := range orders {
		ids[i] = o.ID
	}
	lines, err := q.KitchenLines(ctx, store.KitchenLinesParams{RestaurantID: rid, OrderIds: ids})
	if err != nil {
		return fmt.Errorf("load the dishes: %w", err)
	}
	lineIDs := make([]uuid.UUID, len(lines))
	for i, l := range lines {
		lineIDs[i] = l.ID
	}
	requests, err := q.LiveRequests(ctx, store.LiveRequestsParams{RestaurantID: rid, LineIds: lineIDs})
	if err != nil {
		return fmt.Errorf("load the cooking requests: %w", err)
	}
	words, err := requestWords(ctx, tx)
	if err != nil {
		return err
	}
	chosen := map[uuid.UUID][]Choice{}
	for _, r := range requests {
		chosen[r.LineID] = append(chosen[r.LineID], Choice{Code: r.Code, Names: words[r.Code]})
	}
	ofOrder := map[uuid.UUID][]store.KitchenLinesRow{}
	for _, l := range lines {
		ofOrder[l.OrderID] = append(ofOrder[l.OrderID], l)
	}
	for _, o := range orders {
		recent := o.PlacedAt.Time.After(dayAgo)
		// Still to serve: at an open table, or without one for a day.
		open := !o.ServedAt.Valid && ((o.VisitState.Valid && o.VisitState.String != "closed") || (!o.TableID.Valid && recent))
		active, unseen := false, false
		for _, l := range ofOrder[o.ID] {
			active = active || l.State == lineInKitchen || l.State == lineBeingMade ||
				(l.State == lineReady && l.ReadyAt.Time.After(out.Now.Add(-readyShown)))
			unseen = unseen || (l.CancelUnseen && recent)
		}
		// An order that left the screen still shows a cancelled dish until Seen.
		whole := open && active
		if !whole && !unseen {
			if since != 0 {
				out.Orders = append(out.Orders, KitchenOrder{ID: o.ID, Closed: true})
			}
			continue
		}
		at := o.KitchenAt.Time
		card := KitchenOrder{ID: o.ID, Source: o.Source, TableLabel: o.TableLabel.String,
			CustomerName: o.CustomerName.String, KitchenAt: &at, Lines: []KitchenLine{}}
		for _, l := range ofOrder[o.ID] {
			toMake := l.State == lineInKitchen || l.State == lineBeingMade || l.State == lineReady
			if !l.CancelUnseen && (!whole || !toMake) {
				continue
			}
			line := KitchenLine{ID: l.ID, Quantity: l.Quantity, Takeaway: l.Takeaway, PackChanged: l.PackChanged,
				State: l.State, Requests: []Choice{}, Note: l.RequestNote.String}
			if r := chosen[l.ID]; r != nil {
				line.Requests = r
			}
			if err := json.Unmarshal(l.Names, &line.Names); err != nil {
				return fmt.Errorf("read a dish's names: %w", err)
			}
			card.Lines = append(card.Lines, line)
		}
		out.Orders = append(out.Orders, card)
	}
	return nil
}

// silentKitchen is when a kitchen screen last asked, if staff should be told
// that it stopped answering while dishes wait (D-196); else nil.
func silentKitchen(ctx context.Context, q *store.Queries, rid uuid.UUID, now time.Time) (*time.Time, error) {
	seen, err := q.SilentKitchen(ctx, store.SilentKitchenParams{RestaurantID: rid,
		SilentBefore: tsOf(now.Add(-silentAfter)), DayAgo: tsOf(now.Add(-openWithoutTable)), Recent: tsOf(now.Add(-silentOrders))})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("look for a silent kitchen screen: %w", err)
	}
	sameDay := seen.Time.In(ist).Format(time.DateOnly) == now.In(ist).Format(time.DateOnly)
	if !sameDay && now.Sub(seen.Time) >= screenUsed {
		return nil, nil
	}
	return &seen.Time, nil
}

// SeenDish is a dish as the cook saw it when they tapped.
type SeenDish struct {
	ID       uuid.UUID
	Quantity int
	Takeaway bool
}

func checkMarked(n int) error {
	if n < 1 || n > maxMarked {
		return invalidLine("dishes", "dishes_invalid")
	}
	return nil
}

// MarkDishes takes dishes of one order one step, from being the state the cook
// saw. A dish already there is skipped; one that is not as the cook saw it
// refuses the whole tap, so nothing is started unseen.
func (s *Service) MarkDishes(ctx context.Context, scope db.Scope, orderID uuid.UUID, from, to string, dishes []SeenDish) error {
	if !kitchenSteps[[2]string{from, to}] {
		return invalidLine("to", "step_invalid")
	}
	if err := checkMarked(len(dishes)); err != nil {
		return err
	}
	return s.atOrder(ctx, scope, orderID, func(o *lockedOrder) error {
		if err := o.open(); err != nil {
			return err
		}
		if o.row.ServedAt.Valid {
			return errOrderServed
		}
		var ids []uuid.UUID
		for _, d := range dishes {
			l, err := o.line(d.ID)
			if err != nil {
				return err
			}
			switch {
			case l.State == lineCancelled:
				return errAlreadyCancelled
			case l.State != lineInKitchen && l.State != lineBeingMade && l.State != lineReady:
				return errNotInKitchen
			case l.State == to:
				continue
			case l.State != from || int(l.Quantity) != d.Quantity || l.Takeaway != d.Takeaway:
				return errVersion
			}
			if !slices.Contains(ids, d.ID) {
				ids = append(ids, d.ID)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		if err := o.q.MarkLines(ctx, store.MarkLinesParams{RestaurantID: o.rid, Ids: ids, State: to, Now: tsOf(o.now)}); err != nil {
			return fmt.Errorf("mark the dishes: %w", err)
		}
		o.ch.order(orderID)
		_, err := record(ctx, o.tx, o.rid, "order.kitchen_marked", "order", orderID,
			map[string]any{"from": from, "to": to, "line_ids": ids})
		return err
	})
}

// SeenCancelled takes cancelled dishes of one order off the kitchen screen,
// also at a closed table and on a served order.
func (s *Service) SeenCancelled(ctx context.Context, scope db.Scope, orderID uuid.UUID, lineIDs []uuid.UUID) error {
	if err := checkMarked(len(lineIDs)); err != nil {
		return err
	}
	return s.atOrder(ctx, scope, orderID, func(o *lockedOrder) error {
		var ids []uuid.UUID
		for _, id := range lineIDs {
			l, err := o.line(id)
			if err != nil {
				return err
			}
			if l.CancelUnseen {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		if err := o.q.SeeCancelled(ctx, store.SeeCancelledParams{RestaurantID: o.rid, Ids: ids}); err != nil {
			return fmt.Errorf("note the dishes as seen: %w", err)
		}
		o.ch.order(orderID)
		return nil
	})
}
