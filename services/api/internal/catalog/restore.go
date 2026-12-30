package catalog

// The categories and dishes of an earlier version of the live menu, put back
// (D-197).

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/catalog/store"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// Restorer is publishing.Menu.
type Restorer struct{}

var _ publishing.Menu = Restorer{}

// restoring is one restore of a menu's categories and dishes.
type restoring struct {
	tx                    pgx.Tx
	q                     *store.Queries
	rid                   uuid.UUID
	reviews, translations []uuid.UUID // the locked requests
	categories            map[uuid.UUID]store.LockAllCategoriesRow
	items                 map[uuid.UUID]store.LockAllItemsRow
	now                   time.Time
}

// Restore implements publishing.Menu. A dish that was never live stays as it
// is, and so does the category that holds it.
func (Restorer) Restore(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, l publishing.Layout, now time.Time) (
	[]uuid.UUID, error,
) {
	ctx = auditCtx(ctx, a)
	r := &restoring{tx: tx, q: store.New(tx), rid: rid, now: now}
	if err := r.lock(ctx); err != nil {
		return nil, err
	}
	// What was added since goes first, and a category only after the dishes
	// moved: then it is known whether it holds any.
	if err := r.archiveDishes(ctx, l.Dishes); err != nil {
		return nil, err
	}
	if err := r.restoreCategories(ctx, l.Categories); err != nil {
		return nil, err
	}
	if err := r.restoreDishes(ctx, l.Dishes); err != nil {
		return nil, err
	}
	return r.reviews, r.archiveCategories(ctx, l.Categories)
}

// lock takes the open requests, the menu, the categories and the dishes, the
// archived ones included, in the lock order.
func (r *restoring) lock(ctx context.Context) error {
	categories, err := r.q.CategoryIDs(ctx, r.rid)
	if err != nil {
		return fmt.Errorf("list the categories: %w", err)
	}
	items, err := r.q.ItemIDs(ctx, r.rid)
	if err != nil {
		return fmt.Errorf("list the dishes: %w", err)
	}
	if r.reviews, err = content.LockRequestsOfItems(ctx, r.tx, r.rid, items); err != nil {
		return err
	}
	if r.translations, err = content.LockTranslationRequests(ctx, r.tx, r.rid, items, categories); err != nil {
		return err
	}
	if _, err := r.q.LockDefaultMenu(ctx, r.rid); err != nil {
		return fmt.Errorf("lock the menu: %w", err)
	}
	lockedCategories, err := r.q.LockAllCategories(ctx, r.rid)
	if err != nil {
		return fmt.Errorf("lock the categories: %w", err)
	}
	r.categories = make(map[uuid.UUID]store.LockAllCategoriesRow, len(lockedCategories))
	for _, c := range lockedCategories {
		r.categories[c.ID] = c
	}
	lockedItems, err := r.q.LockAllItems(ctx, r.rid)
	if err != nil {
		return fmt.Errorf("lock the dishes: %w", err)
	}
	r.items = make(map[uuid.UUID]store.LockAllItemsRow, len(lockedItems))
	for _, i := range lockedItems {
		r.items[i.ID] = i
	}
	return nil
}

func (r *restoring) record(ctx context.Context, event, target string, id uuid.UUID, payload map[string]any) error {
	_, err := audit.Record(ctx, r.tx, audit.Event{Name: event, RestaurantID: r.rid, TargetType: target, TargetID: id,
		Payload: payload})
	return err
}

// archiveDishes archives the dishes of the live menu that the version lacks, as
// ArchiveItem does.
func (r *restoring) archiveDishes(ctx context.Context, held []publishing.DishPlace) error {
	keep := make(map[uuid.UUID]bool, len(held))
	for _, d := range held {
		keep[d.ID] = true
	}
	for id, i := range r.items {
		if i.Archived || !i.Approved || keep[id] {
			continue
		}
		if err := r.q.ArchiveItem(ctx, store.ArchiveItemParams{RestaurantID: r.rid, ID: id, Now: ts(r.now)}); err != nil {
			return fmt.Errorf("archive dish: %w", err)
		}
		if err := r.record(ctx, "item.archived", "item", id, map[string]any{}); err != nil {
			return err
		}
		if err := content.SetAsideTargetsOfItem(ctx, r.tx, r.rid, id, r.reviews, r.now); err != nil {
			return err
		}
	}
	return nil
}

// restoreCategories gives the categories of the version their names and order,
// and brings back the archived ones.
func (r *restoring) restoreCategories(ctx context.Context, held []publishing.CategoryPlace) error {
	moved := 0
	for _, want := range held {
		cur, ok := r.categories[want.ID]
		if !ok {
			return fmt.Errorf("catalog: the version names a category that is not there: %s", want.ID)
		}
		if cur.Archived {
			if err := r.q.UnarchiveCategory(ctx, store.UnarchiveCategoryParams{RestaurantID: r.rid, ID: want.ID, NameEn: want.Name,
				SortOrder: want.SortOrder, Now: ts(r.now)}); err != nil {
				return fmt.Errorf("bring back a category: %w", err)
			}
			if err := r.record(ctx, "category.restored", "category", want.ID, map[string]any{"fields_changed": []string{}}); err != nil {
				return err
			}
		} else {
			if cur.NameEn != want.Name {
				if err := r.q.RenameCategory(ctx, store.RenameCategoryParams{RestaurantID: r.rid, ID: want.ID, NameEn: want.Name,
					Now: ts(r.now)}); err != nil {
					return fmt.Errorf("rename category: %w", err)
				}
				if err := r.record(ctx, "category.updated", "category", want.ID,
					map[string]any{"fields_changed": []string{"name"}}); err != nil {
					return err
				}
			}
			if cur.SortOrder != want.SortOrder {
				moved++
				if err := r.q.SetCategoryOrder(ctx, store.SetCategoryOrderParams{RestaurantID: r.rid, ID: want.ID,
					SortOrder: want.SortOrder, Now: ts(r.now)}); err != nil {
					return fmt.Errorf("set category position: %w", err)
				}
			}
		}
		if cur.NameEn != want.Name {
			if err := r.outdate(ctx, want); err != nil {
				return err
			}
		}
	}
	if moved == 0 {
		return nil
	}
	menu, err := r.q.LockDefaultMenu(ctx, r.rid)
	if err != nil {
		return fmt.Errorf("lock the menu: %w", err)
	}
	return r.record(ctx, "category.reordered", "menu", menu, map[string]any{"moved_count": moved})
}

// outdate moves the translations of a category's earlier name, as
// RenameCategory does (D-111).
func (r *restoring) outdate(ctx context.Context, c publishing.CategoryPlace) error {
	waiting, err := translation.MarkOutdated(ctx, r.tx, r.rid, translation.Subject{Type: translation.SubjectCategory, ID: c.ID},
		translation.SourceHash(translation.Text{Name: c.Name}), nil, r.now)
	if err != nil {
		return err
	}
	return content.SetAsideTranslations(ctx, r.tx, r.rid, waiting, r.translations, content.DecisionSourceChanged, r.now)
}

// restoreDishes puts the dishes of the version in its categories and order, and
// brings back the archived ones. Their marks and visibility stay today's.
func (r *restoring) restoreDishes(ctx context.Context, held []publishing.DishPlace) error {
	for _, want := range held {
		cur, ok := r.items[want.ID]
		if !ok {
			return fmt.Errorf("catalog: the version names a dish that is not there: %s", want.ID)
		}
		if cur.Archived {
			if err := r.q.UnarchiveItem(ctx, store.UnarchiveItemParams{RestaurantID: r.rid, ID: want.ID,
				CategoryID: want.CategoryID, SortOrder: want.SortOrder, Now: ts(r.now)}); err != nil {
				return fmt.Errorf("bring back a dish: %w", err)
			}
			if err := r.record(ctx, "item.restored", "item", want.ID, map[string]any{}); err != nil {
				return err
			}
			continue
		}
		var changes []string
		if cur.CategoryID != want.CategoryID {
			changes = append(changes, "category")
		}
		if cur.SortOrder != want.SortOrder {
			changes = append(changes, "order")
		}
		if len(changes) == 0 {
			continue
		}
		var err error
		if cur.CategoryID != want.CategoryID {
			err = r.q.MoveItem(ctx, store.MoveItemParams{RestaurantID: r.rid, ID: want.ID, CategoryID: want.CategoryID,
				SortOrder: want.SortOrder, Now: ts(r.now)})
		} else {
			err = r.q.SetItemOrder(ctx, store.SetItemOrderParams{RestaurantID: r.rid, ID: want.ID, SortOrder: want.SortOrder,
				Now: ts(r.now)})
		}
		if err != nil {
			return fmt.Errorf("move dish: %w", err)
		}
		if err := r.record(ctx, "item.structure_updated", "item", want.ID, map[string]any{"changes": changes}); err != nil {
			return err
		}
	}
	return nil
}

// archiveCategories archives the categories that the version lacks and that
// hold no dish any more, as ArchiveCategory does.
func (r *restoring) archiveCategories(ctx context.Context, held []publishing.CategoryPlace) error {
	keep := make(map[uuid.UUID]bool, len(held))
	for _, c := range held {
		keep[c.ID] = true
	}
	for id, c := range r.categories {
		if c.Archived || keep[id] {
			continue
		}
		n, err := r.q.CountCategoryItems(ctx, store.CountCategoryItemsParams{RestaurantID: r.rid, CategoryID: id})
		if err != nil {
			return fmt.Errorf("count category items: %w", err)
		}
		if n > 0 {
			continue
		}
		if err := r.q.ArchiveCategory(ctx, store.ArchiveCategoryParams{RestaurantID: r.rid, ID: id, Now: ts(r.now)}); err != nil {
			return fmt.Errorf("archive category: %w", err)
		}
		if err := r.record(ctx, "category.archived", "category", id, map[string]any{"fields_changed": []string{}}); err != nil {
			return err
		}
		waiting, err := translation.Awaiting(ctx, r.tx, r.rid, translation.Subject{Type: translation.SubjectCategory, ID: id})
		if err != nil {
			return err
		}
		if err := content.SetAsideTranslations(ctx, r.tx, r.rid, waiting, r.translations, content.DecisionItemArchived, r.now); err != nil {
			return err
		}
	}
	return nil
}
