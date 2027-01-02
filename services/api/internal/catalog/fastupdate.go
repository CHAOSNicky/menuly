package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/catalog/store"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
)

// Values of the fast-update fields (doc 05 §3.3).
var (
	availabilities  = []string{"available", "unavailable"}
	displayRules    = []string{"hide", "show_as_unavailable"}
	visibilityTerms = []string{VisibilityVisible, VisibilityHidden}
)

func invalidField(field, code string) error {
	return apperr.Invalid(codeValidation, map[string]string{field: code})
}

// entryLabel is a price entry's label as events record it: the standard
// label's code or the custom text, nil for an unlabelled single entry.
func entryLabel(e PriceEntry) any {
	switch {
	case e.LabelCode != "":
		return e.LabelCode
	case e.LabelCustom != "":
		return e.LabelCustom
	}
	return nil
}

// priceList is the before or after list of item.prices_updated.
func priceList(entries []PriceEntry) []map[string]any {
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		out = append(out, map[string]any{"label": entryLabel(e), "amount_paise": e.AmountPaise})
	}
	return out
}

func storedEntry(r store.ListItemPriceEntriesRow) PriceEntry {
	id := r.ID
	return PriceEntry{ID: &id, LabelCode: r.LabelCode.String, LabelCustom: r.LabelCustom.String, AmountPaise: r.AmountPaise}
}

// amounts is a price list as the Owner's notice keeps it: the amounts in
// paise, without labels.
func amounts(entries []PriceEntry) string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, strconv.FormatInt(e.AmountPaise, 10))
	}
	return strings.Join(out, ",")
}

// sameEntry reports whether the request's entry e keeps the stored entry s
// as it is.
func sameEntry(e, s PriceEntry) bool {
	return e.ID != nil && s.ID != nil && *e.ID == *s.ID && e.LabelCode == s.LabelCode && e.LabelCustom == s.LabelCustom &&
		e.AmountPaise == s.AmountPaise
}

// UpdatePrices replaces an item's price mode and price entries (a fast-update
// field, D-44, D-63), guarded by the item's version. An entry that carries an
// ID of this item is updated in place, so edits and reorders keep the ID that
// offers key on (T8); an entry without an ID is new; a stored entry the
// request does not list is deleted. An ID that is not this item's is 422
// `prices[i].id: entry_unknown`. A price may fall to or below an offer: it is
// saved, the offer stops showing and OffersOff (or OffersGone) tells the person. All of it is
// one transaction, and the deferred trigger of the entry rules is the last
// guard. A request that changes nothing returns the item as it is: no version,
// no event. It does not touch the item's draft.
func (s *Service) UpdatePrices(ctx context.Context, rid, iid uuid.UUID, a Actor, mode string, entries []PriceEntry, version int32) (MenuItem, error) {
	dup := map[string]string{}
	seen := map[uuid.UUID]bool{}
	for i, e := range entries {
		if e.ID == nil {
			continue
		}
		if seen[*e.ID] {
			dup[fmt.Sprintf("prices[%d].id", i)] = "entry_unknown"
		}
		seen[*e.ID] = true
	}
	var dupErr error
	if len(dup) != 0 {
		dupErr = apperr.Invalid(codeValidation, dup)
	}
	clean, perr := ValidatePrices(mode, entries)
	if err := mergeInvalid(perr, dupErr); err != nil {
		return MenuItem{}, s.invalid(ctx, "item", err)
	}

	var out MenuItem
	err := s.change(ctx, rid, a, teamchange.Op{}, livemenu.KindFast, func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error {
		q := store.New(tx)
		cur, err := s.lockItemVersion(ctx, q, rid, iid, version)
		if err != nil {
			return err
		}
		rows, err := q.ListItemPriceEntries(ctx, store.ListItemPriceEntriesParams{RestaurantID: rid, ItemID: iid})
		if err != nil {
			return fmt.Errorf("list price entries: %w", err)
		}
		before := make([]PriceEntry, 0, len(rows))
		stored := map[uuid.UUID]bool{}
		for _, r := range rows {
			before = append(before, storedEntry(r))
			stored[r.ID] = true
		}
		unknown := map[string]string{}
		for i, e := range clean {
			if e.ID != nil && !stored[*e.ID] {
				unknown[fmt.Sprintf("prices[%d].id", i)] = "entry_unknown"
			}
		}
		if len(unknown) != 0 {
			return s.invalid(ctx, "item", apperr.Invalid(codeValidation, unknown))
		}
		changed := cur.PriceMode != mode || len(before) != len(clean)
		for i := 0; !changed && i < len(clean); i++ {
			changed = !sameEntry(clean[i], before[i])
		}
		if !changed {
			live.Kind = ""
			out = MenuItem{ID: iid, CategoryID: cur.CategoryID, PriceMode: cur.PriceMode, Prices: before, Version: cur.Version}
			out.OffersOff, out.OffersGone, err = content.OffersNotShown(ctx, tx, rid, iid, s.now())
			return err
		}
		keep := map[uuid.UUID]bool{}
		for _, e := range clean {
			if e.ID != nil {
				keep[*e.ID] = true
			}
		}
		for _, r := range rows {
			if !keep[r.ID] {
				if err := q.DeletePriceEntry(ctx, store.DeletePriceEntryParams{RestaurantID: rid, ItemID: iid, ID: r.ID}); err != nil {
					return fmt.Errorf("delete price entry: %w", err)
				}
			}
		}
		after := make([]PriceEntry, 0, len(clean))
		for i, e := range clean {
			if e.ID != nil {
				if err := q.UpdatePriceEntry(ctx, store.UpdatePriceEntryParams{RestaurantID: rid, ItemID: iid, ID: *e.ID,
					LabelCode: pgText(e.LabelCode), LabelCustom: pgText(e.LabelCustom), AmountPaise: e.AmountPaise, SortOrder: int32(i)}); err != nil { //nolint:gosec // G115: at most 6 entries.
					return fmt.Errorf("update price entry: %w", err)
				}
			} else {
				price := priceParams(rid, iid, e, i)
				if err := q.InsertPriceEntry(ctx, price); err != nil {
					return fmt.Errorf("insert price entry: %w", err)
				}
				id := price.ID
				e.ID = &id
			}
			after = append(after, e)
		}
		if err := q.SetItemPriceMode(ctx, store.SetItemPriceModeParams{RestaurantID: rid, ID: iid, PriceMode: mode, Now: ts(s.now())}); err != nil {
			return fmt.Errorf("set price mode: %w", err)
		}
		out = MenuItem{ID: iid, CategoryID: cur.CategoryID, PriceMode: mode, Prices: after, Version: cur.Version + 1}
		if out.OffersOff, out.OffersGone, err = content.OffersNotShown(ctx, tx, rid, iid, s.now()); err != nil {
			return err
		}
		published, err := publishing.Published(ctx, tx, rid, iid)
		if err != nil {
			return err
		}
		event, err := audit.Record(auditCtx(ctx, a), tx, audit.Event{Name: "item.prices_updated", RestaurantID: rid, TargetType: "item", TargetID: iid,
			Payload: map[string]any{"before": priceList(before), "after": priceList(after), "price_mode_before": cur.PriceMode,
				"price_mode_after": mode, "in_published_baseline": published}})
		if err != nil {
			return err
		}
		live.EventID = event
		return s.tell(ctx, tx, p, rid, a, teamchange.KindPrice, "item", iid, event,
			teamchange.Detail{From: amounts(before), To: amounts(after)})
	})
	if err != nil {
		return MenuItem{}, err
	}
	return out, nil
}

func pgText(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// ruleOf is an item's stored display rule as an event records it.
func ruleOf(t pgtype.Text) any {
	if !t.Valid {
		return nil
	}
	return t.String
}

// SetAvailability marks an item available or unavailable (a fast-update
// field). A value the item already has changes nothing. It returns the item's
// version.
func (s *Service) SetAvailability(ctx context.Context, rid, iid uuid.UUID, a Actor, availability string, version int32) (int32, error) {
	if !slices.Contains(availabilities, availability) {
		return 0, s.invalid(ctx, "item", invalidField("availability", "availability_invalid"))
	}
	newVersion := version
	err := s.change(ctx, rid, a, teamchange.Op{}, livemenu.KindFast, func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error {
		q := store.New(tx)
		cur, err := s.lockItemVersion(ctx, q, rid, iid, version)
		if err != nil {
			return err
		}
		if cur.Availability == availability {
			live.Kind = ""
			return nil
		}
		if err := q.SetItemAvailability(ctx, store.SetItemAvailabilityParams{RestaurantID: rid, ID: iid, Availability: availability, Now: ts(s.now())}); err != nil {
			return fmt.Errorf("set availability: %w", err)
		}
		newVersion = version + 1
		published, err := publishing.Published(ctx, tx, rid, iid)
		if err != nil {
			return err
		}
		event, err := audit.Record(auditCtx(ctx, a), tx, audit.Event{Name: "item.availability_updated", RestaurantID: rid, TargetType: "item", TargetID: iid,
			Payload: map[string]any{"from": cur.Availability, "to": availability, "unavailable_display": ruleOf(cur.UnavailableDisplay),
				"in_published_baseline": published}})
		if err != nil {
			return err
		}
		live.EventID = event
		return s.tell(ctx, tx, p, rid, a, teamchange.KindAvailability, "item", iid, event,
			teamchange.Detail{From: cur.Availability, To: availability})
	})
	if err != nil {
		return 0, err
	}
	return newVersion, nil
}

// SetUnavailableDisplay sets what the item does while it is unavailable: hide,
// show as unavailable, or nil to follow the restaurant's default. The event is
// item.availability_updated with from equal to to (doc 09 §4.5).
func (s *Service) SetUnavailableDisplay(ctx context.Context, rid, iid uuid.UUID, a Actor, rule *string, version int32) (int32, error) {
	if rule != nil && !slices.Contains(displayRules, *rule) {
		return 0, s.invalid(ctx, "item", invalidField("unavailable_display", "unavailable_display_invalid"))
	}
	var want pgtype.Text
	if rule != nil {
		want = pgtype.Text{String: *rule, Valid: true}
	}
	newVersion := version
	err := s.change(ctx, rid, a, teamchange.Op{}, livemenu.KindFast, func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error {
		q := store.New(tx)
		cur, err := s.lockItemVersion(ctx, q, rid, iid, version)
		if err != nil {
			return err
		}
		if cur.UnavailableDisplay == want {
			live.Kind = ""
			return nil
		}
		if err := q.SetItemUnavailableDisplay(ctx, store.SetItemUnavailableDisplayParams{RestaurantID: rid, ID: iid, UnavailableDisplay: want,
			Now: ts(s.now())}); err != nil {
			return fmt.Errorf("set unavailable display: %w", err)
		}
		newVersion = version + 1
		published, err := publishing.Published(ctx, tx, rid, iid)
		if err != nil {
			return err
		}
		event, err := audit.Record(auditCtx(ctx, a), tx, audit.Event{Name: "item.availability_updated", RestaurantID: rid, TargetType: "item", TargetID: iid,
			Payload: map[string]any{"from": cur.Availability, "to": cur.Availability, "unavailable_display": ruleOf(want),
				"in_published_baseline": published}})
		if err != nil {
			return err
		}
		live.EventID = event
		return s.tell(ctx, tx, p, rid, a, teamchange.KindAvailability, "item", iid, event,
			teamchange.Detail{Fields: []string{"unavailable_display"}, From: cur.UnavailableDisplay.String, To: want.String})
	})
	if err != nil {
		return 0, err
	}
	return newVersion, nil
}

// SetItemVisibility hides or shows an item (a fast-update field, and the
// restaurant's emergency path, D-94). An item that is not yet published uses
// the same call. A value the item already has changes nothing.
func (s *Service) SetItemVisibility(ctx context.Context, rid, iid uuid.UUID, a Actor, visibility string, version int32) (int32, error) {
	if !slices.Contains(visibilityTerms, visibility) {
		return 0, s.invalid(ctx, "item", invalidField("visibility", "visibility_invalid"))
	}
	newVersion := version
	err := s.change(ctx, rid, a, teamchange.Op{Hide: visibility == VisibilityHidden}, livemenu.KindFast, func(tx pgx.Tx,
		p teamchange.Pass, live *livemenu.Change,
	) error {
		q := store.New(tx)
		cur, err := s.lockItemVersion(ctx, q, rid, iid, version)
		if err != nil {
			return err
		}
		if cur.Visibility == visibility {
			live.Kind = ""
			return nil
		}
		if err := q.SetItemVisibility(ctx, store.SetItemVisibilityParams{RestaurantID: rid, ID: iid, Visibility: visibility, Now: ts(s.now())}); err != nil {
			return fmt.Errorf("set visibility: %w", err)
		}
		newVersion = version + 1
		event, err := audit.Record(auditCtx(ctx, a), tx, audit.Event{Name: "item.structure_updated", RestaurantID: rid, TargetType: "item", TargetID: iid,
			Payload: map[string]any{"changes": []string{"visibility"}}})
		if err != nil {
			return err
		}
		live.EventID = event
		return s.tell(ctx, tx, p, rid, a, teamchange.KindVisibility, "item", iid, event,
			teamchange.Detail{From: cur.Visibility, To: visibility})
	})
	if err != nil {
		return 0, err
	}
	return newVersion, nil
}

// setting changes one of the restaurant's menu settings in tenancy and records
// its event; version is the restaurant's. Search indexing is no part of the
// menu, so it writes no version and renders nothing.
func (s *Service) setting(ctx context.Context, rid uuid.UUID, a Actor, field, value string, version int32, event string, hide bool,
	set func(context.Context, pgx.Tx, uuid.UUID, string, int32) (string, int32, error)) (int32, error) {
	newVersion := version
	op := teamchange.Op{Hide: hide, UpdatesRestaurant: true}
	err := s.change(ctx, rid, a, op, livemenu.KindFast, func(tx pgx.Tx, p teamchange.Pass, live *livemenu.Change) error {
		from, v, err := set(ctx, tx, rid, value, version)
		switch {
		case errors.Is(err, tenancy.ErrVersionConflict):
			return s.conflict(ctx, "restaurant", rid, version, v)
		case err != nil:
			return s.invalid(ctx, "restaurant", err)
		case from == value:
			live.Kind = ""
			return nil
		}
		newVersion = v
		recorded, err := audit.Record(auditCtx(ctx, a), tx, audit.Event{Name: event, RestaurantID: rid, TargetType: "restaurant", TargetID: rid,
			Payload: map[string]any{"from": from, "to": value}})
		if err != nil {
			return err
		}
		live.EventID = recorded
		if field == fieldSearchIndexable {
			live.Kind = ""
		}
		return s.tell(ctx, tx, p, rid, a, teamchange.KindSettings, "restaurant", rid, recorded,
			teamchange.Detail{Fields: []string{field}, From: from, To: value})
	})
	if err != nil {
		return 0, err
	}
	return newVersion, nil
}

// SetTaxDisplay sets how the menu's prices show tax (a fast-update field,
// D-44), guarded by the restaurant's version.
func (s *Service) SetTaxDisplay(ctx context.Context, rid uuid.UUID, a Actor, value string, version int32) (int32, error) {
	return s.setting(ctx, rid, a, "tax_display", value, version, "restaurant.tax_display_changed", false, tenancy.SetTaxDisplay)
}

// SetUnavailableDefault sets what an unavailable item does when it has no rule
// of its own, guarded by the restaurant's version.
func (s *Service) SetUnavailableDefault(ctx context.Context, rid uuid.UUID, a Actor, value string, version int32) (int32, error) {
	// "Hide" for the whole menu needs no request (D-107, D-144).
	return s.setting(ctx, rid, a, "unavailable_default", value, version, "restaurant.unavailable_default_changed", value == "hide",
		tenancy.SetUnavailableDefault)
}

const fieldSearchIndexable = "search_indexable"

// SetSearchIndexing sets whether search engines may list the menu (D-34),
// guarded by the restaurant's version. The record and the Owner's notice name
// the value in words.
func (s *Service) SetSearchIndexing(ctx context.Context, rid uuid.UUID, a Actor, value bool, version int32) (int32, error) {
	word := map[bool]string{true: "on", false: "off"}
	return s.setting(ctx, rid, a, fieldSearchIndexable, word[value], version, "restaurant.search_indexing_changed", false,
		func(ctx context.Context, tx pgx.Tx, rid uuid.UUID, _ string, version int32) (string, int32, error) {
			from, v, err := tenancy.SetSearchIndexing(ctx, tx, rid, value, version)
			return word[from], v, err
		})
}
