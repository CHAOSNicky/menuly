package translation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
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

// Review requests of one language (D-113). content holds the requests and calls
// these functions; it takes the request locks before them.

// Sent is a translation that entered a review request: the hash the restaurant
// is asked to decide and the type of its review target.
type Sent struct {
	SHA256     [32]byte
	TargetType string
}

// Send moves checked translations of locale to awaiting approval. One that is
// not checked is a validation error on translation_ids[i]; one of another
// restaurant or language, or of a label that went out of use, is not found.
func Send(ctx context.Context, tx pgx.Tx, rid uuid.UUID, locale string, list []uuid.UUID, now time.Time) (map[uuid.UUID]Sent, error) {
	q := store.New(tx)
	seen := make([]Seen, len(list))
	for i, id := range list {
		seen[i] = Seen{ID: id}
	}
	b, err := lockBatch(ctx, tx, rid, locale, seen, withUse)
	if err != nil {
		return nil, err
	}
	unchecked := map[string]string{}
	for i, row := range b.rows {
		if row.State != StateChecked {
			unchecked[fmt.Sprintf("translation_ids[%d]", i)] = "translation_not_checked"
		}
	}
	if len(unchecked) != 0 {
		return nil, apperr.Invalid("validation", unchecked)
	}
	out := make(map[uuid.UUID]Sent, len(b.rows))
	for _, row := range b.rows {
		if _, err := b.current(row); err != nil {
			return nil, err
		}
		if err := q.MarkSent(ctx, store.MarkSentParams{RestaurantID: rid, ID: row.ID, Now: stamp(now)}); err != nil {
			return nil, fmt.Errorf("send the translation: %w", err)
		}
		if err := record(ctx, tx, "translation.state_changed", row, row.State, StateAwaitingApproval); err != nil {
			return nil, err
		}
		out[row.ID] = Sent{SHA256: Hash(row.ContentSha256), TargetType: targetType(row.SubjectType)}
	}
	return out, nil
}

// Lock locks, in the lock order, the subjects and then the translations that a
// decision names, before any of them is read.
func Lock(ctx context.Context, tx pgx.Tx, rid uuid.UUID, locale string, list []uuid.UUID) error {
	seen := make([]Seen, len(list))
	for i, id := range list {
		seen[i] = Seen{ID: id}
	}
	_, err := lockBatch(ctx, tx, rid, locale, seen, withEnglish)
	return err
}

// waiting locks the translation id, which must await approval with the text of
// hash sha.
func waiting(ctx context.Context, q *store.Queries, rid, id uuid.UUID, sha [32]byte) (store.Translation, error) {
	row, err := q.LockTranslationByID(ctx, store.LockTranslationByIDParams{RestaurantID: rid, ID: id})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return row, errNotFound
	case err != nil:
		return row, fmt.Errorf("load the translation: %w", err)
	case row.State != StateAwaitingApproval:
		return row, errTranslationState
	case Hash(row.ContentSha256) != sha:
		return row, errContentChanged
	}
	return row, nil
}

// Approve approves a waiting translation that was written for the approved
// English. The caller holds Lock.
func Approve(ctx context.Context, tx pgx.Tx, rid uuid.UUID, in ApproveInput, now time.Time) (uuid.UUID, error) {
	q := store.New(tx)
	row, err := waiting(ctx, q, rid, in.ID, in.SHA256)
	if err != nil {
		return uuid.Nil, err
	}
	var items, categories []uuid.UUID
	var labels []string
	switch row.SubjectType {
	case SubjectItem:
		items = []uuid.UUID{row.ItemID.UUID}
	case SubjectCategory:
		categories = []uuid.UUID{row.CategoryID.UUID}
	default:
		labels = []string{row.LabelText.String}
	}
	sources, err := readSources(ctx, q, rid, items, categories, labels, false, false)
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := (batch{sources: sources}).current(row); err != nil {
		return uuid.Nil, err
	}
	return approveRow(ctx, tx, row, in, now)
}

// RequestChanges sends a waiting translation back with the decider's comment.
// The caller holds Lock.
func RequestChanges(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, sha [32]byte, comment string, now time.Time) error {
	q := store.New(tx)
	row, err := waiting(ctx, q, rid, id, sha)
	if err != nil {
		return err
	}
	if err := q.MarkChangesRequested(ctx, store.MarkChangesRequestedParams{RestaurantID: rid, ID: id, Comment: comment, Now: stamp(now)}); err != nil {
		return fmt.Errorf("request changes of the translation: %w", err)
	}
	return record(ctx, tx, "translation.state_changed", row, row.State, StateChangesRequested)
}

// Reopen returns the waiting translations of list to checked, as a cancelled
// request does.
func Reopen(ctx context.Context, tx pgx.Tx, rid uuid.UUID, list []uuid.UUID, now time.Time) error {
	q := store.New(tx)
	rows, err := q.LockTranslationRows(ctx, store.LockTranslationRowsParams{RestaurantID: rid, Ids: list})
	if err != nil {
		return fmt.Errorf("lock the translations: %w", err)
	}
	for _, row := range rows {
		if row.State != StateAwaitingApproval {
			continue
		}
		if err := move(ctx, tx, row, StateChecked, now); err != nil {
			return err
		}
	}
	return nil
}

// SourceEdited records, in the transaction that saves the team's draft of a
// dish's English while the menu is being prepared, that the English is now
// source: a checked translation written for other words is a draft again. An
// approved one stays as it is, since what is live did not change (D-161).
func SourceEdited(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID, source [32]byte, now time.Time) error {
	q := store.New(tx)
	rows, err := q.CheckedOfOtherSource(ctx, store.CheckedOfOtherSourceParams{RestaurantID: rid, ItemID: item, SourceSha256: source[:]})
	if err != nil {
		return fmt.Errorf("load the translations of the edited English: %w", err)
	}
	for _, row := range rows {
		if err := q.ReturnTranslationToDraft(ctx, store.ReturnTranslationToDraftParams{RestaurantID: rid, ID: row.ID, Now: stamp(now)}); err != nil {
			return fmt.Errorf("return the translation to draft: %w", err)
		}
		if err := record(ctx, tx, "translation.state_changed", row, row.State, StateDraft); err != nil {
			return err
		}
	}
	return nil
}

// Editors returns who wrote each translation of list.
func Editors(ctx context.Context, tx pgx.Tx, rid uuid.UUID, list []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	rows, err := store.New(tx).TranslationRows(ctx, store.TranslationRowsParams{RestaurantID: rid, Ids: list})
	if err != nil {
		return nil, fmt.Errorf("load the translations: %w", err)
	}
	out := make(map[uuid.UUID][]uuid.UUID, len(rows))
	for _, r := range rows {
		out[r.ID] = r.Editors
	}
	return out, nil
}

// Proposal is a translation as a review request shows it: the current English of
// its subject, the live translation it would replace and the proposed text.
type Proposal struct {
	SubjectType string
	Source      Text
	Live        *Text
	Text        Text
	SHA256      [32]byte
}

// Proposals reads the translations of list, of one language, with a fixed number
// of queries. The English of an archived item or category is empty.
func Proposals(ctx context.Context, tx pgx.Tx, rid uuid.UUID, locale string, wanted []uuid.UUID) (map[uuid.UUID]Proposal, error) {
	q := store.New(tx)
	rows, err := q.TranslationRows(ctx, store.TranslationRowsParams{RestaurantID: rid, Ids: wanted})
	if err != nil {
		return nil, fmt.Errorf("load the translations: %w", err)
	}
	var items, categories []uuid.UUID
	var labels, keys []string
	for _, r := range rows {
		keys = append(keys, r.SubjectKey.String)
		switch r.SubjectType {
		case SubjectItem:
			items = append(items, r.ItemID.UUID)
		case SubjectCategory:
			categories = append(categories, r.CategoryID.UUID)
		default:
			labels = append(labels, r.LabelText.String)
		}
	}
	sources, err := readSources(ctx, q, rid, items, categories, labels, false, false)
	if err != nil {
		return nil, err
	}
	live, err := q.LiveOfSubjects(ctx, store.LiveOfSubjectsParams{RestaurantID: rid, Locale: locale, SubjectKeys: keys})
	if err != nil {
		return nil, fmt.Errorf("load the live translations: %w", err)
	}
	liveOf := make(map[subjectKey]store.Translation, len(live))
	for _, r := range live {
		liveOf[keyOf(r)] = r
	}
	out := make(map[uuid.UUID]Proposal, len(rows))
	for _, r := range rows {
		p := Proposal{SubjectType: r.SubjectType, Source: sources[keyOf(r)].text, Text: textOf(r), SHA256: Hash(r.ContentSha256)}
		p.Source.Ingredients = list(p.Source.Ingredients)
		if l, ok := liveOf[keyOf(r)]; ok && l.ID != r.ID {
			t := textOf(l)
			p.Live = &t
		}
		out[r.ID] = p
	}
	return out, nil
}
