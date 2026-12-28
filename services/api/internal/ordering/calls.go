package ordering

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
)

var (
	errNotConnected = apperr.New(apperr.Conflict, "not_connected", "This phone is not connected to a table.")
	errCallNotFound = apperr.New(apperr.NotFound, "not_found", "Not found.")
)

// CallWaiter is a connected phone calling the waiter (D-124). A table has one
// open call at a time; calling again changes nothing.
func (s *Service) CallWaiter(ctx context.Context, d authz.DinerCaller) error {
	return s.dinerPhone(ctx, d, func(st *tableState, _ store.LockTableRow, self store.PhoneByKeyRow, now time.Time) error {
		if p := st.find(self.ID); p == nil || p.row.State != phoneConnected || st.visit == nil {
			return errNotConnected
		}
		latest, err := st.q.LatestCall(ctx, store.LatestCallParams{RestaurantID: st.rid, VisitID: st.visit.ID})
		switch {
		case err == nil && !latest.AnsweredAt.Valid:
			return nil
		case err != nil && !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("load the call: %w", err)
		}
		id := ids.New()
		if err := st.q.InsertCall(ctx, store.InsertCallParams{ID: id, RestaurantID: st.rid, VisitID: st.visit.ID, CalledAt: tsOf(now)}); err != nil {
			return fmt.Errorf("call the waiter: %w", err)
		}
		st.ch.call(id)
		_, err = record(ctx, st.tx, st.rid, "waiter_call.made", "waiter_call", id, map[string]any{"table_id": st.tableID})
		return err
	})
}

// AnswerCall is a staff member on the way to a table that called.
func (s *Service) AnswerCall(ctx context.Context, scope db.Scope, callID uuid.UUID) error {
	rid := scope.RestaurantID
	return db.InRestaurantTx(ctx, s.Pool, scope, func(tx pgx.Tx) error {
		tableID, err := store.New(tx).CallTable(ctx, store.CallTableParams{RestaurantID: rid, ID: callID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errCallNotFound
		}
		if err != nil {
			return fmt.Errorf("find the call: %w", err)
		}
		return s.atTable(ctx, tx, rid, tableID, func(st *tableState, _ store.LockTableRow, now time.Time) error {
			n, err := st.q.AnswerCall(ctx, store.AnswerCallParams{RestaurantID: rid, ID: callID, AnsweredAt: tsOf(now), AnsweredBy: nullID(scope.UserID)})
			if err != nil {
				return fmt.Errorf("answer the call: %w", err)
			}
			if n == 0 {
				return nil // a colleague was faster, or the table closed
			}
			st.ch.call(callID)
			_, err = record(ctx, tx, rid, "waiter_call.answered", "waiter_call", callID, map[string]any{"table_id": tableID})
			return err
		})
	})
}
