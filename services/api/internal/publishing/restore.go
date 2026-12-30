package publishing

// Going back to an earlier version (D-197): the Menuly team, on the
// restaurant's recorded request. The content of the version is stored again as
// new approved versions and written as a new version of the live menu, so the
// dashboard and the public menu go back together and nothing is lost. Prices,
// sold-out marks, hidden dishes, tax and languages stay today's.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/branding"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/publishing/store"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

var (
	errNewerVersion = apperr.New(apperr.Conflict, "version_conflict",
		"The menu has changed since you saw its versions. Reload and try again.")
	errAlreadyCurrent = apperr.New(apperr.Conflict, "already_current", "The menu already reads as this version.")
)

// Menu puts the categories and dishes of a restaurant where a version of the
// live menu had them. catalog implements it; publishing cannot import catalog.
type Menu interface {
	// Restore locks the restaurant's open requests, menu, categories and dishes,
	// in this order, and makes l what the menu holds: a dish of the live menu or
	// an empty category that l lacks is archived, what l names is back, with its
	// names and places. It returns the locked review requests. The caller holds
	// the restaurant row.
	Restore(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, l Layout, now time.Time) ([]uuid.UUID, error)
}

// Layout is the categories and dishes of a version, with their places.
type Layout struct {
	Categories []CategoryPlace
	Dishes     []DishPlace
}

// CategoryPlace is a category as a version names and orders it.
type CategoryPlace struct {
	ID        uuid.UUID
	Name      string
	SortOrder int32
}

// DishPlace is where a version has a dish.
type DishPlace struct {
	ID, CategoryID uuid.UUID
	SortOrder      int32
}

// Restore makes version `to` of rid's live menu what is approved again and
// writes it as a new version, all in one transaction, as the team member a on
// the recorded request a.Request. seen is the newest version a saw.
func (s *Service) Restore(ctx context.Context, rid uuid.UUID, a teamchange.Actor, to, seen int32) error {
	if _, ok := audit.ActorFrom(ctx); !ok {
		ctx = audit.WithActor(ctx, audit.Actor{Kind: "internal", UserID: a.UserID})
	}
	now := s.Now()
	return db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: a.UserID}, func(tx pgx.Tx) error {
		return s.restore(ctx, tx, rid, a, to, seen, now)
	})
}

func (s *Service) restore(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, to, seen int32, now time.Time) error {
	// The gate takes the restaurant row for the whole change. Every writer of the
	// menu takes that row first, so none writes a version meanwhile.
	pass, err := teamchange.Gate(ctx, tx, rid, a, teamchange.Op{UpdatesRestaurant: true}, now)
	if err != nil {
		return err
	}
	q := store.New(tx)
	latest, err := q.LatestPublication(ctx, rid)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("load the newest version: %w", err)
	}
	switch {
	case to < 1 || to > latest.VersionNo:
		return errNoVersion
	case seen != latest.VersionNo:
		return errNewerVersion
	case to == latest.VersionNo:
		return errAlreadyCurrent
	case pass.Request == nil: // a published restaurant: the gate asked for one
		return errors.New("publishing: a restore is made on a recorded request of the restaurant")
	}
	layout, dishes, err := versionPlaces(ctx, q, rid, to)
	if err != nil {
		return err
	}
	requests, err := s.Menu.Restore(ctx, tx, rid, a, layout, now)
	if err != nil {
		return fmt.Errorf("restore the categories and dishes: %w", err)
	}
	if err := content.RestoreDishes(ctx, tx, rid, a, pass, dishes, requests, now); err != nil {
		return fmt.Errorf("restore the dishes' text and photos: %w", err)
	}
	if err := restoreBranding(ctx, tx, q, rid, a, pass, to, now); err != nil {
		return fmt.Errorf("restore the branding: %w", err)
	}
	// After the English: a translation is chosen for the words of now.
	held, err := q.VersionTranslations(ctx, store.VersionTranslationsParams{RestaurantID: rid, VersionNo: to})
	if err != nil {
		return fmt.Errorf("load the translations of version %d: %w", to, err)
	}
	if err := translation.Restore(ctx, tx, rid, a.UserID, *pass.Request, held, now); err != nil {
		return fmt.Errorf("restore the translations: %w", err)
	}
	menu, err := q.DefaultMenu(ctx, rid)
	if err != nil {
		return fmt.Errorf("load the menu: %w", err)
	}
	// The version last: it takes the publish lock, after every row lock.
	event, err := s.changed(ctx, tx, rid,
		livemenu.Change{Kind: livemenu.KindRestore, Actor: a, Request: pass.Request, RestoredFrom: to}, now)
	if err != nil {
		return err
	}
	if event == uuid.Nil {
		return errAlreadyCurrent
	}
	return pass.Tell(ctx, tx, rid, a,
		teamchange.Change{Kind: teamchange.KindRestored, SubjectType: "menu", SubjectID: menu, EventID: event}, now)
}

// versionPlaces reads where the version has its categories and dishes, and the
// approved text and photo it has of each dish.
func versionPlaces(ctx context.Context, q *store.Queries, rid uuid.UUID, version int32) (
	Layout, []content.RestoredDish, error,
) {
	var out Layout
	categories, err := q.VersionCategoryPlaces(ctx, store.VersionCategoryPlacesParams{RestaurantID: rid, VersionNo: version})
	if err != nil {
		return out, nil, fmt.Errorf("load the categories of version %d: %w", version, err)
	}
	for _, c := range categories {
		out.Categories = append(out.Categories, CategoryPlace{ID: c.CategoryID, Name: c.NameEn, SortOrder: c.SortOrder})
	}
	rows, err := q.VersionDishPlaces(ctx, store.VersionDishPlacesParams{RestaurantID: rid, VersionNo: version})
	if err != nil {
		return out, nil, fmt.Errorf("load the dishes of version %d: %w", version, err)
	}
	dishes := make([]content.RestoredDish, len(rows))
	for i, d := range rows {
		out.Dishes = append(out.Dishes, DishPlace{ID: d.ItemID, CategoryID: d.CategoryID, SortOrder: d.SortOrder})
		dishes[i] = content.RestoredDish{Item: d.ItemID, Revision: d.RevisionID, Photo: d.PhotoVersionID}
	}
	return out, dishes, nil
}

// restoreBranding puts the branding of the version back and keeps the
// translations of its words and the requests that held it right.
func restoreBranding(ctx context.Context, tx pgx.Tx, q *store.Queries, rid uuid.UUID, a teamchange.Actor,
	pass teamchange.Pass, version int32, now time.Time,
) error {
	held, err := q.VersionBranding(ctx, store.VersionBrandingParams{RestaurantID: rid, VersionNo: version})
	if err != nil {
		return fmt.Errorf("load version %d: %w", version, err)
	}
	saved, ended, err := branding.Restore(ctx, tx, rid, a, pass.Quiet(), held, now)
	if err != nil || saved == nil {
		return err
	}
	return content.BrandingSaved(ctx, tx, rid, *saved, ended, now)
}
