package ordering

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
)

// The times and limits of phones waiting at a table (D-170, D-171).
const (
	// pinWait is how long a phone waits for a PIN before its order is dropped.
	pinWait = 15 * time.Minute
	// questionWait is how long the main phone has to answer.
	questionWait = 30 * time.Second
	// maxWaitingForPIN is the most phones of one table that wait for a PIN.
	maxWaitingForPIN = 4
)

// The states of a diner's phone.
const (
	phoneWaiting   = "waiting_for_pin"
	phoneAsking    = "asking_main_phone"
	phoneConnected = "connected"
	phoneExpired   = "expired"
	phoneTurned    = "turned_away"
	phoneRefused   = "refused"
	phoneRemoved   = "removed"
	phoneEnded     = "ended"
)

// lockTable locks the table for the transaction. Every change at a table
// starts here.
func lockTable(ctx context.Context, tx pgx.Tx, rid, tableID uuid.UUID) (store.LockTableRow, error) {
	row, err := store.New(tx).LockTable(ctx, store.LockTableParams{RestaurantID: rid, ID: tableID})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.RemovedAt.Valid) {
		return store.LockTableRow{}, errTableNotFound
	}
	if err != nil {
		return store.LockTableRow{}, fmt.Errorf("lock table: %w", err)
	}
	return row, nil
}

// changes collects the rows a transaction changed, so that stamp gives them
// one new number of the restaurant's feed.
type changes struct {
	visits, devices, orders, calls map[uuid.UUID]bool
}

func newChanges() *changes {
	return &changes{visits: map[uuid.UUID]bool{}, devices: map[uuid.UUID]bool{},
		orders: map[uuid.UUID]bool{}, calls: map[uuid.UUID]bool{}}
}

func (c *changes) visit(id uuid.UUID)  { c.visits[id] = true }
func (c *changes) device(id uuid.UUID) { c.devices[id] = true }
func (c *changes) order(id uuid.UUID)  { c.orders[id] = true }
func (c *changes) call(id uuid.UUID)   { c.calls[id] = true }

func keys(m map[uuid.UUID]bool) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(m))
	for id := range m {
		out = append(out, id)
	}
	return out
}

// stamp numbers the changed rows. It is the last write of a transaction: the
// lock on the restaurant's feed row makes the numbers visible in order, so a
// screen that asks for what is newer never misses a change.
func (c *changes) stamp(ctx context.Context, tx pgx.Tx, rid uuid.UUID) error {
	if len(c.visits)+len(c.devices)+len(c.orders)+len(c.calls) == 0 {
		return nil
	}
	q := store.New(tx)
	n, err := q.BumpFeed(ctx, rid)
	if err != nil {
		return fmt.Errorf("number the change: %w", err)
	}
	if len(c.visits) > 0 {
		if err := q.StampVisits(ctx, store.StampVisitsParams{ChangeNo: n, RestaurantID: rid, Ids: keys(c.visits)}); err != nil {
			return fmt.Errorf("number visits: %w", err)
		}
	}
	if len(c.devices) > 0 {
		if err := q.StampPhones(ctx, store.StampPhonesParams{ChangeNo: n, RestaurantID: rid, Ids: keys(c.devices)}); err != nil {
			return fmt.Errorf("number phones: %w", err)
		}
	}
	if len(c.orders) > 0 {
		if err := q.StampOrders(ctx, store.StampOrdersParams{ChangeNo: n, RestaurantID: rid, Ids: keys(c.orders)}); err != nil {
			return fmt.Errorf("number orders: %w", err)
		}
	}
	if len(c.calls) > 0 {
		if err := q.StampCalls(ctx, store.StampCallsParams{ChangeNo: n, RestaurantID: rid, Ids: keys(c.calls)}); err != nil {
			return fmt.Errorf("number calls: %w", err)
		}
	}
	return nil
}

// phone is one waiting or connected phone of a table, as settle works on it.
type phone struct {
	row     store.TablePhonesRow
	changed bool
}

func (p *phone) set(state string) { p.row.State, p.changed = state, true }

func (p *phone) waiting() bool {
	return p.row.State == phoneWaiting || p.row.State == phoneAsking
}

// tableState is the phones and the visit of one locked table.
type tableState struct {
	tableID uuid.UUID
	visit   *store.CurrentVisitRow // nil: no open visit
	phones  []*phone               // oldest waiting first
	tx      pgx.Tx
	q       *store.Queries
	rid     uuid.UUID
	ch      *changes
	pinKey  []byte
}

// settle applies what time has done at a locked table: a phone that waited 15
// minutes expires, a question nobody answered in 30 seconds goes to the PIN,
// the next phone is asked, and the main phone has a successor. It runs in
// every table transaction, before and after the change itself.
//
// The due events are applied in the order of their times, so a table nobody
// touched for an hour ends as one settled every second.
func (s *Service) settle(ctx context.Context, tx pgx.Tx, rid uuid.UUID, t store.LockTableRow, now time.Time, ch *changes) error {
	_, err := s.settleTable(ctx, tx, rid, t, now, ch)
	return err
}

// settleTable is settle that returns the table's visit and phones for the
// change that follows.
func (s *Service) settleTable(ctx context.Context, tx pgx.Tx, rid uuid.UUID, t store.LockTableRow, now time.Time, ch *changes) (*tableState, error) {
	st, err := loadTable(ctx, tx, rid, t.ID, ch)
	if err != nil {
		return nil, err
	}
	st.pinKey = s.Keys.TablePIN
	// What time does is the system's doing, whoever's request noticed it.
	system := audit.WithActor(ctx, audit.Actor{Kind: "system"})
	for {
		at, p, expiry := st.nextDue(now)
		if p == nil {
			break
		}
		if expiry {
			err = st.drop(system, p, phoneExpired, "no_pin")
		} else {
			err = st.toPIN(system, p, at)
		}
		if err != nil {
			return nil, err
		}
		if err := st.arrange(system, at); err != nil {
			return nil, err
		}
	}
	return st, st.finish(ctx, now)
}

// finish arranges the table after a change and writes the phones it moved.
func (st *tableState) finish(ctx context.Context, now time.Time) error {
	if err := st.arrange(audit.WithActor(ctx, audit.Actor{Kind: "system"}), now); err != nil {
		return err
	}
	return st.save(ctx)
}

// atTable runs one change at a table: it locks the table, applies what time
// has done, runs fn, arranges the table again and numbers what changed.
func (s *Service) atTable(ctx context.Context, tx pgx.Tx, rid, tableID uuid.UUID, fn func(st *tableState, table store.LockTableRow, now time.Time) error) error {
	table, err := lockTable(ctx, tx, rid, tableID)
	if err != nil {
		return err
	}
	now, ch := s.now(), newChanges()
	st, err := s.settleTable(ctx, tx, rid, table, now, ch)
	if err != nil {
		return err
	}
	if err := fn(st, table, now); err != nil {
		return err
	}
	if err := st.finish(ctx, now); err != nil {
		return err
	}
	return ch.stamp(ctx, tx, rid)
}

func loadTable(ctx context.Context, tx pgx.Tx, rid, tableID uuid.UUID, ch *changes) (*tableState, error) {
	st := &tableState{tableID: tableID, tx: tx, q: store.New(tx), rid: rid, ch: ch}
	visit, err := st.q.CurrentVisit(ctx, store.CurrentVisitParams{RestaurantID: rid, TableID: tableID})
	switch {
	case err == nil:
		st.visit = &visit
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("load the visit: %w", err)
	}
	rows, err := st.q.TablePhones(ctx, store.TablePhonesParams{RestaurantID: rid, TableID: tableID})
	if err != nil {
		return nil, fmt.Errorf("load the phones: %w", err)
	}
	for _, row := range rows {
		st.phones = append(st.phones, &phone{row: row})
	}
	slices.SortStableFunc(st.phones, func(a, b *phone) int {
		return a.row.WaitingSince.Time.Compare(b.row.WaitingSince.Time)
	})
	return st, nil
}

// nextDue is the earliest event that is due by now: a waiting phone's expiry
// or the end of the open question. An expiry wins a tie.
func (st *tableState) nextDue(now time.Time) (at time.Time, due *phone, expiry bool) {
	consider := func(t time.Time, p *phone, isExpiry bool) {
		if t.After(now) || (due != nil && (t.After(at) || (t.Equal(at) && !isExpiry))) {
			return
		}
		at, due, expiry = t, p, isExpiry
	}
	for _, p := range st.phones {
		if !p.waiting() {
			continue
		}
		consider(p.row.WaitingSince.Time.Add(pinWait), p, true)
		if p.row.State == phoneAsking && p.row.AskedAt.Valid {
			consider(p.row.AskedAt.Time.Add(questionWait), p, false)
		}
	}
	return at, due, expiry
}

func (st *tableState) countWaiting() int {
	n := 0
	for _, p := range st.phones {
		if p.row.State == phoneWaiting {
			n++
		}
	}
	return n
}

// countAsking counts the phones queued for the main phone's answer.
func (st *tableState) countAsking() int {
	n := 0
	for _, p := range st.phones {
		if p.row.State == phoneAsking {
			n++
		}
	}
	return n
}

// toPIN moves a phone from the main phone's question to waiting for a PIN, or
// turns it away when four already wait. It waits from at.
func (st *tableState) toPIN(ctx context.Context, p *phone, at time.Time) error {
	if st.countWaiting() >= maxWaitingForPIN {
		return st.drop(ctx, p, phoneTurned, "turned_away")
	}
	st.assignRound(p)
	p.row.WaitingSince = pgtype.Timestamptz{Time: at, Valid: true}
	// AskedAt stays: the main phone may still say Yes (question).
	p.set(phoneWaiting)
	return nil
}

// drop ends a phone's wait and cancels what it sent.
func (st *tableState) drop(ctx context.Context, p *phone, state, reason string) error {
	p.row.AskedAt = pgtype.Timestamptz{}
	p.set(state)
	lines, err := st.q.CancelWaitingLines(ctx, store.CancelWaitingLinesParams{
		RestaurantID: st.rid, DeviceID: uuid.NullUUID{UUID: p.row.ID, Valid: true},
		Reason: pgtype.Text{String: reason, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("cancel the waiting order: %w", err)
	}
	for _, l := range lines {
		st.ch.order(l.OrderID)
		if _, err := record(ctx, st.tx, st.rid, "order_line.cancelled", "order_line", l.ID,
			map[string]any{"order_id": l.OrderID, "reason_code": reason}); err != nil {
			return err
		}
	}
	if state == phoneExpired {
		if _, err := record(ctx, st.tx, st.rid, "table_phone.expired", "table_phone", p.row.ID,
			map[string]any{"table_id": st.tableID}); err != nil {
			return err
		}
	}
	return nil
}

// arrange keeps the table whole at the time at: a visit with connected phones
// has a main phone, one waiting phone at a time is asked for on it, and with
// no connected phone the queue waits for a PIN.
func (st *tableState) arrange(ctx context.Context, at time.Time) error {
	main, err := st.mainPhone(ctx)
	if err != nil {
		return err
	}
	if main == nil {
		for _, p := range st.phones {
			if p.row.State != phoneAsking {
				continue
			}
			// It keeps the time it has waited since.
			since := p.row.WaitingSince.Time
			if err := st.toPIN(ctx, p, since); err != nil {
				return err
			}
		}
		return nil
	}
	var next *phone
	for _, p := range st.phones {
		if p.row.State != phoneAsking {
			continue
		}
		if p.row.AskedAt.Valid {
			return nil // one question at a time
		}
		if next == nil {
			next = p
		}
	}
	if next != nil {
		asked := at
		if next.row.WaitingSince.Time.After(asked) {
			asked = next.row.WaitingSince.Time
		}
		next.row.AskedAt = pgtype.Timestamptz{Time: asked, Valid: true}
		next.changed = true
	}
	return nil
}

// mainPhone returns the visit's main phone, naming the longest connected one
// when there is none. Nil: no phone is connected.
func (st *tableState) mainPhone(ctx context.Context) (*phone, error) {
	if st.visit == nil {
		return nil, nil
	}
	var oldest *phone
	for _, p := range st.phones {
		if p.row.State != phoneConnected {
			continue
		}
		if st.visit.MainPhoneID.Valid && p.row.ID == st.visit.MainPhoneID.UUID {
			return p, nil
		}
		if oldest == nil || p.row.ConnectedAt.Time.Before(oldest.row.ConnectedAt.Time) {
			oldest = p
		}
	}
	id := uuid.NullUUID{}
	if oldest != nil {
		id = uuid.NullUUID{UUID: oldest.row.ID, Valid: true}
	}
	if id == st.visit.MainPhoneID {
		return oldest, nil
	}
	if err := st.q.SetMainPhone(ctx, store.SetMainPhoneParams{RestaurantID: st.rid, ID: st.visit.ID, MainPhoneID: id}); err != nil {
		return nil, fmt.Errorf("set the main phone: %w", err)
	}
	st.visit.MainPhoneID = id
	st.ch.visit(st.visit.ID)
	if oldest != nil {
		if _, err := record(ctx, st.tx, st.rid, "table_phone.main_changed", "table_phone", oldest.row.ID,
			map[string]any{"table_id": st.tableID}); err != nil {
			return nil, err
		}
	}
	return oldest, nil
}

// save writes the phones settle changed.
func (st *tableState) save(ctx context.Context) error {
	for _, p := range st.phones {
		if !p.changed {
			continue
		}
		if err := st.q.SetPhone(ctx, store.SetPhoneParams{
			RestaurantID: st.rid, ID: p.row.ID, State: p.row.State, PinRound: p.row.PinRound,
			WaitingSince: p.row.WaitingSince, AskedAt: p.row.AskedAt,
		}); err != nil {
			return fmt.Errorf("save a phone: %w", err)
		}
		st.ch.device(p.row.ID)
		p.changed = false
	}
	return nil
}
