package ordering

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// openWithoutTable is how long an order without a table stays on the live
// page. Bills and payments closes it for good.
const openWithoutTable = 24 * time.Hour

// LiveView is what the live orders page shows: with since = 0 everything that
// is open, else what changed since then, closed things included, so the page
// drops them. It holds no PIN and no phone's key.
type LiveView struct {
	ChangeNo int64       `json:"change_no"`
	Now      time.Time   `json:"now"`
	Tables   []TableCard `json:"tables"`
	Orders   []OrderCard `json:"orders"`
	Calls    []CallCard  `json:"calls"`
	// KitchenSilentSince is when the kitchen screen last asked, set while staff
	// should be told that it stopped answering.
	KitchenSilentSince *time.Time `json:"kitchen_silent_since,omitempty"`
}

// TableCard is a table with its open visit and its phones. A card with neither
// is a table that became free.
type TableCard struct {
	TableID uuid.UUID   `json:"table_id"`
	Label   string      `json:"label"`
	Visit   *VisitCard  `json:"visit,omitempty"`
	Phones  []PhoneCard `json:"phones"`
}

// VisitCard is an open visit.
type VisitCard struct {
	ID       uuid.UUID `json:"id"`
	OpenedAt time.Time `json:"opened_at"`
}

// PhoneCard is a phone as staff see it: where it stands, never its PIN.
type PhoneCard struct {
	ID            uuid.UUID  `json:"id"`
	State         string     `json:"state"`
	IsMain        bool       `json:"is_main"`
	WaitingSince  *time.Time `json:"waiting_since,omitempty"`
	ConnectedAt   *time.Time `json:"connected_at,omitempty"`
	StaffCalled   bool       `json:"staff_called"`
	StaffOnTheWay bool       `json:"staff_on_the_way"`
}

// OrderCard is one order with its dishes. Closed: nothing is left to do with it.
type OrderCard struct {
	ID           uuid.UUID  `json:"id"`
	Source       string     `json:"source"`
	TableID      *uuid.UUID `json:"table_id,omitempty"`
	TableLabel   string     `json:"table_label,omitempty"`
	CustomerName string     `json:"customer_name,omitempty"`
	PhoneID      *uuid.UUID `json:"phone_id,omitempty"`
	PlacedAt     time.Time  `json:"placed_at"`
	ConfirmedAt  *time.Time `json:"confirmed_at,omitempty"`
	ServedAt     *time.Time `json:"served_at,omitempty"`
	Closed       bool       `json:"closed"`
	Lines        []LiveLine `json:"lines"`
}

// LiveLine is one dish. CanCancel says whether the person asking may cancel it
// now; the server checks again when they do.
type LiveLine struct {
	ID           uuid.UUID           `json:"id"`
	Names        map[string]LineName `json:"names"`
	Quantity     int32               `json:"quantity"`
	UnitPaise    int64               `json:"unit_paise"`
	Takeaway     bool                `json:"takeaway"`
	State        string              `json:"state"`
	Requests     []Choice            `json:"requests"`
	Note         string              `json:"note,omitempty"`
	CancelReason string              `json:"cancel_reason,omitempty"`
	CancelNote   string              `json:"cancel_note,omitempty"`
	CanCancel    bool                `json:"can_cancel"`
}

// CallCard is a call for the waiter.
type CallCard struct {
	ID         uuid.UUID `json:"id"`
	TableID    uuid.UUID `json:"table_id"`
	TableLabel string    `json:"table_label"`
	CalledAt   time.Time `json:"called_at"`
	Answered   bool      `json:"answered"`
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func idPtr(id uuid.NullUUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	return &id.UUID
}

// Live answers the live orders page. What time has done is applied first, then
// everything is read at one moment.
func (s *Service) Live(ctx context.Context, scope db.Scope, a CancelActor, since int64) (LiveView, error) {
	if err := db.InRestaurantTx(ctx, s.Pool, scope, func(tx pgx.Tx) error {
		return s.settleOverdue(ctx, tx, scope.RestaurantID)
	}); err != nil {
		return LiveView{}, err
	}
	out := LiveView{Now: s.now(), Tables: []TableCard{}, Orders: []OrderCard{}, Calls: []CallCard{}}
	err := db.InRestaurantSnapshotTx(ctx, s.Pool, scope, func(tx pgx.Tx) error {
		rid, q := scope.RestaurantID, store.New(tx)
		n, err := q.FeedNumber(ctx, rid)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read the change number: %w", err)
		}
		out.ChangeNo = n
		// Time alone makes a screen silent, so it is told with every answer.
		if out.KitchenSilentSince, err = silentKitchen(ctx, q, rid, out.Now); err != nil {
			return err
		}
		if since > n {
			since = 0 // a number from before a restore: send everything
		}
		if since != 0 && since == n {
			return nil
		}
		if err := liveTables(ctx, q, rid, since, &out); err != nil {
			return err
		}
		settings, err := LoadSettings(ctx, tx, rid)
		if err != nil {
			return err
		}
		if err := liveOrders(ctx, tx, rid, since, settings.CancelRule, a, &out); err != nil {
			return err
		}
		calls, err := q.LiveCalls(ctx, store.LiveCallsParams{RestaurantID: rid, Since: since})
		if err != nil {
			return fmt.Errorf("load the calls: %w", err)
		}
		for _, c := range calls {
			out.Calls = append(out.Calls, CallCard{ID: c.ID, TableID: c.TableID, TableLabel: c.TableLabel,
				CalledAt: c.CalledAt.Time, Answered: c.AnsweredAt.Valid})
		}
		return nil
	})
	return out, err
}

// settleOverdue applies what time has done at the tables where something is
// due, so a screen never shows a phone past its time.
func (s *Service) settleOverdue(ctx context.Context, tx pgx.Tx, rid uuid.UUID) error {
	q, now := store.New(tx), s.now()
	tables, err := q.OverdueTables(ctx, store.OverdueTablesParams{
		RestaurantID: rid, Expired: tsOf(now.Add(-pinWait)), Asked: tsOf(now.Add(-questionWait))})
	if err != nil {
		return fmt.Errorf("find overdue phones: %w", err)
	}
	ch := newChanges()
	for _, id := range tables {
		row, err := lockTable(ctx, tx, rid, id)
		if errors.Is(err, errTableNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := s.settleTable(ctx, tx, rid, row, now, ch); err != nil {
			return err
		}
	}
	return ch.stamp(ctx, tx, rid)
}

func liveTables(ctx context.Context, q *store.Queries, rid uuid.UUID, since int64, out *LiveView) error {
	ids, err := q.LiveTableIDs(ctx, store.LiveTableIDsParams{RestaurantID: rid, Since: since})
	if err != nil {
		return fmt.Errorf("find the tables: %w", err)
	}
	if len(ids) == 0 {
		return nil
	}
	tables, err := q.LiveTables(ctx, store.LiveTablesParams{RestaurantID: rid, Ids: ids})
	if err != nil {
		return fmt.Errorf("load the tables: %w", err)
	}
	visits, err := q.LiveVisits(ctx, store.LiveVisitsParams{RestaurantID: rid, TableIds: ids})
	if err != nil {
		return fmt.Errorf("load the visits: %w", err)
	}
	phones, err := q.LivePhones(ctx, store.LivePhonesParams{RestaurantID: rid, TableIds: ids})
	if err != nil {
		return fmt.Errorf("load the phones: %w", err)
	}
	cards := map[uuid.UUID]*TableCard{}
	for _, t := range tables {
		out.Tables = append(out.Tables, TableCard{TableID: t.ID, Label: t.Label, Phones: []PhoneCard{}})
	}
	for i := range out.Tables {
		cards[out.Tables[i].TableID] = &out.Tables[i]
	}
	main := map[uuid.UUID]bool{}
	for _, v := range visits {
		if c := cards[v.TableID]; c != nil {
			c.Visit = &VisitCard{ID: v.ID, OpenedAt: v.OpenedAt.Time}
			if v.MainPhoneID.Valid {
				main[v.MainPhoneID.UUID] = true
			}
		}
	}
	for _, p := range phones {
		c := cards[p.TableID]
		if c == nil {
			continue
		}
		card := PhoneCard{ID: p.ID, State: p.State, IsMain: main[p.ID], ConnectedAt: timePtr(p.ConnectedAt)}
		if p.State != phoneConnected {
			card.WaitingSince = timePtr(p.WaitingSince)
			card.StaffCalled, card.StaffOnTheWay = p.StaffCalledAt.Valid, p.StaffAnsweredAt.Valid
		}
		c.Phones = append(c.Phones, card)
	}
	return nil
}

func liveOrders(ctx context.Context, tx pgx.Tx, rid uuid.UUID, since int64, rule string, a CancelActor, out *LiveView) error {
	q := store.New(tx)
	orders, err := q.LiveOrders(ctx, store.LiveOrdersParams{RestaurantID: rid, Since: since, DayAgo: tsOf(out.Now.Add(-openWithoutTable))})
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
	lines, err := q.LiveLines(ctx, store.LiveLinesParams{RestaurantID: rid, OrderIds: ids})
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
	ofOrder := map[uuid.UUID][]store.LiveLinesRow{}
	for _, l := range lines {
		ofOrder[l.OrderID] = append(ofOrder[l.OrderID], l)
	}
	for _, o := range orders {
		served := o.ServedAt.Valid
		card := OrderCard{ID: o.ID, Source: o.Source, TableID: idPtr(o.TableID), TableLabel: o.TableLabel.String,
			CustomerName: o.CustomerName.String, PhoneID: idPtr(o.DeviceID), PlacedAt: o.PlacedAt.Time,
			ConfirmedAt: timePtr(o.ConfirmedAt), ServedAt: timePtr(o.ServedAt), Lines: []LiveLine{}}
		live, waiting := false, false
		for _, l := range ofOrder[o.ID] {
			line := LiveLine{ID: l.ID, Quantity: l.Quantity, UnitPaise: l.UnitPaise, Takeaway: l.Takeaway, State: l.State,
				Requests: []Choice{}, Note: l.RequestNote.String, CancelReason: l.CancelReason.String, CancelNote: l.CancelNote.String,
				CanCancel: l.State != lineCancelled && mayCancel(rule, a, l.State, served)}
			if r := chosen[l.ID]; r != nil {
				line.Requests = r
			}
			if err := json.Unmarshal(l.Names, &line.Names); err != nil {
				return fmt.Errorf("read a dish's names: %w", err)
			}
			live = live || l.State != lineCancelled
			waiting = waiting || l.State == lineWaitingForTable
			card.Lines = append(card.Lines, line)
		}
		switch {
		case o.VisitState.Valid: // at an open or closed table
			card.Closed = o.VisitState.String == "closed"
		case o.TableID.Valid: // of a phone not yet let in
			card.Closed = !waiting
		default:
			card.Closed = !live || o.PlacedAt.Time.Before(out.Now.Add(-openWithoutTable))
		}
		if since == 0 && card.Closed {
			continue
		}
		out.Orders = append(out.Orders, card)
	}
	return nil
}
