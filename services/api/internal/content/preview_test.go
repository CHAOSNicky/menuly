package content_test

// The preview of the menu in its design (D-184): what a send or a Save would
// show, with only what a diner may see.

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func (o *obFx) preview(c *hxClient) map[string]any {
	o.t.Helper()
	path := o.app("/branding/preview")
	if c == o.admin || c == o.support {
		path = o.adm("/branding/preview")
	}
	return o.ok(c, http.MethodGet, path, nil, http.StatusOK)
}

// previewDishes are the dishes of a preview by their English name.
func previewDishes(t *testing.T, p map[string]any) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for _, c := range p["categories"].([]any) {
		for _, d := range c.(map[string]any)["dishes"].([]any) {
			dish := d.(map[string]any)
			out[dish["names"].(map[string]any)["en"].(string)] = dish
		}
	}
	return out
}

func (o *obFx) priceID(item uuid.UUID) string {
	o.t.Helper()
	return o.text(`SELECT id::text FROM menu_item_price_entries WHERE item_id = $1`, item)
}

func TestPreviewShowsWhatASendWouldShow(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn}")
	o.exec(`INSERT INTO restaurant_profiles (restaurant_id, locality, city) VALUES ($1, 'Indiranagar', 'Bengaluru')`, o.a)
	o.dish(o.admin, dietContent("Idli"))
	logo := o.picture("logo")
	o.brand(o.admin, nil, map[string]any{"display_name": "Idli House", "logo": logo, "template": "blossom", "main_colour": "#2f5d3a"})
	o.translateRestaurant(true)

	p := o.preview(o.owner)
	if p["template"] != "blossom" || p["main_colour"] != "#2f5d3a" || p["logo"] != logo.String() {
		t.Errorf("look %v", p)
	}
	name := p["name"].(map[string]any)
	if name["en"] != "Idli House" || name["kn"] == nil {
		t.Errorf("name %v", name)
	}
	if p["locality"] != "Indiranagar" || p["city"] != "Bengaluru" {
		t.Errorf("place %v %v", p["locality"], p["city"])
	}
	d := previewDishes(t, p)["Idli"]
	// The team's draft: nobody confirmed its diet details (D-117).
	if d["dietary_class"] != nil || d["allergen_state"] != "not_provided" || len(d["allergen_codes"].([]any)) != 0 {
		t.Errorf("unconfirmed details shown: %v", d)
	}
}

func TestPreviewWithoutBranding(t *testing.T) {
	o := newOb(t)
	o.dish(o.owner, obContent("Idli"))
	p := o.preview(o.owner)
	if p["template"] != "ember" || p["effects"] != true || p["logo"] != nil || p["slogan"] != nil {
		t.Errorf("defaults %v", p)
	}
	if p["name"].(map[string]any)["en"] == "" {
		t.Error("no name")
	}
}

func TestPreviewConfirmedDetails(t *testing.T) {
	o := newOb(t)
	idli := o.dish(o.admin, dietContent("Idli"))
	o.sendMenu()
	o.approveNow(o.owner, idli)
	d := previewDishes(t, o.preview(o.owner))["Idli"]
	if d["dietary_class"] != "veg" || d["allergen_state"] != "contains" {
		t.Errorf("confirmed details missing: %v", d)
	}
}

func TestPreviewLeavesOutWhatDinersDoNotSee(t *testing.T) {
	o := newOb(t)
	ids := map[string]uuid.UUID{}
	for _, n := range []string{"Shown", "Hidden", "SoldOutHide", "SoldOutShow", "Archived"} {
		ids[n] = o.dish(o.owner, obContent(n))
	}
	o.exec(`UPDATE menu_items SET visibility = 'hidden' WHERE id = $1`, ids["Hidden"])
	o.exec(`UPDATE menu_items SET availability = 'unavailable', unavailable_display = 'hide' WHERE id = $1`, ids["SoldOutHide"])
	o.exec(`UPDATE menu_items SET availability = 'unavailable', unavailable_display = 'show_as_unavailable' WHERE id = $1`, ids["SoldOutShow"])
	o.exec(`UPDATE menu_items SET archived_at = now() WHERE id = $1`, ids["Archived"])

	got := previewDishes(t, o.preview(o.owner))
	names := make([]string, 0, len(got))
	for n := range got {
		names = append(names, n)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"Shown", "SoldOutShow"}) {
		t.Fatalf("dishes %v", names)
	}
	if got["Shown"]["available"] != true || got["SoldOutShow"]["available"] != false {
		t.Errorf("availability %v", got)
	}

	o.exec(`UPDATE menu_categories SET visibility = 'hidden' WHERE id = $1`, o.catOf[o.a])
	if p := o.preview(o.owner); len(p["categories"].([]any)) != 0 {
		t.Errorf("categories %v", p["categories"])
	}
}

func TestPreviewOffers(t *testing.T) {
	now := time.Now().UTC()
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	for _, c := range []struct {
		name     string
		from, to string
		want     bool
	}{
		{"running", at(-time.Hour), at(time.Hour), true},
		{"ended", at(-2 * time.Hour), at(-time.Hour), false},
		{"not started", at(time.Hour), at(2 * time.Hour), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := newOb(t)
			idli := o.dish(o.owner, obContent("Idli"))
			o.ownerSave(idli, map[string]any{"name_en": "Idli", "offers": []map[string]any{{"price_entry_id": o.priceID(idli), "amount_paise": 5000}},
				"offer_valid_from": c.from, "offer_valid_to": c.to})
			price := previewDishes(t, o.preview(o.owner))["Idli"]["prices"].([]any)[0].(map[string]any)
			if price["amount_paise"] != float64(9000) || (price["offer_paise"] != nil) != c.want {
				t.Errorf("price %v, offer wanted %v", price, c.want)
			}
		})
	}
}

// A word of another language counts once a Platform Owner approved it.
func TestPreviewWords(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn,hi}")
	o.dish(o.owner, obContent("Idli"))
	o.exec(`UPDATE vocab_labels SET reviewed_at = now() WHERE kind = 'allergen' AND code = 'milk' AND locale = 'kn'`)
	words := o.preview(o.owner)["words"].(map[string]any)
	milk := words["allergen"].(map[string]any)["milk"].(map[string]any)
	if milk["en"] == nil || milk["kn"] == nil || milk["hi"] != nil {
		t.Errorf("milk %v", milk)
	}
	if words["dietary"].(map[string]any)["veg"] == nil {
		t.Errorf("words %v", words)
	}
}

// A custom price label comes translated, a standard one with its approved word.
func TestPreviewPriceLabels(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn}")
	idli := o.dish(o.owner, obContent("Idli"))
	o.exec(`UPDATE menu_item_price_entries SET label_custom = 'Plate' WHERE item_id = $1`, idli)
	price := previewDishes(t, o.preview(o.owner))["Idli"]["prices"].([]any)[0].(map[string]any)
	if price["label"].(map[string]any)["en"] != "Plate" {
		t.Errorf("label %v", price)
	}
}

func TestPreviewAccess(t *testing.T) {
	o := newOb(t)
	o.dish(o.owner, obContent("Idli"))
	for _, c := range []*hxClient{o.owner, o.manager, o.staff, o.admin, o.support} {
		o.preview(c)
	}
	photographer := o.adminClient(o.photographer)
	if rec := o.send(photographer, http.MethodGet, o.adm("/branding/preview"), nil); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("photographer: %d", rec.Code)
	}
	if rec := o.send(o.owner, http.MethodGet, "/api/restaurants/"+o.b.String()+"/branding/preview", nil); rec.Code != http.StatusNotFound {
		t.Errorf("another restaurant: %d", rec.Code)
	}
	// Staff may look at its pictures; an unknown one is not found.
	rec := o.send(o.staff, http.MethodGet, o.app("/branding/preview/photos/"+uuid.NewString()+"/image?w=320"), nil)
	hxExpect(t, "staff picture", rec, http.StatusNotFound, "not_found")
}

// Where a photo came from stays with the team and the restaurant (D-119).
func TestPreviewNamesNoPhotoSource(t *testing.T) {
	o := newOb(t)
	idli := o.dish(o.admin, obContent("Idli"))
	photo := o.teamPhoto(idli)
	rec := o.send(o.owner, http.MethodGet, o.app("/branding/preview"), nil)
	hxExpect(t, "preview", rec, http.StatusOK, "")
	body := rec.Body.String()
	if !strings.Contains(body, photo.ID.String()) || strings.Contains(body, "source") || strings.Contains(body, "restaurant_original") {
		t.Errorf("body %s", body)
	}
}
