package content

// The onboarding approval (D-143): the team sends the whole menu as one review
// request of kind "onboarding"; an Owner or a Manager approves all of it at
// once, or asks for changes. It never completes by itself.
//
// Lock order: the restaurant row (FOR UPDATE: every change of the menu takes it
// first, so none passes a send or a decision), the review requests, the menu,
// the categories, the items, the translations.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/branding"
	"github.com/chaosnicky/menuly/services/api/internal/content/store"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// Kinds of a review request: the requests of single versions of the previous
// release, and the approval of the whole menu.
const (
	KindItems      = "items"
	KindOnboarding = "onboarding"
)

// onboardingTitle names the request in the team's queue.
const onboardingTitle = "Menu approval"

var (
	errOnboardingEnded = apperr.New(apperr.Conflict, "onboarding_ended", "The restaurant has already approved its menu.")
	errMenuEmpty       = apperr.New(apperr.Conflict, "menu_empty", "A diner would see no dish on this menu.")
	errChangesOpen     = apperr.New(apperr.Conflict, "changes_open", "A dish still has a comment from the restaurant. Correct it first.")
)

// SentMenu is what sending the menu did.
type SentMenu struct {
	Request ReviewRequest
	// Unchecked counts the open translations in a picked language that were left
	// out: not checked, or written for other English.
	Unchecked int
	// Approvers are the Owner and the active Managers.
	Approvers []uuid.UUID
}

// MenuTranslation is a translation as the approval shows it. TargetID is nil
// for one that is approved already.
type MenuTranslation struct {
	ID       uuid.UUID
	TargetID *uuid.UUID
	Locale   string
	Text     translation.Text
	SHA256   [32]byte
}

// MenuDish is a dish with the version the approval covers: the one waiting in
// the request (TargetID set), else the approved one.
type MenuDish struct {
	ID                                  uuid.UUID
	PriceMode, Availability, Visibility string
	UnavailableDisplay                  *string
	Prices                              []PriceEntry
	Revision                            uuid.UUID
	SHA256                              [32]byte
	Content                             ItemContent
	Confirmation                        *Confirmation
	TargetID                            *uuid.UUID
	Translations                        []MenuTranslation
	Photo                               *MenuPhoto // nil: the dish shows none
}

// MenuPhoto is the photo of a dish as the approval shows it: the one waiting in
// the request (TargetID set), else the approved one.
type MenuPhoto struct {
	ID       uuid.UUID
	SHA256   [32]byte
	TargetID *uuid.UUID
}

// MenuCategory is a category with its dishes, in menu order.
type MenuCategory struct {
	ID               uuid.UUID
	Name, Visibility string
	Translations     []MenuTranslation
	Dishes           []MenuDish
}

// MenuLabel is a custom price label of the menu with its translations.
type MenuLabel struct {
	Label        string
	Translations []MenuTranslation
}

// MenuForApproval is the whole menu as the restaurant approves it.
type MenuForApproval struct {
	Request                        ReviewRequest
	TaxDisplay, UnavailableDefault string
	Languages                      []string
	Categories                     []MenuCategory
	Labels                         []MenuLabel
	// Branding is the version the approval covers: the one waiting in the
	// request (BrandingTarget set), else the approved one; nil without any.
	Branding             *branding.Revision
	BrandingTarget       *uuid.UUID
	BrandingTranslations []MenuTranslation
}

// TargetComment is the comment on one dish or translation sent back.
type TargetComment struct {
	TargetID uuid.UUID
	Comment  string
}

// menuRead is the menu with, for a send, what to put in the request.
type menuRead struct {
	menu      MenuForApproval
	revisions []MenuDish // send: the dishes whose version is open
	sending   []translation.Entry
	photos    []MenuPhoto // send: the waiting photos of the dishes shown
	commented bool        // send: a photo or the branding shown was sent back
	unchecked int
	approved  map[uuid.UUID]Approved
	// branding: send: the waiting version goes into the request; a decision:
	// the approved one, which the waiting one is compared with.
	sendBranding     bool
	approvedBranding *branding.Revision
}

// menuTargets are the pending targets of a request: target ID by the revision,
// translation, photo or branding version it names. It is nil while the menu is
// being sent.
type menuTargets struct {
	revisions, translations, photos, branding map[uuid.UUID]uuid.UUID
}

// readTargets reads the pending targets of the approval id, by what each names
// and as rows. A type this release does not know is an error: it is never taken
// for another one.
func readTargets(ctx context.Context, q *store.Queries, rid, id uuid.UUID) (*menuTargets, []store.RequestTargetsRow, error) {
	all, err := q.RequestTargets(ctx, store.RequestTargetsParams{RestaurantID: rid, ReviewRequestID: id})
	if err != nil {
		return nil, nil, fmt.Errorf("read review targets: %w", err)
	}
	out := &menuTargets{revisions: map[uuid.UUID]uuid.UUID{}, translations: map[uuid.UUID]uuid.UUID{}, photos: map[uuid.UUID]uuid.UUID{},
		branding: map[uuid.UUID]uuid.UUID{}}
	var pending []store.RequestTargetsRow
	for _, t := range all {
		var named map[uuid.UUID]uuid.UUID
		switch t.TargetType {
		case "item_revision":
			named = out.revisions
		case "item_translation", "text_translation":
			named = out.translations
		case "photo_version":
			named = out.photos
		case "branding_revision":
			named = out.branding
		default:
			return nil, nil, fmt.Errorf("content: approval %s has a target of type %q", id, t.TargetType)
		}
		if t.Decision == "pending" {
			named[t.TargetID] = t.ID
			pending = append(pending, t)
		}
	}
	return out, pending, nil
}

// readMenu reads the menu in a fixed number of queries. With targets nil it
// reads what a send would cover: each dish's open version, else its approved
// one, the checked translations of them and the dish's photo. Otherwise it
// reads what the request with those targets covers.
func readMenu(ctx context.Context, tx pgx.Tx, rid uuid.UUID, rest store.OnboardingRestaurantRow, targets *menuTargets) (menuRead, error) {
	q := store.New(tx)
	out := menuRead{menu: MenuForApproval{TaxDisplay: rest.TaxDisplay, UnavailableDefault: rest.UnavailableDefault,
		Languages: slices.Clone(rest.EnabledLocales)}}
	slices.SortFunc(out.menu.Languages, func(a, b string) int { return localeRank(a) - localeRank(b) })
	cats, err := q.ApprovalCategories(ctx, rid)
	if err != nil {
		return out, fmt.Errorf("list categories: %w", err)
	}
	items, err := q.ApprovalItems(ctx, rid)
	if err != nil {
		return out, fmt.Errorf("list items: %w", err)
	}
	entries, err := q.ApprovalPrices(ctx, rid)
	if err != nil {
		return out, fmt.Errorf("list price entries: %w", err)
	}
	drafts, err := OpenDrafts(ctx, tx, rid)
	if err != nil {
		return out, err
	}
	if out.approved, err = ApprovedRevisions(ctx, tx, rid); err != nil {
		return out, err
	}
	rows, err := translation.Entries(ctx, tx, rid)
	if err != nil {
		return out, err
	}
	photos, err := ShownPhotos(ctx, tx, rid)
	if err != nil {
		return out, err
	}
	bySubject := map[translation.Subject][]translation.Entry{}
	for _, e := range rows {
		if e.Locale != "en" && slices.Contains(out.menu.Languages, e.Locale) {
			bySubject[e.Subject] = append(bySubject[e.Subject], e)
		}
	}
	translationsOf := func(s translation.Subject, english translation.Text) []MenuTranslation {
		return out.translations(bySubject[s], translation.SourceHash(english), targets)
	}

	prices := map[uuid.UUID][]PriceEntry{}
	var labels []string
	for _, e := range entries {
		prices[e.ItemID] = append(prices[e.ItemID], PriceEntry{ID: e.ID, LabelCode: textPtr(e.LabelCode), LabelCustom: textPtr(e.LabelCustom),
			AmountPaise: e.AmountPaise})
		if e.LabelCustom.Valid && !slices.Contains(labels, e.LabelCustom.String) {
			labels = append(labels, e.LabelCustom.String)
		}
	}
	dishes := map[uuid.UUID][]MenuDish{}
	for _, i := range items {
		d := MenuDish{ID: i.ID, PriceMode: i.PriceMode, Availability: i.Availability, Visibility: i.Visibility,
			UnavailableDisplay: textPtr(i.UnavailableDisplay), Prices: prices[i.ID]}
		open, hasOpen := drafts[i.ID]
		if targets != nil && hasOpen {
			t, ok := targets.revisions[open.ID]
			if hasOpen = ok; ok {
				d.TargetID = &t
			}
		}
		switch a, hasApproved := out.approved[i.ID]; {
		case hasOpen:
			d.Revision, d.SHA256, d.Content, d.Confirmation = open.ID, open.SHA256, open.Content, open.Confirmation
		case hasApproved:
			d.Revision, d.SHA256, d.Content, d.Confirmation = a.ID, a.SHA256, a.Content, a.Confirmation
		default:
			continue // a dish whose only version was taken back has nothing to show
		}
		d.Translations = translationsOf(translation.Subject{Type: translation.SubjectItem, ID: i.ID}, translation.Text{Name: d.Content.NameEN,
			Description: d.Content.DescriptionEN, Ingredients: d.Content.IngredientsEN, Portion: d.Content.PortionEN})
		if p, ok := photos[i.ID]; ok {
			var approved *MenuPhoto
			if i.PhotoID.Valid {
				approved = &MenuPhoto{ID: i.PhotoID.UUID, SHA256: toArray(i.PhotoSha256)}
			}
			d.Photo = out.photo(p, approved, targets)
		}
		if hasOpen {
			out.revisions = append(out.revisions, d)
		}
		dishes[i.CategoryID] = append(dishes[i.CategoryID], d)
	}
	for _, c := range cats {
		out.menu.Categories = append(out.menu.Categories, MenuCategory{ID: c.ID, Name: c.NameEn, Visibility: c.Visibility, Dishes: dishes[c.ID],
			Translations: translationsOf(translation.Subject{Type: translation.SubjectCategory, ID: c.ID}, translation.Text{Name: c.NameEn})})
	}
	if err := out.readBranding(ctx, tx, rid, targets); err != nil {
		return out, err
	}
	if b := out.menu.Branding; b != nil {
		out.menu.BrandingTranslations = translationsOf(translation.Subject{Type: translation.SubjectRestaurant, ID: rid},
			translation.RestaurantText(b.DisplayName, b.Description, b.Slogan))
	}
	slices.Sort(labels)
	for _, l := range labels {
		out.menu.Labels = append(out.menu.Labels, MenuLabel{Label: l,
			Translations: translationsOf(translation.Subject{Type: translation.SubjectLabel, Label: l}, translation.Text{Name: l})})
	}
	return out, nil
}

// readBranding picks the version of the branding the approval shows, as photo
// does for a dish's photo.
func (m *menuRead) readBranding(ctx context.Context, tx pgx.Tx, rid uuid.UUID, targets *menuTargets) error {
	shown, err := branding.Shown(ctx, tx, rid)
	if err != nil || shown == nil {
		return err
	}
	if shown.State == branding.StateApproved {
		m.menu.Branding, m.approvedBranding = shown, shown
		return nil
	}
	if m.approvedBranding, err = branding.Approved(ctx, tx, rid); err != nil {
		return err
	}
	m.menu.Branding = shown
	switch {
	case targets != nil:
		if t, ok := targets.branding[shown.ID]; ok {
			m.menu.BrandingTarget = &t
		} else {
			m.menu.Branding = m.approvedBranding
		}
	case shown.State == branding.StateWaiting:
		m.sendBranding = true
	default:
		m.commented = true
	}
	return nil
}

// photo is what the approval shows of a dish's photo p, and notes what a send
// takes. A photo that waits outside the request is not part of it: the dish
// shows its approved one, nil without.
func (m *menuRead) photo(p Photo, approved *MenuPhoto, targets *menuTargets) *MenuPhoto {
	view := &MenuPhoto{ID: p.ID, SHA256: p.SHA256}
	switch {
	case p.State == PhotoApproved:
	case targets != nil:
		t, ok := targets.photos[p.ID]
		if !ok {
			return approved
		}
		view.TargetID = &t
	case p.State == PhotoWaiting:
		m.photos = append(m.photos, *view)
	default:
		m.commented = true
	}
	return view
}

// translations picks what the approval shows of one subject's rows, one per
// language in language order, and notes what a send takes and leaves out.
func (m *menuRead) translations(rows []translation.Entry, english [32]byte, targets *menuTargets) []MenuTranslation {
	shown := map[string]MenuTranslation{}
	for _, e := range rows {
		current := e.SourceSHA256 == english
		view := MenuTranslation{ID: e.ID, Locale: e.Locale, Text: e.Text, SHA256: e.SHA256}
		if targets != nil {
			if t, ok := targets.translations[e.ID]; ok && current {
				view.TargetID = &t
				shown[e.Locale] = view
				continue
			}
		} else if e.State != translation.StateApproved {
			if e.State == translation.StateChecked && current {
				m.sending = append(m.sending, e)
				shown[e.Locale] = view
			} else {
				m.unchecked++
			}
			continue
		}
		if _, has := shown[e.Locale]; !has && e.State == translation.StateApproved && current {
			shown[e.Locale] = view
		}
	}
	out := make([]MenuTranslation, 0, len(shown))
	for _, l := range m.menu.Languages {
		if v, ok := shown[l]; ok {
			out = append(out, v)
		}
	}
	return out
}

func localeRank(locale string) int { return slices.Index([]string{"en", "kn", "hi", "ta"}, locale) }

// The canonical form of the menu that MenuHash covers. Names of dishes and of
// everything translated are inside the content hashes.
type hashedTranslation struct {
	Locale string `json:"locale"`
	SHA256 string `json:"sha256"`
}

type hashedDish struct {
	ID           uuid.UUID           `json:"id"`
	Visibility   string              `json:"visibility"`
	Availability string              `json:"availability"`
	SoldOut      *string             `json:"unavailable_display"`
	PriceMode    string              `json:"price_mode"`
	Prices       []hashedPrice       `json:"prices"`
	Version      string              `json:"version"`
	Translations []hashedTranslation `json:"translations"`
	Photo        string              `json:"photo,omitempty"` // the hash of the shown file
}

type hashedPrice struct {
	ID     uuid.UUID `json:"id"`
	Code   *string   `json:"label_code"`
	Custom *string   `json:"label_custom"`
	Amount int64     `json:"amount_paise"`
}

type hashedCategory struct {
	ID           uuid.UUID           `json:"id"`
	Name         string              `json:"name"`
	Visibility   string              `json:"visibility"`
	Translations []hashedTranslation `json:"translations"`
	Dishes       []hashedDish        `json:"dishes"`
}

type hashedBranding struct {
	SHA256       string              `json:"sha256"`
	Translations []hashedTranslation `json:"translations"`
}

type hashedLabel struct {
	Label        string              `json:"label"`
	Translations []hashedTranslation `json:"translations"`
}

func hashedTranslations(list []MenuTranslation) []hashedTranslation {
	out := make([]hashedTranslation, len(list))
	for i, t := range list {
		out[i] = hashedTranslation{t.Locale, hex.EncodeToString(t.SHA256[:])}
	}
	return out
}

// MenuHash is the hash of the menu a person looked at: names and visibility of
// the categories, the dishes in order with prices, visibility, availability and
// content, the restaurant's sold-out default and tax display, the picked
// languages, the translations, the photos and the branding. An approval names
// it, so it is never given to a menu the person did not see. It leaves out
// whether a dish's diet and allergen details are confirmed, since the approval
// shows them either way and takes the ticks itself. A Publish, whose preview
// shows confirmed details only, names PublishHash.
func MenuHash(m MenuForApproval) [32]byte {
	cats := make([]hashedCategory, len(m.Categories))
	for i, c := range m.Categories {
		dishes := make([]hashedDish, len(c.Dishes))
		for j, d := range c.Dishes {
			prices := make([]hashedPrice, len(d.Prices))
			for k, p := range d.Prices {
				prices[k] = hashedPrice{p.ID, p.LabelCode, p.LabelCustom, p.AmountPaise}
			}
			dishes[j] = hashedDish{ID: d.ID, Visibility: d.Visibility, Availability: d.Availability, SoldOut: d.UnavailableDisplay,
				PriceMode: d.PriceMode, Prices: prices, Version: hex.EncodeToString(d.SHA256[:]), Translations: hashedTranslations(d.Translations)}
			if d.Photo != nil {
				dishes[j].Photo = hex.EncodeToString(d.Photo.SHA256[:])
			}
		}
		cats[i] = hashedCategory{c.ID, c.Name, c.Visibility, hashedTranslations(c.Translations), dishes}
	}
	labels := make([]hashedLabel, len(m.Labels))
	for i, l := range m.Labels {
		labels[i] = hashedLabel{l.Label, hashedTranslations(l.Translations)}
	}
	var look *hashedBranding // left out without branding: the hash of earlier releases
	if m.Branding != nil {
		look = &hashedBranding{hex.EncodeToString(m.Branding.SHA256[:]), hashedTranslations(m.BrandingTranslations)}
	}
	b, err := json.Marshal(struct {
		Tax        string           `json:"tax_display"`
		SoldOut    string           `json:"unavailable_default"`
		Languages  []string         `json:"languages"`
		Categories []hashedCategory `json:"categories"`
		Labels     []hashedLabel    `json:"labels"`
		Branding   *hashedBranding  `json:"branding,omitempty"`
	}{m.TaxDisplay, m.UnavailableDefault, m.Languages, cats, labels, look})
	if err != nil {
		panic(fmt.Sprintf("content: encode the menu: %v", err)) // strings, numbers and UUIDs always encode
	}
	return sha256.Sum256(b)
}

// PublishHash is the hash a Publish names: MenuHash and the dishes whose diet
// and allergen details are confirmed, which decides what the preview shows.
func PublishHash(m MenuForApproval) [32]byte {
	menu := MenuHash(m)
	h := sha256.New()
	h.Write(menu[:])
	for _, c := range m.Categories {
		for _, d := range c.Dishes {
			if d.Confirmation != nil {
				h.Write(d.ID[:])
			}
		}
	}
	var out [32]byte
	h.Sum(out[:0])
	return out
}

// lockMenu locks the menu, the categories and the items of the restaurant.
func lockMenu(ctx context.Context, q *store.Queries, rid uuid.UUID) error {
	if _, err := q.LockDefaultMenu(ctx, rid); err != nil {
		return fmt.Errorf("lock the menu: %w", err)
	}
	if _, err := q.LockMenuCategories(ctx, rid); err != nil {
		return fmt.Errorf("lock the categories: %w", err)
	}
	if _, err := q.LockMenuItems(ctx, rid); err != nil {
		return fmt.Errorf("lock the items: %w", err)
	}
	return nil
}

// lockOnboarding takes the restaurant row for a send or a decision.
func lockOnboarding(ctx context.Context, q *store.Queries, rid uuid.UUID) (store.OnboardingRestaurantRow, error) {
	row, err := q.LockOnboardingRestaurant(ctx, rid)
	if err != nil {
		return store.OnboardingRestaurantRow{}, fmt.Errorf("lock restaurant: %w", err)
	}
	return store.OnboardingRestaurantRow(row), nil
}

// SendOnboarding sends the whole menu to the restaurant: it closes the requests
// still open, takes the open version of every dish, every checked translation in
// a picked language and every waiting photo, and creates the sent request. assignee nil
// is the restaurant's assignee.
func SendOnboarding(ctx context.Context, tx pgx.Tx, rid, by uuid.UUID, assignee *uuid.UUID, now time.Time) (SentMenu, error) {
	none := SentMenu{}
	q := store.New(tx)
	rest, err := lockOnboarding(ctx, q, rid)
	if err != nil {
		return none, err
	}
	if ended, err := teamchange.Ended(ctx, tx, rid); err != nil {
		return none, err
	} else if ended {
		return none, errOnboardingEnded
	}
	if assignee != nil {
		errs := map[string]string{}
		if err := checkAssignee(ctx, tx, errs, *assignee); err != nil {
			return none, err
		}
		if len(errs) != 0 {
			return none, apperr.Invalid("validation", errs)
		}
	} else if rest.AssignedTo.Valid {
		ok, err := tenancy.HoldsInternalCapability(ctx, tx, rest.AssignedTo.UUID, authz.ContentReview)
		if err != nil {
			return none, err
		}
		if ok {
			assignee = &rest.AssignedTo.UUID
		}
	}

	open, err := q.LockAllOpenRequests(ctx, rid)
	if err != nil {
		return none, fmt.Errorf("lock review requests: %w", err)
	}
	for _, r := range open {
		if err := cancelLocked(ctx, tx, r, now); err != nil {
			return none, err
		}
	}
	if err := lockMenu(ctx, q, rid); err != nil {
		return none, err
	}
	drafts, err := OpenDrafts(ctx, tx, rid)
	if err != nil {
		return none, err
	}
	for _, d := range drafts {
		if d.State == StateChangesRequested {
			return none, errChangesOpen
		}
		if Hash(d.Content) != d.SHA256 {
			return none, errDraftSaveAgain
		}
	}
	read, err := readMenu(ctx, tx, rid, rest, nil)
	if err != nil {
		return none, err
	}
	if read.commented {
		return none, errChangesOpen
	}
	if NothingToShow(read.menu) {
		return none, errMenuEmpty
	}

	for _, d := range read.revisions {
		if drafts[d.ID].State != StateDraft {
			continue // already waiting
		}
		if err := moveWith(ctx, tx, rid, d.Revision, StateDraft, StateAwaitingApproval, true, "", now); err != nil {
			return none, err
		}
	}
	sent := map[uuid.UUID]translation.Sent{}
	for locale, list := range byLocale(read.sending) {
		for chunk := range slices.Chunk(list, translation.MaxBatch) {
			got, err := translation.Send(ctx, tx, rid, locale, chunk, now)
			if err != nil {
				return none, err
			}
			for id, s := range got {
				sent[id] = s
			}
		}
	}

	id := ids.New()
	brandings := count(read.sendBranding)
	targetCount := len(read.revisions) + len(sent) + len(read.photos) + brandings
	if err := q.InsertOnboardingReview(ctx, store.InsertOnboardingReviewParams{ID: id, RestaurantID: rid, Title: onboardingTitle, CreatedBy: by,
		AssignedTo: nullID(assignee), TargetCount: int32(targetCount)}); err != nil { //nolint:gosec // bounded by the menu
		return none, fmt.Errorf("insert onboarding approval: %w", err)
	}
	for _, d := range read.revisions {
		if err := q.InsertReviewTarget(ctx, store.InsertReviewTargetParams{ID: ids.New(), RestaurantID: rid, ReviewRequestID: id,
			TargetID: d.Revision, TargetContentSha256: d.SHA256[:]}); err != nil {
			return none, fmt.Errorf("insert review target: %w", err)
		}
	}
	for _, e := range read.sending {
		s := sent[e.ID]
		if err := q.InsertTranslationTarget(ctx, store.InsertTranslationTargetParams{ID: ids.New(), RestaurantID: rid, ReviewRequestID: id,
			TargetType: s.TargetType, TargetID: e.ID, TargetContentSha256: s.SHA256[:]}); err != nil {
			return none, fmt.Errorf("insert review target: %w", err)
		}
	}
	for _, p := range read.photos {
		if err := q.InsertPhotoTarget(ctx, store.InsertPhotoTargetParams{ID: ids.New(), RestaurantID: rid, ReviewRequestID: id,
			TargetID: p.ID, TargetContentSha256: p.SHA256[:]}); err != nil {
			return none, fmt.Errorf("insert review target: %w", err)
		}
	}
	if read.sendBranding {
		b := read.menu.Branding
		if err := q.InsertTranslationTarget(ctx, store.InsertTranslationTargetParams{ID: ids.New(), RestaurantID: rid, ReviewRequestID: id,
			TargetType: "branding_revision", TargetID: b.ID, TargetContentSha256: b.SHA256[:]}); err != nil {
			return none, fmt.Errorf("insert review target: %w", err)
		}
	}
	if _, err := q.SendReviewRow(ctx, store.SendReviewRowParams{RestaurantID: rid, ID: id, Now: ts(now)}); err != nil {
		return none, fmt.Errorf("send onboarding approval: %w", err)
	}
	if err := recordRequestEvent(ctx, tx, rid, id, "onboarding.sent", map[string]any{"revision_count": len(read.revisions),
		"translation_count": len(sent), "unchecked_translation_count": read.unchecked, "photo_count": len(read.photos),
		"branding_count": brandings}); err != nil {
		return none, err
	}
	out := SentMenu{Unchecked: read.unchecked}
	if out.Request, err = readReview(ctx, q, rid, id); err != nil {
		return none, err
	}
	out.Approvers, err = tenancy.ActiveApprovers(ctx, tx, rid)
	return out, err
}

func recordRequestEvent(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, name string, payload map[string]any) error {
	_, err := audit.Record(ctx, tx, audit.Event{Name: name, RestaurantID: rid, TargetType: "review_request", TargetID: id, Payload: payload})
	return err
}

// byLocale groups translation IDs by language, keeping their order (by ID).
func byLocale(entries []translation.Entry) map[string][]uuid.UUID {
	out := map[string][]uuid.UUID{}
	for _, e := range entries {
		out[e.Locale] = append(out[e.Locale], e.ID)
	}
	for _, list := range out {
		slices.SortFunc(list, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	}
	return out
}

// onboardingDecision is an approval the restaurant is deciding: the locked
// request, its pending targets and the menu as it is now.
type onboardingDecision struct {
	rest         store.OnboardingRestaurantRow
	req          store.ReviewRequest
	revisions    map[uuid.UUID]store.RequestTargetsRow // by target ID
	translations map[uuid.UUID]store.TranslationTargetsRow
	photos       map[uuid.UUID]store.RequestTargetsRow // by target ID
	branding     map[uuid.UUID]store.RequestTargetsRow // by target ID
	read         menuRead
}

// lockDecision locks everything a decision on the onboarding approval id
// touches, in the lock order, and reads it.
func lockDecision(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID) (onboardingDecision, error) {
	d := onboardingDecision{revisions: map[uuid.UUID]store.RequestTargetsRow{}, translations: map[uuid.UUID]store.TranslationTargetsRow{},
		photos: map[uuid.UUID]store.RequestTargetsRow{}, branding: map[uuid.UUID]store.RequestTargetsRow{}}
	q := store.New(tx)
	var err error
	if d.rest, err = lockOnboarding(ctx, q, rid); err != nil {
		return d, err
	}
	open, err := q.LockAllOpenRequests(ctx, rid)
	if err != nil {
		return d, fmt.Errorf("lock review requests: %w", err)
	}
	i := slices.IndexFunc(open, func(r store.ReviewRequest) bool { return r.ID == id })
	if i < 0 {
		row, err := q.GetReviewRow(ctx, store.GetReviewRowParams{RestaurantID: rid, ID: id})
		if errors.Is(err, pgx.ErrNoRows) || err == nil && row.Kind != KindOnboarding {
			return d, errReviewNotFound
		}
		if err != nil {
			return d, fmt.Errorf("read review request: %w", err)
		}
		return d, errReviewClosed
	}
	if d.req = open[i]; d.req.Kind != KindOnboarding {
		return d, errReviewNotFound
	}
	if d.req.State != ReviewSent {
		return d, errReviewClosed
	}
	if ended, err := teamchange.Ended(ctx, tx, rid); err != nil {
		return d, err
	} else if ended {
		return d, errOnboardingEnded
	}
	if err := lockMenu(ctx, q, rid); err != nil {
		return d, err
	}
	targets, pending, err := readTargets(ctx, q, rid, id)
	if err != nil {
		return d, err
	}
	var trs []uuid.UUID
	for _, t := range pending {
		switch t.TargetType {
		case "item_revision":
			d.revisions[t.ID] = t
		case "photo_version":
			d.photos[t.ID] = t
		case "branding_revision":
			d.branding[t.ID] = t
		default: // readTargets knows no other type
			trs = append(trs, t.TargetID)
		}
	}
	entries, err := translation.Entries(ctx, tx, rid)
	if err != nil {
		return d, err
	}
	locks := trs
	for _, e := range entries {
		if e.State == translation.StateApproved {
			locks = append(locks, e.ID)
		}
	}
	if err := translation.LockRows(ctx, tx, rid, locks); err != nil {
		return d, err
	}
	rows, err := q.TranslationTargets(ctx, store.TranslationTargetsParams{RestaurantID: rid, ReviewRequestID: id})
	if err != nil {
		return d, fmt.Errorf("read review targets: %w", err)
	}
	for _, t := range rows {
		if t.Decision == "pending" {
			d.translations[t.ID] = t
		}
	}
	d.read, err = readMenu(ctx, tx, rid, d.rest, targets)
	return d, err
}

// CurrentOnboarding is the menu that waits for the restaurant's approval, nil
// when none does.
func CurrentOnboarding(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (*MenuForApproval, error) {
	q := store.New(tx)
	req, err := q.OpenOnboardingReview(ctx, rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // no approval waits
	}
	if err != nil {
		return nil, fmt.Errorf("find onboarding approval: %w", err)
	}
	rest, err := q.OnboardingRestaurant(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("load restaurant: %w", err)
	}
	targets, _, err := readTargets(ctx, q, rid, req.ID)
	if err != nil {
		return nil, err
	}
	read, err := readMenu(ctx, tx, rid, rest, targets)
	if err != nil {
		return nil, err
	}
	read.menu.Request = reviewOf(req)
	return &read.menu, nil
}

// ApproveOnboarding approves the whole menu as by, who saw the menu with hash
// menu and ticked the diet details of the versions dietary: the English first,
// then the translations and the waiting photos, the ticked details, and the end
// of onboarding, all or none. A menu that changed since is 409 content_changed.
// Details that were not ticked stay as they were. A menu with waiting photos
// needs the photo tick (photos; 422 photos_confirmed) from a person who may
// approve photos and confirm their rights (D-183). The approved menu goes live
// through live, as the first publication.
func ApproveOnboarding(ctx context.Context, tx pgx.Tx, rid, id, by uuid.UUID, menu [32]byte, dietary []Seen, photos bool,
	live livemenu.Hook, now time.Time,
) error {
	d, err := lockDecision(ctx, tx, rid, id)
	if err != nil {
		return err
	}
	if MenuHash(d.read.menu) != menu {
		return errContentChanged
	}
	// Dishes can be hidden or sold out while the approval waits.
	if NothingToShow(d.read.menu) {
		return errMenuEmpty
	}
	hasDietary, err := tenancy.ActiveMemberWith(ctx, tx, rid, by, authz.ContentDietaryAttributesSet)
	if err != nil {
		return err
	}
	shown := map[uuid.UUID]bool{}
	var waiting, pictured []MenuDish // with a waiting version; with a waiting photo
	var translated []uuid.UUID
	note := func(list []MenuTranslation) {
		for _, t := range list {
			if t.TargetID != nil {
				translated = append(translated, *t.TargetID)
			}
		}
	}
	for _, c := range d.read.menu.Categories {
		note(c.Translations)
		for _, dish := range c.Dishes {
			note(dish.Translations)
			shown[dish.Revision] = true
			if dish.TargetID != nil {
				waiting = append(waiting, dish)
			}
			if dish.Photo != nil && dish.Photo.TargetID != nil {
				pictured = append(pictured, dish)
			}
		}
	}
	for _, l := range d.read.menu.Labels {
		note(l.Translations)
	}
	note(d.read.menu.BrandingTranslations)
	look := d.read.menu.BrandingTarget != nil
	if look {
		if ok, err := tenancy.ActiveMemberWith(ctx, tx, rid, by, authz.BrandingApprove); err != nil {
			return err
		} else if !ok {
			return errBrandingCapability
		}
	}
	// A logo or cover that the live branding does not have needs the same
	// tick and capabilities as a dish's photo (D-183).
	newPicture := look && newPictures(d.read.menu.Branding, d.read.approvedBranding)
	switch {
	case len(dietary) > 0 && !hasDietary:
		return errDietaryCapability
	case slices.ContainsFunc(dietary, func(s Seen) bool { return !shown[s.Revision] }):
		return errContentChanged
	}
	if len(pictured) > 0 || newPicture {
		for _, c := range []authz.Capability{authz.PhotosApprove, authz.PhotosRightsConfirm} {
			if ok, err := tenancy.ActiveMemberWith(ctx, tx, rid, by, c); err != nil {
				return err
			} else if !ok {
				return errPhotoCapability
			}
		}
		if !photos {
			return fieldError("photos_confirmed", "required")
		}
	}

	for _, dish := range waiting {
		if _, err := Approve(ctx, tx, rid, ApproveInput{Revision: dish.Revision, SHA256: dish.SHA256,
			Approver: Approver{UserID: by, HasDietary: hasDietary}, Capacity: CapacityRestaurantApprover, Channel: ChannelReview}, now); err != nil {
			return err
		}
		// Details that did not change stay confirmed.
		prior, ok := d.read.approved[dish.ID]
		if !ok || dish.Confirmation != nil {
			continue
		}
		if carried := Carry(&prior.Content, prior.Confirmation, dish.Content); carried != nil {
			if err := SetConfirmation(ctx, tx, rid, dish.Revision, carried, false); err != nil {
				return err
			}
		}
	}
	// The branding before the translations of its words, as the English of a
	// dish before its translations.
	if look {
		if err := d.approveBranding(ctx, tx, rid, by, now); err != nil {
			return err
		}
	}
	if err := d.decideTranslations(ctx, tx, rid, by, translated, nil, now); err != nil {
		return err
	}
	if err := approveWaitingPhotos(ctx, tx, rid, id, by, pictured, now); err != nil {
		return err
	}
	for chunk := range slices.Chunk(dietary, MaxConfirmations) {
		if _, err := ConfirmDietary(ctx, tx, rid, chunk, Confirmation{By: by, At: now, Via: ViaApp}, now); err != nil {
			return err
		}
	}
	if err := d.close(ctx, tx, rid, now); err != nil {
		return err
	}
	if err := EndOnboarding(ctx, tx, rid, by, now); err != nil {
		return err
	}
	event, err := audit.Record(ctx, tx, audit.Event{Name: "onboarding.approved", RestaurantID: rid, TargetType: "review_request",
		TargetID: id, Payload: map[string]any{"revision_count": len(waiting), "translation_count": len(translated),
			"dietary_confirmed_count": len(dietary), "seconds_since_sent": sinceSent(d.req.SentAt, now),
			"photo_count": len(pictured), "branding_count": count(look)}})
	if err != nil {
		return err
	}
	// The approval is the first publication (D-143): last, as it takes the publish lock.
	return live.Changed(ctx, tx, rid, livemenu.Change{Kind: livemenu.KindFirst, Actor: teamchange.Actor{UserID: by}, EventID: event}, now)
}

func sinceSent(sent pgtype.Timestamptz, now time.Time) int64 {
	return int64(now.Sub(sent.Time).Seconds())
}

// decideTranslations decides the translation targets: approved when comments is
// nil, else sent back with the comment.
func (d onboardingDecision) decideTranslations(ctx context.Context, tx pgx.Tx, rid, by uuid.UUID, targetIDs []uuid.UUID,
	comments map[uuid.UUID]string, now time.Time,
) error {
	if len(targetIDs) == 0 {
		return nil
	}
	rows := make([]store.TranslationTargetsRow, len(targetIDs))
	decisions := make([]Decision, len(targetIDs))
	notes := make([]string, len(targetIDs))
	byLocale := map[string][]uuid.UUID{}
	locales := map[uuid.UUID]string{}
	for _, e := range d.entriesOfMenu() {
		locales[e.ID] = e.Locale
	}
	for i, id := range targetIDs {
		row := d.translations[id]
		rows[i] = row
		decisions[i] = Decision{TargetID: id, Decision: DecisionApproved, SHA256: toArray(row.TargetContentSha256)}
		if comments != nil {
			decisions[i].Decision, notes[i] = DecisionChangesRequested, comments[id]
		}
		byLocale[locales[row.TargetID]] = append(byLocale[locales[row.TargetID]], row.TargetID)
	}
	for locale, list := range byLocale {
		for chunk := range slices.Chunk(list, translation.MaxBatch) {
			if err := translation.Lock(ctx, tx, rid, locale, chunk); err != nil {
				return err
			}
		}
	}
	how := translationBatch{approver: by, decider: by, capacity: CapacityRestaurantApprover, channel: ChannelReview, approvedAt: now}
	_, err := applyTranslations(ctx, tx, rid, d.req, how, rows, decisions, notes, now)
	return err
}

// entriesOfMenu are the translations the menu shows.
func (d onboardingDecision) entriesOfMenu() []MenuTranslation {
	var out []MenuTranslation
	for _, c := range d.read.menu.Categories {
		out = append(out, c.Translations...)
		for _, dish := range c.Dishes {
			out = append(out, dish.Translations...)
		}
	}
	for _, l := range d.read.menu.Labels {
		out = append(out, l.Translations...)
	}
	return append(out, d.read.menu.BrandingTranslations...)
}

// close closes the decided approval. Translations still pending in it (their
// subject or language left the menu) go back to checked.
func (d onboardingDecision) close(ctx context.Context, tx pgx.Tx, rid uuid.UUID, now time.Time) error {
	if err := reopenTranslations(ctx, tx, rid, d.req.ID, now); err != nil {
		return err
	}
	q := store.New(tx)
	req, err := q.GetReviewRow(ctx, store.GetReviewRowParams{RestaurantID: rid, ID: d.req.ID})
	if err != nil {
		return fmt.Errorf("read review request: %w", err)
	}
	state := ReviewCompleted
	if req.ChangesRequestedCount > 0 {
		state = ReviewPartiallyCompleted
	}
	if _, err := q.CloseOnboardingReview(ctx, store.CloseOnboardingReviewParams{RestaurantID: rid, ID: req.ID, State: state, Now: ts(now)}); err != nil {
		return fmt.Errorf("close onboarding approval: %w", err)
	}
	return closedEvent(ctx, tx, rid, req.ID, state, counts{req.ApprovedCount, req.ChangesRequestedCount, req.PendingCount, req.ArchivedCount},
		timeOf(req.SentAt), now)
}

// RequestOnboardingChanges sends the menu back: the named dishes, translations
// and photos take a comment each, at least one, and the approval closes. The
// other versions and photos keep waiting, in no request, and the other
// translations are checked again. It returns who wrote or uploaded what was
// sent back, without by.
func RequestOnboardingChanges(ctx context.Context, tx pgx.Tx, rid, id, by uuid.UUID, comments []TargetComment, now time.Time) ([]uuid.UUID, error) {
	d, err := lockDecision(ctx, tx, rid, id)
	if err != nil {
		return nil, err
	}
	trimmed, err := d.validateComments(comments)
	if err != nil {
		return nil, err
	}
	var users, translations []uuid.UUID
	revisions, photos, brandings := 0, 0, 0
	for i, c := range comments {
		if b, ok := d.branding[c.TargetID]; ok {
			brandings++
			saver, err := sendBackBranding(ctx, tx, rid, id, by, b, trimmed[i], now)
			if err != nil {
				return nil, err
			}
			users = append(users, saver)
			continue
		}
		if p, ok := d.photos[c.TargetID]; ok {
			photos++
			uploader, err := sendBackPhoto(ctx, tx, rid, id, by, p, trimmed[i], now)
			if err != nil {
				return nil, err
			}
			users = append(users, uploader)
			continue
		}
		t, ok := d.revisions[c.TargetID]
		if !ok {
			translations = append(translations, c.TargetID)
			continue
		}
		revisions++
		if err := RequestChanges(ctx, tx, rid, t.TargetID, toArray(t.TargetContentSha256), Approver{UserID: by}, trimmed[i], nil, now); err != nil {
			return nil, err
		}
		editors, err := EditorsToNotify(ctx, tx, rid, t.TargetID, by)
		if err != nil {
			return nil, err
		}
		users = append(users, editors...)
	}
	if len(translations) > 0 {
		byTarget := map[uuid.UUID]string{}
		for i, c := range comments {
			byTarget[c.TargetID] = trimmed[i]
		}
		if err := d.decideTranslations(ctx, tx, rid, by, translations, byTarget, now); err != nil {
			return nil, err
		}
		list := make([]uuid.UUID, len(translations))
		for i, t := range translations {
			list[i] = d.translations[t].TargetID
		}
		editors, err := translation.Editors(ctx, tx, rid, list)
		if err != nil {
			return nil, err
		}
		for _, e := range editors {
			users = append(users, e...)
		}
	}
	if err := d.close(ctx, tx, rid, now); err != nil {
		return nil, err
	}
	slices.SortFunc(users, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	users = slices.DeleteFunc(slices.Compact(users), func(u uuid.UUID) bool { return u == by })
	return users, recordRequestEvent(ctx, tx, rid, id, "onboarding.changes_requested", map[string]any{"revision_count": revisions,
		"translation_count": len(translations), "seconds_since_sent": sinceSent(d.req.SentAt, now), "photo_count": photos,
		"branding_count": brandings})
}

// validateComments checks each comment against the pending targets and returns
// the trimmed comments.
func (d onboardingDecision) validateComments(comments []TargetComment) ([]string, error) {
	errs := map[string]string{}
	if len(comments) == 0 {
		errs["comments"] = "comments_required"
	}
	seen := map[uuid.UUID]bool{}
	out := make([]string, len(comments))
	for i, c := range comments {
		field := fmt.Sprintf("comments[%d]", i)
		_, revision := d.revisions[c.TargetID]
		_, translated := d.translations[c.TargetID]
		_, photo := d.photos[c.TargetID]
		_, look := d.branding[c.TargetID]
		if !revision && !translated && !photo && !look {
			errs[field+".target_id"] = "target_unknown"
		} else if seen[c.TargetID] {
			errs[field+".target_id"] = "target_duplicate"
		}
		seen[c.TargetID] = true
		comment, err := ValidateComment(strings.TrimSpace(c.Comment))
		if err != nil {
			var ae *apperr.Error
			if !errors.As(err, &ae) {
				return nil, err
			}
			errs[field+".comment"] = ae.Fields["comment"]
		}
		out[i] = comment
	}
	if len(errs) != 0 {
		return nil, apperr.Invalid("validation", errs)
	}
	return out, nil
}

// cancelLocked cancels a draft or sent request the caller locked.
func cancelLocked(ctx context.Context, tx pgx.Tx, cur store.ReviewRequest, now time.Time) error {
	if cur.Locale.Valid || cur.Kind == KindOnboarding {
		if err := reopenTranslations(ctx, tx, cur.RestaurantID, cur.ID, now); err != nil {
			return err
		}
	}
	if _, err := store.New(tx).CancelReviewRow(ctx, store.CancelReviewRowParams{RestaurantID: cur.RestaurantID, ID: cur.ID, Now: ts(now)}); err != nil {
		return fmt.Errorf("cancel review request: %w", err)
	}
	return closedEvent(ctx, tx, cur.RestaurantID, cur.ID, ReviewCancelled,
		counts{cur.ApprovedCount, cur.ChangesRequestedCount, cur.PendingCount, cur.ArchivedCount}, timeOf(cur.SentAt), now)
}

// lockOnboardingRequest locks the restaurant and then the onboarding approval
// id at version, for the team's cancel and assignee.
func lockOnboardingRequest(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, version int32) (store.ReviewRequest, error) {
	q := store.New(tx)
	if _, err := lockOnboarding(ctx, q, rid); err != nil {
		return store.ReviewRequest{}, err
	}
	cur, err := lockReview(ctx, q, rid, id, version)
	if err != nil {
		return store.ReviewRequest{}, err
	}
	if cur.Kind != KindOnboarding {
		return store.ReviewRequest{}, errReviewNotFound
	}
	return cur, nil
}

// CancelOnboarding takes the menu back from the restaurant, so the team can
// change it again.
func CancelOnboarding(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, version int32, now time.Time) error {
	cur, err := lockOnboardingRequest(ctx, tx, rid, id, version)
	if err != nil {
		return err
	}
	if cur.State != ReviewSent && cur.State != ReviewDraft {
		return errReviewState
	}
	return cancelLocked(ctx, tx, cur, now)
}

// AssignOnboarding changes who follows the approval up (D-40).
func AssignOnboarding(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, version int32, assignee *uuid.UUID) (ReviewRequest, error) {
	if _, err := lockOnboardingRequest(ctx, tx, rid, id, version); err != nil {
		return ReviewRequest{}, err
	}
	return UpdateReview(ctx, tx, rid, id, version, ReviewPatch{SetAssignee: true, Assignee: assignee})
}
