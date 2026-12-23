package translation

// What the approval of the whole menu (content, D-143) reads and locks.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/translation/store"
)

// Entry is an open or approved translation row: its subject, the hash of the
// English it was written for and the hash of its own text.
type Entry struct {
	ID            uuid.UUID
	Locale, State string
	Subject       Subject
	SourceSHA256  [32]byte
	SHA256        [32]byte
	Text          Text
}

// Entries lists every open and approved row of the restaurant, in ID order.
func Entries(ctx context.Context, tx pgx.Tx, rid uuid.UUID) ([]Entry, error) {
	rows, err := store.New(tx).OpenAndApproved(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("list translations: %w", err)
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = Entry{ID: r.ID, Locale: r.Locale, State: r.State,
			Subject:      Subject{Type: r.SubjectType, ID: subjectID(r), Label: r.LabelText.String},
			SourceSHA256: Hash(r.SourceSha256), SHA256: Hash(r.ContentSha256),
			Text: itemText(r.Name.String, r.Description, r.Ingredients, r.Portion)}
	}
	return out, nil
}

// LockRows locks the rows of list, in ID order.
func LockRows(ctx context.Context, tx pgx.Tx, rid uuid.UUID, list []uuid.UUID) error {
	if _, err := store.New(tx).LockTranslationRows(ctx, store.LockTranslationRowsParams{RestaurantID: rid, Ids: list}); err != nil {
		return fmt.Errorf("lock the translations: %w", err)
	}
	return nil
}
