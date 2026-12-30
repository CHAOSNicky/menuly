// Package publishing keeps the versions of the live menu (doc 03 §7, doc 05
// §3.8). A version is what the restaurant had approved at one moment: its
// dishes, categories, translations and branding. A row of it holds from the
// version that brought it to the first version without it, so a Save writes
// only what it changed. Prices, sold-out marks and hidden dishes are not part
// of a version (D-63).
package publishing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/publishing/store"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// Service takes changes of the menu into its live versions.
type Service struct {
	Pool  *pgxpool.Pool
	Queue *river.Client[pgx.Tx]
	Now   func() time.Time
	Menu  Menu // puts categories and dishes back on a restore; required for Restore
}

var _ livemenu.Hook = (*Service)(nil)

// Changes says what a version changed, by ID; it holds no text of the menu.
type Changes struct {
	ItemsAdded          []uuid.UUID `json:"items_added"`
	ItemsChanged        []uuid.UUID `json:"items_changed"`
	ItemsRemoved        []uuid.UUID `json:"items_removed"`
	PhotosChanged       []uuid.UUID `json:"photos_changed"` // dishes that show another photo, or none now
	CategoriesAdded     []uuid.UUID `json:"categories_added"`
	CategoriesChanged   []uuid.UUID `json:"categories_changed"`
	CategoriesRemoved   []uuid.UUID `json:"categories_removed"`
	BrandingChanged     bool        `json:"branding_changed"`
	TranslationsChanged bool        `json:"translations_changed"`
}

// counts is the diff_counts of an event (doc 09 §4.7).
func (c Changes) counts() map[string]any {
	return map[string]any{
		"items_added": len(c.ItemsAdded), "items_changed": len(c.ItemsChanged), "items_removed": len(c.ItemsRemoved),
		"photos_changed":   len(c.PhotosChanged),
		"categories_added": len(c.CategoriesAdded), "categories_changed": len(c.CategoriesChanged),
		"categories_removed": len(c.CategoriesRemoved),
		"branding_changed":   c.BrandingChanged, "translations_changed": c.TranslationsChanged,
	}
}

// Changed implements livemenu.Hook. A restaurant without a version has no live
// menu, so only its first publication does anything. A fast change only asks
// for a render, and so can never publish content (D-63).
func (s *Service) Changed(ctx context.Context, tx pgx.Tx, rid uuid.UUID, c livemenu.Change, now time.Time) error {
	_, err := s.changed(ctx, tx, rid, c, now)
	return err
}

// changed is Changed with the publication.activated event of the version it
// wrote; uuid.Nil when it wrote none.
func (s *Service) changed(ctx context.Context, tx pgx.Tx, rid uuid.UUID, c livemenu.Change, now time.Time) (uuid.UUID, error) {
	trigger := "change"
	switch c.Kind {
	case livemenu.KindFirst:
		trigger = "publish"
	case livemenu.KindRestore:
		trigger = "restore"
	case livemenu.KindSave, livemenu.KindFast:
	default:
		return uuid.Nil, fmt.Errorf("publishing: unknown kind of change %q", c.Kind)
	}
	q := store.New(tx)
	// The lock is taken before looking for a version, so a change beside the
	// first publication waits for it and is not missed.
	latest, err := lockAndLatest(ctx, q, rid)
	if err != nil {
		return uuid.Nil, err
	}
	if latest.VersionNo == 0 && c.Kind != livemenu.KindFirst {
		return uuid.Nil, nil
	}
	version, event := latest.VersionNo, uuid.Nil
	if c.Kind != livemenu.KindFast {
		if version, event, err = sync(ctx, tx, rid, c, now); err != nil {
			return uuid.Nil, err
		}
		// A change without a record of its own, as a Publish is, is recorded by
		// the version it wrote.
		if c.EventID == uuid.Nil {
			c.EventID = event
		}
	}
	if version == 0 { // a first publication of nothing: no menu to render
		return event, nil
	}
	if _, err := s.Queue.InsertTx(ctx, tx, RenderArgs{RestaurantID: rid, Trigger: trigger, EventID: c.EventID}, nil); err != nil {
		return uuid.Nil, fmt.Errorf("enqueue %s: %w", RenderKind, err)
	}
	return event, nil
}

// lockAndLatest takes the publish lock of rid and loads its newest version;
// version 0 when it has none.
func lockAndLatest(ctx context.Context, q *store.Queries, rid uuid.UUID) (store.LatestPublicationRow, error) {
	if err := q.PublishLock(ctx, rid); err != nil {
		return store.LatestPublicationRow{}, fmt.Errorf("take the publish lock: %w", err)
	}
	latest, err := q.LatestPublication(ctx, rid)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return store.LatestPublicationRow{}, fmt.Errorf("load the newest version: %w", err)
	}
	return latest, nil
}

// Sync writes a version of rid's live menu when what is approved differs from
// the newest version, and records publication.activated. It returns the
// restaurant's newest version number and whether this call wrote it. It takes
// the publish lock, so it belongs at the end of a transaction.
func Sync(ctx context.Context, tx pgx.Tx, rid uuid.UUID, c livemenu.Change, now time.Time) (version int32, changed bool, err error) {
	version, event, err := sync(ctx, tx, rid, c, now)
	return version, event != uuid.Nil, err
}

// sync is Sync with the ID of the publication.activated event of the version it
// wrote; uuid.Nil when it wrote none.
func sync(ctx context.Context, tx pgx.Tx, rid uuid.UUID, c livemenu.Change, now time.Time) (
	version int32, event uuid.UUID, err error,
) {
	switch c.Kind {
	case livemenu.KindFirst, livemenu.KindSave, livemenu.KindRestore:
	default:
		return 0, uuid.Nil, fmt.Errorf("publishing: a %q change writes no version", c.Kind)
	}
	q := store.New(tx)
	latest, err := lockAndLatest(ctx, q, rid)
	if err != nil {
		return 0, uuid.Nil, err
	}
	d, err := compare(ctx, tx, rid, latest.BrandingRevisionID)
	if err != nil {
		return 0, uuid.Nil, err
	}
	if !d.differs() {
		return latest.VersionNo, uuid.Nil, nil
	}
	version = latest.VersionNo + 1
	changes, err := json.Marshal(d.changes)
	if err != nil {
		return 0, uuid.Nil, fmt.Errorf("encode the changes: %w", err)
	}
	var request uuid.NullUUID
	if c.Request != nil {
		request = uuid.NullUUID{UUID: *c.Request, Valid: true}
	}
	restored := pgtype.Int4{Int32: c.RestoredFrom, Valid: c.Kind == livemenu.KindRestore}
	if err := q.InsertPublication(ctx, store.InsertPublicationParams{
		RestaurantID: rid, VersionNo: version, Kind: c.Kind, ActorUserID: c.Actor.UserID, ChangeRequestID: request,
		RestoredFrom: restored, BrandingRevisionID: d.branding, Changes: changes,
		CreatedAt: pgtype.Timestamptz{Time: now, Valid: true},
	}); err != nil {
		return 0, uuid.Nil, fmt.Errorf("write version %d: %w", version, err)
	}
	if err := d.write(ctx, q, rid, version); err != nil {
		return 0, uuid.Nil, err
	}
	var restoredFrom *int32
	if restored.Valid {
		restoredFrom = &restored.Int32
	}
	event, err = audit.Record(ctx, tx, audit.Event{Name: "publication.activated", RestaurantID: rid,
		TargetType: "restaurant", TargetID: rid, Payload: map[string]any{
			"version_no": version, "kind": c.Kind, "published_by": c.Actor.UserID, "restored_from": restoredFrom,
			"change_request_id": c.Request, "items_in_baseline": d.dishes, "diff_counts": d.changes.counts(),
		}})
	if err != nil {
		return 0, uuid.Nil, err
	}
	return version, event, nil
}

// Drift lists the subjects where the approved menu and the newest version
// differ, as "item:<id>", "category:<id>", "branding" and
// "translation:<subject>:<key>:<locale>". It leaves out the names of price
// labels: a label that comes back shows English until the next Save. It is for
// tests.
func Drift(ctx context.Context, tx pgx.Tx, rid uuid.UUID) ([]string, error) {
	latest, err := store.New(tx).LatestPublication(ctx, rid)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("load the newest version: %w", err)
	}
	d, err := compare(ctx, tx, rid, latest.BrandingRevisionID)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, id := range slices.Concat(d.items.added, d.items.changed, d.items.removed) {
		out = append(out, "item:"+id.String())
	}
	for _, id := range slices.Concat(d.categories.added, d.categories.changed, d.categories.removed) {
		out = append(out, "category:"+id.String())
	}
	if d.changes.BrandingChanged {
		out = append(out, "branding")
	}
	out = append(out, d.translated...)
	slices.Sort(out)
	return slices.Compact(out), nil
}

// difference is what separates the approved menu of a restaurant from the open
// rows of its newest version.
type difference struct {
	changes      Changes
	items        delta
	categories   delta
	translations delta         // by translation ID: an approved text never changes
	translated   []string      // the subjects of translations that differ, price labels left out
	branding     uuid.NullUUID // the approved branding
	dishes       int           // the dishes of the approved menu
}

// delta sorts the IDs of two states: only approved, different, only live.
type delta struct{ added, changed, removed []uuid.UUID }

func (d delta) closing() []uuid.UUID { return slices.Concat(d.changed, d.removed) }
func (d delta) opening() []uuid.UUID { return slices.Concat(d.added, d.changed) }
func (d delta) any() bool            { return len(d.added)+len(d.changed)+len(d.removed) > 0 }

func deltaOf[V comparable](approved, live map[uuid.UUID]V) delta {
	d := delta{added: []uuid.UUID{}, changed: []uuid.UUID{}, removed: []uuid.UUID{}}
	for id, want := range approved {
		switch have, ok := live[id]; {
		case !ok:
			d.added = append(d.added, id)
		case have != want:
			d.changed = append(d.changed, id)
		}
	}
	for id := range live {
		if _, ok := approved[id]; !ok {
			d.removed = append(d.removed, id)
		}
	}
	for _, ids := range [][]uuid.UUID{d.added, d.changed, d.removed} {
		slices.SortFunc(ids, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	}
	return d
}

func (d difference) differs() bool {
	return d.items.any() || d.categories.any() || d.translations.any() || d.changes.BrandingChanged
}

// write closes the rows that no longer hold and opens the new ones.
func (d difference) write(ctx context.Context, q *store.Queries, rid uuid.UUID, version int32) error {
	steps := []struct {
		name string
		ids  []uuid.UUID
		run  func(ids []uuid.UUID) error
	}{
		{"close dishes", d.items.closing(), func(ids []uuid.UUID) error {
			return q.CloseItems(ctx, store.CloseItemsParams{RestaurantID: rid, VersionNo: version, Ids: ids})
		}},
		{"close categories", d.categories.closing(), func(ids []uuid.UUID) error {
			return q.CloseCategories(ctx, store.CloseCategoriesParams{RestaurantID: rid, VersionNo: version, Ids: ids})
		}},
		{"close translations", d.translations.closing(), func(ids []uuid.UUID) error {
			return q.CloseTranslations(ctx, store.CloseTranslationsParams{RestaurantID: rid, VersionNo: version, Ids: ids})
		}},
		{"add dishes", d.items.opening(), func(ids []uuid.UUID) error {
			return q.OpenItemRows(ctx, store.OpenItemRowsParams{RestaurantID: rid, VersionNo: version, Ids: ids})
		}},
		{"add categories", d.categories.opening(), func(ids []uuid.UUID) error {
			return q.OpenCategoryRows(ctx, store.OpenCategoryRowsParams{RestaurantID: rid, VersionNo: version, Ids: ids})
		}},
		{"add translations", d.translations.opening(), func(ids []uuid.UUID) error {
			return q.OpenTranslationRows(ctx, store.OpenTranslationRowsParams{RestaurantID: rid, VersionNo: version, Ids: ids})
		}},
	}
	for _, s := range steps {
		if len(s.ids) == 0 {
			continue
		}
		if err := s.run(s.ids); err != nil {
			return fmt.Errorf("%s of version %d: %w", s.name, version, err)
		}
	}
	return nil
}

// changesBackTo is what version holds that differs from the newest one: what
// going back to it would change.
func changesBackTo(ctx context.Context, q *store.Queries, rid uuid.UUID, version int32) (Changes, error) {
	var d difference
	held, err := q.VersionDishPlaces(ctx, store.VersionDishPlacesParams{RestaurantID: rid, VersionNo: version})
	if err != nil {
		return d.changes, fmt.Errorf("load the dishes: %w", err)
	}
	want := make([]store.OpenItemsRow, len(held))
	for i, v := range held {
		want[i] = store.OpenItemsRow{ItemID: v.ItemID, RevisionID: v.RevisionID, PhotoVersionID: v.PhotoVersionID,
			CategoryID: v.CategoryID, SortOrder: v.SortOrder}
	}
	open, err := q.OpenItems(ctx, rid)
	if err != nil {
		return d.changes, fmt.Errorf("load the live dishes: %w", err)
	}
	d.items, d.changes.PhotosChanged = itemDelta(dishStates(want), dishStates(open))

	heldCategories, err := q.VersionCategoryPlaces(ctx, store.VersionCategoryPlacesParams{RestaurantID: rid, VersionNo: version})
	if err != nil {
		return d.changes, fmt.Errorf("load the categories: %w", err)
	}
	wantCategories := make([]store.OpenCategoriesRow, len(heldCategories))
	for i, c := range heldCategories {
		wantCategories[i] = store.OpenCategoriesRow(c)
	}
	openCategories, err := q.OpenCategories(ctx, rid)
	if err != nil {
		return d.changes, fmt.Errorf("load the live categories: %w", err)
	}
	d.categories = deltaOf(categoryStates(wantCategories), categoryStates(openCategories))

	translations, err := q.VersionTranslations(ctx, store.VersionTranslationsParams{RestaurantID: rid, VersionNo: version})
	if err != nil {
		return d.changes, fmt.Errorf("load the translations: %w", err)
	}
	openTranslations, err := q.OpenTranslations(ctx, rid)
	if err != nil {
		return d.changes, fmt.Errorf("load the live translations: %w", err)
	}
	wantSet, haveSet := map[uuid.UUID]struct{}{}, map[uuid.UUID]struct{}{}
	for _, id := range translations {
		wantSet[id] = struct{}{}
	}
	for _, t := range openTranslations {
		haveSet[t.TranslationID] = struct{}{}
	}
	d.translations = deltaOf(wantSet, haveSet)

	branding, err := q.VersionBranding(ctx, store.VersionBrandingParams{RestaurantID: rid, VersionNo: version})
	if err != nil {
		return d.changes, fmt.Errorf("load the branding: %w", err)
	}
	latest, err := q.LatestPublication(ctx, rid)
	if err != nil {
		return d.changes, fmt.Errorf("load the newest version: %w", err)
	}
	d.changes.BrandingChanged = branding != latest.BrandingRevisionID
	d.named()
	return d.changes, nil
}

// compare reads the approved menu of rid and the open rows of its newest
// version, whose branding is liveBranding.
func compare(ctx context.Context, tx pgx.Tx, rid uuid.UUID, liveBranding uuid.NullUUID) (difference, error) {
	q := store.New(tx)
	var d difference
	if err := d.compareItems(ctx, q, rid); err != nil {
		return d, err
	}
	if err := d.compareCategories(ctx, q, rid); err != nil {
		return d, err
	}
	if err := d.compareTranslations(ctx, tx, q, rid); err != nil {
		return d, err
	}
	var err error
	if d.branding, err = q.ApprovedBranding(ctx, rid); err != nil {
		return d, fmt.Errorf("load the approved branding: %w", err)
	}
	d.changes.BrandingChanged = d.branding != liveBranding
	d.named()
	return d, nil
}

// named puts what the deltas found into changes.
func (d *difference) named() {
	d.changes.TranslationsChanged = d.translations.any()
	d.changes.ItemsAdded, d.changes.ItemsChanged, d.changes.ItemsRemoved = d.items.added, d.items.changed, d.items.removed
	d.changes.CategoriesAdded, d.changes.CategoriesChanged, d.changes.CategoriesRemoved =
		d.categories.added, d.categories.changed, d.categories.removed
}

// dishState is a dish as one side of a comparison holds it.
type dishState struct {
	revision uuid.UUID
	photo    uuid.NullUUID
	category uuid.UUID
	order    int32
}

func dishStates(rows []store.OpenItemsRow) map[uuid.UUID]dishState {
	out := make(map[uuid.UUID]dishState, len(rows))
	for _, i := range rows {
		out[i.ItemID] = dishState{i.RevisionID, i.PhotoVersionID, i.CategoryID, i.SortOrder}
	}
	return out
}

// itemDelta compares the dishes, and names those that show another photo, or
// none now.
func itemDelta(want, have map[uuid.UUID]dishState) (delta, []uuid.UUID) {
	items := deltaOf(want, have)
	photos := []uuid.UUID{}
	for _, id := range slices.Concat(items.added, items.changed, items.removed) {
		if want[id].photo != have[id].photo {
			photos = append(photos, id)
		}
	}
	return items, photos
}

func (d *difference) compareItems(ctx context.Context, q *store.Queries, rid uuid.UUID) error {
	approved, err := q.ApprovedItems(ctx, rid)
	if err != nil {
		return fmt.Errorf("load the approved dishes: %w", err)
	}
	open, err := q.OpenItems(ctx, rid)
	if err != nil {
		return fmt.Errorf("load the live dishes: %w", err)
	}
	want := make(map[uuid.UUID]dishState, len(approved))
	for _, i := range approved {
		want[i.ID] = dishState{i.ApprovedRevisionID.UUID, i.ApprovedPhotoVersionID, i.CategoryID, i.SortOrder}
	}
	d.dishes = len(want)
	d.items, d.changes.PhotosChanged = itemDelta(want, dishStates(open))
	return nil
}

// categoryState is a category as one side of a comparison holds it.
type categoryState struct {
	name  string
	order int32
}

func categoryStates(rows []store.OpenCategoriesRow) map[uuid.UUID]categoryState {
	out := make(map[uuid.UUID]categoryState, len(rows))
	for _, c := range rows {
		out[c.CategoryID] = categoryState{c.NameEn, c.SortOrder}
	}
	return out
}

func (d *difference) compareCategories(ctx context.Context, q *store.Queries, rid uuid.UUID) error {
	approved, err := q.ApprovedCategories(ctx, rid)
	if err != nil {
		return fmt.Errorf("load the categories: %w", err)
	}
	open, err := q.OpenCategories(ctx, rid)
	if err != nil {
		return fmt.Errorf("load the live categories: %w", err)
	}
	want := make(map[uuid.UUID]categoryState, len(approved))
	for _, c := range approved {
		want[c.ID] = categoryState{c.NameEn, c.SortOrder}
	}
	d.categories = deltaOf(want, categoryStates(open))
	return nil
}

func (d *difference) compareTranslations(ctx context.Context, tx pgx.Tx, q *store.Queries, rid uuid.UUID) error {
	approved, err := translation.Publishable(ctx, tx, rid)
	if err != nil {
		return fmt.Errorf("load the translations to publish: %w", err)
	}
	open, err := q.OpenTranslations(ctx, rid)
	if err != nil {
		return fmt.Errorf("load the live translations: %w", err)
	}
	subjects := map[uuid.UUID]string{}
	name := func(id uuid.UUID, subjectType, key, locale string) {
		if subjectType != translation.SubjectLabel {
			subjects[id] = "translation:" + subjectType + ":" + key + ":" + locale
		}
	}
	want := make(map[uuid.UUID]struct{}, len(approved))
	for _, t := range approved {
		want[t.ID] = struct{}{}
		name(t.ID, t.Subject.Type, t.Subject.ID.String(), t.Locale)
	}
	have := make(map[uuid.UUID]struct{}, len(open))
	for _, t := range open {
		have[t.TranslationID] = struct{}{}
		name(t.TranslationID, t.SubjectType, t.SubjectKey, t.Locale)
	}
	d.translations = deltaOf(want, have)
	for _, id := range slices.Concat(d.translations.added, d.translations.removed) {
		if s, ok := subjects[id]; ok {
			d.translated = append(d.translated, s)
		}
	}
	return nil
}
