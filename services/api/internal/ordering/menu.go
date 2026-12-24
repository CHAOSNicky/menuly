package ordering

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/plaintext"
)

// The limits of one order.
const (
	// MaxLines is the most lines one order has, and the most of one dish.
	MaxLines      = 50
	maxNoteChars  = 200
	maxTypedPaise = 100_000_000 // ₹10,00,000
)

// MenuOptions says who reads the menu and at what time offers are judged.
type MenuOptions struct {
	Staff bool // staff also order dishes whose price is on request
	Now   time.Time
}

// Names is a text by language; English is always there.
type Names map[string]string

// MenuView is the menu to order from: approved dishes only.
type MenuView struct {
	TaxDisplay      string             `json:"tax_display"`
	Categories      []MenuViewCategory `json:"categories"`
	CookingRequests []Choice           `json:"cooking_requests"`
}

// MenuViewCategory is a category with at least one dish to show.
type MenuViewCategory struct {
	ID     uuid.UUID  `json:"id"`
	Names  Names      `json:"names"`
	Dishes []MenuDish `json:"dishes"`
}

// MenuDish is one dish to order.
type MenuDish struct {
	ID           uuid.UUID   `json:"id"`
	Names        Names       `json:"names"`
	DietaryClass string      `json:"dietary_class,omitempty"`
	IsAvailable  bool        `json:"is_available"`
	IsOnRequest  bool        `json:"is_on_request"`
	Prices       []MenuPrice `json:"prices"`
}

// MenuPrice is one price of a dish; OfferPaise is set while an offer runs.
type MenuPrice struct {
	ID          uuid.UUID `json:"id"`
	Label       Names     `json:"label,omitempty"`
	AmountPaise int64     `json:"amount_paise"`
	OfferPaise  int64     `json:"offer_paise,omitempty"`
}

// Choice is one ready-made cooking request.
type Choice struct {
	Code  string `json:"code"`
	Names Names  `json:"names"`
}

// LineInput is one line as a phone or a waiter sends it. It carries no price:
// the server reads it, except TypedPaise for a dish whose price is on request.
type LineInput struct {
	ItemID       uuid.UUID
	PriceEntryID uuid.UUID // zero for a price on request
	Quantity     int
	Takeaway     bool
	RequestCodes []string
	Note         string
	TypedPaise   int64
}

// LineName is a dish's name and price label in one language, as the order
// keeps them.
type LineName struct {
	Name  string `json:"name"`
	Label string `json:"label,omitempty"`
}

// PricedLine is a line as the order stores it.
type PricedLine struct {
	ItemID       uuid.UUID
	PriceEntryID uuid.NullUUID
	NameEN       string
	PriceLabel   string // in English; empty for none
	Names        map[string]LineName
	UnitPaise    int64
	Quantity     int
	Takeaway     bool
	RequestCodes []string
	Note         string
}

// book is the loaded menu that views and prices are read from.
type book struct {
	view   MenuView
	dishes map[uuid.UUID]*MenuDish
	// staffOnly are the dishes with a price on request, hidden from guests.
	staffOnly map[uuid.UUID]bool
	words     map[string]bool // the cooking request codes
}

func loadMenu(ctx context.Context, tx pgx.Tx, rid uuid.UUID, o MenuOptions) (*book, error) {
	q := store.New(tx)
	restaurant, err := q.MenuRestaurant(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("load the restaurant's menu settings: %w", err)
	}
	dishes, err := q.MenuDishes(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("load the dishes: %w", err)
	}
	prices, err := q.MenuPrices(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("load the prices: %w", err)
	}
	translated, err := q.MenuTranslations(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("load the translations: %w", err)
	}
	words, err := q.MenuWords(ctx)
	if err != nil {
		return nil, fmt.Errorf("load the words: %w", err)
	}

	enabled := func(locale string) bool { return slices.Contains(restaurant.EnabledLocales, locale) }
	// names[subject type][subject][locale]
	names := map[string]map[string]Names{}
	add := func(kind, subject, locale, text string) {
		if !enabled(locale) {
			return
		}
		if names[kind] == nil {
			names[kind] = map[string]Names{}
		}
		if names[kind][subject] == nil {
			names[kind][subject] = Names{}
		}
		names[kind][subject][locale] = text
	}
	for _, t := range translated {
		subject := t.LabelText.String
		switch t.SubjectType {
		case "item":
			subject = t.ItemID.UUID.String()
		case "category_name":
			subject = t.CategoryID.UUID.String()
		}
		add(t.SubjectType, subject, t.Locale, t.Name.String)
	}
	withEnglish := func(kind, subject, english string) Names {
		out := Names{"en": english}
		for locale, text := range names[kind][subject] {
			out[locale] = text
		}
		return out
	}

	b := &book{dishes: map[uuid.UUID]*MenuDish{}, staffOnly: map[uuid.UUID]bool{}, words: map[string]bool{},
		view: MenuView{TaxDisplay: restaurant.TaxDisplay, Categories: []MenuViewCategory{}, CookingRequests: []Choice{}}}
	for _, w := range words {
		add("word", w.Kind+"/"+w.Code, w.Locale, w.Label)
	}
	codes, requests := cookingRequests(words)
	for _, c := range codes {
		b.words[c] = true
		b.view.CookingRequests = append(b.view.CookingRequests, Choice{Code: c, Names: requests[c]})
	}

	byDish := map[uuid.UUID][]store.MenuPricesRow{}
	for _, p := range prices {
		byDish[p.ItemID] = append(byDish[p.ItemID], p)
	}
	for _, d := range dishes {
		available := d.Availability == "available"
		display := restaurant.UnavailableDefault
		if d.UnavailableDisplay.Valid {
			display = d.UnavailableDisplay.String
		}
		onRequest := d.PriceMode == "on_request"
		if !available && display == "hide" {
			continue
		}
		if onRequest && !o.Staff {
			b.staffOnly[d.ItemID] = true
			continue
		}
		dish := MenuDish{ID: d.ItemID, Names: withEnglish("item", d.ItemID.String(), d.NameEn), DietaryClass: d.DietaryClass,
			IsAvailable: available, IsOnRequest: onRequest, Prices: []MenuPrice{}}
		offering := within(o.Now, d.OfferValidFrom, d.OfferValidTo)
		for _, p := range byDish[d.ItemID] {
			price := MenuPrice{ID: p.ID, AmountPaise: p.AmountPaise}
			switch {
			case p.LabelCode.Valid:
				price.Label = names["word"]["price_label/"+p.LabelCode.String]
			case p.LabelCustom.Valid:
				price.Label = withEnglish("price_label_custom", p.LabelCustom.String, p.LabelCustom.String)
			}
			// An offer that is no longer below the price is none (D-20).
			if offering && p.OfferAmountPaise.Valid && p.OfferAmountPaise.Int64 < p.AmountPaise {
				price.OfferPaise = p.OfferAmountPaise.Int64
			}
			dish.Prices = append(dish.Prices, price)
		}
		last := len(b.view.Categories) - 1
		if last < 0 || b.view.Categories[last].ID != d.CategoryID {
			b.view.Categories = append(b.view.Categories, MenuViewCategory{
				ID: d.CategoryID, Names: withEnglish("category_name", d.CategoryID.String(), d.CategoryName), Dishes: []MenuDish{}})
			last++
		}
		b.view.Categories[last].Dishes = append(b.view.Categories[last].Dishes, dish)
		b.dishes[dish.ID] = &dish
	}
	return b, nil
}

// within reports whether now is inside the offer's optional window; the end
// itself is outside.
func within(now time.Time, from, to pgtype.Timestamptz) bool {
	return (!from.Valid || !now.Before(from.Time)) && (!to.Valid || now.Before(to.Time))
}

// Menu is the menu to order from.
func Menu(ctx context.Context, tx pgx.Tx, rid uuid.UUID, o MenuOptions) (MenuView, error) {
	b, err := loadMenu(ctx, tx, rid, o)
	if err != nil {
		return MenuView{}, err
	}
	return b.view, nil
}

// PriceLines checks the lines of one order and reads their names and prices.
// It is the only way a price reaches an order. Every dish that cannot be
// ordered now is named in one item_unavailable answer.
func PriceLines(ctx context.Context, tx pgx.Tx, rid uuid.UUID, lines []LineInput, o MenuOptions) ([]PricedLine, error) {
	if len(lines) == 0 || len(lines) > MaxLines {
		return nil, invalidLine("lines", "lines_invalid")
	}
	b, err := loadMenu(ctx, tx, rid, o)
	if err != nil {
		return nil, err
	}
	out := make([]PricedLine, 0, len(lines))
	unavailable := map[string]string{}
	pieces := map[uuid.UUID]int{}
	for _, in := range lines {
		line, err := b.check(in)
		if err != nil {
			return nil, err
		}
		// At most fifty of one dish in an order, over all its lines (D-182).
		if pieces[in.ItemID] += in.Quantity; pieces[in.ItemID] > MaxLines {
			return nil, invalidLine("quantity", "quantity_invalid")
		}
		dish := b.dishes[in.ItemID]
		if dish == nil || !dish.IsAvailable {
			// A guest is told why a price on request cannot be ordered.
			if b.staffOnly[in.ItemID] {
				return nil, apperr.Invalid("price_on_request", map[string]string{in.ItemID.String(): "price_on_request"})
			}
			unavailable[in.ItemID.String()] = "item_unavailable"
			continue
		}
		line.NameEN = dish.Names["en"]
		line.Names = map[string]LineName{}
		for locale, name := range dish.Names {
			line.Names[locale] = LineName{Name: name}
		}
		switch {
		case dish.IsOnRequest:
			if in.PriceEntryID != uuid.Nil {
				return nil, invalidLine("price_entry_id", "price_entry_invalid")
			}
			if in.TypedPaise == 0 {
				return nil, apperr.Invalid("price_required", map[string]string{"typed_paise": "price_required"})
			}
			if in.TypedPaise < 0 || in.TypedPaise > maxTypedPaise {
				return nil, apperr.Invalid("price_invalid", map[string]string{"typed_paise": "price_invalid"})
			}
			line.UnitPaise = in.TypedPaise
		case in.TypedPaise != 0:
			return nil, apperr.Invalid("price_not_allowed", map[string]string{"typed_paise": "price_not_allowed"})
		default:
			i := slices.IndexFunc(dish.Prices, func(p MenuPrice) bool { return p.ID == in.PriceEntryID })
			if i < 0 {
				unavailable[in.ItemID.String()] = "item_unavailable"
				continue
			}
			price := dish.Prices[i]
			line.PriceEntryID = uuid.NullUUID{UUID: price.ID, Valid: true}
			line.PriceLabel = price.Label["en"]
			line.UnitPaise = price.AmountPaise
			if price.OfferPaise > 0 {
				line.UnitPaise = price.OfferPaise
			}
			for locale, label := range price.Label {
				if n, ok := line.Names[locale]; ok {
					n.Label = label
					line.Names[locale] = n
				} else {
					line.Names[locale] = LineName{Name: line.NameEN, Label: label}
				}
			}
		}
		out = append(out, line)
	}
	if len(unavailable) > 0 {
		return nil, apperr.Invalid("item_unavailable", unavailable)
	}
	return out, nil
}

func invalidLine(field, code string) error {
	return apperr.Invalid("validation", map[string]string{field: code})
}

// check validates what does not depend on the dish.
func (b *book) check(in LineInput) (PricedLine, error) {
	if in.Quantity < 1 || in.Quantity > MaxLines {
		return PricedLine{}, invalidLine("quantity", "quantity_invalid")
	}
	note := strings.TrimSpace(in.Note)
	if note != "" && !plaintext.Valid(note, maxNoteChars) {
		return PricedLine{}, invalidLine("note", "note_invalid")
	}
	codes := slices.Clone(in.RequestCodes)
	slices.Sort(codes)
	if len(slices.Compact(codes)) != len(in.RequestCodes) {
		return PricedLine{}, invalidLine("request_codes", "request_codes_invalid")
	}
	for _, c := range codes {
		if !b.words[c] {
			return PricedLine{}, invalidLine("request_codes", "request_codes_invalid")
		}
	}
	return PricedLine{ItemID: in.ItemID, Quantity: in.Quantity, Takeaway: in.Takeaway, RequestCodes: in.RequestCodes, Note: note}, nil
}

// cookingRequests are the platform's cooking requests in order, each in every
// language that is approved: unlike the menu's own words, not held to the
// menu's languages (D-125).
func cookingRequests(words []store.MenuWordsRow) (codes []string, names map[string]Names) {
	names = map[string]Names{}
	for _, w := range words {
		if w.Kind != "cooking_request" {
			continue
		}
		if names[w.Code] == nil {
			codes, names[w.Code] = append(codes, w.Code), Names{}
		}
		names[w.Code][w.Locale] = w.Label
	}
	return codes, names
}

// requestWords are the cooking requests' words by code: what a screen shows
// next to a dish.
func requestWords(ctx context.Context, tx pgx.Tx) (map[string]Names, error) {
	words, err := store.New(tx).MenuWords(ctx)
	if err != nil {
		return nil, fmt.Errorf("load the words: %w", err)
	}
	_, names := cookingRequests(words)
	return names, nil
}

// StaffMenu is what staff need to take an order: every dish, the tables, and
// whether a free table may be opened.
type StaffMenu struct {
	Menu         MenuView     `json:"menu"`
	Tables       []StaffTable `json:"tables"`
	IsOrderingOn bool         `json:"is_ordering_on"`
}

// StaffTable is a table to take an order for.
type StaffTable struct {
	ID    uuid.UUID `json:"id"`
	Label string    `json:"label"`
}

// StaffMenu reads the menu to order from, for staff.
func (s *Service) StaffMenu(ctx context.Context, scope db.Scope) (StaffMenu, error) {
	out := StaffMenu{Tables: []StaffTable{}}
	err := s.inRestaurant(ctx, scope, func(tx pgx.Tx, q *store.Queries) error {
		var err error
		if out.Menu, err = Menu(ctx, tx, scope.RestaurantID, MenuOptions{Staff: true, Now: s.now()}); err != nil {
			return err
		}
		tables, err := q.ListTables(ctx, scope.RestaurantID)
		if err != nil {
			return fmt.Errorf("list the tables: %w", err)
		}
		for _, t := range tables {
			out.Tables = append(out.Tables, StaffTable{ID: t.ID, Label: t.Label})
		}
		settings, err := LoadSettings(ctx, tx, scope.RestaurantID)
		out.IsOrderingOn = settings.On
		return err
	})
	return out, err
}
