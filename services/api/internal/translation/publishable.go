package translation

import (
	"bytes"
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/translation/store"
)

// Published is one translation that a publication may freeze.
type Published struct {
	ID      uuid.UUID
	Locale  string
	Subject Subject
	Text    Text
}

// Publishable returns the translations of rid that are approved, in a language
// the menu shows, and written for the approved English of a subject that is
// still on the menu. Anything else shows English (D-18). The state alone is not enough: a release that does not
// know translations may have changed the English without marking them.
func Publishable(ctx context.Context, tx pgx.Tx, rid uuid.UUID) ([]Published, error) {
	q := store.New(tx)
	current, err := sources(ctx, q, rid, false)
	if err != nil {
		return nil, err
	}
	enabled, err := enabledLocales(ctx, q, rid)
	if err != nil {
		return nil, err
	}
	rows, err := q.ApprovedTranslations(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("load the approved translations: %w", err)
	}
	var out []Published
	for _, r := range rows {
		source, ok := current[subjectKey{r.SubjectType, r.SubjectKey.String}]
		if !ok || !bytes.Equal(source[:], r.SourceSha256) || !slices.Contains(enabled, r.Locale) {
			continue
		}
		out = append(out, published(r))
	}
	return out, nil
}

// ByID returns the translations of rid with these IDs, whatever their state:
// those a version of the live menu holds. An approved text never changes.
func ByID(ctx context.Context, tx pgx.Tx, rid uuid.UUID, list []uuid.UUID) ([]Published, error) {
	rows, err := store.New(tx).TranslationRows(ctx, store.TranslationRowsParams{RestaurantID: rid, Ids: list})
	if err != nil {
		return nil, fmt.Errorf("load the translations: %w", err)
	}
	out := make([]Published, len(rows))
	for i, r := range rows {
		out[i] = published(r)
	}
	return out, nil
}

func published(r store.Translation) Published {
	return Published{ID: r.ID, Locale: r.Locale,
		Subject: Subject{Type: r.SubjectType, ID: subjectID(r), Label: r.LabelText.String},
		Text:    itemText(r.Name.String, r.Description, r.Ingredients, r.Portion)}
}

// subjectID is the item or category of a row, the restaurant for its own row,
// the zero ID for a label.
func subjectID(r store.Translation) uuid.UUID {
	switch {
	case r.ItemID.Valid:
		return r.ItemID.UUID
	case r.SubjectType == SubjectRestaurant:
		return r.RestaurantID
	}
	return r.CategoryID.UUID
}
