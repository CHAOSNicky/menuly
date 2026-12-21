package translation

// The language selection (D-51, D-112): for each language, whether the
// restaurant or Menuly approves its translations, and how far the translation
// of the menu has come.
//
// Every path locks in this order: the restaurant row, then review requests,
// categories, items and translations, each by ascending ID.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/translation/store"
)

// Who approves a language.
const (
	ApproverRestaurant = "restaurant"
	ApproverMenuly     = "menuly_team"
)

var approverKinds = []string{ApproverRestaurant, ApproverMenuly}

// ErrVersionConflict is a change made from a value that is no longer current.
var ErrVersionConflict = apperr.New(apperr.Conflict, "version_conflict", "This was changed since you opened it; reload and try again.")

var errUnknownLocale = apperr.New(apperr.NotFound, "not_found", "Not found.")

// Language is one language of a restaurant and the progress of its translation.
// Total counts the subjects that can be translated: items with approved English,
// categories and custom price labels, none of them archived. The other counts
// cover the same subjects. A subject can be both approved and waiting.
type Language struct {
	Locale   string `json:"locale"`
	Approver string `json:"approver"`
	Total    int    `json:"total"`
	Approved int    `json:"approved"` // approved and of the current English
	Outdated int    `json:"outdated"` // marked outdated, or approved for English that has changed
	Waiting  int    `json:"waiting"`  // awaiting approval
	Missing  int    `json:"missing"`  // neither an open nor a live translation
}

// ApproverOf returns who approves locale for restaurant rid: Menuly unless the
// restaurant selected the language (D-112).
func ApproverOf(ctx context.Context, tx pgx.Tx, rid uuid.UUID, locale string) (string, error) {
	kind, err := store.New(tx).ApproverKind(ctx, store.ApproverKindParams{RestaurantID: rid, Locale: locale})
	if errors.Is(err, pgx.ErrNoRows) {
		return ApproverMenuly, nil
	}
	if err != nil {
		return "", fmt.Errorf("load the approver of %s: %w", locale, err)
	}
	return kind, nil
}

// LockApprover is ApproverOf with the selection held until tx ends.
func LockApprover(ctx context.Context, tx pgx.Tx, rid uuid.UUID, locale string) (string, error) {
	if _, err := store.New(tx).RestaurantForShare(ctx, rid); err != nil {
		return "", fmt.Errorf("lock the restaurant: %w", err)
	}
	return ApproverOf(ctx, tx, rid, locale)
}

// SetApprover changes who approves locale from `from` to `to`, by user by. It
// is ErrVersionConflict when from is not the current value; setting the current
// value changes and records nothing.
func SetApprover(ctx context.Context, tx pgx.Tx, rid, by uuid.UUID, locale, from, to string, now time.Time) error {
	if !slices.Contains(Locales, locale) {
		return errUnknownLocale
	}
	fields := map[string]string{}
	if !slices.Contains(approverKinds, from) {
		fields["from"] = "invalid"
	}
	if !slices.Contains(approverKinds, to) {
		fields["approver"] = "invalid"
	}
	if len(fields) > 0 {
		return apperr.Invalid("validation", fields)
	}
	q := store.New(tx)
	if _, err := q.RestaurantForUpdate(ctx, rid); err != nil {
		return fmt.Errorf("lock the restaurant: %w", err)
	}
	current, err := ApproverOf(ctx, tx, rid, locale)
	if err != nil {
		return err
	}
	if from != current {
		return ErrVersionConflict
	}
	if to == current {
		return nil
	}
	if err := q.SaveApprover(ctx, store.SaveApproverParams{RestaurantID: rid, Locale: locale, ApproverKind: to, SetBy: by, SetAt: pgtype.Timestamptz{Time: now, Valid: true}}); err != nil {
		return fmt.Errorf("save the approver of %s: %w", locale, err)
	}
	_, err = audit.Record(ctx, tx, audit.Event{Name: "restaurant.language_approver_changed", RestaurantID: rid, TargetType: "restaurant", TargetID: rid,
		Payload: map[string]any{"locale": locale, "from": current, "to": to}})
	return err
}

// subject identifies what a translation translates: an item or a category by
// its ID, a custom price label by its text.
type subject struct{ kind, key string }

// sources returns the hash of the current English of every subject of rid.
func sources(ctx context.Context, q *store.Queries, rid uuid.UUID) (map[subject][32]byte, error) {
	items, err := q.ItemSources(ctx, rid)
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
	out := make(map[subject][32]byte, len(items)+len(categories)+len(labels))
	for _, i := range items {
		out[subject{SubjectItem, i.ID.String()}] = SourceHash(Text{Name: i.NameEn, Description: i.DescriptionEn.String,
			Ingredients: i.IngredientsEn, Portion: i.PortionEn.String})
	}
	for _, c := range categories {
		out[subject{SubjectCategory, c.ID.String()}] = SourceHash(Text{Name: c.NameEn})
	}
	for _, l := range labels {
		out[subject{SubjectLabel, l}] = SourceHash(Text{Name: l})
	}
	return out, nil
}

// Languages returns every language of restaurant rid with its approver and
// progress.
func Languages(ctx context.Context, tx pgx.Tx, rid uuid.UUID) ([]Language, error) {
	q := store.New(tx)
	approvers, err := q.Approvers(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("load the language selection: %w", err)
	}
	current, err := sources(ctx, q, rid)
	if err != nil {
		return nil, err
	}
	rows, err := q.CurrentTranslations(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("load the translations: %w", err)
	}
	out := make([]Language, len(Locales))
	for i, locale := range Locales {
		l := Language{Locale: locale, Approver: ApproverMenuly, Total: len(current)}
		for _, a := range approvers {
			if a.Locale == locale {
				l.Approver = a.ApproverKind
			}
		}
		translated := map[subject]bool{}
		for _, r := range rows {
			s := subject{r.SubjectType, r.SubjectKey}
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
