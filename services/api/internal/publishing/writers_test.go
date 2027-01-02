package publishing_test

// Every change of a menu reaches the live menu: one case for each route of the
// two dashboards that changes it, and a walk of the route table so that a new
// route cannot be forgotten (doc 03 §7).

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
)

// writers is a live menu of alpha that its people can change: a category with
// dishes, published by the Owner and rendered, and a recorded request of the
// restaurant that the team's changes name.
type writers struct {
	*apiEnv
	mains uuid.UUID
	seq   int
}

// call is one request of a case.
type call struct {
	who          *client
	method, path string
	body         any
	status       int
}

func newWriters(t *testing.T) *writers {
	t.Helper()
	w := &writers{apiEnv: newAPIEnv(t)}
	w.mains = w.newCategory("Mains")
	w.newDish("Masala Dosa")
	w.publishNow(w.owner)
	w.render(restA)
	w.record()
	return w
}

// record records the restaurant's request, which the team names from then on.
func (w *writers) record() {
	w.t.Helper()
	got := w.expect(w.admin, http.MethodPost, adm(restA, "/change-requests"), map[string]any{
		"asked_by": "The Owner", "asked_via": "phone", "asked_at": time.Now().Add(-time.Minute).Format(time.RFC3339),
		"note": "Asked for a change on the phone."}, http.StatusCreated, "")
	w.admin.request, _ = got["id"].(string)
}

func (w *writers) name(prefix string) string {
	w.seq++
	return fmt.Sprintf("%s %d", prefix, w.seq)
}

func (w *writers) newCategory(name string) uuid.UUID {
	w.t.Helper()
	got := w.expect(w.owner, http.MethodPost, app(restA, "/categories"), map[string]any{"name": name}, http.StatusCreated, "")
	return uuid.MustParse(got["id"].(string))
}

func (w *writers) newDish(name string) uuid.UUID { return w.apiDish(w.owner, w.mains, name) }

type menuItem struct {
	ID      uuid.UUID `json:"id"`
	Version int       `json:"version"`
	Prices  []struct {
		ID uuid.UUID `json:"id"`
	} `json:"prices"`
	Approved *struct {
		RevisionID uuid.UUID `json:"revision_id"`
	} `json:"approved"`
}

type menuRead struct {
	Settings struct {
		Version int `json:"version"`
	} `json:"settings"`
	Categories []struct {
		ID      uuid.UUID  `json:"id"`
		Version int        `json:"version"`
		Items   []menuItem `json:"items"`
	} `json:"categories"`
}

func (w *writers) menu() menuRead {
	w.t.Helper()
	rec := w.send(w.owner, http.MethodGet, app(restA, "/menu"), nil, true)
	var out menuRead
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		w.t.Fatal(err)
	}
	return out
}

func (w *writers) item(id uuid.UUID) menuItem {
	w.t.Helper()
	for _, c := range w.menu().Categories {
		for _, i := range c.Items {
			if i.ID == id {
				return i
			}
		}
	}
	w.t.Fatalf("no dish %s", id)
	return menuItem{}
}

func (w *writers) categoryVersion(id uuid.UUID) int {
	w.t.Helper()
	for _, c := range w.menu().Categories {
		if c.ID == id {
			return c.Version
		}
	}
	w.t.Fatalf("no category %s", id)
	return 0
}

func (w *writers) categoryIDs() (out []uuid.UUID) {
	for _, c := range w.menu().Categories {
		out = append(out, c.ID)
	}
	return out
}

// saveContent is the content of a Save.
func saveContent(name string, extra map[string]any) map[string]any {
	out := map[string]any{"name_en": name}
	maps.Copy(out, extra)
	return out
}

// draftTranslation is a Kannada name of a dish waiting to be checked.
func (w *writers) draftTranslation(item uuid.UUID, state string) (id uuid.UUID, contentSHA, sourceSHA string) {
	w.t.Helper()
	sheet := w.expect(w.admin, http.MethodGet, adm(restA, "/translations/kn"), nil, http.StatusOK, "")
	for _, r := range sheet["rows"].([]any) {
		row := r.(map[string]any)
		if row["subject_id"] == item.String() {
			sourceSHA = row["source_sha256"].(string)
		}
	}
	id = uuid.New()
	sum := strings.Repeat("ab", 32)
	var source []byte
	for i := 0; i < 64; i += 2 {
		var b byte
		if _, err := fmt.Sscanf(sourceSHA[i:i+2], "%02x", &b); err != nil {
			w.t.Fatal(err)
		}
		source = append(source, b)
	}
	w.exec(`INSERT INTO translations (id, restaurant_id, locale, subject_type, item_id, source_revision_id, source_sha256,
			name, origin, content_sha256, state, created_by, editors)
		SELECT $1, $2, 'kn', 'item', id, approved_revision_id, $4, 'ದೋಸೆ', 'human', decode($5, 'hex'), $6, $7, ARRAY[$7]::uuid[]
		FROM menu_items WHERE id = $3`, id, restA, item, source, sum, state, w.admin.user)
	return id, sum, sourceSHA
}

// enableKannada picks Kannada for alpha's menu.
func (w *writers) enableKannada() {
	w.exec(`UPDATE restaurants SET enabled_locales = '{en,kn}' WHERE id = $1`, restA)
}

// asset is a checked upload of alpha.
func (w *writers) asset(purpose string) uuid.UUID {
	w.t.Helper()
	id := uuid.New()
	w.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, uploaded_by, validation_state, sha256)
		VALUES ($1, $2, $3, 'private', $4, $5, 'valid', decode(md5($4) || md5($4), 'hex'))`,
		id, restA, purpose, "test/"+id.String(), w.owner.user)
	return id
}

// importReady is an upload of a printed menu, read and checked: one section and
// one dish.
func (w *writers) importReady(section, dish string) uuid.UUID {
	w.t.Helper()
	imp, cat, item := uuid.New(), uuid.New(), uuid.New()
	w.exec(`INSERT INTO menu_imports (id, restaurant_id, state, locales, created_by) VALUES ($1, $2, 'ready', '{en}', $3)`,
		imp, restA, w.admin.user)
	w.exec(`INSERT INTO menu_import_rows (id, restaurant_id, import_id, kind, sort_order, review_state)
		VALUES ($1, $2, $3, 'category', 1, 'accepted')`, cat, restA, imp)
	w.exec(`INSERT INTO menu_import_rows (id, restaurant_id, import_id, kind, parent_row_id, sort_order, price_mode, prices,
			review_state)
		VALUES ($1, $2, $3, 'item', $4, 2, 'listed', '[{"amount_paise":9000}]', 'accepted')`, item, restA, imp, cat)
	for id, name := range map[uuid.UUID]string{cat: section, item: dish} {
		w.exec(`INSERT INTO menu_import_texts (restaurant_id, row_id, field, locale, text, origin, state)
			VALUES ($1, $2, 'name', 'en', $3, 'human', 'accepted')`, restA, id, name)
	}
	return imp
}

// review is a request of the previous release, sent, with one version of a dish
// that waits for the Owner's decision.
func (w *writers) review(item uuid.UUID) uuid.UUID {
	w.t.Helper()
	rev := uuid.New()
	draft, err := content.Validate(content.ItemContent{NameEN: "Rava Dosa"})
	if err != nil {
		w.t.Fatal(err)
	}
	sum := content.Hash(draft)
	w.exec(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by)
		SELECT $1, $2, $3, max(revision_no) + 1, 'Rava Dosa', $5, $4
		FROM menu_item_revisions WHERE item_id = $3`, rev, restA, item, w.admin.user, sum[:])
	ctx := audit.WithActor(w.t.Context(), audit.Actor{Kind: "internal", UserID: w.admin.user})
	var id uuid.UUID
	w.do(restA, func(tx pgx.Tx) error {
		req, err := content.CreateReview(ctx, tx, restA, w.admin.user, "Changes", nil, []uuid.UUID{rev})
		if err != nil {
			return err
		}
		id = req.ID
		_, err = content.SendReview(ctx, tx, restA, req.ID, req.Version, now)
		return err
	})
	return id
}

var originalPoints = map[string]bool{"actual_dish": true, "no_added_or_removed_ingredients": true,
	"no_portion_change": true, "no_material_change": true}

// catalogCases are the routes of catalog, the same for the restaurant and the
// team: who is the caller and base the path of the restaurant.
func catalogCases(group string) map[string]func(w *writers) call {
	at := func(w *writers) (*client, string) {
		if group == "admin" {
			return w.admin, adm(restA, "")
		}
		return w.owner, app(restA, "")
	}
	prefix := "/api/restaurants/{rid}"
	if group == "admin" {
		prefix = "/api/admin/restaurants/{rid}"
	}
	req := func(w *writers, method, tail string, body any, status int) call {
		who, base := at(w)
		return call{who: who, method: method, path: base + tail, body: body, status: status}
	}
	return map[string]func(w *writers) call{
		"POST " + prefix + "/categories": func(w *writers) call {
			return req(w, http.MethodPost, "/categories", map[string]any{"name": w.name("Breads")}, http.StatusCreated)
		},
		"PUT " + prefix + "/categories/order": func(w *writers) call {
			w.newCategory(w.name("Sweets"))
			ids := w.categoryIDs()
			slices.Reverse(ids)
			return req(w, http.MethodPut, "/categories/order", map[string]any{"ids": ids}, http.StatusNoContent)
		},
		"PATCH " + prefix + "/categories/{cid}": func(w *writers) call {
			return req(w, http.MethodPatch, "/categories/"+w.mains.String(),
				map[string]any{"name": w.name("Mains"), "version": w.categoryVersion(w.mains)}, http.StatusOK)
		},
		"POST " + prefix + "/categories/{cid}/archive": func(w *writers) call {
			empty := w.newCategory(w.name("Empty"))
			return req(w, http.MethodPost, "/categories/"+empty.String()+"/archive",
				map[string]any{"version": w.categoryVersion(empty)}, http.StatusNoContent)
		},
		"PUT " + prefix + "/categories/{cid}/visibility": func(w *writers) call {
			other := w.newCategory(w.name("Drinks"))
			return req(w, http.MethodPut, "/categories/"+other.String()+"/visibility",
				map[string]any{"visibility": "hidden", "version": w.categoryVersion(other)}, http.StatusOK)
		},
		"POST " + prefix + "/items": func(w *writers) call {
			return req(w, http.MethodPost, "/items", map[string]any{"category_id": w.mains, "price_mode": "listed",
				"content": saveContent(w.name("Idli"), nil), "prices": []map[string]any{{"amount_paise": 5000}}}, http.StatusCreated)
		},
		"PATCH " + prefix + "/items/{iid}": func(w *writers) call {
			other := w.newCategory(w.name("Specials"))
			dish := w.newDish(w.name("Vada"))
			return req(w, http.MethodPatch, "/items/"+dish.String(),
				map[string]any{"category_id": other, "version": w.item(dish).Version}, http.StatusOK)
		},
		"PUT " + prefix + "/categories/{cid}/items/order": func(w *writers) call {
			w.newDish(w.name("Upma"))
			var ids []uuid.UUID
			for _, c := range w.menu().Categories {
				if c.ID == w.mains {
					for _, i := range c.Items {
						ids = append(ids, i.ID)
					}
				}
			}
			slices.Reverse(ids)
			return req(w, http.MethodPut, "/categories/"+w.mains.String()+"/items/order", map[string]any{"ids": ids},
				http.StatusNoContent)
		},
		"POST " + prefix + "/items/{iid}/archive": func(w *writers) call {
			dish := w.newDish(w.name("Poori"))
			return req(w, http.MethodPost, "/items/"+dish.String()+"/archive", map[string]any{"version": w.item(dish).Version},
				http.StatusNoContent)
		},
		"POST " + prefix + "/items/{iid}/revisions": func(w *writers) call {
			dish := w.newDish(w.name("Bath"))
			return req(w, http.MethodPost, "/items/"+dish.String()+"/revisions", map[string]any{"draft_id": nil, "version": nil,
				"approved_id": w.item(dish).Approved.RevisionID, "content": saveContent(w.name("Kesari Bath"), nil)}, http.StatusOK)
		},
		"PUT " + prefix + "/items/{iid}/prices": func(w *writers) call {
			dish := w.newDish(w.name("Kulcha"))
			item := w.item(dish)
			return req(w, http.MethodPut, "/items/"+dish.String()+"/prices", map[string]any{"price_mode": "listed",
				"prices": []map[string]any{{"id": item.Prices[0].ID, "amount_paise": 12000}}, "version": item.Version}, http.StatusOK)
		},
		"PATCH " + prefix + "/items/{iid}/availability": func(w *writers) call {
			dish := w.newDish(w.name("Roti"))
			return req(w, http.MethodPatch, "/items/"+dish.String()+"/availability",
				map[string]any{"availability": "unavailable", "version": w.item(dish).Version}, http.StatusOK)
		},
		"PUT " + prefix + "/items/{iid}/unavailable-display": func(w *writers) call {
			dish := w.newDish(w.name("Naan"))
			return req(w, http.MethodPut, "/items/"+dish.String()+"/unavailable-display",
				map[string]any{"unavailable_display": "hide", "version": w.item(dish).Version}, http.StatusOK)
		},
		"PUT " + prefix + "/items/{iid}/visibility": func(w *writers) call {
			dish := w.newDish(w.name("Paratha"))
			return req(w, http.MethodPut, "/items/"+dish.String()+"/visibility",
				map[string]any{"visibility": "hidden", "version": w.item(dish).Version}, http.StatusOK)
		},
		"PUT " + prefix + "/menu-settings/tax-display": func(w *writers) call {
			return req(w, http.MethodPut, "/menu-settings/tax-display",
				map[string]any{"tax_display": "inclusive", "version": w.menu().Settings.Version}, http.StatusOK)
		},
		"PUT " + prefix + "/menu-settings/unavailable-default": func(w *writers) call {
			return req(w, http.MethodPut, "/menu-settings/unavailable-default",
				map[string]any{"unavailable_default": "hide", "version": w.menu().Settings.Version}, http.StatusOK)
		},
	}
}

// unconfirmed adds a dish whose diet details the team entered, so that they wait
// for the restaurant (D-117).
func (w *writers) unconfirmed() (revision, sha string) {
	w.t.Helper()
	w.expect(w.admin, http.MethodPost, adm(restA, "/items"), map[string]any{"category_id": w.mains, "price_mode": "listed",
		"content": saveContent(w.name("Pongal"), map[string]any{"dietary_class": "veg"}),
		"prices":  []map[string]any{{"amount_paise": 7000}}}, http.StatusCreated, "")
	got := w.expect(w.admin, http.MethodGet, adm(restA, "/dietary-confirmations"), nil, http.StatusOK, "")
	v := got["waiting"].([]any)[0].(map[string]any)
	return v["revision_id"].(string), v["content_sha256"].(string)
}

// cases are the routes that change a menu, by their rule's key.
func cases() map[string]func(w *writers) call {
	out := catalogCases("app")
	maps.Copy(out, catalogCases("admin"))
	photo := func(w *writers, who *client, base string, team bool) call {
		dish := w.newDish(w.name("Dosa"))
		body := map[string]any{"confirmed": true,
			"photos": []map[string]any{{"item_id": dish, "replaces": nil, "asset_id": w.asset("dish_photo")}}}
		if team {
			body["source"], body["checklist"] = "restaurant_original", originalPoints
		}
		return call{who: who, method: http.MethodPost, path: base + "/photos", body: body, status: http.StatusNoContent}
	}
	brand := func(w *writers, who *client, base string) call {
		page := w.expect(who, http.MethodGet, base+"/branding", nil, http.StatusOK, "")
		var replaces any
		if shown, ok := page["shown"].(map[string]any); ok {
			replaces = shown["id"]
		}
		return call{who: who, method: http.MethodPut, path: base + "/branding", status: http.StatusOK, body: map[string]any{
			"display_name": "Test alpha", "slogan": w.name("Slogan"), "description": "", "template": "ember",
			"main_colour": "", "accent_colour": "", "effects": true, "logo": nil, "cover": nil,
			"google_rating": "", "google_reviews": 0, "replaces": replaces, "confirmed": false}}
	}
	profile := func(w *writers, who *client, base string) call {
		got := w.expect(who, http.MethodGet, base+"/profile", nil, http.StatusOK, "")
		return call{who: who, method: http.MethodPut, path: base + "/profile", status: http.StatusOK,
			body: map[string]any{"city": "Mysuru", "locality": w.name("Road"), "version": got["version"]}}
	}
	languages := func(w *writers, who *client, base string) call {
		return call{who: who, method: http.MethodPut, path: base + "/languages", status: http.StatusOK,
			body: map[string]any{"enabled": []string{"en", "kn"}, "from": []string{"en"}}}
	}
	app, admin := app(restA, ""), adm(restA, "")
	out["POST /api/restaurants/{rid}/dietary-confirmations"] = func(w *writers) call {
		revision, sha := w.unconfirmed()
		return call{who: w.owner, method: http.MethodPost, path: app + "/dietary-confirmations", status: http.StatusNoContent,
			body: map[string]any{"versions": []map[string]any{{"revision_id": revision, "content_sha256": sha}}}}
	}
	out["POST /api/admin/restaurants/{rid}/dietary-confirmations"] = func(w *writers) call {
		revision, sha := w.unconfirmed()
		return call{who: w.admin, method: http.MethodPost, path: admin + "/dietary-confirmations", status: http.StatusNoContent,
			body: map[string]any{"versions": []map[string]any{{"revision_id": revision, "content_sha256": sha}},
				"confirmed_by": w.owner.user, "confirmed_via": "phone", "confirmed_at": time.Now().Format(time.RFC3339)}}
	}
	out["PUT /api/restaurants/{rid}/languages"] = func(w *writers) call { return languages(w, w.owner, app) }
	out["PUT /api/admin/restaurants/{rid}/languages"] = func(w *writers) call { return languages(w, w.admin, admin) }
	out["PUT /api/restaurants/{rid}/branding"] = func(w *writers) call { return brand(w, w.owner, app) }
	out["PUT /api/admin/restaurants/{rid}/branding"] = func(w *writers) call { return brand(w, w.admin, admin) }
	out["POST /api/restaurants/{rid}/photos"] = func(w *writers) call { return photo(w, w.owner, app, false) }
	out["POST /api/admin/restaurants/{rid}/photos"] = func(w *writers) call { return photo(w, w.admin, admin, true) }
	out["PUT /api/restaurants/{rid}/profile"] = func(w *writers) call { return profile(w, w.owner, app) }
	out["PUT /api/admin/restaurants/{rid}/profile"] = func(w *writers) call { return profile(w, w.admin, admin) }

	out["PUT /api/admin/restaurants/{rid}/translations/{locale}"] = func(w *writers) call {
		w.enableKannada()
		dish := w.newDish(w.name("Thatte Idli"))
		sheet := w.expect(w.admin, http.MethodGet, admin+"/translations/kn", nil, http.StatusOK, "")
		var source any
		for _, r := range sheet["rows"].([]any) {
			if row := r.(map[string]any); row["subject_id"] == dish.String() {
				source = row["source_sha256"]
			}
		}
		return call{who: w.admin, method: http.MethodPut, path: admin + "/translations/kn", status: http.StatusOK,
			body: map[string]any{"subject_type": "item", "subject_id": dish, "source_sha256": source, "open_id": nil, "version": 0,
				"name": "ತಟ್ಟೆ ಇಡ್ಲಿ"}}
	}
	out["POST /api/admin/restaurants/{rid}/translations/{locale}/check"] = func(w *writers) call {
		w.enableKannada()
		id, sha, _ := w.draftTranslation(w.newDish(w.name("Set Dosa")), "draft")
		return call{who: w.admin, method: http.MethodPost, path: admin + "/translations/kn/check", status: http.StatusNoContent,
			body: map[string]any{"translations": []map[string]any{{"id": id, "content_sha256": sha}}}}
	}
	out["POST /api/admin/restaurants/{rid}/translations/{locale}/confirm"] = func(w *writers) call {
		w.enableKannada()
		dish := w.newDish(w.name("Neer Dosa"))
		// An approved text of an earlier English: the Save of another name made it outdated.
		id, sha, source := w.draftTranslation(dish, "outdated")
		return call{who: w.admin, method: http.MethodPost, path: admin + "/translations/kn/confirm", status: http.StatusNoContent,
			body: map[string]any{"translations": []map[string]any{{"id": id, "content_sha256": sha, "source_sha256": source}}}}
	}
	// The restaurant's own translations are the same three writes on its routes.
	const own = "/api/restaurants/{rid}/translations/{locale}"
	sheetOfKannada := "/api/restaurants/" + restA.String() + "/translations/kn"
	out["PUT "+own] = func(w *writers) call {
		w.enableKannada()
		dish := w.newDish(w.name("Rava Idli"))
		sheet := w.expect(w.owner, http.MethodGet, sheetOfKannada, nil, http.StatusOK, "")
		var source any
		for _, r := range sheet["rows"].([]any) {
			if row := r.(map[string]any); row["subject_id"] == dish.String() {
				source = row["source_sha256"]
			}
		}
		return call{who: w.owner, method: http.MethodPut, path: sheetOfKannada, status: http.StatusOK,
			body: map[string]any{"subject_type": "item", "subject_id": dish, "source_sha256": source, "open_id": nil, "version": 0,
				"name": "ರವೆ ಇಡ್ಲಿ"}}
	}
	out["POST "+own+"/check"] = func(w *writers) call {
		w.enableKannada()
		id, sha, _ := w.draftTranslation(w.newDish(w.name("Kanchi Idli")), "draft")
		return call{who: w.owner, method: http.MethodPost, path: sheetOfKannada + "/check", status: http.StatusNoContent,
			body: map[string]any{"translations": []map[string]any{{"id": id, "content_sha256": sha}}}}
	}
	out["POST "+own+"/confirm"] = func(w *writers) call {
		w.enableKannada()
		id, sha, source := w.draftTranslation(w.newDish(w.name("Benne Dosa")), "outdated")
		return call{who: w.owner, method: http.MethodPost, path: sheetOfKannada + "/confirm", status: http.StatusNoContent,
			body: map[string]any{"translations": []map[string]any{{"id": id, "content_sha256": sha, "source_sha256": source}}}}
	}
	out["POST /api/admin/restaurants/{rid}/publications/{no}/restore"] = func(w *writers) call {
		then := w.newest()
		w.newDish(w.name("Rasam Vada"))
		return call{who: w.admin, method: http.MethodPost, path: versionPath(restA, then, "/restore"), status: http.StatusAccepted,
			body: map[string]any{"current": w.newest()}}
	}
	out["POST /api/admin/restaurants/{rid}/menu-imports/{mid}/apply"] = func(w *writers) call {
		imp := w.importReady(w.name("Imported"), w.name("Imported Dosa"))
		return call{who: w.admin, method: http.MethodPost, path: admin + "/menu-imports/" + imp.String() + "/apply", status: http.StatusOK}
	}
	out["POST /api/restaurants/{rid}/menu-imports/{mid}/apply"] = func(w *writers) call {
		imp := w.importReady(w.name("Own Section"), w.name("Own Dosa"))
		w.exec(`UPDATE menu_imports SET side = 'restaurant' WHERE id = $1`, imp)
		url := app + "/menu-imports/" + imp.String()
		got := w.expect(w.owner, http.MethodGet, url+"/preview", nil, http.StatusOK, "")
		return call{who: w.owner, method: http.MethodPost, path: url + "/apply", status: http.StatusOK,
			body: map[string]any{"seen_sha256": got["seen_sha256"], "dietary_confirmed": false}}
	}
	out["POST /api/restaurants/{rid}/review-requests/{id}/decisions"] = func(w *writers) call {
		dish := w.newDish(w.name("Onion Dosa"))
		id := w.review(dish)
		got := w.expect(w.owner, http.MethodGet, app+"/review-requests/"+id.String(), nil, http.StatusOK, "")
		target := got["targets"].([]any)[0].(map[string]any)
		return call{who: w.owner, method: http.MethodPost, path: app + "/review-requests/" + id.String() + "/decisions",
			status: http.StatusNoContent, body: map[string]any{"decisions": []map[string]any{{"target_id": target["target_id"],
				"decision": "approved", "content_sha256": target["content_sha256"]}}}}
	}
	return out
}

// firstPublications are the routes that put a menu live for the first time.
var firstPublications = []string{"POST /api/restaurants/{rid}/publications",
	"POST /api/restaurants/{rid}/onboarding-approvals/{id}/approve"}

// noChange are the unsafe routes that change nothing that a diner reads, each
// with the reason.
var noChange = map[string]string{
	"POST /api/auth/": "accounts and sessions",

	"PUT /api/restaurants/{rid}/menu-settings/search-indexing":              "search engines only; catalog: TestSearchIndexingMakesNoVersion",
	"PUT /api/admin/restaurants/{rid}/menu-settings/search-indexing":        "search engines only; catalog: TestSearchIndexingMakesNoVersion",
	"POST /api/restaurants/{rid}/revisions/{rev}/withdraw":                  "drops a draft, never the approved text",
	"POST /api/admin/restaurants/{rid}/revisions/{rev}/withdraw":            "drops a draft, never the approved text",
	"POST /api/restaurants/{rid}/onboarding-approvals/{id}/request-changes": "nothing is approved",
	"POST /api/admin/restaurants/{rid}/onboarding-approvals":                "sends the menu to be approved",
	"POST /api/admin/restaurants/{rid}/onboarding-approvals/{id}/cancel":    "cancels the send",
	"PUT /api/admin/restaurants/{rid}/onboarding-approvals/{id}/assignee":   "who follows the approval",
	"POST /api/admin/restaurants/{rid}/review-requests/{id}/cancel":         "cancels a request",

	"POST /api/admin/restaurants/{rid}/translations/{locale}/discard": "drops drafts, never the approved text",
	"POST /api/admin/vocabulary/{locale}/approve":                     "the platform's words: publishing.due takes them up",
	"POST /api/restaurants/{rid}/translations/{locale}/discard":       "drops drafts, never the approved text",

	"POST /api/restaurants/{rid}/photos/uploads":                               "an upload is not on the menu",
	"POST /api/restaurants/{rid}/photos/uploads/{aid}/complete":                "an upload is not on the menu",
	"POST /api/restaurants/{rid}/branding/uploads":                             "an upload is not on the menu",
	"POST /api/restaurants/{rid}/branding/uploads/{aid}/complete":              "an upload is not on the menu",
	"POST /api/admin/restaurants/{rid}/uploads":                                "an upload is not on the menu",
	"POST /api/admin/restaurants/{rid}/uploads/{aid}/complete":                 "an upload is not on the menu",
	"POST /api/admin/restaurants/{rid}/photos/uploads":                         "an upload is not on the menu",
	"POST /api/admin/restaurants/{rid}/photos/uploads/{aid}/complete":          "an upload is not on the menu",
	"POST /api/admin/restaurants/{rid}/branding/uploads":                       "an upload is not on the menu",
	"POST /api/admin/restaurants/{rid}/branding/uploads/{aid}/complete":        "an upload is not on the menu",
	"POST /api/admin/restaurants/{rid}/change-requests/uploads":                "the proof of a request",
	"POST /api/admin/restaurants/{rid}/change-requests/uploads/{aid}/complete": "the proof of a request",
	"POST /api/admin/restaurants/{rid}/change-requests":                        "records a request",

	"POST /api/admin/restaurants/{rid}/menu-pause":                     "pauses the menu; its versions stay",
	"POST /api/admin/restaurants/{rid}/menu-resume":                    "ends Menuly's pause; its versions stay",
	"POST /api/admin/restaurants/{rid}/churn":                          "the restaurant leaves; its versions stay",
	"PUT /api/admin/restaurants/{rid}/subscription":                    "records a payment; its versions stay",
	"PUT /api/admin/restaurants/{rid}/subscription/trial-end":          "moves a test restaurant's trial; its versions stay",
	"POST /api/admin/restaurants/{rid}/menu-imports":                   "reads a printed menu into rows, not into the menu",
	"POST /api/admin/restaurants/{rid}/menu-imports/{mid}/retry":       "reads pages again",
	"POST /api/admin/restaurants/{rid}/menu-imports/{mid}/discard":     "discards the rows",
	"POST /api/admin/restaurants/{rid}/menu-imports/{mid}/rows":        "a row of the import",
	"PATCH /api/admin/restaurants/{rid}/menu-imports/{mid}/rows/{row}": "a row of the import",
	"POST /api/admin/restaurants/{rid}/menu-imports/{mid}/translate":   "drafts of the import's rows",
	"POST /api/restaurants/{rid}/menu-import-files":                    "an upload is not on the menu",
	"POST /api/restaurants/{rid}/menu-import-files/{aid}/complete":     "an upload is not on the menu",
	"POST /api/restaurants/{rid}/menu-imports":                         "reads a printed menu into rows, not into the menu",
	"POST /api/restaurants/{rid}/menu-imports/{mid}/retry":             "reads pages again",
	"POST /api/restaurants/{rid}/menu-imports/{mid}/discard":           "discards the rows",
	"POST /api/restaurants/{rid}/menu-imports/{mid}/rows":              "a row of the import",
	"PATCH /api/restaurants/{rid}/menu-imports/{mid}/rows/{row}":       "a row of the import",
	"POST /api/restaurants/{rid}/menu-imports/{mid}/translate":         "drafts of the import's rows",

	"POST /api/admin/restaurants":                          "a new restaurant has no menu",
	"PATCH /api/admin/restaurants/{rid}":                   "the kind and who looks after it",
	"POST /api/admin/restaurants/{rid}/slug":               "the address of the site; the menu is found by the restaurant",
	"POST /api/admin/restaurants/{rid}/owner-invitation":   "an invitation",
	"POST /api/admin/restaurants/{rid}/ownership-transfer": "who owns the restaurant",
	"POST /api/restaurants/{rid}/members":                  "people of the restaurant",
	"PATCH /api/restaurants/{rid}/members/{mid}":           "people of the restaurant",
	"DELETE /api/restaurants/{rid}/members/{mid}":          "people of the restaurant",
	"POST /api/admin/restaurants/{rid}/members":            "people of the restaurant",
	"PATCH /api/admin/restaurants/{rid}/members/{mid}":     "people of the restaurant",
	"DELETE /api/admin/restaurants/{rid}/members/{mid}":    "people of the restaurant",
	"PUT /api/restaurants/{rid}/counter-access/{mid}":      "people of the restaurant",
	"PUT /api/restaurants/{rid}/role-switches/{key}":       "what a role may do",
	"PUT /api/admin/restaurants/{rid}/role-switches/{key}": "what a role may do",
	"POST /api/admin/internal-users":                       "people of the team",
	"PUT /api/admin/internal-users/{id}/roles":             "people of the team",
	"POST /api/admin/internal-users/{id}/disable":          "people of the team",
	"POST /api/admin/users/{id}/totp-reset":                "a person's second factor",
}

// orderingRoutes are the routes of tables and orders: the public menu shows neither.
var orderingRoutes = []string{"/tables", "/ordering-settings", "/orders", "/waiter-calls", "/table-phones", "/kitchen"}

func TestEveryWriterPublishes(t *testing.T) {
	t.Parallel()
	table := cases()

	routes, err := httpserver.APIRoutes(httpserver.Deps{Config: config.Config{Env: config.EnvTest, Domain: testDomain}})
	if err != nil {
		t.Fatal(err)
	}
	all := routes.App.Rules()
	maps.Copy(all, routes.Admin.Rules())
	seen := map[string]bool{}
	for key := range all {
		method, path, _ := strings.Cut(key, " ")
		if method == http.MethodGet {
			continue
		}
		_, known := table[key]
		switch {
		case known, slices.Contains(firstPublications, key), strings.HasPrefix(path, "/api/auth/"), noChange[key] != "":
		case slices.ContainsFunc(orderingRoutes, func(r string) bool { return strings.Contains(path, "{rid}"+r) }):
		default:
			t.Errorf("%s: a new route needs a case in TestEveryWriterPublishes, or a reason why it changes no menu", key)
		}
		seen[key] = true
	}
	for _, key := range slices.Sorted(maps.Keys(table)) {
		if !seen[key] {
			t.Errorf("%s: no such route", key)
		}
	}

	for _, key := range slices.Sorted(maps.Keys(table)) {
		t.Run(key, func(t *testing.T) {
			w := newWriters(t)
			c := table[key](w)
			w.exec(`DELETE FROM river.river_job WHERE kind = 'publishing.render'`)
			w.expect(c.who, c.method, c.path, c.body, c.status, "")
			w.assertPublished(restA)
		})
	}
	for _, key := range firstPublications {
		t.Run(key, func(t *testing.T) {
			a := newAPIEnv(t)
			tiffin := a.category(restA, "Tiffin", 0)
			if strings.HasSuffix(key, "publications") {
				a.apiDish(a.owner, tiffin, "Idli")
				sum := a.preview(a.owner)["menu_sha256"]
				a.exec(`DELETE FROM river.river_job WHERE kind = 'publishing.render'`)
				a.expect(a.owner, http.MethodPost, app(restA, "/publications"), map[string]any{"menu_sha256": sum}, http.StatusAccepted, "")
			} else {
				a.apiDish(a.admin, tiffin, "Idli")
				sent := a.sendForApproval()
				a.exec(`DELETE FROM river.river_job WHERE kind = 'publishing.render'`)
				a.expect(a.owner, http.MethodPost, app(restA, "/onboarding-approvals/"+sent["id"].(string)+"/approve"),
					map[string]any{"menu_sha256": sent["menu_sha256"], "dietary": []any{}}, http.StatusNoContent, "")
			}
			a.assertPublished(restA)
		})
	}
}

// assertPublished is what every change of a live menu leaves: the newest
// version is what is approved, and one render waits.
func (a *apiEnv) assertPublished(rid uuid.UUID) {
	a.t.Helper()
	if d := a.drift(rid); len(d) != 0 {
		a.t.Errorf("the live menu differs: %v", d)
	}
	if jobs := a.renderJobs(rid); len(jobs) != 1 {
		a.t.Errorf("render jobs %v, want one", jobs)
	}
}

func TestRefusedChangeQueuesNothing(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	dish := w.newDish("Uttapam")
	item := w.item(dish)
	w.exec(`DELETE FROM river.river_job WHERE kind = 'publishing.render'`)
	versions := w.count(`SELECT count(*) FROM publications WHERE restaurant_id = $1`, restA)

	price := map[string]any{"price_mode": "listed", "prices": []map[string]any{{"id": item.Prices[0].ID, "amount_paise": 1000}},
		"version": item.Version + 3}
	w.expect(w.owner, http.MethodPut, app(restA, "/items/"+dish.String()+"/prices"), price, http.StatusConflict, "version_conflict")
	w.expect(w.owner, http.MethodPost, app(restA, "/categories"), map[string]any{"name": ""}, http.StatusUnprocessableEntity, "validation")
	team := *w.admin
	team.request = ""
	w.expect(&team, http.MethodPost, adm(restA, "/categories"), map[string]any{"name": "Soups"}, http.StatusConflict,
		"change_request_required")
	// A change that changes nothing queues nothing either.
	w.expect(w.owner, http.MethodPatch, app(restA, "/items/"+dish.String()+"/availability"),
		map[string]any{"availability": "available", "version": item.Version}, http.StatusOK, "")
	// So is a Save of the dish as it is.
	w.expect(w.owner, http.MethodPost, app(restA, "/items/"+dish.String()+"/revisions"), map[string]any{
		"draft_id": nil, "version": nil, "approved_id": item.Approved.RevisionID, "content": saveContent("Uttapam", nil),
	}, http.StatusOK, "")

	if jobs := w.renderJobs(restA); len(jobs) != 0 {
		t.Errorf("render jobs %v", jobs)
	}
	if n := w.count(`SELECT count(*) FROM publications WHERE restaurant_id = $1`, restA); n != versions {
		t.Errorf("%d versions, want %d", n, versions)
	}
}

// A team member hides a dish that must not be shown, at once, without a request
// (D-144), and diners stop seeing it.
func TestHideByTheTeamNeedsNoRequest(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	dish := w.newDish("Bisi Bele Bath")
	w.render(restA)
	if _, ok := w.dishes(restA)["Bisi Bele Bath"]; !ok {
		t.Fatalf("not shown: %v", w.dishes(restA))
	}
	w.exec(`DELETE FROM river.river_job WHERE kind = 'publishing.render'`)

	team := *w.admin
	team.request = ""
	w.expect(&team, http.MethodPut, adm(restA, "/items/"+dish.String()+"/visibility"),
		map[string]any{"visibility": "hidden", "version": w.item(dish).Version}, http.StatusOK, "")
	w.assertPublished(restA)
	w.render(restA)
	if _, ok := w.dishes(restA)["Bisi Bele Bath"]; ok {
		t.Error("still shown after the hide")
	}
}

// The menu read says where the live menu stands, in the words of
// /publications/current.
func TestMenuReadSaysWhereTheLiveMenuStands(t *testing.T) {
	t.Parallel()
	a := newAPIEnv(t)
	a.apiDish(a.owner, a.category(restA, "Tiffin", 0), "Idli")
	check := func(want string) {
		t.Helper()
		menu := a.expect(a.owner, http.MethodGet, app(restA, "/menu"), nil, http.StatusOK, "")
		if got, current := menu["live_state"], a.current(a.owner)["state"]; got != want || current != want {
			t.Errorf("menu %v, publications %v, want %s", got, current, want)
		}
	}
	check("not_published")
	a.publishNow(a.owner)
	check("going_live")
	a.render(restA)
	check("live")
	a.exec(`UPDATE restaurants SET status = 'paused' WHERE id = $1`, restA)
	check("paused")
}

// The menu a restaurant looks at before adding its upload is the one its diners
// get (D-116, D-117).
func TestUploadPreviewIsWhatGoesLive(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	imp := w.importReady("Snacks", "Bonda")
	w.exec(`UPDATE menu_imports SET side = 'restaurant' WHERE id = $1`, imp)
	w.exec(`UPDATE menu_import_rows SET dietary =
		'{"dietary_class":"veg","jain_friendly":true,"vegan":false,"allergen_state":"contains","allergen_codes":["milk"]}'
		WHERE import_id = $1 AND kind = 'item'`, imp)
	url := app(restA, "/menu-imports/"+imp.String())
	got := w.expect(w.owner, http.MethodGet, url+"/preview", nil, http.StatusOK, "")
	w.expect(w.owner, http.MethodPost, url+"/apply",
		map[string]any{"seen_sha256": got["seen_sha256"], "dietary_confirmed": true}, http.StatusOK, "")
	w.render(restA)

	var shown struct {
		Categories []struct {
			Names  map[string]string `json:"names"`
			Dishes []liveDish        `json:"dishes"`
		} `json:"categories"`
	}
	b, err := json.Marshal(got["menu"])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &shown); err != nil {
		t.Fatal(err)
	}
	live := w.dishes(restA)
	seen := 0
	for _, c := range shown.Categories {
		for _, d := range c.Dishes {
			seen++
			l, ok := live[d.Names["en"]]
			if !ok {
				t.Errorf("%s was shown and is not live", d.Names["en"])
				continue
			}
			want, _ := json.Marshal([]any{d.Prices, d.DietaryClass, d.Jain, d.Allergens, d.Codes})
			have, _ := json.Marshal([]any{l.Prices, l.DietaryClass, l.Jain, l.Allergens, l.Codes})
			if string(want) != string(have) {
				t.Errorf("%s: shown %s, live %s", d.Names["en"], want, have)
			}
		}
	}
	if seen != len(live) || seen < 2 {
		t.Errorf("%d shown, %d live", seen, len(live))
	}
	if b := live["Bonda"]; b.DietaryClass == nil || *b.DietaryClass != "veg" || !b.Jain || b.Allergens != "contains" {
		t.Errorf("Bonda is live as %+v", b)
	}
}
