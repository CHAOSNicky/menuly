package menuimport_test

// Adding the checked rows to the restaurant's menu: once, all or nothing, and
// by the rules of the menu for the team (D-137, D-143, D-144).

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

type notAdded struct {
	RowID  string `json:"row_id"`
	Reason string `json:"reason"`
}

type applied struct {
	State                string     `json:"state"`
	Sections             int        `json:"sections"`
	Dishes               int        `json:"dishes"`
	Translations         int        `json:"translations"`
	TranslationsNotAdded int        `json:"translations_not_added"`
	NotAdded             []notAdded `json:"not_added"`
}

func (c *check) apply() *httptest.ResponseRecorder {
	c.t.Helper()
	return c.send(c.admin, http.MethodPost, path(restA, "/", c.id.String(), "/apply"), nil)
}

func (c *check) mustApply() applied {
	c.t.Helper()
	rec := c.apply()
	expect(c.t, "apply", rec, http.StatusOK, "")
	var a applied
	unmarshal(c.t, rec, &a)
	return a
}

// endOnboarding marks restA's menu as approved once.
func (c *check) endOnboarding() {
	c.t.Helper()
	c.exec(`UPDATE restaurants SET onboarding_approved_at = now(), onboarding_approved_by = $2 WHERE id = $1`, restA, c.admin.user)
}

func (c *check) recordRequest() {
	c.t.Helper()
	rec := c.send(c.admin, http.MethodPost, "/api/admin/restaurants/"+restA.String()+"/change-requests", map[string]any{
		"asked_by": "The Owner", "asked_via": "phone", "asked_at": time.Now().Add(-time.Minute).Format(time.RFC3339),
		"note": "Asked for the new dishes on the phone."})
	expect(c.t, "record the request", rec, http.StatusCreated, "")
	c.admin.request, _ = decode(c.t, rec)["id"].(string)
}

func (c *check) items() int {
	c.t.Helper()
	return c.count(`SELECT count(*) FROM menu_items WHERE restaurant_id = $1`, restA)
}

func (c *check) sections() int {
	c.t.Helper()
	return c.count(`SELECT count(*) FROM menu_categories WHERE restaurant_id = $1`, restA)
}

func (c *check) state() string { return c.detail(c.id).State }

func (c *check) locales() string {
	c.t.Helper()
	var out string
	if err := c.d.Admin.QueryRow(c.t.Context(), `SELECT array_to_string(enabled_locales, ',') FROM restaurants WHERE id = $1`, restA).Scan(&out); err != nil {
		c.t.Fatal(err)
	}
	return out
}

func idli(more map[string]string) map[string]string {
	out := map[string]string{"en": "Idli"}
	for k, v := range more {
		out[k] = v
	}
	return out
}

func TestApplyAddsSectionsDishesAndPrices(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", map[string]string{"en": "Idli", "description.en": "Soft"}))
	c.acceptAll()
	got := c.mustApply()
	if got.State != "applied" || got.Sections != 1 || got.Dishes != 1 || len(got.NotAdded) != 0 {
		t.Fatalf("%+v", got)
	}
	if n := c.count(`SELECT count(*) FROM menu_item_revisions r
		JOIN menu_items i ON i.id = r.item_id
		JOIN menu_categories s ON s.id = i.category_id
		JOIN menu_item_price_entries p ON p.item_id = i.id
		WHERE r.restaurant_id = $1 AND s.name_en = 'Dosa' AND r.name_en = 'Idli' AND r.description_en = 'Soft'
		AND i.price_mode = 'listed' AND p.amount_paise = 4000`, restA); n != 1 {
		t.Errorf("%d dishes as read", n)
	}
	if n := c.count(`SELECT count(*) FROM menu_import_rows WHERE import_id = $1 AND applied_entity_id IS NOT NULL`, c.id); n != 2 {
		t.Errorf("%d rows name what they made", n)
	}
	if c.state() != "applied" {
		t.Errorf("state %s", c.state())
	}
	if n := c.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'import.applied' AND restaurant_id = $1`, restA); n != 1 {
		t.Errorf("%d import.applied events", n)
	}
	if n := c.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'item.created' AND payload->>'created_via' = 'import'`); n != 1 {
		t.Errorf("%d items created by an import", n)
	}
}

func TestApplyTwiceAddsOnce(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", idli(nil)))
	c.acceptAll()
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = c.do(c.admin, http.MethodPost, path(restA, "/", c.id.String(), "/apply"), nil).Code
		}()
	}
	wg.Wait()
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) {
		t.Fatalf("two at once: %v", codes)
	}
	expect(t, "once more", c.apply(), http.StatusConflict, "import_closed")
	if c.items() != 1 || c.sections() != 1 {
		t.Errorf("%d dishes in %d sections", c.items(), c.sections())
	}
}

func TestOnlyAcceptedRowsAdded(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", idli(nil)), dish("30", map[string]string{"en": "Vada"}),
		dish("80", map[string]string{"en": "Uttapam"}))
	c.accept(c.named("Dosa").ID, c.named("Idli").ID)
	expect(t, "reject", c.patch(c.named("Vada").ID, map[string]any{"review_state": "rejected"}), http.StatusOK, "")
	got := c.mustApply()
	want := []notAdded{{RowID: c.named("Uttapam").ID, Reason: "not_checked"}}
	if got.Dishes != 1 || !slices.Equal(got.NotAdded, want) || c.items() != 1 {
		t.Errorf("%+v, %d dishes", got, c.items())
	}
}

// A section can wait again while its dishes stay accepted.
func TestDishOfUnacceptedSectionNotAdded(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", idli(nil)))
	c.acceptAll()
	section := c.named("Dosa").ID
	expect(t, "look again", c.patch(section, map[string]any{"review_state": "pending"}), http.StatusOK, "")
	expect(t, "nothing", c.apply(), http.StatusConflict, "nothing_to_add")
	if c.items() != 0 || c.sections() != 0 || c.state() != "ready" {
		t.Errorf("%d dishes, %d sections, %s", c.items(), c.sections(), c.state())
	}
}

func TestRowsWithoutEnglishAreNamedNotAdded(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", idli(nil)), dish("30", map[string]string{"kn": "ವಡೆ"}))
	c.acceptAll()
	got := c.mustApply()
	want := []notAdded{{RowID: c.named("ವಡೆ").ID, Reason: "english_name_missing"}}
	if got.Dishes != 1 || !slices.Equal(got.NotAdded, want) {
		t.Errorf("%+v", got)
	}
}

func TestNothingAcceptedKeepsTheImportOpen(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", idli(nil)))
	expect(t, "nothing", c.apply(), http.StatusConflict, "nothing_to_add")
	if c.state() != "ready" {
		t.Errorf("state %s", c.state())
	}
}

func TestApplyIsAllOrNothing(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", idli(nil)), dish("30", map[string]string{"en": "Vada"}))
	c.acceptAll()
	vada := c.named("Vada").ID
	// A name the menu refuses, past what accepting checks.
	c.exec(`UPDATE menu_import_texts SET text = repeat('a', 500) WHERE row_id = $1 AND field = 'name'`, vada)
	rec := c.apply()
	if code := fieldError(t, rec, "rows."+vada+".name_en"); code == "" {
		t.Errorf("the field is not named: %s", rec.Body.String())
	}
	if c.items() != 0 || c.sections() != 0 || c.state() != "ready" || c.locales() != "en" {
		t.Errorf("%d dishes, %d sections, %s, %s", c.items(), c.sections(), c.state(), c.locales())
	}
}

func TestPrintedUntickedLanguageNotAdded(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", idli(map[string]string{"kn": "ಇಡ್ಲಿ", "ta": "இட்லி"})))
	c.acceptAll()
	got := c.mustApply()
	if got.Translations != 1 {
		t.Errorf("%+v", got)
	}
	if n := c.count(`SELECT count(*) FROM translations WHERE restaurant_id = $1 AND locale = 'kn' AND name = 'ಇಡ್ಲಿ'
		AND origin = 'ai_draft' AND subject_type = 'item'`, restA); n != 1 {
		t.Errorf("%d Kannada drafts", n)
	}
	if n := c.count(`SELECT count(*) FROM translations WHERE locale <> 'kn'`); n != 0 {
		t.Errorf("%d drafts in other languages", n)
	}
	if c.locales() != "en,kn" {
		t.Errorf("languages %s", c.locales())
	}
}

func TestTypedTranslationIsHuman(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", idli(nil)))
	expect(t, "type the Kannada name", c.patch(c.named("Idli").ID, map[string]any{"texts": []map[string]any{
		{"field": "name", "locale": "kn", "text": "ಇಡ್ಲಿ"}}}), http.StatusOK, "")
	c.acceptAll()
	c.mustApply()
	if n := c.count(`SELECT count(*) FROM translations WHERE locale = 'kn' AND origin = 'human'`); n != 1 {
		t.Errorf("%d typed drafts", n)
	}
}

func TestLocalesOnlyAdded(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", idli(nil)))
	c.exec(`UPDATE restaurants SET enabled_locales = '{en,hi}' WHERE id = $1`, restA)
	c.acceptAll()
	c.mustApply()
	if c.locales() != "en,kn,hi" {
		t.Errorf("languages %s", c.locales())
	}
}

func TestDietNotProvided(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", idli(nil)))
	c.acceptAll()
	c.mustApply()
	if n := c.count(`SELECT count(*) FROM menu_item_revisions WHERE restaurant_id = $1 AND dietary_class IS NULL
		AND allergen_state = 'not_provided' AND NOT jain_friendly AND NOT vegan
		AND dietary_confirmed_at IS NULL`, restA); n != 1 {
		t.Errorf("%d dishes without diet details", n)
	}
}

func TestNothingApprovedByApply(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", idli(map[string]string{"kn": "ಇಡ್ಲಿ"})))
	c.acceptAll()
	c.mustApply()
	for name, sql := range map[string]string{
		"approved dishes": `SELECT count(*) FROM menu_items WHERE approved_revision_id IS NOT NULL`,
		"versions":        `SELECT count(*) FROM menu_item_revisions WHERE state <> 'draft'`,
		"translations":    `SELECT count(*) FROM translations WHERE state <> 'draft'`,
		"approvals":       `SELECT count(*) FROM approvals`,
	} {
		if n := c.count(sql); n != 0 {
			t.Errorf("%s: %d", name, n)
		}
	}
}

func TestAfterOnboardingNeedsProof(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", idli(map[string]string{"kn": "ಇಡ್ಲಿ"})))
	c.acceptAll()
	c.endOnboarding()
	expect(t, "without", c.apply(), http.StatusConflict, "change_request_required")
	if c.items() != 0 || c.state() != "ready" || c.locales() != "en" {
		t.Fatalf("written without a request: %d dishes, %s, %s", c.items(), c.state(), c.locales())
	}
	c.recordRequest()
	got := c.mustApply()
	if got.Dishes != 1 || got.Translations != 1 {
		t.Errorf("%+v", got)
	}
	// A change on request is live at once, and the Owner is told in one email.
	if n := c.count(`SELECT count(*) FROM menu_items WHERE approved_revision_id IS NOT NULL`); n != 1 {
		t.Errorf("%d approved dishes", n)
	}
	if n := c.count(`SELECT count(*) FROM translations WHERE state = 'approved' AND locale = 'kn'`); n != 1 {
		t.Errorf("%d live translations", n)
	}
	for kind, want := range map[string]int{"structure": 2, "translation": 1, "languages": 1} {
		if n := c.count(`SELECT count(*) FROM team_changes WHERE restaurant_id = $1 AND kind = $2`, restA, kind); n != want {
			t.Errorf("told %s: %d, want %d", kind, n, want)
		}
	}
	if n := c.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.team_changes_email'`); n != 1 {
		t.Errorf("%d emails", n)
	}
}

// After onboarding a translation is live at once, so it must be complete.
func TestIncompleteTranslationNotAddedAfterOnboarding(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", map[string]string{"en": "Idli", "description.en": "Soft", "kn": "ಇಡ್ಲಿ"}))
	c.acceptAll()
	c.endOnboarding()
	c.recordRequest()
	got := c.mustApply()
	if got.Dishes != 1 || got.Translations != 0 || got.TranslationsNotAdded != 1 {
		t.Errorf("%+v", got)
	}
}

// A description without its name in that language is not lost without a word.
func TestDescriptionWithoutItsNameIsCounted(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", idli(map[string]string{"description.kn": "ಮೃದು"})))
	c.acceptAll()
	if got := c.mustApply(); got.Translations != 0 || got.TranslationsNotAdded != 1 {
		t.Errorf("%+v", got)
	}
}

func TestExistingDishNotReplaced(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", map[string]string{"en": "Masala Dosa"}))
	c.existing(restA, "Masala Dosa")
	c.acceptAll()
	c.mustApply()
	if c.items() != 2 {
		t.Errorf("%d dishes", c.items())
	}
	if n := c.count(`SELECT count(*) FROM menu_item_revisions WHERE revision_no = 1 AND name_en = 'Masala Dosa'`); n != 2 {
		t.Errorf("%d first versions", n)
	}
}

// Dishes join a section of the same name; no second section appears.
func TestSectionOfTheSameNameIsUsed(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", idli(nil)))
	menu, section := uuid.New(), uuid.New()
	c.exec(`INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, menu, restA)
	c.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, 'DOSA', 1)`, section, restA, menu)
	c.acceptAll()
	got := c.mustApply()
	if got.Sections != 0 || got.Dishes != 1 || c.sections() != 1 {
		t.Errorf("%+v, %d sections", got, c.sections())
	}
	if n := c.count(`SELECT count(*) FROM menu_items WHERE category_id = $1`, section); n != 1 {
		t.Errorf("%d dishes in the section", n)
	}
}

// A label two dishes share is translated once.
func TestOwnPriceLabelTranslatedOnce(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", idli(nil)), dish("30", map[string]string{"en": "Vada"}))
	for _, name := range []string{"Idli", "Vada"} {
		expect(t, "two prices", c.patch(c.named(name).ID, map[string]any{
			"prices": []map[string]any{{"label_code": "", "amount_paise": 3000}, {"label_code": "", "amount_paise": 5000}},
			"texts": []map[string]any{
				{"field": "price_label", "position": 0, "locale": "en", "text": "With ghee"},
				{"field": "price_label", "position": 0, "locale": "kn", "text": "ತುಪ್ಪದೊಂದಿಗೆ"},
				{"field": "price_label", "position": 1, "locale": "en", "text": "With podi"},
			}}), http.StatusOK, "")
	}
	c.acceptAll()
	got := c.mustApply()
	if got.Dishes != 2 || got.Translations != 1 {
		t.Errorf("%+v", got)
	}
	if n := c.count(`SELECT count(*) FROM translations WHERE subject_type = 'price_label_custom' AND label_text = 'With ghee' AND locale = 'kn'`); n != 1 {
		t.Errorf("%d label drafts", n)
	}
}

func TestApplyWaitsForTranslating(t *testing.T) {
	c := newCheck(t, []string{"en", "kn"}, dish("40", idli(nil)))
	c.acceptAll()
	c.startTranslating()
	expect(t, "translating", c.apply(), http.StatusConflict, "import_translating")
	if c.items() != 0 {
		t.Errorf("%d dishes", c.items())
	}
}

func TestApplyNeedsDraftEdit(t *testing.T) {
	c := newCheck(t, []string{"en"}, dish("40", idli(nil)))
	c.acceptAll()
	for role, status := range map[string]int{"support": http.StatusForbidden, "photographer": http.StatusNotFound} {
		u := c.internalUser(role)
		expect(t, role, c.send(u, http.MethodPost, path(restA, "/", c.id.String(), "/apply"), nil), status, "")
	}
	other := c.send(c.admin, http.MethodPost, path(restB, "/", c.id.String(), "/apply"), nil)
	expect(t, "another restaurant", other, http.StatusNotFound, "not_found")
	if c.items() != 0 || strings.Contains(other.Body.String(), "Idli") {
		t.Errorf("%d dishes: %s", c.items(), other.Body.String())
	}
}
