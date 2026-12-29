package publishing

// The first publication by the restaurant itself: an Owner or a Manager sees
// the menu as diners will and puts it live (D-42, D-116). The onboarding
// approval is the other way to it (content.ApproveOnboarding).

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/publishing/store"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

var (
	errAlreadyPublished = apperr.New(apperr.Conflict, "already_published", "The menu is already published.")
	errApprovalWaiting  = apperr.New(apperr.Conflict, "approval_waiting",
		"The menu Menuly prepared is waiting for your approval. Approve it to publish it.")
	errContentChanged = apperr.New(apperr.Conflict, "content_changed",
		"The menu changed since you saw it; reload and look at it again.")
	errMenuEmpty = apperr.New(apperr.Validation, "menu_empty", "The menu has no finished dish to publish.")
)

// First puts the approved menu of rid live as actor, who saw the menu with hash
// seen. It ends onboarding when nothing ended it before. It is the last thing
// the transaction does, as it takes the publish lock.
func (s *Service) First(ctx context.Context, tx pgx.Tx, rid uuid.UUID, actor teamchange.Actor, seen [32]byte, now time.Time) error {
	// The restaurant row is held, so two people cannot both publish.
	standing, err := content.LockForPublish(ctx, tx, rid)
	if err != nil {
		return err
	}
	if standing.Waiting {
		return errApprovalWaiting
	}
	latest, err := store.New(tx).MenuStanding(ctx, rid)
	if err != nil {
		return fmt.Errorf("load the live menu: %w", err)
	}
	if latest.Newest != 0 {
		return errAlreadyPublished
	}
	menu, err := content.ApprovedMenu(ctx, tx, rid)
	if err != nil {
		return err
	}
	if content.MenuHash(menu) != seen {
		return errContentChanged
	}
	if !slices.ContainsFunc(menu.Categories, func(c content.MenuCategory) bool { return len(c.Dishes) > 0 }) {
		return errMenuEmpty
	}
	if !standing.Approved {
		if err := content.EndOnboarding(ctx, tx, rid, actor.UserID, now); err != nil {
			return err
		}
	}
	return s.Changed(ctx, tx, rid, livemenu.Change{Kind: livemenu.KindFirst, Actor: actor}, now)
}

// The states of a restaurant's live menu.
const (
	StateNotPublished = "not_published"
	StateGoingLive    = "going_live" // a version exists, no public menu yet
	StateLive         = "live"
	StatePaused       = "paused" // the restaurant is paused or closed
)

// Current is where the live menu of a restaurant stands.
type Current struct {
	State       string
	PublishedAt *time.Time // the first publication (D-05); nil: never live
	Behind      bool       // a change is not live yet
	Waiting     bool       // a menu waits for the restaurant's approval
	LeftOut     content.LeftOut
}

// CurrentOf is where the live menu of rid stands.
func CurrentOf(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (Current, error) {
	row, err := store.New(tx).MenuStanding(ctx, rid)
	if err != nil {
		return Current{}, fmt.Errorf("load the live menu: %w", err)
	}
	out := Current{State: StateLive}
	switch {
	case row.Newest == 0:
		out.State = StateNotPublished
	case row.Status == "paused" || row.Status == "churned":
		out.State = StatePaused
	case !row.SnapshotID.Valid:
		out.State = StateGoingLive
	}
	// Versions are compared, never times.
	out.Behind = row.Newest != 0 && (!row.VersionNo.Valid || row.VersionNo.Int32 != row.Newest || row.FailedAt.Valid)
	if row.FirstPublishedAt.Valid {
		out.PublishedAt = &row.FirstPublishedAt.Time
	}
	if out.Waiting, err = content.ApprovalWaits(ctx, tx, rid); err != nil {
		return Current{}, err
	}
	if out.LeftOut, err = content.NotOnTheMenu(ctx, tx, rid); err != nil {
		return Current{}, err
	}
	return out, nil
}

// Preview is the menu Publish would put live, as diners will see it at now, and
// the hash that Publish names. Before the first publication the look is
// recorded, with what it would add.
func Preview(ctx context.Context, tx pgx.Tx, rid uuid.UUID, now time.Time) (content.Preview, [32]byte, error) {
	menu, err := content.ApprovedMenu(ctx, tx, rid)
	if err != nil {
		return content.Preview{}, [32]byte{}, err
	}
	out, err := content.PreviewOf(ctx, tx, rid, menu, now)
	if err != nil {
		return content.Preview{}, [32]byte{}, err
	}
	return out, content.MenuHash(menu), recordPreview(ctx, tx, rid)
}

// recordPreview records publication.preview_generated for a first publication:
// what it would add to the live menu, which is empty.
func recordPreview(ctx context.Context, tx pgx.Tx, rid uuid.UUID) error {
	row, err := store.New(tx).MenuStanding(ctx, rid)
	if err != nil {
		return fmt.Errorf("load the live menu: %w", err)
	}
	if row.Newest != 0 {
		return nil
	}
	d, err := compare(ctx, tx, rid, uuid.NullUUID{})
	if err != nil {
		return err
	}
	_, err = audit.Record(ctx, tx, audit.Event{Name: "publication.preview_generated", RestaurantID: rid,
		TargetType: "restaurant", TargetID: rid, Payload: map[string]any{"diff_counts": d.changes.counts()}})
	return err
}
