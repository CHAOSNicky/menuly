package menuimport_test

// The restaurant adds what it checked and publishes it (D-116, D-117, D-120):
// it sees the menu as diners will, and only that goes live.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/menuimport"
)

func newOwnCheck(t *testing.T, locales []string, dishes ...menuimport.PageItem) (*check, *client) {
	t.Helper()
	s, owner := newOwnSuite(t)
	return checkOf(s, locales, dishes...), owner
}

// again reads another upload into c's suite.
func (c *check) again(locales []string, dishes ...menuimport.PageItem) *check {
	c.t.Helper()
	return checkOf(c.suite, locales, dishes...)
}

type seenMenu struct {
	Live                 bool       `json:"live"`
	Seen                 string     `json:"seen_sha256"`
	NotAdded             []notAdded `json:"not_added"`
	TranslationsNotAdded int        `json:"translations_not_added"`
	Menu                 struct {
		Languages  []string `json:"languages"`
		Categories []struct {
			Names  map[string]string `json:"names"`
			Dishes []struct {
				Names         map[string]string `json:"names"`
				DietaryClass  *string           `json:"dietary_class"`
				AllergenState string            `json:"allergen_state"`
				AllergenCodes []string          `json:"allergen_codes"`
				Prices        []struct {
					Amount int64 `json:"amount_paise"`
				} `json:"prices"`
			} `json:"dishes"`
		} `json:"categories"`
	} `json:"menu"`
}

// names are the English names of the dishes shown.
func (m seenMenu) names() []string {
	var out []string
	for _, c := range m.Menu.Categories {
		for _, d := range c.Dishes {
			out = append(out, d.Names["en"])
		}
	}
	return out
}

func (c *check) preview() *httptest.ResponseRecorder {
	c.t.Helper()
	return c.send(c.by, http.MethodGet, c.at(restA, "/", c.id.String(), "/preview"), nil)
}

func (c *check) mustPreview() seenMenu {
	c.t.Helper()
	rec := c.preview()
	expect(c.t, "preview", rec, http.StatusOK, "")
	var m seenMenu
	unmarshal(c.t, rec, &m)
	return m
}

// add is the restaurant's apply of the menu it saw.
func (c *check) add(seen string, ticked bool) *httptest.ResponseRecorder {
	c.t.Helper()
	return c.send(c.by, http.MethodPost, c.at(restA, "/", c.id.String(), "/apply"),
		map[string]any{"seen_sha256": seen, "dietary_confirmed": ticked})
}

// mustAdd previews and adds, with the tick.
func (c *check) mustAdd() applied {
	c.t.Helper()
	rec := c.add(c.mustPreview().Seen, true)
	expect(c.t, "add", rec, http.StatusOK, "")
	var a applied
	unmarshal(c.t, rec, &a)
	return a
}

// publish is the restaurant's first Publish.
func (c *check) publish() {
	c.t.Helper()
	app := "/api/restaurants/" + restA.String() + "/publications"
	rec := c.do(c.by, http.MethodGet, app+"/preview", nil)
	expect(c.t, "publication preview", rec, http.StatusOK, "")
	expect(c.t, "publish", c.do(c.by, http.MethodPost, app, map[string]any{"menu_sha256": decode(c.t, rec)["menu_sha256"]}),
		http.StatusAccepted, "")
}

func veg(allergens ...string) map[string]any {
	d := map[string]any{"dietary_class": "veg", "jain_friendly": false, "vegan": false,
		"allergen_state": "not_provided", "allergen_codes": []string{}}
	if len(allergens) > 0 {
		d["allergen_state"], d["allergen_codes"] = "contains", allergens
	}
	return d
}

// details types a dish's diet and allergens, and accepts it again.
func (c *check) details(name string, dietary map[string]any) {
	c.t.Helper()
	id := c.named(name).ID
	expect(c.t, "details", c.patch(id, map[string]any{"dietary": dietary, "review_state": "accepted"}), http.StatusOK, "")
}

type dietaryRow struct {
	ReviewState string `json:"review_state"`
	Dietary     *struct {
		Class     *string  `json:"dietary_class"`
		Jain      bool     `json:"jain_friendly"`
		State     string   `json:"allergen_state"`
		Allergens []string `json:"allergen_codes"`
	} `json:"dietary"`
}

// reload reads one row again, as the page does after a reload.
func (c *check) reload(id string) dietaryRow {
	c.t.Helper()
	rec := c.send(c.by, http.MethodGet, c.at(restA, "/", c.id.String()), nil)
	expect(c.t, "reload", rec, http.StatusOK, "")
	var d struct {
		Rows []struct {
			ID string `json:"id"`
			dietaryRow
		} `json:"rows"`
	}
	unmarshal(c.t, rec, &d)
	for _, r := range d.Rows {
		if r.ID == id {
			return r.dietaryRow
		}
	}
	c.t.Fatalf("no row %s", id)
	return dietaryRow{}
}

func TestRowKeepsDietaryDetails(t *testing.T) {
	c, _ := newOwnCheck(t, []string{"en"}, dish("40", idli(nil)))
	c.acceptAll()
	id := c.named("Idli").ID
	jain := veg("milk")
	jain["jain_friendly"] = true
	expect(t, "set", c.patch(id, map[string]any{"dietary": jain}), http.StatusOK, "")
	got := c.reload(id)
	if got.Dietary == nil || *got.Dietary.Class != "veg" || !got.Dietary.Jain || got.Dietary.State != "contains" ||
		!slices.Equal(got.Dietary.Allergens, []string{"milk"}) {
		t.Fatalf("%+v", got.Dietary)
	}
	if got.ReviewState != "pending" {
		t.Errorf("a changed row is %s", got.ReviewState)
	}
	// An edit without the details leaves them; all empty removes them.
	expect(t, "accept", c.patch(id, map[string]any{"review_state": "accepted"}), http.StatusOK, "")
	if got := c.reload(id); got.Dietary == nil || got.ReviewState != "accepted" {
		t.Errorf("%+v", got)
	}
	expect(t, "clear", c.patch(id, map[string]any{"dietary": map[string]any{"dietary_class": nil, "jain_friendly": false,
		"vegan": false, "allergen_state": "not_provided", "allergen_codes": []string{}}}), http.StatusOK, "")
	if got := c.reload(id); got.Dietary != nil || got.ReviewState != "pending" {
		t.Errorf("%+v", got)
	}
}

func TestRowDietaryRefused(t *testing.T) {
	c, _ := newOwnCheck(t, []string{"en"}, dish("40", idli(nil)))
	c.acceptAll()
	id := c.named("Idli").ID
	with := func(k string, v any) map[string]any { d := veg(); d[k] = v; return d }
	for name, tc := range map[string]struct {
		dietary     map[string]any
		field, code string
	}{
		"unknown class":    {with("dietary_class", "fruit"), "dietary_class", "dietary_invalid"},
		"unknown allergen": {veg("wheat"), "allergen_codes[0]", "allergen_unknown"},
		"jain, not veg": {map[string]any{"dietary_class": "non_veg", "jain_friendly": true, "vegan": false,
			"allergen_state": "not_provided", "allergen_codes": []string{}}, "jain_friendly", "dietary_conflict"},
	} {
		rec := c.patch(id, map[string]any{"dietary": tc.dietary})
		if code := fieldError(t, rec, tc.field); code != tc.code {
			t.Errorf("%s: %q", name, code)
		}
	}
	section := c.named("Dosa").ID
	if code := fieldError(t, c.patch(section, map[string]any{"dietary": veg()}), "dietary"); code != "not_allowed" {
		t.Errorf("on a section: %q", code)
	}
	if got := c.reload(id); got.Dietary != nil || got.ReviewState != "accepted" {
		t.Errorf("a refused edit changed the row: %+v", got)
	}
	// The team's upload takes none: a person of the restaurant types them.
	c.team()
	theirs := c.again([]string{"en"}, dish("40", map[string]string{"en": "Vada"}))
	if code := fieldError(t, theirs.patch(theirs.named("Vada").ID, map[string]any{"dietary": veg()}), "dietary"); code != "not_allowed" {
		t.Errorf("on a team upload: %q", code)
	}
}

func TestRestaurantAppliesApproved(t *testing.T) {
	c, owner := newOwnCheck(t, []string{"en", "kn"},
		dish("40", map[string]string{"en": "Idli", "kn": "ಇಡ್ಲಿ"}),
		dish("50", map[string]string{"en": "Vada", "description.en": "Crisp", "kn": "ವಡೆ"}))
	c.named("Dosa") // the section
	expect(t, "name the section", c.patch(c.named("Dosa").ID,
		map[string]any{"texts": []any{map[string]any{"field": "name", "position": 0, "locale": "kn", "text": "ದೋಸೆ"}}}), http.StatusOK, "")
	c.acceptAll()
	a := c.mustAdd()
	// Vada's Kannada does not translate its description, so it is left out.
	if a.Dishes != 2 || a.Sections != 1 || a.Translations != 2 || a.TranslationsNotAdded != 1 {
		t.Fatalf("%+v", a)
	}
	for name, tc := range map[string]struct {
		sql  string
		want int
	}{
		"approved dishes":            {`SELECT count(*) FROM menu_item_revisions WHERE state = 'approved' AND restaurant_id = $1`, 2},
		"approved translations":      {`SELECT count(*) FROM translations WHERE state = 'approved' AND restaurant_id = $1`, 2},
		"approved by the restaurant": {`SELECT count(*) FROM approvals WHERE restaurant_id = $1 AND approver_capacity = 'restaurant_approver'`, 4},
		"any other capacity":         {`SELECT count(*) FROM approvals WHERE restaurant_id = $1 AND approver_capacity <> 'restaurant_approver'`, 0},
		"notices to the Owner":       {`SELECT count(*) FROM team_changes WHERE restaurant_id = $1`, 0},
	} {
		if n := c.count(tc.sql, restA); n != tc.want {
			t.Errorf("%s: %d, want %d", name, n, tc.want)
		}
	}
	if got := c.locales(); got != "en,kn" {
		t.Errorf("languages %s", got)
	}
	if n := c.count(`SELECT count(*) FROM river.river_job WHERE kind NOT LIKE 'menuimport.%' AND kind NOT LIKE 'media.%'`); n != 0 {
		t.Errorf("%d other jobs, such as an email", n)
	}
	if n := c.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'import.applied' AND payload->>'side' = 'restaurant'
		AND actor_user_id = $1`, owner.user); n != 1 {
		t.Errorf("%d events", n)
	}
}

func TestApplyBeforePublication(t *testing.T) {
	c, _ := newOwnCheck(t, []string{"en"}, dish("40", idli(nil)))
	c.acceptAll()
	if m := c.mustPreview(); m.Live || !slices.Equal(m.names(), []string{"Idli"}) {
		t.Fatalf("%+v", m)
	}
	c.mustAdd()
	if n := c.count(`SELECT count(*) FROM publications WHERE restaurant_id = $1`, restA); n != 0 {
		t.Errorf("%d versions", n)
	}
	rec := c.do(c.by, http.MethodGet, "/api/restaurants/"+restA.String()+"/publications/preview", nil)
	expect(t, "the Publish page", rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), "Idli") {
		t.Errorf("preview %s", rec.Body.String())
	}
}

// onLive publishes a first upload, then reads a second one of the dishes.
func onLive(t *testing.T, dishes ...menuimport.PageItem) *check {
	t.Helper()
	first, _ := newOwnCheck(t, []string{"en"}, dish("40", idli(nil)))
	first.acceptAll()
	first.mustAdd()
	first.publish()
	second := first.again([]string{"en"}, dishes...)
	second.acceptAll()
	return second
}

const renders = `SELECT count(*) FROM river.river_job WHERE kind = 'publishing.render'`

const versions = `SELECT count(*) FROM publications WHERE restaurant_id = $1`

func TestDraftChangesNothingLive(t *testing.T) {
	first, _ := newOwnCheck(t, []string{"en"}, dish("40", idli(nil)))
	first.acceptAll()
	first.mustAdd()
	first.publish()
	first.exec(`DELETE FROM river.river_job WHERE kind = 'publishing.render'`)
	before := first.count(versions, restA)
	c := first.again([]string{"en"}, dish("50", map[string]string{"en": "Vada"}))
	c.acceptAll()
	c.mustPreview()
	if n := c.count(versions, restA); n != before {
		t.Errorf("%d versions, want %d", n, before)
	}
	if n := c.count(renders); n != 0 {
		t.Errorf("%d render jobs", n)
	}
}

func TestApplyOnALiveMenu(t *testing.T) {
	c := onLive(t, dish("50", map[string]string{"en": "Vada"}))
	// The dish on the menu is sold out; adding keeps it so.
	c.exec(`UPDATE menu_items SET availability = 'unavailable' WHERE restaurant_id = $1`, restA)
	m := c.mustPreview()
	if !m.Live || !slices.Equal(m.names(), []string{"Idli", "Vada"}) {
		t.Fatalf("%+v", m)
	}
	c.exec(`DELETE FROM river.river_job WHERE kind = 'publishing.render'`)
	before := c.count(versions, restA)
	expect(t, "publish", c.add(m.Seen, false), http.StatusOK, "")
	if n := c.count(versions, restA); n != before+1 {
		t.Errorf("%d versions, want %d", n, before+1)
	}
	if n := c.count(renders); n != 1 {
		t.Errorf("%d render jobs", n)
	}
	if n := c.count(`SELECT count(*) FROM menu_items i JOIN menu_item_price_entries p ON p.item_id = i.id
		WHERE i.restaurant_id = $1 AND i.availability = 'unavailable' AND p.amount_paise = 4000`, restA); n != 1 {
		t.Error("the dish on the menu changed")
	}
}

func TestDietaryNeedsTheTick(t *testing.T) {
	c, owner := newOwnCheck(t, []string{"en"}, dish("40", idli(nil)), dish("50", map[string]string{"en": "Vada"}))
	c.acceptAll()
	c.details("Idli", veg("milk"))
	m := c.mustPreview()
	d := m.Menu.Categories[0].Dishes[0]
	if d.DietaryClass == nil || *d.DietaryClass != "veg" || !slices.Equal(d.AllergenCodes, []string{"milk"}) {
		t.Fatalf("the preview shows %+v", d)
	}
	if code := fieldError(t, c.add(m.Seen, false), "dietary_confirmed"); code != "required" {
		t.Errorf("%q", code)
	}
	if n := c.items(); n != 0 {
		t.Fatalf("%d dishes added without the tick", n)
	}
	expect(t, "with the tick", c.add(m.Seen, true), http.StatusOK, "")
	if n := c.count(`SELECT count(*) FROM menu_item_revisions WHERE restaurant_id = $1 AND dietary_confirmed_by = $2`,
		restA, owner.user); n != 1 {
		t.Errorf("%d confirmed dishes", n)
	}
	// Without details no tick is needed.
	plain := c.again([]string{"en"}, dish("60", map[string]string{"en": "Puri"}))
	plain.acceptAll()
	expect(t, "no details", plain.add(plain.mustPreview().Seen, false), http.StatusOK, "")
}

func TestPublishNeedsTheMenuSeen(t *testing.T) {
	c := onLive(t, dish("50", map[string]string{"en": "Vada"}))
	seen := c.mustPreview().Seen
	c.exec(`UPDATE menu_items SET availability = 'unavailable' WHERE restaurant_id = $1`, restA) // another phone
	expect(t, "after a Save", c.add(seen, true), http.StatusConflict, "content_changed")

	seen = c.mustPreview().Seen
	id := c.named("Vada").ID
	expect(t, "correct the row", c.patch(id, map[string]any{"prices": []any{map[string]any{"label_code": "", "amount_paise": 6000}},
		"review_state": "accepted"}), http.StatusOK, "")
	expect(t, "after a corrected row", c.add(seen, true), http.StatusConflict, "content_changed")
	if n := c.items(); n != 1 {
		t.Errorf("%d dishes", n)
	}
	expect(t, "no seen", c.send(c.by, http.MethodPost, c.at(restA, "/", c.id.String(), "/apply"),
		map[string]any{"dietary_confirmed": true}), http.StatusUnprocessableEntity, "validation")
}

// A price label that only the upload brings back is shown with the translation it
// has; one that changes after the preview is not what the person saw.
func TestPublishNeedsTheLabelsSeen(t *testing.T) {
	labelled := func(c *check, name string) {
		t.Helper()
		expect(t, "two prices", c.patch(c.named(name).ID, map[string]any{
			"prices": []map[string]any{{"label_code": "", "amount_paise": 3000}, {"label_code": "full", "amount_paise": 5000}},
			"texts":  []map[string]any{label(0, "With ghee")}}), http.StatusOK, "")
	}
	first, _ := newOwnCheck(t, []string{"en", "kn"}, dish("40", idli(nil)))
	labelled(first, "Idli")
	expect(t, "label in Kannada", first.patch(first.named("Idli").ID, map[string]any{"texts": []map[string]any{
		{"field": "price_label", "position": 0, "locale": "kn", "text": "ತುಪ್ಪದೊಂದಿಗೆ"}}}), http.StatusOK, "")
	first.acceptAll()
	first.mustAdd()
	first.exec(`UPDATE menu_items SET archived_at = now() WHERE restaurant_id = $1`, restA)

	c := first.again([]string{"en"}, dish("50", map[string]string{"en": "Vada"}))
	labelled(c, "Vada")
	c.acceptAll()
	seen := c.mustPreview().Seen
	c.exec(`UPDATE translations SET state = 'superseded' WHERE label_text = 'With ghee' AND state = 'approved'`)
	expect(t, "after the label changed", c.add(seen, false), http.StatusConflict, "content_changed")
	expect(t, "looked again", c.add(c.mustPreview().Seen, false), http.StatusOK, "")
}

func TestTickNeedsTheDetailsSeen(t *testing.T) {
	c, _ := newOwnCheck(t, []string{"en"}, dish("40", idli(nil)))
	c.acceptAll()
	c.details("Idli", veg("milk"))
	seen := c.mustPreview().Seen
	c.details("Idli", veg("peanuts")) // another phone
	expect(t, "the old tick", c.add(seen, true), http.StatusConflict, "content_changed")
	if n := c.count(`SELECT count(*) FROM menu_item_revisions WHERE restaurant_id = $1`, restA); n != 0 {
		t.Errorf("%d dishes", n)
	}
}

func TestPublishTwiceAddsOnce(t *testing.T) {
	c := onLive(t, dish("50", map[string]string{"en": "Vada"}))
	seen := c.mustPreview().Seen
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() {
			codes[i] = c.do(c.by, http.MethodPost, c.at(restA, "/", c.id.String(), "/apply"),
				map[string]any{"seen_sha256": seen, "dietary_confirmed": true}).Code
		})
	}
	wg.Wait()
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) {
		t.Errorf("answers %v", codes)
	}
	expect(t, "again", c.add(seen, true), http.StatusConflict, "import_closed")
	if n := c.items(); n != 2 {
		t.Errorf("%d dishes, want 2", n)
	}
}

func TestPreviewLeavesNothing(t *testing.T) {
	c, _ := newOwnCheck(t, []string{"en", "kn"}, dish("40", map[string]string{"en": "Idli", "kn": "ಇಡ್ಲಿ"}))
	c.acceptAll()
	c.details("Idli", veg("milk"))
	counted := func() map[string]int {
		out := map[string]int{}
		for _, table := range []string{"menus", "menu_categories", "menu_items", "menu_item_revisions", "menu_item_price_entries",
			"translations", "approvals", "publications", "team_changes", "audit_logs", "river.river_job", "menu_imports",
			"menu_import_rows", "menu_import_texts"} {
			out[table] = c.count("SELECT count(*) FROM " + table)
		}
		out["languages"] = len(c.locales())
		out["applied rows"] = c.count(`SELECT count(*) FROM menu_import_rows WHERE applied_entity_id IS NOT NULL`)
		return out
	}
	before := counted()
	c.mustPreview()
	c.mustPreview()
	after := counted()
	b, _ := json.Marshal(before)
	a, _ := json.Marshal(after)
	if string(a) != string(b) {
		t.Errorf("before %s, after %s", b, a)
	}
	if c.state() != "ready" {
		t.Errorf("the upload is %s", c.state())
	}
}

func TestPreviewAndApplyPermissions(t *testing.T) {
	c, _ := newOwnCheck(t, []string{"en"}, dish("40", idli(nil)))
	c.acceptAll()
	url := appPath(restA, "/", c.id.String())
	body := map[string]any{"seen_sha256": strings.Repeat("0", 64), "dietary_confirmed": true}
	staff, other := c.restaurantUser(restA, "staff"), c.restaurantUser(restB, "owner")
	expect(t, "Staff preview", c.send(staff, http.MethodGet, url+"/preview", nil), http.StatusForbidden, "")
	expect(t, "Staff apply", c.send(staff, http.MethodPost, url+"/apply", body), http.StatusForbidden, "")
	expect(t, "other preview", c.send(other, http.MethodGet, url+"/preview", nil), http.StatusNotFound, "")
	expect(t, "other apply", c.send(other, http.MethodPost, url+"/apply", body), http.StatusNotFound, "")
	expect(t, "by its own id", c.send(other, http.MethodGet, appPath(restB, "/", c.id.String(), "/preview"), nil),
		http.StatusNotFound, "not_found")
	c.exec(`UPDATE restaurants SET dashboard_access = 'read_only', dashboard_access_reason = 'trial_ended' WHERE id = $1`, restA)
	expect(t, "read-only apply", c.add(c.mustPreview().Seen, true), http.StatusForbidden, "restaurant_read_only")
	c.exec(`UPDATE restaurants SET dashboard_access = 'full', dashboard_access_reason = NULL WHERE id = $1`, restA)
	c.team()
	theirs := c.again([]string{"en"}, dish("40", map[string]string{"en": "Vada"}))
	expect(t, "the restaurant on the team's", c.send(c.restaurantUser(restA, "manager"), http.MethodGet,
		appPath(restA, "/", theirs.id.String(), "/preview"), nil), http.StatusNotFound, "not_found")
}
