package ordering

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/platform/plaintext"
)

// The reasons staff give for cancelling a dish.
const (
	ReasonSoldOut = "sold_out"
	ReasonMistake = "ordered_by_mistake"
	ReasonChanged = "changed_mind"
	ReasonOther   = "other"
)

const maxCancelNote = 200

var (
	errOrderNotFound    = apperr.New(apperr.NotFound, "not_found", "Not found.")
	errTableClosed      = apperr.New(apperr.Conflict, "table_closed", "The table is closed.")
	errNothingToConfirm = apperr.New(apperr.Conflict, "nothing_to_confirm", "Nothing waits to be confirmed.")
	errNothingToServe   = apperr.New(apperr.Conflict, "nothing_to_serve", "Nothing of this order is in the kitchen yet.")
	errBeingMade        = apperr.New(apperr.Conflict, "being_made", "This dish is being made.")
	errAlreadyCancelled = apperr.New(apperr.Conflict, "already_cancelled", "This dish is already cancelled.")
	errCancelNotAllowed = apperr.New(apperr.Forbidden, "cancel_not_allowed", "Ask a manager to cancel this dish.")
)

// Reason is why a dish is cancelled. Note is the text of ReasonOther.
type Reason struct{ Code, Note string }

// CancelActor is what decides who may cancel: orders.cancel cancels any dish,
// everybody else follows the restaurant's cancel setting (D-126, D-176).
type CancelActor struct{ MayCancelAny bool }

// mayCancel applies the cancel setting to a line that is not cancelled.
func mayCancel(rule string, a CancelActor, lineState string, served bool) bool {
	switch {
	case a.MayCancelAny:
		return true
	case rule == RuleStaff:
		return true
	case rule == RuleUntilCooking:
		return !served && slices.Contains([]string{lineWaitingForTable, lineWaitingForStaff, lineConfirmed, lineInKitchen}, lineState)
	}
	return false
}

// lockedOrder is an order under its locks, with its lines.
type lockedOrder struct {
	row   store.LockOrderRow
	lines []store.LockLinesRow
	tx    pgx.Tx
	q     *store.Queries
	rid   uuid.UUID
	ch    *changes
	now   time.Time
}

func (o *lockedOrder) line(id uuid.UUID) (store.LockLinesRow, error) {
	for _, l := range o.lines {
		if l.ID == id {
			return l, nil
		}
	}
	return store.LockLinesRow{}, errOrderNotFound
}

// open refuses a change of an order whose table is closed.
func (o *lockedOrder) open() error {
	if o.row.VisitState.Valid && o.row.VisitState.String == "closed" {
		return errTableClosed
	}
	return nil
}

// atOrder runs one change of an order: under its table's lock when it has one,
// then the order and its lines.
func (s *Service) atOrder(ctx context.Context, scope db.Scope, orderID uuid.UUID, fn func(o *lockedOrder) error) error {
	rid := scope.RestaurantID
	return db.InRestaurantTx(ctx, s.Pool, scope, func(tx pgx.Tx) error {
		q := store.New(tx)
		table, err := q.OrderTable(ctx, store.OrderTableParams{RestaurantID: rid, ID: orderID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errOrderNotFound
		}
		if err != nil {
			return fmt.Errorf("find the order: %w", err)
		}
		now, ch := s.now(), newChanges()
		var st *tableState
		if table.Valid {
			row, err := q.LockTable(ctx, store.LockTableParams{RestaurantID: rid, ID: table.UUID})
			if err != nil {
				return fmt.Errorf("lock table: %w", err)
			}
			if !row.RemovedAt.Valid {
				if st, err = s.settleTable(ctx, tx, rid, row, now, ch); err != nil {
					return err
				}
			}
		}
		o := &lockedOrder{tx: tx, q: q, rid: rid, ch: ch, now: now}
		if o.row, err = q.LockOrder(ctx, store.LockOrderParams{RestaurantID: rid, ID: orderID}); err != nil {
			return fmt.Errorf("lock order: %w", err)
		}
		if o.lines, err = q.LockLines(ctx, store.LockLinesParams{RestaurantID: rid, OrderID: orderID}); err != nil {
			return fmt.Errorf("lock lines: %w", err)
		}
		if err := fn(o); err != nil {
			return err
		}
		if st != nil {
			if err := st.finish(ctx, now); err != nil {
				return err
			}
		}
		return ch.stamp(ctx, tx, rid)
	})
}

// Confirm confirms every dish of an order that waits for staff and sends it to
// the kitchen. Confirming twice changes nothing.
func (s *Service) Confirm(ctx context.Context, scope db.Scope, orderID uuid.UUID) error {
	return s.atOrder(ctx, scope, orderID, func(o *lockedOrder) error {
		if err := o.open(); err != nil {
			return err
		}
		if o.row.ConfirmedAt.Valid {
			return nil
		}
		if !slices.ContainsFunc(o.lines, func(l store.LockLinesRow) bool { return l.State == lineWaitingForStaff }) {
			return errNothingToConfirm
		}
		if err := o.q.SendLinesToKitchen(ctx, store.SendLinesToKitchenParams{RestaurantID: o.rid, OrderID: orderID}); err != nil {
			return fmt.Errorf("send to the kitchen: %w", err)
		}
		if err := o.q.SetConfirmed(ctx, store.SetConfirmedParams{
			RestaurantID: o.rid, ID: orderID, ConfirmedAt: tsOf(o.now), ConfirmedBy: nullID(scope.UserID)}); err != nil {
			return fmt.Errorf("confirm: %w", err)
		}
		if err := o.q.SetKitchenAt(ctx, store.SetKitchenAtParams{
			RestaurantID: o.rid, OrderIds: []uuid.UUID{orderID}, KitchenAt: tsOf(o.now)}); err != nil {
			return fmt.Errorf("note when the order reached the kitchen: %w", err)
		}
		o.ch.order(orderID)
		_, err := record(ctx, o.tx, o.rid, "order.confirmed", "order", orderID, map[string]any{"source": o.row.Source})
		return err
	})
}

// SetServed marks an order as served, or undoes the mark.
func (s *Service) SetServed(ctx context.Context, scope db.Scope, orderID uuid.UUID, served bool) error {
	return s.atOrder(ctx, scope, orderID, func(o *lockedOrder) error {
		if o.row.ServedAt.Valid == served {
			return nil
		}
		save := store.SetServedAtParams{RestaurantID: o.rid, ID: orderID}
		if served {
			if !slices.ContainsFunc(o.lines, func(l store.LockLinesRow) bool {
				return l.State == lineInKitchen || l.State == lineBeingMade || l.State == lineReady
			}) {
				return errNothingToServe
			}
			save.ServedAt, save.ServedBy = tsOf(o.now), nullID(scope.UserID)
			if err := o.keepContact(ctx, orderID); err != nil {
				return err
			}
		}
		if err := o.q.SetServedAt(ctx, save); err != nil {
			return fmt.Errorf("mark as served: %w", err)
		}
		o.ch.order(orderID)
		_, err := record(ctx, o.tx, o.rid, "order.served_changed", "order", orderID, map[string]any{"is_served": served})
		return err
	})
}

// keepContact keeps a takeaway customer's name for 30 days from now.
func (o *lockedOrder) keepContact(ctx context.Context, orderID uuid.UUID) error {
	if err := o.q.KeepContactUntil(ctx, store.KeepContactUntilParams{
		RestaurantID: o.rid, OrderID: orderID, DeleteAfter: tsOf(o.now.Add(contactKept))}); err != nil {
		return fmt.Errorf("keep the customer's name: %w", err)
	}
	return nil
}

// SetTakeaway marks pack of a line's portions to pack and the rest to eat in,
// which makes two lines when both are left (D-147). from is the line's
// quantity as the caller saw it.
func (s *Service) SetTakeaway(ctx context.Context, scope db.Scope, orderID, lineID uuid.UUID, from, pack int) error {
	return s.atOrder(ctx, scope, orderID, func(o *lockedOrder) error {
		if err := o.open(); err != nil {
			return err
		}
		l, err := o.line(lineID)
		if err != nil {
			return err
		}
		switch {
		case l.State == lineCancelled:
			return errAlreadyCancelled
		case l.State == lineBeingMade || l.State == lineReady:
			return errBeingMade
		case int(l.Quantity) != from:
			return errVersion
		case pack < 0 || pack > from:
			return invalidLine("quantity", "quantity_invalid")
		case (pack == 0 && !l.Takeaway) || (pack == from && l.Takeaway):
			return nil
		}
		set := store.SetLineParams{RestaurantID: o.rid, ID: lineID, Quantity: l.Quantity, Takeaway: pack == from}
		if pack > 0 && pack < from {
			set.Quantity = int32(from - pack) //nolint:gosec // G115: at most MaxLines.
			next := int32(0)
			for _, other := range o.lines {
				next = max(next, other.Position+1)
			}
			id := ids.New()
			if err := o.q.CopyLine(ctx, store.CopyLineParams{
				NewID: id, Position: next, Quantity: int32(pack), Takeaway: true, RestaurantID: o.rid, ID: lineID, //nolint:gosec // G115: at most MaxLines.
			}); err != nil {
				return fmt.Errorf("split the line: %w", err)
			}
			if err := o.q.CopyLineRequests(ctx, store.CopyLineRequestsParams{NewID: id, RestaurantID: o.rid, LineID: lineID}); err != nil {
				return fmt.Errorf("split the line's requests: %w", err)
			}
		}
		if err := o.q.SetLine(ctx, set); err != nil {
			return fmt.Errorf("mark to pack: %w", err)
		}
		o.ch.order(orderID)
		_, err = record(ctx, o.tx, o.rid, "order_line.takeaway_changed", "order_line", lineID,
			map[string]any{"order_id": orderID, "takeaway_quantity": pack})
		return err
	})
}

// CancelLine cancels one dish with a reason, if the restaurant's cancel
// setting lets the actor (D-126).
func (s *Service) CancelLine(ctx context.Context, scope db.Scope, a CancelActor, orderID, lineID uuid.UUID, r Reason) error {
	note := strings.TrimSpace(r.Note)
	switch {
	case !slices.Contains([]string{ReasonSoldOut, ReasonMistake, ReasonChanged, ReasonOther}, r.Code):
		return invalidLine("reason_code", "reason_code_invalid")
	case r.Code == ReasonOther && (note == "" || !plaintext.Valid(note, maxCancelNote)):
		return invalidLine("reason", "reason_required")
	case r.Code != ReasonOther && note != "":
		return invalidLine("reason", "reason_not_allowed")
	}
	return s.atOrder(ctx, scope, orderID, func(o *lockedOrder) error {
		if err := o.open(); err != nil {
			return err
		}
		l, err := o.line(lineID)
		if err != nil {
			return err
		}
		if l.State == lineCancelled {
			return errAlreadyCancelled
		}
		settings, err := LoadSettings(ctx, o.tx, o.rid)
		if err != nil {
			return err
		}
		if !mayCancel(settings.CancelRule, a, l.State, o.row.ServedAt.Valid) {
			return errCancelNotAllowed
		}
		if err := o.q.CancelLine(ctx, store.CancelLineParams{
			RestaurantID: o.rid, ID: lineID, CancelledBy: nullID(scope.UserID),
			CancelReason: pgtype.Text{String: r.Code, Valid: true}, CancelNote: pgtype.Text{String: note, Valid: note != ""},
		}); err != nil {
			return fmt.Errorf("cancel the dish: %w", err)
		}
		if err := o.keepContact(ctx, orderID); err != nil {
			return err
		}
		o.ch.order(orderID)
		_, err = record(ctx, o.tx, o.rid, "order_line.cancelled", "order_line", lineID,
			map[string]any{"order_id": orderID, "reason_code": r.Code})
		return err
	})
}

// MarkBeingMade stands in for the Kitchen screen at a test restaurant: it
// marks a dish that is in the kitchen as being made. tx is app_platform.
func MarkBeingMade(ctx context.Context, tx pgx.Tx, lineID uuid.UUID) error {
	q := store.New(tx)
	line, err := q.LineForKitchen(ctx, lineID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errOrderNotFound
	}
	if err != nil {
		return fmt.Errorf("find the dish: %w", err)
	}
	if line.Kind != "test" {
		return errors.New("only a test restaurant's dish can be marked")
	}
	if line.State != lineInKitchen {
		return fmt.Errorf("the dish is %s, not in the kitchen", line.State)
	}
	if err := q.SetBeingMade(ctx, store.SetBeingMadeParams{RestaurantID: line.RestaurantID, ID: lineID}); err != nil {
		return fmt.Errorf("mark the dish: %w", err)
	}
	ch := newChanges()
	ch.order(line.OrderID)
	return ch.stamp(ctx, tx, line.RestaurantID)
}
