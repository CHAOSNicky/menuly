package menuimport

// Adding the checked rows to the restaurant's menu (D-137): once, in one
// transaction, by the rules of the menu for the team. Before onboarding ends
// everything added is a draft for the restaurant to approve (D-143);
// afterwards it needs the restaurant's recorded request and is live (D-144).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/menuimport/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// Why a row that was not rejected is not added.
const (
	notChecked          = "not_checked"
	sectionNotAdded     = "section_not_added"
	englishNameMissing  = "english_name_missing"
	englishLabelMissing = "english_label_missing"
)

var (
	errNotReady     = apperr.New(apperr.Conflict, "import_not_ready", "The menu has not been read yet.")
	errTranslating  = apperr.New(apperr.Conflict, "import_translating", "Translation drafts are still being made.")
	errNothingToAdd = apperr.New(apperr.Conflict, "nothing_to_add", "No accepted dish is waiting to be added.")
)

// NotAdded is a row that stays out of the menu, and why.
type NotAdded struct {
	RowID  uuid.UUID `json:"row_id"`
	Reason string    `json:"reason"`
}

// Applied is what adding an import did.
type Applied struct {
	State        string `json:"state"`
	Sections     int    `json:"sections"`
	Dishes       int    `json:"dishes"`
	Translations int    `json:"translations"`
	// TranslationsNotAdded would have been live at once and were incomplete.
	TranslationsNotAdded int        `json:"translations_not_added"`
	NotAdded             []NotAdded `json:"not_added"`
}

// textOf is the row's text of one field, place and language.
func (r Row) textOf(field string, position int, locale string) Text {
	for _, t := range r.Texts {
		if t.Field == field && t.Position == position && t.Locale == locale {
			return t
		}
	}
	return Text{}
}

// choose picks the accepted sections and dishes that can be added.
func choose(rows []Row) (sections, dishes []Row, out []NotAdded) {
	out = []NotAdded{}
	skip := func(r Row, reason string) { out = append(out, NotAdded{RowID: r.ID, Reason: reason}) }
	added := map[uuid.UUID]bool{}
	for _, r := range rows {
		switch {
		case r.Kind != kindCategory || r.ReviewState == reviewRejected:
		case r.ReviewState != reviewAccepted:
			skip(r, notChecked)
		case r.textOf(fieldName, 0, "en").Text == "":
			skip(r, englishNameMissing)
		default:
			added[r.ID] = true
			sections = append(sections, r)
		}
	}
	for _, r := range rows {
		switch {
		case r.Kind != kindItem || r.ReviewState == reviewRejected:
		case r.ReviewState != reviewAccepted:
			skip(r, notChecked)
		case r.ParentRowID == nil || !added[*r.ParentRowID]:
			skip(r, sectionNotAdded)
		case r.textOf(fieldName, 0, "en").Text == "":
			skip(r, englishNameMissing)
		case lacksLabel(r):
			skip(r, englishLabelMissing)
		default:
			dishes = append(dishes, r)
		}
	}
	return sections, dishes, out
}

// lacksLabel: a price of the dish has its own label, and none in English.
func lacksLabel(r Row) bool {
	for i, p := range r.Prices {
		if p.LabelCode != "" || r.textOf(fieldPriceLabel, i, "en").Text != "" {
			continue
		}
		if slices.ContainsFunc(r.Texts, func(t Text) bool { return t.Field == fieldPriceLabel && t.Position == i }) {
			return true
		}
	}
	return false
}

// newItem is the dish as the menu takes it.
func newItem(r Row, section uuid.UUID) catalog.ItemInput {
	in := catalog.ItemInput{CategoryID: section, PriceMode: modeListed, Content: content.ItemContent{
		NameEN: r.textOf(fieldName, 0, "en").Text, DescriptionEN: r.textOf(fieldDescription, 0, "en").Text}}
	r.Dietary.into(&in.Content)
	if r.PriceMode != nil {
		in.PriceMode = *r.PriceMode
	}
	if in.PriceMode == modeOnReq {
		return in
	}
	for i, p := range r.Prices {
		e := catalog.PriceEntry{LabelCode: p.LabelCode, AmountPaise: p.AmountPaise}
		if p.LabelCode == "" {
			e.LabelCustom = r.textOf(fieldPriceLabel, i, "en").Text
		}
		in.Prices = append(in.Prices, e)
	}
	return in
}

// rowError names the fields of a refusal of the menu under the row.
func rowError(row uuid.UUID, err error) error {
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind != apperr.Validation {
		return err
	}
	fields := map[string]string{}
	for f, code := range ae.Fields {
		fields["rows."+row.String()+"."+f] = code
	}
	return apperr.Invalid("validation", fields)
}

// Apply adds the accepted rows of an import to the menu and closes it. Nothing
// is written unless everything is. The restaurant names what it saw (Preview);
// what it adds is approved, and live on a published menu.
func (s *Service) Apply(ctx context.Context, rid uuid.UUID, a teamchange.Actor, id uuid.UUID, in ApplyInput) (Applied, error) {
	if !a.Internal && in.Seen == nil {
		return Applied{}, badField("seen_sha256", "required")
	}
	a.Notify = s.Menu.Notifier
	var out Applied
	err := db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: a.UserID}, func(tx pgx.Tx) (err error) {
		// The gate comes before every other lock.
		pass, err := teamchange.Gate(ctx, tx, rid, a, teamchange.Op{UpdatesRestaurant: true}, clock(s.Now))
		if err != nil {
			return err
		}
		out, _, err = s.apply(ctx, tx, rid, a, pass, id, in, false)
		return err
	})
	if err != nil {
		return Applied{}, err
	}
	return out, nil
}

// apply adds the accepted rows in the caller's transaction. For the restaurant
// it also returns the token of what went in, and, unless preview, refuses
// another one than in.Seen.
func (s *Service) apply(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, pass teamchange.Pass, id uuid.UUID,
	in ApplyInput, preview bool) (Applied, [32]byte, error) {
	var none Applied
	var seen [32]byte
	q := store.New(tx)
	side := SideRestaurant
	if a.Internal {
		side = SideTeam
	}
	imp, rows, err := openImport(ctx, q, rid, id, Who{Side: side}.side())
	if err != nil {
		return none, seen, err
	}
	now := clock(s.Now)
	switch {
	case imp.State != stateReady:
		return none, seen, errNotReady
	case translating(imp.TranslateUntil, now):
		return none, seen, errTranslating
	}
	sections, dishes, notAdded := choose(rows)
	out := Applied{State: stateApplied, NotAdded: notAdded}

	menu, err := s.Menu.LockSections(ctx, tx, rid)
	if err != nil {
		return none, seen, err
	}
	if !a.Internal {
		// Nothing of the menu changes between the comparison and the adding.
		if _, err := content.LockForPublish(ctx, tx, rid); err != nil {
			return none, seen, err
		}
		if seen, err = seenToken(ctx, tx, rid, id, imp.Locales, rows); err != nil {
			return none, seen, err
		}
		if !preview && seen != *in.Seen {
			return none, seen, errContentChanged
		}
		if !in.DietaryConfirmed && slices.ContainsFunc(dishes, func(r Row) bool { return r.Dietary != nil }) {
			return none, seen, badField("dietary_confirmed", "required")
		}
	}
	// A section of the same name takes the dishes, so no second one appears.
	byName := map[string]uuid.UUID{}
	for _, c := range menu {
		byName[strings.ToLower(c.Name)] = c.ID
	}
	newName := func(r Row) bool { _, ok := byName[strings.ToLower(r.textOf(fieldName, 0, "en").Text)]; return !ok }
	if len(dishes) == 0 && !slices.ContainsFunc(sections, newName) {
		return none, seen, errNothingToAdd
	}

	// Languages first: before onboarding only a picked language takes a
	// translation.
	event, err := translation.AddEnabled(ctx, tx, rid, imp.Locales)
	if err != nil {
		return none, seen, err
	}
	if event != uuid.Nil {
		if err := pass.Tell(ctx, tx, rid, a, teamchange.Change{Kind: teamchange.KindLanguages, SubjectType: "restaurant",
			SubjectID: rid, EventID: event}, now); err != nil {
			return none, seen, err
		}
	}

	made := func(row, entity uuid.UUID) error {
		if err := q.SetRowApplied(ctx, store.SetRowAppliedParams{AppliedEntityID: nullUUID(&entity), RestaurantID: rid, ID: row}); err != nil {
			return fmt.Errorf("record what the row became: %w", err)
		}
		return nil
	}
	sectionOf := map[uuid.UUID]uuid.UUID{}
	for _, r := range sections {
		name := r.textOf(fieldName, 0, "en").Text
		cid, ok := byName[strings.ToLower(name)]
		if !ok {
			if cid, err = s.Menu.AddSection(ctx, tx, pass, rid, a, name); err != nil {
				return none, seen, rowError(r.ID, err)
			}
			byName[strings.ToLower(name)] = cid
			out.Sections++
		}
		sectionOf[r.ID] = cid
		if err := made(r.ID, cid); err != nil {
			return none, seen, err
		}
	}
	items := make([]catalog.MenuItem, len(dishes))
	for i, r := range dishes {
		item := newItem(r, sectionOf[*r.ParentRowID])
		if r.Dietary != nil {
			// The tick was checked above; the team's rows have no details.
			item.Confirmation = catalog.Confirmation{MayConfirm: in.MayConfirm, Confirm: true}
		}
		if items[i], err = s.Menu.AddItem(ctx, tx, pass, rid, a, item); err != nil {
			return none, seen, rowError(r.ID, err)
		}
		if err := made(r.ID, items[i].ID); err != nil {
			return none, seen, err
		}
		out.Dishes++
	}

	add := func(r Row, subject translation.Subject, field string, position int, locale string) error {
		name := r.textOf(field, position, locale)
		if name.Text == "" {
			// A translation needs the name; its description alone is reported.
			if field == fieldName && r.textOf(fieldDescription, 0, locale).Text != "" {
				out.TranslationsNotAdded++
			}
			return nil
		}
		text := translation.Imported{Locale: locale, Subject: subject, Text: translation.Text{Name: name.Text},
			FromAI: name.Origin != originHuman}
		if d := r.textOf(fieldDescription, 0, locale); field == fieldName && d.Text != "" {
			text.Text.Description = d.Text
			text.FromAI = text.FromAI || d.Origin != originHuman
		}
		result, err := translation.AddImported(ctx, tx, rid, a, pass, text, now)
		switch {
		case err != nil:
			return rowError(r.ID, err)
		case result == translation.ImportAdded:
			out.Translations++
		case result == translation.ImportIncomplete:
			out.TranslationsNotAdded++
		}
		return nil
	}
	// The unticked languages the paper has are not added (D-137).
	for _, locale := range imp.Locales {
		if locale == "en" {
			continue
		}
		for _, r := range sections {
			if err := add(r, translation.Subject{Type: translation.SubjectCategory, ID: sectionOf[r.ID]}, fieldName, 0, locale); err != nil {
				return none, seen, err
			}
		}
		labelled := map[string]bool{}
		for i, r := range dishes {
			if err := add(r, translation.Subject{Type: translation.SubjectItem, ID: items[i].ID}, fieldName, 0, locale); err != nil {
				return none, seen, err
			}
			for n, p := range items[i].Prices {
				if p.LabelCustom == "" || labelled[p.LabelCustom] || r.textOf(fieldPriceLabel, n, locale).Text == "" {
					continue
				}
				labelled[p.LabelCustom] = true
				if err := add(r, translation.Subject{Type: translation.SubjectLabel, Label: p.LabelCustom}, fieldPriceLabel, n, locale); err != nil {
					return none, seen, err
				}
			}
		}
	}

	if err := q.SetImportApplied(ctx, store.SetImportAppliedParams{AppliedAt: timestamp(now), AppliedBy: nullUUID(&a.UserID),
		RestaurantID: rid, ID: id}); err != nil {
		return none, seen, fmt.Errorf("close the import: %w", err)
	}
	event, err = audit.Default.Record(ctx, tx, audit.Event{Name: "import.applied", RestaurantID: rid, TargetType: "menu_import",
		TargetID: id, Payload: map[string]any{"categories": out.Sections, "items": out.Dishes, "translations": out.Translations,
			"not_added": len(out.NotAdded), "side": imp.Side}})
	if err != nil {
		return none, seen, err
	}
	// Last: what the import approved reaches the live menu (the menu's writers
	// and this one share it).
	return out, seen, s.Menu.Live.Changed(ctx, tx, rid,
		livemenu.Change{Kind: livemenu.KindSave, Actor: a, Request: pass.Request, EventID: event}, now)
}
