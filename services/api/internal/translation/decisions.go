package translation

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/translation/store"
)

// key is the value of the translations table's subject_key for s.
func (s Subject) key() string {
	if s.Type == SubjectLabel {
		return s.Label
	}
	return s.ID.String()
}

// MarkOutdated records, in the transaction that changes the English of s, that
// its English is now source (D-17, D-111). Of the translations written for
// other words, an approved one becomes outdated and a checked or waiting one is
// a draft again; drafts and rows with changes requested stay as they are. It
// returns the rows that were waiting for approval: their review targets are
// still pending. sourceRevision is the item's new approved revision, nil for a
// category name. The caller holds the locks of the requests and of the subject.
func MarkOutdated(ctx context.Context, tx pgx.Tx, rid uuid.UUID, s Subject, source [32]byte, sourceRevision *uuid.UUID, now time.Time) ([]uuid.UUID, error) {
	q := store.New(tx)
	rows, err := q.TranslationsOfOtherSource(ctx, store.TranslationsOfOtherSourceParams{RestaurantID: rid, SubjectType: s.Type, SubjectKey: s.key(), SourceSha256: source[:]})
	if err != nil {
		return nil, fmt.Errorf("load the translations of the changed English: %w", err)
	}
	var revision any
	if sourceRevision != nil {
		revision = sourceRevision.String()
	}
	var waiting []uuid.UUID
	for _, row := range rows {
		if row.State == StateApproved {
			if err := q.SetTranslationState(ctx, store.SetTranslationStateParams{RestaurantID: rid, ID: row.ID, State: StateOutdated, Now: stamp(now)}); err != nil {
				return nil, fmt.Errorf("mark the translation outdated: %w", err)
			}
			if _, err := audit.Record(ctx, tx, audit.Event{Name: "translation.marked_outdated", RestaurantID: rid, TargetType: "translation", TargetID: row.ID,
				Payload: map[string]any{"locale": row.Locale, "subject_type": row.SubjectType, "source_revision_id": revision}}); err != nil {
				return nil, err
			}
			continue
		}
		if err := q.ReturnTranslationToDraft(ctx, store.ReturnTranslationToDraftParams{RestaurantID: rid, ID: row.ID, Now: stamp(now)}); err != nil {
			return nil, fmt.Errorf("return the translation to draft: %w", err)
		}
		if err := record(ctx, tx, "translation.state_changed", row, row.State, StateDraft); err != nil {
			return nil, err
		}
		if row.State == StateAwaitingApproval {
			waiting = append(waiting, row.ID)
		}
	}
	return waiting, nil
}

// Awaiting returns the translations of s that wait for approval.
func Awaiting(ctx context.Context, tx pgx.Tx, rid uuid.UUID, s Subject) ([]uuid.UUID, error) {
	ids, err := store.New(tx).AwaitingOfSubject(ctx, store.AwaitingOfSubjectParams{RestaurantID: rid, SubjectType: s.Type, SubjectKey: s.key()})
	if err != nil {
		return nil, fmt.Errorf("load the waiting translations: %w", err)
	}
	return ids, nil
}
