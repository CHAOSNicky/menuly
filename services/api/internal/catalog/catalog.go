package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/catalog/store"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// Application errors of the catalog. A category or item that is not the
// restaurant's is "not found", whoever asks (doc 03 §6.2).
var (
	errCategoryNotFound = apperr.New(apperr.NotFound, "not_found", "No such category.")
	errVersion          = apperr.New(apperr.Conflict, "version_conflict", "This was changed since you opened it; reload and try again.")
	errOrderStale       = apperr.New(apperr.Conflict, "order_stale", "The list changed since you opened it; reload and try again.")
	errCategoryNotEmpty = apperr.New(apperr.Conflict, "category_not_empty", "Move or archive the category's items first.")
)

// Visibility values of categories and items (fast-update fields, D-44).
const (
	VisibilityVisible = "visible"
	VisibilityHidden  = "hidden"
)

// Service is a restaurant's menu: categories, items, price entries and the
// fast-update fields. Every method runs in one transaction scoped to the
// restaurant (db.InRestaurantTx) and records its events in that transaction.
type Service struct {
	Pool     *pgxpool.Pool
	Now      func() time.Time    // nil: time.Now
	Logger   *slog.Logger        // class B events (edit.conflict_detected); nil: none
	Notifier teamchange.Notifier // the Owner's email of the team's changes; nil: none
	Live     livemenu.Hook       // takes each change into the live menu; required
}

// Actor is the user who changes the menu: a restaurant user, or an internal
// user acting through the admin routes.
type Actor = teamchange.Actor

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// scope is the transaction scope of restaurant rid for actor a.
func scope(rid uuid.UUID, a Actor) db.Scope { return db.Scope{RestaurantID: rid, UserID: a.UserID} }

// auditCtx names the actor of the events recorded under ctx. The access
// middleware has set it with the actor's role and device; a caller without
// it (a test, a job) falls back to the actor's kind.
func auditCtx(ctx context.Context, a Actor) context.Context {
	if _, ok := audit.ActorFrom(ctx); ok {
		return ctx
	}
	kind := "restaurant"
	if a.Internal {
		kind = "internal"
	}
	return audit.WithActor(ctx, audit.Actor{Kind: kind, UserID: a.UserID})
}

// change runs one change of the menu: the rule for the team first, so its lock
// on the restaurant row comes before every other (lock order), then fn in the
// same transaction, and last the live menu takes the change (livemenu.Hook).
// kind is the livemenu kind of the change. fn names in live the audit event of
// what it changed, and clears live.Kind when it changed nothing.
func (s *Service) change(ctx context.Context, rid uuid.UUID, a Actor, op teamchange.Op, kind string,
	fn func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error,
) error {
	return db.InRestaurantTx(ctx, s.Pool, scope(rid, a), func(tx pgx.Tx) error {
		p, err := teamchange.Gate(ctx, tx, rid, a, op, s.now())
		if err != nil {
			return err
		}
		live := livemenu.Change{Kind: kind, Actor: a, Request: p.Request}
		if err := fn(tx, p, &live); err != nil || live.Kind == "" {
			return err
		}
		return s.Live.Changed(auditCtx(ctx, a), tx, rid, live, s.now())
	})
}

// tell records a change of the team for the Owner; event is the change's
// audit event.
func (s *Service) tell(ctx context.Context, tx pgx.Tx, p teamchange.Pass, rid uuid.UUID, a Actor, kind teamchange.Kind,
	subjectType string, subject, event uuid.UUID, detail teamchange.Detail) error {
	a.Notify = s.Notifier
	return p.Tell(ctx, tx, rid, a, teamchange.Change{Kind: kind, SubjectType: subjectType, SubjectID: subject, EventID: event, Detail: detail}, s.now())
}

// changed is the detail of a change that names what changed.
func changed(names ...string) teamchange.Detail { return teamchange.Detail{Fields: names} }

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// conflict logs edit.conflict_detected (class B) and returns the 409 error.
func (s *Service) conflict(ctx context.Context, targetType string, id uuid.UUID, expected, actual int32) error {
	if s.Logger != nil {
		audit.LogEvent(ctx, s.Logger, "edit.conflict_detected", slog.String("target_type", targetType),
			slog.String("target_id", id.String()), slog.Int("expected_version", int(expected)), slog.Int("actual_version", int(actual)))
	}
	return errVersion
}

// invalid logs edit.validation_failed (class B) for a validation error, with
// the field names and codes only, and returns err unchanged.
func (s *Service) invalid(ctx context.Context, targetType string, err error) error {
	var ae *apperr.Error
	if s.Logger == nil || !errors.As(err, &ae) || ae.Kind != apperr.Validation {
		return err
	}
	fields := make([]string, 0, len(ae.Fields))
	for f := range ae.Fields {
		fields = append(fields, f)
	}
	slices.Sort(fields)
	list := make([]map[string]string, 0, len(fields))
	for _, f := range fields {
		list = append(list, map[string]string{"field": f, "code": ae.Fields[f]})
	}
	audit.LogEvent(ctx, s.Logger, "edit.validation_failed", slog.String("target_type", targetType), slog.Any("field_errors", list))
	return err
}

// ensureMenu creates the restaurant's one menu on the first catalog write
// (D-15) and locks its row, which serializes the writes of its categories.
func ensureMenu(ctx context.Context, q *store.Queries, rid uuid.UUID) (uuid.UUID, error) {
	if err := q.InsertDefaultMenu(ctx, store.InsertDefaultMenuParams{ID: ids.New(), RestaurantID: rid}); err != nil {
		return uuid.Nil, fmt.Errorf("create menu: %w", err)
	}
	id, err := q.LockDefaultMenu(ctx, rid)
	if err != nil {
		return uuid.Nil, fmt.Errorf("lock menu: %w", err)
	}
	return id, nil
}

// Menu is what the dashboards read: the restaurant's settings and its
// unarchived categories, each with its unarchived items.
type Menu struct {
	Settings   tenancy.Settings
	Categories []MenuCategory
	Onboarding string // teamchange.OnboardingOpen, Waiting or Ended
	LiveState  string // where the live menu stands (publishing.State); a Save reaches diners when live
}

// MenuCategory is a category with its items in order.
type MenuCategory struct {
	ID         uuid.UUID
	Name       string
	SortOrder  int32
	Visibility string
	Version    int32
	Items      []MenuItem
}

// MenuItem is an item's structure and fast-update fields. Its governed
// content is the draft (Task 4) and, from T8, the approved revision.
type MenuItem struct {
	ID                 uuid.UUID
	CategoryID         uuid.UUID
	SortOrder          int32
	PriceMode          string
	Prices             []PriceEntry
	Availability       string
	UnavailableDisplay *string // nil: the restaurant's default
	Visibility         string
	Version            int32
	Name               *string           // the name in the open revision, else in the approved revision, else nil; the same for every role
	Draft              *content.Draft    // the open draft of the governed content, nil without one or for a role that does not edit drafts
	Approved           *content.Approved // the approved revision, nil without one or for a role that does not edit drafts
	Photo              *content.Photo    // the photo the dish shows, nil without one or for a role that may not open it
	OffersOff          bool              // after a price Save: an approved offer is not below its price, so it is not shown
	OffersGone         bool              // after a price Save: the price an approved offer is on is gone, so it is not shown
}

// Menu reads the menu of restaurant rid in a fixed number of queries
// (settings, where the live menu stands, categories, items, price entries, open
// drafts, approved revisions and, withPhotos, photos): no query per category or
// item. A restaurant that has no menu yet reads as an empty one; nothing is
// written.
func (s *Service) Menu(ctx context.Context, rid uuid.UUID, a Actor, withDrafts, withPhotos bool) (Menu, error) {
	var m Menu
	err := db.InRestaurantTx(ctx, s.Pool, scope(rid, a), func(tx pgx.Tx) error {
		var err error
		if m.Settings, err = tenancy.MenuSettings(ctx, tx, rid); err != nil {
			return err
		}
		if m.Onboarding, err = teamchange.State(ctx, tx, rid); err != nil {
			return err
		}
		if m.LiveState, err = publishing.State(ctx, tx, rid); err != nil {
			return err
		}
		q := store.New(tx)
		cats, err := q.ListMenuCategories(ctx, rid)
		if err != nil {
			return fmt.Errorf("list categories: %w", err)
		}
		items, err := q.ListMenuItems(ctx, rid)
		if err != nil {
			return fmt.Errorf("list items: %w", err)
		}
		entries, err := q.ListMenuPriceEntries(ctx, rid)
		if err != nil {
			return fmt.Errorf("list price entries: %w", err)
		}
		// The drafts are governed content with allergen data: every role reads an item's name
		// (the quick screen needs it), only a person who edits drafts gets the draft itself.
		drafts, err := content.OpenDrafts(ctx, tx, rid)
		if err != nil {
			return err
		}
		approved, err := content.ApprovedRevisions(ctx, tx, rid)
		if err != nil {
			return err
		}
		var photos map[uuid.UUID]content.Photo
		if withPhotos {
			if photos, err = content.ShownPhotos(ctx, tx, rid); err != nil {
				return err
			}
		}
		prices := map[uuid.UUID][]PriceEntry{}
		for _, e := range entries {
			id := e.ID
			pe := PriceEntry{ID: &id, AmountPaise: e.AmountPaise}
			if e.LabelCode.Valid {
				pe.LabelCode = e.LabelCode.String
			}
			if e.LabelCustom.Valid {
				pe.LabelCustom = e.LabelCustom.String
			}
			prices[e.ItemID] = append(prices[e.ItemID], pe)
		}
		// "Pairs well with" leaves out a dish archived since (D-191): the version
		// keeps it, and it is not among these items.
		listed := make(map[uuid.UUID]bool, len(items))
		for _, i := range items {
			listed[i.ID] = true
		}
		shown := func(pairs []uuid.UUID) []uuid.UUID {
			return slices.DeleteFunc(slices.Clone(pairs), func(id uuid.UUID) bool { return !listed[id] })
		}
		byCategory := map[uuid.UUID][]MenuItem{}
		for _, i := range items {
			it := MenuItem{ID: i.ID, CategoryID: i.CategoryID, SortOrder: i.SortOrder, PriceMode: i.PriceMode, Prices: prices[i.ID],
				Availability: i.Availability, Visibility: i.Visibility, Version: i.Version}
			if i.UnavailableDisplay.Valid {
				d := i.UnavailableDisplay.String
				it.UnavailableDisplay = &d
			}
			if it.Prices == nil {
				it.Prices = []PriceEntry{}
			}
			// The name is the open revision's, else the approved revision's, else none.
			ap, hasApproved := approved[i.ID]
			if hasApproved {
				name := ap.Content.NameEN
				it.Name = &name
				if withDrafts {
					ap.Content.PairsWith = shown(ap.Content.PairsWith)
					it.Approved = &ap
				}
			}
			if d, ok := drafts[i.ID]; ok {
				name := d.Content.NameEN
				it.Name = &name
				if withDrafts {
					d.Content.PairsWith = shown(d.Content.PairsWith)
					it.Draft = &d
				}
			}
			if photo, ok := photos[i.ID]; ok {
				it.Photo = &photo
			}
			byCategory[i.CategoryID] = append(byCategory[i.CategoryID], it)
		}
		m.Categories = make([]MenuCategory, 0, len(cats))
		for _, c := range cats {
			cat := MenuCategory{ID: c.ID, Name: c.NameEn, SortOrder: c.SortOrder, Visibility: c.Visibility, Version: c.Version, Items: byCategory[c.ID]}
			if cat.Items == nil {
				cat.Items = []MenuItem{}
			}
			m.Categories = append(m.Categories, cat)
		}
		return nil
	})
	if err != nil {
		return Menu{}, err
	}
	return m, nil
}

// Category is a category as the write endpoints answer.
type Category struct {
	ID         uuid.UUID
	Name       string
	SortOrder  int32
	Visibility string
	Version    int32
}

// CreateCategory adds a category at the end of the menu (basic structure,
// D-44) and creates the restaurant's menu if this is the first write.
func (s *Service) CreateCategory(ctx context.Context, rid uuid.UUID, a Actor, name string) (Category, error) {
	clean, err := ValidateCategoryName(name)
	if err != nil {
		return Category{}, s.invalid(ctx, "category", err)
	}
	var out Category
	err = s.change(ctx, rid, a, teamchange.Op{}, livemenu.KindSave, func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error {
		var err error
		out, live.EventID, err = s.insertCategory(ctx, tx, p, rid, a, clean)
		return err
	})
	if err != nil {
		return Category{}, err
	}
	return out, nil
}

// insertCategory adds the validated name at the end of the menu, inside the
// transaction of a change; event is its category.created.
func (s *Service) insertCategory(ctx context.Context, tx pgx.Tx, p teamchange.Pass, rid uuid.UUID, a Actor, clean string) (
	out Category, event uuid.UUID, err error,
) {
	q := store.New(tx)
	menu, err := ensureMenu(ctx, q, rid)
	if err != nil {
		return Category{}, uuid.Nil, err
	}
	order, err := q.NextCategoryOrder(ctx, store.NextCategoryOrderParams{RestaurantID: rid, MenuID: menu})
	if err != nil {
		return Category{}, uuid.Nil, fmt.Errorf("next category position: %w", err)
	}
	row, err := q.InsertCategory(ctx, store.InsertCategoryParams{ID: ids.New(), RestaurantID: rid, MenuID: menu, NameEn: clean,
		SortOrder: order, Now: ts(s.now())})
	if err != nil {
		return Category{}, uuid.Nil, fmt.Errorf("insert category: %w", err)
	}
	out = Category{ID: row.ID, Name: row.NameEn, SortOrder: row.SortOrder, Visibility: row.Visibility, Version: row.Version}
	event, err = audit.Record(auditCtx(ctx, a), tx, audit.Event{Name: "category.created", RestaurantID: rid,
		TargetType: "category", TargetID: row.ID, Payload: map[string]any{"fields_changed": []string{"name"}}})
	if err != nil {
		return Category{}, uuid.Nil, err
	}
	return out, event, s.tell(ctx, tx, p, rid, a, teamchange.KindStructure, "category", row.ID, event, changed("created"))
}

// lockCategory loads and locks an unarchived category of the restaurant and
// checks the caller's version; a stale one is a conflict.
func (s *Service) lockCategory(ctx context.Context, q *store.Queries, rid, cid uuid.UUID, version int32) (store.CategoryForUpdateRow, error) {
	cur, err := q.CategoryForUpdate(ctx, store.CategoryForUpdateParams{RestaurantID: rid, ID: cid})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.CategoryForUpdateRow{}, errCategoryNotFound
	}
	if err != nil {
		return store.CategoryForUpdateRow{}, fmt.Errorf("load category: %w", err)
	}
	if cur.Version != version {
		return store.CategoryForUpdateRow{}, s.conflict(ctx, "category", cid, version, cur.Version)
	}
	return cur, nil
}

// RenameCategory changes a category's name (basic structure, D-44). A name
// that is already the category's changes nothing: no new version, no event.
// It returns the category's version.
func (s *Service) RenameCategory(ctx context.Context, rid, cid uuid.UUID, a Actor, name string, version int32) (int32, error) {
	clean, err := ValidateCategoryName(name)
	if err != nil {
		return 0, s.invalid(ctx, "category", err)
	}
	newVersion := version
	err = s.change(ctx, rid, a, teamchange.Op{}, livemenu.KindSave, func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error {
		q := store.New(tx)
		requests, err := content.LockTranslationRequests(ctx, tx, rid, nil, []uuid.UUID{cid})
		if err != nil {
			return err
		}
		cur, err := s.lockCategory(ctx, q, rid, cid, version)
		if err != nil {
			return err
		}
		if cur.NameEn == clean {
			live.Kind = ""
			return nil
		}
		if err := q.RenameCategory(ctx, store.RenameCategoryParams{RestaurantID: rid, ID: cid, NameEn: clean, Now: ts(s.now())}); err != nil {
			return fmt.Errorf("rename category: %w", err)
		}
		newVersion = version + 1
		actx := auditCtx(ctx, a)
		event, err := audit.Record(actx, tx, audit.Event{Name: "category.updated", RestaurantID: rid,
			TargetType: "category", TargetID: cid, Payload: map[string]any{"fields_changed": []string{"name"}}})
		if err != nil {
			return err
		}
		live.EventID = event
		if err := s.tell(ctx, tx, p, rid, a, teamchange.KindText, "category", cid, event, changed("name")); err != nil {
			return err
		}
		// The new name outdates the translations of the old one (D-111).
		waiting, err := translation.MarkOutdated(actx, tx, rid, translation.Subject{Type: translation.SubjectCategory, ID: cid},
			translation.SourceHash(translation.Text{Name: clean}), nil, s.now())
		if err != nil {
			return err
		}
		return content.SetAsideTranslations(actx, tx, rid, waiting, requests, content.DecisionSourceChanged, s.now())
	})
	if err != nil {
		return 0, err
	}
	return newVersion, nil
}

// SetCategoryVisibility hides or shows a category. Visibility is a
// fast-update field (D-44, D-106): it reaches the public menu by a fast
// update, so the route holds a stricter capability than the name. A value
// the category already has changes nothing.
func (s *Service) SetCategoryVisibility(ctx context.Context, rid, cid uuid.UUID, a Actor, visibility string, version int32) (int32, error) {
	if visibility != VisibilityVisible && visibility != VisibilityHidden {
		return 0, s.invalid(ctx, "category", apperr.Invalid("validation", map[string]string{"visibility": "visibility_invalid"}))
	}
	newVersion := version
	err := s.change(ctx, rid, a, teamchange.Op{Hide: visibility == VisibilityHidden}, livemenu.KindFast, func(tx pgx.Tx,
		p teamchange.Pass, live *livemenu.Change,
	) error {
		q := store.New(tx)
		cur, err := s.lockCategory(ctx, q, rid, cid, version)
		if err != nil {
			return err
		}
		if cur.Visibility == visibility {
			live.Kind = ""
			return nil
		}
		if err := q.SetCategoryVisibility(ctx, store.SetCategoryVisibilityParams{RestaurantID: rid, ID: cid, Visibility: visibility,
			Now: ts(s.now())}); err != nil {
			return fmt.Errorf("set category visibility: %w", err)
		}
		newVersion = version + 1
		event, err := audit.Record(auditCtx(ctx, a), tx, audit.Event{Name: "category.updated", RestaurantID: rid,
			TargetType: "category", TargetID: cid, Payload: map[string]any{"fields_changed": []string{"visibility"}}})
		if err != nil {
			return err
		}
		live.EventID = event
		return s.tell(ctx, tx, p, rid, a, teamchange.KindVisibility, "category", cid, event,
			teamchange.Detail{From: cur.Visibility, To: visibility})
	})
	if err != nil {
		return 0, err
	}
	return newVersion, nil
}

// ReorderCategories puts the categories in the order of ids, which must be
// exactly the menu's unarchived categories, each once (409 order_stale
// otherwise: the list changed under the editor, or an ID is another
// restaurant's). It records one category.reordered with the number of
// categories whose position changed, and nothing when none did.
func (s *Service) ReorderCategories(ctx context.Context, rid uuid.UUID, a Actor, order []uuid.UUID) error {
	return s.change(ctx, rid, a, teamchange.Op{}, livemenu.KindSave, func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error {
		q := store.New(tx)
		menu, err := ensureMenu(ctx, q, rid)
		if err != nil {
			return err
		}
		cur, err := q.LockCategoryOrder(ctx, store.LockCategoryOrderParams{RestaurantID: rid, MenuID: menu})
		if err != nil {
			return fmt.Errorf("lock categories: %w", err)
		}
		if len(cur) != len(order) {
			return errOrderStale
		}
		position := make(map[uuid.UUID]int, len(cur))
		stored := make(map[uuid.UUID]int32, len(cur))
		for i, c := range cur {
			position[c.ID] = i + 1
			stored[c.ID] = c.SortOrder
		}
		seen := make(map[uuid.UUID]bool, len(order))
		for _, id := range order {
			if _, ok := position[id]; !ok || seen[id] {
				return errOrderStale
			}
			seen[id] = true
		}
		// moved counts the categories whose place in the order changed; every
		// stored position that is not its place is rewritten, so gaps left by an
		// archive (or a seed that starts at 0) never mix with the new places.
		moved := 0
		for i, id := range order {
			if position[id] != i+1 {
				moved++
			}
			place := int32(i + 1) //nolint:gosec // G115: a menu has far fewer categories than 2^31.
			if stored[id] == place {
				continue
			}
			if err := q.SetCategoryOrder(ctx, store.SetCategoryOrderParams{RestaurantID: rid, ID: id, SortOrder: place, Now: ts(s.now())}); err != nil {
				return fmt.Errorf("set category position: %w", err)
			}
		}
		if moved == 0 {
			live.Kind = ""
			return nil
		}
		event, err := audit.Record(auditCtx(ctx, a), tx, audit.Event{Name: "category.reordered", RestaurantID: rid,
			TargetType: "menu", TargetID: menu, Payload: map[string]any{"moved_count": moved}})
		if err != nil {
			return err
		}
		live.EventID = event
		return s.tell(ctx, tx, p, rid, a, teamchange.KindStructure, "menu", menu, event, changed("category_order"))
	})
}

// ArchiveCategory archives a category that has no unarchived item (FR-4.13);
// a category with items is a 409 category_not_empty. There is no unarchive in T7.
func (s *Service) ArchiveCategory(ctx context.Context, rid, cid uuid.UUID, a Actor, version int32) error {
	return s.change(ctx, rid, a, teamchange.Op{}, livemenu.KindSave, func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error {
		q := store.New(tx)
		requests, err := content.LockTranslationRequests(ctx, tx, rid, nil, []uuid.UUID{cid})
		if err != nil {
			return err
		}
		if _, err := s.lockCategory(ctx, q, rid, cid, version); err != nil {
			return err
		}
		n, err := q.CountCategoryItems(ctx, store.CountCategoryItemsParams{RestaurantID: rid, CategoryID: cid})
		if err != nil {
			return fmt.Errorf("count category items: %w", err)
		}
		if n > 0 {
			return errCategoryNotEmpty
		}
		if err := q.ArchiveCategory(ctx, store.ArchiveCategoryParams{RestaurantID: rid, ID: cid, Now: ts(s.now())}); err != nil {
			return fmt.Errorf("archive category: %w", err)
		}
		actx := auditCtx(ctx, a)
		event, err := audit.Record(actx, tx, audit.Event{Name: "category.archived", RestaurantID: rid,
			TargetType: "category", TargetID: cid, Payload: map[string]any{"fields_changed": []string{}}})
		if err != nil {
			return err
		}
		live.EventID = event
		if err := s.tell(ctx, tx, p, rid, a, teamchange.KindStructure, "category", cid, event, changed("archived")); err != nil {
			return err
		}
		waiting, err := translation.Awaiting(actx, tx, rid, translation.Subject{Type: translation.SubjectCategory, ID: cid})
		if err != nil {
			return err
		}
		return content.SetAsideTranslations(actx, tx, rid, waiting, requests, content.DecisionItemArchived, s.now())
	})
}
