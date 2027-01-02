package menuimport

// A person checks what was read: corrects, adds, accepts or rejects one row at
// a time (D-145). An accepted row follows the rules of the menu, and every
// text of it has been seen.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/menuimport/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/platform/plaintext"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

const (
	fieldName        = "name"
	fieldDescription = "description"
	fieldPriceLabel  = "price_label"

	originHuman = "human"
	originDraft = "ai_draft"

	reviewPending  = "pending"
	reviewAccepted = "accepted"
	reviewRejected = "rejected"

	// maxEditText bounds a typed text; accepting a row applies the menu's limits.
	maxEditText  = 1000
	maxEditTexts = 40
)

var (
	errRowNotFound = apperr.New(apperr.NotFound, "not_found", "No such row.")
	errStaleRow    = apperr.New(apperr.Conflict, "version_conflict", "This row changed since you opened it.")
)

func badField(field, code string) error {
	return apperr.Invalid("validation", map[string]string{field: code})
}

// TextEdit sets one text of a row; an empty text removes it.
type TextEdit struct {
	Field    string `json:"field"`
	Position int    `json:"position"`
	Locale   string `json:"locale"`
	Text     string `json:"text"`
}

// RowEdit is a person's change to a row. Absent fields stay as they are.
type RowEdit struct {
	Version       int        `json:"version"`
	Texts         []TextEdit `json:"texts"`
	PriceMode     *string    `json:"price_mode"`
	Prices        *[]Price   `json:"prices"`
	CategoryRowID *uuid.UUID `json:"category_row_id"`
	ReviewState   *string    `json:"review_state"`
	// Dietary is typed on the restaurant's own upload; all empty removes it.
	Dietary *Dietary `json:"dietary"`
}

// NewRow is a section or dish the reader missed.
type NewRow struct {
	Kind          string     `json:"kind"`
	CategoryRowID *uuid.UUID `json:"category_row_id"`
	Texts         []TextEdit `json:"texts"`
	PriceMode     *string    `json:"price_mode"`
	Prices        *[]Price   `json:"prices"`
}

type textKey struct {
	field    string
	position int
	locale   string
}

func (t Text) key() textKey { return textKey{t.Field, t.Position, t.Locale} }

func rowByID(rows []Row, id uuid.UUID) *Row {
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i]
		}
	}
	return nil
}

// open returns the import and its rows, locked against the jobs, or the
// error of a closed one.
func openImport(ctx context.Context, q *store.Queries, rid, id uuid.UUID, side pgtype.Text) (store.ImportForUpdateRow, []Row, error) {
	imp, err := forUpdate(ctx, q, rid, id, side)
	if err != nil {
		return imp, nil, err
	}
	if imp.State == stateApplied || imp.State == stateDiscarded {
		return imp, nil, errClosed
	}
	rows, err := readRows(ctx, q, rid, id)
	return imp, rows, err
}

// change is what an edit does to a row's texts.
type change struct {
	stored  map[textKey]bool // what the row had before
	sent    map[textKey]bool // what the edit names, changed or not
	texts   map[textKey]Text
	put     map[textKey]string
	removed map[textKey]bool
}

func newChange(texts []Text) change {
	c := change{stored: map[textKey]bool{}, sent: map[textKey]bool{}, texts: map[textKey]Text{}, put: map[textKey]string{}, removed: map[textKey]bool{}}
	for _, t := range texts {
		c.stored[t.key()] = true
		c.texts[t.key()] = t
	}
	return c
}

func (c change) remove(k textKey) {
	delete(c.texts, k)
	delete(c.put, k)
	if c.stored[k] {
		c.removed[k] = true
	}
}

func (c change) changed() bool { return len(c.put)+len(c.removed) > 0 }

// apply sets the typed texts. A text sent unchanged keeps where it came from.
func (c change) apply(kind string, edits []TextEdit) error {
	if len(edits) > maxEditTexts {
		return badField("texts", "too_many")
	}
	for _, e := range edits {
		k := textKey{e.Field, e.Position, e.Locale}
		text := strings.TrimSpace(e.Text)
		known := e.Field == fieldName && e.Position == 0 ||
			kind == kindItem && e.Field == fieldDescription && e.Position == 0 ||
			kind == kindItem && e.Field == fieldPriceLabel && e.Position >= 0 && e.Position < catalog.MaxPriceEntries
		if !known || !slices.Contains(locales, e.Locale) {
			return badField("texts", "invalid")
		}
		if code := textError(text, maxEditText); code != "" {
			return badField(fieldPlace(e.Field, e.Position, e.Locale), code)
		}
		c.sent[k] = true
		if text == "" {
			c.remove(k)
			continue
		}
		if old, ok := c.texts[k]; ok && old.Text == text {
			continue
		}
		c.texts[k] = Text{Field: e.Field, Position: e.Position, Locale: e.Locale, Text: text, Origin: originHuman, State: reviewPending}
		c.put[k] = text
		delete(c.removed, k)
	}
	return nil
}

// fieldPlace names one text in an error.
func fieldPlace(field string, position int, locale string) string {
	if field == fieldPriceLabel {
		return fmt.Sprintf("prices[%d].label.%s", position, locale)
	}
	return field + "." + locale
}

// dropStaleDrafts removes the drafts made from a text a person has changed,
// and the drafts made from those (D-111).
func (c change) dropStaleDrafts() {
	var changed []textKey
	for k := range c.put {
		changed = append(changed, k)
	}
	for len(changed) > 0 {
		k := changed[0]
		changed = changed[1:]
		for _, l := range locales {
			draft := textKey{k.field, k.position, l}
			if t, ok := c.texts[draft]; ok && t.Origin == originDraft && t.madeFrom == k.locale {
				c.remove(draft)
				changed = append(changed, draft)
			}
		}
	}
}

// checkPrices checks the shape of typed prices; the menu's rules apply when
// the row is accepted.
func checkPrices(kind string, mode *string, prices *[]Price) error {
	if kind != kindItem && (mode != nil || prices != nil) {
		return badField("prices", "not_allowed")
	}
	if mode != nil && *mode != modeListed && *mode != modeOnReq {
		return badField("price_mode", "price_mode_invalid")
	}
	if prices == nil {
		return nil
	}
	if len(*prices) > catalog.MaxPriceEntries {
		return badField("prices", "entries_count")
	}
	for _, p := range *prices {
		if p.LabelCode != "" && !slices.Contains(catalog.PriceLabelCodes, p.LabelCode) {
			return badField("prices", "label_unknown")
		}
		if p.AmountPaise < 0 || p.AmountPaise > catalog.MaxAmountPaise {
			return badField("prices", "amount_invalid")
		}
	}
	return nil
}

func checkCategory(rows []Row, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	if c := rowByID(rows, *id); c == nil || c.Kind != kindCategory {
		return badField("category_row_id", "unknown")
	}
	return nil
}

// edit applies e to row and returns the row as it would be.
func edit(rows []Row, row Row, e RowEdit) (Row, change, error) {
	c := newChange(row.Texts)
	if err := c.apply(row.Kind, e.Texts); err != nil {
		return row, c, err
	}
	if err := checkPrices(row.Kind, e.PriceMode, e.Prices); err != nil {
		return row, c, err
	}
	if e.CategoryRowID != nil && row.Kind != kindItem {
		return row, c, badField("category_row_id", "not_allowed")
	}
	if err := checkCategory(rows, e.CategoryRowID); err != nil {
		return row, c, err
	}
	if e.CategoryRowID != nil {
		row.ParentRowID = e.CategoryRowID
	}
	if e.PriceMode != nil {
		row.PriceMode = e.PriceMode
	}
	if e.Dietary != nil {
		if row.Kind != kindItem {
			return row, c, badField("dietary", "not_allowed")
		}
		dietary, err := e.Dietary.normalise()
		if err != nil {
			return row, c, err
		}
		row.Dietary = dietary
	}
	recount := e.Prices != nil && len(*e.Prices) != len(row.Prices)
	if e.Prices != nil {
		row.Prices = *e.Prices
	}
	// A label belongs to the price at its place: a standard one needs no text,
	// and when prices are added or removed only the labels sent with them stay.
	for k := range c.texts {
		if k.field == fieldPriceLabel &&
			(k.position >= len(row.Prices) || row.Prices[k.position].LabelCode != "" || (recount && !c.sent[k])) {
			c.remove(k)
		}
	}
	c.dropStaleDrafts()
	row.Texts = make([]Text, 0, len(c.texts))
	for _, t := range c.texts {
		row.Texts = append(row.Texts, t)
	}
	return row, c, nil
}

// byPlace groups a row's texts by field and position, then by language.
func byPlace(texts []Text) map[textKey]map[string]Text {
	out := map[textKey]map[string]Text{}
	for _, t := range texts {
		k := textKey{field: t.Field, position: t.Position}
		if out[k] == nil {
			out[k] = map[string]Text{}
		}
		out[k][t.Locale] = t
	}
	return out
}

func textError(s string, limit int) string {
	switch {
	case utf8.RuneCountInString(s) > limit:
		return "too_long"
	case !plaintext.Valid(s, limit):
		return "invalid"
	}
	return ""
}

// acceptable checks a row against the rules of the menu (catalog, content and
// translation) before it is accepted. The fields of the error name what to
// correct.
func acceptable(rows []Row, row Row) error {
	fields := map[string]string{}
	add := func(field, code string) {
		if code != "" {
			fields[field] = code
		}
	}
	texts := byPlace(row.Texts)
	names, descriptions := texts[textKey{field: fieldName}], texts[textKey{field: fieldDescription}]
	if len(names) == 0 {
		add("name.en", "name_required")
	}
	subject, nameLimit := translation.SubjectItem, content.MaxNameChars
	if row.Kind == kindCategory {
		subject, nameLimit = translation.SubjectCategory, catalog.MaxCategoryChars
	}
	source := translation.Text{Name: names["en"].Text, Description: descriptions["en"].Text}
	add("name.en", textError(source.Name, nameLimit))
	add("description.en", textError(source.Description, content.MaxDescriptionChars))
	// translated checks a text in another language, also before there is English.
	translated := func(subject string, src, t translation.Text, locale string, rename func(string) string) error {
		src.Description = max(src.Description, "-")
		_, err := translation.Validate(locale, subject, src, t)
		var bad *apperr.Error
		if errors.As(err, &bad) {
			for field, code := range bad.Fields {
				add(rename(field), code)
			}
			return nil
		}
		return err
	}
	for _, locale := range locales[1:] {
		t := translation.Text{Name: names[locale].Text, Description: descriptions[locale].Text}
		if err := translated(subject, source, t, locale, func(f string) string { return f + "." + locale }); err != nil {
			return err
		}
	}
	if row.Kind == kindItem {
		entries := make([]catalog.PriceEntry, len(row.Prices))
		for i, p := range row.Prices {
			labels := texts[textKey{field: fieldPriceLabel, position: i}]
			entries[i] = catalog.PriceEntry{LabelCode: p.LabelCode, LabelCustom: labels["en"].Text, AmountPaise: p.AmountPaise}
			for _, locale := range locales[1:] {
				t, ok := labels[locale]
				if !ok {
					continue
				}
				// Without English the label stands in its own language.
				if entries[i].LabelCustom == "" && p.LabelCode == "" {
					entries[i].LabelCustom = firstRunes(t.Text, catalog.MaxLabelChars)
				}
				place := fieldPlace(fieldPriceLabel, i, locale)
				if err := translated(translation.SubjectLabel, translation.Text{Name: labels["en"].Text},
					translation.Text{Name: t.Text}, locale, func(string) string { return place }); err != nil {
					return err
				}
			}
		}
		mode := modeListed
		if row.PriceMode != nil {
			mode = *row.PriceMode
		}
		_, err := catalog.ValidatePrices(mode, entries)
		var bad *apperr.Error
		if errors.As(err, &bad) {
			for field, code := range bad.Fields {
				add(field, code)
			}
		} else if err != nil {
			return err
		}
		var category *Row
		if row.ParentRowID != nil {
			category = rowByID(rows, *row.ParentRowID)
		}
		if category == nil || category.ReviewState != reviewAccepted {
			add("category_row_id", "category_not_accepted")
		}
	}
	if len(fields) > 0 {
		return apperr.Invalid("validation", fields)
	}
	return nil
}

func firstRunes(s string, n int) string {
	r := []rune(s)
	return string(r[:min(n, len(r))])
}

// writeTexts stores what an edit did to a row's texts.
func writeTexts(ctx context.Context, q *store.Queries, rid, row uuid.UUID, c change) error {
	for k := range c.removed {
		if err := q.DeleteText(ctx, store.DeleteTextParams{RestaurantID: rid, RowID: row, Field: k.field,
			Position: int32(k.position), Locale: k.locale}); err != nil { //nolint:gosec // G115: at most 6 prices
			return fmt.Errorf("remove a text: %w", err)
		}
	}
	for k, text := range c.put {
		if err := q.PutText(ctx, store.PutTextParams{RestaurantID: rid, RowID: row, Field: k.field,
			Position: int32(k.position), Locale: k.locale, Text: text}); err != nil { //nolint:gosec // G115: at most 6 prices
			return fmt.Errorf("store a text: %w", err)
		}
	}
	return nil
}

func priceColumns(row Row) (pgtype.Text, []byte, error) {
	var mode pgtype.Text
	if row.PriceMode != nil {
		mode = pgtype.Text{String: *row.PriceMode, Valid: true}
	}
	prices := row.Prices
	if prices == nil {
		prices = []Price{}
	}
	b, err := json.Marshal(prices)
	return mode, b, err
}

func nullUUID(id *uuid.UUID) uuid.NullUUID {
	if id == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}

// EditRow changes one row, and accepts or rejects it.
func (s *Service) EditRow(ctx context.Context, rid uuid.UUID, who Who, id, rowID uuid.UUID, e RowEdit) (Row, error) {
	if e.ReviewState != nil && !slices.Contains([]string{reviewPending, reviewAccepted, reviewRejected}, *e.ReviewState) {
		return Row{}, badField("review_state", "invalid")
	}
	if e.Dietary != nil && who.Side != SideRestaurant {
		return Row{}, badField("dietary", "not_allowed")
	}
	var out Row
	err := s.inRestaurant(ctx, rid, who.User, func(tx pgx.Tx, q *store.Queries) error {
		_, rows, err := openImport(ctx, q, rid, id, who.side())
		if err != nil {
			return err
		}
		old := rowByID(rows, rowID)
		if old == nil {
			return errRowNotFound
		}
		if old.Version != e.Version {
			return errStaleRow
		}
		row, c, err := edit(rows, *old, e)
		if err != nil {
			return err
		}
		mode, prices, err := priceColumns(row)
		if err != nil {
			return err
		}
		oldMode, oldPrices, err := priceColumns(*old)
		if err != nil {
			return err
		}
		dietary, err := row.Dietary.column()
		if err != nil {
			return err
		}
		oldDietary, err := old.Dietary.column()
		if err != nil {
			return err
		}
		changed := c.changed() || mode != oldMode || string(prices) != string(oldPrices) || string(dietary) != string(oldDietary) ||
			nullUUID(row.ParentRowID) != nullUUID(old.ParentRowID)
		if changed {
			row.ReviewState = reviewPending
		}
		if e.ReviewState != nil {
			row.ReviewState = *e.ReviewState
		}
		if row.ReviewState == reviewAccepted {
			if err := acceptable(rows, row); err != nil {
				return err
			}
		}
		if err := writeTexts(ctx, q, rid, rowID, c); err != nil {
			return err
		}
		if row.ReviewState == reviewAccepted {
			if err := q.AcceptTexts(ctx, store.AcceptTextsParams{RestaurantID: rid, RowID: rowID}); err != nil {
				return fmt.Errorf("accept the texts: %w", err)
			}
		}
		added := old.Page == nil
		corrected := old.corrected || (changed && !added)
		if err := q.UpdateRow(ctx, store.UpdateRowParams{ParentRowID: nullUUID(row.ParentRowID), PriceMode: mode, Prices: prices,
			ReviewState: row.ReviewState, Corrected: corrected, Dietary: dietary, RestaurantID: rid, ID: rowID}); err != nil {
			return fmt.Errorf("store the row: %w", err)
		}
		if e.ReviewState != nil && *e.ReviewState != reviewPending {
			if _, err := audit.Default.Record(ctx, tx, audit.Event{Name: "import.row_reviewed", RestaurantID: rid,
				TargetType: "menu_import_row", TargetID: rowID,
				Payload: map[string]any{"kind": row.Kind, "decision": row.ReviewState, "corrected": corrected, "added": added}}); err != nil {
				return err
			}
		}
		out, err = oneRow(ctx, q, rid, id, rowID)
		return err
	})
	return out, err
}

func oneRow(ctx context.Context, q *store.Queries, rid, id, rowID uuid.UUID) (Row, error) {
	rows, err := readRows(ctx, q, rid, id)
	if err != nil {
		return Row{}, err
	}
	if r := rowByID(rows, rowID); r != nil {
		return *r, nil
	}
	return Row{}, errRowNotFound
}

// AddRow adds a section or a dish the reader missed, after the others of its
// section. It waits to be accepted like the rest.
func (s *Service) AddRow(ctx context.Context, rid uuid.UUID, who Who, id uuid.UUID, in NewRow) (Row, error) {
	if in.Kind != kindCategory && in.Kind != kindItem {
		return Row{}, badField("kind", "invalid")
	}
	c := newChange(nil)
	if err := c.apply(in.Kind, in.Texts); err != nil {
		return Row{}, err
	}
	if err := checkPrices(in.Kind, in.PriceMode, in.Prices); err != nil {
		return Row{}, err
	}
	if in.CategoryRowID != nil && in.Kind != kindItem {
		return Row{}, badField("category_row_id", "not_allowed")
	}
	row := Row{Kind: in.Kind, ParentRowID: in.CategoryRowID, PriceMode: in.PriceMode}
	if in.Kind == kindItem && row.PriceMode == nil {
		listed := modeListed
		row.PriceMode = &listed
	}
	if in.Prices != nil {
		row.Prices = *in.Prices
	}
	var out Row
	err := s.inRestaurant(ctx, rid, who.User, func(_ pgx.Tx, q *store.Queries) error {
		_, rows, err := openImport(ctx, q, rid, id, who.side())
		if err != nil {
			return err
		}
		if err := checkCategory(rows, in.CategoryRowID); err != nil {
			return err
		}
		var order int32
		for _, r := range rows {
			if in.CategoryRowID == nil || r.ID == *in.CategoryRowID || nullUUID(r.ParentRowID) == nullUUID(in.CategoryRowID) {
				order = max(order, r.order)
			}
		}
		mode, prices, err := priceColumns(row)
		if err != nil {
			return err
		}
		rowID := ids.New()
		if err := q.InsertRow(ctx, store.InsertRowParams{ID: rowID, RestaurantID: rid, ImportID: id, Kind: in.Kind,
			ParentRowID: nullUUID(in.CategoryRowID), SortOrder: order + 1, Flags: []string{}, PriceMode: mode, Prices: prices}); err != nil {
			return fmt.Errorf("add the row: %w", err)
		}
		if err := writeTexts(ctx, q, rid, rowID, c); err != nil {
			return err
		}
		out, err = oneRow(ctx, q, rid, id, rowID)
		return err
	})
	return out, err
}
