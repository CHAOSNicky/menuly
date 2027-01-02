package menuimport

// The restaurant's own Publish of an upload (D-116, D-120): it sees the menu
// as diners will, and only what it saw is added.

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

var errContentChanged = apperr.New(apperr.Conflict, "content_changed",
	"The menu or a row changed since you looked at it. Look again.")

// ApplyInput is what the restaurant says when it adds its upload. The team
// says nothing of it.
type ApplyInput struct {
	Seen *[32]byte // of the preview the person looked at
	// DietaryConfirmed is the tick on the diet and allergen details (D-117);
	// MayConfirm says that the person may give it.
	DietaryConfirmed, MayConfirm bool
}

// Preview is the menu as diners will see it after adding an upload.
type Preview struct {
	Live                 bool            `json:"live"` // a version of the menu is published
	SeenSHA256           string          `json:"seen_sha256"`
	Menu                 content.Preview `json:"menu"`
	NotAdded             []NotAdded      `json:"not_added"`
	TranslationsNotAdded int             `json:"translations_not_added"`
}

// errPreviewed ends the transaction of a preview, so that it rolls back.
var errPreviewed = errors.New("menu import: previewed")

// Preview adds the accepted rows as Apply does, reads the menu that makes and
// rolls everything back.
func (s *Service) Preview(ctx context.Context, rid uuid.UUID, a teamchange.Actor, id uuid.UUID) (Preview, error) {
	var out Preview
	err := db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: a.UserID}, func(tx pgx.Tx) error {
		pass, err := teamchange.Gate(ctx, tx, rid, a, teamchange.Op{UpdatesRestaurant: true}, clock(s.Now))
		if err != nil {
			return err
		}
		current, err := publishing.CurrentOf(ctx, tx, rid)
		if err != nil {
			return err
		}
		added, seen, err := s.apply(ctx, tx, rid, a, pass, id, ApplyInput{DietaryConfirmed: true, MayConfirm: true}, true)
		if err != nil {
			return err
		}
		menu, err := content.ApprovedMenu(ctx, tx, rid)
		if err != nil {
			return err
		}
		drawn, err := content.PreviewOf(ctx, tx, rid, menu, clock(s.Now))
		if err != nil {
			return err
		}
		out = Preview{Live: current.State != publishing.StateNotPublished, SeenSHA256: hex.EncodeToString(seen[:]), Menu: drawn,
			NotAdded: added.NotAdded, TranslationsNotAdded: added.TranslationsNotAdded}
		return errPreviewed
	})
	if !errors.Is(err, errPreviewed) {
		return Preview{}, err
	}
	return out, nil
}

// seenToken names what goes into an upload's menu: the approved menu before,
// each row with its version and state, and the translations that the labels of
// the rows have already. A preview's own menu cannot be
// named, because new dishes get new IDs on every run. The caller holds the
// locks of the menu and of the import.
func seenToken(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID, locales []string, rows []Row) ([32]byte, error) {
	menu, err := content.ApprovedMenu(ctx, tx, rid)
	if err != nil {
		return [32]byte{}, fmt.Errorf("read the approved menu: %w", err)
	}
	sum := content.PublishHash(menu)
	h := sha256.New()
	h.Write(sum[:])
	h.Write(id[:])
	h.Write([]byte(strings.Join(locales, ",")))
	sorted := slices.Clone(rows)
	slices.SortFunc(sorted, func(a, b Row) int { return strings.Compare(a.ID.String(), b.ID.String()) })
	for _, r := range sorted {
		h.Write(r.ID[:])
		h.Write(binary.BigEndian.AppendUint64(nil, uint64(r.Version))) //nolint:gosec // G115: a row's version is positive
		h.Write([]byte(r.ReviewState))
	}
	labels := []string{}
	for _, r := range rows {
		for _, t := range r.Texts {
			if t.Field == fieldPriceLabel && t.Locale == "en" {
				labels = append(labels, t.Text)
			}
		}
	}
	shown, err := translation.LabelsHash(ctx, tx, rid, labels)
	if err != nil {
		return [32]byte{}, err
	}
	h.Write(shown[:])
	var out [32]byte
	h.Sum(out[:0])
	return out, nil
}
