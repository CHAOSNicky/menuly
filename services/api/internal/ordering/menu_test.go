package ordering_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/ordering"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// dishSpec describes a seeded dish; the zero value is an approved, visible,
// available dish with one price of 100 paise.
type dishSpec struct {
	name        string
	category    uuid.UUID // zero: the restaurant's "Mains"
	draftOnly   bool
	hidden      bool
	archived    bool
	soldOut     string // "" | hide | show_as_unavailable
	onRequest   bool
	labelCode   string
	labelCustom string
	diet        string // "" | veg | egg | non_veg
	unconfirmed bool   // nobody confirmed the diet
	amount      int64
	offer       int64
	from, to    *time.Time
}

type seededDish struct{ item, entry uuid.UUID }

func (e *env) category(rest uuid.UUID, name, visibility string) uuid.UUID {
	e.t.Helper()
	ctx := context.Background()
	var menu uuid.UUID
	if err := e.d.Admin.QueryRow(ctx, `SELECT id FROM menus WHERE restaurant_id = $1`, rest).Scan(&menu); err != nil {
		menu = uuid.New()
		e.exec(`INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, menu, rest)
	}
	id := uuid.New()
	e.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order, visibility)
		VALUES ($1, $2, $3, $4, (SELECT count(*) FROM menu_categories WHERE restaurant_id = $2), $5)`, id, rest, menu, name, visibility)
	return id
}

func (e *env) dish(rest uuid.UUID, d dishSpec) seededDish {
	e.t.Helper()
	ctx := context.Background()
	if d.category == uuid.Nil {
		if err := e.d.Admin.QueryRow(ctx, `SELECT id FROM menu_categories WHERE restaurant_id = $1 AND name_en = 'Mains'`, rest).Scan(&d.category); err != nil {
			d.category = e.category(rest, "Mains", "visible")
		}
	}
	if d.amount == 0 {
		d.amount = 100
	}
	user := e.user("restaurant")
	out := seededDish{item: uuid.New(), entry: uuid.New()}
	rev := uuid.New()
	tx, err := e.d.Admin.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	run := func(sql string, args ...any) {
		e.t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			e.t.Fatalf("%s: %v", sql, err)
		}
	}
	mode, availability, visibility := "listed", "available", "visible"
	if d.onRequest {
		mode = "on_request"
	}
	var unavailable any
	if d.soldOut != "" {
		availability, unavailable = "unavailable", d.soldOut
	}
	if d.hidden {
		visibility = "hidden"
	}
	run(`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode, availability, unavailable_display, visibility, archived_at)
		VALUES ($1, $2, $3, (SELECT count(*) FROM menu_items WHERE restaurant_id = $2), $4, $5, $6, $7, CASE WHEN $8 THEN now() END)`,
		out.item, rest, d.category, mode, availability, unavailable, visibility, d.archived)
	if !d.onRequest {
		run(`INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, label_code, label_custom, amount_paise, sort_order)
			VALUES ($1, $2, $3, nullif($4, ''), nullif($5, ''), $6, 0)`, out.entry, rest, out.item, d.labelCode, d.labelCustom, d.amount)
	}
	sum := sha256.Sum256([]byte(d.name + out.item.String()))
	run(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by, offer_valid_from, offer_valid_to, dietary_class)
		VALUES ($1, $2, $3, 1, $4, $5, $6, $7, $8, nullif($9, ''))`, rev, rest, out.item, d.name, sum[:], user, d.from, d.to, d.diet)
	if d.diet != "" && !d.unconfirmed {
		run(`UPDATE menu_item_revisions SET dietary_confirmed_by = $2, dietary_confirmed_at = now(), dietary_confirmed_via = 'app'
			WHERE id = $1`, rev, user)
	}
	if d.offer > 0 {
		run(`INSERT INTO menu_item_revision_offers (restaurant_id, revision_id, price_entry_id, offer_amount_paise) VALUES ($1, $2, $3, $4)`,
			rest, rev, out.entry, d.offer)
	}
	if !d.draftOnly {
		run(`UPDATE menu_item_revisions SET state = 'approved' WHERE id = $1`, rev)
		run(`UPDATE menu_items SET approved_revision_id = $2 WHERE id = $1`, out.item, rev)
	}
	if err := tx.Commit(ctx); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// dinerMenu reads the menu a guest sees at a table: dish name to dish.
func (e *env) dinerMenu(code string) (map[string]map[string]any, map[string]any) {
	e.t.Helper()
	rec := e.diner("alpha", "", http.MethodGet, "/api/public/tables/"+code, nil)
	expect(e.t, "menu", rec, http.StatusOK, "")
	got := decode(e.t, rec)
	menu := got["menu"].(map[string]any)
	out := map[string]map[string]any{}
	for _, c := range menu["categories"].([]any) {
		for _, d := range c.(map[string]any)["dishes"].([]any) {
			dish := d.(map[string]any)
			out[dish["names"].(map[string]any)["en"].(string)] = dish
		}
	}
	return out, menu
}

// price prices lines at now, as a diner or as staff.
func (e *env) price(staff bool, now time.Time, lines ...ordering.LineInput) ([]ordering.PricedLine, error) {
	e.t.Helper()
	ctx := context.Background()
	var out []ordering.PricedLine
	err := db.InDinerTx(ctx, e.d.Pools.Tenant, restA, func(tx pgx.Tx) error {
		var err error
		out, err = ordering.PriceLines(ctx, tx, restA, lines, ordering.MenuOptions{Staff: staff, Now: now})
		return err
	})
	return out, err
}

func oneOf(d seededDish) ordering.LineInput {
	return ordering.LineInput{ItemID: d.item, PriceEntryID: d.entry, Quantity: 1}
}

func errCode(err error) (string, map[string]string) {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code, ae.Fields
	}
	if err != nil {
		return err.Error(), nil
	}
	return "", nil
}

func TestMenuShowsOnlyApproved(t *testing.T) {
	e := newEnv(t)
	_, code := e.table(restA, "Table 4")
	ok := e.dish(restA, dishSpec{name: "Idli"})
	shown := e.dish(restA, dishSpec{name: "Sold out shown", soldOut: "show_as_unavailable"})
	absent := map[string]seededDish{
		"Draft":    e.dish(restA, dishSpec{name: "Draft", draftOnly: true}),
		"Hidden":   e.dish(restA, dishSpec{name: "Hidden", hidden: true}),
		"Gone":     e.dish(restA, dishSpec{name: "Gone", archived: true}),
		"Sold out": e.dish(restA, dishSpec{name: "Sold out", soldOut: "hide"}),
		"Secret":   e.dish(restA, dishSpec{name: "Secret", category: e.category(restA, "Secret menu", "hidden")}),
	}
	e.dish(restB, dishSpec{name: "Another restaurant's"})

	dishes, _ := e.dinerMenu(code)
	var names []string
	for n := range dishes {
		names = append(names, n)
	}
	sort.Strings(names)
	if got := strings.Join(names, ", "); got != "Idli, Sold out shown" {
		t.Fatalf("menu holds %s", got)
	}
	if dishes["Idli"]["is_available"] != true || dishes["Sold out shown"]["is_available"] != false {
		t.Fatalf("availability: %v", dishes)
	}

	now := time.Now()
	if _, err := e.price(false, now, oneOf(ok)); err != nil {
		t.Fatalf("an orderable dish: %v", err)
	}
	absent["Sold out shown"] = shown
	absent["unknown"] = seededDish{item: uuid.New(), entry: uuid.New()}
	for name, d := range absent {
		_, err := e.price(false, now, oneOf(ok), oneOf(d))
		got, fields := errCode(err)
		if got != "item_unavailable" || fields[d.item.String()] != "item_unavailable" || len(fields) != 1 {
			t.Errorf("%s: %s %v", name, got, fields)
		}
	}
	// Another dish's price entry is not a price of this one.
	_, err := e.price(false, now, ordering.LineInput{ItemID: ok.item, PriceEntryID: shown.entry, Quantity: 1})
	if got, _ := errCode(err); got != "item_unavailable" {
		t.Errorf("another dish's price: %s", got)
	}
}

func TestOfferOnlyWhileValid(t *testing.T) {
	e := newEnv(t)
	from := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	to := from.Add(2 * time.Hour)
	d := e.dish(restA, dishSpec{name: "Idli", amount: 100, offer: 80, from: &from, to: &to})
	for name, c := range map[string]struct {
		at   time.Time
		want int64
	}{
		"one second before": {from.Add(-time.Second), 100},
		"at the start":      {from, 80},
		"inside":            {from.Add(time.Hour), 80},
		"at the end":        {to, 100},
	} {
		got, err := e.price(false, c.at, oneOf(d))
		if err != nil || got[0].UnitPaise != c.want {
			t.Errorf("%s: %v %v, want %d", name, got, err, c.want)
		}
	}
	// The price was lowered below the offer since it was approved.
	e.exec(`UPDATE menu_item_price_entries SET amount_paise = 70 WHERE id = $1`, d.entry)
	got, err := e.price(false, from.Add(time.Hour), oneOf(d))
	if err != nil || got[0].UnitPaise != 70 {
		t.Errorf("an offer no longer below the price: %v %v", got, err)
	}
}

func TestOnRequestOnlyForStaff(t *testing.T) {
	e := newEnv(t)
	_, code := e.table(restA, "Table 4")
	d := e.dish(restA, dishSpec{name: "Fish", onRequest: true})
	if dishes, _ := e.dinerMenu(code); len(dishes) != 0 {
		t.Fatalf("a price on request on a guest's menu: %v", dishes)
	}
	line := func(typed int64) ordering.LineInput {
		return ordering.LineInput{ItemID: d.item, Quantity: 2, TypedPaise: typed}
	}
	now := time.Now()
	_, err := e.price(false, now, line(100))
	if got, _ := errCode(err); got != "price_on_request" {
		t.Errorf("a guest: %s", got)
	}
	for typed, want := range map[int64]string{0: "price_required", -1: "price_invalid", 100_000_001: "price_invalid", 1: "", 100_000_000: ""} {
		got, err := e.price(true, now, line(typed))
		if c, _ := errCode(err); c != want {
			t.Errorf("staff types %d: %q, want %q", typed, c, want)
			continue
		}
		if want == "" && (got[0].UnitPaise != typed || got[0].PriceEntryID.Valid) {
			t.Errorf("staff types %d: %+v", typed, got[0])
		}
	}
}

func TestTypedPriceRefusedForListedDish(t *testing.T) {
	e := newEnv(t)
	d := e.dish(restA, dishSpec{name: "Idli"})
	line := oneOf(d)
	line.TypedPaise = 1
	for _, staff := range []bool{false, true} {
		_, err := e.price(staff, time.Now(), line)
		if got, _ := errCode(err); got != "price_not_allowed" {
			t.Errorf("staff %v: %s", staff, got)
		}
	}
}

func TestLineLimits(t *testing.T) {
	e := newEnv(t)
	d := e.dish(restA, dishSpec{name: "Idli"})
	for name, change := range map[string]func(*ordering.LineInput){
		"none":            func(l *ordering.LineInput) { l.Quantity = 0 },
		"51 of one dish":  func(l *ordering.LineInput) { l.Quantity = 51 },
		"a long note":     func(l *ordering.LineInput) { l.Note = strings.Repeat("a", 201) },
		"an unknown word": func(l *ordering.LineInput) { l.RequestCodes = []string{"no_such"} },
		"a word twice":    func(l *ordering.LineInput) { l.RequestCodes = []string{"less_spicy", "less_spicy"} },
	} {
		line := oneOf(d)
		change(&line)
		_, err := e.price(false, time.Now(), line)
		if got, _ := errCode(err); got != "validation" {
			t.Errorf("%s: %q", name, got)
		}
	}
	if _, err := e.price(false, time.Now()); err == nil {
		t.Error("an order without a line")
	}
	many := make([]ordering.LineInput, 51)
	for i := range many {
		many[i] = oneOf(d)
	}
	if _, err := e.price(false, time.Now(), many...); err == nil {
		t.Error("51 lines")
	}
}

func TestUnapprovedWordShowsEnglish(t *testing.T) {
	e := newEnv(t)
	e.exec(`UPDATE restaurants SET enabled_locales = '{en,kn}' WHERE id = $1`, restA)
	_, code := e.table(restA, "Table 4")
	e.dish(restA, dishSpec{name: "Idli", labelCode: "half"})
	words := func() (label, request map[string]any) {
		dishes, menu := e.dinerMenu(code)
		label = dishes["Idli"]["prices"].([]any)[0].(map[string]any)["label"].(map[string]any)
		for _, c := range menu["cooking_requests"].([]any) {
			choice := c.(map[string]any)
			if choice["code"] == "less_spicy" {
				request = choice["names"].(map[string]any)
			}
		}
		return label, request
	}
	label, request := words()
	if label["en"] != "Half" || label["kn"] != nil || request["en"] != "Less spicy" || request["kn"] != nil {
		t.Fatalf("an unapproved word: %v %v", label, request)
	}
	e.exec(`UPDATE vocab_labels SET reviewed_at = now() WHERE locale = 'kn' AND code IN ('half', 'less_spicy')`)
	label, request = words()
	if label["kn"] == nil || request["kn"] == nil {
		t.Fatalf("an approved word: %v %v", label, request)
	}
}

// Diet details are public only when the restaurant confirmed them (D-117).
func TestMenuShowsOnlyConfirmedDiet(t *testing.T) {
	e := newEnv(t)
	_, code := e.table(restA, "Table 4")
	e.dish(restA, dishSpec{name: "Idli", diet: "veg"})
	e.dish(restA, dishSpec{name: "Vada", diet: "veg", unconfirmed: true})
	dishes, _ := e.dinerMenu(code)
	if dishes["Idli"]["dietary_class"] != "veg" || dishes["Vada"]["dietary_class"] != nil {
		t.Fatalf("%v", dishes)
	}
}

// The ready-made cooking requests are platform words: they come in every
// language, whichever languages the menu is in (D-125).
func TestCookingRequestsInEveryLanguage(t *testing.T) {
	e := newEnv(t)
	e.exec(`UPDATE restaurants SET enabled_locales = '{en}' WHERE id = $1`, restA)
	e.exec(`UPDATE vocab_labels SET reviewed_at = now() WHERE code IN ('less_spicy', 'half')`)
	_, code := e.table(restA, "Table 4")
	e.dish(restA, dishSpec{name: "Idli", labelCode: "half"})
	dishes, menu := e.dinerMenu(code)
	label := dishes["Idli"]["prices"].([]any)[0].(map[string]any)["label"].(map[string]any)
	if label["kn"] != nil {
		t.Fatalf("a price label follows the menu's languages: %v", label)
	}
	for _, c := range menu["cooking_requests"].([]any) {
		choice := c.(map[string]any)
		if choice["code"] != "less_spicy" {
			continue
		}
		names := choice["names"].(map[string]any)
		for _, locale := range []string{"en", "kn", "hi", "ta"} {
			if names[locale] == nil {
				t.Fatalf("no %s: %v", locale, names)
			}
		}
		return
	}
	t.Fatalf("no choice: %v", menu["cooking_requests"])
}

func TestNamesInFourLanguagesAreCopied(t *testing.T) {
	e := newEnv(t)
	e.exec(`UPDATE restaurants SET enabled_locales = '{en,kn,hi,ta}' WHERE id = $1`, restA)
	d := e.dish(restA, dishSpec{name: "Idli", labelCustom: "Two pieces"})
	user := e.user("restaurant")
	var rev uuid.UUID
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT approved_revision_id FROM menu_items WHERE id = $1`, d.item).Scan(&rev); err != nil {
		t.Fatal(err)
	}
	translate := func(locale, subject, name, state string) {
		sum := sha256.Sum256([]byte(locale + subject + name))
		var item, source, label any
		if subject == "item" {
			item, source = d.item, rev
		} else {
			label = "Two pieces"
		}
		e.exec(`INSERT INTO translations (id, restaurant_id, locale, subject_type, item_id, label_text, source_revision_id, source_sha256, content_sha256, name, origin, state, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8, $9, 'human', $10, $11)`,
			uuid.New(), restA, locale, subject, item, label, source, sum[:], name, state, user)
	}
	translate("kn", "item", "ಇಡ್ಲಿ", "approved")
	translate("hi", "item", "इडली", "approved")
	translate("ta", "item", "இட்லி", "draft")
	translate("kn", "price_label_custom", "ಎರಡು", "approved")

	got, err := e.price(false, time.Now(), oneOf(d))
	if err != nil {
		t.Fatal(err)
	}
	names := got[0].Names
	if got[0].NameEN != "Idli" || got[0].PriceLabel != "Two pieces" {
		t.Fatalf("%+v", got[0])
	}
	for locale, want := range map[string]ordering.LineName{
		"en": {Name: "Idli", Label: "Two pieces"}, "kn": {Name: "ಇಡ್ಲಿ", Label: "ಎರಡು"}, "hi": {Name: "इडली"},
	} {
		if names[locale] != want {
			t.Errorf("%s: %+v, want %+v", locale, names[locale], want)
		}
	}
	if _, ok := names["ta"]; ok {
		t.Errorf("a draft translation was copied: %+v", names["ta"])
	}
}
