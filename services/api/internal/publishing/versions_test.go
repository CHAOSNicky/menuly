package publishing_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
)

// changes is the `changes` of version no.
func (e *env) changes(rid uuid.UUID, no int) (c publishing.Changes) {
	e.t.Helper()
	var raw []byte
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT changes FROM publications WHERE restaurant_id = $1 AND version_no = $2`,
		rid, no).Scan(&raw); err != nil {
		e.t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		e.t.Fatal(err)
	}
	return c
}

func (e *env) versions(rid uuid.UUID) int {
	e.t.Helper()
	return e.count(`SELECT count(*) FROM publications WHERE restaurant_id = $1`, rid)
}

func (e *env) activated(rid uuid.UUID) []map[string]any {
	e.t.Helper()
	var out []map[string]any
	for _, raw := range e.rows(`SELECT payload::text FROM audit_logs
		WHERE event_name = 'publication.activated' AND restaurant_id = $1 ORDER BY (payload->>'version_no')::int`, rid) {
		var p map[string]any
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

func sorted(ids ...uuid.UUID) []uuid.UUID {
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	return ids
}

func TestFirstVersionHoldsApprovedOnly(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tiffin := e.category(restA, "Tiffin", 1)
	gone := e.category(restA, "Old", 2)
	dosa := e.dish(restA, tiffin, 1, "Masala Dosa")
	idli := e.dish(restA, tiffin, 2, "Idli")
	e.draftDish(restA, tiffin, 3)
	archived := e.dish(restA, tiffin, 4, "Poori")
	e.exec(`UPDATE menu_items SET archived_at = now() WHERE id = $1`, archived)
	e.exec(`UPDATE menu_categories SET archived_at = now() WHERE id = $1`, gone)

	c := e.change(livemenu.KindFirst)
	e.changed(restA, c)

	got := e.rows(`SELECT item_id::text FROM publication_items WHERE restaurant_id = $1 AND from_version = 1 AND to_version IS NULL ORDER BY sort_order`, restA)
	if want := []string{dosa.String(), idli.String()}; !slices.Equal(got, want) {
		t.Fatalf("dishes of version 1 = %v, want %v", got, want)
	}
	if got := e.rows(`SELECT name_en FROM publication_categories WHERE restaurant_id = $1`, restA); !slices.Equal(got, []string{"Tiffin"}) {
		t.Fatalf("categories of version 1 = %v", got)
	}
	if got := e.rows(`SELECT format('%s %s %s', version_no, kind, actor_user_id) FROM publications WHERE restaurant_id = $1`, restA); !slices.Equal(got, []string{"1 first " + e.user.String()}) {
		t.Fatalf("publications = %v", got)
	}
	changes := e.changes(restA, 1)
	if !slices.Equal(changes.ItemsAdded, sorted(dosa, idli)) || !slices.Equal(changes.CategoriesAdded, []uuid.UUID{tiffin}) {
		t.Fatalf("changes = %+v", changes)
	}
	want := []map[string]any{{
		"version_no": 1.0, "kind": "first", "published_by": e.user.String(), "restored_from": nil, "change_request_id": nil,
		"items_in_baseline": 2.0,
		"diff_counts": map[string]any{"items_added": 2.0, "items_changed": 0.0, "items_removed": 0.0, "photos_changed": 0.0,
			"categories_added": 1.0, "categories_changed": 0.0, "categories_removed": 0.0,
			"branding_changed": false, "translations_changed": false},
	}}
	if got := e.activated(restA); !reflect.DeepEqual(got, want) {
		t.Fatalf("publication.activated = %v, want %v", got, want)
	}
	if got := e.renders(restA); !slices.Equal(got, []string{"publish"}) {
		t.Fatalf("renders = %v", got)
	}
	job := e.rows(`SELECT format('%s %s', args->>'event_id', max_attempts) FROM river.river_job WHERE kind = 'publishing.render'`)
	if want := []string{c.EventID.String() + " 6"}; !slices.Equal(job, want) {
		t.Fatalf("job = %v, want %v", job, want)
	}
	if got := e.drift(restA); len(got) != 0 {
		t.Fatalf("drift = %v", got)
	}
}

// Every part of the live menu is versioned, and each change says what it was.
func TestVersionRecordsEveryKind(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tiffin, drinks := e.category(restA, "Tiffin", 1), e.category(restA, "Drinks", 2)
	dosa := e.dish(restA, tiffin, 1, "Masala Dosa")
	idli := e.dish(restA, tiffin, 2, "Idli")
	e.changed(restA, e.change(livemenu.KindFirst))

	// A photo, the branding, a translation, a renamed and an archived category
	// and an archived dish, all at once: a gap closed by one Save.
	photo := e.photo(restA, dosa)
	branding := e.branding(restA, "Asha Tiffins")
	text := e.categoryName(restA, tiffin, "Tiffin", "ತಿಂಡಿ")
	e.exec(`UPDATE menu_items SET archived_at = now() WHERE id = $1`, idli)
	e.exec(`UPDATE menu_categories SET archived_at = now() WHERE id = $1`, drinks)
	want := []string{"branding", "category:" + drinks.String(), "item:" + dosa.String(), "item:" + idli.String(),
		"translation:category_name:" + tiffin.String() + ":kn"}
	slices.Sort(want)
	if got := e.drift(restA); !slices.Equal(got, want) {
		t.Fatalf("drift before the Save = %v, want %v", got, want)
	}

	request := uuid.New()
	e.exec(`INSERT INTO change_requests (id, restaurant_id, asked_by, asked_via, asked_at, note, recorded_by)
		VALUES ($1, $2, 'Asha', 'phone', now(), 'Test', $3)`, request, restA, e.user)
	c := e.change(livemenu.KindSave)
	c.Request = &request
	e.changed(restA, c)

	got := e.changes(restA, 2)
	wantChanges := publishing.Changes{
		ItemsAdded: []uuid.UUID{}, ItemsChanged: []uuid.UUID{dosa}, ItemsRemoved: []uuid.UUID{idli},
		PhotosChanged: []uuid.UUID{dosa}, CategoriesAdded: []uuid.UUID{}, CategoriesChanged: []uuid.UUID{},
		CategoriesRemoved: []uuid.UUID{drinks}, BrandingChanged: true, TranslationsChanged: true,
	}
	if !reflect.DeepEqual(got, wantChanges) {
		t.Fatalf("changes = %+v, want %+v", got, wantChanges)
	}
	row := e.rows(`SELECT format('%s %s %s', branding_revision_id, change_request_id, restored_from) FROM publications
		WHERE restaurant_id = $1 AND version_no = 2`, restA)
	if want := []string{branding.String() + " " + request.String() + " "}; !slices.Equal(row, want) {
		t.Fatalf("version 2 = %q, want %q", row, want)
	}
	held := e.versionRows(restA, 2)
	wantHeld := []string{
		fmt.Sprintf("category %s Tiffin 1", tiffin),
		fmt.Sprintf("dish %s %s %s %s 1", dosa, e.rows(`SELECT approved_revision_id::text FROM menu_items WHERE id = $1`, dosa)[0], photo, tiffin),
		fmt.Sprintf("translation %s kn category_name %s", text, tiffin),
	}
	if !slices.Equal(held, wantHeld) {
		t.Fatalf("version 2 holds %v, want %v", held, wantHeld)
	}
	if got := e.drift(restA); len(got) != 0 {
		t.Fatalf("drift = %v", got)
	}
	if got := e.activated(restA)[1]; got["change_request_id"] != request.String() {
		t.Fatalf("publication.activated = %v", got)
	}

	// A new English name leaves its translation behind, and a version records
	// the version a restore went back to.
	e.exec(`UPDATE menu_categories SET name_en = 'Breakfast' WHERE id = $1`, tiffin)
	restore := e.change(livemenu.KindRestore)
	restore.RestoredFrom = 1
	e.changed(restA, restore)
	after := e.changes(restA, 3)
	if !after.TranslationsChanged || !slices.Equal(after.CategoriesChanged, []uuid.UUID{tiffin}) || after.BrandingChanged {
		t.Fatalf("changes of the restore = %+v", after)
	}
	if got := e.rows(`SELECT format('%s %s', kind, restored_from) FROM publications WHERE restaurant_id = $1 AND version_no = 3`, restA); !slices.Equal(got, []string{"restore 1"}) {
		t.Fatalf("version 3 = %v", got)
	}
	if got := e.renders(restA); !slices.Equal(got, []string{"publish", "change", "restore"}) {
		t.Fatalf("renders = %v", got)
	}
}

func TestSaveWritesOnlyWhatChanged(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tiffin := e.category(restA, "Tiffin", 1)
	dishes := make([]uuid.UUID, 300)
	e.do(restA, func(tx pgx.Tx) (err error) {
		for i := range dishes {
			if dishes[i], err = e.insertDish(tx, restA, tiffin, i+1); err != nil {
				return err
			}
			if _, err = e.approve(tx, restA, dishes[i], fmt.Sprintf("Dosa %d", i)); err != nil {
				return err
			}
		}
		return nil
	})
	e.changed(restA, e.change(livemenu.KindFirst))

	e.revise(restA, dishes[41], "Set Dosa")
	e.changed(restA, e.change(livemenu.KindSave))

	if got := e.rows(`SELECT item_id::text FROM publication_items WHERE restaurant_id = $1 AND to_version = 2`, restA); !slices.Equal(got, []string{dishes[41].String()}) {
		t.Fatalf("closed rows = %v", got)
	}
	if got := e.rows(`SELECT item_id::text FROM publication_items WHERE restaurant_id = $1 AND from_version = 2`, restA); !slices.Equal(got, []string{dishes[41].String()}) {
		t.Fatalf("inserted rows = %v", got)
	}
	if got := e.changes(restA, 2).ItemsChanged; !slices.Equal(got, []uuid.UUID{dishes[41]}) {
		t.Fatalf("changes.items_changed = %v", got)
	}
	if got := e.activated(restA)[1]["items_in_baseline"]; got != 300.0 {
		t.Fatalf("items_in_baseline = %v", got)
	}

	// A Save that changes nothing writes no version, and still asks for a render.
	e.changed(restA, e.change(livemenu.KindSave))
	if got := e.versions(restA); got != 2 {
		t.Fatalf("versions = %d", got)
	}
	if got := e.renders(restA); !slices.Equal(got, []string{"publish", "change", "change"}) {
		t.Fatalf("renders = %v", got)
	}
}

func TestPriceWritesNoVersion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	dosa := e.dish(restA, e.category(restA, "Tiffin", 1), 1, "Masala Dosa")
	e.changed(restA, e.change(livemenu.KindFirst))
	before := e.versionRows(restA, 1)

	e.exec(`UPDATE menu_item_price_entries SET amount_paise = 9500 WHERE item_id = $1`, dosa)
	e.changed(restA, e.change(livemenu.KindFast))

	if got := e.versions(restA); got != 1 {
		t.Fatalf("versions = %d", got)
	}
	if got := e.versionRows(restA, 1); !slices.Equal(got, before) {
		t.Fatalf("rows = %v, want %v", got, before)
	}
	if got := e.renders(restA); !slices.Equal(got, []string{"publish", "change"}) {
		t.Fatalf("renders = %v", got)
	}
}

// A price never publishes content (D-63, PB-9).
func TestPricePublishesNoContent(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	dosa := e.dish(restA, e.category(restA, "Tiffin", 1), 1, "Masala Dosa")
	e.changed(restA, e.change(livemenu.KindFirst))
	live := e.rows(`SELECT revision_id::text FROM publication_items WHERE item_id = $1 AND to_version IS NULL`, dosa)

	e.revise(restA, dosa, "Ghee Dosa") // approved, not in the live version
	e.exec(`UPDATE menu_item_price_entries SET amount_paise = 9500 WHERE item_id = $1`, dosa)
	e.changed(restA, e.change(livemenu.KindFast))

	if got := e.rows(`SELECT revision_id::text FROM publication_items WHERE item_id = $1 AND to_version IS NULL`, dosa); !slices.Equal(got, live) {
		t.Fatalf("the live text of the dish = %v, want %v", got, live)
	}
	if got := e.versions(restA); got != 1 {
		t.Fatalf("versions = %d", got)
	}
	if got := e.drift(restA); !slices.Equal(got, []string{"item:" + dosa.String()}) {
		t.Fatalf("drift = %v", got)
	}
}

// Two Saves at once: both write, the first asks Changed, the second asks and
// has to wait until the first commits.
func (e *env) atOnce(first, second func(tx pgx.Tx) error) {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	begin := func(write func(tx pgx.Tx) error) pgx.Tx {
		tx, err := e.d.Pools.Tenant.Begin(ctx)
		if err != nil {
			e.t.Fatal(err)
		}
		e.t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
		if _, err := tx.Exec(ctx, `SELECT set_config('app.restaurant_id', $1, true)`, restA.String()); err != nil {
			e.t.Fatal(err)
		}
		if err := write(tx); err != nil {
			e.t.Fatal(err)
		}
		return tx
	}
	// The second writes first, so it holds its row locks while the first asks.
	b := begin(second)
	a := begin(first)
	if err := e.svc.Changed(ctx, a, restA, e.change(livemenu.KindSave), now); err != nil {
		e.t.Fatalf("first Save: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		if err := e.svc.Changed(ctx, b, restA, e.change(livemenu.KindSave), now); err != nil {
			done <- err
			return
		}
		done <- b.Commit(ctx)
	}()
	for e.count(`SELECT count(*) FROM pg_locks l JOIN pg_database d ON d.oid = l.database
		WHERE d.datname = current_database() AND l.locktype = 'advisory' AND NOT l.granted`) == 0 {
		select {
		case err := <-done:
			e.t.Fatalf("the second Save did not wait for the first: %v", err)
		case <-ctx.Done():
			e.t.Fatal("the second Save never waited for the publish lock")
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := a.Commit(ctx); err != nil {
		e.t.Fatalf("commit the first Save: %v", err)
	}
	if err := <-done; err != nil {
		e.t.Fatalf("second Save: %v", err)
	}
}

func TestTwoSavesAtOnce(t *testing.T) {
	t.Parallel()
	// Each case is two Saves of one restaurant; they are run in both orders. A
	// case prepares what it needs and returns what its Save writes.
	type save func(e *env, category, dosa, idli uuid.UUID) func(tx pgx.Tx) error
	reviseDosa := func(e *env, _, dosa, _ uuid.UUID) func(tx pgx.Tx) error {
		return func(tx pgx.Tx) error {
			_, err := e.approve(tx, restA, dosa, "Ghee Dosa")
			return err
		}
	}
	reviseIdli := func(e *env, _, _, idli uuid.UUID) func(tx pgx.Tx) error {
		return func(tx pgx.Tx) error {
			_, err := e.approve(tx, restA, idli, "Rava Idli")
			return err
		}
	}
	// As the catalog does: the category is locked, then the dish is added.
	lockCategory := `SELECT 1 FROM menu_categories WHERE id = $1 FOR UPDATE`
	newDish := func(e *env, category, _, _ uuid.UUID) func(tx pgx.Tx) error {
		return func(tx pgx.Tx) error {
			if _, err := tx.Exec(context.Background(), lockCategory, category); err != nil {
				return err
			}
			id, err := e.insertDish(tx, restA, category, 3)
			if err != nil {
				return err
			}
			_, err = e.approve(tx, restA, id, "Vada")
			return err
		}
	}
	rename := func(_ *env, category, _, _ uuid.UUID) func(tx pgx.Tx) error {
		return func(tx pgx.Tx) error {
			if _, err := tx.Exec(context.Background(), lockCategory, category); err != nil {
				return err
			}
			_, err := tx.Exec(context.Background(), `UPDATE menu_categories SET name_en = 'Breakfast' WHERE id = $1`, category)
			return err
		}
	}
	// A price brought back a label whose translation the live version does not
	// hold yet, and a Save rewords that translation.
	rewordLabel := func(e *env, _, _, idli uuid.UUID) func(tx pgx.Tx) error {
		e.exec(`UPDATE restaurants SET enabled_locales = '{en,kn}' WHERE id = $1`, restA)
		var old uuid.UUID
		e.do(restA, func(tx pgx.Tx) (err error) {
			old, err = e.labelName(tx, restA, "Family", "ಕುಟುಂಬ")
			return err
		})
		e.priceLabel(idli, "Family")
		e.changed(restA, e.change(livemenu.KindFast))
		return func(tx pgx.Tx) error { return e.reword(tx, restA, old, "Family", "ಪರಿವಾರ") }
	}
	cases := map[string][2]save{
		"two dishes":                                    {reviseDosa, reviseIdli},
		"a dish beside a new dish":                      {reviseDosa, newDish},
		"a new dish beside a dish":                      {newDish, reviseDosa},
		"a dish beside a rename":                        {reviseDosa, rename},
		"a rename beside a dish":                        {rename, reviseDosa},
		"a dish beside a reworded label that came back": {reviseDosa, rewordLabel},
		"a reworded label that came back beside a dish": {rewordLabel, reviseDosa},
	}
	for name, saves := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			tiffin := e.category(restA, "Tiffin", 1)
			dosa, idli := e.dish(restA, tiffin, 1, "Masala Dosa"), e.dish(restA, tiffin, 2, "Idli")
			e.changed(restA, e.change(livemenu.KindFirst))

			e.atOnce(saves[0](e, tiffin, dosa, idli), saves[1](e, tiffin, dosa, idli))

			if got := e.rows(`SELECT version_no::text FROM publications WHERE restaurant_id = $1 ORDER BY version_no`, restA); !slices.Equal(got, []string{"1", "2", "3"}) {
				t.Fatalf("versions = %v", got)
			}
			if got := e.drift(restA); len(got) != 0 {
				t.Fatalf("drift = %v", got)
			}
			// Drift leaves labels out, so their rows are compared here.
			live := e.rows(`SELECT translation_id::text FROM publication_translations WHERE restaurant_id = $1 AND to_version IS NULL`, restA)
			if want := e.rows(`SELECT id::text FROM translations WHERE restaurant_id = $1 AND state = 'approved'`, restA); !slices.Equal(live, want) {
				t.Fatalf("live translations = %v, want %v", live, want)
			}
		})
	}
}

func TestVersionReadsAsItWas(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tiffin := e.category(restA, "Tiffin", 1)
	dosa := e.dish(restA, tiffin, 1, "Masala Dosa")
	e.photo(restA, dosa)
	idli := e.dish(restA, tiffin, 2, "Idli")
	old := e.categoryName(restA, tiffin, "Tiffin", "ತಿಂಡಿ")
	e.changed(restA, e.change(livemenu.KindFirst))
	first := e.versionRows(restA, 1)
	if len(first) != 4 {
		t.Fatalf("version 1 holds %v", first)
	}

	e.revise(restA, dosa, "Ghee Dosa")
	e.photo(restA, dosa)
	e.changed(restA, e.change(livemenu.KindSave))
	// Another wording takes the translation's place.
	e.exec(`UPDATE translations SET state = 'superseded' WHERE id = $1`, old)
	reworded := e.categoryName(restA, tiffin, "Tiffin", "ಉಪಹಾರ")
	e.changed(restA, e.change(livemenu.KindSave))
	if got := e.rows(`SELECT translation_id::text FROM publication_translations WHERE restaurant_id = $1 AND to_version IS NULL`, restA); !slices.Equal(got, []string{reworded.String()}) {
		t.Fatalf("live translations = %v, want %v", got, reworded)
	}
	e.exec(`UPDATE menu_categories SET name_en = 'Breakfast' WHERE id = $1`, tiffin)
	e.changed(restA, e.change(livemenu.KindSave))
	e.exec(`UPDATE menu_items SET archived_at = now() WHERE id = $1`, idli)
	e.changed(restA, e.change(livemenu.KindSave))

	if got := e.versions(restA); got != 5 {
		t.Fatalf("versions = %d", got)
	}
	if got := e.versionRows(restA, 1); !slices.Equal(got, first) {
		t.Fatalf("version 1 reads %v, want %v", got, first)
	}
}

func TestChangedBeforeFirstPublicationDoesNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.dish(restA, e.category(restA, "Tiffin", 1), 1, "Masala Dosa")
	for _, kind := range []string{livemenu.KindSave, livemenu.KindFast, livemenu.KindRestore} {
		e.changed(restA, e.change(kind))
	}
	if got := e.versions(restA); got != 0 {
		t.Fatalf("versions = %d", got)
	}
	if got := e.renders(restA); len(got) != 0 {
		t.Fatalf("renders = %v", got)
	}
}

// A first publication of nothing writes no version, so there is no menu to
// render.
func TestFirstPublicationOfNothingAsksForNoRender(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	gone := e.category(restA, "Old", 1)
	e.exec(`UPDATE menu_categories SET archived_at = now() WHERE id = $1`, gone)
	e.changed(restA, e.change(livemenu.KindFirst))
	if got := e.versions(restA); got != 0 {
		t.Fatalf("versions = %d", got)
	}
	if got := e.renders(restA); len(got) != 0 {
		t.Fatalf("renders = %v", got)
	}
}

// A price label is versioned by its text, and Drift leaves labels out: one that
// a price brought back shows English until the next Save.
func TestPriceLabelTranslations(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	dosa := e.dish(restA, e.category(restA, "Tiffin", 1), 1, "Masala Dosa")
	e.priceLabel(dosa, "Family")
	e.exec(`UPDATE restaurants SET enabled_locales = '{en,kn}' WHERE id = $1`, restA)
	var family, jumbo uuid.UUID
	e.do(restA, func(tx pgx.Tx) (err error) {
		if family, err = e.labelName(tx, restA, "Family", "ಕುಟುಂಬ"); err != nil {
			return err
		}
		jumbo, err = e.labelName(tx, restA, "Jumbo", "ಜಂಬೋ")
		return err
	})
	e.changed(restA, e.change(livemenu.KindFirst))

	held := func(no int) []string {
		return e.rows(`SELECT format('%s %s %s %s', translation_id, locale, subject_type, subject_key) FROM publication_translations
			WHERE restaurant_id = $1 AND from_version <= $2 AND (to_version IS NULL OR to_version > $2)`, restA, no)
	}
	if got, want := held(1), []string{family.String() + " kn price_label_custom Family"}; !slices.Equal(got, want) {
		t.Fatalf("version 1 holds %v, want %v", got, want)
	}

	e.priceLabel(dosa, "Jumbo")
	e.changed(restA, e.change(livemenu.KindFast))
	if got := e.drift(restA); len(got) != 0 {
		t.Fatalf("drift = %v", got)
	}

	e.changed(restA, e.change(livemenu.KindSave))
	if got, want := held(2), []string{jumbo.String() + " kn price_label_custom Jumbo"}; !slices.Equal(got, want) {
		t.Fatalf("version 2 holds %v, want %v", got, want)
	}
	if got := e.changes(restA, 2); !got.TranslationsChanged {
		t.Fatalf("changes = %+v", got)
	}
}

func TestChangedRefusesAnUnknownKind(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	err := e.in(restA, func(tx pgx.Tx) error {
		return e.svc.Changed(context.Background(), tx, restA, e.change("publish"), now)
	})
	if err == nil {
		t.Fatal("an unknown kind was accepted")
	}
	err = e.in(restA, func(tx pgx.Tx) error {
		_, _, err := publishing.Sync(context.Background(), tx, restA, e.change(livemenu.KindFast), now)
		return err
	})
	if err == nil {
		t.Fatal("Sync ran for a fast change")
	}
}
