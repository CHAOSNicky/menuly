package content

// Review requests and the translations they hold (D-113). A request with a
// locale holds translations of that language; content calls translation to
// move them, and translation never imports content.

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/content/store"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// Decisions that set a target aside: nobody decided it.
const (
	DecisionSourceChanged = "source_changed"
	DecisionItemArchived  = "item_archived"
)

// LockTranslationRequests locks, in ID order, the sent requests with a pending
// translation target on these items or category names. A caller takes these
// locks before it locks the subjects (lock order).
func LockTranslationRequests(ctx context.Context, tx pgx.Tx, rid uuid.UUID, items, categories []uuid.UUID) ([]uuid.UUID, error) {
	got, err := store.New(tx).LockTranslationRequests(ctx, store.LockTranslationRequestsParams{RestaurantID: rid, Items: items, Categories: categories})
	if err != nil {
		return nil, fmt.Errorf("lock translation requests: %w", err)
	}
	return got, nil
}

// CheckTranslationRequests refuses with 409 in_open_review when a request not
// in locked holds these subjects: it was sent while the caller waited for them
// and cannot be locked any more. The caller holds the subjects' locks.
func CheckTranslationRequests(ctx context.Context, tx pgx.Tx, rid uuid.UUID, items, categories, locked []uuid.UUID) error {
	now, err := store.New(tx).TranslationRequestsOf(ctx, store.TranslationRequestsOfParams{RestaurantID: rid, Items: items, Categories: categories})
	if err != nil {
		return fmt.Errorf("read translation requests: %w", err)
	}
	for _, id := range now {
		if !slices.Contains(locked, id) {
			return errInOpenReview
		}
	}
	return nil
}

// SetAsideTranslations sets aside, with decision DecisionSourceChanged or
// DecisionItemArchived, the pending targets of sent requests on these
// translations; the requests' counts follow, and a finished request closes.
// locked are the requests the caller locked.
func SetAsideTranslations(ctx context.Context, tx pgx.Tx, rid uuid.UUID, ids, locked []uuid.UUID, decision string, now time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	set, err := store.New(tx).SetAsideTranslationTargets(ctx, store.SetAsideTranslationTargetsParams{RestaurantID: rid, Ids: ids, Decision: decision, Now: ts(now)})
	if err != nil {
		return fmt.Errorf("set aside translation targets: %w", err)
	}
	return countSetAside(ctx, tx, rid, set, locked, now)
}

// outdateTranslations marks the translations of item outdated when the newly
// approved revision rev has other English than they were written for (D-111).
func outdateTranslations(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID, rev revision, locked []uuid.UUID, now time.Time) error {
	c := rev.Content
	source := translation.SourceHash(translation.Text{Name: c.NameEN, Description: c.DescriptionEN, Ingredients: c.IngredientsEN, Portion: c.PortionEN})
	waiting, err := translation.MarkOutdated(ctx, tx, rid, translation.Subject{Type: translation.SubjectItem, ID: item}, source, &rev.ID, now)
	if err != nil {
		return err
	}
	return SetAsideTranslations(ctx, tx, rid, waiting, locked, DecisionSourceChanged, now)
}
