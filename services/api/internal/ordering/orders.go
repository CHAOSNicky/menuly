package ordering

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/platform/plaintext"
)

// The states of an order line (doc 04 §5.12).
const (
	lineWaitingForTable = "waiting_for_table"
	lineWaitingForStaff = "waiting_for_staff"
	lineConfirmed       = "confirmed"
	lineInKitchen       = "in_kitchen"
	lineBeingMade       = "being_made"
	lineReady           = "ready"
	lineCancelled       = "cancelled"
)

// The sources staff and phones order from. Outside apps are rows of
// order_sources that no release takes orders from yet.
const (
	SourceTable    = "table"
	SourceTakeaway = "takeaway"
	SourceCounter  = "counter"
)

const (
	// maxPhoneOrders is the most orders one phone sends in phoneOrderWindow.
	maxPhoneOrders   = 10
	phoneOrderWindow = 5 * time.Minute
	maxCustomerName  = 100
	// contactKept is how long a takeaway customer's name is kept (D-132).
	contactKept = 30 * 24 * time.Hour
)

var (
	errOrderingOff  = apperr.New(apperr.Conflict, "ordering_off", "Ordering is switched off. Please ask the staff.")
	errOrderIDUsed  = apperr.New(apperr.Conflict, "order_id_used", "This order was already sent.")
	errOrderWaiting = apperr.New(apperr.Conflict, "order_waiting", "Your first order is still waiting.")
	errOtherTable   = apperr.New(apperr.Conflict, "other_table", "This phone is at another table.")
	errTooMany      = apperr.New(apperr.TooMany, "too_many_orders", "Too many orders. Please wait a few minutes.")
)

// DinerOrder is an order a phone sends. It carries no price.
type DinerOrder struct {
	TableCode     string
	ClientOrderID uuid.UUID
	Lines         []LineInput
}

// StaffOrder is an order staff take by hand: for a table, at the counter or on
// the phone.
type StaffOrder struct {
	ClientOrderID uuid.UUID
	Source        string
	TableID       uuid.UUID // zero without a table
	CustomerName  string    // required without a table
	Lines         []LineInput
}

// newOrder is the row of one order and its lines.
type newOrder struct {
	row       store.InsertOrderParams
	lines     []PricedLine
	state     string
	cancelled string // the reason when the lines are born cancelled
}

// insert writes the order and its lines. It reports false when the restaurant
// already has an order with this client_order_id; nothing is written then.
func (o newOrder) insert(ctx context.Context, tx pgx.Tx) (bool, error) {
	q := store.New(tx)
	rid, id := o.row.RestaurantID, o.row.ID
	if _, err := q.InsertOrder(ctx, o.row); errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("save the order: %w", err)
	}
	total := int64(0)
	for i, l := range o.lines {
		names, err := json.Marshal(l.Names)
		if err != nil {
			return false, fmt.Errorf("write a line's names: %w", err)
		}
		line := store.InsertLineParams{
			ID: ids.New(), RestaurantID: rid, OrderID: id, Position: int32(i + 1), //nolint:gosec // G115: at most MaxLines.
			ItemID: l.ItemID, PriceEntryID: l.PriceEntryID, ItemNameEn: l.NameEN,
			PriceLabel: pgtype.Text{String: l.PriceLabel, Valid: l.PriceLabel != ""}, Names: names,
			UnitPaise: l.UnitPaise, Quantity: int32(l.Quantity), Takeaway: l.Takeaway, //nolint:gosec // G115: at most MaxLines.
			RequestNote: pgtype.Text{String: l.Note, Valid: l.Note != ""}, State: o.state,
		}
		if o.cancelled != "" {
			line.State = lineCancelled
			line.CancelledByKind = pgtype.Text{String: "system", Valid: true}
			line.CancelReason = pgtype.Text{String: o.cancelled, Valid: true}
		}
		if err := q.InsertLine(ctx, line); err != nil {
			return false, fmt.Errorf("save a line: %w", err)
		}
		for _, code := range l.RequestCodes {
			if err := q.InsertLineRequest(ctx, store.InsertLineRequestParams{RestaurantID: rid, LineID: line.ID, Code: code}); err != nil {
				return false, fmt.Errorf("save a cooking request: %w", err)
			}
		}
		total += l.UnitPaise * int64(l.Quantity)
	}
	if o.state == lineInKitchen && o.cancelled == "" {
		if err := q.SetKitchenAt(ctx, store.SetKitchenAtParams{
			RestaurantID: rid, OrderIds: []uuid.UUID{id}, KitchenAt: o.row.PlacedAt}); err != nil {
			return false, fmt.Errorf("note when the order reached the kitchen: %w", err)
		}
	}
	payload := map[string]any{"source": o.row.Source, "line_count": len(o.lines), "total_paise": total}
	if o.row.TableID.Valid {
		payload["table_id"] = o.row.TableID.UUID
	}
	if _, err := record(ctx, tx, rid, "order.placed", "order", id, payload); err != nil {
		return false, err
	}
	return true, nil
}

// PlaceDiner takes the order a phone sends at the table of its code. A new
// phone waits for a PIN or for the main phone's Yes; a connected phone's order
// goes on by the restaurant's route. Sending the same order again answers as
// the first time.
func (s *Service) PlaceDiner(ctx context.Context, d authz.DinerCaller, in DinerOrder) (PhoneView, error) {
	if d.Key == nil {
		return PhoneView{}, invalidLine("key", "key_required")
	}
	if in.ClientOrderID == uuid.Nil {
		return PhoneView{}, invalidLine("client_order_id", "client_order_id_required")
	}
	var out PhoneView
	rid := d.RestaurantID
	err := db.InDinerTx(ctx, s.Pool, rid, func(tx pgx.Tx) error {
		found, err := store.New(tx).TableByCode(ctx, store.TableByCodeParams{RestaurantID: rid, QrCode: in.TableCode})
		if errors.Is(err, pgx.ErrNoRows) {
			return errTableNotFound
		}
		if err != nil {
			return fmt.Errorf("find the table: %w", err)
		}
		return s.atTable(ctx, tx, rid, found.ID, func(st *tableState, table store.LockTableRow, now time.Time) error {
			sent, err := st.q.OrderByClientID(ctx, store.OrderByClientIDParams{RestaurantID: rid, ClientOrderID: nullID(in.ClientOrderID)})
			switch {
			case err == nil:
				if !bytes.Equal(sent.KeyHash, keyHash(d.Key)) || sent.TableID.UUID != found.ID {
					return errOrderIDUsed
				}
			case errors.Is(err, pgx.ErrNoRows):
				if err := st.send(ctx, d.Key, in, now); err != nil {
					return err
				}
			default:
				return fmt.Errorf("look for the order: %w", err)
			}
			if err := st.finish(ctx, now); err != nil {
				return err
			}
			out, err = st.view(ctx, table.Label, d.Key, now)
			return err
		})
	})
	return out, err
}

// send saves a phone's new order at the locked table.
func (st *tableState) send(ctx context.Context, key []byte, in DinerOrder, now time.Time) error {
	settings, err := LoadSettings(ctx, st.tx, st.rid)
	if err != nil {
		return err
	}
	if !settings.On {
		return errOrderingOff
	}
	prior, err := st.q.PhoneByKey(ctx, store.PhoneByKeyParams{RestaurantID: st.rid, KeyHash: keyHash(key)})
	known := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("find the phone: %w", err)
	}
	var p *phone
	if known {
		switch prior.State {
		case phoneWaiting, phoneAsking, phoneConnected:
			if prior.TableID != st.tableID {
				return errOtherTable
			}
			if prior.State != phoneConnected {
				return errOrderWaiting
			}
			p = st.find(prior.ID)
		case phoneRefused:
			if again := prior.RefusedAt.Time.Add(askAgainAfter); prior.RefusedAt.Valid && now.Before(again) {
				return &apperr.Error{Kind: apperr.TooMany, Code: "ask_later", Message: "Please wait a minute before asking again.",
					Fields: map[string]string{"retry_at": again.UTC().Format(time.RFC3339)}}
			}
		}
	}
	if p != nil {
		n, err := st.q.CountPhoneOrdersSince(ctx, store.CountPhoneOrdersSinceParams{
			RestaurantID: st.rid, DeviceID: nullID(p.row.ID), Since: tsOf(now.Add(-phoneOrderWindow))})
		if err != nil {
			return fmt.Errorf("count the phone's orders: %w", err)
		}
		if n >= maxPhoneOrders {
			return errTooMany
		}
	}
	lines, err := PriceLines(ctx, st.tx, st.rid, in.Lines, MenuOptions{Now: now})
	if err != nil {
		return err
	}
	order := newOrder{lines: lines, row: store.InsertOrderParams{
		ID: ids.New(), RestaurantID: st.rid, Source: SourceTable, PlacedAt: tsOf(now),
		ClientOrderID: nullID(in.ClientOrderID), TableID: nullID(st.tableID),
	}}
	if p != nil {
		order.row.VisitID, order.state = nullID(st.visit.ID), lineInKitchen
		if settings.Route == RouteStaffFirst {
			order.state = lineWaitingForStaff
		}
	} else {
		if p, err = st.join(ctx, key, now); err != nil {
			return err
		}
		order.state = lineWaitingForTable
		if p.row.State == phoneTurned {
			order.cancelled = "turned_away"
		}
	}
	order.row.DeviceID = nullID(p.row.ID)
	saved, err := order.insert(ctx, st.tx)
	if err != nil {
		return err
	}
	if !saved {
		return errOrderIDUsed // sent at another table meanwhile
	}
	st.ch.order(order.row.ID)
	return nil
}

// join adds a new phone to the table: asked for on the main phone when there
// is one, else waiting for a PIN. Either queue holds four; after that the phone
// is turned away (D-187).
func (st *tableState) join(ctx context.Context, key []byte, now time.Time) (*phone, error) {
	p := &phone{row: store.TablePhonesRow{ID: ids.New(), WaitingSince: tsOf(now)}}
	hasMain := st.visit != nil && st.visit.MainPhoneID.Valid
	switch {
	case hasMain && st.countAsking() < maxWaitingForPIN:
		p.row.State = phoneAsking
	case !hasMain && st.countWaiting() < maxWaitingForPIN:
		st.assignRound(p)
		p.row.State = phoneWaiting
	default:
		p.row.State = phoneTurned
	}
	if err := st.q.InsertPhone(ctx, store.InsertPhoneParams{
		ID: p.row.ID, RestaurantID: st.rid, TableID: st.tableID, KeyHash: keyHash(key), State: p.row.State,
		PinRound: p.row.PinRound, WaitingSince: p.row.WaitingSince, CreatedAt: tsOf(now),
	}); err != nil {
		return nil, fmt.Errorf("add the phone: %w", err)
	}
	st.phones = append(st.phones, p)
	st.ch.device(p.row.ID)
	return p, nil
}

// cleanCustomer trims a takeaway customer's name and checks it against the
// source: an order without a table needs one, an order at a table has none.
func cleanCustomer(o StaffOrder) (string, error) {
	name := strings.TrimSpace(o.CustomerName)
	switch o.Source {
	case SourceTable:
		if o.TableID == uuid.Nil {
			return "", invalidLine("table_id", "table_required")
		}
		if name != "" {
			return "", invalidLine("customer_name", "customer_name_not_allowed")
		}
	case SourceTakeaway, SourceCounter:
		if o.TableID != uuid.Nil {
			return "", invalidLine("table_id", "table_not_allowed")
		}
		if name == "" || !plaintext.Valid(name, maxCustomerName) {
			return "", invalidLine("customer_name", "customer_name_invalid")
		}
	default:
		return "", invalidLine("source", "source_invalid")
	}
	return name, nil
}

// PlacedOrder is what staff are told of an order they took.
type PlacedOrder struct {
	OrderID    uuid.UUID `json:"order_id"`
	TotalPaise int64     `json:"total_paise"`
}

// PlaceStaff saves an order staff take by hand. It counts as confirmed, so it
// goes to the kitchen at once on both routes; for a table it opens the table
// without a PIN (D-126, D-170). It reports the order's ID and what the server
// priced it at, the same for a repeated send.
func (s *Service) PlaceStaff(ctx context.Context, scope db.Scope, in StaffOrder) (PlacedOrder, error) {
	name, err := cleanCustomer(in)
	if err != nil {
		return PlacedOrder{}, err
	}
	if in.ClientOrderID == uuid.Nil {
		return PlacedOrder{}, invalidLine("client_order_id", "client_order_id_required")
	}
	rid, user := scope.RestaurantID, scope.UserID
	var id uuid.UUID
	// sent finds the order an earlier send made: the same person's is the
	// answer, anyone else's is refused without details.
	sent := func(ctx context.Context, q *store.Queries) (bool, error) {
		found, err := q.OrderByClientID(ctx, store.OrderByClientIDParams{RestaurantID: rid, ClientOrderID: nullID(in.ClientOrderID)})
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("look for the order: %w", err)
		}
		if found.KeyHash != nil || found.TakenBy.UUID != user {
			return false, errOrderIDUsed
		}
		id = found.ID
		return true, nil
	}
	save := func(ctx context.Context, tx pgx.Tx, now time.Time, visit uuid.UUID, ch *changes) error {
		q := store.New(tx)
		lines, err := PriceLines(ctx, tx, rid, in.Lines, MenuOptions{Staff: true, Now: now})
		if err != nil {
			return err
		}
		if err := q.EnsureFeed(ctx, rid); err != nil {
			return fmt.Errorf("number the orders: %w", err)
		}
		order := newOrder{lines: lines, state: lineInKitchen, row: store.InsertOrderParams{
			ID: ids.New(), RestaurantID: rid, Source: in.Source, PlacedAt: tsOf(now), ClientOrderID: nullID(in.ClientOrderID),
			TableID: nullID(in.TableID), VisitID: nullID(visit), TakenBy: nullID(user),
			ConfirmedAt: tsOf(now), ConfirmedBy: nullID(user),
		}}
		saved, err := order.insert(ctx, tx)
		if err != nil {
			return err
		}
		if !saved {
			// The same send arrived twice at once.
			_, err := sent(ctx, q)
			return err
		}
		id = order.row.ID
		ch.order(id)
		if name != "" {
			if err := q.InsertContact(ctx, store.InsertContactParams{
				OrderID: id, RestaurantID: rid, CustomerName: name, DeleteAfter: tsOf(now.Add(contactKept))}); err != nil {
				return fmt.Errorf("save the customer's name: %w", err)
			}
		}
		_, err = record(ctx, tx, rid, "order.confirmed", "order", id, map[string]any{"source": in.Source})
		return err
	}
	place := func(tx pgx.Tx) error {
		if in.Source != SourceTable {
			if done, err := sent(ctx, store.New(tx)); done || err != nil {
				return err
			}
			ch := newChanges()
			if err := save(ctx, tx, s.now(), uuid.Nil, ch); err != nil {
				return err
			}
			return ch.stamp(ctx, tx, rid)
		}
		return s.atTable(ctx, tx, rid, in.TableID, func(st *tableState, _ store.LockTableRow, now time.Time) error {
			if done, err := sent(ctx, st.q); done || err != nil {
				return err
			}
			if st.visit == nil {
				settings, err := LoadSettings(ctx, tx, rid)
				if err != nil {
					return err
				}
				if !settings.On {
					return errOrderingOff
				}
				if err := st.openVisit(ctx, user, now); err != nil {
					return err
				}
			}
			return save(ctx, tx, now, st.visit.ID, st.ch)
		})
	}
	var total int64
	err = db.InRestaurantTx(ctx, s.Pool, scope, func(tx pgx.Tx) (err error) {
		if err := place(tx); err != nil {
			return err
		}
		total, err = store.New(tx).OrderTotal(ctx, store.OrderTotalParams{RestaurantID: rid, OrderID: id})
		if err != nil {
			return fmt.Errorf("add up the order: %w", err)
		}
		return nil
	})
	if err != nil {
		return PlacedOrder{}, err
	}
	return PlacedOrder{OrderID: id, TotalPaise: total}, nil
}
