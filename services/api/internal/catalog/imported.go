package catalog

// What the upload of a printed menu adds (D-137), inside the caller's
// transaction. The caller has passed the gate with p.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/catalog/store"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// SectionName is one category of the menu.
type SectionName struct {
	ID   uuid.UUID
	Name string
}

// LockSections locks the restaurant's menu, creating it on the first write,
// and returns its unarchived categories in order.
func (s *Service) LockSections(ctx context.Context, tx pgx.Tx, rid uuid.UUID) ([]SectionName, error) {
	q := store.New(tx)
	if _, err := ensureMenu(ctx, q, rid); err != nil {
		return nil, err
	}
	rows, err := q.ListMenuCategories(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("list the categories: %w", err)
	}
	out := make([]SectionName, len(rows))
	for i, r := range rows {
		out[i] = SectionName{ID: r.ID, Name: r.NameEn}
	}
	return out, nil
}

// AddSection is CreateCategory inside the caller's transaction.
func (s *Service) AddSection(ctx context.Context, tx pgx.Tx, p teamchange.Pass, rid uuid.UUID, a Actor, name string) (uuid.UUID, error) {
	clean, err := ValidateCategoryName(name)
	if err != nil {
		return uuid.Nil, s.invalid(ctx, "category", err)
	}
	c, _, err := s.insertCategory(ctx, tx, p, rid, a, clean)
	return c.ID, err
}

// AddItem is CreateItem inside the caller's transaction, for an item of an
// upload. The prices it returns are the ones stored.
func (s *Service) AddItem(ctx context.Context, tx pgx.Tx, p teamchange.Pass, rid uuid.UUID, a Actor, in ItemInput) (MenuItem, error) {
	prices, c, err := s.checkItem(ctx, a, in)
	if err != nil {
		return MenuItem{}, err
	}
	out, _, err := s.insertItem(ctx, tx, p, rid, a, in, prices, c, viaImport)
	return out, err
}
