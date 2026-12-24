package ordering

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/platform/plaintext"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

const (
	// MaxTables is the most tables one restaurant has.
	MaxTables     = 100
	maxLabelChars = 20
	codeLength    = 12
)

var (
	errTableNotFound = apperr.New(apperr.NotFound, "not_found", "No such table.")
	errLabelTaken    = apperr.New(apperr.Conflict, "label_taken", "Another table has this name.")
	errTooManyTables = apperr.New(apperr.Conflict, "too_many_tables", "A restaurant has at most 100 tables.")
	errTableInUse    = apperr.New(apperr.Conflict, "table_in_use", "Close the table before removing it.")
)

// Table is one table of a restaurant.
type Table struct {
	ID    uuid.UUID
	Label string
	Code  string // of its QR code
	URL   string // what the QR code holds
}

func (s *Service) table(id uuid.UUID, label, code string) Table {
	return Table{ID: id, Label: label, Code: code, URL: s.tableLink(code)}
}

// newCode is 60 random bits as 12 characters of lower-case base32.
func newCode() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("make a table code: %w", err)
	}
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))[:codeLength], nil
}

// cleanLabel trims a table name and checks it.
func cleanLabel(label string) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" || !plaintext.Valid(label, maxLabelChars) {
		return "", apperr.Invalid("validation", map[string]string{"label": "label_invalid"})
	}
	return label, nil
}

func labelTaken(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.ConstraintName == "dining_tables_label_uq"
}

// Tables lists the restaurant's tables by name.
func (s *Service) Tables(ctx context.Context, scope db.Scope) ([]Table, error) {
	var out []Table
	err := s.inRestaurant(ctx, scope, func(_ pgx.Tx, q *store.Queries) error {
		rows, err := q.ListTables(ctx, scope.RestaurantID)
		if err != nil {
			return fmt.Errorf("list tables: %w", err)
		}
		out = make([]Table, 0, len(rows))
		for _, r := range rows {
			out = append(out, s.table(r.ID, r.Label, r.QrCode))
		}
		return nil
	})
	return out, err
}

// Table reads one table.
func (s *Service) Table(ctx context.Context, scope db.Scope, id uuid.UUID) (Table, error) {
	var out Table
	err := s.inRestaurant(ctx, scope, func(_ pgx.Tx, q *store.Queries) error {
		r, err := q.GetTable(ctx, store.GetTableParams{RestaurantID: scope.RestaurantID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errTableNotFound
		}
		if err != nil {
			return fmt.Errorf("load table: %w", err)
		}
		out = s.table(r.ID, r.Label, r.QrCode)
		return nil
	})
	return out, err
}

// CreateTables adds a table for every name, all or none.
func (s *Service) CreateTables(ctx context.Context, scope db.Scope, a teamchange.Actor, labels []string) ([]Table, error) {
	if len(labels) == 0 || len(labels) > MaxTables {
		return nil, apperr.Invalid("validation", map[string]string{"labels": "labels_invalid"})
	}
	clean := make([]string, len(labels))
	for i, l := range labels {
		c, err := cleanLabel(l)
		if err != nil {
			return nil, err
		}
		clean[i] = c
	}
	rid := scope.RestaurantID
	var out []Table
	err := s.inRestaurant(ctx, scope, func(tx pgx.Tx, q *store.Queries) error {
		now := s.now()
		pass, err := teamPass(ctx, tx, rid, a, now)
		if err != nil {
			return err
		}
		have, err := q.CountTables(ctx, rid)
		if err != nil {
			return fmt.Errorf("count tables: %w", err)
		}
		if have+int64(len(clean)) > MaxTables {
			return errTooManyTables
		}
		if err := q.EnsureFeed(ctx, rid); err != nil {
			return fmt.Errorf("create the change counter: %w", err)
		}
		var first uuid.UUID
		for _, label := range clean {
			code, err := newCode()
			if err != nil {
				return err
			}
			id := ids.New()
			err = q.InsertTable(ctx, store.InsertTableParams{ID: id, RestaurantID: rid, Label: label, QrCode: code})
			if labelTaken(err) {
				return errLabelTaken
			}
			if err != nil {
				return fmt.Errorf("add table: %w", err)
			}
			event, err := record(ctx, tx, rid, "table.created", "dining_table", id, map[string]any{"table_id": id})
			if err != nil {
				return err
			}
			if first == uuid.Nil {
				first = event
			}
			out = append(out, s.table(id, label, code))
		}
		return tell(ctx, tx, rid, a, pass, first, teamchange.Detail{Fields: []string{"tables"}}, now)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// changeTable runs fn on a locked table that is not removed.
func (s *Service) changeTable(ctx context.Context, scope db.Scope, a teamchange.Actor, id uuid.UUID,
	fn func(tx pgx.Tx, q *store.Queries, t store.TableForUpdateRow, pass teamchange.Pass, now time.Time) error) error {
	return s.inRestaurant(ctx, scope, func(tx pgx.Tx, q *store.Queries) error {
		now := s.now()
		pass, err := teamPass(ctx, tx, scope.RestaurantID, a, now)
		if err != nil {
			return err
		}
		t, err := q.TableForUpdate(ctx, store.TableForUpdateParams{RestaurantID: scope.RestaurantID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errTableNotFound
		}
		if err != nil {
			return fmt.Errorf("lock table: %w", err)
		}
		return fn(tx, q, t, pass, now)
	})
}

// RenameTable changes a table's name.
func (s *Service) RenameTable(ctx context.Context, scope db.Scope, a teamchange.Actor, id uuid.UUID, label string) (Table, error) {
	label, err := cleanLabel(label)
	if err != nil {
		return Table{}, err
	}
	rid := scope.RestaurantID
	var out Table
	err = s.changeTable(ctx, scope, a, id, func(tx pgx.Tx, q *store.Queries, t store.TableForUpdateRow, pass teamchange.Pass, now time.Time) error {
		out = s.table(t.ID, label, t.QrCode)
		if t.Label == label {
			return nil
		}
		err := q.RenameTable(ctx, store.RenameTableParams{RestaurantID: rid, ID: id, Label: label})
		if labelTaken(err) {
			return errLabelTaken
		}
		if err != nil {
			return fmt.Errorf("rename table: %w", err)
		}
		event, err := record(ctx, tx, rid, "table.renamed", "dining_table", id, map[string]any{"table_id": id})
		if err != nil {
			return err
		}
		return tell(ctx, tx, rid, a, pass, event, teamchange.Detail{Fields: []string{"tables"}}, now)
	})
	return out, err
}

// RemoveTable takes a table out of use. Its QR code stops working and is never
// given to another table.
func (s *Service) RemoveTable(ctx context.Context, scope db.Scope, a teamchange.Actor, id uuid.UUID) error {
	rid := scope.RestaurantID
	return s.changeTable(ctx, scope, a, id, func(tx pgx.Tx, q *store.Queries, _ store.TableForUpdateRow, pass teamchange.Pass, now time.Time) error {
		// The table row is locked, so no visit can open meanwhile.
		inUse, err := q.TableHasVisit(ctx, store.TableHasVisitParams{RestaurantID: rid, TableID: id})
		if err != nil {
			return fmt.Errorf("check the table's visit: %w", err)
		}
		if inUse {
			return errTableInUse
		}
		// Phones may still wait there; nobody will let them in any more.
		ch := newChanges()
		st, err := s.settleTable(ctx, tx, rid, store.LockTableRow{ID: id}, now, ch)
		if err != nil {
			return err
		}
		if _, err := st.clearWaiting(ctx, "turned_away"); err != nil {
			return err
		}
		if err := st.finish(ctx, now); err != nil {
			return err
		}
		if err := ch.stamp(ctx, tx, rid); err != nil {
			return err
		}
		if err := q.RemoveTable(ctx, store.RemoveTableParams{
			RestaurantID: rid, ID: id, RemovedAt: pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return fmt.Errorf("remove table: %w", err)
		}
		event, err := record(ctx, tx, rid, "table.removed", "dining_table", id, map[string]any{"table_id": id})
		if err != nil {
			return err
		}
		return tell(ctx, tx, rid, a, pass, event, teamchange.Detail{Fields: []string{"tables"}}, now)
	})
}
