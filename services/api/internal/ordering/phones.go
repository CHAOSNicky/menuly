package ordering

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
)

const (
	// callStaffAfter is when a waiting phone may call staff (D-170).
	callStaffAfter = 5 * time.Minute
	// askAgainAfter is how long a phone waits after a No.
	askAgainAfter = time.Minute
)

var (
	errPhoneNotFound = apperr.New(apperr.NotFound, "not_found", "Not found.")
	errNoVisit       = apperr.New(apperr.NotFound, "not_found", "The table is free.")
	errTableNotEmpty = apperr.New(apperr.Conflict, "table_not_empty", "Cancel the dishes before closing the table.")
	errTooEarly      = apperr.New(apperr.Conflict, "too_early", "You can call the staff after 5 minutes.")
	errNotWaiting    = apperr.New(apperr.Conflict, "not_waiting", "This phone is not waiting.")
)

func tsOf(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func nullID(id uuid.UUID) uuid.NullUUID { return uuid.NullUUID{UUID: id, Valid: id != uuid.Nil} }

func keyHash(key []byte) []byte {
	sum := sha256.Sum256(key)
	return sum[:]
}

// find is the waiting or connected phone of the table with id.
func (st *tableState) find(id uuid.UUID) *phone {
	for _, p := range st.phones {
		if p.row.ID == id {
			return p
		}
	}
	return nil
}

// isMain reports whether the phone is the visit's main phone.
func (st *tableState) isMain(p *phone) bool {
	return p != nil && st.visit != nil && st.visit.MainPhoneID.Valid && st.visit.MainPhoneID.UUID == p.row.ID
}

// openVisit opens the table when it is free: a PIN entered or an order taken
// by hand (D-170).
func (st *tableState) openVisit(ctx context.Context, user uuid.UUID, now time.Time) error {
	if st.visit != nil {
		return nil
	}
	id := ids.New()
	if err := st.q.InsertVisit(ctx, store.InsertVisitParams{
		ID: id, RestaurantID: st.rid, TableID: st.tableID, OpenedBy: user, OpenedAt: tsOf(now),
	}); err != nil {
		return fmt.Errorf("open the table: %w", err)
	}
	st.visit = &store.CurrentVisitRow{ID: id}
	st.ch.visit(id)
	_, err := record(ctx, st.tx, st.rid, "table_visit.opened", "table_visit", id, map[string]any{"table_id": st.tableID})
	return err
}

// connect lets a waiting phone in, by staff (by) or by the main phone's Yes.
// What it sent goes on as lineState. The first one in becomes the main phone,
// and the others that wait are asked for on it (D-171).
func (st *tableState) connect(ctx context.Context, p *phone, by uuid.NullUUID, lineState, via string, now time.Time) error {
	hadMain := st.visit.MainPhoneID.Valid
	var err error
	if by.Valid {
		err = st.q.ConnectPhoneByPIN(ctx, store.ConnectPhoneByPINParams{
			RestaurantID: st.rid, ID: p.row.ID, VisitID: nullID(st.visit.ID), ConnectedAt: tsOf(now), ConnectedBy: by})
	} else {
		err = st.q.ConnectPhoneByYes(ctx, store.ConnectPhoneByYesParams{
			RestaurantID: st.rid, ID: p.row.ID, VisitID: nullID(st.visit.ID), ConnectedAt: tsOf(now)})
	}
	if err != nil {
		return fmt.Errorf("let the phone in: %w", err)
	}
	p.row.State, p.row.ConnectedAt, p.row.AskedAt, p.changed = phoneConnected, tsOf(now), pgtype.Timestamptz{}, false
	st.ch.device(p.row.ID)

	lines, err := st.q.MoveWaitingLines(ctx, store.MoveWaitingLinesParams{RestaurantID: st.rid, DeviceID: nullID(p.row.ID), State: lineState})
	if err != nil {
		return fmt.Errorf("send the waiting order on: %w", err)
	}
	sent := make([]uuid.UUID, 0, len(lines))
	for _, l := range lines {
		st.ch.order(l.OrderID)
		sent = append(sent, l.OrderID)
	}
	if lineState == lineInKitchen && len(sent) > 0 {
		if err := st.q.SetKitchenAt(ctx, store.SetKitchenAtParams{RestaurantID: st.rid, OrderIds: sent, KitchenAt: tsOf(now)}); err != nil {
			return fmt.Errorf("note when the order reached the kitchen: %w", err)
		}
	}
	orders, err := st.q.SetOrdersVisit(ctx, store.SetOrdersVisitParams{RestaurantID: st.rid, DeviceID: nullID(p.row.ID), VisitID: nullID(st.visit.ID)})
	if err != nil {
		return fmt.Errorf("put the order on the table: %w", err)
	}
	for _, id := range orders {
		st.ch.order(id)
	}

	if !hadMain {
		if err := st.q.SetMainPhone(ctx, store.SetMainPhoneParams{RestaurantID: st.rid, ID: st.visit.ID, MainPhoneID: nullID(p.row.ID)}); err != nil {
			return fmt.Errorf("set the main phone: %w", err)
		}
		st.visit.MainPhoneID = nullID(p.row.ID)
		st.ch.visit(st.visit.ID)
		for _, other := range st.phones {
			if other.row.State == phoneWaiting {
				other.row.AskedAt = pgtype.Timestamptz{}
				other.set(phoneAsking)
			}
		}
	}
	_, err = record(ctx, st.tx, st.rid, "table_phone.connected", "table_phone", p.row.ID,
		map[string]any{"table_id": st.tableID, "via": via})
	return err
}

// refuse drops a phone the main phone said No to, and its order.
func (st *tableState) refuse(ctx context.Context, p *phone, now time.Time) error {
	if err := st.drop(ctx, p, phoneRefused, "refused"); err != nil {
		return err
	}
	if err := st.q.SetRefusedAt(ctx, store.SetRefusedAtParams{RestaurantID: st.rid, ID: p.row.ID, RefusedAt: tsOf(now)}); err != nil {
		return fmt.Errorf("note the refusal: %w", err)
	}
	_, err := record(ctx, st.tx, st.rid, "table_phone.refused", "table_phone", p.row.ID, map[string]any{"table_id": st.tableID})
	return err
}

// makeMain gives the role of the main phone to a connected one.
func (st *tableState) makeMain(ctx context.Context, p *phone) error {
	if p == nil || p.row.State != phoneConnected {
		return errPhoneNotFound
	}
	if st.isMain(p) {
		return nil
	}
	if err := st.q.SetMainPhone(ctx, store.SetMainPhoneParams{RestaurantID: st.rid, ID: st.visit.ID, MainPhoneID: nullID(p.row.ID)}); err != nil {
		return fmt.Errorf("set the main phone: %w", err)
	}
	st.visit.MainPhoneID = nullID(p.row.ID)
	st.ch.visit(st.visit.ID)
	st.ch.device(p.row.ID)
	_, err := record(ctx, st.tx, st.rid, "table_phone.main_changed", "table_phone", p.row.ID, map[string]any{"table_id": st.tableID})
	return err
}

// remove disconnects a phone. Its dishes stay on the table's orders (D-171).
func (st *tableState) remove(ctx context.Context, p *phone) error {
	p.set(phoneRemoved)
	_, err := record(ctx, st.tx, st.rid, "table_phone.removed", "table_phone", p.row.ID, map[string]any{"table_id": st.tableID})
	return err
}

// staffTable runs a staff member's change at a table.
func (s *Service) staffTable(ctx context.Context, scope db.Scope, tableID uuid.UUID, fn func(st *tableState, now time.Time) error) error {
	return db.InRestaurantTx(ctx, s.Pool, scope, func(tx pgx.Tx) error {
		return s.atTable(ctx, tx, scope.RestaurantID, tableID, func(st *tableState, _ store.LockTableRow, now time.Time) error {
			return fn(st, now)
		})
	})
}

// staffPhone runs a staff member's change of one phone, at its table.
func (s *Service) staffPhone(ctx context.Context, scope db.Scope, phoneID uuid.UUID, fn func(st *tableState, p *phone) error) error {
	return db.InRestaurantTx(ctx, s.Pool, scope, func(tx pgx.Tx) error {
		table, err := store.New(tx).PhoneTable(ctx, store.PhoneTableParams{RestaurantID: scope.RestaurantID, ID: phoneID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errPhoneNotFound
		}
		if err != nil {
			return fmt.Errorf("find the phone's table: %w", err)
		}
		return s.atTable(ctx, tx, scope.RestaurantID, table, func(st *tableState, _ store.LockTableRow, _ time.Time) error {
			p := st.find(phoneID)
			if p == nil || p.row.State != phoneConnected {
				return errPhoneNotFound
			}
			return fn(st, p)
		})
	})
}

// MakeMain is staff choosing the main phone.
func (s *Service) MakeMain(ctx context.Context, scope db.Scope, phoneID uuid.UUID) error {
	return s.staffPhone(ctx, scope, phoneID, func(st *tableState, p *phone) error { return st.makeMain(ctx, p) })
}

// RemovePhone is staff removing one connected phone.
func (s *Service) RemovePhone(ctx context.Context, scope db.Scope, phoneID uuid.UUID) error {
	return s.staffPhone(ctx, scope, phoneID, func(st *tableState, p *phone) error { return st.remove(ctx, p) })
}

// RemoveAllPhones removes every connected phone of the table; the next one
// needs a PIN.
func (s *Service) RemoveAllPhones(ctx context.Context, scope db.Scope, tableID uuid.UUID) error {
	return s.staffTable(ctx, scope, tableID, func(st *tableState, _ time.Time) error {
		for _, p := range st.phones {
			if p.row.State == phoneConnected {
				if err := st.remove(ctx, p); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// clearWaiting turns away every waiting phone and drops what they sent.
func (st *tableState) clearWaiting(ctx context.Context, reason string) (int, error) {
	n := 0
	for _, p := range st.phones {
		if p.waiting() {
			if err := st.drop(ctx, p, phoneTurned, reason); err != nil {
				return 0, err
			}
			n++
		}
	}
	return n, nil
}

// ClearWaiting is staff clearing the phones that wait at a table.
func (s *Service) ClearWaiting(ctx context.Context, scope db.Scope, tableID uuid.UUID) error {
	return s.staffTable(ctx, scope, tableID, func(st *tableState, _ time.Time) error {
		n, err := st.clearWaiting(ctx, "turned_away")
		if err != nil || n == 0 {
			return err
		}
		_, err = record(ctx, st.tx, st.rid, "table_phone.waiting_cleared", "dining_table", tableID,
			map[string]any{"table_id": tableID, "phone_count": n})
		return err
	})
}

// dropWaiting drops the orders that still wait for a PIN at the locked tables,
// when ordering is switched off.
func (s *Service) dropWaiting(ctx context.Context, tx pgx.Tx, rid uuid.UUID, tables []store.LockAllTablesRow, now time.Time) error {
	ch := newChanges()
	for _, t := range tables {
		st, err := s.settleTable(ctx, tx, rid, store.LockTableRow(t), now, ch)
		if err != nil {
			return err
		}
		if _, err := st.clearWaiting(ctx, "ordering_off"); err != nil {
			return err
		}
		if err := st.finish(ctx, now); err != nil {
			return err
		}
	}
	return ch.stamp(ctx, tx, rid)
}

// OnMyWay tells the phones that called that someone is coming.
func (s *Service) OnMyWay(ctx context.Context, scope db.Scope, tableID uuid.UUID) error {
	return s.staffTable(ctx, scope, tableID, func(st *tableState, now time.Time) error {
		called, err := st.q.AnswerStaffCalls(ctx, store.AnswerStaffCallsParams{RestaurantID: st.rid, TableID: tableID, StaffAnsweredAt: tsOf(now)})
		if err != nil {
			return fmt.Errorf("answer the calls: %w", err)
		}
		for _, id := range called {
			st.ch.device(id)
		}
		return nil
	})
}

// CloseTable frees the table and disconnects its phones. With dishes on it
// only a test restaurant may, until Bills and payments exists.
func (s *Service) CloseTable(ctx context.Context, scope db.Scope, tableID uuid.UUID) error {
	return s.staffTable(ctx, scope, tableID, func(st *tableState, now time.Time) error {
		if st.visit == nil {
			return errNoVisit
		}
		dishes, err := st.q.VisitHasDishes(ctx, store.VisitHasDishesParams{RestaurantID: st.rid, VisitID: nullID(st.visit.ID)})
		if err != nil {
			return fmt.Errorf("check the table's dishes: %w", err)
		}
		if dishes {
			kind, err := st.q.RestaurantKind(ctx, st.rid)
			if err != nil {
				return fmt.Errorf("load the restaurant: %w", err)
			}
			if kind != "test" {
				return errTableNotEmpty
			}
		}
		if _, err := st.clearWaiting(ctx, "turned_away"); err != nil {
			return err
		}
		for _, p := range st.phones {
			if p.row.State == phoneConnected {
				p.set(phoneEnded)
			}
		}
		if err := st.q.CloseVisit(ctx, store.CloseVisitParams{RestaurantID: st.rid, ID: st.visit.ID, ClosedAt: tsOf(now)}); err != nil {
			return fmt.Errorf("close the table: %w", err)
		}
		st.ch.visit(st.visit.ID)
		orders, err := st.q.VisitOrders(ctx, store.VisitOrdersParams{RestaurantID: st.rid, VisitID: nullID(st.visit.ID)})
		if err != nil {
			return fmt.Errorf("load the table's orders: %w", err)
		}
		for _, id := range orders {
			st.ch.order(id) // screens drop them
		}
		calls, err := st.q.AnswerVisitCalls(ctx, store.AnswerVisitCallsParams{
			RestaurantID: st.rid, VisitID: st.visit.ID, AnsweredAt: tsOf(now), AnsweredBy: nullID(scope.UserID)})
		if err != nil {
			return fmt.Errorf("end the calls: %w", err)
		}
		for _, id := range calls {
			st.ch.call(id)
		}
		visit := st.visit.ID
		st.visit = nil
		_, err = record(ctx, st.tx, st.rid, "table_visit.closed", "table_visit", visit, map[string]any{"table_id": tableID})
		return err
	})
}

// PhoneView is what a diner's phone shows about itself. It is built for that
// phone only: the PIN and the question never reach anyone else.
type PhoneView struct {
	PhoneID       uuid.UUID      `json:"phone_id"`
	TableLabel    string         `json:"table_label"`
	State         string         `json:"state"`
	PIN           string         `json:"pin,omitempty"`
	WaitingSince  *time.Time     `json:"waiting_since,omitempty"`
	CallStaffFrom *time.Time     `json:"call_staff_from,omitempty"`
	StaffCalled   bool           `json:"staff_called"`
	StaffOnTheWay bool           `json:"staff_on_the_way"`
	IsMain        bool           `json:"is_main"`
	Question      *PhoneQuestion `json:"question,omitempty"`
	WaiterCall    *PhoneCall     `json:"waiter_call,omitempty"`
	OtherPhones   []OtherPhone   `json:"other_phones"`
	Orders        []PhoneOrder   `json:"orders"`
	Now           time.Time      `json:"now"`
}

// PhoneCall is the latest call for the waiter at the phone's table.
type PhoneCall struct {
	CalledAt time.Time `json:"called_at"`
	OnTheWay bool      `json:"on_the_way"`
}

// PhoneQuestion asks the main phone about another one.
type PhoneQuestion struct {
	PhoneID uuid.UUID `json:"phone_id"`
	AskedAt time.Time `json:"asked_at"`
}

// OtherPhone is a phone the main phone may hand over to.
type OtherPhone struct {
	PhoneID     uuid.UUID `json:"phone_id"`
	ConnectedAt time.Time `json:"connected_at"`
}

// PhoneOrder is one order of the phone.
type PhoneOrder struct {
	ID       uuid.UUID   `json:"id"`
	PlacedAt time.Time   `json:"placed_at"`
	Lines    []PhoneLine `json:"lines"`
}

// PhoneLine is one dish of an order, as the phone shows it.
type PhoneLine struct {
	Names     map[string]LineName `json:"names"`
	Quantity  int32               `json:"quantity"`
	UnitPaise int64               `json:"unit_paise"`
	State     string              `json:"state"`
	Takeaway  bool                `json:"takeaway"`
}

// view builds what the phone with the key shows, from the table as it is now.
func (st *tableState) view(ctx context.Context, label string, key []byte, now time.Time) (PhoneView, error) {
	row, err := st.q.PhoneByKey(ctx, store.PhoneByKeyParams{RestaurantID: st.rid, KeyHash: keyHash(key)})
	if errors.Is(err, pgx.ErrNoRows) {
		return PhoneView{}, errPhoneNotFound
	}
	if err != nil {
		return PhoneView{}, fmt.Errorf("load the phone: %w", err)
	}
	out := PhoneView{PhoneID: row.ID, TableLabel: label, State: row.State, Now: now,
		OtherPhones: []OtherPhone{}, Orders: []PhoneOrder{}}
	self := st.find(row.ID)
	switch row.State {
	case phoneWaiting, phoneAsking:
		since := row.WaitingSince.Time
		from := since.Add(callStaffAfter)
		out.WaitingSince, out.CallStaffFrom = &since, &from
		out.StaffCalled, out.StaffOnTheWay = row.StaffCalledAt.Valid, row.StaffAnsweredAt.Valid
		if row.State == phoneWaiting {
			out.PIN = pinOf(st.pinKey, row.ID, row.PinRound)
		}
	case phoneConnected:
		out.IsMain = st.isMain(self)
		if st.visit != nil {
			call, err := st.q.LatestCall(ctx, store.LatestCallParams{RestaurantID: st.rid, VisitID: st.visit.ID})
			if err == nil {
				out.WaiterCall = &PhoneCall{CalledAt: call.CalledAt.Time, OnTheWay: call.AnsweredAt.Valid}
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return PhoneView{}, fmt.Errorf("load the call: %w", err)
			}
		}
	default:
		return out, nil // a phone that is out shows nothing of the table
	}
	if out.IsMain {
		for _, p := range st.phones {
			if p.row.State == phoneConnected && p.row.ID != row.ID {
				out.OtherPhones = append(out.OtherPhones, OtherPhone{PhoneID: p.row.ID, ConnectedAt: p.row.ConnectedAt.Time})
			}
		}
		out.Question = st.question()
	}
	lines, err := st.q.PhoneOrderLines(ctx, store.PhoneOrderLinesParams{RestaurantID: st.rid, DeviceID: nullID(row.ID)})
	if err != nil {
		return PhoneView{}, fmt.Errorf("load the phone's orders: %w", err)
	}
	for _, l := range lines {
		last := len(out.Orders) - 1
		if last < 0 || out.Orders[last].ID != l.OrderID {
			out.Orders = append(out.Orders, PhoneOrder{ID: l.OrderID, PlacedAt: l.PlacedAt.Time, Lines: []PhoneLine{}})
			last++
		}
		line := PhoneLine{Quantity: l.Quantity, UnitPaise: l.UnitPaise, State: l.State, Takeaway: l.Takeaway}
		if err := json.Unmarshal(l.Names, &line.Names); err != nil {
			return PhoneView{}, fmt.Errorf("read a line's names: %w", err)
		}
		out.Orders[last].Lines = append(out.Orders[last].Lines, line)
	}
	return out, nil
}

// question is what the main phone is asked: the phone that waits for its
// answer, else the latest one that was asked and still waits for a PIN, because
// a late Yes counts until the PIN is entered (D-187).
func (st *tableState) question() *PhoneQuestion {
	var late *PhoneQuestion
	for _, p := range st.phones {
		if !p.row.AskedAt.Valid {
			continue
		}
		q := &PhoneQuestion{PhoneID: p.row.ID, AskedAt: p.row.AskedAt.Time}
		switch {
		case p.row.State == phoneAsking:
			return q
		case p.row.State == phoneWaiting && (late == nil || q.AskedAt.After(late.AskedAt)):
			late = q
		}
	}
	return late
}

// dinerPhone runs a request of the phone with the diner's key at its table. A
// request without a key, or with one no phone has, finds nothing.
func (s *Service) dinerPhone(ctx context.Context, d authz.DinerCaller,
	fn func(st *tableState, table store.LockTableRow, self store.PhoneByKeyRow, now time.Time) error) error {
	if d.Key == nil {
		return errPhoneNotFound
	}
	return db.InDinerTx(ctx, s.Pool, d.RestaurantID, func(tx pgx.Tx) error {
		lookup := store.PhoneByKeyParams{RestaurantID: d.RestaurantID, KeyHash: keyHash(d.Key)}
		self, err := store.New(tx).PhoneByKey(ctx, lookup)
		if errors.Is(err, pgx.ErrNoRows) {
			return errPhoneNotFound
		}
		if err != nil {
			return fmt.Errorf("find the phone: %w", err)
		}
		return s.atTable(ctx, tx, d.RestaurantID, self.TableID, func(st *tableState, table store.LockTableRow, now time.Time) error {
			// Read again under the table's lock: time may have moved it on.
			self, err := st.q.PhoneByKey(ctx, lookup)
			if err != nil {
				return fmt.Errorf("find the phone: %w", err)
			}
			return fn(st, table, self, now)
		})
	})
}

// Me is what the phone shows now.
func (s *Service) Me(ctx context.Context, d authz.DinerCaller) (PhoneView, error) {
	var out PhoneView
	err := s.dinerPhone(ctx, d, func(st *tableState, table store.LockTableRow, _ store.PhoneByKeyRow, now time.Time) error {
		var err error
		out, err = st.view(ctx, table.Label, d.Key, now)
		return err
	})
	return out, err
}

// Answer is the main phone's Yes or No about the phone it is asked about. A
// Yes still counts after 30 seconds, until staff enter that phone's PIN.
func (s *Service) Answer(ctx context.Context, d authz.DinerCaller, phoneID uuid.UUID, allow bool) error {
	return s.dinerPhone(ctx, d, func(st *tableState, _ store.LockTableRow, self store.PhoneByKeyRow, now time.Time) error {
		if !st.isMain(st.find(self.ID)) {
			return errPhoneNotFound
		}
		p := st.find(phoneID)
		// Asked about now, or asked before and waiting for a PIN since.
		asked := p != nil && (p.row.State == phoneWaiting || (p.row.State == phoneAsking && p.row.AskedAt.Valid))
		if !asked {
			return errPhoneNotFound
		}
		if !allow {
			return st.refuse(ctx, p, now)
		}
		settings, err := LoadSettings(ctx, st.tx, st.rid)
		if err != nil {
			return err
		}
		state := lineInKitchen
		if settings.Route == RouteStaffFirst {
			state = lineWaitingForStaff
		}
		return st.connect(ctx, p, uuid.NullUUID{}, state, "main_phone", now)
	})
}

// HandOver is the main phone giving its role to another connected phone.
func (s *Service) HandOver(ctx context.Context, d authz.DinerCaller, phoneID uuid.UUID) error {
	return s.dinerPhone(ctx, d, func(st *tableState, _ store.LockTableRow, self store.PhoneByKeyRow, _ time.Time) error {
		if !st.isMain(st.find(self.ID)) {
			return errPhoneNotFound
		}
		return st.makeMain(ctx, st.find(phoneID))
	})
}

// CallStaff is the button a phone shows after waiting 5 minutes for its PIN.
func (s *Service) CallStaff(ctx context.Context, d authz.DinerCaller) error {
	return s.dinerPhone(ctx, d, func(st *tableState, _ store.LockTableRow, self store.PhoneByKeyRow, now time.Time) error {
		p := st.find(self.ID)
		if p == nil || !p.waiting() {
			return errNotWaiting
		}
		if now.Before(p.row.WaitingSince.Time.Add(callStaffAfter)) {
			return errTooEarly
		}
		if self.StaffCalledAt.Valid {
			return nil
		}
		if err := st.q.SetStaffCalled(ctx, store.SetStaffCalledParams{RestaurantID: st.rid, ID: self.ID, StaffCalledAt: tsOf(now)}); err != nil {
			return fmt.Errorf("call the staff: %w", err)
		}
		st.ch.device(self.ID)
		return nil
	})
}
