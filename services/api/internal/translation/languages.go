package translation

// The languages a restaurant's menu shows (D-120) and how far the translation
// of the menu has come.
//
// Every path locks in this order: the restaurant row, then review requests,
// categories, items and translations, each by ascending ID.

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/translation/store"
)

// allLocales are the languages a menu can show, in their order.
var allLocales = []string{"en", "kn", "hi", "ta"}

// ErrVersionConflict is a change made from a value that is no longer current.
var ErrVersionConflict = apperr.New(apperr.Conflict, "version_conflict", "This was changed since you opened it; reload and try again.")

var errUnknownLocale = apperr.New(apperr.NotFound, "not_found", "Not found.")

// Language is one translation language of a restaurant, whether the menu shows
// it and the progress of its translation. Total counts the subjects that can be
// translated: items with English, categories and custom price labels, none of
// them archived, and the restaurant once it has branding. The other counts cover the same subjects. A subject can be
// both approved and waiting.
type Language struct {
	Locale   string `json:"locale"`
	Enabled  bool   `json:"enabled"`
	Total    int    `json:"total"`
	Approved int    `json:"approved"` // approved and of the current English
	Outdated int    `json:"outdated"` // marked outdated, or approved for English that has changed
	Waiting  int    `json:"waiting"`  // awaiting approval
	Missing  int    `json:"missing"`  // neither an open nor a live translation
}

// preparing reports whether a translator reads a menu that is still being
// prepared: the team, until the onboarding approval. The English to translate
// is then the open version of a dish, else the approved one (D-161). Otherwise,
// and always for the restaurant, it is the approved English (D-111).
func preparing(ctx context.Context, tx pgx.Tx, rid uuid.UUID, team bool) (bool, error) {
	if !team {
		return false, nil
	}
	ended, err := teamchange.Ended(ctx, tx, rid)
	return !ended, err
}

// liveAtOnce reports whether what a saves is approved with the save: the
// restaurant's own always (D-202), the team's after onboarding (D-144). It is
// the other side of preparing.
func liveAtOnce(pass teamchange.Pass, a teamchange.Actor) bool {
	return pass.Ended || !a.Internal
}

func enabledLocales(ctx context.Context, q *store.Queries, rid uuid.UUID) ([]string, error) {
	enabled, err := q.EnabledLocales(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("load the menu languages: %w", err)
	}
	return enabled, nil
}

// inOrder is the languages of list, each once, in their order.
func inOrder(list []string) []string {
	out := []string{}
	for _, l := range allLocales {
		if slices.Contains(list, l) {
			out = append(out, l)
		}
	}
	return out
}

// SetEnabled changes the languages the menu of rid shows from `from` to `to`.
// English is always one of them. It is ErrVersionConflict when from is not the
// current selection. It returns the recorded event, the zero ID when nothing
// changed. A language switched off keeps its translations.
func SetEnabled(ctx context.Context, tx pgx.Tx, rid uuid.UUID, from, to []string) (uuid.UUID, error) {
	want := inOrder(to)
	switch {
	case !slices.Contains(to, "en"):
		return uuid.Nil, apperr.Invalid("validation", map[string]string{"enabled": "english_required"})
	case len(want) != len(to): // a code twice, or one that is not a language
		return uuid.Nil, apperr.Invalid("validation", map[string]string{"enabled": "invalid"})
	}
	q := store.New(tx)
	current, err := q.EnabledLocalesForUpdate(ctx, rid)
	if err != nil {
		return uuid.Nil, fmt.Errorf("lock the restaurant: %w", err)
	}
	current = inOrder(current)
	if !slices.Equal(inOrder(from), current) {
		return uuid.Nil, ErrVersionConflict
	}
	if slices.Equal(want, current) {
		return uuid.Nil, nil
	}
	if err := q.SetEnabledLocales(ctx, store.SetEnabledLocalesParams{ID: rid, EnabledLocales: want}); err != nil {
		return uuid.Nil, fmt.Errorf("save the menu languages: %w", err)
	}
	return audit.Record(ctx, tx, audit.Event{Name: "restaurant.languages_changed", RestaurantID: rid, TargetType: "restaurant", TargetID: rid,
		Payload: map[string]any{"from": current, "to": want}})
}

// subjectKey identifies a subject as the translations table does: an item or a
// category by its ID, a custom price label by its text, the restaurant by the
// restaurant's ID.
type subjectKey struct{ kind, key string }

// sources returns the hash of the current English of every subject of rid; with
// drafts, a dish's open version counts (preparing).
func sources(ctx context.Context, q *store.Queries, rid uuid.UUID, drafts bool) (map[subjectKey][32]byte, error) {
	items, err := q.ItemSources(ctx, store.ItemSourcesParams{RestaurantID: rid, Drafts: drafts})
	if err != nil {
		return nil, fmt.Errorf("load the items' English: %w", err)
	}
	categories, err := q.CategorySources(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("load the categories' English: %w", err)
	}
	labels, err := q.LabelSources(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("load the price labels: %w", err)
	}
	out := make(map[subjectKey][32]byte, len(items)+len(categories)+len(labels))
	for _, i := range items {
		out[subjectKey{SubjectItem, i.ID.String()}] = SourceHash(itemText(i.NameEn, i.DescriptionEn, i.IngredientsEn, i.PortionEn))
	}
	for _, c := range categories {
		out[subjectKey{SubjectCategory, c.ID.String()}] = SourceHash(Text{Name: c.NameEn})
	}
	for _, l := range labels {
		out[subjectKey{SubjectLabel, l}] = SourceHash(Text{Name: l})
	}
	if s, ok, err := restaurantSource(ctx, q, rid, drafts); err != nil {
		return nil, err
	} else if ok {
		out[subjectKey{SubjectRestaurant, rid.String()}] = s.hash
	}
	return out, nil
}

// Languages returns every translation language of restaurant rid with its
// progress, against the English that a translates.
func Languages(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor) ([]Language, error) {
	q := store.New(tx)
	enabled, err := enabledLocales(ctx, q, rid)
	if err != nil {
		return nil, err
	}
	drafts, err := preparing(ctx, tx, rid, a.Internal)
	if err != nil {
		return nil, err
	}
	current, err := sources(ctx, q, rid, drafts)
	if err != nil {
		return nil, err
	}
	rows, err := q.CurrentTranslations(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("load the translations: %w", err)
	}
	out := make([]Language, len(Locales))
	for i, locale := range Locales {
		l := Language{Locale: locale, Enabled: slices.Contains(enabled, locale), Total: len(current)}
		translated := map[subjectKey]bool{}
		for _, r := range rows {
			s := subjectKey{r.SubjectType, r.SubjectKey}
			source, ok := current[s]
			if r.Locale != locale || !ok {
				continue
			}
			translated[s] = true
			switch {
			case r.State == StateApproved && slices.Equal(r.SourceSha256, source[:]):
				l.Approved++
			case r.State == StateApproved, r.State == StateOutdated:
				l.Outdated++
			case r.State == StateAwaitingApproval:
				l.Waiting++
			}
		}
		l.Missing = l.Total - len(translated)
		out[i] = l
	}
	return out, nil
}
