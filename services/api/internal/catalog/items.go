package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/catalog/store"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

var errItemNotFound = apperr.New(apperr.NotFound, "not_found", "No such item.")

func editorOf(a Actor) content.Editor { return content.Editor{UserID: a.UserID, Internal: a.Internal} }

// mergeInvalid joins the field errors of several validation errors into one;
// it returns nil when none failed and the first error that is not a
// validation error.
func mergeInvalid(errs ...error) error {
	fields := map[string]string{}
	for _, err := range errs {
		if err == nil {
			continue
		}
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Kind != apperr.Validation {
			return err
		}
		for f, c := range ae.Fields {
			fields[f] = c
		}
	}
	if len(fields) == 0 {
		return nil
	}
	return apperr.Invalid(codeValidation, fields)
}

func unknownCategory() error {
	return apperr.Invalid(codeValidation, map[string]string{"category_id": "category_unknown"})
}

// ItemInput is a new item: its structure, its prices and its first draft.
type ItemInput struct {
	CategoryID uuid.UUID
	PriceMode  string
	Prices     []PriceEntry
	Content    content.ItemContent
	Confirmation
	Photo *DishPhoto // nil: no photo
}

// DishPhoto is the photo of a dish's one Save: the change, whose dish the
// service sets, and what the person says about it.
type DishPhoto struct {
	Terms  content.PhotoTerms
	Change content.PhotoChange
}

// savePhoto saves the photo of a dish's Save, if it has one, in the Save's
// transaction, as content.SetPhotos does for the Photos page; locked are the
// review requests of the dish. Its field errors are named as the request body
// names them: photo.<field>.
func (s *Service) savePhoto(ctx context.Context, tx pgx.Tx, p teamchange.Pass, rid, iid uuid.UUID, a Actor, locked []uuid.UUID,
	photo *DishPhoto) error {
	if photo == nil {
		return nil
	}
	a.Notify = s.Notifier
	c := photo.Change
	c.Item = iid
	err := content.SetPhotos(auditCtx(ctx, a), tx, p, rid, a, locked, photo.Terms, []content.PhotoChange{c}, s.now())
	return s.invalid(ctx, "item", dishPhotoError(err))
}

// dishPhotoError renames the fields of a photo error of content.SetPhotos, a
// list of one, to those of a dish's Save.
func dishPhotoError(err error) error {
	var ae *apperr.Error
	if !errors.As(err, &ae) || len(ae.Fields) == 0 {
		return err
	}
	out := *ae
	out.Fields = make(map[string]string, len(ae.Fields))
	for field, code := range ae.Fields {
		out.Fields["photo."+strings.TrimPrefix(field, "photos[0].")] = code
	}
	return &out
}

// Confirmation is what a Save says about the diet details: Confirm, the
// restaurant ticked that they are right; MayConfirm, the saver holds the
// dietary attribute capability.
type Confirmation struct {
	Confirm    bool
	MayConfirm bool
}

func priceParams(rid, item uuid.UUID, e PriceEntry, order int) store.InsertPriceEntryParams {
	p := store.InsertPriceEntryParams{ID: ids.New(), RestaurantID: rid, ItemID: item, AmountPaise: e.AmountPaise, SortOrder: int32(order)} //nolint:gosec // G115: at most 6 entries.
	if e.LabelCode != "" {
		p.LabelCode = pgtype.Text{String: e.LabelCode, Valid: true}
	}
	if e.LabelCustom != "" {
		p.LabelCustom = pgtype.Text{String: e.LabelCustom, Valid: true}
	}
	return p
}

// CreateItem adds an item at the end of a category with its price entries and
// its first version and its photo, if one is sent, in one transaction: approved
// for the restaurant and for the team after onboarding, a draft (and a waiting
// photo) for the team during it (as SaveItem). It
// records item.created and the version's events; creating prices is not a price change,
// so no item.prices_updated (UP-3 and UP-4 count changes).
func (s *Service) CreateItem(ctx context.Context, rid uuid.UUID, a Actor, in ItemInput) (MenuItem, error) {
	prices, c, err := s.checkItem(ctx, a, in)
	if err != nil {
		return MenuItem{}, err
	}
	var out MenuItem
	err = s.change(ctx, rid, a, teamchange.Op{}, livemenu.KindSave, func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error {
		var err error
		out, live.EventID, err = s.insertItem(ctx, tx, p, rid, a, in, prices, c, viaManual)
		if err != nil || in.Photo == nil {
			return err
		}
		// A new dish is in no review request yet.
		if err := s.savePhoto(ctx, tx, p, rid, out.ID, a, nil, in.Photo); err != nil {
			return err
		}
		out.Photo, err = content.ShownPhoto(ctx, tx, rid, out.ID)
		return err
	})
	if err != nil {
		return MenuItem{}, err
	}
	return out, nil
}

// How an item came to the menu (doc 09: item.created).
const (
	viaManual = "manual"
	viaImport = "import"
)

// checkItem validates a new item and gives its prices and content.
func (s *Service) checkItem(ctx context.Context, a Actor, in ItemInput) ([]PriceEntry, content.ItemContent, error) {
	var none content.ItemContent
	if err := noTeamConfirmation(a, in.Confirmation); err != nil {
		return nil, none, s.invalid(ctx, "item", err)
	}
	for i, e := range in.Prices {
		if e.ID != nil {
			return nil, none, s.invalid(ctx, "item", apperr.Invalid(codeValidation, map[string]string{fmt.Sprintf("prices[%d].id", i): "entry_unknown"}))
		}
	}
	prices, perr := ValidatePrices(in.PriceMode, in.Prices)
	c, cerr := content.Validate(in.Content)
	// A new item has no price entry to key an offer on yet.
	oerr := content.ValidateOffersAsSent(in.Content.Offers, c, nil, in.PriceMode)
	if err := mergeInvalid(perr, cerr, oerr); err != nil {
		return nil, none, s.invalid(ctx, "item", err)
	}
	return prices, c, nil
}

// insertItem adds the checked item inside the transaction of a change; event
// is its item.created.
func (s *Service) insertItem(ctx context.Context, tx pgx.Tx, p teamchange.Pass, rid uuid.UUID, a Actor, in ItemInput,
	prices []PriceEntry, c content.ItemContent, via string) (out MenuItem, event uuid.UUID, err error) {
	var none MenuItem
	q := store.New(tx)
	// The category row lock keeps a concurrent archive from emptying and
	// archiving it between this check and the insert.
	if _, err := q.CategoryForUpdate(ctx, store.CategoryForUpdateParams{RestaurantID: rid, ID: in.CategoryID}); errors.Is(err, pgx.ErrNoRows) {
		return none, uuid.Nil, s.invalid(ctx, "item", unknownCategory())
	} else if err != nil {
		return none, uuid.Nil, fmt.Errorf("lock category: %w", err)
	}
	order, err := q.NextItemOrder(ctx, store.NextItemOrderParams{RestaurantID: rid, CategoryID: in.CategoryID})
	if err != nil {
		return none, uuid.Nil, fmt.Errorf("next item position: %w", err)
	}
	row, err := q.InsertItem(ctx, store.InsertItemParams{ID: ids.New(), RestaurantID: rid, CategoryID: in.CategoryID, SortOrder: order,
		PriceMode: in.PriceMode, Now: ts(s.now())})
	if err != nil {
		return none, uuid.Nil, fmt.Errorf("insert item: %w", err)
	}
	out = MenuItem{ID: row.ID, CategoryID: in.CategoryID, SortOrder: order, PriceMode: in.PriceMode, Availability: "available",
		Visibility: VisibilityVisible, Version: row.Version, Prices: make([]PriceEntry, 0, len(prices))}
	for i, e := range prices {
		price := priceParams(rid, row.ID, e, i)
		if err := q.InsertPriceEntry(ctx, price); err != nil {
			return none, uuid.Nil, fmt.Errorf("insert price entry: %w", err)
		}
		id := price.ID
		e.ID = &id
		out.Prices = append(out.Prices, e)
	}
	actx := auditCtx(ctx, a)
	event, err = audit.Record(actx, tx, audit.Event{Name: "item.created", RestaurantID: rid, TargetType: "item", TargetID: row.ID,
		Payload: map[string]any{"category_id": in.CategoryID.String(), "price_mode": in.PriceMode, "created_via": via}})
	if err != nil {
		return none, uuid.Nil, err
	}
	if err := s.checkPairs(ctx, q, rid, row.ID, &c); err != nil {
		return none, uuid.Nil, err
	}
	d, err := content.CreateDraft(actx, tx, rid, row.ID, editorOf(a), c, nil, s.now())
	if err != nil {
		return none, uuid.Nil, err
	}
	if _, err := s.finish(actx, tx, p, rid, row.ID, a, &d, nil, nil, in.Confirmation); err != nil {
		return none, uuid.Nil, err
	}
	name := d.Content.NameEN
	out.Name = &name
	if d.State == content.StateApproved {
		out.Approved = &content.Approved{ID: d.ID, RevisionNo: d.RevisionNo, Content: d.Content, SHA256: d.SHA256, Confirmation: d.Confirmation}
	} else {
		out.Draft = &d
	}
	return out, event, s.tell(ctx, tx, p, rid, a, teamchange.KindStructure, "item", row.ID, event, changed("created"))
}

// lockItem loads and locks an unarchived item of the restaurant.
func lockItem(ctx context.Context, q *store.Queries, rid, iid uuid.UUID) (store.ItemForUpdateRow, error) {
	cur, err := q.ItemForUpdate(ctx, store.ItemForUpdateParams{RestaurantID: rid, ID: iid})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.ItemForUpdateRow{}, errItemNotFound
	}
	if err != nil {
		return store.ItemForUpdateRow{}, fmt.Errorf("load item: %w", err)
	}
	return cur, nil
}

// lockItemVersion is lockItem that also checks the caller's version.
func (s *Service) lockItemVersion(ctx context.Context, q *store.Queries, rid, iid uuid.UUID, version int32) (store.ItemForUpdateRow, error) {
	cur, err := lockItem(ctx, q, rid, iid)
	if err != nil {
		return cur, err
	}
	if cur.Version != version {
		return cur, s.conflict(ctx, "item", iid, version, cur.Version)
	}
	return cur, nil
}

// MoveItem puts an item at the end of another category of the restaurant
// (basic structure, D-44). A category that is not the restaurant's, or is
// archived, is a field error. Moving to the item's own category changes
// nothing. It returns the item's version.
func (s *Service) MoveItem(ctx context.Context, rid, iid uuid.UUID, a Actor, category uuid.UUID, version int32) (int32, error) {
	newVersion := version
	err := s.change(ctx, rid, a, teamchange.Op{}, livemenu.KindSave, func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error {
		q := store.New(tx)
		// The category first, then the item: the order of a reorder and of a
		// batch of translations. An unknown category is answered after the item.
		_, categoryErr := q.CategoryForUpdate(ctx, store.CategoryForUpdateParams{RestaurantID: rid, ID: category})
		if categoryErr != nil && !errors.Is(categoryErr, pgx.ErrNoRows) {
			return fmt.Errorf("lock category: %w", categoryErr)
		}
		cur, err := s.lockItemVersion(ctx, q, rid, iid, version)
		if err != nil {
			return err
		}
		if cur.CategoryID == category {
			live.Kind = ""
			return nil
		}
		if categoryErr != nil {
			return s.invalid(ctx, "item", unknownCategory())
		}
		order, err := q.NextItemOrder(ctx, store.NextItemOrderParams{RestaurantID: rid, CategoryID: category})
		if err != nil {
			return fmt.Errorf("next item position: %w", err)
		}
		if err := q.MoveItem(ctx, store.MoveItemParams{RestaurantID: rid, ID: iid, CategoryID: category, SortOrder: order, Now: ts(s.now())}); err != nil {
			return fmt.Errorf("move item: %w", err)
		}
		newVersion = version + 1
		event, err := audit.Record(auditCtx(ctx, a), tx, audit.Event{Name: "item.structure_updated", RestaurantID: rid, TargetType: "item", TargetID: iid,
			Payload: map[string]any{"changes": []string{"category"}}})
		if err != nil {
			return err
		}
		live.EventID = event
		return s.tell(ctx, tx, p, rid, a, teamchange.KindStructure, "item", iid, event, changed("category"))
	})
	if err != nil {
		return 0, err
	}
	return newVersion, nil
}

// ReorderItems puts the items of a category in the order of ids, which must
// be exactly the category's unarchived items, each once (409 order_stale
// otherwise). It records item.structure_updated {changes: ["order"]} for each
// item whose position changed, and nothing when none did.
func (s *Service) ReorderItems(ctx context.Context, rid, cid uuid.UUID, a Actor, order []uuid.UUID) error {
	return s.change(ctx, rid, a, teamchange.Op{}, livemenu.KindSave, func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error {
		q := store.New(tx)
		if _, err := q.CategoryForUpdate(ctx, store.CategoryForUpdateParams{RestaurantID: rid, ID: cid}); errors.Is(err, pgx.ErrNoRows) {
			return errCategoryNotFound
		} else if err != nil {
			return fmt.Errorf("lock category: %w", err)
		}
		cur, err := q.LockItemOrder(ctx, store.LockItemOrderParams{RestaurantID: rid, CategoryID: cid})
		if err != nil {
			return fmt.Errorf("lock items: %w", err)
		}
		if len(cur) != len(order) {
			return errOrderStale
		}
		position := make(map[uuid.UUID]int, len(cur))
		stored := make(map[uuid.UUID]int32, len(cur))
		for i, it := range cur {
			position[it.ID] = i + 1
			stored[it.ID] = it.SortOrder
		}
		seen := make(map[uuid.UUID]bool, len(order))
		for _, id := range order {
			if _, ok := position[id]; !ok || seen[id] {
				return errOrderStale
			}
			seen[id] = true
		}
		actx := auditCtx(ctx, a)
		// An item whose place changed records an event; every stored position
		// that is not its place is rewritten, so gaps left by an archive never mix
		// with the new places.
		var first uuid.UUID // the first recorded event names the whole change to the Owner
		for i, id := range order {
			place := int32(i + 1) //nolint:gosec // G115: a menu has far fewer items than 2^31.
			if stored[id] != place {
				if err := q.SetItemOrder(ctx, store.SetItemOrderParams{RestaurantID: rid, ID: id, SortOrder: place, Now: ts(s.now())}); err != nil {
					return fmt.Errorf("set item position: %w", err)
				}
			}
			if position[id] == i+1 {
				continue
			}
			event, err := audit.Record(actx, tx, audit.Event{Name: "item.structure_updated", RestaurantID: rid, TargetType: "item", TargetID: id,
				Payload: map[string]any{"changes": []string{"order"}}})
			if err != nil {
				return err
			}
			if first == uuid.Nil {
				first = event
			}
		}
		if first == uuid.Nil {
			live.Kind = ""
			return nil
		}
		live.EventID = first
		return s.tell(ctx, tx, p, rid, a, teamchange.KindStructure, "category", cid, first, changed("item_order"))
	})
}

// ArchiveItem archives an item at any time (FR-4.13): it leaves every read of
// the menu; its open draft stays. There is no unarchive. Its pending targets of
// sent review requests are set aside (content.SetAsideTargetsOfItem), so those
// requests close once the rest is decided. The requests are locked before the
// item (lock order, T8 plan).
func (s *Service) ArchiveItem(ctx context.Context, rid, iid uuid.UUID, a Actor, version int32) error {
	return s.change(ctx, rid, a, teamchange.Op{}, livemenu.KindSave, func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error {
		q := store.New(tx)
		actx := auditCtx(ctx, a)
		locked, err := content.LockRequestsOfItem(ctx, tx, rid, iid)
		if err != nil {
			return err
		}
		if _, err := s.lockItemVersion(ctx, q, rid, iid, version); err != nil {
			return err
		}
		now := s.now()
		if err := q.ArchiveItem(ctx, store.ArchiveItemParams{RestaurantID: rid, ID: iid, Now: ts(now)}); err != nil {
			return fmt.Errorf("archive item: %w", err)
		}
		event, err := audit.Record(actx, tx, audit.Event{Name: "item.archived", RestaurantID: rid, TargetType: "item", TargetID: iid,
			Payload: map[string]any{}})
		if err != nil {
			return err
		}
		live.EventID = event
		if err := s.tell(ctx, tx, p, rid, a, teamchange.KindStructure, "item", iid, event, changed("archived")); err != nil {
			return err
		}
		return content.SetAsideTargetsOfItem(actx, tx, rid, iid, locked, now)
	})
}

// DraftInput is one Save of an item's governed content. With an open version
// DraftID and Version name it; with none both are empty and ApprovedID names the
// approved version the form was opened on, nil when the item has none.
type DraftInput struct {
	DraftID    *uuid.UUID
	Version    int32
	ApprovedID *uuid.UUID
	Content    content.ItemContent
	Confirmation
	Photo *DishPhoto // nil: the photo is left as it is
}

// isRevisionRace reports a unique violation of the one-open-draft index or of
// the revision number: two creators of the first draft met.
func isRevisionRace(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505" &&
		(pe.ConstraintName == "one_open_draft_per_item" || pe.ConstraintName == "menu_item_revisions_item_id_revision_no_key")
}

// noTeamConfirmation refuses a team member's tick: diet details are confirmed
// by the restaurant (D-117).
func noTeamConfirmation(a Actor, c Confirmation) error {
	if a.Internal && c.Confirm {
		return invalidField("dietary_confirmed", "confirmation_not_allowed")
	}
	return nil
}

// SaveItem is the one Save of an item's governed content, its photo included:
// text and photo are saved in one transaction, or neither (D-116, D-143,
// D-144). An Owner's or Manager's Save is approved at once; the team's is a
// draft during onboarding and, after it, approved on the restaurant's recorded
// request. The save must name the version it was opened on: the open one or, with
// none open, the approved one; else it would undo a Save it never showed, and
// confirm diet details on its strength. A version that
// waits for approval is replaced by an Owner's or Manager's Save, and by the
// team's only when no sent request holds it (409 revision_locked). Content that
// is already the approved one writes no new version; nor does, for the team, a
// Save of a photo with unchanged text over a version that waits or was sent
// back. The offers are checked
// against the item's price entries as they are at the save.
func (s *Service) SaveItem(ctx context.Context, rid, iid uuid.UUID, a Actor, in DraftInput) (content.Draft, error) {
	if err := noTeamConfirmation(a, in.Confirmation); err != nil {
		return content.Draft{}, s.invalid(ctx, "revision", err)
	}
	c, err := content.Validate(in.Content)
	if err != nil {
		return content.Draft{}, s.invalid(ctx, "revision", err)
	}
	var out content.Draft
	err = s.change(ctx, rid, a, teamchange.Op{}, livemenu.KindSave, func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error {
		var err error
		var requests []uuid.UUID
		if out, requests, live.EventID, err = s.saveInTx(ctx, tx, p, rid, iid, a, in, c, live); err != nil {
			return err
		}
		return s.savePhoto(ctx, tx, p, rid, iid, a, requests, in.Photo)
	})
	if err != nil {
		return content.Draft{}, err
	}
	return out, nil
}

// saveInTx is the text of SaveItem inside its transaction: c is the validated
// content of in. It locks the review requests that hold the item's versions,
// translations or photos, then the item (lock order), and returns the requests
// for the photo of the same Save. event is the approval's, when the Save
// approved a version.
func (s *Service) saveInTx(ctx context.Context, tx pgx.Tx, p teamchange.Pass, rid, iid uuid.UUID, a Actor, in DraftInput,
	c content.ItemContent, live *livemenu.Change) (out content.Draft, locked []uuid.UUID, event uuid.UUID, err error) {
	var none content.Draft
	q := store.New(tx)
	requests, err := content.LockRequestsOfItem(ctx, tx, rid, iid)
	if err != nil {
		return none, nil, uuid.Nil, err
	}
	item, err := lockItem(ctx, q, rid, iid)
	if err != nil {
		return none, nil, uuid.Nil, err
	}
	if err := content.CheckTranslationRequests(ctx, tx, rid, []uuid.UUID{iid}, nil, requests); err != nil {
		return none, nil, uuid.Nil, err
	}
	actx := auditCtx(ctx, a)
	open, err := content.OpenDraft(ctx, tx, rid, iid)
	if err != nil {
		return none, nil, uuid.Nil, err
	}
	// A version the team may not touch is refused before its content is checked.
	waiting := open != nil && (open.State == content.StateInternalReview || open.State == content.StateAwaitingApproval)
	if waiting && a.Internal {
		held, err := content.HeldBy(ctx, tx, rid, open.ID)
		if err != nil {
			return none, nil, uuid.Nil, err
		}
		if len(held) > 0 {
			return none, nil, uuid.Nil, content.ErrRevisionLocked
		}
	}
	if err := s.checkOffers(ctx, q, rid, iid, item.PriceMode, in.Content.Offers, c); err != nil {
		return none, nil, uuid.Nil, err
	}
	if err := s.checkPairs(ctx, q, rid, iid, &c); err != nil {
		return none, nil, uuid.Nil, err
	}
	switch {
	case open == nil && in.DraftID != nil:
		return none, nil, uuid.Nil, s.conflict(ctx, "revision", *in.DraftID, in.Version, 0)
	case open != nil && (in.DraftID == nil || *in.DraftID != open.ID || in.Version != open.Version):
		return none, nil, uuid.Nil, s.conflict(ctx, "revision", open.ID, in.Version, open.Version)
	case open == nil && idOrNil(in.ApprovedID) != item.ApprovedRevisionID.UUID:
		return none, nil, uuid.Nil, s.conflict(ctx, "revision", iid, in.Version, 0)
	}

	var approved *content.Approved
	if item.ApprovedRevisionID.Valid {
		got, err := content.ApprovedRevision(ctx, tx, rid, item.ApprovedRevisionID.UUID)
		if err != nil {
			return none, nil, uuid.Nil, err
		}
		approved = &got
	}
	// prior is the version the person edited, with its confirmation.
	var prior *content.ItemContent
	var conf *content.Confirmation
	switch {
	case open != nil:
		prior, conf = &open.Content, open.Confirmation
	case approved != nil:
		prior, conf = &approved.Content, approved.Confirmation
	}

	// The team's photo alone leaves a version that waits or was sent back as it
	// is, with what was asked of it.
	if a.Internal && in.Photo != nil && open != nil && open.State != content.StateDraft && len(content.ChangedFields(open.Content, c)) == 0 {
		return *open, requests, uuid.Nil, nil
	}

	var d content.Draft
	switch {
	case open == nil && approved != nil && len(content.ChangedFields(approved.Content, c)) == 0:
		// Nothing to write; an Owner's or Manager's tick may still confirm it.
		d = content.Draft{ID: approved.ID, RevisionNo: approved.RevisionNo, Version: 1, State: content.StateApproved, Content: approved.Content,
			Provenance: map[string]string{}, SHA256: approved.SHA256, Confirmation: approved.Confirmation}
		if in.Confirm && in.MayConfirm && content.DietaryState(c, conf) == content.DietaryNeeded {
			d.Confirmation = s.inApp(a)
			return d, requests, uuid.Nil, content.SetConfirmation(actx, tx, rid, d.ID, d.Confirmation, true)
		}
		if in.Photo == nil {
			live.Kind = "" // nothing was written
		}
		return d, requests, uuid.Nil, nil
	case open == nil:
		var based *uuid.UUID
		if approved != nil {
			based = &approved.ID
		}
		d, err = content.CreateDraft(actx, tx, rid, iid, editorOf(a), c, based, s.now())
		if isRevisionRace(err) {
			// The item lock makes this unreachable; if another writer
			// still got in, the save is a conflict, never a 500.
			return none, nil, uuid.Nil, s.conflict(ctx, "revision", iid, in.Version, 0)
		}
	case open.State == content.StateDraft:
		d, err = content.SaveDraft(actx, tx, rid, iid, editorOf(a), *open, c)
	default: // changes requested, or waiting and replaced by this save
		if waiting {
			if err := content.SetAsideReplaced(actx, tx, rid, open.ID, requests, s.now()); err != nil {
				return none, nil, uuid.Nil, err
			}
		}
		d, err = content.ReviseDraft(actx, tx, rid, iid, editorOf(a), *open, c, s.now())
	}
	if errors.Is(err, content.ErrStale) {
		return none, nil, uuid.Nil, s.conflict(ctx, "revision", open.ID, in.Version, open.Version)
	}
	if err != nil {
		return none, nil, uuid.Nil, err
	}
	event, err = s.finish(actx, tx, p, rid, iid, a, &d, prior, conf, in.Confirmation)
	if err != nil || event == uuid.Nil {
		return d, requests, event, err
	}
	return d, requests, event, s.tell(ctx, tx, p, rid, a, teamchange.KindText, "item", iid, event, changed("content"))
}

// idOrNil is the ID, or the zero ID when there is none.
func idOrNil(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

// inApp is a confirmation that a gives now, in the app.
func (s *Service) inApp(a Actor) *content.Confirmation {
	return &content.Confirmation{By: a.UserID, At: s.now(), Via: content.ViaApp}
}

// finish gives the saved draft d its confirmation and, unless the team is
// still preparing the menu, approves it: restaurant_approver for the
// restaurant, menuly_on_request for the team. prior and conf are the version
// that was edited and its confirmation. It returns the approval's event, nil
// when the draft stays a draft. d takes the new state and confirmation.
func (s *Service) finish(ctx context.Context, tx pgx.Tx, p teamchange.Pass, rid, item uuid.UUID, a Actor, d *content.Draft,
	prior *content.ItemContent, conf *content.Confirmation, in Confirmation) (uuid.UUID, error) {
	next := content.Carry(prior, conf, d.Content)
	record := false
	if next == nil && !a.Internal && in.MayConfirm && content.DietaryState(d.Content, nil) == content.DietaryNeeded &&
		content.ConfirmedBySave(prior, conf, d.Content, in.Confirm) {
		next, record = s.inApp(a), true
	}
	if err := content.SetConfirmation(ctx, tx, rid, d.ID, next, record); err != nil {
		return uuid.Nil, err
	}
	d.Confirmation = next
	if a.Internal && !p.Ended {
		// The team's draft is now the English its translations are written for.
		english := translation.Text{Name: d.Content.NameEN, Description: d.Content.DescriptionEN, Ingredients: d.Content.IngredientsEN,
			Portion: d.Content.PortionEN}
		return uuid.Nil, translation.SourceEdited(ctx, tx, rid,
			translation.Subject{Type: translation.SubjectItem, ID: item}, translation.SourceHash(english), s.now())
	}
	input := content.ApproveInput{Revision: d.ID, SHA256: d.SHA256,
		Approver: content.Approver{UserID: a.UserID, Internal: a.Internal, HasDietary: in.MayConfirm},
		Capacity: content.CapacityRestaurantApprover, Channel: content.ChannelSaveAndApprove}
	if a.Internal {
		input.Capacity, input.ChangeRequest = content.CapacityOnRequest, p.Request
	}
	var event uuid.UUID
	input.Event = &event
	if _, err := content.Approve(ctx, tx, rid, input, s.now()); err != nil {
		return uuid.Nil, s.invalid(ctx, "revision", err)
	}
	d.State = content.StateApproved
	return event, nil
}

// checkOffers checks the offers of validated content c against the item's price
// entries and price mode, as they are now. sent is the offers in the client's
// order, for the error field names. The caller holds the item lock.
func (s *Service) checkOffers(ctx context.Context, q *store.Queries, rid, iid uuid.UUID, priceMode string, sent []content.Offer, c content.ItemContent) error {
	if len(c.Offers) == 0 {
		return nil
	}
	rows, err := q.ListItemPriceEntries(ctx, store.ListItemPriceEntriesParams{RestaurantID: rid, ItemID: iid})
	if err != nil {
		return fmt.Errorf("list price entries: %w", err)
	}
	entries := make(map[uuid.UUID]int64, len(rows))
	for _, r := range rows {
		entries[r.ID] = r.AmountPaise
	}
	return s.invalid(ctx, "revision", content.ValidateOffersAsSent(sent, c, entries, priceMode))
}

// checkPairs holds "Pairs well with" (D-191) to dishes of this restaurant other
// than dish iid. A dish archived meanwhile is left out of c, so that it does not
// stop a Save.
func (s *Service) checkPairs(ctx context.Context, q *store.Queries, rid, iid uuid.UUID, c *content.ItemContent) error {
	if len(c.PairsWith) == 0 {
		return nil
	}
	rows, err := q.PairableItems(ctx, store.PairableItemsParams{RestaurantID: rid, Ids: c.PairsWith})
	if err != nil {
		return fmt.Errorf("read paired dishes: %w", err)
	}
	archived := make(map[uuid.UUID]bool, len(rows))
	for _, r := range rows {
		archived[r.ID] = r.Archived
	}
	errs := map[string]string{}
	kept := []uuid.UUID{}
	for i, id := range c.PairsWith {
		gone, ok := archived[id]
		switch {
		case !ok || id == iid:
			errs[fmt.Sprintf("pairs_with[%d]", i)] = "item_unknown"
		case !gone:
			kept = append(kept, id)
		}
	}
	if len(errs) != 0 {
		return s.invalid(ctx, "revision", apperr.Invalid(codeValidation, errs))
	}
	c.PairsWith = kept
	return nil
}
