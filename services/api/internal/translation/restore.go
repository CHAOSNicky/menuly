package translation

// The translations of an earlier version of the live menu, put back (D-197).

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/translation/store"
)

// choice is a subject in one language.
type choice struct {
	subjectKey
	locale string
}

// Restore makes the translations of the languages on rid's menu read as they did
// in a version, for the English of now; held are the version's rows. For each
// subject and language it takes the chosen translation (choose), so that
// English shows where there is none. What differs from the live translation is
// stored again, approved by by on the request. Open drafts stay. The caller
// holds the restaurant row, and the English is already the version's.
func Restore(ctx context.Context, tx pgx.Tx, rid, by, request uuid.UUID, held []uuid.UUID, now time.Time) error {
	q := store.New(tx)
	enabled, err := enabledLocales(ctx, q, rid)
	if err != nil {
		return err
	}
	english, err := sources(ctx, q, rid, false)
	if err != nil {
		return err
	}
	want, err := choose(ctx, q, rid, english, enabled, held)
	if err != nil {
		return err
	}

	live, err := q.LiveTranslations(ctx, rid)
	if err != nil {
		return fmt.Errorf("load the live translations: %w", err)
	}
	has := make(map[choice]store.Translation, len(live))
	for _, r := range live {
		has[choice{keyOf(r), r.Locale}] = r
	}
	for k, r := range want {
		old, ok := has[k]
		if ok && old.State == StateApproved && bytes.Equal(old.SourceSha256, r.SourceSha256) &&
			bytes.Equal(old.ContentSha256, r.ContentSha256) {
			continue
		}
		if ok {
			if err := move(ctx, tx, old, StateSuperseded, now); err != nil {
				return err
			}
		}
		if err := copyApproved(ctx, tx, r, by, request, now); err != nil {
			return err
		}
	}
	return nil
}

// Chosen are the translations Restore would leave a menu with, for a version's
// preview: english is the English of the version's subjects, languages the ones
// the menu shows.
func Chosen(ctx context.Context, tx pgx.Tx, rid uuid.UUID, english map[Subject]Text, languages []string,
	held []uuid.UUID,
) ([]Published, error) {
	hashes := make(map[subjectKey][32]byte, len(english))
	for s, text := range english {
		hashes[subjectKey{s.Type, s.key()}] = SourceHash(text)
	}
	chosen, err := choose(ctx, store.New(tx), rid, hashes, languages, held)
	if err != nil {
		return nil, err
	}
	out := make([]Published, 0, len(chosen))
	for _, r := range chosen {
		out = append(out, published(r))
	}
	return out, nil
}

// choose picks what a menu with this English reads with after going back to a
// version, for each subject in each of the languages: the version's own
// translation (held are its rows), else the newest one ever approved, in both
// only one written for exactly this English, else none.
func choose(ctx context.Context, q *store.Queries, rid uuid.UUID, english map[subjectKey][32]byte, languages []string,
	held []uuid.UUID,
) (map[choice]store.Translation, error) {
	locales := slices.DeleteFunc(slices.Clone(languages), func(l string) bool { return !slices.Contains(Locales, l) })
	want := map[choice]store.Translation{}
	if len(locales) == 0 {
		return want, nil
	}
	offer := func(rows []store.Translation) {
		for _, r := range rows {
			k := choice{keyOf(r), r.Locale}
			if hash, ok := english[k.subjectKey]; ok && slices.Contains(locales, k.locale) && bytes.Equal(r.SourceSha256, hash[:]) {
				want[k] = r
			}
		}
	}
	ever, err := q.EverApproved(ctx, store.EverApprovedParams{RestaurantID: rid, Locales: locales})
	if err != nil {
		return nil, fmt.Errorf("load the approved translations: %w", err)
	}
	offer(ever) // the latest approval last
	versions, err := q.TranslationRows(ctx, store.TranslationRowsParams{RestaurantID: rid, Ids: held})
	if err != nil {
		return nil, fmt.Errorf("load the translations of the version: %w", err)
	}
	offer(versions)
	return want, nil
}

// copyApproved stores the text of r again as an approved row: a row never
// returns to life, so what was approved stays as it was.
func copyApproved(ctx context.Context, tx pgx.Tx, r store.Translation, by, request uuid.UUID, now time.Time) error {
	row, err := insert(ctx, tx, store.InsertTranslationParams{ID: ids.New(), RestaurantID: r.RestaurantID, Locale: r.Locale,
		SubjectType: r.SubjectType, ItemID: r.ItemID, CategoryID: r.CategoryID, LabelText: r.LabelText,
		SourceRevisionID: r.SourceRevisionID, SourceSha256: r.SourceSha256, Name: r.Name, Description: r.Description,
		Ingredients: r.Ingredients, Portion: r.Portion, Origin: r.Origin, ContentSha256: r.ContentSha256, State: StateApproved,
		Editors: r.Editors, CheckedBy: uuid.NullUUID{UUID: by, Valid: true}, CheckedAt: stamp(now), CreatedBy: by, Now: stamp(now)})
	if err != nil {
		return err
	}
	_, err = recordApproval(ctx, tx, row, ApproveInput{ID: row.ID, SHA256: Hash(row.ContentSha256), Approver: by,
		Capacity: capacityOnRequest, Channel: channelSaveAndApprove, ApprovedAt: now, ChangeRequest: &request}, now)
	return err
}
