package content

// What the first publication needs of the menu (D-42, D-116, D-143): the
// approved menu as Publish would put it live, what is not on it yet, the locks
// of a Publish and the end of onboarding, which the onboarding approval and a
// Publish both reach.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/branding"
	"github.com/chaosnicky/menuly/services/api/internal/content/store"
)

// ApprovedMenu is the menu of rid with its approved content only: the approved
// version of each dish with its approved photo, the approved branding and the
// approved translations of them, with today's prices and marks. A dish without
// an approved version is not in it. It has no review request and no targets.
func ApprovedMenu(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (MenuForApproval, error) {
	rest, err := store.New(tx).OnboardingRestaurant(ctx, rid)
	if err != nil {
		return MenuForApproval{}, fmt.Errorf("load restaurant: %w", err)
	}
	// A request without targets: everything shown is what is approved.
	read, err := readMenu(ctx, tx, rid, rest, &menuTargets{})
	if err != nil {
		return MenuForApproval{}, err
	}
	// The price labels of dishes that are not in it are not in it either.
	used := map[string]bool{}
	for _, c := range read.menu.Categories {
		for _, d := range c.Dishes {
			for _, p := range d.Prices {
				if p.LabelCustom != nil {
					used[*p.LabelCustom] = true
				}
			}
		}
	}
	read.menu.Labels = slices.DeleteFunc(read.menu.Labels, func(l MenuLabel) bool { return !used[l.Label] })
	return read.menu, nil
}

// PublishStanding is where a restaurant stands before a Publish.
type PublishStanding struct {
	Approved bool // onboarding has ended: its end is recorded
	Waiting  bool // a menu waits for the restaurant's approval
}

// LockForPublish takes the restaurant row, then the menu, the categories and the
// dishes, in the lock order, so that the menu a Publish compares is the menu it
// puts live.
func LockForPublish(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (PublishStanding, error) {
	q := store.New(tx)
	rest, err := lockOnboarding(ctx, q, rid)
	if err != nil {
		return PublishStanding{}, err
	}
	out := PublishStanding{Approved: rest.OnboardingApprovedAt.Valid}
	if out.Waiting, err = ApprovalWaits(ctx, tx, rid); err != nil {
		return PublishStanding{}, err
	}
	return out, lockMenu(ctx, q, rid)
}

// ApprovalWaits says whether a menu of rid waits for the restaurant's approval.
func ApprovalWaits(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (bool, error) {
	_, err := store.New(tx).OpenOnboardingReview(ctx, rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find onboarding approval: %w", err)
	}
	return true, nil
}

// EndOnboarding ends the onboarding of rid as by. The photos and the branding
// that still wait are set aside first: only the onboarding approval approves
// them, so after it they would wait for good. Text drafts stay drafts. The
// caller holds the restaurant row.
func EndOnboarding(ctx context.Context, tx pgx.Tx, rid, by uuid.UUID, now time.Time) error {
	if err := removeLeftPhotos(ctx, tx, rid); err != nil {
		return err
	}
	if err := branding.SetAsideOpen(ctx, tx, rid); err != nil {
		return err
	}
	if err := store.New(tx).EndOnboarding(ctx, store.EndOnboardingParams{ID: rid, Now: ts(now),
		ApprovedBy: uuid.NullUUID{UUID: by, Valid: true}}); err != nil {
		return fmt.Errorf("end onboarding: %w", err)
	}
	return nil
}

// LeftOut is what waits and is not on the approved menu.
type LeftOut struct {
	Dishes   []LeftOutDish // the dishes without an approved version, in menu order
	Photos   int           // dishes with a photo that waits or was sent back
	Branding bool          // a version of the branding waits or was sent back
}

// LeftOutDish is a dish that is not on the menu yet, by the name of the version
// being worked on.
type LeftOutDish struct {
	Item uuid.UUID
	Name string
}

// NotOnTheMenu says what of rid is not on its approved menu (D-42).
func NotOnTheMenu(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (LeftOut, error) {
	out := LeftOut{Dishes: []LeftOutDish{}}
	items, err := store.New(tx).ApprovalItems(ctx, rid)
	if err != nil {
		return out, fmt.Errorf("list items: %w", err)
	}
	drafts, err := OpenDrafts(ctx, tx, rid)
	if err != nil {
		return out, err
	}
	approved, err := ApprovedRevisions(ctx, tx, rid)
	if err != nil {
		return out, err
	}
	categories, err := store.New(tx).ApprovalCategories(ctx, rid)
	if err != nil {
		return out, fmt.Errorf("list categories: %w", err)
	}
	rank := map[uuid.UUID]int{}
	for n, c := range categories {
		rank[c.ID] = n
	}
	slices.SortStableFunc(items, func(a, b store.ApprovalItemsRow) int { return rank[a.CategoryID] - rank[b.CategoryID] })
	for _, i := range items {
		draft, open := drafts[i.ID]
		if _, has := approved[i.ID]; open && !has {
			out.Dishes = append(out.Dishes, LeftOutDish{Item: i.ID, Name: draft.Content.NameEN})
		}
	}
	photos, err := ShownPhotos(ctx, tx, rid)
	if err != nil {
		return out, err
	}
	for _, p := range photos {
		if p.State != PhotoApproved {
			out.Photos++
		}
	}
	look, err := branding.Shown(ctx, tx, rid)
	if err != nil {
		return out, err
	}
	out.Branding = look != nil && look.State != branding.StateApproved
	return out, nil
}
