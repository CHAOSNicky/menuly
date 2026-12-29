package publishing_test

// Going back to an earlier version (D-197): the Menuly team, on the
// restaurant's recorded request.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// newest is the newest version of alpha.
func (w *writers) newest() int {
	w.t.Helper()
	return w.count(`SELECT coalesce(max(version_no), 0) FROM publications WHERE restaurant_id = $1`, restA)
}

func versionPath(rid uuid.UUID, no int, tail string) string {
	return adm(rid, "/publications/"+strconv.Itoa(no)+tail)
}

// restore goes back to version no as the team, who saw the newest version.
func (w *writers) restore(no int) {
	w.t.Helper()
	w.expect(w.admin, http.MethodPost, versionPath(restA, no, "/restore"), map[string]any{"current": w.newest()},
		http.StatusAccepted, "")
}

// approved is what the restaurant's dashboard holds as approved: its categories,
// dishes, photos and branding. Without branding the menu has the plain design.
func (w *writers) approved() []string {
	w.t.Helper()
	return w.rows(`SELECT format('category %s %s %s', id, name_en, sort_order) FROM menu_categories
			WHERE restaurant_id = $1 AND archived_at IS NULL
		UNION ALL SELECT format('dish %s %s %s %s %s', i.id, i.category_id, i.sort_order, encode(r.content_sha256, 'hex'),
				coalesce(encode(p.content_sha256, 'hex'), '-'))
			FROM menu_items i JOIN menu_item_revisions r ON r.id = i.approved_revision_id
			LEFT JOIN photo_versions p ON p.id = i.approved_photo_version_id
			WHERE i.restaurant_id = $1 AND i.archived_at IS NULL
		UNION ALL SELECT format('branding %s %s|%s|%s|%s %s %s %s', coalesce(b.template_key, 'ember'), b.slogan_en,
				b.description_en, b.main_colour, b.accent_colour, coalesce(b.effects, true), b.logo_asset_id, b.cover_asset_id)
			FROM restaurants s LEFT JOIN branding_revisions b ON b.id = s.approved_branding_revision_id WHERE s.id = $1
		ORDER BY 1`, restA)
}

// photographed gives the dish a new photo by the Owner's Save, with its small
// files, and returns the uploaded file.
func (w *writers) photographed(dish uuid.UUID) uuid.UUID {
	w.t.Helper()
	asset := w.renditions(restA, w.asset("dish_photo"))
	var replaces any
	if got := w.rows(`SELECT approved_photo_version_id::text FROM menu_items
			WHERE id = $1 AND approved_photo_version_id IS NOT NULL`, dish); len(got) == 1 {
		replaces = got[0]
	}
	w.expect(w.owner, http.MethodPost, app(restA, "/photos"), map[string]any{"confirmed": true,
		"photos": []map[string]any{{"item_id": dish, "replaces": replaces, "asset_id": asset}}}, http.StatusNoContent, "")
	return asset
}

// shownFile is the file of the dish's approved photo.
func (w *writers) shownFile(dish uuid.UUID) string {
	w.t.Helper()
	got := w.rows(`SELECT coalesce(p.edited_asset_id, p.source_asset_id)::text FROM menu_items i
		JOIN photo_versions p ON p.id = i.approved_photo_version_id AND p.state = 'approved' WHERE i.id = $1`, dish)
	if len(got) != 1 {
		return ""
	}
	return got[0]
}

// brandSlogan is the Owner's Save of the branding with the slogan.
func (w *writers) brandSlogan(slogan string) {
	w.t.Helper()
	page := w.expect(w.owner, http.MethodGet, app(restA, "/branding"), nil, http.StatusOK, "")
	var replaces any
	if shown, ok := page["version"].(map[string]any); ok {
		replaces = shown["id"]
	}
	w.expect(w.owner, http.MethodPut, app(restA, "/branding"), map[string]any{
		"display_name": "Test alpha", "slogan": slogan, "description": "", "template": "ember",
		"main_colour": "", "accent_colour": "", "effects": true, "logo": nil, "cover": nil,
		"google_rating": "", "google_reviews": 0, "replaces": replaces, "confirmed": false}, http.StatusOK, "")
}

// save is the Owner's Save of the dish's text, confirming its diet details when
// confirm is set.
func (w *writers) save(dish uuid.UUID, content map[string]any) {
	w.t.Helper()
	w.expect(w.owner, http.MethodPost, app(restA, "/items/"+dish.String()+"/revisions"), map[string]any{
		"draft_id": nil, "version": nil, "approved_id": w.item(dish).Approved.RevisionID, "content": content,
	}, http.StatusOK, "")
}

func (w *writers) archiveDish(dish uuid.UUID) {
	w.t.Helper()
	w.expect(w.owner, http.MethodPost, app(restA, "/items/"+dish.String()+"/archive"),
		map[string]any{"version": w.item(dish).Version}, http.StatusNoContent, "")
}

func (w *writers) rename(category uuid.UUID, name string) {
	w.t.Helper()
	w.expect(w.owner, http.MethodPatch, app(restA, "/categories/"+category.String()),
		map[string]any{"name": name, "version": w.categoryVersion(category)}, http.StatusOK, "")
}

func (w *writers) dosa() uuid.UUID {
	w.t.Helper()
	return uuid.MustParse(w.rows(`SELECT i.id::text FROM menu_items i JOIN menu_item_revisions r ON r.id = i.approved_revision_id
		WHERE i.restaurant_id = $1 AND r.name_en = 'Masala Dosa'`, restA)[0])
}

func TestRestoreKeepsToday(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	dosa := w.dosa()
	vada, upma := w.newDish("Vada"), w.newDish("Upma")
	sweets := w.newCategory("Sweets")
	laddu := w.apiDish(w.owner, sweets, "Laddu")
	first := w.photographed(dosa)
	w.brandSlogan("Fresh")
	then := w.newest()
	before := w.approved()

	w.rename(w.mains, "Main Course")
	w.photographed(dosa)
	w.archiveDish(vada)
	w.archiveDish(laddu)
	w.expect(w.owner, http.MethodPost, app(restA, "/categories/"+sweets.String()+"/archive"),
		map[string]any{"version": w.categoryVersion(sweets)}, http.StatusNoContent, "")
	snacks := w.newCategory("Snacks")
	kesari := w.apiDish(w.owner, snacks, "Kesari Bath")
	w.expect(w.owner, http.MethodPatch, app(restA, "/items/"+upma.String()),
		map[string]any{"category_id": snacks, "version": w.item(upma).Version}, http.StatusOK, "")
	w.brandSlogan("Hot")
	// What is today's: a price, a sold-out mark, a hidden dish, the tax display
	// and the languages.
	item := w.item(dosa)
	w.expect(w.owner, http.MethodPut, app(restA, "/items/"+dosa.String()+"/prices"), map[string]any{"price_mode": "listed",
		"prices": []map[string]any{{"id": item.Prices[0].ID, "amount_paise": 12000}}, "version": item.Version}, http.StatusOK, "")
	w.expect(w.owner, http.MethodPatch, app(restA, "/items/"+dosa.String()+"/availability"),
		map[string]any{"availability": "unavailable", "version": w.item(dosa).Version}, http.StatusOK, "")
	w.expect(w.owner, http.MethodPut, app(restA, "/items/"+upma.String()+"/visibility"),
		map[string]any{"visibility": "hidden", "version": w.item(upma).Version}, http.StatusOK, "")
	w.expect(w.owner, http.MethodPut, app(restA, "/menu-settings/tax-display"),
		map[string]any{"tax_display": "inclusive", "version": w.menu().Settings.Version}, http.StatusOK, "")
	w.enableKannada()

	seen := w.newest()
	w.exec(`DELETE FROM river.river_job WHERE kind = 'publishing.render'`)
	w.exec(`DELETE FROM team_changes`)
	w.exec(`DELETE FROM river.river_job WHERE kind = 'notify.team_changes_email'`)
	w.restore(then)

	if got := w.approved(); !slices.Equal(got, before) {
		t.Errorf("approved menu\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(before, "\n"))
	}
	if got := w.shownFile(dosa); got != first.String() {
		t.Errorf("photo file %s, want %s", got, first)
	}
	if n := w.count(`SELECT count(*) FROM menu_items WHERE id = $1 AND archived_at IS NOT NULL`, kesari); n != 1 {
		t.Error("the dish added since is still there")
	}
	if n := w.count(`SELECT count(*) FROM menu_categories WHERE id = $1 AND archived_at IS NOT NULL`, snacks); n != 1 {
		t.Error("the category added since is still there")
	}
	for what, query := range map[string]string{
		"price":        `SELECT count(*) FROM menu_item_price_entries WHERE item_id = '` + dosa.String() + `' AND amount_paise = 12000`,
		"sold out":     `SELECT count(*) FROM menu_items WHERE id = '` + dosa.String() + `' AND availability = 'unavailable'`,
		"hidden":       `SELECT count(*) FROM menu_items WHERE id = '` + upma.String() + `' AND visibility = 'hidden'`,
		"tax":          `SELECT count(*) FROM restaurants WHERE slug = 'alpha' AND tax_display = 'inclusive'`,
		"languages":    `SELECT count(*) FROM restaurants WHERE slug = 'alpha' AND enabled_locales = '{en,kn}'`,
		"the version":  `SELECT count(*) FROM publications WHERE kind = 'restore' AND restored_from = ` + strconv.Itoa(then) + ` AND version_no = ` + strconv.Itoa(seen+1) + ` AND change_request_id IS NOT NULL`,
		"one notice":   `SELECT count(*) FROM team_changes WHERE kind = 'restored' AND change_request_id IS NOT NULL`,
		"and no other": `SELECT count(*) FROM team_changes`,
		"one email":    `SELECT count(*) FROM river.river_job WHERE kind = 'notify.team_changes_email'`,
	} {
		if n := w.count(query); n != 1 {
			t.Errorf("%s: %d rows", what, n)
		}
	}
	// The Owner's list has it, as the contract allows it.
	listed := w.expect(w.owner, http.MethodGet, app(restA, "/notices"), nil, http.StatusOK, "")["notices"].([]any)
	if len(listed) != 1 || listed[0].(map[string]any)["kind"] != "restored" || listed[0].(map[string]any)["name"] != nil {
		t.Errorf("notices %v", listed)
	}
	if got := w.renders(restA); !slices.Equal(got, []string{"restore"}) {
		t.Errorf("render jobs %v", got)
	}
	for _, name := range []string{"item.restored", "category.restored"} {
		if len(w.events(name)) == 0 {
			t.Errorf("no %s", name)
		}
	}
	if d := w.drift(restA); len(d) != 0 {
		t.Errorf("drift %v", d)
	}
	w.render(restA)
	dishes := w.dishes(restA)
	for _, name := range []string{"Masala Dosa", "Vada", "Laddu"} {
		if _, ok := dishes[name]; !ok {
			t.Errorf("%s is not public: %v", name, dishes)
		}
	}
	for _, name := range []string{"Upma", "Kesari Bath"} { // hidden today, added since
		if _, ok := dishes[name]; ok {
			t.Errorf("%s is public", name)
		}
	}
	if d := dishes["Masala Dosa"]; len(d.Prices) != 1 || d.Prices[0].AmountPaise != 12000 {
		t.Errorf("prices %v", d.Prices)
	}
}

// Version 1 had no branding; going back to it takes the branding off again.
func TestRestoreAndReturn(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	dosa := w.dosa()
	first := w.approved()
	w.save(dosa, saveContent("Mysore Dosa", nil)) // 2
	second := w.approved()
	w.newDish("Vada")          // 3
	w.rename(w.mains, "Meals") // 4
	w.brandSlogan("Fresh")     // 5
	fifth := w.approved()
	if n := w.newest(); n != 5 {
		t.Fatalf("%d versions", n)
	}

	w.restore(2)
	if got := w.approved(); !slices.Equal(got, second) || w.newest() != 6 {
		t.Errorf("version %d\n%s\nwant\n%s", w.newest(), strings.Join(got, "\n"), strings.Join(second, "\n"))
	}
	w.restore(5)
	if got := w.approved(); !slices.Equal(got, fifth) || w.newest() != 7 {
		t.Errorf("version %d\n%s\nwant\n%s", w.newest(), strings.Join(got, "\n"), strings.Join(fifth, "\n"))
	}
	w.restore(1)
	if got := w.approved(); !slices.Equal(got, first) || w.newest() != 8 {
		t.Errorf("version %d\n%s\nwant\n%s", w.newest(), strings.Join(got, "\n"), strings.Join(first, "\n"))
	}
	// The plain design that stands for "no branding" is not stored twice.
	w.expect(w.admin, http.MethodPost, versionPath(restA, 1, "/restore"), map[string]any{"current": 8},
		http.StatusConflict, "already_current")
	if d := w.drift(restA); len(d) != 0 {
		t.Errorf("drift %v", d)
	}
}

// state is everything a restore could touch.
func (w *writers) state() []string {
	w.t.Helper()
	out := w.approved()
	for _, table := range []string{"menu_items", "menu_categories", "menu_item_revisions", "photo_versions",
		"branding_revisions", "translations", "publications", "team_changes", "approvals", "audit_logs", "river.river_job"} {
		out = append(out, w.rows(`SELECT '`+table+` ' || md5(coalesce(string_agg(t::text, ' ' ORDER BY t::text), '')) FROM `+table+` t`)...)
	}
	return out
}

func TestRestoreNeedsARequest(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	w.save(w.dosa(), saveContent("Mysore Dosa", nil))
	before := w.state()
	body := map[string]any{"current": w.newest()}

	team := *w.admin
	team.request = ""
	w.expect(&team, http.MethodPost, versionPath(restA, 1, "/restore"), body, http.StatusConflict, "change_request_required")
	team.request = uuid.NewString()
	w.expect(&team, http.MethodPost, versionPath(restA, 1, "/restore"), body, http.StatusConflict, "change_request_invalid")
	if got := w.state(); !slices.Equal(got, before) {
		t.Error("a refused restore changed something")
	}
}

func TestRestoreRefusals(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	dosa := w.dosa()
	w.save(dosa, saveContent("Mysore Dosa", nil))
	w.save(dosa, saveContent("Masala Dosa", nil)) // version 3 reads as version 1
	before := w.state()
	post := func(path string, current, status int, problem string) {
		t.Helper()
		w.expect(w.admin, http.MethodPost, adm(restA, path), map[string]any{"current": current}, status, problem)
	}
	post("/publications/2/restore", 2, http.StatusConflict, "version_conflict")
	post("/publications/3/restore", 3, http.StatusConflict, "already_current")
	post("/publications/1/restore", 3, http.StatusConflict, "already_current")
	for _, no := range []string{"0", "4", "-1", "one", "3000000000"} {
		post("/publications/"+no+"/restore", 3, http.StatusNotFound, "not_found")
	}
	w.expect(w.admin, http.MethodPost, adm(restA, "/publications/1/restore"), map[string]any{}, http.StatusBadRequest, "")
	if got := w.state(); !slices.Equal(got, before) {
		t.Error("a refused restore changed something")
	}
}

// The team's version routes are not the restaurant's, and of the team only who
// may roll back reaches them; a version of one restaurant is not another's.
func TestRestoreAccess(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	w.save(w.dosa(), saveContent("Mysore Dosa", nil))
	before := w.approved()
	routes := []struct{ method, path string }{
		{http.MethodGet, adm(restA, "/publications/current")},
		{http.MethodGet, adm(restA, "/publications")},
		{http.MethodGet, adm(restA, "/publications/1/preview")},
		{http.MethodPost, adm(restA, "/publications/1/restore")},
	}
	body := map[string]any{"current": 2}
	for _, r := range routes {
		var in any
		if r.method == http.MethodPost {
			in = body
		}
		// Support may not roll back; a Photographer reaches no restaurant here yet.
		for name, refused := range map[string]struct {
			c    *client
			with int
		}{"support": {w.support, http.StatusForbidden}, "photographer": {w.photographer, http.StatusNotFound}} {
			if rec := w.send(refused.c, r.method, r.path, in, true); rec.Code != refused.with {
				t.Errorf("%s %s by %s: %d", r.method, r.path, name, rec.Code)
			}
		}
		// The restaurant's own session is not one of the admin app.
		for name, c := range map[string]*client{"owner": w.owner, "manager": w.manager, "staff": w.staff} {
			as := *c
			as.app = identity.AppAdmin
			if rec := w.send(&as, r.method, r.path, in, true); rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s by %s: %d", r.method, r.path, name, rec.Code)
			}
		}
	}
	// Nor is there such a route of the restaurant.
	for _, c := range []*client{w.owner, w.manager} {
		if rec := w.send(c, http.MethodPost, app(restA, "/publications/1/restore"), body, false); rec.Code != http.StatusNotFound {
			t.Errorf("restaurant restore: %d", rec.Code)
		}
	}
	// Bravo has no version, and alpha's request does not count there.
	w.expect(w.admin, http.MethodGet, adm(restB, "/publications/1/preview"), nil, http.StatusNotFound, "not_found")
	if got := w.expect(w.admin, http.MethodGet, adm(restB, "/publications"), nil, http.StatusOK, ""); len(got["versions"].([]any)) != 0 {
		t.Errorf("bravo's versions %v", got["versions"])
	}
	w.expect(w.admin, http.MethodPost, adm(restB, "/publications/1/restore"), body, http.StatusNotFound, "not_found")
	if got := w.approved(); !slices.Equal(got, before) || w.newest() != 2 {
		t.Error("a refused request changed something")
	}
}

// failingNotifier fails the last step of a change of the team.
type failingNotifier struct{}

func (failingNotifier) TeamChanged(context.Context, pgx.Tx, uuid.UUID, time.Time) error {
	return errors.New("no mail")
}

func TestRestoreRollsBackWhole(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	dosa := w.dosa()
	w.photographed(dosa)
	w.brandSlogan("Fresh")
	then := w.newest()
	w.save(dosa, saveContent("Mysore Dosa", nil))
	w.photographed(dosa)
	w.brandSlogan("Hot")
	w.rename(w.mains, "Meals")
	w.newDish("Vada")
	before := w.state()

	request := uuid.MustParse(w.admin.request)
	actor := teamchange.Actor{UserID: w.admin.user, Internal: true, Request: &request, Notify: failingNotifier{}}
	err := w.svc.Restore(t.Context(), restA, actor, int32(then), int32(w.newest())) //nolint:gosec // G115: a handful of versions.
	if err == nil || !strings.Contains(err.Error(), "no mail") {
		t.Fatalf("restore: %v", err)
	}
	if got := w.state(); !slices.Equal(got, before) {
		t.Errorf("changed\n%s\nwas\n%s", strings.Join(got, "\n"), strings.Join(before, "\n"))
	}
}

func TestRestoreKeepsConfirmations(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	dosa := w.dosa()
	veg := map[string]any{"dietary_class": "veg", "jain_friendly": true, "allergen_state": "contains",
		"allergen_codes": []string{"milk"}}
	w.save(dosa, saveContent("Masala Dosa", veg))
	pongal, _ := w.unconfirmed() // a dish whose details nobody confirmed
	then := w.newest()
	confirmation := func() []string {
		return w.rows(`SELECT format('%s %s %s %s %s', r.dietary_class, r.jain_friendly, r.dietary_confirmed_by,
				r.dietary_confirmed_at, r.dietary_confirmed_via)
			FROM menu_items i JOIN menu_item_revisions r ON r.id = i.approved_revision_id WHERE i.id = $1
				OR i.id = (SELECT item_id FROM menu_item_revisions WHERE id = $2) ORDER BY 1`, dosa, pongal)
	}
	want := confirmation()

	w.save(dosa, saveContent("Masala Dosa", map[string]any{"dietary_class": "egg", "allergen_state": "none_confirmed"}))
	w.restore(then)
	if got := confirmation(); !slices.Equal(got, want) {
		t.Errorf("confirmations %v, want %v", got, want)
	}
	if !strings.Contains(strings.Join(want, "\n"), w.owner.user.String()) || len(want) != 2 {
		t.Fatalf("the test confirmed nothing: %v", want)
	}
}

// offersAndPairs are those of the dish's approved version.
func (w *writers) offersAndPairs(dish uuid.UUID) []string {
	w.t.Helper()
	return w.rows(`SELECT format('offer %s %s', o.price_entry_id, o.offer_amount_paise)
			FROM menu_items i JOIN menu_item_revision_offers o ON o.revision_id = i.approved_revision_id WHERE i.id = $1
		UNION ALL SELECT format('pair %s', p.item_id)
			FROM menu_items i JOIN menu_item_revision_pairs p ON p.revision_id = i.approved_revision_id WHERE i.id = $1
		ORDER BY 1`, dish)
}

func (w *writers) openRevisions(dish uuid.UUID) []string {
	w.t.Helper()
	return w.rows(`SELECT state FROM menu_item_revisions WHERE item_id = $1
		AND state IN ('draft','internal_review','awaiting_approval','changes_requested')`, dish)
}

func (w *writers) draftRevision(dish uuid.UUID) {
	w.t.Helper()
	w.exec(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by)
		SELECT $1, $2, $3, max(revision_no) + 1, 'Draft', decode(repeat('ab', 32), 'hex'), $4
		FROM menu_item_revisions WHERE item_id = $3`, uuid.New(), restA, dish, w.admin.user)
}

func TestRestoreOverAnOpenDraft(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	dosa := w.dosa()
	vada := w.newDish("Vada")
	entry := w.item(dosa).Prices[0].ID
	w.save(dosa, saveContent("Masala Dosa", map[string]any{"pairs_with": []uuid.UUID{vada},
		"offers": []map[string]any{{"price_entry_id": entry, "amount_paise": 8000}}}))
	then := w.newest()
	want := w.offersAndPairs(dosa)
	if len(want) != 2 {
		t.Fatalf("offers and pairs %v", want)
	}
	w.save(dosa, saveContent("Mysore Dosa", nil))
	request := w.review(dosa) // a version of the dosa waits for the Owner
	w.draftRevision(vada)

	w.restore(then)
	if got := w.offersAndPairs(dosa); !slices.Equal(got, want) {
		t.Errorf("offers and pairs %v, want %v", got, want)
	}
	if got := w.openRevisions(dosa); len(got) != 0 {
		t.Errorf("the changed dish still has %v", got)
	}
	if got := w.openRevisions(vada); !slices.Equal(got, []string{"draft"}) {
		t.Errorf("the other dish has %v", got)
	}
	if n := w.count(`SELECT count(*) FROM review_targets WHERE review_request_id = $1 AND decision = 'pending'`, request); n != 0 {
		t.Errorf("%d targets still wait", n)
	}
	if d := w.drift(restA); len(d) != 0 {
		t.Errorf("drift %v", d)
	}
}

// The price that the version's offer was for and the dish it was paired with
// may both be gone: the restore goes through, and diners see neither.
func TestRestoreWithAPriceAndAPairGone(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	dosa := w.dosa()
	vada := w.newDish("Vada")
	w.save(dosa, saveContent("Masala Dosa", map[string]any{"pairs_with": []uuid.UUID{vada},
		"offers": []map[string]any{{"price_entry_id": w.item(dosa).Prices[0].ID, "amount_paise": 8000}}}))
	w.archiveDish(vada)
	then := w.newest() // the offer and the pair, without the paired dish
	w.save(dosa, saveContent("Mysore Dosa", nil))
	w.expect(w.owner, http.MethodPut, app(restA, "/items/"+dosa.String()+"/prices"), map[string]any{"price_mode": "listed",
		"prices": []map[string]any{{"amount_paise": 9500}}, "version": w.item(dosa).Version}, http.StatusOK, "")

	w.restore(then)
	w.render(restA)
	got := w.dishes(restA)["Masala Dosa"]
	if len(got.Pairs) != 0 || len(got.Prices) != 1 || got.Prices[0].AmountPaise != 9500 ||
		strings.Contains(w.live(restA), "8000") {
		t.Errorf("public dish %+v", got)
	}
	if d := w.drift(restA); len(d) != 0 {
		t.Errorf("drift %v", d)
	}
}

// translate is the team's Save of the Kannada name of a dish.
func (w *writers) translate(dish uuid.UUID, name string) {
	w.t.Helper()
	sheet := w.expect(w.admin, http.MethodGet, adm(restA, "/translations/kn"), nil, http.StatusOK, "")
	var source any
	for _, r := range sheet["rows"].([]any) {
		if row := r.(map[string]any); row["subject_id"] == dish.String() {
			source = row["source_sha256"]
		}
	}
	w.expect(w.admin, http.MethodPut, adm(restA, "/translations/kn"), map[string]any{"subject_type": "item", "subject_id": dish,
		"source_sha256": source, "open_id": nil, "version": 0, "name": name}, http.StatusOK, "")
}

func TestRestoreChoosesTranslations(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	w.enableKannada()
	dosa, vada, poori := w.dosa(), w.newDish("Vada"), w.newDish("Poori")
	w.translate(dosa, "ದೋಸೆ")
	then := w.newest()

	w.translate(dosa, "ಮಸಾಲೆ ದೋಸೆ") // a newer wording of the same English
	w.translate(vada, "ವಡೆ")        // approved since, for the English of then
	w.save(poori, saveContent("Puri", nil))
	w.translate(poori, "ಪೂರಿ") // for another English than then

	w.restore(then)
	w.render(restA)
	got := w.dishes(restA)
	for english, kannada := range map[string]string{"Masala Dosa": "ದೋಸೆ", "Vada": "ವಡೆ", "Poori": ""} {
		if have := got[english].Names["kn"]; have != kannada {
			t.Errorf("%s in Kannada %q, want %q", english, have, kannada)
		}
	}
	if d := w.drift(restA); len(d) != 0 {
		t.Errorf("drift %v", d)
	}
	// Forward again: the newer wordings come back.
	w.restore(w.newest() - 1)
	w.render(restA)
	got = w.dishes(restA)
	for english, kannada := range map[string]string{"Masala Dosa": "ಮಸಾಲೆ ದೋಸೆ", "Vada": "ವಡೆ", "Puri": "ಪೂರಿ"} {
		if have := got[english].Names["kn"]; have != kannada {
			t.Errorf("%s in Kannada %q, want %q", english, have, kannada)
		}
	}
}

func TestRestoreRacesASave(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	dosa := w.dosa()
	for i := range 6 {
		w.save(dosa, saveContent(w.name("Dosa"), nil))
		seen := w.newest()
		approved := w.item(dosa).Approved.RevisionID
		var restored, saved int
		var body string
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			rec := w.send(w.admin, http.MethodPost, versionPath(restA, 1, "/restore"), map[string]any{"current": seen}, false)
			restored, body = rec.Code, rec.Body.String()
		}()
		go func() {
			defer wg.Done()
			saved = w.send(w.owner, http.MethodPost, app(restA, "/items/"+dosa.String()+"/revisions"), map[string]any{
				"draft_id": nil, "version": nil, "approved_id": approved, "content": saveContent(w.name("Set Dosa"), nil),
			}, false).Code
		}()
		wg.Wait()
		// One waits for the other; the later one is refused when it saw what the
		// first one changed.
		ok := restored == http.StatusAccepted && (saved == http.StatusOK || saved == http.StatusConflict) ||
			restored == http.StatusConflict && saved == http.StatusOK
		if !ok {
			t.Fatalf("round %d: restore %d %s, save %d", i, restored, body, saved)
		}
		if d := w.drift(restA); len(d) != 0 {
			t.Fatalf("round %d: drift %v", i, d)
		}
	}
}

func TestVersionList(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	dosa := w.dosa()
	for range 21 {
		w.save(dosa, saveContent(w.name("Dosa"), nil))
	}
	w.render(restA)
	w.restore(1)

	type version struct {
		VersionNo    int            `json:"version_no"`
		Kind         string         `json:"kind"`
		ActorName    string         `json:"actor_name"`
		ByTeam       bool           `json:"by_team"`
		OnRequest    bool           `json:"on_request"`
		RestoredFrom *int           `json:"restored_from"`
		Live         bool           `json:"live"`
		Changes      map[string]any `json:"changes"`
	}
	page := func(query string) (out struct {
		Versions   []version `json:"versions"`
		Current    int       `json:"current"`
		NextBefore *int      `json:"next_before"`
	}) {
		t.Helper()
		rec := w.send(w.admin, http.MethodGet, adm(restA, "/publications"+query), nil, true)
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
			t.Fatal(rec.Code, rec.Body.String(), err)
		}
		return out
	}
	first := page("")
	if len(first.Versions) != 20 || first.Current != 23 || first.NextBefore == nil || *first.NextBefore != 4 {
		t.Fatalf("first page %d %d %v", len(first.Versions), first.Current, first.NextBefore)
	}
	newest := first.Versions[0]
	if newest.VersionNo != 23 || newest.Kind != "restore" || !newest.ByTeam || !newest.OnRequest || newest.Live ||
		newest.RestoredFrom == nil || *newest.RestoredFrom != 1 || newest.Changes["items_changed"] != 1.0 {
		t.Errorf("newest %+v", newest)
	}
	if v := first.Versions[1]; v.VersionNo != 22 || !v.Live || v.ByTeam || v.OnRequest || v.ActorName != "Asha" {
		t.Errorf("live %+v", v)
	}
	last := page("?before=" + strconv.Itoa(*first.NextBefore))
	if len(last.Versions) != 3 || last.NextBefore != nil || last.Versions[2].Kind != "first" {
		t.Errorf("last page %+v", last)
	}
	for _, bad := range []string{"?before=0", "?before=x"} {
		w.expect(w.admin, http.MethodGet, adm(restA, "/publications"+bad), nil, http.StatusBadRequest, "")
	}
	got := w.expect(w.admin, http.MethodGet, adm(restA, "/publications/current"), nil, http.StatusOK, "")
	if got["state"] != "live" || got["behind"] != true {
		t.Errorf("current %v", got)
	}
}

// A version's preview has the names and pictures of then and today's prices; its
// pictures are drawn though they are no longer the approved ones.
func TestVersionPreview(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	dosa := w.dosa()
	w.photographed(dosa)
	then := w.newest()
	photo := w.rows(`SELECT approved_photo_version_id::text FROM menu_items WHERE id = $1`, dosa)[0]
	w.save(dosa, saveContent("Mysore Dosa", nil))
	w.photographed(dosa)
	item := w.item(dosa)
	w.expect(w.owner, http.MethodPut, app(restA, "/items/"+dosa.String()+"/prices"), map[string]any{"price_mode": "listed",
		"prices": []map[string]any{{"id": item.Prices[0].ID, "amount_paise": 12000}}, "version": item.Version}, http.StatusOK, "")

	got := w.expect(w.admin, http.MethodGet, versionPath(restA, then, "/preview"), nil, http.StatusOK, "")
	menu, _ := json.Marshal(got["menu"])
	for _, want := range []string{`"Masala Dosa"`, photo, `"amount_paise":12000`} {
		if !strings.Contains(string(menu), want) {
			t.Errorf("no %s in %s", want, menu)
		}
	}
	if got["version_no"] != float64(then) {
		t.Errorf("version %v", got["version_no"])
	}
	for _, path := range []string{"/photo-versions/", "/branding/preview/photos/"} {
		rec := w.send(w.admin, http.MethodGet, adm(restA, path+photo+"/image?w=320"), nil, true)
		if rec.Code != http.StatusFound {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		if rec := w.send(w.admin, http.MethodGet, adm(restB, path+photo+"/image?w=320"), nil, true); rec.Code != http.StatusNotFound {
			t.Errorf("another restaurant's picture: %d", rec.Code)
		}
	}
	if events := w.events("publication.preview_generated"); !strings.Contains(events[len(events)-1], `"items_changed": 1`) {
		t.Errorf("preview events %v", events)
	}
}
